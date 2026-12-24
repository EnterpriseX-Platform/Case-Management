package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// side is the other side: what it answers, what it heard, and how often.
type side struct {
	*httptest.Server
	reads, writes atomic.Int32
	read, write   http.HandlerFunc
	path, query   string // of the last call
	head          http.Header
	body          string
}

func serve(t *testing.T) *side {
	t.Helper()
	s := &side{}
	s.Server = httptest.NewServer(http.HandlerFunc(s.hear))
	t.Cleanup(s.Close)
	return s
}

func (s *side) hear(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	s.path, s.query, s.head, s.body = r.URL.EscapedPath(), r.URL.RawQuery, r.Header, string(b)
	if r.Method == http.MethodGet {
		s.reads.Add(1)
		s.read(w, r)
		return
	}
	s.writes.Add(1)
	s.write(w, r)
}

func says(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func link(t *testing.T, address string) *connect.Link {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	allow := "127.0.0.0/8:" + u.Port()
	if u.Scheme == "http" {
		allow += ";plain"
	}
	g, err := connect.NewGuard(allow, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &connect.Link{Pool: t.Name(), Guard: g, KB: 64, Together: 4, Secret: "s3cret",
		Place: connect.Place{Kind: "rest", Base: address, Auth: "bearer"}}
}

func soon(t *testing.T, d time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func loans() *connect.Table {
	return &connect.Table{Object: "/loans", ID: []string{"id"}, Columns: []connect.Column{
		{Key: "id", At: []string{"id"}, Type: "text", Found: connect.Found{Type: "string"}},
		{Key: "unit", At: []string{"unit"}, Type: "text", Found: connect.Found{Type: "string"}},
		{Key: "name", At: []string{"borrower", "name"}, Type: "text", Found: connect.Found{Type: "string"}},
		{Key: "sum", At: []string{"sum"}, Type: "money", Found: connect.Found{Type: "number"}},
		{Key: "due", At: []string{"due"}, Type: "date", Found: connect.Found{Type: "string"}},
		{Key: "seen", At: []string{"seen"}, Type: "time", Found: connect.Found{Type: "string", Zone: true}},
		{Key: "open", At: []string{"open"}, Type: "yesno", Found: connect.Found{Type: "boolean"}},
	}}
}

func ptr(s string) *string { return &s }

func text(v *string) string {
	if v == nil {
		return "-"
	}
	return *v
}

func codeOf(err error) string {
	var f *connect.Fault
	if errors.As(err, &f) {
		return strings.TrimSpace(string(f.Kind) + " " + f.Code)
	}
	if err != nil {
		return "error: " + err.Error()
	}
	return ""
}

func keysOf(p *connect.Page) string {
	var out []string
	for _, r := range p.Rows {
		out = append(out, strings.Join(r.Key, "/"))
	}
	return strings.Join(out, " ")
}

func own(unit string) connect.Cond {
	return connect.Any{connect.All{connect.Test{Column: "unit", Op: "eq", Values: []string{unit}}}}
}

const three = `{"items":[
 {"id":"a","unit":"N","borrower":{"name":"Cam 100%"},"sum":10.50,"due":"2026-03-01","seen":"2026-01-01T07:00:00+07:00","open":true},
 {"id":"b","unit":"N","borrower":{"name":"dan"},"sum":9,"due":null,"open":false},
 {"id":"c","unit":"S","borrower":null,"sum":1234567890123456789,"due":"","open":true}]}`

func TestListWhole(t *testing.T) {
	s := serve(t)
	s.read = says(200, three)
	d, l := New(), link(t, s.URL+"/v1/")
	call := &connect.Call{Method: "GET", Path: "/loans", Rows: []string{"items"}, Params: []connect.Param{{Name: "notify", Take: "fixed", Value: "no&x=1"}}}
	test := func(c, op string, v ...string) connect.Test { return connect.Test{Column: c, Op: op, Values: v} }
	for _, c := range []struct {
		name string
		ask  connect.Ask
		want string
	}{
		{"all", connect.Ask{Rows: connect.All{}}, "a b c"},
		{"none", connect.Ask{Rows: connect.Any{}}, ""},
		{"rules", connect.Ask{Rows: own("N")}, "a b"},
		{"two rules", connect.Ask{Rows: connect.Any{own("S"), test("name", "contains", "CAM")}}, "a c"},
		{"where", connect.Ask{Rows: own("N"), Where: []connect.Test{test("open", "eq", "true")}}, "a"},
		{"numbers", connect.Ask{Rows: connect.All{}, Filter: []connect.Test{test("sum", "gte", "9.0")}, Sort: "sum"}, "b a c"},
		{"same number", connect.Ask{Rows: connect.All{}, Filter: []connect.Test{test("sum", "eq", "10.5")}}, "a"},
		{"down, none last", connect.Ask{Rows: connect.All{}, Sort: "due", Desc: true}, "a b c"},
		{"empty", connect.Ask{Rows: connect.All{}, Filter: []connect.Test{test("due", "empty")}}, "b c"},
		{"not this one", connect.Ask{Rows: connect.All{}, Filter: []connect.Test{test("name", "ne", "dan")}}, "a c"},
		{"moment", connect.Ask{Rows: connect.All{}, Filter: []connect.Test{test("seen", "eq", "2026-01-01T00:00:00Z")}}, "a"},
		{"search", connect.Ask{Rows: connect.All{}, Q: "0%", Find: []string{"name"}}, "a"},
	} {
		c.ask.Call, c.ask.Page, c.ask.Size, c.ask.Columns = call, 1, 10, []string{"id", "sum"}
		p, err := d.List(soon(t, 5*time.Second), l, loans(), &c.ask)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if keysOf(p) != c.want || p.Total != len(p.Rows) || p.How != "exact" || p.More {
			t.Errorf("%s: %q, %d %s, not %q", c.name, keysOf(p), p.Total, p.How, c.want)
		}
	}
	if s.path != "/v1/loans" || s.query != "notify=no%26x%3D1" || s.head.Get("Authorization") != "Bearer s3cret" {
		t.Errorf("called %s?%s", s.path, s.query)
	}
	p, err := d.List(soon(t, 5*time.Second), l, loans(), &connect.Ask{Call: call, Rows: connect.All{}, Page: 2, Size: 1, Columns: []string{"sum", "seen", "due", "name"}})
	if err != nil || keysOf(p) != "b" || !p.More || p.Total != 3 || len(p.Rows[0].Cells) != 4 {
		t.Fatalf("second page: %+v %v", p, err)
	}
	p, _ = d.List(soon(t, 5*time.Second), l, loans(), &connect.Ask{Call: call, Rows: own("S"), Page: 1, Size: 5, Columns: []string{"sum", "due", "name"}})
	if c := p.Rows[0].Cells; text(c["sum"]) != "1234567890123456789" || c["due"] != nil || c["name"] != nil {
		t.Errorf("cells: %v %v %v", text(c["sum"]), text(c["due"]), text(c["name"]))
	}
	n := s.reads.Load()
	for _, a := range []connect.Ask{{}, {Rows: connect.All{test("gone", "eq", "1")}}, {Rows: connect.All{test("unit", "like", "1")}}, {Rows: connect.All{test("unit", "eq")}}} {
		a.Call, a.Page, a.Size = call, 1, 5
		if _, err := d.List(soon(t, 5*time.Second), l, loans(), &a); err == nil {
			t.Errorf("%+v gave rows", a.Rows)
		}
	}
	if s.reads.Load() != n {
		t.Error("a mistake in the rules was seen only after the call")
	}
}

func TestListPaged(t *testing.T) {
	s := serve(t)
	d, l := New(), link(t, s.URL)
	s.read = says(200, `{"n":"41","items":[{"id":"a","unit":"N"},{"id":"b","unit":"N"}]}`)
	call := &connect.Call{Method: "GET", Path: "/loans", Rows: []string{"items"}, Total: []string{"n"}, Paging: "offset", Params: []connect.Param{
		{Name: "off", Take: "offset"}, {Name: "n", Take: "size"}, {Name: "unit", Take: "is", Column: "unit"},
		{Name: "in", Take: "is", Column: "name", Many: true}, {Name: "after", Take: "from", Column: "due"},
		{Name: "by", Take: "sort"}, {Name: "way", Take: "direction"}, {Name: "find", Take: "q"}}}
	ask := &connect.Ask{Call: call, Rows: own("N"), Page: 3, Size: 2, Columns: []string{"id"}, Sort: "name", Desc: true, Q: "a&b",
		Filter: []connect.Test{{Column: "due", Op: "gte", Values: []string{"2026-01-01"}}}}
	p, err := d.List(soon(t, 5*time.Second), l, loans(), ask)
	if err != nil {
		t.Fatal(err)
	}
	if want := "off=4&n=2&unit=N&after=2026-01-01&by=borrower.name&way=desc&find=a%26b"; s.query != want {
		t.Errorf("%s, not %s", s.query, want)
	}
	if keysOf(p) != "a b" || p.Total != 41 || p.How != "exact" || !p.More {
		t.Errorf("%+v", p)
	}

	// it does not keep to the rule: nothing of it is given
	s.read = says(200, `{"items":[{"id":"a","unit":"N"},{"id":"b","unit":"S"}]}`)
	if p, err := d.List(soon(t, 5*time.Second), l, loans(), ask); p != nil || codeOf(err) != "broken rows-ignored" {
		t.Errorf("a row outside the rules: %v", err)
	}
	// the person asks for what the rules never give: no call
	n := s.reads.Load()
	ask.Filter = []connect.Test{{Column: "unit", Op: "eq", Values: []string{"S"}}}
	if p, err := d.List(soon(t, 5*time.Second), l, loans(), ask); err != nil || len(p.Rows) != 0 || s.reads.Load() != n {
		t.Errorf("another unit: %v", err)
	}
	ask.Filter = []connect.Test{{Column: "sum", Op: "eq", Values: []string{"1"}}}
	if _, err := d.List(soon(t, 5*time.Second), l, loans(), ask); err == nil {
		t.Error("a filter without a parameter was dropped")
	}

	// several rules on one column go out together, others are only tested
	s.read = says(200, `{"items":[]}`)
	call.Params[2].Many = true
	ask = &connect.Ask{Call: call, Rows: connect.Any{own("N"), own("S")}, Page: 1, Size: 2, Columns: []string{"id"}}
	if _, err := d.List(soon(t, 5*time.Second), l, loans(), ask); err != nil || s.query != "off=0&n=2&unit=N%2CS" {
		t.Errorf("two units: %s %v", s.query, err)
	}
	ask.Rows = connect.Any{own("N"), connect.All{}}
	if _, err := d.List(soon(t, 5*time.Second), l, loans(), ask); err != nil || s.query != "off=0&n=2" {
		t.Errorf("one rule for all rows: %s %v", s.query, err)
	}
}

func TestReadAnswers(t *testing.T) {
	s := serve(t)
	d, l := New(), link(t, s.URL)
	open := &connect.Call{Method: "GET", Path: "/loans/{id}", One: []string{"data"}, Etag: true}
	ask := &connect.Ask{Call: open, Rows: own("N"), Key: []string{"a"}, Columns: []string{"id", "name"}}
	for _, c := range []struct {
		status     int
		body, code string
	}{
		{200, `{"data":{"id":"a","unit":"N","borrower":{"name":"x"}}}`, ""},
		{200, `{"data":{"unit":"N"}}`, ""}, // does not tell its key
		{200, `{"data":{"id":"a","unit":"S"}}`, "gone"},
		{200, `{"data":{"id":"a"}}`, "gone"},
		{200, `{"data":{"id":"b","unit":"N"}}`, "broken rows-ignored"},
		{200, `{"data":null}`, "gone"},
		{200, `{"data":[1]}`, "broken other-shape"},
		{200, `{"data":{"id":"a","unit":"N","borrower":{"name":{"secret":"1"}}}}`, "broken other-shape"},
		{200, `{"data":{"id":"a","unit":"N","borrower":"x"}}`, "broken other-shape"},
		{200, `<html>`, "broken other-shape"},
		{200, `{"data":{"id":"a","unit":"N"}} {}`, "broken other-shape"},
		{200, `{"data":{"id":"a","unit":"N","x":"` + strings.Repeat("x", 70000) + `"}}`, "refused too-large"},
		{404, ``, "gone"}, {401, ``, "broken sign-in"}, {403, ``, "broken sign-in"}, {429, ``, "busy"}, {503, ``, "down"}, {302, ``, "broken other-shape"},
	} {
		s.read = says(c.status, c.body)
		if _, err := d.Open(soon(t, 5*time.Second), l, loans(), ask); codeOf(err) != c.code {
			t.Errorf("%d %.60s: %q, not %q", c.status, c.body, codeOf(err), c.code)
		}
	}
	for tag, want := range map[string]string{`"7"`: `"7"`, `W/"7"`: "", "7": ""} {
		s.read = func(w http.ResponseWriter, _ *http.Request) {
			w.Header()["Etag"] = []string{tag}
			_, _ = io.WriteString(w, `{"data":{"id":"a","unit":"N"}}`)
		}
		if r, err := d.Open(soon(t, 5*time.Second), l, loans(), ask); err != nil || r.Etag != want {
			t.Errorf("tag %s: %v", tag, err)
		}
	}

	// too slow, and called off
	s.read = func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	if _, err := d.Open(soon(t, 200*time.Millisecond), l, loans(), ask); codeOf(err) != "slow" {
		t.Errorf("slow: %v", err)
	}
	ctx, cancel := context.WithCancel(soon(t, 5*time.Second))
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := d.Open(ctx, l, loans(), ask); !errors.Is(err, context.Canceled) {
		t.Errorf("called off: %v", err)
	}
	s.CloseClientConnections()
	s.Close()
	if _, err := d.Open(soon(t, 5*time.Second), l, loans(), ask); codeOf(err) != "down connect" {
		t.Errorf("nobody there: %v", err)
	}
}

// values stay where they stand in an address
func TestAddresses(t *testing.T) {
	s := serve(t)
	s.read = says(404, "")
	d, l := New(), link(t, s.URL+"/v1")
	open := &connect.Call{Method: "GET", Path: "/loans/{id}/now"}
	for key, want := range map[string]string{
		"a/b":     "/v1/loans/a%2Fb/now",
		"../x":    "", // a proxy may make a way of it
		`a\..`:    "",
		"a/./b":   "",
		"a/..b":   "/v1/loans/a%2F..b/now",
		"..;/x":   "", // nor of this
		"a/.;v=1": "",
		"..;":     "",
		"a;b":     "/v1/loans/a%3Bb/now",
		"?x=1":    "/v1/loans/%3Fx=1/now",
		"#x":      "/v1/loans/%23x/now",
		"%2e%2e":  "/v1/loans/%252e%252e/now",
		"{id}":    "/v1/loans/%7Bid%7D/now",
		`a\b`:     "/v1/loans/a%5Cb/now",
		"กข":      "/v1/loans/%E0%B8%81%E0%B8%82/now",
		".":       "",
		"..":      "",
		"":        "",
		"a\r\nb":  "",
		"a\x00b":  "",
		"\xff":    "",
		"a\u0085": "",
	} {
		n := s.reads.Load()
		_, err := d.Open(soon(t, 5*time.Second), l, loans(), &connect.Ask{Call: open, Rows: connect.All{}, Key: []string{key}})
		if codeOf(err) != "gone" {
			t.Errorf("%q: %v", key, err)
		}
		if came := s.reads.Load() > n; came != (want != "") || came && (s.path != want || s.query != "") {
			t.Errorf("%q came as %s?%s, not %s", key, s.path, s.query, want)
		}
	}
	n := s.reads.Load()
	for _, path := range []string{"", "loans", "/loans/../x", "/loans/./x", "/loans//x", "/loans?x=1", "/loans#x", `/loans\x`, "/loans/{unit}"} {
		open.Path = path
		if _, err := d.Open(soon(t, 5*time.Second), l, loans(), &connect.Ask{Call: open, Rows: connect.All{}, Key: []string{"a"}}); err == nil || codeOf(err) == "gone" {
			t.Errorf("path %q: %v", path, err)
		}
	}
	open.Path = "/loans/{id}"
	for _, b := range []string{"ftp://127.0.0.1", "http://u:p@127.0.0.1", "http://127.0.0.1/?x", "http://127.0.0.1/#x", "http://127.0.0.1/#", "127.0.0.1", "", "http:127.0.0.1"} {
		l.Place.Base = b
		if _, err := d.Open(soon(t, 5*time.Second), l, loans(), &connect.Ask{Call: open, Rows: connect.All{}, Key: []string{"a"}}); codeOf(err) != "closed allow" {
			t.Errorf("base %q: %v", b, err)
		}
	}
	if s.reads.Load() != n {
		t.Error("a wrong address was called")
	}
}

func TestWayOut(t *testing.T) {
	other := serve(t)
	other.read = says(200, `{}`)
	s := serve(t)
	s.read = func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) }
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(k, other.URL)
	}
	d, l := New(), link(t, s.URL)
	ask := &connect.Ask{Call: &connect.Call{Path: "/loans/{id}"}, Rows: connect.All{}, Key: []string{"a"}}
	if _, err := d.Open(soon(t, 5*time.Second), l, loans(), ask); codeOf(err) != "broken other-shape" || s.reads.Load() != 1 {
		t.Errorf("a redirect: %v", err)
	}
	l.Guard, l.Pool = nil, "closed"
	if _, err := d.Open(soon(t, 5*time.Second), l, loans(), ask); codeOf(err) != "closed allow" {
		t.Errorf("no guard: %v", err)
	}
	// http needs ";plain"
	l = link(t, s.URL)
	l.Pool = "plain"
	l.Guard, _ = connect.NewGuard("127.0.0.0/8:"+strconv.Itoa(s.Listener.Addr().(*net.TCPAddr).Port), nil)
	if r := d.Test(soon(t, 5*time.Second), l); r.OK || r.Step != "allow" || r.Code != "allow" {
		t.Errorf("plain: %+v", r)
	}
	if other.reads.Load() != 0 || s.reads.Load() != 1 {
		t.Error("somebody was called who should not be")
	}
}

