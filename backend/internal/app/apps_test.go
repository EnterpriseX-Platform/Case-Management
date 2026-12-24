package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

type appRun struct {
	*wm
	t  *testing.T
	v1 string
}

// as is a signed-in person with roles of the organisation only.
func (r *appRun) as(id string, roles ...string) app.Actor {
	r.s.S.PutUser(r.ctx, &store.UserProfile{ID: id, Name: id, Roles: roles, Active: true})
	return r.s.ExpandActor(r.ctx, app.Actor{ID: id, Roles: roles})
}

func (r *appRun) in(by app.Actor, key string) context.Context {
	r.t.Helper()
	ctx, err := r.s.EnterApp(r.ctx, by, key, false)
	if err != nil {
		r.t.Fatalf("%s enters %s: %v", by.ID, key, err)
	}
	return ctx
}

// count is what a dashboard says: every case the person's rights cover.
func (r *appRun) count(ctx context.Context, by app.Actor) int {
	r.t.Helper()
	q, err := r.s.Query(ctx, by, store.Widget{Type: "chart", GroupBy: "type", Measures: []store.Measure{{Agg: "count"}}}, app.DashFilter{})
	if err != nil {
		r.t.Fatal(err)
	}
	n := 0
	for _, row := range q.Rows {
		n += row[1].(int)
	}
	return n
}

func content(name, vid, staff, prefix string) *store.AppContent {
	return &store.AppContent{Name: store.Text{Th: name}, Roles: []store.AppRole{{Key: "clerk", Name: store.Text{Th: "เจ้าหน้าที่"}, Roles: []string{staff}}},
		Parts:  []store.AppPart{{Process: "intake", VersionID: vid, Prefix: prefix, Rules: []store.AppPartRule{{Role: "clerk", Create: true, See: "all"}}}},
		Menu:   []store.AppMenu{{Key: "w", Label: store.Text{Th: "งาน"}, Kind: "work"}, {Key: "n", Label: store.Text{Th: "ใหม่"}, Kind: "new", Ref: "intake", Roles: []string{"clerk"}}},
		Notice: &store.AppNotice{Body: store.Text{Th: "ประกาศ"}}}
}

func (r *appRun) app(key, staff, prefix string) {
	r.t.Helper()
	a, err := r.s.CreateApp(r.ctx, designer, key, store.Text{Th: key})
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.s.SaveApp(r.ctx, designer, key, app.AppEdit{Rev: a.Rev, Draft: content(key, r.v1, staff, prefix), Access: &store.AppAccess{Roles: []string{staff}}}); err != nil {
		r.t.Fatal(err)
	}
	r.release(key)
}

func (r *appRun) release(key string) *store.AppRelease {
	r.t.Helper()
	x, err := r.s.RequestRelease(r.ctx, designer, key, "")
	if err != nil {
		d, _ := r.s.AppDetail(r.ctx, designer, key)
		r.t.Fatalf("%v: %+v", err, d.Checks)
	}
	if x, err = r.s.DecideRelease(r.ctx, approver, key, x.No, true, ""); err != nil {
		r.t.Fatal(err)
	}
	return x
}

func twoApps(t *testing.T) *appRun {
	w := wmSetup(t, store.Binding{})
	vs, _ := w.s.S.ListVersions(w.ctx, "intake")
	r := &appRun{wm: w, t: t, v1: vs[0].ID}
	r.app("alpha", "a-staff", "AL")
	r.app("beta", "b-staff", "BE")
	return r
}

func (r *appRun) open(by app.Actor, key string) (*store.Case, *store.Work) {
	r.t.Helper()
	c, err := r.s.StartCase(r.in(by, key), by, app.StartInput{ProcessKey: "intake"})
	if err != nil {
		r.t.Fatal(err)
	}
	ws, _ := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: c.ID})
	return c, ws[0]
}

