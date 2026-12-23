package report

// The kinds of charts beside bars and lines. Every value a drawing cannot
// say by its length stands in it as text, and a table follows each chart.

import (
	"math"
	"sort"

	"github.com/signintech/gopdf"
)

// Num is a figure as it is shown: Text on paper, Value with Format in Excel.
type Num struct {
	Value  float64
	Text   string
	Format string // Excel number format
	Color  string // red | amber | green | blue
	Word   bool   // Text stands in place of the value
}

// limit colours: a pale ground that keeps the letters readable in print
var limitFill = map[string][3]uint8{"red": {250, 210, 210}, "amber": {253, 236, 190}, "green": {208, 240, 215}, "blue": {212, 226, 252}}
var limitLine = map[string][3]uint8{"red": {200, 30, 40}, "amber": {190, 130, 0}, "green": {20, 120, 60}, "blue": {30, 90, 210}}

func (c Chart) say(v float64) string {
	if math.IsNaN(v) {
		return "—"
	}
	if c.Say != nil {
		return c.Say(v)
	}
	return Cell(v)
}

func val(s Series, i int) float64 {
	if i >= len(s.Values) || math.IsNaN(s.Values[i]) {
		return 0
	}
	return s.Values[i]
}

func (d *Doc) fill(c [3]uint8)   { d.pdf.SetFillColor(c[0], c[1], c[2]) }
func (d *Doc) stroke(c [3]uint8) { d.pdf.SetStrokeColor(c[0], c[1], c[2]) }
func color(i int) [3]uint8       { return palette[i%len(palette)] }

// pale mixes a colour with white: share 0 is white, 1 the colour itself.
func pale(c [3]uint8, share float64) [3]uint8 {
	share = math.Max(0, math.Min(1, share))
	mix := func(x uint8) uint8 { return uint8(255 - (255-float64(x))*share) }
	return [3]uint8{mix(c[0]), mix(c[1]), mix(c[2])}
}

func (d *Doc) poly(ps []gopdf.Point) {
	if len(ps) > 2 {
		d.pdf.Polygon(ps, "F")
	}
}

// legend writes names with their colours in rows from x on.
func (d *Doc) legend(x0 float64, names []string, colors func(i int) [3]uint8) {
	d.font(fontBody, 7.5)
	x := x0
	for i, n := range names {
		n = d.fit(n, 200)
		w := 14 + d.measure(n) + 12
		if x+w > d.w-d.margin && x > x0 {
			x = x0
			d.y += 12
			d.ensure(20)
		}
		d.fill(colors(i))
		d.pdf.RectFromUpperLeftWithStyle(x, d.y+3, 9, 7, "F")
		d.textAt(x+13, d.y, n)
		x += w
	}
	d.y += 18
}

// drawKind draws the kinds that have no axis; false: it is not one of them.
func (d *Doc) drawKind(c Chart) bool {
	switch c.Kind {
	case "donut":
		d.donut(c)
	case "gauge":
		d.gauge(c)
	case "heat":
		d.heat(c)
	case "treemap":
		d.treemap(c)
	case "radar":
		d.radar(c)
	case "flow":
		d.flow(c)
	default:
		return false
	}
	return true
}

func arc(cx, cy, r, a0, a1 float64) []gopdf.Point {
	n := int(math.Ceil(math.Abs(a1-a0)/0.05)) + 1
	out := make([]gopdf.Point, 0, n+1)
	for i := 0; i <= n; i++ {
		a := a0 + (a1-a0)*float64(i)/float64(n)
		out = append(out, gopdf.Point{X: cx + r*math.Cos(a), Y: cy + r*math.Sin(a)})
	}
	return out
}

// ring fills a piece of a ring.
func (d *Doc) ring(cx, cy, r, in, a0, a1 float64) {
	ps := arc(cx, cy, r, a0, a1)
	d.poly(append(ps, arc(cx, cy, in, a1, a0)...))
}

