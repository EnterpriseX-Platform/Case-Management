package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Whoever sends a form can send anything. These are the tricks, and the honest
// pages that came out wrong.

type obj = map[string]any

// A condition looks at what will be kept: not at a total somebody made up, and
// not at an answer to a question that was never asked.
func TestConditionsLookAtWhatIsKept(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("first", `[{"key":"note","label":"Note","type":"text"}]`)
	k.form("then", `[
	 {"key":"note","label":"Note","type":"text","lock":{"rules":[{"field":"total","op":"gt","value":"100"}]}},
	 {"key":"last","label":"Last","type":"text","maxLen":3,"visibleIf":"middle == 'x'"},
	 {"key":"reason","label":"Reason","type":"text","required":true,"visibleIf":"(total ?? 0) > 100"},
	 {"key":"middle","label":"Middle","type":"text","visibleIf":"ask == 'y'"},
	 {"key":"ask","label":"Ask","type":"radio","options":[{"value":"y","label":"Yes"},{"value":"n","label":"No"}]},
	 {"key":"a","label":"A","type":"money"},{"key":"b","label":"B","type":"money"},
	 {"key":"total","label":"Total","type":"money","calc":"(a ?? 0) + (b ?? 0)"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="first"/>`, `<userTask id="two" cm:role="clerk" cm:form="then"/>`), nil)
	send := func(data obj) (obj, error) {
		c := k.start(annClerk, "p", nil)
		k.ok(k.do(annClerk, c.ID, "one", obj{"note": "as it was"}))
		err := k.do(annClerk, c.ID, "two", data)
		return k.vars(c.ID), err
	}
	v, err := send(obj{"a": 200.0, "total": 1.0, "note": "changed", "reason": "r"})
	k.ok(err)
	if v["note"] != "as it was" || v["total"] != 200.0 {
		t.Errorf("a made-up total opened a locked question: %s", js(v))
	}
	if _, err := send(obj{"a": 200.0, "total": 1.0}); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "Reason: required") {
		t.Errorf("a made-up total hid a question that has to be answered: %v", err)
	}
	if v, err = send(obj{"a": 1.0, "total": 900.0, "note": "changed"}); err != nil || v["note"] != "changed" {
		t.Errorf("a page that was slow with its total: %v %s", err, js(v))
	}
	// ask hides middle, middle would show last
	if v, err = send(obj{"ask": "n", "middle": "x", "last": "far too long"}); err != nil || v["last"] != nil || v["middle"] != nil {
		t.Errorf("an answer to a hidden question asked the next one: %v %s", err, js(v))
	}
	if _, err := send(obj{"ask": "y", "middle": "x", "last": "far too long"}); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("a question that is asked was not checked: %v", err)
	}
	if v, err = send(obj{"ask": "y", "middle": "x", "last": "abc"}); err != nil || v["last"] != "abc" {
		t.Errorf("an honest answer was lost: %v %s", err, js(v))
	}
}

// A result is worked out anew by whoever changes what it is made of, also when
// that person only sees it, or does not see it at all.
func TestResultsAreNeverOld(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"a","label":"A","type":"money"},{"key":"from","label":"From","type":"date"},{"key":"to","label":"To","type":"date"},
	 {"key":"seen","label":"Seen","type":"money","calc":"(a ?? 0) * 2","readOnly":true},
	 {"key":"secret","label":"Secret","type":"money","calc":"(a ?? 0) * 3","hiddenFor":["clerk"]},
	 {"key":"away","label":"Away","type":"money","calc":"(a ?? 0) * 4","visibleIf":"a == 1"},
	 {"key":"days","label":"Days","type":"number","calc":"daysBetween(from, to)"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`, `<userTask id="two" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(annClerk, "p", nil)
	k.ok(k.do(annClerk, c.ID, "one", obj{"a": 1.0, "from": "2026-10-01", "to": "2026-10-11"}))
	if v := k.vars(c.ID); v["seen"] != 2.0 || v["secret"] != 3.0 || v["away"] != 4.0 || v["days"] != 10.0 {
		t.Fatalf("the first time: %s", js(v))
	}
	k.ok(k.do(annClerk, c.ID, "two", obj{"a": 10.0, "from": "2026-10-01", "to": nil, "seen": 2.0, "days": 10.0}))
	if v := k.vars(c.ID); v["seen"] != 20.0 || v["secret"] != 30.0 || v["away"] != 40.0 || v["days"] != nil {
		t.Errorf("a result of before stayed: %s", js(v))
	}
}

