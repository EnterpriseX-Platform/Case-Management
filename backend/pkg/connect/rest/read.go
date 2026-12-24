package rest

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// good: the status is one the operation counts as a yes.
func good(c *connect.Call, status int) bool {
	if len(c.Good) == 0 {
		return status >= 200 && status <= 299
	}
	return slices.Contains(c.Good, status)
}

// agrees reads the yes of systems that answer 200 and mean no.
func agrees(c *connect.Call, body any) bool {
	if c.Yes == nil {
		return true
	}
	v, _, err := at(body, c.Yes.At)
	s, ok := scalar(v)
	return err == nil && ok && slices.Contains(c.Yes.Is, s)
}

// readFault is what a status means that is not good.
func readFault(a *answer) error {
	f := &connect.Fault{Kind: connect.Broken, Code: "other-shape", Detail: a.detail()}
	switch {
	case a.status == 401 || a.status == 403:
		f.Code = "sign-in"
	case a.status == 408:
		f.Kind, f.Code = connect.Slow, ""
	case a.status == 429:
		f.Kind, f.Code = connect.Busy, ""
	case a.status >= 500:
		f.Kind, f.Code = connect.Down, ""
	}
	return f
}

func fixed(c *connect.Call) []pair {
	var out []pair
	for _, p := range c.Params {
		if p.Take == "fixed" {
			out = append(out, pair{p.Name, p.Value})
		}
	}
	return out
}

func noKey(string) (string, error) { return "", &mistake{"a key in the path of a list"} }

func (d *Driver) List(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Page, error) {
	switch {
	case a.Call == nil:
		return nil, &mistake{"a list without its call"}
	case a.Size < 1 || a.Page < 1:
		return nil, &mistake{"a page without a number or a size"}
	}
	b, err := base(l)
	if err != nil {
		return nil, err
	}
	query, none := fixed(a.Call), false
	if a.Call.Paging != "" {
		if query, none, err = paged(t, a); err != nil {
			return nil, err
		}
	}
	rules := connect.All{a.Rows, tests(a.Where)}
	if _, err := fits(t, record{}, rules); err != nil { // before anything is sent
		return nil, err
	}
	if none {
		return &connect.Page{Rows: []connect.Row{}, How: "exact"}, nil
	}
	u, err := address(b, a.Call.Path, noKey, query)
	if err != nil {
		return nil, err
	}
	res, err := d.get(ctx, l, b, u)
	if err != nil {
		return nil, err
	}
	if !good(a.Call, res.status) {
		return nil, readFault(res)
	}
	body, err := decode(res.body)
	if err != nil {
		return nil, err
	}
	if !agrees(a.Call, body) {
		return nil, otherShape(res.detail())
	}
	recs, err := records(body, a.Call.Rows)
	if err != nil {
		return nil, err
	}
	if a.Call.Paging == "" {
		return here(t, a, recs, rules)
	}

	p := &connect.Page{Rows: []connect.Row{}, How: "unknown", More: len(recs) >= a.Size}
	for _, r := range recs {
		ok, err := fits(t, r, rules)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, &connect.Fault{Kind: connect.Broken, Code: "rows-ignored"}
		}
		if err := add(p, t, r, a.Columns); err != nil {
			return nil, err
		}
	}
	if n, ok := total(body, a.Call.Total); ok {
		p.Total, p.How, p.More = n, "exact", n > a.Page*a.Size
	}
	cap10k(p)
	return p, nil
}

func add(p *connect.Page, t *connect.Table, r record, columns []string) error {
	row, err := r.row(t, columns, "", nil)
	if err == nil {
		p.Rows = append(p.Rows, *row)
	}
	return err
}

func cap10k(p *connect.Page) {
	if p.Total > connect.CountTo {
		p.Total, p.How = connect.CountTo, "over"
	}
}

func total(body any, way []string) (int, bool) {
	if len(way) == 0 {
		return 0, false
	}
	v, _, err := at(body, way)
	s, ok := scalar(v)
	if err != nil || !ok {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0
}

// records are the objects of the list at the end of a way; null is an empty one.
func records(body any, way []string) ([]record, error) {
	v, there, err := at(body, way)
	if err != nil {
		return nil, err
	}
	list, ok := v.([]any)
	if !ok && (v != nil || !there) {
		return nil, otherShape(strings.Join(way, "."))
	}
	out := make([]record, len(list))
	for i, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			return nil, otherShape(strings.Join(way, "."))
		}
		out[i] = m
	}
	return out, nil
}

