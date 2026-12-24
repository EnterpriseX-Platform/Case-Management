package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func (r *appRun) policy(role string, e store.AccessEntry) {
	r.t.Helper()
	e.Target, e.AllActions = "case:intake", true
	if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: role, Entries: []store.AccessEntry{e}}); err != nil {
		r.t.Fatal(err)
	}
}

// Export, print and delete are taken away by role and case type; a role that
// says nothing keeps them.
func TestRightsToTakeOut(t *testing.T) {
	r := &appRun{wm: wmSetup(t, store.Binding{}), t: t}
	c, err := r.s.StartCase(r.ctx, app.Actor{ID: "x", Roles: []string{app.RoleAdmin}}, app.StartInput{ProcessKey: "intake"})
	if err != nil {
		t.Fatal(err)
	}
	clerk, both := r.as("cl", "clerk"), r.as("bo", "clerk", "chief")
	dash, err := r.s.SaveDashboard(r.ctx, sysAdmin, &store.Dashboard{Name: "Figures", Roles: []string{"clerk"}, Widgets: []store.Widget{{ID: "n", Type: "figures", Measures: []store.Measure{{Agg: "count"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	// what somebody can take out now, as one word per way
	can := func(by app.Actor) string {
		t.Helper()
		var out []string
		try := func(name string, err error) {
			switch {
			case err == nil:
				out = append(out, name)
			case !errors.Is(err, app.ErrForbidden) || !strings.Contains(err.Error(), "your role may not"):
				t.Fatalf("%s %s: %v", by.ID, name, err)
			}
		}
		tpl := &store.ReportTemplate{Name: "R", Columns: []string{"number"}}
		for _, f := range []string{"xlsx", "pdf"} {
			_, err := r.s.ExportCases(r.ctx, by, app.CaseListFilter{Process: "intake"}, f)
			try("list."+f, err)
			_, err = r.s.ReportForFiles(r.ctx, by, tpl, "", "", f)
			try("report."+f, err)
			_, err = r.s.ExportDashboard(r.ctx, by, dash.ID, f, app.DashExportInput{})
			try("dash."+f, err)
		}
		f, err := r.s.UploadFile(r.ctx, by, c.ID, "a.txt", []byte("x"))
		if err != nil {
			t.Fatal(err)
		}
		try("delete", r.s.DeleteFile(r.ctx, by, f.ID, "wrong"))
		if x, err := r.s.RunReportTemplate(r.ctx, by, tpl, "", ""); err != nil || x.Count == 0 { // on the screen it stays
			t.Fatalf("%+v %v", x, err)
		}
		return strings.Join(out, " ")
	}
	all := "list.xlsx report.xlsx dash.xlsx list.pdf report.pdf dash.pdf delete"
	if got := can(clerk); got != all {
		t.Fatalf("without any rule: %s", got)
	}
	r.policy("clerk", store.AccessEntry{Level: "work"})
	if got := can(clerk); got != all {
		t.Fatalf("a rule as they were before: %s", got)
	}
	r.policy("clerk", store.AccessEntry{Level: "work", Without: []string{"export", "delete"}})
	if got := can(clerk); got != "list.pdf report.pdf dash.pdf" {
		t.Fatalf("no export, no delete: %s", got)
	}
	if m, _ := r.s.MyAccess(r.ctx, clerk); !slices.Equal(m.CaseTypes["intake"].Without, []string{"export", "delete"}) {
		t.Fatalf("%+v", m.CaseTypes["intake"])
	}
	if got := can(both); got != "list.pdf report.pdf dash.pdf" { // a role without a rule gives nothing
		t.Fatalf("a second role without a rule: %s", got)
	}
	r.policy("chief", store.AccessEntry{Level: "view"})
	if got := can(both); got != all {
		t.Fatalf("one of two roles may: %s", got)
	}
	if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:intake", Level: "work", Without: []string{"fly"}}}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("an unknown right: %v", err)
	}
}

func TestRightsToTakeOutOfAnApp(t *testing.T) {
	r := twoApps(t)
	amy, bob := r.as("amy", "a-staff"), r.as("bob", "a-staff", "b-staff")
	r.open(amy, "alpha")
	r.open(bob, "beta")
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := content("alpha", r.v1, "a-staff", "AL")
	d.Parts[0].Rules = []store.AppPartRule{{Role: "*", Create: true}, {Role: "clerk", Create: true, See: "all", Without: []string{"export"}}}
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: d}); err != nil {
		t.Fatal(err)
	}
	r.release("alpha")
	if _, err := r.s.ExportCases(r.in(amy, "alpha"), amy, app.CaseListFilter{}, "xlsx"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("the rule of the role counts before the one for everybody: %v", err)
	}
	if _, err := r.s.ExportCases(r.in(amy, "alpha"), amy, app.CaseListFilter{}, "pdf"); err != nil {
		t.Fatal(err)
	}
	// who is in both apps takes out one case and is told of the other
	f, err := r.s.ExportCases(r.ctx, bob, app.CaseListFilter{Columns: []string{"number"}}, "xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if rows := sheet(t, f); len(rows) != 2 || !strings.HasPrefix(rows[1][0], "BE-") {
		t.Fatalf("%v", rows)
	}
}

func TestLetterNeedsPrint(t *testing.T) {
	k := newKit(t, map[string][]string{"cl": {"clerk"}, "sam": {"clerk"}})
	cl, sam, chief := app.Actor{ID: "cl", Roles: []string{"clerk"}}, app.Actor{ID: "sam", Roles: []string{"clerk"}}, app.SystemActor("chief", app.RoleAdmin)
	v := k.draft("let", flow(`<userTask id="a" name="A" cm:role="clerk"/>`, `<userTask id="b" name="B" cm:role="clerk"/>`), letterModel())
	publish(t, k.s, k.ctx, v.ID)
	c := k.start(cl, "let", map[string]any{"salary": 10.0})
	x, err := k.s.IssueLetter(k.ctx, chief, c.ID, "pay")
	k.ok(err)
	_, err = k.s.Letter(k.ctx, cl, c.ID, x.ID)
	k.ok(err)
	_, err = k.s.SaveAccessPolicy(k.ctx, chief, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:let", Level: "work", AllActions: true, Without: []string{"print"}}}})
	k.ok(err)
	if _, err := k.s.Letter(k.ctx, cl, c.ID, x.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("opened without the right to print: %v", err)
	}
	if ls, err := k.s.Letters(k.ctx, cl, c.ID); err != nil || !ls.Sealed || len(ls.Issued) != 1 {
		t.Fatalf("%+v %v", ls, err)
	}
	if x, err := k.s.IssueLetter(k.ctx, sam, c.ID, "pay", app.Reissue{Again: true, Reason: "lost"}); err != nil || x.No == "" || x.Body+x.Code != "" || len(x.Values)+len(x.Tables) != 0 {
		t.Fatalf("issuing shows what stands in it: %+v %v", x, err)
	}
}

func TestRoleTable(t *testing.T) {
	r := twoApps(t)
	r.as("cl", "clerk")
	r.as("amy", "a-staff", "boss")
	r.policy("clerk", store.AccessEntry{Level: "view", OwnOrganization: true, AndBelow: true, Without: []string{"print"}})
	if _, err := r.s.SaveSystemRoles(r.ctx, sysAdmin, []string{"boss"}, map[string][]string{"admin": {"boss"}}); err != nil {
		t.Fatal(err)
	}
	x, err := r.s.RoleTable(r.ctx, sysAdmin)
	if err != nil {
		t.Fatal(err)
	}
	row := func(kind, in string) map[string]app.RoleCell {
		i := slices.IndexFunc(x.Rows, func(l *app.RoleRow) bool { return l.Kind == kind && l.App == in })
		if i < 0 {
			t.Fatalf("no line %s %s in %+v", kind, in, x)
		}
		return x.Rows[i].Cells
	}
	if c := row("cases", "")["clerk"]; c.Can != "view" || c.Reach != "below" || !slices.Equal(c.Without, []string{"print"}) {
		t.Fatalf("%+v", c)
	}
	if c := row("cases", "alpha"); c["a-staff"].Can != "work" || !c["a-staff"].Opens || c["clerk"].Can != "" {
		t.Fatalf("%+v", c)
	}
	if !slices.Equal(x.All, []string{"boss"}) || x.People["a-staff"] != 1 {
		t.Fatalf("%+v", x)
	}
	f, err := r.s.ExportRoleTable(r.ctx, sysAdmin, "th")
	if err != nil {
		t.Fatal(err)
	}
	rows := sheet(t, f)
	at := slices.Index(rows[0], "clerk")
	if at < 0 || !slices.ContainsFunc(rows, func(l []string) bool {
		return len(l) > at && l[at] == "อ่าน, หน่วยงานของตนและในสังกัด, ห้ามพิมพ์"
	}) {
		t.Fatalf("%v", rows)
	}
	if _, err := r.s.RoleTable(r.ctx, r.as("sup", app.RoleSupervisor)); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a supervisor sees all roles: %v", err)
	}
}

// The tables of cases and the printed forms ask for the same rights.
func TestRightsHoldForTablesAndForms(t *testing.T) {
	r := &appRun{wm: wmSetup(t, store.Binding{}), t: t}
	c, err := r.s.StartCase(r.ctx, app.Actor{ID: "x", Roles: []string{app.RoleAdmin}}, app.StartInput{ProcessKey: "intake"})
	if err != nil {
		t.Fatal(err)
	}
	clerk := r.as("cl", "clerk")
	ask := app.ListAsk{WorkView: store.WorkView{Columns: store.Cols("number")}}
	check := func(xlsx, pdf bool) {
		t.Helper()
		for f, may := range map[string]bool{"xlsx": xlsx, "pdf": pdf} {
			if _, err := r.s.ExportList(r.ctx, clerk, ask, f, app.ListPrint{}); (err == nil) != may || !may && !errors.Is(err, app.ErrForbidden) {
				t.Fatalf("%s, may %v: %v", f, may, err)
			}
		}
		if _, err := r.s.CasePrint(r.ctx, clerk, c.ID); (err == nil) != pdf {
			t.Fatalf("the printed form, may %v: %v", pdf, err)
		}
		if a, err := r.s.CaseTable(r.ctx, clerk, ask); err != nil || a.Total != 1 { // on the screen it stays
			t.Fatalf("%+v %v", a, err)
		}
	}
	check(true, true)
	r.policy("clerk", store.AccessEntry{Level: "work", Without: []string{"export"}})
	check(false, true)
	r.policy("clerk", store.AccessEntry{Level: "work", Without: []string{"print"}})
	check(true, false)
}

// Ways out that name their format or their case types themselves.
func TestRightsCannotBeWrittenAround(t *testing.T) {
	r := &appRun{wm: wmSetup(t, store.Binding{}), t: t}
	if _, err := r.s.StartCase(r.ctx, app.Actor{ID: "x", Roles: []string{app.RoleAdmin}}, app.StartInput{ProcessKey: "intake"}); err != nil {
		t.Fatal(err)
	}
	clerk := r.as("cl", "clerk")
	r.policy("clerk", store.AccessEntry{Level: "work", Without: []string{"print"}})
	for _, f := range []string{"PDF", "x", ""} {
		if _, err := r.s.ExportList(r.ctx, clerk, app.ListAsk{WorkView: store.WorkView{Columns: store.Cols("number")}}, f, app.ListPrint{}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("a list as %q: %v", f, err)
		}
	}
	r.policy("clerk", store.AccessEntry{Level: "work", Without: []string{"export"}})
	doc := &store.ReportTemplate{Name: "R", Process: "nothing", Kind: "document", Blocks: []store.ReportBlock{{ID: "a", Type: "data", Data: &store.Widget{Type: "cases"}}}}
	if _, err := r.s.ExportReportDoc(r.ctx, clerk, doc, nil, "xlsx"); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("a report that names another case type: %v", err)
	}
	doc.Blocks, doc.Values = nil, []store.ReportValue{{ID: "v1", Measure: store.Measure{Agg: "count"}}}
	if _, err := r.s.ExportReportDoc(r.ctx, clerk, doc, nil, "xlsx"); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("its figures in the texts: %v", err)
	}
}

// The mail of a dashboard is a way out too.
func TestMailedDashboardNeedsExport(t *testing.T) {
	r := &appRun{wm: wmSetup(t, store.Binding{}), t: t}
	if _, err := r.s.StartCase(r.ctx, app.Actor{ID: "x", Roles: []string{app.RoleAdmin}}, app.StartInput{ProcessKey: "intake", Title: "Roof repair"}); err != nil {
		t.Fatal(err)
	}
	clerk := r.as("cl", "clerk")
	d := &store.Dashboard{ID: "d", Name: "Mine", Owner: "cl", From: "now-1d", To: "now", Report: &store.Report{Emails: []string{"out@example.test"}},
		Widgets: []store.Widget{{ID: "w", Type: "cases", Title: "Cases", Columns: []string{"title"}}}}
	send := func(without ...string) (string, error) {
		t.Helper()
		r.policy("clerk", store.AccessEntry{Level: "work", Without: without})
		if err := r.s.S.PutDashboard(r.ctx, d); err != nil {
			t.Fatal(err)
		}
		was, _ := r.s.S.ListOutbox(r.ctx, "", "", 100)
		err := r.s.SendReportNow(r.ctx, clerk, "d")
		ms, _ := r.s.S.ListOutbox(r.ctx, "", "", 100)
		for _, m := range ms {
			if m.To == "out@example.test" && !slices.ContainsFunc(was, func(x *store.OutboxMsg) bool { return x.ID == m.ID }) {
				return m.Body, err
			}
		}
		return "", err
	}
	if body, err := send(); err != nil || !strings.Contains(body, "Roof repair") {
		t.Fatalf("with the right: %q %v", body, err)
	}
	if body, err := send("export"); !errors.Is(err, app.ErrForbidden) || body != "" {
		t.Fatalf("without it: %q %v", body, err)
	}
	d.Report.Formats = []string{"pdf"} // print is left: the file goes, the text does not
	if body, err := send("export"); err != nil || !strings.Contains(body, "Mine") || strings.Contains(body, "Roof repair") {
		t.Fatalf("as PDF: %q %v", body, err)
	}
	if body, err := send("export", "print"); !errors.Is(err, app.ErrForbidden) || body != "" {
		t.Fatalf("without both: %q %v", body, err)
	}
}
