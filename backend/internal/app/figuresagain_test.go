package app_test

// The figures of dashboards and lists against a second, simpler way to work
// them out, over cases made up by chance. The second way knows nothing of the
// first: it counts in satang, takes the budget year by moving three months on
// and the week by its Thursday.

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/xuri/excelize/v2"
)

// madeUp is a case as the second count knows it.
type madeUp struct {
	id, process, agency, status, by string
	opened, closed                  time.Time
	satang                          int64
	paid                            bool    // there is a number at all
	day                             string  // YYYY-MM-DD where the office is, "" = none
	lots                            []int64 // the total of each row of its table
}

func madeUpCases(r *dashRun, n int, seed uint64) []madeUp {
	r.t.Helper()
	rnd := rand.New(rand.NewPCG(seed, 7))
	first := time.Date(2024, 6, 1, 0, 0, 0, 0, time.Local)
	moment := func() time.Time {
		t := first.Add(time.Duration(rnd.Int64N(int64(r.now.Sub(first)/time.Second)-1)) * time.Second)
		if rnd.IntN(4) == 0 { // about midnight, where days and time zones get mixed up
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, rnd.IntN(3)-1, 0, time.Local)
		}
		return t
	}
	out := []madeUp{}
	for i := range n {
		f := madeUp{id: fmt.Sprintf("m%03d", i), process: []string{"bud", "buy"}[rnd.IntN(2)], agency: []string{"a", "b", "c", ""}[rnd.IntN(4)],
			status: "running", by: []string{"amy", "joe", "kim", "c1"}[rnd.IntN(4)], opened: moment()}
		vars := map[string]any{}
		if f.agency != "" || rnd.IntN(2) == 0 { // empty is no answer and an empty one
			vars[map[string]string{"bud": "agency", "buy": "unit"}[f.process]] = f.agency
		}
		f.satang, f.paid = rnd.Int64N(2_000_000)-300_000, true
		switch rnd.IntN(8) {
		case 0:
			f.satang, f.paid = 0, false
		case 1:
			f.satang, f.paid = 0, false
			vars["amount"] = ""
		case 2:
			f.satang, f.paid = 0, false
			vars["amount"] = []string{"NaN", "n/a", "about ten"}[rnd.IntN(3)]
		case 3:
			vars["amount"] = strconv.FormatFloat(float64(f.satang)/100, 'f', 2, 64)
		default:
			vars["amount"] = float64(f.satang) / 100
		}
		switch d := moment(); rnd.IntN(6) {
		case 0:
			vars["day"] = ""
		case 1: // written with its time, in another zone
			f.day, vars["day"] = d.Format(time.DateOnly), d.UTC().Format(time.RFC3339)
		default:
			f.day = d.Format(time.DateOnly)
			vars["day"] = f.day
		}
		if f.process == "buy" {
			lots := []any{}
			for range rnd.IntN(4) {
				lines, sum := []any{}, int64(0)
				for range rnd.IntN(4) {
					x := rnd.Int64N(100_000)
					lines, sum = append(lines, map[string]any{"price": float64(x) / 100}), sum+x
				}
				lots, f.lots = append(lots, map[string]any{"lines": lines}), append(f.lots, sum)
			}
			vars["lots"] = lots
		}
		c := &store.Case{ID: f.id, Number: "N" + f.id, Title: f.id, ProcessKey: f.process, VersionID: f.process + "-1", Status: "running", Stage: "stage", CreatedBy: f.by,
			CreatedAt: f.opened.UTC(), UpdatedAt: f.opened.UTC(), Instance: &engine.Instance{ID: f.id, Vars: vars}}
		if d := moment(); d.After(f.opened) && rnd.IntN(3) > 0 {
			f.closed, f.status = d, []string{"completed", "cancelled"}[rnd.IntN(2)]
			c.Status, c.UpdatedAt = f.status, d.UTC()
		}
		if err := r.s.S.PutCase(r.ctx, c); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

// has says whether a date of the case lies in days from .. before to.
func (f madeUp) has(date string, from, to time.Time) bool {
	switch date {
	case "any":
		return true
	case "created":
		return !f.opened.Before(from) && f.opened.Before(to)
	case "closed":
		return f.status != "running" && !f.closed.Before(from) && f.closed.Before(to)
	case "open":
		return !f.opened.After(to) && (f.status == "running" || f.closed.After(to))
	}
	return f.day != "" && f.day >= from.Format(time.DateOnly) && f.day < to.Format(time.DateOnly)
}

func (f madeUp) office() string {
	if f.process != "bud" { // purchases have an owner unit and no agency
		return "—"
	}
	return map[string]string{"a": "Agency A", "b": "Agency B", "c": "c", "": "—"}[f.agency]
}

// secondPlace is where a day stands on a timeline.
func secondPlace(t time.Time, unit string) string {
	later := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 3, 0) // the budget year starts in October
	switch unit {
	case "week":
		th := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		for th.Weekday() != time.Thursday {
			if th.Weekday() == time.Sunday || th.Weekday() > time.Thursday {
				th = th.AddDate(0, 0, -1)
			} else {
				th = th.AddDate(0, 0, 1)
			}
		}
		return fmt.Sprintf("%04d-W%02d", th.Year(), (th.YearDay()-1)/7+1)
	case "month":
		return fmt.Sprintf("%04d-%02d", t.Year(), t.Month())
	case "quarter":
		return fmt.Sprintf("%04d-Q%d", later.Year(), (int(later.Month())-1)/3+1)
	case "fiscalYear":
		return fmt.Sprint(later.Year())
	}
	return fmt.Sprintf("%04d-%02d-%02d", t.Year(), t.Month(), t.Day())
}

