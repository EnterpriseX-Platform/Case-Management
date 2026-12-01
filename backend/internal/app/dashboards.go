package app

// Dashboards built without code. One query engine serves every widget:
// measures (count, sum, average, median, 90th percentile, min, max) over
// cases or work items, grouped by time or any field and split by a second
// field. Each viewer only counts the cases their access allows (case types
// and scopes). Up to MaxDashboardCases cases of the period are aggregated per
// query, newest first; open cases are always included.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const MaxDashboardCases = 50000

var widgetTypes = map[string]bool{"chart": true, "figures": true, "pivot": true, "cases": true, "work": true, "sla": true, "text": true, "query": true}
var aggs = map[string]bool{"count": true, "sum": true, "avg": true, "median": true, "p90": true, "min": true, "max": true}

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
	if err != nil || st == nil {
		st = &store.Settings{}
	}
	if st.DashboardsSeeded {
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
	}
	st.DashboardsSeeded = true
	_ = s.S.PutSettings(ctx, st)
}

func (s *Service) Dashboards(ctx context.Context, by Actor) ([]*store.Dashboard, error) {
	if !s.AreaAllowed(ctx, by, "dashboards", "view") {
		return nil, ErrForbidden
	}
	ds, err := s.S.ListDashboards(ctx)
	out := []*store.Dashboard{}
	for _, d := range ds {
		if dashVisible(d, by) {
			out = append(out, d)
		}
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

func (s *Service) SaveDashboard(ctx context.Context, by Actor, d *store.Dashboard) (*store.Dashboard, error) {
	if !s.canBuildDashboards(ctx, by) {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(d.Name) == "" {
		return nil, invalid("a dashboard needs a name")
	}
	for i := range d.Widgets {
		w := &d.Widgets[i]
		if !widgetTypes[w.Type] {
			return nil, invalid("unknown widget type %q", w.Type)
		}
		if w.ID == "" {
			w.ID = id.New()
		}
		if w.W < 1 || w.W > 12 {
			w.W = 6
		}
		for _, m := range w.Measures {
			if !aggs[m.Agg] {
				return nil, invalid("unknown measure %q", m.Agg)
			}
		}
	}
	if err := validReport(d.Report); err != nil {
		return nil, err
	}
	if d.ID == "" {
		d.ID, d.Owner = id.New(), by.ID
	} else {
		ds, _ := s.S.ListDashboards(ctx)
		for _, x := range ds {
			if x.ID == d.ID {
				if x.Owner != by.ID && !by.Has(RoleAdmin) {
					return nil, ErrForbidden
				}
				d.Owner = x.Owner
			}
		}
		if d.Owner == "" {
			d.Owner = by.ID
		}
	}
	d.UpdatedAt = s.Now()
	if err := s.S.PutDashboard(ctx, d); err != nil {
		return nil, err
	}
	s.audit(ctx, by, "dashboard.save", "dashboard", d.ID, map[string]any{"name": d.Name, "roles": d.Roles})
	return d, nil
}

func (s *Service) DeleteDashboard(ctx context.Context, by Actor, dashID string) error {
	ds, _ := s.S.ListDashboards(ctx)
	for _, d := range ds {
		if d.ID == dashID {
			if d.Owner != by.ID && !by.Has(RoleAdmin) {
				return ErrForbidden
			}
			return s.S.DeleteDashboard(ctx, dashID)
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
}

// Result is a table: the first column is the group, then one column per
// measure (or per split value). Charts read it as series.
type Result struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Note    string   `json:"note,omitempty"`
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

type caseRow struct {
	c   *store.Case
	get func(string) any
}

// loadCases returns the cases the person may see for the filter period.
func (s *Service) loadCases(ctx context.Context, by Actor, f DashFilter, from time.Time) ([]caseRow, string, error) {
	var keys []string
	if f.Process != "" {
		keys = []string{f.Process}
	}
	var cs []*store.Case
	var err error
	if q, ok := s.reader().(interface {
		CasesSince(context.Context, []string, time.Time, int) ([]*store.Case, error)
	}); ok {
		cs, err = q.CasesSince(ctx, keys, from, MaxDashboardCases+1)
	} else {
		cs, err = s.reader().ListCases(ctx, f.Process, "", MaxDashboardCases+1)
	}
	if err != nil {
		return nil, "", err
	}
	note := ""
	if len(cs) > MaxDashboardCases {
		cs, note = cs[:MaxDashboardCases], fmt.Sprintf("only the newest %d cases are counted", MaxDashboardCases)
	}
	now := s.Now()
	user, _ := s.S.GetUser(ctx, by.ID)
	types := map[string]CaseAccess{}
	var out []caseRow
	for _, c := range cs {
		if c.Test || (c.CreatedAt.Before(from) && c.Status != "running") {
			continue
		}
		ta, ok := types[c.ProcessKey]
		if !ok {
			ta = s.TypeAccess(ctx, by, c.ProcessKey)
			types[c.ProcessKey] = ta
		}
		if !ta.Can("view") || !s.scopeAllows(ctx, by, user, c) {
			continue
		}
		c := c
		row := caseRow{c: c}
		row.get = func(field string) any { return caseField(c, field, now) }
		if matchAll(f.Where, row.get) {
			out = append(out, row)
		}
	}
	return out, note, nil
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
	return merge(es, func(e store.AccessEntry) bool { return !scoped(e) || scopeMatches(e, c, by, user) }).Can("view") || c.CreatedBy == by.ID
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
			return c.UpdatedAt.Sub(c.CreatedAt).Hours()
		}
		return nil
	case "ageHours":
		if c.Status == "running" {
			return now.Sub(c.CreatedAt).Hours()
		}
		return nil
	case "cycleDays":
		if c.Status == "completed" {
			return c.UpdatedAt.Sub(c.CreatedAt).Hours() / 24
		}
		return nil
	case "ageDays":
		if c.Status == "running" {
			return now.Sub(c.CreatedAt).Hours() / 24
		}
		return nil
	case "created.day", "created.week", "created.month":
		return bucket(c.CreatedAt, strings.TrimPrefix(field, "created."))
	case "closed.day", "closed.week", "closed.month":
		if c.Status == "completed" || c.Status == "cancelled" {
			return bucket(c.UpdatedAt, strings.TrimPrefix(field, "closed."))
		}
		return nil
	}
	if strings.HasPrefix(field, "data.") && c.Instance != nil {
		return c.Instance.Vars[strings.TrimPrefix(field, "data.")]
	}
	return nil
}

func bucket(t time.Time, unit string) string {
	switch unit {
	case "week":
		y, w := t.ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	case "month":
		return t.Format("2006-01")
	}
	return t.Format("2006-01-02")
}

func matchAll(rules []store.ViewRule, get func(string) any) bool {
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
		return f, err == nil
	}
	return 0, false
}

// aggregate computes one measure over rows.
func aggregate(m store.Measure, rows []func(string) any) any {
	var vals []float64
	n := 0
	for _, get := range rows {
		if !matchAll(m.Where, get) {
			continue
		}
		n++
		if m.Agg != "count" {
			if f, ok := num(get(m.Field)); ok {
				vals = append(vals, f)
			}
		}
	}
	switch m.Agg {
	case "count":
		return n
	case "sum":
		t := 0.0
		for _, v := range vals {
			t += v
		}
		return round(t)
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
		return round(t / float64(len(vals)))
	case "median":
		return round(vals[len(vals)/2])
	case "p90":
		return round(vals[int(math.Ceil(float64(len(vals))*0.9))-1])
	case "min":
		return round(vals[0])
	case "max":
		return round(vals[len(vals)-1])
	}
	return nil
}

func round(f float64) float64 { return math.Round(f*100) / 100 }

func groupKey(v any) string {
	if v == nil || fmt.Sprint(v) == "" {
		return "—"
	}
	if f, ok := v.(float64); ok && f == math.Trunc(f) {
		return strconv.FormatFloat(f, 'f', 0, 64)
	}
	return fmt.Sprint(v)
}

// Query runs one widget for the person.
func (s *Service) Query(ctx context.Context, by Actor, w store.Widget, f DashFilter) (*Result, error) {
	if !s.AreaAllowed(ctx, by, "dashboards", "view") {
		return nil, ErrForbidden
	}
	if f.Days <= 0 || f.Days > 3660 {
		f.Days = 30
	}
	now := s.Now()
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -f.Days+1)
	if w.Source == "work" || w.Type == "work" || w.Type == "sla" {
		return s.queryWork(ctx, by, w, f)
	}
	if w.Type == "text" {
		return &Result{}, nil
	}
	if w.Type == "figures" && w.Compare {
		// previous period for comparison
		cur, err := s.figures(ctx, by, w, f, from, now)
		if err != nil {
			return nil, err
		}
		prev, err := s.figures(ctx, by, w, f, from.AddDate(0, 0, -f.Days), from)
		if err != nil {
			return nil, err
		}
		cur.Columns = append(cur.Columns, "Previous period")
		for i := range cur.Rows {
			cur.Rows[i] = append(cur.Rows[i], prev.Rows[i][1])
		}
		return cur, nil
	}
	if w.Type == "figures" {
		return s.figures(ctx, by, w, f, from, now)
	}
	rows, note, err := s.loadCases(ctx, by, f, from)
	if err != nil {
		return nil, err
	}
	var gets []func(string) any
	for _, r := range rows {
		if matchAll(w.Where, r.get) {
			gets = append(gets, r.get)
		}
	}
	if w.Type == "cases" {
		return casesTable(gets, w, note), nil
	}
	return groupTable(gets, w, note, s.processNames(ctx)), nil
}

func (s *Service) figures(ctx context.Context, by Actor, w store.Widget, f DashFilter, from, to time.Time) (*Result, error) {
	rows, note, err := s.loadCases(ctx, by, f, from)
	if err != nil {
		return nil, err
	}
	var gets []func(string) any
	for _, r := range rows {
		if !r.c.CreatedAt.After(to) && matchAll(w.Where, r.get) {
			gets = append(gets, r.get)
		}
	}
	out := &Result{Columns: []string{"Figure", "Value"}, Note: note}
	for _, m := range w.Measures {
		out.Rows = append(out.Rows, []any{m.Label, aggregate(m, gets)})
	}
	return out, nil
}

func (s *Service) processNames(ctx context.Context) map[string]string {
	out := map[string]string{}
	for k, v := range s.stageNames(ctx, "") {
		out["stage:"+k] = v
	}
	orgFields := false
	if ps, err := s.S.ListProcesses(ctx); err == nil {
		for _, p := range ps {
			out[p.Key] = p.Name
			vs, _ := s.S.ListVersions(ctx, p.Key)
			for _, v := range vs {
				if v.Model == nil {
					continue
				}
				for _, f := range v.Model.Data {
					for _, o := range f.Options { // option labels for data.<field> groups
						out["data."+f.Key+":"+o.Value] = o.Label
					}
					if f.Type == "org" {
						out["orgfield:data."+f.Key] = "1"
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

// groupTable groups rows by w.GroupBy (and w.SplitBy) and computes measures.
func groupTable(gets []func(string) any, w store.Widget, note string, names map[string]string) *Result {
	label := func(field string, v any) string {
		k := groupKey(v)
		if (field == "processKey" || field == "caseType") && names[k] != "" {
			return names[k]
		}
		if field == "stage" && names["stage:"+k] != "" {
			return names["stage:"+k]
		}
		if names[field+":"+k] != "" {
			return names[field+":"+k]
		}
		if names["orgfield:"+field] != "" && names["org:"+k] != "" {
			return names["org:"+k]
		}
		return k
	}
	ms := w.Measures
	if len(ms) == 0 {
		ms = []store.Measure{{Label: "Cases", Agg: "count"}}
	}
	if w.GroupBy == "" {
		r := &Result{Columns: []string{""}, Note: note}
		row := []any{"All"}
		for _, m := range ms {
			r.Columns = append(r.Columns, m.Label)
			row = append(row, aggregate(m, gets))
		}
		r.Rows = [][]any{row}
		return r
	}
	groups := map[string][]func(string) any{}
	var order []string
	splits := map[string]bool{}
	for _, g := range gets {
		v := g(w.GroupBy)
		if v == nil && strings.HasPrefix(w.GroupBy, "closed.") {
			continue // not closed: no place on a "closed" timeline
		}
		k := label(w.GroupBy, v)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], g)
		if w.SplitBy != "" {
			splits[label(w.SplitBy, g(w.SplitBy))] = true
		}
	}
	timeline := strings.Contains(w.GroupBy, ".day") || strings.Contains(w.GroupBy, ".week") || strings.Contains(w.GroupBy, ".month")
	sort.SliceStable(order, func(i, j int) bool {
		if timeline {
			return order[i] < order[j]
		}
		return len(groups[order[i]]) > len(groups[order[j]])
	})
	limit := w.Limit
	if limit <= 0 {
		limit = 50
	}
	if !timeline && len(order) > limit {
		order = order[:limit]
	}
	r := &Result{Columns: []string{w.GroupBy}, Note: note}
	if w.SplitBy != "" {
		var sv []string
		for k := range splits {
			sv = append(sv, k)
		}
		sort.Strings(sv)
		m := ms[0]
		r.Columns = append(r.Columns, sv...)
		for _, k := range order {
			row := []any{k}
			for _, v := range sv {
				var sub []func(string) any
				for _, g := range groups[k] {
					if label(w.SplitBy, g(w.SplitBy)) == v {
						sub = append(sub, g)
					}
				}
				row = append(row, aggregate(m, sub))
			}
			r.Rows = append(r.Rows, row)
		}
		return r
	}
	for _, m := range ms {
		r.Columns = append(r.Columns, m.Label)
	}
	for _, k := range order {
		row := []any{k}
		for _, m := range ms {
			row = append(row, aggregate(m, groups[k]))
		}
		r.Rows = append(r.Rows, row)
	}
	return r
}

func casesTable(gets []func(string) any, w store.Widget, note string) *Result {
	limit := w.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	r := &Result{Columns: []string{"Case", "Title", "Stage", "Status", "_id"}, Note: note}
	for i, g := range gets {
		if i >= limit {
			break
		}
		r.Rows = append(r.Rows, []any{g("number"), g("title"), g("stage"), g("status"), g("id")})
	}
	return r
}

// queryWork: open work items (table, SLA bar or grouped counts).
func (s *Service) queryWork(ctx context.Context, by Actor, w store.Widget, f DashFilter) (*Result, error) {
	ws, err := s.reader().ListWork(ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		return nil, err
	}
	now := s.Now()
	cases := map[string]*store.Case{}
	user, _ := s.S.GetUser(ctx, by.ID)
	var gets []func(string) any
	var items []*store.Work
	for _, wk := range ws {
		if wk.Test {
			continue
		}
		c, ok := cases[wk.CaseID]
		if !ok {
			c, _ = s.reader().GetCase(ctx, wk.CaseID)
			cases[wk.CaseID] = c
		}
		if c == nil || (f.Process != "" && c.ProcessKey != f.Process) || !s.TypeAccess(ctx, by, c.ProcessKey).Can("view") || !s.scopeAllows(ctx, by, user, c) {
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
				return wk.Role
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
			return caseField(c, field, now)
		}
		if matchAll(f.Where, get) && matchAll(w.Where, get) {
			gets, items = append(gets, get), append(items, wk)
		}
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
		r := &Result{Columns: []string{"Case", "Step", "Assignee", "Days late", "_id"}}
		for n, i := range idx {
			if n >= limit {
				break
			}
			wk := items[i]
			r.Rows = append(r.Rows, []any{wk.CaseNumber, wk.Name, wk.Assignee, gets[i]("lateDays"), wk.CaseID})
		}
		return r, nil
	}
	return groupTable(gets, w, "", s.processNames(ctx)), nil
}
