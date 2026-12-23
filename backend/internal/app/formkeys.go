package app

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Two forms of a micro app write into the same case. A copy of a form asks its
// own questions, so they get names of their own; what the form says about
// them (conditions, calculations, pages, signatures) speaks of the new ones.
// The builder does the same (frontend/packages/forms/src/formcopy.ts).

var wordsRe = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|[.#]?[A-Za-z_]\w*|\d\w*`)

// renameIn changes names in an expression; texts, and what stands after a dot, are left alone.
func renameIn(src string, to map[string]string) string {
	return wordsRe.ReplaceAllStringFunc(src, func(x string) string { return firstNonEmpty(to[x], x) })
}

var operandRe = regexp.MustCompile(`^(sum|count|days\+?|months\+?):(\w+)(:\w+)?(.*)$`)

func renameOperand(o string, to map[string]string) string {
	m := operandRe.FindStringSubmatch(o)
	if m == nil {
		return firstNonEmpty(to[o], o)
	}
	if m[3] != "" {
		m[3] = ":" + firstNonEmpty(to[m[3][1:]], m[3][1:])
	}
	return m[1] + ":" + firstNonEmpty(to[m[2]], m[2]) + m[3] + m[4]
}

func renameCond(v any, to map[string]string) {
	c, _ := v.(map[string]any)
	for _, r := range subFields(c, "rules") {
		for _, k := range []string{"field", "other"} {
			if x := strOf(r[k]); x != "" {
				r[k] = renameOperand(x, to)
			}
		}
	}
}

func renameAbout(fd map[string]any, to map[string]string) {
	renameCond(fd["show"], to)
	renameCond(fd["lock"], to)
	renameCond(fd["skip"], to)
	for _, k := range []string{"calc", "visibleIf", "lockIf", "skipIf"} {
		if x := strOf(fd[k]); x != "" {
			fd[k] = renameIn(x, to)
		}
	}
	for _, k := range dateLimits {
		if x, ok := strings.CutPrefix(strOf(fd[k]), "="); ok && to[x] != "" {
			fd[k] = "=" + to[x]
		}
	}
	into := func(v any) {
		m, _ := v.(map[string]any)
		for k, x := range m {
			if n := to[strOf(x)]; n != "" {
				m[k] = n
			}
		}
	}
	into(fd["copy"])
	if from, ok := fd["from"].(map[string]any); ok {
		if n := to[strOf(from["within"])]; n != "" {
			from["within"] = n
		}
		into(from["fill"])
	}
	if cols := subFields(fd, "columns"); len(cols) > 0 {
		inside := maps.Clone(to) // a column hides the field with the same name
		for _, c := range cols {
			delete(inside, strOf(c["key"]))
		}
		for _, c := range cols {
			renameAbout(c, inside)
		}
	}
}

// ownKeys gives the questions of a schema names that are not taken. Fields
// that show or change the same data on purpose keep theirs.
func ownKeys(schema map[string]any, taken map[string]bool, shared map[string]bool) {
	fs := fields(&store.Form{Schema: schema})
	all, to := maps.Clone(taken), map[string]string{}
	for _, fd := range fs {
		all[strOf(fd["key"])] = true
	}
	for _, fd := range fs {
		k := strOf(fd["key"])
		if !taken[k] || shownOnly(fd) || fd["type"] == "display" || fd["same"] == true || shared[k] || systemVars[k] || fd["readOnly"] == true && strOf(fd["calc"]) == "" {
			continue
		}
		base, n := firstNonEmpty(strings.TrimRight(k, "0123456789"), "field"), 2
		for ; all[fmt.Sprint(base, n)] || all[fmt.Sprint(base, n)+scoreSum]; n++ {
		}
		now := fmt.Sprint(base, n)
		all[now], to[k] = true, now
		if fd["type"] == "score" {
			to[k+scoreSum], to[k+scorePassed] = now+scoreSum, now+scorePassed
		}
	}
	for _, fd := range fs {
		renameAbout(fd, to)
		if n := to[strOf(fd["key"])]; n != "" {
			fd["key"] = n
		}
	}
	for _, x := range append(slices.Clone(subFields(schema, "pages")), subFields(schema, "sign")...) {
		renameAbout(x, to)
		if n := to[strOf(x["field"])]; n != "" {
			x["field"] = n
		}
	}
}

// keysOfForms are the names the forms of the organisation use, and those
// somebody defined as case data by hand: forms share these on purpose.
func (s *Service) keysOfForms(ctx context.Context) (taken, shared map[string]bool, err error) {
	taken, shared = map[string]bool{}, map[string]bool{}
	fs, err := s.Forms(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range fs {
		for _, d := range formFieldDefs(f) {
			taken[d.Key] = true
		}
	}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range ps {
		vs, err := s.S.ListVersions(ctx, p.Key)
		if err != nil {
			return nil, nil, err
		}
		for _, v := range vs {
			if v.Model == nil {
				continue
			}
			for _, d := range v.Model.Data {
				if taken[d.Key] = true; d.Form == "" {
					shared[d.Key] = true
				}
			}
		}
	}
	return taken, shared, nil
}
