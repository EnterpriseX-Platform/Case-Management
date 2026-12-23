package app

// The figures of a widget: plain measures over cases, figures calculated from
// two of them, targets, and groups with the same ones a period earlier.

import (
	"slices"
	"sort"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Calc is the agg of a measure calculated from two others of its widget.
const Calc = "calc"

var calcOps = map[string]bool{"percent": true, "divide": true, "minus": true, "plus": true}

// calculate works out one figure from two; nothing where it makes no sense.
func calculate(op string, a, b any) any {
	x, okA := num(a)
	y, okB := num(b)
	switch op {
	case "plus", "minus":
		if !okA && !okB {
			return nil
		}
		if op == "minus" {
			y = -y
		}
		return round(x + y)
	}
	if !okA || !okB || y == 0 {
		return nil
	}
	if op == "percent" {
		x *= 100
	}
	return round(x / y)
}

func measureNo(ms []store.Measure, id string) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(ms, func(m store.Measure) bool { return m.ID == id })
}

// evaluate works out every measure; rows gives the cases of a plain one.
func evaluate(ms []store.Measure, rows func(i int) []getter) []any {
	out := make([]any, len(ms))
	state := make([]int, len(ms)) // 1 being worked out, 2 done
	var at func(i int) any
	at = func(i int) any {
		if i < 0 || state[i] == 1 {
			return nil
		}
		if state[i] == 0 {
			state[i] = 1
			if m := ms[i]; m.Agg == Calc {
				out[i] = calculate(m.Op, at(measureNo(ms, m.A)), at(measureNo(ms, m.B)))
			} else {
				out[i] = aggregate(m, rows(i))
			}
			state[i] = 2
		}
		return out[i]
	}
	for i := range ms {
		at(i)
	}
	return out
}

// plainOf lists the plain measures a measure is made of: itself, or those it
// is calculated from.
func plainOf(ms []store.Measure, i int) []int {
	var out []int
	seen := map[int]bool{}
	var walk func(i int)
	walk = func(i int) {
		if i < 0 || i >= len(ms) || seen[i] {
			return
		}
		seen[i] = true
		if ms[i].Agg != Calc {
			out = append(out, i)
			return
		}
		walk(measureNo(ms, ms[i].A))
		walk(measureNo(ms, ms[i].B))
	}
	walk(i)
	return out
}

