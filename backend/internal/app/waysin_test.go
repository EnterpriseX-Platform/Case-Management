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
		{obj{"day": "soon"}, "Day: "}, {obj{"day": "2570-01-31"}, "Day: "}, {obj{"sum": "a lot"}, "Sum: "}, {obj{"sum": "12 months"}, "Sum: "}, {obj{"sum": "NaN"}, "Sum: "}, {obj{"rows": []any{obj{"n": "3 or 4"}}}, "Rows: row 1, N"}, {obj{"fine": "perhaps"}, "Fine: "},
		{obj{"kind": "z"}, "Kind: "}, {obj{"rows": "none"}, "Rows: "}, {obj{"rows": []any{obj{"n": "x"}}}, "Rows: row 1, N"},
	} {
		if _, err := k.s.StartCase(k.ctx, annClerk, app.StartInput{ProcessKey: "p", Title: "T", Vars: x.vars}); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("opened with %s: %v", js(x.vars), err)
		}
	}
	c := k.start(annClerk, "p", obj{"day": "2027-01-31", "sum": "1,200.50", "fine": "true", "kind": "b", "rows": []any{obj{"n": 3.0}}, "tags": "one", "note": "n", "unknown": "u"})
	if v := k.vars(c.ID); v["day"] != "2027-01-31" || v["sum"] != 1200.5 || v["fine"] != true || js(v["tags"]) != `["one"]` || v["unknown"] != "u" {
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

// The id of a file is only words: one of another case passed for the proof of
// this one, and one that somebody else had not sent yet became a file of it.
func TestAFileIsProofOfItsOwnCaseOnly(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "eve": {"clerk"}})
	eve := app.Actor{ID: "eve", Roles: []string{"clerk"}}
	up := func(by app.Actor, caseID, name string) obj {
		t.Helper()
		f, err := k.s.UploadFile(k.ctx, by, caseID, name, []byte("words of "+name))
		k.ok(err)
		return obj{"id": f.ID, "name": f.Name, "size": float64(f.Size)}
	}
	k.form("f", `[{"key":"proof","label":"Proof","type":"file"},{"key":"rows","label":"Rows","type":"table","columns":[{"key":"doc","label":"Paper","type":"file"}]},{"key":"note","label":"Note","type":"text"}]`)
	k.form("g", `[{"key":"from","label":"Earlier","type":"case","process":"p","copy":{"proof":"proof"}},{"key":"proof","label":"Proof","type":"file"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`, `<userTask id="two" cm:role="clerk" cm:form="f"/>`), nil)
	k.publish("q", flow(`<userTask id="one" cm:role="clerk" cm:form="g"/>`), nil)
	first, other := k.start(annClerk, "p", nil), k.start(annClerk, "p", nil)
	ofOther, unsent := up(annClerk, other.ID, "other.txt"), up(annClerk, "", "unsent.txt")
	refused := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "belongs to something else") {
			t.Errorf("%s: %v", what, err)
		}
	}
	refused("a file of another case", k.do(eve, first.ID, "one", obj{"proof": []any{ofOther}}))
	refused("in a row", k.do(eve, first.ID, "one", obj{"rows": []any{obj{"doc": []any{ofOther}}}}))
	refused("a file somebody else has not sent yet", k.do(eve, first.ID, "one", obj{"proof": []any{unsent}}))
	refused("opening a case with it", second(k.s.StartCase(k.ctx, eve, app.StartInput{ProcessKey: "p", Title: "T", Vars: obj{"proof": []any{unsent}}})))
	if _, err := k.s.StartCase(k.ctx, eve, app.StartInput{ProcessKey: "p", Title: "T", Vars: obj{"proof": []any{obj{"id": "made-up", "name": "a.txt", "size": 1.0}}}}); err == nil {
		t.Error("a case was opened with a file that is not there")
	}
	if err := k.do(eve, first.ID, "one", obj{"proof": []any{obj{"id": unsent["id"], "name": "mine.txt", "size": 1.0}}}); err == nil || strings.Contains(err.Error(), "unsent") {
		t.Error("the name it has is told to somebody who only knows its id:", err)
	}
	// what is theirs, what was put into the case, and what the case has
	mine := up(eve, "", "mine.txt")
	k.ok(k.do(eve, first.ID, "one", obj{"proof": []any{mine}, "rows": []any{obj{"doc": []any{up(annClerk, first.ID, "put in.txt")}}}}))
	better := up(annClerk, "", "better.txt")
	k.ok(k.do(annClerk, first.ID, "two", obj{"proof": []any{mine, better}, "note": "seen"}))
	// a colleague goes on with a draft, its files too
	w := k.work(other.ID, "one")[0]
	draft := obj{"proof": []any{unsent}}
	k.ok(second(k.s.SaveDraft(k.ctx, annClerk, w.ID, draft)))
	k.ok(second(k.s.SaveDraft(k.ctx, eve, w.ID, obj{"proof": []any{unsent}, "note": "more"})))
	k.ok(k.do(eve, other.ID, "one", draft))
	// a case chosen in the form brings its files along, and only those
	k.ok(k.do(eve, k.start(eve, "q", nil).ID, "one", obj{"from": first.Number, "proof": []any{better}}))
	// also when a program opens the case with the answers
	c, err := k.s.StartCase(k.ctx, eve, app.StartInput{ProcessKey: "q", Title: "T", Vars: obj{"from": first.Number, "proof": []any{better}}})
	if k.ok(err); !strings.Contains(js(k.vars(c.ID)["proof"]), "better.txt") {
		t.Error("opened without the file of the chosen case:", js(k.vars(c.ID)))
	}
	refused("opening a case with a file the chosen one does not hand on", second(k.s.StartCase(k.ctx, eve, app.StartInput{ProcessKey: "q", Title: "T", Vars: obj{"from": first.Number, "proof": []any{unsent}}})))
	refused("a file the chosen case does not hand on", k.do(eve, k.start(eve, "q", nil).ID, "one", obj{"from": first.Number, "proof": []any{unsent}}))
}
