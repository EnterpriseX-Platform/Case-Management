package starters_test

// The modules pdpa, iam and sign, used as an organisation uses them: imported,
// published with their app, and every case type walked to its end by people who
// hold nothing but the roles of the module. CM_TEST_DATABASE_URL runs the same
// on Postgres.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

type data = map[string]any

const walkPassword = "First-pass-1"

var (
	walkMaker   = app.Actor{ID: "maker1", Roles: []string{app.RoleDesigner, app.RoleAdmin}}
	walkChecker = app.Actor{ID: "checker1", Roles: []string{app.RoleApprover}}
)

type walk struct {
	t   *testing.T
	s   *app.Service
	ctx context.Context
	key string // the module and its app
	now time.Time
}

func walkStore(t *testing.T) store.Store {
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		return store.NewMemory()
	}
	pg, err := store.NewPostgres(t.Context(), url, "t-"+id.New())
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.Migrate(t.Context(), migrations.All()...); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	return pg
}

// begin imports a module, publishes it and lets everyone open its app.
func begin(t *testing.T, key string) *walk {
	t.Helper()
	k := &walk{t: t, s: app.New(walkStore(t), nil, []byte("x")), ctx: context.Background(), key: key, now: time.Now()}
	k.s.Now = func() time.Time { return k.now }
	k.s.E.Now = k.s.Now
	b, err := starters.New(os.DirFS(".")).Bundle(key) // the folder itself, as build1.py wrote it just now
	k.ok(err)
	_, err = importer.Commit(k.ctx, k.s, walkMaker, b, key)
	k.ok(err)
	for _, p := range b.Processes {
		for _, f := range p.Model.Data { // a mistake in one only leaves the field empty
			if _, err := engine.EvalAny(f.Calc, data{}); f.Calc != "" && err != nil && strings.Contains(err.Error(), "unexpected") {
				t.Errorf("%s: %s: %v", p.Key, f.Key, err)
			}
		}
		vs, err := k.s.S.ListVersions(k.ctx, p.Key)
		k.ok(err)
		ps, err := k.s.VersionProblems(k.ctx, walkMaker, vs[0].ID)
		k.ok(err)
		for _, x := range ps {
			t.Errorf("%s: %s %s at %s %v", p.Key, x.Level, x.Code, x.Node, x.Args)
		}
	}
	a, err := k.s.S.GetApp(k.ctx, key)
	k.ok(err)
	draft := a.Draft
	draft.Roles = b.App.Content.Roles // a new organisation gets them made; see moduleRoles
	_, err = k.s.SaveApp(k.ctx, walkMaker, key, app.AppEdit{Rev: a.Rev, Draft: &draft, Access: &store.AppAccess{Everyone: true}})
	k.ok(err)
	r, err := k.s.RequestRelease(k.ctx, walkMaker, key, "")
	if err != nil {
		d, _ := k.s.AppDetail(k.ctx, walkMaker, key)
		t.Fatalf("%v: %+v", err, d.Checks)
	}
	for _, c := range r.Checks {
		if c.Code != "part-unpublished" { // they go with the release
			t.Logf("%s: %s %s %v", key, c.Level, c.Code, c.Args)
		}
	}
	_, err = k.s.DecideRelease(k.ctx, walkChecker, key, r.No, true, "")
	k.ok(err)
	return k
}

func (k *walk) ok(err error) {
	k.t.Helper()
	if err != nil {
		k.t.Fatal(err)
	}
}

// as is a person with roles of the organisation, and a password to sign with.
func (k *walk) as(id string, roles ...string) app.Actor {
	k.t.Helper()
	k.ok(k.s.S.PutUser(k.ctx, &store.UserProfile{ID: id, Name: id, Email: id + "@example.test", Roles: roles, Active: true}))
	k.ok(k.s.SetUserPassword(k.ctx, walkMaker, id, walkPassword, false))
	return k.s.ExpandActor(k.ctx, app.Actor{ID: id, Roles: roles})
}

func (k *walk) in(by app.Actor) context.Context {
	k.t.Helper()
	ctx, err := k.s.EnterApp(k.ctx, by, k.key, false)
	k.ok(err)
	return ctx
}

func (k *walk) start(by app.Actor, process string) string {
	k.t.Helper()
	c, err := k.s.StartCase(k.in(by), by, app.StartInput{ProcessKey: process})
	k.ok(err)
	return c.ID
}

// try does a step as a person would: only what is in their work list.
func (k *walk) try(by app.Actor, caseID, node string, d data) error {
	k.t.Helper()
	ctx := k.in(by)
	ws, err := k.s.Inbox(ctx, by, false)
	k.ok(err)
	i := slices.IndexFunc(ws, func(w *store.Work) bool { return w.CaseID == caseID && w.Node == node })
	if i < 0 {
		return fmt.Errorf("%s has no work at %s", by.ID, node)
	}
	_, err = k.s.Complete(ctx, by, ws[i].ID, d)
	var need *app.ConfirmNeeded
	if errors.As(err, &need) {
		tk, cerr := k.s.Confirm(ctx, by, ws[i].ID, walkPassword, "", app.ClientInfo{})
		k.ok(cerr)
		_, err = k.s.Complete(app.WithConfirm(ctx, tk), by, ws[i].ID, d)
	}
	if err == nil {
		k.jobs()
	}
	return err
}

func (k *walk) do(by app.Actor, caseID, node string, d data) {
	k.t.Helper()
	if err := k.try(by, caseID, node, d); err != nil {
		k.t.Fatalf("%s: %v", node, err)
	}
}

