// Package importer brings external artefacts into the platform. Every source
// is parsed into a Bundle (the platform's neutral model), previewed, then
// committed in one go.
//
// Sources: BPMN 2.0 XML (any modeller), solution packs (.zip with
// manifest.json), forms (JSON), cases / master data (CSV, XLSX).
package importer

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/xuri/excelize/v2"
)

type ProcessItem struct {
	Key        string                  `json:"key"`
	Name       string                  `json:"name"`
	Category   string                  `json:"category,omitempty"`
	ParentKey  string                  `json:"parentKey,omitempty"`
	Prefix     string                  `json:"numberPrefix,omitempty"`
	FiscalYear int                     `json:"fiscalYear,omitempty"`
	Variant    string                  `json:"variant,omitempty"` // a further version of the type, for the rules of the app
	Rounds     *app.RoundPlan          `json:"rounds,omitempty"`
	Clock      *app.ClockPlan          `json:"clock,omitempty"`
	Number     *store.CaseNumberFormat `json:"number,omitempty"`
	BPMN       string                  `json:"-"`
	Bindings   []store.Binding         `json:"bindings,omitempty"`
	Model      *store.CaseModel        `json:"model,omitempty"`
}

type Bundle struct {
	Processes  []ProcessItem          `json:"processes"`
	Forms      []store.Form           `json:"forms"`
	Screens    []store.Screen         `json:"screens"`
	Lists      []app.ListFile         `json:"lists,omitempty"`
	Cases      []app.StartInput       `json:"cases"`
	Dashboards []store.Dashboard      `json:"dashboards,omitempty"`
	Reports    []store.ReportTemplate `json:"reports,omitempty"`
	App        *app.AppFile           `json:"app,omitempty"`
	Warnings   []string               `json:"warnings"`
}

// Options steer row imports (CSV/XLSX).
type Options struct {
	Kind       string // bpmn | pack | form | cases (auto-detected when empty)
	ProcessKey string // cases: target case type; bpmn: key to create/use
	Name       string
	FiscalYear int
}

// Parse auto-detects the source format and builds a Bundle.
func Parse(fileName string, data []byte, o Options) (*Bundle, error) {
	ext := strings.ToLower(path.Ext(fileName))
	kind := o.Kind
	if kind == "" {
		switch {
		case ext == ".bpmn" || (ext == ".xml" && bytes.Contains(data, []byte("definitions"))):
			kind = "bpmn"
		case ext == ".zip" || ext == ".cmpack":
			kind = "pack"
		case ext == ".json":
			kind = "form"
		case ext == ".csv" || ext == ".xlsx":
			kind = "cases"
		default:
			return nil, fmt.Errorf("cannot detect import type of %q", fileName)
		}
	}
	b := &Bundle{}
	switch kind {
	case "bpmn":
		p, warn, err := app.ValidateBPMN(string(data))
		if err != nil {
			return nil, err
		}
		key := firstNonEmpty(o.ProcessKey, strings.ToLower(p.ID))
		b.Processes = append(b.Processes, ProcessItem{Key: key, Name: firstNonEmpty(o.Name, p.Name, key), FiscalYear: o.FiscalYear, BPMN: string(data)})
		b.Warnings = warn
	case "pack":
		return parsePack(data)
	case "form":
		var f store.Form
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("form json: %w", err)
		}
		f.ID = ""
		b.Forms = append(b.Forms, f)
	case "cases":
		if o.ProcessKey == "" {
			return nil, fmt.Errorf("case import needs the target case type")
		}
		rows, err := readRows(ext, data)
		if err != nil {
			return nil, err
		}
		if len(rows) < 2 {
			return nil, fmt.Errorf("file has no data rows")
		}
		head := rows[0]
		for i, r := range rows[1:] {
			in := app.StartInput{ProcessKey: o.ProcessKey, FiscalYear: o.FiscalYear, Vars: map[string]any{}}
			for j, h := range head {
				if j >= len(r) {
					break
				}
				h = strings.TrimSpace(h)
				v := strings.TrimSpace(r[j])
				switch h {
				case "title":
					in.Title = v
				case "fiscalYear":
					if n, err := strconv.Atoi(v); err == nil {
						in.FiscalYear = n
					} else if v != "" {
						b.Warnings = append(b.Warnings, fmt.Sprintf("row %d: fiscalYear %q is not a number", i+2, v))
					}
				case "":
				default:
					in.Vars[h] = typed(v)
				}
			}
			b.Cases = append(b.Cases, in)
		}
	default:
		return nil, fmt.Errorf("unknown import kind %q", kind)
	}
	return b, nil
}

