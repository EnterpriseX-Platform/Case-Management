package app_test

// The way of a request through a case type made only by choosing: what the
// trial of the builder found to go wrong, from the stages to the letters.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func fundStages() *app.Lifecycle {
	return &app.Lifecycle{Stages: []store.LCStage{
		{Key: "in", Name: "Request", Kind: "primary", Steps: []store.LCStep{{Key: "ask", Name: "Ask", Kind: "task", Doer: "requester", Form: "ask"}}},
		{Key: "look", Name: "Look", Kind: "primary", Steps: []store.LCStep{{Key: "check", Name: "Check", Kind: "approval", Role: "officer", Form: "say", SendBack: "ask"}}},
		{Key: "say", Name: "Decide", Kind: "primary", Steps: []store.LCStep{{Key: "head", Name: "Approve", Kind: "approval", Role: "director", Form: "say2", SendBack: "ask"}}},
		{Key: "run", Name: "Reports", Kind: "primary", Steps: []store.LCStep{{Key: "report", Name: "Report", Kind: "task", Doer: "requester", Form: "report", Repeat: &engine.Repeat{Every: 1, Unit: "day", Times: 2}},
			{Key: "close", Name: "Close", Kind: "task", Role: "officer"}}},
	}}
}

func fund(t *testing.T) (*kit, *store.Version) {
	t.Helper()
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "off": {"officer"}, "dir": {"director"}})
	k.form("ask", `[{"key":"title","label":"Project","type":"text"},{"key":"sum","label":"Sum","type":"money"}]`)
	k.form("say", `[{"key":"check_comment","label":"Comment","type":"textarea"}]`)
	k.form("say2", `[{"key":"head_comment","label":"Comment","type":"textarea"}]`)
	k.form("report", `[{"key":"spent","label":"Spent","type":"money"}]`)
	_, err := k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "fund", Name: "Fund"})
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, designer, "fund", flow(), "", 0)
	k.ok(err)
	v, _, err = k.s.SaveLifecycle(k.ctx, designer, v.ID, fundStages())
	k.ok(err)
	m := *v.Model
	m.TitleFrom = "title"
	m.Letters = []store.Letter{
		{Key: "yes", Name: "Approval", Body: "{{title}} gets {{sum}}. {{letter.by}}", Auto: []store.AutoIssue{{Step: "head", When: "yes", Signer: store.Signer{Kind: "role", Value: "director"}}}},
		{Key: "no", Name: "Refusal", Body: "{{title}}: no. {{letter.by}}", Auto: []store.AutoIssue{{Step: "head", When: "no", Signer: store.Signer{Kind: "doer"}}}},
	}
	_, err = k.s.PutModel(k.ctx, designer, v.ID, &m)
	k.ok(err)
	// the stages are saved once more: what was chosen elsewhere stays
	v, _, err = k.s.SaveLifecycle(k.ctx, designer, v.ID, fundStages())
	k.ok(err)
	if len(v.Model.Letters) != 2 || len(v.Model.Letters[0].Auto) != 1 || v.Model.TitleFrom != "title" {
		t.Fatalf("saving the stages lost what the letters do: %s", js(v.Model.Letters))
	}
	return k, v
}

var (
	fundAnn = app.Actor{ID: "ann", Roles: []string{"clerk"}}
	fundOff = app.Actor{ID: "off", Roles: []string{"officer"}}
	fundDir = app.Actor{ID: "dir", Roles: []string{"director"}}
)

