package app

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestFormTables(t *testing.T) {
	col := func(k, typ string, more ...any) map[string]any {
		m := map[string]any{"key": k, "label": k, "type": typ}
		for i := 0; i < len(more); i += 2 {
			m[more[i].(string)] = more[i+1]
		}
		return m
	}
	f := &store.Form{Schema: map[string]any{"fields": []any{
		col("plans", "table", "required", true, "columns", []any{
			col("name", "text", "required", true),
			col("items", "table", "columns", []any{col("qty", "number"), col("price", "money"), col("sum", "money", "calc", "(qty ?? 0) * (price ?? 0)")}),
			col("total", "money", "calc", "sum(items ?? [], (.sum ?? 0))"),
		}),
		col("grand", "money", "calc", "sum(plans ?? [], (.total ?? 0))"),
	}}}
	if err := CheckFormSchema(f); err != nil {
		t.Fatal(err)
	}
	item := func(q, p float64) any { return map[string]any{"qty": q, "price": p, "sum": 1.0} }
	data := map[string]any{"grand": 5.0, "plans": []any{
		map[string]any{"name": "a", "items": []any{item(2, 10), item(1, 5.5)}},
		map[string]any{"name": "b", "items": []any{}},
	}}
	ComputeForm(f, data, nil)
	if err := ValidateForm(f, data); err != nil {
		t.Fatal(err)
	}
	if data["grand"] != 25.5 || data["plans"].([]any)[0].(map[string]any)["total"] != 25.5 {
		t.Fatalf("%v", data)
	}
	for want, plans := range map[string]any{
		"required":               []any{},
		"plans, row 1, name":     []any{map[string]any{}},
		"items, row 1, qty":      []any{map[string]any{"name": "a", "items": []any{map[string]any{"qty": "two"}}}},
		"must be a list of rows": "x",
	} {
		if err := ValidateForm(f, map[string]any{"plans": plans}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v", want, err)
		}
	}
}

func TestCaseTables(t *testing.T) {
	m := &CaseModel{Data: []store.DataField{
		{Key: "items", Label: "Items", Type: "list", Columns: []store.DataField{
			{Key: "qty", Label: "Qty", Type: "number"}, {Key: "price", Label: "Price", Type: "money"},
			{Key: "sum", Label: "Sum", Type: "money", Calc: "(qty ?? 0) * (price ?? 0)"}}},
		{Key: "total", Label: "Total", Type: "money", Calc: "sum(items ?? [], (.sum ?? 0))"},
	}}
	if _, err := checkDataFields(m.Data, 0); err != nil {
		t.Fatal(err)
	}
	in := map[string]any{"total": 1.0, "items": []any{map[string]any{"qty": "2", "price": 10.0, "sum": 99.0}, map[string]any{"qty": 1.0, "price": 4.0}}}
	if err := applyData(m, map[string]any{}, in); err != nil {
		t.Fatal(err)
	}
	if in["total"] != 24.0 {
		t.Fatalf("%v", in)
	}
	if err := applyData(m, map[string]any{}, map[string]any{"items": []any{map[string]any{"qty": "two"}}}); err == nil || !strings.Contains(err.Error(), "row 1, Qty") {
		t.Fatal(err)
	}
	m.Data[1].Columns = m.Data[0].Columns
	if _, err := checkDataFields(m.Data, 0); err == nil {
		t.Fatal("columns on an amount were accepted")
	}
}