// One formula may use the next, however many there are and wherever they stand.
func TestFormulasThatUseEachOther(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	fs := []string{}
	for i := range 12 {
		fs = append(fs, fmt.Sprintf(`{"key":"f%d","label":"F%d","type":"number","calc":"(f%d ?? 0) + 1"}`, i, i, i+1))
	}
	k.form("f", "["+strings.Join(append(fs, `{"key":"f12","label":"N","type":"number"},{"key":"x","label":"X","type":"number","calc":"(f12 ?? 0) + 1"},{"key":"y","label":"Y","type":"number","calc":"(x ?? 0) + 1"}`), ",")+"]")
	round, err := k.s.S.GetForm(k.ctx, "f") // a circle, saved before that was refused
	k.ok(err)
	for _, x := range round.Schema["fields"].([]any) {
		if fd := x.(map[string]any); fd["key"] == "x" {
			fd["calc"] = "(y ?? 0) + 1"
		}
	}
	k.ok(k.s.S.PutForm(k.ctx, round))
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(annClerk, "p", nil)
	k.ok(k.do(annClerk, c.ID, "one", obj{"f12": 100.0})) // x and y ask for each other: it still ends
	if v := k.vars(c.ID); v["f0"] != 112.0 || v["f11"] != 101.0 {
		t.Errorf("from 100, twelve times one more: %v, the nearest %v", v["f0"], v["f11"])
	}
}

// Such a form is not saved, and whoever draws it reads which ones they are. What
// only looks like a circle is none.
func TestCirclesOfFormulasAreNamed(t *testing.T) {
	try := func(fs string) string {
		t.Helper()
		var l []any
		if err := json.Unmarshal([]byte(fs), &l); err != nil {
			t.Fatal(err)
		}
		if err := app.CheckFormSchema(&store.Form{Key: "f", Name: "F", Schema: map[string]any{"fields": l}}); err != nil {
			return err.Error()
		}
		return ""
	}
	f := func(key, calc string) string {
		return fmt.Sprintf(`{"key":%q,"label":%q,"type":"number","calc":%q}`, key, strings.ToUpper(key), calc)
	}
	table := func(cols ...string) string {
		return `{"key":"rows","label":"Rows","type":"table","columns":[` + strings.Join(cols, ",") + `]}`
	}
	for fs, want := range map[string]string{
		f("x", "y + 1") + "," + f("y", "x + 1"): `"X" → "Y" → "X"`,
		f("x", "(x ?? 0) + 1"):                  `"X" asks for its own result`,
		f("free", "1") + "," + f("total", "sum(rows, .part)") + "," + table(f("part", "n / total")): `"TOTAL" → "PART" → "TOTAL"`,
		table(f("a", "b"), f("b", "c"), f("c", "a")):                                                `"A" → "B" → "C" → "A"`,
		// each row's share of a total of something else
		f("total", "sum(rows, .n)") + "," + table(`{"key":"n","label":"N","type":"number"}`, f("part", "n / total")): "",
		// the column has the name of the field, a text has it, a function has it
		f("total", "sum(rows, .total)") + "," + table(f("total", "2 * 3")): "",
		f("x", `y == "x" ? 1 : 2`) + "," + f("y", "3"):                     "",
		f("sum", "sum(rows, .n)"):                                          "",
		f("x", "{x: 1, y: 2}.y"):                                           "",
		f("a", "b + c") + "," + f("b", "c") + "," + f("c", "1"):            "",
	} {
		if got := try("[" + fs + "]"); want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", fs, got, want)
		}
	}
}

