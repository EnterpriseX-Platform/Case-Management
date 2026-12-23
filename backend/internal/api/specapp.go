package api

import "net/http"

// The description (OpenAPI) of the API of one app, made from what the app is.
func (s *Server) specRoutes(m *http.ServeMux, h func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))) {
}
