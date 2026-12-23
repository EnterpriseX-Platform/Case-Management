package importer_test

import (
	"context"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Lists travel with the forms that use them, and never change what is there.
func TestListsTravelInPacks(t *testing.T) {
	ctx := context.Background()
	adm := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin, app.RoleDesigner}}
	from, to := app.New(store.NewMemory(), nil, []byte("x")), app.New(store.NewMemory(), nil, []byte("x"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	add := func(s *app.Service, key string, es ...app.ListEntry) {
		t.Helper()
		var cs []app.EntryChange
		for _, e := range es {
			cs = append(cs, app.EntryChange{Now: &e})
		}
		r, err := s.SaveEntries(ctx, adm, key, cs)
		if err != nil || len(r.Problems) > 0 {
			t.Fatalf("%+v %v", r, err)
		}
	}
	list := func(s *app.Service, key string, l app.List) {
		t.Helper()
		_, err := s.SaveList(ctx, adm, key, "", l)
		must(err)
	}
	list(from, "province", app.List{Name: "Provinces", Columns: []app.ListColumn{{Key: "area", Name: "Area", Type: "number"}}})
	add(from, "province", app.ListEntry{Code: "10", Label: "Bangkok", Values: map[string]any{"area": 5.0}}, app.ListEntry{Code: "50", Label: "Chiang Mai"})
	list(from, "district", app.List{Name: "Districts", Parent: "province"})
	add(from, "district", app.ListEntry{Code: "1001", Label: "Phra Nakhon", Parent: "10"})
	_, err := from.PutForm(ctx, adm, store.Form{Key: "f", Name: "F", Schema: map[string]any{"fields": []any{
		map[string]any{"key": "d", "label": "D", "type": "select", "from": map[string]any{"list": "district"}}}}})
	must(err)
	_, err = from.CreateProcess(ctx, adm, store.ProcessDef{Key: "p", Name: "P"})
	must(err)
	v, _, err := from.CreateDraft(ctx, adm, "p", `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/><userTask id="t" cm:role="clerk" cm:form="f"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="t"/><sequenceFlow id="2" sourceRef="t" targetRef="e"/></process></definitions>`, "", 0)
	must(err)
	pack, _, err := from.ExportApp(ctx, "p", v.ID)
	must(err)

	// there: a list of the same key with other words and other keepers
	list(to, "province", app.List{Name: "Ours"})
	add(to, "province", app.ListEntry{Code: "10", Label: "Our capital"})
	b, err := importer.Parse("p.cmpack", pack, importer.Options{})
	must(err)
	if len(b.Lists) != 2 {
		t.Fatalf("in the pack: %+v", b.Lists)
	}
	job, err := importer.Commit(ctx, to, adm, b, "p.cmpack")
	must(err)
	if job.Status != "committed" || len(job.Issues) > 0 {
		t.Fatalf("%+v", job)
	}
	p, err := to.Entries(ctx, adm, "province", app.EntryFilter{})
	must(err)
	if p.Total != 2 || p.Items[0].Label != "Our capital" || p.Items[0].Values != nil || p.Items[1].Code != "50" {
		t.Errorf("what was here changed: %+v", p.Items)
	}
	l, _ := to.List(ctx, adm, "province")
	if l.Name != "Ours" || len(l.Columns) != 1 {
		t.Errorf("list: %+v", l.List)
	}
	if d, err := to.Entries(ctx, adm, "district", app.EntryFilter{}); err != nil || d.Total != 1 {
		t.Errorf("new list: %+v %v", d, err)
	}

	// an app builder who does not keep the list adds nothing to it, and is told
	builder := app.Actor{ID: "b", Roles: []string{app.RoleDesigner}}
	add(from, "province", app.ListEntry{Code: "90", Label: "Songkhla"})
	pack, _, err = from.ExportApp(ctx, "p", v.ID)
	must(err)
	b, err = importer.Parse("p.cmpack", pack, importer.Options{})
	must(err)
	job, err = importer.Commit(ctx, to, builder, b, "p.cmpack")
	must(err)
	if p, _ = to.Entries(ctx, adm, "province", app.EntryFilter{}); p.Total != 2 || len(job.Issues) != 1 {
		t.Errorf("a builder added to a list of others: %+v %+v", p.Items, job.Issues)
	}
}
