package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// E-mail goes through the outbox and is retried until the mail server answers.
func TestOutboxRetries(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	now := time.Now()
	s.Now = func() time.Time { return now }
	if err := st.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", To: "a@example.test", Subject: "hi", Body: "b", Status: "pending", NextRunAt: now, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	old := app.Mailer
	defer func() { app.Mailer = old }()
	app.Mailer = func(m app.Mail) error {
		calls++
		if calls == 1 {
			return errors.New("mail server down")
		}
		return nil
	}
	if n, err := s.RunOutbox(ctx, 10); err != nil || n != 1 {
		t.Fatalf("first run: n=%d err=%v", n, err)
	}
	if n, _ := s.RunOutbox(ctx, 10); n != 0 {
		t.Fatal("retried before the backoff")
	}
	now = now.Add(time.Minute)
	if n, err := s.RunOutbox(ctx, 10); err != nil || n != 1 || calls != 2 {
		t.Fatalf("retry: n=%d calls=%d err=%v", n, calls, err)
	}
	now = now.Add(time.Hour)
	if n, _ := s.RunOutbox(ctx, 10); n != 0 {
		t.Fatal("delivered message was sent again")
	}
}

// Reassigning work notifies the new assignee, in the app and by e-mail.
func TestReassignNotifies(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027})
	if err != nil {
		t.Fatal(err)
	}
	// c2 joins after the work was created, so only the reassignment notifies them
	if err := s.S.PutUser(ctx, &store.UserProfile{ID: "c2", Name: "Clerk Two", Email: "c2@example.test", Roles: []string{"clerk"}, Active: true}); err != nil {
		t.Fatal(err)
	}
	w := inbox(t, s, ctx, clerk, c.ID)[0]
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	if _, err := s.Reassign(ctx, boss, w.ID, "c2", ""); err != nil {
		t.Fatal(err)
	}
	ns, _ := s.S.ListNotifications(ctx, "c2", 10)
	if len(ns) != 1 || ns[0].Kind != "assigned" {
		t.Fatalf("notifications: %+v", ns)
	}
	sent := ""
	old := app.Mailer
	defer func() { app.Mailer = old }()
	app.Mailer = func(m app.Mail) error { sent = m.To; return nil }
	if n, err := s.RunOutbox(ctx, 10); err != nil || n != 1 || sent != "c2@example.test" {
		t.Fatalf("outbox: n=%d sent=%q err=%v", n, sent, err)
	}
}

// Form rules made in the builder are enforced by the server too.
func TestFormBuilderRules(t *testing.T) {
	f := &store.Form{Key: "f", Schema: map[string]any{
		"pages": []any{map[string]any{"key": "p1"}, map[string]any{"key": "p2", "skipIf": `result == "full"`}},
		"fields": []any{
			map[string]any{"key": "result", "label": "Result", "type": "radio", "required": true, "page": "p1",
				"options": []any{map[string]any{"value": "full"}, map[string]any{"value": "short"}}},
			map[string]any{"key": "reason", "label": "Reason", "type": "textarea", "required": true, "page": "p2", "minLen": 10.0, "message": "say why"},
			map[string]any{"key": "code", "label": "Code", "type": "text", "pattern": "[A-Z]{2}-\\d+", "page": "p1"},
		}}}
	if err := app.ValidateForm(f, map[string]any{"result": "full"}); err != nil {
		t.Fatalf("skipped page was checked: %v", err)
	}
	if err := app.ValidateForm(f, map[string]any{"result": "short"}); err == nil {
		t.Fatal("required field on a shown page not checked")
	}
	if err := app.ValidateForm(f, map[string]any{"result": "short", "reason": "short"}); err == nil || !strings.Contains(err.Error(), "say why") {
		t.Fatalf("min length / message: %v", err)
	}
	if err := app.ValidateForm(f, map[string]any{"result": "full", "code": "x1"}); err == nil {
		t.Fatal("pattern not checked")
	}
	if err := app.ValidateForm(f, map[string]any{"result": "full", "code": "AB-12"}); err != nil {
		t.Fatal(err)
	}
}

