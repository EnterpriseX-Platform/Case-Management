package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func linkedBlock(widget string, data map[string]any) map[string]any {
	return map[string]any{"rows": []any{map[string]any{"cols": []any{map[string]any{"widget": widget, "width": 12, "data": data}}}}}
}

// Who shaped a table is no difference in content, and to compare it takes
// nothing away from the release everybody shares.
func TestSameContentLeavesHands(t *testing.T) {
	c := func(hands ...string) store.AppContent {
		return store.AppContent{Name: store.Text{Th: "ก"}, Linked: []store.Linked{{Key: "loans", Hands: hands}}}
	}
	a, b := c("ann"), c("bob", "carl")
	if !sameContent(a, b) {
		t.Fatal("other hands count as another content")
	}
	if len(a.Linked[0].Hands) != 1 || len(b.Linked[0].Hands) != 2 {
		t.Fatalf("the hands are gone: %v %v", a.Linked[0].Hands, b.Linked[0].Hands)
	}
	if b.Linked[0].Object = "public.loans"; sameContent(a, b) {
		t.Fatal("another table counts as the same content")
	}
}

func TestLinkedPages(t *testing.T) {
	all := map[string]any{"open": map[string]any{"page": "one"}, "addPage": "new", "after": map[string]any{"go": "page", "page": "done"}}
	if l := linkedPages(linkedBlock("records", all)); !slices.Equal(l, []string{"one", "new", "done"}) {
		t.Fatalf("%v", l)
	}
	if l := linkedPages(linkedBlock("list", all)); l != nil {
		t.Fatalf("a list of cases leads to %v", l)
	}
	if l := linkedPages(linkedBlock("records", nil)); l != nil {
		t.Fatalf("a new block leads to %v", l)
	}
}

func TestLinkedBlocksOnlyInApps(t *testing.T) {
	for w := range linkedBlocks {
		if err := checkLayout("portal", linkedBlock(w, map[string]any{})); err != nil {
			t.Errorf("%s: %v", w, err)
		}
		for _, kind := range []string{"task", "case", "page"} {
			if err := checkLayout(kind, linkedBlock(w, map[string]any{})); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s on a page of the kind %s: %v", w, kind, err)
			}
		}
	}
}
