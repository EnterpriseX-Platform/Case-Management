package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// save changes an app the way the assembly page does.
func (r *appRun) save(key string, f func(a *store.App, e *app.AppEdit)) {
	r.t.Helper()
	a, err := r.s.S.GetApp(r.ctx, key)
	if err != nil {
		r.t.Fatal(err)
	}
	e := app.AppEdit{Rev: a.Rev}
	f(a, &e)
	if _, err := r.s.SaveApp(r.ctx, admin, key, e); err != nil {
		r.t.Fatal(err)
	}
}

func (r *appRun) work(id string) *store.Work {
	r.t.Helper()
	w, err := r.s.S.GetWork(r.ctx, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return w
}

func forbidden(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%s: %v", what, err)
	}
}

// Work somebody holds is no way back into an app they left, and it does not
// wait for them.
func TestWorkHeldByWhoLeft(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	c, w := r.open(amy, "alpha")
	if _, err := r.s.Claim(r.ctx, amy, w.ID); err != nil {
		t.Fatal(err)
	}
	refused := func(what string) {
		t.Helper()
		_, _, _, _, err := r.s.OpenWork(r.ctx, amy, w.ID)
		forbidden(t, what+": opens it", err)
		_, err = r.s.SaveDraft(r.ctx, amy, w.ID, map[string]any{"x": 1})
		forbidden(t, what+": writes a draft", err)
		_, err = r.s.Complete(r.ctx, amy, w.ID, map[string]any{})
		forbidden(t, what+": finishes it", err)
		_, err = r.s.ViewCase(r.ctx, amy, c.ID)
		forbidden(t, what+": sees the case", err)
		if ws, _ := r.s.Inbox(r.ctx, amy, false); len(ws) != 0 {
			t.Fatalf("%s: still on the list", what)
		}
	}
	if _, err := r.s.PauseApp(r.ctx, admin, "alpha", true); err != nil {
		t.Fatal(err)
	}
	refused("closed app")
	if _, err := r.s.PauseApp(r.ctx, admin, "alpha", false); err != nil {
		t.Fatal(err)
	}
	if x := r.work(w.ID); x.Assignee != "amy" {
		t.Fatal("closing the app took the work away")
	}
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		e.Access = &store.AppAccess{Members: []store.AppMember{{User: "u1", Roles: []string{"clerk"}}}}
	})
	refused("taken out")
	if x := r.work(w.ID); x.Assignee != "" || x.Status != store.WorkOpen {
		t.Fatalf("still held by %q (%s)", x.Assignee, x.Status)
	}
	if _, err := r.s.Complete(r.ctx, r.as("u1", "clerk"), w.ID, map[string]any{}); err != nil {
		t.Fatalf("the one who has the role now: %v", err)
	}
}

// A name that looks like the server's gives nothing.
func TestNamesLikeTheServers(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	c, w := r.open(amy, "alpha")
	for _, id := range []string{"systems@agency.go.th", "system:timer", "system"} {
		by := r.as(id)
		_, err := r.s.EnterApp(r.ctx, by, "alpha", false)
		forbidden(t, id+" enters", err)
		_, err = r.s.ViewCase(r.ctx, by, c.ID)
		forbidden(t, id+" sees", err)
		_, err = r.s.Complete(r.ctx, by, w.ID, map[string]any{})
		forbidden(t, id+" finishes", err)
	}
}

func TestMessagesNeedTheCase(t *testing.T) {
	r := twoApps(t)
	c, _ := r.open(r.as("amy", "a-staff"), "alpha")
	bob := r.as("bob", "b-staff")
	_, err := r.s.Message(r.ctx, bob, c.ID, "paid", "", map[string]any{"approved": true})
	forbidden(t, "a case of another app", err)
	_, err = r.s.Message(r.ctx, bob, "", "paid", "", nil)
	forbidden(t, "every case", err)
	forbidden(t, "a signal", r.s.Signal(r.ctx, bob, "go", nil))
	if _, err := r.s.Message(r.ctx, r.as("amy", "a-staff"), c.ID, "paid", "", nil); err != nil {
		t.Fatalf("one's own case: %v", err)
	}
}

