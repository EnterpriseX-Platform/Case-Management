package app

// Facts about the organisation of a case as fields: org.code, org.parent (its
// ministry), org.type and org.attr.<key> for whatever the administrator keeps.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// caseOrgs answers for the organisations of many cases.
type caseOrgs struct {
	by      map[string]*store.Organization
	parents map[string]bool
	fields  map[string]string // version -> the field that names the organisation of its cases
}

// orgFact is one fact about the organisation of a case. Where the case took
// its organisation from a field the person may not see, there is none.
func (v *Viewer) orgFact(ctx context.Context, c *store.Case, fact string) any {
	if v.orgs == nil {
		v.orgs = &caseOrgs{by: map[string]*store.Organization{}, parents: map[string]bool{}, fields: map[string]string{}}
		os, _ := v.s.S.ListOrgs(ctx)
		for _, o := range os {
			v.orgs.by[o.Code], v.orgs.parents[o.Parent] = o, true
		}
	}
	if c.Organization == "" {
		return nil
	}
	from, known := v.orgs.fields[c.VersionID]
	if !known {
		if ver, err := v.s.S.GetVersion(ctx, c.VersionID); err == nil && ver.Model != nil {
			for _, f := range ver.Model.Data {
				if f.CaseOrganization {
					from = f.Key
				}
			}
		}
		v.orgs.fields[c.VersionID] = from
	}
	if from != "" && c.Instance != nil && c.Instance.Vars[from] != nil && fmt.Sprint(v.Field(ctx, c, from)) != fmt.Sprint(c.Instance.Vars[from]) {
		return nil
	}
	if fact == "code" {
		return c.Organization
	}
	o := v.orgs.by[c.Organization]
	if o == nil {
		return nil
	}
	out := ""
	switch key, attr := strings.CutPrefix(fact, "attr."); {
	case attr:
		out = o.Attrs[key]
	case fact == "parent":
		if out = o.Parent; out == "" && v.orgs.parents[o.Code] {
			out = o.Code // a ministry's own cases count for the ministry
		}
	case fact == "type":
		out = o.Type
	}
	if out == "" {
		return nil
	}
	return out
}

// orgFacts lists what can be asked about organisations here, with the values
// there are to choose from.
func orgFacts(os []*store.Organization) []store.DataField {
	name, types, parents, attrs := map[string]string{}, map[string]bool{}, map[string]bool{}, map[string]map[string]bool{}
	for _, o := range os {
		name[o.Code] = o.Name
	}
	for _, o := range os {
		if o.Type != "" {
			types[o.Type] = true
		}
		if o.Parent != "" {
			parents[o.Parent] = true
		}
		for k, v := range o.Attrs {
			if v == "" {
				continue
			}
			if attrs[k] == nil {
				attrs[k] = map[string]bool{}
			}
			attrs[k][v] = true
		}
	}
	options := func(set map[string]bool, label func(string) string) []store.Option {
		var out []store.Option
		for k := range set {
			out = append(out, store.Option{Value: k, Label: firstNonEmpty(label(k), k)})
		}
		slices.SortFunc(out, func(a, b store.Option) int { return strings.Compare(a.Label, b.Label) })
		return out
	}
	same := func(x string) string { return x }
	var out []store.DataField
	add := func(key, label string, set map[string]bool, words func(string) string) {
		if len(set) > 0 {
			out = append(out, store.DataField{Key: key, Label: label, Type: "enum", Options: options(set, words)})
		}
	}
	if len(os) > 0 {
		codes := map[string]bool{}
		if len(os) <= 1000 {
			for _, o := range os {
				codes[o.Code] = true
			}
		}
		out = append(out, store.DataField{Key: "org.code", Label: fieldWords["org.code"], Type: "enum", Options: options(codes, func(c string) string { return name[c] })})
	}
	add("org.parent", fieldWords["org.parent"], parents, func(c string) string { return name[c] })
	add("org.type", fieldWords["org.type"], types, same)
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		add("org.attr."+k, k, attrs[k], same)
	}
	return out
}

// usesOrgs reports whether a widget or its filter asks about organisations.
func usesOrgs(w store.Widget, f DashFilter) bool {
	found := false
	dashFieldsOf(&store.Dashboard{Widgets: []store.Widget{w}, Where: slices.Concat(f.Where, f.Match)}, func(_, _, field string) {
		found = found || strings.HasPrefix(field, "org.")
	})
	return found
}

func (s *Service) addOrgNames(ctx context.Context, names dashNames) {
	if os, err := s.S.ListOrgs(ctx); err == nil {
		for _, o := range os {
			names["org:"+o.Code] = o.Name
		}
	}
}
