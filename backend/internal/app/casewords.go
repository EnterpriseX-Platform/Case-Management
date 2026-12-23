package app

import (
	"context"
	"maps"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The history of a case names fields and roles by their keys. The words
// people know them by go out beside: labels (key to label) in each entry that
// holds values, roleName where a role stands. Only what is left after the
// hidden fields were taken out gets a label, so none of those is told.

// fieldWords are the labels of all fields of a version: of the data model
// first, then of the forms, which may ask for more than the model names.
func (s *Service) fieldWords(ctx context.Context, v *store.Version) map[string]string {
	out := map[string]string{}
	add := func(fs []store.DataField) {
		for _, f := range fs {
			if f.Label != "" && f.Label != f.Key && out[f.Key] == "" {
				out[f.Key] = f.Label
			}
		}
	}
	if v == nil {
		return out
	}
	add(s.ShownFields(ctx, v, nil))
	if p, _, err := s.Process(ctx, v.ID); err == nil {
		for _, k := range s.formKeys(ctx, p, v) {
			if f, err := s.FormOf(ctx, v.ID, k); err == nil {
				add(formFieldDefs(f))
			}
		}
	}
	return out
}

// CaseWords puts the words into the entries and events of a case (copies:
// what is kept stays as it was written) and gives the names of the roles that
// stand in them and in the work of the case.
func (s *Service) CaseWords(ctx context.Context, v *store.Version, audit []*store.Audit, events []*store.EventRec, work []*store.Work) map[string]string {
	labels, roles := s.fieldWords(ctx, v), map[string]string{}
	role := func(r string) string {
		if r == "" {
			return ""
		}
		if n := s.roleName(ctx, r); n != plainRole(r) {
			roles[r] = n
			return n
		}
		return ""
	}
	told := func(d map[string]any) map[string]any {
		own := map[string]string{}
		note := func(m map[string]any) {
			for k := range m {
				if l := labels[k]; l != "" {
					own[k] = l
				}
			}
		}
		for _, k := range []string{"before", "after", "data", "vars"} {
			if m, ok := d[k].(map[string]any); ok {
				note(m)
			}
		}
		r, _ := d["role"].(string)
		name := role(r)
		if len(own) == 0 && name == "" {
			return d
		}
		c := maps.Clone(d)
		if _, there := c["labels"]; !there && len(own) > 0 {
			c["labels"] = own
		}
		if name != "" {
			c["roleName"] = name
		}
		return c
	}
	for i, a := range audit {
		c := *a
		c.Data = told(a.Data)
		audit[i] = &c
	}
	for i, e := range events {
		c := *e
		c.Data = told(e.Data)
		events[i] = &c
	}
	for _, w := range work {
		role(w.Role)
	}
	return roles
}
