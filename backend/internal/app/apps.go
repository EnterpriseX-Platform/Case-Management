package app

// Apps put case types ("micro apps") together under one address, with their
// own menu, first page, look and rights: /{tenant}/a/{app}/...
//
// Everything a person may do with a case of an app is decided by the app:
// who may open it, which of its roles they have there and what those roles may
// see. The access policies of case types (access.go) cover the cases outside
// every app.
//
// Roles. A flow asks for its own role names ("agency"). An app says who has
// them there. Work of an app case is therefore addressed to "a:<app>:<role>",
// and a person's roles are extended with the app roles they hold, so the same
// case type can live in two apps with different people.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const appRolePrefix = "a:"

// Duties a person can have in one app.
var AppDuties = []string{"owner", "designer", "approver", "editor", "dpo", "auditor"}

// liveApp is the content people use now, prepared for questions about rights.
type liveApp struct {
	app     *store.App
	content *store.AppContent
	roles   map[string]*store.AppRole
	parts   map[string]*store.AppPart
	// old are case types an earlier release had: no new cases, but the
	// running ones keep the rules they were opened under. Roles of earlier
	// releases stand in roles, with their holders, for the same reason.
	old map[string]*store.AppPart
}

func newLiveApp(a *store.App, c *store.AppContent) *liveApp {
	la := &liveApp{app: a, content: c, roles: map[string]*store.AppRole{}, parts: map[string]*store.AppPart{}, old: map[string]*store.AppPart{}}
	for i := range a.OldRoles {
		la.roles[a.OldRoles[i].Key] = &a.OldRoles[i]
	}
	for i := range a.OldParts {
		la.old[a.OldParts[i].Process] = &a.OldParts[i]
	}
	for i := range c.Roles {
		la.roles[c.Roles[i].Key] = &c.Roles[i]
	}
	for i := range c.Parts {
		la.parts[c.Parts[i].Process] = &c.Parts[i]
	}
	return la
}

// liveApps are the published apps of the tenant.
func (s *Service) liveApps(ctx context.Context) map[string]*liveApp {
	return s.apps.get(s.tenantOf(ctx), 5*time.Second, func() (map[string]*liveApp, error) {
		as, err := s.S.ListApps(ctx)
		if err != nil {
			return nil, err
		}
		out := map[string]*liveApp{}
		for _, a := range as {
			if a.Live == 0 {
				continue
			}
			r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
			if err != nil {
				return nil, fmt.Errorf("release %d of app %s: %w", a.Live, a.Key, err)
			}
			s.stampIDs(ctx, &r.Content)
			out[a.Key] = newLiveApp(a, &r.Content)
		}
		return out, nil
	})
}

// appNames are the names of apps by their keys, those never published too. An
// app that is gone has none.
func (s *Service) appNames(ctx context.Context, keys ...string) map[string]store.Text {
	out := map[string]store.Text{}
	if !slices.ContainsFunc(keys, func(k string) bool { return k != "" }) {
		return out
	}
	live := s.liveApps(ctx)
	as, _ := s.S.ListApps(ctx)
	for _, a := range as {
		if !contains(keys, a.Key) {
			continue
		}
		out[a.Key] = a.Draft.Name
		if la := live[a.Key]; la != nil && la.content.Name.String() != "" {
			out[a.Key] = la.content.Name
		}
	}
	return out
}

