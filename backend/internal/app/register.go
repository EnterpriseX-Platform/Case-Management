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
	"slices"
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
			u.Organization, u.OrgSelf, u.Phone, u.Position, u.UserType = org, org != "", strings.TrimSpace(in.Phone), strings.TrimSpace(in.Position), in.UserType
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
		Organization: org, OrgSelf: org != "", Phone: strings.TrimSpace(in.Phone), Position: strings.TrimSpace(in.Position), UserType: in.UserType}
	defer s.flushIDs(ctx, store.KindUser, store.KindRegistration)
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
	_ = s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", Personal: true, To: email, Subject: "Confirm your e-mail address",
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

// DecideRegistration approves or rejects a verified registration as it is.
func (s *Service) DecideRegistration(ctx context.Context, by Actor, email string, approve bool) (*store.Registration, error) {
	return s.DecideSignUp(ctx, by, email, approve, SignUpDecision{})
}

// SignUpDecision is what goes with the answer to somebody who signed up.
type SignUpDecision struct {
	Reason       string    `json:"reason"` // of a refusal
	UserType     *string   `json:"userType,omitempty"`
	Until        *string   `json:"until,omitempty"`
	Roles        *[]string `json:"roles,omitempty"`        // administrators only; else those of the user type
	Organization *string   `json:"organization,omitempty"` // administrators only
}

// DecideSignUp approves a verified registration with what the person gets, or
// refuses it with a reason. An organisation administrator chooses among the
// kinds of users, never roles or another organisation.
func (s *Service) DecideSignUp(ctx context.Context, by Actor, email string, approve bool, d SignUpDecision) (*store.Registration, error) {
	r, err := s.S.GetRegistration(ctx, email)
	if err != nil {
		return nil, err
	}
	if !isAdmin(by) {
		mine := s.orgOf(ctx, by.ID)
		if !contains(by.Roles, RoleOrgAdmin) || mine == "" || !strings.EqualFold(r.Organization, mine) {
			return nil, ErrForbidden
		}
		if d.Roles != nil || d.Organization != nil {
			return nil, fmt.Errorf("%w: only administrators choose roles and the organisation", ErrForbidden)
		}
	}
	if r.Status != "pending" {
		return nil, invalid("this registration is %s", r.Status)
	}
	now := s.Now()
	r.Status, r.DecidedBy, r.DecidedAt = "rejected", by.ID, &now
	if r.Reason = cut(strings.TrimSpace(d.Reason), 1000); r.Reason == "" && !approve {
		return nil, invalid("say why, the person gets the reason by e-mail")
	}
	subject, body := "บัญชีของคุณไม่ได้รับอนุมัติ / Your account was not approved",
		"การลงทะเบียนของคุณไม่ได้รับอนุมัติ ติดต่อผู้ดูแลระบบของหน่วยงานหากต้องการสอบถาม\nYour registration was not approved. Contact the administrator of your organisation if you have questions."
	if r.Reason != "" {
		body += "\n\nเหตุผล / Reason:\n" + r.Reason
	}
	if approve {
		r.Status, r.Reason = "approved", ""
		subject, body = "บัญชีของคุณพร้อมใช้งานแล้ว / Your account is ready", "การลงทะเบียนได้รับอนุมัติแล้ว คุณเข้าสู่ระบบได้\nYour registration was approved. You can now sign in."
		if b := webBase(); b != "" {
			body += "\n\n" + b + s.TenantPath(ctx)
		}
	}
	said := map[string]any{"organization": r.Organization, "reason": r.Reason}
	if err := s.record(ctx, by, "registration."+r.Status, "user", r.Email, said, func(ctx context.Context) error {
		if approve {
			if err := s.giveAtSignUp(ctx, r, d, said); err != nil {
				return err
			}
		}
		if err := s.activate(ctx, r.Email, approve); err != nil {
			return err
		}
		if err := s.S.PutRegistration(ctx, r); err != nil {
			return err
		}
		return s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", Personal: true, To: r.Email, Subject: subject, Body: body, Status: "pending", NextRunAt: now, CreatedAt: now})
	}); err != nil {
		return nil, err
	}
	c := *r
	c.TokenHash = ""
	return &c, nil
}

// giveAtSignUp puts the kind of user, roles, organisation and last day that
// were decided onto the account; said takes them for the trail.
func (s *Service) giveAtSignUp(ctx context.Context, r *store.Registration, d SignUpDecision, said map[string]any) error {
	cr, err := s.S.GetCredential(ctx, r.Email)
	if err != nil {
		return err
	}
	u, err := s.S.GetUser(ctx, cr.UserID)
	if err != nil {
		return err
	}
	if d.UserType != nil && *d.UserType != u.UserType {
		ut, ok := s.userType(ctx, *d.UserType)
		if !ok {
			return invalid("unknown user type %q", *d.UserType)
		}
		u.UserType, u.Roles = ut.Key, slices.Clone(ut.Roles)
	}
	if d.Roles != nil {
		roles := []string{}
		for _, x := range *d.Roles {
			if x = strings.TrimSpace(x); strings.HasPrefix(x, "cm:") {
				return invalid("the role is reserved: %s", x)
			} else if x != "" && !contains(roles, x) {
				roles = append(roles, x)
			}
		}
		u.Roles = roles
	}
	if d.Organization != nil {
		if *d.Organization != "" {
			o, err := s.S.GetOrg(ctx, *d.Organization)
			if err != nil {
				return invalid("there is no organisation with this code: %s", *d.Organization)
			}
			d.Organization = &o.Code
		}
		u.Organization = *d.Organization
	}
	u.OrgSelf = false // who approves agrees with the unit too
	if d.Until != nil {
		if err := checkUntil(*d.Until); err != nil {
			return err
		}
		u.Until = *d.Until
	}
	r.UserType, r.Organization = u.UserType, u.Organization
	said["organization"], said["roles"], said["userType"], said["until"] = u.Organization, u.Roles, u.UserType, u.Until
	return s.S.PutUser(ctx, u)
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
