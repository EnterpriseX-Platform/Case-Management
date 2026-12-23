package app_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func askType(t *testing.T, w *wm, key string, data ...store.DataField) *store.Version {
	t.Helper()
	if _, err := w.s.CreateProcess(w.ctx, designer, store.ProcessDef{Key: key, Name: key}); err != nil {
		t.Fatal(err)
	}
	v, _, err := w.s.CreateDraft(w.ctx, designer, key, askFlow, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 0 {
		if _, err := w.s.PutModel(w.ctx, designer, v.ID, &app.CaseModel{Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	publish(t, w.s, w.ctx, v.ID)
	return v
}

func TestNumberFormat(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	s, ctx := w.s, w.ctx
	askType(t, w, "ask", store.DataField{Key: "kind", Label: "Kind", Type: "enum", Options: []store.Option{{Value: "new", Label: "New"}, {Value: "cont", Label: "Continued"}}},
		store.DataField{Key: "idcard", Label: "Card", Type: "text", Personal: "personal"})
	s.S.PutUser(ctx, &store.UserProfile{ID: "a", Roles: []string{"clerk"}, Active: true, Organization: "dga"})
	a := app.Actor{ID: "a", Roles: []string{"clerk"}}
	open := func() *store.Case {
		t.Helper()
		c, err := s.StartCase(ctx, a, app.StartInput{ProcessKey: "ask"})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	if c := open(); c.Number != "ASK-2026-00001" {
		t.Fatal("the usual number changed", c.Number)
	}
	set := func(ps ...store.NumberPart) error {
		_, err := s.NumberFormat(ctx, designer, "ask", &store.CaseNumberFormat{Parts: ps})
		return err
	}
	run := store.NumberPart{Kind: "run", Digits: 4}
	for what, ps := range map[string][]store.NumberPart{
		"no running number":      {{Kind: "prefix"}},
		"two running numbers":    {run, run},
		"month without a year":   {{Kind: "month", Restart: true}, run},
		"personal data":          {{Kind: "field", Field: "idcard"}, run},
		"a text with a space in": {{Kind: "text", Text: "a b"}, run},
	} {
		if set(ps...) == nil {
			t.Fatal(what, "was taken")
		}
	}
	if _, err := s.NumberFormat(ctx, a, "ask", nil); err == nil {
		t.Fatal("somebody without the right changed it")
	}
	dash := store.NumberPart{Kind: "text", Text: "-"}
	if err := set(store.NumberPart{Kind: "prefix"}, store.NumberPart{Kind: "year", BE: true, Digits: 2, Restart: true}, store.NumberPart{Kind: "month"}, dash, store.NumberPart{Kind: "org", Restart: true}, dash, run); err != nil {
		t.Fatal(err)
	}
	if c := open(); c.Number != "ASK6911-DGA-0001" {
		t.Fatal(c.Number)
	}
	if c := open(); c.Number != "ASK6911-DGA-0002" {
		t.Fatal(c.Number)
	}
	*w.now = time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
	if c := open(); c.Number != "ASK7001-DGA-0001" {
		t.Fatal("a new year counts from the start", c.Number)
	}
	// an answer of the start form: the number is given when it is sent in
	if err := set(store.NumberPart{Kind: "field", Field: "kind", Codes: map[string]string{"cont": "ต่อเนื่อง"}, Restart: true}, dash, store.NumberPart{Kind: "year", BE: true}, store.NumberPart{Kind: "text", Text: "/"}, run); err != nil {
		t.Fatal(err)
	}
	c := open()
	if !c.Unnumbered || !strings.HasPrefix(c.Number, "NEW-ASK-") {
		t.Fatal(c.Number)
	}
	send := func(c *store.Case, kind string) *store.Case {
		t.Helper()
		x, err := s.Complete(ctx, a, inbox(t, s, ctx, a, c.ID)[0].ID, map[string]any{"kind": kind})
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	c2 := open()
	if c = send(c, "cont"); c.Number != "ต่อเนื่อง-2570/0001" || c.Unnumbered || c.Instance.Vars["caseNumber"] != c.Number {
		t.Fatal(c.Number)
	}
	if c2 = send(c2, "new"); c2.Number != "NEW-2570/0001" {
		t.Fatal(c2.Number)
	}
	if cs, _ := s.S.FindCases(ctx, store.CaseFilter{Number: c.Number}); len(cs) != 1 {
		t.Fatal("it is not found by its new number")
	}
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	for _, x := range ws {
		if x.CaseNumber != c.Number {
			t.Fatal("work still has the old number", x.CaseNumber)
		}
	}
	// known at once
	k, err := s.StartCase(ctx, a, app.StartInput{ProcessKey: "ask", Vars: map[string]any{"kind": "new"}})
	if err != nil || k.Number != "NEW-2570/0002" {
		t.Fatal(k, err)
	}
	// it travels, and a case type that is there keeps its own
	vs, _ := s.S.ListVersions(ctx, "ask")
	data, name, err := s.ExportApp(ctx, "ask", vs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := importer.Parse(name, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s2 := app.New(newStore(t), nil, []byte("x"))
	if _, err := importer.Commit(ctx, s2, designer, b, name); err != nil {
		t.Fatal(err)
	}
	if p, _ := s2.S.GetProcess(ctx, "ask"); p.Number == nil || len(p.Number.Parts) != 5 {
		t.Fatalf("%+v", p)
	}
}

// Two case types whose numbers look the same, and many starts at once.
func TestNumbersStayUnique(t *testing.T) {
	w := wmSetup(t, store.Binding{})
	s, ctx := w.s, w.ctx
	f := &store.CaseNumberFormat{Parts: []store.NumberPart{{Kind: "text", Text: "GOV/"}, {Kind: "year", BE: true, Restart: true}, {Kind: "text", Text: "/"}, {Kind: "run", Digits: 3}}}
	for _, k := range []string{"one", "two"} {
		askType(t, w, k)
		if _, err := s.NumberFormat(ctx, designer, k, f); err != nil {
			t.Fatal(err)
		}
	}
	const n = 24
	var wg sync.WaitGroup
	var mu sync.Mutex
	got, bad := map[string]int{}, []error{}
	for i := range n {
		wg.Go(func() {
			c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: []string{"one", "two"}[i%2]})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				bad = append(bad, err)
				return
			}
			got[c.Number]++
		})
	}
	wg.Wait()
	if len(bad) > 0 || len(got) != n {
		t.Fatal(len(got), "numbers for", n, "cases", got, bad)
	}
	if got[fmt.Sprintf("GOV/2569/%03d", 1)] != 1 {
		t.Fatal(got)
	}
}
