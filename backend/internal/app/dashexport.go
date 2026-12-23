package app

// Dashboard export: every panel worked out on the server as the viewer (or,
// for a scheduled report, the owner) sees it, printed to PDF with charts
// drawn from the same numbers the screen plots, and table panels to Excel.

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/report"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// DashExportInput is the state of the dashboard on screen.
type DashExportInput struct {
	From    string            // relative or RFC 3339; "" = the dashboard's
	To      string            //
	Vars    map[string]string // variable values; missing = defaults
	Panel   string            // one panel id (Excel)
	Process string            // case type chosen on screen ("" = the dashboard's)
}

type dashSection struct {
	Title string
	Row   bool
	Text  string
	Table *report.Table
	Chart *report.Chart
	Err   string
	Note  string
}

type dashRender struct {
	Name     string
	From, To time.Time
	Vars     []string // "label: value" for print
	Sections []dashSection
}

func varSubst(vars map[string]string) func(string) string {
	return func(q string) string {
		for k, v := range vars {
			q = strings.ReplaceAll(q, "${"+k+"}", v)
			q = regexp.MustCompile(`\$`+regexp.QuoteMeta(k)+`\b`).ReplaceAllString(q, v)
		}
		return q
	}
}

var lastDays = regexp.MustCompile(`^now-(\d+)d$`)

// dashWindow is the period somebody chose for a dashboard. "The last 30 days"
// are whole days, today among them, on the screen as in a file or a mail.
func dashWindow(from, to string, days int, now time.Time) (time.Time, time.Time, DashFilter) {
	if from == "" {
		if days <= 0 {
			days = 30
		}
		from = fmt.Sprintf("now-%dd", days)
	}
	a, b := resolveRel(from, now), now
	if to != "" {
		b = resolveRel(to, now)
	}
	if m := lastDays.FindStringSubmatch(from); m != nil && (to == "" || to == "now") {
		if n, _ := strconv.Atoi(m[1]); n > 0 {
			return a, b, DashFilter{Days: n}
		}
	}
	return a, b, DashFilter{From: &a, To: &b}
}

func (s *Service) renderDashboard(ctx context.Context, by Actor, d *store.Dashboard, in DashExportInput) *dashRender {
	now := s.Now()
	from, to, f := dashWindow(firstNonEmpty(in.From, d.From), firstNonEmpty(in.To, d.To), d.Days, now)
	f.Process, f.Where = firstNonEmpty(in.Process, d.Process), d.Where
	out := &dashRender{Name: d.Name, From: from, To: to}
	if f.Days > 0 && slices.ContainsFunc(d.Widgets, func(w store.Widget) bool { return w.Type != "query" && w.Type != "text" }) {
		out.From, _ = f.period(now) // whole days, as the figures count them
	}
	vars := map[string]string{}
	for _, v := range d.Variables {
		val, set := in.Vars[v.Name]
		switch {
		case set:
		case len(v.Default) > 0:
			val = strings.Join(v.Default, "|")
		case v.IncludeAll || v.Type == "query":
			val = ".*"
		case len(v.Options) > 0:
			val = v.Options[0]
		}
		vars[v.Name] = val
		if !v.Hidden {
			shown := val
			if shown == ".*" {
				shown = "All"
			}
			out.Vars = append(out.Vars, firstNonEmpty(v.Label, v.Name)+": "+strings.ReplaceAll(shown, "|", ", "))
		}
	}
	sub := varSubst(vars)
	ws := append([]store.Widget(nil), d.Widgets...)
	sort.SliceStable(ws, func(i, j int) bool {
		pi, pj := ws[i].Pos, ws[j].Pos
		if pi == nil || pj == nil {
			return false
		}
		return pi.Y < pj.Y || (pi.Y == pj.Y && pi.X < pj.X)
	})
	for _, w := range ws {
		if in.Panel != "" && w.ID != in.Panel {
			continue
		}
		sec := dashSection{Title: sub(w.Title), Row: w.Row}
		if w.Row {
			out.Sections = append(out.Sections, sec)
			continue
		}
		switch w.Type {
		case "text":
			sec.Text = w.Text
		case "query":
			s.renderQueryPanel(ctx, by, w, sub, from, to, &sec)
		default:
			res, err := s.Query(ctx, by, w, f)
			if err != nil {
				sec.Err = err.Error()
				break
			}
			res = res.Plain().forPrint(w)
			sec.Table, sec.Note = &report.Table{Columns: res.Columns, Rows: res.Rows}, res.Note
			if w.Type == "chart" && w.Chart != "table" && len(res.Columns) > 1 && len(res.Rows) > 0 {
				ch := &report.Chart{Kind: "bars"}
				if w.Chart == "lines" {
					ch.Kind = "lines"
				}
				for _, r := range res.Rows {
					ch.Labels = append(ch.Labels, report.Cell(r[0]))
				}
				for j := 1; j < len(res.Columns); j++ {
					se := report.Series{Name: res.Columns[j]}
					for _, r := range res.Rows {
						v, ok := numVal(r[j])
						if !ok {
							v = math.NaN()
						}
						se.Values = append(se.Values, v)
					}
					ch.Series = append(ch.Series, se)
				}
				sec.Chart = ch
			}
		}
		out.Sections = append(out.Sections, sec)
	}
	return out
}

