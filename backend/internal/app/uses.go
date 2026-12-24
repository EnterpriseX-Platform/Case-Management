package app

// Where a dashboard, page, form, case type or field is used, so that nobody
// deletes or breaks what others show.

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Use is one place that uses a thing.
type Use struct {
	Kind      string `json:"kind"`         // screen | form | list | app | dashboard | report | version
	ID        string `json:"id,omitempty"` // of what kind says; version: that of the case type
	Key       string `json:"key"`          // version: <case type>/<version>
	VersionID string `json:"versionId,omitempty"`
	Name      string `json:"name"`
	Part      string `json:"part,omitempty"` // the panel of a dashboard, the number of a version
}

// usesWithIDs adds the ids to places that were found by name.
func (s *Service) usesWithIDs(ctx context.Context, us []Use) []Use {
	kinds := map[string]string{"screen": store.KindScreen, "form": store.KindForm, "list": store.KindList, "app": store.KindApp, "dashboard": store.KindDashboard,
		"report": store.KindReport, "version": store.KindProcess}
	for i := range us {
		u, key := &us[i], us[i].Key
		if u.Kind == "version" {
			key, u.VersionID, _ = strings.Cut(key, "/")
		}
		u.ID = s.ID(ctx, kinds[u.Kind], key)
	}
	return us
}

// blocks calls do for every block of a page.
func blocks(layout map[string]any, do func(b map[string]any)) {
	rows, _ := layout["rows"].([]any)
	for _, r := range rows {
		rm, _ := r.(map[string]any)
		cols, _ := rm["cols"].([]any)
		for _, c := range cols {
			if b, ok := c.(map[string]any); ok {
				do(b)
			}
		}
	}
}

// dashRefs lists the dashboards a page shows.
func dashRefs(layout map[string]any) []string {
	var out []string
	blocks(layout, func(b map[string]any) {
		if ref, _ := b["ref"].(string); (b["widget"] == "dashboard" || b["widget"] == "tile" && b["source"] == "dashboard") && ref != "" && !contains(out, ref) {
			out = append(out, ref)
		}
	})
	return out
}

// checkBlocks refuses a page that shows a dashboard that is not there.
func (s *Service) checkBlocks(ctx context.Context, sc *store.Screen) error {
	refs := dashRefs(sc.Layout)
	if len(refs) > 0 {
		ds, err := s.S.ListDashboards(ctx)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			if !slices.ContainsFunc(ds, func(d *store.Dashboard) bool { return d.ID == ref }) {
				return invalid("a dashboard of this page is not there any more: choose another")
			}
		}
	}
	if err := s.checkListBlocks(ctx, sc); err != nil {
		return err
	}
	if sc.Kind == "case" && sc.Process != "" {
		if _, err := s.S.GetProcess(ctx, sc.Process); err != nil {
			return invalid("choose the case type of this page")
		}
	}
	return nil
}

// dashFieldsOf calls do for every field a dashboard names, with the panel and
// the case type it is about ("" = any).
func dashFieldsOf(d *store.Dashboard, do func(panel, process, field string)) {
	rules := func(panel, process string, rs []store.ViewRule) {
		for _, r := range rs {
			do(panel, process, r.Field)
		}
	}
	rules("", "", d.Where)
	for _, f := range d.Filters {
		do("", "", f.Field)
	}
	for _, w := range d.Widgets {
		rules(w.Title, w.Process, w.Where)
		for _, f := range slices.Concat([]string{w.GroupBy, w.SplitBy, w.DateField, w.Rows, w.Switch}, w.Columns) {
			do(w.Title, w.Process, f)
		}
		for _, m := range w.Measures {
			p := firstNonEmpty(w.Process, m.Process)
			rules(w.Title, p, m.Where)
			for _, f := range []string{m.Field, m.GroupBy, m.DateField} {
				do(w.Title, p, f)
			}
		}
	}
}

// checkRefs refuses a dashboard about a case type or field that is not there.
// Fields the dashboard named before (was, nil for a new one) are left alone: a
// flow can also set data that nothing describes, and an old panel must not
// keep people from saving the others.
func (s *Service) checkRefs(ctx context.Context, d, was *store.Dashboard) error {
	before := map[string]bool{}
	note := func(_, _, field string) { before[dataField(field)] = true }
	if was != nil {
		dashFieldsOf(was, note)
		if was.Draft != nil {
			dashFieldsOf(was.Draft.Content, note)
		}
	}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return err
	}
	known := func(panel, process string) error {
		if process != "" && !slices.ContainsFunc(ps, func(p *store.ProcessDef) bool { return p.Key == process }) {
			return invalid("%s: the case type %q is not there any more", firstNonEmpty(panel, d.Name), process)
		}
		return nil
	}
	if err := known("", d.Process); err != nil {
		return err
	}
	for _, w := range d.Widgets {
		if err := known(w.Title, w.Process); err != nil {
			return err
		}
		for _, m := range w.Measures {
			if err := known(w.Title, m.Process); err != nil {
				return err
			}
		}
	}
	has := s.typeFields(ctx)
	var bad error
	dashFieldsOf(d, func(panel, process, field string) {
		k := dataField(field)
		if k == "" || before[k] || bad != nil {
			return
		}
		for p, fs := range has {
			if fs[k] && (process == "" || p == process) {
				return
			}
		}
		bad = invalid("%s: no case type has the field %q any more", firstNonEmpty(panel, d.Name), k)
	})
	return bad
}

