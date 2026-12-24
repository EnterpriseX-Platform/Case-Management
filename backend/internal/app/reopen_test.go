package app_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestSettingOfReopening(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	_, err := r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"})
	must(t, err)
	v, _, err := r.s.CreateDraft(r.ctx, designer, "ask", askFlow, "", 0)
	must(t, err)
	if _, err := r.s.SaveReopen(r.ctx, boss, v.ID, nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	for _, x := range []struct {
		set   store.ReopenRules
		words string
	}{
		{store.ReopenRules{}, "choose at least one step the case can go on from"},
		{store.ReopenRules{Days: -1, Steps: []string{"check"}}, "choose between 0 and 3650 days"},
		{store.ReopenRules{Days: 3651, Steps: []string{"check"}}, "choose between 0 and 3650 days"},
		{store.ReopenRules{Steps: []string{"check", "e"}}, `the case cannot go on from "e": choose a step one person or a group does`},
	} {
		_, err := r.s.SaveReopen(r.ctx, designer, v.ID, &x.set)
		refusedAs(t, err, app.ErrInvalid, x.words)
		_, err = r.s.PutModel(r.ctx, designer, v.ID, &app.CaseModel{Reopen: &x.set})
		refusedAs(t, err, app.ErrInvalid, x.words)
	}
	v, err = r.s.SaveReopen(r.ctx, designer, v.ID, &store.ReopenRules{Steps: []string{"check"}})
	if err != nil || v.Model.Reopen == nil {
		t.Fatal(v, err)
	}
	if v, err = r.s.SaveReopen(r.ctx, designer, v.ID, nil); err != nil || v.Model.Reopen != nil {
		t.Fatal(v, err)
	}
}

func TestWhoMayOpenAClosedCaseAgainAndWhen(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	ann, u1 := r.ofUnit(t, "ann", "LAW", "clerk"), app.Actor{ID: "u1", Roles: []string{"clerk"}}
	old := r.ask(t, nil)
	c := r.asked(t, ann)
	done := func() {
		t.Helper()
		var err error
		c, err = r.s.Complete(r.ctx, u1, inbox(t, r.s, r.ctx, u1, c.ID)[0].ID, nil)
		must(t, err)
	}
	done()
	_, err := r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "cases of this type are not opened again")

	// the rule of a version published later counts for cases that are closed
	v, err := r.s.Clone(r.ctx, designer, old.ID, 0)
	must(t, err)
	_, err = r.s.SaveReopen(r.ctx, designer, v.ID, &store.ReopenRules{Days: 2, Steps: []string{"check"}})
	must(t, err)
	publish(t, r.s, r.ctx, v.ID)
	p, err := r.s.Reopening(r.ctx, boss, c.ID)
	if err != nil || !p.May || p.Why != "" || len(p.Steps) != 1 || p.Steps[0].Node != "check" || p.Steps[0].Name != "Check" || p.Until == nil {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err = r.s.Reopening(r.ctx, u1, c.ID); err != nil || p.May || p.Why != "" || len(p.Steps) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if !r.s.CanDo(r.ctx, boss, c).Reopen || r.s.CanDo(r.ctx, u1, c).Reopen {
		t.Fatal("the button is for who manages the case")
	}
	if _, err := r.s.Reopen(r.ctx, u1, c.ID, "check", "a mistake"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "", "a mistake")
	refusedAs(t, err, app.ErrInvalid, "choose the step the case goes on from")
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "fill", "a mistake")
	refusedAs(t, err, app.ErrInvalid, "choose the step the case goes on from")
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", " ")
	refusedAs(t, err, app.ErrInvalid, "say why")

	// on a list of what is to be destroyed: not while it can still happen
	for _, x := range []struct {
		list, state, words string
	}{
		{"asked", "", "this case stands on a list of cases to destroy: that list has to be refused first"},
		{"running", "failed", "this case is being destroyed"},
		{"running", "held", ""},
		{"refused", "", ""},
	} {
		must(t, r.s.S.PutDoc(r.ctx, "destruction", "d1", app.Destruction{ID: "d1", Status: x.list, Cases: []app.DestroyCase{{ID: c.ID, State: x.state}}}))
		if p, err = r.s.Reopening(r.ctx, boss, c.ID); err != nil || p.Why != x.words || p.May != (x.words == "") {
			t.Fatalf("%+v: %+v %v", x, p, err)
		}
	}

	*r.now = r.now.Add(48 * time.Hour) // the second day after closing is the last one, whole
	if p, err = r.s.Reopening(r.ctx, boss, c.ID); err != nil || !p.May {
		t.Fatalf("%+v %v", p, err)
	}
	*r.now = r.now.Add(24 * time.Hour)
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "the time to open this case again has passed: it was 2 days")

	c = r.asked(t, ann)
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "is not closed")
	c, err = r.s.Cancel(r.ctx, boss, c.ID, "not needed")
	must(t, err)
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "a cancelled case of this type is not opened again")
}

