package app

// One person as the administrator sees them: the account, and what it can open
// with the reason for each right. The reasons are read from the same rules the
// server decides by (entriesFor, appRolesOf, partRules).

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// PersonView is the account of a person.
type PersonView struct {
	PersonLine
	SignIn    string     `json:"signIn,omitempty"` // the address they sign in with here
	Password  bool       `json:"password"`         // there is one, or a link to choose one
	Locked    *time.Time `json:"locked,omitempty"`
	Second    bool       `json:"second"` // a second factor is set up
	OpenWork  int        `json:"openWork"`
	LastAdmin bool       `json:"lastAdmin,omitempty"`
}

func (s *Service) Person(ctx context.Context, by Actor, id string) (*PersonView, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	u, err := s.S.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	n, err := s.needs(ctx)
	if err != nil {
		return nil, err
	}
	out := &PersonView{}
	if cr, err := s.account(ctx, u); err == nil {
		out.SignIn, out.Password, out.Second = cr.Email, true, enrolled(cr)
		if cr.LockedUntil != nil && s.Now().Before(*cr.LockedUntil) {
			out.Locked = cr.LockedUntil
		}
	} else if !isNotFound(err) {
		return nil, err
	}
	ws, err := s.reader().ListWork(ctx, store.WorkFilter{Assignee: u.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}, Limit: 1000})
	if err != nil {
		return nil, err
	}
	out.OpenWork, n.busy[u.ID] = len(ws), len(ws) > 0
	gone := *u
	gone.Active = false
	out.LastAdmin = s.keepAnAdmin(ctx, &gone) != nil
	out.PersonLine = PersonLine{u, s.personState(u), n.of(u)}
	return out, nil
}

// Because is one reason for a right.
type Because struct {
	By    string `json:"by"`             // role | name | everyone | open | duty
	What  string `json:"what,omitempty"` // which role, or which duty
	Until string `json:"until,omitempty"`
}

// AccessLine is one thing a person can open.
type AccessLine struct {
	Kind  string `json:"kind"`          // right | app | cases | queue | area
	App   string `json:"app,omitempty"` // name of the app the cases are in
	Name  string `json:"name"`
	Can   string `json:"can,omitempty"`   // view | work | manage
	Reach string `json:"reach,omitempty"` // own | org | below | all | some (conditions)
	Opens bool   `json:"opens,omitempty"` // may open new cases
	// Without: may not export, print or delete them
	Without []string  `json:"without,omitempty"`
	Why     []Because `json:"why"`
}

// PersonAccess is what a person can open, and why.
type PersonAccess struct {
	Works bool         `json:"works"` // the account can be used at all
	All   bool         `json:"all"`   // an administrator or supervisor: everything
	Lines []AccessLine `json:"lines"`
	Apps  []string     `json:"closed,omitempty"` // apps they cannot open
}

func (s *Service) PersonAccess(ctx context.Context, by Actor, id string) (*PersonAccess, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	u, err := s.S.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.accessOf(ctx, u)
}

func (s *Service) accessOf(ctx context.Context, u *store.UserProfile) (*PersonAccess, error) {
	who := s.ExpandActor(ctx, Actor{ID: u.ID, Name: u.Name, Roles: u.Roles})
	out := &PersonAccess{Works: u.Works(s.Now()), All: superuser(who), Lines: []AccessLine{}}
	add := func(l AccessLine) { out.Lines = append(out.Lines, l) }

	m := s.SystemRoles(ctx)
	for _, r := range SystemRights {
		grants := m[r.Key]
		if r.Key == "admin" {
			grants = slices.Concat(grants, envAdminRoles())
		}
		if why := heldRoles(grants, u.Roles); len(why) > 0 {
			add(AccessLine{Kind: "right", Name: r.Label, Why: why})
		}
	}
	for _, a := range []struct{ key, name string }{{"operations", "Operations"}, {"studio", "Studio"}, {"dashboards", "Dashboards"}} {
		es, _ := s.entriesFor(ctx, who, "area:"+a.key)
		if lvl := merge(es, nil).Level; lvl != "none" {
			add(AccessLine{Kind: "area", Name: a.name, Can: lvl, Why: s.policyWhy(ctx, who, "area:"+a.key, nil)})
		}
	}
	if !out.All {
		s.appLines(ctx, u, who, out)
		if err := s.caseLines(ctx, who, out); err != nil {
			return nil, err
		}
	}
	qs, err := s.S.ListQueues(ctx)
	if err != nil {
		return nil, err
	}
	for _, q := range qs {
		if strings.HasPrefix(q.Key, "_") {
			continue
		}
		why := heldRoles(q.Roles, u.Roles)
		if contains(q.Members, u.ID) {
			why = append(why, Because{By: "name"})
		}
		if len(why) > 0 {
			add(AccessLine{Kind: "queue", Name: q.Name, Why: why})
		}
	}
	return out, nil
}

