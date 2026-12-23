package app

// The tree of organisations: an agency belongs to its department, that one to
// its ministry. Rights, imports and the page of organisations ask here who is
// below whom.

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// orgParents gives the parent of every organisation, both as upper-case codes.
type orgParents map[string]string

func parentsOf(all []*store.Organization) orgParents {
	m := make(orgParents, len(all))
	for _, o := range all {
		m[strings.ToUpper(o.Code)] = strings.ToUpper(o.Parent)
	}
	return m
}

// under says that code is top or stands anywhere below it.
func (m orgParents) under(code, top string) bool {
	code, top = strings.ToUpper(code), strings.ToUpper(top)
	if code == "" || top == "" {
		return false
	}
	for n := 0; code != "" && n <= len(m); n++ { // never round and round, whatever is stored
		if code == top {
			return true
		}
		code = m[code]
	}
	return false
}

// loops says that an organisation stands below itself.
func (m orgParents) loops(code string) bool {
	code = strings.ToUpper(code)
	return m.under(m[code], code)
}

func (s *Service) orgTree(ctx context.Context) orgParents {
	return s.orgsBelow.get(s.tenantOf(ctx), 10*time.Second, func() (orgParents, error) {
		all, err := s.S.ListOrgs(ctx)
		return parentsOf(all), err
	})
}

// orgReaches says whether a right over somebody's own organisation covers a
// case of another one: only the same organisation, or with below also every
// one under it.
func (s *Service) orgReaches(ctx context.Context, mine, theirs string, below bool) bool {
	if mine == "" || theirs == "" {
		return false
	}
	return strings.EqualFold(mine, theirs) || below && s.orgTree(ctx).under(theirs, mine)
}

// ownCases says whether an entry limited to the person's own organisation
// covers a case.
func (s *Service) ownCases(ctx context.Context, e store.AccessEntry, c *store.Case, u *store.UserProfile) bool {
	return !e.OwnOrganization || u != nil && s.orgReaches(ctx, u.Organization, c.Organization, e.AndBelow)
}

// checkOrgAttributes cleans the facts an administrator defines.
func checkOrgAttributes(in []store.UserAttribute) ([]store.UserAttribute, error) {
	out, seen := []store.UserAttribute{}, map[string]bool{}
	for _, a := range in {
		a.Key, a.Label = strings.TrimSpace(a.Key), strings.TrimSpace(a.Label)
		if a.Label == "" {
			continue
		}
		if !fieldPattern.MatchString(a.Key) || seen[a.Key] {
			return nil, invalid("the fact %q needs a key of its own", a.Label)
		}
		seen[a.Key] = true
		var opts []string
		for _, o := range a.Options {
			if o = strings.TrimSpace(o); o != "" && !slices.Contains(opts, o) {
				opts = append(opts, o)
			}
		}
		a.Options = opts
		out = append(out, a)
	}
	return out, nil
}

// checkOrgPlace checks the parent and the facts of an organisation against
// the tree it is put into.
func checkOrgPlace(o *store.Organization, tree orgParents, defs []store.UserAttribute, was *store.Organization) error {
	o.Parent = strings.TrimSpace(o.Parent)
	if o.Parent != "" {
		if _, ok := tree[strings.ToUpper(o.Parent)]; !ok {
			return invalid("Belongs to: there is no organisation with this code: %s", o.Parent)
		}
		if tree.loops(o.Code) {
			return invalid("Belongs to: this one is below it already: %s", o.Parent)
		}
	}
	for k, v := range o.Attrs {
		if v = strings.TrimSpace(v); v == "" {
			delete(o.Attrs, k)
			continue
		}
		o.Attrs[k] = v
		if was != nil && was.Attrs[k] == v {
			continue // what it had stays, also when the definition changed since
		}
		i := slices.IndexFunc(defs, func(d store.UserAttribute) bool { return d.Key == k })
		if i < 0 {
			return invalid("unknown fact %q", k)
		}
		if len(defs[i].Options) > 0 && !slices.Contains(defs[i].Options, v) {
			return invalid("%s: is not one of the choices: %s", defs[i].Label, v)
		}
	}
	return nil
}
