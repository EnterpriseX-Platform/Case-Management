package app_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A table report has every kind of answer in words, in the language of the
// report or of whoever asks; what a person may choose as a column is the same.
func TestTableReportInWords(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	ann := app.Actor{ID: "ann", Roles: []string{"clerk"}}
	k.ok(k.s.S.PutUser(k.ctx, &store.UserProfile{ID: "bo", Name: "Bo Sample", Active: true}))
	k.form("ask", `[{"key":"kinds","label":"Kinds","type":"multiselect","options":[{"value":"a","label":"Alpha"},{"value":"b","label":"Beta"}]},
		{"key":"who","label":"Person","type":"user"},{"key":"ok","label":"Fine","type":"checkbox"},
		{"key":"lines","label":"Lines","type":"table","columns":[{"key":"by","label":"By","type":"user"},{"key":"kind","label":"Kind","type":"select","options":[{"value":"x","label":"Extra"}]},{"key":"n","label":"Number","type":"number"}]}]`)
	k.publish("buy", flow(`<userTask id="a" cm:role="clerk" cm:form="ask"/>`), nil)
	c := k.start(ann, "buy", nil)
	k.ok(k.do(ann, c.ID, "a", map[string]any{"kinds": []any{"a", "b"}, "who": "bo", "ok": true, "lines": []any{
		map[string]any{"by": "bo", "kind": "x", "n": 3.0}, map[string]any{"by": "gone", "n": 4.0}}}))

	cols, err := k.s.ExportColumns(k.ctx)
	k.ok(err)
	keys := []string{"number", "status", "createdBy", "data.kinds", "data.who", "data.ok", "data.lines"}
	for _, x := range keys {
		if !slices.ContainsFunc(cols, func(c app.ExportColumn) bool { return c.Key == x }) {
			t.Errorf("%s cannot be chosen", x)
		}
	}
	read := func(lang string) string {
		run, err := k.s.ReportForFiles(k.ctx, exportAdmin, &store.ReportTemplate{Name: "R", Process: "buy", Lang: lang, Columns: keys, GroupBy: "createdBy"}, "", "", "xlsx")
		k.ok(err)
		files, err := run.Files([]string{"xlsx", "pdf"}, k.s.Now())
		k.ok(err)
		x, err := excelize.OpenReader(bytes.NewReader(files[0].Data))
		k.ok(err)
		all := ""
		for _, s := range x.GetSheetList() {
			rows, _ := x.GetRows(s)
			for _, r := range rows {
				all += strings.Join(r, " | ") + "\n"
			}
		}
		return all
	}
	for lang, words := range map[string][]string{
		"":   {"เลขที่เรื่อง", "ผู้เปิดเรื่อง", "Kinds", "Person", "Lines", "Alpha, Beta", "Bo Sample", "ใช่", "Bo Sample, Extra, 3; gone, 4", "เสร็จสิ้น", "รวม"},
		"en": {"Case number", "Created by", "Alpha, Beta", "Bo Sample, Extra, 3; gone, 4", "Total"},
	} {
		all := read(lang)
		for _, w := range words {
			if !strings.Contains(all, w) {
				t.Errorf("%q: no %q in\n%s", lang, w, all)
			}
		}
		if strings.Contains(all, "map[") || lang == "" && strings.Contains(all, "Case") {
			t.Errorf("%q: %s", lang, all)
		}
	}
}

// People have their names on a dashboard; two of one name stay two.
func TestDashboardNamesPeople(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"clerk"}, "cid": {"clerk"}})
	for id, name := range map[string]string{"ann": "Ann Sample", "bob": "Same Name", "cid": "Same Name"} {
		k.ok(k.s.S.PutUser(k.ctx, &store.UserProfile{ID: id, Name: name, Roles: []string{"clerk"}, Active: true}))
	}
	k.publish("buy", flow(`<userTask id="a" cm:role="clerk"/>`), nil)
	for _, id := range []string{"ann", "bob", "cid", "cid"} {
		k.start(app.Actor{ID: id, Roles: []string{"clerk"}}, "buy", nil)
	}
	w := store.Widget{ID: "w", Type: "chart", Chart: "bars", Source: "cases", GroupBy: "createdBy", Measures: []store.Measure{{Label: "Cases", Agg: "count"}}}
	r, err := k.s.Query(k.ctx, exportAdmin, w, app.DashFilter{Days: 30})
	k.ok(err)
	got := js(r.Rows)
	for _, want := range []string{`["Ann Sample",1]`, `["Same Name (bob)",1]`, `["Same Name (cid)",2]`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
}

// What a module leaves in square brackets is told before it goes out.
func TestUnfilledTextsAreTold(t *testing.T) {
	r := twoApps(t)
	a, err := r.s.CreateApp(r.ctx, designer, "gamma", store.Text{Th: "แกมมา"})
	if err != nil {
		t.Fatal(err)
	}
	told := func(body string) bool {
		c := content("แกมมา", r.v1, "a-staff", "")
		c.Notice = &store.AppNotice{Title: store.Text{Th: "ประกาศ"}, Body: store.Text{Th: body}}
		a, err = r.s.SaveApp(r.ctx, designer, "gamma", app.AppEdit{Rev: a.Rev, Draft: c})
		if err != nil {
			t.Fatal(err)
		}
		d, err := r.s.AppDetail(r.ctx, designer, "gamma")
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(d.Checks, func(c store.AppCheck) bool { return c.Code == "unfilled-notice" && c.Level == "warning" })
	}
	if !told("[ชื่อหน่วยงาน] เก็บข้อมูลของท่าน") {
		t.Error("nobody is told of a text to fill in")
	}
	if told("อ่านเพิ่มที่ [เว็บไซต์](https://example.test) - [x] ตกลง") {
		t.Error("a link is taken for a text to fill in")
	}
}