// Rules, queues and stand-ins of the organisation never hand work of an app
// to people who may not open it.
func TestAppWorkStaysWithItsPeople(t *testing.T) {
	r := twoApps(t)
	amy := r.as("amy", "a-staff")
	rule := func(then store.AssignAction) {
		t.Helper()
		if rs, _ := r.s.S.ListAssignRules(r.ctx); len(rs) > 0 {
			if err := r.s.DeleteAssignRule(r.ctx, admin, rs[0].ID); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := r.s.SaveAssignRule(r.ctx, admin, &store.AssignRule{Name: "r", Active: true, Then: then}); err != nil {
			t.Fatal(err)
		}
	}
	for _, then := range []store.AssignAction{{Mode: "workload", Queue: "triage"}, {Mode: "roundrobin", Queue: "triage"}, {Mode: "user", User: "u1"}} {
		rule(then)
		if _, w := r.open(amy, "alpha"); w.Assignee != "" {
			t.Fatalf("%s gave it to %s", then.Mode, w.Assignee)
		}
	}
	rule(store.AssignAction{Mode: "role", Role: "clerk"})
	_, w := r.open(amy, "alpha")
	if w.Role != "a:alpha:clerk" {
		t.Fatalf("addressed to %s", w.Role)
	}
	if ws, _ := r.s.Inbox(r.ctx, amy, false); !slices.ContainsFunc(ws, func(x *store.Work) bool { return x.ID == w.ID }) {
		t.Fatal("amy is not offered it")
	}
	rule(store.AssignAction{Mode: "user", User: "amy"})
	r.s.S.PutUser(r.ctx, &store.UserProfile{ID: "amy", Roles: []string{"a-staff"}, Active: true, OOO: &store.OutOfOffice{Delegate: "u1"}})
	if _, w = r.open(amy, "alpha"); w.Assignee == "u1" {
		t.Fatal("the stand-in got it")
	}
	if _, err := r.s.Reassign(r.ctx, admin, w.ID, "u1", ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("handed over by hand: %v", err)
	}
	if _, err := r.s.Bulk(r.ctx, admin, []string{w.ID}, "reassign", "u1", 0); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("handed over in bulk: %v", err)
	}
}

func (r *appRun) version() *store.Version {
	r.t.Helper()
	v, err := r.s.Clone(r.ctx, designer, r.v1, 2027)
	if err != nil {
		r.t.Fatal(err)
	}
	return v
}

// A case of an app runs on the version that was approved for it.
func TestAppVersionCannotBeChosen(t *testing.T) {
	r := twoApps(t)
	v2 := r.version()
	publish(t, r.s, r.ctx, v2.ID)
	amy := r.as("amy", "a-staff")
	_, err := r.s.StartCase(r.in(amy, "alpha"), amy, app.StartInput{VersionID: v2.ID})
	forbidden(t, "in the app", err)
	_, err = r.s.StartCase(r.ctx, amy, app.StartInput{VersionID: v2.ID})
	forbidden(t, "around the app", err)
	_, err = r.s.StartCase(r.ctx, amy, app.StartInput{VersionID: r.v1, Test: true})
	forbidden(t, "as a test", err)
	if c, err := r.s.StartCase(r.ctx, amy, app.StartInput{VersionID: r.v1}); err != nil || c.App != "alpha" {
		t.Fatalf("the approved one: %+v %v", c, err)
	}
}

func (r *appRun) pin(key string, v *store.Version) {
	r.t.Helper()
	r.save(key, func(a *store.App, e *app.AppEdit) {
		a.Draft.Parts[0].VersionID = v.ID
		e.Draft = &a.Draft
	})
}

