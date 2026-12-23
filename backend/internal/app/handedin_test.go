package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Two approvals that share one form, as versions made earlier do: nobody
// starts with the words of another, and paper gives each step its own.
func TestEveryDecisionKeepsItsOwnWords(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"officer"}, "dir": {"director"}, "eve": {"reader"}})
	bob, dir := app.Actor{ID: "bob", Roles: []string{"officer"}}, app.Actor{ID: "dir", Roles: []string{"director"}}
	k.form("ask", `[{"key":"goal","label":"Goal","type":"textarea"},{"key":"sum","label":"Sum","type":"money"},{"key":"pay","label":"Pay","type":"money","hiddenFor":["director"]}]`)
	k.form("say", `[{"key":"comment","label":"Comment","type":"textarea"},{"key":"goal","label":"Goal","type":"textarea"}]`)
	k.publish("ask", flow(`<userTask id="t" name="Ask" cm:assignee="${initiator}" cm:form="ask"/>`,
		`<userTask id="o" name="Officer" cm:role="officer" cm:form="say" cm:outcome="o_ok"/>`, `<userTask id="d" name="Director" cm:role="director" cm:form="say" cm:outcome="d_ok"/>`), nil)
	c := k.start(annClerk, "ask", nil)
	if _, err := k.s.HandedTo(k.ctx, app.Actor{ID: "eve", Roles: []string{"reader"}}, "nowhere"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"goal": "A road", "sum": 5.0, "pay": 7.0}))
	k.ok(k.do(bob, c.ID, "o", map[string]any{"goal": "A longer road", "comment": "Complete", "o_ok": true}))

	w := k.work(c.ID, "d")[0]
	full, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	f, err := k.s.FormOf(k.ctx, c.VersionID, "say")
	k.ok(err)
	if x := k.s.WordsOfOthers(k.ctx, dir, w, full, f); js(x) != `["comment"]` {
		t.Fatal("the director opens with the words of the officer", js(x))
	}
	x, err := k.s.HandedTo(k.ctx, dir, w.ID)
	k.ok(err)
	if len(x.Forms) != 2 || x.Forms[0].Step != "Ask" || x.Forms[1].Step != "Officer" || x.Vars["sum"] != 5.0 || x.Vars["pay"] != nil || len(x.Forms[0].Schema["fields"].([]any)) != 2 {
		t.Fatalf("what stands above the answer: %s", js(x))
	}
	k.ok(k.do(dir, c.ID, "d", map[string]any{"comment": "As proposed", "goal": "A longer road", "d_ok": true}))

	p, err := k.s.CasePrint(k.ctx, app.Actor{ID: "root", Roles: []string{app.RoleAdmin}}, c.ID)
	k.ok(err)
	if len(p.Forms) != 3 || p.Forms[1].Own["comment"] != "Complete" || p.Forms[1].Step != "Officer" || p.Forms[2].Own != nil || p.Vars["comment"] != "As proposed" {
		t.Fatalf("the officer signs the words of the director: %s", js(p))
	}

	full, err = k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	ws, err := k.s.S.ListWork(k.ctx, store.WorkFilter{CaseID: c.ID})
	k.ok(err)
	for _, w := range ws {
		own := k.s.OwnWords(k.ctx, w, full, f, full.Instance.Vars)
		if (w.Node == "o") != (own["comment"] == "Complete") {
			t.Fatalf("finished work shows other words at %s: %s", w.Node, js(own))
		}
		if masked := k.s.OwnWords(k.ctx, w, full, f, map[string]any{"comment": "***"}); len(masked) != 0 {
			t.Fatal("a protected remark came out as the own words of a step")
		}
	}

	// who left the box empty did not say what stands there from before
	c = k.start(annClerk, "ask", nil)
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"goal": "A road", "sum": 5.0, "pay": 7.0}))
	k.ok(k.do(bob, c.ID, "o", map[string]any{"goal": "A road", "comment": "Complete", "o_ok": true}))
	k.ok(k.do(dir, c.ID, "d", map[string]any{"goal": "A road", "d_ok": true}))
	p, err = k.s.CasePrint(k.ctx, app.Actor{ID: "root", Roles: []string{app.RoleAdmin}}, c.ID)
	k.ok(err)
	if own, there := p.Forms[2].Own["comment"]; !there || own != nil || p.Forms[1].Own != nil || p.Vars["comment"] != "Complete" {
		t.Fatalf("the director signs the words of the officer: %s", js(p))
	}
}

func TestWhatACaseHandedInByRounds(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "dir": {"director"}})
	k.form("rep", `[{"key":"spent","label":"Spent","type":"money"}]`)
	k.publish("rep", flow(`<userTask id="r" name="Report" cm:assignee="${initiator}" cm:form="rep" cm:repeat="{&quot;every&quot;:1,&quot;unit&quot;:&quot;day&quot;,&quot;times&quot;:1}"><multiInstanceLoopCharacteristics cm:collection="r_rounds" cm:elementVariable="item"/></userTask>`,
		`<userTask id="d" name="Director" cm:role="director" cm:outcome="d_ok"/>`), nil)
	c := k.start(annClerk, "rep", nil)
	k.ok(k.do(annClerk, c.ID, "r", map[string]any{"spent": 12.0}))
	x, err := k.s.HandedTo(k.ctx, app.Actor{ID: "dir", Roles: []string{"director"}}, k.work(c.ID, "d")[0].ID)
	k.ok(err)
	if len(x.Forms) != 1 || x.Forms[0].Name != "Report" || x.Forms[0].SentAt == nil || x.Forms[0].Own["r_rounds"].([]any)[0].(map[string]any)["spent"] != 12.0 {
		t.Fatalf("the rounds above the answer: %s", js(x))
	}
}
