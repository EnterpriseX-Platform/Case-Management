package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// byState is a list with groups of its own.
func byState() store.WorkView {
	v := list("number summary data.org")
	v.Filters, v.SortBy = rule("processKey", "eq", "grant"), "summary"
	v.Summary = &store.ViewSummary{Figure: "data.sum", Groups: []store.ViewPart{
		{Label: store.Text{Th: "ร่าง", En: "Draft"}, Color: "8", Where: rule("stage", "eq", "write")},
		{Label: store.Text{Th: "พิจารณา", En: "In review"}, Color: "1", Where: rule("stage", "in", "check,refused")}}}
	return v
}

func cells(a *app.ListAnswer, i int) string {
	out := ""
	for _, r := range a.Rows {
		out += fmt.Sprint(r.Cells[i], "/", r.Tones[a.Columns[i].Key], " ")
	}
	return strings.TrimSpace(out)
}

// The group of the summary is a column: shown in the reader's language, sorted
// as the groups stand, grouped by, filtered by and written to a file.
func TestListStateColumn(t *testing.T) {
	r := grants(t)
	v := byState()
	a := r.table(dashBoss, app.ListAsk{WorkView: v})
	if got := cells(a, 1); got != "ร่าง/8 พิจารณา/1 พิจารณา/1 พิจารณา/1 อื่นๆ/ อื่นๆ/" {
		t.Fatal(got)
	}
	en := app.WithLang(r.ctx, "en")
	b, err := r.s.CaseTable(en, dashBoss, app.ListAsk{WorkView: v})
	if err != nil || b.Rows[0].Cells[1] != "Draft" || b.Rows[5].Cells[1] != "Other" {
		t.Fatal(err, cells(b, 1))
	}
	v.GroupBy = "summary"
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); len(a.Groups) != 3 || a.Groups[1].Label != "พิจารณา" || a.Groups[1].Count != 3 {
		t.Fatalf("%+v", a.Groups)
	}
	v.GroupBy = ""
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, More: rule("summary", "in", "2")}); a.Total != 3 {
		t.Fatal(a.Total)
	}
	v.Filters = append(v.Filters, store.ViewRule{Field: "summary", Op: "eq", Value: "1"})
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); a.Total != 1 {
		t.Fatal(a.Total)
	}
	// by stage: a cancelled case is cancelled, wherever it stands
	v = byState()
	v.Summary = &store.ViewSummary{By: "stage"}
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); cells(a, 1) != "Writing/8 Checking/1 Checking/1 Refused/ Done/3 ยกเลิกแล้ว/6" {
		t.Fatal(cells(a, 1))
	}
	v.Columns, v.SortBy = store.Cols("stage"), "stage"
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); !strings.Contains(cells(a, 0), "ยกเลิกแล้ว/ ") && !strings.HasSuffix(cells(a, 0), "ยกเลิกแล้ว/") {
		t.Fatal(cells(a, 0))
	}
	// one that asks for itself has no answer and does not run for ever
	v = byState()
	v.Summary.Groups[0].Where = rule("summary", "eq", "1")
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); a.Total != 6 {
		t.Fatal(a.Total)
	}
}

func TestListOwnWords(t *testing.T) {
	r := grants(t)
	v := byState()
	v.Columns[2].Under = []string{"data.sum"}
	v.Labels = map[string]store.Text{"number": {Th: "รหัสคำขอ", En: "Request no."}, "data.sum": {Th: "วงเงิน"}}
	a := r.table(dashBoss, app.ListAsk{WorkView: v})
	if a.Columns[0].Label != "รหัสคำขอ" || a.Parts[0].Label != "วงเงิน" || a.Parts[0].Unit != "million" || !a.OneType {
		t.Fatalf("%+v %+v", a.Columns[0], a.Parts)
	}
	b, _ := r.s.CaseTable(app.WithLang(r.ctx, "en"), dashBoss, app.ListAsk{WorkView: v})
	if b.Columns[0].Label != "Request no." {
		t.Fatal(b.Columns[0].Label)
	}
}

// What the reader may choose from is what the list holds before they choose.
func TestListQuestions(t *testing.T) {
	r := grants(t)
	v := byState()
	v.Asks = []string{"summary", "data.org", "data.times"}
	say := func(a *app.ListAnswer) string {
		out := ""
		for _, q := range a.Asks {
			out += q.Key + ":"
			for _, c := range q.Choices {
				out += " " + c.Value + "=" + c.Label + c.Color
			}
			out += "; "
		}
		return out
	}
	want := "summary: 1=ร่าง8 2=พิจารณา1 other=อื่นๆ; data.org: O1=O1 O2=O2 O3=O3 O4=O4 O5=O5 O6=O6; data.times: 2=2; "
	a := r.table(dashBoss, app.ListAsk{WorkView: v, Band: true})
	if say(a) != want {
		t.Fatal(say(a))
	}
	a = r.table(dashBoss, app.ListAsk{WorkView: v, Band: true, More: rule("summary", "in", "1")})
	if say(a) != want || a.Total != 1 || a.Band.Count != 6 {
		t.Fatal(say(a), a.Total, a.Band)
	}
	if a = r.table(dashBoss, app.ListAsk{WorkView: v}); a.Asks != nil {
		t.Fatal("a block of a page has no menus to choose from")
	}
	v.Summary, v.Asks = &store.ViewSummary{By: "stage"}, []string{"stage"}
	if a = r.table(dashBoss, app.ListAsk{WorkView: v, Band: true}); say(a) != "stage: write=Writing8 check=Checking1 refused=Refused done=Done3; " {
		t.Fatal(say(a))
	}
}

