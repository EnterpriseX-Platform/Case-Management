package app_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/xuri/excelize/v2"
)

// What the reader chooses acts on every panel, on the list behind a figure and
// on the file; a file takes only filters the dashboard offers.
func TestDashboardReaderFilters(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": 1000.0, "project": "Road"})
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "b", "amount": 500.0, "project": "Bridge"})
	r.add("bud", "2026-12-01", "2026-12-05", map[string]any{"agency": "b", "amount": 20.0})
	r.add("buy", "2026-12-02", "", map[string]any{"unit": "a", "amount": 250.0})
	by := store.Widget{ID: "w1", Type: "chart", Chart: "table", Title: "By agency", GroupBy: "data.agency", Process: "bud", Switch: "data.amount", Measures: []store.Measure{{Label: "Cases", Agg: "count"}}}
	where := func(field, op, value string) app.DashFilter {
		return app.DashFilter{Days: 30, Where: rule(field, op, value)}
	}
	r.want("one agency", by, where("data.agency", "in", "b"), "[[Agency B 2]]")
	r.want("an amount", by, where("data.amount", "gte", "500"), "[[Agency A 1] [Agency B 1]]")
	// a bar that was pressed is a group in words; the other panel follows
	focus := where("data.agency", app.OpGroup, "Agency B")
	r.want("the focused group", by, focus, "[[Agency B 2]]")
	month := store.Widget{Type: "chart", GroupBy: "created.month", Process: "bud", Measures: []store.Measure{{Agg: "count"}}}
	r.want("another panel", month, focus, "[[2026-12 2]]")
	r.want("a month", by, where("created.month", app.OpGroup, "2026-11"), "[]")
	d, err := r.s.DrillDown(r.ctx, dashBoss, by, focus, app.Drill{Row: "Agency B"})
	if err != nil || d.Total != 2 {
		t.Fatalf("behind the focused group: %v %v", d, err)
	}
	// a case type without the field stays, and the panel says so
	all, _ := r.s.Query(r.ctx, dashBoss, store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "count"}}}, focus)
	if fmt.Sprint(all.Rows) != "[[ 3]]" || len(all.Skipped) != 1 || all.Skipped[0].Type != "Purchases" {
		t.Fatalf("a case type without the field: %v %v", all.Rows, all.Skipped)
	}
	all, _ = r.s.Query(r.ctx, dashBoss, store.Widget{Type: "figures", Process: "bud", Measures: []store.Measure{{Agg: "count"}}}, where("sla", app.OpGroup, "Overdue"))
	if fmt.Sprint(all.Rows) != "[[ 3]]" || len(all.Skipped) != 1 {
		t.Fatalf("a filter about work says nothing about cases: %v %v", all.Rows, all.Skipped)
	}

	// count or amount
	if x := app.Switched(by, "sum"); x.Measures[0].Agg != "sum" || x.Measures[0].Field != "data.amount" || by.Measures[0].Agg != "count" {
		t.Fatalf("switched: %+v, was %+v", x.Measures, by.Measures)
	}
	if x := app.Switched(store.Widget{Measures: by.Measures}, "sum"); x.Measures[0].Agg != "count" {
		t.Fatal("switched where the builder does not offer it")
	}

	dash, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "Budget", Widgets: []store.Widget{by},
		Filters: []store.ReaderFilter{{Field: "data.agency", Many: true, First: rule("data.agency", "in", "a")}}})
	if err != nil {
		t.Fatal(err)
	}
	sheet := func(in app.DashExportInput) string {
		t.Helper()
		f, err := r.s.ExportDashboard(r.ctx, dashBoss, dash.ID, "xlsx", in)
		if err != nil {
			t.Fatal(err)
		}
		x, err := excelize.OpenReader(bytes.NewReader(f.Data))
		if err != nil {
			t.Fatal(err)
		}
		rows, _ := x.GetRows(x.GetSheetName(0))
		return fmt.Sprint(rows[1:])
	}
	if got := sheet(app.DashExportInput{}); got != "[[Agency A 1]]" {
		t.Errorf("the page starts with its first value: %s", got)
	}
	if got := sheet(app.DashExportInput{Reader: true}); got != "[[Agency B 2] [Agency A 1]]" {
		t.Errorf("the reader took the filter away: %s", got)
	}
	if got := sheet(app.DashExportInput{Reader: true, Where: rule("data.agency", "in", "b"), As: map[string]string{dash.Widgets[0].ID: "sum"}}); got != "[[Agency B 520]]" {
		t.Errorf("the file shows what the reader chose: %s", got)
	}
	for _, bad := range [][]store.ViewRule{rule("data.project", "in", "Road"), rule("data.agency", "ne", "a"), rule("data.project", app.OpGroup, "Road")} {
		if _, err := r.s.ExportDashboard(r.ctx, dashBoss, dash.ID, "xlsx", app.DashExportInput{Reader: true, Where: bad}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("a filter the page does not offer: %v: %v", bad, err)
		}
	}
	for name, fs := range map[string][]store.ReaderFilter{"no field": {{}}, "twice": {{Field: "data.agency"}, {Field: "data.agency"}},
		"unknown field": {{Field: "data.nope"}}, "first value of another": {{Field: "data.agency", First: rule("data.project", "in", "x")}}} {
		if _, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "x", Widgets: []store.Widget{by}, Filters: fs}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s was saved: %v", name, err)
		}
	}
}

