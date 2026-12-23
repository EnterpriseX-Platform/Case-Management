package api

import (
	"context"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
)

// Who may see and bring in base modules, and who may create an organisation.
func TestStarterRights(t *testing.T) {
	svc, do := headerServer(t)
	svc.PlatformAdmins = []string{"root@example.org"}
	for _, x := range []struct {
		method, path, user, roles string
		body                      any
		code                      int
		says                      string
	}{
		{"GET", "/api/starters", "amy", "clerk", nil, 403, ""},
		{"GET", "/api/starters", "des", app.RoleDesigner, nil, 200, "["},
		{"POST", "/api/starters/no-such", "amy", "clerk", map[string]any{}, 403, ""},
		{"POST", "/api/starters/no-such", "des", app.RoleDesigner, map[string]any{}, 400, "no module"},
		{"POST", "/api/platform/tenants", "adm", app.RoleAdmin, map[string]any{"key": "acme", "name": "Acme", "adminEmail": "a@acme.test"}, 403, ""},
		{"POST", "/api/platform/tenants", "root@example.org", app.RoleAdmin, map[string]any{"key": "acme", "name": "Acme", "adminEmail": "a@acme.test", "modules": []string{"no-such"}}, 400, "no module"},
	} {
		if code, body := do(x.method, x.path, x.user, x.roles, x.body); code != x.code || !strings.Contains(body, x.says) {
			t.Errorf("%s %s as %s: %d %s", x.method, x.path, x.user, code, body)
		}
	}
	if svc.TenantActive(context.Background(), "acme") {
		t.Fatal("the organisation was created without its module")
	}
	if code, body := do("POST", "/api/platform/tenants", "root@example.org", app.RoleAdmin, map[string]any{"key": "acme", "name": "Acme", "adminEmail": "a@acme.test"}); code != 200 || !strings.Contains(body, "adminPassword") {
		t.Fatalf("%d %s", code, body)
	}
	// one of those that come with the server, whichever it is
	for _, m := range starters.Default.List()[:min(1, len(starters.Default.List()))] {
		code, body := do("POST", "/api/platform/tenants", "root@example.org", app.RoleAdmin, map[string]any{"key": "with-one", "name": "One", "adminEmail": "a@acme.test", "modules": []string{m.Key}})
		if code != 200 || !strings.Contains(body, `"release":1`) || !strings.Contains(body, `"version":"`+m.Version) {
			t.Fatalf("%d %s", code, body)
		}
	}
}
