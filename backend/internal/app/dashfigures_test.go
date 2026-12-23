package app_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Two case types about one subject: budget requests by agency and purchases
// by owner unit, which share the keys "result" and "stage" for other words.
type dashRun struct {
	t   *testing.T
	s   *app.Service
	ctx context.Context
	now time.Time
	n   int
}

var dashBoss = app.Actor{ID: "boss", Name: "Boss", Roles: []string{app.RoleSupervisor}}

func dashSetup(t *testing.T) *dashRun {
	r := &dashRun{t: t, ctx: context.Background(), s: app.New(newStore(t), nil, []byte("x")), now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)}
	r.s.Now = func() time.Time { return r.now }
	agencies := []store.Option{{Value: "a", Label: "Agency A"}, {Value: "b", Label: "Agency B"}}
	kind := func(key, name, group, yes, stage string, more ...store.DataField) {
		if err := r.s.S.PutProcess(r.ctx, &store.ProcessDef{Key: key, Name: name}); err != nil {
			t.Fatal(err)
		}
		m := &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: stage}}, Data: append([]store.DataField{
			{Key: group, Label: group, Type: "enum", Options: agencies},
			{Key: "result", Label: "Result", Type: "enum", Options: []store.Option{{Value: "yes", Label: yes}}},
			{Key: "amount", Label: "Amount", Type: "money"}, {Key: "day", Label: "Day", Type: "date"}}, more...)}
		if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: key + "-1", ProcessKey: key, No: 1, Status: store.Published, Model: m}); err != nil {
			t.Fatal(err)
		}
	}
	kind("bud", "Requests", "agency", "Approved", "Asked", store.DataField{Key: "project", Label: "Project", Type: "text"})
	kind("buy", "Purchases", "unit", "Paid", "Ordered", store.DataField{Key: "lots", Label: "Lots", Type: "list", Columns: []store.DataField{
		{Key: "lines", Label: "Lines", Type: "list", Columns: []store.DataField{{Key: "price", Label: "Price", Type: "money"}}}}})
	return r
}

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s+" 10:00", time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

// add puts a case in; closed "" keeps it running.
func (r *dashRun) add(process, opened, closed string, vars map[string]any) *store.Case {
	r.t.Helper()
	r.n++
	id := fmt.Sprintf("c%d", r.n)
	c := &store.Case{ID: id, Number: "N" + id, Title: id, ProcessKey: process, VersionID: process + "-1", Status: "running", Stage: "stage",
		CreatedAt: at(opened), UpdatedAt: at(opened), Instance: &engine.Instance{ID: id, Vars: vars}}
	if closed != "" {
		c.Status, c.UpdatedAt = "completed", at(closed)
	}
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		r.t.Fatal(err)
	}
	return c
}

func (r *dashRun) rows(w store.Widget, f app.DashFilter) string {
	r.t.Helper()
	x, err := r.s.Query(r.ctx, dashBoss, w, f)
	if err != nil {
		r.t.Fatal(err)
	}
	return fmt.Sprint(x.Rows)
}

