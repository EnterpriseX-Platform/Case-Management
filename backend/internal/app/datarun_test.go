package app_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func numbers(x answered) []string {
	out := []string{}
	for _, l := range x.Rows {
		out = append(out, fmt.Sprint(l.Cells[0]))
	}
	return out
}

// secondServer is another process on the same store.
func (r *loanRun) secondServer() *app.Service {
	s := app.New(r.s.S, nil, []byte("x"))
	s.Now = r.s.Now
	app.SetDriver(s, "postgres", r.db)
	return s
}

// Whoever has no role of the app gets nothing, and nothing is asked outside.
func TestWhoMayUseRecords(t *testing.T) {
	r := loans(t, func(c *store.AppContent) { c.Linked[0].Ops[0].Roles = []string{"*"} })
	in := engine.WithApp(r.ctx, "alpha")
	ref := r.ref("L1")
	refused := func(what string, by app.Actor) {
		t.Helper()
		r.quiet(what+": list", func() (any, error) { return r.s.RecordRows(in, by, "loans.list", app.RowsAsk{}) }, app.ErrForbidden)
		r.quiet(what+": open", func() (any, error) { return r.s.RecordRow(in, by, "loans.open", app.RowAsk{Ref: ref}) }, app.ErrForbidden)
		r.quiet(what+": add", func() (any, error) {
			return r.s.RecordRun(in, by, "loans.add", app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L9", "item": "x"}})
		}, app.ErrForbidden)
	}
	for what, by := range map[string]app.Actor{
		"nobody":                        {},
		"an account of the public":      {ID: "ana", Roles: []string{"a-staff"}, Outside: true},
		"a visitor":                     app.AsVisitor("ana", "a-staff"),
		"another system":                app.AsSystem("ana", "alpha", "a-staff"),
		"the server itself":             app.SystemActor("timer", "a-staff"),
		"looking as another role":       {ID: "adm", Roles: []string{"a-staff"}, Preview: true},
		"a role of the same name":       {ID: "x", Roles: []string{"clerk"}},
		"a role of the app sent along":  {ID: "x", Roles: []string{"a:alpha:clerk", "a:alpha:chief"}},
		"an administrator":              sysAdmin,
		"a designer outside a preview":  designer,
		"somebody who approves":         approver,
		"a person of the other app":     {ID: "bob", Roles: []string{"b-staff"}},
		"an administrator of one's own": {ID: "adm2", Roles: []string{app.RoleAdmin, app.RoleDesigner, app.RoleApprover}},
	} {
		refused(what, by)
	}
	r.quiet("another organisation", func() (any, error) {
		return r.s.RecordRows(store.WithTenant(in, "elsewhere"), r.ana, "loans.list", app.RowsAsk{})
	}, nil)
	r.quiet("outside an app", func() (any, error) { return r.s.RecordRows(r.ctx, r.ana, "loans.list", app.RowsAsk{}) }, app.ErrInvalid)
	r.quiet("an operation of another kind", func() (any, error) { return r.s.RecordRows(in, r.ana, "loans.open", app.RowsAsk{}) }, store.ErrNotFound)
	r.quiet("only for chiefs", func() (any, error) {
		return r.s.RecordRun(in, r.ana, "loans.remove", app.RunAsk{Request: id.New(), Ref: ref, Sure: true})
	}, app.ErrForbidden)

	// a duty opens the app, and no record: the role behind it is not let in any more
	put(t, r.s, r.ctx, person("guest", "AG1"))
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	must(t, err)
	_, err = r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Access: &store.AppAccess{Roles: []string{"a-staff"}, Members: []store.AppMember{{User: "guest"}}},
		Team: []store.AppDuty{{User: designer.ID, Duty: "owner"}, {User: "cho", Duty: "auditor"}}})
	must(t, err)
	refused("somebody with a duty alone", r.cho)

	// "*" is whoever has a role of the app, and to be let in is none
	guest := app.Actor{ID: "guest"}
	refused("somebody let in without a role", guest)
	about, err := r.s.AboutRecords(in, guest, "")
	if err != nil || len(about.Tables) != 0 {
		t.Errorf("%+v %v", about, err)
	}
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "ok" {
		t.Errorf("%+v", x)
	}

	// what the app keeps for running cases is no role here
	a, _ = r.s.S.GetApp(r.ctx, "alpha")
	a.Access.Everyone, a.OldRoles = true, []store.AppRole{{Key: "clerk", Name: store.Text{Th: "เดิม"}, Roles: []string{"z-old"}}}
	must(t, r.s.S.PutApp(r.ctx, a))
	refused("a role the app dropped", app.Actor{ID: "old", Roles: []string{"z-old"}})

	_, err = r.s.PauseApp(r.ctx, designer, "alpha", true)
	must(t, err)
	refused("a paused app", r.ana)
}

