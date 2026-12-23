package app

import "testing"

func TestListValueFitsField(t *testing.T) {
	for _, x := range []struct {
		v    any
		typ  string
		want any
	}{{1500.0, "text", "1500"}, {1500.5, "money", 1500.5}, {"7", "number", 7.0}, {"x", "number", nil}, {"NaN", "number", nil},
		{"2026-10-01", "date", "2026-10-01"}, {"soon", "date", nil}, {"", "text", nil}, {nil, "text", nil}, {"a", "textarea", "a"}} {
		if got := fitting(x.v, x.typ); got != x.want {
			t.Errorf("%v in a %s field: %v, want %v", x.v, x.typ, got, x.want)
		}
	}
}

// The code of an entry stays text in a condition, also when it looks like a number.
func TestListCodeInCondition(t *testing.T) {
	if got := condRule(map[string]any{"field": "prov", "op": "eq", "value": "10", "kind": "text"}); got != `prov == "10"` {
		t.Error(got)
	}
	if got := condRule(map[string]any{"field": "n", "op": "eq", "value": "10"}); got != "n == 10" {
		t.Error(got)
	}
}
