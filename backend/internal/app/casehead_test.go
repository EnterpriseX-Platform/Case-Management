package app_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// headKit is a case type whose page has a head, tabs and a document of its own.
func headKit(t *testing.T, change func(*store.CaseModel)) (*kit, *store.Version) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"checker"}, "boss": {app.RoleSupervisor}})
	k.ok(second(k.s.PutForm(k.ctx, designer, store.Form{Key: "plan", Name: "Plan", Schema: map[string]any{
		"pages": []any{map[string]any{"key": "p1", "title": "About"}, map[string]any{"key": "p2", "title": "Aims"}, map[string]any{"key": "p3", "title": "Never", "skipIf": "true"}},
		"fields": []any{
			map[string]any{"key": "agency", "label": "Agency", "type": "text", "page": "p1", "required": true},
			map[string]any{"key": "starts", "label": "Starts", "type": "date", "page": "p1"},
			map[string]any{"key": "ends", "label": "Ends", "type": "date", "page": "p1"},
			map[string]any{"key": "secret", "label": "Secret", "type": "text", "page": "p1"},
			map[string]any{"key": "aims", "label": "Aims", "type": "table", "page": "p2", "columns": []any{map[string]any{"key": "aim", "label": "Aim", "type": "text"}}},
			map[string]any{"key": "cost", "label": "Cost", "type": "money", "page": "p2"},
			map[string]any{"key": "why", "label": "Why", "type": "textarea", "page": "p2"},
			map[string]any{"key": "late", "label": "Late", "type": "text", "page": "p3", "required": true},
		}}})))
	m := &store.CaseModel{
		Stages: []store.Stage{{Key: "draft", Name: "Draft", Kind: "primary", Steps: []string{"fill"}}, {Key: "check", Name: "Check", Kind: "primary", Steps: []string{"check"}}, {Key: "end", Name: "End", Kind: "resolution"}},
		Data:   []store.DataField{{Key: "secret", Label: "Secret", Type: "text", HiddenFor: []string{"checker"}}},
		Head: &store.CaseHead{
			Tags:    []store.HeadTag{{Field: "agency", Text: th("of {}")}, {Field: "cost"}, {Field: "secret"}},
			Facts:   []string{"number", "data.agency", "data.secret", "stage"},
			Cards:   []store.HeadCard{{Field: "cost", Icon: "money", Tone: "2"}, {From: "starts", To: "ends"}, {Span: []string{"starts", "secret"}, Label: th("Time")}},
			Strip:   []store.HeadGroup{{Label: th("Ask"), Stages: []string{"draft"}}, {Label: th("Check"), Stages: []string{"check"}}, {Label: th("Done"), Stages: []string{"end"}}},
			Actions: true,
		},
		Tabs: []store.CaseTab{{Key: "page"}, {Key: "files", Label: th("Papers")}, {Key: "talk", Roles: []string{"clerk"}}, {Key: "flow", Stages: []string{"check"}}},
	}
	if change != nil {
		change(m)
	}
	flow := strings.NewReplacer(`cm:assignee="${initiator}"`, `cm:assignee="${initiator}" cm:form="plan"`, `cm:role="clerk"`, `cm:role="checker"`).Replace(askFlow)
	v := k.draft("plan", flow, m)
	return k, v
}

