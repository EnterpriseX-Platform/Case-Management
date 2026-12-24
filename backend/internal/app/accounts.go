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

// PasswordCost is the bcrypt work factor (tests lower it).
var PasswordCost = 12

func dummyHash() []byte {
	dummyOnce.Do(func() { dummy, _ = bcrypt.GenerateFromPassword([]byte("not-a-password"), PasswordCost) })
	return dummy
}

type SignInResult struct {
	Token      string    `json:"token,omitempty"`
	Expires    time.Time `json:"expires,omitempty"`
	User       Actor     `json:"user,omitempty"`
	MustChange bool      `json:"mustChange,omitempty"`
	// MFASetup: policy requires a second factor the person has not set up;
	// the session only reaches the set-up routes until it is done.
	MFASetup bool `json:"mfaSetup,omitempty"`
	// MFA is set (and Token empty) when a code is needed to finish.
	MFA *MFAChallenge `json:"mfa,omitempty"`
}

type tokenClaims struct {
	Sub string `json:"sub"`
	Exp int64  `json:"exp"`
	V   int64  `json:"v"`             // password change time: older tokens stop working
	MC  bool   `json:"mc,omitempty"`  // must change the password before anything else
	Sid string `json:"sid,omitempty"` // session (idle timeout, sign-out)
	St  string `json:"st,omitempty"`  // "mfa": half-finished sign-in, not a session
	MS  bool   `json:"ms,omitempty"`  // must set up a second factor
	X   bool   `json:"x,omitempty"`   // signed in through an outside OpenID provider (no password here)
	T   string `json:"t,omitempty"`   // tenant the session belongs to
	E   string `json:"e,omitempty"`   // St "email": the address being confirmed
}

