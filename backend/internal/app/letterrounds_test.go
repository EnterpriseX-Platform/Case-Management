package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A letter that prints the rounds of a step loses the column of a consent
// that is taken back, only that one, and gets it back when it is renewed.
func TestConsentReachesTheRoundsInALetter(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "off": {"officer"}})
	use := func(key, then string) {
		t.Helper()
		_, err := k.s.SavePurpose(k.ctx, sysAdmin, app.Purpose{Key: key, Name: store.Text{En: key}, Text: store.Text{Th: key, En: key}, Basis: "consent", OnWithdraw: then})
		k.ok(err)
	}
	use("news", "hide")
	use("post", "hide")
	k.form("ask", `[{"key":"agree","label":"News","type":"consent","purpose":"news"},{"key":"agree2","label":"Post","type":"consent","purpose":"post"}]`)
	k.form("rep", `[{"key":"phone","label":"Phone","type":"text"},{"key":"home","label":"Address","type":"text"},{"key":"spent","label":"Spent","type":"money","unit":"baht"}]`)
	cols := []store.DataField{{Key: "phone", Label: "Phone", Type: "text"}, {Key: "home", Label: "Address", Type: "text"}, {Key: "spent", Label: "Spent", Type: "money", Unit: "baht", Total: true}}
	k.publish("p", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="ask"/>`,
		`<userTask id="r" name="Report" cm:assignee="${initiator}" cm:form="rep" cm:repeat="{&quot;every&quot;:1,&quot;unit&quot;:&quot;day&quot;,&quot;times&quot;:1}"><multiInstanceLoopCharacteristics cm:collection="r_rounds" cm:elementVariable="item"/></userTask>`,
		`<userTask id="z" cm:role="officer"/>`), &store.CaseModel{
		Data: []store.DataField{{Key: "phone", Label: "Phone", Type: "text", Personal: "personal", Purpose: "news"}, {Key: "home", Label: "Address", Type: "text", Personal: "personal", Purpose: "post"},
			{Key: "r_rounds", Label: "Reports", Type: "list", Columns: cols}},
		Letters: []store.Letter{{Key: "sum", Name: "Summary", Public: true, Shows: []string{"r_rounds"}, Body: "# Reports\n\n{{r_rounds}}\n\nIn short: {{r_rounds}}"},
			{Key: "short", Name: "Short", Shows: []string{"r_rounds"}, Body: "{{case.number}}"}}})
	c := k.start(fundAnn, "p", nil)
	k.ok(k.do(fundAnn, c.ID, "t", map[string]any{"agree": true, "agree2": true}))
	k.ok(k.do(fundAnn, c.ID, "r", map[string]any{"phone": "081-555", "home": "1 Long Road", "spent": 1500.25}))
	full, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "sum")
	k.ok(err)
	short, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "short")
	k.ok(err)
	if full.Values["r_rounds"] != "081-555 · 1 Long Road · 1,500.25 baht" || full.Shows[0].Value != full.Values["r_rounds"] {
		t.Fatal(js(full))
	}

	// what is opened, printed and kept as PDF is this one letter, and the
	// check of its code tells what stands in it
	read := func(id string) string {
		t.Helper()
		x, err := k.s.Letter(k.ctx, sysAdmin, c.ID, id)
		k.ok(err)
		ch, err := k.s.CheckLetter(k.ctx, x.Code)
		k.ok(err)
		return js([]any{x.Body, x.Values, x.Tables, x.Shows, ch.Shows})
	}
	trail := func() string {
		t.Helper()
		r, err := k.s.CheckAudit(k.ctx, sysAdmin)
		if err != nil || len(r.Problems) > 0 {
			t.Fatalf("the audit trail does not hold: %s %v", js(r), err)
		}
		as, err := k.s.S.ListAudit(k.ctx, c.ID, 0)
		k.ok(err)
		for _, a := range as { // the newest first; every look at a letter is one as well
			if strings.HasPrefix(a.Action, "consent.") {
				return js(a.Data) + a.Action
			}
		}
		return ""
	}
	set := func(purpose string, given bool) {
		t.Helper()
		_, err := k.s.SetConsent(k.ctx, fundAnn, "", purpose, given)
		k.ok(err)
	}
	was, wasShort := read(full.ID), read(short.ID)

	set("news", false)
	x, err := k.s.Letter(k.ctx, sysAdmin, c.ID, full.ID)
	k.ok(err)
	tb := x.Tables["r_rounds"]
	if len(tb.Rows) != 2 || !slices.Equal(tb.Rows[0], []string{"", "1 Long Road", "1,500.25"}) || tb.Rows[1][2] != "1,500.25" || !strings.HasPrefix(tb.Head[0], "Phone (ไม่แสดง") || tb.Head[1] != "Address" {
		t.Fatalf("the column: %s", js(tb))
	}
	for _, l := range []string{read(full.ID), read(short.ID)} {
		if strings.Contains(l, "081-555") || !strings.Contains(l, "1 Long Road") || !strings.Contains(l, "ถอนความยินยอม") {
			t.Fatalf("after the consent was taken back: %s", l)
		}
	}
	if left := leftIn(t, k.s, "081-555"); len(left) > 0 {
		t.Fatal("the number still stands in ", left)
	}
	if a := trail(); !strings.Contains(a, "consent.applied") || !strings.Contains(a, full.No) || !strings.Contains(a, short.No) {
		t.Fatalf("the trail does not say which letters changed: %s", a)
	}

	// a second one is taken back, the first renewed: each has its own column
	set("post", false)
	set("news", true)
	if l := read(full.ID); !strings.Contains(l, "081-555") || strings.Contains(l, "1 Long Road") {
		t.Fatalf("one consent gave back what rests on the other: %s", l)
	}
	if a := trail(); !strings.Contains(a, "consent.restored") || !strings.Contains(a, full.No) {
		t.Fatal(a)
	}
	set("post", true)
	if read(full.ID) != was || read(short.ID) != wasShort {
		t.Fatalf("not as it was issued:\n%s\n%s", was, read(full.ID))
	}

	// a letter from before the questions stood with its table
	old := *full
	old.Tables = map[string]app.LetterTable{"r_rounds": {Head: full.Tables["r_rounds"].Head, Num: full.Tables["r_rounds"].Num, Rows: full.Tables["r_rounds"].Rows}}
	k.ok(k.s.S.PutDoc(k.ctx, "letter", c.ID+"/"+full.ID, old))
	odd := *short // nobody can tell the columns of this one: all of it goes
	odd.Tables = map[string]app.LetterTable{"r_rounds": {Head: []string{"?"}, Num: []bool{false}, Rows: [][]string{{"081-555"}}}}
	k.ok(k.s.S.PutDoc(k.ctx, "letter", c.ID+"/"+short.ID, odd))
	set("news", false)
	if l, s := read(full.ID), read(short.ID); strings.Contains(l+s, "081-555") || !strings.Contains(l, "1 Long Road") || strings.Contains(s, "1 Long Road") {
		t.Fatalf("letters from before: %s %s", l, s)
	}
	set("news", true)
	if l := read(full.ID); l != was {
		t.Fatalf("a letter from before does not get its column back: %s", l)
	}

	// erase: it does not come back
	use("news", "erase")
	set("news", false)
	set("news", true)
	if l := read(full.ID); strings.Contains(l, "081-555") || !strings.Contains(l, "1 Long Road") {
		t.Fatal(l)
	}
	trail()
}
