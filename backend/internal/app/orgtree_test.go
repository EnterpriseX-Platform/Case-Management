package app_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func sheet(t *testing.T, f *app.File) [][]string {
	t.Helper()
	x, err := excelize.OpenReader(bytes.NewReader(f.Data))
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	rows, err := x.GetRows(x.GetSheetName(0))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func org(code, parent string) *store.Organization {
	return &store.Organization{Code: code, Name: "Org " + code, Active: true, Parent: parent}
}

func TestOrgTree(t *testing.T) {
	s, ctx, _ := idSetup(t)
	if _, err := s.SaveOrgSettings(ctx, sysAdmin, store.OrgSettings{Attributes: []store.UserAttribute{{Key: "region", Label: "Region", Options: []string{"North", "South"}}}}); err != nil {
		t.Fatal(err)
	}
	for _, o := range []*store.Organization{org("MIN", ""), org("DEP", "MIN"), org("DIV", "dep")} {
		if _, err := s.SaveOrg(ctx, sysAdmin, o); err != nil {
			t.Fatal(err)
		}
	}
	bad := []*store.Organization{org("MIN", "DIV"), org("MIN", "MIN"), org("NEW", "NOWHERE"), org("DEP", "MIN"), org("DEP", "MIN")}
	bad[3].Attrs = map[string]string{"region": "East"}
	bad[4].Attrs = map[string]string{"other": "x"}
	for i, o := range bad {
		if _, err := s.SaveOrg(ctx, sysAdmin, o); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("bad organisation %d was saved: %v", i, err)
		}
	}
	if err := s.DeleteOrg(ctx, sysAdmin, "DEP"); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("an organisation with others below it was deleted: %v", err)
	}
	ok := org("DEP", "MIN")
	ok.Attrs = map[string]string{"region": "North"}
	if _, err := s.SaveOrg(ctx, sysAdmin, ok); err != nil {
		t.Fatal(err)
	}
	os, _ := s.Orgs(ctx, app.Actor{ID: "x"}, "DEP")
	if len(os) != 1 || os[0].Attrs != nil {
		t.Errorf("the facts are shown to everybody: %+v", os)
	}
}

