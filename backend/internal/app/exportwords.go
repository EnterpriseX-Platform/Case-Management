package app

// Lists of cases and table reports in words: in the language of the report, or
// of whoever asks, or Thai when nobody asks (a report sent by the clock).

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

var exportThai = map[string]string{
	"Case number": "เลขที่เรื่อง", "Type": "ประเภทเรื่อง", "Created": "วันที่เปิดเรื่อง", "Updated": "แก้ไขล่าสุด", "Due": "กำหนดเสร็จ",
	"Created by": "ผู้เปิดเรื่อง", "Age (days)": "อายุเรื่อง (วัน)", "Cycle time (days)": "จำนวนวันจนปิดเรื่อง", "Organisation": "หน่วยงาน",
	"Summary": "สรุป", "Cases": "จำนวนเรื่อง", "Group": "กลุ่ม", "Note": "หมายเหตุ", "(none)": "ไม่ได้กรอก", "Report": "รายงาน",
	"Cases per": "จำนวนเรื่องตาม", "Search": "คำค้น", "Overdue only": "เฉพาะที่เลยกำหนด", "Started by me": "เฉพาะที่ฉันเปิด",
	"Further cases are in the Excel export.": "เรื่องที่เหลืออยู่ในไฟล์ Excel",
}

// exportLang is "th" or "en".
func exportLang(ctx context.Context, set string) string {
	if firstNonEmpty(set, langOf(ctx)) == "en" {
		return "en"
	}
	return "th"
}

func exportSay(lang, s string) string {
	if lang == "th" && exportThai[s] != "" {
		return exportThai[s]
	}
	return say(lang, s)
}

// listTitle heads the cases themselves; "Cases" over a column is their number.
func listTitle(lang string) string {
	if lang == "th" {
		return "รายการเรื่อง"
	}
	return "Cases"
}

func howMany(lang string, n int) string {
	switch {
	case lang == "th":
		return fmt.Sprintf("%d เรื่อง", n)
	case n == 1:
		return "1 case"
	}
	return fmt.Sprintf("%d cases", n)
}

var (
	onlyFirst = regexp.MustCompile(`only the first (\d+) cases are included`)
	newest    = regexp.MustCompile(`only the newest (\d+) cases are looked at`)
	leftAway  = regexp.MustCompile(`(\d+) cases are left out, your role may not take them out of the system`)
)

// noteIn is a note that something is missing, for a file: a screen words it itself.
func noteIn(lang, note string) string {
	if lang != "th" {
		return note
	}
	note = onlyFirst.ReplaceAllString(note, "มีเฉพาะ $1 เรื่องแรก")
	note = newest.ReplaceAllString(note, "ดูเฉพาะ $1 เรื่องล่าสุด")
	return leftAway.ReplaceAllString(note, "ไม่ได้รวม $1 เรื่อง เพราะบทบาทของคุณนำออกจากระบบไม่ได้")
}

// groupWords is a group of a report as people read it.
func groupWords(lang, by, key string) string {
	if key == "(none)" {
		return exportSay(lang, key)
	}
	if lang == "en" {
		return timeWords(by, key)
	}
	return printGroup(by, key, lang)
}

// cellIn is a cell in words. Paper has dates as people write them; a sheet
// keeps them so that they can be put in order.
func cellIn(lang, key string, v any, paper bool) any {
	if lang != "th" {
		return v
	}
	switch x := v.(type) {
	case bool:
		return say(lang, map[bool]string{true: "Yes", false: "No"}[x])
	case time.Time:
		if paper && !x.IsZero() {
			return printDate(x, lang, true)
		}
	case string:
		if key == "status" {
			return say(lang, x)
		}
		if paper && isDay(x) && len(x) == 10 {
			return printGroup("", x, lang)
		}
	}
	return v
}

func (r *ReportRun) rows(g ReportGroup, paper bool) [][]any {
	out := make([][]any, len(g.Rows))
	for i, row := range g.Rows {
		out[i] = make([]any, len(row))
		for j, v := range row {
			out[i][j] = cellIn(r.lang, r.Keys[j], v, paper)
		}
	}
	return out
}

// caseFieldDefs are the fields of the data of each case type, by "type|field";
// the newest version in use says what a field is.
func (s *Service) caseFieldDefs(ctx context.Context) map[string]store.DataField {
	out := map[string]store.DataField{}
	ps, _ := s.S.ListProcesses(ctx)
	for _, p := range ps {
		vs, _ := s.S.ListVersions(ctx, p.Key)
		for _, v := range vs {
			if v.Status == store.Draft {
				continue
			}
			for _, f := range s.CaseFields(ctx, v) {
				if _, ok := out[p.Key+"|"+f.Key]; !ok {
					out[p.Key+"|"+f.Key] = f.In(langOf(ctx))
				}
			}
		}
	}
	return out
}

// many writes several choices, files, or the rows of a table in one cell: the
// columns of a row in the order of the form, the rows apart by ";".
func (cc *caseCtx) many(c *store.Case, key string, xs []any) string {
	def := cc.fields[c.ProcessKey+"|"+strings.TrimPrefix(key, "data.")]
	var out []string
	sep := ", "
	for _, x := range xs {
		m, isRow := x.(map[string]any)
		if !isRow {
			if t := report.Cell(x); t != "" {
				out = append(out, cc.name(c, key, t))
			}
			continue
		}
		if len(def.Columns) == 0 { // a file, a place; points have words of their own
			if n := firstNonEmpty(strOf(m["name"]), strOf(m["label"]), strOf(m["number"]), strOf(m["title"])); n != "" {
				out = append(out, n)
			}
			continue
		}
		sep = "; "
		var cells []string
		for _, col := range def.Columns {
			if v := m[col.Key]; !emptyValue(v) {
				cells = append(cells, cc.cellOf(c, key+"."+col.Key, col, v))
			}
		}
		out = append(out, strings.Join(nonEmpty(cells...), ", "))
	}
	return strings.Join(nonEmpty(out...), sep)
}

func (cc *caseCtx) cellOf(c *store.Case, key string, col store.DataField, v any) string {
	switch x := v.(type) {
	case []any:
		return cc.many(c, key, x)
	case map[string]any:
		return cc.many(c, key, []any{x})
	case bool:
		return say(cc.lang, map[bool]string{true: "Yes", false: "No"}[x])
	case float64:
		if col.Type == "money" {
			v = asAmount(v)
		}
	case string:
		if col.Type == "date" {
			return printGroup("", x, cc.lang)
		}
		if col.Type == "user" {
			return cc.names.people(x)
		}
		return cc.name(c, key, x)
	}
	return report.Cell(v)
}

// moreColumns are the fields of several values, which a list on screen leaves
// out and a file can have.
func (s *Service) moreColumns(ctx context.Context, have []ExportColumn) []ExportColumn {
	seen := map[string]bool{}
	for _, c := range have {
		seen[c.Key] = true
	}
	var out []ExportColumn
	for _, f := range s.caseFieldDefs(ctx) {
		if k := "data." + f.Key; !seen[k] && (len(f.Columns) > 0 || slices.Contains([]string{"list", "table", "multiselect", "file"}, f.Type)) {
			seen[k] = true
			out = append(out, ExportColumn{Key: k, Label: firstNonEmpty(f.Label, f.Key)})
		}
	}
	slices.SortFunc(out, func(a, b ExportColumn) int { return strings.Compare(a.Label+a.Key, b.Label+b.Key) })
	return out
}
