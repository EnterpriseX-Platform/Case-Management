package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestSystemPauseSecretAddresses(t *testing.T) {
	r := twoApps(t)
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	r.s.Now = func() time.Time { return now }
	a, err := r.s.AddServiceAccount(r.ctx, designer, "alpha", app.ServiceAccount{Name: "ERP", Roles: []string{"clerk"}}, 90)
	if err != nil {
		t.Fatal(err)
	}
	opens := func(secret, ip string) bool {
		t.Helper()
		_, _, err := r.s.VerifyService(app.WithOrigin(r.ctx, ip), secret)
		if err != nil && !errors.Is(err, app.ErrForbidden) {
			t.Fatal(err)
		}
		return err == nil
	}
	change := func(in app.SystemChange) *app.ServiceAccount {
		t.Helper()
		x, err := r.s.ChangeServiceAccount(r.ctx, designer, "alpha", a.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		if x.Hash != "" || x.OldHash != "" || x.Secret != "" {
			t.Fatal("the answer gives a secret away")
		}
		return x
	}

	change(app.SystemChange{Paused: ptr(true)})
	if opens(a.Secret, "10.0.0.1") {
		t.Fatal("works while paused")
	}
	if x := change(app.SystemChange{Paused: ptr(false)}); x.Paused != nil || !opens(a.Secret, "10.0.0.1") {
		t.Fatal("does not work after the pause")
	}

	change(app.SystemChange{Addresses: ptr([]string{" 10.1.0.0/16 ", "192.0.2.7", "", "192.0.2.7"})})
	for ip, want := range map[string]bool{"10.1.2.3": true, "192.0.2.7": true, "10.2.0.1": false, "": false} {
		if opens(a.Secret, ip) != want {
			t.Errorf("from %q: %v", ip, !want)
		}
	}
	opens(a.Secret, "198.51.100.9")
	l, _ := r.s.ServiceAccounts(r.ctx, designer, "alpha")
	if len(l[0].Addresses) != 2 || l[0].RefusedFrom != "198.51.100.9" || l[0].LastFrom == "" {
		t.Fatalf("%+v", l[0])
	}
	for _, bad := range []string{"example.test", "0.0.0.0/0", "10.1.0.0/99"} {
		if _, err := r.s.ChangeServiceAccount(r.ctx, designer, "alpha", a.ID, app.SystemChange{Addresses: ptr([]string{bad})}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	change(app.SystemChange{Addresses: ptr([]string{})})

	b, err := r.s.RenewServiceSecret(r.ctx, designer, "alpha", a.ID, 180, 7)
	if err != nil || b.Secret == "" || b.Secret == a.Secret || b.OldHash != "" {
		t.Fatalf("%+v %v", b, err)
	}
	if !opens(a.Secret, "") || !opens(b.Secret, "") {
		t.Fatal("both work for a week")
	}
	now = now.AddDate(0, 0, 8)
	if opens(a.Secret, "") || !opens(b.Secret, "") {
		t.Fatal("after a week only the new one works")
	}
	c, err := r.s.RenewServiceSecret(r.ctx, designer, "alpha", a.ID, 30, 0)
	if err != nil || opens(b.Secret, "") || !opens(c.Secret, "") {
		t.Fatalf("the old one ends at once: %v", err)
	}

	// only the owner of the app, and only through the app
	amy := r.as("amy", "a-staff")
	if _, err := r.s.RenewServiceSecret(r.ctx, amy, "alpha", a.ID, 30, 0); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%v", err)
	}
	if _, err := r.s.ChangeServiceAccount(r.ctx, designer, "beta", a.ID, app.SystemChange{Paused: ptr(true)}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if err := r.s.RevokeServiceAccount(r.ctx, designer, "alpha", a.ID); err != nil || opens(c.Secret, "") {
		t.Fatalf("works after it was ended: %v", err)
	}
	if _, err := r.s.RenewServiceSecret(r.ctx, designer, "alpha", a.ID, 30, 0); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("an ended one comes back: %v", err)
	}
}
