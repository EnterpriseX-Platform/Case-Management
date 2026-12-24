package app

// The loop behind the rules of the clock (clock.go). Each moment is noted
// before its cases are opened, and each case is written together with the note
// that it was: with several servers, or after a crash, nothing is opened twice
// and nothing is forgotten.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	clockActor = systemPrefix + "clock"
	clockBatch = 200 // cases tried in one round of the loop
	clockKept  = 400 // days
)

// clockWaits are the times between the tries to open a case; then it failed.
var clockWaits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

// nextTry is when to try again after so many tries; nil: not any more.
func nextTry(tries int, now time.Time) *time.Time {
	if tries > len(clockWaits) {
		return nil
	}
	t := now.Add(clockWaits[tries-1])
	return &t
}

// refused: the call was turned down in words, and nothing went wrong.
func refused(err error) bool {
	return errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) || errors.Is(err, ErrForbidden) || isNotFound(err)
}

// clockWhy is an error for who looks after the rules.
func clockWhy(err error) string {
	r := []rune(strings.TrimPrefix(why(err), ErrConflict.Error()+": "))
	return string(r[:min(len(r), 500)])
}

// clockCal is the calendar of the office on its own clock.
func (s *Service) clockCal(ctx context.Context) businessCal {
	b := s.calendar(ctx)
	b.loc = s.localZone(ctx)
	return b
}

// clockState is where a rule stands.
func (s *Service) clockState(ctx context.Context, key string) (*ClockState, error) {
	st := &ClockState{}
	if err := s.S.GetDoc(ctx, clockStateKind, key, st); err != nil && !isNotFound(err) {
		return nil, err
	}
	return st, nil
}

// clockNote changes where a rule stands. Its lock is always the last one taken.
func (s *Service) clockNote(ctx context.Context, process, rule string, change func(st *ClockState)) error {
	key := process + "/" + rule
	if err := s.S.Lock(ctx, "clock "+key); err != nil {
		return err
	}
	st, err := s.clockState(ctx, key)
	if err != nil {
		return err
	}
	change(st)
	return s.S.PutDoc(ctx, clockStateKind, key, st)
}

// RunClock opens the cases whose time has come. It says how many it tried.
func (s *Service) RunClock(ctx context.Context) (int, error) {
	if rest, err := s.resting(ctx); rest {
		return 0, err
	}
	plans, err := docs[ClockPlan](ctx, s, clockKind, "")
	if err != nil {
		return 0, err
	}
	room := clockBatch
	var failed error
	for _, p := range plans {
		for i := range p.Rules {
			if err := s.runRule(ctx, p.Process, &p.Rules[i], &room); err != nil {
				failed = errors.Join(failed, fmt.Errorf("rule %s of %s: %w", p.Rules[i].ID, p.Process, err))
			}
		}
	}
	return clockBatch - room, failed
}

// RunClockRetention forgets what the clock did long ago.
func (s *Service) RunClockRetention(ctx context.Context) error {
	var failed error
	for _, k := range []string{clockMomentKind, clockRunKind, clockFailKind} {
		failed = errors.Join(failed, s.S.DropDocsBefore(ctx, k, s.Now().AddDate(0, 0, -clockKept)))
	}
	return failed
}

func (s *Service) runRule(ctx context.Context, process string, r *ClockRule, room *int) error {
	st, err := s.clockState(ctx, process+"/"+r.ID)
	if err != nil {
		return err
	}
	var failed error
	for _, day := range st.Running { // what began goes on, however late it is
		failed = errors.Join(failed, s.moveClock(ctx, process, r.ID, day, room))
	}
	if !r.On {
		return failed
	}
	now := s.Now()
	due := r.moments(s.clockCal(ctx), st.Last, now)
	open := r.chosen(due, now)
	for _, m := range due {
		if err := s.beginClock(ctx, process, r, m, open[m.name()]); err != nil {
			return errors.Join(failed, err) // the next ones would hide it
		}
		if open[m.name()] {
			failed = errors.Join(failed, s.moveClock(ctx, process, r.ID, m.name(), room))
		}
	}
	return failed
}

