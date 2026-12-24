package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// ---- a system outside that lives in this process

type farCells = map[string]*string

// farDB is a driver over one table. It counts what is asked of it and keeps
// the last question, so that a test sees what would have left the house.
type farDB struct {
	mu      sync.Mutex
	shape   connect.Shape
	rows    []farCells
	calls   int
	writes  int
	ask     *connect.Ask
	change  *connect.Change
	secrets []string
	down    string // the host that does not answer
	fail    error  // the answer to everything
	lost    error  // the answer to a write that went through
	fate    connect.Fate
	hold    chan struct{} // calls wait for it
	ended   int           // how often its connections were closed
}

func (d *farDB) come(ctx context.Context, l *connect.Link) error {
	d.mu.Lock()
	d.calls++
	d.secrets = append(d.secrets, l.Secret)
	fail, hold := d.fail, d.hold
	if d.down != "" && d.down == l.Place.Host {
		fail = &connect.Fault{Kind: connect.Down, Code: "connect"}
	}
	d.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return &connect.Fault{Kind: connect.Slow}
		}
	}
	return fail
}

func (d *farDB) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls
}

func (d *farDB) set(change func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	change()
}

func farFits(t *connect.Table, r farCells, c connect.Cond) bool {
	switch c := c.(type) {
	case connect.All:
		return !slices.ContainsFunc(c, func(x connect.Cond) bool { return !farFits(t, r, x) })
	case connect.Any:
		return slices.ContainsFunc(c, func(x connect.Cond) bool { return farFits(t, r, x) })
	case connect.Test:
		col := t.Column(c.Column)
		v := r[col.At[0]]
		if c.Op == "empty" || c.Op == "filled" {
			return (v == nil || *v == "") == (c.Op == "empty")
		}
		if v == nil {
			return false
		}
		switch c.Op {
		case "eq", "in":
			return slices.Contains(c.Values, *v)
		case "ne":
			return !slices.Contains(c.Values, *v)
		case "contains":
			return strings.Contains(*v, c.Values[0])
		case "gt":
			return connect.Compare(col.Type, *v, c.Values[0]) > 0
		case "gte":
			return connect.Compare(col.Type, *v, c.Values[0]) >= 0
		case "lt":
			return connect.Compare(col.Type, *v, c.Values[0]) < 0
		case "lte":
			return connect.Compare(col.Type, *v, c.Values[0]) <= 0
		}
	}
	return false
}

func farAll(t *connect.Table, r farCells, l []connect.Test) bool {
	return !slices.ContainsFunc(l, func(x connect.Test) bool { return !farFits(t, r, x) })
}

func farRow(t *connect.Table, r farCells, keys []string) *connect.Row {
	out := &connect.Row{Cells: farCells{}}
	for _, k := range t.ID {
		if v := r[t.Column(k).At[0]]; v != nil {
			out.Key = append(out.Key, *v)
		}
	}
	for _, k := range keys {
		out.Cells[k] = r[t.Column(k).At[0]]
	}
	return out
}

func (d *farDB) Test(ctx context.Context, l *connect.Link) connect.Report {
	if err := d.come(ctx, l); err != nil {
		return connect.Report{Step: "connect", Code: "connect", Detail: "a detail for the log"}
	}
	return connect.Report{OK: true, Version: "17", Reads: 1, Writes: 1}
}

func (d *farDB) Objects(ctx context.Context, l *connect.Link, _ string) ([]connect.Object, error) {
	return []connect.Object{{Object: "public.loans", Kind: "table", Read: true, Write: true}, {Object: "private.pay", Kind: "table", Read: true}}, d.come(ctx, l)
}

func (d *farDB) Shape(ctx context.Context, l *connect.Link, object string) (*connect.Shape, error) {
	if err := d.come(ctx, l); err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if object != d.shape.Object {
		return nil, &connect.Fault{Kind: connect.Broken, Code: "other-shape"}
	}
	x := d.shape
	x.Columns = slices.Clone(x.Columns)
	return &x, nil
}

