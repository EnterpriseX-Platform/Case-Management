package app

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// members gives the engine the active people for a group step: everyone with
// the role, and those named who still have an active account.
func (s *Service) members(ctx context.Context, role string, named []string) ([]string, error) {
	users, err := s.S.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	role = s.appRole(ctx, engine.AppOf(ctx), role)
	var out []string
	for _, u := range users {
		if u.Works(s.Now()) && ((role != "" && s.holds(ctx, u, role)) || contains(named, u.ID)) {
			out = append(out, u.ID)
		}
	}
	return out, nil
}

func hasField(m *CaseModel, key string) bool {
	for _, f := range m.Data {
		if f.Key == key {
			return true
		}
	}
	return false
}

// sendBackSteps are the earlier steps a step may send its work back to:
// "any", or named ones. Nothing set means it cannot.
func sendBackSteps(n *bpmn.Node) []string {
	if n == nil {
		return nil
	}
	return strings.FieldsFunc(n.Ext["sendBack"], func(r rune) bool { return r == ',' || r == ' ' })
}

// BackStep is an earlier step the work can be sent back to.
type BackStep struct {
	Node   string `json:"node"`
	Name   string `json:"name"`
	Person string `json:"person,omitempty"` // who did it last
	Who    string `json:"who,omitempty"`    // their name
	// Fields are the questions of that step, to mark what must be changed.
	Fields []store.DataField `json:"fields,omitempty"`
}

// GroupState tells a member how far the group is. In a vote who answered what
// is left out, so nobody's answer follows another's; a level of approval sees
// what the levels before it said.
type GroupState struct {
	Kind     string      `json:"kind"`
	Rule     string      `json:"rule,omitempty"`
	Answered int         `json:"answered"`
	Total    int         `json:"total"`
	Levels   []string    `json:"levels,omitempty"`
	Before   []Answer    `json:"before,omitempty"`
	Score    *ScoreSheet `json:"score,omitempty"` // of a group that gives points
	// Done: the group of an earlier step, named Step, has decided.
	Done bool   `json:"done,omitempty"`
	Step string `json:"step,omitempty"`
	Node string `json:"node,omitempty"` // of the step, on the page of the case
}

// Answer is what an earlier level of approval said.
type Answer struct {
	Level    string `json:"level,omitempty"`
	Who      string `json:"who"`
	At       string `json:"at,omitempty"`
	Approved *bool  `json:"approved,omitempty"`
	Text     string `json:"text,omitempty"`
}

// WorkExtras is what the work page shows beside the form: where the work can
// be sent back to and how far a group is.
func (s *Service) WorkExtras(ctx context.Context, by Actor, w *store.Work, c *store.Case, hidden map[string]bool) (back []BackStep, group *GroupState) {
	if c == nil || c.Instance == nil || w.Extra != nil {
		return nil, nil
	}
	p, ver, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil, nil
	}
	n := p.Nodes[w.Node]
	if allowed := sendBackSteps(n); len(allowed) > 0 {
		for _, d := range s.lastDone(ctx, c.ID) {
			t := d.Node
			if (!contains(allowed, "any") && !contains(allowed, t)) || !s.E.CanSendBack(p, c.Instance, w.TokenID, t) {
				continue
			}
			b := BackStep{Node: t, Name: firstNonEmpty(p.Nodes[t].Name, t), Person: d.CompletedBy}
			if u, err := s.S.GetUser(ctx, b.Person); err == nil && u != nil {
				b.Who = u.Name
			}
			back = append(back, b)
		}
	}
	if pn, err := engine.PanelOf(n); err != nil || pn == nil {
		group = s.decided(ctx, by, p, ver, c, hidden)
	} else {
		for _, t := range c.Instance.Tokens {
			if t.Node == w.Node && t.Wait == engine.WaitMulti {
				rows, _ := c.Instance.Vars[pn.Result].([]any)
				group = &GroupState{Kind: pn.Kind, Rule: pn.Rule, Answered: len(rows), Total: len(t.MIItems)}
				if pn.Kind == "score" {
					view := ""
					if engine.Chairs(w.Input) {
						view = pointsAll
					}
					if w.Status == store.WorkDone && w.CompletedBy == by.ID && !engine.Chairs(w.Input) { // looks at what they sent
						if v := s.pointsFor(ctx, by, c)[w.Node]; s.mayFollow(ctx, by, pn, c, t, v) && !s.ScoresAway(ctx, by, c, ver) {
							group = s.following(ctx, by, n, c, t, hidden, v)
							continue
						}
					}
					group.Score = s.scoreSheet(ctx, by, n, c, hidden, view)
					group.Score.Chair, group.Score.Result, group.Score.Why, group.Score.By = view != "", "", "", ""
				}
				for i := 0; pn.Kind == "levels" && i < len(t.MIItems) && i < len(pn.Levels); i++ {
					group.Levels = append(group.Levels, firstNonEmpty(pn.Levels[i].Name, pn.Levels[i].Role))
				}
				if pn.Kind == "levels" && !hidden[pn.Result] {
					for _, x := range rows {
						if row, ok := x.(map[string]any); ok {
							group.Before = append(group.Before, s.levelAnswer(ctx, row, hidden))
						}
					}
				}
			}
		}
	}
	return back, group
}

