package app

// Exports: the case list and report templates as tables, PDF and Excel, and
// e-mail with attachments. Every export works out rows as the person asking
// (or, for a schedule, the owner) may see them: case access, scopes and
// field-level redaction all apply.

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/report"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// MaxExportRows caps one export.
const MaxExportRows = 20000

// File is a generated download.
type File struct {
	Name string
	Type string
	Data []byte
}

const (
	TypePDF  = "application/pdf"
	TypeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

var reFileBad = regexp.MustCompile(`[^\p{L}\p{N}._ -]+`)

func fileName(base, ext string, at time.Time) string {
	b := strings.TrimSpace(reFileBad.ReplaceAllString(base, ""))
	if b == "" {
		b = "report"
	}
	return fmt.Sprintf("%s %s.%s", b, at.Format("2006-01-02"), ext)
}

// ---------------------------------------------------------------- columns

// ExportColumn is a column the case list and report templates can show.
type ExportColumn struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Numeric bool   `json:"numeric,omitempty"`
}

var builtinColumns = []ExportColumn{
	{Key: "number", Label: "Case number"}, {Key: "title", Label: "Title"}, {Key: "caseType", Label: "Type"},
	{Key: "stage", Label: "Stage"}, {Key: "status", Label: "Status"}, {Key: "createdAt", Label: "Created"},
	{Key: "updatedAt", Label: "Updated"}, {Key: "dueAt", Label: "Due"}, {Key: "assignee", Label: "Assignee"},
	{Key: "createdBy", Label: "Created by"}, {Key: "ageDays", Label: "Age (days)", Numeric: true},
	{Key: "cycleDays", Label: "Cycle time (days)", Numeric: true},
}

// ExportColumns lists the built-in columns, organisation when a case type
// has an organisation field, and every published data field.
func (s *Service) ExportColumns(ctx context.Context) ([]ExportColumn, error) {
	fs, err := s.WorkFields(ctx)
	if err != nil {
		return nil, err
	}
	out := append([]ExportColumn{}, builtinColumns...)
	for _, f := range fs {
		if f.Type == "org" {
			out = append(out, ExportColumn{Key: "organisation", Label: "Organisation"})
			break
		}
	}
	for _, f := range fs {
		out = append(out, ExportColumn{Key: "data." + f.Key, Label: firstNonEmpty(f.Label, f.Key), Numeric: f.Type == "number" || f.Type == "money"})
	}
	return out, nil
}

func columnLabels(ctx context.Context, s *Service, keys []string) []string {
	cols, _ := s.ExportColumns(ctx)
	byKey := map[string]string{}
	for _, c := range cols {
		byKey[c.Key] = c.Label
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = firstNonEmpty(byKey[k], strings.TrimPrefix(k, "data."))
	}
	return out
}

// ---------------------------------------------------------------- case rows

// caseCtx resolves names and open work once per export.
type caseCtx struct {
	s        *Service
	by       Actor
	now      time.Time
	names    dashNames
	work     map[string][]*store.Work
	users    map[string]string
	orgKeys  []string
	needVars bool
}

func (s *Service) newCaseCtx(ctx context.Context, by Actor, needVars bool) *caseCtx {
	cc := &caseCtx{s: s, by: by, now: s.Now(), names: s.processNames(ctx),
		work: map[string][]*store.Work{}, users: map[string]string{}, needVars: needVars}
	if ws, err := s.reader().ListWork(ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}}); err == nil {
		for _, w := range ws {
			cc.work[w.CaseID] = append(cc.work[w.CaseID], w)
		}
	}
	if fs, err := s.WorkFields(ctx); err == nil {
		for _, f := range fs {
			if f.Type == "org" {
				cc.orgKeys = append(cc.orgKeys, f.Key)
			}
		}
	}
	return cc
}

func (cc *caseCtx) userName(ctx context.Context, id string) string {
	if n, ok := cc.users[id]; ok {
		return n
	}
	n := id
	if u, err := cc.s.S.GetUser(ctx, id); err == nil && u != nil && u.Name != "" {
		n = u.Name
	}
	cc.users[id] = n
	return n
}

