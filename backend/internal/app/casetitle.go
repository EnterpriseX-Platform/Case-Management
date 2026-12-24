package app

import (
	"context"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The title of a case comes from an answer when the builder says which one:
// nobody writes the name of the project twice, and the list never shows
// "Request, 23 December" for ten different things.

const maxTitle = 200

// titleKinds are the questions whose answer can name a case.
var titleKinds = []string{"text", "textarea", "longtext", "select", "radio", "enum", "org"}

// SaveTitleFrom is part of a draft version, as the rest of its case model is.
func (s *Service) SaveTitleFrom(ctx context.Context, by Actor, vid, field string) (*store.Version, error) {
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
	if field != "" {
		var f *AskedField
		for _, x := range s.asked(ctx, v) {
			if x.Key == field {
				f = &x
			}
		}
		if f == nil || !contains(titleKinds, f.Type) {
			return nil, invalid("the title comes from a question answered with a text or a choice")
		}
		if s.guarded(ctx, v, f.DataField) {
			return nil, invalid("everybody reads the title: choose an answer that is not protected")
		}
	}
	m := store.CaseModel{}
	if v.Model != nil {
		m = *v.Model
	}
	m.TitleFrom = field
	v.Model = &m
	return v, s.record(ctx, by, "model.title", "version", vid, map[string]any{"field": field}, func(ctx context.Context) error { return s.S.PutVersion(ctx, v) })
}

// guarded: not everybody who sees a case sees this answer in full.
func (s *Service) guarded(ctx context.Context, v *store.Version, f store.DataField) bool {
	r := s.fieldRules(ctx, v.ID, "")[f.Key]
	return f.Personal != "" || r != nil && (len(r.hidden) > 0 || r.mask || r.logView)
}

// titleOf is the title the answers of a case give it; empty: they give none.
// Protection may have come after the choice was made, so it is looked at again.
func (s *Service) titleOf(ctx context.Context, c *store.Case, v *store.Version, data map[string]any) string {
	if v == nil || v.Model == nil || v.Model.TitleFrom == "" || blank(data[v.Model.TitleFrom]) {
		return ""
	}
	for _, f := range s.asked(ctx, v) {
		if f.Key == v.Model.TitleFrom && !s.guarded(ctx, v, f.DataField) {
			d := s.NamedFields(ctx, c, data, []store.DataField{f.DataField})[0]
			return shortTitle(s.letterText(ctx, d, data[f.Key], nil))
		}
	}
	return ""
}

func shortTitle(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if r := []rune(t); len(r) > maxTitle {
		t = strings.TrimSpace(string(r[:maxTitle-1])) + "…"
	}
	return t
}

// titled gives the case the title its answers say.
func (s *Service) titled(ctx context.Context, c *store.Case, v *store.Version, data map[string]any) error {
	t := s.titleOf(ctx, c, v, data)
	if t == "" || t == c.Title {
		return nil
	}
	c.Title = t
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		return err
	}
	sortByID(ws)
	for _, w := range ws { // what others have open beside this step
		if w, err = s.S.HoldWork(ctx, w.ID); err != nil { // somebody may have taken it since
			return err
		}
		w.CaseTitle = t
		if err := s.S.PutWork(ctx, w); err != nil {
			return err
		}
	}
	return nil
}
