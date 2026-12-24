package app_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Conditions as in a drawing.
func arrow(id, a, b, c string) string {
	if c != "" {
		c = `<conditionExpression>` + c + `</conditionExpression>`
	}
	return `<sequenceFlow id="` + id + `" sourceRef="` + a + `" targetRef="` + b + `">` + c + `</sequenceFlow>`
}

// line draws steps one after the other.
func line(steps ...string) string {
	out := ""
	for i := range steps[1:] {
		out += arrow("l"+steps[i]+steps[i+1], steps[i], steps[i+1], "")
	}
	return out
}

// A sub-case fails, another one is opened in its place: closing the first one
// afterwards is refused and does not disturb the second.
func TestClosedSubCaseCannotBeCancelled(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("kid", robustHead+`<startEvent id="s"/><userTask id="kid" cm:role="clerk"/><exclusiveGateway id="g" default="3"/><endEvent id="e"/><endEvent id="bad"><errorEventDefinition errorRef="NO"/></endEvent>`+
		line("s", "kid", "g")+arrow("3", "g", "e", "")+arrow("4", "g", "bad", "no == true")+flowEnd))
	publish(t, r.s, r.ctx, r.draft("main", openKid))
	c := r.start("main")
	first := subCases(r, c.ID)[0]
	if _, err := r.s.Complete(r.ctx, clerk, inbox(t, r.s, r.ctx, clerk, first.ID)[0].ID, map[string]any{"no": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.ResolveIncident(r.ctx, admin, r.open(c.ID)[0].ID, "retry", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Cancel(r.ctx, admin, first.ID, "replaced"); !errors.Is(err, app.ErrConflict) {
		t.Errorf("a case that is over was cancelled: %v", err)
	}
	for _, k := range subCases(r, c.ID) {
		if k.ID != first.ID {
			if _, err := r.s.Complete(r.ctx, clerk, inbox(t, r.s, r.ctx, clerk, k.ID)[0].ID, map[string]any{"no": false}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
		t.Errorf("the second sub-case is done and the case is %s", got.Instance.Status)
	}
}

// Somebody saves the sub-case at the moment the case above is cancelled.
func TestCancelTakesTheSubCaseAlong(t *testing.T) {
	needsUndo(t)
	r, b := newBusy(t)
	publish(t, r.s, r.ctx, r.draft("kid", kidFlow))
	publish(t, r.s, r.ctx, r.draft("main", openKid))
	c := r.start("main")
	k := subCases(r, c.ID)[0]
	b.times[k.ID] = 1
	_, err := r.s.Cancel(r.ctx, admin, c.ID, "over")
	up, down := r.reload(c.ID).Instance.Status, r.reload(k.ID).Instance.Status
	if up != down {
		t.Errorf("the case is %s, its sub-case %s (%v)", up, down, err)
	}
}

// Two case types that open each other.
func TestCaseTypesInACircle(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("b", kidFlow))
	publish(t, r.s, r.ctx, r.draft("a", strings.ReplaceAll(openKid, `"kid"`, `"b"`)))
	publish(t, r.s, r.ctx, r.draft("b", strings.ReplaceAll(openKid, `"kid"`, `"a"`)))
	_, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "a"})
	if !errors.Is(err, app.ErrInvalid) || len(err.Error()) > 200 || !strings.Contains(err.Error(), "circle") {
		t.Errorf("said %.200v", err)
	}
}

const passesOn = robustHead + `<startEvent id="s"/><intermediateCatchEvent id="w" name="go"><signalEventDefinition/></intermediateCatchEvent><intermediateThrowEvent id="m" name="%s"><signalEventDefinition/></intermediateThrowEvent><endEvent id="e"/>`

// Many cases that hand the same signal on are no circle, and neither is one
// case that hears from each of them.
func TestSignalPassedOnByMany(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("same", fmt.Sprintf(passesOn, "go")+line("s", "w", "m", "e")+flowEnd))
	for range 60 {
		r.start("same")
	}
	if err := r.s.Signal(r.ctx, admin, "go", nil); err != nil {
		t.Errorf("60 cases, each passes it on once: %v", err)
	}

	publish(t, r.s, r.ctx, r.draft("says", fmt.Sprintf(passesOn, "done")+line("s", "w", "m", "e")+flowEnd))
	publish(t, r.s, r.ctx, r.draft("hears", robustHead+`<startEvent id="s"/><exclusiveGateway id="m"/><intermediateCatchEvent id="w" name="done"><signalEventDefinition/></intermediateCatchEvent><scriptTask id="n"><script>heard = heard + 1</script></scriptTask><exclusiveGateway id="g" default="b"/><endEvent id="e"/>`+
		line("s", "m", "w", "n", "g")+arrow("b", "g", "m", "")+arrow("x", "g", "e", "heard &gt;= 60")+flowEnd))
	c, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "hears", Vars: map[string]any{"heard": 0}})
	if err != nil {
		t.Fatal(err)
	}
	for range 60 {
		r.start("says")
	}
	if err := r.s.Signal(r.ctx, admin, "go", nil); err != nil {
		t.Fatal(err)
	}
	if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
		t.Errorf("heard %v of 60", got.Instance.Vars["heard"])
	}
}

