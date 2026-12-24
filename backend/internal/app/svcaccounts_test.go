package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Another system works in the app its account belongs to, as its roles there
// allow, and nowhere else.
func TestSystemsWorkInOneApp(t *testing.T) {
	r := twoApps(t)
	amy, bob := r.as("amy", "a-staff"), r.as("bob", "b-staff")
	ca, _ := r.open(amy, "alpha")
	cb, _ := r.open(bob, "beta")

	if _, err := r.s.AddServiceAccount(r.ctx, amy, "alpha", app.ServiceAccount{Name: "ERP", Roles: []string{"clerk"}}, 30); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("somebody who does not own the app adds a system: %v", err)
	}
	for _, x := range []struct {
		name string
		role []string
		days int
	}{{"", []string{"clerk"}, 30}, {"ERP", nil, 30}, {"ERP", []string{"cm:admin"}, 30}, {"ERP", []string{"clerk"}, 0}, {"ERP", []string{"clerk"}, 4000}} {
		if _, err := r.s.AddServiceAccount(r.ctx, designer, "alpha", app.ServiceAccount{Name: x.name, Roles: x.role}, x.days); !errors.Is(err, app.ErrInvalid) {
			t.Fatalf("%+v: %v", x, err)
		}
	}
	a, err := r.s.AddServiceAccount(r.ctx, designer, "alpha", app.ServiceAccount{Name: "ERP", Roles: []string{"clerk"}}, 30)
	if err != nil || a.Secret == "" || a.Hash != "" {
		t.Fatalf("%+v %v", a, err)
	}
	l, err := r.s.ServiceAccounts(r.ctx, designer, "alpha")
	if err != nil || len(l) != 1 || l[0].Secret != "" || l[0].Hash != "" {
		t.Fatalf("the list gives secrets away: %+v %v", l, err)
	}

	erp, key, err := r.s.VerifyService(r.ctx, a.Secret)
	if err != nil || key != "alpha" || !app.Reserved(erp.ID) {
		t.Fatalf("%+v %q %v", erp, key, err)
	}
	c, w := r.open(erp, "alpha")
	if c.App != "alpha" {
		t.Fatalf("opened in %q", c.App)
	}
	if _, err := r.s.ViewCase(r.ctx, erp, ca.ID); err != nil {
		t.Fatalf("its role sees all cases of the app: %v", err)
	}
	if _, err := r.s.Claim(r.in(erp, "alpha"), erp, w.ID); err != nil {
		t.Fatalf("its role takes work: %v", err)
	}
	if got := r.s.People(r.ctx, erp.ID)[erp.ID]; got != "ERP" {
		t.Fatalf("shown as %q", got)
	}
	// not another app, and not what belongs to no app
	if _, err := r.s.EnterApp(r.ctx, erp, "beta", false); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("entered beta: %v", err)
	}
	plain, err := r.s.StartCase(r.ctx, app.SystemActor("seed", app.RoleAdmin), app.StartInput{ProcessKey: "intake"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{cb.ID, plain.ID} {
		if _, err := r.s.ViewCase(r.ctx, erp, id); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("opens %s: %v", id, err)
		}
		ws, _ := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: id})
		if _, err := r.s.Claim(r.ctx, erp, ws[0].ID); err == nil {
			t.Fatalf("takes work of %s", id)
		}
	}
	if ws, _ := r.s.Inbox(r.ctx, erp, false); slices.ContainsFunc(ws, func(w *store.Work) bool { return w.App != "alpha" }) {
		t.Fatal("is offered work outside its app")
	}

	// a wrong, ended or old secret opens nothing
	for _, x := range []string{"", "cms_", "cms_alpha." + a.ID + ".x", strings.Replace(a.Secret, "alpha", "beta", 1), a.Secret + "x"} {
		if _, _, err := r.s.VerifyService(r.ctx, x); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("%q: %v", x, err)
		}
	}
	if err := r.s.RevokeServiceAccount(r.ctx, designer, "beta", a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("ended through another app: %v", err)
	}
	now := r.s.Now
	r.s.Now = func() time.Time { return now().AddDate(0, 0, 31) }
	if _, _, err := r.s.VerifyService(r.ctx, a.Secret); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("works after its last day: %v", err)
	}
	r.s.Now = now
	if rows, err := r.s.CaseRows(r.ctx, app.Actor{ID: "x"}, []*store.Case{c}); err != nil || len(rows) != 1 || len(rows[0].Now) != 1 || rows[0].Now[0].Who != "ERP" {
		t.Fatalf("in the list of cases: %+v %v", rows, err)
	}
	if err := r.s.RevokeServiceAccount(r.ctx, designer, "alpha", a.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.s.VerifyService(r.ctx, a.Secret); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("works after it was ended: %v", err)
	}
	// those that ended take no place of new ones
	add := func(key string) *app.ServiceAccount {
		t.Helper()
		x, err := r.s.AddServiceAccount(r.ctx, designer, key, app.ServiceAccount{Name: "N", Roles: []string{"clerk"}}, 30)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for range 50 {
		x := add("alpha")
		if err := r.s.RevokeServiceAccount(r.ctx, designer, "alpha", x.ID); err != nil {
			t.Fatal(err)
		}
	}
	add("alpha")
	// a new app at the address of a deleted one does not let its systems in
	r.app("gamma", "g-staff", "G")
	r.release("gamma")
	old := add("gamma")
	if err := r.s.DeleteApp(r.ctx, sysAdmin, "gamma"); err != nil {
		t.Fatal(err)
	}
	r.app("gamma", "g-staff", "G")
	r.release("gamma")
	if _, _, err := r.s.VerifyService(r.ctx, old.Secret); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("works in the new app: %v", err)
	}
}
