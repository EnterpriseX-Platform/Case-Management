package app

// Accounts of the public: people who made one on the site of an app to find
// their requests again. They are kept apart from the people of the
// organisation on purpose, so that nothing that works with people of the
// organisation can ever meet one:
//
//   - the person is a document of its own ("outside"), not in the list of
//     users: no picker, search, report or count sees it;
//   - the sign-in address stands with "web:" in front among the credentials,
//     so the sign-in of the organisation, the identity service and the
//     choice of organisations do not find it, and somebody may have both;
//   - the id begins with "web:", which every other way in refuses.
//
// What such an account may call is one list, in internal/api/outside.go.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"golang.org/x/crypto/bcrypt"
)

// Outsider is somebody with an account of the public.
type Outsider struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Email   string    `json:"email"`
	Outside bool      `json:"outside"` // always true
	Active  bool      `json:"active"`
	App     string    `json:"app"`              // the site it was made on
	Notice  string    `json:"notice,omitempty"` // checksum of the privacy notice agreed to
	At      time.Time `json:"at"`
}

func (o *Outsider) profile() *store.UserProfile {
	return &store.UserProfile{ID: o.ID, Name: o.Name, Email: o.Email, Login: webPrefix + o.Email, Active: o.Active}
}

func isOutside(user string) bool { return strings.HasPrefix(user, webPrefix) }

// mailOf is the address behind a sign-in address.
func mailOf(login string) string { return strings.TrimPrefix(login, webPrefix) }

func (s *Service) outsider(ctx context.Context, user string) (*Outsider, error) {
	o := &Outsider{}
	if err := s.S.GetDoc(ctx, "outside", user, o); err != nil {
		return nil, err
	}
	return o, nil
}

// person is who an account belongs to. Only the sign-in and what people do
// about their own account use it; everything else knows the people of the
// organisation only.
func (s *Service) person(ctx context.Context, user string) (*store.UserProfile, error) {
	if !isOutside(user) {
		return s.S.GetUser(ctx, user)
	}
	o, err := s.outsider(ctx, user)
	if err != nil {
		return nil, err
	}
	return o.profile(), nil
}

type outsiderKey struct{}

// WithOutsider: what is sent in from here on belongs to this account.
func WithOutsider(ctx context.Context, by Actor) context.Context {
	if !by.Outside {
		return ctx
	}
	return context.WithValue(ctx, outsiderKey{}, by.ID)
}

func outsiderOf(ctx context.Context) string {
	x, _ := ctx.Value(outsiderKey{}).(string)
	return x
}

// ErrNeedAccount: the site takes requests only from people with an account.
var ErrNeedAccount = errors.New("sign in to send this")

// accountsOf says whether the site of an app has accounts: none, offered, needed.
func (s *Service) accountsOf(ctx context.Context, app string) string {
	la, err := s.liveSite(ctx, app)
	if err != nil {
		return "none"
	}
	return firstNonEmpty(la.content.Site.Accounts, "none")
}

func (s *Service) mayVisit(ctx context.Context, app string) error {
	if s.accountsOf(ctx, app) == "needed" && outsiderOf(ctx) == "" {
		return ErrNeedAccount
	}
	return nil
}

// ---- making one

const (
	signUpsADay = 5 // letters to one address
	signUpPause = 2 * time.Minute
)

type siteSignUp struct {
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Hash   string    `json:"hash"`
	App    string    `json:"app"`
	Notice string    `json:"notice"`
	At     time.Time `json:"at"`
}

type siteAsked struct {
	At  time.Time   `json:"at"` // the last time
	All []time.Time `json:"all"`
}

type SiteSignUp struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Notice   string `json:"notice"` // checksum of the privacy notice that was shown
}

