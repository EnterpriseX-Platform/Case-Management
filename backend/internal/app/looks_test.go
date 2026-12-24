package app_test

import (
	"context"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestLooks(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	maker := app.Actor{ID: "mk", Roles: []string{app.RoleDesigner}}
	other := app.Actor{ID: "mk2", Roles: []string{app.RoleDesigner}}
	clerk := app.Actor{ID: "x"}
	n := func(i int) *int { return &i }

	// the system's own pages keep their design; the pages for everyone have one
	if x, err := s.SaveTheme(ctx, admin, &store.Theme{Accent: "#0f62fe", Design: &store.Design{Button: "pill"}}); err != nil || x.Design != nil {
		t.Fatal(x, err)
	}
	if _, err := s.SavePortalLook(ctx, maker, &store.Theme{}); err == nil {
		t.Fatal("only an administrator changes the pages for everyone")
	}
	if _, err := s.SavePortalLook(ctx, admin, &store.Theme{Org: "other", Design: &store.Design{Card: "shadow", CardRadius: n(12)}}); err != nil {
		t.Fatal(err)
	}
	if x := s.ThemeNow(ctx); x.Portal == nil || x.Portal.Org != "" || x.Portal.Design.Card != "shadow" || x.Accent != "#0f62fe" {
		t.Fatalf("%+v", x)
	}
	if _, err := s.SavePortalLook(ctx, admin, nil); err != nil || s.ThemeNow(ctx).Portal != nil {
		t.Fatal("back to the usual look", err)
	}

	for name, d := range map[string]store.Design{
		"word": {Button: "round"}, "colour": {Ground: "red"}, "chart": {Charts: []string{"#0f62fe", "url(x)"}}, "many": {Charts: make([]string, 6)},
		"font": {Heading: "Comic Sans"}, "size": {HeadingSize: 90}, "corner": {CardRadius: n(99)}, "sign": {Sign: "<svg>"}, "form": {Form: "wizard"},
		"state": {State: "star"}, "state colour": {States: []string{"", "blue"}}, "many states": {States: make([]string, 9)},
	} {
		if _, err := s.KeepLook(ctx, maker, name, store.Theme{Design: &d}); err == nil {
			t.Fatal("taken:", name)
		}
	}
	l, err := s.KeepLook(ctx, maker, " Budget ", store.Theme{Accent: "#1d4f91", Logo: "data:image/png;base64,AA", Footer: "f", Design: &store.Design{Button: "pill", Nav: "rail", Sign: "coins", Form: "aside", Title: "main", State: "dot", States: []string{"#34498c", "", "#15803d"}}})
	if err != nil || l.Name != "Budget" || l.Theme.Logo != "" || l.Theme.Footer != "" {
		t.Fatal(l, err)
	}
	if _, err := s.KeepLook(ctx, maker, "budget", store.Theme{}); err == nil {
		t.Fatal("two looks of one name")
	}
	if _, err := s.Looks(ctx, clerk); err == nil {
		t.Fatal("a clerk does not design")
	}
	if ls, err := s.Looks(ctx, other); err != nil || len(ls) != 1 || ls[0].Theme.Design.Nav != "rail" || ls[0].Theme.Design.Sign != "coins" || ls[0].Theme.Design.Form != "aside" {
		t.Fatal(ls, err)
	}
	if err := s.DropLook(ctx, other, l.ID); err == nil {
		t.Fatal("somebody else's look was removed")
	}
	if err := s.DropLook(ctx, admin, l.ID); err != nil {
		t.Fatal(err)
	}
	if ls, _ := s.Looks(ctx, maker); len(ls) != 0 {
		t.Fatal(ls)
	}
}

func TestLookOfAMicroApp(t *testing.T) {
	c := &store.AppContent{Name: store.Text{Th: "a"}, Theme: &store.Theme{Accent: "#1d4f91"},
		Parts: []store.AppPart{{Process: "a", Theme: &store.Theme{Accent: "#17694c", Logo: "x", Footer: "x"}}, {Process: "b"}},
		Menu:  []store.AppMenu{{Kind: "home", Icon: "house"}}}
	if err := app.CheckAppContent(c); err != nil || c.Parts[0].Theme.Logo != "" || c.Parts[0].Theme.Footer != "" {
		t.Fatal(err)
	}
	if got := app.PartLook(c, "a"); len(got) != 2 || got[1].Accent != "#17694c" {
		t.Fatal(got)
	}
	if got := app.PartLook(c, "b"); len(got) != 1 {
		t.Fatal(got)
	}
	c.Parts[0].Theme.Design = &store.Design{Table: "zebra"}
	if err := app.CheckAppContent(c); err == nil {
		t.Fatal("an unknown table was taken")
	}
	c.Parts[0].Theme, c.Menu[0].Icon = nil, "<svg>"
	if err := app.CheckAppContent(c); err == nil {
		t.Fatal("markup as an icon was taken")
	}
}