// beginClock notes a moment that has come: its cases are opened, or it was
// missed. Another server may have been first.
func (s *Service) beginClock(ctx context.Context, process string, r *ClockRule, at clockDay, open bool) error {
	return s.tx(ctx, func(ctx context.Context) error {
		m := &ClockMoment{Process: process, Rule: r.ID, Day: at.name(), At: at.at.UTC(), From: r.From, State: "missed"}
		for _, k := range []string{process, m.key()} {
			if err := s.S.Lock(ctx, "clock "+k); err != nil {
				return err
			}
		}
		if err := s.S.GetDoc(ctx, clockMomentKind, m.key(), &ClockMoment{}); !isNotFound(err) {
			return err
		}
		p, err := s.clockPlan(ctx, process)
		if err != nil {
			return err
		}
		if q := p.rule(r.ID); q == nil || !q.On || !q.From.Equal(r.From) {
			return nil // changed a moment ago: the next round looks again
		}
		if open {
			m.State = "running"
		}
		if err := s.S.PutDoc(ctx, clockMomentKind, m.key(), m); err != nil {
			return err
		}
		return s.clockNote(ctx, process, r.ID, func(st *ClockState) {
			if st.Last = max(st.Last, m.Day); open {
				st.Running = append(st.Running, m.Day)
			}
		})
	})
}

