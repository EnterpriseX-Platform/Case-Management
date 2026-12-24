package app

import (
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Every question of the forms is data of the case: letters, messages, lists
// and rights can use it without anybody defining it a second time. In a draft
// the case data holds an entry for each (DataField.Form names the form). Its
// kind and choices follow the form; its name for the office, personal-data
// class and where it shows are given in the case data and stay. What a
// designer defined by hand under the same key wins. A published version is
// left as it was published.

var formToData = map[string]string{"textarea": "longtext", "select": "enum", "radio": "enum", "checkbox": "boolean",
	"consent": "boolean", "multiselect": "list", "table": "list", "case": "reference"}

// asData is a question as a field of the case data.
func asData(d store.DataField) store.DataField {
	d.Type = firstNonEmpty(formToData[d.Type], d.Type)
	cols := slices.Clone(d.Columns)
	d.Columns = nil
	for _, c := range cols {
		if c = asData(c); fieldPattern.MatchString(c.Key) {
			d.Columns = append(d.Columns, c)
		}
	}
	// a choice whose options nobody wrote yet, or anything else the case data
	// cannot say, is kept as plain text
	if _, err := checkDataFields([]store.DataField{d}, 0); err != nil {
		d.Type, d.Columns, d.Options, d.From = "text", nil, nil, nil
	}
	return d
}

// questions are the fields the forms with these keys ask for, first asked first.
func (s *Service) questions(ctx context.Context, versionID string, keys []string) []store.DataField {
	var out []store.DataField
	seen := map[string]int{}
	for _, k := range keys {
		f, err := s.FormOf(ctx, versionID, k)
		if err != nil {
			continue
		}
		for _, d := range formFieldDefs(f) {
			if systemVars[d.Key] || !fieldPattern.MatchString(d.Key) {
				continue
			}
			d = asData(d)
			d.Form = k
			if i, ok := seen[d.Key]; ok { // asked twice: the one that knows more, such as the choices
				if out[i].Type == "text" && d.Type != "text" || len(out[i].Columns) < len(d.Columns) {
					d.Form = out[i].Form
					out[i] = d
				}
				continue
			}
			seen[d.Key] = len(out)
			out = append(out, d)
		}
	}
	return out
}

// withQuestions is the case data with every question of these forms in it.
// gone: entries of questions that are not asked any more are left out.
func withQuestions(data, asked []store.DataField, gone bool) []store.DataField {
	out := make([]store.DataField, 0, len(data)+len(asked))
	have := map[string]bool{}
	for _, d := range data {
		if d.Form != "" {
			i := slices.IndexFunc(asked, func(x store.DataField) bool { return x.Key == d.Key })
			if i < 0 && gone {
				continue
			}
			if i >= 0 {
				d = keepOffice(asked[i], d)
			}
		}
		if have[d.Key] {
			continue
		}
		have[d.Key] = true
		out = append(out, d)
	}
	for _, d := range asked {
		if !have[d.Key] {
			have[d.Key] = true
			out = append(out, d)
		}
	}
	return out
}

// keepOffice is the question of now with what the office set about it.
func keepOffice(now, was store.DataField) store.DataField {
	if was.Named && strings.TrimSpace(was.Label) != "" {
		now.Label, now.Named = was.Label, true
	}
	now.Personal, now.Purpose, now.Summary, now.Searchable = was.Personal, was.Purpose, was.Summary, was.Searchable
	now.HiddenFor, now.ReadOnlyFor, now.Mask, now.UnmaskFor, now.LogView = was.HiddenFor, was.ReadOnlyFor, was.Mask, was.UnmaskFor, was.LogView
	now.CaseOrganization = was.CaseOrganization && now.Type == "org"
	now.Help, now.LabelEn, now.UnitEn = was.Help, was.LabelEn, was.UnitEn
	return now
}

// drafted is a version as its author sees it: in a draft every question is
// part of the case data. Others are given back untouched.
func (s *Service) drafted(ctx context.Context, v *store.Version) *store.Version {
	if v == nil || v.Status != store.Draft {
		return v
	}
	return s.asked2data(ctx, v)
}

func (s *Service) asked2data(ctx context.Context, v *store.Version) *store.Version {
	asked := s.questions(ctx, v.ID, s.formsInOrder(ctx, v.ID))
	if v.Model == nil && len(asked) == 0 {
		return v
	}
	x, m := *v, store.CaseModel{}
	if v.Model != nil {
		m = *v.Model
	}
	m.Data = withQuestions(m.Data, asked, true)
	x.Model = &m
	return &x
}

// VersionOf is a version for its author.
func (s *Service) VersionOf(ctx context.Context, id string) (*store.Version, error) {
	v, err := s.S.GetVersion(ctx, id)
	return s.drafted(ctx, v), err
}
