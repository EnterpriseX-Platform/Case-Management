package app_test

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func dataSetup(t *testing.T) *appRun {
	r := twoApps(t)
	v, err := r.s.S.GetVersion(r.ctx, r.v1)
	if err != nil {
		t.Fatal(err)
	}
	if v.Model == nil {
		v.Model = &store.CaseModel{}
	}
	v.Model.Data = []store.DataField{{Key: "kind", Label: "Kind", Type: "enum", Options: []store.Option{{Value: "k1", Label: "ชนิดหนึ่ง"}, {Value: "k2", Label: "ชนิดสอง"}}}, {Key: "amount", Label: "Amount", Type: "money"},
		{Key: "pay", Label: "Pay", Type: "number", HiddenFor: []string{"clerk"}}, {Key: "tel", Label: "Tel", Type: "text", Mask: true}, {Key: "who", Label: "Who", Type: "text", Personal: "personal"},
		{Key: "lines", Label: "Lines", Type: "list", Columns: []store.DataField{{Key: "item", Label: "Item", Type: "text"}, {Key: "price", Label: "Price", Type: "money"}}}}
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		k, in := "k1", "alpha"
		if i == 4 {
			k = "k2"
		}
		if i == 5 {
			in = "beta"
		}
		c := &store.Case{ID: fmt.Sprintf("d%d", i), Number: fmt.Sprintf("AL-%d", i), Title: "=t", ProcessKey: "intake", VersionID: r.v1, App: in, Status: "running", CreatedBy: "amy",
			CreatedAt: time.Date(2026, 1, 1+i, 9, 0, 0, 0, time.Local), UpdatedAt: time.Date(2026, 1, 1+i, 9, 0, 0, 0, time.Local),
			Instance: &engine.Instance{ID: fmt.Sprintf("d%d", i), Vars: map[string]any{"kind": k, "amount": float64(100 * (i + 1)), "pay": 9.0, "tel": "0812345678", "who": "Somchai", "lines": []any{map[string]any{"item": "a", "price": 1.0}, map[string]any{"item": "b", "price": 2.0}}}}}
		if err := r.s.S.PutCase(r.ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func caseSet() store.Dataset {
	return store.Dataset{Key: "requests", Name: "คำขอ", Process: "intake", Where: []store.ViewRule{{Field: "data.amount", Op: "gt", Value: "50"}},
		Columns: []store.DatasetColumn{{Field: "number", Label: "เลขที่"}, {Field: "data.kind", Label: "ชนิด"}, {Field: "data.amount", Label: "จำนวน เงิน"}, {Field: "data.pay", Label: "Pay"}, {Field: "data.tel", Label: "Tel"}, {Field: "created", Label: "Opened"}}}
}

func (r *appRun) system(app_ string) app.Actor {
	r.t.Helper()
	a, err := r.s.AddServiceAccount(r.ctx, designer, app_, app.ServiceAccount{Name: "BI", Roles: []string{"clerk"}}, 30)
	if err != nil {
		r.t.Fatal(err)
	}
	by, _, err := r.s.VerifyService(r.ctx, a.Secret)
	if err != nil {
		r.t.Fatal(err)
	}
	return by
}

func TestDatasetsAreReadWithTheRightsOfTheSystem(t *testing.T) {
	r := dataSetup(t)
	rows := store.Dataset{Key: "lines", Name: "รายการ", Process: "intake", Table: "lines", Columns: []store.DatasetColumn{{Field: "number", Label: "No"}, {Field: "row.item", Label: "Item"}, {Field: "row.price", Label: "Price"}}}
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		e.Draft = &a.Draft
		e.Draft.Datasets = []store.Dataset{caseSet(), rows}
	})
	bi, other := r.system("alpha"), r.system("beta")
	ctx := r.in(bi, "alpha")
	if l, err := r.s.Datasets(ctx, bi); err != nil || len(l) != 0 {
		t.Fatalf("a draft goes out: %+v %v", l, err)
	}
	r.release("alpha")
	ctx = r.in(bi, "alpha")
	_, d, err := r.s.ReadDataset(ctx, bi, "requests", "OData")
	if err != nil || len(d.Rows) != 5 {
		t.Fatalf("%+v %v", d, err)
	}
	if d.Cols[3].Name != "จำนวน_เงิน" || d.Cols[3].Kind != "number" || !d.Cols[3].Money || d.Cols[2].Money || d.Cols[6].Kind != "time" {
		t.Fatalf("%+v", d.Cols)
	}
	x := d.Rows[4] // the oldest
	if x[0] != "d0" || x[2] != "ชนิดหนึ่ง" || x[3] != 100.0 || x[4] != nil || x[5] == nil || strings.Contains(fmt.Sprint(x[5]), "081234") {
		t.Fatalf("hidden and masked fields: %v", x)
	}
	if _, d, err = r.s.ReadDataset(ctx, bi, "lines", "CSV"); err != nil || len(d.Rows) != 10 || d.Rows[1][0] != "d4-2" || d.Rows[1][3] != 2.0 {
		t.Fatalf("%+v %v", d, err)
	}
	if as, err := r.s.DatasetReads(r.ctx, designer, "alpha", "requests"); err != nil || len(as) != 1 || as[0].Who != "BI" {
		t.Fatalf("%+v %v", as, err)
	}
	// others: the system of another app, a person, somebody who does not build the app
	if _, _, err := r.s.ReadDataset(r.in(other, "beta"), other, "requests", "CSV"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("%v", err)
	}
	amy := r.as("amy", "a-staff")
	if _, _, err := r.s.ReadDataset(r.in(amy, "alpha"), amy, "requests", "CSV"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%v", err)
	}
	if _, _, err := r.s.PreviewDataset(r.ctx, amy, "alpha", caseSet()); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%v", err)
	}
	// only systems with a chosen role
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		e.Draft = &a.Draft
		e.Draft.Roles = append(e.Draft.Roles, store.AppRole{Key: "boss", Name: store.Text{Th: "boss"}, Roles: []string{"x"}})
		e.Draft.Datasets[0].Roles = []string{"boss"}
	})
	r.release("alpha")
	if _, _, err := r.s.ReadDataset(r.in(bi, "alpha"), bi, "requests", "CSV"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("%v", err)
	}
	for what, bad := range map[string]func(d *store.Dataset){"address": func(d *store.Dataset) { d.Key = "a b" }, "column": func(d *store.Dataset) { d.Columns = append(d.Columns, store.DatasetColumn{Field: "row.item"}) }, "name": func(d *store.Dataset) { d.Name = " " }} {
		a, _ := r.s.S.GetApp(r.ctx, "alpha")
		c := a.Draft
		s := caseSet()
		bad(&s)
		c.Datasets = []store.Dataset{s}
		if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &c}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

