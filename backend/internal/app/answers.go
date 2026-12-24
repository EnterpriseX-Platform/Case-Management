package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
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
// f is the form as this person has it, whole as it was built: a total made of
// what they may not see is worked out all the same.
func (s *Service) answers(ctx context.Context, by Actor, f, whole *store.Form, data, held map[string]any, extra ...string) (kept []string, strip func(), err error) {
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
	settled := map[string]bool{} // no condition changes where their value comes from
	for _, fd := range fs {
		k, _ := fd["key"].(string)
		t, _ := fd["type"].(string)
		ro, _ := fd["readOnly"].(bool)
		switch {
		case shownOnly(fd):
			delete(data, k)
			settled[k] = true
		case strings.TrimSpace(strOf(fd["calc"])) != "": // worked out anew, whoever looks at it
			settled[k] = true
		case t == "display" || ro:
			shown(k, fd)
			settled[k] = true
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
			if data[k] == nil && keptRows(fd, nil, rows) != nil { // rows that have to stay are not taken out by sending no table
				delete(data, k)
			}
			if err := keepCells(fd, data, rows); err != nil {
				return nil, nil, err
			}
		}
	}
	ComputeForm(whole, data, held) // conditions may ask for a score or a total
	// what a choice from a list brings along; again below, when more is known
	fill := func() error {
		wrote, err := s.fillShown(ctx, fs, []spot{{data, held}}, []spot{{held, nil}})
		kept = slices.DeleteFunc(kept, func(k string) bool { return wrote[k] })
		return err
	}
	if err := fill(); err != nil {
		return nil, nil, err
	}
	// Conditions are looked at once the shown values are the right ones. What a
	// question that does not apply was sent with must not decide about another
	// one either: they are looked at until nothing changes.
	sent, off := maps.Clone(data), map[string]bool{}
	settle := func() {
		most := min(len(fs), 100) + 1 // so many questions may hang on each other one after the other
		for round := range most + len(fs) + 1 {
			ComputeForm(whole, data, held)
			all := make(map[string]any, len(held)+len(data))
			maps.Copy(all, held)
			maps.Copy(all, data)
			skipped, changed := skippedPages(f, all), false
			for _, fd := range fs {
				k, _ := fd["key"].(string)
				if settled[k] {
					continue
				}
				pg, _ := fd["page"].(string)
				now := pg != "" && skipped[pg] || !visibleNow(fd, all) || locked(fd, all)
				if now == off[k] || !now && round > most { // two that switch each other on and off end up off
					continue
				}
				off[k], changed = now, true
				if now {
					shown(k, fd)
				} else {
					kept = slices.DeleteFunc(kept, func(x string) bool { return x == k })
					if v, there := sent[k]; there {
						data[k] = v
					} else {
						delete(data, k)
					}
				}
				all[k] = held[k]
				if v, there := data[k]; there {
					all[k] = v
				}
			}
			if !changed {
				return
			}
		}
	}
	settle()
	if err := fill(); err != nil {
		return nil, nil, err
	}
	settle() // what was brought along may be asked for by a condition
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

// sentCopy is what was sent, its rows too: taking answers in writes into them.
func sentCopy(data map[string]any) map[string]any {
	var deep func(v any) any
	deep = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := make(map[string]any, len(x))
			for k, y := range x {
				out[k] = deep(y)
			}
			return out
		case []any:
			if x == nil {
				return x
			}
			out := make([]any, len(x))
			for i, y := range x {
				out[i] = deep(y)
			}
			return out
		}
		return v
	}
	if data == nil {
		return nil
	}
	return deep(data).(map[string]any)
}

// taken is the whole of it for a form somebody answers on a case: who may
// change what, what the form asks, the values worked out here, and the checks.
func (s *Service) taken(ctx context.Context, by Actor, c *store.Case, f *store.Form, data, input map[string]any, extra ...string) error {
	whole, held := f, layer(c.Instance.Vars, input)
	leftAlone(data, held)
	began, _ := data[beganKey].(map[string]any)
	delete(data, beganKey)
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
		if err := meanwhile(f, data, held, began); err != nil {
			return err
		}
	}
	var shown []string
	strip := func() {}
	if !isSystem(by) { // the server itself reports what it worked out
		known := held
		if by.External() { // a program reads how it has to be sent; a page may send back what the case has
			known = nil
		} else {
			tidyKinds(f, data, held)
		}
		var err error
		if shown, strip, err = s.answers(ctx, by, f, whole, data, held, extra...); err != nil {
			return err
		}
		if err := specKinds(f, data, shown, known); err != nil {
			return err
		}
	}
	ComputeForm(whole, data, held)
	if err := s.checkForm(ctx, c.VersionID, f, data, held, shown); err != nil {
		return err
	}
	if err := s.onlyOnce(ctx, by, c, f, data); err != nil {
		return err
	}
	// the cells worked out in a table that is only shown may have changed with
	// an answer beside it: the case gets those rows, or its total would not fit them
	anew := map[string]any{}
	for _, fd := range fields(f) {
		if k := strOf(fd["key"]); fd["type"] == "table" && contains(shown, k) && calcs(subFields(fd, "columns")) > 0 && asJSON(data[k]) != asJSON(held[k]) {
			anew[k] = data[k]
		}
	}
	strip()
	maps.Copy(data, anew)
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
		m, ok := pg.(map[string]any)
		if !ok {
			continue
		}
		if yes, picked := condHolds(m["skip"], data); picked {
			if yes {
				out[fmt.Sprint(m["key"])] = true
			}
		} else if cond, _ := m["skipIf"].(string); cond != "" {
			if yes, err := evalVisible(cond, data); err == nil && yes {
				out[fmt.Sprint(m["key"])] = true
			}
		}
	}
	return out
}

