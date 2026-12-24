package engine

import (
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

// What an expression asks for is found out once. A form can have a thousand
// questions and a condition looks at two of them: only those two are handed
// over when it is worked out.

type asked struct {
	names []string        // in the order of the alphabet
	all   bool            // everything there is, whatever it is called
	blank map[string]bool // asked as `name ?? ""`: is anything filled in?
}

var (
	askedBy sync.Map // expression -> asked
	askedOf atomic.Int64
)

func asks(src string) asked {
	if v, ok := askedBy.Load(src); ok {
		return v.(asked)
	}
	r := &reader{names: map[string]bool{}, blank: map[string]bool{}}
	tree, err := parser.Parse(src)
	if err == nil {
		ast.Walk(&tree.Node, r)
	}
	out := asked{names: slices.Sorted(maps.Keys(r.names)), all: err != nil || r.names["$env"], blank: r.blank}
	if askedOf.Add(1)%50000 == 0 { // an expression that is only tried out comes here too: they do not pile up for ever
		askedBy.Clear()
	}
	askedBy.Store(src, out)
	return out
}

type reader struct{ names, blank map[string]bool }

func (r *reader) Visit(x *ast.Node) {
	switch y := (*x).(type) {
	case *ast.IdentifierNode:
		r.names[y.Value] = true
	case *ast.BinaryNode:
		name, plain := y.Left.(*ast.IdentifierNode)
		text, fixed := y.Right.(*ast.StringNode)
		if y.Operator == "??" && plain && fixed && text.Value == "" {
			r.blank[name.Value] = true
		}
	}
}

// held is a value in layers of data: the last layer that has the name counts,
// also when it holds nothing under it.
func held(layers []map[string]any, name string) any {
	for i := len(layers) - 1; i >= 0; i-- {
		if v, ok := layers[i][name]; ok {
			return v
		}
	}
	return nil
}

// namesIn are all the names the layers have.
func namesIn(layers []map[string]any) []string {
	there := map[string]bool{}
	for _, l := range layers {
		for k := range l {
			there[k] = true
		}
	}
	return slices.Sorted(maps.Keys(there))
}

// emptyList: a question for files or several choices nobody answered any more.
func emptyList(v any) bool {
	l, ok := v.([]any)
	return ok && len(l) == 0
}
