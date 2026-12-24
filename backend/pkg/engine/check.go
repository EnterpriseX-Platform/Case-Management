package engine

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/builtin"
	"github.com/expr-lang/expr/parser"
)

// Unfinished stands in an expression where the builder has not said yet what a
// condition compares with (frontend/packages/core/src/cond.ts, OPEN).
const Unfinished = "__open"

// ErrUnfinished is told apart from an expression that cannot be read.
var ErrUnfinished = errors.New("the condition is not finished")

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
	if len(s) > exprText {
		return nil, fmt.Errorf("the expression is too long: at most %d letters", exprText)
	}
	tree, err := parser.Parse(s)
	if err != nil {
		return nil, shortErr(err)
	}
	n := &names{used: map[string]bool{}, let: map[string]bool{}}
	ast.Walk(&tree.Node, n)
	if n.used[Unfinished] {
		return nil, ErrUnfinished
	}
	if _, err := expr.Compile(s, append(compileOptions(map[string]any{}), speaks(s).fields...)...); err != nil {
		return nil, shortErr(err)
	}
	for k := range n.used {
		if !n.let[k] {
			uses = append(uses, k)
		}
	}
	return uses, nil
}

// spoken remembers how an expression uses its words.
var spoken sync.Map

type spokenAs struct {
	fields []expr.Option   // names of functions it uses as values
	calls  map[string]bool // names it calls
	loops  bool            // it goes through a list
}

// speaks lets a field have the name of a function of the language ("date",
// "count", "max"): with a bracket after it, it is the function, without one
// the field.
func speaks(src string) spokenAs {
	if v, ok := spoken.Load(src); ok {
		return v.(spokenAs)
	}
	var out spokenAs
	if tree, err := parser.Parse(src); err == nil {
		w := &words{funcs: map[string]bool{}, all: map[string]bool{}}
		ast.Walk(&tree.Node, w)
		out.calls, out.loops = w.funcs, w.loops
		for k := range w.all {
			if slices.Contains(builtin.Names, k) && !w.funcs[k] {
				out.fields = append(out.fields, expr.DisableBuiltin(k))
			}
		}
	}
	spoken.Store(src, out)
	return out
}

type words struct {
	funcs, all map[string]bool
	loops      bool
}

func (w *words) Visit(x *ast.Node) {
	switch y := (*x).(type) {
	case *ast.CallNode:
		if f, ok := y.Callee.(*ast.IdentifierNode); ok {
			w.funcs[f.Value] = true
		}
	case *ast.BuiltinNode:
		w.funcs[y.Name] = true
	case *ast.PredicateNode:
		w.loops = true
	case *ast.IdentifierNode:
		w.all[y.Value] = true
	}
}

// ReservedWord: a word of the language itself, which no field can be called.
func ReservedWord(k string) bool {
	return slices.Contains([]string{"and", "or", "not", "in", "let", "if", "else", "true", "false", "nil", "null", "matches", "contains", "startsWith", "endsWith"}, k)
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
		_, err := moment(val, time.UTC)
		return err
	}
	if kind == "timeCycle" {
		_, _, _, _, err := readCycle(val, time.UTC)
		return err
	}
	_, err := ParseSpan(val)
	return err
}

// TimerValue is what was written for a timer, without its kind.
func TimerValue(src string) string {
	if _, v, ok := strings.Cut(src, ":"); ok {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(src)
}
