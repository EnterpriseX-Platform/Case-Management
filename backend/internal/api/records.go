package api

import "net/http"

// recordRoutes: records of systems outside, for the people of an app.
func (s *Server) recordRoutes(h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	people := func(w http.ResponseWriter, r *http.Request) (any, error) { return nil, errNotBuilt }
	h("GET /api/records", people)
	h("POST /api/records/{op}/rows", people)
	h("POST /api/records/{op}/row", people)
	h("POST /api/records/{op}/run", people)
	h("POST /api/records/calls/{request}/look", people)
	h("POST /api/records/calls/{request}/settle", people)
}
