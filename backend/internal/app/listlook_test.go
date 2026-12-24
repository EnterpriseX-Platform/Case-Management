package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// grants is a case type with amounts in million and four decimals.
func grants(t *testing.T) *dashRun {
	r := dashSetup(t)
	four := 4
	if err := r.s.S.PutProcess(r.ctx, &store.ProcessDef{Key: "grant", Name: "Grants"}); err != nil {
		t.Fatal(err)
	}
	m := &store.CaseModel{Stages: []store.Stage{{Key: "write", Name: "Writing", StageLook: store.StageLook{Color: "8"}}, {Key: "check", Name: "Checking", StageLook: store.StageLook{Color: "1"}},
		{Key: "refused", Name: "Refused", Kind: "alternate"}, {Key: "done", Name: "Done", Kind: "resolution", StageLook: store.StageLook{Color: "3"}}},
		Data: []store.DataField{{Key: "sum", Label: "Sum", Type: "money", Decimals: &four, Unit: "million"}, {Key: "org", Label: "Agency", Type: "text"},
			{Key: "sent", Label: "Sent", Type: "date"}, {Key: "times", Label: "Times", Type: "number"}}}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "grant-1", ProcessKey: "grant", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	for i, x := range []struct {
		stage, status string
		sum           float64
		vars          map[string]any
	}{{"write", "running", 0.12345, nil}, {"check", "running", 1.00004, map[string]any{"sent": "2026-10-09", "times": 2.0}}, {"check", "running", 2, nil},
		{"done", "completed", 3.0001, nil}, {"done", "cancelled", 4, nil}, {"refused", "completed", 5, nil}} {
		c := r.add("grant", fmt.Sprintf("2026-10-%02d", i+1), "", map[string]any{"sum": x.sum, "org": fmt.Sprintf("O%d", i+1)})
		for k, v := range x.vars {
			c.Instance.Vars[k] = v
		}
		c.Stage, c.Status = x.stage, x.status
		if err := r.s.S.PutCase(r.ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func bandText(b *app.ListBand) string {
	if b == nil {
		return "none"
	}
	out := fmt.Sprint(b.Count, " ", b.Sum)
	if b.Part != nil {
		out += fmt.Sprint(" part ", b.Part.Count, " ", b.Part.Sum)
	}
	for _, g := range b.Groups {
		out += fmt.Sprintf(" | %s%s %s %d %v", g.Label, map[bool]string{true: "(" + g.Key + ")"}[g.Label.String() == ""], g.Color, g.Count, g.Sum)
	}
	return out
}

func TestListKeepsDecimalsAndUnit(t *testing.T) {
	r := grants(t)
	v := list("number data.sum")
	v.Filters, v.SortBy = rule("processKey", "eq", "grant"), "number"
	a := r.table(dashBoss, app.ListAsk{WorkView: v})
	c := a.Columns[1]
	if c.Decimals == nil || *c.Decimals != 4 || c.Unit != "million" || a.Sums["data.sum"] != 15.1236 {
		t.Fatalf("%+v %v", c, a.Sums)
	}
	if a.Columns[0].Unit != "" || a.Band != nil || a.Card != nil || a.Parts != nil || a.Rows[0].Parts != nil {
		t.Fatal("a plain list says more than before")
	}
	b, _ := json.Marshal(a.View)
	if s := string(b); !strings.Contains(s, `"columns":["number","data.sum"]`) || strings.Contains(s, "empty") || strings.Contains(s, "look") {
		t.Fatalf("a plain list is written differently: %s", s)
	}
	v.GroupBy = "stage"
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); a.Groups[0].Sums["data.sum"] != 0.1235 {
		t.Fatalf("groups are rounded to two: %+v", a.Groups[0])
	}
	// a list of several case types whose amounts are not in the same unit has none
	v = list("data.amount data.sum")
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); a.Columns[0].Unit != "" || a.Columns[1].Unit != "million" {
		t.Fatalf("%+v", a.Columns)
	}

	// a case type that names no decimals keeps its two beside one that has none
	zero := 0
	whole := &store.CaseModel{Data: []store.DataField{{Key: "amount", Label: "Amount", Type: "money", Decimals: &zero}, {Key: "times", Label: "Times", Type: "number", Decimals: &zero}}}
	if err := r.s.S.PutProcess(r.ctx, &store.ProcessDef{Key: "whole", Name: "Whole"}); err != nil {
		t.Fatal(err)
	}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "whole-1", ProcessKey: "whole", No: 1, Status: store.Published, Model: whole}); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-10-01", "", map[string]any{"amount": 100.25})
	r.add("bud", "2026-10-02", "", map[string]any{"amount": 0.5})
	r.add("whole", "2026-10-03", "", map[string]any{"amount": 7.0})
	mixed := app.New(r.s.S, nil, []byte("x")) // it knows the new case type at once
	for types, want := range map[string]string{"bud,whole": "2 107.75", "whole": "0 7", "bud": "- 100.75"} {
		v = list("data.amount data.times")
		v.Filters = rule("processKey", "in", types)
		a, err := mixed.CaseTable(r.ctx, dashBoss, app.ListAsk{WorkView: v})
		if err != nil {
			t.Fatal(err)
		}
		dec := "-"
		if d := a.Columns[0].Decimals; d != nil {
			dec = fmt.Sprint(*d)
		}
		if got := fmt.Sprint(dec, " ", a.Sums["data.amount"]); got != want {
			t.Errorf("%s: %s, not %s", types, got, want)
		}
	}
	v = list("data.times")
	v.Filters = rule("processKey", "in", "grant,whole")
	if a, _ := mixed.CaseTable(r.ctx, dashBoss, app.ListAsk{WorkView: v}); a.Columns[0].Decimals != nil {
		t.Error("numbers of a case type that names no decimals are cut")
	}

	v = store.WorkView{Name: "x", Columns: []store.ViewColumn{{Key: "number", Under: []string{"data.org"}}, {Key: "data.sum"}}, Filters: rule("processKey", "eq", "grant"), SortBy: "number"}
	f, err := r.s.ExportList(r.ctx, dashBoss, app.ListAsk{WorkView: v}, "xlsx", app.ListPrint{Title: "T"})
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxPart(t, f.Data, "xl/worksheets/sheet1.xml")
	for _, want := range []string{"<v>0.12345</v>", "<v>15.1236</v>", "Agency", "Sum (million)", ">O1<"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("the file has no %s", want)
		}
	}
	if s := xlsxPart(t, f.Data, "xl/styles.xml"); !strings.Contains(s, "#,##0.0000") {
		t.Error("the file does not show four decimals")
	}
}