func TestTLS(t *testing.T) {
	s := &side{read: says(200, `{"id":"a"}`), write: says(200, `{}`)}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.hear))
	t.Cleanup(s.Close)
	d, l := New(), link(t, s.URL)
	if r := d.Test(soon(t, 5*time.Second), l); r.OK || r.Step != "tls" {
		t.Errorf("a certificate of nobody: %+v", r)
	}
	w := &connect.Change{Does: "add", Call: &connect.Call{Method: "POST", Path: "/loans"}, Rows: connect.All{}, Values: map[string]*string{"id": ptr("a")}}
	if _, err := d.Write(soon(t, 5*time.Second), l, loans(), w, never(t)); codeOf(err) != "down tls" {
		t.Errorf("a write to it: %v", err)
	}
	l.Place.CA = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}))
	if r := d.Test(soon(t, 5*time.Second), l); !r.OK {
		t.Errorf("its own authority: %+v", r)
	}
	if _, err := d.Write(soon(t, 5*time.Second), l, loans(), w, once(new(int))); err != nil || s.writes.Load() != 1 {
		t.Errorf("a write with it: %v", err)
	}
	l.Place.CA = "nonsense"
	if r := d.Test(soon(t, 5*time.Second), l); r.OK || r.Step != "tls" {
		t.Errorf("an authority that is none: %+v", r)
	}
}

