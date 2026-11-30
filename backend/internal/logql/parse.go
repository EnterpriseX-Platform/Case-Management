// Package logql parses and runs a LogQL-compatible query language over the
// event log: stream selectors, line filters, parsers (json, logfmt, regexp,
// pattern, unpack), label filters, formatting, and metric queries (range
// functions, aggregations and arithmetic).
package logql

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"time"
	"unicode"
)

// ---- AST

type Matcher struct {
	Name  string `json:"name"`
	Op    string `json:"op"` // = != =~ !~
	Value string `json:"value"`
	re    *regexp.Regexp
}

type Stage struct {
	Kind  string   `json:"kind"`            // line | parser | label | line_format | label_format | drop | keep | decolorize | unwrap
	Op    string   `json:"op,omitempty"`    // line: |= != |~ !~ ; label: = != =~ !~ > >= < <= ==
	Name  string   `json:"name,omitempty"`  // parser kind, label name, unwrap field
	Value string   `json:"value,omitempty"` // filter value, parser argument, template
	Names []string `json:"names,omitempty"` // drop / keep, label_format pairs "dst=src" or dst="tmpl"

	re   *regexp.Regexp
	num  float64
	isN  bool
	tmpl *template.Template
	pat  *pattern
	fmts []labelFmt
}

type labelFmt struct {
	dst, src string
	tmpl     *template.Template
}

type LogQuery struct {
	Matchers []Matcher `json:"matchers"`
	Stages   []Stage   `json:"stages"`
}

// Expr is a metric expression node.
type Expr struct {
	Kind    string    `json:"kind"`            // range | agg | binary | number
	Fn      string    `json:"fn,omitempty"`    // range function or aggregation operator
	Param   float64   `json:"param,omitempty"` // quantile / topk k
	HasP    bool      `json:"hasParam,omitempty"`
	Log     *LogQuery `json:"log,omitempty"`     // range
	Range   string    `json:"range,omitempty"`   // range: "5m" | "$__auto" | "$__interval" | "$__range"
	By      []string  `json:"by,omitempty"`      // agg
	Without bool      `json:"without,omitempty"` // agg
	Op      string    `json:"op,omitempty"`      // binary
	Bool    bool      `json:"bool,omitempty"`    // binary comparison returns 0/1
	L       *Expr     `json:"l,omitempty"`
	R       *Expr     `json:"r,omitempty"`
	Inner   *Expr     `json:"inner,omitempty"` // agg
	Value   float64   `json:"value,omitempty"` // number
}

// Query is a parsed query: either a log query or a metric expression.
type Query struct {
	Log    *LogQuery `json:"log,omitempty"`
	Metric *Expr     `json:"metric,omitempty"`
}

var RangeFns = map[string]bool{"count_over_time": true, "rate": true, "bytes_over_time": true, "bytes_rate": true,
	"sum_over_time": true, "avg_over_time": true, "min_over_time": true, "max_over_time": true, "stddev_over_time": true,
	"quantile_over_time": true, "first_over_time": true, "last_over_time": true, "absent_over_time": true, "rate_counter": true}
var unwrapFns = map[string]bool{"sum_over_time": true, "avg_over_time": true, "min_over_time": true, "max_over_time": true,
	"stddev_over_time": true, "quantile_over_time": true, "first_over_time": true, "last_over_time": true, "rate_counter": true}
var AggOps = map[string]bool{"sum": true, "avg": true, "min": true, "max": true, "count": true, "stddev": true, "topk": true, "bottomk": true}

// ---- lexer

type tok struct {
	k string // ident str num op dur eof
	v string
	p int
}

