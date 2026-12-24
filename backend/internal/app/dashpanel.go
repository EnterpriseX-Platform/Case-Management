package app

// A panel for print, Excel, mail and reports: the same figures the screen
// shows, in the words of the reader's language.

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// PanelOut is one panel worked out: a table (with its total row), a drawing
// for the kinds that have one, and what the reader should know about it.
type PanelOut struct {
	Table  report.Table
	Chart  *report.Chart
	Note   string
	Result *Result // the figures as they are
}

// Panel works out one panel for a person, for whoever builds a document from
// panels. Words and dates follow the language in ctx (WithLang).
func (s *Service) Panel(ctx context.Context, by Actor, w store.Widget, f DashFilter) (*PanelOut, error) {
	res, err := s.Query(ctx, by, w, f)
	if err != nil {
		return nil, err
	}
	names, lang := s.processNames(ctx), langOf(ctx)
	out := &PanelOut{Result: res, Table: res.printTable(w, names, lang)}
	var notes []string
	if res.Note != "" {
		notes = append(notes, res.Note)
	}
	if res.More > 0 {
		notes = append(notes, fmt.Sprintf("%s: %d", say(lang, "more groups are not listed"), res.More))
	}
	if x := res.skippedText(lang); x != "" {
		notes = append(notes, x)
	}
	out.Note = strings.Join(notes, " · ")
	if w.Type == "chart" && w.Chart != "table" && len(res.Rows) > 0 {
		out.Chart = res.printChart(w, lang)
	}
	return out, nil
}

// colLabel is the heading of a column after the first.
func (r *Result) colLabel(w store.Widget, j int, lang string) string {
	c := Column{}
	if j < len(r.Cols) {
		c = r.Cols[j]
	}
	if w.SplitBy != "" && c.Kind == "" {
		return printGroup(w.SplitBy, r.Columns[j+1], lang)
	}
	kind := map[string]string{"goal": "Target", "diff": "Difference", "change": "Change", "share": "Share", "total": "Total"}[c.Kind]
	if w.SplitBy != "" {
		return say(lang, kind)
	}
	label := r.Columns[j+1]
	if c.Measure < len(w.Measures) {
		label = w.Measures[c.Measure].Label
	}
	switch {
	case c.Kind == "prev":
		_, was, _ := strings.Cut(r.Columns[j+1][min(len(label), len(r.Columns[j+1])):], "· ")
		return label + " · " + say(lang, was)
	case kind != "":
		return say(lang, kind) + " · " + label
	case c.Format == "percent" && !strings.Contains(label, "%"):
		return label + " (%)"
	}
	return label
}

func (r *Result) cell(w store.Widget, j int, v any, lang string) any {
	if j >= len(r.Cols) {
		return writeNumber(v, nil, false, false, lang)
	}
	c := r.Cols[j]
	var f *store.NumberFormat
	if c.Measure < len(w.Measures) && c.Kind != "share" && c.Kind != "change" {
		if f = w.Measures[c.Measure].Format; f != nil && c.Kind != "" && c.Kind != "total" { // a target or a difference is not good or bad by itself
			plain := *f
			plain.Limits, plain.Words = nil, nil
			f = &plain
		}
	}
	return writeNumber(v, f, c.Format == "percent", c.Money, lang)
}

func (r *Result) printTable(w store.Widget, names dashNames, lang string) report.Table {
	res := r.Plain()
	t := report.Table{}
	switch {
	case w.Type == "figures":
		goals := slices.ContainsFunc(r.Cols, func(c Column) bool { return c.Goal != nil })
		for _, c := range res.Columns {
			t.Columns = append(t.Columns, say(lang, c))
		}
		if goals {
			t.Columns = append(t.Columns, say(lang, "Target"))
		}
		for i, row := range res.Rows {
			c := r.Cols[i]
			name := fmt.Sprint(row[0])
			if c.Format == "percent" && !strings.Contains(name, "%") {
				name += " (%)"
			}
			out := []any{name}
			for k, v := range row[1:] {
				if k > 0 { // the one before: written alike, without its colour
					c.Kind = "prev"
				}
				out = append(out, (&Result{Cols: []Column{c}}).cell(w, 0, v, lang))
			}
			if goals {
				c.Kind = "goal"
				out = append(out, (&Result{Cols: []Column{c}}).cell(w, 0, c.Goal, lang))
			}
			t.Rows = append(t.Rows, out)
		}
	case len(r.Cols) == 0: // cases, work, the deadline bar
		for _, c := range res.Columns {
			t.Columns = append(t.Columns, say(lang, c))
		}
		for _, row := range res.Rows {
			out := make([]any, len(row))
			for j, v := range row {
				field := ""
				if j < len(r.Fields) {
					field = r.Fields[j]
				}
				if w.Type == "sla" {
					field = "sla"
				}
				if x, ok := v.(string); ok && (field != "" || j > 1) {
					out[j] = printGroup(field, x, lang)
				} else {
					var f *store.NumberFormat
					if n, ok := r.Decimals[field]; ok {
						f = &store.NumberFormat{Decimals: &n}
					}
					out[j] = writeNumber(v, f, false, field != "" && contains(r.Money, field), lang)
				}
			}
			t.Rows = append(t.Rows, out)
		}
	default:
		head := ""
		if w.GroupBy != "" {
			head = columnWordIn(names, w.GroupBy, lang)
		}
		t.Columns = []string{head}
		for j := range r.Cols {
			t.Columns = append(t.Columns, res.colLabel(w, j, lang))
		}
		line := func(row []any) []any {
			out := []any{printGroup(w.GroupBy, fmt.Sprint(row[0]), lang)}
			for j, v := range row[1:] {
				out = append(out, r.cell(w, j, v, lang))
			}
			return out
		}
		for _, row := range res.Rows {
			t.Rows = append(t.Rows, line(row))
		}
		if r.Foot != nil {
			t.Totals = line(r.Foot)
		}
	}
	return t
}

