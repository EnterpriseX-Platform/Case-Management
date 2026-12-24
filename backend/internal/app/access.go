package app

// Role-based access to case types, cases and areas.
//
// Policies are set per role in Admin > Access. For a case type:
//
//	none   - cannot see its cases
//	view   - read cases
//	work   - read, create (if the create action is allowed) and do tasks
//	manage - also reassign, cancel, move steps and fix data
//
// A scope limits which cases a role sees ("created by me", "department is
// my department"). People who have or had a task on a case can always open
// it. A case type that no policy mentions keeps the open behaviour of
// earlier versions, so existing installations keep working until access is
// configured. Admins and supervisors always manage everything.

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

var levelRank = map[string]int{"none": 0, "view": 1, "work": 2, "manage": 3}

// Areas that access policies can open.
var Areas = []string{"operations", "studio", "dashboards"}

func (s *Service) policies(ctx context.Context) []*store.AccessPolicy {
	return s.access.get(s.tenantOf(ctx), 10*time.Second, func() ([]*store.AccessPolicy, error) { return s.S.ListAccess(ctx) })
}

func (s *Service) flushAccess(ctx context.Context) { s.access.flush(s.tenantOf(ctx)) }

// CaseAccess is what a person may do with one case (or case type).
type CaseAccess struct {
	Level   string          `json:"level"`
	Actions map[string]bool `json:"actions"`           // nil (null) = every action; empty = none
	Apps    []string        `json:"apps,omitempty"`    // apps in which the person opens such cases
	Without []string        `json:"without,omitempty"` // rights taken away: export | print | delete
}

func (a CaseAccess) Can(level string) bool { return levelRank[a.Level] >= levelRank[level] }

// Allows reports whether an action key is allowed (all when not restricted).
func (a CaseAccess) Allows(action string) bool { return a.Actions == nil || a.Actions[action] }

func superuser(by Actor) bool { return by.Has(RoleAdmin) || by.Has(RoleSupervisor) }

// entriesFor returns, per role of the person, the entry for target, and
// whether any policy mentions target at all.
func (s *Service) entriesFor(ctx context.Context, by Actor, target string) ([]store.AccessEntry, bool) {
	var mine []store.AccessEntry
	mentioned := false
	for _, p := range s.policies(ctx) {
		listed := false
		for _, e := range p.Entries {
			if e.Target != target {
				continue
			}
			mentioned, listed = true, true
			if contains(by.Roles, p.Role) {
				mine = append(mine, e)
			}
		}
		// a role limited to its listed case types gets nothing on the others
		if !listed && p.OnlyListed && strings.HasPrefix(target, "case:") && contains(by.Roles, p.Role) {
			mentioned = true
			mine = append(mine, store.AccessEntry{Target: target, Level: "none"})
		}
	}
	return mine, mentioned
}

// TypeAccess is the best access a person has to a case type, ignoring
// scopes (used for menus, creating cases and dashboards).
func (s *Service) TypeAccess(ctx context.Context, by Actor, processKey string) CaseAccess {
	if superuser(by) {
		return CaseAccess{Level: "manage"}
	}
	if app := engine.AppOf(ctx); app != "" {
		return s.appTypeAccess(ctx, by, app, processKey)
	}
	es, mentioned := s.entriesFor(ctx, by, "case:"+processKey)
	if !mentioned {
		return CaseAccess{Level: "work"}
	}
	return merge(es, nil)
}

func merge(es []store.AccessEntry, ok func(store.AccessEntry) bool) CaseAccess {
	out := CaseAccess{Level: "none", Actions: map[string]bool{}}
	all := false
	for _, e := range es {
		if ok != nil && !ok(e) {
			continue
		}
		if levelRank[e.Level] > levelRank[out.Level] {
			out.Level = e.Level
		}
		if levelRank[e.Level] > 0 {
			all = all || e.AllActions
			for _, a := range e.Actions {
				out.Actions[a] = true
			}
		}
	}
	if all {
		out.Actions = nil
	}
	out.Without = entriesWithout(es, ok)
	return out
}

