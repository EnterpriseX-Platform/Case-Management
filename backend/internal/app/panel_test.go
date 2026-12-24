package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// buying: request -> review (may send back) -> group step -> gateway on "ok".
const buying = `<?xml version="1.0"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0" id="d">
<process id="buying" isExecutable="true">
<startEvent id="s"><outgoing>f1</outgoing></startEvent>
<userTask id="request" name="Request" cm:role="clerk"><incoming>f1</incoming><outgoing>f2</outgoing></userTask>
<userTask id="price" name="Price" cm:role="clerk"><incoming>f2</incoming><outgoing>f3</outgoing></userTask>
<userTask id="review" name="Review" cm:role="officer" cm:sendBack="any"><incoming>f3</incoming><outgoing>f4</outgoing></userTask>
<userTask id="group" name="Committee" cm:panel='%s'><incoming>f4</incoming><outgoing>f5</outgoing></userTask>
<exclusiveGateway id="g" default="no"><incoming>f5</incoming><outgoing>yes</outgoing><outgoing>no</outgoing></exclusiveGateway>
<userTask id="buy" name="Buy" cm:role="clerk"><incoming>yes</incoming><outgoing>f6</outgoing></userTask>
<endEvent id="e"><incoming>f6</incoming></endEvent>
<endEvent id="stop"><incoming>no</incoming></endEvent>
<sequenceFlow id="f1" sourceRef="s" targetRef="request"/><sequenceFlow id="f2" sourceRef="request" targetRef="price"/>
<sequenceFlow id="f3" sourceRef="price" targetRef="review"/><sequenceFlow id="f4" sourceRef="review" targetRef="group"/>
<sequenceFlow id="f5" sourceRef="group" targetRef="g"/>
<sequenceFlow id="yes" sourceRef="g" targetRef="buy"><conditionExpression>ok == true</conditionExpression></sequenceFlow>
<sequenceFlow id="no" sourceRef="g" targetRef="stop"/><sequenceFlow id="f6" sourceRef="buy" targetRef="e"/>
</process></definitions>`

type buyRun struct {
	t   *testing.T
	s   *app.Service
	ctx context.Context
	c   *store.Case
}

var buyClerk, officer = app.Actor{ID: "clerk1", Roles: []string{"clerk"}}, app.Actor{ID: "officer1", Roles: []string{"officer"}}

