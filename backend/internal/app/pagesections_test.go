package app

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A page of sections: the new blocks are taken, wrong words are not, and
// files of sections and lists belong to the page like its pictures.
func TestPageSections(t *testing.T) {
	page := func(row map[string]any) map[string]any { return map[string]any{"rows": []any{row}} }
	block := func(b map[string]any) []any { return []any{b} }
	for _, w := range []string{"hero", "services", "figures", "beside", "logos", "files", "codebox"} {
		if err := checkLayout("portal", page(map[string]any{"ground": "deep", "width": "full", "space": "large", "cols": block(map[string]any{"widget": w, "width": 12})})); err != nil {
			t.Errorf("%s: %v", w, err)
		}
	}
	for name, row := range map[string]map[string]any{
		"ground": {"ground": "url(x)", "cols": block(map[string]any{"widget": "hero"})},
		"width":  {"width": "wide", "cols": block(map[string]any{"widget": "hero"})},
		"space":  {"space": "huge", "cols": block(map[string]any{"widget": "hero"})},
		"button": {"cols": block(map[string]any{"widget": "hero", "buttons": []any{map[string]any{"url": "javascript:alert(1)"}}})},
	} {
		if checkLayout("portal", page(row)) == nil {
			t.Errorf("a wrong %s was taken", name)
		}
	}
	seen := map[string]bool{}
	l := page(map[string]any{"ground": "picture", "image": map[string]any{"id": "section"}, "cols": block(map[string]any{"widget": "files", "image": map[string]any{"id": "block"},
		"items": []any{map[string]any{"file": map[string]any{"id": "file"}}}})})
	if err := eachPicture(l, func(owner, m map[string]any, at string) error { seen[at+":"+m["id"].(string)] = true; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"image:section", "image:block", "file:file"} {
		if !seen[k] {
			t.Errorf("%s was not found: %v", k, seen)
		}
	}
	// what a section says stays when blocks are left out for a person
	s := New(store.NewMemory(), nil, nil)
	sc := &store.Screen{Key: "p", Layout: page(map[string]any{"ground": "tint", "cols": []any{map[string]any{"widget": "hero"}, map[string]any{"widget": "faq", "until": "2001-01-01"}}})}
	row := s.pageFor(t.Context(), Actor{}, nil, sc).Layout["rows"].([]any)[0].(map[string]any)
	if row["ground"] != "tint" || len(row["cols"].([]any)) != 1 {
		t.Errorf("section after leaving out: %v", row)
	}
}

// The list a block leads to is one of the lists of the page.
func TestPageLeadsToLists(t *testing.T) {
	refs := listRefs(map[string]any{"rows": []any{map[string]any{"cols": []any{map[string]any{"widget": "list", "ref": "few", "all": "many"},
		map[string]any{"widget": "tile", "source": "list", "ref": "count", "all": "nothing"}, map[string]any{"widget": "list", "ref": "few"}}}}})
	if strings.Join(refs, " ") != "few many count" {
		t.Fatal(refs)
	}
}

// Blocks may look otherwise and hold more; what nobody could show is refused.
func TestPageBlockSettings(t *testing.T) {
	check := func(b map[string]any) error {
		return checkLayout("portal", map[string]any{"rows": []any{map[string]any{"cols": []any{b}}}})
	}
	for _, b := range []map[string]any{
		{"widget": "tile", "look": "figure", "tone": "teal", "also": map[string]any{"figure": "data.amount", "label": map[string]any{"th": "วงเงิน", "en": "Amount"}, "decimals": 2.0}},
		{"widget": "tile", "also": map[string]any{}},
		{"widget": "banner", "round": "request", "look": "call"},
		{"widget": "dashboard", "ref": "d", "panel": "year", "look": "lines", "buttons": []any{map[string]any{"to": "work"}}},
		{"widget": "list", "empty": map[string]any{"th": "ไม่มีงาน"}}, {"widget": "list", "empty": "ไม่มีงาน"},
		{"widget": "steps", "look": "plain"}, {"widget": "list", "look": "plain"}, {"widget": "banner", "look": "slim"},
		{"widget": "greeting", "look": "plain"}, {"widget": "list", "ref": "a", "all": "b"},
		{"widget": "hero", "look": "search"}, // of a section: not looked at here
	} {
		if err := check(b); err != nil {
			t.Errorf("%v: %v", b, err)
		}
	}
	for name, b := range map[string]map[string]any{
		"tone":           {"widget": "tile", "tone": "pink"},
		"look":           {"widget": "tile", "look": "plain"},
		"look of steps":  {"widget": "steps", "look": "figure"},
		"look of notice": {"widget": "banner", "look": "figure"},
		"look, no text":  {"widget": "dashboard", "look": 1.0},
		"round":          {"widget": "banner", "round": true},
		"all":            {"widget": "list", "all": true},
		"greeting":       {"widget": "greeting", "look": "slim"},
		"panel":          {"widget": "dashboard", "panel": []any{"a"}},
		"words":          {"widget": "list", "empty": 1.0},
		"language":       {"widget": "list", "empty": map[string]any{"fr": "rien"}},
		"second of list": {"widget": "list", "also": map[string]any{"figure": "data.amount"}},
		"second figure":  {"widget": "tile", "also": "data.amount"},
		"label":          {"widget": "tile", "also": map[string]any{"figure": "a", "label": []any{"Amount"}}},
		"decimals":       {"widget": "tile", "also": map[string]any{"figure": "a", "decimals": 1.5}},
		"many decimals":  {"widget": "tile", "also": map[string]any{"figure": "a", "decimals": 9.0}},
	} {
		if check(b) == nil {
			t.Errorf("a wrong %s was taken", name)
		}
	}
}
