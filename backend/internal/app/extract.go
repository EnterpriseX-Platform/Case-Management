package app

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxIndexText caps the text kept per file for search.
const maxIndexText = 1 << 20

// ExtractText returns the searchable text of a file: plain text and CSV as
// is, DOCX from word/document.xml, XLSX shared strings, PDF from text
// operators of uncompressed or Flate streams. Anything else yields "".
func ExtractText(name string, data []byte) string {
	var out string
	switch strings.ToLower(ext(name)) {
	case "txt", "csv", "tsv", "md", "json", "xml", "log":
		if utf8.Valid(data) {
			out = string(data)
		}
	case "docx":
		out = zipXMLText(data, "word/document.xml", "p")
	case "xlsx":
		// shared strings, plus strings written inline in the sheets
		out = zipXMLText(data, "xl/sharedStrings.xml", "si") + "\n" + xlsxInline(data)
	case "pdf":
		out = pdfText(data)
	}
	if len(out) > maxIndexText {
		out = out[:maxIndexText]
		for !utf8.ValidString(out) {
			out = out[:len(out)-1]
		}
	}
	return out
}

func ext(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i+1:]
	}
	return ""
}

// zipXMLText reads one XML part of an Office file and returns its character
// data, with a line break after every `para` element.
func zipXMLText(data []byte, part, para string) string {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	for _, f := range zr.File {
		if f.Name != part {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return ""
		}
		defer rc.Close()
		dec := xml.NewDecoder(io.LimitReader(rc, 64<<20))
		var b strings.Builder
		for b.Len() < maxIndexText {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.CharData:
				b.Write(t)
			case xml.EndElement:
				if t.Name.Local == para {
					b.WriteByte('\n')
				}
			case xml.StartElement:
				if t.Name.Local == "tab" {
					b.WriteByte(' ')
				}
			}
		}
		return b.String()
	}
	return ""
}

// xlsxInline returns inline cell strings (<is><t>) of every worksheet, as
// written by tools that skip the shared string table.
func xlsxInline(data []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "xl/worksheets/") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		dec := xml.NewDecoder(io.LimitReader(rc, 64<<20))
		inT := 0
		for b.Len() < maxIndexText {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "t" {
					inT++
				}
			case xml.EndElement:
				if t.Name.Local == "t" && inT > 0 {
					inT--
					b.WriteByte('\n')
				}
			case xml.CharData:
				if inT > 0 {
					b.Write(t)
				}
			}
		}
		rc.Close()
	}
	return b.String()
}

var (
	pdfStream = regexp.MustCompile(`(?s)<<(.*?)>>\s*stream\r?\n`)
	pdfTextOp = regexp.MustCompile(`(?s)\((?:\\.|[^\\)])*\)\s*(?:Tj|'|")|\[(?:[^\]]*)\]\s*TJ`)
	pdfString = regexp.MustCompile(`(?s)\((?:\\.|[^\\)])*\)`)
)

// pdfText is a small extractor for PDFs whose text uses simple (single-byte)
// fonts. Text drawn with CID/Identity-H fonts (common for non-Latin scripts)
// is not decoded; such files are found by name only.
func pdfText(data []byte) string {
	var b strings.Builder
	for _, m := range pdfStream.FindAllSubmatchIndex(data, -1) {
		dict := data[m[2]:m[3]]
		start := m[1]
		end := bytes.Index(data[start:], []byte("endstream"))
		if end < 0 {
			break
		}
		raw := data[start : start+end]
		if bytes.Contains(dict, []byte("/Subtype/Image")) || bytes.Contains(dict, []byte("/Subtype /Image")) {
			continue
		}
		if bytes.Contains(dict, []byte("FlateDecode")) {
			zr, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				continue
			}
			dec, _ := io.ReadAll(io.LimitReader(zr, 16<<20))
			raw = dec
		} else if bytes.Contains(dict, []byte("/Filter")) {
			continue // other filters are not supported
		}
		for _, op := range pdfTextOp.FindAll(raw, -1) {
			for _, s := range pdfString.FindAll(op, -1) {
				b.WriteString(pdfUnescape(s[1 : len(s)-1]))
			}
			b.WriteByte(' ')
		}
		b.WriteByte('\n')
		if b.Len() > maxIndexText {
			break
		}
	}
	out := b.String()
	if !utf8.ValidString(out) {
		out = strings.ToValidUTF8(out, "")
	}
	return strings.TrimSpace(out)
}

func pdfUnescape(s []byte) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteRune(rune(c)) // single-byte fonts: Latin-1
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r', 't':
			b.WriteByte(' ')
		case '(', ')', '\\':
			b.WriteByte(s[i])
		default:
			if s[i] >= '0' && s[i] <= '7' {
				n, j := 0, i
				for ; j < len(s) && j < i+3 && s[j] >= '0' && s[j] <= '7'; j++ {
					n = n*8 + int(s[j]-'0')
				}
				b.WriteRune(rune(n))
				i = j - 1
			}
		}
	}
	return b.String()
}