func TestReport(t *testing.T) {
	s := serve(t)
	d, l := New(), link(t, s.URL)
	for status, step := range map[int]string{200: "", 404: "", 500: "", 401: "sign-in", 403: "sign-in"} {
		s.read = says(status, "x")
		if r := d.Test(soon(t, 5*time.Second), l); r.OK != (step == "") || r.Step != step || r.Notes == nil {
			t.Errorf("%d: %+v", status, r)
		}
	}
	for auth, want := range map[string]string{"": "", "bearer": "Bearer s3cret", "basic": "Basic dTpzM2NyZXQ=", "header": ""} {
		l.Place.Auth, l.Place.User, l.Place.Header = auth, "u", "X-Key"
		s.read = says(200, "")
		if r := d.Test(soon(t, 5*time.Second), l); !r.OK || s.head.Get("Authorization") != want || (s.head.Get("X-Key") != "") != (auth == "header") {
			t.Errorf("%s: %+v", auth, s.head)
		}
	}
	s.Close()
	if r := d.Test(soon(t, 5*time.Second), l); r.Step != "connect" || r.Code != "connect" {
		t.Errorf("nobody there: %+v", r)
	}
}

// ---- Writing ----

func never(t *testing.T) func([]byte) error {
	return func([]byte) error { t.Error("it was sent"); return nil }
}

