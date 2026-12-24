package app_test

// The register of lists, and choices and first values taken from it.

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func entry(code, label, parent string) app.EntryChange {
	return app.EntryChange{Now: &app.ListEntry{Code: code, Label: label, Parent: parent}}
}

func mustEntries(t *testing.T, s *app.Service, ctx context.Context, by app.Actor, key string, cs ...app.EntryChange) {
	t.Helper()
	r, err := s.SaveEntries(ctx, by, key, cs)
	if err != nil || len(r.Problems) > 0 {
		t.Fatalf("%s: %+v %v", key, r, err)
	}
}

// twoLists makes provinces, and districts that belong to them and bring a budget.
func twoLists(t *testing.T, s *app.Service, ctx context.Context) {
	t.Helper()
	if _, err := s.SaveList(ctx, sysAdmin, "province", "", app.List{Name: "จังหวัด"}); err != nil {
		t.Fatal(err)
	}
	mustEntries(t, s, ctx, sysAdmin, "province", entry("10", "กรุงเทพ", ""), entry("50", "เชียงใหม่", ""))
	if _, err := s.SaveList(ctx, sysAdmin, "district", "", app.List{Name: "อำเภอ", Parent: "province", Valid: "year",
		Columns: []app.ListColumn{{Key: "budget", Name: "งบ", Type: "number"}}}); err != nil {
		t.Fatal(err)
	}
	ds := []app.EntryChange{entry("1001", "พระนคร", "10"), entry("1002", "ดุสิต", "10"), entry("5001", "แม่ริม", "50"), entry("5002", "เก่าแล้ว", "50")}
	ds[0].Now.Values = map[string]any{"budget": "1,000"}
	ds[1].Now.Values = map[string]any{"budget": 2000.0}
	ds[3].Now.To = "2560" // the budget year 2017
	mustEntries(t, s, ctx, sysAdmin, "district", ds...)
}

