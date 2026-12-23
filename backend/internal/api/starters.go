package api

import "net/http"

// The modules an organisation can begin with: which there are, and adding one.
func (s *Server) starterRoutes(m *http.ServeMux, h func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))) {
}
