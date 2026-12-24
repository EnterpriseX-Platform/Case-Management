package app

// Work management: routing, queues, delegation, SLA goal/deadline with
// escalation, urgency, business calendar, get-next-work, bulk actions and
// notifications.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Work items routed to a queue carry the role "queue:<key>"; members of the
// queue get it as an effective role.
const queuePrefix = "queue:"

// Work for the people of a unit carries "org:<CODE>", or "org:<CODE>|<role>"
// for those of them who have the role.
const orgPrefix = "org:"

// orgPool is the role that stands for a unit; role is one of appRole, or "".
func orgPool(code, role string) string {
	if role == "" {
		return orgPrefix + strings.ToUpper(code)
	}
	return orgPrefix + strings.ToUpper(code) + "|" + role
}

// poolRole: the role names a queue or a unit and is none that a person has.
func poolRole(role string) bool {
	return strings.HasPrefix(role, queuePrefix) || strings.HasPrefix(role, orgPrefix)
}

// inPool reports whether somebody belongs to those a piece of work waits for.
func (s *Service) inPool(ctx context.Context, by Actor, role string) bool {
	return role != "" && (by.Has(role) || poolRole(role) && contains(s.effectiveRoles(ctx, by), role))
}

// forThem: the work was meant for the people of a unit, or for one person
// beside the flow. What holds work back from people of other organisations
// does not count for it.
func forThem(w *store.Work) bool {
	return strings.HasPrefix(w.Role, orgPrefix) || w.Extra != nil && w.Role == ""
}

const defaultUrgency = 10

var seen sync.Map // tenant and user id -> last profile refresh

// TouchUser registers / refreshes the caller's profile (at most every 5 min).
func (s *Service) TouchUser(ctx context.Context, a Actor) {
	if a.ID == "" || Reserved(a.ID) {
		return
	}
	if t, ok := seen.Load(s.tkey(ctx, a.ID)); ok && time.Since(t.(time.Time)) < 5*time.Minute {
		return
	}
	seen.Store(s.tkey(ctx, a.ID), time.Now())
	u, err := s.S.GetUser(ctx, a.ID)
	if err != nil {
		u = &store.UserProfile{ID: a.ID, Active: true}
		defer s.flushIDs(ctx, store.KindUser)
	}
	u.Name = firstNonEmpty(a.Name, u.Name, a.ID)
	u.Roles = a.Roles
	u.LastSeen = s.Now()
	_ = s.S.PutUser(ctx, u)
}

// effectiveRoles = IAM roles + queue memberships + the own organisation.
func (s *Service) effectiveRoles(ctx context.Context, a Actor) []string {
	roles := append([]string(nil), a.Roles...)
	for _, q := range s.queuesOf(ctx) {
		if s.inQueue(q, a.ID, a.Roles) {
			roles = append(roles, queuePrefix+q.Key)
		}
	}
	if code := s.orgOf(ctx, a.ID); code != "" {
		roles = append(roles, orgPool(code, ""))
		for _, r := range a.Roles {
			if !strings.HasPrefix(r, "cm:") {
				roles = append(roles, orgPool(code, r))
			}
		}
	}
	return roles
}

func (s *Service) inQueue(q *store.Queue, user string, roles []string) bool {
	if contains(q.Members, user) {
		return true
	}
	for _, r := range q.Roles {
		if contains(roles, r) {
			return true
		}
	}
	return false
}

