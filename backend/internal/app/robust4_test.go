package app_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func standsAt(r *robust, id string) string {
	var out []string
	for _, t := range r.reload(id).Instance.Tokens {
		out = append(out, fmt.Sprintf("%s:%s", t.Node, t.Wait))
	}
	return strings.Join(out, " ")
}

func withPart(id, body string) string {
	return robustHead + `<startEvent id="s"/><subProcess id="` + id + `" name="Check"><startEvent id="s1"/>` + body + `<endEvent id="e1"/></subProcess><userTask id="b" cm:role="clerk"/><endEvent id="e"/>` + line("s", id, "b", "e") + flowEnd
}

// The stages are changed while a case waits for the second of two opinions:
// the steps keep their ids, the lines between them are numbered anew.
func TestStagesChangedWhileOneOfTwoIsDone(t *testing.T) {
	step := func(k string, with bool) store.LCStep {
		return store.LCStep{Key: k, Name: k, Kind: "task", Role: "clerk", With: with}
	}
	prep, check, legal, tech, sign := step("prep", false), step("check", false), step("legal", false), step("tech", true), step("sign", false)
	for _, tc := range []struct {
		name          string
		before, after []store.LCStep
		first, second string
	}{
		{"a step taken out, legal first", []store.LCStep{prep, check, legal, tech, sign}, []store.LCStep{prep, legal, tech, sign}, "legal", "tech"},
		{"a step put in, tech first", []store.LCStep{prep, legal, tech, sign}, []store.LCStep{prep, check, legal, tech, sign}, "tech", "legal"},
		{"nothing changed", []store.LCStep{prep, legal, tech, sign}, []store.LCStep{prep, legal, tech, sign}, "tech", "legal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRobust(t)
			if _, err := r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "leave", Name: "Leave"}); err != nil {
				t.Fatal(err)
			}
			save := func(steps []store.LCStep) string {
				v, _, err := r.s.CreateDraft(r.ctx, designer, "leave", blank, "", 0)
				if err != nil {
					t.Fatal(err)
				}
				l := &app.Lifecycle{Stages: []store.LCStage{{Key: "review", Name: "Review", Kind: "primary", Steps: steps}, {Key: "done", Name: "Done", Kind: "resolution"}}}
				if _, _, err := r.s.SaveLifecycle(r.ctx, designer, v.ID, l); err != nil {
					t.Fatal(err)
				}
				publish(t, r.s, r.ctx, v.ID)
				return v.ID
			}
			v1 := save(tc.before)
			c := r.start("leave")
			finish := func(node string) {
				t.Helper()
				for _, w := range inbox(t, r.s, r.ctx, clerk, c.ID) {
					if w.Node == node {
						if _, err := r.s.Complete(r.ctx, clerk, w.ID, map[string]any{}); err != nil {
							t.Fatal(err)
						}
						return
					}
				}
				t.Fatalf("no work at %s", node)
			}
			for _, s := range tc.before {
				if s.Key == "prep" || s.Key == "check" {
					finish(s.Key)
				}
			}
			finish(tc.first)
			v2 := save(tc.after)
			res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2})
			if err != nil || res.OK != 1 {
				t.Fatal(err, res)
			}
			finish(tc.second)
			show := func() (out []string) {
				for _, x := range r.reload(c.ID).Instance.Tokens {
					out = append(out, x.Node+":"+string(x.Wait))
				}
				return
			}
			if tokenAt(t, r.s, r.ctx, c.ID, "sign") == nil {
				t.Errorf("both are done and nobody is asked to sign: %v, %d incidents", show(), len(r.open(c.ID)))
			}
		})
	}
}

