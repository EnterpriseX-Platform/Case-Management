package engine

import (
	"context"
	"slices"
	"testing"
)

const twoSteps = `<startEvent id="s"/><userTask id="a"/><userTask id="b"/><endEvent id="e"/>`

func TestReopenACompletedCase(t *testing.T) {
	p := proc(t, twoSteps+flow("1", "s", "a")+flow("2", "a", "b")+flow("3", "b", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	if _, err := e.Reopen(context.Background(), p, in, "a", "u"); err == nil {
		t.Fatal("opened again while it runs")
	}
	was := waiting(in, "a").ID
	done(t, e, p, in, "a", map[string]any{"x": 1.0})
	done(t, e, p, in, "b", nil)
	if in.Status != Completed {
		t.Fatal(in.Status)
	}
	seq := in.Seq
	fx, err := e.Reopen(context.Background(), p, in, "a", "u")
	must(t, err)
	x := waiting(in, "a")
	if in.Status != Running || len(in.Tokens) != 1 || x == nil || x.ID == was || in.Seq <= seq || !slices.Equal(works(fx), []string{"a"}) {
		t.Fatalf("%s %v %v seq %d after %d", in.Status, toks(in), works(fx), in.Seq, seq)
	}
	if in.Vars["x"] != 1.0 {
		t.Fatal("the data of the case are gone")
	}
	if !slices.ContainsFunc(in.History, func(h HistoryEntry) bool { return h.Event == "reopen" && h.Node == "a" && h.By == "u" }) {
		t.Fatal("nothing in the history")
	}
	done(t, e, p, in, "a", nil)
	done(t, e, p, in, "b", nil)
	if in.Status != Completed {
		t.Fatal("does not end again", in.Status, toks(in))
	}
}

func TestReopenACancelledCase(t *testing.T) {
	p := proc(t, twoSteps+flow("1", "s", "a")+flow("2", "a", "b")+flow("3", "b", "e"))
	e := eng()
	in, _ := begin(t, e, p, nil)
	e.Cancel(context.Background(), p, in, "u")
	in.Error, in.ErrorCode = "left over", "x"
	_, err := e.Reopen(context.Background(), p, in, "b", "u")
	must(t, err)
	if in.Status != Running || in.Error != "" || in.ErrorCode != "" || waiting(in, "b") == nil || len(in.Tokens) != 1 {
		t.Fatal(in.Status, in.Error, toks(in))
	}
}

func TestReopenOnlyAtAStepSomebodyDoesOnce(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><subProcess id="part"><startEvent id="s2"/><userTask id="in"/><endEvent id="e2"/>`+flow("i1", "s2", "in")+flow("i2", "in", "e2")+`</subProcess>
		<userTask id="again" cm:repeat='{"every":1,"unit":"month","times":3}'/><serviceTask id="call"/><manualTask id="hand"/><endEvent id="e"/>`+
		flow("1", "s", "part")+flow("2", "part", "again")+flow("3", "again", "call")+flow("4", "call", "hand")+flow("5", "hand", "e"))
	for node, want := range map[string]bool{"in": false, "part": false, "again": false, "call": false, "s": false, "none": false, "hand": true} {
		in := &Instance{ID: "i", Status: Completed, Vars: map[string]any{}}
		_, err := eng().Reopen(context.Background(), p, in, node, "u")
		if (err == nil) != want {
			t.Errorf("%s: %v", node, err)
		}
		if !want && in.Status != Completed {
			t.Errorf("%s: refused, and changed all the same", node)
		}
	}
	if _, err := eng().Reopen(context.Background(), p, &Instance{ID: "i", Status: Failed}, "hand", "u"); err == nil {
		t.Error("a failed case is not a closed one")
	}
}

// a, then b and c beside each other, then d; back leads from b or d to a.
func beside(gate, back string) string {
	x := `<startEvent id="s"/><userTask id="a"/><` + gate + ` id="split"/><userTask id="b"/><userTask id="c"/><` + gate + ` id="join"/><userTask id="d"/><endEvent id="e"/>` +
		flow("1", "s", "a") + flow("2", "a", "split") + flow("3", "split", "b") + flow("4", "split", "c") + flow("6", "c", "join") + flow("7", "join", "d")
	switch back {
	case "b":
		return x + `<exclusiveGateway id="g" default="ok"/>` + flow("5", "b", "g") + flow("ok", "g", "join") + cflow("no", "g", "split", "again == true") + flow("8", "d", "e")
	case "d":
		return x + `<exclusiveGateway id="g" default="ok"/>` + flow("5", "b", "join") + flow("8", "d", "g") + flow("ok", "g", "e") + cflow("no", "g", "a", "again == true")
	}
	return x + flow("5", "b", "join") + flow("8", "d", "e")
}

func TestAloneFrom(t *testing.T) {
	for _, x := range []struct {
		gate, back string
		want       map[string]bool
	}{
		{"parallelGateway", "", map[string]bool{"a": true, "b": false, "c": false, "d": true}},
		// going straight on from b it would stand at the join for ever
		{"parallelGateway", "b", map[string]bool{"a": true, "b": false, "c": false, "d": true}},
		{"parallelGateway", "d", map[string]bool{"a": true, "b": false, "c": false, "d": true}},
		{"inclusiveGateway", "", map[string]bool{"a": true, "b": true, "c": true, "d": true}},
		{"inclusiveGateway", "b", map[string]bool{"a": true, "b": true, "c": true, "d": true}},
	} {
		p := proc(t, beside(x.gate, x.back))
		for node, want := range x.want {
			if got := AloneFrom(p, node); got != want {
				t.Errorf("%s, back from %q: %s is %v", x.gate, x.back, node, got)
			}
		}
	}
}

// What AloneFrom says is what happens.
func TestAloneFromHoldsWhenTheCaseGoesOn(t *testing.T) {
	for _, gate := range []string{"parallelGateway", "inclusiveGateway"} {
		p := proc(t, beside(gate, ""))
		for _, node := range []string{"a", "b", "c", "d"} {
			e := eng()
			in := &Instance{ID: "i", Status: Completed, Vars: map[string]any{}}
			_, err := e.Reopen(context.Background(), p, in, node, "u")
			must(t, err)
			for i := 0; i < 10 && in.Status == Running; i++ {
				k := slices.IndexFunc(in.Tokens, func(x *Token) bool { return x.Wait == WaitUser })
				if k < 0 {
					break
				}
				done(t, e, p, in, in.Tokens[k].Node, nil)
			}
			if ends := in.Status == Completed; ends != AloneFrom(p, node) {
				t.Errorf("%s from %s: ended %v, %v", gate, node, ends, toks(in))
			}
		}
	}
}