// caseRec is one visible case with lazily worked-out values.
type caseRec struct {
	c        *store.Case
	assignee []string
	due      *time.Time
	vars     map[string]any
}

func (cc *caseCtx) rec(ctx context.Context, c *store.Case) *caseRec {
	r := &caseRec{c: c}
	for _, w := range cc.work[c.ID] {
		if w.Assignee != "" && !contains(r.assignee, w.Assignee) {
			r.assignee = append(r.assignee, w.Assignee)
		}
		if w.DueAt != nil && (r.due == nil || w.DueAt.Before(*r.due)) {
			d := *w.DueAt
			r.due = &d
		}
	}
	if cc.needVars && c.Instance != nil {
		r.vars, _ = cc.s.RedactVars(ctx, cc.by, c, c.Instance.Vars, "")
	}
	return r
}

// value returns a column's raw value (times stay times, numbers numbers).
func (cc *caseCtx) value(ctx context.Context, r *caseRec, key string) any {
	c := r.c
	switch key {
	case "caseType", "processKey":
		return firstNonEmpty(cc.names[c.ProcessKey], c.ProcessKey)
	case "stage":
		return cc.names.label(c.ProcessKey, "stage", c.Stage)
	case "createdAt":
		return c.CreatedAt
	case "updatedAt":
		return c.UpdatedAt
	case "dueAt":
		if r.due == nil {
			return nil
		}
		return *r.due
	case "assignee":
		names := make([]string, len(r.assignee))
		for i, a := range r.assignee {
			names[i] = cc.userName(ctx, a)
		}
		return strings.Join(names, ", ")
	case "createdBy":
		return cc.userName(ctx, c.CreatedBy)
	case "organisation":
		for _, k := range cc.orgKeys {
			if v, ok := r.vars[k]; ok && v != nil && v != "" {
				return cc.names.label(c.ProcessKey, "data."+k, v)
			}
		}
		return nil
	case "ageDays", "cycleDays":
		if v, ok := caseField(c, key, cc.now).(float64); ok {
			return round(v)
		}
		return nil
	}
	if strings.HasPrefix(key, "data.") {
		v := cc.data(r, key)
		switch x := v.(type) {
		case string:
			if x == "" {
				return x
			}
			return cc.names.label(c.ProcessKey, key, x)
		case []any: // several choices
			words := make([]string, len(x))
			for i, o := range x {
				if s, ok := o.(string); ok {
					words[i] = cc.names.label(c.ProcessKey, key, s)
				} else {
					return report.Cell(fmt.Sprint(x))
				}
			}
			return strings.Join(words, ", ")
		case map[string]any:
			return report.Cell(fmt.Sprint(x))
		}
		return v
	}
	return caseField(c, key, cc.now)
}

// data is a value of the case data as it is stored, or the month, quarter ...
// of a date in it.
func (cc *caseCtx) data(r *caseRec, key string) any {
	if d, unit := timeField(key); unit != "" {
		if t, ok := dateOf(cc.data(r, d)); ok {
			return bucket(t, unit)
		}
		return nil
	}
	k := strings.TrimPrefix(key, "data.")
	if table, col, inner := strings.Cut(k, "."); inner { // the total of a table, or its rows
		return columnTotal(r.vars[table], col)
	}
	return r.vars[k]
}

func (cc *caseCtx) getter(ctx context.Context, r *caseRec) func(string) any {
	return func(f string) any {
		switch f {
		case "assignee":
			return strings.Join(r.assignee, ",")
		case "processKey", "caseType":
			return r.c.ProcessKey
		case "stage":
			return r.c.Stage
		case "organisation":
			for _, k := range cc.orgKeys {
				if v := r.vars[k]; v != nil && v != "" {
					return v
				}
			}
			return nil
		}
		if strings.HasPrefix(f, "data.") { // rules hold what is stored, not the words for it
			return cc.data(r, f)
		}
		return cc.value(ctx, r, f)
	}
}

