package app

// A forgotten password: the person asks with the e-mail address, gets a link
// there and chooses a new one. The answer is the same whether the address
// has an account or not. The link works once (it names the password it
// replaces) and for half an hour, and the second factor is still asked at
// the next sign-in.

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const (
	resetTTL   = 30 * time.Minute
	resetPause = 2 * time.Minute // between two links to one address
)

// webBase is where people open the system. Never taken from a request: the
// link in the e-mail would go wherever the sender of the request says.
func webBase() string {
	return strings.TrimRight(firstNonEmpty(os.Getenv("PUBLIC_WEB_URL"), os.Getenv("CM_PUBLIC_URL")), "/")
}

// ResetOpen says whether a forgotten password can be replaced by e-mail.
func (s *Service) ResetOpen() bool { return webBase() != "" && MailReady() }

type resetAsked struct {
	At time.Time `json:"at"`
}

// ForgotPassword sends the link when the address has an account that can
// sign in. Nothing tells the caller whether it did.
func (s *Service) ForgotPassword(ctx context.Context, email string, ci ClientInfo) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !isOutside(email) { // those have a page of their own: ForgotOutside
		s.forgot(ctx, email, webBase()+s.TenantPath(ctx)+"/login/reset", ci)
	}
}

// forgot sends the link for a sign-in address; page is where it leads.
func (s *Service) forgot(ctx context.Context, email, page string, ci ClientInfo) {
	if !s.ResetOpen() || email == "" {
		return
	}
	cr, err := s.S.GetCredential(ctx, email)
	if err != nil {
		return
	}
	u, err := s.person(ctx, cr.UserID)
	if err != nil || !u.Works(s.Now()) {
		return
	}
	now := s.Now()
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "reset:"+email); err != nil {
			return err
		}
		var last resetAsked
		if err := s.S.GetDoc(ctx, "reset", email, &last); err == nil && now.Sub(last.At) < resetPause {
			return nil
		} else if err != nil && !isNotFound(err) {
			return err
		}
		if err := s.S.PutDoc(ctx, "reset", email, resetAsked{now}); err != nil {
			return err
		}
		t := s.signToken(tokenClaims{Sub: u.ID, Exp: now.Add(resetTTL).Unix(), V: cr.ChangedAt.UnixNano(), St: "reset", T: s.tenantOf(ctx), E: email})
		// after the #, so that it is in no log and no page is told where the person came from
		link := page + "#" + t
		return s.queuePersonal(ctx, mailOf(email), "ตั้งรหัสผ่านใหม่ / Choose a new password",
			"เปิดลิงก์นี้เพื่อตั้งรหัสผ่านใหม่ ลิงก์ใช้ได้ครั้งเดียวภายใน 30 นาที\nOpen this link to choose a new password. It works once, within 30 minutes.\n\n"+link+
				"\n\nถ้าคุณไม่ได้ขอ ไม่ต้องทำอะไร รหัสผ่านเดิมยังใช้ได้\nIf you did not ask for this, do nothing: your password stays as it is.")
	})
	if err != nil {
		slog.Error("the link for a new password cannot be sent", "error", err)
		return
	}
	s.logSignIn(ctx, mailOf(email), u.ID, "reset_asked", ci)
}

// ResetPassword replaces the password of whoever holds a link. Every session
// ends with the old password.
func (s *Service) ResetPassword(ctx context.Context, token, password string, ci ClientInfo) error {
	bad := invalid("the link has expired or was already used; ask for a new one")
	c, ok := s.parseToken(token)
	if !ok || c.St != "reset" || s.Now().Unix() > c.Exp || c.T != s.tenantOf(ctx) {
		return bad
	}
	by := Actor{ID: c.Sub}
	err := s.record(ctx, by, "password.reset", "user", c.Sub, nil, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "reset:"+c.E); err != nil {
			return err
		}
		cr, err := s.S.GetCredential(ctx, c.E)
		if err != nil || cr.UserID != c.Sub || cr.ChangedAt.UnixNano() != c.V {
			return bad
		}
		u, err := s.person(ctx, c.Sub)
		if err != nil || !u.Works(s.Now()) {
			return bad
		}
		by.Name = u.Name
		if err := s.checkPassword(ctx, password, cr); err != nil {
			return err
		}
		if err := s.setPassword(ctx, c.E, c.Sub, password, false); err != nil {
			return err
		}
		return s.queuePersonal(ctx, mailOf(c.E), "รหัสผ่านถูกเปลี่ยนแล้ว / Your password was changed",
			"รหัสผ่านของบัญชีนี้ถูกเปลี่ยนด้วยลิงก์ที่ส่งทางอีเมล ถ้าไม่ใช่คุณ แจ้งผู้ดูแลระบบทันที\nThe password of this account was changed with a link sent by e-mail. If that was not you, tell your administrator at once.")
	})
	if err == nil {
		s.logSignIn(ctx, mailOf(c.E), c.Sub, "reset", ci)
	}
	return err
}

// PasswordSince says that the password was changed after a moment: a sign-in
// from before counts no longer.
func (s *Service) PasswordSince(ctx context.Context, userID string, at time.Time) bool {
	u, err := s.S.GetUser(ctx, userID)
	if err != nil {
		return false
	}
	cr, err := s.account(ctx, u)
	return err == nil && cr.ChangedAt.After(at)
}

// inviteTTL is long enough for somebody to come back from leave.
const inviteTTL = 7 * 24 * time.Hour

// InvitePerson sends somebody a link to choose a password. It goes to the
// address they sign in with, never to the one their messages go to: whoever
// reads that one must not get into the account.
func (s *Service) InvitePerson(ctx context.Context, by Actor, userID string) error {
	if !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	if !s.mayInvite() {
		return invalid("the system cannot send e-mail yet")
	}
	u, err := s.S.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	return s.record(ctx, by, "password.invite", "user", u.ID, nil, func(ctx context.Context) error { return s.invite(ctx, u) })
}

func (s *Service) mayInvite() bool { return s.BuiltIn && s.ResetOpen() }

func (s *Service) invite(ctx context.Context, u *store.UserProfile) error {
	if !u.Works(s.Now()) {
		return invalid("this account is not active")
	}
	cr, err := s.account(ctx, u)
	if isNotFound(err) {
		email, err := normEmail(firstNonEmpty(u.Login, u.ID))
		if err != nil {
			if email, err = normEmail(u.ProofAddress()); err != nil {
				return invalid("this person has no address to sign in with")
			}
		}
		// "!" is the hash of no password: only the link opens the account
		if err := s.keepPassword(ctx, email, u.ID, "!", false); err != nil {
			return err
		}
		if cr, err = s.S.GetCredential(ctx, email); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	link := webBase() + s.TenantPath(ctx) + "/login/reset#" + s.signToken(tokenClaims{Sub: u.ID, Exp: s.Now().Add(inviteTTL).Unix(), V: cr.ChangedAt.UnixNano(), St: "reset", T: s.tenantOf(ctx), E: cr.Email})
	return s.queueMail(ctx, []string{cr.Email}, "ตั้งรหัสผ่านเพื่อเข้าใช้ระบบ / Choose your password",
		"มีบัญชีผู้ใช้สำหรับคุณในระบบแล้ว เปิดลิงก์นี้เพื่อตั้งรหัสผ่าน ลิงก์ใช้ได้ครั้งเดียวภายใน 7 วัน\nAn account was made for you. Open this link to choose a password. It works once, within 7 days.\n\n"+link, nil)
}
