package app_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Work that is done stays done, also when a page that is still open from
// before takes it again or a supervisor hands it on from an old list. It came
// back as work nobody could ever finish.
func TestDoneWorkDoesNotComeBack(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("plain", plainFlow))
	c := r.start("plain")
	w := inbox(t, r.s, r.ctx, clerk, c.ID)[0]
	must(t, second(r.s.Claim(r.ctx, clerk, w.ID)))
	must(t, second(r.s.Claim(r.ctx, clerk, w.ID))) // twice is no harm while it is theirs
	must(t, second(r.s.Complete(r.ctx, clerk, w.ID, nil)))
	if err := second(r.s.Claim(r.ctx, clerk, w.ID)); !errors.Is(err, app.ErrConflict) {
		t.Errorf("taken again after it was done: %v", err)
	}
	if err := second(r.s.Reassign(r.ctx, boss, w.ID, "c2", "")); !errors.Is(err, app.ErrConflict) {
		t.Errorf("handed on after it was done: %v", err)
	}
	if x, err := r.s.S.GetWork(r.ctx, w.ID); err != nil || x.Status != store.WorkDone || x.Assignee != clerk.ID {
		t.Errorf("it is %s with %s, %v", x.Status, x.Assignee, err)
	}
}

// Many people reach for the same work at the same moment: one has it, and
// everybody else is told so. (Over Postgres; in memory writers wait anyway.)
func TestOnePersonTakesTheWork(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("plain", plainFlow))
	for round := range 5 {
		w := inbox(t, r.s, r.ctx, clerk, r.start("plain").ID)[0]
		var wg sync.WaitGroup
		var got atomic.Int32
		var who atomic.Value
		start := make(chan struct{})
		for i := range 20 {
			by := app.Actor{ID: fmt.Sprintf("p%d", i), Roles: []string{"clerk"}}
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, err := r.s.Claim(r.ctx, by, w.ID)
				if err == nil {
					got.Add(1)
					who.Store(by.ID)
				} else if !errors.Is(err, app.ErrConflict) {
					t.Errorf("%s: %v", by.ID, err)
				}
			}()
		}
		close(start)
		wg.Wait()
		if got.Load() != 1 {
			t.Fatalf("round %d: %d people were told that the work is theirs", round, got.Load())
		}
		if x, err := r.s.S.GetWork(r.ctx, w.ID); err != nil || x.Assignee != who.Load() {
			t.Fatalf("round %d: %v was told, %q has it, %v", round, who.Load(), x.Assignee, err)
		}
	}
}

// meanwhile is a store in which something happens after the late work was
// found and before it is looked at.
type meanwhile struct {
	store.Store
	then func()
}

func (m *meanwhile) SLADue(ctx context.Context, now time.Time, limit int) ([]*store.Work, error) {
	ws, err := m.Store.SLADue(ctx, now, limit)
	if f := m.then; f != nil && len(ws) > 0 {
		m.then = nil
		f()
	}
	return ws, err
}

// The round that chases late work leaves alone what was done since it looked.
func TestLateWorkDoneMeanwhileStaysDone(t *testing.T) {
	w := wmSetup(t, store.Binding{SLA: "P1D", Route: &store.Routing{Mode: "user", User: "u1"}})
	x := w.start(t)
	*w.now = w.now.Add(72 * time.Hour)
	u1 := app.Actor{ID: "u1", Roles: []string{"clerk"}}
	m := &meanwhile{Store: w.s.S}
	m.then = func() { must(t, second(w.s.Complete(w.ctx, u1, x.ID, map[string]any{"ok": true}))) }
	w.s.S = m
	must(t, second(w.s.RunSLA(w.ctx)))
	if m.then != nil {
		t.Fatal("the work was not late")
	}
	if got, err := w.s.S.GetWork(w.ctx, x.ID); err != nil || got.Status != store.WorkDone {
		t.Fatalf("done work came back as %s, %v", got.Status, err)
	}
}

// Two schedulers at once (one takes over while the other has not noticed yet):
// a reminder that leaves the step where it is comes once, not twice.
func TestTwoSchedulersRemindOnce(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><userTask id="a" cm:role="clerk"/><boundaryEvent id="late" attachedToRef="a" cancelActivity="false"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="e"/><sequenceFlow id="3" sourceRef="late" targetRef="chase"/><sequenceFlow id="4" sourceRef="chase" targetRef="e"/>`+flowEnd))
	var cases []string
	for range 40 {
		cases = append(cases, r.start("m").ID)
	}
	r.now = r.now.Add(25 * time.Hour)
	other := app.New(r.s.S, r.call, []byte("x"))
	other.Now, other.E.Now = r.s.Now, r.s.Now
	var wg sync.WaitGroup
	for _, s := range []*app.Service{r.s, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.RunTimers(r.ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for _, c := range cases {
		if n := len(r.reload(c).Instance.Tokens); n != 2 {
			t.Errorf("%d ways, want the step and one reminder", n)
		}
	}
}

// The monitor counts every case and not only the newest 5,000: late work is
// most often in the oldest.
func TestMonitorCountsEveryCase(t *testing.T) {
	w := wmSetup(t, store.Binding{SLA: "P1D"})
	first := w.start(t)
	*w.now = w.now.Add(48 * time.Hour)
	c, err := w.s.S.GetCase(w.ctx, first.CaseID)
	must(t, err)
	const more = 5000
	must(t, w.s.S.Tx(w.ctx, func(ctx context.Context) error {
		for i := range more {
			x := *c
			x.ID, x.Number, x.Revision, x.CreatedAt = id.New(), fmt.Sprintf("N-%d", i), 0, w.now.Add(-time.Hour)
			if err := w.s.S.PutCase(ctx, &x); err != nil {
				return err
			}
		}
		return nil
	}))
	o, err := w.s.MonitorOverview(w.ctx, boss, "intake", 30)
	must(t, err)
	if o.Running != more+1 || o.SLA["overdue"] != 1 {
		t.Errorf("%d running, %d late; want %d and 1", o.Running, o.SLA["overdue"], more+1)
	}
	st, err := w.s.ProcessStatistics(w.ctx, boss, c.VersionID, 1)
	must(t, err)
	for _, n := range st.Nodes {
		if n.Node == "triage" && (n.Active != more+1 || n.Overdue != 1) {
			t.Errorf("at the step: %d, %d late", n.Active, n.Overdue)
		}
	}
}