const openKid = robustHead + `<startEvent id="s"/><callActivity id="open" calledElement="kid"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="open"/><sequenceFlow id="2" sourceRef="open" targetRef="e"/>` + flowEnd

const twoTasks = robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/><userTask id="b" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="b"/><sequenceFlow id="3" sourceRef="b" targetRef="e"/>` + flowEnd

const taskInPart = robustHead + `<startEvent id="s"/><subProcess id="p1"><startEvent id="s1"/><userTask id="a" cm:role="clerk"/><endEvent id="e1"/><sequenceFlow id="11" sourceRef="s1" targetRef="a"/><sequenceFlow id="12" sourceRef="a" targetRef="e1"/></subProcess><userTask id="b" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="p1"/><sequenceFlow id="2" sourceRef="p1" targetRef="b"/><sequenceFlow id="3" sourceRef="b" targetRef="e"/>` + flowEnd

// The step was put into a part of the flow: the case is not there yet.
func TestStepPutIntoAPart(t *testing.T) {
	r := newRobust(t)
	v1 := r.draft("m", twoTasks)
	publish(t, r.s, r.ctx, v1)
	c := r.start("m")
	v2 := r.draft("m", taskInPart)
	publish(t, r.s, r.ctx, v2)
	res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, DryRun: true})
	if err != nil || !slices.Contains(res.Unmapped, "a") {
		t.Errorf("nobody is asked where to: %+v %v", res, err)
	}
	for _, dry := range []bool{true, false} { // straight into the part: refused, also beforehand
		res, err = r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, DryRun: dry, Mapping: map[string]string{"a": "a"}})
		if err != nil || res.OK != 0 || res.Cases[0].Error == "" {
			t.Errorf("dry %v: %+v %v", dry, res, err)
		}
	}
	res, err = r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: map[string]string{"a": "p1"}})
	if err != nil || res.OK != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	r.do(c.ID, "a")
	if tokenAt(t, r.s, r.ctx, c.ID, "b") == nil {
		t.Errorf("b is not asked, the case is %s", r.reload(c.ID).Instance.Status)
	}
}

// The step was taken out of a part that is gone: the case goes to the step itself.
func TestStepTakenOutOfAPart(t *testing.T) {
	r := newRobust(t)
	c := moveCase(r, "m", taskInPart, twoTasks, map[string]string{"p1": "a", "a": "a"}, nil)
	r.do(c.ID, "a")
	r.do(c.ID, "b")
	if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
		t.Errorf("%s at %v", got.Instance.Status, got.Instance.Tokens)
	}
}

// The step that opened the sub-cases was drawn again: they go on, with their
// deadline, whether it opens one or several.
func TestRedrawnCallKeepsItsSubCases(t *testing.T) {
	for _, many := range []string{"", `<multiInstanceLoopCharacteristics><loopCardinality>3</loopCardinality></multiInstanceLoopCharacteristics>`, `<multiInstanceLoopCharacteristics isSequential="true"><loopCardinality>2</loopCardinality></multiInstanceLoopCharacteristics>`} {
		flow := func(id, due string) string {
			return robustHead + `<startEvent id="s"/><callActivity id="` + id + `" name="Open" calledElement="kid">` + many + `</callActivity><boundaryEvent id="late" attachedToRef="` + id + `" cancelActivity="false"><timerEventDefinition><timeDuration>` + due + `</timeDuration></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><endEvent id="e"/>` +
				line("s", id, "e") + line("late", "chase") + arrow("z", "chase", "e", "") + flowEnd
		}
		r := newRobust(t)
		publish(t, r.s, r.ctx, r.draft("kid", strings.Replace(twoTasks, `id="p"`, `id="p"`, 1)))
		c := moveCase(r, "main", flow("open", "P10D"), flow("opened", "P10D"), map[string]string{"open": "opened"}, func(c *store.Case) {
			r.do(subCases(r, c.ID)[0].ID, "a")
			r.now = r.now.Add(4 * 24 * time.Hour)
		})
		ks := subCases(r, c.ID)
		for _, k := range ks {
			if k.Instance.Status != engine.Running {
				t.Errorf("%q: a sub-case is %s", many, k.Instance.Status)
			}
		}
		if tokenAt(t, r.s, r.ctx, ks[0].ID, "b") == nil && tokenAt(t, r.s, r.ctx, ks[len(ks)-1].ID, "b") == nil {
			t.Errorf("%q: what was done is gone", many)
		}
		r.now = r.now.Add(6*24*time.Hour + time.Hour)
		if _, err := r.s.RunTimers(r.ctx); err != nil {
			t.Fatal(err)
		}
		if tokenAt(t, r.s, r.ctx, c.ID, "chase") == nil {
			t.Errorf("%q: the deadline began anew", many)
		}
		r.do(c.ID, "chase")
		for n := 0; n < 5; n++ {
			for _, k := range subCases(r, c.ID) {
				for _, step := range []string{"a", "b"} {
					if tokenAt(t, r.s, r.ctx, k.ID, step) != nil {
						r.do(k.ID, step)
					}
				}
			}
		}
		if got := r.reload(c.ID); got.Instance.Status != engine.Completed {
			t.Errorf("%q: all sub-cases are done and the case is %s", many, got.Instance.Status)
		}
	}
}

// Only the words beside a wait changed: it does not begin anew.
func TestRenamedWaitKeepsItsTime(t *testing.T) {
	timer := `<timerEventDefinition><timeDuration>P10D</timeDuration></timerEventDefinition>`
	r := newRobust(t)
	c := moveCase(r, "m", waitFlow(timer), strings.Replace(waitFlow(timer), `name="x"`, `name="Wait for objections"`, 1), nil, func(*store.Case) { r.now = r.now.Add(6 * 24 * time.Hour) })
	r.now = r.now.Add(4*24*time.Hour + time.Hour)
	if _, err := r.s.RunTimers(r.ctx); err != nil {
		t.Fatal(err)
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "x") == nil {
		t.Error("ten days are over, and it waits on")
	}
}

type slowCall struct{ flaky }

func (f *slowCall) Service(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	time.Sleep(20 * time.Millisecond)
	return map[string]any{}, nil
}

// A case that asks another system round and round leaves its worker to others.
func TestQueueTurnEnds(t *testing.T) {
	defer app.SetQueueTurn(100 * time.Millisecond)()
	r := newRobust(t)
	r.s.E.H = &slowCall{}
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><exclusiveGateway id="g"/><serviceTask id="ask" cm:url="http://x.example"/><exclusiveGateway id="d" default="4"/><endEvent id="e"/>`+
		line("s", "g", "ask", "d")+arrow("4", "d", "g", "")+arrow("5", "d", "e", "ready == true")+flowEnd))
	r.start("m")
	if n, err := r.s.RunQueues(r.ctx, "w", nil, 1000); err != nil || n == 0 || n > 20 {
		t.Errorf("%d calls in one turn, %v", n, err)
	}
}