func TestHeadOfACase(t *testing.T) {
	k, v := headKit(t, nil)
	publish(t, k.s, k.ctx, v.ID)
	v, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	ann, bob, boss := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"checker"}}, app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	see := func(by app.Actor, id string) (*app.HeadView, []app.TabView, bool) {
		t.Helper()
		c := k.get(id)
		vars, fv := k.s.RedactVars(k.ctx, by, c, c.Instance.Vars, "")
		h, err := k.s.CaseHead(k.ctx, by, c, v, vars, fv)
		k.ok(err)
		tabs, all := k.s.CaseTabs(k.ctx, by, c, v)
		return h, tabs, all
	}
	strip := func(h *app.HeadView) string {
		var out []string
		for _, x := range h.Strip {
			out = append(out, x.State)
		}
		return strings.Join(out, " ")
	}
	names := func(ts []app.TabView) string {
		var out []string
		for _, x := range ts {
			out = append(out, x.Key)
		}
		return strings.Join(out, " ")
	}
	c := k.start(ann, "plan", nil)
	h, tabs, all := see(ann, c.ID)
	if len(h.Tags) != 0 || len(h.Facts) != 4 || h.Facts[0].Value != c.Number || !h.Facts[1].Data || h.Facts[3].Value != "Draft" || strip(h) != "now later later" || !h.Actions {
		t.Fatal(js(h))
	}
	if names(tabs) != "page files talk" || all {
		t.Fatal(js(tabs))
	}
	answers := map[string]any{"agency": "A", "starts": "2026-10-01", "ends": "2027-09-30", "secret": "xyz", "cost": 5.0, "aims": []any{map[string]any{"aim": "one"}, map[string]any{"aim": "two"}}}
	k.ok(k.do(ann, c.ID, "fill", answers))
	if h, tabs, _ = see(ann, c.ID); len(h.Tags) != 3 || len(h.Cards) != 3 || strip(h) != "done now later" || names(tabs) != "page files talk flow" {
		t.Fatal(js(h), js(tabs))
	}
	// what the checker may not see is not even named, nor the tab that is not theirs
	if h, tabs, _ = see(bob, c.ID); len(h.Tags) != 2 || len(h.Facts) != 3 || len(h.Cards) != 2 || strings.Contains(js(h), "secret") || names(tabs) != "page files flow" {
		t.Fatal(js(h), js(tabs))
	}
	if _, _, all = see(boss, c.ID); !all {
		t.Fatal("whoever manages the case cannot open every tab")
	}
	// sent back: it stands at the beginning again and nothing after it is done
	k.ok(second(k.s.SendBack(k.ctx, bob, k.one(c.ID, "check").ID, "fill", "more")))
	if h, _, _ = see(ann, c.ID); strip(h) != "now later later" {
		t.Fatal(js(h))
	}
	k.ok(k.do(ann, c.ID, "fill", answers))
	k.ok(k.do(bob, c.ID, "check", nil))
	if h, _, _ = see(ann, c.ID); strip(h) != "done done done" {
		t.Fatal(js(h))
	}
	gone := k.start(ann, "plan", nil)
	k.ok(second(k.s.Cancel(k.ctx, boss, gone.ID, "no")))
	if h, _, _ = see(ann, gone.ID); strip(h) != "later later later" {
		t.Fatal(js(h))
	}
}

// A stage outside the named steps is never "now" by mistake: what lies before it
// is done, and a case that is over is at no step any more.
func TestStepsOfAHeadForStagesOutside(t *testing.T) {
	g := func(ks ...string) store.HeadGroup { return store.HeadGroup{Label: th(ks[0]), Stages: ks} }
	stages := []store.Stage{{Key: "draft", Kind: "primary"}, {Key: "check", Kind: "primary"}, {Key: "side", Kind: "alternate"}, {Key: "pay", Kind: "primary"}, {Key: "end", Kind: "resolution"}, {Key: "gone", Kind: "alternate"}}
	all := []store.HeadGroup{g("draft"), g("check"), g("pay")}
	for _, x := range []struct {
		why, status string
		strip       []store.HeadGroup
		been        string
		want        string
	}{
		{"past every group", "running", all[:1], "draft check", "done"},
		{"between two groups", "running", []store.HeadGroup{all[0], all[2]}, "draft check", "done later"},
		{"sent back to before the groups", "running", all[1:], "draft check draft", "later later"},
		{"over, the end in no group", "completed", all, "draft check pay end", "done done done"},
		{"refused half way, the end in no group", "completed", all, "draft check end", "done done later"},
		{"over in a group", "completed", all, "draft check pay", "done done done"},
		{"withdrawn beside the way", "completed", all, "draft check gone", "later later later"},
		{"on a side way", "running", all, "draft check side", "done now later"},
		{"cancelled", "cancelled", all, "draft check end", "later later later"},
		{"broken off", "failed", all, "draft check", "done later later"},
	} {
		c := &store.Case{Status: x.status}
		for _, k := range strings.Fields(x.been) {
			c.StageHistory, c.Stage = append(c.StageHistory, store.StageEntry{Stage: k}), k
		}
		if got := strings.Join(app.StripForTest(x.strip, stages, c), " "); got != x.want {
			t.Errorf("%s: %s, not %s", x.why, got, x.want)
		}
	}
}

