package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ShownFields are all the data of a case for who reads it: the case data in
// its order, then what only the forms ask, then the tables of steps done in
// rounds. Whoever decides must see what the request says, whether or not the
// builder made case data of it. With the values of a case, a question that is
// only asked in rounds is left out here: its answers stand in the table.
func (s *Service) ShownFields(ctx context.Context, v *store.Version, vars map[string]any) []store.DataField {
	if v == nil {
		return nil
	}
	p, _, err := s.Process(ctx, v.ID)
	if err != nil {
		return s.CaseFields(ctx, v)
	}
	once, rounds := map[string]bool{}, map[string]bool{}
	for _, n := range p.Nodes {
		if x, err := engine.RepeatOf(n); err == nil && x != nil {
			rounds[s.formAt(ctx, v.ID, n)] = true
		} else if n.Ext["form"] != "" || len(n.Outgoing) > 0 {
			once[s.formAt(ctx, v.ID, n)] = true
		}
	}
	if v.Model != nil {
		for _, a := range v.Model.Actions {
			once[a.FormKey] = true
		}
	}
	var asked []store.DataField
	outside, inside := map[string]bool{}, map[string]bool{}
	for _, k := range s.formsInOrder(ctx, v.ID) {
		f, err := s.FormOf(ctx, v.ID, k)
		if err != nil {
			continue
		}
		for _, d := range formFieldDefs(f) {
			if rounds[k] && !once[k] {
				inside[d.Key] = true
				continue
			}
			outside[d.Key] = true
			asked = append(asked, d)
		}
	}
	var out []store.DataField
	seen := map[string]bool{}
	add := func(fs []store.DataField) {
		for _, d := range fs {
			if seen[d.Key] || systemVars[d.Key] || inside[d.Key] && !outside[d.Key] && vars != nil && blank(vars[d.Key]) {
				continue
			}
			seen[d.Key] = true
			out = append(out, d)
		}
	}
	if v.Model != nil {
		add(v.Model.Data)
	}
	add(asked)
	add(s.roundTables(ctx, v, p))
	return out
}

// everyField is the case data of a version and what only its forms ask.
func (s *Service) everyField(ctx context.Context, v *store.Version) []store.DataField {
	return s.ShownFields(ctx, v, nil)
}

// CaseCan is what a person may do with a case, for the buttons of its page.
// The same is checked again when one is pressed.
type CaseCan struct {
	Work   bool `json:"work"`
	Manage bool `json:"manage"` // give work to somebody else, move, cancel
	Print  bool `json:"print"`
	Export bool `json:"export"`
	Delete bool `json:"delete"`
	Extra  bool `json:"extra"`  // add a task
	Reopen bool `json:"reopen"` // open it again, now that it is closed
}

func (s *Service) CanDo(ctx context.Context, by Actor, c *store.Case) CaseCan {
	a := s.Access(ctx, by, c)
	return CaseCan{Work: a.Can("work"), Manage: a.Can("manage"), Print: a.May(RightPrint), Export: a.May(RightExport), Delete: a.May(RightDelete),
		Extra: s.mayExtra(ctx, by, c) == nil, Reopen: s.mayReopen(ctx, by, c)}
}
