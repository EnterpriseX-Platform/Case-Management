package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// ExternalIdentity is a person confirmed by an outside OpenID provider.
type ExternalIdentity struct {
	Subject string
	Email   string
	Name    string
	Roles   []string // used only when SyncRoles is set
	Sid     string   // the provider's session, for its back-channel sign-out
}

// ExternalOptions say how outside sign-ins become people here.
type ExternalOptions struct {
	// AutoCreate adds a person on the first sign-in, with DefaultRoles (or
	// the provider's roles when SyncRoles is set); otherwise only people an
	// administrator added (by e-mail) may sign in.
	AutoCreate   bool
	DefaultRoles []string
	// SyncRoles replaces the person's roles with the provider's on every sign-in.
	SyncRoles bool
}

// SignInExternal starts a session for a person the provider confirmed. The
// person is found by e-mail; the provider's own checks (password, second
// factor) count, so no password or code is asked here.
func (s *Service) SignInExternal(ctx context.Context, x ExternalIdentity, o ExternalOptions, ci ...ClientInfo) (*SignInResult, error) {
	info := firstInfo(ci)
	email := strings.ToLower(strings.TrimSpace(x.Email))
	if email == "" {
		s.logSignIn(ctx, x.Subject, "", "failure", info)
		return nil, fmt.Errorf("%w: the sign-in gave no e-mail address", ErrForbidden)
	}
	u, _ := s.S.GetUser(ctx, email)
	if u == nil {
		if !o.AutoCreate {
			s.logSignIn(ctx, email, "", "unknown", info)
			return nil, fmt.Errorf("%w: %s has no account here, ask an administrator to add it", ErrForbidden, email)
		}
		roles := o.DefaultRoles
		if o.SyncRoles {
			roles = x.Roles
		}
		u = &store.UserProfile{ID: email, Email: email, Name: x.Name, Roles: roles, Active: true}
		if u.Name == "" {
			u.Name = email
		}
		if err := s.S.PutUser(ctx, u); err != nil {
			return nil, err
		}
		s.audit(ctx, Actor{ID: "system:sso"}, "user.create", "user", u.ID, map[string]any{"via": "sso"})
	} else if o.SyncRoles {
		u.Roles = x.Roles
		if x.Name != "" {
			u.Name = x.Name
		}
		if err := s.S.PutUser(ctx, u); err != nil {
			return nil, err
		}
	}
	if !u.Active {
		s.logSignIn(ctx, email, u.ID, "inactive", info)
		return nil, fmt.Errorf("%w: this account is not active", ErrForbidden)
	}
	ss, err := s.newSession(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if x.Sid != "" {
		ss.Ext = x.Sid
		if err := s.S.PutSession(ctx, ss); err != nil {
			return nil, err
		}
	}
	s.logSignIn(ctx, email, u.ID, "success", info)
	s.writeLog(ctx, "signin", "Signed in through the outside provider: "+email, map[string]any{"user": email})
	return &SignInResult{
		Token:   s.signToken(tokenClaims{Sub: u.ID, Exp: ss.Expires.Unix(), Sid: ss.ID, X: true, T: s.tenantOf(ctx)}),
		Expires: ss.Expires,
		User:    Actor{ID: u.ID, Name: u.Name, Roles: u.Roles},
	}, nil
}

// EndExternalSessions ends the sessions started from a provider session
// (its back-channel sign-out).
func (s *Service) EndExternalSessions(ctx context.Context, sid string) int {
	n, _ := s.S.DeleteExtSessions(ctx, sid)
	return n
}
