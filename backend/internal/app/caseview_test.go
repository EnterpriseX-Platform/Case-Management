package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Work that lands in a role queue notifies the people of that role.
func TestRoleQueueWorkNotifiesMembers(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	wk := w.start(t)
	if wk.Assignee != "" {
		t.Fatalf("expected unassigned work, got %q", wk.Assignee)
	}
	for _, u := range []string{"u1", "u2", "u3"} {
		ns, _ := w.s.S.ListNotifications(w.ctx, u, 10)
		if len(ns) != 1 || ns[0].Link != "/work/"+wk.ID {
			t.Fatalf("%s notifications: %+v", u, ns)
		}
	}
	if ns, _ := w.s.S.ListNotifications(w.ctx, "boss", 10); len(ns) != 0 {
		t.Fatal("non-member notified")
	}
}

// Once somebody has the work, or it is over, nobody is told of it any more.
func TestNoticesOfWorkThatIsTakenAreRead(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	unread := func(user string) (n int) {
		ns, _ := w.s.S.ListNotifications(w.ctx, user, 10)
		for _, x := range ns {
			if !x.Read {
				n++
			}
		}
		return
	}
	one, two := w.start(t), w.start(t)
	if unread("u1") != 2 || unread("u2") != 2 {
		t.Fatal(unread("u1"), unread("u2"))
	}
	if _, err := w.s.Claim(w.ctx, app.Actor{ID: "u1", Roles: []string{"clerk"}}, one.ID); err != nil {
		t.Fatal(err)
	}
	if unread("u1") != 1 || unread("u2") != 1 {
		t.Fatal("work somebody has taken is still told", unread("u1"), unread("u2"))
	}
	if _, err := w.s.Reassign(w.ctx, app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}, two.ID, "u3", ""); err != nil {
		t.Fatal(err)
	}
	if unread("u2") != 0 || unread("u3") != 1 { // u3 has it now and was told so
		t.Fatal(unread("u2"), unread("u3"))
	}
	if _, err := w.s.Cancel(w.ctx, app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}, two.CaseID, "no"); err != nil {
		t.Fatal(err)
	}
	if unread("u3") != 0 {
		t.Fatal("work that is over is still told")
	}
}

// A step without its own deadline is due when its stage is; untitled cases get type name and date.
func TestStepInheritsStageDeadlineAndDefaultTitle(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	s.E.Now = s.Now
	s.CreateProcess(ctx, designer, store.ProcessDef{Key: "intake", Name: "Intake"})
	v, _, _ := s.CreateDraft(ctx, designer, "intake", oneStep, "", 2027)
	if _, err := s.PutModel(ctx, designer, v.ID, &store.CaseModel{Stages: []store.Stage{{Key: "review", Name: "Review", Kind: "primary", Steps: []string{"triage"}, SLA: "P3D"}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.S.PutForm(ctx, &store.Form{Key: "f", Schema: map[string]any{"fields": []any{
		map[string]any{"key": "days", "label": "Days off", "type": "number"},
		map[string]any{"key": "caseNumber", "label": "No", "type": "text"},
		map[string]any{"key": "hdr", "type": "section"},
	}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "triage", FormKey: "f"}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "intake", FiscalYear: 2027})
	if err != nil {
		t.Fatal(err)
	}
	if c.Title != "Intake 2026-11-02" {
		t.Fatalf("title %q", c.Title)
	}
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	if ws[0].DueAt == nil || !ws[0].DueAt.Equal(now.Add(72*time.Hour)) {
		t.Fatalf("due %v", ws[0].DueAt)
	}
	// stage-only model: case data labels come from the step forms, without system values
	pv, _ := s.S.GetVersion(ctx, v.ID)
	fs := s.CaseFields(ctx, pv)
	if len(fs) != 1 || fs[0].Key != "days" || fs[0].Label != "Days off" {
		t.Fatalf("fields %+v", fs)
	}
}
