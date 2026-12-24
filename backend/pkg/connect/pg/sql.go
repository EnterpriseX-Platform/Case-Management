package pg

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// stmt is a statement with its parameters, all of type text.
type stmt struct {
	text string
	args [][]byte
}

func (s *stmt) param(v *string) string {
	if v == nil {
		s.args = append(s.args, nil)
	} else {
		s.args = append(s.args, []byte(*v))
	}
	return "$" + strconv.Itoa(len(s.args)) + "::text"
}

func (s *stmt) number(n int) string {
	v := strconv.Itoa(n)
	return "CAST(" + s.param(&v) + " AS pg_catalog.int8)"
}

var inArray = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func (s *stmt) list(v []string) string {
	all := "{"
	for i, x := range v {
		if i > 0 {
			all += ","
		}
		all += `"` + inArray.Replace(x) + `"`
	}
	all += "}"
	return s.param(&all) + "[]"
}

// ---- Tables and columns, from the shape ----

// casts are the base types a value may be cast to. Never one with a length:
// that would cut the value without a word.
var casts = []string{"int2", "int4", "int8", "numeric", "float4", "float8", "text", "bpchar", "uuid", "bool", "date", "timestamp", "timestamptz"}

type table struct {
	t    *connect.Table
	from string // "public"."loans"
}

type col struct {
	*connect.ShapeColumn
	key  string
	name string // "loan_no"
	cast string // pg_catalog.text, or the schema and name of an enum
}

func resolve(t *connect.Table) (*table, error) {
	switch {
	case t == nil || t.Shape == nil:
		return nil, &mistake{"a table without its shape"}
	case t.Shape.Object != t.Object:
		return nil, otherShape("")
	}
	return &table{t: t, from: pgx.Identifier{t.Shape.Schema, t.Shape.Name}.Sanitize()}, nil
}

func (t *table) col(key string) (*col, error) {
	c := t.t.Column(key)
	if c == nil {
		return nil, &mistake{"no column " + strconv.Quote(key)}
	}
	if len(c.At) != 1 {
		return nil, otherShape(key)
	}
	i := slices.IndexFunc(t.t.Shape.Columns, func(s connect.ShapeColumn) bool { return s.Name == c.At[0] })
	if i < 0 {
		return nil, otherShape(key)
	}
	s := &t.t.Shape.Columns[i]
	r := &col{ShapeColumn: s, key: key, name: pgx.Identifier{s.Name}.Sanitize()}
	switch {
	case len(s.Cast) == 1 && slices.Contains(casts, s.Cast[0]):
		r.cast = "pg_catalog." + s.Cast[0]
	case len(s.Cast) == 2:
		r.cast = pgx.Identifier(s.Cast).Sanitize()
	default:
		return nil, otherShape(key)
	}
	return r, nil
}

