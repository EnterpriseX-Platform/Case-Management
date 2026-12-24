package pg

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// What the catalogue has for c, a relation, and n, its schema.
const (
	relations = `FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
 WHERE c.relkind IN ('r','p','v','m','f') AND n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
   AND pg_catalog.has_schema_privilege(n.oid, 'USAGE') AND NOT c.relispartition`
	isTable  = `(c.relkind IN ('r','p'))`
	readable = `pg_catalog.has_any_column_privilege(c.oid, 'SELECT')`
	writable = `(` + isTable + ` AND (pg_catalog.has_any_column_privilege(c.oid, 'INSERT, UPDATE') OR pg_catalog.has_table_privilege(c.oid, 'DELETE')))`
	about    = `left(coalesce(pg_catalog.obj_description(c.oid, 'pg_class'), ''), 500)`
)

func (d *Driver) Objects(ctx context.Context, l *connect.Link, q string) ([]connect.Object, error) {
	c, err := d.conn(ctx, l)
	if err != nil {
		return nil, err
	}
	defer c.close(ctx)
	c.most = 0 // names only, and cut below
	if err := c.begin(ctx, reading, usualTime, left(ctx)); err != nil {
		return nil, fault(ctx, err, nil, "")
	}
	q = strings.ToValidUTF8(strings.ReplaceAll(q, "\x00", ""), "")
	s := &stmt{}
	s.text = `SELECT n.nspname || '.' || c.relname, ` + isTable + `::text, ` + about + `, ` + readable + `::text, ` + writable + `::text
  ` + relations + ` AND strpos(lower(n.nspname || '.' || c.relname), lower(` + s.param(&q) + `)) > 0
 ORDER BY n.nspname, c.relname LIMIT ` + s.number(connect.ObjectsMost)
	rows, err := c.run(ctx, s)
	if err != nil {
		return nil, fault(ctx, err, nil, "")
	}
	out := make([]connect.Object, len(rows))
	for i, r := range rows {
		out[i] = connect.Object{Object: *r[0], Kind: kind(r[1]), About: *r[2], Read: yes(r[3]), Write: yes(r[4])}
	}
	return out, nil
}

func kind(table *string) string {
	if yes(table) {
		return "table"
	}
	return "view"
}

// columnsQuery looks through domains to the type below; $1 is the relation.
const columnsQuery = `WITH RECURSIVE b AS (
  SELECT a.attnum, a.atttypid AS typ, a.atttypmod AS mod, a.attnotnull AS filled, false AS usual
    FROM pg_catalog.pg_attribute a WHERE a.attrelid = CAST($1::text AS oid) AND a.attnum > 0 AND NOT a.attisdropped
  UNION ALL
  SELECT b.attnum, t.typbasetype, CASE WHEN t.typtypmod <> -1 THEN t.typtypmod ELSE b.mod END,
         b.filled OR t.typnotnull, b.usual OR t.typdefault IS NOT NULL
    FROM b JOIN pg_catalog.pg_type t ON t.oid = b.typ WHERE t.typtype = 'd')
SELECT a.attnum::text, a.attname::text, coalesce(pg_catalog.col_description(a.attrelid, a.attnum), ''),
       pg_catalog.format_type(b.typ, b.mod), t.typname::text, tn.nspname::text, t.typtype::text, b.mod::text,
       (b.filled AND NOT b.usual AND NOT a.atthasdef AND a.attidentity = '')::text,
       (a.attidentity <> '' OR a.attgenerated <> '' OR coalesce(pg_catalog.pg_get_expr(ad.adbin, ad.adrelid) LIKE 'nextval(%', false))::text,
       b.filled::text,
       pg_catalog.has_column_privilege(a.attrelid, a.attnum, 'SELECT')::text,
       pg_catalog.has_column_privilege(a.attrelid, a.attnum, 'INSERT')::text,
       pg_catalog.has_column_privilege(a.attrelid, a.attnum, 'UPDATE')::text
  FROM b JOIN pg_catalog.pg_attribute a ON a.attrelid = CAST($1::text AS oid) AND a.attnum = b.attnum
  JOIN pg_catalog.pg_type t ON t.oid = b.typ AND t.typtype <> 'd'
  JOIN pg_catalog.pg_namespace tn ON tn.oid = t.typnamespace
  LEFT JOIN pg_catalog.pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
 ORDER BY a.attnum`

