package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Tenants: organisations sharing one installation. Each has its own users,
// apps, cases, settings and sign-in; the key is the first URL segment.

var tenantKeyRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,29}$`)

// reservedKeys are first URL segments the platform itself uses.
var reservedKeys = map[string]bool{"api": true, "a": true, "admin": true, "idp": true, "auth": true, "login": true, "signup": true,
	"_next": true, "static": true, "healthz": true, "metrics": true, "platform": true, "default": false,
	"welcome": true, "start": true, "home": true, "work": true, "cases": true, "studio": true, "designer": true, "dashboards": true, "explore": true, "alerts": true, "incidents": true,
	"notifications": true, "news": true, "documents": true, "calendar": true, "ops": true, "profile": true, "my-data": true, "cookies": true, "public": true, "search": true, "look": true, "supervisor": true, "site": true}

// siteWords are first parts of addresses at a domain that belongs to a site
// (SITE_PAGES in frontend/src/lib/siteaddr.ts). An organisation named like
// one could not be told from the page there. Those that exist keep their key.
var siteWords = map[string]bool{"services": true, "track": true, "data": true, "verify": true, "me": true, "privacy": true, "staff": true}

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

// TenantPath is the first part of every page address of the request's
// tenant. The home tenant has one too: a link without it opens whichever
// organisation the browser saw last, or the sign-in page.
func (s *Service) TenantPath(ctx context.Context) string {
	return "/" + firstNonEmpty(s.tenantOf(ctx), s.HomeTenant())
}

// APIPath is the same for addresses of the API ("" = home).
func (s *Service) APIPath(ctx context.Context) string {
	if t := s.tenantOf(ctx); t != "" {
		return "/" + t
	}
	return ""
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
	Modules       []ModuleMade     `json:"modules,omitempty"`
}

// CreateTenant registers a tenant and its first administrator. One that is
// registered but has no account at all gets its administrator the same way:
// before migration 021 the account was written into the home tenant.
//
// The modules are there and in use when it returns (tenantmodules.go). When
// one cannot be used, nothing was created.
func (s *Service) CreateTenant(ctx context.Context, by Actor, in store.TenantDef, modules ...Module) (*NewTenantResult, error) {
	if !s.IsPlatformAdmin(ctx, by) {
		return nil, ErrForbidden
	}
	ts, ok := s.tenantStore()
	if !ok {
		return nil, invalid("this store keeps no tenants")
	}
	in.Key = strings.ToLower(strings.TrimSpace(in.Key))
	if !tenantKeyRe.MatchString(in.Key) || reservedKeys[in.Key] || siteWords[in.Key] || in.Key == s.HomeTenant() || in.Key == store.PlatformTenant {
		return nil, invalid("the key must be 2-30 lowercase letters, digits or dashes, starting with a letter, and not a reserved word")
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, invalid("a tenant needs a name")
	}
	email, err := normEmail(in.AdminEmail)
	if err != nil {
		return nil, err
	}
	t := &store.TenantDef{Key: in.Key, Name: strings.TrimSpace(in.Name), Active: true, AdminEmail: email, CreatedAt: s.Now()}
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	out := &NewTenantResult{Tenant: t, AdminPassword: base64.RawURLEncoding.EncodeToString(b) + "9a"}
	tctx := func(ctx context.Context) context.Context { return store.WithTenant(ctx, t.Key) }
	data := map[string]any{"name": t.Name, "admin": email}
	if len(modules) > 0 {
		var l []string
		for _, m := range modules {
			l = append(l, m.Key+" "+m.Version)
		}
		data["modules"] = l
	}
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "tenant "+t.Key); err != nil { // two clicks on "Create"
			return err
		}
		was, err := ts.GetTenantDef(ctx, t.Key)
		if err != nil && !isNotFound(err) {
			return err
		}
		if was != nil {
			if us, err := s.S.ListUsers(tctx(ctx)); err != nil {
				return err
			} else if len(us) > 0 {
				return conflict("tenant %q exists", t.Key)
			}
		}
		err = s.record(ctx, by, "tenant.create", "tenant", t.Key, data, func(ctx context.Context) error {
			if err := ts.PutTenantDef(ctx, t); err != nil {
				return err
			}
			// the first administrator, inside the new tenant
			ctx = tctx(ctx)
			first := Actor{ID: email, Name: email, Roles: []string{RoleAdmin, RoleDesigner, RoleApprover, RoleSupervisor}}
			if err := s.S.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Name: email, Roles: first.Roles, Active: true}); err != nil {
				return err
			}
			if err := s.setPassword(ctx, email, email, out.AdminPassword, true); err != nil || len(modules) == 0 {
				return err
			}
			var err error
			out.Modules, err = s.beginWith(ctx, first, by.ID, modules)
			return err
		})
		if m, ok := s.S.(interface{ UndoTenant(key string) }); ok && err != nil && was == nil {
			m.UndoTenant(t.Key)
		}
		return err
	})
	s.flushIDs(tctx(ctx), store.KindUser, store.KindProcess, store.KindForm, store.KindScreen, store.KindApp, store.KindDashboard, store.KindReport, store.KindList)
	if err != nil {
		// what was remembered of it on the way was never there
		s.flushApps(tctx(ctx))
		s.titles.flush(t.Key)
		s.sysroles.flush(t.Key)
		return nil, err
	}
	return out, nil
}

// TenantProblems says which active tenants nobody can use, and what to do. It
// is asked at the start: such a tenant looks well in the list.
func (s *Service) TenantProblems(ctx context.Context) []string {
	ts, ok := s.tenantStore()
	if !ok {
		return nil
	}
	list, err := ts.ListTenantDefs(ctx)
	if err != nil {
		return []string{"the organisations cannot be read: " + err.Error()}
	}
	var out []string
	for _, t := range list {
		if !t.Active || t.Key == s.HomeTenant() {
			continue
		}
		if reservedKeys[t.Key] {
			out = append(out, fmt.Sprintf("organisation %s cannot be opened: /%s is a page of the system. Create it under another key and suspend this one", t.Key, t.Key))
			continue
		}
		if us, err := s.S.ListUsers(store.WithTenant(ctx, t.Key)); err != nil || len(us) > 0 {
			continue
		}
		p := fmt.Sprintf("organisation %s has no account, nobody can sign in. Create it again with the same key on the platform page", t.Key)
		home := store.WithTenant(ctx, s.HomeTenant())
		if u, err := s.S.GetUser(home, t.AdminEmail); err == nil && u.Active && contains(u.Roles, RoleAdmin) && !s.IsPlatformAdmin(home, Actor{ID: u.ID, Roles: u.Roles}) {
			p += fmt.Sprintf(". Its first administrator %s was made an administrator of %s: take that role away there if it is not meant", u.ID, s.HomeTenant())
		}
		out = append(out, p)
	}
	return out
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
	return t, s.record(ctx, by, "tenant.active", "tenant", key, map[string]any{"active": active}, func(ctx context.Context) error { return ts.PutTenantDef(ctx, t) })
}

// TenantsFor lists the tenants where an e-mail has an account (the sign-in
// entry on the root address). Only keys and names are returned.
func (s *Service) TenantsFor(ctx context.Context, email string) []map[string]string {
	email = strings.ToLower(strings.TrimSpace(email))
	var out []map[string]string
	if email == "" || isOutside(email) {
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