func xlsxPart(t *testing.T, data []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	return string(b)
}

func TestListCards(t *testing.T) {
	r := grants(t)
	var v store.WorkView
	if err := json.Unmarshal([]byte(`{"name":"x","columns":["number",{"key":"title","under":["data.org","data.times"]},"data.sum"],"sortBy":"number","look":"cards",
		"filters":[{"field":"processKey","op":"eq","value":"grant"}]}`), &v); err != nil {
		t.Fatal(err)
	}
	a := r.table(dashBoss, app.ListAsk{WorkView: v})
	if a.Card == nil || a.Card.Title != "title" || a.Card.Figure != "data.sum" || a.Card.State != "stage" || a.View.Card != nil {
		t.Fatalf("a card without places: %+v", a.Card)
	}
	if fmt.Sprint(a.Columns[1].Under) != "[data.org data.times]" || a.Rows[1].Parts["data.org"] != "O2" || a.Rows[1].Parts["data.times"] != 2.0 {
		t.Fatalf("%+v %+v", a.Columns[1], a.Rows[1].Parts)
	}
	if a.Rows[1].Parts["stage"] != "Checking" || a.Rows[1].Tones["stage"] != "1" {
		t.Fatalf("%+v", a.Rows[1])
	}
	b, _ := json.Marshal(v.Columns)
	if string(b) != `["number",{"key":"title","under":["data.org","data.times"]},"data.sum"]` {
		t.Fatalf("columns %s", b)
	}

	v.Card = &store.ViewCard{Title: "data.org", State: "summary", Date: "data.sent"}
	v.Summary = &store.ViewSummary{Groups: []store.ViewPart{{Label: store.Text{Th: "กลับ", En: "Back"}, Color: "4", Where: rule("data.times", "gt", "1")}}}
	a = r.table(dashBoss, app.ListAsk{WorkView: v})
	if a.Band != nil {
		t.Fatal("a band nobody asked for")
	}
	if a.Rows[1].State.Label.En != "Back" || a.Rows[1].State.Color != "4" || a.Rows[0].State.Key != "other" {
		t.Fatalf("%+v %+v", a.Rows[1].State, a.Rows[0].State)
	}
	if a.Rows[1].Parts["data.sent"] != "2026-10-09" || a.Rows[1].Day != "" || a.Rows[0].Day != "2026-10-01" {
		t.Fatalf("the day it was sent, else opened: %+v %+v", a.Rows[1], a.Rows[0])
	}
	// a column of the same field does not claim that day as the one it was sent
	v.Columns = store.Cols("number", "data.sent")
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); a.Rows[0].Cells[1] != nil || a.Rows[0].Parts["data.sent"] != nil || a.Rows[0].Day != "2026-10-01" {
		t.Fatalf("%+v", a.Rows[0])
	}
}

