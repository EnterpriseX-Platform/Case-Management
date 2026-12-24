package app

// Time in dashboards: which date of a case a period applies to, and groups by
// day, week, month, quarter or budget year of any date.

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type getter = func(string) any

// budgetYear is the Thai government's budget year of a day: it starts on
// 1 October of the calendar year before.
func budgetYear(t time.Time) int {
	if t.Month() >= time.October {
		return t.Year() + 1
	}
	return t.Year()
}

// bucket names the day, week, month, quarter or budget year a time falls in.
// Quarters are those of the budget year: the first starts in October.
func bucket(t time.Time, unit string) string {
	switch unit {
	case "week":
		y, w := t.ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	case "month":
		return t.Format("2006-01")
	case "quarter":
		return fmt.Sprintf("%d-Q%d", budgetYear(t), (int(t.Month())+2)%12/3+1)
	case "fiscalYear":
		return strconv.Itoa(budgetYear(t))
	}
	return t.Format(time.DateOnly)
}

// bucketStart is the first day of a bucket.
func bucketStart(key, unit string) (time.Time, bool) {
	var y, n int
	var err error
	day := func(m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	switch unit {
	case "week":
		_, err = fmt.Sscanf(key, "%d-W%d", &y, &n)
		first := day(time.January, 4) // always in week 1
		return first.AddDate(0, 0, (n-1)*7-(int(first.Weekday())+6)%7), err == nil
	case "month":
		t, err := time.Parse("2006-01", key)
		return t, err == nil
	case "quarter":
		_, err = fmt.Sscanf(key, "%d-Q%d", &y, &n)
		return day(time.October, 1).AddDate(-1, (n-1)*3, 0), err == nil
	case "fiscalYear":
		y, err = strconv.Atoi(key)
		return day(time.October, 1).AddDate(-1, 0, 0), err == nil
	}
	t, err := time.Parse(time.DateOnly, key)
	return t, err == nil
}

// moveBucket is the bucket n units later.
func moveBucket(key, unit string, n int) string {
	t, ok := bucketStart(key, unit)
	if !ok {
		return key
	}
	switch unit {
	case "week":
		t = t.AddDate(0, 0, 7*n)
	case "month":
		t = t.AddDate(0, n, 0)
	case "quarter":
		t = t.AddDate(0, 3*n, 0)
	case "fiscalYear":
		t = t.AddDate(n, 0, 0)
	default:
		t = t.AddDate(0, 0, n)
	}
	return bucket(t, unit)
}

// bucketsBetween is how many units later b is than a.
func bucketsBetween(a, b time.Time, unit string) int {
	x, _ := bucketStart(bucket(a, unit), unit)
	y, _ := bucketStart(bucket(b, unit), unit)
	months := (y.Year()-x.Year())*12 + int(y.Month()) - int(x.Month())
	switch unit {
	case "week":
		return int(y.Sub(x).Hours()) / (24 * 7)
	case "month":
		return months
	case "quarter":
		return months / 3
	case "fiscalYear":
		return months / 12
	}
	return int(y.Sub(x).Hours()) / 24
}

// everyPeriod adds the days, weeks or months without anything between the
// first and the last one, so a quiet month shows as zero and not as a jump.
func everyPeriod(keys []string, unit string) []string {
	if len(keys) < 2 {
		return keys
	}
	last := keys[len(keys)-1]
	var out []string
	for k := keys[0]; len(out) < 4000; k = moveBucket(k, unit, 1) {
		out = append(out, k)
		if k >= last {
			return out
		}
	}
	return keys
}

var units = []string{"day", "week", "month", "quarter", "fiscalYear"}

var unitWords = map[string]string{"day": "day", "week": "week", "month": "month", "quarter": "quarter", "fiscalYear": "budget year"}

// timeWords writes a quarter or budget year for print, in the Buddhist era.
func timeWords(field, key string) string {
	_, unit := timeField(field)
	if unit != "quarter" && unit != "fiscalYear" {
		return key
	}
	y, q, _ := strings.Cut(key, "-")
	n, err := strconv.Atoi(y)
	if err != nil {
		return key
	}
	if q != "" {
		return fmt.Sprintf("%s/%d", q, n+543)
	}
	return strconv.Itoa(n + 543)
}

// timeField takes a group such as "created.month", "data.paidOn|quarter" or
// "fiscalYear" (the budget year of the case) apart; unit is "" when it is no
// place on a timeline.
func timeField(field string) (date, unit string) {
	if field == "fiscalYear" {
		return field, field
	}
	if d, u, ok := strings.Cut(field, "|"); ok && slices.Contains(units, u) {
		return d, u
	}
	if d, u, ok := strings.Cut(field, "."); ok && (d == "created" || d == "closed") && slices.Contains(units, u) {
		return d, u
	}
	return field, ""
}

// dateOf reads a date of the case data. A day without a time is that day
// where the server is.
func dateOf(v any) (time.Time, bool) {
	s, _ := v.(string)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(time.Local), true
	}
	if !isDay(s) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(time.DateOnly, s[:10], time.Local)
	return t, err == nil
}

