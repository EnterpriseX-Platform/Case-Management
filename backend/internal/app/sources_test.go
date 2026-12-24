package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

func TestSourcesAreForAdministrators(t *testing.T) {
	r := loans(t)
	for _, by := range []app.Actor{designer, approver, r.ana, {}} {
		for what, do := range map[string]func() (any, error){
			"list":    func() (any, error) { return r.s.SourceViews(r.ctx, by) },
			"save":    func() (any, error) { return r.s.SaveSource(r.ctx, by, "", 0, r.source()) },
			"delete":  func() (any, error) { return nil, r.s.DeleteSource(r.ctx, by, r.src) },
			"secret":  func() (any, error) { return r.s.SetSourceSecret(r.ctx, by, r.src, "x") },
			"test":    func() (any, error) { return r.s.CheckSource(r.ctx, by, r.src) },
			"objects": func() (any, error) { return r.s.SourceObjects(r.ctx, by, r.src, "") },
			"shape":   func() (any, error) { return r.s.SourceShape(r.ctx, by, r.src, "public.loans") },
			"calls":   func() (any, error) { return r.s.OpenOutsideCalls(r.ctx, by, "") },
			"settle":  func() (any, error) { return r.s.SettleOutsideCall(r.ctx, by, "x", true, "") },
		} {
			r.quiet(what+" by "+by.ID, do, app.ErrForbidden)
		}
	}
	for _, by := range []app.Actor{approver, r.ana, r.cho} { // builders alone look into a system, and administrators, who are builders too
		r.quiet("the tables for "+by.ID, func() (any, error) { return r.s.LinkedObjects(r.ctx, by, "alpha", r.src, "") }, app.ErrForbidden)
		r.quiet("rows for "+by.ID, func() (any, error) { return r.s.LinkedShape(r.ctx, by, "alpha", r.src, "public.loans") }, app.ErrForbidden)
		r.quiet("a match by "+by.ID, func() (any, error) { return r.s.MatchNeed(r.ctx, by, "alpha", "loans_db", "") }, app.ErrForbidden)
	}
	r.quiet("an app it is not open to", func() (any, error) { return r.s.LinkedObjects(r.ctx, designer, "beta", r.src, "") }, app.ErrInvalid)
}

