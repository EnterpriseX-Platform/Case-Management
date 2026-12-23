package api

import (
	"mime"
	"net/http"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// specPath is the one address of an app its own systems may read.
func specPath(key string) string { return "/api/apps/" + key + "/openapi.json" }

// The description (OpenAPI) of the API of one app, made from what the app is.
// ?draft=1 describes what its builder works on, ?roles=a,b what a system with
// these roles would read, ?download=1 sends it as a file.
func (s *Server) specRoutes(m *http.ServeMux, h func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))) {
	h("GET /api/apps/{key}/openapi.json", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q, key := r.URL.Query(), r.PathValue("key")
		ask := app.SpecAsk{Draft: q.Get("draft") == "1", Base: s.webBase(r)}
		if x := q.Get("roles"); x != "" {
			ask.Roles = strings.Split(x, ",")
		}
		doc, err := s.S.AppSpecFor(r.Context(), actor(r), key, ask)
		if err != nil {
			return nil, err
		}
		w.Header().Set("Cache-Control", "private, no-store") // it differs from reader to reader
		if q.Get("download") == "1" {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": key + "-openapi.json"}))
		}
		return doc, nil
	})
}
