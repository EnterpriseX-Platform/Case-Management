// Package report renders tables and charts as PDF and Excel files.
//
// PDFs embed the Sarabun font (Latin and Thai) so any language in case data
// prints. Thai has no spaces between words: lines break between syllable
// clusters (a consonant with its marks, never after a leading vowel or
// before a following vowel), which keeps marks on their base letter.
package report

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/assets"
	"github.com/signintech/gopdf"
)

// Table is a titled grid of values. Totals, when set, prints as a last bold row.
type Table struct {
	Title   string
	Columns []string
	Rows    [][]any
	Totals  []any
	Right   []bool // columns written at the right: numbers
	// Decimals of a column of numbers, by its place: every number in it is
	// written with just as many. Other columns show what is there.
	Decimals map[int]int
	// Money are the columns of amounts, by their place.
	Money map[int]bool
}

func (t Table) cell(col int, v any) string {
	if x, dec, ok := t.decimals(col, v); ok {
		return Commas(Round(x, dec), dec)
	}
	return Cell(v)
}

// Series is one line or one bar colour in a chart.
type Series struct {
	Name    string
	Values  []float64
	Line    bool    // drawn as a line over the bars: a target, the line of "bars and a line"
	Percent bool    // on a scale of its own beside other figures
	Money   bool    // amounts
	Own     bool    // the same for another figure: the line of "bars and a line"
	Goal    float64 // gauge: the target
	Color   string  // gauge: red | amber | green | blue
	Say     func(float64) string
}

// Chart is a chart over category labels.
type Chart struct {
	Title  string
	Kind   string // bars | lines | stacked | full | area | combo, and those of charts.go
	Labels []string
	Series []Series
	Say    func(float64) string // a value in words; nil: Cell
	Axis   func(float64) string // the same on the axis, without the unit
	Empty  string               // "No data" in the language of the reader
}

// Doc is a PDF under construction.
type Doc struct {
	pdf          *gopdf.GoPdf
	w, h, margin float64
	y            float64
	footer       string
	say          func(string) string // the few words of its own in the language of the reader
	right        []bool              // of the table being drawn
}

const (
	fontBody  = "body"
	fontBold  = "bold"
	sizeBody  = 9.5
	lineH     = 13.0
	cellPad   = 3.0
	maxColPts = 420.0
)

// palette for chart series (muted, distinguishable in print)
var palette = [][3]uint8{{37, 99, 235}, {234, 88, 12}, {22, 163, 74}, {147, 51, 234}, {220, 38, 38}, {8, 145, 178}, {202, 138, 4}, {100, 116, 139}}

// NewDoc starts an A4 document, landscape when wide tables are expected.
func NewDoc(landscape bool, footer string) (*Doc, error) {
	return NewDocIn(landscape, footer, func(s string) string { return s })
}

// NewDocIn starts a document whose own words (page, No data) go through say.
func NewDocIn(landscape bool, footer string, say func(string) string) (*Doc, error) {
	p := &gopdf.GoPdf{}
	size := *gopdf.PageSizeA4
	if landscape {
		size = gopdf.Rect{W: size.H, H: size.W}
	}
	p.Start(gopdf.Config{PageSize: size})
	p.SetTextColor(0, 0, 0) // else words take the colour of the last filled box
	if err := p.AddTTFFontData(fontBody, assets.FontRegular); err != nil {
		return nil, err
	}
	if err := p.AddTTFFontData(fontBold, assets.FontBold); err != nil {
		return nil, err
	}
	d := &Doc{pdf: p, w: size.W, h: size.H, margin: 36, footer: footer, say: say}
	d.newPage()
	return d, nil
}

func (d *Doc) newPage() {
	d.pdf.AddPage()
	d.y = d.margin
	if d.footer != "" {
		d.font(fontBody, 7.5)
		d.pdf.SetTextColor(110, 110, 110)
		d.pdf.SetXY(d.margin, d.h-d.margin+10)
		_ = d.pdf.Text(fmt.Sprintf("%s  ·  %s %d", d.footer, d.say("page"), d.pdf.GetNumberOfPages()))
		d.pdf.SetTextColor(0, 0, 0)
	}
}

func (d *Doc) font(f string, size float64) { _ = d.pdf.SetFont(f, "", size) }

