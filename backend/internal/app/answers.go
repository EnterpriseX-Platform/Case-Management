package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// What a person sends with a form is taken only for what the form asks them.
// A value the form only shows (read-only, locked, display, a question that
// does not apply) is the one the case holds, whatever was sent, and a value
// the form does not have at all is left out: otherwise the amount that
// decides who approves could be lowered by whoever does the step before.

// answers puts data right in place and gives back the fields whose value is
// only shown, and what to do once the values were worked out and checked: it
// takes the shown values out again, so only answers are stored.
func (s *Service) answers(ctx context.Context, by Actor, f *store.Form, data, held map[string]any, extra ...string) (kept []string, strip func(), err error) {
	fs := fields(f)
	held = ownCopy(held)
	keys := map[string]map[string]any{}
	for _, fd := range fs {
		k, _ := fd["key"].(string)
		keys[k] = fd
	}
	copied, err := s.fromCase(ctx, by, fs, data, held)
	if err != nil {
		return nil, nil, err
	}
	for k := range data {
		if keys[k] == nil && !contains(extra, k) {
			delete(data, k)
		}
	}
	kept = []string{} // shown to the person: not stored again
	x := &starter{s: s, ctx: ctx, by: by, vars: held}
	shown := func(k string, fd map[string]any) {
		if v, ok := copied[k]; ok {
			data[k] = v
			return
		}
		if v, ok := held[k]; ok && v != nil {
			data[k] = v
			kept = append(kept, k)
			return
		}
		if v, ok := x.first(fd); ok {
			data[k] = v
			return
		}
		if rows := startRows(fd); fd["type"] == "table" && rows != nil {
			data[k] = rows
			return
		}
		delete(data, k)
	}
	for k, v := range copied { // brought along from the chosen case, and on no form
		if keys[k] == nil {
			data[k] = v
		}
	}
	for _, fd := range fs {
		k, _ := fd["key"].(string)
		t, _ := fd["type"].(string)
		ro, _ := fd["readOnly"].(bool)
		switch {
		case shownOnly(fd):
			delete(data, k)
		case t == "display" || ro:
			shown(k, fd)
		case t == "table":
			rows, _ := held[k].([]any)
			if c, ok := copied[k].([]any); ok {
				rows = c
			}
			if data[k] == nil && rows == nil {
				if start := startRows(fd); start != nil {
					data[k] = start
				}
			}
			if err := keepCells(fd, data, rows); err != nil {
				return nil, nil, err
			}
		}
	}
	scoreFields(fs, data) // conditions may ask for a score
	// what a choice from a list brings along; again below, when more is known
	fill := func() error {
		wrote, err := s.fillShown(ctx, fs, []spot{{data, held}}, []spot{{held, nil}})
		kept = slices.DeleteFunc(kept, func(k string) bool { return wrote[k] })
		return err
	}
	if err := fill(); err != nil {
		return nil, nil, err
	}
	// conditions are looked at once the shown values are the right ones
	all := layer(held, data)
	skipped := skippedPages(f, all)
	for _, fd := range fs {
		k, _ := fd["key"].(string)
		pg, _ := fd["page"].(string)
		if slices.Contains(kept, k) || !(locked(fd, all) || pg != "" && skipped[pg] || !visibleNow(fd, all)) {
			continue
		}
		shown(k, fd)
	}
	if err := fill(); err != nil {
		return nil, nil, err
	}
	return kept, func() {
		for _, k := range kept {
			delete(data, k)
		}
		for _, fd := range fs {
			if fd["type"] == "display" {
				delete(data, fmt.Sprint(fd["key"]))
			}
		}
	}, nil
}

// ownCopy is a copy of its own, with the types a form sends.
func ownCopy(vars map[string]any) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal([]byte(asJSON(vars)), &out)
	return out
}

