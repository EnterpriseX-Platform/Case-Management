package app_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func loansContent() *store.AppContent {
	c := content("alpha", "v", "a-staff", "AL")
	c.Roles = append(c.Roles, store.AppRole{Key: "chief", Name: store.Text{Th: "หัวหน้า"}, Roles: []string{"a-chief"}})
	c.Needs, c.Linked = []store.Need{loansNeed}, []store.Linked{loansTable()}
	return c
}

// apiTable is the same table behind an API that gives page by page.
func apiTable() store.Linked {
	t := loansTable()
	t.Object = "/loans"
	call := func(method, path string, p ...store.RestParam) *store.RestCall {
		return &store.RestCall{Method: method, Path: path, Params: p}
	}
	is := func(name string) store.RestParam { return store.RestParam{Name: name, Take: "is", Column: name} }
	t.Ops[0].Rest = call("GET", "/loans", is("state"), is("unit"), store.RestParam{Name: "amount_from", Take: "from", Column: "amount"}, store.RestParam{Name: "amount_to", Take: "to", Column: "amount"}, store.RestParam{Name: "q", Take: "q"}, store.RestParam{Name: "sort", Take: "sort"}, store.RestParam{Name: "page", Take: "page"})
	t.Ops[0].Rest.Paging = "page"
	t.Ops[1].Rest = call("GET", "/loans/{loan_no}")
	t.Ops[2].Rest = call("POST", "/loans")
	t.Ops[3].Rest = call("PATCH", "/loans/{loan_no}")
	t.Ops[4].Rest = call("DELETE", "/loans/{loan_no}")
	return t
}

