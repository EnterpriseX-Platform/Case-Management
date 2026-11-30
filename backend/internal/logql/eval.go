package logql

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Fetch reads raw lines in [from, to] narrowed by exact label matches.
type Fetch func(ctx context.Context, f store.LogFilter) ([]*store.LogLine, error)

// MaxScan caps the lines read for one selector.
var MaxScan = 100000

type Row struct {
	At     time.Time         `json:"at"`
	Labels map[string]string `json:"labels"` // stream labels
	Fields map[string]string `json:"fields,omitempty"`
	Line   string            `json:"line"`
	value  float64
	hasV   bool
}

type Point struct {
	T int64   `json:"t"` // unix ms
	V float64 `json:"v"`
}

type Series struct {
	Labels map[string]string `json:"labels"`
	Points []Point           `json:"points"`
}

type Result struct {
	Kind      string    `json:"kind"` // logs | matrix
	Rows      []Row     `json:"rows,omitempty"`
	Series    []Series  `json:"series,omitempty"`
	Volume    []Series  `json:"volume,omitempty"`
	Scanned   int       `json:"scanned"`
	Matched   int       `json:"matched"`
	Truncated bool      `json:"truncated,omitempty"`
	Step      int64     `json:"stepMs"`
}

type Params struct {
	From, To time.Time
	Step     time.Duration // 0 = auto
	Limit    int           // log rows returned (default 1000)
	Asc      bool
	// Allow is applied to every raw line before the query (access rules).
	Allow func(l *store.LogLine) bool
}

// AutoStep picks a step giving about 120 points over the range.
func AutoStep(from, to time.Time) time.Duration {
	r := to.Sub(from)
	nice := []time.Duration{time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute,
		5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}
	want := r / 120
	for _, n := range nice {
		if n >= want {
			return n
		}
	}
	return nice[len(nice)-1]
}

// Run executes a query.
func Run(ctx context.Context, q *Query, fetch Fetch, p Params) (*Result, error) {
	if !p.To.After(p.From) {
		return nil, fmt.Errorf("the time range is empty")
	}
	if p.Step <= 0 {
		p.Step = AutoStep(p.From, p.To)
	}
	if p.Limit <= 0 {
		p.Limit = 1000
	}
	if q.Log != nil {
		rows, scanned, trunc, err := selectRows(ctx, q.Log, fetch, p, p.From, p.To)
		if err != nil {
			return nil, err
		}
		res := &Result{Kind: "logs", Scanned: scanned, Matched: len(rows), Truncated: trunc, Step: p.Step.Milliseconds()}
		res.Volume = volume(rows, p)
		if p.Asc {
			sort.SliceStable(rows, func(i, j int) bool { return rows[i].At.Before(rows[j].At) })
		}
		if len(rows) > p.Limit {
			rows = rows[:p.Limit]
		}
		res.Rows = rows
		return res, nil
	}
	ev := &evaluator{ctx: ctx, fetch: fetch, p: p}
	ss, err := ev.eval(q.Metric)
	if err != nil {
		return nil, err
	}
	sort.Slice(ss, func(i, j int) bool { return labelKey(ss[i].Labels) < labelKey(ss[j].Labels) })
	return &Result{Kind: "matrix", Series: ss, Scanned: ev.scanned, Step: p.Step.Milliseconds(), Truncated: ev.trunc}, nil
}

// selectRows reads and filters lines, newest first.
func selectRows(ctx context.Context, lq *LogQuery, fetch Fetch, p Params, from, to time.Time) ([]Row, int, bool, error) {
	eq := map[string]string{}
	for _, m := range lq.Matchers {
		if m.Op == "=" && m.Value != "" {
			eq[m.Name] = m.Value
		}
	}
	raw, err := fetch(ctx, store.LogFilter{From: from, To: to, Eq: eq, Limit: MaxScan})
	if err != nil {
		return nil, 0, false, err
	}
	out := make([]Row, 0, len(raw))
	for _, l := range raw {
		if p.Allow != nil && !p.Allow(l) {
			continue
		}
		if r, ok := apply(lq, l); ok {
			out = append(out, r)
		}
	}
	return out, len(raw), len(raw) >= MaxScan, nil
}

