package app_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func TestScoring(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "a": {"board"}, "b": {"board"}, "d": {"board"}, "sec": {"secretary"}, "boss": {"chief"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	k.form("say", `[{"key":"remark","label":"Remark","type":"textarea"}]`)
	two, cond := 2.0, 50.0
	l := &app.Lifecycle{Stages: []store.LCStage{
		{Key: "in", Name: "Request", Kind: "primary", Steps: []store.LCStep{{Key: "ask", Name: "Ask", Kind: "task", Role: "clerk", Form: "grant"},
			{Key: "rate", Name: "Rate", Kind: "approval", Form: "say", OnReject: "ask", SendBack: "ask", Group: &engine.Panel{Kind: "score", Role: "board", ScoreRules: engine.ScoreRules{Scale: 5, Pass: 70, Cond: &cond, Quorum: 2, Chair: "secretary",
				Conditions: "Go, but", ScoreField: "points", OutcomeField: "verdict", Criteria: []engine.Criterion{{Key: "need", Name: "Need", Weight: 60}, {Key: "cost", Name: "Cost", Weight: 40, Min: &two}}}}}}},
		{Key: "do", Name: "Do", Kind: "primary", Steps: []store.LCStep{{Key: "carry", Name: "Carry out", Kind: "task", Role: "chief"}}},
	}}
	_, err := k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "rate", Name: "Rate"})
	k.ok(err)
	xml, m, binds, err := app.GenerateBPMN("rate", "Rate", l)
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, designer, "rate", xml, "", 0)
	k.ok(err)
	m.Data = []store.DataField{{Key: "title", Label: "Title", Type: "text"}, {Key: "points", Label: "Points", Type: "number"}, {Key: "verdict", Label: "Verdict", Type: "text"}}
	_, err = k.s.PutModel(k.ctx, designer, v.ID, m)
	k.ok(err)
	k.ok(k.s.PutBindings(k.ctx, designer, v.ID, binds))
	publish(t, k.s, k.ctx, v.ID)

	who := func(id, role string) app.Actor { return app.Actor{ID: id, Roles: []string{role}} }
	of := func(caseID, user string) *store.Work {
		t.Helper()
		ws, err := k.s.S.ListWork(k.ctx, store.WorkFilter{CaseID: caseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
		k.ok(err)
		for _, w := range ws {
			if w.Node == "rate" && w.Assignee == user {
				return w
			}
		}
		return nil
	}
	give := func(caseID, user string, need, cost float64) error {
		t.Helper()
		_, err := k.s.Complete(k.ctx, who(user, "board"), of(caseID, user).ID, map[string]any{engine.ScoresKey: map[string]any{"need": need, "cost": cost}, "remark": "remark of " + user})
		return err
	}
	c := k.start(clerk, "rate", nil).ID
	k.must(clerk, c, "ask", map[string]any{"title": "Servers"})
	w := of(c, "a")
	if w == nil || w.Decision != "" || w.FormKey != "say" {
		t.Fatalf("%+v", w)
	}
	for what, x := range map[string]any{"none": nil, "one criterion": map[string]any{"need": 1.0}, "too many points": map[string]any{"need": 9.0, "cost": 1.0}} {
		if _, err := k.s.Complete(k.ctx, who("a", "board"), w.ID, map[string]any{engine.ScoresKey: x}); !errors.Is(err, app.ErrInvalid) {
			t.Error("taken: ", what, err)
		}
	}
	k.ok(give(c, "a", 5, 5)) // 100
	if of(c, "") != nil {
		t.Fatal("the secretary was asked before enough people answered")
	}
	// a member learns how many answered and nothing else
	shown := func(user, role string, w *store.Work) (*app.GroupState, string) {
		t.Helper()
		x := k.get(c)
		vars, fv := k.s.RedactVars(k.ctx, who(user, role), x, x.Instance.Vars, "")
		_, g := k.s.WorkExtras(k.ctx, who(user, role), w, x, fv.Hidden)
		raw, _ := json.Marshal([]any{g, vars, k.s.CaseAudit(k.ctx, who(user, role), x, fv, 100), k.s.CaseScores(k.ctx, who(user, role), x, fv)})
		return g, string(raw)
	}
	g, all := shown("b", "board", of(c, "b"))
	if g.Answered != 1 || g.Total != 3 || g.Score == nil || len(g.Score.Criteria) != 2 || g.Score.Tally != nil || strings.Contains(all, "remark of a") || strings.Contains(all, `"need":5`) {
		t.Fatal(all)
	}
	k.ok(give(c, "b", 3, 1)) // 44, the average of the cost is 3
	chair := of(c, "")
	if chair == nil || chair.Role != "secretary" || chair.FormKey != "" || of(c, "d") == nil {
		t.Fatalf("%+v", chair)
	}
	g, all = shown("sec", "secretary", chair)
	if !g.Score.Chair || g.Score.Tally.Score != (engine.Spread{Average: 72, Low: 44, High: 100, Around: 28}) || g.Score.Tally.Outcome != "pass" || len(g.Score.Rows) != 2 || !strings.Contains(all, "remark of a") {
		t.Fatal(all)
	}
	if _, err := k.s.Complete(k.ctx, who("d", "board"), chair.ID, map[string]any{engine.OutcomeKey: "pass"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("a member confirmed the outcome", err)
	}
	sec := who("sec", "secretary")
	for what, x := range map[string]map[string]any{"nothing": {}, "something else": {engine.OutcomeKey: "maybe"}, "a change without a reason": {engine.OutcomeKey: "conditions"}} {
		if _, err := k.s.Complete(k.ctx, sec, chair.ID, x); !errors.Is(err, app.ErrInvalid) {
			t.Error("taken: ", what, err)
		}
	}
	_, err = k.s.Complete(k.ctx, sec, chair.ID, map[string]any{engine.OutcomeKey: "conditions", engine.WhyKey: "the price is not firm"})
	k.ok(err)
	x := k.get(c)
	if x.Instance.Vars["points"] != 72.0 || x.Instance.Vars["verdict"] != "Go, but" || x.Instance.Vars["rate_answersOutcome"] != "conditions" || of(c, "d") != nil {
		t.Fatal(x.Instance.Vars)
	}
	// who works on the case after it reads the sum, not who gave what
	carry := k.one(c, "carry")
	g, all = shown("boss", "chief", carry)
	if g == nil || !g.Done || g.Score.View != "result" || g.Score.Result != "conditions" || g.Score.Why == "" || g.Score.By != "sec" || g.Score.Tally.Score.Average != 72 || len(g.Score.Rows) != 0 || strings.Contains(all, "remark of") || strings.Contains(all, `"need":5`) {
		t.Fatal(all)
	}
	// a member reads their own beside it, the chair everything
	g, all = shown("a", "board", carry)
	if g.Score.View != "own" || len(g.Score.Rows) != 1 || g.Score.Rows[0].Total != 100 || !strings.Contains(all, "remark of a") || strings.Contains(all, "remark of b") {
		t.Fatal(all)
	}
	if g, all = shown("sec", "secretary", carry); g.Score.View != "all" || len(g.Score.Rows) != 2 {
		t.Fatal(all)
	}
	// who opened the case is told nothing: not in the page, the history or a list
	g, all = shown("c1", "clerk", carry)
	if g != nil || strings.Contains(all, "remark of") || strings.Contains(all, `":72`) || strings.Contains(all, "Go, but") || strings.Contains(all, "not firm") {
		t.Fatal(all)
	}
	see := k.s.Viewer(who("c1", "clerk"))
	if see.Field(k.ctx, x, "points") != nil || see.Field(k.ctx, x, "rate_answers") != nil || see.Card(k.ctx, x).Instance.Vars["points"] != nil || see.Card(k.ctx, x).Instance.Vars["rate_answers"] != nil {
		t.Fatal("a list tells who opened the case the points")
	}
	if see.Field(k.ctx, x, "title") != "Servers" {
		t.Fatal("more is hidden than the points")
	}

	// below the marks: it goes the way of a refusal
	c = k.start(clerk, "rate", nil).ID
	k.must(clerk, c, "ask", map[string]any{"title": "Cars"})
	k.ok(give(c, "a", 5, 1))
	k.ok(give(c, "b", 5, 1))
	_, err = k.s.Complete(k.ctx, sec, of(c, "").ID, map[string]any{engine.OutcomeKey: "fail"})
	k.ok(err)
	k.one(c, "ask")
}

// A committee whose members read each other once they have answered, and a
// chair who writes down the meeting beside the outcome.
func TestScoringOpenAfterTheOwn(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "a": {"board"}, "b": {"board"}, "d": {"board"}, "sec": {"secretary"}, "col": {"clerk"}, "top": {"clerk"}})
	k.ok(k.s.S.PutOrg(k.ctx, &store.Organization{Code: "min", Name: "Ministry", Active: true}))
	k.ok(k.s.S.PutOrg(k.ctx, &store.Organization{Code: "ag", Name: "Agency", Active: true, Parent: "min"}))
	for id, org := range map[string]string{"c1": "ag", "col": "ag", "top": "min", "a": "hq"} {
		u, _ := k.s.S.GetUser(k.ctx, id)
		u.Organization = org
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	k.form("say", `[{"key":"view","label":"Opinion","type":"radio","required":true,"options":[{"value":"p","label":"Pass it"},{"value":"n","label":"Turn it down"}]},{"key":"advice","label":"Advice","type":"textarea"},{"key":"sum","label":"Sum","type":"money"},{"key":"near","label":"Conflict","type":"checkbox"},{"key":"day","label":"Day","type":"date"}]`)
	k.form("minutes", `[{"key":"meeting","label":"Meeting","type":"text","required":true}]`)
	k.form("fin", `[{"key":"res","label":"Result","type":"text","first":"case.data:result","readOnly":true}]`)
	if _, err := k.s.PutForm(k.ctx, designer, store.Form{Key: "x", Name: "x", Schema: map[string]any{"fields": []any{map[string]any{"key": "a", "label": "A", "type": "text", "first": "case.data:"}}}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("a first value from nowhere was taken", err)
	}
	two := 2.0
	pn := &engine.Panel{Kind: "score", Role: "board", After: true, TellRequester: true, ChairForm: "minutes", ScoreRules: engine.ScoreRules{Scale: 5, Low: 1, Look: "table", Pass: 70, Quorum: 2, Chair: "secretary",
		ScoreField: "points", OutcomeField: "result", OutcomeAs: map[string]string{"pass": "ok"}, Criteria: []engine.Criterion{{Key: "need", Name: "Need", Weight: 60}, {Key: "cost", Name: "Cost", Weight: 40, Min: &two}}}}
	l := &app.Lifecycle{Stages: []store.LCStage{
		{Key: "in", Name: "Request", Kind: "primary", Steps: []store.LCStep{{Key: "ask", Name: "Ask", Kind: "task", Role: "clerk", Form: "grant"}, {Key: "rate", Name: "Rate", Kind: "task", Form: "say", Group: pn}}},
		{Key: "do", Name: "Do", Kind: "primary", Steps: []store.LCStep{{Key: "carry", Name: "Carry out", Kind: "task", Role: "secretary", Form: "fin"}}},
	}}
	_, err := k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "rate", Name: "Rate"})
	k.ok(err)
	xml, m, binds, err := app.GenerateBPMN("rate", "Rate", l)
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, designer, "rate", xml, "", 0)
	k.ok(err)
	m.Data = []store.DataField{{Key: "title", Label: "Title", Type: "text"}, {Key: "points", Label: "Points", Type: "number"}, {Key: "meeting", Label: "Meeting", Type: "text"}, {Key: "result", Label: "Result", Type: "text"}, {Key: "res", Label: "Result", Type: "text"}}
	_, err = k.s.PutModel(k.ctx, designer, v.ID, m)
	k.ok(err)
	k.ok(k.s.PutBindings(k.ctx, designer, v.ID, binds))
	publish(t, k.s, k.ctx, v.ID)
	kept, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	if kept.FormRevs["minutes"] == 0 {
		t.Fatal("the form of the chair is not kept with the version")
	}

	who := func(id, role string) app.Actor { return app.Actor{ID: id, Roles: []string{role}} }
	c := k.start(clerk, "rate", nil).ID
	k.must(clerk, c, "ask", map[string]any{"title": "Servers"})
	of := func(user string) *store.Work {
		ws, err := k.s.S.ListWork(k.ctx, store.WorkFilter{CaseID: c, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
		k.ok(err)
		for _, w := range ws {
			if w.Node == "rate" && w.Assignee == user {
				return w
			}
		}
		return nil
	}
	give := func(user string, need float64, view, advice string) error {
		_, err := k.s.Complete(k.ctx, who(user, "board"), of(user).ID, map[string]any{engine.ScoresKey: map[string]any{"need": need, "cost": 3.0}, "view": view, "advice": advice, "sum": 1200.0, "near": true, "day": "2026-12-01"})
		return err
	}
	seen := func(user, role string) *app.GroupState {
		t.Helper()
		x := k.get(c)
		vars, fv := k.s.RedactVars(k.ctx, who(user, role), x, x.Instance.Vars, "")
		if vars["rate_answers"] != nil && of("d") != nil {
			t.Fatalf("%s reads the answers in the data of the case while others still answer", user)
		}
		gs := k.s.CaseScores(k.ctx, who(user, role), x, fv)
		if len(gs) == 0 {
			return nil
		}
		return gs[0]
	}
	first := of("a")
	if err := give("a", 0, "p", ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("points below the least were taken", err)
	}
	k.ok(give("a", 5, "p", "well made"))
	if _, err := k.s.Complete(k.ctx, who("a", "board"), first.ID, map[string]any{engine.ScoresKey: map[string]any{"need": 1.0, "cost": 1.0}, "view": "n"}); err == nil {
		t.Fatal("points were changed after they were sent")
	}
	// who has answered reads the group, who has not only counts it
	g := seen("a", "board")
	if g == nil || g.Done || g.Answered != 1 || g.Total != 3 || g.Score.Tally == nil || len(g.Score.Rows) != 1 || len(g.Score.Waiting) != 2 || g.Score.Result != "" {
		t.Fatalf("%+v", g)
	}
	if s := g.Score.Rows[0].Said; len(s) != 5 || s[0].Label != "Opinion" || s[0].Text != "Pass it" || s[1].Text != "well made" || s[2].Text != "1,200" || s[3].Text != "ใช่" || s[4].Text != "1 ธ.ค. 2569" {
		t.Fatalf("%+v", s)
	}
	if g = seen("b", "board"); g == nil || g.Answered != 1 || g.Score.Tally != nil || len(g.Score.Rows)+len(g.Score.Waiting) != 0 {
		t.Fatalf("a member reads the others before answering: %+v", g)
	}
	if seen("col", "clerk") != nil || seen("sec", "secretary") != nil && seen("sec", "secretary").Score.Tally != nil {
		t.Fatal("told before it is over")
	}
	// the lists of a member: what still waits for them, and what they answered
	cases := func(user string, v store.WorkView) *app.ListAnswer {
		t.Helper()
		v.Columns = store.Cols("title", "myPoints")
		x, err := k.s.CaseTable(k.ctx, who(user, "board"), app.ListAsk{WorkView: v})
		k.ok(err)
		return x
	}
	if x := cases("a", store.WorkView{Answered: "me"}); x.Total != 1 || x.Rows[0].Cells[1] != 84.0 {
		t.Fatalf("%+v", x.Rows)
	}
	if x := cases("b", store.WorkView{Answered: "me"}); x.Total != 0 {
		t.Fatalf("%+v", x.Rows)
	}
	if x := cases("b", store.WorkView{Scope: "held"}); x.Total != 1 || x.Rows[0].Cells[1] != nil {
		t.Fatalf("%+v", x.Rows)
	}
	if x := cases("a", store.WorkView{Scope: "held"}); x.Total != 0 {
		t.Fatalf("%+v", x.Rows)
	}
	k.ok(give("b", 3, "n", "too dear"))
	if g = seen("sec", "secretary"); g == nil || g.Score.Tally == nil || len(g.Score.Rows) != 2 {
		t.Fatalf("the chair was asked and cannot read: %+v", g)
	}
	// the chair hands in the form of the chair, not that of the members
	chair := of("")
	if chair == nil || chair.FormKey != "minutes" {
		t.Fatalf("%+v", chair)
	}
	sec := who("sec", "secretary")
	if _, err := k.s.Complete(k.ctx, sec, chair.ID, map[string]any{engine.OutcomeKey: "pass"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("no meeting was asked for", err)
	}
	_, err = k.s.Complete(k.ctx, sec, chair.ID, map[string]any{engine.OutcomeKey: "pass", "meeting": "1/2570"})
	k.ok(err)
	x := k.get(c)
	if x.Instance.Vars["meeting"] != "1/2570" || x.Instance.Vars["rate_answersOutcome"] != "pass" || x.Instance.Vars["view"] != nil || x.Instance.Vars[engine.OutcomeKey] != nil {
		t.Fatal(x.Instance.Vars)
	}
	// afterwards: members read all, the agency only how it ended
	if g = seen("b", "board"); g == nil || !g.Done || g.Score.View != "all" || len(g.Score.Rows) != 2 {
		t.Fatalf("%+v", g)
	}
	for _, id := range []string{"c1", "col", "top"} {
		g = seen(id, "clerk")
		raw, _ := json.Marshal(g)
		if g == nil || g.Score.Result != "pass" || len(g.Score.Rows) != 0 || len(g.Score.Criteria) != 0 || strings.Contains(string(raw), "dear") {
			t.Fatal(id, string(raw))
		}
	}
	// a later step starts with what the group came to
	k.must(sec, c, "carry", nil)
	if x = k.get(c); x.Instance.Vars["result"] != "ok" || x.Instance.Vars["res"] != "ok" {
		t.Fatal(x.Instance.Vars)
	}
	p, err := k.s.CasePrint(k.ctx, sysAdmin, c)
	k.ok(err)
	if len(p.Forms) != 3 || p.Forms[1].Name != "minutes" {
		t.Fatalf("%+v", p.Forms)
	}
}