func lex(s string) ([]tok, error) {
	var ts []tok
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '#': // comment to end of line
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '"':
			j := i + 1
			var b strings.Builder
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' && j+1 < len(s) {
					j++
					switch s[j] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(s[j])
					}
				} else {
					b.WriteByte(s[j])
				}
				j++
			}
			if j >= len(s) {
				return nil, fmt.Errorf("unterminated string at %d", i)
			}
			ts = append(ts, tok{"str", b.String(), i})
			i = j + 1
		case c == '`':
			j := strings.IndexByte(s[i+1:], '`')
			if j < 0 {
				return nil, fmt.Errorf("unterminated string at %d", i)
			}
			ts = append(ts, tok{"str", s[i+1 : i+1+j], i})
			i += j + 2
		case c == '[':
			j := strings.IndexByte(s[i:], ']')
			if j < 0 {
				return nil, fmt.Errorf("missing ] at %d", i)
			}
			ts = append(ts, tok{"dur", strings.TrimSpace(s[i+1 : i+j]), i})
			i += j + 1
		case unicode.IsDigit(rune(c)) || (c == '.' && i+1 < len(s) && unicode.IsDigit(rune(s[i+1]))):
			j := i
			for j < len(s) && (unicode.IsDigit(rune(s[j])) || s[j] == '.' || unicode.IsLetter(rune(s[j]))) {
				j++
			}
			ts = append(ts, tok{"num", s[i:j], i})
			i = j
		case c == '_' || c == '$' || unicode.IsLetter(rune(c)):
			j := i
			for j < len(s) && (s[j] == '_' || s[j] == '$' || s[j] == '.' || unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j]))) {
				j++
			}
			ts = append(ts, tok{"ident", s[i:j], i})
			i = j
		default:
			two := ""
			if i+1 < len(s) {
				two = s[i : i+2]
			}
			switch two {
			case "!=", "=~", "!~", "|=", "|~", ">=", "<=", "==":
				ts = append(ts, tok{"op", two, i})
				i += 2
				continue
			}
			if strings.ContainsRune("{}(),=|<>+-*/%^", rune(c)) {
				ts = append(ts, tok{"op", string(c), i})
				i++
				continue
			}
			return nil, fmt.Errorf("unexpected %q at %d", c, i)
		}
	}
	return append(ts, tok{"eof", "", len(s)}), nil
}

// ---- parser

type parser struct {
	ts []tok
	i  int
}

func (p *parser) peek() tok { return p.ts[p.i] }
func (p *parser) next() tok {
	t := p.ts[p.i]
	if p.i < len(p.ts)-1 {
		p.i++
	}
	return t
}
func (p *parser) is(k, v string) bool {
	t := p.peek()
	return t.k == k && (v == "" || t.v == v)
}
func (p *parser) expect(k, v string) (tok, error) {
	t := p.next()
	if t.k != k || (v != "" && t.v != v) {
		want := v
		if want == "" {
			want = k
		}
		got := t.v
		if t.k == "eof" {
			got = "end of query"
		}
		return t, fmt.Errorf("expected %s at %d, got %q", want, t.p, got)
	}
	return t, nil
}

// Parse parses a query.
func Parse(s string) (*Query, error) {
	ts, err := lex(s)
	if err != nil {
		return nil, err
	}
	p := &parser{ts: ts}
	if p.is("op", "{") {
		lq, err := p.logQuery()
		if err != nil {
			return nil, err
		}
		if !p.is("eof", "") {
			return nil, fmt.Errorf("unexpected %q at %d", p.peek().v, p.peek().p)
		}
		return &Query{Log: lq}, nil
	}
	e, err := p.expr(0)
	if err != nil {
		return nil, err
	}
	if !p.is("eof", "") {
		return nil, fmt.Errorf("unexpected %q at %d", p.peek().v, p.peek().p)
	}
	return &Query{Metric: e}, nil
}

