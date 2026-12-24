package app

// Deciding several pieces of work at once, on the steps where the builder of
// the case type allows it. Every item goes through the same checks as when it
// is opened by itself, in a transaction of its own: one that cannot be sent
// does not hold up the others.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

const mostAtOnce = 100

// DecideIn is one decision for several pieces of work.
type DecideIn struct {
	IDs    []string `json:"ids"`
	Back   bool     `json:"back"` // sent back instead of approved
	Reason string   `json:"reason"`
}

// Decided is how it went for one of them.
type Decided struct {
	ID    string `json:"id"`
	Case  string `json:"case,omitempty"`
	Title string `json:"title,omitempty"`
	Error string `json:"error,omitempty"`
	To    string `json:"to,omitempty"` // the step it was sent back to
}

type manyKey struct{}

// many goes with each answer: the proof counts for the whole set, and the
// audit trail keeps the remark and how many were decided together.
type many struct {
	key, remark string
	n           int
}

func manyOf(ctx context.Context) many { m, _ := ctx.Value(manyKey{}).(many); return m }

func setKey(ids []string, back bool) string {
	x := append([]string{}, ids...)
	sort.Strings(x)
	how := "approve"
	if back {
		how = "back"
	}
	h := sha256.Sum256([]byte(how + "|" + strings.Join(x, "|")))
	return "many-" + hex.EncodeToString(h[:16])
}

// inMany says whether a step may be decided together with others, and whether
// it can be sent back.
func inMany(w *store.Work, p *bpmn.Process, b *store.Binding) (yes, back bool) {
	if b == nil || !b.Bulk || p == nil || p.Nodes[w.Node] == nil || firstNonEmpty(w.Decision, decisionField(p, w.Node)) == "" || scorePanel(p, w.Node) != nil {
		return false, false
	}
	return true, len(sendBackSteps(p.Nodes[w.Node])) > 0
}

// markMany adds to the rows of a work list which ones can be ticked.
func (s *Service) markMany(ctx context.Context, by Actor, ws []*store.Work, versions map[string]string, rows []map[string]any) {
	type key struct{ version, node string }
	bs := map[key]*store.Binding{}
	read := map[string]bool{}
	for i, w := range ws {
		if w.Status != store.WorkOpen && w.Status != store.WorkClaimed || w.Assignee != "" && w.Assignee != by.ID {
			continue
		}
		version := versions[w.CaseID]
		if version == "" {
			continue
		}
		if !read[version] {
			read[version] = true
			if all, err := s.S.GetBindings(ctx, version); err == nil {
				for j := range all {
					if all[j].Bulk {
						bs[key{version, all[j].NodeID}] = &all[j]
					}
				}
			}
		}
		b := bs[key{version, w.Node}]
		if b == nil {
			continue
		}
		if p, _, err := s.Process(ctx, version); err == nil && s.canWork(ctx, by, w) {
			if yes, back := inMany(w, p, b); yes {
				rows[i]["many"], rows[i]["back"] = true, back
			}
		}
	}
}

// Decide approves or sends back several pieces of work.
func (s *Service) Decide(ctx context.Context, by Actor, in DecideIn) ([]Decided, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	seen := map[string]bool{}
	ids := in.IDs[:0:0]
	for _, x := range in.IDs {
		if x != "" && !seen[x] {
			seen[x] = true
			ids = append(ids, x)
		}
	}
	switch {
	case len(ids) == 0:
		return nil, invalid("choose at least one item")
	case len(ids) > mostAtOnce:
		return nil, invalid("at most %d items at once", mostAtOnce)
	case in.Back && in.Reason == "":
		return nil, invalid("write what must be changed")
	case len([]rune(in.Reason)) > 5000:
		return nil, invalid("the reason is too long")
	}
	ctx = context.WithValue(ctx, manyKey{}, many{key: setKey(ids, in.Back), remark: in.Reason, n: len(ids)})
	ws, cs := map[string]*store.Work{}, map[string]*store.Case{}
	out := make([]Decided, len(ids))
	// asked for the proof before anything is sent, never in the middle
	for i, x := range ids {
		out[i].ID = x
		w, err := s.S.GetWork(ctx, x)
		if err == nil && !s.canWork(ctx, by, w) {
			err = ErrForbidden
		}
		if err == nil && w.Extra != nil {
			err = errAdded
		}
		var c *store.Case
		if err == nil {
			c, err = s.S.GetCase(ctx, w.CaseID)
		}
		if err == nil {
			out[i].Case, out[i].Title = c.Number, c.Title
			var p *bpmn.Process
			if p, _, err = s.Process(ctx, c.VersionID); err == nil {
				if yes, _ := inMany(w, p, s.bindingOf(ctx, c.VersionID, w.Node)); !yes {
					err = invalid("this step has to be opened and decided by itself")
				} else if len(w.Draft) > 0 {
					err = invalid("an answer was started here; open it to finish")
				}
			}
		}
		if err == nil {
			var need *ConfirmNeeded
			if _, e := s.confirmed(ctx, by, w, c); errors.As(e, &need) {
				return nil, e
			} else if e != nil {
				err = e
			}
		}
		if err != nil {
			out[i].Error = err.Error()
			continue
		}
		ws[x], cs[x] = w, c
	}
	for i, x := range ids {
		w := ws[x]
		if w == nil {
			continue
		}
		var err error
		if in.Back {
			back, _ := s.WorkExtras(ctx, by, w, cs[x], nil)
			if len(back) == 0 {
				err = invalid("this cannot be sent back")
			} else if _, err = s.SendBack(ctx, by, x, back[0].Node, in.Reason); err == nil {
				out[i].To = back[0].Name
			}
		} else {
			var p *bpmn.Process
			if p, _, err = s.Process(ctx, cs[x].VersionID); err == nil {
				_, err = s.Complete(ctx, by, x, map[string]any{firstNonEmpty(w.Decision, decisionField(p, w.Node)): true})
			}
		}
		if err != nil {
			out[i].Error = err.Error()
		}
	}
	return out, nil
}