func (r *dashRun) want(what string, w store.Widget, f app.DashFilter, want string) {
	r.t.Helper()
	if got := r.rows(w, f); got != want {
		r.t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

func rule(field, op, value string) []store.ViewRule {
	return []store.ViewRule{{Field: field, Op: op, Value: value}}
}

// The period applies to the date of what is counted: opened, closed, still
// open, or a date of the case.
func TestDashboardPeriodDate(t *testing.T) {
	r := dashSetup(t)
	r.add("buy", "2026-09-01", "2026-12-10", map[string]any{"amount": 77.0, "day": "2026-12-09"}) // opened long ago, paid now
	r.add("buy", "2026-09-01", "", nil)                                                           // still running from before
	r.add("buy", "2026-12-15", "", map[string]any{"amount": 5.0, "day": "2025-12-09"})
	r.add("buy", "2026-08-01", "2026-08-05", map[string]any{"amount": 900.0, "day": "2026-08-04"})
	f := app.DashFilter{Days: 30}
	count := func(where []store.ViewRule) store.Measure { return store.Measure{Agg: "count", Where: where} }
	r.want("key figures", store.Widget{Type: "figures", Measures: []store.Measure{
		count(nil), count(rule("status", "eq", "completed")), count(rule("status", "eq", "running")),
		{Agg: "sum", Field: "data.amount", DateField: "data.day"}, {Agg: "count", DateField: "any"}}}, f, "[[ 1] [ 1] [ 2] [ 77] [ 4]]")
	r.want("closed per day", store.Widget{Type: "chart", GroupBy: "closed.day", Measures: []store.Measure{count(nil)}}, f, "[[2026-12-10 1]]")
	r.want("a widget says it for its measures", store.Widget{Type: "chart", DateField: "data.day", Measures: []store.Measure{{Agg: "sum", Field: "data.amount"}}}, f, "[[All 77]]")
	d, err := r.s.DrillDown(r.ctx, dashBoss, store.Widget{Type: "figures", Measures: []store.Measure{count(rule("status", "eq", "completed"))}}, f, app.Drill{Row: ""})
	if err != nil || d.Total != 1 || d.Rows[0][0] != "Nc1" {
		t.Fatalf("behind closed: %v %v", d, err)
	}
	// a period that is over: open at its end, though closed since
	from, to := at("2026-10-01"), at("2026-10-31")
	r.want("open in October", store.Widget{Type: "figures", Measures: []store.Measure{count(rule("status", "eq", "running"))}}, app.DashFilter{From: &from, To: &to}, "[[ 2]]")
}

func TestDashboardCalculatedFigures(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": 1000.0})
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "b", "amount": 500.0})
	r.add("buy", "2026-12-02", "", map[string]any{"unit": "a", "amount": 250.0})
	r.add("buy", "2026-12-02", "", map[string]any{"unit": "c", "amount": 40.0})
	ms := []store.Measure{
		{ID: "approved", Label: "Approved", Agg: "sum", Field: "data.amount", Process: "bud", GroupBy: "data.agency"},
		{ID: "spent", Label: "Spent", Agg: "sum", Field: "data.amount", Process: "buy", GroupBy: "data.unit", GoalFrom: "approved"},
		{ID: "left", Label: "Left", Agg: "calc", Op: "minus", A: "approved", B: "spent"},
		{ID: "used", Label: "Used", Agg: "calc", Op: "percent", A: "spent", B: "approved"},
	}
	w := store.Widget{Title: "Budget", Type: "chart", GroupBy: "data.agency", Measures: ms}
	f := app.DashFilter{Days: 30}
	// agency here is owner unit there; nothing approved: no percentage
	r.want("by agency", w, f, "[[Agency A 1000 250 750 25 1000] [Agency B 500 0 500 0 500] [c 0 40 -40 <nil> 0]]")
	res, _ := r.s.Query(r.ctx, dashBoss, w, f)
	if c := res.Cols; len(c) != 5 || c[3].Format != "percent" || c[4].Kind != "goal" || c[4].Measure != 1 {
		t.Fatalf("columns: %+v", c)
	}
	fig := store.Widget{Type: "figures", Measures: append([]store.Measure{}, ms...)}
	fig.Measures[0].Hide = true
	res, _ = r.s.Query(r.ctx, dashBoss, fig, f)
	if fmt.Sprint(res.Rows) != "[[Spent 290] [Left 1210] [Used 19.33]]" || fmt.Sprint(res.Cols[0].Goal) != "1500" || res.Cols[2].Measure != 3 {
		t.Fatalf("figures: %v %+v", res.Rows, res.Cols)
	}
	if d, err := r.s.DrillDown(r.ctx, dashBoss, w, f, app.Drill{Row: "Agency A", Measure: 3}); err != nil || d.Total != 2 {
		t.Fatalf("behind a calculated figure: %v %v", d, err)
	}
	r.want("the largest first", store.Widget{Type: "chart", GroupBy: "data.agency", Measures: ms[:1]}, f, "[[Agency A 1000] [Agency B 500]]")
	r.want("by name", store.Widget{Type: "chart", GroupBy: "data.unit", Sort: "name", Measures: []store.Measure{{Agg: "count", Process: "buy"}}}, f, "[[Agency A 1] [c 1]]")

	for name, bad := range map[string]store.Measure{
		"no operation": {ID: "x", Agg: "calc", A: "approved", B: "spent"}, "unknown figure": {ID: "x", Agg: "calc", Op: "plus", A: "approved", B: "nope"},
		"itself": {ID: "x", Agg: "calc", Op: "plus", A: "approved", B: "x"}, "unknown target": {ID: "x", Agg: "count", GoalFrom: "nope"},
	} {
		if _, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "x", Widgets: []store.Widget{{Type: "figures", Measures: append([]store.Measure{bad}, ms...)}}}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s was saved: %v", name, err)
		}
	}
	d, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "Budget", Widgets: []store.Widget{w, fig}})
	if err != nil {
		t.Fatal(err)
	}
	if text, err := r.s.ReportText(r.ctx, d); err != nil || !strings.Contains(text, "Used (%)") || !strings.Contains(text, "Target") {
		t.Fatalf("report: %v\n%s", err, text)
	}
}

