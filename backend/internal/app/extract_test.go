package app

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestXLSXInlineStrings(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("xl/worksheets/sheet1.xml")
	w.Write([]byte(`<worksheet><sheetData><row><c t="inlineStr"><is><t>Total income</t></is></c><c><v>42</v></c></row></sheetData></worksheet>`))
	z.Close()
	if got := ExtractText("a.xlsx", buf.Bytes()); !strings.Contains(got, "Total income") || strings.Contains(got, "42") {
		t.Fatalf("got %q", got)
	}
}