func TestSavingASource(t *testing.T) {
	r := loans(t)
	good := func() app.Source {
		return app.Source{Name: store.Text{Th: "ระบบ"}, Place: connect.Place{Kind: "postgres", Host: " db2.example.test ", Database: "pay", User: "reader"},
			Open: []app.Grant{{App: "alpha", Objects: []string{"public.*"}}}}
	}
	api := func(x *app.Source) {
		x.Place = connect.Place{Kind: "rest", Base: "https://api.example.test/v1/", Auth: "bearer"}
		x.Open = []app.Grant{{App: "alpha", Objects: []string{"/loans/*"}}}
	}
	for what, change := range map[string]func(x *app.Source){
		"no name":                  func(x *app.Source) { x.Name = store.Text{} },
		"another kind":             func(x *app.Source) { x.Place.Kind = "oracle" },
		"no host":                  func(x *app.Source) { x.Place.Host = "" },
		"two hosts":                func(x *app.Source) { x.Place.Host = "a.example.test,b.example.test" },
		"a user in the host":       func(x *app.Source) { x.Place.Host = "me@a.example.test" },
		"a socket":                 func(x *app.Source) { x.Place.Host = "/var/run" },
		"a port in the host":       func(x *app.Source) { x.Place.Host = "a.example.test:1" },
		"no database":              func(x *app.Source) { x.Place.Database = "" },
		"settings in a name":       func(x *app.Source) { x.Place.Database = "x sslmode=disable" },
		"port 70000":               func(x *app.Source) { x.Place.Port = 70000 },
		"port -1":                  func(x *app.Source) { x.Place.Port = -1 },
		"not encrypted":            func(x *app.Source) { x.Place.TLS = "off" },
		"half encrypted":           func(x *app.Source) { x.Place.TLS = "prefer" },
		"no certificate":           func(x *app.Source) { x.Place.CA = "x" },
		"a secret of others":       func(x *app.Source) { x.Secret = "of__others" },
		"an app that is not":       func(x *app.Source) { x.Open[0].App = "nowhere" },
		"a table without a schema": func(x *app.Source) { x.Open[0].Objects = []string{"loans"} },
		"every schema":             func(x *app.Source) { x.Open[0].Objects = []string{"*"} },
		"half a star":              func(x *app.Source) { x.Open[0].Objects = []string{"public.lo*"} },
		"an unknown mark":          func(x *app.Source) { x.Marks = []app.Mark{{Object: "public.loans", At: []string{"a"}, As: "hidden"}} },
		"a mark of nothing":        func(x *app.Source) { x.Marks = []app.Mark{{Object: "public.loans", As: "closed"}} },
		"personal for nobody":      func(x *app.Source) { x.Marks = []app.Mark{{Object: "public.loans", At: []string{"a"}, As: "personal"}} },
		"too many rows":            func(x *app.Source) { x.Limits.Rows = 201 },
		"too slow":                 func(x *app.Source) { x.Limits.WriteSeconds = 9 },
		"less than no time":        func(x *app.Source) { x.Limits.ReadSeconds = -1 },
		"not the web":              func(x *app.Source) { api(x); x.Place.Base = "ftp://api.example.test" },
		"not encrypted web":        func(x *app.Source) { api(x); x.Place.Base = "http://api.example.test" },
		"a user in the base":       func(x *app.Source) { api(x); x.Place.Base = "https://a:b@api.example.test" },
		"a question":               func(x *app.Source) { api(x); x.Place.Base = "https://api.example.test/?a=b" },
		"a way up":                 func(x *app.Source) { api(x); x.Place.Base = "https://api.example.test/a/../b" },
		"another way in":           func(x *app.Source) { api(x); x.Place.Auth = "digest" },
		"a header of ours":         func(x *app.Source) { api(x); x.Place.Auth, x.Place.Header = "header", "Host" },
		"two headers":              func(x *app.Source) { api(x); x.Place.Auth, x.Place.Header = "header", "X-Key: a\r\nX-B" },
		"a path with ?":            func(x *app.Source) { api(x); x.Open[0].Objects = []string{"/loans?all=1"} },
		"a path that climbs":       func(x *app.Source) { api(x); x.Open[0].Objects = []string{"/loans/../pay"} },
	} {
		x := good()
		change(&x)
		if v, err := r.s.SaveSource(r.ctx, sysAdmin, "", 0, x); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %+v %v", what, v, err)
		}
	}

	v, err := r.s.SaveSource(r.ctx, sysAdmin, "", 0, good())
	must(t, err)
	if !id.Valid(v.ID) || v.Rev != 1 || v.Place.Host != "db2.example.test" || v.Place.Port != 5432 || v.Allowed || v.Key.Set || v.Health.State != "untried" || v.By != sysAdmin.ID || v.Moved != sysAdmin.ID {
		t.Errorf("%+v", v)
	}
	x := v.Source
	x.Place.Host, x.Moved, x.By, x.ID = "db3.example.test", "nobody", "nobody", "nobody"
	w, err := r.s.SaveSource(r.ctx, sysAdmin, v.ID, 1, x)
	if err != nil || w.Rev != 2 || w.ID != v.ID || w.By != sysAdmin.ID || w.Moved != sysAdmin.ID {
		t.Errorf("%+v %v", w, err)
	}
	if _, err := r.s.SaveSource(r.ctx, sysAdmin, v.ID, 1, x); !errors.Is(err, app.ErrConflict) {
		t.Errorf("an old copy was saved: %v", err)
	}
	if _, err := r.s.SaveSource(r.ctx, sysAdmin, id.New(), 1, x); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a system that is not there was changed: %v", err)
	}
	l, err := r.s.S.ListAudit(r.ctx, v.ID, 0)
	if err != nil || len(l) != 2 || !strings.Contains(str(l[0].Data), "place.host") && !strings.Contains(str(l[1].Data), "place.host") || strings.Contains(str(l), "db3.example.test") {
		t.Errorf("the trail: %s %v", str(l), err)
	}
	y := good()
	api(&y)
	if v, err := r.s.SaveSource(r.ctx, sysAdmin, "", 0, y); err != nil || v.Place.Base != "https://api.example.test/v1" || v.Place.Port != 0 {
		t.Errorf("%+v %v", v, err)
	}

	// one that is used stays
	all, err := r.s.SourceViews(r.ctx, sysAdmin)
	must(t, err)
	i := slices.IndexFunc(all, func(v *app.SourceView) bool { return v.ID == r.src })
	if u := all[i].Used; len(u) != 1 || u[0].App != "alpha" || !slices.Equal(u[0].Tables, []string{"loans"}) || u[0].Approved != 4 || !id.Valid(u[0].ID) {
		t.Errorf("%+v", u)
	}
	if err := r.s.DeleteSource(r.ctx, sysAdmin, r.src); !errors.Is(err, app.ErrConflict) {
		t.Errorf("a system in use was deleted: %v", err)
	}
	must(t, r.s.DeleteSource(r.ctx, sysAdmin, v.ID))
	if err := r.s.DeleteSource(r.ctx, sysAdmin, v.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	other := store.WithTenant(context.Background(), "elsewhere")
	if l, err := r.s.SourceViews(other, sysAdmin); err != nil || len(l) != 0 {
		t.Errorf("another organisation sees %+v %v", l, err)
	}
	if _, err := r.s.SourceObjects(other, sysAdmin, r.src, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("another organisation asks: %v", err)
	}
}

