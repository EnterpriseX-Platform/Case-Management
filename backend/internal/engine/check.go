package engine

import (
	"fmt"
	"strings"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

type names struct{ used, let map[string]bool }

func (n *names) Visit(x *ast.Node) {
	switch y := (*x).(type) {
	case *ast.IdentifierNode:
		n.used[y.Value] = true
	case *ast.VariableDeclaratorNode:
		n.let[y.Name] = true
	}
}

// CheckExpr says whether an expression can be read at all, and which values
// it asks for.
func CheckExpr(src string) (uses []string, err error) {
	s := unwrap(src)
	if s == "" {
		return nil, fmt.Errorf("nothing is written")
	}
	tree, err := parser.Parse(s)
	if err != nil {
		return nil, shortErr(err)
	}
	if _, err := expr.Compile(s, expr.Env(map[string]any{}), expr.AllowUndefinedVariables()); err != nil {
		return nil, shortErr(err)
	}
	n := &names{used: map[string]bool{}, let: map[string]bool{}}
	ast.Walk(&tree.Node, n)
	for k := range n.used {
		if !n.let[k] {
			uses = append(uses, k)
		}
	}
	return uses, nil
}

// shortErr is the first line: the rest draws an arrow under the text.
func shortErr(err error) error {
	x, _, _ := strings.Cut(err.Error(), "\n")
	return fmt.Errorf("%s", x)
}

// CheckTimer says whether the time of a timer can be read. A time taken from
// the data of the case is only known when the case gets there.
func CheckTimer(src string) error {
	kind, val, ok := strings.Cut(src, ":")
	if !ok {
		kind, val = "timeDuration", src
	}
	if val = strings.TrimSpace(val); strings.HasPrefix(val, "${") {
		_, err := CheckExpr(val)
		return err
	}
	if kind == "timeDate" {
		_, err := time.Parse(time.RFC3339, val)
		return err
	}
	if i := strings.LastIndex(val, "/"); kind == "timeCycle" && i >= 0 {
		val = val[i+1:]
	}
	_, err := ParseDuration(val)
	return err
}

// TimerValue is what was written for a timer, without its kind.
func TimerValue(src string) string {
	if _, v, ok := strings.Cut(src, ":"); ok {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(src)
}
