package engine

import (
	"context"
	"errors"
	"testing"
)

const sigDef = `<signalEventDefinition signalRef="stopit"/>`

// The decision stops the inspection that runs beside it (nothing follows on the
// inspection's edge) and then the letter is written.
func TestSignalStopsTheOtherWay(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="f"/><userTask id="inspect"/><boundaryEvent id="b" attachedToRef="inspect">`+sigDef+`</boundaryEvent>
	<userTask id="decide"/><intermediateThrowEvent id="th">`+sigDef+`</intermediateThrowEvent><userTask id="letter"/><endEvent id="e"/><endEvent id="e2"/>`+
		flow("1", "s", "f")+flow("2", "f", "inspect")+flow("3", "f", "decide")+flow("4", "decide", "th")+flow("5", "th", "letter")+flow("6", "letter", "e")+flow("7", "inspect", "e2"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	fx := done(t, e, p, in, "decide", nil)
	if waiting(in, "letter") == nil {
		t.Fatalf("the letter is never written: case %s, tokens %v, completed=%v", in.Status, toks(in), fx.Completed)
	}
}

// the same inside a part
func TestSignalStopsTheOtherWayOfAPart(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><subProcess id="sub"><startEvent id="s1"/><parallelGateway id="f"/><userTask id="inspect"/><boundaryEvent id="b" attachedToRef="inspect">`+sigDef+`</boundaryEvent>
	<userTask id="decide"/><intermediateThrowEvent id="th">`+sigDef+`</intermediateThrowEvent><userTask id="letter"/><endEvent id="e1"/><endEvent id="e2"/>`+
		flow("1", "s1", "f")+flow("2", "f", "inspect")+flow("3", "f", "decide")+flow("4", "decide", "th")+flow("5", "th", "letter")+flow("6", "letter", "e1")+flow("7", "inspect", "e2")+`</subProcess><userTask id="after"/><endEvent id="e"/>`+
		flow("a", "s", "sub")+flow("b1", "sub", "after")+flow("c", "after", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	done(t, e, p, in, "decide", nil)
	if waiting(in, "letter") == nil {
		t.Fatalf("the letter is never written: case %s, tokens %v", in.Status, toks(in))
	}
	if waiting(in, "after") != nil {
		t.Fatalf("goes on before the letter: %v", toks(in))
	}
}

// Rework goes back to an inclusive gateway; beside it documents are collected.
func TestTwoJoinsOfOneLoop(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="fork"/><userTask id="a"/><userTask id="b"/><inclusiveGateway id="M"/><userTask id="c"/><inclusiveGateway id="J"/><userTask id="check"/><exclusiveGateway id="g" default="ok"/><endEvent id="e"/>`+
		flow("0", "s", "fork")+flow("1", "fork", "a")+flow("2", "fork", "b")+flow("3", "a", "M")+flow("4", "M", "c")+flow("5", "c", "J")+flow("6", "b", "J")+flow("7", "J", "check")+flow("8", "check", "g")+flow("ok", "g", "e")+cflow("9", "g", "M", "rework == true"))
	e := eng()
	for _, order := range [][]string{{"a", "b"}, {"b", "a"}} {
		in, _ := begin(t, e, p, map[string]any{"rework": false})
		var fx *Effects
		for _, n := range order {
			fx = done(t, e, p, in, n, nil)
		}
		if waiting(in, "c") == nil {
			t.Errorf("%v: c is not asked: %v incidents %v", order, toks(in), fx.Incidents)
			if len(fx.Incidents) > 0 {
				fx, err := e.Retry(context.Background(), p, in, fx.Incidents[0].TokenID, "op")
				t.Log("after retry:", toks(in), fx.Incidents, err)
			}
			continue
		}
		done(t, e, p, in, "c", nil)
		done(t, e, p, in, "check", nil)
		t.Log(order, in.Status, toks(in))
	}
}

// A stuck case is moved to the new version, its done step to the next one, which has the same name.
func TestDoneStepMovedToANewOneOfTheSameName(t *testing.T) {
	old := proc(t, `<startEvent id="s"/><userTask id="a1" name="Approve"/><userTask id="pay" name="Pay"/><endEvent id="e"/>`+flow("1", "s", "a1")+cflow("2", "a1", "pay", "way == 1")+flow("3", "pay", "e"))
	nw := proc(t, `<startEvent id="s"/><userTask id="a1" name="Approve"/><userTask id="a2" name="Approve"/><userTask id="pay" name="Pay"/><endEvent id="e"/>`+flow("1", "s", "a1")+flow("2", "a1", "a2")+flow("3", "a2", "pay")+flow("4", "pay", "e"))
	e := eng()
	in, _ := begin(t, e, old, map[string]any{"way": 3})
	done(t, e, old, in, "a1", nil)
	fx, err := e.MoveTokens(context.Background(), old, nw, in, map[string]string{in.Tokens[0].ID: "a2"}, "op")
	if err != nil || waiting(in, "a2") == nil {
		t.Fatalf("a2 was skipped: %v work %v %v", toks(in), works(fx), err)
	}
}

// Opinions are asked for (some of them) and summed up, beside it the fee is
// paid; after that a check may send all of it round again.
func opinions(pay string) string {
	return `<startEvent id="s"/><exclusiveGateway id="m"/><parallelGateway id="fork"/><inclusiveGateway id="some" default="d"/><userTask id="legal"/><userTask id="tech"/><inclusiveGateway id="J"/><userTask id="sum"/>` + pay +
		`<parallelGateway id="both"/><userTask id="check"/><exclusiveGateway id="g" default="ok"/><endEvent id="e"/>` +
		flow("0", "s", "m") + flow("1", "m", "fork") + flow("2", "fork", "some") + flow("d", "some", "legal") + cflow("3", "some", "tech", "needTech == true") + cflow("3b", "some", "legal", "needTech == true") +
		flow("4", "legal", "J") + flow("5", "tech", "J") + flow("6", "J", "sum") + flow("7", "sum", "both") + flow("8", "fork", "pay") + flow("9", "pay", "both") + flow("10", "both", "check") + flow("11", "check", "g") + flow("ok", "g", "e") + cflow("12", "g", "m", "rework == true")
}

func TestJoinInALoopMindsOnlyThisRound(t *testing.T) {
	e := eng()
	p := proc(t, opinions(`<userTask id="pay"/>`))
	in, _ := begin(t, e, p, map[string]any{"needTech": true, "rework": false})
	done(t, e, p, in, "legal", nil)
	done(t, e, p, in, "tech", nil)
	if waiting(in, "sum") == nil {
		t.Errorf("both opinions are in, nobody is asked to sum up: %v", toks(in))
	}
}

// The fee is known once the opinions are summed up: this one never ends.
func TestJoinInALoopBesideAWaitForIt(t *testing.T) {
	e := eng()
	p := proc(t, opinions(`<intermediateCatchEvent id="pay"><conditionalEventDefinition><condition>feeKnown == true</condition></conditionalEventDefinition></intermediateCatchEvent>`))
	in, _ := begin(t, e, p, map[string]any{"needTech": true, "rework": false})
	done(t, e, p, in, "legal", nil)
	fx := done(t, e, p, in, "tech", nil)
	if waiting(in, "sum") == nil {
		t.Errorf("hangs, nobody is told: %v incidents %v", toks(in), fx.Incidents)
	}
}

// The step a case is stuck at is gone in the new version: it is moved to
// another step of the same name, which was there before.
func TestDoneStepMovedToAnotherApproval(t *testing.T) {
	old := proc(t, `<startEvent id="s"/><userTask id="head" name="Approve"/><userTask id="director" name="Approve"/><userTask id="pay" name="Pay"/><endEvent id="e"/>`+flow("1", "s", "head")+cflow("2", "head", "director", "way == 1")+flow("3", "director", "pay")+flow("4", "pay", "e"))
	nw := proc(t, `<startEvent id="s"/><userTask id="director" name="Approve"/><userTask id="pay" name="Pay"/><endEvent id="e"/>`+flow("1", "s", "director")+flow("3", "director", "pay")+flow("4", "pay", "e"))
	e := eng()
	in, _ := begin(t, e, old, map[string]any{"way": 3})
	done(t, e, old, in, "head", nil)
	was := toks(in)
	fx, err := e.MoveTokens(context.Background(), old, nw, in, map[string]string{in.Tokens[0].ID: "director"}, "op")
	if err != nil || waiting(in, "director") == nil {
		t.Fatalf("was %v; the director is never asked: %v work %v %v", was, toks(in), works(fx), err)
	}
}

// Conditions on the ways out of a step, one about an optional field.
func TestEmptyFieldTakesTheOtherWay(t *testing.T) {
	for _, tc := range []struct{ name, attr, flows string }{
		{"default", ` default="d"`, flow("d", "a", "c")}, {"other way", "", flow("d", "a", "c")},
	} {
		p := proc(t, `<startEvent id="s"/><userTask id="a"`+tc.attr+`/><userTask id="b"/><userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "a")+cflow("2", "a", "b", "amount > 100")+tc.flows+flow("4", "b", "e")+flow("5", "c", "e"))
		e := eng()
		in, _ := begin(t, e, p, nil)
		if fx := done(t, e, p, in, "a", nil); waiting(in, "c") == nil {
			t.Errorf("%s: %v %v", tc.name, toks(in), fx.Incidents)
		}
	}
}

