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

// A call that takes its worker along each time (an answer larger than the
// memory) is not made for ever: after three times somebody is told, and the
// other organisations have their worker back.
func TestCallThatKillsItsWorkerIsAnIncident(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" name="Ask" cm:url="http://erp.example" cm:retries="9"/><endEvent id="e"/>`+line("s", "ask", "e")+flowEnd))
	c := r.start("call")
	js, err := r.s.S.ListJobs(r.ctx, c.ID)
	if err != nil || len(js) != 1 {
		t.Fatal(js, err)
	}
	die := func() { // takes the job, and is never heard of again
		t.Helper()
		got, err := r.s.S.LeaseJobs(r.ctx, "gone", nil, r.now, 2*time.Minute, 1)
		if err != nil || len(got) != 1 {
			t.Fatalf("nobody can take the job: %v %v", got, err)
		}
		r.now = r.now.Add(3 * time.Minute)
	}
	for range 3 {
		die()
	}
	if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
		t.Fatal(err)
	}
	inc := r.open(c.ID)
	if r.call.calls.Load() != 0 || len(inc) != 1 || !strings.Contains(inc[0].Message, "stopped 3 times") {
		t.Fatalf("%d calls, incidents %+v", r.call.calls.Load(), inc)
	}
	// put right and asked again: under the key of before, for the other side may have done it
	must(t, second(r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", nil, "")))
	die()
	if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
		t.Fatal(err)
	}
	if x := r.reload(c.ID); x.Instance.Vars["key"] != js[0].ID || len(r.open(c.ID)) != 0 {
		t.Fatalf("one worker that went away is no reason to stop: %v", x.Instance.Vars)
	}
}

// meddle lets something happen between two reads of a service.
type meddle struct {
	store.Store
	incident func()
	failPut  error
}

func (m *meddle) GetIncident(ctx context.Context, id string) (*store.IncidentRec, error) {
	x, err := m.Store.GetIncident(ctx, id)
	if f := m.incident; f != nil {
		m.incident = nil
		f()
	}
	return x, err
}

func (m *meddle) PutIncident(ctx context.Context, i *store.IncidentRec) error {
	if m.failPut != nil && i.Status == store.IncidentResolved {
		return m.failPut
	}
	return m.Store.PutIncident(ctx, i)
}

// Two people settle the same incident: the second one read it while it was
// open still. What the first one did must not be done over.
func TestIncidentIsSettledOnce(t *testing.T) {
	r := newRobust(t)
	r.call.fail, r.call.err = 1, errors.New("503")
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example" cm:retries="1"/><userTask id="after" cm:role="clerk"/><endEvent id="e"/>`+line("s", "ask", "after", "e")+flowEnd))
	c := r.start("call")
	_, err := r.s.RunJobs(r.ctx, "w", 10)
	must(t, err)
	inc := r.open(c.ID)
	if len(inc) != 1 {
		t.Fatal("no incident", inc)
	}
	m := &meddle{Store: r.s.S}
	m.incident = func() {
		if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "move", "after", nil, "by hand"); err != nil {
			t.Fatal("the first one:", err)
		}
	}
	r.s.S = m
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", map[string]any{"late": true}, ""); !errors.Is(err, app.ErrConflict) {
		t.Fatal("settled twice:", err)
	}
	r.s.S = m.Store
	x, err := r.s.S.GetIncident(r.ctx, inc[0].ID)
	if err != nil || x.Resolution != "moved" || r.reload(c.ID).Instance.Vars["late"] != nil || tokenAt(t, r.s, r.ctx, c.ID, "after") == nil {
		t.Fatalf("%+v %v", x, err)
	}
}