func once(n *int) func([]byte) error {
	return func([]byte) error { *n++; return nil }
}

// whatever happens after it went out, it goes out once
func TestWriteOnce(t *testing.T) {
	s := serve(t)
	s.read = says(200, `{"id":"a","unit":"N","sum":5}`)
	hijack := func(before string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			_, _ = io.WriteString(c, before)
			c.Close()
		}
	}
	for _, c := range []struct {
		name  string
		write http.HandlerFunc
		code  string
	}{
		{"good", says(200, `{}`), ""},
		{"no body", says(204, ``), ""},
		{"saved, then 500", says(500, `{}`), "unknown"},
		{"saved, then 503", says(503, ``), "unknown"},
		{"408", says(408, ``), "unknown"},
		{"cut", hijack(""), "unknown"},
		{"cut in the answer", hijack("HTTP/1.1 200 OK\r\nContent-Length: 50\r\n\r\n{"), "unknown"},
		{"no JSON", says(200, `<html>`), "unknown"},
		{"too much", says(200, `{"x":"`+strings.Repeat("x", 70000)+`"}`), "unknown"},
		{"late", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, "unknown"},
		{"redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/x", 307) }, "unknown"},
		{"401", says(401, ``), "broken sign-in"},
		{"403", says(403, ``), "broken sign-in"},
		{"429", says(429, ``), "busy"},
		{"400", says(400, `x`), "refused not-allowed"},
		{"422, too much", says(422, strings.Repeat("x", 70000)), "refused not-allowed"},
		{"404", says(404, ``), "gone"},
		{"409", says(409, ``), "refused not-allowed"},
	} {
		s.write = c.write
		for _, key := range []string{"", "Idempotency-Key"} {
			d, l := New(), link(t, s.URL)
			before, n := s.writes.Load(), 0
			_, err := d.Write(soon(t, 700*time.Millisecond), l, loans(), &connect.Change{Does: "change", Key: []string{"a"}, Rows: own("N"), Once: "r-1",
				Open: &connect.Call{Path: "/loans/{id}"}, Call: &connect.Call{Method: "PUT", Path: "/loans/{id}", Once: key},
				Values: map[string]*string{"sum": ptr("6")}, Back: &connect.Back{Columns: []string{"sum"}}}, once(&n))
			if codeOf(err) != c.code || n != 1 || s.writes.Load() != before+1 {
				t.Errorf("%s: %q, not %q; sent %d times, came %d times", c.name, codeOf(err), c.code, n, s.writes.Load()-before)
			}
			if key != "" && s.writes.Load() > before && s.head.Get(key) != "r-1" && c.code != "gone" && c.code != "refused not-allowed" {
				t.Errorf("%s: without its number", c.name)
			}
			d.Close()
		}
	}
	if n := s.writes.Load(); n != 36 {
		t.Errorf("%d writes came, not 36", n)
	}

	// nobody there, and we take it back
	d, l := New(), link(t, s.URL)
	add := &connect.Change{Does: "add", Rows: connect.All{}, Call: &connect.Call{Method: "POST", Path: "/loans"}, Values: map[string]*string{"id": ptr("z")}}
	mine := errors.New("no longer")
	if _, err := d.Write(soon(t, time.Second), l, loans(), add, func([]byte) error { return mine }); !errors.Is(err, mine) {
		t.Errorf("taken back: %v", err)
	}
	if s.writes.Load() != 36 {
		t.Error("a write went out that was taken back")
	}
	s.Close()
	if _, err := d.Write(soon(t, time.Second), l, loans(), add, never(t)); codeOf(err) != "down connect" {
		t.Errorf("nobody there: %v", err)
	}
	if fate, err := d.Settle(soon(t, time.Second), l, nil); fate != connect.CannotSay || err != nil {
		t.Error("settle says more than it can")
	}
}