func columnWordIn(names dashNames, field, lang string) string {
	d, unit := timeField(field)
	if unit != "" && field != "fiscalYear" {
		return firstNonEmpty(say(lang, fieldWords[d]), names["field:"+d], d) + " (" + say(lang, unitWords[unit]) + ")"
	}
	return firstNonEmpty(say(lang, fieldWords[field]), columnWord(names, field))
}

// lineMeasure is the measure "bars with a line" draws as the line: the percentage,
// or else the last one.
func lineMeasure(cols []Column) int {
	last, n := -1, 0
	for _, c := range cols {
		if c.Kind == "" {
			if c.Format == "percent" {
				return c.Measure
			}
			last = c.Measure
			n++
		}
	}
	if n < 2 {
		return -1
	}
	return last
}

func (r *Result) printChart(w store.Widget, lang string) *report.Chart {
	ch := &report.Chart{Kind: drawnAs(w, len(r.Rows)), Empty: say(lang, "No data")}
	text := func(j int) func(float64) string {
		return func(v float64) string { return report.Cell(r.cell(w, j, v, lang)) }
	}
	ch.Say = text(0)
	if f := r.formatOf(w, 0); f != nil && f.Scale != "" {
		by := scaleOf(f)
		ch.Axis = func(v float64) string { return report.Cell(v / by) }
	}
	number := func(v any) float64 {
		if n, ok := numVal(v); ok {
			return n
		}
		return math.NaN()
	}
	parts := w.GroupBy == "" && (ch.Kind == "donut" || ch.Kind == "treemap") // the figures themselves are the parts
	if parts || ch.Kind == "gauge" {
		se := report.Series{}
		for i, row := range r.Rows {
			for j, c := range r.Cols {
				if c.Kind != "" || w.GroupBy != "" && j > 0 {
					continue
				}
				x := report.Series{Name: r.colLabel(w, j, lang), Values: []float64{number(row[j+1])}, Say: text(j)}
				if w.GroupBy != "" {
					x.Name = printGroup(w.GroupBy, fmt.Sprint(row[0]), lang)
				}
				if n, ok := numVal(row[j+1]); ok {
					x.Color = colorOf(r.formatOf(w, j), n)
				}
				for k, g := range r.Cols {
					if g.Kind == "goal" && g.Measure == c.Measure {
						x.Goal, _ = numVal(r.Rows[i][k+1])
					}
				}
				if x.Goal == 0 && c.Format == "percent" {
					x.Goal = 100
				}
				ch.Series = append(ch.Series, x)
				ch.Labels = append(ch.Labels, x.Name)
				se.Values = append(se.Values, x.Values[0])
			}
		}
		if parts {
			ch.Series = []report.Series{se}
		} else {
			ch.Labels = []string{""}
		}
		return ch
	}
	for _, row := range r.Rows {
		ch.Labels = append(ch.Labels, printGroup(w.GroupBy, fmt.Sprint(row[0]), lang))
	}
	line := lineMeasure(r.Cols)
	for j, c := range r.Cols {
		if ch.Kind == "donut" && j > 0 {
			break
		}
		se := report.Series{Name: r.colLabel(w, j, lang), Percent: c.Format == "percent", Say: text(j),
			Line: c.Kind == "goal" || ch.Kind == "combo" && c.Measure == line && w.SplitBy == ""}
		se.Own = ch.Kind == "combo" && c.Measure == line && w.SplitBy == "" && !se.Percent
		if u := unitOf(r.formatOf(w, j), lang); u != "" && w.SplitBy == "" {
			se.Name += " (" + u + ")"
		}
		for _, row := range r.Rows {
			se.Values = append(se.Values, number(row[j+1]))
		}
		ch.Series = append(ch.Series, se)
	}
	if len(ch.Series) == 0 {
		return nil
	}
	return ch
}

