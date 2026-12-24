package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Forms nobody would build, answered with things no page would send. What is
// kept has to be what a second, much simpler way of working it out gives: it
// counts in whole hundredths, and goes through the questions in an order in
// which each one only needs those before it. The form has them in any order.

type rndCond struct {
	of   int // the question it looks at
	op   string
	than int64
}

type rndField struct {
	key, kind string // money, text, table, calc
	show      []rndCond
	anyOf     bool
	written   bool // the condition is an expression, not picked
	lock      *rndCond
	required  bool
	least     *int64
	parts     []int   // calc: what it adds up
	times     []int64 // and how often
	deep      int
}

func (f rndField) amount() bool { return f.kind == "money" || f.kind == "calc" }

func hundredths(n int64) float64 { return float64(n) / 100 }

func randomForm(r *rand.Rand) []rndField {
	fs := make([]rndField, 3+r.Intn(38))
	for i := range fs {
		f := &fs[i]
		f.key = fmt.Sprintf("f%d", i)
		f.kind = []string{"money", "money", "money", "text", "calc", "calc", "table"}[r.Intn(7)]
		var amounts, adds []int // of those before it
		for j, x := range fs[:i] {
			if x.amount() {
				amounts = append(amounts, j)
			}
			if x.amount() && x.deep < 8 || x.kind == "table" {
				adds = append(adds, j)
			}
		}
		if f.kind == "calc" && len(adds) == 0 {
			f.kind = "money"
		}
		cond := func() rndCond {
			return rndCond{of: amounts[r.Intn(len(amounts))], op: []string{"gt", "lte", "gte", "lt", "filled", "empty"}[r.Intn(6)], than: int64(r.Intn(2500) - 500)}
		}
		if len(amounts) > 0 && r.Intn(2) == 0 {
			f.show, f.anyOf, f.written = []rndCond{cond()}, r.Intn(2) == 0, r.Intn(2) == 0
			if r.Intn(3) == 0 {
				f.show = append(f.show, cond())
			}
		}
		if f.kind == "calc" {
			for range 1 + r.Intn(2) {
				j := adds[r.Intn(len(adds))]
				f.parts, f.times = append(f.parts, j), append(f.times, int64(r.Intn(4)-1))
				f.deep = max(f.deep, fs[j].deep+1)
			}
		} else if len(amounts) > 0 && r.Intn(4) == 0 {
			c := cond()
			f.lock = &c
		}
		if f.lock == nil && f.kind != "calc" && f.kind != "table" {
			f.required = r.Intn(6) == 0
		}
		if f.amount() && r.Intn(6) == 0 {
			n := int64(r.Intn(600) - 600)
			f.least = &n
		}
	}
	return fs
}

// schema writes the form the way it is stored, its questions in any order.
func randomSchema(t *testing.T, r *rand.Rand, fs []rndField) *store.Form {
	t.Helper()
	rules := func(cs []rndCond, anyOf bool) map[string]any {
		var out []any
		for _, c := range cs {
			out = append(out, map[string]any{"field": fs[c.of].key, "op": c.op, "value": fmt.Sprint(hundredths(c.than))})
		}
		return map[string]any{"any": anyOf, "rules": out}
	}
	var out []any
	for _, i := range r.Perm(len(fs)) {
		f := fs[i]
		m := map[string]any{"key": f.key, "label": strings.ToUpper(f.key), "type": f.kind, "required": f.required}
		switch f.kind {
		case "money":
			m["decimals"] = 2
		case "text":
			m["maxLen"] = 3
		case "table":
			m["columns"] = []any{map[string]any{"key": "cost", "label": "Cost", "type": "money", "decimals": 2, "calc": "(qty ?? 0) * (price ?? 0)"},
				map[string]any{"key": "qty", "label": "Qty", "type": "number"}, map[string]any{"key": "price", "label": "Price", "type": "money", "decimals": 2}}
		case "calc":
			var adds []string
			for n, j := range f.parts {
				x := fmt.Sprintf("(%s ?? 0)", fs[j].key)
				if fs[j].kind == "table" {
					x = fmt.Sprintf("sum(%s ?? [], (.cost ?? 0))", fs[j].key)
				}
				adds = append(adds, fmt.Sprintf("%s * %d", x, f.times[n]))
			}
			m["type"], m["decimals"], m["calc"] = "money", 2, strings.Join(adds, " + ")
		}
		if f.least != nil {
			m["min"] = hundredths(*f.least)
		}
		if len(f.show) > 0 && f.written {
			var xs []string
			for _, c := range f.show {
				xs = append(xs, "("+condRule(map[string]any{"field": fs[c.of].key, "op": c.op, "value": fmt.Sprint(hundredths(c.than))})+")")
			}
			m["visibleIf"] = strings.Join(xs, map[bool]string{true: " || ", false: " && "}[f.anyOf])
		} else if len(f.show) > 0 {
			m["show"] = rules(f.show, f.anyOf)
		}
		if f.lock != nil {
			m["lock"] = rules([]rndCond{*f.lock}, false)
		}
		out = append(out, m)
	}
	b, err := json.Marshal(map[string]any{"fields": out})
	if err != nil {
		t.Fatal(err)
	}
	form := &store.Form{Key: "r", Name: "R"}
	if err := json.Unmarshal(b, &form.Schema); err != nil {
		t.Fatal(err)
	}
	if err := CheckFormSchema(form); err != nil {
		t.Fatalf("%v in %s", err, b)
	}
	return form
}