// pick gives the columns with these keys, each once.
func (t *table) pick(lists ...[]string) ([]*col, error) {
	var out []*col
	for _, keys := range lists {
		for _, k := range keys {
			if slices.ContainsFunc(out, func(c *col) bool { return c.key == k }) {
				continue
			}
			c, err := t.col(k)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func (c *col) ref() string { return "t." + c.name }

// out is the column as text; a moment is told in UTC, whatever the zone of the
// connection is.
func (c *col) out() string {
	if c.Type == "time" && c.Found.Zone {
		return "(" + c.ref() + " AT TIME ZONE 'UTC')::text"
	}
	return c.ref() + "::text"
}

var stamp = regexp.MustCompile(`^[0-9]{4,}-[0-9]{2}-[0-9]{2} [0-9:.]+$`)

// value turns what came back into the one form of connect.
func (c *col) value(v *string) *string {
	if v == nil {
		return nil
	}
	s := *v
	switch {
	case c.Type == "time" && stamp.MatchString(s):
		s = strings.Replace(s, " ", "T", 1)
		if c.Found.Zone {
			s += "Z"
		}
	case c.Type == "number" && strings.Contains(s, "e"): // of a floating number
		if n, ok := connect.Number(s); ok {
			s = n
		}
	}
	return &s
}

func outs(cols []*col) string {
	all := make([]string, len(cols))
	for i, c := range cols {
		all[i] = c.out()
	}
	return strings.Join(all, ", ")
}

// row puts the values of cols into a Row with these columns.
func (t *table) row(cols []*col, vals []*string, columns []string) (*connect.Row, error) {
	at := make(map[string]*string, len(cols))
	for i, c := range cols {
		at[c.key] = c.value(vals[i])
	}
	r := &connect.Row{Cells: make(map[string]*string, len(columns))}
	for _, k := range columns {
		r.Cells[k] = at[k]
	}
	for _, k := range t.t.ID {
		if at[k] == nil {
			return nil, otherShape(k)
		}
		r.Key = append(r.Key, *at[k])
	}
	return r, nil
}

// ---- Values ----

var uuidForm = regexp.MustCompile(`^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`)

func (c *col) base(name string) bool { return len(c.Cast) == 1 && c.Cast[0] == name }

func (c *col) whole() bool { return len(c.Cast) == 1 && strings.HasPrefix(c.Cast[0], "int") }

// fits says whether a value can stand in the column at all, and how it is sent.
// Lengths and decimals are not looked at.
func (c *col) fits(v string) (string, bool) {
	plain, ok := connect.Canon(c.Type, c.Found.Zone, v)
	if !ok || strings.ContainsRune(v, 0) || !utf8.ValidString(v) {
		return "", false
	}
	switch c.Type {
	case "number":
		if c.whole() {
			return plain, !strings.Contains(plain, ".") && c.within(plain)
		}
		return connect.Number(v)
	case "date":
		return v, v > "0001"
	case "time":
		_, frac, _ := strings.Cut(strings.TrimSuffix(plain, "Z"), ".")
		return plain, v > "0001" && len(frac) <= 6
	case "yesno":
		return v, true
	}
	if c.base("uuid") {
		return strings.ToLower(v), uuidForm.MatchString(v)
	}
	if c.enum() {
		return v, slices.Contains(c.Options, v)
	}
	return v, true
}

func (c *col) enum() bool { return len(c.Cast) == 2 && c.Type == "choice" }

func (c *col) within(plain string) bool {
	return (c.Least == "" || connect.Compare("number", plain, c.Least) >= 0) &&
		(c.Most == "" || connect.Compare("number", plain, c.Most) <= 0)
}

// check is fits for a value that is written: nothing may be cut or rounded over
// there. The code is empty when all is well.
func (c *col) check(v *string) (send *string, code string, args map[string]string) {
	if v == nil {
		if c.Found.Needed {
			return nil, "needed", nil
		}
		return nil, "", nil
	}
	if n := c.Found.Max; n > 0 && utf8.RuneCountInString(*v) > n {
		return nil, "too-long", map[string]string{"max": strconv.Itoa(n)}
	}
	if c.enum() && !slices.Contains(c.Options, *v) {
		return nil, "not-allowed", nil
	}
	if c.Type == "number" {
		n, ok := connect.Canon("number", false, *v)
		if _, dec, _ := strings.Cut(n, "."); !ok || c.Decimals != nil && len(dec) > *c.Decimals {
			return nil, "wrong-form", nil
		}
		if !c.within(n) {
			return nil, "too-large-number", nil
		}
	}
	s, ok := c.fits(*v)
	if _, frac, _ := strings.Cut(strings.TrimSuffix(s, "Z"), "."); c.Type == "time" && len(frac) > precision(c.Found.Type) {
		ok = false
	}
	if !ok {
		return nil, "wrong-form", nil
	}
	return &s, "", nil
}

// precision is how many digits of a second a type keeps: 3 in "timestamp(3)".
func precision(typ string) int {
	if _, in, ok := strings.Cut(typ, "("); ok {
		if n, err := strconv.Atoi(in[:max(strings.IndexByte(in, ')'), 0)]); err == nil {
			return n
		}
	}
	return 6
}

// same: writing b over a would change nothing.
func (c *col) same(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, _ := c.fits(*a)
	y, _ := c.fits(*b)
	if c.base("bpchar") {
		x, y = strings.TrimRight(x, " "), strings.TrimRight(y, " ")
	}
	if c.Type == "number" {
		x, _ = connect.Canon("number", false, x)
		y, _ = connect.Canon("number", false, y)
	}
	return x == y
}

// ---- Conditions ----

// cond writes a condition. There is no NOT in it, so that a row without a value
// never slips in through SQL's third answer.
func (s *stmt) cond(t *table, c connect.Cond) (string, error) {
	var (
		all  []connect.Cond
		word string
	)
	switch c := c.(type) {
	case connect.Test:
		return s.test(t, c)
	case connect.All:
		all, word = c, " AND "
		if len(all) == 0 {
			return "true", nil
		}
	case connect.Any:
		all, word = c, " OR "
		if len(all) == 0 {
			return "false", nil
		}
	default:
		return "", &mistake{"a condition that says nothing"}
	}
	parts := make([]string, len(all))
	for i, x := range all {
		p, err := s.cond(t, x)
		if err != nil {
			return "", err
		}
		parts[i] = p
	}
	return "(" + strings.Join(parts, word) + ")", nil
}

func tests(list []connect.Test) connect.All {
	all := make(connect.All, len(list))
	for i, x := range list {
		all[i] = x
	}
	return all
}

var inLike = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (s *stmt) test(t *table, q connect.Test) (string, error) {
	c, err := t.col(q.Column)
	if err != nil {
		return "", err
	}
	want := 1
	if q.Op == "empty" || q.Op == "filled" {
		want = 0
	}
	if q.Op != "in" && len(q.Values) != want {
		return "", &mistake{"a test with a wrong number of values"}
	}
	// an enum and a text without capitals are compared letter by letter
	left, cast := c.ref(), c.cast
	if len(c.Cast) == 2 {
		left, cast = left+"::text", "pg_catalog.text"
	}
	switch q.Op {
	case "empty":
		return "(" + c.ref() + " IS NULL)", nil
	case "filled":
		return "(" + c.ref() + " IS NOT NULL)", nil
	case "eq", "ne":
		// a value that cannot stand there is equal to none
		v, ok := c.fits(q.Values[0])
		switch {
		case !ok && q.Op == "eq":
			return "false", nil
		case !ok:
			return "true", nil
		case q.Op == "eq":
			return "(" + left + " = CAST(" + s.param(&v) + " AS " + cast + "))", nil
		}
		return "(" + left + " IS DISTINCT FROM CAST(" + s.param(&v) + " AS " + cast + "))", nil
	case "in":
		var in []string
		for _, x := range q.Values {
			if v, ok := c.fits(x); ok {
				in = append(in, v)
			}
		}
		if len(in) == 0 {
			return "false", nil
		}
		return "(" + left + " = ANY(CAST(" + s.list(in) + " AS " + cast + "[])))", nil
	case "gt", "gte", "lt", "lte":
		op := map[string]string{"gt": " > ", "gte": " >= ", "lt": " < ", "lte": " <= "}[q.Op]
		v, ok := c.fits(q.Values[0])
		if !ok && c.whole() { // 1.5, or more than fits
			v, ok = connect.Number(q.Values[0])
			cast = "pg_catalog.numeric"
		}
		if !ok || c.Type != "number" && c.Type != "date" && c.Type != "time" {
			return "", &mistake{"an order that " + strconv.Quote(q.Column) + " does not have"}
		}
		return "(" + left + op + "CAST(" + s.param(&v) + " AS " + cast + "))", nil
	case "contains":
		return s.contains(c, q.Values[0]), nil
	}
	return "", &mistake{"an unknown test " + strconv.Quote(q.Op)}
}

func (s *stmt) contains(c *col, part string) string {
	if strings.ContainsRune(part, 0) || !utf8.ValidString(part) {
		return "false"
	}
	part = "%" + inLike.Replace(part) + "%"
	return "(" + c.out() + " ILIKE " + s.param(&part) + ")"
}

// key is the condition for one row; not ok when no row can have this key.
func (s *stmt) key(t *table, key []string) (string, bool, error) {
	if len(t.t.ID) == 0 || len(key) != len(t.t.ID) {
		return "", false, &mistake{"a key with a wrong number of values"}
	}
	all := make([]string, len(key))
	for i, k := range t.t.ID {
		c, err := t.col(k)
		if err != nil {
			return "", false, err
		}
		v, ok := c.fits(key[i])
		if !ok {
			return "", false, nil
		}
		all[i] = c.ref() + " = CAST(" + s.param(&v) + " AS " + c.cast + ")"
	}
	return "(" + strings.Join(all, " AND ") + ")", true, nil
}
