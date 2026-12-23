package idp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const (
	reqTTL  = 10 * time.Minute
	codeTTL = 60 * time.Second
	idTTL   = 10 * time.Minute
	atTTL   = 10 * time.Minute
)

// authRequest is an authorization request waiting for the person to sign in.
type authRequest struct {
	ClientID    string   `json:"client"`
	RedirectURI string   `json:"redirect"`
	Scope       []string `json:"scope"`
	State       string   `json:"state,omitempty"`
	Nonce       string   `json:"nonce,omitempty"`
	Challenge   string   `json:"challenge"`
	LoginHint   string   `json:"hint,omitempty"`
	Exp         int64    `json:"exp"`
	Ticket      string   `json:"ticket,omitempty"` // second-factor step in progress
	Methods     []string `json:"methods,omitempty"`
	Email       string   `json:"email,omitempty"`
	ChangeFor   string   `json:"change,omitempty"` // the password must be changed before signing in
	Coded       bool     `json:"coded,omitempty"`  // the second factor was given
	Orgs        []Org    `json:"orgs,omitempty"`   // root mode: organisations to choose from (password checked)
	Tenant      string   `json:"tenant,omitempty"` // root mode: the organisation (from the address, then the e-mail)
}

// session is the provider's own sign-in in a browser (single sign-on).
type session struct {
	Sid      string   `json:"sid"`
	User     string   `json:"user"`
	AuthTime int64    `json:"auth"`
	Clients  []string `json:"clients"`
	Exp      int64    `json:"exp"`
	Tenant   string   `json:"tenant,omitempty"`
	AMR      []string `json:"amr,omitempty"` // how the person was checked: pwd, otp
}

type authCode struct {
	ClientID    string   `json:"client"`
	RedirectURI string   `json:"redirect"`
	User        string   `json:"user"`
	Scope       []string `json:"scope"`
	Nonce       string   `json:"nonce,omitempty"`
	Challenge   string   `json:"challenge"`
	AuthTime    int64    `json:"auth"`
	Sid         string   `json:"sid"`
	Exp         int64    `json:"exp"`
	Tenant      string   `json:"tenant,omitempty"`
	AMR         []string `json:"amr,omitempty"`
}

func (p *Provider) secure() bool { return strings.HasPrefix(p.cfg.Issuer, "https:") }

func (p *Provider) cookieName() string {
	if p.secure() {
		return "__Host-cmidp"
	}
	return "cmidp"
}

// Handler serves everything under the issuer's path.
func (p *Provider) Handler() http.Handler {
	m := http.NewServeMux()
	b := p.base
	m.HandleFunc("GET "+b+"/.well-known/openid-configuration", p.discovery)
	m.HandleFunc("GET "+b+"/jwks", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, p.jwks()) })
	m.HandleFunc("GET "+b+"/auth", p.authorize)
	m.HandleFunc("GET "+b+"/signin/{rid}", p.signinPage)
	m.HandleFunc("POST "+b+"/signin/{rid}", p.signinPost)
	m.HandleFunc("GET "+b+"/forgot", p.forgotPage)
	m.HandleFunc("POST "+b+"/forgot", p.forgotPost)
	m.HandleFunc("POST "+b+"/token", p.token)
	m.HandleFunc("GET "+b+"/userinfo", p.userinfo)
	m.HandleFunc("POST "+b+"/userinfo", p.userinfo)
	m.HandleFunc("GET "+b+"/logout", p.logout)
	if p.cfg.TenantOf != nil {
		m.HandleFunc("GET "+b+"/{$}", p.direct)
		m.HandleFunc("GET "+b, p.direct)
	}
	m.HandleFunc("GET "+b+"/healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	return headers(m)
}

func headers(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self' https: http://localhost:*; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	i := p.cfg.Issuer
	writeJSON(w, 200, map[string]any{
		"issuer": i, "authorization_endpoint": i + "/auth", "token_endpoint": i + "/token", "jwks_uri": i + "/jwks",
		"userinfo_endpoint": i + "/userinfo", "end_session_endpoint": i + "/logout",
		"response_types_supported": []string{"code"}, "response_modes_supported": []string{"query"},
		"grant_types_supported": []string{"authorization_code"}, "subject_types_supported": []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"}, "code_challenge_methods_supported": []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
		"scopes_supported":                      []string{"openid", "profile", "email", "roles"},
		"claims_supported":                      []string{"sub", "name", "email", "email_verified", "roles", "organization", "tenant", "auth_time", "amr", "sid", "nonce"},
		"backchannel_logout_supported":          true, "backchannel_logout_session_supported": true,
	})
}