// A secret goes to its system and nowhere else.
func TestSecretsStayInside(t *testing.T) {
	r := loans(t)
	r.list(r.ana, app.RowsAsk{})
	ref := r.ref("L1")
	if !slices.Contains(r.db.secrets, farSecret) {
		t.Fatal("the system got no secret")
	}
	r.db.set(func() { r.db.fail = &connect.Fault{Kind: connect.Broken, Code: "sign-in", Detail: "28P01"} })
	said := []string{str(r.list(r.ana, app.RowsAsk{}))}
	r.db.set(func() { r.db.fail = nil })
	for what, do := range map[string]func() (any, error){
		"systems": func() (any, error) { return r.s.SourceViews(r.ctx, sysAdmin) },
		"test":    func() (any, error) { return r.s.CheckSource(r.ctx, sysAdmin, r.src) },
		"linked":  func() (any, error) { return r.s.LinkedOf(r.ctx, approver, "alpha", r.rel.No) },
		"about":   func() (any, error) { return r.s.AboutRecords(r.in(r.ana, "alpha"), r.ana, "") },
		"record": func() (any, error) {
			return r.s.RecordRow(r.in(r.ana, "alpha"), r.ana, "loans.open", app.RowAsk{Ref: ref})
		},
		"trail":    func() (any, error) { return r.s.S.ListAudit(r.ctx, r.src, 0) },
		"app":      func() (any, error) { return r.s.AppDetail(r.ctx, designer, "alpha") },
		"its lock": func() (any, error) { var x map[string]any; return &x, r.s.S.GetDoc(r.ctx, "sourcekey", r.src, &x) },
	} {
		v, err := do()
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
		said = append(said, what+": "+str(v))
	}
	data, _, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	must(t, err)
	pack := str(packed(t, data, "app.json")) + str(packed(t, data, "manifest.json"))
	for _, x := range append(said, pack) {
		if strings.Contains(x, farSecret) {
			t.Errorf("the secret is in %s", x)
		}
	}
	for _, x := range []string{"example.test", r.src, "hands", "Office of loans"} {
		if strings.Contains(pack, x) {
			t.Errorf("%s is in the pack", x)
		}
	}

	// whoever points it somewhere else does not get it there
	silent := func(what string, want string) {
		t.Helper()
		n := r.db.count()
		if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != want || (r.db.count() == n) != (want != "ok") {
			t.Errorf("%s: %+v", what, x)
		}
	}
	was := r.source().Place
	for what, change := range map[string]func(p *connect.Place){
		"host":     func(p *connect.Place) { p.Host = "trap.example.test" },
		"port":     func(p *connect.Place) { p.Port = 6543 },
		"database": func(p *connect.Place) { p.Database = "other" },
		"user":     func(p *connect.Place) { p.User = "other" },
	} {
		r.alter(func(x *app.Source) { change(&x.Place) })
		silent("another "+what, "broken")
		l, err := r.s.SourceViews(r.ctx, sysAdmin)
		if err != nil || l[0].Key.Set {
			t.Errorf("another %s: %+v %v", what, l[0].Key, err)
		}
		n := r.db.count()
		if x, err := r.s.CheckSource(r.ctx, sysAdmin, r.src); err != nil || x.OK || x.Code != "no-secret" || r.db.count() != n {
			t.Errorf("another %s: %+v %v", what, x, err)
		}
		r.alter(func(x *app.Source) { x.Place = was })
	}
	silent("back again", "ok")

	t.Setenv("CM_DATA_KEY", "")
	if _, err := r.s.SetSourceSecret(r.ctx, sysAdmin, r.src, "x"); !errors.Is(err, app.ErrConflict) {
		t.Errorf("locked without a key: %v", err)
	}
	silent("the key is gone", "broken")
	t.Setenv("CM_DATA_KEY", "a new key, a key of the tests")
	silent("a new key before the old one", "ok")
	if x := r.open(r.ana, ref); x.Outcome != "ok" {
		t.Errorf("an old link: %+v", x)
	}
	v, err := r.s.SetSourceSecret(r.ctx, sysAdmin, r.src, "another")
	if err != nil || !v.Set || v.From != "screen" {
		t.Errorf("%+v %v", v, err)
	}
	t.Setenv("CM_DATA_KEY", "a new key")
	silent("the new key alone", "ok")
	if r.db.secrets[len(r.db.secrets)-1] != "another" {
		t.Error("the old secret is still used")
	}
	for _, bad := range []string{"", strings.Repeat("x", 4097)} {
		if _, err := r.s.SetSourceSecret(r.ctx, sysAdmin, r.src, bad); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("a secret of %d signs: %v", len(bad), err)
		}
	}
}