// no: the answer is refused, and for this reason.
func (k *walk) no(by app.Actor, caseID, node string, d data, why string) {
	k.t.Helper()
	if err := k.try(by, caseID, node, d); err == nil || !strings.Contains(err.Error(), why) {
		k.t.Fatalf("%s: %v, not %q", node, err, why)
	}
}

func (k *walk) back(by app.Actor, caseID, node, to, why string) {
	k.t.Helper()
	ctx := k.in(by)
	ws, _ := k.s.Inbox(ctx, by, false)
	for _, w := range ws {
		if w.CaseID == caseID && w.Node == node {
			_, err := k.s.SendBack(ctx, by, w.ID, to, why)
			k.ok(err)
			return
		}
	}
	k.t.Fatalf("%s has no work at %s", by.ID, node)
}

func (k *walk) act(by app.Actor, caseID, action string, d data) error {
	_, err := k.s.RunAction(k.in(by), by, caseID, action, d)
	if err == nil {
		k.jobs()
	}
	return err
}

func (k *walk) jobs() {
	k.t.Helper()
	for i := 0; i < 20; i++ {
		n, err := k.s.RunJobs(k.ctx, "test", 50)
		k.ok(err)
		if n == 0 {
			return
		}
	}
}

func (k *walk) at(caseID string) *store.Case {
	k.t.Helper()
	c, err := k.s.S.GetCase(k.ctx, caseID)
	k.ok(err)
	if open, _ := k.s.S.ListIncidents(k.ctx, store.IncidentOpen, caseID); len(open) > 0 {
		k.t.Fatalf("stopped: %+v", open[0])
	}
	return c
}

func (k *walk) stage(caseID, want string, closed bool) {
	k.t.Helper()
	if c := k.at(caseID); c.Stage != want || (c.Status != "running") != closed {
		k.t.Fatalf("the case is at %q (%s), not %q", c.Stage, c.Status, want)
	}
}

// later moves the clock and lets the timers run.
func (k *walk) later(days int) {
	k.t.Helper()
	k.now = k.now.AddDate(0, 0, days)
	_, err := k.s.RunTimers(k.ctx)
	k.ok(err)
	k.jobs()
}

func (k *walk) day(n int) string { return k.now.AddDate(0, 0, n).Format(time.DateOnly) }

