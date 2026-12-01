package api

import (
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type route func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))

func writeFile(w http.ResponseWriter, f *app.File) {
	w.Header().Set("Content-Type", f.Type)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Data)))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(f.Data)
}

// exportRoutes: case list export, dashboard export and report templates.
func (s *Server) exportRoutes(h route) {
	h("GET /api/exports/columns", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ExportColumns(r.Context())
	})
	h("POST /api/exports/cases", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.CaseListFilter
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		f, err := s.S.ExportCases(r.Context(), actor(r), in, r.URL.Query().Get("format"))
		if err != nil {
			return nil, err
		}
		writeFile(w, f)
		return nil, nil
	})
	h("GET /api/dashboards/{id}/export", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		in := app.DashExportInput{From: q.Get("from"), To: q.Get("to"), Panel: q.Get("panel"), Process: q.Get("process"), Vars: map[string]string{}}
		for k, v := range q {
			if strings.HasPrefix(k, "var-") {
				in.Vars[strings.TrimPrefix(k, "var-")] = strings.Join(v, "|")
			}
		}
		f, err := s.S.ExportDashboard(r.Context(), actor(r), r.PathValue("id"), q.Get("format"), in)
		if err != nil {
			return nil, err
		}
		writeFile(w, f)
		return nil, nil
	})

	h("GET /api/report-templates", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ReportTemplates(r.Context(), actor(r))
	})
	h("GET /api/report-templates/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ReportTemplate(r.Context(), actor(r), r.PathValue("id"))
	})
	h("PUT /api/report-templates/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var t store.ReportTemplate
		if err := decode(r, &t); err != nil {
			return nil, err
		}
		t.ID = ""
		if id := r.PathValue("id"); id != "new" {
			t.ID = id
		}
		return s.S.SaveReportTemplate(r.Context(), actor(r), &t)
	})
	h("DELETE /api/report-templates/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteReportTemplate(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/report-templates/{id}/send", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.SendReportTemplateNow(r.Context(), actor(r), r.PathValue("id"))
	})
	// run: a saved template by id, or (admins) an unsaved one from the body ("preview")
	h("POST /api/report-templates/{id}/run", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var t *store.ReportTemplate
		if r.PathValue("id") == "preview" {
			if !actor(r).Has(app.RoleAdmin) {
				return nil, app.ErrForbidden
			}
			t = &store.ReportTemplate{}
			if err := decode(r, t); err != nil {
				return nil, err
			}
		} else {
			var err error
			if t, err = s.S.ReportTemplate(r.Context(), actor(r), r.PathValue("id")); err != nil {
				return nil, err
			}
		}
		q := r.URL.Query()
		run, err := s.S.RunReportTemplate(r.Context(), actor(r), t, q.Get("from"), q.Get("to"))
		if err != nil {
			return nil, err
		}
		format := q.Get("format")
		if format == "" {
			return run, nil
		}
		files, err := run.Files([]string{format}, s.S.Now())
		if err != nil {
			return nil, err
		}
		writeFile(w, &files[0])
		return nil, nil
	})
}