const enumsQuery = `SELECT a.attnum::text, e.enumlabel::text
  FROM pg_catalog.pg_attribute a
  JOIN LATERAL (WITH RECURSIVE d AS (SELECT a.atttypid AS typ
      UNION ALL SELECT t.typbasetype FROM d JOIN pg_catalog.pg_type t ON t.oid = d.typ WHERE t.typtype = 'd')
    SELECT d.typ FROM d) x ON true
  JOIN pg_catalog.pg_enum e ON e.enumtypid = x.typ
 WHERE a.attrelid = CAST($1::text AS oid) AND a.attnum > 0 AND NOT a.attisdropped
 ORDER BY a.attnum, e.enumsortorder`

// uniquesQuery gives one line for each column of a unique index, the primary
// key first; a column of it without a number is an expression.
const uniquesQuery = `SELECT ic.relname::text, (i.indpred IS NULL AND i.indisvalid AND (i.indisprimary OR i.indimmediate))::text, coalesce(a.attname::text, '')
  FROM pg_catalog.pg_index i JOIN pg_catalog.pg_class ic ON ic.oid = i.indexrelid
  JOIN LATERAL unnest(i.indkey::int2[]) WITH ORDINALITY k(num, pos) ON k.pos <= i.indnkeyatts
  LEFT JOIN pg_catalog.pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.num AND k.num > 0
 WHERE i.indrelid = CAST($1::text AS oid) AND i.indisunique
 ORDER BY i.indisprimary DESC, i.indnkeyatts, i.indexrelid, k.pos`

const rulesQuery = `SELECT o.conname::text, coalesce(a.attname::text, ''), CASE WHEN o.contype = 'c' THEN pg_catalog.pg_get_constraintdef(o.oid) ELSE '' END
  FROM pg_catalog.pg_constraint o
  JOIN LATERAL unnest(o.conkey) WITH ORDINALITY k(num, pos) ON true
  LEFT JOIN pg_catalog.pg_attribute a ON a.attrelid = o.conrelid AND a.attnum = k.num
 WHERE o.conrelid = CAST($1::text AS oid) AND o.contype IN ('c','f','x')
 ORDER BY o.conname, o.oid, k.pos`

const alongQuery = `WITH RECURSIVE g AS (
  SELECT o.conrelid AS rel FROM pg_catalog.pg_constraint o WHERE o.confrelid = CAST($1::text AS oid) AND o.contype = 'f' AND o.confdeltype = 'c'
  UNION
  SELECT o.conrelid FROM g JOIN pg_catalog.pg_constraint o ON o.confrelid = g.rel AND o.contype = 'f' AND o.confdeltype = 'c')
SELECT n.nspname || '.' || c.relname FROM g JOIN pg_catalog.pg_class c ON c.oid = g.rel
  JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace WHERE NOT c.relispartition ORDER BY 1 LIMIT 100`

func (d *Driver) Shape(ctx context.Context, l *connect.Link, object string) (*connect.Shape, error) {
	c, err := d.conn(ctx, l)
	if err != nil {
		return nil, err
	}
	defer c.close(ctx)
	if err := c.begin(ctx, reading, usualTime, left(ctx)); err != nil {
		return nil, fault(ctx, err, nil, "")
	}
	sh, err := c.shape(ctx, object)
	if err != nil {
		return nil, fault(ctx, err, nil, "")
	}
	return sh, nil
}

