package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// What a call that changes a case returns, and what the case page holds, is
// what the person may see: no hidden field, no unfinished answer of a
// colleague.
func TestAnswersHoldOnlyWhatOneMaySee(t *testing.T) {
	svc, do := headerServer(t)
	ctx := t.Context()
	seed := app.SystemActor("seed", app.RoleAdmin, app.RoleDesigner)
	if _, err := svc.CreateProcess(ctx, seed, store.ProcessDef{Key: "intake", Name: "Intake"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := svc.CreateDraft(ctx, seed, "intake", `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0">
<process id="p"><startEvent id="s"/><userTask id="a" name="A" cm:role="clerk"/><userTask id="b" name="B" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="a"/><sequenceFlow id="2" sourceRef="a" targetRef="b"/><sequenceFlow id="3" sourceRef="b" targetRef="e"/></process></definitions>`, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutModel(ctx, seed, v.ID, &store.CaseModel{Data: []store.DataField{{Key: "note", Type: "text"}, {Key: "secret", Type: "text"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetFieldAccess(ctx, seed, v.ID, map[string]app.FieldAccess{"secret": {HiddenFor: []string{"clerk"}}}); err != nil {
		t.Fatal(err)
	}
	for i, x := range []string{"submit", "approve", "publish"} {
		by := seed
		if i > 0 {
			by = app.SystemActor("checker", app.RoleApprover)
		}
		if _, err := svc.Transition(ctx, by, v.ID, x); err != nil {
			t.Fatal(err)
		}
	}
	c, err := svc.StartCase(ctx, seed, app.StartInput{ProcessKey: "intake", Vars: map[string]any{"note": "seen", "secret": "s3cret"}})
	if err != nil {
		t.Fatal(err)
	}
	ws, _ := svc.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	code, body := do("POST", "/api/work/"+ws[0].ID+"/complete", "amy", "clerk", map[string]any{"note": "done"})
	if code != 200 || strings.Contains(body, "s3cret") || !strings.Contains(body, "done") {
		t.Fatalf("finishing: %d %s", code, body)
	}
	ws, _ = svc.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen}})
	if code, body = do("POST", "/api/work/"+ws[0].ID+"/claim", "amy", "clerk", nil); code != 200 {
		t.Fatal(body)
	}
	if code, body = do("POST", "/api/work/"+ws[0].ID+"/draft", "amy", "clerk", map[string]any{"note": "half a thought"}); code != 200 {
		t.Fatal(body)
	}
	for user, want := range map[string]bool{"amy": true, "ann": false} {
		code, body = do("GET", "/api/cases/"+c.ID, user, "clerk", nil)
		var x struct{ Work []store.Work }
		if err := json.Unmarshal([]byte(body), &x); code != 200 || err != nil || strings.Contains(body, "s3cret") {
			t.Fatalf("%s: %d %v %s", user, code, err, body)
		}
		if got := strings.Contains(body, "half a thought"); got != want {
			t.Fatalf("%s reads the draft: %v", user, got)
		}
	}
	if code, body = do("GET", "/api/me", "system:timer", "clerk", nil); code != 403 {
		t.Fatalf("a name of the server signs in: %d %s", code, body)
	}
	if code, _ = do("POST", "/api/alerts/preview", "amy", "clerk", map[string]any{"query": `count_over_time({event=~".+"}[5m])`, "op": ">"}); code != 403 {
		t.Fatalf("anybody tries an alert rule: %d", code)
	}
}
