package app_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestMailLog(t *testing.T) {
	t.Setenv("PUBLIC_WEB_URL", "https://cases.example.test")
	ready, old := app.MailReady, app.Mailer
	defer func() { app.MailReady, app.Mailer = ready, old }()
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "adm": {app.RoleAdmin}})
	now := time.Now()
	k.s.Now = func() time.Time { return now }
	for _, id := range []string{"ann", "adm"} {
		u, _ := k.s.S.GetUser(k.ctx, id)
		u.Email = id + "@example.test"
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	k.publish("pay", flow(`<userTask id="sign" cm:assignee="ann"/>`), nil)
	run := func() {
		t.Helper()
		_, err := k.s.RunOutbox(k.ctx, 20)
		k.ok(err)
	}
	log := func(status string) *app.MailLogPage {
		t.Helper()
		x, err := k.s.MailLog(k.ctx, sysAdmin, status)
		k.ok(err)
		return x
	}

	// without a mail server what would have been sent is said to be thrown away
	app.MailReady = func() bool { return false }
	t.Setenv("SMTP_HOST", "")
	c := k.start(sysAdmin, "pay", nil)
	if x := log(""); x.Waiting != 1 || x.List[0].Status != "waiting" || x.Ready {
		t.Fatalf("%+v", x)
	}
	run()
	if x := log(""); len(x.List) != 1 || x.List[0].Status != "none" || x.List[0].To != "ann@example.test" || x.List[0].Case != c.ID || x.Waiting != 0 {
		t.Fatalf("%+v", x)
	}

	// a server that refuses: it waits with the reason, then gives up
	app.MailReady = func() bool { return true }
	app.Mailer = func(app.Mail) error { return errors.New("550 no such mailbox") }
	k.start(sysAdmin, "pay", nil)
	run()
	if x := log("waiting"); len(x.List) != 1 || x.List[0].Error == "" || x.List[0].Attempts != 1 || x.List[0].Next == nil {
		t.Fatalf("%+v", x)
	}
	for range 20 {
		now = now.Add(12 * time.Hour)
		run()
	}
	if x := log("failed"); x.Failed != 1 || len(x.List) != 1 {
		t.Fatalf("%+v", x)
	}

	// the test mode: marked, to one address, and the log knows whose it was
	var got []app.Mail
	app.Mailer = func(m app.Mail) error { got = append(got, m); return nil }
	if _, err := k.s.SaveMail(k.ctx, sysAdmin, app.MailSettings{TestTo: "not an address"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	_, err := k.s.SaveMail(k.ctx, sysAdmin, app.MailSettings{TestTo: "test@example.test"})
	k.ok(err)
	k.start(sysAdmin, "pay", nil)
	run()
	if len(got) != 1 || got[0].To != "test@example.test" || !strings.HasPrefix(got[0].Subject, "[ทดสอบ / Test]") || !strings.Contains(got[0].Body, "ann@example.test") || !strings.Contains(got[0].HTML, "ann@example.test") {
		t.Fatalf("%+v", got)
	}
	if x := log("sent"); len(x.List) != 1 || x.List[0].To != "ann@example.test" || x.List[0].Went != "test@example.test" {
		t.Fatalf("%+v", x)
	}
	// a code that proves who somebody is goes to that person only
	got = nil
	k.ok(k.s.ConfirmCode(k.ctx, app.Actor{ID: "ann", Roles: []string{"clerk"}}, "w1"))
	run()
	if len(got) != 1 || got[0].To != "ann@example.test" || strings.Contains(got[0].Subject, "Test") {
		t.Fatalf("%+v", got)
	}

	if _, err := k.s.MailLog(k.ctx, clerk, ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("a clerk reads the log", err)
	}
	if x, err := k.s.MailLog(store.WithTenant(k.ctx, "other"), sysAdmin, ""); err != nil || len(x.List) != 0 {
		t.Fatalf("another organisation sees it: %+v %v", x, err)
	}
	// what is too old goes by itself
	now = now.AddDate(0, 0, 95)
	k.start(sysAdmin, "pay", nil)
	run()
	if x, err := k.s.S.ListDocs(k.ctx, "maillog", ""); err != nil || len(x) != 1 {
		t.Fatalf("%d lines are left, %v", len(x), err)
	}
}