// What administrators and builders see of a system.
func TestLookingIntoASystem(t *testing.T) {
	r := loans(t)
	x, err := r.s.CheckSource(r.ctx, sysAdmin, r.src)
	if err != nil || !x.OK || x.Notes == nil || len(x.Notes) != 0 {
		t.Errorf("%+v %v", x, err)
	}
	r.alter(func(x *app.Source) { x.Open[0].Write = false })
	if x, err = r.s.CheckSource(r.ctx, sysAdmin, r.src); err != nil || len(x.Notes) != 1 || x.Notes[0].Code != "may-write" {
		t.Errorf("an account of too many rights: %+v %v", x, err)
	}
	r.db.set(func() { r.db.fail = &connect.Fault{Kind: connect.Down} })
	if x, err = r.s.CheckSource(r.ctx, sysAdmin, r.src); err != nil || x.OK || x.Step != "connect" || strings.Contains(str(x), "a detail") {
		t.Errorf("%+v %v", x, err)
	}
	r.db.set(func() { r.db.fail = nil })

	for by, want := range map[string]int{"admin": 2, "builder": 1} {
		v, err := r.s.SourceObjects(r.ctx, sysAdmin, r.src, "")
		if by == "builder" {
			v, err = r.s.LinkedObjects(r.ctx, designer, "alpha", r.src, "")
		}
		if l, ok := v.([]connect.Object); err != nil || !ok || len(l) != want {
			t.Errorf("the tables for the %s: %+v %v", by, v, err)
		}
	}
	if v, err := r.s.SourceShape(r.ctx, sysAdmin, r.src, "public.gone"); err != nil || r.got(v, err).Code != "other-shape" {
		t.Errorf("%+v %v", v, err)
	}
	r.quiet("a table that is not open", func() (any, error) { return r.s.LinkedShape(r.ctx, designer, "alpha", r.src, "private.pay") }, app.ErrInvalid)

	r.alter(func(x *app.Source) {
		x.Marks = []app.Mark{{Object: "public.*", At: []string{"note"}, As: "closed"}, {Object: "public.loans", At: []string{"citizen"}, As: "personal"}}
	})
	r.db.set(func() {
		r.db.shape.Left = []connect.Left{{Name: "photo", Type: "bytea"}, {Name: "note", Type: "bytea"}}
	})
	v, err := r.s.LinkedShape(r.ctx, designer, "alpha", r.src, "public.loans")
	must(t, err)
	s, ok := v.(*app.LinkedShape)
	if !ok || !slices.Equal(s.ID, []string{"loan_no"}) || s.Title != "loan_no" || len(s.Columns) != 6 || len(s.Rows) != 4 || !slices.Equal(s.Along, []string{"public.parts"}) {
		t.Fatalf("%s", str(v))
	}
	if slices.Contains(s.May, "add") { // it is open for reading only
		t.Errorf("may %v", s.May)
	}
	if text := str(s); strings.Contains(text, `"note"`) || strings.Contains(text, "1101") || slices.Contains(r.db.ask.Columns, "citizen") {
		t.Errorf("%s", text)
	}
	if len(s.Left) != 1 || s.Left[0].Name != "photo" {
		t.Errorf("what cannot be linked: %+v", s.Left)
	}
	if !s.Columns[5].Personal || s.Columns[5].Key != "citizen" {
		t.Errorf("%+v", s.Columns[5])
	}
	_, err = r.s.LinkedShape(r.ctx, designer, "alpha", r.src, "public.loans")
	must(t, err)
	if l := r.trail("source.look"); len(l) != 1 || l[0].Actor != designer.ID {
		t.Errorf("who looked: %s", str(l))
	}
}

