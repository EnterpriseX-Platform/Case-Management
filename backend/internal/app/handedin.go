package app

// What the steps of a case handed in, each form as it was sent: for paper, and
// for who decides on it. Answers written in words belong to the step that gave
// them, also where forms made earlier keep them under one key.

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// HandedIn is what stands above the answer of who decides.
type HandedIn struct {
	Forms []PrintForm    `json:"forms"`
	Vars  map[string]any `json:"vars"`
}

// HandedTo gives who works on a step the forms sent in before it. The right to
// do the step is enough: nobody decides on what they cannot read.
func (s *Service) HandedTo(ctx context.Context, by Actor, workID string) (*HandedIn, error) {
	w, c, _, _, err := s.OpenWork(ctx, by, workID)
	if err != nil {
		return nil, err
	}
	if c.Instance == nil {
		return &HandedIn{Forms: []PrintForm{}, Vars: map[string]any{}}, nil
	}
	if err := s.Viewed(ctx, by, c); err != nil {
		return nil, err
	}
	forms, vars, _, err := s.formsSent(ctx, by, c)
	if err != nil {
		return nil, err
	}
	out := &HandedIn{Forms: []PrintForm{}, Vars: vars}
	for _, f := range forms {
		// the form of this very step stands under it, to be filled in
		if f.SentAt != nil && (w.Extra != nil || f.form == "" || f.form != w.FormKey || f.node != "" && f.node != w.Node) {
			out.Forms = append(out.Forms, f)
		}
	}
	return out, nil
}

// formsSent are the forms of the steps a case went through or stands at, in
// the version the case runs on and without what the person may not see. The
// same form filled in again (after a correction, by a later step) is one form;
// steps that decide have one each.
func (s *Service) formsSent(ctx context.Context, by Actor, c *store.Case) ([]PrintForm, map[string]any, FieldView, error) {
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	if err != nil {
		return nil, nil, FieldView{}, err
	}
	ws = steps(ws)
	slices.SortStableFunc(ws, func(a, b *store.Work) int { return a.CreatedAt.Compare(b.CreatedAt) })
	vars, all := s.RedactVars(ctx, by, c, c.Instance.Vars, "")
	vars, all = s.PointsAway(ctx, by, c, vars, all)
	vars = layer(vars, map[string]any{"": nil}) // a copy: the case itself keeps everything
	delete(vars, "")
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil, nil, all, err
	}
	type at struct {
		form, node string // node: of a step that decides
		sent       *store.Work
	}
	found := map[string]*at{}
	var keys []string
	for _, w := range ws {
		// a vote that is open stays secret, and what a member wrote beside points stands with the points
		if w.FormKey == "" || w.Status == store.WorkCancelled || inRounds(p, w.Node) {
			continue
		}
		if (all.Voting[w.Node] || scorePanel(p, w.Node) != nil) && w.FormKey != panelForm(p.Nodes[w.Node]) { // that of the chair is about the case
			continue
		}
		k, node := w.FormKey, ""
		if saysYesOrNo(p, w) {
			k, node = k+"@"+w.Node, w.Node
		}
		if found[k] == nil {
			keys, found[k] = append(keys, k), &at{form: w.FormKey, node: node}
		}
		if found[k].sent = nil; w.Status == store.WorkDone { // else it is being changed again
			found[k].sent = w
		}
	}
	answers := s.answersSent(ctx, c, all)
	var out []PrintForm
	for _, k := range keys {
		x := found[k]
		f, err := s.FormOf(ctx, c.VersionID, x.form)
		if isNotFound(err) { // said, so that nobody takes it for a request without it
			if w := x.sent; w != nil {
				out = append(out, PrintForm{Key: k, Name: firstNonEmpty(w.Name, x.form), Schema: map[string]any{}, SentAt: w.CompletedAt, Lost: true, form: x.form, node: x.node})
			}
			continue
		} else if err != nil {
			return nil, nil, all, err
		}
		red, fv := s.redactVars(ctx, by, c, vars, x.form, false)
		vars = red
		for h := range all.Hidden {
			fv.Hidden[h] = true
		}
		f = s.NamedForm(ctx, c, vars, RedactForm(f, fv))
		pf := PrintForm{Key: k, Name: f.Name, Schema: f.Schema, form: x.form, node: x.node}
		if w := x.sent; w != nil {
			pf.Step, pf.SentAt, pf.SentBy = w.Name, w.CompletedAt, firstNonEmpty(s.People(ctx, w.CompletedBy)[w.CompletedBy], w.CompletedBy)
			if d, ok := answers[w.ID]; ok {
				pf.Own = s.ownWords(ctx, c, p, ws, w, f, answers, d, vars)
			}
		}
		out = append(out, pf)
	}
	return append(out, s.roundsSent(ctx, c, p, vars, all)...), vars, all, nil
}

// roundsSent are the steps done in rounds: one table each, a row for every
// round that was handed in.
func (s *Service) roundsSent(ctx context.Context, c *store.Case, p *bpmn.Process, vars map[string]any, fv FieldView) (out []PrintForm) {
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil {
		return nil
	}
	for _, f := range s.roundTables(ctx, v, p) {
		var in []any
		var last time.Time
		rows, _ := vars[f.Key].([]any)
		for _, r := range rows {
			row, _ := r.(map[string]any)
			if at, err := time.Parse(time.RFC3339, strOf(row[engine.RoundAt])); err == nil {
				if in = append(in, r); at.After(last) {
					last = at
				}
			}
		}
		if len(in) == 0 || fv.Hidden[f.Key] {
			continue
		}
		fd := map[string]any{}
		if raw, err := json.Marshal(f); err != nil || json.Unmarshal(raw, &fd) != nil {
			continue
		}
		out = append(out, PrintForm{Key: f.Key, Name: f.Label, Step: f.Label, SentAt: &last, Own: map[string]any{f.Key: in}, Schema: map[string]any{"fields": []any{fd}}})
	}
	return out
}