func needsVars(keys ...[]string) bool {
	for _, ks := range keys {
		for _, k := range ks {
			if k == "organisation" || strings.HasPrefix(k, "data.") {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------- case list

// CaseListFilter is the filtered case list as the Cases screens show it.
type CaseListFilter struct {
	Process    string           `json:"process,omitempty"`
	Status     string           `json:"status,omitempty"`
	Stage      string           `json:"stage,omitempty"`
	Assignee   string           `json:"assignee,omitempty"`
	SLA        string           `json:"sla,omitempty"` // overdue
	Q          string           `json:"q,omitempty"`
	FiscalYear int              `json:"fiscalYear,omitempty"`
	Mine       bool             `json:"mine,omitempty"`
	From       *time.Time       `json:"from,omitempty"` // created on or after
	To         *time.Time       `json:"to,omitempty"`
	Where      []store.ViewRule `json:"where,omitempty"`
	Columns    []string         `json:"columns"`
	Title      string           `json:"title,omitempty"`
}

var defaultCaseColumns = []string{"number", "title", "caseType", "stage", "status", "createdAt", "dueAt", "assignee"}

// CaseList returns the visible cases matching f as a table.
func (s *Service) CaseList(ctx context.Context, by Actor, f CaseListFilter) (*report.Table, string, error) {
	cols := f.Columns
	if len(cols) == 0 {
		cols = defaultCaseColumns
	}
	cs, err := s.reader().ListCases(ctx, f.Process, "", MaxExportRows*2)
	if err != nil {
		return nil, "", err
	}
	cc := s.newCaseCtx(ctx, by, needsVars(cols, ruleFields(f.Where)))
	q := strings.ToLower(f.Q)
	t := &report.Table{Title: firstNonEmpty(f.Title, "Cases"), Columns: columnLabels(ctx, s, cols)}
	note := ""
	for _, c := range cs {
		if in := engine.AppOf(ctx); in != "" && c.App != in {
			continue
		}
		if c.Test || f.Status != "" && c.Status != f.Status || f.Stage != "" && c.Stage != f.Stage ||
			f.FiscalYear != 0 && c.FiscalYear != f.FiscalYear || f.Mine && c.CreatedBy != by.ID ||
			f.From != nil && c.CreatedAt.Before(*f.From) || f.To != nil && c.CreatedAt.After(*f.To) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.Number+" "+c.Title), q) {
			continue
		}
		if !s.Access(ctx, by, c).Can("view") {
			continue
		}
		r := cc.rec(ctx, c)
		if f.Assignee != "" && !contains(r.assignee, f.Assignee) {
			continue
		}
		if f.SLA == "overdue" && (r.due == nil || !r.due.Before(cc.now)) {
			continue
		}
		if !matchAll(f.Where, cc.getter(ctx, r)) {
			continue
		}
		if len(t.Rows) >= MaxExportRows {
			note = fmt.Sprintf("only the first %d cases are included", MaxExportRows)
			break
		}
		row := make([]any, len(cols))
		for i, k := range cols {
			row[i] = cc.value(ctx, r, k)
		}
		t.Rows = append(t.Rows, row)
	}
	return t, note, nil
}

func ruleFields(rs []store.ViewRule) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Field
	}
	return out
}

// ExportCases renders the case list as xlsx or pdf.
func (s *Service) ExportCases(ctx context.Context, by Actor, f CaseListFilter, format string) (*File, error) {
	t, note, err := s.CaseList(ctx, by, f)
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, by, "export.cases", "export", f.Process, map[string]any{"format": format, "filter": caseFilterText(s, ctx, f), "rows": len(t.Rows)}); err != nil {
		return nil, err
	}
	now := s.Now()
	if format == "xlsx" {
		b, err := report.XLSX(*t)
		if err != nil {
			return nil, err
		}
		return &File{Name: fileName(t.Title, "xlsx", now), Type: TypeXLSX, Data: b}, nil
	}
	if format != "pdf" {
		return nil, invalid("format must be pdf or xlsx")
	}
	d, err := report.NewDoc(len(t.Columns) > 5, t.Title+" · "+now.Format("2 Jan 2006 15:04"))
	if err != nil {
		return nil, err
	}
	d.Title(t.Title)
	d.Subtitle(strings.Join(nonEmpty(caseFilterText(s, ctx, f), fmt.Sprintf("%d cases", len(t.Rows)), note), " · "))
	tt := *t
	tt.Title = ""
	d.Table(tt)
	b, err := d.Bytes()
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName(t.Title, "pdf", now), Type: TypePDF, Data: b}, nil
}

