package app_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const robustHead = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p">`

const kidFlow = robustHead + `<startEvent id="s"/><userTask id="kid" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="kid"/><sequenceFlow id="2" sourceRef="kid" targetRef="e"/></process></definitions>`

// after a day a sub-case of "kid" is opened
const lateFlow = robustHead + `<startEvent id="s"/><userTask id="a" name="Answer" cm:role="clerk"/>
<boundaryEvent id="late" attachedToRef="a"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
<callActivity id="open" calledElement="kid"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="e"/>
<sequenceFlow id="3" sourceRef="late" targetRef="open"/><sequenceFlow id="4" sourceRef="open" targetRef="e"/></process></definitions>`

// a deadline that needs nothing else
const plainFlow = robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/>
<boundaryEvent id="late" attachedToRef="a"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
<userTask id="chase" cm:role="clerk"/><userTask id="b" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="b"/><sequenceFlow id="5" sourceRef="b" targetRef="e"/>
<sequenceFlow id="3" sourceRef="late" targetRef="chase"/><sequenceFlow id="4" sourceRef="chase" targetRef="e"/></process></definitions>`

// what the other system answers opens a sub-case
const callFlow = robustHead + `<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example"/><callActivity id="open" calledElement="kid"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="ask"/><sequenceFlow id="2" sourceRef="ask" targetRef="open"/><sequenceFlow id="3" sourceRef="open" targetRef="e"/></process></definitions>`

type robust struct {
	*testing.T
	s    *app.Service
	ctx  context.Context
	now  time.Time
	call *flaky
}

// Undoing half a step is the work of the database: the store in memory cannot.
func needsUndo(t *testing.T) {
	if os.Getenv("CM_TEST_DATABASE_URL") == "" {
		t.Skip("needs CM_TEST_DATABASE_URL")
	}
}

func newRobust(t *testing.T) *robust {
	r := &robust{T: t, ctx: context.Background(), call: &flaky{}, now: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)}
	r.s = app.New(newStore(t), r.call, []byte("x"))
	r.s.Now = func() time.Time { return r.now }
	r.s.E.Now = r.s.Now
	return r
}

func (r *robust) draft(key, flow string) string {
	r.Helper()
	if _, err := r.s.S.GetProcess(r.ctx, key); err != nil {
		if _, err := r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: key, Name: key}); err != nil {
			r.Fatal(err)
		}
	}
	v, _, err := r.s.CreateDraft(r.ctx, designer, key, flow, "", 0)
	if err != nil {
		r.Fatal(err)
	}
	return v.ID
}

func (r *robust) start(key string) *store.Case {
	r.Helper()
	c, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: key})
	if err != nil {
		r.Fatal(err)
	}
	return c
}

func (r *robust) open(caseID string) []*store.IncidentRec {
	r.Helper()
	x, err := r.s.S.ListIncidents(r.ctx, store.IncidentOpen, caseID)
	if err != nil {
		r.Fatal(err)
	}
	return x
}

