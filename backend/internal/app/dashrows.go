package app

// Rows as records: a widget can count the rows of a table of the case data
// ("data.<table>") instead of cases, or the steps cases made from stage to
// stage. Each row answers for its own columns and, for everything else, for
// its case - as the person may see that case: a hidden or masked table has no
// rows for them.

import (
	"context"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// MovesRows as the Rows of a widget: one record per step from one stage to
// the next, with move.from, move.to and move.days (spent in the first).
const MovesRows = "#moves"

func checkRowPanel(w *store.Widget) error {
	if w.Rows == "" || w.Rows == MovesRows {
		return nil
	}
	title := firstNonEmpty(w.Title, w.Type)
	if k := dataField(w.Rows); k == "" || w.Rows != "data."+k || w.Process == "" {
		return invalid("%s: choose the case type and the table whose rows are counted", title)
	}
	if aboutWork(*w) {
		return invalid("%s: open work has no rows of a table", title)
	}
	return nil
}

// columnOf is a column of one row; a date can be asked for its month and so
// on, a table inside the row for the total of its column, as exact as places
// says that one is.
func columnOf(row map[string]any, col string, places func() int) any {
	if d, unit := timeField(col); unit != "" {
		if t, ok := dateOf(row[d]); ok {
			return bucket(t, unit)
		}
		return nil
	}
	if col == "#" {
		return 1.0
	}
	if inner, rest, deeper := strings.Cut(col, "."); deeper {
		return exactTotal(row[inner], rest, places())
	}
	return row[col]
}

// recordsOf turns cases into the records a widget counts. decimals are those
// of a field or column of a case, by its path.
func recordsOf(rows []caseRow, of string, decimals func(c *store.Case, path string) int) []caseRow {
	if of == "" {
		return rows
	}
	var out []caseRow
	for _, r := range rows {
		if of == MovesRows {
			h := r.c.StageHistory
			for i := 1; i < len(h); i++ {
				was, now := h[i-1], h[i]
				out = append(out, caseRow{c: r.c, get: func(field string) any {
					switch field {
					case "move.from":
						return was.Stage
					case "move.to":
						return now.Stage
					case "move.days":
						end := now.At
						if was.Left != nil { // closed in between
							end = *was.Left
						}
						return end.Sub(was.At).Hours() / 24
					}
					return r.get(field)
				}})
			}
			continue
		}
		list, _ := r.get(of).([]any)
		for _, x := range list {
			m, ok := x.(map[string]any)
			if !ok {
				continue
			}
			out = append(out, caseRow{c: r.c, get: func(field string) any {
				if col, mine := strings.CutPrefix(field, of+"."); mine {
					return columnOf(m, col, func() int { return decimals(r.c, strings.TrimPrefix(field, "data.")) })
				}
				return r.get(field)
			}})
		}
	}
	return out
}

// rowColumns are the columns a list of rows shows where nobody chose any.
func (s *Service) rowColumns(ctx context.Context, w store.Widget) []string {
	if w.Rows == MovesRows {
		return []string{"move.from", "move.to", "move.days"}
	}
	vs, _ := s.S.ListVersions(ctx, w.Process)
	for _, v := range vs {
		for _, f := range s.CaseFields(ctx, v) {
			if "data."+f.Key != w.Rows {
				continue
			}
			var out []string
			for _, c := range f.Columns {
				if len(c.Columns) == 0 && len(out) < 6 {
					out = append(out, w.Rows+"."+c.Key)
				}
			}
			return out
		}
	}
	return nil
}