// taken is the whole of it for a form somebody answers on a case: who may
// change what, what the form asks, the values worked out here, and the checks.
func (s *Service) taken(ctx context.Context, by Actor, c *store.Case, f *store.Form, data, input map[string]any, extra ...string) error {
	if !isSystem(by) {
		if err := s.checkWritable(ctx, by, c, f.Key, data); err != nil {
			return err
		}
		_, fv := s.redactVars(ctx, by, c, map[string]any{}, f.Key, false)
		for k := range fv.Masked {
			fv.ReadOnly[k] = true
		}
		// a field hidden from this person is neither asked nor missing
		f = RedactForm(f, fv)
	}
	var shown []string
	strip := func() {}
	if !isSystem(by) { // another system reports what it worked out itself
		var err error
		if shown, strip, err = s.answers(ctx, by, f, data, layer(c.Instance.Vars, input), extra...); err != nil {
			return err
		}
	}
	if by.External() {
		if err := specKinds(f, data, shown); err != nil {
			return err
		}
	}
	ComputeForm(f, data, c.Instance.Vars)
	if err := s.checkForm(ctx, c.VersionID, f, data, layer(c.Instance.Vars, input), shown); err != nil {
		return err
	}
	if err := s.onlyOnce(ctx, by, c, f, data); err != nil {
		return err
	}
	strip()
	return nil
}

// unasked refuses to change what a case holds from an action without a form.
func unasked(c *store.Case, data map[string]any) error {
	for k, v := range data {
		if systemVars[k] {
			delete(data, k)
			continue
		}
		if old, ok := c.Instance.Vars[k]; ok && old != nil && asJSON(old) != asJSON(v) {
			return fmt.Errorf("%w: this does not ask for %s", ErrForbidden, k)
		}
	}
	return nil
}

func skippedPages(f *store.Form, data map[string]any) map[string]bool {
	out := map[string]bool{}
	pages, _ := f.Schema["pages"].([]any)
	for _, pg := range pages {
		if m, ok := pg.(map[string]any); ok {
			if cond, _ := m["skipIf"].(string); cond != "" {
				if yes, err := evalVisible(cond, data); err == nil && yes {
					out[fmt.Sprint(m["key"])] = true
				}
			}
		}
	}
	return out
}

func visibleNow(fd, data map[string]any) bool {
	cond, _ := fd["visibleIf"].(string)
	if cond == "" {
		return true
	}
	ok, err := evalVisible(cond, data)
	return err != nil || ok
}

// locked says whether the field may not be changed for these answers.
func locked(fd, data map[string]any) bool {
	l, _ := fd["lock"].(map[string]any)
	rules, _ := l["rules"].([]any)
	anyRule, _ := l["any"].(bool)
	n := 0
	for _, r := range rules {
		m, _ := r.(map[string]any)
		if x, _ := m["field"].(string); x == "" {
			continue
		}
		n++
		src := condRule(m)
		yes := false
		if src != "" {
			yes, _ = engine.EvalBool(src, data)
		}
		if yes == anyRule {
			return anyRule
		}
	}
	return n > 0 && !anyRule
}

// condRule writes one picked condition as an expression, with the meaning the
// page gives it (frontend/src/lib/cond.ts).
func condRule(r map[string]any) string {
	str := func(k string) string { v, _ := r[k].(string); return v }
	f, plain := condOperand(str("field"))
	if f == "" {
		return ""
	}
	op, v := str("op"), str("value")
	literal := condLiteral
	if str("kind") == "text" { // the code of an entry of a list, also when it looks like a number
		literal = func(v string) string { b, _ := json.Marshal(v); return string(b) }
	}
	sign := map[string]string{"eq": "==", "ne": "!=", "gt": ">", "gte": ">=", "lt": "<", "lte": "<="}[op]
	switch op {
	case "empty", "filled":
		eq := map[string]string{"empty": "==", "filled": "!="}[op]
		if plain {
			return fmt.Sprintf(`(%s ?? "") %s ""`, f, eq)
		}
		return fmt.Sprintf("%s %s 0", f, eq)
	case "has":
		return fmt.Sprintf("%s in (%s ?? [])", literal(v), f)
	}
	if sign == "" {
		return ""
	}
	if o := str("other"); o != "" {
		b, bplain := condOperand(o)
		if b == "" {
			return ""
		}
		switch str("kind") {
		case "date":
			if op == "eq" || op == "ne" {
				return fmt.Sprintf(`(%s ?? "") %s (%s ?? "")`, f, sign, b)
			}
			return fmt.Sprintf(`(%s ?? "") != "" && (%s ?? "") != "" && %s %s %s`, f, b, f, sign, b)
		case "text":
			return fmt.Sprintf("%s %s %s", f, sign, b)
		}
		if plain {
			f = "(" + f + " ?? 0)"
		}
		if bplain {
			b = "(" + b + " ?? 0)"
		}
		return condNumbers(f, op, sign, b)
	}
	_, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	num := err == nil
	if op == "eq" || op == "ne" {
		if !plain && num {
			return condNumbers(f, op, sign, condLiteral(v))
		}
		return fmt.Sprintf("%s %s %s", f, sign, literal(v))
	}
	if !plain {
		return fmt.Sprintf("%s %s %s", f, sign, condLiteral(v))
	}
	if _, err := time.Parse("2006-01-02", v); err == nil {
		return fmt.Sprintf(`(%s ?? "") != "" && %s %s %q`, f, f, sign, v)
	}
	if !num {
		v = "0"
	}
	return fmt.Sprintf("%s != nil && %s %s %s", f, f, sign, condLiteral(v)) // nothing filled in fulfils no comparison
}