func TestDashboardTotalsAndShare(t *testing.T) {
	r := dashSetup(t)
	for i, x := range []struct {
		agency string
		amount float64
		day    string
	}{{"a", 60, "2026-12-01"}, {"a", 20, "2026-12-02"}, {"b", 10, "2026-12-01"}, {"c", 6, "2026-12-01"}, {"d", 4, "2026-12-01"}, {"a", 40, "2026-11-20"}, {"b", 20, "2026-11-20"}} {
		r.add("bud", x.day, "", map[string]any{"agency": x.agency, "amount": x.amount, "result": map[bool]string{true: "yes", false: "no"}[i%2 == 0]})
	}
	from, to := at("2026-12-01").Add(-10*time.Hour), at("2026-12-20")
	f := app.DashFilter{From: &from, To: &to}
	sum := store.Measure{Label: "Amount", Agg: "sum", Field: "data.amount"}
	avg := store.Measure{Label: "Average", Agg: "avg", Field: "data.amount"}
	w := store.Widget{Type: "chart", Chart: "table", GroupBy: "data.agency", Limit: 1, Others: true, Total: true, Share: true, Compare: true, Change: true, Measures: []store.Measure{sum, avg}}
	res, err := r.s.Query(r.ctx, dashBoss, w, f)
	if err != nil {
		t.Fatal(err)
	}
	// amount, average, both before, amount: difference and %, average: the same, share (of the amount only)
	if got := fmt.Sprint(res.Rows, res.Foot); got != "[[Agency A 80 40 40 40 40 100 0 0 80] [__others 20 6.67 20 20 0 0 -13.33 -66.67 20]] [__total 100 20 60 30 40 66.67 -10 -33.33 100]" {
		t.Errorf("totals: %s", got)
	}
	d, err := r.s.DrillDown(r.ctx, dashBoss, w, f, app.Drill{Row: app.OthersKey})
	if err != nil || d.Total != 3 {
		t.Errorf("behind the others: %v %v", d, err)
	}
	if d, err = r.s.DrillDown(r.ctx, dashBoss, w, f, app.Drill{Row: app.TotalKey}); err != nil || d.Total != 5 {
		t.Errorf("behind the total: %v %v", d, err)
	}
	w.Others, w.Limit = false, 3
	if res, _ = r.s.Query(r.ctx, dashBoss, w, f); res.More != 1 || len(res.Rows) != 3 || fmt.Sprint(res.Foot[1]) != "100" {
		t.Errorf("a group that is not listed is told, and in the total: %d %v %v", res.More, res.Rows, res.Foot)
	}
	p := store.Widget{Type: "pivot", GroupBy: "data.agency", SplitBy: "data.result", Limit: 1, Others: true, Total: true, TotalCol: true, Share: true, Measures: []store.Measure{sum}}
	res, _ = r.s.Query(r.ctx, dashBoss, p, f)
	if got := fmt.Sprint(res.Columns[1:], res.Rows, res.Foot); got != "[Approved no Total Share] [[Agency A 60 20 80 80] [__others 14 6 20 20]] [__total 74 26 100 100]" {
		t.Errorf("pivot: %s", got)
	}
	if d, err = r.s.DrillDown(r.ctx, dashBoss, p, f, app.Drill{Row: app.TotalKey, Col: "Approved"}); err != nil || d.Total != 3 {
		t.Errorf("behind the total of a column: %v %v", d, err)
	}
	// a chart keeps its series: only the others are added
	w = store.Widget{Type: "chart", Chart: "donut", GroupBy: "data.agency", Limit: 1, Others: true, Total: true, Share: true, Measures: []store.Measure{sum}}
	r.want("donut", w, f, "[[Agency A 80] [__others 20]]")
}

