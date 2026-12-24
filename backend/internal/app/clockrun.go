package app

// What became of the cases the clock should have opened (clock.go).

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const clockRunsShown = 200

// ClockRunRow is a case that was not opened, for who looks after it.
type ClockRunRow struct {
	ID         string    `json:"id"`
	Process    string    `json:"process"`
	ProcessID  string    `json:"processId,omitempty"`
	Name       string    `json:"name"` // of the case type
	Rule       string    `json:"rule"`
	RuleName   string    `json:"ruleName,omitempty"`
	Day        string    `json:"day"`
	At         time.Time `json:"at"` // when it should have been opened
	Target     string    `json:"target"`
	TargetName string    `json:"targetName,omitempty"`
	State      string    `json:"state"`
	Error      string    `json:"error,omitempty"`
	Tries      int       `json:"tries,omitempty"`
	CaseID     string    `json:"caseId,omitempty"`
	Number     string    `json:"number,omitempty"`
}

// mayClockRuns: supervisors look after everything that failed, others after
// that of the case types whose rules they may set.
func (s *Service) mayClockRuns(ctx context.Context, by Actor, process string) bool {
	return !by.Preview && (by.Has(RoleSupervisor) || s.mayRounds(ctx, by, process))
}

// ClockRuns are the cases that were not opened, the newest first.
func (s *Service) ClockRuns(ctx context.Context, by Actor, process string) ([]ClockRunRow, error) {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, p := range ps {
		if (process == "" || p.Key == process) && s.mayClockRuns(ctx, by, p.Key) {
			names[p.Key] = firstNonEmpty(p.Name, p.Key)
		}
	}
	if len(names) == 0 && !by.Has(RoleSupervisor) {
		return nil, ErrForbidden
	}
	fails, err := docs[ClockRun](ctx, s, clockFailKind, "")
	if err != nil {
		return nil, err
	}
	fails = slices.DeleteFunc(fails, func(r *ClockRun) bool { return names[r.Process] == "" })
	slices.SortStableFunc(fails, func(a, b *ClockRun) int { return strings.Compare(b.Day, a.Day) })
	out, plans, moments := []ClockRunRow{}, map[string]*ClockPlan{}, map[string]*ClockMoment{}
	for _, r := range fails[:min(len(fails), clockRunsShown)] {
		p, m := plans[r.Process], moments[r.moment()]
		if p == nil {
			if p, err = s.clockPlan(ctx, r.Process); err != nil {
				return nil, err
			}
			plans[r.Process] = p
		}
		if m == nil {
			m = &ClockMoment{At: r.At}
			if err := s.S.GetDoc(ctx, clockMomentKind, r.moment(), m); err != nil && !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			moments[r.moment()] = m
		}
		out = append(out, s.clockRunRow(ctx, r, names[r.Process], p, m))
	}
	return out, nil
}

func (s *Service) clockRunRow(ctx context.Context, r *ClockRun, name string, p *ClockPlan, m *ClockMoment) ClockRunRow {
	x := ClockRunRow{ID: clockID(r.key()), Process: r.Process, ProcessID: s.ID(ctx, store.KindProcess, r.Process), Name: name, Rule: r.Rule, Day: r.Day, At: m.At,
		Target: r.Target, State: r.State, Error: r.Error, Tries: r.Tries, CaseID: r.CaseID, Number: r.Number}
	if q := p.rule(r.Rule); q != nil {
		x.RuleName = q.Name
	}
	for _, t := range m.Targets {
		if t.Code == r.Target {
			x.TargetName = t.Name
		}
	}
	return x
}

// clockRun is a run by its id, for who may look after it.
func (s *Service) clockRun(ctx context.Context, by Actor, id string) (*ClockRun, error) {
	key, err := clockKey(id)
	if err != nil {
		return nil, err
	}
	process, _, _ := strings.Cut(key, "/")
	if !s.mayClockRuns(ctx, by, process) {
		return nil, ErrForbidden
	}
	r := &ClockRun{}
	if err := s.S.GetDoc(ctx, clockRunKind, key, r); err != nil {
		return nil, err
	}
	if r.State == "done" {
		return nil, conflict("this was opened already: %s", r.Number)
	}
	return r, nil
}