func (d *Doc) donut(c Chart) {
	total := 0.0
	for i := range c.Labels {
		total += math.Max(0, val(c.Series[0], i))
	}
	if total <= 0 {
		d.Text(c.none())
		return
	}
	const r = 70.0
	d.ensure(2*r + 20)
	cx, cy, a, top := d.margin+r+10, d.y+r+6, -math.Pi/2, d.y
	names := make([]string, len(c.Labels))
	for i, l := range c.Labels {
		v := math.Max(0, val(c.Series[0], i))
		b := a + v/total*2*math.Pi
		if v > 0 {
			d.fill(color(i))
			d.ring(cx, cy, r, r*0.6, a, b)
			d.pdf.SetStrokeColor(255, 255, 255)
			d.pdf.SetLineWidth(1)
			d.pdf.Line(cx+r*0.6*math.Cos(a), cy+r*0.6*math.Sin(a), cx+r*math.Cos(a), cy+r*math.Sin(a))
		}
		a = b
		names[i] = l + "  " + c.say(v) + "  (" + Cell(math.Round(v/total*1000)/10) + "%)"
	}
	d.font(fontBold, 11)
	t := d.fit(c.say(total), r*1.15)
	d.textAt(cx-d.measure(t)/2, cy-6, t)
	d.font(fontBody, 8.5)
	for i, n := range names { // beside the ring, one under the other
		y := top + 8 + float64(i%9)*15
		x := cx + r + 24 + float64(i/9)*250
		d.fill(color(i))
		d.pdf.RectFromUpperLeftWithStyle(x, y+2, 9, 7, "F")
		d.textAt(x+14, y, d.fit(n, 225))
	}
	d.y = top + 2*r + 20
}

func (d *Doc) gauge(c Chart) {
	const r = 62.0
	d.ensure(r + 50)
	x, top := d.margin, d.y
	for si, s := range c.Series {
		if x+2*r+10 > d.w-d.margin {
			x, top = d.margin, top+r+46
			d.y = top
			d.ensure(r + 50)
			top = d.y
		}
		v, max := val(s, 0), s.Goal
		if max <= 0 {
			max = 100
			for max < v {
				max *= 10
			}
		}
		cx, cy := x+r+4, top+r+4
		d.pdf.SetFillColor(228, 231, 235)
		d.ring(cx, cy, r, r*0.72, math.Pi, 2*math.Pi)
		if share := math.Max(0, math.Min(1, v/max)); share > 0 {
			d.fill(color(si))
			if l, ok := limitLine[s.Color]; ok {
				d.fill(l)
			}
			d.ring(cx, cy, r, r*0.72, math.Pi, math.Pi*(1+share))
		}
		d.font(fontBold, 11)
		t := d.fit(c.say2(s, v), r*1.35)
		d.textAt(cx-d.measure(t)/2, cy-13, t)
		d.font(fontBody, 8)
		n := s.Name
		if s.Goal > 0 {
			n += " / " + c.say2(s, s.Goal)
		}
		n = d.fit(n, 2*r)
		d.textAt(cx-d.measure(n)/2, cy+6, n)
		x += 2*r + 24
	}
	d.y = top + r + 34
}

func (c Chart) say2(s Series, v float64) string {
	if s.Say != nil {
		return s.Say(v)
	}
	return c.say(v)
}

func (c Chart) none() string {
	if c.Empty != "" {
		return c.Empty
	}
	return "No data"
}

