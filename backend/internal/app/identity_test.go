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

var sysAdmin = app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}

func idSetup(t *testing.T) (*app.Service, context.Context, *time.Time) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	s.E.Now = s.Now
	for _, o := range []string{"AG1", "AG2"} {
		if _, err := s.SaveOrg(ctx, sysAdmin, &store.Organization{Code: o, Name: "Agency " + o, Active: true}); err != nil {
			t.Fatal(err)
		}
	}
	return s, ctx, &now
}

// Organisations: CSV import, codes, and the "own organisation" access entry.
func TestOrganizationsAndAccess(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	if _, err := s.SaveOrgSettings(ctx, sysAdmin, store.OrgSettings{Types: []string{"Agency", "Unit"}}); err != nil {
		t.Fatal(err)
	}
	csv := "code,name,type,active,effectiveFrom,effectiveTo\nAG1,First agency,Agency,yes,,\nAG2,Second agency,Agency,,2026-01-01,\nOLD,Closed,Unit,no,,2020-12-31\n"
	res, err := s.ImportOrgs(ctx, sysAdmin, strings.NewReader(csv), false)
	if err != nil || res.Created != 3 || len(res.Issues) > 0 {
		t.Fatalf("import %+v %v", res, err)
	}
	if res, _ := s.ImportOrgs(ctx, sysAdmin, strings.NewReader("code,name,type\nAG3,Third,Nope\n"), false); len(res.Issues) != 1 {
		t.Fatalf("unknown type accepted: %+v", res)
	}
	if _, err := s.ImportOrgs(ctx, app.Actor{ID: "x", Roles: []string{"clerk"}}, strings.NewReader(csv), false); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("non-admin imported")
	}
	if os, _ := s.Orgs(ctx, app.Actor{ID: "x"}, ""); len(os) != 2 {
		t.Fatalf("non-admins should see organisations in effect only: %d", len(os))
	}

	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "a1", Active: true, Organization: "AG1", Roles: []string{"external"}})
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "b1", Active: true, Organization: "AG2", Roles: []string{"external"}})
	a1 := app.Actor{ID: "a1", Roles: []string{"external", "clerk"}}
	b1 := app.Actor{ID: "b1", Roles: []string{"external"}}
	staff := app.Actor{ID: "st", Roles: []string{"staff"}}
	for _, p := range []*store.AccessPolicy{
		{Role: "external", Entries: []store.AccessEntry{{Target: "case:ops", Level: "work", OwnOrganization: true, Actions: []string{"create"}}}},
		{Role: "staff", Entries: []store.AccessEntry{{Target: "case:ops", Level: "view"}}},
		{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:ops", Level: "none"}}},
	} {
		if _, err := s.SaveAccessPolicy(ctx, sysAdmin, p); err != nil {
			t.Fatal(err)
		}
	}
	c, err := s.StartCase(ctx, a1, app.StartInput{ProcessKey: "ops", FiscalYear: 2027})
	if err != nil {
		t.Fatal(err)
	}
	if c.Organization != "AG1" {
		t.Fatalf("case organisation %q", c.Organization)
	}
	if w := inbox(t, s, ctx, a1, c.ID); len(w) > 0 {
		if _, err := s.Complete(ctx, a1, w[0].ID, map[string]any{"amount": 1.0}); err != nil {
			t.Fatal(err)
		}
	}
	if !s.Access(ctx, a1, c).Can("work") {
		t.Fatal("own organisation lost access")
	}
	if s.Access(ctx, b1, c).Can("view") {
		t.Fatal("another organisation sees the case")
	}
	if !s.Access(ctx, staff, c).Can("view") {
		t.Fatal("internal staff role lost access")
	}

	// A role limited to its listed case types cannot open others.
	if _, err := s.SaveAccessPolicy(ctx, sysAdmin, &store.AccessPolicy{Role: "outside", OnlyListed: true,
		Entries: []store.AccessEntry{{Target: "case:ops", Level: "work", Actions: []string{"create"}}}}); err != nil {
		t.Fatal(err)
	}
	out := app.Actor{ID: "o1", Roles: []string{"outside"}}
	if !s.TypeAccess(ctx, out, "ops").Can("work") || s.TypeAccess(ctx, out, "other-type").Can("view") {
		t.Fatal("only-listed role access wrong")
	}
	// An org field marked caseOrganization moves the case to that organisation.
	v, _ := s.S.GetVersion(ctx, c.VersionID)
	if v.Model == nil {
		v.Model = &store.CaseModel{}
	}
	v.Model.Data = append(v.Model.Data, store.DataField{Key: "agency", Label: "Agency", Type: "org", CaseOrganization: true})
	if err := s.S.PutVersion(ctx, v); err != nil {
		t.Fatal(err)
	}
	if c, err = s.SetVars(ctx, sysAdmin, c.ID, map[string]any{"agency": "AG2"}, "audit target"); err != nil {
		t.Fatal(err)
	}
	if c.Organization != "AG2" {
		t.Fatalf("case organisation not taken from field: %q", c.Organization)
	}
	if !s.Access(ctx, b1, c).Can("work") || s.Access(ctx, a1, c).Can("work") {
		t.Fatal("access did not follow the case organisation")
	}
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen}})
	for _, w := range ws {
		if w.Assignee == "" && w.Role == "external" {
			if _, err := s.Claim(ctx, a1, w.ID); !errors.Is(err, app.ErrForbidden) {
				t.Fatal("another organisation claimed the task")
			}
			if _, err := s.Claim(ctx, b1, w.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Organisation administrators manage their own organisation's people only.
func TestOrgAdmin(t *testing.T) {
	s, ctx, _ := idSetup(t)
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "oa", Active: true, Organization: "AG1", Roles: []string{"agency-admin"}})
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "u1", Active: true, Organization: "AG1", Roles: []string{"external"}})
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "u2", Active: true, Organization: "AG2", Roles: []string{"external"}})
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "boss", Active: true, Organization: "AG1", Roles: []string{app.RoleAdmin}})
	oa := s.ExpandActor(ctx, app.Actor{ID: "oa", Roles: []string{"agency-admin"}})
	if _, err := s.OrgUsers(ctx, oa); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("role without the right listed people")
	}
	if _, err := s.SaveSystemRoles(ctx, sysAdmin, []string{app.RoleAdmin}, map[string][]string{"admin": {app.RoleAdmin}, "orgadmin": {"agency-admin"}}); err != nil {
		t.Fatal(err)
	}
	oa = s.ExpandActor(ctx, app.Actor{ID: "oa", Roles: []string{"agency-admin"}})
	us, err := s.OrgUsers(ctx, oa)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, u := range us {
		ids = append(ids, u.ID)
	}
	if strings.Join(ids, ",") != "oa,u1" {
		t.Fatalf("org admin sees %v", ids)
	}
	off := false
	if _, err := s.SaveOrgUser(ctx, oa, "u1", app.OrgUserChange{Active: &off}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveOrgUser(ctx, oa, "u2", app.OrgUserChange{Active: &off}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("org admin changed another organisation's person")
	}
	if _, err := s.SaveOrgUser(ctx, oa, "boss", app.OrgUserChange{Active: &off}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("org admin changed a system administrator")
	}
}