// the part was drawn again; the case stands at its second step
func TestRenamedPart(t *testing.T) {
	body := `<userTask id="x" cm:role="clerk"/><userTask id="a" cm:role="clerk"/>` + line("s1", "x", "a", "e1")
	r := newRobust(t)
	v1 := r.draft("m", withPart("p1", body))
	publish(t, r.s, r.ctx, v1)
	c := r.start("m")
	r.do(c.ID, "x")
	v2 := r.draft("m", withPart("p9", body))
	publish(t, r.s, r.ctx, v2)
	m := map[string]string{"p1": "p9", "a": "a"}
	if res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: m}); err != nil || res.OK != 1 {
		t.Fatal(res, err)
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "a") == nil {
		t.Errorf("said a goes to a, stands at %s", standsAt(r, c.ID))
	}
}

// the part was drawn again with a sub-case open inside
func TestRenamedPartWithCall(t *testing.T) {
	body := `<callActivity id="open" calledElement="kid"/>` + line("s1", "open", "e1")
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("kid", twoTasks))
	c := moveCase(r, "m", withPart("p1", body), withPart("p9", body), map[string]string{"p1": "p9", "open": "open"}, func(c *store.Case) { r.do(subCases(r, c.ID)[0].ID, "a") })
	if k := subCases(r, c.ID); len(k) != 1 || k[0].Instance.Status != engine.Running {
		t.Errorf("%d sub-cases, the first is %s", len(k), k[0].Instance.Status)
	}
}

// everybody in the part goes to b; the part is still there in the new version
func TestWholePartMoved(t *testing.T) {
	r := newRobust(t)
	v1 := r.draft("m", taskInPart)
	publish(t, r.s, r.ctx, v1)
	c := r.start("m")
	v2 := r.draft("m", taskInPart)
	publish(t, r.s, r.ctx, v2)
	for _, m := range []map[string]string{{"p1": "b"}, {"p1": "b", "a": "b"}} {
		res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, DryRun: true, Mapping: m})
		if err != nil || res.OK != 1 || res.Cases[0].Moves["p1"] != "b" || res.Cases[0].Moves["a"] != "b" {
			t.Errorf("%v: %+v %v", m, res, err)
		}
	}
	for _, dry := range []bool{true, false} { // one says out, the other says in: tried or not, nothing moves
		res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, DryRun: dry, Mapping: map[string]string{"p1": "b", "a": "a"}})
		if err != nil || res.OK != 0 || res.Failed != 1 || r.reload(c.ID).VersionID != v1 {
			t.Errorf("trial %v: %+v %v", dry, res, err)
		}
	}
	res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: map[string]string{"p1": "b"}})
	if err != nil || res.OK != 1 || res.DryRun || tokenAt(t, r.s, r.ctx, c.ID, "b") == nil {
		t.Errorf("not moved: %+v %v", res, err)
	}
}

// the part is gone: its two steps, both open, stand in the main flow now
func TestPartTakenApart(t *testing.T) {
	two := func(in, out string) string {
		return `<parallelGateway id="f"/><userTask id="legal" name="Legal" cm:role="clerk"/><userTask id="money" name="Money" cm:role="clerk"/><parallelGateway id="j"/>` + line(in, "f", "legal", "j", out) + line("f", "money", "j")
	}
	r := newRobust(t)
	v1 := r.draft("m", withPart("p1", two("s1", "e1")))
	publish(t, r.s, r.ctx, v1)
	c := r.start("m")
	v2 := r.draft("m", robustHead+`<startEvent id="s"/>`+two("s", "b")+`<userTask id="b" cm:role="clerk"/><endEvent id="e"/>`+line("b", "e")+flowEnd)
	publish(t, r.s, r.ctx, v2)
	if res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2}); err != nil || len(res.Unmapped) != 3 {
		t.Errorf("nobody said where they go: %+v %v", res, err)
	}
	if res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: map[string]string{"p1": "legal", "legal": "legal", "money": "money"}}); err != nil || res.OK != 1 {
		t.Fatal(res, err)
	}
	if tokenAt(t, r.s, r.ctx, c.ID, "money") == nil {
		t.Errorf("said money goes to money; the case stands at %s", standsAt(r, c.ID))
	}
	r.do(c.ID, "legal")
	r.do(c.ID, "money")
	if tokenAt(t, r.s, r.ctx, c.ID, "b") == nil {
		t.Errorf("both are done; the case stands at %s", standsAt(r, c.ID))
	}
}

