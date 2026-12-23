package app_test

import (
	"fmt"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// One chart counts two case types side by side, totals a column of a table,
// and every bar opens the cases it counted: the same number, no others.
func TestDashboardTwoSubjectsAndDrill(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "buy", Name: "Buying"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "buy", opsFlow, "", 2027)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	start := func(key, dept, due string, costs ...float64) {
		rows := []any{}
		for _, c := range costs {
			rows = append(rows, map[string]any{"cost": c})
		}
		if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: key, FiscalYear: 2027, Vars: map[string]any{"dept": dept, "due": due, "items": rows}}); err != nil {
			t.Fatal(err)
		}
	}
	start("ops", "IT", "2026-10-01", 100, 50)
	start("ops", "IT", "2026-12-01", 7)
	start("ops", "Legal", "2026-12-01", 1000)
	start("buy", "IT", "2026-10-01", 30, 30, 30)

	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	f := app.DashFilter{Days: 30}
	w := store.Widget{Type: "chart", GroupBy: "data.dept", Measures: []store.Measure{
		{Label: "Requests", Agg: "count", Process: "ops"},
		{Label: "Purchases", Agg: "count", Process: "buy"},
		{Label: "Asked", Agg: "sum", Field: "data.items.cost", Process: "ops"},
		{Label: "Lines", Agg: "sum", Field: "data.items.#"},
	}}
	r, err := s.Query(ctx, boss, w, f)
	if err != nil || fmt.Sprint(r.Rows) != "[[IT 2 1 157 6] [Legal 1 0 1000 1]]" {
		t.Fatalf("two subjects: %v %v", r, err)
	}
	for i, want := range []int{2, 1, 2, 3} {
		d, err := s.DrillDown(ctx, boss, w, f, app.Drill{Row: "IT", Measure: i})
		if err != nil || d.Total != want || len(d.Rows) != want {
			t.Fatalf("behind measure %d: %v %v", i, d, err)
		}
	}
	d, _ := s.DrillDown(ctx, boss, w, f, app.Drill{Row: "IT", Measure: 2})
	if sum := d.Rows[0][4].(float64) + d.Rows[1][4].(float64); sum != 157 {
		t.Fatalf("the added figure is not listed: %v %v", d.Columns, d.Rows)
	}

	pivot := store.Widget{Type: "pivot", GroupBy: "data.dept", SplitBy: "processKey", Measures: []store.Measure{{Label: "Cases", Agg: "count"}}}
	if d, err := s.DrillDown(ctx, boss, pivot, f, app.Drill{Row: "IT", Col: "Buying"}); err != nil || d.Total != 1 {
		t.Fatalf("behind a cell: %v %v", d, err)
	}
	fig := store.Widget{Type: "figures", Process: "ops", Measures: []store.Measure{{Label: "All", Agg: "count"}, {Label: "Late", Agg: "count", Where: []store.ViewRule{{Field: "data.due", Op: "lt", Value: "2026-11-01"}}}}}
	if r, _ := s.Query(ctx, boss, fig, f); fmt.Sprint(r.Rows) != "[[All 3] [Late 1]]" {
		t.Fatalf("figures of one subject, dates compared: %v", r.Rows)
	}
	if d, err := s.DrillDown(ctx, boss, fig, f, app.Drill{Row: "Late", Measure: 1}); err != nil || d.Total != 1 {
		t.Fatalf("behind a figure: %v %v", d, err)
	}
	if d, err := s.DrillDown(ctx, boss, store.Widget{Type: "sla"}, f, app.Drill{Row: "No SLA"}); err != nil {
		t.Fatal(err)
	} else if r, _ := s.Query(ctx, boss, store.Widget{Type: "sla"}, f); fmt.Sprint(r.Rows[3][1]) != fmt.Sprint(d.Total) {
		t.Fatalf("behind the SLA bar: %v, bar %v", d, r.Rows)
	}

	// who may see only the IT cases finds only those behind a bar
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	if _, err := s.SaveAccessPolicy(ctx, admin, &store.AccessPolicy{Role: "viewer", Entries: []store.AccessEntry{
		{Target: "case:ops", Level: "view", Scope: []store.ViewRule{{Field: "data.dept", Op: "eq", Value: "IT"}}},
		{Target: "case:buy", Level: "none"}, {Target: "area:dashboards", Level: "view"}}}); err != nil {
		t.Fatal(err)
	}
	v1 := app.Actor{ID: "v1", Roles: []string{"viewer"}}
	if d, err := s.DrillDown(ctx, v1, store.Widget{Type: "figures", Measures: []store.Measure{{Label: "All", Agg: "count"}}}, f, app.Drill{Row: "All"}); err != nil || d.Total != 2 {
		t.Fatalf("drill-down shows more than the person may see: %v %v", d, err)
	}
	subs, err := s.DashboardFields(ctx, v1)
	if err != nil || len(subs) != 1 || subs[0].Key != "ops" {
		t.Fatalf("subjects of a limited viewer: %v %v", subs, err)
	}
}

// A quiet month shows as zero instead of being left out.
func TestDashboardQuietPeriods(t *testing.T) {
	s, ctx, now := opsSetup(t, &flaky{})
	start := func() {
		if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027}); err != nil {
			t.Fatal(err)
		}
	}
	start()
	*now = now.AddDate(0, 3, 0) // over the new year
	start()
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	for unit, want := range map[string]int{"month": 4, "week": 15, "day": 93} {
		r, err := s.Query(ctx, boss, store.Widget{Type: "chart", GroupBy: "created." + unit, Measures: []store.Measure{{Label: "Cases", Agg: "count"}}}, app.DashFilter{Days: 200})
		if err != nil || len(r.Rows) != want || fmt.Sprint(r.Rows[0][1], r.Rows[1][1], r.Rows[want-1][1]) != "1 0 1" {
			t.Fatalf("%s: %d rows, want %d: %v %v", unit, len(r.Rows), want, r, err)
		}
	}
}
