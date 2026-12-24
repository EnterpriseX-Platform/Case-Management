package app

// Dashboards built without code. One query engine serves every widget:
// measures (count, sum, average, median, 90th percentile, min, max) over
// cases or work items, grouped by time or any field and split by a second
// field. Each viewer only counts the cases their access allows (case types
// and scopes). Up to MaxDashboardCases cases of the period are aggregated per
// query, newest first; dashtime.go says which date the period applies to, and
// dashgroup.go works out the figures.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const MaxDashboardCases = 50000

var widgetTypes = map[string]bool{"chart": true, "figures": true, "pivot": true, "cases": true, "work": true, "sla": true, "text": true, "query": true}
var aggs = map[string]bool{"count": true, "sum": true, "avg": true, "median": true, "p90": true, "min": true, "max": true, Distinct: true, Calc: true}

// Distinct is the agg of a measure that counts how many different values a
// field has: organisations that sent something in, rather than what they sent.
const Distinct = "distinct"

// measureTones are the colours a measure can have: those of stages, by place
// or by word.
var measureTones = []string{"", "1", "2", "3", "4", "5", "6", "7", "8", "blue", "teal", "green", "yellow", "orange", "red", "purple", "grey"}

// ---- storage and sharing

func (s *Service) canBuildDashboards(ctx context.Context, by Actor) bool {
	return s.AreaAllowed(ctx, by, "dashboards", "work")
}

// EveryoneRole shares a dashboard with every signed-in person.
const EveryoneRole = "*"

func dashVisible(d *store.Dashboard, by Actor) bool {
	return d.Owner == by.ID || by.Has(RoleAdmin) || anyOf(by, d.Roles) || contains(d.Roles, EveryoneRole)
}

// DefaultDashboard is created on first start: generic figures any case
// type has (opened and closed cases, open work against SLA, work by step).
func DefaultDashboard() *store.Dashboard {
	count := []store.Measure{{Label: "Cases", Agg: "count"}}
	return &store.Dashboard{
		Name: "Overview", Owner: "system", Roles: []string{EveryoneRole}, Days: 30,
		Widgets: []store.Widget{
			{Type: "chart", Title: "Cases opened", W: 6, GroupBy: "created.day", Measures: count, Chart: "bars"},
			{Type: "chart", Title: "Cases closed", W: 6, GroupBy: "closed.day", Measures: count, Chart: "bars"},
			{Type: "sla", Title: "Open work vs SLA", W: 6},
			{Type: "chart", Title: "Open work by step", W: 6, Source: "work", GroupBy: "step", Measures: []store.Measure{{Label: "Items", Agg: "count"}}, Chart: "bars"},
		},
	}
}

// EnsureDefaultDashboard creates the default dashboard once, on an
// installation that has none.
func (s *Service) EnsureDefaultDashboard(ctx context.Context) {
	st, err := s.S.GetSettings(ctx)
	if err != nil || (st != nil && st.DashboardsSeeded) {
		return
	}
	if ds, err := s.S.ListDashboards(ctx); err != nil {
		return
	} else if len(ds) == 0 {
		d := DefaultDashboard()
		d.ID, d.UpdatedAt = id.New(), s.Now()
		for i := range d.Widgets {
			d.Widgets[i].ID = id.New()
		}
		if err := s.S.PutDashboard(ctx, d); err != nil {
			return
		}
		s.flushIDs(ctx, store.KindDashboard)
	}
	if err := s.S.UpdateSettings(ctx, func(st *store.Settings) error {
		st.DashboardsSeeded = true
		return nil
	}); err != nil {
		slog.Error("default dashboard", "err", err)
	}
}

func (s *Service) Dashboards(ctx context.Context, by Actor) ([]*store.Dashboard, error) {
	if la := s.appContent(ctx); la != nil {
		return s.appDashboards(ctx, by, la)
	}
	if !s.AreaAllowed(ctx, by, "dashboards", "view") {
		return nil, ErrForbidden
	}
	ds, err := s.S.ListDashboards(ctx)
	out := []*store.Dashboard{}
	for _, d := range ds {
		approve := d.Draft != nil && s.mayApproveDashboard(ctx, by, d)
		if !dashVisible(d, by) && !(approve && d.Draft.Status == "sent") {
			continue
		}
		if !approve && ownsDashboard(by)(d) != nil {
			d.Draft = nil // not for readers yet
		}
		out = append(out, d)
	}
	return out, err
}

func (s *Service) Dashboard(ctx context.Context, by Actor, dashID string) (*store.Dashboard, error) {
	ds, err := s.Dashboards(ctx, by)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.ID == dashID {
			return d, nil
		}
	}
	return nil, store.ErrNotFound
}

