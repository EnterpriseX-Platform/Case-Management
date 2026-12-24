package app

// A calculated field is worked out when a form is sent. A case that has the
// answers but was not touched since the field was made, that was moved to a
// newer version or loaded in from outside, does not hold it: a dashboard
// would call it empty although everything it is made of is there. For
// dashboards it is worked out while they are read; the case stays as it is.
// Lists of cases read only the fields they show: from some of what a figure is
// made of it would come out wrong, so there it stays empty (Viewer.whole).

import (
	"context"
	"fmt"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// calcOf is a calculated field with the version that has it.
type calcOf struct {
	field   store.DataField
	version string
	formula engine.Formula
	names   []string // the words of the formula that can be fields
}

// calcAt is a calculated field of one case, calcIs what came out of it and
// whether the person sees all there is of it.
type (
	calcAt struct{ id, key string }
	calcIs struct {
		value any
		whole bool
	}
)

// numbersOf is what the versions of a case type say about the figures in its
// cases.
type numbersOf struct {
	calcs    map[string]*calcOf
	decimals map[string]int // by the path of a field: "lots.lines.price"
}

// numbers finds how the fields of a case are calculated and how exact they
// are: as its own version says it, or else the newest one that is or was in use.
func (v *Viewer) numbers(ctx context.Context, c *store.Case) *numbersOf {
	at := c.ProcessKey + "|" + c.VersionID
	out, ok := v.nums[at]
	if !ok {
		out = &numbersOf{calcs: map[string]*calcOf{}, decimals: map[string]int{}}
		vs, known := v.kinds[c.ProcessKey]
		if !known {
			vs, _ = v.s.S.ListVersions(ctx, c.ProcessKey) // newest first
			if v.kinds == nil {
				v.kinds = map[string][]*store.Version{}
			}
			v.kinds[c.ProcessKey] = vs
		}
		own := slices.IndexFunc(vs, func(x *store.Version) bool { return x.ID == c.VersionID })
		if own > 0 {
			vs = append([]*store.Version{vs[own]}, slices.Delete(slices.Clone(vs), own, own+1)...)
		}
		for _, x := range vs {
			if x.Model == nil || x.ID != c.VersionID && x.Status != store.Published && x.Status != store.Deprecated {
				continue
			}
			for _, f := range x.Model.Data {
				if f.Calc != "" && out.calcs[f.Key] == nil {
					names := slices.DeleteFunc(wordsRe.FindAllString(f.Calc, -1), func(k string) bool { return k == f.Key })
					out.calcs[f.Key] = &calcOf{field: f, version: x.ID, formula: engine.Formula{Src: f.Calc}, names: names}
				}
				eachDecimals(f, func(path string, n int) {
					if _, has := out.decimals[path]; !has {
						out.decimals[path] = n
					}
				})
			}
		}
		if v.nums == nil {
			v.nums = map[string]*numbersOf{}
		}
		v.nums[at] = out
	}
	return out
}

// decimals are those of a field or column; two where nothing is said.
func (v *Viewer) decimals(ctx context.Context, c *store.Case, path string) int {
	if n, ok := v.numbers(ctx, c).decimals[path]; ok {
		return n
	}
	return 2
}

// data is a value of the case data as the person may see it; a calculated one
// the case does not hold yet is worked out.
func (v *Viewer) data(ctx context.Context, c *store.Case, key string) any {
	if !v.whole {
		return v.Field(ctx, c, key)
	}
	x, _ := v.worked(ctx, c, key)
	return x
}

// worked also says whether the person sees all there is of it: from half the
// truth nothing is worked out, it would tell what is hidden or be wrong.
func (v *Viewer) worked(ctx context.Context, c *store.Case, key string) (any, bool) {
	if c.Instance == nil {
		return nil, true
	}
	if held, has := c.Instance.Vars[key]; has {
		x := v.Field(ctx, c, key)
		return x, held == nil || fmt.Sprint(x) == fmt.Sprint(held)
	}
	of := v.numbers(ctx, c).calcs[key]
	if of == nil {
		return nil, true
	}
	at := calcAt{c.ID, key}
	is, done := v.calcs[at]
	if !done {
		if v.calcs == nil {
			v.calcs = map[calcAt]calcIs{}
		}
		v.calcs[at] = calcIs{whole: true} // one that asks for itself in a circle finds nothing
		is = v.workOut(ctx, c, of)
		v.calcs[at] = is
	}
	return is.value, is.whole
}

func (v *Viewer) workOut(ctx context.Context, c *store.Case, of *calcOf) calcIs {
	vars, some := map[string]any{}, false
	for _, name := range of.names {
		x, whole := v.worked(ctx, c, name)
		if !whole {
			return calcIs{}
		}
		if x != nil {
			vars[name], some = x, true
		}
	}
	if !some { // a case with nothing in it yet has no result, not zero
		return calcIs{whole: true}
	}
	x, err := of.formula.Eval(vars)
	if err != nil || x == nil {
		return calcIs{whole: true}
	}
	if n, ok := number(x); ok { // a whole number is no other kind of figure than the ones that are held
		x = steady(n)
	}
	x = roundField(of.field, x)
	seen := v.show(v.in(ctx, c.App), v.of(ctx, of.version)[of.field.Key], x)
	return calcIs{seen, fmt.Sprint(seen) == fmt.Sprint(x)}
}
