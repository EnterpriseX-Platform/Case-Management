package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// A panel is a task answered by several people. It stands on the step as
// cm:panel (JSON), so it is versioned with the flow and needs no loops or
// gateways to be drawn.
//
//	vote   - everyone is asked at once; the rule says how many must agree
//	levels - one after the other; the amount says how far up it goes
//	score  - everyone gives points for each criterion (score.go)
//
// Each answer is kept as a row of a list field. The case itself only gets the
// outcome, so one member's answer never overwrites another's.
type Panel struct {
	Kind          string       `json:"kind"`                    // vote | levels | score
	Rule          string       `json:"rule,omitempty"`          // vote: all (default) | majority | first | a number
	Role          string       `json:"role,omitempty"`          // vote: everyone with this role
	Field         string       `json:"field,omitempty"`         // vote: a case field with a person or a list of people
	Column        string       `json:"column,omitempty"`        // vote: the column of Field with the person, when it is a table
	Amount        string       `json:"amount,omitempty"`        // levels: the number field compared with upTo
	Levels        []PanelLevel `json:"levels,omitempty"`        // levels: from the lowest up
	Decision      string       `json:"decision,omitempty"`      // yes/no field that gets the outcome
	Result        string       `json:"result,omitempty"`        // list field with everyone's answers
	WaitAll       bool         `json:"waitAll,omitempty"`       // hear everyone even when the outcome is certain
	NotRequester  bool         `json:"notRequester,omitempty"`  // the person who submitted the case does not take part
	SeenBy        []string     `json:"seenBy,omitempty"`        // score: roles that read everybody's points by name, besides who manages the case
	TellRequester bool         `json:"tellRequester,omitempty"` // score: who opened the case is told the result
	After         bool         `json:"after,omitempty"`         // score: who has answered reads the answers of the others from then on
	ChairForm     string       `json:"chairForm,omitempty"`     // score: the form the chair fills in beside the outcome
	ScoreRules
}

type PanelLevel struct {
	Name string   `json:"name,omitempty"`
	Role string   `json:"role"`
	UpTo *float64 `json:"upTo,omitempty"` // the last level needed for amounts up to this; empty = no limit
}

// PanelOf reads the panel of a step; nil when one person answers it.
func PanelOf(n *bpmn.Node) (*Panel, error) {
	if n == nil || strings.TrimSpace(n.Ext["panel"]) == "" {
		return nil, nil
	}
	var p Panel
	if err := json.Unmarshal([]byte(n.Ext["panel"]), &p); err != nil {
		return nil, fmt.Errorf("the group settings of %q cannot be read: %w", firstNonEmpty(n.Name, n.ID), err)
	}
	if p.Result == "" {
		p.Result = n.ID + "Votes"
	}
	return &p, nil
}

// Check says what is missing in the settings, in words for the builder.
func (p *Panel) Check() error {
	switch p.Kind {
	case "vote":
		if p.Role == "" && p.Field == "" {
			return fmt.Errorf("choose who takes part")
		}
		if n, err := strconv.Atoi(p.Rule); err == nil && n < 1 || err != nil && p.Rule != "" && p.Rule != "all" && p.Rule != "majority" && p.Rule != "first" {
			return fmt.Errorf("choose how many must agree")
		}
	case "levels":
		if len(p.Levels) == 0 {
			return fmt.Errorf("add at least one level")
		}
		for i, l := range p.Levels {
			if l.Role == "" {
				return fmt.Errorf("level %d has nobody responsible", i+1)
			}
			if l.UpTo == nil && i < len(p.Levels)-1 {
				return fmt.Errorf("level %d has no limit, so the levels after it are never used", i+1)
			}
			if i > 0 && l.UpTo != nil && p.Levels[i-1].UpTo != nil && *l.UpTo <= *p.Levels[i-1].UpTo {
				return fmt.Errorf("the limit of level %d must be higher than the one before", i+1)
			}
		}
		if len(p.Levels) > 1 && p.Amount == "" {
			return fmt.Errorf("choose the amount that decides how far up it goes")
		}
		if p.Decision == "" {
			return fmt.Errorf("choose the field for the outcome")
		}
	case "score":
		if p.Role == "" && p.Field == "" {
			return fmt.Errorf("choose who takes part")
		}
		return p.check()
	default:
		return fmt.Errorf("unknown kind %q", p.Kind)
	}
	return nil
}

// needed is how many of total must say yes.
func (p *Panel) needed(total int) int {
	switch p.Rule {
	case "majority":
		return total/2 + 1
	case "first":
		return 1
	case "", "all":
		return total
	}
	n, _ := strconv.Atoi(p.Rule)
	return min(max(n, 1), total)
}

