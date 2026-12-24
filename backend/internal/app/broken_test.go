package app_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

type inside struct{}

// slowRead is a store in which something else happens between the moment a
// transaction reads a piece of work and the moment it goes on.
type slowRead struct {
	store.Store
	then func()
	done atomic.Bool
}

func (x *slowRead) Tx(ctx context.Context, fn func(ctx context.Context) error) error {
	return x.Store.Tx(ctx, func(ctx context.Context) error { return fn(context.WithValue(ctx, inside{}, true)) })
}

func (x *slowRead) after(ctx context.Context) {
	if ctx.Value(inside{}) != nil && x.done.CompareAndSwap(false, true) {
		x.then()
	}
}

func (x *slowRead) GetWork(ctx context.Context, id string) (*store.Work, error) {
	defer x.after(ctx)
	return x.Store.GetWork(ctx, id)
}

func (x *slowRead) HoldWork(ctx context.Context, id string) (*store.Work, error) {
	defer x.after(ctx)
	return x.Store.HoldWork(ctx, id)
}

// The same work is finished twice at once, by a double click or by two pages.
// What was filled in for this step answered the next one as well, which nobody
// had seen: an approval after it was given by who asked for it.
func TestSecondClickLeavesTheNextStepAlone(t *testing.T) {
	needsUndo(t)
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", twoTasks))
	c := r.start("m")
	w := inbox(t, r.s, r.ctx, clerk, c.ID)[0]
	first := make(chan error, 1)
	other := app.New(&slowRead{Store: r.s.S, then: func() {
		go func() { first <- second(r.s.Complete(r.ctx, clerk, w.ID, map[string]any{"click": 1})) }()
		for range 100 { // until it is through, or is seen to wait for this one
			if len(first) > 0 {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}}, r.call, []byte("x"))
	other.Now, other.E.Now = r.s.Now, r.s.Now
	two := second(other.Complete(r.ctx, clerk, w.ID, map[string]any{"click": 2}))
	one := <-first
	if (one == nil) == (two == nil) {
		t.Errorf("one of two goes through and the other is told: %v, %v", one, two)
	}
	for _, err := range []error{one, two} {
		if err != nil && !errors.Is(err, app.ErrConflict) {
			t.Error(err)
		}
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "b") == nil {
		t.Error("the next step was done too, and nobody saw it")
	}
}

// Something breaks in the program itself in the middle of a step. The process
// went down with it, and again whenever it was started: for every case of every
// organisation. It is a failure like any other.
func TestBrokenStepDoesNotStopTheServer(t *testing.T) {
	r := newRobust(t)
	h := &keyed{do: func(int) (map[string]any, error) { panic("out of its mind") }}
	r.s.E.H = h
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://x.example"/><endEvent id="e"/>`+line("s", "ask", "e")+flowEnd))
	c := r.start("m")
	for range 6 {
		must(t, second(r.s.RunJobs(r.ctx, "w", 1)))
		r.now = r.now.Add(11 * time.Minute)
	}
	if inc := r.open(c.ID); len(inc) != 1 || inc[0].Node != "ask" {
		t.Fatalf("nobody is told: %+v", inc)
	}
	h.do = func(int) (map[string]any, error) { return nil, nil }
	must(t, second(r.s.RetryAll(r.ctx, admin)))
	must(t, second(r.s.RunJobs(r.ctx, "w", 1)))
	if got := r.reload(c.ID).Instance.Status; got != engine.Completed {
		t.Errorf("put right, and the case is %s", got)
	}
}

// breaks is a store with a fault that brings down whoever saves a case.
type breaks struct {
	store.Store
	on bool
}

func (b *breaks) PutCase(ctx context.Context, c *store.Case) error {
	if b.on {
		panic("no such thing")
	}
	return b.Store.PutCase(ctx, c)
}

func TestBrokenDeadlineIsKeptForLater(t *testing.T) {
	needsUndo(t)
	r := newRobust(t)
	b := &breaks{Store: r.s.S}
	r.s.S = b
	publish(t, r.s, r.ctx, r.draft("plain", plainFlow))
	c := r.start("plain")
	r.now = r.now.Add(25 * time.Hour)
	b.on = true
	if n, err := r.s.RunTimers(r.ctx); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	b.on = false
	if tokenAt(t, r.s, r.ctx, c.ID, "a") == nil {
		t.Fatal("half of the step was kept")
	}
	r.now = r.now.Add(time.Hour)
	if n, err := r.s.RunTimers(r.ctx); n != 1 || err != nil || tokenAt(t, r.s, r.ctx, c.ID, "chase") == nil {
		t.Fatal("the deadline is gone", n, err)
	}
}
