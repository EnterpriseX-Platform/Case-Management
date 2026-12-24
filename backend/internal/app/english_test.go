package app_test

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The data of a case and the figures of a dashboard have their English words
// where the office gave them some, and keep the one word they have elsewhere.
func TestWordsInEnglish(t *testing.T) {
	r := dashSetup(t)
	v, err := r.s.S.GetVersion(r.ctx, "bud-1")
	if err != nil {
		t.Fatal(err)
	}
	v.Model.Data = append(v.Model.Data, store.DataField{Key: "asked", Label: "วงเงิน", LabelEn: "Budget", Type: "money", Unit: "ล้านบาท", UnitEn: "million baht"})
	if err := r.s.S.PutVersion(r.ctx, v); err != nil {
		t.Fatal(err)
	}
	r.add("bud", "2026-12-01", "", map[string]any{"asked": 12.5})
	d := &store.Dashboard{Name: "รายปี", NameEn: "By year", Owner: "boss", Days: 30, Widgets: []store.Widget{{ID: "f", Type: "figures", Title: "ยอด", TitleEn: "Totals", Measures: []store.Measure{
		{ID: "a", Label: "ขอ", LabelEn: "Asked for", Agg: "sum", Field: "data.asked", Format: &store.NumberFormat{Unit: "ล้านบาท", UnitEn: "million baht"}},
		{ID: "b", Label: "เรื่อง", Agg: "count"}}}}}
	for lang, want := range map[string]struct{ label, unit, text string }{
		"th": {"วงเงิน", "ล้านบาท", "ขอ | 12.50 ล้านบาท"}, "en": {"Budget", "million baht", "Asked for | 12.50 million baht"},
	} {
		ctx := app.WithLang(r.ctx, lang)
		a, err := r.s.CaseTable(ctx, dashBoss, app.ListAsk{WorkView: store.WorkView{Columns: store.Cols("title", "data.asked"), Filters: []store.ViewRule{{Field: "caseType", Op: "eq", Value: "bud"}}}})
		if err != nil {
			t.Fatal(err)
		}
		if c := a.Columns[1]; c.Label != want.label || c.Unit != want.unit {
			t.Errorf("%s: the column of a list is %q in %q", lang, c.Label, c.Unit)
		}
		fs, err := r.s.WorkFields(ctx)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range fs {
			found = found || f.Key == "asked" && f.Label == want.label
		}
		if !found {
			t.Errorf("%s: the columns of the work list: %+v", lang, fs)
		}
		text, err := r.s.ReportText(ctx, d)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text, want.text) || !strings.Contains(text, "เรื่อง | 1") {
			t.Errorf("%s: no %q in\n%s", lang, want.text, text)
		}
	}
	if d.Name != "รายปี" || d.Widgets[0].Measures[0].Label != "ขอ" || d.Widgets[0].Measures[0].Format.Unit != "ล้านบาท" {
		t.Errorf("reading it in English changed it: %+v", d)
	}
}
