package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// 0.9: pages get a cookie, never the token; changes asked for with the
// cookie have to come from the pages; programs go on using the token.
func TestBrowserSessions(t *testing.T) {
	ctx := context.Background()
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	adm := app.Actor{ID: "seed", Roles: []string{app.RoleAdmin}}
	for _, tn := range []string{"", "other"} {
		c := ctx
		if tn != "" {
			c = store.WithTenant(ctx, tn)
		}
		_ = svc.S.PutUser(c, &store.UserProfile{ID: "a@x.test", Email: "a@x.test", Name: "A", Roles: []string{app.RoleAdmin}, Active: true})
		if err := svc.SetUserPassword(c, adm, "a@x.test", "first-pass-1", false); err != nil {
			t.Fatal(err)
		}
	}
	srv := &Server{S: svc, Local: true}
	srv.Auth = srv.LocalAuth
	h := srv.Handler()
	do := func(method, path, body string, hdr map[string]string, cs ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		for _, c := range cs {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	page := map[string]string{"X-CM": "1", "Sec-Fetch-Site": "same-origin"}
	login := `{"email":"a@x.test","password":"first-pass-1"}`

	// a program: the token, no cookie
	w := do("POST", "/api/auth/login", login, nil)
	var res struct{ Token, Expires string }
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if w.Code != 200 || res.Token == "" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("program sign-in: %d %s", w.Code, w.Body)
	}
	if w := do("PUT", "/api/theme", `{"product":"P"}`, map[string]string{"Authorization": "Bearer " + res.Token}); w.Code != 200 {
		t.Fatalf("a program's change: %d %s", w.Code, w.Body)
	}
	// a page: the cookie, no token
	w = do("POST", "/api/auth/login", login, page)
	res.Token = ""
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	cs := w.Result().Cookies()
	if w.Code != 200 || res.Token != "" || res.Expires == "" || len(cs) != 1 || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteStrictMode || strings.Contains(w.Body.String(), "cm1.") {
		t.Fatalf("page sign-in: %d %s %v", w.Code, w.Body, cs)
	}
	c := cs[0]
	if w := do("GET", "/api/me", "", nil, c); w.Code != 200 {
		t.Fatalf("reading with the cookie: %d", w.Code)
	}
	if w := do("PUT", "/api/theme", `{"product":"P"}`, page, c); w.Code != 200 {
		t.Fatalf("a page's change: %d %s", w.Code, w.Body)
	}
	for name, hdr := range map[string]map[string]string{
		"a form of another site":   nil,
		"a script of another site": {"X-CM": "1", "Sec-Fetch-Site": "cross-site"},
		"a neighbouring host":      {"X-CM": "1", "Sec-Fetch-Site": "same-site"},
	} {
		for _, m := range [][2]string{{"PUT", "/api/theme"}, {"POST", "/api/theme"}, {"POST", "/api/auth/logout"}} {
			x := map[string]string{}
			for k, v := range hdr {
				x[k] = v
			}
			if m[0] == "POST" && m[1] == "/api/theme" {
				x["X-HTTP-Method-Override"] = "PUT"
			}
			if w := do(m[0], m[1], `{"product":"Evil"}`, x, c); w.Code != http.StatusForbidden {
				t.Errorf("%s: %s %s gave %d", name, m[0], m[1], w.Code)
			}
		}
	}
	// the cookie of one organisation is nothing in another
	if w := do("GET", "/other/api/me", "", nil, c); w.Code != http.StatusUnauthorized && w.Code != http.StatusNotFound {
		t.Fatalf("cookie used in another organisation: %d", w.Code)
	}
	// signing out ends the session itself, not only the cookie
	w = do("POST", "/api/auth/logout", "", page, c)
	if out := w.Result().Cookies(); w.Code != 200 || len(out) != 1 || out[0].MaxAge >= 0 {
		t.Fatalf("sign-out: %d %v", w.Code, out)
	}
	if w := do("GET", "/api/me", "", nil, c); w.Code != http.StatusUnauthorized {
		t.Fatalf("the session outlived the sign-out: %d", w.Code)
	}
}
