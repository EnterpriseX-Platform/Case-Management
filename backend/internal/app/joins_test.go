package app_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Where two areas meet: lists and everything that shows what a case holds,
// versions chosen by rules and everything that reads the forms of an app.

const provinces = `{"key":"prov","label":"Province","type":"select","from":{"list":"province"}},{"key":"some","label":"Some","type":"multiselect","from":{"list":"province"}}`

func listKit(t *testing.T) *kit {
	k := newKit(t, map[string][]string{"sup1": {app.RoleSupervisor}, "c1": {"clerk"}})
	twoLists(t, k.s, k.ctx)
	k.form("ask", `[{"key":"plan","label":"Plan","type":"text"},`+provinces+`,{"key":"rows","label":"Rows","type":"table","columns":[{"key":"at","label":"At","type":"select","from":{"list":"province"}}]}]`)
	k.publish("ask", flow(`<userTask id="a" name="Ask" cm:assignee="${initiator}" cm:form="ask"/>`, `<userTask id="b" name="Check" cm:role="clerk"/>`),
		&store.CaseModel{Notices: []store.Notice{{Key: "n", When: "done", Step: "a", To: []store.NoticeTo{{Kind: "role", Value: "clerk"}}, Subject: th("for {{prov}}")}}},
		store.Binding{NodeID: "a", UI: "form", FormKey: "ask", KeepCopy: true})
	return k
}

func TestNamesOfListChoicesEverywhere(t *testing.T) {
	k := listKit(t)
	c := k.start(boss, "ask", nil)
	k.must(boss, c.ID, "a", map[string]any{"plan": "P-1", "prov": "50", "some": []any{"10", "50"}, "rows": []any{map[string]any{"at": "10"}}})

	a, err := k.s.CaseTable(k.ctx, boss, app.ListAsk{WorkView: store.WorkView{Columns: store.Cols("data.prov", "data.some"), GroupBy: "data.prov"}})
	k.ok(err)
	if len(a.Rows) != 1 || a.Rows[0].Cells[0] != "เชียงใหม่" || a.Rows[0].Cells[1] != "กรุงเทพ, เชียงใหม่" || a.Groups[0].Label != "เชียงใหม่" {
		t.Fatalf("a list of cases: %+v %+v", a.Rows, a.Groups)
	}
	if x := k.told("c1", "notice"); len(x) != 1 || x[0].Title != "for เชียงใหม่" {
		t.Fatalf("a message: %+v", x)
	}
	if one, err := k.s.CopyOf(k.ctx, boss, c.ID, 1); err != nil || !strings.Contains(js(one["fields"]), "เชียงใหม่") {
		t.Fatalf("a copy: %s %v", js(one), err)
	}
	_, err = k.s.SetVars(k.ctx, boss, c.ID, map[string]any{"prov": "10"}, "wrong one")
	k.ok(err)
	cs, err := k.s.CompareCopies(k.ctx, boss, c.ID, 1, 0)
	if err != nil || len(cs) != 1 || len(cs[0].Field.Options) != 2 {
		t.Fatalf("two copies: %+v %v", cs, err)
	}
	if rs, err := k.s.Search(k.ctx, boss, app.SearchInput{Q: "เชียงใหม่"}); err != nil || len(rs) != 1 {
		t.Fatalf("search: %+v %v", rs, err)
	}
}