// A stage has an English name for whoever reads the system in English.
func TestStageInEnglish(t *testing.T) {
	r := grants(t)
	vs, _ := r.s.S.ListVersions(r.ctx, "grant")
	vs[0].Model.Stages[0].NameEn = "Drafting"
	vs[0].Model.Stages[0].Name = "จัดทำ"
	if err := r.s.S.PutVersion(r.ctx, vs[0]); err != nil {
		t.Fatal(err)
	}
	v := list("stage")
	v.Filters, v.SortBy = rule("processKey", "eq", "grant"), "stage"
	v.Summary = &store.ViewSummary{By: "stage"}
	w := store.Widget{Type: "chart", Source: "cases", Process: "grant", GroupBy: "stage", Measures: []store.Measure{{Label: "n", Agg: "count"}}}
	for lang, name := range map[string]string{"th": "จัดทำ", "en": "Drafting"} {
		ctx := app.WithLang(r.ctx, lang)
		a, err := r.s.CaseTable(ctx, dashBoss, app.ListAsk{WorkView: v, Band: true})
		if err != nil || a.Rows[0].Cells[0] != name || a.Band.Groups[0].Label.String() != name {
			t.Fatalf("%s: %v %+v %+v", lang, err, a.Rows[0], a.Band.Groups[0])
		}
		subs, _ := r.s.ListFields(ctx, dashBoss)
		if fmt.Sprint(subs) == "" || !strings.Contains(fmt.Sprint(subs), name) {
			t.Fatal(lang, subs)
		}
		res, err := r.s.Query(ctx, dashBoss, w, app.DashFilter{Days: 3650})
		if err != nil || !strings.Contains(fmt.Sprint(res.Rows), name) {
			t.Fatal(lang, err, res)
		}
	}
}

// In a table of cases a cancelled one shows that it is cancelled, not the
// stage it was left at.
func TestCancelledCaseShowsItsState(t *testing.T) {
	r := grants(t)
	for lang, word := range map[string]string{"th": "ยกเลิกแล้ว", "en": "Cancelled"} {
		res, err := r.s.Query(app.WithLang(r.ctx, lang), dashBoss, store.Widget{Type: "cases", Process: "grant", Columns: []string{"stage"},
			Where: rule("status", "eq", "cancelled")}, app.DashFilter{Days: 3650})
		if err != nil || len(res.Rows) != 1 || res.Rows[0][2] != word {
			t.Fatal(lang, err, res)
		}
	}
}

func TestListOwnSettingsAreChecked(t *testing.T) {
	r := grants(t)
	try := func(change func(*store.WorkView)) string {
		v := byState()
		v.Name, v.Kind = "L", app.KindCases
		change(&v)
		_, err := r.s.SaveView(r.ctx, dashBoss, &v)
		return fmt.Sprint(err)
	}
	for want, change := range map[string]func(*store.WorkView){
		"no groups to show":             func(v *store.WorkView) { v.Summary = nil },
		"cannot ask for the group":      func(v *store.WorkView) { v.Summary.Groups[0].Where = rule("summary", "eq", "1") },
		"at most 6 columns":             func(v *store.WorkView) { v.Asks = strings.Fields("stage stage stage stage stage stage stage") },
		"a few values":                  func(v *store.WorkView) { v.Asks = []string{"createdAt"} },
		"there is no field \"nothing\"": func(v *store.WorkView) { v.Labels = map[string]store.Text{"nothing": {Th: "x"}} },
		"a text is too long":            func(v *store.WorkView) { v.Heading.Th = strings.Repeat("x", 201) },
		"the line under the title needs": func(v *store.WorkView) {
			v.Columns, v.SortBy, v.Summary, v.Lead = store.Cols("number"), "", nil, &store.ViewLead{}
		},
	} {
		if got := try(change); !strings.Contains(got, want) {
			t.Errorf("%s: %s", want, got)
		}
	}
	if got := try(func(v *store.WorkView) {
		v.Asks, v.Lead, v.New = []string{"summary", "data.org"}, &store.ViewLead{Figure: store.Text{Th: "รวม"}}, &store.ViewNew{Off: true}
		v.Heading, v.Hint = store.Text{Th: "คำขอ"}, store.Text{Th: "ค้นหา"}
		v.Labels = map[string]store.Text{"summary": {Th: "สถานะ"}}
		v.Act = &store.ViewAct{Label: store.Text{Th: "ตรวจ"}, Main: true}
	}); strings.Contains(got, "L:") {
		t.Fatal(got)
	}
}
