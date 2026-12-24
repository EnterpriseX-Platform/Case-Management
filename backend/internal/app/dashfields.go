package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// DashSubject is one case type as a dashboard sees it: its stages and what
// its cases hold. Columns of tables stand as "<table>.<column>" (their
// total) and "<table>.#" (the number of rows).
type DashSubject struct {
	Key       string            `json:"key"`
	ProcessID string            `json:"processId,omitempty"`
	Name      string            `json:"name"`
	Stages    []store.Option    `json:"stages"`
	Fields    []store.DataField `json:"fields"`
	// Tables are the fields whose rows can be counted, with their columns.
	Tables []store.DataField `json:"tables,omitempty"`
	// Facts are what is known about the organisation of a case (org.*).
	Facts []store.DataField `json:"facts,omitempty"`
}

// DashboardFields lists what can be counted, per case type the person may see.
func (s *Service) DashboardFields(ctx context.Context, by Actor) ([]DashSubject, error) {
	if !s.AreaAllowed(ctx, by, "dashboards", "view") {
		return nil, ErrForbidden
	}
	return s.caseSubjects(ctx, by)
}

// caseSubjects are the case types a person may see, with their stages and fields.
func (s *Service) caseSubjects(ctx context.Context, by Actor) ([]DashSubject, error) {
	return s.subjects(ctx, by, func(_ *store.Version, f store.DataField) bool {
		return f.Type != "list" && f.Type != "file" && f.Type != "table"
	})
}

// subjects lists the case types a person may see with those of their fields
// that are wanted.
func (s *Service) subjects(ctx context.Context, by Actor, wanted func(*store.Version, store.DataField) bool) ([]DashSubject, error) {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	var orgs []store.Option // organisations are chosen by name
	var facts []store.DataField
	if os, err := s.S.ListOrgs(ctx); err == nil {
		facts = orgFacts(os)
		for _, o := range os {
			if len(os) <= 1000 {
				orgs = append(orgs, store.Option{Value: o.Code, Label: o.Name})
			}
		}
	}
	out := []DashSubject{}
	for _, p := range ps {
		if !s.TypeAccess(ctx, by, p.Key).Can("view") {
			continue
		}
		vs, err := s.versionsOf(ctx, p.Key)
		if err != nil {
			return nil, err
		}
		d := DashSubject{Key: p.Key, ProcessID: p.ID, Name: p.Name, Stages: []store.Option{}, Fields: []store.DataField{}, Facts: facts}
		seen, stages := map[string]bool{}, map[string]bool{}
		for _, v := range vs { // newest first: its words win
			if v.Status != store.Published && v.Status != store.Deprecated {
				continue
			}
			var ss []store.Stage
			if v.Model != nil {
				ss = v.Model.Stages
			}
			for _, st := range ss {
				if !stages[st.Key] {
					stages[st.Key] = true
					d.Stages = append(d.Stages, store.Option{Value: st.Key, Label: st.In(langOf(ctx))})
				}
			}
			var hide map[string]*fieldRule // nothing is hidden from who may see everything
			if !superuser(by) {
				hide = s.fieldRules(ctx, v.ID, "")
			}
			for _, f := range s.CaseFields(ctx, v) {
				if r := hide[f.Key]; seen[f.Key] || (r != nil && len(r.hidden) > 0 && anyOf(by, r.hidden)) {
					continue
				}
				seen[f.Key] = true
				f = f.In(langOf(ctx))
				if len(f.Columns) == 0 {
					if wanted(v, f) {
						if f.Type == "org" {
							f.Options = orgs
						}
						if f.From != nil {
							f.Options = s.listOptions(ctx, f.From.List, 1000)
						}
						d.Fields = append(d.Fields, store.DataField{Key: f.Key, Label: f.Label, Type: f.Type, Options: f.Options, Decimals: f.Decimals, Unit: f.Unit})
					}
					continue
				}
				d.Tables = append(d.Tables, tableOf(f, orgs))
				eachColumn(f, func(path, label, kind string) {
					if kind != "" && (kind != "file" || wanted(v, store.DataField{Key: path, Type: kind})) {
						d.Fields = append(d.Fields, store.DataField{Key: path, Label: label, Type: kind})
					}
				})
			}
		}
		if len(vs) > 0 {
			out = append(out, d)
		}
	}
	return out, nil
}

// tableOf is a table with the columns its rows can be counted by, each under
// the key it has as a field: "<table>.<column>".
func tableOf(f store.DataField, orgs []store.Option) store.DataField {
	out := store.DataField{Key: f.Key, Label: f.Label, Type: f.Type}
	for _, c := range f.Columns {
		if len(c.Columns) > 0 || c.Type == "list" || c.Type == "file" || c.Type == "table" {
			continue
		}
		x := store.DataField{Key: f.Key + "." + c.Key, Label: firstNonEmpty(c.Label, c.Key), Type: c.Type, Options: c.Options}
		if c.Type == "org" {
			x.Options = orgs
		}
		out.Columns = append(out.Columns, x)
	}
	return out
}

// eachColumn walks the columns of a table, and of tables inside it: their path
// ("lots.lines.price"), their label ("Lots: Lines: Price") and what can be
// done with them: count (rows, "lots.#"), number, money, file, or "" (nothing).
func eachColumn(f store.DataField, do func(path, label, kind string)) {
	if len(f.Columns) == 0 {
		return
	}
	do(f.Key+".#", f.Label, "count")
	for _, c := range f.Columns {
		c.Key, c.Label = f.Key+"."+c.Key, f.Label+": "+firstNonEmpty(c.Label, c.Key)
		if len(c.Columns) > 0 {
			eachColumn(c, do)
			continue
		}
		kind := ""
		if c.Type == "number" || c.Type == "money" || c.Type == "file" {
			kind = c.Type
		}
		do(c.Key, c.Label, kind)
	}
}