// Rows of a table are counted, grouped and added up; whoever may not see the
// table has none.
func TestDashboardRowsOfTable(t *testing.T) {
	r := dashSetup(t)
	v, _ := r.s.S.GetVersion(r.ctx, "bud-1")
	v.Model.Data = append(v.Model.Data, store.DataField{Key: "kpis", Label: "Indicators", Type: "list", HiddenFor: []string{"outsider"}, Columns: []store.DataField{
		{Key: "kind", Label: "Kind", Type: "enum", Options: []store.Option{{Value: "o", Label: "Output"}, {Value: "u", Label: "Outcome"}}},
		{Key: "target", Label: "Target", Type: "number"}, {Key: "due", Label: "Due", Type: "date"}}})
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	row := func(kind string, target float64, due string) any {
		return map[string]any{"kind": kind, "target": target, "due": due}
	}
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "kpis": []any{row("o", 5, "2026-12-10"), row("u", 7, "2025-01-10")}})
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "b", "kpis": []any{row("o", 11, "2026-12-11")}})
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "b"})
	f := app.DashFilter{Days: 30}
	w := store.Widget{Type: "chart", Process: "bud", Rows: "data.kpis", GroupBy: "data.kpis.kind",
		Measures: []store.Measure{{Label: "Rows", Agg: "count"}, {Label: "Target", Agg: "sum", Field: "data.kpis.target"}}}
	r.want("by a column", w, f, "[[Output 2 16] [Outcome 1 7]]")
	w.GroupBy = "data.agency"
	r.want("by a field of the case", w, f, "[[Agency A 2 12] [Agency B 1 11]]")
	w.Where = rule("data.kpis.kind", "in", "o")
	r.want("some rows", w, f, "[[Agency A 1 5] [Agency B 1 11]]")
	w.Where, w.GroupBy = nil, "data.kpis.due|month"
	r.want("a date of the row", w, f, "[[2026-12 2 16]]")
	f.Where = rule("data.kpis.kind", app.OpGroup, "Outcome")
	w.GroupBy = "data.kpis.kind"
	r.want("focused rows", w, f, "[[Outcome 1 7]]")
	r.want("cases with such a row", store.Widget{Type: "figures", Process: "bud", Measures: []store.Measure{{Agg: "count"}}}, f, "[[ 1]]")
	f.Where = nil
	d, err := r.s.DrillDown(r.ctx, dashBoss, w, f, app.Drill{Row: "Output"})
	if err != nil || d.Total != 2 || strings.Join(d.Columns, "|") != "Case|Title|Indicators: Kind|Indicators: Target|Indicators: Due|_id" || d.Rows[0][2] != "Output" {
		t.Fatalf("the rows behind a bar: %v %v", d, err)
	}
	list, err := r.s.Query(r.ctx, dashBoss, store.Widget{Type: "cases", Process: "bud", Rows: "data.kpis", Columns: []string{"data.agency", "data.kpis.target"}}, f)
	if err != nil || list.Total != 3 || list.Rows[0][len(list.Columns)-1] == "" {
		t.Fatalf("a list of rows: %v %v", list, err)
	}

	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	if _, err := r.s.SaveAccessPolicy(r.ctx, admin, &store.AccessPolicy{Role: "outsider", Entries: []store.AccessEntry{{Target: "case:bud", Level: "view"}, {Target: "area:dashboards", Level: "view"}}}); err != nil {
		t.Fatal(err)
	}
	out := app.Actor{ID: "o", Roles: []string{"outsider"}}
	if res, err := r.s.Query(r.ctx, out, w, f); err != nil || len(res.Rows) != 0 {
		t.Fatalf("rows of a hidden table: %v %v", res, err)
	}
	subs, err := r.s.DashboardFields(r.ctx, out)
	if err != nil || len(subs[0].Tables) != 0 {
		t.Fatalf("a hidden table is offered: %+v %v", subs, err)
	}
	if _, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "x", Widgets: []store.Widget{{Type: "chart", Rows: "data.kpis"}}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("rows without a case type: %v", err)
	}
}

