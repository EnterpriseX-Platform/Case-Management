package api

// Accounts of the public (internal/app/siteaccounts.go) come in through the
// same door as everybody, with a session of their own. What they may call is
// this list and nothing else: a route that is not on it answers 403, also
// one that is written tomorrow. outside_test.go walks through all of them.

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// outsideMay: the routes, as they are registered. Pages for everybody
// (/api/public/…) and signing out ask for no account and are not in it.
var outsideMay = map[string]bool{
	"GET /api/me": true, // who is signed in

	"GET /api/me/site": true, "PUT /api/me/site": true,
	"GET /api/me/site/{id}": true, "POST /api/me/site/{id}/send": true, "POST /api/me/site/{id}/point": true, "POST /api/me/site/{id}/talk": true,
	"POST /api/me/site/{id}/consent": true, "POST /api/me/site/{id}/ask": true, "POST /api/me/site/{id}/files": true, "POST /api/me/site/{id}/file": true,
	"POST /api/me/site/claim":           true,
	"GET /api/me/site/drafts/{process}": true, "PUT /api/me/site/drafts/{process}": true, "DELETE /api/me/site/drafts/{process}": true,

	// their own password and second factor
	"POST /api/auth/password": true, "GET /api/auth/mfa/status": true, "POST /api/auth/mfa/totp/start": true, "POST /api/auth/mfa/totp/confirm": true,
	"POST /api/auth/mfa/totp/remove": true, "POST /api/auth/mfa/recovery": true, "POST /api/auth/mfa/email": true,

	// what is kept of them
	"GET /api/my/data": true, "GET /api/my/data/copy": true, "POST /api/my/consents/{purpose}": true, "GET /api/my/requests": true, "POST /api/my/requests": true,
}

var errOutside = fmt.Errorf("%w: this account is for the public pages", app.ErrForbidden)

// siteHeader marks a call of the pages of a site. They have a session of
// their own beside that of the organisation in the same browser: an official
// who looks at the site is a visitor there, and signing in there signs
// nobody out here.
const siteHeader = "X-Site"

func siteCall(r *http.Request) bool {
	return r.Header.Get(siteHeader) != "" || r.URL.Path == "/api/me/site" || strings.HasPrefix(r.URL.Path, "/api/me/site/")
}

// outsideGate says whether this person may call this route at all.
func outsideGate(m *http.ServeMux, r *http.Request, a app.Actor) error {
	_, pattern := m.Handler(r)
	switch {
	case a.Outside && !outsideMay[pattern]:
		return errOutside
	case !a.Outside && strings.Contains(pattern, " /api/me/site"):
		return fmt.Errorf("%w: these pages are for accounts of the public", app.ErrForbidden)
	}
	return nil
}

// visitor is the request with the account of whoever sends it, if one is
// signed in on the site. Somebody without one, and an official, are nobody
// in particular here.
func (s *Server) visitor(r *http.Request) *http.Request {
	if !s.Local || !siteCall(r) {
		return r
	}
	tok, err := s.sessionToken(r)
	if err != nil {
		return r
	}
	a, st, err := s.S.VerifyOutsideSession(r.Context(), tok)
	if err != nil || st.MustChange {
		return r
	}
	return r.WithContext(app.WithOutsider(r.Context(), a))
}
