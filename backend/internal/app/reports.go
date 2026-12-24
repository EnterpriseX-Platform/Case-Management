package app

// Scheduled dashboard reports: on the chosen day and time the scheduler
// works out every panel as the dashboard's owner would see it and e-mails a
// plain summary with a link to the live dashboard, with the dashboard as PDF
// and its tables as Excel attached when the report asks for them. Report
// templates (exports.go) are scheduled the same way.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/mail"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/logql"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

var reRel = regexp.MustCompile(`^now(?:([+-])(\d+)([smhdwMy]))?(?:/([smhdwMyf]))?$`)

// resolveRel turns "now-7d" (or an RFC 3339 time) into a time.
func resolveRel(s string, now time.Time) time.Time {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	m := reRel.FindStringSubmatch(s)
	if m == nil {
		return now
	}
	d := now
	n, _ := strconv.Atoi(m[2])
	if m[1] == "-" {
		n = -n
	}
	switch m[3] {
	case "s":
		d = d.Add(time.Duration(n) * time.Second)
	case "m":
		d = d.Add(time.Duration(n) * time.Minute)
	case "h":
		d = d.Add(time.Duration(n) * time.Hour)
	case "d":
		d = d.AddDate(0, 0, n)
	case "w":
		d = d.AddDate(0, 0, 7*n)
	case "M":
		d = d.AddDate(0, n, 0)
	case "y":
		d = d.AddDate(n, 0, 0)
	}
	// to the start of the unit
	day := func(y int, mo time.Month, dd int) time.Time { return time.Date(y, mo, dd, 0, 0, 0, 0, d.Location()) }
	switch m[4] {
	case "h":
		return time.Date(d.Year(), d.Month(), d.Day(), d.Hour(), 0, 0, 0, d.Location())
	case "d":
		return day(d.Year(), d.Month(), d.Day())
	case "w":
		return day(d.Year(), d.Month(), d.Day()-(int(d.Weekday())+6)%7)
	case "M":
		return day(d.Year(), d.Month(), 1)
	case "y":
		return day(d.Year(), 1, 1)
	case "f": // the Thai government's budget year starts on 1 October
		if d.Month() >= time.October {
			return day(d.Year(), time.October, 1)
		}
		return day(d.Year()-1, time.October, 1)
	}
	return d
}

