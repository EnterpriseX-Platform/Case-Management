package api

import (
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// formRoutes: copies of forms, sections kept to be used again, forms on paper.
func (s *Server) formRoutes(h route) {
	h("POST /api/forms/{key}/copy", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Key, Name string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := app.NewKey(in.Key); err != nil {
			return nil, err
		}
		return s.S.CopyForm(r.Context(), actor(r), r.PathValue("key"), in.Key, in.Name)
	})
	h("GET /api/cases/{id}/print", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CasePrint(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/cases/{id}/parts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CaseParts(r.Context(), actor(r), r.PathValue("id"), r.URL.Query().Get("step"))
	})
	h("GET /api/cases/{id}/report", func(w http.ResponseWriter, r *http.Request) (any, error) {
		f, err := s.S.CaseReport(r.Context(), actor(r), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		writeFile(w, f)
		return nil, nil
	})
	h("GET /api/form-parts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.FormParts(r.Context(), actor(r))
	})
	h("PUT /api/form-parts/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var p app.FormPart
		if err := decode(r, &p); err != nil {
			return nil, err
		}
		p.Key = r.PathValue("key")
		return s.S.SaveFormPart(r.Context(), actor(r), p)
	})
	h("DELETE /api/form-parts/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteFormPart(r.Context(), actor(r), r.PathValue("key"))
	})
}
