package app_test

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/xuri/excelize/v2"
)

var reportMaker = app.Actor{ID: "dee", Name: "Dee", Roles: []string{app.RoleDesigner, app.RoleSupervisor}}

func yearReport() store.ReportTemplate {
	count := store.Measure{Label: "คำขอ", Agg: "count"}
	return store.ReportTemplate{Name: "สรุปคำของบประมาณ", Roles: []string{app.RoleSupervisor},
		Head:   &store.ReportHead{Picture: "data:image/png;base64," + base64.StdEncoding.EncodeToString(sign()), Unit: "กองแผน"},
		Ask:    []store.ReportAsk{{Kind: "year"}, {Kind: "org", Fields: map[string]string{"bud": "agency"}}, {Kind: "status"}},
		Values: []store.ReportValue{{ID: "v1", Measure: store.Measure{Label: "ยอดรวม", Agg: "sum", Field: "data.amount", Process: "bud"}}},
		Blocks: []store.ReportBlock{
			{Type: "heading", Text: "ภาพรวม {{period}}"},
			{Type: "text", Text: "ยอดรวม **{{v1}}** บาท ของ{{organisation}}\n\n- ข้อหนึ่ง\n- ข้อสอง"},
			{Type: "data", Data: &store.Widget{Type: "figures", Title: "ตัวเลข", Process: "bud", Measures: []store.Measure{count}}},
			{Type: "data", Data: &store.Widget{Type: "chart", Title: "รายเดือน", Process: "bud", GroupBy: "created.month", Measures: []store.Measure{count}}},
			{Type: "data", Data: &store.Widget{Type: "chart", Chart: "table", Title: "ทุกปี", Process: "bud", GroupBy: "created.fiscalYear", DateField: "any", Measures: []store.Measure{count}}, Free: true},
			{Type: "break"},
			{Type: "data", Data: &store.Widget{Type: "cases", Title: "รายการ", Process: "bud", Columns: []string{"data.agency", "data.amount", "data.day", "status"}}},
			{Type: "sign", Sign: []store.ReportSigner{{Role: "ผู้จัดทำ", Name: "ดี", Post: "นักวิเคราะห์"}, {Role: "ผู้ตรวจ"}}},
		}}
}

// sign is a picture that can be read.
func sign() []byte {
	m := image.NewRGBA(image.Rect(0, 0, 60, 60))
	for i := range 60 {
		m.Set(i, i, color.RGBA{180, 20, 20, 255})
		m.Set(i, 30, color.RGBA{180, 20, 20, 255})
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	return b.Bytes()
}

func reportSetup(t *testing.T) *dashRun {
	r := dashSetup(t)
	for _, o := range []store.Organization{{Code: "min", Name: "กระทรวง ก", Active: true}, {Code: "a", Name: "กรม เอ", Active: true, Parent: "min"}, {Code: "b", Name: "กรม บี", Active: true}} {
		if err := r.s.S.PutOrg(r.ctx, &o); err != nil {
			t.Fatal(err)
		}
	}
	r.add("bud", "2026-11-05", "", map[string]any{"agency": "a", "amount": 1000.5, "day": "2026-11-20"})
	r.add("bud", "2026-12-05", "2026-12-10", map[string]any{"agency": "b", "amount": 2000.0})
	r.add("bud", "2026-06-05", "2026-07-10", map[string]any{"agency": "a", "amount": 7.0}) // the budget year before
	return r
}

func docPart(t *testing.T, data []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") { // every part must be good XML
			rc, _ := f.Open()
			d := xml.NewDecoder(rc)
			for {
				if _, err := d.Token(); err == io.EOF {
					break
				} else if err != nil {
					t.Fatalf("%s: %v", f.Name, err)
				}
			}
			rc.Close()
		}
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	return string(b)
}

