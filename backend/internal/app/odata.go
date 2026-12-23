package app

// The part of OData v4 that Power BI and Excel use to read a table: $select,
// $filter with comparisons, and, or, not and three functions on words,
// $orderby, $top, $skip and $count. Everything else is refused in words, so
// nobody gets a table that only looks filtered.

import (
	"cmp"
	"encoding/xml"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type rowTest = func(row []any) (yes, known bool)

type odataOrder struct {
	col  int
	desc bool
}

// ODataQuery is what an address asks of a table.
type ODataQuery struct {
	cols   []int
	filter rowTest
	order  []odataOrder
	Top    int // -1 = all
	Skip   int
	Count  bool
}

func colNo(cols []DataCol, name string) int {
	return slices.IndexFunc(cols, func(c DataCol) bool { return c.Name == name })
}

func ParseOData(q url.Values, cols []DataCol) (*ODataQuery, error) {
	out := &ODataQuery{Top: -1}
	for k, vs := range q {
		v := strings.TrimSpace(vs[0])
		switch k {
		case "$select":
			if v == "" || v == "*" {
				continue
			}
			for _, n := range strings.Split(v, ",") {
				i := colNo(cols, strings.TrimSpace(n))
				if i < 0 {
					return nil, invalid("there is no column %q", strings.TrimSpace(n))
				}
				if !slices.Contains(out.cols, i) {
					out.cols = append(out.cols, i)
				}
			}
		case "$filter":
			if v == "" {
				continue
			}
			f, err := parseFilter(v, cols)
			if err != nil {
				return nil, err
			}
			out.filter = f
		case "$orderby":
			for _, x := range strings.Split(v, ",") {
				w := strings.Fields(x)
				if len(w) == 0 || len(w) > 2 || len(w) == 2 && w[1] != "asc" && w[1] != "desc" {
					return nil, invalid("$orderby cannot be read: %q", x)
				}
				i := colNo(cols, w[0])
				if i < 0 {
					return nil, invalid("there is no column %q", w[0])
				}
				out.order = append(out.order, odataOrder{i, len(w) == 2 && w[1] == "desc"})
			}
		case "$top", "$skip":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return nil, invalid("%s must be a whole number", k)
			}
			if k == "$top" {
				out.Top = n
			} else {
				out.Skip = n
			}
		case "$count":
			if v != "true" && v != "false" {
				return nil, invalid("$count is true or false")
			}
			out.Count = v == "true"
		case "$format":
			if v != "json" && !strings.HasPrefix(v, "application/json") {
				return nil, invalid("$format can only be json")
			}
		default:
			if strings.HasPrefix(k, "$") {
				return nil, invalid("%s is not supported", k)
			}
		}
	}
	return out, nil
}

// Run applies the query: the chosen columns, the rows of this page, how many
// fit altogether, and whether there are more after most rows.
func (q *ODataQuery) Run(d *DataRows, most int) (cols []DataCol, rows [][]any, total int, more bool) {
	rows = d.Rows
	if q.filter != nil {
		rows = slices.DeleteFunc(slices.Clone(rows), func(r []any) bool { yes, known := q.filter(r); return !yes || !known })
	}
	if len(q.order) > 0 {
		rows = slices.Clone(rows)
		slices.SortStableFunc(rows, func(a, b []any) int {
			for _, o := range q.order {
				c := compareCells(a[o.col], b[o.col])
				if o.desc {
					c = -c
				}
				if c != 0 {
					return c
				}
			}
			return 0
		})
	}
	total = len(rows)
	rows = rows[min(q.Skip, total):]
	if q.Top >= 0 && q.Top <= most {
		most = q.Top
	} else {
		more = len(rows) > most
	}
	rows = rows[:min(len(rows), most)]
	if len(q.cols) == 0 {
		return d.Cols, rows, total, more
	}
	out := make([][]any, len(rows))
	for i, r := range rows {
		for _, c := range q.cols {
			out[i] = append(out[i], r[c])
		}
	}
	for _, c := range q.cols {
		cols = append(cols, d.Cols[c])
	}
	return cols, out, total, more
}

// compareCells orders two values of one column; nothing comes first.
func compareCells(a, b any) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	}
	if x, ok := a.(float64); ok {
		if y, ok := b.(float64); ok {
			return cmp.Compare(x, y)
		}
	}
	if x, ok := a.(bool); ok {
		if y, ok := b.(bool); ok {
			n := map[bool]int{true: 1}
			return n[x] - n[y]
		}
	}
	x, _ := a.(string)
	y, _ := b.(string)
	return strings.Compare(x, y)
}

