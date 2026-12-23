package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const payFlow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/>
<userTask id="ask" name="Request" cm:role="clerk" cm:form="grant"/><userTask id="look" name="Check" cm:role="officer" cm:sendBack="ask"/><exclusiveGateway id="g" default="n"/><endEvent id="ok"/><endEvent id="no"/>
<sequenceFlow id="1" sourceRef="s" targetRef="ask"/><sequenceFlow id="2" sourceRef="ask" targetRef="look"/><sequenceFlow id="3" sourceRef="look" targetRef="g"/>
<sequenceFlow id="y" sourceRef="g" targetRef="ok"><conditionExpression>${look_approved == true}</conditionExpression></sequenceFlow><sequenceFlow id="n" sourceRef="g" targetRef="no"/></process></definitions>`

func (k *kit) told(user, kind string) (out []*store.Notification) {
	k.t.Helper()
	ns, err := k.s.S.ListNotifications(k.ctx, user, 100)
	k.ok(err)
	for _, n := range ns {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func th(x string) store.Text { return store.Text{Th: x} }

func payModel(ns ...store.Notice) *app.CaseModel {
	return &app.CaseModel{Stages: []store.Stage{{Key: "do", Name: "Doing", Kind: "primary", Steps: []string{"ask", "look"}}, {Key: "yes", Name: "Granted", Kind: "resolution", Steps: []string{"ok"}}, {Key: "nay", Name: "Refused", Kind: "resolution", Steps: []string{"no"}}},
		Data: []store.DataField{{Key: "title", Label: "Title", Type: "text"}, {Key: "total", Label: "Total", Type: "money"}, {Key: "card", Label: "Card", Type: "text", Mask: true, UnmaskFor: []string{"clerk"}},
			{Key: "inside", Label: "Inside", Type: "text", HiddenFor: []string{"officer"}}, {Key: "helper", Label: "Helper", Type: "user"}, {Key: "ill", Label: "Illness", Type: "text", Personal: "sensitive"}, {Key: "items", Label: "Items", Type: "list"}}, Notices: ns}
}

func TestNotices(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}, "helper": {"officer"}, "boss": {"chief"}, "far": {"officer"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"},{"key":"total","label":"Total","type":"money"},{"key":"card","label":"Card","type":"text"},{"key":"inside","label":"Inside","type":"text"},{"key":"helper","label":"Helper","type":"user"},{"key":"ill","label":"Ill","type":"text"}]`)
	for _, id := range []string{"c1", "helper"} {
		u, err := k.s.S.GetUser(k.ctx, id)
		k.ok(err)
		u.Email = id + "@example.test"
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	m := payModel(
		store.Notice{Key: "sent", When: "done", Step: "ask", To: []store.NoticeTo{{Kind: "field", Value: "helper"}, {Kind: "role", Value: "chief"}}, Mail: true,
			Subject: store.Text{Th: "ขอ {{title}}", En: "Asked for {{title}}"}, Body: th("{{total}} {{card}} [{{inside}}] [{{ill}}] {{case.number}}")},
		store.Notice{Key: "good", When: "yes", Step: "look", To: []store.NoticeTo{{Kind: "step", Value: "ask"}}, Subject: th("yes {{card}}")},
		store.Notice{Key: "bad", When: "no", Step: "look", To: []store.NoticeTo{{Kind: "requester"}}, Subject: th("no")},
		store.Notice{Key: "again", When: "back", Step: "look", To: []store.NoticeTo{{Kind: "requester"}}, Subject: th("back from {{case.step}}")},
		store.Notice{Key: "end", When: "stage", Stage: "yes", To: []store.NoticeTo{{Kind: "role", Value: "chief"}}, Subject: th("now {{case.stage}}")})
	v := k.publish("pay", payFlow, m)
	k.closed("pay", "clerk", "officer")
	c := k.start(clerk, "pay", nil).ID
	k.must(clerk, c, "ask", map[string]any{"title": "Desk {{total}}", "total": 1234.5, "card": "1234567890", "inside": "INNER", "ill": "ILLNESS", "helper": "helper"})
	got := k.told("helper", "notice")
	if len(got) != 1 || got[0].Title != "ขอ Desk {{total}}" || got[0].TitleEn != "Asked for Desk {{total}}" || !strings.Contains(got[0].Body, "1,234.50") ||
		strings.Contains(got[0].Body, "INNER") || strings.Contains(got[0].Body, "ILLNESS") || strings.Contains(got[0].Body, "123456") || !strings.Contains(got[0].Body, "7890") {
		t.Fatalf("%+v", got)
	}
	if len(k.told("boss", "notice")) != 0 {
		t.Fatal("somebody was told of a case they cannot open")
	}
	mails := func(to string) (n int) {
		ms, err := k.s.S.ListOutbox(k.ctx, "email", "", 100)
		k.ok(err)
		for _, x := range ms {
			if x.To == to && strings.Contains(x.Body, "/cases/"+c) {
				n++
			}
		}
		return n
	}
	if mails("helper@example.test") != 1 {
		t.Fatal("no e-mail")
	}
	_, err := k.s.SendBack(k.ctx, officer, k.one(c, "look").ID, "ask", "wrong")
	k.ok(err)
	if x := k.told("c1", "notice"); len(x) != 1 || x[0].Title != "back from Check" {
		t.Fatalf("%+v", x)
	}
	k.must(clerk, c, "ask", nil)
	k.closed("pay", "chief")
	k.must(officer, c, "look", map[string]any{"look_approved": true})
	if x := k.told("c1", "notice"); len(x) != 2 || x[0].Title != "yes 1234567890" && x[1].Title != "yes 1234567890" { // unmasked: their own role may see it
		t.Fatalf("%+v", x)
	}
	if x := k.told("boss", "notice"); len(x) != 1 || x[0].Title != "now Granted" {
		t.Fatalf("%+v", x)
	}
	// by default who asked hears of the end, with the way it ended
	if x := k.told("c1", "result"); len(x) != 1 || !strings.Contains(x[0].Title, "Granted") {
		t.Fatalf("%+v", x)
	}
	if mails("c1@example.test") != 1 { // the result; the messages without e-mail stayed inside
		t.Fatal(mails("c1@example.test"))
	}

	// trying it out: who, and in the words the builder may see themselves
	boss := app.Actor{ID: "d", Roles: []string{app.RoleDesigner, "officer"}}
	p, err := k.s.PreviewNotice(k.ctx, boss, v.ID, m.Notices[0], c)
	k.ok(err)
	if len(p.People) != 2 || p.People[0].Name == "" || p.People[0].Skip != "" || strings.Contains(p.Body.Th, "INNER") || strings.Contains(p.Body.Th, "123456") {
		t.Fatalf("%+v", p)
	}
	p, err = k.s.PreviewNotice(k.ctx, boss, v.ID, m.Notices[0], "")
	if err != nil || len(p.People) != 1 || len(p.Open) != 1 || p.Open[0] != "field" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err = k.s.PreviewNotice(k.ctx, clerk, v.ID, m.Notices[0], c); err == nil {
		t.Fatal("anybody may try messages")
	}
	if _, err = k.s.PreviewNotice(k.ctx, app.Actor{ID: "d2", Roles: []string{app.RoleDesigner}}, v.ID, m.Notices[0], c); err == nil {
		t.Fatal("a builder read a case they may not open")
	}

	// what cannot work is refused when it is saved
	d := k.draft("pay2", payFlow, payModel())
	for i, n := range []store.Notice{
		{Key: "a", When: "done", Step: "gone", To: []store.NoticeTo{{Kind: "requester"}}, Subject: th("x")},
		{Key: "a", When: "yes", Step: "ask", To: []store.NoticeTo{{Kind: "requester"}}, Subject: th("x")},
		{Key: "a", When: "stage", Stage: "gone", To: []store.NoticeTo{{Kind: "requester"}}, Subject: th("x")},
		{Key: "a", When: "closed", Subject: th("x")},
		{Key: "a", When: "closed", To: []store.NoticeTo{{Kind: "field", Value: "title"}}, Subject: th("x")},
		{Key: "a", When: "closed", To: []store.NoticeTo{{Kind: "requester"}}, Subject: th("{{what}}")},
		{Key: "a", When: "closed", To: []store.NoticeTo{{Kind: "requester"}}}} {
		if _, err := k.s.PutModel(k.ctx, designer, d.ID, payModel(n)); err == nil {
			t.Error("accepted", i)
		}
	}
}