// checkMeasures refuses a measure that cannot be worked out: a calculated one
// needs two others of the same widget, and may not go round in circles.
func checkMeasures(w *store.Widget) error {
	title := firstNonEmpty(w.Title, w.Type)
	seen := map[string]bool{}
	for _, m := range w.Measures {
		if !aggs[m.Agg] {
			return invalid("unknown measure %q", m.Agg)
		}
		if m.ID != "" && seen[m.ID] {
			return invalid("%s: two measures are named %q", title, m.ID)
		}
		seen[m.ID] = true
		if !contains(measureTones, m.Tone) {
			return invalid("%s: unknown colour %q", title, m.Tone)
		}
		if m.Agg == Distinct && m.Field == "" {
			return invalid("%s: choose what %q counts", title, m.Label)
		}
		if err := checkFormat(title, m.Format); err != nil {
			return err
		}
		if m.Agg == Calc && !calcOps[m.Op] {
			return invalid("%s: choose how %q is calculated", title, m.Label)
		}
	}
	var loops func(i int, way []int) bool
	loops = func(i int, way []int) bool {
		if i < 0 || w.Measures[i].Agg != Calc {
			return false
		}
		if slices.Contains(way, i) {
			return true
		}
		way = append(slices.Clone(way), i)
		return loops(measureNo(w.Measures, w.Measures[i].A), way) || loops(measureNo(w.Measures, w.Measures[i].B), way)
	}
	for i, m := range w.Measures {
		if m.Agg == Calc && (measureNo(w.Measures, m.A) < 0 || measureNo(w.Measures, m.B) < 0) {
			return invalid("%s: choose the two figures %q is calculated from", title, m.Label)
		}
		if m.GoalFrom != "" && measureNo(w.Measures, m.GoalFrom) < 0 {
			return invalid("%s: the target of %q is not there any more", title, m.Label)
		}
		if loops(i, nil) {
			return invalid("%s: %q is calculated from itself", title, m.Label)
		}
	}
	return nil
}

// checkDashboard refuses content that cannot be shown and fills in what is
// left out.
func checkDashboard(d *store.Dashboard) error {
	if strings.TrimSpace(d.Name) == "" {
		return invalid("a dashboard needs a name")
	}
	for i := range d.Widgets {
		w := &d.Widgets[i]
		if !widgetTypes[w.Type] {
			return invalid("unknown widget type %q", w.Type)
		}
		if w.ID == "" {
			w.ID = id.New()
		}
		if w.W < 1 || w.W > 12 {
			w.W = 6
		}
		if err := checkMeasures(w); err != nil {
			return err
		}
		if err := checkRowPanel(w); err != nil {
			return err
		}
		if err := checkKind(w); err != nil {
			return err
		}
	}
	if err := checkFilters(d); err != nil {
		return err
	}
	return validReport(d.Report)
}

// aboutWork reports whether a widget counts pieces of work, not cases.
func aboutWork(w store.Widget) bool { return w.Source == "work" || w.Type == "work" || w.Type == "sla" }

func (s *Service) DeleteDashboard(ctx context.Context, by Actor, dashID string) error {
	ds, _ := s.S.ListDashboards(ctx)
	for _, d := range ds {
		if d.ID == dashID {
			if d.Owner != by.ID && !by.Has(RoleAdmin) {
				return ErrForbidden
			}
			us, err := s.uses(ctx, "dashboard", dashID)
			if err != nil {
				return err
			}
			if len(us) > 0 {
				names := make([]string, len(us))
				for i, u := range us {
					names[i] = u.Name
				}
				return conflict("this dashboard is shown in %s: take it out there first", strings.Join(names, ", "))
			}
			defer s.flushIDs(ctx, store.KindDashboard)
			return s.record(ctx, by, "dashboard.delete", "dashboard", dashID, map[string]any{"name": d.Name}, func(ctx context.Context) error {
				ks, err := s.S.ListKept(ctx, "dashboard", dashID)
				if err != nil {
					return err
				}
				for _, k := range ks {
					if err := s.S.DeleteKept(ctx, "dashboard", dashID, k.Rev); err != nil {
						return err
					}
				}
				return s.S.DeleteDashboard(ctx, dashID)
			})
		}
	}
	return store.ErrNotFound
}

// ---- queries

// DashFilter is the dashboard-wide filter applied to every widget.
type DashFilter struct {
	Days    int              `json:"days"`
	Process string           `json:"process,omitempty"`
	Where   []store.ViewRule `json:"where,omitempty"`
	// From and To name the period exactly; without them it is the last Days.
	From *time.Time `json:"from,omitempty"`
	To   *time.Time `json:"to,omitempty"`
	// Match are conditions of the page the dashboard stands on ("only for this
	// case"): unlike those of Where they also leave out the case types that do
	// not have the field.
	Match []store.ViewRule `json:"match,omitempty"`
	// What only the server sets, for reports (reportdoc.go): a condition that
	// depends on the case type, the most rows a table of cases may have, and
	// that the report was given to the person, who needs no right to dashboards.
	Only   func(process string, get func(string) any) bool `json:"-"`
	Rows   int                                             `json:"-"`
	Shared bool                                            `json:"-"`
}

