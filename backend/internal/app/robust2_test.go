package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const flowEnd = `</process></definitions>`

// busy is a store in which somebody else is a moment faster at saving a case.
type busy struct {
	store.Store
	times map[string]int
}

func (b *busy) PutCase(ctx context.Context, c *store.Case) error {
	if b.times[c.ID] > 0 {
		b.times[c.ID]--
		return store.ErrStale
	}
	return b.Store.PutCase(ctx, c)
}

const saysGo = robustHead + `<startEvent id="s"/><intermediateThrowEvent id="m" name="go"><messageEventDefinition/></intermediateThrowEvent><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="m"/><sequenceFlow id="2" sourceRef="m" targetRef="e"/>` + flowEnd

// skipMsg: a step switched off, then a wait for what a sub-case beside it says at once, then next.
func skipMsg(next string) string {
	return robustHead + `<startEvent id="s"/><parallelGateway id="fork"/><callActivity id="open" calledElement="quick"/><userTask id="a" cm:role="clerk"/><receiveTask id="r" name="go"/>` + next + `<endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="fork"/><sequenceFlow id="2" sourceRef="fork" targetRef="open"/><sequenceFlow id="3" sourceRef="fork" targetRef="a"/>
<sequenceFlow id="4" sourceRef="open" targetRef="e"/><sequenceFlow id="5" sourceRef="a" targetRef="r"/><sequenceFlow id="6" sourceRef="r" targetRef="x"/><sequenceFlow id="7" sourceRef="x" targetRef="e"/>` + flowEnd
}

func TestSwitchedOffStepKeepsTheNextCall(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("quick", saysGo))
	v, off := r.draft("main", skipMsg(`<serviceTask id="x" cm:url="http://x.example"/>`)), false
	if err := r.s.PutBindings(r.ctx, designer, v, []store.Binding{{NodeID: "a", Enabled: &off}}); err != nil {
		t.Fatal(err)
	}
	publish(t, r.s, r.ctx, v)
	c := r.start("main")
	for range 5 {
		if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
			t.Fatal(err)
		}
		r.now = r.now.Add(time.Hour)
	}
	if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
		t.Errorf("status %s, calls %d", got.Instance.Status, r.call.calls.Load())
	}
}

func TestSwitchedOffStepKeepsTheNextDeadline(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("quick", saysGo))
	v, off := r.draft("main", skipMsg(`<userTask id="x" cm:role="clerk"/><boundaryEvent id="late" attachedToRef="x"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><sequenceFlow id="8" sourceRef="late" targetRef="chase"/><sequenceFlow id="9" sourceRef="chase" targetRef="e"/>`)), false
	if err := r.s.PutBindings(r.ctx, designer, v, []store.Binding{{NodeID: "a", Enabled: &off}}); err != nil {
		t.Fatal(err)
	}
	publish(t, r.s, r.ctx, v)
	c := r.start("main")
	r.now = r.now.Add(48 * time.Hour)
	if _, err := r.s.RunTimers(r.ctx); err != nil {
		t.Fatal(err)
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "chase") == nil {
		t.Error("the deadline of x was not kept")
	}
}

// A refusal the case cannot go on with was still an answer.
func TestRefusalIsNotAskedForAgain(t *testing.T) {
	r := newRobust(t)
	r.call.fail, r.call.err = 1000, &engine.BPMNError{Code: "NO", Message: "no"}
	r.draft("kid", kidFlow)
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example"/><boundaryEvent id="no" attachedToRef="ask"><errorEventDefinition errorRef="NO"/></boundaryEvent><callActivity id="open" calledElement="kid"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="ask"/><sequenceFlow id="2" sourceRef="ask" targetRef="e"/><sequenceFlow id="4" sourceRef="no" targetRef="open"/><sequenceFlow id="3" sourceRef="open" targetRef="e"/>`+flowEnd))
	r.start("call")
	for range 8 {
		if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
			t.Fatal(err)
		}
		r.now = r.now.Add(5 * time.Minute)
	}
	if n := r.call.calls.Load(); n != 1 {
		t.Errorf("the other system answered at the first call, and was called %d times", n)
	}
}

