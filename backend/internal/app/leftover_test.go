package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// After a send-back the next step goes to who is responsible for it.
func TestSentBackPersonDoesNotGetLaterSteps(t *testing.T) {
	b := startBuying(t, `{"kind":"vote","role":"member","decision":"ok"}`, nil)
	b.must(buyClerk, "request", nil)
	if _, err := b.s.Complete(b.ctx, buyClerk, b.open("price")[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.SendBack(b.ctx, officer, b.open("review")[0].ID, "price", "too dear"); err != nil {
		t.Fatal(err)
	}
	b.must(buyClerk, "price", nil)
	b.must(officer, "review", nil)
	for _, w := range b.open("group") {
		if w.Assignee == "officer1" {
			t.Fatalf("the committee's vote went to who sent the case back: %+v", w)
		}
	}
	for _, m := range []string{"m1", "m2"} {
		b.must(who(m), "group", map[string]any{"decision": "yes", "ok": true})
	}
}

// Cases that stand wrong since before come right; work a supervisor gave to
// somebody by name stays with them.
func TestLeftoverPersonComesRight(t *testing.T) {
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	stand := func(t *testing.T) *buyRun { // the state older versions left behind
		b := startBuying(t, `{"kind":"vote","role":"member","decision":"ok"}`, nil)
		b.must(buyClerk, "request", nil)
		b.must(buyClerk, "price", nil)
		c := b.c0()
		w := b.open("review")[0]
		for _, tk := range c.Instance.Tokens {
			tk.Person, tk.Given = "clerk1", false
		}
		if err := b.s.S.PutCase(b.ctx, c); err != nil {
			t.Fatal(err)
		}
		w.Assignee, w.Fixed, w.Status = "clerk1", true, "claimed"
		if err := b.s.S.PutWork(b.ctx, w); err != nil {
			t.Fatal(err)
		}
		return b
	}
	right := func(t *testing.T, b *buyRun) {
		t.Helper()
		if w := b.open("review"); len(w) != 1 || w[0].Assignee != "" || w[0].Role != "officer" || w[0].Fixed {
			t.Fatalf("%+v", w)
		}
		b.must(officer, "review", nil)
	}
	t.Run("who has it tries to do it", func(t *testing.T) {
		b := stand(t)
		if err := b.do(buyClerk, "review", nil); !errors.Is(err, app.ErrConflict) {
			t.Fatal(err)
		}
		right(t, b)
	})
	t.Run("who has it gives it back", func(t *testing.T) {
		b := stand(t)
		if _, err := b.s.Release(b.ctx, buyClerk, b.open("review")[0].ID); err != nil {
			t.Fatal(err)
		}
		right(t, b)
	})
	t.Run("by itself after the update", func(t *testing.T) {
		b := stand(t)
		if _, err := b.s.RunSLA(b.ctx); err != nil {
			t.Fatal(err)
		}
		right(t, b)
	})
	t.Run("given by a supervisor", func(t *testing.T) {
		b := stand(t)
		if _, err := b.s.Reassign(b.ctx, boss, b.open("review")[0].ID, "clerk1", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := b.s.RunSLA(b.ctx); err != nil {
			t.Fatal(err)
		}
		if w := b.open("review"); len(w) != 1 || w[0].Assignee != "clerk1" {
			t.Fatalf("taken away from who was given it: %+v", w)
		}
		b.must(buyClerk, "review", nil)
	})
}
