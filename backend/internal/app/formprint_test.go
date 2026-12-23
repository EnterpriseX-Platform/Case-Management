package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestFormPaper(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"clerk"}})
	put := func(key string, sign []any, fs string) error {
		f := formOf(t, key, fs)
		f.Schema["sign"] = sign
		_, err := k.s.PutForm(k.ctx, designer, f)
		return err
	}
	line := func(label, field string) any { return map[string]any{"label": label, "field": field} }
	k.ok(put("ask", []any{line("Requester", "who")}, `[{"key":"who","label":"Who","type":"text"},{"key":"pay","label":"Pay","type":"money","hiddenFor":["clerk"]}]`))
	k.form("check", `[{"key":"note","label":"Note","type":"text"}]`)
	if err := put("bad", []any{line("X", "nowhere")}, `[]`); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	if err := put("bad", []any{"x"}, `[]`); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	k.publish("ask", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="ask"/>`, `<userTask id="u" cm:assignee="${initiator}" cm:form="check"/>`), nil)
	c := k.start(annClerk, "ask", nil)
	p, err := k.s.CasePrint(k.ctx, annClerk, c.ID)
	k.ok(err)
	if len(p.Forms) != 1 || p.Forms[0].SentAt != nil {
		t.Fatalf("%+v", p)
	}
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"who": "Ann"}))
	full, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	full.Instance.Vars["pay"] = 5.0
	k.ok(k.s.S.PutCase(k.ctx, full))
	p, err = k.s.CasePrint(k.ctx, annClerk, c.ID)
	k.ok(err)
	if len(p.Forms) != 2 || p.Forms[0].SentAt == nil || p.Forms[0].SentBy != "ann" || p.Forms[1].SentAt != nil || p.Vars["who"] != "Ann" {
		t.Fatalf("%+v", p)
	}
	if n := len(p.Forms[0].Schema["fields"].([]any)); n != 1 || p.Vars["pay"] != nil || p.Forms[0].Schema["sign"] == nil {
		t.Fatal("a hidden field is on the paper", n, p.Vars)
	}
	_, err = k.s.SaveAccessPolicy(k.ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:ask", Level: "work"}}})
	k.ok(err)
	if _, err := k.s.CasePrint(k.ctx, app.Actor{ID: "eve", Roles: []string{"reader"}}, c.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("somebody who may not see the case prints it", err)
	}
	as, err := k.s.S.ListAudit(k.ctx, c.ID, 100)
	k.ok(err)
	n := 0
	for _, a := range as {
		if a.Action == "case.print" {
			n++
		}
	}
	if n != 2 {
		t.Fatal("prints are not recorded", n)
	}
}
