package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// ExternalIdentity is a person confirmed by an outside OpenID provider.
type ExternalIdentity struct {
	Issuer  string
	Subject string
	Email   string
	// EmailUnverified: the provider says the address was never confirmed.
	EmailUnverified bool
	// AMR lists how the provider checked the person (RFC 8176).
	AMR   []string
	Name  string
	Roles []string // used only when SyncRoles is set
	Sid   string   // the provider's session, for its back-channel sign-out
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

// secondFactors are the RFC 8176 methods that count as a second factor.
var secondFactors = []string{"mfa", "otp", "hwk", "sc", "sms"}

func (x ExternalIdentity) secondFactor() bool {
	for _, m := range x.AMR {
		if contains(secondFactors, m) {
			return true
		}
	}
	return false
}

// externalPerson finds the person behind a provider's account. After the
// first sign-in only the provider's own subject counts: an e-mail address
// can change hands. The address is used once, to make that link, and
// matches the address people sign in with, never the one they typed on
// their profile.
func (s *Service) externalPerson(ctx context.Context, x ExternalIdentity, email string) (*store.UserProfile, error) {
	if x.Subject == "" {
		return nil, fmt.Errorf("%w: the sign-in gave no account id", ErrForbidden)
	}
	l, err := s.S.GetExternalLink(ctx, x.Issuer, x.Subject)
	if err == nil {
		u, err := s.S.GetUser(ctx, l.UserID)
		if err == nil || !isNotFound(err) {
			return u, err
		}
	} else if !isNotFound(err) {
		return nil, err
	}
	if email == "" {
		return nil, fmt.Errorf("%w: the sign-in gave no e-mail address", ErrForbidden)
	}
	if x.EmailUnverified {
		return nil, fmt.Errorf("%w: the sign-in provider has not confirmed the address %s", ErrForbidden, email)
	}
	uid := email
	if cr, err := s.S.GetCredential(ctx, email); err == nil {
		uid = cr.UserID
	} else if !isNotFound(err) {
		return nil, err
	}
	u, err := s.S.GetUser(ctx, uid)
	if isNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if o, err := s.S.ExternalLinkOf(ctx, x.Issuer, u.ID); err == nil && o.Subject != x.Subject {
		return nil, fmt.Errorf("%w: %s is already tied to another account of the sign-in provider; ask an administrator", ErrForbidden, email)
	} else if err != nil && !isNotFound(err) {
		return nil, err
	}
	return u, nil
}

// ResetExternalLinks lets an administrator untie a person from their
// provider accounts; the next sign-in with their address ties them again.
func (s *Service) ResetExternalLinks(ctx context.Context, by Actor, userID string) error {
	if !isAdmin(by) {
		return ErrForbidden
	}
	if err := s.record(ctx, by, "user.external.reset", "user", userID, nil, func(ctx context.Context) error { return s.S.DeleteExternalLinks(ctx, userID) }); err != nil {
		return err
	}
	return nil
}

// SignInExternal starts a session for a person the provider confirmed. The
// provider checks the password; when a second factor is required here, the
// provider has to say that it asked for one.
func (s *Service) SignInExternal(ctx context.Context, x ExternalIdentity, o ExternalOptions, ci ...ClientInfo) (*SignInResult, error) {
	info := firstInfo(ci)
	email := strings.ToLower(strings.TrimSpace(x.Email))
	u, err := s.externalPerson(ctx, x, email)
	if err != nil {
		s.logSignIn(ctx, firstNonEmpty(email, x.Subject), "", "failure", info)
		return nil, err
	}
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
		if err := s.record(ctx, SystemActor("sso"), "user.create", "user", u.ID, map[string]any{"via": "sso", "roles": u.Roles}, func(ctx context.Context) error { return s.S.PutUser(ctx, u) }); err != nil {
			return nil, err
		}
		s.flushIDs(ctx, store.KindUser)
	} else if o.SyncRoles {
		before := u.Roles
		u.Roles = x.Roles
		if x.Name != "" {
			u.Name = x.Name
		}
		save := func(ctx context.Context) error { return s.S.PutUser(ctx, u) }
		if slices.Equal(before, u.Roles) {
			err = save(ctx)
		} else {
			err = s.record(ctx, SystemActor("sso"), "user.roles", "user", u.ID, map[string]any{"via": "sso", "from": before, "to": u.Roles}, save)
		}
		if err != nil {
			return nil, err
		}
	}
	if u.EmailSelf && email != "" && !x.EmailUnverified && u.EmailProof != email {
		u.EmailProof = email
		if err := s.S.PutUser(ctx, u); err != nil {
			return nil, err
		}
	}
	if !u.Works(s.Now()) {
		s.logSignIn(ctx, email, u.ID, "inactive", info)
		return nil, fmt.Errorf("%w: this account is not active", ErrForbidden)
	}
	if err := s.S.PutExternalLink(ctx, &store.ExternalLink{Issuer: x.Issuer, Subject: x.Subject, UserID: u.ID, At: s.Now()}); err != nil {
		return nil, err
	}
	setup := false
	if s.mfaNeeded(ctx, u) && !x.secondFactor() && !s.SecuritySettings(ctx).TrustProviderMFA {
		cr, err := s.account(ctx, u)
		switch {
		case err != nil:
			s.logSignIn(ctx, email, u.ID, "mfa_failed", info)
			return nil, fmt.Errorf("%w: your account needs a second factor and the sign-in provider did not confirm one", ErrForbidden)
		case enrolled(cr):
			s.logSignIn(ctx, email, u.ID, "mfa_failed", info)
			return nil, fmt.Errorf("%w: your account needs a second factor; sign in here with your password and code", ErrForbidden)
		}
		setup = true // nothing but the set-up works until it is done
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
		Token:    s.signToken(tokenClaims{Sub: u.ID, Exp: ss.Expires.Unix(), Sid: ss.ID, X: true, MS: setup, T: s.tenantOf(ctx)}),
		Expires:  ss.Expires,
		User:     Actor{ID: u.ID, Name: u.Name, Roles: u.Roles},
		MFASetup: setup,
	}, nil
}

// EndExternalSessions ends the sessions started from a provider session
// (its back-channel sign-out).
func (s *Service) EndExternalSessions(ctx context.Context, sid string) int {
	n, _ := s.S.DeleteExtSessions(ctx, sid)
	return n
}
