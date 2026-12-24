package engine

import (
	"fmt"
	"math"
	"testing"
)

// Only what an expression asks for is handed over; it has to be everything it
// asks for.
func TestAnExpressionGetsWhatItAsksFor(t *testing.T) {
	above := map[string]any{"a": 1.0, "b": 2.0, "rows": []any{map[string]any{"n": 1.0}, map[string]any{"n": 5.0}}}
	row := map[string]any{"b": 10.0, "none": nil, "max": 7.0}
	for src, want := range map[string]any{
		"a + b": 11.0, "${a + b}": 11.0, "none == nil": true, "(gone ?? 4) + a": 5.0,
		"sum(filter(rows, .n > a), .n)": 5.0, "$env.a + b": 11.0, `$env["b"]`: 10.0, "max + 1": 8.0, "max(a, b)": 10.0, "let z = a; z + b": 11.0,
	} {
		f := &Formula{Src: src}
		for range 2 { // read, and read already
			got, err := f.EvalIn(above, row)
			if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s: %v (%v), want %v", src, got, err, want)
			}
		}
	}
	// emptied in the row: what lies under it does not shine through
	if v, err := (&Formula{Src: "a ?? 0"}).EvalIn(above, map[string]any{"a": nil}); err != nil || fmt.Sprint(v) != "0" {
		t.Error(v, err)
	}
	for _, n := range []float64{math.Inf(1), math.NaN()} {
		if v, err := (&Formula{Src: "a * 1"}).EvalIn(map[string]any{"a": n}); err != nil || v != nil {
			t.Error("a number nobody can keep:", v, err)
		}
	}
	out, err := runScript("x = a / b", map[string]any{"a": 1.0, "b": 0.0})
	if err != nil || out["x"] != nil {
		t.Error("a script:", out, err)
	}
}
