package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Whoever has no tab for the points reads them nowhere on the case: not in its
// data, its history, on paper or beside the next step.
func TestPointsStayAwayWithTheirTab(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "a": {"board"}, "b": {"board"}, "rea": {"reader"}})
	k.form("say", `[{"key":"remark","label":"Remark","type":"textarea"}]`)
	l := &app.Lifecycle{Stages: []store.LCStage{
		{Key: "in", Name: "In", Kind: "primary", Steps: []store.LCStep{{Key: "ask", Name: "Ask", Kind: "task", Role: "clerk"},
			{Key: "rate", Name: "Rate", Kind: "approval", Form: "say", Group: &engine.Panel{Kind: "score", Role: "board", SeenBy: []string{"reader"},
				ScoreRules: engine.ScoreRules{Scale: 5, Pass: 50, ScoreField: "points", Criteria: []engine.Criterion{{Key: "need", Name: "Need", Weight: 100}}}}}}},
		{Key: "do", Name: "Do", Kind: "primary", Steps: []store.LCStep{{Key: "carry", Name: "Carry out", Kind: "task", Role: "reader"}}},
	}}
	k.ok(second(k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "rate", Name: "Rate"})))
	xml, m, binds, err := app.GenerateBPMN("rate", "Rate", l)
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, designer, "rate", xml, "", 0)
	k.ok(err)
	m.Data = []store.DataField{{Key: "points", Label: "Points", Type: "number"}}
	m.Tabs = []store.CaseTab{{Key: "page"}, {Key: "scores", Roles: []string{"board"}}}
	k.ok(second(k.s.PutModel(k.ctx, designer, v.ID, m)))
	k.ok(k.s.PutBindings(k.ctx, designer, v.ID, binds))
	publish(t, k.s, k.ctx, v.ID)

	ann, a, rea := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "a", Roles: []string{"board"}}, app.Actor{ID: "rea", Roles: []string{"reader"}}
	c := k.start(ann, "rate", nil)
	k.must(ann, c.ID, "ask", nil)
	for _, w := range k.work(c.ID, "rate") {
		k.ok(second(k.s.Complete(k.ctx, app.Actor{ID: w.Assignee, Roles: []string{"board"}}, w.ID, map[string]any{engine.ScoresKey: map[string]any{"need": 4.0}, "remark": "remark of " + w.Assignee})))
	}
	page := func(by app.Actor) (map[string]any, string, int) {
		t.Helper()
		x := k.get(c.ID)
		vars, fv := k.s.RedactVars(k.ctx, by, x, x.Instance.Vars, "")
		if by.ID == "rea" && vars["rate_answers"] == nil {
			t.Fatal("the reader is not one who reads everything by the step alone")
		}
		vars, fv = k.s.PointsAway(k.ctx, by, x, vars, fv)
		return vars, js(k.s.CaseAudit(k.ctx, by, x, fv, 100)), len(k.s.CaseScores(k.ctx, by, x, fv))
	}
	leaks := func(where, said string) {
		t.Helper()
		if strings.Contains(said, "rate_answers") || strings.Contains(said, "remark of") || strings.Contains(said, `"need":4`) {
			t.Errorf("%s tells the points: %s", where, said)
		}
	}
	vars, trail, n := page(rea)
	leaks("the data", js(vars))
	leaks("the history", trail)
	if n != 0 {
		t.Error("the scores are there")
	}
	if vars["points"] != 80.0 {
		t.Error("the field that keeps the score has rights of its own", vars["points"])
	}
	p, err := k.s.CasePrint(k.ctx, rea, c.ID)
	k.ok(err)
	leaks("the print", js(p))
	if len(p.Scores) != 0 || p.Vars["points"] != 80.0 {
		t.Error("the print", js(p))
	}
	next := k.one(c.ID, "carry")
	if _, g := k.s.WorkExtras(k.ctx, rea, next, k.get(c.ID), nil); g != nil {
		t.Error("the next step shows the points", js(g))
	}

	// whose tab it is reads them as before
	if vars, _, n = page(a); vars["rate_answersScore"] != 80.0 || n != 1 {
		t.Error("a member", js(vars), n)
	}
	if p, err = k.s.CasePrint(k.ctx, a, c.ID); err != nil || len(p.Scores) != 1 {
		t.Error("the print of a member", err, js(p))
	}
	if _, g := k.s.WorkExtras(k.ctx, a, next, k.get(c.ID), nil); g == nil || g.Score == nil {
		t.Error("a member beside the next step", js(g))
	}
	if x := k.get(c.ID); len(x.Instance.Vars["rate_answers"].([]any)) != 2 {
		t.Fatal("the case lost its points")
	}
}

// unread counts what a person has not read yet about a piece of work.
func (w *wm) unread(user, kind, workID string) (n int) {
	ns, _ := w.s.S.ListNotifications(w.ctx, user, 100)
	for _, x := range ns {
		if !x.Read && x.Kind == kind && x.Link == "/work/"+workID {
			n++
		}
	}
	return n
}

