package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestForgottenPassword(t *testing.T) {
	t.Setenv("PUBLIC_WEB_URL", "https://cases.example.test")
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Now()
	s.Now = func() time.Time { return now }
	admin := app.Actor{ID: "root", Roles: []string{app.RoleAdmin}}
	for _, u := range []*store.UserProfile{{ID: "ann", Name: "Ann", Email: "ann@example.test", Active: true}, {ID: "old", Name: "Old", Email: "old@example.test", Active: true}} {
		if err := s.S.PutUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if err := s.SetUserPassword(ctx, admin, u.ID, "First-pass-1", false); err != nil {
			t.Fatal(err)
		}
	}
	old, _ := s.S.GetUser(ctx, "old")
	old.Active = false
	_ = s.S.PutUser(ctx, old)
	mails := func() []*store.OutboxMsg {
		ms, _ := s.S.ListOutbox(ctx, "email", "pending", 50)
		return ms
	}
	s.ForgotPassword(ctx, "nobody@example.test", app.ClientInfo{})
	s.ForgotPassword(ctx, "old@example.test", app.ClientInfo{})
	if len(mails()) != 0 {
		t.Fatal("a link for somebody who cannot sign in")
	}
	in, err := s.SignIn(ctx, "ann@example.test", "First-pass-1")
	if err != nil {
		t.Fatal(err)
	}
	s.ForgotPassword(ctx, " Ann@Example.test ", app.ClientInfo{})
	s.ForgotPassword(ctx, "ann@example.test", app.ClientInfo{}) // at once again: nothing more is sent
	ms := mails()
	if len(ms) != 1 || ms[0].To != "ann@example.test" {
		t.Fatalf("%d mails", len(ms))
	}
	link, rest, ok := strings.Cut(ms[0].Body, "/login/reset#")
	// the address of the organisation, not one the request came with
	ok = ok && strings.Contains(link, "https://cases.example.test/")
	if !ok {
		t.Fatal(ms[0].Body)
	}
	tok := strings.Fields(rest)[0]
	if ds, _ := s.Deliveries(ctx, admin, "pending"); len(ds) != 1 || ds[0].Body != "" {
		t.Fatal("the link is shown to the administrator")
	}
	if _, _, err := s.VerifyToken(ctx, tok); err == nil {
		t.Fatal("the link is a session")
	}
	if err := s.ResetPassword(ctx, in.Token, "Second-pass-2", app.ClientInfo{}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a session is a link: %v", err)
	}
	if err := s.ResetPassword(ctx, tok, "short", app.ClientInfo{}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a poor password: %v", err)
	}
	now = now.Add(time.Minute)
	if err := s.ResetPassword(ctx, tok, "Second-pass-2", app.ClientInfo{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.VerifyToken(ctx, in.Token); err == nil {
		t.Fatal("the old session still works")
	}
	if err := s.ResetPassword(ctx, tok, "Third-pass-3", app.ClientInfo{}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("used twice: %v", err)
	}
	if _, err := s.SignIn(ctx, "ann@example.test", "First-pass-1"); err == nil {
		t.Fatal("the old password still works")
	}
	if _, err := s.SignIn(ctx, "ann@example.test", "Second-pass-2"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour) // a link nobody opened in time
	s.ForgotPassword(ctx, "ann@example.test", app.ClientInfo{})
	for _, m := range mails() {
		if _, rest, ok := strings.Cut(m.Body, "/login/reset#"); ok {
			tok = strings.Fields(rest)[0]
			now = now.Add(31 * time.Minute)
			if err := s.ResetPassword(ctx, tok, "Fourth-pass-4", app.ClientInfo{}); !errors.Is(err, app.ErrInvalid) {
				t.Fatalf("after its time: %v", err)
			}
		}
	}
}
