package app

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// The description of the API tells other systems what kind of value every
// question takes. A page can only send that kind; a program can send anything,
// and anybody can write a program that signs in like a page. So every answer is
// held to it: a day is a day, a file is one that was stored here. The checks of
// the form itself follow.
//
// What the case has under the same question already may stay as it is, whatever
// it is: it came in before, and the person only sends it back. A system says
// everything itself, for it held is nil.
func specKinds(f *store.Form, data map[string]any, shown []string, held map[string]any) error {
	var errs []string
	for _, fd := range fields(f) {
		k := strOf(fd["key"])
		if v := data[k]; specAsks(fd) && !slices.Contains(shown, k) && !emptyValue(v) {
			es := wrongKind(fd, v, fmt.Sprint(fd["label"]), 0, nil)
			if len(es) > 0 && held[k] != nil {
				es = wrongKind(fd, v, fmt.Sprint(fd["label"]), 0, valuesIn(held[k]))
			}
			errs = append(errs, es...)
		}
		if len(errs) > 20 {
			break
		}
	}
	if len(errs) > 0 {
		return invalid("%s", strings.Join(errs, "; "))
	}
	return nil
}

// valuesIn is a value with every cell of every row in it, as they are written.
func valuesIn(v any) map[string]bool {
	out := map[string]bool{asJSON(v): true}
	var walk func(any)
	walk = func(v any) {
		for _, r := range listIn(v) {
			row, _ := r.(map[string]any)
			for _, x := range row {
				out[asJSON(x)] = true
				walk(x)
			}
		}
	}
	walk(v)
	return out
}

// tidyKinds writes an answer the way its question keeps it when there is only
// one way to read it: a number in a text, one choice where several may be.
// What is sent back as the case has it stays: a flow may compare with it.
func tidyKinds(f *store.Form, data, held map[string]any) {
	var walk func(fs []map[string]any, row map[string]any)
	walk = func(fs []map[string]any, row map[string]any) {
		for _, fd := range fs {
			k := strOf(fd["key"])
			v, there := row[k]
			if !there || v == nil {
				continue
			}
			switch t := strOf(fd["type"]); t {
			case "text", "textarea", "select", "radio", "user", "org":
				if choiceFrom(fd) != nil {
					continue
				}
				switch x := v.(type) {
				case float64:
					row[k] = strconv.FormatFloat(x, 'f', -1, 64)
				case bool:
					row[k] = strconv.FormatBool(x)
				}
			case "multiselect":
				if x, ok := v.(string); ok && x != "" {
					row[k] = []any{x}
				}
			case "file":
				if x, ok := v.(map[string]any); ok {
					row[k] = []any{x}
				}
			case "table":
				cols := subFields(fd, "columns")
				for _, r := range listIn(v) {
					if m, ok := r.(map[string]any); ok {
						walk(cols, m)
					}
				}
			}
		}
	}
	var changed []map[string]any
	for _, fd := range fields(f) {
		if k := strOf(fd["key"]); held[k] == nil || asJSON(held[k]) != asJSON(data[k]) {
			changed = append(changed, fd)
		}
	}
	walk(changed, data)
}

// exactTo is how far whole numbers are kept as they are written: beyond it
// 1234567890123456789 becomes ...800. Such a number is a name, not an amount.
const exactTo = 1<<53 - 1

