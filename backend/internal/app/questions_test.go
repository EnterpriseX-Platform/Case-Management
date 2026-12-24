package app_test

// What one call asks the database. A page may cost some questions; it must not
// cost more of them because there are more cases, people, lists or roles, and
// what every page needs is not read again while nobody changed it.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// questioned counts what is asked of a store, by the name of the question.
type questioned struct {
	store.Store
	n map[string]int
}

func (q *questioned) all() int {
	t := 0
	for _, n := range q.n {
		t += n
	}
	return t
}

// during counts the questions of one call.
func (q *questioned) during(do func()) map[string]int {
	q.n = map[string]int{}
	do()
	return q.n
}

func (q *questioned) ListProcesses(ctx context.Context) ([]*store.ProcessDef, error) {
	q.n["ListProcesses"]++
	return q.Store.ListProcesses(ctx)
}
func (q *questioned) GetProcess(ctx context.Context, key string) (*store.ProcessDef, error) {
	q.n["GetProcess"]++
	return q.Store.GetProcess(ctx, key)
}
func (q *questioned) ListVersions(ctx context.Context, key string) ([]*store.Version, error) {
	q.n["ListVersions"]++
	return q.Store.ListVersions(ctx, key)
}
func (q *questioned) GetVersion(ctx context.Context, id string) (*store.Version, error) {
	q.n["GetVersion"]++
	return q.Store.GetVersion(ctx, id)
}
func (q *questioned) GetBindings(ctx context.Context, id string) ([]store.Binding, error) {
	q.n["GetBindings"]++
	return q.Store.GetBindings(ctx, id)
}
func (q *questioned) GetForm(ctx context.Context, key string) (*store.Form, error) {
	q.n["GetForm"]++
	return q.Store.GetForm(ctx, key)
}
func (q *questioned) ListForms(ctx context.Context) ([]*store.Form, error) {
	q.n["ListForms"]++
	return q.Store.ListForms(ctx)
}
func (q *questioned) GetUser(ctx context.Context, id string) (*store.UserProfile, error) {
	q.n["GetUser"]++
	return q.Store.GetUser(ctx, id)
}
func (q *questioned) ListUsers(ctx context.Context) ([]*store.UserProfile, error) {
	q.n["ListUsers"]++
	return q.Store.ListUsers(ctx)
}
func (q *questioned) GetOrg(ctx context.Context, code string) (*store.Organization, error) {
	q.n["GetOrg"]++
	return q.Store.GetOrg(ctx, code)
}
func (q *questioned) ListOrgs(ctx context.Context) ([]*store.Organization, error) {
	q.n["ListOrgs"]++
	return q.Store.ListOrgs(ctx)
}
func (q *questioned) GetDoc(ctx context.Context, kind, key string, out any) error {
	q.n["GetDoc"]++
	return q.Store.GetDoc(ctx, kind, key, out)
}
func (q *questioned) ListDocs(ctx context.Context, kind, prefix string) ([]json.RawMessage, error) {
	q.n["ListDocs"]++
	return q.Store.ListDocs(ctx, kind, prefix)
}
func (q *questioned) GetCase(ctx context.Context, id string) (*store.Case, error) {
	q.n["GetCase"]++
	return q.Store.GetCase(ctx, id)
}
func (q *questioned) CaseHeads(ctx context.Context, h store.HeadQuery) ([]*store.Case, error) {
	q.n["CaseHeads"]++
	return q.Store.CaseHeads(ctx, h)
}
func (q *questioned) CasesSince(ctx context.Context, keys []string, since time.Time, dates []string, limit int) ([]*store.Case, error) {
	q.n["CasesSince"]++
	return q.Store.CasesSince(ctx, keys, since, dates, limit)
}
func (q *questioned) GetWork(ctx context.Context, id string) (*store.Work, error) {
	q.n["GetWork"]++
	return q.Store.GetWork(ctx, id)
}
func (q *questioned) ListWork(ctx context.Context, f store.WorkFilter) ([]*store.Work, error) {
	q.n["ListWork"]++
	return q.Store.ListWork(ctx, f)
}
func (q *questioned) WorkOf(ctx context.Context, user string, roles []string) ([]store.WorkHead, error) {
	q.n["WorkOf"]++
	return q.Store.WorkOf(ctx, user, roles)
}
func (q *questioned) OpenWorkHeads(ctx context.Context, app string) ([]store.WorkHead, error) {
	q.n["OpenWorkHeads"]++
	return q.Store.OpenWorkHeads(ctx, app)
}
func (q *questioned) ListQueues(ctx context.Context) ([]*store.Queue, error) {
	q.n["ListQueues"]++
	return q.Store.ListQueues(ctx)
}
func (q *questioned) ListAccess(ctx context.Context) ([]*store.AccessPolicy, error) {
	q.n["ListAccess"]++
	return q.Store.ListAccess(ctx)
}
func (q *questioned) ListViews(ctx context.Context) ([]*store.WorkView, error) {
	q.n["ListViews"]++
	return q.Store.ListViews(ctx)
}
func (q *questioned) ListApps(ctx context.Context) ([]*store.App, error) {
	q.n["ListApps"]++
	return q.Store.ListApps(ctx)
}
func (q *questioned) GetAppRelease(ctx context.Context, app string, no int) (*store.AppRelease, error) {
	q.n["GetAppRelease"]++
	return q.Store.GetAppRelease(ctx, app, no)
}
func (q *questioned) Stamp(ctx context.Context, kinds ...string) (string, error) {
	q.n["Stamp"]++
	return q.Store.Stamp(ctx, kinds...)
}