// Two ways into one flow count for two at a parallel join.
func TestOneWayTwiceIsNotTwoWays(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="f"/><userTask id="a"/><userTask id="b"/><boundaryEvent id="late" attachedToRef="a" cancelActivity="false"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
	<userTask id="chase"/><exclusiveGateway id="m"/><parallelGateway id="j"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "f")+flow("2", "f", "a")+flow("3", "f", "b")+flow("4", "a", "m")+flow("5", "late", "chase")+flow("6", "chase", "m")+flow("7", "m", "j")+flow("8", "b", "j")+flow("9", "j", "c")+flow("10", "c", "e"))
	e, ctx := eng(), context.Background()
	in, fx := begin(t, e, p, nil)
	if _, err := e.FireTimer(ctx, p, in, fx.NewTimers[0]); err != nil {
		t.Fatal(err)
	}
	done(t, e, p, in, "a", nil)
	done(t, e, p, in, "chase", nil)
	if waiting(in, "c") != nil {
		t.Errorf("b is not done and c is asked: %v", toks(in))
	}
}

const nested = `<startEvent id="s"/><exclusiveGateway id="m"/><inclusiveGateway id="split"/><userTask id="a"/><inclusiveGateway id="split2"/><userTask id="b"/><userTask id="c"/>
		<inclusiveGateway id="inner"/><inclusiveGateway id="outer"/><userTask id="check"/><exclusiveGateway id="g" default="ok"/><endEvent id="e"/>`