// a main case that ended with an error
func TestFailedCase(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><userTask id="a" cm:role="clerk"/><endEvent id="bad"><errorEventDefinition errorRef="NO"/></endEvent>`+line("s", "a", "bad")+flowEnd))
	c := r.start("m")
	r.do(c.ID, "a")
	_, err := r.s.Cancel(r.ctx, admin, c.ID, "over")
	x := r.reload(c.ID)
	if err != nil || !x.Closed {
		t.Errorf("%v; %s closed=%v", err, x.Instance.Status, x.Closed)
	}
}

// kinds of repetition that changed under the same id
func TestRepeatChanged(t *testing.T) {
	mi := func(x string) string {
		return `<multiInstanceLoopCharacteristics` + x + `</multiInstanceLoopCharacteristics>`
	}
	par, seq := mi(`><loopCardinality>3</loopCardinality>`), mi(` isSequential="true"><loopCardinality>3</loopCardinality>`)
	for _, kind := range []string{"user", "call", "part"} {
		for _, x := range [][2]string{{"", par}, {par, ""}, {seq, ""}, {"", seq}, {par, seq}, {seq, par}} {
			t.Run(kind+x[0]+">"+x[1], func(t *testing.T) {
				r := newRobust(t)
				publish(t, r.s, r.ctx, r.draft("kid", twoTasks))
				flow := func(m string) string {
					step := map[string]string{"user": `<userTask id="q" cm:role="clerk">` + m + `</userTask>`, "call": `<callActivity id="q" calledElement="kid">` + m + `</callActivity>`,
						"part": `<subProcess id="q">` + m + `<startEvent id="s1"/><userTask id="i" cm:role="clerk"/><endEvent id="e1"/>` + line("s1", "i", "e1") + `</subProcess>`}[kind]
					return robustHead + `<startEvent id="s"/>` + step + `<endEvent id="e"/>` + line("s", "q", "e") + flowEnd
				}
				c := moveCase(r, "m", flow(x[0]), flow(x[1]), nil, nil)
				for range 20 {
					for _, id := range append([]*store.Case{c}, subCases(r, c.ID)...) {
						for _, w := range inbox(t, r.s, r.ctx, clerk, id.ID) {
							if _, err := r.s.Complete(r.ctx, clerk, w.ID, nil); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
				if g := r.reload(c.ID); g.Instance.Status != engine.Completed {
					t.Errorf("%s at %s, incidents %d", g.Instance.Status, standsAt(r, c.ID), len(r.open(c.ID)))
				}
			})
		}
	}
}

// what the way out is after sequential became parallel
func TestSequentialBecameParallel(t *testing.T) {
	flow := func(a string) string {
		return robustHead + `<startEvent id="s"/><userTask id="q" cm:role="clerk"><multiInstanceLoopCharacteristics` + a + `><loopCardinality>3</loopCardinality></multiInstanceLoopCharacteristics></userTask><endEvent id="e"/>` + line("s", "q", "e") + flowEnd
	}
	r := newRobust(t)
	c := moveCase(r, "m", flow(` isSequential="true"`), flow(""), nil, nil)
	n := 0
	for range 10 {
		for _, w := range inbox(t, r.s, r.ctx, clerk, c.ID) {
			if _, err := r.s.Complete(r.ctx, clerk, w.ID, nil); err != nil {
				t.Fatal(err)
			}
			n++
		}
	}
	if x := r.open(c.ID); n != 3 || len(x) > 0 {
		t.Errorf("%d of 3 were asked, %d incidents", n, len(x))
	}
}

// sub-cases one after the other, each done at once, are no circle however many
func TestManyRows(t *testing.T) {
	for _, n := range []int{60, 1100} {
		if n > 1000 && os.Getenv("CM_TEST_DATABASE_URL") != "" {
			continue // the same, only slower
		}
		r := newRobust(t)
		publish(t, r.s, r.ctx, r.draft("quick", robustHead+`<startEvent id="s"/><endEvent id="e"/>`+line("s", "e")+flowEnd))
		publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><callActivity id="q" calledElement="quick"><multiInstanceLoopCharacteristics isSequential="true"><loopCardinality>`+fmt.Sprint(n)+`</loopCardinality></multiInstanceLoopCharacteristics></callActivity><endEvent id="e"/>`+line("s", "q", "e")+flowEnd))
		c, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "m"})
		if err != nil {
			t.Error(n, err)
		} else if g := r.reload(c.ID); g.Instance.Status != engine.Completed {
			t.Error(g.Instance.Status)
		}
	}
}