// ---- authorization

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, ok := p.clients[q.Get("client_id")]
	ru := q.Get("redirect_uri")
	rt, okURI := matchURI(c.RedirectURIs, ru)
	if !ok || !okURI {
		p.page(w, http.StatusBadRequest, pageData{Title: "Sign-in request not valid", Problem: "The application that sent you here is not set up for this sign-in."})
		return
	}
	fail := func(e, desc string) { redirectErr(w, r, ru, q.Get("state"), e, desc) }
	if q.Get("response_type") != "code" {
		fail("unsupported_response_type", "only the code flow")
		return
	}
	scope := strings.Fields(q.Get("scope"))
	if !contains(scope, "openid") {
		fail("invalid_scope", "openid is required")
		return
	}
	for _, s := range scope {
		if !contains(c.Scopes, s) {
			fail("invalid_scope", "scope "+s+" is not allowed for this application")
			return
		}
	}
	if q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" {
		fail("invalid_request", "PKCE with S256 is required")
		return
	}
	ar := authRequest{ClientID: c.ID, RedirectURI: ru, Scope: scope, State: q.Get("state"), Nonce: q.Get("nonce"),
		Challenge: q.Get("code_challenge"), LoginHint: q.Get("login_hint"), Exp: p.cfg.Now().Add(reqTTL).Unix(), Tenant: rt}
	prompt := strings.Fields(q.Get("prompt"))
	maxAge, _ := strconv.Atoi(q.Get("max_age"))
	if ss := p.currentSession(r); ss != nil && (rt == "" || ss.Tenant == rt) && !contains(prompt, "login") && (q.Get("max_age") == "" || p.cfg.Now().Unix()-ss.AuthTime <= int64(maxAge)) {
		if u, err := p.cfg.Svc.S.GetUser(uctx(r.Context(), ss.Tenant), ss.User); err == nil && u != nil && u.Active &&
			(contains(ss.AMR, "otp") || !p.cfg.Svc.NeedsCode(uctx(r.Context(), ss.Tenant), u)) { // a second factor set up since: ask for it once
			p.finish(w, r, ar, ss) // already signed in here: single sign-on
			return
		}
	}
	if contains(prompt, "none") {
		fail("login_required", "")
		return
	}
	rid := rnd()
	if err := p.cfg.Docs.PutIdP(r.Context(), "req", hash(rid), ar); err != nil {
		fail("server_error", "")
		return
	}
	http.Redirect(w, r, p.base+"/signin/"+rid, http.StatusSeeOther)
}

func redirectErr(w http.ResponseWriter, r *http.Request, ru, state, e, desc string) {
	v := url.Values{"error": {e}}
	if desc != "" {
		v.Set("error_description", desc)
	}
	if state != "" {
		v.Set("state", state)
	}
	http.Redirect(w, r, addQuery(ru, v), http.StatusSeeOther)
}

func addQuery(u string, v url.Values) string {
	if strings.Contains(u, "?") {
		return u + "&" + v.Encode()
	}
	return u + "?" + v.Encode()
}

func (p *Provider) currentSession(r *http.Request) *session {
	c, err := r.Cookie(p.cookieName())
	if err != nil || c.Value == "" {
		return nil
	}
	var ss session
	if p.cfg.Docs.GetIdP(r.Context(), "session", hash(c.Value), &ss) != nil || p.cfg.Now().Unix() > ss.Exp {
		return nil
	}
	if p.cfg.Svc.PasswordSince(uctx(r.Context(), ss.Tenant), ss.User, time.Unix(ss.AuthTime+1, 0)) {
		return nil // the password was replaced since: sign in again
	}
	return &ss
}

// forgotPage asks for the address the link for a new password goes to.
func (p *Provider) forgotPage(w http.ResponseWriter, r *http.Request) {
	if !p.cfg.Svc.ResetOpen() {
		http.NotFound(w, r)
		return
	}
	p.page(w, http.StatusOK, pageData{Title: "Forgot your password?", Forgot: true, Action: p.base + "/forgot", Token: p.mac("form", "forgot")})
}

