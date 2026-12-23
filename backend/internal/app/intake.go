package app

// Import with mapping. A file has its own headings; the person says which
// column fills which field, how it is read (numbers, Buddhist years, names in
// place of codes) and what stands in when it is empty. Every row is checked
// before anything is saved; the rows that are refused come back as a file.
//
// What can be imported is a target: organisations, users, the cases of a type.
// Another area adds its own with importKinds[...] = func, in an init.

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

const (
	maxImportRows  = 5000
	keepRefusedFor = 30 * 24 * time.Hour // the rows hold personal data
)

// ImportField is something a target takes.
type ImportField struct {
	Key      string         `json:"key"`
	Label    string         `json:"label"`
	Th       string         `json:"th,omitempty"` // the heading in Thai files, when Label is of the platform
	Type     string         `json:"type"`         // text | number | date | bool | choice | choices
	Options  []store.Option `json:"options,omitempty"`
	Required bool           `json:"required,omitempty"` // of a new entry
	Names    []string       `json:"-"`                  // other headings people use

	// Of a field fed from a list: the code for every code and name of it, in
	// small letters; "" when two entries have the name. Options are for the
	// page, and empty when the list is long.
	words map[string]string
	other bool // what is not in the list may be written
}

// ImportRow is a row of the file on its way in.
type ImportRow struct {
	Line     int            `json:"line"` // in the file; the headings are line 1
	Values   map[string]any `json:"values"`
	Does     string         `json:"does"` // add | update | same | skip | refused
	Name     string         `json:"name,omitempty"`
	Problems []string       `json:"problems,omitempty"`

	cells []string
	Ref   any `json:"-"` // what the target keeps between the check and saving
}

func (r *ImportRow) Refuse(format string, a ...any) {
	r.Problems = append(r.Problems, fmt.Sprintf(format, a...))
}