// Months, quarters and budget years of any date; the budget year starts on
// 1 October.
func TestDashboardBudgetYear(t *testing.T) {
	r := dashSetup(t)
	for _, day := range []string{"2025-09-30", "2025-10-01", "2026-12-01", "2026-12-31", ""} {
		c := r.add("bud", "2026-12-10", "", map[string]any{"day": day})
		c.FiscalYear = 2027
		if err := r.s.S.PutCase(r.ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	by := func(group string) store.Widget {
		return store.Widget{Type: "chart", GroupBy: group, DateField: "any", Measures: []store.Measure{{Agg: "count"}}}
	}
	r.want("budget year", by("data.day|fiscalYear"), app.DashFilter{}, "[[2025 1] [2026 1] [2027 2]]")
	r.want("quarter", by("data.day|quarter"), app.DashFilter{}, "[[2025-Q4 1] [2026-Q1 1] [2026-Q2 0] [2026-Q3 0] [2026-Q4 0] [2027-Q1 2]]")
	r.want("month of opening", by("created.month"), app.DashFilter{}, "[[2026-12 5]]")
	r.want("budget year of the case", by("fiscalYear"), app.DashFilter{}, "[[2027 5]]")
	if got := r.rows(by("data.day|month"), app.DashFilter{}); !strings.HasPrefix(got, "[[2025-09 1] [2025-10 1] [2025-11 0]") {
		t.Errorf("months: %s", got)
	}
	// two values, one per year, in one row each
	d, err := r.s.DrillDown(r.ctx, dashBoss, by("data.day|fiscalYear"), app.DashFilter{}, app.Drill{Row: "2027"})
	if err != nil || d.Total != 2 {
		t.Fatalf("behind a budget year: %v %v", d, err)
	}
}

func TestDashboardCompareCharts(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": 10.0, "day": "2026-11-05"})
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": 4.0, "day": "2025-11-20"}) // typed in now, dated last year
	r.add("bud", "2025-11-01", "", map[string]any{"agency": "b", "amount": 7.0, "day": "2025-12-02"})
	from := at("2026-10-01")
	f := app.DashFilter{From: &from}
	w := store.Widget{Type: "chart", GroupBy: "data.day|month", Compare: true, CompareTo: "year", Measures: []store.Measure{{Label: "Amount", Agg: "sum", Field: "data.amount"}}}
	r.want("months beside those of last year", w, f, "[[2026-11 10 4] [2026-12 0 7]]")
	res, _ := r.s.Query(r.ctx, dashBoss, w, f)
	if res.Cols[1].Kind != "prev" {
		t.Fatalf("%+v", res.Cols)
	}
	if d, err := r.s.DrillDown(r.ctx, dashBoss, w, f, app.Drill{Row: "2026-12", Earlier: true}); err != nil || d.Total != 1 || d.Rows[0][0] != "Nc3" {
		t.Fatalf("behind last year: %v %v", d, err)
	}
	w.GroupBy, w.DateField = "data.agency", "data.day"
	r.want("agencies beside last year", w, f, "[[Agency A 10 4] [Agency B 0 7]]")
	fig := store.Widget{Type: "figures", Compare: true, Measures: []store.Measure{{Label: "Opened", Agg: "count"}}}
	r.want("nothing before", fig, app.DashFilter{Days: 30}, "[[Opened 2 0]]")

	// a period that is over ends at midnight: still month beside the same month
	from, to := time.Date(2025, 10, 1, 0, 0, 0, 0, time.Local), time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	r = dashSetup(t)
	r.add("bud", "2026-01-01", "", map[string]any{"amount": 5.0, "day": "2025-10-15"})
	r.add("bud", "2026-01-01", "", map[string]any{"amount": 6.0, "day": "2024-10-20"})
	r.add("bud", "2026-01-01", "", map[string]any{"amount": 9.0, "day": "2024-09-30"}) // in neither
	w.GroupBy, w.DateField, f = "data.day|month", "", app.DashFilter{From: &from, To: &to}
	r.want("last budget year by month", w, f, "[[2025-10 5 6]]")
	w.GroupBy = "data.day|fiscalYear"
	r.want("last budget year in one", w, f, "[[2026 5 6]]")
}

// What the reviewers of the figures found.
func TestDashboardPeriodsToCome(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"day": "2027-01-10"})
	r.add("bud", "2026-12-02", "", map[string]any{"day": "2026-12-15"})
	from, to := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local), time.Date(2027, 2, 1, 0, 0, 0, 0, time.Local)
	fig := store.Widget{Type: "figures", DateField: "data.day", Measures: []store.Measure{{Agg: "count"}}}
	r.want("only January", fig, app.DashFilter{Days: 31, From: &from, To: &to}, "[[ 1]]")

	// "in progress" set for the page counts like the same rule on the panel
	r = dashSetup(t)
	r.add("bud", "2026-11-05", "2026-12-05", nil)
	r.add("bud", "2026-11-06", "", nil)
	r.add("bud", "2026-11-07", "2026-11-20", nil)
	from, to = time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local), time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	run := rule("status", "eq", "running")
	count := store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "count"}}}
	r.want("on the page", count, app.DashFilter{From: &from, To: &to, Where: run}, "[[ 2]]")
	count.Where = run
	r.want("on the panel", count, app.DashFilter{From: &from, To: &to}, "[[ 2]]")
	both := store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "count"}, {Agg: "count", DateField: "created"}}}
	r.want("beside another date", both, app.DashFilter{From: &from, To: &to, Where: run}, "[[ 2] [ 1]]")

	// "today" is a day to be equal to as well (the rule reads the clock itself)
	r = dashSetup(t)
	r.now = time.Now()
	day := func(n int) string { return r.now.AddDate(0, 0, n).Format(time.DateOnly) }
	r.add("bud", day(0), "", map[string]any{"day": day(0)})
	r.add("bud", day(0), "", map[string]any{"day": day(1)})
	today := func(op string) store.Widget {
		return store.Widget{Type: "figures", DateField: "any", Where: rule("data.day", op, "today"), Measures: []store.Measure{{Agg: "count"}}}
	}
	r.want("due today", today("eq"), app.DashFilter{}, "[[ 1]]")
	r.want("another day", today("ne"), app.DashFilter{}, "[[ 1]]")
}