// candidates returns active, present users of a queue (or a role) who may do
// the work w of case c (nil = nobody is ruled out).
func (s *Service) candidates(ctx context.Context, w *store.Work, c *store.Case, queue, role, skill string) []*store.UserProfile {
	users, _ := s.S.ListUsers(ctx)
	var q *store.Queue
	if queue != "" {
		q, _ = s.S.GetQueue(ctx, queue)
	}
	if w != nil && w.Extra != nil && c == nil {
		c, _ = s.S.GetCase(ctx, w.CaseID) // once, for everybody
	}
	now := s.Now()
	var out []*store.UserProfile
	for _, u := range users {
		if !u.Works(now) || u.Away(now) {
			continue
		}
		member := false
		switch {
		case q != nil:
			member = s.inQueue(q, u.ID, u.Roles)
		case role != "":
			member = s.holds(ctx, u, role)
		}
		if !member || (skill != "" && !contains(u.Skills, skill)) || (w != nil && !s.mayGetAs(ctx, u, w, c)) {
			continue
		}
		if w != nil && w.Extra != nil && s.barred(ctx, u.ID, w, c) { // who asked for the case is not told what the office asks
			continue
		}
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// prepareWork applies routing, delegation, SLA goal/deadline (in business
// time when the calendar is on) and urgency to a new work item.
func (s *Service) prepareWork(ctx context.Context, w *store.Work, b *store.Binding, c *store.Case, vars map[string]any, now time.Time) error {
	w.Urgency = defaultUrgency
	if b != nil && b.Urgency > 0 {
		w.Urgency = b.Urgency
	}
	cal := s.calendar(ctx)
	if w.SLA != "" {
		if due, err := cal.Later(now, w.SLA); err == nil {
			w.DueAt = &due
		}
	}
	if b != nil && b.Goal != "" {
		if g, err := cal.Later(now, b.Goal); err == nil {
			w.GoalAt = &g
		}
	}
	if w.Fixed { // for one person: see fixedWork
		return nil
	}
	defer func() { s.standIn(ctx, w, c) }()
	// organisation-wide distribution rules come first
	var r *store.Routing
	capPer := 0
	if c != nil && !c.Test {
		r, capPer = s.applyRule(ctx, w, c, vars, now)
	}
	if r == nil && b != nil {
		r = b.Route
	}
	if r == nil || r.Mode == "role" || r.Mode == "" {
		return s.delegate(ctx, w, c)
	}
	pick := func(list []*store.UserProfile) string {
		if len(list) == 0 {
			return ""
		}
		counts, _ := s.S.OpenCounts(ctx)
		best := ""
		bestN := 1 << 30
		for _, u := range list {
			n := counts[u.ID]
			if (u.Capacity > 0 && n >= u.Capacity) || (capPer > 0 && n >= capPer) {
				continue
			}
			if n < bestN {
				best, bestN = u.ID, n
			}
		}
		return best
	}
	excluded := s.excludedPeople(ctx, r, c, w.Node)
	ok := func(u string) bool { return u != "" && !excluded[u] }
	if len(excluded) > 0 {
		inner := pick
		pick = func(list []*store.UserProfile) string {
			kept := make([]*store.UserProfile, 0, len(list))
			for _, u := range list {
				if !excluded[u.ID] {
					kept = append(kept, u)
				}
			}
			return inner(kept)
		}
	}
	switch r.Mode {
	case "related":
		if u := s.relatedPerson(ctx, r.Related, c); ok(u) {
			w.Assignee = u
		}
	case "queue":
		w.Role, w.Queue = queuePrefix+r.Queue, r.Queue
	case "user":
		u := r.User
		if strings.HasPrefix(u, "${") {
			if v, err := engine.EvalAny(u, vars); err == nil {
				u = fmt.Sprint(v)
			}
		}
		w.Assignee = u
	case "expression":
		if v, err := engine.EvalAny(r.Expr, vars); err == nil && v != nil {
			w.Assignee = fmt.Sprint(v)
		}
	case "workload", "skill":
		w.Assignee = pick(s.candidates(ctx, w, c, r.Queue, w.Role, r.Skill))
		if r.Queue != "" {
			w.Queue = r.Queue
			if w.Assignee == "" {
				w.Role = queuePrefix + r.Queue
			}
		}
	case "roundrobin":
		list := s.candidates(ctx, w, c, r.Queue, w.Role, "")
		if capPer > 0 {
			counts, _ := s.S.OpenCounts(ctx)
			kept := list[:0]
			for _, u := range list {
				if counts[u.ID] < capPer {
					kept = append(kept, u)
				}
			}
			list = kept
		}
		if len(list) > 0 {
			key := firstNonEmpty(r.Queue, "_rr-"+w.Role) // "_rr-" = internal cursor, not a real queue
			q, err := s.S.GetQueue(ctx, key)
			if err != nil {
				q = &store.Queue{Key: key, Name: key}
			}
			w.Assignee = list[q.Cursor%len(list)].ID
			q.Cursor++
			if err := s.S.PutQueue(ctx, q); err != nil {
				return err
			}
		}
		if r.Queue != "" {
			w.Queue = r.Queue
		}
	}
	if w.Assignee != "" && excluded[w.Assignee] {
		w.Assignee = "" // separation of duties: not someone who already acted on the case
	}
	outside := w.Assignee != "" && !s.mayGet(ctx, w.Assignee, w, c)
	if outside {
		w.Assignee = "" // could not even open it
	}
	if w.Assignee == "" && r.Mode != "queue" && (r.FallbackQueue != "" || r.FallbackRole != "") {
		if r.FallbackQueue != "" {
			w.Role, w.Queue = queuePrefix+r.FallbackQueue, r.FallbackQueue
		} else {
			w.Role = s.appRole(ctx, w.App, r.FallbackRole)
		}
	}
	if outside && w.Role == "" { // meant for one person: not for everyone in the app
		w.Role = RoleSupervisor
	}
	if w.Assignee != "" {
		w.Status = store.WorkClaimed
	}
	return s.delegate(ctx, w, c)
}

// relatedPerson finds someone tied to the case: the requester, a user id
// kept on the requester's profile (requester.<attribute>), or who completed
// a given step (step:<node id>, the latest time it ran).
func (s *Service) relatedPerson(ctx context.Context, rel string, c *store.Case) string {
	if c == nil {
		return ""
	}
	switch {
	case rel == "requester":
		if u := requesterOf(c); !SystemID(u) {
			return u
		}
	case strings.HasPrefix(rel, "requester."):
		u, err := s.S.GetUser(ctx, c.OpenedBy())
		if err != nil || u == nil {
			return ""
		}
		id := u.Attributes[strings.TrimPrefix(rel, "requester.")]
		if p, err := s.S.GetUser(ctx, id); err == nil && p != nil && p.Works(s.Now()) {
			return p.ID
		}
	case strings.HasPrefix(rel, "step:"):
		ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
		var last *store.Work
		for _, w := range ws {
			if w.Extra == nil && w.Node == strings.TrimPrefix(rel, "step:") && w.CompletedBy != "" && (last == nil || w.CompletedAt.After(*last.CompletedAt)) {
				last = w
			}
		}
		if last != nil {
			return last.CompletedBy
		}
	}
	return ""
}

// excludedPeople are those the routing keeps the work from (separation of
// duties). Who did this very step before may do it again when it comes back.
func (s *Service) excludedPeople(ctx context.Context, r *store.Routing, c *store.Case, node string) map[string]bool {
	out := map[string]bool{}
	if c == nil {
		return out
	}
	for _, k := range r.NotSame {
		switch k {
		case "requester":
			out[c.OpenedBy()], out[requesterOf(c)] = true, true
		case "previous":
			for _, w := range s.workDone(ctx, c.ID) {
				if w.CompletedBy != "" && w.Node != node && w.Extra == nil {
					out[w.CompletedBy] = true
				}
			}
		}
	}
	return out
}

// delegate forwards work of an absent assignee to their delegate.
func (s *Service) delegate(ctx context.Context, w *store.Work, c *store.Case) error {
	for hop := 0; w.Assignee != "" && hop < 3; hop++ {
		u, err := s.S.GetUser(ctx, w.Assignee)
		if err != nil || !u.Away(s.Now()) || u.OOO.Delegate == "" {
			return nil
		}
		d := s.deputy(ctx, u, w, c)
		if d == "" { // the delegate may not do it: back to the role
			if !w.Fixed && w.Role != "" {
				w.Assignee, w.DelegatedFrom, w.Status = "", "", store.WorkOpen
			}
			return nil
		}
		if w.DelegatedFrom == "" {
			w.DelegatedFrom = w.Assignee
		}
		w.Assignee = d
	}
	return nil
}

// ---------------------------------------------------------------- calendar

type businessCal struct {
	c   store.Calendar
	loc *time.Location
}

func (s *Service) calendar(ctx context.Context) businessCal {
	st, err := s.S.GetSettings(ctx)
	bc := businessCal{loc: time.Local}
	if err != nil || st == nil {
		return bc
	}
	bc.c = st.Calendar
	if st.Calendar.TZ != "" {
		if l, err := time.LoadLocation(st.Calendar.TZ); err == nil {
			bc.loc = l
		}
	}
	return bc
}

func hm(s string, def int) int {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return def
	}
	return h*60 + m
}

func (b businessCal) working(t time.Time) bool {
	return contains(intsToStr(b.c.Days), fmt.Sprint(int(t.Weekday()))) && !contains(b.c.Holidays, t.Format("2006-01-02"))
}

// Opening is t during working hours, else the next opening hour: what
// arrives outside them counts as received then.
func (b businessCal) Opening(t time.Time) time.Time {
	if !b.c.Enabled || len(b.c.Days) == 0 {
		return t
	}
	open, end := hm(b.c.Start, 8*60+30), hm(b.c.End, 16*60+30)
	at := t.In(b.loc)
	for i := 0; i < 400; i++ {
		day := time.Date(at.Year(), at.Month(), at.Day()+i, 0, 0, 0, 0, b.loc)
		o := time.Date(at.Year(), at.Month(), at.Day()+i, 0, open, 0, 0, b.loc)
		if !b.working(day) || i == 0 && !at.Before(time.Date(at.Year(), at.Month(), at.Day(), 0, end, 0, 0, b.loc)) {
			continue
		}
		if i == 0 && at.After(o) {
			return t
		}
		return o
	}
	return t
}

// EndOf is the end of the n-th working day after the day of from (that day
// itself does not count).
func (b businessCal) EndOf(from time.Time, n int) time.Time {
	at := from.In(b.loc)
	on := b.c.Enabled && len(b.c.Days) > 0
	end := 24*60 - 1
	if on {
		end = hm(b.c.End, 16*60+30)
	}
	for i := 1; i < 4000; i++ {
		day := time.Date(at.Year(), at.Month(), at.Day()+i, 0, 0, 0, 0, b.loc)
		if on && !b.working(day) || !on && (day.Weekday() == time.Saturday || day.Weekday() == time.Sunday) {
			continue
		}
		if n--; n <= 0 {
			return time.Date(day.Year(), day.Month(), day.Day(), 0, end, 0, 0, b.loc)
		}
	}
	return from
}

// Add returns start + d counted in working time (calendar on) or wall time.
// Durations of whole days (P1D) mean working days of the calendar's length.
func (b businessCal) Add(start time.Time, d time.Duration) time.Time {
	if !b.c.Enabled || len(b.c.Days) == 0 {
		return start.Add(d)
	}
	open, close := hm(b.c.Start, 8*60+30), hm(b.c.End, 16*60+30)
	dayLen := time.Duration(close-open) * time.Minute
	if dayLen <= 0 {
		return start.Add(d)
	}
	// translate calendar days into working days
	days := d / (24 * time.Hour)
	rest := d % (24 * time.Hour)
	remaining := time.Duration(days)*dayLen + rest
	t := start.In(b.loc)
	holidays := map[string]bool{}
	for _, h := range b.c.Holidays {
		holidays[h] = true
	}
	working := func(t time.Time) bool {
		return contains(intsToStr(b.c.Days), fmt.Sprint(int(t.Weekday()))) && !holidays[t.Format("2006-01-02")]
	}
	// on the wall, and not so long after midnight: the clocks may change that night
	at := func(more, min int) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day()+more, 0, min, 0, 0, b.loc)
	}
	for i := 0; i < 3660 && remaining > 0; i++ {
		dayStart := at(0, open)
		dayEnd := at(0, close)
		if !working(t) || !t.Before(dayEnd) {
			t = at(1, open)
			continue
		}
		if t.Before(dayStart) {
			t = dayStart
		}
		avail := dayEnd.Sub(t)
		if remaining <= avail {
			return t.Add(remaining)
		}
		remaining -= avail
		t = at(1, open)
	}
	return t
}