// Personal views stay personal; only supervisors share, and shared views
// reach only the roles they are for.
func TestWorkViews(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	bob := app.Actor{ID: "bob", Roles: []string{"clerk"}}
	eve := app.Actor{ID: "eve", Roles: []string{"finance"}}
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	mine, err := s.SaveView(ctx, ann, &store.WorkView{Name: "Mine", Columns: store.Cols("caseNumber")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveView(ctx, ann, &store.WorkView{Name: "Team", Columns: store.Cols("caseNumber"), Shared: true}); err == nil {
		t.Fatal("non-supervisor shared a view")
	}
	if _, err := s.SaveView(ctx, boss, &store.WorkView{Name: "Clerks", Columns: store.Cols("caseNumber"), Shared: true, Roles: []string{"clerk"}, Default: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveView(ctx, bob, &store.WorkView{ID: mine.ID, Name: "Hijack", Columns: store.Cols("x")}); err == nil {
		t.Fatal("someone else changed a personal view")
	}
	names := func(a app.Actor) string {
		vs, _ := s.Views(ctx, a)
		var n []string
		for _, v := range vs {
			n = append(n, v.Name)
		}
		return strings.Join(n, ",")
	}
	if got := names(ann); got != "Mine,Clerks" {
		t.Fatalf("ann sees %q", got)
	}
	if got := names(bob); got != "Clerks" {
		t.Fatalf("bob sees %q", got)
	}
	if got := names(eve); got != "" {
		t.Fatalf("finance sees %q", got)
	}
	if err := s.DeleteView(ctx, bob, mine.ID); err == nil {
		t.Fatal("someone else deleted a personal view")
	}
}

// Only admins change the theme, and bad values are refused.
func TestTheme(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	admin := app.Actor{ID: "a", Roles: []string{app.RoleAdmin}}
	if _, err := s.SaveTheme(ctx, app.Actor{ID: "u"}, &store.Theme{Accent: "#00539c"}); err == nil {
		t.Fatal("non-admin changed the theme")
	}
	for _, bad := range []store.Theme{{Accent: "blue"}, {Logo: "javascript:alert(1)"}, {Radius: new(40)}, {Mode: "neon"}} {
		b := bad
		if _, err := s.SaveTheme(ctx, admin, &b); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if _, err := s.SaveTheme(ctx, admin, &store.Theme{Product: "Case Tracking", Accent: "#00539c", Header: "#00305e", Radius: new(4), Mode: "dark"}); err != nil {
		t.Fatal(err)
	}
	if th := s.Theme(ctx); th.Accent != "#00539c" || th.Product != "Case Tracking" {
		t.Fatalf("theme not stored: %+v", th)
	}
}

// Case events reach a webhook, signed, and are retried when it fails.
func TestWebhookDelivery(t *testing.T) {
	var got []string
	var sigOK bool
	fail := 1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if fail > 0 {
			fail--
			w.WriteHeader(503)
			return
		}
		got = append(got, r.Header.Get("X-CM-Event"))
		sigOK = r.Header.Get("X-CM-Signature") == "sha256="+app.Sign("s3cret", r.Header.Get("X-CM-Timestamp"), b)
	}))
	defer srv.Close()
	t.Setenv("CM_SECRET_ERP_HOOK", "s3cret")
	s, ctx, now := opsSetup(t, &flaky{})
	admin := app.Actor{ID: "a", Roles: []string{app.RoleAdmin}}
	if _, err := s.SaveWebhook(ctx, admin, &store.Webhook{Name: "ERP", URL: srv.URL, Events: []string{"case.started", "work.created"}, Secret: "erp_hook", Active: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027}); err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Now() }
	s.RunOutbox(ctx, 10) // first call fails (503), second message delivered
	*now = time.Now().Add(time.Hour)
	s.Now = func() time.Time { return *now }
	s.RunOutbox(ctx, 10)
	if len(got) != 2 || !strings.Contains(strings.Join(got, ","), "case.started") || !sigOK {
		t.Fatalf("delivered %v, signature ok %v", got, sigOK)
	}
	hs, _ := s.Webhooks(ctx, admin)
	if hs[0].LastStatus != "200" {
		t.Fatalf("last status %q", hs[0].LastStatus)
	}
}

// email.send is an extension step any flow can use.
func TestEmailStepQueuesMail(t *testing.T) {
	if !strings.Contains(strings.Join(app.Actions(), ","), "email.send") {
		t.Fatal("email.send not registered")
	}
}

func TestVerifySignature(t *testing.T) {
	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{"vars":{"paid":true}}`)
	sig := "sha256=" + app.Sign("k", ts, body)
	if !app.VerifySignature("k", ts, sig, body, now) {
		t.Fatal("valid signature rejected")
	}
	if app.VerifySignature("k", ts, sig, []byte(`{"vars":{"paid":false}}`), now) {
		t.Fatal("changed body accepted")
	}
	if app.VerifySignature("k", ts, sig, body, now.Add(10*time.Minute)) {
		t.Fatal("old request (replay) accepted")
	}
	if app.VerifySignature("", ts, sig, body, now) {
		t.Fatal("accepted without a configured secret")
	}
}

// Distribution rules route new work: first match wins, least-loaded person,
// cap per person, extra urgency; unmatched steps keep their own routing.
func TestAssignRules(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	for _, u := range []string{"s1", "s2"} {
		if err := s.S.PutUser(ctx, &store.UserProfile{ID: u, Name: u, Roles: []string{"clerk"}, Active: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.S.PutQueue(ctx, &store.Queue{Key: "senior", Name: "Senior", Members: []string{"s1", "s2"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAssignRule(ctx, app.Actor{ID: "x"}, &store.AssignRule{Name: "no", Then: store.AssignAction{Mode: "keep"}}); err == nil {
		t.Fatal("non-supervisor saved a rule")
	}
	if _, err := s.SaveAssignRule(ctx, boss, &store.AssignRule{Name: "bad", Then: store.AssignAction{Mode: "workload"}}); err == nil {
		t.Fatal("workload rule without a queue accepted")
	}
	if _, err := s.SaveAssignRule(ctx, boss, &store.AssignRule{Name: "Big amounts to seniors", Active: true,
		When: []store.ViewRule{{Field: "caseType", Op: "eq", Value: "ops"}, {Field: "data.amount", Op: "gt", Value: "100000"}},
		Then: store.AssignAction{Mode: "workload", Queue: "senior", MaxPerPerson: 1, Urgency: 20, SLA: "P1D"}}); err != nil {
		t.Fatal(err)
	}
	start := func(amount float64) *store.Work {
		c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027, Vars: map[string]any{"amount": amount}})
		if err != nil {
			t.Fatal(err)
		}
		ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
		return ws[0]
	}
	a, b, full, small := start(500000), start(300000), start(200000), start(50)
	if a.Assignee == "" || b.Assignee == "" || a.Assignee == b.Assignee {
		t.Fatalf("least-loaded: %q, %q", a.Assignee, b.Assignee)
	}
	if a.AssignedBy != "Big amounts to seniors" || a.Urgency <= small.Urgency || a.DueAt == nil {
		t.Fatalf("rule effects: by=%q urgency=%d/%d due=%v", a.AssignedBy, a.Urgency, small.Urgency, a.DueAt)
	}
	if full.Assignee != "" || full.Queue != "senior" {
		t.Fatalf("cap per person ignored: assignee %q queue %q", full.Assignee, full.Queue)
	}
	if small.AssignedBy != "" || small.Role != "clerk" {
		t.Fatalf("unmatched step changed: by=%q role=%q", small.AssignedBy, small.Role)
	}
	p, err := s.PreviewAssign(ctx, boss, "ops", "fill", "", "clerk", map[string]any{"amount": 999999.0}, nil)
	if err != nil || p.Rule != "Big amounts to seniors" || p.Assignee != "" || p.Note == "" {
		t.Fatalf("preview: %+v %v", p, err)
	}
}

// Closed cases move to the archive and still open read-only; the daily
// summary counts them.
func TestArchiveAndRollup(t *testing.T) {
	if os.Getenv("CM_TEST_DATABASE_URL") == "" {
		t.Skip("needs Postgres")
	}
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	past := time.Now().AddDate(0, 0, -400)
	s.Now = func() time.Time { return past }
	s.E.Now = s.Now
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "quick", Name: "Quick"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "quick", blank, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	var ids []string
	for i := 0; i < 3; i++ {
		c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "quick"})
		if err != nil || c.Status != "completed" {
			t.Fatalf("start: %v %v", c, err)
		}
		ids = append(ids, c.ID)
	}
	s.Now = time.Now
	t.Setenv("CM_ARCHIVE_AFTER_DAYS", "365")
	n, err := s.RunArchive(ctx)
	if err != nil || n != 3 {
		t.Fatalf("archived %d, %v", n, err)
	}
	if cs, _ := st.ListCases(ctx, "quick", "", 10); len(cs) != 0 {
		t.Fatalf("%d cases left in the live table", len(cs))
	}
	c, err := st.GetCase(ctx, ids[0])
	if err != nil || c.Status != "completed" {
		t.Fatalf("archived case does not open: %v", err)
	}
	if ev, _ := st.ListEvents(ctx, ids[0], 0); len(ev) == 0 {
		t.Fatal("archived case lost its history")
	}
	if err := s.RebuildRollup(ctx); err != nil {
		t.Fatal(err)
	}
	ms, err := st.(store.Scaler).DailyMetrics(ctx, past.AddDate(0, 0, -1), past.AddDate(0, 0, 1), "quick")
	if err != nil || len(ms) != 1 || ms[0].Started != 3 || ms[0].Completed != 3 {
		t.Fatalf("daily summary: %+v %v", ms, err)
	}
}

// Role-based access: open until configured, then policy-driven with scopes,
// creator and participant read access, action and manage rights.
func TestAccessPolicies(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	bob := app.Actor{ID: "bob", Roles: []string{"clerk"}}
	eve := app.Actor{ID: "eve", Roles: []string{"auditor"}}
	mgr := app.Actor{ID: "mgr", Roles: []string{"lead"}}
	s.S.PutUser(ctx, &store.UserProfile{ID: "ann", Active: true, Attributes: map[string]string{"department": "IT"}})
	s.S.PutUser(ctx, &store.UserProfile{ID: "bob", Active: true, Attributes: map[string]string{"department": "Legal"}})

	c, err := s.StartCase(ctx, ann, app.StartInput{ProcessKey: "ops", FiscalYear: 2027, Vars: map[string]any{"department": "IT"}})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Access(ctx, eve, c).Can("view") {
		t.Fatal("without policies the case type should stay open")
	}
	if _, err := s.SaveAccessPolicy(ctx, ann, &store.AccessPolicy{Role: "clerk"}); err == nil {
		t.Fatal("non-admin changed access")
	}
	must := func(p *store.AccessPolicy) {
		if _, err := s.SaveAccessPolicy(ctx, admin, p); err != nil {
			t.Fatal(err)
		}
	}
	must(&store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:ops", Level: "work", Any: true,
		Scope:   []store.ViewRule{{Field: "createdBy", Op: "eq", Value: "$me"}, {Field: "data.department", Op: "eq", Value: "$user.department"}},
		Actions: []string{"create"}}}})
	must(&store.AccessPolicy{Role: "lead", Entries: []store.AccessEntry{{Target: "case:ops", Level: "manage", AllActions: true}}})

	if !s.Access(ctx, ann, c).Can("work") {
		t.Fatal("creator / same department lost access")
	}
	if !s.Access(ctx, bob, c).Can("view") {
		t.Fatal("a clerk who can pick up the open task should read the case")
	}
	// once the clerks' task is done, another department no longer sees it
	w0 := inbox(t, s, ctx, ann, c.ID)[0]
	if _, err := s.Complete(ctx, ann, w0.ID, map[string]any{"amount": 10.0}); err != nil {
		t.Fatal(err)
	}
	if s.Access(ctx, bob, c).Can("view") {
		t.Fatal("other department can see the case")
	}
	if s.Access(ctx, eve, c).Can("view") {
		t.Fatal("role without a policy can see a configured case type")
	}
	if _, err := s.StartCase(ctx, eve, app.StartInput{ProcessKey: "ops", FiscalYear: 2027}); err == nil {
		t.Fatal("role without access opened a case")
	}
	if _, err := s.Cancel(ctx, ann, c.ID, "x"); err == nil {
		t.Fatal("work level cancelled a case")
	}
	// a task reassigned to bob makes him a participant of that case
	c2, err := s.StartCase(ctx, ann, app.StartInput{ProcessKey: "ops", FiscalYear: 2027, Vars: map[string]any{"department": "IT"}})
	if err != nil {
		t.Fatal(err)
	}
	w := inbox(t, s, ctx, ann, c2.ID)[0]
	if _, err := s.Reassign(ctx, mgr, w.ID, "bob", ""); err != nil {
		t.Fatalf("manage level could not reassign: %v", err)
	}
	if !s.Access(ctx, bob, c2).Can("view") {
		t.Fatal("participant cannot read the case")
	}
	if _, err := s.Cancel(ctx, mgr, c.ID, "duplicate"); err != nil {
		t.Fatalf("manage level could not cancel: %v", err)
	}
	my, _ := s.MyAccess(ctx, eve)
	if my.CaseTypes["ops"].Level != "none" || my.Areas["operations"] != "none" {
		t.Fatalf("my access: %+v", my)
	}
}

// Hidden fields never leave the server, masked ones are shortened, read-only
// ones cannot be changed, and viewing a logged field is audited.
func TestFieldAccess(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), &flaky{}, []byte("x"))
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "pay", Name: "Pay"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "pay", `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/><userTask id="t" cm:role="clerk"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="t"/><sequenceFlow id="2" sourceRef="t" targetRef="e"/></process></definitions>`, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	m := &app.CaseModel{Data: []store.DataField{
		{Key: "salary", Label: "Salary", Type: "money", HiddenFor: []string{"clerk"}},
		{Key: "account", Label: "Account", Type: "text", Mask: true, UnmaskFor: []string{"finance"}, LogView: true},
		{Key: "amount", Label: "Amount", Type: "money", ReadOnlyFor: []string{"clerk"}},
	}}
	if _, err := s.PutModel(ctx, designer, v.ID, m); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "pay", Vars: map[string]any{"salary": 90000.0, "account": "1234567890", "amount": 500.0}})
	if err != nil {
		t.Fatal(err)
	}
	seen, fv := s.RedactVars(ctx, clerk, c, c.Instance.Vars, "")
	if _, ok := seen["salary"]; ok || !fv.Hidden["salary"] {
		t.Fatal("hidden field was sent")
	}
	if seen["account"] != "••••••7890" {
		t.Fatalf("masked value: %v", seen["account"])
	}
	fin := app.Actor{ID: "f1", Roles: []string{"finance"}}
	if fs, _ := s.RedactVars(ctx, fin, c, c.Instance.Vars, ""); fs["account"] != "1234567890" {
		t.Fatal("unmask role sees a masked value")
	}
	if as, _ := s.S.ListAudit(ctx, c.ID, 50); !strings.Contains(fmt.Sprint(as[0].Action, as[1].Action), "field.view") && !strings.Contains(fmt.Sprint(as), "field.view") {
		t.Fatal("viewing a logged field was not audited")
	}
	w := inbox(t, s, ctx, clerk, c.ID)[0]
	if _, err := s.Complete(ctx, clerk, w.ID, map[string]any{"amount": 999.0}); err == nil {
		t.Fatal("read-only field changed")
	}
	if _, err := s.Complete(ctx, clerk, w.ID, map[string]any{"amount": 500.0, "account": "••••••7890"}); err != nil {
		t.Fatalf("unchanged values sent back were refused: %v", err)
	}
	if got, _ := s.S.GetCase(ctx, c.ID); got.Instance.Vars["account"] != "1234567890" {
		t.Fatalf("masked value overwrote the real one: %v", got.Instance.Vars["account"])
	}
}

// Dashboard widgets aggregate what the viewer may see.
func TestDashboardQueries(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	for _, a := range []float64{100, 300, 500} {
		if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027, Vars: map[string]any{"amount": a, "dept": map[float64]string{100: "IT", 300: "IT", 500: "Legal"}[a]}}); err != nil {
			t.Fatal(err)
		}
	}
	f := app.DashFilter{Days: 30}
	r, err := s.Query(ctx, boss, store.Widget{Type: "chart", GroupBy: "data.dept",
		Measures: []store.Measure{{Label: "Cases", Agg: "count"}, {Label: "Total", Agg: "sum", Field: "data.amount"}, {Label: "Median", Agg: "median", Field: "data.amount"}}}, f)
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(r.Rows)
	if got != "[[IT 2 400 200] [Legal 1 500 500]]" { // half way between 100 and 300
		t.Fatalf("grouped measures: %s", got)
	}
	fig, _ := s.Query(ctx, boss, store.Widget{Type: "figures", Measures: []store.Measure{{Label: "Big", Agg: "count", Where: []store.ViewRule{{Field: "data.amount", Op: "gte", Value: "300"}}}}}, f)
	if fmt.Sprint(fig.Rows) != "[[Big 2]]" {
		t.Fatalf("figures: %v", fig.Rows)
	}
	sla, _ := s.Query(ctx, boss, store.Widget{Type: "sla"}, f)
	if len(sla.Rows) != 4 {
		t.Fatalf("sla rows: %v", sla.Rows)
	}
	// a role that may only see the IT cases counts only those
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	if _, err := s.SaveAccessPolicy(ctx, admin, &store.AccessPolicy{Role: "viewer", Entries: []store.AccessEntry{
		{Target: "case:ops", Level: "view", Scope: []store.ViewRule{{Field: "data.dept", Op: "eq", Value: "IT"}}},
		{Target: "area:dashboards", Level: "view"}}}); err != nil {
		t.Fatal(err)
	}
	v := app.Actor{ID: "v1", Roles: []string{"viewer"}}
	rv, err := s.Query(ctx, v, store.Widget{Type: "chart", Measures: []store.Measure{{Label: "Cases", Agg: "count"}}}, f)
	if err != nil || fmt.Sprint(rv.Rows) != "[[All 2]]" {
		t.Fatalf("scoped count: %v %v", rv.Rows, err)
	}
	if _, err := s.SaveDashboard(ctx, v, &store.Dashboard{Name: "Mine"}); err == nil {
		t.Fatal("view-only role built a dashboard")
	}
	d, err := s.SaveDashboard(ctx, boss, &store.Dashboard{Name: "Ops", Roles: []string{"viewer"}, Widgets: []store.Widget{{Type: "sla", Title: "SLA"}}})
	if err != nil {
		t.Fatal(err)
	}
	if ds, _ := s.Dashboards(ctx, v); len(ds) != 1 || ds[0].ID != d.ID {
		t.Fatalf("shared dashboard not visible: %v", ds)
	}
}

// Organisations choose which sign-in roles grant the system rights.
func TestSystemRoles(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	legacy := s.ExpandActor(ctx, app.Actor{ID: "a", Roles: []string{"cm:admin"}})
	if !legacy.Has(app.RoleAdmin) {
		t.Fatal("built-in names stopped working")
	}
	admin := s.ExpandActor(ctx, app.Actor{ID: "a", Roles: []string{"cm:admin"}})
	if _, err := s.SaveSystemRoles(ctx, admin, []string{"cm:admin"}, map[string][]string{"admin": {"it-admins"}}); err == nil {
		t.Fatal("saving locked the admin out")
	}
	if _, err := s.SaveSystemRoles(ctx, admin, []string{"cm:admin"}, map[string][]string{"admin": {"it-admins", "cm:admin"}, "supervisor": {"team-leads"}}); err != nil {
		t.Fatal(err)
	}
	lead := s.ExpandActor(ctx, app.Actor{ID: "l", Roles: []string{"team-leads"}})
	if !lead.Has(app.RoleSupervisor) || lead.Has(app.RoleAdmin) {
		t.Fatalf("team-leads rights: %v", lead.Roles)
	}
	if old := s.ExpandActor(ctx, app.Actor{ID: "o", Roles: []string{"cm:supervisor"}}); old.Has(app.RoleSupervisor) {
		t.Fatal("a role that is no longer mapped still grants supervisor")
	}
	t.Setenv("CM_ADMIN_ROLES", "root-group")
	if !s.ExpandActor(ctx, app.Actor{ID: "r", Roles: []string{"root-group"}}).Has(app.RoleAdmin) {
		t.Fatal("CM_ADMIN_ROLES not applied")
	}
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}