func dayOf(day string) time.Time {
	t, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

// secondSum is what a group comes to.
type secondSum struct {
	ids     []string
	satang  []int64
	offices map[string]bool
}

func (x *secondSum) add(f madeUp) {
	x.ids = append(x.ids, f.id)
	if f.paid {
		x.satang = append(x.satang, f.satang)
	}
	if f.process == "bud" && f.agency != "" {
		if x.offices == nil {
			x.offices = map[string]bool{}
		}
		x.offices[f.agency] = true
	}
}

func (x *secondSum) sum() float64 {
	t := int64(0)
	for _, s := range x.satang {
		t += s
	}
	return float64(t) / 100
}

// eightWays are the measures every widget of the test has, in this order.
var eightWays = []store.Measure{{Label: "n", Agg: "count"}, {Label: "sum", Agg: "sum", Field: "data.amount"}, {Label: "avg", Agg: "avg", Field: "data.amount"},
	{Label: "median", Agg: "median", Field: "data.amount"}, {Label: "p90", Agg: "p90", Field: "data.amount"}, {Label: "min", Agg: "min", Field: "data.amount"},
	{Label: "max", Agg: "max", Field: "data.amount"}, {Label: "offices", Agg: app.Distinct, Field: "data.agency"}}

// eight are the same figures of the second way; nil where there is none.
func (x *secondSum) eight() []any {
	out := []any{float64(len(x.ids)), x.sum(), nil, nil, nil, nil, nil, float64(len(x.offices))}
	v := slices.Clone(x.satang)
	n := len(v)
	if n == 0 {
		return out
	}
	slices.Sort(v)
	out[2] = x.sum() / float64(n)
	out[3] = (float64(v[(n-1)/2]) + float64(v[n/2])) / 200 // the middle one twice, or the two about the middle
	for i := range v {
		if (i+1)*10 >= n*9 { // the first that nine in ten do not exceed
			out[4] = float64(v[i]) / 100
			break
		}
	}
	out[5], out[6] = float64(v[0])/100, float64(v[n-1])/100
	return out
}

// alike compares figures: shown with two decimals, half a satang apart at most.
func alike(got, want any) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	if n, ok := got.(int); ok {
		got = float64(n)
	}
	a, okA := got.(float64)
	b, okB := want.(float64)
	return okA && okB && math.Abs(a-b) <= 0.005+1e-6
}

