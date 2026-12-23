package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A full sign-in through an outside provider: start → provider → callback
// (token call with the client secret and PKCE verifier, id_token checked,
// nonce matched) → a session of this system that works on the API; an
// unknown person is refused unless auto-create is on.
func TestOIDCSignInFlow(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	var idp *httptest.Server
	var nonce, challenge string
	subject := "p1"
	sign := func(c map[string]any) string {
		h, b := seg(map[string]string{"alg": "RS256", "kid": "k1"}), seg(c)
		sum := sha256.Sum256([]byte(h + "." + b))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		return h + "." + b + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	email := "auditor@example.org"
	idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/idp/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]string{"authorization_endpoint": idp.URL + "/idp/auth",
				"token_endpoint": idp.URL + "/idp/token", "jwks_uri": idp.URL + "/idp/jwks"})
		case "/idp/jwks":
			json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kid": "k1", "kty": "RSA",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
		case "/idp/token":
			id, sec, _ := r.BasicAuth()
			_ = r.ParseForm()
			sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
			if id != "cm" || sec != "s3cret" || r.PostForm.Get("code") != "c1" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"id_token": sign(map[string]any{"iss": idp.URL + "/idp", "aud": "cm",
				"exp": time.Now().Add(time.Hour).Unix(), "sub": subject, "email": email, "name": "Auditor", "nonce": nonce, "sid": "S1"})})
		}
	}))
	defer idp.Close()

	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	ctx := context.Background()
	_ = svc.S.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Name: "Auditor", Roles: []string{"auditor"}, Active: true})
	srv := &Server{S: svc, Local: true, PublicURL: "https://cm.example"}
	srv.Auth = srv.LocalAuth
	srv.OIDCSignIn = &OIDCSignIn{Issuer: idp.URL + "/idp", ClientID: "cm", ClientSecret: "s3cret", Name: "Test", StateKey: []byte("k")}
	h := srv.Handler()

	run := func() (*httptest.ResponseRecorder, url.Values) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/auth/oidc/start", nil))
		loc, _ := url.Parse(w.Header().Get("Location"))
		q := loc.Query()
		nonce, challenge = q.Get("nonce"), q.Get("code_challenge")
		if !strings.HasPrefix(loc.String(), idp.URL+"/idp/auth") || q.Get("redirect_uri") != "https://cm.example/default/api/auth/oidc/callback" {
			t.Fatalf("start: %d %s %s", w.Code, loc, w.Body.String())
		}
		r := httptest.NewRequest("GET", "/api/auth/oidc/callback?code=c1&state="+url.QueryEscape(q.Get("state")), nil)
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		w2 := httptest.NewRecorder()
		h.ServeHTTP(w2, r)
		back, _ := url.Parse(w2.Header().Get("Location"))
		frag, _ := url.ParseQuery(back.EscapedFragment())
		return w2, frag
	}
	w1, frag := run()
	var cookie *http.Cookie
	for _, c := range w1.Result().Cookies() {
		if c.Name == "__Host-cm_default" {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || frag.Get("token") != "" || frag.Get("exp") == "" {
		t.Fatalf("session cookie %+v, hand-back %v", cookie, frag)
	}
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), email) {
		t.Fatalf("session does not work: %d %s", w.Code, w.Body.String())
	}
	// the provider's back-channel sign-out ends it
	lt := sign(map[string]any{"iss": idp.URL + "/idp", "aud": "cm", "exp": time.Now().Add(time.Minute).Unix(), "sid": "S1",
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}})
	bw := httptest.NewRecorder()
	br := httptest.NewRequest("POST", "/api/auth/oidc/backchannel", strings.NewReader("logout_token="+lt))
	br.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.ServeHTTP(bw, br)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if bw.Code != 200 || w.Code != 401 {
		t.Fatalf("back-channel sign-out: %d then %d", bw.Code, w.Code)
	}
	// a state from elsewhere is refused
	w3 := httptest.NewRecorder()
	h.ServeHTTP(w3, httptest.NewRequest("GET", "/api/auth/oidc/callback?code=c1&state=forged", nil))
	if !strings.Contains(w3.Header().Get("Location"), "error=") {
		t.Fatal("forged state accepted")
	}
	// someone without an account here is refused
	email, subject = "stranger@example.org", "p2"
	if w4, frag := run(); frag.Get("exp") != "" || frag.Get("error") == "" {
		t.Fatalf("unknown person signed in: %v %d %s %s", frag, w4.Code, w4.Header().Get("Location"), w4.Body.String())
	}
}