func TestDashboardStageMoves(t *testing.T) {
	r := dashSetup(t)
	c := r.add("bud", "2026-12-01", "", nil)
	c.StageHistory = []store.StageEntry{{Stage: "stage", At: at("2026-12-01")}, {Stage: "check", At: at("2026-12-03")}, {Stage: "stage", At: at("2026-12-04")}, {Stage: "check", At: at("2026-12-08")}}
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	w := store.Widget{Type: "chart", Chart: "flow", Rows: app.MovesRows, GroupBy: "move.from", SplitBy: "move.to", Measures: []store.Measure{{Agg: "count"}}}
	res, err := r.s.Query(r.ctx, dashBoss, w, app.DashFilter{Days: 30})
	if err != nil || fmt.Sprint(res.Columns[1:], res.Rows) != "[Asked check] [[Asked <nil> 2] [check 1 <nil>]]" && fmt.Sprint(res.Columns[1:], res.Rows) != "[Asked check] [[Asked 0 2] [check 1 0]]" {
		t.Fatalf("from stage to stage: %v %v", res, err)
	}
	r.want("days in a stage", store.Widget{Type: "chart", Rows: app.MovesRows, GroupBy: "move.from", Measures: []store.Measure{{Agg: "avg", Field: "move.days"}}}, app.DashFilter{Days: 30}, "[[Asked 3] [check 1]]")
}