// forPrint puts what the screen shows by drawing into words: a percentage in
// its heading, the target of a key figure in a column, budget years in the
// Buddhist era.
func (r *Result) forPrint(w store.Widget) *Result {
	out := &Result{Columns: slices.Clone(r.Columns), Note: r.Note, Total: r.Total, Cols: r.Cols, Skipped: r.Skipped}
	if w.SplitBy != "" {
		for i := 1; i < len(out.Columns); i++ {
			out.Columns[i] = timeWords(w.SplitBy, out.Columns[i])
		}
	}
	goals := w.Type == "figures" && slices.ContainsFunc(r.Cols, func(c Column) bool { return c.Goal != nil })
	if goals {
		out.Columns = append(out.Columns, "Target")
	}
	for i := range r.Cols {
		if w.Type != "figures" && r.Cols[i].Format == "percent" && w.SplitBy == "" && i+1 < len(out.Columns) {
			out.Columns[i+1] += " (%)"
		}
	}
	for i, row := range r.Rows {
		row = slices.Clone(row)
		if w.Type == "figures" && i < len(r.Cols) {
			if r.Cols[i].Format == "percent" {
				row[0] = fmt.Sprint(row[0], " (%)")
			}
			if goals {
				row = append(row, r.Cols[i].Goal)
			}
		} else if k, ok := row[0].(string); ok && w.Type != "cases" && w.Type != "work" {
			row[0] = timeWords(w.GroupBy, k)
		}
		if w.Type == "cases" {
			for j, c := range r.Columns {
				if y, ok := row[j].(string); ok && c == caseColumns["fiscalYear"] {
					row[j] = timeWords("fiscalYear", y)
				}
			}
		}
		out.Rows = append(out.Rows, row)
	}
	if note := out.skippedText(); note != "" {
		out.Note = strings.TrimSpace(out.Note + " " + note)
	}
	return out
}

func (r *Result) skippedText() string {
	var parts []string
	for _, x := range r.Skipped {
		parts = append(parts, x.Field+" ("+x.Type+")")
	}
	if len(parts) == 0 {
		return ""
	}
	return "Page filter not used for: " + strings.Join(parts, ", ")
}

