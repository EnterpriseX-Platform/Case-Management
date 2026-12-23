package app

// The roles of an organisation come as keys: from its sign-in, or given to
// people here. What people read is a name the organisation writes beside the
// key; flows, rules and people keep the key, so a name can change at any time.

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const maxRoleTitles = 500

// RoleTitles are the names of the roles of the organisation by their keys.
func (s *Service) RoleTitles(ctx context.Context) map[string]store.Text {
	m := s.titles.get(s.tenantOf(ctx), 15*time.Second, func() (map[string]store.Text, error) {
		st, err := s.S.GetSettings(ctx)
		if err != nil {
			return nil, err
		}
		if st == nil || st.RoleNames == nil {
			return map[string]store.Text{}, nil
		}
		return st.RoleNames, nil
	})
	if m == nil {
		return map[string]store.Text{}
	}
	return m
}

// SaveRoleTitles puts the names; a role without one is read by its key again.
// A role nobody has yet may be named too, so that it can be chosen.
func (s *Service) SaveRoleTitles(ctx context.Context, by Actor, m map[string]store.Text) (map[string]store.Text, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if len(m) > maxRoleTitles {
		return nil, invalid("at most %d roles can have a name", maxRoleTitles)
	}
	clean, whose := map[string]store.Text{}, map[string]string{}
	for k, n := range m {
		k = strings.TrimSpace(k)
		n = store.Text{Th: strings.TrimSpace(n.Th), En: strings.TrimSpace(n.En)}
		if n.String() == "" {
			continue
		}
		if k == "" || utf8.RuneCountInString(k) > 100 || strings.ContainsAny(k, ",\n\x00") || strings.HasPrefix(k, "cm:") || strings.HasPrefix(k, appRolePrefix) || strings.HasPrefix(k, queuePrefix) || strings.HasPrefix(k, "@") {
			return nil, invalid("%q cannot be the code of a role", k)
		}
		for _, x := range []string{n.Th, n.En} {
			if utf8.RuneCountInString(x) > 120 {
				return nil, invalid("the name of the role %q is too long", k)
			}
			if x = strings.ToLower(x); x == "" {
				continue
			}
			// two roles that read the same cannot be told apart when one is chosen
			if o, there := whose[x]; there && o != k {
				return nil, invalid("two roles cannot have the same name: %s", firstNonEmpty(n.Th, n.En))
			}
			whose[x] = k
		}
		clean[k] = n
	}
	if err := s.record(ctx, by, "access.rolenames", "settings", "roleNames", map[string]any{"roles": clean}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.RoleNames = clean
			return nil
		})
	}); err != nil {
		return nil, err
	}
	s.titles.flush(s.tenantOf(ctx))
	return clean, nil
}
