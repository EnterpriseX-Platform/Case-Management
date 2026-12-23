package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func ptr[T any](v T) *T { return &v }

func person(id, org string, roles ...string) *store.UserProfile {
	return &store.UserProfile{ID: id, Name: "Name of " + id, Email: id, Organization: org, Roles: roles, Active: true, LastSeen: time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC)}
}

func mailOn(t *testing.T) {
	t.Setenv("PUBLIC_WEB_URL", "https://cases.example.test")
	was := app.MailReady
	app.MailReady = func() bool { return true }
	t.Cleanup(func() { app.MailReady = was })
}

func put(t *testing.T, s *app.Service, ctx context.Context, us ...*store.UserProfile) {
	t.Helper()
	for _, u := range us {
		if err := s.S.PutUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFindPeople(t *testing.T) {
	s, ctx, _ := idSetup(t)
	if _, err := s.SaveOrg(ctx, sysAdmin, org("SUB", "AG1")); err != nil {
		t.Fatal(err)
	}
	never, ends, off := person("never@x.test", "AG1", "clerk"), person("ends@x.test", "SUB", "clerk"), person("off@x.test", "AG2", "boss")
	never.LastSeen, ends.Until, off.Active = time.Time{}, "2026-11-20", false
	past := person("past@x.test", "")
	past.Until = "2026-10-31"
	put(t, s, ctx, person("adm", "AG1", app.RoleAdmin), never, ends, off, past)
	_ = s.S.PutWork(ctx, &store.Work{WorkItem: engine.WorkItem{ID: "w1", Assignee: "off@x.test"}, CaseID: "c1", Status: store.WorkClaimed})
	find := func(f app.PeopleFilter) (ids []string) {
		t.Helper()
		l, err := s.PeoplePage(ctx, sysAdmin, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range l.Items {
			ids = append(ids, strings.TrimSuffix(p.ID, "@x.test"))
		}
		slices.Sort(ids)
		return ids
	}
	for want, f := range map[string]app.PeopleFilter{
		"never":                   {Q: "name NEVER"},
		"ends never":              {Role: "clerk"},
		"past":                    {Org: "-"},
		"adm never":               {Org: "ag1"},
		"adm ends never":          {Org: "AG1", Below: true},
		"off":                     {State: "off"},
		"ends":                    {Need: "endsSoon"},
		"ends never off":          {Need: "any"},
		"adm ends never off past": {},
	} {
		if got := strings.Join(find(f), " "); got != want {
			t.Errorf("%+v: %q, want %q", f, got, want)
		}
	}
	l, _ := s.PeoplePage(ctx, sysAdmin, app.PeopleFilter{Page: 2, Size: 2})
	if l.Total != 5 || len(l.Items) != 2 {
		t.Errorf("a page: %d of %d", len(l.Items), l.Total)
	}
	if _, err := s.PeoplePage(ctx, app.Actor{ID: "sup", Roles: []string{app.RoleSupervisor}}, app.PeopleFilter{}); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("a supervisor administers people: %v", err)
	}
}

// Whatever the way, somebody stays who can administer.
func TestLastAdministratorStays(t *testing.T) {
	s, ctx, _ := idSetup(t)
	put(t, s, ctx, person("a1", "AG1", app.RoleAdmin), person("a2", "AG1", app.RoleAdmin), person("bob", "AG1", "clerk"))
	if n, err := s.ChangePeople(ctx, sysAdmin, app.ManyChange{IDs: []string{"a2", "bob"}, Active: ptr(false)}); err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	a1, _ := s.S.GetUser(ctx, "a1")
	whole := *a1
	whole.Active = false
	ways := map[string]func() error{
		"off": func() error {
			_, err := s.ChangePerson(ctx, sysAdmin, "a1", app.PersonChange{Active: ptr(false)})
			return err
		},
		"an end": func() error {
			_, err := s.ChangePerson(ctx, sysAdmin, "a1", app.PersonChange{Until: ptr("2030-01-01")})
			return err
		},
		"whole": func() error { _, err := s.SaveProfile(ctx, sysAdmin, &whole); return err },
		"many": func() error {
			_, err := s.ChangePeople(ctx, sysAdmin, app.ManyChange{All: &app.PeopleFilter{}, Active: ptr(false)})
			return err
		},
		"an org one": func() error {
			_, err := s.SaveOrgUser(ctx, sysAdmin, "a1", app.OrgUserChange{Active: ptr(false)})
			return err
		},
	}
	for name, way := range ways {
		if err := way(); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "nobody who can administer") {
			t.Errorf("%s: %v", name, err)
		}
	}
	table := [][]string{{"username", "active"}, {"a1", "no"}, {"bob", "yes"}}
	job := app.ImportJob{Target: "users", Key: "id", Columns: []app.ImportColumn{{Field: "id", From: "username"}, {Field: "active", From: "active"}}}
	c, err := s.CheckImport(ctx, sysAdmin, job, table)
	if err != nil || c.Counts["refused"] != 1 || c.Counts["update"] != 1 {
		t.Errorf("import: %+v %v", c, err)
	}
	if v, err := s.Person(ctx, sysAdmin, "a1"); err != nil || !v.LastAdmin {
		t.Errorf("%+v %v", v, err)
	}
	// with a second one it goes
	if _, err := s.ChangePerson(ctx, sysAdmin, "a2", app.PersonChange{Active: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if err := ways["off"](); err != nil {
		t.Fatal(err)
	}
}

func TestAccountEnds(t *testing.T) {
	s, ctx, now := idSetup(t)
	put(t, s, ctx, person("adm", "", app.RoleAdmin), person("ann@x.test", "AG1", "clerk"))
	if err := s.SetUserPassword(ctx, sysAdmin, "ann@x.test", "first-pass-1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChangePerson(ctx, sysAdmin, "ann@x.test", app.PersonChange{Until: ptr("31/12/2026")}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a wrong date: %v", err)
	}
	if _, err := s.ChangePerson(ctx, sysAdmin, "ann@x.test", app.PersonChange{Until: ptr("2026-11-02")}); err != nil {
		t.Fatal(err)
	}
	// who saves a whole profile without knowing of the end leaves it
	u, _ := s.S.GetUser(ctx, "ann@x.test")
	u.Until = ""
	if x, err := s.SaveProfile(ctx, sysAdmin, u); err != nil || x.Until != "2026-11-02" {
		t.Fatalf("%+v %v", x, err)
	}
	r, err := s.SignIn(ctx, "ann@x.test", "first-pass-1")
	if err != nil {
		t.Fatal(err)
	}
	*now = time.Date(2026, 11, 3, 12, 0, 0, 0, time.Local)
	if _, err := s.SignIn(ctx, "ann@x.test", "first-pass-1"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("signed in after the last day: %v", err)
	}
	if _, _, err := s.VerifyToken(ctx, r.Token); err == nil {
		t.Fatal("the session went on after the last day")
	}
	if s.MayEnter(ctx, "ann@x.test") || !s.MayEnter(ctx, "somebody new") {
		t.Fatal("who may enter")
	}
}

// Putting a person right never opens their account to another address.
func TestChangePersonKeepsSignIn(t *testing.T) {
	s, ctx, _ := idSetup(t)
	s.BuiltIn = true
	mailOn(t)
	put(t, s, ctx, person("adm", "", app.RoleAdmin), person("ann@x.test", "AG1", "clerk"))
	if err := s.SetUserPassword(ctx, sysAdmin, "ann@x.test", "first-pass-1", false); err != nil {
		t.Fatal(err)
	}
	u, err := s.ChangePerson(ctx, sysAdmin, "ann@x.test", app.PersonChange{Name: ptr("Ann"), Email: ptr("Other@x.test"), Phone: ptr("02"), Roles: ptr([]string{"clerk", "boss"})})
	if err != nil || u.Email != "other@x.test" || u.Name != "Ann" || u.Organization != "AG1" || len(u.Roles) != 2 {
		t.Fatalf("%+v %v", u, err)
	}
	if err := s.InvitePerson(ctx, sysAdmin, "ann@x.test"); err != nil {
		t.Fatal(err)
	}
	ms, _ := s.S.ListOutbox(ctx, "email", "", 10)
	if len(ms) != 1 || ms[0].To != "ann@x.test" {
		t.Fatalf("the link went to %+v", ms)
	}
	link := ms[0].Body[strings.Index(ms[0].Body, "#")+1:]
	if err := s.ResetPassword(ctx, link, "second-pass-2", app.ClientInfo{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignIn(ctx, "other@x.test", "second-pass-2"); err == nil {
		t.Fatal("the address of the messages signs in")
	}
	for _, by := range []app.Actor{{ID: "sup", Roles: []string{app.RoleSupervisor}}, {ID: "ann@x.test"}} {
		if _, err := s.ChangePerson(ctx, by, "ann@x.test", app.PersonChange{Name: ptr("X")}); !errors.Is(err, app.ErrForbidden) {
			t.Errorf("%s changes people: %v", by.ID, err)
		}
	}
	if _, err := s.ChangePerson(ctx, sysAdmin, "ann@x.test", app.PersonChange{Roles: ptr([]string{app.RoleAdmin})}); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("a reserved role was given: %v", err)
	}
}

func TestImportUsers(t *testing.T) {
	s, ctx, _ := idSetup(t)
	s.BuiltIn = true
	mailOn(t)
	ann := person("ann@x.test", "AG1", "clerk", app.RoleAdmin)
	ann.Email, ann.EmailSelf = "boss@x.test", true // chosen by herself
	put(t, s, ctx, person("adm", "", app.RoleAdmin), ann, person("bob@x.test", "AG2", "boss"))
	table := [][]string{{"อีเมล", "ชื่อ-นามสกุล", "หน่วยงาน", "บทบาท", "วันสุดท้ายของบัญชี"},
		{"ANN@x.test", "Ann A", "Agency AG2", "boss", ""},
		{"new@x.test", "New", "AG1", "clerk; boss", "30/9/2570"},
		{"boss@x.test", "The boss", "AG1", "boss", ""}, // a new person, not Ann
		{"wrong", "No address", "AG1", "clerk", ""},
		{"r@x.test", "Unknown role", "AG1", "king", ""},
		{"r2@x.test", "Reserved", "AG1", app.RoleAdmin, ""},
	}
	in, err := s.ReadImport(ctx, sysAdmin, "users", table)
	if err != nil {
		t.Fatal(err)
	}
	job := app.ImportJob{Target: "users", Columns: in.Suggest, Key: in.Key, Invite: true}
	run, err := s.RunImport(ctx, sysAdmin, job, "people.xlsx", table)
	if err != nil || run.Counts["add"] != 2 || run.Counts["update"] != 1 || run.Counts["refused"] != 3 {
		t.Fatalf("%+v %v", run, err)
	}
	a, _ := s.S.GetUser(ctx, "ann@x.test")
	if a.Name != "Ann A" || a.Organization != "AG2" || !slices.Equal(a.Roles, []string{app.RoleAdmin, "boss"}) || a.Email != "boss@x.test" {
		t.Fatalf("ann %+v", a)
	}
	n, _ := s.S.GetUser(ctx, "new@x.test")
	if n.Until != "2027-09-30" || len(n.Roles) != 2 || !n.Active {
		t.Fatalf("new %+v", n)
	}
	if ms, _ := s.S.ListOutbox(ctx, "email", "", 10); len(ms) != 2 {
		t.Fatalf("%d links sent", len(ms))
	}
	f, err := s.ImportTable(ctx, sysAdmin, "users", "en", false)
	if err != nil {
		t.Fatal(err)
	}
	table = sheet(t, f)
	in, _ = s.ReadImport(ctx, sysAdmin, "users", table)
	if c, err := s.CheckImport(ctx, sysAdmin, app.ImportJob{Target: "users", Columns: in.Suggest, Key: in.Key}, table); err != nil || c.Counts["same"] != c.Rows {
		t.Fatalf("out and in again: %+v %v", c, err)
	}
	if _, err := s.ImportTable(ctx, app.Actor{ID: "sup", Roles: []string{app.RoleSupervisor}}, "users", "en", false); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a supervisor exports everybody: %v", err)
	}
}

func TestDecideSignUp(t *testing.T) {
	s, ctx, _ := idSetup(t)
	put(t, s, ctx, person("oa", "AG1", app.RoleOrgAdmin))
	if _, err := s.SaveSignUpSettings(ctx, sysAdmin, store.SignUp{Open: true, Approval: "approval", UserTypes: []store.UserType{{Key: "officer", Label: "Officer", Roles: []string{"external"}}, {Key: "head", Label: "Head", Roles: []string{"head"}}}}); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"a@x.test", "b@x.test"} {
		if _, err := s.Register(ctx, app.RegisterInput{Email: e, Name: "N", Password: "long-enough-1", UserType: "officer", Organization: "AG1"}, "https://cm.test"); err != nil {
			t.Fatal(err)
		}
		r, _ := s.S.GetRegistration(ctx, e)
		r.Status = "pending"
		_ = s.S.PutRegistration(ctx, r)
	}
	oa := app.Actor{ID: "oa", Roles: []string{app.RoleOrgAdmin}}
	if _, err := s.DecideSignUp(ctx, oa, "a@x.test", true, app.SignUpDecision{Roles: ptr([]string{"boss"})}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("an organisation administrator gives any role: %v", err)
	}
	if _, err := s.DecideSignUp(ctx, sysAdmin, "a@x.test", true, app.SignUpDecision{Roles: ptr([]string{app.RoleAdmin})}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a reserved role was given: %v", err)
	}
	if _, err := s.DecideSignUp(ctx, sysAdmin, "a@x.test", true, app.SignUpDecision{UserType: ptr("head"), Organization: ptr("ag2"), Until: ptr("2027-09-30")}); err != nil {
		t.Fatal(err)
	}
	u, _ := s.S.GetUser(ctx, "a@x.test")
	if !u.Active || u.Organization != "AG2" || u.Until != "2027-09-30" || !slices.Equal(u.Roles, []string{"head"}) {
		t.Fatalf("%+v", u)
	}
	if _, err := s.DecideSignUp(ctx, oa, "b@x.test", false, app.SignUpDecision{}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("refused without a reason: %v", err)
	}
	if _, err := s.DecideSignUp(ctx, oa, "b@x.test", false, app.SignUpDecision{Reason: "Not one of ours"}); err != nil {
		t.Fatal(err)
	}
	ms, _ := s.S.ListOutbox(ctx, "email", "", 20)
	if !slices.ContainsFunc(ms, func(m *store.OutboxMsg) bool {
		return m.To == "b@x.test" && strings.Contains(m.Body, "Not one of ours")
	}) {
		t.Fatal("the person is not told the reason")
	}
}

func TestPersonAccess(t *testing.T) {
	r := twoApps(t)
	r.as("adm", app.RoleAdmin)
	amy := r.as("amy", "a-staff", "clerk")
	line := func(id, kind, name string) *app.AccessLine {
		t.Helper()
		x, err := r.s.PersonAccess(r.ctx, sysAdmin, id)
		if err != nil {
			t.Fatal(err)
		}
		if i := slices.IndexFunc(x.Lines, func(l app.AccessLine) bool { return l.Kind == kind && l.Name == name }); i >= 0 {
			return &x.Lines[i]
		}
		return nil
	}
	if l := line("amy", "app", "alpha"); l == nil || l.Why[0] != (app.Because{By: "role", What: "a-staff"}) {
		t.Fatalf("alpha: %+v", l)
	}
	if l := line("amy", "app", "beta"); l != nil {
		t.Fatalf("beta: %+v", l)
	}
	x, _ := r.s.PersonAccess(r.ctx, sysAdmin, "amy")
	in := slices.IndexFunc(x.Lines, func(l app.AccessLine) bool { return l.Kind == "cases" && l.App == "alpha" })
	if in < 0 || !x.Lines[in].Opens || x.Lines[in].Reach != "all" || x.Lines[in].Can != "work" || !slices.Equal(x.Apps, []string{"beta"}) {
		t.Fatalf("%+v", x)
	}
	if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:intake", Level: "view", OwnOrganization: true, AndBelow: true}}}); err != nil {
		t.Fatal(err)
	}
	x, _ = r.s.PersonAccess(r.ctx, sysAdmin, "amy")
	out := slices.IndexFunc(x.Lines, func(l app.AccessLine) bool { return l.Kind == "cases" && l.App == "" })
	if out < 0 || x.Lines[out].Can != "view" || x.Lines[out].Reach != "below" || x.Lines[out].Why[0].What != "clerk" {
		t.Fatalf("outside apps: %+v", x)
	}
	if x, _ := r.s.PersonAccess(r.ctx, sysAdmin, "adm"); !x.All || x.Lines[0].Name != "Administrator" {
		t.Fatalf("an administrator: %+v", x)
	}
	if _, err := r.s.PersonAccess(r.ctx, amy, "adm"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("anybody asks: %v", err)
	}
}
