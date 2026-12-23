package app

// Entries of a list in and out of a spreadsheet: a file to fill in, the
// entries as they are, and reading a file back. Every line is checked by
// itself: the good ones are taken, the others come back as a file with the
// reason beside them.

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// head is the heading of a fixed column in the language of the reader.
func head(ctx context.Context, k string) string {
	return fixedHeads[k][map[bool]int{true: 1, false: 0}[langOf(ctx) == "en"]]
}

// listHead are the columns of a file: which they are, and their headings.
func listHead(ctx context.Context, l *List) (keys, heads []string) {
	add := func(k, h string) { keys, heads = append(keys, k), append(heads, h) }
	add("code", head(ctx, "code"))
	add("label", head(ctx, "label"))
	if l.Parent != "" {
		add("parent", head(ctx, "parent"))
	}
	for _, c := range l.Columns {
		add("="+c.Key, c.Name)
	}
	add("active", head(ctx, "active"))
	if l.Valid != "" {
		add("from", head(ctx, "from"))
		add("to", head(ctx, "to"))
	}
	return keys, heads
}

func yesNo(ctx context.Context, yes bool) string {
	if langOf(ctx) == "en" {
		return map[bool]string{true: "Yes", false: "No"}[yes]
	}
	return map[bool]string{true: "ใช้", false: "ไม่ใช้"}[yes]
}

