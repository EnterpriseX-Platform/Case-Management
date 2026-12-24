package api

// Reports written as documents: drafts, publishing, versions, copies, and
// working one out for the screen or as a file.

import (
	"net/http"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func (s *Server) reportRoutes(h route) {
	draft := func(_ http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ReportDraft
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveReportDraft(r.Context(), actor(r), r.PathValue("id"), in) // without an id: a new one
	}
	h("POST /api/report-templates", draft)
	h("PUT /api/report-templates/{id}/draft", draft)
	h("DELETE /api/report-templates/{id}/draft", func(w http.ResponseWriter, r *http.Request) (any, error) {
		rev, _ := strconv.Atoi(r.URL.Query().Get("rev"))
		return s.S.DropReportDraft(r.Context(), actor(r), r.PathValue("id"), rev)
	})
	h("POST /api/report-templates/{id}/publish", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Rev  int    `json:"rev"`
			Note string `json:"note"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.PublishReport(r.Context(), actor(r), r.PathValue("id"), in.Rev, in.Note)
	})
	h("GET /api/report-templates/{id}/versions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.KeptVersions(r.Context(), actor(r), "report", r.PathValue("id"))
	})
	h("POST /api/report-templates/{id}/back", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Rev, To int }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.BackReport(r.Context(), actor(r), r.PathValue("id"), in.Rev, in.To)
	})
	h("POST /api/report-templates/{id}/copy", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Name string `json:"name"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.CopyReport(r.Context(), actor(r), r.PathValue("id"), in.Name)
	})
	// doc: a document worked out with the answers; who builds reports can also
	// send the unsaved one ("preview")
	h("POST /api/report-templates/{id}/doc", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Answers map[string]string     `json:"answers"`
			Content *store.ReportTemplate `json:"content"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		t := in.Content
		if r.PathValue("id") == "preview" {
			if !s.S.MayBuildReports(r.Context(), actor(r)) || t == nil {
				return nil, app.ErrForbidden
			}
			t.ID, t.UID = "", ""
		} else {
			var err error
			if t, err = s.S.ReportTemplate(r.Context(), actor(r), r.PathValue("id")); err != nil {
				return nil, err
			}
		}
		format := r.URL.Query().Get("format")
		if format == "" {
			return s.S.RunReportDoc(r.Context(), actor(r), t, in.Answers)
		}
		f, err := s.S.ExportReportDoc(r.Context(), actor(r), t, in.Answers, format)
		if err != nil {
			return nil, err
		}
		writeFile(w, f)
		return nil, nil
	})
}