// "The last 30 days" is one period, on the screen, in a file and in a mail.
func TestDashboardFileCountsLikeTheScreen(t *testing.T) {
	r := dashSetup(t)
	c := r.add("bud", "2026-11-20", "", nil) // 30 days and some hours ago
	c.CreatedAt = c.CreatedAt.Add(5 * time.Hour)
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-11-21", "", nil)
	w := store.Widget{ID: "w", Type: "figures", Title: "Opened", Measures: []store.Measure{{Label: "Opened", Agg: "count"}}}
	r.want("screen", w, app.DashFilter{Days: 30}, "[[Opened 1]]")
	text, err := r.s.ReportText(r.ctx, &store.Dashboard{ID: "d", Name: "D", Owner: "boss", Days: 30, From: "now-30d", To: "now", Widgets: []store.Widget{w}})
	if err != nil || !strings.Contains(text, "Opened | 1") {
		t.Fatalf("mail: %v\n%s", err, text)
	}
}

// Two case types use one key for different words; equal words are one group.
func TestDashboardWordsPerCaseType(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "result": "yes", "project": "P"})
	r.add("buy", "2026-12-01", "", map[string]any{"unit": "a", "result": "yes", "lots": []any{
		map[string]any{"lines": []any{map[string]any{"price": 1000.0}, map[string]any{"price": 300.0}}}, map[string]any{"lines": []any{map[string]any{"price": 40.0}}}}})
	f := app.DashFilter{Days: 30}
	count := []store.Measure{{Agg: "count"}}
	r.want("options", store.Widget{Type: "chart", GroupBy: "data.result", Sort: "name", Measures: count}, f, "[[Approved 1] [Paid 1]]")
	r.want("stages", store.Widget{Type: "chart", GroupBy: "stage", Sort: "name", Measures: count}, f, "[[Asked 1] [Ordered 1]]")
	d, _ := r.s.DrillDown(r.ctx, dashBoss, store.Widget{Type: "chart", GroupBy: "data.result", Measures: count}, f, app.Drill{Row: "Paid"})
	if d.Total != 1 || d.Rows[0][2] != "Ordered" {
		t.Fatalf("behind Paid: %v", d.Rows)
	}
	// tables inside tables
	r.want("nested total", store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "sum", Field: "data.lots.lines.price"}, {Agg: "sum", Field: "data.lots.lines.#"}, {Agg: "avg", Field: "data.lots.nope"}}}, f, "[[ 1340] [ 3] [ <nil>]]")
	subs, err := r.s.DashboardFields(r.ctx, dashBoss)
	if err != nil {
		t.Fatal(err)
	}
	found := ""
	for _, x := range subs[1].Fields {
		found += x.Key + "=" + x.Label + ";"
	}
	if !strings.Contains(found, "lots.lines.price=Lots: Lines: Price;") || !strings.Contains(found, "lots.lines.#=Lots: Lines;") {
		t.Fatalf("fields: %s", found)
	}
	// a page filter that only one type has leaves the other in, and says so
	w := store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "count", Process: "bud"}, {Agg: "count", Process: "buy"}}}
	res, _ := r.s.Query(r.ctx, dashBoss, w, app.DashFilter{Days: 30, Where: rule("data.project", "eq", "Q")})
	if fmt.Sprint(res.Rows, res.Skipped) != "[[ 0] [ 1]] [{Project Purchases}]" {
		t.Fatalf("page filter: %v %v", res.Rows, res.Skipped)
	}
	// but "only for this case" never shows the cases of others
	r.want("only for this case", w, app.DashFilter{Days: 30, Match: rule("data.agency", "eq", "a")}, "[[ 1] [ 0]]")
}

