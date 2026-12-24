package app_test

import (
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Case events become log lines that Explore can query; viewers only see
// case types their access allows; label choice comes from settings.
func TestEventLog(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	for i := 0; i < 3; i++ {
		if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := s.Now().Add(-time.Hour), s.Now().Add(time.Hour)
	r, err := s.QueryLogs(ctx, boss, app.LogRequest{Query: `{case_type="ops", event="case.started"}`, From: from, To: to})
	if err != nil {
		t.Fatal(err)
	}
	if r.Matched != 3 {
		t.Fatalf("case.started lines: %d", r.Matched)
	}
	r, _ = s.QueryLogs(ctx, boss, app.LogRequest{Query: `{case_type="ops"} | json | event="work.created" | line_format "{{.case}}"`, From: from, To: to})
	if r.Matched == 0 || r.Rows[0].Line == "" {
		t.Fatalf("work.created via json: %+v", r.Rows)
	}
	m, err := s.QueryLogs(ctx, boss, app.LogRequest{Query: `sum by (event) (count_over_time({case_type="ops"}[1h]))`, From: from, To: to})
	if err != nil || m.Kind != "matrix" || len(m.Series) < 2 {
		t.Fatalf("metric: %+v %v", m, err)
	}
	ls, _ := s.LogLabelValues(ctx, boss, from, to, "")
	found := false
	for _, l := range ls {
		if l.Name == "event" && l.Values["case.started"] == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("labels: %+v", ls)
	}
	vals, err := s.VariableValues(ctx, boss, `label_values({case_type="ops"}, event)`, from, to)
	if err != nil || len(vals) < 2 {
		t.Fatalf("variable: %v %v", vals, err)
	}
	// a role with no access to the case type sees nothing
	if _, err := s.SaveAccessPolicy(ctx, admin, &store.AccessPolicy{Role: "auditor", Entries: []store.AccessEntry{{Target: "area:dashboards", Level: "view"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAccessPolicy(ctx, admin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:ops", Level: "work", AllActions: true}}}); err != nil {
		t.Fatal(err)
	}
	aud := app.Actor{ID: "aud", Roles: []string{"auditor"}}
	if _, err := s.QueryLogs(ctx, aud, app.LogRequest{Query: `{case_type="ops"}`, From: from, To: to}); err != app.ErrForbidden {
		t.Fatalf("Explore must be closed to roles not named in the setting: %v", err)
	}
	if _, err := s.SaveObservability(ctx, admin, &store.Observability{ExploreRoles: []string{"auditor"}}); err != nil {
		t.Fatal(err)
	}
	ra, err := s.QueryLogs(ctx, aud, app.LogRequest{Query: `{case_type="ops"}`, From: from, To: to})
	if err != nil || ra.Matched != 0 {
		t.Fatalf("auditor saw %d lines (%v)", ra.Matched, err)
	}
	// labels are configurable: make "step" a label, then select on it
	if _, err := s.SaveObservability(ctx, admin, &store.Observability{Labels: []string{"case_type", "event", "level", "step"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027}); err != nil {
		t.Fatal(err)
	}
	rs, _ := s.QueryLogs(ctx, boss, app.LogRequest{Query: `{step=~".+"}`, From: from, To: to})
	if rs.Matched == 0 {
		t.Fatal("configured label not indexed")
	}
	if _, err := s.SaveObservability(ctx, boss, &store.Observability{Labels: []string{"x"}}); err == nil {
		t.Fatal("supervisor changed log settings")
	}
	if _, err := s.QueryLogs(ctx, boss, app.LogRequest{Query: `{case_type=`}); err == nil {
		t.Fatal("bad query accepted")
	}
}

// An alert rule goes pending, fires after its period, notifies contacts and
// resolves when the condition clears.
func TestAlertRules(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	now := time.Now()
	s.Now = func() time.Time { return now }
	cs, err := s.SaveContacts(ctx, boss, []store.Contact{{ID: "ops", Name: "Ops", Emails: []string{"ops@example.test"}}})
	if err != nil || !id.Valid(cs[0].ID) {
		t.Fatalf("a contact with an id of its own making: %+v %v", cs, err)
	}
	if _, err := s.SaveAlertRule(ctx, boss, store.AlertRule{Name: "bad", Query: `{a="b"}`, Op: ">"}); err == nil {
		t.Fatal("log query accepted as an alert")
	}
	r, err := s.SaveAlertRule(ctx, boss, store.AlertRule{Name: "Busy", Query: `sum(count_over_time({case_type="ops", event="case.started"}[5m]))`,
		Op: ">", Threshold: 1, Every: "1m", For: "2m", Contacts: []string{cs[0].ID}, Message: "{{ $value }} cases started"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027}); err != nil {
			t.Fatal(err)
		}
	}
	state := func() string {
		vs, _ := s.AlertRules(ctx, boss)
		for _, v := range vs {
			if v.ID == r.ID {
				return v.Status.State
			}
		}
		return ""
	}
	s.RunAlerts(ctx)
	if state() != "pending" {
		t.Fatalf("want pending, got %s", state())
	}
	now = now.Add(2*time.Minute + time.Second)
	s.RunAlerts(ctx)
	if state() != "firing" {
		t.Fatalf("want firing, got %s", state())
	}
	ms, _ := s.S.ListOutbox(ctx, "", "", 100)
	mails := 0
	for _, m := range ms {
		if m.Kind == "email" && m.To == "ops@example.test" {
			mails++
		}
	}
	if mails != 1 {
		t.Fatalf("firing mails: %d", mails)
	}
	now = now.Add(20 * time.Minute)
	s.RunAlerts(ctx)
	if state() != "normal" {
		t.Fatalf("want normal after the window, got %s", state())
	}
	lr, _ := s.QueryLogs(ctx, boss, app.LogRequest{Query: `{event=~"alert.+"}`, From: now.Add(-time.Hour), To: now})
	if lr.Matched != 2 {
		t.Fatalf("alert lines: %d", lr.Matched)
	}
}
