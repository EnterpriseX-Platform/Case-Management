package rest

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

const (
	sampleDeep    = 6   // names on the way to a list or a column
	sampleColumns = 200 // and lists
)

// Sample calls an API nobody has described yet, always with GET.
func (d *Driver) Sample(ctx context.Context, l *connect.Link, t *connect.Try) (*connect.Sample, error) {
	b, err := base(l)
	if err != nil {
		return nil, err
	}
	var query []pair
	for _, p := range t.Params {
		query = append(query, pair{p.Name, p.Value})
	}
	var u *url.URL
	if u, err = address(b, t.Path, noKey, query); err != nil {
		return nil, err
	}
	start := time.Now()
	a, err := d.get(ctx, l, b, u)
	if err != nil {
		return nil, err
	}
	s := &connect.Sample{Status: a.status, MS: int(time.Since(start).Milliseconds())}
	if a.status < 200 || a.status > 299 {
		return s, nil
	}
	body, err := decode(a.body)
	if err != nil {
		return nil, err
	}
	s.Etag = a.etag() != ""
	s.Lists = lists(body, nil)
	if s.At = t.At; !t.Chosen {
		s.At = nil
		if len(s.Lists) > 0 {
			s.At = slices.MaxFunc(s.Lists, func(x, y connect.SampleList) int { return x.Count - y.Count }).At
		}
	}
	v, _, err := at(body, s.At)
	if err != nil {
		return nil, err
	}
	var recs []record
	switch v := v.(type) {
	case map[string]any:
		recs = []record{v}
	case []any:
		if recs, err = records(v, nil); err != nil {
			return nil, err
		}
	}
	recs = recs[:min(len(recs), connect.SampleRows)]
	s.Columns = columns(recs)
	for _, r := range recs {
		row := make([]*string, len(s.Columns))
		for i := range s.Columns {
			if row[i], err = r.cell(&s.Columns[i]); err != nil {
				return nil, err
			}
		}
		s.Rows = append(s.Rows, row)
	}
	return s, nil
}

// lists are all lists of objects in an answer, those of the same place together.
func lists(v any, way []string) []connect.SampleList {
	switch v := v.(type) {
	case []any:
		if len(v) == 0 {
			return nil
		}
		if _, ok := v[0].(map[string]any); ok {
			return []connect.SampleList{{At: slices.Concat([]string{}, way), Count: len(v)}}
		}
	case map[string]any:
		if len(way) >= sampleDeep {
			return nil
		}
		var out []connect.SampleList
		for _, name := range names(v) {
			if out = append(out, lists(v[name], slices.Concat(way, []string{name}))...); len(out) >= sampleColumns {
				break
			}
		}
		return out
	}
	return nil
}

func names(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for name := range m {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// columns are the single values of all records, with the type they all agree
// on. A name that is a value here and an object there is left out, with all
// below it.
func columns(recs []record) []connect.Column {
	type seen struct {
		way   []string
		vals  []any
		above bool // has been an object
		ends  bool // has been a value or a list
		list  bool
	}
	var order []*seen
	known := map[string]*seen{}
	var walk func(m map[string]any, way []string)
	walk = func(m map[string]any, way []string) {
		for _, name := range names(m) {
			to := slices.Concat(way, []string{name})
			id := strings.Join(to, "\x00")
			s := known[id]
			if s == nil && len(order) < 2*sampleColumns {
				s = &seen{way: to}
				known[id] = s
				order = append(order, s)
			}
			if s == nil {
				continue
			}
			switch v := m[name].(type) {
			case map[string]any:
				if s.above = true; len(to) < sampleDeep {
					walk(v, to)
				}
			case []any:
				s.ends, s.list = true, true
			case nil:
			default:
				s.ends, s.vals = true, append(s.vals, v)
			}
		}
	}
	for _, r := range recs {
		walk(r, nil)
	}
	var out []connect.Column
	for _, s := range order {
		bad := s.above || s.list
		for i := 1; i < len(s.way); i++ {
			bad = bad || known[strings.Join(s.way[:i], "\x00")].ends
		}
		if bad || len(out) >= sampleColumns {
			continue
		}
		c := connect.Column{At: s.way}
		c.Type, c.Found = kindOf(s.vals)
		out = append(out, c)
	}
	return out
}

// kindOf tells the type from the values, as far as it can: text when they do
// not agree, or when there is none.
func kindOf(vals []any) (string, connect.Found) {
	all := func(ok func(v any) bool) bool {
		return len(vals) > 0 && !slices.ContainsFunc(vals, func(v any) bool { return !ok(v) })
	}
	form := func(typ string, zone bool) bool {
		some := false
		return all(func(v any) bool {
			s, ok := v.(string)
			if s == "" {
				return ok
			}
			some = true
			_, fits := connect.Canon(typ, zone, s)
			return fits
		}) && some
	}
	switch {
	case all(func(v any) bool { _, ok := v.(json.Number); return ok }):
		exact := slices.ContainsFunc(vals, func(v any) bool {
			n, _ := v.(json.Number)
			digits := strings.Map(func(r rune) rune {
				if r < '0' || r > '9' {
					return -1
				}
				return r
			}, n.String())
			return len(strings.TrimLeft(digits, "0")) > 15
		})
		return "number", connect.Found{Type: "number", Exact: exact}
	case all(func(v any) bool { _, ok := v.(bool); return ok }):
		return "yesno", connect.Found{Type: "boolean"}
	case form("date", false):
		return "date", connect.Found{Type: "string"}
	case form("time", true):
		return "time", connect.Found{Type: "string", Zone: true}
	case form("time", false):
		return "time", connect.Found{Type: "string"}
	}
	return "text", connect.Found{Type: "string"}
}