func (p *Provider) forgotPost(w http.ResponseWriter, r *http.Request) {
	if !p.cfg.Svc.ResetOpen() || r.ParseForm() != nil || !sameOrigin(r, p.cfg.Issuer) || !hmac.Equal([]byte(r.PostForm.Get("t")), []byte(p.mac("form", "forgot"))) {
		p.page(w, http.StatusForbidden, pageData{Title: "Forgot your password?", Problem: "The form expired. Try again."})
		return
	}
	email, ci := strings.TrimSpace(r.PostForm.Get("email")), app.ClientInfo{IP: p.clientIP(r), Agent: r.UserAgent()}
	ctx := context.WithoutCancel(r.Context())
	go func() { // the answer never waits: how long it took tells nothing
		if p.cfg.TenantOf == nil {
			p.cfg.Svc.ForgotPassword(ctx, email, ci)
			return
		}
		for _, o := range p.cfg.TenantOf(ctx, email) {
			p.cfg.Svc.ForgotPassword(uctx(ctx, o.Key), email, ci)
		}
	}()
	p.page(w, http.StatusOK, pageData{Title: "Look in your e-mail", Done: "If this address has an account, a link to choose a new password is on its way. It works for 30 minutes."})
}

func (p *Provider) loadReq(ctx context.Context, rid string) (*authRequest, bool) {
	var ar authRequest
	if rid == "" || p.cfg.Docs.GetIdP(ctx, "req", hash(rid), &ar) != nil || p.cfg.Now().Unix() > ar.Exp {
		return nil, false
	}
	return &ar, true
}

// finish gives the application its code, recording the application in the session.
func (p *Provider) finish(w http.ResponseWriter, r *http.Request, ar authRequest, ss *session) {
	ctx := r.Context()
	if !contains(ss.Clients, ar.ClientID) {
		ss.Clients = append(ss.Clients, ar.ClientID)
		if c, err := r.Cookie(p.cookieName()); err == nil {
			_ = p.cfg.Docs.PutIdP(ctx, "session", hash(c.Value), ss)
		}
	}
	if ar.ClientID == "" { // a sign-in started at the provider itself
		http.Redirect(w, r, p.cfg.Home(ss.Tenant), http.StatusSeeOther)
		return
	}
	code := rnd()
	ac := authCode{ClientID: ar.ClientID, RedirectURI: ar.RedirectURI, User: ss.User, Scope: ar.Scope, Nonce: ar.Nonce,
		Challenge: ar.Challenge, AuthTime: ss.AuthTime, Sid: ss.Sid, Exp: p.cfg.Now().Add(codeTTL).Unix(), Tenant: ss.Tenant, AMR: ss.AMR}
	if err := p.cfg.Docs.PutIdP(ctx, "code", hash(code), ac); err != nil {
		redirectErr(w, r, ar.RedirectURI, ar.State, "server_error", "")
		return
	}
	v := url.Values{"code": {code}, "iss": {p.cfg.Issuer}}
	if ar.State != "" {
		v.Set("state", ar.State)
	}
	http.Redirect(w, r, addQuery(ar.RedirectURI, v), http.StatusSeeOther)
}

// ---- sign-in page

func (p *Provider) clientIP(r *http.Request) string {
	fwd := r.Header.Get("X-Forwarded-For")
	if c := r.Header.Get("X-Client-IP"); c != "" {
		if fwd != "" {
			fwd += ", "
		}
		fwd += c
	}
	return app.ClientIP(r.RemoteAddr, fwd, p.cfg.TrustedProxies(r.Context()))
}

func (p *Provider) signinPage(w http.ResponseWriter, r *http.Request) {
	rid := r.PathValue("rid")
	ar, ok := p.loadReq(r.Context(), rid)
	if !ok {
		p.expired(w, r)
		return
	}
	p.form(w, http.StatusOK, rid, ar, "")
}

