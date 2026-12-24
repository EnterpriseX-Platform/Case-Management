package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// The third kind of panel: everybody gives points for each criterion. Points
// are turned into a score out of 100 with the weights of the criteria; the
// average of all members and the marks set by the builder give the outcome.
// With a chair the outcome is only a proposal until the chair confirms it.

// Criterion is one thing that points are given for.
type Criterion struct {
	Key    string   `json:"key"`
	Name   string   `json:"name"`
	Help   string   `json:"help,omitempty"`
	Weight float64  `json:"weight"`
	Min    *float64 `json:"min,omitempty"` // points the average has to reach, whatever the score
}

// ScoreRules belong to a panel of kind "score".
type ScoreRules struct {
	Criteria []Criterion `json:"criteria,omitempty"`
	Scale    float64     `json:"scale,omitempty"`  // most points per criterion; 100 when not set
	Low      float64     `json:"low,omitempty"`    // least points one can give; the marks begin here
	Pass     float64     `json:"pass,omitempty"`   // score from which it passes
	Cond     *float64    `json:"cond,omitempty"`   // from here it passes with conditions
	Quorum   int         `json:"quorum,omitempty"` // as many have to answer; 0 = everybody
	Chair    string      `json:"chair,omitempty"`  // role that confirms or changes the outcome
	Look     string      `json:"look,omitempty"`   // "table": the criteria under each other with a mark per point
	Legend   string      `json:"legend,omitempty"` // what the points mean, one line under the criteria
	Send     string      `json:"send,omitempty"`   // the word a member sends the points with; "Submit" when empty
	// names of the outcomes; the usual words when empty
	Passed     string `json:"passed,omitempty"`
	Conditions string `json:"conditions,omitempty"`
	Failed     string `json:"failed,omitempty"`
	// fields of the case that get the score and the name of the outcome
	ScoreField   string `json:"scoreField,omitempty"`
	OutcomeField string `json:"outcomeField,omitempty"`
	// what OutcomeField gets instead of the name, by outcome: the value of a
	// choice a later step starts with
	OutcomeAs map[string]string `json:"outcomeAs,omitempty"`
}

// What a member and the chair hand in beside the form.
const (
	ScoresKey  = "_scores"  // criterion -> points
	OutcomeKey = "_outcome" // pass | conditions | fail
	WhyKey     = "_why"
)

var Outcomes = []string{"pass", "conditions", "fail"}

func (s *ScoreRules) scale() float64 {
	if s.Scale <= 0 {
		return 100
	}
	return s.Scale
}

// Name is how the builder calls an outcome.
func (s *ScoreRules) Name(outcome string) string {
	switch outcome {
	case "pass":
		return firstNonEmpty(s.Passed, "ผ่าน")
	case "conditions":
		return firstNonEmpty(s.Conditions, "ผ่านโดยมีเงื่อนไข")
	}
	return firstNonEmpty(s.Failed, "ไม่ผ่าน")
}

func (s *ScoreRules) check() error {
	if len(s.Criteria) == 0 {
		return fmt.Errorf("add at least one criterion")
	}
	if len(s.Criteria) > 50 {
		return fmt.Errorf("at most 50 criteria")
	}
	if s.Low < 0 || s.Low >= s.scale() {
		return fmt.Errorf("the least points must be between 0 and the most points")
	}
	if s.Look != "" && s.Look != "table" {
		return fmt.Errorf("unknown look %q", s.Look)
	}
	for k := range s.OutcomeAs {
		if k != "pass" && k != "conditions" && k != "fail" {
			return fmt.Errorf("there is no outcome %q", k)
		}
	}
	seen := map[string]bool{}
	for i, c := range s.Criteria {
		switch {
		case c.Key == "" || seen[c.Key]:
			return fmt.Errorf("criterion %d needs a key of its own", i+1)
		case strings.TrimSpace(c.Name) == "":
			return fmt.Errorf("criterion %d has no name", i+1)
		case !(c.Weight > 0) || math.IsInf(c.Weight, 0):
			return fmt.Errorf("the weight of criterion %d must be more than 0", i+1)
		case c.Min != nil && (*c.Min < s.Low || *c.Min > s.scale()):
			return fmt.Errorf("the lowest points of criterion %d are not between %v and %v", i+1, s.Low, s.scale())
		}
		seen[c.Key] = true
	}
	if !(s.Pass > 0) || s.Pass > 100 {
		return fmt.Errorf("the pass mark must be between 1 and 100")
	}
	if s.Cond != nil && (*s.Cond < 0 || *s.Cond >= s.Pass) {
		return fmt.Errorf("the mark for passing with conditions must be below the pass mark")
	}
	if s.Quorum < 0 {
		return fmt.Errorf("the smallest number of members cannot be below 0")
	}
	return nil
}

