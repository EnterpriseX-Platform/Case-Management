package app_test

import (
	"context"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Case numbers use the app's short prefix, and Studio test runs count on a
// sequence of their own so real numbering does not skip.
func TestCaseNumberPrefixAndTestSequence(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	p, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "leave-request", Name: "Leave request"})
	if err != nil || p.NumberPrefix != "LEAVE" {
		t.Fatalf("default prefix: %+v %v", p, err)
	}
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "x", Name: "X", NumberPrefix: "bad prefix!"}); err == nil {
		t.Fatal("invalid prefix accepted")
	}
	v, _, err := s.CreateDraft(ctx, designer, "leave-request", blank, "", 2027)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"TEST-LEAVE-2027-00001", "TEST-LEAVE-2027-00002"} {
		c, err := s.StartCase(ctx, designer, app.StartInput{ProcessKey: "leave-request", VersionID: v.ID, FiscalYear: 2027, Test: true})
		if err != nil || c.Number != want {
			t.Fatalf("run %d: %v %v", i, c, err)
		}
	}
	if n, _ := s.S.NextCaseNumber(ctx, "leave-request-2027"); n != 1 {
		t.Fatalf("test runs consumed the real sequence: next=%d", n)
	}
	if p, err = s.UpdateProcess(ctx, designer, "leave-request", store.ProcessDef{NumberPrefix: "lv"}); err != nil || p.NumberPrefix != "LV" || p.Name != "Leave request" {
		t.Fatalf("update: %+v %v", p, err)
	}
	if got := app.DefaultNumberPrefix("", "purchase-request"); got != "PURCHASE" {
		t.Fatal(got)
	}
}

// Saving the lifecycle again keeps the role and form chosen on Screens &
// routing for steps that still exist.
func TestLifecycleSaveKeepsRouting(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "leave", Name: "Leave"}); err != nil {
		t.Fatal(err)
	}
	v, _, _ := s.CreateDraft(ctx, designer, "leave", blank, "", 0)
	l := &app.Lifecycle{Stages: []store.LCStage{
		{Key: "review", Name: "Review", Kind: "primary", Steps: []store.LCStep{{Key: "approve", Name: "Approve", Kind: "approval"}}},
		{Key: "done", Name: "Done", Kind: "resolution"},
	}}
	if _, _, err := s.SaveLifecycle(ctx, designer, v.ID, l); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "approve", UI: "form", Role: "manager", SLA: "P2D"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SaveLifecycle(ctx, designer, v.ID, l); err != nil {
		t.Fatal(err)
	}
	bs, _ := s.S.GetBindings(ctx, v.ID)
	if len(bs) != 1 || bs[0].Role != "manager" || bs[0].SLA != "P2D" {
		t.Fatalf("routing lost: %+v", bs)
	}
}