// personName is a name as typed, on one line and not endless.
func personName(x string) string {
	x = strings.Join(strings.FieldsFunc(x, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(x); len(r) > 200 {
		x = string(r[:200])
	}
	return x
}

// CheckSignUp tells what is wrong with what somebody typed. It says nothing
// about whether the address is known.
func (s *Service) CheckSignUp(ctx context.Context, app string, in *SiteSignUp) error {
	if a := s.accountsOf(ctx, app); a == "none" || !s.accountsWork() {
		return fmt.Errorf("%w: no account can be made here now", ErrForbidden)
	}
	in.Name = personName(in.Name)
	if in.Name == "" {
		return invalid("give your name")
	}
	var err error
	if in.Email, err = normEmail(in.Email); err != nil || len(in.Email) > 200 {
		return invalid("check the e-mail address")
	}
	if len(in.Password) > 72 { // more is not looked at
		return invalid("the password is too long")
	}
	if err := s.checkPassword(ctx, in.Password, nil); err != nil {
		return err
	}
	if n, err := s.siteNotice(ctx, app); err != nil {
		return err
	} else if n != nil && n.Sum != in.Notice {
		return conflict("the privacy notice was changed: open the form again")
	}
	return nil
}

// siteNotice is the privacy notice of the app, or that of the organisation
// when the app has none.
func (s *Service) siteNotice(ctx context.Context, app string) (*NoticeText, error) {
	n, err := s.noticeNow(engine.WithApp(ctx, app))
	if err != nil || n != nil {
		return n, err
	}
	return s.noticeNow(engine.WithApp(ctx, ""))
}

// BeforeSignUp is what the page needs before somebody makes an account.
type BeforeSignUp struct {
	Notice    *NoticeText `json:"notice"`
	MinLength int         `json:"minLength"` // of a password
}

func (s *Service) BeforeSignUp(ctx context.Context, app string) (*BeforeSignUp, error) {
	if _, err := s.liveSite(ctx, app); err != nil {
		return nil, err
	}
	n, err := s.siteNotice(ctx, app)
	return &BeforeSignUp{Notice: n, MinLength: s.SecuritySettings(ctx).Password.MinLength}, err
}

// SignUpOutside sends the link that makes the account. The page gets the
// same answer whether the address has one already; who reads the mail learns
// it there. What somebody typed is not in the letter: anybody can type
// anybody's address.
func (s *Service) SignUpOutside(ctx context.Context, app string, in SiteSignUp) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), PasswordCost)
	if err != nil {
		return
	}
	tok := make([]byte, 24)
	if _, err := rand.Read(tok); err != nil {
		return
	}
	t := base64.RawURLEncoding.EncodeToString(tok)
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "sitesignup "+in.Email); err != nil {
			return err
		}
		var asked siteAsked
		if err := s.S.GetDoc(ctx, "siteasked", in.Email, &asked); err != nil && !isNotFound(err) {
			return err
		}
		now := s.Now()
		asked.All = slices.DeleteFunc(asked.All, func(x time.Time) bool { return now.Sub(x) > 24*time.Hour })
		if len(asked.All) >= signUpsADay || now.Sub(asked.At) < signUpPause {
			return nil // nobody's letter box is filled from here
		}
		asked.At, asked.All = now, append(asked.All, now)
		if err := s.S.PutDoc(ctx, "siteasked", in.Email, asked); err != nil {
			return err
		}
		base := s.siteURL(ctx, app, "")
		if _, err := s.S.GetCredential(ctx, webPrefix+in.Email); err == nil {
			return s.queuePersonal(ctx, in.Email, "คุณมีบัญชีอยู่แล้ว / You already have an account",
				"มีผู้ขอสร้างบัญชีด้วยอีเมลนี้ ซึ่งมีบัญชีอยู่แล้ว เข้าสู่ระบบหรือตั้งรหัสผ่านใหม่ได้ที่\nSomebody asked for an account with this address, which has one already. Sign in or choose a new password here:\n\n"+base+"/login\n\nถ้าคุณไม่ได้ขอ ไม่ต้องทำอะไร\nIf you did not ask for this, do nothing.")
		} else if !isNotFound(err) {
			return err
		}
		if err := s.S.PutDoc(ctx, "sitesignup", hashCode(t), siteSignUp{Name: in.Name, Email: in.Email, Hash: string(hash), App: app, Notice: in.Notice, At: now}); err != nil {
			return err
		}
		return s.queuePersonal(ctx, in.Email, "ยืนยันอีเมลเพื่อเปิดบัญชี / Confirm your address to open the account",
			"เปิดลิงก์นี้แล้วใส่รหัสผ่านที่คุณเลือกไว้ เพื่อยืนยันว่าอีเมลนี้เป็นของคุณ ลิงก์ใช้ได้ครั้งเดียวภายใน 48 ชั่วโมง\nOpen this link and type the password you chose, to confirm that this address is yours. It works once, within 48 hours.\n\n"+base+"/signup/verify#"+t+
				"\n\nถ้าคุณไม่ได้ขอ ไม่ต้องทำอะไร บัญชีจะไม่ถูกสร้าง\nIf you did not ask for this, do nothing: no account is made.")
	})
	if err != nil {
		slog.Error("the letter for a new account cannot be sent", "error", err)
	}
}

