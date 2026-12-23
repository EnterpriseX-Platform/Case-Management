package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// The answer the builder chose names the case, in every open piece of work too.
func TestTheTitleComesFromAnAnswer(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"officer"}})
	k.form("ask", `[{"key":"project","label":"Project","type":"text"},{"key":"secret","label":"Secret","type":"text","mask":true},{"key":"n","label":"N","type":"number"},
	 {"key":"kind","label":"Kind","type":"select","options":[{"value":"r","label":"Road"}]}]`)
	v := k.draft("ask", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="ask"/>`, `<userTask id="o" cm:role="officer" cm:form="ask"/>`), nil)
	for _, bad := range []string{"secret", "n", "nowhere"} {
		if _, err := k.s.SaveTitleFrom(k.ctx, designer, v.ID, bad); !errors.Is(err, app.ErrInvalid) {
			t.Fatal(bad, err)
		}
	}
	if _, err := k.s.SaveTitleFrom(k.ctx, annClerk, v.ID, "project"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	_, err := k.s.SaveTitleFrom(k.ctx, designer, v.ID, "project")
	k.ok(err)
	publish(t, k.s, k.ctx, v.ID)
	if a, err := k.s.PickAsks(k.ctx, annClerk, "ask"); err != nil || !a.Titled {
		t.Fatal("the page still asks for a title", err)
	}
	if _, err := k.s.SaveTitleFrom(k.ctx, designer, v.ID, "kind"); !errors.Is(err, app.ErrConflict) {
		t.Fatal("a published version was changed", err)
	}
	c := k.start(annClerk, "ask", nil)
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"project": "  A road\n to school ", "kind": "r"}))
	got, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	if w := k.work(c.ID, "o")[0]; got.Title != "A road to school" || w.CaseTitle != got.Title {
		t.Fatalf("%q %q", got.Title, w.CaseTitle)
	}
	k.ok(k.do(app.Actor{ID: "bob", Roles: []string{"officer"}}, c.ID, "o", map[string]any{"project": "A bridge"}))
	if got, _ = k.s.S.GetCase(k.ctx, c.ID); got.Title != "A bridge" {
		t.Fatal("a corrected answer leaves the old title", got.Title)
	}
}

// A case that rests says until when.
func TestWhatACaseWaitsFor(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	k.s.Now = func() time.Time { return now }
	k.s.E.Now = k.s.Now
	k.publish("ask", flow(`<userTask id="t" cm:assignee="${initiator}"/>`, `<intermediateCatchEvent id="rest" name="Three months"><timerEventDefinition><timeDuration>P91D</timeDuration></timerEventDefinition></intermediateCatchEvent>`), nil)
	c := k.start(annClerk, "ask", nil)
	if ws := k.s.CaseWaits(k.ctx, c); len(ws) != 0 {
		t.Fatal("a person's step is not a wait", js(ws))
	}
	k.ok(k.do(annClerk, c.ID, "t", nil))
	got, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	ws := k.s.CaseWaits(k.ctx, got)
	if len(ws) != 1 || ws[0].Name != "Three months" || ws[0].Kind != "time" || ws[0].Until == nil || !ws[0].Until.Equal(now.AddDate(0, 0, 91)) {
		t.Fatal(js(ws))
	}
}