// A case that stood in the loop of joins when the new program was put in place.
func TestLoopOfJoinsSavedBefore(t *testing.T) {
	p := proc(t, nested+
		flow("0", "s", "m")+flow("1", "m", "split")+cflow("2", "split", "a", "true")+cflow("3", "split", "split2", "true")+cflow("4", "split2", "b", "true")+cflow("5", "split2", "c", "true")+
		flow("6", "b", "inner")+flow("7", "c", "inner")+flow("8", "inner", "outer")+flow("9", "a", "outer")+flow("10", "outer", "check")+flow("11", "check", "g")+flow("ok", "g", "e")+cflow("12", "g", "m", "rework == true"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"rework": false})
	done(t, e, p, in, "b", nil)
	done(t, e, p, in, "a", nil)
	for _, x := range in.Tokens { // as saved then
		x.Via = ""
	}
	fx := done(t, e, p, in, "c", nil)
	if waiting(in, "check") == nil && waiting(in, "outer") == nil || len(fx.Incidents) > 0 {
		t.Fatalf("stuck: %v %v", toks(in), fx.Incidents)
	}
}

// What the repair costs: b may come by the way a has come by, or by one of its own.
func TestJoinWaitsForOneWithTwoWays(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><inclusiveGateway id="split"/><userTask id="a"/><userTask id="b"/><exclusiveGateway id="g" default="7"/><exclusiveGateway id="m"/><inclusiveGateway id="j"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "split")+cflow("2", "split", "a", "true")+cflow("3", "split", "b", "true")+flow("4", "a", "m")+flow("5", "b", "g")+cflow("6", "g", "m", "x == true")+flow("7", "g", "j")+flow("8", "m", "j")+flow("9", "j", "c")+flow("10", "c", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	done(t, e, p, in, "a", nil)
	if waiting(in, "c") != nil {
		t.Error("joined before b")
	}
}