func (r *Result) formatOf(w store.Widget, j int) *store.NumberFormat {
	if j < len(r.Cols) && r.Cols[j].Measure < len(w.Measures) && r.Cols[j].Format != "percent" {
		return w.Measures[r.Cols[j].Measure].Format
	}
	return nil
}

func (r *Result) skippedText(lang string) string {
	var parts []string
	for _, x := range r.Skipped {
		parts = append(parts, say(lang, x.Field)+" ("+x.Type+")")
	}
	if len(parts) == 0 {
		return ""
	}
	return say(lang, "Page filter not used for") + ": " + strings.Join(parts, ", ")
}

// ruleText is a condition of the page in words.
func (names dashNames) ruleText(r store.ViewRule, process, lang string) string {
	field := columnWordIn(names, r.Field, lang)
	word := func(v string) string {
		if r.Field == "processKey" || r.Field == "caseType" {
			return firstNonEmpty(names[v], v)
		}
		if strings.HasPrefix(r.Field, "org.") || strings.HasPrefix(r.Field, "data.") || r.Field == "stage" {
			end := "|" + r.Field + ":" + v
			var found []string
			for k, w := range names {
				if strings.HasSuffix(k, end) && !slices.Contains(found, w) {
					found = append(found, w)
				}
			}
			if len(found) > 0 {
				slices.Sort(found)
				return strings.Join(found, " / ")
			}
			if n := names["org:"+v]; n != "" {
				return n
			}
		}
		return printGroup(r.Field, v, lang)
	}
	switch r.Op {
	case "in":
		vs := strings.Split(r.Value, ",")
		for i := range vs {
			vs[i] = word(strings.TrimSpace(vs[i]))
		}
		return field + ": " + strings.Join(vs, ", ")
	case "gte", "gt":
		return field + " " + say(lang, "from") + " " + boundText(r.Value, names.boundMoney(process, r.Field), lang)
	case "lte", "lt":
		return field + " " + say(lang, "up to") + " " + boundText(r.Value, names.boundMoney(process, r.Field), lang)
	case "contains":
		return field + " " + say(lang, "contains") + " " + r.Value
	case OpGroup:
		return field + ": " + printGroup(r.Field, r.Value, lang)
	case "ne":
		return field + " ≠ " + word(r.Value)
	case "empty", "filled":
		return field + ": " + say(lang, map[string]string{"empty": "Not filled in", "filled": "Yes"}[r.Op])
	}
	return field + ": " + word(r.Value)
}

func boundText(v string, money bool, lang string) string {
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		return report.Cell(writeNumber(n, nil, false, money, lang))
	}
	return printGroup("", v, lang)
}

var slotRe = regexp.MustCompile(`\{\{\s*([\w.-]+)\s*\}\}`)

// fillText puts the values of the page into the text of a panel: the period,
// the filters, today, and figures of its panels (fig.<panel>.<figure>).
func (s *Service) fillText(ctx context.Context, by Actor, d *store.Dashboard, text string, f DashFilter, period, lang string, names dashNames) string {
	panels := map[string]*PanelOut{}
	return slotRe.ReplaceAllStringFunc(text, func(m string) string {
		key := slotRe.FindStringSubmatch(m)[1]
		switch key {
		case "period":
			return period
		case "today":
			return printDate(s.Now(), lang, false)
		case "filters":
			var out []string
			for _, r := range f.Where {
				out = append(out, names.ruleText(r, f.Process, lang))
			}
			return firstNonEmpty(strings.Join(out, ", "), say(lang, "All"))
		case "caseType":
			return firstNonEmpty(names[f.Process], say(lang, "All"))
		}
		p := strings.Split(key, ".")
		if len(p) != 3 || p[0] != "fig" {
			return ""
		}
		i := slices.IndexFunc(d.Widgets, func(w store.Widget) bool { return w.ID == p[1] && w.Type == "figures" })
		if i < 0 {
			return "—"
		}
		w := d.Widgets[i]
		if panels[w.ID] == nil {
			x, err := s.Panel(ctx, by, w, f)
			if err != nil {
				return "—"
			}
			panels[w.ID] = x
		}
		no := measureNo(w.Measures, p[2])
		if n, err := strconv.Atoi(p[2]); no < 0 && err == nil {
			no = n
		}
		x := panels[w.ID]
		for k, c := range x.Result.Cols {
			if c.Measure == no && k < len(x.Table.Rows) {
				return firstNonEmpty(report.Cell(x.Table.Rows[k][1]), "—")
			}
		}
		return "—"
	})
}
