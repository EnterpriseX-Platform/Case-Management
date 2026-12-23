package engine

import (
	"maps"
	"regexp"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// Work that is done once per row of a table: what a person, a sub-case or a
// system answers belongs to that row, not to the case. Before a row was
// finished its answers were written over each other on the case, and only the
// last one was left.

// SystemVars are set by the platform and never by an answer.
var SystemVars = map[string]bool{"caseNumber": true, "number": true, "initiator": true, "fiscalYear": true, "loopCounter": true}

// rowOf finds the row token t works on: the field that holds the table, the
// place of the row in it, and the row as it is now.
func (r *run) rowOf(t *Token) (key string, at int, row map[string]any) {
	for cur := t; cur != nil; cur = r.findToken(cur.Scope) {
		if cur.MIInner {
			if key, at, row = r.rowOfInner(cur); row != nil {
				return key, at, row
			}
		}
		if cur.Scope == "" {
			break
		}
	}
	return "", 0, nil
}

// rowOfInner is the row one of several tokens is for; none when the step
// repeats for something else than the rows of a table of the case.
func (r *run) rowOfInner(t *Token) (key string, at int, row map[string]any) {
	c := r.findToken(t.Scope)
	if c == nil {
		return "", 0, nil
	}
	n := r.p.Nodes[c.Node]
	i, _ := toInt(t.Locals["loopCounter"])
	if n == nil || n.MultiInstance == nil || i < 0 || i >= len(c.MIItems) {
		return "", 0, nil
	}
	was, ok := c.MIItems[i].(map[string]any)
	key = RowField(n.MultiInstance.Collection)
	rows, list := r.in.Vars[key].([]any)
	if !ok || !list {
		return "", 0, nil
	}
	if at = rowAt(rows, i, was); at < 0 {
		return key, len(rows), was // the row was taken out meanwhile: it comes back with its answer
	}
	return key, at, rows[at].(map[string]any)
}

// rowAt is where a row stands now: in its old place, unless another one with
// all its first values does.
func rowAt(rows []any, i int, was map[string]any) int {
	holds := func(j int) bool {
		m, ok := rows[j].(map[string]any)
		if !ok {
			return false
		}
		for k, v := range was {
			if !same(m[k], v) {
				return false
			}
		}
		return true
	}
	if i < len(rows) && holds(i) {
		return i
	}
	for j := range rows {
		if holds(j) {
			return j
		}
	}
	if i < len(rows) { // changed since, by its own answer or somebody's correction
		if _, ok := rows[i].(map[string]any); ok {
			return i
		}
	}
	return -1
}

// keep stores what a step answered: in its row when it works on one, else on
// the case.
func (r *run) keep(t *Token, out map[string]any) {
	if key, _, row := r.rowOf(t); row != nil {
		ev, mine := r.elementVar(t), map[string]any{}
		for k, v := range out {
			if _, col := row[k]; k == key || k == ev || SystemVars[k] || !col && same(r.in.Vars[k], v) {
				continue // shown to the person, not answered
			}
			mine[k] = v
		}
		out = mine
	}
	r.put(t, out)
}

// put writes values where step t keeps its own; nil takes one away.
func (r *run) put(t *Token, out map[string]any) {
	set := func(m map[string]any) {
		for k, v := range out {
			if m[k] = v; v == nil {
				delete(m, k)
			}
		}
	}
	key, at, row := r.rowOf(t)
	if row == nil {
		set(r.in.Vars)
		return
	}
	row = maps.Clone(row)
	set(row)
	rows, _ := r.in.Vars[key].([]any)
	rows = slices.Clone(rows)
	if at >= len(rows) {
		rows = append(rows, row)
	} else {
		rows[at] = row
	}
	r.in.Vars[key] = rows
}

// decide gives the case the decision of an approval asked once per row, which
// the choice after it looks at: yes when every row was approved. The answers
// themselves stay in the rows.
func (r *run) decide(c *Token, n *bpmn.Node) {
	k := decisionOf(r.p, n)
	if n.Type != bpmn.UserTask || k == "" {
		return
	}
	yes := true
	for i := range c.MIItems {
		_, _, row := r.rowOfInner(&Token{Scope: c.ID, Locals: map[string]any{"loopCounter": i}})
		if row == nil {
			return // repeated over something else: the answers are on the case already
		}
		ok, _ := row[k].(bool)
		yes = yes && ok
	}
	r.put(c, map[string]any{k: yes})
}

var decisionCond = regexp.MustCompile(`^(?:\$\{)?\s*([A-Za-z_][A-Za-z0-9_]*)\s*==\s*true\s*\}?$`)

// decisionOf is the yes/no field a step decides: what it says itself
// (cm:outcome, steps done at the same time), or the one the choice right
// after it asks.
func decisionOf(p *bpmn.Process, n *bpmn.Node) string {
	if n.Ext["outcome"] != "" {
		return n.Ext["outcome"]
	}
	for _, fid := range n.Outgoing {
		gw := p.Nodes[p.Flows[fid].Target]
		if gw == nil || gw.Type != bpmn.ExclusiveGateway {
			continue
		}
		for _, gid := range gw.Outgoing {
			if m := decisionCond.FindStringSubmatch(p.Flows[gid].Condition); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

func (r *run) elementVar(t *Token) string {
	for cur := t; cur != nil; cur = r.findToken(cur.Scope) {
		if cur.MIInner {
			if c := r.findToken(cur.Scope); c != nil {
				if n := r.p.Nodes[c.Node]; n != nil && n.MultiInstance != nil {
					return n.MultiInstance.ElementVar
				}
			}
			return ""
		}
		if cur.Scope == "" {
			break
		}
	}
	return ""
}

// childVars is what a sub-case starts with: the data of the case, and over it
// the columns of the row it is for.
func (r *run) childVars(t *Token) map[string]any {
	out := maps.Clone(r.vars(t))
	delete(out, r.elementVar(t))
	for _, k := range []string{"loopCounter", "caseNumber", "number"} {
		delete(out, k)
	}
	return out
}

// workInput is what one piece of work shows of its own: the row, if it is for one.
func (r *run) workInput(t *Token) map[string]any {
	in := copyVars(t.Locals)
	if _, _, row := r.rowOf(t); row != nil {
		if in == nil {
			in = map[string]any{}
		}
		for k, v := range row {
			in[k] = v
		}
	}
	return in
}

// RowField is the table a step repeats over; empty when it does not, or not
// over a table of the case.
func RowField(collection string) string {
	if k := unwrap(collection); identRe.MatchString(k) {
		return k
	}
	return ""
}

func (r *run) rowField(t *Token) string {
	key, _, _ := r.rowOf(t)
	return key
}

// RowsOf is the table one piece of work is for a row of: the step's own, or
// that of the group of steps around it.
func RowsOf(p *bpmn.Process, node string) string {
	for n := p.Nodes[node]; n != nil; n = p.Nodes[n.Parent] {
		if n.MultiInstance != nil {
			if k := RowField(n.MultiInstance.Collection); k != "" {
				return k
			}
		}
		if n.Parent == "" {
			break
		}
	}
	return ""
}