// ErrOtherPassword: the link was asked for by somebody who typed another one.
var ErrOtherPassword = invalid("this is not the password the account was asked for with; create the account again to choose another")

// VerifyOutside makes the account of whoever opened the link and knows the
// password it was asked for with, and says its address. The link alone is not
// enough: anybody can ask for an account with the address of somebody else,
// who would open it for them and share it with them.
func (s *Service) VerifyOutside(ctx context.Context, token, password string) (string, error) {
	bad := invalid("the link is not valid or was already used")
	key := hashCode(token)
	var p siteSignUp
	if err := s.S.GetDoc(ctx, "sitesignup", key, &p); isNotFound(err) {
		return "", bad
	} else if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(p.Hash), []byte(password)) != nil {
		return "", ErrOtherPassword
	}
	o := &Outsider{ID: webPrefix + id.New(), Name: p.Name, Email: p.Email, Outside: true, Active: true, App: p.App, Notice: p.Notice, At: s.Now()}
	return p.Email, s.record(ctx, Actor{ID: o.ID, Name: o.Name, Outside: true}, "outside.create", "outside", o.ID, map[string]any{"app": p.App}, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "sitesignup "+p.Email); err != nil {
			return err
		}
		if err := s.S.GetDoc(ctx, "sitesignup", key, &p); err != nil { // a second click at the same time
			return bad
		}
		if s.Now().Sub(p.At) > verifyTTL {
			return invalid("the link has expired; register again")
		}
		if _, err := s.S.GetCredential(ctx, webPrefix+p.Email); err == nil {
			return bad // an earlier letter was used: its password counts
		} else if !isNotFound(err) {
			return err
		}
		if err := s.S.DeleteDoc(ctx, "sitesignup", key); err != nil {
			return err
		}
		if err := s.S.PutDoc(ctx, "outside", o.ID, o); err != nil {
			return err
		}
		return s.keepPassword(ctx, webPrefix+p.Email, o.ID, p.Hash, false)
	})
}

// ---- signing in: as everybody, but only here

// siteGuess counts wrong passwords for an address nobody has an account with.
type siteGuess struct {
	At     time.Time  `json:"at"`
	Failed int        `json:"failed"`
	Until  *time.Time `json:"until,omitempty"`
}

const guessesFor = 30 * 24 * time.Hour

// guess answers for such an address as "try" does for one with an account:
// if only accounts were locked after some wrong passwords, that would tell
// which addresses have one.
func (s *Service) guess(ctx context.Context, login, password string) (locked bool, err error) {
	key, until := hashCode(login), time.Time{}
	_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password)) // take as long as a real check
	sec := s.SecuritySettings(ctx)
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "siteguess "+key); err != nil {
			return err
		}
		g, now := siteGuess{}, s.Now()
		if err := s.S.GetDoc(ctx, "siteguess", key, &g); err != nil && !isNotFound(err) {
			return err
		}
		if g.Until != nil && now.Before(*g.Until) {
			until = *g.Until
			return nil
		}
		if g.Until, g.At, g.Failed = nil, now, g.Failed+1; g.Failed >= sec.LockAfter {
			t := now.Add(time.Duration(sec.LockMinutes) * time.Minute)
			g.Until, g.Failed = &t, 0
		}
		return s.S.PutDoc(ctx, "siteguess", key, g)
	})
	if err != nil {
		return false, err
	}
	if !until.IsZero() {
		return true, lockedOut(until)
	}
	return false, ErrBadLogin
}