func alikeAll(got, want []any) bool {
	return slices.EqualFunc(got, want, alike)
}

type secondGroup struct {
	field, date string
	of          func(f madeUp) string // "" = has no place in the chart
}

func secondGroups() []secondGroup {
	word := map[string]map[string]string{"processKey": {"bud": "Requests", "buy": "Purchases"}, "stage": {"bud": "Asked", "buy": "Ordered"}}
	out := []secondGroup{
		{"data.agency", "created", madeUp.office},
		{"data.agency", "data.day", madeUp.office},
		{"data.agency", "open", madeUp.office},
		{"status", "closed", func(f madeUp) string { return f.status }},
		{"createdBy", "created", func(f madeUp) string { return f.by }},
		{"processKey", "any", func(f madeUp) string { return word["processKey"][f.process] }},
		{"stage", "created", func(f madeUp) string { return word["stage"][f.process] }},
	}
	for _, u := range []string{"day", "week", "month", "quarter", "fiscalYear"} {
		out = append(out,
			secondGroup{"created." + u, "created", func(f madeUp) string { return secondPlace(f.opened, u) }},
			secondGroup{"closed." + u, "closed", func(f madeUp) string {
				if f.status == "running" {
					return ""
				}
				return secondPlace(f.closed, u)
			}},
			secondGroup{"data.day|" + u, "data.day", func(f madeUp) string {
				if f.day == "" {
					return ""
				}
				return secondPlace(dayOf(f.day), u)
			}})
	}
	return out
}

func (g secondGroup) count(fs []madeUp, from, to time.Time, sees func(madeUp) bool) map[string]*secondSum {
	out := map[string]*secondSum{}
	for _, f := range fs {
		k := g.of(f)
		if k == "" || !f.has(g.date, from, to) || !sees(f) {
			continue
		}
		if out[k] == nil {
			out[k] = &secondSum{}
		}
		out[k].add(f)
	}
	return out
}

func everything(madeUp) bool { return true }

// compareGroups holds a chart against the second count, group by group.
func (r *dashRun) compareGroups(what string, by app.Actor, w store.Widget, f app.DashFilter, want map[string]*secondSum) {
	r.t.Helper()
	res, err := r.s.Query(r.ctx, by, w, f)
	if err != nil {
		r.t.Fatalf("%s: %v", what, err)
	}
	seen := map[string]bool{}
	for _, row := range res.Rows {
		k := fmt.Sprint(row[0])
		if seen[k] {
			r.t.Errorf("%s: two groups %q", what, k)
		}
		seen[k] = true
		x := want[k]
		if x == nil { // a quiet month between others
			x = &secondSum{}
		}
		if !alikeAll(row[1:], x.eight()) {
			r.t.Errorf("%s, %q:\n got %v\nwant %v", what, k, row[1:], x.eight())
		}
	}
	for k, x := range want {
		if !seen[k] {
			r.t.Errorf("%s: %q with %d cases is missing", what, k, len(x.ids))
		}
	}
}

// drillInto holds the cases behind a bar against those that were counted.
func (r *dashRun) drillInto(what string, by app.Actor, w store.Widget, f app.DashFilter, at app.Drill, want []string) {
	r.t.Helper()
	d, err := r.s.DrillDown(r.ctx, by, w, f, at)
	if err != nil {
		r.t.Fatalf("%s: %v", what, err)
	}
	var got []string
	for _, row := range d.Rows {
		got = append(got, fmt.Sprint(row[len(row)-1]))
	}
	slices.Sort(got)
	want = slices.Sorted(slices.Values(want))
	if d.Total != len(want) || len(want) <= 200 && !slices.Equal(got, want) {
		r.t.Errorf("behind %s, %+v: %d cases %v, want %d %v", what, at, d.Total, got, len(want), want)
	}
}

