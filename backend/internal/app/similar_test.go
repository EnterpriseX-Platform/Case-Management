package app_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestAlikeThai(t *testing.T) {
	a := "โครงการพัฒนาระบบคลังข้อมูลกลางภาครัฐ"
	if n := app.Alike(a, "โครงการพัฒนาระบบคลังข้อมูลกลางของภาครัฐ ระยะที่ 2"); n < 70 || n > 95 {
		t.Fatal("nearly the same", n)
	}
	if n := app.Alike(a, "จัดซื้อรถยนต์ราชการ"); n > 25 {
		t.Fatal("something else", n)
	}
	if n := app.Alike("Data  Centre", "data-centre"); n != 100 {
		t.Fatal("signs, spaces and case do not count", n)
	}
	if app.Alike("", "") != 0 {
		t.Fatal()
	}
}

func similarType(t *testing.T, w *wm, key string, rule map[string]any) *store.Version {
	t.Helper()
	fd := map[string]any{"key": "project", "label": "Project", "type": "text"}
	if rule != nil {
		fd["similar"] = rule
	}
	if _, err := w.s.PutForm(w.ctx, designer, store.Form{Key: key + "-form", Name: key, Schema: map[string]any{"fields": []any{fd}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.CreateProcess(w.ctx, designer, store.ProcessDef{Key: key, Name: key}); err != nil {
		t.Fatal(err)
	}
	v, _, err := w.s.CreateDraft(w.ctx, designer, key, strings.Replace(askFlow, `cm:assignee="${initiator}"`, `cm:assignee="${initiator}" cm:form="`+key+`-form"`, 1), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, w.s, w.ctx, v.ID)
	return v
}

func TestSimilarCases(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	s, ctx := w.s, w.ctx
	if _, err := s.PutForm(ctx, designer, store.Form{Key: "bad", Name: "Bad", Schema: map[string]any{"fields": []any{map[string]any{"key": "n", "label": "N", "type": "number", "similar": map[string]any{}}}}}); err == nil {
		t.Fatal("a number was compared")
	}
	similarType(t, w, "old", nil)
	similarType(t, w, "ask", map[string]any{"percent": 60, "exact": "refuse", "with": []any{map[string]any{"process": "old", "field": "project"}}})
	similarType(t, w, "own", map[string]any{"percent": 60, "sameOrg": true, "sameYear": true})
	if _, err := s.SaveAccessPolicy(ctx, sysAdmin, &store.AccessPolicy{Role: "asker", Entries: []store.AccessEntry{
		{Target: "case:old", Level: "work", OwnOrganization: true, AllActions: true}, {Target: "case:ask", Level: "work", OwnOrganization: true, AllActions: true}, {Target: "case:own", Level: "work", OwnOrganization: true, AllActions: true}}}); err != nil {
		t.Fatal(err)
	}
	who := func(id, org string) app.Actor {
		s.S.PutUser(ctx, &store.UserProfile{ID: id, Roles: []string{"asker"}, Active: true, Organization: org})
		return app.Actor{ID: id, Roles: []string{"asker"}}
	}
	a, b := who("a", "X"), who("b", "Y")
	open := func(by app.Actor, key string) (*store.Case, *store.Work) {
		t.Helper()
		c, err := s.StartCase(ctx, by, app.StartInput{ProcessKey: key})
		if err != nil {
			t.Fatal(err)
		}
		return c, inbox(t, s, ctx, by, c.ID)[0]
	}
	send := func(by app.Actor, key, text string) *store.Case {
		t.Helper()
		c, wk := open(by, key)
		if _, err := s.Complete(ctx, by, wk.ID, map[string]any{"project": text}); err != nil {
			t.Fatal(err)
		}
		return c
	}
	name := "โครงการพัฒนาระบบคลังข้อมูลกลางภาครัฐ"
	theirs, mine := send(b, "old", name), send(a, "ask", "โครงการพัฒนาระบบคลังข้อมูลกลางของภาครัฐ")
	send(b, "old", "จัดซื้อรถยนต์ราชการ")
	c, wk := open(a, "ask")
	app.ForgetAnswers(s)
	got, err := s.SimilarOnWork(ctx, a, wk.ID, "project", name)
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if x := got[0]; !x.Exact || x.Percent != 100 || x.Number != theirs.Number || x.ID != "" || x.Title != "" || x.Status != "" || x.Org != "Y" || x.Name != name {
		t.Fatalf("a case of somebody else: %+v", x)
	}
	if x := got[1]; x.Exact || x.ID != mine.ID || x.Percent < 60 {
		t.Fatalf("an own case: %+v", x)
	}
	if _, err := s.SimilarOnWork(ctx, b, wk.ID, "project", name); err == nil {
		t.Fatal("asked with the work of somebody else")
	}
	if got, _ := s.SimilarOnWork(ctx, a, wk.ID, "other", name); len(got) != 0 {
		t.Fatal("a field that is not compared", got)
	}
	// the same text is refused whatever the browser says
	if _, err := s.Complete(ctx, a, wk.ID, map[string]any{"project": " " + name + "."}); err == nil || !strings.Contains(err.Error(), theirs.Number) {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, a, wk.ID, map[string]any{"project": name + " ระยะที่ 2"}); err != nil {
		t.Fatal(err)
	}
	// for who reviews it
	app.ForgetAnswers(s)
	fs, err := s.SimilarOfCase(ctx, a, c.ID)
	if err != nil || len(fs) != 1 || len(fs[0].Cases) != 2 {
		t.Fatalf("%+v %v", fs, err)
	}
	if _, err := s.SimilarOfCase(ctx, b, c.ID); err == nil {
		t.Fatal("the comparison of a case that is not theirs")
	}
	// only the same organisation and year
	send(b, "own", name)
	first := send(a, "own", name)
	*w.now = w.now.AddDate(1, 0, 0)
	_, wk = open(a, "own")
	app.ForgetAnswers(s)
	if got, _ := s.SimilarOnWork(ctx, a, wk.ID, "project", name); len(got) != 0 {
		t.Fatal("of another year", got)
	}
	last := send(a, "own", name)
	app.ForgetAnswers(s)
	if got, _ := s.SimilarOnWork(ctx, a, wk.ID, "project", name); len(got) != 1 || got[0].ID != last.ID || got[0].ID == first.ID {
		t.Fatal(got)
	}
}

func TestSimilarIsQuick(t *testing.T) {
	texts := make([]string, 5000)
	for i := range texts {
		texts[i] = fmt.Sprintf("โครงการพัฒนาระบบสารสนเทศเพื่อการบริหารจัดการหน่วยงานที่ %d ระยะที่ %d", i, i%7)
	}
	at := time.Now()
	if n := app.CountAlike(texts, texts[42], 90); n == 0 {
		t.Fatal("nothing found")
	}
	if d := time.Since(at); d > 3*time.Second {
		t.Fatal("too slow", d)
	}
}