// period is the time a dashboard looks at.
func (f DashFilter) period(now time.Time) (from, to time.Time) {
	defer func() { from, to = from.In(now.Location()), to.In(now.Location()) }()
	if f.From != nil && f.To != nil && f.From.After(now) && f.To.After(*f.From) { // what is planned
		return *f.From, minTime(*f.To, f.From.AddDate(0, 0, 3660))
	}
	to = now
	if f.To != nil && f.To.Before(now) {
		to = *f.To
	}
	if f.From != nil && f.From.Before(to) {
		if from = *f.From; to.Sub(from) > 3660*24*time.Hour {
			from = to.AddDate(0, 0, -3660)
		}
		return from, to
	}
	if f.Days <= 0 || f.Days > 3660 {
		f.Days = 30
	}
	return time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, to.Location()).AddDate(0, 0, -f.Days+1), to
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// Result is a table: the first column is the group, then one column per
// measure (or per split value). Charts read it as series.
type Result struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Note    string   `json:"note,omitempty"`
	Total   int      `json:"total,omitempty"`  // of a table: how many there are, also when fewer are listed
	Foot    []any    `json:"foot,omitempty"`   // the total row of a table of groups
	More    int      `json:"more,omitempty"`   // groups over the limit that are not listed
	Fields  []string `json:"fields,omitempty"` // of a list: the field of each column
	Money   []string `json:"money,omitempty"`  // of a list: the fields that hold amounts
	// Decimals are those the fields of a list were given in the case type.
	Decimals map[string]int `json:"decimals,omitempty"`
	Cols     []Column       `json:"cols,omitempty"` // what each column after the first holds; of key figures each row
	By       string         `json:"by,omitempty"`   // what the groups are of: the word of the field
	// Skipped are filters of the page that some case types have no field for.
	Skipped []SkippedFilter `json:"skipped,omitempty"`
}

// SkippedFilter is a page filter that was not applied to a case type.
type SkippedFilter struct {
	Field string `json:"field"`
	Type  string `json:"type"`
}

// MarshalJSON writes an empty result as [] rather than null: the web
// client reads rows.length directly.
func (r Result) MarshalJSON() ([]byte, error) {
	type plain Result
	if r.Columns == nil {
		r.Columns = []string{}
	}
	if r.Rows == nil {
		r.Rows = [][]any{}
	}
	return json.Marshal(plain(r))
}

// Plain is the table without the column that only serves links.
func (r *Result) Plain() *Result {
	n := len(r.Columns) - 1
	if n < 0 || r.Columns[n] != "_id" {
		return r
	}
	out := &Result{Columns: r.Columns[:n], Note: r.Note, Total: r.Total, More: r.More, Skipped: r.Skipped}
	for _, row := range r.Rows {
		out.Rows = append(out.Rows, row[:n])
	}
	return out
}

// loadCases returns the cases the person may see that match the filter of the
// page and may have one of the dates since a time.
func (s *Service) loadCases(ctx context.Context, by Actor, w store.Widget, page *pageFilter, process string, dates []string, since time.Time) ([]caseRow, string, error) {
	var keys, dataDates []string
	if process != "" {
		keys = []string{process}
	} else { // every measure about one case type: the others are not needed
		for _, m := range w.Measures {
			if m.Process == "" && m.Agg != Calc {
				keys = nil
				break
			}
			if m.Process != "" {
				keys = append(keys, m.Process)
			}
		}
	}
	for _, d := range dates {
		if k := dataField(d); k != "" && (w.Rows == "" || !strings.HasPrefix(d, w.Rows+".")) {
			dataDates = append(dataDates, k)
		} else if d == "any" || strings.HasPrefix(d, w.Rows+".") {
			since = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
		}
	}
	var cs []*store.Case
	var err error
	one := theCase(ctx)
	if one == nil {
		cs, err = s.reader().CasesSince(ctx, keys, startOfDay(since), dataDates, MaxDashboardCases+1)
	} else if len(keys) == 0 || contains(keys, one.ProcessKey) {
		cs = []*store.Case{one}
	}
	if err != nil {
		return nil, "", err
	}
	note := ""
	if len(cs) > MaxDashboardCases {
		cs, note = cs[:MaxDashboardCases], fmt.Sprintf("only the newest %d cases are counted", MaxDashboardCases)
	}
	ctx, _ = withGlance(ctx) // the versions of the cases are read once, not for every value
	now := s.Now()
	user, _ := s.S.GetUser(ctx, by.ID)
	types := map[string]CaseAccess{}
	view := s.Viewer(by)
	view.whole = true
	var out []caseRow
	for _, c := range cs {
		if one == nil && (c.Test || !s.reportSees(ctx, by, user, c, types)) {
			continue
		}
		row := caseRow{c: c, get: func(field string) any { return view.caseField(ctx, c, field, now) }}
		for _, x := range recordsOf([]caseRow{row}, w.Rows, func(c *store.Case, path string) int { return view.decimals(ctx, c, path) }) {
			fits := func(get getter) bool { return page.ok(c.ProcessKey, get) && matchAll(w.Where, get) }
			if contains(dates, "closed") && len(c.Reopened) > 0 { // what it was at a closing is not what it is now
				x.fits = fits
			} else if !fits(x.get) {
				continue
			}
			out = append(out, x)
		}
	}
	return out, note, nil
}

// reportSees reports whether a report counts a case for a person: a case of
// the app they are in (all of them outside every app) that their rights cover.
func (s *Service) reportSees(ctx context.Context, by Actor, user *store.UserProfile, c *store.Case, types map[string]CaseAccess) bool {
	if in := engine.AppOf(ctx); in != "" && c.App != in {
		return false
	}
	if c.App != "" {
		return superuser(by) || s.appSees(ctx, by, c) != "none"
	}
	ta, ok := types[c.ProcessKey]
	if !ok {
		ta = s.TypeAccess(ctx, by, c.ProcessKey)
		types[c.ProcessKey] = ta
	}
	return ta.Can("view") && s.scopeAllows(ctx, by, user, c)
}

