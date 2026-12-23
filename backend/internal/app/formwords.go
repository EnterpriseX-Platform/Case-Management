package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// checkWords refuses a new field with a name no condition could ever read. One
// that was saved long ago stays, so that the form can still be changed.
func checkWords(f, was *store.Form) error {
	old := map[string]bool{}
	if was != nil {
		for _, fd := range fields(was) {
			old[strOf(fd["key"])] = true
		}
	}
	for _, fd := range fields(f) {
		if k := strOf(fd["key"]); engine.ReservedWord(k) && !old[k] {
			return invalid("%s: %q is a word of conditions and cannot be the key of a field", firstNonEmpty(strOf(fd["label"]), k), k)
		}
	}
	return nil
}

// sortOf puts together the kinds of questions that hold the same sort of value.
func sortOf(d store.DataField) string {
	switch d.Type {
	case "text", "textarea", "longtext", "select", "radio", "enum", "email", "phone", "url":
		return "text"
	case "number", "money":
		return "number"
	case "checkbox", "boolean", "consent":
		return "yes or no"
	case "multiselect", "list", "table":
		if len(d.Columns) > 0 || d.Type == "table" {
			return "table"
		}
		return "several choices"
	}
	return d.Type
}

// checkKeys: two forms that keep different kinds of values in one place would
// destroy each other's answers, and a field called like a word of the language
// cannot be asked for. What a form only shows destroys nothing. It gives back
// the keys it spoke about, so that nothing is said twice.
func (s *Service) checkKeys(ctx context.Context, v *store.Version, say func(level, code, node string, args ...string)) map[string]bool {
	type at struct {
		d    store.DataField
		form *store.Form
	}
	first, told := map[string]at{}, map[string]bool{}
	for _, k := range s.formsInOrder(ctx, v.ID) {
		f, err := s.FormOf(ctx, v.ID, k)
		if err != nil {
			continue
		}
		for _, fd := range fields(f) {
			if onlyShows(fd) {
				continue
			}
			for _, d := range formFieldDefs(&store.Form{Schema: map[string]any{"fields": []any{fd}}}) {
				if engine.ReservedWord(d.Key) && !told[d.Key] {
					told[d.Key] = true
					say("error", "key-word", "", "field", d.Label, "form", f.Name, "formKey", k, "key", d.Key)
				}
				was, ok := first[d.Key]
				if !ok {
					first[d.Key] = at{d, f}
				} else if a, b := sortOf(was.d), sortOf(d); a != b && !told[d.Key] {
					told[d.Key] = true
					say("error", "key-types", "", "field", was.d.Label, "form", was.form.Name, "field2", d.Label, "form2", f.Name, "formKey", k)
				}
			}
		}
	}
	return told
}

// onlyShows: the form never writes what stands in this field.
func onlyShows(fd map[string]any) bool {
	return shownOnly(fd) || fd["type"] == "display" || fd["readOnly"] == true || strOf(fd["calc"]) != ""
}

// checkRepeat looks at a step done in rounds.
func (s *Service) checkRepeat(ctx context.Context, v *store.Version, n *bpmn.Node, x *engine.Repeat, say func(level, code, node string, args ...string)) {
	if err := x.Check(); err != nil {
		say("error", "flow", n.ID, "why", err.Error())
	}
	if key := s.formAt(ctx, v.ID, n); key != "" {
		if f, err := s.FormOf(ctx, v.ID, key); err == nil {
			for _, d := range formFieldDefs(f) {
				if slices.Contains(engine.RoundVars, d.Key) {
					say("error", "flow", n.ID, "why", fmt.Sprintf("%q of form %q has the key %q, which a step done in rounds needs itself", d.Label, f.Name, d.Key))
				}
			}
		}
	}
	if x.From == "" {
		return
	}
	i := slices.IndexFunc(s.ShownFields(ctx, v, nil), func(d store.DataField) bool { return d.Key == x.From && d.Type == "date" })
	if i < 0 {
		say("error", "flow", n.ID, "why", fmt.Sprintf("the rounds are counted from %q, which is not a date of the case", x.From))
	}
}
