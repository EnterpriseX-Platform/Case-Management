package app

// The people of a tenant as an administrator sees them: found, put right one by
// one or many at once, and never so that nobody is left to administer.

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// MayEnter says that nobody switched the account off and that it has not
// ended. Whoever comes for the first time has none yet.
func (s *Service) MayEnter(ctx context.Context, id string) bool {
	u, err := s.S.GetUser(ctx, id)
	return err != nil || u.Works(s.Now())
}

// adminRole says that one of the roles grants the right to administer.
func (s *Service) adminRole(ctx context.Context, roles []string) bool {
	return intersects(s.SystemRoles(ctx)["admin"], roles) || intersects(envAdminRoles(), roles)
}

// keepAnAdmin refuses a change of people after which nobody is left who can
// administer for good: an account with a last day does not count. It is called
// inside the transaction that writes them.
func (s *Service) keepAnAdmin(ctx context.Context, changed ...*store.UserProfile) error {
	stays := func(u *store.UserProfile) bool { return u.Active && u.Until == "" && s.adminRole(ctx, u.Roles) }
	if !slices.ContainsFunc(changed, func(u *store.UserProfile) bool { return !stays(u) }) {
		return nil
	}
	if err := s.S.Lock(ctx, "administrators"); err != nil { // two of them could switch each other off
		return err
	}
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return err
	}
	next := map[string]*store.UserProfile{}
	for _, u := range changed {
		next[u.ID] = u
	}
	before, after := false, slices.ContainsFunc(changed, stays)
	for _, u := range us {
		before = before || stays(u)
		after = after || next[u.ID] == nil && stays(u)
	}
	if before && !after {
		return invalid("this would leave nobody who can administer the system")
	}
	return nil
}

// profileChange is what the trail keeps of a change: rights in full, of the
// contact details only which ones changed.
func profileChange(was, u *store.UserProfile) map[string]any {
	out := map[string]any{"attributes": u.Attributes, "roles": u.Roles, "leave": u.OOO, "organization": u.Organization, "active": u.Active, "until": u.Until}
	if was.OrgSelf != u.OrgSelf {
		out["orgSelf"] = u.OrgSelf
	}
	var contact []string
	for k, same := range map[string]bool{"name": was.Name == u.Name, "email": was.Email == u.Email, "phone": was.Phone == u.Phone, "position": was.Position == u.Position} {
		if !same {
			contact = append(contact, k)
		}
	}
	if slices.Sort(contact); len(contact) > 0 {
		out["contact"] = contact
	}
	return out
}

// ---- finding

// PeopleFilter picks people. Empty fields do not filter.
type PeopleFilter struct {
	Q     string `json:"q,omitempty"`
	Role  string `json:"role,omitempty"` // "-" = none
	Org   string `json:"org,omitempty"`  // "-" = none
	Below bool   `json:"below,omitempty"`
	State string `json:"state,omitempty"` // active | off | ended
	Need  string `json:"need,omitempty"`  // a reason of attention, or any
	Page  int    `json:"page,omitempty"`  // from 1
	Size  int    `json:"size,omitempty"`
	Sort  string `json:"sort,omitempty"` // name | org | seen, "-" in front turns it round
}

// PersonLine is a person in the list with what needs a look.
type PersonLine struct {
	*store.UserProfile
	State string   `json:"state"`
	Needs []string `json:"needs,omitempty"`
}

type PeopleList struct {
	Items []PersonLine `json:"items"`
	Total int          `json:"total"`
}

const (
	endsSoon = 30 // days
	longAway = 90
)

// The reasons to look at an account.
var peopleNeeds = []string{"never", "noRole", "noOrg", "orgClosed", "endsSoon", "longAway", "openWork"}

func (s *Service) personState(u *store.UserProfile) string {
	switch {
	case !u.Active:
		return "off"
	case !u.Works(s.Now()):
		return "ended"
	}
	return "active"
}

