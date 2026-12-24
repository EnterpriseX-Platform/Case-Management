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
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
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
	// Decimals the numbers are written with; the unit stands in the label.
	Decimals *int `json:"decimals,omitempty"`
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
		out = append(out, ExportColumn{Key: "data." + f.Key, Label: labelUnit(f), Numeric: f.Type == "number" || f.Type == "money", Decimals: f.Decimals})
	}
	return append(out, s.moreColumns(ctx, out)...), nil
}

func columnLabels(ctx context.Context, s *Service, lang string, keys []string) []string {
	ctx = WithLang(ctx, lang)
	var names dashNames
	cols, _ := s.ExportColumns(ctx)
	byKey := map[string]string{}
	for _, c := range cols {
		byKey[c.Key] = c.Label
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		if out[i] = byKey[k]; out[i] == "" { // a column of a table, or a field of a version no longer in use
			if names == nil {
				names = s.processNames(ctx)
			}
			out[i] = firstNonEmpty(names["field:"+k], strings.TrimPrefix(k, "data."))
		}
		out[i] = exportSay(lang, out[i])
	}
	return out
}

// columnDecimals are the decimals of the columns that have some, by place. As
// with amounts the case type says it, also of the columns of its tables.
func columnDecimals(ctx context.Context, s *Service, process string, keys []string) map[int]int {
	cols, _ := s.ExportColumns(ctx)
	said := map[string]int{}
	for _, c := range cols {
		if c.Decimals != nil {
			said[c.Key] = *c.Decimals
		}
	}
	names, out := s.processNames(ctx), map[int]int{}
	for i, k := range keys {
		n, ok := names.decimals(process, k)
		if process == "" || names["kind:"+process+"|"+k] == "" {
			most := names.mostDecimals(k) // another case type may write it more exactly than the one that said it
			n, ok = said[k]
			n, ok = max(n, most), ok || most > 2
		}
		if ok {
			out[i] = n
		}
	}
	return out
}