type keyed struct {
	keys []string
	do   func(n int) (map[string]any, error)
}

func (f *keyed) Service(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	f.keys = append(f.keys, app.IdempotencyKey(ctx))
	return f.do(len(f.keys))
}

func (f *keyed) Rule(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	return f.Service(ctx, n, v)
}

func TestRetriedCallKeepsItsKey(t *testing.T) {
	needsUndo(t)
	r := newRobust(t)
	h := &keyed{do: func(n int) (map[string]any, error) {
		if n == 2 || n == 3 {
			return nil, errors.New("503")
		}
		return map[string]any{"ok": true}, nil
	}}
	r.s.E.H = h
	kid := r.draft("kid", kidFlow)
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example" cm:retries="2"/><callActivity id="open" calledElement="kid"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="ask"/><sequenceFlow id="2" sourceRef="ask" targetRef="open"/><sequenceFlow id="3" sourceRef="open" targetRef="e"/>`+flowEnd))
	c := r.start("call")
	run := func() {
		for range 7 {
			if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
				t.Fatal(err)
			}
			r.now = r.now.Add(5 * time.Minute)
		}
	}
	run()
	publish(t, r.s, r.ctx, kid)
	for range 2 {
		inc := r.open(c.ID)
		if len(inc) != 1 {
			t.Fatal(len(inc))
		}
		t.Log("incident:", inc[0].Message)
		if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", nil, ""); err != nil {
			t.Fatal(err)
		}
		run()
	}
	for _, k := range h.keys {
		if k != h.keys[0] {
			t.Errorf("keys %v", h.keys)
			break
		}
	}
}

func TestErrorOfASubCaseTakesItsWay(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("kid", robustHead+`<startEvent id="s"/><endEvent id="e"><errorEventDefinition errorRef="NO"/></endEvent><sequenceFlow id="1" sourceRef="s" targetRef="e"/>`+flowEnd))
	publish(t, r.s, r.ctx, r.draft("main", robustHead+`<startEvent id="s"/><callActivity id="open" calledElement="kid"/><boundaryEvent id="no" attachedToRef="open"><errorEventDefinition errorRef="NO"/></boundaryEvent><userTask id="x" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="open"/><sequenceFlow id="2" sourceRef="open" targetRef="e"/><sequenceFlow id="3" sourceRef="no" targetRef="x"/><sequenceFlow id="4" sourceRef="x" targetRef="e"/>`+flowEnd))
	c := r.start("main")
	got := r.reload(c.ID)
	ks, _ := r.s.S.FindCases(r.ctx, store.CaseFilter{ParentID: c.ID})
	for _, k := range ks {
		t.Log("kid", k.Instance.Status, k.Instance.Error)
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "x") == nil && got.Incidents == 0 {
		t.Error("the sub-case failed; the parent waits and nobody is told")
	}
}

func TestCancelledSubCaseIsAnIncident(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("kid", kidFlow))
	publish(t, r.s, r.ctx, r.draft("main", robustHead+`<startEvent id="s"/><callActivity id="open" calledElement="kid"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="open"/><sequenceFlow id="2" sourceRef="open" targetRef="e"/>`+flowEnd))
	c := r.start("main")
	ks, _ := r.s.S.FindCases(r.ctx, store.CaseFilter{ParentID: c.ID})
	if _, err := r.s.Cancel(r.ctx, admin, ks[0].ID, "not needed"); err != nil {
		t.Fatal(err)
	}
	if got := r.reload(c.ID); got.Instance.Status == engine.Running && got.Incidents == 0 {
		t.Error("the parent waits for a cancelled sub-case and nobody is told")
	}
}

