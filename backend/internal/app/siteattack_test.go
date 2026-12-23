package app_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"golang.org/x/crypto/bcrypt"
)

func attacked(t *testing.T) (*app.Service, context.Context, *time.Time) {
	t.Helper()
	app.PasswordCost = bcrypt.MinCost
	t.Setenv("PUBLIC_WEB_URL", "https://case.example.test")
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	t.Cleanup(func() { app.MailReady = ready })
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	s.BuiltIn = true
	now := time.Now().UTC().Truncate(time.Second)
	s.Now = func() time.Time { return now }
	siteApp(t, s, ctx, "offered", nil)
	return s, ctx, &now
}

func signUpAs(t *testing.T, s *app.Service, ctx context.Context, name, mail, password string) {
	t.Helper()
	in := app.SiteSignUp{Name: name, Email: mail, Password: password}
	f, err := s.PublicForm(ctx, "front", "ask")
	must(t, err)
	in.Notice = f.Notice.Sum
	must(t, s.CheckSignUp(ctx, "front", &in))
	s.SignUpOutside(ctx, "front", in)
}

// Somebody types the address of another person with a password of their own,
// just before that person makes an account. The letter that arrives must not
// open an account whose password the first one knows.
func TestSiteSignUpInTheNameOfSomebodyElse(t *testing.T) {
	s, ctx, now := attacked(t)
	mail := "victim-" + strings.ToLower(id.New()) + "@example.test"
	signUpAs(t, s, ctx, "Mallory", mail, "Mallory-pass-1")
	*now = now.Add(time.Minute)
	signUpAs(t, s, ctx, "Victim", mail, "Victims-pass-1") // no second letter so soon
	tok, _ := tokenIn(t, s, ctx, "/signup/verify#")
	if _, err := s.VerifyOutside(ctx, tok, "Victims-pass-1"); !errors.Is(err, app.ErrOtherPassword) {
		t.Fatal(err)
	}
	if r, err := s.SignInOutside(ctx, mail, "Mallory-pass-1"); err == nil {
		t.Fatal("the account of the victim opens with the password of somebody else", r.User)
	}
	*now = now.Add(2 * time.Minute) // asked for again, it is theirs
	signUpAs(t, s, ctx, "Victim", mail, "Victims-pass-1")
	tok, _ = tokenIn(t, s, ctx, "/signup/verify#")
	if got, err := s.VerifyOutside(ctx, tok, "Victims-pass-1"); err != nil || got != mail {
		t.Fatal(got, err)
	}
	r, err := s.SignInOutside(ctx, mail, "Victims-pass-1")
	if err != nil || r.User.Name != "Victim" {
		t.Fatal(r, err)
	}
}

// Wrong passwords may not tell which addresses have an account.
func TestSiteSignInTellsNoAddress(t *testing.T) {
	s, ctx, now := attacked(t)
	known := visitorAccount(t, s, ctx, "Ann")
	m, err := s.MySite(ctx, known, "")
	must(t, err)
	try := func(mail string) []string {
		var out []string
		for i := 0; i < 12; i++ {
			_, err := s.SignInOutside(ctx, mail, "Wrong-pass-1")
			out = append(out, err.Error())
		}
		*now = now.Add(24 * time.Hour) // the wait is over
		_, err := s.SignInOutside(ctx, mail, "Wrong-pass-1")
		return append(out, err.Error())
	}
	start := *now
	a := try(m.Email)
	*now = start
	if b := try("nobody-" + strings.ToLower(id.New()) + "@example.test"); strings.Join(a, "|") != strings.Join(b, "|") {
		t.Fatalf("an address with an account answers otherwise:\n%v\n%v", a, b)
	}
}

// A domain whose record is gone may belong to somebody else already: no link
// with a key in it goes there, while the pages still answer for some days.
func TestSiteLinksLeaveALostDomain(t *testing.T) {
	s, ctx, now := attacked(t)
	ann := visitorAccount(t, s, ctx, "Ann")
	m, err := s.MySite(ctx, ann, "")
	must(t, err)
	host := "fund-" + strings.ToLower(id.New()) + ".example.test"
	d, err := s.AddSiteDomain(ctx, sysAdmin, "front", host)
	must(t, err)
	there := true
	s.LookupTXT = func(context.Context, string) ([]string, error) {
		if there {
			return []string{d.Value}, nil
		}
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	_, err = s.CheckSiteDomain(ctx, sysAdmin, "front", host)
	must(t, err)
	there, *now = false, now.Add(25*time.Hour)
	_, err = s.RunSites(ctx)
	must(t, err)
	if _, err := s.SiteAt(ctx, host); err != nil {
		t.Fatal("switched off at once", err)
	}
	s.ForgotOutside(ctx, "front", m.Email, app.ClientInfo{})
	if _, body := tokenIn(t, s, ctx, "/login/reset#"); strings.Contains(body, host) {
		t.Fatal("the key to the account goes to a domain that is lost:", body)
	}
	if x, err := s.Site(ctx, "front"); err != nil || x.Domain != "" {
		t.Fatal(x.Domain, err)
	}
}