func (w *wm) has(t *testing.T, workID, kind string, u1, u2, u3 int) {
	t.Helper()
	if a, b, c := w.unread("u1", kind, workID), w.unread("u2", kind, workID), w.unread("u3", kind, workID); a != u1 || b != u2 || c != u3 {
		t.Fatalf("%s: %d %d %d, not %d %d %d", kind, a, b, c, u1, u2, u3)
	}
}

func TestNoticesFollowTheWork(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	head, u3 := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}, app.Actor{ID: "u3", Roles: []string{"clerk"}}
	one := w.start(t).ID
	w.has(t, one, "queue", 1, 1, 1)
	ok(second(w.s.Reassign(w.ctx, head, one, "u1", "")))
	w.has(t, one, "assigned", 1, 0, 0)
	// the former holder is told no more, the new one is
	ok(second(w.s.Reassign(w.ctx, head, one, "u2", "")))
	w.has(t, one, "assigned", 0, 1, 0)
	ok(second(w.s.Bulk(w.ctx, head, []string{one}, "reassign", "u1", 0)))
	w.has(t, one, "assigned", 1, 0, 0)
	ok(second(w.s.TakeOver(w.ctx, u3, one)))
	w.has(t, one, "assigned", 0, 0, 0)
	w.has(t, one, "queue", 0, 0, 0)
	if w.unread("u1", "taken", one) != 1 {
		t.Fatal("the former holder does not learn who has it")
	}
	// given back: it waits again, and the others learn of it
	ok(second(w.s.Release(w.ctx, u3, one)))
	w.has(t, one, "queue", 1, 1, 0)
	ok(second(w.s.Bulk(w.ctx, head, []string{one}, "urgency", "", 5)))
	w.has(t, one, "queue", 1, 1, 0)
	ok(second(w.s.Claim(w.ctx, u3, one)))
	w.has(t, one, "queue", 0, 0, 0)
	ok(second(w.s.Reassign(w.ctx, head, one, "", "clerk")))
	w.has(t, one, "queue", 1, 1, 1)

	// another queue: those who left it out of sight are told no more
	two := w.start(t).ID
	ok(second(w.s.Bulk(w.ctx, head, []string{two}, "transfer", "triage", 0)))
	w.has(t, two, "queue", 1, 1, 0)
	ok(second(w.s.Reassign(w.ctx, head, two, "", "clerk")))
	w.has(t, two, "queue", 1, 1, 1)
	if x, _ := w.s.S.GetWork(w.ctx, two); x.Queue != "" {
		t.Fatal("it is still in the queue it left", x.Queue)
	}

	// picked out of a queue for one person: given back, everybody with the role may take it
	w = wmSetup(t, store.Binding{Route: &store.Routing{Mode: "workload", Queue: "triage"}})
	three := w.start(t)
	w.has(t, three.ID, "assigned", 1, 0, 0)
	ok(second(w.s.Release(w.ctx, app.Actor{ID: "u1", Roles: []string{"clerk"}}, three.ID)))
	w.has(t, three.ID, "assigned", 0, 0, 0)
	w.has(t, three.ID, "queue", 0, 1, 1)
}

func TestNoticesOfADeadlineFollowTheWork(t *testing.T) {
	late := func(b store.Binding) (*wm, string) {
		t.Helper()
		b.SLA = "P1D"
		w := wmSetup(t, b)
		wk := w.start(t).ID
		*w.now = w.now.Add(25 * time.Hour)
		if _, err := w.s.RunSLA(w.ctx); err != nil {
			t.Fatal(err)
		}
		return w, wk
	}
	w, wk := late(store.Binding{Escalate: []store.Escalation{{At: "deadline", Do: "reassign", Target: "u2"}}})
	w.has(t, wk, "queue", 0, 0, 0)
	w.has(t, wk, "assigned", 0, 1, 0)

	w, wk = late(store.Binding{Route: &store.Routing{Mode: "user", User: "u1"}, Escalate: []store.Escalation{{At: "deadline", Do: "queue", Target: "triage"}}})
	w.has(t, wk, "assigned", 0, 0, 0)
	w.has(t, wk, "queue", 1, 1, 0)

	// done: that it was late is nobody's worry any more
	w, wk = late(store.Binding{Route: &store.Routing{Mode: "user", User: "u1"}})
	w.has(t, wk, "escalated", 1, 0, 0)
	if w.unread("boss", "escalated", wk) != 1 {
		t.Fatal("the supervisor was not told")
	}
	if _, err := w.s.Complete(w.ctx, app.Actor{ID: "u1", Roles: []string{"clerk"}}, wk, nil); err != nil {
		t.Fatal(err)
	}
	w.has(t, wk, "escalated", 0, 0, 0)
	if w.unread("boss", "escalated", wk) != 0 {
		t.Fatal("work that is done is still late")
	}
}