// Calendar is the time a written span after start, by the calendar on the
// wall: a month is the same day of the next one.
func (b businessCal) Calendar(start time.Time, span string) (time.Time, error) {
	x, err := engine.ParseSpan(span)
	return x.After(start.In(b.loc), 1).In(start.Location()), err
}

// Later is the time a written span after start, in working time when the
// calendar is on. Months and years are those on the wall then too; what falls
// outside the working hours is due when they begin.
func (b businessCal) Later(start time.Time, span string) (time.Time, error) {
	if !b.c.Enabled || len(b.c.Days) == 0 {
		return b.Calendar(start, span)
	}
	x, err := engine.ParseSpan(span)
	if err != nil {
		return start, err
	}
	rest := time.Duration(x.Days)*24*time.Hour + x.Clock
	if x.Months != 0 {
		start = engine.Span{Months: x.Months}.After(start.In(b.loc), 1)
		if rest == 0 {
			return b.Opening(start), nil
		}
	}
	return b.Add(start, rest), nil
}

func intsToStr(v []int) []string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = fmt.Sprint(x)
	}
	return out
}

// ---------------------------------------------------------------- SLA

// RunSLA fires goal / deadline escalations of overdue work.
func (s *Service) RunSLA(ctx context.Context) (int, error) {
	if rest, err := s.resting(ctx); rest {
		return 0, err
	}
	n, failed := s.remindRounds(ctx) // what fails here is no reason to forget the deadlines
	m, err := s.mendLeftovers(ctx)
	failed = errors.Join(failed, err)
	if n += m; m > 0 {
		slog.InfoContext(ctx, "work that went to the wrong person after a send-back was put right", "cases", m)
	}
	due, err := s.S.SLADue(ctx, s.Now(), 100)
	if err != nil {
		return n, errors.Join(failed, err)
	}
	for _, w := range due {
		changed, err := s.escalate(ctx, w)
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		if err != nil { // one that cannot be done never holds up the others
			slog.ErrorContext(ctx, "deadline", "case", w.CaseID, "step", w.Node, "tries", w.LateTries+1, "err", err)
			if failed == nil {
				failed = err
			}
			if err := s.lateLater(ctx, w.ID); err != nil {
				failed = errors.Join(failed, err)
			}
		} else if changed {
			n++
		}
	}
	return n, failed
}

