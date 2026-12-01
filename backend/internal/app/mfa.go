package app

// Second factor for the built-in sign-in: time-based one-time passwords
// (RFC 6238, 30-second steps, 6 digits, SHA-1 — what authenticator apps
// use), eight single-use recovery codes kept as hashes, and one-time codes
// sent by e-mail through the outbox. With OIDC sign-in the identity
// provider is responsible for the second factor.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const (
	totpStep      = 30
	totpDigits    = 6
	totpWindow    = 1 // steps accepted either side of now (clock drift)
	recoveryCount = 8
	emailCodeTTL  = 10 * time.Minute
	mfaTicketTTL  = 5 * time.Minute
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// HOTP computes an RFC 4226 code.
func HOTP(secret []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, v%1000000)
}

// TOTPCode is the code for a base32 secret at a time.
func TOTPCode(secret string, at time.Time) string {
	k, err := b32.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return ""
	}
	return HOTP(k, uint64(at.Unix()/totpStep))
}

// checkTOTP returns the matching step within the window, or -1.
func checkTOTP(secret, code string, at time.Time, after int64) int64 {
	k, err := b32.DecodeString(strings.ToUpper(secret))
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if err != nil || len(code) != totpDigits {
		return -1
	}
	now := at.Unix() / totpStep
	for d := int64(-totpWindow); d <= totpWindow; d++ {
		st := now + d
		if st <= after {
			continue // a code is accepted once
		}
		if subtle.ConstantTimeCompare([]byte(HOTP(k, uint64(st))), []byte(code)) == 1 {
			return st
		}
	}
	return -1
}

func hashCode(c string) string {
	h := sha256.Sum256([]byte(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(c), "-", ""))))
	return hex.EncodeToString(h[:])
}

func randomDigits(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		d, _ := rand.Int(rand.Reader, big.NewInt(10))
		b.WriteByte(byte('0' + d.Int64()))
	}
	return b.String()
}

func recoveryCodes() (plain, hashed []string) {
	const alpha = "abcdefghjkmnpqrstuvwxyz23456789"
	for i := 0; i < recoveryCount; i++ {
		var b strings.Builder
		for j := 0; j < 10; j++ {
			if j == 5 {
				b.WriteByte('-')
			}
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alpha))))
			b.WriteByte(alpha[n.Int64()])
		}
		plain = append(plain, b.String())
		hashed = append(hashed, hashCode(b.String()))
	}
	return
}

// mfaNeeded says whether policy requires a second factor for a person.
func (s *Service) mfaNeeded(ctx context.Context, u *store.UserProfile) bool {
	sec := s.SecuritySettings(ctx)
	if sec.MFA != "required" {
		return false
	}
	if len(sec.MFARoles) == 0 {
		return true
	}
	x := s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles})
	for _, r := range sec.MFARoles {
		if contains(u.Roles, r) || contains(x.Roles, r) {
			return true
		}
	}
	return false
}

func enrolled(cr *store.Credential) bool {
	return cr.MFA != nil && ((cr.MFA.Confirmed && cr.MFA.Secret != "") || cr.MFA.Email)
}

// MFAStatus is shown on the profile page.
type MFAStatus struct {
	Policy       string `json:"policy"` // off | optional | required
	Required     bool   `json:"required"`
	TOTP         bool   `json:"totp"`
	Email        bool   `json:"email"`
	EmailOffered bool   `json:"emailOffered"`
	RecoveryLeft int    `json:"recoveryLeft"`
}

func (s *Service) credOf(ctx context.Context, by Actor) (*store.UserProfile, *store.Credential, error) {
	u, err := s.S.GetUser(ctx, by.ID)
	if err != nil || u == nil || u.Email == "" {
		return nil, nil, invalid("this account has no built-in sign-in")
	}
	cr, err := s.S.GetCredential(ctx, u.Email)
	if err != nil {
		return nil, nil, invalid("this account has no built-in sign-in")
	}
	return u, cr, nil
}

