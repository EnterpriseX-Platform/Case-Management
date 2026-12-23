package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func askKit(t *testing.T) *kit {
	k := newKit(t, map[string][]string{"boss": {app.RoleSupervisor}, "ann": {"clerk"}, "des": {app.RoleDesigner}})
	k.form("ask", `[{"key":"plan","label":"Project code","type":"text","required":true},{"key":"sum","label":"Budget","type":"money","required":true,"max":1000000},
		{"key":"on","label":"Start day","type":"date"},{"key":"kind","label":"Kind","type":"select","options":[{"value":"n","label":"New"},{"value":"c","label":"Continued"}]},
		{"key":"files","label":"Files","type":"file"}]`)
	k.publish("ask", flow(`<userTask id="a" name="Ask" cm:assignee="${initiator}" cm:form="ask"/>`, `<userTask id="b" name="Check" cm:role="clerk"/>`), nil)
	return k
}

var askTable = [][]string{{"Project code", "Budget", "Start day", "Kind", "ชื่อเรื่อง"},
	{"P-1", "1,200.50", "30/9/2570", "Continued", "Fibre"},
	{"P-2", "๒๐๐๐", "", "n", "Cloud"},
	{"P-3", "5000000", "", "n", "Too dear"},
	{"P-4", "", "", "n", "No budget"},
	{"P-2", "1", "", "n", "Twice"}}

func TestImportCases(t *testing.T) {
	k := askKit(t)
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	in, err := k.s.ReadImport(k.ctx, boss, "cases:ask", askTable)
	k.ok(err)
	cs, err := k.s.ImportChoices(k.ctx, boss)
	k.ok(err)
	if len(cs) != 1 || cs[0].Key != "cases:ask" {
		t.Fatalf("%+v", cs)
	}
	job := app.ImportJob{Target: "cases:ask", Columns: in.Suggest, Key: "data.plan", Send: true}
	c, err := k.s.CheckImport(k.ctx, boss, job, askTable)
	k.ok(err)
	if c.Counts["add"] != 2 || c.Counts["refused"] != 3 {
		t.Fatalf("%+v", c)
	}
	if x, _ := k.s.S.FindCases(k.ctx, store.CaseFilter{}); len(x) != 0 {
		t.Fatal("a check opened cases")
	}
	run, err := k.s.RunImport(k.ctx, boss, job, "plan.xlsx", askTable)
	k.ok(err)
	if run.Counts["add"] != 2 || run.Counts["refused"] != 3 {
		t.Fatalf("%+v", run)
	}
	find := func(plan string) *store.Case {
		t.Helper()
		x, _ := k.s.S.FindCases(k.ctx, store.CaseFilter{ProcessKey: "ask"})
		i := slices.IndexFunc(x, func(c *store.Case) bool { return c.Instance.Vars["plan"] == plan })
		if i < 0 {
			t.Fatalf("no case for %s", plan)
		}
		return x[i]
	}
	one := find("P-1")
	if v := one.Instance.Vars; one.Title != "Fibre" || v["sum"] != 1200.5 || v["on"] != "2027-09-30" || v["kind"] != "c" || v["initiator"] != "boss" {
		t.Fatalf("%s %+v", one.Title, v)
	}
	if len(k.work(one.ID, "a")) != 0 || len(k.work(one.ID, "b")) != 1 {
		t.Fatal("the first step was not sent")
	}
	// the same file again: nothing new, one value corrected
	again := slices.Clone(askTable[:3])
	again[2] = []string{"P-2", "2500", "", "n", "Cloud"}
	c, err = k.s.CheckImport(k.ctx, boss, job, again)
	k.ok(err)
	if c.Counts["same"] != 1 || c.Counts["update"] != 1 {
		t.Fatalf("%+v", c)
	}
	_, err = k.s.RunImport(k.ctx, boss, job, "plan.xlsx", again)
	k.ok(err)
	if v := find("P-2").Instance.Vars; v["sum"] != 2500.0 {
		t.Fatalf("%+v", v)
	}
	again[2][1] = "9999999" // corrected values pass the form too
	if c, _ = k.s.CheckImport(k.ctx, boss, job, again); c.Counts["refused"] != 1 {
		t.Fatalf("%+v", c)
	}
	// without sending, the step stays open and what is missing is asked there
	job.Send, job.Key = false, ""
	run, err = k.s.RunImport(k.ctx, boss, job, "x.csv", [][]string{askTable[0], askTable[4]})
	k.ok(err)
	if four := find("P-4"); run.Counts["add"] != 1 || len(k.work(four.ID, "a")) != 1 {
		t.Fatalf("%+v", run)
	}
}