func TestListBand(t *testing.T) {
	r := grants(t)
	v := list("number data.sum")
	v.Filters = rule("processKey", "eq", "grant")
	v.Summary = &store.ViewSummary{Figure: "data.sum", By: "stage", Part: &store.ViewPart{Label: store.Text{Th: "Passed"}, Where: append(rule("stage", "eq", "done"), rule("status", "ne", "cancelled")...)}}
	stages := "6 15.1236 part 1 3.0001 | Writing 8 1 0.1235 | Checking 1 2 3 | Refused  1 5 | Done 3 1 3.0001 | (cancelled) 6 1 4"
	if got := bandText(r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}).Band); got != stages {
		t.Errorf("by stage: %s", got)
	}
	// what the reader looks for narrows the list, not the band
	a := r.table(dashBoss, app.ListAsk{WorkView: v, Band: true, More: rule("stage", "eq", "check")})
	if a.Total != 2 || bandText(a.Band) != stages || *a.Band.Figure.Decimals != 4 {
		t.Errorf("with a filter: %d %s", a.Total, bandText(a.Band))
	}
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, Band: true, Find: "Nc3"}); a.Total != 1 || bandText(a.Band) != stages {
		t.Errorf("with words: %d %s", a.Total, bandText(a.Band))
	}
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, Band: true, Only: true}); a.Band != nil {
		t.Error("a number brings the band along")
	}
	// a group and a part still without a condition, as the builder makes them, have no cases
	v.Summary.By, v.Summary.Part = "", &store.ViewPart{Label: store.Text{Th: "New"}}
	v.Summary.Groups = []store.ViewPart{{Label: store.Text{Th: "New"}}}
	if got := bandText(r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}).Band); got != "6 15.1236 part 0 0 | (other)  6 15.1236" {
		t.Errorf("without conditions: %s", got)
	}
	v.Kind = app.KindCases
	if _, err := r.s.SaveView(r.ctx, dashBoss, &v); err != nil {
		t.Errorf("a list half made cannot be saved: %v", err)
	}
	v.ID, v.Summary.Part = "", nil
	v.Summary.Groups = []store.ViewPart{{Label: store.Text{Th: "None"}, Where: rule("stage", "eq", "nowhere")}, {Label: store.Text{Th: "Check"}, Where: rule("stage", "eq", "check")}, {Label: store.Text{Th: "First fits"}, Where: rule("stage", "in", "check,write")}}
	if got := bandText(r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}).Band); got != "6 15.1236 | Check  2 3 | First fits  1 0.1235 | (other)  3 12.0001" {
		t.Errorf("groups: %s", got)
	}

	// the band of another list, saved and open to the reader
	all := list("number")
	all.Name, all.Kind, all.Filters, all.Shared = "All", app.KindCases, rule("processKey", "eq", "grant"), true
	saved, err := r.s.SaveView(r.ctx, dashBoss, &all)
	if err != nil {
		t.Fatal(err)
	}
	v.Summary = &store.ViewSummary{Of: saved.ID}
	v.Filters = append(v.Filters, rule("stage", "eq", "nowhere")...)
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}); a.Total != 0 || bandText(a.Band) != "6 0" {
		t.Errorf("of another list: %d %s", a.Total, bandText(a.Band))
	}
	// its figures are written as its own case types have them
	v.Filters, v.Summary.Figure = rule("processKey", "eq", "bud"), "data.sum"
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}); bandText(a.Band) != "6 15.1236" || a.Band.Figure.Unit != "million" {
		t.Errorf("of another case type: %s %+v", bandText(a.Band), a.Band.Figure)
	}
	v.Summary.Of = "gone"
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}); a.Band != nil {
		t.Error("a band of a list that is not there")
	}
}

