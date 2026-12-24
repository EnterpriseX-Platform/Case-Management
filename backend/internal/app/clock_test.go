package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestRulesOfTheClock(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	s, ctx := r.s, r.ctx
	r.ask(t, nil)
	must(t, s.S.PutOrg(ctx, &store.Organization{Code: "LAW", Name: "Legal", Active: true}))
	good := app.ClockRule{Name: "Yearly review", On: true, Start: "s", When: app.ClockWhen{Every: "year", Month: 10, Day: 1, At: "08:00"}, Vars: map[string]any{"initiator": "u1", "note": "x"}}
	for _, x := range []struct {
		change func(q *app.ClockRule)
		words  string
	}{
		{func(q *app.ClockRule) { q.Name = " " }, "a rule needs a name"},
		{func(q *app.ClockRule) { q.When.At = "24:00" }, "Yearly review: say when the cases are opened"},
		{func(q *app.ClockRule) { q.When.Every = "day" }, "Yearly review: say when the cases are opened"},
		{func(q *app.ClockRule) { q.When.Month = 13 }, "Yearly review: say when the cases are opened"},
		{func(q *app.ClockRule) { q.When = app.ClockWhen{Every: "once", Date: "2026-11-01", At: "08:00"} }, "Yearly review: the day has passed"},
		{func(q *app.ClockRule) { q.Until = "2026-11-01" }, "Yearly review: the day has passed"},
		{func(q *app.ClockRule) { q.Until = "2027-09-30" }, "Yearly review: the day has passed"},
		{func(q *app.ClockRule) { q.Start = "fill" }, `Yearly review: the start "fill" is not in the version these cases run on`},
		{func(q *app.ClockRule) { q.For = app.ClockFor{Kind: "units"} }, "Yearly review: choose at least one unit"},
		{func(q *app.ClockRule) { q.For = app.ClockFor{Kind: "units", Units: []string{"LAW", "NOPE"}} }, "the unit NOPE is not known or not in use any more"},
		{func(q *app.ClockRule) { q.For = app.ClockFor{Kind: "list", List: "nothing", Field: "note"} }, "Yearly review: choose the list and the answer its rows go into"},
		{func(q *app.ClockRule) { q.Opener = "nobody" }, "nobody is not known or does not work here any more"},
		{func(q *app.ClockRule) { q.App = "nothing" }, "Yearly review: choose the app the cases belong to"},
	} {
		bad := good
		x.change(&bad)
		_, err := s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: []app.ClockRule{bad}})
		refusedAs(t, err, app.ErrInvalid, x.words)
	}
	_, err := s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: make([]app.ClockRule, 41)})
	refusedAs(t, err, app.ErrInvalid, "at most 40 rules")
	if _, err := s.SaveClock(ctx, designer, "ask", app.ClockPlan{Rules: []app.ClockRule{good}}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}

	off := good // what is not finished can be kept as long as it is off
	off.Name, off.On, off.For = "Later", false, app.ClockFor{Kind: "units"}
	p, err := s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: []app.ClockRule{good, off}})
	must(t, err)
	q := p.Rules[0]
	if p.Rev != 1 || q.ID == "" || !q.From.Equal(*r.now) || q.Late != "last" || q.When.Shift != "none" || q.For.Kind != "one" || q.Vars["initiator"] != nil || q.Vars["note"] != "x" || !p.Rules[1].From.IsZero() {
		t.Fatalf("%+v", p)
	}
	_, err = s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: p.Rules})
	refusedAs(t, err, app.ErrConflict, "somebody changed the plan in the meantime: load the page again")

	// it counts from when it was switched on, until its time is another
	began := *r.now
	*r.now = r.now.Add(time.Hour)
	p.Rules[0].Name, p.Rules[0].From = "Review", time.Time{}
	p, err = s.SaveClock(ctx, sysAdmin, "ask", *p)
	must(t, err)
	if p.Rules[0].ID != q.ID || !p.Rules[0].From.Equal(began) {
		t.Fatalf("%+v", p)
	}
	p.Rules[0].When.Day = 2
	p, err = s.SaveClock(ctx, sysAdmin, "ask", *p)
	must(t, err)
	if !p.Rules[0].From.Equal(*r.now) {
		t.Fatalf("%+v", p)
	}

	// what ended meanwhile holds up no change of another rule
	p.Rules[0].For = app.ClockFor{Kind: "units", Units: []string{"LAW"}}
	p, err = s.SaveClock(ctx, sysAdmin, "ask", *p)
	must(t, err)
	must(t, s.S.PutOrg(ctx, &store.Organization{Code: "LAW", Name: "Legal"}))
	p.Rules[1].Name = "Much later"
	p, err = s.SaveClock(ctx, sysAdmin, "ask", *p)
	must(t, err)

	rows, err := s.ClockPlans(ctx, designer)
	must(t, err)
	for _, x := range rows {
		if x.Process == "ask" && (len(x.Rules) != 2 || x.MayEdit || x.Version == nil || len(x.Starts) != 1 || x.Starts[0].Node != "s" || x.Starts[0].Timer) {
			t.Fatalf("%+v", x)
		}
	}
	if _, err := s.ClockPlans(ctx, clerk); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
}

