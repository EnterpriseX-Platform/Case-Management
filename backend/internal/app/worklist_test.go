package app_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// The work list counts, filters, sorts and turns pages over everything, also
// beyond the 200 that used to be all it knew of.
func TestWorkListPages(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "boss": {"officer"}, "rob": {"officer"}})
	k.publish("pay", payFlow, payModel(), store.Binding{NodeID: "ask", UI: "none"}, store.Binding{NodeID: "look", UI: "none"})
	boss := app.Actor{ID: "boss", Roles: []string{"officer"}}
	c := k.start(clerk, "pay", nil)
	now := time.Now()
	const n = 230
	for i := range n {
		x := *c
		x.ID, x.Number, x.Title, x.Revision = fmt.Sprintf("x%03d", i), fmt.Sprintf("N-%03d", i), fmt.Sprintf("Request %03d", i), 0
		in := *c.Instance
		in.ID, in.Vars = x.ID, map[string]any{"total": float64(i), "inside": "kept back"}
		x.Instance = &in
		k.ok(k.s.S.PutCase(k.ctx, &x))
		w := &store.Work{WorkItem: engine.WorkItem{ID: "w" + x.ID, Name: "Look", Node: "look", Role: "officer"}, CaseID: x.ID, CaseNumber: x.Number, CaseTitle: x.Title, Status: store.WorkOpen, CreatedAt: now}
		switch {
		case i < 3: // late
			d := now.Add(-time.Hour)
			w.DueAt = &d
		case i == 229:
			w.Assignee, w.Status, w.Draft = "boss", store.WorkClaimed, map[string]any{"a": 1}
		case i == 228:
			w.Assignee, w.Status, w.Draft = "rob", store.WorkClaimed, map[string]any{"a": "of rob"}
		}
		k.ok(k.s.S.PutWork(k.ctx, w))
	}
	ask := func(in app.WorkAsk) *app.WorkPage {
		t.Helper()
		p, err := k.s.WorkList(k.ctx, boss, in)
		k.ok(err)
		return p
	}
	first := func(p *app.WorkPage) string { return p.Rows[0]["work"].(app.ShownWork).CaseNumber }

	p := ask(app.WorkAsk{Size: 10})
	if p.Total != 229 || len(p.Rows) != 10 || p.Counts != (app.WorkCounts{All: 229, Mine: 1, Queue: 228, Late: 3}) || first(p) != "N-000" {
		t.Fatalf("%d %d %+v %s", p.Total, len(p.Rows), p.Counts, first(p))
	}
	// by a field of the case, over all pages
	p = ask(app.WorkAsk{SortBy: "data.total", SortDesc: true, Fields: []string{"total"}, Size: 10})
	if first(p) != "N-229" || p.Rows[0]["data"].(map[string]any)["total"] != 229.0 {
		t.Fatal(first(p))
	}
	p = ask(app.WorkAsk{SortBy: "data.total", Size: 10, Page: 3})
	if first(p) != "N-020" || p.Page != 3 || p.Around[20] != "wx020" {
		t.Fatal(first(p), p.Page, p.Around)
	}
	p = ask(app.WorkAsk{Filters: []store.ViewRule{{Field: "data.total", Op: "gt", Value: "219"}}, SortBy: "caseNumber", Page: 9})
	if p.Total != 9 || p.Page != 1 || first(p) != "N-220" {
		t.Fatal(p.Total, p.Page)
	}
	if p = ask(app.WorkAsk{Q: "request 22", Scope: "queue"}); p.Total != 8 {
		t.Fatal(p.Total)
	}
	if p = ask(app.WorkAsk{Scope: "mine"}); p.Total != 1 || p.Counts.All != 229 {
		t.Fatal(p.Total)
	}
	if p = ask(app.WorkAsk{Case: "x005"}); p.Total != 1 || first(p) != "N-005" {
		t.Fatal(p.Total)
	}
	if p = ask(app.WorkAsk{Scope: "held"}); p.Total != 1 || p.Rows[0]["work"].(app.ShownWork).Draft != nil {
		t.Fatal(p.Total)
	}
	// groups keep their count over the pages; "all" is for supervisors only
	p = ask(app.WorkAsk{GroupBy: "sla", Scope: "all", Size: 5})
	if len(p.Groups) != 2 || p.Groups[0].Count != 3 || p.Groups[1].Count != 226 || p.Rows[4]["group"] != 1 {
		t.Fatalf("%+v %+v", p.Groups, p.Rows)
	}
	// a field the person may not see cannot be found out by asking for it
	if p = ask(app.WorkAsk{Filters: []store.ViewRule{{Field: "data.inside", Op: "contains", Value: "kept"}}}); p.Total != 0 {
		t.Fatal(p.Total)
	}
	if p = ask(app.WorkAsk{Q: "kept", Fields: []string{"inside"}}); p.Total != 0 {
		t.Fatal(p.Total)
	}
	if p = ask(app.WorkAsk{Only: true}); len(p.Rows) != 0 || p.Counts.All != 229 {
		t.Fatalf("%+v", p)
	}
	if p = ask(app.WorkAsk{GroupBy: "stage", Size: 2}); p.GroupBy != "stage" || len(p.Groups) != 1 {
		t.Fatalf("%+v", p.Groups)
	}
	// another case type calls a stage of the same key by another name
	m := payModel()
	m.Stages[0].Name = "Hearing"
	k.publish("hear", payFlow, m, store.Binding{NodeID: "ask", UI: "none"}, store.Binding{NodeID: "look", UI: "none"})
	k.must(clerk, k.start(clerk, "hear", nil).ID, "ask", nil)
	if p = ask(app.WorkAsk{GroupBy: "stage", Size: 2}); len(p.Groups) != 2 || p.Groups[0].Count+p.Groups[1].Count != 230 {
		t.Fatalf("%+v", p.Groups)
	}
}
