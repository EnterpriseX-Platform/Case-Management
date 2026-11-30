package app

// Built-in sign-in: e-mail and password accounts kept by the system itself
// (bcrypt hashes), signed session tokens, lock-out after repeated failures,
// a first administrator created from ADMIN_EMAIL / ADMIN_PASSWORD, optional
// self sign-up, and temporary passwords set by administrators.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const (
	MinPasswordLen = 8
	maxFailures    = 5
	lockFor        = 15 * time.Minute
	SessionTTL     = 12 * time.Hour
)

var ErrBadLogin = errors.New("the e-mail or password is not correct")

var (
	dummyOnce sync.Once
	dummy     []byte
)

func dummyHash() []byte {
	dummyOnce.Do(func() { dummy, _ = bcrypt.GenerateFromPassword([]byte("not-a-password"), 12) })
	return dummy
}

type SignInResult struct {
	Token      string    `json:"token"`
	Expires    time.Time `json:"expires"`
	User       Actor     `json:"user"`
	MustChange bool      `json:"mustChange,omitempty"`
}

type tokenClaims struct {
	Sub string `json:"sub"`
	Exp int64  `json:"exp"`
	V   int64  `json:"v"`            // password change time: older tokens stop working
	MC  bool   `json:"mc,omitempty"` // must change the password before anything else
}

func (s *Service) tokenKey() []byte {
	h := sha256.Sum256(append([]byte("cm-session:"), s.Secret...))
	return h[:]
}