// A day off is moved: whether it has passed is a question of the day it moved to.
func TestADayOffThatHasPassed(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	s, ctx := r.s, r.ctx
	r.ask(t, nil)
	sunday := app.ClockRule{Name: "Sunday", On: true, When: app.ClockWhen{Every: "once", Date: "2026-11-01", At: "20:00", Shift: "after"}}
	p, err := s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: []app.ClockRule{sunday}}) // on Monday afternoon
	must(t, err)
	*r.now = time.Date(2026, 11, 7, 3, 0, 0, 0, time.UTC) // a Saturday
	sunday.Name, sunday.When = "Friday", app.ClockWhen{Every: "once", Date: "2026-11-08", At: "20:00", Shift: "before"}
	_, err = s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rev: p.Rev, Rules: append(p.Rules, sunday)})
	refusedAs(t, err, app.ErrInvalid, "Friday: the day has passed")
}

// A day its cases were opened for is used up, whatever time it gets.
func TestADayComesOnce(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	s, ctx := r.s, r.ctx
	r.ask(t, nil)
	p, err := s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: []app.ClockRule{{Name: "Today", On: true, When: app.ClockWhen{Every: "once", Date: "2026-11-02", At: "16:30"}}}})
	must(t, err)
	*r.now = r.now.Add(time.Hour)
	if n, err := s.RunClock(ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	p.Rules[0].When.At = "18:00"
	_, err = s.SaveClock(ctx, sysAdmin, "ask", *p)
	refusedAs(t, err, app.ErrInvalid, "Today: the day has passed")
	p.Rules[0].When.Date = "2026-11-03"
	must(t, second(s.SaveClock(ctx, sysAdmin, "ask", *p)))
}