func TestReportDocument(t *testing.T) {
	r := reportSetup(t)
	tpl, err := r.s.SaveReportDraft(r.ctx, reportMaker, "", app.ReportDraft{Content: yearReport()})
	if err != nil {
		t.Fatal(err)
	}
	// nobody else sees it before it is published
	if _, err := r.s.ReportTemplate(r.ctx, dashBoss, tpl.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("an unpublished report is open: %v", err)
	}
	if tpl, err = r.s.PublishReport(r.ctx, reportMaker, tpl.ID, tpl.Rev, "first"); err != nil {
		t.Fatal(err)
	}
	seen, err := r.s.ReportTemplate(r.ctx, dashBoss, tpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	d, err := r.s.RunReportDoc(r.ctx, dashBoss, seen, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Period != "ปีงบประมาณ พ.ศ. 2570" || d.Blocks[0].Title != "ภาพรวม ปีงบประมาณ พ.ศ. 2570" || d.Values["v1"] != "3,000.50" || d.Values["organisation"] != "ทั้งหมด" {
		t.Fatalf("%q %q %v", d.Period, d.Blocks[0].Title, d.Values)
	}
	if f := d.Blocks[2].Figures; len(f) != 1 || f[0].Value != "2" {
		t.Fatalf("figures %+v", f)
	}
	if c := d.Blocks[3].Chart; len(c.Labels) != 2 || c.Labels[0] != "พ.ย. 2569" || *c.Series[0].Values[0] != 1 {
		t.Fatalf("chart %+v", c)
	}
	// the block that does not follow the questions still has both years
	if x := d.Blocks[4].Table; len(x.Rows) != 2 || x.Head[0] != "ปีงบประมาณ" || x.Rows[0][0] != "2569" || x.Rows[1][1] != "2" {
		t.Fatalf("free table %+v", x)
	}
	x := d.Blocks[6].Table
	if len(x.Rows) != 2 || !x.Num[3] || x.Rows[1][3] != "1,000.50" || x.Rows[0][3] != "2,000" || x.Rows[1][4] != "20 พ.ย. 2569" || x.Rows[0][5] != "เสร็จสิ้น" || x.Cases[0] == "" {
		t.Fatalf("cases %+v", x)
	}

	// the answers: a ministry includes what belongs to it
	if d, err = r.s.RunReportDoc(r.ctx, dashBoss, seen, map[string]string{"year": "2026", "org": "min", "status": "completed"}); err != nil {
		t.Fatal(err)
	}
	if d.Blocks[2].Figures[0].Value != "1" || d.Values["v1"] != "7" || d.Values["organisation"] != "กระทรวง ก" || len(d.Asked) != 2 {
		t.Fatalf("%+v %v", d.Blocks[2].Figures, d.Values)
	}
	for _, bad := range []map[string]string{{"year": "x"}, {"org": "nope"}, {"status": "weird"}} {
		if _, err := r.s.RunReportDoc(r.ctx, dashBoss, seen, bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}

	// files
	file := func(f string) []byte {
		x, err := r.s.ExportReportDoc(r.ctx, dashBoss, seen, nil, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		return x.Data
	}
	if b := file("pdf"); !bytes.HasPrefix(b, []byte("%PDF")) || bytes.Count(b, []byte("/Type /Page\n")) < 2 {
		t.Fatal("pdf")
	}
	if to := os.Getenv("CM_REPORT_OUT"); to != "" { // to look at them
		for _, f := range []string{"pdf", "docx", "xlsx"} {
			os.WriteFile(to+"/report."+f, file(f), 0o644)
		}
	}
	word := docPart(t, file("docx"), "word/document.xml")
	for _, want := range []string{"ภาพรวม ปีงบประมาณ พ.ศ. 2570", "3,000.50", `w:type="page"`, "rLogo", "rChart1", "ผู้จัดทำ", "กองแผน"} {
		if !strings.Contains(word, want) {
			t.Errorf("Word has no %q", want)
		}
	}
	xf, err := excelize.OpenReader(bytes.NewReader(file("xlsx")))
	if err != nil {
		t.Fatal(err)
	}
	if rows, _ := xf.GetRows("รายการ"); len(rows) != 3 || rows[2][3] != "1,000.50" || rows[1][3] != "2,000" {
		t.Fatalf("Excel %q", rows)
	}
	if _, err := r.s.ExportReportDoc(r.ctx, dashBoss, seen, nil, "exe"); err == nil {
		t.Fatal("unknown format")
	}
}

func TestReportDocumentShowsOnlyWhatOneMaySee(t *testing.T) {
	r := reportSetup(t)
	c := yearReport()
	c.Roles = []string{"reader"} // who has no right to dashboards at all
	tpl, err := r.s.SaveReportDraft(r.ctx, reportMaker, "", app.ReportDraft{Content: c})
	if err != nil {
		t.Fatal(err)
	}
	if tpl, err = r.s.PublishReport(r.ctx, reportMaker, tpl.ID, tpl.Rev, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SaveAccessPolicy(r.ctx, exportAdmin, &store.AccessPolicy{Role: "reader", Entries: []store.AccessEntry{{Target: "case:bud", Level: "none"}, {Target: "area:dashboards", Level: "none"}}}); err != nil {
		t.Fatal(err)
	}
	reader := app.Actor{ID: "rea", Roles: []string{"reader"}}
	seen, err := r.s.ReportTemplate(r.ctx, reader, tpl.ID)
	if err != nil || seen.Draft != nil || seen.Schedule != nil {
		t.Fatalf("%+v %v", seen, err)
	}
	d, err := r.s.RunReportDoc(r.ctx, reader, seen, nil)
	if err != nil || d.Blocks[2].Err != "" || d.Blocks[2].Figures[0].Value != "0" || len(d.Blocks[6].Table.Rows) != 0 || d.Values["v1"] != "0" {
		t.Fatalf("a reader without rights to the cases: %+v %v %v", d.Blocks[2], d.Values, err)
	}
	for what, err := range map[string]error{
		"draft":   second(r.s.SaveReportDraft(r.ctx, reader, tpl.ID, app.ReportDraft{Rev: tpl.Rev, Content: c})),
		"new":     second(r.s.SaveReportDraft(r.ctx, reader, "", app.ReportDraft{Content: c})),
		"publish": second(r.s.PublishReport(r.ctx, reader, tpl.ID, tpl.Rev, "")),
		"copy":    second(r.s.CopyReport(r.ctx, reader, tpl.ID, "x")),
		"past":    second(r.s.KeptVersions(r.ctx, reader, "report", tpl.ID)),
		"boss":    second(r.s.SaveReportDraft(r.ctx, dashBoss, tpl.ID, app.ReportDraft{Rev: tpl.Rev, Content: c})), // builds reports, but this is not his
	} {
		if !errors.Is(err, app.ErrForbidden) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// who sees the cases but may not take them out: the report stays on the screen
	if _, err := r.s.SaveAccessPolicy(r.ctx, exportAdmin, &store.AccessPolicy{Role: "reader", Entries: []store.AccessEntry{{Target: "case:bud", Level: "view", Without: []string{"export"}}}}); err != nil {
		t.Fatal(err)
	}
	if d, err := r.s.RunReportDoc(r.ctx, reader, seen, nil); err != nil || len(d.Blocks[6].Table.Rows) == 0 {
		t.Fatalf("on the screen: %v", err)
	}
	if _, err := r.s.ExportReportDoc(r.ctx, reader, seen, nil, "pdf"); err != nil {
		t.Fatalf("print is left: %v", err)
	}
	for _, f := range []string{"xlsx", "docx"} {
		if _, err := r.s.ExportReportDoc(r.ctx, reader, seen, nil, f); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("%s without the right to export: %v", f, err)
		}
	}
	// another organisation of the installation knows nothing of it
	if _, err := r.s.ReportTemplate(store.WithTenant(r.ctx, "other"), exportAdmin, tpl.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("other tenant: %v", err)
	}
}

func second[T any](_ T, err error) error { return err }

func TestReportDraftsAndVersions(t *testing.T) {
	r := reportSetup(t)
	c := yearReport()
	tpl, err := r.s.SaveReportDraft(r.ctx, reportMaker, "", app.ReportDraft{Content: c})
	if err != nil {
		t.Fatal(err)
	}
	id := tpl.ID
	if tpl, err = r.s.PublishReport(r.ctx, reportMaker, id, tpl.Rev, "first"); err != nil {
		t.Fatal(err)
	}
	was := tpl.Rev
	c.Name, c.Blocks = "ใหม่", append(c.Blocks, store.ReportBlock{Type: "text", Text: "{{v9}}"})
	if _, err := r.s.SaveReportDraft(r.ctx, reportMaker, id, app.ReportDraft{Rev: tpl.Rev - 1, Content: c}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("overwrote a newer one: %v", err)
	}
	if tpl, err = r.s.SaveReportDraft(r.ctx, reportMaker, id, app.ReportDraft{Rev: tpl.Rev, Content: c}); err != nil {
		t.Fatal(err)
	}
	if x, _ := r.s.ReportTemplate(r.ctx, dashBoss, id); x.Name != "สรุปคำของบประมาณ" || x.Draft != nil {
		t.Fatalf("people see the draft: %+v", x)
	}
	if _, err := r.s.PublishReport(r.ctx, reportMaker, id, tpl.Rev, ""); err == nil || !strings.Contains(err.Error(), "{{v9}}") {
		t.Fatalf("published a text with a value that is not there: %v", err)
	}
	c.Blocks = c.Blocks[:2]
	if tpl, err = r.s.SaveReportDraft(r.ctx, reportMaker, id, app.ReportDraft{Rev: tpl.Rev, Content: c}); err != nil {
		t.Fatal(err)
	}
	if tpl, err = r.s.PublishReport(r.ctx, reportMaker, id, tpl.Rev, "second"); err != nil || tpl.Live != 2 {
		t.Fatal(tpl, err)
	}
	vs, err := r.s.KeptVersions(r.ctx, reportMaker, "report", id)
	if err != nil || len(vs) != 2 || vs[0].Note != "second" {
		t.Fatalf("%+v %v", vs, err)
	}
	if tpl, err = r.s.BackReport(r.ctx, reportMaker, id, tpl.Rev, was); err != nil || tpl.Draft == nil || tpl.Draft.Name != "สรุปคำของบประมาณ" || tpl.Name != "ใหม่" {
		t.Fatalf("%+v %v", tpl, err)
	}
	if tpl, err = r.s.DropReportDraft(r.ctx, reportMaker, id, tpl.Rev); err != nil || tpl.Draft != nil {
		t.Fatal(err)
	}
	cp, err := r.s.CopyReport(r.ctx, reportMaker, id, "สำเนา")
	if err != nil || cp.ID == id || cp.Live != 0 || cp.Draft.Name != "สำเนา" || cp.Draft.Roles != nil {
		t.Fatalf("%+v %v", cp, err)
	}
	// a document is not saved over by the way tables are
	if _, err := r.s.SaveReportTemplate(r.ctx, reportMaker, &store.ReportTemplate{ID: id, Name: "x", Columns: []string{"number"}}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("%v", err)
	}
	// a table keeps its versions as well
	tb, err := r.s.SaveReportTemplate(r.ctx, reportMaker, &store.ReportTemplate{Name: "ตาราง", Columns: []string{"number"}})
	if err != nil {
		t.Fatal(err)
	}
	first := tb.Rev
	tb.Name = "ตาราง 2"
	if tb, err = r.s.SaveReportTemplate(r.ctx, reportMaker, tb); err != nil {
		t.Fatal(err)
	}
	if tb, err = r.s.BackReport(r.ctx, reportMaker, tb.ID, tb.Rev, first); err != nil || tb.Name != "ตาราง" {
		t.Fatalf("%+v %v", tb, err)
	}
}

func TestReportDocumentByMail(t *testing.T) {
	r := reportSetup(t)
	c := yearReport()
	c.Schedule = &store.Report{Enabled: true, Every: "daily", At: "11:59", Emails: []string{"lead@example.test"}, Formats: []string{"pdf", "docx"}}
	r.s.S.PutUser(r.ctx, &store.UserProfile{ID: reportMaker.ID, Roles: reportMaker.Roles, Active: true})
	tpl, err := r.s.SaveReportDraft(r.ctx, reportMaker, "", app.ReportDraft{Content: c})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := r.s.RunReports(r.ctx); n != 0 {
		t.Fatal("a draft was sent")
	}
	if _, err = r.s.PublishReport(r.ctx, reportMaker, tpl.ID, tpl.Rev, ""); err != nil {
		t.Fatal(err)
	}
	if n, err := r.s.RunReports(r.ctx); err != nil || n != 1 {
		t.Fatalf("sent %d %v", n, err)
	}
	if n, _ := r.s.RunReports(r.ctx); n != 0 {
		t.Fatal("sent twice")
	}
	r.now = r.now.Add(24 * time.Hour)
	if n, _ := r.s.RunReports(r.ctx); n != 1 {
		t.Fatal("not sent the next day")
	}
	ms, _ := r.s.S.ListOutbox(r.ctx, "", "", 10)
	if len(ms) != 2 || len(ms[0].Attachments) != 2 || !strings.HasSuffix(ms[0].Attachments[1].Name, ".docx") {
		t.Fatalf("%d mails", len(ms))
	}
}

func TestReportInAnApp(t *testing.T) {
	r := twoApps(t)
	tpl, err := r.s.SaveReportDraft(r.ctx, reportMaker, "", app.ReportDraft{Content: store.ReportTemplate{Name: "ในแอป", Blocks: []store.ReportBlock{
		{Type: "data", Data: &store.Widget{Type: "figures", Measures: []store.Measure{{Label: "n", Agg: "count"}}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	a.Draft.Menu = append(a.Draft.Menu, store.AppMenu{Key: "r", Label: store.Text{Th: "รายงาน"}, Kind: "report", Ref: tpl.ID, Roles: []string{"clerk"}})
	if _, err := r.s.SaveApp(r.ctx, designer, "alpha", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.RequestRelease(r.ctx, designer, "alpha", ""); err == nil {
		t.Fatal("released with a report that nobody published")
	}
	if tpl, err = r.s.PublishReport(r.ctx, reportMaker, tpl.ID, tpl.Rev, ""); err != nil {
		t.Fatal(err)
	}
	r.release("alpha")
	amy, bob := r.as("amy", "a-staff"), r.as("bob", "b-staff")
	r.open(amy, "alpha")
	r.open(bob, "beta")
	in := r.in(amy, "alpha")
	seen, err := r.s.ReportTemplate(in, amy, tpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := r.s.RunReportDoc(in, amy, seen, nil); err != nil || d.Blocks[0].Figures[0].Value != "1" {
		t.Fatalf("%+v %v", d, err)
	}
	if l, _ := r.s.ReportTemplates(in, amy); len(l) != 1 {
		t.Fatalf("the app lists %d reports", len(l))
	}
	if _, err := r.s.ReportTemplate(r.ctx, amy, tpl.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("open outside the app: %v", err)
	}
	if _, err := r.s.ReportTemplate(r.in(bob, "beta"), bob, tpl.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("open in another app: %v", err)
	}
	// a release does not change when the report does
	c := *tpl
	c.Name = "ชื่ออื่น"
	if tpl, err = r.s.SaveReportDraft(r.ctx, reportMaker, tpl.ID, app.ReportDraft{Rev: tpl.Rev, Content: c}); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.PublishReport(r.ctx, reportMaker, tpl.ID, tpl.Rev, ""); err != nil {
		t.Fatal(err)
	}
	if seen, _ = r.s.ReportTemplate(in, amy, tpl.ID); seen.Name != "ในแอป" {
		t.Fatalf("the release shows %q", seen.Name)
	}
	if err := r.s.DeleteReportTemplate(r.ctx, reportMaker, tpl.ID); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("deleted a report that is in a menu: %v", err)
	}

	// and it travels in the pack of the app
	data, name, err := r.s.ExportWholeApp(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := importer.Parse(name, data, importer.Options{})
	if err != nil || len(b.Reports) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	s2 := app.New(newStore(t), nil, []byte("x"))
	if _, err := importer.Commit(r.ctx, s2, designer, b, name); err != nil {
		t.Fatal(err)
	}
	got, err := s2.ReportTemplate(r.ctx, designer, tpl.ID)
	if err != nil || got.Name != "ชื่ออื่น" || got.Live != 1 || got.Owner != designer.ID {
		t.Fatalf("%+v %v", got, err)
	}
}