// ListTable writes the entries of a list, or (blank) a file to fill in.
func (s *Service) ListTable(ctx context.Context, by Actor, key, format string, blank bool) (*File, error) {
	l, d, err := s.seeList(ctx, by, key)
	if err != nil {
		return nil, err
	}
	keys, heads := listHead(ctx, l)
	year := func(y string) string { // as people of the language write it
		if n, err := strconv.Atoi(y); err == nil && l.Valid == "year" && langOf(ctx) != "en" {
			return strconv.Itoa(n + 543)
		}
		return y
	}
	t := report.Table{Title: l.Name, Columns: heads}
	if !blank {
		for _, e := range d.rows {
			row := make([]any, len(keys))
			for i, k := range keys {
				switch k {
				case "code":
					row[i] = e.Code
				case "label":
					row[i] = e.Label
				case "parent":
					row[i] = e.Parent
				case "active":
					row[i] = yesNo(ctx, !e.Off)
				case "from":
					row[i] = year(e.From)
				case "to":
					row[i] = year(e.To)
				default:
					row[i] = e.Values[k[1:]]
				}
			}
			t.Rows = append(t.Rows, row)
		}
	}
	name := l.Name
	if blank {
		name += map[bool]string{true: " template", false: " แบบกรอก"}[langOf(ctx) == "en"]
	} else if err := s.audit(ctx, by, "export.list", "list", listRef(key), map[string]any{"name": l.Name, "rows": len(d.rows)}); err != nil {
		return nil, err
	}
	if format == "csv" {
		return s.csvFile(name, t)
	}
	ts := []report.Table{t}
	if blank {
		ts = append(ts, s.listHelp(ctx, l, keys, heads))
	}
	b, err := report.XLSX(ts...)
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName(name, "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}

func (s *Service) csvFile(name string, t report.Table) (*File, error) {
	var b bytes.Buffer
	b.WriteString("\ufeff") // so that spreadsheets read Thai
	w := csv.NewWriter(&b)
	_ = w.Write(t.Columns)
	for _, r := range t.Rows {
		out := make([]string, len(r))
		for i, v := range r {
			if n, ok := number(v); ok {
				out[i] = strconv.FormatFloat(n, 'f', -1, 64)
			} else if v != nil {
				out[i] = fmt.Sprint(v)
				if out[i] != "" && strings.ContainsRune("=+-@\t\r", rune(out[i][0])) { // a spreadsheet would work it out
					out[i] = "'" + out[i]
				}
			}
		}
		_ = w.Write(out)
	}
	w.Flush()
	return &File{Name: fileName(name, "csv", s.Now()), Type: "text/csv; charset=utf-8", Data: b.Bytes()}, w.Error()
}

// listHelp is the second sheet of the file to fill in: what goes where.
func (s *Service) listHelp(ctx context.Context, l *List, keys, heads []string) report.Table {
	en := langOf(ctx) == "en"
	say := func(th, e string) string { return map[bool]string{true: e, false: th}[en] }
	t := report.Table{Title: say("วิธีกรอก", "How to fill in"), Columns: []string{say("คอลัมน์", "Column"), say("กรอกอะไร", "What goes here")}}
	for i, k := range keys {
		x := ""
		switch k {
		case "code":
			x = say("รหัสของรายการ ห้ามซ้ำ รหัสที่มีอยู่แล้วคือการแก้รายการนั้น เว้นว่างได้เมื่อเป็นรายการใหม่ ระบบจะตั้งให้", "The code of the entry, each once. A code that is there already changes that entry. A new entry without a code gets one")
		case "label":
			x = say("ชื่อที่ผู้กรอกแบบฟอร์มเห็น ต้องกรอก", "The name people choose by. Required")
		case "parent":
			x = say("รหัสหรือชื่อของรายการที่อยู่เหนือขึ้นไป", "The code or the name of the entry it belongs to")
		case "active":
			x = say("ใช้ หรือ ไม่ใช้ เว้นว่างคือใช้", "Yes or No. Empty means yes")
		case "from", "to":
			x = say("วันที่ เช่น 1/10/2569 เว้นว่างได้", "A date such as 1/10/2026. May be empty")
			if l.Valid == "year" {
				x = say("ปีงบประมาณ เช่น 2570 เว้นว่างได้", "A budget year such as 2027. May be empty")
			}
		default:
			for _, c := range l.Columns {
				if c.Key == k[1:] {
					x = map[string]string{"text": say("ข้อความ", "Text"), "number": say("ตัวเลข", "A number"), "date": say("วันที่ เช่น 1/10/2569", "A date such as 1/10/2026"),
						"choice": say("เลือกหนึ่งค่า: ", "One of: ") + strings.Join(c.Options, ", ")}[c.Type]
				}
			}
		}
		t.Rows = append(t.Rows, []any{heads[i], x})
	}
	return t
}

// ListImport is what reading a file did, or would do.
type ListImport struct {
	Created int          `json:"created"`
	Updated int          `json:"updated"`
	Same    int          `json:"same"` // already as in the file
	Refused []RowProblem `json:"refused"`
	Unknown []string     `json:"unknown,omitempty"` // headings that are no column of the list
	Dry     bool         `json:"dry"`
	List    *ListInfo    `json:"list,omitempty"`
	bad     map[int]refusal
}

// readList works out what the rows of a file make of the entries.
func readList(l *List, d, parents *listData, table [][]string, ordered bool) ([]ListEntry, *ListImport, error) {
	res := &ListImport{Refused: []RowProblem{}, bad: map[int]refusal{}}
	if len(table) == 0 {
		return nil, nil, invalid("the file has no header row")
	}
	cols := make([]string, len(table[0]))
	has := map[string]bool{}
	for i, h := range table[0] {
		h = strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))
		k := fixedHead(h)
		for _, c := range l.Columns {
			if k == "" && (strings.EqualFold(c.Name, h) || c.Key == h) {
				k = "=" + c.Key
			}
		}
		if h != "" && (k == "" || k == "parent" && l.Parent == "" || (k == "from" || k == "to") && l.Valid == "") {
			res.Unknown = append(res.Unknown, h)
			continue
		}
		if has[k] {
			k = ""
		}
		cols[i], has[k] = k, true
	}
	if !has["code"] && !has["label"] {
		return nil, nil, invalid("the first row has neither a code nor a name column: start from the template")
	}
	rows, at, fold := slices.Clone(d.rows), maps.Clone(d.at), maps.Clone(d.fold)
	byName := map[string]string{} // for lines without a code
	for _, e := range rows {
		byName[strings.ToLower(e.Label)] = e.Code
	}
	above := map[string]string{} // an entry it belongs to, by its name; "" when two have it
	if parents != nil {
		for _, e := range parents.rows {
			k := strings.ToLower(e.Label)
			if _, two := above[k]; two {
				above[k] = ""
			} else {
				above[k] = e.Code
			}
		}
	}
	seen, order, num := map[string]int{}, []string{}, 0
	for i, cells := range table[1:] {
		line := i + 2
		e, empty := ListEntry{Values: map[string]any{}}, true
		val := map[string]string{}
		for j, x := range cells {
			if x = strings.TrimSpace(x); j < len(cols) && cols[j] != "" && cols[j] != "why" {
				val[cols[j]] = x
				empty = empty && x == ""
			}
		}
		if empty {
			continue
		}
		refuse := func(w *refusal) {
			res.bad[i+1] = *w
			res.Refused = append(res.Refused, RowProblem{Row: line, Code: firstNonEmpty(val["code"], val["label"]), Why: *w})
		}
		code, old := val["code"], -1
		if code != "" {
			if j, ok := fold[strings.ToLower(code)]; ok {
				old = j
			}
		} else if c := byName[strings.ToLower(val["label"])]; c != "" && val["label"] != "" {
			refuse(because("มีรายการชื่อนี้อยู่แล้ว (รหัส %s) ใส่รหัสด้วย", "there is already an entry with this name (code %s): give its code", c))
			continue
		}
		if old >= 0 {
			e = rows[old]
			e.Values = maps.Clone(e.Values)
			if e.Values == nil {
				e.Values = map[string]any{}
			}
		} else if e.Code = code; code == "" {
			e.Code = nextCode(fold, &num)
		}
		if first, twice := seen[strings.ToLower(e.Code)]; twice {
			refuse(because("รหัสซ้ำกับบรรทัดที่ %d", "the same code as in line %d", first))
			continue
		}
		if val["label"] != "" {
			e.Label = val["label"]
		}
		if p, ok := val["parent"]; ok && l.Parent != "" {
			if e.Parent = p; p != "" && parents.get(p) == nil {
				if c, named := above[strings.ToLower(p)]; named && c == "" {
					refuse(because("มีมากกว่าหนึ่งรายการชื่อ “%s” ใส่รหัสแทน", "more than one entry is called %q: give the code", p))
					continue
				} else if named {
					e.Parent = c
				}
			}
		}
		if x, ok := val["active"]; ok {
			switch strings.ToLower(x) {
			case "", "yes", "y", "true", "1", "ใช้", "ใช้งาน", "ใช่":
				e.Off = false
			case "no", "n", "false", "0", "ไม่ใช้", "ไม่ใช้งาน", "ไม่ใช่", "ปิด":
				e.Off = true
			default:
				refuse(because("ช่องใช้งานต้องเป็น ใช้ หรือ ไม่ใช้", "the column Active takes Yes or No"))
				continue
			}
		}
		if x, ok := val["from"]; ok {
			e.From = x
		}
		if x, ok := val["to"]; ok {
			e.To = x
		}
		for _, c := range l.Columns {
			if x, ok := val["="+c.Key]; ok {
				e.Values[c.Key] = x
			}
		}
		if w := checkEntry(l, parents, &e); w != nil {
			refuse(w)
			continue
		}
		seen[strings.ToLower(e.Code)] = line
		order = append(order, e.Code)
		switch {
		case old < 0:
			at[e.Code], fold[strings.ToLower(e.Code)] = len(rows), len(rows)
			rows = append(rows, e)
			byName[strings.ToLower(e.Label)] = e.Code
			res.Created++
		case asJSON(rows[old]) == asJSON(e):
			res.Same++
		default:
			rows[old] = e
			res.Updated++
		}
	}
	if len(rows) > MaxListEntries {
		return nil, nil, invalid("a list has at most %d entries", MaxListEntries)
	}
	if ordered { // those of the file first, in its order
		out, in := make([]ListEntry, 0, len(rows)), map[string]bool{}
		for _, c := range order {
			out, in[c] = append(out, rows[at[c]]), true
		}
		for _, e := range rows {
			if !in[e.Code] {
				out = append(out, e)
			}
		}
		rows = out
	}
	return rows, res, nil
}