// What is taken away counts at the next call, in every process.
func TestTakenAwayCountsAtOnce(t *testing.T) {
	r := loans(t)
	in, ref := engine.WithApp(r.ctx, "alpha"), r.ref("L1")
	servers := []*app.Service{r.s, r.secondServer()}
	look := func(what, want string) {
		t.Helper()
		for i, s := range servers {
			n := r.db.count()
			x := r.got(s.RecordRow(in, r.ana, "loans.open", app.RowAsk{Ref: ref}))
			if x.Outcome != want || (r.db.count() == n) != (want != "ok") {
				t.Errorf("%s, server %d: %+v after %d calls", what, i, x, r.db.count()-n)
			}
		}
	}
	look("in use", "ok")
	open := r.source().Open
	r.alter(func(x *app.Source) { x.Open = nil })
	look("the system is closed to the app", "off")
	r.alter(func(x *app.Source) { x.Open = []app.Grant{{App: "alpha", Objects: []string{"other.*"}, Write: true}} })
	look("only other tables are open", "off")
	r.alter(func(x *app.Source) { x.Open, x.Off = open, true })
	look("the system is off", "off")
	r.alter(func(x *app.Source) { x.Off = false })
	look("on again", "ok")
	r.alter(func(x *app.Source) { x.Open = []app.Grant{{App: "alpha", Objects: []string{"public.loans"}}} })
	for i, s := range servers { // to read goes on without the right to write
		if x := r.got(s.RecordRun(in, r.cho, "loans.remove", app.RunAsk{Request: id.New(), Ref: ref, Sure: true})); x.Outcome != "off" {
			t.Errorf("server %d: %+v", i, x)
		}
	}
	r.alter(func(x *app.Source) { x.Open = open })
	_, err := r.s.ApproveLinked(r.ctx, approver, "alpha", app.Approving{Release: r.rel.No, Op: "loans.open"})
	must(t, err)
	look("the approval was ended", "waits")

	must(t, r.s.DeleteApp(r.ctx, designer, "alpha"))
	*r.now = r.now.Add(time.Minute)
	r.app("alpha", "a-staff", "AL")
	for i, s := range servers {
		r.quiet(fmt.Sprintf("another app of this name, server %d", i), func() (any, error) { return s.RecordRow(in, r.ana, "loans.open", app.RowAsk{Ref: ref}) }, store.ErrNotFound)
	}
	l, err := r.s.SourceViews(r.ctx, sysAdmin)
	if err != nil || len(l) != 1 || len(l[0].Open) != 0 || len(l[0].Used) != 0 {
		t.Fatalf("%+v %v", l, err)
	}
	r.edit(func(c *store.AppContent) {
		c.Roles = append(c.Roles, store.AppRole{Key: "chief", Name: store.Text{Th: "หัวหน้า"}, Roles: []string{"a-chief"}})
		c.Needs, c.Linked = []store.Need{loansNeed}, []store.Linked{loansTable()}
	})
	if v, err := r.s.LinkedOf(r.ctx, designer, "alpha", 0); err != nil || v.Needs[0].State != "unmatched" || len(v.Systems) != 0 {
		t.Errorf("%+v %v", v, err)
	}
	if _, err := r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", r.src); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("a system that is not open was chosen: %v", err)
	}
	r.alter(func(x *app.Source) { x.Open = open })
	_, err = r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", r.src)
	must(t, err)
	r.rel = r.release("alpha")
	for name, o := range r.ops(approver) {
		if o.State != "waits" {
			t.Errorf("%s is approved already: %+v", name, o)
		}
	}
}

