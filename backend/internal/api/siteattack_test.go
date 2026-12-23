package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// What a shared cache keeps of one organisation may not answer for another:
// both ask the same address, only the headers differ. And the domain of
// somebody else is told nothing about its other names.
func TestSiteAnswersAreKeptApart(t *testing.T) {
	st := store.NewMemory()
	srv := &Server{S: app.New(st, nil, []byte("x")), Local: true}
	srv.Auth = srv.LocalAuth
	h := srv.Handler()
	call := func(head map[string]string) http.Header {
		r := httptest.NewRequest("GET", "/api/public/news.rss", nil).WithContext(context.Background())
		for k, v := range head {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		return w.Header()
	}
	vary := strings.Join(call(nil).Values("Vary"), ", ")
	for _, x := range []string{"X-Tenant", "X-App", "X-Site"} {
		if !strings.Contains(vary, x) {
			t.Fatal("kept for every organisation:", vary)
		}
	}
	if x := call(map[string]string{"X-Forwarded-Proto": "https"}).Get("Strict-Transport-Security"); !strings.Contains(x, "includeSubDomains") {
		t.Fatal(x)
	}
	if x := call(map[string]string{"X-Forwarded-Proto": "https", "X-Own-Domain": "1"}).Get("Strict-Transport-Security"); x == "" || strings.Contains(x, "includeSubDomains") {
		t.Fatal("a rule for names that are not ours:", x)
	}
}

// Somebody with an account cannot ring the office without end, and the link
// of the letter opens nothing without the password it was asked for with.
func TestSiteAccountsAtTheDoor(t *testing.T) {
	app.PasswordCost = bcrypt.MinCost
	t.Setenv("PUBLIC_WEB_URL", "http://case.example.test")
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	ctx := context.Background()
	st := store.NewMemory()
	svc := app.New(st, nil, []byte("secret"))
	if err := st.PutApp(ctx, &store.App{Key: "front", Status: "live", Live: 1}); err != nil {
		t.Fatal(err)
	}
	c := store.AppContent{Name: store.Text{Th: "หน้าบ้าน"}, Site: &store.AppSite{On: true, Title: store.Text{Th: "บริการ"}, Accounts: "offered"}}
	if err := st.PutAppRelease(ctx, &store.AppRelease{App: "front", No: 1, Status: "live", Content: c}); err != nil {
		t.Fatal(err)
	}
	srv := &Server{S: svc, Local: true}
	srv.Auth = srv.LocalAuth
	srv.limOnce.Do(func() { srv.lim = &limiter{rate: 1e6, burst: 1e6, buckets: map[string]*bucket{}} })
	v := visit{t, srv.Handler()}
	page := map[string]string{"X-CM": "1", "X-Site": "1", "X-App": "front"}
	svc.SignUpOutside(ctx, "front", app.SiteSignUp{Name: "Ann", Email: "ann@example.test", Password: "Visitor-pass-1"})
	ms, _ := st.ListOutbox(ctx, "", "", 5)
	if len(ms) != 1 {
		t.Fatal(ms)
	}
	_, x, _ := strings.Cut(ms[0].Body, "/signup/verify#")
	token, _, _ := strings.Cut(x, "\n")
	if w := v.call("POST", "/api/auth/verify", `{"token":"`+token+`"}`, page); w.Code != 400 || cookieOf(w) != "" {
		t.Fatal(w.Code, w.Body)
	}
	w := v.call("POST", "/api/auth/verify", `{"token":"`+token+`","password":"Visitor-pass-1"}`, page)
	if w.Code != 200 || cookieOf(w) == "" {
		t.Fatal(w.Code, w.Body)
	}
	page["Cookie"] = cookieOf(w)
	for _, path := range []string{"/api/me/site/x/ask", "/api/me/site/x/talk", "/api/my/requests"} {
		last := 0
		for i := 0; i < 80 && last != 429; i++ {
			last = v.call("POST", path, `{}`, page).Code
		}
		if last != 429 {
			t.Error("without end:", path, last)
		}
	}
}
