package app

// Saved work list views. Everyone can keep personal views; supervisors can
// share a view with roles and make it the default for them.

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Views returns the caller's own views and the views shared with them.
func (s *Service) Views(ctx context.Context, by Actor) ([]*store.WorkView, error) {
	vs, err := s.S.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	out := []*store.WorkView{}
	for _, v := range vs {
		if v.Kind == "" && (v.Owner == by.ID || (v.Shared && (len(v.Roles) == 0 || anyRole(by, v.Roles)))) {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Shared != out[j].Shared {
			return !out[i].Shared
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// SaveView creates or updates a view. Only its owner (or a supervisor for a
// shared view) may change it; only supervisors may share.
func (s *Service) SaveView(ctx context.Context, by Actor, v *store.WorkView) (*store.WorkView, error) {
	if strings.TrimSpace(v.Name) == "" {
		return nil, invalid("a view needs a name")
	}
	if len(v.Columns) == 0 {
		return nil, invalid("a view needs at least one column")
	}
	if v.Kind == KindCases {
		if err := checkList(v); err != nil {
			return nil, err
		}
		v.App = engine.AppOf(ctx)
	}
	if v.Shared && !s.mayShare(ctx, by, v) {
		return nil, ErrForbidden
	}
	if v.ID == "" {
		v.ID, v.Owner = id.New(), by.ID
	} else {
		vs, err := s.S.ListViews(ctx)
		if err != nil {
			return nil, err
		}
		var old *store.WorkView
		for _, x := range vs {
			if x.ID == v.ID {
				old = x
			}
		}
		if old == nil {
			v.ID, v.Owner = id.New(), by.ID
		} else {
			if old.Owner != by.ID && !(old.Shared && s.mayShare(ctx, by, old)) {
				return nil, ErrForbidden
			}
			v.Owner, v.Kind, v.App = old.Owner, old.Kind, old.App
			if old.Shared && !v.Shared {
				if err := s.listFree(ctx, old); err != nil {
					return nil, err
				}
			}
		}
	}
	if !v.Shared {
		v.Roles, v.Default = nil, false
	}
	v.UpdatedAt = s.Now()
	if err := s.record(ctx, by, "view.save", "view", v.ID, map[string]any{"name": v.Name, "shared": v.Shared}, func(ctx context.Context) error { return s.S.PutView(ctx, v) }); err != nil {
		return nil, err
	}
	s.flushIDs(ctx, store.KindView)
	return v, nil
}

func (s *Service) DeleteView(ctx context.Context, by Actor, viewID string) error {
	vs, err := s.S.ListViews(ctx)
	if err != nil {
		return err
	}
	for _, v := range vs {
		if v.ID == viewID {
			if v.Owner != by.ID && !(v.Shared && s.mayShare(ctx, by, v)) {
				return ErrForbidden
			}
			if err := s.listFree(ctx, v); err != nil {
				return err
			}
			defer s.flushIDs(ctx, store.KindView)
			return s.record(ctx, by, "view.delete", "view", viewID, map[string]any{"name": v.Name}, func(ctx context.Context) error { return s.S.DeleteView(ctx, viewID) })
		}
	}
	return store.ErrNotFound
}

// WorkFields lists case data fields that can be shown as work list columns,
// from the published versions of every case type.
func (s *Service) WorkFields(ctx context.Context) ([]store.DataField, error) {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []store.DataField{}
	for _, p := range ps {
		vs, err := s.S.ListVersions(ctx, p.Key)
		if err != nil {
			continue
		}
		for _, v := range vs {
			if v.Status != store.Published {
				continue
			}
			for _, f := range s.CaseFields(ctx, v) { // also the questions nobody defined in the case data
				if !seen[f.Key] && len(f.Columns) == 0 && !slices.Contains([]string{"list", "table", "multiselect", "file"}, f.Type) {
					seen[f.Key] = true
					f = f.In(langOf(ctx))
					if f.From != nil {
						f.Options = s.listOptions(ctx, f.From.List, 2000)
					}
					out = append(out, f)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out, nil
}

// WithCaseData adds the requested case data fields to work items.
func (s *Service) WithCaseData(ctx context.Context, by Actor, ws []*store.Work, fields []string) []map[string]any {
	ctx, _ = withGlance(ctx)
	out := make([]map[string]any, 0, len(ws))
	cases := map[string]map[string]any{}
	var holders []string
	for _, w := range ws {
		if w.Assignee != "" && w.Assignee != by.ID {
			holders = append(holders, w.Assignee)
		}
	}
	names := s.People(ctx, holders...)
	versions, types := map[string]string{}, map[string]string{}
	typeIDs, appIDs := s.idsOf(ctx, store.KindProcess), s.idsOf(ctx, store.KindApp)
	for _, w := range ws {
		vars, ok := cases[w.CaseID]
		if !ok {
			if c, err := s.S.GetCase(ctx, w.CaseID); err == nil {
				vars = map[string]any{}
				seen, _ := s.RedactVars(ctx, by, c, c.Instance.Vars, "")
				for _, f := range fields {
					if v, ok := seen[f]; ok {
						vars[f] = v
					}
				}
				vars["_processKey"], vars["_stage"] = c.ProcessKey, c.Stage
				versions[w.CaseID], types[w.CaseID] = c.VersionID, typeIDs.id[c.ProcessKey]
				if v, err := s.S.GetVersion(ctx, c.VersionID); err == nil {
					if st := theStage(v, c.Stage); st != nil {
						vars["_stageName"], vars["_stageColor"] = st.Name, st.Color
					}
				}
			}
			cases[w.CaseID] = vars
		}
		shown := ShownWork{Work: w, ProcessID: types[w.CaseID], AppID: appIDs.id[w.App]}
		out = append(out, map[string]any{"work": shown, "data": vars, "who": firstNonEmpty(names[w.Assignee], w.Assignee)})
	}
	s.markMany(ctx, by, ws, versions, out)
	return out
}

func anyRole(by Actor, roles []string) bool {
	for _, r := range roles {
		if by.Has(r) {
			return true
		}
	}
	return false
}