// lateLater puts work whose deadline could not be handled off for a while: a
// hundred of them, the oldest, would be found again each time, and the deadlines
// of all the others never came.
func (s *Service) lateLater(ctx context.Context, id string) error {
	return s.tx(ctx, func(ctx context.Context) error {
		w, err := s.S.HoldWork(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		w.LateTries++
		rest := s.Now().Add(backoff(min(w.LateTries+3, 10)))
		w.LateRest = &rest
		return s.S.PutWork(ctx, w)
	})
}

// escalate looks at the work again first: since it was found late somebody may
// have taken it or done it, and what they did stays.
func (s *Service) escalate(ctx context.Context, late *store.Work) (changed bool, err error) {
	err = s.tx(ctx, func(ctx context.Context) error {
		changed = false
		w, err := s.S.HoldWork(ctx, late.ID)
		if errors.Is(err, store.ErrNotFound) || err == nil && w.Status != store.WorkOpen && w.Status != store.WorkClaimed {
			return nil
		}
		if err != nil {
			return err
		}
		changed, err = s.escalateHeld(ctx, w)
		return err
	})
	return changed, err
}

func (s *Service) escalateHeld(ctx context.Context, w *store.Work) (bool, error) {
	now, was := s.Now(), *w
	c, err := s.S.GetCase(ctx, w.CaseID)
	if err != nil {
		return false, err
	}
	var rules []store.Escalation
	if w.Extra != nil {
		rules = extraRules(w)
	} else {
		binds, _ := s.S.GetBindings(ctx, c.VersionID)
		for _, b := range binds {
			if b.NodeID == w.Node {
				rules = b.Escalate
			}
		}
	}
	run := func(at string) {
		ran := false
		for _, e := range rules {
			if e.At != at || timed(e) {
				continue
			}
			ran = true
			s.applyEscalation(ctx, w, e)
		}
		if !ran { // defaults: goal -> remind assignee; deadline -> remind assignee and queue supervisors, raise urgency
			if at == "goal" {
				s.applyEscalation(ctx, w, store.Escalation{At: at, Do: "urgency", Amount: 20})
				s.applyEscalation(ctx, w, store.Escalation{At: at, Do: "notify", Target: "assignee"})
			} else {
				s.applyEscalation(ctx, w, store.Escalation{At: at, Do: "urgency", Amount: 30})
				s.applyEscalation(ctx, w, store.Escalation{At: at, Do: "notify", Target: "assignee"})
				s.applyEscalation(ctx, w, store.Escalation{At: at, Do: "notify", Target: "supervisors"})
				s.lateExtra(ctx, w)
			}
		}
		_ = s.S.AppendEvents(ctx, []store.EventRec{{CaseID: w.CaseID, At: now, Type: "sla." + at, Node: w.Node, Data: map[string]any{"work": w.ID}}})
		if !c.Test {
			s.writeLog(ctx, "sla."+at, fmt.Sprintf("Work item passed its %s: %s", at, w.Name), map[string]any{
				"app": c.App, "case_type": c.ProcessKey, "case": c.Number, "case_id": c.ID, "stage": c.Stage, "step": w.Node, "work": w.ID,
				"assignee": w.Assignee, "queue": w.Queue})
		}
	}
	changed := false
	if w.GoalAt != nil && !w.GoalDone && !w.GoalAt.After(now) {
		run("goal")
		w.GoalDone, changed = true, true
	}
	if w.DueAt != nil && !w.DeadlineDone && !w.DueAt.After(now) {
		run("deadline")
		w.DeadlineDone, changed = true, true
	}
	if w.RemindAt != nil && !w.RemindAt.After(now) {
		s.remind(ctx, c, w, rules)
		changed = true
	}
	if !changed {
		return false, nil
	}
	w.LateTries, w.LateRest = 0, nil
	return true, s.passOn(ctx, &was, w, "")
}

// lateExtra tells who added a task that it is late, unless they heard it as one
// of the others.
func (s *Service) lateExtra(ctx context.Context, w *store.Work) {
	if w.Extra == nil || contains(s.escalationTargets(ctx, w, "assignee"), w.Extra.By) || contains(s.escalationTargets(ctx, w, "supervisors"), w.Extra.By) {
		return
	}
	s.notify(ctx, w.Extra.By, "escalated", fmt.Sprintf("%s · %s — overdue", w.CaseNumber, w.Name), workLink(w))
}

func (s *Service) applyEscalation(ctx context.Context, w *store.Work, e store.Escalation) {
	title := fmt.Sprintf("%s · %s", w.CaseNumber, w.Name)
	kind := map[string]string{"goal": "goal passed", "deadline": "overdue"}[e.At]
	switch e.Do {
	case "urgency":
		w.Urgency += e.Amount
		if w.Urgency > 100 {
			w.Urgency = 100
		}
	case "notify":
		for _, u := range s.escalationTargets(ctx, w, e.Target) {
			s.notify(ctx, u, "escalated", title+" — "+kind, workLink(w))
		}
	case "reassign":
		targets := s.escalationTargets(ctx, w, e.Target)
		if len(targets) > 0 {
			w.Assignee, w.Status = targets[0], store.WorkClaimed
			s.notify(ctx, targets[0], "assigned", title+" — "+kind, workLink(w))
		}
	case "queue":
		w.Assignee, w.Status = "", store.WorkOpen
		w.Role, w.Queue = queuePrefix+e.Target, e.Target
	}
}

func (s *Service) escalationTargets(ctx context.Context, w *store.Work, target string) []string {
	var out []string
	for _, u := range s.escalationPeople(ctx, w, target) {
		if s.mayGet(ctx, u, w, nil) {
			out = append(out, u)
		}
	}
	return out
}

func (s *Service) escalationPeople(ctx context.Context, w *store.Work, target string) []string {
	switch target {
	case "", "assignee":
		if w.Assignee != "" {
			return []string{w.Assignee}
		}
		var out []string
		for _, u := range s.candidates(ctx, w, nil, w.Queue, strings.TrimPrefix(w.Role, queuePrefix), "") {
			out = append(out, u.ID)
		}
		return out
	case "supervisors":
		if w.Queue != "" {
			if q, err := s.S.GetQueue(ctx, w.Queue); err == nil && len(q.Supervisors) > 0 {
				return q.Supervisors
			}
		}
		var out []string
		for _, u := range s.candidates(ctx, nil, nil, "", RoleSupervisor, "") {
			out = append(out, u.ID)
		}
		return out
	default:
		if role, ok := strings.CutPrefix(target, "role:"); ok {
			var out []string
			for _, u := range s.candidates(ctx, nil, nil, "", s.appRole(ctx, w.App, role), "") {
				out = append(out, u.ID)
			}
			return out
		}
		if target == "requester" {
			if c, err := s.S.GetCase(ctx, w.CaseID); err == nil {
				return []string{requesterOf(c)}
			}
			return nil
		}
		return []string{target}
	}
}

// ---------------------------------------------------------------- next / bulk

func sortWork(ws []*store.Work) {
	sort.SliceStable(ws, func(i, j int) bool {
		if ws[i].Urgency != ws[j].Urgency {
			return ws[i].Urgency > ws[j].Urgency
		}
		di, dj := ws[i].DueAt, ws[j].DueAt
		switch {
		case di != nil && dj != nil:
			if !di.Equal(*dj) {
				return di.Before(*dj)
			}
		case di != nil:
			return true
		case dj != nil:
			return false
		}
		if ws[i].CreatedAt.Equal(ws[j].CreatedAt) {
			return ws[i].ID < ws[j].ID // the same order on every page
		}
		return ws[i].CreatedAt.Before(ws[j].CreatedAt)
	})
}

// NextWork claims the most urgent unassigned item from the caller's queues.
func (s *Service) NextWork(ctx context.Context, by Actor) (*store.Work, error) {
	ws, err := s.Inbox(ctx, by, false)
	if err != nil {
		return nil, err
	}
	for _, w := range ws {
		if w.Assignee == by.ID {
			return w, nil // finish what you hold first
		}
	}
	for _, w := range ws {
		if w.Assignee != "" {
			continue
		}
		if got, err := s.Claim(ctx, by, w.ID); err == nil {
			return got, nil
		}
	}
	return nil, store.ErrNotFound
}

// Bulk applies one operation to many work items (supervisor):
// reassign (to user), transfer (to queue or role), release (back to queue), urgency (+/-).
func (s *Service) Bulk(ctx context.Context, by Actor, ids []string, op, target string, amount int) (int, error) {
	if !by.Has(RoleSupervisor) {
		return 0, ErrForbidden
	}
	n := 0
	for _, wid := range ids {
		moved := false
		err := s.tx(ctx, func(ctx context.Context) error {
			moved = false
			w, err := s.S.HoldWork(ctx, wid)
			if err != nil || (w.Status != store.WorkOpen && w.Status != store.WorkClaimed) {
				return err
			}
			if w.Role == "" && (w.Fixed && op == "transfer" || (w.Fixed || w.Extra != nil) && op == "release") {
				return invalid("this work belongs to one person; give it to somebody else by name")
			}
			was := *w
			switch op {
			case "reassign":
				if err := s.handTo(ctx, target, w); err != nil {
					return err
				}
				w.Assignee, w.Status = target, store.WorkClaimed
				_ = s.delegate(ctx, w, nil)
				s.notify(ctx, w.Assignee, "assigned", w.CaseNumber+" · "+w.Name, workLink(w))
			case "transfer":
				w.Assignee, w.Status = "", store.WorkOpen
				if q, err := s.S.GetQueue(ctx, target); err == nil {
					w.Role, w.Queue = queuePrefix+q.Key, q.Key
				} else {
					w.Role, w.Queue = s.appRole(ctx, w.App, target), ""
				}
			case "release":
				w.Assignee, w.Status = "", store.WorkOpen
			case "urgency":
				w.Urgency += amount
				if w.Urgency < 0 {
					w.Urgency = 0
				}
				if w.Urgency > 100 {
					w.Urgency = 100
				}
			default:
				return invalid("unknown bulk operation %q", op)
			}
			if err := s.audit(ctx, by, "work.bulk."+op, "case", w.CaseID, map[string]any{"work": w.ID, "target": target}); err != nil {
				return err
			}
			if w.Extra != nil && op != "urgency" {
				w.Extra.Nobody = nil // looked at again
			}
			moved = true
			return s.passOn(ctx, &was, w, by.ID)
		})
		if err != nil {
			return n, err
		}
		if moved {
			n++
		}
	}
	return n, nil
}

// ---------------------------------------------------------------- notifications

// putWork keeps a piece of work that changed hands or is over, and with it
// what people were told: once somebody has it, nobody else need look for it,
// and who had it before need not either.
func (s *Service) putWork(ctx context.Context, w *store.Work) error {
	if err := s.S.PutWork(ctx, w); err != nil || w.Test {
		return err
	}
	switch w.Status {
	case store.WorkOpen: // nobody has it
		return s.S.SettleNotifications(ctx, workLink(w), []string{"assigned"}, "")
	case store.WorkClaimed:
		return s.S.SettleNotifications(ctx, workLink(w), []string{"queue", "assigned"}, w.Assignee)
	}
	return s.S.SettleNotifications(ctx, workLink(w), []string{"queue", "assigned", "escalated"}, "")
}

// passOn is putWork for work that may wait for a role or a queue again, or for
// another one than before (was): its people are told as they are of new work.
// Who gave it back (by) knows.
func (s *Service) passOn(ctx context.Context, was, w *store.Work, by string) error {
	if err := s.putWork(ctx, w); err != nil || w.Test || w.Status != store.WorkOpen || was.Status == store.WorkOpen && was.Role == w.Role {
		return err
	}
	if err := s.S.SettleNotifications(ctx, workLink(w), []string{"queue"}, ""); err != nil { // of the queue it left
		return err
	}
	s.tellAgain(ctx, w, func(u *store.UserProfile) bool { return u.ID != by })
	return nil
}

// tellAgain tells the people whom to picks that work waits for them again: those
// of its role, which names the queue if it lies in one. Work that was picked out
// of a queue for one person keeps the role of its step, and goes back to that.
func (s *Service) tellAgain(ctx context.Context, w *store.Work, to func(*store.UserProfile) bool) {
	c, err := s.S.GetCase(ctx, w.CaseID)
	if err != nil {
		return
	}
	queue, role := "", w.Role
	if q, ok := strings.CutPrefix(role, queuePrefix); ok {
		queue, role = q, ""
	}
	us := slices.DeleteFunc(s.candidates(ctx, w, c, queue, role, ""), func(u *store.UserProfile) bool { return !to(u) })
	s.notifyAll(ctx, us, "queue", w.CaseNumber+" · "+w.Name, workLink(w))
}

func (s *Service) notify(ctx context.Context, user, kind, title, link string) {
	if user == "" {
		return
	}
	if strings.HasPrefix(user, webPrefix) {
		s.mailVisitor(ctx, user, kind)
		return
	}
	_ = s.S.AddNotification(ctx, s.notice(user, kind, title, link))
	if u, err := s.S.GetUser(ctx, user); err == nil {
		s.mailNotice(ctx, u, kind, title, link)
	}
}

// notifyAll is notify for the people of a role or queue: with hundreds in it
// the case would otherwise wait for two statements for every one of them.
func (s *Service) notifyAll(ctx context.Context, us []*store.UserProfile, kind, title, link string) {
	ns := make([]*store.Notification, len(us))
	for i, u := range us {
		ns[i] = s.notice(u.ID, kind, title, link)
	}
	_ = s.S.AddNotifications(ctx, ns)
	for _, u := range us {
		s.mailNotice(ctx, u, kind, title, link)
	}
}

func (s *Service) notice(user, kind, title, link string) *store.Notification {
	n := &store.Notification{ID: id.New(), User: user, At: s.Now(), Kind: kind, Title: title, Link: link}
	if x, ok := strings.CutPrefix(link, "/a/"); ok {
		n.App, _, _ = strings.Cut(x, "/")
	}
	return n
}

// mailNotice: e-mail goes through the outbox; the notify service delivers it
// with retries.
func (s *Service) mailNotice(ctx context.Context, u *store.UserProfile, kind, title, link string) {
	if u.Email == "" {
		return
	}
	if subject, body, ok := s.mailWords(ctx, mailKind(kind, "other"), "", map[string]string{"title": title, "link": s.webURL(ctx, link), "name": u.Name}); ok {
		_ = s.queueMail(ctx, []string{u.Email}, subject, body, nil)
	}
}

// MailReady says whether e-mail can be sent at all; tests replace it.
var MailReady = func() bool { return os.Getenv("SMTP_HOST") != "" }

var errNoMailer = errors.New("SMTP_HOST not set")

const maxMailAttempts = 8

// RunOutbox delivers pending e-mail, webhook calls and broker events. Failures retry with backoff; after
// maxMailAttempts the message stays as failed for an operator to look at.
// Without SMTP configured, messages are dropped (in-app notifications remain).
func (s *Service) RunOutbox(ctx context.Context, limit int) (int, error) {
	if rest, err := s.resting(ctx); rest {
		return 0, err
	}
	began := time.Now()
	for i := range limit {
		if time.Since(began) > queueTurn {
			return i, nil // others wait for their turn
		}
		// one at a time, as calls are: the messages before it would use up its
		// lease, and another worker would send it as well
		ms, err := s.S.LeaseOutbox(ctx, s.Now(), 2*time.Minute, 1)
		if err != nil {
			return i, err
		}
		if len(ms) == 0 {
			return i, nil
		}
		if err := s.sendOut(ctx, ms[0]); err != nil {
			return i, err
		}
	}
	return limit, nil
}

// sendOut delivers one message and takes it away, or keeps it for another time.
func (s *Service) sendOut(ctx context.Context, m *store.OutboxMsg) error {
	var err error
	var went string
	switch m.Kind {
	case "webhook":
		err = s.deliverWebhook(ctx, m)
	case "event":
		if s.Broker != nil {
			err = s.Broker.Publish(ctx, m.To, []byte(m.Body))
		}
	default:
		look := s.Theme(ctx)
		to, subject, body := s.testMail(ctx, m)
		went = to
		err = Mailer(s.signed(ctx, Mail{ID: m.ID, To: to, Subject: subject, Body: body, HTML: mailPage(look, subject, body), Logo: look.Logo, Files: m.Attachments}))
	}
	switch {
	case err == nil, errors.Is(err, errNoMailer):
		Metrics.MailSent.Add(1)
		if m.Kind == "webhook" {
			s.logDelivery(ctx, m, nil, false)
		}
		if went != "" {
			if err := s.logMail(ctx, m, went, err); err != nil {
				slog.Error("the mail log cannot be written", "error", err) // the mail has left: it must not be sent again
			}
		}
		if err := s.S.DeleteOutbox(ctx, m.ID); err != nil {
			return err
		}
	default:
		m.Attempts++
		m.LastError, m.LeaseUntil = err.Error(), nil
		if m.Attempts >= maxMailAttempts {
			m.Status = "failed"
			Metrics.MailFailed.Add(1)
		} else {
			m.Status, m.NextRunAt = "pending", s.Now().Add(backoff(m.Attempts))
		}
		s.logDelivery(ctx, m, err, m.Status == "failed")
		if err := s.S.PutOutbox(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

// Profile / settings helpers used by the API.

func (s *Service) SaveProfile(ctx context.Context, by Actor, u *store.UserProfile) (*store.UserProfile, error) {
	u.OrgSelf = true // who sends a whole profile has not confirmed the unit
	return s.saveProfile(ctx, by, u, nil)
}

// saveProfile also sets the last day of the account when until is given; who
// sends a whole profile without knowing about it leaves it as it is.
func (s *Service) saveProfile(ctx context.Context, by Actor, u *store.UserProfile, until *string) (*store.UserProfile, error) {
	if u.ID != by.ID && !by.Has(RoleAdmin) && !by.Has(RoleSupervisor) {
		return nil, ErrForbidden
	}
	cur, err := s.S.GetUser(ctx, u.ID)
	if err != nil {
		if !isNotFound(err) {
			return nil, err
		}
		cur = &store.UserProfile{ID: u.ID, Name: u.Name, Active: true}
		defer s.flushIDs(ctx, store.KindUser)
	}
	was, leave := *cur, cur.OOO
	if until != nil && by.Has(RoleAdmin) {
		cur.Until = *until
	}
	switch {
	case by.Has(RoleAdmin):
		if !strings.EqualFold(u.Email, cur.Email) {
			if u.ID != by.ID {
				cur.EmailSelf, cur.EmailProof = false, ""
			} else if !cur.EmailSelf {
				cur.EmailSelf, cur.EmailProof = true, cur.Email
			}
		}
		cur.Name, cur.Email, cur.Skills, cur.Capacity, cur.Active, cur.OOO = firstNonEmpty(u.Name, cur.Name), u.Email, u.Skills, u.Capacity, u.Active, u.OOO
	case by.Has(RoleSupervisor): // the team's work: not who may sign in, nor where their messages go
		if u.ID != by.ID && (u.Active != cur.Active || !strings.EqualFold(u.Email, cur.Email)) {
			return nil, fmt.Errorf("%w: only administrators change e-mail addresses and active accounts", ErrForbidden)
		}
		cur.Name, cur.Skills, cur.Capacity, cur.OOO = firstNonEmpty(u.Name, cur.Name), u.Skills, u.Capacity, u.OOO
	default: // people manage their own absence (their e-mail: RequestEmailChange)
		cur.OOO = u.OOO
	}
	if by.Has(RoleAdmin) && u.Attributes != nil { // attributes drive access rules: admins only
		cur.Attributes = u.Attributes
	}
	if by.Has(RoleAdmin) { // organisation and contact details (one organisation per person)
		cur.OrgSelf = cur.OrgSelf && u.OrgSelf && u.Organization == cur.Organization
		if u.Organization != cur.Organization {
			if u.Organization != "" {
				o, err := s.S.GetOrg(ctx, u.Organization)
				if err != nil {
					return nil, invalid("unknown organisation %q", u.Organization)
				}
				u.Organization = o.Code
			}
			cur.Organization = u.Organization
		}
		cur.Phone, cur.Position, cur.UserType = u.Phone, u.Position, u.UserType
	}
	// roles: administrators set them for built-in accounts (with SSO the sign-in
	// provider's roles replace them on the next request). Internal cm: keys are
	// granted only through the system role mapping.
	if u.Roles != nil && by.Has(RoleAdmin) { // others' saves keep the roles as they are
		roles := []string{}
		for _, r := range cur.Roles { // internal keys already held are kept
			if strings.HasPrefix(r, "cm:") {
				roles = append(roles, r)
			}
		}
		for _, r := range u.Roles {
			if r = strings.TrimSpace(r); r == "" || contains(roles, r) {
				continue
			}
			if strings.HasPrefix(r, "cm:") {
				return nil, invalid("role %q is reserved; map your own role names to system rights under Access → System roles", r)
			}
			roles = append(roles, r)
		}
		cur.Roles = roles
	}
	if cur.OOO != nil && cur.OOO.Delegate == cur.ID {
		return nil, invalid("cannot delegate to yourself")
	}
	if cur.OOO != nil {
		cp := *cur.OOO
		cp.Moved = leave != nil && leave.Moved && sameLeave(leave, &cp)
		cur.OOO = &cp
	}
	if err := s.record(ctx, by, "user.update", "user", u.ID, profileChange(&was, cur), func(ctx context.Context) error {
		if by.Has(RoleAdmin) {
			if err := s.keepAnAdmin(ctx, cur); err != nil {
				return err
			}
		}
		return s.S.PutUser(ctx, cur)
	}); err != nil {
		return nil, err
	}
	if cur.Away(s.Now()) && cur.OOO.Delegate != "" && !cur.OOO.Moved { // leave that starts later: RunStandIns
		if _, err := s.handOver(ctx, cur.ID); err != nil {
			return nil, err
		}
		return s.S.GetUser(ctx, cur.ID)
	}
	return cur, nil
}

func (s *Service) SaveQueue(ctx context.Context, by Actor, q *store.Queue) error {
	if !by.Has(RoleAdmin) && !by.Has(RoleSupervisor) {
		return ErrForbidden
	}
	if !keyPattern.MatchString(q.Key) || q.Name == "" {
		return invalid("queue key (lowercase) and name are required")
	}
	if old, err := s.S.GetQueue(ctx, q.Key); err == nil {
		q.Cursor = old.Cursor
	}
	defer s.flushIDs(ctx, store.KindQueue)
	return s.record(ctx, by, "queue.save", "queue", q.Key, nil, func(ctx context.Context) error { return s.S.PutQueue(ctx, q) })
}

// GeneralSettings are the parts of the settings saved through /api/settings;
// a part that is not sent stays as it is. Every other part (security,
// theme, roles, sign-up, ...) has its own page and its own rules.
type GeneralSettings struct {
	Calendar *store.Calendar     `json:"calendar,omitempty"`
	Files    *store.FileSettings `json:"files,omitempty"`
	// one person may ask for a release and approve it
	SoloPublish *bool `json:"soloPublish,omitempty"`
}

func (s *Service) SaveSettings(ctx context.Context, by Actor, in GeneralSettings) (GeneralSettings, error) {
	if !by.Has(RoleAdmin) {
		return in, ErrForbidden
	}
	parts := []string{}
	if in.Calendar != nil {
		var err error
		if in.Calendar.Holidays, in.Calendar.HolidayNames, err = checkHolidays(in.Calendar.Holidays, in.Calendar.HolidayNames); err != nil {
			return in, err
		}
		parts = append(parts, "calendar")
	}
	if in.Files != nil {
		parts = append(parts, "files")
	}
	detail := map[string]any{"parts": parts}
	if in.SoloPublish != nil {
		detail["parts"], detail["soloPublish"] = append(parts, "soloPublish"), *in.SoloPublish
	}
	err := s.record(ctx, by, "settings.update", "settings", "main", detail, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			if in.Calendar != nil {
				st.Calendar = *in.Calendar
			}
			if in.Files != nil {
				st.Files = in.Files
			}
			if in.SoloPublish != nil {
				st.SoloPublish = *in.SoloPublish
			}
			in.Calendar, in.Files, in.SoloPublish = &st.Calendar, st.Files, &st.SoloPublish
			return nil
		})
	})
	if err != nil {
		return in, err
	}
	return in, nil
}

// GeneralSettings returns what the calendar and file pages show.
func (s *Service) GeneralSettings(ctx context.Context) (GeneralSettings, error) {
	st, err := s.S.GetSettings(ctx)
	if err != nil {
		return GeneralSettings{}, err
	}
	if st == nil {
		st = &store.Settings{}
	}
	return GeneralSettings{Calendar: &st.Calendar, Files: st.Files, SoloPublish: &st.SoloPublish}, nil
}

// WorkableBy lists the ids of open work items the caller may do now
// (assigned to them, or unassigned in one of their roles or queues).
func (s *Service) WorkableBy(ctx context.Context, by Actor, ws []*store.Work) []string {
	roles := s.effectiveRoles(ctx, by)
	out := []string{}
	for _, w := range ws {
		if w.Status != store.WorkOpen && w.Status != store.WorkClaimed {
			continue
		}
		if s.barred(ctx, by.ID, w, nil) {
			continue
		}
		if w.Assignee == by.ID || (w.Assignee == "" && (w.Role == "" && w.Extra == nil || contains(roles, w.Role))) {
			out = append(out, w.ID)
		}
	}
	return out
}