// What one deadline leads to cannot be done: the others are still kept, it is
// tried again, somebody is told, and once put right it goes on.
func TestOneTimerDoesNotHoldUpTheOthers(t *testing.T) {
	needsUndo(t)
	r := newRobust(t)
	kid := r.draft("kid", kidFlow) // not published yet
	publish(t, r.s, r.ctx, r.draft("late", lateFlow))
	publish(t, r.s, r.ctx, r.draft("plain", plainFlow))
	bad := r.start("late")
	r.now = r.now.Add(time.Minute)
	good := r.start("plain")
	r.now = r.now.Add(25 * time.Hour)
	if n, err := r.s.RunTimers(r.ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if tokenAt(t, r.s, r.ctx, good.ID, "chase") == nil {
		t.Fatal("the deadline of the other case was not kept")
	}
	if tokenAt(t, r.s, r.ctx, bad.ID, "a") == nil || len(r.open(bad.ID)) != 0 {
		t.Fatal("the case must stand where it stood, and nobody is told at the first failure")
	}
	for range 6 {
		r.now = r.now.Add(11 * time.Minute)
		if _, err := r.s.RunTimers(r.ctx); err != nil {
			t.Fatal(err)
		}
	}
	inc := r.open(bad.ID)
	if c, _ := r.s.S.GetCase(r.ctx, bad.ID); len(inc) != 1 || inc[0].Timer == "" || inc[0].NodeName != "Answer" || c.Incidents != 1 {
		t.Fatalf("%d incidents %+v", len(inc), inc)
	}
	publish(t, r.s, r.ctx, kid)
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.RunTimers(r.ctx); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.s.S.GetCase(r.ctx, bad.ID); tokenAt(t, r.s, r.ctx, bad.ID, "open") == nil || c.Incidents != 0 || len(r.open(bad.ID)) != 0 {
		t.Fatal("put right, but it does not go on")
	}
}

// The same, and nobody pressed anything: the next try closes what was told.
func TestTimerThatWorksAgainClosesItsIncident(t *testing.T) {
	needsUndo(t)
	r := newRobust(t)
	kid := r.draft("kid", kidFlow)
	publish(t, r.s, r.ctx, r.draft("late", lateFlow))
	c := r.start("late")
	r.now = r.now.Add(25 * time.Hour)
	for range 7 {
		if _, err := r.s.RunTimers(r.ctx); err != nil {
			t.Fatal(err)
		}
		r.now = r.now.Add(11 * time.Minute)
	}
	if len(r.open(c.ID)) != 1 {
		t.Fatal("nobody was told")
	}
	publish(t, r.s, r.ctx, kid)
	if n, err := r.s.RunTimers(r.ctx); err != nil || n != 1 || len(r.open(c.ID)) != 0 {
		t.Fatal(n, err, len(r.open(c.ID)))
	}
}

// The deadline of a step that was done is gone, not kept for the next step.
func TestDeadlineGoesWithItsStep(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("plain", plainFlow))
	c := r.start("plain")
	if _, err := r.s.Complete(r.ctx, clerk, inbox(t, r.s, r.ctx, clerk, c.ID)[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	if ts, err := r.s.S.ListTimers(r.ctx, c.ID); err != nil || len(ts) != 0 {
		t.Fatal(err, len(ts))
	}
	r.now = r.now.Add(48 * time.Hour)
	if _, err := r.s.RunTimers(r.ctx); err != nil {
		t.Fatal(err)
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "b") == nil {
		t.Fatal("the deadline of a struck b")
	}
}

// The other system answered, but the case cannot go on: it is told and the
// other system is not called again and again.
func TestAnswerTheCaseCannotTakeIsAnIncident(t *testing.T) {
	needsUndo(t)
	r := newRobust(t)
	kid := r.draft("kid", kidFlow)
	publish(t, r.s, r.ctx, r.draft("call", callFlow))
	a, b := r.start("call"), r.start("call")
	for range 3 {
		if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
			t.Fatal(err)
		}
		r.now = r.now.Add(5 * time.Minute)
	}
	if r.call.calls.Load() != 2 || len(r.open(a.ID)) != 1 || len(r.open(b.ID)) != 1 {
		t.Fatalf("%d calls, %d and %d incidents", r.call.calls.Load(), len(r.open(a.ID)), len(r.open(b.ID)))
	}
	publish(t, r.s, r.ctx, kid)
	if _, err := r.s.ResolveIncident(r.ctx, admin, r.open(a.ID)[0].ID, "retry", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil || tokenAt(t, r.s, r.ctx, a.ID, "open") == nil {
		t.Fatal(err)
	}
}

const twoWays = robustHead + `<startEvent id="s"/><parallelGateway id="fork"/><userTask id="a" cm:role="clerk"/><userTask id="b" cm:role="clerk"/><parallelGateway id="join"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="fork"/><sequenceFlow id="2" sourceRef="fork" targetRef="a"/><sequenceFlow id="3" sourceRef="fork" targetRef="b"/>
<sequenceFlow id="4" sourceRef="a" targetRef="join"/><sequenceFlow id="5" sourceRef="b" targetRef="join"/><sequenceFlow id="6" sourceRef="join" targetRef="e"/></process></definitions>`

// the two steps became automatic
const twoCalls = robustHead + `<startEvent id="s"/><parallelGateway id="fork"/><serviceTask id="x" cm:url="http://x.example"/><serviceTask id="y" cm:url="http://y.example"/><parallelGateway id="join"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="fork"/><sequenceFlow id="2" sourceRef="fork" targetRef="x"/><sequenceFlow id="3" sourceRef="fork" targetRef="y"/>
<sequenceFlow id="4" sourceRef="x" targetRef="join"/><sequenceFlow id="5" sourceRef="y" targetRef="join"/><sequenceFlow id="6" sourceRef="join" targetRef="e"/></process></definitions>`

// Two steps of one case move onto automatic ones: both are called.
func TestMovingACaseKeepsEveryCall(t *testing.T) {
	r := newRobust(t)
	v1 := r.draft("two", twoWays)
	publish(t, r.s, r.ctx, v1)
	c := r.start("two")
	v2 := r.draft("two", twoCalls)
	publish(t, r.s, r.ctx, v2)
	if res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: map[string]string{"a": "x", "b": "y"}}); err != nil || res.OK != 1 {
		t.Fatal(err, res)
	}
	if n, err := r.s.RunJobs(r.ctx, "w", 10); err != nil || n != 2 {
		t.Fatalf("%d calls of 2: %v", n, err)
	}
	if got, err := r.s.S.GetCase(r.ctx, c.ID); err != nil || got.Instance.Status != engine.Completed {
		t.Fatal(err, got.Instance.Status)
	}
}