// Rows are checked together: parents further down, loops, words and dates.
func TestImportOrganisations(t *testing.T) {
	s, ctx, _ := idSetup(t)
	if _, err := s.SaveOrgSettings(ctx, sysAdmin, store.OrgSettings{Types: []string{"Agency"}, Attributes: []store.UserAttribute{{Key: "region", Label: "Region"}}}); err != nil {
		t.Fatal(err)
	}
	table := [][]string{{"รหัสหน่วยงาน", "ชื่อ", "ประเภท", "สังกัด (รหัส)", "Region", "มีผลตั้งแต่"},
		{"D1", "กรมหนึ่ง", "agency", "M1", "เหนือ", "1 ต.ค. 2569"},
		{},
		{"M1", "กระทรวง", "Agency", "", "", "29/2/2567"},
		{"L1", "loop", "", "L2", "", ""},
		{"L2", "loop", "", "L1", "", ""},
		{"L3", "child of a refused one", "", "L2", "", ""},
		{"D1", "again", "", "", "", ""},
		{"X1", "word", "Ministry", "", "", ""},
		{"X2", "date", "", "", "", "31/2/2570"},
		{"ag1", "Agency AG1", "", "", "", ""},
		{"X3", "", "", "", "", ""},
	}
	if _, err := s.ReadImport(ctx, app.Actor{ID: "d", Roles: []string{app.RoleDesigner}}, "orgs", table); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a designer imports organisations: %v", err)
	}
	in, err := s.ReadImport(ctx, sysAdmin, "orgs", table)
	if err != nil || in.Key != "code" || in.Rows != 10 {
		t.Fatalf("%+v %v", in, err)
	}
	from := map[string]app.ImportColumn{}
	for _, c := range in.Suggest {
		from[c.Field] = c
	}
	if from["code"].From != "รหัสหน่วยงาน" || from["parent"].From != "สังกัด (รหัส)" || !slices.Contains(from["effectiveFrom"].Do, "buddhist") || from["active"].From != "" {
		t.Fatalf("suggested %+v", in.Suggest)
	}
	job := app.ImportJob{Target: "orgs", Columns: in.Suggest, Key: "code"}
	c, err := s.CheckImport(ctx, sysAdmin, job, table)
	if err != nil {
		t.Fatal(err)
	}
	does := map[int]string{}
	for _, r := range c.List {
		does[r.Line] = r.Does
	}
	want := map[int]string{2: "add", 4: "add", 5: "refused", 6: "refused", 7: "refused", 8: "refused", 9: "refused", 10: "refused", 11: "same", 12: "refused"}
	for l, w := range want {
		if does[l] != w {
			t.Errorf("line %d %s, want %s", l, does[l], w)
		}
	}
	if !slices.Equal(c.Unknown["type"], []string{"Ministry"}) {
		t.Errorf("unknown words %v", c.Unknown)
	}
	if _, err := s.S.GetOrg(ctx, "M1"); err == nil {
		t.Fatal("the check saved something")
	}
	for i := range job.Columns { // the administrator says what the word stands for
		if job.Columns[i].Field == "type" {
			job.Columns[i].Words = map[string]string{"Ministry": "Agency"}
		}
	}
	run, err := s.RunImport(ctx, sysAdmin, job, "orgs.xlsx", table)
	if err != nil || run.Counts["add"] != 3 || run.Counts["refused"] != 6 || !run.Refused {
		t.Fatalf("%+v %v", run, err)
	}
	d1, _ := s.S.GetOrg(ctx, "D1")
	m1, _ := s.S.GetOrg(ctx, "M1")
	if d1.Parent != "M1" || d1.Type != "Agency" || d1.Attrs["region"] != "เหนือ" || d1.EffectiveFrom.Format("2006-01-02") != "2026-10-01" || m1.EffectiveFrom.Format("2006-01-02") != "2024-02-29" {
		t.Fatalf("saved %+v %+v", d1, m1)
	}
	f, err := s.RefusedRows(ctx, sysAdmin, run.ID, "en")
	if err != nil {
		t.Fatal(err)
	}
	back := sheet(t, f)
	if len(back) != 7 || back[1][0] != "L1" || !strings.Contains(back[1][len(back[1])-1], "below it already") {
		t.Fatalf("refused rows %q", back)
	}
	if _, err := s.RefusedRows(ctx, app.Actor{ID: "x"}, run.ID, "en"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("anybody reads the refused rows: %v", err)
	}

	// what goes out comes in again without a change; one cell changes one entry
	f, err = s.ImportTable(ctx, sysAdmin, "orgs", "th", false)
	if err != nil {
		t.Fatal(err)
	}
	table = sheet(t, f)
	in, _ = s.ReadImport(ctx, sysAdmin, "orgs", table)
	job = app.ImportJob{Target: "orgs", Columns: in.Suggest, Key: in.Key}
	if c, err = s.CheckImport(ctx, sysAdmin, job, table); err != nil || c.Counts["same"] != c.Rows {
		t.Fatalf("%+v %v", c, err)
	}
	table[1][1] = "Another name"
	if c, _ = s.CheckImport(ctx, sysAdmin, job, table); c.Counts["update"] != 1 {
		t.Fatalf("%+v", c.Counts)
	}
	job.Mode = "add"
	if c, _ = s.CheckImport(ctx, sysAdmin, job, table); c.Counts["skip"] != 1 {
		t.Fatalf("%+v", c.Counts)
	}
}