// The same case type in two apps: nobody sees or does anything in the other.
func TestAppsDoNotMix(t *testing.T) {
	r := twoApps(t)
	amy, bob, both, plain := r.as("amy", "a-staff"), r.as("bob", "b-staff"), r.as("both", "a-staff", "b-staff"), r.as("plain", "clerk")
	ca, wa := r.open(amy, "alpha")
	cb, _ := r.open(bob, "beta")
	if ca.App != "alpha" || wa.App != "alpha" || wa.Role != "a:alpha:clerk" || !strings.HasPrefix(ca.Number, "AL-") || !strings.HasPrefix(cb.Number, "BE-") {
		t.Fatalf("case %s of %q, work of %q for %q; %s", ca.Number, ca.App, wa.App, wa.Role, cb.Number)
	}
	if _, err := r.s.EnterApp(r.ctx, bob, "alpha", false); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("bob entered alpha: %v", err)
	}
	for _, x := range []app.Actor{bob, plain} { // plain has a role of the organisation named like the role of the flow
		if ws, _ := r.s.Inbox(r.ctx, x, false); slices.ContainsFunc(ws, func(w *store.Work) bool { return w.App == "alpha" }) {
			t.Fatalf("%s is offered work of alpha", x.ID)
		}
		if _, err := r.s.ViewCase(r.ctx, x, ca.ID); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("%s opens a case of alpha: %v", x.ID, err)
		}
		if _, err := r.s.Claim(r.ctx, x, wa.ID); err == nil {
			t.Fatalf("%s took work of alpha", x.ID)
		}
		if _, err := r.s.Complete(r.ctx, x, wa.ID, map[string]any{}); err == nil {
			t.Fatalf("%s finished work of alpha", x.ID)
		}
		if l, _ := r.s.Cases(r.ctx, x, store.CaseFilter{}, ""); slices.ContainsFunc(l.Cases, func(c *store.Case) bool { return c.App == "alpha" }) {
			t.Fatalf("%s lists cases of alpha", x.ID)
		}
	}
	// the one who is in both sees each app's own, and everything outside
	for key, want := range map[string]int{"alpha": 1, "beta": 1, "": 2} {
		ctx := r.ctx
		if key != "" {
			ctx = r.in(both, key)
		}
		ws, _ := r.s.Inbox(ctx, both, false)
		l, err := r.s.Cases(ctx, both, store.CaseFilter{}, "")
		if n := r.count(ctx, both); err != nil || len(ws) != want || len(l.Cases) != want || n != want {
			t.Fatalf("in %q: %d work, %d cases, %d counted, want %d (%v)", key, len(ws), len(l.Cases), n, want, err)
		}
	}
	ms, err := r.s.MyApps(r.ctx, both)
	if err != nil || len(ms) != 2 || ms[0].Work != 1 {
		t.Fatalf("apps of both: %+v %v", ms, err)
	}
	if ms, _ := r.s.MyApps(r.ctx, plain); len(ms) != 0 {
		t.Fatalf("plain has apps: %+v", ms)
	}
	if _, err := r.s.Complete(r.ctx, amy, wa.ID, map[string]any{}); err != nil {
		t.Fatalf("amy finishes the work: %v", err)
	}
	as, _ := r.s.S.ListAudit(r.ctx, ca.ID, 0)
	if len(as) == 0 || slices.ContainsFunc(as, func(a *store.Audit) bool { return a.App != "alpha" }) {
		t.Fatalf("the trail does not name the app: %+v", as)
	}
	// for people the app has its name, in the trail and in the register of requests
	aud := app.Actor{ID: "aud", Roles: []string{app.RoleAuditor}}
	if p, err := r.s.SearchAudit(r.ctx, aud, store.AuditQuery{Ref: ca.ID}); err != nil || p.AppNames["alpha"].Th != "alpha" || len(p.AppNames) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := r.s.AskPrivacy(r.in(amy, "alpha"), amy, "copy", "all of it", nil); err != nil {
		t.Fatal(err)
	}
	if ms, err := r.s.PrivacyMatters(r.ctx, aud); err != nil || len(ms) != 1 || ms[0].AppName.Th != "alpha" {
		t.Fatalf("%+v %v", ms, err)
	}
	if ap, _ := r.s.App(r.in(amy, "alpha"), amy, nil); len(ap.Menu) != 2 || len(ap.Roles) != 1 {
		t.Fatalf("amy's menu: %+v", ap)
	}
}

