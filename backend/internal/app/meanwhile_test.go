package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const besideEachOther = cmHead + `<startEvent id="s"/><parallelGateway id="fork"/><userTask id="law" cm:role="clerk" cm:form="shared"/><userTask id="money" cm:role="clerk" cm:form="shared"/><parallelGateway id="join"/><userTask id="last" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="fork"/><sequenceFlow id="2" sourceRef="fork" targetRef="law"/><sequenceFlow id="3" sourceRef="fork" targetRef="money"/>
<sequenceFlow id="4" sourceRef="law" targetRef="join"/><sequenceFlow id="5" sourceRef="money" targetRef="join"/><sequenceFlow id="6" sourceRef="join" targetRef="last"/><sequenceFlow id="7" sourceRef="last" targetRef="e"/></process></definitions>`

// Two people have the form open at two steps that stand beside each other. The
// second one sends everything the page showed, also what the first one has
// changed since: that must not come back.
func TestTwoStepsDoNotOverwriteEachOther(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "ben": {"clerk"}})
	ben := app.Actor{ID: "ben", Roles: []string{"clerk"}}
	k.form("shared", `[{"key":"amount","label":"Amount","type":"money"},{"key":"note","label":"Note","type":"text"},{"key":"must","label":"Place","type":"text","required":true},
	 {"key":"rows","label":"Rows","type":"table","columns":[{"key":"n","label":"N","type":"number"},{"key":"twice","label":"Twice","type":"number","calc":"(n ?? 0) * 2"}]}]`)
	k.publish("p", besideEachOther, nil)
	first := obj{"amount": 100.0, "note": "as it was", "must": "here", "rows": []any{obj{"n": 1.0}}}
	began := func() obj {
		return obj{"amount": 100.0, "note": "as it was", "must": "here", "rows": []any{obj{"n": 1.0}}}
	}
	c := k.start(annClerk, "p", first)
	k.ok(k.do(annClerk, c.ID, "law", obj{"amount": 250.0, "note": "as it was", "must": "here", "rows": []any{obj{"n": 1.0}, obj{"n": 5.0}}, "$began": began()}))

	// ben changes the note only; his page still shows 100 and one row
	k.ok(k.do(ben, c.ID, "money", obj{"amount": 100.0, "note": "checked", "must": "here", "rows": []any{obj{"n": 1.0, "twice": 2.0}}, "$began": began()}))
	v := k.vars(c.ID)
	if v["amount"] != 250.0 || v["note"] != "checked" || js(v["rows"]) != `[{"n":1,"twice":2},{"n":5,"twice":10}]` {
		t.Errorf("the answer of ann is gone: %s", js(v))
	}
	if _, there := v["$began"]; there {
		t.Error("what the page began with is no answer")
	}

	// both change the amount: ben is told what ann wrote, and nothing is lost
	c = k.start(annClerk, "p", first)
	k.ok(k.do(annClerk, c.ID, "law", obj{"amount": 250.0, "must": "here", "$began": began()}))
	mine := obj{"amount": 300.0, "note": "as it was", "must": "here", "$began": began()}
	err := k.do(ben, c.ID, "money", mine)
	var both *app.MeanwhileError
	if !errors.As(err, &both) || !errors.Is(err, app.ErrConflict) || len(both.List) != 1 || both.List[0].Key != "amount" || both.List[0].Label != "Amount" || both.List[0].Value != 250.0 {
		t.Fatalf("two amounts, and nobody was told: %v", err)
	}
	if v := k.vars(c.ID); v["amount"] != 250.0 || len(k.work(c.ID, "money")) != 1 {
		t.Fatalf("refused, and kept all the same: %s", js(v))
	}
	mine["$began"].(obj)["amount"] = 250.0 // he has seen it, and says 300
	k.ok(k.do(ben, c.ID, "money", mine))
	if v := k.vars(c.ID); v["amount"] != 300.0 {
		t.Errorf("his answer after he saw hers: %s", js(v))
	}

	// both say the same: nothing to ask. And a program that sends nothing of this goes on as before
	c = k.start(annClerk, "p", first)
	k.ok(k.do(annClerk, c.ID, "law", obj{"amount": 250.0, "must": "here"}))
	k.ok(k.do(ben, c.ID, "money", obj{"amount": 250.0, "must": "here", "$began": began()}))
	k.ok(k.do(ben, c.ID, "last", obj{"$began": began()}))
	if _, there := k.vars(c.ID)["$began"]; there {
		t.Error("kept by a step without a form")
	}
}

