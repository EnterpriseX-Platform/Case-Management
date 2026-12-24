package engine

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

func works(fx *Effects) (out []string) {
	for _, w := range fx.NewWork {
		out = append(out, w.Node)
	}
	return
}
func toks(in *Instance) (out []string) {
	for _, x := range in.Tokens {
		out = append(out, x.Node+":"+string(x.Wait))
	}
	return
}

// Two chosen ways come to the joining gateway in the same go.
func TestTwoWaysReachAJoinAtOnce(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><inclusiveGateway id="split"/><sendTask id="mail"/><scriptTask id="calc"><script>x = 1</script></scriptTask>
		<inclusiveGateway id="join"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "split")+cflow("2", "split", "mail", "true")+cflow("3", "split", "calc", "true")+flow("4", "mail", "join")+flow("5", "calc", "join")+flow("6", "join", "c")+flow("7", "c", "e"))
	_, fx := begin(t, eng(), p, nil)
	if len(fx.NewWork) != 1 {
		t.Fatalf("c is asked %d times %v %v", len(fx.NewWork), works(fx), fx.Incidents)
	}
}

// An optional part inside an optional part, inside a loop for rework.
func TestJoinInsideAJoinInsideALoop(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><exclusiveGateway id="m"/><inclusiveGateway id="split"/><userTask id="a"/><inclusiveGateway id="split2"/><userTask id="b"/><userTask id="c"/>
		<inclusiveGateway id="inner"/><inclusiveGateway id="outer"/><userTask id="check"/><exclusiveGateway id="g" default="ok"/><endEvent id="e"/>`+
		flow("0", "s", "m")+flow("1", "m", "split")+cflow("2", "split", "a", "true")+cflow("3", "split", "split2", "true")+cflow("4", "split2", "b", "true")+cflow("5", "split2", "c", "true")+
		flow("6", "b", "inner")+flow("7", "c", "inner")+flow("8", "inner", "outer")+flow("9", "a", "outer")+flow("10", "outer", "check")+flow("11", "check", "g")+flow("ok", "g", "e")+cflow("12", "g", "m", "rework == true"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"rework": false})
	done(t, e, p, in, "a", nil)
	done(t, e, p, in, "b", nil)
	fx := done(t, e, p, in, "c", nil)
	t.Log("work", works(fx), "tokens", toks(in))
	fx = done(t, e, p, in, "check", nil)
	if in.Status != Completed {
		t.Fatalf("check done once, the case is %s, asked again: %v", in.Status, works(fx))
	}
}

// A stuck join moved to a version where it has another id.
func TestMovedStuckJoinKeepsWhoCame(t *testing.T) {
	ver := func(j string) *bpmn.Process {
		return proc(t, `<startEvent id="s"/><parallelGateway id="split"/><userTask id="a"/><userTask id="b"/><userTask id="x"/><exclusiveGateway id="g" default="gs"/><endEvent id="stop"/>
		<parallelGateway id="`+j+`"/><userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "split")+flow("2", "split", "a")+flow("3", "split", "b")+flow("4", "split", "x")+
			flow("5", "a", j)+flow("6", "b", j)+flow("7", "x", "g")+cflow("8", "g", j, "ok == true")+flow("gs", "g", "stop")+flow("9", j, "c")+flow("10", "c", "e"))
	}
	// the corrected version: only the two ways that always come are joined
	fixed := proc(t, `<startEvent id="s"/><parallelGateway id="split"/><userTask id="a"/><userTask id="b"/><userTask id="x"/><endEvent id="stop"/>
		<parallelGateway id="pj2"/><userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "split")+flow("2", "split", "a")+flow("3", "split", "b")+flow("4", "split", "x")+
		flow("5", "a", "pj2")+flow("6", "b", "pj2")+flow("7", "x", "stop")+flow("9", "pj2", "c")+flow("10", "c", "e"))
	e, p := eng(), ver("pj")
	in, _ := begin(t, e, p, map[string]any{"ok": false})
	for _, n := range []string{"a", "b", "x"} {
		done(t, e, p, in, n, nil)
	}
	t.Log(toks(in), in.Tokens[0].Came)
	to := map[string]string{}
	for _, x := range in.Tokens {
		to[x.ID] = "pj2"
	}
	fx, err := e.MoveTokens(context.Background(), ver("pj"), fixed, in, to, "op")
	if err != nil {
		t.Fatal(err)
	}
	if waiting(in, "c") == nil {
		t.Fatalf("both ways had come, still stuck: %v came=%d incidents=%v", toks(in), in.Tokens[0].Came, fx.Incidents)
	}
}

// A step that is done, or a call that was answered, moved to a version where it has another id.
func TestMovedDoneStepIsNotAskedAgain(t *testing.T) {
	ver := func(a, typ string) *bpmn.Process {
		return proc(t, `<startEvent id="s"/><`+typ+` id="`+a+`" name="Ask" cm:url="http://x"/><userTask id="b"/><endEvent id="e"/>`+flow("1", "s", a)+cflow("2", a, "b", "way == 1")+flow("3", "b", "e"))
	}
	e, ctx := eng(), context.Background()
	p := ver("a", "userTask")
	in, _ := begin(t, e, p, map[string]any{"way": 3})
	done(t, e, p, in, "a", nil)
	fx, _ := e.MoveTokens(ctx, p, ver("a2", "userTask"), in, map[string]string{in.Tokens[0].ID: "a2"}, "op")
	if len(fx.NewWork) > 0 {
		t.Errorf("done already, asked again: %v", works(fx))
	}

	p = ver("a", "serviceTask")
	in, jfx := begin(t, e, p, map[string]any{"way": 3})
	if _, err := e.CompleteJob(ctx, p, in, jfx.NewJobs[0].TokenID, nil); err != nil {
		t.Fatal(err)
	}
	fx, _ = e.MoveTokens(ctx, p, ver("a2", "serviceTask"), in, map[string]string{in.Tokens[0].ID: "a2"}, "op")
	if len(fx.NewJobs) > 0 {
		t.Errorf("the call was answered, made again: %+v", fx.NewJobs)
	}

	in, jfx = begin(t, e, p, map[string]any{"way": 3})
	in.Tokens[0].Key = "key1" // as ops.jobStopped does
	if _, err := e.FailJob(ctx, p, in, jfx.NewJobs[0].TokenID, errors.New("x")); err != nil {
		t.Fatal(err)
	}
	fx, _ = e.MoveTokens(ctx, p, ver("a2", "serviceTask"), in, map[string]string{in.Tokens[0].ID: "a2"}, "op")
	if len(fx.NewJobs) != 1 || fx.NewJobs[0].Key != "key1" {
		t.Errorf("made again under a new key: %+v", fx.NewJobs)
	}
}

// Conditions after a wait for a message see what the message brought.
func TestMessageCountsForTheWayOn(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><receiveTask id="r" cm:message="paid"/><userTask id="b"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "r")+cflow("2", "r", "b", "ok == true")+cflow("3", "r", "c", "ok != true")+flow("4", "b", "e")+flow("5", "c", "e"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"ok": false})
	_, n, err := e.Message(context.Background(), p, in, "paid", map[string]any{"ok": true})
	if err != nil || n != 1 || waiting(in, "b") == nil {
		t.Fatalf("ok is %v, but the case is at %v", in.Vars["ok"], toks(in))
	}
}

// A wait for a message, several times.
func TestSeveralMessagesAreOneStep(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><receiveTask id="r" cm:message="paid"><multiInstanceLoopCharacteristics><loopCardinality>2</loopCardinality></multiInstanceLoopCharacteristics></receiveTask><userTask id="b"/><endEvent id="e"/>`+
		flow("1", "s", "r")+flow("2", "r", "b")+flow("4", "b", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	var asked []string
	for range 2 {
		fx, _, err := e.Message(context.Background(), p, in, "paid", nil)
		if err != nil {
			t.Fatal(err)
		}
		asked = append(asked, works(fx)...)
	}
	for waiting(in, "b") != nil {
		done(t, e, p, in, "b", nil)
	}
	if len(asked) != 1 || in.Status != Completed {
		t.Fatalf("asked %v; %s %v", asked, in.Status, toks(in))
	}
}

// A step that is done is not taken back by its own edge.
func TestDoneStepHasNoEdge(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="a"/><boundaryEvent id="wd" attachedToRef="a"><messageEventDefinition messageRef="withdraw"/></boundaryEvent><userTask id="b"/><userTask id="w"/><endEvent id="e"/>`+
		flow("1", "s", "a")+cflow("2", "a", "b", "way == 1")+flow("3", "b", "e")+flow("4", "wd", "w")+flow("5", "w", "e"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"way": 3})
	done(t, e, p, in, "a", nil)
	_, n, _ := e.Message(context.Background(), p, in, "withdraw", nil)
	if n != 0 {
		t.Fatalf("a was done, its edge still struck: %v", toks(in))
	}
}

const miDeadline = `<userTask id="a"><multiInstanceLoopCharacteristics><loopCardinality>2</loopCardinality></multiInstanceLoopCharacteristics></userTask>
	<boundaryEvent id="late" attachedToRef="a"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><userTask id="chase"/><userTask id="b"/><endEvent id="e"/>`

// The deadline of a step done by several is over with the step.
func TestDeadlineOfSeveralEndsWithThem(t *testing.T) {
	e := eng()
	p := proc(t, `<startEvent id="s"/><exclusiveGateway id="m"/><exclusiveGateway id="g" default="ok"/>`+miDeadline+
		flow("1", "s", "m")+flow("1b", "m", "a")+flow("2", "a", "b")+flow("3", "b", "g")+flow("ok", "g", "e")+cflow("4", "g", "m", "again == true")+flow("5", "late", "chase")+flow("6", "chase", "e"))
	in, fx := begin(t, e, p, map[string]any{"again": true})
	old := fx.NewTimers[0]
	var x *Token
	for _, y := range in.Tokens {
		if y.MIInner {
			x = y
		}
	}
	if _, err := e.CompleteTask(context.Background(), p, in, x.ID, "u", nil); err != nil {
		t.Fatal(err)
	}
	for _, y := range in.Tokens {
		if y.MIInner {
			x = y
		}
	}
	fx, err := e.CompleteTask(context.Background(), p, in, x.ID, "u", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(fx.CancelTimers, old.TokenID) {
		t.Errorf("the deadline is not taken back: cancelled %v, the timer is of %s", fx.CancelTimers, old.TokenID)
	}
}
func TestDeadlineOfSeveralWithoutAWayOut(t *testing.T) {
	e := eng()
	p := proc(t, `<startEvent id="s"/>`+miDeadline+flow("1", "s", "a")+cflow("2", "a", "b", "way == 1")+flow("3", "b", "e")+flow("5", "late", "chase")+flow("6", "chase", "e"))
	in, fx := begin(t, e, p, map[string]any{"way": 3})
	old := fx.NewTimers[0]
	for i := 0; i < 2; i++ {
		for _, y := range slices.Clone(in.Tokens) {
			if y.MIInner {
				fx, _ = e.CompleteTask(context.Background(), p, in, y.ID, "u", nil)
				break
			}
		}
	}
	t.Log(toks(in), fx.CancelTimers)
	e.FireTimer(context.Background(), p, in, old)
	if waiting(in, "chase") != nil {
		t.Errorf("everybody answered in time, still late: %v", toks(in))
	}
}

// Somebody moves work out of a part of the flow.
func TestMoveOutOfAPart(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="first"/><subProcess id="sub"><startEvent id="s1"/><userTask id="u"/><endEvent id="e1"/>`+flow("i1", "s1", "u")+flow("i2", "u", "e1")+`</subProcess><userTask id="after"/><endEvent id="e"/>`+
		flow("1", "s", "first")+flow("2", "first", "sub")+flow("3", "sub", "after")+flow("4", "after", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	done(t, e, p, in, "first", nil)
	if _, err := e.MoveToken(context.Background(), p, in, waiting(in, "u").ID, "after", "op"); err != nil {
		t.Fatal(err)
	}
	fx := done(t, e, p, in, "after", nil)
	if in.Status != Completed {
		t.Fatalf("after was done, asked again: %v %v", works(fx), toks(in))
	}
}

// The same loop as in TestJoinInsideAJoinInsideALoop, while another way of the case waits for what check says.
func TestLoopOfJoinsBesideAWait(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="fork"/><intermediateCatchEvent id="w"><conditionalEventDefinition><condition>checked == true</condition></conditionalEventDefinition></intermediateCatchEvent>
		<exclusiveGateway id="m"/><inclusiveGateway id="split"/><userTask id="a"/><inclusiveGateway id="split2"/><userTask id="b"/><userTask id="c"/>
		<inclusiveGateway id="inner"/><inclusiveGateway id="outer"/><userTask id="check"/><exclusiveGateway id="g" default="ok"/><endEvent id="e"/>`+
		flow("s0", "s", "fork")+flow("s1", "fork", "w")+flow("s2", "w", "e")+
		flow("0", "fork", "m")+flow("1", "m", "split")+cflow("2", "split", "a", "true")+cflow("3", "split", "split2", "true")+cflow("4", "split2", "b", "true")+cflow("5", "split2", "c", "true")+
		flow("6", "b", "inner")+flow("7", "c", "inner")+flow("8", "inner", "outer")+flow("9", "a", "outer")+flow("10", "outer", "check")+flow("11", "check", "g")+flow("ok", "g", "e")+cflow("12", "g", "m", "rework == true"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"rework": false})
	var fx *Effects
	for _, n := range []string{"a", "b", "c"} {
		fx = done(t, e, p, in, n, nil)
	}
	if waiting(in, "check") == nil {
		t.Fatalf("all did their part, nobody is asked and nobody is told: %v incidents %v", toks(in), fx.Incidents)
	}
}

// A condition that cannot be worked out.
func TestConditionNobodyCanWorkOut(t *testing.T) {
	for _, tc := range []struct{ name, attr, flows string }{
		{"default", ` default="d"`, flow("d", "a", "c")},
		{"other way", "", cflow("d", "a", "c", "true")},
	} {
		p := proc(t, `<startEvent id="s"/><userTask id="a"`+tc.attr+`/><userTask id="b"/><userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "a")+cflow("2", "a", "b", "amount > 100")+tc.flows+flow("4", "b", "e")+flow("5", "c", "e"))
		e := eng()
		in, _ := begin(t, e, p, map[string]any{"amount": "250"})
		if fx := done(t, e, p, in, "a", nil); len(fx.Incidents) == 0 {
			t.Errorf("%s: the case went to %v and nobody was told", tc.name, toks(in))
		}
	}
}

