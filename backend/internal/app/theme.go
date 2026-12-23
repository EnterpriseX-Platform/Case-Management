package app

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Fonts are the ones the web application carries itself.
var Fonts = []string{"IBM Plex Sans Thai", "Sarabun", "Noto Sans Thai", "Prompt", "Kanit", "Bai Jamjuree", "Anuphan"}

// ThemeNow is what every visitor gets: the look of the organisation, and what
// lies on top of it today.
type ThemeNow struct {
	store.Theme
	Now *store.TimedTheme `json:"now,omitempty"`
}

// ThemeNow returns the look of the organisation as it is today.
func (s *Service) ThemeNow(ctx context.Context) ThemeNow {
	st, err := s.S.GetSettings(ctx)
	if err != nil || st == nil {
		return ThemeNow{}
	}
	out := ThemeNow{}
	if st.Theme != nil {
		out.Theme = *st.Theme
	}
	today := s.Now().In(s.calendar(ctx).loc).Format(time.DateOnly)
	for i, x := range st.ThemeTimes {
		if x.From <= today && today <= x.To {
			out.Now = &st.ThemeTimes[i]
			break
		}
	}
	return out
}

// Theme returns the look in use now as one, for mails and names.
func (s *Service) Theme(ctx context.Context) *store.Theme {
	x := s.ThemeNow(ctx)
	if x.Now != nil {
		if x.Now.Theme.Accent != "" {
			x.Accent = x.Now.Theme.Accent
		}
		if x.Now.Theme.Header != "" {
			x.Header = x.Now.Theme.Header
		}
		if x.Now.Theme.Logo != "" {
			x.Logo = x.Now.Theme.Logo
		}
	}
	return &x.Theme
}

// checkTheme refuses what a page could not show.
func checkTheme(t *store.Theme) error {
	for _, c := range []string{t.Accent, t.Header} {
		if c != "" && !hexColor.MatchString(c) {
			return invalid("colours must look like #0f62fe")
		}
	}
	if t.Logo != "" {
		if !slices.ContainsFunc([]string{"data:image/png;base64,", "data:image/jpeg;base64,", "data:image/svg+xml;base64,", "data:image/webp;base64,"}, func(p string) bool { return strings.HasPrefix(t.Logo, p) }) {
			return invalid("the logo must be a PNG, JPEG, WebP or SVG image")
		}
		if len(t.Logo) > 400_000 {
			return invalid("the logo is too large (keep it under 300 KB)")
		}
	}
	if t.Font != "" && !slices.Contains(Fonts, t.Font) {
		return invalid("the font %q is not one of this system", t.Font)
	}
	if t.BaseSize != 0 && (t.BaseSize < 12 || t.BaseSize > 18) {
		return invalid("base text size must be between 12 and 18")
	}
	if t.Radius != nil && (*t.Radius < 0 || *t.Radius > 16) {
		return invalid("corner radius must be between 0 and 16")
	}
	if !slices.Contains([]string{"", "compact", "normal", "comfortable"}, t.Density) {
		return invalid("unknown density %q", t.Density)
	}
	if !slices.Contains([]string{"", "light", "dark", "system"}, t.Mode) {
		return invalid("unknown mode %q", t.Mode)
	}
	if len(t.Product) > 240 || len(t.Org) > 360 || len(t.Footer) > 900 {
		return invalid("text is too long")
	}
	return nil
}

// SaveTheme checks and stores the look of the organisation (admins only).
func (s *Service) SaveTheme(ctx context.Context, by Actor, t *store.Theme) (*store.Theme, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if err := checkTheme(t); err != nil {
		return nil, err
	}
	return t, s.record(ctx, by, "theme.save", "settings", "theme", map[string]any{"product": t.Product, "accent": t.Accent}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.Theme = t
			return nil
		})
	})
}

// ThemeTimes lists the looks that lie on top of the usual one for some days.
func (s *Service) ThemeTimes(ctx context.Context, by Actor) ([]store.TimedTheme, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	st, err := s.S.GetSettings(ctx)
	if err != nil || st == nil || st.ThemeTimes == nil {
		return []store.TimedTheme{}, err
	}
	return st.ThemeTimes, nil
}

// SaveThemeTimes replaces that list. Two at the same time are refused:
// nobody could tell which one people get.
func (s *Service) SaveThemeTimes(ctx context.Context, by Actor, in []store.TimedTheme) ([]store.TimedTheme, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	names := []string{}
	for i := range in {
		x := &in[i]
		x.Name = strings.TrimSpace(x.Name)
		if x.Name == "" || len(x.Name) > 240 {
			return nil, invalid("a look for some days needs a name")
		}
		for _, d := range []string{x.From, x.To} {
			if _, err := time.Parse(time.DateOnly, d); err != nil {
				return nil, invalid("%q needs a first and a last day", x.Name)
			}
		}
		if x.To < x.From {
			return nil, invalid("%q ends before it begins", x.Name)
		}
		// only what is seen at once: names, fonts and sizes stay as people know them
		x.Theme = store.Theme{Accent: x.Theme.Accent, Header: x.Theme.Header, Logo: x.Theme.Logo}
		if err := checkTheme(&x.Theme); err != nil {
			return nil, err
		}
		names = append(names, fmt.Sprintf("%s %s - %s", x.Name, x.From, x.To))
	}
	slices.SortStableFunc(in, func(a, b store.TimedTheme) int { return strings.Compare(a.From, b.From) })
	for i := 1; i < len(in); i++ {
		if in[i].From <= in[i-1].To {
			return nil, invalid("%q and %q are at the same time", in[i-1].Name, in[i].Name)
		}
	}
	return in, s.record(ctx, by, "theme.times", "settings", "theme", map[string]any{"times": names}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.ThemeTimes = in
			return nil
		})
	})
}
