package app

// Reports written as documents: a letterhead, headings and text with live
// figures, charts and tables, page breaks and places to sign. Every part with
// data is a panel as dashboards have it and is worked out by the same code,
// as the person who runs it may see it. The screen, PDF, Word and Excel are
// made from one worked-out document, so they say the same.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

const (
	reportRows    = 2000 // of one table of cases
	reportBlocks  = 80
	TypeDOCX      = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	documentKind  = "document"
	maxReportText = 100_000
)

// ReportDoc is a report worked out for one person and one set of answers.
type ReportDoc struct {
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name"`
	Lang    string            `json:"lang"`
	Wide    bool              `json:"wide,omitempty"`
	Period  string            `json:"period"`
	Asked   []LetterValue     `json:"asked"`   // the questions and answers in words
	Answers map[string]string `json:"answers"` // as they were used
	Head    *DocHead          `json:"head,omitempty"`
	Values  map[string]string `json:"values"` // what stands in the places of its texts
	Blocks  []DocBlock        `json:"blocks"`
	At      time.Time         `json:"at"`
}

type DocHead struct {
	Picture string `json:"picture,omitempty"`
	Org     string `json:"org,omitempty"`
	Unit    string `json:"unit,omitempty"`
}

// DocBlock is a block with its data in words.
type DocBlock struct {
	ID      string               `json:"id"`
	Type    string               `json:"type"` // heading | text | figures | chart | table | break | sign
	Title   string               `json:"title,omitempty"`
	Text    string               `json:"text,omitempty"`
	Figures []DocFigure          `json:"figures,omitempty"`
	Chart   *DocChart            `json:"chart,omitempty"`
	Table   *DocTable            `json:"table,omitempty"`
	Sign    []store.ReportSigner `json:"sign,omitempty"`
	Note    string               `json:"note,omitempty"`
	Err     string               `json:"err,omitempty"`
	raw     *report.Table        // with numbers as numbers, for Excel
}

type DocFigure struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Below string `json:"below,omitempty"` // the time before, the target
}

type DocChart struct {
	Kind   string      `json:"kind"` // bars | lines | names (bars beside names)
	Labels []string    `json:"labels"`
	Series []DocSeries `json:"series"`
}

type DocSeries struct {
	Name    string     `json:"name"`
	Values  []*float64 `json:"values"`
	Earlier bool       `json:"earlier,omitempty"`
	Goal    bool       `json:"goal,omitempty"`
	Percent bool       `json:"percent,omitempty"`
	Money   bool       `json:"money,omitempty"`
}

type DocTable struct {
	LetterTable
	Cases []string `json:"cases,omitempty"` // the case of each row
}

// reportTime is what a report is about in time.
type reportTime struct {
	from, to time.Time
	year     int  // asked for; 0 = none
	ofCase   bool // the budget year of the case
}

func askOf(t *store.ReportTemplate, kind string) *store.ReportAsk {
	for i := range t.Ask {
		if t.Ask[i].Kind == kind {
			return &t.Ask[i]
		}
	}
	return nil
}

// reportAnswers fills in what was not answered: what the builder chose.
func (s *Service) reportAnswers(ctx context.Context, by Actor, t *store.ReportTemplate, in map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for _, a := range t.Ask {
		v, given := in[a.Kind]
		v = strings.TrimSpace(v)
		if !given {
			v = a.Default
		}
		switch a.Kind {
		case "year":
			y, err := strconv.Atoi(firstNonEmpty(v, "0"))
			if err != nil || y > 0 && (y < 1900 || y > 2400) || y < -20 {
				return nil, invalid("choose the budget year")
			}
			if y <= 0 { // counted from this one
				y += budgetYear(s.Now())
			}
			v = strconv.Itoa(y)
		case "org":
			if v == "mine" {
				v = s.orgOf(ctx, by.ID)
			}
			if v != "" {
				if _, err := s.S.GetOrg(ctx, v); err != nil {
					return nil, invalid("the organisation %q is not there any more", v)
				}
			}
		case "status":
			if v != "" && !contains([]string{"running", "completed", "cancelled"}, v) {
				return nil, invalid("unknown status %q", v)
			}
		}
		out[a.Kind] = v
	}
	return out, nil
}

