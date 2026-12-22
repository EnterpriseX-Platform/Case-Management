package idp_test

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/idp"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// One provider for every organisation: its own address signs in and goes to
// the person's organisation; a client address with {tenant} is only given a
// code for the person's own organisation.
func TestRootProvider(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	svc := app.New(st, nil, []byte("secret"))
	email := "a@example.org"
	_ = st.PutUser(ctx, &store.UserProfile{ID: email, Email: email, Name: "A", Active: true})
	_ = svc.SetUserPassword(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, email, "Correct-Horse-9", false)
	both := "both@example.org"
	_ = st.PutUser(ctx, &store.UserProfile{ID: both, Email: both, Name: "B", Active: true})
	_ = svc.SetUserPassword(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, both, "Correct-Horse-9", false)
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	defer ts.Close()
	clients, err := idp.ParseClients([]byte(`[{"client_id":"cm","redirect_uris":["`+ts.URL+`/{tenant}/cb"]}]`), []byte(`{"cm":"`+secret+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	p, err := idp.New(ctx, idp.Config{Issuer: ts.URL + "/idp", Clients: clients, Docs: st, Svc: svc, FormKey: []byte("k"),
		TenantOf: func(_ context.Context, e string) []idp.Org {
			switch e {
			case email:
				return []idp.Org{{Key: "acme"}}
			case "both@example.org":
				return []idp.Org{{Key: "acme", Name: "Acme"}, {Key: "beta", Name: "Beta"}}
			}
			return nil
		},
		Home: func(tn string) string { return "/" + tn + "/" }})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/idp", p.Handler())
	mux.Handle("/idp/", p.Handler())
	var last *url.URL
	jar, _ := cookiejar.New(nil)
	br := &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		last = r.URL
		if !strings.HasPrefix(r.URL.Path, "/idp") {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	tok := regexp.MustCompile(`name="t" value="([^"]+)"`)
	// the provider's own address: sign-in form, then the organisation's home
	res, _ := br.Get(ts.URL + "/idp")
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(res.Request.URL.Path, "/idp/signin/") {
		t.Fatalf("no sign-in form: %s", res.Request.URL)
	}
	form := res.Request.URL.String()
	res, _ = br.PostForm(form, url.Values{"t": {tok.FindStringSubmatch(string(b))[1]}, "email": {"nobody@example.org"}, "password": {"x"}})
	if res.StatusCode != 401 {
		t.Fatalf("unknown person: %d", res.StatusCode)
	}
	_, _ = br.PostForm(form, url.Values{"t": {tok.FindStringSubmatch(string(b))[1]}, "email": {email}, "password": {"Correct-Horse-9"}})
	if last == nil || last.Path != "/acme/" {
		t.Fatalf("not sent home: %v", last)
	}
	// signed in: a client for the same organisation gets a code at once
	q := url.Values{"client_id": {"cm"}, "response_type": {"code"}, "scope": {"openid"}, "code_challenge": {sha256b64(strings.Repeat("v", 43))},
		"code_challenge_method": {"S256"}, "state": {"s"}, "nonce": {"n"}}
	q.Set("redirect_uri", ts.URL+"/acme/cb")
	last = nil
	_, _ = br.Get(ts.URL + "/idp/auth?" + q.Encode())
	if last == nil || last.Path != "/acme/cb" || last.Query().Get("code") == "" {
		t.Fatalf("single sign-on for own organisation: %v", last)
	}
	// another organisation's address: no code, the sign-in form instead
	q.Set("redirect_uri", ts.URL+"/other/cb")
	last = nil
	res, _ = br.Get(ts.URL + "/idp/auth?" + q.Encode())
	if !strings.Contains(res.Request.URL.Path, "/idp/signin/") {
		t.Fatalf("another organisation got a sign-in: %v", last)
	}
	// the account is in another organisation: the same answer as a wrong password
	b, _ = io.ReadAll(res.Body)
	res, _ = br.PostForm(res.Request.URL.String(), url.Values{"t": {tok.FindStringSubmatch(string(b))[1]}, "email": {email}, "password": {"wrong"}})
	b, _ = io.ReadAll(res.Body)
	if res.StatusCode != 401 || strings.Contains(string(b), "another organisation") || !strings.Contains(string(b), "e-mail or password is not right") {
		t.Fatalf("organisation told before the password: %d", res.StatusCode)
	}
	// in two organisations: a wrong password is just wrong; the right one asks which
	jar2, _ := cookiejar.New(nil)
	br.Jar = jar2
	res, _ = br.Get(ts.URL + "/idp")
	b, _ = io.ReadAll(res.Body)
	form = res.Request.URL.String()
	res, _ = br.PostForm(form, url.Values{"t": {tok.FindStringSubmatch(string(b))[1]}, "email": {both}, "password": {"wrong"}})
	b, _ = io.ReadAll(res.Body)
	if res.StatusCode != 401 || strings.Contains(string(b), "Beta") {
		t.Fatalf("several organisations shown before the password: %d", res.StatusCode)
	}
	res, _ = br.PostForm(form, url.Values{"t": {tok.FindStringSubmatch(string(b))[1]}, "email": {both}, "password": {"Correct-Horse-9"}})
	b, _ = io.ReadAll(res.Body)
	if !strings.Contains(string(b), `name="org"`) || !strings.Contains(string(b), "Beta") {
		t.Fatalf("no organisation choice: %d", res.StatusCode)
	}
	last = nil
	_, _ = br.PostForm(form, url.Values{"t": {tok.FindStringSubmatch(string(b))[1]}, "email": {both}, "password": {"Correct-Horse-9"}, "org": {"beta"}})
	if last == nil || last.Path != "/beta/" {
		t.Fatalf("chosen organisation not opened: %v", last)
	}
	// a sign-in that expired: a new form at once, with the e-mail kept
	res, _ = br.Get(ts.URL + "/idp/signin/gone")
	b, _ = io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(b), "took too long") || !tok.MatchString(string(b)) {
		t.Fatalf("expired sign-in opened no new form: %d", res.StatusCode)
	}
	res, _ = br.PostForm(ts.URL+"/idp/signin/gone", url.Values{"t": {"x"}, "email": {email}, "password": {"x"}})
	b, _ = io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(b), `value="`+email+`"`) {
		t.Fatalf("expired form post lost the e-mail: %d", res.StatusCode)
	}
	act := regexp.MustCompile(`action="([^"]+)"`).FindStringSubmatch(string(b))
	jar3, _ := cookiejar.New(nil)
	br.Jar = jar3
	last = nil
	_, _ = br.PostForm(ts.URL+act[1], url.Values{"t": {tok.FindStringSubmatch(string(b))[1]}, "email": {email}, "password": {"Correct-Horse-9"}})
	if last == nil || last.Path != "/acme/" {
		t.Fatalf("new form does not sign in: %v", last)
	}
}