func TestSlowCallsAreMadeOnce(t *testing.T) {
	r := newRobust(t)
	count := map[string]int{}
	h := &keyed{}
	inside := false
	h.do = func(n int) (map[string]any, error) {
		count[h.keys[len(h.keys)-1]]++
		r.now = r.now.Add(90 * time.Second) // below maxCall
		if !inside && n == 2 {
			inside = true
			if _, err := r.s.RunJobs(r.ctx, "w2", 1); err != nil {
				t.Error(err)
			}
			inside = false
		}
		return nil, nil
	}
	r.s.E.H = h
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="ask"/><sequenceFlow id="2" sourceRef="ask" targetRef="e"/>`+flowEnd))
	for range 4 {
		r.start("call")
	}
	if _, err := r.s.RunJobs(r.ctx, "w1", 50); err != nil {
		t.Fatal(err)
	}
	for k, n := range count {
		if n > 1 {
			t.Errorf("call %s made %d times", k, n)
		}
	}
}

func TestLateAnswerIsNotTheNextRounds(t *testing.T) {
	r := newRobust(t)
	h := &keyed{}
	r.s.E.H = h
	publish(t, r.s, r.ctx, r.draft("round", robustHead+`<startEvent id="s"/><exclusiveGateway id="g"/><serviceTask id="ask" cm:url="http://erp.example"/><userTask id="x" cm:role="clerk"/><exclusiveGateway id="d" default="4"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="g"/><sequenceFlow id="2" sourceRef="g" targetRef="ask"/><sequenceFlow id="3" sourceRef="ask" targetRef="x"/><sequenceFlow id="5" sourceRef="x" targetRef="d"/>
<sequenceFlow id="4" sourceRef="d" targetRef="g"/><sequenceFlow id="6" sourceRef="d" targetRef="e"><conditionExpression>fine == true</conditionExpression></sequenceFlow>`+flowEnd))
	c := r.start("round")
	h.do = func(n int) (map[string]any, error) {
		if n == 1 { // slow
			r.now = r.now.Add(121 * time.Second)
			if _, err := r.s.RunJobs(r.ctx, "w2", 10); err != nil {
				t.Error(err)
			}
			if _, err := r.s.Complete(r.ctx, clerk, inbox(t, r.s, r.ctx, clerk, c.ID)[0].ID, map[string]any{"fine": false}); err != nil {
				t.Error(err)
			}
			return map[string]any{"answer": "first round"}, nil
		}
		return map[string]any{"answer": n}, nil
	}
	for range 3 {
		if _, err := r.s.RunJobs(r.ctx, "w1", 10); err != nil {
			t.Fatal(err)
		}
	}
	got := r.reload(c.ID)
	if len(h.keys) != 3 || got.Instance.Vars["answer"] == "first round" {
		t.Errorf("round 2 went on with %v; keys %v", got.Instance.Vars["answer"], h.keys)
	}
}

func TestManySubCasesThatEndAtOnce(t *testing.T) {
	for _, seq := range []string{"true", "false"} {
		r := newRobust(t)
		publish(t, r.s, r.ctx, r.draft("quick", saysGo))
		publish(t, r.s, r.ctx, r.draft("main", robustHead+`<startEvent id="s"/><callActivity id="open" calledElement="quick"><multiInstanceLoopCharacteristics isSequential="`+seq+`"><loopCardinality>3</loopCardinality></multiInstanceLoopCharacteristics></callActivity><userTask id="x" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="open"/><sequenceFlow id="2" sourceRef="open" targetRef="x"/><sequenceFlow id="4" sourceRef="x" targetRef="e"/>`+flowEnd))
		c := r.start("main")
		if c.Instance.Tokens[0].Node != "x" {
			t.Error("the case returned is an old one")
		}
		ks, _ := r.s.S.FindCases(r.ctx, store.CaseFilter{ParentID: c.ID})
		if got := r.reload(c.ID); len(ks) != 3 || len(got.Instance.Tokens) != 1 || got.Instance.Tokens[0].Node != "x" || len(inbox(t, r.s, r.ctx, clerk, c.ID)) != 1 {
			t.Error(seq, len(ks))
		}
	}
}

func TestMovedCaseKeepsItsDeadlines(t *testing.T) {
	flow := func(id string) string {
		if id == "" {
			return robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="e"/>` + flowEnd
		}
		return robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/><boundaryEvent id="` + id + `" attachedToRef="a"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="e"/><sequenceFlow id="3" sourceRef="` + id + `" targetRef="chase"/><sequenceFlow id="4" sourceRef="chase" targetRef="e"/>` + flowEnd
	}
	for _, x := range [][2]string{{"", "late"}, {"late", "late2"}} {
		r := newRobust(t)
		v1 := r.draft("m", flow(x[0]))
		publish(t, r.s, r.ctx, v1)
		c := r.start("m")
		v2 := r.draft("m", flow(x[1]))
		publish(t, r.s, r.ctx, v2)
		res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2})
		if err != nil || res.OK != 1 {
			t.Fatal(err, res)
		}
		r.now = r.now.Add(72 * time.Hour)
		n, err := r.s.RunTimers(r.ctx)
		if tokenAt(t, r.s, r.ctx, c.ID, "chase") == nil {
			t.Errorf("%q -> %q: the deadline is not kept, fired %d %v", x[0], x[1], n, err)
		}
	}
}

func TestMovedCaseBeginsAStepOfAnotherKindAnew(t *testing.T) {
	r := newRobust(t)
	v1 := r.draft("m", robustHead+`<startEvent id="s"/><userTask id="a" cm:role="clerk"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="e"/>`+flowEnd)
	publish(t, r.s, r.ctx, v1)
	c := r.start("m")
	v2 := r.draft("m", robustHead+`<startEvent id="s"/><serviceTask id="a" cm:url="http://x.example"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="e"/>`+flowEnd)
	publish(t, r.s, r.ctx, v2)
	dry, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, DryRun: true})
	t.Log("without a mapping:", err, dry.Unmapped)
	res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: map[string]string{"a": "a"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", res.Cases)
	if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
		t.Fatal(err)
	}
	if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
		t.Errorf("calls %d", r.call.calls.Load())
	}
}

func TestLosingARaceIsTriedAgain(t *testing.T) {
	flow := robustHead + `<startEvent id="s"/><intermediateCatchEvent id="w" name="go"><signalEventDefinition/></intermediateCatchEvent><userTask id="x" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="w"/><sequenceFlow id="2" sourceRef="w" targetRef="x"/><sequenceFlow id="3" sourceRef="x" targetRef="e"/>` + flowEnd
	r, u := newBusy(t)
	v1 := r.draft("m", flow)
	publish(t, r.s, r.ctx, v1)
	a := r.start("m")
	u.times[a.ID] = 1
	if err := r.s.Signal(r.ctx, admin, "go", nil); err != nil {
		t.Errorf("signal: %v", err)
	}
	publish(t, r.s, r.ctx, r.draft("thrower", robustHead+`<startEvent id="s"/><intermediateThrowEvent id="m" name="go"><signalEventDefinition/></intermediateThrowEvent><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="m"/><sequenceFlow id="2" sourceRef="m" targetRef="e"/>`+flowEnd))
	u.times[a.ID] = 1
	if _, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "thrower"}); err != nil {
		t.Errorf("start: %v", err)
	}
	b := r.start("m")
	v2 := r.draft("m", flow+" ")
	publish(t, r.s, r.ctx, v2)
	u.times[b.ID] = 1
	res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, CaseIDs: []string{b.ID}})
	if err != nil || res.Failed > 0 {
		t.Errorf("migrate: %v %+v", err, res.Cases)
	}
}

func TestSignalReachesItsOwnCase(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><parallelGateway id="f"/><intermediateCatchEvent id="w" name="go"><signalEventDefinition/></intermediateCatchEvent><userTask id="a" cm:role="clerk"/><intermediateThrowEvent id="m" name="go"><signalEventDefinition/></intermediateThrowEvent><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="f"/><sequenceFlow id="2" sourceRef="f" targetRef="w"/><sequenceFlow id="3" sourceRef="f" targetRef="a"/><sequenceFlow id="4" sourceRef="a" targetRef="m"/><sequenceFlow id="5" sourceRef="m" targetRef="e"/><sequenceFlow id="6" sourceRef="w" targetRef="e"/>`+flowEnd))
	c := r.start("m")
	if _, err := r.s.Complete(r.ctx, clerk, inbox(t, r.s, r.ctx, clerk, c.ID)[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
		t.Error("waits for its own signal")
	}
}