// shown lists the measures people see (all when every one is hidden).
func shown(ms []store.Measure) []int {
	var out, all []int
	for i, m := range ms {
		all = append(all, i)
		if !m.Hide {
			out = append(out, i)
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

func goalOf(ms []store.Measure, vals []any, i int) any {
	if n := measureNo(ms, ms[i].GoalFrom); n >= 0 {
		return vals[n]
	}
	if ms[i].Goal != nil {
		return *ms[i].Goal
	}
	return nil
}

func hasGoal(m store.Measure) bool { return m.Goal != nil || m.GoalFrom != "" }

func formatOf(m store.Measure) string {
	if m.Agg == Calc && m.Op == "percent" {
		return "percent"
	}
	return ""
}

// Column says what a column of a table holds; of key figures, what a row holds.
type Column struct {
	Measure int    `json:"measure"`
	Kind    string `json:"kind,omitempty"`   // "" the figure | prev the same one earlier | goal its target
	Format  string `json:"format,omitempty"` // percent
	Goal    any    `json:"goal,omitempty"`   // key figures: the target
}

// place finds the group of a row for a measure; ok is false for a row that
// has none, or that is of another case type or period.
func place(w store.Widget, m store.Measure, g getter, names dashNames) (string, bool) {
	if m.Process != "" && g("processKey") != m.Process || m.DateField != "" && g(inPeriodOf+m.DateField) != true {
		return "", false
	}
	if w.GroupBy == "" {
		return "All", true
	}
	by := firstNonEmpty(m.GroupBy, w.GroupBy)
	v := g(by)
	if _, unit := timeField(by); unit != "" {
		if v == nil {
			return "", false // no date: no place on a timeline
		}
		return groupKey(v), true
	}
	return names.of(g, by), true
}

type grouped struct {
	order []string // as they came
	size  map[string]int
	rows  map[string][][]getter // group -> measure -> cases
}

func groupRows(gets []getter, w store.Widget, names dashNames) *grouped {
	out := &grouped{size: map[string]int{}, rows: map[string][][]getter{}}
	for _, g := range gets {
		for i, m := range w.Measures {
			if m.Agg == Calc {
				continue
			}
			k, ok := place(w, m, g, names)
			if !ok {
				continue
			}
			if out.rows[k] == nil {
				out.rows[k] = make([][]getter, len(w.Measures))
				out.order = append(out.order, k)
			}
			out.size[k]++
			out.rows[k][i] = append(out.rows[k][i], g)
		}
	}
	return out
}

func (gr *grouped) values(ms []store.Measure, k string) []any {
	rows := gr.rows[k]
	return evaluate(ms, func(i int) []getter {
		if rows == nil {
			return nil
		}
		return rows[i]
	})
}

// groupTable groups rows by w.GroupBy (and w.SplitBy) and computes measures.
// before are the rows of an earlier period (nil: none); move brings their
// place on a timeline to the one it is compared with.
func groupTable(gets, before []getter, was string, move func(string) string, w store.Widget, note string, names dashNames) *Result {
	if len(w.Measures) == 0 {
		w.Measures = []store.Measure{{Label: "Cases", Agg: "count"}}
	}
	ms := w.Measures
	cur := groupRows(gets, w, names)
	order := cur.order
	var prev *grouped
	if was != "" && w.SplitBy == "" {
		p := groupRows(before, w, names)
		prev = &grouped{size: p.size, rows: map[string][][]getter{}}
		for _, k := range p.order {
			to := move(k)
			if prev.rows[to] == nil {
				prev.rows[to] = p.rows[k]
			} else { // two days that fall on one
				for i := range ms {
					prev.rows[to][i] = append(prev.rows[to][i], p.rows[k][i]...)
				}
			}
			if cur.rows[to] == nil && !slices.Contains(order, to) {
				order = append(order, to)
			}
		}
	}
	if w.GroupBy == "" {
		order = []string{"All"}
	}
	see := shown(ms)
	vals := map[string][]any{}
	for _, k := range order {
		vals[k] = cur.values(ms, k)
	}
	_, unit := timeField(w.GroupBy)
	switch {
	case unit != "":
		sort.Strings(order)
		order = everyPeriod(order, unit)
	case w.Sort == "name":
		sort.Strings(order)
	default:
		sort.SliceStable(order, func(i, j int) bool {
			a, okA := num(vals[order[i]][see[0]])
			b, okB := num(vals[order[j]][see[0]])
			if okA != okB {
				return okA
			}
			if a != b {
				return a > b
			}
			return cur.size[order[i]] > cur.size[order[j]]
		})
	}
	limit := w.Limit
	if limit <= 0 {
		limit = 50
	}
	r := &Result{Columns: []string{w.GroupBy}, Note: note}
	if unit == "" && len(order) > limit {
		order = order[:limit]
	}
	if w.SplitBy != "" && w.GroupBy != "" {
		return splitTable(r, cur, order, w, see[0], names)
	}
	add := func(i int, kind, label string) {
		r.Columns = append(r.Columns, label)
		r.Cols = append(r.Cols, Column{Measure: i, Kind: kind, Format: formatOf(ms[i])})
	}
	for _, i := range see {
		add(i, "", ms[i].Label)
	}
	if prev != nil {
		for _, i := range see {
			add(i, "prev", ms[i].Label+" · "+was)
		}
	}
	for _, i := range see {
		if hasGoal(ms[i]) {
			add(i, "goal", "Target · "+ms[i].Label)
		}
	}
	for _, k := range order {
		now := vals[k]
		if now == nil { // a quiet month
			now = cur.values(ms, k)
		}
		var then []any
		if prev != nil {
			then = prev.values(ms, k)
		}
		row := []any{k}
		for _, c := range r.Cols {
			switch c.Kind {
			case "prev":
				row = append(row, then[c.Measure])
			case "goal":
				row = append(row, goalOf(ms, now, c.Measure))
			default:
				row = append(row, now[c.Measure])
			}
		}
		r.Rows = append(r.Rows, row)
	}
	return r
}

// splitTable has one column per value of w.SplitBy, all of one measure.
func splitTable(r *Result, cur *grouped, order []string, w store.Widget, no int, names dashNames) *Result {
	of := map[string]map[string][][]getter{}
	var cols []string
	for _, k := range order {
		of[k] = map[string][][]getter{}
		for i, rows := range cur.rows[k] {
			for _, g := range rows {
				v := names.of(g, w.SplitBy)
				if of[k][v] == nil {
					of[k][v] = make([][]getter, len(w.Measures))
					if !slices.Contains(cols, v) {
						cols = append(cols, v)
					}
				}
				of[k][v][i] = append(of[k][v][i], g)
			}
		}
	}
	sort.Strings(cols)
	r.Columns = append(r.Columns, cols...)
	for range cols {
		r.Cols = append(r.Cols, Column{Measure: no, Format: formatOf(w.Measures[no])})
	}
	for _, k := range order {
		row := []any{k}
		for _, v := range cols {
			row = append(row, (&grouped{rows: of[k]}).values(w.Measures, v)[no])
		}
		r.Rows = append(r.Rows, row)
	}
	return r
}