// The ministry, type and other facts of the organisation of a case are fields.
func TestDashboardOrganisationFacts(t *testing.T) {
	r := dashSetup(t)
	for _, o := range []store.Organization{{Code: "m1", Name: "Ministry One", Active: true}, {Code: "d1", Name: "Department 1", Active: true, Parent: "m1", Type: "Department", Attrs: map[string]string{"Region": "North"}},
		{Code: "d2", Name: "Department 2", Active: true, Parent: "m1", Type: "Office", Attrs: map[string]string{"Region": "South"}}} {
		if err := r.s.S.PutOrg(r.ctx, &o); err != nil {
			t.Fatal(err)
		}
	}
	for _, org := range []string{"d1", "d1", "d2", "m1", ""} {
		c := r.add("bud", "2026-12-01", "", nil)
		c.Organization = org
		if err := r.s.S.PutCase(r.ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	by := func(field string) store.Widget {
		return store.Widget{Type: "chart", GroupBy: field, Measures: []store.Measure{{Agg: "count"}}}
	}
	f := app.DashFilter{Days: 30}
	r.want("ministry", by("org.parent"), f, "[[Ministry One 4] [— 1]]")
	r.want("type", by("org.type"), f, "[[Department 2] [— 2] [Office 1]]")
	r.want("region", by("org.attr.Region"), f, "[[North 2] [— 2] [South 1]]")
	f.Where = rule("org.attr.Region", "in", "North,South")
	r.want("filtered by region", by("org.code"), f, "[[Department 1 2] [Department 2 1]]")
	subs, err := r.s.DashboardFields(r.ctx, dashBoss)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, x := range subs[0].Facts {
		keys = append(keys, x.Key)
	}
	// whoever may not see the field that names the organisation learns nothing about it
	v, _ := r.s.S.GetVersion(r.ctx, "bud-1")
	for i := range v.Model.Data {
		if f := &v.Model.Data[i]; f.Key == "agency" {
			f.CaseOrganization, f.HiddenFor = true, []string{"outsider"}
		}
	}
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	c := r.add("bud", "2026-12-02", "", map[string]any{"agency": "d1"})
	c.Organization = "d1"
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SaveAccessPolicy(r.ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, &store.AccessPolicy{Role: "outsider", Entries: []store.AccessEntry{{Target: "case:bud", Level: "view"}, {Target: "area:dashboards", Level: "view"}}}); err != nil {
		t.Fatal(err)
	}
	f.Where = rule("data.agency", "in", "d1")
	r.want("the one who may see it", by("org.parent"), f, "[[Ministry One 1]]")
	res, err := r.s.Query(r.ctx, app.Actor{ID: "o", Roles: []string{"outsider"}}, by("org.parent"), app.DashFilter{Days: 30})
	if err != nil {
		t.Fatal(err)
	}
	all, _ := r.s.Query(r.ctx, dashBoss, by("org.parent"), app.DashFilter{Days: 30})
	if fmt.Sprint(res.Rows) != "[[Ministry One 4] [— 2]]" || fmt.Sprint(all.Rows) != "[[Ministry One 5] [— 1]]" {
		t.Fatalf("the organisation behind a hidden field: %v, of everybody: %v", res.Rows, all.Rows)
	}
	if fmt.Sprint(keys) != "[org.code org.parent org.type org.attr.Region]" || subs[0].Facts[1].Options[0].Label != "Ministry One" {
		t.Fatalf("facts offered: %+v", subs[0].Facts)
	}
}

func TestDashboardNumberFormat(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": 12_345_678.9})
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "b", "amount": 0.0})
	two, four, five := 2, 4, 5
	fm := &store.NumberFormat{Scale: "million", Unit: "baht", Decimals: &two, Limits: []store.NumberLimit{{From: 0, Color: "red"}, {From: 1e6, Color: "green"}}, Words: []store.NumberWord{{Value: 0, Text: "none"}}}
	w := store.Widget{ID: "amounts", Type: "chart", Chart: "table", Title: "Amounts", GroupBy: "data.agency", Total: true, Help: "What was asked for",
		Measures: []store.Measure{{ID: "a", Label: "Amount", Agg: "sum", Field: "data.amount", Format: fm}}}
	figs := store.Widget{ID: "figs", Type: "figures", Title: "Figures", Measures: []store.Measure{{ID: "a", Label: "Amount", Agg: "sum", Field: "data.amount", Format: fm}, {ID: "b", Label: "Average", Agg: "avg", Field: "data.amount", Format: &store.NumberFormat{Decimals: &four}}}}
	text := store.Widget{Type: "text", Title: "Summary", Text: "## Budget\n**{{fig.figs.a}}** was asked for in {{period}}: {{filters}}.\n- {{nope}}one"}
	d, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "Budget", Where: rule("data.agency", "in", "a,b"), From: "2026-10-01T00:00:00Z", To: "now", Widgets: []store.Widget{w, figs, text}})
	if err != nil {
		t.Fatal(err)
	}
	en, err := r.s.ReportText(app.WithLang(r.ctx, "en"), d)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Agency A | 12.35 million baht", "Agency B | none", "Total | 12.35 million baht", "Average | 6,172,839.4500", "12.35 million baht was asked for in 1 Oct 2026", "agency: Agency A, Agency B."} {
		if !strings.Contains(en, want) {
			t.Errorf("no %q in\n%s", want, en)
		}
	}
	th, _ := r.s.ReportText(app.WithLang(r.ctx, "th"), d)
	for _, want := range []string{"รวม | 12.35 ล้านbaht", "1 ต.ค. 2569", "20 ธ.ค. 2569"} {
		if !strings.Contains(th, want) {
			t.Errorf("no %q in\n%s", want, th)
		}
	}
	file, err := r.s.ExportDashboard(r.ctx, dashBoss, d.ID, "xlsx", app.DashExportInput{Panel: d.Widgets[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	x, _ := excelize.OpenReader(bytes.NewReader(file.Data))
	shown, _ := x.GetCellValue(x.GetSheetName(0), "B2")
	raw, _ := x.GetCellValue(x.GetSheetName(0), "B2", excelize.Options{RawCellValue: true})
	if !strings.HasPrefix(raw, "12345678.9") || !strings.Contains(shown, "baht") {
		t.Errorf("Excel keeps the exact figure and shows it scaled: %q %q", raw, shown)
	}
	if _, err := r.s.ExportDashboard(app.WithLang(r.ctx, "th"), dashBoss, d.ID, "pdf", app.DashExportInput{}); err != nil {
		t.Fatal(err)
	}
	fm.Decimals = &five
	if _, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "x", Widgets: []store.Widget{w}}); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("five decimals: %v", err)
	}
}

