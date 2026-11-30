package app

// Field access: hide, make read-only, mask and record views of single case
// data fields per role. Rules come from the case data model (they apply on
// every screen) and from form fields (they apply where the form is used).
// The server removes hidden values before anything is sent, so they cannot
// be read in the browser either. Admins and supervisors see everything.

import (
	"context"
	"fmt"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type fieldRule struct {
	hidden, readOnly, unmask []string
	mask, logView            bool
}

// fieldRules merges the data model's rules with a form's (form may add).
func (s *Service) fieldRules(ctx context.Context, versionID, formKey string) map[string]*fieldRule {
	out := map[string]*fieldRule{}
	get := func(k string) *fieldRule {
		if out[k] == nil {
			out[k] = &fieldRule{}
		}
		return out[k]
	}
	if v, err := s.S.GetVersion(ctx, versionID); err == nil && v.Model != nil {
		for _, f := range v.Model.Data {
			if len(f.HiddenFor)+len(f.ReadOnlyFor) == 0 && !f.Mask && !f.LogView {
				continue
			}
			r := get(f.Key)
			r.hidden, r.readOnly, r.unmask = append(r.hidden, f.HiddenFor...), append(r.readOnly, f.ReadOnlyFor...), append(r.unmask, f.UnmaskFor...)
			r.mask, r.logView = r.mask || f.Mask, r.logView || f.LogView
		}
	}
	if formKey != "" {
		if fm, err := s.S.GetForm(ctx, formKey); err == nil {
			for _, fd := range fields(fm) {
				k, _ := fd["key"].(string)
				hid, ro := strs(fd["hiddenFor"]), strs(fd["readOnlyFor"])
				mask, _ := fd["mask"].(bool)
				logv, _ := fd["logView"].(bool)
				if len(hid)+len(ro) == 0 && !mask && !logv {
					continue
				}
				r := get(k)
				r.hidden, r.readOnly = append(r.hidden, hid...), append(r.readOnly, ro...)
				r.unmask = append(r.unmask, strs(fd["unmaskFor"])...)
				r.mask, r.logView = r.mask || mask, r.logView || logv
			}
		}
	}
	return out
}

func strs(v any) []string {
	var out []string
	if l, ok := v.([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func anyOf(by Actor, roles []string) bool {
	for _, r := range roles {
		if r == "*" || by.Has(r) {
			return true
		}
	}
	return false
}

// FieldView is what a person may see and change of a case's data.
type FieldView struct {
	Hidden   map[string]bool
	ReadOnly map[string]bool
}

// RedactVars returns the case data a person may see: hidden fields removed,
// masked fields shortened. Viewing a logged field is audited.
func (s *Service) RedactVars(ctx context.Context, by Actor, c *store.Case, vars map[string]any, formKey string) (map[string]any, FieldView) {
	fv := FieldView{Hidden: map[string]bool{}, ReadOnly: map[string]bool{}}
	if superuser(by) {
		return vars, fv
	}
	rules := s.fieldRules(ctx, c.VersionID, formKey)
	if len(rules) == 0 {
		return vars, fv
	}
	out := make(map[string]any, len(vars))
	for k, v := range vars {
		out[k] = v
	}
	var viewed []string
	for k, r := range rules {
		switch {
		case anyOf(by, r.hidden):
			fv.Hidden[k] = true
			delete(out, k)
			continue
		case anyOf(by, r.readOnly):
			fv.ReadOnly[k] = true
		}
		if v, ok := out[k]; ok && v != nil {
			if r.mask && !anyOf(by, r.unmask) {
				out[k] = maskValue(v)
				fv.ReadOnly[k] = true
			} else if r.logView {
				viewed = append(viewed, k)
			}
		}
	}
	if len(viewed) > 0 {
		s.audit(ctx, by, "field.view", "case", c.ID, map[string]any{"fields": viewed})
	}
	return out, fv
}

func maskValue(v any) string {
	s := fmt.Sprint(v)
	r := []rune(s)
	if len(r) <= 4 {
		return strings.Repeat("•", len(r))
	}
	return strings.Repeat("•", len(r)-4) + string(r[len(r)-4:])
}

// checkWritable refuses submitted values for fields the person may not
// change (hidden, read-only or masked for them).
func (s *Service) checkWritable(ctx context.Context, by Actor, c *store.Case, formKey string, data map[string]any) error {
	if superuser(by) {
		return nil
	}
	_, fv := s.RedactVars(ctx, by, c, map[string]any{}, formKey)
	rules := s.fieldRules(ctx, c.VersionID, formKey)
	for k := range data {
		if fv.Hidden[k] || fv.ReadOnly[k] || (rules[k] != nil && rules[k].mask && !anyOf(by, rules[k].unmask)) {
			if old, ok := c.Instance.Vars[k]; ok && (fmt.Sprint(old) == fmt.Sprint(data[k]) || maskValue(old) == fmt.Sprint(data[k])) {
				delete(data, k) // unchanged (or masked) value sent back with the form: keep the stored one
				continue
			}
			return fmt.Errorf("%w: you cannot change %s", ErrForbidden, k)
		}
	}
	return nil
}

// RedactForm removes hidden fields from a form and marks read-only ones.
func RedactForm(f *store.Form, fv FieldView) *store.Form {
	if f == nil || (len(fv.Hidden) == 0 && len(fv.ReadOnly) == 0) {
		return f
	}
	cp := *f
	cp.Schema = map[string]any{}
	for k, v := range f.Schema {
		cp.Schema[k] = v
	}
	var keep []any
	for _, fd := range fields(f) {
		k, _ := fd["key"].(string)
		if fv.Hidden[k] {
			continue
		}
		if fv.ReadOnly[k] {
			c := map[string]any{}
			for a, b := range fd {
				c[a] = b
			}
			c["readOnly"] = true
			fd = c
		}
		keep = append(keep, fd)
	}
	cp.Schema["fields"] = keep
	return &cp
}

// RedactAudit removes hidden values from audit entries shown with a case.
func RedactAudit(as []*store.Audit, fv FieldView) []*store.Audit {
	if len(fv.Hidden) == 0 {
		return as
	}
	out := make([]*store.Audit, 0, len(as))
	for _, a := range as {
		if d, ok := a.Data["data"].(map[string]any); ok {
			c := *a
			c.Data = map[string]any{}
			for k, v := range a.Data {
				c.Data[k] = v
			}
			nd := map[string]any{}
			for k, v := range d {
				if !fv.Hidden[k] {
					nd[k] = v
				}
			}
			c.Data["data"] = nd
			a = &c
		}
		out = append(out, a)
	}
	return out
}

// FieldAccess is the access part of one case data field.
type FieldAccess struct {
	HiddenFor   []string `json:"hiddenFor,omitempty"`
	ReadOnlyFor []string `json:"readOnlyFor,omitempty"`
	Mask        bool     `json:"mask,omitempty"`
	UnmaskFor   []string `json:"unmaskFor,omitempty"`
	LogView     bool     `json:"logView,omitempty"`
}

// SetFieldAccess changes only the access settings of a version's data
// fields. It is allowed on published versions too (it is security
// configuration, not a change to the flow) and is audited.
func (s *Service) SetFieldAccess(ctx context.Context, by Actor, versionID string, in map[string]FieldAccess) (*store.Version, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	if v.Model == nil {
		return nil, invalid("this version has no case data")
	}
	for i := range v.Model.Data {
		f := &v.Model.Data[i]
		if a, ok := in[f.Key]; ok {
			f.HiddenFor, f.ReadOnlyFor, f.Mask, f.UnmaskFor, f.LogView = a.HiddenFor, a.ReadOnlyFor, a.Mask, a.UnmaskFor, a.LogView
		}
	}
	if err := s.S.PutVersion(ctx, v); err != nil {
		return nil, err
	}
	s.audit(ctx, by, "access.fields", "version", v.ID, map[string]any{"fields": in})
	return v, nil
}