// What could never work is refused when it is saved.
func TestLinkedTablesThatCannotWork(t *testing.T) {
	if err := app.CheckAppContent(loansContent()); err != nil {
		t.Fatal(err)
	}
	web := func(c *store.AppContent) {
		c.Needs[0].Kind, c.Linked[0] = "rest", apiTable()
	}
	c := loansContent()
	if web(c); app.CheckAppContent(c) != nil {
		t.Fatal(app.CheckAppContent(c))
	}
	type change = func(x *store.Linked)
	for what, f := range map[string]change{
		"a long name":                      func(x *store.Linked) { x.Key = "Loans Table" },
		"an unknown need":                  func(x *store.Linked) { x.Need = "other" },
		"every table":                      func(x *store.Linked) { x.Object = "public.*" },
		"a column twice":                   func(x *store.Linked) { x.Columns[1].Key = "loan_no" },
		"a column from nowhere":            func(x *store.Linked) { x.Columns[1].At = nil },
		"a column deep in a table":         func(x *store.Linked) { x.Columns[1].At = []string{"a", "b"} },
		"an unknown type":                  func(x *store.Linked) { x.Columns[1].Type = "blob" },
		"a role that is not":               func(x *store.Linked) { x.Columns[1].See = []string{"king"} },
		"a key that is not":                func(x *store.Linked) { x.ID = []string{"gone"} },
		"a hidden title":                   func(x *store.Linked) { x.Title = "note" },
		"a search in a hidden column":      func(x *store.Linked) { x.Ops[0].Find = []string{"note"} },
		"a filter by a hidden column":      func(x *store.Linked) { x.Ops[0].Filter = []string{"note"} },
		"an order by a hidden column":      func(x *store.Linked) { x.Ops[0].Sort = []string{"note"} },
		"a first order by a hidden column": func(x *store.Linked) { x.Ops[0].First = &store.LinkedSort{Column: "note"} },
		"a rule without a condition":       func(x *store.Linked) { x.Rows[0].Where = nil },
		"a rule by the name of a person":   func(x *store.Linked) { x.Rows[0].Where[0].From = "person.name" },
		"units below that are one":         func(x *store.Linked) { x.Rows[0].Where[0].From = "org.below" },
		"a text that is larger":            func(x *store.Linked) { x.Rows[0].Where[0].Op = "gt" },
		"an unknown comparison":            func(x *store.Linked) { x.Rows[0].Where[0].Op = "like" },
		"many values for one": func(x *store.Linked) {
			x.Rows[0].Where[0] = store.RowTest{Column: "unit", Op: "eq", Values: []string{"a", "b"}}
		},
		"a person in a condition of an action": func(x *store.Linked) { x.Ops[3].Where[0] = store.RowTest{Column: "unit", Op: "eq", From: "org.code"} },
		"an action twice":                      func(x *store.Linked) { x.Ops[3].Key = "add" },
		"two ways to open":                     func(x *store.Linked) { x.Ops[3] = x.Ops[1]; x.Ops[3].Key = "again" },
		"an unknown action":                    func(x *store.Linked) { x.Ops[3].Does = "truncate" },
		"an input twice":                       func(x *store.Linked) { x.Ops[2].Inputs = append(x.Ops[2].Inputs, x.Ops[2].Inputs[0]) },
		"an input that is written anyway":      func(x *store.Linked) { x.Ops[2].Inputs = append(x.Ops[2].Inputs, store.LinkedInput{Column: "unit"}) },
		"a new key for an old row":             func(x *store.Linked) { x.Ops[3].Inputs[0].Column = "loan_no" },
		"what the other side fills in":         func(x *store.Linked) { x.Columns[4].Found.Filled = true },
		"the smallest text":                    func(x *store.Linked) { x.Ops[2].Inputs[1].Min = "a" },
		"a smallest that is no number":         func(x *store.Linked) { x.Ops[2].Inputs[2].Min = "much" },
		"an attribute that is written":         func(x *store.Linked) { x.Ops[2].Set[0].From = "person.attr:grade" },
	} {
		c := loansContent()
		if f(&c.Linked[0]); !errors.Is(app.CheckAppContent(c), app.ErrInvalid) {
			t.Errorf("%s was taken", what)
		}
	}
	for what, f := range map[string]change{
		"no call":                  func(x *store.Linked) { x.Ops[1].Rest = nil },
		"another path":             func(x *store.Linked) { x.Ops[1].Rest.Path = "/pay/{loan_no}" },
		"a path that begins alike": func(x *store.Linked) { x.Ops[1].Rest.Path = "/loans-of-others" },
		"a way up":                 func(x *store.Linked) { x.Ops[1].Rest.Path = "/loans/../pay" },
		"a question":               func(x *store.Linked) { x.Ops[1].Rest.Path = "/loans/{loan_no}?all=1" },
		"a way up in disguise":     func(x *store.Linked) { x.Ops[1].Rest.Path = "/loans/%2e%2e/pay" },
		"a value of a row":         func(x *store.Linked) { x.Ops[1].Rest.Path = "/loans/{unit}" },
		"a key in a list":          func(x *store.Linked) { x.Ops[0].Rest.Path = "/loans/{loan_no}" },
		"reading with POST":        func(x *store.Linked) { x.Ops[1].Rest.Method = "POST" },
		"removing with GET":        func(x *store.Linked) { x.Ops[4].Rest.Method = "GET" },
		"a header of ours":         func(x *store.Linked) { x.Ops[2].Rest.Once = "Authorization" },
		"a header that decides":    func(x *store.Linked) { x.Ops[2].Rest.Once = "If-None-Match" },
		"unknown pages":            func(x *store.Linked) { x.Ops[0].Rest.Paging = "cursor" },
		"an unknown parameter":     func(x *store.Linked) { x.Ops[0].Rest.Params[0].Take = "sql" },
		"a line break":             func(x *store.Linked) { x.Ops[0].Rest.Params[0].Name = "a\nb" },
		"good that is bad":         func(x *store.Linked) { x.Ops[2].Rest.Good = []int{500} },
		"yes without a place":      func(x *store.Linked) { x.Ops[2].Rest.Yes = &store.RestYes{Is: []string{"ok"}} },
	} {
		c := loansContent()
		web(c)
		if f(&c.Linked[0]); !errors.Is(app.CheckAppContent(c), app.ErrInvalid) {
			t.Errorf("%s was taken", what)
		}
	}
}

