package app_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func dataOf(v *store.Version, key string) *store.DataField {
	if v.Model != nil {
		for i := range v.Model.Data {
			if v.Model.Data[i].Key == key {
				return &v.Model.Data[i]
			}
		}
	}
	return nil
}

const grantForm = `[{"key":"h","label":"Head","type":"section"},{"key":"name","label":"Name","type":"text"},{"key":"sum","label":"Sum","type":"money"},
 {"key":"kind","label":"Kind","type":"radio","options":[{"value":"a","label":"A"}]},{"key":"plan","label":"Plan","type":"file"},
 {"key":"costs","label":"Costs","type":"table","columns":[{"key":"what","label":"What","type":"textarea"},{"key":"baht","label":"Baht","type":"money"}]},
 {"key":"points","label":"Points","type":"score","questions":[{"key":"q","label":"Q","options":[{"value":"1","label":"Yes","points":1},{"value":"0","label":"No","points":0}]}]}]`

// Every question of the forms is data of the case by itself; what the office
// says about it in the case data stays when the form changes.
func TestQuestionsAreCaseData(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("grant", grantForm)
	xml := flow(`<userTask id="ask" cm:role="clerk" cm:form="grant"/>`)
	v := k.draft("grant", xml, nil)
	seen, err := k.s.VersionOf(k.ctx, v.ID)
	k.ok(err)
	for key, typ := range map[string]string{"name": "text", "sum": "money", "kind": "enum", "plan": "file", "costs": "list", "points": "list", "points_score": "number", "points_passed": "boolean"} {
		if d := dataOf(seen, key); d == nil || d.Type != typ || d.Form != "grant" {
			t.Errorf("%s: %+v, want %s", key, d, typ)
		}
	}
	if dataOf(seen, "h") != nil || dataOf(seen, "costs").Columns[0].Type != "longtext" {
		t.Fatalf("%+v", seen.Model.Data)
	}
	// the office names it, and a letter and a message use it without another definition
	d := dataOf(seen, "name")
	d.Label, d.Named, d.Personal, d.Summary = "Applicant", true, "personal", true
	seen.Model.Letters = []store.Letter{{Key: "l", Name: "L", Body: "{{name}} {{sum}}"}}
	_, err = k.s.PutModel(k.ctx, designer, v.ID, seen.Model)
	k.ok(err)
	k.form("grant", strings.Replace(strings.Replace(grantForm, `"label":"Name","type":"text"`, `"label":"Your name","type":"textarea"`, 1), `{"key":"plan","label":"Plan","type":"file"},`, "", 1))
	publish(t, k.s, k.ctx, v.ID)
	now, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	if d := dataOf(now, "name"); d == nil || d.Label != "Applicant" || d.Personal != "personal" || !d.Summary || d.Type != "longtext" {
		t.Fatalf("%+v", d)
	}
	if dataOf(now, "plan") != nil {
		t.Fatal("a question that is gone is still case data")
	}
	// a published version stays as it was published
	k.form("grant", `[{"key":"other","label":"Other","type":"text"}]`)
	if x, _ := k.s.VersionOf(k.ctx, v.ID); dataOf(x, "other") != nil || dataOf(x, "name") == nil {
		t.Fatalf("%+v", x.Model.Data)
	}
	// and a case takes what its form asks
	c := k.start(app.Actor{ID: "ann", Roles: []string{"clerk"}}, "grant", nil)
	k.ok(k.do(app.Actor{ID: "ann", Roles: []string{"clerk"}}, c.ID, "ask", map[string]any{"name": "Ann", "sum": 5.5, "kind": "a", "costs": []any{map[string]any{"what": "x", "baht": 2.0}}}))
	if k.vars(c.ID)["name"] != "Ann" {
		t.Fatal(k.vars(c.ID))
	}
}

// What a designer defined by hand under the same name wins.
func TestOwnCaseDataWins(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"total","label":"T","type":"text"},{"key":"more","label":"More","type":"date"}]`)
	v := k.draft("p", flow(`<userTask id="a" cm:role="clerk" cm:form="f"/>`), &store.CaseModel{Data: []store.DataField{{Key: "total", Label: "Total", Type: "money"}}})
	x, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	if d := dataOf(x, "total"); d.Type != "money" || d.Form != "" || dataOf(x, "more") == nil {
		t.Fatalf("%+v", x.Model.Data)
	}
}

// The columns of the work list offer the questions of the forms too.
func TestWorkFieldsKnowTheForms(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"place","label":"Place","type":"text"},{"key":"rows","label":"Rows","type":"table","columns":[{"key":"a","label":"A","type":"text"}]}]`)
	k.publish("p", flow(`<userTask id="a" cm:role="clerk" cm:form="f"/>`), nil)
	fs, err := k.s.WorkFields(k.ctx)
	k.ok(err)
	has := func(key string) bool {
		return slices.ContainsFunc(fs, func(f store.DataField) bool { return f.Key == key })
	}
	if !has("place") || has("rows") {
		t.Fatalf("%+v", fs)
	}
}