func typed(v string) any {
	if len(v) > 1 && v[0] == '0' && v[1] >= '0' && v[1] <= '9' { // a code, not a number: 01
		return v
	}
	if n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64); err == nil && v != "" {
		return n
	}
	switch strings.ToLower(v) {
	case "true":
		return true
	case "false":
		return false
	}
	if strings.HasPrefix(v, "[") || strings.HasPrefix(v, "{") {
		var x any
		if json.Unmarshal([]byte(v), &x) == nil {
			return x
		}
	}
	return v
}

// Rows reads the first sheet of a table: .csv or .xlsx.
func Rows(fileName string, data []byte) ([][]string, error) {
	ext := strings.ToLower(path.Ext(fileName))
	if ext != ".csv" && ext != ".xlsx" {
		return nil, fmt.Errorf("%w: choose a CSV or Excel file", app.ErrInvalid)
	}
	rows, err := readRows(ext, data)
	if err != nil {
		return nil, fmt.Errorf("%w: the file cannot be read: %v", app.ErrInvalid, err)
	}
	return rows, nil
}

// maxCells is the most a table may hold. A small file can name a cell in the
// last of 16,384 columns on every row.
const maxCells = 2_000_000

func sheetRows(f *excelize.File, sheet string) ([][]string, error) {
	rows, err := f.Rows(sheet)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]string
	cells, filled := 0, 0
	for rows.Next() {
		r, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		n := len(r)
		for n > 0 && r[n-1] == "" {
			n--
		}
		if cells += n + 1; cells > maxCells {
			return nil, fmt.Errorf("the table is too large")
		}
		out = append(out, slices.Clone(r[:n]))
		if n > 0 {
			filled = len(out)
		}
	}
	return out[:filled], rows.Error()
}

func readRows(ext string, data []byte) ([][]string, error) {
	if ext == ".xlsx" {
		f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 16 << 20})
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return sheetRows(f, f.GetSheetName(0))
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord = -1
	return r.ReadAll()
}

// Pack manifest (manifest.json at the zip root):
//
//	{ "processes": [ { "key":"purchase-request", "name":"...", "bpmn":"flows/purchase-request.bpmn",
//	                   "fiscalYear":2027, "bindings":"bindings/purchase-request.json" } ],
//	  "forms": ["forms/*.json"], "screens": ["screens/*.json"] }
type manifest struct {
	Processes []struct {
		ProcessItem
		BPMNFile    string `json:"bpmn"`
		BindingFile string `json:"bindings"`
		ModelFile   string `json:"model"`
	} `json:"processes"`
	Forms      []string `json:"forms"`
	Screens    []string `json:"screens"`
	Dashboards []string `json:"dashboards"`
	Lists      []string `json:"lists"`
	Reports    []string `json:"reports"`
	App        string   `json:"app"`
	Requires   []string `json:"requires"` // what the program has to know
}

// known is what a pack may require of this program.
var known = []string{"linked"}

