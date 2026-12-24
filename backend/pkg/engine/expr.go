package engine

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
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
}

// Eval works the formula out with these values.
func (f *Formula) Eval(vars map[string]any) (any, error) { return f.EvalIn(vars) }

// EvalIn is Eval with values that lie over each other: a row over its form
// over the case. What a later one has counts.
func (f *Formula) EvalIn(layers ...map[string]any) (any, error) {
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
		if r.prog, r.err = expr.Compile(src, append(compileOptions(env), how.fields...)...); r.err != nil {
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
	v, err := expr.Run(r.prog, env)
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
		v, err := evalAny(ex, env)
		if err != nil {
			return nil, err
		}
		env[name], out[name] = v, v
	}
	return out, nil
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var isoDur = regexp.MustCompile(`^P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)

// ParseDuration parses ISO-8601 durations such as P10D, PT4H, P1DT12H.
// Years and months are approximated as 365 and 30 days.
func ParseDuration(s string) (time.Duration, error) {
	m := isoDur.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(s)))
	if m == nil || s == "P" || s == "PT" {
		return 0, fmt.Errorf("invalid ISO-8601 duration %q", s)
	}
	n := func(i int) float64 { f, _ := strconv.ParseFloat(m[i], 64); return f }
	day := 24 * time.Hour
	d := time.Duration(n(1)*365)*day + time.Duration(n(2)*30)*day + time.Duration(n(3)*7)*day +
		time.Duration(n(4))*day + time.Duration(n(5))*time.Hour + time.Duration(n(6))*time.Minute +
		time.Duration(n(7)*float64(time.Second))
	return d, nil
}

// EvalAny evaluates an expression against case variables.
func EvalAny(src string, vars map[string]any) (any, error) { return evalAny(src, vars) }

// EvalBool evaluates a boolean expression against case variables.
func EvalBool(src string, vars map[string]any) (bool, error) { return evalBool(src, vars) }