// 3 of 30 fields are changed, the other 27 come back as they were
func TestWriteWhole(t *testing.T) {
	s := serve(t)
	rec := map[string]any{"id": "a", "unit": "N", "sum": json.Number("1.50"), "due": "2026-01-01", "borrower": map[string]any{"name": "x", "no": json.Number("1234567890123456789")}}
	for i := range 25 {
		rec[fmt.Sprintf("f%d", i)] = json.Number(fmt.Sprintf("900719925474099%d.10", i))
	}
	rec["f0"], rec["f1"], rec["f2"] = nil, []any{json.Number("1"), "<&>"}, true
	in, err := encode(map[string]any{"data": rec})
	if err != nil {
		t.Fatal(err)
	}
	s.read, s.write = says(200, string(in)), says(200, `{}`)
	d, l := New(), link(t, s.URL)
	n := 0
	w := &connect.Change{Does: "change", Key: []string{"a"}, Rows: own("N"), Open: &connect.Call{Path: "/loans/{id}", One: []string{"data"}},
		Call:   &connect.Call{Method: "PUT", Path: "/loans/{id}", Whole: true, Into: []string{"data"}},
		Values: map[string]*string{"sum": ptr("12345678901234567.89"), "due": nil, "unit": ptr("N")}, Set: map[string]*string{"name": ptr("y")}}
	if _, err := d.Write(soon(t, 5*time.Second), l, loans(), w, once(&n)); err != nil || n != 1 {
		t.Fatal(err)
	}
	rec["sum"], rec["due"] = json.Number("12345678901234567.89"), nil
	rec["borrower"].(map[string]any)["name"] = "y"
	if want, _ := encode(map[string]any{"data": rec}); s.body != string(want) {
		t.Errorf("went out:\n%s\nnot\n%s", s.body, want)
	}

	// the same without Whole: only what differs, and Set
	w.Call = &connect.Call{Method: "PATCH", Path: "/loans/{id}"}
	if _, err := d.Write(soon(t, 5*time.Second), l, loans(), w, once(&n)); err != nil || s.body != `{"borrower":{"name":"y"},"due":null,"sum":12345678901234567.89}` {
		t.Errorf("%s %v", s.body, err)
	}
	// nothing differs: nothing goes out
	w.Set, w.Values = nil, map[string]*string{"sum": ptr("1.5"), "unit": ptr("N")}
	if _, err := d.Write(soon(t, 5*time.Second), l, loans(), w, never(t)); err != nil {
		t.Error(err)
	}
	// an action without values is still one
	w.Values, w.Call = nil, &connect.Call{Method: "POST", Path: "/loans/{id}/close", Params: []connect.Param{{Name: "notify", Take: "fixed", Value: "no"}}}
	if _, err := d.Write(soon(t, 5*time.Second), l, loans(), w, once(&n)); err != nil || s.path != "/loans/a/close" || s.query != "notify=no" || s.body != "" {
		t.Errorf("%s?%s %q %v", s.path, s.query, s.body, err)
	}
}