// tenantOf is the request's tenant (the home tenant when none is named).
func (s *Service) tenantOf(ctx context.Context) string {
	if t := store.TenantOf(ctx); t != "" && t != s.HomeTenant() {
		return t
	}
	return ""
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

func (s *Service) parseToken(tok string) (tokenClaims, bool) {
	var c tokenClaims
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || parts[0] != "cm1" {
		return c, false
	}
	m := hmac.New(sha256.New, s.tokenKey())
	m.Write([]byte(parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, m.Sum(nil)) {
		return c, false
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	return c, json.Unmarshal(raw, &c) == nil
}

// TokenState is what a session token allows.
type TokenState struct {
	MustChange bool // only the password change
	MFASetup   bool // only the second-factor set-up
}

// VerifyToken checks a session token and returns the person behind it.
func (s *Service) VerifyToken(ctx context.Context, tok string) (Actor, bool, error) {
	a, st, err := s.VerifySession(ctx, tok)
	return a, st.MustChange, err
}

// VerifySession checks a session token, the session's idle timeout and
// lifetime, and returns the person behind it.
// Accounts of the public are refused here: VerifyOutsideSession is for them.
func (s *Service) VerifySession(ctx context.Context, tok string) (Actor, TokenState, error) {
	return s.verifySession(ctx, false, tok)
}

func (s *Service) verifySession(ctx context.Context, outside bool, tok string) (Actor, TokenState, error) {
	c, ok := s.parseToken(tok)
	if !ok || isOutside(c.Sub) != outside || c.St != "" || c.Sid == "" || s.Now().Unix() > c.Exp || c.T != s.tenantOf(ctx) {
		return Actor{}, TokenState{}, ErrForbidden
	}
	u, err := s.person(ctx, c.Sub)
	if err != nil || u == nil || !u.Works(s.Now()) {
		return Actor{}, TokenState{}, ErrForbidden
	}
	setup := c.MS
	var changed time.Time
	if c.X && !c.MS { // signed in elsewhere: there may be no password here
		if cr, err := s.account(ctx, u); err == nil {
			changed = cr.ChangedAt
		} else if !isNotFound(err) {
			return Actor{}, TokenState{}, err
		}
	} else {
		cr, err := s.account(ctx, u)
		if err != nil || (!c.X && cr.ChangedAt.UnixNano() != c.V) {
			return Actor{}, TokenState{}, ErrForbidden // password changed or account removed
		}
		setup = c.MS && !enrolled(cr) // set up since: the session is complete
	}
	if err := s.touchSession(ctx, c.Sid, u.ID, changed); err != nil {
		return Actor{}, TokenState{}, err
	}
	return Actor{ID: u.ID, Name: u.Name, Roles: u.Roles, Outside: outside}, TokenState{MustChange: c.MC, MFASetup: setup}, nil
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
	h, err := bcrypt.GenerateFromPassword([]byte(password), PasswordCost)
	if err != nil {
		return err
	}
	return s.S.Tx(ctx, func(ctx context.Context) error { return s.keepPassword(ctx, email, userID, string(h), mustChange) })
}

func (s *Service) keepPassword(ctx context.Context, email, userID, hash string, mustChange bool) error {
	if err := s.S.Lock(ctx, "account "+email); err != nil {
		return err
	}
	if old, err := s.S.GetCredential(ctx, email); err == nil && old.UserID != userID {
		return invalid("%s is the sign-in address of another account", email)
	} else if err != nil && !isNotFound(err) {
		return err
	}
	n := &store.Credential{Email: email, UserID: userID, Hash: hash, MustChange: mustChange, ChangedAt: s.Now()}
	if old, err := s.S.GetCredential(ctx, email); err == nil {
		// keep the second factor, the reset marker and earlier hashes for the history rule
		n.MFA, n.ResetID = old.MFA, old.ResetID
		n.History = append([]string{old.Hash}, old.History...)
		if len(n.History) > 24 {
			n.History = n.History[:24]
		}
	}
	if u, err := s.S.GetUser(ctx, userID); err == nil && u.Login != email {
		u.Login = email
		if err := s.S.PutUser(ctx, u); err != nil {
			return err
		}
	}
	return s.S.PutCredential(ctx, n)
}

func (s *Service) issue(ctx context.Context, u *store.UserProfile, cr *store.Credential, mfaSetup bool) (*SignInResult, error) {
	ss, err := s.newSession(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return &SignInResult{
		Token:      s.signToken(tokenClaims{Sub: u.ID, Exp: ss.Expires.Unix(), V: cr.ChangedAt.UnixNano(), MC: cr.MustChange, Sid: ss.ID, MS: mfaSetup, T: s.tenantOf(ctx)}),
		Expires:    ss.Expires,
		User:       Actor{ID: u.ID, Name: u.Name, Roles: u.Roles, Outside: isOutside(u.ID)},
		MustChange: cr.MustChange,
		MFASetup:   mfaSetup,
	}, nil
}

// SignIn checks an e-mail and password. When the person has a second
// factor the result carries a challenge instead of a session. It knows the
// people of the organisation only: see SignInOutside for the others.
func (s *Service) SignIn(ctx context.Context, email, password string, ci ...ClientInfo) (*SignInResult, error) {
	return s.signIn(ctx, false, email, password, firstInfo(ci))
}

func (s *Service) signIn(ctx context.Context, outside bool, email, password string, info ClientInfo) (*SignInResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	login := email
	if outside {
		login = webPrefix + email
	}
	cr, err := s.S.GetCredential(ctx, login)
	if err == nil && isOutside(cr.UserID) != outside { // "web:…" typed into the sign-in of the organisation
		err = store.ErrNotFound
	}
	if err != nil && outside { // anybody may try addresses there
		locked, err := s.guess(ctx, login, password)
		s.logSignIn(ctx, email, "", map[bool]string{true: "locked", false: "failure"}[locked], info)
		return nil, err
	}
	if err != nil {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password)) // take as long as a real check
		s.logSignIn(ctx, email, "", "failure", info)
		return nil, ErrBadLogin
	}
	if cr.LockedUntil != nil && s.Now().Before(*cr.LockedUntil) {
		s.logSignIn(ctx, email, cr.UserID, "locked", info)
		return nil, lockedOut(*cr.LockedUntil)
	}
	fits := bcrypt.CompareHashAndPassword([]byte(cr.Hash), []byte(password)) == nil
	ok, err := s.try(ctx, cr, func(n *store.Credential, _ time.Time) bool {
		if fits && !outside && !n.MustChange && s.passwordExpired(ctx, n) {
			n.MustChange = true // the password expired: change it before anything else
		}
		return fits
	})
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			s.logSignIn(ctx, email, cr.UserID, "locked", info)
		}
		return nil, err
	}
	if !ok {
		s.writeLog(ctx, "signin.failed", "Sign-in failed for "+email, map[string]any{"level": "warn", "user": email})
		res := "failure"
		if cr.LockedUntil != nil && s.Now().Before(*cr.LockedUntil) {
			res = "locked"
		}
		s.logSignIn(ctx, email, cr.UserID, res, info)
		return nil, ErrBadLogin
	}
	u, err := s.person(ctx, cr.UserID)
	if err != nil || u == nil || !u.Works(s.Now()) {
		s.logSignIn(ctx, email, cr.UserID, "inactive", info)
		return nil, fmt.Errorf("%w: this account is not active", ErrForbidden)
	}
	if s.SecuritySettings(ctx).MFA != "off" && enrolled(cr) {
		s.logSignIn(ctx, email, u.ID, "mfa_required", info)
		return &SignInResult{MFA: s.challenge(ctx, u, cr)}, nil
	}
	s.logSignIn(ctx, email, u.ID, "success", info)
	s.writeLog(ctx, "signin", "Signed in: "+email, map[string]any{"user": email})
	return s.issue(ctx, u, cr, s.mfaNeeded(ctx, u))
}