func (s *Service) renderQueryPanel(ctx context.Context, by Actor, w store.Widget, sub func(string) string, from, to time.Time, sec *dashSection) {
	reduceFn := "last"
	if r, ok := w.Options["reduce"].(string); ok && r != "" {
		reduceFn = r
	}
	table := &report.Table{Columns: []string{"Series", "Value"}}
	ch := &report.Chart{Kind: "lines"}
	if w.Viz == "bar" || w.Viz == "bargauge" || w.Viz == "histogram" {
		ch.Kind = "bars"
	}
	times := map[int64]bool{}
	type ser struct {
		name string
		pts  map[int64]float64
	}
	var sers []ser
	for _, q := range w.Queries {
		if q.Hide || q.Expr == "" {
			continue
		}
		limit := 5
		if w.Viz == "logs" || w.Viz == "table" {
			limit = 200
		}
		res, err := s.QueryLogs(ctx, by, LogRequest{Source: q.Source, Query: sub(q.Expr), From: from, To: to, Limit: limit})
		if err != nil {
			sec.Err = err.Error()
			return
		}
		if res.Kind == "logs" {
			table.Columns = []string{"Time", "Line"}
			for _, r := range res.Rows {
				table.Rows = append(table.Rows, []any{r.At, r.Line})
			}
			continue
		}
		for _, se := range res.Series {
			name := seriesLabel(se.Labels, q.Legend)
			table.Rows = append(table.Rows, []any{name, reducePoints(reduceFn, se.Points)})
			m := map[int64]float64{}
			for _, p := range se.Points {
				m[p.T] = p.V
				times[p.T] = true
			}
			sers = append(sers, ser{name, m})
		}
	}
	sec.Table = table
	switch w.Viz {
	case "stat", "gauge", "table", "logs", "text":
		return
	}
	if len(times) > 1 && len(sers) > 0 && len(sers) <= 12 {
		ts := make([]int64, 0, len(times))
		for t := range times {
			ts = append(ts, t)
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
		layout := "02 Jan 15:04"
		if to.Sub(from) > 72*time.Hour {
			layout = "02 Jan"
		}
		for _, t := range ts {
			ch.Labels = append(ch.Labels, time.UnixMilli(t).In(from.Location()).Format(layout))
		}
		for _, se := range sers {
			rs := report.Series{Name: se.name}
			for _, t := range ts {
				v, ok := se.pts[t]
				if !ok {
					v = math.NaN()
				}
				rs.Values = append(rs.Values, v)
			}
			ch.Series = append(ch.Series, rs)
		}
		sec.Chart = ch
	} else if len(sers) > 1 && w.Viz != "timeseries" {
		ch.Kind = "bars"
		rs := report.Series{Name: "Value"}
		for _, r := range table.Rows {
			ch.Labels = append(ch.Labels, report.Cell(r[0]))
			v, _ := numVal(r[1])
			rs.Values = append(rs.Values, v)
		}
		ch.Series = []report.Series{rs}
		sec.Chart = ch
	}
}

func (r *dashRender) pdf(now time.Time) ([]byte, error) {
	d, err := report.NewDoc(true, r.Name+" · "+now.Format("2 Jan 2006 15:04"))
	if err != nil {
		return nil, err
	}
	d.Title(r.Name)
	d.Subtitle(strings.Join(append([]string{r.From.Format("2 Jan 2006 15:04") + " to " + r.To.Format("2 Jan 2006 15:04")}, r.Vars...), " · "))
	for _, sec := range r.Sections {
		switch {
		case sec.Row:
			d.Heading(sec.Title)
		case sec.Err != "":
			d.Heading(sec.Title)
			d.Text("Could not run: " + sec.Err)
		case sec.Text != "":
			d.Heading(sec.Title)
			d.Text(sec.Text)
		default:
			titled := false
			if sec.Chart != nil {
				c := *sec.Chart
				c.Title = sec.Title
				d.Chart(c)
				titled = true
			}
			if sec.Table != nil {
				t := *sec.Table
				if !titled {
					t.Title = sec.Title
				}
				if len(t.Rows) > 500 {
					t.Rows = t.Rows[:500]
				}
				if len(t.Rows) == 0 {
					if !titled {
						d.Heading(sec.Title)
					}
					d.Text("No data")
					continue
				}
				d.Table(t)
				if sec.Note != "" {
					d.Text(sec.Note)
				}
			}
		}
	}
	return d.Bytes()
}

func (r *dashRender) xlsx() ([]byte, error) {
	var ts []report.Table
	for i, sec := range r.Sections {
		if sec.Table == nil {
			continue
		}
		t := *sec.Table
		t.Title = firstNonEmpty(sec.Title, fmt.Sprintf("Panel %d", i+1))
		ts = append(ts, t)
	}
	if len(ts) == 0 {
		return nil, invalid("this dashboard has no table data to export")
	}
	return report.XLSX(ts...)
}

// ExportDashboard renders a dashboard (or one panel) as pdf or xlsx.
func (s *Service) ExportDashboard(ctx context.Context, by Actor, dashID, format string, in DashExportInput) (*File, error) {
	d, err := s.Dashboard(ctx, by, dashID)
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, by, "export.dashboard", "dashboard", d.ID, map[string]any{"name": d.Name, "format": format, "panel": in.Panel}); err != nil {
		return nil, err
	}
	return s.dashboardFile(ctx, by, d, format, in)
}

func (s *Service) dashboardFile(ctx context.Context, by Actor, d *store.Dashboard, format string, in DashExportInput) (*File, error) {
	r := s.renderDashboard(ctx, by, d, in)
	if in.Panel != "" && len(r.Sections) == 0 {
		return nil, store.ErrNotFound
	}
	name := d.Name
	if in.Panel != "" {
		name = d.Name + " " + r.Sections[0].Title
	}
	now := s.Now()
	switch format {
	case "pdf":
		b, err := r.pdf(now)
		if err != nil {
			return nil, err
		}
		return &File{Name: fileName(name, "pdf", now), Type: TypePDF, Data: b}, nil
	case "xlsx":
		b, err := r.xlsx()
		if err != nil {
			return nil, err
		}
		return &File{Name: fileName(name, "xlsx", now), Type: TypeXLSX, Data: b}, nil
	}
	return nil, invalid("format must be pdf or xlsx")
}

// reportFiles builds a scheduled dashboard report's attachments.
func (s *Service) reportFiles(ctx context.Context, d *store.Dashboard) ([]File, error) {
	var out []File
	if d.Report == nil {
		return nil, nil
	}
	by := s.ownerActor(ctx, d.Owner)
	for _, f := range d.Report.Formats {
		file, err := s.dashboardFile(ctx, by, d, f, DashExportInput{})
		if err != nil {
			if f == "xlsx" && strings.Contains(err.Error(), "no table data") {
				continue
			}
			return nil, err
		}
		out = append(out, *file)
	}
	return out, nil
}
