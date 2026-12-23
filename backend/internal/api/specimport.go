package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// Connectors made from the API description of another system. The description
// is only read, and nothing of it is kept: the page makes an ordinary
// connector out of the operation somebody chooses.
func (s *Server) specImportRoutes(m *http.ServeMux, h func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))) {
	h("POST /api/connectors/from-spec", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleDesigner) {
			return nil, app.ErrForbidden
		}
		// in quotes a text may take twice its room
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2*app.MaxSpec+1<<10))
		if err != nil {
			return nil, fmt.Errorf("%w: the description is larger than 5 MB", app.ErrInvalid)
		}
		var in struct {
			Text      string `json:"text"`
			Operation string `json:"operation"`
		}
		if err := json.Unmarshal(b, &in); err != nil {
			return nil, fmt.Errorf("%w: %v", app.ErrInvalid, err)
		}
		return app.ReadSpec([]byte(in.Text), in.Operation)
	})
}
