package app

// The figures of a widget: plain measures over cases, figures calculated from
// two of them, targets, and groups with the same ones a period earlier.

import (
	"math"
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
		return x + y
	}
	if !okA || !okB || y == 0 {
		return nil
	}
	if op == "percent" {
		x *= 100
	}
	return x / y
}

func measureNo(ms []store.Measure, id string) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(ms, func(m store.Measure) bool { return m.ID == id })
}

// evaluate works out every measure; rows gives the cases of a plain one.
func evaluate(ms []store.Measure, rows func(i int) []getter) []any {
	out := exact(ms, rows)
	for i, m := range ms {
		out[i] = roundFigure(out[i], places(m))
	}
	return out
}

// exact is evaluate before rounding: a percentage of rounded figures would be off.
func exact(ms []store.Measure, rows func(i int) []getter) []any {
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
	Measure int `json:"measure"`
	// Kind: "" the figure | prev the same one earlier | diff, change since then
	// (a number, in %) | goal its target | share of the total, in % | total of
	// the row of a pivot
	Kind   string `json:"kind,omitempty"`
	Format string `json:"format,omitempty"` // percent
	Goal   any    `json:"goal,omitempty"`   // key figures: the target
	Money  bool   `json:"money,omitempty"`  // an amount, or worked out from some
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

// values are the exact figures of a group.
func (gr *grouped) values(ms []store.Measure, k string) []any {
	rows := gr.rows[k]
	return exact(ms, func(i int) []getter {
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
			if x, y := cur.size[order[i]], cur.size[order[j]]; x != y {
				return x > y
			}
			return order[i] < order[j] // always in the same order
		})
	}
	limit := w.Limit
	if limit <= 0 {
		limit = 50
	}
	r := &Result{Columns: []string{w.GroupBy}, Note: note}
	all := slices.Clone(order)
	if unit == "" && len(order) > limit {
		rest := order[limit:]
		order = slices.Clone(order[:limit])
		if w.Others {
			cur.join(OthersKey, rest)
			if prev != nil {
				prev.join(OthersKey, rest)
			}
			order = append(order, OthersKey)
			vals[OthersKey] = cur.values(ms, OthersKey)
		} else {
			r.More = len(rest)
		}
	}
	table := isTable(w)
	if table && (w.Total || w.TotalCol || w.Share) {
		cur.join(TotalKey, all)
		if prev != nil {
			prev.join(TotalKey, all)
		}
	}
	if w.SplitBy != "" && w.GroupBy != "" {
		return splitTable(r, cur, order, w, see[0], names)
	}
	add := func(i int, kind, label string) {
		c := Column{Measure: i, Kind: kind, Format: formatOf(ms[i])}
		if kind == "share" || kind == "change" {
			c.Format = "percent"
		}
		r.Columns, r.Cols = append(r.Columns, label), append(r.Cols, c)
	}
	for _, i := range see {
		add(i, "", ms[i].Label)
	}
	if prev != nil {
		for _, i := range see {
			add(i, "prev", ms[i].Label+" · "+was)
		}
		for _, i := range see {
			if table && w.Change {
				add(i, "diff", "Difference · "+ms[i].Label)
				if formatOf(ms[i]) == "" { // of percentages the difference says it
					add(i, "change", "Change · "+ms[i].Label)
				}
			}
		}
	}
	for _, i := range see {
		if hasGoal(ms[i]) {
			add(i, "goal", "Target · "+ms[i].Label)
		}
	}
	var whole []any
	if table && w.Share {
		whole = cur.values(ms, TotalKey)
		for _, i := range see {
			if additive(ms, i) {
				add(i, "share", "Share · "+ms[i].Label)
			}
		}
	}
	line := func(k string) []any {
		now := vals[k]
		if now == nil { // a quiet month, the total
			now = cur.values(ms, k)
		}
		var then []any
		if prev != nil {
			then = prev.values(ms, k)
		}
		row := []any{k}
		for _, c := range r.Cols {
			i := c.Measure
			switch c.Kind {
			case "prev":
				row = append(row, roundFigure(then[i], places(ms[i])))
			case "diff":
				row = append(row, roundFigure(calculate("minus", now[i], then[i]), places(ms[i])))
			case "change":
				row = append(row, changeOf(now[i], then[i]))
			case "goal":
				row = append(row, roundFigure(goalOf(ms, now, i), places(ms[i])))
			case "share":
				row = append(row, roundFigure(calculate("percent", now[i], whole[i]), 2))
			default:
				row = append(row, roundFigure(now[i], places(ms[i])))
			}
		}
		return row
	}
	for _, k := range order {
		r.Rows = append(r.Rows, line(k))
	}
	if table && w.Total && len(r.Rows) > 0 {
		r.Foot = line(TotalKey)
	}
	return r
}