// crowd opens cases that each have somebody of their own: who opened it, an
// organisation, and a piece of work waiting for one more person.
func (r *dashRun) crowd(from, to int) {
	r.t.Helper()
	ok := func(err error) {
		r.t.Helper()
		if err != nil {
			r.t.Fatal(err)
		}
	}
	for i := from; i < to; i++ {
		id, due := fmt.Sprintf("q%03d", i), at("2026-12-01")
		ok(r.s.S.PutUser(r.ctx, &store.UserProfile{ID: "p" + id, Name: "Person " + id, Active: true}))
		ok(r.s.S.PutUser(r.ctx, &store.UserProfile{ID: "w" + id, Name: "Worker " + id, Active: true}))
		ok(r.s.S.PutOrg(r.ctx, &store.Organization{Code: "O" + id, Name: "Office " + id, Active: true}))
		ok(r.s.S.PutCase(r.ctx, &store.Case{ID: id, Number: "N" + id, Title: id, ProcessKey: "bud", VersionID: "bud-1", Status: "running", Stage: "stage", CreatedBy: "p" + id,
			Organization: "O" + id, CreatedAt: at("2026-11-25"), UpdatedAt: at("2026-11-25"), Instance: &engine.Instance{ID: id, Vars: map[string]any{"agency": "a", "amount": 5.0}}}))
		ok(r.s.S.PutWork(r.ctx, &store.Work{WorkItem: engine.WorkItem{ID: "k" + id, Name: "Check", Node: "n", Role: "clerk", Assignee: "w" + id, DueAt: &due}, CaseID: id, CaseNumber: "N" + id,
			Status: store.WorkClaimed, CreatedAt: at("2026-11-25")}))
	}
}

// fresh is a server that just started over the same data: it knows nothing yet.
func (r *dashRun) fresh(q *questioned) *app.Service {
	s := app.New(q, nil, []byte("x"))
	s.Now = func() time.Time { return r.now }
	return s
}

