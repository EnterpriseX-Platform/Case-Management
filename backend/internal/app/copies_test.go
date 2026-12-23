package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestCopies(t *testing.T) {
	k := grantCase(t, nil, store.Binding{NodeID: "ask", UI: "form", FormKey: "grant", Role: "clerk", KeepCopy: true}, store.Binding{NodeID: "look", UI: "form", FormKey: "opinion", Role: "officer"})
	c := k.start(clerk, "grant", nil).ID
	k.must(clerk, c, "ask", grantData())
	_, err := k.s.SendBack(k.ctx, officer, k.one(c, "look").ID, "ask", "again")
	k.ok(err)
	d := grantData()
	d["title"], d["card"], d["inside"], d["items"] = "Servers 2", "9999567890", "y", []any{item("Disk", 10), item("Rack", 25)}
	k.must(clerk, c, "ask", d)
	list, err := k.s.Copies(k.ctx, clerk, c)
	if err != nil || len(list) != 2 || list[0].No != 2 || list[1].Step != "Request" || list[1].By != "c1" {
		t.Fatalf("%+v %v", list, err)
	}
	find := func(cs []app.Change, key string) *app.Change {
		for i := range cs {
			if cs[i].Field.Key == key {
				return &cs[i]
			}
		}
		return nil
	}
	cs, err := k.s.CompareCopies(k.ctx, clerk, c, 1, 2)
	if err != nil || len(cs) != 4 || find(cs, "total") != nil {
		t.Fatalf("%+v %v", cs, err)
	}
	rows := find(cs, "items").Rows
	if len(rows) != 2 || rows[0].Kind != "changed" || rows[0].Name != "Rack" || rows[0].Cells[0].Was != 20.0 || rows[1].Kind != "removed" || rows[1].Name != "Cable" {
		t.Fatalf("%+v", rows)
	}
	// the officer: one field is hidden, one is masked
	cs, err = k.s.CompareCopies(k.ctx, officer, c, 1, 0)
	if err != nil || find(cs, "inside") != nil || find(cs, "title") == nil {
		t.Fatalf("%+v %v", cs, err)
	}
	if x := find(cs, "card"); x == nil || !x.Masked || strings.Contains(js(x), "12345") || strings.Contains(js(x), "99995") {
		t.Fatalf("%+v", x)
	}
	one, err := k.s.CopyOf(k.ctx, officer, c, 1)
	if err != nil || strings.Contains(js(one), "123456") || strings.Contains(js(one), "inside") || !strings.Contains(js(one), "Servers") {
		t.Fatal(js(one), err)
	}
	k.closed("grant", "clerk", "officer")
	if _, err := k.s.CompareCopies(k.ctx, app.Actor{ID: "x", Roles: []string{"other"}}, c, 1, 2); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("somebody without the case compared it", err)
	}
	if _, err := k.s.CompareCopies(k.ctx, clerk, c, 1, 9); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := k.s.Copies(store.WithTenant(k.ctx, "other"), clerk, c); err == nil {
		t.Fatal("copies of another tenant")
	}
	// a published version keeps what it says
	v := k.get(c).VersionID
	bs, _ := k.s.S.GetBindings(k.ctx, v)
	bs[0].KeepCopy = false
	if err := k.s.PutBindings(k.ctx, designer, v, bs); !errors.Is(err, app.ErrConflict) {
		t.Fatal(err)
	}
	k.must(officer, c, "look", nil)
	if n, _ := k.s.S.ListDocs(k.ctx, "copy", c+"|"); len(n) != 2 {
		t.Fatal("a copy was kept by a step that does not ask for it")
	}
}

// closed lets only these roles near the cases of a type.
func (k *kit) closed(process string, roles ...string) {
	k.t.Helper()
	for _, r := range roles {
		_, err := k.s.SaveAccessPolicy(k.ctx, sysAdmin, &store.AccessPolicy{Role: r, Entries: []store.AccessEntry{{Target: "case:" + process, Level: "work", AllActions: true}}})
		k.ok(err)
	}
}