// The sum of 0.10 and 0.20 is within a limit of 0.30, and a share of nothing
// is no number the case could not keep.
func TestSumsOfMoney(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"rows","label":"Rows","type":"table","columns":[{"key":"price","label":"Price","type":"money"},{"key":"n","label":"N","type":"number"},{"key":"each","label":"Each","type":"money","calc":"price / n"}]},
	 {"key":"total","label":"Total","type":"money","max":0.3,"calc":"sum(rows ?? [], (.price ?? 0))"},
	 {"key":"parts","label":"Parts","type":"number"},{"key":"share","label":"Share","type":"money","calc":"total / (parts ?? 0)"},
	 {"key":"free","label":"Free","type":"text","visibleIf":"total <= 0.3"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(annClerk, "p", nil)
	k.ok(k.do(annClerk, c.ID, "one", obj{"rows": []any{obj{"price": 0.1, "n": 0.0}, obj{"price": 0.2, "n": 2.0}}, "free": "kept"}))
	v := k.vars(c.ID)
	if v["total"] != 0.3 || v["share"] != nil || v["free"] != "kept" || js(v["rows"]) != `[{"n":0,"price":0.1},{"each":0.1,"n":2,"price":0.2}]` {
		t.Errorf("kept %s", js(v))
	}
}

const kindsForm = `[{"key":"code","label":"Code","type":"text","pattern":"[A-Z0-9]{2}"},{"key":"day","label":"Day","type":"date","notAfter":"2027-12-31"},
 {"key":"ok","label":"Fine","type":"checkbox"},{"key":"some","label":"Some","type":"multiselect","options":[{"value":"a","label":"A"},{"value":"b","label":"B"}],"other":false},
 {"key":"proof","label":"Proof","type":"file"},{"key":"sum","label":"Sum","type":"money"},{"key":"who","label":"Who","type":"user"},{"key":"words","label":"Words","type":"textarea","maxLen":5},
 {"key":"rows","label":"Rows","type":"table","columns":[{"key":"on","label":"On","type":"date"},{"key":"code","label":"Row code","type":"text","pattern":"[A-Z]{2}"},{"key":"yes","label":"Yes","type":"checkbox"}]}]`

// A page sends every answer the way its question keeps it. A program that signs
// in like a page is held to that too.
func TestAnswersOfAnotherKindThanTheQuestion(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", kindsForm)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`, `<userTask id="two" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(annClerk, "p", obj{"day": "not said yet"}) // brought in from outside
	made := []any{obj{"id": "made-up", "name": "a.pdf", "size": 1.0}}
	for _, bad := range []struct {
		names string
		data  obj
	}{
		{"Code", obj{"code": obj{"a": 1.0}}}, {"Code", obj{"code": []any{"AB"}}}, {"Code", obj{"code": "abc"}},
		{"Day", obj{"day": "31/12/2026"}}, {"Day", obj{"day": 42.0}}, {"Day", obj{"day": "2569-12-31"}}, {"Day", obj{"day": "2026-12-31 or so"}}, {"Day", obj{"day": "2028-01-01"}},
		{"Fine", obj{"ok": "yes"}}, {"Some", obj{"some": obj{"a": true}}}, {"Some", obj{"some": []any{1.0}}}, {"Some", obj{"some": []any{"c"}}},
		{"Proof", obj{"proof": "a.pdf"}}, {"Proof", obj{"proof": made}}, {"Proof", obj{"proof": []any{"x"}}},
		{"Sum", obj{"sum": "12"}}, {"Sum", obj{"sum": 1234567890123456789.0}}, {"Who", obj{"who": []any{"ann"}}}, {"Words", obj{"words": []any{"far too long"}}},
		{"On", obj{"rows": []any{obj{"on": "soon"}}}}, {"Row code", obj{"rows": []any{obj{"code": "abc"}}}}, {"Yes", obj{"rows": []any{obj{}, obj{"yes": 1.0}}}},
	} {
		if err := k.do(annClerk, c.ID, "one", bad.data); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), bad.names) {
			t.Errorf("%s: %v", js(bad.data), err)
		}
	}
	if len(k.work(c.ID, "one")) != 1 {
		t.Fatal("one of them went through")
	}
	// what can only be read in one way is, and what the case has may stay as it came
	k.ok(k.do(annClerk, c.ID, "one", obj{"code": 12.0, "some": "a", "day": "not said yet", "ok": false, "sum": 9007199254740991.0, "rows": []any{obj{"on": "2027-01-31T00:00:00Z"}}}))
	if v := k.vars(c.ID); v["code"] != "12" || js(v["some"]) != `["a"]` || v["day"] != "not said yet" || v["ok"] != false || v["sum"] != 9007199254740991.0 {
		t.Errorf("kept %s", js(v))
	}
	k.ok(k.do(annClerk, c.ID, "two", obj{"day": "2027-01-31", "code": ""}))
}

