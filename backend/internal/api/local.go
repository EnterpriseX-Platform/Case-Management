package api

// Built-in sign-in (AUTH=local): e-mail and password accounts kept by the
// system. Sessions are signed tokens: see session.go for how they travel.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var (
	errMustChange = fmt.Errorf("%w: change your password before continuing", app.ErrForbidden)
	errCrossSite  = fmt.Errorf("%w: this request did not come from the application", app.ErrForbidden)
	errMustEnrol  = fmt.Errorf("%w: set up a second factor before continuing", app.ErrForbidden)
)

// clientInfo is the caller's address (X-Forwarded-For only from trusted
// proxies) and user agent, for the sign-in log.
func (s *Server) clientInfo(r *http.Request) app.ClientInfo {
	return app.ClientInfo{IP: s.clientIP(r), Agent: r.UserAgent()}
}

// clientIP is the caller's address. Forwarded addresses (X-Forwarded-For, or
// X-Client-IP set by the web server's /api proxy) count only from trusted proxies.
func (s *Server) clientIP(r *http.Request) string {
	fwd := r.Header.Get("X-Forwarded-For")
	if c := r.Header.Get("X-Client-IP"); c != "" {
		if fwd != "" {
			fwd += ", "
		}
		fwd += c
	}
	return app.ClientIP(r.RemoteAddr, fwd, s.S.TrustedProxies(r.Context()))
}

// webBase is the address of the web app for links in e-mails.
func (s *Server) webBase(r *http.Request) string {
	if s.PublicURL != "" {
		return s.PublicURL
	}
	if o := r.Header.Get("Origin"); o != "" {
		return o
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) loginReply(w http.ResponseWriter, r *http.Request, res *app.SignInResult, err error) {
	if errors.Is(err, app.ErrBadLogin) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.handOver(w, r, res))
}

// LocalAuth checks the session token of the built-in sign-in.
func (s *Server) LocalAuth(r *http.Request) (app.Actor, error) {
	tok, err := s.sessionToken(r)
	if err != nil {
		return app.Actor{}, err
	}
	ctx := r.Context()
	if r.Header.Get("X-Idle") != "" { // the page asks by itself: nobody is using it
		ctx = app.WithIdle(ctx)
	}
	verify := s.S.VerifySession
	if siteCall(r) || s.S.OutsideToken(tok) { // a site takes accounts of the public only
		verify = s.S.VerifyOutsideSession
	}
	a, st, err := verify(ctx, tok)
	if err != nil {
		return app.Actor{}, errUnauthorized
	}
	if st.MustChange && r.URL.Path != "/api/auth/password" && r.URL.Path != "/api/me" {
		return app.Actor{}, errMustChange
	}
	if st.MFASetup && !st.MustChange && r.URL.Path != "/api/me" && !strings.HasPrefix(r.URL.Path, "/api/auth/mfa/") {
		return app.Actor{}, errMustEnrol
	}
	return a, nil
}

// authMode is what the sign-in page should offer.
func (s *Server) authMode() string {
	switch {
	case s.Local:
		return "local"
	case s.DevLogin:
		return "dev"
	}
	return "sso"
}