func parsePack(data []byte) (*Bundle, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || f.UncompressedSize64 > 20<<20 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 20<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		files[path.Clean(f.Name)] = b
	}
	raw, ok := files["manifest.json"]
	if !ok {
		return nil, fmt.Errorf("pack: manifest.json missing")
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("pack manifest: %w", err)
	}
	for _, x := range m.Requires {
		if !slices.Contains(known, x) {
			return nil, fmt.Errorf("%w: this pack needs a newer version: %s", app.ErrInvalid, x)
		}
	}
	b := &Bundle{}
	glob := func(pat string) []string {
		var out []string
		for name := range files {
			if ok, _ := path.Match(pat, name); ok {
				out = append(out, name)
			}
		}
		return out
	}
	for _, p := range m.Processes {
		x, ok := files[path.Clean(p.BPMNFile)]
		if !ok {
			return nil, fmt.Errorf("pack: %s not found", p.BPMNFile)
		}
		if _, warn, err := app.ValidateBPMN(string(x)); err != nil {
			return nil, fmt.Errorf("pack %s: %w", p.BPMNFile, err)
		} else {
			b.Warnings = append(b.Warnings, warn...)
		}
		item := p.ProcessItem
		item.BPMN = string(x)
		if p.BindingFile != "" {
			if err := json.Unmarshal(files[path.Clean(p.BindingFile)], &item.Bindings); err != nil {
				return nil, fmt.Errorf("pack %s: %w", p.BindingFile, err)
			}
		}
		if p.ModelFile != "" {
			var m store.CaseModel
			if err := json.Unmarshal(files[path.Clean(p.ModelFile)], &m); err != nil {
				return nil, fmt.Errorf("pack %s: %w", p.ModelFile, err)
			}
			item.Model = &m
		}
		b.Processes = append(b.Processes, item)
	}
	for _, pat := range m.Lists {
		for _, name := range glob(pat) {
			var l app.ListFile
			if err := json.Unmarshal(files[name], &l); err != nil {
				return nil, fmt.Errorf("pack %s: %w", name, err)
			}
			b.Lists = append(b.Lists, l)
		}
	}
	for _, pat := range m.Forms {
		for _, name := range glob(pat) {
			var f store.Form
			if err := json.Unmarshal(files[name], &f); err != nil {
				return nil, fmt.Errorf("pack %s: %w", name, err)
			}
			b.Forms = append(b.Forms, f)
		}
	}
	for _, pat := range m.Screens {
		for _, name := range glob(pat) {
			var s store.Screen
			if err := json.Unmarshal(files[name], &s); err != nil {
				return nil, fmt.Errorf("pack %s: %w", name, err)
			}
			b.Screens = append(b.Screens, s)
		}
	}
	for _, pat := range m.Dashboards {
		for _, name := range glob(pat) {
			var d store.Dashboard
			if err := json.Unmarshal(files[name], &d); err != nil {
				return nil, fmt.Errorf("pack %s: %w", name, err)
			}
			if d.ID == "" { // its name, not an id
				d.ID = strings.TrimSuffix(path.Base(name), ".json")
			}
			b.Dashboards = append(b.Dashboards, d)
		}
	}
	for _, pat := range m.Reports {
		for _, name := range glob(pat) {
			var t store.ReportTemplate
			if err := json.Unmarshal(files[name], &t); err != nil {
				return nil, fmt.Errorf("pack %s: %w", name, err)
			}
			if t.ID == "" {
				t.ID = strings.TrimSuffix(path.Base(name), ".json")
			}
			b.Reports = append(b.Reports, t)
		}
	}
	if m.App != "" {
		var a app.AppFile
		raw, ok := files[path.Clean(m.App)]
		if !ok {
			return nil, fmt.Errorf("pack: %s not found", m.App)
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, fmt.Errorf("pack %s: %w", m.App, err)
		}
		b.App = &a
	}
	b.dropIDs()
	return b, nil
}

// dropIDs: a pack holds names. What is there keeps its id, what is new gets
// one where it is imported. Those of the lists go when they are imported.
func (b *Bundle) dropIDs() {
	for i := range b.Forms {
		b.Forms[i].ID = ""
	}
	screens := func(l []store.Screen) {
		for i := range l {
			l[i].ID = ""
		}
	}
	dashboards := func(l []store.Dashboard) {
		for i := range l {
			l[i].UID = ""
		}
	}
	reports := func(l []store.ReportTemplate) {
		for i := range l {
			l[i].UID = ""
		}
	}
	screens(b.Screens)
	dashboards(b.Dashboards)
	reports(b.Reports)
	if b.App == nil {
		return
	}
	c := &b.App.Content
	screens(c.Screens)
	dashboards(c.Dashboards)
	reports(c.Reports)
	for _, l := range [][]store.WorkView{c.Lists, c.Views} {
		for i := range l {
			l[i].UID = ""
		}
	}
}

// ids are those of what the bundle holds, by kind and name, as it is stored
// now: {"form":{"request":"…"}}.
func (b *Bundle) ids(ctx context.Context, st store.IDStore) (map[string]map[string]string, error) {
	held := map[string][]string{}
	for _, p := range b.Processes {
		held["process"] = append(held["process"], p.Key)
	}
	for i := range b.Forms {
		held["form"] = append(held["form"], b.Forms[i].Key)
	}
	for i := range b.Screens {
		held["screen"] = append(held["screen"], b.Screens[i].Key)
	}
	for i := range b.Dashboards {
		held["dashboard"] = append(held["dashboard"], b.Dashboards[i].ID)
	}
	for i := range b.Reports {
		held["report"] = append(held["report"], b.Reports[i].ID)
	}
	for i := range b.Lists {
		held["list"] = append(held["list"], b.Lists[i].Key)
	}
	if b.App != nil {
		held["app"] = []string{b.App.Key}
	}
	out := map[string]map[string]string{}
	for word, keys := range held {
		all, err := st.Idents(ctx, wordKinds[word])
		if err != nil {
			return nil, err
		}
		out[word] = map[string]string{}
		for _, k := range keys {
			if x := all[k]; x != "" {
				out[word][k] = x
			}
		}
	}
	return out, nil
}

// wordKinds are the kinds of the store by the words of answers.
var wordKinds = map[string]string{"process": store.KindProcess, "form": store.KindForm, "screen": store.KindScreen,
	"dashboard": store.KindDashboard, "report": store.KindReport, "list": store.KindList, "app": store.KindApp}

