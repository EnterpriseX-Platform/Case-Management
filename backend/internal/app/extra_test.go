package app_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ask makes the case type "ask" with a case model and publishes it.
func (r *wm) ask(t *testing.T, m *app.CaseModel) *store.Version {
	t.Helper()
	_, err := r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"})
	must(t, err)
	v, _, err := r.s.CreateDraft(r.ctx, designer, "ask", askFlow, "", 0)
	must(t, err)
	if m != nil {
		v, err = r.s.PutModel(r.ctx, designer, v.ID, m)
		must(t, err)
	}
	publish(t, r.s, r.ctx, v.ID)
	return v
}

// asked is a case of it that somebody filled in: it waits at "check".
func (r *wm) asked(t *testing.T, by app.Actor) *store.Case {
	t.Helper()
	c, err := r.s.StartCase(r.ctx, by, app.StartInput{ProcessKey: "ask"})
	must(t, err)
	c, err = r.s.Complete(r.ctx, by, inbox(t, r.s, r.ctx, by, c.ID)[0].ID, nil)
	must(t, err)
	return c
}

// refusedAs: the call was refused in these words.
func refusedAs(t *testing.T, err, kind error, words string) {
	t.Helper()
	if !errors.Is(err, kind) || !strings.Contains(err.Error(), words) {
		t.Errorf("want %q, got %v", words, err)
	}
}

func TestSettingsOfAddedTasks(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	_, err := r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"})
	must(t, err)
	v, _, err := r.s.CreateDraft(r.ctx, designer, "ask", askFlow, "", 0)
	must(t, err)
	one := func(change func(x *store.ExtraTemplate)) *app.CaseModel {
		x := store.ExtraTemplate{Key: "legal", Title: "Opinion", Who: store.ExtraWho{Kind: "ask"}, Due: "P2D", Before: "check"}
		change(&x)
		return &app.CaseModel{Extra: &store.ExtraRules{Templates: []store.ExtraTemplate{x}}}
	}
	for _, x := range []struct {
		m     *app.CaseModel
		words string
	}{
		{one(func(x *store.ExtraTemplate) { x.Title = "" }), "task #1 needs a name and a key in lowercase"},
		{one(func(x *store.ExtraTemplate) { x.Key = "Legal" }), "task #1 needs a name and a key in lowercase"},
		{one(func(x *store.ExtraTemplate) { x.Who = store.ExtraWho{} }), "choose who does it"},
		{one(func(x *store.ExtraTemplate) { x.Who = store.ExtraWho{Kind: "role"} }), "choose who does it"},
		{one(func(x *store.ExtraTemplate) { x.Who = store.ExtraWho{Kind: "step", Value: "s"} }), `"s" is not a step somebody does`},
		{one(func(x *store.ExtraTemplate) { x.Before = "nowhere" }), `"nowhere" is not a step somebody does`},
		{one(func(x *store.ExtraTemplate) { x.Before = "fill" }), `the step "fill" cannot wait for a task`},
		{one(func(x *store.ExtraTemplate) { x.Due = "" }), "a step waits for it, so say when it is due"},
		{one(func(x *store.ExtraTemplate) { x.Due = "soon" }), `"soon" is no length of time`},
		{one(func(x *store.ExtraTemplate) { x.Stages = []string{"late"} }), `there is no stage "late"`},
	} {
		_, err := r.s.PutModel(r.ctx, designer, v.ID, x.m)
		refusedAs(t, err, app.ErrInvalid, x.words)
	}
	if _, err := r.s.PutModel(r.ctx, designer, v.ID, one(func(*store.ExtraTemplate) {})); err != nil {
		t.Fatal(err)
	}
}

