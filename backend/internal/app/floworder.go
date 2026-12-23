package app

import (
	"sort"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/bpmn"
)

// flowOrder numbers the elements of a flow in the order work passes them:
// a step comes after everything that leads to it; ways back do not count.
func flowOrder(p *bpmn.Process) map[string]int {
	next := map[string][]string{}
	var starts, rest []string
	for id, n := range p.Nodes {
		for _, fid := range n.Outgoing {
			if f := p.Flows[fid]; f != nil {
				next[id] = append(next[id], f.Target)
			}
		}
		switch {
		case n.AttachedTo != "":
			next[n.AttachedTo] = append(next[n.AttachedTo], id)
		case n.Parent != "" && len(n.Incoming) == 0:
			next[n.Parent] = append(next[n.Parent], id)
		case len(n.Incoming) == 0:
			starts = append(starts, id)
		default:
			rest = append(rest, id)
		}
	}
	sort.Strings(starts)
	sort.Strings(rest) // a flow that is only a circle still gets an order
	seen, done := map[string]bool{}, []string{}
	var visit func(string)
	visit = func(id string) {
		if seen[id] || p.Nodes[id] == nil {
			return
		}
		seen[id] = true
		for i := len(next[id]) - 1; i >= 0; i-- { // the first way out comes first
			visit(next[id][i])
		}
		done = append(done, id)
	}
	for i := len(rest) - 1; i >= 0 && len(starts) == 0; i-- {
		visit(rest[i])
	}
	for i := len(starts) - 1; i >= 0; i-- {
		visit(starts[i])
	}
	out := make(map[string]int, len(p.Nodes))
	for id := range p.Nodes {
		out[id] = len(p.Nodes)
	}
	for i, id := range done {
		out[id] = len(done) - 1 - i
	}
	return out
}
