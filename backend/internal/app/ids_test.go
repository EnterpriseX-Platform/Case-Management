package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestKeysAndIds(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	f := &store.Form{Key: "request", Name: "F"}
	if s.ID(ctx, store.KindForm, "request") != "" {
		t.Fatal("an id of nothing")
	}
	must(t, s.S.PutForm(ctx, f))
	if x := s.ID(ctx, store.KindForm, "request"); x != f.ID { // the table was remembered without it
		t.Fatalf("made a moment ago: %q, want %q", x, f.ID)
	}
	if s.ID(ctx, store.KindForm, f.ID) != f.ID || s.ID(ctx, store.KindForm, "") != "" {
		t.Fatal("an id stays, nothing has none")
	}
	for in, want := range map[string]string{f.ID: "request", "request": "request", "": "", "new": "new", "request@3": "request@3", "nobody has this": "nobody has this"} {
		if k, err := s.Key(ctx, store.KindForm, in); err != nil || k != want {
			t.Errorf("%q: %q %v", in, k, err)
		}
	}
	none := id.New()
	if k, err := s.Key(ctx, store.KindForm, none); !errors.Is(err, store.ErrNotFound) || k != "" {
		t.Fatalf("an id nobody has: %q %v", k, err)
	}
	if _, err := s.Key(ctx, store.KindScreen, f.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("the id of a form opened a page")
	}
	if _, err := s.Key(store.WithTenant(ctx, "other-"+id.New()), store.KindForm, f.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("an id of another organisation")
	}
	if s.KeyOr(ctx, store.KindForm, none) != none || s.KeyOr(ctx, store.KindForm, f.ID) != "request" || s.RememberedKey(ctx, store.KindForm, none) != none {
		t.Fatal("a filter keeps what is unknown")
	}
	a, b, c := f.ID, "", "request"
	if err := s.Keys(ctx, store.KindForm, &a, &b, &c); err != nil || a != "request" || b != "" || c != "request" {
		t.Fatalf("%q %q %q %v", a, b, c, err)
	}
	if err := s.Keys(ctx, store.KindForm, &none); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestNewKey(t *testing.T) {
	for _, k := range []string{"request", "travelAdvanceRequestForm", "purchase-request-attach1", ""} {
		if err := app.NewKey(k); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
	const like = "travelrequestwithadvance"
	if err := app.NewKey(like); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "the key "+like+" looks like an id: choose a readable one") {
		t.Fatal(err)
	}
}

// The web reads the same file (frontend/test/href.test.ts).
func TestLinks(t *testing.T) {
	raw, err := os.ReadFile("testdata/links.json")
	must(t, err)
	var f struct {
		IDs                    map[string]map[string]string
		Links, Server, Outward [][2]string
		Same                   []string
	}
	must(t, json.Unmarshal(raw, &f))
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	put := map[string]struct {
		kind string
		do   func(key string) error
	}{
		"process":   {store.KindProcess, func(k string) error { return s.S.PutProcess(ctx, &store.ProcessDef{Key: k, Name: k}) }},
		"form":      {store.KindForm, func(k string) error { return s.S.PutForm(ctx, &store.Form{Key: k, Name: k}) }},
		"screen":    {store.KindScreen, func(k string) error { return s.S.PutScreen(ctx, &store.Screen{Key: k, Name: k}) }},
		"app":       {store.KindApp, func(k string) error { return s.S.PutApp(ctx, &store.App{Key: k}) }},
		"list":      {store.KindList, func(k string) error { return s.S.PutDoc(ctx, "list", k, &app.List{Key: k, Name: k}) }},
		"dashboard": {store.KindDashboard, func(k string) error { return s.S.PutDashboard(ctx, &store.Dashboard{ID: k, Name: k}) }},
		"report":    {store.KindReport, func(k string) error { return s.S.PutReportTemplate(ctx, &store.ReportTemplate{ID: k, Name: k}) }},
		"user":      {store.KindUser, func(k string) error { return s.S.PutUser(ctx, &store.UserProfile{ID: k}) }},
	}
	var turn []string // the ids of the file into those they have here
	for word, ids := range f.IDs {
		for key, was := range ids {
			must(t, put[word].do(key))
			x, err := s.S.Ident(ctx, put[word].kind, key)
			must(t, err)
			turn = append(turn, was, x.ID)
		}
	}
	here := strings.NewReplacer(turn...)
	is := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	pairs := append(f.Links, f.Server...)
	if len(pairs) < 30 || len(f.Same) < 30 {
		t.Fatal("too few", len(pairs), len(f.Same))
	}
	for _, x := range pairs {
		keys, ids := here.Replace(x[0]), here.Replace(x[1])
		is("out", s.Outward(ctx, keys), ids)
		is("out twice", s.Outward(ctx, ids), ids)
		is("in", s.Inward(ctx, ids), keys)
		is("in twice", s.Inward(ctx, keys), keys)
	}
	for _, x := range f.Outward {
		is("out only", s.Outward(ctx, x[0]), here.Replace(x[1]))
	}
	for _, x := range f.Same {
		x = here.Replace(x)
		is("stays", s.Outward(ctx, x), x)
		is("stays", s.Inward(ctx, x), x)
	}
}

// An app that shows an earlier release holds things that are deleted since:
// they open in it, by both names, and nowhere else.
func TestIdsOfCopies(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	board, page := id.New(), id.New()
	must(t, s.S.PutApp(ctx, &store.App{Key: "grants", Status: "live", Live: 1, Last: 1, Access: store.AppAccess{Everyone: true}}))
	must(t, s.S.PutAppRelease(ctx, &store.AppRelease{App: "grants", No: 1, Status: "live", Content: store.AppContent{Name: store.Text{Th: "Grants"},
		Menu:       []store.AppMenu{{Key: "d", Kind: "dashboard", Ref: "overview"}, {Key: "p", Kind: "page", Ref: "front"}},
		Dashboards: []store.Dashboard{{ID: "overview", UID: board, Name: "Overview"}},
		Screens:    []store.Screen{{ID: page, Key: "front", Name: "Front", Kind: "portal"}}}}))
	must(t, s.S.PutApp(ctx, &store.App{Key: "closed", Status: "draft"}))
	must(t, s.S.PutForm(ctx, &store.Form{Key: "request", Name: "F"}))
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	in, err := s.EnterApp(ctx, ann, "grants", false)
	must(t, err)
	for kind, x := range map[string][2]string{store.KindDashboard: {board, "overview"}, store.KindScreen: {page, "front"}} {
		if k, err := s.Key(in, kind, x[0]); err != nil || k != x[1] {
			t.Errorf("%s: %q %v", kind, k, err)
		}
		if got := s.ID(in, kind, x[1]); got != x[0] {
			t.Errorf("%s: %q, want %q", kind, got, x[0])
		}
		if _, err := s.Key(ctx, kind, x[0]); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s outside the app: %v", kind, err)
		}
	}
	// a notice about it, read outside the app
	out := "/a/" + s.ID(ctx, store.KindApp, "grants") + "/dashboards/" + board
	if got := s.Outward(ctx, "/a/grants/dashboards/overview"); got != out {
		t.Errorf("%s, want %s", got, out)
	}
	if got := s.Inward(ctx, out); got != "/a/grants/dashboards/overview" {
		t.Error(got)
	}

	ids, err := s.IDTable(in, ann)
	must(t, err)
	if ids["dashboard"]["overview"] != board || ids["screen"]["front"] != page || len(ids["app"]) != 1 || !id.Valid(ids["app"]["grants"]) || len(ids["form"]) != 0 {
		t.Errorf("in the app: %v", ids)
	}
	ids, err = s.IDTable(ctx, ann)
	must(t, err)
	if len(ids["dashboard"]) != 0 || len(ids["app"]) != 1 || !id.Valid(ids["app"]["grants"]) || !id.Valid(ids["form"]["request"]) {
		t.Errorf("outside: %v", ids)
	}
	if ids, err = s.IDTable(ctx, designer); err != nil || len(ids["app"]) != 2 {
		t.Errorf("who builds: %v %v", ids, err)
	}
}

