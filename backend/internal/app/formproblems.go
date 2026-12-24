package app

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// What is wrong in the forms of a version: conditions somebody began and did
// not finish stop it; words a new field starts with, and two questions that
// write over each other, are told.

var (
	openRe   = regexp.MustCompile(`\b` + engine.Unfinished + `\b`)
	sampleRe = regexp.MustCompile(`(?i)^(option [ab]|ตัวเลือก ?(ก|ข|a|b|1|2))$`)
	firstRe  = regexp.MustCompile(`^option[AB]?$`)
)

// openCond: a rule of a picked condition compares with nothing.
func openCond(v any) bool {
	c, _ := v.(map[string]any)
	return slices.ContainsFunc(subFields(c, "rules"), func(r map[string]any) bool {
		op := strOf(r["op"])
		return strOf(r["field"]) == "" || op != "empty" && op != "filled" && strOf(r["other"]) == "" && (r["value"] == nil || r["value"] == "")
	})
}

func openIn(fd map[string]any) bool {
	return openCond(fd["show"]) || openCond(fd["lock"]) ||
		slices.ContainsFunc([]string{"visibleIf", "lockIf", "calc"}, func(k string) bool { return openRe.MatchString(strOf(fd[k])) }) ||
		slices.ContainsFunc(subFields(fd, "columns"), openIn)
}

// samples are the words of a field that nobody has replaced.
func samples(fd map[string]any) (out []string) {
	if fd["sample"] == true {
		out = append(out, strOf(fd["label"]))
	}
	if choiceFrom(fd) == nil {
		for _, o := range subFields(fd, "options") {
			if o["sample"] == true || firstRe.MatchString(strOf(o["value"])) && sampleRe.MatchString(strings.TrimSpace(strOf(o["label"]))) {
				out = append(out, strOf(o["label"]))
			}
		}
	}
	for _, c := range subFields(fd, "columns") {
		out = append(out, samples(c)...)
	}
	return out
}

func (s *Service) checkForms(ctx context.Context, v *store.Version, mine, told map[string]bool, say func(level, code, node string, args ...string)) {
	type place struct {
		form string
		fd   map[string]any
	}
	at := map[string]place{}
	for _, k := range s.formsInOrder(ctx, v.ID) {
		f, err := s.FormOf(ctx, v.ID, k)
		if err != nil {
			continue
		}
		if c := calcCircle(fields(f)); c != nil { // saved before this was looked at
			say("warning", "form-circle", "", "form", f.Name, "formKey", k, "field", c[0], "fields", arrows(c))
		}
		pages, _ := f.Schema["pages"].([]any)
		for _, x := range pages {
			if pg, _ := x.(map[string]any); openCond(pg["skip"]) || openRe.MatchString(strOf(pg["skipIf"])) {
				say("error", "form-open", "", "form", f.Name, "formKey", k, "field", strOf(pg["title"]))
			}
		}
		for _, fd := range fields(f) {
			key, label := strOf(fd["key"]), firstNonEmpty(strOf(fd["label"]), strOf(fd["key"]))
			if openIn(fd) {
				say("error", "form-open", "", "form", f.Name, "formKey", k, "field", label)
			}
			if w := samples(fd); len(w) > 0 {
				say("warning", "form-sample", "", "form", f.Name, "formKey", k, "field", label, "words", strings.Join(w, ", "))
			}
			if onlyShows(fd) || told[key] {
				continue
			}
			was, ok := at[key]
			if !ok {
				at[key] = place{f.Name, fd}
				continue
			}
			if mine[key] || fd["same"] == true || was.fd["same"] == true || sameQuestion(was.fd, fd) {
				continue
			}
			say("warning", "form-shared", "", "field", fmt.Sprint(was.fd["label"]), "form", was.form, "field2", label, "form2", f.Name, "formKey", k)
		}
	}
}

// sameQuestion: two forms ask for the same thing in the same words.
func sameQuestion(a, b map[string]any) bool {
	kind := func(m map[string]any) string { return firstNonEmpty(formToData[strOf(m["type"])], strOf(m["type"])) }
	return kind(a) == kind(b) && strings.TrimSpace(strOf(a["label"])) == strings.TrimSpace(strOf(b["label"]))
}
