package engine

import (
	"context"
	"testing"
	"time"
)

// Who a step is opened again for, and what is asked, ends with that step:
// along a line, through a choice and into branches done at the same time.
func TestSentBackPersonStaysAtTheStep(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="ask" name="Ask" cm:role="clerk"/><userTask id="review" name="Review" cm:role="officer"/>
	<exclusiveGateway id="g" default="f4"/><parallelGateway id="both"/><userTask id="head" name="Head" cm:role="head"/><userTask id="law" name="Law" cm:role="law"/><userTask id="next" name="Next" cm:role="next"/><endEvent id="e"/>`+
		flow("f1", "s", "ask")+flow("f2", "ask", "review")+flow("f3", "review", "g")+flow("f4", "g", "both")+cflow("f5", "g", "next", "${small == true}")+
		flow("f6", "both", "head")+flow("f7", "both", "law")+flow("f8", "next", "e")+flow("f9", "head", "e")+flow("f10", "law", "e"))
	for _, small := range []bool{false, true} {
		e, ctx := eng(), context.Background()
		in, _, err := e.Start(ctx, p, "i1", "v1", "", map[string]any{"small": small})
		must(t, err)
		_, err = e.CompleteTask(ctx, p, in, waiting(in, "ask").ID, "anna", nil)
		must(t, err)
		fx, err := e.SendBack(ctx, p, in, waiting(in, "review").ID, "ask", "anna", "the price?", "otto")
		must(t, err)
		if w := fx.NewWork[0]; w.Assignee != "anna" || !w.Fixed || w.Note != "the price?" {
			t.Fatalf("asked again: %+v", w)
		}
		fx, err = e.CompleteTask(ctx, p, in, waiting(in, "ask").ID, "anna", nil)
		must(t, err)
		if w := fx.NewWork[0]; w.Node != "review" || w.Assignee != "otto" || waiting(in, "review").Leftover() {
			t.Fatalf("returned: %+v", w)
		}
		fx, err = e.CompleteTask(ctx, p, in, waiting(in, "review").ID, "otto", nil)
		must(t, err)
		if want := map[bool]int{true: 1, false: 2}[small]; len(fx.NewWork) != want {
			t.Fatalf("small %v: %+v", small, fx.NewWork)
		}
		for _, w := range fx.NewWork {
			if w.Assignee != "" || w.Fixed || w.Note != "" {
				t.Fatalf("the next step went to who sent it back: %+v", w)
			}
		}
	}
}

// A case that stood at a join, or waited for a time, when tokens still kept
// their person comes right as it goes on.
func TestOldPersonIsForgottenOnTheWay(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><intermediateCatchEvent id="wait"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></intermediateCatchEvent>
	<parallelGateway id="join"/><userTask id="other" name="Other"/><parallelGateway id="split"/><userTask id="next" name="Next" cm:role="next"/><endEvent id="e"/>`+
		flow("f0", "s", "split")+flow("f1", "split", "wait")+flow("f2", "split", "other")+flow("f3", "wait", "join")+flow("f4", "other", "join")+flow("f5", "join", "next")+flow("f6", "next", "e"))
	e, ctx := eng(), context.Background()
	in, fx, err := e.Start(ctx, p, "i1", "v1", "", nil)
	must(t, err)
	_, err = e.FireTimer(ctx, p, in, fx.NewTimers[0])
	must(t, err)
	for _, tk := range in.Tokens {
		tk.Person, tk.Note = "otto", "old words"
	}
	fx, err = e.CompleteTask(ctx, p, in, waiting(in, "other").ID, "anna", nil)
	must(t, err)
	if w := fx.NewWork[0]; w.Node != "next" || w.Assignee != "" || w.Note != "" {
		t.Fatalf("%+v", w)
	}
}