// Registration: verify by e-mail, wait for approval, approvers notified,
// then the account can sign in.
func TestRegistrationApproval(t *testing.T) {
	s, ctx, _ := idSetup(t)
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "oa", Active: true, Organization: "AG1", Roles: []string{app.RoleOrgAdmin}})
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "ob", Active: true, Organization: "AG2", Roles: []string{app.RoleOrgAdmin}})
	if _, err := s.SaveSignUpSettings(ctx, sysAdmin, store.SignUp{Open: true, Approval: "approval", RequireOrganization: true,
		UserTypes: []store.UserType{{Key: "officer", Label: "Officer", Roles: []string{"external"}}}}); err != nil {
		t.Fatal(err)
	}
	in := app.RegisterInput{Email: "new@agency.test", Name: "New Person", Password: "long-enough-1", Phone: "0100", Position: "Officer", UserType: "officer", Organization: "ag1"}
	if _, err := s.Register(ctx, app.RegisterInput{Email: "x@y.test", Name: "X", Password: "long-enough-1", UserType: "officer", Organization: "NOPE"}, "https://cm.test"); err == nil {
		t.Fatal("unknown organisation accepted")
	}
	res, err := s.Register(ctx, in, "https://cm.test")
	if err != nil || res.Status != "unverified" {
		t.Fatalf("register %+v %v", res, err)
	}
	if _, err := s.SignIn(ctx, in.Email, in.Password); err == nil {
		t.Fatal("unverified account signed in")
	}
	ms, _ := s.S.ListOutbox(ctx, "email", "", 10)
	var tok string
	for _, m := range ms {
		if m.To == in.Email {
			tok = m.Body[strings.Index(m.Body, "token=")+6:]
		}
	}
	if tok == "" {
		t.Fatal("no verification e-mail")
	}
	st, err := s.VerifyEmail(ctx, tok)
	if err != nil || st != "pending" {
		t.Fatalf("verify %s %v", st, err)
	}
	if _, err := s.VerifyEmail(ctx, tok); err == nil {
		t.Fatal("link used twice")
	}
	if ns, _ := s.S.ListNotifications(ctx, "oa", 10); len(ns) != 1 {
		t.Fatalf("org admin not notified: %d", len(ns))
	}
	if ns, _ := s.S.ListNotifications(ctx, "ob", 10); len(ns) != 0 {
		t.Fatal("other organisation's admin notified")
	}
	ob := app.Actor{ID: "ob", Roles: []string{app.RoleOrgAdmin}}
	if _, err := s.DecideRegistration(ctx, ob, in.Email, true); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("other organisation approved")
	}
	if rs, _ := s.Registrations(ctx, ob, "pending"); len(rs) != 0 {
		t.Fatal("other organisation sees the registration")
	}
	oa := app.Actor{ID: "oa", Roles: []string{app.RoleOrgAdmin}}
	if r, err := s.DecideRegistration(ctx, oa, in.Email, true); err != nil || r.Status != "approved" {
		t.Fatalf("approve %+v %v", r, err)
	}
	r, err := s.SignIn(ctx, in.Email, in.Password)
	if err != nil || r.Token == "" {
		t.Fatalf("approved account cannot sign in: %v", err)
	}
	u, _ := s.S.GetUser(ctx, in.Email)
	if u.Organization != "AG1" || u.Roles[0] != "external" || u.Phone != "0100" {
		t.Fatalf("profile %+v", u)
	}
}