func TestReportsShowWords(t *testing.T) {
	r := dashSetup(t)
	c := r.add("bud", "2026-06-01", "", map[string]any{"agency": "a", "result": "yes", "amount": 5.0, "day": "2026-12-05"})
	builder := app.Actor{ID: "dee", Roles: []string{app.RoleDesigner, app.RoleSupervisor}}
	tpl, err := r.s.SaveReportTemplate(r.ctx, builder, &store.ReportTemplate{Name: "By agency", DateField: "data.day", GroupBy: "data.agency",
		Columns: []string{"number", "stage", "data.result"}, Where: rule("data.result", "eq", "yes")})
	if err != nil {
		t.Fatal(err)
	}
	run, err := r.s.RunReportTemplate(r.ctx, builder, tpl, "", "")
	if err != nil || len(run.Groups) != 1 || run.Groups[0].Key != "Agency A" || fmt.Sprint(run.Groups[0].Rows) != "[[Nc1 Asked Approved]]" || run.Groups[0].IDs[0] != c.ID {
		t.Fatalf("%+v %v", run, err)
	}
	tpl.GroupBy = "data.day|fiscalYear"
	if run, err = r.s.RunReportTemplate(r.ctx, builder, tpl, "", ""); err != nil || run.Groups[0].Key != "2027" || run.SummaryTable().Rows[0][0] != "2570" {
		t.Fatalf("by budget year: %+v %v", run, err)
	}
	// totals of tables, as the list of conditions offers them
	r.add("buy", "2026-12-06", "", map[string]any{"lots": []any{map[string]any{}, map[string]any{}}})
	if run, err = r.s.RunReportTemplate(r.ctx, builder, &store.ReportTemplate{Columns: []string{"number"}, Where: rule("data.lots.#", "gte", "2")}, "", ""); err != nil || run.Count != 1 {
		t.Fatalf("rows of a table: %+v %v", run, err)
	}
	if _, err := r.s.SaveReportTemplate(r.ctx, dashBoss, tpl); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("changed somebody else's report: %v", err)
	}
}

