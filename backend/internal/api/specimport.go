package api

import "net/http"

// Connectors made from the API description of another system.
func (s *Server) specImportRoutes(m *http.ServeMux, h func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))) {
}