type needs struct {
	now  time.Time
	orgs map[string]*store.Organization
	busy map[string]bool // who holds open work
}

func (n *needs) of(u *store.UserProfile) (out []string) {
	if !u.Works(n.now) {
		if n.busy[u.ID] {
			out = append(out, "openWork")
		}
		return out
	}
	if u.LastSeen.IsZero() {
		out = append(out, "never")
	} else if n.now.Sub(u.LastSeen) > longAway*24*time.Hour {
		out = append(out, "longAway")
	}
	if len(u.Roles) == 0 {
		out = append(out, "noRole")
	}
	if len(n.orgs) > 0 {
		if o := n.orgs[strings.ToUpper(u.Organization)]; u.Organization == "" {
			out = append(out, "noOrg")
		} else if o == nil || !o.InEffect(n.now) {
			out = append(out, "orgClosed")
		}
	}
	if u.Until != "" && u.Until <= n.now.In(time.Local).AddDate(0, 0, endsSoon).Format(time.DateOnly) {
		out = append(out, "endsSoon")
	}
	return out
}

func (s *Service) needs(ctx context.Context) (*needs, error) {
	n := &needs{now: s.Now(), orgs: map[string]*store.Organization{}, busy: map[string]bool{}}
	os, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range os {
		n.orgs[strings.ToUpper(o.Code)] = o
	}
	return n, nil
}

// holdOpenWork marks who among some people has open work.
func (s *Service) holdOpenWork(ctx context.Context, n *needs, us []*store.UserProfile) error {
	for _, u := range us {
		if u.Works(n.now) {
			continue
		}
		ws, err := s.reader().ListWork(ctx, store.WorkFilter{Assignee: u.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}, Limit: 1})
		if err != nil {
			return err
		}
		n.busy[u.ID] = len(ws) > 0
	}
	return nil
}

// findPeople gives everyone a filter picks, in order.
func (s *Service) findPeople(ctx context.Context, f PeopleFilter) ([]*store.UserProfile, *needs, error) {
	if f.Need != "" && f.Need != "any" && !slices.Contains(peopleNeeds, f.Need) {
		return nil, nil, invalid("unknown filter %q", f.Need)
	}
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return nil, nil, err
	}
	n, err := s.needs(ctx)
	if err != nil {
		return nil, nil, err
	}
	tree, words := s.orgTree(ctx), strings.Fields(strings.ToLower(f.Q))
	out := []*store.UserProfile{}
	for _, u := range us {
		text := strings.ToLower(strings.Join([]string{u.ID, u.Name, u.Email, u.Login, u.Phone, u.Position}, " "))
		switch {
		case Reserved(u.ID),
			slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }),
			f.Role == "-" && len(u.Roles) > 0,
			f.Role != "" && f.Role != "-" && !contains(u.Roles, f.Role),
			f.Org == "-" && u.Organization != "",
			f.Org != "" && f.Org != "-" && !strings.EqualFold(u.Organization, f.Org) && !(f.Below && tree.under(u.Organization, f.Org)),
			f.State != "" && s.personState(u) != f.State:
			continue
		}
		out = append(out, u)
	}
	if f.Need != "" {
		if f.Need == "any" || f.Need == "openWork" {
			if err := s.holdOpenWork(ctx, n, out); err != nil {
				return nil, nil, err
			}
		}
		out = slices.DeleteFunc(out, func(u *store.UserProfile) bool {
			x := n.of(u)
			return f.Need == "any" && len(x) == 0 || f.Need != "any" && !slices.Contains(x, f.Need)
		})
	}
	by, down := strings.CutPrefix(f.Sort, "-")
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if down {
			a, b = b, a
		}
		switch by {
		case "org":
			return a.Organization < b.Organization
		case "seen":
			return a.LastSeen.Before(b.LastSeen)
		}
		return strings.ToLower(firstNonEmpty(a.Name, a.ID)) < strings.ToLower(firstNonEmpty(b.Name, b.ID))
	})
	return out, n, nil
}

