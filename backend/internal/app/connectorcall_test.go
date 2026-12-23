package app_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// remote is another system that writes down how it was called.
type remote struct {
	*httptest.Server
	path, query, kind, body, auth string
	calls                         int
}

func other(t *testing.T, answer func(r *remote, w http.ResponseWriter, q *http.Request)) *remote {
	x := &remote{}
	x.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		b, _ := io.ReadAll(q.Body)
		x.path, x.query, x.kind, x.body, x.auth = q.URL.EscapedPath(), q.URL.RawQuery, q.Header.Get("Content-Type"), string(b), q.Header.Get("Authorization")
		x.calls++
		answer(x, w, q)
	}))
	t.Cleanup(x.Close)
	return x
}

func says(v any) func(*remote, http.ResponseWriter, *http.Request) {
	return func(_ *remote, w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(v) }
}

func TestConnectorAddress(t *testing.T) {
	s, ctx, r := app.New(store.NewMemory(), nil, []byte("x")), context.Background(), other(t, says(map[string]any{"ok": true}))
	c := &store.Connector{Name: "A", Method: "GET", URL: r.URL + "/docs/${no}/lines?v=1", Query: map[string]string{"min": "amount", "q": `"ก ข&c"`, "none": "gone", "tag": "tags",
		"csv": `join(tags ?? [], ",")`, "csv0": `join(gone ?? [], ",")`, "at": `(day ?? "") == "" ? nil : day + "T00:00:00+07:00"`, "at0": `(gone ?? "") == "" ? nil : gone + "T00:00:00+07:00"`}}
	vars := map[string]any{"no": "12/2567?x=1", "amount": 1000000.0, "tags": []any{"a", "b"}, "day": "2026-12-23"}
	if _, err := s.CallConnector(ctx, c, vars, ""); err != nil {
		t.Fatal(err)
	}
	if r.path != "/docs/12%2F2567%3Fx=1/lines" || r.query != "v=1&at=2026-12-23T00%3A00%3A00%2B07%3A00&csv=a%2Cb&min=1000000&q=%E0%B8%81+%E0%B8%82%26c&tag=a&tag=b" {
		t.Fatalf("called %s ? %s", r.path, r.query)
	}
	for _, no := range []any{nil, "", ".."} { // never "all of them" or the folder above
		if _, err := s.CallConnector(ctx, c, map[string]any{"no": no}, ""); err == nil {
			t.Fatalf("called with %v in the address", no)
		}
	}
	if r.calls != 1 {
		t.Fatalf("%d calls", r.calls)
	}
}

func TestConnectorBodies(t *testing.T) {
	s, ctx, r := app.New(store.NewMemory(), nil, []byte("x")), context.Background(), other(t, says(map[string]any{}))
	c := &store.Connector{Name: "A", URL: r.URL, Nest: true, Body: map[string]string{"applicant.name": "name", "applicant.address.zip": "zip", "applicant.phone": "phone", "items": "lines", "kind": `"NEW"`},
		BodyTypes: map[string]string{"applicant.address.zip": "string", "items.qty": "integer"}, BodyRows: map[string]map[string]string{"items": {"code": "sku", "qty": "n"}}}
	vars := map[string]any{"name": "สมชาย", "zip": 10200.0, "lines": []any{map[string]any{"sku": "P1", "n": "3", "secretNote": "x"}}}
	if _, err := s.CallConnector(ctx, c, vars, ""); err != nil {
		t.Fatal(err)
	}
	if r.body != `{"applicant":{"address":{"zip":"10200"},"name":"สมชาย"},"items":[{"code":"P1","qty":3}],"kind":"NEW"}` {
		t.Fatal(r.body)
	}
	// without Nest a dot is part of the name and what is empty is sent, as before
	c = &store.Connector{Name: "A", URL: r.URL, Body: map[string]string{"a.b": "name", "c": "gone"}}
	s.CallConnector(ctx, c, vars, "")
	if r.body != `{"a.b":"สมชาย","c":null}` {
		t.Fatal(r.body)
	}
	c = &store.Connector{Name: "A", URL: r.URL, Form: true, Body: map[string]string{"amount": "amount", "name": "name", "gone": "gone"}}
	s.CallConnector(ctx, c, map[string]any{"name": "a b", "amount": 1250000.5}, "")
	if r.kind != "application/x-www-form-urlencoded" || r.body != "amount=1250000.5&name=a+b" {
		t.Fatal(r.kind, r.body)
	}
	c = &store.Connector{Name: "A", URL: r.URL, Nest: true, Body: map[string]string{"a": "name", "a.b": "name"}}
	if _, err := s.CallConnector(ctx, c, vars, ""); err == nil {
		t.Fatal("a value and a group of the same name")
	}
}