func (c *conn) shape(ctx context.Context, object string) (*connect.Shape, error) {
	if strings.ContainsRune(object, 0) {
		return nil, otherShape("")
	}
	s := &stmt{}
	s.text = `SELECT c.oid::text, n.nspname::text, c.relname::text, ` + isTable + `::text, ` + about + `, pg_catalog.has_table_privilege(c.oid, 'DELETE')::text
  ` + relations + ` AND n.nspname || '.' || c.relname = ` + s.param(&object) + ` LIMIT 2`
	rows, err := c.run(ctx, s)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, otherShape("")
	}
	r := rows[0]
	sh := &connect.Shape{Object: object, Schema: *r[1], Name: *r[2], Kind: kind(r[3]), About: *r[4]}
	table, remove := yes(r[3]), yes(r[5])

	// the same number for each of the next questions
	ask := func(text string) ([][]*string, error) {
		q := &stmt{text: text}
		q.param(r[0])
		return c.run(ctx, q)
	}
	cols, err := ask(columnsQuery)
	if err != nil {
		return nil, err
	}
	enums, err := ask(enumsQuery)
	if err != nil {
		return nil, err
	}
	uniques, err := ask(uniquesQuery)
	if err != nil {
		return nil, err
	}
	rules, err := ask(rulesQuery)
	if err != nil {
		return nil, err
	}
	along, err := ask(alongQuery)
	if err != nil {
		return nil, err
	}

	options := map[string][]string{}
	for _, e := range enums {
		options[*e[0]] = append(options[*e[0]], *e[1])
	}
	add, change := table, false
	sure := map[string]bool{} // columns that can be part of a key
	for _, x := range cols {
		if !yes(x[11]) {
			add = add && !yes(x[8]) // needed, but nobody here may see it
			continue
		}
		sc, ok := column(x, options[*x[0]])
		if !ok {
			sh.Left = append(sh.Left, connect.Left{Name: *x[1], Type: *x[3]})
			add = add && !yes(x[8])
			continue
		}
		sc.Add, sc.Change = sc.Add && table && yes(x[12]), sc.Change && table && yes(x[13])
		change = change || sc.Change
		add = add && (sc.Add || !sc.Found.Needed)
		sure[sc.Name] = yes(x[10]) && !strings.HasPrefix(sc.Cast[0], "float")
		sh.Columns = append(sh.Columns, sc)
	}
	if len(sh.Columns) == 0 {
		return nil, otherShape("")
	}

	good := map[string]bool{}
	for _, u := range uniques {
		sh.Rules = addRule(sh.Rules, *u[0], *u[2])
		if was, there := good[*u[0]]; !there || was {
			good[*u[0]] = yes(u[1]) && sure[*u[2]]
		}
	}
	for _, u := range sh.Rules { // the primary key stands first, then the shortest
		if good[u.Name] && table {
			sh.Key = u.Columns
			break
		}
	}
	for i, o := range rules {
		sh.Rules = addRule(sh.Rules, *o[0], *o[1])
		alone := (i == 0 || *rules[i-1][0] != *o[0]) && (i == len(rules)-1 || *rules[i+1][0] != *o[0])
		if list := listed(*o[2]); alone && len(list) > 0 {
			for j := range sh.Columns {
				if sc := &sh.Columns[j]; sc.Name == *o[1] && sc.Type == "text" && len(sc.Cast) == 1 && sc.Cast[0] != "uuid" {
					sc.Type, sc.Options = "choice", list
				}
			}
		}
	}
	for _, a := range along {
		sh.Along = append(sh.Along, *a[0])
	}

	sh.May = []string{"list"}
	if len(sh.Key) > 0 {
		sh.May = append(sh.May, "open")
		for _, m := range []struct {
			may bool
			as  string
		}{{add, "add"}, {change, "change"}, {remove, "remove"}} {
			if m.may {
				sh.May = append(sh.May, m.as)
			}
		}
	}
	return sh, nil
}

// addRule puts a column under the rule of this name; "" is an expression.
func addRule(rules []connect.ShapeRule, name, column string) []connect.ShapeRule {
	i := slices.IndexFunc(rules, func(r connect.ShapeRule) bool { return r.Name == name })
	if i < 0 {
		i = len(rules)
		rules = append(rules, connect.ShapeRule{Name: name, Columns: []string{}})
	}
	if column != "" && !slices.Contains(rules[i].Columns, column) {
		rules[i].Columns = append(rules[i].Columns, column)
	}
	return rules
}

