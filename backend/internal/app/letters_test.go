package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func letterModel() *store.CaseModel {
	return &store.CaseModel{
		Stages: []store.Stage{{Key: "ask", Name: "Asked", Kind: "primary", Steps: []string{"a"}}, {Key: "ok", Name: "Decided", Kind: "primary", Steps: []string{"b"}}},
		Data: []store.DataField{{Key: "who", Label: "Name", Type: "text"}, {Key: "sum", Label: "Amount", Type: "money"}, {Key: "on", Label: "Day", Type: "date"},
			{Key: "kind", Label: "Kind", Type: "enum", Options: []store.Option{{Value: "a", Label: "Type A"}}}, {Key: "salary", Label: "Salary", Type: "money"},
			{Key: "items", Label: "Items", Type: "list", Columns: []store.DataField{{Key: "n", Label: "Item", Type: "text"}, {Key: "m", Label: "Cost", Type: "money", Total: true}}}},
		Letters: []store.Letter{
			{Key: "approve", Name: "Approval", Stages: []string{"ok"}, Shows: []string{"sum"}, Body: "# {{letter.no}}\n\n{{ who }} gets {{sum}} on {{on}} ({{kind}})\n\n{{items}}"},
			{Key: "pay", Name: "Pay slip", Body: "{{salary}}"}},
	}
}

