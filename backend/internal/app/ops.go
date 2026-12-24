package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Counters exported on /metrics.
var Metrics struct {
	Steps, JobsDone, JobsRetried, JobsFailed, Incidents, Conflicts, TimersFired, MailSent, MailFailed, Archived atomic.Int64
}

type inTx struct{}

// tx runs fn in a transaction and transparently re-runs it when another
// writer changed the same case first (optimistic locking).
func (s *Service) tx(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx.Value(inTx{}) != nil {
		return fn(ctx) // the outer transaction starts again as a whole
	}
	var err error
	ctx = context.WithValue(ctx, inTx{}, true)
	for attempt := 0; attempt < 5; attempt++ {
		err = s.S.Tx(ctx, fn)
		if !errors.Is(err, store.ErrStale) {
			return err
		}
		Metrics.Conflicts.Add(1)
		time.Sleep(time.Duration(attempt*attempt*5) * time.Millisecond)
	}
	return conflict("case is busy, try again")
}

// applyOps persists jobs and incidents requested by the engine and drops
// jobs of tokens that no longer exist.
func (s *Service) applyOps(ctx context.Context, c *store.Case, p *bpmn.Process, fx *engine.Effects) error {
	in := c.Instance
	now := s.Now()
	for _, t := range fx.CancelTimers { // disarm also covers jobs of the token
		if err := s.S.DeleteJobsByToken(ctx, in.ID, t); err != nil {
			return err
		}
	}
	for _, j := range fx.NewJobs {
		max := 5
		if n := p.Nodes[j.Node]; n != nil {
			if r := s.connectorTries(ctx, c.VersionID, n.Ext["connector"]); r > 0 {
				max = r
			}
			fmt.Sscan(n.Ext["retries"], &max)
		}
		rec := &store.JobRec{ID: id.New(), Queue: jobQueue(p.Nodes[j.Node]), Trace: traceHeader(ctx), Job: j, CaseID: c.ID, Status: store.JobPending, MaxAttempts: max, NextRunAt: now, CreatedAt: now}
		if err := s.S.PutJob(ctx, rec); err != nil {
			return err
		}
	}
	for _, inc := range fx.Incidents {
		name := inc.Node
		if n := p.Nodes[inc.Node]; n != nil && n.Name != "" {
			name = n.Name
		}
		rec := &store.IncidentRec{ID: id.New(), CaseID: c.ID, CaseNumber: c.Number, ProcessKey: c.ProcessKey, TokenID: inc.TokenID,
			Node: inc.Node, NodeName: name, Message: inc.Message, Status: store.IncidentOpen, CreatedAt: now}
		if err := s.S.PutIncident(ctx, rec); err != nil {
			return err
		}
		c.Incidents++
		Metrics.Incidents.Add(1)
		s.emit(ctx, c, "incident.raised", map[string]any{"incident": map[string]any{"id": rec.ID, "step": rec.Node, "name": rec.NodeName, "message": rec.Message}})
	}
	return nil
}