// columnMoney are the columns of amounts, by place. The case type says what its
// fields hold: another one may use the same name for something else.
func columnMoney(ctx context.Context, s *Service, process string, keys []string) map[int]bool {
	names, out := s.processNames(ctx), map[int]bool{}
	for i, k := range keys {
		if dataField(k) != "" && names.boundMoney(process, k) {
			out[i] = true
		}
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
	lang     string
	fields   map[string]store.DataField // "type|field"
}

func (s *Service) newCaseCtx(ctx context.Context, by Actor, lang string, needVars bool) *caseCtx {
	if lang != "" { // the words of a file are those it is asked in
		ctx = WithLang(ctx, lang)
	}
	cc := &caseCtx{s: s, by: by, lang: lang, now: s.Now(), names: s.peopleNames(ctx, s.listNames(ctx, s.processNames(ctx))),
		work: map[string][]*store.Work{}, users: map[string]string{}, needVars: needVars}
	if ws, err := s.reader().ListWork(ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}}); err == nil {
		for _, w := range ws {
			cc.work[w.CaseID] = append(cc.work[w.CaseID], w)
		}
	}
	if needVars {
		cc.fields = s.caseFieldDefs(ctx)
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
		if !mayKnow(cc.by, c, w) {
			continue
		}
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

// name is what a code of the case stands for; from a list, the name it had
// when it was chosen.
func (cc *caseCtx) name(c *store.Case, key, code string) string {
	if n := c.Labels[cc.names["listfield:"+c.ProcessKey+"|"+key]][code]; n != "" {
		return n
	}
	return cc.names.label(c.ProcessKey, key, code)
}

// value returns a column's raw value (times stay times, numbers numbers).
func (cc *caseCtx) value(ctx context.Context, r *caseRec, key string) any {
	c := r.c
	switch key {
	case "caseType", "processKey":
		return firstNonEmpty(cc.names[c.ProcessKey], c.ProcessKey)
	case "stage":
		if c.Status == "cancelled" { // it stands at a stage it did not reach
			return cc.names[cancelledWord]
		}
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
			return cc.name(c, key, x)
		case []any:
			return cc.many(c, key, x)
		case map[string]any:
			return cc.many(c, key, []any{x})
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
		return exactTotal(r.vars[table], col, cc.names.places(r.c.ProcessKey, key))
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
	return s.caseList(ctx, by, f, "")
}

// caseList leaves out the cases on which the person lacks the right, and says
// how many.
func (s *Service) caseList(ctx context.Context, by Actor, f CaseListFilter, right string) (*report.Table, string, error) {
	left := 0
	cols := f.Columns
	if len(cols) == 0 {
		cols = defaultCaseColumns
	}
	lang := exportLang(ctx, "")
	cc := s.newCaseCtx(ctx, by, lang, needsVars(cols, ruleFields(f.Where)))
	q := strings.ToLower(f.Q)
	t := &report.Table{Title: firstNonEmpty(f.Title, listTitle(lang)), Columns: columnLabels(ctx, s, lang, cols), Decimals: columnDecimals(ctx, s, f.Process, cols), Money: columnMoney(ctx, s, f.Process, cols)}
	note := ""
	// every case is looked at, page by page: a rule may find only old ones
	for c, err := range s.eachCase(ctx, store.CaseFilter{ProcessKey: f.Process, App: engine.AppOf(ctx), Status: f.Status, Stage: f.Stage, FiscalYear: f.FiscalYear}) {
		if err != nil {
			return nil, "", err
		}
		if c.Test || f.Status != "" && c.Status != f.Status || f.Stage != "" && c.Stage != f.Stage ||
			f.FiscalYear != 0 && c.FiscalYear != f.FiscalYear || f.Mine && c.OpenedBy() != by.ID ||
			f.From != nil && c.CreatedAt.Before(*f.From) || f.To != nil && c.CreatedAt.After(*f.To) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.Number+" "+c.Title), q) {
			continue
		}
		acc := s.Access(ctx, by, c)
		if !acc.Can("view") {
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
		if right != "" && !acc.May(right) {
			left++
			continue
		}
		if len(t.Rows) >= MaxExportRows {
			note = fmt.Sprintf("only the first %d cases are included", MaxExportRows)
			break
		}
		row := make([]any, len(cols))
		for i, k := range cols {
			if row[i] = cc.value(ctx, r, k); t.Money[i] {
				row[i] = asAmount(row[i])
			}
		}
		t.Rows = append(t.Rows, row)
	}
	note, err := leftOut(note, left, len(t.Rows), right)
	return t, note, err
}

// leftOut says that cases are missing; when none is left it is a refusal.
func leftOut(note string, left, rows int, rights ...string) (string, error) {
	if left == 0 {
		return note, nil
	}
	if rows == 0 {
		return "", needRight(CaseAccess{Without: rights}, rights[0])
	}
	return strings.Join(nonEmpty(note, fmt.Sprintf("%d cases are left out, your role may not take them out of the system", left)), " · "), nil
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
	if format != "pdf" && format != "xlsx" {
		return nil, invalid("format must be pdf or xlsx")
	}
	t, note, err := s.caseList(ctx, by, f, rightOf(format))
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, by, "export.cases", "export", f.Process, map[string]any{"format": format, "filter": caseFilterText(s, ctx, f), "rows": len(t.Rows)}); err != nil {
		return nil, err
	}
	lang, cols := exportLang(ctx, ""), f.Columns
	if len(cols) == 0 {
		cols = defaultCaseColumns
	}
	for _, row := range t.Rows {
		for i := range row {
			row[i] = cellIn(lang, cols[i], row[i], format == "pdf")
		}
	}
	return tableFile(t, lang, format, s.Now(), note, caseFilterText(s, ctx, f), howMany(lang, len(t.Rows)))
}