func (r *ImportRow) refuseErr(err error) {
	r.Refuse("%s", strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
}

// Text is a value as text; empty when the row has none.
func (r *ImportRow) Text(key string) string {
	if s, ok := r.Values[key].(string); ok {
		return s
	}
	return ""
}

// Has says that the file fills a field of this row.
func (r *ImportRow) Has(key string) bool { _, ok := r.Values[key]; return ok }

// ImportTarget is what rows become.
type ImportTarget struct {
	Key    string        `json:"key"`
	Name   string        `json:"name"`
	Fields []ImportField `json:"fields"`
	Keys   []string      `json:"keys"` // fields that recognise an entry; the first is suggested
	// Always: entries are always recognised (a second one with the same code
	// cannot exist), so rows cannot simply be added.
	Always bool `json:"always,omitempty"`
	// Invites: the page offers to send new people a link.
	Invites bool `json:"invites,omitempty"`
	// Sends: the first step of new cases can be sent with them.
	Sends bool  `json:"sends,omitempty"`
	Years []int `json:"years,omitempty"` // fiscal years new cases can be of
	Max   int   `json:"max,omitempty"`   // rows at a time, when fewer than usual

	// Check says what each row does (add, update or same) and refuses what
	// cannot be saved. Rows already refused are left alone.
	Check func(ctx context.Context, by Actor, j *ImportJob, rows []*ImportRow) error `json:"-"`
	// Save writes the rows that add or update; a row it cannot save it refuses.
	Save func(ctx context.Context, by Actor, j *ImportJob, rows []*ImportRow) error `json:"-"`
	// Export gives every entry in the order of Fields; nil = none.
	Export func(ctx context.Context) ([][]any, error) `json:"-"`
}

func (t *ImportTarget) field(key string) *ImportField {
	if i := slices.IndexFunc(t.Fields, func(f ImportField) bool { return f.Key == key }); i >= 0 {
		return &t.Fields[i]
	}
	return nil
}

// importKinds opens a target by its key: "orgs", "users", "cases:<case type>".
// It checks that the person may import there.
var importKinds = map[string]func(s *Service, ctx context.Context, by Actor, ref string) (*ImportTarget, error){}

func (s *Service) ImportTarget(ctx context.Context, by Actor, key string) (*ImportTarget, error) {
	kind, ref, _ := strings.Cut(key, ":")
	open := importKinds[kind]
	if open == nil {
		return nil, store.ErrNotFound
	}
	t, err := open(s, ctx, by, ref)
	if err != nil {
		return nil, err
	}
	t.Key = key
	return t, nil
}

// ImportColumn says how one field is filled.
type ImportColumn struct {
	Field   string            `json:"field"`
	From    string            `json:"from,omitempty"`    // heading in the file; empty = only the default
	Do      []string          `json:"do,omitempty"`      // trim | number | buddhist | code
	Default string            `json:"default,omitempty"` // of a new entry, when the cell is empty
	Words   map[string]string `json:"words,omitempty"`   // a word of the file and what it stands for
}

var importDoes = []string{"trim", "number", "buddhist", "code"}

// ImportJob is a mapping, kept when it has a name.
type ImportJob struct {
	ID      string         `json:"id,omitempty"`
	Name    string         `json:"name,omitempty"`
	Target  string         `json:"target"`
	Columns []ImportColumn `json:"columns"`
	Key     string         `json:"key,omitempty"`    // the field that recognises an entry; empty = every row is new
	Mode    string         `json:"mode,omitempty"`   // "" = add and update | add | update
	Year    int            `json:"year,omitempty"`   // fiscal year of new cases
	Invite  bool           `json:"invite,omitempty"` // new people get a link to choose a password
	Send    bool           `json:"send,omitempty"`   // send the first step of new cases too
	SavedBy string         `json:"savedBy,omitempty"`
	SavedAt time.Time      `json:"savedAt,omitzero"`
}

// ImportFile is what the reader found in a file.
type ImportFile struct {
	Columns []string       `json:"columns"`
	Sample  [][]string     `json:"sample"`
	Rows    int            `json:"rows"`
	Suggest []ImportColumn `json:"suggest"`
	Key     string         `json:"key"`
}

// ImportCheck is what an import would do.
type ImportCheck struct {
	Rows    int                 `json:"rows"`
	Counts  map[string]int      `json:"counts"`
	List    []*ImportRow        `json:"list"`              // refused first, at most 200
	Unknown map[string][]string `json:"unknown,omitempty"` // words that are no choice of a field
}

// ImportRun is what an import did.
type ImportRun struct {
	ID      string         `json:"id"`
	Target  string         `json:"target"`
	Name    string         `json:"name"` // of the target
	Job     string         `json:"job,omitempty"`
	File    string         `json:"file"`
	By      string         `json:"by"`
	At      time.Time      `json:"at"`
	Counts  map[string]int `json:"counts"`
	Refused bool           `json:"refused,omitempty"` // the refused rows can still be fetched
	Check   *ImportCheck   `json:"check,omitempty"`   // only in the answer to the run
}

type refusedRows struct {
	Head []string   `json:"head"`
	Rows [][]string `json:"rows"` // the last cell says why
}

// ---- reading

// headAndRows gives the headings, each with a name of its own, and the rows
// that hold something with their line in the file.
func headAndRows(table [][]string) (head []string, rows []*ImportRow, err error) {
	blank := func(r []string) bool {
		return !slices.ContainsFunc(r, func(c string) bool { return strings.TrimSpace(c) != "" })
	}
	top := slices.IndexFunc(table, func(r []string) bool { return !blank(r) })
	if top < 0 {
		return nil, nil, invalid("the file is empty")
	}
	wide := 0
	for _, r := range table[top:] {
		wide = max(wide, len(r))
	}
	if wide > 500 {
		return nil, nil, invalid("the file has more than 500 columns")
	}
	seen := map[string]int{}
	for i := range wide {
		h := ""
		if i < len(table[top]) {
			h = strings.Join(strings.Fields(strings.TrimPrefix(table[top][i], "\ufeff")), " ")
		}
		if h == "" {
			h = "#" + strconv.Itoa(i+1)
		}
		if seen[h]++; seen[h] > 1 {
			h += " (" + strconv.Itoa(seen[h]) + ")"
		}
		head = append(head, h)
	}
	for i, r := range table[top+1:] {
		if blank(r) {
			continue
		}
		r = append(slices.Clone(r), make([]string, wide-len(r))...)
		rows = append(rows, &ImportRow{Line: top + i + 2, cells: r, Values: map[string]any{}})
	}
	if len(rows) == 0 {
		return nil, nil, invalid("there are no rows under the headings")
	}
	if len(rows) > maxImportRows {
		return nil, nil, invalid("the file has %d rows; import at most %d at a time", len(rows), maxImportRows)
	}
	return head, rows, nil
}

// plainHead is a heading without case, spaces and signs.
func plainHead(h string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, h)
}

