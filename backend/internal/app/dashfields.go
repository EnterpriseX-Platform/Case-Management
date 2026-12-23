package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// DashSubject is one case type as a dashboard sees it: its stages and what
// its cases hold. Columns of tables stand as "<table>.<column>" (their
// total) and "<table>.#" (the number of rows).
type DashSubject struct {
	Key    string            `json:"key"`
	Name   string            `json:"name"`
	Stages []store.Option    `json:"stages"`
	Fields []store.DataField `json:"fields"`
}

// DashboardFields lists what can be counted, per case type the person may see.
func (s *Service) DashboardFields(ctx context.Context, by Actor) ([]DashSubject, error) {
	if !s.AreaAllowed(ctx, by, "dashboards", "view") {
		return nil, ErrForbidden
	}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	var orgs []store.Option // organisations are chosen by name
	if os, err := s.S.ListOrgs(ctx); err == nil && len(os) <= 1000 {
		for _, o := range os {
			orgs = append(orgs, store.Option{Value: o.Code, Label: o.Name})
		}
	}
	out := []DashSubject{}
	for _, p := range ps {
		if !s.TypeAccess(ctx, by, p.Key).Can("view") {
			continue
		}
		vs, err := s.S.ListVersions(ctx, p.Key)
		if err != nil {
			return nil, err
		}
		d := DashSubject{Key: p.Key, Name: p.Name, Stages: []store.Option{}, Fields: []store.DataField{}}
		seen, stages := map[string]bool{}, map[string]bool{}
		for _, v := range vs { // newest first: its words win
			if (v.Status != store.Published && v.Status != store.Deprecated) || v.Model == nil {
				continue
			}
			for _, st := range v.Model.Stages {
				if !stages[st.Key] {
					stages[st.Key] = true
					d.Stages = append(d.Stages, store.Option{Value: st.Key, Label: st.Name})
				}
			}
			hide := s.fieldRules(ctx, v.ID, "")
			for _, f := range s.CaseFields(ctx, v) {
				if r := hide[f.Key]; seen[f.Key] || (r != nil && !superuser(by) && len(r.hidden) > 0 && anyOf(by, r.hidden)) {
					continue
				}
				seen[f.Key] = true
				if len(f.Columns) == 0 {
					if f.Type != "list" && f.Type != "file" && f.Type != "table" {
						if f.Type == "org" {
							f.Options = orgs
						}
						d.Fields = append(d.Fields, store.DataField{Key: f.Key, Label: f.Label, Type: f.Type, Options: f.Options})
					}
					continue
				}
				eachColumn(f, func(path, label, kind string) {
					if kind != "" {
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

// eachColumn walks the columns of a table, and of tables inside it: their path
// ("lots.lines.price"), their label ("Lots: Lines: Price") and what can be
// done with them: count (rows, "lots.#"), number, money, or "" (nothing).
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
		if c.Type == "number" || c.Type == "money" {
			kind = c.Type
		}
		do(c.Key, c.Label, kind)
	}
}