// moveClock opens what can be opened now of a moment that began.
func (s *Service) moveClock(ctx context.Context, process, rule, day string, room *int) error {
	m := &ClockMoment{Process: process, Rule: rule, Day: day}
	err := s.S.GetDoc(ctx, clockMomentKind, m.key(), m)
	if isNotFound(err) || err == nil && m.State != "running" {
		return nil // the rule was changed a moment ago, or another server was faster
	} else if err != nil {
		return err
	}
	p, err := s.clockPlan(ctx, process)
	if err != nil {
		return err
	}
	if r := p.rule(rule); r == nil || !r.On || !r.From.Equal(m.From) {
		return s.tallyClock(ctx, m.key(), true)
	}
	now := s.Now()
	if len(m.Targets) == 0 {
		if m.Next != nil && now.Before(*m.Next) {
			return nil
		}
		if m, err = s.settleTargets(ctx, m.key()); err != nil || len(m.Targets) == 0 {
			return err
		}
	}
	runs, err := s.clockRunsOf(ctx, m)
	if err != nil {
		return err
	}
	var failed error
	for _, t := range m.Targets {
		if x := runs[t.Code]; x != nil && (x.State != "waiting" || x.Next != nil && now.Before(*x.Next)) {
			continue
		}
		if *room == 0 {
			break
		}
		*room--
		if _, err := s.openTarget(ctx, SystemActor("clock"), m, t.Code, false); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	return errors.Join(failed, s.tallyClock(ctx, m.key(), false))
}

func (s *Service) clockRunsOf(ctx context.Context, m *ClockMoment) (map[string]*ClockRun, error) {
	l, err := docs[ClockRun](ctx, s, clockRunKind, m.key()+"/")
	out := make(map[string]*ClockRun, len(l))
	for _, r := range l {
		out[r.Target] = r
	}
	return out, err
}

// settleTargets writes down whom the cases of a moment are for: what is added
// later waits for the next one. What concerns all of them alike is a failure
// of the whole moment, which is tried again as a case would be.
func (s *Service) settleTargets(ctx context.Context, key string) (*ClockMoment, error) {
	var m *ClockMoment
	err := s.tx(ctx, func(ctx context.Context) error {
		m = &ClockMoment{}
		if err := s.S.Lock(ctx, "clock "+key); err != nil {
			return err
		}
		if err := s.S.GetDoc(ctx, clockMomentKind, key, m); err != nil {
			return err
		}
		if m.State != "running" || len(m.Targets) > 0 {
			return nil // another server
		}
		p, err := s.clockPlan(ctx, m.Process)
		if err != nil {
			return err
		}
		r := p.rule(m.Rule)
		if r == nil {
			return nil
		}
		day, err := time.Parse(time.DateOnly, m.Day)
		if err != nil {
			return err
		}
		ts, _, err := s.clockTargets(ctx, m.Process, r, day)
		if err == nil {
			err = s.clockOpener(ctx, r)
		}
		if err != nil && !refused(err) {
			return err
		}
		if err == nil {
			m.For, m.Targets, m.Total, m.Tries, m.Next, m.Error = r.For, ts, len(ts), 0, nil, ""
			if len(ts) == 0 {
				return s.endClock(ctx, m, "done")
			}
			return s.S.PutDoc(ctx, clockMomentKind, key, m)
		}
		m.Tries, m.Error = m.Tries+1, clockWhy(err)
		if m.Next = nextTry(m.Tries, s.Now()); m.Next != nil {
			return s.S.PutDoc(ctx, clockMomentKind, key, m)
		}
		x := &ClockRun{Process: m.Process, Rule: m.Rule, Day: m.Day, Target: clockAll, State: "failed", Tries: m.Tries, Error: m.Error, At: s.Now(), By: clockActor}
		if err := s.putRun(ctx, x); err != nil {
			return err
		}
		return s.endClock(ctx, m, "failed")
	})
	return m, err
}

// putRun keeps a run, and those that failed where they are found.
func (s *Service) putRun(ctx context.Context, r *ClockRun) error {
	if err := s.S.PutDoc(ctx, clockRunKind, r.key(), r); err != nil {
		return err
	}
	if r.State == "failed" {
		return s.S.PutDoc(ctx, clockFailKind, r.key(), r)
	}
	return s.S.DeleteDoc(ctx, clockFailKind, r.key())
}

// lockRun takes the locks of a run and reads it: with its moment first, when
// the caller will write that too. One that is not there yet waits.
func (s *Service) lockRun(ctx context.Context, m *ClockMoment, code string, moment bool) (*ClockRun, error) {
	r := &ClockRun{Process: m.Process, Rule: m.Rule, Day: m.Day, Target: code, State: "waiting"}
	keys := []string{r.key()}
	if moment {
		keys = []string{r.moment(), r.key()}
	}
	for _, k := range keys {
		if err := s.S.Lock(ctx, "clock "+k); err != nil {
			return nil, err
		}
	}
	if err := s.S.GetDoc(ctx, clockRunKind, r.key(), r); err != nil && !isNotFound(err) {
		return nil, err
	}
	return r, nil
}

// openTarget opens one case of a moment, together with the note that it was.
// again: a person asked for it, whether or not the rule is still on.
func (s *Service) openTarget(ctx context.Context, by Actor, m *ClockMoment, code string, again bool) (*ClockRun, error) {
	var run *ClockRun
	err := s.tx(ctx, func(ctx context.Context) error {
		var err error
		if run, err = s.lockRun(ctx, m, code, again); err != nil || run.State == "done" || run.State == "left" {
			return err
		}
		p, err := s.clockPlan(ctx, m.Process)
		if err != nil {
			return err
		}
		r := p.rule(m.Rule)
		if again && r == nil {
			return conflict("this rule is not there any more")
		}
		if !again && (r == nil || !r.On || !r.From.Equal(m.From)) {
			return nil // the next round ends the moment
		}
		day, err := time.Parse(time.DateOnly, m.Day)
		if err != nil {
			return err
		}
		in, left, err := s.clockInput(ctx, m.Process, r, m.For, day, code)
		if err != nil {
			return err
		}
		run.At, run.By, run.Next, run.Error = s.Now(), by.ID, nil, ""
		if left != "" {
			run.State, run.Why = "left", left
		} else {
			c, err := s.StartCase(engine.WithApp(ctx, r.App), SystemActor("clock"), in)
			if err != nil {
				return err
			}
			run.State, run.CaseID, run.Number = "done", c.ID, c.Number
		}
		if err := s.putRun(ctx, run); err != nil || !again {
			return err
		}
		if err := s.recount(ctx, m.key()); err != nil {
			return err
		}
		return s.auditAgain(ctx, by, run)
	})
	if err == nil || ctx.Err() != nil {
		return run, err
	}
	failed := err
	err = s.tx(ctx, func(ctx context.Context) error {
		var err error
		if run, err = s.lockRun(ctx, m, code, again); err != nil || run.State == "done" || run.State == "left" {
			return err
		}
		now := s.Now()
		run.Tries, run.Error, run.At, run.By = run.Tries+1, clockWhy(failed), now, by.ID
		if run.State != "failed" {
			if run.Next = nextTry(run.Tries, now); run.Next == nil {
				run.State = "failed"
			}
		}
		if err := s.putRun(ctx, run); err != nil || !again {
			return err
		}
		return s.auditAgain(ctx, by, run)
	})
	return run, err
}

func (s *Service) auditAgain(ctx context.Context, by Actor, r *ClockRun) error {
	return s.audit(ctx, by, "clock.again", "process", r.Process, map[string]any{"rule": r.Rule, "at": r.Day, "target": r.Target, "number": r.Number})
}

// count says what became of the targets of a moment, and whether some wait.
func (m *ClockMoment) count(runs map[string]*ClockRun) (waiting bool) {
	m.Opened, m.Left, m.Failed = 0, 0, 0
	for _, t := range m.Targets {
		x := runs[t.Code]
		switch {
		case x == nil || x.State == "waiting":
			waiting = true
		case x.State == "done":
			m.Opened++
		case x.State == "left":
			m.Left++
		default:
			m.Failed++
		}
	}
	return waiting
}

// recount puts the numbers of a moment right that is over; one that still runs
// is counted by the loop. Who calls holds its lock.
func (s *Service) recount(ctx context.Context, key string) error {
	m := &ClockMoment{}
	if err := s.S.GetDoc(ctx, clockMomentKind, key, m); err != nil || m.State == "running" {
		return err
	}
	runs, err := s.clockRunsOf(ctx, m)
	if err != nil {
		return err
	}
	m.count(runs)
	return s.S.PutDoc(ctx, clockMomentKind, key, m)
}

// tallyClock counts what a moment has done, and ends it when nothing waits any
// more, or when its rule was switched off or given another time (stop).
func (s *Service) tallyClock(ctx context.Context, key string, stop bool) error {
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "clock "+key); err != nil {
			return err
		}
		m := &ClockMoment{}
		if err := s.S.GetDoc(ctx, clockMomentKind, key, m); err != nil || m.State != "running" {
			return err
		}
		runs, err := s.clockRunsOf(ctx, m)
		if err != nil {
			return err
		}
		was := *m
		switch waiting := m.count(runs); {
		case stop:
			return s.endClock(ctx, m, "stopped")
		case !waiting:
			return s.endClock(ctx, m, "done")
		case was.Opened == m.Opened && was.Left == m.Left && was.Failed == m.Failed:
			return nil
		}
		return s.S.PutDoc(ctx, clockMomentKind, key, m)
	})
}

