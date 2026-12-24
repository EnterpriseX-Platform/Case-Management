package app_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/xuri/excelize/v2"
)

// The same name can be an amount in one case type, or one version, and a plain
// number in another: what is counted says which.
func TestPlainNumbersAreNoMoney(t *testing.T) {
	r := dashSetup(t)
	put := func(id, process string, no int, status store.VersionStatus, fs ...store.DataField) {
		t.Helper()
		if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: id, ProcessKey: process, No: no, Status: status, Model: &store.CaseModel{Stages: []store.Stage{{Key: "stage", Name: "S"}}, Data: fs}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.s.S.PutProcess(r.ctx, &store.ProcessDef{Key: "road", Name: "Roads"}); err != nil {
		t.Fatal(err)
	}
	amount := store.DataField{Key: "amount", Label: "Length", Type: "number"} // kilometres
	put("road-1", "road", 1, store.Published, amount)
	r.add("road", "2026-12-01", "", map[string]any{"amount": 2.5})
	sum := store.Widget{ID: "f", Type: "figures", Title: "F", Measures: []store.Measure{{ID: "s", Label: "Sum", Agg: "sum", Field: "data.amount"}}}
	report := func(d store.Dashboard) string {
		t.Helper()
		d.Name, d.Owner, d.Days, d.Widgets = "D", "boss", 30, []store.Widget{sum, {ID: "t", Type: "text", Title: "T", Text: "Only {{filters}}"}}
		text, err := r.s.ReportText(app.WithLang(r.ctx, "en"), &d)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	text := report(store.Dashboard{Process: "road", Where: []store.ViewRule{{Field: "data.amount", Op: "gte", Value: "1.5"}}})
	if strings.Contains(text, "2.50") || strings.Contains(text, "1.50") || !strings.Contains(text, "from 1.5") {
		t.Errorf("a length is written as money:\n%s", text)
	}

	run, err := r.s.RunReportTemplate(r.ctx, dashBoss, &store.ReportTemplate{Name: "R", Lang: "en", Process: "road", Columns: []string{"data.amount"}}, "now-30d", "now")
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Money) > 0 {
		t.Errorf("a report of lengths: %v", run.Money)
	}
	for process, kind := range map[string]string{"road": "number", "bud": "money"} {
		l, err := r.s.CaseTable(r.ctx, dashBoss, app.ListAsk{WorkView: store.WorkView{Columns: store.Cols("data.amount"), Filters: []store.ViewRule{{Field: "caseType", Op: "eq", Value: process}}}})
		if err != nil {
			t.Fatal(err)
		}
		if l.Columns[0].Type != kind {
			t.Errorf("list of %s: %s", process, l.Columns[0].Type)
		}
	}

	// what somebody is still drafting changes no figure
	amount.Type = "money"
	put("road-2", "road", 2, store.Draft, amount)
	if text = report(store.Dashboard{Process: "road"}); strings.Contains(text, "2.50") {
		t.Errorf("the draft decides:\n%s", text)
	}
}

// An amount can stand in a case as text: from another system, or from when
// the question was one for text.
func TestAmountsKeptAsText(t *testing.T) {
	r := dashSetup(t)
	r.add("bud", "2026-12-01", "", map[string]any{"agency": "a", "amount": "1234.5", "project": "2569.5"})
	run, err := r.s.RunReportTemplate(r.ctx, dashBoss, &store.ReportTemplate{Name: "R", Lang: "en", Process: "bud", Columns: []string{"data.amount", "data.project"}, Totals: []string{"data.amount"}}, "now-30d", "now")
	if err != nil {
		t.Fatal(err)
	}
	files, err := run.Files([]string{"xlsx"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(files[0].Data))
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := x.GetCellValue("Cases", "A2"); a != "1,234.50" {
		t.Errorf("report: %q", a)
	}
	if b, _ := x.GetCellValue("Cases", "B2"); b != "2569.5" {
		t.Errorf("a text became a number: %q", b)
	}
	list := store.Widget{Type: "cases", Title: "List", Process: "bud", Columns: []string{"data.amount", "data.project"}}
	text, err := r.s.ReportText(app.WithLang(r.ctx, "en"), &store.Dashboard{Name: "D", Owner: "boss", Days: 30, Widgets: []store.Widget{list}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "1,234.50") || !strings.Contains(text, "2569.5") {
		t.Errorf("dashboard:\n%s", text)
	}
}

// Two columns with one heading, a length and an amount: a total belongs to its
// column, not to the first one of that name.
func TestTotalsKnowTheirColumn(t *testing.T) {
	r := dashSetup(t)
	m := &store.CaseModel{Data: []store.DataField{{Key: "len", Label: "Total", Type: "number"}, {Key: "sum", Label: "Total", Type: "money"}}}
	if err := r.s.S.PutProcess(r.ctx, &store.ProcessDef{Key: "two", Name: "Two"}); err != nil {
		t.Fatal(err)
	}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "two-1", ProcessKey: "two", No: 1, Status: store.Published, Model: m}); err != nil {
		t.Fatal(err)
	}
	r.add("two", "2026-12-01", "", map[string]any{"len": 2.5, "sum": 7.5})
	run, err := r.s.RunReportTemplate(r.ctx, dashBoss, &store.ReportTemplate{Name: "R", Lang: "en", Process: "two", Columns: []string{"data.len", "data.sum"}, Totals: []string{"data.sum"}}, "now-30d", "now")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js(run), `"totalAt":[1]`) {
		t.Errorf("which column a total adds up: %s", js(run))
	}
}

// Letters: money kept as text, below nought, and rounds of nothing.
func TestAmountsInLetters(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "off": {"officer"}})
	k.form("ask", `[{"key":"no","label":"No","type":"text"}]`)
	k.publish("p", flow(`<userTask id="t" cm:role="officer" cm:form="ask"/>`), &store.CaseModel{
		Data: []store.DataField{{Key: "back", Label: "Back", Type: "money"}, {Key: "old", Label: "Old", Type: "money"}, {Key: "year", Label: "Year", Type: "text"},
			{Key: "items", Label: "Items", Type: "list", Columns: []store.DataField{{Key: "what", Label: "What", Type: "text"}, {Key: "cost", Label: "Cost", Type: "money", Total: true}, {Key: "tax", Label: "Tax", Type: "money", Total: true}}}},
		Letters: []store.Letter{{Key: "l", Name: "L", Body: "{{back}} {{old}} {{year}}\n\n{{items}}"}}})
	c := k.start(fundAnn, "p", nil)
	x, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	for key, v := range map[string]any{"back": -1234.5, "old": "1500.5", "year": "2569", "items": []any{map[string]any{"what": "A", "cost": 0.1}, map[string]any{"what": "B", "cost": "0.2"}}} {
		x.Instance.Vars[key] = v
	}
	k.ok(k.s.S.RewriteCase(k.ctx, x))
	l, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "l")
	k.ok(err)
	if l.Values["back"] != "-1,234.50" || l.Values["old"] != "1,500.50" || l.Values["year"] != "2569" {
		t.Error(js(l.Values))
	}
	if got := js(l.Tables["items"].Rows); got != `[["A","0.10",""],["B","0.20",""],["รวม","0.30",""]]` {
		t.Error(got)
	}
}