func condNumbers(a, op, sign, b string) string {
	switch op { // totals of decimals: 0.1 + 0.2 equals 0.3 here
	case "eq":
		return fmt.Sprintf("abs(%s - %s) < 0.00001", a, b)
	case "ne":
		return fmt.Sprintf("abs(%s - %s) >= 0.00001", a, b)
	}
	return fmt.Sprintf("%s %s %s", a, sign, b)
}

func condOperand(o string) (expr string, plain bool) {
	if keyRe.MatchString(o) {
		return o, true
	}
	kind, rest, _ := strings.Cut(o, ":")
	if of, where, some := strings.Cut(rest, "?"); some && kind == "sum" { // only the rows where a column has a value
		table, col, _ := strings.Cut(of, ".")
		by, v, _ := strings.Cut(where, "=")
		if !keyRe.MatchString(table) || !keyRe.MatchString(col) || !keyRe.MatchString(by) {
			return "", false
		}
		none := `""`
		if v == "true" || v == "false" {
			none = "false"
		}
		b, _ := json.Marshal(v)
		return fmt.Sprintf("sum(filter(%s ?? [], string(.%s ?? %s) == %s), (.%s ?? 0))", table, by, none, b, col), false
	}
	table, col, has := strings.Cut(rest, ".")
	switch {
	case !keyRe.MatchString(table):
	case kind == "count":
		return fmt.Sprintf("len(%s ?? [])", table), false
	case kind == "sum" && has && keyRe.MatchString(col):
		return fmt.Sprintf("sum(%s ?? [], (.%s ?? 0))", table, col), false
	}
	return "", false
}

