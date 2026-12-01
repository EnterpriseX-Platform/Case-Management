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
