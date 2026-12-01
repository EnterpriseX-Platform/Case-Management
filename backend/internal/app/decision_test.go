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
