package app

import (
	"context"
	"errors"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Starting from an earlier case: this year's request begins with the answers
// of last year's, and the two stay linked. Only what the person could type on
// the start form is copied, never what a later step decided, and only what
// they may read in the earlier case.

const maxChain = 60

type chainDoc struct{ Cases []string }

// SaveContinue is part of a draft version, as the rest of its case model is.
func (s *Service) SaveContinue(ctx context.Context, by Actor, vid string, set *store.Continue) (*store.Version, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return nil, err
	}
	if v.Status != store.Draft {
		return nil, conflict("version %d is %s; clone it to change the case model", v.No, v.Status)
	}
	if set != nil {
		if len(set.Columns) > 8 {
			return nil, invalid("choose up to 8 columns")
		}
		for _, k := range set.From {
			if _, err := s.S.GetProcess(ctx, k); err != nil {
				return nil, invalid("a chosen case type does not exist")
			}
		}
		set.From = slices.DeleteFunc(set.From, func(k string) bool { return k == v.ProcessKey })
	}
	m := store.CaseModel{}
	if v.Model != nil {
		m = *v.Model
	}
	m.Continue = set
	v.Model = &m
	return v, s.record(ctx, by, "model.continue", "version", vid, map[string]any{"on": set != nil}, func(ctx context.Context) error { return s.S.PutVersion(ctx, v) })
}

func continueOf(v *store.Version) *store.Continue {
	if v == nil || v.Model == nil {
		return nil
	}
	return v.Model.Continue
}

// Earlier is a case a new one can begin from.
type Earlier struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Org    string `json:"organization,omitempty"`
	Year   int    `json:"year"`
	Used   bool   `json:"used,omitempty"` // another case continues it already
}

type EarlierList struct {
	On    bool      `json:"on"`
	Cases []Earlier `json:"cases"`
	More  bool      `json:"more,omitempty"`
}

// Continuable are the finished cases a new case of this type can begin from.
func (s *Service) Continuable(ctx context.Context, by Actor, key string, fy int, vars map[string]any) (*EarlierList, error) {
	out := &EarlierList{Cases: []Earlier{}}
	v, err := s.versionFor(ctx, key, fy, vars)
	if err != nil {
		return out, nil // nothing to open yet
	}
	set := continueOf(v)
	if a := s.TypeAccess(ctx, by, key); set == nil || by.web || !a.Can("work") || !a.Allows("create") {
		return out, nil
	}
	out.On = true
	no := false
	for _, k := range append([]string{key}, set.From...) {
		l, err := s.casePage(ctx, by, store.CaseFilter{ProcessKey: k, App: s.appWith(ctx, k), Status: string(engine.Completed), Test: &no, Limit: 201}, 200)
		if err != nil {
			return nil, err
		}
		out.More = out.More || l.More
		for _, c := range l.Cases {
			if c.Erased != nil {
				continue
			}
			x := Earlier{ID: c.ID, Number: c.Number, Title: c.Title, Type: k, Org: c.Organization, Year: similarYear(c)}
			ids := s.chainOf(ctx, c)
			x.Used = len(ids) > 0 && ids[len(ids)-1] != c.ID
			out.Cases = append(out.Cases, x)
		}
	}
	slices.SortStableFunc(out.Cases, func(a, b Earlier) int { return b.Year - a.Year })
	return out, nil
}

// carry looks at the earlier case and copies its answers into the new one.
func (s *Service) carry(ctx context.Context, by Actor, v *store.Version, in *StartInput) (*store.Case, error) {
	if in.Continues == "" {
		return nil, nil
	}
	set := continueOf(v)
	if set == nil || by.web {
		return nil, invalid("cases of this type do not begin from an earlier case")
	}
	c, err := s.viewCase(ctx, by, in.Continues)
	if err != nil {
		return nil, invalid("the earlier case was not found")
	}
	if app := s.appWith(ctx, c.ProcessKey); app != "" && c.App != app {
		return nil, invalid("the earlier case was not found")
	}
	if c.ProcessKey != v.ProcessKey && !contains(set.From, c.ProcessKey) {
		return nil, invalid("a new case does not begin from a case of that type")
	}
	if c.Status != string(engine.Completed) || c.Test || c.Erased != nil || c.Instance == nil {
		return nil, invalid("only a finished case can be continued")
	}
	seen, fv := s.redactVars(ctx, by, c, c.Instance.Vars, "", true)
	form := s.startForm(ctx, v.ID)
	if form == "" {
		return c, nil
	}
	f, err := s.FormOf(ctx, v.ID, form)
	if err != nil {
		return nil, err
	}
	rules := s.fieldRules(ctx, v.ID, form)
	me := s.inApp(ctx, by, engine.AppOf(ctx))
	vars := map[string]any{}
	for _, fd := range fields(f) {
		k, _ := fd["key"].(string)
		if !copied(fd) || systemVars[k] || contains(set.Skip, k) || fv.Hidden[k] || fv.Masked[k] {
			continue
		}
		if r := rules[k]; r != nil && (anyOf(me, r.hidden) || anyOf(me, r.readOnly) || r.mask && !anyOf(me, r.unmask)) && !superuser(by) {
			continue
		}
		if x, ok := seen[k]; ok && x != nil && x != "" {
			vars[k] = x
		}
	}
	for k, x := range in.Vars {
		vars[k] = x
	}
	in.Vars = vars
	if in.Title == "" {
		in.Title = s.Viewer(by).Card(ctx, c).Title
	}
	return c, nil
}