// reopens is a case model that lets cases go on from a step.
func reopens(step string) *app.CaseModel {
	return &app.CaseModel{Reopen: &store.ReopenRules{Steps: []string{step}, Cancelled: true}}
}

// Closed, opened again and closed once more, with tasks beside the flow.
func TestAClosedCaseGoesOn(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	k := &kit{t, r.s, r.ctx}
	ann, u1, u2 := r.ofUnit(t, "ann", "LAW", "clerk"), app.Actor{ID: "u1", Roles: []string{"clerk"}}, app.Actor{ID: "u2", Roles: []string{"clerk"}}
	m := reopens("check")
	m.Stages = []store.Stage{{Key: "do", Name: "Doing", Kind: "primary", Steps: []string{"fill", "check"}}, {Key: "over", Name: "Over", Kind: "resolution", Steps: []string{"e"}}}
	m.Extra, m.Continue = &store.ExtraRules{Free: true}, &store.Continue{}
	r.ask(t, m)
	id := r.asked(t, ann).ID
	*r.now = r.now.Add(3 * time.Hour)
	beside := k.task(boss, id, app.ExtraIn{Who: app.ExtraTo{User: "u2"}})
	k.must(u1, id, "check", nil)
	c := k.get(id)
	closed := c.UpdatedAt
	if c.Status != "completed" || r.kept(t, beside.ID).Status != store.WorkCancelled || c.Ran() != 3*time.Hour {
		t.Fatalf("%s, ran %s", c.Status, c.Ran())
	}
	next, err := r.s.StartCase(r.ctx, ann, app.StartInput{ProcessKey: "ask", Continues: id})
	must(t, err)
	if p, err := r.s.Reopening(r.ctx, boss, id); err != nil || !p.May || !p.Continue || len(p.ContinuedBy) != 1 || p.ContinuedBy[0].ID != next.ID {
		t.Fatalf("%+v %v", p, err)
	}

	*r.now = r.now.Add(24 * time.Hour)
	must(t, second(r.s.Reopen(r.ctx, boss, id, "check", " a mistake ")))
	c = k.get(id)
	if c.Status != "running" || c.Closed || c.ClosedFor != 24*3600 || len(c.Reopened) != 1 || len(k.work(id, "check")) != 1 {
		t.Fatalf("%+v", c)
	}
	if x := c.Reopened[0]; x.Reason != "a mistake" || x.By != boss.ID || x.Was != "completed" || !x.ClosedAt.Equal(closed) || x.Ran != 3*3600 {
		t.Fatalf("%+v", x)
	}
	if h := c.StageHistory; c.Stage != "do" || len(h) != 3 || h[1].Left == nil || !h[1].Left.Equal(closed) || h[2].Left != nil || !h[2].At.Equal(*r.now) {
		t.Fatalf("the time it was closed belongs to no stage: %+v", h)
	}
	if l := k.did(id, "case.reopen"); len(l) != 1 || l[0].Data["was"] != "completed" || l[0].Data["toName"] != "Check" || l[0].Data["reason"] != nil {
		t.Fatalf("the reason has to be sealed: %+v", l)
	}
	if len(k.did(next.ID, "case.earlier")) != 1 || len(k.told("ann", "reopened")) != 1 || len(k.told("ann", "result")) != 1 {
		t.Fatal("not everybody was told")
	}
	_, err = r.s.Reopen(r.ctx, boss, id, "check", "again")
	refusedAs(t, err, app.ErrConflict, "is not closed")

	// what was added before ended with the case; new tasks hold the step
	if r.kept(t, beside.ID).Status != store.WorkCancelled {
		t.Fatal("a task came back with the case")
	}
	if _, err := r.s.Complete(r.ctx, u2, beside.ID, map[string]any{"_reply": "Yes"}); err == nil {
		t.Fatal("a task that ended was answered")
	}
	w := k.task(boss, id, app.ExtraIn{Who: app.ExtraTo{User: "u2"}, Before: "check", Due: "P2D"})
	refusedAs(t, k.do(u1, id, "check", nil), app.ErrConflict, "waits for the task")
	must(t, second(r.s.Complete(r.ctx, u2, w.ID, map[string]any{"_reply": "Yes"})))
	open := k.task(boss, id, app.ExtraIn{Who: app.ExtraTo{User: "u2"}})
	*r.now = r.now.Add(5 * time.Hour)
	k.must(u1, id, "check", nil)
	c = k.get(id)
	if x := c.Closings(); c.Status != "completed" || len(x) != 2 || x[1].Ran != 8*time.Hour || len(k.told("ann", "result")) != 2 {
		t.Fatalf("%s %+v", c.Status, x)
	}
	if r.kept(t, open.ID).Status != store.WorkCancelled || r.kept(t, w.ID).Status != store.WorkDone {
		t.Fatal("tasks end with the case, answers stay")
	}
	if o, err := r.s.MonitorOverview(r.ctx, boss, "ask", 30); err != nil || o.Completed != 2 || o.CycleP90 > 8.1 {
		t.Fatalf("%+v %v", o, err)
	}

	// cancelled, and open again in the stage it lay in
	must(t, second(r.s.Cancel(r.ctx, boss, next.ID, "not needed")))
	*r.now = r.now.Add(time.Hour)
	must(t, second(r.s.Reopen(r.ctx, boss, next.ID, "check", "needed")))
	if c = k.get(next.ID); c.Status != "running" || c.Stage != "do" || c.StageHistory[len(c.StageHistory)-1].Left != nil {
		t.Fatalf("%+v", c)
	}
}