// Somebody without an account is trusted no more, and it is said before a
// number is given out.
func TestPublicAnswersOfAnotherKind(t *testing.T) {
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	publicApp(t, s, ctx, obj{"key": "day", "label": "Day", "type": "date"},
		obj{"key": "ask", "label": "Ask", "type": "text"}, obj{"key": "more", "label": "More", "type": "text", "visibleIf": "ask == 'x'"},
		obj{"key": "must", "label": "Must", "type": "text", "required": true, "visibleIf": "more == 'x'"})
	f, err := s.PublicForm(ctx, "front", "ask")
	if err != nil {
		t.Fatal(err)
	}
	send := func(change obj) (*app.Receipt, error) {
		data := obj{"name": "Ann", "agree": true}
		for key, v := range change {
			data[key] = v
		}
		return s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, data)
	}
	for want, change := range map[string]obj{"Name": {"name": obj{"x": 1.0}}, "Day": {"day": "31/12/2569"}, "Letter": {"letter": "a.pdf"}, "E-mail": {"mail": []any{"a@example.test"}}} {
		if _, err := send(change); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", js(change), err)
		}
	}
	if cs, _ := s.S.FindCases(ctx, store.CaseFilter{}); len(cs) != 0 {
		t.Fatal("a case was opened")
	}
	r, err := send(obj{"ask": "n", "more": "x"}) // more is hidden, so nothing asks for must
	if err != nil {
		t.Fatal(err)
	}
	cs, _ := s.S.FindCases(ctx, store.CaseFilter{Number: r.Number})
	if len(cs) != 1 || cs[0].Instance.Vars["more"] != nil {
		t.Errorf("an answer nobody asked for was kept: %s", js(cs))
	}
}

// A format the server cannot read would let everything through: it is refused
// when the form is saved. The way pages write a letter by its number is read.
func TestFormatsTheServerReads(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	for _, bad := range []string{`(?=.*x).*`, `(a)\\1`, `[`} {
		if _, err := k.s.PutForm(k.ctx, designer, formOf(t, "bad", `[{"key":"x","label":"X","type":"text","pattern":"`+bad+`"}]`)); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", bad, err)
		}
		if _, err := k.s.PutForm(k.ctx, designer, formOf(t, "bad", `[{"key":"t","label":"T","type":"table","columns":[{"key":"x","label":"X","type":"text","pattern":"`+bad+`"}]}]`)); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("in a column, %s: %v", bad, err)
		}
	}
	k.form("f", `[{"key":"name","label":"Name","type":"text","pattern":"[\\u0E00-\\u0E7F ]+"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(annClerk, "p", nil)
	if err := k.do(annClerk, c.ID, "one", obj{"name": "Somsri"}); !errors.Is(err, app.ErrInvalid) {
		t.Error("the format was not looked at", err)
	}
	k.ok(k.do(annClerk, c.ID, "one", obj{"name": "\u0e2a\u0e21\u0e28\u0e23\u0e35"}))
}

// Conditions that were picked are read like the page reads them: a choice
// called "1", the days between two dates, files that were all taken out.
func TestPickedConditionsLikeThePage(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"kind","label":"Kind","type":"select","options":[{"value":"1","label":"One"},{"value":"2","label":"Two"}]},
	 {"key":"why","label":"Why","type":"text","required":true,"show":{"rules":[{"field":"kind","op":"eq","value":"1"}]},"visibleIf":"kind == 1"},
	 {"key":"from","label":"From","type":"date"},{"key":"to","label":"To","type":"date"},
	 {"key":"note","label":"Note","type":"text","lock":{"rules":[{"field":"days+:from:to","op":"gt","value":"5"}]}},
	 {"key":"proof","label":"Proof","type":"file"},
	 {"key":"none","label":"Why none","type":"text","required":true,"visibleIf":"(proof ?? \"\") == \"\" && kind == \"2\""}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`), nil)
	send := func(data obj) (obj, error) {
		c := k.start(annClerk, "p", nil)
		err := k.do(annClerk, c.ID, "one", data)
		return k.vars(c.ID), err
	}
	if _, err := send(obj{"kind": "2", "none": "lost"}); err != nil {
		t.Errorf("asked for what the page does not show: %v", err)
	}
	if _, err := send(obj{"kind": "1"}); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "Why: required") {
		t.Errorf("not asked for what the page shows: %v", err)
	}
	if _, err := send(obj{"kind": "2", "proof": []any{}}); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "Why none") {
		t.Errorf("a list with no file in it counts as a file: %v", err)
	}
	if v, err := send(obj{"note": "x", "from": "2027-01-01", "to": "2027-01-05"}); err != nil || v["note"] != "x" {
		t.Errorf("five days: %v %s", err, js(v))
	}
	if v, err := send(obj{"note": "x", "from": "2027-01-01", "to": "2027-01-06"}); err != nil || v["note"] != nil {
		t.Errorf("six days lock it: %v %s", err, js(v))
	}
}