func TestDashboardVersionsAndApproval(t *testing.T) {
	r := dashSetup(t)
	s, ctx := r.s, r.ctx
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	d, err := s.SaveDashboard(ctx, dashBoss, &store.Dashboard{Name: "One", Roles: []string{"*"}})
	if err != nil || d.Rev != 1 {
		t.Fatal(d, err)
	}
	mine, theirs := *d, *d
	mine.Name = "Two"
	if _, err := s.SaveDashboard(ctx, dashBoss, &mine); err != nil {
		t.Fatal(err)
	}
	theirs.Name = "Three"
	if _, err := s.SaveDashboard(ctx, admin, &theirs); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("an old copy overwrote a newer one: %v", err)
	}
	ks, err := s.KeptVersions(ctx, dashBoss, "dashboard", d.ID)
	if err != nil || len(ks) != 2 || ks[1].Name != "One" {
		t.Fatalf("kept: %v %v", ks, err)
	}
	back, err := s.BackDashboard(ctx, dashBoss, d.ID, 2, 1)
	if err != nil || back.Name != "One" || back.Rev != 3 {
		t.Fatalf("back: %+v %v", back, err)
	}

	// official: the change waits for a second person
	back.Official = true
	off, err := s.SaveDashboard(ctx, dashBoss, back)
	if err != nil {
		t.Fatal(err)
	}
	next := *off
	next.Name = "New figures"
	got, err := s.SaveDashboard(ctx, dashBoss, &next)
	if err != nil || got.Name != "One" || got.Draft == nil || got.Draft.Content.Name != "New figures" {
		t.Fatalf("draft: %+v %v", got, err)
	}
	reader := app.Actor{ID: "r1", Roles: []string{"reader"}}
	if x, err := s.Dashboard(ctx, reader, d.ID); err != nil || x.Name != "One" || x.Draft != nil {
		t.Fatalf("a reader sees the draft: %+v %v", x, err)
	}
	step := func(by app.Actor, do, reason string) (*store.Dashboard, error) {
		x, err := s.Dashboard(ctx, dashBoss, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		return s.DraftStep(ctx, by, d.ID, app.DashStep{Do: do, Rev: x.Rev, Reason: reason})
	}
	if _, err := step(admin, "approve", ""); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("approved before it was sent: %v", err)
	}
	if err := s.S.PutUser(ctx, &store.UserProfile{ID: "adm", Active: true, Roles: []string{app.RoleAdmin}}); err != nil {
		t.Fatal(err)
	}
	if _, err := step(dashBoss, "send", ""); err != nil {
		t.Fatal(err)
	}
	if ns, _ := s.S.ListNotifications(ctx, "adm", 10); len(ns) != 1 || ns[0].Kind != "dashboard-review" {
		t.Fatalf("nobody was told that a change waits: %v", ns)
	}
	if _, err := step(dashBoss, "approve", ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("approved one's own change: %v", err)
	}
	if _, err := step(reader, "approve", ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a reader approved: %v", err)
	}
	if _, err := step(admin, "return", ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("returned without a reason: %v", err)
	}
	if x, err := step(admin, "return", "wrong year"); err != nil || x.Draft.Status != "returned" || x.Name != "One" {
		t.Fatalf("return: %+v %v", x, err)
	}
	if _, err := step(dashBoss, "send", ""); err != nil {
		t.Fatal(err)
	}
	if x, err := step(admin, "approve", ""); err != nil || x.Name != "New figures" || x.Draft != nil || !x.Official || x.Owner != "boss" {
		t.Fatalf("approve: %+v %v", x, err)
	}
	if x, _ := s.Dashboard(ctx, reader, d.ID); x.Name != "New figures" {
		t.Fatalf("not live: %+v", x)
	}
}