// ReadImport reads a file for a target and suggests which column is which.
func (s *Service) ReadImport(ctx context.Context, by Actor, target string, table [][]string) (*ImportFile, error) {
	t, err := s.ImportTarget(ctx, by, target)
	if err != nil {
		return nil, err
	}
	head, rows, err := headAndRows(table)
	if err != nil {
		return nil, err
	}
	out := &ImportFile{Columns: head, Rows: len(rows), Suggest: []ImportColumn{}}
	for _, r := range rows[:min(5, len(rows))] {
		out.Sample = append(out.Sample, r.cells)
	}
	used := map[int]bool{}
	pick := func(f ImportField, same func(h, n string) bool) int {
		for _, n := range append([]string{f.Label, f.Th, f.Key}, f.Names...) {
			if n = plainHead(n); n == "" {
				continue
			}
			for i, h := range head {
				if !used[i] && same(plainHead(h), n) {
					return i
				}
			}
		}
		return -1
	}
	found := map[string]int{}
	for _, same := range []func(h, n string) bool{
		func(h, n string) bool { return h == n },
		func(h, n string) bool {
			return len([]rune(n)) >= 4 && len([]rune(h)) >= 4 && (strings.Contains(h, n) || strings.Contains(n, h))
		},
	} {
		for _, f := range t.Fields {
			if _, ok := found[f.Key]; ok {
				continue
			}
			if i := pick(f, same); i >= 0 {
				used[i], found[f.Key] = true, i
			}
		}
	}
	for _, f := range t.Fields {
		c := ImportColumn{Field: f.Key, Do: []string{"trim"}}
		if i, ok := found[f.Key]; ok {
			c.From = head[i]
			c.Do = append(c.Do, suggestDoes(f, rows, i)...)
		}
		out.Suggest = append(out.Suggest, c)
	}
	for _, k := range t.Keys {
		if _, ok := found[k]; ok {
			out.Key = k
			break
		}
	}
	return out, nil
}

// suggestDoes looks at the first cells of a column to say how to read it.
func suggestDoes(f ImportField, rows []*ImportRow, col int) (out []string) {
	switch f.Type {
	case "number":
		out = append(out, "number")
	case "choice", "choices":
		return append(out, "code")
	case "date":
	default:
		return nil
	}
	for _, r := range rows[:min(200, len(rows))] {
		v := strings.TrimSpace(r.cells[col])
		if f.Type == "date" {
			if y, _, _, ok := readDate(v); ok && y >= 2400 {
				return append(out, "buddhist")
			}
		} else if n, err := strconv.Atoi(arabic(v)); err != nil || n < 2500 || n > 2700 {
			return out // years only
		}
	}
	if f.Type == "number" {
		out = append(out, "buddhist")
	}
	return out
}

// arabic writes Thai digits as 0-9.
func arabic(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '๐' && r <= '๙' {
			return '0' + r - '๐'
		}
		return r
	}, s)
}

var monthNames = func() map[string]time.Month {
	m := map[string]time.Month{}
	short := []string{"มค", "กพ", "มีค", "เมย", "พค", "มิย", "กค", "สค", "กย", "ตค", "พย", "ธค"}
	for i := range 12 {
		mo := time.Month(i + 1)
		m[short[i]], m[thaiMonths[i]] = mo, mo
		m[strings.ToLower(mo.String())], m[strings.ToLower(mo.String()[:3])] = mo, mo
	}
	return m
}()

// readDate reads 2027-01-31, 31/1/2570, 31 ม.ค. 2570 and 31 January 2027. The
// year stays as it is written.
func readDate(s string) (y, m, d int, ok bool) {
	s = arabic(strings.TrimSpace(s))
	if len(s) > 10 && s[4] == '-' { // with a time
		s = s[:10]
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '-' || r == ' ' || r == ',' })
	if len(parts) == 4 && strings.Contains(parts[3], ":") { // 31/1/2570 09:30
		parts = parts[:3]
	}
	if len(parts) != 3 {
		return
	}
	if len(parts[0]) == 4 {
		parts[0], parts[2] = parts[2], parts[0]
	}
	if len(parts[2]) != 4 {
		return // a year of two digits can be any century, or Buddhist
	}
	d, err1 := strconv.Atoi(parts[0])
	y, err2 := strconv.Atoi(parts[2])
	mo, named := monthNames[strings.ToLower(strings.ReplaceAll(parts[1], ".", ""))]
	if m = int(mo); !named {
		m, _ = strconv.Atoi(parts[1])
	}
	common := y
	if y >= 2400 { // whether there is a 29th of February is known from the common year
		common = y - 543
	}
	t := time.Date(common, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return y, m, d, err1 == nil && err2 == nil && m >= 1 && m <= 12 && t.Day() == d
}