// AgainClock tries once more to open a case the clock could not.
func (s *Service) AgainClock(ctx context.Context, by Actor, id string) (*ClockRun, error) {
	r, err := s.clockRun(ctx, by, id)
	if err != nil {
		return nil, err
	}
	p, err := s.clockPlan(ctx, r.Process)
	if err != nil {
		return nil, err
	}
	rule := p.rule(r.Rule)
	if rule == nil {
		return nil, conflict("this rule is not there any more")
	}
	if r.Target == clockAll && !rule.On {
		return nil, conflict("switch the rule on first")
	}
	if r.State == "left" {
		return r, nil
	}
	if r.Target == clockAll {
		return s.beginAnew(ctx, by, id)
	}
	m := &ClockMoment{}
	if err := s.S.GetDoc(ctx, clockMomentKind, r.moment(), m); err != nil {
		return nil, err
	}
	return s.openTarget(ctx, by, m, r.Target, true)
}

// beginAnew lets a moment that failed as a whole begin once more, with the day
// it has. The loop does the rest.
func (s *Service) beginAnew(ctx context.Context, by Actor, id string) (*ClockRun, error) {
	var out *ClockRun
	err := s.tx(ctx, func(ctx context.Context) error {
		key, err := clockKey(id)
		if err != nil {
			return err
		}
		process, _, _ := strings.Cut(key, "/")
		for _, k := range []string{process, strings.TrimSuffix(key, "/"+clockAll), key} {
			if err := s.S.Lock(ctx, "clock "+k); err != nil {
				return err
			}
		}
		r, err := s.clockRun(ctx, by, id) // somebody may have been first
		if err != nil {
			return err
		}
		if out = r; r.State != "failed" {
			return nil
		}
		p, err := s.clockPlan(ctx, process)
		if err != nil {
			return err
		}
		rule := p.rule(r.Rule)
		if rule == nil || !rule.On {
			return conflict("switch the rule on first")
		}
		m := &ClockMoment{}
		if err := s.S.GetDoc(ctx, clockMomentKind, r.moment(), m); err != nil {
			return err
		}
		m = &ClockMoment{Process: m.Process, Rule: m.Rule, Day: m.Day, At: m.At, From: rule.From, State: "running"}
		if err := s.S.PutDoc(ctx, clockMomentKind, m.key(), m); err != nil {
			return err
		}
		for _, kind := range []string{clockRunKind, clockFailKind} {
			if err := s.S.DeleteDoc(ctx, kind, r.key()); err != nil {
				return err
			}
		}
		if err := s.auditAgain(ctx, by, r); err != nil {
			return err
		}
		r.State, r.Error, r.Tries = "waiting", "", 0
		return s.clockNote(ctx, process, r.Rule, func(st *ClockState) {
			if !slices.Contains(st.Running, m.Day) {
				st.Running = append(st.Running, m.Day)
			}
		})
	})
	return out, err
}

// LeaveClock leaves out a case the clock could not open.
func (s *Service) LeaveClock(ctx context.Context, by Actor, id, reason string) (*ClockRun, error) {
	reason = strings.TrimSpace(reason)
	var out *ClockRun
	err := s.tx(ctx, func(ctx context.Context) error {
		r, err := s.clockRun(ctx, by, id)
		if err != nil {
			return err
		}
		for _, k := range []string{r.moment(), r.key()} { // as the loop does it: first the moment
			if err := s.S.Lock(ctx, "clock "+k); err != nil {
				return err
			}
		}
		if r, err = s.clockRun(ctx, by, id); err != nil { // it may have been opened meanwhile
			return err
		}
		if out = r; r.State == "left" {
			return nil
		}
		if reason == "" {
			return invalid("say why")
		}
		m := &ClockMoment{}
		err = s.S.GetDoc(ctx, clockMomentKind, r.moment(), m)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err == nil {
			if r.Target == clockAll {
				m.State = "missed"
			} else if r.State == "failed" {
				m.Failed, m.Left = max(m.Failed-1, 0), m.Left+1
			}
			if err := s.S.PutDoc(ctx, clockMomentKind, r.moment(), m); err != nil {
				return err
			}
		}
		if err := s.leaveRun(ctx, by, r, reason); err != nil {
			return err
		}
		return s.audit(ctx, by, "clock.leave", "process", r.Process, map[string]any{"rule": r.Rule, "at": r.Day, "target": r.Target, "reason": reason})
	})
	return out, err
}