// stampIDs gives the copies in a release the ids their things have now. A thing
// deleted since keeps the id of then; one that never had any goes by its name.
// It asks the tables alone: ID would ask for the apps that are being prepared.
func (s *Service) stampIDs(ctx context.Context, c *store.AppContent) {
	then := func(ref string) string {
		if id.Valid(ref) {
			return ref
		}
		return ""
	}
	pages, dashes, reports := s.idsOf(ctx, store.KindScreen), s.idsOf(ctx, store.KindDashboard), s.idsOf(ctx, store.KindReport)
	for i := range c.Screens {
		x := &c.Screens[i]
		x.ID = firstNonEmpty(pages.id[x.Key], then(x.ID), x.Key)
	}
	for i := range c.Dashboards {
		x := &c.Dashboards[i]
		x.UID = firstNonEmpty(dashes.id[x.ID], then(x.UID), then(x.ID))
	}
	for i := range c.Reports {
		x := &c.Reports[i]
		x.UID = firstNonEmpty(reports.id[x.ID], then(x.UID), then(x.ID))
	}
}

func (s *Service) flushApps(ctx context.Context) { s.apps.flush(s.tenantOf(ctx)) }

// ---- roles

// appRole is the address of a role in an app. Roles the app does not name are
// roles of the organisation and stay as they are.
func (s *Service) appRole(ctx context.Context, app, role string) string {
	if x, ok := strings.CutPrefix(role, orgPrefix); ok {
		code, r, _ := strings.Cut(x, "|")
		return orgPool(code, s.appRole(ctx, app, r))
	}
	if app == "" || role == "" || strings.HasPrefix(role, appRolePrefix) || strings.HasPrefix(role, queuePrefix) {
		return role
	}
	if la := s.liveApps(ctx)[app]; la != nil && la.roles[role] == nil {
		return role
	}
	return appRolePrefix + app + ":" + role
}

// plainRole is the role as the flow names it.
func plainRole(role string) string {
	if x, ok := strings.CutPrefix(role, appRolePrefix); ok {
		if _, r, ok := strings.Cut(x, ":"); ok {
			return r
		}
	}
	return role
}

// roleName is a role as people read it: the name the app gave it, or the
// organisation; its key without one.
func (s *Service) roleName(ctx context.Context, role string) string {
	if strings.HasPrefix(role, orgPrefix) {
		_, n := s.poolWords(ctx, role)
		return n
	}
	key := plainRole(role)
	if x, ok := strings.CutPrefix(role, appRolePrefix); ok {
		app, _, _ := strings.Cut(x, ":")
		if la := s.liveApps(ctx)[app]; la != nil && la.roles[key] != nil {
			return firstNonEmpty(la.roles[key].Name.String(), key)
		}
	}
	return firstNonEmpty(s.RoleTitles(ctx)[key].String(), key)
}

func intersects(a, b []string) bool {
	return slices.ContainsFunc(a, func(x string) bool { return contains(b, x) })
}

// duty reports whether a person has one of the duties in the app itself.
func duty(a *store.App, user string, duties ...string) bool {
	return slices.ContainsFunc(a.Team, func(d store.AppDuty) bool { return d.User == user && contains(duties, d.Duty) })
}

func (a Actor) duty(app *store.App, duties ...string) bool {
	return !a.Preview && duty(app, a.ID, duties...)
}

func ended(m *store.AppMember, now time.Time) bool { return m.Until != nil && !now.Before(*m.Until) }

// memberOf is the entry of a person let in by name, while it lasts.
func memberOf(a *store.App, user string, now time.Time) *store.AppMember {
	for i := range a.Access.Members {
		if m := &a.Access.Members[i]; m.User == user && !ended(m, now) {
			return &a.Access.Members[i]
		}
	}
	return nil
}

// invited reports whether the access list lets a person in.
func invited(a *store.App, user string, roles []string, now time.Time) bool {
	return a.Access.Everyone || intersects(a.Access.Roles, roles) || memberOf(a, user, now) != nil
}

// mayOpen: whoever is invited while the app is open, and those who look after
// it. A duty opens the app; it gives no role in it and no right of "everyone".
func mayOpen(a *store.App, user string, roles []string, now time.Time) bool {
	return (a.Status == "live" && invited(a, user, roles, now)) || duty(a, user, AppDuties...)
}