func TestConnectorToken(t *testing.T) {
	t.Setenv("CM_SECRET_GIVER", "s3cret/value")
	given, good := 0, ""
	r := other(t, func(r *remote, w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/token" {
			u, p, _ := q.BasicAuth()
			if u != "agency" || p != "s3cret%2Fvalue" || r.body != "grant_type=client_credentials&scope=read" {
				w.WriteHeader(401)
				return
			}
			given++
			good = "token-" + strings.Repeat("x", given)
			json.NewEncoder(w).Encode(map[string]any{"access_token": good, "expires_in": 3600})
			return
		}
		if r.auth != "Bearer "+good {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"heard": r.auth})
	})
	s, ctx := app.New(store.NewMemory(), nil, []byte("x")), context.Background()
	c := &store.Connector{Name: "A", Method: "GET", URL: r.URL + "/x", Response: map[string]string{"heard": "heard"},
		Auth: &store.ConnectorAuth{Kind: "oauth2", User: "agency", Secret: "giver", TokenURL: r.URL + "/token", Scope: "read"}}
	for range 3 {
		if _, err := s.CallConnector(ctx, c, nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	if given != 1 {
		t.Fatalf("%d tokens for three calls", given)
	}
	good = "taken back"
	if _, err := s.CallConnector(ctx, c, nil, ""); err != nil || given != 2 {
		t.Fatal(err, given)
	}
	// another organisation does not get the token of this one, nor its secret
	if _, err := s.CallConnector(store.WithTenant(ctx, "acme"), c, nil, ""); err == nil || !strings.Contains(err.Error(), "CM_SECRET_ACME__GIVER") {
		t.Fatal(err)
	}
	// what is shown of a call has neither token nor secret in it
	res, err := s.TestConnector(ctx, designer, "", c, nil)
	if b, _ := json.Marshal(res); err != nil || strings.Contains(string(b), good) || res.Output["heard"] != "Bearer •••" {
		t.Fatalf("%v %+v", err, res)
	}
	c.Query = map[string]string{"key": "${secret:giver}"}
	c.URL = "http://127.0.0.1:1/x"
	if _, err := s.CallConnector(ctx, c, nil, ""); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Fatal(err)
	}
	c.Auth = &store.ConnectorAuth{Kind: "basic", User: "agency", Secret: "giver"}
	c.URL = r.URL
	s.CallConnector(ctx, c, nil, "")
	if r.auth != "Basic YWdlbmN5OnMzY3JldC92YWx1ZQ==" {
		t.Fatal(r.auth)
	}
}

func TestConnectorAnswers(t *testing.T) {
	code := 200
	r := other(t, func(_ *remote, w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		if code == 200 {
			io.WriteString(w, `{"data":{"total":"1,250.50","at":"2026-12-22T18:30:00","lines":[{"p":{"code":"A"},"n":"2"},{"p":{"code":"B"},"n":3}]}}`)
		} else {
			io.WriteString(w, `{"error":{"text":"ไม่พบทะเบียน"}}`)
		}
	})
	s, ctx := app.New(store.NewMemory(), nil, []byte("x")), context.Background()
	c := &store.Connector{Name: "A", Method: "GET", URL: r.URL, Response: map[string]string{"total": "data.total", "lines": "data.lines", "lost": "data.nothing"},
		Rows:    map[string]map[string]string{"lines": {"sku": "p.code", "qty": "n"}},
		Refused: &store.ConnectorRefused{Field: "agreed", Answer: map[string]string{"why": "error.text"}}}
	res, err := s.CallConnector(ctx, c, nil, "")
	want := map[string]any{"total": "1,250.50", "lines": []any{map[string]any{"sku": "A", "qty": "2"}, map[string]any{"sku": "B", "qty": 3.0}}, "agreed": true, "why": nil}
	if err != nil || !reflect.DeepEqual(res.Output, want) || !reflect.DeepEqual(res.Unfound, []string{"lost"}) {
		t.Fatalf("%v %+v", err, res)
	}
	code = 404
	if res, err = s.CallConnector(ctx, c, nil, ""); err != nil || !res.Refused || !reflect.DeepEqual(res.Output, map[string]any{"agreed": false, "why": "ไม่พบทะเบียน"}) {
		t.Fatalf("%v %+v", err, res)
	}
	for _, code = range []int{401, 429, 500} { // no decision: tried again, then a person looks
		if _, err = s.CallConnector(ctx, c, nil, ""); err == nil {
			t.Fatal(code, "taken for a decision")
		}
	}
}

// A call that is sent on does not carry the keys to another host, and never
// goes to one nobody allowed.
func TestConnectorSentOn(t *testing.T) {
	t.Setenv("CM_SECRET_KEY", "s3cret")
	got := "not called"
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { got = q.Header.Get("X-Api-Key"); io.WriteString(w, "{}") }))
	defer there.Close()
	here := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { http.Redirect(w, q, there.URL, 302) }))
	defer here.Close()
	s := app.New(store.NewMemory(), nil, []byte("x"))
	c := &store.Connector{Name: "A", Method: "GET", URL: here.URL, Headers: map[string]string{"X-Api-Key": "${secret:key}"}}
	if _, err := s.CallConnector(context.Background(), c, nil, ""); err != nil || got != "" {
		t.Fatalf("%v, the key went along: %q", err, got)
	}
	got = "not called"
	t.Setenv("CM_CONNECTOR_ALLOW", "localhost")
	c.URL = strings.Replace(here.URL, "127.0.0.1", "localhost", 1)
	if _, err := s.CallConnector(context.Background(), c, nil, ""); err == nil || got != "not called" {
		t.Fatalf("%v, went to a host that is not allowed: %q", err, got)
	}
}

func TestConnectorSlow(t *testing.T) {
	done := make(chan bool)
	r := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	defer r.Close()
	defer close(done)
	s := app.New(store.NewMemory(), nil, []byte("x"))
	if _, err := s.CallConnector(context.Background(), &store.Connector{Name: "A", URL: r.URL, Timeout: 1}, nil, ""); err == nil || err.Error() != "connector A: no answer within 1 seconds" {
		t.Fatal(err)
	}
}
