package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A daily report goes out once at its time, with the panels worked out.
func TestScheduledReport(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	s.S.PutUser(ctx, &store.UserProfile{ID: "boss", Active: true, Roles: []string{app.RoleSupervisor}})
	now := time.Date(2026, 11, 30, 7, 59, 0, 0, time.Local)
	s.Now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if _, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ops", FiscalYear: 2027}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SaveDashboard(ctx, boss, &store.Dashboard{Name: "x", Report: &store.Report{Enabled: true, Every: "daily", Emails: []string{"nope"}}}); err == nil {
		t.Fatal("bad address accepted")
	}
	d, err := s.SaveDashboard(ctx, boss, &store.Dashboard{Name: "Daily ops", From: "now-1d", To: "now",
		Report: &store.Report{Enabled: true, Every: "daily", At: "08:00", Emails: []string{"lead@example.test"}},
		Widgets: []store.Widget{{Type: "query", Title: "Started", Queries: []store.PanelQuery{{Ref: "A", Expr: `sum(count_over_time({event="case.started"}[$__range]))`}}, Options: map[string]any{"reduce": "last"}},
			{Type: "query", Title: "Lines", Viz: "logs", Queries: []store.PanelQuery{{Ref: "A", Expr: `{case_type="ops"}`}}}}})
	if err != nil {
		t.Fatal(err)
	}
	last := now.Add(-2 * time.Hour) // pretend yesterday's report went out
	d.Report.LastSent = &last
	s.S.PutDashboard(ctx, d)
	mails := func() []*store.OutboxMsg {
		ms, _ := s.S.ListOutbox(ctx, "", "", 100)
		var out []*store.OutboxMsg
		for _, m := range ms {
			if m.To == "lead@example.test" {
				out = append(out, m)
			}
		}
		return out
	}
	s.RunReports(ctx)
	if len(mails()) != 0 {
		t.Fatal("sent before 08:00")
	}
	now = now.Add(2 * time.Minute)
	if n, _ := s.RunReports(ctx); n != 1 {
		t.Fatalf("reports sent: %d", n)
	}
	s.RunReports(ctx)
	ms := mails()
	if len(ms) != 1 {
		t.Fatalf("mails: %d", len(ms))
	}
	if !strings.Contains(ms[0].Body, "Started") || !strings.Contains(ms[0].Body, " 2\n") || !strings.Contains(ms[0].Body, "lines") {
		t.Fatalf("body:\n%s", ms[0].Body)
	}
}
