package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func readSpec(t *testing.T, file string) *app.Spec {
	b, err := os.ReadFile("testdata/specs/" + file)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.ReadSpec(b, "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func opOf(t *testing.T, s *app.Spec, id string) app.SpecOp {
	i := slices.IndexFunc(s.Operations, func(o app.SpecOp) bool { return o.ID == id })
	if i < 0 {
		t.Fatalf("no %s in %+v", id, s.Operations)
	}
	return s.Operations[i]
}

// told writes fields on one line: path:type, ! when needed, its columns in brackets.
func told(fs []app.SpecField) string {
	var out []string
	for _, f := range fs {
		x := f.Path + ":" + f.Type
		if f.Required {
			x += "!"
		}
		if f.Joined {
			x += ","
		}
		if len(f.Enum) > 0 {
			x += "=" + strings.Join(f.Enum, "|")
		}
		if len(f.Items) > 0 {
			x += "[" + told(f.Items) + "]"
		}
		out = append(out, x)
	}
	return strings.Join(out, " ")
}

func TestSpecRead(t *testing.T) {
	is := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s\n got %s\nwant %s", what, got, want)
		}
	}
	s := readSpec(t, "registry-31.json")
	is("format", s.Format+" "+s.Version+" "+fmt.Sprint(len(s.Operations), len(s.Checksum)), "OpenAPI 3.1.0 2.4.0 3 64")
	get := opOf(t, s, "getLicense")
	is("server", get.Method+" "+get.Server+get.Path, "GET https://gateway.registry.example.go.th/api/v2/licenses/{licenseNo}")
	is("params", told(get.Params), "licenseNo:string! asOf:string include:list, X-Request-Channel:string!=WORKFLOW")
	is("label", get.Params[0].Label+" "+get.Name+" "+get.Group, "เลขที่ใบอนุญาต ตรวจสอบใบอนุญาต licenses")
	is("answer", told(get.Answer), "data.branches:list[code:string! staff:integer] data.expiresOn:string data.licenseNo:string data.status:string=ACTIVE|EXPIRED")
	is("errors", told(get.Errors)+fmt.Sprint(get.ErrorCodes), "detail:string status:integer title:string[401 404]")
	is("sign-in", fmt.Sprintf("%+v", get.Auth), "[{Kind:oauth2 In: Name: TokenURL:https://login.registry.example.go.th/oauth/token Scopes:[license.write]}]")
	post := opOf(t, s, "createLicense")
	// a group that is not needed asks for nothing, a person inside a person ends, what only the server writes is not sent
	is("body", told(post.Body), "applicant.citizenId:string! applicant.manager:object applicant.name:string! branches:list[code:string! staff:integer] capital:number kind:string!=NEW|RENEW startsOn:string")
	if up := opOf(t, s, "uploadScan"); up.Cannot != "multipart/form-data" || !up.Old {
		t.Errorf("%+v", up)
	}

	s = readSpec(t, "finance-30.json")
	post = opOf(t, s, "POST /orders")
	is("3.0 body", post.Server+told(post.Body), "amount:number! budgetYear:integer orderNo:string! payee.accountNo:string payee.bankCode:string")
	is("3.0 answer", told(post.Answer)+" / "+told(post.Errors), "accepted:boolean ref:string / message:string")
	is("the way that can be done", fmt.Sprintf("%+v", post.Auth), "[{Kind:bearer In: Name: TokenURL: Scopes:[]} {Kind:key In:header Name:X-Gateway-Key TokenURL: Scopes:[]}]")
	get = opOf(t, s, "listOrders")
	is("a list alone", told(get.Params)+" / "+told(get.Answer)+fmt.Sprint(len(get.Auth)), "year:integer! state:list / $:list[amount:number! budgetYear:integer orderNo:string! payee.accountNo:string payee.bankCode:string]0")

	s = readSpec(t, "population-20.json")
	post = opOf(t, s, "check")
	is("2.0", fmt.Sprint(post.Server, " ", post.Form, " ", told(post.Params), " / ", told(post.Body), " / ", told(post.Answer), " / ", told(post.Errors)),
		"https://pop.example.go.th:8443/svc true office:string! / pid:string! birthYear:integer / found:boolean fullName:string / code:string reason:string")
	is("2.0 sign-in", fmt.Sprintf("%+v", post.Auth), "[{Kind:oauth2 In: Name: TokenURL:https://pop.example.go.th/token Scopes:[check]}]")
	post = opOf(t, s, "report")
	is("2.0 body", fmt.Sprint(post.Form, told(post.Params), " / ", told(post.Body)), "falseoffice:string! years:list, / note:string total:number")
	is("2.0 two at once", fmt.Sprintf("%+v", post.Auth), "[{Kind:key In:query Name:api_key TokenURL: Scopes:[]} {Kind:basic In: Name: TokenURL: Scopes:[]}]")
}