// ---- $filter

type odataToken struct {
	kind string // word | text | number | ( | ) | ,
	text string
}

func odataTokens(s string) ([]odataToken, error) {
	var out []odataToken
	rs := []rune(s)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case r == '(' || r == ')' || r == ',':
			out = append(out, odataToken{string(r), string(r)})
			i++
		case r == '\'':
			var b strings.Builder
			for i++; ; i++ {
				if i >= len(rs) {
					return nil, invalid("$filter has a word without a closing '")
				}
				if rs[i] == '\'' {
					if i+1 < len(rs) && rs[i+1] == '\'' { // '' is one '
						i++
					} else {
						i++
						break
					}
				}
				b.WriteRune(rs[i])
			}
			out = append(out, odataToken{"text", b.String()})
		default:
			j := i
			for j < len(rs) && !unicode.IsSpace(rs[j]) && !strings.ContainsRune("(),'", rs[j]) {
				j++
			}
			w := string(rs[i:j])
			kind := "word"
			if unicode.IsDigit(r) || r == '-' && j > i+1 && unicode.IsDigit(rs[i+1]) {
				kind = "number" // also a date or a time
			}
			out = append(out, odataToken{kind, w})
			i = j
		}
	}
	return out, nil
}

type filterParser struct {
	ts    []odataToken
	at    int
	depth int
	cols  []DataCol
}

func parseFilter(s string, cols []DataCol) (rowTest, error) {
	if len(s) > 4000 {
		return nil, invalid("$filter is too long")
	}
	ts, err := odataTokens(s)
	if err != nil {
		return nil, err
	}
	p := &filterParser{ts: ts, cols: cols}
	f, err := p.or()
	if err == nil && p.at < len(p.ts) {
		err = invalid("$filter cannot be read near %q", p.ts[p.at].text)
	}
	return f, err
}

func (p *filterParser) next() odataToken {
	if p.at < len(p.ts) {
		return p.ts[p.at]
	}
	return odataToken{}
}

func (p *filterParser) take(kind, text string) bool {
	if t := p.next(); t.kind == kind && (text == "" || t.text == text) {
		p.at++
		return true
	}
	return false
}

func (p *filterParser) or() (rowTest, error) {
	a, err := p.and()
	for err == nil && p.take("word", "or") {
		var b rowTest
		if b, err = p.and(); err == nil {
			x := a
			a = func(r []any) (bool, bool) {
				y1, k1 := x(r)
				y2, k2 := b(r)
				return y1 && k1 || y2 && k2, k1 && k2 || y1 && k1 || y2 && k2
			}
		}
	}
	return a, err
}

func (p *filterParser) and() (rowTest, error) {
	a, err := p.not()
	for err == nil && p.take("word", "and") {
		var b rowTest
		if b, err = p.not(); err == nil {
			x := a
			a = func(r []any) (bool, bool) {
				y1, k1 := x(r)
				y2, k2 := b(r)
				return y1 && y2, k1 && k2 || !y1 && k1 || !y2 && k2
			}
		}
	}
	return a, err
}

func (p *filterParser) not() (rowTest, error) {
	if p.depth++; p.depth > 100 {
		return nil, invalid("$filter is too deep")
	}
	defer func() { p.depth-- }()
	if p.take("word", "not") {
		a, err := p.not()
		return func(r []any) (bool, bool) { y, k := a(r); return !y, k }, err
	}
	if p.take("(", "") {
		a, err := p.or()
		if err == nil && !p.take(")", "") {
			err = invalid("$filter has a ( without a )")
		}
		return a, err
	}
	return p.compare()
}

func (p *filterParser) column() (int, error) {
	t := p.next()
	i := colNo(p.cols, t.text)
	if t.kind != "word" || i < 0 {
		return 0, invalid("$filter: there is no column %q", t.text)
	}
	p.at++
	return i, nil
}

