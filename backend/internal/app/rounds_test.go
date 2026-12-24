package app_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const askFlow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/>
<userTask id="fill" name="Fill in" cm:assignee="${initiator}"/><userTask id="check" name="Check" cm:role="clerk" cm:sendBack="fill"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="fill"/><sequenceFlow id="2" sourceRef="fill" targetRef="check"/><sequenceFlow id="3" sourceRef="check" targetRef="e"/></process></definitions>`

func TestRoundsOfACaseType(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	s, ctx := w.s, w.ctx
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "ask", askFlow, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	who := func(id, org string) app.Actor {
		s.S.PutUser(ctx, &store.UserProfile{ID: id, Roles: []string{"clerk"}, Active: true, Organization: org})
		return app.Actor{ID: id, Roles: []string{"clerk"}}
	}
	a, b, late := who("a", "X"), who("b", "Y"), who("late", "Z")
	at := func(d int) time.Time { return time.Date(2026, 11, d, 9, 0, 0, 0, time.UTC) }
	send := at(25)
	plan := app.RoundPlan{On: true, Days: 3, Roles: []string{"clerk"}, Message: "Come back in November",
		Rounds: []app.Round{{Name: "Requests 2028", FiscalYear: 2028, From: at(10), To: at(20), LastSend: &send,
			Except: []app.RoundExcept{{Org: "Y", Until: at(22)}, {User: "late", Until: at(28)}}}}}
	if _, err := s.SaveRounds(ctx, designer, "ask", plan); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("only an administrator changes rounds", err)
	}
	bad := plan
	bad.Rounds = []app.Round{{Name: "Turned round", From: at(20), To: at(10)}}
	if _, err := s.SaveRounds(ctx, sysAdmin, "ask", bad); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	p, err := s.SaveRounds(ctx, sysAdmin, "ask", plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveRounds(ctx, sysAdmin, "ask", plan); !errors.Is(err, app.ErrConflict) {
		t.Fatal("an old copy was saved over a newer one", err)
	}
	open := func(by app.Actor, in app.StartInput) (*store.Case, error) {
		in.ProcessKey = "ask"
		return s.StartCase(ctx, by, in)
	}
	refused := func(by app.Actor, in app.StartInput, why string) {
		t.Helper()
		if _, err := open(by, in); !errors.Is(err, app.ErrConflict) {
			t.Fatal(why, err)
		}
	}
	// before
	refused(a, app.StartInput{}, "opened before the round")
	refused(sysAdmin, app.StartInput{}, "an administrator is not outside the rounds")
	if st, _ := s.RoundsNow(ctx, a); st["ask"] == nil || len(st["ask"].Open) != 0 || !st["ask"].Opens.Equal(at(10)) || st["ask"].Message == "" {
		t.Fatalf("%+v", st["ask"])
	}
	if _, err := open(designer, app.StartInput{VersionID: v.ID, Test: true}); err != nil {
		t.Fatal("a trial does not wait for a round", err)
	}
	// during
	*w.now = at(12)
	if st, _ := s.RoundsNow(ctx, b); len(st["ask"].Open) != 1 || !st["ask"].Open[0].From.Equal(at(10)) || !st["ask"].Open[0].Until.Equal(at(22)) {
		t.Fatalf("a round is told with its days: %+v", st["ask"])
	}
	refused(a, app.StartInput{FiscalYear: 2027}, "another fiscal year")
	c, err := open(a, app.StartInput{})
	if err != nil || c.FiscalYear != 2028 || c.Round != p.Rounds[0].ID || !strings.Contains(c.Number, "-2028-") {
		t.Fatalf("%+v %v", c, err)
	}
	c2, err := open(a, app.StartInput{})
	if err != nil {
		t.Fatal(err)
	}
	// a sub-case opened by a person
	if _, err := open(a, app.StartInput{ParentID: c.ID}); err != nil {
		t.Fatal(err)
	}
	// after, with longer times for some
	*w.now = at(21)
	refused(a, app.StartInput{}, "opened after the round")
	refused(a, app.StartInput{ParentID: c.ID}, "a sub-case after the round")
	refused(a, app.StartInput{Round: p.Rounds[0].ID}, "a round chosen by hand")
	if _, err := open(b, app.StartInput{}); err != nil {
		t.Fatal("the organisation has longer", err)
	}
	*w.now = at(23)
	refused(b, app.StartInput{}, "after its own end")
	lc, err := open(late, app.StartInput{})
	if err != nil {
		t.Fatal(err)
	}
	// sending in
	if _, err := s.Complete(ctx, a, inbox(t, s, ctx, a, c.ID)[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	*w.now = at(26)
	w2 := inbox(t, s, ctx, a, c2.ID)[0]
	if _, err := s.Complete(ctx, a, w2.ID, nil); !errors.Is(err, app.ErrConflict) {
		t.Fatal("sent in after the last moment", err)
	}
	if _, err := s.Complete(ctx, late, inbox(t, s, ctx, late, lc.ID)[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	// what was sent back in time to be put right is not held up
	if _, err := s.SendBack(ctx, b, inbox(t, s, ctx, b, c.ID)[0].ID, "fill", "please add"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, a, inbox(t, s, ctx, a, c.ID)[0].ID, nil); err != nil {
		t.Fatal("a step sent back was held up", err)
	}
	// off again: at any time
	p.On = false
	if _, err := s.SaveRounds(ctx, sysAdmin, "ask", *p); err != nil {
		t.Fatal(err)
	}
	if _, err := open(a, app.StartInput{}); err != nil {
		t.Fatal(err)
	}
}

func TestRoundReminderOnce(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	s, ctx := w.s, w.ctx
	at := func(d int) time.Time { return time.Date(2026, 11, d, 9, 0, 0, 0, time.UTC) }
	p, err := s.SaveRounds(ctx, sysAdmin, "intake", app.RoundPlan{On: true, Days: 3, Roles: []string{"clerk"}, Rounds: []app.Round{{Name: "One", From: at(1), To: at(10)}}})
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		if _, err := s.RunSLA(ctx); err != nil {
			t.Fatal(err)
		}
		ns, _ := s.S.ListNotifications(ctx, "u1", 50)
		n := 0
		for _, x := range ns {
			if x.Kind == "round" {
				n++
			}
		}
		return n
	}
	if n := count(); n != 0 {
		t.Fatal("told too early", n)
	}
	*w.now = at(8)
	if n := count(); n != 1 {
		t.Fatal(n)
	}
	if n := count(); n != 1 {
		t.Fatal("told twice", n)
	}
	p.Rounds[0].To = at(9) // moved: told again
	if _, err := s.SaveRounds(ctx, sysAdmin, "intake", *p); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 2 {
		t.Fatal(n)
	}
	if ns, _ := s.S.ListNotifications(ctx, "boss", 50); len(ns) != 0 {
		t.Fatal("told somebody without the role")
	}
}

// The rounds count for the public too, and travel with the case type.
func TestRoundsInAppsAndFiles(t *testing.T) {
	ctx := app.WithLang(t.Context(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	publicApp(t, s, ctx)
	f, err := s.PublicForm(ctx, "front", "ask")
	if err != nil {
		t.Fatal(err)
	}
	owner := app.Actor{ID: "owner", Roles: []string{"clerk"}}
	s.S.PutUser(ctx, &store.UserProfile{ID: "owner", Roles: owner.Roles, Active: true})
	plan := app.RoundPlan{On: true, Rounds: []app.Round{{Name: "June", From: now.AddDate(0, 1, 0), To: now.AddDate(0, 2, 0), Except: []app.RoundExcept{{User: "owner", Until: now.AddDate(0, 3, 0)}}}}}
	if _, err := s.SaveRounds(ctx, owner, "ask", plan); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	a, _ := s.S.GetApp(ctx, "front")
	a.Team = append(a.Team, store.AppDuty{User: "owner", Duty: "owner"})
	if err := s.S.PutApp(ctx, a); err != nil {
		t.Fatal(err)
	}
	s.ForgetApps()
	if _, err := s.SaveRounds(ctx, owner, "ask", plan); err != nil {
		t.Fatal("the owner of the app", err)
	}
	if _, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "S", "agree": true}); !errors.Is(err, app.ErrConflict) {
		t.Fatal("a form opened before was still taken", err)
	}
	g, err := s.PublicForm(ctx, "front", "ask")
	if err != nil || g.Schema != nil || g.Ticket != "" || g.Round == nil || len(g.Round.Open) != 0 || g.Round.Opens == nil {
		t.Fatalf("%+v %v", g, err)
	}
	h, _ := s.PublicHome(ctx)
	if h.Services[0].Round == nil {
		t.Fatal("the list does not say it is closed")
	}
	vs, _ := s.S.ListVersions(ctx, "ask")
	data, name, err := s.ExportApp(ctx, "ask", vs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := importer.Parse(name, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s2 := app.New(newStore(t), nil, []byte("x"))
	if _, err := importer.Commit(ctx, s2, designer, b, name); err != nil {
		t.Fatal(err)
	}
	rs, err := s2.RoundPlans(ctx, sysAdmin)
	if err != nil || len(rs) != 1 || len(rs[0].Rounds) != 1 || rs[0].Rounds[0].Except != nil || !rs[0].On {
		t.Fatalf("%+v %v", rs, err)
	}
	now = now.AddDate(0, 1, 1)
	f, _ = s.PublicForm(ctx, "front", "ask")
	if _, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "S", "agree": true}); err != nil {
		t.Fatal(err)
	}
}
