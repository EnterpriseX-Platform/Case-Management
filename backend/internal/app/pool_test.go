package app_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ofUnit is a signed-in person of an organisation.
func (r *wm) ofUnit(t *testing.T, id, code string, roles ...string) app.Actor {
	t.Helper()
	put(t, r.s, r.ctx, &store.UserProfile{ID: id, Name: id, Organization: code, Roles: roles, Active: true})
	return r.s.ExpandActor(r.ctx, app.Actor{ID: id, Roles: roles})
}

func (r *wm) added(t *testing.T, step *store.Work, role string) *store.Work {
	t.Helper()
	w := &store.Work{WorkItem: engine.WorkItem{ID: id.New(), Name: "Opinion", Role: role}, CaseID: step.CaseID, App: step.App, Status: store.WorkOpen, CreatedAt: *r.now,
		Extra: &store.Extra{By: "boss", At: *r.now}}
	if err := r.s.S.PutWork(r.ctx, w); err != nil {
		t.Fatal(err)
	}
	return w
}

// reaches: the work list, the page of the case and the list of cases agree.
func (r *wm) reaches(t *testing.T, by app.Actor, w *store.Work, want bool) {
	t.Helper()
	ws, err := r.s.Inbox(r.ctx, by, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.ContainsFunc(ws, func(x *store.Work) bool { return x.ID == w.ID }); got != want {
		t.Errorf("%s, work for %q: in the work list %v", by.ID, w.Role, got)
	}
	if _, err := r.s.ViewCase(r.ctx, by, w.CaseID); (err == nil) != want {
		t.Errorf("%s, work for %q: opens the case %v", by.ID, w.Role, err)
	}
	l, err := r.s.Cases(r.ctx, by, store.CaseFilter{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.ContainsFunc(l.Cases, func(c *store.Case) bool { return c.ID == w.CaseID }); got != want {
		t.Errorf("%s, work for %q: in the list of cases %v", by.ID, w.Role, got)
	}
}

func TestWorkForAUnit(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	step := r.start(t)
	if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:intake", Level: "view", OwnOrganization: true}}}); err != nil {
		t.Fatal(err)
	}
	plain, head := r.ofUnit(t, "ann", "Law1"), r.ofUnit(t, "hal", "law1", "head", "clerk")
	third := r.ofUnit(t, "tim", "FIN", "head", "clerk")
	for _, x := range []struct {
		role string
		who  map[string]bool
	}{{"org:LAW1", map[string]bool{"ann": true, "hal": true}}, {"org:LAW1|head", map[string]bool{"hal": true}}, {"queue:triage", nil}, {"", nil}} {
		w := r.added(t, step, x.role)
		for _, by := range []app.Actor{plain, head, third} {
			r.reaches(t, by, w, x.who[by.ID])
			if got := slices.Contains(r.s.WorkableBy(r.ctx, by, []*store.Work{w}), w.ID); got != x.who[by.ID] {
				t.Errorf("%s, work for %q: may do it %v", by.ID, x.role, got)
			}
			if x.who[by.ID] {
				continue
			}
			if _, err := r.s.Claim(r.ctx, by, w.ID); !errors.Is(err, app.ErrForbidden) {
				t.Errorf("%s takes work for %q: %v", by.ID, x.role, err)
			}
		}
		w.Status = store.WorkCancelled
		if err := r.s.S.PutWork(r.ctx, w); err != nil {
			t.Fatal(err)
		}
		for _, by := range []app.Actor{plain, head, third} {
			r.reaches(t, by, w, false)
		}
	}
	// taken by somebody of the unit, who sees the case as long as it is not taken back
	w := r.added(t, step, "org:LAW1")
	if _, err := r.s.Claim(r.ctx, plain, w.ID); err != nil {
		t.Fatal(err)
	}
	r.reaches(t, plain, w, true)
	r.reaches(t, head, w, false)
	if ws, err := r.s.Held(r.ctx, head); err != nil || len(ws) != 1 {
		t.Errorf("a colleague sees %d held, %v", len(ws), err)
	}
	if w, _ = r.s.S.GetWork(r.ctx, w.ID); w.Assignee != "ann" {
		t.Fatalf("%+v", w)
	}
	w.Status = store.WorkCancelled
	if err := r.s.S.PutWork(r.ctx, w); err != nil {
		t.Fatal(err)
	}
	r.reaches(t, plain, w, false)
}

// Nobody gets into a unit by naming it as a role of their own.
func TestAUnitIsNoRole(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	by := r.s.ExpandActor(r.ctx, app.Actor{ID: "sly", Roles: []string{"org:LAW1", "clerk"}})
	if by.Has("org:LAW1") || !by.Has("clerk") {
		t.Fatalf("%v", by.Roles)
	}
	if _, err := r.s.SaveRoleTitles(r.ctx, sysAdmin, map[string]store.Text{"org:LAW1": {En: "Law"}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a role may be called like a unit: %v", err)
	}
}

// In an app the people of a unit also have to be let into it.
func TestWorkForAUnitInAnApp(t *testing.T) {
	r := twoApps(t)
	_, step := r.open(r.as("amy", "a-staff"), "alpha")
	in, out := r.ofUnit(t, "ina", "LAW1", "a-staff"), r.ofUnit(t, "ole", "LAW1", "b-staff")
	w := r.added(t, step, "org:LAW1")
	r.reaches(t, in, w, true)
	r.reaches(t, out, w, false)
	if _, err := r.s.Claim(r.ctx, out, w.ID); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("somebody of another app: %v", err)
	}
	if _, err := r.s.Claim(r.ctx, in, w.ID); err != nil {
		t.Error(err)
	}
}
