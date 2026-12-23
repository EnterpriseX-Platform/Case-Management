package app

// The address a person signs in with, and the change of the address that
// notifications go to. They are kept apart: a person may change where their
// notifications go, never whose account they are.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const emailChangeTTL = 24 * time.Hour

// account returns a person's own built-in account. An account that belongs
// to somebody else is never returned, whatever address the profile shows.
func (s *Service) account(ctx context.Context, u *store.UserProfile) (*store.Credential, error) {
	if u == nil {
		return nil, store.ErrNotFound
	}
	for _, e := range []string{u.Login, u.Email, u.ID} {
		if e == "" {
			continue
		}
		cr, err := s.S.GetCredential(ctx, e)
		if err == nil && cr.UserID == u.ID {
			return cr, nil
		}
		if err != nil && !isNotFound(err) {
			return nil, err
		}
	}
	return nil, store.ErrNotFound
}

// SignInAddress is the address that identifies a person to other systems:
// the one of their account here, never one they typed themselves.
func (s *Service) SignInAddress(ctx context.Context, u *store.UserProfile) string {
	if cr, err := s.account(ctx, u); err == nil {
		return cr.Email
	}
	return ""
}

// NeedsCode says whether a person has a second factor that must be asked for.
func (s *Service) NeedsCode(ctx context.Context, u *store.UserProfile) bool {
	if s.SecuritySettings(ctx).MFA == "off" {
		return false
	}
	cr, err := s.account(ctx, u)
	return err == nil && enrolled(cr)
}

// RequestEmailChange sends a confirmation link to the new notification
// address; it is used only after the link was opened by the same person.
func (s *Service) RequestEmailChange(ctx context.Context, by Actor, email, base string) (*store.UserProfile, error) {
	u, err := s.S.GetUser(ctx, by.ID)
	if err != nil {
		return nil, err
	}
	if email = strings.TrimSpace(email); email == "" || strings.EqualFold(email, u.Email) {
		u.PendingEmail = ""
		return u, s.S.PutUser(ctx, u)
	}
	if email, err = normEmail(email); err != nil {
		return nil, err
	}
	if !MailReady() {
		return nil, invalid("this system sends no e-mail, so the address cannot be confirmed; ask an administrator to change it")
	}
	if u.PendingEmail == email && u.PendingAt != nil && s.Now().Sub(*u.PendingAt) < time.Minute {
		return u, nil // sent a moment ago
	}
	now := s.Now()
	u.PendingEmail, u.PendingAt = email, &now
	tok := s.signToken(tokenClaims{Sub: u.ID, Exp: now.Add(emailChangeTTL).Unix(), St: "email", E: email, T: s.tenantOf(ctx)})
	link := strings.TrimRight(base, "/") + s.TenantPath(ctx) + "/profile?email=" + url.QueryEscape(tok)
	return u, s.record(ctx, by, "user.email.request", "user", u.ID, map[string]any{"email": email}, func(ctx context.Context) error {
		if err := s.S.PutUser(ctx, u); err != nil {
			return err
		}
		return s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", Personal: true, To: email, Subject: "Confirm your e-mail address",
			Body: "Open this link, signed in as " + u.Name + ", to receive notifications at this address:\n\n" + link +
				"\n\nThe link works for 24 hours. If you did not ask for this, ignore this message.\n",
			Status: "pending", NextRunAt: now, CreatedAt: now})
	})
}

// ConfirmEmailChange finishes the change with the token from the link.
func (s *Service) ConfirmEmailChange(ctx context.Context, by Actor, token string) (*store.UserProfile, error) {
	c, ok := s.parseToken(token)
	if !ok || c.St != "email" || c.T != s.tenantOf(ctx) || s.Now().Unix() > c.Exp {
		return nil, invalid("this link is not valid any more; ask for a new one")
	}
	if c.Sub != by.ID {
		return nil, fmt.Errorf("%w: this link is for another account", ErrForbidden)
	}
	u, err := s.S.GetUser(ctx, by.ID)
	if err != nil {
		return nil, err
	}
	if u.PendingEmail == "" || !strings.EqualFold(u.PendingEmail, c.E) {
		return nil, invalid("this link is not valid any more; ask for a new one")
	}
	old := u.Email
	if !u.EmailSelf {
		u.EmailSelf, u.EmailProof = true, old
	}
	u.Email, u.PendingEmail, u.PendingAt = c.E, "", nil
	if err := s.record(ctx, by, "user.email.change", "user", u.ID, map[string]any{"from": old, "to": u.Email}, func(ctx context.Context) error { return s.S.PutUser(ctx, u) }); err != nil {
		return nil, err
	}
	if old != "" && !strings.EqualFold(old, u.Email) {
		now := s.Now()
		_ = s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", Personal: true, To: old, Subject: "Your notification address was changed",
			Body: "Notifications now go to another address. If you did not do this, tell your administrator.\n", Status: "pending", NextRunAt: now, CreatedAt: now})
	}
	return u, nil
}

func isNotFound(err error) bool { return errors.Is(err, store.ErrNotFound) }