func (d *Doc) width() float64 { return d.w - 2*d.margin }

// ensure starts a new page when h more points do not fit.
func (d *Doc) ensure(h float64) {
	if d.y+h > d.h-d.margin {
		d.newPage()
	}
}

func (d *Doc) measure(s string) float64 {
	w, err := d.pdf.MeasureTextWidth(s)
	if err != nil {
		return float64(len([]rune(s))) * 5
	}
	return w
}

func (d *Doc) textAt(x, y float64, s string) {
	d.pdf.SetXY(x, y)
	_ = d.pdf.Cell(nil, s)
}

func (d *Doc) para(f string, size, lh float64, s string) {
	d.font(f, size)
	for _, ln := range d.Wrap(s, d.width()) {
		d.ensure(lh)
		d.textAt(d.margin, d.y, ln)
		d.y += lh
	}
}

// Title prints the document title.
func (d *Doc) Title(s string) { d.para(fontBold, 16, 22, s); d.y += 2 }

// Subtitle prints a grey line under the title (period, filters).
func (d *Doc) Subtitle(s string) {
	d.pdf.SetTextColor(90, 90, 90)
	d.para(fontBody, 9.5, 13, s)
	d.pdf.SetTextColor(0, 0, 0)
	d.y += 4
}

// Heading starts a section.
func (d *Doc) Heading(s string) {
	d.ensure(40)
	d.y += 8
	d.para(fontBold, 12, 17, s)
	d.pdf.SetStrokeColor(200, 200, 200)
	d.pdf.SetLineWidth(0.5)
	d.pdf.Line(d.margin, d.y, d.w-d.margin, d.y)
	d.y += 5
}

// Text prints wrapped body text.
func (d *Doc) Text(s string) { d.para(fontBody, sizeBody, lineH, s) }

// Pages is the number of pages so far.
func (d *Doc) Pages() int { return d.pdf.GetNumberOfPages() }

// Bytes finishes the document.
func (d *Doc) Bytes() ([]byte, error) { return d.pdf.GetBytesPdfReturnErr() }

// Cell renders a value for print and spreadsheets alike.
func Cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case Num:
		return x.Text
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return ""
		}
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return fmt.Sprintf("%d", int64(x))
		}
		return fmt.Sprintf("%.2f", x)
	case float32:
		return Cell(float64(x))
	case time.Time:
		if x.IsZero() {
			return ""
		}
		return x.Format("2006-01-02 15:04")
	case *time.Time:
		if x == nil {
			return ""
		}
		return Cell(*x)
	case bool:
		if x {
			return "yes"
		}
		return "no"
	case []string:
		return strings.Join(x, ", ")
	}
	return fmt.Sprint(v)
}

// Table prints a table, repeating the header on each new page.
func (d *Doc) Table(t Table) {
	d.right = t.Right
	defer func() { d.right = nil }()
	if t.Title != "" {
		d.Heading(t.Title)
	}
	n := len(t.Columns)
	if n == 0 {
		d.Text(d.say("No data"))
		return
	}
	rows := t.Rows
	if t.Totals != nil {
		rows = append(append([][]any{}, rows...), t.Totals)
	}
	// natural widths from the header and the first rows
	d.font(fontBody, sizeBody)
	nat := make([]float64, n)
	for i, c := range t.Columns {
		d.font(fontBold, sizeBody)
		nat[i] = math.Min(d.measure(c)+2*cellPad, maxColPts)
	}
	d.font(fontBody, sizeBody)
	for r, row := range rows {
		if r > 200 {
			break
		}
		for i := 0; i < n && i < len(row); i++ {
			nat[i] = math.Max(nat[i], math.Min(d.measure(t.cell(i, row[i]))+2*cellPad, maxColPts))
		}
	}
	total := 0.0
	for _, w := range nat {
		total += math.Max(w, 30)
	}
	ws := make([]float64, n)
	for i := range nat {
		ws[i] = math.Max(nat[i], 30) * d.width() / math.Max(total, d.width())
		if total < d.width() {
			ws[i] = math.Max(nat[i], 30)
		}
	}
	header := func() {
		d.font(fontBold, sizeBody)
		lines, h := d.rowLines(t.Columns, ws)
		d.ensure(h)
		d.pdf.SetFillColor(238, 241, 245)
		d.pdf.RectFromUpperLeftWithStyle(d.margin, d.y, sum(ws), h, "F")
		d.drawRow(lines, ws, h, nil)
	}
	header()
	for r, row := range rows {
		cells := make([]string, n)
		for i := 0; i < n; i++ {
			if i < len(row) {
				cells[i] = t.cell(i, row[i])
			}
		}
		isTotal := t.Totals != nil && r == len(rows)-1
		f := fontBody
		if isTotal {
			f = fontBold
		}
		d.font(f, sizeBody)
		lines, h := d.rowLines(cells, ws)
		if d.y+h > d.h-d.margin {
			d.newPage()
			header()
			d.font(f, sizeBody)
		}
		if isTotal {
			d.pdf.SetFillColor(248, 248, 248)
			d.pdf.RectFromUpperLeftWithStyle(d.margin, d.y, sum(ws), h, "F")
		}
		for i, x := 0, d.margin; i < n && i < len(row); i++ {
			if c, ok := row[i].(Num); ok && c.Color != "" {
				d.fill(limitFill[c.Color])
				d.pdf.RectFromUpperLeftWithStyle(x+0.5, d.y+0.5, ws[i]-1, h-1, "F")
			}
			x += ws[i]
		}
		d.drawRow(lines, ws, h, row)
	}
	d.y += 6
}