func (s *Service) MFAStatus(ctx context.Context, by Actor) (*MFAStatus, error) {
	u, cr, err := s.credOf(ctx, by)
	if err != nil {
		return nil, err
	}
	sec := s.SecuritySettings(ctx)
	st := &MFAStatus{Policy: sec.MFA, Required: s.mfaNeeded(ctx, u), EmailOffered: sec.EmailCode}
	if cr.MFA != nil {
		st.TOTP = cr.MFA.Confirmed && cr.MFA.Secret != ""
		st.Email = cr.MFA.Email
		st.RecoveryLeft = len(cr.MFA.Recovery)
	}
	return st, nil
}

// MFAEnrolment is the start of authenticator enrolment.
type MFAEnrolment struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"` // otpauth:// for the QR code
}

// StartTOTP creates a new secret (not active until confirmed).
func (s *Service) StartTOTP(ctx context.Context, by Actor, issuer string) (*MFAEnrolment, error) {
	if s.SecuritySettings(ctx).MFA == "off" {
		return nil, invalid("the second factor is turned off")
	}
	u, cr, err := s.credOf(ctx, by)
	if err != nil {
		return nil, err
	}
	k := make([]byte, 20)
	_, _ = rand.Read(k)
	sec := b32.EncodeToString(k)
	if cr.MFA == nil {
		cr.MFA = &store.MFA{}
	}
	if cr.MFA.Confirmed {
		return nil, invalid("an authenticator is already set up; remove it first")
	}
	cr.MFA.Secret = sec
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return nil, err
	}
	if strings.TrimSpace(issuer) == "" {
		issuer = "Case Management"
	}
	label := url.PathEscape(issuer + ":" + u.Email)
	q := url.Values{"secret": {sec}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return &MFAEnrolment{Secret: sec, URI: "otpauth://totp/" + label + "?" + q.Encode()}, nil
}

// ConfirmTOTP activates the authenticator and returns the recovery codes
// (shown once).
func (s *Service) ConfirmTOTP(ctx context.Context, by Actor, code string) ([]string, error) {
	_, cr, err := s.credOf(ctx, by)
	if err != nil {
		return nil, err
	}
	if cr.MFA == nil || cr.MFA.Secret == "" || cr.MFA.Confirmed {
		return nil, invalid("start the set-up first")
	}
	st := checkTOTP(cr.MFA.Secret, code, s.Now(), 0)
	if st < 0 {
		return nil, invalid("the code is not correct; check the time on your phone")
	}
	plain, hashed := recoveryCodes()
	cr.MFA.Confirmed, cr.MFA.LastStep, cr.MFA.Recovery = true, st, hashed
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return nil, err
	}
	s.audit(ctx, by, "mfa.enrol", "user", by.ID, map[string]any{"method": "totp"})
	return plain, nil
}

// NewRecoveryCodes replaces the recovery codes (needs a current code).
func (s *Service) NewRecoveryCodes(ctx context.Context, by Actor, code string) ([]string, error) {
	_, cr, err := s.credOf(ctx, by)
	if err != nil {
		return nil, err
	}
	if cr.MFA == nil || !cr.MFA.Confirmed {
		return nil, invalid("no authenticator is set up")
	}
	st := checkTOTP(cr.MFA.Secret, code, s.Now(), cr.MFA.LastStep)
	if st < 0 {
		return nil, invalid("the code is not correct")
	}
	plain, hashed := recoveryCodes()
	cr.MFA.LastStep, cr.MFA.Recovery = st, hashed
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return nil, err
	}
	s.audit(ctx, by, "mfa.recovery", "user", by.ID, nil)
	return plain, nil
}

