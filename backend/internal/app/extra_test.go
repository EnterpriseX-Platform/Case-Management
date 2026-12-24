package app_test

import (
	"errors"
	"strings"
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