func TestTrialFromRequestToLetter(t *testing.T) {
	k, v := fund(t)
	publish(t, k.s, k.ctx, v.ID)
	c := k.start(fundAnn, "fund", nil)
	k.ok(k.do(fundAnn, c.ID, "ask", map[string]any{"title": "A road", "sum": 100.0}))
	_, err := k.s.SendBack(k.ctx, fundOff, k.work(c.ID, "check")[0].ID, "ask", "the sum")
	k.ok(err)
	if w := k.work(c.ID, "ask"); len(w) != 1 || w[0].Assignee != "ann" {
		t.Fatalf("it does not come back to who asked: %s", js(w))
	}
	k.ok(k.do(fundAnn, c.ID, "ask", map[string]any{"title": "A road", "sum": 1200.0}))
	k.ok(k.do(fundOff, c.ID, "check", map[string]any{"check_approved": true, "check_comment": "fits"}))
	// F1: after the correction the approval is the director's, not the officer's
	w := k.work(c.ID, "head")
	if len(w) != 1 || w[0].Assignee != "" || w[0].Role != "director" {
		t.Fatalf("the approval went to %s", js(w))
	}
	if err := k.do(fundOff, c.ID, "head", map[string]any{"head_approved": true}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("the officer approved in place of the director: %v", err)
	}
	// F8: the director reads the request where it is decided, F3: and no words of the officer as own
	in, err := k.s.HandedTo(k.ctx, fundDir, w[0].ID)
	k.ok(err)
	if len(in.Forms) == 0 || in.Vars["sum"] != 1200.0 {
		t.Fatalf("the director decides without seeing the request: %s", js(in))
	}
	k.ok(k.do(fundDir, c.ID, "head", map[string]any{"head_approved": true, "head_comment": "go"}))
	x := k.vars(c.ID)
	if x["check_comment"] != "fits" || x["head_comment"] != "go" {
		t.Fatalf("one comment replaced another: %s", js(x))
	}
	// c4 and F4: the approval is there, signed by the director, and nothing is left to press for who asked
	ls, err := k.s.Letters(k.ctx, fundAnn, c.ID)
	k.ok(err)
	if len(ls.Issued) != 1 || !ls.Issued[0].Auto || ls.Issued[0].Key != "yes" || ls.Issued[0].By != "dir" || ls.Issued[0].MayEnd || len(ls.Offer) != 0 {
		t.Fatalf("%s", js(ls))
	}
	l, err := k.s.Letter(k.ctx, fundAnn, c.ID, ls.Issued[0].ID)
	k.ok(err)
	if l.Values["title"] != "A road" || l.Values["sum"] != "1,200" && l.Values["sum"] != "1,200.00" || l.Values["letter.by"] != "dir" || l.Code == "" {
		t.Fatalf("%s", js(l))
	}
	if n := k.get(c.ID).Title; n != "A road" {
		t.Fatalf("the case is called %q", n)
	}
	// c3: two rounds with answers of their own
	rounds := func() app.Repeats {
		t.Helper()
		full, err := k.s.S.GetCase(k.ctx, c.ID)
		k.ok(err)
		r := k.s.CaseRepeats(k.ctx, full, app.FieldView{})
		if len(r) != 1 || len(r[0].Rounds) != 2 {
			t.Fatalf("%s", js(r))
		}
		return r[0]
	}
	if r := rounds(); r.Rounds[0].State != "open" || r.Rounds[1].State != "waiting" {
		t.Fatalf("%s", js(r))
	}
	if w := k.work(c.ID, "report"); len(w) != 1 || w[0].Assignee != "ann" {
		t.Fatalf("the report is asked of %s", js(w))
	}
	k.ok(k.do(fundAnn, c.ID, "report", map[string]any{"spent": 10.0}))
	k.s.Now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	_, err = k.s.RunTimers(k.ctx)
	k.ok(err)
	k.ok(k.do(fundAnn, c.ID, "report", map[string]any{"spent": 20.0}))
	if r := rounds(); r.Rounds[0].State != "done" || r.Rounds[1].State != "done" || !r.Over {
		t.Fatalf("%s", js(r))
	}
	rows, _ := k.vars(c.ID)["report_rounds"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["spent"] != 10.0 || rows[1].(map[string]any)["spent"] != 20.0 {
		t.Fatalf("a round lost its answer: %s", js(rows))
	}
	if len(k.work(c.ID, "close")) != 1 {
		t.Fatal("the case does not go on after the last round")
	}
}

func (k *kit) toHead() *store.Case {
	k.t.Helper()
	c := k.start(fundAnn, "fund", nil)
	k.ok(k.do(fundAnn, c.ID, "ask", map[string]any{"title": "A road", "sum": 100.0}))
	k.ok(k.do(fundOff, c.ID, "check", map[string]any{"check_approved": true}))
	return c
}

func TestLetterOfARefusal(t *testing.T) {
	k, v := fund(t)
	publish(t, k.s, k.ctx, v.ID)
	c := k.toHead()
	k.ok(k.do(fundDir, c.ID, "head", map[string]any{"head_approved": false}))
	ls, err := k.s.Letters(k.ctx, fundOff, c.ID)
	k.ok(err)
	if len(ls.Issued) != 1 || ls.Issued[0].Key != "no" || ls.Issued[0].By != "dir" {
		t.Fatalf("%s", js(ls))
	}
}

// A letter that cannot be written holds nobody up: it waits among the incidents.
func TestLetterThatCannotBeWritten(t *testing.T) {
	k, v := fund(t)
	m := *v.Model
	m.Letters = slices.Clone(m.Letters)
	m.Letters[0].Auto = []store.AutoIssue{{Step: "head", When: "yes", Signer: store.Signer{Kind: "role", Value: "boss"}}}
	_, err := k.s.PutModel(k.ctx, designer, v.ID, &m)
	k.ok(err)
	ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	if !slices.ContainsFunc(ps, func(p app.Problem) bool { return p.Code == "letter-signer" && p.Args["people"] == "0" }) {
		t.Fatalf("nobody is told that nobody signs: %s", js(ps))
	}
	publish(t, k.s, k.ctx, v.ID)
	c := k.toHead()
	k.ok(k.do(fundDir, c.ID, "head", map[string]any{"head_approved": true}))
	if len(k.work(c.ID, "report")) != 1 {
		t.Fatal("the case stands still because of a letter")
	}
	open, err := k.s.S.ListIncidents(k.ctx, store.IncidentOpen, c.ID)
	k.ok(err)
	if len(open) != 1 || open[0].Letter != "yes" || k.get(c.ID).Incidents != 1 {
		t.Fatalf("%s", js(open))
	}
	root := app.Actor{ID: "root", Roles: []string{app.RoleAdmin}}
	if _, err := k.s.ResolveIncident(k.ctx, root, open[0].ID, "retry", "", nil, ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("written although nobody signs: %v", err)
	}
	k.ok(k.s.S.PutUser(k.ctx, &store.UserProfile{ID: "bo", Name: "Bo", Roles: []string{"boss"}, Active: true}))
	_, err = k.s.ResolveIncident(k.ctx, root, open[0].ID, "retry", "", nil, "")
	k.ok(err)
	ls, err := k.s.Letters(k.ctx, fundOff, c.ID)
	k.ok(err)
	if len(ls.Issued) != 1 || ls.Issued[0].By != "bo" || k.get(c.ID).Incidents != 0 {
		t.Fatalf("%s", js(ls))
	}
}

// The letters by themselves, the rounds and who does a step go with the file
// of the case type, and a comparison says when they were changed.
func TestTrialTravelsAndIsCompared(t *testing.T) {
	k, v := fund(t)
	publish(t, k.s, k.ctx, v.ID)
	v, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	zip, name, err := k.s.ExportApp(k.ctx, "fund", v.ID)
	k.ok(err)
	b, err := importer.Parse(name, zip, importer.Options{})
	k.ok(err)
	other := store.WithTenant(context.Background(), fmt.Sprintf("trial%d", time.Now().UnixNano()))
	_, err = importer.Commit(other, k.s, designer, b, name)
	k.ok(err)
	vs, err := k.s.S.ListVersions(other, "fund")
	k.ok(err)
	if len(vs) != 1 || js(vs[0].Model) != js(v.Model) || vs[0].BPMN != v.BPMN {
		t.Fatalf("not the same there: %s\n%s", js(vs[0].Model), js(v.Model))
	}
	n, err := k.s.Clone(k.ctx, designer, v.ID, 0)
	k.ok(err)
	l := fundStages()
	l.Stages[3].Steps[0].Repeat.Times = 4
	l.Stages[0].Steps[0].Doer, l.Stages[0].Steps[0].Role = "", "clerk"
	n, _, err = k.s.SaveLifecycle(k.ctx, designer, n.ID, l)
	k.ok(err)
	m := *n.Model
	m.TitleFrom, m.Letters = "", slices.Clone(m.Letters)
	m.Letters[0].Auto = nil
	_, err = k.s.PutModel(k.ctx, designer, n.ID, &m)
	k.ok(err)
	d, err := k.s.Diff(k.ctx, v.ID, n.ID)
	k.ok(err)
	all := js(d.Said)
	for _, want := range []string{"Done in rounds", "Who issues it and when", "Name of a case"} {
		if !strings.Contains(all, want) {
			t.Errorf("the comparison says nothing of %q: %s", want, all)
		}
	}
}

// A step that issued a letter can be taken out, or made one that decides
// nothing: the letter stays, without that time.
func TestStepOfALetterChanges(t *testing.T) {
	k, v := fund(t)
	l := fundStages()
	l.Stages[2].Steps[0].Kind, l.Stages[2].Steps[0].Group = "task", nil
	v, _, err := k.s.SaveLifecycle(k.ctx, designer, v.ID, l)
	k.ok(err)
	if len(v.Model.Letters) != 2 || v.Model.Letters[0].Auto != nil || v.Model.Letters[1].Auto != nil {
		t.Fatalf("%s", js(v.Model.Letters))
	}
	k, v = fund(t)
	l = fundStages()
	l.Stages[2].Steps = []store.LCStep{{Key: "other", Name: "Other", Kind: "approval", Role: "director"}}
	v, _, err = k.s.SaveLifecycle(k.ctx, designer, v.ID, l)
	k.ok(err)
	if len(v.Model.Letters) != 2 || v.Model.Letters[0].Auto != nil {
		t.Fatalf("%s", js(v.Model.Letters))
	}
}

// Two forms with another kind of answer in one place stop publishing; one that
// only shows the value does not.
func TestAnswersOfAnotherKindInOnePlace(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	steps := flow(`<userTask id="a" cm:role="clerk" cm:form="f"/>`, `<userTask id="b" cm:role="clerk" cm:form="g"/>`)
	k.form("f", `[{"key":"costs","label":"Costs","type":"table","columns":[{"key":"n","label":"N","type":"text"}]}]`)
	k.form("g", `[{"key":"costs","label":"Costs","type":"number","readOnly":true}]`)
	v := k.draft("p", steps, nil)
	ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	if len(ps) != 0 {
		t.Fatalf("a form that only shows it: %s", js(ps))
	}
	k.form("g", `[{"key":"costs","label":"Costs","type":"number"}]`)
	ps, err = k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	if len(ps) != 1 || ps[0].Code != "key-types" || ps[0].Level != "error" {
		t.Fatalf("%s", js(ps))
	}
}

// Who made a version does not approve it, an administrator neither, unless
// the organisation allows one person to do both.
func TestMakerDoesNotApprove(t *testing.T) {
	k := newKit(t, nil)
	root := app.Actor{ID: "root", Roles: []string{app.RoleAdmin, app.RoleDesigner, app.RoleApprover}}
	_, err := k.s.CreateProcess(k.ctx, root, store.ProcessDef{Key: "p", Name: "P"})
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, root, "p", flow(`<userTask id="a" cm:role="clerk"/>`), "", 0)
	k.ok(err)
	_, err = k.s.Transition(k.ctx, root, v.ID, "submit")
	k.ok(err)
	if _, err := k.s.Transition(k.ctx, root, v.ID, "approve"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("approved by who made it: %v", err)
	}
	k.ok(k.s.S.UpdateSettings(k.ctx, func(st *store.Settings) error { st.SoloPublish = true; return nil }))
	_, err = k.s.Transition(k.ctx, root, v.ID, "approve")
	k.ok(err)
}

