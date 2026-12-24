package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// timerTries is how often a timer is tried before somebody is told. It is
// tried on after that, every ten minutes.
const timerTries = 5

// RunTimers fires due timers, each in a transaction of its own: one that
// cannot be done never holds up the others. Called periodically by the
// scheduler.
func (s *Service) RunTimers(ctx context.Context) (int, error) {
	fired := 0
	for ctx.Err() == nil {
		var tm *engine.Timer
		err := s.tx(ctx, func(ctx context.Context) error {
			tm = nil
			ts, err := s.S.DueTimers(ctx, s.Now(), 1)
			if err != nil || len(ts) == 0 {
				return err
			}
			tm = ts[0]
			return s.fireTimer(ctx, tm)
		})
		switch {
		case tm == nil:
			return fired, err
		case err == nil:
			fired++
			Metrics.TimersFired.Add(1)
		case ctx.Err() != nil:
			return fired, err
		default:
			if err := s.timerLater(ctx, *tm, err); err != nil {
				return fired, err
			}
		}
	}
	return fired, ctx.Err()
}

func (s *Service) fireTimer(ctx context.Context, tm *engine.Timer) error {
	if err := s.S.DeleteTimer(ctx, tm.ID); err != nil {
		return err
	}
	c, err := s.S.GetCase(ctx, tm.InstanceID)
	if errors.Is(err, store.ErrNotFound) || err == nil && c.Instance.Status != engine.Running {
		return nil
	}
	if err != nil {
		return err
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return err
	}
	fx, err := s.E.FireTimer(ctx, p, c.Instance, *tm)
	if err != nil {
		return err
	}
	if tm.Tries >= timerTries { // somebody was told; it works again
		if err := s.closeTimer(ctx, c, tm.ID); err != nil {
			return err
		}
	}
	return s.apply(ctx, SystemActor("timer"), c, p, fx)
}

// timerLater keeps a timer that could not be done for another time.
func (s *Service) timerLater(ctx context.Context, tm engine.Timer, why error) error {
	slog.ErrorContext(ctx, "timer", "case", tm.InstanceID, "step", tm.Node, "err", why)
	return s.tx(ctx, func(ctx context.Context) error {
		tm := tm
		tm.DueAt = s.Now().Add(backoff(tm.Tries + 1))
		if !errors.Is(why, ErrConflict) { // else somebody was busy with the case
			tm.Tries++
		}
		if err := s.S.PutTimer(ctx, &tm); err != nil {
			return err
		}
		if tm.Tries != timerTries || errors.Is(why, ErrConflict) {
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

// closeTimer: what the timer leads to could be done after all.
func (s *Service) closeTimer(ctx context.Context, c *store.Case, timer string) error {
	open, err := s.S.ListIncidents(ctx, store.IncidentOpen, c.ID)
	if err != nil {
		return err
	}
	for _, inc := range open {
		if inc.Timer != timer {
			continue
		}
		now := s.Now()
		inc.Status, inc.ResolvedAt, inc.Resolution = store.IncidentResolved, &now, "cleared"
		if err := s.S.PutIncident(ctx, inc); err != nil {
			return err
		}
	}
	return nil
}

// timerAgain: somebody put right what was wrong and does not want to wait.
func (s *Service) timerAgain(ctx context.Context, inc *store.IncidentRec) error {
	ts, err := s.S.ListTimers(ctx, inc.CaseID)
	if err != nil {
		return err
	}
	for _, tm := range ts {
		if tm.ID == inc.Timer {
			tm.DueAt, tm.Tries = s.Now().Add(-time.Second), 0
			return s.S.PutTimer(ctx, tm)
		}
	}
	return nil // it is gone: the step was done meanwhile
}
