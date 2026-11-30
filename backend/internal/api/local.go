package api

// Built-in sign-in (AUTH=local): e-mail and password accounts kept by the
// system. Sessions are signed tokens sent as "Authorization: Bearer cm1...".

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var errMustChange = fmt.Errorf("%w: change your password before continuing", app.ErrForbidden)

// LocalAuth checks the session token of the built-in sign-in.
func (s *Server) LocalAuth(r *http.Request) (app.Actor, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return app.Actor{}, errUnauthorized
	}
	a, mustChange, err := s.S.VerifyToken(r.Context(), strings.TrimPrefix(h, "Bearer "))
	if err != nil {
		return app.Actor{}, errUnauthorized
	}
	if mustChange && r.URL.Path != "/api/auth/password" && r.URL.Path != "/api/me" {
		return app.Actor{}, errMustChange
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
		writeJSON(w, http.StatusOK, map[string]any{"mode": s.authMode(), "signUpOpen": s.Local && s.S.SignUpOpen(r.Context())})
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
		res, err := s.S.SignIn(r.Context(), in.Email, in.Password)
		if errors.Is(err, app.ErrBadLogin) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
			return
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	m.HandleFunc("POST /api/auth/signup", func(w http.ResponseWriter, r *http.Request) {
		if !s.Local {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "built-in sign-in is off"})
			return
		}
		var in struct{ Email, Name, Password string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		res, err := s.S.SignUp(r.Context(), in.Email, in.Name, in.Password)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	h("POST /api/auth/password", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Current, New string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ChangePassword(r.Context(), actor(r), in.Current, in.New)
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