func TestDashboardFiguresTwice(t *testing.T) {
	r := dashSetup(t)
	fs := madeUpCases(r, 240, 41)
	periods := [][2]string{{"2025-10-01", "2026-10-01"}, {"2026-11-01", "2026-12-01"}, {"2025-02-10", "2026-03-04"}}
	for i, p := range periods {
		from, to := dayOf(p[0]), dayOf(p[1])
		f := app.DashFilter{From: &from, To: &to}
		for _, g := range secondGroups() {
			w := store.Widget{Type: "chart", GroupBy: g.field, DateField: g.date, Limit: 1000, Measures: eightWays}
			want := g.count(fs, from, to, everything)
			what := fmt.Sprintf("%s by %s, %s to %s", g.date, g.field, p[0], p[1])
			r.compareGroups(what, dashBoss, w, f, want)
			if i > 0 || strings.HasSuffix(g.field, "day") || strings.HasSuffix(g.field, "week") {
				continue
			}
			for k, x := range want {
				r.drillInto(what, dashBoss, w, f, app.Drill{Row: k}, x.ids)
			}
		}
	}

	// a condition on a number, whichever way it was typed in
	from, to := dayOf("2025-01-01"), dayOf("2026-12-01")
	f := app.DashFilter{From: &from, To: &to}
	g := secondGroups()[0]
	more := store.Widget{Type: "chart", GroupBy: g.field, DateField: g.date, Limit: 1000, Measures: eightWays, Where: rule("data.amount", "gte", "1000")}
	r.compareGroups("from a thousand", dashBoss, more, f, g.count(fs, from, to, func(f madeUp) bool { return f.paid && f.satang >= 100_000 }))

	// groups over the limit together, and the total of all
	total, rest := &secondSum{}, &secondSum{}
	all := g.count(fs, from, to, everything)
	few := store.Widget{Type: "chart", Chart: "table", GroupBy: g.field, DateField: g.date, Limit: 1, Others: true, Total: true, Measures: eightWays}
	res, err := r.s.Query(r.ctx, dashBoss, few, f)
	if err != nil || len(res.Rows) != 2 || len(res.Foot) != 9 {
		t.Fatalf("one group and the others: %+v %v", res, err)
	}
	for _, x := range fs {
		if x.has(g.date, from, to) {
			total.add(x)
			if g.of(x) != res.Rows[0][0] {
				rest.add(x)
			}
		}
	}
	if top := all[fmt.Sprint(res.Rows[0][0])]; top == nil || !alikeAll(res.Rows[0][1:], top.eight()) {
		t.Errorf("the largest group: %v", res.Rows[0])
	}
	if !alikeAll(res.Rows[1][1:], rest.eight()) || !alikeAll(res.Foot[1:], total.eight()) {
		t.Errorf("the others %v, want %v\nthe total %v, want %v", res.Rows[1], rest.eight(), res.Foot, total.eight())
	}
	r.drillInto("the others", dashBoss, few, f, app.Drill{Row: app.OthersKey}, rest.ids)
	r.drillInto("the total", dashBoss, few, f, app.Drill{Row: app.TotalKey}, total.ids)
}

