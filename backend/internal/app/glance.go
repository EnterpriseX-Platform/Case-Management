package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// A list asks the same question ("may this person see it?") of tens of
// thousands of cases. The glance keeps what the answers have in common for one
// request, so that the rules themselves stay in one place (Access) and cost no
// question to the database per case.
type glance struct {
	users map[string]*store.UserProfile
	asked int                         // of them, one by one
	work  map[string][]store.WorkHead // of the person, by case; nil until somebody asks
	now   *store.Case                 // the case being asked about
	cases map[string]*store.Case      // those of a work list, read together

	versions map[string]*store.Version   // most cases share a few
	all      map[string][]*store.Version // by case type

	queues []*store.Queue                   // nil until somebody asks
	apart  map[string]apart                 // whom a step is kept from, by version and step
	page   []string                         // cases whose work is asked for together
	past   map[string][]*store.Work         // all of it, by case; nil until somebody asks
	reads  map[string]versionRead           // versions of the cases: every value of every row asks for them
	rules  map[string]map[string]*fieldRule // who may not see what, by version and form
}

type versionRead struct {
	p *bpmn.Process
	v *store.Version
}

type glanceKey struct{}

func withGlance(ctx context.Context) (context.Context, *glance) {
	g := &glance{users: map[string]*store.UserProfile{}, reads: map[string]versionRead{}, rules: map[string]map[string]*fieldRule{}}
	return context.WithValue(ctx, glanceKey{}, g), g
}

func glanceOf(ctx context.Context) *glance {
	g, _ := ctx.Value(glanceKey{}).(*glance)
	return g
}

// fewPeople is how many are asked for one by one before all of them are read:
// a list sorted or grouped by a person asks for everybody who opened a case.
const fewPeople = 60

// userOf is the profile of a person, nil when there is none.
func (s *Service) userOf(ctx context.Context, id string) *store.UserProfile {
	g := glanceOf(ctx)
	if g != nil {
		if u, ok := g.users[id]; ok {
			return u
		}
		if g.asked++; g.asked == fewPeople {
			if us, err := s.S.ListUsers(ctx); err == nil {
				for _, u := range us {
					g.users[u.ID] = u
				}
			}
		}
		if u, ok := g.users[id]; ok {
			return u
		}
	}
	u, err := s.S.GetUser(ctx, id)
	if err != nil {
		u = nil
	}
	if g != nil {
		g.users[id] = u
	}
	return u
}

// versionOf is a version to read from, asked for once in a glance.
func (s *Service) versionOf(ctx context.Context, id string) (*store.Version, error) {
	g := glanceOf(ctx)
	if g != nil && g.versions[id] != nil {
		return g.versions[id], nil
	}
	v, err := s.S.GetVersion(ctx, id)
	if g != nil && err == nil {
		if g.versions == nil {
			g.versions = map[string]*store.Version{}
		}
		g.versions[id] = v
	}
	return v, err
}

// versionsOf are all versions of a case type, the newest first, to read from.
func (s *Service) versionsOf(ctx context.Context, processKey string) ([]*store.Version, error) {
	g := glanceOf(ctx)
	if g != nil && g.all[processKey] != nil {
		return g.all[processKey], nil
	}
	vs, err := s.S.ListVersions(ctx, processKey)
	if g != nil && err == nil {
		if g.all == nil {
			g.all = map[string][]*store.Version{}
		}
		if g.versions == nil {
			g.versions = map[string]*store.Version{}
		}
		g.all[processKey] = append([]*store.Version{}, vs...)
		for _, v := range vs {
			g.versions[v.ID] = v
		}
	}
	return vs, err
}

// glanced is a case, without asking for it again when it is being looked at.
func (s *Service) glanced(ctx context.Context, id string) (*store.Case, error) {
	if g := glanceOf(ctx); g != nil && g.now != nil && g.now.ID == id {
		return g.now, nil
	}
	if g := glanceOf(ctx); g != nil && g.cases[id] != nil {
		return g.cases[id], nil
	}
	return s.S.GetCase(ctx, id)
}

func (s *Service) queuesOf(ctx context.Context) []*store.Queue {
	g := glanceOf(ctx)
	if g != nil && g.queues != nil {
		return g.queues
	}
	qs, err := s.S.ListQueues(ctx)
	if g != nil && err == nil {
		g.queues = append([]*store.Queue{}, qs...)
	}
	return qs
}

// workDone is all work of a case, the work that is over too.
func (s *Service) workDone(ctx context.Context, caseID string) []*store.Work {
	g := glanceOf(ctx)
	if g == nil || !contains(g.page, caseID) {
		ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: caseID})
		return ws
	}
	if g.past == nil {
		g.past = map[string][]*store.Work{}
		ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseIDs: g.page})
		for _, w := range ws {
			g.past[w.CaseID] = append(g.past[w.CaseID], w)
		}
	}
	return g.past[caseID]
}

func (g *glance) participant(ctx context.Context, s *Service, by Actor, caseID string) bool {
	if g.work == nil {
		g.work = map[string][]store.WorkHead{}
		ws, _ := s.S.WorkOf(ctx, by.ID, s.effectiveRoles(ctx, by))
		for _, w := range ws {
			g.work[w.CaseID] = append(g.work[w.CaseID], w)
		}
	}
	for _, w := range g.work[caseID] {
		if w.Extra && w.Status == store.WorkCancelled {
			continue
		}
		if w.Assignee == by.ID || w.CompletedBy == by.ID {
			return true
		}
		// open work that waits for one of the person's roles
		x := &store.Work{CaseID: w.CaseID, App: w.App, Status: w.Status, Queue: w.Queue}
		if x.Role = w.Role; w.Extra {
			x.Extra = &store.Extra{}
		}
		if s.poolAllowed(ctx, by, x) {
			return true
		}
	}
	return false
}

// seesCase reports whether the person may view the case.
func (g *glance) seesCase(ctx context.Context, s *Service, by Actor, c *store.Case) bool {
	return g.access(ctx, s, by, c).Can("view")
}

// access is what the person may do with the case.
func (g *glance) access(ctx context.Context, s *Service, by Actor, c *store.Case) CaseAccess {
	g.now = c
	return s.Access(ctx, by, c)
}