// Taking somebody out counts at once; a closed app is closed.
func TestAppAccessCountsAtOnce(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	c, _ := r.open(amy, "alpha")
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	r.as("zed")
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Access: &store.AppAccess{Members: []store.AppMember{{User: "zed", Roles: []string{"clerk"}}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.ViewCase(r.ctx, r.as("amy", "a-staff"), c.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("amy still opens the case: %v", err)
	}
	zed := r.as("zed")
	if ws, _ := r.s.Inbox(r.ctx, zed, false); len(ws) != 1 {
		t.Fatalf("zed is offered %d", len(ws))
	}
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("an old copy overwrote the app: %v", err)
	}
	if _, err := r.s.PauseApp(r.ctx, designer, "alpha", true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.ViewCase(r.ctx, r.as("zed"), c.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a closed app opened a case: %v", err)
	}
}

func TestAppNeedsSecondPerson(t *testing.T) {
	r := twoApps(t)
	x, err := r.s.RequestRelease(r.ctx, designer, "alpha", "again")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.RequestRelease(r.ctx, designer, "alpha", ""); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("two requests at once: %v", err)
	}
	self := app.Actor{ID: designer.ID, Roles: []string{app.RoleAdmin}}
	if _, err := r.s.DecideRelease(r.ctx, self, "alpha", x.No, true, ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("approved one's own release: %v", err)
	}
	if _, err := r.s.DecideRelease(r.ctx, approver, "alpha", x.No, false, ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("refused without a reason: %v", err)
	}
	if err := r.s.S.UpdateSettings(r.ctx, func(st *store.Settings) error { st.SoloPublish = true; return nil }); err != nil {
		t.Fatal(err)
	}
	y, err := r.s.DecideRelease(r.ctx, self, "alpha", x.No, true, "")
	if err != nil || !y.Solo {
		t.Fatalf("solo: %+v %v", y, err)
	}
	// a role of an app is never a right over the system
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := a.Draft
	d.Roles = append(d.Roles, store.AppRole{Key: "cm:supervisor", Roles: []string{"a-staff"}})
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a role named like a system right: %v", err)
	}
	if by := r.s.ExpandActor(r.ctx, app.Actor{ID: "eve", Roles: []string{"a:alpha:clerk", "queue:x"}}); len(by.Roles) != 0 {
		t.Fatalf("roles from a token were believed: %v", by.Roles)
	}
}

// Release 2, a case on it, back to release 1: both cases come to their end.
func TestAppGoesBack(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	c1, w1 := r.open(amy, "alpha")
	v2, err := r.s.Clone(r.ctx, designer, r.v1, 2027)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, r.s, r.ctx, v2.ID)
	c1b, _ := r.open(amy, "alpha") // publishing a version does not change the app
	if c1b.VersionID != r.v1 {
		t.Fatal("the app moved to the new version by itself")
	}
	if _, err := r.s.Transition(r.ctx, admin, r.v1, "archive"); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("archived a version in use: %v", err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := a.Draft
	d.Parts = slices.Clone(d.Parts)
	d.Parts[0].VersionID = v2.ID
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); err != nil {
		t.Fatal(err)
	}
	if r.release("alpha").No != 2 {
		t.Fatal("not release 2")
	}
	c2, w2 := r.open(amy, "alpha")
	if c2.VersionID != v2.ID {
		t.Fatal("release 2 opens cases on the old version")
	}
	if _, err := r.s.GoBack(r.ctx, approver, "alpha", 1, "a mistake"); err != nil {
		t.Fatal(err)
	}
	if c3, _ := r.open(amy, "alpha"); c3.VersionID != r.v1 {
		t.Fatal("still on release 2")
	}
	if cb, _ := r.open(r.as("bob", "b-staff"), "beta"); cb.VersionID != r.v1 {
		t.Fatal("beta changed with alpha")
	}
	for id, w := range map[string]*store.Work{c1.ID: w1, c2.ID: w2} {
		c, err := r.s.Complete(r.ctx, amy, w.ID, map[string]any{})
		if err != nil || c.Status != "completed" {
			t.Fatalf("case %s: %v %v", id, c, err)
		}
	}
	us, _ := r.s.ProcessUses(r.ctx, "intake")
	if len(us) != 3 { // alpha live on 1, its draft on 2, beta on 1
		t.Fatalf("uses: %+v", us)
	}
}

