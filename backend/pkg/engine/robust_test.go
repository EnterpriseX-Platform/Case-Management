package engine

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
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

// done answers the step a person does at node.
func done(t *testing.T, e *Engine, p *bpmn.Process, in *Instance, node string, vars map[string]any) *Effects {
	t.Helper()
	x := waiting(in, node)
	if x == nil {
		t.Fatalf("nothing waits at %s", node)
	}
	fx, err := e.CompleteTask(context.Background(), p, in, x.ID, "u", vars)
	if err != nil {
		t.Fatal(node, err)
	}
	return fx
}

func begin(t *testing.T, e *Engine, p *bpmn.Process, vars map[string]any) (*Instance, *Effects) {
	t.Helper()
	in, fx, err := e.Start(context.Background(), p, "i", "v", "", vars)
	if err != nil {
		t.Fatal(err)
	}
	return in, fx
}

// A way that comes by the deadline of a step still to be reached is waited for.
func TestJoinWaitsForAWayByADeadline(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="split"/><userTask id="a"/><userTask id="q"/><userTask id="b"/>
		<boundaryEvent id="late" attachedToRef="b"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
		<exclusiveGateway id="g" default="g1"/><endEvent id="stop"/><inclusiveGateway id="join"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "split")+flow("2", "split", "a")+flow("3", "split", "q")+flow("4", "a", "join")+flow("5", "q", "g")+flow("g1", "g", "b")+
		cflow("g2", "g", "join", "short == true")+flow("6", "b", "stop")+flow("7", "late", "join")+flow("8", "join", "c")+flow("9", "c", "e"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"short": false})
	done(t, e, p, in, "a", nil)
	fx := done(t, e, p, in, "q", nil)
	if waiting(in, "c") != nil {
		t.Fatal("went on though the deadline of b leads here")
	}
	if _, err := e.FireTimer(context.Background(), p, in, fx.NewTimers[0]); err != nil || waiting(in, "c") == nil {
		t.Fatal(err, "does not go on")
	}
	done(t, e, p, in, "c", nil)
	if in.Status != Completed {
		t.Fatal("c was asked twice")
	}
}

// The same by a link.
func TestJoinWaitsForAWayByALink(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="split"/><userTask id="a"/><userTask id="b"/>
		<intermediateThrowEvent id="out"><linkEventDefinition name="L"/></intermediateThrowEvent><intermediateCatchEvent id="back"><linkEventDefinition name="L"/></intermediateCatchEvent>
		<inclusiveGateway id="join"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "split")+flow("2", "split", "a")+flow("3", "split", "b")+flow("4", "a", "join")+flow("5", "b", "out")+flow("6", "back", "join")+flow("7", "join", "c")+flow("8", "c", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	done(t, e, p, in, "a", nil)
	if waiting(in, "c") != nil {
		t.Fatal("went on before b")
	}
	done(t, e, p, in, "b", nil)
	done(t, e, p, in, "c", nil)
	if in.Status != Completed {
		t.Fatal("c was asked twice")
	}
}

