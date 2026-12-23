package api

import (
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// documentRoutes: the files of all cases in folders, and the cases without one.
func (s *Server) documentRoutes(h route) {
	h("GET /api/documents/types", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.DocTypes(r.Context(), actor(r))
	})
	h("POST /api/documents", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var q app.DocQuery
		if err := decode(r, &q); err != nil {
			return nil, err
		}
		return s.S.Documents(r.Context(), actor(r), q)
	})
	h("POST /api/documents/zip", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var q app.DocQuery
		if err := decode(r, &q); err != nil {
			return nil, err
		}
		tmp, err := os.CreateTemp("", "cm-zip-*") // whole before it is sent: half a ZIP cannot be opened
		if err != nil {
			return nil, err
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		if err := s.S.DocumentsZip(r.Context(), actor(r), q, s.clientIP(r), tmp); err != nil {
			return nil, err
		}
		size, err := tmp.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "documents-" + s.S.Now().Format("2006-01-02") + ".zip"}))
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.Copy(w, tmp)
		return nil, nil
	})
	h("GET /api/documents/missing", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		return s.S.MissingFiles(r.Context(), actor(r), q.Get("type"), q.Get("field"), q.Get("all") != "1")
	})
}
