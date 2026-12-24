package app_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The history says fields and roles by the names people know them by, and
// tells nothing about a field that is hidden from who reads.
func TestHistoryInWords(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	publicApp(t, s, ctx)
	f, err := s.PublicForm(ctx, "front", "ask")
	must(t, err)
	r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "Ann", "agree": true})
	must(t, err)
	cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: r.Number})
	must(t, err)
	c := cs[0]
	v, err := s.S.GetVersion(ctx, c.VersionID)
	must(t, err)
	work, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	must(t, err)
	a, err := s.S.GetApp(ctx, "front")
	must(t, err)
	want := ""
	for _, x := range a.Draft.Roles {
		want += x.Name.String() + "|"
	}
	audit := s.CaseAudit(ctx, app.Actor{ID: "x"}, c, app.FieldView{Hidden: map[string]bool{"mail": true}}, 0)
	roles := s.CaseWords(ctx, v, audit, nil, work)
	for k, n := range roles {
		if n == "" || !strings.Contains(want, n+"|") || !strings.HasPrefix(k, "a:front:") {
			t.Fatal(roles, want)
		}
	}
	b, _ := json.Marshal(audit)
	if !strings.Contains(string(b), `"labels":{`) || !strings.Contains(string(b), `"name":"Name"`) || strings.Contains(string(b), "E-mail") {
		t.Fatal(string(b))
	}
	kept, _ := s.S.ListAudit(ctx, c.ID, 0)
	if b, _ := json.Marshal(kept); strings.Contains(string(b), `"labels"`) {
		t.Fatal("the words were written into what is kept")
	}
}
