package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Pages for everyone answer without a sign-in, nothing else does, and codes
// cannot be guessed at length.
func TestPublicHTTP(t *testing.T) {
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	ctx := context.Background()
	for id, c := range map[string]store.NewsContent{"open": {Title: store.Text{Th: "ข่าว <b>"}, Public: true}, "inner": {Title: store.Text{Th: "ภายใน"}}} {
		c := c
		if err := svc.S.PutNews(ctx, &store.News{ID: id, State: "done", Live: &c, Draft: c}); err != nil {
			t.Fatal(err)
		}
	}
	srv := &Server{S: svc, Local: true}
	srv.Auth = srv.LocalAuth
	h := srv.Handler()
	call := func(method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-CM", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, b := call("GET", "/api/public", ""); code != 200 || !strings.Contains(b, `"open"`) || strings.Contains(b, "ภายใน") {
		t.Fatal(code, b)
	}
	if code, b := call("GET", "/api/public/news.rss", ""); code != 200 || !strings.Contains(b, "ข่าว &lt;b&gt;") || strings.Contains(b, "ภายใน") {
		t.Fatal(code, b)
	}
	for path, want := range map[string]int{"/api/public/news/open": 200, "/api/public/news/inner": 404, "/api/public/files/x": 404, "/api/public/services/a/b": 404,
		"/api/cases": 401, "/api/news": 401, "/api/publicx": 401, "/api/files/x": 401, "/api/purposes": 401} {
		if code, b := call("GET", path, ""); code != want {
			t.Fatal(path, code, b)
		}
	}
	last := 0
	for range 40 {
		last, _ = call("POST", "/api/public/track", `{"code":"AAAA-AAAA-AAAA"}`)
	}
	if last != http.StatusTooManyRequests {
		t.Fatal("codes can be guessed without end", last)
	}
}