// Beside the period before and the same one a year before; two ways across;
// rows of a table and tables in it.
func TestDashboardComparisonsAndTablesTwice(t *testing.T) {
	r := dashSetup(t)
	fs := madeUpCases(r, 240, 43)
	from, to := dayOf("2025-12-01"), dayOf("2026-04-01")
	f := app.DashFilter{From: &from, To: &to}
	sum := func(date string, from, to time.Time, more func(madeUp) bool) *secondSum {
		out := &secondSum{}
		for _, x := range fs {
			if x.has(date, from, to) && more(x) {
				out.add(x)
			}
		}
		return out
	}
	days := int(math.Round(to.Sub(from).Hours() / 24))
	for _, c := range []struct {
		to       string
		from, up time.Time
	}{{"", from.AddDate(0, 0, -days), from}, {"year", dayOf("2024-12-01"), dayOf("2025-04-01")}} {
		for _, date := range []string{"created", "closed", "data.day"} {
			w := store.Widget{Type: "figures", Compare: true, CompareTo: c.to, DateField: date, Measures: eightWays}
			res, err := r.s.Query(r.ctx, dashBoss, w, f)
			if err != nil || len(res.Rows) != 8 {
				t.Fatalf("%+v %v", res, err)
			}
			now, then := sum(date, from, to, everything), sum(date, c.from, c.up, everything)
			for i, row := range res.Rows {
				if !alike(row[1], now.eight()[i]) || !alike(row[2], then.eight()[i]) {
					t.Errorf("%s beside %q, %v: want %v and %v", date, c.to, row, now.eight()[i], then.eight()[i])
				}
			}
			r.drillInto(date+" before", dashBoss, w, f, app.Drill{Earlier: true}, then.ids)
		}
	}

	pivot := store.Widget{Type: "pivot", GroupBy: "status", SplitBy: "data.agency", DateField: "created", Total: true, TotalCol: true, Measures: eightWays[1:2]}
	res, err := r.s.Query(r.ctx, dashBoss, pivot, f)
	if err != nil {
		t.Fatal(err)
	}
	cell := func(status, office string) float64 {
		return sum("created", from, to, func(x madeUp) bool {
			return (status == app.TotalKey || x.status == status) && (office == "Total" || x.office() == office)
		}).sum()
	}
	statuses, offices := map[string]bool{}, map[string]bool{}
	for _, x := range fs {
		if x.has("created", from, to) {
			statuses[x.status], offices[x.office()] = true, true
		}
	}
	if len(offices) < 2 || len(res.Rows) != len(statuses) || len(res.Columns) != len(offices)+2 { // the name before, the total after
		t.Fatalf("two ways across: %v %v, want %v by %v", res.Columns, res.Rows, statuses, offices)
	}
	for _, row := range append(slices.Clone(res.Rows), res.Foot) {
		for j, office := range res.Columns[1:] {
			if want := cell(fmt.Sprint(row[0]), office); !alike(row[j+1], want) {
				t.Errorf("%v of %s: %v, want %v", row[0], office, row[j+1], want)
			}
		}
	}

	// each lot is a record, with the total of the lines in it
	n, prices := map[string]int{}, map[string]int64{}
	inAll, lots := int64(0), 0
	for _, x := range fs {
		if x.has("created", from, to) {
			for _, p := range x.lots {
				n[x.status]++
				prices[x.status] += p
				inAll += p
				lots++
			}
		}
	}
	res, err = r.s.Query(r.ctx, dashBoss, store.Widget{Type: "chart", Process: "buy", Rows: "data.lots", GroupBy: "status", DateField: "created",
		Measures: []store.Measure{{Agg: "count"}, {Agg: "sum", Field: "data.lots.lines.price"}}}, f)
	if err != nil || len(res.Rows) != len(n) {
		t.Fatalf("rows of a table: %v %v, want %v", res, err, n)
	}
	for _, row := range res.Rows {
		if k := fmt.Sprint(row[0]); !alike(row[1], float64(n[k])) || !alike(row[2], float64(prices[k])/100) {
			t.Errorf("lots of %s: %v, want %d and %v", k, row[1:], n[k], float64(prices[k])/100)
		}
	}
	res, err = r.s.Query(r.ctx, dashBoss, store.Widget{Type: "figures", Process: "buy", DateField: "created",
		Measures: []store.Measure{{Agg: "sum", Field: "data.lots.lines.price"}, {Agg: "sum", Field: "data.lots.#"}}}, f)
	if err != nil || !alike(res.Rows[0][1], float64(inAll)/100) || !alike(res.Rows[1][1], float64(lots)) {
		t.Fatalf("the tables of all cases: %v %v, want %v and %d", res, err, float64(inAll)/100, lots)
	}
}