func condLiteral(v string) string {
	if v == "true" || v == "false" {
		return v
	}
	if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func defaultOf(fd map[string]any, now time.Time) (any, bool) {
	d, ok := fd["default"]
	if !ok || d == nil || d == "" {
		return nil, false
	}
	t, _ := fd["type"].(string)
	x, isText := d.(string)
	switch {
	case d == "today":
		return now.Format("2006-01-02"), true
	case isText && (t == "number" || t == "money"):
		n, err := strconv.ParseFloat(x, 64)
		return n, err == nil
	case isText && t == "checkbox":
		return x == "true", true
	}
	return d, true
}

// keepCells makes the cells a table only shows (read-only columns, and values
// of a row that are no column here) those of a row the case holds.
func keepCells(fd, data map[string]any, held []any) error {
	k, _ := fd["key"].(string)
	fixed, _ := fd["fixedRows"].(bool)
	had, start := held, startRows(fd)
	if fixed && held == nil && start != nil {
		held = start
	}
	sent, ok := data[k].([]any)
	if !ok {
		if fixed && held != nil {
			data[k] = held
		}
		return nil // not a list: the checks of the form say so
	}
	if fixed && held != nil && len(sent) != len(held) {
		return invalid("%v: rows can be neither added nor taken out", fd["label"])
	}
	cols := map[string]map[string]any{}
	for _, c := range subFields(fd, "columns") {
		ck, _ := c["key"].(string)
		cols[ck] = c
	}
	open := func(ck string) bool { // for the person to fill in
		c := cols[ck]
		ro, _ := c["readOnly"].(bool)
		return c != nil && !ro && c["type"] != "display"
	}
	calc := func(ck string) bool { x, _ := cols[ck]["calc"].(string); return strings.TrimSpace(x) != "" }
	shown := func(row map[string]any) map[string]any {
		out := map[string]any{}
		for ck, v := range row {
			if !open(ck) && !calc(ck) && !emptyValue(v) {
				out[ck] = v
			}
		}
		return out
	}
	used := map[int]bool{}
	match := func(i int, row map[string]any) map[string]any {
		want := asJSON(shown(row))
		fits := func(j int) map[string]any {
			if h, ok := held[j].(map[string]any); ok && !used[j] && asJSON(shown(h)) == want {
				used[j] = true
				return h
			}
			return nil
		}
		if i < len(held) {
			if h := fits(i); h != nil {
				return h
			}
		}
		for j := range held {
			if h := fits(j); h != nil {
				return h
			}
		}
		return nil
	}
	out := make([]any, len(sent))
	for i, r := range sent {
		row, ok := r.(map[string]any)
		if !ok {
			out[i] = r
			continue
		}
		var from map[string]any
		sid := strOf(row[startMark])
		if fixed && i < len(held) {
			from, _ = held[i].(map[string]any)
			sid = strOf(from[startMark])
		} else if from = rowOf(held, sid); from == nil && rowOf(out, sid) == nil {
			from = rowOf(start, sid) // a starting row that was not saved yet
		}
		if from == nil || !fixed && rowOf(out, sid) != nil {
			sid = ""
			delete(row, startMark) // a copy of such a row is a row like any other
			from = match(i, row)
		}
		mine := map[string]any{}
		for ck, v := range row {
			if open(ck) && !lockedCell(fd, sid, ck) {
				mine[ck] = v
			}
		}
		for ck, v := range from {
			if !open(ck) || lockedCell(fd, sid, ck) {
				mine[ck] = v
			}
		}
		for ck, c := range cols {
			if c["type"] == "table" && open(ck) && !lockedCell(fd, sid, ck) {
				inner, _ := from[ck].([]any)
				if err := keepCells(c, mine, inner); err != nil {
					return err
				}
			}
		}
		out[i] = mine
	}
	data[k] = out
	return keptRows(fd, out, had)
}

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// fromCase checks the cases chosen on the form and fetches what the form
// brings along from them, with the rights of the person. A target the person
// may edit keeps what they made of it.
func (s *Service) fromCase(ctx context.Context, by Actor, fs []map[string]any, data, held map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, fd := range fs {
		if t, _ := fd["type"].(string); t != "case" {
			continue
		}
		k, _ := fd["key"].(string)
		if ro, _ := fd["readOnly"].(bool); ro || asJSON(held[k]) == asJSON(data[k]) {
			continue
		}
		n, word := data[k].(string)
		if !word && data[k] != nil { // else it would be kept as it is, and nobody would have looked
			return nil, invalid("%v: must be the number of a case", fd["label"])
		}
		if n == "" {
			continue
		}
		process, _ := fd["process"].(string)
		cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: n, ProcessKey: process, App: s.appWith(ctx, process), Limit: 1})
		if err != nil {
			return nil, err
		}
		if len(cs) == 0 {
			return nil, invalid("%v: there is no case %s to choose", fd["label"], n)
		}
		c, err := s.viewCase(ctx, by, cs[0].ID)
		if err != nil {
			return nil, invalid("%v: there is no case %s to choose", fd["label"], n)
		}
		copies, _ := fd["copy"].(map[string]any)
		if len(copies) == 0 || c.Instance == nil {
			continue
		}
		vars, _ := s.redactVars(ctx, by, c, c.Instance.Vars, "", true)
		for from, to := range copies {
			target, _ := to.(string)
			if target == "" || systemVars[target] {
				continue
			}
			if x := fieldOf(fs, target); x != nil {
				if ro, _ := x["readOnly"].(bool); !ro && x["type"] != "display" {
					continue
				}
			}
			out[target] = vars[from]
		}
	}
	return out, nil
}

func fieldOf(fs []map[string]any, key string) map[string]any {
	for _, fd := range fs {
		if fd["key"] == key {
			return fd
		}
	}
	return nil
}
