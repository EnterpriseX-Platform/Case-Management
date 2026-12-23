package app

import (
	"regexp"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
)

var decisionCond = regexp.MustCompile(`^(?:\$\{)?\s*([A-Za-z_][A-Za-z0-9_.]*)\s*==\s*true\s*\}?$`)

// decisionField names the yes/no field an approval step decides: the step
// leads straight into a choice whose "yes" path tests `${field == true}`.
// Steps done at the same time say it themselves (cm:outcome), because the
// choice comes only after all of them. It returns "" for steps that decide nothing.
func decisionField(p *bpmn.Process, node string) string {
	if p == nil {
		return ""
	}
	n := p.Nodes[node]
	if n == nil {
		return ""
	}
	if pn, err := engine.PanelOf(n); err == nil && pn != nil {
		return pn.Decision
	}
	if n.Ext["outcome"] != "" {
		return n.Ext["outcome"]
	}
	own := regexp.MustCompile(`\b` + regexp.QuoteMeta(node) + `_approved\b`)
	other := ""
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
				// its own outcome, however it is asked ("is rejected", or with an
				// amount), counts before a yes/no field another line asks
				if own.MatchString(g.Condition) {
					return node + "_approved"
				}
				if m := decisionCond.FindStringSubmatch(g.Condition); m != nil && other == "" {
					other = m[1]
				}
			}
		}
	}
	return other
}
