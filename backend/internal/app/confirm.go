package app

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Important steps can ask who sends them to prove again that it is really
// them. The proof is a short-lived ticket for one piece of work; how and when
// it was given stands in the audit trail beside the answer.

const confirmTTL = 5 * time.Minute

// ConfirmNeeded is the answer to an attempt without a proof.
type ConfirmNeeded struct {
	Methods []string `json:"methods"` // password | password+code | email
	Work    string   `json:"work"`
}

func (e *ConfirmNeeded) Error() string { return "confirm that it is you before sending this step" }

type confirmKey struct{}

// WithConfirm carries the ticket a page sent with its answer.
func WithConfirm(ctx context.Context, ticket string) context.Context {
	return context.WithValue(ctx, confirmKey{}, ticket)
}

// confirmWay is how a person can prove who they are. People who sign in
// elsewhere have no password here and get a code by e-mail.
func (s *Service) confirmWay(ctx context.Context, by Actor) (string, *store.UserProfile, *store.Credential, error) {
	u, err := s.S.GetUser(ctx, by.ID)
	if err != nil || u == nil || !u.Works(s.Now()) {
		return "", nil, nil, fmt.Errorf("%w: this step asks for a person with an account", ErrForbidden)
	}
	if cr, err := s.account(ctx, u); err == nil && cr.Hash != "" {
		if s.SecuritySettings(ctx).MFA != "off" && cr.MFA != nil && cr.MFA.Confirmed && cr.MFA.Secret != "" {
			return "password+code", u, cr, nil
		}
		return "password", u, cr, nil
	}
	if u.ProofAddress() != "" && MailReady() {
		return "email", u, nil, nil
	}
	return "", nil, nil, fmt.Errorf("%w: this step asks you to confirm who you are, but this account has no password here and no e-mail can be sent", ErrForbidden)
}

// confirmed checks the proof that goes with an answer, when the step asks for
// one. It returns what the audit trail keeps about it.
func (s *Service) confirmed(ctx context.Context, by Actor, w *store.Work, c *store.Case) (map[string]any, error) {
	b := s.bindingOf(ctx, c.VersionID, w.Node)
	if b == nil || !b.Confirm || w.Test {
		return nil, nil
	}
	if by.system || by.web || by.External() {
		return nil, fmt.Errorf("%w: a person has to send this step", ErrForbidden)
	}
	if by.Preview {
		return nil, ErrForbidden
	}
	way, u, cr, err := s.confirmWay(ctx, by)
	if err != nil {
		return nil, err
	}
	about := firstNonEmpty(manyOf(ctx).key, w.ID) // one proof for all that are decided together
	need := &ConfirmNeeded{Methods: []string{way}, Work: about}
	raw, _ := ctx.Value(confirmKey{}).(string)
	t, ok := s.parseToken(raw)
	if !ok || t.St != "confirm" || t.Sub != by.ID || t.T != s.tenantOf(ctx) || t.E != about || s.Now().Unix() > t.Exp || t.V != credTime(cr) || !u.Works(s.Now()) {
		return nil, need
	}
	return map[string]any{"by": t.Sid, "at": time.Unix(t.Exp, 0).Add(-confirmTTL).Format(time.RFC3339)}, nil
}

func credTime(cr *store.Credential) int64 {
	if cr == nil {
		return 0
	}
	return cr.ChangedAt.UnixNano()
}

type confirmCode struct {
	Hash        string    `json:"hash"`
	Until       time.Time `json:"until"`
	Failed      int       `json:"failed"` // stays when a new code is sent
	LockedUntil time.Time `json:"lockedUntil,omitzero"`
}

// proofCode reads the code of a person under its lock.
func (s *Service) proofCode(ctx context.Context, user string) (*confirmCode, error) {
	if err := s.S.Lock(ctx, "confirm "+user); err != nil {
		return nil, err
	}
	x := &confirmCode{}
	if err := s.S.GetDoc(ctx, "confirm", user, x); err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return x, nil
}