// heat: a table whose cells are darker the larger their value.
func (d *Doc) heat(c Chart) {
	max := 0.0
	for _, s := range c.Series {
		for i := range c.Labels {
			max = math.Max(max, val(s, i))
		}
	}
	const left, h = 130.0, 16.0
	w := math.Min(90, (d.width()-left)/float64(len(c.Series)))
	head := func() {
		d.font(fontBold, 7.5)
		for j, s := range c.Series {
			d.textAt(d.margin+left+float64(j)*w+2, d.y+2, d.fit(s.Name, w-4))
		}
		d.y += h
	}
	d.ensure(4 * h)
	head()
	for i, l := range c.Labels {
		if d.y+h > d.h-d.margin {
			d.newPage()
			head()
		}
		d.font(fontBody, 8)
		d.textAt(d.margin, d.y+2, d.fit(l, left-6))
		for j, s := range c.Series {
			v := val(s, i)
			if max > 0 {
				d.fill(pale(palette[0], v/max*0.55)) // never so dark that the figure in it cannot be read
				d.pdf.RectFromUpperLeftWithStyle(d.margin+left+float64(j)*w, d.y, w-1, h-1, "F")
			}
			t := d.fit(c.say(v), w-4)
			d.textAt(d.margin+left+float64(j+1)*w-4-d.measure(t), d.y+2, t)
		}
		d.y += h
	}
	d.y += 8
}

// Tile is one rectangle of a treemap.
type Tile struct {
	I          int
	X, Y, W, H float64
}

// Tiles lays values out as rectangles of matching area, close to squares.
func Tiles(vals []float64, w, h float64) []Tile {
	type item struct {
		i int
		v float64
	}
	var in []item
	total := 0.0
	for i, v := range vals {
		if v > 0 {
			in = append(in, item{i, v})
			total += v
		}
	}
	sort.SliceStable(in, func(a, b int) bool { return in[a].v > in[b].v })
	var out []Tile
	x, y := 0.0, 0.0
	for len(in) > 0 && w > 0 && h > 0 {
		side, scale := math.Min(w, h), w*h/total
		sum, best, n := 0.0, math.Inf(1), 0
		for k := range in { // take as many as make the strip squarer
			s := sum + in[k].v
			thick := s * scale / side
			worst := 0.0
			for _, it := range in[:k+1] {
				long := it.v * scale / thick
				worst = math.Max(worst, math.Max(long/thick, thick/long))
			}
			if worst > best {
				break
			}
			sum, best, n = s, worst, k+1
		}
		thick, at := sum*scale/side, 0.0
		for _, it := range in[:n] {
			long := it.v * scale / thick
			if w >= h {
				out = append(out, Tile{it.i, x, y + at, thick, long})
			} else {
				out = append(out, Tile{it.i, x + at, y, long, thick})
			}
			at += long
		}
		if w >= h {
			x, w = x+thick, w-thick
		} else {
			y, h = y+thick, h-thick
		}
		total -= sum
		in = in[n:]
	}
	return out
}

func (d *Doc) treemap(c Chart) {
	const h = 190.0
	d.ensure(h + 10)
	sums := make([]float64, len(c.Labels))
	for i := range c.Labels {
		for _, s := range c.Series {
			sums[i] += math.Max(0, val(s, i))
		}
	}
	for _, t := range Tiles(sums, d.width(), h) {
		d.fill(pale(color(t.I), 0.28))
		d.pdf.RectFromUpperLeftWithStyle(d.margin+t.X, d.y+t.Y, t.W-1.5, t.H-1.5, "F")
		if t.W > 34 && t.H > 13 {
			d.font(fontBold, 8)
			d.textAt(d.margin+t.X+3, d.y+t.Y+2, d.fit(c.Labels[t.I], t.W-8))
		}
		if t.W > 34 && t.H > 26 {
			d.font(fontBody, 8)
			d.textAt(d.margin+t.X+3, d.y+t.Y+13, d.fit(c.say(sums[t.I]), t.W-8))
		}
	}
	d.y += h + 10
}

