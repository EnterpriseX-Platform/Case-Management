package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// MigrationRequest moves running cases from one version to another.
// Mapping maps source step id -> target step id; steps whose id exists in the
// target version map to themselves automatically.
type MigrationRequest struct {
	From    string            `json:"from"`
	To      string            `json:"to"`
	Mapping map[string]string `json:"mapping"`
	CaseIDs []string          `json:"caseIds,omitempty"` // empty = all running cases of From
	DryRun  bool              `json:"dryRun"`
}

type CaseMigration struct {
	CaseID string            `json:"caseId"`
	Number string            `json:"number"`
	Moves  map[string]string `json:"moves"` // from node -> to node
	Error  string            `json:"error,omitempty"`
}

type MigrationResult struct {
	JobID      string          `json:"jobId,omitempty"`
	DryRun     bool            `json:"dryRun"`
	Diff       *Diff           `json:"diff"`
	Unmapped   []string        `json:"unmapped"` // removed steps that still hold cases
	Cases      []CaseMigration `json:"cases"`
	OK, Failed int
}

func (s *Service) Migrate(ctx context.Context, by Actor, req MigrationRequest) (*MigrationResult, error) {
	if !by.Has(RoleAdmin) && !by.Has(RoleSupervisor) {
		return nil, ErrForbidden
	}
	src, sv, err := s.Process(ctx, req.From)
	if err != nil {
		return nil, err
	}
	dst, dv, err := s.Process(ctx, req.To)
	if err != nil {
		return nil, err
	}
	if sv.ProcessKey != dv.ProcessKey {
		return nil, invalid("versions belong to different case types")
	}
	if dv.Status != store.Published && dv.Status != store.Approved {
		return nil, invalid("target version must be approved or published")
	}
	res := &MigrationResult{DryRun: req.DryRun, Diff: DiffProcesses(req.From, req.To, src, dst), Unmapped: []string{}}
	cases, err := s.S.ListCases(ctx, sv.ProcessKey, req.From, 0)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, c := range req.CaseIDs {
		want[c] = true
	}
	target := func(node string) (string, bool) {
		if t, ok := req.Mapping[node]; ok {
			return t, dst.Nodes[t] != nil
		}
		if n := dst.Nodes[node]; n != nil && n.Type == src.Nodes[node].Type {
			return node, true
		}
		return "", false
	}
	plan := func(c *store.Case) (map[string]string, []string) {
		moves, lost := map[string]string{}, []string{}
		for _, t := range c.Instance.Tokens {
			if to, ok := target(t.Node); ok {
				moves[t.Node] = to
			} else {
				lost = append(lost, t.Node)
			}
		}
		return moves, lost
	}
	unm := map[string]bool{}
	var todo []*store.Case
	for _, c := range cases {
		if c.Instance == nil || c.Instance.Status != engine.Running || (len(want) > 0 && !want[c.ID]) {
			continue
		}
		cm := CaseMigration{CaseID: c.ID, Number: c.Number}
		var lost []string
		cm.Moves, lost = plan(c)
		for _, n := range lost {
			unm[n] = true
			cm.Error = fmt.Sprintf("step %s has no mapping", n)
		}
		res.Cases = append(res.Cases, cm)
		todo = append(todo, c)
	}
	for n := range unm {
		res.Unmapped = append(res.Unmapped, n)
	}
	if req.DryRun || len(unm) > 0 {
		for _, c := range res.Cases {
			if c.Error != "" {
				res.Failed++
			} else {
				res.OK++
			}
		}
		res.DryRun = true
		return res, nil
	}
	res.JobID = id.New()
	for i := range todo {
		err := s.tx(ctx, func(ctx context.Context) error {
			c, err := s.S.GetCase(ctx, todo[i].ID) // people go on working while the others are moved
			if err != nil {
				return err
			}
			if c.Instance.Status != engine.Running || c.VersionID != req.From {
				return conflict("the case is closed or was moved by now")
			}
			moves, lost := plan(c)
			if len(lost) > 0 {
				return invalid("step %s has no mapping", lost[0])
			}
			res.Cases[i].Moves = moves
			before := *c.Instance
			if err := s.auditCase(ctx, by, "case.migrate", c, map[string]any{"job": res.JobID, "fromVersion": req.From, "toVersion": req.To, "before": before.Vars, "tokens": before.Tokens}); err != nil {
				return err
			}
			return s.migrateCase(ctx, by, c, src, dst, req.To, moves)
		})
		if err != nil {
			res.Cases[i].Error = err.Error()
			res.Failed++
		} else {
			res.OK++
		}
	}
	if err := s.audit(ctx, by, "migration.run", "version", req.To, map[string]any{"job": res.JobID, "ok": res.OK, "failed": res.Failed}); err != nil {
		return res, err
	}
	return res, nil
}

