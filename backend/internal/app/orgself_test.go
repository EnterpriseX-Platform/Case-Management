package app_test

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A unit that people chose themselves is marked until somebody decides on it.
func TestOwnUnit(t *testing.T) {
	s, ctx, _ := idSetup(t)
	put(t, s, ctx, person("oa", "AG1", app.RoleOrgAdmin), person("adm", "", app.RoleAdmin))
	sign := func(approval, email, unit string) *store.UserProfile {
		t.Helper()
		if _, err := s.SaveSignUpSettings(ctx, sysAdmin, store.SignUp{Open: true, Approval: approval, UserTypes: []store.UserType{{Key: "officer", Label: "Officer", Roles: []string{"external"}}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Register(ctx, app.RegisterInput{Email: email, Name: "N", Password: "long-enough-1", UserType: "officer", Organization: unit}, "https://cm.test"); err != nil {
			t.Fatal(err)
		}
		u, err := s.S.GetUser(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	is := func(what, id string, self bool) {
		t.Helper()
		if u, err := s.S.GetUser(ctx, id); err != nil || u.OrgSelf != self || u.Organization != "AG1" {
			t.Errorf("%s: %+v %v", what, u, err)
		}
	}
	verify := func(email, status string) {
		t.Helper()
		ms, _ := s.S.ListOutbox(ctx, "email", "", 50)
		for _, m := range ms {
			if _, tok, ok := strings.Cut(m.Body, "token="); ok && m.To == email {
				if st, err := s.VerifyEmail(ctx, tok); err != nil || st != status {
					t.Fatalf("%s: %s %v", email, st, err)
				}
				return
			}
		}
		t.Fatal("no message to " + email)
	}

	sign("", "now@x.test", "AG1")
	is("an account at once", "now@x.test", true)
	if u := sign("", "none@x.test", ""); u.OrgSelf {
		t.Errorf("no unit was chosen: %+v", u)
	}
	sign("auto", "auto@x.test", "AG1")
	verify("auto@x.test", "approved")
	is("approved by nobody", "auto@x.test", true)
	for email, by := range map[string]app.Actor{"plain@x.test": sysAdmin, "unit@x.test": {ID: "oa", Roles: []string{app.RoleOrgAdmin}}} {
		sign("approval", email, "AG1")
		verify(email, "pending")
		is("before the approval", email, true)
		if _, err := s.DecideSignUp(ctx, by, email, true, app.SignUpDecision{}); err != nil {
			t.Fatal(err)
		}
		is("approved by "+by.ID, email, false)
	}

	// a whole profile, or something else about the person, confirms nothing
	u, _ := s.S.GetUser(ctx, "now@x.test")
	u.Phone, u.OrgSelf = "0100", false
	if _, err := s.SaveProfile(ctx, sysAdmin, u); err != nil {
		t.Fatal(err)
	}
	is("a whole profile", "now@x.test", true)
	if _, err := s.ChangePerson(ctx, sysAdmin, "now@x.test", app.PersonChange{Phone: ptr("0200")}); err != nil {
		t.Fatal(err)
	}
	is("a telephone number", "now@x.test", true)
	file := func(table ...[]string) {
		t.Helper()
		in, err := s.ReadImport(ctx, sysAdmin, "users", table)
		if err != nil {
			t.Fatal(err)
		}
		if run, err := s.RunImport(ctx, sysAdmin, app.ImportJob{Target: "users", Columns: in.Suggest, Key: in.Key}, "people.xlsx", table); err != nil || run.Counts["update"] != 1 {
			t.Fatalf("%+v %v", run, err)
		}
	}
	file([]string{"อีเมล", "ชื่อ-นามสกุล", "โทรศัพท์"}, []string{"now@x.test", "N", "0300"})
	is("a file with telephone numbers", "now@x.test", true)
	file([]string{"อีเมล", "ชื่อ-นามสกุล", "หน่วยงาน"}, []string{"now@x.test", "N", "AG1"})
	is("a file with the unit", "now@x.test", false)

	if _, err := s.ChangePerson(ctx, sysAdmin, "auto@x.test", app.PersonChange{Organization: ptr("AG1")}); err != nil {
		t.Fatal(err)
	}
	is("the same unit from an administrator", "auto@x.test", false)
	as, _ := s.S.ListAudit(ctx, "auto@x.test", 50)
	said := false
	for _, a := range as {
		said = said || a.Action == "user.update" && a.Data["orgSelf"] == false
	}
	if !said {
		t.Error("the trail does not say who confirmed the unit")
	}
	sign("", "many@x.test", "AG1")
	if n, err := s.ChangePeople(ctx, sysAdmin, app.ManyChange{IDs: []string{"many@x.test"}, Organization: ptr("AG1")}); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	is("many at once", "many@x.test", false)

	sign("", "moved@x.test", "AG2")
	u, _ = s.S.GetUser(ctx, "moved@x.test")
	if u.Organization = "AG1"; !u.OrgSelf {
		t.Fatalf("%+v", u)
	}
	if _, err := s.SaveProfile(ctx, sysAdmin, u); err != nil {
		t.Fatal(err)
	}
	is("another unit in a whole profile", "moved@x.test", false)
}
