package app

import (
	"regexp"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/bpmn"
)

var decisionCond = regexp.MustCompile(`^\$\{\s*([A-Za-z_][A-Za-z0-9_.]*)\s*==\s*true\s*\}$`)

// decisionField names the yes/no field an approval step decides: the step
// leads straight into a choice whose "yes" path tests `${field == true}`.
// It returns "" for steps that decide nothing.
func decisionField(p *bpmn.Process, node string) string {
	if p == nil {
		return ""
	}
	n := p.Nodes[node]
	if n == nil {
		return ""
	}
	for _, fid := range n.Outgoing {
		f := p.Flows[fid]
		if f == nil {
			continue
		}
		gw := p.Nodes[f.Target]
		if gw == nil || gw.Type != bpmn.ExclusiveGateway {
			continue
		}
		for _, gid := range gw.Outgoing {
			if g := p.Flows[gid]; g != nil {
				if m := decisionCond.FindStringSubmatch(g.Condition); m != nil {
					return m[1]
				}
			}
		}
	}
	return ""
}
