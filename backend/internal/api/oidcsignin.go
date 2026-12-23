package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// OIDCSignIn is a sign-in through an outside OpenID provider with the
// authorization code flow done by this server (a confidential client with a
// secret, PKCE and nonce). The person then gets a session of this system,
// like the built-in sign-in, so idle time-out, the sign-in log and access
// rules work the same. It sits beside the built-in sign-in.
type OIDCSignIn struct {
	Issuer       string // public issuer, e.g. https://idp.example/idp
	InternalURL  string // optional origin the server uses for the token call (an in-cluster address)
	ClientID     string
	ClientSecret string
	Name         string   // what the sign-in button calls the provider
	Scopes       []string // default openid profile email
	RolesClaim   string   // with SyncRoles: dotted claim holding roles
	Options      app.ExternalOptions
	StateKey     []byte // signs the short-lived state cookie

	verify *OIDC
	mu     sync.Mutex
	disc   *oidcDiscovery
	at     time.Time
	client *http.Client
}

type oidcDiscovery struct {
	Authorization string `json:"authorization_endpoint"`
	Token         string `json:"token_endpoint"`
	EndSession    string `json:"end_session_endpoint"`
}

const oidcStateCookie = "cm_oidc"

func (o *OIDCSignIn) init() {
	o.Issuer = strings.TrimRight(o.Issuer, "/")
	o.InternalURL = strings.TrimRight(o.InternalURL, "/")
	if len(o.Scopes) == 0 {
		o.Scopes = []string{"openid", "profile", "email"}
	}
	o.client = &http.Client{Timeout: 10 * time.Second}
	o.verify = NewOIDC(o.Issuer, o.ClientID, o.RolesClaim)
}

// internal turns an address under the issuer into the in-cluster one.
func (o *OIDCSignIn) internal(u string) string {
	if o.InternalURL == "" || !(u == o.Issuer || strings.HasPrefix(u, o.Issuer+"/") || strings.HasPrefix(u, o.Issuer+"?")) {
		return u
	}
	p, err := url.Parse(o.Issuer)
	if err != nil {
		return u
	}
	return o.InternalURL + p.Path + u[len(o.Issuer):]
}

func (o *OIDCSignIn) discovery(ctx context.Context) (*oidcDiscovery, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.disc != nil && time.Since(o.at) < time.Hour {
		return o.disc, nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, o.Issuer+"/.well-known/openid-configuration", nil)
	res, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discovery: %s", res.Status)
	}
	var d oidcDiscovery
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil {
		return nil, err
	}
	o.disc, o.at = &d, time.Now()
	return &d, nil
}

func rnd() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

type oidcState struct {
	State, Nonce, Verifier string
	Exp                    int64
}

func (o *OIDCSignIn) seal(st oidcState) string {
	b, _ := json.Marshal(st)
	p := base64.RawURLEncoding.EncodeToString(b)
	m := hmac.New(sha256.New, o.StateKey)
	m.Write([]byte(p))
	return p + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (o *OIDCSignIn) open(v string) (oidcState, bool) {
	var st oidcState
	p, sig, ok := strings.Cut(v, ".")
	if !ok {
		return st, false
	}
	m := hmac.New(sha256.New, o.StateKey)
	m.Write([]byte(p))
	want := base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return st, false
	}
	b, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil || json.Unmarshal(b, &st) != nil || time.Now().Unix() > st.Exp {
		return st, false
	}
	return st, true
}

