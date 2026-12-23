package app

// Accounts of other systems. Each belongs to one app and has roles of that
// app: it opens and works on cases there as a person with those roles would,
// and reaches nothing else. The secret is shown once; only its hash is kept.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const (
	svcPrefix    = "svc:"
	svcSecret    = "cms_"
	svcMaxDays   = 366
	svcMaxPerApp = 50
)

// ServiceAccount is another system that works in an app.
type ServiceAccount struct {
	ID        string     `json:"id"`
	App       string     `json:"app"`
	Name      string     `json:"name"`
	Roles     []string   `json:"roles"`
	Hash      string     `json:"hash,omitempty"`
	CreatedBy string     `json:"createdBy"`
	CreatedAt time.Time  `json:"createdAt"`
	Expires   time.Time  `json:"expires"`
	LastUsed  *time.Time `json:"lastUsed,omitempty"`
	Revoked   *time.Time `json:"revoked,omitempty"`
	Secret    string     `json:"secret,omitempty"` // only in the answer that makes it
}

func (a *ServiceAccount) key() string { return a.App + "/" + a.ID }

func (a *ServiceAccount) shown() *ServiceAccount {
	x := *a
	x.Hash, x.Secret = "", ""
	return &x
}

func (s *Service) svcOwner(ctx context.Context, by Actor, app string) (*store.App, error) {
	a, err := s.S.GetApp(ctx, app)
	if err != nil {
		return nil, err
	}
	if !mayOwn(by, a) {
		return nil, ErrForbidden
	}
	return a, nil
}

// ServiceAccounts lists those of an app, for its owner.
func (s *Service) ServiceAccounts(ctx context.Context, by Actor, app string) ([]*ServiceAccount, error) {
	if _, err := s.svcOwner(ctx, by, app); err != nil {
		return nil, err
	}
	l, err := docs[ServiceAccount](ctx, s, "svcacct", app+"/")
	out := make([]*ServiceAccount, 0, len(l))
	for _, a := range l {
		out = append(out, a.shown())
	}
	return out, err
}

// AddServiceAccount makes one; the answer holds the secret, once.
func (s *Service) AddServiceAccount(ctx context.Context, by Actor, app string, in ServiceAccount, days int) (*ServiceAccount, error) {
	a, err := s.svcOwner(ctx, by, app)
	if err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 120 {
		return nil, invalid("give the system a name")
	}
	if days < 1 || days > svcMaxDays {
		return nil, invalid("the secret must end within a year")
	}
	if len(in.Roles) == 0 {
		return nil, invalid("choose what the system may do")
	}
	known := map[string]bool{}
	for _, r := range a.Draft.Roles {
		known[r.Key] = true
	}
	if la := s.liveApps(ctx)[app]; la != nil {
		for _, r := range la.content.Roles {
			known[r.Key] = true
		}
	}
	for _, r := range in.Roles {
		if !known[r] {
			return nil, invalid("the app has no role %q", r)
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	now := s.Now()
	n := &ServiceAccount{ID: id.New(), App: app, Name: in.Name, Roles: in.Roles, CreatedBy: by.ID, CreatedAt: now, Expires: now.AddDate(0, 0, days)}
	secret := svcSecret + app + "." + n.ID + "." + base64.RawURLEncoding.EncodeToString(raw)
	n.Hash = hashCode(secret)
	err = s.record(engine.WithApp(ctx, app), by, "service.add", "service", n.ID, map[string]any{"name": n.Name, "roles": n.Roles, "expires": n.Expires}, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "svcacct:"+app); err != nil {
			return err
		}
		if l, err := docs[ServiceAccount](ctx, s, "svcacct", app+"/"); err != nil {
			return err
		} else if working := slices.DeleteFunc(l, func(x *ServiceAccount) bool { return x.Revoked != nil || !now.Before(x.Expires) }); len(working) >= svcMaxPerApp {
			return invalid("an app can have at most %d systems", svcMaxPerApp)
		}
		return s.S.PutDoc(ctx, "svcacct", n.key(), n)
	})
	if err != nil {
		return nil, err
	}
	out := n.shown()
	out.Secret = secret
	return out, nil
}