type rndRow struct{ qty, price int64 }

// rndValue is an answer in the second way of working it out.
type rndValue struct {
	there bool // false: nothing filled in
	n     int64
	text  string
	rows  []rndRow
}

func randomValue(r *rand.Rand, kind string) rndValue {
	v := rndValue{there: true}
	switch kind {
	case "text":
		v.text = strings.Repeat("x", 1+r.Intn(4))
	case "table":
		for range 1 + r.Intn(4) {
			v.rows = append(v.rows, rndRow{int64(r.Intn(5)), int64(r.Intn(3000) - 300)})
		}
	default:
		v.n = int64(r.Intn(2600) - 600)
	}
	return v
}

// sent is the value as a form sends it; the results in it are made up when lie is set.
func (v rndValue) sent(kind string, lie bool) any {
	switch {
	case !v.there:
		return nil
	case kind == "text":
		return v.text
	case kind != "table":
		return hundredths(v.n)
	}
	out := []any{}
	for _, x := range v.rows {
		cost := hundredths(x.qty * x.price)
		if lie {
			cost = 1e6
		}
		out = append(out, map[string]any{"qty": float64(x.qty), "price": hundredths(x.price), "cost": cost})
	}
	return out
}

func (c rndCond) holds(vs []rndValue) bool {
	v := vs[c.of]
	switch c.op {
	case "filled":
		return v.there
	case "empty":
		return !v.there
	}
	if !v.there {
		return false
	}
	return map[string]bool{"gt": v.n > c.than, "gte": v.n >= c.than, "lt": v.n < c.than, "lte": v.n <= c.than}[c.op]
}

// expect goes through the questions one after the other: each looks at those
// before it only, and those are known by then.
func expect(fs []rndField, sent map[int]rndValue, held []rndValue) (kept []rndValue, wrong []string) {
	kept = make([]rndValue, len(fs))
	for i, f := range fs {
		shows := len(f.show) == 0
		if !shows {
			n := 0
			for _, c := range f.show {
				if c.holds(kept) {
					n++
				}
			}
			shows = n == len(f.show) || f.anyOf && n > 0
		}
		v, given := sent[i]
		switch {
		case f.kind == "calc":
			v, given = rndValue{there: true}, true
			for n, j := range f.parts {
				x := kept[j].n
				for _, row := range kept[j].rows {
					x += row.qty * row.price
				}
				v.n += x * f.times[n]
			}
		case !shows || f.lock != nil && f.lock.holds(kept):
			kept[i] = held[i]
			continue
		case !given:
			v = held[i]
		}
		kept[i] = v
		bad := f.required && (!given || !v.there)
		if given && v.there && shows {
			stood := f.kind == "calc" && held[i].there && held[i].n == v.n // a result that was too small before is nobody's fault now
			bad = bad || f.least != nil && v.n < *f.least && !stood || len(v.text) > 3
		}
		if bad && shows {
			wrong = append(wrong, strings.ToUpper(f.key))
		}
	}
	return kept, wrong
}

