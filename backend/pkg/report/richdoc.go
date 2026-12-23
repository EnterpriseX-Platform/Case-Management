package report

import "strings"

func asWritten(s string) string { return s }

// RichPlain is formatted text as plain lines, for a mail.
func RichPlain(s string) string {
	out := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	for i, l := range out {
		var b strings.Builder
		for _, r := range Runs(strings.TrimLeft(l, "#> "), asWritten) {
			b.WriteString(r.Text)
		}
		out[i] = b.String()
	}
	return strings.Join(out, "\n")
}

// Rich prints formatted text.
func (d *Doc) Rich(s string) { d.rich(s, asWritten) }

// Small prints a grey note.
func (d *Doc) Small(s string) {
	d.pdf.SetTextColor(90, 90, 90)
	d.para(fontBody, 8.5, 12, s)
	d.pdf.SetTextColor(0, 0, 0)
}

// Keep starts a new page when h more points do not fit on this one.
func (d *Doc) Keep(h float64) { d.ensure(h) }
