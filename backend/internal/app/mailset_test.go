package app_test

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// An organisation says who its e-mails come from and what they say.
func TestMailOfAnOrganisation(t *testing.T) {
	t.Setenv("SMTP_FROM", "Platform <no-reply@platform.test>")
	t.Setenv("SMTP_FROM_DOMAINS", "agency.test, elsewhere=other.test")
	t.Setenv("PUBLIC_WEB_URL", "https://cases.example.test")
	ready, old := app.MailReady, app.Mailer
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady, app.Mailer = ready, old }()
	var got []app.Mail
	app.Mailer = func(m app.Mail) error { got = append(got, m); return nil }
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "adm": {app.RoleAdmin}})
	for _, id := range []string{"ann", "adm"} {
		u, _ := k.s.S.GetUser(k.ctx, id)
		u.Email = id + "@example.test"
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	send := func() app.Mail {
		t.Helper()
		got = nil
		_, err := k.s.RunOutbox(k.ctx, 20)
		k.ok(err)
		if len(got) != 1 {
			t.Fatalf("%d mails", len(got))
		}
		return got[0]
	}
	head := func(m app.Mail) mail.Header {
		raw, err := app.MailBytes(m)
		k.ok(err)
		x, err := mail.ReadMessage(strings.NewReader(string(raw)))
		k.ok(err)
		return x.Header
	}
	k.publish("pay", flow(`<userTask id="sign" cm:assignee="ann"/>`), nil)
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	k.start(sysAdmin, "pay", nil)
	m := send()
	h := head(m)
	from, _ := mail.ParseAddress(h.Get("From"))
	if from.Address != "no-reply@platform.test" || h.Get("Date") == "" || h.Get("Message-Id") == "" || !strings.Contains(m.Body, "https://cases.example.test"+k.s.TenantPath(k.ctx)+"/work/") {
		t.Fatalf("%v %s", h, m.Body)
	}

	for what, in := range map[string]app.MailSettings{
		"an address of another domain":   {From: "boss@bank.test"},
		"a name that holds an address":   {FromName: "boss@bank.test"},
		"a line more in the header":      {ReplyTo: "a@agency.test\r\nBcc: x@y.test"},
		"a kind nobody knows":            {Kinds: map[string]app.MailText{"nope": {Off: true}}},
		"a breach nobody hears of":       {Kinds: map[string]app.MailText{"privacy-breach": {Off: true}}},
		"a field the letter has not":     {Kinds: map[string]app.MailText{"assigned": {Body: store.Text{Th: "{{code}}"}}}},
		"a receipt without its code":     {Kinds: map[string]app.MailText{"visitor.receipt": {Body: store.Text{Th: "ขอบคุณ {{link}}"}}}},
		"a receipt without it, English":  {Kinds: map[string]app.MailText{"visitor.receipt": {Body: store.Text{Th: "{{code}} {{link}}", En: "Thanks"}}}},
		"what the letter was about, out": {Kinds: map[string]app.MailText{"visitor.news": {Subject: store.Text{Th: "{{title}}"}}}},
	} {
		if _, err := k.s.SaveMail(k.ctx, sysAdmin, in); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", what, err)
		}
	}
	set := app.MailSettings{FromName: "กองคลัง", From: "case@agency.test", ReplyTo: "help@agency.test",
		Kinds: map[string]app.MailText{"assigned": {Subject: store.Text{Th: "งานของ {{name}}: {{title}}"}}}}
	if _, err := k.s.SaveMail(k.ctx, ann, set); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a clerk changes it: %v", err)
	}
	_, err := k.s.SaveMail(k.ctx, sysAdmin, set)
	k.ok(err)
	_, err = k.s.StartCase(k.ctx, sysAdmin, app.StartInput{ProcessKey: "pay", Title: "T"})
	k.ok(err)
	m = send()
	h = head(m)
	from, _ = mail.ParseAddress(h.Get("From"))
	if from.Address != "case@agency.test" || from.Name != "กองคลัง" || h.Get("Reply-To") != "help@agency.test" || !strings.HasPrefix(m.Subject, "งานของ ann: ") {
		t.Fatalf("%v %s", h, m.Subject)
	}

	// only this organisation, and not after the platform takes the domain back
	other := store.WithTenant(context.Background(), "elsewhere")
	if p, err := k.s.MailPage(other, sysAdmin); err != nil || p.From != "" || len(p.Domains) != 1 || p.Domains[0] != "other.test" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := k.s.SaveMail(other, sysAdmin, app.MailSettings{From: "boss@agency.test"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("mail in the name of another organisation: %v", err)
	}
	t.Setenv("SMTP_FROM_DOMAINS", "")
	to, err := k.s.TryMail(k.ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, "visitor.receipt", "en")
	k.ok(err)
	m = send()
	if m.From.Address != "no-reply@platform.test" || m.To != to || to != "adm@example.test" || !strings.Contains(m.Body, "Your code: ") {
		t.Fatalf("%+v", m)
	}

	// turned off: the message stays in the application
	set.From, set.Kinds = "", map[string]app.MailText{"assigned": {Off: true}}
	_, err = k.s.SaveMail(k.ctx, sysAdmin, set)
	k.ok(err)
	k.start(sysAdmin, "pay", nil)
	if ms, _ := k.s.S.ListOutbox(k.ctx, "email", "pending", 5); len(ms) != 0 {
		t.Fatalf("sent all the same: %s", ms[0].Subject)
	}
}
