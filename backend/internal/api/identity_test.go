package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const waitFlow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0">
<process id="req"><startEvent id="s"/><userTask id="review" cm:role="reviewer"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="review"/><sequenceFlow id="2" sourceRef="review" targetRef="e"/></process></definitions>`

// A case is visible to its requester's organisation and to internal staff,
// not to another organisation (403).
func TestOrganizationCaseAccessHTTP(t *testing.T) {
	svc, do := headerServer(t)
	ctx := context.Background()
	des := app.Actor{ID: "d", Roles: []string{app.RoleDesigner}}
	apr := app.Actor{ID: "a", Roles: []string{app.RoleApprover}}
	if _, err := svc.CreateProcess(ctx, des, store.ProcessDef{Key: "req", Name: "Request"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := svc.CreateDraft(ctx, des, "req", waitFlow, "", 2027)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Transition(ctx, des, v.ID, "submit"); err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"approve", "publish"} {
		if _, err := svc.Transition(ctx, apr, v.ID, x); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []string{"AG1", "AG2"} {
		if c, b := do("PUT", "/api/organizations/"+o, "boss", app.RoleAdmin, map[string]any{"name": "Agency " + o, "active": true}); c != 200 {
			t.Fatalf("org %d %s", c, b)
		}
	}
	if c, _ := do("PUT", "/api/organizations/AG3", "ext", "external", map[string]any{"name": "x", "active": true}); c != 403 {
		t.Fatalf("non-admin saved an organisation: %d", c)
	}
	for _, u := range [][2]string{{"ea", "AG1"}, {"eb", "AG2"}} {
		if c, b := do("PUT", "/api/users/"+u[0], "boss", app.RoleAdmin, map[string]any{"name": u[0], "active": true, "organization": u[1], "roles": []string{"external"}}); c != 200 {
			t.Fatalf("user %d %s", c, b)
		}
	}
	if c, _ := do("PUT", "/api/access/external", "boss", app.RoleAdmin, map[string]any{"role": "external",
		"entries": []map[string]any{{"target": "case:req", "level": "work", "ownOrganization": true, "actions": []string{"create"}}}}); c != 200 {
		t.Fatal("policy")
	}
	if c, _ := do("PUT", "/api/access/staff", "boss", app.RoleAdmin, map[string]any{"role": "staff",
		"entries": []map[string]any{{"target": "case:req", "level": "view"}}}); c != 200 {
		t.Fatal("policy")
	}
	c, b := do("POST", "/api/cases", "ea", "external", map[string]any{"processKey": "req", "fiscalYear": 2027})
	if c != 200 {
		t.Fatalf("start %d %s", c, b)
	}
	var cs struct{ ID, Organization string }
	_ = json.Unmarshal([]byte(b), &cs)
	if cs.Organization != "AG1" {
		t.Fatalf("case organisation %q", cs.Organization)
	}
	if c, _ := do("GET", "/api/cases/"+cs.ID, "ea", "external", nil); c != 200 {
		t.Fatalf("own organisation: %d", c)
	}
	if c, _ := do("GET", "/api/cases/"+cs.ID, "eb", "external", nil); c != 403 {
		t.Fatalf("other organisation: %d", c)
	}
	if c, _ := do("GET", "/api/cases/"+cs.ID, "st", "staff", nil); c != 200 {
		t.Fatalf("internal staff: %d", c)
	}
}

// Security headers, the public registration routes, the sign-in log CSV,
// and a required second factor limiting the session to its set-up.
func TestSecurityHTTP(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "boss@example.test")
	t.Setenv("ADMIN_PASSWORD", "first-pass-1")
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	s := &Server{S: svc, Local: true, PublicURL: "https://cases.example.test"}
	s.Auth = s.LocalAuth
	svc.EnsureFirstAdmin(t.Context())
	h := s.Handler()
	do := func(method, path, token string, body any, hdr ...string) (int, string, *httptest.ResponseRecorder) {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String(), w
	}
	tok := func(b string) string {
		var x struct{ Token string }
		_ = json.Unmarshal([]byte(b), &x)
		return x.Token
	}
	_, b, w := do("POST", "/api/auth/login", "", map[string]string{"email": "boss@example.test", "password": "first-pass-1"}, "X-Forwarded-Proto", "https", "User-Agent", "test-agent")
	admin := tok(b)
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "strict-origin-when-cross-origin"} {
		if w.Header().Get(k) != v {
			t.Fatalf("%s = %q", k, w.Header().Get(k))
		}
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || w.Header().Get("Strict-Transport-Security") == "" {
		t.Fatalf("csp/hsts %v", w.Header())
	}
	if c, _, w := do("GET", "/api/auth/config", "", nil); c != 200 || w.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("HSTS over plain HTTP")
	}
	// registration options and organisation search are public only while sign-up is open
	if c, _, _ := do("GET", "/api/auth/organizations?q=ag", "", nil); c != 403 {
		t.Fatalf("organisation search while closed: %d", c)
	}
	do("PUT", "/api/organizations/AG1", admin, map[string]any{"name": "Agency one", "active": true})
	do("PUT", "/api/auth/signup-settings", admin, map[string]any{"open": true, "approval": "auto", "userTypes": []map[string]any{{"key": "officer", "label": "Officer", "roles": []string{"external"}}}})
	if c, b, _ := do("GET", "/api/auth/organizations?q=one", "", nil); c != 200 || !strings.Contains(b, `"code":"AG1"`) {
		t.Fatalf("organisation search %d %s", c, b)
	}
	if c, b, _ := do("GET", "/api/auth/signup-options", "", nil); c != 200 || !strings.Contains(b, `"verify":true`) {
		t.Fatalf("options %d %s", c, b)
	}
	c, b, _ := do("POST", "/api/auth/signup", "", map[string]any{"email": "reg@agency.test", "name": "Reg", "password": "long-enough-1", "userType": "officer", "organization": "AG1"})
	if c != 200 || !strings.Contains(b, `"status":"unverified"`) {
		t.Fatalf("register %d %s", c, b)
	}
	ms, _ := svc.S.ListOutbox(t.Context(), "email", "", 10)
	if len(ms) != 1 || !strings.Contains(ms[0].Body, "https://cases.example.test/signup/verify?token=") {
		t.Fatalf("verification mail %+v", ms)
	}
	link := ms[0].Body[strings.Index(ms[0].Body, "token=")+6:]
	if c, b, _ := do("POST", "/api/auth/verify", "", map[string]string{"token": link}); c != 200 || !strings.Contains(b, "approved") {
		t.Fatalf("verify %d %s", c, b)
	}
	// required second factor: only the set-up routes until it is done
	do("PUT", "/api/security-settings", admin, map[string]any{"mfa": "required", "mfaRoles": []string{"external"}})
	_, b, _ = do("POST", "/api/auth/login", "", map[string]string{"email": "reg@agency.test", "password": "long-enough-1"})
	reg := tok(b)
	if !strings.Contains(b, `"mfaSetup":true`) {
		t.Fatalf("set-up flag %s", b)
	}
	if c, _, _ := do("GET", "/api/processes", reg, nil); c != 403 {
		t.Fatalf("session before set-up reached the app: %d", c)
	}
	if c, b, _ := do("POST", "/api/auth/mfa/totp/start", reg, nil); c != 200 || !strings.Contains(b, "otpauth://totp/") {
		t.Fatalf("start %d %s", c, b)
	}
	// sign-in log as CSV, admin only
	if c, _, _ := do("GET", "/api/signins", reg, nil); c != 403 {
		t.Fatalf("sign-in log for non-admin: %d", c)
	}
	c, b, w = do("GET", "/api/signins?format=csv&email=reg@", admin, nil)
	if c != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") || !strings.Contains(b, "reg@agency.test,reg@agency.test,success") {
		t.Fatalf("csv %d %s", c, b)
	}
	c, b, _ = do("GET", "/api/signins?result=success&email=boss", admin, nil)
	if c != 200 || !strings.Contains(b, "test-agent") {
		t.Fatalf("log %d %s", c, b)
	}
	if c, _, _ := do("POST", "/api/auth/logout", admin, nil); c != 200 {
		t.Fatal("logout")
	}
	if c, _, _ := do("GET", "/api/processes", admin, nil); c != 401 {
		t.Fatalf("token after sign-out: %d", c)
	}
}
