package app

import "github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"

// Which figures of a dashboard are amounts of money: they are written as money
// is everywhere, on screen, in print and in Excel.

// keepKinds notes what a field of a case type holds. Versions come newest
// first: the newest says it.
func (names dashNames) keepKinds(process string, f store.DataField) {
	put := func(path, kind string) {
		if k := "kind:" + process + "|data." + path; names[k] == "" {
			names[k] = firstNonEmpty(kind, "text")
			if kind == "money" { // for panels about all case types
				names["kind:|data."+path] = kind
			}
		}
	}
	put(f.Key, f.Type)
	eachColumn(f, func(path, _, kind string) { put(path, kind) })
}

func (names dashNames) isMoney(process, field string) bool {
	return field != "" && names["kind:"+process+"|"+field] == "money"
}

// boundMoney says it of a filter of a page or a column: the case type it is
// about knows it, and a field it does not have is one of the others.
func (names dashNames) boundMoney(process, field string) bool {
	if process != "" && names["kind:"+process+"|"+field] != "" {
		return names.isMoney(process, field)
	}
	return names.isMoney("", field)
}

// money reports whether a measure counts money: what is worked out from two
// amounts by adding is one too, and so is an amount divided by a number.
func (names dashNames) money(process string, ms []store.Measure, i, deep int) bool {
	if i < 0 || i >= len(ms) || deep > len(ms) {
		return false
	}
	m := ms[i]
	if m.Agg == "count" {
		return false
	}
	if m.Agg != Calc {
		return names.isMoney(firstNonEmpty(m.Process, process), m.Field)
	}
	a, b := names.money(process, ms, measureNo(ms, m.A), deep+1), names.money(process, ms, measureNo(ms, m.B), deep+1)
	switch m.Op {
	case "plus", "minus":
		return a || b
	case "divide":
		return a && !b
	}
	return false
}

// markMoney says of every column of a result whether it holds amounts.
func (names dashNames) markMoney(r *Result, w store.Widget, process string) {
	for i, c := range r.Cols {
		r.Cols[i].Money = c.Kind != "share" && c.Kind != "change" && names.money(process, w.Measures, c.Measure, 0)
	}
	for _, f := range r.Fields {
		if names.isMoney(process, f) && !contains(r.Money, f) {
			r.Money = append(r.Money, f)
		}
	}
	for _, row := range r.Rows {
		for i := range min(len(r.Fields), len(row)) {
			if contains(r.Money, r.Fields[i]) {
				row[i] = asAmount(row[i])
			}
		}
	}
}