func TestRoundsOfAStep(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="report" name="Report" cm:assignee="${initiator}" cm:sla="P1D" cm:repeat='{"every":3,"unit":"month","times":3}'>
	<multiInstanceLoopCharacteristics cm:collection="report_rounds" cm:elementVariable="item"/></userTask><userTask id="close" name="Close"/><endEvent id="e"/>`+
		flow("f1", "s", "report")+flow("f2", "report", "close")+flow("f3", "close", "e"))
	e, ctx := eng(), context.Background()
	bkk := time.FixedZone("+07", 7*3600)
	now := time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC)
	e.Now, e.Zone = func() time.Time { return now }, func(context.Context) *time.Location { return bkk }
	in, fx, err := e.Start(ctx, p, "i1", "v1", "", map[string]any{"initiator": "anna", "progress": 25.0})
	must(t, err)
	if len(fx.NewWork) != 1 || len(fx.NewTimers) != 2 {
		t.Fatalf("work %+v timers %+v", fx.NewWork, fx.NewTimers)
	}
	w := fx.NewWork[0]
	if w.Assignee != "anna" || w.Input["roundOf"] != 3 || w.Input[RoundDue] != "2027-02-27" || !w.DueAt.Equal(time.Date(2027, 2, 27, 23, 59, 0, 0, bkk)) {
		t.Fatalf("%+v due %v", w, w.DueAt)
	}
	// the end of February, and the 30th again in May
	if a, b := fx.NewTimers[0].DueAt, fx.NewTimers[1].DueAt; !a.Equal(time.Date(2027, 2, 28, 0, 0, 0, 0, bkk)) || !b.Equal(time.Date(2027, 5, 30, 0, 0, 0, 0, bkk)) {
		t.Fatal(a, b)
	}
	second := fx.NewTimers[0]
	now = second.DueAt
	fx, err = e.FireTimer(ctx, p, in, second)
	must(t, err)
	if len(fx.NewWork) != 1 || fx.NewWork[0].Input[RoundNo] != 2.0 {
		t.Fatalf("the second round did not open while the first is late: %+v", fx.NewWork)
	}
	// the second is handed in before the first; a figure equal to one of the case is kept
	_, err = e.CompleteTask(ctx, p, in, second.TokenID, "anna", map[string]any{"progress": 25.0, "round": 9.0, "initiator": "eve"})
	must(t, err)
	_, err = e.CompleteTask(ctx, p, in, w.TokenID, "ben", map[string]any{"progress": 10.0})
	must(t, err)
	rows := in.Vars["report_rounds"].([]any)
	one, two := rows[0].(map[string]any), rows[1].(map[string]any)
	if one["progress"] != 10.0 || one[RoundBy] != "ben" || two["progress"] != 25.0 || two[RoundNo] != 2.0 || two["initiator"] != nil || in.Vars["progress"] != 25.0 || in.Vars["initiator"] != "anna" {
		t.Fatalf("%+v %+v", rows, in.Vars)
	}
	if waiting(in, "close") != nil {
		t.Fatal("the case went on before the last round")
	}
	third := waiting(in, "report")
	for _, tk := range in.Tokens {
		if tk.Wait == WaitTimer {
			third = tk
		}
	}
	now = time.Date(2027, 5, 30, 1, 0, 0, 0, bkk)
	_, err = e.FireTimer(ctx, p, in, Timer{TokenID: third.ID, Node: "report"})
	must(t, err)
	fx, err = e.CompleteTask(ctx, p, in, third.ID, "anna", map[string]any{"progress": 100.0})
	must(t, err)
	if len(fx.NewWork) != 1 || fx.NewWork[0].Node != "close" {
		t.Fatalf("%+v", fx)
	}
}

func TestRoundsLaterAndFromADate(t *testing.T) {
	x := Repeat{Every: 1, Unit: "week", Times: 2, First: "later", Within: 5}
	r := x.Rounds(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if r[0][RoundOpens] != "2026-01-08" || r[0][RoundDue] != "2026-01-13" || r[1][RoundOpens] != "2026-01-15" {
		t.Fatal(r)
	}
	for _, bad := range []Repeat{{Unit: "month", Times: 1}, {Every: 1, Unit: "year", Times: 1}, {Every: 1, Unit: "day"}, {Every: 1, Unit: "day", Times: 61}, {Every: 1, Unit: "day", Times: 1, Within: -1}} {
		if bad.Check() == nil {
			t.Fatalf("taken: %+v", bad)
		}
	}
	p := proc(t, `<startEvent id="s"/><userTask id="report" name="Report" cm:repeat='{"every":1,"unit":"day","times":1,"from":"begin"}'>
	<multiInstanceLoopCharacteristics cm:collection="report_rounds"/></userTask><endEvent id="e"/>`+flow("f1", "s", "report")+flow("f2", "report", "e"))
	e := eng()
	in, fx, err := e.Start(context.Background(), p, "i1", "v1", "", nil)
	must(t, err)
	if len(fx.Incidents) != 1 || in.Status != Running {
		t.Fatalf("rounds counted from a date nobody filled in: %+v", fx)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