func (r *appRun) status(id string) store.VersionStatus {
	v, err := r.s.S.GetVersion(r.ctx, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return v.Status
}

// Taking a release back only opens what it sent for review itself.
func TestWithdrawingLeavesOthersReviews(t *testing.T) {
	r := twoApps(t)
	v2 := r.version()
	if _, err := r.s.Transition(r.ctx, designer, v2.ID, "submit"); err != nil {
		t.Fatal(err)
	}
	r.pin("alpha", v2)
	x, err := r.s.RequestRelease(r.ctx, designer, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.DecideRelease(r.ctx, designer, "alpha", x.No, false, ""); err != nil || r.status(v2.ID) != store.InReview {
		t.Fatalf("%v: a review of somebody else became %s", err, r.status(v2.ID))
	}
	// two apps wait with a version one of them sent: the last one opens it
	v3 := r.version()
	r.pin("alpha", v3)
	r.pin("beta", v3)
	xa, err := r.s.RequestRelease(r.ctx, designer, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	xb, err := r.s.RequestRelease(r.ctx, designer, "beta", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.DecideRelease(r.ctx, designer, "alpha", xa.No, false, ""); err != nil || r.status(v3.ID) != store.InReview {
		t.Fatalf("%v: beta still waits with it, now %s", err, r.status(v3.ID))
	}
	if _, err := r.s.DecideRelease(r.ctx, designer, "beta", xb.No, false, ""); err != nil || r.status(v3.ID) != store.Draft {
		t.Fatalf("%v: nobody waits with it, still %s", err, r.status(v3.ID))
	}
}

// Who does a step is part of what was approved.
func TestApprovedStepsStay(t *testing.T) {
	r := twoApps(t)
	change := func(id string) error {
		return r.s.PutBindings(r.ctx, designer, id, []store.Binding{{NodeID: "triage", Role: "nobody-has-it"}})
	}
	if err := change(r.v1); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("in use: %v", err)
	}
	if err := r.s.PutBindings(r.ctx, designer, r.v1, []store.Binding{{NodeID: "triage", SLA: "P1D"}}); err != nil {
		t.Fatalf("a deadline can change: %v", err)
	}
	v2 := r.version()
	r.pin("alpha", v2)
	x, err := r.s.RequestRelease(r.ctx, designer, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := change(v2.ID); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("waiting: %v", err)
	}
	off := false
	if err := r.s.PutBindings(r.ctx, designer, v2.ID, []store.Binding{{NodeID: "triage", Enabled: &off}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.DecideRelease(r.ctx, approver, "alpha", x.No, true, ""); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("approved something else than was sent: %v", err)
	}
}

// Running cases keep their people when a release drops their role or their
// case type, and dropping it opens them to nobody.
func TestDroppedRolesAndParts(t *testing.T) {
	r := twoApps(t)
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		a.Draft.Parts[0].Rules[0].See = "org"
		e.Draft = &a.Draft
	})
	r.release("alpha")
	p := func(id, org string) app.Actor {
		by := r.as(id, "a-staff")
		r.s.S.PutUser(r.ctx, &store.UserProfile{ID: id, Roles: []string{"a-staff"}, Active: true, Organization: org})
		return by
	}
	x, x2, y := p("x", "X"), p("x2", "X"), p("y", "Y")
	c, w := r.open(x, "alpha")

	// release 3: another case type, and the role has another name
	r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "other", Name: "Other"})
	v, _, err := r.s.CreateDraft(r.ctx, designer, "other", strings.ReplaceAll(oneStep, `"clerk"`, `"officer"`), "", 2027)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, r.s, r.ctx, v.ID)
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		d := content("alpha", v.ID, "a-staff", "AL")
		d.Roles[0].Key, d.Parts[0].Process, d.Parts[0].Rules[0].Role = "officer", "other", "officer"
		d.Menu[1].Ref, d.Menu[1].Roles = "other", []string{"officer"}
		e.Draft = d
	})
	d, err := r.s.AppDetail(r.ctx, designer, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"role-dropped", "part-dropped"} {
		if !slices.ContainsFunc(d.Checks, func(x store.AppCheck) bool { return x.Code == code }) {
			t.Fatalf("no word about %s: %+v", code, d.Checks)
		}
	}
	r.release("alpha")
	x, x2, y = p("x", "X"), p("x2", "X"), p("y", "Y") // signed in again
	_, err = r.s.ViewCase(r.ctx, y, c.ID)
	forbidden(t, "another organisation sees it", err)
	if ws, _ := r.s.Inbox(r.ctx, y, false); len(ws) != 0 {
		t.Fatal("another organisation is offered it")
	}
	_, err = r.s.Claim(r.ctx, y, w.ID)
	forbidden(t, "another organisation takes it", err)
	_, err = r.s.StartCase(r.in(x, "alpha"), x, app.StartInput{ProcessKey: "intake"})
	forbidden(t, "a new case of the dropped type", err)
	if _, err := r.s.Complete(r.ctx, x2, w.ID, map[string]any{}); err != nil {
		t.Fatalf("a colleague finishes it: %v", err)
	}
	co, err := r.s.StartCase(r.in(x, "alpha"), x, app.StartInput{ProcessKey: "other"})
	if err != nil {
		t.Fatal(err)
	}
	// and back again: the case of release 3 still has its officer
	if _, err := r.s.GoBack(r.ctx, approver, "alpha", 2, "a mistake"); err != nil {
		t.Fatal(err)
	}
	ws, _ := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: co.ID})
	if _, err := r.s.Complete(r.ctx, p("x2", "X"), ws[0].ID, map[string]any{}); err != nil {
		t.Fatalf("after going back: %v", err)
	}
}

