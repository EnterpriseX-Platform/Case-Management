package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

var errBarred = fmt.Errorf("%w: this step is kept from who asked for it or worked on it before", ErrForbidden)

// Who may not do a piece of work, and who does it for somebody on leave.

// barred says that the flow keeps this step from the person: whoever asked
// may not approve their own request, and whoever did a step before may not
// check it. It holds however the work came to them - by role, by name, as a
// stand-in - and whatever other rights they have.
func (s *Service) barred(ctx context.Context, user string, w *store.Work, c *store.Case) bool {
	// a system of somebody else is held to it like a person
	if w.Test || user == "" || SystemID(user) || strings.HasPrefix(user, webPrefix) {
		return false
	}
	if c == nil {
		var err error
		if c, err = s.glanced(ctx, w.CaseID); err != nil {
			return false
		}
	}
	if w.Extra != nil { // what the office asks itself is not for who asked for the case, unless it is given to them by name
		return user != w.Assignee && user != w.Extra.By && !w.Extra.Open && askedFor(c, user)
	}
	a := s.apartOf(ctx, c.VersionID, w.Node)
	return a.requester && user == requesterOf(c) || a.route != nil && s.excludedPeople(ctx, a.route, c, w.Node)[user]
}

// apart says whom a step is kept from; the zero value: nobody.
type apart struct {
	requester bool           // of a decision by several people
	route     *store.Routing // else whom the step itself names
}

func (s *Service) apartOf(ctx context.Context, versionID, node string) (a apart) {
	if g, k := glanceOf(ctx), versionID+"|"+node; g != nil {
		if x, ok := g.apart[k]; ok {
			return x
		}
		defer func() {
			if g.apart == nil {
				g.apart = map[string]apart{}
			}
			g.apart[k] = a
		}()
	}
	p, _, err := s.Process(ctx, versionID)
	if err != nil {
		return a
	}
	if p.Nodes[node] == nil { // a task somebody added
		return a
	}
	if pn, err := engine.PanelOf(p.Nodes[node]); err != nil {
		return a
	} else if pn != nil {
		a.requester = pn.NotRequester
		return a
	}
	if b := s.bindingOf(ctx, versionID, node); b != nil && b.Route != nil && len(b.Route.NotSame) > 0 {
		a.route = b.Route
	}
	return a
}

// requesterOf is who the case is for: a sub-case keeps the one of its parent.
func requesterOf(c *store.Case) string {
	if c.Instance != nil {
		if x, _ := c.Instance.Vars["initiator"].(string); x != "" {
			return x
		}
	}
	return c.OpenedBy()
}

func (s *Service) bindingOf(ctx context.Context, versionID, node string) *store.Binding {
	bs, err := s.S.GetBindings(ctx, versionID)
	if err != nil {
		return nil
	}
	for i := range bs {
		if bs[i].NodeID == node {
			return &bs[i]
		}
	}
	return nil
}

// handTo checks that work may be given to a person.
func (s *Service) handTo(ctx context.Context, user string, w *store.Work) error {
	if !s.mayGet(ctx, user, w, nil) {
		return s.outsideApp(ctx, user, w)
	}
	if w.Extra == nil && s.barred(ctx, user, w, nil) {
		return invalid("%s may not do this step: it is kept from who asked for it or worked on it before", s.nameOf(ctx, user))
	}
	if w.Fixed && s.votes(ctx, user, w) {
		return invalid("%s already takes part in this decision", s.nameOf(ctx, user))
	}
	return nil
}

// votes says that the person already has a vote of their own in the same round.
func (s *Service) votes(ctx context.Context, user string, w *store.Work) bool {
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: w.CaseID})
	return slices.ContainsFunc(ws, func(o *store.Work) bool {
		return o.ID != w.ID && o.Extra == nil && o.Node == w.Node && o.CreatedAt.Equal(w.CreatedAt) && o.Status != store.WorkCancelled && (o.Assignee == user || o.CompletedBy == user)
	})
}

// deputy is who does the work of u while they are away; "" when nobody can.
func (s *Service) deputy(ctx context.Context, u *store.UserProfile, w *store.Work, c *store.Case) string {
	if u == nil || !u.Away(s.Now()) || u.OOO.Delegate == "" {
		return ""
	}
	d, err := s.S.GetUser(ctx, u.OOO.Delegate)
	if err != nil || d == nil || !d.Works(s.Now()) || !s.mayGet(ctx, d.ID, w, c) || s.barred(ctx, d.ID, w, c) || w.Fixed && s.votes(ctx, d.ID, w) {
		return ""
	}
	return d.ID
}