// A table is not emptied of the rows that have to stay by sending nothing in its place.
func TestRowsThatStayWithoutATable(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("costs", costForm)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="costs"/>`, `<userTask id="two" cm:role="clerk" cm:form="costs"/>`), nil)
	c := k.start(annClerk, "p", nil)
	k.ok(k.do(annClerk, c.ID, "one", obj{"items": []any{obj{"_s": "r1", "price": 1.0}}}))
	k.ok(k.do(annClerk, c.ID, "two", obj{"items": nil}))
	if rows, _ := k.vars(c.ID)["items"].([]any); len(rows) != 1 {
		t.Errorf("rows left: %s", js(rows))
	}
}

// Work for a row works with the columns of that row, also those its form does not show.
func TestResultsInTheirRow(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("look", `[{"key":"vendor","label":"Vendor","type":"text","readOnly":true},{"key":"factor","label":"Factor","type":"number"},{"key":"worth","label":"Worth","type":"money","calc":"(price ?? 0) * (factor ?? 0)"}]`)
	k.publish("p", flow(`<userTask id="own" cm:role="clerk" cm:form="look"><multiInstanceLoopCharacteristics cm:collection="vendors" cm:elementVariable="item"/></userTask>`), rowModel())
	c := k.start(annClerk, "p", obj{"vendors": []any{obj{"vendor": "A", "price": 5.0}, obj{"vendor": "B", "price": 7.0}}})
	for _, w := range k.work(c.ID, "own") {
		_, err := k.s.Complete(k.ctx, annClerk, w.ID, obj{"factor": 2.0, "worth": 1.0})
		k.ok(err)
	}
	if got := js(k.vars(c.ID)["vendors"]); got != `[{"factor":2,"price":5,"vendor":"A","worth":10},{"factor":2,"price":7,"vendor":"B","worth":14}]` {
		t.Errorf("rows %s", got)
	}
}

// A form of a thousand questions with a table of two thousand rows is taken in
// a few seconds, and one row more is refused in words.
func TestVeryLargeForm(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	var fs []string
	data := obj{}
	for i := range 400 {
		fs = append(fs, fmt.Sprintf(`{"key":"n%d","label":"N%d","type":"number","min":0},{"key":"t%d","label":"T%d","type":"text","required":true,"visibleIf":"(n%d ?? 0) > 200"}`, i, i, i, i, i))
		data[fmt.Sprintf("n%d", i)], data[fmt.Sprintf("t%d", i)] = float64(i), "x"
	}
	for i := range 198 {
		fs = append(fs, fmt.Sprintf(`{"key":"c%d","label":"C%d","type":"number","calc":"(n%d ?? 0) + (n%d ?? 0)"}`, i, i, i, i+1))
	}
	fs = append(fs, `{"key":"rows","label":"Rows","type":"table","columns":[{"key":"code","label":"Code","type":"text","readOnly":true},{"key":"qty","label":"Qty","type":"number"},{"key":"price","label":"Price","type":"money"},{"key":"cost","label":"Cost","type":"money","calc":"(qty ?? 0) * (price ?? 0)"},{"key":"vat","label":"Tax","type":"money","calc":"(cost ?? 0) * 0.07"}]}`,
		`{"key":"total","label":"Total","type":"money","decimals":2,"calc":"sum(rows ?? [], (.cost ?? 0))"}`)
	k.form("big", "["+strings.Join(fs, ",")+"]")
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="big"/>`, `<userTask id="two" cm:role="clerk" cm:form="big"/>`), nil)
	rows := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = obj{"qty": 2.0, "price": 0.05, "cost": 1e9, "code": fmt.Sprint("made up ", i)}
		}
		return out
	}
	c := k.start(annClerk, "p", obj{"rows": rows(2000)})
	data["rows"] = rows(2001)
	if err := k.do(annClerk, c.ID, "one", data); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "at most 2000 rows") {
		t.Fatalf("a row too many: %v", err)
	}
	for _, step := range []string{"one", "two"} {
		data["rows"] = rows(2000)
		if step == "two" { // no row looks like one the case has
			for i, r := range data["rows"].([]any) {
				r.(obj)["code"] = fmt.Sprint("another ", i)
			}
		}
		at := time.Now()
		k.ok(k.do(annClerk, c.ID, step, data))
		took := time.Since(at)
		t.Logf("%s: %v", step, took)
		if took > 20*time.Second {
			t.Errorf("%s took %v", step, took)
		}
	}
	v := k.vars(c.ID)
	if v["total"] != 200.0 || v["c100"] != 201.0 || v["t200"] != nil || v["t201"] != "x" || len(v["rows"].([]any)) != 2000 {
		t.Errorf("total %v, c100 %v, t200 %v, t201 %v", v["total"], v["c100"], v["t200"], v["t201"])
	}
}

