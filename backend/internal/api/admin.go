package api

// Administration: import with mapping, organisations and users in bulk, and
// what an administrator looks at.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const maxImportFile = 20 << 20

func (s *Server) adminRoutes(m *http.ServeMux, h route) {
	// a file, or cells copied from a spreadsheet as "pasted", with the job as JSON
	h("POST /api/imports/read", func(w http.ResponseWriter, r *http.Request) (any, error) {
		_, table, _, err := s.importUpload(w, r)
		if err != nil {
			return nil, err
		}
		target, err := s.targetKey(r.Context(), r.FormValue("target"))
		if err != nil {
			return nil, err
		}
		return s.S.ReadImport(r.Context(), actor(r), target, table)
	})
	h("POST /api/imports/check", func(w http.ResponseWriter, r *http.Request) (any, error) {
		_, table, j, err := s.importUpload(w, r)
		if err != nil {
			return nil, err
		}
		return s.S.CheckImport(r.Context(), actor(r), j, table)
	})
	h("POST /api/imports/run", func(w http.ResponseWriter, r *http.Request) (any, error) {
		name, table, j, err := s.importUpload(w, r)
		if err != nil {
			return nil, err
		}
		return s.S.RunImport(r.Context(), actor(r), j, name, table)
	})
	h("GET /api/import-targets", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ImportChoices(r.Context(), actor(r))
	})
	h("GET /api/import-runs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ImportRuns(r.Context(), actor(r))
	})
	h("GET /api/import-jobs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ImportJobs(r.Context(), actor(r))
	})
	h("PUT /api/import-jobs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ImportJob
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		var err error
		if in.Target, err = s.targetKey(r.Context(), in.Target); err != nil {
			return nil, err
		}
		return s.S.SaveImportJob(r.Context(), actor(r), in)
	})
	h("DELETE /api/import-jobs/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteImportJob(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/people", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		num := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
		return s.S.PeoplePage(r.Context(), actor(r), app.PeopleFilter{Q: q.Get("q"), Role: q.Get("role"), Org: q.Get("org"), Below: q.Get("below") == "1",
			State: q.Get("state"), Need: q.Get("need"), Page: num("page"), Size: num("size"), Sort: q.Get("sort")})
	})
	h("GET /api/people/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Person(r.Context(), actor(r), r.PathValue("id"))
	})
	h("PUT /api/people/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.PersonChange
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ChangePerson(r.Context(), actor(r), r.PathValue("id"), in)
	})
	h("GET /api/people/{id}/access", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.PersonAccess(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/people/{id}/invite", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.InvitePerson(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/people-change", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ManyChange
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		for i := range in.IDs {
			if err := s.S.Keys(r.Context(), store.KindUser, &in.IDs[i]); err != nil {
				return nil, err
			}
		}
		n, err := s.S.ChangePeople(r.Context(), actor(r), in)
		return map[string]int{"changed": n}, err
	})
	h("PUT /api/apps/{key}/systems/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.SystemChange
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ChangeServiceAccount(r.Context(), actor(r), r.PathValue("key"), r.PathValue("id"), in)
	})
	h("POST /api/apps/{key}/systems/{id}/secret", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Days int `json:"days"`
			Keep int `json:"keep"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		w.Header().Set("Cache-Control", "no-store")
		return s.S.RenewServiceSecret(r.Context(), actor(r), r.PathValue("key"), r.PathValue("id"), in.Days, in.Keep)
	})
	h("GET /api/system-state", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.SystemPage(r.Context(), actor(r))
	})
	h("PUT /api/system-hold", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			On  bool   `json:"on"`
			Why string `json:"why"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.HoldSystem(r.Context(), actor(r), in.On, in.Why); err != nil {
			return nil, err
		}
		return map[string]bool{"on": in.On}, nil
	})
	h("GET /api/page-use", func(w http.ResponseWriter, r *http.Request) (any, error) {
		n, _ := strconv.Atoi(r.URL.Query().Get("days"))
		return s.S.PageUse(r.Context(), actor(r), n)
	})
	h("POST /api/page-use", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Page string `json:"page"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if actor(r).ID == "" {
			return nil, errUnauthorized
		}
		s.S.NotePage(r.Context(), r.Header.Get("X-App"), in.Page)
		return map[string]bool{"ok": true}, nil
	})
	h("GET /api/session-left", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if tok, err := s.sessionToken(r); err == nil {
			return s.S.SessionLeft(r.Context(), tok), nil
		}
		return nil, nil
	})
	h("POST /api/holidays/read", func(w http.ResponseWriter, r *http.Request) (any, error) {
		_, table, _, err := s.importUpload(w, r)
		if err != nil {
			return nil, err
		}
		return s.S.ReadHolidays(r.Context(), actor(r), table)
	})
	h("GET /api/role-table", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.RoleTable(r.Context(), actor(r)) })
	h("GET /api/known-roles", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleAdmin) {
			return nil, app.ErrForbidden
		}
		return s.S.KnownRoles(r.Context())
	})
	h("GET /api/import-targets/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ImportTarget(r.Context(), actor(r), r.PathValue("key"))
	})
	file := func(pattern string, f func(r *http.Request) (*app.File, error)) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			x, err := f(r)
			if err != nil {
				writeErr(w, err)
				return
			}
			writeFile(w, x)
		})
	}
	file("GET /api/role-table/file", func(r *http.Request) (*app.File, error) {
		return s.S.ExportRoleTable(r.Context(), actor(r), r.URL.Query().Get("lang"))
	})
	file("GET /api/import-targets/{key}/file", func(r *http.Request) (*app.File, error) {
		q := r.URL.Query()
		return s.S.ImportTable(r.Context(), actor(r), r.PathValue("key"), q.Get("lang"), q.Get("empty") == "1")
	})
	file("GET /api/import-runs/{id}/refused", func(r *http.Request) (*app.File, error) {
		return s.S.RefusedRows(r.Context(), actor(r), r.PathValue("id"), r.URL.Query().Get("lang"))
	})
}

// importUpload reads the table and the job of an import. Nobody gets the
// server to read a file who may not import anything.
func (s *Server) importUpload(w http.ResponseWriter, r *http.Request) (name string, table [][]string, j app.ImportJob, err error) {
	if by := actor(r); !by.Has(app.RoleAdmin) && !by.Has(app.RoleDesigner) {
		return "", nil, j, app.ErrForbidden
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportFile+1<<20)
	if err := r.ParseMultipartForm(maxImportFile); err != nil {
		return "", nil, j, fmt.Errorf("%w: the file is larger than 20 MB", app.ErrInvalid)
	}
	if x := r.FormValue("job"); x != "" {
		if err := json.Unmarshal([]byte(x), &j); err != nil {
			return "", nil, j, fmt.Errorf("%w: %v", app.ErrInvalid, err)
		}
		if j.Target, err = s.targetKey(r.Context(), j.Target); err != nil {
			return "", nil, j, err
		}
	}
	if x := r.FormValue("pasted"); x != "" {
		for line := range strings.SplitSeq(strings.ReplaceAll(x, "\r\n", "\n"), "\n") {
			table = append(table, strings.Split(line, "\t"))
		}
		return "", table, j, nil
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return "", nil, j, fmt.Errorf("%w: choose a file", app.ErrInvalid)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return "", nil, j, err
	}
	table, err = importer.Rows(hdr.Filename, data)
	return hdr.Filename, table, j, err
}
