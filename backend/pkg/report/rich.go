package report

// Text with a little formatting: the same safe part of Markdown the web
// application shows (lib/richtext.ts), for paper and Word.

import (
	"regexp"
	"strconv"
	"strings"
)

// RichBlock is one part of a formatted text.
type RichBlock struct {
	Kind  string // p | h | ul | ol | quote | hr | table
	Level int
	Start int
	Items []string // one; the points of a list
	Rows  [][]string
}

// Run is a piece of a line that is written in one way.
type Run struct {
	Text         string
	Bold, Italic bool
}

var (
	reHead   = regexp.MustCompile(`^(#{1,3})\s+(.+)$`)
	reLine   = regexp.MustCompile(`^\s*(-{3,}|\*{3,})\s*$`)
	reRow    = regexp.MustCompile(`^\s*\|.*\|\s*$`)
	reUnder  = regexp.MustCompile(`^\s*\|[\s:|-]+\|\s*$`)
	reItem   = regexp.MustCompile(`^\s*(?:([-*•])|(\d+)[.)])\s+(.*)$`)
	reQuote  = regexp.MustCompile(`^>\s?`)
	reIndent = regexp.MustCompile(`^\s{2,}`)
	reMarks  = regexp.MustCompile(`\*\*(.+?)\*\*|\*(\S(?:.*?\S)?)\*|\[([^\]]+)\]\([^()\s]+(?:\([^()\s]*\)[^()\s]*)*\)`)
)

func rowCells(l string) []string {
	l = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(l), "|"), "|")
	out := strings.Split(l, "|")
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}

// Rich reads a text into its parts.
func Rich(src string) []RichBlock {
	var out []RichBlock
	ls := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	at := func(i int) string {
		if i < len(ls) {
			return ls[i]
		}
		return ""
	}
	special := func(l string) bool {
		return reHead.MatchString(l) || reQuote.MatchString(l) || reRow.MatchString(l) || reItem.MatchString(l)
	}
	for i := 0; i < len(ls); {
		l := ls[i]
		if strings.TrimSpace(l) == "" {
			i++
			continue
		}
		if m := reHead.FindStringSubmatch(l); m != nil {
			out = append(out, RichBlock{Kind: "h", Level: len(m[1]), Items: []string{m[2]}})
			i++
			continue
		}
		if reLine.MatchString(l) {
			out = append(out, RichBlock{Kind: "hr"})
			i++
			continue
		}
		if reRow.MatchString(l) && reUnder.MatchString(at(i+1)) {
			b := RichBlock{Kind: "table", Rows: [][]string{rowCells(l)}}
			for i += 2; strings.HasPrefix(strings.TrimSpace(at(i)), "|"); i++ {
				b.Rows = append(b.Rows, rowCells(ls[i]))
			}
			out = append(out, b)
			continue
		}
		if m := reItem.FindStringSubmatch(l); m != nil {
			b := RichBlock{Kind: "ul", Start: 1}
			if m[2] != "" {
				b.Kind = "ol"
				b.Start, _ = strconv.Atoi(m[2])
			}
			for ; strings.TrimSpace(at(i)) != ""; i++ {
				if x := reItem.FindStringSubmatch(ls[i]); x != nil {
					if (x[2] != "") != (b.Kind == "ol") {
						break
					}
					b.Items = append(b.Items, x[3])
				} else if reIndent.MatchString(ls[i]) {
					b.Items[len(b.Items)-1] += "\n" + strings.TrimSpace(ls[i])
				} else {
					break
				}
			}
			out = append(out, b)
			continue
		}
		if reQuote.MatchString(l) {
			var x []string
			for ; i < len(ls) && reQuote.MatchString(ls[i]); i++ {
				x = append(x, reQuote.ReplaceAllString(ls[i], ""))
			}
			out = append(out, RichBlock{Kind: "quote", Items: []string{strings.Join(x, "\n")}})
			continue
		}
		x := []string{l}
		for i++; strings.TrimSpace(at(i)) != "" && !special(ls[i]); i++ {
			x = append(x, ls[i])
		}
		out = append(out, RichBlock{Kind: "p", Items: []string{strings.Join(x, "\n")}})
	}
	return out
}

// Runs takes a line apart into plain, bold and italic pieces. Places in it
// ({{name}}) are filled last, so that marks in a value stay letters.
func Runs(s string, fill func(string) string) []Run {
	var out []Run
	var walk func(s string, b, i bool)
	walk = func(s string, b, i bool) {
		at := 0
		put := func(x string) {
			if x != "" {
				out = append(out, Run{Text: fill(x), Bold: b, Italic: i})
			}
		}
		for _, m := range reMarks.FindAllStringSubmatchIndex(s, -1) {
			put(s[at:m[0]])
			switch {
			case m[2] >= 0:
				walk(s[m[2]:m[3]], true, i)
			case m[4] >= 0:
				walk(s[m[4]:m[5]], b, true)
			default: // the words of a link
				walk(s[m[6]:m[7]], b, i)
			}
			at = m[1]
		}
		put(s[at:])
	}
	walk(s, false, false)
	return out
}