// Access is what a person may do with a specific case: scopes applied,
// plus read access for anyone who has or had a task on it.
func (s *Service) Access(ctx context.Context, by Actor, c *store.Case) CaseAccess {
	if superuser(by) {
		return CaseAccess{Level: "manage"}
	}
	if by.only != "" && c.App != by.only {
		return CaseAccess{Level: "none", Actions: map[string]bool{}}
	}
	if c.App != "" {
		return s.appAccess(ctx, by, c)
	}
	es, mentioned := s.entriesFor(ctx, by, "case:"+c.ProcessKey)
	if !mentioned {
		return CaseAccess{Level: "work"}
	}
	var user *store.UserProfile
	a := merge(es, func(e store.AccessEntry) bool {
		if !scoped(e) {
			return true
		}
		if user == nil {
			user = s.userOf(ctx, by.ID)
		}
		return s.ownCases(ctx, e, c, user) && scopeMatches(e, c, by, user)
	})
	if c.OpenedBy() == by.ID && a.Level == "none" {
		// whoever opened a case can always follow it
		a.Level = "view"
	}
	if a.Level == "none" && s.participant(ctx, by, c.ID) {
		a.Level = "view"
	}
	return a
}

func (s *Service) participant(ctx context.Context, by Actor, caseID string) bool {
	if g := glanceOf(ctx); g != nil {
		return g.participant(ctx, s, by, caseID)
	}
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: caseID})
	for _, w := range ws {
		if w.Extra != nil && w.Status == store.WorkCancelled {
			continue // taken back: nobody had to see the case for it
		}
		open := w.Status == store.WorkOpen || w.Status == store.WorkClaimed
		// people who worked on it, or who could pick up its open task now
		if w.Assignee == by.ID || w.CompletedBy == by.ID || (open && w.Assignee == "" && s.inPool(ctx, by, w.Role) && s.poolAllowed(ctx, by, w)) {
			return true
		}
	}
	return false
}

// scopeMatches evaluates the conditions of an entry against a case (ownCases
// checks its organisation). Values may be
// $me (the person) or $user.<attribute> (from their profile).
func scopeMatches(e store.AccessEntry, c *store.Case, by Actor, u *store.UserProfile) bool {
	if len(e.Scope) == 0 {
		return true
	}
	f := ruleFacts{CaseType: c.ProcessKey, Stage: c.Stage, Data: map[string]any{}}
	if c.Instance != nil {
		f.Data = c.Instance.Vars
	}
	for _, r := range e.Scope {
		r := r
		switch {
		case r.Value == "$me":
			r.Value = by.ID
		case strings.HasPrefix(r.Value, "$user."):
			attr := strings.TrimPrefix(r.Value, "$user.")
			r.Value = ""
			if u != nil {
				r.Value = u.Attributes[attr]
			}
			if r.Value == "" {
				return false // an unknown attribute never matches
			}
		}
		var ok bool
		switch r.Field {
		case "createdBy":
			ok = testRule(store.ViewRule{Field: "data.__v", Op: r.Op, Value: r.Value}, ruleFacts{Data: map[string]any{"__v": c.OpenedBy()}})
		case "status":
			ok = testRule(store.ViewRule{Field: "data.__v", Op: r.Op, Value: r.Value}, ruleFacts{Data: map[string]any{"__v": c.Status}})
		default:
			ok = testRule(r, f)
		}
		if e.Any && ok {
			return true
		}
		if !e.Any && !ok {
			return false
		}
	}
	return !e.Any
}

// scoped reports whether an entry limits which cases it covers.
func scoped(e store.AccessEntry) bool { return len(e.Scope) > 0 || e.OwnOrganization }

// AreaAllowed reports whether a person may use an area at a level.
// Supervisors keep Operations and Dashboards, designers keep Studio.
func (s *Service) AreaAllowed(ctx context.Context, by Actor, area, level string) bool {
	switch {
	case by.Has(RoleAdmin):
		return true
	case area == "studio" && (by.Has(RoleDesigner) || by.Has(RoleApprover)):
		return true
	case (area == "operations" || area == "dashboards") && by.Has(RoleSupervisor):
		return true
	case area == "dashboards" && by.Has(RoleDesigner): // app designers build dashboards
		return true
	}
	es, mentioned := s.entriesFor(ctx, by, "area:"+area)
	if !mentioned {
		return area == "dashboards" && level == "view" // shared dashboards are visible by default
	}
	return merge(es, nil).Can(level)
}

// MyAccess summarises the caller's access for the user interface.
type MyAccess struct {
	CaseTypes map[string]CaseAccess `json:"caseTypes"`
	Areas     map[string]string     `json:"areas"`
	Explore   bool                  `json:"explore"` // Explore, event log and alert rules
}

