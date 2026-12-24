package app

// A group that gives points: what a member and the chair see and hand in.
// The arithmetic is in engine/score.go.

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ScoreSheet is what the page of a scoring step shows. The points of others
// are there for the chair and once the step is over; for a member only when the
// builder says so (After), from their own answer on.
type ScoreSheet struct {
	engine.ScoreRules
	Chair  bool              `json:"chairs,omitempty"` // this piece of work confirms the outcome
	Tally  *engine.Tally     `json:"tally,omitempty"`
	Rows   []ScoreRow        `json:"rows,omitempty"`
	View   string            `json:"view,omitempty"`  // all | own | result
	After  bool              `json:"after,omitempty"` // who has answered reads the others from then on
	Names  map[string]string `json:"names"`
	Result string            `json:"outcome,omitempty"` // as decided
	Why    string            `json:"why,omitempty"`
	By     string            `json:"by,omitempty"` // the chair who decided
	// Waiting are those who have not answered yet, for who reads everything.
	Waiting []string `json:"waiting,omitempty"`
}

// ScoreRow is what one member gave.
type ScoreRow struct {
	Who    string         `json:"who"`
	At     string         `json:"at,omitempty"`
	Total  float64        `json:"total"`
	Scores map[string]any `json:"scores"`
	Text   string         `json:"text,omitempty"`
	Said   []Beside       `json:"said,omitempty"` // question by question, in the order of the form
}

// Beside is what a member answered to one question beside the points.
type Beside struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Text  string `json:"text"`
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
		applied := by.ID != "" && !c.Test && (requesterOf(c) == by.ID || c.OpenedBy() == by.ID)
		switch {
		case superuser(by) || c.Test:
			out[id] = pointsAll
		case applied && pn.TellRequester:
			out[id] = pointsTold
		case applied: // also one who has the right: nobody reads who thought what of their own request
			out[id] = pointsNone
		case anyOf(in, pn.SeenBy) || pn.Chair != "" && anyOf(in, []string{pn.Chair}) || c.Instance.Vars[pn.Result+"By"] == by.ID && by.ID != "" || s.Access(ctx, by, c).Can("manage"):
			out[id] = pointsAll
		case mine && pn.After:
			out[id] = pointsAll
		case mine:
			out[id] = pointsOwn
		case pn.After && s.orgReaches(ctx, s.orgOf(ctx, by.ID), c.Organization, true):
			// a colleague of who applied, or somebody of an organisation above theirs, reads no more than they do
			if out[id] = pointsNone; pn.TellRequester {
				out[id] = pointsTold
			}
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

// PointsAway takes the points out of what somebody reads of a case when the tab
// for them is not theirs (ScoresAway): who gave what and what came of it, in the
// data, on the forms and in the history. The fields the case type keeps the
// score and the outcome in have rights of their own. vars and fv are those of
// RedactVars.
func (s *Service) PointsAway(ctx context.Context, by Actor, c *store.Case, vars map[string]any, fv FieldView) (map[string]any, FieldView) {
	if len(fv.Points) == 0 {
		return vars, fv
	}
	p, v, err := s.Process(ctx, c.VersionID)
	if err != nil || !s.ScoresAway(ctx, by, c, v) {
		return vars, fv
	}
	vars, fv.Hidden, fv.Voting = maps.Clone(vars), maps.Clone(fv.Hidden), maps.Clone(fv.Voting)
	if fv.Hidden == nil {
		fv.Hidden = map[string]bool{}
	}
	if fv.Voting == nil {
		fv.Voting = map[string]bool{}
	}
	for id := range fv.Points {
		pn := scorePanel(p, id)
		if pn == nil {
			continue
		}
		fv.Voting[id] = true
		for _, k := range append(pn.ScoreVars(), pn.Result) {
			if k != pn.ScoreField && k != pn.OutcomeField {
				fv.Hidden[k] = true
				delete(vars, k)
			}
		}
	}
	fv.Points = nil
	return vars, fv
}

// scoreSheet is filled as far as the view goes; "" while others still answer.
func (s *Service) scoreSheet(ctx context.Context, by Actor, n *bpmn.Node, c *store.Case, hidden map[string]bool, view string) *ScoreSheet {
	pn, _ := engine.PanelOf(n)
	x := &ScoreSheet{ScoreRules: pn.ScoreRules, View: view, After: pn.After, Names: map[string]string{}}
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
		x.ScoreRules, x.View, x.After = engine.ScoreRules{}, pointsResult, false
		x.Tally = &engine.Tally{Score: engine.Spread{Average: t.Score.Average}, Outcome: x.Result}
		return x
	}
	x.Tally = &t
	var asked []store.DataField
	if f, err := s.FormOf(ctx, c.VersionID, s.stepForm(ctx, c.VersionID, n)); err == nil {
		asked = formFieldDefs(f)
	}
	for _, r := range rows {
		row, _ := r.(map[string]any)
		if view != pointsAll && (view != pointsOwn || row["by"] != by.ID) {
			continue
		}
		a := s.levelAnswer(ctx, row, hidden)
		points, _ := row["scores"].(map[string]any)
		total, _ := toFloat(row["total"])
		sr := ScoreRow{Who: a.Who, At: a.At, Total: total, Scores: points, Text: a.Text, Said: s.saidBeside(ctx, asked, row, hidden)}
		if len(sr.Said) > 0 { // in the words of the form, not its codes
			words := make([]string, len(sr.Said))
			for i, y := range sr.Said {
				words[i] = y.Text
			}
			sr.Text = strings.Join(words, " · ")
		}
		x.Rows = append(x.Rows, sr)
	}
	x.Why = str("Why")
	if who := str("By"); who != "" {
		x.By = s.nameOf(ctx, who)
	}
	return x
}