func (d *farDB) List(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Page, error) {
	if err := d.come(ctx, l); err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ask = a
	out, at := &connect.Page{How: "exact"}, (a.Page-1)*a.Size
	for _, r := range d.rows {
		found := a.Q == "" || slices.ContainsFunc(a.Find, func(k string) bool {
			return farFits(t, r, connect.Test{Column: k, Op: "contains", Values: []string{a.Q}})
		})
		if !found || !farFits(t, r, a.Rows) || !farAll(t, r, a.Where) || !farAll(t, r, a.Filter) {
			continue
		}
		if out.Total++; out.Total > at && len(out.Rows) < a.Size {
			out.Rows = append(out.Rows, *farRow(t, r, a.Columns))
		}
	}
	out.More = out.Total > at+a.Size
	return out, nil
}

func (d *farDB) find(t *connect.Table, key []string, rows connect.Cond, where []connect.Test) int {
	return slices.IndexFunc(d.rows, func(r farCells) bool {
		return slices.Equal(farRow(t, r, nil).Key, key) && farFits(t, r, rows) && farAll(t, r, where)
	})
}

func (d *farDB) Open(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Row, error) {
	if err := d.come(ctx, l); err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ask = a
	i := d.find(t, a.Key, a.Rows, a.Where)
	if i < 0 {
		return nil, &connect.Fault{Kind: connect.Gone}
	}
	return farRow(t, d.rows[i], a.Columns), nil
}

func farBack(t *connect.Table, r farCells, w *connect.Change) *connect.Row {
	if w.Back == nil || !farFits(t, r, w.Rows) || !farAll(t, r, w.Back.Where) {
		return nil
	}
	return farRow(t, r, w.Back.Columns)
}

// Write holds the table from the first look to the end, as a lock on the row does.
func (d *farDB) Write(ctx context.Context, l *connect.Link, t *connect.Table, w *connect.Change, sent func(proof []byte) error) (*connect.Row, error) {
	if err := d.come(ctx, l); err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.change = w
	at, next := -1, farCells{}
	if w.Does != "add" {
		if at = d.find(t, w.Key, w.Rows, w.Where); at < 0 {
			return nil, &connect.Fault{Kind: connect.Gone}
		}
		maps.Copy(next, d.rows[at])
		if w.Differs != nil {
			if l := w.Differs(farRow(t, next, w.Seen)); len(l) > 0 {
				return nil, &connect.Fault{Kind: connect.Changed, Now: farBack(t, next, w), Differ: l}
			}
		}
	}
	for _, m := range []farCells{w.Values, w.Set} {
		for k, v := range m {
			next[t.Column(k).At[0]] = v
		}
	}
	if w.Does != "remove" && !farFits(t, next, w.Rows) {
		return nil, &connect.Fault{Kind: connect.Refused, Code: "not-yours"}
	}
	if w.Does == "add" && d.find(t, farRow(t, next, nil).Key, connect.All{}, nil) >= 0 {
		return nil, &connect.Fault{Kind: connect.Refused, Code: "unique", Fields: []connect.FieldFault{{Column: "loan_no", Code: "unique"}, {Column: "note", Code: "unique"}}}
	}
	if err := sent([]byte(`{"tx":"1"}`)); err != nil {
		return nil, err
	}
	d.writes++
	switch w.Does {
	case "add":
		d.rows = append(d.rows, next)
	case "change":
		d.rows[at] = next
	default:
		d.rows = slices.Delete(d.rows, at, at+1)
	}
	if d.lost != nil {
		return nil, d.lost
	}
	if w.Does == "remove" {
		return nil, nil
	}
	return farBack(t, next, w), nil
}