func TestWhatTheClockCouldNotOpen(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	s, ctx := r.s, r.ctx
	r.ask(t, nil)
	p, err := s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: []app.ClockRule{{Name: "Monthly", On: true, When: app.ClockWhen{Every: "month", Day: 1, At: "08:00"}}}})
	must(t, err)
	rule := p.Rules[0].ID
	moment := func() (m app.ClockMoment) {
		t.Helper()
		must(t, s.S.GetDoc(ctx, "clockmoment", "ask/"+rule+"/2026-11-01", &m))
		return m
	}
	must(t, s.S.PutDoc(ctx, "clockmoment", "ask/"+rule+"/2026-11-01", app.ClockMoment{Process: "ask", Rule: rule, Day: "2026-11-01", At: *r.now, State: "running", Total: 3, Opened: 1, Failed: 1,
		Targets: []app.ClockTarget{{Code: "LAW", Name: "Legal"}, {Code: "FIN", Name: "Finance"}, {Code: "HR", Name: "Staff"}}}))
	run := func(target, state string) {
		t.Helper()
		x := app.ClockRun{Process: "ask", Rule: rule, Day: "2026-11-01", Target: target, State: state, Number: "7", Error: "why", At: *r.now}
		must(t, s.S.PutDoc(ctx, "clockrun", "ask/"+rule+"/2026-11-01/"+target, x))
		if state == "failed" {
			must(t, s.S.PutDoc(ctx, "clockfail", "ask/"+rule+"/2026-11-01/"+target, x))
		}
	}
	run("LAW", "failed")
	run("HR", "waiting")

	if _, err := s.ClockRuns(ctx, designer, ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	l, err := s.ClockRuns(ctx, boss, "ask")
	if err != nil || len(l) != 1 || l[0].TargetName != "Legal" || l[0].RuleName != "Monthly" || l[0].Name != "Ask" || l[0].Error != "why" {
		t.Fatalf("%+v %v", l, err)
	}
	if x, err := s.ClockRuns(ctx, boss, "intake"); err != nil || len(x) != 0 {
		t.Fatal(x, err)
	}
	id := l[0].ID
	if _, err := s.LeaveClock(ctx, clerk, id, "x"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := s.LeaveClock(ctx, boss, "nothing", "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	_, err = s.LeaveClock(ctx, boss, id, " ")
	refusedAs(t, err, app.ErrInvalid, "say why")
	run("LAW", "done")
	_, err = s.LeaveClock(ctx, boss, id, "x")
	refusedAs(t, err, app.ErrConflict, "this was opened already: 7")
	_, err = s.AgainClock(ctx, boss, id)
	refusedAs(t, err, app.ErrConflict, "this was opened already: 7")
	run("LAW", "failed")
	left, err := s.LeaveClock(ctx, boss, id, "not this year")
	if err != nil || left.State != "left" || left.Why != "not this year" {
		t.Fatalf("%+v %v", left, err)
	}
	if m := moment(); m.Failed != 0 || m.Left != 1 || m.State != "running" {
		t.Fatalf("%+v", m)
	}
	if l, err = s.ClockRuns(ctx, boss, ""); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}

	// a moment that failed as a whole needs a rule that is on; a deleted one ends all
	run("*", "failed")
	l, err = s.ClockRuns(ctx, sysAdmin, "")
	if err != nil || len(l) != 1 || l[0].Target != "*" {
		t.Fatalf("%+v %v", l, err)
	}
	p.Rules[0].On = false
	p, err = s.SaveClock(ctx, sysAdmin, "ask", *p)
	must(t, err)
	_, err = s.AgainClock(ctx, boss, l[0].ID)
	refusedAs(t, err, app.ErrConflict, "switch the rule on first")
	p.Rules = nil
	_, err = s.SaveClock(ctx, sysAdmin, "ask", *p)
	must(t, err)
	_, err = s.AgainClock(ctx, boss, l[0].ID)
	refusedAs(t, err, app.ErrConflict, "this rule is not there any more")
	if m := moment(); m.State != "stopped" {
		t.Fatalf("%+v", m)
	}
	var w app.ClockRun
	must(t, s.S.GetDoc(ctx, "clockrun", "ask/"+rule+"/2026-11-01/HR", &w))
	if w.State != "left" {
		t.Fatalf("%+v", w)
	}
	if l, err = s.ClockRuns(ctx, boss, ""); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
}

// The owner of an app sets rules for that app, and leaves those of others alone.
func TestRulesOfTheClockForAnApp(t *testing.T) {
	ctx := t.Context()
	s := app.New(newStore(t), nil, []byte("x"))
	publicApp(t, s, ctx)
	owner := app.Actor{ID: "owner", Roles: []string{"clerk"}}
	must(t, s.S.PutUser(ctx, &store.UserProfile{ID: "owner", Roles: owner.Roles, Active: true}))
	a, err := s.S.GetApp(ctx, "front")
	must(t, err)
	a.Team = append(a.Team, store.AppDuty{User: "owner", Duty: "owner"})
	must(t, s.S.PutApp(ctx, a))
	s.ForgetApps()
	weekly := app.ClockWhen{Every: "week", Weekday: 1, At: "08:00"}
	p, err := s.SaveClock(ctx, sysAdmin, "ask", app.ClockPlan{Rules: []app.ClockRule{{Name: "Of the office", When: weekly}}})
	must(t, err)
	mine := app.ClockRule{Name: "Of the app", When: weekly, App: "front"}
	bare := mine
	bare.App, bare.On = "", true
	in := *p
	in.Rules = []app.ClockRule{p.Rules[0], bare}
	_, err = s.SaveClock(ctx, owner, "ask", in)
	refusedAs(t, err, app.ErrInvalid, "Of the app: choose the app the cases belong to")
	in.Rules = []app.ClockRule{mine}
	if _, err = s.SaveClock(ctx, owner, "ask", in); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("a rule of the office was deleted", err)
	}
	in.Rules = []app.ClockRule{p.Rules[0], mine}
	if p, err = s.SaveClock(ctx, owner, "ask", in); err != nil || p.Rules[1].App != "front" {
		t.Fatal(p, err)
	}
	if x, err := s.TryClock(ctx, owner, "ask", app.ClockTry{Rule: mine}); err != nil || x.Error != "" || x.Total != 1 || len(x.Moments) != 5 {
		t.Fatalf("%+v %v", x, err)
	}
	if _, err = s.TryClock(ctx, owner, "ask", app.ClockTry{Rule: mine, Open: true}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("somebody who builds nothing opened a test case", err)
	}
	_, err = s.TryClock(ctx, owner, "ask", app.ClockTry{Rule: bare})
	refusedAs(t, err, app.ErrInvalid, "Of the app: choose the app the cases belong to")
	rows, err := s.ClockPlans(ctx, owner)
	if err != nil || len(rows) != 1 || !rows[0].MayEdit || len(rows[0].Apps) != 1 || rows[0].Apps[0].Key != "front" || len(rows[0].Rules) != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
}
