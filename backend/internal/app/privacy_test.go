package app_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const aPhone, aName = "0891234567", "Somsri Rakthai"

// leftIn lists the tables that still hold a text (Postgres only).
func leftIn(t *testing.T, s *app.Service, text string) []string {
	t.Helper()
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		return nil
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	tenant := s.S.(interface{ DefaultTenant() string }).DefaultTenant()
	if _, err := db.Exec(ctx, `SELECT set_config('cm.tenant','*',false)`); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(ctx, `SELECT table_name FROM information_schema.columns WHERE column_name='tenant_id' AND table_name LIKE 'cm\_%'`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(names) < 20 {
		t.Fatal(len(names), err)
	}
	var out []string
	for _, n := range names {
		var c int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM `+n+` x WHERE tenant_id=$1 AND position(lower($2) IN lower(x::text)) > 0`, tenant, text).Scan(&c); err != nil {
			t.Fatal(n, err)
		}
		if c > 0 {
			out = append(out, n)
		}
	}
	return out
}

func privacyCase(t *testing.T, s *app.Service, ctx context.Context) *store.Case {
	t.Helper()
	for _, p := range []app.Purpose{
		{Key: "news", Name: store.Text{Th: "ส่งข่าว", En: "Send news"}, Text: store.Text{Th: "ใช้เบอร์โทรเพื่อส่งข่าว", En: "Use my phone number to send news"}, Basis: "consent", OnWithdraw: "hide"},
		{Key: "service", Name: store.Text{Th: "ให้บริการ"}, Basis: "public"}} {
		if _, err := s.SavePurpose(ctx, sysAdmin, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.PutForm(ctx, designer, store.Form{Key: "ask", Name: "Ask", Schema: map[string]any{"fields": []any{
		map[string]any{"key": "name", "label": "Name", "type": "text"}, map[string]any{"key": "phone", "label": "Phone", "type": "text"},
		map[string]any{"key": "letter", "label": "Letter", "type": "file"},
		map[string]any{"key": "agree", "label": "News", "type": "consent", "purpose": "news", "required": true}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "ask", strings.Replace(strings.Replace(secretFlow, "pay-form", "ask", 1), "finance", "clerk", 1), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutModel(ctx, designer, v.ID, &app.CaseModel{Data: []store.DataField{
		{Key: "name", Label: "Name", Type: "text", Personal: "personal", Purpose: "service", Searchable: true},
		{Key: "phone", Label: "Phone", Type: "text", Personal: "personal", Purpose: "news", Searchable: true},
		{Key: "agree", Label: "Agree", Type: "boolean"}}, Letters: []store.Letter{{Key: "note", Name: "Note", Body: "{{name}} {{phone}}", Shows: []string{"phone"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "t", Role: "clerk", FormKey: "ask", KeepCopy: true}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ask", Title: "Request of " + aName})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestConsentIsAskedKeptAndTakenBack(t *testing.T) {
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	c := privacyCase(t, s, ctx)
	w := inbox(t, s, ctx, clerk, c.ID)[0]
	if _, err := s.Claim(ctx, clerk, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, clerk, w.ID, map[string]any{"name": aName, "phone": aPhone}); err == nil {
		t.Fatal("sent without an answer to the question for consent")
	}
	if _, err := s.Complete(ctx, clerk, w.ID, map[string]any{"name": aName, "phone": aPhone, "agree": false}); err == nil {
		t.Fatal("a value was kept without the consent it rests on")
	}
	if _, err := s.Complete(ctx, clerk, w.ID, map[string]any{"name": aName, "phone": aPhone, "agree": true}); err != nil {
		t.Fatal(err)
	}
	me, err := s.MyData(ctx, clerk, false)
	if err != nil || len(me.Consents) != 1 || !me.Consents[0].Given || me.Consents[0].Text != "Use my phone number to send news" || len(me.Cases) != 1 {
		t.Fatal(me, err)
	}
	note, err := s.IssueLetter(ctx, sysAdmin, c.ID, "note")
	if err != nil {
		t.Fatal(err)
	}
	letter := func() string {
		x, err := s.CheckLetter(ctx, note.Code)
		if err != nil {
			t.Fatal(err)
		}
		l, err := s.Letter(ctx, sysAdmin, c.ID, note.ID)
		if err != nil || l.Values["name"] != aName || l.Values["phone"] != x.Shows[0].Value {
			t.Fatal(l, err)
		}
		return x.Shows[0].Value
	}
	phone := func() any {
		c, err := s.S.GetCase(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c.Instance.Vars["phone"]
	}
	if _, err := s.SetConsent(ctx, app.Actor{ID: "someone"}, "", "news", false); err == nil {
		t.Fatal("somebody who was never asked changed a consent")
	}
	if _, err := s.SetConsent(ctx, clerk, "", "news", false); err != nil || phone() != nil || strings.Contains(letter(), aPhone) {
		t.Fatal(phone(), letter(), err)
	}
	if left := leftIn(t, s, aPhone); len(left) > 0 {
		t.Fatal("after the consent was taken back the number still stands in ", left)
	}
	if _, err := s.SetConsent(ctx, clerk, "", "news", true); err != nil || phone() != aPhone || letter() != aPhone {
		t.Fatal(phone(), err)
	}
	// the same person fills in a form for somebody else, who says no: the first answer stays
	c2, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "ask", Title: "second"})
	if err != nil {
		t.Fatal(err)
	}
	w2 := inbox(t, s, ctx, clerk, c2.ID)[0]
	if _, err := s.Claim(ctx, clerk, w2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, clerk, w2.ID, map[string]any{"name": "Other Person", "agree": false}); err != nil || phone() != aPhone {
		t.Fatal(phone(), err)
	}
	if me, err := s.MyData(ctx, clerk, false); err != nil || len(me.Consents) != 1 || !me.Consents[0].Given || me.Consents[0].Asked != 2 || me.Consents[0].Yes != 1 {
		t.Fatal(me, err)
	}
	// erase: does not come back
	ps, _ := s.Purposes(ctx)
	p := *ps[0]
	p.OnWithdraw = "erase"
	if n, err := s.SavePurpose(ctx, sysAdmin, p); err != nil || n.No != 1 {
		t.Fatal(n, err)
	}
	for _, given := range []bool{false, true} {
		if _, err := s.SetConsent(ctx, clerk, "", "news", given); err != nil || phone() != nil || letter() == aPhone {
			t.Fatal(phone(), err)
		}
	}
	// the wording changed: the old answer still says what was read
	p.Text.En = "Something else"
	if n, err := s.SavePurpose(ctx, sysAdmin, p); err != nil || n.No != 2 {
		t.Fatal(n, err)
	}
	me, _ = s.MyData(ctx, clerk, true)
	if !me.Consents[0].Newer || me.Consents[0].Text != "Use my phone number to send news" || len(me.Cases[0].Data) == 0 {
		t.Fatal(me.Consents[0], me.Cases[0])
	}
}

func TestDestroyingReachesEveryCopy(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	s := app.New(newStore(t), &flaky{}, []byte("x"))
	s.Now = func() time.Time { return now }
	c := privacyCase(t, s, ctx)
	f, err := s.UploadFile(ctx, clerk, c.ID, "letter of "+aName+".txt", []byte("Dear Sir, "+aName+", "+aPhone))
	if err != nil {
		t.Fatal(err)
	}
	w := inbox(t, s, ctx, clerk, c.ID)[0]
	if _, err := s.Claim(ctx, clerk, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveDraft(ctx, clerk, w.ID, map[string]any{"name": aName}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, clerk, w.ID, map[string]any{"name": aName, "phone": aPhone, "agree": true, "letter": []any{map[string]any{"id": f.ID, "name": f.Name, "size": f.Size}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Say(ctx, sysAdmin, c.ID, app.TalkIn{Text: "call " + aName + " " + aPhone}); err != nil {
		t.Fatal(err)
	}
	lt, err := s.IssueLetter(ctx, sysAdmin, c.ID, "note")
	if err != nil || lt.Values["name"] != aName {
		t.Fatal(lt, err)
	}
	if _, err := s.RefreshIndex(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if url := os.Getenv("CM_TEST_DATABASE_URL"); url != "" && len(leftIn(t, s, aName)) < 3 {
		t.Fatal("the test looks in the wrong places: ", leftIn(t, s, aName))
	}
	if err := s.SaveRetention(ctx, sysAdmin, app.Retention{Process: "ask", Years: 2}); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(1, 11, 0)
	if d, err := s.DueCases(ctx, sysAdmin, "ask"); err != nil || len(d) != 0 {
		t.Fatal("too early", d, err)
	}
	now = now.AddDate(0, 2, 0)
	if sc, ok := s.S.(interface {
		ArchiveCases(context.Context, time.Time, int) (int, error)
	}); ok {
		if _, err := sc.ArchiveCases(ctx, now, 10); err != nil {
			t.Fatal(err)
		}
	}
	other := app.Actor{ID: "second", Roles: []string{app.RoleAdmin}}
	ask := func() *app.Destruction {
		t.Helper()
		d, err := s.AskDestruction(ctx, sysAdmin, "ask", nil, "time is up", "")
		if err != nil || len(d.Cases) != 1 {
			t.Fatal(d, err)
		}
		return d
	}
	if err := s.SetHold(ctx, sysAdmin, c.ID, true, "court case"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AskDestruction(ctx, sysAdmin, "", []string{c.ID}, "x", ""); err == nil {
		t.Fatal("a held case was put on a list")
	}
	if err := s.SetHold(ctx, sysAdmin, c.ID, false, "over"); err != nil {
		t.Fatal(err)
	}
	d := ask()
	if _, err := s.DecideDestruction(ctx, sysAdmin, d.ID, true, ""); err == nil {
		t.Fatal("one person asked and approved")
	}
	// held after the list was made: stays
	_ = s.SetHold(ctx, sysAdmin, c.ID, true, "court case")
	if d, err = s.DecideDestruction(ctx, other, d.ID, true, ""); err != nil || d.Status != "done" || d.Cases[0].State != "held" {
		t.Fatal(d, err)
	}
	_ = s.SetHold(ctx, sysAdmin, c.ID, false, "over")
	if d, err = s.DecideDestruction(ctx, other, ask().ID, true, "ok"); err != nil || d.Cases[0].State != "done" || d.Cases[0].Files != 1 {
		t.Fatal(d, err)
	}
	for _, x := range []string{aName, aPhone} {
		if left := leftIn(t, s, x); len(left) > 0 {
			t.Errorf("%s still stands in %v", x, left)
		}
	}
	x, err := s.S.GetCase(ctx, c.ID)
	if err != nil || x.Erased == nil || x.Number != c.Number || x.Title != "" || len(x.Instance.Vars) != 0 {
		t.Fatal(x, err)
	}
	as, _ := s.S.ListAudit(ctx, c.ID, 0)
	b, _ := json.Marshal(as)
	if strings.Contains(string(b), aName) || strings.Contains(string(b), aPhone) || as[0].Action != "case.erase" {
		t.Fatal(string(b))
	}
	if _, _, err := s.OpenFile(ctx, clerk, f.ID, "", "download", ""); err == nil {
		t.Fatal("the file still opens")
	}
	if r, err := s.CheckAudit(ctx, sysAdmin); err != nil || len(r.Problems) > 0 { // the trail itself is untouched
		t.Fatal(r, err)
	}
	if ds, err := s.DueCases(ctx, sysAdmin, "ask"); err != nil || len(ds) != 0 {
		t.Fatal(ds, err)
	}
}

func TestRequestsBreachesAndNotices(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	s := app.New(newStore(t), nil, []byte("x"))
	s.Now = func() time.Time { return now }
	if err := s.S.PutUser(ctx, &store.UserProfile{ID: sysAdmin.ID, Roles: sysAdmin.Roles, Active: true}); err != nil {
		t.Fatal(err)
	}
	m, err := s.AskPrivacy(ctx, clerk, "copy", "all of it", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PrivacyMatters(ctx, clerk); err == nil {
		t.Fatal("anybody reads the register")
	}
	if _, err := s.ChangeMatter(ctx, sysAdmin, m.ID, app.MatterChange{Text: "asked the archive"}); err != nil {
		t.Fatal(err)
	}
	if ms, _ := s.MyMatters(ctx, clerk); len(ms) != 1 || len(ms[0].Steps) != 0 {
		t.Fatal("the person reads the inner notes", ms)
	}
	b, err := s.ReportBreach(ctx, clerk, "a laptop was stolen", "", 0, now.Add(-time.Hour))
	if err != nil || !b.DueAt.Equal(now.Add(71*time.Hour)) {
		t.Fatal(b, err)
	}
	now = now.Add(50 * time.Hour)
	if _, err := s.RunPrivacy(ctx); err != nil {
		t.Fatal(err)
	}
	if ns, _ := s.S.ListNotifications(ctx, sysAdmin.ID, 10); len(ns) == 0 || ns[0].Kind != "privacy-late" {
		t.Fatal("nobody was warned", ns)
	}
	for _, step := range []struct {
		in app.MatterChange
		ok bool
	}{{app.MatterChange{Text: "x", State: "done"}, false}, {app.MatterChange{Text: "x", Risk: "high", State: "done", Reported: true}, false},
		{app.MatterChange{Text: "x", Risk: "high", State: "done", Reported: true, Told: true}, true}} {
		if _, err := s.ChangeMatter(ctx, sysAdmin, b.ID, step.in); (err == nil) != step.ok {
			t.Fatal(step, err)
		}
	}
	// notices
	if n, err := s.Notice(ctx, clerk); n != nil || err != nil {
		t.Fatal(n, err)
	}
	notice := store.AppNotice{Title: store.Text{Th: "ประกาศ"}, Body: store.Text{Th: "ฉบับแรก"}}
	if err := s.SaveOrgNotice(ctx, sysAdmin, notice); err != nil {
		t.Fatal(err)
	}
	n, err := s.Notice(ctx, clerk)
	if err != nil || n.Acked != nil {
		t.Fatal(n, err)
	}
	first := n.Sum
	if _, err := s.AckNotice(ctx, clerk, first, "th"); err != nil {
		t.Fatal(err)
	}
	notice.Body.Th = "ฉบับสอง"
	_ = s.SaveOrgNotice(ctx, sysAdmin, notice)
	if n, _ = s.Notice(ctx, clerk); n.Acked != nil || n.Sum == first {
		t.Fatal("a new wording counts as read", n)
	}
	if _, err := s.AckNotice(ctx, clerk, first, "th"); err == nil {
		t.Fatal("an old wording was confirmed")
	}
	if rows, _, _, err := s.ROPA(ctx, sysAdmin, false); err != nil || rows == nil {
		t.Fatal(err)
	}
}