func TestODataQueries(t *testing.T) {
	d := &app.DataRows{Cols: []app.DataCol{{Name: "id", Kind: "text"}, {Name: "ชื่อ", Kind: "text"}, {Name: "n", Kind: "number"}, {Name: "day", Kind: "date"}, {Name: "ok", Kind: "bool"}},
		Rows: [][]any{{"1", "O'Neil", 5.0, "2026-01-01", true}, {"2", "ข", 10.0, "2026-02-01", false}, {"3", "ค", nil, nil, nil}}}
	ids := func(q string) string {
		t.Helper()
		v, err := url.ParseQuery(q)
		if err != nil {
			t.Fatal(err)
		}
		p, err := app.ParseOData(v, d.Cols)
		if err != nil {
			return "error"
		}
		_, rows, _, _ := p.Run(d, 100)
		s := ""
		for _, r := range rows {
			s += fmt.Sprint(r[0])
		}
		return s
	}
	for f, want := range map[string]string{"n gt 5": "2", "n ge 5 and ok eq true": "1", "n eq null": "3", "n ne null": "12", "ชื่อ eq 'O''Neil'": "1", "contains(ชื่อ,'ข') or n lt 6": "12", "not (n gt 5)": "1", "day ge 2026-02-01": "2", "ok": "1",
		"(n eq 5 or n eq 10) and startswith(ชื่อ,'O')": "1", "day lt 2026-01-15T00:00:00Z": "1",
		"n eq 'x'": "error", "x eq 1": "error", "n gt": "error", "(n eq 1": "error", "n add 1 eq 2": "error", "n eq 1 n": "error", "ชื่อ eq 'x": "error"} {
		if got := ids("$filter=" + url.QueryEscape(f)); got != want {
			t.Errorf("%s: %q, not %q", f, got, want)
		}
	}
	for q, want := range map[string]string{"$orderby=n%20desc": "213", "$orderby=n&$top=1&$skip=1": "1", "$top=x": "error", "$expand=a": "error", "$select=nope": "error", "$orderby=n%20up": "error", "other=1": "123"} {
		if got := ids(q); got != want {
			t.Errorf("%s: %q, not %q", q, got, want)
		}
	}
	if got := ids("$filter=" + strings.Repeat("(", 500) + "ok" + strings.Repeat(")", 500)); got != "error" {
		t.Error("a very deep filter")
	}
	p, _ := app.ParseOData(url.Values{"$select": {"n"}}, d.Cols)
	if cols, rows, total, more := p.Run(d, 2); len(cols) != 1 || len(rows) != 2 || len(rows[0]) != 1 || total != 3 || !more {
		t.Fatalf("%v %v %d %v", cols, rows, total, more)
	}
	x := xml.NewDecoder(strings.NewReader(string(app.ODataMetadata([]store.Dataset{{Key: "s"}}, map[string][]app.DataCol{"s": {{Name: "id", Label: "<&\"", Kind: "text"}}}))))
	for {
		if _, err := x.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenDataNeedsASecondPersonAndHidesSmallGroups(t *testing.T) {
	r := dataSetup(t)
	set := func(columns ...string) {
		r.save("alpha", func(a *store.App, e *app.AppEdit) {
			e.Draft = &a.Draft
			d := caseSet()
			d.Columns = append(d.Columns, store.DatasetColumn{Field: "data.who", Label: "Who"})
			d.Open = &store.OpenData{Title: store.Text{Th: "คำขอ"}, Licence: "dga", Columns: columns, Least: 3}
			e.Draft.Datasets = []store.Dataset{d}
		})
	}
	// protected columns stop the release of the app
	for _, c := range []string{"data.who", "data.tel", "data.pay"} {
		set("data.kind", c)
		if _, err := r.s.RequestRelease(r.ctx, designer, "alpha", ""); err == nil {
			t.Fatalf("%s can be open", c)
		}
	}
	set("data.kind", "data.amount")
	r.release("alpha")
	if _, err := r.s.OpenData(r.ctx, "alpha", "requests"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("open before anybody approved: %v", err)
	}
	both := app.Actor{ID: "designer1", Roles: []string{app.RoleDesigner, app.RoleApprover}}
	if err := r.s.DecideOpen(r.ctx, both, "alpha", "requests", true); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("one person alone: %v", err)
	}
	if err := r.s.DecideOpen(r.ctx, designer, "alpha", "requests", true); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%v", err)
	}
	if err := r.s.DecideOpen(r.ctx, approver, "alpha", "requests", true); err != nil {
		t.Fatal(err)
	}
	x, err := r.s.OpenData(r.ctx, "alpha", "requests")
	if err != nil || len(x.Rows) != 1 || !x.Hidden || x.Rows[0][0] != "ชนิดหนึ่ง" || x.Rows[0][1] != 4.0 || x.Rows[0][2] != 1000.0 || len(x.Cols) != 3 {
		t.Fatalf("%+v %v", x, err)
	}
	if l := r.s.OpenDataList(r.ctx); len(l) != 1 || l[0].Key != "requests" {
		t.Fatalf("%+v", l)
	}
	if l := r.s.OpenDataList(store.WithTenant(r.ctx, "other")); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	// anything else that goes out needs another approval
	set("data.kind")
	r.release("alpha")
	if _, err := r.s.OpenData(r.ctx, "alpha", "requests"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("changed without approval: %v", err)
	}
	if err := r.s.DecideOpen(r.ctx, approver, "alpha", "requests", true); err != nil {
		t.Fatal(err)
	}
	if err := r.s.DecideOpen(r.ctx, designer, "alpha", "requests", false); err != nil {
		t.Fatal(err) // the owner takes it back
	}
	if l := r.s.OpenDataList(r.ctx); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
}

