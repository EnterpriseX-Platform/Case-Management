package app

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The description of the API tells other systems what kind of value every
// question takes. A page can only send that kind; a program can send anything.
// So what comes from a system is held to it: a day is a day, a file is one that
// was stored here. The checks of the form itself follow as for everybody.
func specKinds(f *store.Form, data map[string]any, shown []string) error {
	var errs []string
	for _, fd := range fields(f) {
		k := strOf(fd["key"])
		if v := data[k]; specAsks(fd) && !slices.Contains(shown, k) && !emptyValue(v) {
			errs = append(errs, wrongKind(fd, v, fmt.Sprint(fd["label"]), 0)...)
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

func wrongKind(fd map[string]any, v any, at string, depth int) []string {
	bad := func(what string) []string { return []string{at + ": " + what} }
	switch t := strOf(fd["type"]); t {
	case "number", "money", "consent", "score": // the form checks these for everybody
	case "checkbox":
		if _, ok := v.(bool); !ok {
			return bad("must be yes or no")
		}
	case "date":
		if x, ok := v.(string); !ok || dayOf(x) == "" {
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
					errs = append(errs, wrongKind(c, x, fmt.Sprintf("%s, row %d, %v", at, i+1, c["label"]), depth+1)...)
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
			if re, err := regexp.Compile("^(?:" + p + ")$"); err == nil && !re.MatchString(x) {
				return bad("wrong format")
			}
		}
	}
	return nil
}
