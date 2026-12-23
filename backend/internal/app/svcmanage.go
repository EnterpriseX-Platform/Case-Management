package app

// Looking after the account of another system without ending it: a pause, the
// addresses it may call from, and a new secret while the old one still works
// for a time, so that the other side can change over.

import (
	"context"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	svcKeepDays     = 30 // an old secret works at most this long beside the new one
	svcMaxAddresses = 50
)

// mayCall reports whether the account can be used now, with this secret, from
// this address. What refused is noted for the owner of the app.
func (a *ServiceAccount) mayCall(now time.Time, hash, ip string) (ok, wrongPlace bool) {
	fits := sameHash(a.Hash, hash) && now.Before(a.Expires) ||
		a.OldHash != "" && a.OldUntil != nil && sameHash(a.OldHash, hash) && now.Before(*a.OldUntil)
	if !fits || a.Revoked != nil || a.Paused != nil {
		return false, false
	}
	if len(a.Addresses) > 0 && !ipTrusted(ip, a.Addresses) {
		return false, true
	}
	return true, false
}

// SystemChange is what the owner changes; what is not named stays.
type SystemChange struct {
	Paused    *bool     `json:"paused,omitempty"`
	Addresses *[]string `json:"addresses,omitempty"`
}

// changeSystem changes one account under its lock and writes it to the trail.
func (s *Service) changeSystem(ctx context.Context, by Actor, app, sid, action string, data map[string]any, change func(a *ServiceAccount) error) (*ServiceAccount, error) {
	if _, err := s.svcOwner(ctx, by, app); err != nil {
		return nil, err
	}
	var a ServiceAccount
	err := s.record(engine.WithApp(ctx, app), by, action, "service", sid, data, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "svcacct:"+app); err != nil {
			return err
		}
		if err := s.S.GetDoc(ctx, "svcacct", app+"/"+sid, &a); err != nil {
			return err
		}
		if a.Revoked != nil {
			return invalid("it was ended already")
		}
		if err := change(&a); err != nil {
			return err
		}
		return s.S.PutDoc(ctx, "svcacct", a.key(), &a)
	})
	if err != nil {
		return nil, err
	}
	return a.shown(), nil
}

func (s *Service) ChangeServiceAccount(ctx context.Context, by Actor, app, sid string, in SystemChange) (*ServiceAccount, error) {
	data := map[string]any{}
	var list []string
	if in.Addresses != nil {
		for _, x := range *in.Addresses {
			if x = strings.TrimSpace(x); x == "" || slices.Contains(list, x) {
				continue
			}
			_, n, err := net.ParseCIDR(x)
			if err != nil && net.ParseIP(x) == nil {
				return nil, invalid("this is not an address of a computer or a network: %s", cut(x, 60))
			}
			if n != nil {
				if ones, _ := n.Mask.Size(); ones == 0 {
					return nil, invalid("this lets every address in: %s", x)
				}
			}
			list = append(list, x)
		}
		if len(list) > svcMaxAddresses {
			return nil, invalid("at most %d addresses", svcMaxAddresses)
		}
		data["addresses"] = list
	}
	if in.Paused != nil {
		data["paused"] = *in.Paused
	}
	if len(data) == 0 {
		return nil, invalid("choose what to change")
	}
	return s.changeSystem(ctx, by, app, sid, "service.change", data, func(a *ServiceAccount) error {
		if in.Addresses != nil {
			a.Addresses, a.RefusedFrom = list, ""
		}
		switch now := s.Now(); {
		case in.Paused == nil:
		case !*in.Paused:
			a.Paused = nil
		case a.Paused == nil:
			a.Paused = &now
		}
		return nil
	})
}

// RenewServiceSecret makes a new secret, shown once. The one before works for
// keep more days, never longer than it would have; 0 ends it at once.
func (s *Service) RenewServiceSecret(ctx context.Context, by Actor, app, sid string, days, keep int) (*ServiceAccount, error) {
	if days < 1 || days > svcMaxDays {
		return nil, invalid("the secret must end within a year")
	}
	if keep < 0 || keep > svcKeepDays {
		return nil, invalid("the old secret can work for at most %d more days", svcKeepDays)
	}
	secret := ""
	x, err := s.changeSystem(ctx, by, app, sid, "service.secret", map[string]any{"days": days, "keep": keep}, func(a *ServiceAccount) error {
		var err error
		if secret, err = newServiceSecret(app, sid); err != nil {
			return err
		}
		now := s.Now()
		a.OldHash, a.OldUntil = "", nil
		if until := now.AddDate(0, 0, keep); keep > 0 && now.Before(a.Expires) {
			if a.Expires.Before(until) {
				until = a.Expires
			}
			a.OldHash, a.OldUntil = a.Hash, &until
		}
		a.Hash, a.Expires = hashCode(secret), now.AddDate(0, 0, days)
		return nil
	})
	if err != nil {
		return nil, err
	}
	x.Secret = secret
	return x, nil
}