func (d *farDB) Settle(ctx context.Context, l *connect.Link, _ []byte) (connect.Fate, error) {
	if err := d.come(ctx, l); err != nil {
		return connect.CannotSay, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.fate, nil
}

func (d *farDB) Forget(string) {}
func (d *farDB) Close()        { d.set(func() { d.ended++ }) }

func farCellsOf(m map[string]string) farCells {
	out := farCells{}
	for k, v := range m {
		out[k] = &v
	}
	return out
}

func newFarDB() *farDB {
	text := func(name string, most int) connect.ShapeColumn {
		return connect.ShapeColumn{Name: name, Label: name, Type: "text", Found: connect.Found{Type: "text", Max: most}, Add: true, Change: true}
	}
	no, state, sum := text("loan_no", 20), text("state", 0), text("amount", 0)
	no.Found.Needed = true
	state.Type, state.Options = "choice", []string{"open", "closed"}
	sum.Type, sum.Found.Type, sum.Decimals, sum.Least, sum.Most = "number", "numeric(10,2)", ptr(2), "-99999999.99", "99999999.99"
	return &farDB{
		shape: connect.Shape{Object: "public.loans", Schema: "public", Name: "loans", Kind: "table", Key: []string{"loan_no"}, May: []string{"list", "open", "add", "change", "remove"},
			Along: []string{"public.parts"}, Columns: []connect.ShapeColumn{no, text("item", 10), text("unit", 0), state, sum, text("note", 0), text("citizen", 0)}},
		rows: []farCells{
			farCellsOf(map[string]string{"loan_no": "L1", "item": "tent", "unit": "AG1", "state": "open", "amount": "10.50", "note": "n1", "citizen": "1101"}),
			farCellsOf(map[string]string{"loan_no": "L2", "item": "lamp", "unit": "AG2", "state": "open", "amount": "2", "note": "n2", "citizen": "1102"}),
			farCellsOf(map[string]string{"loan_no": "L3", "item": "rope", "unit": "AG1", "state": "closed", "amount": "3", "note": "n3", "citizen": "1103"}),
			farCellsOf(map[string]string{"loan_no": "L4", "item": "boat", "state": "open", "amount": "4", "note": "n4", "citizen": "1104"}), // of no unit
		},
	}
}

// ---- an app that works with it

// loansTable is a table of which the clerks of a unit get the rows of their
// unit, and the chiefs all of them with a column nobody else sees.
func loansTable() store.Linked {
	col := func(key, typ string) store.LinkedColumn {
		return store.LinkedColumn{Key: key, At: []string{key}, Label: store.Text{Th: key, En: key}, Type: typ, Found: store.Found{Type: "text"}}
	}
	note, citizen := col("note", "text"), col("citizen", "text")
	note.See, citizen.Personal = []string{"chief"}, true
	both, chief, in := []string{"clerk", "chief"}, []string{"chief"}, func(l ...string) (out []store.LinkedInput) {
		for _, k := range l {
			out = append(out, store.LinkedInput{Column: k, Needed: k == "loan_no" || k == "item"})
		}
		return out
	}
	shown := []string{"loan_no", "item", "unit", "state", "amount", "note"}
	return store.Linked{Key: "loans", Name: store.Text{Th: "การยืม", En: "Loans"}, Need: "loans_db", Object: "public.loans",
		Columns: []store.LinkedColumn{col("loan_no", "text"), col("item", "text"), col("unit", "text"), col("state", "choice"), col("amount", "money"), note, citizen},
		ID:      []string{"loan_no"}, Title: "item",
		Rows: []store.RowRule{{Roles: []string{"clerk"}, Where: []store.RowTest{{Column: "unit", Op: "eq", From: "org.code"}}}, {Roles: chief, All: true}},
		Ops: []store.LinkedOp{
			{Key: "list", Does: "list", Roles: both, Columns: shown, Find: []string{"item"}, Filter: []string{"state", "unit", "amount"}, Sort: []string{"item"}},
			{Key: "open", Does: "open", Roles: both, Columns: append(slices.Clone(shown), "citizen")},
			{Key: "add", Does: "add", Name: store.Text{Th: "ยืม", En: "Lend"}, Roles: []string{"clerk"}, Inputs: in("loan_no", "item", "amount", "state"),
				Set: []store.LinkedSet{{Column: "unit", From: "org.code"}}},
			{Key: "change", Does: "change", Roles: both, Inputs: in("item", "amount", "state", "unit"), Where: []store.RowTest{{Column: "state", Op: "eq", Values: []string{"open"}}}},
			{Key: "remove", Does: "remove", Roles: chief},
		}}
}

type loanRun struct {
	*appRun
	db            *farDB
	src           string
	rel           *store.AppRelease
	ana, ben, cho app.Actor
}

const farSecret = "correct-horse-battery"

// loans is the app alpha with a linked table in use: approved by a second
// person, and three people at work. change is made to the table before.
func loans(t *testing.T, change ...func(c *store.AppContent)) *loanRun {
	t.Helper()
	t.Setenv("CM_DATA_KEY", "a key of the tests")
	r := &loanRun{appRun: twoApps(t), db: newFarDB()}
	app.SetDriver(r.s, "postgres", r.db)
	for _, o := range []*store.Organization{org("AG1", ""), org("AG2", ""), org("AG11", "AG1")} {
		_, err := r.s.SaveOrg(r.ctx, sysAdmin, o)
		must(t, err)
	}
	who := func(id, unit string, roles ...string) app.Actor {
		put(t, r.s, r.ctx, person(id, unit, roles...))
		return app.Actor{ID: id, Name: id, Roles: roles}
	}
	r.ana, r.ben, r.cho = who("ana", "AG1", "a-staff"), who("ben", "AG2", "a-staff"), who("cho", "AG1", "a-chief")
	r.src = r.system("db.example.test")
	r.edit(func(c *store.AppContent) {
		c.Roles = append(c.Roles, store.AppRole{Key: "chief", Name: store.Text{Th: "หัวหน้า"}, Roles: []string{"a-chief"}})
		c.Needs, c.Linked = []store.Need{loansNeed}, []store.Linked{loansTable()}
		for _, f := range change {
			f(c)
		}
	})
	if f, err := r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", r.src); err != nil || !f.Fits {
		t.Fatalf("%+v %v", f, err)
	}
	r.rel = r.release("alpha")
	r.approve(approver)
	return r
}