// Saved lists of cases stand in releases by name; addresses say an id, which
// opens the same list with the same rights.
func TestIdsOfCaseLists(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	cols := []store.ViewColumn{{Key: "number"}}
	must(t, s.S.PutApp(ctx, &store.App{Key: "grants", Status: "live", Live: 1, Last: 1, Access: store.AppAccess{Everyone: true}}))
	must(t, s.S.PutAppRelease(ctx, &store.AppRelease{App: "grants", No: 1, Status: "live", Content: store.AppContent{Name: store.Text{Th: "Grants"},
		Menu: []store.AppMenu{{Key: "l", Kind: "list", Ref: "late"}, {Key: "w", Kind: "list", Ref: "heads"}},
		Lists: []store.WorkView{{ID: "late", Kind: app.KindCases, Name: "Late", Columns: cols}, {ID: "heads", Kind: app.KindCases, Name: "Heads", Roles: []string{"head"}, Columns: cols},
			{ID: "secret", Kind: app.KindCases, Name: "Secret", Roles: []string{"head"}, Columns: cols}}}}))
	must(t, s.S.PutView(ctx, &store.WorkView{ID: "ours", Kind: app.KindCases, Name: "Ours", Owner: "bob", Shared: true, Columns: cols}))
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	in, err := s.EnterApp(ctx, ann, "grants", false)
	must(t, err)
	ids, err := s.IDTable(in, ann)
	must(t, err)
	ls := ids["caselist"]
	if len(ls) != 2 || !id.Valid(ls["late"]) || !id.Valid(ls["heads"]) || ls["late"] == ls["heads"] { // the menu shows her the second
		t.Fatalf("in the app: %v", ls)
	}
	for key, x := range ls {
		if v, err := s.CaseView(in, ann, x); err != nil || v.ID != key {
			t.Errorf("%s: %+v %v", key, v, err)
		}
	}
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleAdmin}}
	all, err := s.IDTable(in, boss)
	must(t, err)
	if x := all["caselist"]["secret"]; !id.Valid(x) || all["caselist"]["late"] != ls["late"] {
		t.Errorf("who sees all: %v", all["caselist"])
	} else if _, err := s.CaseView(in, ann, x); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("closed by name, open by id: %v", err)
	}
	if ids, err = s.IDTable(ctx, ann); err != nil || len(ids["caselist"]) != 1 {
		t.Fatalf("outside: %v %v", ids["caselist"], err)
	}
	if v, err := s.CaseView(ctx, ann, ids["caselist"]["ours"]); err != nil || v.ID != "ours" {
		t.Errorf("shared: %+v %v", v, err)
	}
	if _, err := s.CaseView(ctx, ann, ls["late"]); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the list of an app outside of it: %v", err)
	}
}

// Whose turn it is among the people of a role is kept like a queue, but is no
// queue: it has no id, and the table of ids is told all the same.
func TestIdsBesideRoundRobin(t *testing.T) {
	w := wmSetup(t, store.Binding{Route: &store.Routing{Mode: "roundrobin"}})
	if a, b := w.start(t), w.start(t); a.Assignee == "" || a.Assignee == b.Assignee {
		t.Fatalf("in turn: %q %q", a.Assignee, b.Assignee)
	}
	if q, err := w.s.S.GetQueue(w.ctx, "_rr-clerk"); err != nil || q.Cursor != 2 {
		t.Fatalf("%+v %v", q, err)
	}
	ids, err := w.s.IDTable(w.ctx, designer)
	must(t, err)
	if !id.Valid(ids["queue"]["triage"]) || !id.Valid(ids["process"]["intake"]) {
		t.Errorf("%v", ids)
	}
	for k := range ids["queue"] {
		if strings.HasPrefix(k, "_rr-") {
			t.Errorf("%s in the table of ids", k)
		}
	}
}
