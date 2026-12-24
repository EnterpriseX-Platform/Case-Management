package app_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func (r *dashRun) table(by app.Actor, in app.ListAsk) *app.ListAnswer {
	r.t.Helper()
	a, err := r.s.CaseTable(r.ctx, by, in)
	if err != nil {
		r.t.Fatal(err)
	}
	return a
}

func listed(a *app.ListAnswer) string {
	var out []string
	for _, r := range a.Rows {
		out = append(out, r.ID)
	}
	return strings.Join(out, " ")
}

func list(columns string) store.WorkView {
	return store.WorkView{Name: "x", Columns: store.Cols(strings.Fields(columns)...)}
}

func TestCaseListFiltersSortsAddsUp(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-10-01", "", map[string]any{"agency": "a", "amount": 100.0, "project": "เขื่อน"})                                                                                   // c1
	r.add("bud", "2026-10-02", "", map[string]any{"agency": "b", "amount": 1000.0, "project": "กำแพง"})                                                                                   // c2
	r.add("bud", "2026-10-03", "2026-11-03", map[string]any{"agency": "a", "amount": 30.5, "project": "ขยายถนน"})                                                                         // c3
	r.add("bud", "2026-10-04", "", map[string]any{"agency": "a"})                                                                                                                         // c4
	r.add("buy", "2025-10-05", "", map[string]any{"unit": "a", "amount": 7.0, "lots": []any{map[string]any{"lines": []any{map[string]any{"price": 2.0}, map[string]any{"price": 3.0}}}}}) // c5

	v := list("number caseType data.agency data.amount status ageDays progress data.lots.lines.price")
	a := r.table(dashBoss, app.ListAsk{WorkView: v})
	if listed(a) != "c4 c3 c2 c1 c5" || a.Total != 5 || a.Sums["data.amount"] != 1137.5 || a.Sums["data.lots.lines.price"] != 5 {
		t.Fatalf("%s %d %v", listed(a), a.Total, a.Sums)
	}
	if got := fmt.Sprint(a.Rows[2].Cells); got != "[Nc2 Requests Agency B 1000 running 79 0 <nil>]" {
		t.Fatalf("cells %s", got)
	}
	if a.Rows[1].Bars["progress"] != 100 {
		t.Fatalf("a finished case is not full: %v", a.Rows[1].Bars)
	}

	v.SortBy, v.SortDesc = "data.amount", true
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); listed(a) != "c2 c1 c3 c5 c4" {
		t.Fatalf("largest amount first, none last: %s", listed(a))
	}
	v.SortBy, v.SortDesc = "data.project", false
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, More: rule("caseType", "eq", "bud")}); listed(a) != "c2 c3 c1 c4" {
		t.Fatalf("Thai order: %s", listed(a))
	}
	for _, x := range []struct {
		field, op, value, want string
	}{
		{"data.amount", "gte", "100", "c1 c2"}, {"data.agency", "in", "b, a", "c1 c2 c3 c4"}, {"data.amount", "empty", "", "c4"},
		{"createdAt", "lt", "2026-10-02", "c1 c5"}, {"status", "in", "completed", "c3"}, {"ageDays", "gt", "79", "c5 c1"},
	} {
		v := list("title")
		v.SortBy = "createdAt"
		if x.field == "createdAt" {
			v.SortBy = "number"
		}
		v.Filters = rule(x.field, x.op, x.value)
		if got := listed(r.table(dashBoss, app.ListAsk{WorkView: v})); got != x.want {
			t.Errorf("%s %s %s: %s, want %s", x.field, x.op, x.value, got, x.want)
		}
	}

	// pages: every case once, the total of all of them on each
	v = list("title data.amount")
	v.Size = 2
	var seen []string
	for p := 1; p <= 3; p++ {
		a := r.table(dashBoss, app.ListAsk{WorkView: v, Page: p})
		seen = append(seen, listed(a))
		if a.Total != 5 || a.Sums["data.amount"] != 1137.5 {
			t.Fatalf("page %d: %d %v", p, a.Total, a.Sums)
		}
	}
	if s := strings.Join(seen, " | "); s != "c4 c3 | c2 c1 | c5" {
		t.Fatalf("pages %s", s)
	}
	if a := r.table(dashBoss, app.ListAsk{WorkView: v, Page: 9}); a.Page != 3 {
		t.Fatalf("a page behind the last: %d", a.Page)
	}

	// groups with their own totals; the colours of rows and cells
	v = list("title data.amount")
	v.GroupBy = "data.agency"
	v.Highlight = []store.ViewHighlight{{When: rule("data.amount", "gt", "500"), Color: "red"}, {When: rule("data.agency", "eq", "a"), Color: "blue", Column: "title"}}
	a = r.table(dashBoss, app.ListAsk{WorkView: v, More: rule("caseType", "eq", "bud")})
	if len(a.Groups) != 2 || a.Groups[0].Label != "Agency A" || a.Groups[0].Count != 3 || a.Groups[0].Sums["data.amount"] != 130.5 || listed(a) != "c4 c3 c1 c2" {
		t.Fatalf("groups %+v %s", a.Groups, listed(a))
	}
	if a.Rows[3].Color != "red" || a.Rows[0].Color != "" || a.Rows[0].Colors["title"] != "blue" || a.Rows[3].Group != 1 {
		t.Fatalf("colours %+v", a.Rows)
	}

	// what is on paper is what is on the screen
	f, err := r.s.ExportList(r.ctx, dashBoss, app.ListAsk{WorkView: v}, "xlsx", app.ListPrint{Title: "T", Words: map[string]string{"Total": "รวม"}})
	if err != nil || len(f.Data) == 0 {
		t.Fatal(err)
	}
	au, _ := r.s.S.ListAudit(r.ctx, "", 5)
	if len(au) == 0 || au[0].Action != "export.cases" {
		t.Fatalf("an export leaves no trace: %+v", au)
	}
}

