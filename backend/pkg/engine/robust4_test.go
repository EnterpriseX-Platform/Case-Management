package engine

import (
	"context"
	"strings"
	"testing"
)

// an alternate stage ("Withdrawn"), entered by an action: nothing leads to it.
func TestStageEnteredByAnAction(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="normal"/><endEvent id="e"/>
	<userTask id="wd"/><inclusiveGateway id="f"/><userTask id="refund"/><userTask id="letter"/><userTask id="sign"/><inclusiveGateway id="J"/><userTask id="close"/><endEvent id="e2"/>`+
		flow("1", "s", "normal")+flow("2", "normal", "e")+
		flow("a", "wd", "f")+cflow("b", "f", "refund", "true")+cflow("c", "f", "letter", "true")+flow("d", "letter", "sign")+flow("g", "sign", "J")+flow("h", "refund", "J")+flow("i", "J", "close")+flow("j", "close", "e2"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	if _, err := e.Jump(context.Background(), p, in, "wd", "u"); err != nil {
		t.Fatal(err)
	}
	done(t, e, p, in, "wd", nil)
	done(t, e, p, in, "refund", nil)
	if waiting(in, "close") != nil {
		t.Errorf("the letter is not written nor signed and the case is already being closed: %v", toks(in))
	}
	done(t, e, p, in, "letter", nil)
	if waiting(in, "close") != nil {
		t.Errorf("not signed and already being closed: %v", toks(in))
	}
	done(t, e, p, in, "sign", nil)
}

// TestTwoJoinsOfOneLoop, where c has a deadline that ends the case.
func twoJoins(t *testing.T, extra, back string, told bool) {
	t.Helper()
	p := proc(t, `<startEvent id="s"/><parallelGateway id="fork"/><userTask id="a"/><userTask id="b"/><inclusiveGateway id="M"/><userTask id="c"/><inclusiveGateway id="J"/><userTask id="check"/><exclusiveGateway id="g" default="ok"/><endEvent id="e"/>`+
		extra+flow("0", "s", "fork")+flow("1", "fork", "a")+flow("2", "fork", "b")+flow("3", "a", "M")+flow("4", "M", "c")+back+flow("6", "b", "J")+flow("7", "J", "check")+flow("8", "check", "g")+flow("ok", "g", "e")+cflow("9", "g", "M", "rework == true"))
	e := eng()
	for _, order := range [][]string{{"a", "b"}, {"b", "a"}} {
		in, _ := begin(t, e, p, map[string]any{"rework": false, "no": false})
		var fx *Effects
		for _, n := range order {
			fx = done(t, e, p, in, n, nil)
		}
		if waiting(in, "check") != nil || (waiting(in, "c") == nil) != told || told != (len(fx.Incidents) == 1) {
			t.Errorf("%v: %v incidents %v", order, toks(in), fx.Incidents)
		}
		if told { // both ends are open: only a person can say which of the two is first
			continue
		}
		done(t, e, p, in, "c", nil)
		done(t, e, p, in, "check", nil)
	}
}

func TestTwoJoinsDeadline(t *testing.T) {
	twoJoins(t, `<boundaryEvent id="late" attachedToRef="c"><timerEventDefinition><timeDuration>P30D</timeDuration></timerEventDefinition></boundaryEvent><endEvent id="expired"/>`, flow("5", "c", "J")+flow("x", "late", "expired"), true)
}

func TestTwoJoinsReject(t *testing.T) {
	twoJoins(t, `<exclusiveGateway id="q" default="5"/><endEvent id="rej"/>`, flow("5a", "c", "q")+flow("5", "q", "J")+cflow("x", "q", "rej", "no == true"), true)
}

func TestTwoJoinsLink(t *testing.T) {
	twoJoins(t, `<intermediateThrowEvent id="L1"><linkEventDefinition name="L"/></intermediateThrowEvent><intermediateCatchEvent id="L2"><linkEventDefinition name="L"/></intermediateCatchEvent>`, flow("5a", "c", "L1")+flow("5", "L2", "J"), false)
}

// a parallel join that lost one of its ways, before an inclusive one; the
// rework goes back to a part only.
func TestStuckPartBeforeAJoin(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><parallelGateway id="fork"/><userTask id="fee"/><exclusiveGateway id="m"/><parallelGateway id="f2"/><userTask id="legal"/><userTask id="tech"/><exclusiveGateway id="q" default="q1"/><endEvent id="gone"/><parallelGateway id="P"/><inclusiveGateway id="J"/><userTask id="check"/><exclusiveGateway id="g" default="ok"/><endEvent id="e"/>`+
		flow("0", "s", "fork")+flow("1", "fork", "fee")+flow("2", "fork", "m")+flow("3", "m", "f2")+flow("4", "f2", "legal")+flow("5", "f2", "tech")+flow("6", "legal", "P")+flow("7", "tech", "q")+flow("q1", "q", "P")+cflow("q2", "q", "gone", "none == true")+
		flow("8", "P", "J")+flow("9", "fee", "J")+flow("10", "J", "check")+flow("11", "check", "g")+flow("ok", "g", "e")+cflow("12", "g", "m", "rework == true"))
	e := eng()
	in, _ := begin(t, e, p, map[string]any{"rework": false, "none": true})
	done(t, e, p, in, "fee", nil)
	done(t, e, p, in, "legal", nil)
	fx := done(t, e, p, in, "tech", nil)
	if waiting(in, "check") != nil || len(fx.Incidents) == 0 {
		t.Errorf("the opinions are stuck at P, nobody is told, and the check is asked: %v incidents %v", toks(in), fx.Incidents)
	}
}

