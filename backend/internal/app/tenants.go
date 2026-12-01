package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"regexp"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Tenants: organisations sharing one installation. Each has its own users,
// apps, cases, settings and sign-in; the key is the first URL segment.

var tenantKeyRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,29}$`)

// reservedKeys are first URL segments the platform itself uses.
var reservedKeys = map[string]bool{"api": true, "admin": true, "idp": true, "auth": true, "login": true, "signup": true,
	"_next": true, "static": true, "healthz": true, "metrics": true, "platform": true, "default": false}

func (s *Service) tenantStore() (store.Tenants, bool) {
	t, ok := s.S.(store.Tenants)
	return t, ok
}

// IsPlatformAdmin: an administrator of the home tenant whose e-mail is listed
// in the platform administrators (PLATFORM_ADMINS).
func (s *Service) IsPlatformAdmin(ctx context.Context, by Actor) bool {
	if !by.Has(RoleAdmin) || store.TenantOf(ctx) != "" && store.TenantOf(ctx) != s.HomeTenant() {
		return false
	}
	for _, e := range s.PlatformAdmins {
		if strings.EqualFold(strings.TrimSpace(e), by.ID) {
			return true
		}
	}
	return false
}

// HomeTenant is the tenant the installation started with.
func (s *Service) HomeTenant() string {
	if d, ok := s.S.(interface{ DefaultTenant() string }); ok {
		return d.DefaultTenant()
	}
	return "default"
}

// TenantKeys lists the tenants background work runs for: the home tenant and every active one.
func (s *Service) TenantKeys(ctx context.Context) []string {
	out := []string{s.HomeTenant()}
	if ts, ok := s.tenantStore(); ok {
		list, _ := ts.ListTenantDefs(ctx)
		for _, t := range list {
			if t.Active && t.Key != s.HomeTenant() {
				out = append(out, t.Key)
			}
		}
	}
	return out
}

// TenantActive tells whether a key names a tenant requests may use.
func (s *Service) TenantActive(ctx context.Context, key string) bool {
	if key == s.HomeTenant() {
		return true
	}
	ts, ok := s.tenantStore()
	if !ok {
		return false
	}
	t, err := ts.GetTenantDef(ctx, key)
	return err == nil && t.Active
}

func (s *Service) ListTenants(ctx context.Context, by Actor) ([]*store.TenantDef, error) {
	if !s.IsPlatformAdmin(ctx, by) {
		return nil, ErrForbidden
	}
	ts, ok := s.tenantStore()
	if !ok {
		return nil, invalid("this store keeps no tenants")
	}
	list, err := ts.ListTenantDefs(ctx)
	home := &store.TenantDef{Key: s.HomeTenant(), Name: "Home", Active: true}
	return append([]*store.TenantDef{home}, list...), err
}

// NewTenantResult carries the first administrator's one-time password.
type NewTenantResult struct {
	Tenant        *store.TenantDef `json:"tenant"`
	AdminPassword string           `json:"adminPassword,omitempty"` // shown once; must be changed at first sign-in
}

// CreateTenant registers a tenant and its first administrator.
func (s *Service) CreateTenant(ctx context.Context, by Actor, in store.TenantDef) (*NewTenantResult, error) {
	if !s.IsPlatformAdmin(ctx, by) {
		return nil, ErrForbidden
	}
	ts, ok := s.tenantStore()
	if !ok {
		return nil, invalid("this store keeps no tenants")
	}
	in.Key = strings.ToLower(strings.TrimSpace(in.Key))
	if !tenantKeyRe.MatchString(in.Key) || reservedKeys[in.Key] || in.Key == s.HomeTenant() || in.Key == store.PlatformTenant {
		return nil, invalid("the key must be 2-30 lowercase letters, digits or dashes, starting with a letter, and not a reserved word")
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, invalid("a tenant needs a name")
	}
	email, err := normEmail(in.AdminEmail)
	if err != nil {
		return nil, err
	}
	if _, err := ts.GetTenantDef(ctx, in.Key); err == nil {
		return nil, conflict("tenant %q exists", in.Key)
	}
	t := &store.TenantDef{Key: in.Key, Name: strings.TrimSpace(in.Name), Active: true, AdminEmail: email, CreatedAt: s.Now()}
	if err := ts.PutTenantDef(ctx, t); err != nil {
		return nil, err
	}
	// the first administrator, inside the new tenant
	tctx := store.WithTenant(ctx, t.Key)
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	pw := base64.RawURLEncoding.EncodeToString(b) + "9a"
	if err := s.S.PutUser(tctx, &store.UserProfile{ID: email, Email: email, Name: email, Roles: []string{RoleAdmin, RoleDesigner, RoleApprover, RoleSupervisor}, Active: true}); err != nil {
		return nil, err
	}
	if err := s.setPassword(tctx, email, email, pw, true); err != nil {
		return nil, err
	}
	s.audit(ctx, by, "tenant.create", "tenant", t.Key, map[string]any{"name": t.Name, "admin": email})
	return &NewTenantResult{Tenant: t, AdminPassword: pw}, nil
}

// SetTenantActive suspends or resumes a tenant.
func (s *Service) SetTenantActive(ctx context.Context, by Actor, key string, active bool) (*store.TenantDef, error) {
	if !s.IsPlatformAdmin(ctx, by) {
		return nil, ErrForbidden
	}
	ts, ok := s.tenantStore()
	if !ok {
		return nil, invalid("this store keeps no tenants")
	}
	t, err := ts.GetTenantDef(ctx, key)
	if err != nil {
		return nil, err
	}
	t.Active = active
	s.audit(ctx, by, "tenant.active", "tenant", key, map[string]any{"active": active})
	return t, ts.PutTenantDef(ctx, t)
}

// TenantsFor lists the tenants where an e-mail has an account (the sign-in
// entry on the root address). Only keys and names are returned.
func (s *Service) TenantsFor(ctx context.Context, email string) []map[string]string {
	email = strings.ToLower(strings.TrimSpace(email))
	var out []map[string]string
	if email == "" {
		return out
	}
	names := map[string]string{s.HomeTenant(): s.Theme(ctx).Product}
	if ts, ok := s.tenantStore(); ok {
		list, _ := ts.ListTenantDefs(ctx)
		for _, t := range list {
			if t.Active {
				names[t.Key] = t.Name
			}
		}
	}
	for _, k := range s.TenantKeys(ctx) {
		if _, err := s.S.GetCredential(store.WithTenant(ctx, k), email); err == nil {
			out = append(out, map[string]string{"key": k, "name": names[k]})
		}
	}
	return out
}