// system writes a system down, with its secret.
func (r *loanRun) system(host string) string {
	r.t.Helper()
	v, err := r.s.SaveSource(r.ctx, sysAdmin, "", 0, app.Source{Name: store.Text{Th: "ทะเบียน " + host}, Party: "Office of loans",
		Place: connect.Place{Kind: "postgres", Host: host, Database: "loans", User: "reader"},
		Open:  []app.Grant{{App: "alpha", Objects: []string{"public.*"}, Write: true}}})
	must(r.t, err)
	_, err = r.s.SetSourceSecret(r.ctx, sysAdmin, v.ID, farSecret)
	must(r.t, err)
	return v.ID
}

// edit saves the draft, with whoever may open the app, as its designer.
func (r *loanRun) edit(change func(c *store.AppContent)) *store.App {
	r.t.Helper()
	return r.editBy(designer, change)
}

func (r *loanRun) editBy(by app.Actor, change func(c *store.AppContent)) *store.App {
	r.t.Helper()
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	must(r.t, err)
	// a copy, as a browser has one
	var c store.AppContent
	must(r.t, json.Unmarshal([]byte(str(a.Draft)), &c))
	change(&c)
	in := app.AppEdit{Rev: a.Rev, Draft: &c}
	if by.ID == designer.ID {
		in.Access = &store.AppAccess{Roles: []string{"a-staff", "a-chief"}, Members: a.Access.Members}
	}
	a, err = r.s.SaveApp(r.ctx, by, "alpha", in)
	must(r.t, err)
	return a
}

