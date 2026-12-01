package report

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"time"

	"github.com/xuri/excelize/v2"
)

var reSheetBad = regexp.MustCompile(`[\[\]:*?/\\]`)

// XLSX writes one sheet per table: a bold header row, frozen, with filters,
// numbers and dates as real cell values, and the totals row last.
func XLSX(tables ...Table) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"EEF1F5"}}})
	boldOnly, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	dateFmt := "yyyy-mm-dd hh:mm"
	date, _ := f.NewStyle(&excelize.Style{CustomNumFmt: &dateFmt})
	used := map[string]int{}
	for i, t := range tables {
		name := reSheetBad.ReplaceAllString(t.Title, " ")
		if name == "" {
			name = fmt.Sprintf("Sheet%d", i+1)
		}
		if r := []rune(name); len(r) > 28 {
			name = string(r[:28])
		}
		if used[name]++; used[name] > 1 {
			name = fmt.Sprintf("%s %d", name, used[name])
		}
		if i == 0 {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				return nil, err
			}
		} else if _, err := f.NewSheet(name); err != nil {
			return nil, err
		}
		sw, err := f.NewStreamWriter(name)
		if err != nil {
			return nil, err
		}
		widths := make([]float64, len(t.Columns))
		head := make([]any, len(t.Columns))
		for j, c := range t.Columns {
			head[j] = excelize.Cell{StyleID: bold, Value: c}
			widths[j] = math.Max(10, float64(len([]rune(c)))+2)
		}
		for j, row := range t.Rows {
			if j > 300 {
				break
			}
			for k := 0; k < len(row) && k < len(widths); k++ {
				widths[k] = math.Min(60, math.Max(widths[k], float64(len([]rune(Cell(row[k]))))+2))
			}
		}
		for j, w := range widths {
			_ = sw.SetColWidth(j+1, j+1, w)
		}
		if len(t.Columns) > 0 {
			_ = sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		}
		if err := sw.SetRow("A1", head); err != nil {
			return nil, err
		}
		r := 2
		write := func(row []any, style int) error {
			vals := make([]any, len(t.Columns))
			for k := range vals {
				var v any
				if k < len(row) {
					v = row[k]
				}
				vals[k] = xlsxValue(v, style, date)
			}
			cell, _ := excelize.CoordinatesToCellName(1, r)
			r++
			return sw.SetRow(cell, vals)
		}
		for _, row := range t.Rows {
			if err := write(row, 0); err != nil {
				return nil, err
			}
		}
		if t.Totals != nil {
			if err := write(t.Totals, boldOnly); err != nil {
				return nil, err
			}
		}
		if err := sw.Flush(); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func xlsxValue(v any, style, date int) any {
	switch x := v.(type) {
	case nil:
		return nil
	case time.Time:
		if x.IsZero() {
			return nil
		}
		return excelize.Cell{StyleID: date, Value: x}
	case *time.Time:
		if x == nil {
			return nil
		}
		return excelize.Cell{StyleID: date, Value: *x}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		if style != 0 {
			return excelize.Cell{StyleID: style, Value: x}
		}
		return x
	case int, int64, float32:
		if style != 0 {
			return excelize.Cell{StyleID: style, Value: x}
		}
		return x
	}
	if style != 0 {
		return excelize.Cell{StyleID: style, Value: Cell(v)}
	}
	return Cell(v)
}