// Two ways of one part go on outside of it: neither is lost.
func TestTwoStepsMoveOutOfAPart(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><subProcess id="sub"><startEvent id="s1"/><parallelGateway id="f"/><userTask id="u"/><userTask id="v"/><endEvent id="e1"/>`+flow("i1", "s1", "f")+flow("i2", "f", "u")+flow("i3", "f", "v")+flow("i4", "u", "e1")+flow("i5", "v", "e1")+
		`</subProcess><userTask id="a"/><userTask id="b"/><endEvent id="e"/>`+flow("1", "s", "sub")+flow("2", "sub", "a")+flow("3", "a", "b")+flow("4", "b", "e"))
	e, ctx := eng(), context.Background()
	in, _ := begin(t, e, p, nil)
	if _, err := e.MoveTokens(ctx, p, p, in, map[string]string{waiting(in, "u").ID: "a", waiting(in, "v").ID: "b"}, "op"); err != nil {
		t.Fatal(err)
	}
	if waiting(in, "a") == nil || waiting(in, "b") == nil || len(in.Tokens) != 2 {
		t.Fatal(toks(in))
	}
	var part *PartError
	if _, err := e.MoveToken(ctx, p, in, waiting(in, "a").ID, "u", "op"); !errors.As(err, &part) {
		t.Fatalf("into the middle of a part: %v", err)
	}
}

// A signal reaches the other ways of its own case, but not who comes later.
func TestSignalWithinACase(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="f"/><intermediateCatchEvent id="w"><signalEventDefinition signalRef="go"/></intermediateCatchEvent><userTask id="a"/>
		<intermediateThrowEvent id="m"><signalEventDefinition signalRef="go"/></intermediateThrowEvent><intermediateCatchEvent id="w2"><signalEventDefinition signalRef="go"/></intermediateCatchEvent><userTask id="b"/><endEvent id="e"/>`+
		flow("1", "s", "f")+flow("2", "f", "w")+flow("3", "f", "a")+flow("4", "a", "m")+flow("5", "m", "w2")+flow("6", "w2", "e")+flow("7", "w", "b")+flow("8", "b", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	done(t, e, p, in, "a", nil)
	if waiting(in, "b") == nil || waiting(in, "w2") == nil {
		t.Fatal(toks(in))
	}
}
