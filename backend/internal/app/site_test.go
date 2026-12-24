package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// siteApp puts a site on the app of publicApp and publishes it.
func siteApp(t *testing.T, s *app.Service, ctx context.Context, accounts string, change func(c *store.AppContent)) {
	t.Helper()
	publicApp(t, s, ctx)
	_, err := s.PutScreen(ctx, designer, store.Screen{Key: "start", Name: "Start (inner name)", Kind: "portal", Layout: map[string]any{"rows": []any{
		map[string]any{"ground": "tint", "cols": []any{map[string]any{"widget": "heading", "text": "Welcome"},
			map[string]any{"widget": "worklist"}, map[string]any{"widget": "markdown", "text": "for the office", "roles": []any{"clerk"}},
			map[string]any{"widget": "markdown", "text": "long ago", "until": "2020-01-01"}}},
		map[string]any{"cols": []any{map[string]any{"widget": "kpi"}}},
		map[string]any{"cols": []any{map[string]any{"widget": "figures", "values": []any{987654321.0}, "items": []any{map[string]any{"ref": "ask", "count": "received"},
			map[string]any{"ref": "ask", "count": "finished"}, map[string]any{"ref": "ask", "count": "days"}, map[string]any{"ref": "elsewhere", "count": "received"}}}}}}}})
	must(t, err)
	_, err = s.PutScreen(ctx, designer, store.Screen{Key: "inner", Name: "Inner", Kind: "portal", Layout: map[string]any{"rows": []any{}}})
	must(t, err)
	a, err := s.S.GetApp(ctx, "front")
	must(t, err)
	c := a.Draft
	c.Theme = &store.Theme{Accent: "#0f62fe", Design: &store.Design{Nav: "top"}}
	c.Site = &store.AppSite{On: true, Title: store.Text{Th: "ศูนย์บริการ", En: "Service centre"}, Home: "start", Accounts: accounts, Staff: true,
		Pages: []store.SitePage{{Key: "start", Title: store.Text{Th: "เริ่มต้น"}}}, Theme: &store.Theme{Accent: "#198038"},
		Menu: []store.SiteMenu{{Kind: "home"}, {Kind: "service", To: "ask"}, {Kind: "data"}, {Kind: "link", To: "https://example.test", Label: store.Text{Th: "ลิงก์"}}}}
	if change != nil {
		change(&c)
	}
	_, err = s.SaveApp(ctx, designer, "front", app.AppEdit{Rev: a.Rev, Draft: &c, Access: &a.Access})
	must(t, err)
	x, err := s.RequestRelease(ctx, designer, "front", "")
	must(t, err)
	_, err = s.DecideRelease(ctx, approver, "front", x.No, true, "")
	must(t, err)
}