// Whoever opens another case from a form takes along what they see there, not
// what was worked out of it for others.
func TestHiddenResultsStayOutOfTheNextCase(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("more", `[{"key":"a","label":"A","type":"money"},{"key":"seen","label":"Seen","type":"money","calc":"(a ?? 0) * 2"},
	 {"key":"secret","label":"Secret","type":"money","calc":"(a ?? 0) * 3","hiddenFor":["clerk"]}]`)
	k.publish("kid", flow(`<userTask id="one" cm:role="clerk"/>`), nil)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk"/>`), &store.CaseModel{Stages: []store.Stage{{Key: "all", Name: "All", Kind: "primary", Steps: []string{"one"}}},
		Actions: []store.CaseAction{{Key: "more", Label: "More", Kind: "child", FormKey: "more", Target: "kid"}}})
	c := k.start(annClerk, "p", nil)
	kid, err := k.s.RunAction(k.ctx, annClerk, c.ID, "more", obj{"a": 2.0})
	k.ok(err)
	if v := k.vars(kid.ID); v["a"] != 2.0 || v["seen"] != 4.0 || v["secret"] != nil {
		t.Errorf("taken along: %s", js(v))
	}
	if v, _ := k.s.RedactVars(k.ctx, annClerk, k.get(c.ID), obj{"a": 1.0, "secret": 3.0}, ""); v["a"] != 1.0 || v["secret"] != nil {
		t.Errorf("what a form of an action hides is shown beside it: %s", js(v))
	}
}

// faster is a store in which somebody else saves the case a moment earlier.
type faster struct {
	store.Store
	first func()
}

func (m *faster) PutCase(ctx context.Context, c *store.Case) error {
	if f := m.first; f != nil {
		m.first = nil
		f()
		return store.ErrStale
	}
	return m.Store.PutCase(ctx, c)
}

