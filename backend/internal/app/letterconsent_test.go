package app_test

import (
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// roundsKit is a case with a report of one round in a letter: the phone and
// the address rest on consents of their own, the table on what rows says.
func roundsKit(t *testing.T, rows string) (*kit, func(string, bool), *store.Case) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "off": {"officer"}})
	for _, p := range []string{"news", "post", "all"} {
		_, err := k.s.SavePurpose(k.ctx, sysAdmin, app.Purpose{Key: p, Name: store.Text{En: p}, Text: store.Text{Th: p, En: p}, Basis: "consent", OnWithdraw: "hide"})
		k.ok(err)
	}
	ask := `[{"key":"agree","label":"News","type":"consent","purpose":"news"},{"key":"agree2","label":"Post","type":"consent","purpose":"post"},{"key":"agree3","label":"All","type":"consent","purpose":"all"}]`
	k.form("ask", ask)
	k.form("rep", `[{"key":"phone","label":"Phone","type":"text"},{"key":"home","label":"Address","type":"text"},{"key":"spent","label":"Spent","type":"money"}]`)
	list := store.DataField{Key: "r_rounds", Label: "Reports", Type: "list", Columns: []store.DataField{{Key: "phone", Label: "Phone", Type: "text"}, {Key: "home", Label: "Address", Type: "text"}, {Key: "spent", Label: "Spent", Type: "money", Total: true}}}
	if rows != "" {
		list.Personal, list.Purpose = "personal", rows
	}
	k.publish("p", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="ask"/>`,
		`<userTask id="r" name="Report" cm:assignee="${initiator}" cm:form="rep" cm:repeat="{&quot;every&quot;:1,&quot;unit&quot;:&quot;day&quot;,&quot;times&quot;:1}"><multiInstanceLoopCharacteristics cm:collection="r_rounds" cm:elementVariable="item"/></userTask>`,
		`<userTask id="t2" cm:assignee="${initiator}" cm:form="ask"/>`, `<userTask id="z" cm:role="officer"/>`), &store.CaseModel{
		Data:    []store.DataField{{Key: "phone", Label: "Phone", Type: "text", Personal: "personal", Purpose: "news"}, {Key: "home", Label: "Address", Type: "text", Personal: "personal", Purpose: "post"}, list},
		Letters: []store.Letter{{Key: "sum", Name: "Summary", Public: true, Shows: []string{"r_rounds"}, Body: "{{r_rounds}}\n\nIn short: {{r_rounds}}"}}})
	c := k.start(fundAnn, "p", nil)
	k.ok(k.do(fundAnn, c.ID, "t", map[string]any{"agree": true, "agree2": true, "agree3": true}))
	k.ok(k.do(fundAnn, c.ID, "r", map[string]any{"phone": "081-555", "home": "1 Long Road", "spent": 1500.5}))
	return k, func(purpose string, given bool) {
		t.Helper()
		_, err := k.s.SetConsent(k.ctx, fundAnn, "", purpose, given)
		k.ok(err)
	}, c
}

// said is everything the letters say: opened, over their codes, and to who
// sent the case in.
func (k *kit) said(caseID string) string {
	k.t.Helper()
	ls, err := k.s.Letters(k.ctx, sysAdmin, caseID)
	k.ok(err)
	out := []any{}
	for i := len(ls.Issued) - 1; i >= 0; i-- {
		x, err := k.s.Letter(k.ctx, sysAdmin, caseID, ls.Issued[i].ID)
		k.ok(err)
		ch, err := k.s.CheckLetter(k.ctx, x.Code)
		k.ok(err)
		out = append(out, x.Values, x.Tables, x.Shows, ch.Shows)
	}
	web, err := k.s.WebLetters(k.ctx, caseID)
	k.ok(err)
	for _, x := range web {
		out = append(out, x.Values, x.Tables, x.Shows)
	}
	return js(out)
}

func has(t *testing.T, what, in string, texts map[string]bool) {
	t.Helper()
	for x, want := range texts {
		if strings.Contains(in, x) != want {
			t.Errorf("%s: %q there: %v, want %v\n%s", what, x, !want, want, in)
		}
	}
}

// One consent stands behind the whole table, another behind a column of it.
func TestTwoConsentsOverOneTable(t *testing.T) {
	k, set, c := roundsKit(t, "all")
	_, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "sum")
	k.ok(err)
	was, data := k.said(c.ID), js(k.vars(c.ID)["r_rounds"])

	set("all", false)
	has(t, "the table is away", k.said(c.ID)+js(k.vars(c.ID)["r_rounds"]), map[string]bool{"081-555": false, "1 Long Road": false})
	set("news", false)
	set("all", true)
	has(t, "the letter: the table is back, the phone still rests on the other", k.said(c.ID), map[string]bool{"081-555": false, "1 Long Road": true})
	has(t, "the case", js(k.vars(c.ID)["r_rounds"]), map[string]bool{"081-555": false, "1 Long Road": true})
	set("news", true)
	if k.said(c.ID) != was || js(k.vars(c.ID)["r_rounds"]) != data {
		t.Errorf("not as before:\n%s\n%s", was, k.said(c.ID))
	}

	// the column first, and renewed while the table is away
	set("news", false)
	set("all", false)
	set("news", true)
	has(t, "a consent for the column does not bring the table", k.said(c.ID)+js(k.vars(c.ID)["r_rounds"]), map[string]bool{"081-555": false, "1 Long Road": false})
	set("all", true)
	if k.said(c.ID) != was || js(k.vars(c.ID)["r_rounds"]) != data {
		t.Errorf("not as before:\n%s\n%s", was, k.said(c.ID))
	}

	// erased for good, also what waited for its table
	set("news", false)
	set("all", false)
	set("news", true)
	_, err = k.s.SavePurpose(k.ctx, sysAdmin, app.Purpose{Key: "news", Name: store.Text{En: "news"}, Text: store.Text{Th: "news", En: "news"}, Basis: "consent", OnWithdraw: "erase"})
	k.ok(err)
	set("news", false)
	set("all", true)
	set("news", true)
	has(t, "erased", k.said(c.ID)+js(k.vars(c.ID)["r_rounds"]), map[string]bool{"081-555": false, "1 Long Road": true})
}

// A consent that is renewed in a form counts like one renewed in "my data":
// taking it back a second time must not lose what the first one put away.
func TestConsentRenewedInAForm(t *testing.T) {
	k, set, c := roundsKit(t, "")
	_, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "sum")
	k.ok(err)
	was := k.said(c.ID)
	set("news", false)
	k.ok(k.do(fundAnn, c.ID, "t2", map[string]any{"agree": true, "agree2": true, "agree3": true}))
	if k.said(c.ID) != was || !strings.Contains(js(k.vars(c.ID)), "081-555") {
		t.Errorf("renewed in a form:\n%s\n%s", k.said(c.ID), js(k.vars(c.ID)))
	}
	set("news", false)
	set("news", true)
	if k.said(c.ID) != was || !strings.Contains(js(k.vars(c.ID)), "081-555") {
		t.Errorf("renewed for the second time:\n%s\n%s", k.said(c.ID), js(k.vars(c.ID)))
	}
}

// A letter keeps what the case does not say any more: a consent that is taken
// back reaches it all the same.
func TestConsentReachesWhatOnlyTheLetterSays(t *testing.T) {
	k, set, c := roundsKit(t, "")
	_, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "sum")
	k.ok(err)
	was := k.said(c.ID)
	x, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	delete(x.Instance.Vars["r_rounds"].([]any)[0].(map[string]any), "phone") // corrected since
	k.ok(k.s.S.RewriteCase(k.ctx, x))
	set("news", false)
	has(t, "the letter", k.said(c.ID), map[string]bool{"081-555": false, "1 Long Road": true, "รวม": true, "1,500.50": true})

	// one issued now does not say it, and stays as it is
	_, err = k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "sum", app.Reissue{Again: true, Reason: "x"})
	k.ok(err)
	has(t, "both letters", k.said(c.ID), map[string]bool{"081-555": false})
	set("news", true)
	if !strings.HasPrefix(k.said(c.ID), was[:len(was)/2]) || strings.Contains(js(k.vars(c.ID)["r_rounds"]), "081-555") {
		t.Errorf("only the letter gets back what only it said:\n%s\n%s", k.said(c.ID), js(k.vars(c.ID)))
	}
	set("news", false)
	has(t, "taken back again", k.said(c.ID), map[string]bool{"081-555": false, "1 Long Road": true})
}

// Two versions had the same heading for different questions: the letter of a
// case is read by the version the case runs on.
func TestOldLetterIsReadByItsOwnVersion(t *testing.T) {
	k, set, c := roundsKit(t, "")
	x, err := k.s.IssueLetter(k.ctx, sysAdmin, c.ID, "sum")
	k.ok(err)
	tb := x.Tables["r_rounds"]
	x.Tables["r_rounds"] = app.LetterTable{Head: tb.Head, Num: tb.Num, Rows: tb.Rows} // from before the questions stood with it
	k.ok(k.s.S.PutDoc(k.ctx, "letter", c.ID+"/"+x.ID, x))
	old, err := k.s.S.GetVersion(k.ctx, c.VersionID)
	k.ok(err)
	v := *old
	m := *old.Model
	m.Data = append([]store.DataField{}, old.Model.Data...)
	cols := append([]store.DataField{}, m.Data[2].Columns...)
	cols[0].Key = "mobile"
	m.Data[2].Columns = cols
	v.Model, v.ID, v.No = &m, "p-new", old.No+1
	k.ok(k.s.S.PutVersion(k.ctx, &v))
	set("news", false)
	has(t, "the letter", k.said(c.ID), map[string]bool{"081-555": false, "1 Long Road": true})
}