func nonEmpty(xs ...string) []string {
	var out []string
	for _, x := range xs {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func caseFilterText(s *Service, ctx context.Context, f CaseListFilter) string {
	var parts []string
	if f.Process != "" {
		parts = append(parts, "Type: "+firstNonEmpty(s.processNames(ctx)[f.Process], f.Process))
	}
	if f.Status != "" {
		parts = append(parts, "Status: "+f.Status)
	}
	if f.Stage != "" {
		parts = append(parts, "Stage: "+firstNonEmpty(s.stageNames(ctx, f.Process)[f.Stage], f.Stage))
	}
	if f.Q != "" {
		parts = append(parts, "Search: "+f.Q)
	}
	if f.SLA == "overdue" {
		parts = append(parts, "Overdue only")
	}
	if f.Mine {
		parts = append(parts, "Started by me")
	}
	return strings.Join(parts, " · ")
}

// ---------------------------------------------------------------- report templates

func templateVisible(t *store.ReportTemplate, by Actor) bool {
	return by.Has(RoleAdmin) || t.Owner == by.ID || anyRole(by, t.Roles)
}

// ReportTemplates lists the templates the person may run.
func (s *Service) ReportTemplates(ctx context.Context, by Actor) ([]*store.ReportTemplate, error) {
	ts, err := s.S.ListReportTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := []*store.ReportTemplate{}
	for _, t := range ts {
		if templateVisible(t, by) {
			out = append(out, t)
		}
	}
	return out, nil
}

// ReportTemplate returns one template.
func (s *Service) ReportTemplate(ctx context.Context, by Actor, tid string) (*store.ReportTemplate, error) {
	ts, err := s.S.ListReportTemplates(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		if t.ID == tid {
			if !templateVisible(t, by) {
				return nil, ErrForbidden
			}
			return t, nil
		}
	}
	return nil, store.ErrNotFound
}

func isTimeline(field string) bool { _, unit := timeField(field); return unit != "" }

func validTemplate(t *store.ReportTemplate) error {
	if strings.TrimSpace(t.Name) == "" {
		return invalid("give the report a name")
	}
	if len(t.Columns) == 0 {
		return invalid("choose at least one column")
	}
	if !contains([]string{"", "created", "updated", "closed"}, t.DateField) && dataField(t.DateField) == "" {
		return invalid("choose the date the period applies to")
	}
	return validReport(t.Schedule)
}

// MayBuildReports: administrators, and whoever may build dashboards.
func (s *Service) MayBuildReports(ctx context.Context, by Actor) bool {
	return by.Has(RoleAdmin) || s.canBuildDashboards(ctx, by)
}

// ownReport reports whether a person may change a template that is there.
func (s *Service) ownReport(ctx context.Context, by Actor, tid string) error {
	if !s.MayBuildReports(ctx, by) {
		return ErrForbidden
	}
	ts, err := s.S.ListReportTemplates(ctx)
	if err != nil {
		return err
	}
	for _, t := range ts {
		if t.ID == tid && t.Owner != by.ID && !by.Has(RoleAdmin) {
			return ErrForbidden
		}
	}
	return nil
}

// SaveReportTemplate creates a template, or changes one's own (administrators
// every one).
func (s *Service) SaveReportTemplate(ctx context.Context, by Actor, t *store.ReportTemplate) (*store.ReportTemplate, error) {
	if err := s.ownReport(ctx, by, t.ID); err != nil {
		return nil, err
	}
	if err := validTemplate(t); err != nil {
		return nil, err
	}
	if t.ID == "" {
		t.ID = id.New()
		t.Owner = by.ID
	} else if old, err := s.ReportTemplate(ctx, by, t.ID); err == nil {
		t.Owner = firstNonEmpty(old.Owner, by.ID)
		if t.Schedule != nil && old.Schedule != nil {
			t.Schedule.LastSent, t.Schedule.App = old.Schedule.LastSent, old.Schedule.App
		}
	} else {
		t.Owner = by.ID
	}
	if in := engine.AppOf(ctx); in != "" && t.Schedule != nil {
		t.Schedule.App = in
	}
	t.UpdatedAt = s.Now()
	if err := s.record(ctx, by, "report.save", "report", t.ID, map[string]any{"name": t.Name, "schedule": t.Schedule}, func(ctx context.Context) error { return s.S.PutReportTemplate(ctx, t) }); err != nil {
		return nil, err
	}
	return t, nil
}

// DeleteReportTemplate removes a template (its owner, administrators).
func (s *Service) DeleteReportTemplate(ctx context.Context, by Actor, tid string) error {
	if err := s.ownReport(ctx, by, tid); err != nil {
		return err
	}
	return s.record(ctx, by, "report.delete", "report", tid, nil, func(ctx context.Context) error { return s.S.DeleteReportTemplate(ctx, tid) })
}

// ReportGroup is one group of a report run.
type ReportGroup struct {
	Key   string   `json:"key"`
	Count int      `json:"count"`
	Sums  []any    `json:"sums"`
	Rows  [][]any  `json:"rows"`
	IDs   []string `json:"ids"` // the case of each row
}

// ReportRun is a template worked out for one period.
type ReportRun struct {
	Name       string        `json:"name"`
	From       time.Time     `json:"from"`
	To         time.Time     `json:"to"`
	GroupBy    string        `json:"groupBy,omitempty"`
	GroupLabel string        `json:"groupLabel,omitempty"`
	Columns    []string      `json:"columns"`
	Keys       []string      `json:"keys"`   // what each column holds
	Totals     []string      `json:"totals"` // labels of the summed columns
	Groups     []ReportGroup `json:"groups"`
	Count      int           `json:"count"`
	Sums       []any         `json:"sums"`
	Note       string        `json:"note,omitempty"`
	totalKeys  []string
}

func groupLabel(key string) string {
	switch d, unit := timeField(key); d {
	case "created":
		return "Created (" + unitWords[unit] + ")"
	case "closed":
		return "Closed (" + unitWords[unit] + ")"
	case "fiscalYear":
		return "Budget year"
	}
	for _, c := range builtinColumns {
		if c.Key == key {
			return c.Label
		}
	}
	if key == "organisation" {
		return "Organisation"
	}
	return strings.TrimPrefix(key, "data.")
}

func numVal(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x)
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", ""), 64)
		return f, err == nil
	}
	return 0, false
}