func TestDatasetNamesListChoices(t *testing.T) {
	r := dataSetup(t)
	twoLists(t, r.s, r.ctx)
	v, _ := r.s.S.GetVersion(r.ctx, r.v1)
	from := &store.ChoiceFrom{List: "province"}
	v.Model.Data = append(v.Model.Data, store.DataField{Key: "prov", Label: "Province", Type: "enum", From: from})
	v.Model.Data = append(v.Model.Data, store.DataField{Key: "at", Label: "At", Type: "list", Columns: []store.DataField{{Key: "prov", Label: "Province", Type: "enum", From: from}}})
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	c, _ := r.s.S.GetCase(r.ctx, "d0")
	c.Instance.Vars["prov"], c.Instance.Vars["at"] = "50", []any{map[string]any{"prov": "10"}}
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		e.Draft = &a.Draft
		e.Draft.Datasets = []store.Dataset{{Key: "places", Name: "Places", Process: "intake", Columns: []store.DatasetColumn{{Field: "data.prov", Label: "Province"}}},
			{Key: "rows", Name: "Rows", Process: "intake", Table: "at", Columns: []store.DatasetColumn{{Field: "row.prov", Label: "Province"}}}}
	})
	r.release("alpha")
	bi := r.system("alpha")
	for key, want := range map[string]string{"places": "เชียงใหม่", "rows": "กรุงเทพ"} {
		_, d, err := r.s.ReadDataset(r.in(bi, "alpha"), bi, key, "CSV")
		if err != nil || !slices.ContainsFunc(d.Rows, func(x []any) bool { return x[1] == want }) {
			t.Fatalf("%s: %+v %v", key, d, err)
		}
	}
}

func TestImportNamesFromLists(t *testing.T) {
	k := listKit(t)
	mustEntries(t, k.s, k.ctx, sysAdmin, "province", entry("91", "ชื่อซ้ำ", ""), entry("92", "ชื่อซ้ำ", ""))
	table := [][]string{{"Plan", "Province", "Some"}, {"P-1", "เชียงใหม่", "กรุงเทพ, 50"}, {"P-2", "10", ""}, {"P-3", "ไม่มี", ""}, {"P-4", "ชื่อซ้ำ", ""}, {"P-5", "92", ""}}
	in, err := k.s.ReadImport(k.ctx, boss, "cases:ask", table)
	k.ok(err)
	job := app.ImportJob{Target: "cases:ask", Columns: in.Suggest, Send: true}
	run, err := k.s.RunImport(k.ctx, boss, job, "x.csv", table)
	k.ok(err)
	if run.Counts["add"] != 3 || run.Counts["refused"] != 2 || len(run.Check.Unknown["data.prov"]) != 2 {
		t.Fatalf("%+v %+v", run.Counts, run.Check)
	}
	cs, _ := k.s.S.FindCases(k.ctx, store.CaseFilter{ProcessKey: "ask"})
	i := slices.IndexFunc(cs, func(c *store.Case) bool { return c.Instance.Vars["plan"] == "P-1" })
	if v := cs[i].Instance.Vars; v["prov"] != "50" || js(v["some"]) != `["10","50"]` {
		t.Fatalf("%+v", v)
	}
}

// ruleApp is an app whose part runs on the second version for large requests
// and for the budget year 2027.
func ruleApp(t *testing.T, rules ...store.PickRule) (*appRun, []*store.Version) {
	r := &appRun{wm: wmSetup(t, store.Binding{}), t: t}
	k := &kit{t, r.s, r.ctx}
	kind := `{"key":"kind","label":"Kind","type":"select","options":[{"value":"small","label":"Small"},{"value":"large","label":"Large"}]}`
	flow := flow(`<userTask id="a" name="Ask" cm:assignee="${initiator}" cm:form="req"/>`)
	personal := func(label, kind string) *store.CaseModel {
		return &store.CaseModel{Data: []store.DataField{{Key: "kind", Label: "Kind", Type: "enum", Options: []store.Option{{Value: "small", Label: "Small"}, {Value: "large", Label: "Large"}}},
			{Key: "p", Label: label, Type: "text", Personal: kind}, {Key: "why", Label: "Why", Type: "text"}}}
	}
	k.form("req", `[`+kind+`,{"key":"p","label":"Name","type":"text"}]`)
	vs := []*store.Version{k.publish("req", flow, personal("Name", "personal"))}
	k.form("req", `[`+kind+`,{"key":"p","label":"Illness","type":"text"},{"key":"why","label":"Why","type":"text","required":true}]`)
	vs = append(vs, k.publish("req", flow, personal("Illness", "sensitive")))
	for i := range rules {
		rules[i].VersionID = vs[1].ID
	}
	c := content("requests", vs[0].ID, "a-staff", "RQ")
	c.Parts[0].Process, c.Menu = "req", c.Menu[:1]
	c.Parts[0].Pick = &store.PartPick{On: true, Kind: "kind", Rules: rules}
	a, err := r.s.CreateApp(r.ctx, designer, "requests", store.Text{Th: "requests"})
	k.ok(err)
	_, err = r.s.SaveApp(r.ctx, designer, "requests", app.AppEdit{Rev: a.Rev, Draft: c, Access: &store.AppAccess{Roles: []string{"a-staff"}}})
	k.ok(err)
	r.release("requests")
	return r, vs
}