func TestWhoMayAddATaskAndWhich(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	ann, u1 := r.ofUnit(t, "ann", "LAW", "clerk"), app.Actor{ID: "u1", Roles: []string{"clerk"}}
	other := r.start(t) // of a type that knows nothing of it
	_, err := r.s.AddExtra(r.ctx, boss, other.CaseID, app.ExtraIn{Title: "x"})
	refusedAs(t, err, app.ErrConflict, "tasks cannot be added to cases of this type")

	r.ask(t, &app.CaseModel{Extra: &store.ExtraRules{Free: true, Templates: []store.ExtraTemplate{{Key: "legal", Title: "Opinion", Who: store.ExtraWho{Kind: "step", Value: "fill"}, Due: "P2D", Before: "check"}}}})
	c := r.asked(t, ann)
	// who asked for the case could hold up its own approval
	if _, err := r.s.AddExtra(r.ctx, ann, c.ID, app.ExtraIn{Title: "x"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	seen := u1
	seen.Preview = true
	if _, err := r.s.AddExtra(r.ctx, seen, c.ID, app.ExtraIn{Title: "x"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	past, later := r.now.Add(-time.Hour), r.now.Add(48*time.Hour)
	who := app.ExtraTo{User: "u2"}
	for _, by := range []app.Actor{boss, u1} { // who manages, and who can do the next step
		for _, x := range []struct {
			in    app.ExtraIn
			words string
		}{
			{app.ExtraIn{Who: who}, "write what the task is"},
			{app.ExtraIn{Title: strings.Repeat("x", 201), Who: who}, "the text of the task is too long"},
			{app.ExtraIn{Title: "x"}, "choose one person, role, queue or unit for the task"},
			{app.ExtraIn{Title: "x", Who: app.ExtraTo{User: "u2", Queue: "triage"}}, "choose one person, role, queue or unit for the task"},
			{app.ExtraIn{Title: "x", Who: app.ExtraTo{User: "nobody"}}, "nobody is not known or does not work here any more"},
			{app.ExtraIn{Title: "x", Who: app.ExtraTo{Org: "NOPE"}}, "the unit NOPE is not known or not in use any more"},
			{app.ExtraIn{Title: "x", Who: app.ExtraTo{Role: "sailor"}}, "nobody could do this task"},
			{app.ExtraIn{Title: "x", Who: app.ExtraTo{Queue: "sailors"}}, "nobody could do this task"},
			{app.ExtraIn{Title: "x", Who: who, FormKey: "f"}, `the form "f" is not offered with a task`},
			{app.ExtraIn{Title: "x", Who: who, Key: "other"}, "this task is not offered for the case now"},
			{app.ExtraIn{Title: "x", Who: who, DueAt: &past}, "the time the task is due has passed"},
			{app.ExtraIn{Title: "x", Who: who, Before: "check"}, "a task a step waits for needs a time it is due"},
			{app.ExtraIn{Title: "x", Who: who, Before: "s", DueAt: &later}, "choose a step of this case that somebody does"},
			{app.ExtraIn{Title: "x", Who: who, Before: "fill", DueAt: &later}, "a step of the applicant cannot wait for a task"},
		} {
			_, err := r.s.AddExtra(r.ctx, by, c.ID, x.in)
			refusedAs(t, err, app.ErrInvalid, x.words)
		}
	}

	page, err := r.s.ExtraOf(r.ctx, u1, c.ID)
	must(t, err)
	if !page.May || !page.Free || len(page.Templates) != 1 || page.Templates[0].Who.User != "ann" || page.Templates[0].BeforeName != "Check" || len(page.Steps) != 1 || page.Steps[0].Node != "check" || !page.Steps[0].Now {
		t.Fatalf("%+v", page)
	}
	if page, err = r.s.ExtraOf(r.ctx, ann, c.ID); err != nil || page.May || page.Steps != nil || page.Roles != nil {
		t.Fatalf("%+v %v", page, err)
	}
	if can := r.s.CanDo(r.ctx, u1, c); !can.Extra || can.Reopen {
		t.Fatalf("%+v", can)
	}

	step := inbox(t, r.s, r.ctx, u1, c.ID)[0]
	if _, err := r.s.Complete(r.ctx, u1, step.ID, nil); err != nil {
		t.Fatal(err)
	}
	_, err = r.s.AddExtra(r.ctx, boss, c.ID, app.ExtraIn{Title: "x", Who: who})
	refusedAs(t, err, app.ErrConflict, "the case is closed: no task can be added or answered")
}

// A step waits for its task, and who asked for the case learns only what is
// meant for them.
func TestAStepWaitsForAnAddedTask(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	ann, u1 := r.ofUnit(t, "ann", "LAW", "clerk"), app.Actor{ID: "u1", Roles: []string{"clerk"}}
	v := r.ask(t, &app.CaseModel{Extra: &store.ExtraRules{Free: true}})
	c := r.asked(t, ann)
	step := inbox(t, r.s, r.ctx, u1, c.ID)[0]
	due := r.now.Add(48 * time.Hour)
	w := &store.Work{WorkItem: engine.WorkItem{ID: id.New(), InstanceID: c.ID, Name: "Opinion", Assignee: "u2", UI: engine.UIForm, DueAt: &due}, CaseID: c.ID, Status: store.WorkClaimed, CreatedAt: *r.now,
		Extra: &store.Extra{By: "boss", At: *r.now, Ask: "Is she entitled?", Before: "check", BeforeName: "Check", Version: v.ID}}
	must(t, r.s.S.PutWork(r.ctx, w))

	_, err := r.s.Complete(r.ctx, u1, step.ID, nil)
	refusedAs(t, err, app.ErrConflict, `the step Check waits for the task "Opinion": it has to be finished or taken back first`)
	_, err = r.s.Complete(r.ctx, ann, step.ID, nil)
	refusedAs(t, err, app.ErrConflict, "the step Check waits for a task of the office: it has to be finished first")

	held, err := r.s.HeldBy(r.ctx, u1, step, c)
	if err != nil || len(held) != 1 || held[0].Title != "Opinion" || held[0].DueAt == nil {
		t.Fatalf("%+v %v", held, err)
	}
	if held, err = r.s.HeldBy(r.ctx, ann, step, c); err != nil || len(held) != 1 || held[0].ID != "" || held[0].Title != "" || held[0].DueAt == nil {
		t.Fatalf("%+v %v", held, err)
	}
	if _, _, _, _, err := r.s.OpenWork(r.ctx, ann, w.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if p, err := r.s.ExtraOf(r.ctx, ann, c.ID); err != nil || len(p.List) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	p, err := r.s.ExtraOf(r.ctx, u1, c.ID)
	if err != nil || len(p.List) != 1 || p.List[0].Ask != "Is she entitled?" || p.List[0].Who.User != "u2" || p.List[0].Mine || p.List[0].MayBack {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err = r.s.ExtraOf(r.ctx, boss, c.ID); err != nil || len(p.List) != 1 || !p.List[0].MayBack {
		t.Fatalf("%+v %v", p, err)
	}

	// what only a step can do
	u2 := app.Actor{ID: "u2", Roles: []string{"clerk"}}
	_, err = r.s.SendBack(r.ctx, u2, w.ID, "fill", "again")
	refusedAs(t, err, app.ErrInvalid, "this is an added task, not a step")
	refusedAs(t, r.s.TickPoint(r.ctx, u2, w.ID, "p", true), app.ErrInvalid, "this is an added task, not a step")
	if d, err := r.s.Decide(r.ctx, u2, app.DecideIn{IDs: []string{w.ID}}); err != nil || len(d) != 1 || !strings.Contains(d[0].Error, "this is an added task, not a step") {
		t.Fatalf("%+v %v", d, err)
	}
	_, err = r.s.Complete(r.ctx, u2, w.ID, map[string]any{"_reply": "  "})
	refusedAs(t, err, app.ErrInvalid, "write an answer or add a file")

	_, err = r.s.BackExtra(r.ctx, boss, step.ID, "not needed")
	refusedAs(t, err, app.ErrInvalid, "only an added task can be taken back")
	_, err = r.s.BackExtra(r.ctx, boss, w.ID, " ")
	refusedAs(t, err, app.ErrInvalid, "say why")
	if _, err = r.s.BackExtra(r.ctx, u2, w.ID, "no time"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}

	// answered: the step goes on, and the answer is not for who asked
	at := *r.now
	w.Status, w.CompletedBy, w.CompletedAt = store.WorkDone, "u2", &at
	must(t, r.s.S.PutWork(r.ctx, w))
	must(t, r.s.S.PutDoc(r.ctx, "extraanswer", c.ID+"|"+w.ID, app.ExtraAnswer{Work: w.ID, Reply: "Yes", By: "u2", At: at}))
	if p, err = r.s.ExtraOf(r.ctx, u1, c.ID); err != nil || len(p.List) != 1 || p.List[0].Reply != "Yes" || p.List[0].DoneBy != "u2" {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err = r.s.ExtraOf(r.ctx, ann, c.ID); err != nil || len(p.List) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := r.s.Complete(r.ctx, u1, step.ID, nil); err != nil {
		t.Fatal(err)
	}
}

func freeTasks() *app.CaseModel {
	return &app.CaseModel{Extra: &store.ExtraRules{Free: true}}
}

func (r *wm) task(t *testing.T, by app.Actor, caseID string, in app.ExtraIn) *store.Work {
	t.Helper()
	if in.Title == "" {
		in.Title = "Opinion"
	}
	w, err := r.s.AddExtra(r.ctx, by, caseID, in)
	must(t, err)
	return w
}

// kept is a piece of work as the store has it.
func (r *wm) kept(t *testing.T, id string) *store.Work {
	t.Helper()
	w, err := r.s.S.GetWork(r.ctx, id)
	must(t, err)
	return w
}

// Whoever a task is for is told, finds it, and sees this one case for it, also
// without a role and from another unit; not once it is taken back.
func TestATaskReachesWhoItIsFor(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	must(t, r.s.S.PutOrg(r.ctx, &store.Organization{Code: "LAW", Name: "Legal", Active: true}))
	r.ask(t, freeTasks())
	c := r.asked(t, r.ofUnit(t, "ann", "HR", "clerk"))
	_, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:ask", Level: "view", OwnOrganization: true}}})
	must(t, err)
	hal, lea, tim := r.ofUnit(t, "hal", "law"), r.ofUnit(t, "lea", "LAW", "head"), r.ofUnit(t, "tim", "FIN", "head", "clerk")
	for _, x := range []struct {
		to   app.ExtraTo
		kind string
		who  map[string]bool
	}{
		{app.ExtraTo{User: "hal"}, "assigned", map[string]bool{"hal": true}},
		{app.ExtraTo{Org: "LAW"}, "queue", map[string]bool{"hal": true, "lea": true}},
		{app.ExtraTo{Org: "LAW", Role: "head"}, "queue", map[string]bool{"lea": true}},
	} {
		w := r.task(t, boss, c.ID, app.ExtraIn{Who: x.to})
		for _, by := range []app.Actor{hal, lea, tim} {
			r.reaches(t, by, w, x.who[by.ID])
			if told := r.unread(by.ID, x.kind, w.ID) == 1; told != x.who[by.ID] {
				t.Errorf("%s, task for %+v: told %v", by.ID, x.to, told)
			}
		}
		if _, err := r.s.BackExtra(r.ctx, boss, w.ID, "not needed"); err != nil {
			t.Fatal(err)
		}
		for _, by := range []app.Actor{hal, lea, tim} {
			r.reaches(t, by, w, false)
			if r.unread(by.ID, x.kind, w.ID) != 0 {
				t.Errorf("%s still has to do what was taken back", by.ID)
			}
		}
		if _, err := r.s.Claim(r.ctx, hal, w.ID); err == nil {
			t.Error("taken after it was taken back")
		}
	}

	w := r.task(t, boss, c.ID, app.ExtraIn{Who: app.ExtraTo{Org: "LAW"}})
	must(t, second(r.s.Claim(r.ctx, hal, w.ID)))
	r.reaches(t, hal, w, true)
	r.reaches(t, lea, w, false)
	must(t, second(r.s.Release(r.ctx, hal, w.ID)))
	r.reaches(t, lea, w, true)
	must(t, second(r.s.Reassign(r.ctx, boss, w.ID, "lea", "")))
	r.reaches(t, lea, w, true)
	r.reaches(t, hal, w, false)
	must(t, second(r.s.Complete(r.ctx, lea, w.ID, map[string]any{"_reply": "She is"})))
	if w = r.kept(t, w.ID); w.Status != store.WorkDone || w.CompletedBy != "lea" || r.unread(boss.ID, "extra.done", w.ID) != 1 {
		t.Fatalf("%+v", w)
	}
	if _, err := r.s.BackExtra(r.ctx, boss, w.ID, "too late"); !errors.Is(err, app.ErrConflict) {
		t.Fatal(err)
	}

	// given by name: there is no pool to put it back into
	w = r.task(t, boss, c.ID, app.ExtraIn{Who: app.ExtraTo{User: "hal"}})
	if _, err := r.s.Release(r.ctx, hal, w.ID); !errors.Is(err, app.ErrConflict) {
		t.Fatal(err)
	}
	if _, err := r.s.Bulk(r.ctx, boss, []string{w.ID}, "release", "", 0); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	if w = r.kept(t, w.ID); w.Assignee != "hal" || w.Status != store.WorkClaimed {
		t.Fatalf("%+v", w)
	}
}

func TestTasksInAnApp(t *testing.T) {
	r := twoApps(t)
	for _, code := range []string{"LAW1", "LAW2"} {
		must(t, r.s.S.PutOrg(r.ctx, &store.Organization{Code: code, Name: code, Active: true}))
	}
	v, err := r.s.S.GetVersion(r.ctx, r.v1)
	must(t, err)
	v.Model = freeTasks()
	must(t, r.s.S.PutVersion(r.ctx, v))
	amy, ava := r.as("amy", "a-staff"), r.as("ava", "a-staff")
	in, out := r.ofUnit(t, "ina", "LAW1", "a-staff"), r.ofUnit(t, "ole", "LAW1", "b-staff")
	r.ofUnit(t, "pat", "LAW2", "b-staff")
	c, _ := r.open(amy, "alpha")
	add := func(by app.Actor, to app.ExtraTo) (*store.Work, error) {
		return r.s.AddExtra(r.in(by, "alpha"), by, c.ID, app.ExtraIn{Title: "Opinion", Who: to})
	}
	if _, err := add(amy, app.ExtraTo{User: "ina"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("who asked for the case adds a task: %v", err)
	}
	_, err = add(ava, app.ExtraTo{User: "ole"})
	refusedAs(t, err, app.ErrInvalid, "cannot open these cases in")
	_, err = add(ava, app.ExtraTo{Org: "LAW2"})
	refusedAs(t, err, app.ErrInvalid, "nobody could do this task")

	w, err := add(ava, app.ExtraTo{Org: "LAW1"})
	must(t, err)
	r.reaches(t, in, w, true)
	r.reaches(t, out, w, false)
	// a role of the app; who asked for the case has it too
	w, err = add(ava, app.ExtraTo{Role: "clerk"})
	must(t, err)
	if w.App != "alpha" || w.Role != "a:alpha:clerk" {
		t.Fatalf("%q %q", w.App, w.Role)
	}
	if _, err := r.s.Claim(r.ctx, amy, w.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("who asked for the case takes it: %v", err)
	}
	ws, err := r.s.Inbox(r.ctx, amy, false)
	must(t, err)
	ns, err := r.s.S.ListNotifications(r.ctx, "amy", 100)
	must(t, err)
	if slices.ContainsFunc(ws, func(x *store.Work) bool { return x.ID == w.ID }) || slices.ContainsFunc(ns, func(x *store.Notification) bool { return strings.HasSuffix(x.Link, "/work/"+w.ID) }) {
		t.Fatal("who asked for the case learns of it")
	}
	must(t, second(r.s.Claim(r.ctx, in, w.ID)))

	// the last one who could do it leaves the app: said once, and no more when there is somebody again
	w, err = add(ava, app.ExtraTo{User: "ina"})
	must(t, err)
	r.ofUnit(t, "ina", "LAW1", "b-staff")
	for range 2 {
		must(t, second(r.s.RunStandIns(r.ctx)))
	}
	alone := func() (n int) {
		ns, err := r.s.S.ListNotifications(r.ctx, "ava", 100)
		must(t, err)
		for _, x := range ns {
			if x.Kind == "extra.nobody" && strings.HasSuffix(x.Link, "/work/"+w.ID) {
				n++
			}
		}
		return n
	}
	if r.kept(t, w.ID).Extra.Nobody == nil || alone() != 1 {
		t.Fatalf("nobody can do it, said %d times", alone())
	}
	r.ofUnit(t, "ina", "LAW1", "a-staff")
	must(t, second(r.s.RunStandIns(r.ctx)))
	if r.kept(t, w.ID).Extra.Nobody != nil || alone() != 1 {
		t.Fatal("there is somebody again")
	}
}

// A unit loses its last member: the task does not wait for nobody in silence.
func TestATaskNobodyCanDo(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	must(t, r.s.S.PutOrg(r.ctx, &store.Organization{Code: "LAW", Name: "Legal", Active: true}))
	r.ask(t, freeTasks())
	c := r.asked(t, r.ofUnit(t, "ann", "HR", "clerk"))
	r.ofUnit(t, "hal", "LAW")
	w := r.task(t, boss, c.ID, app.ExtraIn{Who: app.ExtraTo{Org: "LAW"}})
	must(t, second(r.s.RunStandIns(r.ctx)))
	if r.kept(t, w.ID).Extra.Nobody != nil {
		t.Fatal("hal is there")
	}
	put(t, r.s, r.ctx, &store.UserProfile{ID: "hal", Organization: "LAW"})
	for range 2 {
		must(t, second(r.s.RunStandIns(r.ctx)))
	}
	if r.kept(t, w.ID).Extra.Nobody == nil || r.unread(boss.ID, "extra.nobody", w.ID) != 1 {
		t.Fatalf("%+v", r.kept(t, w.ID).Extra)
	}
	must(t, second(r.s.Reassign(r.ctx, boss, w.ID, "u2", "")))
	if w = r.kept(t, w.ID); w.Extra.Nobody != nil || w.Assignee != "u2" {
		t.Fatalf("%+v", w)
	}
}

func TestTasksAreRemindedLateAndHandedOver(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, freeTasks())
	c := r.asked(t, r.ofUnit(t, "ann", "HR", "clerk"))
	u1, u2 := app.Actor{ID: "u1", Roles: []string{"clerk"}}, app.Actor{ID: "u2", Roles: []string{"clerk"}}
	due := r.now.Add(48 * time.Hour)
	w := r.task(t, boss, c.ID, app.ExtraIn{Who: app.ExtraTo{User: "u2"}, DueAt: &due, Remind: 1})
	passes := func(d time.Duration, helper, adder int) {
		t.Helper()
		*r.now = r.now.Add(d)
		must(t, second(r.s.RunSLA(r.ctx)))
		if a, b := r.unread("u2", "escalated", w.ID), r.unread(boss.ID, "escalated", w.ID); a != helper || b != adder {
			t.Fatalf("told %d and %d times, not %d and %d", a, b, helper, adder)
		}
	}
	passes(23*time.Hour, 0, 0)
	passes(2*time.Hour, 1, 0)  // the day before
	passes(24*time.Hour, 2, 1) // late: who added it learns of it too
	passes(24*time.Hour, 2, 1)
	must(t, second(r.s.Complete(r.ctx, u2, w.ID, map[string]any{"_reply": "Yes"})))
	passes(time.Hour, 0, 0)

	// somebody on leave: new tasks and open ones go to the deputy
	put(t, r.s, r.ctx, &store.UserProfile{ID: "u3", Roles: []string{"clerk"}, Active: true, OOO: &store.OutOfOffice{Delegate: "u2"}})
	w = r.task(t, boss, c.ID, app.ExtraIn{Who: app.ExtraTo{User: "u3"}})
	if w.Assignee != "u2" || w.DelegatedFrom != "u3" {
		t.Fatalf("%+v", w)
	}
	put(t, r.s, r.ctx, &store.UserProfile{ID: "u2", Roles: []string{"clerk"}, Active: true, OOO: &store.OutOfOffice{Delegate: "u1"}})
	must(t, second(r.s.RunStandIns(r.ctx)))
	if w = r.kept(t, w.ID); w.Assignee != "u1" || w.DelegatedFrom != "u3" {
		t.Fatalf("%+v", w)
	}
	must(t, second(r.s.Complete(r.ctx, u1, w.ID, map[string]any{"_reply": "Yes"})))
}

// legalCase is a case that waits at "look", opened by c1.
func legalCase(t *testing.T, change func(*store.CaseModel)) (*kit, *store.Case, *store.Version) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}, "wanda": {"lawyer"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	k.form("opinion", `[{"key":"view","label":"View","type":"text"},{"key":"secret","label":"Secret","type":"text","hiddenFor":["officer"]},
		{"key":"code","label":"Code","type":"text","mask":true,"unmaskFor":["lawyer"]},{"key":"paper","label":"Paper","type":"file","hiddenFor":["officer"]}]`)
	m := payModel()
	m.Extra = &store.ExtraRules{Free: true, Forms: []string{"opinion"}}
	if change != nil {
		change(m)
	}
	v := k.publish("pay", payFlow, m, slices.Clone(payBindings)...)
	c := k.start(clerk, "pay", nil)
	k.must(clerk, c.ID, "ask", map[string]any{"title": "Servers"})
	return k, k.get(c.ID), v
}

var (
	wanda       = app.Actor{ID: "wanda", Roles: []string{"lawyer"}}
	payBindings = []store.Binding{{NodeID: "ask", UI: "form", FormKey: "grant"}, {NodeID: "look", UI: "none", Bulk: true}}
)

func (k *kit) task(by app.Actor, caseID string, in app.ExtraIn) *store.Work {
	k.t.Helper()
	if in.Title == "" {
		in.Title = "Legal opinion"
	}
	if in.Who == (app.ExtraTo{}) {
		in.Who.User = "wanda"
	}
	w, err := k.s.AddExtra(k.ctx, by, caseID, in)
	k.ok(err)
	return w
}

func (k *kit) did(caseID, action string) (out []*store.Audit) {
	k.t.Helper()
	as, err := k.s.S.ListAudit(k.ctx, caseID, 0)
	k.ok(err)
	for _, a := range as {
		if a.Action == action {
			out = append(out, a)
		}
	}
	return out
}

func TestWhatAWaitingStepStillDoes(t *testing.T) {
	k, c, _ := legalCase(t, nil)
	w := k.task(officer, c.ID, app.ExtraIn{Before: "look", Due: "P2D"})
	const waits = `the step Check waits for the task "Legal opinion"`
	refusedAs(t, k.do(officer, c.ID, "look", map[string]any{"look_approved": true}), app.ErrConflict, waits)
	look := k.one(c.ID, "look")
	if d, err := k.s.Decide(k.ctx, officer, app.DecideIn{IDs: []string{look.ID}}); err != nil || len(d) != 1 || !strings.Contains(d[0].Error, waits) {
		t.Fatalf("%+v %v", d, err)
	}
	if w.DueAt == nil || k.one(c.ID, "look").Status == store.WorkDone {
		t.Fatal("decided while it waits")
	}

	// sent back it may be; the task stays, and the step waits again
	k.ok(second(k.s.SendBack(k.ctx, officer, look.ID, "ask", "the title is wrong")))
	k.must(clerk, c.ID, "ask", map[string]any{"title": "Two servers"})
	refusedAs(t, k.do(officer, c.ID, "look", map[string]any{"look_approved": true}), app.ErrConflict, waits)
	k.ok(second(k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"_reply": "She is"})))
	if n := len(k.told("officer1", "extra.done")); n != 1 {
		t.Fatalf("who added it was told %d times", n)
	}
	if x := js(k.vars(c.ID)); strings.Contains(x, "_reply") || strings.Contains(x, "She is") {
		t.Fatal("the answer went into the case", x)
	}
	// moved to another step and back, or passed over: nothing holds it, and the tasks end with the case
	w = k.task(officer, c.ID, app.ExtraIn{Before: "look", Due: "P2D"})
	at := func() string { return k.get(c.ID).Instance.Tokens[0].ID }
	k.ok(second(k.s.Move(k.ctx, boss, c.ID, at(), "ask", "again")))
	k.must(clerk, c.ID, "ask", map[string]any{"title": "Servers"})
	if x := k.one(c.ID, ""); x.ID != w.ID || x.Extra.Before != "look" {
		t.Fatalf("%+v", x)
	}
	refusedAs(t, k.do(officer, c.ID, "look", map[string]any{"look_approved": true}), app.ErrConflict, waits)
	k.ok(second(k.s.Skip(k.ctx, boss, c.ID, at(), "decided elsewhere")))
	if k.get(c.ID).Status != "completed" {
		t.Fatal(k.get(c.ID).Status)
	}
	x, err := k.s.S.GetWork(k.ctx, w.ID)
	k.ok(err)
	if x.Status != store.WorkCancelled || x.Extra.BackAt == nil || x.Extra.BackWhy != "" || len(k.told("wanda", "extra.back")) != 1 {
		t.Fatalf("%+v %+v", x, x.Extra)
	}
	if as := k.did(c.ID, "extra.back"); len(as) != 1 || as[0].Data["ended"] != true {
		t.Fatal(js(as))
	}
	_, err = k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"_reply": "Late"})
	if !errors.Is(err, app.ErrConflict) {
		t.Fatal(err)
	}
	p, err := k.s.ExtraOf(k.ctx, officer, c.ID)
	if k.ok(err); len(p.List) != 2 || !slices.ContainsFunc(p.List, func(r app.ExtraRow) bool { return r.Ended }) {
		t.Fatalf("%+v", p.List)
	}

	// given up: the same
	c = k.start(clerk, "pay", nil)
	k.must(clerk, c.ID, "ask", map[string]any{"title": "Servers"})
	w = k.task(officer, c.ID, app.ExtraIn{})
	k.ok(second(k.s.Cancel(k.ctx, boss, c.ID, "not needed")))
	if x, err = k.s.S.GetWork(k.ctx, w.ID); err != nil || x.Status != store.WorkCancelled {
		t.Fatalf("%+v %v", x, err)
	}
}

func TestADecisionOfSeveralWaits(t *testing.T) {
	b := startBuying(t, `{"kind":"vote","rule":"majority","role":"member","decision":"ok"}`, nil)
	b.toGroup()
	due := time.Now().Add(48 * time.Hour)
	x := &store.Work{WorkItem: engine.WorkItem{ID: id.New(), Name: "Opinion", Assignee: "chief", DueAt: &due}, CaseID: b.c.ID, Status: store.WorkClaimed, CreatedAt: time.Now(),
		Extra: &store.Extra{By: "top", At: time.Now(), Before: "group", BeforeName: "Committee"}}
	must(t, b.s.S.PutWork(b.ctx, x))
	w := b.open("group")[0]
	_, err := b.s.Complete(b.ctx, who(w.Assignee), w.ID, map[string]any{"ok": true})
	refusedAs(t, err, app.ErrConflict, "it has to be finished")
	x.Status = store.WorkCancelled
	must(t, b.s.S.PutWork(b.ctx, x))
	must(t, second(b.s.Complete(b.ctx, who(w.Assignee), w.ID, map[string]any{"ok": true})))
}

// A case moved to another version of its flow: the step that waits is known
// by its new name, or does not wait any more; a task keeps the form it was
// added with.
func TestTasksOfAMovedCase(t *testing.T) {
	k, c, v := legalCase(t, nil)
	w := k.task(officer, c.ID, app.ExtraIn{Before: "look", Due: "P2D", FormKey: "opinion"})
	k.form("opinion", `[{"key":"other","label":"Other","type":"text","required":true}]`)
	move := func(flow, to string, mapping map[string]string) *store.Extra {
		t.Helper()
		m := payModel()
		m.Extra = &store.ExtraRules{Free: true, Forms: []string{"opinion"}}
		bs := slices.Clone(payBindings)
		m.Stages[0].Steps, bs[1].NodeID = []string{"ask", to}, to
		n := k.publish("pay", flow, m, bs...)
		res, err := k.s.Migrate(k.ctx, sysAdmin, app.MigrationRequest{From: v.ID, To: n.ID, Mapping: mapping})
		if err != nil || res.OK != 1 {
			t.Fatal(err, js(res))
		}
		v = n
		x, err := k.s.S.GetWork(k.ctx, w.ID)
		k.ok(err)
		return x.Extra
	}
	if x := move(payFlow+" ", "look", nil); x.Before != "look" || x.BeforeName != "Check" {
		t.Fatalf("%+v", x)
	}
	renamed := strings.NewReplacer(`"look"`, `"look2"`, `name="Check"`, `name="Second look"`).Replace(payFlow)
	if x := move(renamed, "look2", map[string]string{"look": "look2"}); x.Before != "look2" || x.BeforeName != "Second look" {
		t.Fatalf("%+v", x)
	}
	refusedAs(t, k.do(officer, c.ID, "look2", map[string]any{"look_approved": true}), app.ErrConflict, "waits for the task")
	own := strings.Replace(renamed, `name="Second look" cm:role="officer"`, `name="Second look" cm:assignee="${initiator}"`, 1)
	if x := move(own, "look2", nil); x.Before != "" || x.BeforeName != "" || len(k.did(c.ID, "extra.free")) != 1 {
		t.Fatalf("a step of who asked for the case waits: %+v", x)
	}
	_, shown, _, _, err := k.s.OpenWork(k.ctx, wanda, w.ID)
	k.ok(err)
	if f, err := k.s.FormOf(k.ctx, app.AskedOn(w, shown).VersionID, "opinion"); err != nil || !strings.Contains(js(f.Schema), `"view"`) {
		t.Fatalf("not the form of then: %v %v", js(f), err)
	}
	if _, err := k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"view": "She is"}); err != nil {
		t.Fatal(err)
	}
	p, err := k.s.ExtraOf(k.ctx, officer, c.ID)
	if k.ok(err); len(p.List) != 1 || p.List[0].Data["view"] != "She is" {
		t.Fatalf("%+v", p.List)
	}
}