func wrongKind(fd map[string]any, v any, at string, depth int, known map[string]bool) []string {
	bad := func(what string) []string {
		if known[asJSON(v)] {
			return nil
		}
		return []string{at + ": " + what}
	}
	switch t := strOf(fd["type"]); t {
	case "consent", "score": // the form checks these for everybody
	case "number", "money": // and that these are numbers
		if n, ok := v.(float64); ok && math.Abs(n) > exactTo {
			return bad("the number is too long to be kept exactly")
		}
	case "checkbox":
		if _, ok := v.(bool); !ok {
			return bad("must be yes or no")
		}
	case "date":
		if x, ok := v.(string); !ok || !plainDay(x) {
			return bad("must be a day such as 2027-01-31")
		}
	case "file":
		l, ok := v.([]any)
		if !ok || len(fileRefs(l)) != len(l) {
			return bad("must be a list of files as they were answered when they were sent")
		}
	case "multiselect":
		l, ok := v.([]any)
		if !ok || slices.ContainsFunc(l, func(x any) bool { _, ok := x.(string); return !ok }) {
			return bad("must be a list of choices")
		}
		if depth > 0 && !allowedOption(fd, v) {
			return bad("not an allowed option")
		}
	case "table":
		rows, _ := v.([]any)
		var errs []string
		for i, r := range rows {
			row, _ := r.(map[string]any)
			for _, c := range subFields(fd, "columns") {
				if x := row[strOf(c["key"])]; specAsks(c) && !emptyValue(x) {
					errs = append(errs, wrongKind(c, x, fmt.Sprintf("%s, row %d, %v", at, i+1, c["label"]), depth+1, known)...)
				}
			}
			if len(errs) > 20 {
				break
			}
		}
		return errs
	case "select", "radio":
		if _, ok := v.(string); !ok && choiceFrom(fd) == nil { // a code of a list may come as a number
			return bad("must be one of the choices")
		}
	default:
		x, ok := v.(string)
		if !ok {
			return bad("must be text")
		}
		if depth == 0 || t != "text" && t != "textarea" { // outside tables the form looks at these itself
			return nil
		}
		n := len([]rune(x))
		if mn, ok := fd["minLen"].(float64); ok && n < int(mn) {
			return bad(fmt.Sprintf("at least %d characters", int(mn)))
		}
		if mx, ok := fd["maxLen"].(float64); ok && n > int(mx) {
			return bad(fmt.Sprintf("at most %d characters", int(mx)))
		}
		if p := strOf(fd["pattern"]); p != "" {
			if re, err := wholePattern(p); err == nil && !re.MatchString(x) {
				return bad("wrong format")
			}
		}
	}
	return nil
}

// plainDay says whether this is a day, alone or with its time. After 2400 the
// year is one of the Buddhist era that nobody turned into a common one.
func plainDay(x string) bool {
	return dayOf(x) != "" && x[:4] < "2400" && (len(x) == 10 || x[10] == 'T')
}

// dataKinds holds values that come into a case without a form (it is opened
// with them, or somebody who manages it puts them right) to the kinds of the
// case data: a day is a day there too. What can be read in one way only is
// written that way. ours says which values were sent just now; the others came
// from another case and stay as they are.
func (s *Service) dataKinds(ctx context.Context, p *bpmn.Process, v *store.Version, vars map[string]any, ours func(key string) bool) error {
	if v.Model == nil || len(vars) == 0 {
		return nil
	}
	m := v.Model
	for _, key := range s.formKeys(ctx, p, v) { // a form may take more choices than the data names
		if f, err := s.FormOf(ctx, v.ID, key); err == nil {
			m = asTheForm(m, f)
		}
	}
	var errs []string
	for _, f := range m.Data {
		x, there := vars[f.Key]
		if !there || emptyValue(x) || f.Calc != "" || !ours(f.Key) {
			continue
		}
		if _, several := x.([]any); !several && f.Type == "list" && len(f.Columns) == 0 { // one choice, one file
			x = []any{x}
		}
		err := halfNumber(f, x)
		if err == nil {
			x, err = coerce(f, x)
		}
		if err == nil && f.Type == "date" && !plainDay(fmt.Sprint(x)) {
			err = fmt.Errorf("must be a date (YYYY-MM-DD)")
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", firstNonEmpty(f.Label, f.Key), err))
			continue
		}
		vars[f.Key] = x
	}
	if len(errs) > 0 {
		return invalid("%s", strings.Join(errs, "; "))
	}
	return nil
}

// halfNumber refuses a text that only begins with a number, also in rows: of
// "12 months" coerce keeps the twelve, and nobody would know of the rest.
func halfNumber(f store.DataField, v any) error {
	switch x := v.(type) {
	case string:
		if f.Type != "number" && f.Type != "money" {
			return nil
		}
		if _, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(x, ",", "")), 64); err != nil {
			return fmt.Errorf("must be a number")
		}
	case []any:
		for i, r := range x {
			row, _ := r.(map[string]any)
			for _, c := range f.Columns {
				if emptyValue(row[c.Key]) {
					continue
				}
				if err := halfNumber(c, row[c.Key]); err != nil {
					return fmt.Errorf("row %d, %s: %w", i+1, c.Label, err)
				}
			}
		}
	}
	return nil
}
