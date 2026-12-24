package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const cmHead = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p">`

// flow writes a straight flow of the given elements.
func flow(els ...string) string {
	x := cmHead + `<startEvent id="s"/>` + strings.Join(els, "") + `<endEvent id="e"/>`
	at := "s"
	for i, el := range els {
		id := strings.SplitN(strings.SplitN(el, `id="`, 2)[1], `"`, 2)[0]
		x += fmt.Sprintf(`<sequenceFlow id="f%d" sourceRef="%s" targetRef="%s"/>`, i, at, id)
		at = id
	}
	return x + fmt.Sprintf(`<sequenceFlow id="fe" sourceRef="%s" targetRef="e"/></process></definitions>`, at)
}

type kit struct {
	t   *testing.T
	s   *app.Service
	ctx context.Context
}

func newKit(t *testing.T, people map[string][]string) *kit {
	k := &kit{t, app.New(newStore(t), nil, []byte("x")), context.Background()}
	for id, roles := range people {
		k.ok(k.s.S.PutUser(k.ctx, &store.UserProfile{ID: id, Name: id, Roles: roles, Active: true}))
	}
	return k
}

func (k *kit) ok(err error) {
	k.t.Helper()
	if err != nil {
		k.t.Fatal(err)
	}
}

func (k *kit) form(key, fields string) {
	k.t.Helper()
	var fs []any
	k.ok(json.Unmarshal([]byte(fields), &fs))
	_, err := k.s.PutForm(k.ctx, designer, store.Form{Key: key, Name: key, Schema: map[string]any{"fields": fs}})
	k.ok(err)
}

func (k *kit) draft(key, xml string, m *store.CaseModel, bs ...store.Binding) *store.Version {
	k.t.Helper()
	_, _ = k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: key, Name: key})
	v, _, err := k.s.CreateDraft(k.ctx, designer, key, xml, "", 0)
	k.ok(err)
	if m != nil {
		_, err = k.s.PutModel(k.ctx, designer, v.ID, m)
		k.ok(err)
	}
	if len(bs) > 0 {
		k.ok(k.s.PutBindings(k.ctx, designer, v.ID, bs))
	}
	return v
}

func (k *kit) publish(key, xml string, m *store.CaseModel, bs ...store.Binding) *store.Version {
	k.t.Helper()
	v := k.draft(key, xml, m, bs...)
	publish(k.t, k.s, k.ctx, v.ID)
	return v
}

func (k *kit) start(by app.Actor, key string, vars map[string]any) *store.Case {
	k.t.Helper()
	c, err := k.s.StartCase(k.ctx, by, app.StartInput{ProcessKey: key, Title: "T", Vars: vars})
	k.ok(err)
	return c
}

