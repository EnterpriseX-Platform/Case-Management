package app_test

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// A value a person is only shown does not stop them, however it came to be:
// cases from before tables were checked hold text in number columns.
func TestShownValuesDoNotStopTheStep(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "fin": {"finance"}})
	k.form("ask", `[{"key":"items","label":"Items","type":"table","columns":[{"key":"name","label":"Name","type":"text"},{"key":"qty","label":"Qty","type":"text"}]},
	 {"key":"more","label":"More","type":"table","columns":[{"key":"qty","label":"Qty","type":"text"}]}]`)
	k.form("check", `[{"key":"items","label":"Items","type":"table","readOnly":true,"columns":[{"key":"name","label":"Name","type":"text","required":true},{"key":"qty","label":"Qty","type":"number"}]},
	 {"key":"more","label":"More","type":"table","columns":[{"key":"qty","label":"Qty","type":"number","readOnly":true},{"key":"seen","label":"Seen","type":"number"}]}]`)
	k.publish("old", flow(`<userTask id="ask" cm:role="clerk" cm:form="ask"/>`, `<userTask id="check" cm:role="finance" cm:form="check"/>`), nil)
	ann, fin := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "fin", Roles: []string{"finance"}}
	c := k.start(ann, "old", nil)
	row := map[string]any{"qty": "10 boxes"}
	k.ok(k.do(ann, c.ID, "ask", map[string]any{"items": []any{row}, "more": []any{row}}))
	if err := k.do(fin, c.ID, "check", map[string]any{"more": []any{map[string]any{"qty": "10 boxes", "seen": "x"}}}); err == nil || !strings.Contains(err.Error(), "Seen") || strings.Contains(err.Error(), "Qty") {
		t.Fatalf("only what the person fills in is checked: %v", err)
	}
	k.ok(k.do(fin, c.ID, "check", map[string]any{"more": []any{map[string]any{"qty": "10 boxes", "seen": 1.0}}}))
	if got := js(k.vars(c.ID)["items"]); got != `[{"qty":"10 boxes"}]` {
		t.Fatalf("items %s", got)
	}
}
