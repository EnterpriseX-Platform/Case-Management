package api

import (
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The gallery of dashboards: copies and single files. The dashboards
// themselves are in http.go.
func (s *Server) dashRoutes(h route) {
	h("GET /api/dashboards/gallery", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.DashboardGallery(r.Context(), actor(r))
	})
	h("POST /api/dashboards/{id}/copy", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Name string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.CopyDashboard(r.Context(), actor(r), r.PathValue("id"), in.Name)
	})
	type file struct {
		Dashboard store.Dashboard
		Match     app.DashMatch
	}
	h("POST /api/dashboards/file/check", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in file
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.CheckDashboardFile(r.Context(), actor(r), &in.Dashboard, in.Match)
	})
	h("POST /api/dashboards/file", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in file
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ImportDashboardFile(r.Context(), actor(r), &in.Dashboard, in.Match)
	})
}
