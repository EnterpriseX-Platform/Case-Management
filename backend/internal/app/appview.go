package app

// What people see of an app: its menu, first page, name and look, as far as
// their roles in it go.

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// AppView is an app as one person sees it.
type AppView struct {
	ID          string           `json:"id,omitempty"`
	Key         string           `json:"key"`
	Name        store.Text       `json:"name"`
	Short       store.Text       `json:"short,omitzero"`
	Description string           `json:"description,omitempty"`
	Release     int              `json:"release"`
	Preview     bool             `json:"preview,omitempty"`
	Paused      bool             `json:"paused,omitempty"`
	Menu        []store.AppMenu  `json:"menu"`
	Home        *store.AppHome   `json:"home,omitempty"`
	Parts       []AppPartView    `json:"parts"`
	Roles       []store.AppRole  `json:"roles"` // the roles the person has here
	Theme       *store.Theme     `json:"theme,omitempty"`
	Notice      *store.AppNotice `json:"notice,omitempty"`
	MayEdit     bool             `json:"mayEdit,omitempty"`
	AllRoles    []store.AppRole  `json:"allRoles,omitempty"` // every role by name, for labels and for looking at a preview as one
	All         bool             `json:"all,omitempty"`      // sees the entries and blocks of every role
	// Counted is what the number beside an entry counts, where it is another list than the entry opens.
	Counted map[string]store.Text `json:"counted,omitempty"`
	Period  *PeriodView           `json:"period,omitempty"`
}

type AppPartView struct {
	Process   string       `json:"process"`
	ProcessID string       `json:"processId,omitempty"`
	Name      string       `json:"name"`
	Create    bool         `json:"create,omitempty"`
	Theme     *store.Theme `json:"theme,omitempty"`
}

// rolesHere are the keys of the app roles a person has. In a preview the
// roles to look at the app with may be named.
func (s *Service) rolesHere(ctx context.Context, by Actor, la *liveApp, as []string) []string {
	if len(as) > 0 {
		return as
	}
	var out []string
	if _, preview := ctx.Value(previewKey{}).(*store.App); preview {
		m := memberOf(la.app, by.ID, s.Now())
		for _, r := range la.content.Roles {
			if intersects(r.Roles, by.Roles) || (m != nil && contains(m.Roles, r.Key)) {
				out = append(out, r.Key)
			}
		}
		return out
	}
	me := s.inApp(ctx, by, la.app.Key)
	for _, r := range la.content.Roles {
		if contains(me.Roles, r.Key) {
			out = append(out, r.Key)
		}
	}
	return out
}

// App is the app a request is made in, as the person sees it. as names the
// roles to look at a preview with.
func (s *Service) App(ctx context.Context, by Actor, as []string) (*AppView, error) {
	la := s.appContent(ctx)
	if la == nil {
		return nil, store.ErrNotFound
	}
	_, preview := ctx.Value(previewKey{}).(*store.App)
	if !preview {
		as = nil
	}
	c := la.content
	mine := s.rolesHere(ctx, by, la, as)
	all := len(as) == 0 && (superuser(by) || by.duty(la.app, "owner")) // sees every entry
	v := &AppView{ID: la.app.ID, Key: la.app.Key, Name: c.Name, Short: c.Short, Description: c.Description, Release: la.app.Live, Preview: preview, Paused: la.app.Status == "paused",
		Theme: c.Theme, Notice: c.Notice, Menu: []store.AppMenu{}, Parts: []AppPartView{}, Roles: []store.AppRole{}, MayEdit: s.mayDesign(by, la.app), All: all}
	if c.Period != nil {
		v.Period = s.periodView(ctx, by, la.app.Key, c.Period)
	}
	for _, r := range c.Roles {
		if contains(mine, r.Key) {
			v.Roles = append(v.Roles, store.AppRole{Key: r.Key, Name: r.Name})
		}
		v.AllRoles = append(v.AllRoles, store.AppRole{Key: r.Key, Name: r.Name})
	}
	creates, names := map[string]bool{}, map[string]string{}
	ps, _ := s.S.ListProcesses(ctx)
	for _, p := range ps {
		names[p.Key] = p.Name
	}
	for _, p := range c.Parts {
		x := AppPartView{Process: p.Process, ProcessID: s.idsOf(ctx, store.KindProcess).id[p.Process], Name: p.Process, Theme: p.Theme}
		if n, ok := names[p.Process]; ok {
			x.Name = n
		}
		x.Create = superuser(by) && len(as) == 0 || slices.ContainsFunc(p.Rules, func(r store.AppPartRule) bool {
			return r.Create && (r.Role == "*" || contains(mine, r.Role))
		})
		creates[p.Process] = x.Create
		v.Parts = append(v.Parts, x)
	}
	for _, m := range c.Menu {
		if len(m.Roles) > 0 && !intersects(m.Roles, mine) && !all {
			continue
		}
		if m.Kind == "new" && !creates[m.Ref] {
			continue
		}
		v.Menu = append(v.Menu, m)
		if i := slices.IndexFunc(c.Lists, func(l store.WorkView) bool { return l.ID == m.Count && l.ID != m.Ref }); i >= 0 {
			if v.Counted == nil {
				v.Counted = map[string]store.Text{}
			}
			v.Counted[m.Key] = store.Text{Th: c.Lists[i].Name, En: c.Lists[i].NameEn}
		}
	}
	for _, h := range c.Homes {
		if len(h.Roles) == 0 || intersects(h.Roles, mine) {
			v.Home = &h
			break
		}
	}
	return v, nil
}

