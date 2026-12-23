package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func saidIn(xs []app.Said, area, on, what, was, now string) bool {
	for _, x := range xs {
		if x.Area == area && x.On == on && x.What == what && x.Was == was && x.Now == now {
			return true
		}
	}
	return false
}

func TestFormHistory(t *testing.T) {
	k := newKit(t, nil)
	k.form("ask", `[{"key":"title","label":"Title","type":"text"},{"key":"kind","label":"Kind","type":"select","options":[{"value":"a","label":"New"}]},{"key":"rows","label":"Items","type":"table","columns":[{"key":"cost","label":"Cost","type":"number"}]}]`)
	k.form("ask", `[{"key":"kind","label":"Kind","type":"select","options":[{"value":"a","label":"New"},{"value":"b","label":"Repair"}]},{"key":"title","label":"Name of the project","type":"textarea","required":true},{"key":"rows","label":"Items","type":"table","columns":[{"key":"cost","label":"Cost","type":"money"}]},{"key":"why","label":"Why","type":"text"}]`)
	ks, err := k.s.KeptVersions(k.ctx, designer, "form", "ask")
	k.ok(err)
	if len(ks) != 2 || ks[0].Rev != 2 || ks[0].Data != nil {
		t.Fatalf("%+v", ks)
	}
	xs, err := k.s.FormChanges(k.ctx, designer, "ask", 1, 0)
	k.ok(err)
	for _, w := range [][4]string{{"Name of the project", "Words used", "Title", "Name of the project"}, {"Name of the project", "Must be answered", "No", "Yes"}, {"Name of the project", "Kind of answer", "text", "textarea"},
		{"Kind", "Choices", "New", "New, Repair"}, {"Items › Cost", "Kind of answer", "number", "money"}, {"Why", "Question added", "", ""}, {"", "Order of the questions", "", ""}} {
		if !saidIn(xs, "Forms", w[0], w[1], w[2], w[3]) {
			t.Errorf("not said: %v in %+v", w, xs)
		}
	}
	if len(xs) != 7 {
		t.Errorf("too much said: %+v", xs)
	}
	if xs, err := k.s.FormChanges(k.ctx, designer, "ask", 2, 0); err != nil || len(xs) != 0 {
		t.Fatal(xs, err)
	}
	for _, err := range []error{
		func() error { _, err := k.s.KeptVersions(k.ctx, clerk, "form", "ask"); return err }(),
		func() error { _, err := k.s.FormChanges(k.ctx, clerk, "ask", 1, 0); return err }(),
		func() error { _, err := k.s.BackForm(k.ctx, clerk, "ask", 2, 1); return err }(),
	} {
		if !errors.Is(err, app.ErrForbidden) {
			t.Fatal("a clerk sees the history", err)
		}
	}
	if _, err := k.s.BackForm(k.ctx, designer, "ask", 1, 1); !errors.Is(err, app.ErrConflict) {
		t.Fatal("what was saved since is lost", err)
	}
	f, err := k.s.BackForm(k.ctx, designer, "ask", 2, 1)
	k.ok(err)
	if f.Version != 3 {
		t.Fatal(f.Version)
	}
	if xs, _ := k.s.FormChanges(k.ctx, designer, "ask", 1, 3); len(xs) != 0 {
		t.Fatalf("it did not come back whole: %+v", xs)
	}
}

func TestVersionsInWords(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	m := payModel()
	m.Letters = []store.Letter{{Key: "ok", Name: "Approval", Body: "yes"}}
	one := k.publish("pay", payFlow, m, store.Binding{NodeID: "look", UI: "none", Role: "officer", SLA: "P3D"})
	k.form("grant", `[{"key":"title","label":"Name","type":"text"}]`)
	n := payModel()
	n.Letters = []store.Letter{{Key: "ok", Name: "Approval", Body: "yes, but"}, {Key: "no", Name: "Refusal", Body: "no"}}
	n.Stages[0].Name, n.Stages[0].SLA, n.QuietResult = "In progress", "P9D", true
	n.Rules = []store.DataRule{{Check: "total > 0", Message: "x"}}
	two := k.publish("pay", payFlow, n, store.Binding{NodeID: "look", UI: "none", Role: "chief", SLA: "P5D", Bulk: true})
	d, err := k.s.DiffFor(k.ctx, designer, one.ID, two.ID)
	k.ok(err)
	for _, w := range [][5]string{{"People", "Check", "Role", "officer", "chief"}, {"Time limits", "Check", "To be done within", "P3D", "P5D"}, {"Steps", "Check", "Several can be decided at once", "No", "Yes"},
		{"Forms", "grant › Name", "Words used", "Title", "Name"}, {"Stages", "In progress", "Name", "Doing", "In progress"}, {"Time limits", "In progress", "To be done within", "", "P9D"},
		{"Letters", "Approval", "Text of the letter", "", ""}, {"Letters", "Refusal", "Letter added", "", ""}, {"Rules", "", "Checks across the case data", "", ""}, {"Messages", "", "The requester is told of the result", "Yes", "No"}} {
		if !saidIn(d.Said, w[0], w[1], w[2], w[3], w[4]) {
			t.Errorf("not said: %v", w)
		}
	}
	if len(d.Said) != 10 {
		t.Errorf("%d said: %+v", len(d.Said), d.Said)
	}
	if d, err := k.s.DiffFor(k.ctx, clerk, one.ID, two.ID); err != nil || len(d.Said) != 0 {
		t.Fatal("a clerk reads who does what", err)
	}
	if d, _ := k.s.DiffFor(k.ctx, designer, two.ID, two.ID); len(d.Said) != 0 {
		t.Fatalf("%+v", d.Said)
	}
}