func TestAppAdoptsCases(t *testing.T) {
	r := twoApps(t)
	w := r.start(t)
	amy := r.as("amy", "a-staff")
	if _, err := r.s.ViewCase(r.ctx, r.as("amy", "a-staff"), w.CaseID); err != nil {
		t.Fatalf("outside every app nothing changed: %v", err)
	}
	if _, err := r.s.AdoptCases(r.ctx, designer, "alpha", "intake"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a designer moved cases: %v", err)
	}
	if n, err := r.s.AdoptCases(r.ctx, admin, "alpha", "intake"); err != nil || n != 1 {
		t.Fatalf("adopted %d: %v", n, err)
	}
	if ws, _ := r.s.Inbox(r.in(amy, "alpha"), amy, false); len(ws) != 1 {
		t.Fatalf("amy is offered %d", len(ws))
	}
	if _, err := r.s.ViewCase(r.ctx, r.as("u1", "clerk"), w.CaseID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a clerk outside the app: %v", err)
	}
	if c, err := r.s.Complete(r.ctx, amy, w.ID, map[string]any{}); err != nil || c.Status != "completed" || c.Instance.App != "alpha" {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestAppOwnOrganisation(t *testing.T) {
	r := twoApps(t)
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	a.Draft.Parts[0].Rules[0].See = "org"
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	r.release("alpha")
	p := func(id, org string) app.Actor {
		by := r.as(id, "a-staff")
		r.s.S.PutUser(r.ctx, &store.UserProfile{ID: id, Roles: []string{"a-staff"}, Active: true, Organization: org})
		return by
	}
	x1, x2, y, none := p("x1", "X"), p("x2", "X"), p("y", "Y"), p("none", "")
	c, w := r.open(x1, "alpha")
	if _, err := r.s.ViewCase(r.ctx, x2, c.ID); err != nil {
		t.Fatalf("same organisation: %v", err)
	}
	if r.count(r.in(x2, "alpha"), x2) != 1 {
		t.Fatal("x2 does not count it")
	}
	for _, by := range []app.Actor{y, none} {
		if _, err := r.s.ViewCase(r.ctx, by, c.ID); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("%s opens it: %v", by.ID, err)
		}
		if ws, _ := r.s.Inbox(r.ctx, by, false); len(ws) != 0 {
			t.Fatalf("%s is offered it", by.ID)
		}
		if _, err := r.s.Claim(r.ctx, by, w.ID); err == nil {
			t.Fatalf("%s took it", by.ID)
		}
		if r.count(r.in(by, "alpha"), by) != 0 {
			t.Fatalf("%s counts it", by.ID)
		}
	}
}

func TestAppCheckNamesWhatIsMissing(t *testing.T) {
	r := twoApps(t)
	a, _ := r.s.CreateApp(r.ctx, designer, "gamma", store.Text{Th: "แกมมา"})
	c := content("แกมมา", r.v1, "a-staff", "")
	c.Roles, c.Parts[0].Rules, c.Notice = nil, nil, nil
	c.Menu = append(c.Menu[:1:1], store.AppMenu{Label: store.Text{Th: "หน้า"}, Kind: "page", Ref: "nothing"}, store.AppMenu{Label: store.Text{Th: "ใหม่"}, Kind: "new", Ref: "intake"})
	if _, err := r.s.SaveApp(r.ctx, designer, "gamma", app.AppEdit{Rev: a.Rev, Draft: c}); err != nil {
		t.Fatal(err)
	}
	d, err := r.s.AppDetail(r.ctx, designer, "gamma")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"role-missing", "nobody-creates", "menu-broken", "menu-cannot-create", "nobody-enters", "no-notice"} {
		if !slices.ContainsFunc(d.Checks, func(c store.AppCheck) bool { return c.Code == code && c.Level == "error" }) {
			t.Errorf("no %s in %+v", code, d.Checks)
		}
	}
	if _, err := r.s.RequestRelease(r.ctx, designer, "gamma", ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("asked for a broken app: %v", err)
	}
}

// One file moves the whole app to another organisation, as a draft.
func TestAppInOneFile(t *testing.T) {
	r := twoApps(t)
	d, err := r.s.SaveDashboard(r.ctx, designer, &store.Dashboard{ID: "alpha-figures", Name: "Figures"})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Key: "d", Label: store.Text{Th: "สรุป", En: "Figures"}, Kind: "dashboard", Ref: d.ID})
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	data, name, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := importer.Parse(name, data, importer.Options{})
	if err != nil || b.App == nil || len(b.Dashboards) != 1 || !slices.Equal(b.Summary()["names"].([]string), []string{"Intake"}) {
		t.Fatalf("%+v %v", b, err)
	}
	s2 := app.New(newStore(t), nil, []byte("x"))
	s2.S.PutUser(r.ctx, &store.UserProfile{ID: "q", Roles: []string{"a-staff"}, Active: true})
	if _, err := importer.Commit(r.ctx, s2, designer, b, name); err != nil {
		t.Fatal(err)
	}
	n, err := s2.AppDetail(r.ctx, designer, "alpha")
	if err != nil || n.Status != "draft" || len(n.Draft.Parts) != 1 || n.Draft.Roles[0].Roles[0] != "a-staff" {
		t.Fatalf("%+v %v", n, err)
	}
	var codes []string
	for _, c := range n.Checks {
		codes = append(codes, c.Code)
	}
	if !slices.Equal(codes, []string{"nobody-enters", "part-unpublished"}) {
		t.Fatalf("left to do: %v", codes)
	}
	// inside the app the dashboard is there without being shared
	r.release("alpha")
	amy := r.as("amy", "a-staff")
	if _, err := r.s.Dashboard(r.in(amy, "alpha"), amy, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Dashboard(r.ctx, amy, d.ID); err == nil {
		t.Fatal("the dashboard is open outside the app")
	}
}

