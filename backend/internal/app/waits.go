package app

import (
	"context"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// CaseWait is something a case waits for that is not a person's step, and
// until when, so that a quiet case does not look like a forgotten one.
type CaseWait struct {
	Node  string     `json:"node"`
	Name  string     `json:"name"`
	Kind  string     `json:"kind"`            // time | message | cases | system | stopped
	Until *time.Time `json:"until,omitempty"` // it goes on by itself then
}

var waitKinds = map[engine.WaitKind]string{engine.WaitTimer: "time", engine.WaitEventGW: "message", engine.WaitMessage: "message", engine.WaitSignal: "message",
	engine.WaitCondition: "message", engine.WaitCall: "cases", engine.WaitJob: "system", engine.WaitIncident: "stopped"}

func (s *Service) CaseWaits(ctx context.Context, c *store.Case) []CaseWait {
	out := []CaseWait{}
	if c.Instance == nil || c.Instance.Status != engine.Running {
		return out
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return out
	}
	ts, _ := s.S.ListTimers(ctx, c.ID)
	for _, t := range c.Instance.Tokens {
		n, kind := p.Nodes[t.Node], waitKinds[t.Wait]
		if n == nil || kind == "" || t.MIInner {
			continue
		}
		w := CaseWait{Node: n.ID, Name: n.Name, Kind: kind}
		for _, x := range ts {
			// the time of the step itself, not one that hangs on its edge
			if x.TokenID == t.ID && x.Unset == "" && (x.Node == t.Node || t.Wait == engine.WaitEventGW) && (w.Until == nil || x.DueAt.Before(*w.Until)) {
				due := x.DueAt
				w.Until = &due
			}
		}
		out = append(out, w)
	}
	return out
}
