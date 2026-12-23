package app_test

// Regression tests for the holes closed in phase 0 of the app platform plan.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const idpA = "https://id.example/idp"

func addPerson(t *testing.T, s *app.Service, ctx context.Context, email string, roles ...string) {
	t.Helper()
	if err := s.S.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Name: email, Roles: roles, Active: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserPassword(ctx, sysAdmin, email, "first-pass-1", false); err != nil {
		t.Fatal(err)
	}
}

// 0.3: a person who writes an administrator's address on their own profile
// must not become that administrator, in any of the places that used it.
func TestOwnEmailNeverBecomesAnIdentity(t *testing.T) {
	s, ctx, now := idSetup(t)
	app.MailReady = func() bool { return true }
	t.Cleanup(func() { app.MailReady = func() bool { return false } })
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{MFA: "optional"}); err != nil {
		t.Fatal(err)
	}
	addPerson(t, s, ctx, "boss@x.test", app.RoleAdmin)
	addPerson(t, s, ctx, "eve@x.test", "clerk")
	eve := app.Actor{ID: "eve@x.test", Name: "Eve", Roles: []string{"clerk"}}

	// the profile page alone changes nothing
	if u, err := s.SaveProfile(ctx, eve, &store.UserProfile{ID: eve.ID, Email: "boss@x.test"}); err != nil || u.Email != "eve@x.test" {
		t.Fatalf("own e-mail changed without confirmation: %+v %v", u, err)
	}
	// even a profile that already shows the address (saved before the fix)
	u, _ := s.S.GetUser(ctx, eve.ID)
	u.Email, u.Login = "boss@x.test", ""
	_ = s.S.PutUser(ctx, u)
	if got := s.SignInAddress(ctx, u); got != "eve@x.test" {
		t.Fatalf("other systems are told %q", got)
	}
	if _, err := s.StartTOTP(ctx, eve, ""); err != nil {
		t.Fatal(err)
	}
	if cr, _ := s.S.GetCredential(ctx, "boss@x.test"); cr.MFA != nil {
		t.Fatal("a second factor was written to somebody else's account")
	}
	if _, err := s.ChangePassword(ctx, eve, "first-pass-1", "second-pass-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignIn(ctx, "boss@x.test", "first-pass-1"); err != nil {
		t.Fatalf("the administrator's password changed: %v", err)
	}
	if err := s.SetUserPassword(ctx, sysAdmin, eve.ID, "third-pass-33", false); err != nil {
		t.Fatal(err)
	}
	if cr, _ := s.S.GetCredential(ctx, "boss@x.test"); cr.UserID != "boss@x.test" {
		t.Fatal("the administrator's account was given to somebody else")
	}

	// the real way: a link to the new address, opened by the same person
	if _, err := s.RequestEmailChange(ctx, eve, "eve.new@x.test", "https://cm.example"); err != nil {
		t.Fatal(err)
	}
	link := ""
	ms, _ := s.S.ListOutbox(ctx, "email", "", 50)
	for _, m := range ms {
		if i := strings.Index(m.Body, "/profile?email="); m.To == "eve.new@x.test" && i > 0 {
			link = strings.Fields(m.Body[i+len("/profile?email="):])[0]
		}
	}
	if link == "" {
		t.Fatal("no confirmation link sent")
	}
	if _, err := s.ConfirmEmailChange(ctx, app.Actor{ID: "boss@x.test"}, link); err == nil {
		t.Fatal("somebody else used the link")
	}
	if u, err := s.ConfirmEmailChange(ctx, eve, link); err != nil || u.Email != "eve.new@x.test" {
		t.Fatalf("confirm: %+v %v", u, err)
	}
	if _, err := s.ConfirmEmailChange(ctx, eve, link); err == nil {
		t.Fatal("link used twice")
	}
	_, _ = s.RequestEmailChange(ctx, eve, "late@x.test", "")
	*now = now.Add(25 * time.Hour)
	// a sign-in still uses the account's own address
	if _, err := s.SignIn(ctx, "eve@x.test", "third-pass-33"); err != nil {
		t.Fatalf("sign-in after the change: %v", err)
	}
	// a supervisor does not redirect other people's messages
	sup := app.Actor{ID: "sup", Roles: []string{app.RoleSupervisor}}
	if _, err := s.SaveProfile(ctx, sup, &store.UserProfile{ID: "boss@x.test", Email: "sup@x.test", Active: true}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("supervisor changed an e-mail: %v", err)
	}
}

