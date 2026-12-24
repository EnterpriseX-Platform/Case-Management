package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestSettingOfReopening(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	_, err := r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"})
	must(t, err)
	v, _, err := r.s.CreateDraft(r.ctx, designer, "ask", askFlow, "", 0)
	must(t, err)
	if _, err := r.s.SaveReopen(r.ctx, boss, v.ID, nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	for _, x := range []struct {
		set   store.ReopenRules
		words string
	}{
		{store.ReopenRules{}, "choose at least one step the case can go on from"},
		{store.ReopenRules{Days: -1, Steps: []string{"check"}}, "choose between 0 and 3650 days"},
		{store.ReopenRules{Days: 3651, Steps: []string{"check"}}, "choose between 0 and 3650 days"},
		{store.ReopenRules{Steps: []string{"check", "e"}}, `the case cannot go on from "e": choose a step one person or a group does`},
	} {
		_, err := r.s.SaveReopen(r.ctx, designer, v.ID, &x.set)
		refusedAs(t, err, app.ErrInvalid, x.words)
		_, err = r.s.PutModel(r.ctx, designer, v.ID, &app.CaseModel{Reopen: &x.set})
		refusedAs(t, err, app.ErrInvalid, x.words)
	}
	v, err = r.s.SaveReopen(r.ctx, designer, v.ID, &store.ReopenRules{Steps: []string{"check"}})
	if err != nil || v.Model.Reopen == nil {
		t.Fatal(v, err)
	}
	if v, err = r.s.SaveReopen(r.ctx, designer, v.ID, nil); err != nil || v.Model.Reopen != nil {
		t.Fatal(v, err)
	}
}

func TestWhoMayOpenAClosedCaseAgainAndWhen(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	ann, u1 := r.ofUnit(t, "ann", "LAW", "clerk"), app.Actor{ID: "u1", Roles: []string{"clerk"}}
	old := r.ask(t, nil)
	c := r.asked(t, ann)
	done := func() {
		t.Helper()
		var err error
		c, err = r.s.Complete(r.ctx, u1, inbox(t, r.s, r.ctx, u1, c.ID)[0].ID, nil)
		must(t, err)
	}
	done()
	_, err := r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "cases of this type are not opened again")

	// the rule of a version published later counts for cases that are closed
	v, err := r.s.Clone(r.ctx, designer, old.ID, 0)
	must(t, err)
	_, err = r.s.SaveReopen(r.ctx, designer, v.ID, &store.ReopenRules{Days: 2, Steps: []string{"check"}})
	must(t, err)
	publish(t, r.s, r.ctx, v.ID)
	p, err := r.s.Reopening(r.ctx, boss, c.ID)
	if err != nil || !p.May || p.Why != "" || len(p.Steps) != 1 || p.Steps[0].Node != "check" || p.Steps[0].Name != "Check" || p.Until == nil {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err = r.s.Reopening(r.ctx, u1, c.ID); err != nil || p.May || p.Why != "" || len(p.Steps) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if !r.s.CanDo(r.ctx, boss, c).Reopen || r.s.CanDo(r.ctx, u1, c).Reopen {
		t.Fatal("the button is for who manages the case")
	}
	if _, err := r.s.Reopen(r.ctx, u1, c.ID, "check", "a mistake"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "", "a mistake")
	refusedAs(t, err, app.ErrInvalid, "choose the step the case goes on from")
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "fill", "a mistake")
	refusedAs(t, err, app.ErrInvalid, "choose the step the case goes on from")
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", " ")
	refusedAs(t, err, app.ErrInvalid, "say why")

	// on a list of what is to be destroyed: not while it can still happen
	for _, x := range []struct {
		list, state, words string
	}{
		{"asked", "", "this case stands on a list of cases to destroy: that list has to be refused first"},
		{"running", "failed", "this case is being destroyed"},
		{"running", "held", ""},
		{"refused", "", ""},
	} {
		must(t, r.s.S.PutDoc(r.ctx, "destruction", "d1", app.Destruction{ID: "d1", Status: x.list, Cases: []app.DestroyCase{{ID: c.ID, State: x.state}}}))
		if p, err = r.s.Reopening(r.ctx, boss, c.ID); err != nil || p.Why != x.words || p.May != (x.words == "") {
			t.Fatalf("%+v: %+v %v", x, p, err)
		}
	}

	*r.now = r.now.Add(48 * time.Hour) // the second day after closing is the last one, whole
	if p, err = r.s.Reopening(r.ctx, boss, c.ID); err != nil || !p.May {
		t.Fatalf("%+v %v", p, err)
	}
	*r.now = r.now.Add(24 * time.Hour)
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "the time to open this case again has passed: it was 2 days")

	c = r.asked(t, ann)
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "is not closed")
	c, err = r.s.Cancel(r.ctx, boss, c.ID, "not needed")
	must(t, err)
	_, err = r.s.Reopen(r.ctx, boss, c.ID, "check", "a mistake")
	refusedAs(t, err, app.ErrConflict, "a cancelled case of this type is not opened again")
}
