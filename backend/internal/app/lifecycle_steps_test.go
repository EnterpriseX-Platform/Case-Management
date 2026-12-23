package app_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func lcDraft(t *testing.T, key string) (*app.Service, context.Context, *store.Version) {
	t.Helper()
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: key, Name: key}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, key, blank, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	return s, ctx, v
}

// Steps marked "at the same time" are all open together; the case goes on when
// every one is done, and one rejection after that decides.
func TestLifecycleStepsAtTheSameTime(t *testing.T) {
	s, ctx, v := lcDraft(t, "side")
	approver := app.Actor{ID: "a1", Roles: []string{"approver"}}
	l := &app.Lifecycle{Stages: []store.LCStage{
		{Key: "ask", Name: "Ask", Kind: "primary", Steps: []store.LCStep{{Key: "fill-in", Name: "Fill in", Kind: "task", Role: "clerk"}}},
		{Key: "check", Name: "Check", Kind: "primary", Steps: []store.LCStep{
			{Key: "legal", Name: "Legal", Kind: "approval", Role: "approver", OnReject: "ask"},
			{Key: "money", Name: "Money", Kind: "approval", Role: "approver", With: true, OnReject: "ask", When: "amount > 100"},
			{Key: "site", Name: "Site", Kind: "task", Role: "clerk", With: true}}},
		{Key: "pay", Name: "Pay", Kind: "primary", Steps: []store.LCStep{{Key: "pay", Name: "Pay", Kind: "task", Role: "clerk"}}},
		{Key: "done", Name: "Done", Kind: "resolution"},
	}}
	if _, _, err := s.SaveLifecycle(ctx, designer, v.ID, l); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "side"})
	if err != nil {
		t.Fatal(err)
	}
	open := func() (out []string) {
		ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
		for _, w := range ws {
			out = append(out, w.Node)
			if (w.Node == "legal" || w.Node == "money") && w.Decision != w.Node+"_approved" {
				t.Fatalf("%s decides %q", w.Node, w.Decision)
			}
		}
		return out
	}
	do(t, s, ctx, clerk, c.ID, "fill_in", map[string]any{"amount": 500.0})
	if got := open(); len(got) != 3 {
		t.Fatalf("open together: %v", got)
	}
	do(t, s, ctx, approver, c.ID, "legal", map[string]any{"legal_approved": true})
	do(t, s, ctx, approver, c.ID, "money", map[string]any{"money_approved": false})
	if got := open(); len(got) != 1 || got[0] != "site" {
		t.Fatalf("waits for the last one: %v", got)
	}
	do(t, s, ctx, clerk, c.ID, "site", nil)
	if got := stageOf(t, s, ctx, c.ID); got != "ask" {
		t.Fatalf("one rejection sends it back, got %s", got)
	}
	// the smaller amount passes over the second approval: its old "no" does not count
	do(t, s, ctx, clerk, c.ID, "fill_in", map[string]any{"amount": 50.0})
	if got := open(); len(got) != 2 {
		t.Fatalf("one is skipped: %v", got)
	}
	do(t, s, ctx, approver, c.ID, "legal", map[string]any{"legal_approved": true})
	do(t, s, ctx, clerk, c.ID, "site", nil)
	if got := stageOf(t, s, ctx, c.ID); got != "pay" {
		t.Fatalf("went to %s", got)
	}
}