func (s *Server) oidcRoutes(m *http.ServeMux) {
	if s.OIDCSignIn == nil {
		return
	}
	// one provider per tenant: the issuer may name the tenant ({tenant})
	var mu sync.Mutex
	per := map[string]*OIDCSignIn{}
	prov := func(r *http.Request) *OIDCSignIn {
		t := s.tenantKey(r)
		mu.Lock()
		defer mu.Unlock()
		if o, ok := per[t]; ok {
			return o
		}
		b := s.OIDCSignIn
		o := &OIDCSignIn{Issuer: strings.ReplaceAll(b.Issuer, "{tenant}", t), InternalURL: b.InternalURL, ClientID: b.ClientID,
			ClientSecret: b.ClientSecret, Name: b.Name, Scopes: b.Scopes, RolesClaim: b.RolesClaim, Options: b.Options, StateKey: b.StateKey}
		o.init()
		per[t] = o
		return o
	}
	base := func(r *http.Request) string { return s.webBase(r) + "/" + s.tenantKey(r) }
	callback := func(r *http.Request) string { return base(r) + "/api/auth/oidc/callback" }
	back := func(w http.ResponseWriter, r *http.Request, frag url.Values) {
		http.Redirect(w, r, base(r)+"/auth/sso#"+frag.Encode(), http.StatusSeeOther)
	}
	cookiePath := func(r *http.Request) string { return "/" + s.tenantKey(r) + "/api/auth/oidc" }
	fail := func(w http.ResponseWriter, r *http.Request, msg string) {
		back(w, r, url.Values{"error": {msg}})
	}
	m.HandleFunc("GET /api/auth/oidc/start", func(w http.ResponseWriter, r *http.Request) {
		o := prov(r)
		d, err := o.discovery(r.Context())
		if err != nil || d.Authorization == "" {
			fail(w, r, "The sign-in service cannot be reached")
			return
		}
		st := oidcState{State: rnd(), Nonce: rnd(), Verifier: rnd(), Exp: time.Now().Add(10 * time.Minute).Unix()}
		http.SetCookie(w, &http.Cookie{Name: oidcStateCookie, Value: o.seal(st), Path: cookiePath(r), MaxAge: 600,
			HttpOnly: true, Secure: strings.HasPrefix(s.webBase(r), "https:"), SameSite: http.SameSiteLaxMode})
		ch := sha256.Sum256([]byte(st.Verifier))
		q := url.Values{
			"response_type": {"code"}, "client_id": {o.ClientID}, "redirect_uri": {callback(r)},
			"scope": {strings.Join(o.Scopes, " ")}, "state": {st.State}, "nonce": {st.Nonce},
			"code_challenge": {base64.RawURLEncoding.EncodeToString(ch[:])}, "code_challenge_method": {"S256"},
			"claims": {`{"id_token":{"sid":null}}`},
		}
		if h := r.URL.Query().Get("login_hint"); h != "" {
			q.Set("login_hint", h)
		}
		sep := "?"
		if strings.Contains(d.Authorization, "?") {
			sep = "&"
		}
		http.Redirect(w, r, d.Authorization+sep+q.Encode(), http.StatusSeeOther)
	})
	m.HandleFunc("GET /api/auth/oidc/callback", func(w http.ResponseWriter, r *http.Request) {
		o := prov(r)
		c, err := r.Cookie(oidcStateCookie)
		http.SetCookie(w, &http.Cookie{Name: oidcStateCookie, Path: cookiePath(r), MaxAge: -1})
		if err != nil {
			fail(w, r, "The sign-in expired, try again")
			return
		}
		st, ok := o.open(c.Value)
		q := r.URL.Query()
		if !ok || q.Get("state") == "" || !hmac.Equal([]byte(q.Get("state")), []byte(st.State)) {
			fail(w, r, "The sign-in expired, try again")
			return
		}
		if e := q.Get("error"); e != "" {
			fail(w, r, "The sign-in was not completed")
			return
		}
		claims, err := o.exchange(r.Context(), q.Get("code"), callback(r), st)
		if err != nil {
			fail(w, r, "The sign-in could not be confirmed")
			return
		}
		// one provider for every organisation names the person's organisation
		if t := str(claims["tenant"]); t != "" && t != store.TenantOf(r.Context()) {
			fail(w, r, "This account belongs to another organisation")
			return
		}
		x := app.ExternalIdentity{Subject: str(claims["sub"]), Email: str(claims["email"]), Name: str(claims["name"]), Sid: str(claims["sid"]),
			Issuer: str(claims["iss"]), EmailUnverified: claims["email_verified"] == false || claims["email_verified"] == "false"}
		if ms, ok := claims["amr"].([]any); ok {
			for _, m := range ms {
				x.AMR = append(x.AMR, str(m))
			}
		}
		if o.Options.SyncRoles {
			x.Roles = o.verify.roles(claims)
		}
		res, err := s.S.SignInExternal(r.Context(), x, o.Options, s.clientInfo(r))
		if err != nil {
			fail(w, r, strings.TrimPrefix(err.Error(), app.ErrForbidden.Error()+": "))
			return
		}
		s.keepSession(w, r, res.Token, res.Expires)
		u, _ := json.Marshal(res.User)
		back(w, r, url.Values{"exp": {fmt.Sprint(res.Expires.Unix())}, "user": {string(u)}})
	})
	// The provider's back-channel sign-out: ends the sessions of its session.
	m.HandleFunc("POST /api/auth/oidc/backchannel", func(w http.ResponseWriter, r *http.Request) {
		o := prov(r)
		_ = r.ParseForm()
		claims, err := o.verify.Verify(r.Context(), r.PostForm.Get("logout_token"))
		ev, _ := claims["events"].(map[string]any)
		if err != nil || ev == nil || ev["http://schemas.openid.net/event/backchannel-logout"] == nil || claims["nonce"] != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
			return
		}
		s.S.EndExternalSessions(r.Context(), str(claims["sid"]))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
	})
}

// exchange swaps the code for tokens and checks the id_token (signature,
// issuer, audience, expiry, nonce).
func (o *OIDCSignIn) exchange(ctx context.Context, code, redirect string, st oidcState) (map[string]any, error) {
	d, err := o.discovery(ctx)
	if err != nil {
		return nil, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {st.Verifier}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, o.internal(d.Token), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(o.ClientID), url.QueryEscape(o.ClientSecret))
	res, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var tok struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&tok); err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK || tok.IDToken == "" {
		return nil, fmt.Errorf("token: %s %s", res.Status, tok.Error)
	}
	claims, err := o.verify.Verify(ctx, tok.IDToken)
	if err != nil {
		return nil, err
	}
	if n := str(claims["nonce"]); n == "" || !hmac.Equal([]byte(n), []byte(st.Nonce)) {
		return nil, errors.New("nonce does not match")
	}
	return claims, nil
}