func TestListRegister(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	twoLists(t, s, ctx)
	other := store.WithTenant(ctx, "other-"+fmt.Sprint(time.Now().UnixNano()))
	if ls, err := s.Lists(other, sysAdmin); err != nil || len(ls) != 0 {
		t.Fatalf("another organisation sees the lists: %v %v", ls, err)
	}
	if _, err := s.Choices(other, designer, "province", app.ChoiceAsk{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another organisation gets the choices: %v", err)
	}
	// who may do what
	if _, err := s.Entries(ctx, clerk, "province", app.EntryFilter{}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a clerk opens the register: %v", err)
	}
	if _, err := s.SaveEntries(ctx, designer, "province", []app.EntryChange{entry("90", "x", "")}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a builder who is no keeper changes entries: %v", err)
	}
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: clerk.ID, Name: "Clerk", Active: true})
	l, _ := s.List(ctx, sysAdmin, "province")
	in := *l.List
	in.Keepers = []string{clerk.ID}
	l, err := s.SaveList(ctx, sysAdmin, "province", l.Rev, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEntries(t, s, ctx, clerk, "province", entry("90", "สงขลา", ""))
	if a, _ := s.MyAccess(ctx, clerk); a.Areas["lists"] == "" {
		t.Error("a keeper finds no way to the lists")
	}
	if _, err := s.SaveList(ctx, clerk, "province", l.Rev, in); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a keeper changes how the list is made: %v", err)
	}
	if _, err := s.SaveList(ctx, sysAdmin, "province", l.Rev, in); err == nil {
		t.Error("an old copy of the list was saved over a newer one")
	}
	// all or nothing, each problem at its line
	r, err := s.SaveEntries(ctx, sysAdmin, "district", []app.EntryChange{entry("1003", "ใหม่", "10"), entry("a b", "", "10"), entry("X1", "y", "99"), entry("1001", "z", "10")})
	if err != nil || len(r.Problems) != 3 || r.Problems[0].Row != 1 {
		t.Fatalf("problems: %+v %v", r, err)
	}
	p, _ := s.Entries(ctx, sysAdmin, "district", app.EntryFilter{})
	if p.Total != 4 || p.Parents["10"] != "กรุงเทพ" || p.Items[0].Values["budget"] != 1000.0 {
		t.Fatalf("entries: %+v", p)
	}
	// a code is given to who does not think of one, and never changes
	mustEntries(t, s, ctx, sysAdmin, "district", entry("", "ไม่มีรหัส", "10"))
	was := p.Items[0]
	now := was
	now.Code, now.Label = "changed", "เขตพระนคร"
	mustEntries(t, s, ctx, sysAdmin, "district", app.EntryChange{Was: &was, Now: &now})
	if p, _ = s.Entries(ctx, sysAdmin, "district", app.EntryFilter{Q: "พระนคร"}); p.Total != 1 || p.Items[0].Code != "1001" {
		t.Fatalf("after the change: %+v", p)
	}
	if r, _ := s.SaveEntries(ctx, sysAdmin, "district", []app.EntryChange{{Was: &was, Now: &now}}); len(r.Problems) != 1 {
		t.Error("a line somebody else changed was overwritten")
	}
	pr, _ := s.Entries(ctx, sysAdmin, "province", app.EntryFilter{Q: "กรุงเทพ"})
	if r, _ := s.SaveEntries(ctx, sysAdmin, "province", []app.EntryChange{{Was: &pr.Items[0]}}); len(r.Problems) != 1 {
		t.Error("an entry others belong to was taken out")
	}
	if err := s.DeleteList(ctx, sysAdmin, "province"); err == nil {
		t.Error("a list another belongs to was deleted")
	}
	if _, err := s.OrderEntries(ctx, sysAdmin, "province", "", "90", "10"); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Choices(ctx, designer, "province", app.ChoiceAsk{}); c.Items[0].Code != "90" {
		t.Errorf("order: %+v", c.Items)
	}
	if _, err := s.OrderEntries(ctx, sysAdmin, "province", "label", "", ""); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Choices(ctx, designer, "province", app.ChoiceAsk{}); c.Items[0].Code != "10" || c.Items[1].Code != "50" { // เ counts after ช
		t.Errorf("Thai order: %+v", c.Items)
	}
	if as, _, err := s.ListChanges(ctx, sysAdmin, "province"); err != nil || len(as) < 5 {
		t.Errorf("audit: %d %v", len(as), err)
	}
}

func TestListImportChecksEachRow(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	twoLists(t, s, ctx)
	table := [][]string{{"รหัส", "ชื่อ", "อยู่ภายใต้", "งบ", "ใช้งาน", "ใช้ได้ถึง", "อื่น"},
		{"1001", "พระนคร", "10", "1500"},              // changed
		{"5001", "แม่ริม", "เชียงใหม่", "", "ใช้"},    // the same, the parent by its name
		{"7001", "ใหม่", "กรุงเทพ", "30", "", "2570"}, // new
		{"", "ไม่มีรหัส", "10"},                       // new, gets a code
		{"7002", "ผิด", "ไม่มี"},                      // no such parent
		{"7003", "ผิด", "10", "มาก"},                  // no number
		{"7001", "ซ้ำ", "10"},                         // twice
		{},
		{"7004", "", "10"}}
	r, err := s.ImportEntries(ctx, sysAdmin, "district", "a.csv", table, false, true)
	if err != nil || r.Created != 2 || r.Updated != 1 || r.Same != 1 || len(r.Refused) != 4 || r.Refused[0].Row != 6 || len(r.Unknown) != 1 {
		t.Fatalf("dry: %+v %v", r, err)
	}
	if p, _ := s.Entries(ctx, sysAdmin, "district", app.EntryFilter{}); p.Total != 4 {
		t.Fatal("looking at a file changed the list")
	}
	if _, err := s.ImportEntries(ctx, clerk, "district", "a.csv", table, false, false); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a clerk imports: %v", err)
	}
	if _, err = s.ImportEntries(ctx, sysAdmin, "district", "a.csv", table, false, false); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Entries(ctx, sysAdmin, "district", app.EntryFilter{Q: "7001"})
	if p.Total != 1 || p.Items[0].Parent != "10" || p.Items[0].To != "2027" {
		t.Fatalf("imported: %+v", p.Items)
	}
	if f, err := s.RefusedEntries(ctx, sysAdmin, "district", table); err != nil || len(f.Data) == 0 {
		t.Fatalf("refused rows: %v", err)
	}
	// what is exported can be read back and changes nothing
	f, err := s.ListTable(ctx, sysAdmin, "district", "csv", false)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(f.Data), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if r, err = s.ImportEntries(ctx, sysAdmin, "district", "b.csv", rows, false, true); err != nil || r.Same != 6 || r.Created+r.Updated+len(r.Refused) != 0 {
		t.Fatalf("its own export: %+v %v", r, err)
	}
	if _, err := s.ListTable(ctx, sysAdmin, "district", "xlsx", true); err != nil {
		t.Fatal(err)
	}
}