func sum(xs []float64) float64 {
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t
}

func (d *Doc) rowLines(cells []string, ws []float64) ([][]string, float64) {
	out := make([][]string, len(cells))
	maxN := 1
	for i, c := range cells {
		out[i] = d.Wrap(c, ws[i]-2*cellPad)
		if len(out[i]) > 12 {
			out[i] = append(out[i][:11], "…")
		}
		if len(out[i]) > maxN {
			maxN = len(out[i])
		}
	}
	return out, float64(maxN)*lineH + 2*cellPad
}

// drawRow writes a row; figures (Num) of row stand to the right.
func (d *Doc) drawRow(lines [][]string, ws []float64, h float64, row []any) {
	x := d.margin
	for i, ls := range lines {
		at := x + cellPad
		right := i < len(d.right) && d.right[i]
		if i < len(row) && !right {
			_, right = row[i].(Num)
		}
		for j, l := range ls {
			if right {
				at = x + ws[i] - cellPad - d.measure(l)
			}
			d.textAt(at, d.y+cellPad+float64(j)*lineH, l)
		}
		x += ws[i]
	}
	d.pdf.SetStrokeColor(215, 218, 222)
	d.pdf.SetLineWidth(0.4)
	d.pdf.Line(d.margin, d.y+h, d.margin+sum(ws), d.y+h)
	d.y += h
}