func TestAppSeenAsARole(t *testing.T) {
	r := twoApps(t)
	c, _ := r.open(r.as("amy", "a-staff"), "alpha")
	adm := r.s.ExpandActor(r.ctx, admin)
	va, err := app.ViewAs(adm, []string{"a:beta:clerk"})
	if err != nil {
		t.Fatal(err)
	}
	va = r.s.ExpandActor(r.ctx, va)
	if _, err := r.s.ViewCase(r.ctx, va, c.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("seen as a role of beta: %v", err)
	}
	v, err := r.s.App(r.in(va, "beta"), va, nil)
	if err != nil || len(v.Menu) != 2 {
		t.Fatalf("%+v %v", v, err)
	}
	ctx, err := r.s.EnterApp(r.ctx, designer, "alpha", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.StartCase(ctx, designer, app.StartInput{ProcessKey: "intake"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a preview opened a case: %v", err)
	}
	if engine.AppOf(ctx) != "alpha" {
		t.Fatal("not in alpha")
	}
}

// One approval of the release publishes the drafts in it; nobody approves a
// flow of their own that way, and a refused release opens the flow again.
func TestAppPublishesItsParts(t *testing.T) {
	r := twoApps(t)
	v2, err := r.s.Clone(r.ctx, designer, r.v1, 2027)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := a.Draft
	d.Parts = slices.Clone(d.Parts)
	d.Parts[0].VersionID, d.Parts[0].VersionNo = v2.ID, v2.No
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); err != nil {
		t.Fatal(err)
	}
	status := func() store.VersionStatus {
		v, err := r.s.S.GetVersion(r.ctx, v2.ID)
		if err != nil {
			t.Fatal(err)
		}
		return v.Status
	}
	x, err := r.s.RequestRelease(r.ctx, designer, "alpha", "")
	if err != nil || status() != store.InReview {
		t.Fatalf("asked: %v, version %s", err, status())
	}
	if _, err := r.s.DecideRelease(r.ctx, approver, "alpha", x.No, false, "change it"); err != nil || status() != store.Draft {
		t.Fatalf("refused: %v, version %s", err, status())
	}
	r.as("olga")
	owner := app.Actor{ID: "olga"} // may decide on the app, not on flows
	a, _ = r.s.S.GetApp(r.ctx, "alpha")
	team := append(slices.Clone(a.Team), store.AppDuty{User: "olga", Duty: "approver"})
	if _, err := r.s.SaveApp(r.ctx, admin, "alpha", app.AppEdit{Rev: a.Rev, Team: team}); err != nil {
		t.Fatal(err)
	}
	if x, err = r.s.RequestRelease(r.ctx, designer, "alpha", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.DecideRelease(r.ctx, owner, "alpha", x.No, true, ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("an app approver published a flow: %v", err)
	}
	if a, _ := r.s.S.GetApp(r.ctx, "alpha"); a.Live == x.No || status() != store.InReview {
		t.Fatalf("half published: live %d, version %s", a.Live, status())
	}
	if _, err := r.s.DecideRelease(r.ctx, approver, "alpha", x.No, true, ""); err != nil || status() != store.Published {
		t.Fatalf("approved: %v, version %s", err, status())
	}
	c, _ := r.open(r.as("amy", "a-staff"), "alpha")
	if c.VersionID != v2.ID {
		t.Fatal("a new case does not run on the new version")
	}
}

// Asked for from outside, a case still belongs to the app it is opened in;
// with several such apps the person has to choose one.
func TestAppTakesItsCases(t *testing.T) {
	r := twoApps(t)
	open := func(by app.Actor) (*store.Case, error) {
		return r.s.StartCase(r.ctx, by, app.StartInput{ProcessKey: "intake"})
	}
	c, err := open(r.as("amy", "a-staff"))
	if err != nil || c.App != "alpha" {
		t.Fatalf("one app: %+v %v", c, err)
	}
	if _, err := open(r.as("ben", "a-staff", "b-staff")); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("two apps: %v", err)
	}
	if c, err = open(r.as("cat", "c-staff")); err != nil || c.App != "" {
		t.Fatalf("no app: %+v %v", c, err)
	}
}