func (r *run) enterPanel(t *Token, n *bpmn.Node, p *Panel) error {
	if err := p.Check(); err != nil {
		return fmt.Errorf("%s: %w", firstNonEmpty(n.Name, n.ID), err)
	}
	var items []any
	if p.Kind == "levels" {
		amount, ok := toFloat(r.vars(t)[p.Amount])
		if !ok && len(p.Levels) > 1 { // an unknown amount must not stop at the lowest level
			return fmt.Errorf("the amount that decides who approves is not filled in")
		}
		for i := range p.Levels {
			items = append(items, float64(i))
			if u := p.Levels[i].UpTo; u != nil && amount <= *u {
				break
			}
		}
		if last := p.Levels[len(items)-1].UpTo; len(items) == len(p.Levels) && last != nil && amount > *last {
			return fmt.Errorf("nobody may approve %v; the highest level goes up to %v", amount, *last)
		}
	} else {
		people, err := r.panelPeople(t, p)
		if err != nil {
			return err
		}
		if len(people) == 0 {
			// never pass a decision nobody could take
			return fmt.Errorf("nobody can take part in %q", firstNonEmpty(n.Name, n.ID))
		}
		if p.Kind == "score" && len(people) < p.Quorum {
			return fmt.Errorf("%q needs %d members but only %d can take part", firstNonEmpty(n.Name, n.ID), p.Quorum, len(people))
		}
		for _, x := range people {
			items = append(items, x)
		}
	}
	fresh := map[string]any{p.Result: []any{}}
	if p.Decision != "" {
		fresh[p.Decision] = nil // the outcome of an earlier round
	}
	r.put(t, fresh)
	t.MIItems, t.MINext, t.MIOpen = items, 0, 0
	r.addWaiting(t, WaitMulti)
	r.armBoundaries(t, n)
	if p.Kind == "levels" {
		r.askNext(t, p)
		return nil
	}
	for range items {
		r.askNext(t, p)
	}
	return nil
}

func (r *run) panelPeople(t *Token, p *Panel) ([]string, error) {
	var all []string
	if p.Field != "" {
		all = people(r.vars(t)[p.Field], p.Column)
	}
	if r.e.Members != nil {
		x, err := r.e.Members(WithApp(r.ctx, r.in.App), p.Role, all)
		if err != nil {
			return nil, err
		}
		all = x
	} else if p.Role != "" {
		return nil, fmt.Errorf("the people of role %q are not known here", p.Role)
	}
	requester := fmt.Sprint(r.in.Vars["initiator"])
	seen, out := map[string]bool{}, []string{}
	for _, x := range all {
		if x == "" || seen[x] || (p.NotRequester && x == requester) {
			continue
		}
		seen[x] = true
		out = append(out, x)
	}
	return out, nil
}

// people reads a person field: an id, a list of ids, or rows with a person in
// the named column (else "user", "person" or "member").
func people(v any, column string) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []string:
		return x
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, people(e, column)...)
		}
		return out
	case map[string]any:
		names := []string{column}
		if column == "" {
			names = []string{"user", "person", "member", "id"}
		}
		for _, k := range names {
			if s, ok := x[k].(string); ok && s != "" {
				return []string{s}
			}
		}
	}
	return nil
}

func (r *run) askNext(c *Token, p *Panel) {
	i := c.MINext
	c.MINext++
	c.MIOpen++
	loc := copyVars(c.Locals)
	if loc == nil {
		loc = map[string]any{}
	}
	loc["loopCounter"] = i
	if p.Kind == "levels" {
		l := p.Levels[i]
		loc["level"] = firstNonEmpty(l.Name, l.Role)
	} else {
		loc["member"] = c.MIItems[i]
	}
	r.q = append(r.q, &Token{ID: r.tid(), Node: c.Node, Scope: c.ID, Locals: loc, MIInner: true})
}

// Secret: answers of a group that nobody sees before it is over.
func (p *Panel) Secret() bool { return p.Kind == "vote" || p.Kind == "score" }

// panelWork says who one work item of a panel is for.
func panelWork(t *Token, p *Panel, w *WorkItem) {
	if p == nil || !t.MIInner {
		return
	}
	if Chairs(t.Locals) {
		w.Role, w.Assignee, w.Fixed = p.Chair, "", false
		return
	}
	i, _ := toInt(t.Locals["loopCounter"])
	if p.Kind == "levels" && i < len(p.Levels) {
		w.Role, w.Assignee = p.Levels[i].Role, ""
		return
	}
	// a vote is personal: nobody else with the role may give it
	w.Role, w.Assignee, w.Fixed = "", fmt.Sprint(t.Locals["member"]), true
}

