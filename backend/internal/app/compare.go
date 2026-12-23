package app

import (
	"context"
	"maps"
	"sort"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Two answers side by side: what differs between them, down to the row of a
// table. Used for points that were corrected and for the copies of a case.

// Change is one question that was answered differently.
type Change struct {
	Field store.DataField `json:"field"` // what is asked: its label, kind and choices
	Was   any             `json:"was,omitempty"`
	Now   any             `json:"now,omitempty"`
	Rows  []RowChange     `json:"rows,omitempty"` // of a table: only the rows that differ
	// Masked: it did change, but the person sees only the end of both values.
	Masked bool `json:"masked,omitempty"`
}

// RowChange is one row that was added, taken out or changed.
type RowChange struct {
	No    int      `json:"no"`   // from 1: where it stands now, or stood when it was taken out
	Kind  string   `json:"kind"` // added | removed | changed
	Name  string   `json:"name,omitempty"`
	Cells []Change `json:"cells"`
}

// shape is what a screen needs to show a value; who may see it stays here.
func shape(f store.DataField) store.DataField {
	return store.DataField{Key: f.Key, Label: f.Label, Type: f.Type, Options: f.Options}
}

func blank(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case bool:
		return !x // a box nobody ticked is the same as one that says no
	}
	return false
}

func sameValue(a, b any) bool { return blank(a) && blank(b) || asJSON(a) == asJSON(b) }

// changesOf lists what differs between two states of the data, in the order
// of the fields. Values must be plain JSON (see ownCopy).
func changesOf(defs []store.DataField, was, now map[string]any) []Change {
	out := []Change{}
	for _, d := range defs {
		a, b := was[d.Key], now[d.Key]
		if sameValue(a, b) {
			continue
		}
		c := Change{Field: shape(d), Was: a, Now: b}
		if len(d.Columns) > 0 {
			ra, oka := tableRows(a)
			rb, okb := tableRows(b)
			if oka && okb {
				c.Was, c.Now, c.Rows = nil, nil, rowChanges(d.Columns, ra, rb)
				if len(c.Rows) == 0 { // the same rows in another order
					continue
				}
			}
		}
		out = append(out, c)
	}
	return out
}

func tableRows(v any) ([]map[string]any, bool) {
	if v == nil {
		return nil, true
	}
	l, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]map[string]any, 0, len(l))
	for _, x := range l {
		r, ok := x.(map[string]any)
		if !ok {
			return nil, false
		}
		out = append(out, r)
	}
	return out, true
}

// pairRows says where each old row stands now (-1: it is gone). Rows have no
// number of their own, so the same content comes first, then the row that has
// the most in common, then the place it stands in.
func pairRows(cols []store.DataField, was, now []map[string]any) []int {
	to := make([]int, len(was))
	used := make([]bool, len(now))
	for i := range to {
		to[i] = -1
	}
	take := func(i, j int) { to[i], used[j] = j, true }
	text := make([]string, len(now))
	for j, r := range now {
		text[j] = asJSON(r)
	}
	for i, r := range was {
		x, best := asJSON(r), -1
		for j := range now {
			if !used[j] && text[j] == x && (best < 0 || absInt(j-i) < absInt(best-i)) {
				best = j
			}
		}
		if best >= 0 {
			take(i, best)
		}
	}
	type pair struct{ i, j, like int }
	var ps []pair
	for i, r := range was {
		for j, n := range now {
			if to[i] >= 0 || used[j] {
				continue
			}
			like := 0
			for _, c := range cols {
				if blank(r[c.Key]) || !sameValue(r[c.Key], n[c.Key]) {
					continue
				}
				if like++; c.Type == "text" || c.Type == "textarea" || c.Type == "longtext" {
					like += 2 // a name says more about a row than a number that happens to be the same
				}
			}
			if like > 0 {
				ps = append(ps, pair{i, j, like})
			}
		}
	}
	sort.SliceStable(ps, func(a, b int) bool {
		if ps[a].like != ps[b].like {
			return ps[a].like > ps[b].like
		}
		return absInt(ps[a].i-ps[a].j) < absInt(ps[b].i-ps[b].j)
	})
	for _, p := range ps {
		if to[p.i] < 0 && !used[p.j] {
			take(p.i, p.j)
		}
	}
	if len(was) == len(now) { // as many as before: what is left was written anew in its place
		for i := range was {
			if to[i] < 0 && !used[i] {
				take(i, i)
			}
		}
	}
	return to
}

func absInt(n int) int { return max(n, -n) }

func rowChanges(cols []store.DataField, was, now []map[string]any) []RowChange {
	to := pairRows(cols, was, now)
	from := map[int]int{}
	for i, j := range to {
		if j >= 0 {
			from[j] = i
		}
	}
	out := []RowChange{}
	for j, r := range now {
		i, old := from[j]
		if !old {
			out = append(out, RowChange{No: j + 1, Kind: "added", Name: rowName(cols, r), Cells: changesOf(cols, nil, r)})
			continue
		}
		if cs := changesOf(cols, was[i], r); len(cs) > 0 {
			out = append(out, RowChange{No: j + 1, Kind: "changed", Name: firstNonEmpty(rowName(cols, r), rowName(cols, was[i])), Cells: cs})
		}
	}
	for i, r := range was {
		if to[i] < 0 {
			out = append(out, RowChange{No: i + 1, Kind: "removed", Name: rowName(cols, r), Cells: changesOf(cols, r, nil)})
		}
	}
	return out
}

// rowName is what a row is called: its first text.
func rowName(cols []store.DataField, r map[string]any) string {
	for _, c := range cols {
		if s, ok := r[c.Key].(string); ok && strings.TrimSpace(s) != "" && (c.Type == "text" || c.Type == "textarea" || c.Type == "longtext") {
			return s
		}
	}
	return ""
}

// seenChanges leaves out what the person may not see and shortens what is
// masked for them. That a masked value changed is told, not how.
func seenChanges(cs []Change, fv FieldView) []Change {
	out := []Change{}
	for _, c := range cs {
		if fv.Hidden[c.Field.Key] {
			continue
		}
		if strings.HasSuffix(c.Field.Key, roundsField("")) { // the questions of a step done in rounds
			rows := c.Rows[:0:0]
			for _, r := range c.Rows {
				if r.Cells = seenChanges(r.Cells, fv); len(r.Cells) > 0 {
					rows = append(rows, r)
				}
			}
			if c.Rows = rows; len(rows) == 0 {
				continue
			}
		}
		if fv.Masked[c.Field.Key] {
			c.Masked = true
			if c.Rows != nil {
				c.Rows, c.Was, c.Now = nil, "••••", "••••"
			} else {
				c.Was, c.Now = maskIf(c.Was), maskIf(c.Now)
			}
		}
		out = append(out, c)
	}
	return out
}

// namedBoth gives fields the names of what two states hold from lists, but not
// of what the person does not see in full: a name tells as much as a code.
func (s *Service) namedBoth(ctx context.Context, c *store.Case, defs []store.DataField, fv FieldView, states ...map[string]any) []store.DataField {
	for _, vars := range states {
		open := maps.Clone(vars)
		maps.DeleteFunc(open, func(k string, _ any) bool { return fv.Hidden[k] || fv.Masked[k] })
		defs = s.NamedFields(ctx, c, open, defs)
	}
	return defs
}

func maskIf(v any) any {
	if blank(v) {
		return nil
	}
	return maskValue(v)
}