func (k *kit) work(caseID, node string) []*store.Work {
	ws, _ := k.s.S.ListWork(k.ctx, store.WorkFilter{CaseID: caseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	var out []*store.Work
	for _, w := range ws {
		if w.Node == node {
			out = append(out, w)
		}
	}
	return out
}

func (k *kit) do(by app.Actor, caseID, node string, data map[string]any) error {
	k.t.Helper()
	ws := k.work(caseID, node)
	if len(ws) == 0 {
		k.t.Fatalf("nothing open at %s", node)
	}
	_, err := k.s.Complete(k.ctx, by, ws[0].ID, data)
	return err
}

func (k *kit) vars(caseID string) map[string]any {
	c, err := k.s.S.GetCase(k.ctx, caseID)
	k.ok(err)
	return c.Instance.Vars
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

// What a form only shows cannot be changed by who fills it in, and what it
// does not ask is not taken.
func TestOnlyWhatIsAskedIsTaken(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "fin": {"finance"}})
	k.form("ask", `[{"key":"total","label":"Total","type":"money"},{"key":"costs","label":"Costs","type":"table","columns":[{"key":"name","label":"Name","type":"text"},{"key":"cost","label":"Cost","type":"money"}]}]`)
	k.form("check", `[
	 {"key":"total","label":"Total","type":"money","readOnly":true},
	 {"key":"half","label":"Half","type":"money","calc":"vat * 2"},
	 {"key":"vat","label":"Tax","type":"money","calc":"total * 0.07"},
	 {"key":"year","label":"Year","type":"text","readOnly":true,"default":"2570"},
	 {"key":"passed","label":"Passed","type":"radio","options":[{"value":"y","label":"y"},{"value":"n","label":"n"}]},
	 {"key":"why","label":"Why not","type":"text","visibleIf":"passed == 'n'"},
	 {"key":"note","label":"Note","type":"text","lock":{"rules":[{"field":"total","op":"gt","value":"1000"}]}},
	 {"key":"costs","label":"Costs","type":"table","columns":[{"key":"name","label":"Name","type":"text","readOnly":true},{"key":"cost","label":"Cost","type":"money","readOnly":true},{"key":"seen","label":"Seen","type":"number","min":0,"max":10}]}]`)
	k.publish("budget", flow(`<userTask id="ask" cm:role="clerk" cm:form="ask"/>`, `<userTask id="check" cm:role="finance" cm:form="check"/>`), nil)
	ann, fin := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "fin", Roles: []string{"finance"}}
	c := k.start(ann, "budget", nil)
	rows := []any{map[string]any{"name": "a", "cost": 10.0}, map[string]any{"name": "b", "cost": 20.0}}
	k.ok(k.do(ann, c.ID, "ask", map[string]any{"total": 3e6, "costs": rows, "initiator": "fin"}))
	if x := k.vars(c.ID); x["initiator"] != "ann" {
		t.Fatalf("somebody else asked for it: %v", x["initiator"])
	}
	bad := map[string]any{"costs": []any{map[string]any{"name": "a", "cost": 10.0, "seen": 11.0}}}
	if err := k.do(fin, c.ID, "check", bad); err == nil || !strings.Contains(err.Error(), "≤ 10") {
		t.Fatalf("over the most of a column: %v", err)
	}
	k.ok(k.do(fin, c.ID, "check", map[string]any{"total": 1.0, "vat": 5.0, "zzz": 1, "passed": "y", "why": "hidden", "note": "locked", "year": "1999",
		"costs": []any{map[string]any{"name": "b", "cost": 20.0, "seen": 1.0}, map[string]any{"name": "a", "cost": 99.0, "seen": 2.0}, map[string]any{"seen": 3.0}}}))
	v := k.vars(c.ID)
	if v["total"] != 3e6 || v["zzz"] != nil || v["why"] != nil || v["note"] != nil || v["year"] != "2570" || v["passed"] != "y" {
		t.Fatalf("kept %s", js(v))
	}
	if n, _ := v["half"].(float64); n < 419999 || n > 420001 {
		t.Fatalf("a value worked out of one further down: %v", v["half"])
	}
	if got := js(v["costs"]); got != `[{"cost":20,"name":"b","seen":1},{"seen":2},{"seen":3}]` {
		t.Fatalf("rows %s", got)
	}
}