func matchLabel(op, have, want string, re *regexp.Regexp) bool {
	switch op {
	case "=", "==":
		return have == want
	case "!=":
		return have != want
	case "=~":
		return re.MatchString(have)
	case "!~":
		return !re.MatchString(have)
	}
	return false
}

// apply runs one line through the matchers and pipeline.
func apply(lq *LogQuery, l *store.LogLine) (Row, bool) {
	for _, m := range lq.Matchers {
		if !matchLabel(m.Op, l.Labels[m.Name], m.Value, m.re) {
			return Row{}, false
		}
	}
	r := Row{At: l.At, Labels: l.Labels, Line: l.Line}
	fields := map[string]string{}
	get := func(k string) string {
		if v, ok := fields[k]; ok {
			return v
		}
		return l.Labels[k]
	}
	set := func(k, v string) {
		if _, clash := l.Labels[k]; clash {
			if _, own := fields[k]; !own {
				k += "_extracted"
			}
		}
		fields[k] = v
	}
	for i := range lq.Stages {
		s := &lq.Stages[i]
		switch s.Kind {
		case "line":
			var hit bool
			switch s.Op {
			case "|=", "!=":
				hit = strings.Contains(r.Line, s.Value)
				for _, alt := range s.Names {
					hit = hit || strings.Contains(r.Line, alt)
				}
			default:
				hit = s.re.MatchString(r.Line)
			}
			if hit == (s.Op == "!=" || s.Op == "!~") {
				return Row{}, false
			}
		case "parser":
			switch s.Name {
			case "json", "unpack":
				var v any
				d := json.NewDecoder(strings.NewReader(r.Line))
				d.UseNumber()
				if d.Decode(&v) != nil {
					fields["__error__"] = "JSONParserErr"
					continue
				}
				flat := map[string]string{}
				flatten("", v, flat)
				if len(s.Names) == 0 {
					for k, val := range flat {
						set(k, val)
					}
				} else {
					for _, n := range s.Names {
						dst, path := n, n
						if i := strings.IndexByte(n, '='); i > 0 {
							dst, path = n[:i], n[i+1:]
						}
						set(dst, flat[jsonPathKey(path)])
					}
				}
				if s.Name == "unpack" {
					if m, ok := v.(map[string]any); ok {
						if line, ok := m["_entry"].(string); ok {
							r.Line = line
						}
					}
				}
			case "logfmt":
				for k, v := range logfmt(r.Line) {
					set(k, v)
				}
			case "regexp":
				m := s.re.FindStringSubmatch(r.Line)
				if m == nil {
					continue
				}
				for i, n := range s.re.SubexpNames() {
					if n != "" {
						set(n, m[i])
					}
				}
			case "pattern":
				out := map[string]string{}
				s.pat.match(r.Line, out)
				for k, v := range out {
					set(k, v)
				}
			}
		case "label":
			have, present := fields[s.Name]
			if !present {
				have = l.Labels[s.Name]
			}
			if s.isN && s.Op != "=~" && s.Op != "!~" {
				f, ok := parseNumber(have)
				if !ok {
					return Row{}, false
				}
				var keep bool
				switch s.Op {
				case ">":
					keep = f > s.num
				case ">=":
					keep = f >= s.num
				case "<":
					keep = f < s.num
				case "<=":
					keep = f <= s.num
				case "=", "==":
					keep = f == s.num
				case "!=":
					keep = f != s.num
				}
				if !keep {
					return Row{}, false
				}
				continue
			}
			if !matchLabel(s.Op, have, s.Value, s.re) {
				return Row{}, false
			}
		case "line_format":
			var b bytes.Buffer
			_ = s.tmpl.Execute(&b, merged(l.Labels, fields, r.Line))
			r.Line = b.String()
		case "label_format":
			for _, f := range s.fmts {
				if f.tmpl != nil {
					var b bytes.Buffer
					_ = f.tmpl.Execute(&b, merged(l.Labels, fields, r.Line))
					fields[f.dst] = b.String()
				} else {
					fields[f.dst] = get(f.src)
					delete(fields, f.src)
				}
			}
		case "drop":
			for _, n := range s.Names {
				delete(fields, n)
			}
		case "keep":
			keep := map[string]bool{}
			for _, n := range s.Names {
				keep[n] = true
			}
			for k := range fields {
				if !keep[k] {
					delete(fields, k)
				}
			}
		case "decolorize":
			r.Line = ansi.ReplaceAllString(r.Line, "")
		case "unwrap":
			raw := get(s.Name)
			f, ok := parseNumber(raw)
			if s.Op == "duration" || s.Op == "duration_seconds" {
				if d, err := time.ParseDuration(raw); err == nil {
					f, ok = d.Seconds(), true
				}
			}
			if !ok {
				return Row{}, false
			}
			r.value, r.hasV = f, true
		}
	}
	if len(fields) > 0 {
		r.Fields = fields
	}
	return r, true
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

func merged(labels, fields map[string]string, line string) map[string]string {
	m := make(map[string]string, len(labels)+len(fields)+1)
	for k, v := range labels {
		m[k] = v
	}
	for k, v := range fields {
		m[k] = v
	}
	m["__line__"] = line
	return m
}

func jsonPathKey(p string) string {
	p = strings.NewReplacer(`["`, "_", `"]`, "", ".", "_", "[", "_", "]", "").Replace(p)
	return strings.Trim(p, "_")
}

func flatten(prefix string, v any, out map[string]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			key := sanitize(k)
			if prefix != "" {
				key = prefix + "_" + key
			}
			flatten(key, x, out)
		}
	case []any:
		b, _ := json.Marshal(t)
		out[prefix] = string(b)
	case nil:
		out[prefix] = ""
	case string:
		out[prefix] = t
	case json.Number:
		out[prefix] = t.String()
	case bool:
		out[prefix] = strconv.FormatBool(t)
	default:
		out[prefix] = fmt.Sprint(t)
	}
}