// appRolesOf are the roles of apps a person holds: those given to one of
// their own roles or to them by name, in the apps they may open.
func (s *Service) appRolesOf(ctx context.Context, user string, roles []string) []string {
	var out []string
	for key, la := range s.liveApps(ctx) {
		if !mayOpen(la.app, user, roles, s.Now()) || !invited(la.app, user, roles, s.Now()) {
			continue
		}
		m := memberOf(la.app, user, s.Now())
		for _, r := range la.roles {
			if intersects(r.Roles, roles) || (m != nil && contains(m.Roles, r.Key)) {
				out = append(out, appRolePrefix+key+":"+r.Key)
			}
		}
	}
	slices.Sort(out)
	return out
}

// holds reports whether a person has a role, of the organisation or of an app,
// or belongs to the unit the role stands for.
func (s *Service) holds(ctx context.Context, u *store.UserProfile, role string) bool {
	if x, ok := strings.CutPrefix(role, orgPrefix); ok {
		code, r, _ := strings.Cut(x, "|")
		return code != "" && strings.EqualFold(u.Organization, code) && (r == "" || s.holds(ctx, u, r))
	}
	if strings.HasPrefix(role, appRolePrefix) {
		return contains(s.appRolesOf(ctx, u.ID, u.Roles), role)
	}
	return contains(u.Roles, role)
}

// inApp is the person as the flows of an app know them: their roles there
// under the names the flow uses. A role of the organisation that happens to
// have the name of a role of the app does not count.
func (s *Service) inApp(ctx context.Context, by Actor, app string) Actor {
	if app == "" {
		return by
	}
	la := s.liveApps(ctx)[app]
	out := by
	out.Roles = nil
	for _, r := range by.Roles {
		if x, ok := strings.CutPrefix(r, appRolePrefix); ok {
			// a role of an app never stands for a right over the whole system
			if k, name, _ := strings.Cut(x, ":"); k == app && !strings.HasPrefix(name, "cm:") {
				out.Roles = append(out.Roles, name)
			}
			continue
		}
		if la == nil || la.roles[r] == nil {
			out.Roles = append(out.Roles, r)
		}
	}
	return out
}

// ---- rights

// member reports whether a person may open an app.
func (s *Service) member(by Actor, la *liveApp) bool {
	if la == nil {
		return false
	}
	if by.only != "" {
		return la.app.Key == by.only && la.app.Status == "live"
	}
	if superuser(by) || isSystem(by) {
		return true
	}
	if !by.Preview {
		return mayOpen(la.app, by.ID, by.Roles, s.Now())
	}
	// seen as a role, of the organisation or of the app: not as the administrator behind it
	return la.app.Access.Everyone || intersects(la.app.Access.Roles, by.Roles) ||
		slices.ContainsFunc(by.Roles, func(r string) bool { return strings.HasPrefix(r, appRolePrefix+la.app.Key+":") })
}

// mayWorkIn reports whether a person may touch work of an app at all, work
// that was given to them included.
func (s *Service) mayWorkIn(ctx context.Context, by Actor, app string) bool {
	return app == "" && by.only == "" || superuser(by) || isSystem(by) || s.member(by, s.liveApps(ctx)[app])
}

// mayGet reports whether a new piece of work can be given to a person: they
// may open the app it belongs to and see the cases of that organisation.
func (s *Service) mayGet(ctx context.Context, user string, w *store.Work, c *store.Case) bool {
	if w.App == "" || w.Test || strings.HasPrefix(user, webPrefix) {
		return true
	}
	u, err := s.S.GetUser(ctx, user)
	return err == nil && s.mayGetAs(ctx, u, w, c)
}

func (s *Service) mayGetAs(ctx context.Context, u *store.UserProfile, w *store.Work, c *store.Case) bool {
	if w.App == "" || w.Test {
		return true
	}
	by := s.ExpandActor(ctx, Actor{ID: u.ID, Name: u.Name, Roles: u.Roles})
	if forThem(w) {
		return s.member(by, s.liveApps(ctx)[w.App])
	}
	if c == nil {
		var err error
		if c, err = s.S.GetCase(ctx, w.CaseID); err != nil {
			return false
		}
	}
	return superuser(by) || s.appPool(ctx, by, c)
}

