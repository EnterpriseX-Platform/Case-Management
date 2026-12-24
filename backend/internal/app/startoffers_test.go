package app_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestOffersOfAStart(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "c2": {"clerk"}, "other": {"clerk"}})
	for id, org := range map[string]string{"c1": "ag", "c2": "ag", "other": "far"} {
		u, _ := k.s.S.GetUser(k.ctx, id)
		u.Organization = org
		k.ok(k.s.S.PutUser(k.ctx, u))
	}
	_, err := k.s.SaveList(k.ctx, sysAdmin, "kinds", "", app.List{Name: "Kinds"})
	k.ok(err)
	mustEntries(t, k.s, k.ctx, sysAdmin, "kinds", entry("k1", "One", ""))
	k.form("grant", `[{"key":"title","label":"Title","type":"text"},{"key":"kind","label":"Kind","type":"radio","options":[{"value":"n","label":"New"},{"value":"o","label":"Old"}]}]`)
	l := &app.Lifecycle{Stages: []store.LCStage{{Key: "in", Name: "Request", Kind: "primary", Steps: []store.LCStep{{Key: "ask", Name: "Ask", Kind: "task", Role: "clerk", Form: "grant"}, {Key: "look", Name: "Look", Kind: "task", Role: "board"}}}}}
	_, err = k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "grant", Name: "Grant"})
	k.ok(err)
	xml, m, binds, err := app.GenerateBPMN("grant", "Grant", l)
	k.ok(err)
	v, _, err := k.s.CreateDraft(k.ctx, designer, "grant", xml, "", 0)
	k.ok(err)
	m.Data = []store.DataField{{Key: "title", Label: "Title", Type: "text"}, {Key: "kind", Label: "Kind", Type: "enum", Options: []store.Option{{Value: "n", Label: "New"}, {Value: "o", Label: "Old"}}},
		{Key: "amount", Label: "Amount", Type: "money"}, {Key: "lk", Label: "From a list", Type: "enum", From: &store.ChoiceFrom{List: "kinds"}}, {Key: "risk", Label: "Risk", Type: "text", HiddenFor: []string{"clerk"}}}
	_, err = k.s.PutModel(k.ctx, designer, v.ID, m)
	k.ok(err)
	k.ok(k.s.PutBindings(k.ctx, designer, v.ID, binds))
	say := func(s string) store.Text { return store.Text{En: s} }
	for _, bad := range [][]store.Offer{
		{{Key: "New One", Label: say("New")}}, {{Key: "n"}}, {{Key: "n", Label: say("a")}, {Key: "n", Label: say("b")}},
		{{Key: "n", Label: say("a"), Vars: map[string]any{"colour": "x"}}}, {{Key: "n", Label: say("a"), Vars: map[string]any{"kind": "x"}}},
		{{Key: "n", Label: say("a"), Vars: map[string]any{"amount": "a lot"}}}, {{Key: "n", Label: say("a"), Vars: map[string]any{"title": ""}}}, {{Key: "n", Label: say("a"), Vars: map[string]any{"lk": "zzz"}}},
	} {
		if _, err := k.s.SaveOffers(k.ctx, designer, v.ID, bad); !errors.Is(err, app.ErrInvalid) {
			t.Fatal(bad, err)
		}
	}
	if _, err := k.s.SaveOffers(k.ctx, clerk, v.ID, nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	_, err = k.s.SaveOffers(k.ctx, designer, v.ID, []store.Offer{
		{Key: "new", Label: say("New project"), Tag: say("1st"), Vars: map[string]any{"kind": "n", "lk": "k1", "risk": "high"}},
		{Key: "old", Label: say("Running project"), Vars: map[string]any{"kind": "o"}, Round: "Autumn"},
		{Key: "boss", Label: say("For the board"), Vars: map[string]any{"kind": "o"}, Roles: []string{"board"}}})
	k.ok(err)
	publish(t, k.s, k.ctx, v.ID)

	who := func(id string) app.Actor { return app.Actor{ID: id, Roles: []string{"clerk"}} }
	cards := func(id string) []app.OfferCard {
		t.Helper()
		x, err := k.s.PickAsks(k.ctx, who(id), "grant")
		k.ok(err)
		return x.Offers
	}
	if x := cards("c1"); len(x) != 2 || x[0].Vars["risk"] != nil || x[0].Vars["kind"] != "n" || x[0].Sent != 0 || x[0].Shut || !x[1].Shut {
		t.Fatalf("%+v", x)
	}
	open := func(id, offer string, vars map[string]any) (*store.Case, error) {
		return k.s.StartCase(k.ctx, who(id), app.StartInput{ProcessKey: "grant", Offer: offer, Vars: vars})
	}
	c, err := open("c1", "new", map[string]any{"kind": "o"}) // what the page sends beside it does not count
	k.ok(err)
	if v := k.get(c.ID).Instance.Vars; v["kind"] != "n" || v["risk"] != "high" {
		t.Fatal(k.get(c.ID).Instance.Vars)
	}
	if x := cards("c1"); x[0].Sent != 0 {
		t.Fatal("a request that was only begun counts as sent")
	}
	k.must(who("c1"), c.ID, "ask", map[string]any{"title": "A", "kind": "n"})
	if x := cards("c2"); x[0].Sent != 1 || x[1].Sent != 0 {
		t.Fatalf("a colleague counts %+v", x)
	}
	if x := cards("other"); x[0].Sent != 0 {
		t.Fatalf("another organisation counts %+v", x)
	}
	if _, err := open("c1", "gone", nil); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := open("c1", "boss", nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := open("c1", "old", nil); !errors.Is(err, app.ErrConflict) {
		t.Fatal("its round is not open", err)
	}
	now := k.s.Now()
	_, err = k.s.SaveRounds(k.ctx, sysAdmin, "grant", app.RoundPlan{On: true, Rounds: []app.Round{{Name: "Spring", From: now.Add(-time.Hour), To: now.Add(time.Hour)}, {Name: "Autumn", From: now.Add(-time.Hour), To: now.Add(2 * time.Hour)}}})
	k.ok(err)
	if x := cards("c1"); x[1].Shut || x[1].Round == "" {
		t.Fatalf("%+v", x)
	}
	c, err = open("c1", "old", nil)
	k.ok(err)
	if c.Round != cards("c1")[1].Round {
		t.Fatal(c.Round)
	}
	// without the name of an offer the values say which it is, limits and all
	if _, err = open("c1", "", nil); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	if c, err = open("c1", "", map[string]any{"kind": "o"}); err != nil || c.Round != cards("c1")[1].Round {
		t.Fatal(c, err)
	}
	if x, err := k.s.PickAsks(k.ctx, who("c1"), "grant"); err != nil || !x.Offered {
		t.Fatal(x, err)
	}
	// a code that left its list is told before the version goes on
	_, err = k.s.SaveEntries(k.ctx, sysAdmin, "kinds", []app.EntryChange{{Was: entry("k1", "One", "").Now}})
	k.ok(err)
	ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
	k.ok(err)
	if !slices.ContainsFunc(ps, func(p app.Problem) bool { return p.Code == "offer" }) {
		t.Fatalf("%+v", ps)
	}
}