// Chart draws a bar or line chart with axis, grid and legend.
func (d *Doc) Chart(c Chart) {
	const plotH = 170.0
	d.ensure(plotH + 90)
	if c.Title != "" {
		d.Heading(c.Title)
	}
	if len(c.Labels) == 0 || len(c.Series) == 0 {
		d.Text(d.say("No data"))
		return
	}
	if c.Empty == "" {
		c.Empty = d.say("No data")
	}
	if d.drawKind(c) {
		return
	}
	d.ensure(plotH + 60)
	n := len(c.Labels)
	piled := c.Kind == "stacked" || c.Kind == "full" || c.Kind == "area" && len(c.Series) > 1
	line := func(si int) bool { return c.Kind == "lines" || c.Series[si].Line }
	// a percentage beside other figures has a scale of its own
	most := [2]float64{}
	for _, s := range c.Series {
		k := 0
		if s.Percent || s.Own {
			k = 1
		}
		for _, v := range s.Values {
			if !math.IsNaN(v) {
				most[k] = math.Max(most[k], math.Abs(v))
			}
		}
	}
	pc, own := 1.0, slices.ContainsFunc(c.Series, func(s Series) bool { return s.Own })
	mixed := most[0] > 0 && most[1] > 0 && c.Kind != "full"
	if mixed {
		if !own {
			most[1] = math.Max(100, most[1])
		}
		pc = most[0] / most[1]
	}
	// low and high end of every mark
	lows, highs := make([][]float64, len(c.Series)), make([][]float64, len(c.Series))
	up, down, whole := make([]float64, n), make([]float64, n), make([]float64, n)
	for si, s := range c.Series {
		for i := 0; i < n && piled && !line(si); i++ {
			whole[i] += math.Abs(val(s, i))
		}
	}
	maxV, minV, units := 0.0, 0.0, true // half a case is no mark on the axis
	for si, s := range c.Series {
		lows[si], highs[si] = make([]float64, n), make([]float64, n)
		for i := 0; i < n; i++ {
			v := math.NaN()
			if i < len(s.Values) {
				v = s.Values[i]
			}
			if s.Percent || s.Own {
				v *= pc
			}
			lo := 0.0
			if piled && !line(si) {
				if math.IsNaN(v) {
					v = 0
				}
				if c.Kind == "full" && whole[i] > 0 {
					v = v / whole[i] * 100
				}
				base := up
				if v < 0 {
					base = down
				}
				lo = base[i]
				v += lo
				base[i] = v
			}
			lows[si][i], highs[si][i] = lo, v
			if !math.IsNaN(v) {
				units = units && v == math.Trunc(v)
				maxV, minV = math.Max(maxV, v), math.Min(minV, v)
			}
		}
	}
	if maxV == minV {
		maxV = minV + 1
	}
	step := niceStep((maxV - minV) / 4)
	if units && !mixed && c.Kind != "full" {
		step = math.Max(1, step)
	}
	maxV = math.Ceil(maxV/step-1e-9) * step
	minV = math.Floor(minV/step+1e-9) * step
	left := d.margin + 46
	top := d.y + 4
	pw := d.width() - 46
	if mixed {
		pw -= 36
	}
	yOf := func(v float64) float64 { return top + plotH - (v-minV)/(maxV-minV)*plotH }
	d.font(fontBody, 7.5)
	d.pdf.SetLineWidth(0.3)
	for v := minV; v <= maxV+step/2; v += step {
		y := yOf(v)
		d.pdf.SetStrokeColor(225, 228, 232)
		d.pdf.Line(left, y, left+pw, y)
		lbl := Cell(v)
		if c.Kind == "full" {
			lbl += "%"
		} else if c.Axis != nil {
			lbl = c.Axis(v)
		}
		d.textAt(left-4-d.measure(lbl), y-5, lbl)
		if mixed {
			right := fmt.Sprintf("%.0f%%", v/pc)
			if own {
				right = Cell(math.Round(v/pc*100) / 100)
			}
			d.textAt(left+pw+4, y-5, right)
		}
	}
	slot := pw / float64(n)
	bars := 0
	for si := range c.Series {
		if !line(si) {
			bars++
		}
	}
	bw := math.Min(slot*0.75/math.Max(1, float64(bars)), 60)
	if piled {
		bw = math.Min(slot*0.75, 60)
	}
	no := 0
	for si := range c.Series {
		if line(si) {
			continue
		}
		d.fill(color(si))
		if c.Kind == "area" {
			if !piled {
				d.fill(pale(color(si), 0.45))
			}
			for i := 0; i+1 < n; i++ {
				x0, x1 := left+slot*(float64(i)+0.5), left+slot*(float64(i)+1.5)
				if math.IsNaN(highs[si][i]) || math.IsNaN(highs[si][i+1]) {
					continue
				}
				d.poly([]gopdf.Point{{X: x0, Y: yOf(lows[si][i])}, {X: x0, Y: yOf(highs[si][i])}, {X: x1, Y: yOf(highs[si][i+1])}, {X: x1, Y: yOf(lows[si][i+1])}})
			}
			continue
		}
		for i := 0; i < n; i++ {
			if math.IsNaN(highs[si][i]) {
				continue
			}
			x := left + slot*(float64(i)+0.5) - bw*float64(bars)/2 + bw*float64(no)
			if piled {
				x = left + slot*(float64(i)+0.5) - bw/2
			}
			y0, y1 := yOf(lows[si][i]), yOf(highs[si][i])
			if y1 > y0 {
				y0, y1 = y1, y0
			}
			if y0-y1 > 0.1 {
				d.pdf.RectFromUpperLeftWithStyle(x, y1, bw, y0-y1, "F")
			}
		}
		no++
	}
	for si := range c.Series {
		if !line(si) && (c.Kind != "area" || piled) {
			continue
		}
		d.stroke(color(si))
		d.pdf.SetLineWidth(1.4)
		px, py, has := 0.0, 0.0, false
		for i, v := range highs[si] {
			if math.IsNaN(v) {
				has = false
				continue
			}
			x, y := left+slot*(float64(i)+0.5), yOf(v)
			if has {
				d.pdf.Line(px, py, x, y)
			}
			px, py, has = x, y, true
		}
	}
	// category labels: show every k-th so they do not overlap
	d.pdf.SetTextColor(70, 70, 70)
	every := 1
	for every < n && slot*float64(every) < 48 {
		every++
	}
	for i := 0; i < n; i += every {
		l := d.fit(c.Labels[i], slot*float64(every)-4)
		d.textAt(left+slot*(float64(i)+0.5)-d.measure(l)/2, top+plotH+3, l)
	}
	d.pdf.SetTextColor(0, 0, 0)
	d.y = top + plotH + 18
	names := make([]string, len(c.Series))
	for i, s := range c.Series {
		names[i] = s.Name
	}
	d.legend(left, names, color)
}

