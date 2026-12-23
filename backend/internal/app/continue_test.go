package app_test

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestContinueAnEarlierCase(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	s, ctx := w.s, w.ctx
	field := func(key, typ string, more map[string]any) map[string]any {
		m := map[string]any{"key": key, "label": key, "type": typ}
		for k, v := range more {
			m[k] = v
		}
		return m
	}
	form := func(key string, fs ...any) {
		if _, err := s.PutForm(ctx, designer, store.Form{Key: key, Name: key, Schema: map[string]any{"fields": fs}}); err != nil {
			t.Fatal(err)
		}
	}
	form("plan-form", field("project", "text", nil), field("budget", "number", nil), field("secret", "text", nil), field("paper", "text", nil),
		field("remark", "text", map[string]any{"readOnly": true}))
	form("plan-check", field("approved", "checkbox", nil), field("remark", "text", nil))
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "plan", Name: "Plan"}); err != nil {
		t.Fatal(err)
	}
	flow := strings.Replace(askFlow, `cm:assignee="${initiator}"`, `cm:assignee="${initiator}" cm:form="plan-form"`, 1)
	flow = strings.Replace(flow, `cm:role="clerk"`, `cm:role="clerk" cm:form="plan-check"`, 1)
	v, _, err := s.CreateDraft(ctx, designer, "plan", flow, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutModel(ctx, designer, v.ID, &store.CaseModel{Data: []store.DataField{{Key: "secret", Label: "Secret", Type: "text", HiddenFor: []string{"asker"}}}}); err != nil {
		t.Fatal(err)
	}
	who := func(id, org string) app.Actor {
		s.S.PutUser(ctx, &store.UserProfile{ID: id, Roles: []string{"asker"}, Active: true, Organization: org})
		return app.Actor{ID: id, Roles: []string{"asker"}}
	}
	a, b := who("a", "X"), who("b", "Y")
	if _, err := s.SaveAccessPolicy(ctx, sysAdmin, &store.AccessPolicy{Role: "asker", Entries: []store.AccessEntry{{Target: "case:plan", Level: "work", OwnOrganization: true, AllActions: true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveContinue(ctx, a, v.ID, &store.Continue{}); err == nil {
		t.Fatal("anybody set it")
	}
	if _, err := s.SaveContinue(ctx, designer, v.ID, &store.Continue{From: []string{"nothing"}}); err == nil {
		t.Fatal("a case type that does not exist")
	}
	if _, err := s.SaveContinue(ctx, designer, v.ID, &store.Continue{Skip: []string{"paper"}, Columns: []string{"budget"}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	if _, err := s.SaveContinue(ctx, designer, v.ID, nil); err == nil {
		t.Fatal("a published version was changed")
	}

	first, err := s.StartCase(ctx, a, app.StartInput{ProcessKey: "plan", Title: "Data centre"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, a, inbox(t, s, ctx, a, first.ID)[0].ID, map[string]any{"project": "Data centre", "budget": 100.0, "paper": "P-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartCase(ctx, a, app.StartInput{ProcessKey: "plan", Continues: first.ID}); err == nil {
		t.Fatal("a case that still runs was continued")
	}
	clerk := app.Actor{ID: "clerk", Roles: []string{"clerk", "cm:supervisor"}}
	if _, err := s.Complete(ctx, clerk, inbox(t, s, ctx, clerk, first.ID)[0].ID, map[string]any{"approved": true, "remark": "fine"}); err != nil {
		t.Fatal(err)
	}
	// as if it had been kept from the person who opened it
	old, _ := s.S.GetCase(ctx, first.ID)
	old.Instance.Vars["secret"] = "S"
	if err := s.S.PutCase(ctx, old); err != nil {
		t.Fatal(err)
	}

	l, err := s.Continuable(ctx, a, "plan", 0, nil)
	if err != nil || !l.On || len(l.Cases) != 1 || l.Cases[0].ID != first.ID || l.Cases[0].Used {
		t.Fatalf("%+v %v", l, err)
	}
	if l, _ := s.Continuable(ctx, b, "plan", 0, nil); len(l.Cases) != 0 {
		t.Fatal("offered to another organisation", l)
	}
	if _, err := s.StartCase(ctx, b, app.StartInput{ProcessKey: "plan", Continues: first.ID}); err == nil {
		t.Fatal("continued by somebody who may not open it")
	}
	*w.now = w.now.AddDate(1, 0, 0)
	next, err := s.StartCase(ctx, a, app.StartInput{ProcessKey: "plan", Continues: first.ID})
	if err != nil {
		t.Fatal(err)
	}
	vars := next.Instance.Vars
	if vars["project"] != "Data centre" || vars["budget"] != 100.0 || next.Title != "Data centre" || next.Continues != first.ID {
		t.Fatalf("not copied: %v", vars)
	}
	for _, k := range []string{"paper", "approved", "remark", "secret"} {
		if x, ok := vars[k]; ok {
			t.Fatalf("%s was copied: %v", k, x)
		}
	}
	if l, _ := s.Continuable(ctx, a, "plan", 0, nil); len(l.Cases) != 1 || !l.Cases[0].Used {
		t.Fatalf("%+v", l)
	}
	for _, id := range []string{first.ID, next.ID} {
		ch, err := s.CaseChain(ctx, a, id)
		if err != nil || len(ch.Columns) != 1 || len(ch.Cases) != 2 || ch.Cases[0].ID != first.ID || ch.Cases[1].From != first.Number || ch.Cases[0].Values["budget"] != 100.0 {
			t.Fatalf("%+v %v", ch, err)
		}
	}
	if _, err := s.CaseChain(ctx, b, first.ID); err == nil {
		t.Fatal("the chain of a case that is not theirs")
	}
	// a case of the chain that belongs to others now
	old, _ = s.S.GetCase(ctx, first.ID)
	old.Organization = "Y"
	old.CreatedBy = "b"
	if err := s.S.PutCase(ctx, old); err != nil {
		t.Fatal(err)
	}
	ch, err := s.CaseChain(ctx, who("c", "X"), next.ID)
	if err != nil || len(ch.Cases) != 2 || ch.Cases[0].ID != "" || ch.Cases[0].Title != "" || ch.Cases[0].Values != nil || ch.Cases[0].Number != first.Number {
		t.Fatalf("%+v %v", ch, err)
	}
}