// a loop with nothing in it but a sub-case that is done at once
func TestSubCaseOpenedForEver(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("quick", robustHead+`<startEvent id="s"/><endEvent id="e"/>`+line("s", "e")+flowEnd))
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><exclusiveGateway id="g"/><callActivity id="q" calledElement="quick"/><exclusiveGateway id="x" default="d"/><endEvent id="e"/>`+line("s", "g", "q", "x")+arrow("d", "x", "g", "")+arrow("y", "x", "e", "stop == true")+flowEnd))
	if _, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "m"}); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "goes round") || len(err.Error()) > 200 {
		t.Errorf("said %.200v", err)
	}
}

// a letter of a case that is done could not be made; somebody presses "cancel"
func TestLetterIncidentOfADoneCase(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("m", kidFlow))
	c := r.start("m")
	r.do(c.ID, "kid")
	x := r.reload(c.ID)
	if err := r.s.S.PutIncident(r.ctx, &store.IncidentRec{ID: "i-" + c.ID, CaseID: c.ID, CaseNumber: c.Number, ProcessKey: "m", Node: "kid", Letter: "l", Status: store.IncidentOpen, CreatedAt: r.now}); err != nil {
		t.Fatal(err)
	}
	_, err := r.s.ResolveIncident(r.ctx, admin, "i-"+c.ID, "cancel", "", nil, "")
	if g := r.reload(c.ID); g.Instance.Status != x.Instance.Status {
		t.Errorf("%v: the case was %s and is %s now", err, x.Instance.Status, g.Instance.Status)
	}
}

// one case says "opened"; another one, of somebody else, waited for that
func TestSignalBringsForeignData(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("waits", robustHead+`<startEvent id="s"/><intermediateCatchEvent id="w" name="opened"><signalEventDefinition/></intermediateCatchEvent><userTask id="a" cm:role="clerk"/><endEvent id="e"/>`+line("s", "w", "a", "e")+flowEnd))
	publish(t, r.s, r.ctx, r.draft("says", robustHead+`<startEvent id="s"/><intermediateThrowEvent id="m" name="opened"><signalEventDefinition/></intermediateThrowEvent><endEvent id="e"/>`+line("s", "m", "e")+flowEnd))
	c, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "waits", Vars: map[string]any{"applicant": "Somsri", "amount": 100.0}})
	if err != nil {
		t.Fatal(err)
	}
	before := fmt.Sprint(r.reload(c.ID).Instance.Vars)
	if _, err := r.s.StartCase(r.ctx, app.Actor{ID: "c2", Roles: []string{"clerk"}}, app.StartInput{ProcessKey: "says", Vars: map[string]any{"applicant": "Somchai", "amount": 9.0}}); err != nil {
		t.Fatal(err)
	}
	if after := fmt.Sprint(r.reload(c.ID).Instance.Vars); after != before {
		t.Errorf("was %s\nis  %s", before, after)
	}
}

// a sub-case tells the case above that it is ready
func TestMessageBringsForeignNumber(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("quick", saysGo))
	publish(t, r.s, r.ctx, r.draft("main", robustHead+`<startEvent id="s"/><parallelGateway id="f"/><receiveTask id="r" name="go"/><userTask id="a" cm:role="clerk"/><userTask id="b" cm:role="clerk"/><callActivity id="open" calledElement="quick"/><parallelGateway id="j"/><endEvent id="e"/>`+line("s", "f", "r", "b", "j", "e")+line("f", "a", "open", "j")+flowEnd))
	c := r.start("main")
	r.do(c.ID, "a")
	if tokenAt(t, r.s, r.ctx, c.ID, "b") == nil {
		t.Fatal(standsAt(r, c.ID))
	}
	if g := r.reload(c.ID); g.Instance.Vars["caseNumber"] != g.Number || g.Instance.Vars["initiator"] != "c1" {
		t.Errorf("case %s now says it is %v, asked for by %v", g.Number, g.Instance.Vars["caseNumber"], g.Instance.Vars["initiator"])
	}
}

// the events after an event gateway were changed
func TestEventGatewayChanged(t *testing.T) {
	r := newRobust(t)
	gw := func(ev string) string {
		return robustHead + `<startEvent id="s"/><eventBasedGateway id="g"/>` + ev + `<userTask id="a" cm:role="clerk"/><userTask id="b" cm:role="clerk"/><endEvent id="e"/>` + line("s", "g", "x", "a", "e") + line("g", "y", "b", "e") + flowEnd
	}
	x := func(d string) string {
		return `<intermediateCatchEvent id="x" name="n">` + d + `</intermediateCatchEvent>`
	}
	y := func(d string) string {
		return `<intermediateCatchEvent id="y" name="m">` + d + `</intermediateCatchEvent>`
	}
	timer := func(d string) string {
		return `<timerEventDefinition><timeDuration>` + d + `</timeDuration></timerEventDefinition>`
	}
	c := moveCase(r, "m", gw(x(`<messageEventDefinition messageRef="paid"/>`)+y(timer("P5D"))), gw(x(timer("P2D"))+y(`<signalEventDefinition signalRef="stop"/>`)), nil, nil)
	ts, _ := r.s.S.ListTimers(r.ctx, c.ID)
	if len(ts) != 1 || ts[0].Node != "x" {
		t.Error(len(ts), "timers")
	}
	if err := r.s.Signal(r.ctx, admin, "stop", nil); err != nil || tokenAt(t, r.s, r.ctx, c.ID, "b") == nil {
		t.Error(err, standsAt(r, c.ID))
	}
	ts, _ = r.s.S.ListTimers(r.ctx, c.ID)
	if len(ts) != 0 {
		t.Error(len(ts), "timers left")
	}
}

// a sub-case two levels down is worked on while the top is cancelled, and one is closed already
func TestCancelLevels(t *testing.T) {
	needsUndo(t)
	r, b := newBusy(t)
	publish(t, r.s, r.ctx, r.draft("leaf", twoTasks))
	publish(t, r.s, r.ctx, r.draft("kid", strings.ReplaceAll(openKid, `"kid"`, `"leaf"`)))
	publish(t, r.s, r.ctx, r.draft("main", strings.Replace(openKid, `calledElement="kid"/>`, `calledElement="kid"><multiInstanceLoopCharacteristics><loopCardinality>3</loopCardinality></multiInstanceLoopCharacteristics></callActivity>`, 1)))
	c := r.start("main")
	ks := subCases(r, c.ID)
	if _, err := r.s.Cancel(r.ctx, admin, ks[0].ID, "x"); err != nil {
		t.Fatal(err)
	}
	leaf := subCases(r, ks[1].ID)[0]
	b.times[leaf.ID] = 3
	if _, err := r.s.Cancel(r.ctx, admin, c.ID, "x"); err != nil {
		t.Fatal(err)
	}
	for _, k := range ks {
		for _, l := range subCases(r, k.ID) {
			if l.Instance.Status != engine.Cancelled || r.reload(k.ID).Instance.Status != engine.Cancelled {
				t.Error(l.Instance.Status)
			}
		}
	}
	if len(r.open(c.ID)) != 0 {
		t.Error("incidents left")
	}
	if _, err := r.s.Cancel(r.ctx, admin, c.ID, "x"); !errors.Is(err, app.ErrConflict) {
		t.Error(err)
	}
}

// The way of three that is done already is taken out; a pair that is drawn under another key.
func TestWaysAfterAMove(t *testing.T) {
	step := func(k string, with bool) store.LCStep {
		return store.LCStep{Key: k, Name: k, Kind: "task", Role: "clerk", With: with}
	}
	for _, tc := range []struct {
		name          string
		before, after []store.LCStep
		first         string
		then          []string
		mapping       map[string]string
	}{
		{"third taken out", []store.LCStep{step("legal", false), step("tech", true), step("fin", true), step("sign", false)}, []store.LCStep{step("legal", false), step("tech", true), step("sign", false)}, "fin", []string{"legal", "tech"}, nil},
		{"done one renamed", []store.LCStep{step("check", false), step("legal", false), step("tech", true), step("sign", false)}, []store.LCStep{step("legal", false), step("tech2", true), step("sign", false)}, "tech", []string{"legal"}, map[string]string{"tech": "tech2"}},
		{"first renamed", []store.LCStep{step("check", false), step("legal", false), step("tech", true), step("sign", false)}, []store.LCStep{step("law", false), step("tech", true), step("sign", false)}, "tech", []string{"law"}, map[string]string{"legal": "law", "legal_sync": "law_sync"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRobust(t)
			if _, err := r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "leave", Name: "Leave"}); err != nil {
				t.Fatal(err)
			}
			save := func(steps []store.LCStep) string {
				v, _, err := r.s.CreateDraft(r.ctx, designer, "leave", blank, "", 0)
				if err != nil {
					t.Fatal(err)
				}
				l := &app.Lifecycle{Stages: []store.LCStage{{Key: "review", Name: "Review", Kind: "primary", Steps: steps}, {Key: "done", Name: "Done", Kind: "resolution"}}}
				if _, _, err := r.s.SaveLifecycle(r.ctx, designer, v.ID, l); err != nil {
					t.Fatal(err)
				}
				publish(t, r.s, r.ctx, v.ID)
				return v.ID
			}
			v1 := save(tc.before)
			c := r.start("leave")
			finish := func(node string) {
				t.Helper()
				for _, w := range inbox(t, r.s, r.ctx, clerk, c.ID) {
					if w.Node == node {
						if _, err := r.s.Complete(r.ctx, clerk, w.ID, map[string]any{}); err != nil {
							t.Fatal(err)
						}
						return
					}
				}
				t.Fatalf("no work at %s", node)
			}
			if tc.before[0].Key == "check" {
				finish("check")
			}
			finish(tc.first)
			v2 := save(tc.after)
			res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: v1, To: v2, Mapping: tc.mapping})
			if err != nil || res.OK != 1 {
				t.Fatal(err, res)
			}
			show := func() (out []string) {
				for _, x := range r.reload(c.ID).Instance.Tokens {
					out = append(out, x.Node+":"+string(x.Wait)+":"+x.Via)
				}
				return
			}
			for _, n := range tc.then {
				if tokenAt(t, r.s, r.ctx, c.ID, "sign") != nil {
					t.Fatalf("sign is asked before %s: %v", n, show())
				}
				finish(n)
			}
			if tokenAt(t, r.s, r.ctx, c.ID, "sign") == nil {
				t.Errorf("nobody is asked to sign: %v", show())
			}
		})
	}
}
