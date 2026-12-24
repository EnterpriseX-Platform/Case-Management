package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
)

// Lists: the register (/api/lists) and the choices a field offers
// (/api/lists/{key}/choices; for forms open to everyone /api/public/lists).
func (s *Server) listRoutes(m *http.ServeMux, h route) {
	h("GET /api/lists", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.Lists(r.Context(), actor(r)) })
	h("GET /api/lists/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.List(r.Context(), actor(r), r.PathValue("key"))
	})
	h("PUT /api/lists/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Rev  string   `json:"rev"`
			List app.List `json:"list"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveList(r.Context(), actor(r), r.PathValue("key"), in.Rev, in.List)
	})
	h("DELETE /api/lists/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteList(r.Context(), actor(r), r.PathValue("key"))
	})
	h("GET /api/lists/{key}/entries", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		return s.S.Entries(r.Context(), actor(r), r.PathValue("key"), app.EntryFilter{Q: q.Get("q"), Parent: q.Get("parent"), State: q.Get("state"), Page: max(page, 0)})
	})
	h("PUT /api/lists/{key}/entries", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Changes []app.EntryChange `json:"changes"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveEntries(r.Context(), actor(r), r.PathValue("key"), in.Changes)
	})
	h("POST /api/lists/{key}/order", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ By, Code, Before string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.OrderEntries(r.Context(), actor(r), r.PathValue("key"), in.By, in.Code, in.Before)
	})
	h("GET /api/lists/{key}/uses", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ListUses(r.Context(), actor(r), r.PathValue("key"))
	})
	h("GET /api/lists/{key}/history", func(w http.ResponseWriter, r *http.Request) (any, error) {
		as, people, err := s.S.ListChanges(r.Context(), actor(r), r.PathValue("key"))
		return map[string]any{"changes": as, "people": people}, err
	})
	h("POST /api/lists/{key}/choices", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var q app.ChoiceAsk
		if err := decode(r, &q); err != nil {
			return nil, err
		}
		return s.S.Choices(r.Context(), actor(r), r.PathValue("key"), q)
	})

	// the body is the file, its name stands in the address
	table := func(w http.ResponseWriter, r *http.Request) ([][]string, error) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
		if err != nil {
			return nil, fmt.Errorf("%w: the file is larger than 10 MB", app.ErrInvalid)
		}
		return importer.Rows(r.URL.Query().Get("name"), b)
	}
	h("POST /api/lists/{key}/import", func(w http.ResponseWriter, r *http.Request) (any, error) {
		rows, err := table(w, r)
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		return s.S.ImportEntries(r.Context(), actor(r), r.PathValue("key"), q.Get("name"), rows, q.Get("order") == "1", q.Get("dry") == "1")
	})
	file := func(pattern string, make func(w http.ResponseWriter, r *http.Request) (*app.File, error)) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			f, err := make(w, r)
			if err != nil {
				writeErr(w, err)
				return
			}
			writeFile(w, f)
		})
	}
	file("POST /api/lists/{key}/refused", func(w http.ResponseWriter, r *http.Request) (*app.File, error) {
		rows, err := table(w, r)
		if err != nil {
			return nil, err
		}
		return s.S.RefusedEntries(r.Context(), actor(r), r.PathValue("key"), rows)
	})
	file("GET /api/lists/{key}/file", func(w http.ResponseWriter, r *http.Request) (*app.File, error) {
		q := r.URL.Query()
		return s.S.ListTable(r.Context(), actor(r), r.PathValue("key"), q.Get("format"), q.Get("blank") == "1")
	})

	h("GET /api/first-sources", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.FirstSources(r.Context(), actor(r))
	})
	h("GET /api/me/first-values", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.FirstValues(r.Context(), actor(r), r.URL.Query()["of"]), nil
	})
}