// fileful is a store that keeps files, as both of them do.
type fileful interface {
	store.Store
	store.FileStore
	store.AuditTrail
}

// countingFiles counts how often one file is asked for.
type countingFiles struct {
	fileful
	one, put int
}

func (f *countingFiles) GetFile(ctx context.Context, id string) (*store.FileMeta, error) {
	f.one++
	return f.fileful.GetFile(ctx, id)
}

func (f *countingFiles) PutFile(ctx context.Context, x *store.FileMeta) error {
	f.put++
	return f.fileful.PutFile(ctx, x)
}

func TestFilesOnTheirTabAreCounted(t *testing.T) {
	k, v := headKit(t, nil)
	publish(t, k.s, k.ctx, v.ID)
	v, _ = k.s.S.GetVersion(k.ctx, v.ID)
	ann, bob := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"checker"}}
	ref := func(id string) any { return map[string]any{"id": id, "name": id, "size": 1.0} }
	fs := &countingFiles{fileful: k.s.S.(fileful)}
	c := k.start(ann, "plan", nil)
	for _, x := range []*store.FileMeta{{ID: "a", CaseID: c.ID}, {ID: "a2", Doc: "a", CaseID: c.ID}, {ID: "gone", CaseID: c.ID, Deleted: true}, {ID: "new"}, {ID: "hid", CaseID: c.ID}, {ID: "other", CaseID: "x"}} {
		x.Name, x.UploadedBy = x.ID, "ann"
		k.ok(fs.PutFile(k.ctx, x))
	}
	full := k.get(c.ID)
	full.Instance.Vars["agency"], full.Instance.Vars["secret"] = []any{ref("a"), ref("new"), ref("other")}, []any{ref("hid")}
	k.ok(k.s.S.PutCase(k.ctx, full))
	k.s.S, fs.one, fs.put = fs, 0, 0
	count := func(by app.Actor) int {
		x := k.get(c.ID) // as the page has it: without what is hidden from the reader
		x.Instance.Vars, _ = k.s.RedactVars(k.ctx, by, x, x.Instance.Vars, "")
		tabs, _ := k.s.CaseTabs(k.ctx, by, x, v)
		return tabs[1].Count
	}
	if n, m := count(ann), count(bob); n != 3 || m != 2 {
		t.Fatal(n, m)
	}
	if fs.one != 4 || fs.put != 0 { // twice, and only those not on the list of the case
		t.Fatal("asked one by one", fs.one, "written", fs.put)
	}
	list, err := k.s.CaseFiles(k.ctx, bob, c.ID, false)
	k.ok(err)
	if n := count(bob); n != 2 || len(list) != 3 { // both versions of one, and the new one
		t.Fatal(n, js(list))
	}
}

func TestChangesToTheHeadAreTold(t *testing.T) {
	k, v := headKit(t, nil)
	publish(t, k.s, k.ctx, v.ID)
	n, _, err := k.s.CreateDraft(k.ctx, designer, "plan", v.BPMN, "", 0)
	k.ok(err)
	said := func() string {
		d, err := k.s.Diff(k.ctx, v.ID, n.ID)
		k.ok(err)
		return js(d.Said)
	}
	was, _ := k.s.S.GetVersion(k.ctx, v.ID)
	m := *was.Model
	k.ok(second(k.s.PutModel(k.ctx, designer, n.ID, &m)))
	if x := said(); strings.Contains(x, "Page of a case") {
		t.Fatal(x)
	}
	h := *m.Head
	h.Facts, m.Head = []string{"number"}, &h
	m.Tabs = []store.CaseTab{{Key: "page"}, {Key: "talk"}}
	k.ok(second(k.s.PutModel(k.ctx, designer, n.ID, &m)))
	if x := said(); !strings.Contains(x, "What stands at the top") || !strings.Contains(x, "Tabs and who has them") {
		t.Fatal(x)
	}
}

