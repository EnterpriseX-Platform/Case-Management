package report

// Paper is a written report: a letterhead, headings, text, figures, charts,
// tables and places to sign. It prints as PDF and as a Word file (docx.go)
// from the same parts.

import (
	"bytes"
	"image"
	paint "image/color"
	"image/draw"
	_ "image/jpeg" // logos come as either
	"image/png"
	"math"
	"strconv"
	"strings"

	"github.com/signintech/gopdf"
)

type Paper struct {
	Title, Sub string
	Asked      string // what was chosen when it was run
	Wide       bool
	Head       *PaperHead
	Parts      []Part
	Footer     string
	Words      PaperWords
}

// PaperWords are the fixed words, in the language of the report.
type PaperWords struct{ Page, Signed, None string }

type PaperHead struct {
	Picture   []byte
	Org, Unit string
}

// Part is one block. Only what belongs to its Kind is set.
type Part struct {
	Kind    string // heading | text | figures | chart | table | break | sign
	Title   string // heading; above figures, a chart or a table
	Text    string // formatted text
	Fill    func(string) string
	Figures []Figure
	Chart   *Chart
	Table   *Table
	Note    string
	Signers []Signer
}

type Figure struct{ Label, Value, Below string }

type Signer struct{ Role, Name, Post string }

const (
	paperSize = 11.0
	paperLine = 17.0
)

