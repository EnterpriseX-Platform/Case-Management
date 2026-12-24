package app

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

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
	m := &moving{src, dst, req.Mapping}
	unm := map[string]bool{}
	var todo []*store.Case
	for _, c := range cases {
		if c.Instance == nil || c.Instance.Status != engine.Running || (len(want) > 0 && !want[c.ID]) {
			continue
		}
		cm := CaseMigration{CaseID: c.ID, Number: c.Number}
		var lost []string
		cm.Moves, lost = m.plan(c.Instance)
		for _, n := range lost {
			unm[n] = true
			cm.Error = fmt.Sprintf("step %s has no mapping", n)
		}
		for a, b := range cm.Moves {
			if cm.Error == "" && !m.reachable(a, b) {
				cm.Error = (&engine.PartError{Step: nodeName(dst, b)}).Error()
			}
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
	// said when it begins as well: a run that is cut off leaves its cases moved,
	// and nothing that tells of the run
	if err := s.audit(ctx, by, "migration.begin", "version", req.To, map[string]any{"job": res.JobID, "from": req.From, "cases": len(todo)}); err != nil {
		return nil, err
	}
	for i := range todo {
		if res.Cases[i].Error != "" {
			res.Failed++
			continue
		}
		err := s.tx(ctx, func(ctx context.Context) error {
			c, err := s.S.GetCase(ctx, todo[i].ID) // people go on working while the others are moved
			if err != nil {
				return err
			}
			if c.Instance.Status != engine.Running || c.VersionID != req.From {
				return conflict("the case is closed or was moved by now")
			}
			moves, lost := m.plan(c.Instance)
			if len(lost) > 0 {
				return invalid("step %s has no mapping", lost[0])
			}
			res.Cases[i].Moves = moves
			before := *c.Instance
			if err := s.auditCase(ctx, by, "case.migrate", c, map[string]any{"job": res.JobID, "fromVersion": req.From, "toVersion": req.To, "before": before.Vars, "tokens": before.Tokens}); err != nil {
				return err
			}
			return s.migrateCase(ctx, by, c, m, req.To, moves)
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

func (s *Service) migrateCase(ctx context.Context, by Actor, c *store.Case, m *moving, toVersion string, moves map[string]string) error {
	in, src, dst := c.Instance, m.src, m.dst
	in.VersionID, c.VersionID = toVersion, toVersion
	v, err := s.S.GetVersion(ctx, toVersion)
	if err != nil {
		return err
	}
	if v.Model != nil {
		recalc(v.Model, in.Vars) // figures the new version adds, or works out another way
	}
	if err := s.moveExtras(ctx, by, c, m, toVersion, moves); err != nil {
		return err
	}
	to, was := m.leaving(in, moves), map[string]string{}
	for _, t := range in.Tokens {
		if n := dst.Nodes[moves[t.Node]]; n != nil && t.Via != "" {
			t.Via = m.ways(t.Via, src.Nodes[t.Node], n)
		}
		if to[t.ID] != "" || m.within(in, t, moves) != nil {
			continue
		}
		if t.Node != moves[t.Node] {
			was[t.ID], t.Node = t.Node, moves[t.Node] // drawn again: what is inside goes on
		}
		// same step exists: keep token and its open work item
		in.History = append(in.History, engine.HistoryEntry{At: s.Now(), Node: t.Node, Event: "migrate", Token: t.ID, By: by.ID})
	}
	// before anything moves: what goes on after that sets its own deadlines
	if err := s.keepClocks(ctx, c, src, dst, to, was); err != nil {
		return err
	}
	fx, err := s.E.MoveTokens(ctx, src, dst, in, to, by.ID)
	if err != nil {
		return err
	}
	if len(to) == 0 {
		if err := s.restage(ctx, c, v.Model, dst); err != nil {
			return err
		}
	}
	return s.apply(ctx, by, c, dst, fx)
}

// restage puts a case that stays at its steps into the stage the new version
// has them in. Nothing happened in the case: nobody is told, and the stage
// began when the case came to its steps, not now.
func (s *Service) restage(ctx context.Context, c *store.Case, m *store.CaseModel, p *bpmn.Process) error {
	next := currentStage(m, p, c, "")
	if next == "" || next == c.Stage {
		return nil
	}
	i := slices.IndexFunc(c.StageHistory, func(h store.StageEntry) bool { return h.Left == nil })
	since := c.CreatedAt
	if i >= 0 {
		since = c.StageHistory[i].At
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	if err != nil {
		return err
	}
	slices.SortFunc(ws, func(a, b *store.Work) int { return b.CreatedAt.Compare(a.CreatedAt) })
	began := since
	for _, w := range steps(ws) { // back to the first of the steps in a row that lie in the stage
		if stageOf(m, p, w.Node) != next {
			break
		}
		if began = w.CreatedAt; !began.After(since) {
			began = since
			break
		}
	}
	if i >= 0 && began.Equal(since) { // the same stage under another key
		c.StageHistory[i].Stage = next
	} else {
		if i >= 0 {
			c.StageHistory[i].Left = &began
		}
		c.StageHistory = append(c.StageHistory, store.StageEntry{Stage: next, At: began})
	}
	c.Stage = next
	return nil
}

// moving is what one version is to another: a step to a step by mapping, or by
// the same id.
type moving struct {
	src, dst *bpmn.Process
	mapping  map[string]string
}

func (m *moving) target(node string) (string, bool) {
	if t, ok := m.mapping[node]; ok {
		return t, m.dst.Nodes[t] != nil
	}
	x, n := m.src.Nodes[node], m.dst.Nodes[node]
	if x != nil && n != nil && n.Type == x.Type && m.samePart(node, node) {
		return node, true
	}
	return "", false
}

// plan says where the steps a case stands at go, and which go nowhere. What is
// inside a part that is left goes with the part, unless it has a step of its
// own outside.
func (m *moving) plan(in *engine.Instance) (map[string]string, []string) {
	moves, lost := map[string]string{}, []string{}
	for _, t := range in.Tokens {
		if to, ok := m.target(t.Node); ok {
			moves[t.Node] = to
		}
	}
	for _, t := range in.Tokens {
		if part := m.within(in, t, moves); part != nil && !m.own(t, part) && (m.mapping[t.Node] == "" || m.inside(m.mapping[t.Node], moves[part.Node])) {
			moves[t.Node] = moves[part.Node]
		} else if moves[t.Node] == "" {
			lost = append(lost, t.Node)
		}
	}
	return moves, lost
}

// within is the part token t is in that the case leaves as a whole.
func (m *moving) within(in *engine.Instance, t *engine.Token, moves map[string]string) *engine.Token {
	var part *engine.Token
	for c := findToken(in, t.Scope); c != nil; c = findToken(in, c.Scope) {
		if moves[c.Node] != "" && !m.kept(c, moves[c.Node]) {
			part = c
		}
	}
	return part
}

// inside: step stands in part of the new version, or is it.
func (m *moving) inside(step, part string) bool {
	for n := m.dst.Nodes[step]; n != nil; n = m.dst.Nodes[n.Parent] {
		if n.ID == part {
			return true
		}
	}
	return false
}

// own: somebody said where t goes, and that is not inside another part.
func (m *moving) own(t, part *engine.Token) bool {
	to := m.dst.Nodes[m.mapping[t.Node]]
	return to != nil && !t.MIInner && t.Node != part.Node && t.Wait != engine.WaitScope && t.Wait != engine.WaitMulti && m.reachable(part.Node, to.ID)
}

// kept: t stays where it is, and what is open in it goes on.
func (m *moving) kept(t *engine.Token, to string) bool {
	return m.sameStep(t.Node, to) || m.drawnAgain(t.Node, to) && (t.MIInner || t.Wait == engine.WaitCall || t.Wait == engine.WaitMulti || t.Wait == engine.WaitScope)
}

// leaving are the tokens that begin a step anew. A part nobody goes with is
// not among them: all that was in it went its own way.
func (m *moving) leaving(in *engine.Instance, moves map[string]string) map[string]string {
	to, with, alone := map[string]string{}, map[string]bool{}, map[string]bool{}
	for _, t := range in.Tokens {
		part := m.within(in, t, moves)
		if part == nil {
			if !m.kept(t, moves[t.Node]) {
				to[t.ID] = moves[t.Node]
			}
			continue
		}
		if t.Wait == engine.WaitScope || t.Wait == engine.WaitMulti {
			continue
		}
		if m.own(t, part) {
			to[t.ID], alone[part.ID] = moves[t.Node], true
		} else {
			with[part.ID] = true
		}
	}
	for id := range alone {
		if !with[id] {
			delete(to, id)
		}
	}
	return to
}

// ways are the lines a token came to join was by, as they are called now that
// the join is n: a line is known by the step it comes from, or by the way that
// leads on from there. One nobody knows may be any of the lines that are new.
func (m *moving) ways(via string, was, n *bpmn.Node) string {
	now := func(step string) string { // the same step in the new version
		if to := m.dst.Nodes[cmp.Or(m.mapping[step], step)]; to != nil {
			return to.ID
		}
		for id := range m.dst.Nodes {
			if engine.Renamed(m.src, m.dst, step, id) {
				return id
			}
		}
		return ""
	}
	known := map[string]bool{}
	for _, fid := range was.Incoming {
		known[now(m.src.Flows[fid].Source)] = true
	}
	fresh := slices.ContainsFunc(n.Incoming, func(x string) bool { return !known[m.dst.Flows[x].Source] })
	var out []string
	for _, fid := range strings.Split(via, ",") {
		f := m.src.Flows[fid]
		if f == nil {
			return ""
		}
		from := now(f.Source)
		is := func(x string) bool { return m.dst.Flows[x].Source == from && !slices.Contains(out, x) }
		i := slices.IndexFunc(n.Incoming, func(x string) bool { return x == fid && is(x) })
		if i < 0 {
			i = slices.IndexFunc(n.Incoming, is)
		}
		if i >= 0 {
			out = append(out, n.Incoming[i])
		} else if fresh {
			return ""
		}
	}
	return cmp.Or(strings.Join(out, ","), engine.WayGone)
}

// samePart: step a of src stands in the same part of the flow as step b of
// dst, and so does that part.
func (m *moving) samePart(a, b string) bool {
	x, y := m.src.Nodes[a], m.dst.Nodes[b]
	if x == nil || y == nil || x.Parent == "" || y.Parent == "" {
		return x != nil && y != nil && x.Parent == y.Parent
	}
	return cmp.Or(m.mapping[x.Parent], x.Parent) == y.Parent && m.samePart(x.Parent, y.Parent)
}

// reachable: a case at step a may be moved to b: b stands in no part of the
// flow, or in one the case is in already.
func (m *moving) reachable(a, b string) bool {
	in := m.dst.Nodes[b].Parent
	for x := m.src.Nodes[a]; in != "" && x != nil; x = m.src.Nodes[x.Parent] {
		if x.Parent != "" && cmp.Or(m.mapping[x.Parent], x.Parent) == in && m.samePart(x.Parent, in) {
			return true
		}
	}
	return in == ""
}

// sameStep: whoever is at a stays there in the new version. Another kind of
// step under the same id begins anew, and so does a wait for something else.
func (m *moving) sameStep(a, b string) bool {
	x, y := m.src.Nodes[a], m.dst.Nodes[b]
	return a == b && x != nil && y != nil && x.Type == y.Type && m.samePart(a, b) && waitsFor(x) == waitsFor(y)
}

// waitsFor is the event a step stands for. A deadline that changed goes on
// from when it began, and what a wait is called says nothing.
func waitsFor(n *bpmn.Node) [3]string {
	if n.Type != bpmn.IntermediateCatchEvent && n.Type != bpmn.ReceiveTask {
		return [3]string{}
	}
	ref := ""
	switch {
	case n.Event == bpmn.EvSignal:
		ref = cmp.Or(n.SignalRef, n.Name)
	case n.Type == bpmn.ReceiveTask:
		ref = cmp.Or(n.MessageRef, n.Ext["message"], n.Name)
	case n.Event == bpmn.EvMessage:
		ref = cmp.Or(n.MessageRef, n.Name)
	}
	return [3]string{string(n.Event), ref, n.ConditionExp}
}

// drawnAgain: a step that opens a sub-case, or a part of the flow, that only
// has another id now.
func (m *moving) drawnAgain(a, b string) bool {
	x, y := m.src.Nodes[a], m.dst.Nodes[b]
	return x != nil && y != nil && m.dst.Nodes[a] == nil && m.src.Nodes[b] == nil && x.Type == y.Type &&
		(x.Type == bpmn.CallActivity || x.Type == bpmn.SubProcess || x.Type == bpmn.AdHocSubProcess || x.Type == bpmn.Transaction) &&
		x.CalledElem == y.CalledElem && reflect.DeepEqual(x.MultiInstance, y.MultiInstance) && m.samePart(a, b)
}

func nodeName(p *bpmn.Process, node string) string {
	if n := p.Nodes[node]; n != nil && n.Name != "" {
		return n.Name
	}
	return node
}

// keepClocks carries the deadlines of the steps that are kept over to the new
// version. One that was drawn again under another id is known by its time and
// goes on; one that is new starts now; one that is gone is dropped. What
// already came does not come again. was says which step a token stood at that
// is under another id by now.
func (s *Service) keepClocks(ctx context.Context, c *store.Case, src, dst *bpmn.Process, moved, was map[string]string) error {
	all, err := s.S.ListTimers(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, t := range c.Instance.Tokens {
		old := *t
		old.Node = cmp.Or(was[t.ID], t.Node)
		if _, ok := moved[t.ID]; ok || src.Nodes[old.Node] == nil {
			continue
		}
		had, is := engine.Clocks(src, &old), engine.Clocks(dst, t)
		same := map[string]*bpmn.Node{} // old id -> what it is now
		take := func(eq func(a, b *bpmn.Node) bool) {
			for _, a := range had {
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
		for _, a := range had {
			for _, tm := range all {
				if tm.TokenID != t.ID || tm.At() != a.ID {
					continue
				}
				now := same[a.ID]
				if now == nil {
					if err := s.S.DeleteTimer(ctx, tm.ID); err != nil {
						return err
					}
				} else if now.ID != a.ID {
					tm.Move(now.ID)
					if err := s.S.PutTimer(ctx, tm); err != nil {
						return err
					}
				}
			}
		}
		for _, b := range is {
			tm := s.E.Clock(ctx, dst, c.Instance, t.ID, b)
			if err := s.putClock(ctx, c, dst, &tm); err != nil {
				return err
			}
		}
	}
	return nil
}