// alter changes the system as its administrator does.
func (r *loanRun) alter(change func(x *app.Source)) {
	r.t.Helper()
	x := r.source()
	change(&x)
	_, err := r.s.SaveSource(r.ctx, sysAdmin, x.ID, x.Rev, x)
	must(r.t, err)
}

func (r *loanRun) source() app.Source {
	r.t.Helper()
	l, err := r.s.SourceViews(r.ctx, sysAdmin)
	must(r.t, err)
	i := slices.IndexFunc(l, func(v *app.SourceView) bool { return v.ID == r.src })
	if i < 0 {
		r.t.Fatal("the system is gone")
	}
	return l[i].Source
}

// ops are the operations of the release that need a second person.
func (r *loanRun) ops(by app.Actor) map[string]app.OpToApprove {
	r.t.Helper()
	v, err := r.s.LinkedOf(r.ctx, by, "alpha", r.rel.No)
	must(r.t, err)
	out := map[string]app.OpToApprove{}
	for _, o := range v.Ops {
		out[o.Op] = o
	}
	return out
}

func (r *loanRun) approve(by app.Actor) {
	r.t.Helper()
	for name, o := range r.ops(by) {
		if o.State == "approved" {
			continue
		}
		x, err := r.s.ApproveLinked(r.ctx, by, "alpha", app.Approving{Release: r.rel.No, Op: name, Sum: o.Sum, OK: true})
		must(r.t, err)
		if x.State != "approved" {
			r.t.Fatalf("%+v", x)
		}
	}
}

// ---- what a page gets

type answered struct {
	Outcome, Code, Reference, Request, State string
	Args                                     map[string]string
	Again                                    bool
	Columns                                  []string
	Rows                                     []app.RowLine
	Row, Now                                 *app.RecordView
	Fields                                   []connect.FieldFault
}

// got is an answer as it goes over the wire.
func (r *loanRun) got(v any, err error) answered {
	r.t.Helper()
	must(r.t, err)
	x, err := gotFrom(v)
	must(r.t, err)
	return x
}

func gotFrom(v any) (x answered, err error) {
	b, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(b, &x)
	}
	return x, err
}

func (r *loanRun) list(by app.Actor, in app.RowsAsk) answered {
	r.t.Helper()
	return r.got(r.s.RecordRows(r.in(by, "alpha"), by, "loans.list", in))
}

func (r *loanRun) open(by app.Actor, ref string) answered {
	r.t.Helper()
	return r.got(r.s.RecordRow(r.in(by, "alpha"), by, "loans.open", app.RowAsk{Ref: ref}))
}

func (r *loanRun) run(by app.Actor, op string, in app.RunAsk) answered {
	r.t.Helper()
	return r.got(r.s.RecordRun(r.in(by, "alpha"), by, op, in))
}

// ref is the name of a row in an address, as the chief gets it.
func (r *loanRun) ref(no string) string {
	r.t.Helper()
	x := r.list(r.cho, app.RowsAsk{})
	for _, l := range x.Rows {
		if l.Cells[0] == no {
			return l.Ref
		}
	}
	r.t.Fatalf("no row %s: %+v", no, x)
	return ""
}

func (r *loanRun) trail(action string) (out []*store.Audit) {
	r.t.Helper()
	l, err := r.s.S.ListAudit(r.ctx, r.src, 0)
	must(r.t, err)
	for _, x := range l {
		if x.Action == action {
			out = append(out, x)
		}
	}
	return out
}

// quiet fails when something was asked of the system meanwhile.
func (r *loanRun) quiet(what string, do func() (any, error), want error) {
	r.t.Helper()
	n := r.db.count()
	v, err := do()
	if r.db.count() != n {
		r.t.Errorf("%s: the system was asked", what)
	}
	if want == nil && err == nil || want != nil && !errors.Is(err, want) {
		r.t.Errorf("%s: %+v %v", what, v, err)
	}
}