func (s *Service) migrateCase(ctx context.Context, by Actor, c *store.Case, src, dst *bpmn.Process, toVersion string, moves map[string]string) error {
	in := c.Instance
	in.VersionID, c.VersionID = toVersion, toVersion
	to := map[string]string{}
	for _, t := range in.Tokens {
		if moves[t.Node] != t.Node || src.Nodes[t.Node] == nil || dst.Nodes[t.Node].Type != src.Nodes[t.Node].Type {
			to[t.ID] = moves[t.Node] // another kind of step under the same id begins anew as well
			continue
		}
		// same step exists: keep token and its open work item
		in.History = append(in.History, engine.HistoryEntry{At: s.Now(), Node: t.Node, Event: "migrate", Token: t.ID, By: by.ID})
	}
	fx, err := s.E.MoveTokens(ctx, src, dst, in, to, by.ID)
	if err != nil {
		return err
	}
	if err := s.keepClocks(ctx, c, src, dst, to); err != nil {
		return err
	}
	return s.apply(ctx, by, c, dst, fx)
}

// keepClocks carries the deadlines of the steps that are kept over to the new
// version. One that was drawn again under another id is known by its time and
// goes on; one that is new starts now; one that is gone is dropped. What
// already came does not come again.
func (s *Service) keepClocks(ctx context.Context, c *store.Case, src, dst *bpmn.Process, moved map[string]string) error {
	all, err := s.S.ListTimers(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, t := range c.Instance.Tokens {
		if _, ok := moved[t.ID]; ok || src.Nodes[t.Node] == nil {
			continue
		}
		was, is := engine.Clocks(src, t), engine.Clocks(dst, t)
		same := map[string]*bpmn.Node{} // old id -> what it is now
		take := func(eq func(a, b *bpmn.Node) bool) {
			for _, a := range was {
				if same[a.ID] != nil {
					continue
				}
				if i := slices.IndexFunc(is, func(b *bpmn.Node) bool { return eq(a, b) }); i >= 0 {
					same[a.ID] = is[i]
					is = slices.Delete(is, i, i+1)
				}
			}
		}
		take(func(a, b *bpmn.Node) bool { return a.ID == b.ID })
		take(func(a, b *bpmn.Node) bool { return a.TimerExpr == b.TimerExpr })
		for _, a := range was {
			for _, tm := range all {
				if tm.TokenID != t.ID || tm.Node != a.ID {
					continue
				}
				now := same[a.ID]
				if now == nil {
					if err := s.S.DeleteTimer(ctx, tm.ID); err != nil {
						return err
					}
				} else if now.ID != a.ID {
					tm.Node = now.ID
					if err := s.S.PutTimer(ctx, tm); err != nil {
						return err
					}
				}
			}
		}
		for _, b := range is {
			due, err := s.E.Due(ctx, dst, c.Instance, b.TimerExpr)
			if err != nil {
				continue // as when a step begins
			}
			if err := s.S.PutTimer(ctx, &engine.Timer{ID: id.New(), InstanceID: c.Instance.ID, TokenID: t.ID, Node: b.ID, DueAt: due}); err != nil {
				return err
			}
		}
	}
	return nil
}