// ImportEntries adds and changes entries from a table by their code. Entries
// the file does not name stay as they are.
func (s *Service) ImportEntries(ctx context.Context, by Actor, key, file string, table [][]string, ordered, dry bool) (*ListImport, error) {
	var res *ListImport
	err := s.keepList(ctx, by, key, func(ctx context.Context, l *List, d *listData) error {
		parents, err := s.parentData(ctx, l)
		if err != nil {
			return err
		}
		var rows []ListEntry
		if rows, res, err = readList(l, d, parents, table, ordered); err != nil {
			return err
		}
		if res.Dry = dry; dry || res.Created+res.Updated == 0 && !ordered {
			return nil
		}
		if err := s.putList(ctx, by, l, rows); err != nil {
			return err
		}
		res.List = s.listInfo(ctx, by, l)
		return s.audit(ctx, by, "list.import", "list", listRef(key), map[string]any{"name": l.Name, "file": file, "created": res.Created, "updated": res.Updated, "refused": len(res.Refused)})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// RefusedEntries gives back the lines of a file that are not taken, with the
// reason in a column of its own, to be put right and sent again.
func (s *Service) RefusedEntries(ctx context.Context, by Actor, key string, table [][]string) (*File, error) {
	l, d, err := s.list(ctx, key)
	if err != nil {
		return nil, err
	}
	if !mayKeep(by, l) {
		return nil, ErrForbidden
	}
	parents, err := s.parentData(ctx, l)
	if err != nil {
		return nil, err
	}
	_, res, err := readList(l, d, parents, table, false)
	if err != nil {
		return nil, err
	}
	skip := slices.IndexFunc(table[0], func(h string) bool { return fixedHead(h) == "why" }) // sent back before
	row := func(cells []string, last string) []any {
		out := make([]any, 0, len(table[0])+1)
		for i := range table[0] {
			if i == skip {
				continue
			}
			x := ""
			if i < len(cells) {
				x = cells[i]
			}
			out = append(out, x)
		}
		return append(out, last)
	}
	t := report.Table{Title: l.Name}
	for _, h := range row(table[0], head(ctx, "why")) {
		t.Columns = append(t.Columns, h.(string))
	}
	for i := range table {
		if w, bad := res.bad[i]; bad {
			t.Rows = append(t.Rows, row(table[i], store.Text(w).In(firstNonEmpty(langOf(ctx), "th"))))
		}
	}
	b, err := report.XLSX(t)
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName(l.Name+map[bool]string{true: " refused", false: " ไม่รับเข้า"}[langOf(ctx) == "en"], "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}
