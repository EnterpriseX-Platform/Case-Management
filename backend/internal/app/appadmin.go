package app

// Making and publishing apps: the draft, the check before publishing, the
// approval by another person, and going back to an older release.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

var appKeyRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,38}[a-z0-9]$`)

func (s *Service) mayDesign(by Actor, a *store.App) bool {
	return by.Has(RoleDesigner) || by.duty(a, "owner", "designer")
}

func (s *Service) mayDecide(by Actor, a *store.App) bool {
	return by.Has(RoleApprover) || by.duty(a, "approver")
}

func mayOwn(by Actor, a *store.App) bool { return by.Has(RoleAdmin) || by.duty(a, "owner") }

// ---- the draft

// AppSummary is an app in the list of those who look after apps.
type AppSummary struct {
	ID      string     `json:"id,omitempty"`
	Key     string     `json:"key"`
	Name    store.Text `json:"name"`
	Status  string     `json:"status"`
	Live    int        `json:"live,omitempty"`
	Waiting int        `json:"waiting,omitempty"` // release that waits for approval
	Changed bool       `json:"changed,omitempty"` // the draft differs from what is live
	Parts   []string   `json:"parts,omitempty"`
	// ProcessIDs are the ids of the case types in Parts, by key.
	ProcessIDs map[string]string `json:"processIds,omitempty"`
	Updated    string            `json:"updatedAt"`
	MayApply   bool              `json:"mayDecide,omitempty"`
}

// partIDs are the ids of the case types an app is made of, by key: the parts
// themselves are a definition and hold names.
func (s *Service) partIDs(ctx context.Context, parts []store.AppPart) map[string]string {
	out := map[string]string{}
	for _, p := range parts {
		if x := s.ID(ctx, store.KindProcess, p.Process); x != "" {
			out[p.Process] = x
		}
	}
	return out
}

func (s *Service) Apps(ctx context.Context, by Actor) ([]AppSummary, error) {
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	out := []AppSummary{}
	for _, a := range as {
		if !s.mayDesign(by, a) && !s.mayDecide(by, a) && !by.duty(a, "auditor", "dpo") {
			continue
		}
		x := AppSummary{ID: a.ID, Key: a.Key, Name: a.Draft.Name, Status: a.Status, Live: a.Live, ProcessIDs: s.partIDs(ctx, a.Draft.Parts),
			Updated: a.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"), MayApply: s.mayDecide(by, a)}
		for _, p := range a.Draft.Parts {
			x.Parts = append(x.Parts, p.Process)
		}
		rs, err := s.S.ListAppReleases(ctx, a.Key)
		if err != nil {
			return nil, err
		}
		for _, r := range rs {
			if r.Status == "requested" {
				x.Waiting = r.No
			}
		}
		if la := s.liveApps(ctx)[a.Key]; la != nil {
			x.Changed = !sameContent(a.Draft, *la.content)
		}
		out = append(out, x)
	}
	return out, nil
}

// sameContent compares what people edit, without the copies in a release.
func sameContent(a, b store.AppContent) bool {
	a.Screens, a.Dashboards, a.Reports, b.Screens, b.Dashboards, b.Reports = nil, nil, nil, nil, nil, nil
	a.Views, b.Views = nil, nil
	a.Linked, b.Linked = withoutHands(a.Linked), withoutHands(b.Linked)
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// AppDetail is everything the assembly page needs.
type AppDetail struct {
	*store.App
	// ProcessIDs are the ids of the case types in the draft, by key.
	ProcessIDs map[string]string   `json:"processIds,omitempty"`
	Releases   []*store.AppRelease `json:"releases"`
	Checks     []store.AppCheck    `json:"checks"`
	LiveNow    *store.AppContent   `json:"liveNow,omitempty"`
	Outside    map[string]int      `json:"outside,omitempty"` // cases of its case types that are in no app
	MayEdit    bool                `json:"mayEdit"`
	MayOwn     bool                `json:"mayOwn"`
	MayDecide  bool                `json:"mayDecide"`
	Solo       bool                `json:"solo"`
}

func (s *Service) AppDetail(ctx context.Context, by Actor, key string) (*AppDetail, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, err
	}
	d := &AppDetail{App: a, ProcessIDs: s.partIDs(ctx, a.Draft.Parts), MayEdit: s.mayDesign(by, a), MayOwn: mayOwn(by, a), MayDecide: s.mayDecide(by, a), Solo: s.soloPublish(ctx), Checks: []store.AppCheck{}}
	if !d.MayEdit && !d.MayDecide && !by.duty(a, "auditor", "dpo") {
		return nil, ErrForbidden
	}
	if d.Releases, err = s.S.ListAppReleases(ctx, key); err != nil {
		return nil, err
	}
	if d.Releases == nil {
		d.Releases = []*store.AppRelease{}
	}
	if d.Checks, err = s.CheckApp(ctx, a, &a.Draft); err != nil {
		return nil, err
	}
	if la := s.liveApps(ctx)[key]; la != nil {
		d.LiveNow = la.content
	}
	if d.MayOwn {
		d.Outside = map[string]int{}
		for _, p := range a.Draft.Parts {
			if n, err := s.S.AppCases(ctx, "", p.Process); err == nil && n > 0 {
				d.Outside[p.Process] = n
			}
		}
	}
	return d, nil
}

func (s *Service) soloPublish(ctx context.Context) bool {
	st, err := s.S.GetSettings(ctx)
	return err == nil && st != nil && st.SoloPublish
}

// CreateApp starts an app; the person who makes it owns it.
func (s *Service) CreateApp(ctx context.Context, by Actor, key string, name store.Text) (*store.App, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	key = strings.TrimSpace(key)
	if !appKeyRe.MatchString(key) {
		return nil, invalid("the address of an app has 3 to 40 lower-case letters, digits or hyphens and starts with a letter")
	}
	if strings.TrimSpace(name.String()) == "" {
		return nil, invalid("an app needs a name")
	}
	now := s.Now()
	a := &store.App{Key: key, Status: "draft", Rev: 1, CreatedBy: by.ID, CreatedAt: now, UpdatedBy: by.ID, UpdatedAt: now,
		Team: []store.AppDuty{{User: by.ID, Duty: "owner"}},
		Draft: store.AppContent{Name: name, Menu: []store.AppMenu{
			{Key: "work", Label: store.Text{Th: "งานของฉัน", En: "My work"}, Kind: "work"},
			{Key: "cases", Label: store.Text{Th: "เรื่องทั้งหมด", En: "All cases"}, Kind: "cases"}}}}
	err := s.record(ctx, by, "app.create", "app", key, map[string]any{"name": name.String()}, func(ctx context.Context) error {
		if _, err := s.S.LockApp(ctx, key); err == nil {
			return conflict("there is already an app at this address")
		} else if !isNotFound(err) {
			return err
		}
		return s.S.PutApp(ctx, a)
	})
	s.flushIDs(ctx, store.KindApp)
	return a, err
}

// AppEdit is a save of the assembly page. What is nil stays as it is.
type AppEdit struct {
	Rev    int               `json:"rev"`
	Draft  *store.AppContent `json:"draft,omitempty"`
	Access *store.AppAccess  `json:"access,omitempty"`
	Team   []store.AppDuty   `json:"team,omitempty"`
}

func (s *Service) SaveApp(ctx context.Context, by Actor, key string, in AppEdit) (*store.App, error) {
	var out *store.App
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key)
		if err != nil {
			return err
		}
		if !s.mayDesign(by, a) {
			return ErrForbidden
		}
		if in.Rev != a.Rev {
			return conflict("%s changed this app in the meantime: load it again", s.nameOf(ctx, a.UpdatedBy))
		}
		var what []string
		if in.Draft != nil {
			s.namesInApp(ctx, in.Draft)
			if err := cleanContent(in.Draft); err != nil {
				return err
			}
			for i, p := range in.Draft.Parts {
				v, err := s.S.GetVersion(ctx, p.VersionID)
				if err != nil || v.ProcessKey != p.Process {
					return invalid("choose a version of %s", p.Process)
				}
				in.Draft.Parts[i].VersionNo = v.No
				if err := s.cleanPick(ctx, &in.Draft.Parts[i]); err != nil {
					return err
				}
			}
			if err := s.shapeHands(ctx, by, a, in.Draft); err != nil {
				return err
			}
			a.Draft = *in.Draft
			what = append(what, "content")
		}
		if in.Access != nil {
			if !mayOwn(by, a) {
				return fmt.Errorf("%w: only the owner of the app says who may open it", ErrForbidden)
			}
			for _, m := range in.Access.Members {
				if _, err := s.S.GetUser(ctx, m.User); err != nil && !slices.ContainsFunc(a.Access.Members, func(x store.AppMember) bool { return x.User == m.User }) {
					return invalid("there is no person %q", m.User)
				}
			}
			a.Access = *in.Access
			what = append(what, "access")
		}
		if in.Team != nil {
			if !mayOwn(by, a) {
				return fmt.Errorf("%w: only the owner of the app changes who looks after it", ErrForbidden)
			}
			owner := false
			for _, d := range in.Team {
				if !contains(AppDuties, d.Duty) {
					return invalid("unknown duty %q", d.Duty)
				}
				if _, err := s.S.GetUser(ctx, d.User); err != nil && d.User != by.ID && !duty(a, d.User, AppDuties...) {
					return invalid("there is no person %q", d.User)
				}
				owner = owner || d.Duty == "owner"
			}
			if !owner {
				return invalid("an app needs at least one owner")
			}
			a.Team = in.Team
			what = append(what, "team")
		}
		a.Rev++
		a.UpdatedBy, a.UpdatedAt = by.ID, s.Now()
		out = a
		data := map[string]any{"changed": what, "rev": a.Rev}
		if in.Access != nil {
			data["access"] = a.Access
		}
		if in.Team != nil {
			data["team"] = a.Team
		}
		if err := s.audit(ctx, by, "app.save", "app", key, data); err != nil {
			return err
		}
		if in.Access != nil || in.Team != nil {
			if err := s.offerBack(ctx, by, a); err != nil {
				return err
			}
		}
		return s.S.PutApp(ctx, a)
	})
	if err != nil {
		return nil, err
	}
	s.flushApps(ctx)
	return out, nil
}

// namesInApp puts names where a caller wrote ids: a definition, its releases
// and its packs hold names.
func (s *Service) namesInApp(ctx context.Context, c *store.AppContent) {
	kinds := map[string]string{"dashboard": store.KindDashboard, "page": store.KindScreen, "report": store.KindReport, "new": store.KindProcess, "service": store.KindProcess}
	name := func(kind string, ref *string) {
		if k := kinds[kind]; k != "" {
			*ref = s.KeyOr(ctx, k, *ref)
		}
	}
	for i := range c.Menu {
		name(c.Menu[i].Kind, &c.Menu[i].Ref)
	}
	for i := range c.Homes {
		name(c.Homes[i].Kind, &c.Homes[i].Ref)
	}
	if c.Site == nil {
		return
	}
	name("page", &c.Site.Home)
	for i := range c.Site.Pages {
		name("page", &c.Site.Pages[i].Key)
	}
	for i := range c.Site.Menu {
		name(c.Site.Menu[i].Kind, &c.Site.Menu[i].To)
	}
}

// offerBack gives work held by people who may no longer open the app back to
// the role it is for, so that it does not wait for somebody who cannot do it.
func (s *Service) offerBack(ctx context.Context, by Actor, a *store.App) error {
	ws, err := s.S.ListWork(ctx, store.WorkFilter{App: a.Key, Status: []store.WorkStatus{store.WorkClaimed}})
	if err != nil {
		return err
	}
	stays := func(u *store.UserProfile) bool {
		return mayOpen(a, u.ID, u.Roles, s.Now()) || superuser(s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}))
	}
	sortByID(ws)
	for _, w := range ws {
		if w.Extra != nil {
			if w, err = s.workNow(ctx, w.ID); err != nil {
				return err
			}
		}
		if w.App != a.Key || w.Over() || w.Assignee == "" || w.Fixed || w.Role == "" || w.Test {
			continue
		}
		if u, err := s.S.GetUser(ctx, w.Assignee); err == nil && stays(u) {
			continue
		}
		if w, err = s.asListed(ctx, w); err != nil {
			return err
		} else if w == nil {
			continue
		}
		from := w.Assignee
		w.Assignee, w.Status = "", store.WorkOpen
		if err := s.audit(ctx, by, "work.release", "case", w.CaseID, map[string]any{"work": w.ID, "from": from}); err != nil {
			return err
		}
		if err := s.putWork(ctx, w); err != nil {
			return err
		}
		s.tellAgain(ctx, w, stays) // what is live still knows the access from before
	}
	return nil
}

func (s *Service) nameOf(ctx context.Context, user string) string {
	if u, err := s.S.GetUser(ctx, user); err == nil && u.Name != "" {
		return u.Name
	}
	return firstNonEmpty(s.svcName(ctx, user), user)
}

// cleanContent refuses content that could not work at all; what is merely
// unfinished is told by CheckApp.
func cleanContent(c *store.AppContent) error {
	c.Screens, c.Dashboards, c.Reports, c.Views = nil, nil, nil, nil
	if strings.TrimSpace(c.Name.String()) == "" {
		return invalid("an app needs a name")
	}
	if len([]rune(c.Short.Th)) > 40 || len([]rune(c.Short.En)) > 40 {
		return invalid("the short name of an app has at most 40 letters")
	}
	if err := cleanLists(c); err != nil {
		return err
	}
	if err := cleanSite(c.Site); err != nil {
		return err
	}
	if err := cleanLinked(c); err != nil {
		return err
	}
	roles, seen := map[string]bool{}, map[string]bool{}
	for _, r := range c.Roles {
		if r.Key == "" || r.Key == "*" || strings.Contains(r.Key, ":") {
			return invalid("%q cannot be the name of a role", r.Key)
		}
		if roles[r.Key] {
			return invalid("the role %q is there twice", r.Key)
		}
		roles[r.Key] = true
	}
	for i, p := range c.Parts {
		if x := c.Parts[i].Theme; x != nil {
			x.Product, x.Org, x.Logo, x.Footer = "", "", "", "" // those are the app's
			if err := checkTheme(x); err != nil {
				return err
			}
		}
		if seen[p.Process] {
			return invalid("%q is in the app twice", p.Process)
		}
		seen[p.Process] = true
		if len(p.Prefix) > 20 || strings.ContainsAny(p.Prefix, " /?#%") {
			return invalid("the prefix of case numbers has at most 20 characters without spaces")
		}
		for _, r := range p.Rules {
			if r.Role != "*" && !roles[r.Role] {
				return invalid("the app has no role %q", r.Role)
			}
			if !slices.Contains([]string{"", "org", "below", "all"}, r.See) {
				return invalid("unknown reach %q", r.See)
			}
			if err := checkWithout(r.Without); err != nil {
				return err
			}
		}
	}
	if err := cleanDatasets(c.Datasets); err != nil {
		return err
	}
	keys := map[string]bool{}
	for i := range c.Menu {
		m := &c.Menu[i]
		if m.Key == "" || keys[m.Key] {
			m.Key = "m" + strconv.Itoa(i+1)
			for keys[m.Key] {
				m.Key += "x"
			}
		}
		keys[m.Key] = true
		if m.Icon != "" && !iconName.MatchString(m.Icon) {
			return invalid("%q is not the name of an icon", m.Icon)
		}
		if m.Kind == "link" && !safeLink(m.Ref) {
			return invalid("the link of %q must start with https:// or /", m.Label.String())
		}
	}
	if c.Theme != nil {
		c.Theme.Product, c.Theme.Org = "", "" // an app has its own name
		if err := checkTheme(c.Theme); err != nil {
			return err
		}
	}
	if c.Notice != nil && c.Notice.URL != "" && !safeLink(c.Notice.URL) {
		return invalid("the address of the privacy notice must start with https:// or /")
	}
	return nil
}

func safeLink(l string) bool {
	if l == "" {
		return true
	}
	u, err := url.Parse(l)
	if err != nil {
		return false
	}
	if u.Scheme == "" {
		return u.Host == "" && strings.HasPrefix(l, "/") && !strings.HasPrefix(l, "/\\")
	}
	return (u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "mailto" || u.Scheme == "tel")
}

// PauseApp closes an app for everyone but those who look after it, or opens
// it again. Its cases stay.
func (s *Service) PauseApp(ctx context.Context, by Actor, key string, paused bool) (*store.App, error) {
	var a *store.App
	err := s.S.Tx(ctx, func(ctx context.Context) (err error) {
		if a, err = s.S.LockApp(ctx, key); err != nil {
			return err
		}
		if !mayOwn(by, a) {
			return ErrForbidden
		}
		if a.Live == 0 {
			return conflict("the app was never published")
		}
		a.Status = "live"
		act := "app.open"
		if paused {
			a.Status, act = "paused", "app.pause"
		}
		a.Rev++
		if err := s.audit(ctx, by, act, "app", key, nil); err != nil {
			return err
		}
		return s.S.PutApp(ctx, a)
	})
	s.flushApps(ctx)
	if err != nil {
		return nil, err
	}
	return a, nil
}

// DeleteApp removes an app that never had a case.
func (s *Service) DeleteApp(ctx context.Context, by Actor, key string) error {
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key)
		if err != nil {
			return err
		}
		if !mayOwn(by, a) {
			return ErrForbidden
		}
		if n, err := s.S.AppCases(ctx, key, ""); err != nil {
			return err
		} else if n > 0 {
			return conflict("the app has cases: close it instead")
		}
		if err := s.audit(ctx, by, "app.delete", "app", key, map[string]any{"name": a.Draft.Name.String()}); err != nil {
			return err
		}
		// another app may get this address one day: what was let into this one is not let into that
		if err := s.S.Lock(ctx, "svcacct:"+key); err != nil {
			return err
		}
		l, err := docs[ServiceAccount](ctx, s, "svcacct", key+"/")
		if err != nil {
			return err
		}
		for _, x := range l {
			if err := s.S.DeleteDoc(ctx, "svcacct", x.key()); err != nil {
				return err
			}
		}
		if err := s.dropDomains(ctx, key); err != nil {
			return err
		}
		if err := s.forgetLinked(ctx, by, key); err != nil {
			return err
		}
		return s.S.DeleteApp(ctx, key)
	})
	s.flushApps(ctx)
	s.flushIDs(ctx, store.KindApp)
	return err
}

// ---- roles and places a flow needs

// PartNeeds is what a case type asks of an app.
type PartNeeds struct {
	Roles    []string `json:"roles"`
	Children []string `json:"children"` // case types it opens
	Screens  []string `json:"-"`
	// for a service on the web: why it cannot be one, or the questions of the
	// form that take a line of text
	NoPublic string      `json:"noPublic,omitempty"`
	Lines    []FieldName `json:"lines,omitempty"`
}

type FieldName struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Needs reads the roles, the child case types and the screens of a version.
func (s *Service) Needs(ctx context.Context, versionID string) (*PartNeeds, error) {
	p, v, err := s.Process(ctx, versionID)
	if err != nil {
		return nil, err
	}
	roles, kids, screens := map[string]bool{}, map[string]bool{}, map[string]bool{}
	add := func(m map[string]bool, xs ...string) {
		for _, x := range xs {
			if x = strings.TrimSpace(x); x != "" && !strings.HasPrefix(x, "cm:") && !strings.HasPrefix(x, "${") && x != EveryoneRole {
				m[x] = true
			}
		}
	}
	steps, err := s.Steps(ctx, versionID)
	if err != nil {
		return nil, err
	}
	for _, st := range steps {
		add(roles, st.Role)
	}
	binds, err := s.S.GetBindings(ctx, versionID)
	if err != nil {
		return nil, err
	}
	for _, b := range binds {
		add(roles, b.Role)
		if b.Route != nil {
			add(roles, b.Route.FallbackRole)
		}
		if b.ScreenKey != "" {
			screens[b.ScreenKey] = true
		}
	}
	for _, n := range p.Nodes {
		if n.CalledElem != "" {
			add(kids, n.CalledElem)
		}
		if g, err := panelRoles(n); err == nil {
			add(roles, g...)
		}
	}
	if v.Model != nil {
		for _, a := range v.Model.Actions {
			add(roles, a.Roles...)
			if a.Kind == "child" {
				add(kids, a.Target)
			}
		}
		if x := v.Model.Reopen; x != nil {
			add(roles, x.Roles...)
		}
		if x := v.Model.Extra; x != nil {
			add(roles, x.Roles...)
			for _, t := range x.Templates {
				if t.Who.Kind == "role" {
					add(roles, t.Who.Value)
				}
			}
		}
	}
	return &PartNeeds{Roles: keysOf(roles), Children: keysOf(kids), Screens: keysOf(screens)}, nil
}

func panelRoles(n *bpmn.Node) ([]string, error) {
	g, err := engine.PanelOf(n)
	if err != nil || g == nil {
		return nil, err
	}
	out := []string{g.Role}
	if g.Chair != "" {
		out = append(out, g.Chair)
	}
	for _, l := range g.Levels {
		out = append(out, l.Role)
	}
	return out, nil
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// VersionUse is an app that uses a version of a case type.
type VersionUse struct {
	AppID     string     `json:"appId,omitempty"`
	App       string     `json:"app"`
	Name      store.Text `json:"name"`
	VersionID string     `json:"versionId"`
	VersionNo int        `json:"versionNo"`
	Live      bool       `json:"live"` // in the release in use, else only in the draft
}

// ProcessUses tells which apps use a case type.
func (s *Service) ProcessUses(ctx context.Context, processKey string) ([]VersionUse, error) {
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	out := []VersionUse{}
	for _, a := range as {
		add := func(c *store.AppContent, live bool) {
			for _, p := range c.Parts {
				if p.Process != processKey {
					continue
				}
				for _, x := range p.Each() {
					u := VersionUse{AppID: a.ID, App: a.Key, Name: c.Name, VersionID: x.VersionID, VersionNo: x.VersionNo, Live: live}
					if !slices.ContainsFunc(out, func(o VersionUse) bool { return o.App == u.App && o.VersionID == u.VersionID }) {
						out = append(out, u)
					}
				}
			}
		}
		if a.Live > 0 {
			r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
			if err != nil {
				return nil, err
			}
			add(&r.Content, true)
		}
		add(&a.Draft, false)
	}
	return out, nil
}

func partOf(c *store.AppContent, processKey string) *store.AppPart {
	for i := range c.Parts {
		if c.Parts[i].Process == processKey {
			return &c.Parts[i]
		}
	}
	return nil
}

// VersionUses tells which live apps start cases on a version.
func (s *Service) VersionUses(ctx context.Context, versionID string) ([]VersionUse, error) {
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	us, err := s.ProcessUses(ctx, v.ProcessKey)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(us, func(u VersionUse) bool { return !u.Live || u.VersionID != versionID }), nil
}

// ---- the check before publishing

// CheckApp says what has to be put right before an app can be published
// (errors) and what one should look at (warnings).
func (s *Service) CheckApp(ctx context.Context, a *store.App, c *store.AppContent) ([]store.AppCheck, error) {
	out := []store.AppCheck{}
	say := func(level, code, tab string, kv ...string) {
		args := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			args[kv[i]] = kv[i+1]
		}
		out = append(out, store.AppCheck{Level: level, Code: code, Tab: tab, Args: args})
	}
	if len(c.Parts)+len(c.Linked) == 0 {
		say("error", "no-parts", "parts")
	}
	roles := map[string]*store.AppRole{}
	for i := range c.Roles {
		roles[c.Roles[i].Key] = &c.Roles[i]
	}
	used := map[string]bool{}
	name := func(key string) string {
		if p, err := s.S.GetProcess(ctx, key); err == nil && p.Name != "" {
			return p.Name
		}
		return key
	}
	for _, p := range eachVersion(c) {
		v, err := s.S.GetVersion(ctx, p.VersionID)
		if err != nil {
			say("error", "part-missing", "parts", "part", name(p.Process))
			continue
		}
		if v.Status != store.Published && v.Status != store.Deprecated {
			args := []string{"part", name(p.Process), "no", strconv.Itoa(v.No), "process", p.Process, "version", v.ID}
			if v.Status == store.Archived {
				say("error", "part-archived", "parts", args...)
			} else if err := s.checkRunnable(ctx, v); err != nil {
				say("error", "part-broken", "parts", append(args, "why", why(err))...)
			} else {
				say("warning", "part-unpublished", "parts", args...) // goes with the release
			}
		} else if v.Status == store.Deprecated {
			say("warning", "part-old", "parts", "part", name(p.Process), "no", strconv.Itoa(v.No))
		}
		if p.Public != nil {
			if _, err := s.publicForm(ctx, v.ID); err != nil {
				say("error", "public-form", "parts", "part", name(p.Process), "why", why(err))
			}
		}
		if v.Model != nil {
			var bare []string
			for _, f := range v.Model.Data {
				if f.Personal != "" && f.Purpose == "" {
					bare = append(bare, firstNonEmpty(f.Label, f.Key))
				}
			}
			if len(bare) > 0 {
				say("warning", "no-purpose", "parts", "part", name(p.Process), "fields", strings.Join(bare, ", "))
			}
		}
		need, err := s.Needs(ctx, v.ID)
		if err != nil {
			return nil, err
		}
		for _, r := range need.Roles {
			used[r] = true
			if roles[r] == nil {
				say("error", "role-missing", "roles", "role", r, "part", name(p.Process))
			}
		}
		for _, k := range need.Children {
			if partOf(c, k) == nil {
				say("error", "child-missing", "parts", "part", name(p.Process), "child", name(k), "process", k)
			}
		}
	}
	for _, p := range c.Parts {
		if !slices.ContainsFunc(p.Rules, func(r store.AppPartRule) bool { return r.Create }) && !s.isChild(ctx, c, p.Process) {
			say("error", "nobody-creates", "parts", "part", name(p.Process))
		}
		s.checkPick(ctx, p, name(p.Process), say)
	}
	taken, err := s.prefixes(ctx, a.Key)
	if err != nil {
		return nil, err
	}
	for i, p := range c.Parts {
		pre := strings.ToUpper(p.Prefix)
		if pre == "" {
			continue
		}
		for _, q := range c.Parts[:i] {
			taken[strings.ToUpper(q.Prefix)] = q.Process
		}
		if by := taken[pre]; by != "" && by != p.Process {
			say("warning", "prefix-taken", "parts", "part", name(p.Process), "other", name(by), "prefix", p.Prefix)
		}
	}
	if a.Live > 0 {
		if err := s.checkDropped(ctx, a, c, say); err != nil {
			return nil, err
		}
	}
	for _, r := range c.Roles {
		held := len(r.Roles) > 0 || slices.ContainsFunc(a.Access.Members, func(m store.AppMember) bool { return contains(m.Roles, r.Key) })
		if !held {
			level := "warning"
			if used[r.Key] {
				level = "error"
			}
			say(level, "role-empty", "roles", "role", firstNonEmpty(r.Name.String(), r.Key))
		}
	}
	ds, err := s.S.ListDashboards(ctx)
	if err != nil {
		return nil, err
	}
	place := func(kind, ref, label, tab string) {
		switch kind {
		case "home", "work", "cases", "news", "documents":
		case "calendar":
			if ref != "" && s.S.GetDoc(ctx, "plan", ref, &Plan{}) != nil {
				say("error", "menu-broken", tab, "entry", label)
			}
		case "list":
			if listOf(c, ref) == nil {
				say("error", "menu-broken", tab, "entry", label)
			}
		case "new":
			if partOf(c, ref) == nil {
				say("error", "menu-broken", tab, "entry", label)
			}
		case "dashboard":
			if !slices.ContainsFunc(ds, func(d *store.Dashboard) bool { return d.ID == ref }) {
				say("error", "menu-broken", tab, "entry", label)
			}
		case "report":
			if t, err := s.findReport(ctx, ref); err != nil || t.Kind == documentKind && t.Live == 0 {
				say("error", "menu-broken", tab, "entry", label)
			}
		case "page":
			if _, err := s.S.GetScreen(ctx, ref); err != nil {
				say("error", "menu-broken", tab, "entry", label)
			}
		case "link":
			if ref == "" || !safeLink(ref) {
				say("error", "menu-broken", tab, "entry", label)
			}
		default:
			say("error", "menu-broken", tab, "entry", label)
		}
	}
	for i := range c.Datasets {
		d := &c.Datasets[i]
		if s.datasetProblem(ctx, c, d) != nil {
			say("error", "data-broken", "data", "entry", d.Name)
		} else if d.Open != nil {
			if bad, err := s.openProblem(ctx, d); err != nil {
				return nil, err
			} else if bad != "" {
				say("error", "data-closed", "data", "entry", d.Name, "column", bad)
			}
		}
		for _, r := range d.Roles {
			if roles[r] == nil {
				say("error", "data-broken", "data", "entry", d.Name)
			}
		}
	}
	if len(c.Menu) == 0 {
		say("error", "no-menu", "menu")
	}
	canCreate := func(part string, rs []string) bool {
		p := partOf(c, part)
		return p == nil || slices.ContainsFunc(p.Rules, func(r store.AppPartRule) bool {
			return r.Create && (r.Role == "*" || len(rs) == 0 || contains(rs, r.Role))
		})
	}
	for i, m := range c.Menu {
		label := firstNonEmpty(m.Label.String(), strconv.Itoa(i+1))
		if m.Label.String() == "" {
			say("error", "menu-unnamed", "menu", "entry", label)
		}
		place(m.Kind, m.Ref, label, "menu")
		if len(m.Roles) > 0 && !slices.ContainsFunc(m.Roles, func(r string) bool { return roles[r] != nil }) {
			say("error", "menu-nobody", "menu", "entry", label)
		}
		if m.Kind == "new" && !canCreate(m.Ref, m.Roles) {
			say("error", "menu-cannot-create", "menu", "entry", label)
		}
		if m.Count != "" && !contains([]string{"none", "work", "own"}, m.Count) && listOf(c, m.Count) == nil {
			say("error", "menu-count", "menu", "entry", label)
		}
	}
	for i, h := range c.Homes {
		place(h.Kind, h.Ref, strconv.Itoa(i+1), "menu")
	}
	if !a.Access.Everyone && len(a.Access.Roles) == 0 && len(a.Access.Members) == 0 {
		say("error", "nobody-enters", "access")
	} else if !a.Access.Everyone {
		told := map[string]bool{}
		for _, r := range c.Roles {
			for _, x := range r.Roles { // has a role in the app but cannot open it
				if !told[x] && !contains(a.Access.Roles, x) {
					told[x] = true
					say("warning", "role-outside", "access", "role", x)
				}
			}
		}
	}
	if len(c.Parts)+len(c.Linked) > 0 && !slices.ContainsFunc(out, func(x store.AppCheck) bool { return x.Code == "part-missing" }) {
		scs, err := s.appScreens(ctx, c)
		if err != nil {
			return nil, err
		}
		for _, sc := range scs {
			for _, ref := range dashRefs(sc.Layout) {
				if !slices.ContainsFunc(ds, func(d *store.Dashboard) bool { return d.ID == ref }) {
					say("error", "page-dashboard", "menu", "page", sc.Name)
				}
			}
			for _, ref := range listRefs(sc.Layout) {
				if listOf(c, ref) == nil && s.sharedList(ctx, ref) == nil {
					say("error", "page-list", "menu", "page", sc.Name)
				}
			}
		}
	}
	if err := s.checkLinked(ctx, a, c, say); err != nil {
		return nil, err
	}
	s.checkSite(ctx, c, say)
	if err := s.checkUnfilled(ctx, c, say); err != nil {
		return nil, err
	}
	if c.Notice == nil || (strings.TrimSpace(c.Notice.Body.String()) == "" && c.Notice.URL == "") {
		say("error", "no-notice", "notice")
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Level == "error" && out[j].Level != "error" })
	return out, nil
}

// prefixes tells which case type starts its case numbers with what, outside
// apps and in every other app: two case types with the same prefix would give
// out the same number.
func (s *Service) prefixes(ctx context.Context, but string) (map[string]string, error) {
	out := map[string]string{}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		out[strings.ToUpper(firstNonEmpty(p.NumberPrefix, p.Key))] = p.Key
	}
	for key, la := range s.liveApps(ctx) {
		for _, p := range la.content.Parts {
			if key != but && p.Prefix != "" {
				out[strings.ToUpper(p.Prefix)] = p.Process
			}
		}
	}
	return out, nil
}

// checkDropped tells which roles and micro apps in use the content leaves out
// while cases are running.
func (s *Service) checkDropped(ctx context.Context, a *store.App, c *store.AppContent, say func(level, code, tab string, args ...string)) error {
	r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
	if err != nil {
		return err
	}
	no := false
	running := func(process string) (bool, error) {
		cs, err := s.S.FindCases(ctx, store.CaseFilter{App: a.Key, ProcessKey: process, Status: "running", Test: &no, Limit: 1})
		return len(cs) > 0, err
	}
	any, err := running("")
	if err != nil || !any {
		return err
	}
	for _, x := range r.Content.Roles {
		if !slices.ContainsFunc(c.Roles, func(y store.AppRole) bool { return y.Key == x.Key }) {
			say("warning", "role-dropped", "roles", "role", firstNonEmpty(x.Name.String(), x.Key))
		}
	}
	for _, p := range r.Content.Parts {
		if partOf(c, p.Process) != nil {
			continue
		}
		if is, err := running(p.Process); err != nil {
			return err
		} else if is {
			label := p.Process
			if d, err := s.S.GetProcess(ctx, p.Process); err == nil {
				label = d.Name
			}
			say("warning", "part-dropped", "parts", "part", label)
		}
	}
	return nil
}

// isChild reports whether another part of the app opens cases of a type.
func (s *Service) isChild(ctx context.Context, c *store.AppContent, processKey string) bool {
	for _, p := range eachVersion(c) {
		if n, err := s.Needs(ctx, p.VersionID); err == nil && p.Process != processKey && contains(n.Children, processKey) {
			return true
		}
	}
	return false
}

// ---- releases

// freeze copies what the app shows but does not own itself: pages, the
// screens of its steps and dashboards.
func (s *Service) freeze(ctx context.Context, c store.AppContent) (store.AppContent, error) {
	c.Screens, c.Dashboards, c.Reports, c.Views = nil, nil, nil, nil
	dashes := map[string]bool{}
	for _, m := range c.Menu {
		dashes[m.Ref] = dashes[m.Ref] || m.Kind == "dashboard"
	}
	for _, h := range c.Homes {
		dashes[h.Ref] = dashes[h.Ref] || h.Kind == "dashboard"
	}
	scs, err := s.appScreens(ctx, &c)
	if err != nil {
		return c, err
	}
	for _, sc := range scs {
		c.Screens = append(c.Screens, *sc)
		for _, ref := range dashRefs(sc.Layout) {
			dashes[ref] = true
		}
		for _, ref := range listRefs(sc.Layout) {
			if v := s.sharedList(ctx, ref); v != nil && listOf(&c, ref) == nil {
				c.Views = append(c.Views, *v)
			}
		}
	}
	ds, err := s.S.ListDashboards(ctx)
	if err != nil {
		return c, err
	}
	for _, d := range ds {
		if dashes[d.ID] {
			d.Draft = nil // people see it once it is approved
			c.Dashboards = append(c.Dashboards, *d)
		}
	}
	if c.Reports, err = s.frozenReports(ctx, c.Menu, c.Parts); err != nil {
		return c, err
	}
	return c, nil
}

func errorsIn(cs []store.AppCheck) int {
	n := 0
	for _, c := range cs {
		if c.Level == "error" {
			n++
		}
	}
	return n
}

// RequestRelease copies the draft and asks for its approval. From then on the
// copy does not change.
func (s *Service) RequestRelease(ctx context.Context, by Actor, key, note string) (*store.AppRelease, error) {
	s.lookAgain(ctx, by, key)
	var out *store.AppRelease
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key)
		if err != nil {
			return err
		}
		if !s.mayDesign(by, a) {
			return ErrForbidden
		}
		rs, err := s.S.ListAppReleases(ctx, key)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if r.Status == "requested" {
				return conflict("release %d already waits for approval", r.No)
			}
		}
		checks, err := s.CheckApp(ctx, a, &a.Draft)
		if err != nil {
			return err
		}
		if n := errorsIn(checks); n > 0 {
			return invalid("%d thing(s) have to be put right before publishing", n)
		}
		c, err := s.freeze(ctx, a.Draft)
		if err != nil {
			return err
		}
		sent, err := s.submitParts(ctx, by, c)
		if err != nil {
			return err
		}
		marks, err := s.marks(ctx, c)
		if err != nil {
			return err
		}
		a.Last++
		a.Rev++
		out = &store.AppRelease{App: key, No: a.Last, Status: "requested", Note: strings.TrimSpace(note), Content: c,
			Checks: checks, RequestedBy: by.ID, RequestedAt: s.Now(), Submitted: sent, Marks: marks}
		if err := s.S.PutApp(ctx, a); err != nil {
			return err
		}
		if err := s.S.PutAppRelease(ctx, out); err != nil {
			return err
		}
		for _, d := range a.Team {
			if d.Duty == "approver" && d.User != by.ID {
				s.notify(ctx, d.User, "release", a.Draft.Name.String()+" "+strconv.Itoa(out.No), "/designer/apps/"+key+"?tab=publish")
			}
		}
		return s.audit(ctx, by, "app.request", "app", key, map[string]any{"release": out.No, "note": out.Note})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) AppRelease(ctx context.Context, by Actor, key string, no int) (*store.AppRelease, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, err
	}
	if !s.mayDesign(by, a) && !s.mayDecide(by, a) && !by.duty(a, "auditor", "dpo") {
		return nil, ErrForbidden
	}
	return s.S.GetAppRelease(ctx, key, no)
}

// DecideRelease approves a release, which puts it to use at once, or refuses
// it. Whoever asked for it may only withdraw it, unless the organisation lets
// one person do both.
func (s *Service) DecideRelease(ctx context.Context, by Actor, key string, no int, approve bool, reason string) (*store.AppRelease, error) {
	var out *store.AppRelease
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key)
		if err != nil {
			return err
		}
		r, err := s.S.GetAppRelease(ctx, key, no)
		if err != nil {
			return err
		}
		own := r.RequestedBy == by.ID
		if !s.mayDecide(by, a) && !(own && !approve) {
			return ErrForbidden
		}
		if r.Status != "requested" {
			return conflict("release %d was decided already", no)
		}
		now := s.Now()
		r.DecidedBy, r.DecidedAt, r.Reason = by.ID, &now, strings.TrimSpace(reason)
		if !approve {
			if r.Reason == "" && !own {
				return invalid("say why the release is refused")
			}
			r.Status = "refused"
			if err := s.returnParts(ctx, by, r); err != nil {
				return err
			}
			if err := s.S.PutAppRelease(ctx, r); err != nil {
				return err
			}
			if !own {
				s.notify(ctx, r.RequestedBy, "release", a.Draft.Name.String()+" "+strconv.Itoa(no), "/designer/apps/"+key+"?tab=publish")
			}
			out = r
			return s.audit(ctx, by, "app.refuse", "app", key, map[string]any{"release": no, "reason": r.Reason})
		}
		if own {
			if !s.soloPublish(ctx) {
				return fmt.Errorf("%w: somebody else has to approve the release you asked for", ErrForbidden)
			}
			r.Solo = true
		}
		// what is approved is what was sent for approval
		if now, err := s.marks(ctx, r.Content); err != nil {
			return err
		} else {
			for _, p := range eachVersion(&r.Content) {
				if was := r.Marks[p.VersionID]; was != "" && was != now[p.VersionID] {
					return conflict("version %d of %s was changed after the release was sent for approval: refuse the release and send it again", p.VersionNo, p.Process)
				}
			}
		}
		if err := s.publishParts(ctx, by, r.Content); err != nil {
			return err
		}
		if err := s.goLive(ctx, a, r); err != nil {
			return err
		}
		out = r
		return s.audit(ctx, by, "app.publish", "app", key, map[string]any{"release": no, "requestedBy": r.RequestedBy, "solo": r.Solo})
	})
	s.flushApps(ctx)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// A micro app that is not published yet goes the same way as the release that
// holds it: submitted, approved and published with it, so that one approval is
// enough. Who may do so, and that nobody approves a flow of their own, is
// decided by Transition as for a flow on its own.
func (s *Service) submitParts(ctx context.Context, by Actor, c store.AppContent) (sent []string, err error) {
	err = s.eachPart(ctx, c, func(p store.AppPart, v *store.Version) error {
		if v.Status != store.Draft {
			return nil
		}
		_, err := s.Transition(ctx, by, v.ID, "submit")
		if errors.Is(err, ErrForbidden) {
			return fmt.Errorf("%w: version %d of %s is a draft; only a designer of the organisation can send it for approval", ErrForbidden, v.No, p.Process)
		}
		sent = append(sent, v.ID)
		return err
	})
	return sent, err
}

// marks are checksums of the flow, the data and the steps of each part.
func (s *Service) marks(ctx context.Context, c store.AppContent) (map[string]string, error) {
	out := map[string]string{}
	return out, s.eachPart(ctx, c, func(p store.AppPart, v *store.Version) error {
		bs, err := s.S.GetBindings(ctx, v.ID)
		if err != nil {
			return err
		}
		sort.Slice(bs, func(i, j int) bool { return bs[i].NodeID < bs[j].NodeID })
		b, err := json.Marshal([]any{v.BPMN, v.Model, bs})
		out[v.ID] = checksum(string(b))
		return err
	})
}

// waitingFor are the other releases that wait for approval with a version.
func (s *Service) waitingFor(ctx context.Context, versionID string, but *store.AppRelease) ([]*store.AppRelease, error) {
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	var out []*store.AppRelease
	for _, a := range as {
		rs, err := s.S.ListAppReleases(ctx, a.Key)
		if err != nil {
			return nil, err
		}
		for _, x := range rs {
			if x.Status != "requested" || (but != nil && x.App == but.App && x.No == but.No) {
				continue
			}
			r, err := s.S.GetAppRelease(ctx, x.App, x.No)
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(r.Content.Parts, func(p store.AppPart) bool { return p.Uses(versionID) }) {
				out = append(out, r)
			}
		}
	}
	return out, nil
}

func (s *Service) publishParts(ctx context.Context, by Actor, c store.AppContent) error {
	return s.eachPart(ctx, c, func(p store.AppPart, v *store.Version) error {
		var steps []string
		switch v.Status {
		case store.InReview:
			steps = []string{"approve", "publish"}
		case store.Approved:
			steps = []string{"publish"}
		}
		for _, x := range steps {
			_, err := s.Transition(ctx, by, v.ID, x)
			if errors.Is(err, ErrForbidden) {
				return fmt.Errorf("%w: version %d of %s has to be approved by an approver of the organisation who did not make it", ErrForbidden, v.No, p.Process)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// returnParts opens what was submitted with a refused release for changes.
// What somebody else sent for review stays there, and what another release
// waits with goes back when that one is refused.
func (s *Service) returnParts(ctx context.Context, by Actor, r *store.AppRelease) error {
	return s.eachPart(ctx, r.Content, func(p store.AppPart, v *store.Version) error {
		if v.Status != store.InReview || !contains(r.Submitted, v.ID) {
			return nil
		}
		others, err := s.waitingFor(ctx, v.ID, r)
		if err != nil {
			return err
		}
		if len(others) > 0 {
			others[0].Submitted = append(others[0].Submitted, v.ID)
			return s.S.PutAppRelease(ctx, others[0])
		}
		v.Status = store.Draft
		if err := s.audit(ctx, by, "version.reject", "version", v.ID, map[string]any{"no": v.No, "status": v.Status}); err != nil {
			return err
		}
		return s.S.PutVersion(ctx, v)
	})
}

func (s *Service) eachPart(ctx context.Context, c store.AppContent, f func(store.AppPart, *store.Version) error) error {
	for _, p := range eachVersion(&c) {
		v, err := s.S.GetVersion(ctx, p.VersionID)
		if err != nil {
			return err
		}
		if err := f(p, v); err != nil {
			return err
		}
	}
	return nil
}

// goLive makes a release the one in use. The versions it names may have been
// archived since, so they are looked at again.
func (s *Service) goLive(ctx context.Context, a *store.App, r *store.AppRelease) error {
	for _, p := range eachVersion(&r.Content) {
		v, err := s.S.GetVersion(ctx, p.VersionID)
		if err != nil || (v.Status != store.Published && v.Status != store.Deprecated) {
			return conflict("version %d of %s cannot be used any more", p.VersionNo, p.Process)
		}
	}
	if a.Live > 0 && a.Live != r.No {
		old, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
		if err != nil {
			return err
		}
		if err := s.keepOld(ctx, a, &old.Content, &r.Content); err != nil {
			return err
		}
		old.Status = "replaced"
		if err := s.S.PutAppRelease(ctx, old); err != nil {
			return err
		}
	}
	r.Status = "live"
	a.Live = r.No
	if a.Status == "draft" {
		a.Status = "live"
	}
	a.Rev++
	if err := s.S.PutAppRelease(ctx, r); err != nil {
		return err
	}
	return s.S.PutApp(ctx, a)
}

// keepOld remembers the roles and the case types that running cases still
// need, though the release now taken into use does not have them.
func (s *Service) keepOld(ctx context.Context, a *store.App, was, now *store.AppContent) error {
	roles := append(slices.Clone(was.Roles), a.OldRoles...)
	parts := append(slices.Clone(was.Parts), a.OldParts...)
	a.OldRoles, a.OldParts = nil, nil
	no := false
	cs, err := s.S.FindCases(ctx, store.CaseFilter{App: a.Key, Status: "running", Test: &no, Limit: 1})
	if err != nil || len(cs) == 0 {
		return err
	}
	has := func(k string) func(store.AppRole) bool { return func(r store.AppRole) bool { return r.Key == k } }
	for _, r := range roles {
		if !slices.ContainsFunc(now.Roles, has(r.Key)) && !slices.ContainsFunc(a.OldRoles, has(r.Key)) {
			a.OldRoles = append(a.OldRoles, r)
		}
	}
	for _, p := range parts {
		if partOf(now, p.Process) != nil || slices.ContainsFunc(a.OldParts, func(x store.AppPart) bool { return x.Process == p.Process }) {
			continue
		}
		cs, err := s.S.FindCases(ctx, store.CaseFilter{App: a.Key, ProcessKey: p.Process, Test: &no, Limit: 1})
		if err != nil {
			return err
		}
		if len(cs) > 0 {
			a.OldParts = append(a.OldParts, p)
		}
	}
	return nil
}

// GoBack puts an earlier release to use again. New cases run on its versions;
// cases that were opened meanwhile stay on theirs.
func (s *Service) GoBack(ctx context.Context, by Actor, key string, no int, reason string) (*store.AppRelease, error) {
	var out *store.AppRelease
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key)
		if err != nil {
			return err
		}
		if !s.mayDecide(by, a) {
			return ErrForbidden
		}
		if strings.TrimSpace(reason) == "" {
			return invalid("say why the app goes back to release %d", no)
		}
		r, err := s.S.GetAppRelease(ctx, key, no)
		if err != nil {
			return err
		}
		if r.Status != "replaced" {
			return conflict("release %d was never in use", no)
		}
		from := a.Live
		r.Reason = strings.TrimSpace(reason)
		if err := s.goLive(ctx, a, r); err != nil {
			return err
		}
		out = r
		return s.audit(ctx, by, "app.back", "app", key, map[string]any{"release": no, "from": from, "reason": r.Reason})
	})
	s.flushApps(ctx)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AdoptCases moves the cases of a case type that belong to no app into this one.
func (s *Service) AdoptCases(ctx context.Context, by Actor, key, processKey string) (int, error) {
	n := 0
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key)
		if err != nil {
			return err
		}
		if !by.Has(RoleAdmin) {
			return fmt.Errorf("%w: only an administrator moves cases into an app", ErrForbidden)
		}
		if a.Live == 0 {
			return conflict("publish the app first")
		}
		r, err := s.S.GetAppRelease(ctx, key, a.Live)
		if err != nil {
			return err
		}
		if partOf(&r.Content, processKey) == nil {
			return invalid("%s is not part of this app", processKey)
		}
		var roles []string
		for _, x := range r.Content.Roles {
			roles = append(roles, x.Key)
		}
		if n, err = s.S.AdoptCases(ctx, key, processKey, appRolePrefix+key+":", roles); err != nil {
			return err
		}
		return s.audit(ctx, by, "app.adopt", "app", key, map[string]any{"process": processKey, "cases": n})
	})
	return n, err
}