func TestCaseListSearch(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-10-01", "", map[string]any{"project": "Harbour wall", "amount": 5.0})
	c := r.add("bud", "2026-10-02", "", map[string]any{"project": "Bridge", "amount": 7.0})
	c.Title = "Harbour bridge"
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-10-03", "", map[string]any{"project": "Road", "amount": 11.0})
	v := list("title data.amount")
	v.Q = "harbour"
	a := r.table(dashBoss, app.ListAsk{WorkView: v, Hits: true})
	if listed(a) != "c2 c1" || a.Total != 2 || a.Sums["data.amount"] != 12 {
		t.Fatalf("%s %d %v", listed(a), a.Total, a.Sums)
	}
	if a.Rows[0].Where != "Case" || a.Rows[1].Where != "Project" || len(a.Rows[1].Text) == 0 {
		t.Fatalf("where: %q %q", a.Rows[0].Where, a.Rows[1].Where)
	}
	v.Q = "harbour -bridge"
	if a := r.table(dashBoss, app.ListAsk{WorkView: v}); listed(a) != "c1" {
		t.Fatalf("without a word: %s", listed(a))
	}
}

// Nothing hidden can be read, found, sorted, added up or exported.
func TestCaseListKeepsRights(t *testing.T) {
	r := dashSetup(t)
	m := &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: "S"}}, Data: []store.DataField{
		{Key: "salary", Label: "Salary", Type: "money", HiddenFor: []string{"clerk"}}, {Key: "account", Label: "Account", Type: "text", Mask: true},
		{Key: "diag", Label: "Diagnosis", Type: "text", LogView: true}, {Key: "dept", Label: "Department", Type: "text"}}}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "bud-1", ProcessKey: "bud", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-10-01", "", map[string]any{"salary": 90000.0, "account": "1234567890", "diag": "flu", "dept": "IT"})
	r.add("bud", "2026-10-02", "", map[string]any{"salary": 10.0, "account": "9", "diag": "none", "dept": "HR"})
	r.add("buy", "2026-10-03", "", map[string]any{"amount": 5.0})
	for _, p := range []*store.AccessPolicy{
		{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:bud", Level: "view", Scope: rule("data.dept", "eq", "IT")}}},
		{Role: "finance", Entries: []store.AccessEntry{{Target: "case:buy", Level: "view"}, {Target: "case:bud", Level: "view"}}}} {
		if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, p); err != nil {
			t.Fatal(err)
		}
	}
	v := list("title data.salary data.account data.diag")
	a := r.table(clerk, app.ListAsk{WorkView: v})
	if listed(a) != "c1" || a.Total != 1 || a.Rows[0].Cells[1] != nil || a.Rows[0].Cells[3] != nil || a.Rows[0].Cells[2] == "1234567890" || a.Sums["data.salary"] != 0 {
		t.Fatalf("%s %+v %v", listed(a), a.Rows, a.Sums)
	}
	if a := r.table(clerk, app.ListAsk{WorkView: v, Only: true, Sum: "data.salary"}); a.Sums["data.salary"] != 0 {
		t.Fatalf("a number tile tells the total of a hidden field: %v", a.Sums)
	}
	for _, f := range [][]store.ViewRule{rule("data.salary", "gt", "5"), rule("data.account", "eq", "1234567890"), rule("data.diag", "filled", "")} {
		if a := r.table(clerk, app.ListAsk{WorkView: list("title"), More: f}); a.Total != 0 {
			t.Errorf("a condition on %s tells its value", f[0].Field)
		}
	}
	for _, q := range []string{"flu", "1234567890"} {
		v := list("title")
		v.Q = q
		if a := r.table(clerk, app.ListAsk{WorkView: v, Hits: true}); a.Total != 0 {
			t.Errorf("a search for %q finds a hidden value", q)
		}
	}
	fin := app.Actor{ID: "fin", Roles: []string{"finance"}}
	if a := r.table(fin, app.ListAsk{WorkView: list("title data.salary")}); a.Total != 3 || a.Sums["data.salary"] != 90010 {
		t.Fatalf("finance sees %d %v", a.Total, a.Sums)
	}
	// another organisation has none of it
	other := *r
	other.ctx = store.WithTenant(r.ctx, "elsewhere-"+fmt.Sprint(time.Now().UnixNano()))
	if a := other.table(dashBoss, app.ListAsk{WorkView: list("title")}); a.Total != 0 {
		t.Fatalf("cases of another tenant: %d", a.Total)
	}
}

