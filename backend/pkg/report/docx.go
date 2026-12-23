package report

// Word files, written by hand: a .docx is a zip of a few small XML parts.
// Charts are real charts of Word, drawn from the numbers in the file.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strings"
)

const docxNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture" xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"`

const emu = 12700 // English metric units in a point

type docx struct {
	b      strings.Builder
	charts []string // the charts' own XML parts
	width  float64  // of the text, in points
	ids    int      // of drawings
}

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' {
			return -1 // not allowed in XML
		}
		return r
	}, s)))
	return b.String()
}

// look is how a run is written; size is in half points, 0 = as usual.
type look struct {
	bold, italic bool
	size         int
	grey         bool
}

func (d *docx) run(s string, k look) {
	pr := ""
	if k.bold {
		pr += "<w:b/><w:bCs/>"
	}
	if k.italic {
		pr += "<w:i/><w:iCs/>"
	}
	if k.grey {
		pr += `<w:color w:val="595959"/>`
	}
	if k.size > 0 {
		pr += fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, k.size, k.size)
	}
	for i, l := range strings.Split(s, "\n") {
		if i > 0 {
			d.b.WriteString("<w:r><w:br/></w:r>")
		}
		fmt.Fprintf(&d.b, `<w:r><w:rPr>%s</w:rPr><w:t xml:space="preserve">%s</w:t></w:r>`, pr, esc(l))
	}
}

// line writes a paragraph; pr are its settings.
func (d *docx) line(pr string, runs []Run, k look) {
	d.b.WriteString("<w:p><w:pPr>" + pr + "</w:pPr>")
	for _, r := range runs {
		d.run(r.Text, look{bold: k.bold || r.Bold, italic: k.italic || r.Italic, size: k.size, grey: k.grey})
	}
	d.b.WriteString("</w:p>")
}

func plain(s string) []Run { return []Run{{Text: s}} }

const mid = `<w:jc w:val="center"/>`

// DOCX writes the paper as a Word file.
func (p *Paper) DOCX() ([]byte, error) {
	w, h := 11906, 16838 // A4 in twentieths of a point
	orient := ""
	if p.Wide {
		w, h, orient = h, w, ` w:orient="landscape"`
	}
	d := &docx{width: float64(w-2*1134) / 20}
	var logo []byte
	if x := p.Head; x != nil {
		if b, pw, ph, ok := picture(x.Picture); ok {
			logo = b
			rw, rh := room(pw, ph, 150, 70)
			d.b.WriteString("<w:p><w:pPr>" + mid + "</w:pPr><w:r>")
			d.drawing(rw, rh, "", `<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic><pic:nvPicPr><pic:cNvPr id="1" name="logo"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="rLogo"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/>`+
				fmt.Sprintf(`<a:ext cx="%d" cy="%d"/>`, int(rw*emu), int(rh*emu))+`</a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData>`)
			d.b.WriteString("</w:r></w:p>")
		}
		if x.Org != "" {
			d.line(mid, plain(x.Org), look{bold: true, size: 36})
		}
		if x.Unit != "" {
			d.line(mid, plain(x.Unit), look{})
		}
	}
	d.line(`<w:pStyle w:val="Title"/>`, plain(p.Title), look{})
	for _, s := range []string{p.Sub, p.Asked} {
		if s != "" {
			d.line(mid, plain(s), look{})
		}
	}
	for _, x := range p.Parts {
		d.part(x, p.Words)
	}
	body := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ` + docxNS + `><w:body>` + d.b.String() +
		fmt.Sprintf(`<w:sectPr><w:footerReference w:type="default" r:id="rFooter"/><w:pgSz w:w="%d" w:h="%d"%s/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr>`, w, h, orient) + `</w:body></w:document>`
	rels := `<Relationship Id="rStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/><Relationship Id="rFooter" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>`
	types := ""
	if logo != nil {
		rels += `<Relationship Id="rLogo" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/logo.png"/>`
	}
	for i := range d.charts {
		rels += fmt.Sprintf(`<Relationship Id="rChart%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="charts/chart%d.xml"/>`, i+1, i+1)
		types += fmt.Sprintf(`<Override PartName="/word/charts/chart%d.xml" ContentType="application/vnd.openxmlformats-officedocument.drawingml.chart+xml"/>`, i+1)
	}
	const top = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	const relNS = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	parts := []struct{ name, data string }{
		{"[Content_Types].xml", top + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/><Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>` + types + `</Types>`},
		{"_rels/.rels", top + relNS + `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", body},
		{"word/_rels/document.xml.rels", top + relNS + rels + `</Relationships>`},
		{"word/styles.xml", top + docxStyles},
		{"word/footer1.xml", top + `<w:ftr ` + docxNS + `><w:p><w:pPr><w:jc w:val="right"/></w:pPr><w:r><w:rPr><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr><w:t xml:space="preserve">` + esc(p.Footer+"  ·  "+p.Words.Page+" ") + `</w:t></w:r><w:fldSimple w:instr=" PAGE "><w:r><w:rPr><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr><w:t>1</w:t></w:r></w:fldSimple></w:p></w:ftr>`},
	}
	for i, c := range d.charts {
		parts = append(parts, struct{ name, data string }{fmt.Sprintf("word/charts/chart%d.xml", i+1), top + c})
	}
	if logo != nil {
		parts = append(parts, struct{ name, data string }{"word/media/logo.png", string(logo)})
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, x := range parts {
		f, err := z.Create(x.name)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write([]byte(x.data)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

const docxFont = `<w:rFonts w:ascii="TH Sarabun New" w:hAnsi="TH Sarabun New" w:eastAsia="TH Sarabun New" w:cs="TH Sarabun New"/>`

var docxStyles = `<w:styles ` + docxNS + `><w:docDefaults><w:rPrDefault><w:rPr>` + docxFont + `<w:sz w:val="32"/><w:szCs w:val="32"/><w:lang w:val="en-US" w:bidi="th-TH"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="80"/></w:pPr></w:pPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
	docxStyle("Title", "Title", 40, mid) + docxStyle("Heading1", "heading 1", 36, `<w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="0"/>`) +
	docxStyle("Heading2", "heading 2", 34, `<w:keepNext/><w:spacing w:before="160" w:after="60"/><w:outlineLvl w:val="1"/>`) + docxStyle("Heading3", "heading 3", 32, `<w:keepNext/><w:spacing w:before="120" w:after="60"/><w:outlineLvl w:val="2"/>`) + `</w:styles>`

func docxStyle(id, name string, size int, pr string) string {
	return fmt.Sprintf(`<w:style w:type="paragraph" w:styleId="%s"><w:name w:val="%s"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr>%s</w:pPr><w:rPr><w:b/><w:bCs/><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr></w:style>`, id, name, pr, size, size)
}

func (d *docx) part(x Part, words PaperWords) {
	if x.Title != "" && x.Kind != "heading" && x.Kind != "sign" {
		d.line(`<w:pStyle w:val="Heading3"/>`, plain(x.Title), look{})
	}
	switch x.Kind {
	case "break":
		d.b.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)
	case "heading":
		d.line(`<w:pStyle w:val="Heading1"/>`, plain(x.Title), look{})
	case "text":
		d.rich(x.Text, x.Fill)
	case "sign":
		d.sign(x.Signers, words)
	case "figures":
		d.figures(x.Figures)
	case "chart":
		d.chart(x.Chart, x.Title)
	case "table":
		if len(x.Table.Rows) == 0 {
			d.line("", plain(words.None), look{grey: true})
		} else {
			d.table(*x.Table)
		}
	}
	if x.Note != "" {
		d.line("", plain(x.Note), look{grey: true, size: 26})
	}
}

func (d *docx) rich(src string, fill func(string) string) {
	for _, b := range Rich(src) {
		switch b.Kind {
		case "hr":
			d.b.WriteString(`<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="4" w:space="1" w:color="8D8D8D"/></w:pBdr></w:pPr></w:p>`)
		case "table":
			d.table(filled(b.Rows, fill))
		case "ul", "ol":
			for i, it := range b.Items {
				mark := "•"
				if b.Kind == "ol" {
					mark = fmt.Sprintf("%d.", b.Start+i)
				}
				d.b.WriteString(`<w:p><w:pPr><w:tabs><w:tab w:val="left" w:pos="567"/></w:tabs><w:spacing w:after="0"/><w:ind w:left="567" w:hanging="340"/></w:pPr><w:r><w:t>` + mark + `</w:t><w:tab/></w:r>`)
				for _, r := range Runs(it, fill) {
					d.run(r.Text, look{bold: r.Bold, italic: r.Italic})
				}
				d.b.WriteString("</w:p>")
			}
		case "h":
			d.line(fmt.Sprintf(`<w:pStyle w:val="Heading%d"/>`, b.Level), Runs(b.Items[0], fill), look{})
		case "quote":
			d.line(`<w:ind w:left="567"/>`, Runs(b.Items[0], fill), look{})
		default:
			d.line("", Runs(b.Items[0], fill), look{})
		}
	}
}

func cellOf(width int, inner string) string {
	return fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>%s</w:tc>`, width, inner)
}

// inside writes into a buffer of its own, for the cells of tables.
func (d *docx) inside(do func()) string {
	was := d.b
	d.b = strings.Builder{}
	do()
	s := d.b.String()
	d.b = was
	return s
}

func (d *docx) table(t Table) {
	n := len(t.Columns)
	if n == 0 {
		return
	}
	size := 28
	if n > 7 {
		size = 24
	}
	width := int(d.width*20) / n
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>`)
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		fmt.Fprintf(&b, `<w:%s w:val="single" w:sz="4" w:space="0" w:color="8D8D8D"/>`, side)
	}
	b.WriteString(`</w:tblBorders></w:tblPr><w:tblGrid>` + strings.Repeat(fmt.Sprintf(`<w:gridCol w:w="%d"/>`, width), n) + `</w:tblGrid>`)
	row := func(cells []string, head, bold bool) {
		b.WriteString("<w:tr><w:trPr><w:cantSplit/>")
		if head {
			b.WriteString("<w:tblHeader/>") // again on every page
		}
		b.WriteString("</w:trPr>")
		for i := range n {
			s, pr := "", `<w:spacing w:after="0"/>`
			if i < len(cells) {
				s = cells[i]
			}
			if head {
				pr += mid
			} else if i < len(t.Right) && t.Right[i] {
				pr += `<w:jc w:val="right"/>`
			}
			b.WriteString(cellOf(width, d.inside(func() { d.line(pr, plain(s), look{bold: bold, size: size}) })))
		}
		b.WriteString("</w:tr>")
	}
	words := func(vs []any) []string {
		out := make([]string, len(vs))
		for i, v := range vs {
			out[i] = t.cell(i, v)
		}
		return out
	}
	row(t.Columns, true, true)
	for _, r := range t.Rows {
		row(words(r), false, false)
	}
	if t.Totals != nil {
		row(words(t.Totals), false, true)
	}
	b.WriteString("</w:tbl>")
	d.b.WriteString(b.String())
	d.line(`<w:spacing w:after="0"/>`, nil, look{})
}

// grid is a table without lines: figures and places to sign beside each other.
func (d *docx) grid(n, count int, cell func(i int)) {
	width := int(d.width*20) / n
	d.b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/></w:tblPr><w:tblGrid>` + strings.Repeat(fmt.Sprintf(`<w:gridCol w:w="%d"/>`, width), n) + `</w:tblGrid>`)
	for i := 0; i < count; i += n {
		d.b.WriteString("<w:tr><w:trPr><w:cantSplit/></w:trPr>")
		for j := i; j < i+n; j++ {
			d.b.WriteString(cellOf(width, d.inside(func() {
				if j < count {
					cell(j)
				} else {
					d.line("", nil, look{})
				}
			})))
		}
		d.b.WriteString("</w:tr>")
	}
	d.b.WriteString("</w:tbl>")
	d.line(`<w:spacing w:after="0"/>`, nil, look{})
}

func (d *docx) figures(fs []Figure) {
	if len(fs) == 0 {
		return
	}
	d.grid(min(4, len(fs)), len(fs), func(i int) {
		const tight = `<w:spacing w:after="0"/>`
		d.line(tight, plain(fs[i].Label), look{grey: true, size: 28})
		d.line(tight, plain(fs[i].Value), look{bold: true, size: 44})
		if fs[i].Below != "" {
			d.line(tight, plain(fs[i].Below), look{grey: true, size: 26})
		}
	})
}

func (d *docx) sign(ss []Signer, words PaperWords) {
	if len(ss) == 0 {
		return
	}
	d.grid(min(3, len(ss)), len(ss), func(i int) {
		x := ss[i]
		name := x.Name
		if name == "" {
			name = strings.Repeat(".", 30)
		}
		d.line(`<w:keepNext/><w:spacing w:before="720" w:after="0"/>`+mid, plain(strings.TrimSpace(words.Signed+" "+strings.Repeat(".", 28)+" "+x.Role)), look{size: 30})
		d.line(`<w:spacing w:after="0"/>`+mid, plain("( "+name+" )"), look{size: 30})
		if x.Post != "" {
			d.line(`<w:spacing w:after="0"/>`+mid, plain(x.Post), look{size: 30})
		}
	})
}

func (d *docx) drawing(w, h float64, words, graphic string) {
	d.ids++
	fmt.Fprintf(&d.b, `<w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/><wp:docPr id="%d" name="Picture %d" descr="%s"/><wp:cNvGraphicFramePr/><a:graphic>%s</a:graphic></wp:inline></w:drawing>`,
		int(w*emu), int(h*emu), d.ids, d.ids, esc(words), graphic)
}

func (d *docx) chart(c *Chart, title string) {
	d.charts = append(d.charts, chartXML(*c))
	d.b.WriteString("<w:p><w:pPr>" + mid + "</w:pPr><w:r>")
	d.drawing(d.width, 230, title, fmt.Sprintf(`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart r:id="rChart%d"/></a:graphicData>`, len(d.charts)))
	d.b.WriteString("</w:r></w:p>")
}

// chartXML draws the same bars or lines as the screen.
func chartXML(c Chart) string {
	var b strings.Builder
	b.WriteString(`<c:chartSpace ` + docxNS + `><c:roundedCorners val="0"/><c:chart><c:autoTitleDeleted val="1"/><c:plotArea><c:layout/>`)
	kind := "barChart"
	if c.Kind == "lines" {
		kind = "lineChart"
		b.WriteString(`<c:lineChart><c:grouping val="standard"/><c:varyColors val="0"/>`)
	} else {
		b.WriteString(`<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/><c:varyColors val="0"/>`)
	}
	for i, s := range c.Series {
		col := palette[i%len(palette)]
		fill := fmt.Sprintf(`<a:solidFill><a:srgbClr val="%02X%02X%02X"/></a:solidFill>`, col[0], col[1], col[2])
		fmt.Fprintf(&b, `<c:ser><c:idx val="%d"/><c:order val="%d"/><c:tx><c:v>%s</c:v></c:tx>`, i, i, esc(s.Name))
		if kind == "lineChart" {
			b.WriteString(`<c:spPr><a:ln w="28575">` + fill + `</a:ln></c:spPr><c:marker><c:symbol val="none"/></c:marker>`)
		} else {
			b.WriteString(`<c:spPr>` + fill + `</c:spPr><c:invertIfNegative val="0"/>`)
		}
		fmt.Fprintf(&b, `<c:cat><c:strLit><c:ptCount val="%d"/>`, len(c.Labels))
		for j, l := range c.Labels {
			fmt.Fprintf(&b, `<c:pt idx="%d"><c:v>%s</c:v></c:pt>`, j, esc(l))
		}
		fmt.Fprintf(&b, `</c:strLit></c:cat><c:val><c:numLit><c:formatCode>#,##0.##</c:formatCode><c:ptCount val="%d"/>`, len(s.Values))
		for j, v := range s.Values {
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				form := ""
				if s.Money { // Word shows it when one points at the bar
					form = ` formatCode="` + numFormat(MoneyDecimals(v)) + `"`
				}
				fmt.Fprintf(&b, `<c:pt idx="%d"%s><c:v>%g</c:v></c:pt>`, j, form, v)
			}
		}
		b.WriteString(`</c:numLit></c:val></c:ser>`)
	}
	if kind == "lineChart" {
		b.WriteString(`<c:marker val="1"/>`)
	} else {
		b.WriteString(`<c:gapWidth val="60"/>`)
	}
	const small = `<c:txPr><a:bodyPr/><a:lstStyle/><a:p><a:pPr><a:defRPr sz="1200"/></a:pPr><a:endParaRPr lang="th-TH"/></a:p></c:txPr>`
	b.WriteString(`<c:axId val="1"/><c:axId val="2"/></c:` + kind + `><c:catAx><c:axId val="1"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:delete val="0"/><c:axPos val="b"/><c:numFmt formatCode="General" sourceLinked="0"/><c:majorTickMark val="none"/><c:minorTickMark val="none"/><c:tickLblPos val="low"/>` + small +
		`<c:crossAx val="2"/><c:crosses val="autoZero"/></c:catAx><c:valAx><c:axId val="2"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:delete val="0"/><c:axPos val="l"/><c:majorGridlines><c:spPr><a:ln w="6350"><a:solidFill><a:srgbClr val="E0E0E0"/></a:solidFill></a:ln></c:spPr></c:majorGridlines><c:numFmt formatCode="#,##0" sourceLinked="0"/><c:majorTickMark val="none"/><c:minorTickMark val="none"/><c:tickLblPos val="nextTo"/>` + small +
		`<c:crossAx val="1"/><c:crosses val="autoZero"/></c:valAx></c:plotArea><c:legend><c:legendPos val="b"/><c:overlay val="0"/>` + small + `</c:legend><c:plotVisOnly val="1"/></c:chart></c:chartSpace>`)
	return b.String()
}