// The rows of other units are not there: not by their name, not by a filter
// and not by a changed value.
func TestRowsOfOnesOwnUnit(t *testing.T) {
	r := loans(t)
	for who, want := range map[*app.Actor][]string{&r.ana: {"L1", "L3"}, &r.ben: {"L2"}, &r.cho: {"L1", "L2", "L3", "L4"}} {
		if x := r.list(*who, app.RowsAsk{}); !slices.Equal(numbers(x), want) {
			t.Errorf("%s gets %v", who.ID, numbers(x))
		}
	}
	r.list(r.ana, app.RowsAsk{})
	if want := (connect.Any{connect.All{connect.Test{Column: "unit", Op: "eq", Values: []string{"AG1"}}}}); !reflect.DeepEqual(r.db.ask.Rows, connect.Cond(want)) {
		t.Errorf("asked was %#v", r.db.ask.Rows)
	}
	if x := r.list(r.ana, app.RowsAsk{Where: []app.AskedTest{{Column: "unit", Op: "eq", Values: []string{"AG2"}}}}); x.Outcome != "ok" || len(x.Rows) != 0 {
		t.Errorf("%+v", x)
	}

	mine, other := r.ref("L1"), r.ref("L2")
	if mine != r.ref("L1") {
		t.Error("a link does not stay the same")
	}
	seen := r.open(r.cho, other).Row.Seen // not a right
	for what, x := range map[string]answered{
		"open":   r.open(r.ana, other),
		"change": r.run(r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: other, Seen: seen, Values: map[string]any{"item": "mine"}}),
	} {
		if x.Outcome != "gone" || x.Row != nil || x.Now != nil {
			t.Errorf("%s: %+v", what, x)
		}
	}
	x := r.open(r.ana, mine)
	if y := r.run(r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: mine, Seen: x.Row.Seen, Values: map[string]any{"unit": "AG2"}}); y.Outcome != "refused" || y.Code != "not-yours" {
		t.Errorf("a row was given away: %+v", y)
	}
	if r.db.writes != 0 {
		t.Fatal("something was written")
	}
	in := r.in(r.ana, "alpha")
	r.quiet("a value the action does not take", func() (any, error) {
		return r.s.RecordRun(in, r.ana, "loans.add", app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L9", "item": "x", "unit": "AG2"}})
	}, app.ErrInvalid)
	if y := r.run(r.ana, "loans.add", app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L9", "item": "x"}}); y.Outcome != "done" || y.Row == nil || y.Row.Cells["unit"] != "AG1" {
		t.Errorf("%+v", y)
	}
	for _, bad := range []string{"", "L1", "r1.x.y", strings.Replace(mine, "r1.", "r2.", 1), mine[:len(mine)-2]} {
		r.quiet("the link "+bad, func() (any, error) { return r.s.RecordRow(in, r.ana, "loans.open", app.RowAsk{Ref: bad}) }, app.ErrInvalid)
	}
	r.quiet("what was seen of another row", func() (any, error) {
		return r.s.RecordRun(in, r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: mine, Seen: seen, Values: map[string]any{"item": "y"}})
	}, app.ErrInvalid)

	chief := r.in(r.cho, "alpha")
	r.quiet("removing unasked", func() (any, error) {
		return r.s.RecordRun(chief, r.cho, "loans.remove", app.RunAsk{Request: id.New(), Ref: mine})
	}, app.ErrInvalid)
	for _, want := range []string{"done", "gone"} {
		if y := r.run(r.cho, "loans.remove", app.RunAsk{Request: id.New(), Ref: mine, Sure: true}); y.Outcome != want {
			t.Errorf("want %s: %+v", want, y)
		}
	}

	put(t, r.s, r.ctx, person("ana", "AG2", "a-staff"))
	if x := r.list(r.ana, app.RowsAsk{}); !slices.Equal(numbers(x), []string{"L2"}) {
		t.Errorf("in the other unit: %v", numbers(x))
	}
	self := person("ana", "AG1", "a-staff")
	self.OrgSelf = true
	for what, u := range map[string]*store.UserProfile{"a unit one chose oneself": self, "no unit": person("ana", "", "a-staff")} {
		put(t, r.s, r.ctx, u)
		n := r.db.count()
		if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "profile" || x.Args["what"] != "org" || r.db.count() != n {
			t.Errorf("%s: %+v", what, x)
		}
	}
}

// A rule that asks for something the person does not have gives nothing.
func TestRulesOfRows(t *testing.T) {
	r := loans(t)
	rule := func(from, op string) {
		r.edit(func(c *store.AppContent) {
			c.Linked[0].Rows[0].Where = []store.RowTest{{Column: "unit", Op: op, From: from}}
		})
		r.rel = r.release("alpha")
	}
	for _, from := range []string{"person.attr:grade", "org.attr:region"} {
		rule(from, "eq")
		n := r.db.count()
		if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "profile" || r.db.count() != n {
			t.Errorf("%s: %+v", from, x)
		}
	}
	rule("person.attr:grade", "eq")
	u := person("ana", "AG1", "a-staff")
	u.Attributes = map[string]string{"grade": "AG2"}
	put(t, r.s, r.ctx, u)
	if x := r.list(r.ana, app.RowsAsk{}); !slices.Equal(numbers(x), []string{"L2"}) {
		t.Errorf("%+v", x)
	}
	rule("person.id", "eq")
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "ok" || len(x.Rows) != 0 {
		t.Errorf("%+v", x)
	}
	rule("org.below", "in")
	r.list(r.ana, app.RowsAsk{})
	got := r.db.ask.Rows.(connect.Any)[0].(connect.All)[0].(connect.Test)
	if slices.Sort(got.Values); !slices.Equal(got.Values, []string{"AG1", "AG11"}) {
		t.Errorf("below AG1 are %v", got.Values)
	}
}

