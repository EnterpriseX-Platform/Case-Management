package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// tokenIn is what stands after the # of the newest letter with such a link.
func tokenIn(t *testing.T, s *app.Service, ctx context.Context, link string) (token, body string) {
	t.Helper()
	ms, err := s.S.ListOutbox(ctx, "", "", 100)
	must(t, err)
	var at time.Time
	for _, m := range ms {
		if _, x, ok := strings.Cut(m.Body, link); ok && !m.CreatedAt.Before(at) {
			token, _, _ = strings.Cut(x, "\n")
			body, at = m.Body, m.CreatedAt
		}
	}
	if body == "" {
		t.Fatal("no letter with", link)
	}
	return token, body
}

// visitorAccount makes an account of the public the way a person does.
func visitorAccount(t *testing.T, s *app.Service, ctx context.Context, name string) app.Actor {
	t.Helper()
	mail := strings.ToLower(name+id.New()) + "@example.test"
	n, err := s.Site(ctx, "front")
	must(t, err)
	in := app.SiteSignUp{Name: name, Email: mail, Password: "Visitor-pass-1"}
	before, err := s.BeforeSignUp(ctx, "front")
	must(t, err)
	if n.Notice != (before.Notice != nil) || before.MinLength < 8 {
		t.Fatalf("before signing up %+v, the site says %v", before, n.Notice)
	}
	if before.Notice != nil {
		if in.Notice = "another"; s.CheckSignUp(ctx, "front", &in) == nil {
			t.Fatal("an account without the notice in force")
		}
		in.Notice = before.Notice.Sum
	}
	must(t, s.CheckSignUp(ctx, "front", &in))
	s.SignUpOutside(ctx, "front", in)
	tok, _ := tokenIn(t, s, ctx, "/signup/verify#")
	if _, err := s.VerifyOutside(ctx, tok, "Another-pass-1"); !errors.Is(err, app.ErrOtherPassword) {
		t.Fatal("opened without the password", err)
	}
	_, err = s.VerifyOutside(ctx, tok, in.Password)
	must(t, err)
	if _, err := s.VerifyOutside(ctx, tok, in.Password); err == nil {
		t.Fatal("the link works twice")
	}
	r, err := s.SignInOutside(ctx, mail, "Visitor-pass-1")
	must(t, err)
	a, _, err := s.VerifyOutsideSession(ctx, r.Token)
	must(t, err)
	if !a.Outside || len(a.Roles) != 0 {
		t.Fatalf("%+v", a)
	}
	if _, _, err := s.VerifySession(ctx, r.Token); err == nil {
		t.Fatal("the session of a visitor is one of the organisation")
	}
	return a
}

func TestRequestsOfAnAccount(t *testing.T) {
	app.PasswordCost = bcrypt.MinCost
	t.Setenv("PUBLIC_WEB_URL", "https://case.example.test")
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	s.BuiltIn = true
	siteApp(t, s, ctx, "needed", nil)
	ann, ben := visitorAccount(t, s, ctx, "Ann"), visitorAccount(t, s, ctx, "Ben")
	actx, bctx := app.WithOutsider(ctx, ann), app.WithOutsider(ctx, ben)

	f, err := s.PublicForm(ctx, "front", "ask")
	must(t, err)
	data := map[string]any{"name": "Ann", "mail": "", "agree": true}
	if _, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, data); !errors.Is(err, app.ErrNeedAccount) {
		t.Fatal("sent without an account", err)
	}
	if _, err := s.PublicUpload(ctx, "front", "ask", f.Ticket, "a.txt", []byte("hello")); !errors.Is(err, app.ErrNeedAccount) {
		t.Fatal("a file without an account", err)
	}
	// a form begun, kept, taken up again: with nothing the form does not ask
	d, err := s.KeepSiteDraft(actx, ann, "front", "ask", f.Ticket, map[string]any{"name": "An", "secret": "x"})
	if err != nil || d.Data["name"] != "An" || d.Data["secret"] != nil {
		t.Fatal(d, err)
	}
	if _, err := s.SiteDraft(bctx, ben, "front", "ask"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("the draft of somebody else", err)
	}
	if m, err := s.MySite(actx, ann, "front"); err != nil || len(m.Drafts) != 1 || len(m.Requests) != 0 || m.Name != "Ann" {
		t.Fatal(m, err)
	}
	if d, err = s.SiteDraft(actx, ann, "front", "ask"); err != nil {
		t.Fatal(err)
	}
	r, err := s.PublicSend(actx, "front", "ask", d.Ticket, f.Notice.Sum, data)
	if err != nil || r.ID == "" {
		t.Fatal(r, err)
	}
	m, err := s.MySite(actx, ann, "front")
	if err != nil || len(m.Drafts) != 0 || len(m.Requests) != 1 || m.Requests[0].ID != r.ID || m.Requests[0].Stage != "Checked" || m.Requests[0].Todo {
		t.Fatalf("%+v %v", m, err)
	}
	if m, err := s.MySite(bctx, ben, "front"); err != nil || len(m.Requests) != 0 {
		t.Fatal(m, err)
	}
	// opened without a code by its owner, and by nobody else
	if p, err := s.Track(actx, app.ByAccount(r.ID)); err != nil || p.Number != r.Number {
		t.Fatal(p, err)
	}
	for _, c := range []context.Context{bctx, ctx} {
		if _, err := s.Track(c, app.ByAccount(r.ID)); err == nil {
			t.Fatal("somebody else opened it")
		}
		if err := s.TrackAsk(c, app.ByAccount(r.ID), "access", "give me all"); err == nil {
			t.Fatal("somebody else asked for it")
		}
	}
	for _, trick := range []string{ann.ID + "/" + r.ID, "../" + ann.ID + "/" + r.ID, "", "/"} {
		if _, err := s.Track(bctx, app.ByAccount(trick)); err == nil {
			t.Fatal("opened as", trick)
		}
	}
	// the code goes on working, but takes the request into no other account
	if _, err := s.Track(ctx, r.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimCase(bctx, ben, "front", r.Code); err == nil {
		t.Fatal("a request changed hands")
	}
	if _, err := s.ClaimCase(bctx, ben, "front", app.ByAccount(r.ID)); err == nil {
		t.Fatal("claimed without its code")
	}
	if got, err := s.ClaimCase(actx, ann, "front", r.Code); err != nil || got != r.ID {
		t.Fatal(got, err)
	}
	if _, err := s.ClaimCase(ctx, clerk, "front", r.Code); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("an official claims", err)
	}
	// their data: their own
	if x, err := s.MyData(actx, ann, true); err != nil || len(x.Cases) != 1 || len(x.Consents) != 1 {
		t.Fatalf("%+v %v", x, err)
	}
	if x, err := s.MyData(bctx, ben, true); err != nil || len(x.Cases) != 0 {
		t.Fatalf("%+v %v", x, err)
	}
	// nobody of the organisation meets them
	us, err := s.S.ListUsers(ctx)
	must(t, err)
	for _, u := range us {
		if strings.HasPrefix(u.ID, "web:") {
			t.Fatal("among the people of the organisation", u)
		}
	}
	if _, err := s.Outsiders(ctx, clerk); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
}

