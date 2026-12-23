package api

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// openapi.yaml is written by hand, a call to a line. This reads it with that
// shape in mind, so no YAML library is needed: a path stands two spaces in,
// its methods four.
type written struct {
	route, text string
	access      []string
}

var (
	yPath   = regexp.MustCompile(`^  ["']?(/[^"']*?)["']?:\s*$`)
	yMethod = regexp.MustCompile(`^    (get|post|put|patch|delete):(.*)$`)
	yAccess = regexp.MustCompile(`x-access: \[([^\]]*)\]`)
	yTags   = regexp.MustCompile(`tags: \[([^\]]*)\]`)
	yRef    = regexp.MustCompile(`"#/components/(\w+)/(\w+)"`)
	yWord   = regexp.MustCompile("(?m)^    - ((?:`[a-z-]+`,? ?)+):")
)

func readOpenAPI(t *testing.T) (all string, ops []written, params map[string]string) {
	t.Helper()
	all, params = string(openapiSpec), map[string]string{}
	_, body, ok := strings.Cut(all, "\npaths:\n")
	body, _, end := strings.Cut(body, "\ncomponents:\n")
	if !ok || !end {
		t.Fatal("openapi.yaml has no paths or components")
	}
	path, in := "", false
	for _, l := range strings.Split(body, "\n") {
		if m := yPath.FindStringSubmatch(l); m != nil {
			path, in = m[1], false
		} else if m := yMethod.FindStringSubmatch(l); m != nil {
			ops, in = append(ops, written{route: strings.ToUpper(m[1]) + " " + path, text: m[2]}), true
		} else if in {
			ops[len(ops)-1].text += "\n" + l
		} else {
			params[path] += l
		}
	}
	for i := range ops {
		if m := yAccess.FindStringSubmatch(ops[i].text); m != nil {
			ops[i].access = strings.Split(m[1], ", ")
		}
	}
	return all, ops, params
}

// Every route the server registers is in openapi.yaml, and nothing else is:
// a route that is written tomorrow fails here until it is described.
func TestOpenAPIHasEveryRoute(t *testing.T) {
	all, ops, params := readOpenAPI(t)
	have := map[string]bool{}
	for _, o := range ops {
		if have[o.route] {
			t.Errorf("%s stands twice in openapi.yaml", o.route)
		}
		have[o.route] = true
	}
	code := map[string]bool{"GET /healthz": true, "GET /metrics": true, "POST /api/callback/{id}": true} // the last is answered before the routes, see middleware
	for _, r := range routesOf(t) {
		if strings.HasSuffix(r, "/") { // completed in the code: its forms stand in outsideMay
			if !slices.ContainsFunc(ops, func(o written) bool { return strings.HasPrefix(o.route, r) }) {
				t.Errorf("nothing under %s is in openapi.yaml", r)
			}
			continue
		}
		code[r] = true
	}
	for r := range code {
		if !have[r] {
			t.Errorf("%s is not in openapi.yaml: describe it there, with x-access, and x-internal when only our own pages use it", r)
		}
	}
	for r := range have {
		if !code[r] {
			t.Errorf("%s is in openapi.yaml and not in the server", r)
		}
	}
	// each is described: what it does, who may call it, what is in its address
	words := map[string]bool{}
	for _, m := range yWord.FindAllStringSubmatch(all, -1) {
		for _, w := range strings.Split(m[1], ",") {
			words[strings.Trim(w, " `")] = true
		}
	}
	for _, o := range ops {
		_, path, _ := strings.Cut(o.route, " ")
		if !strings.Contains(o.text, "summary: ") || !strings.Contains(o.text, "responses:") {
			t.Errorf("%s: no summary or no answer", o.route)
		}
		if m := yTags.FindStringSubmatch(o.text); m == nil || !strings.Contains(all, "\n  - name: "+m[1]+"\n") {
			t.Errorf("%s: no tag of the list", o.route)
		}
		if len(o.access) == 0 {
			t.Errorf("%s: x-access is missing", o.route)
		}
		for _, a := range o.access {
			if !words[a] {
				t.Errorf("%s: x-access %q is not explained at the top", o.route, a)
			}
		}
		for _, seg := range strings.Split(path, "/") {
			if n := strings.Trim(seg, "{}"); n != seg && n != "$" && !regexp.MustCompile(`(name: "?|parameters/)`+n+`"?\b`).MatchString(params[path]+o.text) {
				t.Errorf("%s: %s is not described", o.route, seg)
			}
		}
	}
	for _, m := range yRef.FindAllStringSubmatch(all, -1) {
		if !strings.Contains(all, "\n    "+m[2]+":") {
			t.Errorf("%s leads nowhere", m[0])
		}
	}
}

// What x-access says is what the server does, as far as a call without rights
// can tell.
func TestOpenAPISaysWhoMayCall(t *testing.T) {
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	h := (&Server{S: svc}).Handler()
	_, ops, _ := readOpenAPI(t)
	call := func(route, user string) *httptest.ResponseRecorder {
		method, path, _ := strings.Cut(route, " ")
		path = strings.ReplaceAll(path, "{$}", "")
		path = regexp.MustCompile(`\{\w+\}`).ReplaceAllString(path, "nothing")
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		if user != "" {
			r.Header.Set("X-User", user)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	pages := []string{"POST /api/work/{id}/confirm", "POST /api/work/{id}/confirm-code"} // a person proves who they are
	for _, o := range ops {
		method, path, _ := strings.Cut(o.route, " ")
		has := func(x string) bool { return slices.Contains(o.access, x) }
		open := has("anyone")
		if open != strings.Contains(o.text, "security: []") {
			t.Errorf("%s: anyone and `security: []` go together", o.route)
		}
		if has("system") != (strings.HasSuffix(path, "/openapi.json") || app.ServicePath(path) && (has("system") || has("member") || has("case")) && !slices.Contains(pages, o.route)) {
			t.Errorf("%s: another system can call it, or not, but x-access says otherwise", o.route)
		}
		if has("outsider") != outsideMay[o.route] {
			t.Errorf("%s: accounts of the public can call it, or not, but x-access says otherwise", o.route)
		}
		if !open {
			if c := call(o.route, "").Code; c != http.StatusUnauthorized && c != http.StatusForbidden {
				t.Errorf("%s answers %d to somebody who is not signed in", o.route, c)
			}
		}
		if method != "GET" || open {
			continue
		}
		c := call(o.route, "nobody")
		switch {
		case !has("member") && !has("case") && c.Code == http.StatusOK:
			t.Errorf("%s answers a person without any role: x-access is [%s]\n%.200s", o.route, strings.Join(o.access, ", "), c.Body)
		case has("member") && !strings.Contains(path, "{") && c.Code == http.StatusForbidden:
			t.Errorf("%s refuses a person without any role, x-access says member", o.route)
		}
	}
}