// A column that is not for somebody is nowhere in what they get, and it is not
// asked for either.
func TestColumnsThatAreNotForAll(t *testing.T) {
	r := loans(t)
	x, all := r.list(r.ana, app.RowsAsk{}), r.list(r.cho, app.RowsAsk{})
	if slices.Contains(x.Columns, "note") || !slices.Contains(all.Columns, "note") || len(x.Rows[0].Cells) != len(x.Columns) || x.Rows[0].Title != "tent" {
		t.Errorf("%v and %v", x.Columns, all.Columns)
	}
	if r.list(r.ana, app.RowsAsk{}); slices.Contains(r.db.ask.Columns, "note") {
		t.Error("the column was asked for")
	}
	for _, by := range []app.Actor{r.ana, r.cho} {
		about, err := r.s.AboutRecords(r.in(by, "alpha"), by, "")
		must(t, err)
		if text := str(about); strings.Contains(text, `"note"`) != (by.ID == "cho") || !strings.Contains(text, `"citizen"`) || strings.Contains(text, "public.loans") || strings.Contains(text, "example.test") {
			t.Errorf("%s is told %s", by.ID, text)
		}
	}
	in := r.in(r.ana, "alpha")
	for _, ask := range []app.RowsAsk{{Where: []app.AskedTest{{Column: "note", Op: "filled"}}}, {Sort: "note"}, {Sort: "unit"}, {Where: []app.AskedTest{{Column: "citizen", Op: "eq", Values: []string{"1"}}}},
		{Where: []app.AskedTest{{Column: "state", Op: "gt", Values: []string{"a"}}}}, {Where: []app.AskedTest{{Column: "amount", Op: "eq", Values: []string{"1 or 1=1"}}}}} {
		r.quiet(str(ask), func() (any, error) { return r.s.RecordRows(in, r.ana, "loans.list", ask) }, app.ErrInvalid)
	}

	ref := r.ref("L1")
	one := r.open(r.ana, ref)
	if _, there := one.Row.Cells["note"]; there || one.Row.Cells["citizen"] != "1101" {
		t.Errorf("%+v", one.Row)
	}
	if l := r.trail("source.view"); len(l) != 1 || l[0].Actor != "ana" || !strings.Contains(str(l[0].Data), "citizen") || strings.Contains(str(l[0].Data), "1101") || l[0].Data["row"] == nil || l[0].Data["row"] == "L1" {
		t.Errorf("the trail says %s", str(l))
	}
	r.open(r.ana, ref)
	if n := len(r.trail("source.view")); n != 1 {
		t.Errorf("one visit is written down %d times", n)
	}
	change := func(by app.Actor, seen, item string) answered {
		return r.run(by, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: map[string]any{"item": item}})
	}
	y := change(r.cho, r.open(r.cho, ref).Row.Seen, "tarp")
	if y.Outcome != "done" || y.Row == nil || y.Row.Cells["note"] != "n1" {
		t.Errorf("%+v", y)
	}
	y = change(r.ana, one.Row.Seen, "kite")
	if y.Outcome != "changed" || !slices.Equal(y.Columns, []string{"item"}) || y.Now == nil || y.Now.Cells["item"] != "tarp" || y.Row != nil {
		t.Fatalf("%+v", y)
	}
	if _, there := y.Now.Cells["note"]; there || slices.Contains(r.db.change.Back.Columns, "note") {
		t.Errorf("%+v", y.Now)
	}
	if y = change(r.ana, y.Now.Seen, "kite"); y.Outcome != "done" {
		t.Errorf("after a look at what changed: %+v", y)
	}
	y = r.run(r.ana, "loans.add", app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L1", "item": "x"}})
	if y.Outcome != "refused" || y.Code != "unique" || len(y.Fields) != 1 || y.Fields[0].Column != "loan_no" {
		t.Errorf("%+v", y)
	}

	// what the administrator says goes before what the app says
	r.alter(func(x *app.Source) { x.Marks = []app.Mark{{Object: "public.*", At: []string{"item"}, As: "personal"}} })
	silent := func(want string) {
		t.Helper()
		n := r.db.count()
		if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != want || r.db.count() != n {
			t.Errorf("want %s: %+v", want, x)
		}
	}
	silent("waits") // a personal column names the rows
	r.alter(func(x *app.Source) {
		x.Marks = []app.Mark{{Object: "public.loans", At: []string{"amount"}, As: "closed"}}
	})
	silent("off")
}

// Whoever may write and not open gets nothing of the record back.
func TestWritingWithoutOpening(t *testing.T) {
	r := loans(t, func(c *store.AppContent) { c.Linked[0].Ops[1].Roles = []string{"chief"} })
	x := r.run(r.ana, "loans.add", app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L9", "item": "x"}})
	if x.Outcome != "done" || x.Row != nil || r.db.change.Back != nil {
		t.Errorf("%+v, asked back %+v", x, r.db.change.Back)
	}
	ref := r.ref("L1")
	seen := r.open(r.cho, ref).Row.Seen
	r.db.set(func() { r.db.rows[0]["item"] = ptr("tarp") })
	v, err := r.s.RecordRun(r.in(r.ana, "alpha"), r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: map[string]any{"item": "kite"}})
	if x := r.got(v, err); x.Outcome != "changed" || x.Now != nil || !strings.Contains(str(v), `"columns":[]`) {
		t.Errorf("%s", str(v))
	}
	views := len(r.trail("source.view"))
	seen = r.open(r.cho, ref).Row.Seen
	_, err = r.s.ApproveLinked(r.ctx, approver, "alpha", app.Approving{Release: r.rel.No, Op: "loans.open"})
	must(t, err)
	if x := r.run(r.cho, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: map[string]any{"item": "kite"}}); x.Outcome != "done" || x.Row != nil {
		t.Errorf("while opening waits: %+v", x)
	}
	r.approve(approver)
	seen = r.open(r.cho, ref).Row.Seen
	x = r.run(r.cho, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: map[string]any{"item": "boot"}})
	if x.Row == nil || x.Row.Cells["citizen"] != "1101" || len(r.trail("source.view")) <= views {
		t.Errorf("personal columns came back without an entry: %+v", x)
	}
}

// A record that opening does not show any more after a change is not shown by the change.
func TestWritingOutOfSight(t *testing.T) {
	r := loans(t, func(c *store.AppContent) {
		c.Linked[0].Ops[1].Where = []store.RowTest{{Column: "state", Op: "eq", Values: []string{"open"}}}
	})
	ref := r.ref("L1")
	change := func(v map[string]any) answered {
		t.Helper()
		return r.run(r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: r.open(r.ana, ref).Row.Seen, Values: v})
	}
	if x := change(map[string]any{"item": "tarp"}); x.Outcome != "done" || x.Row == nil {
		t.Errorf("%+v", x)
	}
	if x := change(map[string]any{"state": "closed"}); x.Outcome != "done" || x.Row != nil {
		t.Errorf("a closed one came back: %+v", x)
	}
	if x := r.open(r.ana, ref); x.Outcome != "gone" {
		t.Errorf("%+v", x)
	}
}

