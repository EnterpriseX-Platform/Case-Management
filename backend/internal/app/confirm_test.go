package app_test

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A step may ask who sends it to prove again who they are.
func TestStepAsksWhoYouAre(t *testing.T) {
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"clerk"}, "cat": {"clerk"}})
	now := time.Now()
	k.s.Now = func() time.Time { return now }
	as := func(id string) app.Actor { return app.Actor{ID: id, Roles: []string{"clerk"}} }
	for _, id := range []string{"ann", "bob"} {
		u, _ := k.s.S.GetUser(k.ctx, id)
		u.Email = id + "@example.test"
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	k.ok(k.s.SetUserPassword(k.ctx, sysAdmin, "ann", "First-pass-1", false)) // bob signs in elsewhere, cat has no address
	xml := flow(`<userTask id="sign" cm:role="clerk"/>`)
	v := k.publish("pay", xml, nil, store.Binding{NodeID: "sign", UI: "form", Role: "clerk", Confirm: true})
	if err := k.s.PutBindings(k.ctx, designer, v.ID, []store.Binding{{NodeID: "sign", UI: "form", Role: "clerk"}}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("taken away from a published version: %v", err)
	}
	d := k.draft("ext", xml, nil)
	if err := k.s.PutBindings(k.ctx, designer, d.ID, []store.Binding{{NodeID: "sign", UI: "external", URL: "https://x.example", Confirm: true}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("another system confirms: %v", err)
	}

	c := k.start(as("ann"), "pay", nil)
	w := k.work(c.ID, "sign")[0]
	var need *app.ConfirmNeeded
	if err := k.do(as("ann"), c.ID, "sign", nil); !errors.As(err, &need) || need.Methods[0] != "password" {
		t.Fatalf("sent without a proof: %v", err)
	}
	if _, err := k.s.CompleteByCallback(k.ctx, w.ID, k.s.CallbackToken(w.ID), nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("sent by a system: %v", err)
	}
	if _, err := k.s.Confirm(k.ctx, as("ann"), w.ID, "wrong", "", app.ClientInfo{}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a wrong password: %v", err)
	}
	send := func(by app.Actor, id, ticket string) error {
		_, err := k.s.Complete(app.WithConfirm(k.ctx, ticket), by, id, nil)
		return err
	}
	tk, err := k.s.Confirm(k.ctx, as("ann"), w.ID, "First-pass-1", "", app.ClientInfo{})
	k.ok(err)
	other := k.start(as("ann"), "pay", nil)
	for what, err := range map[string]error{
		"for other work":     send(as("ann"), k.work(other.ID, "sign")[0].ID, tk),
		"of somebody else":   send(as("bob"), w.ID, tk),
		"a made-up one":      send(as("ann"), w.ID, tk+"x"),
		"a sign-in as proof": send(as("ann"), w.ID, session(k, "ann@example.test", "First-pass-1")),
	} {
		if !errors.As(err, &need) {
			t.Fatalf("%s: %v", what, err)
		}
	}
	now = now.Add(6 * time.Minute)
	if err := send(as("ann"), w.ID, tk); !errors.As(err, &need) {
		t.Fatalf("too old: %v", err)
	}
	tk, err = k.s.Confirm(k.ctx, as("ann"), w.ID, "First-pass-1", "", app.ClientInfo{})
	k.ok(err)
	if _, _, err := k.s.VerifyToken(k.ctx, tk); err == nil {
		t.Fatal("the proof opens a session")
	}
	k.ok(send(as("ann"), w.ID, tk))
	as1, _ := k.s.S.ListAudit(k.ctx, c.ID, 50)
	how := ""
	for _, a := range as1 {
		if m, ok := a.Data["confirmed"].(map[string]any); ok && a.Action == "work.complete" {
			how, _ = m["by"].(string)
		}
	}
	if how != "password" {
		t.Fatalf("the trail does not say how: %q", how)
	}

	// guessing here locks the account like at the sign-in
	w = k.work(other.ID, "sign")[0]
	for range 10 {
		_, err = k.s.Confirm(k.ctx, as("ann"), w.ID, "guess", "", app.ClientInfo{})
	}
	if !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("may guess for ever: %v", err)
	}

	// a person without a password here gets a code for this work only
	if _, err := k.s.Confirm(k.ctx, as("bob"), w.ID, "", "123456", app.ClientInfo{}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a code that was never sent: %v", err)
	}
	k.ok(k.s.ConfirmCode(k.ctx, as("bob"), w.ID))
	if err := k.s.ConfirmCode(k.ctx, as("bob"), w.ID); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("mail after mail: %v", err)
	}
	ms, _ := k.s.S.ListOutbox(k.ctx, "email", "pending", 50)
	code := ""
	for _, m := range ms {
		if m.To == "bob@example.test" && strings.Contains(m.Subject, "Code to confirm") {
			code = regexp.MustCompile(`\d{6}`).FindString(m.Body)
		}
	}
	third := k.start(as("bob"), "pay", nil)
	if _, err := k.s.Confirm(k.ctx, as("bob"), k.work(third.ID, "sign")[0].ID, "", code, app.ClientInfo{}); err == nil {
		t.Fatal("the code counts for other work")
	}
	tk, err = k.s.Confirm(k.ctx, as("bob"), w.ID, "", code, app.ClientInfo{})
	k.ok(err)
	if _, err := k.s.Confirm(k.ctx, as("bob"), w.ID, "", code, app.ClientInfo{}); err == nil {
		t.Fatal("the code counts twice")
	}
	k.ok(send(as("bob"), w.ID, tk))
	if err := k.do(as("cat"), third.ID, "sign", nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("no way to confirm: %v", err)
	}
}

