package app

// Who can be chosen as the doer of a step: roles of the organisation and roles
// of apps, by the names people know them by.

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// DoerRole is one role to choose. Key goes into the flow.
type DoerRole struct {
	Key    string    `json:"key"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`   // org | app
	People int       `json:"people"` // who would get the work now
	Apps   []DoerApp `json:"apps,omitempty"`
}

type DoerApp struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Part bool   `json:"part"` // the micro app is in it
}

// appRoles are the roles of an app as it is and as it is being changed.
func appRoles(a *store.App, la *liveApp) []store.AppRole {
	out := slices.Clone(a.Draft.Roles)
	if la != nil {
		for _, r := range la.content.Roles {
			if !slices.ContainsFunc(out, func(x store.AppRole) bool { return x.Key == r.Key }) {
				out = append(out, r)
			}
		}
	}
	return out
}

func appHas(a *store.App, la *liveApp, process string) bool {
	return process != "" && (la != nil && la.parts[process] != nil || slices.ContainsFunc(a.Draft.Parts, func(p store.AppPart) bool { return p.Process == process }))
}

// DoerRoles are the roles a step of a micro app can go to; process may be empty.
func (s *Service) DoerRoles(ctx context.Context, process string) ([]DoerRole, error) {
	apps, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.S.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	users := slices.DeleteFunc(slices.Clone(all), func(u *store.UserProfile) bool { return !u.Works(now) })
	at, out := map[string]int{}, []DoerRole{}
	live := s.liveApps(ctx)
	for _, a := range apps {
		la, name := live[a.Key], a.Draft.Name.String()
		if la != nil {
			name = firstNonEmpty(la.content.Name.String(), name)
		}
		for _, r := range appRoles(a, la) {
			i, ok := at[r.Key]
			if !ok {
				i, at[r.Key] = len(out), len(out)
				out = append(out, DoerRole{Key: r.Key, Name: firstNonEmpty(r.Name.String(), r.Key), Kind: "app"})
			}
			x := &out[i]
			x.Apps = append(x.Apps, DoerApp{Key: a.Key, Name: firstNonEmpty(name, a.Key), Part: appHas(a, la, process)})
			n := 0
			for _, u := range users {
				if m := memberOf(a, u.ID, now); invited(a, u.ID, u.Roles, now) && (intersects(r.Roles, u.Roles) || m != nil && contains(m.Roles, r.Key)) {
					n++
				}
			}
			x.People = max(x.People, n)
		}
	}
	org, err := s.RoleNames(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range org {
		if i, ok := at[k]; ok && slices.ContainsFunc(out[i].Apps, func(a DoerApp) bool { return a.Part }) {
			continue // the flow means the role of the app
		} else if ok {
			out[i].Kind = "org"
			out[i].Apps = nil
			out[i].Name = s.roleName(ctx, k)
			out[i].People = 0
		} else {
			at[k] = len(out)
			out = append(out, DoerRole{Key: k, Name: s.roleName(ctx, k), Kind: "org"})
		}
		x := &out[at[k]]
		for _, u := range users {
			if contains(u.Roles, k) {
				x.People++
			}
		}
	}
	rank := func(r DoerRole) int {
		switch {
		case r.Kind == "org":
			return 1
		case slices.ContainsFunc(r.Apps, func(a DoerApp) bool { return a.Part }):
			return 0
		}
		return 2
	}
	slices.SortFunc(out, func(a, b DoerRole) int { return cmp.Or(rank(a)-rank(b), strings.Compare(a.Name, b.Name)) })
	return out, nil
}

// DoersOf is DoerRoles for who builds a version.
func (s *Service) DoersOf(ctx context.Context, by Actor, versionID string) ([]DoerRole, error) {
	if !by.Has(RoleDesigner) && !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	return s.DoerRoles(ctx, v.ProcessKey)
}

// peopleIn is how many people have a role as a flow names it.
func (s *Service) peopleIn(ctx context.Context, process, role string) int {
	rs, err := s.DoerRoles(ctx, process)
	if err != nil {
		return 0
	}
	for _, r := range rs {
		if r.Key == role {
			return r.People
		}
	}
	return 0
}

// rolesOfApps says that an app using the case type has this role itself, also
// one that is still being put together. For a case type in no app yet, any
// app with the role: it may be meant for that one.
func (s *Service) rolesOfApps(ctx context.Context, process, role string) bool {
	apps, err := s.S.ListApps(ctx)
	if err != nil {
		return false
	}
	live, used, found := s.liveApps(ctx), false, false
	for _, a := range apps {
		has := slices.ContainsFunc(appRoles(a, live[a.Key]), func(r store.AppRole) bool { return r.Key == role })
		if appHas(a, live[a.Key], process) {
			if used = true; has {
				return true
			}
		}
		found = found || has
	}
	return found && !used
}

// appName is what an app is called.
func (s *Service) appName(ctx context.Context, app string) string {
	if la := s.liveApps(ctx)[app]; la != nil {
		return la.content.Name.String()
	}
	return ""
}
