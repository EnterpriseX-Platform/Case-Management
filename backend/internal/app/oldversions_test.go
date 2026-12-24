package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A version published before the questions of the forms became case data says
// only what somebody defined by hand. Reading it, the questions are there.
func TestOldVersionsOfferTheQuestionsOfTheirForms(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "off": {"officer"}})
	k.form("old", `[{"key":"sum","label":"Sum on the form","type":"number"},{"key":"road","label":"Road","type":"select","options":[{"value":"a","label":"Long Road"},{"value":"b","label":"Short Road"}]},
	 {"key":"secret","label":"Secret","type":"text","hiddenFor":["clerk"]},{"key":"proof","label":"Proof","type":"file"},
	 {"key":"items","label":"Items","type":"table","columns":[{"key":"what","label":"What","type":"text"}]}]`)
	v := k.draft("old", flow(`<userTask id="t" name="Ask" cm:assignee="${initiator}" cm:form="old"/>`, `<userTask id="z" name="Close" cm:role="officer"/>`),
		&store.CaseModel{Data: []store.DataField{{Key: "sum", Label: "Amount", Type: "money"}},
			Letters: []store.Letter{{Key: "l", Name: "L", Body: "{{road}} {{sum}}"}}})
	publish(t, k.s, k.ctx, v.ID)
	v, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	m := *v.Model
	m.Data = []store.DataField{{Key: "sum", Label: "Amount", Type: "money"}} // as they were published then
	v.Model = &m
	k.ok(k.s.S.PutVersion(k.ctx, v))
	c := k.start(fundAnn, "old", nil)
	k.ok(k.do(fundAnn, c.ID, "t", map[string]any{"sum": 5.25, "road": "a", "items": []any{map[string]any{"what": "Pens"}}}))
	stored := func() string { v, err := k.s.S.GetVersion(k.ctx, v.ID); k.ok(err); return js(v) }
	before := stored()

	keys := func(fs []store.DataField) string {
		var out []string
		for _, f := range fs {
			out = append(out, f.Key+":"+f.Label+":"+f.Type)
		}
		return strings.Join(out, " ")
	}
	for range 2 { // worked out, then remembered
		if got := keys(k.s.CaseFields(k.ctx, v)); got != "sum:Amount:money road:Road:enum secret:Secret:text proof:Proof:file items:Items:list" {
			t.Fatal(got)
		}
	}
	// lists offer them to who may see them, and name them
	for who, sees := range map[string]bool{"clerk": false, "officer": true} {
		k.ok(func() error {
			_, err := k.s.SaveAccessPolicy(k.ctx, sysAdmin, &store.AccessPolicy{Role: who, Entries: []store.AccessEntry{{Target: "case:old", Level: "view"}}})
			return err
		}())
		ds, err := k.s.ListFields(k.ctx, app.Actor{ID: "x" + who, Roles: []string{who}})
		k.ok(err)
		if len(ds) != 1 || !strings.Contains(keys(ds[0].Fields), "sum:Amount:money road:Road:enum") || strings.Contains(keys(ds[0].Fields), "secret") != sees {
			t.Fatalf("%s: %s", who, js(ds))
		}
	}
	l, err := k.s.CaseTable(k.ctx, sysAdmin, app.ListAsk{WorkView: store.WorkView{Columns: store.Cols("number", "data.sum", "data.road")}})
	k.ok(err)
	if i := slices.IndexFunc(l.Columns, func(c app.CaseColumn) bool { return c.Key == "data.road" }); i < 0 || l.Columns[i].Label != "Road" || !strings.Contains(js(l.Rows), "Long Road") {
		t.Fatalf("the list: %s", js(l))
	}
	// documents know the question for a file, a letter the word of a choice
	ts, err := k.s.DocTypes(k.ctx, sysAdmin)
	k.ok(err)
	if len(ts) != 1 || keys(ts[0].Files) != "proof:Proof:file" {
		t.Fatal(js(ts))
	}
	x, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "l")
	k.ok(err)
	if x.Values["road"] != "Long Road" || x.Values["sum"] != "5.25" {
		t.Fatal(js(x.Values))
	}
	if stored() != before {
		t.Fatal("the published version was changed")
	}
}
