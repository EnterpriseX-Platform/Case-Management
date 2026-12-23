package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// routesOf reads every route from the source: one that is written tomorrow
// is in the walk without anybody thinking of it.
func routesOf(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	re, seen, out := regexp.MustCompile(`"((?:GET|POST|PUT|PATCH|DELETE) /api/[^"\s]*)"`), map[string]bool{}, []string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if !seen[m[1]] {
				seen[m[1]], out = true, append(out, m[1])
			}
		}
	}
	if len(out) < 300 {
		t.Fatal("the routes were not found", len(out))
	}
	return out
}

type visit struct {
	t *testing.T
	h http.Handler
}

func (v visit) call(method, path, body string, head map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for k, x := range head {
		r.Header.Set(k, x)
	}
	w := httptest.NewRecorder()
	v.h.ServeHTTP(w, r)
	return w
}

func cookieOf(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Value != "" {
			return c.Name + "=" + c.Value
		}
	}
	return ""
}

// An account of the public reaches what is on the list and nothing else, and
// neither session does for the other.
func TestOutsideAccountReachesNothingElse(t *testing.T) {
	app.PasswordCost = bcrypt.MinCost
	t.Setenv("PUBLIC_WEB_URL", "http://case.example.test")
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	ctx := context.Background()
	st := store.NewMemory()
	svc := app.New(st, nil, []byte("secret"))
	if err := svc.S.PutApp(ctx, &store.App{Key: "front", Status: "live", Live: 1}); err != nil {
		t.Fatal(err)
	}
	c := store.AppContent{Name: store.Text{Th: "หน้าบ้าน"}, Site: &store.AppSite{On: true, Title: store.Text{Th: "บริการ"}, Accounts: "offered"}}
	if err := svc.S.PutAppRelease(ctx, &store.AppRelease{App: "front", No: 1, Status: "live", Content: c}); err != nil {
		t.Fatal(err)
	}
	srv := &Server{S: svc, Local: true}
	srv.Auth = srv.LocalAuth
	srv.limOnce.Do(func() { srv.lim = &limiter{rate: 1e6, burst: 1e6, buckets: map[string]*bucket{}} })
	v := visit{t, srv.Handler()}
	t.Setenv("ADMIN_EMAIL", "boss@example.test")
	t.Setenv("ADMIN_PASSWORD", "Staff-pass-1")
	svc.EnsureFirstAdmin(ctx)
	page := map[string]string{"X-CM": "1", "X-Site": "1", "X-App": "front"}
	staff := map[string]string{"X-CM": "1"}

	// somebody makes an account; the same address as an official, with another password
	if w := v.call("POST", "/api/public/site/signup", `{"name":"Somsri","email":"boss@example.test","password":"Visitor-pass-1"}`, page); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	token := ""
	for i := 0; i < 200 && token == ""; i++ {
		ms, _ := st.ListOutbox(ctx, "", "", 50)
		for _, m := range ms {
			if _, x, ok := strings.Cut(m.Body, "/signup/verify#"); ok {
				token, _, _ = strings.Cut(x, "\n")
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if token == "" {
		t.Fatal("no letter")
	}
	if w := v.call("POST", "/api/auth/verify", `{"token":"`+token+`","password":"Visitor-pass-1"}`, page); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	login := func(pw string, head map[string]string) *httptest.ResponseRecorder {
		return v.call("POST", "/api/auth/login", `{"email":"boss@example.test","password":"`+pw+`"}`, head)
	}
	if w := login("Visitor-pass-1", staff); w.Code != 401 {
		t.Fatal("an account of the public signs in to the organisation", w.Code)
	}
	if w := v.call("POST", "/api/auth/login", `{"email":"web:boss@example.test","password":"Visitor-pass-1"}`, staff); w.Code != 401 {
		t.Fatal("… by its inner name", w.Code)
	}
	if w := login("Staff-pass-1", page); w.Code != 401 {
		t.Fatal("an official signs in on the site", w.Code)
	}
	out, in := cookieOf(login("Visitor-pass-1", page)), cookieOf(login("Staff-pass-1", staff))
	if out == "" || in == "" || strings.Split(out, "=")[0] == strings.Split(in, "=")[0] {
		t.Fatal("two sessions, two cookies", out, in)
	}
	both := map[string]string{"X-CM": "1", "Cookie": out + "; " + in}
	bothPage := map[string]string{"X-CM": "1", "X-Site": "1", "X-App": "front", "Cookie": out + "; " + in}
	if w := v.call("GET", "/api/me/site", "", bothPage); w.Code != 200 || !strings.Contains(w.Body.String(), "Somsri") {
		t.Fatal(w.Code, w.Body)
	}
	var me app.Actor
	if w := v.call("GET", "/api/me", "", bothPage); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &me) != nil || !me.Outside || len(me.Roles) != 0 {
		t.Fatal(w.Code, w.Body)
	}
	if w := v.call("GET", "/api/me", "", both); !strings.Contains(w.Body.String(), "boss@example.test") {
		t.Fatal("the organisation's pages see the visitor", w.Body)
	}
	_, tok, _ := strings.Cut(out, "=")
	_, staffTok, _ := strings.Cut(in, "=")
	if w := v.call("GET", "/api/me/site", "", map[string]string{"Authorization": "Bearer " + staffTok}); w.Code != 401 {
		t.Fatal("a staff token opens the pages of an account", w.Code)
	}
	renamed := strings.Replace(in, strings.Split(in, "=")[0], strings.Split(out, "=")[0], 1)
	if w := v.call("GET", "/api/me/site", "", map[string]string{"X-Site": "1", "Cookie": renamed}); w.Code != 401 {
		t.Fatal("… in the other cookie", w.Code)
	}

	// every route there is, with the token of the visitor in every way it can be sent
	hole := regexp.MustCompile(`\{[^}]*\}`)
	allowed := 0
	who := v.call("GET", "/api/users", "", nil).Body.String() // how a route that asks who one is answers nobody
	for _, rt := range routesOf(t) {
		method, pattern, _ := strings.Cut(rt, " ")
		path := hole.ReplaceAllString(pattern, "x")
		if strings.HasPrefix(path, "/api/public") || path == "/api/auth/logout" { // for everybody, or it ends the session
			continue
		}
		nobody := v.call(method, path, "{}", nil)
		open := nobody.Code != 401 || nobody.Body.String() != who // asks nobody who they are: signing in, calls signed with a secret
		for _, head := range []map[string]string{{"Authorization": "Bearer " + tok}, {"X-CM": "1", "X-Site": "1", "Cookie": out},
			{"Authorization": "Bearer " + tok, "X-App": "front", "X-App-Draft": "1", "X-View-As": "admin"}} {
			w := v.call(method, path, "{}", head)
			switch {
			case outsideMay[rt]:
				allowed++
				if w.Code == 403 && strings.Contains(w.Body.String(), "public pages") {
					t.Error("is on the list and refused:", rt)
				}
			case open: // then being somebody may not make a difference
				if w.Code != nobody.Code && w.Code != 403 && w.Code != 429 {
					t.Error("answers a visitor otherwise than nobody:", rt, w.Code, nobody.Code)
				}
			case w.Code != 403 || !strings.Contains(w.Body.String(), "public pages"):
				b, _ := io.ReadAll(w.Body)
				t.Error("reached:", rt, w.Code, string(b))
			}
		}
	}
	if allowed != 3*len(outsideMay) {
		t.Fatal("a route on the list is not there any more", allowed, 3*len(outsideMay))
	}
	// addresses that try to go round the list
	for _, path := range []string{"/api/me/site/../../users", "/api/me/site/%2e%2e/%2e%2e/users", "/api/v1/users", "/default/api/users", "/api//users", "/api/users/", "/api/me/site/x/y"} {
		if w := v.call("GET", path, "", map[string]string{"Authorization": "Bearer " + tok}); w.Code == 200 {
			t.Error("a way round:", path, w.Body)
		}
	}
	if w := v.call("POST", "/api/me", "{}", map[string]string{"Authorization": "Bearer " + tok, "X-HTTP-Method-Override": "PUT"}); w.Code == 200 {
		t.Error("a method in disguise")
	}
	// nobody of the organisation meets them
	for _, path := range []string{"/api/users", "/api/me/profile", "/api/role-names"} {
		if w := v.call("GET", path, "", both); strings.Contains(w.Body.String(), "Somsri") || strings.Contains(w.Body.String(), "web:") {
			t.Error("seen by the organisation:", path, w.Body)
		}
	}
	if got := svc.TenantsFor(ctx, "web:boss@example.test"); len(got) != 0 {
		t.Error(got)
	}
	// closed: at once
	os, err := svc.Outsiders(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}})
	if err != nil || len(os) != 1 {
		t.Fatal(os, err)
	}
	if _, err := svc.SetOutsider(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, os[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if w := v.call("GET", "/api/me/site", "", bothPage); w.Code != 401 {
		t.Fatal("a closed account goes on", w.Code)
	}
}