// A question this person may only read, or may not see, is no reason to refuse
// and its value is not told.
func TestMeanwhileTellsNothingHidden(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "fin": {"finance"}})
	fin := app.Actor{ID: "fin", Roles: []string{"finance"}}
	k.form("shared", `[{"key":"secret","label":"Secret","type":"text","hiddenFor":["finance"]},{"key":"seen","label":"Seen","type":"text","readOnlyFor":["finance"]},{"key":"note","label":"Note","type":"text"}]`)
	k.publish("p", strings.Replace(besideEachOther, `id="money" cm:role="clerk"`, `id="money" cm:role="finance"`, 1), nil)
	c := k.start(annClerk, "p", obj{"secret": "a", "seen": "a", "note": "a"})
	k.ok(k.do(annClerk, c.ID, "law", obj{"secret": "b", "seen": "b", "note": "a"}))
	if err := k.do(fin, c.ID, "money", obj{"secret": "x", "note": "c", "$began": obj{"secret": "a", "note": "a"}}); !errors.Is(err, app.ErrForbidden) || strings.Contains(err.Error(), `"b"`) {
		t.Errorf("a hidden question: %v", err)
	}
	k.ok(k.do(fin, c.ID, "money", obj{"seen": "a", "note": "c", "$began": obj{"seen": "a", "note": "a"}}))
	if v := k.vars(c.ID); v["secret"] != "b" || v["seen"] != "b" || v["note"] != "c" {
		t.Errorf("kept %s", js(v))
	}
}

// What is taken out of a case for a person's privacy goes out of the draft
// too, also of what the draft began with.
func TestStrippedDraftKeepsNothing(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("shared", `[{"key":"name","label":"Name","type":"text"},{"key":"note","label":"Note","type":"text"}]`)
	k.publish("p", besideEachOther, nil)
	c := k.start(annClerk, "p", obj{"name": "Somsri"})
	w := k.work(c.ID, "law")[0]
	k.ok(second(k.s.SaveDraft(k.ctx, annClerk, w.ID, obj{"name": "Somsri", "note": "x", "$began": obj{"name": "Somsri", "note": nil}})))
	k.ok(k.s.S.StripWork(k.ctx, c.ID, []string{"name"}))
	w, err := k.s.S.GetWork(k.ctx, w.ID)
	k.ok(err)
	if x := js(w.Draft); strings.Contains(x, "Somsri") || !strings.Contains(x, `"note":"x"`) {
		t.Errorf("the draft still says %s", x)
	}
}

// An action without a form keeps no word of the page either.
func TestActionWithoutAFormKeepsOnlyAnswers(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.publish("p", flow(`<userTask id="one" cm:role="clerk"/>`), &store.CaseModel{Stages: []store.Stage{{Key: "all", Name: "All", Kind: "primary", Steps: []string{"one"}}},
		Actions: []store.CaseAction{{Key: "note", Label: "Note", Kind: "update"}}})
	c := k.start(annClerk, "p", nil)
	k.ok(second(k.s.RunAction(k.ctx, annClerk, c.ID, "note", obj{"note": "n", "$began": obj{"note": nil}})))
	v := k.vars(c.ID)
	if _, there := v["$began"]; there || v["note"] != "n" {
		t.Errorf("kept %s", js(v))
	}
}