// picture reads a png or jpeg and puts it on white, which every program can show.
func picture(data []byte) ([]byte, int, int, bool) {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > 2048 || c.Height > 2048 {
		return nil, 0, 0, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, false
	}
	out := image.NewRGBA(image.Rect(0, 0, c.Width, c.Height))
	draw.Draw(out, out.Bounds(), image.NewUniform(paint.White), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
	var b bytes.Buffer
	if png.Encode(&b, out) != nil {
		return nil, 0, 0, false
	}
	return b.Bytes(), c.Width, c.Height, true
}

// room is the size of a picture inside a box, keeping its shape.
func room(w, h int, maxW, maxH float64) (float64, float64) {
	k := math.Min(maxW/float64(w), maxH/float64(h))
	return float64(w) * k, float64(h) * k
}

// PDF prints the paper.
func (p *Paper) PDF() ([]byte, error) {
	d, err := NewDocIn(p.Wide, p.Footer, func(w string) string {
		if w == "page" {
			return p.Words.Page
		}
		return p.Words.None
	})
	if err != nil {
		return nil, err
	}
	if h := p.Head; h != nil {
		if b, w, hh, ok := picture(h.Picture); ok {
			if holder, err := gopdf.ImageHolderByBytes(b); err == nil {
				rw, rh := room(w, hh, 150, 62)
				if d.pdf.ImageByHolder(holder, (d.w-rw)/2, d.y, &gopdf.Rect{W: rw, H: rh}) == nil {
					d.y += rh + 6
				}
			}
		}
		d.middle(fontBold, 13, 19, h.Org)
		d.middle(fontBody, 10, 15, h.Unit)
		d.y += 8
	}
	d.middle(fontBold, 16, 24, p.Title)
	d.middle(fontBody, paperSize, paperLine, p.Sub)
	d.middle(fontBody, 10, 15, p.Asked)
	d.y += 8
	for _, x := range p.Parts {
		d.part(x, p.Words)
	}
	return d.Bytes()
}

func (d *Doc) part(x Part, words PaperWords) {
	title := func() {
		if x.Title != "" {
			d.ensure(70)
			d.y += 4
			d.para(fontBold, paperSize, paperLine, x.Title)
			d.y += 2
		}
	}
	switch x.Kind {
	case "break":
		if d.y > d.margin { // nothing on this page yet: it is a new one already
			d.newPage()
		}
		return
	case "heading":
		d.ensure(48)
		d.y += 10
		d.para(fontBold, 13, 20, x.Title)
		d.y += 2
		return
	case "text":
		d.rich(x.Text, x.Fill)
	case "sign":
		d.sign(x.Signers, words)
		return
	case "figures":
		title()
		d.figures(x.Figures)
	case "chart":
		title()
		d.Chart(*x.Chart)
	case "table":
		title()
		if len(x.Table.Rows) == 0 {
			d.Text(words.None)
		} else {
			t := *x.Table
			t.Title = ""
			d.Table(t)
		}
	}
	if x.Note != "" {
		d.pdf.SetTextColor(90, 90, 90)
		d.Text(x.Note)
		d.pdf.SetTextColor(0, 0, 0)
	}
	d.y += 6
}

// middle prints lines in the middle of the page.
func (d *Doc) middle(f string, size, lh float64, s string) {
	if s == "" {
		return
	}
	d.font(f, size)
	for _, ln := range d.Wrap(s, d.width()) {
		d.ensure(lh)
		d.textAt((d.w-d.measure(ln))/2, d.y, ln)
		d.y += lh
	}
}

func fontOf(bold bool) string {
	if bold {
		return fontBold
	}
	return fontBody
}

// runs writes pieces of a line one after another and starts new lines where
// they do not fit. x is where the lines begin.
func (d *Doc) runs(runs []Run, x, size, lh float64, bold bool) {
	type piece struct {
		s    string
		bold bool
		w    float64
	}
	var line []piece
	used, most := 0.0, d.w-d.margin-x
	end := func() {
		d.ensure(lh)
		at := x
		for _, p := range line {
			d.font(fontOf(p.bold), size)
			d.textAt(at, d.y, p.s)
			at += p.w
		}
		d.y += lh
		line, used = nil, 0
	}
	for _, r := range runs {
		b := r.Bold || bold
		for i, l := range strings.Split(r.Text, "\n") {
			if i > 0 {
				end()
			}
			d.font(fontOf(b), size)
			for _, seg := range Segments(l) {
				bits := []string{seg}
				if d.measure(seg) > most { // one long word: cut
					bits = clusters(seg)
				}
				for _, s := range bits {
					if len(line) > 0 && used+d.measure(strings.TrimRight(s, " ")) > most {
						end()
						d.font(fontOf(b), size)
						s = strings.TrimLeft(s, " ")
					}
					w := d.measure(s)
					if n := len(line); n > 0 && line[n-1].bold == b {
						line[n-1].s, line[n-1].w = line[n-1].s+s, line[n-1].w+w
					} else {
						line = append(line, piece{s, b, w})
					}
					used += w
				}
			}
		}
	}
	end()
}

func (d *Doc) rich(src string, fill func(string) string) {
	for _, b := range Rich(src) {
		switch b.Kind {
		case "hr":
			d.ensure(12)
			d.pdf.SetStrokeColor(180, 180, 180)
			d.pdf.SetLineWidth(0.5)
			d.pdf.Line(d.margin, d.y+5, d.w-d.margin, d.y+5)
			d.y += 12
		case "table":
			d.Table(filled(b.Rows, fill))
		case "ul", "ol":
			for i, it := range b.Items {
				mark := "•"
				if b.Kind == "ol" {
					mark = strconv.Itoa(b.Start+i) + "."
				}
				d.ensure(paperLine)
				d.font(fontBody, paperSize)
				d.textAt(d.margin+8, d.y, mark)
				d.runs(Runs(it, fill), d.margin+26, paperSize, paperLine, false)
			}
			d.y += 4
		case "h":
			d.ensure(40)
			d.y += 4
			d.runs(Runs(b.Items[0], fill), d.margin, 13-float64(b.Level-1), 19, true)
		default:
			x := d.margin
			if b.Kind == "quote" {
				x += 16
			}
			d.runs(Runs(b.Items[0], fill), x, paperSize, paperLine, false)
			d.y += 4
		}
	}
}

// filled is a table written in a text.
func filled(rows [][]string, fill func(string) string) Table {
	words := func(s string) string {
		out := ""
		for _, r := range Runs(s, fill) {
			out += r.Text
		}
		return out
	}
	t := Table{}
	for i, r := range rows {
		row := make([]any, len(rows[0]))
		for j := range row {
			if j < len(r) {
				row[j] = words(r[j])
			} else {
				row[j] = ""
			}
		}
		if i == 0 {
			for _, c := range row {
				t.Columns = append(t.Columns, c.(string))
			}
			continue
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// figures stand beside each other, at most four in a row.
func (d *Doc) figures(fs []Figure) {
	n := min(4, len(fs))
	if n == 0 {
		return
	}
	w := d.width() / float64(n)
	for len(fs) > 0 {
		row := fs[:min(n, len(fs))]
		fs = fs[len(row):]
		h := 0.0
		d.font(fontBody, 9.5)
		heads, notes := make([][]string, len(row)), make([][]string, len(row))
		for i, f := range row {
			heads[i], notes[i] = d.Wrap(f.Label, w-14), nil
			if f.Below != "" {
				notes[i] = d.Wrap(f.Below, w-14)
			}
			h = math.Max(h, float64(len(heads[i]))*13+24+float64(len(notes[i]))*13)
		}
		d.ensure(h + 8)
		for i, f := range row {
			x, y := d.margin+float64(i)*w, d.y
			d.pdf.SetStrokeColor(141, 141, 141)
			d.pdf.SetLineWidth(1)
			d.pdf.Line(x, y, x, y+h)
			d.font(fontBody, 9.5)
			d.pdf.SetTextColor(70, 70, 70)
			for _, l := range heads[i] {
				d.textAt(x+7, y, l)
				y += 13
			}
			d.pdf.SetTextColor(0, 0, 0)
			d.font(fontBold, 16)
			d.textAt(x+7, y+1, d.fit(f.Value, w-14))
			y += 24
			d.font(fontBody, 9.5)
			d.pdf.SetTextColor(70, 70, 70)
			for _, l := range notes[i] {
				d.textAt(x+7, y, l)
				y += 13
			}
			d.pdf.SetTextColor(0, 0, 0)
		}
		d.y += h + 10
	}
}

func (d *Doc) sign(ss []Signer, words PaperWords) {
	const h = 92.0
	n := min(len(ss), 3)
	for len(ss) > 0 {
		row := ss[:min(n, len(ss))]
		ss = ss[len(row):]
		d.ensure(h)
		w := d.width() / float64(len(row))
		for i, x := range row {
			mid, y := d.margin+w*(float64(i)+0.5), d.y+34
			for _, l := range signLines(x, words) {
				d.font(fontBody, paperSize)
				l = d.fit(l, w-8)
				d.textAt(mid-d.measure(l)/2, y, l)
				y += paperLine
			}
		}
		d.y += h
	}
}

// signLines are the lines of one place to sign, as official papers have them.
func signLines(x Signer, words PaperWords) []string {
	name := x.Name
	if name == "" {
		name = strings.Repeat(".", 44)
	}
	out := []string{strings.TrimSpace(words.Signed + " " + strings.Repeat(".", 40) + " " + x.Role), "( " + name + " )"}
	if x.Post != "" {
		out = append(out, x.Post)
	}
	return out
}