func (p *parser) logQuery() (*LogQuery, error) {
	if _, err := p.expect("op", "{"); err != nil {
		return nil, err
	}
	lq := &LogQuery{}
	for !p.is("op", "}") {
		name, err := p.expect("ident", "")
		if err != nil {
			return nil, err
		}
		op := p.next()
		if op.k != "op" || !(op.v == "=" || op.v == "!=" || op.v == "=~" || op.v == "!~") {
			return nil, fmt.Errorf("expected = != =~ or !~ after %s", name.v)
		}
		val, err := p.expect("str", "")
		if err != nil {
			return nil, err
		}
		m := Matcher{Name: name.v, Op: op.v, Value: val.v}
		if err := m.compile(); err != nil {
			return nil, err
		}
		lq.Matchers = append(lq.Matchers, m)
		if p.is("op", ",") {
			p.next()
		}
	}
	p.next()
	if len(lq.Matchers) == 0 {
		return nil, fmt.Errorf("a selector needs at least one label matcher")
	}
	for {
		t := p.peek()
		if t.k != "op" {
			break
		}
		switch t.v {
		case "|=", "!=", "|~", "!~":
			p.next()
			v, err := p.expect("str", "")
			if err != nil {
				return nil, err
			}
			st := Stage{Kind: "line", Op: t.v, Value: v.v}
			if err := st.compile(); err != nil {
				return nil, err
			}
			lq.Stages = append(lq.Stages, st)
			// "or" alternatives: |= "a" or "b"
			for p.is("ident", "or") {
				p.next()
				v, err := p.expect("str", "")
				if err != nil {
					return nil, err
				}
				last := &lq.Stages[len(lq.Stages)-1]
				last.Names = append(last.Names, v.v)
				if err := last.compile(); err != nil {
					return nil, err
				}
			}
		case "|":
			p.next()
			st, err := p.pipeStage()
			if err != nil {
				return nil, err
			}
			lq.Stages = append(lq.Stages, st...)
		default:
			return lq, nil
		}
	}
	return lq, nil
}

func (p *parser) pipeStage() ([]Stage, error) {
	t, err := p.expect("ident", "")
	if err != nil {
		return nil, err
	}
	switch t.v {
	case "json", "logfmt", "unpack":
		st := Stage{Kind: "parser", Name: t.v}
		// json a="x.y", b
		for p.is("ident", "") && t.v != "unpack" {
			n := p.next().v
			expr := n
			if p.is("op", "=") {
				p.next()
				v, err := p.expect("str", "")
				if err != nil {
					return nil, err
				}
				expr = n + "=" + v.v
			}
			st.Names = append(st.Names, expr)
			if p.is("op", ",") {
				p.next()
			}
		}
		return []Stage{st}, nil
	case "regexp", "pattern":
		v, err := p.expect("str", "")
		if err != nil {
			return nil, err
		}
		st := Stage{Kind: "parser", Name: t.v, Value: v.v}
		return []Stage{st}, st.compileP()
	case "line_format":
		v, err := p.expect("str", "")
		if err != nil {
			return nil, err
		}
		st := Stage{Kind: "line_format", Value: v.v}
		return []Stage{st}, st.compileP()
	case "label_format":
		st := Stage{Kind: "label_format"}
		for {
			dst, err := p.expect("ident", "")
			if err != nil {
				return nil, err
			}
			if _, err := p.expect("op", "="); err != nil {
				return nil, err
			}
			src := p.next()
			switch src.k {
			case "ident":
				st.Names = append(st.Names, dst.v+"="+src.v)
			case "str":
				st.Names = append(st.Names, dst.v+"="+strconv.Quote(src.v))
			default:
				return nil, fmt.Errorf("label_format needs a label or a template")
			}
			if !p.is("op", ",") {
				break
			}
			p.next()
		}
		return []Stage{st}, st.compileP()
	case "drop", "keep":
		st := Stage{Kind: t.v}
		for p.is("ident", "") {
			st.Names = append(st.Names, p.next().v)
			if !p.is("op", ",") {
				break
			}
			p.next()
		}
		return []Stage{st}, nil
	case "decolorize":
		return []Stage{{Kind: "decolorize"}}, nil
	case "unwrap":
		f, err := p.expect("ident", "")
		if err != nil {
			return nil, err
		}
		name := f.v
		// unwrap duration(x) / bytes(x)
		if (name == "duration" || name == "duration_seconds" || name == "bytes") && p.is("op", "(") {
			p.next()
			inner, err := p.expect("ident", "")
			if err != nil {
				return nil, err
			}
			if _, err := p.expect("op", ")"); err != nil {
				return nil, err
			}
			return []Stage{{Kind: "unwrap", Name: inner.v, Op: name}}, nil
		}
		return []Stage{{Kind: "unwrap", Name: name}}, nil
	}
	// label filter: name op value [and|, name op value]
	var out []Stage
	name := t.v
	for {
		op := p.next()
		if op.k != "op" || !strings.Contains(" = != =~ !~ > >= < <= == ", " "+op.v+" ") {
			return nil, fmt.Errorf("unknown stage %q", name)
		}
		v := p.next()
		if v.k != "str" && v.k != "num" && v.k != "ident" && v.k != "dur" {
			return nil, fmt.Errorf("expected a value after %s %s", name, op.v)
		}
		st := Stage{Kind: "label", Name: name, Op: op.v, Value: v.v}
		if v.k == "num" || v.k == "ident" || (v.k == "str" && strings.ContainsAny(op.v, "<>")) {
			// numbers, and durations / sizes like 5s 10MB, compare as numbers
			if f, ok := parseNumber(v.v); ok {
				st.num, st.isN = f, true
			}
		}
		if err := st.compile(); err != nil {
			return nil, err
		}
		out = append(out, st)
		if p.is("ident", "and") || p.is("op", ",") {
			p.next()
			n, err := p.expect("ident", "")
			if err != nil {
				return nil, err
			}
			name = n.v
			continue
		}
		return out, nil
	}
}