func newBusy(t *testing.T) (*robust, *busy) {
	r := newRobust(t)
	b := &busy{Store: r.s.S, times: map[string]int{}}
	r.s.S = b
	return r, b
}

func (r *robust) reload(id string) *store.Case {
	r.Helper()
	c, err := r.s.S.GetCase(r.ctx, id)
	if err != nil {
		r.Fatal(err)
	}
	return c
}

// The case waits for the signal it sends itself, and comes round to it again.
func TestSignalInALoopEnds(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><exclusiveGateway id="g"/><intermediateCatchEvent id="w" name="go"><signalEventDefinition/></intermediateCatchEvent><intermediateThrowEvent id="m" name="go"><signalEventDefinition/></intermediateThrowEvent>
<sequenceFlow id="1" sourceRef="s" targetRef="g"/><sequenceFlow id="2" sourceRef="g" targetRef="w"/><sequenceFlow id="3" sourceRef="w" targetRef="m"/><sequenceFlow id="4" sourceRef="m" targetRef="g"/>`+flowEnd))
	a := r.start("m")
	if err := r.s.Signal(r.ctx, admin, "go", nil); err != nil {
		t.Fatal(err)
	}
	if tokenAt(t, r.s, r.ctx, a.ID, "w") == nil {
		t.Error("one case alone waits for the next signal")
	}
	r.start("m")
	if err := r.s.Signal(r.ctx, admin, "go", nil); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("two cases that send each other on for ever: %v", err)
	}
}

// A reminder that came already does not come again in the new version.
func TestMovedCaseIsNotRemindedTwice(t *testing.T) {
	flow := func(id string) string {
		return robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/><boundaryEvent id="` + id + `" attachedToRef="a" cancelActivity="false"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="e"/><sequenceFlow id="3" sourceRef="` + id + `" targetRef="chase"/><sequenceFlow id="4" sourceRef="chase" targetRef="e"/>` + flowEnd
	}
	r := newRobust(t)
	v1 := r.draft("m", flow("late"))
	publish(t, r.s, r.ctx, v1)
	c := r.start("m")
	r.now = r.now.Add(25 * time.Hour)
	if _, err := r.s.RunTimers(r.ctx); err != nil {
		t.Fatal(err)
	}
	v2 := r.draft("m", flow("late2"))
	publish(t, r.s, r.ctx, v2)
	if res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2}); err != nil || res.OK != 1 {
		t.Fatal(err, res)
	}
	r.now = r.now.Add(72 * time.Hour)
	if _, err := r.s.RunTimers(r.ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(r.reload(c.ID).Instance.Tokens); n != 2 {
		t.Errorf("%d ways, want the step and one reminder", n)
	}
}