func signInMFA(t *testing.T, s *app.Service, ctx context.Context, email, pw string) *app.MFAChallenge {
	t.Helper()
	r, err := s.SignIn(ctx, email, pw)
	if err != nil || r.MFA == nil || r.Token != "" {
		t.Fatalf("expected a challenge: %+v %v", r, err)
	}
	return r.MFA
}

// TOTP: enrolment, the drift window, no replay, recovery codes, lock-out,
// admin reset, and the sign-in log.
func TestTOTP(t *testing.T) {
	s, ctx, now := idSetup(t)
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{MFA: "optional"}); err != nil {
		t.Fatal(err)
	}
	// RFC 6238 test vector (SHA-1, T=59 -> 94287082, last 6 digits)
	if c := app.HOTP([]byte("12345678901234567890"), 1); c != "287082" {
		t.Fatalf("rfc vector %s", c)
	}
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "ann@x.test", Email: "ann@x.test", Active: true})
	if err := s.SetUserPassword(ctx, sysAdmin, "ann@x.test", "first-pass-1", false); err != nil {
		t.Fatal(err)
	}
	ann := app.Actor{ID: "ann@x.test"}
	en, err := s.StartTOTP(ctx, ann, "Cases")
	if err != nil || !strings.HasPrefix(en.URI, "otpauth://totp/Cases:ann@x.test?") {
		t.Fatalf("start %+v %v", en, err)
	}
	if _, err := s.ConfirmTOTP(ctx, ann, "000000"); err == nil {
		t.Fatal("wrong code confirmed")
	}
	codes, err := s.ConfirmTOTP(ctx, ann, app.TOTPCode(en.Secret, *now))
	if err != nil || len(codes) != 8 {
		t.Fatalf("confirm %v %v", codes, err)
	}
	*now = now.Add(2 * time.Minute)
	ch := signInMFA(t, s, ctx, "ann@x.test", "first-pass-1")
	// a code from the previous step is accepted (clock drift), two steps back is not
	if _, err := s.SignInMFA(ctx, ch.Ticket, "totp", app.TOTPCode(en.Secret, now.Add(-61*time.Second))); err == nil {
		t.Fatal("code outside the window accepted")
	}
	prev := app.TOTPCode(en.Secret, now.Add(-30*time.Second))
	r, err := s.SignInMFA(ctx, ch.Ticket, "totp", prev)
	if err != nil || r.Token == "" {
		t.Fatalf("code inside the window refused: %v", err)
	}
	if _, err := s.SignInMFA(ctx, ch.Ticket, "totp", prev); err == nil {
		t.Fatal("code replayed")
	}
	// recovery codes work once
	ch = signInMFA(t, s, ctx, "ann@x.test", "first-pass-1")
	if r, err := s.SignInMFA(ctx, ch.Ticket, "recovery", strings.ToUpper(codes[0])); err != nil || r.Token == "" {
		t.Fatalf("recovery %v", err)
	}
	if _, err := s.SignInMFA(ctx, ch.Ticket, "recovery", codes[0]); err == nil {
		t.Fatal("recovery code reused")
	}
	if st, _ := s.MFAStatus(ctx, ann); st.RecoveryLeft != 7 {
		t.Fatalf("recovery left %d", st.RecoveryLeft)
	}
	// wrong codes count towards the lock-out
	ch = signInMFA(t, s, ctx, "ann@x.test", "first-pass-1")
	for i := 0; i < 4; i++ {
		if _, err := s.SignInMFA(ctx, ch.Ticket, "totp", "111111"); !errors.Is(err, app.ErrBadLogin) {
			t.Fatalf("bad code %d: %v", i, err)
		}
	}
	_, err = s.SignIn(ctx, "ann@x.test", "wrong") // fifth failure
	if _, err := s.SignIn(ctx, "ann@x.test", "first-pass-1"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("not locked after mixed failures: %v", err)
	}
	if _, err := s.SignInMFA(ctx, ch.Ticket, "totp", app.TOTPCode(en.Secret, *now)); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("second step while locked: %v", err)
	}
	*now = now.Add(16 * time.Minute)
	// an administrator resets the second factor (audited)
	if err := s.ResetMFA(ctx, ann, "ann@x.test"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("person reset through the admin route")
	}
	if err := s.ResetMFA(ctx, sysAdmin, "ann@x.test"); err != nil {
		t.Fatal(err)
	}
	if r, err := s.SignIn(ctx, "ann@x.test", "first-pass-1"); err != nil || r.Token == "" {
		t.Fatalf("after reset %+v %v", r, err)
	}
	if as, _ := s.S.ListAudit(ctx, "ann@x.test", 20); !hasAudit(as, "mfa.reset") {
		t.Fatal("reset not audited")
	}
	log, err := s.SignIns(ctx, sysAdmin, store.SignInFilter{Email: "ann@"})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range log {
		seen[e.Result]++
	}
	if seen["success"] < 3 || seen["mfa_failed"] != 7 || seen["locked"] < 2 || seen["mfa_required"] < 3 {
		t.Fatalf("sign-in log %v", seen)
	}
	if _, err := s.SignIns(ctx, ann, store.SignInFilter{}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("non-admin read the sign-in log")
	}
}