func sanitize(k string) string {
	return strings.Map(func(r rune) rune {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '_'
	}, k)
}

func logfmt(s string) map[string]string {
	out := map[string]string{}
	i := 0
	for i < len(s) {
		for i < len(s) && s[i] == ' ' {
			i++
		}
		j := i
		for j < len(s) && s[j] != '=' && s[j] != ' ' {
			j++
		}
		key := s[i:j]
		if j >= len(s) || s[j] != '=' {
			if key != "" {
				out[sanitize(key)] = "true"
			}
			i = j + 1
			continue
		}
		j++
		var val string
		if j < len(s) && s[j] == '"' {
			k := j + 1
			var b strings.Builder
			for k < len(s) && s[k] != '"' {
				if s[k] == '\\' && k+1 < len(s) {
					k++
				}
				b.WriteByte(s[k])
				k++
			}
			val, i = b.String(), k+1
		} else {
			k := j
			for k < len(s) && s[k] != ' ' {
				k++
			}
			val, i = s[j:k], k
		}
		if key != "" {
			out[sanitize(key)] = val
		}
	}
	return out
}

// volume counts matched lines per step, split by the "level" label when present.
func volume(rows []Row, p Params) []Series {
	step := p.Step.Milliseconds()
	start := p.From.UnixMilli() / step * step
	buckets := map[string]map[int64]float64{}
	for _, r := range rows {
		lv := r.Labels["level"]
		if lv == "" {
			lv = r.Fields["level"]
		}
		if buckets[lv] == nil {
			buckets[lv] = map[int64]float64{}
		}
		t := r.At.UnixMilli() / step * step
		buckets[lv][t]++
	}
	var out []Series
	for lv, b := range buckets {
		s := Series{Labels: map[string]string{}}
		if lv != "" {
			s.Labels["level"] = lv
		}
		for t := start; t <= p.To.UnixMilli(); t += step {
			s.Points = append(s.Points, Point{T: t, V: b[t]})
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Labels["level"] < out[j].Labels["level"] })
	return out
}

// ---- metric evaluation

type evaluator struct {
	ctx     context.Context
	fetch   Fetch
	p       Params
	scanned int
	trunc   bool
}