func TestHeadIsChecked(t *testing.T) {
	for want, change := range map[string]func(*store.CaseModel){
		"choose a field":         func(m *store.CaseModel) { m.Head.Tags = []store.HeadTag{{}} },
		"without a field":        func(m *store.CaseModel) { m.Head.Facts = []string{""} },
		"one field, or two days": func(m *store.CaseModel) { m.Head.Cards = []store.HeadCard{{Field: "a", From: "b", To: "c"}} },
		"or two days":            func(m *store.CaseModel) { m.Head.Cards = []store.HeadCard{{From: "b"}} },
		"unknown colour":         func(m *store.CaseModel) { m.Head.Cards = []store.HeadCard{{Field: "a", Tone: "red"}} },
		"unknown stage": func(m *store.CaseModel) {
			m.Head.Strip = []store.HeadGroup{{Label: th("x"), Stages: []string{"none"}}}
		},
		"needs a name":              func(m *store.CaseModel) { m.Head.Strip = []store.HeadGroup{{Stages: []string{"draft"}}} },
		"stands in two steps":       func(m *store.CaseModel) { m.Head.Strip = append(m.Head.Strip, m.Head.Strip[0]) },
		"choose the report":         func(m *store.CaseModel) { m.Head.Print = &store.HeadPrint{} },
		"has no tab":                func(m *store.CaseModel) { m.Tabs = []store.CaseTab{{Key: "money"}} },
		"there twice":               func(m *store.CaseModel) { m.Tabs = []store.CaseTab{{Key: "page"}, {Key: "page"}} },
		`"page": unknown stage "x"`: func(m *store.CaseModel) { m.Tabs = []store.CaseTab{{Key: "page", Stages: []string{"x"}}} },
	} {
		k, v := headKit(t, nil)
		x, err := k.s.S.GetVersion(k.ctx, v.ID)
		k.ok(err)
		m := *x.Model
		h := *m.Head
		m.Head = &h
		change(&m)
		if _, err := k.s.PutModel(k.ctx, designer, v.ID, &m); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	// a field nobody asks may stand in a draft, and stops it from being published
	k, v := headKit(t, func(m *store.CaseModel) { m.Head.Facts = []string{"data.nowhere"} })
	ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	if !strings.Contains(js(ps), "nowhere") {
		t.Fatal(js(ps))
	}
}

func TestPartsOfAForm(t *testing.T) {
	k, v := headKit(t, nil)
	publish(t, k.s, k.ctx, v.ID)
	ann, bob := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"checker"}}
	c := k.start(ann, "plan", nil)
	x, err := k.s.CaseParts(k.ctx, ann, c.ID, "fill")
	k.ok(err)
	if len(x.Parts) != 2 || x.Parts[0].Done || strings.Join(x.Parts[0].Missing, "") != "Agency" || !x.Parts[1].Done {
		t.Fatal(js(x))
	}
	// what is written and not sent counts for who writes it, and for nobody else
	k.ok(second(k.s.SaveDraft(k.ctx, ann, k.one(c.ID, "fill").ID, map[string]any{"agency": "B", "aims": []any{map[string]any{"aim": "one"}}, "stranger": 1.0})))
	if x, err = k.s.CaseParts(k.ctx, ann, c.ID, "fill"); err != nil || !x.Parts[0].Done || len(x.Parts[1].Counts) != 1 || x.Draft["agency"] != "B" || len(x.Draft) != 2 {
		t.Fatal(js(x), err)
	}
	if x, err = k.s.CaseParts(k.ctx, app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}, c.ID, "fill"); err != nil || x.Parts[0].Done || x.Draft != nil {
		t.Fatal("a draft of somebody else is told of", js(x), err)
	}
	k.ok(k.do(ann, c.ID, "fill", map[string]any{"agency": "A", "secret": "xyz", "cost": 5.0, "aims": []any{map[string]any{"aim": "one"}, map[string]any{"aim": "two"}}}))
	if x, err = k.s.CaseParts(k.ctx, ann, c.ID, ""); err != nil || !x.Parts[0].Done || strings.Join(x.Parts[0].First, " ") != "agency secret" || len(x.Parts[1].Counts) != 1 || x.Parts[1].Counts[0].Count != 2 || len(x.Parts[1].First) != 0 {
		t.Fatal(js(x), err)
	}
	if x, err = k.s.CaseParts(k.ctx, bob, c.ID, "fill"); err != nil || strings.Contains(js(x), "ecret") {
		t.Fatal("a hidden question is told of", js(x), err)
	}
	if x, err = k.s.CaseParts(k.ctx, ann, c.ID, "check"); err != nil || len(x.Parts) != 0 {
		t.Fatal(js(x), err)
	}
}