// Two merges that can each be reached from the other, by the way back.
func TestMergesInsideALoopGoOn(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><exclusiveGateway id="m"/><parallelGateway id="split"/><inclusiveGateway id="m1"/><userTask id="a"/><userTask id="b"/>
		<parallelGateway id="join"/><userTask id="c"/><exclusiveGateway id="g" default="g1"/><endEvent id="e"/>`+
		flow("0", "s", "m")+flow("1", "m", "split")+flow("2", "split", "m1")+flow("3", "split", "b")+flow("4", "m1", "a")+flow("5", "a", "join")+
		flow("6", "b", "join")+flow("7", "join", "c")+flow("8", "c", "g")+flow("g1", "g", "e")+cflow("g2", "g", "m", "rework == true"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"rework": true})
	for _, rework := range []bool{true, false} {
		if fx := done(t, e, p, in, "b", nil); len(fx.Incidents) > 0 {
			t.Fatal(fx.Incidents[0].Message)
		}
		done(t, e, p, in, "a", nil)
		done(t, e, p, in, "c", map[string]any{"rework": rework})
	}
	if in.Status != Completed {
		t.Fatal(in.Status)
	}
}

// An error of one of several calls ends the whole step by its boundary.
func TestErrorInOneOfSeveral(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><serviceTask id="b" cm:url="http://x"><multiInstanceLoopCharacteristics><loopCardinality>3</loopCardinality></multiInstanceLoopCharacteristics></serviceTask>
		<boundaryEvent id="err" attachedToRef="b"><errorEventDefinition/></boundaryEvent><userTask id="fix"/><endEvent id="e"/>`+
		flow("1", "s", "b")+flow("2", "b", "e")+flow("4", "err", "fix")+flow("5", "fix", "e"))
	e := eng()
	in, fx := begin(t, e, p, nil)
	if _, err := e.FailJob(context.Background(), p, in, fx.NewJobs[0].TokenID, &BPMNError{Code: "X"}); err != nil {
		t.Fatal(err)
	}
	if len(in.Tokens) != 1 {
		t.Fatalf("%d tokens: the others are still called", len(in.Tokens))
	}
	if done(t, e, p, in, "fix", nil); in.Status != Completed {
		t.Fatal(in.Status)
	}
}