func (e *evaluator) steps() []int64 {
	step := e.p.Step.Milliseconds()
	var out []int64
	for t := e.p.From.UnixMilli()/step*step + step; t <= e.p.To.UnixMilli()+step-1; t += step {
		out = append(out, t)
	}
	return out
}

func (e *evaluator) rangeDur(s string) (time.Duration, error) {
	switch s {
	case "$__auto", "$__interval", "$__rate_interval":
		return e.p.Step, nil
	case "$__range":
		return e.p.To.Sub(e.p.From), nil
	}
	if d, err := time.ParseDuration(s); err == nil && d > 0 {
		return d, nil
	}
	// days and weeks
	if strings.HasSuffix(s, "d") || strings.HasSuffix(s, "w") {
		n, err := strconv.Atoi(s[:len(s)-1])
		if err == nil && n > 0 {
			u := 24 * time.Hour
			if strings.HasSuffix(s, "w") {
				u *= 7
			}
			return time.Duration(n) * u, nil
		}
	}
	return 0, fmt.Errorf("bad range [%s]", s)
}

func (e *evaluator) eval(x *Expr) ([]Series, error) {
	switch x.Kind {
	case "number":
		var pts []Point
		for _, t := range e.steps() {
			pts = append(pts, Point{t, x.Value})
		}
		return []Series{{Labels: map[string]string{}, Points: pts}}, nil
	case "range":
		return e.evalRange(x)
	case "agg":
		in, err := e.eval(x.Inner)
		if err != nil {
			return nil, err
		}
		return aggregate(x, in), nil
	case "binary":
		l, err := e.eval(x.L)
		if err != nil {
			return nil, err
		}
		r, err := e.eval(x.R)
		if err != nil {
			return nil, err
		}
		return binary(x, l, r, x.L.Kind == "number", x.R.Kind == "number"), nil
	}
	return nil, fmt.Errorf("unknown expression")
}

func (e *evaluator) evalRange(x *Expr) ([]Series, error) {
	rng, err := e.rangeDur(x.Range)
	if err != nil {
		return nil, err
	}
	rows, scanned, trunc, err := selectRows(e.ctx, x.Log, e.fetch, e.p, e.p.From.Add(-rng), e.p.To)
	if err != nil {
		return nil, err
	}
	e.scanned += scanned
	e.trunc = e.trunc || trunc
	// group by stream labels + extracted fields (minus __error__ for unwraps)
	groups := map[string][]Row{}
	lbl := map[string]map[string]string{}
	for _, r := range rows {
		ls := map[string]string{}
		for k, v := range r.Labels {
			ls[k] = v
		}
		for k, v := range r.Fields {
			if k != "__error__" {
				ls[k] = v
			}
		}
		k := labelKey(ls)
		groups[k] = append(groups[k], r)
		lbl[k] = ls
	}
	steps := e.steps()
	rms := rng.Milliseconds()
	var out []Series
	if x.Fn == "absent_over_time" {
		ls := map[string]string{}
		for _, m := range x.Log.Matchers {
			if m.Op == "=" {
				ls[m.Name] = m.Value
			}
		}
		var pts []Point
		for _, t := range steps {
			n := 0
			for _, r := range rows {
				at := r.At.UnixMilli()
				if at > t-rms && at <= t {
					n++
					break
				}
			}
			if n == 0 {
				pts = append(pts, Point{t, 1})
			}
		}
		if len(pts) > 0 {
			out = append(out, Series{Labels: ls, Points: pts})
		}
		return out, nil
	}
	for k, rs := range groups {
		sort.Slice(rs, func(i, j int) bool { return rs[i].At.Before(rs[j].At) })
		var pts []Point
		lo, hi := 0, 0
		for _, t := range steps {
			for hi < len(rs) && rs[hi].At.UnixMilli() <= t {
				hi++
			}
			for lo < hi && rs[lo].At.UnixMilli() <= t-rms {
				lo++
			}
			win := rs[lo:hi]
			if len(win) == 0 {
				continue
			}
			pts = append(pts, Point{t, rangeValue(x, win, rng)})
		}
		if len(pts) > 0 {
			ls := lbl[k]
			if unwrapFns[x.Fn] {
				delete(ls, unwrapOf(x.Log))
			}
			out = append(out, Series{Labels: ls, Points: pts})
		}
	}
	return out, nil
}