func TestCaseField(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	k.publish("plan", flow(`<userTask id="a" cm:role="clerk"/>`), nil)
	k.form("pick", `[{"key":"plan","label":"Plan","type":"case","process":"plan","copy":{"budget":"budget","owner":"who"}},{"key":"budget","label":"Budget","type":"money","readOnly":true}]`)
	k.publish("buy", flow(`<userTask id="a" cm:role="clerk" cm:form="pick"/>`), nil)
	p := k.start(ann, "plan", map[string]any{"budget": 500.0, "owner": "Bo"})
	c := k.start(ann, "buy", nil)
	if err := k.do(ann, c.ID, "a", map[string]any{"plan": "NO-1"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a case that is not there: %v", err)
	}
	for _, x := range []any{map[string]any{"number": p.Number}, []any{p.Number}, 7.0, true} { // nobody would have looked whether it is there
		if err := k.do(ann, c.ID, "a", map[string]any{"plan": x}); !errors.Is(err, app.ErrInvalid) {
			t.Fatalf("a case given as %v: %v", x, err)
		}
	}
	k.ok(k.do(ann, c.ID, "a", map[string]any{"plan": p.Number, "budget": 9e9, "who": "Zed"}))
	if v := k.vars(c.ID); v["plan"] != p.Number || v["budget"] != 500.0 || v["who"] != "Bo" {
		t.Fatalf("brought along %s", js(v))
	}
}

// Every kind of field the form builder offers can be saved.
func TestEveryKindOfField(t *testing.T) {
	k := newKit(t, nil)
	for _, kind := range strings.Fields("text textarea number money date select multiselect radio checkbox user org file table case consent section display") {
		k.form("one", fmt.Sprintf(`[{"key":"x","label":"X","type":%q,"process":"p","purpose":"q"}]`, kind))
	}
}

func rowModel() *store.CaseModel {
	return &store.CaseModel{Data: []store.DataField{{Key: "vendors", Label: "Vendors", Type: "list", Columns: []store.DataField{{Key: "vendor", Label: "Vendor", Type: "text"}, {Key: "price", Label: "Price", Type: "money"}}}}}
}

// Work repeated for each row keeps every answer in its row.
func TestOnePerRow(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	k.form("look", `[{"key":"vendor","label":"Vendor","type":"text","readOnly":true},{"key":"passed","label":"Passed","type":"checkbox"}]`)
	k.publish("look", flow(`<userTask id="a" cm:role="clerk" cm:form="look"/>`), nil)
	each := `<multiInstanceLoopCharacteristics cm:collection="vendors" cm:elementVariable="item"/>`
	k.publish("tender", flow(`<callActivity id="kid" calledElement="look">`+each+`</callActivity>`, `<userTask id="own" cm:role="clerk" cm:form="look">`+each+`</userTask>`), rowModel())
	c := k.start(ann, "tender", map[string]any{"vendors": []any{map[string]any{"vendor": "A", "price": 1.0}, map[string]any{"vendor": "B", "price": 2.0}}})
	kids, _ := k.s.S.FindCases(k.ctx, store.CaseFilter{ParentID: c.ID})
	if len(kids) != 2 {
		t.Fatalf("%d sub-cases", len(kids))
	}
	for _, kid := range kids {
		v := k.vars(kid.ID)
		if name, _ := v["vendor"].(string); name == "" || v["item"] != nil || v["caseNumber"] != kid.Number || v["initiator"] != "ann" || kid.Title != "T / look: "+name {
			t.Fatalf("sub-case %q %s", kid.Title, js(v))
		}
		k.ok(k.do(ann, kid.ID, "a", map[string]any{"passed": v["vendor"] == "A"}))
	}
	v := k.vars(c.ID)
	if got := js(v["vendors"]); got != `[{"passed":true,"price":1,"vendor":"A"},{"passed":false,"price":2,"vendor":"B"}]` || v["passed"] != nil || v["caseNumber"] != c.Number {
		t.Fatalf("results %s", js(v))
	}
	for _, w := range k.work(c.ID, "own") {
		if w.Input["loopLabel"] != w.Input["vendor"] || w.Input["vendor"] == nil {
			t.Fatalf("work %s", js(w.Input))
		}
		_, err := k.s.Complete(k.ctx, ann, w.ID, map[string]any{"passed": w.Input["vendor"] == "B"})
		k.ok(err)
	}
	if got := js(k.vars(c.ID)["vendors"]); got != `[{"passed":false,"price":1,"vendor":"A"},{"passed":true,"price":2,"vendor":"B"}]` {
		t.Fatalf("answers %s", got)
	}
	empty := k.start(ann, "tender", nil) // a table nobody filled in
	if empty.Status != "completed" {
		t.Fatalf("without rows: %s", empty.Status)
	}
}

// Whoever asked does not approve, however the work reaches them.
func TestKeptFromWhoAsked(t *testing.T) {
	people := map[string][]string{"ann": {"clerk", "head"}, "bob": {"head"}, "cat": {"clerk"}}
	k := newKit(t, people)
	as := func(id string) app.Actor { return app.Actor{ID: id, Roles: people[id]} }
	k.publish("leave", flow(`<userTask id="ask" cm:role="clerk"/>`, `<userTask id="ok" cm:role="head"/>`), nil,
		store.Binding{NodeID: "ok", UI: "form", Role: "head", Route: &store.Routing{Mode: "role", NotSame: []string{"requester"}}})
	c := k.start(as("ann"), "leave", nil)
	k.ok(k.do(as("ann"), c.ID, "ask", nil))
	w := k.work(c.ID, "ok")[0]
	if ws, _ := k.s.Inbox(k.ctx, as("ann"), false); len(ws) != 0 {
		t.Fatal("her own request is on her list")
	}
	if _, err := k.s.Claim(k.ctx, as("ann"), w.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("taken: %v", err)
	}
	if err := k.do(as("ann"), c.ID, "ok", nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("done: %v", err)
	}
	// the system of somebody else is held to it like a person
	erp := app.Actor{ID: "svc:alpha/1", Roles: people["ann"]}
	own := k.start(erp, "leave", nil)
	k.ok(k.do(erp, own.ID, "ask", nil))
	if err := k.do(erp, own.ID, "ok", nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a system approves its own request: %v", err)
	}
	sup := app.Actor{ID: "sup", Roles: []string{app.RoleSupervisor}}
	if _, err := k.s.Reassign(k.ctx, sup, w.ID, "ann", ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("given by hand: %v", err)
	}
	// on leave: the deputy may not be the one who asked either
	now := k.s.Now()
	on := func(who, deputy string) {
		u, _ := k.s.S.GetUser(k.ctx, who)
		u.OOO = &store.OutOfOffice{From: &now, Delegate: deputy}
		_, err := k.s.SaveProfile(k.ctx, as(who), u)
		k.ok(err)
	}
	on("bob", "ann")
	if w = k.work(c.ID, "ok")[0]; w.Assignee != "" {
		t.Fatalf("went to %s", w.Assignee)
	}
	on("bob", "cat") // ann is there but may not: nobody else is left, so the work that waits moves at once
	if w = k.work(c.ID, "ok")[0]; w.Assignee != "cat" {
		t.Fatalf("%+v", w)
	}
}

// The way without a condition is for every other case, wherever it was drawn.
func TestOtherwiseComesLast(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	k.publish("way", cmHead+`<startEvent id="s"/><exclusiveGateway id="g"/><userTask id="small" cm:role="clerk"/><userTask id="big" cm:role="clerk"/><endEvent id="e"/>
	<sequenceFlow id="1" sourceRef="s" targetRef="g"/><sequenceFlow id="2" sourceRef="g" targetRef="small"/>
	<sequenceFlow id="3" sourceRef="g" targetRef="big"><conditionExpression>amount &gt; 5</conditionExpression></sequenceFlow>
	<sequenceFlow id="4" sourceRef="small" targetRef="e"/><sequenceFlow id="5" sourceRef="big" targetRef="e"/></process></definitions>`, nil)
	for amount, node := range map[float64]string{3: "small", 9: "big"} {
		if c := k.start(ann, "way", map[string]any{"amount": amount}); len(k.work(c.ID, node)) != 1 {
			t.Fatalf("%v did not go to %s", amount, node)
		}
	}
}

func TestStandIns(t *testing.T) {
	people := map[string][]string{"ann": {"clerk"}, "bob": {"head"}, "cat": {"clerk"}}
	k := newKit(t, people)
	as := func(id string) app.Actor { return app.Actor{ID: id, Roles: people[id]} }
	k.publish("leave", flow(`<userTask id="ok" cm:role="head"/>`), nil)
	c := k.start(as("ann"), "leave", nil)
	later := k.s.Now().Add(time.Hour)
	bob, _ := k.s.S.GetUser(k.ctx, "bob")
	bob.OOO = &store.OutOfOffice{From: &later, Delegate: "cat"}
	_, err := k.s.SaveProfile(k.ctx, as("bob"), bob)
	k.ok(err)
	if n, _ := k.s.RunStandIns(k.ctx); n != 0 {
		t.Fatal("moved before the leave began")
	}
	k.s.Now = func() time.Time { return later.Add(time.Minute) }
	if n, err := k.s.RunStandIns(k.ctx); n != 1 || err != nil {
		t.Fatalf("moved %d %v", n, err)
	}
	if w := k.work(c.ID, "ok")[0]; w.Assignee != "cat" || w.DelegatedFrom != "bob" {
		t.Fatalf("%+v", w)
	}
	if n, _ := k.s.RunStandIns(k.ctx); n != 0 {
		t.Fatal("moved twice")
	}
	k.ok(k.do(as("cat"), c.ID, "ok", nil))
	if w := k.work(k.start(as("ann"), "leave", nil).ID, "ok")[0]; w.Assignee != "cat" { // new work too
		t.Fatalf("%+v", w)
	}
}

func TestProblems(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	gate := cmHead + `<startEvent id="s"/><userTask id="a" name="Ask" cm:role="nobody-has" cm:sla="3 days"/><exclusiveGateway id="g"/><callActivity id="c"/><callActivity id="d" calledElement="nope"/><serviceTask id="svc"/><businessRuleTask id="r"/><userTask id="open"/><endEvent id="e"/>
	<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="g"/>
	<sequenceFlow id="3" sourceRef="g" targetRef="c"><conditionExpression>amount &gt; </conditionExpression></sequenceFlow>
	<sequenceFlow id="4" sourceRef="g" targetRef="d"><conditionExpression>amount &gt; 5</conditionExpression></sequenceFlow>
	<sequenceFlow id="5" sourceRef="c" targetRef="svc"/><sequenceFlow id="6" sourceRef="d" targetRef="svc"/><sequenceFlow id="7" sourceRef="svc" targetRef="r"/><sequenceFlow id="8" sourceRef="r" targetRef="open"/><sequenceFlow id="9" sourceRef="open" targetRef="e"/></process></definitions>`
	v := k.draft("broken", gate, nil)
	ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	got := map[string]string{}
	for _, p := range ps {
		got[p.Node+" "+p.Code] = p.Level
	}
	for x, level := range map[string]string{"a time-bad": "error", "a role-empty": "warning", "g cond-bad": "error", "g no-otherwise": "warning", "c child-none": "error",
		"d child-missing": "error", "svc connector-none": "error", "r decision-none": "error", "open nobody": "warning"} {
		if got[x] != level {
			t.Errorf("%s: %q, want %s", x, got[x], level)
		}
	}
	var refused *app.ProblemsError
	if _, err := k.s.Transition(k.ctx, designer, v.ID, "submit"); !errors.As(err, &refused) || !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("submitted: %v", err)
	}
	// what the flow may hold but nothing follows is said before it is published
	v = k.draft("silent", cmHead+`<startEvent id="s"/><startEvent id="daily"><timerEventDefinition><timeCycle>R/P1D</timeCycle></timerEventDefinition></startEvent>
	<userTask id="a" cm:role="clerk"><multiInstanceLoopCharacteristics><loopCardinality>3</loopCardinality><completionCondition>nrOfCompletedInstances &gt; 1</completionCondition></multiInstanceLoopCharacteristics></userTask><endEvent id="e"/>
	<subProcess id="ev" triggeredByEvent="true"><startEvent id="m"><messageEventDefinition messageRef="x"/></startEvent><endEvent id="me"/><sequenceFlow id="9" sourceRef="m" targetRef="me"/></subProcess>
	<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="daily" targetRef="a"/><sequenceFlow id="3" sourceRef="a" targetRef="e"/></process></definitions>`, nil)
	ps, err = k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	got = map[string]string{}
	for _, p := range ps {
		got[p.Node+" "+p.Code] = p.Level
	}
	for x, level := range map[string]string{"daily start-clock": "warning", "a each-early": "warning", "ev event-sub": "error", "m start-event": "", "s start-event": ""} {
		if got[x] != level {
			t.Errorf("%s: %q, want %s", x, got[x], level)
		}
	}
	// an address the server may not call is said before, not at the first case
	t.Setenv("CM_CONNECTOR_ALLOW", "erp.example")
	for at, codes := range map[string]int{"http://erp.example/x": 0, "http://elsewhere.example": 1} {
		v = k.draft("host", flow(`<serviceTask id="a" cm:url="`+at+`"/>`), nil)
		if ps, _ = k.s.VersionProblems(k.ctx, designer, v.ID); len(ps) != codes {
			t.Fatalf("%s: %+v", at, ps)
		}
	}
	// a condition on a field nothing fills in, and "one per row" of a text
	v = k.draft("vague", flow(`<userTask id="a" cm:role="clerk"><multiInstanceLoopCharacteristics cm:collection="name"/></userTask>`), &store.CaseModel{Data: []store.DataField{{Key: "name", Label: "Name", Type: "text"}}})
	if ps, _ = k.s.VersionProblems(k.ctx, designer, v.ID); len(ps) != 1 || ps[0].Code != "each-not-list" {
		t.Fatalf("%+v", ps)
	}
}