func (s *Service) SignInOutside(ctx context.Context, email, password string, ci ...ClientInfo) (*SignInResult, error) {
	return s.signIn(ctx, true, email, password, firstInfo(ci))
}

func (s *Service) SignInOutsideMFA(ctx context.Context, ticket, method, code string, ci ...ClientInfo) (*SignInResult, error) {
	return s.signInMFA(ctx, true, ticket, method, code, firstInfo(ci))
}

func (s *Service) VerifyOutsideSession(ctx context.Context, tok string) (Actor, TokenState, error) {
	return s.verifySession(ctx, true, tok)
}

func (s *Service) ForgotOutside(ctx context.Context, app, email string, ci ClientInfo) {
	if _, err := s.liveSite(ctx, app); err == nil {
		s.forgot(ctx, webPrefix+strings.ToLower(strings.TrimSpace(email)), s.siteURL(ctx, app, "/login/reset"), ci)
	}
}

// OutsideToken: a session token of an account of the public. It says nothing
// about whether the token is good.
func (s *Service) OutsideToken(tok string) bool {
	c, ok := s.parseToken(tok)
	return ok && isOutside(c.Sub)
}

// ---- what administrators do

func (s *Service) Outsiders(ctx context.Context, by Actor) ([]*Outsider, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	all, err := docs[Outsider](ctx, s, "outside", "")
	slices.SortFunc(all, func(a, b *Outsider) int { return b.At.Compare(a.At) })
	return all, err
}

// SetOutsider closes an account or opens it again; every call asks, so it
// counts at once.
func (s *Service) SetOutsider(ctx context.Context, by Actor, user string, active bool) (*Outsider, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	var o *Outsider
	err := s.record(ctx, by, "outside.active", "outside", user, map[string]any{"active": active}, func(ctx context.Context) (err error) {
		if o, err = s.outsider(ctx, user); err != nil {
			return err
		}
		o.Active = active
		return s.S.PutDoc(ctx, "outside", user, o)
	})
	return o, err
}

// RenameOutsider: the name is the person's own to put right.
func (s *Service) RenameOutsider(ctx context.Context, by Actor, name string) (*Outsider, error) {
	if !by.Outside {
		return nil, ErrForbidden
	}
	if name = personName(name); name == "" {
		return nil, invalid("give your name")
	}
	var o *Outsider
	err := s.record(ctx, by, "outside.name", "outside", by.ID, nil, func(ctx context.Context) (err error) {
		if o, err = s.outsider(ctx, by.ID); err != nil {
			return err
		}
		o.Name = name
		return s.S.PutDoc(ctx, "outside", by.ID, o)
	})
	return o, err
}

const draftsFor = 90 * 24 * time.Hour

// sweepOutside throws away what nobody finished: sign-ups never confirmed,
// and forms begun long ago; and the keys of cases opened long ago.
func (s *Service) sweepOutside(ctx context.Context) error {
	for kind, old := range map[string]time.Duration{"sitesignup": verifyTTL, "siteasked": 24 * time.Hour, "sitedraft": draftsFor, "siteguess": guessesFor, "opened": onceFor} {
		if err := s.S.DropDocsBefore(ctx, kind, s.Now().Add(-old)); err != nil {
			return err
		}
	}
	return nil
}

// mailOutsider tells somebody with an account that the office answered.
func (s *Service) mailOutsider(ctx context.Context, user, kind string) {
	o, err := s.outsider(ctx, user)
	if err != nil || !o.Active || kind != "privacy-answer" {
		return
	}
	_ = s.queuePersonal(ctx, o.Email, "มีคำตอบเรื่องข้อมูลส่วนบุคคลของคุณ / An answer about your personal data",
		"เข้าสู่ระบบเพื่ออ่านคำตอบ\nSign in to read the answer.\n\n"+s.siteURL(ctx, o.App, "/me/profile"))
}
