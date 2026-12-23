package engine

import (
	"encoding/json"
	"flag"
	"os"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "write the results of testdata/expressions.json anew")

type example struct {
	Expr  string         `json:"expr"`
	Data  map[string]any `json:"data,omitempty"`
	Want  any            `json:"want"`
	Error bool           `json:"error,omitempty"`
}

// The examples the page's evaluator (frontend/src/lib/expr.ts) is held to:
// both sides must give these results, or a form would show one thing and
// the server check another.
func TestSharedExpressions(t *testing.T) {
	const file = "testdata/expressions.json"
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var xs []example
	if err := json.Unmarshal(raw, &xs); err != nil {
		t.Fatal(err)
	}
	for i := range xs {
		x := &xs[i]
		v, err := EvalAny(x.Expr, x.Data)
		b, _ := json.Marshal(v)
		var got any
		_ = json.Unmarshal(b, &got)
		if err != nil {
			got = nil
		}
		if *update {
			x.Want, x.Error = got, err != nil
			continue
		}
		if x.Error != (err != nil) || !reflect.DeepEqual(got, x.Want) {
			t.Errorf("%s with %v: %v (%v), want %v, error %v", x.Expr, x.Data, got, err, x.Want, x.Error)
		}
	}
	if *update {
		out := []byte("[\n")
		for i, x := range xs {
			b, _ := json.Marshal(x)
			out = append(append(out, "  "...), b...)
			if i < len(xs)-1 {
				out = append(out, ',')
			}
			out = append(out, '\n')
		}
		if err := os.WriteFile(file, append(out, "]\n"...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