// Every kind of chart prints.
func TestDashboardChartKindsPrint(t *testing.T) {
	r := dashSetup(t)
	for i := 0; i < 24; i++ {
		r.add("bud", fmt.Sprintf("2026-%02d-10", 10+i%3), "", map[string]any{"agency": string(rune('a' + i%7)), "result": []string{"yes", "no", ""}[i%3], "amount": float64(i * 1000)})
	}
	goal := 100000.0
	ms := []store.Measure{{ID: "a", Label: "Asked", Agg: "sum", Field: "data.amount", Goal: &goal}, {ID: "b", Label: "Cases", Agg: "count"}, {ID: "c", Label: "Each", Agg: "calc", Op: "percent", A: "b", B: "a"}}
	var ws []store.Widget
	for _, k := range []string{"bars", "lines", "stacked", "full", "area", "combo", "donut", "gauge", "heat", "treemap", "radar", "flow", "table"} {
		w := store.Widget{Type: "chart", Title: k, Chart: k, GroupBy: "data.agency", Measures: ms[:1]}
		switch k {
		case "stacked", "full", "heat", "flow":
			w.SplitBy = "data.result"
		case "area", "lines":
			w.GroupBy, w.Measures = "created.month", ms
		case "combo", "radar":
			w.Measures = ms
		case "gauge":
			w.GroupBy = ""
		}
		ws = append(ws, w)
	}
	d, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "Kinds", Days: 365, Widgets: ws})
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.s.ExportDashboard(r.ctx, dashBoss, d.ID, "pdf", app.DashExportInput{})
	if err != nil || !bytes.HasPrefix(f.Data, []byte("%PDF")) {
		t.Fatalf("print: %v", err)
	}
	keepFile(t, "kinds.pdf", f.Data)
	if _, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "x", Widgets: []store.Widget{{Type: "chart", Chart: "pyramid"}}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("an unknown kind was saved: %v", err)
	}
}

