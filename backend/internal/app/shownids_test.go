package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// An app shows copies out of its release. They have the ids their things have
// now, also when the release was made before there were any.
func TestCopiesOfAReleaseHaveTheIdsOfNow(t *testing.T) {
	r := twoApps(t)
	must(t, second(r.s.SaveDashboard(r.ctx, designer, &store.Dashboard{ID: "alpha-figures", Name: "Figures"})))
	must(t, second(r.s.PutScreen(r.ctx, designer, store.Screen{Key: "front", Name: "Front", Kind: "portal", Layout: map[string]any{"rows": []any{}}})))
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Key: "d", Label: store.Text{Th: "สรุป"}, Kind: "dashboard", Ref: "alpha-figures"},
		store.AppMenu{Key: "p", Label: store.Text{Th: "หน้าแรก"}, Kind: "page", Ref: "front"})
	must(t, second(r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft})))
	x := r.release("alpha")
	old, err := r.s.S.GetAppRelease(r.ctx, "alpha", x.No)
	must(t, err)
	if len(old.Content.Screens) != 1 || len(old.Content.Dashboards) != 1 {
		t.Fatalf("%+v", old.Content)
	}
	old.Content.Screens[0].ID, old.Content.Dashboards[0].UID = "x@2", ""
	must(t, r.s.S.PutAppRelease(r.ctx, old))
	r.s.ForgetApps()

	amy := r.as("amy", "a-staff")
	in := r.in(amy, "alpha")
	sc, err := r.s.Screen(in, amy, "front")
	must(t, err)
	d, err := r.s.Dashboard(in, amy, "alpha-figures")
	must(t, err)
	if want := r.s.ID(r.ctx, store.KindScreen, "front"); !id.Valid(want) || sc.ID != want {
		t.Errorf("the page has %q, want %q", sc.ID, want)
	}
	if want := r.s.ID(r.ctx, store.KindDashboard, "alpha-figures"); !id.Valid(want) || d.UID != want || d.ID != "alpha-figures" {
		t.Errorf("the dashboard has %q, want %q", d.UID, want)
	}
	as, err := r.s.Apps(r.ctx, designer)
	must(t, err)
	for _, x := range as {
		if x.Changed || !id.Valid(x.ID) {
			t.Errorf("%+v", x)
		}
	}
}

// The way back in an emergency ends in no missing page: what the earlier
// release shows may be deleted since.
func TestBackToAReleaseWithDeletedThings(t *testing.T) {
	r := twoApps(t)
	made := id.New()
	dashes, reports := []string{"alpha-figures", made}, []string{"alpha-monthly", id.New()}
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	before := slices.Clone(a.Draft.Menu)
	for _, k := range dashes {
		must(t, second(r.s.SaveDashboard(r.ctx, designer, &store.Dashboard{ID: k, Name: "Figures " + k})))
		a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Label: store.Text{Th: k}, Kind: "dashboard", Ref: k})
	}
	for _, k := range reports {
		must(t, second(r.s.SaveReportTemplate(r.ctx, admin, &store.ReportTemplate{ID: k, Name: "Report " + k, Columns: []string{"number"}})))
		a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Label: store.Text{Th: k}, Kind: "report", Ref: k})
	}
	a, err = r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft})
	must(t, err)
	with := r.release("alpha")
	was := map[string]string{}
	for _, k := range dashes {
		was[k] = r.s.ID(r.ctx, store.KindDashboard, k)
	}
	for _, k := range reports {
		was[k] = r.s.ID(r.ctx, store.KindReport, k)
	}
	if was[made] != made || was["alpha-figures"] == "alpha-figures" {
		t.Fatal(was)
	}

	a, err = r.s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	a.Draft.Menu = before
	must(t, second(r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft})))
	r.release("alpha")
	for _, k := range dashes {
		must(t, r.s.DeleteDashboard(r.ctx, admin, k))
	}
	for _, k := range reports {
		must(t, r.s.DeleteReportTemplate(r.ctx, admin, k))
	}
	must(t, second(r.s.GoBack(r.ctx, approver, "alpha", with.No, "the new one is wrong")))

	amy := r.as("amy", "a-staff")
	in := r.in(amy, "alpha")
	ids, err := r.s.IDTable(in, amy)
	must(t, err)
	for _, k := range dashes {
		for _, ref := range []string{k, was[k]} {
			key, err := r.s.Key(in, store.KindDashboard, ref)
			must(t, err)
			d, err := r.s.Dashboard(in, amy, key)
			if err != nil || d.UID != was[k] || r.s.ID(in, store.KindDashboard, key) != was[k] || ids["dashboard"][k] != was[k] {
				t.Errorf("dashboard %s: %+v %v, %v", ref, d, err, ids["dashboard"])
			}
		}
	}
	for _, k := range reports {
		for _, ref := range []string{k, was[k]} {
			key, err := r.s.Key(in, store.KindReport, ref)
			must(t, err)
			x, err := r.s.ReportTemplate(in, amy, key)
			if err != nil || x.UID != was[k] || r.s.ID(in, store.KindReport, key) != was[k] || ids["report"][k] != was[k] {
				t.Errorf("report %s: %+v %v, %v", ref, x, err, ids["report"])
			}
		}
	}
	if _, err := r.s.Key(r.ctx, store.KindDashboard, was["alpha-figures"]); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a deleted dashboard opens outside the app: %v", err)
	}
}

