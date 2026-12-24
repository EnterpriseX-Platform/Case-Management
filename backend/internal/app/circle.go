package app

import (
	"fmt"
	"slices"
	"strings"
)

// Two results that are worked out from each other have no value: what stands
// there is how often it was tried. Such a form is not saved.

// calcSpot is a calculated field or column, or a table with such columns.
type calcSpot struct {
	label string
	calc  string
	in    []map[string]*calcSpot // the names it can use, its own row last
	cols  map[string]*calcSpot   // of a table
	asks  []*calcSpot
}

// calcCircle are the labels of results that ask for each other in a circle, the
// first one again at the end; nil when there are none.
func calcCircle(fs []map[string]any) []string {
	var all []*calcSpot
	var read func(fs []map[string]any, above []map[string]*calcSpot) map[string]*calcSpot
	read = func(fs []map[string]any, above []map[string]*calcSpot) map[string]*calcSpot {
		here := map[string]*calcSpot{}
		in := append(slices.Clip(above), here)
		for _, fd := range fs {
			x := &calcSpot{label: firstNonEmpty(strOf(fd["label"]), strOf(fd["key"])), calc: strings.TrimSpace(strOf(fd["calc"])), in: in}
			here[strOf(fd["key"])] = x
			if fd["type"] == "table" && len(above) <= 3 {
				x.cols = read(subFields(fd, "columns"), in)
			}
			if x.calc != "" {
				all = append(all, x)
			}
		}
		return here
	}
	read(fs, nil)
	for _, x := range all {
		x.look()
	}
	done := map[*calcSpot]bool{}
	var way []*calcSpot
	var follow func(x *calcSpot) []string
	follow = func(x *calcSpot) []string {
		if i := slices.Index(way, x); i >= 0 {
			var out []string
			for _, y := range append(slices.Clip(way[i:]), x) {
				out = append(out, y.label)
			}
			return out
		}
		if done[x] {
			return nil
		}
		way = append(way, x)
		for _, y := range x.asks {
			if out := follow(y); out != nil {
				return out
			}
		}
		way = way[:len(way)-1]
		done[x] = true
		return nil
	}
	for _, x := range all {
		if out := follow(x); out != nil {
			return out
		}
	}
	return nil
}

// look finds the results a formula asks for. A name stands for what is nearest:
// a column of the same row before a field of the form. The columns of a table
// are named with a dot in front, and only those count.
func (x *calcSpot) look() {
	var tables []map[string]*calcSpot
	var columns []string
	for _, at := range wordsRe.FindAllStringIndex(x.calc, -1) {
		w := x.calc[at[0]:at[1]]
		before, after := strings.TrimSpace(x.calc[:at[0]]), strings.TrimSpace(x.calc[at[1]:])
		if name, dotted := strings.CutPrefix(w, "."); dotted {
			columns = append(columns, name)
			continue
		}
		if strings.HasPrefix(after, "(") || // a function
			strings.HasPrefix(after, ":") && (strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",")) { // {name: value}
			continue
		}
		for i := len(x.in) - 1; i >= 0; i-- {
			y := x.in[i][w]
			if y == nil {
				continue
			}
			if y.calc != "" {
				x.asks = append(x.asks, y)
			}
			if y.cols != nil {
				tables = append(tables, y.cols)
			}
			break
		}
	}
	for i := 0; i < len(tables); i++ { // it grows: a table may stand in a table
		for _, c := range columns {
			y := tables[i][c]
			if y == nil {
				continue
			}
			if y.calc != "" {
				x.asks = append(x.asks, y)
			}
			if y.cols != nil {
				tables = append(tables, y.cols)
			}
		}
	}
}

func checkCircle(fs []map[string]any) error {
	c := calcCircle(fs)
	switch {
	case c == nil:
		return nil
	case len(c) == 2:
		return invalid("the calculation of %q asks for its own result", c[0])
	}
	return invalid("these are worked out from each other, so none of them has a value: %s", arrows(c))
}

func arrows(labels []string) string {
	var out []string
	for _, l := range labels {
		out = append(out, fmt.Sprintf("%q", l))
	}
	return strings.Join(out, " → ")
}
