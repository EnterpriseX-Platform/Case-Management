package app_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/xuri/excelize/v2"
)

var exportAdmin = app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}

func TestCaseListExport(t *testing.T) {
	s, ctx, now := opsSetup(t, &flaky{})
	for i := 0; i < 3; i++ {
		startAndFill(t, s, ctx)
	}
	f, err := s.ExportCases(app.WithLang(ctx, "en"), exportAdmin, app.CaseListFilter{Columns: []string{"number", "title", "caseType", "status", "createdAt", "data.amount"}}, "xlsx")
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(f.Data))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := x.GetRows("Cases")
	if len(rows) != 4 || len(rows[0]) != 6 || rows[0][0] != "Case number" || rows[1][2] != "Ops" || rows[1][5] != "10" {
		t.Fatalf("rows %q", rows)
	}
	p, err := s.ExportCases(ctx, exportAdmin, app.CaseListFilter{Status: "running"}, "pdf")
	if err != nil || !bytes.HasPrefix(p.Data, []byte("%PDF")) || p.Type != app.TypePDF {
		t.Fatalf("pdf %v", err)
	}

	// access: someone whose role may not view this case type sees nothing,
	// the person who opened the cases sees them
	if _, err := s.SaveAccessPolicy(ctx, exportAdmin, &store.AccessPolicy{Role: "guest", Entries: []store.AccessEntry{{Target: "case:ops", Level: "none"}}}); err != nil {
		t.Fatal(err)
	}
	guest := app.Actor{ID: "g1", Roles: []string{"guest"}}
	tb, _, err := s.CaseList(ctx, guest, app.CaseListFilter{})
	if err != nil || len(tb.Rows) != 0 {
		t.Fatalf("guest sees %d cases (%v)", len(tb.Rows), err)
	}
	tb, _, _ = s.CaseList(ctx, clerk, app.CaseListFilter{Q: "zzz-no-match"})
	if len(tb.Rows) != 0 {
		t.Fatal("search not applied")
	}
	_ = now
}

func TestReportTemplateGroupingTotals(t *testing.T) {
	s, ctx, now := opsSetup(t, &flaky{})
	base := *now
	for i, day := range []int{0, 0, 2} {
		*now = base.AddDate(0, 0, day).Add(time.Duration(i) * time.Minute)
		startAndFill(t, s, ctx)
	}
	*now = base.AddDate(0, 0, 3)
	if _, err := s.SaveReportTemplate(ctx, clerk, &store.ReportTemplate{Name: "x", Columns: []string{"number"}}); err == nil {
		t.Fatal("non-admin saved a template")
	}
	tpl, err := s.SaveReportTemplate(ctx, exportAdmin, &store.ReportTemplate{Name: "Daily tracking", Lang: "en", Process: "ops", From: "now-4d",
		Columns: []string{"number", "status", "data.amount"}, GroupBy: "created.day", Totals: []string{"data.amount"}, Roles: []string{"clerk"},
		Schedule: &store.Report{Enabled: true, Every: "daily", At: "09:00", Emails: []string{"lead@example.test"}, Formats: []string{"pdf", "xlsx"}}})
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.RunReportTemplate(ctx, clerk, tpl, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if run.Count != 3 || len(run.Groups) != 5 {
		t.Fatalf("count %d groups %d", run.Count, len(run.Groups))
	}
	counts := map[string]int{}
	for _, g := range run.Groups {
		counts[g.Key] = g.Count
	}
	if counts[base.Format("2006-01-02")] != 2 || counts[base.AddDate(0, 0, 2).Format("2006-01-02")] != 1 || counts[base.AddDate(0, 0, 1).Format("2006-01-02")] != 0 {
		t.Fatalf("groups %v", counts)
	}
	if run.Sums[0] != 30.0 || run.Groups[1].Sums[0] != 20.0 {
		t.Fatalf("sums %v / %v", run.Sums, run.Groups[1].Sums)
	}
	sum := run.SummaryTable()
	if sum.Totals[1] != 3.0 || len(sum.Rows) != 5 {
		t.Fatalf("summary %v", sum)
	}
	files, err := run.Files([]string{"pdf", "xlsx"}, *now)
	if err != nil || len(files) != 2 || !bytes.HasPrefix(files[0].Data, []byte("%PDF")) {
		t.Fatalf("files %v", err)
	}
	x, _ := excelize.OpenReader(bytes.NewReader(files[1].Data))
	if rows, _ := x.GetRows("Cases"); len(rows) != 4 || rows[0][0] != "Created (day)" {
		t.Fatalf("detail rows %q", rows)
	}

	// someone the template is not shared with cannot run it
	if _, err := s.ReportTemplate(ctx, app.Actor{ID: "z", Roles: []string{"guest"}}, tpl.ID); err == nil {
		t.Fatal("template visible to an outsider")
	}

	// the schedule e-mails both files
	*now = time.Date(base.Year(), base.Month(), base.Day()+3, 9, 0, 30, 0, base.Location())
	last := now.Add(-24 * time.Hour)
	tpl.Schedule.LastSent = &last
	s.S.PutReportTemplate(ctx, tpl)
	if n, err := s.RunReports(ctx); err != nil || n != 1 {
		t.Fatalf("sent %d (%v)", n, err)
	}
	ms, _ := s.S.ListOutbox(ctx, "", "", 100)
	found := false
	for _, m := range ms {
		if m.To == "lead@example.test" && len(m.Attachments) == 2 {
			found = true
		}
	}
	if !found {
		t.Fatal("no e-mail with attachments")
	}
}

func TestDashboardExport(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	for i := 0; i < 2; i++ {
		startAndFill(t, s, ctx)
	}
	d, err := s.SaveDashboard(ctx, exportAdmin, &store.Dashboard{Name: "Ops overview", Days: 7, Widgets: []store.Widget{
		{ID: "w1", Type: "chart", Title: "By status", Chart: "bars", Source: "cases", GroupBy: "status", Measures: []store.Measure{{Label: "Cases", Agg: "count"}}},
		{ID: "w2", Type: "text", Title: "Note", Text: "Weekly view"},
		{ID: "w3", Type: "cases", Title: "Latest", Source: "cases", Limit: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.ExportDashboard(ctx, exportAdmin, d.ID, "pdf", app.DashExportInput{})
	if err != nil || !bytes.HasPrefix(f.Data, []byte("%PDF")) {
		t.Fatalf("pdf %v", err)
	}
	x, err := s.ExportDashboard(ctx, exportAdmin, d.ID, "xlsx", app.DashExportInput{Panel: d.Widgets[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	xf, _ := excelize.OpenReader(bytes.NewReader(x.Data))
	rows, _ := xf.GetRows("By status")
	if len(rows) < 2 || rows[0][1] != "Cases" {
		t.Fatalf("panel rows %q", rows)
	}
	if _, err := s.ExportDashboard(ctx, exportAdmin, d.ID, "xlsx", app.DashExportInput{Panel: "nope"}); err == nil {
		t.Fatal("unknown panel exported")
	}
}
