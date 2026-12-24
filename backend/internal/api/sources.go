package api

import (
	"fmt"
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

var errNotBuilt = fmt.Errorf("%w: this is not there yet", app.ErrInvalid)

// sourceRoutes: the systems outside, for administrators, and what the builders
// of an app do with them.
func (s *Server) sourceRoutes(h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	admin := func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleAdmin) {
			return nil, app.ErrForbidden
		}
		return nil, errNotBuilt
	}
	h("GET /api/sources", admin)
	h("POST /api/sources", admin)
	h("PUT /api/sources/{id}", admin)
	h("DELETE /api/sources/{id}", admin)
	h("PUT /api/sources/{id}/secret", admin)
	h("POST /api/sources/{id}/test", admin)
	h("POST /api/sources/{id}/objects", admin)
	h("POST /api/sources/{id}/shape", admin)
	h("GET /api/source-calls", admin)
	h("POST /api/source-calls/{request}/settle", admin)

	team := func(w http.ResponseWriter, r *http.Request) (any, error) { return nil, errNotBuilt }
	h("GET /api/apps/{key}/linked", team)
	h("PUT /api/apps/{key}/linked/needs/{need}", team)
	h("POST /api/apps/{key}/linked/objects", team)
	h("POST /api/apps/{key}/linked/shape", team)
	h("POST /api/apps/{key}/linked/example", team)
	h("POST /api/apps/{key}/linked/approvals", team)
}
