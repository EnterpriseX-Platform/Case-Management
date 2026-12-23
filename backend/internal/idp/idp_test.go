package idp_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/api"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/idp"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const secret = "0123456789abcdef0123456789abcdef-cm"

// The whole round on real HTTP servers: the application (this system's API
// with its outside sign-in pointed at the provider) sends the browser to the
// provider, the person signs in on its page, the application swaps the code
// on the server and gets a session. A second sign-in needs no form (single
// sign-on); codes work once; signing out at the provider ends the
// application's session over the back-channel.
func TestIdentityRound(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	svc := app.New(st, nil, []byte("secret"))
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	email := "auditor@example.org"
	_ = st.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Name: "Auditor One", Roles: []string{"auditor"}, Active: true})
	if err := svc.SetUserPassword(ctx, admin, email, "Correct-Horse-9", false); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	defer ts.Close()
	issuer := ts.URL + "/idp"

	appSrv := &api.Server{S: svc, Local: true, PublicURL: ts.URL}
	appSrv.Auth = appSrv.LocalAuth
	clientsFile := `[{"client_id":"cm","client_name":"Case Management","redirect_uris":["` + ts.URL + `/default/api/auth/oidc/callback"],
	  "post_logout_redirect_uris":["` + ts.URL + `/default/login"],"backchannel_logout_uri":"` + ts.URL + `/default/api/auth/oidc/backchannel"}]`
	clients, err := idp.ParseClients([]byte(clientsFile), []byte(`{"cm":"`+secret+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	// clients must be safe: http to a non-local host is refused
	if _, err := idp.ParseClients([]byte(`[{"client_id":"x","redirect_uris":["http://evil.example/cb"]}]`), []byte(`{"x":"`+secret+`"}`)); err == nil {
		t.Fatal("plain http redirect accepted")
	}
	p, err := idp.New(ctx, idp.Config{Issuer: issuer, Clients: clients, Docs: st, Svc: svc, FormKey: []byte("k")})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/idp/", p.Handler())
	appSrv.OIDCSignIn = &api.OIDCSignIn{Issuer: issuer, ClientID: "cm", ClientSecret: secret, Name: "Case Management ID", StateKey: []byte("s")}
	appH := appSrv.Handler()
	mux.Handle("/api/", appH)
	mux.Handle("/default/api/", appH)
	mux.HandleFunc("/default/auth/sso", func(w http.ResponseWriter, r *http.Request) {}) // the web page; the token is in the fragment

	jar, _ := cookiejar.New(nil)
	var last *url.URL
	browser := &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		last = r.URL
		if r.URL.Path == "/default/auth/sso" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	get := func(u string) (*http.Response, string) {
		res, err := browser.Get(u)
		if err != nil && !errors.Is(err, http.ErrUseLastResponse) {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return res, string(b)
	}
	tokenRe := regexp.MustCompile(`name="t" value="([^"]+)"`)
	frag := func() url.Values {
		if last == nil || last.Path != "/default/auth/sso" {
			t.Fatalf("did not come back to the application: %v", last)
		}
		v, _ := url.ParseQuery(last.EscapedFragment())
		return v
	}

	// 1. start → the provider's sign-in page
	res, body := get(ts.URL + "/api/auth/oidc/start?login_hint=" + url.QueryEscape(email))
	if !strings.Contains(res.Request.URL.Path, "/idp/signin/") || !strings.Contains(body, `value="`+email+`"`) || !strings.Contains(body, "go back to Case Management") {
		t.Fatalf("sign-in page: %s %s", res.Request.URL, body[:min(300, len(body))])
	}
	form := res.Request.URL.String()
	tok := tokenRe.FindStringSubmatch(body)[1]
	// a wrong password stays on the form
	res, err = browser.PostForm(form, url.Values{"t": {tok}, "email": {email}, "password": {"wrong"}})
	if err != nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: %v %v", res.StatusCode, err)
	}
	res.Body.Close()
	// a form without its token is refused
	res, _ = browser.PostForm(form, url.Values{"t": {"x"}, "email": {email}, "password": {"Correct-Horse-9"}})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("form token not checked: %d", res.StatusCode)
	}
	res.Body.Close()
	// 2. the right password → back at the application with a session
	res, err = browser.PostForm(form, url.Values{"t": {tok}, "email": {email}, "password": {"Correct-Horse-9"}})
	if err != nil && !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatal(err)
	}
	res.Body.Close()
	// the page learns who signed in, never the token: that is in the cookie
	session := func() string {
		if frag().Get("token") != "" || frag().Get("exp") == "" {
			t.Fatalf("hand-back: %v", frag())
		}
		u, _ := url.Parse(ts.URL)
		for _, c := range browser.Jar.Cookies(u) {
			if c.Name == "cm_default" {
				return c.Value
			}
		}
		return ""
	}
	f := session()
	if f == "" {
		t.Fatalf("no session: %v", frag())
	}
	me := func(token string) int {
		r := httptest.NewRequest("GET", "/api/me", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		appH.ServeHTTP(w, r)
		return w.Code
	}
	if c := me(f); c != 200 {
		t.Fatalf("session does not work: %d", c)
	}
	// 3. single sign-on: a second start needs no form
	last = nil
	get(ts.URL + "/api/auth/oidc/start")
	second := session()
	if second == "" {
		t.Fatal("single sign-on asked again")
	}
	// 4. sign out at the provider: the back-channel ends the application's sessions
	get(issuer + "/logout")
	deadline := time.Now().Add(3 * time.Second)
	for me(second) == 200 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if me(second) != 401 || me(f) != 401 {
		t.Fatal("the provider's sign-out did not end the application's sessions")
	}
	// and the next start asks for the password again
	last = nil
	res, _ = get(ts.URL + "/api/auth/oidc/start")
	if !strings.Contains(res.Request.URL.Path, "/idp/signin/") {
		t.Fatalf("signed out but not asked to sign in: %s", res.Request.URL)
	}
}

