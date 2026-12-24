package bpmn

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const head = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="p">`

// A drawing need not list the lines at its steps. The ways are then asked in
// the order they are written, in every process that reads the drawing: they
// used to come in the order a map happened to have, another one each time.
func TestWaysKeepTheOrderTheyAreWrittenIn(t *testing.T) {
	var want, late []string
	x := head + `<startEvent id="s"/><userTask id="a"/><exclusiveGateway id="g"/><endEvent id="e"/>` +
		`<sequenceFlow id="in" sourceRef="s" targetRef="a"/><sequenceFlow id="on" sourceRef="a" targetRef="g"/>`
	for i := range 12 {
		f, b := fmt.Sprintf("f%d", 12-i), fmt.Sprintf("b%d", 12-i)
		want, late = append(want, f), append(late, b)
		x += `<sequenceFlow id="` + f + `" sourceRef="g" targetRef="e"/><boundaryEvent id="` + b + `" attachedToRef="a"><errorEventDefinition/></boundaryEvent>` +
			`<sequenceFlow id="x` + b + `" sourceRef="` + b + `" targetRef="e"/>`
	}
	for range 20 {
		ps, err := ParseString(x + `</process></definitions>`)
		if err != nil {
			t.Fatal(err)
		}
		if got := ps[0].Nodes["g"].Outgoing; !slices.Equal(got, want) {
			t.Fatalf("ways %v, written %v", got, want)
		}
		var got []string
		for _, b := range ps[0].Boundaries("a") {
			got = append(got, b.ID)
		}
		if !slices.Equal(got, late) {
			t.Fatalf("events at the step %v, written %v", got, late)
		}
	}
	// what a step lists is its order, and a line it forgot comes after it
	ps, err := ParseString(strings.Replace(x, `<exclusiveGateway id="g"/>`, `<exclusiveGateway id="g"><outgoing>f3</outgoing><outgoing>f12</outgoing></exclusiveGateway>`, 1) + `</process></definitions>`)
	if err != nil {
		t.Fatal(err)
	}
	if got := ps[0].Nodes["g"].Outgoing; len(got) != 12 || got[0] != "f3" || got[1] != "f12" || got[2] != "f11" {
		t.Fatalf("ways %v", got)
	}
}

// A step that lists a line nobody drew, one of another step, or one twice: a
// case that came there brought the server down, or went the same way twice.
func TestStepsListOnlyTheirOwnLines(t *testing.T) {
	ps, err := ParseString(head + `<startEvent id="s"/><parallelGateway id="g" default="gone"><incoming>1</incoming><incoming>gone</incoming><outgoing>gone</outgoing><outgoing>2</outgoing><outgoing>2</outgoing><outgoing>1</outgoing></parallelGateway><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="g"/><sequenceFlow id="2" sourceRef="g" targetRef="e"/></process></definitions>`)
	if err != nil {
		t.Fatal(err)
	}
	if g := ps[0].Nodes["g"]; !slices.Equal(g.Outgoing, []string{"2"}) || !slices.Equal(g.Incoming, []string{"1"}) || g.DefaultFlow != "" {
		t.Fatalf("%+v", g)
	}
	if _, err := ParseString(head + `<startEvent id="s"><outgoing>gone</outgoing></startEvent><endEvent id="e"/></process></definitions>`); err == nil {
		t.Fatal("a start that leads nowhere was accepted")
	}
}