func TestRandomFormsAgainstASecondWay(t *testing.T) {
	forms := 800
	if testing.Short() {
		forms = 200
	}
	ctx := WithLang(context.Background(), "en")
	s := New(store.NewMemory(), nil, []byte("x"))
	ann, refused, taken, hidden := Actor{ID: "ann"}, 0, 0, 0
	for seed := range forms {
		r := rand.New(rand.NewSource(int64(seed)))
		fs := randomForm(r)
		f := randomSchema(t, r, fs)
		held, sent := make([]rndValue, len(fs)), map[int]rndValue{}
		vars, data := map[string]any{}, map[string]any{"nobody_asked": 1.0}
		for i, x := range fs {
			if r.Intn(5) < 2 {
				held[i] = randomValue(r, x.kind)
				vars[x.key] = held[i].sent(x.kind, false) // for a result: an old one
			}
			switch n := r.Intn(10); {
			case n < 7:
				v := randomValue(r, x.kind)
				if sent[i] = v; x.kind == "calc" {
					v.n = 99999999
				}
				data[x.key] = v.sent(x.kind, true)
			case n == 7 && x.kind != "table":
				sent[i], data[x.key] = rndValue{}, nil // emptied
			}
		}
		want, wrong := expect(fs, sent, held)
		about := fmt.Sprintf("form %d: %s\nholds %s\nsent %s", seed, asJSON(f.Schema), asJSON(vars), asJSON(data))

		// as Service.taken does it for somebody who may see and answer everything
		shown, strip, err := s.answers(ctx, ann, f, f, data, vars)
		if err == nil {
			err = specKinds(f, data, shown, vars)
		}
		if err != nil {
			t.Fatalf("%v\n%s", err, about)
		}
		ComputeForm(f, data, vars)
		err = validateForm(f, data, vars, shown)
		strip()
		var said []string
		if err != nil {
			refused++
			for _, x := range strings.Split(strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "), "; ") {
				label, _, _ := strings.Cut(x, ":")
				said = append(said, label)
			}
		} else {
			taken++
		}
		slices.Sort(said)
		slices.Sort(wrong)
		if !slices.Equal(said, wrong) {
			t.Fatalf("refused %v, should be %v (%v)\n%s", said, wrong, err, about)
		}
		after := layer(vars, data)
		if _, there := after["nobody_asked"]; there {
			t.Fatalf("kept what no question asks\n%s", about)
		}
		for i, x := range fs {
			if got, exp := asJSON(after[x.key]), asJSON(want[i].sent(x.kind, false)); got != exp {
				t.Fatalf("%s is %s, should be %s\n%s", x.key, got, exp, about)
			}
			if _, given := sent[i]; given && x.kind != "calc" && !reflect.DeepEqual(want[i], sent[i]) {
				hidden++
			}
		}
	}
	// a test that never gets anywhere proves nothing
	if refused < forms/20 || taken < forms/20 || hidden < forms/4 {
		t.Errorf("%d refused, %d taken, %d answers put back: too few of a kind", refused, taken, hidden)
	}
}

// The examples the page is held to as well (frontend/test/judged.test.ts): what
// conditions see once only the questions that apply are answered.
func TestSharedFormRules(t *testing.T) {
	raw, err := os.ReadFile("testdata/formrules.json")
	if err != nil {
		t.Fatal(err)
	}
	var xs []struct {
		Name             string
		Fields, Pages    []any
		Data, Held, Want map[string]any
	}
	if err := json.Unmarshal(raw, &xs); err != nil {
		t.Fatal(err)
	}
	ctx, s := WithLang(context.Background(), "en"), New(store.NewMemory(), nil, []byte("x"))
	for _, x := range xs {
		f := &store.Form{Key: "f", Name: "F", Schema: map[string]any{"fields": x.Fields, "pages": x.Pages}}
		if err := CheckFormSchema(f); err != nil {
			t.Fatal(x.Name, err)
		}
		if _, _, err := s.answers(ctx, Actor{ID: "ann"}, f, f, x.Data, x.Held); err != nil {
			t.Fatal(x.Name, err)
		}
		got := map[string]any{}
		for k, v := range layer(x.Held, x.Data) {
			if v != nil {
				got[k] = v
			}
		}
		if asJSON(got) != asJSON(x.Want) {
			t.Errorf("%s: %s, want %s", x.Name, asJSON(got), asJSON(x.Want))
		}
	}
}