var yesNoCells = map[string]bool{"yes": true, "y": true, "true": true, "1": true, "x": true, "✓": true, "ใช่": true, "active": true, "ใช้งาน": true, "เปิด": true,
	"no": false, "n": false, "false": false, "0": false, "ไม่ใช่": false, "ไม่": false, "inactive": false, "ไม่ใช้งาน": false, "ปิด": false}

// read turns a cell into a value of the field; why says what is wrong, word is
// a choice nobody knows.
func (c ImportColumn) read(f *ImportField, cell string) (v any, why, word string) {
	if slices.Contains(c.Do, "trim") {
		cell = strings.TrimSpace(strings.ReplaceAll(cell, "\u00a0", " "))
	}
	if x, ok := c.Words[cell]; ok {
		cell = x
	}
	if cell == "" {
		return nil, "", ""
	}
	buddhist := slices.Contains(c.Do, "buddhist")
	switch f.Type {
	case "number":
		x := cell
		if slices.Contains(c.Do, "number") {
			x = strings.NewReplacer(",", "", " ", "", "฿", "", "บาท", "").Replace(arabic(x))
		}
		n, err := strconv.ParseFloat(x, 64)
		if err != nil || n != n || n > 1e300 || n < -1e300 {
			return nil, "must be a number", ""
		}
		if buddhist && n >= 2400 && n < 3000 {
			n -= 543
		}
		return n, "", ""
	case "date":
		iso, why := importDay(cell, buddhist)
		if why != "" {
			return nil, why, ""
		}
		return iso, "", ""
	case "bool":
		b, ok := yesNoCells[strings.ToLower(strings.TrimSpace(cell))]
		if !ok {
			return nil, "must be yes or no", ""
		}
		return b, "", ""
	case "choice":
		if v, ok := c.choice(f, cell); ok {
			return v, "", ""
		}
		return nil, "is not one of the choices", cell
	case "choices":
		out := []string{}
		for _, x := range strings.FieldsFunc(cell, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
			if x = strings.TrimSpace(x); x == "" {
				continue
			}
			if w, ok := c.Words[x]; ok {
				if x = w; x == "" {
					continue
				}
			}
			v, ok := c.choice(f, x)
			if !ok {
				return nil, "is not one of the choices", x
			}
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		return out, "", ""
	}
	return cell, "", ""
}

func (c ImportColumn) choice(f *ImportField, x string) (string, bool) {
	if f.words != nil {
		code, known := f.words[x]
		if !known {
			code, known = f.words[strings.ToLower(x)]
		}
		if known && code != "" && (code == x || slices.Contains(c.Do, "code")) {
			return code, true
		}
		return x, f.other && !known
	}
	for _, o := range f.Options {
		if o.Value == x {
			return x, true
		}
	}
	if slices.Contains(c.Do, "code") {
		for _, o := range f.Options {
			if strings.EqualFold(strings.TrimSpace(o.Label), x) || strings.EqualFold(o.Value, x) {
				return o.Value, true
			}
		}
	}
	return "", false
}

func importDay(cell string, buddhist bool) (iso, why string) {
	y, m, d, ok := readDate(cell)
	switch {
	case !ok:
		return "", "is not a date with a year of four digits"
	case y >= 2400 && !buddhist:
		return "", "the year is Buddhist, choose to convert it"
	case y >= 2400:
		y -= 543
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d), ""
}

// ---- checking

// layImport reads the rows of a file as a job says and lets the target check
// them. Nothing is saved.
func (s *Service) layImport(ctx context.Context, by Actor, j *ImportJob, table [][]string) (*ImportTarget, []string, []*ImportRow, map[string][]string, error) {
	t, err := s.ImportTarget(ctx, by, j.Target)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if err := t.checkJob(j); err != nil {
		return nil, nil, nil, nil, err
	}
	head, rows, err := headAndRows(table)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if t.Max > 0 && len(rows) > t.Max {
		return nil, nil, nil, nil, invalid("the file has %d rows; import at most %d at a time", len(rows), t.Max)
	}
	at := make([]int, len(j.Columns))
	for i, c := range j.Columns {
		if at[i] = slices.Index(head, c.From); c.From != "" && at[i] < 0 {
			return nil, nil, nil, nil, invalid("the file has no column %q", c.From)
		}
	}
	unknown := map[string][]string{}
	for _, r := range rows {
		for i, c := range j.Columns {
			if at[i] < 0 {
				continue
			}
			f := t.field(c.Field)
			v, why, word := c.read(f, r.cells[at[i]])
			if why != "" {
				r.Refuse("%s: %s: %s", f.Label, why, cut(firstNonEmpty(word, r.cells[at[i]]), 80))
			} else if v != nil {
				r.Values[c.Field] = v
			}
			if word != "" && len(unknown[c.Field]) < 100 && !slices.Contains(unknown[c.Field], word) {
				unknown[c.Field] = append(unknown[c.Field], word)
			}
		}
	}
	if j.Key != "" {
		first := map[string]int{}
		for _, r := range rows {
			v := r.Values[j.Key]
			if v == nil {
				if len(r.Problems) == 0 {
					r.Refuse("%s: %s", t.field(j.Key).Label, "is empty")
				}
				continue
			}
			k := strings.ToUpper(fmt.Sprint(v))
			if first[k] > 0 {
				r.Refuse("%s: %s: %d", t.field(j.Key).Label, "the same as in line", first[k])
				continue
			}
			first[k] = r.Line
		}
	}
	if err := t.Check(ctx, by, j, rows); err != nil {
		return nil, nil, nil, nil, err
	}
	for _, r := range rows {
		if r.Does == "add" {
			for _, f := range t.Fields {
				if f.Required && !r.Has(f.Key) && len(r.Problems) == 0 {
					r.Refuse("%s: %s", f.Label, "is empty")
				}
			}
		}
		switch {
		case len(r.Problems) > 0:
			r.Does = "refused"
		case r.Does == "add" && j.Mode == "update", r.Does == "update" && j.Mode == "add":
			r.Does = "skip"
		}
	}
	return t, head, rows, unknown, nil
}

// fillDefaults gives a new entry what the file leaves empty. A target calls it
// once it knows that the row adds one.
func (j *ImportJob) fillDefaults(t *ImportTarget, r *ImportRow) {
	for _, c := range j.Columns {
		if c.Default == "" || r.Has(c.Field) {
			continue
		}
		f := t.field(c.Field)
		if v, why, _ := (ImportColumn{Do: importDoes}).read(f, c.Default); why != "" {
			r.Refuse("%s: %s: %s", f.Label, why, c.Default)
		} else {
			r.Values[c.Field] = v
		}
	}
}

func (t *ImportTarget) checkJob(j *ImportJob) error {
	seen, any := map[string]bool{}, false
	for _, c := range j.Columns {
		if t.field(c.Field) == nil || seen[c.Field] {
			return invalid("unknown field %q", c.Field)
		}
		seen[c.Field] = true
		any = any || c.From != ""
		for _, d := range c.Do {
			if !slices.Contains(importDoes, d) {
				return invalid("unknown conversion %q", d)
			}
		}
	}
	if !any {
		return invalid("choose at least one column of the file")
	}
	if !slices.Contains([]string{"", "add", "update"}, j.Mode) {
		return invalid("unknown way to import %q", j.Mode)
	}
	if j.Key == "" && (t.Always || j.Mode == "update") {
		return invalid("choose what recognises an entry")
	}
	if j.Key != "" && (!slices.Contains(t.Keys, j.Key) || !slices.ContainsFunc(j.Columns, func(c ImportColumn) bool { return c.Field == j.Key && c.From != "" })) {
		return invalid("the field that recognises an entry needs a column of the file")
	}
	return nil
}

func countRows(rows []*ImportRow) map[string]int {
	n := map[string]int{"add": 0, "update": 0, "same": 0, "skip": 0, "refused": 0}
	for _, r := range rows {
		n[r.Does]++
	}
	return n
}

func showRows(rows []*ImportRow, unknown map[string][]string) *ImportCheck {
	list := slices.Clone(rows)
	slices.SortStableFunc(list, func(a, b *ImportRow) int {
		no := func(r *ImportRow) int {
			if r.Does == "refused" {
				return 0
			}
			return 1
		}
		return no(a) - no(b)
	})
	return &ImportCheck{Rows: len(rows), Counts: countRows(rows), List: list[:min(200, len(list))], Unknown: unknown}
}

// CheckImport says what an import would do, row by row.
func (s *Service) CheckImport(ctx context.Context, by Actor, j ImportJob, table [][]string) (*ImportCheck, error) {
	_, _, rows, unknown, err := s.layImport(ctx, by, &j, table)
	if err != nil {
		return nil, err
	}
	return showRows(rows, unknown), nil
}

// RunImport checks once more and saves the rows that pass.
func (s *Service) RunImport(ctx context.Context, by Actor, j ImportJob, file string, table [][]string) (*ImportRun, error) {
	t, head, rows, unknown, err := s.layImport(ctx, by, &j, table)
	if err != nil {
		return nil, err
	}
	var todo []*ImportRow
	for _, r := range rows {
		if r.Does == "add" || r.Does == "update" {
			todo = append(todo, r)
		}
	}
	if len(todo) == 0 {
		return nil, invalid("no row can be imported")
	}
	if err := t.Save(ctx, by, &j, todo); err != nil {
		return nil, err
	}
	bad := refusedRows{Head: head}
	for _, r := range rows {
		if len(r.Problems) > 0 {
			r.Does = "refused"
			bad.Rows = append(bad.Rows, append(slices.Clone(r.cells), strings.Join(r.Problems, "; ")))
		}
	}
	run := &ImportRun{ID: id.New(), Target: j.Target, Name: t.Name, Job: j.Name, File: cut(file, 200), By: by.ID, At: s.Now(), Counts: countRows(rows), Refused: len(bad.Rows) > 0}
	err = s.record(ctx, by, "import.run", "import", run.ID, map[string]any{"target": j.Target, "file": run.File, "counts": run.Counts}, func(ctx context.Context) error {
		if run.Refused {
			if err := s.S.PutDoc(ctx, "importrefused", run.ID, bad); err != nil {
				return err
			}
		}
		return s.S.PutDoc(ctx, "importrun", run.ID, run)
	})
	if err != nil {
		return nil, err
	}
	run.Check = showRows(rows, unknown)
	return run, nil
}

// ---- files

func (t *ImportTarget) head(lang string) []string {
	out := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		if out[i] = f.Label; lang == "th" && f.Th != "" {
			out[i] = f.Th
		}
	}
	return out
}

