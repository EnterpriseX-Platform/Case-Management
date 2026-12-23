package api

// The browser's session. Pages never see the session token: the server
// keeps it in a cookie that scripts cannot read, one per organisation, so a
// script smuggled into a page has nothing to steal. Programs (the cm
// command, other systems) go on sending "Authorization: Bearer …".

import (
	"net/http"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// webHeader marks a call made by the application's own pages. Another site
// cannot send it: browsers ask first (CORS) and this server never agrees.
const webHeader = "X-CM"

func fromPage(r *http.Request) bool { return r.Header.Get(webHeader) != "" }

func (s *Server) secureCookies(r *http.Request) bool {
	return strings.HasPrefix(s.webBase(r), "https:")
}

func (s *Server) sessionCookie(r *http.Request) string {
	name := "cm_" + s.tenantKey(r)
	if siteCall(r) { // a visitor of a site, beside the session of the organisation
		name += ".site"
	}
	if s.secureCookies(r) {
		return "__Host-" + name // the prefix stops other hosts of the domain from setting it
	}
	return name
}

func (s *Server) keepSession(w http.ResponseWriter, r *http.Request, token string, until time.Time) {
	http.SetCookie(w, &http.Cookie{Name: s.sessionCookie(r), Value: token, Path: "/", MaxAge: max(int(time.Until(until).Seconds()), 1),
		HttpOnly: true, Secure: s.secureCookies(r), SameSite: http.SameSiteStrictMode})
}

func (s *Server) dropSession(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: s.sessionCookie(r), Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secureCookies(r), SameSite: http.SameSiteStrictMode})
}

// handOver gives a new session to the caller: pages get the cookie and an
// answer without the token, programs get the token.
func (s *Server) handOver(w http.ResponseWriter, r *http.Request, res *app.SignInResult) *app.SignInResult {
	if res == nil || res.Token == "" || !fromPage(r) {
		return res
	}
	s.keepSession(w, r, res.Token, res.Expires)
	c := *res
	c.Token = ""
	return &c
}

// sessionToken is the caller's token: the header of a program or the cookie
// of a page. A change asked for with the cookie must come from our pages.
func (s *Server) sessionToken(r *http.Request) (string, error) {
	if h := r.Header.Get("Authorization"); h != "" {
		t, ok := strings.CutPrefix(h, "Bearer ")
		if !ok {
			return "", errUnauthorized
		}
		return t, nil
	}
	c, err := r.Cookie(s.sessionCookie(r))
	if err != nil || c.Value == "" {
		return "", errUnauthorized
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		site := r.Header.Get("Sec-Fetch-Site")
		if !fromPage(r) || (site != "" && site != "same-origin" && site != "none") {
			return "", errCrossSite
		}
	}
	return c.Value, nil
}