// A notice is kept with the name of the app, so the work settles it, and goes
// out with the id.
func TestNoticesGoOutWithIds(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	r.as("ada", "a-staff")
	_, w := r.open(amy, "alpha")
	mine := func() *store.Notification {
		t.Helper()
		ns, err := r.s.S.ListNotifications(r.ctx, "ada", 10)
		if err != nil || len(ns) != 1 || ns[0].Link != "/a/alpha/work/"+w.ID {
			t.Fatalf("%+v %v", ns, err)
		}
		return ns[0]
	}
	n := mine()
	aid := r.s.ID(r.ctx, store.KindApp, "alpha")
	out := r.s.Notices(r.ctx, []*store.Notification{n})
	if len(out) != 1 || out[0].Link != "/a/"+aid+"/work/"+w.ID || out[0].AppID != aid || n.Link != "/a/alpha/work/"+w.ID {
		t.Fatalf("%+v", out)
	}
	raw, _ := json.Marshal(out[0])
	var told map[string]any
	if must(t, json.Unmarshal(raw, &told)); told["link"] != out[0].Link || told["app"] != "alpha" || told["id"] != n.ID {
		t.Fatal(string(raw))
	}
	must(t, second(r.s.Claim(r.in(amy, "alpha"), amy, w.ID)))
	if !mine().Read {
		t.Fatal("work somebody has taken is still told")
	}
}

// Letters lead to a dashboard and a report by their ids.
func TestReportMailHasIds(t *testing.T) {
	t.Setenv("PUBLIC_WEB_URL", "https://cases.example.test")
	s, ctx, _ := opsSetup(t, &flaky{})
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	must(t, s.S.PutUser(ctx, &store.UserProfile{ID: "boss", Active: true, Roles: boss.Roles}))
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 8, 1, 0, 0, time.Local) }
	when := func() *store.Report {
		return &store.Report{Enabled: true, Every: "daily", At: "08:00", Emails: []string{"lead@example.test"}}
	}
	must(t, second(s.SaveDashboard(ctx, boss, &store.Dashboard{ID: "daily-ops", Name: "Daily ops", Report: when(), Widgets: []store.Widget{{Type: "text", Title: "Note", Text: "All of it"}}})))
	must(t, second(s.SaveReportTemplate(ctx, boss, &store.ReportTemplate{ID: "all-cases", Name: "All cases", Columns: []string{"number"}, Schedule: when()})))
	if n, err := s.RunReports(ctx); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	ms, err := s.S.ListOutbox(ctx, "", "", 100)
	must(t, err)
	var all strings.Builder
	for _, m := range ms {
		all.WriteString(m.Body)
	}
	base := "https://cases.example.test" + s.TenantPath(ctx) + "/dashboards/"
	for _, want := range []string{base + s.ID(ctx, store.KindDashboard, "daily-ops") + "\n", base + "reports/" + s.ID(ctx, store.KindReport, "all-cases") + "\n"} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("no %q in\n%s", want, all.String())
		}
	}
	if strings.Contains(all.String(), base+"daily-ops") || strings.Contains(all.String(), base+"reports/all-cases") {
		t.Error("a name in a letter", all.String())
	}
}