// A duty lets a person in to look after the app; what everyone in the app
// may do does not come with it.
func TestDutyIsNoRole(t *testing.T) {
	r := twoApps(t)
	c, w := r.open(r.as("amy", "a-staff"), "alpha")
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		a.Draft.Parts[0].Rules = []store.AppPartRule{{Role: "*", Create: true, See: "all"}}
		e.Draft = &a.Draft
		e.Team = append(a.Team, store.AppDuty{User: "u3", Duty: "auditor"})
	})
	r.release("alpha")
	aud := r.as("u3", "clerk")
	if got, err := r.s.ViewCase(r.ctx, aud, c.ID); err != nil || got.ID != c.ID {
		t.Fatalf("an auditor cannot look: %v", err)
	}
	if a := r.s.Access(r.ctx, aud, c); a.Level != "view" || a.Allows("anything") {
		t.Fatalf("an auditor may %+v", a)
	}
	_, err := r.s.StartCase(r.in(aud, "alpha"), aud, app.StartInput{ProcessKey: "intake"})
	forbidden(t, "an auditor opens a case", err)
	_, err = r.s.Claim(r.ctx, aud, w.ID)
	forbidden(t, "an auditor takes work", err)
}

// The event log shows events of an app to those who see its cases.
func TestLogKeepsAppsApart(t *testing.T) {
	r := twoApps(t)
	if _, err := r.s.SaveObservability(r.ctx, admin, &store.Observability{ExploreRoles: []string{"a-staff", "b-staff"}}); err != nil {
		t.Fatal(err)
	}
	amy, bob := r.as("amy", "a-staff"), r.as("bob", "b-staff")
	r.open(amy, "alpha")
	r.open(bob, "beta")
	*r.now = r.now.Add(1)
	lines := func(by app.Actor, key string) (n int, all string) {
		t.Helper()
		ctx := r.ctx
		if key != "" {
			ctx = r.in(by, key)
		}
		x, err := r.s.QueryLogs(ctx, by, app.LogRequest{Query: `{event="case.started"}`})
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range x.Rows {
			all += l.Line
		}
		return len(x.Rows), all
	}
	if n, all := lines(amy, ""); n != 1 || strings.Contains(all, "BE-") {
		t.Fatalf("amy reads %d: %s", n, all)
	}
	if n, _ := lines(admin, "alpha"); n != 1 {
		t.Fatalf("inside alpha an administrator reads %d", n)
	}
	if n, _ := lines(admin, ""); n != 2 {
		t.Fatalf("an administrator reads %d", n)
	}
	rule := store.AlertRule{Name: "x", Query: `sum(count_over_time({event="case.started"}[5m]))`, Op: ">", Threshold: 0}
	_, _, _, _, err := r.s.PreviewRule(r.ctx, r.as("plain"), rule)
	forbidden(t, "anybody tries a rule", err)
}

// Case numbers are given once, also when two micro apps share a prefix.
func TestSamePrefixTwice(t *testing.T) {
	r := twoApps(t)
	r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "other", Name: "Other"})
	v, _, _ := r.s.CreateDraft(r.ctx, designer, "other", oneStep, "", 2027)
	publish(t, r.s, r.ctx, v.ID)
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		p := a.Draft.Parts[0]
		p.Process, p.VersionID = "other", v.ID
		a.Draft.Parts = append(a.Draft.Parts, p)
		e.Draft = &a.Draft
	})
	if d, _ := r.s.AppDetail(r.ctx, designer, "alpha"); !slices.ContainsFunc(d.Checks, func(x store.AppCheck) bool { return x.Code == "prefix-taken" }) {
		t.Fatalf("no word about it: %+v", d.Checks)
	}
	r.release("alpha")
	amy, seen := r.as("amy", "a-staff"), map[string]bool{}
	for _, k := range []string{"intake", "other", "intake", "other"} {
		c, err := r.s.StartCase(r.in(amy, "alpha"), amy, app.StartInput{ProcessKey: k})
		if err != nil || seen[c.Number] {
			t.Fatalf("%s: %+v %v", k, c, err)
		}
		seen[c.Number] = true
	}
}