// PeoplePage is one page of the people a filter picks.
func (s *Service) PeoplePage(ctx context.Context, by Actor, f PeopleFilter) (*PeopleList, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	us, n, err := s.findPeople(ctx, f)
	if err != nil {
		return nil, err
	}
	out := &PeopleList{Items: []PersonLine{}, Total: len(us)}
	size := min(max(f.Size, 0), 200)
	if size == 0 {
		size = 50
	}
	from := min(max(f.Page-1, 0)*size, len(us))
	us = us[from:min(from+size, len(us))]
	if err := s.holdOpenWork(ctx, n, us); err != nil {
		return nil, err
	}
	for _, u := range us {
		out.Items = append(out.Items, PersonLine{u, s.personState(u), n.of(u)})
	}
	return out, nil
}

// KnownRoles are the names of roles in use anywhere: held by people, named in
// access rules, system rights, queues or kinds of users.
func (s *Service) KnownRoles(ctx context.Context) ([]string, error) {
	names, err := s.RoleNames(ctx)
	if err != nil {
		return nil, err
	}
	for _, rs := range s.SystemRoles(ctx) {
		names = append(names, rs...)
	}
	for _, p := range s.policies(ctx) {
		names = append(names, p.Role)
	}
	for _, t := range s.signUpSettings(ctx).UserTypes {
		names = append(names, t.Roles...)
	}
	qs, err := s.S.ListQueues(ctx)
	if err != nil {
		return nil, err
	}
	for _, q := range qs {
		names = append(names, q.Roles...)
	}
	names = slices.DeleteFunc(names, func(r string) bool {
		return r == "" || strings.HasPrefix(r, "cm:") || strings.HasPrefix(r, queuePrefix) || strings.HasPrefix(r, appRolePrefix)
	})
	slices.Sort(names)
	return slices.Compact(names), nil
}

// ---- changing

// PersonChange is what an administrator puts right; what is not named stays.
type PersonChange struct {
	Name         *string           `json:"name,omitempty"`
	Email        *string           `json:"email,omitempty"` // where messages go, never what they sign in with
	Phone        *string           `json:"phone,omitempty"`
	Position     *string           `json:"position,omitempty"`
	UserType     *string           `json:"userType,omitempty"`
	Organization *string           `json:"organization,omitempty"`
	Roles        *[]string         `json:"roles,omitempty"`
	Skills       *[]string         `json:"skills,omitempty"`
	Capacity     *int              `json:"capacity,omitempty"`
	Attributes   map[string]string `json:"attributes,omitempty"`
	Active       *bool             `json:"active,omitempty"`
	Until        *string           `json:"until,omitempty"`
}

func checkUntil(d string) error {
	if _, err := time.Parse(time.DateOnly, d); d != "" && err != nil {
		return invalid("the end date must be a date")
	}
	return nil
}

// ChangePerson puts one person right.
func (s *Service) ChangePerson(ctx context.Context, by Actor, id string, ch PersonChange) (*store.UserProfile, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	u, err := s.S.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.applyChange(u, ch); err != nil {
		return nil, err
	}
	return s.saveProfile(ctx, by, u, ch.Until)
}