// RunReportTemplate works out a template as by may see it. from/to override
// the template's period when set.
func (s *Service) RunReportTemplate(ctx context.Context, by Actor, t *store.ReportTemplate, fromS, toS string) (*ReportRun, error) {
	if err := validTemplate(&store.ReportTemplate{Name: firstNonEmpty(t.Name, "x"), Columns: t.Columns, DateField: t.DateField}); err != nil {
		return nil, err
	}
	now := s.Now()
	from := now.AddDate(0, 0, -30)
	if v := firstNonEmpty(fromS, t.From); v != "" {
		from = resolveRel(v, now)
	}
	to := now
	if v := firstNonEmpty(toS, t.To); v != "" {
		to = resolveRel(v, now)
	}
	if !to.After(from) {
		return nil, invalid("the period ends before it starts")
	}
	run := &ReportRun{Name: t.Name, From: from, To: to, GroupBy: t.GroupBy, Columns: columnLabels(ctx, s, t.Columns), Keys: t.Columns}
	if t.GroupBy != "" {
		run.GroupLabel = groupLabel(t.GroupBy)
		if d, unit := timeField(t.GroupBy); unit != "" && dataField(d) != "" {
			run.GroupLabel = columnLabels(ctx, s, []string{d})[0] + " (" + unitWords[unit] + ")"
		} else if lbl := columnLabels(ctx, s, []string{t.GroupBy})[0]; unit == "" && lbl != "" {
			run.GroupLabel = lbl
		}
	}
	for _, k := range t.Totals {
		if contains(t.Columns, k) {
			run.totalKeys = append(run.totalKeys, k)
		}
	}
	run.Totals = columnLabels(ctx, s, run.totalKeys)
	var types, dates []string
	if t.Process != "" {
		types = []string{t.Process}
	}
	if k := dataField(t.DateField); k != "" {
		dates = []string{k}
	}
	cs, err := s.reader().CasesSince(ctx, types, startOfDay(from), dates, MaxExportRows*2)
	if err != nil {
		return nil, err
	}
	cc := s.newCaseCtx(ctx, by, needsVars(t.Columns, []string{t.GroupBy, t.DateField}, ruleFields(t.Where)))
	groups := map[string]*ReportGroup{}
	group := func(k string) *ReportGroup {
		g, ok := groups[k]
		if !ok {
			g = &ReportGroup{Key: k, Rows: [][]any{}, IDs: []string{}}
			groups[k] = g
		}
		return g
	}
	if d, unit := timeField(t.GroupBy); d == "created" || d == "closed" {
		for d := from; !d.After(to) && len(groups) < 1000; d = d.AddDate(0, 0, 1) {
			group(bucket(d, unit))
		}
	}
	for _, c := range cs {
		if in := engine.AppOf(ctx); c.Test || (in != "" && c.App != in) {
			continue
		}
		if t.DateField == "updated" && (c.UpdatedAt.Before(from) || c.UpdatedAt.After(to)) {
			continue
		}
		if !s.Access(ctx, by, c).Can("view") {
			continue
		}
		r := cc.rec(ctx, c)
		get := cc.getter(ctx, r)
		if t.DateField != "updated" && !inPeriod(c, get, firstNonEmpty(t.DateField, "created"), from, to) {
			continue
		}
		if !matchAll(t.Where, get) {
			continue
		}
		if run.Count >= MaxExportRows {
			run.Note = fmt.Sprintf("only the first %d cases are included", MaxExportRows)
			break
		}
		key := ""
		if t.GroupBy != "" {
			key = report.Cell(cc.value(ctx, r, t.GroupBy))
		}
		g := group(key)
		row := make([]any, len(t.Columns))
		for i, k := range t.Columns {
			row[i] = cc.value(ctx, r, k)
		}
		g.Rows, g.IDs = append(g.Rows, row), append(g.IDs, c.ID)
		g.Count++
		run.Count++
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if (keys[i] == "") != (keys[j] == "") {
			return keys[j] == ""
		}
		return keys[i] < keys[j]
	})
	idx := make([]int, len(run.totalKeys))
	for i, k := range run.totalKeys {
		for j, c := range t.Columns {
			if c == k {
				idx[i] = j
			}
		}
	}
	grand := make([]float64, len(idx))
	for _, k := range keys {
		g := groups[k]
		sums := make([]float64, len(idx))
		for _, row := range g.Rows {
			for i, j := range idx {
				if v, ok := numVal(row[j]); ok {
					sums[i] += v
				}
			}
		}
		g.Sums = make([]any, len(sums))
		for i, v := range sums {
			g.Sums[i] = round(v)
			grand[i] += v
		}
		if g.Key == "" && t.GroupBy != "" {
			g.Key = "(none)"
		}
		run.Groups = append(run.Groups, *g)
	}
	run.Sums = make([]any, len(grand))
	for i, v := range grand {
		run.Sums[i] = round(v)
	}
	if run.Groups == nil {
		run.Groups = []ReportGroup{}
	}
	return run, nil
}