// ImportTable is every entry of a target as an Excel file that can be imported
// again, or with empty only its headings, to fill in.
func (s *Service) ImportTable(ctx context.Context, by Actor, target, lang string, empty bool) (*File, error) {
	t, err := s.ImportTarget(ctx, by, target)
	if err != nil {
		return nil, err
	}
	tb := report.Table{Title: firstNonEmpty(t.Name, target), Columns: t.head(lang)}
	name := t.Name + "-template"
	if !empty {
		if t.Export == nil {
			return nil, store.ErrNotFound
		}
		if tb.Rows, err = t.Export(ctx); err != nil {
			return nil, err
		}
		if err := s.audit(ctx, by, "export."+target, "export", target, map[string]any{"rows": len(tb.Rows)}); err != nil {
			return nil, err
		}
		name = t.Name
	}
	b, err := report.XLSX(tb)
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName(name, "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}

// RefusedRows gives the refused rows of a run as they were in the file, with
// the reason in the last column.
func (s *Service) RefusedRows(ctx context.Context, by Actor, runID, lang string) (*File, error) {
	var run ImportRun
	if err := s.S.GetDoc(ctx, "importrun", runID, &run); err != nil {
		return nil, err
	}
	if _, err := s.ImportTarget(ctx, by, run.Target); err != nil {
		return nil, err
	}
	if run.By != by.ID && !isAdmin(by) {
		return nil, ErrForbidden
	}
	var bad refusedRows
	if err := s.S.GetDoc(ctx, "importrefused", runID, &bad); err != nil {
		return nil, err
	}
	why := "Why it was refused"
	if lang == "th" {
		why = "เหตุผลที่ไม่รับ"
	}
	tb := report.Table{Title: "Refused rows", Columns: append(slices.Clone(bad.Head), why)}
	for _, r := range bad.Rows {
		row := make([]any, len(r))
		for i, c := range r {
			row[i] = c
		}
		tb.Rows = append(tb.Rows, row)
	}
	b, err := report.XLSX(tb)
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, by, "export.refused", "import", runID, map[string]any{"rows": len(bad.Rows)}); err != nil {
		return nil, err
	}
	return &File{Name: fileName("refused-rows", "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}