// A terminate inside one round ends that round only.
func TestTerminateEndsOneRound(t *testing.T) {
	for _, seq := range []string{"true", "false"} {
		p := proc(t, `<startEvent id="s"/><subProcess id="b"><multiInstanceLoopCharacteristics isSequential="`+seq+`"><loopCardinality>2</loopCardinality></multiInstanceLoopCharacteristics>
			<startEvent id="s1"/><userTask id="u1"/><endEvent id="t1"><terminateEventDefinition/></endEvent>`+flow("i1", "s1", "u1")+flow("i2", "u1", "t1")+`</subProcess>
			<userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "b")+flow("2", "b", "c")+flow("3", "c", "e"))
		e := eng()
		in, _ := begin(t, e, p, nil)
		done(t, e, p, in, "u1", nil)
		if waiting(in, "c") != nil {
			t.Fatal("went on after one of two")
		}
		done(t, e, p, in, "u1", nil)
		if done(t, e, p, in, "c", nil); in.Status != Completed {
			t.Fatal(seq, in.Status)
		}
	}
}

// What was told upwards ended the part: nothing of it goes on.
func TestInterruptingEscalationStopsItsSender(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><subProcess id="b"><startEvent id="s1"/><intermediateThrowEvent id="th"><escalationEventDefinition escalationRef="X"/></intermediateThrowEvent><userTask id="u1"/><endEvent id="t1"/>`+
		flow("i1", "s1", "th")+flow("i2", "th", "u1")+flow("i3", "u1", "t1")+`</subProcess>
		<boundaryEvent id="esc" attachedToRef="b"><escalationEventDefinition escalationRef="X"/></boundaryEvent><userTask id="d"/><endEvent id="e"/>`+
		flow("1", "s", "b")+flow("2", "b", "e")+flow("4", "esc", "d")+flow("5", "d", "e"))
	e := eng()
	in, fx := begin(t, e, p, nil)
	if len(fx.NewWork) != 1 || waiting(in, "u1") != nil {
		t.Fatalf("%+v", fx.NewWork)
	}
	if done(t, e, p, in, "d", nil); in.Status != Completed {
		t.Fatal(in.Status)
	}
}

// No way out fits: somebody is told, and after the data is right the case goes
// on without the step being asked again. The default is for no other way only.
func TestStepWithoutAWayOut(t *testing.T) {
	flows := flow("1", "s", "a") + cflow("2", "a", "b", "way == 1") + flow("4", "b", "e") + flow("5", "c", "e")
	nodes := `<startEvent id="s"/><userTask id="b"/><userTask id="c"/><endEvent id="e"/>`
	e := eng()
	p := proc(t, nodes+`<userTask id="a"/>`+flows+cflow("3", "a", "c", "way == 2"))
	in, _ := begin(t, e, p, map[string]any{"way": 3})
	if fx := done(t, e, p, in, "a", nil); len(fx.Incidents) != 1 {
		t.Fatal("lost without a word")
	}
	in.Vars["way"] = 1
	if _, err := e.Retry(context.Background(), p, in, waiting(in, "a").ID, "op"); err != nil || waiting(in, "b") == nil {
		t.Fatal(err, "asked again instead of going on")
	}
	p = proc(t, nodes+`<userTask id="a" default="3"/>`+flows+flow("3", "a", "c"))
	for way, to := range map[int]string{1: "b", 2: "c"} {
		in, _ := begin(t, e, p, map[string]any{"way": way})
		if done(t, e, p, in, "a", nil); len(in.Tokens) != 1 || waiting(in, to) == nil {
			t.Fatalf("way %d leads to %d steps", way, len(in.Tokens))
		}
	}
}

func TestRetryKeepsOneDeadline(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><serviceTask id="b" cm:url="http://x"/><boundaryEvent id="late" cancelActivity="false" attachedToRef="b"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
		<userTask id="chase"/><endEvent id="e"/>`+flow("1", "s", "b")+flow("2", "b", "e")+flow("3", "late", "chase")+flow("4", "chase", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	id := waiting(in, "b").ID
	if _, err := e.FailJob(context.Background(), p, in, id, errors.New("down")); err != nil {
		t.Fatal(err)
	}
	fx, err := e.Retry(context.Background(), p, in, id, "op")
	if err != nil || len(fx.NewTimers) != 1 || !slices.Contains(fx.CancelTimers, id) || len(fx.NewJobs) != 1 {
		t.Fatalf("%v %+v", err, fx)
	}
}

// A join that waits for a way that ended: the one that is stuck is told, not
// the healthy one behind it, and moving it takes everybody who arrived along.
func TestStuckJoin(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="split"/><userTask id="a"/><userTask id="b"/><userTask id="b2"/><userTask id="x"/><exclusiveGateway id="g" default="gs"/>
		<endEvent id="stop"/><parallelGateway id="pj"/><inclusiveGateway id="ij"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "split")+flow("2", "split", "a")+flow("3", "split", "b")+flow("3b", "split", "b2")+flow("4", "split", "x")+
		flow("5", "a", "ij")+flow("6", "b", "pj")+flow("6b", "b2", "pj")+flow("7", "x", "g")+cflow("8", "g", "pj", "ok == true")+flow("gs", "g", "stop")+flow("p", "pj", "ij")+flow("9", "ij", "c")+flow("10", "c", "e"))
	e := eng()
	stuck := func() *Instance {
		in, _ := begin(t, e, p, map[string]any{"ok": false})
		var fx *Effects
		for _, n := range []string{"a", "b", "b2", "x"} {
			fx = done(t, e, p, in, n, nil)
		}
		if len(fx.Incidents) != 1 || fx.Incidents[0].Node != "pj" {
			t.Fatalf("%+v", fx.Incidents)
		}
		return in
	}
	in := stuck()
	if fx, err := e.Retry(context.Background(), p, in, waiting(in, "pj").ID, "op"); err != nil || len(fx.Incidents) != 1 || in.Status != Running {
		t.Fatal(err, "tried again it is as stuck as before")
	}
	if _, err := e.MoveToken(context.Background(), p, in, waiting(in, "pj").ID, "ij", "op"); err != nil {
		t.Fatal(err)
	}
	if done(t, e, p, in, "c", nil); in.Status != Completed {
		t.Fatal("somebody was left behind")
	}
	// the missing way comes after all: two arrived, it is the third
	in = stuck()
	in.Tokens = append(in.Tokens, &Token{ID: "x9", Node: "x", Wait: WaitUser})
	if done(t, e, p, in, "x", map[string]any{"ok": true}); waiting(in, "c") == nil {
		t.Fatal("all three arrived")
	}
	if done(t, e, p, in, "c", nil); in.Status != Completed {
		t.Fatal(in.Status)
	}
}
