package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// The calendar of an app goes along in its pack. Where it arrives people
// change it, and a later import leaves that alone.
func TestCalendarsTravelInAnAppPack(t *testing.T) {
	r := twoApps(t)
	ctx, boss := engine.WithApp(r.ctx, "alpha"), app.Actor{ID: "boss", Roles: []string{app.RoleAdmin, app.RoleDesigner}}
	p, err := r.s.SavePlan(ctx, boss, app.Plan{Name: "Year", Edit: []string{"clerk"}, Groups: []app.PlanGroup{{Key: "g1", Name: "Prepare"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []app.Activity{{Title: "Send", From: "2028-02-29", To: "2028-03-10", Group: "g1", Process: "intake"}, {Title: "Meet", From: "2027-01-05", Status: "done"}} {
		if _, err := r.s.SaveActivity(ctx, boss, p.ID, a); err != nil {
			t.Fatal(err)
		}
	}
	r.save("alpha", func(a *store.App, e *app.AppEdit) {
		e.Draft = &a.Draft
		e.Draft.Menu = append(e.Draft.Menu, store.AppMenu{Key: "cal", Label: store.Text{Th: "c"}, Kind: "calendar", Ref: p.ID})
	})
	data, name, err := r.s.ExportWholeApp(r.ctx, boss, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	s2 := app.New(newStore(t), nil, []byte("x"))
	bring := func(more ...app.CalendarEntry) {
		t.Helper()
		b, err := importer.Parse(name, data, importer.Options{})
		if err != nil || b.App == nil || len(b.App.Calendars) != 1 || b.Summary()["calendars"] != 1 {
			t.Fatalf("%+v %v", b, err)
		}
		c := &b.App.Calendars[0]
		c.Groups = append(c.Groups, app.PlanGroup{Key: "g2", Name: "Later"})
		c.Activities = append(c.Activities, more...)
		if _, err := importer.Commit(r.ctx, s2, boss, b, name); err != nil {
			t.Fatal(err)
		}
	}
	planned := func() []*app.Activity {
		t.Helper()
		as, err := s2.Activities(ctx, boss, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		return as
	}
	bring()
	d, err := s2.AppDetail(r.ctx, designer, "alpha")
	if err != nil || d.Draft.Menu[len(d.Draft.Menu)-1].Ref != p.ID || slices.ContainsFunc(d.Checks, func(c store.AppCheck) bool { return c.Code == "menu-broken" }) {
		t.Fatalf("%+v %v", d, err)
	}
	as := planned()
	if len(as) != 2 || as[0].Title != "Meet" || as[0].Status != "done" || as[1].From != "2028-02-29" || as[1].To != "2028-03-10" || as[1].Group != "g1" || as[1].Process != "intake" {
		t.Fatalf("%+v", as)
	}

	// changed here: a name, one that is gone, one of their own, the calendar itself
	as[0].Title = "Met"
	if _, err := s2.SaveActivity(ctx, boss, p.ID, *as[0]); err != nil {
		t.Fatal(err)
	}
	if err := s2.DeleteActivity(ctx, boss, p.ID, as[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.SaveActivity(ctx, boss, p.ID, app.Activity{Title: "Own", From: "2027-02-01"}); err != nil {
		t.Fatal(err)
	}
	calendars := func() []*app.Plan {
		t.Helper()
		all, err := s2.Plans(ctx, boss, "")
		if err != nil {
			t.Fatal(err)
		}
		return all["calendars"].([]*app.Plan)
	}
	mine := *calendars()[0]
	mine.Name = "Our year"
	if _, err := s2.SavePlan(ctx, boss, mine); err != nil {
		t.Fatal(err)
	}
	late := app.CalendarEntry{ID: "late", Title: "Late", Group: "g2", From: "2027-06-01", Org: "nowhere"}
	bring(late)
	bring(late)
	as = planned()
	if len(as) != 3 || as[0].Title != "Met" || as[1].Title != "Own" || as[2].Title != "Late" || as[2].Group != "g2" || as[2].Org != "" || !id.Valid(as[2].ID) {
		t.Fatalf("after importing it again: %+v", as)
	}
	if ps := calendars(); len(ps) != 1 || ps[0].Name != "Our year" || len(ps[0].Groups) != 2 || ps[0].Came != nil {
		t.Fatalf("%+v", ps[0])
	}
}

// Taken to another app here it is a calendar of that app. Who may not change
// the app brings nothing, and a pack without calendars leaves them alone.
func TestCalendarsForAnotherApp(t *testing.T) {
	r := twoApps(t)
	alpha, beta := engine.WithApp(r.ctx, "alpha"), engine.WithApp(r.ctx, "beta")
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleAdmin, app.RoleDesigner}}
	p, err := r.s.SavePlan(alpha, boss, app.Plan{Name: "Year"})
	if err != nil {
		t.Fatal(err)
	}
	f := app.AppFile{Key: "beta", Content: *content("beta", r.v1, "b-staff", "BE"), Calendars: []app.CalendarFile{{ID: p.ID, Name: "Year", Activities: []app.CalendarEntry{
		{ID: "first", Title: "Send", From: "2027-01-05", Group: "gone", Process: "gone"}, {Title: "Send again", From: "2028-01-05", Copied: "first"}}}}}
	f.Content.Menu = append(f.Content.Menu, store.AppMenu{Key: "cal", Label: store.Text{Th: "c"}, Kind: "calendar", Ref: p.ID})
	bring := func(by app.Actor) (*store.App, error) {
		return r.s.ImportAppDraft(r.ctx, by, &f, map[string]string{"intake": r.v1})
	}
	of := func(ctx context.Context) []*app.Plan {
		t.Helper()
		all, err := r.s.Plans(ctx, boss, "")
		if err != nil {
			t.Fatal(err)
		}
		return all["calendars"].([]*app.Plan)
	}
	if _, err := bring(r.as("bob", "b-staff")); !errors.Is(err, app.ErrForbidden) || len(of(beta)) != 0 {
		t.Fatalf("bob brought %d: %v", len(of(beta)), err)
	}
	for range 2 {
		a, err := bring(boss)
		if err != nil {
			t.Fatal(err)
		}
		ps := of(beta)
		if len(ps) != 1 || ps[0].ID == p.ID || a.Draft.Menu[len(a.Draft.Menu)-1].Ref != ps[0].ID {
			t.Fatalf("%+v, menu %+v", ps, a.Draft.Menu)
		}
		as, err := r.s.Activities(beta, boss, ps[0].ID)
		if err != nil || len(as) != 2 || as[0].Group != "" || as[0].Process != "" || as[1].Copied != as[0].ID {
			t.Fatalf("%+v %v", as, err)
		}
	}
	if as, err := r.s.Activities(alpha, boss, p.ID); err != nil || len(as) != 0 {
		t.Fatalf("the calendar of alpha: %+v %v", as, err)
	}
	f.Calendars = nil
	if _, err := bring(boss); err != nil || len(of(beta)) != 1 {
		t.Fatalf("a pack without calendars: %d %v", len(of(beta)), err)
	}
	f.Calendars = []app.CalendarFile{{ID: "other", Name: "Other", Activities: []app.CalendarEntry{{Title: "Send", From: "5 May"}}}}
	if _, err := bring(boss); !errors.Is(err, app.ErrInvalid) || len(of(beta)) != 1 {
		t.Fatalf("a day that is none: %d %v", len(of(beta)), err)
	}
}