func rangeValue(x *Expr, win []Row, rng time.Duration) float64 {
	n := float64(len(win))
	vals := func() []float64 {
		v := make([]float64, 0, len(win))
		for _, r := range win {
			v = append(v, r.value)
		}
		return v
	}
	switch x.Fn {
	case "count_over_time":
		return n
	case "rate":
		return n / rng.Seconds()
	case "bytes_over_time", "bytes_rate":
		b := 0
		for _, r := range win {
			b += len(r.Line)
		}
		if x.Fn == "bytes_rate" {
			return float64(b) / rng.Seconds()
		}
		return float64(b)
	case "sum_over_time":
		return sum(vals())
	case "rate_counter":
		return sum(vals()) / rng.Seconds()
	case "avg_over_time":
		return sum(vals()) / n
	case "min_over_time":
		v := vals()
		sort.Float64s(v)
		return v[0]
	case "max_over_time":
		v := vals()
		sort.Float64s(v)
		return v[len(v)-1]
	case "first_over_time":
		return win[0].value
	case "last_over_time":
		return win[len(win)-1].value
	case "stddev_over_time":
		return stddev(vals())
	case "quantile_over_time":
		return quantile(vals(), x.Param)
	}
	return n
}

func sum(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s
}

func stddev(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	m := sum(v) / float64(len(v))
	s := 0.0
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(v)))
}

func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	sort.Float64s(v)
	if q <= 0 {
		return v[0]
	}
	if q >= 1 {
		return v[len(v)-1]
	}
	pos := q * float64(len(v)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return v[lo] + (v[hi]-v[lo])*(pos-float64(lo))
}

func labelKey(m map[string]string) string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var b strings.Builder
	for _, k := range ks {
		b.WriteString(k)
		b.WriteByte('\x00')
		b.WriteString(m[k])
		b.WriteByte('\x01')
	}
	return b.String()
}

func groupLabels(x *Expr, ls map[string]string) map[string]string {
	out := map[string]string{}
	if x.Without {
		drop := map[string]bool{}
		for _, b := range x.By {
			drop[b] = true
		}
		for k, v := range ls {
			if !drop[k] {
				out[k] = v
			}
		}
		return out
	}
	for _, b := range x.By {
		if v, ok := ls[b]; ok {
			out[b] = v
		}
	}
	return out
}