// A task added at the moment its step is finished holds it or is refused.
func TestAddingAndFinishingAtOnce(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, freeTasks())
	ann, u1 := r.ofUnit(t, "ann", "HR", "clerk"), app.Actor{ID: "u1", Roles: []string{"clerk"}}
	due := r.now.Add(48 * time.Hour)
	for range 10 {
		c := r.asked(t, ann)
		step := inbox(t, r.s, r.ctx, u1, c.ID)[0]
		var wg sync.WaitGroup
		var added, done error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, added = r.s.AddExtra(r.ctx, boss, c.ID, app.ExtraIn{Title: "Opinion", Who: app.ExtraTo{User: "u2"}, Before: "check", DueAt: &due})
		}()
		go func() {
			defer wg.Done()
			_, done = r.s.Complete(r.ctx, u1, step.ID, nil)
		}()
		wg.Wait()
		if (added == nil) == (done == nil) {
			t.Fatalf("added: %v, finished: %v", added, done)
		}
	}
}

// Whatever people do with a task at once: with the case it is over, and it is
// not open again.
func TestNobodyOpensAnEndedTaskAgain(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, freeTasks())
	ann, u1, u2 := r.ofUnit(t, "ann", "HR", "clerk"), app.Actor{ID: "u1", Roles: []string{"clerk"}}, app.Actor{ID: "u2", Roles: []string{"clerk"}}
	for i := range 8 {
		c := r.asked(t, ann)
		due := r.now.Add(time.Hour)
		w := r.task(t, boss, c.ID, app.ExtraIn{Who: app.ExtraTo{Role: "clerk"}, DueAt: &due})
		*r.now = r.now.Add(2 * time.Hour)
		at := []func(){
			func() { _, _ = r.s.Claim(r.ctx, u1, w.ID) },
			func() { _, _ = r.s.Bulk(r.ctx, boss, []string{w.ID}, "reassign", "u3", 0) },
			func() { _, _ = r.s.Reassign(r.ctx, boss, w.ID, "u1", "") },
			func() { _, _ = r.s.RunSLA(r.ctx) },
			func() { _, _ = r.s.SaveDraft(r.ctx, u2, w.ID, map[string]any{"_reply": "Y"}) },
			[]func(){
				func() { _, _ = r.s.Complete(r.ctx, u2, w.ID, map[string]any{"_reply": "Yes"}) },
				func() { _, _ = r.s.BackExtra(r.ctx, boss, w.ID, "not needed") },
			}[i%2],
			func() { _, _ = r.s.Cancel(r.ctx, boss, c.ID, "not needed") },
		}
		var wg sync.WaitGroup
		for _, f := range at {
			wg.Add(1)
			go func() { defer wg.Done(); f() }()
		}
		wg.Wait()
		if x, err := r.s.S.GetCase(r.ctx, c.ID); err != nil || x.Status == "running" { // it lost against the others
			must(t, err)
			must(t, second(r.s.Cancel(r.ctx, boss, c.ID, "not needed")))
		}
		if x := r.kept(t, w.ID); !x.Over() {
			t.Fatalf("%+v", x)
		}
	}
}