// orgsUnder is an organisation with all those that belong to it.
func (s *Service) orgsUnder(ctx context.Context, code string) (map[string]bool, error) {
	os, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	in := map[string]bool{code: true}
	for more := true; more; {
		more = false
		for _, o := range os {
			if o.Parent != "" && in[o.Parent] && !in[o.Code] {
				in[o.Code], more = true, true
			}
		}
	}
	return in, nil
}

// reportFilters are the filter for blocks that follow the answers, and the one
// for those that do not.
func (s *Service) reportFilters(ctx context.Context, t *store.ReportTemplate, ans map[string]string) (DashFilter, DashFilter, reportTime, error) {
	now := s.Now().In(time.Local)
	w := reportTime{}
	w.from, w.to, _ = dashWindow(firstNonEmpty(t.From, "now/f"), t.To, 0, now)
	free := DashFilter{From: &w.from, To: &w.to, Rows: reportRows, Shared: true}
	if m := lastDays.FindStringSubmatch(t.From); m != nil && (t.To == "" || t.To == "now") {
		free.From, free.To = nil, nil
		free.Days, _ = strconv.Atoi(m[1])
		w.from, w.to = free.period(now)
	}
	f := free
	if a := askOf(t, "year"); a != nil {
		w.year, _ = strconv.Atoi(ans["year"])
		w.ofCase = a.OfCase
		w.from = time.Date(w.year-1, time.October, 1, 0, 0, 0, 0, time.Local)
		w.to = w.from.AddDate(1, 0, 0)
		from, to := w.from, w.to
		f.From, f.To, f.Days = &from, &to, 0
		if w.ofCase {
			f.Match = append(f.Match, store.ViewRule{Field: "fiscalYear", Op: "eq", Value: ans["year"]})
		}
	}
	if v := ans["status"]; v != "" {
		f.Match = append(f.Match, store.ViewRule{Field: "status", Op: "eq", Value: v})
	}
	if v := ans["org"]; v != "" {
		in, err := s.orgsUnder(ctx, v)
		if err != nil {
			return f, free, w, err
		}
		fields := askOf(t, "org").Fields
		f.Only = func(process string, get func(string) any) bool {
			k := fields[process]
			if k == "" {
				return false // nothing says whose case it is
			}
			switch x := get("data." + k).(type) {
			case string:
				return in[x]
			case []any:
				return slices.ContainsFunc(x, func(y any) bool { return in[fmt.Sprint(y)] })
			}
			return false
		}
	}
	return f, free, w, nil
}

// yearOfCase: the budget year of the cases was asked for, so no date of theirs
// decides, unless the block names one.
func yearOfCase(w store.Widget) store.Widget {
	w.Compare = false // the year before are other cases
	if w.DateField == "" {
		w.DateField = "any"
	}
	return w
}

// RunReportDoc works a report out. in are the answers; what is missing is
// what the builder chose.
func (s *Service) RunReportDoc(ctx context.Context, by Actor, t *store.ReportTemplate, in map[string]string) (*ReportDoc, error) {
	return s.runReportDoc(ctx, by, t, in, nil)
}