func (p *Provider) form(w http.ResponseWriter, code int, rid string, ar *authRequest, problem string) {
	c := p.clients[ar.ClientID]
	d := pageData{Title: "Sign in", App: c.Name, Action: p.base + "/signin/" + rid, Token: p.mac("form", rid), Email: ar.LoginHint, Problem: problem}
	if ar.Ticket != "" {
		d.Title, d.Code, d.Email, d.Methods = "Confirm it's you", true, ar.Email, ar.Methods
	}
	if len(ar.Orgs) > 0 {
		d.Title, d.Email, d.Orgs = "Choose your organisation", ar.Email, ar.Orgs
	}
	if ar.ChangeFor != "" {
		d.Title, d.Change, d.Email = "Choose a new password", true, ar.ChangeFor
	}
	if !d.Code && !d.Change && p.cfg.Svc.ResetOpen() {
		d.Reset = p.base + "/forgot"
	}
	p.page(w, code, d)
}

func sameOrigin(r *http.Request, issuer string) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site != "" && site != "same-origin" {
		return false
	}
	// a browser may send "Origin: null" (privacy settings); the fetch metadata then decides
	if o := r.Header.Get("Origin"); o != "" && !(o == "null" && site == "same-origin") {
		u, err := url.Parse(issuer)
		return err == nil && o == u.Scheme+"://"+u.Host
	}
	return true
}