// A case given up lies in the closing stage and did not come to it.
func TestCancelledCaseIsNotToldAsFinished(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}, "boss": {"chief"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	k.publish("pay", payFlow, payModel(
		store.Notice{Key: "good", When: "stage", Stage: "yes", To: []store.NoticeTo{{Kind: "role", Value: "chief"}}, Subject: th("granted")},
		store.Notice{Key: "over", When: "closed", To: []store.NoticeTo{{Kind: "role", Value: "chief"}}, Subject: th("over")}))
	c := k.start(clerk, "pay", nil).ID
	k.ok(second(k.s.Cancel(k.ctx, sysAdmin, c, "by mistake")))
	if x := k.get(c); x.Stage != "yes" {
		t.Fatal("the case does not lie in the closing stage", x.Stage)
	}
	if x := k.told("boss", "notice"); len(x) != 1 || x[0].Title != "over" {
		t.Fatal(js(x))
	}
	if x := k.told("c1", "result"); len(x) != 1 || strings.Contains(x[0].Title, "Granted") || !strings.Contains(x[0].Title, "ยุติเรื่องแล้ว") {
		t.Fatal(js(x))
	}
	// one that is finished tells both
	c = k.start(clerk, "pay", nil).ID
	k.must(clerk, c, "ask", nil)
	k.must(officer, c, "look", map[string]any{"look_approved": true})
	if x := k.told("boss", "notice"); len(x) != 3 {
		t.Fatal(js(x))
	}
}

// A new version that only cuts the stages another way: nothing happened in a
// running case, so nobody is told and its stage does not start again.
func TestMovedCaseKeepsTheTimeOfItsStage(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}, "boss": {"chief"}})
	day := func(d int) time.Time { return time.Date(2026, 5, 4+d, 9, 0, 0, 0, time.UTC) }
	now := day(0)
	k.s.Now = func() time.Time { return now }
	k.s.E.Now = k.s.Now
	u, err := k.s.S.GetUser(k.ctx, "boss")
	k.ok(err)
	u.Email = "boss@example.test"
	k.ok(k.s.S.PutUser(k.ctx, u))
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	v1 := k.publish("pay", payFlow, payModel())
	a, b := k.start(clerk, "pay", nil).ID, k.start(clerk, "pay", nil).ID
	now = day(1)
	k.must(clerk, a, "ask", nil)

	chief := []store.NoticeTo{{Kind: "role", Value: "chief"}}
	m := payModel(store.Notice{Key: "asked", When: "stage", Stage: "asking", To: chief, Mail: true, Subject: th("asking")},
		store.Notice{Key: "checked", When: "stage", Stage: "check", To: chief, Mail: true, Subject: th("to check")})
	m.Stages = append([]store.Stage{{Key: "asking", Name: "Asking", Kind: "primary", Steps: []string{"ask"}}, {Key: "check", Name: "Check", Kind: "primary", Steps: []string{"look"}, SLA: "P10D"}}, m.Stages[1:]...)
	v2 := k.publish("pay", payFlow+" ", m)
	now = day(5)
	res, err := k.s.Migrate(k.ctx, sysAdmin, app.MigrationRequest{From: v1.ID, To: v2.ID})
	if err != nil || res.OK != 2 {
		t.Fatal(err, js(res))
	}
	mails := func() int {
		ms, err := k.s.S.ListOutbox(k.ctx, "email", "", 100)
		k.ok(err)
		return len(ms)
	}
	if x := k.told("boss", "notice"); len(x) != 0 || mails() != 0 {
		t.Fatal("told of a move in which nothing happened", js(x), mails())
	}
	// it came to the check on the first day: the stage before ended then
	x := k.get(a)
	if h := x.StageHistory; x.Stage != "check" || len(h) != 2 || h[0].Left == nil || !h[0].Left.Equal(day(1)) || h[1].Stage != "check" || !h[1].At.Equal(day(1)) || h[1].Left != nil {
		t.Fatal(x.Stage, js(h))
	}
	stages, _, _ := k.s.CaseOverview(k.ctx, sysAdmin, x)
	due := false
	for _, s := range stages {
		due = due || s.Key == "check" && s.DueAt != nil && s.DueAt.Equal(day(11))
	}
	if !due {
		t.Fatal("the deadline of the stage began again", js(stages))
	}
	// the stage it began in only has another key
	x = k.get(b)
	if h := x.StageHistory; x.Stage != "asking" || len(h) != 1 || h[0].Stage != "asking" || !h[0].At.Equal(day(0)) {
		t.Fatal(x.Stage, js(h))
	}
	// from here on it is told as ever
	k.must(clerk, b, "ask", nil)
	if x := k.told("boss", "notice"); len(x) != 1 || x[0].Title != "to check" || mails() != 1 {
		t.Fatal(js(x), mails())
	}
}
