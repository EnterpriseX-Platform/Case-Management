package app

// Organisations from a file, and the same table out again.

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func init() { importKinds["orgs"] = (*Service).orgTarget }

const factField = "attr:" // before the key of a fact the administrator defined

func (s *Service) orgTarget(ctx context.Context, by Actor, _ string) (*ImportTarget, error) {
	if !isAdmin(by) {
		return nil, ErrForbidden
	}
	set := s.orgSettings(ctx)
	kind := ImportField{Key: "type", Label: "Type", Th: "ประเภท", Type: "text", Names: []string{"ประเภทหน่วยงาน"}}
	if len(set.Types) > 0 {
		kind.Type, kind.Options = "choice", wordOptions(set.Types)
	}
	t := &ImportTarget{Name: "Organisations", Always: true, Keys: []string{"code"}, Fields: []ImportField{
		{Key: "code", Label: "Code", Th: "รหัส", Type: "text", Required: true, Names: []string{"รหัสหน่วยงาน", "org code"}},
		{Key: "name", Label: "Name", Th: "ชื่อ", Type: "text", Required: true, Names: []string{"ชื่อหน่วยงาน", "หน่วยงาน", "organisation", "organization"}},
		kind,
		{Key: "parent", Label: "Belongs to (code)", Th: "สังกัด (รหัส)", Type: "text", Names: []string{"parent", "รหัสหน่วยงานต้นสังกัด", "ต้นสังกัด"}},
		{Key: "active", Label: "Active", Th: "ใช้งาน", Type: "bool"},
		{Key: "effectiveFrom", Label: "Effective from", Th: "มีผลตั้งแต่", Type: "date"},
		{Key: "effectiveTo", Label: "Effective to", Th: "มีผลถึง", Type: "date"},
	}}
	t.Fields = append(t.Fields, factFields(set.Attributes)...)
	t.Check = func(ctx context.Context, _ Actor, j *ImportJob, rows []*ImportRow) error {
		return s.checkOrgRows(ctx, t, j, rows)
	}
	t.Save = s.saveOrgRows
	t.Export = func(ctx context.Context) ([][]any, error) {
		all, err := s.S.ListOrgs(ctx)
		if err != nil {
			return nil, err
		}
		slices.SortFunc(all, func(a, b *store.Organization) int { return strings.Compare(a.Code, b.Code) })
		out := [][]any{}
		for _, o := range all {
			row := []any{o.Code, o.Name, o.Type, o.Parent, yesOrNo(o.Active), dayText(o.EffectiveFrom), dayText(o.EffectiveTo)}
			for _, a := range set.Attributes {
				row = append(row, o.Attrs[a.Key])
			}
			out = append(out, row)
		}
		return out, nil
	}
	return t, nil
}

func wordOptions(words []string) []store.Option {
	out := make([]store.Option, len(words))
	for i, w := range words {
		out[i] = store.Option{Value: w, Label: w}
	}
	return out
}

func factFields(defs []store.UserAttribute) []ImportField {
	var out []ImportField
	for _, a := range defs {
		f := ImportField{Key: factField + a.Key, Label: a.Label, Type: "text", Names: []string{a.Key}}
		if len(a.Options) > 0 {
			f.Type, f.Options = "choice", wordOptions(a.Options)
		}
		out = append(out, f)
	}
	return out
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func yesOrNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func dayText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

// checkOrgRows looks at all rows together: a parent may stand further down in
// the same file, and two rows can make a loop.
func (s *Service) checkOrgRows(ctx context.Context, t *ImportTarget, j *ImportJob, rows []*ImportRow) error {
	all, err := s.S.ListOrgs(ctx)
	if err != nil {
		return err
	}
	defs, tree, have := s.orgSettings(ctx).Attributes, parentsOf(all), map[string]*store.Organization{}
	for _, o := range all {
		have[strings.ToUpper(o.Code)] = o
	}
	for _, r := range rows {
		if len(r.Problems) > 0 {
			continue
		}
		was := have[strings.ToUpper(r.Text("code"))]
		o := &store.Organization{Code: r.Text("code"), Active: true}
		if r.Does = "add"; was != nil {
			x := *was
			x.Attrs = maps.Clone(was.Attrs)
			o = &x
			r.Does = "update"
		} else {
			j.fillDefaults(t, r)
		}
		r.orgInto(o)
		if r.Name = o.Name; o.Name == "" {
			continue // refused as empty
		}
		if err := s.validOrg(ctx, o); err != nil {
			r.refuseErr(err)
			continue
		}
		if was != nil && sameJSON(was, o) {
			r.Does = "same"
			continue
		}
		r.Ref = o
	}
	// refusing one row can leave another without its parent: until nothing changes
	for again := true; again; {
		again = false
		next := orgParents{}
		for k, v := range tree {
			next[k] = v
		}
		for _, r := range rows {
			if o, ok := r.Ref.(*store.Organization); ok && len(r.Problems) == 0 {
				next[strings.ToUpper(o.Code)] = strings.ToUpper(o.Parent)
			}
		}
		for _, r := range rows {
			o, ok := r.Ref.(*store.Organization)
			if !ok || len(r.Problems) > 0 {
				continue
			}
			if err := checkOrgPlace(o, next, defs, have[strings.ToUpper(o.Code)]); err != nil {
				r.refuseErr(err)
				again = true
			}
		}
	}
	return nil
}

// orgInto writes what the row fills onto an organisation; the rest stays.
func (r *ImportRow) orgInto(o *store.Organization) {
	for k, p := range map[string]*string{"name": &o.Name, "type": &o.Type, "parent": &o.Parent} {
		if r.Has(k) {
			*p = r.Text(k)
		}
	}
	if b, ok := r.Values["active"].(bool); ok {
		o.Active = b
	}
	for k, p := range map[string]**time.Time{"effectiveFrom": &o.EffectiveFrom, "effectiveTo": &o.EffectiveTo} {
		if d, err := time.Parse(time.DateOnly, r.Text(k)); err == nil {
			*p = &d
		}
	}
	for k := range r.Values {
		if a, ok := strings.CutPrefix(k, factField); ok {
			if o.Attrs == nil {
				o.Attrs = map[string]string{}
			}
			o.Attrs[a] = r.Text(k)
		}
	}
}

// saveOrgRows writes all of them or none: they hang on each other.
func (s *Service) saveOrgRows(ctx context.Context, by Actor, _ *ImportJob, rows []*ImportRow) error {
	defer s.orgsBelow.flush(s.tenantOf(ctx))
	defer s.flushIDs(ctx, store.KindOrg)
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "orgs"); err != nil {
			return err
		}
		all, err := s.S.ListOrgs(ctx)
		if err != nil {
			return err
		}
		tree := parentsOf(all)
		for _, r := range rows {
			o := r.Ref.(*store.Organization)
			tree[strings.ToUpper(o.Code)] = strings.ToUpper(o.Parent)
		}
		for _, r := range rows {
			o := r.Ref.(*store.Organization)
			if o.Parent != "" && tree.loops(o.Code) { // somebody moved one since the check
				return conflict("the organisations were changed meanwhile; check the file again")
			}
			o.UpdatedAt = s.Now()
			if err := s.record(ctx, by, "org.save", "organization", o.Code, orgChange(o), func(ctx context.Context) error { return s.S.PutOrg(ctx, o) }); err != nil {
				return err
			}
		}
		return nil
	})
}