// A list counts what a dashboard counts: its total, its groups, every page and
// the file.
func TestListFiguresTwice(t *testing.T) {
	r := dashSetup(t)
	fs := madeUpCases(r, 240, 47)
	of, all := map[string]*secondSum{}, &secondSum{}
	paid := map[string]madeUp{}
	for _, x := range fs {
		if x.process != "bud" {
			continue
		}
		if of[x.office()] == nil {
			of[x.office()] = &secondSum{}
		}
		of[x.office()].add(x)
		all.add(x)
		paid[x.id] = x
	}
	v := list("number data.amount data.agency")
	v.GroupBy, v.Size, v.SortBy = "data.agency", 20, "data.amount"
	ask := app.ListAsk{WorkView: v, More: rule("caseType", "eq", "bud")}
	var ids []string
	at, was := -1, math.Inf(-1)
	for page := 1; page <= (len(all.ids)+19)/20; page++ {
		ask.Page = page
		a := r.table(dashBoss, ask)
		if a.Total != len(all.ids) || !alike(a.Sums["data.amount"], all.sum()) || len(a.Groups) != len(of) {
			t.Fatalf("page %d: %d cases, %v, %d groups; want %d, %v, %d", page, a.Total, a.Sums, len(a.Groups), len(all.ids), all.sum(), len(of))
		}
		for _, g := range a.Groups {
			k := "—"
			if g.Label != nil {
				k = fmt.Sprint(g.Label)
			}
			if x := of[k]; x == nil || g.Count != len(x.ids) || !alike(g.Sums["data.amount"], x.sum()) {
				t.Errorf("group %q: %d %v, want %+v", k, g.Count, g.Sums, x)
			}
		}
		for _, row := range a.Rows {
			x := paid[row.ID]
			is := math.Inf(1) // without an amount: last
			if x.paid {
				is = float64(x.satang)
			}
			if row.Group < at || row.Group == at && is < was {
				t.Errorf("page %d: %s stands wrong", page, row.ID)
			}
			at, was = row.Group, is
			ids = append(ids, row.ID)
		}
	}
	slices.Sort(ids)
	if !slices.Equal(ids, slices.Sorted(slices.Values(all.ids))) {
		t.Errorf("the pages hold %d cases, want %d, each once", len(ids), len(all.ids))
	}

	f, err := r.s.ExportList(r.ctx, dashBoss, app.ListAsk{WorkView: v, More: ask.More}, "xlsx", app.ListPrint{Title: "T"})
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(f.Data))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := x.GetRows(x.GetSheetName(0), excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, row := range rows {
		if len(row) > 0 && paid[strings.TrimPrefix(row[0], "N")].id != "" {
			n[row[0]]++
			c, cell := paid[strings.TrimPrefix(row[0], "N")], ""
			if len(row) > 1 {
				cell = row[1]
			}
			if got, err := strconv.ParseFloat(cell, 64); c.paid && (err != nil || !alike(got, float64(c.satang)/100)) {
				t.Errorf("%s in the file: %q, want %v", c.id, cell, float64(c.satang)/100)
			}
		}
	}
	if len(n) != len(all.ids) {
		t.Errorf("%d cases in the file, want %d", len(n), len(all.ids))
	}
}