// Phones take the id of a manifest and readers the guid of a feed for the
// thing itself: both keep the text they always had.
func TestAddressesOthersRemember(t *testing.T) {
	t.Setenv("PUBLIC_WEB_URL", "https://case.example.test")
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	siteApp(t, s, ctx, "none", nil)
	aid, base := s.ID(ctx, store.KindApp, "front"), s.TenantPath(ctx)
	m, err := s.AppManifest(ctx, app.Actor{ID: "x", Roles: []string{"clerk"}}, "front")
	must(t, err)
	if m.ID != base+"/a/front/home" || m.StartURL != base+"/a/"+aid+"/home" {
		t.Errorf("%s %s", m.ID, m.StartURL)
	}
	if m := s.Manifest(ctx); m.ID != base+"/home" || m.StartURL != m.ID {
		t.Errorf("%s %s", m.ID, m.StartURL)
	}
	plain, err := s.SiteAddress(ctx, "front")
	must(t, err)
	link, err := s.SiteLink(ctx, "front")
	must(t, err)
	if plain != "https://case.example.test"+base+"/site/front" || link != "https://case.example.test"+base+"/site/"+aid {
		t.Errorf("%s %s", plain, link)
	}
}

// A visitor gets the ids of what the site shows, and of nothing else.
func TestIdsOfASite(t *testing.T) {
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	siteApp(t, s, ctx, "none", nil)
	x, err := s.Site(ctx, "front")
	must(t, err)
	want := app.IDTable{"app": {"front": s.ID(ctx, store.KindApp, "front")}, "process": {"ask": s.ID(ctx, store.KindProcess, "ask")},
		"screen": {"start": s.ID(ctx, store.KindScreen, "start")}}
	if !reflect.DeepEqual(x.IDs, want) || x.AppID != want["app"]["front"] || !id.Valid(x.AppID) || len(x.Pages) != 1 || x.Pages[0].ID != want["screen"]["start"] || x.Home.ID != x.Pages[0].ID {
		t.Errorf("%+v, want %+v; pages %+v", x.IDs, want, x.Pages)
	}
	if raw, _ := json.Marshal(x); strings.Contains(string(raw), s.ID(ctx, store.KindScreen, "inner")) {
		t.Error("the id of a page that is not on the site")
	}
	if o := x.Services[0]; o.AppID != x.AppID || o.ProcessID != want["process"]["ask"] {
		t.Errorf("%+v", o)
	}
	for _, ref := range []string{"front", x.AppID} {
		if at, err := s.SiteOf(ctx, ref); err != nil || at.App != "front" || at.AppID != x.AppID {
			t.Errorf("%s: %+v %v", ref, at, err)
		}
	}
	for _, ref := range []string{"", "nobody", id.New(), "../front", "FRONT x"} {
		if _, err := s.SiteOf(ctx, ref); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%q: %v", ref, err)
		}
	}
}

