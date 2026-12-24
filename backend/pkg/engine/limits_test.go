package engine

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func long(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = float64(i)
	}
	return out
}

// Filters inside each other over a long list ran without an end, and held the
// case and a line to the database meanwhile.
func TestExpressionThatTakesTooLong(t *testing.T) {
	was := exprTime
	exprTime = 200 * time.Millisecond
	defer func() { exprTime = was }()
	vars := map[string]any{"list": long(5000)}
	slow := `count(list, count(list, count(list, # < 0) > 0) > 0)`
	for name, run := range map[string]func() error{
		"expression": func() error { _, err := EvalAny(slow, vars); return err },
		"script":     func() error { _, err := runScript("x = 1\ny = "+slow, vars); return err },
	} {
		done := make(chan error, 1)
		go func() { done <- run() }()
		select {
		case err := <-done:
			if !errors.Is(err, errTooSlow) {
				t.Errorf("%s: %v", name, err)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: still running", name)
		}
	}
}

// Going through a list gives what it gave before it was watched.
func TestListsAreGoneThroughAsBefore(t *testing.T) {
	vars := map[string]any{"list": []any{3.0, 1.0, 2.0}, "rows": []any{map[string]any{"a": 1.0, "ok": true}, map[string]any{"a": 5.0, "ok": false}}}
	for src, want := range map[string]any{
		"count(list, # > 1)": 2, "all(list, # > 0) && all(list, # < 9)": true, "any(rows, .a > 4)": true, "none(rows, .a > 9)": true, "one(rows, .ok)": true,
		"sum(map(filter(rows, .ok), .a))": 1.0, "sum(rows, .a)": 6.0, "reduce(list, #acc + #, 0)": 6.0, "find(rows, .a > 1).a": 5.0, "findIndex(list, # == 2)": 2,
		"len(filter(filter(list, # > 1), # < 3))": 1, "sortBy(rows, .a, \"desc\")[0].a": 5.0, "count(rows, any(list, # == 3))": 2, "len(groupBy(rows, .ok))": 2,
	} {
		for range 2 {
			if got, err := EvalAny(src, vars); err != nil || got != want {
				t.Errorf("%s: %v (%T) %v, want %v", src, got, got, err, want)
			}
		}
	}
	// the same one many times over: each time it has its time anew
	f, was := &Formula{Src: "count(list, # > 1)"}, exprTime
	exprTime = 50 * time.Millisecond
	defer func() { exprTime = was }()
	for range 3 {
		if _, err := f.Eval(map[string]any{"list": long(1000)}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(60 * time.Millisecond)
	}
}

// A list that holds itself twice, thirty times over, is small until somebody
// writes it down: the case could not be saved, and the memory was gone.
func TestWhatAScriptLeavesHasASize(t *testing.T) {
	src := "a = [1, 2]\n" + strings.Repeat("a = [a, a]\n", 30)
	if _, err := runScript(src, nil); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatal(err)
	}
	if out, err := runScript("a = [1, 2]\nb = [a, a]", nil); err != nil || len(out) != 2 {
		t.Fatal(out, err)
	}
	if _, err := CheckExpr(`"` + strings.Repeat("x", 200_000) + `"`); err == nil {
		t.Fatal("an expression without an end is taken")
	}
}
