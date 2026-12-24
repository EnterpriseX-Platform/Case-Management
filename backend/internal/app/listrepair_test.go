package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// scoreFlow publishes a case type with a group that gives points.
func scoreFlow(k *kit) *store.Version {
	k.t.Helper()
	pn := &engine.Panel{Kind: "score", Role: "board", After: true, ChairForm: "minutes", ScoreRules: engine.ScoreRules{Scale: 5, Pass: 50, Chair: "secretary", ScoreField: "points", Criteria: []engine.Criterion{{Key: "need", Name: "Need", Weight: 100}}}}
	l := &app.Lifecycle{Stages: []store.LCStage{{Key: "in", Name: "In", Kind: "primary", Steps: []store.LCStep{{Key: "ask", Name: "Ask", Kind: "task", Role: "clerk"}, {Key: "rate", Name: "Rate", Kind: "task", Form: "say", Group: pn}}}}}
	_, _ = k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "rate", Name: "Rate"})
	xml, m, binds, err := app.GenerateBPMN("rate", "Rate", l)
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, designer, "rate", xml, "", 0)
	k.ok(err)
	m.Data = []store.DataField{{Key: "title", Label: "Title", Type: "text"}, {Key: "points", Label: "Points", Type: "number"}}
	k.ok(second(k.s.PutModel(k.ctx, designer, v.ID, m)))
	k.ok(k.s.PutBindings(k.ctx, designer, v.ID, binds))
	publish(k.t, k.s, k.ctx, v.ID)
	return v
}

func scoreKit(t *testing.T) *kit {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "a": {"board"}, "b": {"board"}, "sec": {"secretary"}})
	k.form("say", `[{"key":"remark","label":"Remark","type":"textarea"}]`)
	k.form("minutes", `[{"key":"meeting","label":"Meeting","type":"text"}]`)
	return k
}