// A call that failed is given up; its step is gone in the new version and the
// case goes to another call of the same name: that is not the same call.
func TestKeyIsNotForAnotherCall(t *testing.T) {
	old := proc(t, `<startEvent id="s"/><serviceTask id="toErp" name="Send" cm:url="http://erp"/><serviceTask id="toBank" name="Send" cm:url="http://bank"/><endEvent id="e"/>`+flow("1", "s", "toErp")+flow("2", "toErp", "toBank")+flow("3", "toBank", "e"))
	nw := proc(t, `<startEvent id="s"/><serviceTask id="toBank" name="Send" cm:url="http://bank"/><endEvent id="e"/>`+flow("1", "s", "toBank")+flow("3", "toBank", "e"))
	e, ctx := eng(), context.Background()
	in, fx := begin(t, e, old, nil)
	in.Tokens[0].Key = "key-of-erp" // as ops.giveUp does
	if _, err := e.FailJob(ctx, old, in, fx.NewJobs[0].TokenID, errors.New("503")); err != nil {
		t.Fatal(err)
	}
	fx, err := e.MoveTokens(ctx, old, nw, in, map[string]string{in.Tokens[0].ID: "toBank"}, "op")
	if err != nil || len(fx.NewJobs) != 1 || fx.NewJobs[0].Key != "" {
		t.Fatalf("the call to the bank goes out under %q %v", fx.NewJobs[0].Key, err)
	}
}

// Something wrong in a field is told, also when another one is empty.
func TestWrongValueBesideAnEmptyField(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="a" default="d"/><userTask id="b"/><userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "a")+cflow("2", "a", "b", `amount &gt; 100 and note != 'x'`)+flow("d", "a", "c")+flow("4", "b", "e")+flow("5", "c", "e"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"amount": "250"})
	if fx := done(t, e, p, in, "a", nil); len(fx.Incidents) != 1 {
		t.Errorf("%v %v", toks(in), fx.Incidents)
	}
}

// Who helps a join on that one way reached twice does not let it through.
func TestStuckJoinCountsWays(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="f"/><userTask id="a"/><userTask id="b"/><boundaryEvent id="late" attachedToRef="a" cancelActivity="false"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
	<exclusiveGateway id="g" default="8"/><endEvent id="gone"/><userTask id="chase"/><exclusiveGateway id="m"/><parallelGateway id="j"/><userTask id="c"/><endEvent id="e"/>`+
		flow("1", "s", "f")+flow("2", "f", "a")+flow("3", "f", "b")+flow("4", "a", "m")+flow("5", "late", "chase")+flow("6", "chase", "m")+flow("7", "m", "j")+flow("b", "b", "g")+flow("8", "g", "j")+cflow("x", "g", "gone", "off == true")+flow("9", "j", "c")+flow("10", "c", "e"))
	e, ctx := eng(), context.Background()
	in, fx := begin(t, e, p, nil)
	if _, err := e.FireTimer(ctx, p, in, fx.NewTimers[0]); err != nil {
		t.Fatal(err)
	}
	done(t, e, p, in, "a", nil)
	done(t, e, p, in, "chase", nil)
	fx = done(t, e, p, in, "b", map[string]any{"off": true})
	if len(fx.Incidents) != 1 {
		t.Fatalf("nobody is told: %v", toks(in))
	}
	if _, err := e.Retry(ctx, p, in, fx.Incidents[0].TokenID, "op"); err != nil || waiting(in, "c") != nil {
		t.Fatalf("b went elsewhere and c is asked: %v %v", toks(in), err)
	}
}