func (p *Provider) signinPost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rid := r.PathValue("rid")
	ar, ok := p.loadReq(ctx, rid)
	if !ok {
		p.expired(w, r)
		return
	}
	if err := r.ParseForm(); err != nil || !sameOrigin(r, p.cfg.Issuer) || !hmac.Equal([]byte(r.PostForm.Get("t")), []byte(p.mac("form", rid))) {
		p.form(w, http.StatusForbidden, rid, ar, "The form expired. Try again.")
		return
	}
	ci := app.ClientInfo{IP: p.clientIP(r), Agent: r.UserAgent()}
	if p.cfg.TenantOf != nil && ar.ChangeFor == "" && ar.Ticket == "" {
		email := strings.TrimSpace(r.PostForm.Get("email"))
		ar.LoginHint = email
		bad := func() { p.form(w, http.StatusUnauthorized, rid, ar, "The e-mail or password is not right.") }
		var cands []Org
		for _, o := range p.cfg.TenantOf(ctx, email) {
			// an address of one organisation only signs in there
			if ar.Tenant == "" || o.Key == ar.Tenant {
				cands = append(cands, o)
			}
		}
		if pick := r.PostForm.Get("org"); pick != "" && strings.EqualFold(email, ar.Email) {
			var one []Org
			for _, o := range ar.Orgs {
				if o.Key == pick {
					one = append(one, o)
				}
			}
			if len(one) == 1 {
				cands = one
			}
		}
		if len(cands) > 1 { // several organisations: those the password fits, never told before it is checked
			var fit []Org
			for _, o := range cands {
				if res, err := p.cfg.Svc.SignIn(uctx(ctx, o.Key), email, r.PostForm.Get("password"), ci); err == nil {
					if res.Token != "" {
						p.cfg.Svc.SignOut(uctx(ctx, o.Key), res.Token, ci)
					}
					fit = append(fit, o)
				}
			}
			cands = fit
			if len(fit) > 1 {
				ar.Orgs, ar.Email = fit, email
				_ = p.cfg.Docs.PutIdP(ctx, "req", hash(rid), ar)
				p.form(w, http.StatusOK, rid, ar, "")
				return
			}
		}
		// no account, or only in another organisation: the same answer as a wrong password
		if len(cands) != 1 {
			bad()
			return
		}
		ar.Tenant, ar.Orgs = cands[0].Key, nil
	}
	pctx := ctx // the provider's own records
	ctx = uctx(ctx, ar.Tenant)
	var res *app.SignInResult
	var err error
	if ar.ChangeFor != "" {
		cur, next := r.PostForm.Get("current"), r.PostForm.Get("password")
		if next != r.PostForm.Get("again") {
			p.form(w, http.StatusBadRequest, rid, ar, "The new passwords are not the same.")
			return
		}
		chk, err := p.cfg.Svc.SignIn(ctx, ar.LoginHint, cur, ci)
		if err != nil || (chk.Token == "" && !ar.Coded) {
			p.form(w, http.StatusUnauthorized, rid, ar, "The current password is not right.")
			return
		}
		if chk.Token != "" {
			p.cfg.Svc.SignOut(ctx, chk.Token, app.ClientInfo{IP: p.clientIP(r), Agent: r.UserAgent()})
		}
		res, err = p.cfg.Svc.ChangePassword(ctx, app.Actor{ID: ar.ChangeFor}, cur, next)
		if err != nil {
			p.form(w, http.StatusBadRequest, rid, ar, strings.TrimPrefix(err.Error(), "invalid request: "))
			return
		}
		ar.ChangeFor = ""
	} else if ar.Ticket != "" {
		method := r.PostForm.Get("method")
		if method == "" {
			method = ar.Methods[0]
		}
		res, err = p.cfg.Svc.SignInMFA(ctx, ar.Ticket, method, strings.TrimSpace(r.PostForm.Get("code")), ci)
		if err != nil {
			p.form(w, http.StatusUnauthorized, rid, ar, "That code is not right. Try again.")
			return
		}
		ar.Coded = true
	} else {
		email := strings.TrimSpace(r.PostForm.Get("email"))
		ar.LoginHint = email
		res, err = p.cfg.Svc.SignIn(ctx, email, r.PostForm.Get("password"), ci)
		if err != nil {
			msg := "The e-mail or password is not right."
			if errors.Is(err, app.ErrForbidden) {
				msg = strings.TrimPrefix(err.Error(), app.ErrForbidden.Error()+": ")
			}
			p.form(w, http.StatusUnauthorized, rid, ar, msg)
			return
		}
		if res.MFA != nil { // second factor next
			ar.Ticket, ar.Methods, ar.Email = res.MFA.Ticket, res.MFA.Methods, email
			_ = p.cfg.Docs.PutIdP(pctx, "req", hash(rid), ar)
			p.form(w, http.StatusOK, rid, ar, "")
			return
		}
	}
	// the account checks passed: this sign-in is the provider's, not a session of the system itself
	p.cfg.Svc.SignOut(ctx, res.Token, app.ClientInfo{IP: p.clientIP(r), Agent: r.UserAgent()})
	if res.MustChange {
		ar.ChangeFor, ar.Ticket = res.User.ID, ""
		_ = p.cfg.Docs.PutIdP(pctx, "req", hash(rid), ar)
		p.form(w, http.StatusOK, rid, ar, "")
		return
	}
	_ = p.cfg.Docs.DeleteIdP(pctx, "req", hash(rid))
	if old := p.currentSession(r); old != nil && (old.User != res.User.ID || old.Tenant != ar.Tenant) {
		p.endSession(pctx, r, old) // another person in this browser: end theirs first
	}
	cookie := rnd()
	hours := p.cfg.Svc.SecuritySettings(ctx).SessionHours
	if hours <= 0 {
		hours = 12
	}
	now := p.cfg.Now()
	ss := &session{Sid: rnd(), User: res.User.ID, AuthTime: now.Unix(), Exp: now.Add(time.Duration(hours) * time.Hour).Unix(), Tenant: ar.Tenant, AMR: []string{"pwd"}}
	if ar.Coded {
		ss.AMR = append(ss.AMR, "otp", "mfa")
	}
	if err := p.cfg.Docs.PutIdP(pctx, "session", hash(cookie), ss); err != nil {
		p.page(w, http.StatusInternalServerError, pageData{Title: "Sign-in failed", Problem: "Something went wrong. Try again."})
		return
	}
	_ = p.cfg.Docs.PutIdP(pctx, "sid", ss.Sid, map[string]string{"cookie": hash(cookie)})
	http.SetCookie(w, &http.Cookie{Name: p.cookieName(), Value: cookie, Path: "/", HttpOnly: true, Secure: p.secure(),
		SameSite: http.SameSiteLaxMode, Expires: time.Unix(ss.Exp, 0)})
	p.finish(w, r, *ar, ss)
}

// direct is the provider's own address (root mode): signed in, go to the
// organisation's application; otherwise sign in first.
func (p *Provider) direct(w http.ResponseWriter, r *http.Request) {
	if ss := p.currentSession(r); ss != nil && ss.Tenant != "" {
		http.Redirect(w, r, p.cfg.Home(ss.Tenant), http.StatusSeeOther)
		return
	}
	rid, _, err := p.newDirect(r.Context(), r.URL.Query().Get("login_hint"))
	if err != nil {
		p.page(w, http.StatusInternalServerError, pageData{Title: "Sign-in failed", Problem: "Something went wrong. Try again."})
		return
	}
	http.Redirect(w, r, p.base+"/signin/"+rid, http.StatusSeeOther)
}