// applyChange writes a change onto a profile without saving it.
func (s *Service) applyChange(u *store.UserProfile, ch PersonChange) error {
	set := func(to *string, v *string) {
		if v != nil {
			*to = strings.TrimSpace(*v)
		}
	}
	if ch.Name != nil && strings.TrimSpace(*ch.Name) == "" {
		return invalid("a person needs a name")
	}
	if ch.Email != nil && strings.TrimSpace(*ch.Email) != "" && !strings.EqualFold(strings.TrimSpace(*ch.Email), u.Email) {
		e, err := normEmail(*ch.Email)
		if err != nil {
			return err
		}
		ch.Email = &e
	}
	if ch.Until != nil {
		if err := checkUntil(*ch.Until); err != nil {
			return err
		}
		u.Until = *ch.Until
	}
	set(&u.Name, ch.Name)
	set(&u.Email, ch.Email)
	set(&u.Phone, ch.Phone)
	set(&u.Position, ch.Position)
	set(&u.UserType, ch.UserType)
	set(&u.Organization, ch.Organization)
	u.OrgSelf = u.OrgSelf && ch.Organization == nil
	if ch.Roles != nil {
		u.Roles = *ch.Roles
	}
	if ch.Skills != nil {
		u.Skills = *ch.Skills
	}
	if ch.Capacity != nil {
		u.Capacity = max(*ch.Capacity, 0)
	}
	if ch.Attributes != nil {
		next := map[string]string{}
		for k, v := range u.Attributes {
			next[k] = v
		}
		for k, v := range ch.Attributes {
			if v = strings.TrimSpace(v); v == "" {
				delete(next, k)
			} else {
				next[k] = v
			}
		}
		u.Attributes = next
	}
	if ch.Active != nil {
		u.Active = *ch.Active
	}
	return nil
}

// ManyChange is one change for many people: those named, or all a filter picks.
type ManyChange struct {
	IDs          []string      `json:"ids,omitempty"`
	All          *PeopleFilter `json:"all,omitempty"`
	AddRoles     []string      `json:"addRoles,omitempty"`
	RemoveRoles  []string      `json:"removeRoles,omitempty"`
	Organization *string       `json:"organization,omitempty"`
	Active       *bool         `json:"active,omitempty"`
	Until        *string       `json:"until,omitempty"`
}

// ChangePeople changes many people at once: all of them or, when one cannot be
// changed, none.
func (s *Service) ChangePeople(ctx context.Context, by Actor, m ManyChange) (int, error) {
	if !by.Has(RoleAdmin) {
		return 0, ErrForbidden
	}
	if len(m.AddRoles)+len(m.RemoveRoles) == 0 && m.Organization == nil && m.Active == nil && m.Until == nil {
		return 0, invalid("choose what to change")
	}
	for _, r := range slices.Concat(m.AddRoles, m.RemoveRoles) {
		if strings.HasPrefix(r, "cm:") || strings.TrimSpace(r) == "" {
			return 0, invalid("the role is reserved: %s", r)
		}
	}
	n := 0
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		var us []*store.UserProfile
		if m.All != nil {
			var err error
			if us, _, err = s.findPeople(ctx, *m.All); err != nil {
				return err
			}
		}
		for _, id := range m.IDs {
			u, err := s.S.GetUser(ctx, id)
			if err != nil {
				return err
			}
			us = append(us, u)
		}
		if len(us) == 0 {
			return invalid("choose at least one person")
		}
		if len(us) > maxImportRows {
			return invalid("at most %d people at a time", maxImportRows)
		}
		if m.Organization != nil && *m.Organization != "" {
			o, err := s.S.GetOrg(ctx, *m.Organization)
			if err != nil {
				return invalid("there is no organisation with this code: %s", *m.Organization)
			}
			m.Organization = &o.Code
		}
		var changed, before []*store.UserProfile
		for _, u := range us {
			was := *u
			roles := slices.DeleteFunc(slices.Clone(u.Roles), func(r string) bool { return contains(m.RemoveRoles, r) })
			for _, r := range m.AddRoles {
				if !contains(roles, r) {
					roles = append(roles, r)
				}
			}
			if err := s.applyChange(u, PersonChange{Roles: &roles, Organization: m.Organization, Active: m.Active, Until: m.Until}); err != nil {
				return err
			}
			if !sameJSON(was, u) {
				changed, before = append(changed, u), append(before, &was)
			}
		}
		if err := s.keepAnAdmin(ctx, changed...); err != nil {
			return err
		}
		n = len(changed)
		for i, u := range changed {
			if err := s.record(ctx, by, "user.update", "user", u.ID, profileChange(before[i], u), func(ctx context.Context) error { return s.S.PutUser(ctx, u) }); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}
