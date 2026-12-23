package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
)

// activityRoutes: calendars of activities. Inside an app (X-App) its own.
func (s *Server) activityRoutes(h route) {
	h("GET /api/calendars", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Plans(r.Context(), actor(r), r.URL.Query().Get("id"))
	})
	save := func(w http.ResponseWriter, r *http.Request) (any, error) {
		var p app.Plan
		if err := decode(r, &p); err != nil {
			return nil, err
		}
		p.ID = r.PathValue("id")
		return s.S.SavePlan(r.Context(), actor(r), p)
	}
	h("POST /api/calendars", save)
	h("PUT /api/calendars/{id}", save)
	h("DELETE /api/calendars/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeletePlan(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/activities/next", func(w http.ResponseWriter, r *http.Request) (any, error) {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		return s.S.NextActivities(r.Context(), actor(r), r.URL.Query().Get("calendar"), n)
	})
	h("GET /api/calendars/{id}/activities", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Activities(r.Context(), actor(r), r.PathValue("id"))
	})
	put := func(w http.ResponseWriter, r *http.Request) (any, error) {
		var a app.Activity
		if err := decode(r, &a); err != nil {
			return nil, err
		}
		a.ID = r.PathValue("no")
		return s.S.SaveActivity(r.Context(), actor(r), r.PathValue("id"), a)
	}
	h("POST /api/calendars/{id}/activities", put)
	h("PUT /api/calendars/{id}/activities/{no}", put)
	h("DELETE /api/calendars/{id}/activities/{no}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteActivity(r.Context(), actor(r), r.PathValue("id"), r.PathValue("no"))
	})
	h("POST /api/calendars/{id}/copy-year", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Year int }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		n, err := s.S.CopyYear(r.Context(), actor(r), r.PathValue("id"), in.Year)
		return map[string]int{"copied": n}, err
	})
	h("GET /api/calendars/{id}/xlsx", func(w http.ResponseWriter, r *http.Request) (any, error) {
		y, _ := strconv.Atoi(r.URL.Query().Get("year"))
		f, err := s.S.ActivitiesXLSX(r.Context(), actor(r), r.PathValue("id"), y)
		if err == nil {
			writeFile(w, f)
		}
		return nil, err
	})
	// ?try=1 only says what would change
	h("POST /api/calendars/{id}/import", func(w http.ResponseWriter, r *http.Request) (any, error) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
		if err != nil {
			return nil, fmt.Errorf("%w: the file is larger than 5 MB", app.ErrInvalid)
		}
		rows, err := importer.Rows(r.URL.Query().Get("name"), b)
		if err != nil {
			return nil, err
		}
		return s.S.ImportActivities(r.Context(), actor(r), r.PathValue("id"), rows, r.URL.Query().Get("try") == "1")
	})
}
