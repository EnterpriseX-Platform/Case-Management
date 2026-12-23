package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// A description is read for who designs, and for nobody else; what is tried
// with a connector tells no secret.
func TestFromSpecRoute(t *testing.T) {
	_, do := headerServer(t)
	b, err := os.ReadFile("../app/testdata/specs/registry-31.json")
	if err != nil {
		t.Fatal(err)
	}
	const at = "/api/connectors/from-spec"
	in := map[string]any{"text": string(b)}
	if code, _ := do("POST", at, "amy", "clerk", in); code != 403 {
		t.Fatal("read for a clerk", code)
	}
	if code, body := do("POST", at, "des", app.RoleDesigner, in); code != 200 || !strings.Contains(body, `"createLicense"`) || !strings.Contains(body, `"getLicense"`) {
		t.Fatal(code, body)
	}
	in["operation"] = "getLicense"
	if code, body := do("POST", at, "des", app.RoleDesigner, in); code != 200 || strings.Contains(body, `"createLicense"`) || !strings.Contains(body, `"getLicense"`) {
		t.Fatal(code, body)
	}
	for text, says := range map[string]string{"openapi: 3.0.0": "not JSON", strings.Repeat("x", 11<<20): "5 MB", "": "paste"} {
		if code, body := do("POST", at, "des", app.RoleDesigner, map[string]any{"text": text}); code != 400 || !strings.Contains(body, says) {
			t.Fatal(code, body)
		}
	}
	t.Setenv("CM_SECRET_THEIRS", "s3cret-key")
	r := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("X-Key") == "s3cret-key" {
			w.Write([]byte(`{"you sent":"` + q.Header.Get("X-Key") + `"}`))
		}
	}))
	defer r.Close()
	c := map[string]any{"connector": map[string]any{"name": "A", "method": "GET", "url": r.URL, "headers": map[string]string{"X-Key": "${secret:theirs}"}}, "vars": map[string]any{}}
	if code, body := do("POST", "/api/connectors/test", "des", app.RoleDesigner, c); code != 200 || !strings.Contains(body, "you sent") || strings.Contains(body, "s3cret") {
		t.Fatal(code, body)
	}
}
