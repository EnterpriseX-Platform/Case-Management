package app

// Letters that go out by themselves when a step ends: the approval that is
// written the moment the head says yes. They are numbered, frozen and checked
// like those somebody issues. One that cannot be written stops nobody's case;
// it stands among the incidents until somebody helps.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func validAuto(l store.Letter, p *bpmn.Process) error {
	if len(l.Auto) > 30 {
		return invalid("letter %s: at most 30 steps issue it", l.Key)
	}
	for _, a := range l.Auto {
		switch {
		case p != nil && p.Nodes[a.Step] == nil:
			return invalid("letter %s: the step that issues it is not in the flow any more: choose another one", l.Name)
		case a.When != "done" && a.When != "yes" && a.When != "no":
			return invalid("letter %s: choose when it is issued", l.Name)
		case p != nil && a.When != "done" && decisionField(p, a.Step) == "":
			return invalid("letter %s: nothing is decided in the step that issues it", l.Name)
		case a.Signer.Kind != "doer" && a.Signer.Kind != "role" && a.Signer.Kind != "person", a.Signer.Kind != "doer" && a.Signer.Value == "":
			return invalid("letter %s: choose who signs it", l.Name)
		}
	}
	return nil
}

// lettersOfSteps leaves out the times a letter goes out by itself that the
// steps do not know any more: the step was taken out, or decides nothing now.
// Else the stages could not be saved before the letter is changed, nor the
// letter before the stages.
func lettersOfSteps(ls []store.Letter, p *bpmn.Process) []store.Letter {
	ls = slices.Clone(ls)
	for i := range ls {
		ls[i].Auto = slices.DeleteFunc(slices.Clone(ls[i].Auto), func(a store.AutoIssue) bool {
			return p.Nodes[a.Step] == nil || a.When != "done" && decisionField(p, a.Step) == ""
		})
		if len(ls[i].Auto) == 0 {
			ls[i].Auto = nil
		}
	}
	return ls
}

func ofLetter(l store.Letter, step, when string) *store.AutoIssue {
	for i, a := range l.Auto {
		if a.Step == step && (a.When == "done" || a.When == when) {
			return &l.Auto[i]
		}
	}
	return nil
}