// A case goes on in its own version, also when there is a newer one; only
// when its own is archived it goes on in the one of today.
func TestTheVersionAReopenedCaseRunsOn(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	k := &kit{t, r.s, r.ctx}
	u1 := app.Actor{ID: "u1", Roles: []string{"clerk"}}
	old := r.ask(t, reopens("check"))
	var ids []string
	for range 2 {
		c := r.asked(t, u1)
		k.must(u1, c.ID, "check", nil)
		ids = append(ids, c.ID)
	}
	v, err := r.s.Clone(r.ctx, designer, old.ID, 0)
	must(t, err)
	publish(t, r.s, r.ctx, v.ID)
	c, err := r.s.Reopen(r.ctx, boss, ids[0], "check", "a mistake")
	if err != nil || c.VersionID != old.ID {
		t.Fatalf("%+v %v", c, err)
	}
	x, err := r.s.S.GetVersion(r.ctx, old.ID)
	must(t, err)
	x.Status = store.Archived
	must(t, r.s.S.PutVersion(r.ctx, x))
	c, err = r.s.Reopen(r.ctx, boss, ids[1], "check", "a mistake")
	if err != nil || c.VersionID != v.ID || c.Instance.VersionID != v.ID {
		t.Fatalf("%+v %v", c, err)
	}
	k.must(u1, ids[1], "check", nil)
}

