package app

// Studio runtime: decision tables and REST connectors designed in the App
// Studio are executed by the job runner (no external rule engine needed).

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// EvalDecision evaluates a decision table against case data.
func EvalDecision(dt *store.DecisionTable, vars map[string]any) (map[string]any, []int, error) {
	out := map[string]any{}
	var hits []int
	for ri, row := range dt.Rows {
		match := true
		for ci, in := range dt.Inputs {
			cell := ""
			if ci < len(row.When) {
				cell = strings.TrimSpace(row.When[ci])
			}
			if cell == "" || cell == "-" || cell == "*" {
				continue
			}
			ok, err := engine.EvalBool(cellExpr(in.Key, cell), vars)
			if err != nil {
				return nil, nil, fmt.Errorf("row %d, %s: %w", ri+1, in.Label, err)
			}
			if !ok {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		hits = append(hits, ri)
		for ci, o := range dt.Outputs {
			if ci >= len(row.Then) || strings.TrimSpace(row.Then[ci]) == "" {
				continue
			}
			v, err := engine.EvalAny(row.Then[ci], vars)
			if err != nil {
				v = row.Then[ci] // plain text literal
			}
			if dt.Hit == "collect" {
				l, _ := out[o.Key].([]any)
				out[o.Key] = append(l, v)
			} else {
				out[o.Key] = v
			}
		}
		if dt.Hit != "collect" {
			break
		}
	}
	return out, hits, nil
}

var rangeCell = regexp.MustCompile(`^(-?[\d.]+)\s*\.\.\s*(-?[\d.]+)$`)

// cellExpr turns a table cell into a boolean expression over the input.
func cellExpr(input, cell string) string {
	if m := rangeCell.FindStringSubmatch(cell); m != nil {
		return fmt.Sprintf("(%s) >= %s && (%s) <= %s", input, m[1], input, m[2])
	}
	for _, op := range []string{">=", "<=", "!=", "==", ">", "<", "in ", "not in ", "matches ", "contains ", "startsWith "} {
		if strings.HasPrefix(cell, op) {
			return "(" + input + ") " + cell
		}
	}
	if cell == "true" || cell == "false" {
		return "(" + input + ") == " + cell
	}
	if _, err := strconv.ParseFloat(cell, 64); err == nil {
		return "(" + input + ") == " + cell
	}
	if strings.HasPrefix(cell, `"`) {
		return "(" + input + ") == " + cell
	}
	return "(" + input + ") == " + strconv.Quote(cell)
}

var tmpl = regexp.MustCompile(`\$\{([^}]+)\}`)

func (s *Service) expand(ctx context.Context, x string, vars map[string]any) string {
	return tmpl.ReplaceAllStringFunc(x, func(m string) string {
		k := strings.TrimSpace(m[2 : len(m)-1])
		if strings.HasPrefix(k, "secret:") {
			// secrets never live in the model: see secrets.go
			return s.secretFor(ctx, strings.TrimPrefix(k, "secret:"))
		}
		if v, err := engine.EvalAny(k, vars); err == nil && v != nil {
			return spelled(v)
		}
		return ""
	})
}

func jsonPath(v any, path string) (any, bool) {
	cur := v
	for _, p := range strings.Split(strings.TrimPrefix(path, "$."), ".") {
		if p == "" || p == "$" {
			continue
		}
		switch x := cur.(type) {
		case map[string]any:
			n, ok := x[p]
			if !ok {
				return nil, false
			}
			cur = n
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			cur = x[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// studioJob runs decision / connector steps designed in the studio.
// handled=false means the node is not a studio step (use the handlers).
func (s *Service) studioJob(ctx context.Context, versionID string, n *bpmn.Node, vars map[string]any) (out map[string]any, handled bool, err error) {
	if n.Ext["decision"] == "" && n.Ext["connector"] == "" {
		return nil, false, nil
	}
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil {
		return nil, true, err
	}
	if v.Model == nil {
		return nil, true, fmt.Errorf("step %s refers to a studio artefact but the version has no case model", n.ID)
	}
	if k := n.Ext["decision"]; k != "" {
		for i := range v.Model.Decisions {
			if v.Model.Decisions[i].Key == k {
				out, _, err := EvalDecision(&v.Model.Decisions[i], vars)
				return out, true, err
			}
		}
		return nil, true, fmt.Errorf("decision table %q not found", k)
	}
	k := n.Ext["connector"]
	for i := range v.Model.Connectors {
		if v.Model.Connectors[i].Key == k {
			r, err := s.CallConnector(ctx, &v.Model.Connectors[i], vars, IdempotencyKey(ctx))
			if err != nil {
				return nil, true, err
			}
			return fitCase(v.Model.Data, r.Output), true, nil
		}
	}
	return nil, true, fmt.Errorf("connector %q not found", k)
}

// TestDecision / TestConnector let designers try artefacts in the studio.
func (s *Service) TestDecision(ctx context.Context, by Actor, vid, key string, vars map[string]any) (map[string]any, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil || v.Model == nil {
		return nil, invalid("no case model")
	}
	for i := range v.Model.Decisions {
		if v.Model.Decisions[i].Key == key {
			out, hits, err := EvalDecision(&v.Model.Decisions[i], vars)
			if err != nil {
				return nil, invalid("%v", err)
			}
			rows := []int{}
			for _, h := range hits {
				rows = append(rows, h+1)
			}
			return map[string]any{"output": out, "rows": rows}, nil
		}
	}
	return nil, store.ErrNotFound
}

// A connector is tried as it stands on the screen; what is told of the call
// has no secrets in it. The version says how the case would keep the answer.
func (s *Service) TestConnector(ctx context.Context, by Actor, vid string, c *store.Connector, vars map[string]any) (*ConnectorResult, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	ctx, seen := withSecrets(ctx)
	r, err := s.CallConnector(ctx, c, vars, "studio-test")
	if err != nil {
		r.Error = err.Error()
	}
	if v, err := s.S.GetVersion(ctx, vid); vid != "" && err == nil && v.Model != nil {
		r.Output = fitCase(v.Model.Data, r.Output)
	}
	r.Request, r.Response, r.Output = seen.hidden(r.Request).(map[string]any), seen.hidden(r.Response), seen.hidden(r.Output).(map[string]any)
	r.Missing = seen.missing
	return r, nil
}

// hostAllowed checks a comma-separated allow list (exact host or ".suffix").
func hostAllowed(host, allow string) bool {
	for _, a := range strings.Split(allow, ",") {
		a = strings.TrimSpace(strings.ToLower(a))
		h := strings.ToLower(host)
		if a != "" && (h == a || (strings.HasPrefix(a, ".") && strings.HasSuffix(h, a))) {
			return true
		}
	}
	return false
}