// decided is what a group answered in an earlier step: whoever decides after
// it reads the opinions, not only the outcome. A vote still going on is not
// shown, and neither is one whose answers the person may not see, nor points
// whose tab is not theirs: they read the fields that keep the outcome.
func (s *Service) decided(ctx context.Context, by Actor, p *bpmn.Process, v *store.Version, c *store.Case, hidden map[string]bool) *GroupState {
	running := map[string]bool{}
	for _, t := range c.Instance.Tokens {
		running[t.Node] = true
	}
	var last *GroupState
	at, views := "", s.pointsFor(ctx, by, c)
	away := len(views) > 0 && s.ScoresAway(ctx, by, c, v)
	for _, id := range nodeOrder(p) {
		n := p.Nodes[id]
		pn, err := engine.PanelOf(n)
		if err != nil || pn == nil || running[id] || hidden[pn.Result] && views[id] == "" || views[id] == pointsNone || away && views[id] != "" {
			continue
		}
		rows, _ := c.Instance.Vars[pn.Result].([]any)
		g := &GroupState{Kind: pn.Kind, Rule: pn.Rule, Step: firstNonEmpty(n.Name, n.ID), Done: true, Answered: len(rows), Total: len(rows)}
		if pn.Kind == "score" {
			g.Score = s.scoreSheet(ctx, by, n, c, hidden, views[id])
			if views[id] == pointsTold {
				g.Answered, g.Total = 0, 0
			}
		}
		when := ""
		for _, x := range rows {
			if row, ok := x.(map[string]any); ok {
				a := s.levelAnswer(ctx, row, hidden)
				when = max(when, a.At)
				if v := views[id]; v == "" || v == pointsAll || v == pointsOwn && row["by"] == by.ID {
					g.Before = append(g.Before, a)
				}
			}
		}
		if len(rows) > 0 && when >= at {
			last, at = g, when
		}
	}
	return last
}

func (s *Service) levelAnswer(ctx context.Context, row map[string]any, hidden map[string]bool) Answer {
	str := func(k string) string { v, _ := row[k].(string); return v }
	a := Answer{Level: str("level"), Who: str("by"), At: str("at")}
	if u, err := s.S.GetUser(ctx, a.Who); err == nil && u != nil {
		a.Who = u.Name
	}
	if ok, is := row["approved"].(bool); is {
		a.Approved = &ok
	}
	var said []string
	for k, v := range row {
		if t, ok := v.(string); ok && strings.TrimSpace(t) != "" && !hidden[k] && !contains([]string{"level", "by", "at", "member"}, k) {
			said = append(said, t)
		}
	}
	sort.Strings(said)
	a.Text = strings.Join(said, " · ")
	return a
}