// visibleNow says whether a question applies. A condition that was picked is
// read as it was picked, like the page does: an expression made of it knows
// the choice "1" only as the number.
func visibleNow(fd, data map[string]any) bool {
	if yes, picked := condHolds(fd["show"], data); picked {
		return yes
	}
	cond, _ := fd["visibleIf"].(string)
	if cond == "" {
		return true
	}
	ok, err := evalVisible(cond, data)
	return err != nil || ok
}

// locked says whether the field may not be changed for these answers.
func locked(fd, data map[string]any) bool {
	yes, picked := condHolds(fd["lock"], data)
	return picked && yes
}

// condHolds says whether a picked condition is fulfilled, the way the page
// sees it (packages/core/src/cond.ts, evalCond); not picked without a rule.
func condHolds(cond any, data map[string]any) (yes, picked bool) {
	c, _ := cond.(map[string]any)
	anyRule, _ := c["any"].(bool)
	for _, r := range listIn(c["rules"]) {
		m, _ := r.(map[string]any)
		if strOf(m["field"]) == "" {
			continue
		}
		picked = true
		if ruleHolds(m, data) == anyRule {
			return anyRule, true
		}
	}
	return picked && !anyRule, picked
}

func ruleHolds(r, data map[string]any) bool {
	key, op, want := strOf(r["field"]), strOf(r["op"]), strOf(r["value"])
	if strOf(r["other"]) == "" && keyRe.MatchString(key) && op != "has" && !oneDay.MatchString(want) {
		v := data[key]
		switch op {
		case "empty":
			return emptyValue(v)
		case "filled":
			return !emptyValue(v)
		case "eq":
			return isWritten(v, want)
		case "ne":
			return !isWritten(v, want)
		}
		a, ok := number(v)
		if x, text := v.(string); text {
			a, ok = numberIn(x)
		}
		b, limit := numberIn(want)
		if !ok || !limit { // nothing filled in fulfils no comparison
			return false
		}
		switch op {
		case "gt":
			return a > b
		case "gte":
			return a >= b
		case "lt":
			return a < b
		}
		return a <= b
	}
	src := condRule(r)
	if src == "" {
		return false
	}
	yes, _ := engine.EvalBool(src, data)
	return yes
}

// isWritten says whether a value is the one a condition names, which is
// written as a text whatever the value is.
func isWritten(v any, want string) bool {
	switch x := v.(type) {
	case nil:
		return want == ""
	case bool:
		return strconv.FormatBool(x) == want
	case string:
		return x == want
	}
	n, ok := number(v)
	w, is := numberIn(want)
	return ok && is && n == w
}

func numberIn(s string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return n, err == nil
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
	if from, to, two := strings.Cut(rest, ":"); two { // the time between two dates; + counts the last day too
		fn := map[string]string{"days": "daysBetween", "months": "monthsBetween"}[strings.TrimSuffix(kind, "+")]
		if fn == "" || !keyRe.MatchString(from) || !keyRe.MatchString(to) {
			return "", false
		}
		if strings.HasSuffix(kind, "+") {
			to = "addDays(" + to + ", 1)"
		}
		return fmt.Sprintf("(%s(%s, %s) ?? 0)", fn, from, to), false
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
	used, looks := make([]bool, len(held)), make([]string, len(held)) // each row is written out once, not for every row sent
	match := func(i int, row map[string]any) map[string]any {
		want := asJSON(shown(row))
		fits := func(j int) map[string]any {
			h, ok := held[j].(map[string]any)
			if !ok || used[j] {
				return nil
			}
			if looks[j] == "" {
				looks[j] = asJSON(shown(h))
			}
			if looks[j] == want {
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
		c, err := s.chosenCase(ctx, by, fd, n)
		if err != nil {
			return nil, err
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

// chosenCase is the case somebody chose in a question for one, by its number.
func (s *Service) chosenCase(ctx context.Context, by Actor, fd map[string]any, number string) (*store.Case, error) {
	process, _ := fd["process"].(string)
	cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: number, ProcessKey: process, App: s.appWith(ctx, process), Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(cs) == 0 {
		return nil, invalid("%v: there is no case %s to choose", fd["label"], number)
	}
	c, err := s.viewCase(ctx, by, cs[0].ID)
	if err != nil {
		return nil, invalid("%v: there is no case %s to choose", fd["label"], number)
	}
	return c, nil
}

func fieldOf(fs []map[string]any, key string) map[string]any {
	for _, fd := range fs {
		if fd["key"] == key {
			return fd
		}
	}
	return nil
}
