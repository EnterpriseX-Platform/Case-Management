package app_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func packed(t *testing.T, data []byte, name string) map[string]any {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

var (
	loansNeed   = store.Need{Key: "loans_db", Kind: "postgres", Name: store.Text{Th: "ทะเบียนยืม", En: "Loans register"}}
	loansLinked = store.Linked{Key: "loans", Name: store.Text{Th: "การยืม"}, Need: "loans_db", Object: "public.loans",
		Columns: []store.LinkedColumn{{Key: "loan_no", At: []string{"loan_no"}, Type: "text"}}, ID: []string{"loan_no"}, Title: "loan_no",
		Rows: []store.RowRule{{Roles: []string{"*"}, All: true}},
		Ops:  []store.LinkedOp{{Key: "list", Does: "list", Roles: []string{"clerk"}, Columns: []string{"loan_no"}}}}
)

// An app without linked tables is saved, checked, published and exported as
// it was before there were any: nothing about them is in what leaves.
func TestAppWithoutLinked(t *testing.T) {
	r := twoApps(t)
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	a.Draft.Needs, a.Draft.Linked = []store.Need{}, []store.Linked{} // as a page may send them
	if a, err = r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	d, err := r.s.AppDetail(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range d.Checks {
		if c.Level == "error" || c.Tab == "linked" {
			t.Errorf("%+v", c)
		}
	}
	data, name, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if l := slices.Sorted(maps.Keys(packed(t, data, "manifest.json"))); !slices.Equal(l, []string{"app", "dashboards", "forms", "lists", "name", "processes", "reports", "screens", "version"}) {
		t.Errorf("the manifest has %v", l)
	}
	if l := slices.Sorted(maps.Keys(packed(t, data, "app.json")["content"].(map[string]any))); !slices.Equal(l, []string{"menu", "name", "notice", "parts", "roles"}) {
		t.Errorf("the content has %v", l)
	}
	if _, err := importer.Parse(name, data, importer.Options{}); err != nil {
		t.Error(err)
	}

	a.Draft.Parts, a.Draft.Menu = nil, a.Draft.Menu[:1]
	if a, err = r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	none := func() bool {
		cs, err := r.s.CheckApp(r.ctx, a, &a.Draft)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(cs, func(c store.AppCheck) bool { return c.Code == "no-parts" })
	}
	if !none() {
		t.Error("an app with nothing in it can be published")
	}
	if a.Draft.Linked = []store.Linked{loansLinked}; none() {
		t.Error("an app of linked tables alone needs a case type")
	}
}

// A pack with linked tables says that it needs them, and not who made them.
func TestExportLinked(t *testing.T) {
	r := twoApps(t)
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	x := loansLinked
	x.Hands = []string{"ann"}
	a.Draft.Needs, a.Draft.Linked = []store.Need{loansNeed}, []store.Linked{x}
	if err := r.s.S.PutApp(r.ctx, a); err != nil {
		t.Fatal(err)
	}
	data, name, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if l := str(packed(t, data, "manifest.json")["requires"]); l != `["linked"]` {
		t.Errorf("requires %s", l)
	}
	if s := str(packed(t, data, "app.json")); strings.Contains(s, "hands") || !strings.Contains(s, "public.loans") || !strings.Contains(s, "loans_db") {
		t.Error(s)
	}
	if b, err := importer.Parse(name, data, importer.Options{}); err != nil || len(b.App.Content.Linked) != 1 {
		t.Errorf("%+v %v", b, err)
	}
	if a, _ = r.s.S.GetApp(r.ctx, "alpha"); len(a.Draft.Linked[0].Hands) != 1 {
		t.Error("the export changed the draft")
	}
}

// Pages that only blocks lead to belong to the app like those of its menu.
func TestPagesBehindBlocks(t *testing.T) {
	r := twoApps(t)
	page := func(key string, data map[string]any) {
		t.Helper()
		if _, err := r.s.PutScreen(r.ctx, designer, store.Screen{Key: key, Name: key, Kind: "portal", Layout: map[string]any{"rows": []any{
			map[string]any{"cols": []any{map[string]any{"width": 12, "widget": "records", "data": data}}}}}}); err != nil {
			t.Fatal(err)
		}
	}
	page("p-list", map[string]any{"open": map[string]any{"page": "p-one"}, "addPage": "p-gone"})
	page("p-one", map[string]any{"after": map[string]any{"go": "page", "page": "p-end"}})
	page("p-end", map[string]any{"open": map[string]any{"page": "p-list"}}) // round and round
	page("p-other", nil)
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Key: "p", Label: store.Text{Th: "ยืม"}, Kind: "page", Ref: "p-list"})
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	want := []string{"p-end", "p-list", "p-one"}
	look := func(when string) {
		t.Helper()
		l, err := r.s.ScreenList(r.ctx, designer)
		if err != nil {
			t.Fatal(err)
		}
		var in []string
		for _, x := range l {
			if x.InApp {
				in = append(in, x.Key)
			}
		}
		if slices.Sort(in); !slices.Equal(in, want) {
			t.Errorf("%s: in an app are %v", when, in)
		}
		for _, k := range []string{"p-end", "p-other"} {
			us, err := r.s.Uses(r.ctx, designer, "screen", k)
			if err != nil {
				t.Fatal(err)
			}
			if in := slices.ContainsFunc(us, func(u app.Use) bool { return u.Kind == "app" && u.Key == "alpha" }); in != (k == "p-end") {
				t.Errorf("%s: %s is used by %+v", when, k, us)
			}
		}
	}
	look("draft")
	rel, err := r.s.RequestRelease(r.ctx, designer, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, sc := range rel.Content.Screens {
		if strings.HasPrefix(sc.Key, "p-") {
			got = append(got, sc.Key)
		}
	}
	if slices.Sort(got); !slices.Equal(got, want) {
		t.Errorf("the release holds %v", got)
	}
	if _, err := r.s.DecideRelease(r.ctx, r.as("second", app.RoleApprover), "alpha", rel.No, true, ""); err != nil {
		t.Fatal(err)
	}
	a, _ = r.s.S.GetApp(r.ctx, "alpha")
	a.Draft.Menu = a.Draft.Menu[:2]
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	look("in use")
}

// No system can stand in an organisation that is only being made: the app of
// such a module stays a draft, its case types can be used.
func TestModuleWaitsForSystems(t *testing.T) {
	m := moduleFolders(t)
	extra := `"needs":[` + str(loansNeed) + `],"linked":[` + str(loansLinked) + `],"notice"`
	x := strings.Replace(string(m["buy/app.json"].Data), `"notice"`, extra, 1)
	m["buy/app.json"] = &fstest.MapFile{Data: []byte(strings.Replace(x, `"roles":[`, `"roles":[{"key":"clerk","name":{"th":"clerk"},"roles":["clerk"]},`, 1))}
	s := platform(t)
	o, r := newOrg(t, s, starters.New(m), "memo", "buy")
	if len(r.Modules) != 2 {
		t.Fatalf("%+v", r.Modules)
	}
	if x := r.Modules[0]; x.Release != 1 || x.Waits != nil {
		t.Errorf("the one without: %+v", x)
	}
	if x := r.Modules[1]; x.Release != 0 || !slices.Equal(x.Waits, []store.Text{loansNeed.Name}) || len(x.CaseTypes) != 2 {
		t.Errorf("the one that waits: %+v", x)
	}
	a, err := s.S.GetApp(o.ctx, "buy")
	if err != nil || a.Live != 0 || a.Last != 0 || len(a.Draft.Linked) != 1 || len(a.Draft.Needs) != 1 || !slices.Contains(a.Access.Roles, "clerk") {
		t.Fatalf("%+v %v", a, err)
	}
	for _, p := range a.Draft.Parts {
		if v, err := s.S.GetVersion(o.ctx, p.VersionID); err != nil || v.Status != store.Published {
			t.Errorf("%s is %+v %v", p.Process, v, err)
		}
	}
}