func TestListRowOffersOwnWork(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"clerk"}, "off": {"officer"}})
	k.form("f", `[{"key":"a","label":"A","type":"text"}]`)
	k.publish("p", flow(`<userTask id="t" name="Fill" cm:role="officer" cm:form="f"/>`), nil)
	c := k.start(app.Actor{ID: "ann", Roles: []string{"clerk"}}, "p", nil)
	v := list("number")
	v.Act = &store.ViewAct{Label: store.Text{Th: "ทำ"}}
	act := func(by app.Actor) string {
		a, err := k.s.CaseTable(k.ctx, by, app.ListAsk{WorkView: v})
		k.ok(err)
		if len(a.Rows) != 1 {
			t.Fatalf("%s sees %d", by.ID, len(a.Rows))
		}
		return a.Rows[0].Act
	}
	w := k.work(c.ID, "t")[0]
	if act(app.Actor{ID: "off", Roles: []string{"officer"}}) != w.ID {
		t.Error("no button for who may take the work")
	}
	if act(app.Actor{ID: "ann", Roles: []string{"clerk"}}) != "" || act(sysAdmin) != "" {
		t.Error("a button for somebody else's work")
	}
	_, err := k.s.Claim(k.ctx, app.Actor{ID: "off", Roles: []string{"officer"}}, w.ID)
	k.ok(err)
	if act(app.Actor{ID: "off", Roles: []string{"officer"}}) != w.ID {
		t.Error("no button for one's own work")
	}
}

// asked counts the questions to the store that a row must not cost.
type asked struct {
	store.Store
	n, v int // v: only versions
}

func (a *asked) GetWork(ctx context.Context, id string) (*store.Work, error) {
	a.n++
	return a.Store.GetWork(ctx, id)
}
func (a *asked) GetCase(ctx context.Context, id string) (*store.Case, error) {
	a.n++
	return a.Store.GetCase(ctx, id)
}
func (a *asked) ListWork(ctx context.Context, f store.WorkFilter) ([]*store.Work, error) {
	a.n++
	return a.Store.ListWork(ctx, f)
}
func (a *asked) ListQueues(ctx context.Context) ([]*store.Queue, error) {
	a.n++
	return a.Store.ListQueues(ctx)
}
func (a *asked) GetVersion(ctx context.Context, id string) (*store.Version, error) {
	a.n++
	a.v++
	return a.Store.GetVersion(ctx, id)
}
func (a *asked) GetBindings(ctx context.Context, id string) ([]store.Binding, error) {
	a.n++
	return a.Store.GetBindings(ctx, id)
}

