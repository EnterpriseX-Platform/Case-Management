package api

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type route func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error))

// fileRoutes: attachments and full-text search.
func (s *Server) fileRoutes(m *http.ServeMux, h route) {
	h("GET /api/files/limits", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.FileLimits(r.Context()), nil
	})
	// multipart: one or more "file" parts, optional "caseId" and "field", the key of
	// the field they are for: who may not see it cannot open them
	h("POST /api/files", func(w http.ResponseWriter, r *http.Request) (any, error) {
		lim := s.S.FileLimits(r.Context())
		r.Body = http.MaxBytesReader(w, r.Body, lim.MaxBytes*10+(1<<20))
		mr, err := r.MultipartReader()
		if err != nil {
			return nil, errors.Join(app.ErrInvalid, err)
		}
		type part struct {
			name string
			data []byte
		}
		var parts []part
		caseID, field := r.URL.Query().Get("caseId"), r.URL.Query().Get("field")
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, errors.Join(app.ErrInvalid, err)
			}
			switch p.FormName() {
			case "caseId":
				b, _ := io.ReadAll(io.LimitReader(p, 200))
				caseID = strings.TrimSpace(string(b))
			case "field":
				b, _ := io.ReadAll(io.LimitReader(p, 200))
				field = strings.TrimSpace(string(b))
			case "file":
				b, err := io.ReadAll(io.LimitReader(p, lim.MaxBytes+1))
				if err != nil {
					return nil, errors.Join(app.ErrInvalid, err)
				}
				parts = append(parts, part{p.FileName(), b})
			}
		}
		if len(parts) == 0 {
			return nil, fmt.Errorf("%w: no file", app.ErrInvalid)
		}
		out := []*store.FileMeta{}
		for _, p := range parts {
			f, err := s.S.UploadFor(r.Context(), actor(r), caseID, field, p.name, p.data)
			if err != nil {
				return nil, err
			}
			out = append(out, f)
		}
		return out, nil
	})
	h("GET /api/cases/{id}/letters", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Letters(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/cases/{id}/letters/{letter}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.Reissue
		if err := decode(r, &in); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		return s.S.IssueLetter(r.Context(), actor(r), r.PathValue("id"), r.PathValue("letter"), in)
	})
	h("GET /api/cases/{id}/letters/{letter}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Letter(r.Context(), actor(r), r.PathValue("id"), r.PathValue("letter"))
	})
	h("POST /api/cases/{id}/letters/{letter}/end", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, s.S.EndLetter(r.Context(), actor(r), r.PathValue("id"), r.PathValue("letter"), in.Reason)
	})
	h("GET /api/cases/{id}/files", func(w http.ResponseWriter, r *http.Request) (any, error) {
		fs, err := s.S.CaseFiles(r.Context(), actor(r), r.PathValue("id"), r.URL.Query().Get("deleted") == "1")
		if err != nil {
			return nil, err
		}
		var ids []string
		for _, f := range fs {
			ids = append(ids, f.UploadedBy)
		}
		may, err := s.S.FileRights(r.Context(), actor(r), r.PathValue("id"), fs)
		return map[string]any{"files": fs, "people": s.S.People(r.Context(), ids...), "may": may}, err
	})
	// a new version of a document: the request body is the file, its name in ?name=
	h("POST /api/files/{id}/version", func(w http.ResponseWriter, r *http.Request) (any, error) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, s.S.FileLimits(r.Context()).MaxBytes+1))
		if err != nil {
			return nil, errors.Join(app.ErrInvalid, err)
		}
		return s.S.UploadVersion(r.Context(), actor(r), r.PathValue("id"), r.URL.Query().Get("name"), b)
	})
	h("PUT /api/files/{id}/class", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Class string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, s.S.SetFileClass(r.Context(), actor(r), r.PathValue("id"), in.Class)
	})
	h("GET /api/files/{id}/info", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.FileInfo(r.Context(), actor(r), r.PathValue("id"), r.URL.Query().Get("case"))
	})
	// content: inline for PDF and images (?preview=1), otherwise an attachment
	m.HandleFunc("GET /api/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		mode := "download"
		if r.URL.Query().Get("preview") == "1" {
			mode = "preview"
		}
		f, data, err := s.S.OpenFile(r.Context(), actor(r), r.PathValue("id"), r.URL.Query().Get("case"), mode, s.clientIP(r))
		if err != nil {
			writeErr(w, err)
			return
		}
		disp := "attachment"
		if mode == "preview" && app.Inline(f) {
			disp = "inline"
		}
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": f.Name}))
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Checksum-Sha256", f.SHA256)
		w.Write(data)
	})
	h("POST /api/files/{id}/delete", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Reason string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, s.S.DeleteFile(r.Context(), actor(r), r.PathValue("id"), in.Reason)
	})
	h("GET /api/search", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		n, _ := strconv.Atoi(q.Get("limit"))
		return s.S.Search(r.Context(), actor(r), app.SearchInput{Q: q.Get("q"), CaseType: q.Get("caseType"), Status: q.Get("status"),
			From: q.Get("from"), To: q.Get("to"), Limit: n})
	})
}
