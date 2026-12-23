package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The secret of another system opens cases, work and files of its app, and no
// other address.
func TestSystemReachesOnlyItsApp(t *testing.T) {
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	h := (&Server{S: svc}).Handler()
	ctx := t.Context()
	admin := app.SystemActor("seed", app.RoleAdmin, app.RoleDesigner)
	c := store.AppContent{Name: store.Text{Th: "alpha"}, Roles: []store.AppRole{{Key: "clerk", Name: store.Text{Th: "clerk"}}}}
	a := &store.App{Key: "alpha", Status: "live", Live: 1, Last: 1, Draft: c}
	if err := svc.S.PutApp(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := svc.S.PutAppRelease(ctx, &store.AppRelease{App: "alpha", No: 1, Status: "live", Content: c}); err != nil {
		t.Fatal(err)
	}
	sa, err := svc.AddServiceAccount(ctx, admin, "alpha", app.ServiceAccount{Name: "ERP", Roles: []string{"clerk"}}, 10)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, secret string, more ...string) int {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+secret)
		r.Header.Set("X-User", "boss") // counts for nothing beside a secret
		r.Header.Set("X-Roles", app.RoleAdmin)
		for i := 0; i+1 < len(more); i += 2 {
			r.Header.Set(more[i], more[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, p := range []string{"/api/cases", "/api/work"} {
		if c := do("GET", p, sa.Secret); c != 200 {
			t.Fatalf("%s: %d", p, c)
		}
	}
	for _, p := range []string{"/api/me", "/api/users", "/api/worklist", "/api/apps/alpha/systems", "/api/settings", "/api/casesx", "/api/audit", "/api/cases/../users", "/api/work/fields", "/api/work/steps"} {
		if c := do("GET", p, sa.Secret); c == 200 {
			t.Fatalf("%s is open to a system", p)
		}
	}
	for _, x := range [][]string{{"X-App", "beta"}, {"X-App-Draft", "1"}, {"X-View-As", app.RoleAdmin}} {
		if c := do("GET", "/api/cases", sa.Secret, x...); c != 403 {
			t.Fatalf("%v: %d", x, c)
		}
	}
	if _, err := svc.FlushTraffic(ctx); err != nil {
		t.Fatal(err)
	}
	if l, err := svc.S.SearchTraffic(ctx, store.TrafficQuery{To: time.Now().Add(time.Hour), User: "svc:alpha/" + sa.ID, Limit: 100}); err != nil || len(l) < 5 || l[0].IP == "" {
		t.Fatalf("the use by a system is not in the traffic data: %v %v", l, err)
	}
	if c := do("GET", "/api/cases", sa.Secret+"x"); c != 401 {
		t.Fatalf("a wrong secret: %d", c)
	}
	if c := do("GET", "/api/cases", "cms_nothing"); c != 401 {
		t.Fatalf("no secret at all: %d", c)
	}
}
