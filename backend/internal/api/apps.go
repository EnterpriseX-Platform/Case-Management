package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// appRoutes: apps as people see them, and making and publishing them.
func (s *Server) appRoutes(m *http.ServeMux, h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	h("GET /api/app", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var as []string
		if x := r.URL.Query().Get("as"); x != "" {
			as = strings.Split(x, ",")
		}
		return s.S.App(r.Context(), actor(r), as)
	})
	h("GET /api/my/apps", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.MyApps(r.Context(), actor(r))
	})
	h("GET /api/apps", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Apps(r.Context(), actor(r))
	})
	h("POST /api/apps", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Key  string     `json:"key"`
			Name store.Text `json:"name"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := app.NewKey(in.Key); err != nil {
			return nil, err
		}
		return s.S.CreateApp(r.Context(), actor(r), in.Key, in.Name)
	})
	h("GET /api/apps/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AppDetail(r.Context(), actor(r), r.PathValue("key"))
	})
	h("PUT /api/apps/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.AppEdit
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveApp(r.Context(), actor(r), r.PathValue("key"), in)
	})
	h("POST /api/apps/{key}/review", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Rev int `json:"rev"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ReviewApp(r.Context(), actor(r), r.PathValue("key"), in.Rev)
	})
	h("GET /api/apps/{key}/systems", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ServiceAccounts(r.Context(), actor(r), r.PathValue("key"))
	})
	h("POST /api/apps/{key}/systems", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Name  string   `json:"name"`
			Roles []string `json:"roles"`
			Days  int      `json:"days"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		w.Header().Set("Cache-Control", "no-store")
		return s.S.AddServiceAccount(r.Context(), actor(r), r.PathValue("key"), app.ServiceAccount{Name: in.Name, Roles: in.Roles}, in.Days)
	})
	h("DELETE /api/apps/{key}/systems/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.RevokeServiceAccount(r.Context(), actor(r), r.PathValue("key"), r.PathValue("id"))
	})
	h("DELETE /api/apps/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteApp(r.Context(), actor(r), r.PathValue("key"))
	})
	m.HandleFunc("GET /api/apps/{key}/export", func(w http.ResponseWriter, r *http.Request) {
		b, name, err := s.S.ExportWholeApp(r.Context(), actor(r), r.PathValue("key"))
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Write(b)
	})
	h("POST /api/apps/{key}/state", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Paused bool `json:"paused"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.PauseApp(r.Context(), actor(r), r.PathValue("key"), in.Paused)
	})
	h("POST /api/apps/{key}/adopt", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Process string `json:"process"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.Keys(r.Context(), store.KindProcess, &in.Process); err != nil {
			return nil, err
		}
		n, err := s.S.AdoptCases(r.Context(), actor(r), r.PathValue("key"), in.Process)
		return map[string]int{"cases": n}, err
	})
	h("POST /api/apps/{key}/releases", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Note string `json:"note"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.RequestRelease(r.Context(), actor(r), r.PathValue("key"), in.Note)
	})
	h("GET /api/apps/{key}/releases/{no}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		no, err := strconv.Atoi(r.PathValue("no"))
		if err != nil {
			return nil, store.ErrNotFound
		}
		return s.S.AppRelease(r.Context(), actor(r), r.PathValue("key"), no)
	})
	h("POST /api/apps/{key}/releases/{no}/{action}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		no, err := strconv.Atoi(r.PathValue("no"))
		if err != nil {
			return nil, store.ErrNotFound
		}
		var in struct {
			Reason string `json:"reason"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		switch r.PathValue("action") {
		case "approve":
			return s.S.DecideRelease(r.Context(), actor(r), r.PathValue("key"), no, true, in.Reason)
		case "refuse":
			return s.S.DecideRelease(r.Context(), actor(r), r.PathValue("key"), no, false, in.Reason)
		case "back":
			return s.S.GoBack(r.Context(), actor(r), r.PathValue("key"), no, in.Reason)
		}
		return nil, store.ErrNotFound
	})
	h("GET /api/versions/{id}/needs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleDesigner) && !s.S.LooksAfterApps(r.Context(), actor(r)) {
			return nil, app.ErrForbidden
		}
		n, err := s.S.Needs(r.Context(), r.PathValue("id"))
		if err == nil {
			s.S.WebLines(r.Context(), r.PathValue("id"), n)
		}
		return n, err
	})
	h("GET /api/processes/{key}/uses", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleDesigner) && !actor(r).Has(app.RoleApprover) && !s.S.LooksAfterApps(r.Context(), actor(r)) {
			return nil, app.ErrForbidden
		}
		return s.S.ProcessUses(r.Context(), r.PathValue("key"))
	})
}

// asService answers a call of another system: only cases, work, files, data sets
// and the description of all this, and only in the app its account belongs to.
func (s *Server) asService(m *http.ServeMux, w http.ResponseWriter, r *http.Request, tok string) {
	a, key, err := s.S.VerifyService(app.WithOrigin(r.Context(), s.clientIP(r)), tok)
	if err != nil {
		askSecret(w, r)
		writeErr(w, errUnauthorized)
		return
	}
	if sw, ok := w.(*statusWriter); ok {
		sw.by = &a
	}
	if r, err = s.byName(m, r); err != nil {
		writeErr(w, err)
		return
	}
	if x := s.S.KeyOr(r.Context(), store.KindApp, r.Header.Get("X-App")); !app.ServicePath(r.URL.Path) && r.URL.Path != specPath(key) || (x != "" && x != key) || r.Header.Get("X-App-Draft") != "" || r.Header.Get("X-View-As") != "" {
		writeErr(w, app.ErrForbidden)
		return
	}
	ctx, err := s.S.EnterApp(app.WithOrigin(context.WithValue(r.Context(), ctxKey{}, a), s.clientIP(r)), a, key, false)
	if err != nil {
		writeErr(w, err)
		return
	}
	r = r.WithContext(app.WithLang(ctx, langCookie(r)))
	if ok, wait := s.lim.allow(clientKey(r, a.ID), time.Now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeErr(w, errSlow)
		return
	}
	httpRequests.Add(1)
	m.ServeHTTP(w, r)
}
