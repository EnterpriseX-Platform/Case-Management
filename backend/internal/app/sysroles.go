package app

// System rights (admin, supervisor, app designer, version approver) are
// granted by sign-in roles an organisation chooses; the names are not fixed.
// Inside the server the rights are kept as the internal keys cm:admin,
// cm:supervisor, cm:designer and cm:approver, added to a person's roles when
// they sign in. CM_ADMIN_ROLES (comma separated) names admin roles from the
// environment, so the first administrator can be set before any screen.

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// SystemRights lists the rights in display order with their internal keys.
var SystemRights = []struct{ Key, Internal, Label string }{
	{"admin", RoleAdmin, "Administrator"},
	{"supervisor", RoleSupervisor, "Supervisor"},
	{"designer", RoleDesigner, "App designer"},
	{"approver", RoleApprover, "Version approver"},
	{"orgadmin", RoleOrgAdmin, "Organisation administrator"},
	{"auditor", RoleAuditor, "Auditor"},
}

// SystemRoles returns the mapping right -> sign-in role names in use.
func (s *Service) SystemRoles(ctx context.Context) map[string][]string {
	m := s.sysroles.get(s.tenantOf(ctx), 15*time.Second, func() (map[string][]string, error) {
		st, err := s.S.GetSettings(ctx)
		if err != nil {
			return nil, err
		}
		m := map[string][]string{}
		for _, r := range SystemRights {
			m[r.Key] = []string{r.Internal}
		}
		for k, v := range st.SystemRoles {
			if len(v) > 0 {
				m[k] = v
			}
		}
		return m, nil
	})
	if m == nil { // never read: only the built-in names grant rights
		m = map[string][]string{}
		for _, r := range SystemRights {
			m[r.Key] = []string{r.Internal}
		}
	}
	return m
}

func envAdminRoles() []string {
	var out []string
	for _, r := range strings.Split(os.Getenv("CM_ADMIN_ROLES"), ",") {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	return out
}

// ExpandActor adds the internal keys of the system rights a person's
// sign-in roles grant.
func (s *Service) ExpandActor(ctx context.Context, a Actor) Actor {
	m := s.SystemRoles(ctx)
	add := map[string]bool{}
	for _, r := range SystemRights {
		grants := m[r.Key]
		if r.Key == "admin" {
			grants = append(append([]string(nil), grants...), envAdminRoles()...)
		}
		for _, g := range grants {
			if contains(a.Roles, g) {
				add[r.Internal] = true
			}
		}
	}
	out := a
	out.Roles = nil
	for _, r := range a.Roles {
		internal := false
		for _, sr := range SystemRights {
			internal = internal || r == sr.Internal
		}
		internal = internal || strings.HasPrefix(r, appRolePrefix) || strings.HasPrefix(r, queuePrefix)
		if !internal { // internal keys come only from the mapping
			out.Roles = append(out.Roles, r)
		}
	}
	for k := range add {
		if !contains(out.Roles, k) {
			out.Roles = append(out.Roles, k)
		}
	}
	if a.Preview { // only administrators get here: they may name roles of apps
		for _, r := range a.Roles {
			if strings.HasPrefix(r, appRolePrefix) {
				out.Roles = append(out.Roles, r)
			}
		}
		out.Roles = append(out.Roles, s.appRolesOf(ctx, "", a.Roles)...)
		return out
	}
	out.Roles = append(out.Roles, s.appRolesOf(ctx, a.ID, a.Roles)...)
	return out
}

// SaveSystemRoles stores the mapping. The person saving must keep the
// admin right, so nobody can lock the organisation out by mistake.
func (s *Service) SaveSystemRoles(ctx context.Context, by Actor, signInRoles []string, m map[string][]string) (map[string][]string, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	clean := map[string][]string{}
	for _, r := range SystemRights {
		var v []string
		for _, x := range m[r.Key] {
			if x = strings.TrimSpace(x); x != "" && !contains(v, x) {
				v = append(v, x)
			}
		}
		clean[r.Key] = v
	}
	if len(clean["admin"]) == 0 && len(envAdminRoles()) == 0 {
		return nil, invalid("at least one role must grant Administrator")
	}
	keeps := false
	for _, g := range append(clean["admin"], envAdminRoles()...) {
		keeps = keeps || contains(signInRoles, g)
	}
	if !keeps {
		return nil, invalid("you would lose the Administrator right: include one of your own roles")
	}
	if err := s.record(ctx, by, "access.systemroles", "settings", "systemRoles", map[string]any{"roles": clean}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.SystemRoles = clean
			return nil
		})
	}); err != nil {
		return nil, err
	}
	s.sysroles.flush(s.tenantOf(ctx))
	return clean, nil
}

// UserAttributes returns the attributes this organisation defined.
func (s *Service) UserAttributes(ctx context.Context) []store.UserAttribute {
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil && st.UserAttributes != nil {
		return st.UserAttributes
	}
	return []store.UserAttribute{}
}

// SaveUserAttributes defines person attributes (admins only).
func (s *Service) SaveUserAttributes(ctx context.Context, by Actor, attrs []store.UserAttribute) ([]store.UserAttribute, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	seen := map[string]bool{}
	for i := range attrs {
		a := &attrs[i]
		a.Key = strings.TrimSpace(a.Key)
		if !fieldPattern.MatchString(a.Key) || seen[a.Key] {
			return nil, invalid("attribute key %q must be a unique name such as department", a.Key)
		}
		seen[a.Key] = true
		if strings.TrimSpace(a.Label) == "" {
			a.Label = a.Key
		}
	}
	if err := s.record(ctx, by, "settings.attributes", "settings", "userAttributes", map[string]any{"attributes": attrs}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.UserAttributes = attrs
			return nil
		})
	}); err != nil {
		return nil, err
	}
	return attrs, nil
}

// RoleNames are the roles of the organisation that people have, and those
// that were given a name for later.
func (s *Service) RoleNames(ctx context.Context) ([]string, error) {
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for k := range s.RoleTitles(ctx) {
		seen[k] = true
	}
	for _, u := range us {
		for _, x := range u.Roles {
			if !strings.HasPrefix(x, "cm:") && !strings.HasPrefix(x, queuePrefix) && !strings.HasPrefix(x, appRolePrefix) {
				seen[x] = true
			}
		}
	}
	return keysOf(seen), nil
}
