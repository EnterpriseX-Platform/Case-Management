package app

// Work that went to a person by mistake. Until this was put right, the step
// after one that had been opened again for somebody ("send back") went to that
// person too, by name, whoever was responsible for it. Cases that stand there
// come right the next time they are saved, when that person tries to do the
// step or to give it back, and once by themselves after the update.

import (
	"context"
	"errors"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const leftoverWhy = "ส่งงานไปยังผู้รับผิดชอบขั้นตอนนี้ เพราะก่อนหน้านี้ไปถึงผู้ที่เคยส่งเรื่องกลับแก้ไข"

// straighten lets the steps begin anew that only wait for somebody because an
// earlier step was opened again for them. What a supervisor gave stays.
func (s *Service) straighten(ctx context.Context, c *store.Case, p *bpmn.Process) (*engine.Effects, error) {
	var fx *engine.Effects
	if c.Instance == nil || c.Instance.Status != engine.Running {
		return nil, nil
	}
	for _, t := range append([]*engine.Token(nil), c.Instance.Tokens...) {
		if !t.Leftover() {
			continue
		}
		wrong, err := s.leftOver(ctx, c, t)
		if err != nil {
			return nil, err
		}
		if !wrong {
			t.Given = true // looked at: it is theirs
			continue
		}
		by := SystemActor("mend")
		if err := s.audit(ctx, by, "case.move", "case", c.ID, map[string]any{"token": t.ID, "to": t.Node, "reason": leftoverWhy}); err != nil {
			return nil, err
		}
		x, err := s.E.MoveToken(ctx, p, c.Instance, t.ID, t.Node, by.ID)
		if err != nil {
			return nil, err
		}
		fx = fx.Then(x)
	}
	return fx, nil
}

// leftOver: the token came here from another step, so its person was named
// for that one, and nobody has given the work to somebody since.
func (s *Service) leftOver(ctx context.Context, c *store.Case, t *engine.Token) (bool, error) {
	came := false
	for _, h := range c.Instance.History {
		came = came || h.Token == t.ID && h.Node != t.Node
	}
	if !came {
		es, err := s.S.ListEvents(ctx, c.ID, 5000)
		if err != nil {
			return false, err
		}
		for _, e := range es {
			came = came || e.Token == t.ID && e.Node != t.Node
		}
	}
	if !came {
		return false, nil
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		return false, err
	}
	for _, w := range steps(ws) {
		if w.TokenID != t.ID {
			continue
		}
		if w.Assignee != t.Person && w.DelegatedFrom != t.Person {
			return false, nil
		}
		as, err := s.S.ListAudit(ctx, c.ID, 5000)
		if err != nil {
			return false, err
		}
		for _, a := range as {
			if a.Action == "work.reassign" && a.Data["work"] == w.ID {
				return false, nil
			}
		}
	}
	return true, nil
}

// comesRight puts a case right before somebody touches work that is not
// theirs, and says whether that was so.
func (s *Service) comesRight(ctx context.Context, w *store.Work) (bool, error) {
	if !w.Fixed || w.Extra != nil || w.Test || w.Status == store.WorkDone || w.Status == store.WorkCancelled {
		return false, nil
	}
	c, err := s.S.GetCase(ctx, w.CaseID)
	if err != nil || c.Instance == nil {
		return false, err
	}
	if t := findToken(c.Instance, w.TokenID); t == nil || !t.Leftover() {
		return false, nil
	}
	if _, err := s.saveAgain(ctx, w.CaseID); err != nil {
		return false, err
	}
	now, err := s.S.GetWork(ctx, w.ID)
	return err == nil && now.Status == store.WorkCancelled, err
}

func (s *Service) saveAgain(ctx context.Context, caseID string) (*store.Case, error) {
	return s.withCase(ctx, caseID, func(context.Context, *store.Case, *bpmn.Process) (*engine.Effects, error) { return nil, nil }, SystemActor("mend"))
}

// mendLeftovers looks once at every piece of open work that is for one person.
func (s *Service) mendLeftovers(ctx context.Context) (int, error) {
	var done bool
	if err := s.S.GetDoc(ctx, "mended", "leftover-person", &done); err == nil && done {
		return 0, nil
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return 0, err
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, w := range ws {
		if _, vote := w.Input["member"]; vote {
			continue
		}
		if ok, err := s.comesRight(ctx, w); err != nil {
			return n, err
		} else if ok {
			n++
		}
	}
	return n, s.S.PutDoc(ctx, "mended", "leftover-person", true)
}