// Who comes second is judged by what the first one left, with all that was
// sent: a total of both, and the answer to a question that is asked only now.
func TestSecondOfTwoAtOnce(t *testing.T) {
	in := &faster{Store: newStore(t)}
	k := &kit{t, app.New(in, nil, []byte("x")), context.Background()}
	k.ok(k.s.S.PutUser(k.ctx, &store.UserProfile{ID: "ann", Name: "ann", Roles: []string{"clerk"}, Active: true}))
	k.form("change", `[{"key":"a","label":"A","type":"money"},{"key":"b","label":"B","type":"money"},{"key":"total","label":"Total","type":"money","calc":"(a ?? 0) + (b ?? 0)"},
	 {"key":"note","label":"Note","type":"text","visibleIf":"(b ?? 0) > 5"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk"/>`), &store.CaseModel{Stages: []store.Stage{{Key: "all", Name: "All", Kind: "primary", Steps: []string{"one"}}},
		Actions: []store.CaseAction{{Key: "change", Label: "Change", Kind: "update", FormKey: "change"}}})
	c := k.start(annClerk, "p", obj{"a": 1.0, "b": 1.0, "total": 2.0})
	in.first = func() {
		x, err := in.Store.GetCase(k.ctx, c.ID)
		k.ok(err)
		x.Instance.Vars["b"], x.Instance.Vars["total"] = 10.0, 11.0
		k.ok(in.Store.PutCase(k.ctx, x))
	}
	_, err := k.s.RunAction(k.ctx, annClerk, c.ID, "change", obj{"a": 2.0, "note": "n"})
	k.ok(err)
	if v := k.vars(c.ID); v["a"] != 2.0 || v["b"] != 10.0 || v["total"] != 12.0 || v["note"] != "n" {
		t.Errorf("kept %s", js(v))
	}
}

// A table that is only shown is worked out with an answer beside it, and the
// case gets the cells its new total is made of.
func TestCellsOfATableOnlyShown(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"rate","label":"Rate","type":"number"},{"key":"code","label":"Code","type":"text"},
	 {"key":"rows","label":"Rows","type":"table","readOnly":true,"columns":[{"key":"n","label":"N","type":"number"},{"key":"cost","label":"Cost","type":"money","calc":"(n ?? 0) * (rate ?? 0)"}]},
	 {"key":"total","label":"Total","type":"money","calc":"sum(rows ?? [], (.cost ?? 0))"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(annClerk, "p", obj{"rate": 1.0, "code": 12.0, "total": 5.0, "rows": []any{obj{"n": 2.0, "cost": 2.0}, obj{"n": 3.0, "cost": 3.0}}})
	k.ok(k.do(annClerk, c.ID, "one", obj{"rate": 10.0, "code": 12.0, "rows": []any{obj{"n": 900.0}}}))
	v := k.vars(c.ID)
	if v["total"] != 50.0 || js(v["rows"]) != `[{"cost":20,"n":2},{"cost":30,"n":3}]` {
		t.Errorf("a total %v of %s", v["total"], js(v["rows"]))
	}
	if v["code"] != 12.0 { // sent back as the case has it: a flow may ask for code == 12
		t.Errorf("what nobody changed became %s", js(v["code"]))
	}
}

// A question that is locked by an answer and empty was "required" at a box
// nobody can type in; spaces were an answer; and a result that was too large
// before stopped whoever came next, though none of its parts was theirs.
func TestOnlyWhatCanBeAnsweredIsAskedFor(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"n","label":"N","type":"number"},{"key":"why","label":"Why","type":"text","required":true,"lock":{"rules":[{"field":"n","op":"gt","value":"3"}]}},
	 {"key":"rows","label":"Rows","type":"table","columns":[{"key":"what","label":"What","type":"text","required":true}]}]`)
	k.form("sum", `[{"key":"note","label":"Note","type":"text"},{"key":"cost","label":"Cost","type":"money","readOnly":true},{"key":"total","label":"Total","type":"money","max":10,"calc":"(cost ?? 0) + (extra ?? 0)"},
	 {"key":"extra","label":"Extra","type":"money"}]`)
	k.publish("p", flow(`<userTask id="one" cm:role="clerk" cm:form="f"/>`, `<userTask id="two" cm:role="clerk" cm:form="sum"/>`), nil)
	c := k.start(annClerk, "p", obj{"cost": 50.0, "total": 50.0})
	for want, data := range map[string]obj{"Why: required": {"n": 1.0, "why": "  "}, "Rows, row 1, What: required": {"n": 1.0, "why": "so", "rows": []any{obj{"what": " "}}}} {
		if err := k.do(annClerk, c.ID, "one", data); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	k.ok(k.do(annClerk, c.ID, "one", obj{"n": 5.0}))
	if err := k.do(annClerk, c.ID, "two", obj{"note": "seen", "extra": 1.0}); err == nil || !strings.Contains(err.Error(), "Total: must be ≤ 10, worked out from Cost, Extra") {
		t.Error("a new result outside the limits:", err)
	}
	k.ok(k.do(annClerk, c.ID, "two", obj{"note": "seen"}))
}