func session(k *kit, email, pw string) string {
	r, err := k.s.SignIn(k.ctx, email, pw)
	k.ok(err)
	return r.Token
}

// The setting must not get lost on the way from the stages to the flow, nor
// be left out of a published version.
func TestConfirmSettingStays(t *testing.T) {
	k := newKit(t, nil)
	v := k.draft("plain", blank, nil)
	lc := func(on bool) *store.Lifecycle {
		return &store.Lifecycle{Stages: []store.LCStage{{Key: "s1", Name: "One", Kind: "primary", Steps: []store.LCStep{{Key: "sign", Name: "Sign", Kind: "task", Role: "clerk", Confirm: on}}}, {Key: "done", Name: "Done", Kind: "resolution"}}}
	}
	set := func() store.Binding {
		t.Helper()
		bs, err := k.s.S.GetBindings(k.ctx, v.ID)
		k.ok(err)
		if len(bs) != 1 {
			t.Fatalf("%+v", bs)
		}
		return bs[0]
	}
	_, _, err := k.s.SaveLifecycle(k.ctx, designer, v.ID, lc(true))
	k.ok(err)
	if b := set(); !b.Confirm {
		t.Fatalf("lost on a step without a form: %+v", b)
	}
	// another system shows the step: it cannot confirm anything
	b := set()
	b.Confirm, b.UI, b.URL = false, "external", "https://x.example"
	k.ok(k.s.PutBindings(k.ctx, designer, v.ID, []store.Binding{b}))
	_, _, err = k.s.SaveLifecycle(k.ctx, designer, v.ID, lc(false))
	k.ok(err)
	if _, _, err = k.s.SaveLifecycle(k.ctx, designer, v.ID, lc(true)); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a step nobody could finish: %v", err)
	}

	p := k.publish("pay", flow(`<userTask id="sign" cm:role="clerk"/>`), nil, store.Binding{NodeID: "sign", UI: "form", Role: "clerk", Confirm: true})
	k.ok(k.s.PutBindings(k.ctx, designer, p.ID, nil))
	if bs, _ := k.s.S.GetBindings(k.ctx, p.ID); len(bs) != 1 || !bs[0].Confirm {
		t.Fatalf("left out of a published version: %+v", bs)
	}
}

