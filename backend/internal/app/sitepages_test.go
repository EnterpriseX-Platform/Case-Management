package app_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The whole pages and sections the page designer offers (written down by
// frontend/test/sitepages.test.ts) are taken by the server as they are, stand
// on the site after a release with every block, and travel in the file of an app.
func TestSiteTemplates(t *testing.T) {
	raw, err := os.ReadFile("testdata/sitepages.json")
	must(t, err)
	var all struct {
		Templates []struct {
			Key, Use string
			Home     store.Screen
			Pages    []store.Screen
			Theme    store.Theme
		}
		Sections []store.Screen
	}
	must(t, json.Unmarshal(raw, &all))
	if len(all.Templates) < 12 || len(all.Sections) < 10 {
		t.Fatal("too few", len(all.Templates), len(all.Sections))
	}
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	siteApp(t, s, ctx, "none", nil)
	for _, sc := range all.Sections {
		if _, err := s.PutScreen(ctx, designer, sc); err != nil {
			t.Errorf("section %s: %v", sc.Key, err)
		}
	}
	rows := func(sc *store.Screen) int { r, _ := sc.Layout["rows"].([]any); return len(r) }
	for _, x := range all.Templates {
		for _, sc := range append([]store.Screen{x.Home}, x.Pages...) {
			if _, err := s.PutScreen(ctx, designer, sc); err != nil {
				t.Fatalf("%s for %s, page %s: %v", x.Key, x.Use, sc.Key, err)
			}
		}
		a, err := s.S.GetApp(ctx, "front")
		must(t, err)
		c, site := a.Draft, *a.Draft.Site
		if x.Use == "home" {
			c.Theme, c.Homes = &x.Theme, []store.AppHome{{Kind: "page", Ref: x.Home.Key}}
		} else {
			site.Home, site.Theme, site.Pages, site.Menu = x.Home.Key, &x.Theme, nil, nil
			for _, p := range x.Pages {
				site.Pages = append(site.Pages, store.SitePage{Key: p.Key, Title: store.Text{Th: p.Name}})
			}
			c.Site = &site
		}
		_, err = s.SaveApp(ctx, designer, "front", app.AppEdit{Rev: a.Rev, Draft: &c, Access: &a.Access})
		must(t, err)
		d, err := s.AppDetail(ctx, designer, "front")
		must(t, err)
		for _, k := range d.Checks {
			if k.Level == "error" || strings.HasPrefix(k.Code, "site-") {
				t.Errorf("%s for %s: %+v", x.Key, x.Use, k)
			}
		}
		r, err := s.RequestRelease(ctx, designer, "front", "")
		must(t, err)
		_, err = s.DecideRelease(ctx, approver, "front", r.No, true, "")
		must(t, err)
		if x.Use == "home" {
			continue
		}
		live, err := s.Site(ctx, "front")
		must(t, err)
		if live.Home == nil || rows(live.Home) != rows(&x.Home) || live.Theme.Accent != x.Theme.Accent || len(live.Pages) != len(x.Pages) {
			t.Errorf("%s: the site shows %+v", x.Key, live)
		}
		for _, p := range x.Pages {
			if sc, err := s.SitePage(ctx, "front", p.Key); err != nil || rows(sc) != rows(&p) {
				t.Errorf("%s, page %s: %v", x.Key, p.Key, err)
			}
		}
	}
	// the file of the app brings the pages of the site along
	data, name, err := s.ExportWholeApp(ctx, designer, "front")
	must(t, err)
	b, err := importer.Parse(name, data, importer.Options{})
	must(t, err)
	other := app.New(newStore(t), nil, []byte("x"))
	_, err = importer.Commit(ctx, other, designer, b, name)
	must(t, err)
	was, err := s.S.GetApp(ctx, "front")
	must(t, err)
	got, err := other.S.GetApp(ctx, "front")
	must(t, err)
	if got.Draft.Site == nil || !reflect.DeepEqual(got.Draft.Site, was.Draft.Site) {
		t.Fatalf("the site after an import: %+v", got.Draft.Site)
	}
	if _, err := other.S.GetScreen(ctx, got.Draft.Site.Home); err != nil {
		t.Fatal("the first page of the site stayed behind:", err)
	}
	for _, p := range got.Draft.Site.Pages {
		if _, err := other.S.GetScreen(ctx, p.Key); err != nil {
			t.Fatal("a page of the site stayed behind:", p.Key, err)
		}
	}
}

// How a form is laid out is chosen from a list; the server knows the list too.
func TestLayoutOfAForm(t *testing.T) {
	for l, ok := range map[any]bool{nil: true, "": true, "steps": true, "aside": true, "sections": true, "circle": false, 3.0: false} {
		if err := app.CheckFormSchema(&store.Form{Schema: map[string]any{"layout": l, "fields": []any{}}}); (err == nil) != ok {
			t.Errorf("%v: %v", l, err)
		}
	}
}