// Descriptions made to harm are refused or cut off, and never take long.
func TestSpecHostile(t *testing.T) {
	doc := func(paths, schemas string) string {
		return `{"openapi":"3.0.0","info":{"title":"x"},"servers":[{"url":"https://x.example"}],"paths":{` + paths + `},"components":{"schemas":{` + schemas + `}}}`
	}
	op := func(path, schema string) string {
		return `"` + path + `":{"post":{"requestBody":{"content":{"application/json":{"schema":` + schema + `}}},"responses":{}}}`
	}
	laughs := `"a0":{"type":"object","properties":{"x":{"type":"string"}}}`
	for i := 1; i < 40; i++ {
		var ps []string
		for j := range 10 {
			ps = append(ps, fmt.Sprintf(`"p%d":{"$ref":"#/components/schemas/a%d"}`, j, i-1))
		}
		laughs += fmt.Sprintf(`,"a%d":{"type":"object","properties":{%s}}`, i, strings.Join(ps, ","))
	}
	var wide, many []string
	for i := range 60000 {
		wide = append(wide, fmt.Sprintf(`"f%d":{"type":"string"}`, i))
	}
	for i := range 3000 {
		many = append(many, op(fmt.Sprintf("/p%d", i), `{"$ref":"#/components/schemas/a39"}`))
	}
	for name, x := range map[string]struct {
		doc string
		bad string // part of the refusal; "" when it is read
	}{
		"deep":          {doc(op("/a", strings.Repeat(`{"items":`, 5000)+"{}"+strings.Repeat("}", 5000)), ""), "too deep"},
		"deep and open": {strings.Repeat("[", 4<<20), "too deep"},
		"parts":         {`{"openapi":"3.0.0","x":[` + strings.Repeat("0,", 1<<20) + `0]}`, "too many"},
		"large":         {strings.Repeat(" ", app.MaxSpec+1), "5 MB"},
		"empty":         {" ", "paste"},
		"yaml":          {"openapi: 3.0.0\npaths: {}", "not JSON"},
		"other":         {`{"hello":1}`, "not a description"},
		"nothing":       {doc("", ""), "no operation"},
		"circle":        {doc(op("/a", `{"$ref":"#/components/schemas/a"}`), `"a":{"$ref":"#/components/schemas/b"},"b":{"$ref":"#/components/schemas/a"}`), ""},
		"itself":        {doc(op("/a", `{"$ref":"#/components/schemas/a"}`), `"a":{"allOf":[{"$ref":"#/components/schemas/a"}],"properties":{"x":{"$ref":"#/components/schemas/a"}}}`), ""},
		"laughs":        {doc(strings.Join(many, ","), laughs), ""},
		"wide":          {doc(strings.Join(many, ","), `"a39":{"type":"object","properties":{`+strings.Join(wide, ",")+`}}`), ""},
		"outside":       {doc(op("/a", `{"$ref":"http://127.0.0.1:1/x.json"}`), ""), ""},
		"secret":        {doc(op("/a/${secret:db}", `{}`), ""), "no operation"},
		"kinds":         {`{"openapi":"3.0.0","paths":{"/a":{"get":{"parameters":{"x":1},"responses":[1],"security":"x","tags":5,"requestBody":[[]]}},"/b":7}}`, ""},
	} {
		start := time.Now()
		s, err := app.ReadSpec([]byte(x.doc), "")
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s took %v", name, took)
		}
		if x.bad == "" && err != nil || x.bad != "" && (err == nil || !strings.Contains(err.Error(), x.bad)) {
			t.Errorf("%s: %v", name, err)
		}
		if err == nil {
			if b, _ := json.Marshal(s); len(b) > 8<<20 || len(s.Operations) > 1000 {
				t.Errorf("%s: an answer of %d bytes, %d operations", name, len(b), len(s.Operations))
			}
		}
	}
	// what was cut from the long list is told when somebody asks for that one
	s, err := app.ReadSpec([]byte(doc(op("/a", `{"type":"object","properties":{`+strings.Join(wide[:200], ",")+`}}`), "")), "POST /a")
	if err != nil || len(s.Operations) != 1 || len(s.Operations[0].Body) != 200 || s.Operations[0].Cut {
		t.Fatal(err, s)
	}
}