func (s *Service) outsideApp(ctx context.Context, user string, w *store.Work) error {
	name := w.App
	if la := s.liveApps(ctx)[w.App]; la != nil {
		name = la.content.Name.String()
	}
	return invalid("%s cannot open these cases in %s", s.nameOf(ctx, user), name)
}

// partRules are the rules of a case type that count for the person.
func (s *Service) partRules(ctx context.Context, by Actor, la *liveApp, processKey string) []store.AppPartRule {
	p := la.parts[processKey]
	if p == nil {
		p = la.old[processKey]
	}
	if p == nil {
		return nil
	}
	if by.only == "" && !by.Preview && !superuser(by) && !isSystem(by) && !invited(la.app, by.ID, by.Roles, s.Now()) {
		return nil // here by a duty only
	}
	me := s.inApp(ctx, by, la.app.Key)
	var out []store.AppPartRule
	for _, r := range p.Rules {
		if r.Role == "*" || contains(me.Roles, r.Role) {
			out = append(out, r)
		}
	}
	return out
}

// appSees reports what the rules of the app give a person on a case, without
// asking whether they took part in it.
func (s *Service) appSees(ctx context.Context, by Actor, c *store.Case) string {
	la := s.liveApps(ctx)[c.App]
	if !s.member(by, la) {
		return "none"
	}
	if by.duty(la.app, "owner") {
		return "manage"
	}
	level := "none"
	if by.duty(la.app, "auditor", "dpo") {
		level = "view"
	}
	if c.OpenedBy() == by.ID {
		level = "work"
	}
	org := ""
	for _, r := range s.partRules(ctx, by, la, c.ProcessKey) {
		if !s.ruleSees(ctx, by, r, c, &org) {
			continue
		}
		if r.Manage {
			return "manage"
		}
		level = "work"
	}
	return level
}

// appSeesAll reports whether a person sees every case of a case type in an app.
func (s *Service) appSeesAll(ctx context.Context, by Actor, app, processKey string) bool {
	la := s.liveApps(ctx)[app]
	if !s.member(by, la) {
		return false
	}
	return superuser(by) || by.duty(la.app, "owner", "auditor", "dpo") ||
		slices.ContainsFunc(s.partRules(ctx, by, la, processKey), func(r store.AppPartRule) bool { return r.See == "all" })
}

func (s *Service) appAccess(ctx context.Context, by Actor, c *store.Case) CaseAccess {
	level := s.appSees(ctx, by, c)
	if level == "none" && s.member(by, s.liveApps(ctx)[c.App]) && s.participant(ctx, by, c.ID) {
		level = "view"
	}
	without := s.appWithout(ctx, by, s.liveApps(ctx)[c.App], c.ProcessKey, c)
	if level == "none" || level == "view" {
		return CaseAccess{Level: level, Actions: map[string]bool{}, Without: without}
	}
	return CaseAccess{Level: level, Without: without}
}

// appTypeAccess is what a person may do with a case type inside an app.
func (s *Service) appTypeAccess(ctx context.Context, by Actor, app, processKey string) CaseAccess {
	la := s.liveApps(ctx)[app]
	if la == nil || la.parts[processKey] == nil || !s.member(by, la) {
		return CaseAccess{Level: "none", Actions: map[string]bool{}}
	}
	out := CaseAccess{Level: "work", Actions: map[string]bool{}, Without: s.appWithout(ctx, by, la, processKey, nil)}
	if by.duty(la.app, "owner") {
		out.Level = "manage"
	}
	create := superuser(by)
	for _, r := range s.partRules(ctx, by, la, processKey) {
		create = create || r.Create
		if r.Manage {
			out.Level = "manage"
		}
	}
	if create {
		out.Actions = nil
	}
	return out
}