// A condition somebody began and did not finish stays, and nothing is published with it.
func TestUnfinishedStopsPublishing(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("f", `[{"key":"a","label":"A","type":"text"},{"key":"b","label":"B","type":"text","visibleIf":"a == __open"},{"key":"c","label":"C","type":"text","show":{"rules":[{"field":"a","op":"eq"}]}},
	 {"key":"d","label":"D","type":"select","options":[{"value":"optionA","label":"ตัวเลือก ก"},{"value":"x","label":"X"}],"show":{"rules":[{"field":"a","op":"filled"}]}},{"key":"e","label":"Date","type":"text","sample":true},{"key":"h","label":"One","type":"text"}]`)
	k.form("g", `[{"key":"a","label":"Another","type":"number"},{"key":"d","label":"D","type":"select","same":true,"options":[{"value":"x","label":"X"}]},{"key":"e","label":"E","type":"date","readOnly":true},{"key":"h","label":"Two","type":"text"}]`)
	v := k.draft("p", cmHead+`<startEvent id="s"/><userTask id="t" cm:role="clerk" cm:form="f"/><userTask id="u" cm:role="clerk" cm:form="g"/><exclusiveGateway id="x" default="4"/><endEvent id="z"/>
	<sequenceFlow id="1" sourceRef="s" targetRef="t"/><sequenceFlow id="2" sourceRef="t" targetRef="u"/><sequenceFlow id="3" sourceRef="u" targetRef="x"/>
	<sequenceFlow id="4" sourceRef="x" targetRef="z"/><sequenceFlow id="5" sourceRef="x" targetRef="z"><conditionExpression>a &gt; __open</conditionExpression></sequenceFlow></process></definitions>`,
		&store.CaseModel{Rules: []store.DataRule{{Check: "", Message: "R"}, {Check: "a == __open", Message: "S"}, {Check: "a >", Message: "B"}}})
	ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	var got []string
	for _, p := range ps {
		got = append(got, strings.Join([]string{p.Level, p.Code, p.Node, p.Args["field"], p.Args["rule"], p.Args["words"]}, " "))
	}
	for _, want := range []string{"error cond-open x   ", "error rule-open   R ", "error rule-open   S ", "error rule-bad   B ", "error form-open  B  ", "error form-open  C  ", "warning form-sample  D  ตัวเลือก ก", "warning form-sample  Date  Date", "error key-types  A  ", "warning form-shared  One  "} {
		if !slices.Contains(got, want) {
			t.Errorf("%q is not among\n%s", want, strings.Join(got, "\n"))
		}
	}
	if len(got) != 10 {
		t.Errorf("%d problems:\n%s", len(got), strings.Join(got, "\n"))
	}
	if _, err := k.s.Transition(k.ctx, designer, v.ID, "submit"); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("submitted: %v", err)
	}
}

