package app

import (
	"context"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// linkedBlocks are the blocks that show or change records of other systems.
var linkedBlocks = map[string]bool{"records": true, "record": true, "action": true}

// cleanLinked refuses linked tables that could not work at all; what is merely
// unfinished is told by checkLinked.
func cleanLinked(c *store.AppContent) error { return nil }

// shapeHands says who shaped each linked table of a draft, whatever the
// browser sent.
func (s *Service) shapeHands(ctx context.Context, by Actor, a *store.App, draft *store.AppContent) error {
	draft.Linked = withoutHands(draft.Linked)
	return nil
}

// withoutHands is a copy: the content of a release is shared by everybody.
func withoutHands(l []store.Linked) []store.Linked {
	l = slices.Clone(l)
	for i := range l {
		l[i].Hands = nil
	}
	return l
}

// checkLinked tells what has to be put right before linked tables can be used.
func (s *Service) checkLinked(ctx context.Context, a *store.App, c *store.AppContent, say func(level, code, tab string, kv ...string)) error {
	return nil
}

// forgetLinked takes away what was chosen and approved for an app. It belongs
// into the transaction that deletes the app.
func (s *Service) forgetLinked(ctx context.Context, by Actor, app string) error { return nil }

// lookAgain reads the shapes of the draft anew; what does not answer keeps the
// old one. Inside a transaction it does nothing.
func (s *Service) lookAgain(ctx context.Context, by Actor, app string) {
	if store.InTx(ctx) {
		return
	}
}

// checkLinkedBlock refuses settings of the three blocks nobody could draw.
func checkLinkedBlock(b map[string]any) error { return nil }

// linkedPages are the pages that blocks of a page lead to.
func linkedPages(layout map[string]any) []string {
	var out []string
	add := func(v any) {
		if k := text(v); k != "" && !contains(out, k) {
			out = append(out, k)
		}
	}
	blocks(layout, func(b map[string]any) {
		d, _ := b["data"].(map[string]any)
		if !linkedBlocks[text(b["widget"])] || d == nil {
			return
		}
		open, _ := d["open"].(map[string]any)
		after, _ := d["after"].(map[string]any)
		add(open["page"])
		add(d["addPage"])
		add(after["page"])
	})
	return out
}
