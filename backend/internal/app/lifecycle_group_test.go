package app

import (
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The settings chosen on a stage step reach the generated flow, which can run.
func TestLifecycleGroup(t *testing.T) {
	hundred := 100.0
	l := &Lifecycle{Stages: []store.LCStage{
		{Key: "ask", Name: "Ask", Kind: "primary", Steps: []store.LCStep{{Key: "fill-in", Name: "Fill in", Kind: "task", Role: "clerk"}}},
		{Key: "decide", Name: "Decide", Kind: "primary", Steps: []store.LCStep{
			{Key: "board", Name: "Board", Kind: "approval", OnReject: "fill-in", SendBack: "fill-in", Group: &engine.Panel{Kind: "vote", Rule: "majority", Role: "member"}},
			{Key: "sign", Name: "Sign", Kind: "approval", When: "amount > 0", Group: &engine.Panel{Kind: "levels", Amount: "amount", Levels: []engine.PanelLevel{{Role: "head", UpTo: &hundred}, {Role: "director"}}}},
		}},
		{Key: "done", Name: "Done", Kind: "resolution"},
	}}
	xml, _, _, err := GenerateBPMN("buy", "Buy", l)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := ValidateBPMN(xml)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"board": "board_approved", "sign": "sign_approved"} {
		pn, err := engine.PanelOf(p.Nodes[id])
		if err != nil || pn == nil || pn.Check() != nil || pn.Decision != want || pn.Result != id+"_answers" {
			t.Fatalf("%s: %+v %v", id, pn, err)
		}
	}
	if got := sendBackSteps(p.Nodes["board"]); len(got) != 1 || got[0] != "fill_in" {
		t.Fatalf("send back: %v", got)
	}
	l.Stages[1].Steps[0].SendBack = "nowhere"
	if _, _, _, err := GenerateBPMN("buy", "Buy", l); err == nil {
		t.Fatal("a step that does not exist was accepted")
	}
}

// Steps are listed the way work passes them, whatever their ids are.
func TestFlowOrder(t *testing.T) {
	step := func(k string) store.LCStep {
		return store.LCStep{Key: k, Name: k, Kind: "approval", Role: "r", OnReject: "z-first"}
	}
	xml, _, _, err := GenerateBPMN("x", "X", &Lifecycle{Stages: []store.LCStage{
		{Key: "a", Name: "A", Kind: "primary", Steps: []store.LCStep{{Key: "z-first", Name: "First", Kind: "task"}, step("m-second")}},
		{Key: "b", Name: "B", Kind: "primary", Steps: []store.LCStep{step("a-third")}}, {Key: "c", Name: "C", Kind: "resolution"}}})
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := ValidateBPMN(xml)
	if err != nil {
		t.Fatal(err)
	}
	o := flowOrder(p)
	if !(o["start"] < o["z_first"] && o["z_first"] < o["m_second"] && o["m_second"] < o["a_third"] && o["a_third"] < o["end"]) {
		t.Fatalf("%v", o)
	}
}