// lastDone is the last finished work of each step of a case, the latest first.
func (s *Service) lastDone(ctx context.Context, caseID string) []*store.Work {
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: caseID})
	last := map[string]*store.Work{}
	for _, w := range steps(ws) {
		if w.CompletedBy == "" || w.CompletedAt == nil || SystemID(w.CompletedBy) {
			continue
		}
		if o := last[w.Node]; o == nil || w.CompletedAt.After(*o.CompletedAt) {
			last[w.Node] = w
		}
	}
	out := make([]*store.Work, 0, len(last))
	for _, w := range last {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := out[i].CompletedAt, out[j].CompletedAt; !a.Equal(*b) {
			return a.After(*b)
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// SendBack opens an earlier step again with a reason. When it is done the
// work returns to the person who asked, not through the steps in between.
// Points say what is wrong question by question; then the reason may be left out.
func (s *Service) SendBack(ctx context.Context, by Actor, workID, toNode, reason string, points ...Point) (*store.Case, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" && len(points) > 0 {
		var said []string
		for _, x := range points {
			if n := strings.TrimSpace(x.Note); n != "" && !contains(said, n) {
				said = append(said, n)
			}
		}
		reason = strings.Join(said, "; ")
	}
	if reason == "" {
		return nil, invalid("write what must be changed")
	}
	var out *store.Case
	err := s.tx(ctx, func(ctx context.Context) error {
		w, err := s.S.HoldWork(ctx, workID) // see Complete
		if err != nil {
			return err
		}
		if w.Status == store.WorkDone || w.Status == store.WorkCancelled {
			return conflict("work item is %s", w.Status)
		}
		if w.Extra != nil {
			return errAdded
		}
		if !s.canWork(ctx, by, w) || !s.poolAllowed(ctx, by, w) {
			return ErrForbidden
		}
		c, err := s.S.GetCase(ctx, w.CaseID)
		if err != nil {
			return err
		}
		p, _, err := s.Process(ctx, c.VersionID)
		if err != nil {
			return err
		}
		if a := sendBackSteps(p.Nodes[w.Node]); !contains(a, "any") && !contains(a, toNode) {
			return invalid("this step cannot send work back to %q", toNode)
		}
		person := ""
		for _, d := range s.lastDone(ctx, c.ID) {
			if d.Node == toNode {
				person = d.CompletedBy
			}
		}
		if person == "" {
			return invalid("nobody has done that step yet")
		}
		fx, err := s.E.SendBack(ctx, p, c.Instance, w.TokenID, toNode, person, reason, by.ID)
		if errors.Is(err, engine.ErrNotWaiting) {
			return conflict("work item was already completed")
		}
		if err != nil {
			return invalid("%v", err)
		}
		if err := s.setPoints(ctx, by, c, p, w.Node, toNode, points); err != nil {
			return err
		}
		if err := s.audit(ctx, by, "work.sendback", "case", c.ID, map[string]any{"work": w.ID, "node": w.Node, "name": w.Name,
			"to": toNode, "toName": firstNonEmpty(p.Nodes[toNode].Name, toNode), "reason": reason, "points": len(points)}); err != nil {
			return err
		}
		out = c
		if err := s.apply(ctx, by, c, p, fx); err != nil {
			return err
		}
		s.tellBack(ctx, by, c, p, w)
		return nil
	})
	return out, err
}

// fixedWork keeps work that is for one person with that person: a vote, or a
// step sent back to who did it. It only moves to their deputy, and to the
// step's own role when they left.
func (s *Service) fixedWork(ctx context.Context, w *store.Work, c *store.Case, others []engine.WorkItem) error {
	if !s.mayGet(ctx, w.Assignee, w, c) { // cannot open the app: whoever has the role, else the supervisors
		w.Assignee, w.Fixed = "", false
		w.Role = firstNonEmpty(w.Role, RoleSupervisor)
		return nil
	}
	if strings.HasPrefix(w.Assignee, webPrefix) { // who sent the case in has no account
		return nil
	}
	if u, err := s.S.GetUser(ctx, w.Assignee); (err != nil || u == nil || !u.Works(s.Now())) && w.Role != "" {
		w.Assignee, w.Fixed = "", false
		return nil
	}
	asked := w.Assignee
	if err := s.delegate(ctx, w, c); err != nil {
		return err
	}
	if w.Assignee != asked {
		for _, o := range others { // one person never votes twice
			if o.Node == w.Node && o.ID != w.ID && o.Assignee == w.Assignee {
				w.Assignee, w.DelegatedFrom = asked, ""
				break
			}
		}
	}
	w.Status = store.WorkClaimed
	return nil
}

// openVotes notes the votes that are still open in fv and returns the fields
// holding their answers: nobody sees who said what before the vote is over.
func (s *Service) openVotes(ctx context.Context, c *store.Case, fv *FieldView) (results []string) {
	if c == nil || c.Instance == nil {
		return nil
	}
	var p *bpmn.Process
	for _, t := range c.Instance.Tokens {
		if t.Wait != engine.WaitMulti || t.MIInner {
			continue
		}
		if p == nil {
			var err error
			if p, _, err = s.Process(ctx, c.VersionID); err != nil {
				return nil
			}
		}
		if pn, err := engine.PanelOf(p.Nodes[t.Node]); err == nil && pn != nil && pn.Secret() {
			if fv.Voting == nil {
				fv.Voting = map[string]bool{}
			}
			fv.Voting[t.Node] = true
			results = append(results, pn.Result)
		}
	}
	return results
}