// Retry after a cancelled sub-case opens a new one.
func TestRetryOpensANewSubCase(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("kid", kidFlow))
	publish(t, r.s, r.ctx, r.draft("main", robustHead+`<startEvent id="s"/><callActivity id="open" calledElement="kid"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="open"/><sequenceFlow id="2" sourceRef="open" targetRef="e"/>`+flowEnd))
	c := r.start("main")
	kids := func() []*store.Case {
		ks, err := r.s.S.FindCases(r.ctx, store.CaseFilter{ParentID: c.ID})
		if err != nil {
			t.Fatal(err)
		}
		return ks
	}
	if _, err := r.s.Cancel(r.ctx, admin, kids()[0].ID, "by mistake"); err != nil {
		t.Fatal(err)
	}
	inc := r.open(c.ID)
	if len(inc) != 1 {
		t.Fatalf("%d incidents", len(inc))
	}
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	for _, k := range kids() {
		if k.Instance.Status == engine.Running {
			if _, err := r.s.Complete(r.ctx, clerk, inbox(t, r.s, r.ctx, clerk, k.ID)[0].ID, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := r.reload(c.ID); len(kids()) != 2 || got.Instance.Status != engine.Completed || got.Incidents != 0 {
		t.Error(len(kids()), got.Instance.Status, got.Incidents)
	}
	// cancelling the case above does not make an incident of it
	d := r.start("main")
	if got, err := r.s.Cancel(r.ctx, admin, d.ID, "done with it"); err != nil || got.Incidents != 0 {
		t.Error(err)
	}
}

// What a case waits for is still known after it was saved again.
func TestCaseSavedAgainStillWaits(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><parallelGateway id="f"/><intermediateCatchEvent id="w" name="go"><signalEventDefinition/></intermediateCatchEvent><userTask id="a" cm:role="clerk"/><userTask id="b" cm:role="clerk"/><userTask id="c" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="f"/><sequenceFlow id="2" sourceRef="f" targetRef="w"/><sequenceFlow id="3" sourceRef="f" targetRef="a"/><sequenceFlow id="4" sourceRef="a" targetRef="b"/><sequenceFlow id="5" sourceRef="b" targetRef="c"/><sequenceFlow id="6" sourceRef="c" targetRef="e"/><sequenceFlow id="7" sourceRef="w" targetRef="e"/>`+flowEnd))
	c := r.start("m")
	for i := range 3 {
		subs, err := r.s.S.FindSubscriptions(r.ctx, "signal", "go")
		if err != nil || len(subs) != 1 {
			t.Fatalf("saved %d times: %v %v", i+1, subs, err)
		}
		if _, err := r.s.Complete(r.ctx, clerk, inbox(t, r.s, r.ctx, clerk, c.ID)[0].ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.s.Signal(r.ctx, admin, "go", nil); err != nil {
		t.Fatal(err)
	}
	if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
		t.Error("the signal did not reach the case")
	}
	if subs, _ := r.s.S.FindSubscriptions(r.ctx, "signal", "go"); len(subs) != 0 {
		t.Error("a closed case waits for nothing", subs)
	}
}

// A plain no is asked again as a new call: the data is corrected then. After
// anything else nobody knows what was done, so the key stays.
func TestKeyAfterAFailure(t *testing.T) {
	for status, same := range map[int]bool{422: false, 503: true, 0: true} {
		r := newRobust(t)
		h := &keyed{do: func(int) (map[string]any, error) {
			return nil, engine.TurnedDown(status, errors.New("no"))
		}}
		r.s.E.H = h
		publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example" cm:retries="1"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="ask"/><sequenceFlow id="2" sourceRef="ask" targetRef="e"/>`+flowEnd))
		c := r.start("call")
		if _, err := r.s.RunJobs(r.ctx, "w", 1); err != nil {
			t.Fatal(err)
		}
		if _, err := r.s.ResolveIncident(r.ctx, admin, r.open(c.ID)[0].ID, "retry", "", nil, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := r.s.RunJobs(r.ctx, "w", 1); err != nil {
			t.Fatal(err)
		}
		if len(h.keys) != 2 || (h.keys[0] == h.keys[1]) != same {
			t.Errorf("HTTP %d: keys %v", status, h.keys)
		}
	}
}