// MyApp is an app in the list of those a person can open.
type MyApp struct {
	ID          string       `json:"id,omitempty"`
	Key         string       `json:"key"`
	Name        store.Text   `json:"name"`
	Description string       `json:"description,omitempty"`
	Theme       *store.Theme `json:"theme,omitempty"`
	Work        int          `json:"work"` // open work waiting for the person
	Duties      []string     `json:"duties,omitempty"`
}

func (s *Service) MyApps(ctx context.Context, by Actor) ([]MyApp, error) {
	out := []MyApp{}
	for key, la := range s.liveApps(ctx) {
		if la.app.Status != "live" || !s.member(by, la) {
			continue
		}
		a := MyApp{ID: la.app.ID, Key: key, Name: la.content.Name, Description: la.content.Description, Theme: la.content.Theme}
		for _, d := range AppDuties {
			if by.duty(la.app, d) {
				a.Duties = append(a.Duties, d)
			}
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name.String() < out[j].Name.String() })
	ws, err := s.Inbox(engine.WithApp(ctx, ""), by, false)
	if err != nil {
		return nil, err
	}
	n := map[string]int{}
	for _, w := range ws {
		n[w.App]++
	}
	for i := range out {
		out[i].Work = n[out[i].Key]
	}
	return out, nil
}