// endClock ends a moment. Who calls holds its lock.
func (s *Service) endClock(ctx context.Context, m *ClockMoment, state string) error {
	p, err := s.clockPlan(ctx, m.Process)
	if err != nil {
		return err
	}
	name, app := "", ""
	if r := p.rule(m.Rule); r != nil {
		name, app = r.Name, r.App
	}
	m.State, m.Next = state, nil
	if (m.Failed > 0 || state == "failed") && !m.Told {
		m.Told = true
		if err := s.tellClock(ctx, m, name, app); err != nil {
			return err
		}
	}
	if err := s.S.PutDoc(ctx, clockMomentKind, m.key(), m); err != nil {
		return err
	}
	if err := s.audit(ctx, SystemActor("clock"), "clock.run", "process", m.Process, map[string]any{"rule": m.Rule, "name": name, "at": m.Day, "state": state,
		"total": m.Total, "opened": m.Opened, "left": m.Left, "failed": m.Failed}); err != nil {
		return err
	}
	return s.clockNote(ctx, m.Process, m.Rule, func(st *ClockState) {
		st.Running = slices.DeleteFunc(st.Running, func(d string) bool { return d == m.Day })
	})
}

// tellClock tells those who look after the rules that cases were not opened.
func (s *Service) tellClock(ctx context.Context, m *ClockMoment, rule, app string) error {
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return err
	}
	what := m.Process
	if d, err := s.S.GetProcess(ctx, m.Process); err == nil {
		what = firstNonEmpty(d.Name, what)
	}
	if rule != "" {
		what += " · " + rule
	}
	title := store.Text{Th: what + " · เปิดเรื่องไม่สำเร็จ", En: what + " · cases were not opened"}
	if m.Failed > 0 {
		title = store.Text{Th: fmt.Sprintf("%s · เปิดเรื่องไม่สำเร็จ %d เรื่อง", what, m.Failed), En: fmt.Sprintf("%s · cases not opened: %d", what, m.Failed)}
	}
	la := s.liveApps(ctx)[app]
	for _, u := range us {
		if u.Works(s.Now()) && (s.holds(ctx, u, RoleAdmin) || s.holds(ctx, u, RoleSupervisor) || la != nil && duty(la.app, u.ID, "owner")) {
			s.send(ctx, u.ID, "clock", title, store.Text{}, "/incidents", nil)
		}
	}
	s.writeLog(ctx, "clock.failed", title.En, map[string]any{"case_type": m.Process, "app": app, "rule": m.Rule, "day": m.Day, "failed": m.Failed, "error": m.Error})
	return nil
}