// The token endpoint: client secret, one use per code, the PKCE verifier,
// the same redirect address. Discovery and keys are public.
func TestTokenEndpointRules(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	svc := app.New(st, nil, []byte("secret"))
	email := "a@example.org"
	_ = st.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Name: "A", Active: true})
	_ = svc.SetUserPassword(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, email, "Correct-Horse-9", false)
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	defer ts.Close()
	cb := ts.URL + "/cb"
	clients, _ := idp.ParseClients([]byte(`[{"client_id":"c1","redirect_uris":["`+cb+`"]}]`), []byte(`{"c1":"`+secret+`"}`))
	p, err := idp.New(ctx, idp.Config{Issuer: ts.URL + "/idp", Clients: clients, Docs: st, Svc: svc, FormKey: []byte("k")})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/idp/", p.Handler())
	var d map[string]any
	r, _ := http.Get(ts.URL + "/idp/.well-known/openid-configuration")
	_ = json.NewDecoder(r.Body).Decode(&d)
	if d["issuer"] != ts.URL+"/idp" || d["token_endpoint"] != ts.URL+"/idp/token" {
		t.Fatalf("discovery: %v", d)
	}
	// get a code by signing in (verifier "v...v": its S256 challenge below)
	verifier := strings.Repeat("v", 43)
	h := sha256b64(verifier)
	jar, _ := cookiejar.New(nil)
	var code string
	br := &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), cb) {
			code = r.URL.Query().Get("code")
			return http.ErrUseLastResponse
		}
		return nil
	}}
	q := url.Values{"client_id": {"c1"}, "redirect_uri": {cb}, "response_type": {"code"}, "scope": {"openid email"},
		"code_challenge": {h}, "code_challenge_method": {"S256"}, "nonce": {"n1"}, "state": {"s1"}}
	res, _ := br.Get(ts.URL + "/idp/auth?" + q.Encode())
	b, _ := io.ReadAll(res.Body)
	tok := regexp.MustCompile(`name="t" value="([^"]+)"`).FindStringSubmatch(string(b))[1]
	res, _ = br.PostForm(res.Request.URL.String(), url.Values{"t": {tok}, "email": {email}, "password": {"Correct-Horse-9"}})
	if code == "" {
		t.Fatal("no code")
	}
	swap := func(id, sec, code, ver, ru string) int {
		req, _ := http.NewRequest("POST", ts.URL+"/idp/token", strings.NewReader(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {ver}, "redirect_uri": {ru}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(id, sec)
		r, _ := http.DefaultClient.Do(req)
		r.Body.Close()
		return r.StatusCode
	}
	if c := swap("c1", "wrong-secret-wrong-secret-wrong-secret", code, verifier, cb); c != 401 {
		t.Fatalf("bad secret: %d", c)
	}
	if c := swap("c1", secret, code, "another-verifier-another-verifier-another", cb); c != 400 {
		t.Fatalf("bad verifier: %d", c)
	}
	// that failed try used the code up
	if c := swap("c1", secret, code, verifier, cb); c != 400 {
		t.Fatalf("code used twice: %d", c)
	}
	// unknown client or redirect address: no redirect to it at all
	res, _ = http.Get(ts.URL + "/idp/auth?client_id=c1&redirect_uri=" + url.QueryEscape("https://evil.example/cb"))
	if res.StatusCode != 400 {
		t.Fatalf("unregistered redirect: %d", res.StatusCode)
	}
	// PKCE is required
	q.Del("code_challenge")
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, _ = cl.Get(ts.URL + "/idp/auth?" + q.Encode())
	if loc := res.Header.Get("Location"); !strings.Contains(loc, "error=invalid_request") {
		t.Fatalf("no PKCE accepted: %s", loc)
	}
}

func sha256b64(s string) string {
	h := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// The provider tells the address of the account, whatever the profile
// shows; it says how the person was checked; and signing out never moves
// the clock that checks other people's tokens.
func TestClaimsAndSignOutClock(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	svc := app.New(st, nil, []byte("secret"))
	email := "eve@example.org"
	_ = st.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Name: "Eve", Active: true})
	_ = svc.SetUserPassword(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, email, "Correct-Horse-9", false)
	u, _ := st.GetUser(ctx, email)
	u.Email = "boss@example.org" // saved before the fix
	_ = st.PutUser(ctx, u)
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	defer ts.Close()
	cb := ts.URL + "/cb"
	clients, _ := idp.ParseClients([]byte(`[{"client_id":"c1","redirect_uris":["`+cb+`"]}]`), []byte(`{"c1":"`+secret+`"}`))
	p, err := idp.New(ctx, idp.Config{Issuer: ts.URL + "/idp", Clients: clients, Docs: st, Svc: svc, FormKey: []byte("k")})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/idp/", p.Handler())
	jar, _ := cookiejar.New(nil)
	code := ""
	br := &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), cb) {
			code = r.URL.Query().Get("code")
			return http.ErrUseLastResponse
		}
		return nil
	}}
	verifier := strings.Repeat("v", 43)
	q := url.Values{"client_id": {"c1"}, "redirect_uri": {cb}, "response_type": {"code"}, "scope": {"openid email"},
		"code_challenge": {sha256b64(verifier)}, "code_challenge_method": {"S256"}}
	res, _ := br.Get(ts.URL + "/idp/auth?" + q.Encode())
	b, _ := io.ReadAll(res.Body)
	tok := regexp.MustCompile(`name="t" value="([^"]+)"`).FindStringSubmatch(string(b))[1]
	_, _ = br.PostForm(res.Request.URL.String(), url.Values{"t": {tok}, "email": {email}, "password": {"Correct-Horse-9"}})
	rq, _ := http.NewRequest("POST", ts.URL+"/idp/token", strings.NewReader(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {cb}, "code_verifier": {verifier}}.Encode()))
	rq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rq.SetBasicAuth("c1", secret)
	res, err = http.DefaultClient.Do(rq)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID     string `json:"id_token"`
		Access string `json:"access_token"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(out.ID, ".")[1])
	var c map[string]any
	_ = json.Unmarshal(raw, &c)
	if c["email"] != email || !strings.Contains(string(raw), `"amr":["pwd"]`) {
		t.Fatalf("claims: %s", raw)
	}
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			for j := 0; j < 20; j++ {
				if r, err := http.Get(ts.URL + "/idp/logout?id_token_hint=" + out.ID); err == nil {
					r.Body.Close()
				}
			}
			done <- struct{}{}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	// a request that starts and expires by the clock still works
	res, _ = http.Get(ts.URL + "/idp/auth?" + q.Encode())
	b, _ = io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(b), `name="password"`) {
		t.Fatalf("sign-in after many sign-outs: %d", res.StatusCode)
	}
}
