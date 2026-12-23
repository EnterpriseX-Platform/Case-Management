package engine

import (
	"slices"
	"testing"
)

// A field may have the name of a function of the language.
func TestFieldNamedLikeAFunction(t *testing.T) {
	vars := map[string]any{"date": "2026-12-01", "count": 3.0, "rows": []any{1.0, 2.0}}
	for src, want := range map[string]any{`date > "2026-11-01"`: true, `date != nil`: true, `max == nil`: true, `count > 5`: false, `count(rows, {# > 1}) == 1`: true,
		`date == nil || daysBetween(date, "2026-12-03") == 2`: true, `len(rows) == 2 && count == 3`: true} {
		if _, err := CheckExpr(src); err != nil {
			t.Errorf("%s: %v", src, err)
		}
		if v, err := evalAny("${"+src+"}", vars); err != nil || v != want {
			t.Errorf("%s = %v %v", src, v, err)
		}
	}
	if uses, err := CheckExpr("date > other"); err != nil || !slices.Contains(uses, "date") {
		t.Fatal(uses, err)
	}
}
