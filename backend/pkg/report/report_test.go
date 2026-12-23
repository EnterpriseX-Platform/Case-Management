package report

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// Thai sample written as escapes so the source stays ASCII.
const thai = "\u0e23\u0e32\u0e22\u0e07\u0e32\u0e19\u0e1b\u0e23\u0e30\u0e08\u0e33\u0e40\u0e14\u0e37\u0e2d\u0e19 \u0e01\u0e32\u0e23\u0e15\u0e34\u0e14\u0e15\u0e32\u0e21\u0e40\u0e23\u0e37\u0e48\u0e2d\u0e07\u0e17\u0e35\u0e48\u0e44\u0e14\u0e49\u0e23\u0e31\u0e1a\u0e41\u0e08\u0e49\u0e07"

func TestXLSXRowsAndColumns(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	b, err := XLSX(Table{Title: "Cases", Columns: []string{"Number", "Title", "Created", "Count"},
		Rows:   [][]any{{"C-1", thai, at, 3.0}, {"C-2", "Second", nil, 4.0}},
		Totals: []any{"Total", "", nil, 7.0}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows("Cases")
	if len(rows) != 4 || len(rows[0]) != 4 || rows[0][1] != "Title" || rows[1][1] != thai || rows[3][3] != "7" {
		t.Fatalf("rows %q", rows)
	}
}

func TestPDFThai(t *testing.T) {
	d, err := NewDoc(true, "test")
	if err != nil {
		t.Fatal(err)
	}
	d.Title(thai)
	d.Subtitle("1 Jan 2026 to 31 Jan 2026")
	rows := [][]any{}
	for i := 0; i < 80; i++ {
		rows = append(rows, []any{i, strings.Repeat(thai+" ", 3), 1.5})
	}
	d.Table(Table{Title: "Cases", Columns: []string{"#", "Title", "Value"}, Rows: rows, Totals: []any{"Total", "", 120.0}})
	d.Chart(Chart{Title: "Per day", Kind: "bars", Labels: []string{"a", "b", thai}, Series: []Series{{Name: thai, Values: []float64{1, 3, 2}}, {Name: "B", Values: []float64{2, 1, 4}}}})
	d.Chart(Chart{Title: "Trend", Kind: "lines", Labels: []string{"a", "b", "c"}, Series: []Series{{Name: "A", Values: []float64{1, 3, 2}}}})
	b, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if d.Pages() < 2 || !bytes.HasPrefix(b, []byte("%PDF")) || len(b) < 5000 {
		t.Fatalf("pages %d size %d", d.Pages(), len(b))
	}
	if os.Getenv("REPORT_PDF_OUT") != "" {
		_ = os.WriteFile(os.Getenv("REPORT_PDF_OUT"), b, 0o644)
	}
	if !bytes.Contains(b, []byte("FontFile2")) {
		t.Fatal("font not embedded")
	}
}

func TestThaiSegments(t *testing.T) {
	segs := Segments(thai)
	if strings.Join(segs, "") != thai || len(segs) < 5 {
		t.Fatalf("segments %q", segs)
	}
	for _, s := range segs {
		r := []rune(s)
		if thaiMark(r[0]) || thaiTrailing(r[0]) {
			t.Fatalf("segment starts with a mark or trailing vowel: %q", s)
		}
		if thaiLeading(r[len(r)-1]) {
			t.Fatalf("segment ends with a leading vowel: %q", s)
		}
	}
	d, _ := NewDoc(false, "")
	d.font(fontBody, sizeBody)
	for _, ln := range d.Wrap(strings.Repeat(thai, 4), 120) {
		if d.measure(ln) > 121 {
			t.Fatalf("line too wide: %q", ln)
		}
	}
}

// Words drawn after a filled box are black: a letterhead without a line below
// the title left the text with the pale colour of the head of the table.
func TestWordsAfterAFilledBoxAreBlack(t *testing.T) {
	d, err := NewDoc(false, "")
	if err != nil {
		t.Fatal(err)
	}
	d.Table(Table{Columns: []string{"a"}, Rows: [][]any{{"b"}}})
	d.pdf.SetNoCompression()
	b, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range strings.Split(string(b), "BT")[1:] {
		if text, _, _ := strings.Cut(s, "ET"); strings.Contains(text, "TJ") && !strings.Contains(text, " rg") {
			t.Fatalf("words without a colour of their own: %.120q", text)
		}
	}
}