// Legal gives an opinion, beside it the papers are looked at. When something is
// missing the applicant corrects it and all of it is done again.
func TestDecisionWhileTheApplicantCorrects(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><exclusiveGateway id="m"/><inclusiveGateway id="f"/><userTask id="legal"/><userTask id="papers"/><exclusiveGateway id="g" default="ok"/><userTask id="correct"/><inclusiveGateway id="J"/><userTask id="decide"/><endEvent id="e"/>`+
		flow("0", "s", "m")+flow("1", "m", "f")+cflow("2", "f", "legal", "true")+cflow("3", "f", "papers", "true")+flow("4", "legal", "J")+flow("5", "papers", "g")+flow("ok", "g", "J")+cflow("6", "g", "correct", "missing == true")+flow("7", "correct", "m")+flow("8", "J", "decide")+flow("9", "decide", "e"))
	e := eng()
	for _, order := range [][]string{{"legal", "papers"}, {"papers", "legal"}} {
		in, _ := begin(t, e, p, map[string]any{"missing": true})
		for _, n := range order {
			done(t, e, p, in, n, nil)
		}
		if waiting(in, "decide") != nil {
			t.Errorf("%v: the applicant still corrects and the decision is asked: %v", order, toks(in))
		}
		done(t, e, p, in, "correct", map[string]any{"missing": false})
		done(t, e, p, in, "legal", nil)
		done(t, e, p, in, "papers", nil)
		n := 0
		for _, x := range in.Tokens {
			if x.Node == "decide" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%v: the decision is asked %d times: %v", order, n, toks(in))
		}
	}
}

// Conditions a designer writes by hand, about a yes/no field or a table nobody filled in.
func TestEmptyYesNoTakesTheOtherWay(t *testing.T) {
	for _, c := range []string{"not urgent", "urgent and amount > 100", "urgent or amount > 100", "any(items, .price > 100)", "count(items, .price > 100) > 0", "lower(kind) == 'x'", "date(due) > now()", "amount > 100"} {
		p := proc(t, `<startEvent id="s"/><userTask id="a" default="d"/><userTask id="b"/><userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "a")+cflow("2", "a", "b", strings.ReplaceAll(c, ">", "&gt;"))+flow("d", "a", "c")+flow("4", "b", "e")+flow("5", "c", "e"))
		e := eng()
		in, _ := begin(t, e, p, nil)
		if fx := done(t, e, p, in, "a", nil); waiting(in, "c") == nil {
			t.Errorf("%-32s %v %.70q", c, toks(in), fx.Incidents[0].Message)
		}
	}
}

