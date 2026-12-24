package app

// The gallery of dashboards: who made each one and which apps show it, a copy
// to start from, and reading one that comes as a file, with the case types and
// fields that have another name here.

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// DashCard says of a dashboard what its own record does not.
type DashCard struct {
	Owner string   `json:"owner"` // the name of the person
	Apps  []string `json:"apps"`  // the keys of the apps that show it
}

type DashGallery struct {
	Cards map[string]DashCard `json:"cards"`
	Apps  []store.Option      `json:"apps"` // those that show one of them, with their names
}

// DashboardGallery is about the dashboards the person sees.
func (s *Service) DashboardGallery(ctx context.Context, by Actor) (*DashGallery, error) {
	ds, err := s.Dashboards(ctx, by)
	if err != nil {
		return nil, err
	}
	out := &DashGallery{Cards: map[string]DashCard{}, Apps: []store.Option{}}
	in := map[string][]string{} // dashboard -> apps
	if s.canBuildDashboards(ctx, by) {
		if in, err = s.dashboardApps(ctx, out); err != nil {
			return nil, err
		}
	}
	for _, d := range ds {
		apps := in[d.ID]
		if apps == nil {
			apps = []string{}
		}
		out.Cards[d.ID] = DashCard{Owner: firstNonEmpty(s.nameOf(ctx, d.Owner), d.Owner), Apps: apps}
	}
	out.Apps = slices.DeleteFunc(out.Apps, func(a store.Option) bool {
		return !slices.ContainsFunc(ds, func(d *store.Dashboard) bool { return contains(in[d.ID], a.Value) })
	})
	return out, nil
}

