package app

// Datasets: cases or the rows of one of their tables as a plain table for
// other systems (OData, CSV, JSON). They are part of an app, so they are
// published with it. A system reads with its own rights: only cases its roles
// see, and what is hidden or masked for them is so here.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	maxDatasets = 30
	maxDataCols = 60
	DataPage    = 5000 // rows in one OData answer
)

var datasetKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{1,39}$`)

// DataCol is a column as it goes out.
type DataCol struct {
	Field string `json:"field"`
	Name  string `json:"name"` // in the address and the headings
	Label string `json:"label"`
	Kind  string `json:"kind"`            // text | number | int | date | time | bool
	Money bool   `json:"money,omitempty"` // a number that is an amount
}

// DataRows is a dataset worked out for one reader. The first column is the id
// of the row.
type DataRows struct {
	Cols []DataCol `json:"cols"`
	Rows [][]any   `json:"rows"`
	Note string    `json:"note,omitempty"`
}

// baseCols are what every case has.
var baseCols = map[string]string{"number": "text", "title": "text", "stage": "text", "status": "text", "created": "time", "closed": "time", "fiscalYear": "int", "createdBy": "text", "organization": "text"}

func kindOf(typ string) string {
	switch typ {
	case "number", "money":
		return "number"
	case "date":
		return "date"
	case "boolean", "bool":
		return "bool"
	case "file", "list", "table", "signature":
		return ""
	}
	return "text"
}

// cleanDatasets checks what a dataset may be called and hold.
func cleanDatasets(ds []store.Dataset) error {
	if len(ds) > maxDatasets {
		return invalid("an app has at most %d data sets", maxDatasets)
	}
	seen := map[string]bool{}
	for i := range ds {
		d := &ds[i]
		d.Name = strings.TrimSpace(d.Name)
		if d.Name == "" {
			return invalid("a data set needs a name")
		}
		if !datasetKey.MatchString(d.Key) || seen[strings.ToLower(d.Key)] {
			return invalid("the address of the data set %q has 2 to 40 English letters, digits or _, begins with a letter and is used once", d.Name)
		}
		seen[strings.ToLower(d.Key)] = true
		if len(d.Columns) > maxDataCols {
			return invalid("a data set has at most %d columns", maxDataCols)
		}
		cols := map[string]bool{}
		for _, c := range d.Columns {
			_, base := baseCols[c.Field]
			_, inCase := strings.CutPrefix(c.Field, "data.")
			_, inRow := strings.CutPrefix(c.Field, "row.")
			if cols[c.Field] || !base && !inCase && !(inRow && d.Table != "") {
				return invalid("the column %q of the data set %q cannot be used", firstNonEmpty(c.Label, c.Field), d.Name)
			}
			cols[c.Field] = true
		}
		if o := d.Open; o != nil {
			if err := cleanOpen(d, cols); err != nil {
				return err
			}
		}
	}
	return nil
}

// caseDataFields are the fields of a case type over its versions; the newest
// words win.
func (s *Service) caseDataFields(ctx context.Context, process string) (map[string]store.DataField, error) {
	vs, err := s.S.ListVersions(ctx, process)
	if err != nil {
		return nil, err
	}
	out := map[string]store.DataField{}
	for _, v := range vs {
		if v.Status != store.Published && v.Status != store.Deprecated {
			continue
		}
		for _, f := range s.CaseFields(ctx, v) {
			old, had := out[f.Key]
			if !had {
				out[f.Key] = f
				continue
			}
			for _, c := range f.Columns {
				if !slices.ContainsFunc(old.Columns, func(x store.DataField) bool { return x.Key == c.Key }) {
					old.Columns = append(old.Columns, c)
				}
			}
			out[f.Key] = old
		}
	}
	return out, nil
}

// identifier makes a heading a name OData can carry: letters of any language,
// digits and _.
func identifier(label string, used map[string]bool) string {
	n := strings.Trim(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || r == '_' {
			return r
		}
		return '_'
	}, strings.TrimSpace(label)), "_")
	for strings.Contains(n, "__") {
		n = strings.ReplaceAll(n, "__", "_")
	}
	if r := []rune(n); len(r) == 0 || !unicode.IsLetter(r[0]) {
		n = "c_" + n
	} else if len(r) > 100 {
		n = string(r[:100])
	}
	at := n
	for i := 2; used[at]; i++ {
		at = n + "_" + strconv.Itoa(i)
	}
	used[at] = true
	return at
}

// datasetCols are the columns of a dataset with their kinds; one whose field
// is gone stays, empty, so that a report made with it still opens.
func (s *Service) datasetCols(ctx context.Context, d *store.Dataset) ([]DataCol, map[string]store.DataField, error) {
	fields, err := s.caseDataFields(ctx, d.Process)
	if err != nil {
		return nil, nil, err
	}
	of := map[string]store.DataField{}
	used := map[string]bool{"id": true}
	out := []DataCol{{Field: "id", Name: "id", Label: "id", Kind: "text"}}
	for _, c := range d.Columns {
		x := DataCol{Field: c.Field, Label: firstNonEmpty(strings.TrimSpace(c.Label), c.Field), Kind: firstNonEmpty(baseCols[c.Field], "text")}
		if k, ok := strings.CutPrefix(c.Field, "data."); ok {
			of[c.Field] = fields[k]
		} else if k, ok := strings.CutPrefix(c.Field, "row."); ok {
			if i := slices.IndexFunc(fields[d.Table].Columns, func(f store.DataField) bool { return f.Key == k }); i >= 0 {
				of[c.Field] = fields[d.Table].Columns[i]
			}
		}
		if f, ok := of[c.Field]; ok && f.Key != "" {
			x.Money = f.Type == "money"
			if x.Kind = kindOf(f.Type); x.Kind == "" {
				return nil, nil, invalid("the column %q of the data set %q cannot be used", x.Label, d.Name)
			}
		}
		x.Name = identifier(x.Label, used)
		out = append(out, x)
	}
	return out, of, nil
}

// dataValue brings a value of a case into the kind of its column. What does
// not fit, such as a masked number, is left out. path is where the field stands
// in the data of its case type.
func dataValue(kind string, f store.DataField, names dashNames, process, path string, v any) any {
	switch kind {
	case "number":
		if n, ok := num(v); ok {
			return n
		}
		return nil
	case "date":
		if t, ok := dateOf(v); ok {
			return t.In(time.Local).Format(time.DateOnly)
		}
		return nil
	case "bool":
		if b, ok := v.(bool); ok {
			return b
		}
		return nil
	}
	var word func(any) string
	word = func(v any) string {
		switch x := v.(type) {
		case nil:
			return ""
		case []any:
			var ws []string
			for _, e := range x {
				if w := word(e); w != "" {
					ws = append(ws, w)
				}
			}
			return strings.Join(ws, ", ")
		case map[string]any:
			return firstNonEmpty(fmt.Sprint(cmpAny(x["label"], x["name"], x["value"], "")), "")
		}
		k := groupKey(v)
		if k == "—" {
			return ""
		}
		if f.Type == "org" && names["org:"+k] != "" {
			return names["org:"+k]
		}
		for _, o := range f.Options {
			if o.Value == k {
				return firstNonEmpty(o.Label, k)
			}
		}
		if f.From != nil {
			return names.label(process, path, k)
		}
		return k
	}
	if w := word(v); w != "" {
		return w
	}
	return nil
}

func cmpAny(vs ...any) any {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return nil
}

// runDataset works a dataset out for somebody, newest case first. With a
// right, cases it is taken away for are left out.
func (s *Service) runDataset(ctx context.Context, by Actor, d *store.Dataset, right string) (*DataRows, error) {
	cols, of, err := s.datasetCols(ctx, d)
	if err != nil {
		return nil, err
	}
	names := s.listNames(ctx, s.processNames(ctx))
	cs, note, err := s.loadCases(ctx, by, store.Widget{Where: d.Where}, s.pageFilter(ctx, store.Widget{Where: d.Where}, DashFilter{}, names), d.Process, []string{"any"}, s.Now())
	if err != nil {
		return nil, err
	}
	out := &DataRows{Cols: cols, Rows: [][]any{}, Note: note}
	who, left := map[string]string{}, 0
	for _, c := range cs {
		if right != "" && !s.Access(ctx, by, c.c).May(right) {
			left++
			continue
		}
		one := func(id string, row map[string]any) {
			r := make([]any, len(cols))
			r[0] = id
			for i, col := range cols[1:] {
				var v any
				if k, ok := strings.CutPrefix(col.Field, "row."); ok {
					v = dataValue(col.Kind, of[col.Field], names, d.Process, "data."+d.Table+"."+k, row[k])
				} else if strings.HasPrefix(col.Field, "data.") {
					v = dataValue(col.Kind, of[col.Field], names, d.Process, col.Field, c.get(col.Field))
				} else {
					v = s.baseValue(ctx, c.c, col.Field, names, who)
				}
				r[i+1] = v
			}
			out.Rows = append(out.Rows, r)
		}
		if d.Table == "" {
			one(c.c.ID, nil)
			continue
		}
		rows, _ := c.get("data." + d.Table).([]any)
		for i, x := range rows {
			if m, ok := x.(map[string]any); ok {
				one(c.c.ID+"-"+strconv.Itoa(i+1), m)
			}
		}
		if len(out.Rows) > MaxDashboardCases {
			out.Rows, out.Note = out.Rows[:MaxDashboardCases], fmt.Sprintf("only the newest %d rows", MaxDashboardCases)
			break
		}
	}
	out.Note, err = leftOut(out.Note, left, len(out.Rows), right)
	return out, err
}

func (s *Service) baseValue(ctx context.Context, c *store.Case, field string, names dashNames, who map[string]string) any {
	word := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	switch field {
	case "number":
		return word(c.Number)
	case "title":
		return word(c.Title)
	case "stage":
		return word(names.label(c.ProcessKey, "stage", c.Stage))
	case "status":
		return word(reportThai[c.Status])
	case "created":
		return c.CreatedAt.UTC().Format(time.RFC3339)
	case "closed":
		if c.IsClosed() {
			return c.UpdatedAt.UTC().Format(time.RFC3339)
		}
	case "fiscalYear":
		if c.FiscalYear > 0 {
			return float64(c.FiscalYear)
		}
	case "createdBy":
		if _, ok := who[c.CreatedBy]; !ok {
			who[c.CreatedBy] = s.nameOf(ctx, c.CreatedBy)
		}
		return word(who[c.CreatedBy])
	case "organization":
		return word(firstNonEmpty(names["org:"+c.Organization], c.Organization))
	}
	return nil
}

// ---- reading by another system

func mayReadDataset(by Actor, app string, d *store.Dataset) bool {
	return by.External() && (len(d.Roles) == 0 || slices.ContainsFunc(d.Roles, func(r string) bool { return by.Has(appRolePrefix + app + ":" + r) }))
}

// Datasets lists those the system may read in the app it belongs to.
func (s *Service) Datasets(ctx context.Context, by Actor) ([]store.Dataset, error) {
	la := s.liveApps(ctx)[engine.AppOf(ctx)]
	if !by.External() || la == nil {
		return nil, ErrForbidden
	}
	out := []store.Dataset{}
	for _, d := range la.content.Datasets {
		if mayReadDataset(by, la.app.Key, &d) {
			out = append(out, d)
		}
	}
	return out, nil
}

// DatasetCols are the columns of a dataset the system may read.
func (s *Service) DatasetCols(ctx context.Context, d *store.Dataset) ([]DataCol, error) {
	c, _, err := s.datasetCols(ctx, d)
	return c, err
}

// ReadDataset gives a system the rows of a dataset. That it read is written
// down once an hour for each way of reading.
func (s *Service) ReadDataset(ctx context.Context, by Actor, key, how string) (*store.Dataset, *DataRows, error) {
	ds, err := s.Datasets(ctx, by)
	if err != nil {
		return nil, nil, err
	}
	i := slices.IndexFunc(ds, func(d store.Dataset) bool { return d.Key == key })
	if i < 0 {
		return nil, nil, store.ErrNotFound
	}
	rows, err := s.runDataset(ctx, by, &ds[i], RightExport)
	if err != nil {
		return nil, nil, err
	}
	in := engine.AppOf(ctx)
	if ok, undo := s.seen.first(strings.Join([]string{s.tenantOf(ctx), "dataset", by.ID, key, how}, "|"), s.Now(), time.Hour); ok {
		if err := s.audit(ctx, by, "dataset.read", "dataset", in+"/"+key, map[string]any{"name": ds[i].Name, "how": how, "rows": len(rows.Rows)}); err != nil {
			undo()
			return nil, nil, err
		}
	}
	return &ds[i], rows, nil
}

// ---- for who builds the app

func (s *Service) dataApp(ctx context.Context, by Actor, app string) (*store.App, error) {
	a, err := s.S.GetApp(ctx, app)
	if err != nil {
		return nil, err
	}
	if !s.mayDesign(by, a) && !s.mayDecide(by, a) {
		return nil, ErrForbidden
	}
	return a, nil
}

// DataChoice is what a builder may choose for one case type.
type DataChoice struct {
	Fields []DataName `json:"fields"`
	Tables []DataName `json:"tables"`
}

type DataName struct {
	Key     string     `json:"key"`
	Label   string     `json:"label"`
	Columns []DataName `json:"columns,omitempty"`
}

func (s *Service) DatasetChoice(ctx context.Context, by Actor, app, process string) (*DataChoice, error) {
	a, err := s.dataApp(ctx, by, app)
	if err != nil {
		return nil, err
	}
	if partOf(&a.Draft, process) == nil {
		return nil, store.ErrNotFound
	}
	fields, err := s.caseDataFields(ctx, process)
	if err != nil {
		return nil, err
	}
	name := func(f store.DataField) DataName { return DataName{Key: f.Key, Label: firstNonEmpty(f.Label, f.Key)} }
	out := &DataChoice{Fields: []DataName{}, Tables: []DataName{}}
	for _, f := range fields {
		if kindOf(f.Type) != "" {
			out.Fields = append(out.Fields, name(f))
		} else if len(f.Columns) > 0 {
			t := name(f)
			for _, c := range f.Columns {
				if kindOf(c.Type) != "" {
					t.Columns = append(t.Columns, name(c))
				}
			}
			out.Tables = append(out.Tables, t)
		}
	}
	for _, l := range [][]DataName{out.Fields, out.Tables} {
		slices.SortFunc(l, func(a, b DataName) int { return strings.Compare(a.Label, b.Label) })
	}
	return out, nil
}

// PreviewDataset shows the first rows of a dataset that may not be stored
// yet, with the rights of the person who looks.
func (s *Service) PreviewDataset(ctx context.Context, by Actor, app string, d store.Dataset) (*DataRows, int, error) {
	if _, err := s.dataApp(ctx, by, app); err != nil {
		return nil, 0, err
	}
	d.Key, d.Name, d.Open = "preview", firstNonEmpty(d.Name, "preview"), nil
	if err := cleanDatasets([]store.Dataset{d}); err != nil {
		return nil, 0, err
	}
	if !s.TypeAccess(ctx, by, d.Process).Can("view") && !superuser(by) {
		return nil, 0, ErrForbidden
	}
	r, err := s.runDataset(engine.WithApp(ctx, app), by, &d, "")
	if err != nil {
		return nil, 0, err
	}
	n := len(r.Rows)
	r.Rows = r.Rows[:min(n, 20)]
	return r, n, nil
}

type DatasetRead struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	How  string    `json:"how"`
	Rows any       `json:"rows"`
}

// DatasetReads lists who read a dataset lately.
func (s *Service) DatasetReads(ctx context.Context, by Actor, app, key string) ([]DatasetRead, error) {
	if _, err := s.dataApp(ctx, by, app); err != nil {
		return nil, err
	}
	as, err := s.S.ListAudit(ctx, app+"/"+key, 50)
	if err != nil {
		return nil, err
	}
	out := []DatasetRead{}
	for _, a := range as {
		if how, _ := a.Data["how"].(string); a.Entity == "dataset" && a.Action == "dataset.read" {
			out = append(out, DatasetRead{At: a.At, Who: s.nameOf(ctx, a.Actor), How: how, Rows: a.Data["rows"]})
		}
	}
	return out, nil
}

var errNoDataset = errors.New("no dataset")

// datasetProblem says why a dataset of an app cannot be read.
func (s *Service) datasetProblem(ctx context.Context, c *store.AppContent, d *store.Dataset) error {
	if partOf(c, d.Process) == nil || len(d.Columns) == 0 {
		return errNoDataset
	}
	fields, err := s.caseDataFields(ctx, d.Process)
	if err != nil {
		return err
	}
	if d.Table != "" && len(fields[d.Table].Columns) == 0 {
		return errNoDataset
	}
	_, _, err = s.datasetCols(ctx, d)
	return err
}
