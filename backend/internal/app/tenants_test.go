package app_test

import (
	"context"
	"errors"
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
