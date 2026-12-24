package engine

import (
	"context"
	"testing"
	"time"
)

// One of the chosen ways ends elsewhere, after the other already waits at the
// joining gateway: the case goes on, it does not wait for ever.
func TestInclusiveJoinGoesOnWhenAWayEndsElsewhere(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><inclusiveGateway id="split"/><userTask id="a"/><userTask id="b"/><exclusiveGateway id="g" default="7"/>
	<endEvent id="stop"/><inclusiveGateway id="join"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "split")+cflow("2", "split", "a", "true")+cflow("3", "split", "b", "true")+flow("4", "a", "join")+
		flow("5", "b", "g")+cflow("6", "g", "join", "ok == true")+flow("7", "g", "stop")+flow("8", "join", "c")+flow("9", "c", "e"))
	e, ctx := eng(), context.Background()
	in, _, err := e.Start(ctx, p, "i", "v", "", map[string]any{"ok": false})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.CompleteTask(ctx, p, in, waiting(in, "a").ID, "u", nil); err != nil {
		t.Fatal(err)
	}
	if waiting(in, "c") != nil {
		t.Fatal("b can still arrive: joined too early")
	}
	fx, err := e.CompleteTask(ctx, p, in, waiting(in, "b").ID, "u", nil)
	if err != nil {
		t.Fatal(err)
	}
	if waiting(in, "c") == nil || len(fx.NewWork) != 1 {
		t.Fatalf("the case hangs: %s %+v", in.Status, in.Tokens[0])
	}
}

// The same when the other way is taken away: by a deadline, here.
func TestInclusiveJoinGoesOnWhenAWayIsCancelled(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><inclusiveGateway id="split"/><userTask id="a"/><userTask id="b"/>
	<boundaryEvent id="late" attachedToRef="b"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
	<endEvent id="stop"/><inclusiveGateway id="join"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "split")+cflow("2", "split", "a", "true")+cflow("3", "split", "b", "true")+flow("4", "a", "join")+
		flow("5", "b", "join")+flow("7", "late", "stop")+flow("8", "join", "c")+flow("9", "c", "e"))
	e, ctx := eng(), context.Background()
	in, fx, err := e.Start(ctx, p, "i", "v", "", nil)
	if err != nil || len(fx.NewTimers) != 1 {
		t.Fatal(err, fx.NewTimers)
	}
	if _, err := e.CompleteTask(ctx, p, in, waiting(in, "a").ID, "u", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.FireTimer(ctx, p, in, fx.NewTimers[0]); err != nil {
		t.Fatal(err)
	}
	if waiting(in, "c") == nil {
		t.Fatalf("the case hangs: %+v", in.Tokens[0])
	}
}

// A step after a wait for a value cannot run: an incident, not a lost case.
func TestFailureAfterAConditionIsAnIncident(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="fork"/><userTask id="a"/>
	<intermediateCatchEvent id="paid"><conditionalEventDefinition><condition>paid == true</condition></conditionalEventDefinition></intermediateCatchEvent>
	<exclusiveGateway id="g"/><userTask id="x"/><userTask id="z"/><endEvent id="e"/>`+
		flow("1", "s", "fork")+flow("2", "fork", "a")+flow("3", "fork", "paid")+flow("4", "paid", "g")+
		cflow("5", "g", "x", "way == 1")+cflow("6", "g", "z", "way == 2")+flow("7", "x", "e")+flow("8", "z", "e")+flow("9", "a", "e"))
	e, ctx := eng(), context.Background()
	in, _, err := e.Start(ctx, p, "i", "v", "", map[string]any{"way": 3})
	if err != nil {
		t.Fatal(err)
	}
	fx, err := e.CompleteTask(ctx, p, in, waiting(in, "a").ID, "u", map[string]any{"paid": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(fx.Incidents) != 1 || waiting(in, "g") == nil {
		t.Fatalf("lost without a word: %s, tokens %d, incidents %d", in.Status, len(in.Tokens), len(fx.Incidents))
	}
}

// The deadline of a step that is done never strikes the next step.
func TestDeadlineOfADoneStepIsNotTheNextOnes(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="a"/>
	<boundaryEvent id="late" attachedToRef="a"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
	<userTask id="b"/><userTask id="chase"/><endEvent id="e"/>`+
		flow("1", "s", "a")+flow("2", "a", "b")+flow("3", "b", "e")+flow("4", "late", "chase")+flow("5", "chase", "e"))
	e, ctx := eng(), context.Background()
	in, fx, err := e.Start(ctx, p, "i", "v", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	old := fx.NewTimers[0]
	if _, err := e.CompleteTask(ctx, p, in, waiting(in, "a").ID, "u", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.FireTimer(ctx, p, in, old); err != nil {
		t.Fatal(err)
	}
	if waiting(in, "b") == nil || waiting(in, "chase") != nil {
		t.Fatal("the deadline of a struck b")
	}
}

// The case moved to a version without this deadline: the timer is out of date.
func TestTimerOfAStepThatIsGone(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="a"/><endEvent id="e"/>`+flow("1", "s", "a")+flow("2", "a", "e"))
	e, ctx := eng(), context.Background()
	in, _, _ := e.Start(ctx, p, "i", "v", "", nil)
	fx, err := e.FireTimer(ctx, p, in, Timer{TokenID: waiting(in, "a").ID, Node: "late", DueAt: time.Now()})
	if err != nil || fx == nil || waiting(in, "a") == nil {
		t.Fatal(err)
	}
}

// Work begun and taken away in the same step was never there.
func TestNoWorkForAWayStoppedAtOnce(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="fork"/><userTask id="a"/><serviceTask id="call" cm:url="http://x.example"/><endEvent id="e"/>
	<endEvent id="stop"><terminateEventDefinition/></endEvent>`+
		flow("1", "s", "fork")+flow("2", "fork", "a")+flow("3", "fork", "call")+flow("4", "fork", "stop")+flow("5", "a", "e")+flow("6", "call", "e"))
	e, ctx := eng(), context.Background()
	in, fx, err := e.Start(ctx, p, "i", "v", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if in.Status != Completed || len(fx.NewWork) != 0 || len(fx.NewJobs) != 0 {
		t.Fatalf("%s with %d works and %d calls", in.Status, len(fx.NewWork), len(fx.NewJobs))
	}
}