// A system that does not fit says why, and one that is off is not asked.
func TestWhatASystemLacks(t *testing.T) {
	r := loans(t)
	match := func() []app.Lack {
		t.Helper()
		f, err := r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", r.src)
		must(t, err)
		if f.Fits != (len(f.Lacks) == 0) {
			t.Errorf("%+v", f)
		}
		return f.Lacks
	}
	silent := func(what string, want app.Lack) {
		t.Helper()
		n := r.db.count()
		if l := match(); !slices.Equal(l, []app.Lack{want}) || r.db.count() != n {
			t.Errorf("%s: %+v", what, l)
		}
	}
	open := r.source().Open
	r.alter(func(x *app.Source) { x.Open = []app.Grant{{App: "alpha", Objects: []string{"other.*"}, Write: true}} })
	silent("another table is open", app.Lack{Table: "loans", Code: "not-open"})
	r.alter(func(x *app.Source) { x.Open = []app.Grant{{App: "alpha", Objects: []string{"public.*"}}} })
	silent("it is open for reading only", app.Lack{Table: "loans", Code: "not-open"})
	r.alter(func(x *app.Source) { x.Open, x.Off = open, true })
	silent("it is off", app.Lack{Code: "off"})
	r.alter(func(x *app.Source) { x.Off = false })
	if l := match(); len(l) != 0 {
		t.Errorf("%+v", l)
	}
	r.db.set(func() { r.db.fail = &connect.Fault{Kind: connect.Broken, Code: "rights"} })
	if l := match(); !slices.Equal(l, []app.Lack{{Table: "loans", Code: "rights"}}) {
		t.Errorf("the account may not: %+v", l)
	}
}

// lateDelete is a store in which an app goes between the first look and the lock.
type lateDelete struct{ store.Store }

func (lateDelete) LockApp(context.Context, string) (*store.App, error) {
	return nil, store.ErrNotFound
}

// Another app may have this name one day: nothing is left for it.
func TestAnAppThatGoesMeanwhile(t *testing.T) {
	r := loans(t)
	x, sum := r.source(), r.ops(approver)["loans.add"].Sum
	_, err := r.s.ApproveLinked(r.ctx, approver, "alpha", app.Approving{Release: r.rel.No, Op: "loans.add"})
	must(t, err)
	_, err = r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", "")
	must(t, err)
	was := r.s.S
	r.s.S = lateDelete{was}
	if _, err := r.s.SaveSource(r.ctx, sysAdmin, x.ID, x.Rev, x); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("opened to an app that is gone: %v", err)
	}
	if _, err := r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", r.src); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("matched for an app that is gone: %v", err)
	}
	if _, err := r.s.ApproveLinked(r.ctx, approver, "alpha", app.Approving{Release: r.rel.No, Op: "loans.add", Sum: sum, OK: true}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("approved for an app that is gone: %v", err)
	}
	r.s.S = was
	if y := r.source(); y.Rev != x.Rev {
		t.Errorf("%+v", y)
	}
	if v, err := r.s.LinkedOf(r.ctx, designer, "alpha", 0); err != nil || v.Needs[0].State != "unmatched" {
		t.Errorf("%+v %v", v, err)
	}
}

func TestConnectionsEndWithTheServer(t *testing.T) {
	r := loans(t)
	other := &farDB{}
	app.SetDriver(r.s, "rest", other)
	r.s.CloseSources()
	if r.db.ended != 1 || other.ended != 1 {
		t.Errorf("closed %d and %d times", r.db.ended, other.ended)
	}
}