// scopeAllows applies case scopes without the participant lookup (reports
// count what a role may see, not what someone happened to work on).
func (s *Service) scopeAllows(ctx context.Context, by Actor, user *store.UserProfile, c *store.Case) bool {
	if superuser(by) {
		return true
	}
	es, mentioned := s.entriesFor(ctx, by, "case:"+c.ProcessKey)
	if !mentioned {
		return true
	}
	return merge(es, func(e store.AccessEntry) bool {
		return !scoped(e) || s.ownCases(ctx, e, c, user) && scopeMatches(e, c, by, user)
	}).Can("view") || c.OpenedBy() == by.ID
}

// caseField is a column or filter value as the person may see it: grouping
// or filtering by a hidden field shows nothing about it.
func (v *Viewer) caseField(ctx context.Context, c *store.Case, field string, now time.Time) any {
	if fact, ok := strings.CutPrefix(field, "org."); ok {
		return v.orgFact(ctx, c, fact)
	}
	if k, ok := strings.CutPrefix(field, "data."); ok {
		if d, unit := timeField(field); unit != "" {
			if t, ok := dateOf(v.caseField(ctx, c, d, now)); ok {
				return bucket(t, unit)
			}
			return nil
		}
		if table, col, inner := strings.Cut(k, "."); inner {
			return exactTotal(v.Field(ctx, c, table), col, v.decimals(ctx, c, k))
		}
		return v.data(ctx, c, k)
	}
	return caseField(c, field, now)
}

// exactTotal is the total of a column of a table, with as many decimals as
// the column was given, or its number of rows ("#"). A table inside a table is
// reached as "<column>.<column>". A column no row has is nothing, not zero.
func exactTotal(v any, col string, decimals int) any {
	rows, ok := v.([]any)
	if !ok {
		return nil
	}
	if col == "#" {
		return float64(len(rows))
	}
	inner, rest, deeper := strings.Cut(col, ".")
	t, found := 0.0, len(rows) == 0
	for _, r := range rows {
		m, _ := r.(map[string]any)
		x, has := m[inner]
		if deeper {
			x = exactTotal(x, rest, decimals)
			has = x != nil
		}
		found = found || has
		if n, ok := num(x); ok {
			t += n
		}
	}
	if !found {
		return nil
	}
	return roundTo(t, decimals)
}

func caseField(c *store.Case, field string, now time.Time) any {
	switch field {
	case "processKey", "caseType":
		return c.ProcessKey
	case "stage":
		return c.Stage
	case "status":
		return c.Status
	case "createdBy":
		return c.CreatedBy
	case "number":
		return c.Number
	case "title":
		return c.Title
	case "id":
		return c.ID
	case "cycleHours":
		if c.Status == "completed" {
			return c.Ran().Hours()
		}
		return nil
	case "ageHours":
		if c.Status == "running" {
			return c.Age(now).Hours()
		}
		return nil
	case "cycleDays":
		if c.Status == "completed" {
			return c.Ran().Hours() / 24
		}
		return nil
	case "ageDays":
		if c.Status == "running" {
			return c.Age(now).Hours() / 24
		}
		return nil
	case "fiscalYear":
		if c.FiscalYear > 0 {
			return c.FiscalYear
		}
		return nil
	}
	if d, unit := timeField(field); unit != "" {
		if d == "created" {
			return bucket(c.CreatedAt.In(time.Local), unit)
		} else if d == "closed" && c.IsClosed() {
			return bucket(c.UpdatedAt.In(time.Local), unit)
		}
		return nil
	}
	if strings.HasPrefix(field, "data.") && c.Instance != nil {
		return c.Instance.Vars[strings.TrimPrefix(field, "data.")]
	}
	return nil
}