// the check of the papers and the decision both send back to the same step "correct".
func TestSharedCorrection(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><exclusiveGateway id="m"/><inclusiveGateway id="f"/><userTask id="legal"/><userTask id="papers"/><exclusiveGateway id="g" default="ok"/><userTask id="correct"/><inclusiveGateway id="J"/><userTask id="decide"/><exclusiveGateway id="g2" default="fin"/><endEvent id="e"/>`+
		flow("0", "s", "m")+flow("1", "m", "f")+cflow("2", "f", "legal", "true")+cflow("3", "f", "papers", "true")+flow("4", "legal", "J")+flow("5", "papers", "g")+flow("ok", "g", "J")+cflow("6", "g", "correct", "missing == true")+flow("7", "correct", "m")+flow("8", "J", "decide")+flow("9", "decide", "g2")+flow("fin", "g2", "e")+cflow("10", "g2", "correct", "back == true"))
	e := eng()
	for _, order := range [][]string{{"legal", "papers"}, {"papers", "legal"}} {
		in, _ := begin(t, e, p, map[string]any{"missing": true, "back": false})
		for _, n := range order {
			done(t, e, p, in, n, nil)
		}
		if waiting(in, "decide") != nil {
			t.Errorf("%v: the applicant still corrects and the decision is asked: %v", order, toks(in))
			continue
		}
		done(t, e, p, in, "correct", map[string]any{"missing": false})
		done(t, e, p, in, "legal", nil)
		done(t, e, p, in, "papers", nil)
		done(t, e, p, in, "decide", nil)
		if in.Status != Completed {
			t.Errorf("%v: %v", order, toks(in))
		}
	}
}

// as opinions, and what sends all round again is a deadline on the check.
func TestReworkByDeadline(t *testing.T) {
	body := `<startEvent id="s"/><exclusiveGateway id="m"/><parallelGateway id="fork"/><inclusiveGateway id="some"/><userTask id="legal"/><userTask id="tech"/><inclusiveGateway id="J"/><userTask id="sum"/><userTask id="pay"/><parallelGateway id="both"/><userTask id="check"/><boundaryEvent id="late" attachedToRef="check"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><endEvent id="e"/>` +
		flow("0", "s", "m") + flow("1", "m", "fork") + flow("2", "fork", "some") + cflow("3", "some", "tech", "true") + cflow("3b", "some", "legal", "true") +
		flow("4", "legal", "J") + flow("5", "tech", "J") + flow("6", "J", "sum") + flow("7", "sum", "both") + flow("8", "fork", "pay") + flow("9", "pay", "both") + flow("10", "both", "check") + flow("11", "check", "e") + flow("12", "late", "m")
	p := proc(t, body)
	e := eng()
	in, _ := begin(t, e, p, nil)
	done(t, e, p, in, "legal", nil)
	done(t, e, p, in, "tech", nil)
	if waiting(in, "sum") == nil {
		t.Errorf("both opinions are in, nobody sums up: %v", toks(in))
	}
}

// a stage apart with its own round.
func TestStageApartWithRework(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="normal"/><endEvent id="e"/>
	<userTask id="wd"/><inclusiveGateway id="f"/><userTask id="refund"/><userTask id="letter"/><userTask id="sign"/><inclusiveGateway id="J"/><userTask id="close"/><exclusiveGateway id="g" default="j"/><endEvent id="e2"/>`+
		flow("1", "s", "normal")+flow("2", "normal", "e")+
		flow("a", "wd", "f")+cflow("b", "f", "refund", "true")+cflow("c", "f", "letter", "true")+flow("d", "letter", "sign")+flow("g1", "sign", "J")+flow("h", "refund", "J")+flow("i", "J", "close")+flow("i2", "close", "g")+flow("j", "g", "e2")+cflow("k", "g", "letter", "again == true"))
	e := eng()
	for _, order := range [][]string{{"refund", "letter", "sign"}, {"letter", "refund", "sign"}, {"letter", "sign", "refund"}} {
		in, _ := begin(t, e, p, map[string]any{"again": false})
		if _, err := e.Jump(context.Background(), p, in, "wd", "u"); err != nil {
			t.Fatal(err)
		}
		done(t, e, p, in, "wd", nil)
		for _, n := range order {
			if waiting(in, "close") != nil {
				t.Errorf("%v: closed before %s: %v", order, n, toks(in))
			}
			done(t, e, p, in, n, nil)
		}
		done(t, e, p, in, "close", map[string]any{"again": true})
		done(t, e, p, in, "letter", nil)
		done(t, e, p, in, "sign", nil)
		done(t, e, p, in, "close", map[string]any{"again": false})
		if in.Status != Completed {
			t.Errorf("%v: %v %v", order, in.Status, toks(in))
		}
	}
}

// One half of an "or" is true, the other half asks for an empty field.
func TestOrWithOneHalfTrue(t *testing.T) {
	for _, tc := range []struct {
		c    string
		vars map[string]any
	}{
		{"amount > 100 or urgent == true", map[string]any{"urgent": true}},
		{"amount > 100 or fee > 100", map[string]any{"fee": 250}},
		{"urgent or amount > 100", map[string]any{"amount": 250}},
		{"(amount > 100 or fee > 100) and kind == 'x'", map[string]any{"fee": 250, "kind": "x"}},
		{"not (amount > 100 and urgent)", map[string]any{"urgent": false}},
	} {
		p := proc(t, `<startEvent id="s"/><userTask id="a" default="d"/><userTask id="director"/><userTask id="c"/><endEvent id="e"/>`+flow("1", "s", "a")+cflow("2", "a", "director", strings.ReplaceAll(tc.c, ">", "&gt;"))+flow("d", "a", "c")+flow("4", "director", "e")+flow("5", "c", "e"))
		e := eng()
		in, _ := begin(t, e, p, tc.vars)
		if fx := done(t, e, p, in, "a", nil); waiting(in, "c") != nil {
			t.Errorf("%-32s %v: the director is passed over in silence: %v %v", tc.c, tc.vars, toks(in), fx.Incidents)
		}
	}
}