// appDashboards are the dashboards the person's menu or first page leads to:
// the copies of the release, or the current ones in a preview.
func (s *Service) appDashboards(ctx context.Context, by Actor, la *liveApp) ([]*store.Dashboard, error) {
	v, err := s.App(ctx, by, nil)
	if err != nil {
		return nil, err
	}
	refs := map[string]bool{}
	pages := map[string]bool{}
	for _, m := range v.Menu {
		refs[m.Ref] = refs[m.Ref] || m.Kind == "dashboard"
		pages[m.Ref] = pages[m.Ref] || m.Kind == "page"
	}
	if v.Home != nil {
		refs[v.Home.Ref] = refs[v.Home.Ref] || v.Home.Kind == "dashboard"
		pages[v.Home.Ref] = pages[v.Home.Ref] || v.Home.Kind == "page"
	}
	// and those on the pages they lead to, or that steps and cases show
	onMenu := func(key string) bool {
		return slices.ContainsFunc(la.content.Menu, func(m store.AppMenu) bool { return m.Kind == "page" && m.Ref == key })
	}
	see := func(sc *store.Screen) {
		if pages[sc.Key] || !onMenu(sc.Key) {
			for _, r := range dashRefs(s.pageFor(ctx, by, la, sc).Layout) {
				refs[r] = true
			}
		}
	}
	out := []*store.Dashboard{}
	if v.Preview {
		scs, err := s.appScreens(ctx, la.content)
		if err != nil {
			return nil, err
		}
		for _, sc := range scs {
			see(sc)
		}
		ds, err := s.S.ListDashboards(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range ds {
			if refs[d.ID] {
				d.Draft = nil
				out = append(out, d)
			}
		}
		return out, nil
	}
	for i := range la.content.Screens {
		see(&la.content.Screens[i])
	}
	for i := range la.content.Dashboards {
		if d := la.content.Dashboards[i]; refs[d.ID] {
			out = append(out, &d)
		}
	}
	return out, nil
}

// Screen is a page or a layout: the copy of the release inside an app.
func (s *Service) Screen(ctx context.Context, by Actor, key string) (*store.Screen, error) {
	if la := s.appContent(ctx); la != nil {
		for i := range la.content.Screens {
			if sc := la.content.Screens[i]; sc.Key == key {
				if s.pageHidden(ctx, by, la, key) {
					return nil, ErrForbidden
				}
				return s.pageFor(ctx, by, la, &sc), nil
			}
		}
	}
	sc, err := s.S.GetScreen(ctx, key)
	if err != nil || by.Has(RoleDesigner) { // who builds it sees all of it
		return sc, err
	}
	return s.pageFor(ctx, by, s.appContent(ctx), sc), nil
}

// Screens are the pages, each with what the person may see of it.
func (s *Service) Screens(ctx context.Context, by Actor) ([]*store.Screen, error) {
	scs, err := s.S.ListScreens(ctx)
	return s.pagesFor(ctx, by, scs), err
}

func (s *Service) pagesFor(ctx context.Context, by Actor, scs []*store.Screen) []*store.Screen {
	if by.Has(RoleDesigner) {
		return scs
	}
	la := s.appContent(ctx)
	out := make([]*store.Screen, len(scs))
	for i, sc := range scs {
		out[i] = s.pageFor(ctx, by, la, sc)
	}
	return out
}

// ListedScreen is a page in the list. InApp: an app shows it, on its site, in
// its menu or from another page of it; it is no first page of the organisation
// just because no role is named on it.
type ListedScreen struct {
	*store.Screen
	InApp bool `json:"inApp,omitempty"`
}

// ScreenList are the pages with what apps do with them.
func (s *Service) ScreenList(ctx context.Context, by Actor) ([]ListedScreen, error) {
	scs, err := s.S.ListScreens(ctx)
	if err != nil {
		return nil, err
	}
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, a := range as {
		maps.Copy(in, pagesOf(&a.Draft, scs))
		if a.Live > 0 {
			r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
			if err != nil {
				return nil, err
			}
			maps.Copy(in, pagesOf(&r.Content, copiedScreens(&r.Content)))
		}
	}
	out := make([]ListedScreen, len(scs))
	for i, sc := range s.pagesFor(ctx, by, scs) {
		out[i] = ListedScreen{Screen: sc, InApp: in[sc.Key]}
	}
	return out, nil
}

// Layout is the page a step of a case is worked on: in an app the copy of the
// release in use, whatever page the person comes from.
func (s *Service) Layout(ctx context.Context, by Actor, app, key string) (*store.Screen, error) {
	la := s.liveApps(ctx)[app]
	if la != nil {
		for i := range la.content.Screens {
			if la.content.Screens[i].Key == key {
				return s.pageFor(ctx, by, la, &la.content.Screens[i]), nil
			}
		}
	}
	sc, err := s.S.GetScreen(ctx, key)
	if err != nil {
		return nil, err
	}
	return s.pageFor(ctx, by, la, sc), nil
}

// CasePage is the page of a case type that its cases show first (kind case),
// nil when nobody made one.
func (s *Service) CasePage(ctx context.Context, by Actor, caseID string) (*store.Screen, error) {
	c, err := s.S.GetCase(ctx, caseID)
	if err != nil {
		return nil, err
	}
	if !s.Access(ctx, by, c).Can("view") {
		return nil, ErrForbidden
	}
	var scs []*store.Screen
	if la := s.liveApps(ctx)[c.App]; la != nil {
		for i := range la.content.Screens {
			scs = append(scs, &la.content.Screens[i])
		}
	} else if scs, err = s.S.ListScreens(ctx); err != nil {
		return nil, err
	}
	for _, sc := range scs {
		if sc.Kind == "case" && sc.Process == c.ProcessKey && (len(sc.Roles) == 0 || anyOf(by, sc.Roles)) {
			return s.pageFor(ctx, by, s.liveApps(ctx)[c.App], sc), nil
		}
	}
	return nil, nil
}

// pagesOf are the pages of the menu, the first pages and the site of an app,
// and those that blocks of these lead to.
func pagesOf(c *store.AppContent, scs []*store.Screen) map[string]bool {
	keys := map[string]bool{}
	for _, k := range siteScreens(c) {
		keys[k] = true
	}
	for _, m := range c.Menu {
		if m.Kind == "page" {
			keys[m.Ref] = true
		}
	}
	for _, h := range c.Homes {
		if h.Kind == "page" {
			keys[h.Ref] = true
		}
	}
	by := map[string]*store.Screen{}
	var next []*store.Screen
	for _, sc := range scs {
		if by[sc.Key] = sc; keys[sc.Key] {
			next = append(next, sc)
		}
	}
	for left := 200; len(next) > 0; next = next[1:] {
		for _, k := range linkedPages(next[0].Layout) {
			if by[k] == nil || keys[k] || left == 0 {
				continue
			}
			keys[k], next, left = true, append(next, by[k]), left-1
		}
	}
	return keys
}

// copiedScreens are the pages a release holds.
func copiedScreens(c *store.AppContent) []*store.Screen {
	out := make([]*store.Screen, len(c.Screens))
	for i := range c.Screens {
		out[i] = &c.Screens[i]
	}
	return out
}

// appScreens are the pages an app shows: those of its menu and first pages
// and what these lead to, of the steps and of the cases of its micro apps.
func (s *Service) appScreens(ctx context.Context, c *store.AppContent) ([]*store.Screen, error) {
	scs, err := s.S.ListScreens(ctx)
	if err != nil {
		return nil, err
	}
	keys, parts := pagesOf(c, scs), map[string]bool{}
	for _, p := range eachVersion(c) {
		parts[p.Process] = true
		n, err := s.Needs(ctx, p.VersionID)
		if err != nil {
			return nil, err
		}
		for _, k := range n.Screens {
			keys[k] = true
		}
	}
	return slices.DeleteFunc(scs, func(sc *store.Screen) bool {
		return !keys[sc.Key] && !(sc.Kind == "case" && parts[sc.Process])
	}), nil
}

// pageHidden reports whether a page is only on menu entries of other roles.
func (s *Service) pageHidden(ctx context.Context, by Actor, la *liveApp, key string) bool {
	is := func(kind, ref string) bool { return kind == "page" && ref == key }
	if !slices.ContainsFunc(la.content.Menu, func(m store.AppMenu) bool { return is(m.Kind, m.Ref) }) {
		return false // the layout of a step, or a first page
	}
	v, err := s.App(ctx, by, nil)
	if err != nil {
		return true
	}
	return !slices.ContainsFunc(v.Menu, func(m store.AppMenu) bool { return is(m.Kind, m.Ref) }) && !(v.Home != nil && is(v.Home.Kind, v.Home.Ref))
}

// AppNotifications keeps the notices of the app a request is made in.
func AppNotifications(ctx context.Context, ns []*store.Notification) []*store.Notification {
	app := engine.AppOf(ctx)
	if app == "" {
		return ns
	}
	return slices.DeleteFunc(ns, func(n *store.Notification) bool { return n.App != app && !strings.HasPrefix(n.Link, "/a/"+app+"/") })
}

// ShownNotice is a notice as it goes out: it is kept with the names of things,
// and leads to them by their ids.
type ShownNotice struct {
	*store.Notification
	Link  string `json:"link,omitempty"`
	AppID string `json:"appId,omitempty"`
}

// Notices are the notices of the app a request is made in, ready to go out.
func (s *Service) Notices(ctx context.Context, ns []*store.Notification) []ShownNotice {
	out := []ShownNotice{}
	apps := s.idsOf(ctx, store.KindApp)
	for _, n := range AppNotifications(ctx, ns) {
		out = append(out, ShownNotice{Notification: n, Link: s.Outward(ctx, n.Link), AppID: apps.id[n.App]})
	}
	return out
}

// LooksAfterApps reports whether a person has a duty in some app.
func (s *Service) LooksAfterApps(ctx context.Context, by Actor) bool {
	as, err := s.S.ListApps(ctx)
	return err == nil && slices.ContainsFunc(as, func(a *store.App) bool { return by.duty(a, AppDuties...) })
}

// Processes are the case types, inside an app only its own.
func (s *Service) Processes(ctx context.Context) ([]*store.ProcessDef, error) {
	ps, err := s.S.ListProcesses(ctx)
	if la := s.appContent(ctx); err == nil && la != nil {
		ps = slices.DeleteFunc(ps, func(p *store.ProcessDef) bool { return la.parts[p.Key] == nil })
	}
	return ps, err
}