func TestDashboardUsesAndRefs(t *testing.T) {
	r := dashSetup(t)
	s, ctx := r.s, r.ctx
	save := func(w store.Widget) (*store.Dashboard, error) {
		w.Type, w.Title = "figures", "Panel"
		return s.SaveDashboard(ctx, dashBoss, &store.Dashboard{Name: "Figures", Widgets: []store.Widget{w}})
	}
	for name, w := range map[string]store.Widget{
		"a case type": {Process: "nope"}, "a field": {Measures: []store.Measure{{Agg: "sum", Field: "data.noSuchField"}}},
		"a field of another type": {Process: "buy", GroupBy: "data.agency"},
	} {
		if _, err := save(w); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s that is not there was saved: %v", name, err)
		}
	}
	d, err := save(store.Widget{GroupBy: "data.day|month", Measures: []store.Measure{{Agg: "sum", Process: "buy", Field: "data.lots.lines.price"}}})
	if err != nil {
		t.Fatal(err)
	}
	// what an old panel named stays, so the others can still be saved
	old := &store.Dashboard{ID: "old", Name: "Old", Owner: "boss", Widgets: []store.Widget{{Type: "figures", Measures: []store.Measure{{Agg: "sum", Field: "data.setByFlow"}}}}}
	if err := s.S.PutDashboard(ctx, old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveDashboard(ctx, dashBoss, old); err != nil {
		t.Fatalf("an old dashboard cannot be saved any more: %v", err)
	}
	// and data that only the flow sets still filters
	r.add("buy", "2026-12-15", "", map[string]any{"setByFlow": "x"})
	r.add("buy", "2026-12-15", "", map[string]any{"setByFlow": "y"})
	r.want("undescribed data", store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "count"}}}, app.DashFilter{Days: 30, Where: rule("data.setByFlow", "eq", "x")}, "[[ 1]]")
	if us, err := s.Uses(ctx, designer, "field", "buy.lots"); err != nil || len(us) != 1 || us[0].Part != "Panel" {
		t.Fatalf("uses of a field: %v %v", us, err)
	}
	page := func(ref string) store.Screen {
		return store.Screen{Key: "home", Name: "Home", Kind: "portal", Layout: map[string]any{"rows": []any{map[string]any{"cols": []any{map[string]any{"widget": "dashboard", "ref": ref, "width": 12.0}}}}}}
	}
	if _, err := s.SaveScreen(ctx, designer, page("nope")); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a page with an unknown dashboard was saved: %v", err)
	}
	sc, err := s.SaveScreen(ctx, designer, page(d.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveScreen(ctx, designer, page(d.ID)); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("an old copy of a page was saved: %v", err)
	}
	if err := s.DeleteDashboard(ctx, dashBoss, d.ID); !errors.Is(err, app.ErrConflict) || !strings.Contains(err.Error(), "Home") {
		t.Fatalf("deleted a dashboard in use: %v", err)
	}
	sc.Layout = map[string]any{"rows": []any{}}
	if sc, err = s.SaveScreen(ctx, designer, *sc); err != nil || sc.Rev != 2 {
		t.Fatal(sc, err)
	}
	if err := s.DeleteDashboard(ctx, dashBoss, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BackScreen(ctx, designer, "home", 2, 1); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("went back to a page whose dashboard is gone: %v", err)
	}
}

