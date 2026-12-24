package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
)

func TestSourcesOverTheWire(t *testing.T) {
	t.Setenv("CM_DATA_KEY", "a key of the tests")
	k := newIDKit(t)
	if c, b := k.admin("GET", "/api/sources", nil); c != 200 || strings.TrimSpace(b) != "[]" {
		t.Fatalf("%d %s", c, b)
	}
	source := map[string]any{"name": map[string]any{"th": "ทะเบียน"}, "place": map[string]any{"kind": "postgres", "host": "db.example.test", "database": "loans", "user": "reader"},
		"open": []any{map[string]any{"app": "alpha", "objects": []string{"public.*"}}}, "id": "mine", "by": "nobody"}
	c, b := k.admin("POST", "/api/sources", map[string]any{"source": source})
	var v struct {
		ID, By string
		Rev    int
		Key    struct{ Set bool }
	}
	if c != 200 || json.Unmarshal([]byte(b), &v) != nil || !id.Valid(v.ID) || v.By != "boss" || v.Rev != 1 {
		t.Fatalf("%d %s", c, b)
	}
	at := "/api/sources/" + v.ID
	if c, b = k.admin("PUT", at+"/secret", map[string]any{"value": "correct-horse"}); c != 200 || strings.Contains(b, "horse") || !strings.Contains(b, `"set":true`) {
		t.Errorf("%d %s", c, b)
	}
	if c, b = k.admin("PUT", at+"/secret", map[string]any{"value": []string{"correct-horse"}}); c != 400 || strings.Contains(b, "horse") {
		t.Errorf("%d %s", c, b)
	}
	if c, b = k.admin("GET", "/api/sources", nil); c != 200 || strings.Contains(b, "horse") || !strings.Contains(b, `"key":{"set":true`) {
		t.Errorf("%d %s", c, b)
	}
	if c, b = k.admin("PUT", at, map[string]any{"rev": 7, "source": source}); c != 409 {
		t.Errorf("an old copy: %d %s", c, b)
	}
	if c, b = k.admin("PUT", at, map[string]any{"rev": 1, "source": source}); c != 200 || !strings.Contains(b, `"rev":2`) {
		t.Errorf("%d %s", c, b)
	}
	for _, x := range [][2]string{{"GET", "/api/sources"}, {"POST", "/api/sources"}, {"PUT", at}, {"DELETE", at}, {"PUT", at + "/secret"}, {"POST", at + "/test"}, {"POST", at + "/objects"},
		{"POST", at + "/shape"}, {"GET", "/api/source-calls"}, {"POST", "/api/source-calls/" + id.New() + "/settle"}} {
		body := map[string]any{"source": source, "value": "x", "saved": true}
		if c, b := k.do(x[0], x[1], "zoe", "clerk", body); c != 403 {
			t.Errorf("%s %s for a clerk: %d %s", x[0], x[1], c, b)
		}
		if c, b := k.do(x[0], x[1], "d", app.RoleDesigner, body); c != 403 {
			t.Errorf("%s %s for a designer: %d %s", x[0], x[1], c, b)
		}
	}

	if c, b = k.admin("GET", "/api/ids", nil); c != 200 || !strings.Contains(b, v.ID) {
		t.Errorf("%d %s", c, b)
	}
	if c, b = k.do("GET", "/api/ids", "d", app.RoleDesigner, nil); c != 200 || strings.Contains(b, v.ID) {
		t.Errorf("a designer: %d %s", c, b)
	}
	if c, b = k.admin("DELETE", at, nil); c != 200 {
		t.Errorf("%d %s", c, b)
	}
}

func TestRecordsOverTheWire(t *testing.T) {
	k := newIDKit(t)
	call := func(path, body, in string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-User", "zoe")
		r.Header.Set("X-Roles", "clerk")
		if in != "" {
			r.Header.Set("X-App", in)
		}
		w := httptest.NewRecorder()
		(&Server{S: k.svc}).Handler().ServeHTTP(w, r)
		return w
	}
	for what, x := range map[string][2]string{
		"no app":              {"/api/records/loans.list/rows", `{}`},
		"a name we know not":  {"/api/records/loans.list/rows", `{"wher":[]}`},
		"another form":        {"/api/records/loans.list/rows", `{"page":"one"}`},
		"more than fits":      {"/api/records/loans.change/run", `{"ref":"` + strings.Repeat("x", 256<<10) + `"}`},
		"nothing about how":   {"/api/records/calls/" + id.New() + "/settle", `{}`},
		"a name while asking": {"/api/records/calls/" + id.New() + "/look", `{"saved":true}`},
	} {
		w := call(x[0], x[1], "")
		if w.Code != 400 || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q %s", what, w.Code, w.Header().Get("Cache-Control"), w.Body)
		}
	}
	if w := call("/api/records/loans.list/rows", `{}`, "alpha"); w.Code != 403 {
		t.Errorf("an app zoe may not open: %d %s", w.Code, w.Body)
	}
}