// A preview shows no personal column and writes nothing.
func TestRecordsInAPreview(t *testing.T) {
	r := loans(t)
	in, err := r.s.EnterApp(r.ctx, designer, "alpha", true)
	must(t, err)
	about, err := r.s.AboutRecords(in, designer, "chief")
	if err != nil || !about.Preview || len(about.Tables) != 1 || len(about.Tables[0].Ops) != 4 {
		t.Fatalf("%+v %v", about, err)
	}
	x := r.got(r.s.RecordRows(in, designer, "loans.list", app.RowsAsk{As: "chief"}))
	if x.Outcome != "ok" || len(x.Rows) != 4 {
		t.Fatalf("%+v", x)
	}
	one := r.got(r.s.RecordRow(in, designer, "loans.open", app.RowAsk{As: "chief", Ref: x.Rows[0].Ref}))
	if _, there := one.Row.Cells["citizen"]; there || slices.Contains(r.db.ask.Columns, "citizen") {
		t.Errorf("%+v", one.Row)
	}
	if l := r.trail("source.look"); len(l) != 1 || l[0].Actor != designer.ID || strings.Contains(str(l), "L1") {
		t.Errorf("who saw real rows: %s", str(l))
	}
	y := r.got(r.s.RecordRun(in, designer, "loans.change", app.RunAsk{As: "chief", Request: id.New(), Ref: x.Rows[0].Ref, Seen: one.Row.Seen, Values: map[string]any{"item": "x"}}))
	if y.Outcome != "rehearsed" || r.db.writes != 0 || len(r.trail("source.ask")) != 0 {
		t.Errorf("%+v", y)
	}
	r.quiet("an unknown role", func() (any, error) { return r.s.RecordRows(in, designer, "loans.list", app.RowsAsk{As: "king"}) }, app.ErrInvalid)

	// why something is broken is for those who can put it right
	r.db.set(func() { r.db.fail = &connect.Fault{Kind: connect.Broken, Code: "rights", Detail: "42501 on loans"} })
	x = r.got(r.s.RecordRows(in, designer, "loans.list", app.RowsAsk{As: "chief"}))
	y = r.list(r.ana, app.RowsAsk{})
	if x.Outcome != "broken" || x.Code != "rights" || y.Outcome != "broken" || y.Code != "" || y.Reference == "" || strings.Contains(str(y), "42501") {
		t.Errorf("%+v and %+v", x, y)
	}
}

// Values are checked before they leave, and none is cut or rounded.
func TestValuesOfAWrite(t *testing.T) {
	r := loans(t)
	ref := r.ref("L1")
	change := func(v map[string]any) answered {
		t.Helper()
		return r.run(r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: r.open(r.ana, ref).Row.Seen, Values: v})
	}
	for _, c := range []struct {
		column string
		value  any
		code   string
	}{
		{"amount", "abc", "not-number"}, {"amount", "1e3", "not-number"}, {"amount", "1.234", "too-exact"}, {"amount", "100000000", "too-large-number"}, {"amount", 12.5, "wrong-form"},
		{"item", "far too long", "too-long"}, {"item", "", "needed"}, {"item", nil, "needed"}, {"item", true, "wrong-form"}, {"state", "lost", "not-choice"},
	} {
		x := change(map[string]any{c.column: c.value})
		if x.Outcome != "check" || len(x.Fields) != 1 || x.Fields[0].Column != c.column || x.Fields[0].Code != c.code {
			t.Errorf("%s = %v: %+v", c.column, c.value, x)
		}
	}
	if x := change(map[string]any{"amount": "x", "state": "y"}); len(x.Fields) != 2 {
		t.Errorf("not all that is wrong is told: %+v", x)
	}
	if r.db.writes != 0 {
		t.Fatal("something was written")
	}
	for _, v := range []string{"-0.10", "99999999.99", "12.00"} {
		if x := change(map[string]any{"amount": v}); x.Outcome != "done" || x.Row.Cells["amount"] != v || *r.db.change.Values["amount"] != v {
			t.Errorf("%s: %+v", v, x)
		}
	}
	if x := change(map[string]any{"amount": ""}); x.Outcome != "done" || x.Row.Cells["amount"] != nil {
		t.Errorf("no amount: %+v", x)
	}
	if x := change(map[string]any{"item": "เต็นท์"}); x.Outcome != "done" || x.Row.Title != "เต็นท์" {
		t.Errorf("%+v", x)
	}
}

// together calls do n times at once and counts what the answers say.
func together(t *testing.T, n int, do func(i int) (any, error)) map[string]int {
	t.Helper()
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	out := map[string]int{}
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := do(i)
			var x answered
			if err == nil {
				x, err = gotFrom(v)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("call %d: %v", i, err)
				return
			}
			if x.Again {
				x.Outcome += " again"
			}
			out[x.Outcome]++
		}()
	}
	wg.Wait()
	return out
}

