package app

// Texts nobody finished: what a module or a template leaves in square brackets
// for the organisation to write would otherwise go out to the public as it is.

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var bracketed = regexp.MustCompile(`\[[^\[\]\n(){}]{2,150}\]`)

// unfilled is the first text in square brackets; [words](address) is a link.
func unfilled(texts ...string) string {
	for _, t := range texts {
		for _, at := range bracketed.FindAllStringIndex(t, -1) {
			if !strings.HasPrefix(t[at[1]:], "(") {
				return t[at[0]:at[1]]
			}
		}
	}
	return ""
}

// textsIn are all words of a page.
func textsIn(v any) (out []string) {
	switch x := v.(type) {
	case string:
		out = append(out, x)
	case []any:
		for _, y := range x {
			out = append(out, textsIn(y)...)
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			out = append(out, textsIn(x[k])...)
		}
	}
	return out
}

// checkUnfilled tells of the privacy notice, the site and the pages of an app
// that still wait for the words of the organisation.
func (s *Service) checkUnfilled(ctx context.Context, c *store.AppContent, say func(level, code, tab string, kv ...string)) error {
	if n := c.Notice; n != nil {
		if t := unfilled(n.Title.Th, n.Title.En, n.Body.Th, n.Body.En); t != "" {
			say("warning", "unfilled-notice", "notice", "text", t)
		}
	}
	seen := map[string]bool{}
	page := func(tab string, sc *store.Screen) {
		if t := unfilled(textsIn(sc.Layout)...); t != "" && !seen[sc.Key] {
			say("warning", "unfilled-page", tab, "page", firstNonEmpty(sc.Name, sc.Key), "text", t)
		}
		seen[sc.Key] = true
	}
	if x := c.Site; x != nil && x.On {
		texts := []string{x.Title.Th, x.Title.En, x.Tagline.Th, x.Tagline.En}
		if x.Contact != nil {
			texts = append(texts, x.Contact.Address.Th, x.Contact.Address.En, x.Contact.Hours.Th, x.Contact.Hours.En)
		}
		if t := unfilled(texts...); t != "" {
			say("warning", "unfilled-site", "site", "text", t)
		}
		for _, k := range siteScreens(c) {
			if sc, err := s.S.GetScreen(ctx, k); err == nil {
				page("site", sc)
			}
		}
	}
	scs, err := s.appScreens(ctx, c)
	for i := range scs {
		page("menu", scs[i])
	}
	return err
}