func hasAudit(as []*store.Audit, action string) bool {
	for _, a := range as {
		if a.Action == action {
			return true
		}
	}
	return false
}

// MFA required for a role: the session is limited to the set-up; e-mail
// codes as the second option.
func TestMFARequiredAndEmailCode(t *testing.T) {
	s, ctx, now := idSetup(t)
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{MFA: "required", MFARoles: []string{"finance"}, EmailCode: true}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"f@x.test", "p@x.test"} {
		role := "finance"
		if u == "p@x.test" {
			role = "plain"
		}
		_ = s.S.PutUser(ctx, &store.UserProfile{ID: u, Email: u, Active: true, Roles: []string{role}})
		_ = s.SetUserPassword(ctx, sysAdmin, u, "first-pass-1", false)
	}
	r, _ := s.SignIn(ctx, "p@x.test", "first-pass-1")
	if r.MFASetup {
		t.Fatal("role outside the list must set up a second factor")
	}
	r, _ = s.SignIn(ctx, "f@x.test", "first-pass-1")
	if !r.MFASetup {
		t.Fatal("required role not sent to the set-up")
	}
	if _, st, err := s.VerifySession(ctx, r.Token); err != nil || !st.MFASetup {
		t.Fatalf("token state %+v %v", st, err)
	}
	f := app.Actor{ID: "f@x.test", Roles: []string{"finance"}}
	if _, err := s.SetEmailCode(ctx, f, true); err != nil {
		t.Fatal(err)
	}
	r, _ = s.SignIn(ctx, "f@x.test", "first-pass-1")
	if r.MFA == nil || !r.MFA.Sent || r.MFA.Methods[0] != "email" {
		t.Fatalf("e-mail code challenge %+v", r.MFA)
	}
	ms, _ := s.S.ListOutbox(ctx, "email", "", 10)
	code := ""
	for _, m := range ms {
		if m.To == "f@x.test" && strings.Contains(m.Body, "sign-in code is ") {
			code = m.Body[strings.Index(m.Body, "code is ")+8:][:6]
		}
	}
	*now = now.Add(time.Minute)
	if r, err := s.SignInMFA(ctx, r.MFA.Ticket, "email", code); err != nil || r.Token == "" || r.MFASetup {
		t.Fatalf("e-mail code %+v %v", r, err)
	}
}

