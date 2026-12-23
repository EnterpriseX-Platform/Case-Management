package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestAppPicksTheVersion(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	s, ctx := w.s, w.ctx
	r := &appRun{wm: w, t: t}
	if _, err := s.PutForm(ctx, designer, store.Form{Key: "req-form", Name: "Req", Schema: map[string]any{"fields": []any{
		map[string]any{"key": "kind", "label": "Kind", "type": "select", "options": []any{map[string]any{"value": "new", "label": "New"}, map[string]any{"value": "goon", "label": "Goes on"}}},
		map[string]any{"key": "amount", "label": "Amount", "type": "number"}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "req", Name: "Req"}); err != nil {
		t.Fatal(err)
	}
	flow := strings.Replace(askFlow, `cm:assignee="${initiator}"`, `cm:assignee="${initiator}" cm:form="req-form"`, 1)
	var v []*store.Version
	for range 4 {
		x, _, err := s.CreateDraft(ctx, designer, "req", flow, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		v = append(v, x)
	}
	publish(t, s, ctx, v[0].ID)
	low, high := 0.0, 1000.0
	c := &store.AppContent{Name: store.Text{Th: "คำขอ"}, Roles: []store.AppRole{{Key: "clerk", Name: store.Text{Th: "เจ้าหน้าที่"}, Roles: []string{"a-staff"}}},
		Parts: []store.AppPart{{Process: "req", VersionID: v[0].ID, Rules: []store.AppPartRule{{Role: "clerk", Create: true, See: "all"}},
			Pick: &store.PartPick{On: true, Kind: "kind", Amount: "amount", Rules: []store.PickRule{
				{Value: "goon", VersionID: v[1].ID}, {Min: &low, Max: &high, VersionID: v[2].ID}, {VersionID: "", Year: 2030}}}}},
		Menu:   []store.AppMenu{{Key: "n", Label: store.Text{Th: "ใหม่"}, Kind: "new", Ref: "req"}},
		Notice: &store.AppNotice{Body: store.Text{Th: "ประกาศ"}}}
	a, err := s.CreateApp(ctx, designer, "requests", store.Text{Th: "requests"})
	if err != nil {
		t.Fatal(err)
	}
	save := func() error {
		a, _ = s.S.GetApp(ctx, "requests")
		_, err := s.SaveApp(ctx, designer, "requests", app.AppEdit{Rev: a.Rev, Draft: c, Access: &store.AppAccess{Roles: []string{"a-staff"}}})
		return err
	}
	if save() == nil {
		t.Fatal("a rule without a version was kept")
	}
	pick := c.Parts[0].Pick
	pick.Rules[2] = store.PickRule{VersionID: v[3].ID}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	d, _ := s.AppDetail(ctx, designer, "requests")
	if !slices.ContainsFunc(d.Checks, func(c store.AppCheck) bool { return c.Code == "pick-empty" && c.Level == "error" }) {
		t.Fatalf("a rule that says nothing: %+v", d.Checks)
	}
	pick.Rules[2].Year = 2027
	if err := save(); err != nil {
		t.Fatal(err)
	}
	r.release("requests")
	// the versions of the rules were published with the release
	for _, x := range v {
		if y, _ := s.S.GetVersion(ctx, x.ID); y.Status != store.Published && y.Status != store.Deprecated {
			t.Fatalf("version %d is %s", y.No, y.Status)
		}
		if us, _ := s.VersionUses(ctx, x.ID); len(us) != 1 || !us[0].Live {
			t.Fatalf("version %d: %+v", x.No, us)
		}
	}

	amy := r.as("amy", "a-staff")
	in := r.in(amy, "requests")
	ask, err := s.PickAsks(in, amy, "req")
	if err != nil || ask.Kind == nil || len(ask.Kind.Options) != 2 || ask.Amount == nil || !slices.Equal(ask.Years, []int{2027}) {
		t.Fatalf("%+v %v", ask, err)
	}
	if _, err := s.StartCase(in, amy, app.StartInput{ProcessKey: "req"}); err == nil {
		t.Fatal("opened without the answers")
	}
	open := func(kind string, amount float64, year int) *store.Case {
		t.Helper()
		c, err := s.StartCase(in, amy, app.StartInput{ProcessKey: "req", FiscalYear: year, Vars: map[string]any{"kind": kind, "amount": amount}})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, x := range []struct {
		kind   string
		amount float64
		year   int
		want   int
	}{{"goon", 5, 0, 1}, {"new", 1000, 0, 2}, {"new", 1000.5, 2026, 0}, {"new", 1000.5, 0, 3}, {"new", 5000, 2027, 3}, {"goon", 5000, 2027, 1}} {
		if c := open(x.kind, x.amount, x.year); c.VersionID != v[x.want].ID {
			t.Fatalf("%+v runs on another version", x)
		}
	}
	// nobody gets around the rules by naming a version
	if _, err := s.StartCase(in, amy, app.StartInput{ProcessKey: "req", VersionID: v[0].ID, Vars: map[string]any{"kind": "goon", "amount": 5.0}}); err == nil {
		t.Fatal("another version was asked for")
	}
	// nor by another answer afterwards
	cs := open("new", 500, 0)
	wk := inbox(t, s, in, amy, cs.ID)[0]
	if _, err := s.Complete(in, amy, wk.ID, map[string]any{"kind": "goon", "amount": 500.0}); err == nil {
		t.Fatal("the answers belong to another version")
	}
	if _, err := s.Complete(in, amy, wk.ID, map[string]any{"kind": "new", "amount": 700.0}); err != nil {
		t.Fatal(err)
	}

	// the rules and their versions travel with the app
	data, name, err := s.ExportWholeApp(ctx, designer, "requests")
	if err != nil {
		t.Fatal(err)
	}
	b, err := importer.Parse(name, data, importer.Options{})
	if err != nil || len(b.Processes) != 4 {
		t.Fatalf("%d %v", len(b.Processes), err)
	}
	s2 := app.New(newStore(t), nil, []byte("x"))
	if _, err := importer.Commit(ctx, s2, designer, b, name); err != nil {
		t.Fatal(err)
	}
	n, err := s2.AppDetail(ctx, designer, "requests")
	if err != nil {
		t.Fatal(err)
	}
	p, ids := n.Draft.Parts[0], map[string]bool{}
	for _, x := range p.Each() {
		if y, err := s2.S.GetVersion(ctx, x.VersionID); err != nil || y.ProcessKey != "req" {
			t.Fatal(err)
		}
		ids[x.VersionID] = true
	}
	if len(ids) != 4 || len(p.Pick.Rules) != 3 || p.Pick.Rules[0].Value != "goon" || p.Pick.Kind != "kind" {
		t.Fatalf("%+v", p.Pick)
	}

	// switched off: the version of the part counts again
	pick.On = false
	if err := save(); err != nil {
		t.Fatal(err)
	}
	r.release("requests")
	if c, err := s.StartCase(r.in(amy, "requests"), amy, app.StartInput{ProcessKey: "req"}); err != nil || c.VersionID != v[0].ID {
		t.Fatal(err)
	}
}