// runReportDoc works a report out, of: about this one case (casereport.go).
func (s *Service) runReportDoc(ctx context.Context, by Actor, t *store.ReportTemplate, in map[string]string, of *reportCase) (*ReportDoc, error) {
	ans, err := s.reportAnswers(ctx, by, t, in)
	if err != nil {
		return nil, err
	}
	f, free, w, err := s.reportFilters(ctx, t, ans)
	if err != nil {
		return nil, err
	}
	if of != nil {
		f.Match = append(f.Match, store.ViewRule{Field: "number", Op: "eq", Value: of.number})
		free, w.ofCase = f, true // its own figures, whenever it was opened
	}
	words := s.docWords(ctx, t.Lang)
	out := &ReportDoc{ID: firstNonEmpty(t.UID, t.ID), Name: t.Name, Lang: words.lang, Wide: t.Wide, Answers: ans, Asked: []LetterValue{}, Blocks: []DocBlock{}, At: s.Now()}
	out.Period = words.period(w)
	theme := s.Theme(ctx)
	office := firstNonEmpty(theme.Org, theme.Product)
	if h := t.Head; h != nil {
		out.Head = &DocHead{Picture: firstNonEmpty(h.Picture, theme.Logo), Org: firstNonEmpty(h.Org, office), Unit: h.Unit}
		if h.Bare {
			out.Head.Picture = ""
		}
	}
	all := words.say("All")
	org, status := all, all
	if v := ans["org"]; v != "" {
		if org = words.names["org:"+v]; org == "" {
			if o, err := s.S.GetOrg(ctx, v); err == nil {
				org = o.Name
			}
		}
	}
	if v := ans["status"]; v != "" {
		status = words.say(v)
	}
	for _, a := range t.Ask {
		switch a.Kind {
		case "org":
			out.Asked = append(out.Asked, LetterValue{Key: "org", Label: words.say("Organisation"), Value: org})
		case "status":
			out.Asked = append(out.Asked, LetterValue{Key: "status", Label: words.say("Status"), Value: status})
		}
	}
	out.Values = map[string]string{"period": out.Period, "organisation": org, "status": status, "today": words.date(s.Now()), "by": s.nameOf(ctx, by.ID), "office": office}
	if w.year > 0 {
		out.Values["year"] = words.year(w.year)
	} else {
		out.Values["year"] = words.year(budgetYear(w.to.Add(-time.Nanosecond)))
	}
	s.reportValues(ctx, by, t, f, w, words, out.Values)
	if of != nil {
		out.Period = of.number
		maps.Copy(out.Values, of.values)
	}
	for _, b := range t.Blocks {
		x := DocBlock{ID: b.ID, Type: b.Type}
		switch b.Type {
		case "heading":
			x.Title = letterSlot.ReplaceAllStringFunc(b.Text, out.fill)
		case "text":
			x.Text = b.Text
			if tb := of.table(b.Text); tb != nil {
				x = *tb
				x.ID = b.ID
			}
		case "sign":
			x.Sign = b.Sign
		case "data":
			if b.Data == nil {
				continue
			}
			with, wd := f, *b.Data
			if b.Free {
				with = free
			}
			if w.ofCase && (!b.Free || of != nil) {
				wd = yearOfCase(wd)
			}
			if wd.Type == "cases" && wd.Limit <= 0 {
				wd.Limit = 200
			}
			res, err := s.Query(ctx, by, wd, with)
			words.data(&x, wd, res, err)
			x.Title = letterSlot.ReplaceAllStringFunc(b.Data.Title, out.fill)
		}
		out.Blocks = append(out.Blocks, x)
	}
	return out, nil
}

// fill puts a value in its place in a text; a place without one stays empty.
func (d *ReportDoc) fill(slot string) string {
	return d.Values[letterSlot.FindStringSubmatch(slot)[1]]
}

// reportValues works out the figures of the texts in one go.
func (s *Service) reportValues(ctx context.Context, by Actor, t *store.ReportTemplate, f DashFilter, w reportTime, words *docWords, into map[string]string) {
	if len(t.Values) == 0 {
		return
	}
	wd := store.Widget{Type: "figures"}
	for _, v := range t.Values {
		m := v.Measure
		m.ID, m.Hide, m.Goal, m.GoalFrom = v.ID, false, nil, ""
		wd.Measures = append(wd.Measures, m)
	}
	if w.ofCase {
		wd = yearOfCase(wd)
	}
	res, err := s.Query(ctx, by, wd, f)
	if err != nil {
		return
	}
	for i, r := range res.Rows {
		if i < len(t.Values) {
			into[t.Values[i].ID] = words.figure(r[1], res.Cols, i)
		}
	}
}

// ---- in words

// docWords writes values as an official paper has them.
type docWords struct {
	lang  string
	names dashNames
	zone  *time.Location
}

func (s *Service) docWords(ctx context.Context, lang string) *docWords {
	if lang != "en" {
		lang = "th"
	}
	return &docWords{lang: lang, names: s.processNames(ctx), zone: s.localZone(ctx)}
}