// tableFile writes a table as xlsx or pdf; says stand under its title, and the
// note, that something is missing, is in both.
func tableFile(t *report.Table, lang, format string, now time.Time, note string, says ...string) (*File, error) {
	note = noteIn(lang, note)
	if format == "xlsx" {
		ts := []report.Table{*t}
		if note != "" {
			ts = append(ts, report.Table{Title: exportSay(lang, "Note"), Columns: []string{exportSay(lang, "Note")}, Rows: [][]any{{note}}})
		}
		b, err := report.XLSX(ts...)
		if err != nil {
			return nil, err
		}
		return &File{Name: fileName(t.Title, "xlsx", now), Type: TypeXLSX, Data: b}, nil
	}
	d, err := report.NewDocIn(len(t.Columns) > 5, t.Title+" · "+printDate(now, lang, true), func(x string) string { return say(lang, x) })
	if err != nil {
		return nil, err
	}
	d.Title(t.Title)
	d.Subtitle(strings.Join(nonEmpty(append(says, note)...), " · "))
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
	lang := exportLang(ctx, "")
	if f.Process != "" {
		parts = append(parts, exportSay(lang, "Type")+": "+firstNonEmpty(s.processNames(ctx)[f.Process], f.Process))
	}
	if f.Status != "" {
		parts = append(parts, exportSay(lang, "Status")+": "+fmt.Sprint(cellIn(lang, "status", f.Status, true)))
	}
	if f.Stage != "" {
		parts = append(parts, exportSay(lang, "Stage")+": "+firstNonEmpty(s.stageNames(ctx, f.Process)[f.Stage], f.Stage))
	}
	if f.Q != "" {
		parts = append(parts, exportSay(lang, "Search")+": "+f.Q)
	}
	if f.SLA == "overdue" {
		parts = append(parts, exportSay(lang, "Overdue only"))
	}
	if f.Mine {
		parts = append(parts, exportSay(lang, "Started by me"))
	}
	return strings.Join(parts, " · ")
}

// ---------------------------------------------------------------- report templates

func templateVisible(t *store.ReportTemplate, by Actor) bool {
	if t.Kind == documentKind && t.Live == 0 && !by.Has(RoleAdmin) && t.Owner != by.ID {
		return false // not published yet
	}
	return by.Has(RoleAdmin) || t.Owner == by.ID || anyRole(by, t.Roles) || contains(t.Roles, EveryoneRole)
}

// ReportTemplates lists the templates the person may run.
func (s *Service) ReportTemplates(ctx context.Context, by Actor) ([]*store.ReportTemplate, error) {
	ts, err := s.S.ListReportTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := []*store.ReportTemplate{}
	in, err := s.appReports(ctx, by)
	if err != nil {
		return nil, err
	}
	out = append(out, in...)
	for _, t := range ts {
		if templateVisible(t, by) && !slices.ContainsFunc(in, func(x *store.ReportTemplate) bool { return x.ID == t.ID }) {
			out = append(out, readerCopy(t, by))
		}
	}
	return out, nil
}

