package app

import (
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A page of sections: the new blocks are taken, wrong words are not, and
// files of sections and lists belong to the page like its pictures.
func TestPageSections(t *testing.T) {
	page := func(row map[string]any) map[string]any { return map[string]any{"rows": []any{row}} }
	block := func(b map[string]any) []any { return []any{b} }
	for _, w := range []string{"hero", "services", "figures", "beside", "logos", "files", "codebox"} {
		if err := checkLayout(page(map[string]any{"ground": "deep", "width": "full", "space": "large", "cols": block(map[string]any{"widget": w, "width": 12})})); err != nil {
			t.Errorf("%s: %v", w, err)
		}
	}
	for name, row := range map[string]map[string]any{
		"ground": {"ground": "url(x)", "cols": block(map[string]any{"widget": "hero"})},
		"width":  {"width": "wide", "cols": block(map[string]any{"widget": "hero"})},
		"space":  {"space": "huge", "cols": block(map[string]any{"widget": "hero"})},
		"button": {"cols": block(map[string]any{"widget": "hero", "buttons": []any{map[string]any{"url": "javascript:alert(1)"}}})},
	} {
		if checkLayout(page(row)) == nil {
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
