package app_test

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A case can be opened with values, and somebody who manages it can put them
// right. "soon" is no day there either: the case stood with it until a step
// asked for it, or a report did.
func TestOtherWaysIntoACaseHoldToTheKinds(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "boss": {app.RoleSupervisor}})
	k.form("f", `[{"key":"day","label":"Day","type":"date"},{"key":"sum","label":"Sum","type":"money"},{"key":"fine","label":"Fine","type":"checkbox"},
	 {"key":"kind","label":"Kind","type":"select","options":[{"value":"a","label":"A"},{"value":"b","label":"B"}],"other":false}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`), &store.CaseModel{Data: []store.DataField{
		{Key: "day", Label: "Day", Type: "date"}, {Key: "sum", Label: "Sum", Type: "money"}, {Key: "fine", Label: "Fine", Type: "boolean"},
		{Key: "kind", Label: "Kind", Type: "enum", Options: []store.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}},
		{Key: "rows", Label: "Rows", Type: "list", Columns: []store.DataField{{Key: "n", Label: "N", Type: "number"}}},
		{Key: "tags", Label: "Tags", Type: "list"}, {Key: "note", Label: "Note", Type: "text"}}})
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	for _, x := range []struct {
		vars obj
		want string
	}{
		{obj{"day": "soon"}, "Day: "}, {obj{"day": "2570-01-31"}, "Day: "}, {obj{"sum": "a lot"}, "Sum: "}, {obj{"fine": "perhaps"}, "Fine: "},
		{obj{"kind": "z"}, "Kind: "}, {obj{"rows": "none"}, "Rows: "}, {obj{"rows": []any{obj{"n": "x"}}}, "Rows: row 1, N"},
	} {
		if _, err := k.s.StartCase(k.ctx, annClerk, app.StartInput{ProcessKey: "p", Title: "T", Vars: x.vars}); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("opened with %s: %v", js(x.vars), err)
		}
	}
	c := k.start(annClerk, "p", obj{"day": "2027-01-31", "sum": "1,200.50", "fine": true, "kind": "b", "rows": []any{obj{"n": 3.0}}, "tags": "one", "note": "n", "unknown": "u"})
	if v := k.vars(c.ID); v["day"] != "2027-01-31" || v["sum"] != 1200.5 || js(v["tags"]) != `["one"]` || v["unknown"] != "u" {
		t.Errorf("kept %s", js(v))
	}
	if _, err := k.s.SetVars(k.ctx, boss, c.ID, obj{"day": "soon"}, "by hand"); err == nil || !strings.Contains(err.Error(), "Day: ") {
		t.Error("put right with something that is no day:", err)
	}
	second(k.s.SetVars(k.ctx, boss, c.ID, obj{"day": "2027-02-01", "fine": nil}, "by hand"))
	if v := k.vars(c.ID); v["day"] != "2027-02-01" || v["fine"] != nil {
		t.Errorf("put right: %s", js(v))
	}
}
