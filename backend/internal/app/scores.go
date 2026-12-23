package app

// A group that gives points: what a member and the chair see and hand in.
// The arithmetic is in engine/score.go.

import (
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ScoreSheet is what the page of a scoring step shows. The points of others
// are there for the chair and once the step is over, never for a member.
type ScoreSheet struct {
	engine.ScoreRules
	Chair  bool              `json:"chairs,omitempty"` // this piece of work confirms the outcome
	Tally  *engine.Tally     `json:"tally,omitempty"`
	Rows   []ScoreRow        `json:"rows,omitempty"`
	View   string            `json:"view,omitempty"` // all | own | result
	Names  map[string]string `json:"names"`
	Result string            `json:"outcome,omitempty"` // as decided
	Why    string            `json:"why,omitempty"`
	By     string            `json:"by,omitempty"` // the chair who decided
}

// ScoreRow is what one member gave.
type ScoreRow struct {
	Who    string         `json:"who"`
	At     string         `json:"at,omitempty"`
	Total  float64        `json:"total"`
	Scores map[string]any `json:"scores"`
	Text   string         `json:"text,omitempty"`
}

func scorePanel(p *bpmn.Process, node string) *engine.Panel {
	if p == nil {
		return nil
	}
	if pn, err := engine.PanelOf(p.Nodes[node]); err == nil && pn != nil && pn.Kind == "score" {
		return pn
	}
	return nil
}

// takeScores takes what belongs to the group out of an answer, so that the
// form is checked by itself, and checks it.
func takeScores(pn *engine.Panel, c *store.Case, w *store.Work, data map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, k := range []string{engine.ScoresKey, engine.OutcomeKey, engine.WhyKey} {
		if v, ok := data[k]; ok && v != nil {
			out[k] = v
		}
		delete(data, k)
	}
	if engine.Chairs(w.Input) {
		is, _ := out[engine.OutcomeKey].(string)
		if !contains(engine.Outcomes, is) {
			return nil, invalid("choose the outcome")
		}
		if is == "conditions" && pn.Cond == nil {
			return nil, invalid("this step knows no passing with conditions")
		}
		why := strings.TrimSpace(strOf(out[engine.WhyKey]))
		if len([]rune(why)) > 5000 {
			return nil, invalid("the reason is too long")
		}
		if rows, _ := c.Instance.Vars[pn.Result].([]any); why == "" && is != pn.Tally(rows).Outcome {
			return nil, invalid("write why the outcome is changed")
		}
		return map[string]any{engine.OutcomeKey: is, engine.WhyKey: why}, nil
	}
	points, err := pn.Given(out[engine.ScoresKey])
	if err != nil {
		return nil, invalid("%v", err)
	}
	return map[string]any{engine.ScoresKey: points}, nil
}

// What a person sees of the points of a group that is over. Who gave how many
// stays between the members and those who answer for the case; who applied is
// told the result only when the builder says so.
const (
	pointsAll    = "all"    // everybody's points by name
	pointsOwn    = "own"    // a member: the sum, and what they gave themselves
	pointsResult = "result" // others who work on the case: the sum
	pointsTold   = "told"   // who opened it: the outcome and the score
	pointsNone   = "none"
)

// pointsFor says it for every scoring step of a case.
func (s *Service) pointsFor(ctx context.Context, by Actor, c *store.Case) map[string]string {
	if c == nil || c.Instance == nil {
		return nil
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil
	}
	var out map[string]string
	var in Actor
	for id := range p.Nodes {
		pn := scorePanel(p, id)
		if pn == nil {
			continue
		}
		if out == nil {
			out, in = map[string]string{}, s.inApp(ctx, by, c.App)
		}
		rows, _ := c.Instance.Vars[pn.Result].([]any)
		mine := slices.ContainsFunc(rows, func(x any) bool { r, _ := x.(map[string]any); return by.ID != "" && r["by"] == by.ID })
		applied := by.ID != "" && !c.Test && (requesterOf(c) == by.ID || c.CreatedBy == by.ID)
		switch {
		case superuser(by) || c.Test:
			out[id] = pointsAll
		case applied && pn.TellRequester:
			out[id] = pointsTold
		case applied: // also one who has the right: nobody reads who thought what of their own request
			out[id] = pointsNone
		case anyOf(in, pn.SeenBy) || pn.Chair != "" && anyOf(in, []string{pn.Chair}) || c.Instance.Vars[pn.Result+"By"] == by.ID && by.ID != "" || s.Access(ctx, by, c).Can("manage"):
			out[id] = pointsAll
		case mine:
			out[id] = pointsOwn
		default:
			out[id] = pointsResult
		}
	}
	return out
}

// hidePoints notes in fv what a person sees of each scoring step and gives the
// values of the case they may not read.
func (s *Service) hidePoints(ctx context.Context, by Actor, c *store.Case, fv *FieldView) (away []string) {
	views := s.pointsFor(ctx, by, c)
	if len(views) == 0 {
		return nil
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil
	}
	fv.Points = views
	for id, view := range views {
		pn := scorePanel(p, id)
		if view == pointsAll {
			continue
		}
		if fv.Voting == nil {
			fv.Voting = map[string]bool{}
		}
		fv.Voting[id] = true // in the history as well
		away = append(away, pn.Result)
		if view != pointsTold && view != pointsNone {
			continue
		}
		for _, k := range pn.ScoreVars() {
			if view == pointsNone || k != pn.ScoreField && k != pn.OutcomeField && k != pn.Result+"Score" && k != pn.Result+"Outcome" {
				away = append(away, k)
			}
		}
	}
	return away
}

// scoreSheet is filled as far as the view goes; "" while others still answer.
func (s *Service) scoreSheet(ctx context.Context, by Actor, pn *engine.Panel, c *store.Case, hidden map[string]bool, view string) *ScoreSheet {
	x := &ScoreSheet{ScoreRules: pn.ScoreRules, View: view, Names: map[string]string{}}
	for _, o := range engine.Outcomes {
		if o != "conditions" || pn.Cond != nil {
			x.Names[o] = pn.Name(o)
		}
	}
	x.ScoreRules.Chair = ""
	if view == "" {
		return x
	}
	str := func(k string) string { v, _ := c.Instance.Vars[pn.Result+k].(string); return v }
	rows, _ := c.Instance.Vars[pn.Result].([]any)
	t := pn.Tally(rows)
	x.Result = str("Outcome")
	if view == pointsTold { // nothing to work back from who gave what
		x.ScoreRules, x.View = engine.ScoreRules{}, pointsResult
		x.Tally = &engine.Tally{Score: engine.Spread{Average: t.Score.Average}, Outcome: x.Result}
		return x
	}
	x.Tally = &t
	for _, r := range rows {
		row, _ := r.(map[string]any)
		if view != pointsAll && (view != pointsOwn || row["by"] != by.ID) {
			continue
		}
		a := s.levelAnswer(ctx, row, hidden)
		points, _ := row["scores"].(map[string]any)
		total, _ := toFloat(row["total"])
		x.Rows = append(x.Rows, ScoreRow{Who: a.Who, At: a.At, Total: total, Scores: points, Text: a.Text})
	}
	x.Why = str("Why")
	if who := str("By"); who != "" {
		x.By = s.nameOf(ctx, who)
	}
	return x
}

// CaseScores are the scoring steps of a case that are over, for its page.
func (s *Service) CaseScores(ctx context.Context, by Actor, c *store.Case, fv FieldView) []*GroupState {
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil || len(fv.Points) == 0 {
		return nil
	}
	c, err = s.S.GetCase(ctx, c.ID) // what the caller holds may lack the points already
	if err != nil {
		return nil
	}
	running := map[string]bool{}
	for _, t := range c.Instance.Tokens {
		running[t.Node] = true
	}
	var out []*GroupState
	for _, id := range nodeOrder(p) {
		pn, view := scorePanel(p, id), fv.Points[id]
		if pn == nil || view == "" || view == pointsNone || running[id] || fv.Hidden[pn.Result] || strOf(c.Instance.Vars[pn.Result+"Outcome"]) == "" {
			continue
		}
		rows, _ := c.Instance.Vars[pn.Result].([]any)
		g := &GroupState{Kind: pn.Kind, Step: firstNonEmpty(p.Nodes[id].Name, id), Done: true, Score: s.scoreSheet(ctx, by, pn, c, fv.Hidden, view)}
		if view != pointsTold {
			g.Answered, g.Total = len(rows), len(rows)
		}
		out = append(out, g)
	}
	return out
}