// file is a file of the case, as the form sends it.
func (k *walk) file(by app.Actor, caseID, field, name string) []any {
	k.t.Helper()
	m, err := k.s.UploadFor(k.in(by), by, caseID, field, name, []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF "+name))
	k.ok(err)
	return []any{data{"id": m.ID, "name": m.Name, "size": float64(m.Size)}}
}

// panel asks a panel of the module's dashboard and gives its groups: "a" or
// "a/b" -> number. Panels of cases give the number of rows under "".
func (k *walk) panel(by app.Actor, dash, panel string) map[string]int {
	k.t.Helper()
	ctx := k.in(by)
	d, err := k.s.Dashboard(ctx, by, dash)
	k.ok(err)
	i := slices.IndexFunc(d.Widgets, func(w store.Widget) bool { return w.ID == panel })
	if i < 0 {
		k.t.Fatalf("no panel %s", panel)
	}
	q, err := k.s.Query(ctx, by, d.Widgets[i], app.DashFilter{Days: d.Days})
	if err != nil {
		k.t.Fatalf("%s: %v", panel, err)
	}
	if d.Widgets[i].Type == "cases" {
		return map[string]int{"": len(q.Rows)}
	}
	out := map[string]int{}
	for _, r := range q.Rows {
		if d.Widgets[i].SplitBy == "" {
			out[fmt.Sprint(r[0])] += toInt(r[len(r)-1])
			continue
		}
		for j := 1; j < len(r); j++ {
			if n := toInt(r[j]); n > 0 {
				out[fmt.Sprint(r[0])+"/"+q.Columns[j]] += n
			}
		}
	}
	return out
}

// sheet runs a table report into files and looks for words in the Excel one,
// where nothing may stand the way the program keeps it.
func (k *walk) sheet(by app.Actor, name string, words ...string) {
	k.t.Helper()
	ctx := k.in(by)
	tpl, err := k.s.ReportTemplate(ctx, by, name)
	k.ok(err)
	run, err := k.s.ReportForFiles(ctx, by, tpl, "", "", "xlsx")
	k.ok(err)
	files, err := run.Files([]string{"xlsx", "pdf"}, k.now)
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
	for _, w := range words {
		if !strings.Contains(all, w) {
			k.t.Errorf("%s does not say %q:\n%s", name, w, all)
		}
	}
	for _, w := range []string{"map[", "Case number", "Total", "Summary"} {
		if strings.Contains(all, w) {
			k.t.Errorf("%s says %q:\n%s", name, w, all)
		}
	}
}

func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func (k *walk) says(by app.Actor, dash, panel string, want map[string]int) {
	k.t.Helper()
	if got := k.panel(by, dash, panel); fmt.Sprint(got) != fmt.Sprint(want) {
		k.t.Errorf("%s: %v, not %v", panel, got, want)
	}
}

func with(d data, kv ...any) data {
	out := data{}
	for k, v := range d {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

var firstModules = []string{"pdpa", "iam", "sign"}

// The flows are what the stage editor makes of the stages beside them, every
// name begins with the module, and the module says what it is not.
func TestFirstModulesAreMadeOfStages(t *testing.T) {
	for _, key := range firstModules {
		b, err := starters.Default.Bundle(key)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range b.Processes {
			xml, m, _, err := app.GenerateBPMN(p.Key, p.Name, p.Model.Lifecycle)
			if err != nil {
				t.Fatal(err)
			}
			if xml != p.BPMN || !reflect.DeepEqual(m.Stages, p.Model.Stages) {
				t.Errorf("%s: the flow is not what its stages say; run build1.py again", p.Key)
			}
		}
		names := []string{}
		for _, p := range b.Processes {
			names = append(names, p.Key)
		}
		for _, f := range b.Forms {
			names = append(names, f.Key)
		}
		for _, x := range b.Screens {
			names = append(names, x.Key)
		}
		for _, x := range b.Dashboards {
			names = append(names, x.ID)
		}
		for _, x := range b.Reports {
			names = append(names, x.ID)
		}
		for _, n := range names {
			if !strings.HasPrefix(n, key+"-") {
				t.Errorf("%s: %s does not begin with the module", key, n)
			}
		}
		i := slices.IndexFunc(starters.Default.List(), func(x starters.Info) bool { return x.Key == key })
		if i < 0 {
			t.Fatalf("%s is not offered", key)
		}
		if x := starters.Default.List()[i]; x.Problem != "" || x.About.En == "" || x.BuiltIn.En == "" || x.Notes.En == "" {
			t.Errorf("%s: %+v", key, x)
		}
	}
}

// What a module brought is the organisation's own: every part opens on the
// builder's screens and can be saved, and a stage more changes the flow
// without losing who gets the steps.
func TestFirstModulesCanBeChanged(t *testing.T) {
	for _, key := range firstModules {
		k := begin(t, key)
		b, err := starters.Default.Bundle(key)
		k.ok(err)
		for _, f := range b.Forms {
			f.Schema["fields"] = append(f.Schema["fields"].([]any), data{"key": "ownQuestion", "label": "คำถามของหน่วยงาน", "type": "text"})
			_, err := k.s.PutForm(k.ctx, walkMaker, f)
			k.ok(err)
		}
		scs, err := k.s.S.ListScreens(k.ctx)
		k.ok(err)
		for _, x := range scs {
			_, err := k.s.SaveScreen(k.ctx, walkMaker, *x)
			k.ok(err)
		}
		ds, _ := k.s.S.ListDashboards(k.ctx)
		rs, _ := k.s.S.ListReportTemplates(k.ctx)
		if len(ds) != 1 || len(rs) != 1 {
			t.Fatalf("%s: %d dashboards, %d reports", key, len(ds), len(rs))
		}
		_, err = k.s.SaveDashboard(k.ctx, walkMaker, ds[0])
		k.ok(err)
		_, err = k.s.RunReportTemplate(k.ctx, walkMaker, rs[0], "", "")
		k.ok(err)
		_, err = k.s.SaveReportTemplate(k.ctx, walkMaker, rs[0])
		k.ok(err)
		for _, p := range b.Processes {
			vs, _ := k.s.S.ListVersions(k.ctx, p.Key)
			v, err := k.s.Clone(k.ctx, walkMaker, vs[0].ID, 0)
			k.ok(err)
			l := *p.Model.Lifecycle
			l.Stages = slices.Clone(l.Stages)
			l.Stages[0].Steps = append(slices.Clone(l.Stages[0].Steps), store.LCStep{Key: "own-step", Name: "ขั้นของหน่วยงาน", Kind: "task", Doer: "requester"})
			_, _, err = k.s.SaveLifecycle(k.ctx, walkMaker, v.ID, &l)
			k.ok(err)
			ps, err := k.s.VersionProblems(k.ctx, walkMaker, v.ID)
			k.ok(err)
			for _, x := range ps {
				if x.Level == "error" {
					t.Errorf("%s: %+v", p.Key, x)
				}
			}
			got, err := k.s.S.GetBindings(k.ctx, v.ID)
			k.ok(err)
			if v, _ = k.s.S.GetVersion(k.ctx, v.ID); !strings.Contains(v.BPMN, `id="own_step"`) {
				t.Errorf("%s: the new step is not in the flow", p.Key)
			}
			for _, was := range p.Bindings {
				i := slices.IndexFunc(got, func(x store.Binding) bool { return x.NodeID == was.NodeID })
				if i < 0 || !reflect.DeepEqual(got[i].Route, was.Route) || !reflect.DeepEqual(got[i].Escalate, was.Escalate) || got[i].Confirm != was.Confirm {
					t.Errorf("%s: %s lost who does it or its reminders", p.Key, was.NodeID)
				}
			}
		}
	}
}

// ---- pdpa

func activity(name string, more ...any) data {
	return with(data{"activityName": name, "unit": "hr", "purpose": "คัดเลือกผู้สมัครเข้าทำงานในหน่วยงาน", "basis": "contract", "subjects": []any{"applicant"}, "dataKinds": []any{"name", "contact"},
		"headcount": 300.0, "sensitive": "no", "source": []any{"person"}, "abroad": "no", "storage": "ระบบบุคลากร", "keepYears": 1.0, "keepWhy": "ครบหนึ่งปีแล้วลบออกจากระบบ", "security": []any{"access"}}, more...)
}

// points are the answers of a scored question, as the form sends them.
func points(qa ...string) []any {
	var out []any
	for i := 0; i+1 < len(qa); i += 2 {
		out = append(out, data{"q": qa[i], "a": qa[i+1]})
	}
	return out
}

func TestPDPAModule(t *testing.T) {
	k := begin(t, "pdpa")
	ann, dee, hal := k.as("ann"), k.as("dee", "pdpa-dpo"), k.as("hal", "pdpa-head")

	// the whole way: sent back once, agreed, looked at after a year, changed, ended
	c := k.start(ann, "pdpa-activity")
	k.no(ann, c, "fill", activity("รับสมัครงาน", "basis", "legitimate"), "ชั่งน้ำหนัก")
	k.no(ann, c, "fill", activity("รับสมัครงาน", "sensitive", "yes"), "ข้อมูลอ่อนไหวที่เก็บ")
	k.do(ann, c, "fill", activity("รับสมัครงาน"))
	k.stage(c, "review", false)
	if got := k.at(c); got.Title != "รับสมัครงาน" || !strings.HasPrefix(got.Number, "ROPA-") {
		t.Fatalf("%s %s", got.Number, got.Title)
	}
	k.back(dee, c, "check", "fill", "ระบุข้อมูลไม่ครบ")
	k.do(ann, c, "fill", activity("รับสมัครงาน", "headcount", 500.0))
	k.do(dee, c, "check", data{"check_approved": true, "dpiaNeeded": "no", "reviewedOn": k.day(0)})
	k.stage(c, "inuse", false)
	if err := k.act(ann, c, "change", data{"changeWhy": "เปลี่ยนระบบที่เก็บ"}); err != nil {
		t.Fatal(err)
	}
	k.stage(c, "describe", false)
	k.do(ann, c, "fill", activity("รับสมัครงาน", "storage", "ระบบใหม่"))
	k.do(dee, c, "check", data{"check_approved": true, "dpiaNeeded": "no", "reviewedOn": k.day(0)})

	// not agreed: a reason is needed, and the case ends there
	r := k.start(ann, "pdpa-activity")
	k.do(ann, r, "fill", activity("สแกนใบหน้าเข้าอาคาร", "unit", "it", "sensitive", "yes", "sensitiveKinds", []any{"bio"}, "sensitiveBasis", "explicit"))
	k.no(dee, r, "check", data{"check_approved": false, "dpiaNeeded": "yes", "reviewedOn": k.day(0)}, "เหตุผลที่ไม่เห็นชอบ")
	k.do(dee, r, "check", data{"check_approved": false, "dpiaNeeded": "yes", "reviewedOn": k.day(0), "reviewNote": "ใช้บัตรแทนได้"})
	k.stage(r, "refused", true)
	w := k.start(ann, "pdpa-activity") // waits for the check
	k.do(ann, w, "fill", activity("กล้องวงจรปิด", "unit", "it", "sensitive", "yes", "sensitiveKinds", []any{"bio"}, "sensitiveBasis", "law"))

	// an assessment of a high risk with two measures
	high := points("kind", "3", "many", "2", "weak", "2", "share", "2", "auto", "2", "harm", "3")
	ask := data{"subject": "ระบบวิเคราะห์ภาพจากกล้อง", "unit": "it", "what": "เก็บภาพใบหน้าผู้มาติดต่อจากกล้องหน้าอาคารไว้ 30 วัน", "need": "ใช้ตรวจสอบเหตุย้อนหลังเท่านั้น ลดจำนวนกล้องแล้ว", "risk": high}
	measures := []any{data{"risk": "เข้าดูโดยไม่มีสิทธิ์", "measure": "จำกัดผู้ดูภาพ", "who": "ann", "due": k.day(-1)}, data{"risk": "เก็บนานเกินไป", "measure": "ลบเองทุก 30 วัน", "who": "ann", "due": k.day(60)}}
	d := k.start(ann, "pdpa-assessment")
	k.no(ann, d, "assess", ask, "อย่างน้อยหนึ่งมาตรการ")
	k.do(ann, d, "assess", with(ask, "measures", measures))
	if v := k.at(d).Instance.Vars; v["riskLevel"] != "high" {
		t.Fatalf("level %v of %v points", v["riskLevel"], v["risk_score"])
	}
	k.back(dee, d, "advise", "assess", "มาตรการยังไม่พอ")
	k.do(ann, d, "assess", with(ask, "measures", measures))
	opinion := data{"opinion": "measures", "opinionNote": "ทำได้เมื่อจำกัดผู้ดูภาพก่อน"}
	k.do(dee, d, "advise", opinion)
	if err := k.act(ann, d, "again", data{"againWhy": "ขอแก้คะแนนเอง"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("who asked takes it back: %v", err)
	}
	if err := k.act(hal, d, "again", data{"againWhy": "อธิบายการเก็บภาพเพิ่ม"}); err != nil {
		t.Fatal(err)
	}
	k.do(ann, d, "assess", with(ask, "measures", measures))
	k.do(dee, d, "advise", opinion) // asked again before the decision
	k.do(hal, d, "decide", data{"decide_approved": true})
	k.stage(d, "measures", false)
	k.issued(ann, d, "result", "อนุมัติให้ดำเนินการ", "จำกัดผู้ดูภาพ", "สูง")

	// what the dashboard says now
	k.says(dee, "pdpa-overview", "units", map[string]int{"งานบุคคล/ใช้งานอยู่": 1, "งานเทคโนโลยีสารสนเทศ/ตรวจสอบ": 1, "งานเทคโนโลยีสารสนเทศ/ไม่เห็นชอบ": 1})
	k.says(dee, "pdpa-overview", "basis", map[string]int{"จำเป็นเพื่อปฏิบัติตามสัญญา": 1})
	k.says(dee, "pdpa-overview", "sensitive", map[string]int{"งานเทคโนโลยีสารสนเทศ": 1})
	k.says(dee, "pdpa-overview", "levels", map[string]int{"สูง/ทำตามมาตรการ": 1})
	k.says(dee, "pdpa-overview", "late", map[string]int{"ann": 1}) // one of the two is past its day
	k.says(dee, "pdpa-overview", "state", map[string]int{"—": 2})
	k.says(dee, "pdpa-overview", "high", map[string]int{"": 1})

	// the late one is begun, the other done; then both are done and checked
	row := func(i int, kv ...any) data { return with(measures[i].(data), kv...) }
	if err := k.act(ann, d, "progress", data{"measures": []any{row(0, "due", k.day(90), "done", "doing"), row(1, "done", "yes", "doneOn", k.day(0))}}); err != nil {
		t.Fatal(err)
	}
	k.says(dee, "pdpa-overview", "late", map[string]int{"ann": 1})
	if ms := k.at(d).Instance.Vars["measures"].([]any); ms[0].(data)["due"] != k.day(-1) {
		t.Errorf("a day that was agreed on was moved to %v", ms[0])
	}
	k.says(dee, "pdpa-overview", "state", map[string]int{"กำลังทำ": 1, "เสร็จแล้ว": 1})
	k.do(ann, d, "carry", data{"measures": []any{row(0, "done", "doing"), row(1, "done", "yes", "doneOn", k.day(0))}})
	k.no(dee, d, "verify", data{"verify_approved": false}, "ยังขาดอะไร")
	k.do(dee, d, "verify", data{"verify_approved": false, "verifyNote": "มาตรการแรกยังไม่เสร็จ"})
	k.no(ann, d, "carry", data{"measures": []any{row(0, "done", "yes"), row(1, "done", "yes", "doneOn", k.day(0))}}, "วันที่เสร็จ")
	k.do(ann, d, "carry", data{"measures": []any{row(0, "done", "yes", "doneOn", k.day(0)), row(1, "done", "yes", "doneOn", k.day(0))}})
	k.do(dee, d, "verify", data{"verify_approved": true})
	k.stage(d, "done", true)

	// a low risk without measures ends with the decision; one that is refused, too
	low := with(ask, "subject", "ส่งจดหมายข่าว", "risk", points("kind", "0", "many", "1", "weak", "0", "share", "0", "auto", "0", "harm", "1"))
	for title, yes := range map[string]bool{"done": true, "refused": false} {
		x := k.start(ann, "pdpa-assessment")
		k.do(ann, x, "assess", low)
		k.do(dee, x, "advise", data{"opinion": "go", "opinionNote": "ความเสี่ยงต่ำ ใช้ข้อมูลติดต่อเท่านั้น"})
		if !yes {
			k.no(hal, x, "decide", data{"decide_approved": false}, "เหตุผลที่ไม่อนุมัติ")
		}
		k.do(hal, x, "decide", data{"decide_approved": yes, "decideNote": map[bool]string{false: "ใช้ช่องทางเดิมได้"}[yes]})
		k.stage(x, title, true)
		k.issued(ann, x, "result", "ไม่มีมาตรการเพิ่มเติม", map[bool]string{true: "อนุมัติให้ดำเนินการ", false: "ใช้ช่องทางเดิมได้"}[yes])
	}

	// after a year who registered it is asked to look again, and ends it
	if err := k.try(ann, c, "look_again", data{"lookResult": "stop"}); err == nil {
		t.Fatal("asked to look again at once")
	}
	k.sheet(k.as("boss", "pdpa-dpo"), "pdpa-register", "ข้อมูลของใคร", "ข้อมูลที่เก็บ")
	k.later(367)
	k.do(ann, c, "look_again", data{"lookResult": "same"})
	k.stage(c, "inuse", false)
	if err := k.act(ann, c, "end", data{"endedOn": k.day(0), "endedData": "destroyed", "endedNote": "ลบออกจากระบบแล้ว"}); err != nil {
		t.Fatal(err)
	}
	k.stage(c, "ended", true)
}

// issued: the case has it, it says these words, and its code can be checked.
func (k *walk) issued(by app.Actor, caseID, key string, words ...string) *app.Issued {
	k.t.Helper()
	ls, err := k.s.Letters(k.in(by), by, caseID)
	k.ok(err)
	for _, l := range ls.Issued {
		if l.Key != key || l.Ended != nil {
			continue
		}
		l, err := k.s.Letter(k.in(by), by, caseID, l.ID) // opening it tells its text
		k.ok(err)
		all := fmt.Sprint(l.Body, l.Values, l.Tables)
		for _, w := range words {
			if !strings.Contains(all, w) {
				k.t.Errorf("the letter does not say %q: %s", w, all)
			}
		}
		if _, err := k.s.CheckLetter(k.ctx, l.Code); err != nil {
			k.t.Errorf("its code %q: %v", l.Code, err)
		}
		return l
	}
	k.t.Fatalf("no letter %s: %+v", key, ls)
	return nil
}

// ---- iam

func TestIAMModule(t *testing.T) {
	k := begin(t, "iam")
	ann, bob, own, adm, sec := k.as("ann"), k.as("bob"), k.as("own", "iam-owner"), k.as("adm", "iam-admin"), k.as("sec", "iam-security")
	ask := data{"person": "ann", "system": "finance", "right": "write", "rightDetail": "เฉพาะข้อมูลกองคลัง", "from": k.day(0), "until": k.day(60), "reason": "บันทึกใบสำคัญแทนผู้ที่ลาออก", "boss": "bob"}

	c := k.start(ann, "iam-access")
	k.no(ann, c, "request", with(ask, "until", k.day(500)), "ไม่เกินหนึ่งปี")
	k.no(ann, c, "request", with(ask, "boss", "ann"), "ต้องไม่ใช่ผู้ขอ")
	k.do(ann, c, "request", ask)
	if err := k.try(own, c, "boss_ok", data{"boss_ok_approved": true}); err == nil {
		t.Fatal("somebody else answers for the superior")
	}
	k.back(bob, c, "boss_ok", "request", "ช่วงเวลาไม่ตรงกับงาน")
	k.do(ann, c, "request", with(ask, "until", k.day(30)))
	k.do(bob, c, "boss_ok", data{"boss_ok_approved": true})
	// the owner wants less: the request begins again, so the superior sees what changed
	if err := k.act(own, c, "again", data{"againWhy": "ขอสิทธิ์มากกว่าที่จำเป็น"}); err != nil {
		t.Fatal(err)
	}
	k.do(ann, c, "request", with(ask, "right", "read", "until", k.day(30)))
	if err := k.try(own, c, "owner_ok", data{"owner_ok_approved": true, "conflict": "no"}); err == nil {
		t.Fatal("the superior was passed over")
	}
	k.do(bob, c, "boss_ok", data{"boss_ok_approved": true})
	k.do(own, c, "owner_ok", data{"owner_ok_approved": true, "conflict": "no"})
	k.stage(c, "give", false)
	if err := k.try(ann, c, "grant", data{"given": "there", "account": "ann", "givenOn": k.day(0)}); err == nil {
		t.Fatal("who asked gives it to themselves")
	}
	k.do(adm, c, "grant", data{"given": "there", "account": "ann.f", "givenOn": k.day(0)})
	k.stage(c, "inforce", false)
	if err := k.try(adm, c, "takeback", data{"backResult": "taken", "backOn": k.day(0)}); err == nil {
		t.Fatal("asked to take it back at once")
	}

	// refused by the superior, refused by the owner, given back early
	no := k.start(ann, "iam-access")
	k.do(ann, no, "request", ask)
	k.no(bob, no, "boss_ok", data{"boss_ok_approved": false}, "ไม่เห็นชอบ")
	k.do(bob, no, "boss_ok", data{"boss_ok_approved": false, "bossNote": "ใช้บัญชีกลาง"})
	k.stage(no, "refused", true)
	no2 := k.start(ann, "iam-access")
	k.do(ann, no2, "request", with(ask, "system", "hr"))
	k.do(bob, no2, "boss_ok", data{"boss_ok_approved": true})
	k.no(own, no2, "owner_ok", data{"owner_ok_approved": false, "conflict": "no"}, "ไม่อนุญาต")
	k.do(own, no2, "owner_ok", data{"owner_ok_approved": false, "conflict": "no", "ownerNote": "ขอผ่านงานบุคคล"})
	k.stage(no2, "refused", true)
	early := k.start(ann, "iam-access")
	k.do(ann, early, "request", with(ask, "system", "hr", "right", "read"))
	k.do(bob, early, "boss_ok", data{"boss_ok_approved": true})
	k.do(own, early, "owner_ok", data{"owner_ok_approved": true, "conflict": "yes", "conflictHow": "หัวหน้าตรวจทุกสัปดาห์"})
	k.do(adm, early, "grant", data{"given": "here", "account": "ann", "givenOn": k.day(0)})

	k.says(own, "iam-overview", "stages", map[string]int{"มีสิทธิ์อยู่": 2, "ไม่อนุญาต": 2})
	k.says(own, "iam-overview", "held", map[string]int{"ระบบการเงินและบัญชี/ดูข้อมูล": 1, "ระบบบุคลากร/ดูข้อมูล": 1})
	k.says(own, "iam-overview", "refused", map[string]int{"ระบบการเงินและบัญชี": 1, "ระบบบุคลากร": 1})
	k.says(own, "iam-overview", "over", map[string]int{"": 0})
	k.says(own, "iam-overview", "ending", map[string]int{"": 0})
	rep, err := k.s.ReportTemplate(k.in(own), own, "iam-rights")
	k.ok(err)
	run, err := k.s.RunReportTemplate(k.in(own), own, rep, "", "")
	k.ok(err)
	if run.Count != 2 {
		t.Errorf("the report of rights has %d rows, not 2", run.Count)
	}
	k.says(own, "iam-overview", "months", map[string]int{k.now.Format("2006-01"): 4})

	if err := k.act(ann, early, "early", data{"earlyWhy": "moved"}); err != nil {
		t.Fatal(err)
	}
	k.stage(early, "early", false)
	k.do(adm, early, "take_now", data{"earlyOn": k.day(0)})
	k.stage(early, "early", true)

	// 14 days before the end the administrator gets the task, not a day sooner
	k.later(15)
	if err := k.try(adm, c, "takeback", data{"backResult": "taken", "backOn": k.day(0)}); err == nil {
		t.Fatal("asked to take it back too early")
	}
	k.later(2)
	k.do(adm, c, "takeback", data{"backResult": "taken", "backOn": k.day(0)})
	k.stage(c, "done", true)

	// an application
	app1 := data{"appName": "ระบบจองห้องประชุม", "appWhat": "บุคลากรทุกคนใช้จองห้องประชุม", "place": "test", "startOn": k.day(20), "redirects": []any{data{"url": "https://rooms.example.test/callback"}},
		"scopes": []any{"profile", "email"}, "scopesWhy": "แสดงชื่อผู้จองและส่งอีเมลยืนยัน", "contactName": "สมชาย", "contactUnit": "งานเทคโนโลยีสารสนเทศ", "contactMail": "somchai@example.test"}
	a := k.start(ann, "iam-connect")
	k.no(ann, a, "describe", with(app1, "redirects", []any{data{"url": "http://rooms.example.test/callback"}}), "https://")
	k.do(ann, a, "describe", app1)
	k.back(sec, a, "security", "describe", "ข้อมูลผู้ติดต่อไม่ครบ")
	k.do(ann, a, "describe", with(app1, "contactPhone", "02 000 0000"))
	k.no(sec, a, "security", data{"security_approved": true, "checked": []any{"test"}}, "ตรวจที่อยู่")
	k.do(sec, a, "security", data{"security_approved": true, "checked": []any{"https", "least"}})
	if err := k.act(adm, a, "again", data{"againWhy": "ที่อยู่ที่ให้กลับไปไม่ถูกต้อง"}); err != nil {
		t.Fatal(err)
	}
	k.do(ann, a, "describe", app1)
	k.do(sec, a, "security", data{"security_approved": true, "checked": []any{"https", "least"}})
	reg := data{"clientId": "rooms", "registeredOn": k.day(0), "issuer": "https://id.example.test/idp", "secretHow": "person"}
	k.do(adm, a, "setup", reg)
	k.do(ann, a, "trial", data{"trial_approved": false, "trialNote": "กลับมาที่หน้าเดิมไม่ได้"})
	k.do(adm, a, "setup", reg)
	k.do(ann, a, "trial", data{"trial_approved": true})
	k.stage(a, "inuse", false)
	k.says(adm, "iam-overview", "apps", map[string]int{"ใช้งานอยู่/ระบบทดสอบ": 1})
	k.later(367)
	k.do(ann, a, "look", data{"stillUsed": "no"})
	if err := k.act(ann, a, "stop", data{"stopWhy": "เลิกใช้ระบบ"}); err != nil {
		t.Fatal(err)
	}
	k.do(adm, a, "remove", data{"stoppedOn": k.day(0)})
	k.stage(a, "stopped", true)
	b := k.start(ann, "iam-connect")
	k.do(ann, b, "describe", with(app1, "startOn", k.day(20)))
	k.no(sec, b, "security", data{"security_approved": false, "checked": []any{"test"}}, "ไม่อนุญาต")
	k.do(sec, b, "security", data{"security_approved": false, "checkNote": "ยังไม่มีผู้รับผิดชอบ"})
	k.stage(b, "refused", true)
}

// ---- sign

func TestSignModule(t *testing.T) {
	k := begin(t, "sign")
	ann, reg := k.as("ann"), k.as("reg", "sign-registry")
	s1, s2, s3, s4 := k.as("sig1"), k.as("sig2"), k.as("sig3"), k.as("sig4")
	who := func(p, post, turn string) data { return data{"person": p, "post": post, "turn": turn} }
	three := []any{who("sig1", "ผู้อำนวยการกอง", "1"), who("sig2", "นิติกร", "1"), who("sig3", "รองเลขาธิการ", "2")}
	send := func(c string, signers []any, kv ...any) data {
		return with(data{"subject": "ข้อตกลงใช้พื้นที่", "kind": "contract", "files": k.file(ann, c, "files", "agreement.pdf"), "signers": signers, "due": k.day(7)}, kv...)
	}

	c := k.start(ann, "sign-document")
	k.no(ann, c, "prepare", send(c, []any{who("sig3", "x", "2")}), "ลำดับที่ 1")
	k.no(ann, c, "prepare", send(c, []any{who("sig1", "x", "1"), who("sig3", "x", "3")}), "ไม่มีลำดับที่ 2")
	k.no(ann, c, "prepare", send(c, []any{who("sig1", "x", "1"), who("sig1", "y", "2")}), "ครั้งเดียว")
	k.do(ann, c, "prepare", send(c, three))
	if err := k.try(s3, c, "sign2", data{"sign2_approved": true}); err == nil {
		t.Fatal("the second turn signs before the first")
	}
	if err := k.try(s4, c, "sign1", data{"sign1_approved": true}); err == nil {
		t.Fatal("somebody signs who was not asked")
	}
	k.do(s1, c, "sign1", data{"sign1_approved": true, "signNote": "อ่านแล้ว"})
	k.stage(c, "signing", false)
	k.do(s2, c, "sign1", data{"sign1_approved": true})

	// the third finds a mistake: the document goes back and everybody signs again
	k.no(s3, c, "sign2", data{"sign2_approved": false, "signNote": "วันที่ในข้อ 3 ผิด"}, "ให้แก้เอกสารหรือปฏิเสธ")
	k.do(s3, c, "sign2", data{"sign2_approved": false, "noKind": "fix", "signNote": "วันที่ในข้อ 3 ผิด"})
	k.stage(c, "prepare", false)
	box, err := k.s.Inbox(k.in(ann), ann, false) // the sender reads why, and what is wanted
	k.ok(err)
	at := slices.IndexFunc(box, func(w *store.Work) bool { return w.CaseID == c && w.Node == "prepare" })
	in, err := k.s.HandedTo(k.in(ann), ann, box[at].ID)
	k.ok(err)
	if read, _ := json.Marshal(in); !strings.Contains(string(read), "วันที่ในข้อ 3 ผิด") || !strings.Contains(string(read), `"noKind":"fix"`) {
		t.Errorf("the sender does not see why it came back: %s", read)
	}
	k.do(ann, c, "prepare", send(c, three, "refNo", "กค 12/2570"))
	if err := k.try(s3, c, "sign2", data{"sign2_approved": true}); err == nil {
		t.Fatal("the first turn was passed over after the change")
	}
	k.do(s2, c, "sign1", data{"sign1_approved": true})
	k.do(s1, c, "sign1", data{"sign1_approved": true, "signNote": "ตรวจข้อ 3 แล้ว"})
	k.says(reg, "sign-overview", "asked", map[string]int{"sig1": 1, "sig2": 1, "sig3": 1})
	k.do(s3, c, "sign2", data{"sign2_approved": true})
	k.stage(c, "filing", false)
	k.do(ann, c, "receive", data{"filedAt": "แฟ้ม 12"})
	k.stage(c, "done", true)
	l := k.issued(ann, c, "record", "agreement.pdf", "sig1", "sig2", "sig3", "ตรวจข้อ 3 แล้ว", "กค 12/2570")
	if n := len(l.Tables["signatures"].Rows); n != 3 {
		t.Errorf("the record names %d signatures, not 3: %v", n, l.Tables)
	}
	if strings.Contains(fmt.Sprint(l.Tables), "อ่านแล้ว") {
		t.Errorf("a signature from before the change counts: %v", l.Tables)
	}

	// nobody signs without proving who they are again
	x := k.start(ann, "sign-document")
	k.do(ann, x, "prepare", send(x, []any{who("sig1", "ผู้อำนวยการ", "1")}))
	ws, _ := k.s.Inbox(k.in(s1), s1, false)
	for _, w := range ws {
		var need *app.ConfirmNeeded
		if _, err := k.s.Complete(k.in(s1), s1, w.ID, data{"sign1_approved": true}); w.CaseID == x && !errors.As(err, &need) {
			t.Fatalf("signed without the password: %v", err)
		}
	}
	k.no(s1, x, "sign1", data{"sign1_approved": false, "noKind": "refuse"}, "เหตุผลที่ไม่ลงนาม")
	k.do(s1, x, "sign1", data{"sign1_approved": false, "noKind": "refuse", "signNote": "ไม่มีอำนาจลงนาม"})
	k.stage(x, "prepare", false)
	if err := k.act(ann, x, "end", data{"endWhy": "refused"}); err != nil {
		t.Fatal(err)
	}
	k.stage(x, "ended", true)

	// taken back by who sent it; and one that is late
	y := k.start(ann, "sign-document")
	k.do(ann, y, "prepare", send(y, []any{who("sig1", "ผู้อำนวยการ", "1")}, "kind", "memo"))
	if err := k.act(ann, y, "end", data{"endWhy": "mistake"}); err != nil {
		t.Fatal(err)
	}
	k.stage(y, "ended", true)
	z := k.start(ann, "sign-document")
	k.do(ann, z, "prepare", send(z, []any{who("sig1", "ก", "1"), who("sig2", "ข", "2"), who("sig3", "ค", "3")}, "kind", "memo"))
	k.do(s1, z, "sign1", data{"sign1_approved": true})
	k.do(s2, z, "sign2", data{"sign2_approved": true})
	k.do(s3, z, "sign3", data{"sign3_approved": true})
	k.stage(z, "filing", false)

	k.says(reg, "sign-overview", "stages", map[string]int{"เก็บเข้าแฟ้มแล้ว": 1, "ยุติก่อนลงนามครบ": 2, "ลงนามครบแล้ว": 1})
	k.says(reg, "sign-overview", "kinds", map[string]int{"บันทึกข้อความ/ยุติก่อนลงนามครบ": 1, "บันทึกข้อความ/ลงนามครบแล้ว": 1, "สัญญาหรือข้อตกลง/ยุติก่อนลงนามครบ": 1, "สัญญาหรือข้อตกลง/เก็บเข้าแฟ้มแล้ว": 1})
	k.says(reg, "sign-overview", "refused", map[string]int{"มีผู้ปฏิเสธลงนาม": 1, "ส่งผิดฉบับ": 1})
	k.says(reg, "sign-overview", "late", map[string]int{"": 0})
	k.says(reg, "sign-overview", "asked", map[string]int{})
	k.says(reg, "sign-overview", "months", map[string]int{k.now.Format("2006-01"): 4})
	k.ok(k.s.S.PutUser(k.ctx, &store.UserProfile{ID: "sig1", Name: "นางสาวสมใจ ดีงาม", Email: "sig1@example.test", Active: true}))
	k.sheet(reg, "sign-register", "เลขที่เรื่อง", "ผู้เปิดเรื่อง", "ผู้ที่ลงนามแล้ว", "นางสาวสมใจ ดีงาม, ", "ตรวจข้อ 3 แล้ว; ")
	if _, err := k.s.Dashboard(k.in(s4), s4, "sign-overview"); err == nil {
		t.Error("everybody reads the figures of the registry")
	}
	if _, err := k.s.ViewCase(k.in(s4), s4, c); err == nil {
		t.Error("somebody reads a document that is not theirs")
	}
}
