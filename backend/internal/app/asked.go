package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// AskedField is something a version keeps or asks for, for those who build
// on it: the case data first, then what only its forms ask.
type AskedField struct {
	store.DataField
	Start bool `json:"start,omitempty"` // on the form a new case begins with
	Fixed bool `json:"fixed,omitempty"` // but nobody types it there
}

func (s *Service) Asked(ctx context.Context, by Actor, versionID string) ([]AskedField, error) {
	if !by.Has(RoleDesigner) && !by.Has(RoleApprover) && !by.Has(RoleAdmin) && !s.designsSomewhere(ctx, by) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	return s.asked(ctx, v), nil
}

// designsSomewhere: the person builds or owns an app of the organisation.
func (s *Service) designsSomewhere(ctx context.Context, by Actor) bool {
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return false
	}
	for _, a := range as {
		if s.mayDesign(by, a) {
			return true
		}
	}
	return false
}

func (s *Service) asked(ctx context.Context, v *store.Version) []AskedField {
	out := []AskedField{}
	at := map[string]int{}
	if v.Model != nil {
		for _, d := range v.Model.Data {
			at[d.Key] = len(out)
			out = append(out, AskedField{DataField: d})
		}
	}
	start := s.startForm(ctx, v.ID)
	for _, k := range s.formsInOrder(ctx, v.ID) {
		f, err := s.FormOf(ctx, v.ID, k)
		if err != nil {
			continue
		}
		for _, d := range formFieldDefs(f) {
			i, ok := at[d.Key]
			if systemVars[d.Key] {
				continue
			}
			if !ok {
				i, at[d.Key] = len(out), len(out)
				out = append(out, AskedField{DataField: d})
			}
			if len(out[i].Options) == 0 {
				out[i].Options = d.Options
			}
			if k == start {
				out[i].Start, out[i].Fixed = true, !copied(fieldOf(fields(f), d.Key))
			}
		}
	}
	return out
}

// startForm is the form of the step every new case begins with.
func (s *Service) startForm(ctx context.Context, versionID string) string {
	p, _, err := s.Process(ctx, versionID)
	if err != nil {
		return ""
	}
	n := firstStep(p)
	if n == nil {
		return ""
	}
	if b := s.bindingOf(ctx, versionID, n.ID); b != nil && b.FormKey != "" {
		return b.FormKey
	}
	return n.Ext["form"]
}