func TestDocumentOfACase(t *testing.T) {
	k, v := headKit(t, func(m *store.CaseModel) { m.Head.Print = &store.HeadPrint{Report: "one-case", Label: th("Summary")} })
	publish(t, k.s, k.ctx, v.ID)
	v, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	ann, bob := app.Actor{ID: "ann", Name: "Ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"checker"}}
	c, other := k.start(ann, "plan", nil), k.start(ann, "plan", nil)
	k.ok(k.do(ann, c.ID, "fill", map[string]any{"agency": "Office A", "secret": "xyz", "starts": "2026-10-01", "cost": 5.0, "aims": []any{map[string]any{"aim": "first aim"}}}))
	head := func(by app.Actor) *app.HeadView {
		x := k.get(c.ID)
		vars, fv := k.s.RedactVars(k.ctx, by, x, x.Instance.Vars, "")
		h, err := k.s.CaseHead(k.ctx, by, x, v, vars, fv)
		k.ok(err)
		return h
	}
	if head(ann).Print != nil {
		t.Fatal("a document that is not there is offered")
	}
	if _, err := k.s.CaseReport(k.ctx, ann, c.ID); err == nil {
		t.Fatal("made of nothing")
	}
	r := &store.ReportTemplate{ID: "one-case", Name: "Summary of a plan", Kind: "document", Lang: "en", Blocks: []store.ReportBlock{
		{Type: "heading", Text: "{{case.title}}"},
		{Type: "text", Text: "{{case.number}} {{data.agency}} [{{data.secret}}] {{data.starts}}"},
		{Type: "text", Text: "{{data.aims}}"},
		{Type: "data", Data: &store.Widget{Type: "cases", Title: "Cases", Process: "plan"}},
	}}
	k.ok(k.s.ImportReport(k.ctx, designer, r))
	if h := head(ann); h.Print == nil || h.Print.Label.Th != "Summary" {
		t.Fatal(js(h))
	}
	d := app.CaseReportForTest(k.s, k.ctx, ann, c.ID, r)
	said := js(d)
	for _, w := range []string{"Office A", "xyz", "1 October 2026", "first aim", c.Number} {
		if !strings.Contains(said, w) {
			t.Errorf("%s is missing: %s", w, said)
		}
	}
	if d.Blocks[2].Type != "table" || strings.Contains(js(d.Blocks), other.Number) {
		t.Error("not about this case alone", said)
	}
	if said = js(app.CaseReportForTest(k.s, k.ctx, bob, c.ID, r)); strings.Contains(said, "xyz") || !strings.Contains(said, "Office A") {
		t.Error("the document tells what is hidden", said)
	}
	f, err := k.s.CaseReport(k.ctx, ann, c.ID)
	k.ok(err)
	if !bytes.HasPrefix(f.Data, []byte("%PDF")) || !strings.Contains(f.Name, "Summary of a plan") {
		t.Fatal(f.Name)
	}
	// a place nobody could fill is refused when it is published
	k.ok(second(k.s.SaveReportDraft(k.ctx, designer, "", app.ReportDraft{Content: store.ReportTemplate{Name: "Bad", Blocks: []store.ReportBlock{{Type: "text", Text: "{{case.colour}}"}}}})))
	ts, _ := k.s.S.ListReportTemplates(k.ctx)
	for _, x := range ts {
		if x.Name == "Bad" {
			if _, err := k.s.PublishReport(k.ctx, designer, x.ID, x.Rev, ""); err == nil || !strings.Contains(err.Error(), "case.colour") {
				t.Fatal(err)
			}
		}
	}
}

func TestTabOfTheScores(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "a": {"board"}, "b": {"board"}})
	l := &app.Lifecycle{Stages: []store.LCStage{{Key: "in", Name: "In", Kind: "primary", Steps: []store.LCStep{{Key: "ask", Name: "Ask", Kind: "task", Role: "clerk"},
		{Key: "rate", Name: "Rate", Kind: "approval", Group: &engine.Panel{Kind: "score", Role: "board", ScoreRules: engine.ScoreRules{Scale: 5, Pass: 50, Criteria: []engine.Criterion{{Key: "need", Name: "Need", Weight: 100}}}}}, {Key: "do", Name: "Do", Kind: "task", Role: "board"}}}}}
	k.ok(second(k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "rate", Name: "Rate"})))
	xml, m, binds, err := app.GenerateBPMN("rate", "Rate", l)
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, designer, "rate", xml, "", 0)
	k.ok(err)
	m.Tabs = []store.CaseTab{{Key: "scores"}, {Key: "page"}}
	k.ok(second(k.s.PutModel(k.ctx, designer, v.ID, m)))
	k.ok(k.s.PutBindings(k.ctx, designer, v.ID, binds))
	publish(t, k.s, k.ctx, v.ID)
	v, _ = k.s.S.GetVersion(k.ctx, v.ID)
	ann, a, b := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "a", Roles: []string{"board"}}, app.Actor{ID: "b", Roles: []string{"board"}}
	c := k.start(ann, "rate", nil)
	tabs := func(by app.Actor) string {
		x, _ := k.s.CaseTabs(k.ctx, by, k.get(c.ID), v)
		return js(x)
	}
	if x := tabs(a); strings.Contains(x, `"of"`) {
		t.Fatal(x)
	}
	k.must(ann, c.ID, "ask", nil)
	give := func(by app.Actor) {
		for _, w := range k.work(c.ID, "rate") {
			if w.Assignee == by.ID {
				k.ok(second(k.s.Complete(k.ctx, by, w.ID, map[string]any{engine.ScoresKey: map[string]any{"need": 5.0}})))
			}
		}
	}
	give(a)
	if x := tabs(b); !strings.Contains(x, `"count":1,"of":2`) {
		t.Fatal(x)
	}
	if x := tabs(ann); strings.Contains(x, "scores") {
		t.Fatal("who applied learns of the points", x)
	}
	give(b)
	if x := tabs(b); !strings.Contains(x, `"count":2,"of":2`) {
		t.Fatal(x)
	}
}

