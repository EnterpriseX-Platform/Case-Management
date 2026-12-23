package api

import (
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// platformRoutes: tenants (platform administrators) and the e-mail → tenant
// lookup used by the root sign-in page.
func (s *Server) platformRoutes(m *http.ServeMux, h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	h("GET /api/platform/tenants", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ListTenants(r.Context(), actor(r))
	})
	h("POST /api/platform/tenants", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			store.TenantDef
			Modules []string `json:"modules"` // base modules it begins with
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if !s.S.IsPlatformAdmin(r.Context(), actor(r)) {
			return nil, app.ErrForbidden
		}
		ms, err := starters.Default.Modules(in.Modules)
		if err != nil {
			return nil, err
		}
		return s.S.CreateTenant(r.Context(), actor(r), in.TenantDef, ms...)
	})
	h("PUT /api/platform/tenants/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Active bool }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SetTenantActive(r.Context(), actor(r), r.PathValue("key"), in.Active)
	})
	h("GET /api/platform/me", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"platformAdmin": s.S.IsPlatformAdmin(r.Context(), actor(r))}, nil
	})
	// POST so the e-mail never appears in an address or a log line
	m.HandleFunc("POST /api/platform/tenant-of", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Email string }
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, s.S.TenantsFor(r.Context(), in.Email))
	})
}

// tenantKey is the request's tenant key (the home tenant when none is named).
func (s *Server) tenantKey(r *http.Request) string {
	if t := store.TenantOf(r.Context()); t != "" {
		return t
	}
	return s.S.HomeTenant()
}
