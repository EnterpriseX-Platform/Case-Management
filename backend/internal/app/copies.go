package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Numbered copies: when a step says so, the data of the case is kept as it
// was sent, with a number. Two copies, or a copy and the case of today, can
// be put side by side. A copy is read with the rights of its reader now.

// Copy is the data of a case as it was sent from a step.
type Copy struct {
	Case string         `json:"case"`
	No   int            `json:"no"`
	Node string         `json:"node"`
	Step string         `json:"step"`
	By   string         `json:"by"`
	At   time.Time      `json:"at"`
	Vars map[string]any `json:"vars"`
}

// CopyInfo is a line of the list of copies.
type CopyInfo struct {
	No   int       `json:"no"`
	Step string    `json:"step"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

func copyKey(caseID string, no int) string { return fmt.Sprintf("%s|%06d", caseID, no) }

// keepCopy keeps the data as just sent, when the step asks for it.
func (s *Service) keepCopy(ctx context.Context, by Actor, c *store.Case, w *store.Work) error {
	bs, err := s.S.GetBindings(ctx, c.VersionID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(bs, func(b store.Binding) bool { return b.NodeID == w.Node && b.KeepCopy }) {
		return nil
	}
	if err := s.S.Lock(ctx, "copies "+c.ID); err != nil {
		return err
	}
	all, err := docs[Copy](ctx, s, "copy", c.ID+"|")
	if err != nil {
		return err
	}
	no := 1
	for _, x := range all {
		no = max(no, x.No+1)
	}
	vars := ownCopy(c.Instance.Vars)
	for k := range systemVars {
		delete(vars, k)
	}
	return s.S.PutDoc(ctx, "copy", copyKey(c.ID, no), Copy{Case: c.ID, No: no, Node: w.Node, Step: w.Name, By: by.ID, At: s.Now(), Vars: vars})
}

// Copies lists the copies of a case, the newest first.
func (s *Service) Copies(ctx context.Context, by Actor, caseID string) ([]CopyInfo, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	all, err := docs[Copy](ctx, s, "copy", c.ID+"|")
	if err != nil {
		return nil, err
	}
	slices.SortFunc(all, func(a, b *Copy) int { return b.No - a.No })
	var ids []string
	for _, x := range all {
		ids = append(ids, x.By)
	}
	names := s.People(ctx, ids...)
	out := []CopyInfo{}
	for _, x := range all {
		out = append(out, CopyInfo{x.No, x.Step, firstNonEmpty(names[x.By], x.By), x.At})
	}
	return out, nil
}

// CopyOf is one copy as the person may see it, with the fields to show it by.
func (s *Service) CopyOf(ctx context.Context, by Actor, caseID string, no int) (map[string]any, error) {
	c, defs, err := s.copyCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	vars, err := s.copyVars(ctx, c, no)
	if err != nil {
		return nil, err
	}
	vars, fv := s.RedactVars(ctx, by, c, vars, "")
	seen, fields := map[string]any{}, []store.DataField{}
	for _, d := range s.NamedFields(ctx, c, vars, defs) { // values without a field are the affair of the flow
		if v, ok := vars[d.Key]; ok && !fv.Hidden[d.Key] {
			f := shape(d)
			for _, x := range d.Columns {
				f.Columns = append(f.Columns, shape(x))
			}
			fields, seen[d.Key] = append(fields, f), v
		}
	}
	return map[string]any{"no": no, "vars": seen, "fields": fields}, nil
}

// CompareCopies tells what differs between two copies; 0 is the case of now.
func (s *Service) CompareCopies(ctx context.Context, by Actor, caseID string, from, to int) ([]Change, error) {
	c, defs, err := s.copyCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	was, err := s.copyVars(ctx, c, from)
	if err != nil {
		return nil, err
	}
	now, err := s.copyVars(ctx, c, to)
	if err != nil {
		return nil, err
	}
	cs := changesOf(defs, was, now)
	// looking at a value here is looking at it: fields whose views are
	// recorded are recorded, and one that cannot be is not shown
	looked := map[string]any{}
	for _, x := range cs {
		looked[x.Field.Key] = firstValue(now[x.Field.Key], was[x.Field.Key])
	}
	_, fv := s.RedactVars(ctx, by, c, looked, "")
	for _, k := range append(s.openVotes(ctx, c, &fv), s.hidePoints(ctx, by, c, &fv)...) {
		fv.Hidden[k] = true
	}
	return seenChanges(changesOf(s.namedBoth(ctx, c, defs, fv, was, now), was, now), fv), nil
}

func firstValue(vs ...any) any {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return ""
}

func (s *Service) copyCase(ctx context.Context, by Actor, caseID string) (*store.Case, []store.DataField, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, nil, err
	}
	if c.Instance == nil || c.Erased != nil {
		return nil, nil, store.ErrNotFound
	}
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil {
		return nil, nil, err
	}
	return c, s.everyField(ctx, v), nil
}

func (s *Service) copyVars(ctx context.Context, c *store.Case, no int) (map[string]any, error) {
	if no == 0 {
		return ownCopy(c.Instance.Vars), nil
	}
	var x Copy
	if err := s.S.GetDoc(ctx, "copy", copyKey(c.ID, no), &x); err != nil {
		return nil, err
	}
	return x.Vars, nil
}
