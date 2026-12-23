package app

// Self-registration for external people. With Settings.SignUp.Approval set
// the registrant gives name, e-mail, phone, position, a user type (which
// maps to roles) and their organisation; a verification link is e-mailed
// through the outbox; once verified the account is either active at once
// ("auto") or waits for an organisation administrator or a system
// administrator ("approval"), who are notified.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const verifyTTL = 48 * time.Hour

type RegisterInput struct {
	Email        string `json:"email"`
	Name         string `json:"name"`
	Password     string `json:"password"`
	Phone        string `json:"phone"`
	Position     string `json:"position"`
	UserType     string `json:"userType"`
	Organization string `json:"organization"`
}

// RegisterResult is either a session (immediate sign-up) or the status of
// the registration.
type RegisterResult struct {
	*SignInResult
	Status string `json:"status,omitempty"` // unverified
}

// Register creates an account from the sign-in page. linkBase is the web
// address the verification link points to.
func (s *Service) Register(ctx context.Context, in RegisterInput, linkBase string) (*RegisterResult, error) {
	set := s.signUpSettings(ctx)
	if !set.Open {
		return nil, fmt.Errorf("%w: sign-up is closed; ask an administrator for an account", ErrForbidden)
	}
	roles := set.Roles
	if len(set.UserTypes) > 0 {
		ut, ok := s.userType(ctx, in.UserType)
		if !ok {
			return nil, invalid("choose a user type")
		}
		roles = ut.Roles
	}
	org := strings.TrimSpace(in.Organization)
	if org != "" || set.RequireOrganization {
		o, err := s.S.GetOrg(ctx, org)
		if err != nil || !o.InEffect(s.Now()) {
			return nil, invalid("choose your organisation from the list")
		}
		org = o.Code
	}
	if set.Approval == "" { // immediate accounts, as before
		res, err := s.createAccount(ctx, in.Email, in.Name, in.Password, roles)
		if err != nil {
			return nil, err
		}
		if u, err := s.S.GetUser(ctx, res.User.ID); err == nil {
			u.Organization, u.Phone, u.Position, u.UserType = org, strings.TrimSpace(in.Phone), strings.TrimSpace(in.Position), in.UserType
			_ = s.S.PutUser(ctx, u)
		}
		return &RegisterResult{SignInResult: res}, nil
	}
	email, err := normEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, invalid("give your name")
	}
	if err := s.checkPassword(ctx, in.Password, nil); err != nil {
		return nil, err
	}
	if _, err := s.S.GetCredential(ctx, email); err == nil {
		return nil, invalid("an account with this e-mail already exists")
	}
	u := &store.UserProfile{ID: email, Name: strings.TrimSpace(in.Name), Email: email, Roles: roles, Active: false,
		Organization: org, Phone: strings.TrimSpace(in.Phone), Position: strings.TrimSpace(in.Position), UserType: in.UserType}
	if err := s.S.PutUser(ctx, u); err != nil {
		return nil, err
	}
	if err := s.setPassword(ctx, email, u.ID, in.Password, false); err != nil {
		return nil, err
	}
	tok := make([]byte, 24)
	_, _ = rand.Read(tok)
	t := base64.RawURLEncoding.EncodeToString(tok)
	now := s.Now()
	reg := &store.Registration{Email: email, Name: u.Name, Phone: u.Phone, Position: u.Position, UserType: u.UserType,
		Organization: org, Status: "unverified", TokenHash: hashCode(t), CreatedAt: now}
	if err := s.S.PutRegistration(ctx, reg); err != nil {
		return nil, err
	}
	link := strings.TrimRight(linkBase, "/") + "/signup/verify?token=" + url.QueryEscape(t)
	_ = s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", To: email, Subject: "Confirm your e-mail address",
		Body: "Open this link to confirm your e-mail address (valid for 48 hours):\n\n" + link, Status: "pending", NextRunAt: now, CreatedAt: now})
	s.writeLog(ctx, "account.registered", "Registration: "+email, map[string]any{"user": email, "organization": org})
	return &RegisterResult{Status: "unverified"}, nil
}