func (s *Server) localRoutes(m *http.ServeMux, h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	m.HandleFunc("GET /api/auth/config", func(w http.ResponseWriter, r *http.Request) {
		cfg := map[string]any{"mode": s.authMode(), "signUpOpen": s.Local && s.S.SignUpOpen(r.Context()), "tenant": s.tenantKey(r),
			"reset": s.Local && s.S.ResetOpen()}
		if s.OIDCSignIn != nil {
			t := s.tenantKey(r)
			back := s.webBase(r) + "/" + t + "/login"
			cfg["provider"] = map[string]string{"name": s.OIDCSignIn.Name, "start": "/" + t + "/api/auth/oidc/start",
				"logout": strings.ReplaceAll(s.OIDCSignIn.Issuer, "{tenant}", t) + "/logout?client_id=" + url.QueryEscape(s.OIDCSignIn.ClientID) + "&post_logout_redirect_uri=" + url.QueryEscape(back)}
		}
		writeJSON(w, http.StatusOK, cfg)
	})
	m.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if !s.Local {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "built-in sign-in is off"})
			return
		}
		var in struct{ Email, Password string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		signIn := s.S.SignIn
		if siteCall(r) {
			signIn = s.S.SignInOutside
		}
		res, err := signIn(r.Context(), in.Email, in.Password, s.clientInfo(r))
		s.loginReply(w, r, res, err)
	})
	m.HandleFunc("POST /api/auth/mfa", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Ticket, Method, Code string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		signIn := s.S.SignInMFA
		if siteCall(r) {
			signIn = s.S.SignInOutsideMFA
		}
		res, err := signIn(r.Context(), in.Ticket, in.Method, in.Code, s.clientInfo(r))
		s.loginReply(w, r, res, err)
	})
	m.HandleFunc("POST /api/auth/mfa-code", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Ticket string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		if err := s.S.SendSignInCode(r.Context(), in.Ticket); err != nil {
			s.loginReply(w, r, nil, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
	})
	m.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		tok, err := s.sessionToken(r)
		if errors.Is(err, errCrossSite) {
			writeErr(w, err)
			return
		}
		s.S.SignOut(r.Context(), tok, s.clientInfo(r))
		s.dropSession(w, r)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	m.HandleFunc("GET /api/auth/signup-options", func(w http.ResponseWriter, r *http.Request) {
		if !s.Local || !s.S.SignUpOpen(r.Context()) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "sign-up is closed"})
			return
		}
		writeJSON(w, http.StatusOK, s.S.SignUpOptions(r.Context()))
	})
	m.HandleFunc("GET /api/auth/organizations", func(w http.ResponseWriter, r *http.Request) {
		os, err := s.S.PublicOrgs(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, os)
	})
	resets := perHour(20, 10)
	m.HandleFunc("POST /api/auth/forgot", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Email string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		if ok, _ := resets.allow(s.clientIP(r), time.Now()); !ok {
			writeErr(w, errSlow)
			return
		}
		if s.Local { // answered at once: how long it took tells nothing either
			ctx, ci := context.WithoutCancel(r.Context()), s.clientInfo(r)
			if siteCall(r) {
				go s.S.ForgotOutside(ctx, r.Header.Get("X-App"), in.Email, ci)
			} else {
				go s.S.ForgotPassword(ctx, in.Email, ci)
			}
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/auth/reset", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Token, Password string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		if err := s.S.ResetPassword(r.Context(), in.Token, in.Password, s.clientInfo(r)); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/auth/verify", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Token, Password string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		if siteCall(r) { // the link and the password are what a sign-in asks for: it is one
			email, err := s.S.VerifyOutside(r.Context(), in.Token, in.Password)
			if err != nil {
				writeErr(w, err)
				return
			}
			res, err := s.S.SignInOutside(r.Context(), email, in.Password, s.clientInfo(r))
			s.loginReply(w, r, res, err)
			return
		}
		st, err := s.S.VerifyEmail(r.Context(), in.Token)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": st})
	})
	m.HandleFunc("POST /api/auth/signup", func(w http.ResponseWriter, r *http.Request) {
		if !s.Local {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "built-in sign-in is off"})
			return
		}
		var in app.RegisterInput
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		res, err := s.S.Register(r.Context(), in, s.webBase(r))
		if err != nil {
			writeErr(w, err)
			return
		}
		if res.SignInResult != nil {
			res.SignInResult = s.handOver(w, r, res.SignInResult)
		}
		writeJSON(w, http.StatusOK, res)
	})
	h("POST /api/auth/password", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Current, New string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		res, err := s.S.ChangePassword(r.Context(), actor(r), in.Current, in.New)
		return s.handOver(w, r, res), err
	})
	h("PUT /api/users/{id}/password", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Password  string
			Temporary *bool
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		temp := in.Temporary == nil || *in.Temporary
		return map[string]bool{"ok": true}, s.S.SetUserPassword(r.Context(), actor(r), r.PathValue("id"), in.Password, temp)
	})
	h("GET /api/auth/mfa/status", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.MFAStatus(r.Context(), actor(r))
	})
	h("POST /api/auth/mfa/totp/start", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.StartTOTP(r.Context(), actor(r), s.S.Theme(r.Context()).Product)
	})
	h("POST /api/auth/mfa/totp/confirm", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Code string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		codes, err := s.S.ConfirmTOTP(r.Context(), actor(r), in.Code)
		return map[string]any{"recoveryCodes": codes}, err
	})
	h("POST /api/auth/mfa/totp/remove", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Code string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, s.S.RemoveTOTP(r.Context(), actor(r), in.Code)
	})
	h("POST /api/auth/mfa/recovery", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Code string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		codes, err := s.S.NewRecoveryCodes(r.Context(), actor(r), in.Code)
		return map[string]any{"recoveryCodes": codes}, err
	})
	h("POST /api/auth/mfa/email", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ On bool }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SetEmailCode(r.Context(), actor(r), in.On)
	})
	h("POST /api/users/{id}/mfa-reset", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.ResetMFA(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/users/{id}/external-reset", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.ResetExternalLinks(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/auth/signup-settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.SignUpSettings(r.Context(), actor(r))
	})
	h("PUT /api/auth/signup-settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in store.SignUp
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveSignUpSettings(r.Context(), actor(r), in)
	})
}
