package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

const scoreForm = `[{"key":"check","label":"Readiness","type":"score","required":true,"passTotal":4,"questions":[
	{"key":"q1","label":"Is there a plan?","pass":2,"options":[{"value":"yes","label":"Yes","points":3,"file":true},{"value":"part","label":"Partly","points":1,"detail":true},{"value":"no","label":"No","points":0}]},
	{"key":"q2","label":"Is there a budget?","options":[{"value":"yes","label":"Yes","points":2.5},{"value":"no","label":"No","points":0}]}]},
	{"key":"why","label":"Why go on?","type":"text","required":true,"visibleIf":"check_passed == false"},
	{"key":"double","label":"Twice","type":"number","calc":"check_score * 2"}]`

func TestScoredQuestions(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("score", scoreForm)
	k.publish("score", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="score"/>`), nil)
	f, err := k.s.UploadFile(k.ctx, annClerk, "", "plan.txt", []byte("plan"))
	k.ok(err)
	type m = map[string]any
	file := []any{m{"id": f.ID, "name": f.Name, "size": float64(f.Size)}}
	send := func(d m) (m, error) {
		c := k.start(annClerk, "score", nil)
		err := k.do(annClerk, c.ID, "t", d)
		return k.vars(c.ID), err
	}
	// what is claimed does not count: the points, the words, the result
	v, err := send(m{"check": []any{m{"q": "q2", "a": "no", "points": 99.0, "answer": "Great"}, m{"q": "q1", "a": "yes", "files": file}, m{"q": "made up", "a": "yes", "points": 50.0}},
		"check_score": 100.0, "check_passed": true, "why": "because"})
	k.ok(err)
	rows := v["check"].([]any)
	if v["check_score"] != 3.0 || v["check_passed"] != false || v["double"] != 6.0 || v["why"] != "because" || len(rows) != 2 || rows[1].(m)["answer"] != "No" || rows[0].(m)["question"] != "Is there a plan?" {
		t.Fatal(v)
	}
	// passed: the question for a reason does not apply, and is not kept
	v, err = send(m{"check": []any{m{"q": "q1", "a": "yes", "files": file}, m{"q": "q2", "a": "yes"}}, "check_passed": false, "why": "x"})
	k.ok(err)
	if v["check_score"] != 5.5 || v["check_passed"] != true || v["why"] != nil {
		t.Fatal(v)
	}
	bad := map[string]m{
		"a claimed result instead of the reason": {"check": []any{m{"q": "q1", "a": "no"}, m{"q": "q2", "a": "yes"}}, "check_passed": true},
		"no file":                                {"check": []any{m{"q": "q1", "a": "yes"}, m{"q": "q2", "a": "yes"}}, "why": "x"},
		"no detail":                              {"check": []any{m{"q": "q1", "a": "part", "detail": "  "}, m{"q": "q2", "a": "yes"}}, "why": "x"},
		"not all":                                {"check": []any{m{"q": "q1", "a": "no"}}, "why": "x"},
		"another value":                          {"check": []any{m{"q": "q1", "a": "most"}, m{"q": "q2", "a": "yes"}}, "why": "x"},
		"nothing":                                {"why": "x"},
	}
	for name, d := range bad {
		if _, err := send(d); !errors.Is(err, app.ErrInvalid) {
			t.Fatal(name, err)
		}
	}
	for _, x := range []string{`"questions":[{"key":"q","label":"Q","options":[]}]`, `"questions":[{"key":"q","label":"Q","options":[{"value":"a"}]}]`, `"questions":[{"key":"q","label":"","options":[{"value":"a","points":1}]}]`, `"passTotal":"x"`} {
		if _, err := k.s.PutForm(k.ctx, designer, formOf(t, "bad", `[{"key":"s","label":"S","type":"score",`+x+`}]`)); !errors.Is(err, app.ErrInvalid) {
			t.Fatal(x, err)
		}
	}
	if _, err := k.s.PutForm(k.ctx, designer, formOf(t, "bad", `[{"key":"s","label":"S","type":"score"},{"key":"s_score","label":"X","type":"number"}]`)); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	// shown with the case: a table of answers, the sum, the result
	vs, err := k.s.ResolveVersion(k.ctx, "score", 0)
	k.ok(err)
	fs := k.s.CaseFields(k.ctx, vs)
	if len(fs) != 5 || fs[0].Type != "table" || len(fs[0].Columns) != 5 || fs[1].Key != "check_score" || fs[2].Key != "check_passed" {
		t.Fatalf("%+v", fs)
	}
}

// Who may not see the questions does not see the sum either.
func TestScoreIsAsSecretAsItsQuestions(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"reader"}})
	k.form("hid", `[{"key":"s","label":"S","type":"score","hiddenFor":["reader"],"questions":[{"key":"q","label":"Q","options":[{"value":"a","label":"A","points":2}]}]}]`)
	k.publish("hid", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="hid"/>`), nil)
	c := k.start(annClerk, "hid", nil)
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"s": []any{map[string]any{"q": "q", "a": "a"}}}))
	c, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	reader := app.Actor{ID: "bob", Roles: []string{"reader"}}
	if v, _ := k.s.RedactVars(k.ctx, reader, c, c.Instance.Vars, "hid"); v["s"] != nil || v["s_score"] != nil || v["s_passed"] != nil {
		t.Fatal(v)
	}
	if v, _ := k.s.RedactVars(k.ctx, annClerk, c, c.Instance.Vars, "hid"); v["s_score"] != 2.0 {
		t.Fatal(v)
	}
}