// Who may see some of the cases gets the figures of these alone, whichever way
// they ask; what is hidden from them is told by no figure and no filter.
func TestFiguresTellNothingOfOtherCases(t *testing.T) {
	r := dashSetup(t)
	v, err := r.s.S.GetVersion(r.ctx, "bud-1")
	if err != nil {
		t.Fatal(err)
	}
	v.Model.Data = append(v.Model.Data, store.DataField{Key: "secret", Label: "Secret", Type: "number", HiddenFor: []string{"clerk"}})
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	fs := madeUpCases(r, 160, 53)
	for i, x := range fs {
		c, err := r.s.S.GetCase(r.ctx, x.id)
		if err != nil {
			t.Fatal(err)
		}
		if x.process == "bud" {
			c.Instance.Vars["secret"] = float64(i + 1)
			if err := r.s.S.PutCase(r.ctx, c); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, p := range []*store.AccessPolicy{ // purchases are the matter of others
		{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:bud", Level: "view", Scope: rule("data.agency", "eq", "a")}}},
		{Role: "finance", Entries: []store.AccessEntry{{Target: "case:buy", Level: "view"}}}} {
		if _, err := r.s.SaveAccessPolicy(r.ctx, sysAdmin, p); err != nil {
			t.Fatal(err)
		}
	}
	sees := func(x madeUp) bool { return x.process == "bud" && (x.agency == "a" || x.by == clerk.ID) }
	from, to := dayOf("2024-06-01"), dayOf("2026-12-20")
	f := app.DashFilter{From: &from, To: &to}
	for _, g := range secondGroups() {
		w := store.Widget{Type: "chart", GroupBy: g.field, DateField: g.date, Limit: 1000, Measures: eightWays}
		mine := g.count(fs, from, to, sees)
		r.compareGroups("a clerk by "+g.field, clerk, w, f, mine)
		if strings.HasSuffix(g.field, "day") || strings.HasSuffix(g.field, "week") {
			continue
		}
		for k := range g.count(fs, from, to, everything) { // also behind bars they were not shown
			ids := []string{}
			if mine[k] != nil {
				ids = mine[k].ids
			}
			r.drillInto("a clerk by "+g.field, clerk, w, f, app.Drill{Row: k}, ids)
		}
	}
	ids := []string{}
	for _, x := range fs {
		if sees(x) {
			ids = append(ids, x.id)
		}
	}
	lv := list("number")
	lv.Size = 200
	var shown, may []string
	for _, row := range r.table(clerk, app.ListAsk{WorkView: lv}).Rows {
		shown = append(shown, row.ID)
	}
	for _, x := range fs {
		if sees(x) || x.by == clerk.ID { // whoever opened a case follows it, also one of a kind that is not for them
			may = append(may, x.id)
		}
	}
	slices.Sort(shown)
	if !slices.Equal(shown, slices.Sorted(slices.Values(may))) {
		t.Errorf("a list shows %v, want %v", shown, may)
	}

	hidden := []store.Measure{{Agg: "sum", Field: "data.secret"}, {Agg: "max", Field: "data.secret"}, {Agg: app.Distinct, Field: "data.secret"},
		{Agg: "count", Where: rule("data.secret", "gte", "1")}, {Agg: "count", Where: rule("data.secret", "filled", "")}}
	fig := store.Widget{Type: "figures", DateField: "any", Measures: hidden}
	r.wantOf(clerk, "hidden figures", fig, f, "[[ 0] [ <nil>] [ 0] [ 0] [ 0]]")
	r.wantOf(clerk, "groups by a hidden field", store.Widget{Type: "chart", GroupBy: "data.secret", DateField: "any", Measures: []store.Measure{{Agg: "count"}}}, f, fmt.Sprintf("[[— %d]]", len(ids)))
	f.Where = rule("data.secret", "gte", "1")
	r.wantOf(clerk, "a page filter on a hidden field", store.Widget{Type: "figures", DateField: "any", Measures: []store.Measure{{Agg: "count"}}}, f, "[[ 0]]")
}

func (r *dashRun) wantOf(by app.Actor, what string, w store.Widget, f app.DashFilter, want string) {
	r.t.Helper()
	x, err := r.s.Query(r.ctx, by, w, f)
	if err != nil {
		r.t.Fatal(err)
	}
	if got := fmt.Sprint(x.Rows); got != want {
		r.t.Errorf("%s: %s, want %s", what, got, want)
	}
}
