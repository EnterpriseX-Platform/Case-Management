package app

// Links are kept with the names of things, so that notices settle and old ones
// go on working. They get ids where they leave: a mail, a list of notices, a
// feed. The web has the same table for its pages (frontend/src/lib/href.ts);
// testdata/links.json holds both to one meaning.

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// linkPlaces say what stands after these words of a path; the first that fits
// counts. "new" is never a name there.
var linkPlaces = []struct {
	after string
	kinds []string
}{
	{"p", []string{store.KindScreen}},
	{"s", []string{store.KindProcess}},
	{"public/s", []string{store.KindApp, store.KindProcess}},
	{"public/data", []string{store.KindApp}},
	{"designer/forms", []string{store.KindForm}},
	{"designer/screens", []string{store.KindScreen}},
	{"designer/apps", []string{store.KindApp}},
	{"designer/versions", nil},
	{"designer", []string{store.KindProcess}},
	{"studio", []string{store.KindProcess}},
	{"admin/lists", []string{store.KindList}},
	{"dashboards/reports", []string{store.KindReport}},
	{"dashboards", []string{store.KindDashboard}},
}

// linkQueries are the same for what stands behind the "?" of a page.
var linkQueries = []struct{ page, name, kind string }{
	{"cases/new", "type", store.KindProcess},
	{"admin/rounds", "type", store.KindProcess},
	{"admin/clock", "type", store.KindProcess},
	{"ops/cases", "process", store.KindProcess},
	{"ops/cases", "assignee", store.KindUser}, // not in the web: it has no table of people
	{"dashboards", "process", store.KindProcess},
	{"admin/audit", "app", store.KindApp},
}

// Outward writes ids into a link that holds names; Inward the other way. Both
// leave what they do not know as it is, and can be applied twice.
func (s *Service) Outward(ctx context.Context, link string) string {
	return s.relink(ctx, link, func(ctx context.Context, kind, ref string) string { return firstNonEmpty(s.ID(ctx, kind, ref), ref) })
}

func (s *Service) Inward(ctx context.Context, link string) string {
	return s.relink(ctx, link, func(ctx context.Context, kind, ref string) string {
		if k := s.RememberedKey(ctx, kind, ref); k != ref || !id.Valid(ref) {
			return k
		}
		return s.KeyOr(ctx, kind, ref)
	})
}

func (s *Service) relink(ctx context.Context, link string, to func(ctx context.Context, kind, ref string) string) string {
	if !strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") || strings.HasPrefix(link, `/\`) || strings.HasPrefix(link, "/api/") {
		return link
	}
	rest, hash, hashed := strings.Cut(link, "#")
	path, query, asked := strings.Cut(rest, "?")
	segs := strings.Split(path[1:], "/")
	at := segs
	for len(at) > 1 && (at[0] == "a" || at[0] == "site") { // what follows is a link in this app
		app, ok := linkWord(at[1], url.PathUnescape)
		if ok {
			if x := to(ctx, store.KindApp, app); x != app {
				at[1] = linkPart(x)
			}
			ctx = withinApp(ctx, s.KeyOr(ctx, store.KindApp, app))
		}
		at = at[2:]
	}
	for _, p := range linkPlaces {
		n, fits := linkAt(at, p.after)
		if !fits {
			continue
		}
		for i, kind := range p.kinds {
			if n+i >= len(at) || at[n+i] == "new" {
				continue
			}
			if ref, ok := linkWord(at[n+i], url.PathUnescape); ok {
				if x := to(ctx, kind, ref); x != ref {
					at[n+i] = linkPart(x)
				}
			}
		}
		break
	}
	out := "/" + strings.Join(segs, "/")
	if asked {
		parts := strings.Split(query, "&")
		for i, part := range parts {
			name, raw, _ := strings.Cut(part, "=")
			for _, q := range linkQueries {
				if _, fits := linkAt(at, q.page); !fits || q.name != name {
					continue
				}
				if ref, ok := linkWord(raw, url.QueryUnescape); ok {
					if x := to(ctx, q.kind, ref); x != ref {
						parts[i] = name + "=" + linkPart(x)
					}
				}
				break
			}
		}
		out += "?" + strings.Join(parts, "&")
	}
	if hashed {
		out += "#" + hash
	}
	return out
}

// linkAt says whether a path begins with these words, and how many they are.
func linkAt(segs []string, words string) (int, bool) {
	ws := strings.Split(words, "/")
	if len(segs) < len(ws) {
		return 0, false
	}
	for i, w := range ws {
		if segs[i] != w {
			return 0, false
		}
	}
	return len(ws), true
}

// linkWord reads one part of a link; false for what cannot be a name.
func linkWord(raw string, read func(string) (string, error)) (string, bool) {
	x, err := read(raw)
	return x, err == nil && x != "" && utf8.ValidString(x) && !strings.ContainsRune(x, 0)
}

// linkPart writes a name into a path or a query, both alike.
func linkPart(x string) string { return strings.ReplaceAll(url.QueryEscape(x), "+", "%20") }