func TestImportCasesRights(t *testing.T) {
	k := askKit(t)
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	if _, err := k.s.ReadImport(k.ctx, ann, "cases:ask", askTable); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a clerk imports cases: %v", err)
	}
	if cs, _ := k.s.ImportChoices(k.ctx, ann); len(cs) != 0 {
		t.Fatalf("%+v", cs)
	}
	// a designer without the right to manage does not correct a case, and learns nothing of it
	des := app.Actor{ID: "des", Roles: []string{app.RoleDesigner}}
	k.start(app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}, "ask", map[string]any{"plan": "P-1", "sum": 5.0})
	job := app.ImportJob{Target: "cases:ask", Key: "data.plan", Columns: []app.ImportColumn{{Field: "data.plan", From: "Project code"}, {Field: "data.sum", From: "Budget", Do: []string{"number"}}}}
	c, err := k.s.CheckImport(k.ctx, des, job, askTable[:2])
	k.ok(err)
	if c.Counts["refused"] != 1 || strings.Contains(c.List[0].Name, "ASK") {
		t.Fatalf("%+v", c.List[0])
	}
	if _, err := k.s.ReadImport(store.WithTenant(k.ctx, "t2"), des, "cases:ask", askTable); err == nil {
		t.Fatal("the case type of another organisation")
	}
}

func TestImportCasesOfAnApp(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff", app.RoleDesigner)
	cs, err := r.s.ImportChoices(r.ctx, amy)
	if err != nil || len(cs) != 1 || cs[0].Key != "cases:intake@alpha" || cs[0].App != "alpha" {
		t.Fatalf("%+v %v", cs, err)
	}
	table := [][]string{{"Title"}, {"One"}, {"Two"}}
	in, err := r.s.ReadImport(r.ctx, amy, cs[0].Key, table)
	if err != nil {
		t.Fatal(err)
	}
	run, err := r.s.RunImport(r.ctx, amy, app.ImportJob{Target: cs[0].Key, Columns: in.Suggest}, "", table)
	if err != nil || run.Counts["add"] != 2 {
		t.Fatalf("%+v %v", run, err)
	}
	if x, _ := r.s.S.FindCases(r.ctx, store.CaseFilter{App: "alpha"}); len(x) != 2 {
		t.Fatalf("%d cases in the app", len(x))
	}
	if _, err := r.s.ReadImport(r.ctx, amy, "cases:intake@beta", table); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("the cases of another app: %v", err)
	}
}

func TestImportJobsAndHistory(t *testing.T) {
	k := askKit(t)
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	k.s.Now = func() time.Time { return now }
	boss, ann := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}, app.Actor{ID: "ann", Roles: []string{"clerk"}}
	job := app.ImportJob{Name: " Plans ", Target: "cases:ask", Key: "data.plan", Columns: []app.ImportColumn{{Field: "data.plan", From: "Project code"}, {Field: "data.sum", From: "Budget", Do: []string{"number"}}}}
	j, err := k.s.SaveImportJob(k.ctx, boss, job)
	k.ok(err)
	if j.Name != "Plans" || j.ID == "" || j.SavedBy != "boss" {
		t.Fatalf("%+v", j)
	}
	if _, err := k.s.SaveImportJob(k.ctx, ann, job); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%v", err)
	}
	for who, n := range map[string]int{"boss": 1, "ann": 0} {
		if l, err := k.s.ImportJobs(k.ctx, map[string]app.Actor{"boss": boss, "ann": ann}[who]); err != nil || len(l) != n {
			t.Fatalf("%s sees %d set-ups, %v", who, len(l), err)
		}
	}
	run, err := k.s.RunImport(k.ctx, boss, *j, "plan.csv", askTable)
	k.ok(err)
	if l, _ := k.s.ImportRuns(k.ctx, boss); len(l) != 1 || !l[0].Refused || l[0].Job != "Plans" || l[0].File != "plan.csv" {
		t.Fatalf("%+v", l)
	}
	if l, _ := k.s.ImportRuns(k.ctx, ann); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	if _, err = k.s.RefusedRows(k.ctx, boss, run.ID, "en"); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 31) // refused rows hold personal data
	_, err = k.s.RunPrivacy(k.ctx)
	k.ok(err)
	if _, err := k.s.RefusedRows(k.ctx, boss, run.ID, "en"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("kept too long: %v", err)
	}
	if l, _ := k.s.ImportRuns(k.ctx, boss); len(l) != 1 || l[0].Refused {
		t.Fatalf("%+v", l)
	}
	k.ok(k.s.DeleteImportJob(k.ctx, boss, j.ID))
	if l, _ := k.s.ImportJobs(k.ctx, boss); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
}
