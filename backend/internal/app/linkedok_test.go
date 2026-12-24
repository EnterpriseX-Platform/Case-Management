package app_test

import (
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

var (
	shaper = app.Actor{ID: designer.ID, Roles: []string{app.RoleDesigner, app.RoleApprover}}
	asker  = app.Actor{ID: "designer2", Roles: []string{app.RoleDesigner, app.RoleApprover}}
)

func (r *loanRun) hands() []string {
	r.t.Helper()
	a, err := r.s.S.GetApp(r.ctx, "alpha")
	must(r.t, err)
	return a.Draft.Linked[0].Hands
}

// What one person builds another one lets loose.
func TestSecondPersonForLinkedTables(t *testing.T) {
	r := loans(t)
	if o := r.ops(approver); len(o) != 4 || o["loans.open"].Why != "personal" || o["loans.add"].Why != "writes" || o["loans.add"].By == "" {
		t.Errorf("%+v", o)
	}
	r.edit(func(c *store.AppContent) {
		for i := range c.Linked[0].Ops {
			c.Linked[0].Ops[i].Name.En = "Another name"
		}
		c.Linked[0].Ops[0].Find = []string{"item", "citizen"} // to search is to ask who is in there
	})
	x, err := r.s.RequestRelease(r.ctx, asker, "alpha", "")
	must(t, err)
	_, err = r.s.DecideRelease(r.ctx, approver, "alpha", x.No, true, "")
	must(t, err)
	r.rel = x
	may := func(who string, by app.Actor, not string) {
		t.Helper()
		ops := r.ops(by)
		if len(ops) != 5 {
			t.Fatalf("%s: %+v", who, ops)
		}
		for name, o := range ops {
			if o.State != "waits" || o.Not != not || o.May != (not == "") {
				t.Errorf("%s, %s: %+v", who, name, o)
			}
			if not == "" {
				continue
			}
			if _, err := r.s.ApproveLinked(r.ctx, by, "alpha", app.Approving{Release: r.rel.No, Op: name, Sum: o.Sum, OK: true}); !errors.Is(err, app.ErrForbidden) {
				t.Errorf("%s approved %s: %v", who, name, err)
			}
		}
	}
	for _, solo := range []bool{false, true} { // that is for releases
		_, err := r.s.SaveSettings(r.ctx, sysAdmin, app.GeneralSettings{SoloPublish: &solo})
		must(t, err)
		may("who shaped it", shaper, "hands")
		may("who asked for the release", asker, "asked")
		may("a builder", designer, "duty")
	}
	if _, err := r.s.LinkedOf(r.ctx, r.ana, "alpha", 0); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("a clerk reads them: %v", err)
	}
	if o := r.ops(designer)["loans.add"]; o.Call != nil || o.Where != "" {
		t.Errorf("a builder is told where it stands: %+v", o)
	}
	if o := r.ops(approver)["loans.remove"]; o.Call == nil || o.Call.Object != "public.loans" || !strings.Contains(o.Where, "db.example.test:5432") || !slices.Equal(o.Along, []string{"public.parts"}) || o.Party != "Office of loans" {
		t.Errorf("%+v", o)
	}
	if _, err := r.s.ApproveLinked(r.ctx, approver, "alpha", app.Approving{Release: r.rel.No, Op: "loans.add", Sum: "what I read yesterday", OK: true}); !errors.Is(err, app.ErrConflict) {
		t.Errorf("approved without having read it: %v", err)
	}
	if _, err := r.s.ApproveLinked(r.ctx, approver, "alpha", app.Approving{Release: r.rel.No, Op: "loans.gone", OK: true}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("%v", err)
	}
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "waits" {
		t.Errorf("%+v", x)
	}
	r.approve(approver)
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "ok" {
		t.Errorf("%+v", x)
	}

	// whoever turns it to another place does not approve it there
	mover := app.Actor{ID: "adm2", Roles: []string{app.RoleAdmin, app.RoleApprover}}
	y := r.source()
	y.Place.Port = 6543
	_, err = r.s.SaveSource(r.ctx, mover, y.ID, y.Rev, y)
	must(t, err)
	may("who moved the system", mover, "moved")
	may("somebody else", approver, "")
	r.approve(approver)

	// a new password is no other place
	_, err = r.s.SetSourceSecret(r.ctx, sysAdmin, r.src, "a new one")
	must(t, err)
	for name, o := range r.ops(approver) {
		if o.State != "approved" {
			t.Errorf("%s after a new password: %+v", name, o)
		}
	}
	// the owner ends one, and cannot bring it back
	if x, err := r.s.ApproveLinked(r.ctx, designer, "alpha", app.Approving{Release: r.rel.No, Op: "loans.add", Note: "stop"}); err != nil || x.State != "waits" {
		t.Errorf("%+v %v", x, err)
	}
	if l := r.trail("source.end"); len(l) != 1 || !strings.Contains(str(l[0].Data), "stop") {
		t.Errorf("%s", str(l))
	}
}