// lastSlot is the most recent scheduled moment at or before now.
func lastSlot(r *store.Report, now time.Time) time.Time {
	hh, mm := 8, 0
	if p := strings.Split(r.At, ":"); len(p) == 2 {
		hh, _ = strconv.Atoi(p[0])
		mm, _ = strconv.Atoi(p[1])
	}
	at := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, now.Location())
	}
	switch r.Every {
	case "weekly":
		d := at(now)
		for d.After(now) || int(d.Weekday()) != r.Weekday {
			d = at(d.AddDate(0, 0, -1))
		}
		return d
	case "monthly":
		day := r.Day
		if day < 1 || day > 28 {
			day = 1
		}
		d := time.Date(now.Year(), now.Month(), day, hh, mm, 0, 0, now.Location())
		if d.After(now) {
			d = d.AddDate(0, -1, 0)
		}
		return d
	}
	d := at(now)
	if d.After(now) {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

func validReport(r *store.Report) error {
	if r == nil || !r.Enabled {
		return nil
	}
	if r.Every != "daily" && r.Every != "weekly" && r.Every != "monthly" {
		return invalid("report: choose daily, weekly or monthly")
	}
	if r.At != "" && !regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`).MatchString(r.At) {
		return invalid("report: time must be HH:MM")
	}
	if len(r.Emails) == 0 {
		return invalid("report: add at least one e-mail address")
	}
	for _, f := range r.Formats {
		if f != "pdf" && f != "xlsx" && f != "docx" {
			return invalid("report: attachments are pdf, docx or xlsx")
		}
	}
	for _, e := range r.Emails {
		if _, err := mail.ParseAddress(e); err != nil {
			return invalid("report: %q is not an e-mail address", e)
		}
	}
	return nil
}

func (s *Service) ownerActor(ctx context.Context, uid string) Actor {
	a := Actor{ID: uid}
	if u, err := s.S.GetUser(ctx, uid); err == nil && u != nil {
		a.Roles = u.Roles
		a.Name = u.Name
	}
	return s.ExpandActor(ctx, a)
}

// RunReports sends reports whose time has come. The scheduler calls it every minute.
func (s *Service) RunReports(ctx context.Context) (int, error) {
	if rest, err := s.resting(ctx); rest {
		return 0, err
	}
	ds, err := s.S.ListDashboards(ctx)
	if err != nil {
		return 0, err
	}
	now := s.Now()
	n := 0
	for _, d := range ds {
		r := d.Report
		if r == nil || !r.Enabled || len(r.Emails) == 0 {
			continue
		}
		slot := lastSlot(r, now)
		if r.LastSent != nil && !r.LastSent.Before(slot) {
			continue
		}
		if r.LastSent == nil && now.Sub(slot) > time.Hour {
			// first run after enabling: wait for the next slot instead of sending late
			s.reportSent(ctx, d.ID, now)
			continue
		}
		if err := s.sendReport(ctx, d); err != nil {
			s.writeLog(ctx, "report.failed", fmt.Sprintf("Report %s failed: %v", d.Name, err), map[string]any{"dashboard": d.Name})
			continue
		}
		s.reportSent(ctx, d.ID, now)
		n++
	}
	return n + s.runTemplateSchedules(ctx), nil
}

// reportSent notes when a report went out on the dashboard as it is now:
// somebody may have saved it while the report was made.
func (s *Service) reportSent(ctx context.Context, dashID string, at time.Time) {
	if err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.LockDoc(ctx, "dashboard", dashID); err != nil {
			return err
		}
		d, err := s.findDashboard(ctx, dashID)
		if err != nil || d.Report == nil {
			return err
		}
		d.Report.LastSent = &at
		return s.S.PutDashboard(ctx, d)
	}); err != nil && !isNotFound(err) {
		slog.Error("report sent", "dashboard", dashID, "err", err)
	}
}

// SendReportNow e-mails a dashboard's report immediately.
func (s *Service) SendReportNow(ctx context.Context, by Actor, dashID string) error {
	d, err := s.Dashboard(ctx, by, dashID)
	if err != nil {
		return err
	}
	if d.Owner != by.ID && !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	if d.Report == nil || len(d.Report.Emails) == 0 {
		return invalid("add e-mail addresses to the report first")
	}
	return s.sendReport(ctx, d)
}

func fmtNum(v float64) string {
	if math.IsNaN(v) {
		return "-"
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// reportApp is the app a scheduled report belongs to: the one it was set up
// in, else the only one that has the dashboard.
func (s *Service) reportApp(ctx context.Context, r *store.Report, dashID string) string {
	if in := engine.AppOf(ctx); in != "" {
		return in
	}
	if r != nil && r.App != "" {
		return r.App
	}
	var in []string
	for key, la := range s.liveApps(ctx) {
		if slices.ContainsFunc(la.content.Dashboards, func(d store.Dashboard) bool { return d.ID == dashID }) {
			in = append(in, key)
		}
	}
	if len(in) == 1 {
		return in[0]
	}
	return ""
}

func (s *Service) sendReport(ctx context.Context, d *store.Dashboard) error {
	ctx = engine.WithApp(ctx, s.reportApp(ctx, d.Report, d.ID))
	if langOf(ctx) == "" { // sent by the clock: in the language of the office
		ctx = WithLang(ctx, "th")
	}
	d = d.In(langOf(ctx))
	// the figures in the mail leave the system like a table; without that right
	// only the link goes out, with the files the owner may make
	var body string
	err := s.needForFigures(ctx, s.ownerActor(ctx, d.Owner), d, DashExportInput{}, RightExport)
	switch {
	case err == nil:
		body, err = s.ReportText(ctx, d)
	case errors.Is(err, ErrForbidden) && len(d.Report.Formats) > 0:
		body, err = d.Name+"\n"+s.dashboardLink(ctx, d), nil
	}
	if err != nil {
		return err
	}
	subject := d.Report.Subject
	if subject == "" {
		subject = "Dashboard report: " + d.Name
	}
	files, err := s.reportFiles(ctx, d)
	if err != nil {
		return err
	}
	if err := s.queueMail(ctx, d.Report.Emails, subject, body, files); err != nil {
		return err
	}
	s.writeLog(ctx, "report.sent", fmt.Sprintf("Report %s sent to %d recipients", d.Name, len(d.Report.Emails)), map[string]any{"dashboard": d.Name})
	return nil
}

// dashboardLink is the line with the address of a dashboard, when there is one.
func (s *Service) dashboardLink(ctx context.Context, d *store.Dashboard) string {
	if webBase() != "" {
		return s.webURL(ctx, appLink(engine.AppOf(ctx), "/dashboards/"+d.ID)) + "\n"
	}
	return ""
}

// ReportText renders the dashboard as text, as its owner sees it.
func (s *Service) ReportText(ctx context.Context, d *store.Dashboard) (string, error) {
	by := s.ownerActor(ctx, d.Owner)
	now := s.Now()
	from, to, f := dashWindow(d.From, d.To, d.Days, now)
	f.Process, f.Where = d.Process, slices.Concat(d.Where, FirstChoices(d))
	lang, names := langOf(ctx), s.processNames(ctx)
	d = d.In(lang)
	vars := map[string]string{}
	for _, v := range d.Variables {
		switch {
		case len(v.Default) > 0:
			vars[v.Name] = strings.Join(v.Default, "|")
		case v.IncludeAll || v.Type == "query":
			vars[v.Name] = ".*"
		case len(v.Options) > 0:
			vars[v.Name] = v.Options[0]
		default:
			vars[v.Name] = ""
		}
	}
	sub := func(q string) string {
		for k, v := range vars {
			q = strings.ReplaceAll(q, "${"+k+"}", v)
			q = regexp.MustCompile(`\$`+regexp.QuoteMeta(k)+`\b`).ReplaceAllString(q, v)
		}
		return q
	}
	var b strings.Builder
	period := printPeriod(from, to, lang)
	fmt.Fprintf(&b, "%s\n%s\n%s", d.Name, period, s.dashboardLink(ctx, d))
	ws := append([]store.Widget(nil), d.Widgets...)
	sort.SliceStable(ws, func(i, j int) bool {
		pi, pj := ws[i].Pos, ws[j].Pos
		if pi == nil || pj == nil {
			return false
		}
		return pi.Y < pj.Y || (pi.Y == pj.Y && pi.X < pj.X)
	})
	for _, w := range ws {
		title := sub(w.Title)
		if w.Row {
			fmt.Fprintf(&b, "\n== %s ==\n", title)
			continue
		}
		fmt.Fprintf(&b, "\n%s\n%s\n", title, strings.Repeat("-", len([]rune(title))))
		switch w.Type {
		case "text":
			b.WriteString(report.RichPlain(s.fillText(ctx, by, d, w.Text, f, period, lang, names)) + "\n")
		case "query":
			reduce := "last"
			if r, ok := w.Options["reduce"].(string); ok && r != "" {
				reduce = r
			}
			for _, q := range w.Queries {
				if q.Hide || q.Expr == "" {
					continue
				}
				res, err := s.QueryLogs(ctx, by, LogRequest{Source: q.Source, Query: sub(q.Expr), From: from, To: to, Limit: 5})
				if err != nil {
					fmt.Fprintf(&b, "  (could not run: %v)\n", err)
					continue
				}
				if res.Kind == "logs" {
					fmt.Fprintf(&b, "  %d lines\n", res.Matched)
					for _, r := range res.Rows {
						fmt.Fprintf(&b, "  %s  %s\n", r.At.Format("02 Jan 15:04"), r.Line)
					}
					continue
				}
				for _, se := range res.Series {
					name := seriesLabel(se.Labels, q.Legend)
					fmt.Fprintf(&b, "  %-40s %s\n", name, fmtNum(reducePoints(reduce, se.Points)))
				}
				if len(res.Series) == 0 {
					b.WriteString("  no data\n")
				}
			}
		default:
			p, err := s.Panel(ctx, by, w, f)
			if err != nil {
				fmt.Fprintf(&b, "  (%s: %v)\n", say(lang, "Could not run"), err)
				continue
			}
			rows := p.Table.Rows
			line := func(row []any) {
				cells := make([]string, len(row))
				for j, c := range row {
					cells[j] = report.Cell(c)
				}
				b.WriteString("  " + strings.Join(cells, " | ") + "\n")
			}
			b.WriteString("  " + strings.Join(p.Table.Columns, " | ") + "\n")
			for _, row := range rows[:min(10, len(rows))] {
				line(row)
			}
			if n := len(rows) - 10; n > 0 {
				fmt.Fprintf(&b, "  … %s: %d\n", say(lang, "more rows"), n)
			}
			if p.Table.Totals != nil {
				line(p.Table.Totals)
			}
		}
	}
	return b.String(), nil
}

func reducePoints(fn string, pts []logql.Point) float64 { return reduce(fn, pts) }

func seriesLabel(ls map[string]string, legend string) string {
	if legend != "" {
		return regexp.MustCompile(`\{\{\s*(\w+)\s*\}\}`).ReplaceAllStringFunc(legend, func(m string) string {
			return ls[strings.Trim(m, "{} ")]
		})
	}
	if len(ls) == 0 {
		return "value"
	}
	ks := make([]string, 0, len(ls))
	for k := range ls {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	parts := make([]string, len(ks))
	for i, k := range ks {
		parts[i] = k + "=" + ls[k]
	}
	return strings.Join(parts, ", ")
}