func aggregate(x *Expr, in []Series) []Series {
	if x.Fn == "topk" || x.Fn == "bottomk" {
		return topk(x, in)
	}
	type acc struct {
		ls  map[string]string
		pts map[int64][]float64
	}
	groups := map[string]*acc{}
	for _, s := range in {
		gl := groupLabels(x, s.Labels)
		k := labelKey(gl)
		a := groups[k]
		if a == nil {
			a = &acc{ls: gl, pts: map[int64][]float64{}}
			groups[k] = a
		}
		for _, p := range s.Points {
			a.pts[p.T] = append(a.pts[p.T], p.V)
		}
	}
	var out []Series
	for _, a := range groups {
		ts := make([]int64, 0, len(a.pts))
		for t := range a.pts {
			ts = append(ts, t)
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
		s := Series{Labels: a.ls}
		for _, t := range ts {
			v := a.pts[t]
			var r float64
			switch x.Fn {
			case "sum":
				r = sum(v)
			case "avg":
				r = sum(v) / float64(len(v))
			case "count":
				r = float64(len(v))
			case "stddev":
				r = stddev(v)
			case "min":
				sort.Float64s(v)
				r = v[0]
			case "max":
				sort.Float64s(v)
				r = v[len(v)-1]
			}
			s.Points = append(s.Points, Point{t, r})
		}
		out = append(out, s)
	}
	return out
}

func topk(x *Expr, in []Series) []Series {
	k := int(x.Param)
	if k < 1 {
		k = 1
	}
	// per timestamp, within each group, keep the k largest (smallest) series
	keep := map[int]map[int64]float64{}
	byT := map[int64][]int{}
	for i, s := range in {
		for _, p := range s.Points {
			byT[p.T] = append(byT[p.T], i)
		}
	}
	val := func(i int, t int64) float64 {
		for _, p := range in[i].Points {
			if p.T == t {
				return p.V
			}
		}
		return math.NaN()
	}
	for t, idx := range byT {
		groups := map[string][]int{}
		for _, i := range idx {
			g := labelKey(groupLabels(x, in[i].Labels))
			if len(x.By) == 0 && !x.Without {
				g = ""
			}
			groups[g] = append(groups[g], i)
		}
		for _, ids := range groups {
			sort.Slice(ids, func(a, b int) bool {
				va, vb := val(ids[a], t), val(ids[b], t)
				if x.Fn == "bottomk" {
					return va < vb
				}
				return va > vb
			})
			if len(ids) > k {
				ids = ids[:k]
			}
			for _, i := range ids {
				if keep[i] == nil {
					keep[i] = map[int64]float64{}
				}
				keep[i][t] = val(i, t)
			}
		}
	}
	var out []Series
	for i, pts := range keep {
		s := Series{Labels: in[i].Labels}
		for _, p := range in[i].Points {
			if v, ok := pts[p.T]; ok {
				s.Points = append(s.Points, Point{p.T, v})
			}
		}
		out = append(out, s)
	}
	return out
}

func binop(op string, a, b float64, isBool bool) (float64, bool) {
	cmp := func(c bool) (float64, bool) {
		if isBool {
			if c {
				return 1, true
			}
			return 0, true
		}
		return a, c
	}
	switch op {
	case "+":
		return a + b, true
	case "-":
		return a - b, true
	case "*":
		return a * b, true
	case "/":
		if b == 0 {
			return math.NaN(), false
		}
		return a / b, true
	case "%":
		return math.Mod(a, b), true
	case "^":
		return math.Pow(a, b), true
	case "==":
		return cmp(a == b)
	case "!=":
		return cmp(a != b)
	case ">":
		return cmp(a > b)
	case ">=":
		return cmp(a >= b)
	case "<":
		return cmp(a < b)
	case "<=":
		return cmp(a <= b)
	}
	return 0, false
}

func binary(x *Expr, l, r []Series, lNum, rNum bool) []Series {
	if x.Op == "and" || x.Op == "or" || x.Op == "unless" {
		rk := map[string]bool{}
		for _, s := range r {
			rk[labelKey(s.Labels)] = true
		}
		var out []Series
		for _, s := range l {
			in := rk[labelKey(s.Labels)]
			if (x.Op == "and" && in) || (x.Op == "unless" && !in) || x.Op == "or" {
				out = append(out, s)
			}
		}
		if x.Op == "or" {
			lk := map[string]bool{}
			for _, s := range l {
				lk[labelKey(s.Labels)] = true
			}
			for _, s := range r {
				if !lk[labelKey(s.Labels)] {
					out = append(out, s)
				}
			}
		}
		return out
	}
	pair := func(a, b Series, keepLabels map[string]string) Series {
		bv := map[int64]float64{}
		for _, p := range b.Points {
			bv[p.T] = p.V
		}
		s := Series{Labels: keepLabels}
		for _, p := range a.Points {
			v, ok := bv[p.T]
			if !ok {
				continue
			}
			if res, keep := binop(x.Op, p.V, v, x.Bool); keep {
				s.Points = append(s.Points, Point{p.T, res})
			}
		}
		return s
	}
	var out []Series
	switch {
	case rNum && len(r) == 1:
		for _, s := range l {
			out = append(out, pair(s, r[0], s.Labels))
		}
	case lNum && len(l) == 1:
		for _, s := range r {
			o := pair(Series{Points: l[0].Points}, s, s.Labels)
			// keep filter semantics on the vector side for comparisons
			out = append(out, o)
		}
	default:
		rk := map[string]Series{}
		for _, s := range r {
			rk[labelKey(s.Labels)] = s
		}
		for _, s := range l {
			if m, ok := rk[labelKey(s.Labels)]; ok {
				out = append(out, pair(s, m, s.Labels))
			}
		}
	}
	res := out[:0]
	for _, s := range out {
		if len(s.Points) > 0 {
			res = append(res, s)
		}
	}
	return res
}