// A copy and a file make a new dashboard of the person's own; a file can name
// case types and fields that are called otherwise here.
func TestDashboardCopyAndFile(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": 10.0})
	d, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "Budget", Roles: []string{"*"}, Official: false, Report: &store.Report{Enabled: true, Every: "daily", Emails: []string{"a@example.test"}},
		Widgets: []store.Widget{{Type: "chart", GroupBy: "data.agency", Process: "bud"}}})
	if err != nil {
		t.Fatal(err)
	}
	reader := app.Actor{ID: "reader", Roles: []string{"reader"}}
	if _, err := r.s.CopyDashboard(r.ctx, reader, d.ID, "mine"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a reader made a copy: %v", err)
	}
	other := app.Actor{ID: "other", Roles: []string{app.RoleSupervisor}}
	c, err := r.s.CopyDashboard(r.ctx, other, d.ID, "Budget (copy)")
	if err != nil || c.ID == d.ID || c.Owner != "other" || c.Roles != nil || c.Report != nil || len(c.Widgets) != 1 {
		t.Fatalf("copy: %+v %v", c, err)
	}
	g, err := r.s.DashboardGallery(r.ctx, other)
	if err != nil || g.Cards[c.ID].Owner != "other" {
		t.Fatalf("gallery: %+v %v", g, err)
	}
	private, _ := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "Private"})
	if _, err := r.s.CopyDashboard(r.ctx, other, private.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("copied what is not shared: %v", err)
	}

	file := func() *store.Dashboard {
		return &store.Dashboard{ID: d.ID, Owner: "boss", Roles: []string{"*"}, Name: "From elsewhere", Widgets: []store.Widget{{Type: "chart", Title: "By office", Process: "budget", GroupBy: "data.office",
			Where: rule("processKey", "in", "budget"), Measures: []store.Measure{{Agg: "sum", Field: "data.cost"}, {Agg: "count", DateField: "data.on"}}}}}
	}
	miss, err := r.s.CheckDashboardFile(r.ctx, other, file(), app.DashMatch{})
	if err != nil || len(miss) != 1 || miss[0].Kind != "process" || miss[0].Key != "budget" {
		t.Fatalf("missing: %+v %v", miss, err)
	}
	m := app.DashMatch{Processes: map[string]string{"budget": "bud"}}
	if miss, err = r.s.CheckDashboardFile(r.ctx, other, file(), m); err != nil || len(miss) != 3 || miss[0].Key != "data.office" || miss[0].Process != "bud" || miss[0].Panels[0] != "By office" {
		t.Fatalf("missing fields: %+v %v", miss, err)
	}
	if _, err := r.s.ImportDashboardFile(r.ctx, other, file(), m); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a file with unknown fields was taken: %v", err)
	}
	m.Fields = map[string]string{"budget|data.office": "data.agency", "budget|data.cost": "data.amount", "budget|data.on": "data.day"}
	if miss, _ = r.s.CheckDashboardFile(r.ctx, other, file(), m); len(miss) != 0 {
		t.Fatalf("still missing: %+v", miss)
	}
	n, err := r.s.ImportDashboardFile(r.ctx, other, file(), m)
	if err != nil || n.ID == d.ID || n.Owner != "other" || n.Roles != nil {
		t.Fatalf("import: %+v %v", n, err)
	}
	if w := n.Widgets[0]; w.Process != "bud" || w.GroupBy != "data.agency" || w.Measures[0].Field != "data.amount" || w.Measures[1].DateField != "data.day" || w.Where[0].Value != "bud" {
		t.Fatalf("matched: %+v", w)
	}
	r.want("the panel works", n.Widgets[0], app.DashFilter{Days: 30}, "[[Agency A 10 0]]")
	if _, err := r.s.ImportDashboardFile(r.ctx, reader, file(), m); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a reader took a file in: %v", err)
	}
}

// Another organisation sees neither the dashboard nor the facts of these
// organisations, and the audit log tells who copied and took a file in.
func TestDashboardGalleryTenantsAndAudit(t *testing.T) {
	r := dashSetup(t)
	if err := r.s.S.PutOrg(r.ctx, &store.Organization{Code: "m1", Name: "Ministry One", Active: true, Type: "Ministry"}); err != nil {
		t.Fatal(err)
	}
	d, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "Budget", Roles: []string{"*"}, Widgets: []store.Widget{{Type: "chart", GroupBy: "org.type"}}})
	if err != nil {
		t.Fatal(err)
	}
	other := store.WithTenant(r.ctx, "elsewhere")
	if _, err := r.s.CopyDashboard(other, dashBoss, d.ID, "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("copied from another organisation: %v", err)
	}
	if g, err := r.s.DashboardGallery(other, dashBoss); err != nil || len(g.Cards) != 0 {
		t.Fatalf("the gallery of another organisation: %+v %v", g, err)
	}
	if miss, err := r.s.CheckDashboardFile(other, dashBoss, &store.Dashboard{Name: "x", Widgets: []store.Widget{{Type: "chart", Process: "bud"}}}, app.DashMatch{}); err != nil || len(miss) != 1 {
		t.Fatalf("a case type of another organisation was found: %+v %v", miss, err)
	}
	if _, err := r.s.CopyDashboard(r.ctx, dashBoss, d.ID, "Copy"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.ImportDashboardFile(r.ctx, dashBoss, &store.Dashboard{Name: "File", Widgets: []store.Widget{{Type: "text", Text: "x"}}}, app.DashMatch{}); err != nil {
		t.Fatal(err)
	}
	es, err := r.s.S.ListAudit(r.ctx, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range es {
		seen[fmt.Sprint(e.Action, " ", e.Data["note"])] = true
	}
	if !seen["dashboard.save copy"] || !seen["dashboard.save import"] {
		t.Fatalf("not in the audit log: %v", seen)
	}
}