// kept compares with a file that the tests of the web read too, so that both
// sides of the way from a description to a call are tried with the same thing.
func kept(t *testing.T, file string, v any) {
	t.Helper()
	b, _ := json.MarshalIndent(v, "", " ")
	b = append(b, '\n')
	if os.Getenv("CM_WRITE_TESTDATA") != "" {
		if err := os.WriteFile("testdata/specs/"+file, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if was, _ := os.ReadFile("testdata/specs/" + file); string(was) != string(b) {
		t.Errorf("%s is not what is read now; CM_WRITE_TESTDATA=1 writes it again", file)
	}
}

func TestSpecKept(t *testing.T) {
	for _, x := range []string{"registry-31", "finance-30", "population-20"} {
		kept(t, x+".read.json", readSpec(t, x+".json"))
	}
}

// The connector the page makes out of a description (frontend/test/specmatch.test.ts
// writes down the same one) works in a running case: signed in, the right
// request, the answer in the fields of the case, and a no goes its own way.
func TestSpecConnectorInFlow(t *testing.T) {
	b, err := os.ReadFile("testdata/specs/registry-31.connector.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CM_SECRET_REGISTRY_KEY", "s3cret")
	var got map[string]any
	says := 409
	r := other(t, func(r *remote, w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/oauth/token" {
			if u, p, _ := q.BasicAuth(); u != "workflow" || p != "s3cret" || !strings.Contains(r.body, "scope=license.write") {
				w.WriteHeader(401)
				return
			}
			io.WriteString(w, `{"access_token":"tk-1","token_type":"Bearer","expires_in":"600"}`)
			return
		}
		if q.Method != "POST" || q.URL.Path != "/api/v2/licenses" || r.auth != "Bearer tk-1" || r.kind != "application/json" || q.Header.Get("Idempotency-Key") == "" {
			w.WriteHeader(500)
			return
		}
		got = nil
		json.Unmarshal([]byte(r.body), &got)
		w.Header().Set("Content-Type", "application/json")
		if w.WriteHeader(says); says == 409 {
			io.WriteString(w, `{"title":"Conflict","detail":"มีใบอนุญาตอยู่แล้ว","status":409}`)
			return
		}
		io.WriteString(w, `{"data":{"licenseNo":"ท 12/2570","status":"ACTIVE","expiresOn":"2029-12-31T00:00:00+07:00","branches":[{"code":"B1","staff":"4"}]}}`)
	})
	var c store.Connector
	x := strings.NewReplacer("https://gateway.registry.example.go.th", r.URL, "https://login.registry.example.go.th", r.URL).Replace(string(b))
	if err := json.Unmarshal([]byte(x), &c); err != nil {
		t.Fatal(err)
	}

	ctx, s := context.Background(), app.New(newStore(t), nil, []byte("x"))
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "license", Name: "License"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "license", blank, "", 2027)
	if err != nil {
		t.Fatal(err)
	}
	f := func(key, kind string) store.DataField { return store.DataField{Key: key, Label: key, Type: kind} }
	branches := f("branches", "list")
	branches.Columns = []store.DataField{f("code", "text"), f("people", "number")}
	kind := f("kind", "enum")
	kind.Options = []store.Option{{Value: "NEW", Label: "New"}, {Value: "RENEW", Label: "Renew"}}
	m := &store.CaseModel{Connectors: []store.Connector{c}, Data: []store.DataField{f("citizenId", "text"), f("fullName", "text"), kind, f("capital", "money"), f("startsOn", "date"), branches,
		f("licenseNo", "text"), f("expiresOn", "date"), f("agreed", "boolean"), f("why", "text")}}
	if _, err := s.PutModel(ctx, designer, v.ID, m); err != nil {
		t.Fatal(err)
	}
	l := &store.Lifecycle{Stages: []store.LCStage{{Key: "ask", Name: "Ask", Kind: "primary", Steps: []store.LCStep{
		{Key: "fill", Name: "Fill in", Kind: "task", Role: "clerk"},
		{Key: "register", Name: "Register", Kind: "automation", Connector: c.Key},
		{Key: "fix", Name: "Look at the no", Kind: "task", Role: "clerk", When: "agreed == false"},
		{Key: "check", Name: "Check", Kind: "task", Role: "clerk"}}},
		{Key: "done", Name: "Done", Kind: "resolution"}}}
	if _, warn, err := s.SaveLifecycle(ctx, designer, v.ID, l); err != nil {
		t.Fatal(err, warn)
	}
	publish(t, s, ctx, v.ID)
	run := func() (*store.Case, string) {
		c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "license", FiscalYear: 2027})
		if err != nil {
			t.Fatal(err)
		}
		do(t, s, ctx, clerk, c.ID, "fill", map[string]any{"citizenId": "1234567890121", "fullName": "สมหญิง ใจดี", "kind": "NEW", "capital": 1000000.0,
			"branches": []any{map[string]any{"code": "B1", "people": 4.0}}})
		c, _ = s.S.GetCase(ctx, c.ID)
		w := inbox(t, s, ctx, clerk, c.ID)
		if len(w) != 1 {
			open, _ := s.S.ListIncidents(ctx, store.IncidentOpen, c.ID)
			t.Fatalf("work %v incidents %+v vars %v", w, open, c.Instance.Vars)
		}
		return c, w[0].Node
	}
	k, at := run()
	want := map[string]any{"kind": "NEW", "capital": 1000000.0, "applicant": map[string]any{"citizenId": "1234567890121", "name": "สมหญิง ใจดี"}, "branches": []any{map[string]any{"code": "B1", "staff": 4.0}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sent %v", got)
	}
	if at != "fix" || k.Instance.Vars["agreed"] != false || k.Instance.Vars["why"] != "มีใบอนุญาตอยู่แล้ว" {
		t.Fatalf("after a no: %s %v", at, k.Instance.Vars)
	}
	says = 201
	k, at = run()
	x1 := k.Instance.Vars
	if at != "check" || x1["agreed"] != true || x1["licenseNo"] != "ท 12/2570" || x1["expiresOn"] != "2029-12-31" || !reflect.DeepEqual(x1["branches"], []any{map[string]any{"code": "B1", "people": 4.0}}) {
		t.Fatalf("after a yes: %s %v", at, x1)
	}
}