// A list tells of the points what the page of the case tells, whichever
// columns it has.
func TestListKeepsPointsAsTheCase(t *testing.T) {
	k := scoreKit(t)
	k.ok(k.s.S.PutOrg(k.ctx, &store.Organization{Code: "ag", Name: "Agency", Active: true}))
	for _, id := range []string{"c1", "a"} {
		u, err := k.s.S.GetUser(k.ctx, id)
		k.ok(err)
		u.Organization = "ag"
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	scoreFlow(k)
	x := k.get(k.start(clerk, "rate", nil).ID)
	// as a case the system opened for the one who applied
	x.CreatedBy, x.Organization = "system:call", "ag"
	x.Instance.Vars["initiator"], x.Instance.Vars["points"] = "c1", 80.0
	x.Instance.Vars["rate_answers"] = []any{map[string]any{"by": "a", "at": "2026-12-01T10:00:00Z", "total": 80.0, "scores": map[string]any{"need": 4.0}}}
	k.ok(k.s.S.PutCase(k.ctx, x))
	for id, role := range map[string]string{"c1": "clerk", "a": "board"} {
		by := app.Actor{ID: id, Roles: []string{role}}
		vars, _ := k.s.RedactVars(k.ctx, by, k.get(x.ID), k.get(x.ID).Instance.Vars, "")
		if (vars["points"] != nil) != (id == "a") {
			t.Fatalf("%s: the case says %v", id, vars["points"])
		}
		for _, columns := range []string{"title data.points", "title"} {
			v := list(columns)
			a, err := k.s.CaseTable(k.ctx, by, app.ListAsk{WorkView: v})
			k.ok(err)
			if len(a.Rows) != 1 || columns != "title" && fmt.Sprint(a.Rows[0].Cells[1]) != fmt.Sprint(vars["points"]) {
				t.Errorf("%s: the list says %+v, the case %v", id, a.Rows, vars["points"])
			}
			v.Filters = rule("data.points", "gt", "50")
			a, err = k.s.CaseTable(k.ctx, by, app.ListAsk{WorkView: v})
			k.ok(err)
			if (a.Total == 1) != (id == "a") {
				t.Errorf("%s: a filter tells of %d", id, a.Total)
			}
		}
	}
}

// The questions the chair answers belong to the case, and a change of them is told.
func TestFormOfTheChairIsKnown(t *testing.T) {
	k := scoreKit(t)
	one := scoreFlow(k)
	v, err := k.s.S.GetVersion(k.ctx, one.ID)
	k.ok(err)
	if !strings.Contains(js(v.Model.Data), `"meeting"`) {
		t.Error("the case data lacks the question of the chair", js(v.Model.Data))
	}
	k.start(clerk, "rate", nil)
	r, err := k.s.Query(k.ctx, dashBoss, store.Widget{Type: "cases", Process: "rate"}, app.DashFilter{Days: 30, Where: rule("data.meeting", "eq", "1")})
	k.ok(err)
	if r.Total != 0 || len(r.Skipped) != 0 {
		t.Errorf("the filter was left out: %+v", r)
	}
	k.form("minutes", `[{"key":"meeting","label":"Meeting","type":"text"},{"key":"place","label":"Place","type":"text"}]`)
	d, err := k.s.DiffFor(k.ctx, designer, one.ID, scoreFlow(k).ID)
	k.ok(err)
	if !saidIn(d.Said, "Forms", "minutes › Place", "Question added", "", "") {
		t.Errorf("not told: %+v", d.Said)
	}
}

// The organisation of a case taken from a hidden field is hidden in a list too.
func TestListKeepsOrganisation(t *testing.T) {
	r := dashSetup(t)
	if err := r.s.S.PutOrg(r.ctx, &store.Organization{Code: "d1", Name: "Department 1", Active: true}); err != nil {
		t.Fatal(err)
	}
	v, _ := r.s.S.GetVersion(r.ctx, "bud-1")
	for i := range v.Model.Data {
		if f := &v.Model.Data[i]; f.Key == "agency" {
			f.CaseOrganization, f.HiddenFor = true, []string{"outsider"}
		}
	}
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	c := r.add("bud", "2026-12-02", "", map[string]any{"agency": "d1"})
	c.Organization = "d1"
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	w := list("number organisation")
	w.Asks = []string{"organisation"}
	for role, want := range map[string]any{app.RoleSupervisor: "Department 1", "outsider": nil} {
		by := app.Actor{ID: "x", Roles: []string{role}}
		a := r.table(by, app.ListAsk{WorkView: w, Band: true})
		if a.Total != 1 || a.Rows[0].Cells[1] != want || len(a.Asks[0].Choices) != map[bool]int{true: 1}[want != nil] {
			t.Errorf("%s: %+v %+v", role, a.Rows, a.Asks)
		}
		if a = r.table(by, app.ListAsk{WorkView: w, More: rule("organisation", "in", "d1")}); (a.Total == 1) != (want != nil) {
			t.Errorf("%s: a filter finds %d", role, a.Total)
		}
	}
}

// Every choice stands for other cases, says which, and finds those it came from.
func TestListChoicesTellTheTruth(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-04", "", map[string]any{"result": "yes", "flag": true, "amount": 1500000.0})
	r.add("bud", "2026-12-03", "", map[string]any{"result": "Paid", "flag": false})
	r.add("buy", "2026-12-02", "", map[string]any{"result": "yes"})
	v := list("number")
	for key, want := range map[string]string{
		"stage":       "stage=Asked / Ordered:3",
		"data.result": "Paid,yes=Paid / Approved:3", // two choices that turn out to be one
		"data.flag":   "true=ใช่:1 false=ไม่ใช่:1",
		"data.amount": "1500000=1500000:1",
	} {
		v.Asks = []string{key}
		var got []string
		for _, c := range r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}).Asks[0].Choices {
			got = append(got, fmt.Sprintf("%s=%s:%d", c.Value, c.Label, r.table(dashBoss, app.ListAsk{WorkView: v, More: rule(key, "in", c.Value)}).Total))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %s, not %s", key, strings.Join(got, " "), want)
		}
	}
	if a := r.table(dashBoss, app.ListAsk{WorkView: v, More: rule("data.amount", "ne", "1500000")}); a.Total != 2 {
		t.Errorf("another amount than a million and a half: %d", a.Total)
	}
}

// A band about a list of an app counts the cases of that app, for its builder too.
func TestBandOfAnAppList(t *testing.T) {
	r := dashSetup(t)
	c := r.add("bud", "2026-12-01", "", nil)
	c.App = "shop"
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-12-02", "", nil)
	other := list("number")
	other.ID, other.Kind = "lst-all", app.KindCases
	if err := r.s.S.PutApp(r.ctx, &store.App{Key: "shop", Status: "draft", Draft: store.AppContent{Name: store.Text{Th: "Shop"}, Parts: []store.AppPart{{Process: "bud"}}, Lists: []store.WorkView{other}}}); err != nil {
		t.Fatal(err)
	}
	v := list("number")
	v.Summary = &store.ViewSummary{Of: "lst-all"}
	a := r.table(app.Actor{ID: "adm", Roles: []string{app.RoleAdmin, app.RoleDesigner}}, app.ListAsk{WorkView: v, Band: true})
	if a.Band == nil || a.Band.Count != 1 {
		t.Fatalf("%+v", a.Band)
	}
}