// Who sent something in from the web hands in the rounds with the code of the
// request, like somebody of the office does at their desk.
func TestRoundsOfAVisitor(t *testing.T) {
	ctx, s := context.Background(), app.New(newStore(t), nil, []byte("x"))
	rounds := `<userTask id="u" name="Report" cm:assignee="${initiator}" cm:form="check" cm:repeat="{&quot;every&quot;:1,&quot;unit&quot;:&quot;day&quot;,&quot;times&quot;:2}"><multiInstanceLoopCharacteristics cm:collection="u_rounds" cm:elementVariable="item"/></userTask>`
	publicAppOf(t, s, ctx, flow(`<userTask id="t" name="Ask" cm:assignee="${initiator}" cm:form="ask"/>`, rounds))
	f, err := s.PublicForm(ctx, "front", "ask")
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "Somsri", "agree": true})
	if err != nil {
		t.Fatal(err)
	}
	for i, said := range []string{"one", "two"} {
		p, err := s.Track(ctx, r.Code)
		if err != nil || len(p.Steps) != 1 || p.Steps[0].Data["secret"] != nil {
			t.Fatalf("round %d: %s %v", i+1, js(p), err)
		}
		if _, err = s.TrackSend(ctx, r.Code, p.Steps[0].ID, map[string]any{"secret": said}); err != nil {
			t.Fatal(err)
		}
		s.Now = func() time.Time { return time.Now().Add(25 * time.Hour) }
		if _, err := s.RunTimers(ctx); err != nil {
			t.Fatal(err)
		}
	}
	cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: r.Number})
	if err != nil || len(cs) != 1 {
		t.Fatal(cs, err)
	}
	rows, _ := cs[0].Instance.Vars["u_rounds"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["secret"] != "one" || rows[1].(map[string]any)["secret"] != "two" || cs[0].Status != string(engine.Completed) {
		t.Fatalf("%s %s", cs[0].Status, js(rows))
	}
}

