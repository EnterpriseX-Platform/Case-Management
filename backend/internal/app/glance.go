package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A list asks the same question ("may this person see it?") of tens of
// thousands of cases. The glance keeps what the answers have in common for one
// request, so that the rules themselves stay in one place (Access) and cost no
// question to the database per case.
type glance struct {
	users map[string]*store.UserProfile
	work  map[string][]store.WorkHead // of the person, by case; nil until somebody asks
	now   *store.Case                 // the case being asked about
}

type glanceKey struct{}

func withGlance(ctx context.Context) (context.Context, *glance) {
	g := &glance{users: map[string]*store.UserProfile{}}
	return context.WithValue(ctx, glanceKey{}, g), g
}

func glanceOf(ctx context.Context) *glance {
	g, _ := ctx.Value(glanceKey{}).(*glance)
	return g
}

// userOf is the profile of a person, nil when there is none.
func (s *Service) userOf(ctx context.Context, id string) *store.UserProfile {
	g := glanceOf(ctx)
	if g != nil {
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

// glanced is a case, without asking for it again when it is being looked at.
func (s *Service) glanced(ctx context.Context, id string) (*store.Case, error) {
	if g := glanceOf(ctx); g != nil && g.now != nil && g.now.ID == id {
		return g.now, nil
	}
	return s.S.GetCase(ctx, id)
}

func (g *glance) participant(ctx context.Context, s *Service, by Actor, caseID string) bool {
	if g.work == nil {
		g.work = map[string][]store.WorkHead{}
		ws, _ := s.S.WorkOf(ctx, by.ID, by.Roles)
		for _, w := range ws {
			g.work[w.CaseID] = append(g.work[w.CaseID], w)
		}
	}
	for _, w := range g.work[caseID] {
		if w.Assignee == by.ID || w.CompletedBy == by.ID {
			return true
		}
		// open work that waits for one of the person's roles
		x := &store.Work{CaseID: w.CaseID, App: w.App, Status: w.Status, Queue: w.Queue}
		x.Role = w.Role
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