func TestBlocksOfACaseAreChecked(t *testing.T) {
	k := newKit(t, nil)
	put := func(b map[string]any) error {
		return second(k.s.PutScreen(k.ctx, designer, store.Screen{Key: "one", Name: "One", Kind: "case", Layout: map[string]any{"rows": []any{map[string]any{"cols": []any{b}}}}}))
	}
	field := []any{"a", map[string]any{"key": "b", "under": []any{"c"}}}
	for i, b := range []map[string]any{
		{"widget": "fields", "look": "lines", "fields": field}, {"widget": "fields"}, {"widget": "similar", "look": "table"}, {"widget": "parts", "step": "fill"}, {"widget": "attachments", "fields": []any{"a"}}, {"widget": "history", "count": 4.0},
		{"widget": "amount", "field": "a", "unit": "THB", "parts": []any{"b", map[string]any{"field": "c", "table": "t", "column": "k", "is": "one"}}, "top": map[string]any{"table": "t", "label": "l", "figure": "f", "count": 5.0}},
		{"widget": "series", "table": "t", "series": []any{map[string]any{"label": "x", "tone": "1"}}, "groups": []any{map[string]any{"label": "Q1", "of": []any{"q1"}}}},
	} {
		if err := put(b); err != nil {
			t.Error(i, err)
		}
	}
	for i, b := range []map[string]any{
		{"widget": "fields", "look": "round"}, {"widget": "fields", "fields": "a"}, {"widget": "fields", "fields": []any{map[string]any{"under": []any{"c"}}}}, {"widget": "parts", "step": 3.0}, {"widget": "attachments", "fields": []any{1.0}},
		{"widget": "history", "count": 0.0}, {"widget": "history", "count": 1.5}, {"widget": "amount", "field": 1.0}, {"widget": "amount", "top": map[string]any{"table": "t"}}, {"widget": "amount", "parts": []any{map[string]any{"table": "t"}}}, {"widget": "amount", "parts": []any{map[string]any{"field": "a", "table": "t", "is": 1.0}}}, {"widget": "similar", "look": "cards"},
		{"widget": "series", "series": []any{map[string]any{"tone": "red"}}}, {"widget": "series", "series": []any{map[string]any{"label": "x"}}, "groups": []any{map[string]any{"of": []any{"a", "b"}}}},
	} {
		if err := put(b); err == nil {
			t.Error("taken: ", i, b)
		}
	}
}