// Cases, work and versions are kept with names; answers have the ids too.
func TestAnswersHaveIds(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	c, w := r.open(amy, "alpha")
	aid, pid := r.s.ID(r.ctx, store.KindApp, "alpha"), r.s.ID(r.ctx, store.KindProcess, "intake")
	told := func(v any) (out map[string]any) {
		t.Helper()
		raw, err := json.Marshal(r.s.WithIDs(r.ctx, v))
		must(t, err)
		must(t, json.Unmarshal(raw, &out))
		return out
	}
	if x := told(c); x["processId"] != pid || x["appId"] != aid || x["id"] != c.ID || x["processKey"] != "intake" {
		t.Errorf("case: %v", x)
	}
	if x := told(w); x["processId"] != pid || x["appId"] != aid || x["id"] != w.ID {
		t.Errorf("work: %v", x)
	}
	if x := told(r.version()); x["processId"] != pid {
		t.Errorf("version: %v", x)
	}
	x := told(map[string]any{"case": c, "work": []*store.Work{w}, "count": 3, "none": (*store.Case)(nil)})
	if x["case"].(map[string]any)["processId"] != pid || x["work"].([]any)[0].(map[string]any)["appId"] != aid || x["count"] != 3.0 || x["none"] != nil {
		t.Errorf("parts of an answer: %v", x)
	}
	if v := r.s.WithIDs(r.ctx, "as it is"); v != "as it is" {
		t.Error(v)
	}

	us, err := r.s.Uses(r.ctx, designer, "process", "intake")
	must(t, err)
	if i := slices.IndexFunc(us, func(u app.Use) bool { return u.Kind == "app" && u.Key == "alpha" }); i < 0 || us[i].ID != aid {
		t.Errorf("%+v", us)
	}
	v, err := r.s.App(r.in(amy, "alpha"), amy, nil)
	if err != nil || v.ID != aid || len(v.Parts) != 1 || v.Parts[0].ProcessID != pid {
		t.Errorf("%+v %v", v, err)
	}
	as, err := r.s.Apps(r.ctx, designer)
	must(t, err)
	d, err := r.s.AppDetail(r.ctx, designer, "alpha")
	must(t, err)
	if len(as) != 2 || as[0].ProcessIDs["intake"] != pid || d.ProcessIDs["intake"] != pid {
		t.Errorf("the case types of an app: %+v, %v", as, d.ProcessIDs)
	}
	if d, err := r.s.RunReportDoc(r.ctx, designer, &store.ReportTemplate{ID: "monthly", UID: aid, Name: "Monthly"}, nil); err != nil || d.ID != aid {
		t.Errorf("a report as it is read: %+v %v", d, err)
	}
	if ms, err := r.s.MyApps(r.ctx, amy); err != nil || len(ms) != 1 || ms[0].ID != aid {
		t.Errorf("%+v %v", ms, err)
	}
}

// A webhook names the case type and the app by their ids as well.
func TestWebhookHasIds(t *testing.T) {
	r := twoApps(t)
	must(t, second(r.s.SaveWebhook(r.ctx, admin, &store.Webhook{Name: "All", URL: "https://erp.example.test", Events: []string{"case.started"}, Active: true})))
	r.open(r.as("amy", "a-staff"), "alpha")
	ms, err := r.s.S.ListOutbox(r.ctx, "", "", 100)
	must(t, err)
	i := slices.IndexFunc(ms, func(m *store.OutboxMsg) bool { return m.Kind == "webhook" })
	if i < 0 {
		t.Fatal("nothing went out")
	}
	var body struct{ Case map[string]any }
	must(t, json.Unmarshal([]byte(ms[i].Body), &body))
	if x := body.Case; x["processKey"] != "intake" || x["processId"] != r.s.ID(r.ctx, store.KindProcess, "intake") || x["app"] != "alpha" || x["appId"] != r.s.ID(r.ctx, store.KindApp, "alpha") {
		t.Fatalf("%v", x)
	}
}