// here does on the whole answer what the other side cannot: rules, filter,
// search, order, count and page.
func here(t *connect.Table, a *connect.Ask, recs []record, rules connect.Cond) (*connect.Page, error) {
	want := connect.All{rules, tests(a.Filter)}
	if a.Q != "" {
		if len(a.Find) == 0 {
			return nil, &mistake{"a search in no column"}
		}
		var hits connect.Any
		for _, k := range a.Find {
			hits = append(hits, connect.Test{Column: k, Op: "contains", Values: []string{a.Q}})
		}
		want = append(want, hits)
	}
	type sorted struct {
		r  record
		by []*string
	}
	var by []*connect.Column
	for _, k := range append([]string{a.Sort}, t.ID...) {
		if k == "" {
			continue
		}
		c := t.Column(k)
		if c == nil {
			return nil, &mistake{"an order by a column that is not there"}
		}
		by = append(by, c)
	}
	var in []sorted
	for _, r := range recs {
		ok, err := fits(t, r, want)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		s := sorted{r: r}
		for _, c := range by {
			v, err := r.cell(c)
			if err != nil {
				return nil, err
			}
			s.by = append(s.by, v)
		}
		in = append(in, s)
	}
	slices.SortStableFunc(in, func(x, y sorted) int {
		for i, c := range by {
			if n := first(c, x.by[i], y.by[i], a.Desc && i == 0 && a.Sort != ""); n != 0 {
				return n
			}
		}
		return 0
	})
	p := &connect.Page{Rows: []connect.Row{}, Total: len(in), How: "exact"}
	from := min((a.Page-1)*a.Size, len(in))
	to := min(from+a.Size, len(in))
	p.More = to < len(in)
	for _, s := range in[from:to] {
		if err := add(p, t, s.r, a.Columns); err != nil {
			return nil, err
		}
	}
	cap10k(p)
	return p, nil
}

// first orders two values; those that are missing stand last, both ways.
func first(c *connect.Column, a, b *string, desc bool) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	n := 0
	if c.Type == "text" || c.Type == "choice" {
		n = strings.Compare(strings.ToLower(*a), strings.ToLower(*b))
	} else {
		n = connect.Compare(c.Type, *a, *b)
	}
	if desc {
		return -n
	}
	return n
}

// ---- When the other side chooses the page ----

// paged works out the parameters. none: no row can fit, so nobody is asked.
func paged(t *connect.Table, a *connect.Ask) (query []pair, none bool, err error) {
	takes := func(what, column string) *connect.Param {
		for i := range a.Call.Params {
			if p := &a.Call.Params[i]; p.Take == what && p.Column == column {
				return p
			}
		}
		return nil
	}
	// what the person asked for has to reach the other side, or the pages lie
	for _, q := range a.Filter {
		var p *connect.Param
		switch q.Op {
		case "eq", "in":
			if p = takes("is", q.Column); p != nil && len(q.Values) > 1 && !p.Many {
				p = nil
			}
		case "gte":
			p = takes("from", q.Column)
		case "lte":
			p = takes("to", q.Column)
		}
		if p == nil {
			return nil, false, &mistake{"a filter this API has no parameter for"}
		}
	}
	if a.Q != "" && takes("q", "") == nil || a.Sort != "" && takes("sort", "") == nil {
		return nil, false, &mistake{"a search or an order this API has no parameter for"}
	}
	is, some := needs(t, connect.All{a.Rows, tests(a.Where), tests(a.Filter)})
	if !some {
		return nil, true, nil
	}
	for _, p := range a.Call.Params {
		v := ""
		switch p.Take {
		case "fixed":
			v = p.Value
		case "page":
			v = strconv.Itoa(a.Call.FirstPage + a.Page - 1)
		case "size":
			v = strconv.Itoa(a.Size)
		case "offset":
			v = strconv.Itoa((a.Page - 1) * a.Size)
		case "q":
			if v = a.Q; v == "" {
				continue
			}
		case "sort":
			if a.Sort == "" {
				continue
			}
			c := t.Column(a.Sort)
			if c == nil {
				return nil, false, &mistake{"an order by a column that is not there"}
			}
			v = strings.Join(c.At, ".")
		case "direction":
			if a.Sort == "" {
				continue
			}
			if v = "asc"; a.Desc {
				v = "desc"
			}
		case "is":
			vals, ok := is[p.Column]
			if !ok || len(vals) > 1 && !p.Many {
				continue // the rows are tested when they are here
			}
			v = strings.Join(vals, ",")
		case "from", "to":
			var ok bool
			if v, ok = bound(t, a, p.Take, p.Column); !ok {
				continue
			}
		default:
			return nil, false, &mistake{"a parameter that takes nothing"}
		}
		query = append(query, pair{p.Name, v})
	}
	return query, false, nil
}

// bound is the narrowest limit among the tests of a column.
func bound(t *connect.Table, a *connect.Ask, take, column string) (string, bool) {
	op, sign, v, found := "gte", 1, "", false
	if take == "to" {
		op, sign = "lte", -1
	}
	c := t.Column(column)
	for _, q := range slices.Concat(a.Where, a.Filter) {
		if c == nil || q.Column != column || q.Op != op || len(q.Values) != 1 {
			continue
		}
		if !found || connect.Compare(c.Type, q.Values[0], v)*sign > 0 {
			v, found = q.Values[0], true
		}
	}
	return v, found
}

