package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Built-in sign-in: first admin from the environment, sign-in, lock-out,
// temporary passwords that must be changed, sign-up only when opened, and
// tokens that stop working after a password change.
func TestLocalSignIn(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "Boss@Example.test")
	t.Setenv("ADMIN_PASSWORD", "first-pass-1")
	t.Setenv("CM_ADMIN_ROLES", "org-admin")
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	s := &Server{S: svc, Local: true}
	s.Auth = s.LocalAuth
	svc.EnsureFirstAdmin(t.Context())
	svc.EnsureFirstAdmin(t.Context()) // idempotent
	h := s.Handler()
	do := func(method, path, token string, body any) (int, map[string]any) {
		var rd *strings.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		} else {
			rd = strings.NewReader("")
		}
		r := httptest.NewRequest(method, path, rd)
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if c, cfg := do("GET", "/api/auth/config", "", nil); c != 200 || cfg["mode"] != "local" || cfg["signUpOpen"] != false {
		t.Fatalf("config %d %v", c, cfg)
	}
	if c, _ := do("GET", "/api/processes", "", nil); c != 401 {
		t.Fatalf("no token: %d", c)
	}
	if c, _ := do("POST", "/api/auth/login", "", map[string]string{"email": "boss@example.test", "password": "wrong"}); c != 401 {
		t.Fatalf("wrong password: %d", c)
	}
	c, res := do("POST", "/api/auth/login", "", map[string]string{"email": "boss@example.test", "password": "first-pass-1"})
	if c != 200 {
		t.Fatalf("login %d %v", c, res)
	}
	admin := res["token"].(string)
	if c, me := do("GET", "/api/me/access", admin, nil); c != 200 || me == nil {
		t.Fatalf("admin access %d %v", c, me)
	}
	// admin creates a user with a temporary password
	svc.S.PutUser(t.Context(), &store.UserProfile{ID: "ann", Name: "Ann", Email: "ann@example.test", Roles: []string{"clerk"}, Active: true})
	if c, _ := do("PUT", "/api/users/ann/password", admin, map[string]any{"password": "short"}); c != 400 {
		t.Fatalf("short password: %d", c)
	}
	if c, _ := do("PUT", "/api/users/ann/password", admin, map[string]any{"password": "temp-pass-1"}); c != 200 {
		t.Fatalf("set password: %d", c)
	}
	_, res = do("POST", "/api/auth/login", "", map[string]string{"email": "ann@example.test", "password": "temp-pass-1"})
	if res["mustChange"] != true {
		t.Fatalf("temporary password not flagged: %v", res)
	}
	ann := res["token"].(string)
	if c, _ := do("GET", "/api/processes", ann, nil); c != 403 {
		t.Fatalf("must change first: %d", c)
	}
	if c, _ := do("PUT", "/api/users/ann/password", ann, map[string]any{"password": "hijack-pass"}); c != 403 {
		t.Fatalf("non-admin set a password: %d", c)
	}
	c, res = do("POST", "/api/auth/password", ann, map[string]string{"current": "temp-pass-1", "new": "ann-own-pass"})
	if c != 200 || res["mustChange"] == true {
		t.Fatalf("change password %d %v", c, res)
	}
	if c, _ := do("GET", "/api/processes", ann, nil); c != 401 {
		t.Fatalf("old token still works after the change: %d", c)
	}
	if c, _ := do("GET", "/api/processes", res["token"].(string), nil); c != 200 {
		t.Fatalf("new token refused: %d", c)
	}
	// lock-out after repeated failures
	for i := 0; i < 5; i++ {
		do("POST", "/api/auth/login", "", map[string]string{"email": "ann@example.test", "password": "nope-nope"})
	}
	if c, _ := do("POST", "/api/auth/login", "", map[string]string{"email": "ann@example.test", "password": "ann-own-pass"}); c != 403 {
		t.Fatalf("not locked: %d", c)
	}
	// sign-up only when opened, with the configured roles
	if c, _ := do("POST", "/api/auth/signup", "", map[string]string{"email": "new@example.test", "password": "new-user-pass"}); c != 403 {
		t.Fatalf("sign-up while closed: %d", c)
	}
	if c, _ := do("PUT", "/api/auth/signup-settings", admin, map[string]any{"open": true, "roles": []string{"requester"}}); c != 200 {
		t.Fatalf("open sign-up: %d", c)
	}
	c, res = do("POST", "/api/auth/signup", "", map[string]string{"email": "new@example.test", "name": "New", "password": "new-user-pass"})
	if c != 200 || res["user"].(map[string]any)["roles"].([]any)[0] != "requester" {
		t.Fatalf("sign-up %d %v", c, res)
	}
	if c, _ := do("POST", "/api/auth/signup", "", map[string]string{"email": "NEW@example.test", "password": "another-pass"}); c != 400 {
		t.Fatalf("duplicate sign-up: %d", c)
	}
	if c, _ := do("GET", "/api/processes", "cm1.forged.token", nil); c != 401 {
		t.Fatalf("forged token: %d", c)
	}
}

func TestAdminPasswordReset(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "boss@example.test")
	t.Setenv("ADMIN_PASSWORD", "first-pass-1")
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	svc.EnsureFirstAdmin(t.Context())
	t.Setenv("ADMIN_PASSWORD", "second-pass-2")
	svc.EnsureFirstAdmin(t.Context())
	if _, err := svc.SignIn(t.Context(), "boss@example.test", "first-pass-1"); err != nil {
		t.Fatal("password changed without a reset id")
	}
	t.Setenv("ADMIN_PASSWORD_RESET", "r1")
	svc.EnsureFirstAdmin(t.Context())
	if _, err := svc.SignIn(t.Context(), "boss@example.test", "second-pass-2"); err != nil {
		t.Fatal("reset not applied")
	}
	t.Setenv("ADMIN_PASSWORD", "third-pass-3")
	svc.EnsureFirstAdmin(t.Context()) // same id: not again
	if _, err := svc.SignIn(t.Context(), "boss@example.test", "second-pass-2"); err != nil {
		t.Fatal("reset applied twice")
	}
}

func TestAdminSetsRoles(t *testing.T) {
	svc := app.New(store.NewMemory(), nil, []byte("s"))
	admin := app.Actor{ID: "a", Roles: []string{app.RoleAdmin}}
	sup := app.Actor{ID: "s", Roles: []string{app.RoleSupervisor}}
	if _, err := svc.SaveProfile(t.Context(), admin, &store.UserProfile{ID: "u1", Roles: []string{"manager"}, Active: true}); err != nil {
		t.Fatal(err)
	}
	if u, _ := svc.S.GetUser(t.Context(), "u1"); len(u.Roles) != 1 || u.Roles[0] != "manager" {
		t.Fatalf("roles not saved: %v", u.Roles)
	}
	if _, err := svc.SaveProfile(t.Context(), admin, &store.UserProfile{ID: "u1", Roles: []string{"cm:admin"}}); err == nil {
		t.Fatal("internal role accepted")
	}
	svc.SaveProfile(t.Context(), sup, &store.UserProfile{ID: "u1", Roles: []string{"boss"}, Active: true})
	if u, _ := svc.S.GetUser(t.Context(), "u1"); u.Roles[0] != "manager" {
		t.Fatal("supervisor changed roles")
	}
}
