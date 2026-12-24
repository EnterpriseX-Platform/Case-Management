package app_test

import (
	"fmt"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A calculated field stands in a case only when a form was sent after the
// field was made. A case from before, or one that was loaded in, has the
// answers but not the result: it was "Not filled in" on every dashboard.
func TestDashboardCalculatedFieldOfOlderCases(t *testing.T) {
	r := dashSetup(t)
	three := 3
	add := func(no int, id string, hidden []string, more ...store.DataField) {
		m := &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: "Stage"}}, Data: append([]store.DataField{
			{Key: "year", Label: "Year", Type: "text"}, {Key: "quarter", Label: "Quarter", Type: "enum", HiddenFor: hidden, Options: []store.Option{{Value: "q1", Label: "First"}}},
			{Key: "amount", Label: "Amount", Type: "money"}}, more...)}
		if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: id, ProcessKey: "bud", No: no, Status: store.Published, Model: m}); err != nil {
			t.Fatal(err)
		}
	}
	add(2, "bud-2", nil,
		store.DataField{Key: "period", Label: "Period", Type: "text", Calc: `year + " " + quarter`},
		store.DataField{Key: "third", Label: "Third", Type: "money", Decimals: &three, Calc: "amount / 3"},
		store.DataField{Key: "double", Label: "Double", Type: "money", Calc: "third * 2"})
	r.add("bud", "2026-12-01", "", map[string]any{"year": "2026", "quarter": "q1", "amount": 100.0})
	r.add("bud", "2026-12-01", "", map[string]any{"year": "2026", "quarter": "q1", "amount": 10.0, "period": "kept as it is"})
	r.add("bud", "2026-12-01", "", nil) // nothing to work it out from
	f := app.DashFilter{Days: 30}
	count := []store.Measure{{Agg: "count"}}
	r.want("by a calculated field", store.Widget{Type: "chart", Process: "bud", GroupBy: "data.period", Sort: "name", Measures: count}, f, "[[2026 q1 1] [kept as it is 1] [— 1]]")
	r.want("a case with nothing in it changes no average", store.Widget{Type: "figures", Process: "bud", Measures: []store.Measure{
		{Agg: "min", Field: "data.third"}, {Agg: "avg", Field: "data.double"}}}, f, "[[ 3.33] [ 36.67]]")
}

// What is worked out tells no more than the person may read: with a question
// that is hidden from them it stays empty.
func TestDashboardCalculatedFieldKeepsSecrets(t *testing.T) {
	r := dashSetup(t)
	m := &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: "Stage"}}, Data: []store.DataField{
		{Key: "year", Label: "Year", Type: "text"}, {Key: "quarter", Label: "Quarter", Type: "text", HiddenFor: []string{"clerk"}},
		{Key: "period", Label: "Period", Type: "text", Calc: `year + " " + quarter`}, {Key: "again", Label: "Again", Type: "text", Calc: `"of " + period`}}}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "bud-1", ProcessKey: "bud", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-12-01", "", map[string]any{"year": "2026", "quarter": "q1"})
	for by, want := range map[string]string{"clerk": "[[— 1]]", "teller": "[[of 2026 q1 1]]"} {
		x, err := r.s.Query(r.ctx, app.Actor{ID: by, Roles: []string{by}}, store.Widget{Type: "chart", Process: "bud", GroupBy: "data.again", Measures: []store.Measure{{Agg: "count"}}}, app.DashFilter{Days: 30})
		if err != nil || fmt.Sprint(x.Rows) != want {
			t.Errorf("%s: %v %v, want %s", by, x, err, want)
		}
	}
}

// A list of cases reads only the fields it shows. A figure made of others is
// not worked out from some of them: it is there whole or not at all, and the
// same whatever columns stand beside it.
func TestCaseListDoesNotGuessCalculatedFields(t *testing.T) {
	r := dashSetup(t)
	m := &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: "Stage"}}, Data: []store.DataField{
		{Key: "base", Label: "Base", Type: "money"}, {Key: "extra", Label: "Extra", Type: "money"},
		{Key: "total", Label: "Total", Type: "money", Calc: "(base ?? 0) + (extra ?? 0)"}}}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "bud-1", ProcessKey: "bud", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-12-01", "", map[string]any{"base": 100.0, "extra": 50.0})
	for _, cols := range [][]string{{"number", "data.total"}, {"number", "data.base", "data.total"}, {"number", "data.base", "data.extra", "data.total"}} {
		x, err := r.s.CaseTable(r.ctx, dashBoss, app.ListAsk{WorkView: store.WorkView{Columns: store.Cols(cols...)}})
		if err != nil || len(x.Rows) != 1 {
			t.Fatalf("%v: %+v %v", cols, x, err)
		}
		cell, sum := x.Rows[0].Cells[len(cols)-1], x.Sums["data.total"]
		if !(cell == nil && sum == 0 || cell == 150.0 && sum == 150) {
			t.Errorf("%v: %v, in all %v", cols, cell, sum)
		}
	}
	r.want("a dashboard has all of the case", store.Widget{Type: "figures", Process: "bud", Measures: []store.Measure{{Agg: "sum", Field: "data.total"}}}, app.DashFilter{Days: 30}, "[[ 150]]")
}