// 0.3: outside sign-ins are tied to the provider's account, not the address.
func TestExternalSignInUsesTheSubject(t *testing.T) {
	s, ctx, _ := idSetup(t)
	addPerson(t, s, ctx, "boss@x.test", app.RoleAdmin)
	addPerson(t, s, ctx, "ann@x.test", "clerk")
	in := func(sub, email string, unverified bool) (*app.SignInResult, error) {
		return s.SignInExternal(ctx, app.ExternalIdentity{Issuer: idpA, Subject: sub, Email: email, EmailUnverified: unverified}, app.ExternalOptions{})
	}
	if _, err := in("s-0", "boss@x.test", true); err == nil {
		t.Fatal("an address the provider never confirmed signed in")
	}
	if r, err := in("s-ann", "ann@x.test", false); err != nil || r.User.ID != "ann@x.test" {
		t.Fatalf("first sign-in: %+v %v", r, err)
	}
	if r, err := in("s-ann", "boss@x.test", false); err != nil || r.User.ID != "ann@x.test" {
		t.Fatalf("a changed address moved the person to another account: %+v %v", r, err)
	}
	if _, err := in("s-other", "ann@x.test", false); err == nil {
		t.Fatal("a second provider account took over the person")
	}
	if err := s.ResetExternalLinks(ctx, app.Actor{ID: "x", Roles: []string{"clerk"}}, "ann@x.test"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("anybody may untie accounts")
	}
	if err := s.ResetExternalLinks(ctx, sysAdmin, "ann@x.test"); err != nil {
		t.Fatal(err)
	}
	if r, err := in("s-other", "ann@x.test", false); err != nil || r.User.ID != "ann@x.test" {
		t.Fatalf("after the reset: %+v %v", r, err)
	}
}

// 0.7: a required second factor is required however people sign in.
func TestRequiredSecondFactorThroughProvider(t *testing.T) {
	s, ctx, _ := idSetup(t)
	addPerson(t, s, ctx, "ann@x.test", "clerk")
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "bob@x.test", Email: "bob@x.test", Roles: []string{"clerk"}, Active: true})
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{MFA: "required", EmailCode: true}); err != nil {
		t.Fatal(err)
	}
	in := func(who string, amr ...string) (*app.SignInResult, error) {
		return s.SignInExternal(ctx, app.ExternalIdentity{Issuer: idpA, Subject: "s-" + who, Email: who, AMR: amr}, app.ExternalOptions{})
	}
	r, err := in("ann@x.test", "pwd")
	if err != nil || !r.MFASetup {
		t.Fatalf("no set-up asked: %+v %v", r, err)
	}
	if _, st, err := s.VerifySession(ctx, r.Token); err != nil || !st.MFASetup {
		t.Fatalf("the session is complete without a second factor: %+v %v", st, err)
	}
	if _, err := s.SetEmailCode(ctx, app.Actor{ID: "ann@x.test"}, true); err != nil {
		t.Fatal(err)
	}
	if _, st, err := s.VerifySession(ctx, r.Token); err != nil || st.MFASetup {
		t.Fatalf("set up, but still held back: %+v %v", st, err)
	}
	if _, err := in("ann@x.test", "pwd"); err == nil {
		t.Fatal("enrolled, but no second factor was asked for")
	}
	if r, err := in("ann@x.test", "pwd", "otp"); err != nil || r.MFASetup {
		t.Fatalf("with a second factor: %+v %v", r, err)
	}
	if _, err := in("bob@x.test"); err == nil {
		t.Fatal("no account here and no second factor confirmed")
	}
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{MFA: "required", TrustProviderMFA: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := in("bob@x.test"); err != nil {
		t.Fatalf("the provider is trusted: %v", err)
	}
}