func TestSavedCaseLists(t *testing.T) {
	r := dashSetup(t)
	mine := list("title data.amount")
	mine.Kind = app.KindCases
	v, err := r.s.SaveView(r.ctx, clerk, &mine)
	if err != nil {
		t.Fatal(err)
	}
	if ws, _ := r.s.Views(r.ctx, clerk); len(ws) != 0 {
		t.Fatal("a list of cases stands among the views of the work list")
	}
	if _, err := r.s.CaseView(r.ctx, approver, v.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("somebody else's list: %v", err)
	}
	try := *v
	if try.Shared = true; true {
		if _, err := r.s.SaveView(r.ctx, clerk, &try); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("a clerk shares: %v", err)
		}
	}
	bad := list("title password")
	bad.Kind = app.KindCases
	if _, err := r.s.SaveView(r.ctx, clerk, &bad); err == nil {
		t.Fatal("a column that is not there")
	}
	team := list("title")
	team.Kind, team.Shared, team.Default, team.Roles = app.KindCases, true, true, []string{"clerk"}
	tv, err := r.s.SaveView(r.ctx, dashBoss, &team)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := r.s.CaseLists(r.ctx, clerk)
	if err != nil || len(ls.Lists) != 2 || ls.Default != tv.ID || ls.Lists[0].From != "shared" || ls.Lists[0].MayEdit {
		t.Fatalf("%+v %v", ls, err)
	}
	if ls, _ := r.s.CaseLists(r.ctx, app.Actor{ID: "x", Roles: []string{"hr"}}); len(ls.Lists) != 0 {
		t.Fatalf("a role it is not shared with: %+v", ls)
	}
	// a page that shows it keeps it
	page := store.Screen{Key: "p", Name: "P", Kind: "page", Layout: map[string]any{"rows": []any{map[string]any{"cols": []any{map[string]any{"widget": "list", "ref": tv.ID}}}}}}
	if _, err := r.s.PutScreen(r.ctx, designer, page); err != nil {
		t.Fatal(err)
	}
	if err := r.s.DeleteView(r.ctx, dashBoss, tv.ID); err == nil {
		t.Fatal("a list that a page shows was deleted")
	}
}