// Given checks the points one member hands in; every criterion needs some.
func (s *ScoreRules) Given(v any) (map[string]any, error) {
	in, _ := v.(map[string]any)
	out := map[string]any{}
	for _, c := range s.Criteria {
		x, ok := toFloat(in[c.Key])
		if !ok || math.IsNaN(x) {
			return nil, fmt.Errorf("give points for %q", c.Name)
		}
		if x < s.Low || x > s.scale() {
			return nil, fmt.Errorf("the points for %q must be between %v and %v", c.Name, s.Low, s.scale())
		}
		out[c.Key] = x
	}
	return out, nil
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// Total is the score out of 100 of one member's points.
func (s *ScoreRules) Total(points map[string]any) float64 {
	sum, weight := 0.0, 0.0
	for _, c := range s.Criteria {
		x, _ := toFloat(points[c.Key])
		sum += x / s.scale() * c.Weight
		weight += c.Weight
	}
	if weight == 0 {
		return 0
	}
	return round2(sum / weight * 100)
}

// Spread says how far answers lie apart.
type Spread struct {
	Average float64 `json:"average"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
	Around  float64 `json:"around"` // standard deviation
}

func spreadOf(xs []float64) Spread {
	if len(xs) == 0 {
		return Spread{}
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	avg, sq := sum/float64(len(xs)), 0.0
	for _, x := range xs {
		sq += (x - avg) * (x - avg)
	}
	return Spread{round2(avg), slices.Min(xs), slices.Max(xs), round2(math.Sqrt(sq / float64(len(xs))))}
}

// CriterionTally is what a group said about one criterion.
type CriterionTally struct {
	Key string `json:"key"`
	Spread
	Under bool `json:"under,omitempty"` // below the points it needs
}

// Tally is what a group said together.
type Tally struct {
	Answered int              `json:"answered"`
	Score    Spread           `json:"score"`
	Criteria []CriterionTally `json:"criteria"`
	Outcome  string           `json:"outcome"`
}

// Tally adds up the answers of a group.
func (s *ScoreRules) Tally(rows []any) Tally {
	var totals []float64
	by := map[string][]float64{}
	for _, x := range rows {
		row, _ := x.(map[string]any)
		points, ok := row["scores"].(map[string]any)
		if !ok {
			continue
		}
		totals = append(totals, s.Total(points))
		for _, c := range s.Criteria {
			p, _ := toFloat(points[c.Key])
			by[c.Key] = append(by[c.Key], p)
		}
	}
	out := Tally{Answered: len(totals), Score: spreadOf(totals), Outcome: "fail"}
	under := false
	for _, c := range s.Criteria {
		t := CriterionTally{Key: c.Key, Spread: spreadOf(by[c.Key])}
		t.Under = c.Min != nil && t.Average < *c.Min
		under = under || t.Under
		out.Criteria = append(out.Criteria, t)
	}
	switch {
	case under || len(totals) == 0:
	case out.Score.Average >= s.Pass:
		out.Outcome = "pass"
	case s.Cond != nil && out.Score.Average >= *s.Cond:
		out.Outcome = "conditions"
	}
	return out
}

// Chairs says that a piece of work is to confirm what a group said.
func Chairs(input map[string]any) bool { x, _ := input["confirm"].(bool); return x }

// scored goes on when enough members have given points: to the chair, or to
// the outcome when there is none.
func (r *run) scored(c *Token, p *Panel, rows []any) error {
	total := len(c.MIItems)
	if len(rows) < total && (p.WaitAll || p.Quorum == 0 || len(rows) < p.Quorum) {
		return nil
	}
	if p.Chair == "" {
		r.scoreOutcome(c, p, rows, "", "", "")
		return nil
	}
	for _, t := range r.in.Tokens {
		if t.Scope == c.ID && Chairs(t.Locals) {
			return nil // asked already; more points may still come in
		}
	}
	loc := copyVars(c.Locals)
	if loc == nil {
		loc = map[string]any{}
	}
	loc["confirm"] = true
	c.MIOpen++
	r.q = append(r.q, &Token{ID: r.tid(), Node: c.Node, Scope: c.ID, Locals: loc, MIInner: true})
	return nil
}

// chairSays takes the word of the chair: the outcome as it was worked out, or
// another one with a reason.
func (r *run) chairSays(t, c *Token, p *Panel, by string, out map[string]any) error {
	rows, _ := r.vars(c)[p.Result].([]any)
	is, _ := out[OutcomeKey].(string)
	why, _ := out[WhyKey].(string)
	if why = strings.TrimSpace(why); !slices.Contains(Outcomes, is) {
		return fmt.Errorf("choose the outcome")
	}
	if is != p.Tally(rows).Outcome && why == "" {
		return fmt.Errorf("write why the outcome is changed")
	}
	r.disarm(t)
	r.remove(t)
	r.log(t.Node, "answer", t.ID)
	c.MIOpen--
	if p.ChairForm != "" { // what the chair writes down is about the case, not one opinion of several
		own := copyVars(out)
		for _, k := range []string{OutcomeKey, WhyKey, ScoresKey, p.Result} {
			delete(own, k)
		}
		r.put(c, own)
	}
	r.scoreOutcome(c, p, rows, is, why, by)
	return nil
}

func (r *run) scoreOutcome(c *Token, p *Panel, rows []any, is, why, by string) {
	t := p.Tally(rows)
	if is == "" {
		is = t.Outcome
	}
	put := map[string]any{p.Result + "Score": t.Score.Average, p.Result + "Low": t.Score.Low, p.Result + "High": t.Score.High, p.Result + "Spread": t.Score.Around,
		p.Result + "Outcome": is, p.Result + "Why": why, p.Result + "By": by}
	if p.Decision != "" {
		put[p.Decision] = is != "fail"
	}
	if p.ScoreField != "" {
		put[p.ScoreField] = t.Score.Average
	}
	if p.OutcomeField != "" {
		put[p.OutcomeField] = firstNonEmpty(p.OutcomeAs[is], p.Name(is))
	}
	r.put(c, put)
	r.cancelScope(c.ID)
	r.disarm(c)
	r.remove(c)
	r.leave(c)
}

// ScoreVars are the values a group that gives points leaves on the case.
func (p *Panel) ScoreVars() []string {
	if p.Kind != "score" {
		return nil
	}
	out := []string{p.Result + "Score", p.Result + "Low", p.Result + "High", p.Result + "Spread", p.Result + "Outcome", p.Result + "Why", p.Result + "By"}
	for _, k := range []string{p.ScoreField, p.OutcomeField} {
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}