func startBuying(t *testing.T, panel string, vars map[string]any) *buyRun {
	t.Helper()
	s, ctx, _ := opsSetup(t, &flaky{})
	for id, roles := range map[string][]string{"clerk1": {"clerk"}, "clerk2": {"clerk"}, "officer1": {"officer"}, "m1": {"member"}, "m2": {"member"}, "m3": {"member"},
		"gone": {"member"}, "head": {"head"}, "chief": {"chief"}, "top": {"top"}} {
		if err := s.S.PutUser(ctx, &store.UserProfile{ID: id, Name: id, Roles: roles, Active: id != "gone"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "buying", Name: "Buying"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "buying", fmt.Sprintf(buying, panel), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	c, err := s.StartCase(ctx, buyClerk, app.StartInput{ProcessKey: "buying", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	return &buyRun{t, s, ctx, c}
}

// open is the open work of a step, by who must do it.
func (b *buyRun) open(node string) []*store.Work {
	b.t.Helper()
	ws, err := b.s.S.ListWork(b.ctx, store.WorkFilter{CaseID: b.c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		b.t.Fatal(err)
	}
	var out []*store.Work
	for _, w := range ws {
		if w.Node == node {
			out = append(out, w)
		}
	}
	return out
}

func (b *buyRun) do(by app.Actor, node string, data map[string]any) error {
	b.t.Helper()
	for _, w := range b.open(node) {
		if w.Assignee == "" || w.Assignee == by.ID {
			_, err := b.s.Complete(b.ctx, by, w.ID, data)
			return err
		}
	}
	return fmt.Errorf("no open %s for %s", node, by.ID)
}

func (b *buyRun) must(by app.Actor, node string, data map[string]any) {
	b.t.Helper()
	if err := b.do(by, node, data); err != nil {
		b.t.Fatal(err)
	}
}

func (b *buyRun) vars() map[string]any {
	c, err := b.s.S.GetCase(b.ctx, b.c.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	return c.Instance.Vars
}

func (b *buyRun) toGroup() {
	b.t.Helper()
	b.must(buyClerk, "request", nil)
	b.must(buyClerk, "price", nil)
	b.must(officer, "review", nil)
}

func who(id string) app.Actor { return app.Actor{ID: id, Roles: []string{"member"}} }

func TestVoteMajority(t *testing.T) {
	b := startBuying(t, `{"kind":"vote","rule":"majority","role":"member","decision":"ok","result":"votes"}`, map[string]any{"note": "case note"})
	b.toGroup()
	if n := len(b.open("group")); n != 3 { // the account that is closed is not asked
		t.Fatalf("%d asked, want 3", n)
	}
	w := b.open("group")[0]
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor, app.RoleAdmin}}
	if _, err := b.s.Complete(b.ctx, boss, w.ID, map[string]any{"ok": true}); err == nil {
		t.Fatal("a supervisor voted for a member")
	}
	b.must(who("m1"), "group", map[string]any{"ok": true, "note": "case note", "opinion": "good"})
	// while others still vote nobody sees the answer, not in the data nor in the history
	secret := func(want bool) {
		t.Helper()
		c, _ := b.s.S.GetCase(b.ctx, b.c.ID)
		vars, fv := b.s.RedactVars(b.ctx, boss, c, c.Instance.Vars, "")
		as, _ := b.s.S.ListAudit(b.ctx, c.ID, 100)
		told := vars["votes"] != nil
		for _, a := range app.RedactAudit(as, fv) {
			told = told || a.Data["node"] == "group" && (a.Data["approved"] != nil || a.Data["data"] != nil)
		}
		if (b.s.Viewer(boss).Field(b.ctx, c, "votes") != nil) != told { // what the figures of a dashboard read
			t.Fatal("a dashboard tells something else than the case")
		}
		if told == want || c.Instance.Vars["votes"] == nil {
			t.Fatalf("secret: want %v, answers told: %v", want, told)
		}
	}
	secret(true)
	b.must(who("m2"), "group", map[string]any{"ok": false, "opinion": "too dear"})
	if len(b.open("buy")) != 0 || len(b.open("group")) != 1 {
		t.Fatal("decided at one against one")
	}
	if v := b.vars(); v["ok"] != nil || v["opinion"] != nil {
		t.Fatalf("one member's answer stands on the case: %v", v)
	}
	b.must(who("m3"), "group", map[string]any{"ok": true})
	v := b.vars()
	rows, _ := v["votes"].([]any)
	if v["ok"] != true || len(rows) != 3 || len(b.open("buy")) != 1 {
		t.Fatalf("outcome %v rows %v", v["ok"], rows)
	}
	first := rows[0].(map[string]any)
	if first["by"] != "m1" || first["opinion"] != "good" || first["note"] != nil {
		t.Fatalf("row %v", first)
	}
}

func TestVoteEndsWhenCertain(t *testing.T) {
	b := startBuying(t, `{"kind":"vote","rule":"all","role":"member","decision":"ok"}`, nil)
	b.toGroup()
	b.must(who("m2"), "group", map[string]any{"ok": false})
	if len(b.open("group")) != 0 || b.vars()["ok"] != false {
		t.Fatal("one no must end a vote that needs everyone")
	}
	ws, _ := b.s.S.ListWork(b.ctx, store.WorkFilter{CaseID: b.c.ID})
	for _, w := range ws {
		if w.Node == "group" && w.CompletedBy == "" && w.Status != store.WorkCancelled {
			t.Fatalf("still open for %s", w.Assignee)
		}
	}
	// hearing everyone first
	b = startBuying(t, `{"kind":"vote","rule":"2","role":"member","decision":"ok","waitAll":true}`, nil)
	b.toGroup()
	b.must(who("m1"), "group", map[string]any{"ok": true})
	b.must(who("m2"), "group", map[string]any{"ok": true})
	if len(b.open("group")) != 1 {
		t.Fatal("the last member was not heard")
	}
	b.must(who("m3"), "group", map[string]any{"ok": false})
	if b.vars()["ok"] != true || len(b.open("buy")) != 1 {
		t.Fatal("two of three agreed")
	}
}

// People named on the case take part once each, without the requester; when
// nobody is left the case stops as an incident and is not approved.
func TestVoteByField(t *testing.T) {
	p := `{"kind":"vote","field":"people","decision":"ok","notRequester":true}`
	b := startBuying(t, p, map[string]any{"people": []any{"m1", "m1", "gone", map[string]any{"user": "m2"}, "clerk1"}})
	b.toGroup()
	if got := b.open("group"); len(got) != 2 {
		t.Fatalf("%d asked, want m1 and m2", len(got))
	}
	b = startBuying(t, p, map[string]any{"people": []any{"clerk1", "nobody"}})
	b.toGroup()
	inc, _ := b.s.S.ListIncidents(b.ctx, store.IncidentOpen, "")
	if len(b.open("group"))+len(b.open("buy")) != 0 || len(inc) != 1 {
		t.Fatalf("want one incident, got %d", len(inc))
	}
}

func TestVoteDeputy(t *testing.T) {
	b := startBuying(t, `{"kind":"vote","rule":"all","role":"member","decision":"ok"}`, nil)
	from, to := b.s.Now().Add(-time.Hour), b.s.Now().Add(time.Hour)
	for id, dep := range map[string]string{"m1": "m2", "m3": "head"} {
		u, _ := b.s.S.GetUser(b.ctx, id)
		u.OOO = &store.OutOfOffice{From: &from, To: &to, Delegate: dep}
		if err := b.s.S.PutUser(b.ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	b.toGroup()
	got := map[string]int{}
	for _, w := range b.open("group") {
		got[w.Assignee]++
	}
	if got["m1"] != 1 || got["m2"] != 1 || got["head"] != 1 {
		t.Fatalf("asked %v: a deputy who is a member must not vote twice", got)
	}
}

const levels = `{"kind":"levels","amount":"amount","decision":"ok","result":"approvals","levels":[{"role":"head","upTo":100},{"role":"chief","upTo":1000},{"role":"top"}]}`

func TestApprovalLevels(t *testing.T) {
	as := func(r string) app.Actor { return app.Actor{ID: r, Roles: []string{r}} }
	for amount, n := range map[float64]int{100: 1, 101: 2, 5000: 3} {
		b := startBuying(t, levels, map[string]any{"amount": amount})
		b.toGroup()
		for i, r := range []string{"head", "chief", "top"}[:n] {
			if len(b.open("buy")) != 0 {
				t.Fatalf("%v passed after %d levels", amount, i)
			}
			if w := b.open("group"); len(w) != 1 || w[0].Role != r {
				t.Fatalf("%v level %d: %+v", amount, i, w)
			}
			b.must(as(r), "group", map[string]any{"ok": true})
		}
		if len(b.open("buy")) != 1 {
			t.Fatalf("%v did not pass after %d levels", amount, n)
		}
	}
	// a no at any level ends it
	b := startBuying(t, levels, map[string]any{"amount": 5000.0})
	b.toGroup()
	b.must(as("head"), "group", map[string]any{"ok": true})
	b.must(as("chief"), "group", map[string]any{"ok": false})
	if len(b.open("group"))+len(b.open("buy")) != 0 || b.vars()["ok"] != false {
		t.Fatal("a rejected request went on")
	}
	// an amount nobody filled in must not stop at the lowest level
	b = startBuying(t, levels, nil)
	b.toGroup()
	if len(b.open("group")) != 0 {
		t.Fatal("approval asked without an amount")
	}
}

// The role set on the step itself never takes the place of a level's role.
func TestLevelsKeepTheirRole(t *testing.T) {
	b := startBuying(t, levels, map[string]any{"amount": 5000.0})
	bs := []store.Binding{}
	steps, err := b.s.Steps(b.ctx, b.c.VersionID)
	if err != nil {
		t.Fatal(err)
	}
	grouped := false
	for _, x := range steps {
		if x.Group != nil {
			grouped = true
			x.Binding.Role, x.Binding.VersionID = "clerk", b.c.VersionID
			bs = append(bs, x.Binding)
		}
	}
	if !grouped {
		t.Fatal("no step says that a group answers it")
	}
	if err := b.s.S.PutBindings(b.ctx, b.c.VersionID, bs); err != nil {
		t.Fatal(err)
	}
	b.toGroup()
	if w := b.open("group"); len(w) != 1 || w[0].Role != "head" {
		t.Fatalf("%+v", w)
	}
}

func TestSendBack(t *testing.T) {
	b := startBuying(t, `{"kind":"vote","role":"member","decision":"ok"}`, nil)
	b.must(app.Actor{ID: "clerk2", Roles: []string{"clerk"}}, "request", map[string]any{"item": "chair"})
	at := b.s.Now().Add(time.Minute)
	b.s.Now = func() time.Time { return at }
	b.must(buyClerk, "price", nil)
	w := b.open("review")[0]
	back, _ := b.s.WorkExtras(b.ctx, sysAdmin, w, b.c0(), nil)
	if len(back) != 2 || back[0].Node != "price" || back[1].Person != "clerk2" {
		t.Fatalf("back %+v", back)
	}
	if _, err := b.s.SendBack(b.ctx, officer, w.ID, "request", " "); err == nil {
		t.Fatal("sent back without a reason")
	}
	if _, err := b.s.SendBack(b.ctx, officer, w.ID, "buy", "x"); err == nil {
		t.Fatal("sent back to a later step")
	}
	if _, err := b.s.SendBack(b.ctx, buyClerk, w.ID, "request", "x"); err == nil {
		t.Fatal("somebody without the step sent it back")
	}
	if _, err := b.s.SendBack(b.ctx, officer, w.ID, "request", "which colour?"); err != nil {
		t.Fatal(err)
	}
	r := b.open("request")
	if len(r) != 1 || r[0].Assignee != "clerk2" || r[0].Note != "which colour?" || r[0].NoteBy != "officer1" || len(b.open("review")) != 0 {
		t.Fatalf("opened %+v", r)
	}
	b.must(app.Actor{ID: "clerk2", Roles: []string{"clerk"}}, "request", map[string]any{"item": "blue chair"})
	// straight back to who asked, not through "price" again
	v := b.open("review")
	if len(v) != 1 || v[0].Assignee != "officer1" || v[0].Note != "" || len(b.open("price")) != 0 {
		t.Fatalf("returned %+v", v)
	}
	b.must(officer, "review", nil)
	if len(b.open("group")) != 3 {
		t.Fatal("the case did not go on")
	}
	if err := b.do(who("m1"), "group", map[string]any{}); err == nil || !strings.Contains(err.Error(), "Approve") {
		t.Fatalf("a vote without an answer: %v", err)
	}
}

func (b *buyRun) c0() *store.Case {
	c, err := b.s.S.GetCase(b.ctx, b.c.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	return c
}

// Settings that could not run are refused before the flow is published.
func TestPanelChecked(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "buying", Name: "Buying"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{`{"kind":"vote"}`, `{`, `{"kind":"vote","role":"x","rule":"0"}`, `{"kind":"levels","decision":"ok"}`,
		`{"kind":"levels","decision":"ok","amount":"a","levels":[{"role":"a"},{"role":"b"}]}`,
		`{"kind":"levels","decision":"ok","amount":"a","levels":[{"role":"a","upTo":5},{"role":"b","upTo":5}]}`} {
		v, _, err := s.CreateDraft(ctx, designer, "buying", fmt.Sprintf(buying, p), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Transition(ctx, designer, v.ID, "submit"); err == nil {
			t.Errorf("%s was accepted", p)
		}
	}
}

// The case list says where a case is, who has it and what it waits for.
func TestCaseRows(t *testing.T) {
	b := startBuying(t, `{"kind":"vote","rule":"majority","role":"member","decision":"ok"}`, nil)
	other := startBuying(t, `{"kind":"vote","rule":"majority","role":"member","decision":"ok"}`, nil)
	_ = other
	rows, err := b.s.CaseRows(b.ctx, buyClerk, []*store.Case{b.c0()})
	if err != nil || len(rows) != 1 || len(rows[0].Now) != 1 || rows[0].Now[0].Name != "Request" || rows[0].Now[0].Role != "clerk" {
		t.Fatalf("%+v %v", rows, err)
	}
	b.toGroup()
	rows, _ = b.s.CaseRows(b.ctx, buyClerk, []*store.Case{b.c0()})
	if len(rows[0].Now) != 3 || rows[0].Now[0].Who == "" {
		t.Fatalf("group: %+v", rows[0].Now)
	}
}

// A member of a group step may send the work back too. The others are not
// asked any more, and after the change everyone is asked again.
func TestGroupSendsBack(t *testing.T) {
	for name, x := range map[string]struct {
		panel string
		first func(*buyRun)
		asks  string // who sends it back
		again int    // work open after the change
	}{
		"vote": {`{"kind":"vote","role":"member","decision":"ok"}' cm:sendBack='any`, func(b *buyRun) { b.must(who("m1"), "group", map[string]any{"ok": true}) }, "m2", 3},
		"levels": {levels + `' cm:sendBack='request`, func(b *buyRun) {
			b.must(app.Actor{ID: "head", Roles: []string{"head"}}, "group", map[string]any{"ok": true})
		}, "chief", 1},
	} {
		b := startBuying(t, x.panel, map[string]any{"amount": 5000.0})
		b.toGroup()
		x.first(b)
		by := app.Actor{ID: x.asks, Roles: []string{map[string]string{"m2": "member", "chief": "chief"}[x.asks]}}
		var w *store.Work
		for _, o := range b.open("group") {
			if o.Assignee == x.asks || o.Role == x.asks {
				w = o
			}
		}
		if w == nil {
			t.Fatalf("%s: nothing for %s in %+v", name, x.asks, b.open("group"))
		}
		back, _ := b.s.WorkExtras(b.ctx, sysAdmin, w, b.c0(), nil)
		if len(back) == 0 {
			t.Fatalf("%s: not offered to send back", name)
		}
		if _, err := b.s.SendBack(b.ctx, by, w.ID, "request", "wrong price"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		r := b.open("request")
		if len(r) != 1 || r[0].Note != "wrong price" || r[0].NoteBy != x.asks || len(b.open("group")) != 0 {
			t.Fatalf("%s: opened %+v, group %+v", name, r, b.open("group"))
		}
		b.must(app.Actor{ID: r[0].Assignee, Roles: []string{"clerk"}}, "request", nil)
		g := b.open("group")
		if len(g) != x.again || g[0].Note != "" {
			t.Fatalf("%s: asked again %+v", name, g)
		}
		if _, st := b.s.WorkExtras(b.ctx, sysAdmin, g[0], b.c0(), nil); st == nil || st.Answered != 0 {
			t.Fatalf("%s: old answers still count: %+v", name, st)
		}
	}
}