// newDirect starts a sign-in at the provider itself (root mode).
func (p *Provider) newDirect(ctx context.Context, hint string) (string, *authRequest, error) {
	rid := rnd()
	ar := &authRequest{LoginHint: hint, Exp: p.cfg.Now().Add(reqTTL).Unix()}
	return rid, ar, p.cfg.Docs.PutIdP(ctx, "req", hash(rid), ar)
}

// expired answers a sign-in that took too long or was already used. With one
// provider for every organisation there may be no application to go back
// to, so a new sign-in form opens at once.
func (p *Provider) expired(w http.ResponseWriter, r *http.Request) {
	if p.cfg.TenantOf != nil {
		hint := ""
		if r.Method == http.MethodPost && r.ParseForm() == nil {
			hint = strings.TrimSpace(r.PostForm.Get("email"))
		}
		if rid, ar, err := p.newDirect(r.Context(), hint); err == nil {
			p.form(w, http.StatusOK, rid, ar, "That took too long. Sign in again.")
			return
		}
	}
	p.page(w, http.StatusBadRequest, pageData{Title: "Sign-in expired", Problem: "This sign-in took too long or was already used. Go back to the application and start again."})
}

// ---- token

func (p *Provider) clientAuth(r *http.Request) (Client, bool) {
	id, sec, ok := r.BasicAuth()
	if ok {
		id, _ = url.QueryUnescape(id)
		sec, _ = url.QueryUnescape(sec)
	} else {
		id, sec = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	c, found := p.clients[id]
	if !found || subtle.ConstantTimeCompare([]byte(sec), []byte(c.Secret)) != 1 {
		return Client{}, false
	}
	return c, true
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		oauthErr(w, 400, "invalid_request", "")
		return
	}
	c, ok := p.clientAuth(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="token"`)
		oauthErr(w, 401, "invalid_client", "")
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		oauthErr(w, 400, "unsupported_grant_type", "")
		return
	}
	code := r.PostForm.Get("code")
	var ac authCode
	if code == "" || p.cfg.Docs.GetIdP(ctx, "code", hash(code), &ac) != nil {
		oauthErr(w, 400, "invalid_grant", "unknown or used code")
		return
	}
	_ = p.cfg.Docs.DeleteIdP(ctx, "code", hash(code)) // one use only
	ver := r.PostForm.Get("code_verifier")
	if p.cfg.Now().Unix() > ac.Exp || ac.ClientID != c.ID || ac.RedirectURI != r.PostForm.Get("redirect_uri") || ver == "" || hash(ver) != ac.Challenge {
		oauthErr(w, 400, "invalid_grant", "")
		return
	}
	u, err := p.cfg.Svc.S.GetUser(uctx(ctx, ac.Tenant), ac.User)
	if err != nil || u == nil || !u.Active {
		oauthErr(w, 400, "invalid_grant", "account not active")
		return
	}
	now := p.cfg.Now()
	id := map[string]any{"iss": p.cfg.Issuer, "sub": u.ID, "aud": c.ID, "azp": c.ID, "iat": now.Unix(), "exp": now.Add(idTTL).Unix(),
		"auth_time": ac.AuthTime, "sid": ac.Sid}
	if ac.Nonce != "" {
		id["nonce"] = ac.Nonce
	}
	if len(ac.AMR) > 0 {
		id["amr"] = ac.AMR
	}
	for k, v := range p.claims(uctx(ctx, ac.Tenant), u, ac.Scope) {
		id[k] = v
	}
	atc := map[string]any{"iss": p.cfg.Issuer, "sub": u.ID, "aud": p.cfg.Issuer + "/userinfo", "client_id": c.ID,
		"scope": strings.Join(ac.Scope, " "), "iat": now.Unix(), "exp": now.Add(atTTL).Unix(), "jti": rnd(), "sid": ac.Sid}
	if ac.Tenant != "" {
		id["tenant"], atc["tenant"] = ac.Tenant, ac.Tenant
	}
	at := p.sign("at+jwt", atc)
	writeJSON(w, 200, map[string]any{"access_token": at, "token_type": "Bearer", "expires_in": int(atTTL.Seconds()),
		"id_token": p.sign("JWT", id), "scope": strings.Join(ac.Scope, " ")})
}

func (p *Provider) claims(ctx context.Context, u *store.UserProfile, scope []string) map[string]any {
	out := map[string]any{}
	if contains(scope, "profile") {
		out["name"] = u.Name
	}
	if contains(scope, "email") { // the account's address, never the one typed on the profile
		if e := p.cfg.Svc.SignInAddress(ctx, u); e != "" {
			out["email"], out["email_verified"] = e, true
		}
	}
	if contains(scope, "roles") {
		out["roles"] = u.Roles
		if u.Organization != "" {
			out["organization"] = u.Organization
		}
	}
	return out
}

func (p *Provider) userinfo(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	c, err := p.verify(tok, "at+jwt")
	if err != nil || c["aud"] != p.cfg.Issuer+"/userinfo" {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeJSON(w, 401, map[string]string{"error": "invalid_token"})
		return
	}
	sub, _ := c["sub"].(string)
	u, err := p.cfg.Svc.S.GetUser(uctx(r.Context(), str(c["tenant"])), sub)
	if err != nil || u == nil || !u.Active {
		writeJSON(w, 401, map[string]string{"error": "invalid_token"})
		return
	}
	scope, _ := c["scope"].(string)
	out := p.claims(uctx(r.Context(), str(c["tenant"])), u, strings.Fields(scope))
	out["sub"] = u.ID
	if t := str(c["tenant"]); t != "" {
		out["tenant"] = t
	}
	writeJSON(w, 200, out)
}

// ---- sign-out

func (p *Provider) logout(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	target := ""
	if hint := q.Get("id_token_hint"); hint != "" {
		if c, err := p.verifyHint(hint); err == nil {
			if cl, ok := p.clients[str(c["aud"])]; ok && okLogout(cl, q.Get("post_logout_redirect_uri")) {
				target = q.Get("post_logout_redirect_uri")
			}
		}
	} else if cl, ok := p.clients[q.Get("client_id")]; ok && okLogout(cl, q.Get("post_logout_redirect_uri")) {
		target = q.Get("post_logout_redirect_uri")
	}
	if ss := p.currentSession(r); ss != nil {
		p.endSession(r.Context(), r, ss)
	}
	http.SetCookie(w, &http.Cookie{Name: p.cookieName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: p.secure(), SameSite: http.SameSiteLaxMode})
	if target != "" {
		if s := q.Get("state"); s != "" {
			target = addQuery(target, url.Values{"state": {s}})
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	p.page(w, http.StatusOK, pageData{Title: "Signed out", Done: "You are signed out of every application in this browser."})
}

func okLogout(c Client, u string) bool { _, ok := matchURI(c.PostLogoutURIs, u); return ok }

// verifyHint accepts an ID token of ours even when it has expired.
func (p *Provider) verifyHint(tok string) (map[string]any, error) {
	return p.signed(tok, "JWT")
}

func str(v any) string { s, _ := v.(string); return s }

// endSession removes the session and tells each application that has a
// back-channel address (a logout token with sub and sid; one try).
func (p *Provider) endSession(ctx context.Context, r *http.Request, ss *session) {
	if c, err := r.Cookie(p.cookieName()); err == nil {
		_ = p.cfg.Docs.DeleteIdP(ctx, "session", hash(c.Value))
	}
	_ = p.cfg.Docs.DeleteIdP(ctx, "sid", ss.Sid)
	now := p.cfg.Now()
	for _, id := range ss.Clients {
		c, ok := p.clients[id]
		if !ok || c.BackchannelURI == "" {
			continue
		}
		lt := p.sign("logout+jwt", map[string]any{"iss": p.cfg.Issuer, "aud": c.ID, "iat": now.Unix(), "exp": now.Add(2 * time.Minute).Unix(),
			"jti": rnd(), "sub": ss.User, "sid": ss.Sid, "events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}})
		go func(u, tok string) {
			req, err := http.NewRequest(http.MethodPost, u, bytes.NewBufferString(url.Values{"logout_token": {tok}}.Encode()))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if res, err := p.cfg.HTTP.Do(req); err == nil {
				res.Body.Close()
			}
		}(strings.ReplaceAll(c.BackchannelURI, "{tenant}", ss.Tenant), lt)
	}
}