func TestWriteRules(t *testing.T) {
	s := serve(t)
	s.read = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"2"`)
		_, _ = io.WriteString(w, `{"id":"a","unit":"N","sum":5,"open":true}`)
	}
	s.write = says(200, `{"id":"a","unit":"N","sum":6.0,"open":true}`)
	d, l := New(), link(t, s.URL)
	change := func(edit func(w *connect.Change)) (*connect.Row, error, int) {
		n := 0
		w := &connect.Change{Does: "change", Key: []string{"a"}, Rows: own("N"), Open: &connect.Call{Path: "/loans/{id}", Etag: true},
			Call: &connect.Call{Method: "PATCH", Path: "/loans/{id}", Etag: true}, Values: map[string]*string{"sum": ptr("6")}, Back: &connect.Back{Columns: []string{"sum"}}}
		edit(w)
		row, err := d.Write(soon(t, 5*time.Second), l, loans(), w, once(&n))
		return row, err, n
	}
	differ := func(now *connect.Row) []string {
		if text(now.Cells["sum"]) != "4" || now.Etag != `"1"` {
			return []string{"sum"}
		}
		return nil
	}
	for _, c := range []struct {
		name, code string
		edit       func(w *connect.Change)
	}{
		{"another unit", "gone", func(w *connect.Change) { w.Rows = own("S") }},
		{"not now", "refused not-now", func(w *connect.Change) {
			w.Where = []connect.Test{{Column: "open", Op: "eq", Values: []string{"false"}}}
		}},
		{"away to another unit", "refused not-yours", func(w *connect.Change) { w.Values = map[string]*string{"unit": ptr("S")} }},
		{"into no unit", "refused not-yours", func(w *connect.Change) { w.Set = map[string]*string{"unit": nil} }},
		{"changed", "changed", func(w *connect.Change) { w.Seen, w.Differs = []string{"sum"}, differ }},
		{"wrong form", "refused wrong-form", func(w *connect.Change) { w.Values = map[string]*string{"sum": ptr("six")} }},
		{"no such column", "error: rest: a value for a column that is not there", func(w *connect.Change) { w.Values = map[string]*string{"x": nil} }},
		{"no rules", "error: rest: a condition that says nothing", func(w *connect.Change) { w.Rows = nil }},
	} {
		if _, err, n := change(c.edit); codeOf(err) != c.code || n != 0 {
			t.Errorf("%s: %q, not %q, sent %d times", c.name, codeOf(err), c.code, n)
		}
	}
	if s.writes.Load() != 0 {
		t.Error("something went out")
	}
	_, err, _ := change(func(w *connect.Change) { w.Seen, w.Differs = []string{"sum"}, differ })
	var f *connect.Fault
	if errors.As(err, &f); f == nil || f.Now == nil || text(f.Now.Cells["sum"]) != "5" || !slices.Equal(f.Differ, []string{"sum"}) {
		t.Errorf("what stands there now: %+v", f)
	}
	_, err, _ = change(func(w *connect.Change) { w.Seen, w.Differs, w.Back = []string{"sum"}, differ, nil })
	if errors.As(err, &f); f.Now != nil || f.Differ != nil {
		t.Errorf("shown to somebody who may not see it: %+v", f)
	}

	if row, err, _ := change(func(*connect.Change) {}); err != nil || text(row.Cells["sum"]) != "6.0" || s.head.Get("If-Match") != `"2"` {
		t.Errorf("a good one: %v %s", err, s.head.Get("If-Match"))
	}
	if _, err, _ := change(func(w *connect.Change) { w.Etag = `"1"` }); err != nil || s.head.Get("If-Match") != `"1"` {
		t.Errorf("with the tag that was seen: %v %s", err, s.head.Get("If-Match"))
	}
	for name, edit := range map[string]func(w *connect.Change){
		"may not see it": func(w *connect.Change) { w.Back = nil },
		"only in another state": func(w *connect.Change) {
			w.Back.Where = []connect.Test{{Column: "open", Op: "eq", Values: []string{"false"}}}
		},
		"half of it is told": func(w *connect.Change) { w.Back.Columns = []string{"sum", "due"} },
	} {
		if row, err, n := change(edit); err != nil || row != nil || n != 1 {
			t.Errorf("%s: %+v %v", name, row, err)
		}
	}
	// 412: it was changed in between
	s.write = says(412, ``)
	reads := 0
	if _, err, _ := change(func(w *connect.Change) {
		w.Differs = func(*connect.Row) []string {
			if reads++; reads > 1 {
				return []string{"sum"}
			}
			return nil
		}
	}); codeOf(err) != "changed" || reads != 2 {
		t.Errorf("412: %v", err)
	}
	// 200 and a no, with the fields
	s.write = says(200, `{"ok":false,"errors":[{"field":"sum"},{"field":"x"}]}`)
	_, err, _ = change(func(w *connect.Change) {
		w.Call.Yes, w.Call.Why = &connect.Yes{At: []string{"ok"}, Is: []string{"true"}}, &connect.Why{List: []string{"errors"}, Name: []string{"field"}}
	})
	if errors.As(err, &f); codeOf(err) != "refused not-allowed" || len(f.Fields) != 1 || f.Fields[0].Column != "sum" {
		t.Errorf("a no: %+v", f)
	}
	s.write = says(422, `{"errors":{"borrower.name":["short"],"unit":["?"]}}`)
	_, err, _ = change(func(w *connect.Change) { w.Call.Why = &connect.Why{List: []string{"errors"}} })
	if errors.As(err, &f); len(f.Fields) != 2 || f.Fields[0].Column != "unit" || f.Fields[1].Column != "name" {
		t.Errorf("fields by name: %+v", f)
	}

	// removing, and adding under a path with its key
	s.write = says(200, ``)
	if _, err, _ := change(func(w *connect.Change) {
		w.Does, w.Values, w.Call = "remove", nil, &connect.Call{Method: "DELETE", Path: "/loans/{id}"}
	}); err != nil || s.path != "/loans/a" || s.body != "" {
		t.Errorf("remove: %v", err)
	}
	if _, err, _ := change(func(w *connect.Change) {
		w.Does, w.Key, w.Call, w.Open = "add", nil, &connect.Call{Method: "PUT", Path: "/loans/{id}"}, nil
		w.Values, w.Set = map[string]*string{"id": ptr("n/1"), "due": nil, "open": ptr("true")}, map[string]*string{"unit": ptr("N"), "sum": nil}
	}); err != nil || s.path != "/loans/n%2F1" || s.body != `{"id":"n/1","open":true,"sum":null,"unit":"N"}` {
		t.Errorf("add: %s %s %v", s.path, s.body, err)
	}
	if s.head.Get("If-None-Match") != "*" {
		t.Error("an add by PUT may replace what stands there")
	}
	// nor by the header in which the number of the request goes out
	auth, header, secret := l.Place.Auth, l.Place.Header, l.Secret
	l.Place.Auth, l.Place.Header, l.Secret = "header", "X-Key", "s-1"
	for h, want := range map[string]string{"If-None-Match": "*", "X-Key": "s-1", "X-Request": "r-1"} {
		if _, err, _ := change(func(w *connect.Change) {
			w.Does, w.Key, w.Open, w.Once = "add", nil, nil, "r-1"
			w.Call = &connect.Call{Method: "PUT", Path: "/loans/{id}", Once: h}
			w.Values, w.Set = map[string]*string{"id": ptr("n")}, map[string]*string{"unit": ptr("N")}
		}); err != nil || !slices.Equal(s.head.Values(h), []string{want}) {
			t.Errorf("%s went out as %v: %v", h, s.head.Values(h), err)
		}
	}
	l.Place.Auth, l.Place.Header, l.Secret = auth, header, secret

	// an add by PUT never takes the record of somebody else away
	put := func(w *connect.Change) {
		w.Does, w.Key, w.Call, w.Open = "add", nil, &connect.Call{Method: "PUT", Path: "/loans/{id}"}, &connect.Call{Method: "GET", Path: "/loans/{id}"}
		w.Values, w.Set = map[string]*string{"id": ptr("a")}, map[string]*string{"unit": ptr("N")}
	}
	s.read = says(200, `{"id":"a","unit":"S"}`)
	writes := s.writes.Load()
	_, err, n := change(put)
	if errors.As(err, &f); codeOf(err) != "refused unique" || n != 0 || s.writes.Load() != writes || len(f.Fields) != 1 || f.Fields[0].Column != "id" || f.Now != nil {
		t.Errorf("a key that is taken: %+v, sent %d times", f, n)
	}
	s.read = says(503, ``)
	if _, err, n := change(put); codeOf(err) != "down" || n != 0 {
		t.Errorf("nobody knows whether it is taken: %v", err)
	}
	s.read, s.write = says(404, ``), says(412, ``)
	if _, err, n := change(put); codeOf(err) != "refused unique" || n != 1 {
		t.Errorf("somebody else was quicker: %v", err)
	}
	s.write = says(201, ``)
	if _, err, n := change(put); err != nil || n != 1 {
		t.Errorf("a free key: %v", err)
	}
}

// ---- Choosing columns ----

func TestSample(t *testing.T) {
	s := serve(t)
	d, l := New(), link(t, s.URL)
	s.read = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"1"`)
		_, _ = io.WriteString(w, `{"page":1,"few":[{"x":1}],"data":{"items":[
 {"id":1,"big":1234567890123456789,"day":"2026-01-02","at":"2026-01-02T03:04:05+07:00","local":"2026-01-02T03:04:05","on":true,"who":{"name":"a","tags":[1]},"mix":1,"now":{"x":1},"none":null},
 {"id":2,"big":5,"day":"","at":null,"local":"2026-01-02T03:04:05.5","on":false,"who":{"name":"b","tags":[]},"mix":"b","now":2,"none":null}]}}`)
	}
	got, err := d.Sample(soon(t, 5*time.Second), l, &connect.Try{Path: "/loans", Params: []connect.Param{{Name: "n", Value: "2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != 200 || !got.Etag || strings.Join(got.At, ".") != "data.items" || len(got.Lists) != 2 || len(got.Rows) != 2 || s.query != "n=2" {
		t.Errorf("%+v", got)
	}
	var cols []string
	for _, c := range got.Columns {
		more := ""
		if c.Found.Exact {
			more += "!"
		}
		if c.Found.Zone {
			more += "Z"
		}
		cols = append(cols, strings.Join(c.At, ".")+":"+c.Type+more)
	}
	if want := "at:timeZ big:number! day:date id:number local:time mix:text none:text on:yesno who.name:text"; strings.Join(cols, " ") != want {
		t.Errorf("%s, not %s", strings.Join(cols, " "), want)
	}
	if text(got.Rows[0][0]) != "2026-01-01T20:04:05Z" || text(got.Rows[0][1]) != "1234567890123456789" || got.Rows[1][2] != nil {
		t.Errorf("rows: %s %s %s", text(got.Rows[0][0]), text(got.Rows[0][1]), text(got.Rows[1][2]))
	}
	if got, err = d.Sample(soon(t, 5*time.Second), l, &connect.Try{Path: "/loans", Chosen: true}); err != nil || len(got.At) != 0 || len(got.Rows) != 1 || len(got.Columns) != 1 {
		t.Errorf("the record itself: %+v %v", got, err)
	}
	s.read = says(500, "secret words")
	if got, err = d.Sample(soon(t, 5*time.Second), l, &connect.Try{Path: "/loans"}); err != nil || got.Status != 500 || got.Rows != nil || got.Columns != nil {
		t.Errorf("500: %+v %v", got, err)
	}
}

// Forget closes what is kept and lets a call under way end
func TestForget(t *testing.T) {
	s := serve(t)
	in, out := make(chan bool), make(chan bool)
	s.read = func(w http.ResponseWriter, _ *http.Request) {
		in <- true
		<-out
		_, _ = io.WriteString(w, `{"id":"a","unit":"N"}`)
	}
	d, l := New(), link(t, s.URL)
	done := make(chan error)
	go func() {
		_, err := d.Open(soon(t, 5*time.Second), l, loans(), &connect.Ask{Call: &connect.Call{Path: "/loans/{id}"}, Rows: connect.All{}, Key: []string{"a"}})
		done <- err
	}()
	<-in
	d.Forget(l.Pool[:3])
	out <- true
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestBodyKeepsNumbers(t *testing.T) {
	const in = `{"a":1.50,"b":12345678901234567890.000,"c":"<é&>"}`
	v, err := decode([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := encode(v); err != nil || !bytes.Equal(out, []byte(in)) {
		t.Errorf("%s %v", out, err)
	}
}