// The list of hands is ours, and only an approval by somebody else empties it.
func TestHandsOfALinkedTable(t *testing.T) {
	r := loans(t)
	is := func(when string, want ...string) {
		t.Helper()
		if h := r.hands(); !slices.Equal(h, want) {
			t.Errorf("%s: %v, want %v", when, h, want)
		}
	}
	is("while it was made", designer.ID)
	r.editBy(asker, func(c *store.AppContent) { c.Linked[0].Hands = []string{"nobody"} })
	is("somebody else approved everything")

	widen := func(c *store.AppContent) { c.Linked[0].Rows[0] = store.RowRule{Roles: []string{"clerk"}, All: true} }
	r.edit(widen)
	is("a wider rule", designer.ID)
	r.rel = r.release("alpha")
	r.editBy(asker, func(c *store.AppContent) { c.Linked[0].Hands = nil })
	is("in use, and not approved", designer.ID)
	r.editBy(asker, func(c *store.AppContent) { c.Roles[0].Roles = append(c.Roles[0].Roles, "a-more") })
	is("more people get the role", designer.ID, asker.ID)
	r.editBy(asker, func(c *store.AppContent) {
		c.Linked[0].Key = "lent"
	})
	is("under another name", designer.ID, asker.ID)
	r.editBy(asker, func(c *store.AppContent) {
		c.Linked[0].Key = "loans"
		c.Roles[0].Roles = c.Roles[0].Roles[:1]
	})
	is("as it is in use", designer.ID)
	r.approve(approver)
	r.editBy(asker, func(c *store.AppContent) {})
	is("approved by somebody else")

	if rel, err := r.s.S.GetAppRelease(r.ctx, "alpha", r.rel.No); err != nil || !slices.Equal(rel.Content.Linked[0].Hands, []string{designer.ID}) {
		t.Errorf("the release does not say any more who shaped it: %+v %v", rel, err)
	}
}

// Every part of what was read counts, and nothing else does.
func TestWhatAnApprovalHoldsFor(t *testing.T) {
	const op = "loans.change"
	build := func() (*store.AppContent, *app.Source) {
		c := &store.AppContent{Roles: []store.AppRole{{Key: "clerk", Roles: []string{"a-staff"}}, {Key: "chief", Roles: []string{"a-chief"}}, {Key: "idle"}}, Needs: []store.Need{loansNeed}}
		must(t, json.Unmarshal([]byte("["+str(loansTable())+"]"), &c.Linked))
		c.Linked[0].Ops[3].Inputs[1].Min = "-5"
		return c, &app.Source{ID: "s1", Rev: 1, Name: store.Text{Th: "a"}, Place: connect.Place{Kind: "postgres", Host: "a.example.test", Port: 5432, Database: "d", User: "u"},
			Marks: []app.Mark{{Object: "public.*", At: []string{"citizen"}, As: "personal"}, {Object: "other.*", At: []string{"x"}, As: "closed"}}}
	}
	c, x := build()
	first := app.SumForTest(c, x, op)
	seen := map[string]string{first: "nothing"}
	for what, change := range map[string]func(c *store.AppContent, t *store.Linked, x *app.Source){
		"-5 to 5":  func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Ops[3].Inputs[1].Min = "5" },
		"an input": func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Ops[3].Inputs = t.Ops[3].Inputs[:2] },
		"a fixed value": func(_ *store.AppContent, t *store.Linked, _ *app.Source) {
			t.Ops[3].Set = []store.LinkedSet{{Column: "note", Value: "x"}}
		},
		"a condition":           func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Ops[3].Where = nil },
		"who may":               func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Ops[3].Roles = []string{"clerk"} },
		"what opening shows":    func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Ops[1].Columns = t.Ops[1].Columns[:3] },
		"who may open":          func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Ops[1].Roles = []string{"chief"} },
		"a rule for rows":       func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Rows = t.Rows[:1] },
		"who sees a column":     func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Columns[5].See = nil },
		"where a column stands": func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Columns[1].At = []string{"other"} },
		"the table":             func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.Object = "public.other" },
		"the key":               func(_ *store.AppContent, t *store.Linked, _ *app.Source) { t.ID = []string{"item"} },
		"more people in a role": func(c *store.AppContent, _ *store.Linked, _ *app.Source) {
			c.Roles[0].Roles = []string{"a-staff", "b-staff"}
		},
		"another system":           func(_ *store.AppContent, _ *store.Linked, x *app.Source) { x.ID = "s2" },
		"another host":             func(_ *store.AppContent, _ *store.Linked, x *app.Source) { x.Place.Host = "b.example.test" },
		"another port":             func(_ *store.AppContent, _ *store.Linked, x *app.Source) { x.Place.Port = 1 },
		"another account":          func(_ *store.AppContent, _ *store.Linked, x *app.Source) { x.Place.User = "v" },
		"another authority":        func(_ *store.AppContent, _ *store.Linked, x *app.Source) { x.Place.CA = "x" },
		"another name of a secret": func(_ *store.AppContent, _ *store.Linked, x *app.Source) { x.Secret = "x" },
		"a mark on this table":     func(_ *store.AppContent, _ *store.Linked, x *app.Source) { x.Marks[0].As = "closed" },
	} {
		c, x := build()
		change(c, &c.Linked[0], x)
		sum := app.SumForTest(c, x, op)
		if seen[sum] != "" {
			t.Errorf("%s counts no more than %s", what, seen[sum])
		}
		seen[sum] = what
	}
	c, x = build()
	c.Linked[0].Hands, c.Name.Th, c.Roles[2].Roles = []string{"ann"}, "other", []string{"z"}
	c.Linked[0].Ops[0].Columns, c.Linked[0].Ops[2].Inputs = nil, nil // of other operations
	x.Name.Th, x.Rev, x.Limits.Rows, x.Open, x.Marks[1].As, x.By = "b", 9, 10, []app.Grant{{App: "alpha"}}, "personal", "ann"
	if app.SumForTest(c, x, op) != first {
		t.Error("what has nothing to do with it ends an approval")
	}
}