// Uses tells where a dashboard, screen, form, process or field
// ("<process>.<field>") is used.
func (s *Service) Uses(ctx context.Context, by Actor, kind, key string) ([]Use, error) {
	if !by.Has(RoleDesigner) && !by.Has(RoleApprover) && !s.canBuildDashboards(ctx, by) {
		return nil, ErrForbidden
	}
	us, err := s.uses(ctx, kind, key)
	return s.usesWithIDs(ctx, us), err
}

func (s *Service) uses(ctx context.Context, kind, key string) ([]Use, error) {
	out := []Use{}
	add := func(u Use) {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	if kind == "dashboard" {
		scs, err := s.S.ListScreens(ctx)
		if err != nil {
			return nil, err
		}
		for _, sc := range scs {
			if contains(dashRefs(sc.Layout), key) {
				add(Use{Kind: "screen", Key: sc.Key, Name: sc.Name})
			}
		}
	}
	if kind == "dashboard" || kind == "screen" || kind == "process" || kind == "report" {
		if err := s.appUses(ctx, kind, key, add); err != nil {
			return nil, err
		}
	}
	if kind == "screen" || kind == "form" {
		if err := s.versionUses(ctx, kind, key, add); err != nil {
			return nil, err
		}
	}
	if kind == "process" || kind == "field" {
		process, field, _ := strings.Cut(key, ".")
		ds, err := s.S.ListDashboards(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range ds {
			if kind == "process" {
				in := d.Process == process
				for _, w := range d.Widgets {
					in = in || w.Process == process || slices.ContainsFunc(w.Measures, func(m store.Measure) bool { return m.Process == process })
				}
				if in {
					add(Use{Kind: "dashboard", Key: d.ID, Name: d.Name})
				}
				continue
			}
			dashFieldsOf(d, func(panel, p, f string) {
				if dataField(f) == field && (p == "" || p == process) {
					add(Use{Kind: "dashboard", Key: d.ID, Name: d.Name, Part: panel})
				}
			})
		}
		ts, err := s.S.ListReportTemplates(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			if t.Kind == documentKind {
				for _, c := range []*store.ReportTemplate{t, t.Draft} {
					if c == nil {
						continue
					}
					dashFieldsOf(reportPanels(c), func(_, p, f string) {
						if kind == "process" && p == process || kind == "field" && dataField(f) == field && (p == "" || p == process) {
							add(Use{Kind: "report", Key: t.ID, Name: t.Name})
						}
					})
				}
				continue
			}
			fs := slices.Concat(t.Columns, []string{t.GroupBy}, ruleFields(t.Where))
			if kind == "process" && t.Process == process || kind == "field" && (t.Process == "" || t.Process == process) &&
				slices.ContainsFunc(fs, func(f string) bool { return dataField(f) == field }) {
				add(Use{Kind: "report", Key: t.ID, Name: t.Name})
			}
		}
	}
	return out, nil
}

func (s *Service) appUses(ctx context.Context, kind, key string, add func(Use)) error {
	if kind == "process" {
		us, err := s.ProcessUses(ctx, key)
		for _, u := range us {
			add(Use{Kind: "app", Key: u.App, Name: u.Name.String()})
		}
		return err
	}
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return err
	}
	place := map[string]string{"dashboard": "dashboard", "screen": "page", "report": "report"}[kind]
	var scs []*store.Screen
	if kind == "screen" {
		if scs, err = s.S.ListScreens(ctx); err != nil {
			return err
		}
	}
	for _, a := range as {
		cs := []*store.AppContent{&a.Draft}
		shown := kind == "screen" && pagesOf(&a.Draft, scs)[key]
		if a.Live > 0 {
			r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
			if err != nil {
				return err
			}
			cs = append(cs, &r.Content)
			shown = shown || kind == "screen" && pagesOf(&r.Content, copiedScreens(&r.Content))[key]
		}
		for _, c := range cs {
			if shown || slices.ContainsFunc(c.Menu, func(m store.AppMenu) bool { return m.Kind == place && m.Ref == key }) ||
				slices.ContainsFunc(c.Homes, func(h store.AppHome) bool { return h.Kind == place && h.Ref == key }) {
				add(Use{Kind: "app", Key: a.Key, Name: a.Draft.Name.String()})
			}
		}
	}
	return nil
}

// versionUses finds the versions of case types that work on a page or form.
func (s *Service) versionUses(ctx context.Context, kind, key string, add func(Use)) error {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return err
	}
	for _, p := range ps {
		vs, err := s.S.ListVersions(ctx, p.Key)
		if err != nil {
			return err
		}
		for _, v := range vs {
			if v.Status == store.Archived {
				continue
			}
			bs, err := s.S.GetBindings(ctx, v.ID)
			if err != nil {
				return err
			}
			in := slices.ContainsFunc(bs, func(b store.Binding) bool {
				return kind == "screen" && b.ScreenKey == key || kind == "form" && b.FormKey == key
			})
			if v.Model != nil && kind == "form" {
				in = in || slices.ContainsFunc(v.Model.Actions, func(a store.CaseAction) bool { return a.FormKey == key }) || contains(extraForms(v.Model), key)
			}
			if !in && kind == "form" { // of the chair of a group: only the drawing names it
				if p, _, err := s.Process(ctx, v.ID); err == nil {
					for _, n := range p.Nodes {
						in = in || panelForm(n) == key
					}
				}
			}
			if in {
				add(Use{Kind: "version", Key: p.Key + "/" + v.ID, Name: p.Name, Part: strconv.Itoa(v.No)})
			}
		}
	}
	return nil
}