// copied: something a person types. Files stay with the case they belong to,
// and a result is worked out again.
func copied(fd map[string]any) bool {
	switch fd["type"] {
	case "display", "section", "file", "signature", "consent":
		return false
	}
	ro, _ := fd["readOnly"].(bool)
	return !ro && fd["calc"] == nil
}

// link notes the new case in the chain of the earlier one.
func (s *Service) link(ctx context.Context, c, earlier *store.Case) error {
	c.Continues, c.Chain = earlier.ID, firstNonEmpty(earlier.Chain, earlier.ID)
	if c.Test {
		return nil // a trial leaves no trace on real cases
	}
	if err := s.S.Lock(ctx, "chain "+c.Chain); err != nil {
		return err
	}
	ids := s.chainOf(ctx, earlier)
	if len(ids) == 0 {
		ids = []string{c.Chain}
	}
	if len(ids) >= maxChain {
		return invalid("too many cases continue one another")
	}
	return s.S.PutDoc(ctx, "casechain", c.Chain, chainDoc{append(ids, c.ID)})
}

// chainOf are the ids of the cases that continue one another, the first one
// first; empty for a case that stands alone.
func (s *Service) chainOf(ctx context.Context, c *store.Case) []string {
	var d chainDoc
	if err := s.S.GetDoc(ctx, "casechain", firstNonEmpty(c.Chain, c.ID), &d); err != nil {
		return nil
	}
	return d.Cases
}

// ChainCase is one case of the chain; without an id it is not theirs to open.
type ChainCase struct {
	ID     string         `json:"id,omitempty"`
	Number string         `json:"number"`
	Title  string         `json:"title,omitempty"`
	Org    string         `json:"organization,omitempty"`
	Year   int            `json:"year"`
	Status string         `json:"status,omitempty"`
	Here   bool           `json:"here,omitempty"`
	From   string         `json:"from,omitempty"` // number of the case it continues
	Values map[string]any `json:"values,omitempty"`
}

type Chain struct {
	Columns []store.DataField `json:"columns"`
	Cases   []ChainCase       `json:"cases"`
}

// CaseChain shows the cases before and after a case, by year.
func (s *Service) CaseChain(ctx context.Context, by Actor, caseID string) (*Chain, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	out := &Chain{Columns: []store.DataField{}, Cases: []ChainCase{}}
	ids := s.chainOf(ctx, c)
	if len(ids) == 0 {
		return out, nil
	}
	if v, err := s.S.GetVersion(ctx, c.VersionID); err == nil {
		if set := continueOf(v); set != nil {
			all := s.asked(ctx, v)
			for _, k := range set.Columns {
				if i := slices.IndexFunc(all, func(d AskedField) bool { return d.Key == k }); i >= 0 {
					out.Columns = append(out.Columns, all[i].DataField)
				}
			}
		}
	}
	vw, no := s.Viewer(by), map[string]string{}
	var found []*store.Case
	for _, id := range ids {
		x, err := s.S.GetCase(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue // destroyed for good
		} else if err != nil {
			return nil, err
		}
		no[x.ID] = x.Number
		found = append(found, x)
	}
	slices.SortStableFunc(found, func(a, b *store.Case) int {
		if d := similarYear(a) - similarYear(b); d != 0 {
			return d
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	for _, x := range found {
		row := ChainCase{Number: x.Number, Org: x.Organization, Year: similarYear(x), Here: x.ID == c.ID, From: no[x.Continues]}
		if s.Access(ctx, by, x).Can("view") {
			card := vw.Card(ctx, x)
			row.ID, row.Title, row.Status, row.Values = x.ID, card.Title, x.Status, map[string]any{}
			for _, d := range out.Columns {
				if val := vw.Field(ctx, x, d.Key); val != nil {
					row.Values[d.Key] = val
				}
			}
		}
		out.Cases = append(out.Cases, row)
	}
	return out, nil
}