func (d *Doc) radar(c Chart) {
	const r = 80.0
	d.ensure(2*r + 50)
	n := len(c.Labels)
	cx, cy, top := d.margin+d.width()/2, d.y+r+16, 0.0
	for _, s := range c.Series {
		for i := range c.Labels {
			top = math.Max(top, val(s, i))
		}
	}
	if top <= 0 {
		top = 1
	}
	at := func(i int, v float64) (float64, float64) {
		a := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
		return cx + r*v/top*math.Cos(a), cy + r*v/top*math.Sin(a)
	}
	round := func(v func(i int) float64) {
		for i := 0; i < n; i++ {
			x0, y0 := at(i, v(i))
			x1, y1 := at((i+1)%n, v((i+1)%n))
			d.pdf.Line(x0, y0, x1, y1)
		}
	}
	d.pdf.SetStrokeColor(222, 226, 230)
	d.pdf.SetLineWidth(0.4)
	for _, share := range []float64{0.25, 0.5, 0.75, 1} {
		round(func(int) float64 { return top * share })
	}
	d.font(fontBody, 7.5)
	for i, l := range c.Labels {
		x, y := at(i, top)
		d.pdf.Line(cx, cy, x, y)
		l = d.fit(l, 150)
		x, y = at(i, top*1.08)
		if x < cx-5 {
			x -= d.measure(l)
		} else if x < cx+5 {
			x -= d.measure(l) / 2
		}
		d.textAt(x, y-5, l)
	}
	d.pdf.SetLineWidth(1.4)
	for si, s := range c.Series {
		d.stroke(color(si))
		round(func(i int) float64 { return val(s, i) })
	}
	d.y = cy + r + 16
	names := make([]string, len(c.Series))
	for i, s := range c.Series {
		names[i] = s.Name
	}
	d.legend(d.margin, names, color)
}

// flow: from the groups on the left to those on the right, as wide as the value.
func (d *Doc) flow(c Chart) {
	const h, box, gap = 190.0, 10.0, 6.0
	d.ensure(h + 20)
	left, right, total := make([]float64, len(c.Labels)), make([]float64, len(c.Series)), 0.0
	for j, s := range c.Series {
		for i := range c.Labels {
			v := math.Max(0, val(s, i))
			left[i] += v
			right[j] += v
			total += v
		}
	}
	if total <= 0 {
		d.Text(c.none())
		return
	}
	const names = 170.0
	x0, x1 := d.margin+names, d.w-d.margin-names
	most := math.Max(float64(len(left)), float64(len(right)))
	k := math.Max(1, h-gap*(most-1)) / total
	place := func(vs []float64) []float64 {
		out, y := make([]float64, len(vs)), d.y
		for i, v := range vs {
			out[i] = y
			if v > 0 {
				y += v*k + gap
			}
		}
		return out
	}
	ly, ry := place(left), place(right)
	lo, ro := append([]float64{}, ly...), append([]float64{}, ry...)
	for i := range c.Labels {
		for j, s := range c.Series {
			v := math.Max(0, val(s, i)) * k
			if v <= 0 {
				continue
			}
			d.fill(pale(color(i), 0.35))
			var up, down []gopdf.Point
			for n := 0; n <= 20; n++ {
				t := float64(n) / 20
				e := t * t * (3 - 2*t)
				x, y := x0+box+(x1-box-x0-box)*t, lo[i]+(ro[j]-lo[i])*e
				up = append(up, gopdf.Point{X: x, Y: y})
				down = append([]gopdf.Point{{X: x, Y: y + math.Max(v, 0.4)}}, down...)
			}
			d.poly(append(up, down...))
			lo[i] += v
			ro[j] += v
		}
	}
	d.font(fontBody, 8)
	for i, v := range left {
		if v > 0 {
			d.fill(color(i))
			d.pdf.RectFromUpperLeftWithStyle(x0, ly[i], box, math.Max(0.5, v*k), "F")
			t := d.fit(c.Labels[i]+"  "+c.say(v), names-8)
			d.textAt(x0-6-d.measure(t), ly[i]+v*k/2-5, t)
		}
	}
	for j, v := range right {
		if v > 0 {
			d.pdf.SetFillColor(90, 98, 110)
			d.pdf.RectFromUpperLeftWithStyle(x1-box, ry[j], box, math.Max(0.5, v*k), "F")
			d.textAt(x1+6, ry[j]+v*k/2-5, d.fit(c.Series[j].Name+"  "+c.say(v), names-8))
		}
	}
	d.y = math.Max(d.y+h, math.Max(lo[len(lo)-1], ro[len(ro)-1])) + 14
}
