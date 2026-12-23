package api

import (
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
)

// The modules an organisation can begin with: which there are, and adding one
// to a living organisation. A new one gets them in POST /api/platform/tenants.
func (s *Server) starterRoutes(m *http.ServeMux, h func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))) {
	h("GET /api/starters", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return starters.Default.State(r.Context(), s.S, actor(r))
	})
	h("POST /api/starters/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Again bool `json:"again"` // what is here already gets new drafts
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return starters.Default.Add(r.Context(), s.S, actor(r), r.PathValue("key"), in.Again)
	})
}