// standIn gives work for a role to a deputy when everybody with the role is
// on leave: it would wait for nobody.
func (s *Service) standIn(ctx context.Context, w *store.Work, c *store.Case) {
	if w.Assignee != "" || w.Role == "" || w.Test {
		return
	}
	users, err := s.S.ListUsers(ctx)
	if err != nil {
		return
	}
	var q *store.Queue
	if k, ok := strings.CutPrefix(w.Role, queuePrefix); ok {
		if q, err = s.S.GetQueue(ctx, k); err != nil {
			return
		}
	}
	var away []*store.UserProfile
	for _, u := range users {
		if !u.Works(s.Now()) || q != nil && !s.inQueue(q, u.ID, u.Roles) || q == nil && !s.holds(ctx, u, w.Role) || !s.mayGetAs(ctx, u, w, c) || s.barred(ctx, u.ID, w, c) {
			continue
		}
		if !u.Away(s.Now()) {
			return // somebody is there
		}
		away = append(away, u)
	}
	slices.SortFunc(away, func(a, b *store.UserProfile) int { return strings.Compare(a.ID, b.ID) })
	for _, u := range away {
		if d := s.deputy(ctx, u, w, c); d != "" {
			w.Assignee, w.DelegatedFrom, w.Status = d, u.ID, store.WorkClaimed
			return
		}
	}
}

// RunStandIns moves the open work of people whose leave has begun to their
// deputies. What somebody on leave takes after that stays with them. Then it
// looks for added tasks nobody can do any more.
func (s *Service) RunStandIns(ctx context.Context) (int, error) {
	users, err := s.S.ListUsers(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var failed error
	for _, u := range users {
		if !u.Away(s.Now()) || u.OOO.Delegate == "" || u.OOO.Moved {
			continue
		}
		x, err := s.handOver(ctx, u.ID)
		n += x
		failed = errors.Join(failed, err)
	}
	return n, errors.Join(failed, s.leftAlone(ctx))
}

func (s *Service) handOver(ctx context.Context, user string) (int, error) {
	n := 0
	err := s.tx(ctx, func(ctx context.Context) error {
		n = 0
		if err := s.S.Lock(ctx, "standin "+user); err != nil {
			return err
		}
		u, err := s.S.GetUser(ctx, user)
		if err != nil || !u.Away(s.Now()) || u.OOO.Moved {
			return err
		}
		roles := s.effectiveRoles(ctx, Actor{ID: u.ID, Roles: append(slices.Clone(u.Roles), s.appRolesOf(ctx, u.ID, u.Roles)...)})
		ws, err := s.S.ListWork(ctx, store.WorkFilter{Assignee: u.ID, Roles: roles, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
		if err != nil {
			return err
		}
		sortByID(ws)
		for _, w := range ws {
			if w, err = s.asListed(ctx, w); err != nil {
				return err
			} else if w == nil {
				continue
			}
			switch w.Assignee {
			case u.ID:
				d := s.deputy(ctx, u, w, nil)
				if d == "" {
					continue
				}
				w.Assignee, w.Status = d, store.WorkClaimed
				if w.DelegatedFrom == "" {
					w.DelegatedFrom = u.ID
				}
			case "":
				if s.standIn(ctx, w, nil); w.Assignee == "" {
					continue
				}
			default:
				continue
			}
			if err := s.audit(ctx, SystemActor("leave"), "work.standin", "case", w.CaseID, map[string]any{"work": w.ID, "from": w.DelegatedFrom, "to": w.Assignee}); err != nil {
				return err
			}
			if err := s.putWork(ctx, w); err != nil {
				return err
			}
			if !w.Test {
				s.notify(ctx, w.Assignee, "assigned", w.CaseNumber+" · "+w.Name, workLink(w))
			}
			n++
		}
		u.OOO.Moved = true
		return s.S.PutUser(ctx, u)
	})
	return n, err
}

// asListed holds a piece of work out of a list for a change; nil when somebody
// took it, handed it on or did it since the list was read.
func (s *Service) asListed(ctx context.Context, was *store.Work) (*store.Work, error) {
	w, err := s.S.HoldWork(ctx, was.ID)
	if errors.Is(err, store.ErrNotFound) || err == nil && (w.Status != was.Status || w.Assignee != was.Assignee) {
		return nil, nil
	}
	return w, err
}

// sameLeave says that nothing about an absence was changed.
func sameLeave(a, b *store.OutOfOffice) bool {
	at := func(t *time.Time) int64 {
		if t == nil {
			return 0
		}
		return t.Unix()
	}
	if a == nil || b == nil {
		return a == b
	}
	return a.Delegate == b.Delegate && at(a.From) == at(b.From) && at(a.To) == at(b.To)
}