func niceStep(raw float64) float64 {
	if raw <= 0 {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if raw <= m*p {
			return m * p
		}
	}
	return 10 * p
}

// fit shortens s with an ellipsis to fit width.
func (d *Doc) fit(s string, width float64) string {
	if d.measure(s) <= width {
		return s
	}
	cs := clusters(s)
	for len(cs) > 0 && d.measure(strings.Join(cs, "")+"…") > width {
		cs = cs[:len(cs)-1]
	}
	return strings.Join(cs, "") + "…"
}

// Wrap breaks s into lines no wider than width with the current font.
func (d *Doc) Wrap(s string, width float64) []string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		line := ""
		for _, seg := range Segments(para) {
			if line == "" || d.measure(line+strings.TrimRight(seg, " ")) <= width {
				if line == "" && d.measure(strings.TrimRight(seg, " ")) > width {
					// a single unbreakable piece wider than the column: cut by clusters
					for _, c := range clusters(seg) {
						if line != "" && d.measure(line+c) > width {
							out = append(out, line)
							line = ""
						}
						line += c
					}
					continue
				}
				line += seg
				continue
			}
			out = append(out, strings.TrimRight(line, " "))
			line = strings.TrimLeft(seg, " ")
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

func isThai(r rune) bool { return r >= 0x0E01 && r <= 0x0E5B }

// thaiMark is a combining mark (upper/lower vowel, tone mark) drawn over or under its base.
func thaiMark(r rune) bool {
	return r == 0x0E31 || (r >= 0x0E34 && r <= 0x0E3A) || (r >= 0x0E47 && r <= 0x0E4E)
}

// thaiLeading is a vowel written before its consonant; never break after it.
func thaiLeading(r rune) bool { return r >= 0x0E40 && r <= 0x0E44 }

// thaiTrailing must stay with the syllable before it.
func thaiTrailing(r rune) bool {
	return r == 0x0E30 || r == 0x0E32 || r == 0x0E33 || r == 0x0E45 || r == 0x0E46 || r == 0x0E2F
}

// clusters splits s into base characters with their combining marks.
func clusters(s string) []string {
	var out []string
	for _, r := range s {
		if len(out) > 0 && (thaiMark(r) || unicode.Is(unicode.Mn, r)) {
			out[len(out)-1] += string(r)
			continue
		}
		out = append(out, string(r))
	}
	return out
}

// Segments splits text into pieces a line may break between: after spaces,
// at script changes, and between Thai syllable clusters.
func Segments(s string) []string {
	var out []string
	cur := ""
	var prev rune
	for i, r := range s {
		brk := false
		if i > 0 {
			switch {
			case prev == ' ' && r != ' ':
				brk = true
			case isThai(r) && isThai(prev):
				brk = !thaiMark(r) && !thaiTrailing(r) && !thaiLeading(prev) && r != 0x0E3A
			case isThai(r) != isThai(prev) && r != ' ' && prev != ' ':
				brk = !thaiMark(r)
			}
		}
		if brk && cur != "" {
			out = append(out, cur)
			cur = ""
		}
		cur += string(r)
		prev = r
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