// A request sent without an account is taken into one by its code, at one
// site and by one person.
func TestClaimByCode(t *testing.T) {
	app.PasswordCost = bcrypt.MinCost
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	t.Setenv("PUBLIC_WEB_URL", "https://case.example.test")
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	s.BuiltIn = true
	siteApp(t, s, ctx, "offered", nil)
	f, err := s.PublicForm(ctx, "front", "ask")
	must(t, err)
	r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "Ann", "mail": "ann@example.test", "agree": true})
	must(t, err)
	if r.ID != "" {
		t.Fatal("the inner id goes to somebody without an account")
	}
	// letters lead to the site, and to its own domain once it has one
	track := "/site/" + s.ID(ctx, store.KindApp, "front") + "/track"
	if _, body := tokenIn(t, s, ctx, track); !strings.Contains(body, "https://case.example.test"+s.TenantPath(ctx)+track) {
		t.Fatal(body)
	}
	ann, ben := visitorAccount(t, s, ctx, "Ann"), visitorAccount(t, s, ctx, "Ben")
	if _, err := s.ClaimCase(app.WithOutsider(ctx, ann), ann, "elsewhere", r.Code); err == nil {
		t.Fatal("claimed on another site")
	}
	if _, err := s.ClaimCase(app.WithOutsider(ctx, ann), ann, "front", "AAAA-BBBB-CCCC"); !errors.Is(err, app.ErrCode) {
		t.Fatal(err)
	}
	if got, err := s.ClaimCase(app.WithOutsider(ctx, ann), ann, "front", strings.ToLower(r.Code)); err != nil || got == "" {
		t.Fatal(got, err)
	}
	if _, err := s.ClaimCase(app.WithOutsider(ctx, ben), ben, "front", r.Code); err == nil {
		t.Fatal("claimed twice")
	}
	if m, err := s.MySite(app.WithOutsider(ctx, ann), ann, "front"); err != nil || len(m.Requests) != 1 {
		t.Fatal(m, err)
	}
}

// The site and its pages are in the file of an app.
func TestSiteInTheFileOfAnApp(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	siteApp(t, s, ctx, "offered", nil)
	data, name, err := s.ExportWholeApp(ctx, designer, "front")
	must(t, err)
	b, err := importer.Parse(name, data, importer.Options{})
	must(t, err)
	s2 := app.New(newStore(t), nil, []byte("x"))
	if _, err := importer.Commit(ctx, s2, sysAdmin, b, name); err != nil {
		t.Fatal(err)
	}
	a, err := s2.S.GetApp(ctx, "front")
	must(t, err)
	if x := a.Draft.Site; x == nil || x.Home != "start" || x.Accounts != "offered" || len(x.Menu) != 4 || len(x.Pages) != 1 {
		t.Fatalf("%+v", a.Draft.Site)
	}
	if sc, err := s2.S.GetScreen(ctx, "start"); err != nil || sc.Layout["rows"] == nil {
		t.Fatal("the page did not come along", err)
	}
}