// A newer file of an app leaves alone who gets the dashboard and its report.
func TestImportKeepsDashboardSettings(t *testing.T) {
	r := twoApps(t)
	d := &store.Dashboard{ID: "figures", Name: "Figures", Roles: []string{"a-staff"},
		Report: &store.Report{Enabled: true, Every: "daily", At: "08:00", Emails: []string{"desk@example.test"}}}
	if _, err := r.s.SaveDashboard(r.ctx, admin, d); err != nil {
		t.Fatal(err)
	}
	b := &importer.Bundle{Dashboards: []store.Dashboard{{ID: "figures", Name: "Figures 2"}}}
	if _, err := importer.Commit(r.ctx, r.s, designer, b, "x"); err != nil {
		t.Fatal(err)
	}
	got, err := r.s.Dashboard(r.ctx, admin, "figures")
	if err != nil || got.Name != "Figures 2" || got.Report == nil || !slices.Equal(got.Roles, []string{"a-staff"}) || got.Owner != admin.ID {
		t.Fatalf("%+v %v", got, err)
	}
}

// A report set up in an app is about that app when the scheduler sends it.
func TestReportStaysInItsApp(t *testing.T) {
	r := twoApps(t)
	both := r.as("both", "a-staff", "b-staff")
	r.open(both, "alpha")
	cb, _ := r.open(both, "beta")
	d := &store.Dashboard{ID: "figures", Name: "Figures", Owner: "both", Widgets: []store.Widget{{Type: "cases", Title: "Cases"}},
		Report: &store.Report{Enabled: true, Every: "daily", At: "08:00", Emails: []string{"desk@example.test"}, App: "alpha"}}
	if err := r.s.S.PutDashboard(r.ctx, d); err != nil {
		t.Fatal(err)
	}
	last := r.now.AddDate(0, 0, -3)
	d.Report.LastSent = &last
	r.s.S.PutDashboard(r.ctx, d)
	if n, err := r.s.RunReports(r.ctx); err != nil || n != 1 {
		t.Fatalf("%d sent, %v", n, err)
	}
	ms, err := r.s.S.ListOutbox(r.ctx, "email", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range ms {
		if m.To == "desk@example.test" {
			found = true
			if strings.Contains(m.Body, cb.Number) || !strings.Contains(m.Body, "AL-") {
				t.Fatalf("report: %s", m.Body)
			}
		}
	}
	if !found {
		t.Fatal("no mail")
	}
}

// Two people change an app at the same moment: one of them is told, and a
// release that was approved stays in use.
func TestAppChangesOneAfterTheOther(t *testing.T) {
	r := twoApps(t)
	for round := 0; round < 5; round++ {
		x, err := r.s.RequestRelease(r.ctx, designer, "alpha", "")
		if err != nil {
			t.Fatal(err)
		}
		a, _ := r.s.S.GetApp(r.ctx, "alpha")
		done := make(chan error, 3)
		go func() {
			_, err := r.s.DecideRelease(r.ctx, approver, "alpha", x.No, true, "")
			done <- err
		}()
		saved := make(chan bool, 2)
		for i := 0; i < 2; i++ {
			go func() {
				_, err := r.s.SaveApp(r.ctx, admin, "alpha", app.AppEdit{Rev: a.Rev, Access: &a.Access})
				saved <- err == nil
				if errors.Is(err, app.ErrConflict) {
					err = nil
				}
				done <- err
			}()
		}
		for i := 0; i < 3; i++ {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		if <-saved && <-saved {
			t.Fatal("both saves of the same state were taken")
		}
		if a, _ = r.s.S.GetApp(r.ctx, "alpha"); a.Live != x.No {
			t.Fatalf("release %d was approved, %d is in use", x.No, a.Live)
		}
	}
}