func parseNumber(s string) (float64, bool) {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, true
	}
	if d, err := time.ParseDuration(s); err == nil {
		return d.Seconds(), true
	}
	up := strings.ToUpper(s)
	for _, u := range []struct {
		s string
		m float64
	}{{"KB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"KIB", 1024}, {"MIB", 1 << 20}, {"GIB", 1 << 30}, {"B", 1}} {
		if strings.HasSuffix(up, u.s) {
			if f, err := strconv.ParseFloat(strings.TrimSuffix(up, u.s), 64); err == nil {
				return f * u.m, true
			}
		}
	}
	return 0, false
}

// expr parses arithmetic with precedence: or/unless < and < comparisons < + - < * / %.
var precedence = map[string]int{"or": 1, "unless": 1, "and": 2, "==": 3, "!=": 3, ">": 3, "<": 3, ">=": 3, "<=": 3, "+": 4, "-": 4, "*": 5, "/": 5, "%": 5, "^": 6}

func (p *parser) expr(min int) (*Expr, error) {
	l, err := p.primary()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		pr, ok := precedence[t.v]
		if !ok || (t.k != "op" && t.k != "ident") || pr < min {
			return l, nil
		}
		p.next()
		b := false
		if p.is("ident", "bool") {
			p.next()
			b = true
		}
		r, err := p.expr(pr + 1)
		if err != nil {
			return nil, err
		}
		l = &Expr{Kind: "binary", Op: t.v, Bool: b, L: l, R: r}
	}
}

func (p *parser) grouping() ([]string, bool, error) {
	without := p.peek().v == "without"
	p.next()
	if _, err := p.expect("op", "("); err != nil {
		return nil, false, err
	}
	var names []string
	for !p.is("op", ")") {
		n, err := p.expect("ident", "")
		if err != nil {
			return nil, false, err
		}
		names = append(names, n.v)
		if p.is("op", ",") {
			p.next()
		}
	}
	p.next()
	return names, without, nil
}