// The rules ask about the budget year, whatever case numbers show.
func TestRulesAskTheBudgetYear(t *testing.T) {
	r, vs := ruleApp(t, store.PickRule{Year: 2027}) // it is November 2026
	if _, err := r.s.SaveSettings(r.ctx, sysAdmin, app.GeneralSettings{Calendar: &store.Calendar{YearOffset: 543}}); err != nil {
		t.Fatal(err)
	}
	amy := r.as("amy", "a-staff")
	in := r.in(amy, "requests")
	if ask, err := r.s.PickAsks(in, amy, "req"); err != nil || !slices.Equal(ask.Years, []int{2027}) {
		t.Fatalf("%+v %v", ask, err)
	}
	for year, want := range map[int]*store.Version{0: vs[1], 2026: vs[0], 2027: vs[1]} {
		if c, err := r.s.StartCase(in, amy, app.StartInput{ProcessKey: "req", FiscalYear: year}); err != nil || c.VersionID != want.ID {
			t.Fatalf("%d: %+v %v", year, c, err)
		}
	}
}

func TestImportRowsGetTheirVersion(t *testing.T) {
	r, vs := ruleApp(t, store.PickRule{Value: "large"})
	amy := r.as("amy", "a-staff", app.RoleDesigner)
	table := [][]string{{"Kind", "Name", "Why"}, {"Small", "a", ""}, {"Large", "b", "needed"}, {"Large", "c", ""}, {"Small", "d", "not asked"}, {"", "e", ""}}
	// version 1 has the field in its data, but only as one of version 2: take it out there
	v, _ := r.s.S.GetVersion(r.ctx, vs[0].ID)
	v.Model.Data = v.Model.Data[:2]
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	in, err := r.s.ReadImport(r.ctx, amy, "cases:req@requests", table)
	if err != nil {
		t.Fatal(err)
	}
	for i := range in.Suggest { // for the rows whose version has it
		if in.Suggest[i].Field == "data.why" && in.Suggest[i].From != "Why" {
			t.Fatalf("a field of the second version cannot be mapped: %+v", in.Suggest)
		}
	}
	job := app.ImportJob{Target: "cases:req@requests", Columns: in.Suggest, Send: true}
	c, err := r.s.CheckImport(r.ctx, amy, job, table)
	if err != nil || c.Counts["add"] != 2 || c.Counts["refused"] != 3 {
		t.Fatalf("%+v %v", c, err)
	}
	run, err := r.s.RunImport(r.ctx, amy, job, "", table)
	if err != nil || run.Counts["add"] != 2 {
		t.Fatalf("%+v %v", run, err)
	}
	cs, _ := r.s.S.FindCases(r.ctx, store.CaseFilter{ProcessKey: "req"})
	for _, c := range cs {
		if want := map[any]string{"a": vs[0].ID, "b": vs[1].ID}[c.Instance.Vars["p"]]; c.VersionID != want {
			t.Fatalf("%+v runs on another version", c.Instance.Vars)
		}
	}
	// what stands in for an empty cell is given only where it is asked
	for i := range job.Columns {
		if job.Columns[i].Field == "data.why" {
			job.Columns[i].Default = "as usual"
		}
	}
	if c, err = r.s.CheckImport(r.ctx, amy, job, table[:4]); err != nil || c.Counts["add"] != 3 {
		t.Fatalf("%+v %v", c, err)
	}
}