// SummaryTable is one row per group with the count and sums, and a total row.
func (r *ReportRun) SummaryTable() report.Table {
	cols := append([]string{firstNonEmpty(r.GroupLabel, "Group"), "Cases"}, r.Totals...)
	t := report.Table{Title: "Summary", Columns: cols}
	for _, g := range r.Groups {
		t.Rows = append(t.Rows, append([]any{timeWords(r.GroupBy, g.Key), float64(g.Count)}, g.Sums...))
	}
	t.Totals = append([]any{"Total", float64(r.Count)}, r.Sums...)
	return t
}

// DetailTable lists every case, with the group as the first column when grouped.
func (r *ReportRun) DetailTable() report.Table {
	t := report.Table{Title: "Cases", Columns: r.Columns}
	if r.GroupBy != "" {
		t.Columns = append([]string{r.GroupLabel}, r.Columns...)
	}
	for _, g := range r.Groups {
		for _, row := range g.Rows {
			if r.GroupBy != "" {
				row = append([]any{timeWords(r.GroupBy, g.Key)}, row...)
			}
			t.Rows = append(t.Rows, row)
		}
	}
	return t
}

// Files renders the run as PDF and / or Excel.
func (r *ReportRun) Files(formats []string, now time.Time) ([]File, error) {
	var out []File
	for _, f := range formats {
		switch f {
		case "xlsx":
			tables := []report.Table{}
			if r.GroupBy != "" || len(r.Totals) > 0 {
				tables = append(tables, r.SummaryTable())
			}
			tables = append(tables, r.DetailTable())
			b, err := report.XLSX(tables...)
			if err != nil {
				return nil, err
			}
			out = append(out, File{Name: fileName(r.Name, "xlsx", now), Type: TypeXLSX, Data: b})
		case "pdf":
			b, err := r.PDF(now)
			if err != nil {
				return nil, err
			}
			out = append(out, File{Name: fileName(r.Name, "pdf", now), Type: TypePDF, Data: b})
		default:
			return nil, invalid("format must be pdf or xlsx")
		}
	}
	return out, nil
}