// ChangePassword lets a signed-in person set a new password.
func (s *Service) ChangePassword(ctx context.Context, by Actor, current, next string) (*SignInResult, error) {
	u, err := s.person(ctx, by.ID)
	if err != nil || u == nil {
		return nil, invalid("this account has no password")
	}
	cr, err := s.account(ctx, u)
	if err != nil {
		return nil, invalid("this account has no password")
	}
	// a stolen session must not try passwords here for ever
	fits := bcrypt.CompareHashAndPassword([]byte(cr.Hash), []byte(current)) == nil
	if ok, err := s.try(ctx, cr, func(*store.Credential, time.Time) bool { return fits }); err != nil {
		return nil, err
	} else if !ok {
		return nil, invalid("the current password is not correct")
	}
	if current == next {
		return nil, invalid("choose a password different from the current one")
	}
	if err := s.checkPassword(ctx, next, cr); err != nil {
		return nil, err
	}
	if err := s.record(ctx, by, "password.change", "user", u.ID, nil, func(ctx context.Context) error {
		return s.setPassword(ctx, cr.Email, u.ID, next, false)
	}); err != nil {
		return nil, err
	}
	if cr, err = s.S.GetCredential(ctx, cr.Email); err != nil {
		return nil, err
	}
	return s.issue(ctx, u, cr, s.mfaNeeded(ctx, u) && !enrolled(cr))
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
	cur, _ := s.account(ctx, u)
	email := ""
	if cur != nil {
		email = cur.Email
	} else if email, err = normEmail(u.Email); err != nil {
		return invalid("give this person an e-mail address first")
	}
	if err := s.checkPassword(ctx, password, cur); err != nil {
		return err
	}
	return s.record(ctx, by, "password.set", "user", u.ID, map[string]any{"temporary": temporary}, func(ctx context.Context) error {
		return s.setPassword(ctx, email, u.ID, password, temporary)
	})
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
	switch in.Approval {
	case "", "auto", "approval":
	default:
		return in, invalid("approval must be auto or approval")
	}
	seen := map[string]bool{}
	for i := range in.UserTypes {
		t := &in.UserTypes[i]
		t.Key, t.Label = strings.TrimSpace(t.Key), strings.TrimSpace(t.Label)
		if !fieldPattern.MatchString(t.Key) || seen[t.Key] {
			return in, invalid("user type key %q must be a unique name such as staff", t.Key)
		}
		seen[t.Key] = true
		if t.Label == "" {
			t.Label = t.Key
		}
		for _, r := range t.Roles {
			if strings.HasPrefix(r, "cm:") {
				return in, invalid("role %q is reserved", r)
			}
		}
	}
	if err := s.record(ctx, by, "signup.settings", "settings", "signup", map[string]any{"open": in.Open, "roles": in.Roles, "userTypes": in.UserTypes, "approval": in.Approval}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.SignUp = &in
			return nil
		})
	}); err != nil {
		return in, err
	}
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
	if err := s.checkPassword(ctx, password, nil); err != nil {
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
	s.flushIDs(ctx, store.KindUser)
	if err := s.setPassword(ctx, email, u.ID, password, false); err != nil {
		return nil, err
	}
	cr, _ := s.S.GetCredential(ctx, email)
	s.writeLog(ctx, "account.created", "Account created: "+email, map[string]any{"user": email})
	return s.issue(ctx, u, cr, s.mfaNeeded(ctx, u))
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