// SetEmailCode turns e-mail codes on or off for the caller.
func (s *Service) SetEmailCode(ctx context.Context, by Actor, on bool) (*MFAStatus, error) {
	sec := s.SecuritySettings(ctx)
	if on && (sec.MFA == "off" || !sec.EmailCode) {
		return nil, invalid("e-mail codes are not offered")
	}
	u, cr, err := s.credOf(ctx, by)
	if err != nil {
		return nil, err
	}
	if cr.MFA == nil {
		cr.MFA = &store.MFA{}
	}
	if !on && s.mfaNeeded(ctx, u) && !(cr.MFA.Confirmed && cr.MFA.Secret != "") {
		return nil, invalid("a second factor is required for your account")
	}
	cr.MFA.Email = on
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return nil, err
	}
	s.audit(ctx, by, "mfa.email", "user", by.ID, map[string]any{"on": on})
	return s.MFAStatus(ctx, by)
}

// RemoveTOTP removes the caller's authenticator (needs a current code).
func (s *Service) RemoveTOTP(ctx context.Context, by Actor, code string) error {
	u, cr, err := s.credOf(ctx, by)
	if err != nil {
		return err
	}
	if cr.MFA == nil || !cr.MFA.Confirmed {
		return invalid("no authenticator is set up")
	}
	if checkTOTP(cr.MFA.Secret, code, s.Now(), cr.MFA.LastStep) < 0 {
		return invalid("the code is not correct")
	}
	if s.mfaNeeded(ctx, u) && !cr.MFA.Email {
		return invalid("a second factor is required for your account")
	}
	cr.MFA.Secret, cr.MFA.Confirmed, cr.MFA.Recovery, cr.MFA.LastStep = "", false, nil, 0
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return err
	}
	s.audit(ctx, by, "mfa.remove", "user", by.ID, nil)
	return nil
}

// ResetMFA lets an administrator remove someone's second factor.
func (s *Service) ResetMFA(ctx context.Context, by Actor, userID string) error {
	u, err := s.S.GetUser(ctx, userID)
	if err != nil || u == nil {
		return store.ErrNotFound
	}
	if !isAdmin(by) && !(s.manageable(ctx, by, u) && u.ID != by.ID) {
		return ErrForbidden
	}
	cr, err := s.S.GetCredential(ctx, u.Email)
	if err != nil {
		return invalid("this person has no built-in sign-in")
	}
	cr.MFA = nil
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return err
	}
	s.audit(ctx, by, "mfa.reset", "user", u.ID, nil)
	return nil
}

// ---- sign-in, second step

// MFAChallenge is returned instead of a session when a code is needed.
type MFAChallenge struct {
	Ticket  string   `json:"ticket"`
	Methods []string `json:"methods"` // totp, recovery, email
	Sent    bool     `json:"sent,omitempty"`
}

func (s *Service) challenge(ctx context.Context, u *store.UserProfile, cr *store.Credential) *MFAChallenge {
	c := &MFAChallenge{Ticket: s.signToken(tokenClaims{Sub: u.ID, Exp: s.Now().Add(mfaTicketTTL).Unix(), V: cr.ChangedAt.UnixNano(), St: "mfa", T: s.tenantOf(ctx)})}
	if cr.MFA.Confirmed && cr.MFA.Secret != "" {
		c.Methods = append(c.Methods, "totp", "recovery")
	}
	if cr.MFA.Email {
		c.Methods = append(c.Methods, "email")
		if len(c.Methods) == 1 {
			c.Sent = s.sendEmailCode(ctx, u, cr) == nil
		}
	}
	return c
}

func (s *Service) sendEmailCode(ctx context.Context, u *store.UserProfile, cr *store.Credential) error {
	code := randomDigits(6)
	until := s.Now().Add(emailCodeTTL)
	cr.MFA.CodeHash, cr.MFA.CodeUntil = hashCode(code), &until
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return err
	}
	now := s.Now()
	return s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", To: u.Email, Subject: "Your sign-in code",
		Body:   "Your sign-in code is " + code + ". It expires in 10 minutes. If you did not try to sign in, change your password.",
		Status: "pending", NextRunAt: now, CreatedAt: now})
}

