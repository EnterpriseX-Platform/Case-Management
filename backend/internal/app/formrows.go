package app

import (
	"fmt"
	"slices"
	"strings"
)

// Tables that start with rows set on the form:
//
//	"start": [ { "id":"r1", "cells":{"item":"Travel"}, "keep":true, "lock":["item"] } ]
//
// A row made from one of them carries its id in "_s". That is how the server
// knows which row may not be taken out (keep) and whose cells stay as the
// form, or the case, has them (lock), wherever the row was moved to.

const (
	startMark    = "_s"
	maxStartRows = 200
)

// groupable are the columns whose values are chosen, so rows fall into groups.
var groupable = map[string]bool{"select": true, "radio": true, "checkbox": true, "user": true, "org": true}

func checkRows(fd map[string]any, depth int) error {
	cols := map[string]map[string]any{}
	for _, c := range subFields(fd, "columns") {
		cols[strOf(c["key"])] = c
	}
	if cols[startMark] != nil {
		return invalid("%v: a column cannot have the key %s", fd["label"], startMark)
	}
	if g := strOf(fd["groupBy"]); g != "" && (cols[g] == nil || !groupable[strOf(cols[g]["type"])]) {
		return invalid("%v: group the rows by a column whose values are chosen", fd["label"])
	}
	start := subFields(fd, "start")
	if len(start) == 0 {
		return nil
	}
	if depth > 0 {
		return invalid("%v: a table inside a row has no starting rows", fd["label"])
	}
	if len(start) > maxStartRows {
		return invalid("%v: at most %d starting rows", fd["label"], maxStartRows)
	}
	seen := map[string]bool{}
	var rows []any
	for i, r := range start {
		sid := strOf(r["id"])
		if sid == "" || seen[sid] {
			return invalid("%v: starting row %d needs an id of its own", fd["label"], i+1)
		}
		seen[sid] = true
		cells, _ := r["cells"].(map[string]any)
		for k := range cells {
			if cols[k] == nil {
				return invalid("%v: starting row %d has a value for no column (%s)", fd["label"], i+1, k)
			}
		}
		for _, k := range listIn(r["lock"]) {
			if cols[strOf(k)] == nil {
				return invalid("%v: starting row %d locks a column that is not there", fd["label"], i+1)
			}
		}
		if cells == nil {
			cells = map[string]any{}
		}
		rows = append(rows, cells)
	}
	// the values are checked like answers, but what is empty may still be filled in
	var open []any
	for _, c := range subFields(fd, "columns") {
		o := layer(c, map[string]any{"required": false})
		open = append(open, o)
	}
	if errs := checkTable(map[string]any{"columns": open}, fmt.Sprintf("%v (starting rows)", fd["label"]), rows, 0, false); len(errs) > 0 {
		return invalid("%s", strings.Join(errs, "; "))
	}
	return nil
}

func listIn(v any) []any { l, _ := v.([]any); return l }

// startRows are the rows a table begins with.
func startRows(fd map[string]any) []any {
	var out []any
	for _, r := range subFields(fd, "start") {
		row := map[string]any{}
		if cells, ok := r["cells"].(map[string]any); ok {
			row = ownCopy(cells)
		}
		row[startMark] = r["id"]
		out = append(out, row)
	}
	return out
}

// rowOf finds the row with the mark of a starting row.
func rowOf(rows []any, sid string) map[string]any {
	for _, r := range rows {
		if m, ok := r.(map[string]any); ok && sid != "" && m[startMark] == sid {
			return m
		}
	}
	return nil
}

// lockedCell says whether the form keeps this cell of a starting row as it is.
func lockedCell(fd map[string]any, sid, col string) bool {
	if sid == "" {
		return false
	}
	for _, r := range subFields(fd, "start") {
		if r["id"] == sid {
			return slices.Contains(listIn(r["lock"]), any(col))
		}
	}
	return false
}

// keptRows refuses a table without a row that has to stay. Rows the case got
// in another way, before this form, are not asked for.
func keptRows(fd map[string]any, rows, held []any) error {
	for i, r := range subFields(fd, "start") {
		sid := strOf(r["id"])
		if keep, _ := r["keep"].(bool); !keep || rowOf(rows, sid) != nil || held != nil && rowOf(held, sid) == nil {
			continue
		}
		return invalid("%v: the row %q cannot be taken out", fd["label"], startRowName(fd, r, i))
	}
	return nil
}

// startRowName is the first text of a row, or its place.
func startRowName(fd, start map[string]any, i int) string {
	cells, _ := start["cells"].(map[string]any)
	for _, c := range subFields(fd, "columns") {
		if x := strOf(cells[strOf(c["key"])]); x != "" && (c["type"] == "text" || c["type"] == "textarea") {
			return x
		}
	}
	return fmt.Sprint(i + 1)
}