func TestDatasetsTravelInAnAppPack(t *testing.T) {
	r := dataSetup(t)
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		e.Draft = &a.Draft
		e.Draft.Datasets = []store.Dataset{caseSet()}
		e.Draft.Menu = append(e.Draft.Menu, store.AppMenu{Key: "cal", Label: store.Text{Th: "c"}, Kind: "calendar", Ref: "gone"})
	})
	if d, err := r.s.AppDetail(r.ctx, designer, "alpha"); err != nil || !slices.ContainsFunc(d.Checks, func(c store.AppCheck) bool { return c.Code == "menu-broken" }) {
		t.Fatalf("a calendar that is not there: %+v %v", d.Checks, err)
	}
	data, name, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := importer.Parse(name, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s2 := app.New(newStore(t), nil, []byte("x"))
	if _, err := importer.Commit(r.ctx, s2, designer, b, name); err != nil {
		t.Fatal(err)
	}
	d, err := s2.AppDetail(r.ctx, designer, "alpha")
	if err != nil || len(d.Draft.Datasets) != 1 || len(d.Draft.Datasets[0].Columns) != 6 || len(d.Draft.Datasets[0].Where) != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	for _, c := range d.Checks {
		if c.Code == "data-broken" || c.Code == "menu-broken" {
			t.Fatalf("%+v", c)
		}
	}
}

// A dataset is a copy of many cases: a system whose role may not export gets none.
func TestDatasetsNeedExport(t *testing.T) {
	r := dataSetup(t)
	rule := func(rs ...store.AppPartRule) {
		t.Helper()
		r.save("alpha", func(a *store.App, e *app.AppEdit) {
			e.Draft = &a.Draft
			e.Draft.Datasets, e.Draft.Parts[0].Rules = []store.Dataset{caseSet()}, rs
		})
		r.release("alpha")
	}
	rule(store.AppPartRule{Role: "clerk", Create: true, See: "all"})
	bi := r.system("alpha")
	read := func() (*app.DataRows, error) {
		_, d, err := r.s.ReadDataset(r.in(bi, "alpha"), bi, "requests", "CSV")
		return d, err
	}
	if d, err := read(); err != nil || len(d.Rows) != 5 {
		t.Fatalf("%+v %v", d, err)
	}
	rule(store.AppPartRule{Role: "clerk", Create: true, See: "all", Without: []string{"export"}})
	if d, err := read(); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%+v %v", d, err)
	}
	rule(store.AppPartRule{Role: "clerk", Create: true, See: "all", Without: []string{"print"}})
	if d, err := read(); err != nil || len(d.Rows) != 5 {
		t.Fatalf("%+v %v", d, err)
	}
}