// column reads one line of columnsQuery; not ok for a type nobody can fill in.
func column(x []*string, options []string) (connect.ShapeColumn, bool) {
	typ, base, schema := *x[3], *x[4], *x[5]
	c := connect.ShapeColumn{Name: *x[1], Label: strings.TrimSpace(*x[2]), Cast: []string{base},
		Found: connect.Found{Type: short(typ), Needed: yes(x[8]), Filled: yes(x[9])}}
	if c.Label == "" {
		c.Label = strings.TrimSpace(strings.ReplaceAll(c.Name, "_", " "))
	}
	c.Add, c.Change = !c.Found.Filled, !c.Found.Filled
	mod, _ := strconv.Atoi(*x[7])
	none := 0
	switch {
	case *x[6] == "e":
		c.Type, c.Cast, c.Options = "choice", []string{schema, base}, options
		return c, true
	case base == "citext":
		c.Type, c.Cast = "text", []string{schema, base}
		return c, true
	case schema != "pg_catalog":
		return c, false
	}
	switch base {
	case "int2":
		c.Type, c.Decimals, c.Least, c.Most = "number", &none, "-32768", "32767"
	case "int4":
		c.Type, c.Decimals, c.Least, c.Most = "number", &none, "-2147483648", "2147483647"
	case "int8":
		c.Type, c.Decimals, c.Least, c.Most = "number", &none, "-9223372036854775808", "9223372036854775807"
		c.Found.Exact = true
	case "numeric":
		c.Type, c.Found.Exact = "number", true
		if mod >= 4 {
			digits, dec := (mod-4)>>16&0xffff, ((mod-4)&0x7ff^1024)-1024
			c.Found.Exact = digits > 15
			c.Most = most(digits, dec)
			c.Least = "-" + c.Most
			if dec < 0 { // it rounds to tens or hundreds: read only
				dec, c.Add, c.Change = 0, false, false
			}
			c.Decimals = &dec
		}
	case "float4", "float8":
		c.Type, c.Add, c.Change = "number", false, false
	case "text", "uuid":
		c.Type = "text"
	case "varchar", "bpchar":
		c.Type = "text"
		if base == "varchar" {
			c.Cast = []string{"text"}
		}
		if mod >= 4 {
			c.Found.Max = mod - 4
		}
	case "bool":
		c.Type = "yesno"
	case "date":
		c.Type = "date"
	case "timestamp", "timestamptz":
		c.Type, c.Found.Zone = "time", base == "timestamptz"
	default:
		return c, false
	}
	return c, true
}

// most is the largest number of a numeric(digits, dec).
func most(digits, dec int) string {
	switch {
	case dec <= 0:
		return strings.Repeat("9", digits) + strings.Repeat("0", -dec)
	case digits > dec:
		return strings.Repeat("9", digits-dec) + "." + strings.Repeat("9", dec)
	}
	return "0." + strings.Repeat("0", dec-digits) + strings.Repeat("9", digits)
}

// short is the name of a type as people write it.
func short(typ string) string {
	if a, b, ok := strings.Cut(typ, " with time zone"); ok {
		return strings.Replace(a, "timestamp", "timestamptz", 1) + b
	}
	return strings.NewReplacer(" without time zone", "", "character varying", "varchar", "character(", "char(").Replace(typ)
}

var (
	listForm = regexp.MustCompile(`^CHECK \(\(+(?:"(?:[^"]|"")+"|[a-z0-9_]+)\)?(?:::text)? = ANY \(+ARRAY\[(.+?)\]\)?(?:::text\[\])?\)+$`)
	itemForm = regexp.MustCompile(`^'((?:[^']|'')*)'::(?:text|bpchar|character varying)(?:, |$)`)
)

// listed reads the values of CHECK (x IN ('a', 'b')) as the catalogue writes
// it; none when the check says anything else.
func listed(check string) []string {
	m := listForm.FindStringSubmatch(check)
	if m == nil {
		return nil
	}
	var out []string
	for rest := m[1]; rest != ""; {
		i := itemForm.FindStringSubmatch(rest)
		if i == nil {
			return nil
		}
		out = append(out, strings.ReplaceAll(i[1], "''", "'"))
		rest = rest[len(i[0]):]
	}
	return out
}