func (s *Service) MyAccess(ctx context.Context, by Actor) (*MyAccess, error) {
	out := &MyAccess{CaseTypes: map[string]CaseAccess{}, Areas: map[string]string{}}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		a := s.TypeAccess(ctx, by, p.Key)
		if engine.AppOf(ctx) == "" {
			a.Apps = s.opensIn(ctx, by, p.Key)
		}
		out.CaseTypes[p.Key] = a
	}
	for _, a := range Areas {
		out.Areas[a] = "none"
		for _, l := range []string{"manage", "work", "view"} {
			if s.AreaAllowed(ctx, by, a, l) {
				out.Areas[a] = l
				break
			}
		}
	}
	out.Explore = s.canExplore(ctx, by)
	if s.KeepsLists(ctx, by) {
		out.Areas["lists"] = "work"
	}
	return out, nil
}

// ---- admin

func (s *Service) AccessPolicies(ctx context.Context, by Actor) ([]*store.AccessPolicy, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	ps, err := s.S.ListAccess(ctx)
	if ps == nil {
		ps = []*store.AccessPolicy{}
	}
	return ps, err
}

func (s *Service) SaveAccessPolicy(ctx context.Context, by Actor, p *store.AccessPolicy) (*store.AccessPolicy, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(p.Role) == "" {
		return nil, invalid("a policy needs a role")
	}
	seen := map[string]bool{}
	for i, e := range p.Entries {
		if _, ok := levelRank[e.Level]; !ok {
			return nil, invalid("unknown access level %q", e.Level)
		}
		if !strings.HasPrefix(e.Target, "case:") && !strings.HasPrefix(e.Target, "area:") {
			return nil, invalid("unknown target %q", e.Target)
		}
		if strings.HasPrefix(e.Target, "area:") && !contains(Areas, strings.TrimPrefix(e.Target, "area:")) {
			return nil, invalid("unknown area %q", e.Target)
		}
		if seen[e.Target] {
			return nil, invalid("%s is listed twice", e.Target)
		}
		seen[e.Target] = true
		if err := checkWithout(e.Without); err != nil {
			return nil, err
		}
		for _, r := range e.Scope {
			if r.Field == "" || r.Op == "" {
				return nil, invalid("entry %d: incomplete scope condition", i+1)
			}
		}
	}
	sort.Slice(p.Entries, func(i, j int) bool { return p.Entries[i].Target < p.Entries[j].Target })
	p.UpdatedAt = s.Now()
	if err := s.record(ctx, by, "access.save", "access", p.Role, map[string]any{"entries": p.Entries}, func(ctx context.Context) error { return s.S.PutAccess(ctx, p) }); err != nil {
		return nil, err
	}
	s.flushAccess(ctx)
	s.flushIDs(ctx, store.KindAccess)
	return p, nil
}

func (s *Service) DeleteAccessPolicy(ctx context.Context, by Actor, role string) error {
	if !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	s.flushAccess(ctx)
	defer s.flushIDs(ctx, store.KindAccess)
	return s.record(ctx, by, "access.delete", "access", role, nil, func(ctx context.Context) error { return s.S.DeleteAccess(ctx, role) })
}

// ViewAs returns the person as if they had only the given roles, for an
// admin previewing what a role sees. Write requests are refused by the API.
func ViewAs(by Actor, roles []string) (Actor, error) {
	if !by.Has(RoleAdmin) {
		return by, fmt.Errorf("%w: only admins can view as another role", ErrForbidden)
	}
	return Actor{ID: by.ID, Name: by.Name + " (as " + strings.Join(roles, ", ") + ")", Roles: roles, Preview: true}, nil
}

// poolAllowed reports whether an unassigned task is offered to a person: an
// access entry limited to the person's own organisation gives work rights
// only on that organisation's cases. Without a policy for
// the case type every role holder may take it, as before.
func (s *Service) poolAllowed(ctx context.Context, by Actor, w *store.Work) bool {
	if superuser(by) || w.Test || by.web && w.Assignee == by.ID {
		return true
	}
	if !s.mayWorkIn(ctx, by, w.App) {
		return false
	}
	if w.Assignee != "" || forThem(w) {
		return true
	}
	c, err := s.glanced(ctx, w.CaseID)
	if err != nil {
		return false
	}
	if c.App != "" {
		return s.appPool(ctx, by, c)
	}
	es, mentioned := s.entriesFor(ctx, by, "case:"+c.ProcessKey)
	if !mentioned {
		return true
	}
	// Only the organisation limit applies here: other scopes still let role
	// holders pick up open work, as they always have.
	var user *store.UserProfile
	return merge(es, func(e store.AccessEntry) bool {
		if !e.OwnOrganization {
			return true
		}
		if user == nil {
			user = s.userOf(ctx, by.ID)
		}
		return s.ownCases(ctx, e, c, user)
	}).Can("work")
}
