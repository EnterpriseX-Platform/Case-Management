package engine

import (
	"errors"
	"fmt"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/ast"
)

// An expression is worked out while the case is held in the database. The
// library counts the memory it takes and the parts it has, and not the time: a
// few filters inside each other over a long list ran for as long as they liked.
var (
	exprTime  = 5 * time.Second // for one expression, or for all lines of a script
	exprText  = 100_000         // letters
	exprParts = 1_000_000       // values inside what comes out of it
)

var errTooSlow = errors.New("it takes too long: the lists it goes through are too long, or lie too deep in each other")

// tick is asked before each time the inside of a filter, count and the like is
// worked out. Nobody can write it: a name cannot begin like this in a form.
const tick = "__tick"

type ticks struct{}

func (ticks) Visit(x *ast.Node) {
	if p, ok := (*x).(*ast.PredicateNode); ok {
		p.Node = &ast.SequenceNode{Nodes: []ast.Node{&ast.CallNode{Callee: &ast.IdentifierNode{Value: tick}}, p.Node}}
	}
}

// stopwatch is how long the expression that runs now may take.
type stopwatch struct {
	until time.Time
	n     int
}

func (w *stopwatch) options() []expr.Option {
	return []expr.Option{expr.Function(tick, func(...any) (any, error) {
		if w.n++; w.n%64 == 0 && time.Now().After(w.until) {
			return nil, errTooSlow
		}
		return true, nil
	}, new(func() bool)), expr.Patch(ticks{})}
}

// parts counts the values inside v, and stops when there are more than most: a
// list that holds one list many times, and that one another, is small here and
// has no end when it is written down.
func parts(v any, most int) int {
	n := 1
	switch x := v.(type) {
	case []any:
		for i := 0; i < len(x) && n <= most; i++ {
			n += parts(x[i], most-n)
		}
	case map[string]any:
		for _, e := range x {
			if n > most {
				break
			}
			n += parts(e, most-n)
		}
	}
	return n
}

func tooLarge(v any) error {
	if parts(v, exprParts) > exprParts {
		return fmt.Errorf("what comes out of it is too large to be kept")
	}
	return nil
}