func TestQuestionsOfAListDoNotGrowWithCases(t *testing.T) {
	r := dashSetup(t)
	q := &questioned{Store: r.s.S, n: map[string]int{}}
	if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:bud", Level: "view"}}}); err != nil {
		t.Fatal(err)
	}
	v := list("number stage createdBy organisation assignee data.amount")
	v.GroupBy, v.SortBy, v.Size = "createdBy", "assignee", 20
	org := list("number")
	org.GroupBy = "organisation"
	open := func(v store.WorkView) func(app.Actor, int) map[string]int {
		return func(by app.Actor, cases int) map[string]int {
			s := r.fresh(q)
			return q.during(func() {
				a, err := s.CaseTable(r.ctx, by, app.ListAsk{WorkView: v})
				if err != nil || a.Total != cases || len(a.Groups) != cases {
					t.Fatalf("%+v %v, want %d cases, each a group", a, err, cases)
				}
			})
		}
	}
	panel := func(w store.Widget) func(app.Actor, int) map[string]int {
		return func(by app.Actor, cases int) map[string]int {
			s := r.fresh(q)
			return q.during(func() {
				a, err := s.Query(r.ctx, by, w, app.DashFilter{Days: 60})
				if err != nil {
					t.Fatal(err)
				}
				n := 0
				for _, row := range a.Rows {
					k, ok := row[1].(int)
					if !ok {
						t.Fatalf("%s: %v is no count", w.Type, row)
					}
					n += k
				}
				if n != cases {
					t.Fatalf("%s: %v, want %d cases in all", w.Type, a.Rows, cases)
				}
			})
		}
	}
	count := []store.Measure{{Agg: "count"}}
	calls := map[string]func(app.Actor, int) map[string]int{
		"a list by person":       open(v),
		"a list by organisation": open(org),
		"cases by person":        panel(store.Widget{Type: "chart", GroupBy: "createdBy", Limit: 1000, Measures: count}),
		"open work in time":      panel(store.Widget{Type: "sla"}),
		"open work by person":    panel(store.Widget{Type: "chart", Source: "work", GroupBy: "assignee", Limit: 1000, Measures: count}),
	}
	many := app.Actor{ID: "c1", Roles: []string{"clerk"}}
	for i := range 30 {
		many.Roles = append(many.Roles, fmt.Sprintf("role%d", i))
	}
	r.crowd(0, 70) // beyond what is asked one by one
	few := map[string]int{}
	for name, call := range calls {
		n := call(clerk, 70)
		few[name] = q.all()
		if n["ListVersions"] > 6 || n["GetVersion"] > 8 { // two case types with a version each
			t.Errorf("%s reads versions again and again: %v", name, n)
		}
		if call(many, 70); q.all() > few[name] {
			t.Errorf("%s: %d questions for one role, %d for thirty: %v", name, few[name], q.all(), q.n)
		}
	}
	r.crowd(70, 210)
	for name, call := range calls {
		if call(clerk, 210); q.all() > few[name] {
			t.Errorf("%s: %d questions about 70 cases, %d about 210: %v", name, few[name], q.all(), q.n)
		}
	}
}

// What a list and a dashboard know of the case types is read once and then
// again only when somebody, on whichever server, changed something of it.
func TestWordsAreReadWhenTheyChange(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a"})
	q := &questioned{Store: r.s.S, n: map[string]int{}}
	s := r.fresh(q)
	v := list("number caseType")
	w := store.Widget{Type: "chart", GroupBy: "processKey", Measures: []store.Measure{{Agg: "count"}}}
	column, group := "", ""
	look := func() {
		a, err := s.CaseTable(r.ctx, dashBoss, app.ListAsk{WorkView: v})
		if err != nil {
			t.Fatal(err)
		}
		x, err := s.Query(r.ctx, dashBoss, w, app.DashFilter{Days: 30})
		if err != nil {
			t.Fatal(err)
		}
		column, group = fmt.Sprint(a.Rows[0].Cells[1]), fmt.Sprint(x.Rows[0][0])
	}
	look()
	if column != "Requests" || group != "Requests" {
		t.Fatalf("%q %q", column, group)
	}
	s.AgeWords() // ten quiet seconds later
	n := q.during(look)
	if n["ListVersions"]+n["ListProcesses"]+n["ListForms"] > 0 || n["Stamp"] != 2 {
		t.Errorf("nothing changed and all is read again: %v", n)
	}

	// another server renames the case type
	if err := r.s.S.PutProcess(r.ctx, &store.ProcessDef{Key: "bud", Name: "Claims"}); err != nil {
		t.Fatal(err)
	}
	s.AgeWords()
	if look(); column != "Claims" || group != "Claims" {
		t.Errorf("after the change the list says %q and the dashboard %q", column, group)
	}
}