func TestResultStaysQuiet(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	for i, m := range []*app.CaseModel{payModel(store.Notice{Key: "own", When: "closed", To: []store.NoticeTo{{Kind: "requester"}}, Subject: th("own words")}), payModel()} {
		m.QuietResult = i == 1
		key := []string{"a1", "b1"}[i]
		k.publish(key, payFlow, m)
		c := k.start(clerk, key, nil).ID
		k.must(clerk, c, "ask", nil)
		k.must(officer, c, "look", map[string]any{"look_approved": false})
	}
	if len(k.told("c1", "result")) != 0 || len(k.told("c1", "notice")) != 1 {
		t.Fatal(k.told("c1", "result"), k.told("c1", "notice"))
	}
}

func TestReminders(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}, "boss": {"chief"}})
	now := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	k.s.Now = func() time.Time { return now }
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	v := k.publish("pay", payFlow, payModel(), store.Binding{NodeID: "ask", Role: "clerk", FormKey: "grant"}, store.Binding{NodeID: "look", Role: "officer", SLA: "P10D", Escalate: []store.Escalation{
		{At: "deadline", Do: "notify", Target: "assignee", Wait: "P3D", Before: true},
		{At: "deadline", Do: "urgency", Amount: 15, Wait: "P1D", Before: true},
		{At: "deadline", Do: "notify", Target: "requester", Wait: "P30D", Before: true}, // before the work was there: never
		{At: "deadline", Do: "notify", Target: "role:chief", Wait: "P1D", Every: "P2D", Times: 3}}})
	c := k.start(clerk, "pay", nil).ID
	k.must(clerk, c, "ask", nil)
	day := func(d int) {
		t.Helper()
		now = time.Date(2026, 5, 4+d, 9, 0, 1, 0, time.UTC)
		for range 2 { // a second run of the same moment does nothing
			_, err := k.s.RunSLA(k.ctx)
			k.ok(err)
		}
	}
	count := func(o, b int) {
		t.Helper()
		if x, y := len(k.told("officer1", "escalated")), len(k.told("boss", "escalated")); x != o || y != b {
			t.Fatal(x, y, k.one(c, "look").RemindAt)
		}
	}
	day(6)
	count(0, 0)
	day(7)
	count(1, 0)
	if x := k.told("officer1", "escalated")[0]; !strings.Contains(x.Title, "14 พฤษภาคม 2569") || !strings.Contains(x.TitleEn, "due soon") {
		t.Fatal(x)
	}
	was := k.one(c, "look").Urgency
	day(9)
	if k.one(c, "look").Urgency != was+15 {
		t.Fatal(k.one(c, "look").Urgency)
	}
	day(10) // the usual message of the deadline still comes
	count(2, 0)
	day(11)
	count(2, 1)
	day(18) // two missed, the last of them is said
	count(2, 2)
	day(40)
	if n := len(k.told("boss", "escalated")); n > 3 {
		t.Fatal(n)
	}
	if len(k.told("c1", "escalated")) != 0 {
		t.Fatal("a reminder from before the work")
	}
	k.must(officer, c, "look", map[string]any{"look_approved": true})
	day(60)
	for i, e := range []store.Escalation{{At: "deadline", Do: "notify", Wait: "soon"}, {At: "never", Do: "notify", Wait: "P1D"}, {At: "deadline", Do: "notify", Every: "PT1M"}, {At: "deadline", Do: "reassign", Wait: "P1D"},
		{At: "deadline", Do: "urgency", Wait: "P1D"}, {At: "deadline", Do: "reassign", Target: "boss", Wait: "P1D", Every: "P1D"}} {
		if err := k.s.PutBindings(k.ctx, designer, v.ID, []store.Binding{{NodeID: "look", Role: "officer", Escalate: []store.Escalation{e}}}); err == nil {
			t.Error("accepted", i)
		}
	}
}