// appPool reports whether unassigned work of an app case is offered to a
// person: roles that see only their own organisation get only its work.
func (s *Service) appPool(ctx context.Context, by Actor, c *store.Case) bool {
	la := s.liveApps(ctx)[c.App]
	if !s.member(by, la) {
		return false
	}
	org, below, all := false, false, false
	for _, r := range s.partRules(ctx, by, la, c.ProcessKey) {
		org, below, all = org || r.See == "org" || r.See == "below", below || r.See == "below", all || r.See == "all"
	}
	if la.parts[c.ProcessKey] == nil && la.old[c.ProcessKey] == nil {
		org = true // not a part any more and nothing known about it: the careful reading
	}
	if superuser(by) || !org || all {
		return true
	}
	return s.orgReaches(ctx, s.orgOf(ctx, by.ID), c.Organization, below)
}

// ---- the app a request is made in

type previewKey struct{}

// EnterApp puts a request into an app: lists show only that app's cases and
// what is opened belongs to it. With preview the draft is shown instead.
func (s *Service) EnterApp(ctx context.Context, by Actor, key string, preview bool) (context.Context, error) {
	if preview {
		a, err := s.S.GetApp(ctx, key)
		if err != nil {
			return ctx, err
		}
		if !s.mayDesign(by, a) && !s.mayDecide(by, a) {
			return ctx, ErrForbidden
		}
		return engine.WithApp(context.WithValue(ctx, previewKey{}, a), key), nil
	}
	la := s.liveApps(ctx)[key]
	if la == nil {
		return ctx, store.ErrNotFound
	}
	if !s.member(by, la) || (la.app.Status != "live" && !superuser(by) && !by.duty(la.app, AppDuties...)) {
		return ctx, fmt.Errorf("%w: you cannot open this app", ErrForbidden)
	}
	return engine.WithApp(ctx, key), nil
}

// appContent is the content of the app a request is made in (nil outside).
func (s *Service) appContent(ctx context.Context) *liveApp {
	key := engine.AppOf(ctx)
	if key == "" {
		return nil
	}
	if a, ok := ctx.Value(previewKey{}).(*store.App); ok {
		return newLiveApp(a, &a.Draft)
	}
	return s.liveApps(ctx)[key]
}

// startApp says in which app a new case is opened: that of its parent, else
// the one the person is working in.
func (s *Service) startApp(ctx context.Context, in StartInput) (string, error) {
	if in.ParentID != "" {
		p, err := s.S.GetCase(ctx, in.ParentID)
		if err != nil {
			return "", err
		}
		return p.App, nil
	}
	if _, preview := ctx.Value(previewKey{}).(*store.App); preview {
		return "", invalid("this is a preview: publish the app to open cases")
	}
	return engine.AppOf(ctx), nil
}

// opensIn are the live apps in which a person may open cases of a case type.
func (s *Service) opensIn(ctx context.Context, by Actor, processKey string) []string {
	var out []string
	for key, la := range s.liveApps(ctx) {
		if la.app.Status != "live" || la.parts[processKey] == nil || !s.member(by, la) {
			continue
		}
		if a := s.appTypeAccess(ctx, by, key, processKey); a.Can("work") && a.Allows("create") {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

// pinned is the version an app uses of a case type ("" = not a part).
func (s *Service) pinned(ctx context.Context, app, processKey string) *store.AppPart {
	if la := s.liveApps(ctx)[app]; app != "" && la != nil {
		return la.parts[processKey]
	}
	return nil
}

// workLink is the address of a piece of work, inside its app.
func workLink(w *store.Work) string { return appLink(w.App, "/work/"+w.ID) }

func appLink(app, path string) string {
	if app == "" {
		return path
	}
	return "/a/" + app + path
}