// A copy of a form asks its own questions; what it shows of the case it still shows.
func TestCopyOfFormHasOwnKeys(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	_, err := k.s.PutForm(k.ctx, designer, store.Form{Key: "one", Name: "One", Schema: map[string]any{
		"pages": []any{map[string]any{"key": "p1", "title": "P"}, map[string]any{"key": "p2", "title": "Q", "skipIf": `why == "why"`, "skip": map[string]any{"rules": []any{map[string]any{"field": "why", "op": "eq", "value": "why"}}}}},
		"sign":  []any{map[string]any{"label": "S", "field": "why"}},
		"fields": []any{
			map[string]any{"key": "why", "label": "Why", "type": "text"},
			map[string]any{"key": "from", "label": "From", "type": "date"},
			map[string]any{"key": "to", "label": "To", "type": "date", "notBefore": "=from", "visibleIf": `why != ""`, "page": "p2"},
			map[string]any{"key": "days", "label": "Days", "type": "number", "calc": "daysBetween(from, to)"},
			map[string]any{"key": "total", "label": "Total", "type": "money", "readOnly": true},
			map[string]any{"key": "agency", "label": "Agency", "type": "text", "same": true},
			map[string]any{"key": "byhand", "label": "By hand", "type": "text"},
		}}})
	k.ok(err)
	k.draft("p", flow(`<userTask id="a" cm:role="clerk"/>`), &store.CaseModel{Data: []store.DataField{{Key: "byhand", Label: "By hand", Type: "text"}}})
	c, err := k.s.CopyForm(k.ctx, designer, "one", "two", "Two")
	k.ok(err)
	want := `[["why2",null],["from2",null],["to2","why2 != \"\""],["days2","daysBetween(from2, to2)"],["total",null],["agency",null],["byhand",null]]`
	var got []any
	for _, f := range c.Schema["fields"].([]any) {
		m := f.(map[string]any)
		x := m["calc"]
		if x == nil {
			x = m["visibleIf"]
		}
		got = append(got, []any{m["key"], x})
	}
	if js(got) != js(jsonOf(t, want)) {
		t.Fatal(js(got))
	}
	pg := js(c.Schema["pages"])
	if to := c.Schema["fields"].([]any)[2].(map[string]any); to["notBefore"] != "=from2" || !strings.Contains(pg, `why2 == \"why\"`) || !strings.Contains(pg, `"field":"why2"`) || !strings.Contains(js(c.Schema["sign"]), `"why2"`) {
		t.Fatal(to, pg, js(c.Schema["sign"]))
	}
	if one, _ := k.s.S.GetForm(k.ctx, "one"); strings.Contains(js(one.Schema), "why2") {
		t.Fatal("the form it was copied from changed")
	}
}

// A date has an earliest and a latest day: today, a day, or another date.
func TestDatesInsideTheirLimits(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	at := time.Date(2027, 3, 10, 20, 0, 0, 0, time.UTC) // the 11th in Bangkok
	k.s.Now = func() time.Time { return at }
	k.form("f", `[{"key":"start","label":"Start","type":"date","notBefore":"today"},{"key":"end","label":"End","type":"date","notBefore":"=start","notAfter":"2027-12-31"},
	 {"key":"seen","label":"Seen","type":"date","notBefore":"today","readOnly":true},
	 {"key":"visits","label":"Visits","type":"table","columns":[{"key":"day","label":"Day","type":"date","notAfter":"=end"}]}]`)
	k.publish("p", flow(`<userTask id="a" cm:role="clerk" cm:form="f"/>`, `<userTask id="b" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(ann, "p", map[string]any{"seen": "2020-01-01"})
	rows := func(d string) []any { return []any{map[string]any{"day": d}} }
	for want, data := range map[string]map[string]any{
		"Start: must not be before":             {"start": "2027-03-10"},
		"End: must not be before Start, ":       {"start": "2027-05-01", "end": "2027-04-30"},
		"End: must not be after":                {"start": "2027-05-01", "end": "2028-01-01"},
		"Visits, row 1, Day: must not be after": {"start": "2027-05-01", "end": "2027-05-02", "visits": rows("2027-05-03")},
	} {
		if err := k.do(ann, c.ID, "a", data); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	good := map[string]any{"start": "2027-03-11", "end": "2027-03-11", "visits": rows("2027-03-11")}
	k.ok(k.do(ann, c.ID, "a", good))
	// what the case holds does not become wrong because a week went by
	at = at.AddDate(0, 0, 7)
	k.ok(k.do(ann, c.ID, "b", map[string]any{"start": "2027-03-11", "end": "2027-03-12"}))
	for _, bad := range []string{`{"key":"x","label":"X","type":"text","notBefore":"today"}`, `{"key":"x","label":"X","type":"date","notAfter":"soon"}`, `{"key":"x","label":"X","type":"date","notAfter":"=x"}`} {
		if _, err := k.s.PutForm(k.ctx, designer, store.Form{Key: "bad", Name: "Bad", Schema: map[string]any{"fields": []any{jsonOf(t, bad)}}}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

// A required column has to be filled in every row.
func TestRequiredColumns(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	k.form("f", `[{"key":"rows","label":"Rows","type":"table","columns":[{"key":"a","label":"A","type":"text","required":true},{"key":"b","label":"B","type":"text"}]}]`)
	k.publish("p", flow(`<userTask id="a" cm:role="clerk" cm:form="f"/>`), nil)
	c := k.start(ann, "p", nil)
	if err := k.do(ann, c.ID, "a", map[string]any{"rows": []any{map[string]any{"a": "x"}, map[string]any{"b": "y"}}}); err == nil || !strings.Contains(err.Error(), "Rows, row 2, A: required") {
		t.Fatal(err)
	}
	k.ok(k.do(ann, c.ID, "a", map[string]any{"rows": []any{map[string]any{"a": "x"}}}))
}

func jsonOf(t *testing.T, src string) (v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(src), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
