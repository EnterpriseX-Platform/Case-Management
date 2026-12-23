package app

import (
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// An approval step built in Studio must expose the field its Approve/Reject
// sets, so the task screen can offer the choice and completion can require it.
func TestApprovalStepHasDecisionField(t *testing.T) {
	l := &Lifecycle{Stages: []store.LCStage{
		{Key: "work", Name: "Work", Kind: "primary", Steps: []store.LCStep{
			{Key: "submit", Name: "Submit", Kind: "task", Role: "r"},
			{Key: "approve", Name: "Approve", Kind: "approval", Role: "m"},
		}},
		{Key: "done", Name: "Done", Kind: "resolution"},
	}}
	xml, _, _, err := GenerateBPMN("p", "P", l)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := bpmn.ParseString(xml)
	if err != nil {
		t.Fatal(err)
	}
	if got := decisionField(ps[0], "approve"); got != "approve_approved" {
		t.Fatalf("approval decides %q, want approve_approved", got)
	}
	if got := decisionField(ps[0], "submit"); got != "" {
		t.Fatalf("plain task decides %q, want nothing", got)
	}
}

// The step's own outcome counts before a yes/no field another line asks.
func TestDecisionFieldPrefersItsOwnOutcome(t *testing.T) {
	read := func(first, second string) string {
		ps, err := bpmn.ParseString(`<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="p"><startEvent id="s"/><userTask id="sign"/><exclusiveGateway id="g"/><endEvent id="a"/><endEvent id="b"/>
<sequenceFlow id="f0" sourceRef="s" targetRef="sign"/><sequenceFlow id="f1" sourceRef="sign" targetRef="g"/>
<sequenceFlow id="f2" sourceRef="g" targetRef="a"><conditionExpression>` + first + `</conditionExpression></sequenceFlow>
<sequenceFlow id="f3" sourceRef="g" targetRef="b"><conditionExpression>` + second + `</conditionExpression></sequenceFlow></process></definitions>`)
		if err != nil {
			t.Fatal(err)
		}
		return decisionField(ps[0], "sign")
	}
	if got := read("${urgent == true}", "${sign_approved == false}"); got != "sign_approved" {
		t.Fatalf("decides %q", got)
	}
	if got := read("${amount == 2}", "${ok == true}"); got != "ok" {
		t.Fatalf("decides %q", got)
	}
}
