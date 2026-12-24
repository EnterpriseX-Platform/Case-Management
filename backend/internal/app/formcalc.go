package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Calculated values of a form: a table column or a field with "calc" is
// worked out here from what was filled in. The page shows the same numbers
// while typing, but only these are kept, so a changed request cannot send
// its own total.

func subFields(fd map[string]any, key string) []map[string]any {
	raw, _ := fd[key].([]any)
	var out []map[string]any
	for _, r := range raw {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// ComputeForm fills the calculated values into data. They may also ask for
// what the case already holds.
func ComputeForm(f *store.Form, data, caseVars map[string]any) {
	if data == nil {
		return
	}
	fs := fields(f)
	dropCalc(fs, data, 0)
	held := layer(caseVars, map[string]any{}) // a copy: what was worked out before is not a part of it
	dropCalc(fs, held, 99)
	scoreFields(fs, data)
	// one may use another that stands further down, which uses another: until
	// nothing changes any more. Two that ask for each other stop in the end.
	w := &sums{read: map[string]*engine.Formula{}}
	for range min(calcs(fs), 200) + 2 {
		if !w.once(fs, data, []map[string]any{held}, 0) {
			break
		}
	}
	// a result whose parts were emptied goes away from the case too
	for _, fd := range fs {
		k, calc := strOf(fd["key"]), strOf(fd["calc"])
		if _, there := data[k]; there || strings.TrimSpace(calc) == "" || caseVars[k] == nil {
			continue
		}
		if slices.ContainsFunc(wordsRe.FindAllString(calc, -1), func(x string) bool { return x != k && caseVars[x] != nil }) {
			data[k] = nil
		}
	}
}

// calcs counts the calculated fields and columns.
func calcs(fs []map[string]any) int {
	n := 0
	for _, fd := range fs {
		if strings.TrimSpace(strOf(fd["calc"])) != "" {
			n++
		}
		if fd["type"] == "table" {
			n += calcs(subFields(fd, "columns"))
		}
	}
	return n
}

// dropCalc takes the calculated values out of what was sent: they are ours.
func dropCalc(fs []map[string]any, data map[string]any, depth int) {
	for _, fd := range fs {
		k, _ := fd["key"].(string)
		if calc, _ := fd["calc"].(string); strings.TrimSpace(calc) != "" {
			delete(data, k)
			continue
		}
		if t, _ := fd["type"].(string); t == "table" && depth <= 3 {
			rows, _ := data[k].([]any)
			for _, r := range rows {
				if row, ok := r.(map[string]any); ok {
					dropCalc(subFields(fd, "columns"), row, depth+1)
				}
			}
		}
	}
}

// sums works out the calculated values of one form. The formulas are read
// once: a table has the same ones in every row.
type sums struct{ read map[string]*engine.Formula }

// once works everything out from what is there now, and says whether anything
// came out different from before.
func (w *sums) once(fs []map[string]any, data map[string]any, above []map[string]any, depth int) (changed bool) {
	all := append(slices.Clip(above), data)
	for _, fd := range fs { // tables first: fields add up their columns
		if fd["type"] != "table" || depth > 3 {
			continue
		}
		cols := subFields(fd, "columns")
		for _, r := range listIn(data[strOf(fd["key"])]) {
			if row, ok := r.(map[string]any); ok && w.once(cols, row, all, depth+1) {
				changed = true
			}
		}
	}
	for _, fd := range fs {
		k, calc := strOf(fd["key"]), strOf(fd["calc"])
		old, had := data[k]
		if strings.TrimSpace(calc) == "" {
			if dec, ok := decimalsOf(fd); ok {
				if n, ok := old.(float64); ok && roundTo(n, dec) != n {
					data[k], changed = roundTo(n, dec), true
				}
			}
			continue
		}
		v := w.value(fd, calc, all)
		switch {
		case v == nil && had:
			delete(data, k)
			changed = true
		case v != nil && !reflect.DeepEqual(old, v):
			data[k], changed = v, true
		}
	}
	return changed
}

func (w *sums) value(fd map[string]any, calc string, all []map[string]any) any {
	f := w.read[calc]
	if f == nil {
		f = &engine.Formula{Src: calc}
		w.read[calc] = f
	}
	v, err := f.EvalIn(all...)
	if err != nil {
		return nil
	}
	n, ok := number(v)
	if !ok {
		return v
	}
	if dec, ok := decimalsOf(fd); ok {
		return roundTo(n, dec)
	}
	return steady(n)
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

func layer(a, b map[string]any) map[string]any {
	if len(a) == 0 {
		return b
	}
	out := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// MaxRows bounds a table in a form, so one answer cannot fill the store.
const MaxRows = 2000

// checkTable checks every cell of a table the way single fields are checked.
// Answered by a person, the cells of a read-only column are the ones the case
// holds (keepCells): they cannot be put right there and are not checked.
func checkTable(fd map[string]any, label string, v any, depth int, answered bool) (errs []string) {
	rows, ok := v.([]any)
	if !ok {
		return []string{label + ": must be a list of rows"}
	}
	if len(rows) > MaxRows {
		return []string{fmt.Sprintf("%s: at most %d rows", label, MaxRows)}
	}
	cols := subFields(fd, "columns")
	for i, r := range rows {
		row, ok := r.(map[string]any)
		if !ok {
			return append(errs, fmt.Sprintf("%s: row %d is not a row", label, i+1))
		}
		for _, c := range cols {
			k, _ := c["key"].(string)
			t, _ := c["type"].(string)
			if ro, _ := c["readOnly"].(bool); ro && answered {
				continue
			}
			at := fmt.Sprintf("%s, row %d, %v", label, i+1, c["label"])
			x := row[k]
			if req, _ := c["required"].(bool); req && saysNothing(x) {
				errs = append(errs, at+": required")
				continue
			}
			if emptyValue(x) {
				continue
			}
			switch t {
			case "number", "money":
				if n, ok := x.(float64); !ok {
					errs = append(errs, at+": must be a number")
				} else if e := outsideLimits(c, n); e != "" {
					errs = append(errs, at+": "+e)
				}
			case "select", "radio":
				if !allowedOption(c, x) {
					errs = append(errs, at+": not an allowed option")
				}
			case "table":
				if depth < 3 {
					errs = append(errs, checkTable(c, at, x, depth+1, answered)...)
				}
			}
		}
		if len(errs) > 20 {
			return errs
		}
	}
	return errs
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// saysNothing: nothing is filled in, or spaces only. That is no answer to a
// question that must have one.
func saysNothing(v any) bool {
	if x, ok := v.(string); ok {
		return strings.TrimSpace(x) == ""
	}
	return emptyValue(v)
}

func allowedOption(fd map[string]any, v any) bool {
	opts := subFields(fd, "options")
	if len(opts) == 0 || takesOther(fd) || choiceFrom(fd) != nil { // those of a list: checkLists
		return true
	}
	if xs, several := v.([]any); several && fd["type"] == "multiselect" {
		return !slices.ContainsFunc(xs, func(x any) bool { return !allowedOption(fd, x) })
	}
	for _, o := range opts {
		if fmt.Sprint(o["value"]) == fmt.Sprint(v) {
			return true
		}
	}
	return false
}