// PDF prints the summary, a chart of cases per group and each group's cases.
func (r *ReportRun) PDF(now time.Time) ([]byte, error) {
	d, err := report.NewDoc(len(r.Columns) > 5, r.Name+" · "+now.Format("2 Jan 2006 15:04"))
	if err != nil {
		return nil, err
	}
	d.Title(r.Name)
	d.Subtitle(strings.Join(nonEmpty(r.From.Format("2 Jan 2006 15:04")+" to "+r.To.Format("2 Jan 2006 15:04"), fmt.Sprintf("%d cases", r.Count), r.Note), " · "))
	if r.GroupBy != "" || len(r.Totals) > 0 {
		d.Table(r.SummaryTable())
	}
	if r.GroupBy != "" && len(r.Groups) > 1 {
		ch := report.Chart{Title: "Cases per " + strings.ToLower(r.GroupLabel), Kind: "bars", Series: []report.Series{{Name: "Cases"}}}
		if isTimeline(r.GroupBy) {
			ch.Kind = "lines"
		}
		for _, g := range r.Groups {
			ch.Labels = append(ch.Labels, timeWords(r.GroupBy, g.Key))
			ch.Series[0].Values = append(ch.Series[0].Values, float64(g.Count))
		}
		d.Chart(ch)
	}
	printed := 0
	for _, g := range r.Groups {
		if len(g.Rows) == 0 {
			continue
		}
		t := report.Table{Title: "Cases", Columns: r.Columns, Rows: g.Rows}
		if r.GroupBy != "" {
			t.Title = fmt.Sprintf("%s: %s (%d)", r.GroupLabel, timeWords(r.GroupBy, g.Key), g.Count)
		}
		if len(r.totalKeys) > 0 {
			t.Totals = make([]any, len(r.Columns))
			t.Totals[0] = "Total"
			for i, k := range r.Totals {
				for j, c := range r.Columns {
					if c == k && j > 0 {
						t.Totals[j] = g.Sums[i]
					}
				}
			}
		}
		if printed+len(t.Rows) > 5000 {
			d.Text("Further cases are in the Excel export.")
			break
		}
		printed += len(t.Rows)
		d.Table(t)
	}
	return d.Bytes()
}