func TestLetters(t *testing.T) {
	k := newKit(t, map[string][]string{"cl": {"clerk"}, "other": {"clerk"}, "out": {"guest"}})
	cl, other, chief := app.Actor{ID: "cl", Roles: []string{"clerk"}}, app.Actor{ID: "other", Roles: []string{"clerk"}}, app.SystemActor("chief", app.RoleAdmin)
	xml := flow(`<userTask id="a" name="A" cm:role="clerk"/>`, `<userTask id="b" name="B" cm:role="clerk"/>`)

	for want, change := range map[string]func(*store.CaseModel){
		"no field":      func(m *store.CaseModel) { m.Letters[0].Body = "{{nothing}}" },
		"unknown stage": func(m *store.CaseModel) { m.Letters[0].Stages = []string{"x"} },
		"duplicated":    func(m *store.CaseModel) { m.Letters[1].Key = "approve" },
		"needs a name":  func(m *store.CaseModel) { m.Letters[1].Name = " " },
	} {
		m := letterModel()
		change(m)
		v := k.draft("bad", xml, nil)
		if _, err := k.s.PutModel(k.ctx, designer, v.ID, m); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", want, err)
		}
	}

	v := k.draft("let", xml, letterModel())
	_, err := k.s.SetFieldAccess(k.ctx, chief, v.ID, map[string]app.FieldAccess{"salary": {HiddenFor: []string{"clerk"}}})
	k.ok(err)
	publish(t, k.s, k.ctx, v.ID)
	_, err = k.s.SaveAccessPolicy(k.ctx, chief, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:let", Level: "work", AllActions: true}}})
	k.ok(err)
	c := k.start(cl, "let", map[string]any{"who": "Somsri **[x](https://bad.example)**", "sum": 1234567.5, "on": "2026-05-04", "kind": "a", "salary": 10.0})
	if _, err := k.s.IssueLetter(k.ctx, cl, c.ID, "approve"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("issued before its stage: %v", err)
	}
	if _, err := k.s.IssueLetter(k.ctx, cl, c.ID, "pay"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a letter gives a hidden field away: %v", err)
	}
	pay, err := k.s.IssueLetter(k.ctx, chief, c.ID, "pay")
	k.ok(err)
	if _, err := k.s.Letter(k.ctx, cl, c.ID, pay.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("an issued letter gives a hidden field away: %v", err)
	}
	k.ok(k.do(cl, c.ID, "a", nil))
	if _, err := k.s.IssueLetter(k.ctx, cl, c.ID, "approve"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("who asked wrote their own letter: %v", err)
	}
	if ls, err := k.s.Letters(k.ctx, cl, c.ID); err != nil || len(ls.Offer) != 0 {
		t.Fatalf("who asked is offered their own letter: %+v %v", ls, err)
	}
	if _, err := k.s.IssueLetter(k.ctx, other, c.ID, "approve"); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "Items") {
		t.Fatalf("issued with a gap: %v", err)
	}
	ls, err := k.s.Letters(k.ctx, other, c.ID)
	k.ok(err)
	if len(ls.Issued) != 1 || ls.Issued[0].Values != nil || ls.Issued[0].Body != "" || len(ls.Offer) != 2 || !slices.Equal(ls.Offer[0].Missing, []string{"Items"}) {
		t.Fatalf("%+v", ls)
	}
	k.ok(k.do(other, c.ID, "b", map[string]any{"items": []any{map[string]any{"n": "Pens", "m": 100.0}, map[string]any{"n": "Ink", "m": 50.0}}}))
	x, err := k.s.IssueLetter(k.ctx, other, c.ID, "approve")
	if err != nil {
		t.Fatal(err)
	}
	tb := x.Tables["items"]
	if x.Values["sum"] != "1,234,567.50" || x.Values["on"] != "4 พฤษภาคม 2569" || x.Values["kind"] != "Type A" || x.Values["letter.no"] != c.Number+"/2" ||
		len(tb.Rows) != 3 || tb.Rows[2][0] != "รวม" || tb.Rows[2][1] != "150" {
		t.Fatalf("%+v %+v", x.Values, tb)
	}
	// the text stays as written: what somebody typed never becomes a link or a heading
	if x.Body != letterModel().Letters[0].Body || !strings.Contains(x.Values["who"], "**[x]") {
		t.Fatal("a value was put into the text")
	}
	if _, err := k.s.Letters(k.ctx, app.Actor{ID: "out", Roles: []string{"guest"}}, c.ID); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("somebody without a part in the case reads its letters: %v", err)
	}

	// anybody with the code learns that it is real, and the values it names
	ch, err := k.s.CheckLetter(k.ctx, strings.ToLower(x.Code))
	if err != nil || ch.No != x.No || ch.Ended != nil || len(ch.Shows) != 1 || ch.Shows[0].Value != "1,234,567.50" {
		t.Fatalf("%+v %v", ch, err)
	}
	if _, err := k.s.CheckLetter(k.ctx, "AAAA"); !errors.Is(err, app.ErrCode) {
		t.Fatalf("a made-up code: %v", err)
	}
	if err := k.s.EndLetter(k.ctx, cl, c.ID, x.ID, "wrong"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a colleague withdraws it: %v", err)
	}
	if err := k.s.EndLetter(k.ctx, other, c.ID, x.ID, " "); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("withdrawn without a reason: %v", err)
	}
	// a second one that counts: only on purpose, and with a reason that is kept
	var again *app.LetterAgain
	if _, err := k.s.IssueLetter(k.ctx, other, c.ID, "approve"); !errors.As(err, &again) || again.No != x.No || !errors.Is(err, app.ErrConflict) {
		t.Fatalf("issued twice: %v", err)
	}
	if _, err := k.s.IssueLetter(k.ctx, other, c.ID, "approve", app.Reissue{Again: true}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("once more without a reason: %v", err)
	}
	if y, err := k.s.IssueLetter(k.ctx, other, c.ID, "approve", app.Reissue{Again: true, Reason: "the first was lost"}); err != nil || y.Reason != "the first was lost" || y.No == x.No {
		t.Fatalf("once more: %+v %v", y, err)
	}
	k.ok(k.s.EndLetter(k.ctx, other, c.ID, x.ID, "wrong amount"))
	if ch, err = k.s.CheckLetter(k.ctx, x.Code); err != nil || ch.Ended == nil {
		t.Fatalf("the check does not tell that it was withdrawn: %+v %v", ch, err)
	}
}
