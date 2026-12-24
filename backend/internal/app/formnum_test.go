package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// The page rounds the same numbers to the same results (frontend/test/numbers.test.ts).
func TestRoundingLikeThePage(t *testing.T) {
	raw, err := os.ReadFile("testdata/rounding.json")
	if err != nil {
		t.Fatal(err)
	}
	var xs []struct {
		V    float64
		D    int
		Want float64
	}
	if err := json.Unmarshal(raw, &xs); err != nil {
		t.Fatal(err)
	}
	for _, x := range xs {
		if got := roundFigure(x.V, x.D); got != x.Want { // a dashboard and a list never differ
			t.Errorf("figure %v %d: %v", x.V, x.D, got)
		}
		if got := roundTo(x.V, x.D); got != x.Want {
			t.Errorf("%v to %d: %v, want %v", x.V, x.D, got, x.Want)
		}
	}
}

func TestDecimalsAndUnits(t *testing.T) {
	money := func(k string, more map[string]any) map[string]any {
		m := map[string]any{"key": k, "label": k, "type": "money", "decimals": 4.0, "unit": "ล้านบาท"}
		for a, b := range more {
			m[a] = b
		}
		return m
	}
	f := &store.Form{Schema: map[string]any{"fields": []any{
		map[string]any{"key": "rows", "label": "rows", "type": "table", "columns": []any{money("part", map[string]any{"total": true})}},
		money("all", map[string]any{"calc": "sum(rows ?? [], (.part ?? 0)) / 3"}), money("own", nil),
	}}}
	if err := CheckFormSchema(f); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"own": 1.23456, "rows": []any{map[string]any{"part": 0.33333}, map[string]any{"part": 0.66666}}}
	ComputeForm(f, data, nil)
	if data["own"] != 1.2346 || data["all"] != 0.3333 || data["rows"].([]any)[1].(map[string]any)["part"] != 0.6667 {
		t.Fatalf("%v", data)
	}
	defs := formFieldDefs(f)
	s := &Service{}
	if got := s.letterText(t.Context(), defs[2], 12.3, nil); got != "12.3000 ล้านบาท" {
		t.Fatal(got)
	}
	tb := s.letterTable(t.Context(), defs[0], data["rows"], nil)
	if tb.Head[0] != "part (ล้านบาท)" || tb.Rows[2][0] != "1.0000" {
		t.Fatalf("%+v", tb)
	}
	bad := &store.Form{Schema: map[string]any{"fields": []any{money("x", map[string]any{"decimals": 7.0})}}}
	if err := CheckFormSchema(bad); err == nil || !strings.Contains(err.Error(), "decimals") {
		t.Fatal(err)
	}
	four := 4
	in := map[string]any{"a": "1.23456"}
	if err := applyData(&CaseModel{Data: []store.DataField{{Key: "a", Label: "a", Type: "money", Decimals: &four}, {Key: "b", Label: "b", Type: "number", Decimals: &four, Calc: "a / 3"}}}, nil, in); err != nil {
		t.Fatal(err)
	}
	if in["a"] != 1.2346 || in["b"] != 0.4115 {
		t.Fatalf("%v", in)
	}
	if _, err := report.XLSX(report.Table{Title: "x", Columns: []string{"a"}, Rows: [][]any{{1.5}, {nil}, {"-"}}, Totals: []any{1.5}, Decimals: map[int]int{0: 4}}); err != nil {
		t.Fatal(err)
	}
}