// ---- what a rule opens

// clockFits is the version the cases of a day would run on, when it can open
// them: it is there and has the start of the rule.
func (s *Service) clockFits(ctx context.Context, key string, r *ClockRule, vars map[string]any, day time.Time) (*store.Version, error) {
	if la := s.liveApps(ctx)[r.App]; r.App != "" && (la == nil || la.parts[key] == nil) {
		return nil, invalid("%s: choose the app the cases belong to", r.Name)
	}
	p, v, err := s.clockVersion(ctx, key, r.App, vars, day)
	if err != nil {
		return nil, err
	}
	starts := p.StartNodes("")
	if !slices.ContainsFunc(starts, func(n *bpmn.Node) bool {
		return n.ID == r.Start || r.Start == "" && (n.Event == bpmn.EvNone || len(starts) == 1)
	}) {
		return nil, invalid("%s: the start %q is not in the version these cases run on", r.Name, r.Start)
	}
	return v, nil
}

// clockOpener: whoever the cases count for still works here.
func (s *Service) clockOpener(ctx context.Context, r *ClockRule) error {
	if r.Opener == "" {
		return nil
	}
	u, err := s.S.GetUser(ctx, r.Opener)
	if isNotFound(err) || err == nil && !u.Works(s.Now()) {
		return invalid("who should open the cases does not work here any more")
	}
	return err
}

func (s *Service) unitNow(ctx context.Context, code string) (*store.Organization, error) {
	o, err := s.S.GetOrg(ctx, code)
	if isNotFound(err) || err == nil && !o.InEffect(s.Now()) {
		return nil, invalid("the unit %s is not known or not in use any more", code)
	}
	return o, err
}