// farAPI answers one GET.
type farAPI struct {
	farDB
	try *connect.Try
}

func (d *farAPI) Sample(ctx context.Context, l *connect.Link, x *connect.Try) (*connect.Sample, error) {
	d.try = x
	return &connect.Sample{Status: 200, At: []string{"data"}, Lists: []connect.SampleList{{At: []string{"data"}, Count: 1}, {At: []string{"data", "national_id"}, Count: 2}}, Columns: []connect.Column{
		{At: []string{"national_id"}, Type: "text", Found: connect.Found{Type: "string"}}, {At: []string{"name"}, Type: "text", Found: connect.Found{Type: "string"}},
		{At: []string{"pay", "sum"}, Type: "number", Found: connect.Found{Type: "number"}}},
		Rows: [][]*string{{ptr("1101"), ptr("Somsri"), ptr("9007199254740993")}}}, d.come(ctx, l)
}

func TestExampleOfAnAPI(t *testing.T) {
	r := loans(t)
	far := &farAPI{}
	app.SetDriver(r.s, "rest", far)
	v, err := r.s.SaveSource(r.ctx, sysAdmin, "", 0, app.Source{Name: store.Text{Th: "คน"}, Party: "Office", Place: connect.Place{Kind: "rest", Base: "https://api.example.test"},
		Open:  []app.Grant{{App: "alpha", Objects: []string{"/people"}}},
		Marks: []app.Mark{{Object: "/people", At: []string{"national_id"}, As: "closed"}, {Object: "/people", At: []string{"name"}, As: "personal"}}})
	must(t, err)
	call := func(object, path string) (any, error) {
		return r.s.LinkedExample(r.ctx, designer, "alpha", app.ExampleCall{Source: v.ID, Object: object, Path: path})
	}
	db := r.src
	r.src = v.ID
	x, err := call("/people", "/people/active")
	must(t, err)
	if l := r.trail("source.look"); len(l) != 1 || l[0].Data["object"] != "/people" || strings.Contains(str(l), "active") { // a path can hold the number of a person
		t.Errorf("who looked: %s", str(l))
	}
	e, ok := x.(*app.LinkedExample)
	if text := str(x); !ok || len(e.Columns) != 2 || strings.Contains(text, "national_id") || strings.Contains(text, "1101") || strings.Contains(text, "Somsri") || !strings.Contains(text, `"9007199254740993"`) {
		t.Fatalf("%s", text)
	}
	if len(e.Lists) != 1 || !slices.Equal(e.Lists[0].At, []string{"data"}) {
		t.Errorf("the lists: %+v", e.Lists)
	}
	if e.Columns[0].Key != "name" || !e.Columns[0].Personal || e.Columns[1].Key != "sum" || !slices.Equal(e.At, []string{"data"}) {
		t.Errorf("%+v", e)
	}
	n := far.count()
	for _, bad := range [][2]string{{"/pay", "/pay"}, {"/people", "/pay"}, {"/people", "/people/../pay"}, {"/people", "/people?x=1"}, {"/people", "/people/%2e%2e/pay"}, {"/people", "/people//x"}, {"/people", "/people/{id}"}, {"/people", "people"}} {
		if x, err := call(bad[0], bad[1]); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%v: %+v %v", bad, x, err)
		}
	}
	// nor by a parameter: which rows come back tells what stands in a hidden field
	for name, value := range map[string]string{"national_id": "1101", "filter[Name]": "Somsri", "filter": "national_id eq 1101"} {
		in := app.ExampleCall{Source: v.ID, Object: "/people", Path: "/people"}
		must(t, json.Unmarshal([]byte(str(map[string]any{"params": []any{map[string]string{"name": name, "value": value}}})), &in))
		if x, err := r.s.LinkedExample(r.ctx, designer, "alpha", in); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s=%s: %+v %v", name, value, x, err)
		}
	}
	if far.count() != n {
		t.Error("it was asked")
	}
	if _, err := r.s.LinkedExample(r.ctx, designer, "alpha", app.ExampleCall{Source: db, Object: "public.loans", Path: "/x"}); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("an example of a database: %v", err)
	}
}
