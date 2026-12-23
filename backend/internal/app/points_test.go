package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const grantFlow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/>
<userTask id="ask" name="Request" cm:role="clerk" cm:form="grant"/><userTask id="look" name="Check" cm:role="officer" cm:form="opinion" cm:sendBack="ask"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="ask"/><sequenceFlow id="2" sourceRef="ask" targetRef="look"/><sequenceFlow id="3" sourceRef="look" targetRef="e"/></process></definitions>`

func item(name string, cost float64) any { return map[string]any{"name": name, "cost": cost} }

// grantCase: a request with a table is made, then checked by an officer.
func grantCase(t *testing.T, m *app.CaseModel, bs ...store.Binding) *kit {
	t.Helper()
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"},{"key":"total","label":"Total","type":"money"},
	 {"key":"card","label":"Card number","type":"text","mask":true,"unmaskFor":["clerk"]},{"key":"inside","label":"Inside","type":"text","hiddenFor":["officer"]},
	 {"key":"items","label":"Items","type":"table","columns":[{"key":"name","label":"Name","type":"text"},{"key":"cost","label":"Cost","type":"money"}]}]`)
	k.form("opinion", `[{"key":"remark","label":"Remark","type":"textarea"}]`)
	k.publish("grant", grantFlow, m, bs...)
	return k
}

// one is the one open piece of work of a step.
func (k *kit) one(caseID, node string) *store.Work {
	k.t.Helper()
	ws, err := k.s.S.ListWork(k.ctx, store.WorkFilter{CaseID: caseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	k.ok(err)
	for _, w := range ws {
		if w.Node == node {
			return w
		}
	}
	k.t.Fatalf("nothing open at %s", node)
	return nil
}

func (k *kit) get(caseID string) *store.Case {
	k.t.Helper()
	c, err := k.s.S.GetCase(k.ctx, caseID)
	k.ok(err)
	return c
}

func (k *kit) must(by app.Actor, caseID, node string, data map[string]any) {
	k.t.Helper()
	_, err := k.s.Complete(k.ctx, by, k.one(caseID, node).ID, data)
	k.ok(err)
}

func grantData() map[string]any {
	return map[string]any{"title": "Servers", "total": 30.0, "card": "1234567890", "inside": "x", "items": []any{item("Disk", 10), item("Rack", 20), item("Cable", 5)}}
}

func TestPoints(t *testing.T) {
	k := grantCase(t, &app.CaseModel{Reasons: []string{"Add the missing paper"}})
	c := k.start(clerk, "grant", nil).ID
	k.must(clerk, c, "ask", grantData())
	w := k.one(c, "look")
	row := func(n int) *int { return &n }
	back, _ := k.s.WorkExtras(k.ctx, sysAdmin, w, k.get(c), nil)
	k.s.PointFields(k.ctx, officer, k.get(c), back)
	if len(back) != 1 || len(back[0].Fields) != 4 { // the field hidden from the officer is not offered
		t.Fatalf("%+v", back)
	}
	for _, bad := range []app.Point{{Field: "nothing", Note: "x"}, {Field: "remark", Note: "x"}, {Field: "inside", Note: "x"}, {Field: "title"}, {Field: "items", Row: row(3), Note: "x"}, {Field: "title", Row: row(0), Note: "x"}} {
		if _, err := k.s.SendBack(k.ctx, officer, w.ID, "ask", "see below", bad); !errors.Is(err, app.ErrInvalid) {
			t.Fatalf("%+v was taken: %v", bad, err)
		}
	}
	if _, err := k.s.SendBack(k.ctx, officer, w.ID, "ask", "", app.Point{Field: "title", Note: "Say which"}, app.Point{Field: "items", Row: row(1), Note: "Too dear"},
		app.Point{Field: "items", Row: row(2), Note: "Not needed"}, app.Point{Field: "card", Note: "Wrong number"}, app.Point{Field: "total", Note: "Check the sum"}); err != nil {
		t.Fatal(err)
	}
	r := k.one(c, "ask")
	if r.Note == "" {
		t.Fatal("no reason was made of the points")
	}
	todo, _, err := k.s.PointsOf(k.ctx, clerk, r, k.get(c))
	if err != nil || len(todo) != 5 || todo[1].Row != 2 || todo[1].Label != "Items" || todo[0].Done {
		t.Fatalf("%+v %v", todo, err)
	}
	if err := k.s.TickPoint(k.ctx, app.Actor{ID: "x", Roles: []string{"other"}}, r.ID, todo[0].ID, true); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("somebody else marked a point", err)
	}
	if err := k.s.TickPoint(k.ctx, clerk, r.ID, "made-up", true); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	k.ok(k.s.TickPoint(k.ctx, clerk, r.ID, todo[0].ID, true))
	d := grantData()
	// a row goes in on top, one is made cheaper, one goes out
	d["title"], d["card"], d["items"] = "Servers for the archive", "1234560000", []any{item("Screen", 1), item("Disk", 10), item("Rack", 15)}
	k.must(clerk, c, "ask", d)
	w = k.one(c, "look")
	todo, seen, err := k.s.PointsOf(k.ctx, officer, w, k.get(c))
	if err != nil || len(todo) != 0 || len(seen) != 5 {
		t.Fatalf("%+v %+v %v", todo, seen, err)
	}
	if !seen[0].Done || seen[1].Done || seen[0].Change.Was != "Servers" || seen[0].Change.Now != "Servers for the archive" {
		t.Fatalf("%+v", seen[0])
	}
	if x := seen[1].Change; x == nil || len(x.Rows) != 1 || x.Rows[0].No != 3 || len(x.Rows[0].Cells) != 1 || x.Rows[0].Cells[0].Now != 15.0 {
		t.Fatalf("the row was not found again: %+v", x)
	}
	if !seen[2].Gone || !seen[4].Same {
		t.Fatalf("%+v %+v", seen[2], seen[4])
	}
	if x := seen[3].Change; x == nil || !x.Masked || x.Was == "1234567890" || x.Now == "1234560000" {
		t.Fatalf("a masked value was told: %+v", x)
	}
	// another tenant has none of it
	if x, _ := k.s.S.ListDocs(store.WithTenant(k.ctx, "other"), "points", ""); len(x) != 0 {
		t.Fatal("points of another tenant", len(x))
	}
	k.must(officer, c, "look", nil)
}