// ConfirmCode sends a code to somebody without a password here.
func (s *Service) ConfirmCode(ctx context.Context, by Actor, workID string) error {
	way, u, _, err := s.confirmWay(ctx, by)
	if err != nil {
		return err
	}
	if way != "email" {
		return invalid("confirm with your password")
	}
	if err := s.isStep(ctx, workID); err != nil {
		return err
	}
	if ok, _ := s.seen.first("confirm|"+s.tenantOf(ctx)+"|"+by.ID, s.Now(), 30*time.Second); !ok {
		return conflict("a code was sent a moment ago")
	}
	code := randomDigits(6)
	return s.S.Tx(ctx, func(ctx context.Context) error {
		x, err := s.proofCode(ctx, by.ID)
		if err != nil {
			return err
		}
		if s.Now().Before(x.LockedUntil) {
			return lockedOut(x.LockedUntil)
		}
		x.Hash, x.Until = hashCode(workID+"|"+code), s.Now().Add(emailCodeTTL)
		if err := s.S.PutDoc(ctx, "confirm", by.ID, x); err != nil {
			return err
		}
		return s.queuePersonal(ctx, u.ProofAddress(), "รหัสยืนยันการส่งงาน / Code to confirm your answer",
			"รหัสยืนยันของคุณคือ "+code+" ใช้ได้ 10 นาที หากคุณไม่ได้กำลังส่งงาน ให้แจ้งผู้ดูแลระบบ\n\nYour code is "+code+". It expires in 10 minutes. If you are not sending an answer, tell your administrator.")
	})
}

// Confirm proves who somebody is, for one piece of work.
func (s *Service) Confirm(ctx context.Context, by Actor, workID, password, code string, ci ClientInfo) (string, error) {
	if by.system || by.web || by.External() || by.Preview {
		return "", ErrForbidden
	}
	if err := s.isStep(ctx, workID); err != nil {
		return "", err
	}
	way, u, cr, err := s.confirmWay(ctx, by)
	if err != nil {
		return "", err
	}
	code = strings.TrimSpace(code)
	give := func() string {
		return s.signToken(tokenClaims{Sub: u.ID, Exp: s.Now().Add(confirmTTL).Unix(), V: credTime(cr), St: "confirm", T: s.tenantOf(ctx), E: workID, Sid: way})
	}
	if way == "email" {
		ok, locked := false, time.Time{}
		sec := s.SecuritySettings(ctx)
		err := s.S.Tx(ctx, func(ctx context.Context) error {
			x, err := s.proofCode(ctx, by.ID)
			if err != nil {
				return err
			}
			if s.Now().Before(x.LockedUntil) {
				locked = x.LockedUntil
				return nil
			}
			if s.Now().Before(x.Until) && subtle.ConstantTimeCompare([]byte(x.Hash), []byte(hashCode(workID+"|"+code))) == 1 {
				ok = true
				return s.S.DeleteDoc(ctx, "confirm", by.ID)
			}
			if x.Failed++; x.Failed >= sec.LockAfter {
				x.Failed, x.Hash, x.LockedUntil = 0, "", s.Now().Add(time.Duration(sec.LockMinutes)*time.Minute)
			}
			return s.S.PutDoc(ctx, "confirm", by.ID, x)
		})
		if err != nil {
			return "", err
		}
		if !locked.IsZero() {
			return "", lockedOut(locked)
		}
		if !ok {
			s.logSignIn(ctx, u.ProofAddress(), u.ID, "failure", ci)
			return "", invalid("the code is not correct or too old")
		}
		return give(), nil
	}
	fits := bcrypt.CompareHashAndPassword([]byte(cr.Hash), []byte(password)) == nil
	// counts like a sign-in: a stolen session must not try passwords here
	ok, err := s.try(ctx, cr, func(n *store.Credential, now time.Time) bool {
		return fits && (way == "password" || useTOTP(n.MFA, code, now) || useRecovery(n.MFA, code))
	})
	if err != nil {
		return "", err
	}
	if !ok {
		s.logSignIn(ctx, cr.Email, u.ID, "failure", ci)
		if way == "password+code" {
			return "", invalid("the password or the code is not correct")
		}
		return "", invalid("the password is not correct")
	}
	return give(), nil
}