var reportThai = map[string]string{
	"All": "ทั้งหมด", "Organisation": "หน่วยงาน", "Status": "สถานะ", "running": "กำลังดำเนินการ", "completed": "เสร็จสิ้น", "cancelled": "ยกเลิก", "failed": "หยุดเพราะข้อผิดพลาด",
	"Case": "เลขที่เรื่อง", "Title": "ชื่อเรื่อง", "Stage": "ระยะ", "Case type": "ประเภทเรื่อง", "Opened by": "เปิดโดย", "Days to close": "จำนวนวันจนปิดเรื่อง",
	"Age of open cases (days)": "อายุเรื่องที่ยังไม่ปิด (วัน)", "Opened": "วันที่เปิด", "Closed": "วันที่ปิด", "Budget year": "ปีงบประมาณ", "Previous period": "ช่วงก่อนหน้า", "A year before": "ปีก่อน",
	"Target": "เป้าหมาย", "Not filled in": "ไม่ได้กรอก", "Yes": "ใช่", "No": "ไม่ใช่", "Cases": "จำนวนเรื่อง", "Total": "รวม", "Report": "รายงาน", "Period": "ช่วงเวลา", "Figure": "รายการ", "Value": "จำนวน",
	"Page": "หน้า", "Signed": "ลงชื่อ", "No data": "ไม่มีข้อมูลในช่วงนี้", "Shown %d of %d cases": "แสดง %d จาก %d เรื่อง", "Day": "วันที่", "Week": "สัปดาห์", "Month": "เดือน", "Quarter": "ไตรมาส",
	"Step": "ขั้นตอน", "Printed": "พิมพ์เมื่อ", "This part could not be worked out": "คำนวณส่วนนี้ไม่ได้", "You may not see the figures of this part": "คุณไม่มีสิทธิ์ดูตัวเลขของส่วนนี้",
}

