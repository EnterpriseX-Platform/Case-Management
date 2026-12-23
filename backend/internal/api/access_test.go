package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func headerServer(t *testing.T) (*app.Service, func(method, path, user, roles string, body any) (int, string)) {
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	h := (&Server{S: svc}).Handler()
	return svc, func(method, path, user, roles string, body any) (int, string) {
		b, _ := json.Marshal(body)
		if body == nil {
			b = nil
		}
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-User", user)
		r.Header.Set("X-Roles", roles)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
}

// The event log (Explore, labels, context, alert rules) is for
// administrators and supervisors unless the setting names more roles.
func TestExploreAccess(t *testing.T) {
	svc, do := headerServer(t)
	q := map[string]any{"query": `{event=~".+"}`}
	paths := []struct {
		m, p string
		body any
	}{
		{"POST", "/api/logs/query", q},
		{"GET", "/api/logs/labels", nil},
		{"GET", "/api/logs/context?key=case_id&value=x", nil},
		{"GET", "/api/alerts", nil},
		{"GET", "/api/observability", nil},
	}
	for _, x := range paths {
		if c, b := do(x.m, x.p, "mgr", "manager", x.body); c != 403 {
			t.Fatalf("manager %s %s: %d %s", x.m, x.p, c, b)
		}
		if c, b := do(x.m, x.p, "boss", app.RoleAdmin, x.body); c != 200 {
			t.Fatalf("admin %s %s: %d %s", x.m, x.p, c, b)
		}
		if c, b := do(x.m, x.p, "sup", app.RoleSupervisor, x.body); c != 200 {
			t.Fatalf("supervisor %s %s: %d %s", x.m, x.p, c, b)
		}
	}
	if c, b := do("GET", "/api/me/access", "mgr", "manager", nil); c != 200 || !strings.Contains(b, `"explore":false`) {
		t.Fatalf("manager access %d %s", c, b)
	}
	// an admin opens Explore to the manager role
	if c, b := do("PUT", "/api/observability", "boss", app.RoleAdmin, map[string]any{"exploreRoles": []string{"manager"}}); c != 200 {
		t.Fatalf("save %d %s", c, b)
	}
	_ = svc
	if c, b := do("POST", "/api/logs/query", "mgr", "manager", q); c != 200 {
		t.Fatalf("allowed manager: %d %s", c, b)
	}
	if c, b := do("GET", "/api/me/access", "mgr", "manager", nil); c != 200 || !strings.Contains(b, `"explore":true`) {
		t.Fatalf("allowed manager access %d %s", c, b)
	}
}

// Everyone gets a people picker; only administrators and supervisors see
// roles, attributes and sign-in times.
func TestUserListAccess(t *testing.T) {
	svc, do := headerServer(t)
	_ = svc.S.PutUser(t.Context(), &store.UserProfile{ID: "ann", Name: "Ann", Roles: []string{"clerk"}, Active: true, Attributes: map[string]string{"dept": "a"}})
	c, b := do("GET", "/api/users", "mgr", "manager", nil)
	if c != 200 || !strings.Contains(b, `"name":"Ann"`) || strings.Contains(b, "clerk") || strings.Contains(b, "lastSeen") || strings.Contains(b, "dept") {
		t.Fatalf("manager users %d %s", c, b)
	}
	_ = svc.S.PutUser(t.Context(), &store.UserProfile{ID: "ann@b.test", Name: "Ann", Active: true})
	if _, b := do("GET", "/api/users", "mgr", "manager", nil); !strings.Contains(b, `"same":"ann@b.test"`) {
		t.Fatalf("two of one name look the same: %s", b)
	}
	for _, r := range []string{app.RoleAdmin, app.RoleSupervisor} {
		if c, b := do("GET", "/api/users", "boss", r, nil); c != 200 || !strings.Contains(b, "clerk") || !strings.Contains(b, "lastSeen") {
			t.Fatalf("%s users %d %s", r, c, b)
		}
	}
}

// Saving an administrator's row (roles shown without internal keys) keeps
// the system rights.
func TestSaveProfileKeepsSystemRights(t *testing.T) {
	svc, do := headerServer(t)
	_ = svc.S.PutUser(t.Context(), &store.UserProfile{ID: "root", Name: "Root", Roles: []string{app.RoleAdmin, "ops"}, Active: true})
	for _, roles := range [][]string{{"ops", "audit"}, {app.RoleAdmin, "ops", "audit"}, {}} {
		if c, b := do("PUT", "/api/users/root", "boss", app.RoleAdmin, map[string]any{"name": "Root", "roles": roles, "active": true}); c != 200 {
			t.Fatalf("save %v: %d %s", roles, c, b)
		}
		u, _ := svc.S.GetUser(t.Context(), "root")
		if len(u.Roles) == 0 || u.Roles[0] != app.RoleAdmin {
			t.Fatalf("admin right lost after %v: %v", roles, u.Roles)
		}
	}
	if c, _ := do("PUT", "/api/users/root", "boss", app.RoleAdmin, map[string]any{"name": "Root", "roles": []string{app.RoleSupervisor}, "active": true}); c != 400 {
		t.Fatalf("granting an internal key directly must be refused: %d", c)
	}
}

// A new installation gets one Overview dashboard, shared with everyone,
// created once; app designers may build dashboards.
func TestDefaultDashboard(t *testing.T) {
	svc, do := headerServer(t)
	svc.EnsureDefaultDashboard(t.Context())
	svc.EnsureDefaultDashboard(t.Context())
	c, b := do("GET", "/api/dashboards", "emp", "clerk", nil)
	if c != 200 || strings.Count(b, `"name":"Overview"`) != 1 {
		t.Fatalf("dashboards %d %s", c, b)
	}
	var ds []store.Dashboard
	_ = json.Unmarshal([]byte(b), &ds)
	for _, w := range ds[0].Widgets {
		if c, b := do("POST", "/api/dashboards/query", "emp", "clerk", map[string]any{"widget": w}); c != 200 {
			t.Fatalf("widget %s: %d %s", w.Title, c, b)
		}
	}
	_ = svc.S.DeleteDashboard(t.Context(), ds[0].ID)
	svc.EnsureDefaultDashboard(t.Context())
	if _, b := do("GET", "/api/dashboards", "emp", "clerk", nil); strings.Contains(b, "Overview") {
		t.Fatalf("deleted default came back: %s", b)
	}
	if c, b := do("PUT", "/api/dashboards/new", "des", app.RoleDesigner, map[string]any{"name": "Mine", "widgets": []any{}}); c != 200 {
		t.Fatalf("designer create %d %s", c, b)
	}
	if c, _ := do("PUT", "/api/dashboards/new", "emp", "clerk", map[string]any{"name": "Mine", "widgets": []any{}}); c != 403 {
		t.Fatalf("employee create must be refused: %d", c)
	}
}

// Role names (for sharing settings) are for people who build things.
func TestRoleNamesAccess(t *testing.T) {
	svc, do := headerServer(t)
	_ = svc.S.PutUser(t.Context(), &store.UserProfile{ID: "ann", Name: "Ann", Roles: []string{"clerk", app.RoleAdmin}, Active: true})
	if c, _ := do("GET", "/api/role-names", "emp", "clerk", nil); c != 403 {
		t.Fatalf("employee role names: %d", c)
	}
	if c, b := do("GET", "/api/role-names", "des", app.RoleDesigner, nil); c != 200 || b != "[\"clerk\"]\n" && !strings.HasPrefix(b, `["clerk"]`) {
		t.Fatalf("designer role names: %d %s", c, b)
	}
}