// Ids of small things: one that is there stays, anything else gets a new one.
func TestIdsNobodyMayChoose(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	odd := &store.Webhook{ID: "by-hand", Name: "Old", URL: "https://old.example.test", Events: []string{"*"}}
	must(t, s.S.PutWebhook(ctx, odd))
	h, err := s.SaveWebhook(ctx, admin, &store.Webhook{ID: "by-hand", Name: "Old", URL: "https://old.example.test", Events: []string{"*"}})
	if err != nil || h.ID != "by-hand" {
		t.Fatalf("an odd one that is there: %+v %v", h, err)
	}
	for _, sent := range []string{"", "mine", id.New()} {
		h, err := s.SaveWebhook(ctx, admin, &store.Webhook{ID: sent, Name: "New", URL: "https://new.example.test", Events: []string{"*"}})
		if err != nil || !id.Valid(h.ID) || h.ID == sent {
			t.Errorf("%q: %+v %v", sent, h, err)
		}
		v, err := s.SaveView(ctx, clerk, &store.WorkView{ID: sent, Name: "V", Columns: store.Cols("caseNumber")})
		if err != nil || !id.Valid(v.ID) || v.ID == sent {
			t.Errorf("%q: %+v %v", sent, v, err)
		}
		x, err := s.SaveAssignRule(ctx, admin, &store.AssignRule{ID: sent, Name: "R", Then: store.AssignAction{Mode: "keep"}})
		if err != nil || !id.Valid(x.ID) || x.ID == sent {
			t.Errorf("%q: %+v %v", sent, x, err)
		}
	}
	now := s.Now()
	p, err := s.SaveRounds(ctx, admin, "ops", app.RoundPlan{On: true, Rounds: []app.Round{{ID: "first", Name: "One", From: now, To: now.AddDate(0, 1, 0)}}})
	if err != nil || !id.Valid(p.Rounds[0].ID) || p.ProcessID != s.ID(ctx, store.KindProcess, "ops") {
		t.Fatalf("%+v %v", p, err)
	}
	kept := p.Rounds[0].ID
	if p, err = s.SaveRounds(ctx, admin, "ops", *p); err != nil || p.Rounds[0].ID != kept {
		t.Fatalf("%+v %v", p, err)
	}

	// panels: the text that names a figure goes with it
	d, err := s.SaveDashboard(ctx, admin, &store.Dashboard{Name: "D", Widgets: []store.Widget{
		{ID: "figs", Type: "figures", Measures: []store.Measure{{ID: "a", Label: "Cases", Agg: "count"}}}, {Type: "text", Text: "{{fig.figs.a}} cases"}}})
	must(t, err)
	if w := d.Widgets; !id.Valid(w[0].ID) || !id.Valid(w[1].ID) || w[1].Text != "{{fig."+w[0].ID+".a}} cases" {
		t.Fatalf("%+v", w)
	}
	first := d.Widgets[0].ID
	if d, err = s.SaveDashboard(ctx, admin, d); err != nil || d.Widgets[0].ID != first {
		t.Fatalf("%+v %v", d, err)
	}
}

// Whoever makes a person, they have an id beside their sign-in name.
func TestNewPeopleHaveIds(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	u, err := s.SaveProfile(ctx, admin, &store.UserProfile{ID: "new@example.test", Name: "New", Email: "new@example.test", Roles: []string{"clerk"}, Active: true})
	must(t, err)
	if !id.Valid(u.UID) || u.ID != "new@example.test" || s.ID(ctx, store.KindUser, u.ID) != u.UID {
		t.Fatalf("%+v", u)
	}
	if k, err := s.Key(ctx, store.KindUser, u.UID); err != nil || k != u.ID {
		t.Fatal(k, err)
	}
	s.TouchUser(ctx, app.Actor{ID: "came@example.test", Name: "Came"})
	if x := s.ID(ctx, store.KindUser, "came@example.test"); !id.Valid(x) {
		t.Fatalf("who signed in has %q", x)
	}
}

// A list takes no id out of a file, and its file has none.
func TestListsTravelWithoutIds(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	foreign := id.New()
	b := &importer.Bundle{Lists: []app.ListFile{{List: app.List{ID: foreign, Key: "province", Name: "Provinces"}, Entries: []app.ListEntry{{Code: "10", Label: "Bangkok"}}}}}
	must(t, second(importer.Commit(ctx, s, sysAdmin, b, "x")))
	l, err := s.List(ctx, sysAdmin, "province")
	if err != nil || !id.Valid(l.ID) || l.ID == foreign || l.ID != s.ID(ctx, store.KindList, "province") {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := s.Key(ctx, store.KindList, foreign); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("the id of the file opens the list", err)
	}

	must(t, second(s.PutForm(ctx, designer, store.Form{Key: "ask", Name: "Ask", Schema: map[string]any{"fields": []any{
		map[string]any{"key": "where", "label": "Where", "type": "select", "from": map[string]any{"list": "province"}}}}})))
	must(t, second(s.CreateProcess(ctx, designer, store.ProcessDef{Key: "intake", Name: "Intake"})))
	v, _, err := s.CreateDraft(ctx, designer, "intake", strings.Replace(oneStep, `cm:role="clerk"`, `cm:role="clerk" cm:form="ask"`, 1), "", 0)
	must(t, err)
	data, _, err := s.ExportApp(ctx, "intake", v.ID)
	must(t, err)
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	must(t, err)
	r, err := z.Open("lists/province.json")
	must(t, err)
	var file map[string]any
	must(t, json.NewDecoder(r).Decode(&file))
	if _, there := file["id"]; there || file["key"] != "province" {
		t.Fatalf("%v", file)
	}
}