// Somebody finishes the sub-case while the case above is cancelled: whoever is
// first, no sub-case runs on under a cancelled case.
func TestRaceOfCancelAndComplete(t *testing.T) {
	needsUndo(t)
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("two", twoTasks))
	publish(t, r.s, r.ctx, r.draft("one", kidFlow))
	for _, kid := range []string{"two", "one"} {
		publish(t, r.s, r.ctx, r.draft("main"+kid, robustHead+`<startEvent id="s"/><callActivity id="k" calledElement="`+kid+`"/><userTask id="n" cm:role="clerk"/><endEvent id="e"/>`+line("s", "k", "n", "e")+flowEnd))
		for i := range 60 {
			c := r.start("main" + kid)
			k := subCases(r, c.ID)[0]
			w := inbox(t, r.s, r.ctx, clerk, k.ID)[0]
			var wg sync.WaitGroup
			var done, over error
			wg.Go(func() { _, done = r.s.Complete(r.ctx, clerk, w.ID, nil) })
			wg.Go(func() {
				time.Sleep(time.Duration(i%8) * 500 * time.Microsecond)
				_, over = r.s.Cancel(r.ctx, admin, c.ID, "over")
			})
			wg.Wait()
			for _, err := range []error{done, over} {
				if err != nil && !errors.Is(err, app.ErrConflict) && !errors.Is(err, store.ErrStale) {
					t.Errorf("%s %d: %v", kid, i, err)
				}
			}
			if r.reload(c.ID).Instance.Status == engine.Cancelled && r.reload(k.ID).Instance.Status == engine.Running {
				t.Fatalf("%s %d: the sub-case runs on under a cancelled case (%v, %v)", kid, i, done, over)
			}
		}
	}
}