// A pack holds the forms as each version keeps them, not the one being changed.
func TestPackHoldsTheFormsOfEachVersion(t *testing.T) {
	r, vs := ruleApp(t, store.PickRule{Value: "large"})
	k := &kit{t, r.s, r.ctx}
	k.form("req", `[{"key":"half","label":"Half finished","type":"text"}]`)
	labels := func(s *app.Service, vid string) (out []string) {
		t.Helper()
		b, err := s.S.GetVersion(r.ctx, vid)
		k.ok(err)
		p, _, err := s.Process(r.ctx, b.ID)
		k.ok(err)
		f, err := s.FormOf(r.ctx, vid, p.Nodes["a"].Ext["form"])
		k.ok(err)
		for _, x := range f.Schema["fields"].([]any) {
			out = append(out, x.(map[string]any)["label"].(string))
		}
		return out
	}
	bring := func(data []byte, name string) (*app.Service, *importer.Bundle) {
		t.Helper()
		b, err := importer.Parse(name, data, importer.Options{})
		k.ok(err)
		s := app.New(newStore(t), nil, []byte("x"))
		_, err = importer.Commit(r.ctx, s, designer, b, name)
		k.ok(err)
		return s, b
	}
	data, name, err := r.s.ExportApp(r.ctx, "req", vs[1].ID)
	k.ok(err)
	s, _ := bring(data, name)
	l, _ := s.S.ListVersions(r.ctx, "req")
	if x := labels(s, l[0].ID); !slices.Equal(x, []string{"Kind", "Illness", "Why"}) {
		t.Fatalf("one version: %v", x)
	}
	data, name, err = r.s.ExportWholeApp(r.ctx, designer, "requests")
	k.ok(err)
	s, b := bring(data, name)
	d, err := s.AppDetail(r.ctx, designer, "requests")
	k.ok(err)
	each := d.Draft.Parts[0].Each()
	if len(b.Forms) != 2 || len(each) != 2 {
		t.Fatalf("%d forms, %d versions", len(b.Forms), len(each))
	}
	if x := labels(s, each[0].VersionID); !slices.Equal(x, []string{"Kind", "Name"}) {
		t.Fatalf("the usual version: %v", x)
	}
	if x := labels(s, each[1].VersionID); !slices.Equal(x, []string{"Kind", "Illness", "Why"}) {
		t.Fatalf("the version of the rule: %v", x)
	}
}

func TestRecordOfProcessingHasEveryVersion(t *testing.T) {
	r, _ := ruleApp(t, store.PickRule{Value: "large"})
	rows, _, _, err := r.s.ROPA(r.ctx, sysAdmin, false)
	if err != nil {
		t.Fatal(err)
	}
	var mine [][]any
	for _, x := range rows {
		if x[0] == "requests" {
			mine = append(mine, x)
		}
	}
	if len(mine) != 1 || mine[0][5] != "Name" || mine[0][6] != "Illness" {
		t.Fatalf("%+v", mine)
	}
}

func TestPublicFormFilesOfTheVersionByYear(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	s.Now = func() time.Time { return time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC) }
	publicApp(t, s, ctx)
	f, err := s.UploadFile(ctx, designer, "", "guide.txt", []byte("guide"))
	if err != nil {
		t.Fatal(err)
	}
	k := &kit{t, s, ctx}
	k.form("ask", `[{"key":"name","label":"Name","type":"text","required":true},{"key":"mail","label":"E-mail","type":"text"},{"key":"n","label":"Note","type":"note","files":[{"id":"`+f.ID+`","name":"guide.txt","size":5}]}]`)
	v := k.publish("ask", publicFlow, nil)
	a, err := s.S.GetApp(ctx, "front")
	k.ok(err)
	c := a.Draft
	c.Parts[0].Pick = &store.PartPick{On: true, Rules: []store.PickRule{{Year: 2027, VersionID: v.ID}}}
	_, err = s.SaveApp(ctx, designer, "front", app.AppEdit{Rev: a.Rev, Draft: &c})
	k.ok(err)
	x, err := s.RequestRelease(ctx, designer, "front", "")
	k.ok(err)
	_, err = s.DecideRelease(ctx, approver, "front", x.No, true, "")
	k.ok(err)
	if p, err := s.PublicForm(ctx, "front", "ask"); err != nil || !strings.Contains(js(p.Schema), f.ID) {
		t.Fatalf("the form of the year: %v %v", p, err)
	}
	if _, data, err := s.PublicFile(ctx, f.ID); err != nil || string(data) != "guide" {
		t.Fatal(err)
	}
}
