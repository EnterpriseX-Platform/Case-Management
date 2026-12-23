package app_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The set an assessor asks for: what the system sees, and what people say.
func TestEvidence(t *testing.T) {
	k := newKit(t, map[string][]string{"adm": {"chief"}, "aud": {app.RoleAuditor}})
	_, err := k.s.SaveSystemRoles(k.ctx, sysAdmin, []string{"chief"}, map[string][]string{"admin": {"chief"}}) // an administrator by the name of the organisation
	k.ok(err)
	adm, aud := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, app.Actor{ID: "aud", Roles: []string{app.RoleAuditor}}
	if _, err := k.s.Evidence(k.ctx, app.Actor{ID: "ann"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("anybody reads it: %v", err)
	}
	found := func() map[string]app.Evidence {
		x, err := k.s.Evidence(k.ctx, aud)
		k.ok(err)
		out := map[string]app.Evidence{}
		for _, l := range [][]app.Evidence{x.Found, x.Said, x.Own} {
			for _, e := range l {
				if e.Name.Th == "" || out[e.Key].Key != "" {
					t.Fatalf("no name, or twice: %+v", e)
				}
				out[e.Key] = e
			}
		}
		return out
	}
	if f := found(); f["mfa"].Found != "look" || !strings.Contains(f["mfa"].Facts.En, "1 administrators, 1 without") || f["trail"].Found != "look" || f["restore"].Found != "look" || f["systems"].Found != "off" || f["risk"].Found != "" {
		t.Fatalf("%+v", f)
	}
	_, err = k.s.SaveSecuritySettings(k.ctx, adm, store.Security{MFA: "required"})
	k.ok(err)
	_, err = k.s.SealAudit(k.ctx)
	k.ok(err)
	_, err = k.s.CheckAudit(k.ctx, adm)
	k.ok(err)
	if f := found(); f["mfa"].Found != "ok" || f["trail"].Found != "ok" {
		t.Fatalf("%+v %+v", f["mfa"], f["trail"])
	}

	rows := [][]string{{"มาตรฐาน", "ข้อ", "รายการ"}, {"มสพร.", "1.1", "แสดงชื่อหน่วยงาน"}, {}, {"มสพร.", "1.2", "มีการสำรองข้อมูล"}}
	if _, err := k.s.SaveEvidenceList(k.ctx, aud, rows); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("an auditor writes the list: %v", err)
	}
	for what, bad := range map[string][][]string{"twice": {{"a", "1", "x"}, {"a", "1", "y"}}, "half a row": {{"a", "1"}}, "nothing but headings": {{"มาตรฐาน", "ข้อ", "รายการ"}}, "nothing": nil} {
		if _, err := k.s.SaveEvidenceList(k.ctx, adm, bad); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if n, err := k.s.SaveEvidenceList(k.ctx, adm, [][]string{{"มสพร.", "ก", "แสดงชื่อหน่วยงาน"}}); err != nil || n != 1 {
		t.Fatalf("the first question was taken for a heading: %d %v", n, err)
	}
	n, err := k.s.SaveEvidenceList(k.ctx, adm, rows)
	k.ok(err)
	if n != 2 {
		t.Fatalf("%d rows", n)
	}
	for what, a := range map[string]app.EvidenceAnswer{
		"a line that is not there": {Key: "own:มสพร.|9", State: "done"},
		"what the system sees":     {Key: "mfa", State: "done"},
		"an unknown answer":        {Key: "risk", State: "sure"},
		"does not apply, no why":   {Key: "risk", State: "na"},
		"a check for the usual":    {Key: "risk", Check: "mfa"},
		"no such check":            {Key: "own:มสพร.|1.2", Check: "risk"},
	} {
		if _, err := k.s.AnswerEvidence(k.ctx, adm, a); err == nil {
			t.Errorf("%s: taken", what)
		}
	}
	if _, err := k.s.AnswerEvidence(k.ctx, aud, app.EvidenceAnswer{Key: "risk", State: "done"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("the auditor answers: %v", err)
	}
	_, err = k.s.AnswerEvidence(k.ctx, adm, app.EvidenceAnswer{Key: "own:มสพร.|1.2", State: "partly", Check: "restore", Where: "ตู้ 3"})
	k.ok(err)
	_, err = k.s.SaveEvidenceList(k.ctx, adm, append(rows, []string{"มสพร.", "1.3", "ใหม่"})) // read in again: the answer stays
	k.ok(err)
	if e := found()["own:มสพร.|1.2"]; e.Answer == nil || e.Answer.By != "adm" || e.Found != "look" {
		t.Fatalf("%+v", e)
	}
	k.ok(k.s.KeepDrill(k.ctx, &app.RestoreCheck{At: k.s.Now(), Backup: k.s.Now(), OK: true, Rows: 10}))
	if e := found()["own:มสพร.|1.2"]; e.Found != "ok" {
		t.Fatalf("%+v", e)
	}
	f, err := k.s.ExportEvidence(k.ctx, aud)
	k.ok(err)
	x, err := excelize.OpenReader(bytes.NewReader(f.Data))
	k.ok(err)
	last, _ := x.GetRows(x.GetSheetName(2))
	if len(x.GetSheetList()) != 3 || len(last) != 4 || !strings.Contains(strings.Join(last[2], "|"), "ตู้ 3") {
		t.Fatalf("%v", last)
	}
}
