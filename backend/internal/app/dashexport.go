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

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// DashExportInput is the state of the dashboard on screen.
type DashExportInput struct {
	From    string            // relative or RFC 3339; "" = the dashboard's
	To      string            //
	Vars    map[string]string // variable values; missing = defaults
	Panel   string            // one panel id (Excel)
	Process string            // case type chosen on screen ("" = the dashboard's)
	// Reader says that Where and As hold what the reader chose, also when that
	// is nothing; without it the page starts with its first values.
	Reader bool
	Where  []store.ViewRule  // the reader's filters
	As     map[string]string // panel id -> count | sum
}

type dashSection struct {
	Title string
	Row   bool
	Text  string
	Help  string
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
	Lang     string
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
	now, lang, names := s.Now(), langOf(ctx), s.processNames(ctx)
	d = d.In(lang)
	from, to, f := dashWindow(firstNonEmpty(in.From, d.From), firstNonEmpty(in.To, d.To), d.Days, now)
	if !in.Reader {
		in.Where = FirstChoices(d)
	}
	f.Process, f.Where = firstNonEmpty(in.Process, d.Process), slices.Concat(d.Where, in.Where)
	out := &dashRender{Name: d.Name, From: from, To: to, Lang: lang}
	if f.Days > 0 && slices.ContainsFunc(d.Widgets, func(w store.Widget) bool { return w.Type != "query" && w.Type != "text" }) {
		out.From, _ = f.period(now) // whole days, as the figures count them
	}
	if usesOrgs(store.Widget{}, f) {
		s.addOrgNames(ctx, names)
	}
	if f.Process != "" {
		out.Vars = append(out.Vars, say(lang, "Case type")+": "+firstNonEmpty(names[f.Process], f.Process))
	}
	for _, r := range f.Where {
		out.Vars = append(out.Vars, names.ruleText(r, f.Process, lang))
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
				shown = say(lang, "All")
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
		sec := dashSection{Title: sub(w.Title), Row: w.Row, Help: w.Help}
		if w.Row {
			out.Sections = append(out.Sections, sec)
			continue
		}
		switch w.Type {
		case "text":
			sec.Text = s.fillText(ctx, by, d, w.Text, f, printPeriod(out.From, out.To, lang), lang, names)
		case "query":
			s.renderQueryPanel(ctx, by, w, sub, from, to, &sec)
		default:
			p, err := s.Panel(ctx, by, Switched(w, in.As[w.ID]), f)
			if err != nil {
				sec.Err = err.Error()
				break
			}
			sec.Table, sec.Chart, sec.Note = &p.Table, p.Chart, p.Note
		}
		out.Sections = append(out.Sections, sec)
	}
	return out
}

func (s *Service) renderQueryPanel(ctx context.Context, by Actor, w store.Widget, sub func(string) string, from, to time.Time, sec *dashSection) {
	reduceFn := "last"
	if r, ok := w.Options["reduce"].(string); ok && r != "" {
		reduceFn = r
	}
	lang := langOf(ctx)
	table := &report.Table{Columns: []string{say(lang, "Series"), say(lang, "Value")}}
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
			table.Columns = []string{say(lang, "Time"), say(lang, "Line")}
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
		rs := report.Series{Name: say(lang, "Value")}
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
	words := func(x string) string { return say(r.Lang, x) }
	d, err := report.NewDocIn(true, r.Name+" · "+words("printed")+" "+printDate(now, r.Lang, true), words)
	if err != nil {
		return nil, err
	}
	d.Title(r.Name)
	d.Subtitle(strings.Join(append([]string{printPeriod(r.From, r.To, r.Lang)}, r.Vars...), " · "))
	for _, sec := range r.Sections {
		switch {
		case sec.Row:
			d.Heading(sec.Title)
			continue
		case sec.Err != "":
			d.Heading(sec.Title)
			d.Text(words("Could not run") + ": " + sec.Err)
			continue
		case sec.Text != "":
			if sec.Title != "" {
				d.Heading(sec.Title)
			}
			d.Rich(sec.Text)
			continue
		}
		c := sec.Chart
		if c != nil {
			d.Keep(300) // the drawing stays with its heading
		}
		d.Heading(sec.Title)
		if sec.Help != "" {
			d.Small(sec.Help)
		}
		if c != nil {
			d.Chart(*c)
		}
		if sec.Table == nil {
			continue
		}
		if t := *sec.Table; len(t.Rows) == 0 {
			d.Text(words("No data"))
		} else {
			t.Title = ""
			if n := len(t.Rows); n > 500 {
				t.Rows = t.Rows[:500]
				sec.Note = strings.TrimSpace(fmt.Sprintf("%s: %d %s", words("more rows"), n-500, sec.Note))
			}
			d.Table(t)
		}
		if sec.Note != "" {
			d.Small(sec.Note)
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
		t.Title = firstNonEmpty(sec.Title, fmt.Sprintf("%s %d", say(r.Lang, "Panel"), i+1))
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
	if err := readerRules(d, in.Where); err != nil {
		return nil, err
	}
	data := map[string]any{"name": d.Name, "format": format, "panel": in.Panel}
	if len(in.Where) > 0 {
		data["filter"] = in.Where
	}
	if err := s.audit(ctx, by, "export.dashboard", "dashboard", d.ID, data); err != nil {
		return nil, err
	}
	return s.dashboardFile(ctx, by, d, format, in)
}

func (s *Service) dashboardFile(ctx context.Context, by Actor, d *store.Dashboard, format string, in DashExportInput) (*File, error) {
	if err := s.needForFigures(ctx, by, d, in, rightOf(format)); err != nil {
		return nil, err
	}
	r := s.renderDashboard(ctx, by, d, in)
	if in.Panel != "" && len(r.Sections) == 0 {
		return nil, store.ErrNotFound
	}
	name := r.Name
	if in.Panel != "" {
		name = r.Name + " " + r.Sections[0].Title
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