// Lists of an app travel with its releases, and show only its cases.
func TestAppLists(t *testing.T) {
	r := twoApps(t)
	amy, bob := r.as("amy", "a-staff"), r.as("bob", "b-staff")
	r.open(amy, "alpha")
	r.open(amy, "alpha")
	r.open(bob, "beta")
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := a.Draft
	open := list("title stage")
	open.Name, open.ID, open.Filters = "เปิดอยู่", "l1", rule("status", "eq", "running")
	boss := list("title")
	boss.Name, boss.ID, boss.Roles = "ผู้บริหาร", "l2", []string{"clerk"}
	d.Lists = []store.WorkView{open, boss}
	d.Menu = append(d.Menu, store.AppMenu{Key: "l", Label: store.Text{Th: "เปิดอยู่"}, Kind: "list", Ref: "l1", Count: "own"},
		store.AppMenu{Key: "gone", Label: store.Text{Th: "หาย"}, Kind: "list", Ref: "nothing"})
	d.Period = &store.AppPeriod{By: "fiscalYear"}
	a, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d})
	if err != nil {
		t.Fatal(err)
	}
	if ls, _ := r.s.CaseLists(r.in(amy, "alpha"), amy); len(ls.Lists) != 0 {
		t.Fatal("a draft shows before it is released")
	}
	det, _ := r.s.AppDetail(r.ctx, designer, "alpha")
	found := false
	for _, c := range det.Checks {
		found = found || c.Code == "menu-broken"
	}
	if !found {
		t.Fatalf("a menu entry for a list that is not there passes the check: %+v", det.Checks)
	}
	d.Menu = d.Menu[:len(d.Menu)-1]
	if _, err = r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); err != nil {
		t.Fatal(err)
	}
	r.release("alpha")
	ctx := r.in(amy, "alpha")
	ls, _ := r.s.CaseLists(ctx, amy)
	x, err := r.s.CaseTable(ctx, amy, app.ListAsk{List: "l1"})
	if err != nil || len(ls.Lists) != 2 || x.Total != 2 {
		t.Fatalf("%+v %+v %v", ls, x, err)
	}
	if _, err := r.s.CaseTable(r.in(bob, "beta"), bob, app.ListAsk{List: "l1"}); err == nil {
		t.Fatal("a list of alpha opened in beta")
	}
	n, err := r.s.MenuCounts(ctx, amy, 0)
	if err != nil || n["w"] != 2 || n["l"] != 2 || len(n) != 2 {
		t.Fatalf("counts %v %v", n, err)
	}

	// the year: chosen, remembered, followed by lists and their numbers
	v, _ := r.s.App(ctx, amy, nil)
	if v.Period == nil || len(v.Period.Years) == 0 || v.Period.Year != v.Period.Years[0] {
		t.Fatalf("period %+v", v.Period)
	}
	year := v.Period.Year
	if x, _ := r.s.CaseTable(ctx, amy, app.ListAsk{List: "l1", Year: year}); x.Total != 2 {
		t.Fatalf("this year %d", x.Total)
	}
	if x, _ := r.s.CaseTable(ctx, amy, app.ListAsk{List: "l1", Year: year - 1}); x.Total != 0 {
		t.Fatalf("last year %d", x.Total)
	}
	if n, _ := r.s.MenuCounts(ctx, amy, year-1); n["l"] != 0 || n["w"] != 2 {
		t.Fatalf("counts of last year %v", n)
	}
	if err := r.s.SetYear(ctx, amy, 0); err != nil {
		t.Fatal(err)
	}
	if v, _ = r.s.App(ctx, amy, nil); v.Period.Year != 0 {
		t.Fatal("the choice is forgotten")
	}
	if v, _ = r.s.App(ctx, r.as("ann", "a-staff"), nil); v.Period.Year != year {
		t.Fatal("the choice of one person is that of another")
	}
	if err := r.s.SetYear(r.in(bob, "beta"), bob, year); err == nil {
		t.Fatal("an app without years has a year")
	}

	// in a pack
	data, _, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	if err != nil || len(data) == 0 {
		t.Fatal(err)
	}
}

