package engine

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

// unwrap strips JUEL-style ${...} / #{...} wrappers used by most BPMN tools.
func unwrap(s string) string {
	s = strings.TrimSpace(s)
	if (strings.HasPrefix(s, "${") || strings.HasPrefix(s, "#{")) && strings.HasSuffix(s, "}") {
		s = s[2 : len(s)-1]
	}
	return strings.TrimSpace(s)
}

func evalAny(src string, vars map[string]any) (any, error) {
	return (&Formula{Src: src}).Eval(vars)
}

// Formula is an expression worked out many times over, for one case after the
// other. Reading it takes far longer than working it out, and depends on the
// kinds of the values only: it is read once for each set of kinds. Not for
// use by several at once.
type Formula struct {
	Src  string
	read map[string]readFormula
}

type readFormula struct {
	prog *vm.Program
	err  error
	run  *stopwatch // nil when nothing in it goes through a list
}

// Eval works the formula out with these values.
func (f *Formula) Eval(vars map[string]any) (any, error) { return f.EvalIn(vars) }

// EvalIn is Eval with values that lie over each other: a row over its form
// over the case. What a later one has counts.
func (f *Formula) EvalIn(layers ...map[string]any) (any, error) {
	return f.evalBy(time.Now().Add(exprTime), layers...)
}

// evalBy is EvalIn that must be done by a time.
func (f *Formula) evalBy(until time.Time, layers ...map[string]any) (any, error) {
	src := unwrap(f.Src)
	how, want, env := speaks(src), asks(src), map[string]any{}
	names := want.names
	if want.all {
		names = namesIn(layers)
	}
	var kinds strings.Builder
	for _, k := range names {
		v := held(layers, k)
		// an empty field is the same as one that was never filled in
		if v == nil || how.calls[k] || want.blank[k] && emptyList(v) {
			continue
		}
		env[k] = v
		fmt.Fprintf(&kinds, "%s %T,", k, v)
	}
	at := kinds.String()
	r, ok := f.read[at]
	if !ok {
		opts := append(compileOptions(env), how.fields...)
		if how.loops {
			r.run = &stopwatch{}
			opts = append(opts, r.run.options()...)
		}
		if r.prog, r.err = expr.Compile(src, opts...); r.err != nil {
			r.err = fmt.Errorf("expression %q: %w", src, r.err)
		}
		if f.read == nil {
			f.read = map[string]readFormula{}
		}
		f.read[at] = r
	}
	if r.err != nil {
		return nil, r.err
	}
	if r.run != nil {
		r.run.until, r.run.n = until, 0
	}
	v, err := expr.Run(r.prog, env)
	if errors.Is(err, errTooSlow) {
		return nil, fmt.Errorf("expression %q: %w", src, errTooSlow) // not where in it
	}
	if err == nil {
		if err := tooLarge(v); err != nil {
			return nil, fmt.Errorf("expression %q: %w", src, err)
		}
	}
	if n, ok := v.(float64); ok && (math.IsInf(n, 0) || math.IsNaN(n)) {
		return nil, err // divided by nothing: no number, and nothing that could be kept
	}
	return v, err
}

func evalBool(src string, vars map[string]any) (bool, error) {
	v, err := evalAny(src, vars)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("expression %q is %T, want bool", src, v)
	}
	return b, nil
}

// runScript executes "name = expression" lines (one per line or ';').
func runScript(src string, vars map[string]any) (map[string]any, error) {
	out := map[string]any{}
	env := map[string]any{}
	for k, v := range vars {
		env[k] = v
	}
	until := time.Now().Add(exprTime)
	for _, line := range strings.FieldsFunc(src, func(r rune) bool { return r == '\n' || r == ';' }) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		name, ex, ok := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if !ok || !identRe.MatchString(name) || strings.HasPrefix(ex, "=") {
			return nil, fmt.Errorf("script: want `name = expression`, got %q", line)
		}
		if time.Now().After(until) {
			return nil, fmt.Errorf("script: %w", errTooSlow)
		}
		v, err := (&Formula{Src: ex}).evalBy(until, env)
		if err != nil {
			return nil, err
		}
		env[name], out[name] = v, v
	}
	return out, nil
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// EvalAny evaluates an expression against case variables.
func EvalAny(src string, vars map[string]any) (any, error) { return evalAny(src, vars) }

// EvalBool evaluates a boolean expression against case variables.
func EvalBool(src string, vars map[string]any) (bool, error) { return evalBool(src, vars) }
