package app

// Reminders of a step: rules of who does it that run a while before or after
// its goal or deadline, once or again and again, until the work is done.

import (
	"context"
	"slices"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const maxReminders = 60 // of one rule for one piece of work

// timed: a reminder, not one of the rules that run at the moment itself.
func timed(e store.Escalation) bool { return e.Wait != "" || e.Every != "" }

func reminderKey(e store.Escalation) string {
	side := "+"
	if e.Before {
		side = "-"
	}
	return e.At + side + e.Wait + " " + e.Do + " " + e.Target
}

func checkReminders(b store.Binding) error {
	if len(b.Escalate) > 30 {
		return invalid("step %s: at most 30 reminders", b.NodeID)
	}
	seen := map[string]bool{}
	for _, e := range b.Escalate {
		if !timed(e) {
			continue
		}
		if e.At != "goal" && e.At != "deadline" {
			return invalid("step %s: a reminder counts from the goal or the deadline", b.NodeID)
		}
		for _, d := range []string{e.Wait, e.Every} {
			if d == "" {
				continue
			}
			if x, err := engine.ParseDuration(d); err != nil || x <= 0 {
				return invalid("step %s: %q is no length of time", b.NodeID, d)
			}
		}
		if e.Every != "" {
			if x, _ := engine.ParseDuration(e.Every); x < 15*time.Minute {
				return invalid("step %s: a reminder cannot come back more often than every 15 minutes", b.NodeID)
			}
		}
		if e.Times < 0 || e.Times > maxReminders {
			return invalid("step %s: a reminder comes at most %d times", b.NodeID, maxReminders)
		}
		switch {
		case e.Do == "urgency" && e.Amount > 0 && e.Amount <= 100, e.Do == "notify":
		case (e.Do == "reassign" || e.Do == "queue") && e.Target != "" && e.Target != "assignee":
			if e.Every != "" {
				return invalid("step %s: work is given to somebody else once, not again and again", b.NodeID)
			}
		default:
			return invalid("step %s: say what a reminder does and for whom", b.NodeID)
		}
		if seen[reminderKey(e)] {
			return invalid("step %s: two reminders are the same", b.NodeID)
		}
		seen[reminderKey(e)] = true
	}
	return nil
}

// Before is the latest time from which d of working time ends at t.
func (b businessCal) Before(t time.Time, d time.Duration) time.Time {
	if !b.c.Enabled || len(b.c.Days) == 0 {
		return t.Add(-d)
	}
	lo, hi := t.Add(-8*d-60*24*time.Hour), t
	for hi.Sub(lo) > time.Second {
		mid := lo.Add(hi.Sub(lo) / 2)
		if b.Add(mid, d).After(t) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi.Truncate(time.Second)
}

// dueReminder is when a rule runs next, never before since; ran is how often
// it would have run by then.
func dueReminder(e store.Escalation, w *store.Work, cal businessCal, since time.Time, ran int) (*time.Time, int) {
	base := w.DueAt
	if e.At == "goal" {
		base = w.GoalAt
	}
	if base == nil || !timed(e) {
		return nil, ran
	}
	at := *base
	if d, err := engine.ParseDuration(e.Wait); err == nil && e.Wait != "" {
		if e.Before {
			at = cal.Before(at, d)
		} else {
			at = cal.Add(at, d)
		}
	}
	limit, every := 1, time.Duration(0)
	if d, err := engine.ParseDuration(e.Every); err == nil && e.Every != "" {
		if limit, every = e.Times, d; limit == 0 {
			limit = maxReminders
		}
	}
	for n := 0; n < limit; n++ {
		if n >= ran && at.After(since) {
			return &at, n
		}
		if every == 0 {
			return nil, ran
		}
		at = cal.Add(at, every)
	}
	return nil, limit
}

// nextReminder is the earliest reminder of a piece of work after since.
func nextReminder(rules []store.Escalation, w *store.Work, cal businessCal, since time.Time) *time.Time {
	var next *time.Time
	for _, e := range rules {
		if at, _ := dueReminder(e, w, cal, since, w.Reminded[reminderKey(e)]); at != nil && (next == nil || at.Before(*next)) {
			next = at
		}
	}
	return next
}

// remind runs the reminders whose time has come. What was missed while the
// system stood still is said once, not as often as it was missed.
func (s *Service) remind(ctx context.Context, c *store.Case, w *store.Work, rules []store.Escalation) {
	now, cal := s.Now(), s.calendar(ctx)
	if w.Reminded == nil {
		w.Reminded = map[string]int{}
	}
	since := w.RemindAt.Add(-time.Second)
	for _, e := range rules {
		k := reminderKey(e)
		at, n := dueReminder(e, w, cal, since, w.Reminded[k])
		if at == nil || at.After(now) {
			continue
		}
		w.Reminded[k] = n + 1
		if !c.Test {
			s.runReminder(ctx, w, e)
		}
		_ = s.S.AppendEvents(ctx, []store.EventRec{{CaseID: w.CaseID, At: now, Type: "sla.reminder", Node: w.Node, Data: map[string]any{"work": w.ID, "do": e.Do, "target": e.Target}}})
	}
	w.RemindAt = nextReminder(rules, w, cal, now)
}

func (s *Service) runReminder(ctx context.Context, w *store.Work, e store.Escalation) {
	if e.Do != "notify" {
		s.applyEscalation(ctx, w, e)
		return
	}
	title := w.CaseNumber + " · " + w.Name
	th, en := title+" — ใกล้ครบกำหนด", title+" — due soon"
	at := w.DueAt
	if e.At == "goal" {
		at = w.GoalAt
	}
	if at != nil {
		if !at.After(s.Now()) {
			th, en = title+" — เลยกำหนดแล้ว", title+" — late"
		}
		t := at.In(s.localZone(ctx))
		th, en = th+" ("+thaiDate(t)+t.Format(" 15:04")+")", en+t.Format(" (2 Jan 2006 15:04)")
	}
	people := s.escalationTargets(ctx, w, e.Target)
	if e.Target == "requester" { // may follow their case wherever it lies
		people = s.escalationPeople(ctx, w, e.Target)
	}
	for _, u := range slices.Compact(people) {
		link := workLink(w)
		if e.Target == "requester" { // the case is theirs, the work is not
			link = appLink(w.App, "/cases/"+w.CaseID)
		}
		s.send(ctx, u, "escalated", store.Text{Th: th, En: en}, store.Text{}, link, nil)
	}
}