// persist writes the case with optimistic locking, moves the engine history
// into the append-only event log, refreshes the subscription index and
// closes incidents whose token was moved or cancelled.
func (s *Service) persist(ctx context.Context, c *store.Case, p *bpmn.Process) error {
	in, from, over, last := c.Instance, c.Stage, false, lastBy(c.Instance.History)
	ended := "" // end event reached in this step, if any
	for _, h := range in.History {
		if n := p.Nodes[h.Node]; n != nil && n.Type == bpmn.EndEvent && h.Event == "enter" {
			ended = h.Node
		}
	}
	if len(in.History) > 0 {
		ev := make([]store.EventRec, 0, len(in.History))
		for _, h := range in.History {
			ev = append(ev, store.EventRec{CaseID: c.ID, At: h.At, Type: h.Event, Node: h.Node, Token: h.Token, By: h.By})
		}
		Metrics.Steps.Add(int64(len(ev)))
		if err := s.S.AppendEvents(ctx, ev); err != nil {
			return err
		}
		in.History = nil
	}
	s.trackStage(ctx, c, p, ended)
	if !c.Closed && (in.Status == engine.Completed || in.Status == engine.Cancelled) {
		c.Closed, over = true, true
		ev := "case.completed"
		if in.Status == engine.Cancelled {
			ev = "case.cancelled"
		}
		s.emit(ctx, c, ev, nil)
		if strings.HasPrefix(c.CreatedBy, webPrefix) {
			if !s.tellsRequester(ctx, c) {
				s.mailVisitor(ctx, c.CreatedBy, ev)
			}
		}
	}
	var open []*store.IncidentRec
	if c.Incidents > 0 {
		var err error
		if open, err = s.S.ListIncidents(ctx, store.IncidentOpen, c.ID); err != nil {
			return err
		}
		c.Incidents = 0
		for _, inc := range open {
			if stands(in, inc) {
				c.Incidents++
			}
		}
	}
	if err := s.noteLabels(ctx, c); err != nil {
		return err
	}
	if err := s.S.PutCase(ctx, c); err != nil {
		return err
	}
	subs := subscriptions(c, p)
	if len(subs) > 0 || c.Subscribed {
		if err := s.S.ReplaceSubscriptions(ctx, c.ID, subs); err != nil {
			return err
		}
	}
	c.Subscribed = len(subs) > 0
	for _, inc := range open {
		if !stands(in, inc) {
			now := s.Now()
			inc.Status, inc.ResolvedAt = store.IncidentResolved, &now
			if inc.Resolution == "" {
				inc.Resolution = "cleared"
				if in.Status == engine.Cancelled {
					inc.Resolution = "cancelled"
				}
			}
			if err := s.S.PutIncident(ctx, inc); err != nil {
				return err
			}
		}
	}
	s.tellMoved(ctx, c, p, from, over, last)
	return nil
}

// stands: the step still waits for somebody to help, or a letter is missing.
func stands(in *engine.Instance, inc *store.IncidentRec) bool {
	if inc.Letter != "" {
		return in.Status != engine.Cancelled
	}
	t := findToken(in, inc.TokenID)
	if inc.Timer != "" { // the step waits on, its time could not be kept
		return t != nil && in.Status == engine.Running
	}
	return t != nil && t.Wait == engine.WaitIncident
}