func TestPins(t *testing.T) {
	r := twoApps(t)
	amy, bob := r.as("amy", "a-staff"), r.as("bob", "b-staff")
	c, _ := r.open(amy, "alpha")
	ctx := r.in(amy, "alpha")
	if err := r.s.Pin(ctx, amy, app.Place{Kind: "case", Ref: c.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Pin(ctx, amy, app.Place{Kind: "entry", Ref: "w"}, true); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Visited(ctx, amy, c.ID); err != nil {
		t.Fatal(err)
	}
	p, err := r.s.MyPlaces(ctx, amy)
	if err != nil || len(p.Pins) != 2 || p.Pins[0].Label == "" || len(p.Recent) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	if err := r.s.Pin(r.in(bob, "beta"), bob, app.Place{Kind: "case", Ref: c.ID}, true); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("bob pins a case of alpha: %v", err)
	}
	if err := r.s.Pin(ctx, amy, app.Place{Kind: "case", Ref: c.ID}, false); err != nil {
		t.Fatal(err)
	}
	if p, _ = r.s.MyPlaces(ctx, amy); len(p.Pins) != 1 {
		t.Fatalf("%+v", p)
	}
}

// Blocks come only to who they are for, in their time.
func TestBlocksForRolesAndDays(t *testing.T) {
	r := twoApps(t)
	block := func(name string, more map[string]any) any {
		b := map[string]any{"widget": "banner", "text": name}
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	day := func(n int) string { return r.s.Now().AddDate(0, 0, n).Format(time.DateOnly) }
	page := store.Screen{Key: "start", Name: "S", Kind: "page", Layout: map[string]any{"rows": []any{map[string]any{"cols": []any{
		block("all", nil), block("clerks", map[string]any{"roles": []any{"clerk"}}), block("others", map[string]any{"roles": []any{"judge"}})}},
		map[string]any{"cols": []any{block("now", map[string]any{"from": day(-1), "until": day(0)}), block("over", map[string]any{"until": day(-1)}), block("later", map[string]any{"from": day(1)})}},
		map[string]any{"cols": []any{block("never", map[string]any{"roles": []any{"judge"}})}}}}}
	if _, err := r.s.PutScreen(r.ctx, designer, page); err != nil {
		t.Fatal(err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := a.Draft
	d.Menu = append(d.Menu, store.AppMenu{Key: "p", Label: store.Text{Th: "หน้า"}, Kind: "page", Ref: "start"})
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); err != nil {
		t.Fatal(err)
	}
	r.release("alpha")
	see := func(by app.Actor) string {
		sc, err := r.s.Screen(r.in(by, "alpha"), by, "start")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		rows, _ := sc.Layout["rows"].([]any)
		for _, x := range rows {
			for _, c := range x.(map[string]any)["cols"].([]any) {
				out = append(out, fmt.Sprint(c.(map[string]any)["text"]))
			}
		}
		return fmt.Sprint(len(rows), out)
	}
	if got := see(r.as("amy", "a-staff")); got != "2 [all clerks now]" {
		t.Fatalf("a clerk sees %s", got)
	}
	bad := page
	bad.Key = "bad"
	for _, b := range []map[string]any{{"url": "javascript:alert(1)"}, {"tone": "pink"}, {"from": "soon"}, {"from": day(2), "until": day(1)}} {
		bad.Layout = map[string]any{"rows": []any{map[string]any{"cols": []any{block("x", b)}}}}
		if _, err := r.s.PutScreen(r.ctx, designer, bad); err == nil {
			t.Errorf("accepted %v", b)
		}
	}
}

// A number tile and a list on a page, and what travels with the app.
func TestListsOnPages(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	r.open(amy, "alpha")
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := a.Draft
	l := list("title stage")
	l.Name, l.ID = "ทั้งหมด", "l1"
	d.Lists = []store.WorkView{l}
	d.Menu = append(d.Menu, store.AppMenu{Key: "p", Label: store.Text{Th: "หน้า"}, Kind: "page", Ref: "nums"})
	page := store.Screen{Key: "nums", Name: "N", Kind: "portal", Layout: map[string]any{"rows": []any{map[string]any{"cols": []any{
		map[string]any{"widget": "tile", "source": "list", "ref": "l1", "tone": "blue"}, map[string]any{"widget": "list", "ref": "l1", "roles": []any{"clerk"}}}}}}}
	if _, err := r.s.PutScreen(r.ctx, designer, page); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.ListChoices(r.ctx, amy); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("the lists of every app are told to a clerk: %v", err)
	}
	cs, err := r.s.ListChoices(r.ctx, designer)
	if err != nil || len(cs) != 1 || cs[0].ID != "l1" || cs[0].App.String() == "" {
		t.Fatalf("%+v %v", cs, err)
	}
	pack, _, err := r.s.ExportWholeApp(r.ctx, admin, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(pack), int64(len(pack)))
	if err != nil {
		t.Fatal(err)
	}
	var af app.AppFile
	var sc store.Screen
	for name, to := range map[string]any{"app.json": &af, "screens/nums.json": &sc} {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.NewDecoder(f).Decode(to); err != nil {
			t.Fatal(err)
		}
	}
	if len(af.Content.Lists) != 1 || af.Content.Lists[0].ID != "l1" || !strings.Contains(fmt.Sprint(sc.Layout), "ref:l1") {
		t.Fatalf("the pack lost the list: %+v %v", af.Content.Lists, sc.Layout)
	}
	other := app.New(newStore(t), nil, []byte("x"))
	if _, err := other.PutScreen(r.ctx, admin, sc); err != nil {
		t.Fatalf("the page cannot be imported: %v", err)
	}
	got, err := other.ImportAppDraft(r.ctx, admin, &app.AppFile{Key: "alpha", Content: store.AppContent{Name: af.Content.Name, Lists: af.Content.Lists, Menu: d.Menu[len(d.Menu)-1:]}}, nil)
	if err != nil || len(got.Draft.Lists) != 1 || got.Draft.Lists[0].ID != "l1" {
		t.Fatalf("%+v %v", got, err)
	}
}

// CM_LIST_CASES=30000 measures a list over that many cases.
func TestCaseListSpeed(t *testing.T) {
	n := 0
	if fmt.Sscan(os.Getenv("CM_LIST_CASES"), &n); n == 0 {
		t.Skip("set CM_LIST_CASES")
	}
	r := dashSetup(t)
	pad := strings.Repeat("long text of a form ", 150)
	for i := range n {
		id := fmt.Sprintf("s%d", i)
		c := &store.Case{ID: id, Number: "S" + id, Title: "Case " + id, ProcessKey: "bud", VersionID: "bud-1", Status: "running", Stage: "stage", CreatedBy: "amy",
			CreatedAt: at("2026-10-01").Add(time.Duration(i) * time.Minute), UpdatedAt: at("2026-10-01"),
			Instance: &engine.Instance{ID: id, Vars: map[string]any{"agency": "a", "amount": float64(i), "project": pad}}}
		if err := r.s.S.PutCase(r.ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:bud", Level: "view", OwnOrganization: true}}}); err != nil {
		t.Fatal(err)
	}
	h := time.Now()
	r.s.S.CaseHeads(r.ctx, store.HeadQuery{Vars: []string{"agency", "amount"}})
	t.Logf("read in %v", time.Since(h))
	v := list("title data.agency data.amount step assignee")
	v.SortBy, v.SortDesc, v.GroupBy = "data.amount", true, "data.agency"
	for _, by := range []app.Actor{dashBoss, clerk} {
		for range 2 {
			at := time.Now()
			a := r.table(by, app.ListAsk{WorkView: v})
			t.Logf("%s: %d cases in %v", by.ID, a.Total, time.Since(at))
		}
	}
}
