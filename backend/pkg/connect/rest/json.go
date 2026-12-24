package rest

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// record is one object of an answer. Numbers in it keep their text.
type record map[string]any

func decode(body []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, otherShape("no JSON")
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, otherShape("no JSON")
	}
	return v, nil
}

func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, &mistake{"a body that cannot be written"}
	}
	return bytes.TrimSpace(b.Bytes()), nil
}

// at follows a way through the names of objects. there is false when a name is
// missing or nothing stands on the way; anything but an object there is an error.
func at(v any, way []string) (found any, there bool, err error) {
	for _, name := range way {
		if v == nil {
			return nil, false, nil
		}
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false, otherShape(strings.Join(way, "."))
		}
		if v, ok = m[name]; !ok {
			return nil, false, nil
		}
	}
	return v, true, nil
}

// put stores a value at the end of a way and makes the objects before it.
func put(m map[string]any, way []string, v any) error {
	if len(way) == 0 {
		return otherShape("")
	}
	for _, name := range way[:len(way)-1] {
		switch next := m[name].(type) {
		case map[string]any:
			m = next
		case nil:
			made := map[string]any{}
			m[name] = made
			m = made
		default:
			return otherShape(strings.Join(way, "."))
		}
	}
	m[way[len(way)-1]] = v
	return nil
}

func clone(v any) any {
	switch v := v.(type) {
	case map[string]any:
		c := make(map[string]any, len(v))
		for k, x := range v {
			c[k] = clone(x)
		}
		return c
	case []any:
		c := make([]any, len(v))
		for i, x := range v {
			c[i] = clone(x)
		}
		return c
	}
	return v
}

// scalar is a single value as it stands; not ok for an object or a list.
func scalar(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		if v {
			return "true", true
		}
		return "false", true
	}
	return "", false
}

// cell is the value of a column in the one form of connect. What does not fit
// its type passes as it stands, "" of other types than text is no value. An
// object or a list is an error: closed columns may stand in it.
func (r record) cell(c *connect.Column) (*string, error) {
	v, there, err := at(map[string]any(r), c.At)
	if err != nil || !there || v == nil {
		return nil, err
	}
	s, ok := scalar(v)
	if !ok {
		return nil, otherShape(c.Key)
	}
	switch c.Type {
	case "text", "choice":
		return &s, nil
	case "number", "money":
		if n, ok := connect.Number(s); ok {
			s = n
		}
	case "time":
		if t, ok := connect.Canon(c.Type, c.Found.Zone, s); ok {
			s = t
		}
	}
	if s == "" {
		return nil, nil
	}
	return &s, nil
}

// give turns a value into what goes out. The code says what is wrong with it.
func give(c *connect.Column, v *string) (any, string) {
	if v == nil {
		return nil, ""
	}
	if n := c.Found.Max; n > 0 && utf8.RuneCountInString(*v) > n {
		return nil, "too-long"
	}
	if _, ok := connect.Canon(c.Type, c.Found.Zone, *v); !ok || !utf8.ValidString(*v) {
		return nil, "wrong-form"
	}
	as := c.Found.Type
	if as == "" {
		switch c.Type {
		case "number", "money":
			as = "number"
		case "yesno":
			as = "boolean"
		}
	}
	switch as {
	case "number", "integer":
		n, ok := connect.Number(*v)
		if !ok {
			return nil, "wrong-form"
		}
		return json.Number(n), ""
	case "boolean":
		if *v != "true" && *v != "false" {
			return nil, "wrong-form"
		}
		return *v == "true", ""
	}
	return *v, ""
}

// ---- Conditions, on a record ----

func tests(list []connect.Test) connect.All {
	all := make(connect.All, len(list))
	for i, x := range list {
		all[i] = x
	}
	return all
}

// fits tests a record. Every part is looked at, so that a mistake in a
// condition shows with the first record and not with some.
func fits(t *connect.Table, r record, c connect.Cond) (bool, error) {
	switch c := c.(type) {
	case connect.Test:
		col := t.Column(c.Column)
		if col == nil {
			return false, &mistake{"a test of a column that is not there"}
		}
		v, err := r.cell(col)
		if err != nil {
			return false, err
		}
		return holds(col, v, c)
	case connect.All:
		yes := true
		for _, x := range c {
			ok, err := fits(t, r, x)
			if err != nil {
				return false, err
			}
			yes = yes && ok
		}
		return yes, nil
	case connect.Any:
		yes := false
		for _, x := range c {
			ok, err := fits(t, r, x)
			if err != nil {
				return false, err
			}
			yes = yes || ok
		}
		return yes, nil
	}
	return false, &mistake{"a condition that says nothing"}
}

func holds(c *connect.Column, v *string, q connect.Test) (bool, error) {
	want := 1
	switch q.Op {
	case "empty":
		return v == nil, nil
	case "filled":
		return v != nil, nil
	case "in":
		want = len(q.Values)
	}
	if len(q.Values) != want {
		return false, &mistake{"a test with a wrong number of values"}
	}
	switch q.Op {
	case "eq":
		return v != nil && same(c, *v, q.Values[0]), nil
	case "ne":
		return v == nil || !same(c, *v, q.Values[0]), nil
	case "in":
		for _, x := range q.Values {
			if v != nil && same(c, *v, x) {
				return true, nil
			}
		}
		return false, nil
	case "contains":
		return v != nil && strings.Contains(strings.ToLower(*v), strings.ToLower(q.Values[0])), nil
	case "gt", "gte", "lt", "lte":
		b, ok := connect.Canon(c.Type, c.Found.Zone, q.Values[0])
		if !ok || c.Type != "number" && c.Type != "money" && c.Type != "date" && c.Type != "time" {
			return false, &mistake{"an order the column does not have"}
		}
		if v == nil {
			return false, nil
		}
		a, ok := connect.Canon(c.Type, c.Found.Zone, *v)
		if !ok {
			return false, nil
		}
		switch d := connect.Compare(c.Type, a, b); q.Op {
		case "gt":
			return d > 0, nil
		case "gte":
			return d >= 0, nil
		case "lt":
			return d < 0, nil
		default:
			return d <= 0, nil
		}
	}
	return false, &mistake{"an unknown test"}
}

// same compares two values by the type of their column.
func same(c *connect.Column, a, b string) bool {
	x, ok := connect.Canon(c.Type, c.Found.Zone, a)
	y, ok2 := connect.Canon(c.Type, c.Found.Zone, b)
	if ok && ok2 {
		return x == y
	}
	return a == b
}

// row puts a record into a Row with these columns. key is what it was asked
// with, for a record that does not tell its own; nil = it has to.
func (r record) row(t *connect.Table, columns []string, etag string, key []string) (*connect.Row, error) {
	out := &connect.Row{Cells: make(map[string]*string, len(columns)), Etag: etag}
	for _, k := range columns {
		c := t.Column(k)
		if c == nil {
			return nil, &mistake{"a column that is not there"}
		}
		v, err := r.cell(c)
		if err != nil {
			return nil, err
		}
		out.Cells[k] = v
	}
	for i, k := range t.ID {
		c := t.Column(k)
		if c == nil {
			return nil, &mistake{"a key that is not there"}
		}
		v, err := r.cell(c)
		if err != nil {
			return nil, err
		}
		if v == nil && key != nil {
			v = &key[i]
		}
		if v == nil {
			return nil, otherShape(k)
		}
		out.Key = append(out.Key, *v)
	}
	return out, nil
}