func findToken(in *engine.Instance, id string) *engine.Token {
	for _, t := range in.Tokens {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// subscriptions lists every message / signal the case currently waits for.
func subscriptions(c *store.Case, p *bpmn.Process) []store.Subscription {
	if c.Instance.Status != engine.Running {
		return nil
	}
	var out []store.Subscription
	add := func(tok, kind, name string) {
		if name != "" {
			out = append(out, store.Subscription{CaseID: c.ID, TokenID: tok, Kind: kind, Name: name})
		}
	}
	ref := func(n *bpmn.Node) (string, string) {
		switch n.Event {
		case bpmn.EvMessage:
			return "message", firstNonEmpty(n.MessageRef, n.Name)
		case bpmn.EvSignal:
			return "signal", firstNonEmpty(n.SignalRef, n.Name)
		}
		return "", ""
	}
	for _, t := range c.Instance.Tokens {
		switch t.Wait {
		case engine.WaitMessage:
			add(t.ID, "message", t.Message)
		case engine.WaitSignal:
			add(t.ID, "signal", t.Signal)
		case engine.WaitEventGW:
			for _, fid := range p.Nodes[t.Node].Outgoing {
				if k, n := ref(p.Nodes[p.Flows[fid].Target]); k != "" {
					add(t.ID, k, n)
				}
			}
		}
		if !t.MIInner {
			for _, b := range p.Boundaries(t.Node) {
				if k, n := ref(b); k != "" {
					add(t.ID, k, n)
				}
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- jobs

// RunJobs leases due jobs and executes them. External calls happen outside
// any database transaction; the result is applied to the case afterwards.
// Connectors receive the job id as idempotency key, so a job re-run after a
// crash can be de-duplicated by the remote system.
func (s *Service) RunJobs(ctx context.Context, worker string, limit int) (int, error) {
	return s.RunQueues(ctx, worker, nil, limit)
}

// RunQueues is RunJobs limited to some job queues (engine, integration), so
// each kind of worker can be deployed and scaled separately.
func (s *Service) RunQueues(ctx context.Context, worker string, queues []string, limit int) (int, error) {
	jobs, err := s.S.LeaseJobs(ctx, worker, queues, s.Now(), 2*time.Minute, limit)
	if err != nil {
		return 0, err
	}
	for i, j := range jobs {
		err := s.runJob(ctx, j)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return i, err
		}
		// the call was made, but the case could not go on with the answer: the
		// others are not to wait for it, nor the call to be made for ever
		if err := s.jobStopped(ctx, j, err); err != nil {
			return i, err
		}
	}
	return len(jobs), nil
}

// jobStopped makes an incident of a job whose answer the case could not take.
// When not even that works, the job waits longer each time.
func (s *Service) jobStopped(ctx context.Context, j *store.JobRec, why error) error {
	slog.ErrorContext(ctx, "job", "case", j.CaseID, "step", j.Node, "err", why)
	if !errors.Is(why, ErrConflict) { // somebody else was busy with the case: only later
		err := s.tx(ctx, func(ctx context.Context) error {
			c, err := s.S.GetCase(ctx, j.CaseID)
			if err != nil {
				return err
			}
			if c.Instance.Status != engine.Running {
				return s.S.DeleteJob(ctx, j.ID)
			}
			p, _, err := s.Process(ctx, c.VersionID)
			if err != nil {
				return err
			}
			fx, err := s.E.FailJob(ctx, p, c.Instance, j.TokenID, why)
			if errors.Is(err, engine.ErrNotWaiting) {
				return s.S.DeleteJob(ctx, j.ID)
			}
			if err != nil {
				return err
			}
			if err := s.S.DeleteJob(ctx, j.ID); err != nil {
				return err
			}
			Metrics.JobsFailed.Add(1)
			return s.apply(ctx, SystemActor("job"), c, p, fx)
		})
		if err == nil || ctx.Err() != nil {
			return err
		}
	}
	j.Attempts++
	j.Status, j.LastError, j.LeaseUntil = store.JobPending, why.Error(), nil
	j.NextRunAt = s.Now().Add(backoff(j.Attempts))
	return s.S.PutJob(ctx, j)
}

func (s *Service) runJob(ctx context.Context, j *store.JobRec) error {
	c, err := s.S.GetCase(ctx, j.CaseID)
	if err != nil {
		return s.S.DeleteJob(ctx, j.ID)
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return err
	}
	n := p.Nodes[j.Node]
	if n == nil {
		return s.S.DeleteJob(ctx, j.ID)
	}
	if j.Trace != "" { // continue the trace of the request that started this work
		parts := strings.Split(j.Trace, "-")
		if len(parts) == 4 {
			ctx = WithTrace(ctx, parts[1], j.Trace)
		}
	}
	jctx := WithIdempotencyKey(ctx, j.ID)
	var out map[string]any
	var handled bool
	var callErr error
	if fn := action(n.Ext["action"]); fn != nil {
		in := map[string]string{}
		for k, v := range n.Ext {
			in[k] = s.expand(ctx, v, j.Vars)
		}
		out, callErr = fn(jctx, s, c, in)
		handled = true
	} else {
		out, handled, callErr = s.studioJob(jctx, c.VersionID, n, j.Vars)
	}
	if handled {
		// decision table / studio connector
	} else if j.Kind == engine.JobRule {
		out, callErr = s.E.H.Rule(jctx, n, j.Vars)
	} else {
		out, callErr = s.E.H.Service(jctx, n, j.Vars)
	}
	var be *engine.BPMNError
	if callErr != nil && !errors.As(callErr, &be) && j.Attempts+1 < j.MaxAttempts {
		j.Attempts++
		j.Status, j.LastError, j.LeaseUntil = store.JobPending, callErr.Error(), nil
		j.NextRunAt = s.Now().Add(backoff(j.Attempts))
		Metrics.JobsRetried.Add(1)
		return s.S.PutJob(ctx, j)
	}
	err = s.tx(ctx, func(ctx context.Context) error {
		c, err := s.S.GetCase(ctx, j.CaseID)
		if err != nil {
			return err
		}
		if c.Instance.Status != engine.Running {
			return s.S.DeleteJob(ctx, j.ID)
		}
		var fx *engine.Effects
		if callErr == nil {
			fx, err = s.E.CompleteJob(ctx, p, c.Instance, j.TokenID, out)
			Metrics.JobsDone.Add(1)
		} else {
			if be != nil {
				fx, err = s.E.FailJob(ctx, p, c.Instance, j.TokenID, be)
			} else {
				fx, err = s.E.FailJob(ctx, p, c.Instance, j.TokenID, fmt.Errorf("%w (after %d attempts)", callErr, j.Attempts+1))
			}
			Metrics.JobsFailed.Add(1)
		}
		if errors.Is(err, engine.ErrNotWaiting) { // token moved on meanwhile
			return s.S.DeleteJob(ctx, j.ID)
		}
		if err != nil {
			return err
		}
		if err := s.S.DeleteJob(ctx, j.ID); err != nil {
			return err
		}
		return s.apply(ctx, SystemActor("job"), c, p, fx)
	})
	return err
}

// jobQueue routes a job: decision tables run in-process (engine queue);
// everything that calls another system goes to the integration queue.
func jobQueue(n *bpmn.Node) string {
	if n != nil && n.Ext["decision"] != "" {
		return store.QueueEngine
	}
	return store.QueueIntegration
}

func backoff(attempt int) time.Duration {
	d := time.Duration(math.Pow(2, float64(attempt))) * time.Second
	if d > 10*time.Minute {
		d = 10 * time.Minute
	}
	return d
}

type idemKey struct{}

func WithIdempotencyKey(ctx context.Context, k string) context.Context {
	return context.WithValue(ctx, idemKey{}, k)
}

func IdempotencyKey(ctx context.Context) string { s, _ := ctx.Value(idemKey{}).(string); return s }

// ---------------------------------------------------------------- incidents

// ResolveIncident lets an operator fix a stuck step: retry it (optionally
// with corrected variables), move the token to another step, or cancel the case.
func (s *Service) ResolveIncident(ctx context.Context, by Actor, incidentID, action, toNode string, vars map[string]any, note string) (*store.IncidentRec, error) {
	if !by.Has(RoleSupervisor) && !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	inc, err := s.S.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	if inc.Status != store.IncidentOpen {
		return nil, conflict("incident is already %s", inc.Status)
	}
	if inc.Letter != "" && action != "cancel" {
		if err := s.resolveLetter(ctx, by, inc, action, note); err != nil {
			return nil, err
		}
		return s.S.GetIncident(ctx, incidentID)
	}
	_, err = s.withCase(ctx, inc.CaseID, func(ctx context.Context, c *store.Case, p *bpmn.Process) (*engine.Effects, error) {
		if err := s.keepPlaces(ctx, c, vars); err != nil {
			return nil, err
		}
		for k, v := range vars {
			c.Instance.Vars[k] = v
		}
		if err := s.audit(ctx, by, "incident."+action, "case", c.ID, map[string]any{"incident": inc.ID, "node": inc.Node, "to": toNode, "vars": vars, "note": note}); err != nil {
			return nil, err
		}
		mark := func(res string) {
			now := s.Now()
			inc.Status, inc.ResolvedAt, inc.ResolvedBy, inc.Resolution = store.IncidentResolved, &now, by.ID, res
			_ = s.S.PutIncident(ctx, inc)
		}
		switch action {
		case "retry":
			mark("retried")
			if inc.Timer != "" {
				return &engine.Effects{}, s.timerAgain(ctx, inc)
			}
			return s.E.Retry(ctx, p, c.Instance, inc.TokenID, by.ID)
		case "move":
			mark("moved")
			return s.E.MoveToken(ctx, p, c.Instance, inc.TokenID, toNode, by.ID)
		case "cancel":
			mark("cancelled")
			return s.E.Cancel(ctx, p, c.Instance, by.ID), nil
		}
		return nil, invalid("unknown action %q", action)
	}, by)
	if err != nil {
		return nil, err
	}
	return s.S.GetIncident(ctx, incidentID)
}

// RetryAll retries every open incident (e.g. after a remote system recovered).
func (s *Service) RetryAll(ctx context.Context, by Actor) (int, error) {
	open, err := s.S.ListIncidents(ctx, store.IncidentOpen, "")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, inc := range open {
		if _, err := s.ResolveIncident(ctx, by, inc.ID, "retry", "", nil, "bulk retry"); err == nil {
			n++
		}
	}
	return n, nil
}