func TestSiteOfAnApp(t *testing.T) {
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Date(2026, 5, 1, 3, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	s.E.Now = s.Now
	siteApp(t, s, ctx, "none", nil)

	x, err := s.Site(ctx, "front")
	must(t, err)
	if x.Title.En != "Service centre" || x.Theme.Accent != "#198038" || x.Theme.Design == nil || x.Theme.Design.Nav != "top" || len(x.Services) != 1 || !x.Notice || x.Data || x.Accounts != "none" {
		t.Fatalf("%+v", x)
	}
	if len(x.Menu) != 3 { // no open data: no entry for it
		t.Fatalf("%+v", x.Menu)
	}
	b, _ := json.Marshal(x)
	for _, no := range []string{"worklist", "for the office", "long ago", "kpi", "inner name", "987654321"} {
		if strings.Contains(string(b), no) {
			t.Fatal("goes out:", no, string(b))
		}
	}
	if !strings.Contains(string(b), "Welcome") || !strings.Contains(string(b), `"values":[0,0,null,null]`) {
		t.Fatal(string(b))
	}
	if _, err := s.SitePage(ctx, "front", "start"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SitePage(ctx, "front", "inner"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("a page that is not on the site", err)
	}
	// what is only in the draft does not show, except to who builds the app
	a, err := s.S.GetApp(ctx, "front")
	must(t, err)
	d := a.Draft
	site := *d.Site
	site.On, site.Title = false, store.Text{Th: "ชื่อใหม่"}
	d.Site = &site
	a, err = s.SaveApp(ctx, designer, "front", app.AppEdit{Rev: a.Rev, Draft: &d, Access: &a.Access})
	must(t, err)
	if x, err := s.Site(ctx, "front"); err != nil || x.Title.Th != "ศูนย์บริการ" {
		t.Fatal(x, err)
	}
	if x, err := s.DraftSite(ctx, designer, "front"); err != nil || x.Title.Th != "ชื่อใหม่" {
		t.Fatal(x, err)
	}
	if _, err := s.DraftSite(ctx, clerk, "front"); err == nil {
		t.Fatal("a clerk sees the draft")
	}
	// what cannot be
	for _, bad := range []func(x *store.AppSite){
		func(x *store.AppSite) { x.Accounts = "all" },
		func(x *store.AppSite) { x.Links = []store.SiteLink{{URL: "javascript:alert(1)"}} },
		func(x *store.AppSite) { x.Menu = []store.SiteMenu{{Kind: "admin"}} },
		func(x *store.AppSite) { x.Contact = &store.SiteContact{Email: "no"} },
		func(x *store.AppSite) { x.Theme = &store.Theme{Accent: "red"} },
	} {
		y := site
		bad(&y)
		e := d
		e.Site = &y
		if _, err := s.SaveApp(ctx, designer, "front", app.AppEdit{Rev: a.Rev, Draft: &e, Access: &a.Access}); err == nil {
			t.Fatalf("saved: %+v", y)
		}
	}
	// what is not finished stops the release
	site.On, site.Title, site.Home, site.Menu = true, store.Text{}, "gone", []store.SiteMenu{{Kind: "page", To: "gone"}}
	d.Site = &site
	a, err = s.SaveApp(ctx, designer, "front", app.AppEdit{Rev: a.Rev, Draft: &d, Access: &a.Access})
	must(t, err)
	if _, err := s.RequestRelease(ctx, designer, "front", ""); err == nil {
		t.Fatal("a site that is not finished goes out")
	}
}

// The figures of a page count cases, and say how long they took once there
// are enough of them.
func TestSiteFigures(t *testing.T) {
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Now().UTC().Truncate(time.Hour)
	put := func(id, status string, days int, more func(c *store.Case)) {
		c := &store.Case{ID: id, Number: id, ProcessKey: "ask", App: "front", Status: "running", CreatedAt: now.AddDate(0, 0, -days), UpdatedAt: now, VersionID: "v", Instance: &engine.Instance{}}
		c.Status = status
		if more != nil {
			more(c)
		}
		must(t, s.S.PutCase(ctx, c))
	}
	for i, id := range []string{"a", "b", "c", "d"} {
		put(id, "completed", i+1, nil)
	}
	put("e", "running", 9, nil)
	put("f", "completed", 9, func(c *store.Case) { c.Test = true })
	put("g", "completed", 9, func(c *store.Case) { c.App = "" })
	n, err := s.S.CountService(ctx, "front", "ask", now.AddDate(0, 0, -1))
	must(t, err)
	if n.Received != 5 || n.Finished != 4 || len(n.Took) != 4 {
		t.Fatalf("%+v", n)
	}
	if n, _ := s.S.CountService(ctx, "front", "ask", now.AddDate(0, 0, 1)); n.Finished != 4 || len(n.Took) != 0 {
		t.Fatalf("%+v", n)
	}
}

// A page an app shows is told apart in the list: it is no first page of the staff.
func TestPagesOfAnAppAreMarked(t *testing.T) {
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	siteApp(t, s, ctx, "none", nil)
	must(t, s.S.PutScreen(ctx, &store.Screen{ID: "own", Key: "own-portal", Name: "Portal", Kind: "portal", Layout: map[string]any{"rows": []any{}}}))
	got, err := s.ScreenList(ctx, app.Actor{ID: "boss", Roles: []string{app.RoleDesigner}})
	must(t, err)
	n := 0
	for _, x := range got {
		if x.Key == "own-portal" && x.InApp {
			t.Fatal("a page of nobody's app is marked")
		}
		if x.InApp {
			n++
		}
	}
	if n == 0 {
		t.Fatalf("no page of the site is marked: %+v", got)
	}
}
