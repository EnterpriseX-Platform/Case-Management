package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// ReopensAt: a closed case may go on from this step. Somebody does it, once,
// and it stands in no part of its own.
func ReopensAt(p *bpmn.Process, node string) bool {
	n := p.Nodes[node]
	if n == nil || n.Parent != "" || n.Type != bpmn.UserTask && n.Type != bpmn.ManualTask && n.Type != bpmn.Task {
		return false
	}
	x, err := RepeatOf(n)
	return err == nil && x == nil
}

// Reopen lets a completed or cancelled instance go on from a step, with one
// token there. The data of the case stay as they are, and the numbers of the
// tokens go on, so that none comes twice.
func (e *Engine) Reopen(ctx context.Context, p *bpmn.Process, in *Instance, node, by string) (*Effects, error) {
	if in.Status != Completed && in.Status != Cancelled {
		return nil, fmt.Errorf("engine: instance %s is %s and cannot be opened again", in.ID, in.Status)
	}
	if !ReopensAt(p, node) {
		return nil, errors.New("engine: a closed case cannot go on from step " + node)
	}
	in.Status, in.Error, in.ErrorCode, in.Tokens = Running, "", "", nil
	r := e.newRun(ctx, p, in, by)
	r.log(node, "reopen", "")
	r.q = append(r.q, &Token{ID: r.tid(), Node: node})
	return r.fx, r.drain()
}

// AloneFrom: a single token can go on from node to the end. It cannot when it
// comes to a parallel join that also waits for ways nobody walks: those beside
// the one it is on. A fork on its way that leads to every line of the join
// fills them all; a way back to that fork does not help who goes straight on.
func AloneFrom(p *bpmn.Process, node string) bool {
	r := &run{p: p}
	for _, j := range p.Nodes {
		if j.Type != bpmn.ParallelGateway || len(j.Incoming) < 2 {
			continue
		}
		fills := map[string]bool{} // forks that lead to every line
		for _, n := range p.Nodes {
			if n == j || len(n.Outgoing) < 2 || n.Type == bpmn.ExclusiveGateway || n.Type == bpmn.EventBasedGateway {
				continue
			}
			all := true
			for _, fid := range j.Incoming {
				all = all && r.canUse(n.ID, fid, j.ID)
			}
			fills[n.ID] = all
		}
		if r.walk(node, func(fid string) bool { return p.Flows[fid].Target == j.ID }, "", func(fid string) bool { return fills[p.Flows[fid].Source] }) {
			return false
		}
	}
	return true
}
