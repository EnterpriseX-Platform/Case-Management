package api

import (
	"net/http"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// Lists of cases, and what a person keeps at hand. Inside an app (X-App) they
// are about the cases of that app.
func (s *Server) caseListRoutes(h route) {
	h("GET /api/case-lists", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CaseLists(r.Context(), actor(r))
	})
	h("GET /api/case-lists/fields", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ListFields(r.Context(), actor(r))
	})
	h("GET /api/case-lists/choices", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ListChoices(r.Context(), actor(r))
	})
	h("POST /api/case-lists/cases", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ListAsk
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.CaseTable(r.Context(), actor(r), in)
	})
	h("POST /api/case-lists/export", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			app.ListAsk
			Print app.ListPrint `json:"print"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		f, err := s.S.ExportList(r.Context(), actor(r), in.ListAsk, r.URL.Query().Get("format"), in.Print)
		if err != nil {
			return nil, err
		}
		writeFile(w, f)
		return nil, nil
	})
	h("GET /api/app/counts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		year, _ := strconv.Atoi(r.URL.Query().Get("year"))
		return s.S.MenuCounts(r.Context(), actor(r), year)
	})
	h("PUT /api/app/year", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Year int }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, s.S.SetYear(r.Context(), actor(r), in.Year)
	})
	h("GET /api/places", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.MyPlaces(r.Context(), actor(r))
	})
	h("PUT /api/places/pins", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			app.Place
			On bool `json:"on"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.Pin(r.Context(), actor(r), in.Place, in.On); err != nil {
			return nil, err
		}
		return s.S.MyPlaces(r.Context(), actor(r))
	})
	h("PUT /api/places/recent/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.Visited(r.Context(), actor(r), r.PathValue("id"))
	})
}