// "My organisation and those below" on cases outside apps: one case, the work
// on it, lists and search.
func TestAccessBelowMyOrganisation(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	for _, o := range []*store.Organization{org("MIN", ""), org("DEP", "MIN"), org("OTH", "")} {
		if _, err := s.SaveOrg(ctx, sysAdmin, o); err != nil {
			t.Fatal(err)
		}
	}
	for id, o := range map[string]string{"min": "MIN", "dep": "DEP", "oth": "OTH", "none": ""} {
		_ = s.S.PutUser(ctx, &store.UserProfile{ID: id, Active: true, Organization: o, Roles: []string{"external"}})
	}
	who := func(id string) app.Actor { return app.Actor{ID: id, Roles: []string{"external", "clerk"}} }
	set := func(below bool) {
		t.Helper()
		if _, err := s.SaveAccessPolicy(ctx, sysAdmin, &store.AccessPolicy{Role: "external", Entries: []store.AccessEntry{{Target: "case:ops", Level: "work", OwnOrganization: true, AndBelow: below, AllActions: true}}}); err != nil {
			t.Fatal(err)
		}
	}
	set(false)
	c, err := s.StartCase(ctx, who("dep"), app.StartInput{ProcessKey: "ops", FiscalYear: 2027, Title: "Bridge"})
	if err != nil {
		t.Fatal(err)
	}
	sees := func(id string) bool {
		t.Helper()
		one := s.Access(ctx, who(id), c).Can("work")
		// the list "my organisation" holds what is open to the person, below it too
		if a, err := s.CaseTable(ctx, who(id), app.ListAsk{WorkView: store.WorkView{Scope: "org"}}); err != nil || (a.Total == 1) != one {
			t.Fatalf("%s: my organisation %+v %v, the case %v", id, a, err, one)
		}
		l, err := s.Cases(ctx, who(id), store.CaseFilter{}, "")
		if err != nil {
			t.Fatal(err)
		}
		if (len(l.Cases) == 1) != one || (len(inbox(t, s, ctx, who(id), c.ID)) == 1) != one {
			t.Fatalf("%s: the case %v, the list %d, work %d", id, one, len(l.Cases), len(inbox(t, s, ctx, who(id), c.ID)))
		}
		return one
	}
	if !sees("dep") || sees("min") || sees("oth") || sees("none") {
		t.Fatal("own organisation only")
	}
	set(true)
	if !sees("dep") || !sees("min") || sees("oth") || sees("none") {
		t.Fatal("own organisation and those below")
	}
	// moved elsewhere: the right moves at once
	if _, err := s.SaveOrg(ctx, sysAdmin, org("DEP", "OTH")); err != nil {
		t.Fatal(err)
	}
	if sees("min") || !sees("oth") {
		t.Fatal("the right did not follow the tree")
	}
}

// The same reach in an app: cases, work, lists, dashboards and exports.
func TestAppSeesBelowOrganisation(t *testing.T) {
	r := twoApps(t)
	for _, o := range []*store.Organization{org("MIN", ""), org("DEP", "MIN")} {
		if _, err := r.s.SaveOrg(r.ctx, sysAdmin, o); err != nil {
			t.Fatal(err)
		}
	}
	reach := func(see string) error {
		a, _ := r.s.S.GetApp(r.ctx, "alpha")
		a.Draft.Parts[0].Rules[0].See = see
		_, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft})
		if err == nil {
			r.release("alpha")
		}
		return err
	}
	if err := reach("above"); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("an unknown reach was saved: %v", err)
	}
	as := func(id, org string) app.Actor {
		a := r.as(id, "a-staff")
		u, _ := r.s.S.GetUser(r.ctx, id)
		u.Organization = org
		_ = r.s.S.PutUser(r.ctx, u)
		return a
	}
	dep, min := as("dep", "DEP"), as("min", "MIN")
	c, _ := r.open(dep, "alpha")
	for see, want := range map[string]int{"org": 0, "below": 1} {
		if err := reach(see); err != nil {
			t.Fatal(err)
		}
		ctx := r.in(min, "alpha")
		l, _ := r.s.Cases(ctx, min, store.CaseFilter{}, "")
		ws, _ := r.s.Inbox(ctx, min, false)
		f, err := r.s.ExportCases(ctx, min, app.CaseListFilter{Columns: []string{"number"}}, "xlsx")
		if err != nil {
			t.Fatal(err)
		}
		got := []int{len(l.Cases), len(ws), r.count(ctx, min), len(sheet(t, f)) - 1}
		if !slices.Equal(got, []int{want, want, want, want}) {
			t.Errorf("%s: list, work, dashboard, export = %v, want %d", see, got, want)
		}
		if _, err := r.s.ViewCase(ctx, min, c.ID); (err == nil) != (want == 1) {
			t.Errorf("%s: opening the case: %v", see, err)
		}
	}
}