// VerifyEmail confirms the address of a registration and returns its new
// status (approved or pending).
func (s *Service) VerifyEmail(ctx context.Context, token string) (string, error) {
	h := hashCode(token)
	regs, err := s.S.ListRegistrations(ctx)
	if err != nil {
		return "", err
	}
	for _, r := range regs {
		if r.TokenHash == "" || r.TokenHash != h {
			continue
		}
		if s.Now().Sub(r.CreatedAt) > verifyTTL {
			return "", invalid("the link has expired; register again")
		}
		r.TokenHash = ""
		if s.signUpSettings(ctx).Approval == "auto" {
			r.Status = "approved"
			if err := s.activate(ctx, r.Email, true); err != nil {
				return "", err
			}
		} else {
			r.Status = "pending"
			for _, a := range s.approvers(ctx, r.Organization) {
				s.notify(ctx, a, "registration", "Account waiting for approval: "+r.Name, "/admin/registrations")
			}
		}
		if err := s.S.PutRegistration(ctx, r); err != nil {
			return "", err
		}
		return r.Status, nil
	}
	return "", invalid("the link is not valid or was already used")
}

func (s *Service) activate(ctx context.Context, email string, on bool) error {
	cr, err := s.S.GetCredential(ctx, email)
	if err != nil {
		return err
	}
	u, err := s.S.GetUser(ctx, cr.UserID)
	if err != nil {
		return err
	}
	u.Active = on
	return s.S.PutUser(ctx, u)
}

// Registrations lists registrations an approver may decide.
func (s *Service) Registrations(ctx context.Context, by Actor, status string) ([]*store.Registration, error) {
	if !isAdmin(by) && !contains(by.Roles, RoleOrgAdmin) {
		return nil, ErrForbidden
	}
	regs, err := s.S.ListRegistrations(ctx)
	if err != nil {
		return nil, err
	}
	mine := s.orgOf(ctx, by.ID)
	out := []*store.Registration{}
	for _, r := range regs {
		if status != "" && r.Status != status {
			continue
		}
		if !isAdmin(by) && (mine == "" || !strings.EqualFold(r.Organization, mine)) {
			continue
		}
		c := *r
		c.TokenHash = ""
		out = append(out, &c)
	}
	return out, nil
}

// DecideRegistration approves or rejects a verified registration.
func (s *Service) DecideRegistration(ctx context.Context, by Actor, email string, approve bool) (*store.Registration, error) {
	r, err := s.S.GetRegistration(ctx, email)
	if err != nil {
		return nil, err
	}
	if !isAdmin(by) {
		mine := s.orgOf(ctx, by.ID)
		if !contains(by.Roles, RoleOrgAdmin) || mine == "" || !strings.EqualFold(r.Organization, mine) {
			return nil, ErrForbidden
		}
	}
	if r.Status != "pending" {
		return nil, invalid("this registration is %s", r.Status)
	}
	now := s.Now()
	r.Status, r.DecidedBy, r.DecidedAt = "rejected", by.ID, &now
	if approve {
		r.Status = "approved"
	}
	subject, body := "Your account was not approved", "Your registration was not approved. Contact your organisation's administrator for details."
	if approve {
		subject, body = "Your account is ready", "Your registration was approved. You can now sign in."
	}
	if err := s.record(ctx, by, "registration."+r.Status, "user", r.Email, map[string]any{"organization": r.Organization}, func(ctx context.Context) error {
		if err := s.activate(ctx, r.Email, approve); err != nil {
			return err
		}
		if err := s.S.PutRegistration(ctx, r); err != nil {
			return err
		}
		return s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", To: r.Email, Subject: subject, Body: body, Status: "pending", NextRunAt: now, CreatedAt: now})
	}); err != nil {
		return nil, err
	}
	c := *r
	c.TokenHash = ""
	return &c, nil
}

// SignUpOptions is what the registration page offers.
type SignUpOptions struct {
	UserTypes           []map[string]string `json:"userTypes"`
	Verify              bool                `json:"verify"` // an e-mail link must be confirmed
	Approval            bool                `json:"approval"`
	RequireOrganization bool                `json:"requireOrganization"`
	Organizations       bool                `json:"organizations"` // any organisation exists
	MinLength           int                 `json:"minLength"`
	Classes             int                 `json:"classes"`
}

func (s *Service) SignUpOptions(ctx context.Context) SignUpOptions {
	set := s.signUpSettings(ctx)
	p := s.SecuritySettings(ctx).Password
	o := SignUpOptions{UserTypes: []map[string]string{}, Verify: set.Approval != "", Approval: set.Approval == "approval",
		RequireOrganization: set.RequireOrganization, MinLength: p.MinLength, Classes: p.Classes}
	for _, t := range set.UserTypes {
		o.UserTypes = append(o.UserTypes, map[string]string{"key": t.Key, "label": t.Label})
	}
	if os, err := s.S.ListOrgs(ctx); err == nil && len(os) > 0 {
		o.Organizations = true
	}
	return o
}