// The case above hears of a sub-case once, however often it is closed.
func TestTheCaseAboveAndAReopenedOne(t *testing.T) {
	const twoFlow = robustHead + `<startEvent id="s"/><userTask id="prepare" cm:role="clerk"/><receiveTask id="one" name="child.completed"/><receiveTask id="two" name="child.completed"/><userTask id="last" cm:role="clerk"/><endEvent id="e"/>
	<sequenceFlow id="1" sourceRef="s" targetRef="prepare"/><sequenceFlow id="2" sourceRef="prepare" targetRef="one"/><sequenceFlow id="3" sourceRef="one" targetRef="two"/><sequenceFlow id="4" sourceRef="two" targetRef="last"/><sequenceFlow id="5" sourceRef="last" targetRef="e"/></process></definitions>`
	k := newKit(t, map[string][]string{"clerk1": {"clerk"}})
	k.publish("kid", childFlow, reopens("work"))
	calls := `<startEvent id="s"/><callActivity id="call" calledElement="kid"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="call"/><sequenceFlow id="2" sourceRef="call" targetRef="e"/></process></definitions>`
	above := func(key, flow string) (*store.Case, []string) {
		t.Helper()
		k.publish(key, flow, &store.CaseModel{Stages: []store.Stage{{Key: "open", Name: "Open", Kind: "primary"}}, Actions: []store.CaseAction{{Key: "add", Label: "Add", Kind: "child", Target: "kid"}}})
		p := k.start(clerk, key, nil)
		var kids []string
		for range 2 {
			c, err := k.s.RunAction(k.ctx, clerk, p.ID, "add", nil)
			k.ok(err)
			kids = append(kids, c.ID)
		}
		k.must(clerk, p.ID, "prepare", nil)
		return p, kids
	}
	again := func(kid string) {
		t.Helper()
		k.ok(second(k.s.Reopen(k.ctx, boss, kid, "work", "a mistake")))
	}
	at := func(caseID, node string) {
		t.Helper()
		if tokenAt(t, k.s, k.ctx, caseID, node) == nil {
			t.Fatalf("not at %s: %+v", node, k.get(caseID).Instance.Tokens)
		}
	}

	p, kids := above("each", twoFlow)
	k.must(clerk, kids[0], "work", nil)
	at(p.ID, "two")
	again(kids[0])
	k.must(clerk, kids[0], "work", nil)
	at(p.ID, "two")
	if l := k.did(p.ID, "case.child"); len(l) != 2 || fmt.Sprint(l[0].Data["closed"]) == fmt.Sprint(l[1].Data["closed"]) {
		t.Fatalf("%+v", l)
	}
	k.must(clerk, kids[1], "work", nil)
	at(p.ID, "last")

	p, kids = above("all", parentFlow)
	k.must(clerk, kids[0], "work", nil)
	again(kids[0])
	k.must(clerk, kids[1], "work", nil) // the first is open again
	at(p.ID, "waitkids")
	k.must(clerk, kids[0], "work", nil)
	at(p.ID, "consolidate")

	k.publish("calls", robustHead+calls, nil)
	p = k.start(clerk, "calls", nil)
	cs, err := k.s.S.FindCases(k.ctx, store.CaseFilter{ParentID: p.ID})
	if err != nil || len(cs) != 1 {
		t.Fatal(cs, err)
	}
	k.must(clerk, cs[0].ID, "work", nil)
	_, err = k.s.Reopen(k.ctx, boss, cs[0].ID, "work", "a mistake")
	refusedAs(t, err, app.ErrConflict, "this case was a step of "+p.Number+": open that case again")
}