// What a builder says about tries counts: after the last one a person is asked.
func TestConnectorTries(t *testing.T) {
	r := other(t, func(_ *remote, w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	ctx, s := context.Background(), app.New(newStore(t), nil, []byte("x"))
	s.CreateProcess(ctx, designer, store.ProcessDef{Key: "tries", Name: "Tries"})
	v, _, err := s.CreateDraft(ctx, designer, "tries", blank, "", 2027)
	if err != nil {
		t.Fatal(err)
	}
	m := &store.CaseModel{Connectors: []store.Connector{{Key: "down", Name: "Down", URL: r.URL, Retries: 1}}}
	if _, err := s.PutModel(ctx, designer, v.ID, m); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SaveLifecycle(ctx, designer, v.ID, &store.Lifecycle{Stages: []store.LCStage{{Key: "a", Name: "A", Kind: "primary", Steps: []store.LCStep{
		{Key: "go", Name: "Go", Kind: "task", Role: "clerk"}, {Key: "call", Name: "Call", Kind: "automation", Connector: "down"}}}, {Key: "done", Name: "Done", Kind: "resolution"}}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "tries", FiscalYear: 2027})
	if err != nil {
		t.Fatal(err)
	}
	do(t, s, ctx, clerk, c.ID, "go", nil)
	if open, _ := s.S.ListIncidents(ctx, store.IncidentOpen, c.ID); len(open) != 1 || r.calls != 1 {
		t.Fatalf("%d incidents after %d calls", len(open), r.calls)
	}
}