// A rejection that leads to one of several steps done together starts all of
// them, because the join waits for each.
func TestLifecycleRejectIntoStepsTogether(t *testing.T) {
	xml, m, _, err := app.GenerateBPMN("p", "P", &app.Lifecycle{Stages: []store.LCStage{
		{Key: "a", Name: "A", Kind: "primary", Steps: []store.LCStep{{Key: "one", Name: "One", Kind: "task"}, {Key: "two", Name: "Two", Kind: "task", With: true},
			{Key: "ok", Name: "OK", Kind: "approval", OnReject: "two"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, `sourceRef="ok_ok" targetRef="one_split"`) || m.Stages[0].Entry != "one_split" {
		t.Fatalf("entry %s\n%s", m.Stages[0].Entry, xml)
	}
}

func TestLifecycleOneCasePerRow(t *testing.T) {
	xml, _, _, err := app.GenerateBPMN("p", "P", &app.Lifecycle{Stages: []store.LCStage{
		{Key: "a", Name: "A", Kind: "primary", Steps: []store.LCStep{{Key: "check", Name: "Check", Kind: "child", CaseType: "vendor-check", Multi: "vendors"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	ps, err := bpmn.ParseString(xml)
	if err != nil {
		t.Fatal(err)
	}
	n := ps[0].Nodes["check"]
	if n.CalledElem != "vendor-check" || n.MultiInstance == nil || n.MultiInstance.Collection != "vendors" {
		t.Fatalf("%+v", n)
	}
}

// What Stages set and then leaves empty is cleared; what was chosen on
// Screens & routing stays.
func TestLifecycleClearsWhatItSet(t *testing.T) {
	s, ctx, v := lcDraft(t, "clear")
	for _, k := range []string{"f1", "f2"} {
		if _, err := s.PutForm(ctx, designer, store.Form{Key: k, Name: k}); err != nil {
			t.Fatal(err)
		}
	}
	save := func(st store.LCStep) store.Binding {
		t.Helper()
		st.Key, st.Name, st.Kind = "sign", "Sign", "approval"
		l := &app.Lifecycle{Stages: []store.LCStage{{Key: "a", Name: "A", Kind: "primary", Steps: []store.LCStep{st}}}}
		if _, _, err := s.SaveLifecycle(ctx, designer, v.ID, l); err != nil {
			t.Fatal(err)
		}
		bs, _ := s.S.GetBindings(ctx, v.ID)
		if len(bs) != 1 {
			t.Fatalf("%+v", bs)
		}
		return bs[0]
	}
	b := save(store.LCStep{Role: "head", SLA: "P3D", Form: "f1", NotSame: []string{"requester"}})
	if b.Role != "head" || b.SLA != "P3D" || b.FormKey != "f1" || b.Route == nil || !reflect.DeepEqual(b.Route.NotSame, []string{"requester"}) {
		t.Fatalf("%+v", b)
	}
	b = save(store.LCStep{})
	if b.Role != "" || b.SLA != "" || b.FormKey != "" || b.Route != nil && len(b.Route.NotSame) > 0 {
		t.Fatalf("not cleared: %+v", b)
	}
	if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "sign", UI: "form", Role: "clerk", FormKey: "f2", Route: &store.Routing{Mode: "queue", Queue: "q", NotSame: []string{"previous"}}}}); err != nil {
		t.Fatal(err)
	}
	b = save(store.LCStep{Name: "x"})
	if b.Role != "clerk" || b.FormKey != "f2" || b.Route == nil || b.Route.Queue != "q" || !reflect.DeepEqual(b.Route.NotSame, []string{"previous"}) {
		t.Fatalf("routing lost: %+v", b)
	}
}

// Saving the stages for another reason does not take back what was chosen on
// Screens & routing; a change of the same thing on the stages does.
func TestLifecycleKeepsLaterRouting(t *testing.T) {
	s, ctx, v := lcDraft(t, "later")
	save := func(st store.LCStep) store.Binding {
		t.Helper()
		st.Key, st.Kind = "sign", "approval"
		l := &app.Lifecycle{Stages: []store.LCStage{{Key: "a", Name: "A", Kind: "primary", Steps: []store.LCStep{st}}}}
		if _, _, err := s.SaveLifecycle(ctx, designer, v.ID, l); err != nil {
			t.Fatal(err)
		}
		bs, _ := s.S.GetBindings(ctx, v.ID)
		if len(bs) != 1 {
			t.Fatalf("%+v", bs)
		}
		return bs[0]
	}
	save(store.LCStep{Name: "Sign", Role: "head", NotSame: []string{"requester"}})
	if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "sign", UI: "external", URL: "https://example.test", Role: "director",
		Route: &store.Routing{NotSame: []string{"requester", "previous"}}}}); err != nil {
		t.Fatal(err)
	}
	b := save(store.LCStep{Name: "Sign it", Role: "head", NotSame: []string{"requester"}})
	if b.Role != "director" || b.UI != "external" || b.URL == "" || len(b.Route.NotSame) != 2 {
		t.Fatalf("routing taken back: %+v %+v", b, b.Route)
	}
	if _, err := s.PutForm(ctx, designer, store.Form{Key: "f", Name: "F"}); err != nil {
		t.Fatal(err)
	}
	b = save(store.LCStep{Name: "Sign it", Role: "clerk", Form: "f", NotSame: []string{"previous"}})
	if b.UI != "form" || b.FormKey != "f" {
		t.Fatalf("the new form is not shown: %+v", b)
	}
	if b.Role != "clerk" || !reflect.DeepEqual(b.Route.NotSame, []string{"previous"}) {
		t.Fatalf("the change on the stages is lost: %+v %+v", b, b.Route)
	}
}