// clockTargets are those a rule opens cases for on a day, and the units of it
// that are not there any more.
func (s *Service) clockTargets(ctx context.Context, key string, r *ClockRule, day time.Time) (ts []ClockTarget, gone []ClockCase, err error) {
	if _, err := s.clockFits(ctx, key, r, r.Vars, day); err != nil {
		return nil, nil, err
	}
	switch r.For.Kind {
	case "units":
		for _, code := range r.For.Units {
			o, err := s.unitNow(ctx, code)
			if errors.Is(err, ErrInvalid) {
				gone = append(gone, ClockCase{ClockTarget: ClockTarget{Code: code, Name: code}, Left: clockWhy(err)})
				continue
			} else if err != nil {
				return nil, nil, err
			}
			ts = append(ts, ClockTarget{Code: o.Code, Name: firstNonEmpty(o.Name, o.Code)})
		}
	case "list":
		l, d, err := s.list(ctx, r.For.List)
		if isNotFound(err) {
			return nil, nil, invalid("%s: choose the list and the answer its rows go into", r.Name)
		} else if err != nil {
			return nil, nil, err
		}
		for i := range d.rows {
			if e := &d.rows[i]; e.inUse(l, s.today(ctx), budgetYear(day)) {
				ts = append(ts, ClockTarget{Code: e.Code, Name: firstNonEmpty(e.Label, e.Code)})
			}
		}
	default:
		t := ClockTarget{Code: clockOne}
		for _, code := range r.For.Units {
			o, err := s.unitNow(ctx, code)
			if err != nil {
				return nil, nil, err
			}
			t.Name = firstNonEmpty(o.Name, o.Code)
		}
		ts = append(ts, t)
	}
	if len(ts) > maxClockCases {
		return nil, nil, invalid("%s: more than %d cases at once", r.Name, maxClockCases)
	}
	return ts, gone, nil
}

// clockInput is the case a rule opens for one target on a day; left says why
// none is opened. The clock passes the checks people meet when they open a
// case, so what its answers may hold is looked at here.
func (s *Service) clockInput(ctx context.Context, key string, r *ClockRule, f ClockFor, day time.Time, code string) (in StartInput, left string, err error) {
	var unit *store.Organization
	row := ""
	switch f.Kind {
	case "units":
		if unit, err = s.unitNow(ctx, code); errors.Is(err, ErrInvalid) {
			return in, clockWhy(err), nil
		}
	case "list":
		l, d, err := s.list(ctx, f.List)
		if err != nil && !isNotFound(err) {
			return in, "", err
		}
		var e *ListEntry
		if err == nil {
			e = d.get(code)
		}
		if e == nil || !e.inUse(l, s.today(ctx), budgetYear(day)) {
			return in, fmt.Sprintf("the row %s is not in the list or not in use any more", code), nil
		}
		row = firstNonEmpty(e.Label, e.Code)
		if u := orgCodeOf(e.Values[f.UnitField]); u != "" {
			if unit, err = s.unitNow(ctx, u); err != nil {
				return in, "", err
			}
		}
	default:
		for _, u := range f.Units {
			unit, err = s.unitNow(ctx, u)
		}
	}
	if err != nil {
		return in, "", err
	}
	name := ""
	if unit != nil {
		in.org, name = unit.Code, firstNonEmpty(unit.Name, unit.Code)
	}
	words := strings.NewReplacer("{unit}", name, "{row}", row, "{date}", thaiDate(day), "{month}", thaiMonths[day.Month()-1],
		"{year}", strconv.Itoa(day.Year()+543), "{budgetYear}", strconv.Itoa(budgetYear(day)+543))
	vars := map[string]any{}
	maps.Copy(vars, r.Vars)
	for k, v := range vars {
		if t, ok := v.(string); ok {
			vars[k] = words.Replace(t)
		}
	}
	if f.Kind == "list" {
		vars[f.Field] = code
	}
	v, err := s.clockFits(ctx, key, r, vars, day)
	if err != nil {
		return in, "", err
	}
	if vars, err = s.dropWorkedOut(ctx, v.ID, vars); err != nil {
		return in, "", err
	}
	in.ProcessKey, in.FiscalYear, in.StartEvent, in.Title = key, budgetYear(day), r.Start, shortTitle(words.Replace(r.Title))
	if err := s.checkDataLists(ctx, v.Model, vars, map[string]any{"fiscalYear": float64(in.FiscalYear)}); err != nil {
		return in, "", err
	}
	if r.Opener != "" {
		if err := s.clockOpener(ctx, r); err != nil {
			return in, "", err
		}
		in.opener, vars["initiator"] = r.Opener, r.Opener
	}
	in.Vars, in.clock = vars, map[string]any{"rule": r.ID, "name": r.Name, "for": firstNonEmpty(row, name)}
	return in, "", nil
}