// Whoever holds an open session can neither choose where the code goes nor
// guess for ever, not even with many tries at once.
func TestConfirmAgainstAStolenSession(t *testing.T) {
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"clerk"}})
	now := time.Now()
	k.s.Now = func() time.Time { return now }
	ann, bob := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"clerk"}}
	for _, id := range []string{"ann", "bob"} {
		u, _ := k.s.S.GetUser(k.ctx, id)
		u.Email = id + "@example.test"
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	mails := func(to, about string) string {
		ms, _ := k.s.S.ListOutbox(k.ctx, "email", "pending", 50)
		for _, m := range ms {
			if m.To == to && strings.Contains(m.Subject, about) {
				return m.Body
			}
		}
		return ""
	}
	_, err := k.s.RequestEmailChange(k.ctx, bob, "thief@example.test", "https://x.example")
	k.ok(err)
	link := regexp.MustCompile(`email=(\S+)`).FindStringSubmatch(mails("thief@example.test", "Confirm your"))
	if !strings.Contains(mails("thief@example.test", "Confirm your"), "https://x.example"+k.s.TenantPath(k.ctx)+"/profile") {
		t.Fatal("a link without the organisation")
	}
	tok, _ := url.QueryUnescape(link[1])
	_, err = k.s.ConfirmEmailChange(k.ctx, bob, tok)
	k.ok(err)
	k.ok(k.s.ConfirmCode(k.ctx, bob, "w1"))
	if mails("thief@example.test", "Code to confirm") != "" || mails("bob@example.test", "Code to confirm") == "" {
		t.Fatal("the code goes to an address the session chose")
	}
	// a new code does not give new tries
	for range 4 {
		_, err = k.s.Confirm(k.ctx, bob, "w1", "", "nope", app.ClientInfo{})
	}
	now = now.Add(time.Minute)
	k.ok(k.s.ConfirmCode(k.ctx, bob, "w1"))
	_, _ = k.s.Confirm(k.ctx, bob, "w1", "", "nope", app.ClientInfo{})
	now = now.Add(time.Minute)
	if err := k.s.ConfirmCode(k.ctx, bob, "w1"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("guesses for ever: %v", err)
	}
	// an administrator's address counts again
	_, err = k.s.SaveProfile(k.ctx, sysAdmin, &store.UserProfile{ID: "bob", Email: "bob2@example.test", Active: true})
	k.ok(err)
	if u, _ := k.s.S.GetUser(k.ctx, "bob"); u.ProofAddress() != "bob2@example.test" {
		t.Fatalf("%+v", u)
	}

	k.ok(k.s.SetUserPassword(k.ctx, sysAdmin, "ann", "First-pass-1", false))
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { _, _ = k.s.Confirm(k.ctx, ann, "w1", "guess", "", app.ClientInfo{}) })
	}
	wg.Wait()
	if _, err := k.s.Confirm(k.ctx, ann, "w1", "First-pass-1", "", app.ClientInfo{}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("twelve tries at once count as one: %v", err)
	}
	if _, err := k.s.SignIn(k.ctx, "ann@example.test", "First-pass-1"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%v", err)
	}

	// an authenticator: a code once, whatever it is for; a recovery code in its place
	now = now.Add(time.Hour)
	sec := k.s.SecuritySettings(k.ctx)
	sec.MFA = "optional"
	_, err = k.s.SaveSecuritySettings(k.ctx, sysAdmin, sec)
	k.ok(err)
	e, err := k.s.StartTOTP(k.ctx, ann, "")
	k.ok(err)
	rec, err := k.s.ConfirmTOTP(k.ctx, ann, app.TOTPCode(e.Secret, now))
	k.ok(err)
	now = now.Add(time.Minute)
	code, got := app.TOTPCode(e.Secret, now), atomic.Int32{}
	for _, w := range []string{"w1", "w2", "w3"} {
		wg.Go(func() {
			if _, err := k.s.Confirm(k.ctx, ann, w, "First-pass-1", code, app.ClientInfo{}); err == nil {
				got.Add(1)
			}
		})
	}
	wg.Wait()
	if got.Load() != 1 {
		t.Fatalf("one code counted %d times", got.Load())
	}
	_, err = k.s.Confirm(k.ctx, ann, "w1", "First-pass-1", rec[0], app.ClientInfo{})
	k.ok(err)
	if _, err = k.s.Confirm(k.ctx, ann, "w1", "First-pass-1", rec[0], app.ClientInfo{}); err == nil {
		t.Fatal("a recovery code counts twice")
	}
	sec.MFA = "off"
	_, err = k.s.SaveSecuritySettings(k.ctx, sysAdmin, sec)
	k.ok(err)
	_, err = k.s.Confirm(k.ctx, ann, "w1", "First-pass-1", "", app.ClientInfo{})
	k.ok(err)
}
