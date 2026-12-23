package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A person let in for some days is out at that moment; the job then takes
// them off the list and gives their work back.
func TestAccessThatEnds(t *testing.T) {
	r := twoApps(t)
	now := time.Now()
	r.s.Now = func() time.Time { return now }
	tim := r.as("tim")
	until := now.Add(48 * time.Hour)
	save := func(m ...store.AppMember) *store.App {
		a, err := r.s.S.GetApp(r.ctx, "alpha")
		if err != nil {
			t.Fatal(err)
		}
		a, err = r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Access: &store.AppAccess{Roles: []string{"a-staff"}, Members: m}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := save(store.AppMember{User: "tim", Roles: []string{"clerk"}, Until: &until})
	tim = r.as("tim")
	c, w := r.open(tim, "alpha")
	if _, err := r.s.Claim(r.in(tim, "alpha"), tim, w.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := r.s.RunAccessEnds(r.ctx); err != nil || n != 0 {
		t.Fatalf("ended early: %d %v", n, err)
	}

	// the owner goes through the list; an old page cannot confirm a newer one
	if _, err := r.s.ReviewApp(r.ctx, tim, "alpha", a.Rev); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a member reviews the rights: %v", err)
	}
	if _, err := r.s.ReviewApp(r.ctx, designer, "alpha", a.Rev-1); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("a list not seen was confirmed: %v", err)
	}
	if x, err := r.s.ReviewApp(r.ctx, designer, "alpha", a.Rev); err != nil || x.Review == nil || x.Review.By != designer.ID || x.Rev != a.Rev {
		t.Fatalf("%+v %v", x, err)
	}

	now = until
	tim = r.as("tim") // rights as they are at the next call, before the job ran
	if _, err := r.s.EnterApp(r.ctx, tim, "alpha", false); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("still in after the time: %v", err)
	}
	if _, err := r.s.Complete(r.ctx, tim, w.ID, map[string]any{}); err == nil {
		t.Fatal("finished work after the time")
	}
	if n, err := r.s.RunAccessEnds(r.ctx); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	a, _ = r.s.S.GetApp(r.ctx, "alpha")
	if len(a.Access.Members) != 0 {
		t.Fatalf("still on the list: %+v", a.Access.Members)
	}
	ws, _ := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: c.ID})
	if ws[0].Assignee != "" || ws[0].Status != store.WorkOpen {
		t.Fatalf("the work waits for somebody who may not do it: %+v", ws[0])
	}
}
