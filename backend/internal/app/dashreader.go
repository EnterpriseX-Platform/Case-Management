package app

// What the reader of a dashboard chooses while looking: values of the fields
// the builder marked as filters, a group the page is focused on, and count or
// amount on a chart. The screen sends it with every panel; a file is given it
// again and takes only what this dashboard offers.

import (
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// OpGroup keeps the cases of one group of a chart: Value is the group in
// words, as Query returned it.
const OpGroup = "group"

var filterOps = []string{"in", "gte", "lte", "contains"}

// workOnly are fields of a piece of work: panels about cases do not have them.
var workOnly = []string{"step", "assignee", "role", "sla", "lateDays", "urgency"}

// Switched is the panel as its reader chose to see it: every plain figure as
// the number ("count") or as the sum of the field the builder offered ("sum").
func Switched(w store.Widget, to string) store.Widget {
	if w.Switch == "" || to != "count" && to != "sum" {
		return w
	}
	w.Measures = slices.Clone(w.Measures)
	if len(w.Measures) == 0 {
		w.Measures = []store.Measure{{Agg: "count"}}
	}
	for i, m := range w.Measures {
		if m.Agg == Calc || m.Agg == to && (to == "count" || m.Field == w.Switch) {
			continue
		}
		m.Agg, m.Field, m.Goal, m.GoalFrom, m.Format = to, "", nil, "", nil
		if to == "sum" {
			m.Field = w.Switch
			for _, x := range w.Measures { // written like the amounts beside it
				if x.Field == w.Switch && x.Format != nil {
					m.Format = x.Format
				}
			}
		}
		w.Measures[i] = m
	}
	return w
}

// FirstChoices are the values a page starts with.
func FirstChoices(d *store.Dashboard) []store.ViewRule {
	var out []store.ViewRule
	for _, f := range d.Filters {
		out = append(out, f.First...)
	}
	return out
}

// readerRules checks what a reader chose against what the dashboard offers.
func readerRules(d *store.Dashboard, rules []store.ViewRule) error {
	for _, r := range rules {
		ok := slices.ContainsFunc(d.Filters, func(f store.ReaderFilter) bool { return f.Field == r.Field }) && contains(filterOps, r.Op)
		if r.Op == OpGroup { // a bar somebody pressed
			ok = slices.ContainsFunc(d.Widgets, func(w store.Widget) bool {
				return r.Field == w.GroupBy || r.Field == w.SplitBy || r.Field == "sla" && w.Type == "sla" ||
					slices.ContainsFunc(w.Measures, func(m store.Measure) bool { return m.GroupBy == r.Field })
			})
		}
		if !ok || r.Field == "" {
			return invalid("this dashboard does not offer the filter %q", strings.TrimPrefix(r.Field, "data."))
		}
	}
	return nil
}

func checkFilters(d *store.Dashboard) error {
	seen := map[string]bool{}
	for _, f := range d.Filters {
		if f.Field == "" {
			return invalid("choose the field of each filter for the reader")
		}
		if seen[f.Field] {
			return invalid("the field %q is a filter twice", strings.TrimPrefix(f.Field, "data."))
		}
		seen[f.Field] = true
		for _, r := range f.First {
			if r.Field != f.Field || !contains(filterOps, r.Op) {
				return invalid("the first value of the filter %q cannot be used", strings.TrimPrefix(f.Field, "data."))
			}
		}
	}
	return nil
}

// holds tests one rule of the page. A column of a table is asked of every row
// unless it is a number, where the rule is about the total.
func (p *pageFilter) holds(process string, r store.ViewRule, get getter) bool {
	table, col, inner := strings.Cut(strings.TrimPrefix(r.Field, "data."), ".")
	if inner && strings.HasPrefix(r.Field, "data.") && !strings.HasPrefix(r.Field, p.rows+".") && contains([]string{"in", "contains", OpGroup}, r.Op) {
		if rows, ok := get("data." + table).([]any); ok {
			return slices.ContainsFunc(rows, func(x any) bool {
				m, _ := x.(map[string]any)
				return p.one(process, r, func(string) any { return columnOf(m, col, func() int { return p.names.places(process, r.Field) }) })
			})
		}
	}
	return p.one(process, r, get)
}

func (p *pageFilter) one(process string, r store.ViewRule, get getter) bool {
	if r.Op == OpGroup {
		return p.names.label(process, r.Field, get(r.Field)) == r.Value
	}
	return matchAll([]store.ViewRule{r}, get)
}