// A consent that is taken back reaches the answers of every round, and gives
// them back when it is given again.
func TestConsentReachesTheRounds(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "off": {"officer"}})
	_, err := k.s.SavePurpose(k.ctx, sysAdmin, app.Purpose{Key: "news", Name: store.Text{En: "News"}, Text: store.Text{Th: "ส่งข่าว", En: "News"}, Basis: "consent", OnWithdraw: "hide"})
	k.ok(err)
	k.form("ask", `[{"key":"agree","label":"News","type":"consent","purpose":"news"}]`)
	k.form("rep", `[{"key":"phone","label":"Phone","type":"text"},{"key":"spent","label":"Spent","type":"money"}]`)
	k.publish("p", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="ask"/>`,
		`<userTask id="r" name="Report" cm:assignee="${initiator}" cm:form="rep" cm:repeat="{&quot;every&quot;:1,&quot;unit&quot;:&quot;day&quot;,&quot;times&quot;:1}"><multiInstanceLoopCharacteristics cm:collection="r_rounds" cm:elementVariable="item"/></userTask>`,
		`<userTask id="z" cm:role="officer"/>`), &store.CaseModel{Data: []store.DataField{{Key: "phone", Label: "Phone", Type: "text", Purpose: "news"}}})
	c := k.start(fundAnn, "p", nil)
	k.ok(k.do(fundAnn, c.ID, "t", map[string]any{"agree": true}))
	k.ok(k.do(fundAnn, c.ID, "r", map[string]any{"phone": "081-555", "spent": 5.0}))
	row := func() map[string]any { return k.vars(c.ID)["r_rounds"].([]any)[0].(map[string]any) }
	if row()["phone"] != "081-555" {
		t.Fatal(js(row()))
	}
	_, err = k.s.SetConsent(k.ctx, fundAnn, "", "news", false)
	k.ok(err)
	if row()["phone"] != nil || row()["spent"] != 5.0 {
		t.Fatalf("after the consent was taken back: %s", js(row()))
	}
	_, err = k.s.SetConsent(k.ctx, fundAnn, "", "news", true)
	k.ok(err)
	if row()["phone"] != "081-555" {
		t.Fatalf("not given back: %s", js(row()))
	}
}

// A step can go to a role that only the app has. It is offered by its name,
// and nobody is told that the role has no people before the app gives it.
func TestRolesOfTheAppAreChoices(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	v := k.draft("p", flow(`<userTask id="a" cm:role="judge"/>`), nil)
	empty := func() bool {
		t.Helper()
		ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
		k.ok(err)
		return slices.ContainsFunc(ps, func(p app.Problem) bool { return p.Code == "role-empty" })
	}
	if !empty() {
		t.Fatal("a role nobody knows is not told")
	}
	a, err := k.s.CreateApp(k.ctx, designer, "court", store.Text{Th: "ศาล"})
	k.ok(err)
	c := a.Draft
	c.Roles = []store.AppRole{{Key: "judge", Name: store.Text{Th: "ผู้ตัดสิน"}, Roles: []string{"clerk"}}}
	c.Parts = []store.AppPart{{Process: "p", VersionID: v.ID}}
	_, err = k.s.SaveApp(k.ctx, designer, "court", app.AppEdit{Rev: a.Rev, Draft: &c, Access: &store.AppAccess{Roles: []string{"clerk"}}})
	k.ok(err)
	if empty() {
		t.Fatal("told that nobody has a role the app gives")
	}
	rs, err := k.s.DoersOf(k.ctx, designer, v.ID)
	k.ok(err)
	if len(rs) == 0 || rs[0].Key != "judge" || rs[0].Name != "ผู้ตัดสิน" || rs[0].People != 1 || !rs[0].Apps[0].Part {
		t.Fatalf("%s", js(rs))
	}
	if _, err := k.s.DoersOf(k.ctx, app.Actor{ID: "ann", Roles: []string{"clerk"}}, v.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("anybody reads who has which role: %v", err)
	}
}

// What a letter is headed with: the name on the look of the organisation.
func TestLetterIsHeadedByTheOffice(t *testing.T) {
	k, v := fund(t)
	_, err := k.s.SaveTheme(k.ctx, sysAdmin, &store.Theme{Org: "กรมตัวอย่าง"})
	k.ok(err)
	publish(t, k.s, k.ctx, v.ID)
	c := k.toHead()
	k.ok(k.do(fundDir, c.ID, "head", map[string]any{"head_approved": true}))
	ls, err := k.s.Letters(k.ctx, fundOff, c.ID)
	k.ok(err)
	l, err := k.s.Letter(k.ctx, fundOff, c.ID, ls.Issued[0].ID)
	k.ok(err)
	if l.Office != "กรมตัวอย่าง" {
		t.Fatalf("headed by %q", l.Office)
	}
}