// SendReportTemplateNow e-mails a template's report immediately.
func (s *Service) SendReportTemplateNow(ctx context.Context, by Actor, tid string) error {
	t, err := s.ReportTemplate(ctx, by, tid)
	if err != nil {
		return err
	}
	if t.Owner != by.ID && !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	if t.Schedule == nil || len(t.Schedule.Emails) == 0 {
		return invalid("add e-mail addresses to the schedule first")
	}
	return s.sendTemplate(ctx, t)
}

func (s *Service) sendTemplate(ctx context.Context, t *store.ReportTemplate) error {
	ctx = engine.WithApp(ctx, s.reportApp(ctx, t.Schedule, ""))
	by := s.ownerActor(ctx, t.Owner)
	run, err := s.RunReportTemplate(ctx, by, t, "", "")
	if err != nil {
		return err
	}
	formats := t.Schedule.Formats
	if len(formats) == 0 {
		formats = []string{"pdf", "xlsx"}
	}
	now := s.Now()
	files, err := run.Files(formats, now)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s to %s\n%d cases\n", t.Name, run.From.Format("2 Jan 2006 15:04"), run.To.Format("2 Jan 2006 15:04"), run.Count)
	if run.GroupBy != "" {
		for _, g := range run.Groups {
			fmt.Fprintf(&b, "  %-30s %d\n", timeWords(run.GroupBy, g.Key), g.Count)
		}
	}
	if base := webBase(); base != "" {
		fmt.Fprintf(&b, "%s%s%s\n", base, s.TenantPath(ctx), appLink(engine.AppOf(ctx), "/dashboards/reports/"+t.ID))
	}
	subject := firstNonEmpty(t.Schedule.Subject, "Report: "+t.Name)
	if err := s.queueMail(ctx, t.Schedule.Emails, subject, b.String(), files); err != nil {
		return err
	}
	s.writeLog(ctx, "report.sent", fmt.Sprintf("Report %s sent to %d recipients", t.Name, len(t.Schedule.Emails)), map[string]any{"report": t.Name})
	return nil
}

func (s *Service) queueMail(ctx context.Context, to []string, subject, body string, files []File) error {
	att := make([]store.MailFile, len(files))
	for i, f := range files {
		att[i] = store.MailFile{Name: f.Name, Type: f.Type, Data: f.Data}
	}
	now := s.Now()
	for _, addr := range to {
		if err := s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", To: addr, Subject: subject, Body: body,
			Attachments: att, Status: "pending", NextRunAt: now, CreatedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

// runTemplateSchedules sends template reports whose time has come.
func (s *Service) runTemplateSchedules(ctx context.Context) int {
	ts, err := s.S.ListReportTemplates(ctx)
	if err != nil {
		return 0
	}
	now := s.Now()
	n := 0
	for _, t := range ts {
		r := t.Schedule
		if r == nil || !r.Enabled || len(r.Emails) == 0 {
			continue
		}
		slot := lastSlot(r, now)
		if r.LastSent != nil && !r.LastSent.Before(slot) {
			continue
		}
		if r.LastSent == nil && now.Sub(slot) > time.Hour {
			at := now
			r.LastSent = &at
			_ = s.S.PutReportTemplate(ctx, t)
			continue
		}
		if err := s.sendTemplate(ctx, t); err != nil {
			s.writeLog(ctx, "report.failed", fmt.Sprintf("Report %s failed: %v", t.Name, err), map[string]any{"report": t.Name})
			continue
		}
		at := now
		r.LastSent = &at
		_ = s.S.PutReportTemplate(ctx, t)
		n++
	}
	return n
}
