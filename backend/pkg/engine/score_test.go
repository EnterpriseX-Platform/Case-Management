package engine

import (
	"math"
	"testing"
)

func f(x float64) *float64 { return &x }

func TestScoreArithmetic(t *testing.T) {
	s := ScoreRules{Criteria: []Criterion{{Key: "need", Name: "Need", Weight: 60}, {Key: "cost", Name: "Cost", Weight: 40, Min: f(2)}}, Scale: 5, Pass: 70, Cond: f(50)}
	if err := s.check(); err != nil {
		t.Fatal(err)
	}
	row := func(a, b float64) any { return map[string]any{"scores": map[string]any{"need": a, "cost": b}} }
	if x := s.Total(map[string]any{"need": 5.0, "cost": 2.5}); x != 80 {
		t.Fatal(x)
	}
	got := s.Tally([]any{row(5, 5), row(4, 2)}) // 100 and 64
	if got.Score != (Spread{82, 64, 100, 18}) || got.Outcome != "pass" || got.Criteria[1].Average != 3.5 || got.Answered != 2 {
		t.Fatalf("%+v", got)
	}
	for want, rows := range map[string][]any{"conditions": {row(3, 3)}, "fail": {row(2, 2)}} {
		if x := s.Tally(rows); x.Outcome != want {
			t.Errorf("%s: %+v", want, x)
		}
	}
	if x := s.Tally([]any{row(5, 1)}); x.Outcome != "fail" || !x.Criteria[1].Under { // enough in all, too little for the cost
		t.Fatalf("%+v", x)
	}
	if x := s.Tally(nil); x.Outcome != "fail" || math.IsNaN(x.Score.Average) {
		t.Fatalf("%+v", x)
	}
	for _, bad := range []any{nil, map[string]any{"need": 3.0}, map[string]any{"need": 3.0, "cost": 6.0}, map[string]any{"need": -1.0, "cost": 1.0}, map[string]any{"need": "x", "cost": 1.0}} {
		if _, err := s.Given(bad); err == nil {
			t.Error("taken", bad)
		}
	}
	for i, x := range []ScoreRules{{Pass: 50}, {Pass: 0, Criteria: s.Criteria}, {Pass: 50, Cond: f(50), Scale: 5, Criteria: s.Criteria}, {Pass: 50, Criteria: []Criterion{{Key: "a", Name: "A"}}}, {Pass: 50, Scale: 5, Criteria: []Criterion{{Key: "a", Name: "A", Weight: 1, Min: f(6)}}}} {
		if x.check() == nil {
			t.Error("accepted", i)
		}
	}
}
