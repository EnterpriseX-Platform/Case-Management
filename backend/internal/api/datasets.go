package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// serviceSecret is the secret of another system: as a bearer token, or for
// data sets as the password that Excel and Power BI ask for.
func serviceSecret(r *http.Request) (string, bool) {
	if tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && app.IsServiceSecret(tok) {
		return tok, true
	}
	if _, pw, ok := r.BasicAuth(); ok && app.DataPath(r.URL.Path) {
		return strings.TrimSpace(pw), true
	}
	return "", false
}

// askSecret lets such a program ask for name and password.
func askSecret(w http.ResponseWriter, r *http.Request) {
	if app.DataPath(r.URL.Path) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Data sets", charset="UTF-8"`)
	}
}

// cellText writes a value for CSV. A word that a spreadsheet would take for a
// formula is marked as a word.
func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case string:
		if x != "" && strings.ContainsRune("=+-@\t\r", rune(x[0])) {
			return "'" + x
		}
		return x
	}
	return fmt.Sprint(v)
}

func rowObject(cols []app.DataCol, r []any) json.RawMessage {
	var b bytes.Buffer // in the order of the columns
	b.WriteByte('{')
	for i, c := range cols {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(c.Name)
		v, _ := json.Marshal(r[i])
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes()
}

func rowObjects(cols []app.DataCol, rows [][]any) []json.RawMessage {
	out := make([]json.RawMessage, len(rows))
	for i, r := range rows {
		out[i] = rowObject(cols, r)
	}
	return out
}

// writeRows sends a table as CSV (for Excel, with its mark) or JSON.
func writeRows(w http.ResponseWriter, name, ext string, cols []app.DataCol, rows [][]any) {
	var b bytes.Buffer
	kind := "application/json; charset=utf-8"
	if ext == "csv" {
		kind = "text/csv; charset=utf-8"
		b.WriteString("\ufeff")
		c := csv.NewWriter(&b)
		head := make([]string, len(cols))
		for i, x := range cols {
			head[i] = cellText(x.Label)
		}
		_ = c.Write(head)
		for _, r := range rows {
			line := make([]string, len(r))
			for i, v := range r {
				line[i] = cellText(v)
			}
			_ = c.Write(line)
		}
		c.Flush()
	} else {
		_ = json.NewEncoder(&b).Encode(rowObjects(cols, rows))
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "." + ext}))
	_, _ = w.Write(b.Bytes())
}