func (s *Service) signToken(c tokenClaims) string {
	b, _ := json.Marshal(c)
	body := base64.RawURLEncoding.EncodeToString(b)
	m := hmac.New(sha256.New, s.tokenKey())
	m.Write([]byte(body))
	return "cm1." + body + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// VerifyToken checks a session token and returns the person behind it.
func (s *Service) VerifyToken(ctx context.Context, tok string) (Actor, bool, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || parts[0] != "cm1" {
		return Actor{}, false, ErrForbidden
	}
	m := hmac.New(sha256.New, s.tokenKey())
	m.Write([]byte(parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, m.Sum(nil)) {
		return Actor{}, false, ErrForbidden
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c tokenClaims
	if json.Unmarshal(raw, &c) != nil || s.Now().Unix() > c.Exp {
		return Actor{}, false, ErrForbidden
	}
	u, err := s.S.GetUser(ctx, c.Sub)
	if err != nil || u == nil || !u.Active {
		return Actor{}, false, ErrForbidden
	}
	if cr, err := s.S.GetCredential(ctx, u.Email); err != nil || cr.ChangedAt.UnixNano() != c.V {
		return Actor{}, false, ErrForbidden // password changed or account removed
	}
	return Actor{ID: u.ID, Name: u.Name, Roles: u.Roles}, c.MC, nil
}

func validPassword(p string) error {
	if len([]rune(p)) < MinPasswordLen {
		return invalid("the password needs at least %d characters", MinPasswordLen)
	}
	return nil
}

func normEmail(e string) (string, error) {
	e = strings.ToLower(strings.TrimSpace(e))
	if a, err := mail.ParseAddress(e); err != nil || a.Address != e {
		return "", invalid("%q is not an e-mail address", e)
	}
	return e, nil
}

func (s *Service) setPassword(ctx context.Context, email, userID, password string, mustChange bool) error {
	h, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	return s.S.PutCredential(ctx, &store.Credential{Email: email, UserID: userID, Hash: string(h), MustChange: mustChange, ChangedAt: s.Now()})
}

func (s *Service) issue(u *store.UserProfile, cr *store.Credential) *SignInResult {
	exp := s.Now().Add(SessionTTL)
	return &SignInResult{
		Token:      s.signToken(tokenClaims{Sub: u.ID, Exp: exp.Unix(), V: cr.ChangedAt.UnixNano(), MC: cr.MustChange}),
		Expires:    exp,
		User:       Actor{ID: u.ID, Name: u.Name, Roles: u.Roles},
		MustChange: cr.MustChange,
	}
}

// SignIn checks an e-mail and password.
func (s *Service) SignIn(ctx context.Context, email, password string) (*SignInResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	cr, err := s.S.GetCredential(ctx, email)
	if err != nil {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password)) // take as long as a real check
		return nil, ErrBadLogin
	}
	now := s.Now()
	if cr.LockedUntil != nil && now.Before(*cr.LockedUntil) {
		return nil, fmt.Errorf("%w: too many attempts, try again after %s", ErrForbidden, cr.LockedUntil.Format("15:04"))
	}
	if bcrypt.CompareHashAndPassword([]byte(cr.Hash), []byte(password)) != nil {
		cr.Failed++
		if cr.Failed >= maxFailures {
			t := now.Add(lockFor)
			cr.LockedUntil, cr.Failed = &t, 0
		}
		_ = s.S.PutCredential(ctx, cr)
		s.writeLog(ctx, "signin.failed", "Sign-in failed for "+email, map[string]any{"level": "warn", "user": email})
		return nil, ErrBadLogin
	}
	u, err := s.S.GetUser(ctx, cr.UserID)
	if err != nil || u == nil || !u.Active {
		return nil, fmt.Errorf("%w: this account is not active", ErrForbidden)
	}
	if cr.Failed > 0 || cr.LockedUntil != nil {
		cr.Failed, cr.LockedUntil = 0, nil
		_ = s.S.PutCredential(ctx, cr)
	}
	s.writeLog(ctx, "signin", "Signed in: "+email, map[string]any{"user": email})
	return s.issue(u, cr), nil
}

// ChangePassword lets a signed-in person set a new password.
func (s *Service) ChangePassword(ctx context.Context, by Actor, current, next string) (*SignInResult, error) {
	u, err := s.S.GetUser(ctx, by.ID)
	if err != nil || u == nil || u.Email == "" {
		return nil, invalid("this account has no password")
	}
	cr, err := s.S.GetCredential(ctx, u.Email)
	if err != nil {
		return nil, invalid("this account has no password")
	}
	if bcrypt.CompareHashAndPassword([]byte(cr.Hash), []byte(current)) != nil {
		return nil, invalid("the current password is not correct")
	}
	if err := validPassword(next); err != nil {
		return nil, err
	}
	if current == next {
		return nil, invalid("choose a password different from the current one")
	}
	if err := s.setPassword(ctx, u.Email, u.ID, next, false); err != nil {
		return nil, err
	}
	cr, _ = s.S.GetCredential(ctx, u.Email)
	s.audit(ctx, by, "password.change", "user", u.ID, nil)
	return s.issue(u, cr), nil
}

// SetUserPassword lets an administrator give someone a password (temporary
// by default: it must be changed at the next sign-in).
func (s *Service) SetUserPassword(ctx context.Context, by Actor, userID, password string, temporary bool) error {
	if !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	u, err := s.S.GetUser(ctx, userID)
	if err != nil || u == nil {
		return store.ErrNotFound
	}
	email, err := normEmail(u.Email)
	if err != nil {
		return invalid("give this person an e-mail address first")
	}
	if err := validPassword(password); err != nil {
		return err
	}
	if err := s.setPassword(ctx, email, u.ID, password, temporary); err != nil {
		return err
	}
	s.audit(ctx, by, "password.set", "user", u.ID, map[string]any{"temporary": temporary})
	return nil
}

func (s *Service) signUpSettings(ctx context.Context) store.SignUp {
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil && st.SignUp != nil {
		return *st.SignUp
	}
	return store.SignUp{}
}

// SignUpOpen says whether people may create their own account.
func (s *Service) SignUpOpen(ctx context.Context) bool { return s.signUpSettings(ctx).Open }

func (s *Service) SignUpSettings(ctx context.Context, by Actor) (store.SignUp, error) {
	if !by.Has(RoleAdmin) {
		return store.SignUp{}, ErrForbidden
	}
	return s.signUpSettings(ctx), nil
}

func (s *Service) SaveSignUpSettings(ctx context.Context, by Actor, in store.SignUp) (store.SignUp, error) {
	if !by.Has(RoleAdmin) {
		return in, ErrForbidden
	}
	st, err := s.S.GetSettings(ctx)
	if err != nil || st == nil {
		st = &store.Settings{}
	}
	st.SignUp = &in
	if err := s.S.PutSettings(ctx, st); err != nil {
		return in, err
	}
	s.audit(ctx, by, "signup.settings", "settings", "signup", map[string]any{"open": in.Open, "roles": in.Roles})
	return in, nil
}

// SignUp creates an account when sign-up is open.
func (s *Service) SignUp(ctx context.Context, email, name, password string) (*SignInResult, error) {
	set := s.signUpSettings(ctx)
	if !set.Open {
		return nil, fmt.Errorf("%w: sign-up is closed; ask an administrator for an account", ErrForbidden)
	}
	return s.createAccount(ctx, email, name, password, set.Roles)
}

func (s *Service) createAccount(ctx context.Context, email, name, password string, roles []string) (*SignInResult, error) {
	email, err := normEmail(email)
	if err != nil {
		return nil, err
	}
	if err := validPassword(password); err != nil {
		return nil, err
	}
	if _, err := s.S.GetCredential(ctx, email); err == nil {
		return nil, invalid("an account with this e-mail already exists")
	}
	if strings.TrimSpace(name) == "" {
		name = strings.Split(email, "@")[0]
	}
	u, _ := s.S.GetUser(ctx, email)
	if u == nil {
		u = &store.UserProfile{ID: email, Name: strings.TrimSpace(name), Email: email, Roles: roles, Active: true}
	} else {
		u.Email, u.Active = email, true
		if len(u.Roles) == 0 {
			u.Roles = roles
		}
	}
	if err := s.S.PutUser(ctx, u); err != nil {
		return nil, err
	}
	if err := s.setPassword(ctx, email, u.ID, password, false); err != nil {
		return nil, err
	}
	cr, _ := s.S.GetCredential(ctx, email)
	s.writeLog(ctx, "account.created", "Account created: "+email, map[string]any{"user": email})
	return s.issue(u, cr), nil
}

// EnsureFirstAdmin creates the first administrator from ADMIN_EMAIL and
// ADMIN_PASSWORD when that e-mail has no account yet. The account gets the
// first sign-in role mapped to administrator rights.
func (s *Service) EnsureFirstAdmin(ctx context.Context) {
	email, pw := strings.TrimSpace(os.Getenv("ADMIN_EMAIL")), os.Getenv("ADMIN_PASSWORD")
	if email == "" || pw == "" {
		return
	}
	cr, err := s.S.GetCredential(ctx, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("first administrator: reading the account failed", "err", err)
		return
	}
	if err == nil {
		// ADMIN_PASSWORD_RESET=<id> sets the password again, once per id
		rid := os.Getenv("ADMIN_PASSWORD_RESET")
		switch {
		case rid == "":
			slog.Info("first administrator exists", "email", cr.Email)
		case rid == cr.ResetID:
			slog.Info("administrator password reset already applied", "email", cr.Email, "reset", rid)
		default:
			if err := validPassword(pw); err != nil {
				slog.Error("administrator password reset", "err", err)
				return
			}
			if err := s.setPassword(ctx, cr.Email, cr.UserID, pw, false); err != nil {
				slog.Error("administrator password reset", "err", err)
				return
			}
			n, err := s.S.GetCredential(ctx, email)
			if err != nil {
				slog.Error("administrator password reset", "err", err)
				return
			}
			n.ResetID = rid
			if err := s.S.PutCredential(ctx, n); err != nil {
				slog.Error("administrator password reset", "err", err)
				return
			}
			slog.Info("administrator password reset", "email", cr.Email, "reset", rid)
		}
		return
	}
	// the organisation's own administrator role name (CM_ADMIN_ROLES), never an internal key
	role := RoleAdmin
	for _, r := range strings.Split(os.Getenv("CM_ADMIN_ROLES"), ",") {
		if r = strings.TrimSpace(r); r != "" && !strings.HasPrefix(r, "cm:") {
			role = r
			break
		}
	}
	if role == RoleAdmin {
		for _, r := range s.SystemRoles(ctx)["admin"] {
			if !strings.HasPrefix(r, "cm:") {
				role = r
				break
			}
		}
	}
	if _, err := s.createAccount(ctx, email, "Administrator", pw, []string{role}); err != nil {
		slog.Error("first administrator", "err", err)
		return
	}
	slog.Info("first administrator created", "email", strings.ToLower(email))
}