// lastOf is the end of a period. One such as "last month" ends where the next
// one starts: midnight itself, and so a date of that day, is no longer in it.
func lastOf(to time.Time) time.Time {
	if to.Equal(startOfDay(to)) {
		return to.Add(-time.Nanosecond)
	}
	return to
}

func spanOf(from, to time.Time) func(time.Time) bool {
	until := lastOf(to)
	return func(t time.Time) bool { return !t.Before(from) && !t.After(until) }
}

// inPeriod reports whether one date of a case lies in a period.
func inPeriod(c *store.Case, get getter, date string, from, to time.Time) bool {
	until := lastOf(to)
	in := spanOf(from, to)
	switch date {
	case "any":
		return true
	case "open": // at the end of the period
		return (c.Status == "running" || c.IsClosed()) && c.OpenAt(to)
	case "closed":
		return c.ClosedIn(in) != nil
	case "created":
		return in(c.CreatedAt)
	}
	t, ok := dateOf(get(date))
	return ok && !t.Before(startOfDay(from)) && !t.After(until)
}

func startOfDay(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// statusSays tells whether rules keep only running or only closed cases.
func statusSays(rules []store.ViewRule) string {
	for _, r := range rules {
		if r.Field != "status" || r.Op != "eq" && r.Op != "in" || r.Value == "" {
			continue
		}
		open, closed := false, false
		for _, v := range strings.Split(r.Value, ",") {
			switch strings.TrimSpace(v) {
			case "running":
				open = true
			case "completed", "cancelled":
				closed = true
			default:
				open, closed = true, true
			}
		}
		if open != closed {
			return map[bool]string{true: "open", false: "closed"}[open]
		}
	}
	return ""
}

func withoutRunning(rules []store.ViewRule) []store.ViewRule {
	return slices.DeleteFunc(slices.Clone(rules), func(r store.ViewRule) bool { return statusSays([]store.ViewRule{r}) == "open" })
}

// periodDate is the date the period applies to for a measure. Where nobody
// chose one it follows what is counted: a timeline its own date, closed cases
// the day they were closed, running ones whether they are open, everything
// else the day it was opened.
func periodDate(w store.Widget, m store.Measure, page []store.ViewRule) string {
	if d := firstNonEmpty(m.DateField, w.DateField); d != "" {
		return d
	}
	if d, unit := timeField(firstNonEmpty(m.GroupBy, w.GroupBy)); unit != "" && d != "fiscalYear" {
		return d
	}
	if d := statusSays(slices.Concat(m.Where, w.Where, page)); d != "" {
		return d
	}
	switch m.Field {
	case "cycleDays", "cycleHours":
		return "closed"
	case "ageDays", "ageHours":
		return "open"
	}
	return "created"
}

// earlier is the period to compare with, and the name of its figures.
func earlier(w store.Widget, from, to time.Time) (time.Time, time.Time, string) {
	if w.CompareTo == "year" {
		return from.AddDate(-1, 0, 0), to.AddDate(-1, 0, 0).Add(-time.Nanosecond), "A year before"
	}
	length := to.Sub(from)
	before := from.Add(-length)
	if days := int((length + 24*time.Hour - 1) / (24 * time.Hour)); days > 1 { // whole days, so a day is not cut in two
		before = from.AddDate(0, 0, -days)
	}
	return before, from.Add(-time.Nanosecond), "Previous period"
}

// caseRow is a case with its fields as the person may see them.
type caseRow struct {
	c    *store.Case
	get  getter
	fits func(getter) bool // the filter, still to be asked; nil: it was
}

const inPeriodOf = "period:" // a field that says whether a date of the case is in the period

// within keeps the cases with one of the dates in a period; each then answers
// for every date whether it is. A case that was opened again counts by its
// closing as it was then, and beside that by its other dates as it is now.
func within(rows []caseRow, dates []string, from, to time.Time) []getter {
	var out []getter
	add := func(r caseRow, dates []string) {
		if !slices.ContainsFunc(dates, func(d string) bool { return inPeriod(r.c, r.get, d, from, to) }) || r.fits != nil && !r.fits(r.get) {
			return
		}
		out = append(out, func(field string) any {
			if d, ok := strings.CutPrefix(field, inPeriodOf); ok {
				return contains(dates, d) && inPeriod(r.c, r.get, d, from, to)
			}
			return r.get(field)
		})
	}
	rest := slices.DeleteFunc(slices.Clone(dates), func(d string) bool { return d == "closed" })
	for _, r := range rows {
		if r.fits == nil {
			add(r, dates)
			continue
		}
		if c := r.c.ClosedIn(spanOf(from, to)); c != nil {
			add(caseRow{c: c, get: asClosed(c, r.get), fits: r.fits}, []string{"closed"})
		}
		add(r, rest)
	}
	return out
}

// asClosed reads what belongs to a closing from the case as it was then.
func asClosed(c *store.Case, get getter) getter {
	return func(field string) any {
		d, unit := timeField(field)
		if contains([]string{"status", "cycleHours", "cycleDays"}, field) || d == "closed" && unit != "" {
			return caseField(c, field, c.UpdatedAt)
		}
		return get(field)
	}
}

// pageFilter applies the filter of a page. A rule about a field that a case
// type does not have leaves the cases of that type in; the figures then say so.
type pageFilter struct {
	rules, match []store.ViewRule
	has          map[string]map[string]bool // case type -> its fields; nil: no rule needs it
	names        dashNames
	skipped      map[string][2]string
	rows         string // the table whose rows are counted
	work         bool   // about pieces of work
	only         func(process string, get func(string) any) bool
}

func (s *Service) pageFilter(ctx context.Context, w store.Widget, f DashFilter, names dashNames) *pageFilter {
	p := &pageFilter{rules: f.Where, match: f.Match, names: names, skipped: map[string][2]string{}, rows: w.Rows, work: aboutWork(w), only: f.Only}
	if slices.ContainsFunc(f.Where, func(r store.ViewRule) bool { return strings.HasPrefix(r.Field, "data.") }) {
		p.has = s.typeFields(ctx)
	}
	return p
}

func dataField(field string) string {
	k, ok := strings.CutPrefix(field, "data.")
	if !ok {
		return ""
	}
	k, _, _ = strings.Cut(k, "|")
	k, _, _ = strings.Cut(k, ".")
	return k
}

func (p *pageFilter) ok(process string, get getter) bool {
	if !matchAll(p.match, get) || p.only != nil && !p.only(process, get) {
		return false
	}
	for _, r := range p.rules {
		if !p.work && contains(workOnly, r.Field) || p.rows != MovesRows && strings.HasPrefix(r.Field, "move.") {
			p.skipped[r.Field+"|"+process] = [2]string{firstNonEmpty(fieldWords[r.Field], r.Field), firstNonEmpty(p.names[process], process)}
			continue
		}
		if k := dataField(r.Field); k != "" && p.has[process] != nil && !p.has[process][k] && get(r.Field) == nil {
			p.skipped[r.Field+"|"+process] = [2]string{firstNonEmpty(p.names["field:"+r.Field], k), firstNonEmpty(p.names[process], process)}
			continue
		}
		if !p.holds(process, r, get) {
			return false
		}
	}
	return true
}

func (p *pageFilter) left() []SkippedFilter {
	var out []SkippedFilter
	for _, x := range p.skipped {
		out = append(out, SkippedFilter{Field: x[0], Type: x[1]})
	}
	slices.SortFunc(out, func(a, b SkippedFilter) int { return strings.Compare(a.Field+a.Type, b.Field+b.Type) })
	return out
}

// typeFields lists the data every case type can hold, over all its versions:
// the fields of its case data, of the forms of its steps and actions, and the
// decisions of its steps (a form can keep something the case data does not
// describe).
func (s *Service) typeFields(ctx context.Context) map[string]map[string]bool {
	ofForm := map[string][]string{} // form -> its fields, those of kept revisions too
	fs, _ := s.S.ListForms(ctx)
	for _, f := range fs {
		key, _, _ := strings.Cut(f.Key, revMark)
		for _, d := range formFieldDefs(f) {
			ofForm[key] = append(ofForm[key], d.Key)
		}
	}
	out := map[string]map[string]bool{}
	ps, _ := s.S.ListProcesses(ctx)
	for _, p := range ps {
		has := map[string]bool{}
		out[p.Key] = has
		form := func(key string) {
			for _, k := range ofForm[key] {
				has[k] = true
			}
		}
		vs, _ := s.S.ListVersions(ctx, p.Key)
		for _, v := range vs {
			if v.Model != nil {
				for _, f := range v.Model.Data {
					has[f.Key] = true
				}
				for _, a := range v.Model.Actions {
					form(a.FormKey)
				}
			}
			bs, _ := s.S.GetBindings(ctx, v.ID)
			for _, b := range bs {
				form(b.FormKey)
			}
			if flow, _, err := s.Process(ctx, v.ID); err == nil {
				for id, n := range flow.Nodes {
					for _, k := range stepForms(n) {
						form(k)
					}
					has[decisionField(flow, id)] = true
				}
			}
		}
	}
	return out
}