// One request writes once, however often and wherever it arrives.
func TestOneRequestWritesOnce(t *testing.T) {
	r := loans(t)
	in, servers := r.in(r.ana, "alpha"), []*app.Service{r.s, r.secondServer()}
	ask := app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L8", "item": "x"}}
	got := together(t, 50, func(i int) (any, error) { return servers[i%2].RecordRun(in, r.ana, "loans.add", ask) })
	if r.db.writes != 1 || got["done"] != 1 || got["done"]+got["done again"]+got["busy"]+got["busy again"] != 50 {
		t.Errorf("%d writes: %v", r.db.writes, got)
	}
	r.quiet("the same request for something else", func() (any, error) {
		other := ask
		other.Values = map[string]any{"loan_no": "L7", "item": "x"}
		return r.s.RecordRun(in, r.ana, "loans.add", other)
	}, app.ErrConflict)

	got = together(t, 50, func(i int) (any, error) {
		return servers[i%2].RecordRun(in, r.ana, "loans.add", app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L9", "item": "y"}})
	})
	if r.db.writes != 2 || got["done"] != 1 || got["done"]+got["twice"]+got["busy"] != 50 {
		t.Errorf("%d writes: %v", r.db.writes, got)
	}
	x := r.run(r.ana, "loans.add", app.RunAsk{Request: id.New(), Another: true, Values: map[string]any{"loan_no": "L9", "item": "y"}})
	if x.Outcome != "refused" || x.Code != "unique" { // it was asked, and the other side said no
		t.Errorf("%+v", x)
	}
	*r.now = r.now.Add(11 * time.Minute)
	if x := r.run(r.ana, "loans.add", app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": "L9", "item": "y"}}); x.Outcome != "refused" {
		t.Errorf("ten minutes later: %+v", x)
	}
}

// Whoever sends a request again is told how it ended, also when something came
// in the way meanwhile: "switched off" would make them enter it once more.
func TestARequestSentAgainLater(t *testing.T) {
	r := loans(t)
	ask := func(no string) app.RunAsk {
		return app.RunAsk{Request: id.New(), Values: map[string]any{"loan_no": no, "item": "x"}}
	}
	saved, lost := ask("L8"), ask("L9")
	if x := r.run(r.ana, "loans.add", saved); x.Outcome != "done" {
		t.Fatalf("%+v", x)
	}
	r.db.set(func() { r.db.lost = &connect.Fault{Kind: connect.Unknown} })
	if x := r.run(r.ana, "loans.add", lost); x.Outcome != "unknown" {
		t.Fatalf("%+v", x)
	}
	again := func(when, otherwise string) {
		t.Helper()
		n := r.db.count()
		if x := r.run(r.ana, "loans.add", saved); x.Outcome != "done" || !x.Again {
			t.Errorf("%s, what was saved: %+v", when, x)
		}
		if x := r.run(r.ana, "loans.add", lost); x.Outcome != "unknown" || x.Request != lost.Request {
			t.Errorf("%s, what nobody knows: %+v", when, x)
		}
		if x := r.run(r.ana, "loans.add", ask("L7")); x.Outcome != otherwise {
			t.Errorf("%s, something new: %+v", when, x)
		}
		other := saved
		other.Values = map[string]any{"loan_no": "L7", "item": "x"}
		if x := r.run(r.ana, "loans.add", other); x.Outcome != otherwise || x.Again {
			t.Errorf("%s, other values under the same name: %+v", when, x)
		}
		if x := r.run(r.ben, "loans.add", saved); x.Outcome != otherwise || x.Again {
			t.Errorf("%s, somebody else: %+v", when, x)
		}
		if r.db.count() != n {
			t.Errorf("%s: the system was asked", when)
		}
	}
	r.alter(func(x *app.Source) { x.Off = true })
	again("the system is off", "off")
	r.alter(func(x *app.Source) { x.Off = false })
	_, err := r.s.ApproveLinked(r.ctx, approver, "alpha", app.Approving{Release: r.rel.No, Op: "loans.add"})
	must(t, err)
	again("the approval was ended", "waits")
}

// Of two people on one row one saves, and the other is shown what the first wrote.
func TestTwoOnOneRow(t *testing.T) {
	r := loans(t)
	ref, in := r.ref("L1"), r.in(r.ana, "alpha")
	chief := r.in(r.cho, "alpha")
	for n := range 60 {
		seen := []string{r.open(r.ana, ref).Row.Seen, r.open(r.cho, ref).Row.Seen}
		var last [2]answered
		got := together(t, 2, func(i int) (any, error) {
			ctx, by := in, r.ana
			if i == 1 {
				ctx, by = chief, r.cho
			}
			v, err := r.s.RecordRun(ctx, by, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen[i], Values: map[string]any{"item": fmt.Sprintf("%d by %d", n, i)}})
			if err == nil {
				last[i], err = gotFrom(v)
			}
			return v, err
		})
		if got["done"] != 1 || got["changed"] != 1 {
			t.Fatalf("round %d: %v", n, got)
		}
		won, lost := last[0], last[1]
		if won.Outcome != "done" {
			won, lost = lost, won
		}
		if lost.Now == nil || lost.Now.Cells["item"] != won.Row.Cells["item"] || !slices.Equal(lost.Columns, []string{"item"}) {
			t.Fatalf("round %d: %+v after %+v", n, lost, won.Row)
		}
	}
}