// ReportTemplate returns one template.
func (s *Service) ReportTemplate(ctx context.Context, by Actor, tid string) (*store.ReportTemplate, error) {
	in, err := s.appReports(ctx, by)
	if err != nil {
		return nil, err
	}
	for _, t := range in {
		if t.ID == tid {
			return t, nil
		}
	}
	ts, err := s.S.ListReportTemplates(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		if t.ID == tid {
			if !templateVisible(t, by) {
				return nil, ErrForbidden
			}
			return readerCopy(t, by), nil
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
	t.Kind, t.Blocks, t.Draft, t.Live = "", nil, nil, 0 // documents are saved as drafts (reportdraft.go)
	if err := s.S.Tx(ctx, func(ctx context.Context) error { return s.putTable(ctx, by, t, "") }); err != nil {
		return nil, err
	}
	s.flushIDs(ctx, store.KindReport)
	return t, nil
}

// putTable saves a table of cases over the one that is there.
func (s *Service) putTable(ctx context.Context, by Actor, t *store.ReportTemplate, note string) error {
	if t.ID == "" {
		t.ID = id.New()
	}
	if err := s.S.LockDoc(ctx, "report_template", t.ID); err != nil {
		return err
	}
	old, err := s.findReport(ctx, t.ID)
	if err != nil && !isNotFound(err) {
		return err
	}
	var was *store.Kept
	if old != nil {
		if old.Kind == documentKind {
			return conflict("this report is a document: change its draft")
		}
		if t.Rev != 0 && t.Rev != old.Rev {
			return s.staleErr(ctx, firstNonEmpty(old.UpdatedBy, old.Owner))
		}
		t.Owner, t.Rev, was = firstNonEmpty(old.Owner, by.ID), old.Rev, keptReport(old, "")
		if t.Schedule != nil && old.Schedule != nil {
			t.Schedule.LastSent, t.Schedule.App = old.Schedule.LastSent, old.Schedule.App
		}
	} else {
		t.Owner, t.Rev = by.ID, 0
	}
	if in := engine.AppOf(ctx); in != "" && t.Schedule != nil {
		t.Schedule.App = in
	}
	t.Rev, t.UpdatedAt, t.UpdatedBy = t.Rev+1, s.Now(), by.ID
	if err := s.keep(ctx, was, keptReport(t, note)); err != nil {
		return err
	}
	if err := s.S.PutReportTemplate(ctx, t); err != nil {
		return err
	}
	return s.audit(ctx, by, "report.save", "report", t.ID, map[string]any{"name": t.Name, "schedule": t.Schedule})
}

// DeleteReportTemplate removes a template (its owner, administrators).
func (s *Service) DeleteReportTemplate(ctx context.Context, by Actor, tid string) error {
	if err := s.ownReport(ctx, by, tid); err != nil {
		return err
	}
	us, err := s.uses(ctx, "report", tid)
	if err != nil {
		return err
	}
	if len(us) > 0 {
		return conflict("this report is in the menu of %s: take it out there first", us[0].Name)
	}
	defer s.flushIDs(ctx, store.KindReport)
	return s.record(ctx, by, "report.delete", "report", tid, nil, func(ctx context.Context) error {
		ks, err := s.S.ListKept(ctx, "report", tid)
		if err != nil {
			return err
		}
		for _, k := range ks {
			if err := s.S.DeleteKept(ctx, "report", tid, k.Rev); err != nil {
				return err
			}
		}
		return s.S.DeleteReportTemplate(ctx, tid)
	})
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
	TotalAt    []int         `json:"totalAt,omitempty"` // the column each of them adds up
	totalKeys  []string
	lang       string
	Decimals   map[int]int  `json:"decimals,omitempty"` // of the columns that have some, by place
	Money      map[int]bool `json:"money,omitempty"`    // the columns of amounts, by place
}

func groupLabel(lang, key string) string {
	switch d, unit := timeField(key); d {
	case "created":
		return exportSay(lang, "Created") + " (" + say(lang, unitWords[unit]) + ")"
	case "closed":
		return say(lang, "Closed") + " (" + say(lang, unitWords[unit]) + ")"
	case "fiscalYear":
		return say(lang, "Budget year")
	}
	for _, c := range builtinColumns {
		if c.Key == key {
			return exportSay(lang, c.Label)
		}
	}
	if key == "organisation" {
		return exportSay(lang, "Organisation")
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
	return s.ReportForFiles(ctx, by, t, fromS, toS)
}

// ReportForFiles is the same for files in the given formats: without the cases
// the person may not take out that way.
func (s *Service) ReportForFiles(ctx context.Context, by Actor, t *store.ReportTemplate, fromS, toS string, formats ...string) (*ReportRun, error) {
	left := 0
	if t.Kind == documentKind {
		return nil, invalid("this report is a written one: ask for it with /doc")
	}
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
	lang := exportLang(ctx, t.Lang)
	run := &ReportRun{lang: lang, Name: t.Name, From: from, To: to, GroupBy: t.GroupBy, Columns: columnLabels(ctx, s, lang, t.Columns), Keys: t.Columns, Decimals: columnDecimals(ctx, s, t.Process, t.Columns), Money: columnMoney(ctx, s, t.Process, t.Columns)}
	if t.GroupBy != "" {
		run.GroupLabel = groupLabel(lang, t.GroupBy)
		if d, unit := timeField(t.GroupBy); unit != "" && dataField(d) != "" {
			run.GroupLabel = columnLabels(ctx, s, lang, []string{d})[0] + " (" + say(lang, unitWords[unit]) + ")"
		} else if lbl := columnLabels(ctx, s, lang, []string{t.GroupBy})[0]; unit == "" && lbl != "" {
			run.GroupLabel = lbl
		}
	}
	for _, k := range t.Totals {
		if contains(t.Columns, k) {
			run.totalKeys = append(run.totalKeys, k)
		}
	}
	run.Totals = columnLabels(ctx, s, lang, run.totalKeys)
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
	if len(cs) == MaxExportRows*2 { // older ones were not looked at; the figures would pass for complete
		run.Note = fmt.Sprintf("only the newest %d cases are looked at", len(cs))
	}
	cc := s.newCaseCtx(ctx, by, lang, needsVars(t.Columns, []string{t.GroupBy, t.DateField}, ruleFields(t.Where)))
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
		acc := s.Access(ctx, by, c)
		if !acc.Can("view") {
			continue
		}
		r := cc.rec(ctx, c)
		if t.DateField == "closed" { // as it was then, if it was opened again since
			if x := c.ClosedIn(spanOf(from, to)); x != nil {
				r.c = x
			}
		}
		get := cc.getter(ctx, r)
		if t.DateField != "updated" && !inPeriod(r.c, get, firstNonEmpty(t.DateField, "created"), from, to) {
			continue
		}
		if !matchAll(t.Where, get) {
			continue
		}
		if slices.ContainsFunc(formats, func(f string) bool { return !acc.May(rightOf(f)) }) {
			left++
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
			if row[i] = cc.value(ctx, r, k); run.Money[i] {
				row[i] = asAmount(row[i])
			}
		}
		g.Rows, g.IDs = append(g.Rows, row), append(g.IDs, c.ID)
		g.Count++
		run.Count++
	}
	if left > 0 {
		if run.Note, err = leftOut(run.Note, left, run.Count, rightOf(formats[0])); err != nil {
			return nil, err
		}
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
	run.TotalAt = idx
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
			g.Sums[i] = run.sum(idx[i], v)
			grand[i] += v
		}
		if g.Key == "" && t.GroupBy != "" {
			g.Key = "(none)"
		}
		run.Groups = append(run.Groups, *g)
	}
	run.Sums = make([]any, len(grand))
	for i, v := range grand {
		run.Sums[i] = run.sum(idx[i], v)
	}
	if run.Groups == nil {
		run.Groups = []ReportGroup{}
	}
	return run, nil
}

// sum rounds the total of a column the way its numbers are.
func (r *ReportRun) sum(col int, v float64) float64 {
	if dec, ok := r.Decimals[col]; ok {
		return roundTo(v, dec)
	}
	return round(v)
}

// SummaryTable is one row per group with the count and sums, and a total row.
func (r *ReportRun) SummaryTable() report.Table {
	cols := append([]string{firstNonEmpty(r.GroupLabel, exportSay(r.lang, "Group")), exportSay(r.lang, "Cases")}, r.Totals...)
	t := report.Table{Title: exportSay(r.lang, "Summary"), Columns: cols, Decimals: map[int]int{}, Money: map[int]bool{}}
	for i, k := range r.totalKeys {
		at := slices.Index(r.Keys, k)
		if dec, ok := r.Decimals[at]; ok {
			t.Decimals[i+2] = dec
		}
		t.Money[i+2] = r.Money[at]
	}
	for _, g := range r.Groups {
		t.Rows = append(t.Rows, append([]any{groupWords(r.lang, r.GroupBy, g.Key), float64(g.Count)}, g.Sums...))
	}
	t.Totals = append([]any{say(r.lang, "Total"), float64(r.Count)}, r.Sums...)
	return t
}

// DetailTable lists every case, with the group as the first column when grouped.
func (r *ReportRun) DetailTable() report.Table {
	t := report.Table{Title: listTitle(r.lang), Columns: r.Columns, Decimals: r.Decimals, Money: r.Money}
	if r.GroupBy != "" {
		t.Decimals, t.Money = map[int]int{}, map[int]bool{}
		for i, dec := range r.Decimals {
			t.Decimals[i+1] = dec
		}
		for i, is := range r.Money {
			t.Money[i+1] = is
		}
		t.Columns = append([]string{r.GroupLabel}, r.Columns...)
	}
	for _, g := range r.Groups {
		for _, row := range r.rows(g, false) {
			if r.GroupBy != "" {
				row = append([]any{groupWords(r.lang, r.GroupBy, g.Key)}, row...)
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
	d, err := report.NewDocIn(len(r.Columns) > 5, r.Name+" · "+printDate(now, r.lang, true), func(x string) string { return say(r.lang, x) })
	if err != nil {
		return nil, err
	}
	d.Title(r.Name)
	d.Subtitle(strings.Join(nonEmpty(printPeriod(r.From, r.To, r.lang), howMany(r.lang, r.Count), noteIn(r.lang, r.Note)), " · "))
	if r.GroupBy != "" || len(r.Totals) > 0 {
		d.Table(r.SummaryTable())
	}
	if r.GroupBy != "" && len(r.Groups) > 1 {
		ch := report.Chart{Title: exportSay(r.lang, "Cases per") + " " + strings.ToLower(r.GroupLabel), Kind: "bars", Series: []report.Series{{Name: exportSay(r.lang, "Cases")}}}
		if isTimeline(r.GroupBy) {
			ch.Kind = "lines"
		}
		for _, g := range r.Groups {
			ch.Labels = append(ch.Labels, groupWords(r.lang, r.GroupBy, g.Key))
			ch.Series[0].Values = append(ch.Series[0].Values, float64(g.Count))
		}
		d.Chart(ch)
	}
	printed := 0
	for _, g := range r.Groups {
		if len(g.Rows) == 0 {
			continue
		}
		t := report.Table{Title: listTitle(r.lang), Columns: r.Columns, Rows: r.rows(g, true), Decimals: r.Decimals, Money: r.Money}
		if r.GroupBy != "" {
			t.Title = fmt.Sprintf("%s: %s (%d)", r.GroupLabel, groupWords(r.lang, r.GroupBy, g.Key), g.Count)
		}
		if len(r.totalKeys) > 0 {
			t.Totals = make([]any, len(r.Columns))
			t.Totals[0] = say(r.lang, "Total")
			for i, k := range r.Totals {
				for j, c := range r.Columns {
					if c == k && j > 0 {
						t.Totals[j] = g.Sums[i]
					}
				}
			}
		}
		if printed+len(t.Rows) > 5000 {
			d.Text(exportSay(r.lang, "Further cases are in the Excel export."))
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
	if t.Kind == documentKind {
		return s.sendReportDoc(ctx, by, t)
	}
	formats := t.Schedule.Formats
	if len(formats) == 0 {
		formats = []string{"pdf", "xlsx"}
	}
	run, err := s.ReportForFiles(ctx, by, t, "", "", formats...)
	if err != nil {
		return err
	}
	now := s.Now()
	files, err := run.Files(formats, now)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n%s\n", t.Name, printPeriod(run.From, run.To, run.lang), howMany(run.lang, run.Count))
	if run.GroupBy != "" {
		for _, g := range run.Groups {
			fmt.Fprintf(&b, "  %-30s %d\n", groupWords(run.lang, run.GroupBy, g.Key), g.Count)
		}
	}
	if webBase() != "" {
		fmt.Fprintf(&b, "%s\n", s.webURL(ctx, appLink(engine.AppOf(ctx), "/dashboards/reports/"+t.ID)))
	}
	subject := firstNonEmpty(t.Schedule.Subject, exportSay(run.lang, "Report")+": "+t.Name)
	if err := s.queueMail(ctx, t.Schedule.Emails, subject, b.String(), files); err != nil {
		return err
	}
	s.writeLog(ctx, "report.sent", fmt.Sprintf("Report %s sent to %d recipients", t.Name, len(t.Schedule.Emails)), map[string]any{"report": t.Name})
	return nil
}

// queuePersonal is for codes and links that prove who somebody is.
func (s *Service) queuePersonal(ctx context.Context, to, subject, body string) error {
	now := s.Now()
	return s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", To: to, Subject: subject, Body: body, Personal: true, Status: "pending", NextRunAt: now, CreatedAt: now})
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
		if t.Kind == documentKind && t.Live == 0 {
			continue // nobody published it yet
		}
		if r.LastSent == nil && now.Sub(slot) > time.Hour {
			s.templateSent(ctx, t.ID, now)
			continue
		}
		if err := s.sendTemplate(ctx, t); err != nil {
			s.writeLog(ctx, "report.failed", fmt.Sprintf("Report %s failed: %v", t.Name, err), map[string]any{"report": t.Name})
			continue
		}
		s.templateSent(ctx, t.ID, now)
		n++
	}
	return n
}