func (p *parser) primary() (*Expr, error) {
	t := p.peek()
	switch {
	case t.k == "num":
		p.next()
		f, _ := strconv.ParseFloat(t.v, 64)
		return &Expr{Kind: "number", Value: f}, nil
	case t.k == "op" && t.v == "-":
		p.next()
		e, err := p.primary()
		if err != nil {
			return nil, err
		}
		return &Expr{Kind: "binary", Op: "*", L: &Expr{Kind: "number", Value: -1}, R: e}, nil
	case t.k == "op" && t.v == "(":
		p.next()
		e, err := p.expr(0)
		if err != nil {
			return nil, err
		}
		_, err = p.expect("op", ")")
		return e, err
	case t.k == "op" && t.v == "{":
		return nil, fmt.Errorf("a log selector at %d needs a range function around it, e.g. count_over_time({...}[5m])", t.p)
	case t.k == "ident" && RangeFns[t.v]:
		p.next()
		e := &Expr{Kind: "range", Fn: t.v}
		if _, err := p.expect("op", "("); err != nil {
			return nil, err
		}
		if t.v == "quantile_over_time" {
			n, err := p.expect("num", "")
			if err != nil {
				return nil, err
			}
			e.Param, _ = strconv.ParseFloat(n.v, 64)
			e.HasP = true
			if _, err := p.expect("op", ","); err != nil {
				return nil, err
			}
		}
		lq, err := p.logQuery()
		if err != nil {
			return nil, err
		}
		e.Log = lq
		d, err := p.expect("dur", "")
		if err != nil {
			return nil, fmt.Errorf("%s needs a range such as [5m] or [$__auto]", t.v)
		}
		e.Range = d.v
		// stages may also follow the range: rate({..}[5m] | json) is not LogQL; ignore
		if _, err := p.expect("op", ")"); err != nil {
			return nil, err
		}
		if unwrapFns[t.v] && unwrapOf(lq) == "" {
			return nil, fmt.Errorf("%s needs | unwrap <field>", t.v)
		}
		if p.is("ident", "by") || p.is("ident", "without") {
			by, w, err := p.grouping()
			if err != nil {
				return nil, err
			}
			return &Expr{Kind: "agg", Fn: "sum", By: by, Without: w, Inner: e}, nil
		}
		return e, nil
	case t.k == "ident" && AggOps[t.v]:
		p.next()
		e := &Expr{Kind: "agg", Fn: t.v}
		if p.is("ident", "by") || p.is("ident", "without") {
			by, w, err := p.grouping()
			if err != nil {
				return nil, err
			}
			e.By, e.Without = by, w
		}
		if _, err := p.expect("op", "("); err != nil {
			return nil, err
		}
		if t.v == "topk" || t.v == "bottomk" {
			n, err := p.expect("num", "")
			if err != nil {
				return nil, err
			}
			e.Param, _ = strconv.ParseFloat(n.v, 64)
			e.HasP = true
			if _, err := p.expect("op", ","); err != nil {
				return nil, err
			}
		}
		in, err := p.expr(0)
		if err != nil {
			return nil, err
		}
		e.Inner = in
		if _, err := p.expect("op", ")"); err != nil {
			return nil, err
		}
		if p.is("ident", "by") || p.is("ident", "without") {
			by, w, err := p.grouping()
			if err != nil {
				return nil, err
			}
			e.By, e.Without = by, w
		}
		return e, nil
	}
	if t.k == "eof" {
		return nil, fmt.Errorf("the query is incomplete")
	}
	return nil, fmt.Errorf("unexpected %q at %d", t.v, t.p)
}

func unwrapOf(lq *LogQuery) string {
	for _, s := range lq.Stages {
		if s.Kind == "unwrap" {
			return s.Name
		}
	}
	return ""
}

// ---- compile helpers

func (m *Matcher) compile() error {
	if m.Op == "=~" || m.Op == "!~" {
		re, err := regexp.Compile("^(?:" + m.Value + ")$")
		if err != nil {
			return fmt.Errorf("bad regular expression for %s: %v", m.Name, err)
		}
		m.re = re
	}
	return nil
}

func (s *Stage) compile() error {
	switch {
	case s.Kind == "line" && (s.Op == "|~" || s.Op == "!~"):
		alts := append([]string{s.Value}, s.Names...)
		re, err := regexp.Compile(strings.Join(alts, "|"))
		if err != nil {
			return fmt.Errorf("bad regular expression: %v", err)
		}
		s.re = re
	case s.Kind == "label" && (s.Op == "=~" || s.Op == "!~"):
		re, err := regexp.Compile("^(?:" + s.Value + ")$")
		if err != nil {
			return fmt.Errorf("bad regular expression for %s: %v", s.Name, err)
		}
		s.re = re
	}
	return nil
}