// What is added by PUT rests on the look before it, and what is added by POST does not.
func TestApprovalOfAnAddThatIsLookedForFirst(t *testing.T) {
	x := &app.Source{ID: "s1", Place: connect.Place{Kind: "rest", Base: "https://api.example.test"}}
	sum := func(method, open string) string {
		c := &store.AppContent{Linked: []store.Linked{apiTable()}}
		ops := c.Linked[0].Ops
		ops[2].Rest.Method, ops[2].Rest.Path, ops[1].Rest.Path = method, "/loans/{loan_no}", open
		return app.SumForTest(c, x, "loans.add")
	}
	if sum("PUT", "/loans/{loan_no}") == sum("PUT", "/loans/of/{loan_no}") {
		t.Error("another place to look keeps the approval")
	}
	if sum("POST", "/loans/{loan_no}") != sum("POST", "/loans/of/{loan_no}") {
		t.Error("what has nothing to do with it ends an approval")
	}
}

// A condition whose value the builder writes tells what stands in a column as
// surely as the column itself.
func TestConditionsOnPersonalColumns(t *testing.T) {
	where := func(no string) func(c *store.AppContent) {
		return func(c *store.AppContent) {
			c.Linked[0].Ops[0].Where = []store.RowTest{{Column: "citizen", Op: "eq", Values: []string{no}}}
		}
	}
	r := loans(t, where("1101"))
	if o := r.ops(approver)["loans.list"]; o.Why != "personal" || !slices.Equal(o.Personal, []string{"citizen"}) {
		t.Errorf("%+v", o)
	}
	in, err := r.s.EnterApp(r.ctx, designer, "alpha", true)
	must(t, err)
	look := func() (any, error) {
		return r.s.RecordRows(in, designer, "loans.list", app.RowsAsk{As: "chief"})
	}
	if x := r.got(look()); x.Outcome != "ok" || len(x.Rows) != 1 {
		t.Errorf("as it was approved: %+v", x)
	}
	r.edit(where("1102"))
	n := r.db.count()
	if x := r.got(look()); x.Outcome != "waits" || len(x.Rows) != 0 || r.db.count() != n {
		t.Errorf("a guess in a preview: %+v", x)
	}

	r.edit(func(c *store.AppContent) {
		c.Linked[0].Ops[0].Where = nil
		c.Linked[0].Rows[1] = store.RowRule{Roles: []string{"chief"}, Where: []store.RowTest{{Column: "citizen", Op: "eq", Values: []string{"1102"}}}}
	})
	if x := r.got(look()); x.Outcome != "waits" {
		t.Errorf("a guess in a rule for rows: %+v", x)
	}
}

// Going back to a release finds what was approved for it.
func TestApprovalsOfAnEarlierRelease(t *testing.T) {
	r := loans(t)
	before, ref := r.rel.No, r.ref("L1")
	change := func(want string) {
		t.Helper()
		seen := r.open(r.ana, ref).Row.Seen
		if x := r.run(r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: map[string]any{"amount": "5"}}); x.Outcome != want {
			t.Errorf("want %s: %+v", want, x)
		}
	}
	change("done")
	r.edit(func(c *store.AppContent) { c.Linked[0].Ops[3].Inputs[1].Max = "100" })
	r.rel = r.release("alpha")
	change("waits")
	_, err := r.s.GoBack(r.ctx, approver, "alpha", before, "a mistake")
	must(t, err)
	change("done")
}
