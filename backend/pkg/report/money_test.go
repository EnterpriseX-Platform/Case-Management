package report

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// The page writes the same amounts in the same way (frontend/test/money.test.ts).
func TestMoneyLikeThePage(t *testing.T) {
	raw, err := os.ReadFile("../../internal/app/testdata/money.json")
	if err != nil {
		t.Fatal(err)
	}
	var xs []struct {
		V    float64
		Want string
	}
	if err := json.Unmarshal(raw, &xs); err != nil || len(xs) == 0 {
		t.Fatal(err, len(xs))
	}
	for _, x := range xs {
		if got := Money(x.V); got != x.Want {
			t.Errorf("%v: %q, want %q", x.V, got, x.Want)
		}
	}
}

func TestMoneyInTables(t *testing.T) {
	tb := Table{Title: "T", Columns: []string{"Name", "Amount", "Number", "Exact"}, Money: map[int]bool{1: true, 3: true}, Decimals: map[int]int{3: 4},
		Rows: [][]any{{"a", 1234.5, 2.5, 1234.5}, {"b", 1000.0, 1000.0, 1.0}, {"c", nil, "-", nil}}, Totals: []any{"Total", 2234.5, nil, 1235.5}}
	for _, x := range []struct {
		row, col int
		want     string
	}{{0, 1, "1,234.50"}, {1, 1, "1,000"}, {2, 1, ""}, {0, 2, "2.50"}, {1, 2, "1000"}, {2, 2, "-"}, {0, 3, "1,234.5000"}} {
		if got := tb.cell(x.col, tb.Rows[x.row][x.col]); got != x.want {
			t.Errorf("row %d column %d: %q, want %q", x.row, x.col, got, x.want)
		}
	}
	b, err := XLSX(tb)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for cell, want := range map[string]string{"B2": "1,234.50", "B3": "1,000", "B5": "2,234.50", "C2": "2.5", "D2": "1,234.5000"} {
		if got, _ := f.GetCellValue("T", cell); got != want {
			t.Errorf("Excel shows %s as %q, want %q", cell, got, want)
		}
	}
	if raw, _ := f.GetCellValue("T", "B2", excelize.Options{RawCellValue: true}); raw != "1234.5" {
		t.Errorf("Excel keeps the number: %q", raw)
	}
	doc, err := (&Paper{Title: "T", Parts: []Part{{Kind: "table", Table: &tb},
		{Kind: "chart", Chart: &Chart{Kind: "bars", Labels: []string{"a", "b"}, Series: []Series{{Name: "Amount", Values: []float64{1234.5, 1000}, Money: true}}}}}}).DOCX()
	if err != nil {
		t.Fatal(err)
	}
	for part, wants := range map[string][]string{"word/document.xml": {">1,234.50<", ">1,000<", ">2,234.50<"}, "word/charts/chart1.xml": {`idx="0" formatCode="#,##0.00"`, `idx="1" formatCode="#,##0"`}} {
		for _, want := range wants {
			if !strings.Contains(zipped(t, doc, part), want) {
				t.Errorf("Word: no %q in %s", want, part)
			}
		}
	}
}

func zipped(t *testing.T, data []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	return string(b)
}