func (d *docWords) say(s string) string {
	if d.lang == "th" && reportThai[s] != "" {
		return reportThai[s]
	}
	if s == "running" {
		return "In progress"
	}
	if s == "completed" || s == "cancelled" {
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return s
}

func (d *docWords) date(t time.Time) string {
	t = t.In(d.zone)
	if d.lang == "th" {
		return thaiDate(t)
	}
	return t.Format("2 January 2006")
}

func (d *docWords) short(t time.Time) string {
	if d.lang == "th" {
		return fmt.Sprintf("%d %s %d", t.Day(), thaiShort[t.Month()-1], t.Year()+543)
	}
	return t.Format("2 Jan 2006")
}

func (d *docWords) year(y int) string {
	if d.lang == "th" {
		y += 543
	}
	return strconv.Itoa(y)
}

// period names a time: a whole budget year by its number.
func (d *docWords) period(w reportTime) string {
	last := w.to
	if w.to.Equal(startOfDay(w.to)) { // up to midnight: the day before is the last
		last = w.to.Add(-time.Nanosecond)
	}
	if w.year > 0 || w.from.Month() == time.October && w.from.Day() == 1 && w.to.Equal(startOfDay(w.from).AddDate(1, 0, 0)) {
		y := d.year(budgetYear(w.from))
		if d.lang == "th" {
			return "ปีงบประมาณ พ.ศ. " + y
		}
		return "Budget year " + y
	}
	to := " to "
	if d.lang == "th" {
		to = " ถึง "
	}
	return d.date(w.from) + to + d.date(last)
}

// group is the name of a row or column a panel is divided by.
func (d *docWords) group(field, k string) string {
	switch {
	case k == "All":
		return d.say(k)
	case k == "—":
		return d.say("Not filled in")
	case field == "status":
		return d.say(k)
	case k == "true" || k == "false":
		return d.say(map[string]string{"true": "Yes", "false": "No"}[k])
	}
	_, unit := timeField(field)
	if unit == "" {
		return k
	}
	t, ok := bucketStart(k, unit)
	if !ok {
		return k
	}
	switch unit {
	case "fiscalYear":
		if y, err := strconv.Atoi(k); err == nil {
			return d.year(y)
		}
	case "quarter":
		y, q, _ := strings.Cut(k, "-Q")
		n, _ := strconv.Atoi(y)
		if d.lang == "th" {
			return "ไตรมาส " + q + "/" + d.year(n)
		}
		return "Q" + q + "/" + d.year(n)
	case "month":
		if d.lang == "th" {
			return thaiShort[t.Month()-1] + " " + strconv.Itoa(t.Year()+543)
		}
		return t.Format("Jan 2006")
	}
	return d.short(t)
}

// heading is the word above the first column.
func (d *docWords) heading(field string) string {
	date, unit := timeField(field)
	if unit == "fiscalYear" && (date == "fiscalYear" || date == "created" || date == "closed") {
		return d.say("Budget year")
	}
	name := firstNonEmpty(d.names["field:"+date], d.say(fieldWords[date]))
	if date == "caseType" {
		name = d.say("Case type")
	}
	if unit != "" {
		u := d.say(map[string]string{"day": "Day", "week": "Week", "month": "Month", "quarter": "Quarter", "fiscalYear": "Budget year"}[unit])
		if name == "" {
			return u
		}
		return name + " (" + u + ")"
	}
	return name
}

func decimalsIn(vs ...any) int {
	for _, v := range vs {
		if f, ok := v.(float64); ok && f != math.Trunc(f) {
			return 2
		}
	}
	return 0
}

func (d *docWords) number(v any, dec int) string {
	switch x := v.(type) {
	case nil:
		return "–"
	case int:
		return withCommas(float64(x), dec)
	case float64:
		return withCommas(x, dec)
	}
	return fmt.Sprint(v)
}

// figure writes one figure with the decimals it needs: money as everywhere.
func (d *docWords) figure(v any, cols []Column, i int) string {
	if f, ok := v.(float64); ok && isMoney(cols, i) {
		return report.Money(f)
	}
	return d.number(v, decimalsIn(v)) + d.unit(cols, i)
}

func isMoney(cols []Column, i int) bool { return i >= 0 && i < len(cols) && cols[i].Money }

func (d *docWords) unit(cols []Column, i int) string {
	if i < len(cols) && cols[i].Format == "percent" {
		return "%"
	}
	return ""
}

// cell writes a value of a table of cases. field says what it is.
func (d *docWords) cell(field string, v any) string {
	s, _ := v.(string)
	switch {
	case v == nil || s == "" && v == "" || s == "—":
		return "–"
	case field == "status":
		return d.say(s)
	case field == "fiscalYear":
		if y, err := strconv.Atoi(fmt.Sprint(v)); err == nil {
			return d.year(y)
		}
	case s == "true" || s == "false":
		return d.say(map[string]string{"true": "Yes", "false": "No"}[s])
	case s != "":
		if t, ok := dateOf(s); ok {
			return d.short(t)
		}
		return s
	}
	return fmt.Sprint(v)
}

// data puts the result of a panel into a block.
func (d *docWords) data(x *DocBlock, w store.Widget, res *Result, err error) {
	x.Type = map[string]string{"figures": "figures", "chart": "chart"}[w.Type]
	if x.Type == "" || w.Type == "chart" && (w.Chart == "table" || w.GroupBy == "") {
		x.Type = "table"
	}
	if err != nil {
		x.Err = d.say("This part could not be worked out")
		if errors.Is(err, ErrForbidden) {
			x.Err = d.say("You may not see the figures of this part")
		}
		return
	}
	var notes []string
	if res.Note != "" {
		notes = append(notes, res.Note)
	}
	switch {
	case w.Type == "figures":
		d.figures(x, w, res)
	case w.Type == "cases":
		d.cases(x, w, res)
		if res.Total > len(res.Rows) {
			notes = append(notes, fmt.Sprintf(d.say("Shown %d of %d cases"), len(res.Rows), res.Total))
		}
	default:
		d.groups(x, w, res)
	}
	x.Note = strings.Join(notes, " ")
}

func (d *docWords) figures(x *DocBlock, w store.Widget, res *Result) {
	x.Figures = []DocFigure{}
	x.raw = &report.Table{Columns: []string{d.say("Figure"), d.say("Value")}}
	if len(res.Columns) > 2 {
		x.raw.Columns = append(x.raw.Columns, d.say(res.Columns[2]))
	}
	for i, r := range res.Rows {
		f := DocFigure{Label: fmt.Sprint(r[0]), Value: d.figure(r[1], res.Cols, i)}
		if len(r) > 2 && r[2] != nil {
			f.Below = d.say(res.Columns[2]) + " " + d.figure(r[2], res.Cols, i)
		}
		if i < len(res.Cols) && res.Cols[i].Goal != nil {
			f.Below = strings.TrimSpace(f.Below + "\n" + d.say("Target") + " " + d.figure(res.Cols[i].Goal, res.Cols, i))
		}
		x.Figures = append(x.Figures, f)
		raw := slices.Clone(r)
		for j := 1; j < len(raw) && isMoney(res.Cols, i); j++ {
			raw[j] = writeNumber(raw[j], nil, false, true, d.lang) // the figures of one column are of different kinds
		}
		x.raw.Rows = append(x.raw.Rows, raw)
	}
}

func (d *docWords) cases(x *DocBlock, w store.Widget, res *Result) {
	fields := w.Columns
	if len(fields) == 0 {
		fields = []string{"stage", "status"}
	}
	fields = append([]string{"number", "title"}, fields...)
	t := &DocTable{}
	t.Rows, t.Head = [][]string{}, []string{}
	x.raw = &report.Table{Money: map[int]bool{}}
	n := len(fields)
	for i, f := range fields {
		name := d.names["field:"+f]
		if name == "" {
			name = d.say(res.Columns[i])
		}
		t.Head = append(t.Head, name)
		var col []any
		num := false
		for _, r := range res.Rows {
			_, is := r[i].(float64)
			num = num || is
			col = append(col, r[i])
		}
		t.Num = append(t.Num, num && f != "fiscalYear")
		dec := decimalsIn(col...)
		x.raw.Money[i] = contains(res.Money, f)
		for j, r := range res.Rows {
			if i == 0 {
				t.Rows = append(t.Rows, make([]string, n))
				x.raw.Rows = append(x.raw.Rows, make([]any, n))
				id, _ := r[len(r)-1].(string)
				t.Cases = append(t.Cases, id)
			}
			if v, is := r[i].(float64); is && t.Num[i] {
				t.Rows[j][i], x.raw.Rows[j][i] = withCommas(v, dec), v
				if x.raw.Money[i] {
					t.Rows[j][i] = report.Money(v)
				}
				continue
			}
			t.Rows[j][i] = d.cell(f, r[i])
			x.raw.Rows[j][i] = t.Rows[j][i]
			if r[i] == nil {
				x.raw.Rows[j][i] = nil
			}
		}
	}
	x.raw.Columns = t.Head
	x.Table = t
}

func (d *docWords) groups(x *DocBlock, w store.Widget, res *Result) {
	head := []string{d.heading(w.GroupBy)}
	for i, c := range res.Columns[1:] {
		switch {
		case w.SplitBy != "":
			c = d.group(w.SplitBy, c)
		case i < len(res.Cols) && res.Cols[i].Kind == "prev":
			label, was, _ := cutLast(c, " · ")
			c = label + " · " + d.say(was)
		case i < len(res.Cols) && res.Cols[i].Kind == "goal":
			c = d.say("Target") + " · " + strings.TrimPrefix(c, "Target · ")
		}
		if d.unit(res.Cols, i) != "" {
			c += " (%)"
		}
		head = append(head, c)
	}
	t := &DocTable{}
	t.Head, t.Rows = head, [][]string{}
	x.raw = &report.Table{Columns: head, Money: map[int]bool{}}
	dec := make([]int, len(head))
	for j := range head {
		t.Num = append(t.Num, j > 0)
		x.raw.Money[j] = isMoney(res.Cols, j-1)
		for _, r := range res.Rows {
			if j > 0 {
				dec[j] = max(dec[j], decimalsIn(r[j]))
			}
		}
	}
	for _, r := range res.Rows {
		name := d.group(w.GroupBy, fmt.Sprint(r[0]))
		row, raw := []string{name}, append([]any{name}, r[1:]...)
		for j := 1; j < len(r); j++ {
			if v, ok := r[j].(float64); ok && x.raw.Money[j] {
				row = append(row, report.Money(v))
				continue
			}
			row = append(row, d.number(r[j], dec[j]))
		}
		t.Rows, x.raw.Rows = append(t.Rows, row), append(x.raw.Rows, raw)
	}
	if x.Type == "table" {
		x.Table = t
		return
	}
	c := &DocChart{Kind: "bars", Labels: []string{}, Series: []DocSeries{}}
	if w.Chart == "lines" {
		c.Kind = "lines"
	} else if _, unit := timeField(w.GroupBy); unit == "" {
		c.Kind = "names"
	}
	for _, r := range t.Rows {
		c.Labels = append(c.Labels, r[0])
	}
	for j := 1; j < len(head); j++ {
		se := DocSeries{Name: head[j]}
		if j-1 < len(res.Cols) {
			k := res.Cols[j-1]
			se.Earlier, se.Goal, se.Percent, se.Money = k.Kind == "prev", k.Kind == "goal", k.Format == "percent", k.Money
		}
		for _, r := range res.Rows {
			var p *float64
			if v, ok := num(r[j]); ok {
				p = &v
			}
			se.Values = append(se.Values, p)
		}
		c.Series = append(c.Series, se)
	}
	x.Chart = c
}

func cutLast(s, sep string) (string, string, bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// ---- files

// paper is the document as it is printed.
func (d *ReportDoc) paper(words *docWords) *report.Paper {
	p := &report.Paper{Title: d.Name, Sub: d.Period, Wide: d.Wide, Footer: d.Name + "  ·  " + words.say("Printed") + " " + words.date(d.At),
		Words: report.PaperWords{Page: words.say("Page"), Signed: words.say("Signed"), None: words.say("No data")}}
	var asked []string
	for _, a := range d.Asked {
		asked = append(asked, a.Label+": "+a.Value)
	}
	p.Asked = strings.Join(asked, "  ·  ")
	if d.Head != nil {
		p.Head = &report.PaperHead{Org: d.Head.Org, Unit: d.Head.Unit}
		if _, data, ok := mailLogo(d.Head.Picture); ok {
			p.Head.Picture = data
		}
	}
	fill := func(s string) string { return letterSlot.ReplaceAllStringFunc(s, d.fill) }
	for _, b := range d.Blocks {
		x := report.Part{Kind: b.Type, Title: b.Title, Text: b.Text, Fill: fill, Note: b.Note}
		if b.Err != "" {
			x.Kind, x.Text = "text", b.Err
			x.Fill = func(s string) string { return s }
		}
		for _, f := range b.Figures {
			x.Figures = append(x.Figures, report.Figure{Label: f.Label, Value: f.Value, Below: f.Below})
		}
		for _, y := range b.Sign {
			x.Signers = append(x.Signers, report.Signer{Role: y.Role, Name: y.Name, Post: y.Post})
		}
		if b.Table != nil {
			t := &report.Table{Columns: b.Table.Head, Right: b.Table.Num}
			for _, r := range b.Table.Rows {
				row := make([]any, len(r))
				for i := range r {
					row[i] = r[i]
				}
				t.Rows = append(t.Rows, row)
			}
			x.Table = t
		}
		if b.Chart != nil {
			c := &report.Chart{Kind: "bars", Labels: b.Chart.Labels}
			if b.Chart.Kind == "lines" {
				c.Kind = "lines"
			}
			for _, se := range b.Chart.Series {
				s := report.Series{Name: se.Name, Money: se.Money}
				for _, v := range se.Values {
					if v == nil {
						s.Values = append(s.Values, math.NaN())
					} else {
						s.Values = append(s.Values, *v)
					}
				}
				c.Series = append(c.Series, s)
			}
			x.Chart = c
			if len(c.Labels) == 0 {
				x.Kind, x.Table = "table", &report.Table{}
			}
		}
		p.Parts = append(p.Parts, x)
	}
	return p
}

// sheets are its figures and tables for Excel, after one that says what it is.
func (d *ReportDoc) sheets(words *docWords) []report.Table {
	first := report.Table{Title: words.say("Report"), Columns: []string{words.say("Report"), d.Name}, Rows: [][]any{{words.say("Period"), d.Period}}}
	for _, a := range d.Asked {
		first.Rows = append(first.Rows, []any{a.Label, a.Value})
	}
	first.Rows = append(first.Rows, []any{words.say("Printed"), words.date(d.At)})
	out := []report.Table{first}
	for _, b := range d.Blocks {
		if b.raw != nil {
			t := *b.raw
			t.Title = firstNonEmpty(b.Title, words.say("Value"))
			out = append(out, t)
		}
	}
	return out
}

func (s *Service) reportDocFile(ctx context.Context, d *ReportDoc, format string) (*File, error) {
	words := s.docWords(ctx, d.Lang)
	var b []byte
	var err error
	typ := ""
	switch format {
	case "pdf":
		typ = TypePDF
		b, err = d.paper(words).PDF()
	case "docx":
		typ = TypeDOCX
		b, err = d.paper(words).DOCX()
	case "xlsx":
		typ = TypeXLSX
		b, err = report.XLSX(d.sheets(words)...)
	default:
		return nil, invalid("format must be pdf, docx or xlsx")
	}
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName(d.Name, format, d.At), Type: typ, Data: b}, nil
}

// ExportReportDoc is a report as a file.
func (s *Service) ExportReportDoc(ctx context.Context, by Actor, t *store.ReportTemplate, in map[string]string, format string) (*File, error) {
	if err := s.needForReport(ctx, by, t, rightOf(format)); err != nil {
		return nil, err
	}
	d, err := s.RunReportDoc(ctx, by, t, in)
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, by, "export.report", "report", t.ID, map[string]any{"name": t.Name, "format": format, "answers": d.Answers}); err != nil {
		return nil, err
	}
	return s.reportDocFile(ctx, d, format)
}
