package app

import (
	"context"
	"errors"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Rights to an app that end by themselves, and the regular look at who has
// them.

// ReviewApp records that its owner went through who may use the app and who
// looks after it. What they saw is kept in the audit trail.
func (s *Service) ReviewApp(ctx context.Context, by Actor, key string, rev int) (*store.App, error) {
	var out *store.App
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key)
		if err != nil {
			return err
		}
		if !mayOwn(by, a) {
			return ErrForbidden
		}
		if rev != a.Rev { // it would confirm rights that were not on the screen
			return conflict("%s changed this app in the meantime: load it again", s.nameOf(ctx, a.UpdatedBy))
		}
		a.Review = &store.Review{By: by.ID, At: s.Now()}
		out = a
		if err := s.audit(ctx, by, "app.review", "app", key, map[string]any{"access": a.Access, "team": a.Team}); err != nil {
			return err
		}
		return s.S.PutApp(ctx, a)
	})
	return out, err
}

// RunAccessEnds takes people whose time is over off the lists of the apps and
// gives the work they hold back. The right itself ends at its time, not here.
func (s *Service) RunAccessEnds(ctx context.Context) (int, error) {
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var failed error
	over := func(m store.AppMember) bool { return ended(&m, s.Now()) }
	for _, x := range as {
		if !slices.ContainsFunc(x.Access.Members, over) {
			continue
		}
		gone := 0
		err := s.S.Tx(ctx, func(ctx context.Context) error {
			gone = 0
			a, err := s.S.LockApp(ctx, x.Key)
			if err != nil {
				return err
			}
			for _, m := range a.Access.Members {
				if over(m) {
					gone++
					if err := s.audit(ctx, SystemActor("access"), "app.access.end", "app", a.Key, map[string]any{"user": m.User, "roles": m.Roles, "until": m.Until}); err != nil {
						return err
					}
				}
			}
			if gone == 0 {
				return nil
			}
			a.Access.Members = slices.DeleteFunc(slices.Clone(a.Access.Members), over)
			a.Rev++
			if err := s.offerBack(ctx, SystemActor("access"), a); err != nil {
				return err
			}
			return s.S.PutApp(ctx, a)
		})
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		n += gone
	}
	if n > 0 {
		s.flushApps(ctx)
	}
	return n, failed
}
