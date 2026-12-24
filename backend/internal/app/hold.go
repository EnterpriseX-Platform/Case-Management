package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Hold stops everything the system does by itself towards the outside: calls,
// mail, deadlines. After a restore the data are older than the world: deadlines
// that passed meanwhile would come all at once, and letters and payments leave a
// second time. It lies in the database, so that it counts for every server that
// is started on it, and stays until an administrator has looked.
type Hold struct {
	Why string    `json:"why"`
	By  string    `json:"by"`
	At  time.Time `json:"at"`
	// Mine: who asks may let everything run again.
	Mine bool `json:"mine"`
}

// holdSeen keeps the answer for a moment: the workers ask each second.
type holdSeen struct {
	mu   sync.Mutex
	at   time.Time
	hold *Hold
}

const holdFor = 2 * time.Second

// OnHold is the hold that is on, nil when all runs. One for all organisations:
// the database is one.
func (s *Service) OnHold(ctx context.Context) (*Hold, error) {
	s.hold.mu.Lock()
	defer s.hold.mu.Unlock()
	if !s.hold.at.IsZero() && time.Since(s.hold.at) < holdFor {
		return s.hold.hold, nil
	}
	h := &Hold{}
	err := s.S.GetDoc(store.WithTenant(ctx, s.HomeTenant()), "hold", "all", h)
	if errors.Is(err, store.ErrNotFound) {
		h, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.hold.hold, s.hold.at = h, time.Now()
	return h, nil
}

// resting says whether the background work has to wait. When it cannot be known
// it waits: what has left cannot be taken back.
func (s *Service) resting(ctx context.Context) (bool, error) {
	h, err := s.OnHold(ctx)
	return h != nil || err != nil, err
}

// HoldAll is the command on the server: after a restore it is given before
// any server is started.
func (s *Service) HoldAll(ctx context.Context, on bool, why string) error {
	return s.setHold(ctx, SystemActor("operator"), on, why)
}

// HoldSystem is the switch of who looks after the whole installation.
func (s *Service) HoldSystem(ctx context.Context, by Actor, on bool, why string) error {
	if !s.overAll(ctx, by) {
		return ErrForbidden
	}
	if strings.TrimSpace(why) == "" {
		return invalid("say why")
	}
	return s.setHold(ctx, by, on, why)
}

func (s *Service) setHold(ctx context.Context, by Actor, on bool, why string) error {
	ctx = store.WithTenant(ctx, s.HomeTenant())
	action := "system.release"
	if on {
		action = "system.hold"
	}
	err := s.record(ctx, by, action, "system", "all", map[string]any{"why": why}, func(ctx context.Context) error {
		if !on {
			return s.S.DeleteDoc(ctx, "hold", "all")
		}
		return s.S.PutDoc(ctx, "hold", "all", Hold{Why: strings.TrimSpace(why), By: by.ID, At: s.Now()})
	})
	s.hold.mu.Lock()
	s.hold.at = time.Time{} // ask again
	s.hold.mu.Unlock()
	return err
}

// overAll: an administrator who looks after the whole installation. Where there
// is one organisation only, its administrators do.
func (s *Service) overAll(ctx context.Context, by Actor) bool {
	return s.IsPlatformAdmin(ctx, by) || isAdmin(by) && s.tenantOf(ctx) == "" && len(s.TenantKeys(ctx)) <= 1
}
