package app_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const costForm = `[{"key":"items","label":"Costs","type":"table","groupBy":"kind","rowNo":true,"columns":[
	{"key":"name","label":"Item","type":"text","required":true},{"key":"kind","label":"Kind","type":"select","options":[{"value":"a","label":"A"},{"value":"b","label":"B"}]},
	{"key":"price","label":"Price","type":"money","total":true},{"key":"code","label":"Code","type":"text","readOnly":true}],
	"start":[{"id":"r1","cells":{"name":"Travel","kind":"a","code":"T-1"},"keep":true,"lock":["name","kind"]},{"id":"r2","cells":{"name":"Food","price":10}}]},
	{"key":"onlyA","label":"A","type":"number","calc":"sum(filter(items ?? [], string(.kind ?? \"\") == \"a\"), (.price ?? 0))"}]`

func formOf(t *testing.T, key, fields string) store.Form {
	t.Helper()
	var fs []any
	if err := json.Unmarshal([]byte(fields), &fs); err != nil {
		t.Fatal(fields, err)
	}
	return store.Form{Key: key, Name: key, Schema: map[string]any{"fields": fs}}
}

func TestStartingRows(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("costs", costForm)
	k.publish("costs", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="costs"/>`), nil)
	send := func(rows ...any) (map[string]any, error) {
		c := k.start(annClerk, "costs", nil)
		data := map[string]any{}
		if rows != nil {
			data["items"] = rows
		}
		err := k.do(annClerk, c.ID, "t", data)
		return k.vars(c.ID), err
	}
	type m = map[string]any
	// nothing sent: the rows of the form
	v, err := send()
	k.ok(err)
	if rows := v["items"].([]any); len(rows) != 2 || rows[0].(m)["code"] != "T-1" || rows[1].(m)["price"] != 10.0 {
		t.Fatal(rows)
	}
	// a cell that may not change, a code nobody types, an order of one's own, a second row with the same mark
	v, err = send(m{"name": "New", "price": 5.0, "code": "made up"}, m{"_s": "r1", "name": "Bribe", "kind": "b", "price": 100.0, "code": "x"}, m{"_s": "r1", "name": "Copy", "kind": "b", "price": 1.0})
	k.ok(err)
	rows := v["items"].([]any)
	r0, r1, r2 := rows[0].(m), rows[1].(m), rows[2].(m)
	if r0["code"] != nil || r1["name"] != "Travel" || r1["kind"] != "a" || r1["code"] != "T-1" || r1["price"] != 100.0 || r2["name"] != "Copy" || r2["_s"] != nil || r2["code"] != nil {
		t.Fatal(rows)
	}
	if v["onlyA"] != 100.0 {
		t.Fatal("the total of only some rows", v["onlyA"])
	}
	// the row that has to stay
	if _, err := send(m{"name": "New"}); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "Travel") {
		t.Fatal(err)
	}
	if _, err := send([]any{}...); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("an empty table went through", err)
	}
	k.form("two", costForm)
	k.publish("two", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="two"/>`, `<userTask id="u" cm:assignee="${initiator}" cm:form="two"/>`), nil)
	c := k.start(annClerk, "two", nil)
	k.ok(k.do(annClerk, c.ID, "t", m{"items": []any{m{"_s": "r1", "price": 1.0}}}))
	if err := k.do(annClerk, c.ID, "u", m{"items": []any{}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("the row was taken out in a later step", err)
	}
	k.ok(k.do(annClerk, c.ID, "u", m{"items": []any{m{"_s": "r1", "name": "x", "price": 2.0}}}))
	if r := k.vars(c.ID)["items"].([]any)[0].(m); r["name"] != "Travel" || r["price"] != 2.0 {
		t.Fatal(r)
	}
	// what a form cannot ask for
	for _, bad := range []string{`"groupBy":"price"`, `"start":[{"id":"a","cells":{"zz":1}}]`, `"start":[{"id":"a"},{"id":"a"}]`, `"start":[{"id":"a","cells":{"price":"x"}}]`, `"start":[{"id":"a","lock":["zz"]}]`} {
		if _, err := k.s.PutForm(k.ctx, designer, formOf(t, "bad", `[{"key":"t","label":"T","type":"table","columns":[{"key":"price","label":"P","type":"number"}],`+bad+`}]`)); !errors.Is(err, app.ErrInvalid) {
			t.Fatal(bad, err)
		}
	}
}

// Rows of a table that takes no more rows are those of the form.
func TestFixedStartingRows(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", strings.Replace(costForm, `"rowNo":true`, `"fixedRows":true`, 1))
	k.publish("f", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="f"/>`), nil)
	c := k.start(annClerk, "f", nil)
	if err := k.do(annClerk, c.ID, "t", map[string]any{"items": []any{map[string]any{"name": "x"}}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"items": []any{map[string]any{"name": "x", "price": 1.0}, map[string]any{"name": "Lunch"}}}))
	rows := k.vars(c.ID)["items"].([]any)
	if a, b := rows[0].(map[string]any), rows[1].(map[string]any); a["name"] != "Travel" || a["price"] != 1.0 || a["code"] != "T-1" || b["name"] != "Lunch" {
		t.Fatal(rows)
	}
}