func heldRoles(granting, held []string) (out []Because) {
	for _, r := range held {
		if contains(granting, r) {
			out = append(out, Because{By: "role", What: r})
		}
	}
	return out
}

// policyWhy names the roles whose rules give a right; keep sees each entry.
func (s *Service) policyWhy(ctx context.Context, who Actor, target string, keep func(store.AccessEntry)) (out []Because) {
	for _, p := range s.policies(ctx) {
		if !contains(who.Roles, p.Role) {
			continue
		}
		for _, e := range p.Entries {
			if e.Target == target && levelRank[e.Level] > 0 {
				out = append(out, Because{By: "role", What: p.Role})
				if keep != nil {
					keep(e)
				}
			}
		}
	}
	return out
}

var reachRank = map[string]int{"": 0, "own": 1, "some": 2, "org": 3, "below": 4, "all": 5}

func wider(a, b string) string {
	if reachRank[b] > reachRank[a] {
		return b
	}
	return a
}

// entryReach puts the scope of an entry into one word.
func entryReach(e store.AccessEntry) string {
	switch {
	case len(e.Scope) == 1 && e.Scope[0].Field == "createdBy" && e.Scope[0].Value == "$me" && !e.OwnOrganization:
		return "own"
	case len(e.Scope) > 0:
		return "some"
	case e.OwnOrganization && e.AndBelow:
		return "below"
	case e.OwnOrganization:
		return "org"
	}
	return "all"
}

// caseLines are the case types outside apps.
func (s *Service) caseLines(ctx context.Context, who Actor, out *PersonAccess) error {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return err
	}
	for _, p := range ps {
		a := s.TypeAccess(ctx, who, p.Key)
		if a.Level == "none" {
			continue
		}
		l := AccessLine{Kind: "cases", Name: firstNonEmpty(p.Name, p.Key), Can: a.Level, Opens: a.Can("work") && a.Allows("create"), Without: a.Without}
		l.Why = s.policyWhy(ctx, who, "case:"+p.Key, func(e store.AccessEntry) { l.Reach = wider(l.Reach, entryReach(e)) })
		if len(l.Why) == 0 { // nobody made a rule for it: open to all
			l.Reach, l.Why = "all", []Because{{By: "open"}}
		}
		out.Lines = append(out.Lines, l)
	}
	return nil
}

// appLines are the apps and the cases in them.
func (s *Service) appLines(ctx context.Context, u *store.UserProfile, who Actor, out *PersonAccess) {
	las := s.liveApps(ctx)
	keys := make([]string, 0, len(las))
	for k := range las {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	procs := s.processNames(ctx)
	for _, k := range keys {
		la := las[k]
		name := firstNonEmpty(la.content.Name.String(), k)
		if !s.member(who, la) {
			out.Apps = append(out.Apps, name)
			continue
		}
		l := AccessLine{Kind: "app", Name: name, Why: heldRoles(la.app.Access.Roles, u.Roles)}
		if la.app.Access.Everyone {
			l.Why = append(l.Why, Because{By: "everyone"})
		}
		if m := memberOf(la.app, u.ID, s.Now()); m != nil {
			b := Because{By: "name"}
			if m.Until != nil {
				b.Until = m.Until.In(time.Local).Format(time.DateOnly)
			}
			l.Why = append(l.Why, b)
		}
		for _, d := range la.app.Team {
			if d.User == u.ID {
				l.Why = append(l.Why, Because{By: "duty", What: d.Duty})
			}
		}
		out.Lines = append(out.Lines, l)
		for _, part := range la.content.Parts {
			c := AccessLine{Kind: "cases", App: name, Name: firstNonEmpty(procs[part.Process], part.Process), Can: "work", Reach: "own", Without: s.appWithout(ctx, who, la, part.Process, nil)}
			for _, r := range s.partRules(ctx, who, la, part.Process) {
				c.Opens = c.Opens || r.Create
				see := firstNonEmpty(r.See, "own")
				c.Reach = wider(c.Reach, see)
				if r.Manage {
					c.Can = "manage"
				}
				if r.Role == "*" {
					c.Why = append(c.Why, Because{By: "everyone"})
				} else {
					c.Why = append(c.Why, Because{By: "role", What: s.roleName(ctx, s.appRole(ctx, k, r.Role))})
				}
			}
			if who.duty(la.app, "owner") {
				c.Can, c.Reach, c.Why = "manage", "all", append(c.Why, Because{By: "duty", What: "owner"})
			} else if who.duty(la.app, "auditor", "dpo") {
				c.Reach, c.Why = "all", append(c.Why, Because{By: "duty", What: "auditor"})
			}
			if len(c.Why) > 0 {
				out.Lines = append(out.Lines, c)
			}
		}
	}
}