func (s *Server) datasetRoutes(h route) {
	// OData answers and errors have a form of their own
	odata := func(pattern string, fn func(w http.ResponseWriter, r *http.Request, root string) error) {
		h(pattern, func(w http.ResponseWriter, r *http.Request) (any, error) {
			w.Header().Set("OData-Version", "4.0")
			w.Header().Set("Cache-Control", "no-store")
			err := fn(w, r, strings.TrimRight(s.webBase(r), "/")+s.S.APIPath(r.Context())+"/api/odata")
			code := http.StatusInternalServerError
			switch {
			case err == nil:
				return nil, nil
			case errors.Is(err, app.ErrInvalid):
				code = http.StatusBadRequest
			case errors.Is(err, app.ErrForbidden):
				code = http.StatusForbidden
			case errors.Is(err, store.ErrNotFound):
				code = http.StatusNotFound
			}
			if code == http.StatusInternalServerError {
				return nil, err
			}
			writeJSON(w, code, map[string]any{"error": map[string]string{"code": strconv.Itoa(code), "message": strings.TrimPrefix(err.Error(), app.ErrInvalid.Error()+": ")}})
			return nil, nil
		})
	}
	send := func(w http.ResponseWriter, v any) error {
		w.Header().Set("Content-Type", "application/json; odata.metadata=minimal; charset=utf-8")
		return json.NewEncoder(w).Encode(v)
	}
	service := func(w http.ResponseWriter, r *http.Request, root string) error {
		ds, err := s.S.Datasets(r.Context(), actor(r))
		if err != nil {
			return err
		}
		sets := []map[string]string{}
		for _, d := range ds {
			sets = append(sets, map[string]string{"name": d.Key, "title": d.Name, "kind": "EntitySet", "url": d.Key})
		}
		return send(w, map[string]any{"@odata.context": root + "/$metadata", "value": sets})
	}
	odata("GET /api/odata", service)
	odata("GET /api/odata/{$}", service)
	odata("GET /api/odata/$metadata", func(w http.ResponseWriter, r *http.Request, _ string) error {
		ds, err := s.S.Datasets(r.Context(), actor(r))
		if err != nil {
			return err
		}
		cols := map[string][]app.DataCol{}
		for i := range ds {
			if cols[ds[i].Key], err = s.S.DatasetCols(r.Context(), &ds[i]); err != nil {
				return err
			}
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, err = w.Write(app.ODataMetadata(ds, cols))
		return err
	})
	odata("GET /api/odata/{set}", func(w http.ResponseWriter, r *http.Request, root string) error {
		key, one, single := strings.Cut(r.PathValue("set"), "(")
		_, d, err := s.S.ReadDataset(r.Context(), actor(r), key, "OData")
		if err != nil {
			return err
		}
		q, err := app.ParseOData(r.URL.Query(), d.Cols)
		if err != nil {
			return err
		}
		if single { // Name('id')
			id := strings.Trim(strings.TrimPrefix(strings.TrimSuffix(one, ")"), "id="), "'")
			for _, x := range d.Rows {
				if x[0] == id {
					cols, rows, _, _ := q.Run(&app.DataRows{Cols: d.Cols, Rows: [][]any{x}}, 1)
					if len(rows) == 0 {
						break
					}
					o := map[string]json.RawMessage{}
					_ = json.Unmarshal(rowObject(cols, rows[0]), &o)
					o["@odata.context"], _ = json.Marshal(root + "/$metadata#" + key + "/$entity")
					return send(w, o)
				}
			}
			return store.ErrNotFound
		}
		cols, rows, total, more := q.Run(d, app.DataPage)
		of := key
		if len(cols) != len(d.Cols) {
			names := make([]string, len(cols))
			for i, c := range cols {
				names[i] = c.Name
			}
			of += "(" + strings.Join(names, ",") + ")"
		}
		out := map[string]any{"@odata.context": root + "/$metadata#" + of, "value": rowObjects(cols, rows)}
		if q.Count {
			out["@odata.count"] = total
		}
		if more {
			v := url.Values{}
			for k, x := range r.URL.Query() {
				v[k] = x
			}
			v.Set("$skip", strconv.Itoa(q.Skip+len(rows)))
			if q.Top >= 0 {
				v.Set("$top", strconv.Itoa(q.Top-len(rows)))
			}
			out["@odata.nextLink"] = root + "/" + url.PathEscape(key) + "?" + v.Encode()
		}
		return send(w, out)
	})
	odata("GET /api/odata/{set}/$count", func(w http.ResponseWriter, r *http.Request, _ string) error {
		_, d, err := s.S.ReadDataset(r.Context(), actor(r), r.PathValue("set"), "OData")
		if err != nil {
			return err
		}
		q, err := app.ParseOData(r.URL.Query(), d.Cols)
		if err != nil {
			return err
		}
		_, _, total, _ := q.Run(d, 0)
		w.Header().Set("Content-Type", "text/plain")
		_, err = fmt.Fprint(w, total)
		return err
	})
	// the same rows as one file: /api/data/<name>.csv or .json
	h("GET /api/data/{file}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		key, ext, _ := strings.Cut(r.PathValue("file"), ".")
		if ext != "csv" && ext != "json" {
			return nil, store.ErrNotFound
		}
		_, d, err := s.S.ReadDataset(r.Context(), actor(r), key, strings.ToUpper(ext))
		if err != nil {
			return nil, err
		}
		q, err := app.ParseOData(r.URL.Query(), d.Cols)
		if err != nil {
			return nil, err
		}
		cols, rows, _, _ := q.Run(d, app.MaxDashboardCases)
		w.Header().Set("Cache-Control", "no-store")
		writeRows(w, key, ext, cols, rows)
		return nil, nil
	})

	// for who builds the app
	h("POST /api/apps/{key}/datasets/preview", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var d store.Dataset
		if err := decode(r, &d); err != nil {
			return nil, err
		}
		if r.URL.Query().Get("open") == "1" {
			return s.S.PreviewOpen(r.Context(), actor(r), r.PathValue("key"), d)
		}
		rows, n, err := s.S.PreviewDataset(r.Context(), actor(r), r.PathValue("key"), d)
		return map[string]any{"data": rows, "total": n}, err
	})
	h("GET /api/apps/{key}/datasets/fields/{process}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.DatasetChoice(r.Context(), actor(r), r.PathValue("key"), r.PathValue("process"))
	})
	h("GET /api/apps/{key}/dataset-reads/{set}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.DatasetReads(r.Context(), actor(r), r.PathValue("key"), r.PathValue("set"))
	})
	h("GET /api/apps/{key}/open-data", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.OpenStates(r.Context(), actor(r), r.PathValue("key"))
	})
	h("POST /api/apps/{key}/open-data/{set}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Open bool `json:"open"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, s.S.DecideOpen(r.Context(), actor(r), r.PathValue("key"), r.PathValue("set"), in.Open)
	})

	// for everybody; the limiter of the public addresses counts
	h("GET /api/public/data", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.OpenDataList(r.Context()), nil })
	h("GET /api/public/data/{app}/{file}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		key, ext, file := strings.Cut(r.PathValue("file"), ".")
		x, err := s.S.OpenData(r.Context(), r.PathValue("app"), key)
		if err != nil {
			return nil, err
		}
		if !file {
			c := *x
			c.Rows = c.Rows[:min(len(c.Rows), 100)]
			return c, nil
		}
		if ext != "csv" && ext != "json" {
			return nil, store.ErrNotFound
		}
		w.Header().Set("Last-Modified", x.At.UTC().Format(http.TimeFormat))
		w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(int((5*time.Minute).Seconds())))
		writeRows(w, key, ext, x.Cols, x.Rows)
		return nil, nil
	})
}