// The button keeps to the rules of the step, and many rows cost no more
// questions to the database than one.
func TestListWorkOfManyRows(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"clerk"}, "eve": {"clerk"}})
	k.form("f", `[{"key":"a","label":"A","type":"text"}]`)
	apart := &store.Routing{Mode: "role", NotSame: []string{"requester", "previous"}}
	k.publish("p", flow(`<userTask id="t" name="Fill" cm:role="clerk" cm:form="f"/>`, `<userTask id="u" name="Check" cm:role="clerk" cm:form="f"/>`), nil,
		store.Binding{NodeID: "u", UI: "form", FormKey: "f", Role: "clerk", Route: apart})
	clerk := func(id string) app.Actor { return app.Actor{ID: id, Roles: []string{"clerk"}} }
	count := &asked{Store: k.s.S}
	s := app.New(count, nil, []byte("x"))
	v := list("number stage data.a")
	v.Act = &store.ViewAct{Label: store.Text{Th: "ทำ"}}
	see := func(id string) (acts, questions int) {
		_, err := s.CaseTable(k.ctx, clerk(id), app.ListAsk{WorkView: v}) // what is kept between requests is there now
		k.ok(err)
		count.n = 0
		a, err := s.CaseTable(k.ctx, clerk(id), app.ListAsk{WorkView: v})
		k.ok(err)
		for _, r := range a.Rows {
			if r.Act != "" {
				acts++
			}
		}
		return acts, count.n
	}
	next := func(n int) {
		for range n {
			c := k.start(clerk("ann"), "p", nil)
			k.ok(k.do(clerk("bob"), c.ID, "t", map[string]any{"a": "1"}))
		}
	}
	next(1)
	_, one := see("eve")
	next(7)
	acts, many := see("eve")
	if acts != 8 || many != one {
		t.Errorf("%d buttons; %d questions for one row, %d for eight", acts, one, many)
	}
	if a, _ := see("ann"); a != 0 {
		t.Error("a button for who asked")
	}
	if a, _ := see("bob"); a != 0 {
		t.Error("a button for who did the step before")
	}
}