// answersSent is what went with each work when it was finished.
func (s *Service) answersSent(ctx context.Context, c *store.Case, fv FieldView) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, a := range s.caseTrail(ctx, c, fv, 1000) {
		if a.Action == "work.complete" {
			if d, ok := a.Data["data"].(map[string]any); ok {
				out[strOf(a.Data["work"])] = d
			}
		}
	}
	return out
}

// OwnWords are the remarks of finished work where the case holds those of a
// later step; seen are the values the reader may see.
func (s *Service) OwnWords(ctx context.Context, w *store.Work, c *store.Case, f *store.Form, seen map[string]any) map[string]any {
	if w.Status != store.WorkDone || w.Extra != nil || f == nil || c == nil || c.Instance == nil {
		return nil
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkDone}})
	if err != nil {
		return nil
	}
	answers := s.answersSent(ctx, c, FieldView{})
	sent, ok := answers[w.ID]
	if !ok {
		return nil
	}
	out := s.ownWords(ctx, c, p, ws, w, f, answers, sent, c.Instance.Vars)
	for k := range out { // hidden from the reader or shown in part: so are the earlier words
		if !sameValue(seen[k], c.Instance.Vars[k]) {
			delete(out, k)
		}
	}
	return out
}

// ownWords are the remarks of one step where the case has come to hold others:
// a step that decided later wrote into the same field. A text that was
// corrected since stands as it was corrected.
func (s *Service) ownWords(ctx context.Context, c *store.Case, p *bpmn.Process, ws []*store.Work, w *store.Work, f *store.Form, answers map[string]map[string]any, sent, now map[string]any) map[string]any {
	var keys []string
	for _, fd := range fields(f) {
		if k := strOf(fd["key"]); wordsAsked(fd) && !sameValue(sent[k], now[k]) {
			keys = append(keys, k)
		}
	}
	var out map[string]any
	for k, d := range s.lastRemark(ctx, c, p, ws, keys, answers) {
		if d.ID == w.ID {
			continue
		}
		if out == nil {
			out = map[string]any{}
		}
		out[k] = sent[k]
	}
	return out
}

// wordsAsked: a question answered in words, not one that is only shown.
func wordsAsked(fd map[string]any) bool {
	return (fd["type"] == "textarea" || fd["type"] == "longtext") && fd["readOnly"] != true
}

// inRounds: each round keeps its answers in a row of a table, not in the case.
func inRounds(p *bpmn.Process, node string) bool {
	r, err := engine.RepeatOf(p.Nodes[node])
	return err == nil && r != nil
}

// saysYesOrNo: the step approves, alone or as a group.
func saysYesOrNo(p *bpmn.Process, w *store.Work) bool {
	if firstNonEmpty(w.Decision, decisionField(p, w.Node)) != "" {
		return true
	}
	pn, err := engine.PanelOf(p.Nodes[w.Node])
	return err == nil && pn != nil
}

// lastRemark says who was the last to answer each question that only steps
// that decide ask: their remarks. What a request asked is part of the request;
// who left the box empty said nothing.
func (s *Service) lastRemark(ctx context.Context, c *store.Case, p *bpmn.Process, ws []*store.Work, keys []string, answers map[string]map[string]any) map[string]*store.Work {
	out, plain := map[string]*store.Work{}, []string{}
	if len(keys) == 0 {
		return out
	}
	for _, d := range ws {
		if d.FormKey == "" || d.Extra != nil || d.Status != store.WorkDone || d.CompletedAt == nil {
			continue
		}
		f, err := s.FormOf(ctx, c.VersionID, d.FormKey)
		if err != nil {
			continue
		}
		for _, k := range keys {
			if fd := fieldOf(fields(f), k); fd == nil || !wordsAsked(fd) {
				continue
			} else if !saysYesOrNo(p, d) {
				plain = append(plain, k)
			} else if d2, ok := answers[d.ID]; ok && blank(d2[k]) {
				continue
			} else if out[k] == nil || d.CompletedAt.After(*out[k].CompletedAt) {
				out[k] = d
			}
		}
	}
	for _, k := range plain {
		delete(out, k)
	}
	return out
}

// WordsOfOthers are the fields of a form that hold what somebody else, or
// another step, wrote while deciding. A person starts there with an empty
// field: one signs one's own words. The text of the request itself stays, it
// may be there to be corrected.
func (s *Service) WordsOfOthers(ctx context.Context, by Actor, w *store.Work, c *store.Case, f *store.Form) []string {
	if f == nil || c == nil || c.Instance == nil {
		return nil
	}
	var asked []string
	for _, fd := range fields(f) {
		if k := strOf(fd["key"]); wordsAsked(fd) && !blank(c.Instance.Vars[k]) {
			asked = append(asked, k)
		}
	}
	if len(asked) == 0 {
		return nil
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkDone}})
	if err != nil {
		return nil
	}
	last := s.lastRemark(ctx, c, p, ws, asked, s.answersSent(ctx, c, FieldView{}))
	return slices.DeleteFunc(asked, func(k string) bool {
		d := last[k]
		return d == nil || d.Node == w.Node && d.CompletedBy == by.ID
	})
}