func (p *filterParser) compare() (rowTest, error) {
	if fn := p.next().text; p.at+1 < len(p.ts) && p.ts[p.at+1].kind == "(" && (fn == "contains" || fn == "startswith" || fn == "endswith") {
		p.at += 2
		c, err := p.column()
		if err != nil {
			return nil, err
		}
		if !p.take(",", "") || p.next().kind != "text" {
			return nil, invalid("$filter: write %s(column,'word')", fn)
		}
		w := p.next().text
		p.at++
		if !p.take(")", "") {
			return nil, invalid("$filter has a ( without a )")
		}
		is := map[string]func(string, string) bool{"contains": strings.Contains, "startswith": strings.HasPrefix, "endswith": strings.HasSuffix}[fn]
		p.maybeTrue()
		return func(r []any) (bool, bool) { s, ok := r[c].(string); return ok && is(s, w), ok }, nil
	}
	c, err := p.column()
	if err != nil {
		return nil, err
	}
	op := p.next()
	if op.kind != "word" || !slices.Contains([]string{"eq", "ne", "gt", "ge", "lt", "le"}, op.text) {
		if p.cols[c].Kind == "bool" { // a yes/no column alone
			return func(r []any) (bool, bool) { b, ok := r[c].(bool); return b, ok }, nil
		}
		return nil, invalid("$filter: after %q comes eq, ne, gt, ge, lt or le", p.cols[c].Name)
	}
	p.at++
	want, err := p.value(p.cols[c])
	if err != nil {
		return nil, err
	}
	return func(r []any) (bool, bool) {
		if want == nil || r[c] == nil { // nothing is equal only to nothing
			switch op.text {
			case "eq":
				return r[c] == nil && want == nil, true
			case "ne":
				return (r[c] == nil) != (want == nil), true
			}
			return false, false
		}
		n := compareCells(r[c], want)
		return map[string]bool{"eq": n == 0, "ne": n != 0, "gt": n > 0, "ge": n >= 0, "lt": n < 0, "le": n <= 0}[op.text], true
	}, nil
}

// maybeTrue skips "eq true" after a function, which some programs write.
func (p *filterParser) maybeTrue() {
	if p.at+1 < len(p.ts) && p.ts[p.at].text == "eq" && p.ts[p.at+1].text == "true" {
		p.at += 2
	}
}

// value reads what a column is compared with, in the kind of the column.
func (p *filterParser) value(c DataCol) (any, error) {
	t := p.next()
	p.at++
	if t.kind == "word" && t.text == "null" {
		return nil, nil
	}
	switch c.Kind {
	case "number", "int":
		if n, err := strconv.ParseFloat(strings.TrimRight(t.text, "MmDdFfLl"), 64); err == nil && t.kind == "number" {
			return n, nil
		}
	case "bool":
		if t.kind == "word" && (t.text == "true" || t.text == "false") {
			return t.text == "true", nil
		}
	case "date":
		if d, _, _ := strings.Cut(t.text, "T"); t.kind == "number" {
			if x, err := time.Parse(time.DateOnly, d); err == nil {
				return x.Format(time.DateOnly), nil
			}
		}
	case "time":
		if t.kind == "number" {
			for _, f := range []string{time.RFC3339, "2006-01-02T15:04Z07:00", time.DateOnly} {
				if x, err := time.Parse(f, t.text); err == nil {
					return x.UTC().Format(time.RFC3339), nil
				}
			}
		}
	default:
		if t.kind == "text" {
			return t.text, nil
		}
	}
	return nil, invalid("$filter: %q does not fit the column %q", t.text, c.Name)
}

// ---- $metadata

var edm = map[string]string{"text": "Edm.String", "number": "Edm.Double", "int": "Edm.Int32", "date": "Edm.Date", "time": "Edm.DateTimeOffset", "bool": "Edm.Boolean"}

// ODataMetadata describes the tables to the program that reads them.
func ODataMetadata(ds []store.Dataset, cols map[string][]DataCol) []byte {
	var b strings.Builder
	esc := func(s string) string { var x strings.Builder; _ = xml.EscapeText(&x, []byte(s)); return x.String() }
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><edmx:Edmx Version="4.0" xmlns:edmx="http://docs.oasis-open.org/odata/ns/edmx"><edmx:DataServices><Schema Namespace="Cases" xmlns="http://docs.oasis-open.org/odata/ns/edm">`)
	for _, d := range ds {
		b.WriteString(`<EntityType Name="` + d.Key + `Row"><Key><PropertyRef Name="id"/></Key>`)
		for _, c := range cols[d.Key] {
			null := ""
			if c.Name == "id" {
				null = ` Nullable="false"`
			}
			b.WriteString(`<Property Name="` + esc(c.Name) + `" Type="` + edm[c.Kind] + `"` + null + `><Annotation Term="Org.OData.Core.V1.Description" String="` + esc(c.Label) + `"/></Property>`)
		}
		b.WriteString(`</EntityType>`)
	}
	b.WriteString(`<EntityContainer Name="Container">`)
	for _, d := range ds {
		b.WriteString(`<EntitySet Name="` + d.Key + `" EntityType="Cases.` + d.Key + `Row"/>`)
	}
	b.WriteString(`</EntityContainer></Schema></edmx:DataServices></edmx:Edmx>`)
	return []byte(b.String())
}