// 0.4: every settings page saves its own part, also at the same time.
func TestSettingsPartsDoNotOverwriteEachOther(t *testing.T) {
	s, ctx, _ := idSetup(t)
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{MFA: "required"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveTheme(ctx, sysAdmin, &store.Theme{Product: "Budget"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSettings(ctx, sysAdmin, app.GeneralSettings{Calendar: &store.Calendar{Holidays: []string{"2027-01-01"}}}); err != nil {
		t.Fatal(err)
	}
	st, _ := s.S.GetSettings(ctx)
	if st.Security == nil || st.Security.MFA != "required" || st.Theme == nil || st.Theme.Product != "Budget" || len(st.Calendar.Holidays) != 1 {
		t.Fatalf("saving the calendar lost settings: %+v", st)
	}
	var wg sync.WaitGroup
	run := func(fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 8; i++ {
				if err := fn(); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	run(func() error { _, e := s.SaveTheme(ctx, sysAdmin, &store.Theme{Product: "New"}); return e })
	run(func() error {
		_, e := s.SaveSettings(ctx, sysAdmin, app.GeneralSettings{Files: &store.FileSettings{MaxMB: 7}})
		return e
	})
	run(func() error {
		_, e := s.SaveUserAttributes(ctx, sysAdmin, []store.UserAttribute{{Key: "dept"}})
		return e
	})
	wg.Wait()
	st, _ = s.S.GetSettings(ctx)
	if st.Theme.Product != "New" || st.Files == nil || st.Files.MaxMB != 7 || len(st.UserAttributes) != 1 || st.Security.MFA != "required" || len(st.Calendar.Holidays) != 1 {
		t.Fatalf("parts lost: %+v", st)
	}
}

const secretFlow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/><userTask id="t" cm:role="finance" cm:formKey="pay-form"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="t"/><sequenceFlow id="2" sourceRef="t" targetRef="e"/></process></definitions>`

// 0.5, 0.6: whatever way a case leaves the server, the same rules apply.
func TestOneAccessPointForCaseData(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), &flaky{}, []byte("x"))
	if _, err := s.PutForm(ctx, designer, store.Form{Key: "pay-form", Name: "Pay", Schema: map[string]any{"fields": []any{
		map[string]any{"key": "bonus", "label": "Bonus", "type": "number", "hiddenFor": []any{"clerk"}}}}}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"pay", "other"} {
		if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: key, Name: key}); err != nil {
			t.Fatal(err)
		}
		v, _, err := s.CreateDraft(ctx, designer, key, secretFlow, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		m := &app.CaseModel{Data: []store.DataField{{Key: "salary", Label: "Salary", Type: "money", HiddenFor: []string{"clerk"}},
			{Key: "account", Label: "Account", Type: "text", Mask: true}, {Key: "bonus", Label: "Bonus", Type: "money"},
			{Key: "dept", Label: "Department", Type: "text"}}}
		if _, err := s.PutModel(ctx, designer, v.ID, m); err != nil {
			t.Fatal(err)
		}
		if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "t", Role: "finance", FormKey: "pay-form"}}); err != nil {
			t.Fatal(err)
		}
		publish(t, s, ctx, v.ID)
	}
	adm := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	if _, err := s.SaveAccessPolicy(ctx, adm, &store.AccessPolicy{Role: "finance", Entries: []store.AccessEntry{
		{Target: "case:other", Level: "work", Actions: []string{"create"}}, {Target: "case:pay", Level: "work", Actions: []string{"create"}}}}); err != nil {
		t.Fatal(err)
	}
	fin := app.Actor{ID: "fin", Roles: []string{"finance"}}
	if _, err := s.SaveAccessPolicy(ctx, adm, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:pay", Level: "view"}}}); err != nil {
		t.Fatal(err)
	}
	vars := map[string]any{"salary": 90000.0, "account": "1234567890", "bonus": 777.0, "dept": "IT"}
	c, err := s.StartCase(ctx, fin, app.StartInput{ProcessKey: "pay", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := s.StartCase(ctx, fin, app.StartInput{ProcessKey: "other", Title: "Secret", Vars: vars, ParentID: c.ID, RelatedIDs: []string{c.ID}})
	if err != nil {
		t.Fatal(err)
	}
	leaks := func(where string, v any) {
		t.Helper()
		if x := fmt.Sprint(v); strings.Contains(x, "90000") || strings.Contains(x, "777") || strings.Contains(x, "1234567890") || strings.Contains(x, "Secret") {
			t.Fatalf("%s shows hidden data: %s", where, x)
		}
	}
	l, err := s.Cases(ctx, clerk, store.CaseFilter{}, "")
	if err != nil || len(l.Cases) != 1 || l.Cases[0].Instance.Vars["dept"] != "IT" {
		t.Fatalf("list %+v %v", l, err)
	}
	leaks("the case list", l.Cases[0].Instance.Vars)
	parent, kids, related, err := s.LinkedCases(ctx, clerk, c)
	if err != nil || parent != nil || len(kids) != 0 || len(related) != 0 {
		t.Fatalf("linked cases the person may not see: %v %v %v %v", parent, kids, related, err)
	}
	if _, kids, _, _ = s.LinkedCases(ctx, fin, c); len(kids) != 1 {
		t.Fatal("the child is not shown to who may see it")
	}
	page, _ := s.RedactVars(ctx, clerk, c, c.Instance.Vars, "")
	leaks("the case page (field hidden by its form)", page)
	for _, field := range []string{"data.salary", "data.bonus", "data.account"} {
		r, err := s.Query(ctx, clerk, store.Widget{Type: "chart", GroupBy: field, Measures: []store.Measure{{Agg: "count"}, {Agg: "sum", Field: field}}}, app.DashFilter{Process: "pay"})
		if err != nil {
			t.Fatal(err)
		}
		leaks("a dashboard grouped by "+field, r.Rows)
		r, _ = s.Query(ctx, clerk, store.Widget{Type: "work", Where: []store.ViewRule{{Field: "data.salary", Op: "gt", Value: "80000"}}}, app.DashFilter{Process: "pay"})
		if len(r.Rows) != 0 {
			t.Fatalf("filtering by a hidden field tells its value: %v", r.Rows)
		}
	}
	if _, err := s.CaseEvents(ctx, clerk, secret.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("events of a case the person may not see: %v", err)
	}
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: secret.ID})
	if _, _, _, _, err := s.OpenWork(ctx, clerk, ws[0].ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a work item of such a case: %v", err)
	}
	ws, _ = s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	if _, _, can, _, err := s.OpenWork(ctx, clerk, ws[0].ID); err != nil || can {
		t.Fatalf("may see, may not do: %v %v", can, err)
	}
	if _, _, can, _, err := s.OpenWork(ctx, fin, ws[0].ID); err != nil || !can {
		t.Fatalf("may do: %v %v", can, err)
	}
	// 0.6: a parent is no way around the right to open a case type
	if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "other", ParentID: c.ID}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("opened through a parent: %v", err)
	}
	if _, err := s.StartCase(ctx, fin, app.StartInput{ProcessKey: "other", ParentID: "no-such-case"}); err == nil {
		t.Fatal("a parent that does not exist was accepted")
	}
	if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "pay", RelatedIDs: []string{secret.ID}}); err == nil {
		t.Fatal("related to a case the person may not see")
	}
	if err := s.Relate(ctx, clerk, c.ID, secret.ID, true); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("relate: %v", err)
	}
}

// 0.5: files in a hidden field stay hidden.
func TestFilesOfHiddenFields(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), &flaky{}, []byte("x"))
	_, _ = s.CreateProcess(ctx, designer, store.ProcessDef{Key: "pay", Name: "Pay"})
	v, _, err := s.CreateDraft(ctx, designer, "pay", strings.Replace(secretFlow, ` cm:formKey="pay-form"`, "", 1), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutModel(ctx, designer, v.ID, &app.CaseModel{Data: []store.DataField{{Key: "slip", Label: "Slip", Type: "list", HiddenFor: []string{"clerk"}}}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	fin := app.Actor{ID: "fin", Roles: []string{"finance"}}
	f, err := s.UploadFile(ctx, fin, "", "slip.txt", []byte("salary 90000"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.StartCase(ctx, fin, app.StartInput{ProcessKey: "pay", Vars: map[string]any{"slip": map[string]any{"id": f.ID, "name": f.Name, "size": 12.0}}})
	if err != nil {
		t.Fatal(err)
	}
	if fs, _ := s.CaseFiles(ctx, fin, c.ID, false); len(fs) != 1 {
		t.Fatalf("files %v", fs)
	}
	if fs, _ := s.CaseFiles(ctx, clerk, c.ID, false); len(fs) != 0 {
		t.Fatal("the file of a hidden field is listed")
	}
	if _, _, err := s.OpenFile(ctx, clerk, f.ID, c.ID, "download", ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("the file of a hidden field opens: %v", err)
	}
}

// 0.10: cases a test run opens are test cases too.
func TestChildrenOfTestRuns(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	const caller = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="p"><startEvent id="s"/><callActivity id="c" calledElement="callee"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="c"/><sequenceFlow id="2" sourceRef="c" targetRef="e"/></process></definitions>`
	for _, kx := range [][2]string{{"callee", strings.Replace(secretFlow, ` cm:formKey="pay-form"`, "", 1)}, {"caller", caller}} {
		k, x := kx[0], kx[1]
		_, _ = s.CreateProcess(ctx, designer, store.ProcessDef{Key: k, Name: k})
		v, _, err := s.CreateDraft(ctx, designer, k, x, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		publish(t, s, ctx, v.ID)
	}
	for _, test := range []bool{true, false} {
		c, err := s.StartCase(ctx, designer, app.StartInput{ProcessKey: "caller", Test: test})
		if err != nil {
			t.Fatal(err)
		}
		kids, _ := s.S.FindCases(ctx, store.CaseFilter{ParentID: c.ID})
		if len(kids) != 1 || kids[0].Test != test || strings.Contains(kids[0].Number, "TEST") != test {
			t.Fatalf("test run %v opened %+v", test, kids)
		}
		ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: kids[0].ID})
		if len(ws) != 1 || ws[0].Test != test {
			t.Fatalf("work %+v", ws)
		}
	}
}

// 0.8: nothing is cut at 500 without a word.
func TestCaseListsAreComplete(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	err := st.Tx(ctx, func(ctx context.Context) error {
		for i := 0; i < 520; i++ {
			at := base.Add(time.Duration(i/3) * time.Minute) // several at the same moment
			c := &store.Case{ID: fmt.Sprintf("c%04d", i), Number: fmt.Sprintf("N-%04d", i), ProcessKey: "k", VersionID: "v", Status: "running", CreatedBy: "ann", CreatedAt: at, UpdatedAt: at}
			if i < 3 {
				c.ParentID = "old-parent"
			}
			if err := st.PutCase(ctx, c); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if all, _ := st.ListCases(ctx, "k", "", 0); len(all) != 520 {
		t.Fatalf("%d of 520 cases", len(all))
	}
	if kids, _ := st.FindCases(ctx, store.CaseFilter{ParentID: "old-parent"}); len(kids) != 3 {
		t.Fatalf("%d of 3 old children", len(kids))
	}
	seen, before, pages := map[string]bool{}, "", 0
	for {
		l, err := s.Cases(ctx, app.Actor{ID: "ann"}, store.CaseFilter{ProcessKey: "k", Limit: 200}, before)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range l.Cases {
			if seen[c.ID] {
				t.Fatalf("%s twice", c.ID)
			}
			seen[c.ID] = true
		}
		pages++
		if !l.More {
			break
		}
		before = l.Cases[len(l.Cases)-1].ID
	}
	if len(seen) != 520 || pages != 3 {
		t.Fatalf("%d cases on %d pages", len(seen), pages)
	}
}