// Keys of rows that are no group of their own.
const (
	OthersKey = "__others" // the groups over the limit, together
	TotalKey  = "__total"
)

// isTable reports whether a widget is read as rows and columns, where totals
// and shares have a place.
func isTable(w store.Widget) bool {
	return w.Type == "pivot" || w.Type == "chart" && w.Chart == "table"
}

// additive reports whether the figures of groups add up to the one of all: a
// share of an average says nothing.
func additive(ms []store.Measure, i int) bool {
	if i < 0 {
		return false
	}
	if m := ms[i]; m.Agg == Calc {
		return (m.Op == "plus" || m.Op == "minus") && additive(ms, measureNo(ms, m.A)) && additive(ms, measureNo(ms, m.B))
	}
	return ms[i].Agg == "count" || ms[i].Agg == "sum"
}

func changeOf(now, then any) any {
	a, okA := num(now)
	b, okB := num(then)
	if !okA || !okB || b == 0 {
		return nil
	}
	return roundFigure((a-b)/math.Abs(b)*100, 2)
}

// join puts the rows of several groups together as one more.
func (gr *grouped) join(as string, keys []string) {
	var out [][]getter
	for _, k := range keys {
		for i, rows := range gr.rows[k] {
			if out == nil {
				out = make([][]getter, len(gr.rows[k]))
			}
			out[i] = append(out[i], rows...)
		}
		gr.size[as] += gr.size[k]
	}
	gr.rows[as] = out
}

// splitTable has one column per value of w.SplitBy, all of one measure.
func splitTable(r *Result, cur *grouped, order []string, w store.Widget, no int, names dashNames) *Result {
	m, table := w.Measures[no], isTable(w)
	keys := order
	if table && w.Total {
		keys = append(slices.Clone(order), TotalKey)
	}
	of := map[string]map[string][][]getter{}
	var cols []string
	for _, k := range keys {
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
		r.Cols = append(r.Cols, Column{Measure: no, Format: formatOf(m)})
	}
	share := table && w.Share && additive(w.Measures, no)
	if table && w.TotalCol {
		r.Columns, r.Cols = append(r.Columns, "Total"), append(r.Cols, Column{Measure: no, Kind: "total", Format: formatOf(m)})
	}
	if share {
		r.Columns, r.Cols = append(r.Columns, "Share"), append(r.Cols, Column{Measure: no, Kind: "share", Format: "percent"})
	}
	line := func(k string) []any {
		row := []any{k}
		for _, v := range cols {
			row = append(row, roundFigure((&grouped{rows: of[k]}).values(w.Measures, v)[no], places(m)))
		}
		if table && w.TotalCol {
			row = append(row, roundFigure(cur.values(w.Measures, k)[no], places(m)))
		}
		if share {
			row = append(row, roundFigure(calculate("percent", cur.values(w.Measures, k)[no], cur.values(w.Measures, TotalKey)[no]), 2))
		}
		return row
	}
	for _, k := range order {
		r.Rows = append(r.Rows, line(k))
	}
	if table && w.Total && len(r.Rows) > 0 {
		r.Foot = line(TotalKey)
	}
	return r
}
