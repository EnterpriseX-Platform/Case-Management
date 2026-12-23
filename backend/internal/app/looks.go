package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// SavePortalLook stores how the pages for everyone look: what differs from
// the organisation's theme. nil goes back to that theme.
func (s *Service) SavePortalLook(ctx context.Context, by Actor, t *store.Theme) (*store.Theme, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if t != nil {
		t.Product, t.Org = "", "" // the organisation has its name
		if err := checkTheme(t); err != nil {
			return nil, err
		}
	}
	return t, s.record(ctx, by, "theme.portal", "settings", "portal", nil, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.Portal = t
			return nil
		})
	})
}

// Look is a look kept under a name, for other apps to start from. An app
// that uses it takes a copy: changing the look later changes no app.
type Look struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Theme store.Theme `json:"theme"`
	By    string      `json:"by"`
	At    time.Time   `json:"at"`
}

const (
	lookKind = "look"
	maxLooks = 100
)

// mayLook tells who works on the look of apps: designers, and those who look
// after one app.
func (s *Service) mayLook(ctx context.Context, by Actor) bool {
	if by.Has(RoleDesigner) || by.Has(RoleAdmin) {
		return true
	}
	as, err := s.S.ListApps(ctx)
	return err == nil && slices.ContainsFunc(as, func(a *store.App) bool { return s.mayDesign(by, a) })
}

// Looks lists the looks kept in the organisation, by name.
func (s *Service) Looks(ctx context.Context, by Actor) ([]Look, error) {
	if !s.mayLook(ctx, by) {
		return nil, ErrForbidden
	}
	raw, err := s.S.ListDocs(ctx, lookKind, "")
	if err != nil {
		return nil, err
	}
	out := []Look{}
	for _, b := range raw {
		var l Look
		if err := json.Unmarshal(b, &l); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b Look) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return out, nil
}

// KeepLook keeps a look under a name. The logo and the footer belong to the
// app, not to its look.
func (s *Service) KeepLook(ctx context.Context, by Actor, name string, t store.Theme) (*Look, error) {
	have, err := s.Looks(ctx, by)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 240 {
		return nil, invalid("a look needs a name")
	}
	if slices.ContainsFunc(have, func(l Look) bool { return strings.EqualFold(l.Name, name) }) {
		return nil, invalid("there is already a look called %q", name)
	}
	if len(have) >= maxLooks {
		return nil, invalid("at most %d looks can be kept", maxLooks)
	}
	t.Product, t.Org, t.Logo, t.Footer = "", "", "", ""
	if err := checkTheme(&t); err != nil {
		return nil, err
	}
	l := &Look{ID: id.New(), Name: name, Theme: t, By: by.ID, At: s.Now()}
	return l, s.record(ctx, by, "look.keep", "look", l.ID, map[string]any{"name": name}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, lookKind, l.ID, l)
	})
}

// DropLook removes a kept look: whoever kept it, or an administrator.
func (s *Service) DropLook(ctx context.Context, by Actor, key string) error {
	if !s.mayLook(ctx, by) {
		return ErrForbidden
	}
	var l Look
	if err := s.S.GetDoc(ctx, lookKind, key, &l); err != nil {
		return err
	}
	if l.By != by.ID && !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	return s.record(ctx, by, "look.drop", "look", key, map[string]any{"name": l.Name}, func(ctx context.Context) error {
		return s.S.DeleteDoc(ctx, lookKind, key)
	})
}

// partLook is what a page about one case type adds to the look of its app.
func partLook(c *store.AppContent, process string) []*store.Theme {
	out := []*store.Theme{}
	if c.Theme != nil {
		out = append(out, c.Theme)
	}
	for _, p := range c.Parts {
		if p.Process == process && p.Theme != nil {
			out = append(out, p.Theme)
		}
	}
	return out
}
