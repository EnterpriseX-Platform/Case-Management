package app

// A letter may print the rounds of a step as a table. A consent that is taken
// back then concerns one column of it: the column goes blank, its heading says
// why, and the rest of the letter stays as it was issued. The entry of the
// issue in the audit trail is not touched; another one names the letters that
// changed, and a third those that got their column back.

import (
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// awayColumn is a column of such a table as it was issued.
type awayColumn struct {
	Head  string   `json:"head"`
	Cells []string `json:"cells"`
}

func columnKeys(cs []store.DataField) (keys, units []string) {
	for _, c := range cs {
		keys = append(keys, c.Key)
		if units = append(units, ""); c.Type == "number" || c.Type == "money" {
			units[len(units)-1] = c.Unit
		}
	}
	return keys, units
}

// sumWord stands in the first column of the row that adds up the others.
const sumWord = "รวม"

// isSum: the cell only says what the last row is, and no answer to anything.
func (t *LetterTable) isSum(row, col int) bool {
	return t.Sum && row == len(t.Rows)-1 && col == 0 && t.Rows[row][col] == sumWord
}

func (t *LetterTable) away(i int) bool { return strings.HasSuffix(t.Head[i], awayText) }

// text is the table where only text can stand: in a line of the letter and in
// the check of its code. A column that is away is told at the end.
func (t LetterTable) text() string {
	rows := t.Rows
	if t.Sum {
		rows = rows[:len(rows)-1]
	}
	var out []string
	for _, r := range rows {
		var cells []string
		for i, c := range r {
			if c != "" && i < len(t.Units) && t.Units[i] != "" {
				c += " " + t.Units[i]
			}
			if c != "" {
				cells = append(cells, c)
			}
		}
		out = append(out, strings.Join(cells, " · "))
	}
	for i, h := range t.Head {
		if t.away(i) {
			out = append(out, h)
		}
	}
	return strings.Join(out, "\n")
}

// retext writes the text of a table once more after its columns changed.
func (l *Issued) retext(k string) {
	t := l.Tables[k].text()
	if _, ok := l.Values[k]; ok {
		l.Values[k] = t
	}
	for i := range l.Shows {
		if l.Shows[i].Key == k {
			l.Shows[i].Value = t
		}
	}
}

// stripRounds blanks the answers to some questions in the tables of rounds of
// a letter and returns them. lost: a table went as a whole and is not kept,
// because nobody can tell its columns apart; kept, it would come back with a
// consent that does not cover all of it.
func (s *Service) stripRounds(ctx context.Context, c *store.Case, x *Issued, keys []string) (out map[string]map[string]awayColumn, lost bool) {
	names := map[string]bool{}
	for k := range x.Values {
		names[k] = true
	}
	for _, v := range x.Shows {
		names[v.Key] = true
	}
	for tk := range names {
		if !strings.HasSuffix(tk, roundsField("")) || x.Values[tk] == awayText || contains(keys, tk) {
			continue
		}
		own, others := s.roundsEver(ctx, c, tk)
		ever := slices.Concat(own, others)
		if len(ever) == 0 { // a table of the case with such a name
			continue
		}
		t, ok := x.Tables[tk]
		if ok && len(t.Keys) == 0 {
			ok = t.knowColumns(own, others)
		}
		if !ok {
			if !asksOneOf(ever, keys) {
				continue
			}
			delete(x.Tables, tk)
			if _, ok := x.Values[tk]; ok {
				x.Values[tk] = awayText
			}
			for i := range x.Shows {
				if x.Shows[i].Key == tk && x.Shows[i].Value != awayText {
					x.Shows[i].Value = awayText
				}
			}
			lost = true
			continue
		}
		took := false
		for i, k := range t.Keys {
			if !contains(keys, k) || t.away(i) {
				continue
			}
			a, some := awayColumn{Head: t.Head[i]}, false
			for n, r := range t.Rows {
				a.Cells = append(a.Cells, r[i])
				some = some || r[i] != "" && !t.isSum(n, i)
			}
			if !some {
				continue
			}
			for n, r := range t.Rows {
				if !t.isSum(n, i) {
					r[i] = ""
				}
			}
			t.Head[i] += " " + awayText
			if out == nil {
				out = map[string]map[string]awayColumn{}
			}
			if out[tk] == nil {
				out[tk] = map[string]awayColumn{}
			}
			out[tk][k], took = a, true
		}
		if took {
			x.Tables[tk] = t
			x.retext(tk)
		}
	}
	return out, lost
}

// refillRounds puts columns back. left: those whose table is away as a whole.
func (l *Issued) refillRounds(back map[string]map[string]awayColumn) (left map[string]map[string]awayColumn) {
	for tk, cols := range back {
		t, ok := l.Tables[tk]
		if !ok {
			if left == nil {
				left = map[string]map[string]awayColumn{}
			}
			left[tk] = cols
			continue
		}
		for i, k := range t.Keys {
			a, ok := cols[k]
			if !ok || len(a.Cells) != len(t.Rows) {
				continue
			}
			t.Head[i] = a.Head
			for n, r := range t.Rows {
				r[i] = a.Cells[n]
			}
		}
		l.Tables[tk] = t
		l.retext(tk)
	}
	return left
}

// knowColumns finds the questions of a table in a letter issued before they
// were written down with it: those of a version with the same headings. That
// of the case goes first; if only others have them, they must agree.
func (t *LetterTable) knowColumns(own, others []store.DataField) bool {
	for i := range own {
		if t.asIn(own[i : i+1]) {
			return true
		}
	}
	return t.asIn(others)
}

func (t *LetterTable) asIn(ever []store.DataField) bool {
	t.Keys = nil
	for _, f := range ever {
		var heads []string
		total := false
		for _, x := range f.Columns {
			heads, total = append(heads, labelUnit(x)), total || x.Total
		}
		if !slices.Equal(heads, t.Head) {
			continue
		}
		keys, units := columnKeys(f.Columns)
		if t.Keys != nil && !slices.Equal(keys, t.Keys) {
			t.Keys = nil
			return false
		}
		t.Keys, t.Units = keys, units
		t.Sum = total && len(t.Rows) > 1
	}
	return t.Keys != nil
}

// asksOneOf: one of the questions is, or was, asked in these rounds.
func asksOneOf(ever []store.DataField, keys []string) bool {
	return slices.ContainsFunc(ever, func(f store.DataField) bool {
		return slices.ContainsFunc(f.Columns, func(x store.DataField) bool { return contains(keys, x.Key) })
	})
}

// roundsEver is a table of rounds in every version of the case type: as its
// form makes it, and as somebody described it in the case data. own are those
// of the version the case runs on.
func (s *Service) roundsEver(ctx context.Context, c *store.Case, key string) (own, others []store.DataField) {
	vs, _ := s.S.ListVersions(ctx, c.ProcessKey)
	for _, v := range vs {
		if v.Status == store.Draft && v.ID != c.VersionID { // no letter was written with it
			continue
		}
		p, _, err := s.Process(ctx, v.ID)
		if err != nil {
			continue
		}
		for _, f := range s.roundTables(ctx, v, p) {
			if f.Key != key {
				continue
			}
			out := &others
			if v.ID == c.VersionID {
				out = &own
			}
			if d := modelField(v, key); d != nil {
				*out = append(*out, *d)
			}
			*out = append(*out, f)
		}
	}
	return own, others
}

// withLetters adds the numbers of the letters a change reached to its entry
// in the audit trail.
func withLetters(data map[string]any, nos []string) map[string]any {
	if len(nos) > 0 {
		data["letters"] = nos
	}
	return data
}