// RevokeServiceAccount ends one at once. It stays in the list: what it did
// stays in the trail under its name.
func (s *Service) RevokeServiceAccount(ctx context.Context, by Actor, app, sid string) error {
	if _, err := s.svcOwner(ctx, by, app); err != nil {
		return err
	}
	return s.record(engine.WithApp(ctx, app), by, "service.revoke", "service", sid, nil, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "svcacct:"+app); err != nil {
			return err
		}
		var a ServiceAccount
		if err := s.S.GetDoc(ctx, "svcacct", app+"/"+sid, &a); err != nil {
			return err
		}
		if a.Revoked != nil {
			return invalid("it was ended already")
		}
		now := s.Now()
		a.Revoked = &now
		return s.S.PutDoc(ctx, "svcacct", a.key(), &a)
	})
}

// External reports whether this is the system of somebody else.
func (a Actor) External() bool { return a.only != "" }

// IsServiceSecret tells the secret of a system from the session of a person.
func IsServiceSecret(tok string) bool { return strings.HasPrefix(tok, svcSecret) }

// VerifyService is the system behind a secret, and the app it works in.
func (s *Service) VerifyService(ctx context.Context, tok string) (Actor, string, error) {
	parts := strings.Split(strings.TrimPrefix(tok, svcSecret), ".")
	if !IsServiceSecret(tok) || len(parts) != 3 {
		return Actor{}, "", ErrForbidden
	}
	var a ServiceAccount
	if err := s.S.GetDoc(ctx, "svcacct", parts[0]+"/"+parts[1], &a); err != nil {
		return Actor{}, "", ErrForbidden
	}
	now := s.Now()
	if subtle.ConstantTimeCompare([]byte(a.Hash), []byte(hashCode(tok))) != 1 || a.Revoked != nil || !now.Before(a.Expires) {
		return Actor{}, "", ErrForbidden
	}
	if a.LastUsed == nil || now.Sub(*a.LastUsed) > time.Hour {
		if err := s.svcUsed(ctx, a.key(), now); err != nil {
			slog.Error("the last use of a system cannot be written", "error", err)
		}
	}
	by := Actor{ID: svcPrefix + a.App + "/" + a.ID, Name: a.Name, only: a.App}
	for _, r := range a.Roles {
		by.Roles = append(by.Roles, appRolePrefix+a.App+":"+r)
	}
	return by, a.App, nil
}

// svcUsed notes the use without bringing back one that was just ended.
func (s *Service) svcUsed(ctx context.Context, key string, now time.Time) error {
	return s.S.Tx(ctx, func(ctx context.Context) error {
		app, _, _ := strings.Cut(key, "/")
		if err := s.S.Lock(ctx, "svcacct:"+app); err != nil {
			return err
		}
		var a ServiceAccount
		if err := s.S.GetDoc(ctx, "svcacct", key, &a); err != nil {
			return err
		}
		a.LastUsed = &now
		return s.S.PutDoc(ctx, "svcacct", key, &a)
	})
}

// svcName is what a system is called, in lists and in the trail.
func (s *Service) svcName(ctx context.Context, user string) string {
	key, ok := strings.CutPrefix(user, svcPrefix)
	if !ok {
		return ""
	}
	var a ServiceAccount
	if s.S.GetDoc(ctx, "svcacct", key, &a) != nil {
		return ""
	}
	return a.Name
}

// ServicePath reports whether a system may call an address at all: cases,
// their work and their files.
func ServicePath(p string) bool {
	if p == "/api/work/fields" || p == "/api/work/steps" { // how every case type of the organisation is made
		return false
	}
	for _, x := range []string{"/api/cases", "/api/work", "/api/files"} {
		if p == x || strings.HasPrefix(p, x+"/") {
			return true
		}
	}
	return false
}