// saidBeside is what a member answered beside the points, as the form words it.
func (s *Service) saidBeside(ctx context.Context, asked []store.DataField, row map[string]any, hidden map[string]bool) (out []Beside) {
	for _, f := range asked {
		if hidden[f.Key] {
			continue
		}
		v := row[f.Key]
		if emptyValue(v) {
			continue
		}
		if f.From != nil {
			if _, d, err := s.list(ctx, f.From.List); err == nil {
				f.Options = slices.Clone(f.Options)
				for _, code := range codesOf(v) {
					if e := d.get(code); e != nil {
						f.Options = append(f.Options, store.Option{Value: code, Label: e.Label})
					}
				}
			}
		}
		if w := strings.TrimSpace(s.answerText(ctx, f, v)); w != "" {
			out = append(out, Beside{f.Key, f.Label, w})
		}
	}
	return out
}

// answerText is an answer as a page shows it: that of a letter, with the day
// and the yes or no in the language of the reader.
func (s *Service) answerText(ctx context.Context, f store.DataField, v any) string {
	words := &docWords{lang: langOf(ctx), zone: s.localZone(ctx)}
	if words.lang != "en" {
		words.lang = "th"
	}
	if yes, is := v.(bool); is {
		return words.say(map[bool]string{true: "Yes", false: "No"}[yes])
	}
	if f.Type == "date" {
		if d, err := time.Parse(dayForm, dayOf(v)); err == nil {
			return words.short(time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, words.zone))
		}
	}
	return s.letterText(ctx, f, v, words.zone)
}

// groupToken is the group itself while it answers.
func groupToken(c *store.Case, node string) *engine.Token {
	for _, t := range c.Instance.Tokens {
		if t.Node == node && t.Wait == engine.WaitMulti && !t.MIInner {
			return t
		}
	}
	return nil
}

// mayFollow: of a group that still answers, who has given their points reads
// those of the others from then on, and the chair from when they are asked.
// view is what the person may read once it is over.
func (s *Service) mayFollow(ctx context.Context, by Actor, pn *engine.Panel, c *store.Case, t *engine.Token, view string) bool {
	if !pn.After || view != pointsAll || by.ID == "" {
		return false
	}
	rows, _ := c.Instance.Vars[pn.Result].([]any)
	if slices.ContainsFunc(rows, func(x any) bool { r, _ := x.(map[string]any); return r["by"] == by.ID }) {
		return true
	}
	if slices.Contains(t.MIItems, any(by.ID)) || pn.Chair == "" || !anyOf(s.inApp(ctx, by, c.App), []string{pn.Chair}) {
		return false
	}
	return slices.ContainsFunc(c.Instance.Tokens, func(x *engine.Token) bool { return x.Scope == t.ID && engine.Chairs(x.Locals) })
}

// following is a group that still answers, for who may know of it: how many
// have, and for who may follow it what they said.
func (s *Service) following(ctx context.Context, by Actor, n *bpmn.Node, c *store.Case, t *engine.Token, hidden map[string]bool, view string) *GroupState {
	pn, _ := engine.PanelOf(n)
	rows, _ := c.Instance.Vars[pn.Result].([]any)
	g := &GroupState{Kind: pn.Kind, Node: n.ID, Step: firstNonEmpty(n.Name, n.ID), Answered: len(rows), Total: len(t.MIItems)}
	if !s.mayFollow(ctx, by, pn, c, t, view) {
		g.Score = s.scoreSheet(ctx, by, n, c, hidden, "")
		return g
	}
	g.Score = s.scoreSheet(ctx, by, n, c, hidden, pointsAll)
	g.Score.Result, g.Score.Why, g.Score.By = "", "", ""
	done := map[string]bool{}
	for _, x := range rows {
		r, _ := x.(map[string]any)
		done[strOf(r["by"])], done[strOf(r["member"])] = true, true
	}
	for _, x := range t.MIItems {
		if id := strOf(x); id != "" && !done[id] {
			g.Score.Waiting = append(g.Score.Waiting, s.nameOf(ctx, id))
		}
	}
	return g
}

// CaseScores are the scoring steps of a case that are over, for its page. One
// that still goes on is there when its members may read each other (After).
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
		if pn == nil || view == "" || view == pointsNone || fv.Hidden[pn.Result] {
			continue
		}
		if t := groupToken(c, id); t != nil {
			if pn.After && (view == pointsAll || slices.Contains(t.MIItems, any(by.ID))) {
				out = append(out, s.following(ctx, by, p.Nodes[id], c, t, fv.Hidden, view))
			}
			continue
		}
		if running[id] || strOf(c.Instance.Vars[pn.Result+"Outcome"]) == "" {
			continue
		}
		rows, _ := c.Instance.Vars[pn.Result].([]any)
		g := &GroupState{Kind: pn.Kind, Node: id, Step: firstNonEmpty(p.Nodes[id].Name, id), Done: true, Score: s.scoreSheet(ctx, by, p.Nodes[id], c, fv.Hidden, view)}
		if view != pointsTold {
			g.Answered, g.Total = len(rows), len(rows)
		}
		out = append(out, g)
	}
	return out
}