func matchAll(rules []store.ViewRule, get getter) bool {
	for _, r := range rules {
		if r.Field == "" {
			continue
		}
		if !testRule(store.ViewRule{Field: "data.__v", Op: r.Op, Value: r.Value}, ruleFacts{Data: map[string]any{"__v": get(r.Field)}}) {
			return false
		}
	}
	return true
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(x, 64)
		// "nan" and "inf" are words too: one of them would spoil a whole total
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

// counts reports whether a measure takes this row in.
func counts(m store.Measure, get getter) bool {
	if m.Process != "" && get("processKey") != m.Process || m.DateField != "" && get(inPeriodOf+m.DateField) != true {
		return false
	}
	return matchAll(m.Where, get)
}

// aggregate computes one measure over rows.
func aggregate(m store.Measure, rows []getter) any {
	var vals []float64
	n, different := 0, map[string]bool{}
	for _, get := range rows {
		if !counts(m, get) {
			continue
		}
		n++
		if m.Agg == Distinct {
			eachValue(get(m.Field), func(v any) { different[groupKey(v)] = true })
		} else if m.Agg != "count" {
			if f, ok := num(get(m.Field)); ok {
				vals = append(vals, f)
			}
		}
	}
	switch m.Agg {
	case "count":
		return n
	case Distinct:
		return len(different)
	case "sum":
		t := 0.0
		for _, v := range vals {
			t += v
		}
		return t
	}
	if len(vals) == 0 {
		return nil
	}
	sort.Float64s(vals)
	switch m.Agg {
	case "avg":
		t := 0.0
		for _, v := range vals {
			t += v
		}
		return t / float64(len(vals))
	case "median":
		return median(vals)
	case "p90":
		return vals[int(math.Ceil(float64(len(vals))*0.9))-1]
	case "min":
		return vals[0]
	case "max":
		return vals[len(vals)-1]
	}
	return nil
}

// median is the middle of sorted values, between two of them the mean of both.
func median(vals []float64) float64 {
	n := len(vals)
	if n%2 == 1 {
		return vals[n/2]
	}
	return (vals[n/2-1] + vals[n/2]) / 2
}

func round(f float64) float64 { return math.Round(f*100) / 100 }

// eachValue calls do for a value, or for each one of a list; what is empty is
// no value.
func eachValue(v any, do func(any)) {
	if xs, ok := v.([]any); ok {
		for _, x := range xs {
			eachValue(x, do)
		}
	} else if v != nil && fmt.Sprint(v) != "" {
		do(v)
	}
}

func groupKey(v any) string {
	if v == nil || fmt.Sprint(v) == "" {
		return "—"
	}
	if f, ok := v.(float64); ok && f == math.Trunc(f) {
		return strconv.FormatFloat(f, 'f', 0, 64)
	}
	return fmt.Sprint(v)
}

// Drill names one place of a widget: a bar, a cell or a figure.
type Drill struct {
	Row     string `json:"row"`
	Col     string `json:"col,omitempty"`     // the split value, on a widget that has one
	Measure int    `json:"measure,omitempty"` // which figure or series
	Earlier bool   `json:"earlier,omitempty"` // of the period it is compared with
}

// DrillDown lists what stands behind one place of a widget, with the same
// filters and the same access as the widget itself.
func (s *Service) DrillDown(ctx context.Context, by Actor, w store.Widget, f DashFilter, d Drill) (*Result, error) {
	return s.query(ctx, by, w, f, &d)
}

// behind keeps the rows one place of a widget counted; what stands behind a
// calculated figure are the rows of the figures it is made of.
func behind(gets []getter, w store.Widget, d Drill, hit func(group string) bool, names dashNames) []int {
	var out []int
	ms := w.Measures
	if len(ms) == 0 {
		ms = []store.Measure{{Agg: "count"}}
	}
	if d.Measure < 0 || d.Measure >= len(ms) {
		return nil
	}
	of := plainOf(ms, d.Measure)
	for i, g := range gets {
		if w.Type == "sla" && g("sla") != d.Row {
			continue
		}
		if w.SplitBy != "" && d.Col != "" && names.of(g, w.SplitBy) != d.Col {
			continue
		}
		if slices.ContainsFunc(of, func(n int) bool {
			if !counts(ms[n], g) {
				return false
			}
			if w.Type == "sla" || w.Type == "figures" || w.GroupBy == "" {
				return true
			}
			k, ok := place(w, ms[n], g, names)
			return ok && hit(k)
		}) {
			out = append(out, i)
		}
	}
	return out
}

// hits tells which groups one row of a widget stands for: its own, all of them
// (the total), or those over the limit. table works the widget out.
func hits(d Drill, move func(string) string, table func() *Result) func(string) bool {
	switch d.Row {
	case TotalKey:
		return func(string) bool { return true }
	case OthersKey:
		listed := map[string]bool{}
		for _, row := range table().Rows {
			listed[fmt.Sprint(row[0])] = true
		}
		return func(k string) bool { return !listed[move(k)] }
	}
	return func(k string) bool { return move(k) == d.Row }
}

// Query runs one widget for the person.
func (s *Service) Query(ctx context.Context, by Actor, w store.Widget, f DashFilter) (*Result, error) {
	return s.query(ctx, by, w, f, nil)
}

func (s *Service) query(ctx context.Context, by Actor, w store.Widget, f DashFilter, d *Drill) (*Result, error) {
	// in an app the menu says who gets figures, and they count only its cases
	if engine.AppOf(ctx) == "" && !f.Shared && !s.AreaAllowed(ctx, by, "dashboards", "view") {
		return nil, ErrForbidden
	}
	if w.Process != "" {
		f.Process = w.Process
	}
	if w.Type == "text" {
		return &Result{}, nil
	}
	names := s.peopleNames(ctx, s.dashWords(ctx))
	page := s.pageFilter(ctx, w, f, names)
	if usesOrgs(w, f) {
		s.addOrgNames(ctx, names)
	}
	if err := checkRowPanel(&w); err != nil {
		return nil, err
	}
	caseCols := []string{"stage", "status"}
	if w.Rows != "" {
		if caseCols = s.rowColumns(ctx, w); len(w.Columns) == 0 {
			w.Columns = caseCols
		}
	}
	w.Measures = slices.Clone(w.Measures) // the dates are filled in below
	if aboutWork(w) {
		r, err := s.queryWork(ctx, by, w, f, d, page, names)
		if err == nil {
			r.Skipped = page.left()
			names.markMoney(r, w, f.Process)
		}
		return r, err
	}
	from, to := f.period(s.Now())
	if len(w.Measures) == 0 {
		w.Measures = []store.Measure{{Label: "Cases", Agg: "count"}}
	}
	var dates []string
	for i, m := range w.Measures {
		if m.Agg != Calc {
			w.Measures[i].DateField = periodDate(w, m, f.Where)
			if !contains(dates, w.Measures[i].DateField) {
				dates = append(dates, w.Measures[i].DateField)
			}
		}
	}
	// "open" already says which cases are in progress, also for a period that
	// is over: the rule about their status now would lose those closed since
	for i, m := range w.Measures {
		if m.DateField == "open" {
			w.Measures[i].Where = withoutRunning(m.Where)
		}
	}
	if contains(dates, "open") {
		var kept []store.ViewRule // still asked of what is counted by another date
		for _, l := range []*[]store.ViewRule{&w.Where, &page.rules, &page.match} {
			for _, x := range *l {
				if statusSays([]store.ViewRule{x}) == "open" {
					kept = append(kept, x)
				}
			}
			*l = withoutRunning(*l)
		}
		for i, m := range w.Measures {
			if m.Agg != Calc && m.DateField != "open" {
				w.Measures[i].Where = slices.Concat(m.Where, kept)
			}
		}
	}
	since, pf, pt, was := from, from, to, ""
	if w.Compare && (w.Type == "figures" || w.Type == "chart") || d != nil && d.Earlier {
		if to.Sub(from) > 24*time.Hour { // whole days, or a date of the first one is in both periods
			from = startOfDay(from)
		}
		pf, pt, was = earlier(w, from, to)
		since = pf
	} else if f.To != nil && f.To.After(to) { // planned dates may lie ahead
		to = f.To.In(to.Location())
	}
	rows, note, err := s.loadCases(ctx, by, w, page, f.Process, dates, since)
	if err != nil {
		return nil, err
	}
	move := func(k string) string { return k }
	if _, unit := timeField(w.GroupBy); unit != "" && was != "" {
		// by their last days: a month before March ends in February, though 31
		// days before it start in January
		n := bucketsBetween(pt, to.Add(-time.Nanosecond), unit)
		move = func(k string) string { return moveBucket(k, unit, n) }
	}
	gets := within(rows, dates, from, to)
	var r *Result
	switch {
	case d != nil:
		mv := move
		if d.Earlier {
			gets = within(rows, dates, pf, pt)
		} else {
			mv = func(k string) string { return k }
		}
		idx := behind(gets, w, *d, hits(*d, mv, func() *Result {
			var before []getter
			if was != "" {
				before = within(rows, dates, pf, pt)
			}
			return groupTable(within(rows, dates, from, to), before, was, move, w, "", names)
		}), names)
		kept := make([]getter, len(idx))
		for i, x := range idx {
			kept[i] = gets[x]
		}
		// the figures that were added up are worth columns of their own
		for _, n := range plainOf(w.Measures, d.Measure) {
			if m := w.Measures[n]; m.Field != "" && !contains(w.Columns, m.Field) {
				if len(w.Columns) == 0 {
					w.Columns = caseCols
				}
				w.Columns = append(slices.Clone(w.Columns), m.Field)
			}
		}
		w.Limit = drillLimit
		r = casesTable(kept, w, drillLimit, note, names)
	case w.Type == "cases":
		r = casesTable(gets, w, max(f.Rows, drillLimit), note, names)
	case w.Type == "figures":
		var before []getter
		if was != "" {
			before = within(rows, dates, pf, pt)
		}
		r = figures(gets, before, was, w, note)
	default:
		var before []getter
		if was != "" {
			before = within(rows, dates, pf, pt)
		}
		r = groupTable(gets, before, was, move, w, note, names)
		if w.GroupBy != "" {
			r.By = columnWordIn(names, w.GroupBy, firstNonEmpty(langOf(ctx), "th"))
		}
	}
	r.Skipped = page.left()
	names.markMoney(r, w, f.Process)
	return r, nil
}

// figures is one row per key figure, with the one before when it is compared.
func figures(gets, before []getter, was string, w store.Widget, note string) *Result {
	now := evaluate(w.Measures, func(int) []getter { return gets })
	out := &Result{Columns: []string{"Figure", "Value"}, Note: note}
	var then []any
	if was != "" {
		out.Columns = append(out.Columns, was)
		then = evaluate(w.Measures, func(int) []getter { return before })
	}
	for _, i := range shown(w.Measures) {
		m := w.Measures[i]
		row := []any{m.Label, now[i]}
		if was != "" {
			row = append(row, then[i])
		}
		out.Rows = append(out.Rows, row)
		out.Cols = append(out.Cols, Column{Measure: i, Format: formatOf(m), Goal: goalOf(w.Measures, now, i)})
	}
	return out
}

const drillLimit = 200

// dashNames holds the words for the keys a dashboard groups by: case types by
// their key, everything else per case type ("<type>|stage:<key>",
// "<type>|data.<field>:<value>"), because two case types may use one key for
// different things.
type dashNames map[string]string

// of is the group a row falls in, in words. Equal words of two case types are
// one group.
func (names dashNames) of(g getter, field string) string {
	process, _ := g("processKey").(string)
	return names.label(process, field, g(field))
}

// cancelledWord is what a cancelled case shows for its stage in a table.
const cancelledWord = "word:cancelled"

func (names dashNames) label(process, field string, v any) string {
	k := groupKey(v)
	if (field == "processKey" || field == "caseType") && names[k] != "" {
		return names[k]
	}
	if n := names[process+"|"+field+":"+k]; n != "" {
		return n
	}
	if l := names["listfield:"+process+"|"+field]; l != "" && names["list:"+l+":"+k] != "" {
		return names["list:"+l+":"+k]
	}
	if (names["orgfield:"+process+"|"+field] != "" || field == "org.parent" || field == "org.code") && names["org:"+k] != "" {
		return names["org:"+k]
	}
	if field == "createdBy" || field == "assignee" || names["kind:"+process+"|"+field] == "user" {
		return names.people(k)
	}
	return k
}

// people puts names for the ids of people; work of two is held as "a,b".
func (names dashNames) people(ids string) string {
	if n := names["user:"+ids]; n != "" {
		return n
	}
	xs := strings.Split(ids, ",")
	for i, x := range xs {
		xs[i] = firstNonEmpty(names["user:"+strings.TrimSpace(x)], x)
	}
	return strings.Join(xs, ", ")
}

// processNames are the words of the case types, in the language of the reader
// where a word has one.
func (s *Service) processNames(ctx context.Context) dashNames {
	out, lang := dashNames{}, langOf(ctx)
	out[cancelledWord] = markWord(ctx, ListMark{Key: "cancelled"})
	put := func(k, v string) { // versions come newest first: their words win
		if out[k] == "" {
			out[k] = v
		}
	}
	orgFields := false
	if ps, err := s.S.ListProcesses(ctx); err == nil {
		for _, p := range ps {
			out[p.Key] = p.Name
			vs, _ := s.versionsOf(ctx, p.Key)
			for _, v := range vs {
				fs, stages := []store.DataField(nil), []store.Stage(nil)
				if v.Model != nil {
					fs, stages = v.Model.Data, v.Model.Stages
				}
				if v.Status == store.Published || v.Status == store.Deprecated || v.Status == store.Archived { // cases run on it
					fs = s.CaseFields(ctx, v)
				}
				for _, st := range stages {
					n := st.In(lang)
					put(p.Key+"|stage:"+st.Key, n)
					put(p.Key+"|move.from:"+st.Key, n)
					put(p.Key+"|move.to:"+st.Key, n)
				}
				for _, f := range fs {
					f = f.In(lang)
					if v.Status != store.Draft { // no case holds anything of it yet
						out.keepKinds(p.Key, f)
					}
					put("field:data."+f.Key, f.Label)
					eachColumn(f, func(path, label, _ string) { put("field:data."+path, label) })
					for _, c := range f.Columns { // the words of the columns of its rows
						for _, o := range c.Options {
							put(p.Key+"|data."+f.Key+"."+c.Key+":"+o.Value, o.Label)
						}
						if c.Type == "org" {
							out["orgfield:"+p.Key+"|data."+f.Key+"."+c.Key] = "1"
							orgFields = true
						}
					}
					for _, o := range f.Options { // option labels for data.<field> groups
						put(p.Key+"|data."+f.Key+":"+o.Value, o.Label)
					}
					if f.Type == "org" {
						out["orgfield:"+p.Key+"|data."+f.Key] = "1"
						orgFields = true
					}
				}
			}
		}
	}
	if orgFields {
		if os, err := s.S.ListOrgs(ctx); err == nil {
			for _, o := range os {
				out["org:"+o.Code] = o.Name
			}
		}
	}
	return out
}

// peopleNames adds the names of people. Two of one name are two groups, so
// theirs come with what they sign in with.
func (s *Service) peopleNames(ctx context.Context, names dashNames) dashNames {
	us, _ := s.S.ListUsers(ctx)
	same := map[string]int{}
	for _, u := range us {
		same[u.Name]++
	}
	for _, u := range us {
		if u.Name == "" {
			continue
		}
		names["user:"+u.ID] = u.Name
		if same[u.Name] > 1 {
			names["user:"+u.ID] = u.Name + " (" + u.ID + ")"
		}
	}
	return names
}

// listNames adds the names of the choices that come from lists.
func (s *Service) listNames(ctx context.Context, names dashNames) dashNames {
	done := map[string]bool{}
	ps, _ := s.S.ListProcesses(ctx)
	for _, p := range ps {
		vs, _ := s.versionsOf(ctx, p.Key)
		for _, v := range vs {
			if v.Status != store.Published && v.Status != store.Deprecated {
				continue
			}
			for path, list := range s.fedBy(ctx, v.ID) {
				if k := "listfield:" + p.Key + "|data." + path; names[k] == "" {
					names[k] = list
				}
				if done[list] {
					continue
				}
				done[list] = true
				if _, d, err := s.list(ctx, list); err == nil {
					for _, e := range d.rows {
						names["list:"+list+":"+e.Code] = e.Label
					}
				}
			}
		}
	}
	return names
}

// columnWord is the heading of a column of cases.
func columnWord(names dashNames, field string) string {
	d, unit := timeField(field)
	if w := firstNonEmpty(fieldWords[field], names["field:"+field]); w != "" || unit == "" {
		return firstNonEmpty(w, strings.TrimPrefix(field, "org.attr."))
	}
	return firstNonEmpty(fieldWords[d], names["field:"+d], d) + " (" + unitWords[unit] + ")"
}

func casesTable(gets []getter, w store.Widget, most int, note string, names dashNames) *Result {
	limit := w.Limit
	if limit <= 0 || limit > most {
		limit = 20
	}
	cols := w.Columns
	if len(cols) == 0 {
		cols = []string{"stage", "status"}
	}
	r := &Result{Columns: []string{"Case", "Title"}, Fields: append([]string{"number", "title"}, cols...), Note: note, Total: len(gets)}
	for _, c := range cols {
		r.Columns = append(r.Columns, columnWord(names, c))
	}
	r.Columns = append(r.Columns, "_id")
	for _, c := range r.Fields {
		if n, ok := names.decimals(w.Process, c); ok {
			if r.Decimals == nil {
				r.Decimals = map[string]int{}
			}
			r.Decimals[c] = n
		}
	}
	for i, g := range gets {
		if i >= limit {
			break
		}
		row := []any{g("number"), g("title")}
		for _, c := range cols {
			v := g(c)
			if n, ok := v.(float64); ok {
				process, _ := g("processKey").(string)
				if d, ok := names.decimals(process, c); ok {
					v = roundTo(n, d)
				} else {
					v = round(n)
				}
			} else if v != nil {
				v = names.of(g, c)
			}
			if c == "stage" && g("status") == "cancelled" { // it stands at a stage it did not reach
				v = names[cancelledWord]
			}
			row = append(row, v)
		}
		r.Rows = append(r.Rows, append(row, g("id")))
	}
	return r
}

// queryWork: open work items (table, SLA bar or grouped counts).
func (s *Service) queryWork(ctx context.Context, by Actor, w store.Widget, f DashFilter, d *Drill, page *pageFilter, names dashNames) (*Result, error) {
	for i := range w.Measures { // open work has no period
		w.Measures[i].DateField = ""
	}
	open := store.WorkFilter{App: engine.AppOf(ctx), Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}}
	cases, one := map[string]*store.Case{}, theCase(ctx)
	if one != nil {
		open.App, open.CaseID, cases[one.ID] = "", one.ID, one
	}
	ws, err := s.reader().ListWork(ctx, open)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	ctx, _ = withGlance(ctx)
	types := map[string]CaseAccess{}
	view := s.Viewer(by)
	view.whole = true
	user, _ := s.S.GetUser(ctx, by.ID)
	if one == nil { // the cases of all this work in one question
		ids := []string{}
		for _, wk := range ws {
			if _, known := cases[wk.CaseID]; !known {
				cases[wk.CaseID] = nil
				ids = append(ids, wk.CaseID)
			}
		}
		cs, err := s.reader().CaseHeads(ctx, store.HeadQuery{IDs: ids, AllVars: true})
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			cases[c.ID] = c
		}
	}
	var gets []getter
	var items []*store.Work
	for _, wk := range ws {
		if wk.Test && one == nil {
			continue
		}
		c := cases[wk.CaseID]
		if c == nil || (f.Process != "" && c.ProcessKey != f.Process) || !mayKnow(by, c, wk) || one == nil && !s.reportSees(ctx, by, user, c, types) {
			continue
		}
		wk, c := wk, c
		get := func(field string) any {
			switch field {
			case "step":
				return wk.Name
			case "assignee":
				return wk.Assignee
			case "role":
				if wk.Queue != "" {
					return "queue " + wk.Queue
				}
				if strings.HasPrefix(wk.Role, orgPrefix) {
					return s.roleName(ctx, wk.Role)
				}
				return plainRole(wk.Role)
			case "sla":
				switch {
				case wk.DueAt != nil && wk.DueAt.Before(now):
					return "Overdue"
				case wk.GoalAt != nil && wk.GoalAt.Before(now):
					return "Past goal"
				case wk.DueAt != nil:
					return "On time"
				}
				return "No SLA"
			case "lateDays":
				if wk.DueAt != nil && wk.DueAt.Before(now) {
					return math.Floor(now.Sub(*wk.DueAt).Hours() / 24)
				}
				return nil
			case "urgency":
				return float64(wk.Urgency)
			case "ageHours":
				return now.Sub(wk.CreatedAt).Hours()
			}
			return view.caseField(ctx, c, field, now)
		}
		if page.ok(c.ProcessKey, get) && matchAll(w.Where, get) {
			gets, items = append(gets, get), append(items, wk)
		}
	}
	if d != nil {
		idx := behind(gets, w, *d, hits(*d, func(k string) string { return k }, func() *Result { return groupTable(gets, nil, "", nil, w, "", names) }), names)
		kg, ki := make([]getter, len(idx)), make([]*store.Work, len(idx))
		for i, x := range idx {
			kg[i], ki[i] = gets[x], items[x]
		}
		gets, items, w.Type, w.Limit = kg, ki, "work", drillLimit
	}
	switch w.Type {
	case "sla":
		r := &Result{Columns: []string{"SLA", "Items"}}
		for _, k := range []string{"On time", "Past goal", "Overdue", "No SLA"} {
			n := 0
			for _, g := range gets {
				if g("sla") == k {
					n++
				}
			}
			r.Rows = append(r.Rows, []any{k, n})
		}
		return r, nil
	case "work":
		idx := make([]int, len(items))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool {
			la, _ := num(gets[idx[a]]("lateDays"))
			lb, _ := num(gets[idx[b]]("lateDays"))
			return la > lb
		})
		limit := w.Limit
		if limit <= 0 || limit > 200 {
			limit = 20
		}
		r := &Result{Columns: []string{"Case", "Step", "Assignee", "Days late", "_id"}, Total: len(items)}
		for n, i := range idx {
			if n >= limit {
				break
			}
			wk := items[i]
			r.Rows = append(r.Rows, []any{wk.CaseNumber, wk.Name, wk.Assignee, gets[i]("lateDays"), wk.CaseID})
		}
		return r, nil
	}
	return groupTable(gets, nil, "", nil, w, "", names), nil
}