// What is unfinished or does not fit any more is told before publishing.
func TestChecksOfLinkedTables(t *testing.T) {
	r := loans(t)
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	copied := func() *store.AppContent {
		var c store.AppContent
		must(t, json.Unmarshal([]byte(str(a.Draft)), &c))
		return &c
	}
	codes := func(c *store.AppContent) []string {
		t.Helper()
		l, err := r.s.CheckApp(r.ctx, a, c)
		must(t, err)
		var out []string
		for _, x := range l {
			if x.Tab == "linked" {
				out = append(out, x.Level+" "+x.Code)
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	if l := codes(copied()); len(l) != 0 {
		t.Fatalf("%v", l)
	}
	for want, f := range map[string]func(c *store.AppContent, x *store.Linked){
		"error need-unmatched": func(c *store.AppContent, x *store.Linked) {
			c.Needs = append(c.Needs, store.Need{Key: "other", Kind: "postgres"})
			x.Need = "other"
		},
		"error need-closed":      func(_ *store.AppContent, x *store.Linked) { x.Object = "private.pay" },
		"error linked-shape":     func(_ *store.AppContent, x *store.Linked) { x.Columns[1].At = []string{"gone"} },
		"error linked-no-rows":   func(_ *store.AppContent, x *store.Linked) { x.Rows = x.Rows[1:] },
		"error linked-no-key":    func(_ *store.AppContent, x *store.Linked) { x.ID = []string{"item"} },
		"error linked-no-open":   func(_ *store.AppContent, x *store.Linked) { x.Ops = slices.Delete(x.Ops, 1, 2) },
		"error op-column-needed": func(_ *store.AppContent, x *store.Linked) { x.Ops[2].Inputs = x.Ops[2].Inputs[1:] },
		"warning op-nobody":      func(_ *store.AppContent, x *store.Linked) { x.Ops[0].Roles = nil },
		"warning op-waits":       func(_ *store.AppContent, x *store.Linked) { x.Ops[3].Name.En = "Other" },
	} {
		c := copied()
		f(c, &c.Linked[0])
		if l := codes(c); !slices.Contains(l, want) {
			t.Errorf("%s is not said: %v", want, l)
		}
	}
	c := copied()
	if c.Linked[0].Rows[0].Where[0] = (store.RowTest{Column: "unit", Op: "eq"}); !slices.Contains(codes(c), "error linked-no-rows") {
		t.Errorf("a rule without a value: %v", codes(c))
	}
	r.alter(func(x *app.Source) {
		x.Marks = []app.Mark{{Object: "public.loans", At: []string{"amount"}, As: "closed"}}
	})
	if l := codes(copied()); !slices.Contains(l, "error op-closed") {
		t.Errorf("a closed column: %v", l)
	}
	// one that must be filled in over there, and may not even be named here
	r.db.set(func() {
		x := r.db.shape.Columns[0]
		x.Name, x.Label = "pay_no", "pay_no"
		r.db.shape.Columns = append(slices.Clone(r.db.shape.Columns), x)
	})
	r.alter(func(x *app.Source) {
		x.Marks = []app.Mark{{Object: "public.loans", At: []string{"pay_no"}, As: "closed"}}
	})
	_, err = r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", r.src) // the table is read anew
	must(t, err)
	if l, err := r.s.CheckApp(r.ctx, a, copied()); err != nil || strings.Contains(str(l), "pay_no") || !slices.Contains(codes(copied()), "error op-closed") {
		t.Errorf("a closed column that is needed: %s %v", str(l), err)
	}

	// a list that comes page by page has to be asked for the right rows over there
	y, err := r.s.SaveSource(r.ctx, sysAdmin, "", 0, apiSource())
	must(t, err)
	r.edit(func(c *store.AppContent) {
		c.Needs = append(c.Needs, store.Need{Key: "api", Kind: "rest", Name: store.Text{Th: "บริการ"}})
	})
	_, err = r.s.MatchNeed(r.ctx, designer, "alpha", "api", y.ID)
	must(t, err)
	a, err = r.s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	api := func(f func(x *store.Linked)) []string {
		c := copied()
		x := apiTable()
		x.Need = "api"
		f(&x)
		c.Linked = []store.Linked{x}
		return codes(c)
	}
	if l := api(func(*store.Linked) {}); !slices.Equal(l, []string{"warning linked-weak", "warning op-waits"}) {
		t.Errorf("%v", l)
	}
	for what, f := range map[string]func(x *store.Linked){
		"no place for the rule":        func(x *store.Linked) { x.Ops[0].Rest.Params[1].Column = "note"; x.Ops[0].Filter = nil },
		"many units for one parameter": func(x *store.Linked) { x.Rows[0].Where[0] = store.RowTest{Column: "unit", Op: "in", From: "org.below"} },
		"all but one unit":             func(x *store.Linked) { x.Rows[0].Where[0].Op = "ne" },
		"two rules of two columns": func(x *store.Linked) {
			x.Rows[1] = store.RowRule{Roles: []string{"chief"}, Where: []store.RowTest{{Column: "state", Op: "eq", Values: []string{"open"}}}}
		},
	} {
		if l := api(f); !slices.Contains(l, "error linked-rows-weak") {
			t.Errorf("%s: %v", what, l)
		}
	}
	for what, f := range map[string]func(x *store.Linked){
		"no parameter to search with":      func(x *store.Linked) { x.Ops[0].Rest.Params = x.Ops[0].Rest.Params[:2] },
		"the smallest and not the largest": func(x *store.Linked) { x.Ops[0].Rest.Params = slices.Delete(x.Ops[0].Rest.Params, 3, 4) },
		"a word between two others": func(x *store.Linked) {
			x.Ops[0].Rest.Params[0].Take = "from"
		},
	} {
		if l := api(f); !slices.Contains(l, "error linked-no-param") {
			t.Errorf("%s: %v", what, l)
		}
	}
	// what is added at an address of its own is looked for there first
	put := func(more ...int) []string {
		return api(func(x *store.Linked) {
			ops := []store.LinkedOp{x.Ops[0], x.Ops[2]}
			ops[1].Rest = &store.RestCall{Method: "PUT", Path: "/loans/{loan_no}"}
			for _, i := range more {
				ops = append(ops, x.Ops[i])
			}
			x.Ops = ops
		})
	}
	if l := put(); !slices.Contains(l, "error linked-no-open") {
		t.Errorf("nobody can look whether it is there: %v", l)
	}
	if l := put(1); slices.Contains(l, "error linked-no-open") {
		t.Errorf("%v", l)
	}
}

func apiSource() app.Source {
	x := app.Source{Name: store.Text{Th: "บริการ"}, Party: "Office", Open: []app.Grant{{App: "alpha", Objects: []string{"/loans"}, Write: true}}}
	x.Place.Kind, x.Place.Base = "rest", "https://api.example.test"
	return x
}

// Each block takes the operations it can show, and only in an app's own pages.
func TestOperationsOnPages(t *testing.T) {
	r := loans(t)
	n := 0
	page := func(widget string, data map[string]any) string {
		t.Helper()
		n++
		key := fmt.Sprintf("p-%d", n)
		_, err := r.s.PutScreen(r.ctx, designer, store.Screen{Key: key, Name: key, Kind: "portal", Layout: map[string]any{"rows": []any{
			map[string]any{"cols": []any{map[string]any{"width": 12, "widget": widget, "data": data}}}}}})
		must(t, err)
		return key
	}
	codes := func(key string, site bool) (out []string) {
		t.Helper()
		a, err := r.s.S.GetApp(r.ctx, "alpha")
		must(t, err)
		a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Key: "p", Label: store.Text{Th: "ยืม"}, Kind: "page", Ref: key})
		if site {
			a.Draft.Site = &store.AppSite{On: true, Title: store.Text{Th: "site"}, Pages: []store.SitePage{{Key: key, Title: store.Text{Th: "page"}}}, Accounts: "none"}
		}
		l, err := r.s.CheckApp(r.ctx, a, &a.Draft)
		must(t, err)
		for _, x := range l {
			if x.Tab == "linked" {
				out = append(out, x.Code)
			}
		}
		return out
	}
	op := func(name string) []any { return []any{map[string]any{"op": name}} }
	for _, x := range []struct {
		widget string
		data   map[string]any
		want   string
	}{
		{"records", map[string]any{"op": "loans.list", "add": "loans.add", "acts": op("loans.remove")}, ""},
		{"record", map[string]any{"op": "loans.open", "save": "loans.change", "remove": "loans.remove"}, ""},
		{"action", map[string]any{"op": "loans.remove"}, ""},
		{"records", nil, ""},
		{"records", map[string]any{"op": "loans.open"}, "page-op-kind"},
		{"record", map[string]any{"op": "loans.list"}, "page-op-kind"},
		{"action", map[string]any{"op": "loans.add"}, "page-op-kind"},
		{"action", map[string]any{"op": "loans.change"}, "page-op-kind"}, // it asks for something
		{"records", map[string]any{"op": "loans.list", "add": "loans.change"}, "page-op-kind"},
		{"records", map[string]any{"op": "loans.list", "acts": op("loans.change")}, "page-op-kind"},
		{"record", map[string]any{"op": "loans.open", "save": "loans.add"}, "page-op-kind"},
		{"record", map[string]any{"op": "loans.open", "remove": "loans.change"}, "page-op-kind"},
		{"records", map[string]any{"op": "loans.gone"}, "page-op"},
		{"records", map[string]any{"op": "other.list"}, "page-op"},
	} {
		if l := strings.Join(codes(page(x.widget, x.data), false), " "); l != x.want {
			t.Errorf("%s %s: %q, want %q", x.widget, str(x.data), l, x.want)
		}
	}
	if l := codes(page("records", map[string]any{"op": "loans.list"}), true); !slices.Equal(l, []string{"page-op-site"}) {
		t.Errorf("a page of the site: %v", l)
	}
	for _, bad := range []map[string]any{{"sql": "x"}, {"size": 13}, {"op": 1}, {"op": "x"}, {"acts": "x"}, {"acts": []any{map[string]any{"op": "loans.remove", "tone": "pink"}}}, {"after": map[string]any{"go": "away"}}} {
		if _, err := r.s.PutScreen(r.ctx, designer, store.Screen{Key: "p-bad", Name: "x", Kind: "portal", Layout: map[string]any{"rows": []any{
			map[string]any{"cols": []any{map[string]any{"width": 12, "widget": "records", "data": bad}}}}}}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", str(bad), err)
		}
	}

	// such an app needs no case type, and what people see is the frozen page
	key := page("records", map[string]any{"op": "loans.list", "open": map[string]any{"page": page("record", map[string]any{"op": "loans.open"})}})
	r.edit(func(c *store.AppContent) {
		c.Parts, c.Menu = nil, []store.AppMenu{{Key: "p", Label: store.Text{Th: "ยืม"}, Kind: "page", Ref: key}}
	})
	r.rel = r.release("alpha")
	if len(r.rel.Content.Screens) != 2 {
		t.Errorf("the release holds %d pages", len(r.rel.Content.Screens))
	}
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "ok" {
		t.Errorf("%+v", x)
	}
}

// A pack takes the tables along, and neither systems nor approvals.
func TestLinkedTablesInAPack(t *testing.T) {
	r := loans(t)
	data, name, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	must(t, err)
	b, err := importer.Parse(name, data, importer.Options{})
	must(t, err)
	s := app.New(newStore(t), nil, []byte("x"))
	_, err = importer.Commit(r.ctx, s, designer, b, name)
	must(t, err)
	a, err := s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	was, err := r.s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	mine, theirs := a.Draft.Linked, slices.Clone(was.Draft.Linked)
	if len(mine) != 1 || len(theirs) != 1 || a.Status != "draft" {
		t.Fatalf("%+v", a)
	}
	x := mine[0]
	x.Hands, theirs[0].Hands = nil, nil
	if str(x) != str(theirs[0]) || str(a.Draft.Needs) != str(was.Draft.Needs) {
		t.Errorf("%s\nis not\n%s", str(x), str(theirs[0]))
	}
	v, err := s.LinkedOf(r.ctx, designer, "alpha", 0)
	if err != nil || len(v.Systems) != 0 || len(v.Needs) != 1 || v.Needs[0].State != "unmatched" || slices.ContainsFunc(v.Ops, func(o app.OpToApprove) bool { return o.State != "waits" }) {
		t.Errorf("%+v %v", v, err)
	}
}

// Only the files of this part call the drivers, and the drivers know nothing of us.
func TestBordersOfTheDrivers(t *testing.T) {
	may := []string{"datarun.go", "linked.go", "linkedref.go", "sourcecalls.go", "sourcekey.go", "sources.go"}
	drivers, ours := regexp.MustCompile(`"[^"]*/pkg/connect[^"]*"`), regexp.MustCompile(`"[^"]*/backend/internal[^"]*"`)
	look := func(dir string, re *regexp.Regexp, but []string) {
		n := 0
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			n++
			b, err := os.ReadFile(path)
			if err == nil && re.Match(b) && !slices.Contains(but, filepath.Base(path)) {
				t.Errorf("%s imports %s", path, re.Find(b))
			}
			return err
		})
		if err != nil || n == 0 {
			t.Errorf("%s: %d files, %v", dir, n, err)
		}
	}
	look(".", drivers, may)
	look("../store", drivers, nil)
	look("../api", drivers, nil)
	look("../../pkg", ours, nil)
}