// Closed in January, opened again in March, closed in April: what was said of
// January and February stays as it was.
func TestFiguresOfAReopenedCase(t *testing.T) {
	r := dashSetup(t)
	c := r.add("bud", "2026-01-05", "2026-01-15", nil)
	count := []store.Measure{{Agg: "count"}}
	month := func(m, next string) app.DashFilter {
		from, to := at(m+"-01").Add(-10*time.Hour), at(next+"-01").Add(-10*time.Hour)
		return app.DashFilter{From: &from, To: &to}
	}
	jan, feb, mar, apr := month("2026-01", "2026-02"), month("2026-02", "2026-03"), month("2026-03", "2026-04"), month("2026-04", "2026-05")
	closed := store.Widget{Type: "figures", DateField: "closed", Measures: count}
	done := store.Widget{Type: "figures", DateField: "closed", Measures: count, Where: rule("status", "eq", "completed")}
	took := store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "avg", Field: "cycleDays"}}}
	open := store.Widget{Type: "figures", DateField: "open", Measures: count}
	both := store.Widget{Type: "figures", Measures: []store.Measure{{Agg: "count", DateField: "created"}, {Agg: "count", DateField: "closed"}}}
	same := func(when string) {
		t.Helper()
		r.want("closed in January "+when, closed, jan, "[[ 1]]")
		r.want("finished in January "+when, done, jan, "[[ 1]]")
		r.want("days in January "+when, took, jan, "[[ 10]]")
		r.want("opened and closed in January "+when, both, jan, "[[ 1] [ 1]]")
		r.want("open at the end of January "+when, open, jan, "[[ 0]]")
		r.want("closed in February "+when, closed, feb, "[[ 0]]")
		r.want("open at the end of February "+when, open, feb, "[[ 0]]")
	}
	same("at first")

	c.Reopened = []store.Reopened{{At: at("2026-03-02"), To: "check", Was: "completed", ClosedAt: c.UpdatedAt, Ran: int64(c.Ran() / time.Second)}}
	c.ClosedFor += int64(at("2026-03-02").Sub(c.UpdatedAt) / time.Second)
	c.Status, c.UpdatedAt = "running", at("2026-03-02")
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	same("while it is open again")
	r.want("open at the end of March", open, mar, "[[ 1]]")
	run := func(f app.DashFilter) *app.ReportRun {
		t.Helper()
		x, err := r.s.RunReportTemplate(r.ctx, dashBoss, &store.ReportTemplate{Columns: []string{"status", "cycleDays"}, DateField: "closed", Where: rule("status", "eq", "completed")}, f.From.Format(time.RFC3339), f.To.Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	if x := run(jan); x.Count != 1 || fmt.Sprint(x.Groups[0].Rows) != "[[completed 10]]" {
		t.Errorf("the report of January: %+v", x.Groups)
	}

	c.Status, c.UpdatedAt = "completed", at("2026-04-06")
	if err := r.s.S.PutCase(r.ctx, c); err != nil {
		t.Fatal(err)
	}
	same("after the second closing")
	r.want("closed in March", closed, mar, "[[ 0]]")
	r.want("closed in April", closed, apr, "[[ 1]]")
	r.want("days until April", took, apr, "[[ 45]]")
	r.want("open at the end of April", open, apr, "[[ 0]]")
	year := app.DashFilter{From: jan.From, To: apr.To}
	r.want("closed in four months", closed, year, "[[ 1]]")
	r.want("by month", store.Widget{Type: "chart", GroupBy: "closed.month", Measures: count}, year, "[[2026-04 1]]")
	if x := run(jan); x.Count != 1 {
		t.Errorf("the report of January afterwards: %+v", x.Groups)
	}
}

// How long a case ran is worked out in one place, or the time it was closed
// in between is counted somewhere.
func TestOnePlaceForHowLongACaseRan(t *testing.T) {
	re := regexp.MustCompile(`UpdatedAt\.Sub\([\w.]+CreatedAt\)|updated_at\s*-\s*created_at`)
	for _, dir := range []string{".", "../store", "../api"} {
		fs, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(fs) == 0 {
			t.Fatal(dir, err)
		}
		for _, f := range fs {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if n := len(re.FindAll(b, -1)); n > 0 && !strings.HasSuffix(f, "_test.go") && (filepath.Base(f) != "store.go" || n > 1) {
				t.Errorf("%s works out how long a case ran", f)
			}
		}
	}
}

// Archived, opened again, closed and archived once more: everything is there
// once and in its newest state.
func TestAnArchivedCaseGoesOn(t *testing.T) {
	needsUndo(t)
	t.Setenv("CM_ARCHIVE_AFTER_DAYS", "30")
	r := wmSetup(t, store.Binding{})
	k := &kit{t, r.s, r.ctx}
	u1 := app.Actor{ID: "u1", Roles: []string{"clerk"}}
	r.ask(t, reopens("check"))
	id := r.asked(t, u1).ID
	archive := func() {
		t.Helper()
		k.must(u1, id, "check", nil)
		*r.now = r.now.AddDate(0, 0, 40)
		if n, err := r.s.RunArchive(r.ctx); err != nil || n != 1 {
			t.Fatalf("archived %d, %v", n, err)
		}
	}
	archive()
	must(t, second(r.s.Reopen(r.ctx, boss, id, "check", "a mistake")))
	if ws, err := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: id}); err != nil || len(ws) != 3 {
		t.Fatalf("%d pieces of work, %v", len(ws), err)
	}
	archive()
	c := k.get(id)
	es, err := r.s.S.ListEvents(r.ctx, id, 0)
	must(t, err)
	n := 0
	for _, e := range es {
		if e.Type == "reopen" {
			n++
		}
	}
	if c.Status != "completed" || len(c.Closings()) != 2 || n != 1 {
		t.Fatalf("%s, %d closings, opened again %d times", c.Status, len(c.Closings()), n)
	}
}

// A step that is switched off is no place to go on from; nothing is published
// that says so.
func TestReopeningAtAStepSwitchedOff(t *testing.T) {
	k := newKit(t, nil)
	no := false
	v := k.draft("ask", askFlow, reopens("check"), store.Binding{NodeID: "check", Enabled: &no})
	ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	if !slices.ContainsFunc(ps, func(p app.Problem) bool { return p.Code == "reopen-off" && p.Node == "check" && p.Level == "error" }) {
		t.Errorf("%+v", ps)
	}
}
