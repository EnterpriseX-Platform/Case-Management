package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// noAudit is a database whose audit table refuses entries.
type noAudit struct {
	store.Store
	broken bool
}

func (n *noAudit) AddAudit(ctx context.Context, a *store.Audit) error {
	if n.broken {
		return errors.New("disk full")
	}
	return n.Store.AddAudit(ctx, a)
}

// 0.11: what cannot be recorded does not happen.
func TestNothingHappensWithoutItsAuditEntry(t *testing.T) {
	ctx := context.Background()
	st := &noAudit{Store: newStore(t)}
	s := app.New(st, nil, []byte("x"))
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "pay", Name: "Pay"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "pay", secretFlow, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutModel(ctx, designer, v.ID, &app.CaseModel{Data: []store.DataField{{Key: "account", Label: "Account", Type: "text", LogView: true}}, Extra: &store.ExtraRules{Free: true}, Reopen: &store.ReopenRules{Steps: []string{"t"}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "t", Role: "clerk"}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	over, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "pay"})
	must(t, err)
	_, err = s.Complete(ctx, clerk, inbox(t, s, ctx, clerk, over.ID)[0].ID, nil)
	must(t, err)
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "pay", Vars: map[string]any{"account": "1234567890"}})
	if err != nil {
		t.Fatal(err)
	}
	w := inbox(t, s, ctx, clerk, c.ID)[0]
	must(t, st.PutUser(ctx, &store.UserProfile{ID: "u1", Roles: []string{"clerk"}, Active: true}))
	task, err := s.AddExtra(ctx, boss, c.ID, app.ExtraIn{Title: "Opinion", Who: app.ExtraTo{User: "u1"}})
	must(t, err)
	now := s.Now()
	s.Now = func() time.Time { return now }
	plan, err := s.SaveClock(ctx, sysAdmin, "pay", app.ClockPlan{Rules: []app.ClockRule{{Name: "Weekly", On: true, When: app.ClockWhen{Every: "week", Weekday: 1, At: "08:30"}}}})
	must(t, err)
	n := len(mustAudit(t, st, ctx))

	st.broken = true
	now = now.AddDate(0, 0, 7)
	calls := map[string]func() error{
		"start":    func() error { _, e := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "pay"}); return e },
		"claim":    func() error { _, e := s.Claim(ctx, clerk, w.ID); return e },
		"complete": func() error { _, e := s.Complete(ctx, clerk, w.ID, nil); return e },
		"cancel":   func() error { _, e := s.Cancel(ctx, boss, c.ID, "x"); return e },
		"add task": func() error {
			_, e := s.AddExtra(ctx, boss, c.ID, app.ExtraIn{Title: "Visit", Who: app.ExtraTo{User: "u1"}})
			return e
		},
		"finish task": func() error {
			_, e := s.Complete(ctx, app.Actor{ID: "u1", Roles: []string{"clerk"}}, task.ID, map[string]any{"_reply": "yes"})
			return e
		},
		"take back":  func() error { _, e := s.BackExtra(ctx, boss, task.ID, "not needed"); return e },
		"reopen":     func() error { _, e := s.Reopen(ctx, boss, over.ID, "t", "a mistake"); return e },
		"save clock": func() error { _, e := s.SaveClock(ctx, sysAdmin, "pay", *plan); return e },
		"try clock": func() error {
			_, e := s.TryClock(ctx, sysAdmin, "pay", app.ClockTry{Rule: plan.Rules[0], Open: true})
			return e
		},
		"run clock": func() error { // the case is tried again later, and is not there until then
			if _, e := s.RunClock(ctx); e != nil {
				return e
			}
			l, e := st.ListDocs(ctx, "clockrun", "pay/")
			if e != nil || len(l) != 1 || !strings.Contains(string(l[0]), "the audit trail cannot be written") {
				t.Errorf("%s %v", l, e)
				return nil
			}
			return errors.New("not opened")
		},
		"theme": func() error { _, e := s.SaveTheme(ctx, sysAdmin, &store.Theme{Product: "Lost"}); return e },
		"user": func() error {
			_, e := s.SaveProfile(ctx, sysAdmin, &store.UserProfile{ID: "new", Active: true})
			return e
		},
		"rights": func() error { _, e := s.SaveAccessPolicy(ctx, sysAdmin, &store.AccessPolicy{Role: "clerk"}); return e },
		"case type": func() error {
			_, e := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "lost", Name: "Lost"})
			return e
		},
		"draft":  func() error { _, e := s.Clone(ctx, designer, v.ID, 0); return e },
		"export": func() error { _, e := s.ExportCases(ctx, clerk, app.CaseListFilter{}, "xlsx"); return e },
	}
	for name, fn := range calls {
		if fn() == nil {
			t.Errorf("%s went ahead without an audit entry", name)
		}
	}
	if m, fv := s.RedactVars(ctx, clerk, c, c.Instance.Vars, ""); m["account"] != nil || !fv.Hidden["account"] {
		t.Error("a logged field was shown without an audit entry")
	}
	st.broken = false
	if got := len(mustAudit(t, st, ctx)); got != n {
		t.Fatalf("%d entries, had %d", got, n)
	}
	if _, ok := st.Store.(*store.Memory); ok {
		return // only the database takes changes back
	}
	if cs, _ := st.ListCases(ctx, "", "", 0); len(cs) != 2 || cs[0].Status != "running" || cs[1].Status != "completed" {
		t.Errorf("cases after the refusals: %+v", cs)
	}
	if got, _ := st.GetWork(ctx, w.ID); got.Status != store.WorkOpen {
		t.Errorf("work is %s", got.Status)
	}
	if ws, _ := st.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Extra: true}); len(ws) != 1 || ws[0].Status != store.WorkClaimed {
		t.Errorf("added tasks after the refusals: %+v", ws)
	}
	if set, _ := st.GetSettings(ctx); set.Theme != nil {
		t.Error("the theme was kept")
	}
	if ps, _ := st.ListProcesses(ctx); len(ps) != 1 {
		t.Errorf("%d case types", len(ps))
	}
	if vs, _ := st.ListVersions(ctx, "pay"); len(vs) != 1 {
		t.Errorf("%d versions", len(vs))
	}
	if u, err := st.GetUser(ctx, "new"); err == nil && u != nil {
		t.Error("the user was kept")
	}
}

func mustAudit(t *testing.T, st store.Store, ctx context.Context) []*store.Audit {
	t.Helper()
	as, err := st.ListAudit(ctx, "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	return as
}