// autoLetters issues what belongs to the step that just ended. What went out
// when the same step ended before is replaced, or withdrawn when the decision
// is another one now.
func (s *Service) autoLetters(ctx context.Context, c *store.Case, p *bpmn.Process, w *store.Work) error {
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil {
		return err
	}
	if v.Model == nil || !slices.ContainsFunc(v.Model.Letters, func(l store.Letter) bool { return len(l.Auto) > 0 }) ||
		c.Status == "cancelled" || slices.ContainsFunc(c.Instance.Tokens, func(t *engine.Token) bool { return t.Node == w.Node }) {
		return nil
	}
	when := ""
	if yes, decided := c.Instance.Vars[decisionField(p, w.Node)].(bool); decided {
		when = map[bool]string{true: "yes", false: "no"}[yes]
	}
	for _, l := range v.Model.Letters {
		if a := ofLetter(l, w.Node, when); a != nil {
			err := s.issueAuto(ctx, c, v, l, *a, w)
			if errors.Is(err, ErrInvalid) {
				err = s.letterFailed(ctx, c, l, w, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
			}
			if err != nil {
				return err
			}
		} else if len(l.Auto) > 0 {
			if err := s.endAuto(ctx, c, l.Key, w.Node, "ผลการพิจารณาเปลี่ยนไปจากที่ออกหนังสือไว้"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) issueAuto(ctx context.Context, c *store.Case, v *store.Version, l store.Letter, a store.AutoIssue, w *store.Work) error {
	signer, err := s.signerOf(ctx, a.Signer, c, w)
	if err != nil {
		return err
	}
	if err := s.S.Lock(ctx, "letter "+c.ID); err != nil {
		return err
	}
	old, err := docs[Issued](ctx, s, "letter", c.ID+"/")
	if err != nil {
		return err
	}
	x, err := s.writeLetter(ctx, c, v, l, old, signer)
	if err != nil {
		return err
	}
	if err := s.endAuto(ctx, c, l.Key, w.Node, fmt.Sprintf("ออกฉบับใหม่แทนแล้ว เลขที่ %s", x.No)); err != nil {
		return err
	}
	x.Auto, x.Step = true, w.Node
	if err := s.keepLetter(ctx, c, x); err != nil {
		return err
	}
	return s.auditCase(ctx, SystemActor("letter"), "letter.issue", c, map[string]any{"no": x.No, "name": x.Name, "auto": true, "signer": signer, "node": w.Node, "stepName": w.Name})
}

// endAuto withdraws what a step issued by itself before.
func (s *Service) endAuto(ctx context.Context, c *store.Case, key, step, why string) error {
	all, err := docs[Issued](ctx, s, "letter", c.ID+"/")
	if err != nil {
		return err
	}
	for _, x := range all {
		if !x.Auto || x.Key != key || x.Step != step || x.Ended != nil {
			continue
		}
		now := s.Now()
		x.Ended, x.Why = &now, why
		if err := s.S.PutDoc(ctx, "letter", letterID(c.ID, x.ID), x); err != nil {
			return err
		}
		if err := s.auditCase(ctx, SystemActor("letter"), "letter.end", c, map[string]any{"no": x.No, "name": x.Name, "reason": why}); err != nil {
			return err
		}
	}
	return nil
}

// signerOf is the person in whose name the letter goes out.
func (s *Service) signerOf(ctx context.Context, x store.Signer, c *store.Case, w *store.Work) (string, error) {
	works := func(user string) bool {
		if user == "" || SystemID(user) || strings.HasPrefix(user, webPrefix) {
			return false
		}
		u, err := s.S.GetUser(ctx, user)
		return err == nil && u != nil && u.Works(s.Now())
	}
	switch x.Kind {
	case "person":
		if !works(x.Value) {
			return "", invalid("who signs it (%s) does not work here any more", s.nameOf(ctx, x.Value))
		}
		return x.Value, nil
	case "role":
		have, err := s.members(engine.WithApp(ctx, c.App), x.Value, nil)
		if err != nil {
			return "", err
		}
		// who finished the step signs what falls to their role, also in place of somebody on leave
		if contains(have, w.CompletedBy) || w.DelegatedFrom != "" && contains(have, w.DelegatedFrom) && works(w.CompletedBy) {
			return w.CompletedBy, nil
		}
		if len(have) == 0 {
			return "", invalid("nobody has the role that signs it (%s)", s.roleName(ctx, s.appRole(ctx, c.App, x.Value)))
		} else if len(have) > 1 {
			return "", invalid("%d people have the role that signs it (%s), and none of them finished the step", len(have), s.roleName(ctx, s.appRole(ctx, c.App, x.Value)))
		}
		return have[0], nil
	}
	if !works(w.CompletedBy) && !c.Test {
		return "", invalid("the step was not finished by a person who could sign it")
	}
	return w.CompletedBy, nil
}

func (s *Service) letterFailed(ctx context.Context, c *store.Case, l store.Letter, w *store.Work, why string) error {
	open, err := s.S.ListIncidents(ctx, store.IncidentOpen, c.ID)
	if err != nil {
		return err
	}
	for _, o := range open { // the step ended again: what it lacked before does not matter any more
		if o.Letter == l.Key && o.Node == w.Node {
			o.Message, o.Work = "letter "+l.Name+": "+why, w.ID
			return s.S.PutIncident(ctx, o)
		}
	}
	rec := &store.IncidentRec{ID: id.New(), CaseID: c.ID, CaseNumber: c.Number, ProcessKey: c.ProcessKey, Node: w.Node, NodeName: w.Name,
		Message: "letter " + l.Name + ": " + why, Letter: l.Key, Work: w.ID, Status: store.IncidentOpen, CreatedAt: s.Now()}
	if err := s.S.PutIncident(ctx, rec); err != nil {
		return err
	}
	Metrics.Incidents.Add(1)
	s.emit(ctx, c, "incident.raised", map[string]any{"incident": map[string]any{"id": rec.ID, "step": rec.Node, "name": rec.NodeName, "message": rec.Message}})
	c.Incidents++
	return s.S.PutCase(ctx, c)
}

// resolveLetter tries a letter again, or leaves it out.
func (s *Service) resolveLetter(ctx context.Context, by Actor, inc *store.IncidentRec, action, note string) error {
	if action != "retry" && action != "skip" {
		return invalid("a letter can be issued again or left out")
	}
	return s.tx(ctx, func(ctx context.Context) error {
		c, err := s.S.GetCase(ctx, inc.CaseID)
		if err != nil {
			return err
		}
		v, err := s.S.GetVersion(ctx, c.VersionID)
		if err != nil {
			return err
		}
		if err := s.audit(ctx, by, "incident."+action, "case", c.ID, map[string]any{"incident": inc.ID, "node": inc.Node, "letter": inc.Letter, "note": note}); err != nil {
			return err
		}
		res := "skipped"
		if action == "retry" {
			res = "retried"
			w, err := s.S.GetWork(ctx, inc.Work)
			if err != nil {
				return err
			}
			p, _, err := s.Process(ctx, c.VersionID)
			if err != nil {
				return err
			}
			when := ""
			if yes, decided := c.Instance.Vars[decisionField(p, w.Node)].(bool); decided {
				when = map[bool]string{true: "yes", false: "no"}[yes]
			}
			if v.Model != nil {
				for _, l := range v.Model.Letters {
					if a := ofLetter(l, inc.Node, when); a != nil && l.Key == inc.Letter {
						if err := s.issueAuto(ctx, c, v, l, *a, w); err != nil {
							return err
						}
					}
				}
			}
		}
		now := s.Now()
		inc.Status, inc.ResolvedAt, inc.ResolvedBy, inc.Resolution = store.IncidentResolved, &now, by.ID, res
		if err := s.S.PutIncident(ctx, inc); err != nil {
			return err
		}
		c.Incidents = max(0, c.Incidents-1)
		return s.S.PutCase(ctx, c)
	})
}

// checkSigners says before publishing when a role that signs has nobody, or
// several people of whom nobody would be chosen.
func (s *Service) checkSigners(ctx context.Context, v *store.Version, p *bpmn.Process, say func(level, code, node string, args ...string)) {
	if v.Model == nil {
		return
	}
	bs, _ := s.S.GetBindings(ctx, v.ID)
	for _, l := range v.Model.Letters {
		for _, a := range l.Auto {
			n := p.Nodes[a.Step]
			if n == nil || a.Signer.Kind != "role" {
				continue
			}
			role := n.Ext["role"]
			if i := slices.IndexFunc(bs, func(b store.Binding) bool { return b.NodeID == a.Step && b.Role != "" }); i >= 0 {
				role = bs[i].Role
			}
			if role == a.Signer.Value { // who does the step signs
				continue
			}
			if n := s.peopleIn(ctx, v.ProcessKey, a.Signer.Value); n != 1 {
				say("warning", "letter-signer", a.Step, "letter", l.Name, "role", s.roleName(ctx, a.Signer.Value), "people", fmt.Sprint(n))
			}
		}
	}
}