// answerPanel records one answer and moves on when the outcome is certain.
func (r *run) answerPanel(t *Token, n *bpmn.Node, p *Panel, by string, out map[string]any) error {
	c := r.findToken(t.Scope)
	if c == nil {
		return ErrNotWaiting
	}
	if Chairs(t.Locals) {
		return r.chairSays(t, c, p, by, out)
	}
	held := r.vars(c)
	rows, _ := held[p.Result].([]any)
	row := map[string]any{"by": by, "at": r.e.Now().UTC().Format(time.RFC3339)}
	for _, k := range []string{"level", "member"} {
		if v, ok := t.Locals[k]; ok && fmt.Sprint(v) != by {
			row[k] = v
		}
	}
	if p.Kind == "score" {
		points, err := p.Given(out[ScoresKey])
		if err != nil {
			return err
		}
		row["scores"], row["total"] = points, p.Total(points)
	}
	for k, v := range out {
		if k == ScoresKey {
			continue
		}
		if k == p.Decision {
			row["approved"] = v
		} else if old, ok := held[k]; !ok || !same(old, v) {
			row[k] = v // what this person wrote, not the case values shown to them
		}
	}
	rows = append(slices.Clone(rows), row)
	r.put(c, map[string]any{p.Result: rows})
	r.disarm(t)
	r.remove(t)
	r.log(t.Node, "answer", t.ID)
	c.MIOpen--
	if p.Kind == "score" {
		return r.scored(c, p, rows)
	}

	yes, no := 0, 0
	for _, x := range rows {
		if m, ok := x.(map[string]any); ok {
			if a, isBool := m["approved"].(bool); isBool && !a {
				no++
			} else {
				yes++ // an opinion without a decision counts as given
			}
		}
	}
	total := len(c.MIItems)
	var done, approved bool
	switch {
	case p.Kind == "levels":
		approved = no == 0
		if done = no > 0 || c.MINext >= total; !done {
			r.askNext(c, p)
			return nil
		}
	case p.Rule == "first":
		done, approved = true, no == 0
	default:
		need := p.needed(total)
		approved = yes >= need
		done = approved || no > total-need
		if p.WaitAll {
			done = c.MIOpen == 0
		}
	}
	if !done {
		return nil
	}
	outcome := map[string]any{p.Result + "Yes": float64(yes), p.Result + "No": float64(no)}
	if p.Decision != "" {
		outcome[p.Decision] = approved
	}
	r.put(c, outcome)
	r.cancelScope(c.ID) // those not asked any more
	r.disarm(c)
	r.remove(c)
	r.leave(c)
	return nil
}

func same(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(x, ",", ""), 64)
		return f, err == nil
	}
	return 0, false
}

// Back is where a step that was sent back returns to.
type Back struct {
	Node string `json:"node"`
	By   string `json:"by"`
	// Group: a group step asked, and starts over when the work returns: what
	// was agreed so far was about the text before the change.
	Group bool `json:"group,omitempty"`
}

// SendBack asks for a change at an earlier step without starting over: that
// step opens again for the person who did it, and finishing it returns the
// work to the one who asked, past the steps in between.
func (e *Engine) SendBack(ctx context.Context, p *bpmn.Process, in *Instance, tokenID, toNode, toPerson, note, by string) (*Effects, error) {
	r, err := e.load(ctx, p, in, by)
	if err != nil {
		return nil, err
	}
	t := r.findToken(tokenID)
	if t == nil || t.Wait != WaitUser {
		return nil, ErrNotWaiting
	}
	if !e.CanSendBack(p, in, tokenID, toNode) {
		return nil, fmt.Errorf("engine: work cannot be sent back to %s", toNode)
	}
	group := t.MIInner
	if group { // the others are not asked any more
		c := r.findToken(t.Scope)
		if c == nil {
			return nil, ErrNotWaiting
		}
		if pn, err := PanelOf(p.Nodes[c.Node]); err == nil && pn != nil {
			r.in.Vars[pn.Result] = []any{} // votes given so far stay in the audit trail only
		}
		r.cancelScope(c.ID)
		t = c
	}
	r.cancelToken(t)
	r.log(toNode, "sendback", t.ID)
	r.q = append(r.q, &Token{ID: r.tid(), Node: toNode, Scope: t.Scope, Locals: t.Locals,
		Back: append(append([]Back{}, t.Back...), Back{Node: t.Node, By: by, Group: group}), Person: toPerson, Note: note, Given: true})
	return r.fx, r.drain()
}

// CanSendBack says whether the work of a token can be sent back to a step:
// a task on the same level of the flow that one person did. The work of a
// group step can be sent back too, not a task repeated for each of a list.
func (e *Engine) CanSendBack(p *bpmn.Process, in *Instance, tokenID, toNode string) bool {
	var t *Token
	for _, x := range in.Tokens {
		if x.ID == tokenID {
			t = x
		}
	}
	if t == nil || t.Node == toNode {
		return false
	}
	from, to := p.Nodes[t.Node], p.Nodes[toNode]
	if t.MIInner && (from == nil || from.Ext["panel"] == "") {
		return false
	}
	return from != nil && to != nil && to.Type == bpmn.UserTask && to.Parent == from.Parent && to.Ext["panel"] == "" && to.MultiInstance == nil
}