// A dashboard on a page of an app goes into the release with it.
func TestAppPageWithDashboard(t *testing.T) {
	r := twoApps(t)
	d, err := r.s.SaveDashboard(r.ctx, designer, &store.Dashboard{Name: "Figures"})
	if err != nil {
		t.Fatal(err)
	}
	block := func(ref string) map[string]any {
		return map[string]any{"rows": []any{map[string]any{"cols": []any{map[string]any{"widget": "dashboard", "ref": ref}}}}}
	}
	if _, err := r.s.SaveScreen(r.ctx, designer, store.Screen{Key: "front", Name: "Front", Kind: "portal", Layout: block(d.ID)}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SaveScreen(r.ctx, designer, store.Screen{Key: "about", Name: "About", Kind: "case", Process: "intake", Layout: block(d.ID)}); err != nil {
		t.Fatal(err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Key: "p", Label: store.Text{Th: "หน้า"}, Kind: "page", Ref: "front"})
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	r.release("alpha")
	amy := r.as("amy", "a-staff")
	if _, err := r.s.Dashboard(r.in(amy, "alpha"), amy, d.ID); err != nil {
		t.Fatalf("the dashboard of a page is not open: %v", err)
	}
	c, _ := r.open(amy, "alpha")
	if sc, err := r.s.CasePage(r.in(amy, "alpha"), amy, c.ID); err != nil || sc == nil || sc.Key != "about" {
		t.Fatalf("page of a case: %v %v", sc, err)
	}
	// a block whose dashboard is gone is told before publishing
	if err := r.s.S.DeleteDashboard(r.ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	det, err := r.s.AppDetail(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range det.Checks {
		found = found || x.Code == "page-dashboard" && x.Args["page"] == "Front"
	}
	if !found {
		t.Fatalf("checks: %+v", det.Checks)
	}
}

// "Last month" ends where this month starts, and the month before it is
// February, whatever the number of days.
func TestDashboardPeriodEnds(t *testing.T) {
	r := dashSetup(t)
	r.now = time.Date(2026, 4, 20, 12, 0, 0, 0, time.Local)
	for _, day := range []string{"2026-01-30", "2026-02-10", "2026-03-01", "2026-03-31", "2026-04-01", "2026-05-05"} {
		r.add("bud", "2026-01-02", "", map[string]any{"day": day})
	}
	midnight := func(m time.Month, d int) *time.Time {
		x := time.Date(2026, m, d, 0, 0, 0, 0, time.Local)
		return &x
	}
	f := app.DashFilter{From: midnight(3, 1), To: midnight(4, 1)}
	fig := store.Widget{Type: "figures", DateField: "data.day", Measures: []store.Measure{{Agg: "count"}}}
	r.want("dates of March", fig, f, "[[ 2]]")
	w := store.Widget{Type: "chart", GroupBy: "data.day|month", Compare: true, Measures: []store.Measure{{Agg: "count"}}}
	r.want("February beside March", w, f, "[[2026-02 0 1] [2026-03 2 1]]")
	r.want("planned dates ahead", fig, app.DashFilter{From: midnight(4, 1), To: midnight(6, 1)}, "[[ 2]]")
	// a period that starts in the middle of a day: its first day is not in both
	from := time.Date(2026, 2, 10, 9, 0, 0, 0, time.Local)
	fig.Compare = true
	r.want("no day twice", fig, app.DashFilter{From: &from, To: midnight(4, 1)}, "[[ 3 1]]")
}

// People of an app who may not open the dashboards of the platform still see
// what stands behind the figures of its pages.
func TestAppFiguresOpen(t *testing.T) {
	r := twoApps(t)
	r.release("alpha")
	amy := r.as("amy", "a-staff")
	r.open(amy, "alpha")
	if err := r.s.S.PutAccess(r.ctx, &store.AccessPolicy{Role: "a-staff", Entries: []store.AccessEntry{{Target: "area:dashboards", Level: "none"}}}); err != nil {
		t.Fatal(err)
	}
	w, f := store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "count"}}}, app.DashFilter{Days: 30}
	if d, err := r.s.DrillDown(r.in(amy, "alpha"), amy, w, f, app.Drill{}); err != nil || d.Total != 1 {
		t.Fatalf("in the app: %v %v", d, err)
	}
	if _, err := r.s.DrillDown(r.ctx, amy, w, f, app.Drill{}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("outside: %v", err)
	}
}

// A page made before revisions is not replaced by a new one with its key.
func TestOldPageIsNotReplaced(t *testing.T) {
	r := dashSetup(t)
	rows := map[string]any{"rows": []any{}}
	if _, err := r.s.PutScreen(r.ctx, designer, store.Screen{Key: "old", Name: "Old", Kind: "portal", Layout: rows}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SaveScreen(r.ctx, designer, store.Screen{Key: "old", Name: "New", Kind: "portal", Layout: rows}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("replaced: %v", err)
	}
	sc, err := r.s.S.GetScreen(r.ctx, "old")
	if err != nil {
		t.Fatal(err)
	}
	if sc, err = r.s.SaveScreen(r.ctx, designer, *sc); err != nil || sc.Rev != 1 {
		t.Fatalf("not saved: %v %v", sc, err)
	}
}

// The scheduler does not undo what somebody saved while a report was made,
// and a dashboard deleted meanwhile does not come back.
func TestDashboardSentAndDeleted(t *testing.T) {
	r := dashSetup(t)
	d, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "One", Report: &store.Report{Enabled: true, Every: "daily", At: "11:30", Emails: []string{"a@example.test"}}})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := r.s.RunReports(r.ctx); err != nil || n != 1 {
		t.Fatalf("sent: %d %v", n, err)
	}
	x, _ := r.s.Dashboard(r.ctx, dashBoss, d.ID)
	if x.Report.LastSent == nil || x.Rev != d.Rev {
		t.Fatalf("%+v", x)
	}
	if err := r.s.DeleteDashboard(r.ctx, dashBoss, d.ID); err != nil {
		t.Fatal(err)
	}
	if ks, _ := r.s.S.ListKept(r.ctx, "dashboard", d.ID); len(ks) != 0 {
		t.Fatalf("copies of a deleted dashboard stay: %d", len(ks))
	}
	if _, err := r.s.SaveDashboard(r.ctx, dashBoss, x); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("a deleted dashboard came back: %v", err)
	}
}