// The total of a table column is as exact in a file as in a dashboard.
func TestTableTotalsAlikeEverywhere(t *testing.T) {
	r := dashSetup(t)
	four := 4
	price := []store.DataField{{Key: "price", Label: "Price", Type: "money", Decimals: &four}}
	m := &store.CaseModel{Data: []store.DataField{{Key: "lines", Label: "Lines", Type: "list", Columns: price},
		{Key: "lots", Label: "Lots", Type: "list", Columns: []store.DataField{{Key: "lines", Label: "Lines", Type: "list", Columns: price}}}}}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "bud-1", ProcessKey: "bud", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	lines := []any{map[string]any{"price": 10.0001}, map[string]any{"price": 2.3455}}
	r.add("bud", "2026-12-01", "", map[string]any{"lines": lines, "lots": []any{map[string]any{"lines": lines}}})
	r.want("a dashboard", store.Widget{Type: "cases", Process: "bud", Columns: []string{"data.lines.price"}}, app.DashFilter{Days: 30}, "[[Nc1 c1 12.3456 c1]]")
	r.want("a table in a row", store.Widget{Type: "cases", Process: "bud", Rows: "data.lots", Columns: []string{"data.lots.lines.price"}}, app.DashFilter{Days: 30}, "[[Nc1 c1 12.3456 c1]]")
	for _, process := range []string{"bud", ""} {
		x, _, err := r.s.CaseList(r.ctx, dashBoss, app.CaseListFilter{Process: process, Columns: []string{"data.lines.price"}})
		if err != nil || len(x.Rows) != 1 || fmt.Sprint(x.Rows[0][0]) != "12.3456" || x.Decimals[0] != 4 {
			t.Errorf("a file about %q: %+v %v", process, x, err)
		}
	}
}

// A file about all case types cuts no figure of the one that is most exact.
func TestFileOfAllTypesKeepsDecimals(t *testing.T) {
	r := dashSetup(t)
	for key, dec := range map[string]int{"bud": 1, "buy": 4} {
		m := &store.CaseModel{Data: []store.DataField{{Key: "amount", Label: "Amount", Type: "money", Decimals: &dec}}}
		if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: key + "-1", ProcessKey: key, No: 1, Status: store.Published, Model: m}); err != nil {
			t.Fatal(err)
		}
	}
	for process, want := range map[string]int{"": 4, "bud": 1, "buy": 4} {
		x, _, err := r.s.CaseList(r.ctx, dashBoss, app.CaseListFilter{Process: process, Columns: []string{"data.amount"}})
		if err != nil || x.Decimals[0] != want {
			t.Errorf("a file about %q: %+v %v", process, x, err)
		}
	}
}

// Whoever may open a case only because they worked on it gets its figures too.
func TestDocumentOfACaseForWhoWorkedOnIt(t *testing.T) {
	k, v := headKit(t, nil)
	publish(t, k.s, k.ctx, v.ID)
	ann, bob := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"checker"}}
	c, other := k.start(ann, "plan", nil), k.start(ann, "plan", nil)
	k.ok(k.do(ann, c.ID, "fill", map[string]any{"agency": "Office A", "cost": 5.0}))
	k.ok(k.do(bob, c.ID, "check", nil))
	k.ok(second(k.s.SaveAccessPolicy(k.ctx, sysAdmin, &store.AccessPolicy{Role: "checker", Entries: []store.AccessEntry{{Target: "case:plan", Level: "none"}}})))
	if x := k.s.Access(k.ctx, bob, k.get(c.ID)); x.Level != "view" {
		t.Fatalf("%+v", x)
	}
	r := &store.ReportTemplate{ID: "one-case", Name: "Summary", Kind: "document", Lang: "en", Blocks: []store.ReportBlock{{Type: "data", Data: &store.Widget{Type: "cases", Title: "Cases", Process: "plan"}}}}
	d, err := app.CaseDocForTest(k.s, k.ctx, bob, r, k.get(c.ID))
	k.ok(err)
	if said := js(d.Blocks); !strings.Contains(said, c.Number) || strings.Contains(said, other.Number) {
		t.Error(said)
	}
}
