package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// timerTries is how often a timer is tried before somebody is told. It is
// tried on after that, every ten minutes.
const timerTries = 5

// busyTries is how often "somebody else was changing the case" is believed
// before it counts as a failure like any other.
const busyTries = 20

// timerRest is how long a deadline that is past already waits when a deadline
// led to it: a case that goes round and round does not keep everybody busy.
const timerRest = time.Minute

// RunTimers fires the timers that are due now, each in a transaction of its
// own: one that cannot be done never holds up the others. Those that come due
// by what they lead to are for the next round. Called periodically by the
// scheduler.
func (s *Service) RunTimers(ctx context.Context) (int, error) {
	due, err := s.S.DueTimers(ctx, s.Now(), 100)
	if err != nil {
		return 0, err
	}
	fired := 0
	var failed error
	for _, x := range due {
		if ctx.Err() != nil {
			return fired, ctx.Err()
		}
		var tm *engine.Timer
		err := s.tx(ctx, func(ctx context.Context) (err error) {
			// a reminder leaves its step where it is, so the case alone does not
			// tell a second scheduler that it was sent
			if err := s.S.Lock(ctx, "timer:"+x.ID); err != nil {
				tm = nil
				return err
			}
			// The case first: whoever takes the timer away after this has changed
			// the case, which cannot be saved here then, and this is done again.
			tm = nil
			c, err := s.S.GetCase(ctx, x.InstanceID)
			if errors.Is(err, store.ErrNotFound) {
				c = nil
			} else if err != nil {
				return err
			}
			if tm, err = s.timer(ctx, x.InstanceID, x.ID); err != nil || tm == nil || tm.DueAt.After(s.Now()) {
				tm = nil // done, taken away or put off meanwhile
				return err
			}
			return s.fireTimer(ctx, c, tm)
		})
		switch {
		case err == nil && tm != nil:
			fired++
			Metrics.TimersFired.Add(1)
		case err != nil && ctx.Err() != nil:
			return fired, err
		case err != nil:
			if err := s.timerLater(ctx, *x, err); err != nil {
				failed = err
			}
		}
	}
	return fired, failed
}

// timer is a timer of a case as it is now, nil when it is gone.
func (s *Service) timer(ctx context.Context, caseID, id string) (*engine.Timer, error) {
	ts, err := s.S.ListTimers(ctx, caseID)
	if err != nil {
		return nil, err
	}
	for _, tm := range ts {
		if tm.ID == id {
			return tm, nil
		}
	}
	return nil, nil
}

// fireTimer does what a timer of case c is for; nil is a case that is gone.
func (s *Service) fireTimer(ctx context.Context, c *store.Case, tm *engine.Timer) error {
	if err := s.S.DeleteTimer(ctx, tm.ID); err != nil {
		return err
	}
	if c == nil || c.Instance.Status != engine.Running {
		return nil
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return err
	}
	fx, err := s.E.FireTimer(ctx, p, c.Instance, *tm)
	if err != nil {
		return err
	}
	return s.apply(ctx, SystemActor("timer"), c, p, fx)
}

// timerLater keeps a timer that could not be done for another time.
func (s *Service) timerLater(ctx context.Context, was engine.Timer, why error) error {
	slog.ErrorContext(ctx, "timer", "case", was.InstanceID, "step", was.Node, "err", why)
	return s.tx(ctx, func(ctx context.Context) error {
		tm, err := s.timer(ctx, was.InstanceID, was.ID)
		if err != nil || tm == nil || tm.Tries != was.Tries || !tm.DueAt.Equal(was.DueAt) {
			return err // gone, or somebody asked for it again meanwhile
		}
		if errors.Is(why, ErrConflict) && tm.Busy < busyTries {
			tm.Busy++
			tm.DueAt = s.Now().Add(backoff(min(tm.Busy, 5)))
			return s.S.PutTimer(ctx, tm)
		}
		tm.Tries++
		tm.DueAt = s.Now().Add(backoff(tm.Tries))
		if err := s.S.PutTimer(ctx, tm); err != nil || tm.Tries < timerTries {
			return err
		}
		open, err := s.S.ListIncidents(ctx, store.IncidentOpen, tm.InstanceID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(open, func(i *store.IncidentRec) bool { return i.Timer == tm.ID }) {
			return nil
		}
		c, err := s.S.GetCase(ctx, tm.InstanceID)
		if err != nil {
			return err
		}
		name := tm.Node
		if p, _, err := s.Process(ctx, c.VersionID); err == nil && p.Nodes[tm.Node] != nil {
			name = firstNonEmpty(p.Nodes[tm.Node].Name, tm.Node)
			if a := p.Nodes[p.Nodes[tm.Node].AttachedTo]; a != nil && p.Nodes[tm.Node].Name == "" {
				name = firstNonEmpty(a.Name, name)
			}
		}
		rec := &store.IncidentRec{ID: id.New(), CaseID: c.ID, CaseNumber: c.Number, ProcessKey: c.ProcessKey, TokenID: tm.TokenID,
			Node: tm.Node, NodeName: name, Message: why.Error(), Timer: tm.ID, Status: store.IncidentOpen, CreatedAt: s.Now()}
		if err := s.S.PutIncident(ctx, rec); err != nil {
			return err
		}
		c.Incidents++
		Metrics.Incidents.Add(1)
		s.emit(ctx, c, "incident.raised", map[string]any{"incident": map[string]any{"id": rec.ID, "step": rec.Node, "name": rec.NodeName, "message": rec.Message}})
		return s.S.PutCase(ctx, c)
	})
}

// timerAgain: somebody put right what was wrong and does not want to wait.
func (s *Service) timerAgain(ctx context.Context, inc *store.IncidentRec) error {
	tm, err := s.timer(ctx, inc.CaseID, inc.Timer)
	if err != nil || tm == nil {
		return err // gone: the step was done meanwhile
	}
	tm.DueAt, tm.Tries, tm.Busy = s.Now().Add(-time.Second), 0, 0
	return s.S.PutTimer(ctx, tm)
}