func (s *Stage) compileP() error {
	switch s.Kind {
	case "parser":
		switch s.Name {
		case "regexp":
			re, err := regexp.Compile(s.Value)
			if err != nil {
				return fmt.Errorf("bad regexp parser: %v", err)
			}
			s.re = re
		case "pattern":
			pt, err := compilePattern(s.Value)
			if err != nil {
				return err
			}
			s.pat = pt
		}
	case "line_format":
		t, err := template.New("l").Option("missingkey=zero").Funcs(tmplFuncs).Parse(s.Value)
		if err != nil {
			return fmt.Errorf("bad line_format template: %v", err)
		}
		s.tmpl = t
	case "label_format":
		s.fmts = nil
		for _, pr := range s.Names {
			i := strings.IndexByte(pr, '=')
			dst, src := pr[:i], pr[i+1:]
			f := labelFmt{dst: dst}
			if strings.HasPrefix(src, "\"") {
				uq, _ := strconv.Unquote(src)
				t, err := template.New("f").Option("missingkey=zero").Funcs(tmplFuncs).Parse(uq)
				if err != nil {
					return fmt.Errorf("bad label_format template: %v", err)
				}
				f.tmpl = t
			} else {
				f.src = src
			}
			s.fmts = append(s.fmts, f)
		}
	}
	return nil
}

// Compile prepares an AST that came from JSON (the builder) for running.
func (q *LogQuery) Compile() error {
	for i := range q.Matchers {
		if err := q.Matchers[i].compile(); err != nil {
			return err
		}
	}
	for i := range q.Stages {
		if err := q.Stages[i].compile(); err != nil {
			return err
		}
		if err := q.Stages[i].compileP(); err != nil {
			return err
		}
		if q.Stages[i].Kind == "label" {
			if f, ok := parseNumber(q.Stages[i].Value); ok && strings.ContainsAny(q.Stages[i].Op, "<>") {
				q.Stages[i].num, q.Stages[i].isN = f, true
			}
		}
	}
	return nil
}

var tmplFuncs = template.FuncMap{
	"ToUpper": strings.ToUpper, "ToLower": strings.ToLower, "TrimSpace": strings.TrimSpace,
	"upper": strings.ToUpper, "lower": strings.ToLower, "trim": strings.TrimSpace,
	"replace": func(old, new, s string) string { return strings.ReplaceAll(s, old, new) },
	"trunc": func(n int, s string) string {
		r := []rune(s)
		if n >= 0 && len(r) > n {
			return string(r[:n])
		}
		return s
	},
	"default": func(d, s string) string {
		if s == "" {
			return d
		}
		return s
	},
	"contains": func(sub, s string) bool { return strings.Contains(s, sub) },
}

// ---- pattern parser: "<ip> - <_> [<ts>] <msg>"

type pattern struct{ parts []patPart }
type patPart struct {
	lit  string
	name string // capture ("" for literal, "_" to skip)
}

func compilePattern(s string) (*pattern, error) {
	pt := &pattern{}
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			pt.parts = append(pt.parts, patPart{lit: s})
			break
		}
		j := strings.IndexByte(s[i:], '>')
		if j < 0 {
			pt.parts = append(pt.parts, patPart{lit: s})
			break
		}
		if i > 0 {
			pt.parts = append(pt.parts, patPart{lit: s[:i]})
		}
		name := s[i+1 : i+j]
		if name == "" {
			return nil, fmt.Errorf("pattern has an empty capture")
		}
		if n := len(pt.parts); n > 0 && pt.parts[n-1].name != "" {
			return nil, fmt.Errorf("pattern captures need text between them")
		}
		pt.parts = append(pt.parts, patPart{name: name})
		s = s[i+j+1:]
	}
	return pt, nil
}

func (pt *pattern) match(line string, out map[string]string) {
	pos := 0
	for k, part := range pt.parts {
		if part.name == "" {
			i := strings.Index(line[pos:], part.lit)
			if i < 0 {
				return
			}
			pos += i + len(part.lit)
			continue
		}
		end := len(line)
		if k+1 < len(pt.parts) {
			i := strings.Index(line[pos:], pt.parts[k+1].lit)
			if i < 0 {
				return
			}
			end = pos + i
		}
		if part.name != "_" {
			out[part.name] = line[pos:end]
		}
		pos = end
	}
}