// A pack holds every list its lists count, else it could not be imported.
func TestPackHasTheListsThatAreCounted(t *testing.T) {
	r := twoApps(t)
	save := func(name string, sum *store.ViewSummary, card *store.ViewCard) string {
		v := list("title")
		v.Name, v.Kind, v.Shared, v.Summary, v.Card = name, app.KindCases, true, sum, card
		got, err := r.s.SaveView(r.ctx, admin, &v)
		if err != nil {
			t.Fatal(err)
		}
		return got.ID
	}
	all := save("All", nil, nil)
	inbox := save("Inbox", &store.ViewSummary{By: "stage", Of: all}, nil)
	lost := save("Lost", &store.ViewSummary{By: "stage", Of: "gone"}, &store.ViewCard{State: "summary"})
	col := func(ref string) any { return map[string]any{"widget": "list", "ref": ref} }
	page := store.Screen{Key: "nums", Name: "N", Kind: "portal", Layout: map[string]any{"rows": []any{map[string]any{"cols": []any{col(inbox), col(lost)}}}}}
	if _, err := r.s.PutScreen(r.ctx, designer, page); err != nil {
		t.Fatal(err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	d := a.Draft
	d.Menu = append(d.Menu, store.AppMenu{Key: "p", Label: store.Text{Th: "หน้า"}, Kind: "page", Ref: "nums"})
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); err != nil {
		t.Fatal(err)
	}
	pack, _, err := r.s.ExportWholeApp(r.ctx, admin, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	var af app.AppFile
	if err := json.Unmarshal([]byte(xlsxPart(t, pack, "app.json")), &af); err != nil {
		t.Fatal(err)
	}
	other := app.New(newStore(t), nil, []byte("x"))
	got, err := other.ImportAppDraft(r.ctx, admin, &app.AppFile{Key: "alpha", Content: store.AppContent{Name: af.Content.Name, Lists: af.Content.Lists}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bands := map[string]string{}
	for _, v := range got.Draft.Lists {
		bands[v.Name] = "none"
		if v.Summary != nil {
			bands[v.Name] = v.Summary.Of
		}
	}
	if fmt.Sprint(bands) != fmt.Sprint(map[string]string{"All": "none", "Inbox": all, "Lost": "none"}) {
		t.Errorf("%v", bands)
	}
}

func TestListLookIsChecked(t *testing.T) {
	r := grants(t)
	for what, bad := range map[string]func(v *store.WorkView){
		"look":   func(v *store.WorkView) { v.Look = "tiles" },
		"under":  func(v *store.WorkView) { v.Columns[0].Under = []string{"nothing"} },
		"card":   func(v *store.WorkView) { v.Card = &store.ViewCard{Tile: "nothing"} },
		"state":  func(v *store.WorkView) { v.Card = &store.ViewCard{State: "summary"} },
		"act":    func(v *store.WorkView) { v.Act = &store.ViewAct{} },
		"sort":   func(v *store.WorkView) { v.Sorts = []store.ViewSort{{Key: "title", Dir: "up"}} },
		"by":     func(v *store.WorkView) { v.Summary = &store.ViewSummary{By: "status"} },
		"figure": func(v *store.WorkView) { v.Summary = &store.ViewSummary{Figure: "nothing"} },
		"colour": func(v *store.WorkView) {
			v.Summary = &store.ViewSummary{Groups: []store.ViewPart{{Label: store.Text{Th: "x"}, Color: "9", Where: rule("title", "filled", "")}}}
		},
	} {
		v := list("title")
		v.Kind = app.KindCases
		bad(&v)
		if _, err := r.s.SaveView(r.ctx, dashBoss, &v); err == nil {
			t.Errorf("%s: a list nobody could draw is kept", what)
		}
	}
}

func TestListTileHasShortWords(t *testing.T) {
	r := grants(t)
	v := list("title")
	v.Filters, v.SortBy, v.Look = rule("processKey", "eq", "grant"), "number", "cards"
	v.Card = &store.ViewCard{Tile: "data.org", TileWords: map[string]store.Text{"O2": {Th: "สอง", En: "Two"}}}
	a := r.table(dashBoss, app.ListAsk{WorkView: v})
	if a.Rows[1].Tile.En != "Two" || a.Rows[0].Tile.String() != "" || a.Rows[0].Parts["data.org"] != "O1" {
		t.Fatalf("%+v %+v", a.Rows[0], a.Rows[1])
	}
}

// The work list tells about the case of every piece of work; the rules of its
// case type are read once.
func TestWorkOfManyCases(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"clerk"}})
	k.form("f", `[{"key":"a","label":"A","type":"text"}]`)
	k.publish("p", flow(`<userTask id="t" name="Fill" cm:role="clerk" cm:form="f"/>`), nil)
	ann, bob := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"clerk"}}
	count := &asked{Store: k.s.S}
	s := app.New(count, nil, []byte("x"))
	see := func() (int, int) {
		ws, err := s.Inbox(k.ctx, bob, false)
		k.ok(err)
		count.v = 0
		return len(s.WithCaseData(k.ctx, bob, ws, []string{"a"})), count.v
	}
	k.start(ann, "p", nil)
	_, one := see()
	for range 5 {
		k.start(ann, "p", nil)
	}
	if n, many := see(); n != 6 || many-one > 5 { // one more a case: for the name of its stage
		t.Errorf("%d pieces of work; versions read %d times for one, %d for six", n, one, many)
	}
}