// The numbers in the menu cost one question a list and not the whole look at
// the person and the case types again for each.
func TestMenuNumbersAskOnce(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	r.open(amy, "alpha")
	r.open(amy, "alpha")
	q := &questioned{Store: r.s.S, n: map[string]int{}}
	numbers := func(lists int) int {
		a, err := r.s.S.GetApp(r.ctx, "alpha")
		if err != nil {
			t.Fatal(err)
		}
		d := a.Draft
		d.Lists, d.Menu = nil, []store.AppMenu{{Key: "w", Label: store.Text{Th: "Work"}, Kind: "work"}}
		for i := range lists {
			v := list("title stage")
			v.Name, v.ID, v.Filters = fmt.Sprintf("List %d", i), fmt.Sprintf("l%d", i), rule("status", "eq", "running")
			d.Lists = append(d.Lists, v)
			d.Menu = append(d.Menu, store.AppMenu{Key: v.ID, Label: store.Text{Th: v.Name}, Kind: "list", Ref: v.ID, Count: "own"})
		}
		if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &d}); err != nil {
			t.Fatal(err)
		}
		r.release("alpha")
		s := app.New(q, nil, []byte("x"))
		by := s.ExpandActor(r.ctx, app.Actor{ID: "amy", Roles: []string{"a-staff"}})
		ctx, err := s.EnterApp(r.ctx, by, "alpha", false)
		if err != nil {
			t.Fatal(err)
		}
		q.during(func() {
			n, err := s.MenuCounts(ctx, by, 0)
			if err != nil || len(n) != lists+1 || n["l0"] != 2 || n["w"] != 2 {
				t.Fatalf("%v %v", n, err)
			}
		})
		return q.all()
	}
	one := numbers(1)
	if six := numbers(6); six > one+5*2 {
		t.Errorf("%d questions for one list, %d for six: %v", one, six, q.n)
	}
}

// Every row on a page stands under the heading of its group, however many
// groups there are, and so does every row of the file.
func TestEveryGroupHasItsHeading(t *testing.T) {
	r := dashSetup(t)
	const cases = 520
	for i := range cases {
		id := fmt.Sprintf("g%03d", i)
		if err := r.s.S.PutCase(r.ctx, &store.Case{ID: id, Number: id, Title: id, ProcessKey: "bud", VersionID: "bud-1", Status: "running", Stage: "stage",
			CreatedAt: at("2026-11-25"), UpdatedAt: at("2026-11-25"), Instance: &engine.Instance{ID: id, Vars: map[string]any{"project": "Project " + id}}}); err != nil {
			t.Fatal(err)
		}
	}
	v := list("number data.project")
	v.GroupBy, v.Size = "data.project", 20
	a := r.table(dashBoss, app.ListAsk{WorkView: v, Page: 26})
	if len(a.Rows) != 20 {
		t.Fatalf("%d rows on the last page", len(a.Rows))
	}
	for _, row := range a.Rows {
		if row.Group >= len(a.Groups) || a.Groups[row.Group].Label != "Project "+row.ID {
			t.Fatalf("%s is in group %d of %d", row.ID, row.Group, len(a.Groups))
		}
	}
}

// Half the values lie below the median and half above; one that is no number
// spoils no total.
func TestMedianAndWhatIsNoNumber(t *testing.T) {
	r := dashSetup(t)
	for _, x := range []any{10.0, 20.0, "NaN", "Infinity"} {
		r.add("bud", "2026-12-01", "", map[string]any{"amount": x})
	}
	var ms []store.Measure
	for _, a := range []string{"median", "sum", "min", "max", "avg"} {
		ms = append(ms, store.Measure{Agg: a, Field: "data.amount"})
	}
	w := store.Widget{Type: "figures", Measures: ms}
	r.want("four cases, two amounts", w, app.DashFilter{Days: 30}, "[[ 15] [ 30] [ 10] [ 20] [ 15]]")
	res, err := r.s.Query(r.ctx, dashBoss, w, app.DashFilter{Days: 30})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(res); err != nil {
		t.Errorf("the page gets no answer at all: %v", err)
	}
	if a := r.table(dashBoss, app.ListAsk{WorkView: list("number data.amount")}); a.Sums["data.amount"] != 30 {
		t.Errorf("the total of a list: %v", a.Sums)
	}
}

// The monitor and the dashboards mean the same by "the middle" and "nine in ten".
func TestMonitorTimesOfFewCases(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "2026-12-02", nil)
	r.add("bud", "2026-12-01", "2026-12-03", nil)
	o, err := r.s.MonitorOverview(r.ctx, dashBoss, "", 30)
	if err != nil || o.CycleP50 != 36 || o.CycleP90 != 48 {
		t.Fatalf("a day and two days, want half within 36 hours and nine in ten within 48: %+v (%v)", o, err)
	}
	r.want("the dashboard", store.Widget{Type: "figures", DateField: "closed", Measures: []store.Measure{{Agg: "median", Field: "cycleHours"}, {Agg: "p90", Field: "cycleHours"}}},
		app.DashFilter{Days: 30}, "[[ 36] [ 48]]")
}