func subCases(r *robust, id string) []*store.Case {
	ks, err := r.s.S.FindCases(r.ctx, store.CaseFilter{ParentID: id})
	if err != nil {
		r.Fatal(err)
	}
	return ks
}

func moveCase(r *robust, key, a, b string, m map[string]string, before func(c *store.Case)) *store.Case {
	v1 := r.draft(key, a)
	publish(r.T, r.s, r.ctx, v1)
	c := r.start(key)
	if before != nil {
		before(c)
	}
	v2 := r.draft(key, b)
	publish(r.T, r.s, r.ctx, v2)
	res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: m})
	if err != nil || res.OK != 1 {
		r.Fatalf("%v %+v", err, res)
	}
	return c
}

// moving the case lets a join go on to a step with a reminder that is new
func TestMovedOnToAStepRemindsOnce(t *testing.T) {
	r := newRobust(t)
	c := moveCase(r, "two", oneOf, oneOfNew[:len(oneOfNew)-len(flowEnd)]+`<boundaryEvent id="late" attachedToRef="c" cancelActivity="false"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><userTask id="remind" cm:role="clerk"/><sequenceFlow id="20" sourceRef="late" targetRef="remind"/><sequenceFlow id="21" sourceRef="remind" targetRef="e"/>`+flowEnd,
		map[string]string{"b": "n"}, func(c *store.Case) {
			for _, w := range inbox(t, r.s, r.ctx, clerk, c.ID) {
				if w.Node == "a" {
					if _, err := r.s.Complete(r.ctx, clerk, w.ID, nil); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	ts, _ := r.s.S.ListTimers(r.ctx, c.ID)
	r.now = r.now.Add(25 * time.Hour)
	if _, err := r.s.RunTimers(r.ctx); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, w := range inbox(t, r.s, r.ctx, clerk, c.ID) {
		if w.Node == "remind" {
			n++
		}
	}
	if len(ts) != 1 || n != 1 {
		t.Errorf("%d timers for one deadline, %d reminders", len(ts), n)
	}
}

func waitFlow(def string) string {
	return robustHead + `<startEvent id="s"/><intermediateCatchEvent id="w" name="x">` + def + `</intermediateCatchEvent><userTask id="x" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="w"/><sequenceFlow id="2" sourceRef="w" targetRef="x"/><sequenceFlow id="3" sourceRef="x" targetRef="e"/>` + flowEnd
}

// the event a step waits for is another one in the new version
func TestMovedCaseWaitsForTheNewEvent(t *testing.T) {
	msg := func(n string) string { return `<messageEventDefinition messageRef="` + n + `"/>` }
	timer := `<timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition>`
	for _, x := range [][2]string{{msg("paid"), msg("payment")}, {msg("paid"), timer}, {timer, msg("payment")}} {
		r := newRobust(t)
		c := moveCase(r, "m", waitFlow(x[0]), waitFlow(x[1]), nil, nil)
		if x[1] == timer {
			r.now = r.now.Add(48 * time.Hour)
			r.s.RunTimers(r.ctx)
		} else {
			if _, err := r.s.Message(r.ctx, admin, c.ID, "payment", "", nil); err != nil {
				t.Fatal(err)
			}
		}
		if tokenAt(t, r.s, r.ctx, c.ID, "x") == nil {
			t.Errorf("%.60s -> %.60s: waits for ever", x[0], x[1])
		}
	}
}

func (r *robust) do(caseID, node string) {
	r.Helper()
	tok := tokenAt(r.T, r.s, r.ctx, caseID, node)
	if tok == nil {
		r.Fatalf("%s is not asked", node)
	}
	ws, err := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: caseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		r.Fatal(err)
	}
	for _, w := range ws {
		if w.TokenID == tok.ID {
			if _, err := r.s.Complete(r.ctx, clerk, w.ID, nil); err != nil {
				r.Fatal(err)
			}
			return
		}
	}
	r.Fatalf("no work for %s", node)
}

func TestDecisionStopsTheInspectionOnly(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><parallelGateway id="f"/><userTask id="inspect" cm:role="clerk"/><boundaryEvent id="b" attachedToRef="inspect"><signalEventDefinition signalRef="decided"/></boundaryEvent>
<userTask id="decide" cm:role="clerk"/><intermediateThrowEvent id="th"><signalEventDefinition signalRef="decided"/></intermediateThrowEvent><userTask id="letter" cm:role="clerk"/><endEvent id="e"/><endEvent id="e2"/>`+
		arrow("1", "s", "f", "")+arrow("2", "f", "inspect", "")+arrow("3", "f", "decide", "")+arrow("4", "decide", "th", "")+arrow("5", "th", "letter", "")+arrow("6", "letter", "e", "")+arrow("7", "inspect", "e2", "")+flowEnd))
	c := r.start("m")
	r.do(c.ID, "decide")
	if got := r.reload(c.ID); got.Instance.Status != engine.Running {
		t.Errorf("the letter was never written and the case is %s", got.Status)
	}
}

func TestAnotherApprovalOfTheSameNameIsAsked(t *testing.T) {
	r := newRobust(t)
	v1 := r.draft("m", robustHead+`<startEvent id="s"/><userTask id="head" name="Approve" cm:role="clerk"/><userTask id="director" name="Approve" cm:role="clerk"/><userTask id="pay" name="Pay" cm:role="clerk"/><endEvent id="e"/>`+
		arrow("1", "s", "head", "")+arrow("2", "head", "director", "way == 1")+arrow("3", "director", "pay", "")+arrow("4", "pay", "e", "")+flowEnd)
	publish(t, r.s, r.ctx, v1)
	c := r.start("m")
	r.do(c.ID, "head")
	v2 := r.draft("m", robustHead+`<startEvent id="s"/><userTask id="director" name="Approve" cm:role="clerk"/><userTask id="pay" name="Pay" cm:role="clerk"/><endEvent id="e"/>`+
		arrow("1", "s", "director", "")+arrow("3", "director", "pay", "")+arrow("4", "pay", "e", "")+flowEnd)
	publish(t, r.s, r.ctx, v2)
	res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: map[string]string{"head": "director"}})
	if err != nil || res.OK != 1 {
		t.Fatal(res, err)
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "director") == nil {
		x := r.reload(c.ID)
		t.Errorf("moved %v; the director was never asked, the case is at %s", res.Cases[0].Moves, x.Instance.Tokens[0].Node)
	}
}