func (s *Service) ticket(ctx context.Context, ticket string) (*store.UserProfile, *store.Credential, error) {
	c, ok := s.parseToken(ticket)
	if !ok || c.St != "mfa" || s.Now().Unix() > c.Exp {
		return nil, nil, fmt.Errorf("%w: the sign-in took too long, start again", ErrBadLogin)
	}
	u, err := s.S.GetUser(ctx, c.Sub)
	if err != nil || u == nil || !u.Active {
		return nil, nil, ErrBadLogin
	}
	cr, err := s.S.GetCredential(ctx, u.Email)
	if err != nil || cr.ChangedAt.UnixNano() != c.V || cr.MFA == nil {
		return nil, nil, ErrBadLogin
	}
	return u, cr, nil
}

// SendSignInCode e-mails a code during sign-in.
func (s *Service) SendSignInCode(ctx context.Context, ticket string) error {
	u, cr, err := s.ticket(ctx, ticket)
	if err != nil {
		return err
	}
	if !cr.MFA.Email {
		return invalid("e-mail codes are not set up for this account")
	}
	return s.sendEmailCode(ctx, u, cr)
}

// ErrBadCode is a wrong second-factor code.
var ErrBadCode = fmt.Errorf("%w: the code is not correct", ErrBadLogin)

// SignInMFA finishes a sign-in with a code (authenticator, recovery or e-mail).
func (s *Service) SignInMFA(ctx context.Context, ticket, method, code string, ci ...ClientInfo) (*SignInResult, error) {
	info := firstInfo(ci)
	u, cr, err := s.ticket(ctx, ticket)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	if cr.LockedUntil != nil && now.Before(*cr.LockedUntil) {
		s.logSignIn(ctx, cr.Email, u.ID, "locked", info)
		return nil, fmt.Errorf("%w: too many attempts, try again after %s", ErrForbidden, cr.LockedUntil.Format("15:04"))
	}
	ok := false
	switch method {
	case "", "totp":
		if cr.MFA.Confirmed {
			if st := checkTOTP(cr.MFA.Secret, code, now, cr.MFA.LastStep); st >= 0 {
				cr.MFA.LastStep, ok = st, true
			}
		}
	case "recovery":
		h := hashCode(code)
		for i, r := range cr.MFA.Recovery {
			if subtle.ConstantTimeCompare([]byte(r), []byte(h)) == 1 {
				cr.MFA.Recovery = append(cr.MFA.Recovery[:i:i], cr.MFA.Recovery[i+1:]...)
				ok = true
				break
			}
		}
	case "email":
		if cr.MFA.Email && cr.MFA.CodeHash != "" && cr.MFA.CodeUntil != nil && now.Before(*cr.MFA.CodeUntil) &&
			subtle.ConstantTimeCompare([]byte(cr.MFA.CodeHash), []byte(hashCode(code))) == 1 {
			cr.MFA.CodeHash, cr.MFA.CodeUntil, ok = "", nil, true
		}
	default:
		return nil, invalid("unknown method %q", method)
	}
	if !ok {
		s.failed(ctx, cr, now)
		s.logSignIn(ctx, cr.Email, u.ID, "mfa_failed", info)
		return nil, ErrBadCode
	}
	cr.Failed, cr.LockedUntil = 0, nil
	if err := s.S.PutCredential(ctx, cr); err != nil {
		return nil, err
	}
	s.logSignIn(ctx, cr.Email, u.ID, "success", info)
	s.writeLog(ctx, "signin", "Signed in: "+cr.Email, map[string]any{"user": cr.Email, "mfa": method})
	return s.issue(ctx, u, cr, false)
}

func (s *Service) failed(ctx context.Context, cr *store.Credential, now time.Time) {
	cr.Failed++
	if cr.Failed >= maxFailures {
		t := now.Add(lockFor)
		cr.LockedUntil, cr.Failed = &t, 0
	}
	_ = s.S.PutCredential(ctx, cr)
}

func firstInfo(ci []ClientInfo) ClientInfo {
	if len(ci) > 0 {
		return ci[0]
	}
	return ClientInfo{}
}
