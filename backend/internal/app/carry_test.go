package app_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Everything a builder sets for working through the steps is in the file of
// the case type, and there again where it is taken in.
func TestFlowSettingsTravel(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"select","options":[{"value":"a","label":"A","color":"2"}]}]`)
	m := payModel(store.Notice{Key: "n", When: "closed", To: []store.NoticeTo{{Kind: "requester"}}, Mail: true, Subject: store.Text{Th: "เสร็จ", En: "Done"}})
	m.Reasons, m.QuietResult, m.PublicTalk = []string{"A paper is missing"}, true, true
	m.Stages[0].StageLook = store.StageLook{Color: "3", PublicName: store.Text{Th: "รับแล้ว", En: "Received"}}
	bs := []store.Binding{{NodeID: "ask", UI: "form", FormKey: "grant", KeepCopy: true}, {NodeID: "look", UI: "none", Bulk: true, Escalate: []store.Escalation{{At: "deadline", Do: "notify", Target: "requester", Wait: "P1D", Before: true, Every: "P2D", Times: 3}}}}
	v := k.publish("pay", payFlow, m, bs...)
	v, err := k.s.S.GetVersion(k.ctx, v.ID)
	k.ok(err)
	zip, name, err := k.s.ExportApp(k.ctx, "pay", v.ID)
	k.ok(err)
	b, err := importer.Parse(name, zip, importer.Options{})
	k.ok(err)
	other := store.WithTenant(k.ctx, fmt.Sprintf("carry%d", time.Now().UnixNano()))
	if _, err := importer.Commit(other, k.s, designer, b, name); err != nil {
		t.Fatal(err)
	}
	vs, err := k.s.S.ListVersions(other, "pay")
	if err != nil || len(vs) != 1 {
		t.Fatal(vs, err)
	}
	same := func(what string, a, b any) {
		t.Helper()
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		if string(x) != string(y) {
			t.Errorf("%s: %s became %s", what, x, y)
		}
	}
	same("the case type", v.Model, vs[0].Model)
	got, err := k.s.S.GetBindings(other, vs[0].ID)
	k.ok(err)
	for _, w := range bs {
		for _, g := range got {
			if g.NodeID == w.NodeID {
				same(w.NodeID, []any{w.KeepCopy, w.Bulk, w.Escalate}, []any{g.KeepCopy, g.Bulk, g.Escalate})
			}
		}
	}
	f, err := k.s.S.GetForm(other, "grant")
	k.ok(err)
	if opts := f.Schema["fields"].([]any)[0].(map[string]any)["options"].([]any)[0].(map[string]any); opts["color"] != "2" {
		t.Error("the colour of a choice is lost", opts)
	}
	// each organisation has a history and messages of its own
	if ks, err := k.s.KeptVersions(other, designer, "form", "grant"); err != nil || len(ks) != 1 {
		t.Fatal(len(ks), err)
	}
	if _, err := k.s.MailLog(other, app.Actor{ID: "x"}, ""); err == nil {
		t.Fatal("anybody reads the log")
	}
}