// A figure that is worked out is the same kind of number as one that is held:
// in a list of a dashboard both are written alike. One that asks for itself
// ends.
func TestDashboardCalculatedNumbersAreAlike(t *testing.T) {
	r := dashSetup(t)
	m := &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: "Stage"}}, Data: []store.DataField{
		{Key: "a", Label: "A", Type: "text"}, {Key: "b", Label: "B", Type: "text"},
		{Key: "score", Label: "Score", Type: "number", Calc: `(a == "1" ? 1 : 0) + (b == "1" ? 1000 : 0)`},
		{Key: "round1", Label: "Round 1", Type: "text", Calc: `a + (round2 ?? "")`}, {Key: "round2", Label: "Round 2", Type: "text", Calc: `b + (round1 ?? "")`}}}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "bud-1", ProcessKey: "bud", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-12-01", "", map[string]any{"a": "1", "b": "1", "score": 1001.0})
	r.add("bud", "2026-12-01", "", map[string]any{"a": "1", "b": "1"})
	x, err := r.s.Query(r.ctx, dashBoss, store.Widget{Type: "cases", Process: "bud", Columns: []string{"data.score", "data.round1"}}, app.DashFilter{Days: 30})
	if err != nil || len(x.Rows) != 2 {
		t.Fatalf("%+v %v", x, err)
	}
	for _, row := range x.Rows {
		if n, ok := row[2].(float64); !ok || n != 1001 {
			t.Errorf("score %T %v", row[2], row[2])
		}
	}
}

// How many different values there are: each organisation once, whatever it sent.
func TestDashboardCountsDifferentValues(t *testing.T) {
	r := dashSetup(t)
	for _, v := range []map[string]any{{"agency": "a", "amount": 1.0, "project": []any{"x", "y"}}, {"agency": "a", "amount": 2.0, "project": []any{"y", ""}}, {"agency": "b", "amount": 3.0}, {"agency": ""}, nil} {
		r.add("bud", "2026-12-01", "", v)
	}
	f := app.DashFilter{Days: 30}
	r.want("figures", store.Widget{Type: "figures", Process: "bud", Measures: []store.Measure{
		{Agg: "distinct", Field: "data.agency"}, {Agg: "distinct", Field: "data.project"}, {Agg: "distinct", Field: "data.amount"},
		{Agg: "distinct", Field: "data.agency", Where: rule("data.amount", "gt", "2")}, {Agg: "distinct", Field: "data.nothing"}}}, f, "[[ 2] [ 2] [ 3] [ 1] [ 0]]")
	r.want("by group", store.Widget{Type: "chart", Process: "bud", GroupBy: "stage", Measures: []store.Measure{{Agg: "distinct", Field: "data.agency"}}}, f, "[[Asked 2]]")
	x, err := r.s.Query(r.ctx, dashBoss, store.Widget{Type: "figures", Process: "bud", Measures: []store.Measure{{Agg: "distinct", Field: "data.amount"}}}, f)
	if err != nil || x.Cols[0].Money {
		t.Errorf("a number of different amounts is no amount: %v %v", x.Cols, err)
	}
	for name, m := range map[string]store.Measure{"without a field": {Agg: "distinct"}, "tone": {Agg: "count", Tone: "pink"}} {
		if _, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "D", Widgets: []store.Widget{{Type: "figures", Measures: []store.Measure{m}}}}); err == nil {
			t.Errorf("a measure %s was taken", name)
		}
	}
	for _, tone := range []string{"8", "teal", ""} {
		if _, err := r.s.SaveDashboard(r.ctx, dashBoss, &store.Dashboard{Name: "D", Widgets: []store.Widget{{Type: "figures", Measures: []store.Measure{{Agg: "count", Tone: tone}}}}}); err != nil {
			t.Errorf("tone %q: %v", tone, err)
		}
	}
}

// A list of cases on a dashboard writes a figure as exact as the case type has it.
func TestDashboardListKeepsDecimals(t *testing.T) {
	r := dashSetup(t)
	four := 4
	m := &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: "Stage"}}, Data: []store.DataField{
		{Key: "amount", Label: "Amount", Type: "money", Decimals: &four}, {Key: "loose", Label: "Loose", Type: "number"},
		{Key: "lines", Label: "Lines", Type: "list", Columns: []store.DataField{{Key: "price", Label: "Price", Type: "money", Decimals: &four}, {Key: "loose", Label: "Loose", Type: "number"}}}}}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "bud-1", ProcessKey: "bud", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-12-01", "", map[string]any{"amount": 68.6091, "loose": 1.2345, "lines": []any{map[string]any{"price": 1.0001, "loose": 1.0001}, map[string]any{"price": 2.0002, "loose": 2.0002}}})
	w := store.Widget{Type: "cases", Process: "bud", Columns: []string{"data.amount", "data.loose", "data.lines.price", "data.lines.loose"}}
	r.want("a list", w, app.DashFilter{Days: 30}, "[[Nc1 c1 68.6091 1.23 3.0003 3 c1]]")
	x, err := r.s.Query(r.ctx, dashBoss, w, app.DashFilter{Days: 30})
	if err != nil || x.Decimals["data.amount"] != 4 || len(x.Decimals) != 2 {
		t.Errorf("decimals: %v %v", x.Decimals, err)
	}
}