// dashboardApps finds the apps whose menu, first pages or pages show a dashboard.
func (s *Service) dashboardApps(ctx context.Context, g *DashGallery) (map[string][]string, error) {
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	pages, err := s.S.ListScreens(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, a := range as {
		g.Apps = append(g.Apps, store.Option{Value: a.Key, Label: a.Draft.Name.String()})
		see := func(kind, ref string) {
			refs := []string{ref}
			if kind == "page" {
				refs = nil
				for _, sc := range pages {
					if sc.Key == ref {
						refs = dashRefs(sc.Layout)
					}
				}
			} else if kind != "dashboard" {
				return
			}
			for _, r := range refs {
				if !contains(out[r], a.Key) {
					out[r] = append(out[r], a.Key)
				}
			}
		}
		for _, m := range a.Draft.Menu {
			see(m.Kind, m.Ref)
		}
		for _, h := range a.Draft.Homes {
			see(h.Kind, h.Ref)
		}
	}
	return out, nil
}

func cloneDashboard(d *store.Dashboard) (*store.Dashboard, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	out := &store.Dashboard{}
	return out, json.Unmarshal(raw, out)
}

// asNew takes off a dashboard what belongs to the one it was: whose it is, who
// sees it, where its report goes and that its changes need approval.
func asNew(d *store.Dashboard) {
	d.ID, d.Owner, d.Rev, d.UpdatedBy, d.Draft = "", "", 0, "", nil
	d.Roles, d.Report, d.Official = nil, nil, false
}

// CopyDashboard makes a new dashboard of the person's own from one they see.
func (s *Service) CopyDashboard(ctx context.Context, by Actor, dashID, name string) (*store.Dashboard, error) {
	if !s.canBuildDashboards(ctx, by) {
		return nil, ErrForbidden
	}
	x, err := s.Dashboard(ctx, by, dashID)
	if err != nil {
		return nil, err
	}
	d, err := cloneDashboard(x)
	if err != nil {
		return nil, err
	}
	asNew(d)
	if d.Name, d.NameEn = strings.TrimSpace(name), ""; d.Name == "" {
		d.Name, d.NameEn = x.Name, x.NameEn
	}
	return s.putDashboard(ctx, by, d, "copy", func(*store.Dashboard) error { return ErrForbidden })
}

// ---- a dashboard from a file

// DashMissing is a case type or field a file names that is not here.
type DashMissing struct {
	Kind    string   `json:"kind"`              // process | field
	Key     string   `json:"key"`               // the case type, or the field without a time unit
	Process string   `json:"process,omitempty"` // field: the case type it is about ("" = any)
	Panels  []string `json:"panels"`
}

// DashMatch says what stands here for what the file names.
type DashMatch struct {
	Processes map[string]string `json:"processes"`
	Fields    map[string]string `json:"fields"` // "<case type>|<field>" as in the file
}

// mapDashboard renames case types and fields everywhere in a dashboard.
func mapDashboard(d *store.Dashboard, m DashMatch) {
	process := func(p *string) {
		if to := m.Processes[*p]; to != "" && *p != "" {
			*p = to
		}
	}
	field := func(p string, f *string) {
		path, unit, timed := strings.Cut(*f, "|")
		to := firstNonEmpty(m.Fields[p+"|"+path], m.Fields["|"+path])
		if to == "" {
			return
		}
		if *f = to; timed {
			*f += "|" + unit
		}
	}
	rules := func(p string, rs []store.ViewRule) {
		for i := range rs {
			field(p, &rs[i].Field)
			if (rs[i].Field == "processKey" || rs[i].Field == "caseType") && rs[i].Value != "" {
				vs := strings.Split(rs[i].Value, ",")
				for j := range vs {
					process(&vs[j])
				}
				rs[i].Value = strings.Join(vs, ",")
			}
		}
	}
	rules(d.Process, d.Where)
	for i := range d.Filters {
		field(d.Process, &d.Filters[i].Field)
		rules(d.Process, d.Filters[i].First)
	}
	for i := range d.Widgets {
		w := &d.Widgets[i]
		p := firstNonEmpty(w.Process, d.Process)
		rules(p, w.Where)
		for _, f := range []*string{&w.GroupBy, &w.SplitBy, &w.DateField, &w.Rows, &w.Switch} {
			field(p, f)
		}
		for j := range w.Columns {
			field(p, &w.Columns[j])
		}
		for j := range w.Measures {
			x := &w.Measures[j]
			q := firstNonEmpty(w.Process, x.Process, d.Process)
			rules(q, x.Where)
			for _, f := range []*string{&x.Field, &x.GroupBy, &x.DateField} {
				field(q, f)
			}
			process(&x.Process)
		}
		process(&w.Process)
	}
	process(&d.Process)
}

// CheckDashboardFile lists what a dashboard from a file names and the person
// cannot find here.
func (s *Service) CheckDashboardFile(ctx context.Context, by Actor, d *store.Dashboard, m DashMatch) ([]DashMissing, error) {
	if !s.canBuildDashboards(ctx, by) {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(d.Name) == "" || d.Widgets == nil {
		return nil, invalid("this file is not an exported dashboard")
	}
	d, err := cloneDashboard(d)
	if err != nil {
		return nil, err
	}
	mapDashboard(d, m)
	subs, err := s.DashboardFields(ctx, by)
	if err != nil {
		return nil, err
	}
	out := []DashMissing{}
	note := func(kind, key, process, panel string) {
		i := slices.IndexFunc(out, func(x DashMissing) bool { return x.Kind == kind && x.Key == key && x.Process == process })
		if i < 0 {
			out = append(out, DashMissing{Kind: kind, Key: key, Process: process, Panels: []string{}})
			i = len(out) - 1
		}
		if panel != "" && !contains(out[i].Panels, panel) {
			out[i].Panels = append(out[i].Panels, panel)
		}
	}
	there := func(process string) bool {
		return process == "" || slices.ContainsFunc(subs, func(x DashSubject) bool { return x.Key == process })
	}
	ask := func(process, panel string) {
		if !there(process) {
			note("process", process, "", panel)
		}
	}
	ask(d.Process, "")
	for _, w := range d.Widgets {
		ask(w.Process, w.Title)
		for _, x := range w.Measures {
			ask(x.Process, w.Title)
		}
	}
	dashFieldsOf(d, func(panel, process, field string) {
		if process = firstNonEmpty(process, d.Process); !strings.HasPrefix(field, "data.") || !there(process) {
			return
		}
		path, _, _ := strings.Cut(field, "|")
		key := strings.TrimPrefix(path, "data.")
		for _, x := range subs {
			if process != "" && x.Key != process {
				continue
			}
			has := func(f store.DataField) bool { return f.Key == key }
			if slices.ContainsFunc(x.Fields, has) || slices.ContainsFunc(x.Tables, func(t store.DataField) bool {
				return has(t) || slices.ContainsFunc(t.Columns, has)
			}) {
				return
			}
		}
		note("field", path, process, panel)
	})
	return out, nil
}

// ImportDashboardFile makes a new dashboard of the person's own from a file.
func (s *Service) ImportDashboardFile(ctx context.Context, by Actor, d *store.Dashboard, m DashMatch) (*store.Dashboard, error) {
	if !s.canBuildDashboards(ctx, by) {
		return nil, ErrForbidden
	}
	asNew(d)
	mapDashboard(d, m)
	for i := range d.Widgets {
		if d.Widgets[i].ID == "" {
			d.Widgets[i].ID = id.New()
		}
	}
	if err := checkDashboard(d); err != nil {
		return nil, err
	}
	if err := s.checkRefs(ctx, d, nil); err != nil {
		return nil, err
	}
	return s.putDashboard(ctx, by, d, "import", func(*store.Dashboard) error { return ErrForbidden })
}
