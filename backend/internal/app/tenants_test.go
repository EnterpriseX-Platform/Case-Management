package app_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Tenants: only platform administrators manage them; keys are checked; a new
// tenant gets a first administrator; a session belongs to one tenant.
func TestTenants(t *testing.T) {
	ctx := context.Background()
	// tenant definitions are shared by the whole installation: a new key each run
	key := "t" + strings.ToLower(strings.ReplaceAll(id.New(), "-", ""))[:20]
	s := app.New(newStore(t), nil, []byte("x"))
	s.PlatformAdmins = []string{"root@example.org"}
	root := app.Actor{ID: "root@example.org", Roles: []string{app.RoleAdmin}}
	other := app.Actor{ID: "adm@example.org", Roles: []string{app.RoleAdmin}}
	if _, err := s.CreateTenant(ctx, other, store.TenantDef{Key: key, Name: "Acme", AdminEmail: "a@acme.test"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("a tenant administrator created a tenant")
	}
	for _, bad := range []string{"api", "A", "1abc", "admin", "x"} {
		if _, err := s.CreateTenant(ctx, root, store.TenantDef{Key: bad, Name: "N", AdminEmail: "a@acme.test"}); err == nil {
			t.Fatalf("key %q accepted", bad)
		}
	}
	res, err := s.CreateTenant(ctx, root, store.TenantDef{Key: key, Name: "Acme", AdminEmail: "a@acme.test"})
	if err != nil || res.AdminPassword == "" || !s.TenantActive(ctx, key) {
		t.Fatalf("create: %+v %v", res, err)
	}
	if _, err := s.CreateTenant(ctx, root, store.TenantDef{Key: key, Name: "Again", AdminEmail: "b@acme.test"}); err == nil {
		t.Fatal("duplicate key accepted")
	}
	actx := store.WithTenant(ctx, key)
	in, err := s.SignIn(actx, "a@acme.test", res.AdminPassword)
	if err != nil || in.Token == "" || !in.MustChange {
		t.Fatalf("first sign-in: %+v %v", in, err)
	}
	if _, _, err := s.VerifySession(actx, in.Token); err != nil {
		t.Fatalf("session in its tenant: %v", err)
	}
	if _, _, err := s.VerifySession(ctx, in.Token); err == nil {
		t.Fatal("a session of one tenant worked in another")
	}
	if keys := s.TenantKeys(ctx); !contains(keys, key) || len(keys) < 2 {
		t.Fatalf("tenant keys %v", keys)
	}
	if _, err := s.SetTenantActive(ctx, root, key, false); err != nil || s.TenantActive(ctx, key) {
		t.Fatal("suspend")
	}
	for _, x := range s.TenantsFor(ctx, "a@acme.test") {
		if x["key"] == key {
			t.Fatal("suspended tenant offered")
		}
	}
}

// An organisation made while the store kept every account in the home tenant
// has none of its own after the upgrade: the start says so, and creating it
// again gives it its administrator.
func TestTenantWithoutAccounts(t *testing.T) {
	ctx := context.Background()
	key := "t" + strings.ToLower(strings.ReplaceAll(id.New(), "-", ""))[:20]
	s := app.New(newStore(t), nil, []byte("x"))
	s.PlatformAdmins = []string{"root@example.org"}
	root := app.Actor{ID: "root@example.org", Roles: []string{app.RoleAdmin}}
	email := key + "@acme.test"
	for _, d := range []store.TenantDef{{Key: key, Name: "Acme", Active: true, AdminEmail: email}, {Key: "calendar", Name: "C", Active: true}} {
		if err := s.S.(store.Tenants).PutTenantDef(ctx, &d); err != nil {
			t.Fatal(err)
		}
	}
	defer s.SetTenantActive(ctx, root, "calendar", false)
	if err := s.S.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Roles: []string{app.RoleAdmin}, Active: true}); err != nil {
		t.Fatal(err)
	}
	said := strings.Join(s.TenantProblems(ctx), "\n")
	for _, w := range []string{key + " has no account", email + " was made an administrator", "calendar cannot be opened"} {
		if !strings.Contains(said, w) {
			t.Errorf("%q is not told:\n%s", w, said)
		}
	}
	res, err := s.CreateTenant(ctx, root, store.TenantDef{Key: key, Name: "Acme", AdminEmail: email})
	if err != nil {
		t.Fatal(err)
	}
	if in, err := s.SignIn(store.WithTenant(ctx, key), email, res.AdminPassword); err != nil || in.Token == "" {
		t.Fatalf("sign-in: %+v %v", in, err)
	}
	if said := strings.Join(s.TenantProblems(ctx), "\n"); strings.Contains(said, key) {
		t.Fatal(said)
	}
	if _, err := s.CreateTenant(ctx, root, store.TenantDef{Key: key, Name: "Acme", AdminEmail: email}); err == nil {
		t.Fatal("made twice")
	}
}

// The web sends an address that starts with the name of a page to that page:
// no organisation may have such a key.
func TestPageNamesAreReserved(t *testing.T) {
	src, err := os.ReadFile("../../../frontend/src/middleware.ts")
	if err != nil {
		t.Skip("the web is not beside the server")
	}
	s := app.New(store.NewMemory(), nil, []byte("x"))
	s.PlatformAdmins = []string{"root@example.org"}
	n := 0
	for _, set := range regexp.MustCompile(`(?s)const (?:APP|ROOT) = new Set\(\[(.*?)\]`).FindAllSubmatch(src, -1) {
		for _, w := range regexp.MustCompile(`"([^"]*)"`).FindAllSubmatch(set[1], -1) {
			n++
			if _, err := s.CreateTenant(context.Background(), app.Actor{ID: "root@example.org", Roles: []string{app.RoleAdmin}}, store.TenantDef{Key: string(w[1]), Name: "N", AdminEmail: "a@acme.test"}); err == nil {
				t.Errorf("%s is a page and was taken as a key", w[1])
			}
		}
	}
	if n < 20 {
		t.Fatalf("only %d page names found", n)
	}
}