// A write whose answer was lost: nobody guesses, and it can be cleared up.
func TestLostAnswer(t *testing.T) {
	r := loans(t)
	in := r.in(r.ana, "alpha")
	add := func(no string) (answered, string) {
		t.Helper()
		request := id.New()
		return r.run(r.ana, "loans.add", app.RunAsk{Request: request, Values: map[string]any{"loan_no": no, "item": "x"}}), request
	}
	r.db.set(func() { r.db.lost = &connect.Fault{Kind: connect.Unknown} })
	x, first := add("L8")
	if x.Outcome != "unknown" || x.Request != first {
		t.Fatalf("%+v", x)
	}
	about, err := r.s.AboutRecords(in, r.ana, "")
	if err != nil || len(about.Open) != 1 || about.Open[0].Request != first || about.Open[0].State != "unknown" {
		t.Errorf("%+v %v", about, err)
	}
	if x, _ := add("L8"); x.Outcome != "twice" || x.Request != first || x.State != "unknown" {
		t.Errorf("the same once more: %+v", x)
	}
	if o, err := r.s.LookAtWrite(in, r.ana, first); err != nil || o.Outcome != "unknown" {
		t.Errorf("%+v %v", o, err)
	}
	if _, err := r.s.LookAtWrite(in, r.ben, first); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("somebody else sees it: %v", err)
	}
	r.db.set(func() { r.db.fate = connect.Saved })
	if o, err := r.s.LookAtWrite(in, r.ana, first); err != nil || o.Outcome != "done" {
		t.Errorf("%+v %v", o, err)
	}
	r.db.set(func() { r.db.fate = connect.CannotSay })

	_, second := add("L9")
	if _, err := r.s.SettleOwnWrite(in, r.ben, second, true); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("somebody else settles it: %v", err)
	}
	if o, err := r.s.SettleOwnWrite(in, r.ana, second, false); err != nil || o.Outcome != "notsaved" {
		t.Errorf("%+v %v", o, err)
	}
	if _, err := r.s.SettleOwnWrite(in, r.ana, second, true); !errors.Is(err, app.ErrConflict) {
		t.Errorf("settled twice: %v", err)
	}
	r.db.set(func() { r.db.lost, r.db.rows = nil, r.db.rows[:len(r.db.rows)-1] })
	if x, _ := add("L9"); x.Outcome != "done" {
		t.Errorf("after \"not saved\": %+v", x)
	}

	r.db.set(func() { r.db.lost = &connect.Fault{Kind: connect.Unknown} })
	_, third := add("L10")
	if _, err := r.s.OpenOutsideCalls(in, r.ana, ""); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("the list of an administrator: %v", err)
	}
	*r.now = r.now.Add(3 * time.Minute)
	l, err := r.s.OpenOutsideCalls(r.ctx, sysAdmin, r.src)
	if err != nil || len(l) != 1 || l[0].ID != third || l[0].Name != "Name of ana" {
		t.Errorf("%+v %v", l, err)
	}
	c, err := r.s.SettleOutsideCall(r.ctx, sysAdmin, third, true, "it is there")
	if err != nil || c.SettledAs != "saved" || c.SettledBy != sysAdmin.ID {
		t.Errorf("%+v %v", c, err)
	}
	if o, err := r.s.LookAtWrite(in, r.ana, third); err != nil || o.Outcome != "done" {
		t.Errorf("%+v %v", o, err)
	}
	if l := r.trail("source.settle"); len(l) != 2 || strings.Contains(str(l), "L10") {
		t.Errorf("%s", str(l))
	}
}

