package app_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/xuri/excelize/v2"
)

// An amount is written in one way in dashboards, reports, lists and their files.
func TestMoneyIsWrittenAlike(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": 1234.5})
	r.add("bud", "2026-12-02", "", map[string]any{"agency": "b", "amount": 2000.0})
	r.add("buy", "2026-12-02", "", map[string]any{"unit": "a", "amount": 5.0, "lots": []any{map[string]any{"lines": []any{map[string]any{"price": 10.5}}}}})
	sum := store.Measure{ID: "s", Label: "Sum", Agg: "sum", Field: "data.amount"}
	n := store.Measure{ID: "n", Label: "Cases", Agg: "count"}
	calc := func(id, op, a, b string) store.Measure {
		return store.Measure{ID: id, Label: id, Agg: app.Calc, Op: op, A: a, B: b}
	}
	w := store.Widget{ID: "f", Type: "figures", Title: "Figures", Process: "bud",
		Measures: []store.Measure{sum, n, calc("each", "divide", "s", "n"), calc("part", "percent", "s", "s"), calc("twice", "plus", "s", "s"), calc("ratio", "divide", "s", "s"), {ID: "age", Label: "Age", Agg: "avg", Field: "ageDays"}}}
	res, err := r.s.Query(r.ctx, dashBoss, w, app.DashFilter{Days: 30})
	if err != nil {
		t.Fatal(err)
	}
	var money []bool
	for _, c := range res.Cols {
		money = append(money, c.Money)
	}
	if !slices.Equal(money, []bool{true, false, true, false, true, false, false}) {
		t.Fatalf("which figures are amounts: %v", money)
	}
	// the total of a table inside a table, of no case type in particular
	lots := store.Widget{Type: "figures", Title: "Lots", Measures: []store.Measure{{Label: "Lots", Agg: "sum", Field: "data.lots.lines.price"}}}
	if res, err = r.s.Query(r.ctx, dashBoss, lots, app.DashFilter{Days: 30}); err != nil || !res.Cols[0].Money {
		t.Fatalf("%+v %v", res, err)
	}
	list := store.Widget{Type: "cases", Title: "List", Process: "bud", Columns: []string{"data.agency", "data.amount"}}
	if res, err = r.s.Query(r.ctx, dashBoss, list, app.DashFilter{Days: 30}); err != nil || !slices.Equal(res.Money, []string{"data.amount"}) {
		t.Fatalf("%+v %v", res, err)
	}
	groups := store.Widget{Type: "chart", Chart: "table", Title: "Groups", Process: "bud", GroupBy: "data.agency", Total: true, Share: true, Measures: []store.Measure{sum}}
	text, err := r.s.ReportText(app.WithLang(r.ctx, "en"), &store.Dashboard{Name: "D", Owner: "boss", Days: 30, Widgets: []store.Widget{w, list, groups}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Sum | 3,234.50", "Cases | 2", "each | 1,617.25", "Agency A | 1,234.50", "Agency B | 2,000", "Total | 3,234.50"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "1,234.5 ") || strings.Contains(text, "1,234.5\n") {
		t.Errorf("one digit of the satang alone:\n%s", text)
	}

	run, err := r.s.RunReportTemplate(r.ctx, dashBoss, &store.ReportTemplate{Name: "R", Lang: "en", Process: "bud", GroupBy: "data.agency", Columns: []string{"number", "data.amount", "ageDays"}, Totals: []string{"data.amount"}}, "now-30d", "now")
	if err != nil {
		t.Fatal(err)
	}
	if !run.Money[1] || run.Money[0] || run.Money[2] {
		t.Fatalf("columns of amounts: %v", run.Money)
	}
	files, err := run.Files([]string{"xlsx", "pdf"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(files[0].Data))
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[[2]string]string{{"Summary", "C2"}: "1,234.50", {"Summary", "C3"}: "2,000", {"Summary", "C4"}: "3,234.50", {"Cases", "C2"}: "1,234.50", {"Cases", "C3"}: "2,000"} {
		if got, _ := x.GetCellValue(at[0], at[1]); got != want {
			t.Errorf("%v shows %q, want %q", at, got, want)
		}
	}

	f, err := r.s.ExportList(r.ctx, dashBoss, app.ListAsk{WorkView: store.WorkView{Columns: store.Cols("number", "data.amount"), SortBy: "number"}}, "xlsx", app.ListPrint{Title: "L"})
	if err != nil {
		t.Fatal(err)
	}
	if x, err = excelize.OpenReader(bytes.NewReader(f.Data)); err != nil {
		t.Fatal(err)
	}
	rows, _ := x.GetRows("L")
	if len(rows) != 5 || rows[1][1] != "1,234.50" || rows[2][1] != "2,000" || rows[4][1] != "3,239.50" {
		t.Errorf("list %q", rows)
	}
}