// needs says for each column which values a row must have to fit; a column that
// is not named may have any. Never too narrow: what it cannot say it leaves out.
// Not ok when no row can fit.
func needs(t *connect.Table, c connect.Cond) (map[string][]string, bool) {
	both := map[string][]string{}
	switch c := c.(type) {
	case connect.Test:
		if c.Op == "eq" || c.Op == "in" {
			both[c.Column] = slices.Clone(c.Values)
			return both, len(c.Values) > 0
		}
	case connect.All:
		for _, x := range c {
			more, ok := needs(t, x)
			if !ok {
				return nil, false
			}
			for k, vals := range more {
				if was, there := both[k]; there {
					vals = slices.DeleteFunc(vals, func(v string) bool { return !has(t, k, was, v) })
				}
				if both[k] = vals; len(vals) == 0 {
					return nil, false
				}
			}
		}
	case connect.Any:
		one := true
		for _, x := range c {
			more, ok := needs(t, x)
			switch {
			case !ok:
				continue
			case one:
				both, one = more, false
				continue
			}
			for k, vals := range both {
				also, there := more[k]
				if !there {
					delete(both, k)
					continue
				}
				for _, v := range also {
					if !has(t, k, vals, v) {
						vals = append(vals, v)
					}
				}
				both[k] = vals
			}
		}
		return both, !one
	}
	return both, true
}

func has(t *connect.Table, column string, vals []string, v string) bool {
	c := t.Column(column)
	return slices.ContainsFunc(vals, func(x string) bool { return x == v || c != nil && same(c, x, v) })
}

// ---- One record ----

// keyed gives the values for {key} in a path.
func keyed(t *connect.Table, key []string) (func(string) (string, error), error) {
	if len(t.ID) == 0 || len(key) != len(t.ID) {
		return nil, &mistake{"a key with a wrong number of values"}
	}
	return func(name string) (string, error) {
		i := slices.Index(t.ID, name)
		if i < 0 {
			return "", &mistake{"a path that asks for more than the key"}
		}
		return key[i], nil
	}, nil
}

// find gets the record with this key.
func (d *Driver) find(ctx context.Context, l *connect.Link, b *url.URL, t *connect.Table, c *connect.Call, key []string) (record, string, error) {
	value, err := keyed(t, key)
	if err != nil {
		return nil, "", err
	}
	u, err := address(b, c.Path, value, fixed(c))
	if errors.Is(err, errKey) {
		return nil, "", gone()
	}
	if err != nil {
		return nil, "", err
	}
	res, err := d.get(ctx, l, b, u)
	if err != nil {
		return nil, "", err
	}
	if !good(c, res.status) {
		if res.status == 404 || res.status == 410 {
			return nil, "", gone()
		}
		return nil, "", readFault(res)
	}
	body, err := decode(res.body)
	if err != nil {
		return nil, "", err
	}
	if !agrees(c, body) {
		return nil, "", gone()
	}
	v, _, err := at(body, c.One)
	if err != nil {
		return nil, "", err
	}
	r, ok := v.(map[string]any)
	if !ok {
		if v == nil {
			return nil, "", gone()
		}
		return nil, "", otherShape(strings.Join(c.One, "."))
	}
	if ok, err := record(r).is(t, key); err != nil || !ok {
		if err == nil {
			err = &connect.Fault{Kind: connect.Broken, Code: "rows-ignored"}
		}
		return nil, "", err
	}
	tag := ""
	if c.Etag {
		tag = res.etag()
	}
	return r, tag, nil
}

// is: the record has this key. One that does not tell its key is believed.
func (r record) is(t *connect.Table, key []string) (bool, error) {
	for i, k := range t.ID {
		c := t.Column(k)
		if c == nil {
			return false, &mistake{"a key that is not there"}
		}
		v, err := r.cell(c)
		if err != nil {
			return false, err
		}
		if v != nil && !same(c, *v, key[i]) {
			return false, nil
		}
	}
	return true, nil
}

func (d *Driver) Open(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Row, error) {
	if a.Call == nil {
		return nil, &mistake{"a record without its call"}
	}
	b, err := base(l)
	if err != nil {
		return nil, err
	}
	rules := connect.All{a.Rows, tests(a.Where)}
	if _, err := fits(t, record{}, rules); err != nil {
		return nil, err
	}
	r, tag, err := d.find(ctx, l, b, t, a.Call, a.Key)
	if err != nil {
		return nil, err
	}
	ok, err := fits(t, r, rules)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, gone()
	}
	return r.row(t, a.Columns, tag, a.Key)
}