// listCase publishes a case type whose form takes its choices from the lists.
func listCase(t *testing.T, s *app.Service, ctx context.Context) {
	t.Helper()
	sel := func(key, typ string, from map[string]any, more ...any) map[string]any {
		m := map[string]any{"key": key, "label": key, "type": typ, "from": from}
		for i := 0; i+1 < len(more); i += 2 {
			m[more[i].(string)] = more[i+1]
		}
		return m
	}
	district := func(key string) map[string]any {
		return sel(key, "select", map[string]any{"list": "district", "within": "prov", "fill": map[string]any{"budget": "budget"}})
	}
	budget := map[string]any{"key": "budget", "label": "budget", "type": "number", "readOnly": true}
	form := store.Form{Key: "place", Name: "Place", Schema: map[string]any{"fields": []any{
		sel("prov", "select", map[string]any{"list": "province"}), district("dist"), budget,
		map[string]any{"key": "rows", "label": "rows", "type": "table", "columns": []any{sel("prov", "select", map[string]any{"list": "province"}), district("dist"), budget,
			map[string]any{"key": "note", "label": "note", "type": "text"}}},
		sel("some", "multiselect", map[string]any{"list": "province", "only": []any{"10"}}),
		sel("free", "select", map[string]any{"list": "province"}, "other", true),
		map[string]any{"key": "typed", "label": "typed", "type": "multiselect", "other": false, "options": []any{map[string]any{"value": "a", "label": "A"}}},
		map[string]any{"key": "who", "label": "who", "type": "text", "readOnly": true, "first": "person.name"},
		map[string]any{"key": "ministry", "label": "ministry", "type": "text", "readOnly": true, "first": "org.parentName"},
		map[string]any{"key": "region", "label": "region", "type": "text", "first": "org.attr:region"},
		map[string]any{"key": "no", "label": "no", "type": "text", "readOnly": true, "first": "case.number"},
	}}}
	if _, err := s.PutForm(ctx, designer, form); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "place", Name: "Place"}); err != nil {
		t.Fatal(err)
	}
	flow := `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/><userTask id="t" cm:role="clerk" cm:form="place"/><userTask id="t2" cm:role="clerk" cm:form="place"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="t"/><sequenceFlow id="2" sourceRef="t" targetRef="t2"/><sequenceFlow id="3" sourceRef="t2" targetRef="e"/></process></definitions>`
	v, _, err := s.CreateDraft(ctx, designer, "place", flow, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	// the case data names one of the fields as a plain choice: the form decides
	if _, err := s.PutModel(ctx, designer, v.ID, &app.CaseModel{Data: []store.DataField{{Key: "prov", Label: "Province", Type: "enum", Options: []store.Option{{Value: "old", Label: "Old"}}},
		{Key: "dist", Label: "District", Type: "enum", From: &store.ChoiceFrom{List: "district", Within: "prov"}}}}); err == nil {
		t.Fatal("a choice that depends on a typed one was accepted")
	}
	if _, err := s.PutModel(ctx, designer, v.ID, &app.CaseModel{Data: []store.DataField{{Key: "prov", Label: "Province", Type: "enum", Options: []store.Option{{Value: "old", Label: "Old"}}},
		{Key: "dist", Label: "District", Type: "enum", From: &store.ChoiceFrom{List: "district"}}}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
}

func TestChoicesFromLists(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	twoLists(t, s, ctx)
	listCase(t, s, ctx)
	_ = s.S.PutOrg(ctx, &store.Organization{Code: "M", Name: "กระทรวง", Active: true})
	_ = s.S.PutOrg(ctx, &store.Organization{Code: "D", Name: "กรม", Active: true, Parent: "M", Attrs: map[string]string{"region": "เหนือ"}})
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: clerk.ID, Name: "สมชาย", Active: true, Organization: "D"})

	if c, _ := s.Choices(ctx, designer, "district", app.ChoiceAsk{Within: true, In: []string{"50"}, Cols: []string{"budget"}}); len(c.Items) != 1 || c.Items[0].Code != "5001" {
		t.Fatalf("offered: %+v", c)
	}
	if c, _ := s.Choices(ctx, designer, "district", app.ChoiceAsk{Within: true}); len(c.Items) != 0 {
		t.Fatalf("offered before anything was chosen above: %+v", c)
	}
	if v := s.FirstValues(ctx, clerk, []string{"person.name", "org.parentName", "org.attr:region", "person.phone"}); len(v) != 3 || v["org.parentName"] != "กระทรวง" {
		t.Fatalf("first values: %+v", v)
	}

	boss := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin, "clerk"}}
	// values the form works out itself are not taken from who opens the case
	c, err := s.StartCase(ctx, boss, app.StartInput{ProcessKey: "place", Vars: map[string]any{"who": "somebody else", "budget": 9e9}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartCase(ctx, boss, app.StartInput{ProcessKey: "place", Vars: map[string]any{"dist": "nowhere"}}); err == nil {
		t.Error("a case was opened with a code that is in no list")
	}
	w := inbox(t, s, ctx, clerk, c.ID)[0]
	good := func() map[string]any {
		return map[string]any{"prov": "10", "dist": "1001", "budget": 5.0, "who": "forged", "ministry": "forged", "no": "forged",
			"rows": []any{map[string]any{"prov": "10", "dist": "1002", "budget": 7.0, "note": "x"}}, "free": "ที่อื่น", "typed": []any{"a"}, "some": []any{"10"}}
	}
	for name, bad := range map[string]map[string]any{
		"unknown":             {"dist": "9999"},
		"of another province": {"dist": "5001"},
		"no longer valid":     {"prov": "50", "dist": "5002"},
		"in a row":            {"rows": []any{map[string]any{"prov": "50", "dist": "1002"}}},
		"not offered":         {"some": []any{"50"}},
		"by hand":             {"some": []any{"10", "ที่อื่น"}},
		"typed, by hand":      {"typed": []any{"b"}},
		"no code":             {"dist": map[string]any{"x": 1.0}},
	} {
		d := good()
		for k, v := range bad {
			d[k] = v
		}
		if _, err := s.Complete(ctx, clerk, w.ID, d); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	if c, err = s.Complete(ctx, clerk, w.ID, good()); err != nil {
		t.Fatal(err)
	}
	v := c.Instance.Vars
	row := v["rows"].([]any)[0].(map[string]any)
	if v["budget"] != 1000.0 || row["budget"] != 2000.0 || v["who"] != "สมชาย" || v["ministry"] != "กระทรวง" || v["no"] != c.Number || v["free"] != "ที่อื่น" {
		t.Fatalf("worked out here: %+v", v)
	}
	if c.Labels["district"]["1002"] != "ดุสิต" || c.Labels["province"]["10"] != "กรุงเทพ" {
		t.Fatalf("names kept: %+v", c.Labels)
	}
	if s.Viewer(boss).Card(ctx, c).Labels != nil {
		t.Error("the names go out with the case, whoever asks")
	}

	// the entries are renamed, switched off, and worth something else now
	p, _ := s.Entries(ctx, sysAdmin, "district", app.EntryFilter{Parent: "10"})
	var cs []app.EntryChange
	for _, e := range p.Items {
		n := e
		n.Label, n.Off, n.Values = "เปลี่ยนชื่อ", true, map[string]any{"budget": 1.0}
		cs = append(cs, app.EntryChange{Was: &e, Now: &n})
	}
	mustEntries(t, s, ctx, sysAdmin, "district", cs...)
	c, _ = s.S.GetCase(ctx, c.ID)
	ver, _ := s.S.GetVersion(ctx, c.VersionID)
	fs := s.NamedFields(ctx, c, c.Instance.Vars, s.CaseFields(ctx, ver))
	if len(fs[1].Options) != 1 || fs[1].Options[0].Label != "พระนคร" {
		t.Errorf("an old case reads differently: %+v", fs[1].Options)
	}
	if fs := s.NamedFields(ctx, c, map[string]any{}, s.CaseFields(ctx, ver)); len(fs[1].Options) != 0 {
		t.Error("a hidden value is told by its name")
	}
	// what the case has already may stay; it may not be chosen anew
	w = inbox(t, s, ctx, clerk, c.ID)[0]
	d := good()
	d["rows"] = []any{map[string]any{"prov": "10", "dist": "1002", "budget": 2000.0, "note": "y"}, map[string]any{"prov": "10", "dist": "1001"}}
	if _, err := s.Complete(ctx, clerk, w.ID, d); err == nil {
		t.Error("a switched-off entry was chosen in a new row")
	}
	d["rows"] = []any{map[string]any{"prov": "10", "dist": "1002", "budget": 2000.0, "note": "y"}}
	if c, err = s.Complete(ctx, clerk, w.ID, d); err != nil {
		t.Fatal(err)
	}
	row = c.Instance.Vars["rows"].([]any)[0].(map[string]any)
	if c.Instance.Vars["budget"] != 1000.0 || row["budget"] != 2000.0 || row["note"] != "y" || c.Labels["district"]["1002"] != "ดุสิต" {
		t.Errorf("what was not chosen again changed: %+v %+v", c.Instance.Vars, c.Labels)
	}
	us, err := s.ListUses(ctx, designer, "district")
	if err != nil || !slices.ContainsFunc(us, func(u app.Use) bool { return u.Kind == "form" && u.Key == "place" }) {
		t.Errorf("where used: %+v %v", us, err)
	}
	if err := s.DeleteList(ctx, sysAdmin, "district"); err == nil {
		t.Error("a list in use was deleted")
	}
}

func TestLongListsAreQuick(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	if _, err := s.SaveList(ctx, sysAdmin, "long", "", app.List{Name: "Long"}); err != nil {
		t.Fatal(err)
	}
	table := [][]string{{"Code", "Name"}}
	for i := range 15000 {
		table = append(table, []string{fmt.Sprint("C", i), fmt.Sprint("Entry ", i)})
	}
	if r, err := s.ImportEntries(ctx, sysAdmin, "long", "x", table, false, false); err != nil || r.Created != 15000 {
		t.Fatalf("%+v %v", r, err)
	}
	at := time.Now()
	for i := range 50 {
		c, err := s.Choices(ctx, designer, "long", app.ChoiceAsk{Q: fmt.Sprint("entry 1499", i%10)})
		if err != nil || len(c.Items) != 1 {
			t.Fatalf("%+v %v", c, err)
		}
	}
	if d := time.Since(at); d > 5*time.Second {
		t.Errorf("50 searches took %v", d)
	}
	if c, _ := s.Choices(ctx, designer, "long", app.ChoiceAsk{}); !c.More || len(c.Items) != 50 {
		t.Error("a long list is offered whole, or cut without saying so")
	}
}

// TestNamesFromExcel: words pasted into a column become entries, by name or code.
func TestNamesFromExcel(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	twoLists(t, s, ctx)
	p, err := s.Choices(ctx, designer, "district", app.ChoiceAsk{Names: []string{" พระนคร ", "1002", "เก่าแล้ว", "ไม่มี"}, Limit: -1, Year: 2027})
	if err != nil || len(p.Items) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	var got []string
	for _, c := range p.Known {
		got = append(got, c.Code)
	}
	if !slices.Equal(got, []string{"1001", "1002"}) { // not the one that ended, not what is no entry
		t.Fatalf("%v", got)
	}
	p, _ = s.Choices(ctx, designer, "district", app.ChoiceAsk{Names: []string{"พระนคร", "ดุสิต"}, Only: []string{"1002"}, Limit: -1})
	if len(p.Known) != 1 || p.Known[0].Code != "1002" {
		t.Fatalf("the choices of the field are narrower: %+v", p.Known)
	}
}

// Who may ask a list for its choices, and which columns come with them.
func TestChoicesAreForWhoMeetsThem(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	twoLists(t, s, ctx)
	listCase(t, s, ctx)
	ask := app.ChoiceAsk{Codes: []string{"1001"}, Cols: []string{"budget"}, Limit: -1}
	get := func(by app.Actor) (any, error) {
		c, err := s.Choices(ctx, by, "district", ask)
		if err != nil || len(c.Known) != 1 {
			return nil, err
		}
		return c.Known[0].Values["budget"], nil
	}
	see := func(role string) {
		t.Helper()
		if _, err := s.SaveAccessPolicy(ctx, sysAdmin, &store.AccessPolicy{Role: role, Entries: []store.AccessEntry{{Target: "case:place", Level: "work"}}}); err != nil {
			t.Fatal(err)
		}
	}
	see("chief")
	if _, err := get(clerk); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("no form they may open asks for it", err)
	}
	c, err := s.StartCase(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, app.StartInput{ProcessKey: "place"})
	if err != nil {
		t.Fatal(err)
	}
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	given := *ws[0]
	given.Assignee, given.Status = "helper", store.WorkClaimed
	if err := s.S.PutWork(ctx, &given); err != nil {
		t.Fatal(err)
	}
	if v, err := get(app.Actor{ID: "helper", Roles: []string{"clerk"}}); err != nil || v == nil {
		t.Fatal("a step given to them asks for it", v, err)
	}
	see("clerk")
	if v, err := get(clerk); err != nil || v == nil {
		t.Fatal("a form they may open asks for it", v, err)
	}
	if v, err := get(designer); err != nil || v == nil {
		t.Fatal(v, err)
	}
	set := func(open *bool, give bool) {
		t.Helper()
		l, err := s.List(ctx, sysAdmin, "district")
		if err != nil {
			t.Fatal(err)
		}
		x := *l.List
		x.Open, x.Columns = open, slices.Clone(x.Columns)
		x.Columns = append(x.Columns, app.ListColumn{Key: "head", Name: "Head", Type: "text", Give: give})
		if _, err := s.SaveList(ctx, sysAdmin, "district", l.Rev, x); err != nil {
			t.Fatal(err)
		}
	}
	yes := true
	set(&yes, true) // open to all, and only another column is given away
	if v, err := get(clerk); err != nil || v != nil {
		t.Fatal(v, err)
	}
	if v, _ := get(designer); v == nil {
		t.Fatal("who looks after the list reads it whole")
	}
}

// Two forms of a case type can ask two lists under the same key: who fills
// them in gets the choices of both.
func TestListsUnderOneKey(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}})
	for _, l := range []string{"why1", "why2"} {
		_, err := k.s.SaveList(k.ctx, sysAdmin, l, "", app.List{Name: l})
		k.ok(err)
	}
	k.form("fa", `[{"key":"why","label":"Why","type":"select","from":{"list":"why1"}}]`)
	k.form("fb", `[{"key":"why","label":"Why","type":"select","from":{"list":"why2"}}]`)
	k.publish("two", payFlow, payModel(), store.Binding{NodeID: "ask", FormKey: "fa"}, store.Binding{NodeID: "look", FormKey: "fb"})
	for _, l := range []string{"why1", "why2"} {
		if _, err := k.s.Choices(k.ctx, clerk, l, app.ChoiceAsk{}); err != nil {
			t.Error(l, err)
		}
	}
}
