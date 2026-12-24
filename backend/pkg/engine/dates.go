package engine

import (
	"math"
	"strings"
	"time"

	"github.com/expr-lang/expr"
)

// Dates in expressions, kept as "2026-01-31". The page works them out with
// the same results (frontend/src/lib/expr.ts); testdata/expressions.json
// holds both to it. A date that is not filled in, or is none, gives nil.
//
//	daysBetween(from, to)    days from one date to the other
//	monthsBetween(from, to)  whole months between them
//	addDays(date, n)         the date n days later
var dateFuncs = []expr.Option{
	expr.Function("daysBetween", func(xs ...any) (any, error) {
		if a, b, ok := twoDays(xs); ok {
			return int((b.Unix() - a.Unix()) / 86400), nil
		}
		return nil, nil
	}, new(func(any, any) any)),
	expr.Function("monthsBetween", func(xs ...any) (any, error) {
		a, b, ok := twoDays(xs)
		if !ok {
			return nil, nil
		}
		if b.Before(a) {
			return -wholeMonths(b, a), nil
		}
		return wholeMonths(a, b), nil
	}, new(func(any, any) any)),
	expr.Function("addDays", func(xs ...any) (any, error) {
		a, ok := day(xs[0])
		n, isNum := floatOf(xs[1])
		if !ok || !isNum || math.IsNaN(n) || math.Abs(n) > 3_000_000 {
			return nil, nil
		}
		d := a.AddDate(0, 0, int(math.Trunc(n)))
		if d.Year() < 1 || d.Year() > 9999 {
			return nil, nil
		}
		return d.Format("2006-01-02"), nil
	}, new(func(any, any) any)),
}

func compileOptions(env map[string]any) []expr.Option {
	return append([]expr.Option{expr.Env(env), expr.AllowUndefinedVariables()}, dateFuncs...)
}

func day(v any) (time.Time, bool) {
	s, _ := v.(string)
	if len(s) > 10 && s[10] == 'T' {
		s = s[:10]
	}
	d, err := time.Parse("2006-01-02", s)
	return d, err == nil && d.Year() > 0
}

// moment is the date of a timer. A date without a time, as the data of a case
// keeps it, is that day as it begins where the office is.
func moment(v string, zone *time.Location) (time.Time, error) {
	v = strings.TrimSpace(v)
	t, err := time.Parse(time.RFC3339, v)
	if err == nil {
		return t, nil
	}
	for _, as := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", time.DateOnly} {
		if t, err := time.ParseInLocation(as, v, zone); err == nil {
			return t, nil
		}
	}
	return time.Time{}, err
}

func twoDays(xs []any) (a, b time.Time, ok bool) {
	a, ok = day(xs[0])
	if ok {
		b, ok = day(xs[1])
	}
	return
}

func wholeMonths(a, b time.Time) int {
	n := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if b.Day() < a.Day() {
		n--
	}
	return n
}

func floatOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}
