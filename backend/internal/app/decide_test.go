package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestDecideMany(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "boss": {"officer"}, "other": {"officer"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	k.form("opinion", `[{"key":"opinion","label":"Opinion","type":"text","required":true}]`)
	k.publish("easy", payFlow, payModel(), store.Binding{NodeID: "ask", UI: "form", FormKey: "grant"}, store.Binding{NodeID: "look", UI: "none", Bulk: true})
	k.publish("strict", payFlow, payModel(), store.Binding{NodeID: "ask", UI: "form", FormKey: "grant"}, store.Binding{NodeID: "look", UI: "none"})
	k.publish("asks", payFlow, payModel(), store.Binding{NodeID: "ask", UI: "form", FormKey: "grant"}, store.Binding{NodeID: "look", UI: "form", FormKey: "opinion", Bulk: true})
	k.publish("proof", payFlow, payModel(), store.Binding{NodeID: "ask", UI: "form", FormKey: "grant"}, store.Binding{NodeID: "look", UI: "none", Bulk: true, Confirm: true})
	boss := app.Actor{ID: "boss", Roles: []string{"officer"}}
	at := func(process string) *store.Work {
		c := k.start(clerk, process, nil)
		k.must(clerk, c.ID, "ask", map[string]any{"title": "x"})
		return k.one(c.ID, "look")
	}
	a, b, strict, asks := at("easy"), at("easy"), at("strict"), at("asks")

	ws, err := k.s.Inbox(k.ctx, boss, false)
	k.ok(err)
	ticks := 0
	for _, r := range k.s.WithCaseData(k.ctx, boss, ws, nil) {
		if r["many"] == true && r["back"] == true {
			ticks++
		}
	}
	if ticks != 3 {
		t.Fatalf("%d of %d can be ticked", ticks, len(ws))
	}

	res, err := k.s.Decide(k.ctx, boss, app.DecideIn{IDs: []string{a.ID, strict.ID, asks.ID, "nothing", a.ID}, Reason: "as discussed"})
	k.ok(err)
	if len(res) != 4 || res[0].Error != "" || res[0].Case == "" || res[1].Error == "" || res[2].Error == "" || res[3].Error == "" {
		t.Fatalf("%+v", res)
	}
	if v := k.vars(a.CaseID); v["look_approved"] != true {
		t.Fatal(v)
	}
	for _, w := range []*store.Work{strict, asks} {
		if k.one(w.CaseID, "look").Status == store.WorkDone {
			t.Fatal("decided although it needs to be opened")
		}
	}
	trail, _ := k.s.S.ListAudit(k.ctx, a.CaseID, 50)
	said := false
	for _, x := range trail {
		said = said || x.Action == "work.complete" && x.Data["remark"] == "as discussed" && x.Actor == "boss"
	}
	if !said {
		t.Fatal("the reason is not in the trail")
	}

	// a reason is needed to send back; somebody without the role reaches nothing
	if _, err := k.s.Decide(k.ctx, boss, app.DecideIn{IDs: []string{b.ID}, Back: true}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	k.closed("easy", "clerk", "officer")
	res, err = k.s.Decide(k.ctx, app.Actor{ID: "x", Roles: []string{"guest"}}, app.DecideIn{IDs: []string{b.ID}})
	if err != nil || res[0].Error == "" || res[0].Case != "" {
		t.Fatalf("%+v %v", res, err)
	}
	res, err = k.s.Decide(k.ctx, boss, app.DecideIn{IDs: []string{b.ID}, Back: true, Reason: "add the price"})
	if err != nil || res[0].Error != "" || res[0].To != "Request" {
		t.Fatalf("%+v %v", res, err)
	}
	if w := k.one(b.CaseID, "ask"); w.Note != "add the price" {
		t.Fatalf("%+v", w)
	}

	// one proof counts for exactly this set and this decision
	u, _ := k.s.S.GetUser(k.ctx, "boss")
	u.Email = "boss@example.test"
	k.ok(k.s.S.PutUser(k.ctx, u))
	k.ok(k.s.SetUserPassword(k.ctx, sysAdmin, "boss", "First-pass-1", false))
	p1, p2, free := at("proof"), at("proof"), at("easy")
	ids := []string{free.ID, p1.ID, p2.ID}
	var need *app.ConfirmNeeded
	if _, err := k.s.Decide(k.ctx, boss, app.DecideIn{IDs: ids}); !errors.As(err, &need) {
		t.Fatal(err)
	}
	if k.one(free.CaseID, "look").Status == store.WorkDone {
		t.Fatal("something was sent before the proof")
	}
	tk, err := k.s.Confirm(k.ctx, boss, need.Work, "First-pass-1", "", app.ClientInfo{})
	k.ok(err)
	with := app.WithConfirm(k.ctx, tk)
	if _, err := k.s.Decide(with, boss, app.DecideIn{IDs: ids[:2]}); !errors.As(err, &need) {
		t.Fatal("the proof counts for another set", err)
	}
	if _, err := k.s.Complete(with, boss, p1.ID, map[string]any{"look_approved": true}); !errors.As(err, &need) {
		t.Fatal("the proof counts for one item by itself", err)
	}
	res, err = k.s.Decide(with, boss, app.DecideIn{IDs: ids})
	k.ok(err)
	for _, x := range res {
		if x.Error != "" {
			t.Fatalf("%+v", res)
		}
	}
}
