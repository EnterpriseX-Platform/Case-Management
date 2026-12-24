package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"runtime/debug"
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
		err = func() (err error) {
			defer broke(ctx, &err)
			return s.S.Tx(ctx, fn)
		}()
		if !errors.Is(err, store.ErrStale) {
			return err
		}
		Metrics.Conflicts.Add(1)
		time.Sleep(time.Duration(attempt*attempt*5) * time.Millisecond)
	}
	return conflict("case is busy, try again")
}

// broke makes an error of a fault in the program. What was begun is undone, and
// it is tried again or told like any other failure: one broken case must not
// stop the process, which would stop again at the same case when it is started.
func broke(ctx context.Context, err *error) {
	if x := recover(); x != nil {
		slog.ErrorContext(ctx, "panic", "err", x, "stack", string(debug.Stack()))
		*err = fmt.Errorf("the server failed at this: %v", x)
	}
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
		if findToken(in, j.TokenID) == nil {
			continue
		}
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
	if in.Status != engine.Running {
		if err := s.endExtras(ctx, c); err != nil {
			return err
		}
	}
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
	var settled []*store.IncidentRec
	if c.Incidents > 0 {
		open, err := s.S.ListIncidents(ctx, store.IncidentOpen, c.ID)
		if err != nil {
			return err
		}
		var timers map[string]*engine.Timer
		for _, inc := range open {
			if inc.Timer == "" || timers != nil {
				continue
			}
			ts, err := s.S.ListTimers(ctx, c.ID)
			if err != nil {
				return err
			}
			timers = map[string]*engine.Timer{}
			for _, tm := range ts {
				if tm.Unset != "" && in.Status == engine.Running { // perhaps the day is filled in by now
					if _, err := s.setClock(ctx, c, p, tm); err != nil {
						return err
					}
				}
				timers[tm.ID] = tm
			}
		}
		c.Incidents = 0
		for _, inc := range open {
			if !stands(in, inc, timers) {
				settled = append(settled, inc)
				continue
			}
			c.Incidents++
		}
	}
	if err := s.noteLabels(ctx, c); err != nil {
		return err
	}
	subs, had := subscriptions(c, p), c.Subscribed
	c.Subscribed = len(subs) > 0
	if err := s.S.PutCase(ctx, c); err != nil {
		return err
	}
	if len(subs) > 0 || had || over {
		if err := s.S.ReplaceSubscriptions(ctx, c.ID, subs); err != nil {
			return err
		}
	}
	for _, inc := range settled {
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
	s.tellMoved(ctx, c, p, from, over, last)
	return nil
}

// stands: the step still waits for somebody to help, or a letter is missing.
// timers are those the case still has.
func stands(in *engine.Instance, inc *store.IncidentRec, timers map[string]*engine.Timer) bool {
	if inc.Letter != "" {
		return in.Status != engine.Cancelled
	}
	t := findToken(in, inc.TokenID)
	if inc.Timer != "" { // the step waits on, its time could not be kept
		tm := timers[inc.Timer]
		return tm != nil && (tm.Unset != "" || tm.Tries > 0) && in.Status == engine.Running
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
	if rest, err := s.resting(ctx); rest {
		return 0, err
	}
	var failed error
	began := time.Now()
	for i := range limit {
		if time.Since(began) > queueTurn {
			return i, failed // others wait for their turn
		}
		// one at a time: the calls before it would use up the lease of the next
		jobs, err := s.S.LeaseJobs(ctx, worker, queues, s.Now(), jobLease, 1)
		if err != nil {
			return i, err
		}
		if len(jobs) == 0 {
			return i, failed
		}
		j := jobs[0]
		err = s.runJob(ctx, j)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return i, err
		}
		// the call was made, but the case could not go on with the answer: the
		// others are not to wait for it
		if err := s.jobStopped(ctx, j, err); err != nil {
			failed = err
		}
	}
	return limit, failed
}

// queueTurn is how long one organisation may keep a worker while others wait.
var queueTurn = 10 * time.Second

// jobLease is longer than any call may take.
const jobLease = 2 * time.Minute

// ours: the job is still there and nobody else has taken it since, so what
// this worker found out about it counts.
func (s *Service) ours(ctx context.Context, j *store.JobRec) (bool, error) {
	x, err := s.S.GetJob(ctx, j.ID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return x.LeasedBy == j.LeasedBy && x.LeaseUntil != nil && j.LeaseUntil != nil && x.LeaseUntil.Equal(*j.LeaseUntil), nil
}

// jobTries is how often a case is asked to go on with an answer before
// somebody is told.
const jobTries = 5

// jobDeaths is how often a step may take its worker along, by an answer too
// large to hold for example, before nobody tries it again by themselves: every
// other organisation waits while the server starts anew.
const jobDeaths = 3

// jobStopped keeps a job whose answer the case could not take for another
// time; when that does not help it is an incident.
func (s *Service) jobStopped(ctx context.Context, j *store.JobRec, why error) error {
	slog.ErrorContext(ctx, "job", "case", j.CaseID, "step", j.Node, "err", why)
	wait := 0
	if errors.Is(why, ErrConflict) && j.Busy < busyTries {
		j.Busy++
		wait = min(j.Busy, 5)
	} else {
		j.Stops++
		wait = j.Stops
	}
	if j.Stops >= jobTries {
		err := s.tx(ctx, func(ctx context.Context) error {
			c, p, err := s.jobCase(ctx, j)
			if err != nil || c == nil {
				return err
			}
			fx, err := s.giveUp(ctx, c, p, j, why)
			if err != nil {
				return err
			}
			if err := s.S.DeleteJob(ctx, j.ID); err != nil {
				return err
			}
			return s.apply(ctx, SystemActor("job"), c, p, fx)
		})
		if err == nil {
			Metrics.JobsFailed.Add(1)
		}
		if err == nil || ctx.Err() != nil {
			return err
		}
	}
	return s.jobLater(ctx, j, why, wait)
}

// jobLater puts a job back, unless its step is gone.
func (s *Service) jobLater(ctx context.Context, j *store.JobRec, why error, wait int) error {
	return s.tx(ctx, func(ctx context.Context) error {
		if ok, err := s.ours(ctx, j); err != nil || !ok {
			return err
		}
		x := *j // the lease is still needed when this is done over
		x.Status, x.LastError, x.LeaseUntil, x.Taken = store.JobPending, why.Error(), nil, 0
		x.NextRunAt = s.Now().Add(backoff(wait))
		return s.S.PutJob(ctx, &x)
	})
}

// giveUp parks the step for somebody to look at. The other side may have done
// its part all the same, so the next call is made under the same key: only
// after a plain no it is a new one, for the data is corrected then.
func (s *Service) giveUp(ctx context.Context, c *store.Case, p *bpmn.Process, j *store.JobRec, why error) (*engine.Effects, error) {
	if t := findToken(c.Instance, j.TokenID); t != nil {
		t.Key = jobKey(j)
		var no *engine.Turned
		if errors.As(why, &no) && !j.Answered {
			t.Key = j.Key
		}
	}
	return s.E.FailJob(ctx, p, c.Instance, j.TokenID, why)
}

// jobCase is the case a job belongs to; nil when nobody waits for the job any
// more, and then the job is taken away.
func (s *Service) jobCase(ctx context.Context, j *store.JobRec) (*store.Case, *bpmn.Process, error) {
	if ok, err := s.ours(ctx, j); err != nil || !ok {
		return nil, nil, err
	}
	c, err := s.S.GetCase(ctx, j.CaseID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, s.S.DeleteJob(ctx, j.ID)
	}
	if err != nil {
		return nil, nil, err
	}
	t := findToken(c.Instance, j.TokenID)
	if c.Instance.Status != engine.Running || t == nil || t.Wait != engine.WaitJob || t.Node != j.Node {
		return nil, nil, s.S.DeleteJob(ctx, j.ID)
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil, nil, err
	}
	if p.Nodes[j.Node] == nil {
		return nil, nil, s.S.DeleteJob(ctx, j.ID)
	}
	return c, p, nil
}

// jobKey is what the other side knows the call by, however often it is made.
func jobKey(j *store.JobRec) string { return firstNonEmpty(j.Key, j.ID) }

func (s *Service) runJob(ctx context.Context, j *store.JobRec) (err error) {
	defer broke(ctx, &err)
	c, p, err := s.jobCase(ctx, j)
	if err != nil || c == nil {
		return err
	}
	if j.Trace != "" { // continue the trace of the request that started this work
		parts := strings.Split(j.Trace, "-")
		if len(parts) == 4 {
			ctx = WithTrace(ctx, parts[1], j.Trace)
		}
	}
	out, callErr := j.Answer, error(nil)
	fatal := j.Taken >= jobDeaths
	switch {
	case fatal:
		callErr = fmt.Errorf("the server stopped %d times while it was at this step", j.Taken)
	case j.Refused != nil:
		callErr = j.Refused
	case !j.Answered:
		out, callErr = s.call(WithIdempotencyKey(ctx, jobKey(j)), c, p.Nodes[j.Node], j)
	}
	var be *engine.BPMNError
	if callErr != nil && !errors.As(callErr, &be) && !fatal && j.Attempts+1 < j.MaxAttempts {
		j.Attempts++
		Metrics.JobsRetried.Add(1)
		return s.jobLater(ctx, j, callErr, j.Attempts)
	}
	if callErr == nil || be != nil {
		j.Answered, j.Answer, j.Refused = true, out, be
	}
	err = s.tx(ctx, func(ctx context.Context) error {
		c, p, err := s.jobCase(ctx, j)
		if err != nil || c == nil {
			return err
		}
		var fx *engine.Effects
		switch {
		case callErr == nil:
			fx, err = s.E.CompleteJob(ctx, p, c.Instance, j.TokenID, maps.Clone(out))
		case be != nil:
			fx, err = s.E.FailJob(ctx, p, c.Instance, j.TokenID, be)
		case fatal:
			fx, err = s.giveUp(ctx, c, p, j, callErr)
		default:
			fx, err = s.giveUp(ctx, c, p, j, fmt.Errorf("%w (after %d attempts)", callErr, j.Attempts+1))
		}
		if err != nil {
			return err
		}
		if err := s.S.DeleteJob(ctx, j.ID); err != nil {
			return err
		}
		return s.apply(ctx, SystemActor("job"), c, p, fx)
	})
	if err == nil {
		if callErr == nil {
			Metrics.JobsDone.Add(1)
		} else {
			Metrics.JobsFailed.Add(1)
		}
	}
	return err
}

// call does what an automatic step says.
func (s *Service) call(ctx context.Context, c *store.Case, n *bpmn.Node, j *store.JobRec) (map[string]any, error) {
	if fn := action(n.Ext["action"]); fn != nil {
		in := map[string]string{}
		for k, v := range n.Ext {
			in[k] = s.expand(ctx, v, j.Vars)
		}
		return fn(ctx, s, c, in)
	}
	if out, handled, err := s.studioJob(ctx, c.VersionID, n, j.Vars); handled {
		return out, err // decision table / studio connector
	}
	if j.Kind == engine.JobRule {
		return s.E.H.Rule(ctx, n, j.Vars)
	}
	return s.E.H.Service(ctx, n, j.Vars)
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
		// as it is beside this case: somebody else may have settled it since, and
		// the step may wait again for another reason
		inc, err := s.S.GetIncident(ctx, incidentID)
		if err != nil {
			return nil, err
		}
		if inc.Status != store.IncidentOpen {
			return nil, conflict("incident is already %s", inc.Status)
		}
		if err := s.keepPlaces(ctx, c, vars); err != nil {
			return nil, err
		}
		for k, v := range vars {
			c.Instance.Vars[k] = v
		}
		if err := s.audit(ctx, by, "incident."+action, "case", c.ID, map[string]any{"incident": inc.ID, "node": inc.Node, "to": toNode, "vars": vars, "note": note}); err != nil {
			return nil, err
		}
		mark := func(res string) error {
			now := s.Now()
			inc.Status, inc.ResolvedAt, inc.ResolvedBy, inc.Resolution = store.IncidentResolved, &now, by.ID, res
			return s.S.PutIncident(ctx, inc)
		}
		switch action {
		case "retry":
			if inc.Timer != "" {
				if err := s.timerAgain(ctx, c, p, inc); err != nil {
					return nil, err
				}
				return &engine.Effects{}, mark("retried")
			}
			if err := mark("retried"); err != nil {
				return nil, err
			}
			return s.E.Retry(ctx, p, c.Instance, inc.TokenID, by.ID)
		case "move":
			if inc.Timer != "" { // its step may be done long ago
				if tm, err := s.timer(ctx, c.ID, inc.Timer); err != nil {
					return nil, err
				} else if tm == nil {
					return nil, conflict("the step this was about is done")
				}
			}
			if err := mark("moved"); err != nil {
				return nil, err
			}
			return s.moveTo(ctx, p, c, inc.TokenID, toNode, by)
		case "cancel":
			if err := cancellable(c); err != nil {
				return nil, err
			}
			if err := mark("cancelled"); err != nil {
				return nil, err
			}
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