// Summary describes what a commit would create.
func (b *Bundle) Summary() map[string]any {
	keys, names := []string{}, []string{}
	for _, p := range b.Processes {
		keys, names = append(keys, p.Key), append(names, cmp.Or(p.Name, p.Key))
	}
	out := map[string]any{"processes": keys, "names": names, "forms": len(b.Forms), "screens": len(b.Screens), "cases": len(b.Cases), "dashboards": len(b.Dashboards), "reports": len(b.Reports)}
	if len(b.Lists) > 0 {
		out["lists"] = len(b.Lists)
	}
	if b.App != nil {
		out["app"] = b.App.Key
		if n := len(b.App.Calendars); n > 0 {
			out["calendars"] = n
		}
	}
	return out
}

// Commit writes the bundle: lists, forms and screens first (forms refer to
// lists, bindings to forms and screens), then case types with a new draft version each, then cases.
func Commit(ctx context.Context, s *app.Service, by app.Actor, b *Bundle, fileName string) (*store.ImportJob, error) {
	job := &store.ImportJob{ID: id.New(), Kind: "bundle", FileName: fileName, Status: "committed",
		Summary: b.Summary(), CreatedBy: by.ID, CreatedAt: s.Now()}
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if len(b.Lists) > 0 {
			notes, err := s.ImportLists(ctx, by, b.Lists)
			if err != nil {
				return err
			}
			job.Issues = append(job.Issues, notes...)
		}
		for _, f := range b.Forms {
			if _, err := s.PutForm(ctx, by, f); err != nil {
				return fmt.Errorf("form %s: %w", f.Key, err)
			}
		}
		for _, sc := range b.Screens {
			if _, err := s.ImportScreen(ctx, by, sc); err != nil {
				return fmt.Errorf("screen %s: %w", sc.Key, err)
			}
		}
		for i := range b.Dashboards {
			if err := s.ImportDashboard(ctx, by, &b.Dashboards[i]); err != nil {
				return fmt.Errorf("dashboard %s: %w", b.Dashboards[i].Name, err)
			}
		}
		for i := range b.Reports {
			if err := s.ImportReport(ctx, by, &b.Reports[i]); err != nil {
				return fmt.Errorf("report %s: %w", b.Reports[i].Name, err)
			}
		}
		byKey := map[string]string{}
		versions := []string{}
		for _, p := range b.Processes {
			if _, err := s.S.GetProcess(ctx, p.Key); err != nil {
				if _, err := s.CreateProcess(ctx, by, store.ProcessDef{Key: p.Key, Name: p.Name, Category: p.Category, ParentKey: p.ParentKey, NumberPrefix: p.Prefix, Number: p.Number}); err != nil {
					return fmt.Errorf("case type %s: %w", p.Key, err)
				}
			}
			if p.Rounds != nil {
				if err := s.ImportRounds(ctx, by, p.Key, *p.Rounds); err != nil {
					return fmt.Errorf("rounds of %s: %w", p.Key, err)
				}
			}
			if p.Clock != nil {
				if err := s.ImportClock(ctx, by, p.Key, *p.Clock); err != nil {
					return fmt.Errorf("rules of the clock of %s: %w", p.Key, err)
				}
			}
			v, _, err := s.CreateDraft(ctx, by, p.Key, p.BPMN, "imported from "+fileName, p.FiscalYear)
			if err != nil {
				return fmt.Errorf("case type %s: %w", p.Key, err)
			}
			if p.Model != nil {
				if _, err := s.PutModel(ctx, by, v.ID, p.Model); err != nil {
					return fmt.Errorf("case model %s: %w", p.Key, err)
				}
			}
			if len(p.Bindings) > 0 {
				if err := s.PutBindings(ctx, by, v.ID, p.Bindings); err != nil {
					return fmt.Errorf("bindings %s: %w", p.Key, err)
				}
			}
			versions = append(versions, v.ID)
			byKey[p.Key+p.Variant] = v.ID
		}
		if b.App != nil {
			if _, err := s.ImportAppDraft(ctx, by, b.App, byKey); err != nil {
				return fmt.Errorf("app %s: %w", b.App.Key, err)
			}
		}
		job.Summary["versions"] = versions
		created := 0
		for i, c := range b.Cases {
			c.Loaded = true
			if _, err := s.StartCase(ctx, by, c); err != nil {
				return fmt.Errorf("row %d: %w", i+2, err)
			}
			created++
		}
		job.Summary["casesCreated"] = created
		ids, err := b.ids(ctx, s.S)
		if err != nil {
			return err
		}
		job.Summary["ids"] = ids
		return nil
	})
	if err != nil {
		job.Status, job.Issues = "failed", []string{err.Error()}
	}
	_ = s.S.PutImport(ctx, job)
	return job, err
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