// What the process left behind when it ended is put in order afterwards.
func TestSweepingWrites(t *testing.T) {
	r := loans(t)
	r.db.fate = connect.Saved
	old, proof := r.now.Add(-3*time.Minute), []byte(`{"tx":"1"}`)
	line := func(name, source, state string, at time.Time, proof []byte) *store.SourceCall {
		c := &store.SourceCall{ID: name, At: at, App: "alpha", Rel: 1, Op: "loans.add", Does: "add", Source: source, Person: "ana", Same: name, State: state, Proof: proof}
		if state == "unknown" {
			ended, look := r.now.Add(-time.Minute), *r.now
			c.EndedAt, c.LookAt = &ended, &look
		}
		must(t, r.s.S.AddSourceCall(r.ctx, c))
		return c
	}
	line("never-sent", r.src, "asked", old, nil)
	line("no-proof", r.src, "sent", old, nil)
	line("with-proof", r.src, "sent", old, proof)
	line("just-now", r.src, "sent", *r.now, proof)
	n, err := r.s.RunSourceCalls(r.ctx)
	if err != nil || n != 3 {
		t.Errorf("%d lines moved, %v", n, err)
	}
	for name, want := range map[string]string{"never-sent": "failed", "no-proof": "unknown", "with-proof": "done", "just-now": "sent"} {
		if c, err := r.s.S.GetSourceCall(r.ctx, name); err != nil || c.State != want {
			t.Errorf("%s: %+v %v", name, c, err)
		}
	}
	if len(r.trail("source.failed")) != 1 || len(r.trail("source.done")) != 1 {
		t.Error("the trail does not say how they ended")
	}
	if n, err := r.s.RunSourceCalls(r.ctx); err != nil || n != 0 {
		t.Errorf("once more: %d %v", n, err)
	}

	// a system that is down holds up no other, and is asked once
	other := r.system("other.example.test")
	for i := range 250 { // more than are looked at in one round
		line(fmt.Sprintf("waiting-%03d", i), r.src, "unknown", old, proof)
	}
	line("elsewhere-1", other, "unknown", old, proof)
	r.db.set(func() { r.db.down = "db.example.test" })
	calls := r.db.count()
	if n, err := r.s.RunSourceCalls(r.ctx); err != nil || n != 1 || r.db.count()-calls != 2 {
		t.Errorf("%d lines moved with %d calls, %v", n, r.db.count()-calls, err)
	}
	if c, _ := r.s.S.GetSourceCall(r.ctx, "elsewhere-1"); c == nil || c.State != "done" {
		t.Errorf("%+v", c)
	}

	*r.now = r.now.AddDate(0, 0, 91)
	if _, err := r.s.RunSourceCallRetention(r.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.S.GetSourceCall(r.ctx, "with-proof"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a write that ended long ago is kept: %v", err)
	}
	if _, err := r.s.S.GetSourceCall(r.ctx, "waiting-001"); err != nil {
		t.Errorf("a write nobody knows the end of is gone: %v", err)
	}
}

// What cannot be written down is neither sent nor shown.
func TestNothingOutsideWithoutItsEntry(t *testing.T) {
	r := loans(t)
	one, three := r.ref("L1"), r.ref("L3")
	seen := r.open(r.ana, one).Row.Seen
	guard := &noAudit{Store: r.s.S}
	r.s.S = guard
	in := r.in(r.ana, "alpha")
	guard.broken = true
	ask := app.RunAsk{Request: id.New(), Ref: one, Seen: seen, Values: map[string]any{"item": "x"}}
	r.quiet("a write without its entry", func() (any, error) { return r.s.RecordRun(in, r.ana, "loans.change", ask) }, nil)
	if v, err := r.s.RecordRow(in, r.ana, "loans.open", app.RowAsk{Ref: three}); err == nil {
		t.Errorf("personal data without its entry: %s", str(v))
	}
	guard.broken = false
	look, err := r.s.EnterApp(r.ctx, designer, "alpha", true)
	must(t, err)
	guard.broken = true
	r.quiet("rows in a preview without their entry", func() (any, error) {
		return r.s.RecordRows(look, designer, "loans.list", app.RowsAsk{As: "chief"})
	}, nil)
	guard.broken = false
	ask.Request = id.New()
	if x := r.run(r.ana, "loans.change", ask); x.Outcome != "done" {
		t.Errorf("%+v", x)
	}
	asked, done := r.trail("source.ask"), r.trail("source.done")
	if len(asked) != 1 || len(done) != 1 || asked[0].Data["request"] != done[0].Data["request"] || asked[0].App != "alpha" || strings.Contains(str(asked), "tent") {
		t.Errorf("%s and %s", str(asked), str(done))
	}
}

// A system that does not answer is left alone for a while, and the others are not held up.
func TestPauseAndPlaces(t *testing.T) {
	r := loans(t)
	r.alter(func(x *app.Source) { x.Limits.PauseAfter = 2 })
	r.db.set(func() { r.db.fail = &connect.Fault{Kind: connect.Down, Code: "connect"} })
	for i, want := range []string{"unreachable", "unreachable", "paused"} {
		n := r.db.count()
		if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != want || (r.db.count() == n) != (want == "paused") {
			t.Errorf("call %d: %+v", i, x)
		}
	}
	l, err := r.s.SourceViews(r.ctx, sysAdmin)
	if err != nil || l[0].Health.State != "paused" || l[0].Health.Until == nil || l[0].Health.Reference == "" {
		t.Errorf("%+v %v", l[0].Health, err)
	}
	*r.now = r.now.Add(16 * time.Second)
	r.db.set(func() { r.db.fail = nil })
	for range 2 {
		if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "ok" {
			t.Errorf("after the pause: %+v", x)
		}
	}
	in := r.in(r.ana, "alpha")
	for _, ask := range []app.RowsAsk{{Size: 51}, {Size: 201}, {Size: -1}, {Page: -1}, {Page: 501}, {Q: "x"}} {
		r.quiet(str(ask), func() (any, error) { return r.s.RecordRows(in, r.ana, "loans.list", ask) }, app.ErrInvalid)
	}

	r.alter(func(x *app.Source) { x.Limits.Together, x.Limits.ReadSeconds = 1, 10 })
	hold := make(chan struct{})
	r.db.set(func() { r.db.hold = hold })
	n, first := r.db.count(), make(chan answered, 1)
	go func() {
		x := answered{Outcome: "an error"}
		if v, err := r.s.RecordRows(in, r.ana, "loans.list", app.RowsAsk{}); err == nil {
			x, _ = gotFrom(v)
		}
		first <- x
	}()
	for r.db.count() == n {
		time.Sleep(time.Millisecond)
	}
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "busy" || r.db.count() != n+1 {
		t.Errorf("without a place: %+v", x)
	}
	close(hold)
	if x := <-first; x.Outcome != "ok" {
		t.Errorf("%+v", x)
	}
}