// Password policy: length, classes, history, expiry; sessions: idle timeout.
func TestPasswordPolicyAndSessions(t *testing.T) {
	s, ctx, now := idSetup(t)
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{IdleMinutes: 10, SessionHours: 2,
		Password: store.PasswordPolicy{MinLength: 10, Classes: 3, History: 2, ExpiryDays: 30}}); err != nil {
		t.Fatal(err)
	}
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "p@x.test", Email: "p@x.test", Active: true})
	for _, bad := range []string{"Short1!", "alllowercase12"} {
		if err := s.SetUserPassword(ctx, sysAdmin, "p@x.test", bad, false); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if err := s.SetUserPassword(ctx, sysAdmin, "p@x.test", "Good-pass-01", false); err != nil {
		t.Fatal(err)
	}
	me := app.Actor{ID: "p@x.test"}
	if _, err := s.ChangePassword(ctx, me, "Good-pass-01", "Good-pass-02"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChangePassword(ctx, me, "Good-pass-02", "Good-pass-01"); err == nil {
		t.Fatal("password from the history reused")
	}
	r, err := s.SignIn(ctx, "p@x.test", "Good-pass-02")
	if err != nil || r.MustChange {
		t.Fatalf("sign-in %+v %v", r, err)
	}
	*now = now.Add(9 * time.Minute)
	if _, _, err := s.VerifySession(ctx, r.Token); err != nil {
		t.Fatal("active session refused")
	}
	*now = now.Add(11 * time.Minute)
	if _, _, err := s.VerifySession(ctx, r.Token); err == nil {
		t.Fatal("idle session accepted")
	}
	r, _ = s.SignIn(ctx, "p@x.test", "Good-pass-02")
	s.SignOut(ctx, r.Token, app.ClientInfo{IP: "10.0.0.1"})
	if _, _, err := s.VerifySession(ctx, r.Token); err == nil {
		t.Fatal("signed-out session accepted")
	}
	*now = now.Add(31 * 24 * time.Hour)
	if r, _ := s.SignIn(ctx, "p@x.test", "Good-pass-02"); !r.MustChange {
		t.Fatal("expired password not flagged")
	}
	if app.ClientIP("10.0.0.5:1234", "203.0.113.9, 10.0.0.7", []string{"10.0.0.0/8"}) != "203.0.113.9" {
		t.Fatal("trusted proxy chain")
	}
	if app.ClientIP("198.51.100.1:1234", "203.0.113.9", []string{"10.0.0.0/8"}) != "198.51.100.1" {
		t.Fatal("untrusted X-Forwarded-For believed")
	}
}