// The incident cannot be written: then nothing of it has happened, and the
// operator is not told that it did.
func TestSettlingThatCannotBeWrittenIsSaid(t *testing.T) {
	r := newRobust(t)
	r.call.fail, r.call.err = 1, errors.New("503")
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example" cm:retries="1"/><endEvent id="e"/>`+line("s", "ask", "e")+flowEnd))
	c := r.start("call")
	_, err := r.s.RunJobs(r.ctx, "w", 10)
	must(t, err)
	inc := r.open(c.ID)
	lost := errors.New("the disk is full")
	r.s.S = &meddle{Store: r.s.S, failPut: lost}
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", nil, ""); !errors.Is(err, lost) {
		t.Fatal("not said:", err)
	}
}

const byDay = robustHead + `<startEvent id="s"/><userTask id="answer" name="Answer" cm:role="clerk"/><boundaryEvent id="late" attachedToRef="answer"><timerEventDefinition><timeDate>${until}</timeDate></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><endEvent id="e"/>`

// The day a deadline is taken from is not filled in, or is no day. The step ran
// without a deadline and nobody knew.
func TestDeadlineNobodyKnowsIsSaid(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("day", byDay+line("s", "answer", "e")+line("late", "chase", "e")+flowEnd))
	c := r.start("day")
	inc := r.open(c.ID)
	if len(inc) != 1 || inc[0].Node != "late" || inc[0].NodeName != "Answer" || !strings.Contains(inc[0].Message, "until") || tokenAt(t, r.s, r.ctx, c.ID, "answer") == nil {
		t.Fatalf("%+v", inc)
	}
	for _, w := range r.s.CaseWaits(r.ctx, r.reload(c.ID)) {
		if w.Until != nil && w.Until.Year() > 2100 {
			t.Error("a day nobody set is shown", w)
		}
	}
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", map[string]any{"until": "soon"}, ""); !errors.Is(err, app.ErrConflict) {
		t.Fatal("still no day:", err)
	}
	if len(r.open(c.ID)) != 1 {
		t.Fatal("settled without a day")
	}
	// the day is put right in the data of the case: nothing else is to be done
	if _, err := r.s.SetVars(r.ctx, admin, c.ID, map[string]any{"until": "2026-11-10"}, "from the letter"); err != nil {
		t.Fatal(err)
	}
	ts, err := r.s.S.ListTimers(r.ctx, c.ID)
	if err != nil || len(ts) != 1 || ts[0].Unset != "" || ts[0].Node != "late" || ts[0].DueAt.Year() != 2026 || len(r.open(c.ID)) != 0 || r.reload(c.ID).Incidents != 0 {
		t.Fatalf("%+v %v %v", ts, r.open(c.ID), err)
	}
	r.now = r.now.AddDate(0, 0, 9)
	if _, err := r.s.RunTimers(r.ctx); err != nil || tokenAt(t, r.s, r.ctx, c.ID, "chase") == nil {
		t.Fatal("the deadline did not come", err)
	}
}

// A reminder drawn to come three times came once, also over a restart: what is
// left of it is kept with the timer.
func TestReminderComesThreeTimes(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("remind", robustHead+`<startEvent id="s"/><userTask id="answer" cm:role="clerk"/><boundaryEvent id="again" attachedToRef="answer" cancelActivity="false"><timerEventDefinition><timeCycle>R3/P1D</timeCycle></timerEventDefinition></boundaryEvent><userTask id="call" cm:role="clerk"/><endEvent id="e"/>`+line("s", "answer", "e")+line("again", "call", "e")+flowEnd))
	c := r.start("remind")
	for day := 1; day <= 5; day++ {
		r.now = r.now.AddDate(0, 0, 1).Add(time.Second)
		if _, err := r.s.RunTimers(r.ctx); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, x := range r.reload(c.ID).Instance.Tokens {
			if x.Node == "call" {
				n++
			}
		}
		if n != min(day, 3) {
			t.Fatalf("day %d: %d calls", day, n)
		}
	}
	if ts, _ := r.s.S.ListTimers(r.ctx, c.ID); len(ts) != 0 {
		t.Error("a timer is left", ts[0])
	}
}
