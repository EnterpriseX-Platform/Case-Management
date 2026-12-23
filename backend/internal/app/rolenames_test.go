package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// A role of the organisation has a name for people; only administrators write
// it, no other organisation sees it, and the key stays what rights ask for.
func TestRoleTitles(t *testing.T) {
	st := newStore(t)
	// names of their own: a database keeps what an earlier run wrote
	ctx, other := store.WithTenant(context.Background(), "alpha-"+id.New()), store.WithTenant(context.Background(), "beta-"+id.New())
	s := app.New(st, nil, []byte("x"))
	admin := app.Actor{ID: "a", Name: "A", Roles: []string{app.RoleAdmin}}
	name := map[string]store.Text{"agency-head": {Th: "หัวหน้าหน่วยงาน", En: "Head of agency"}, "empty": {Th: "  "}}
	if _, err := s.SaveRoleTitles(ctx, app.Actor{ID: "b", Roles: []string{app.RoleDesigner}}, name); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a designer named roles: %v", err)
	}
	got, err := s.SaveRoleTitles(ctx, admin, name)
	if err != nil || len(got) != 1 || got["agency-head"].Th != "หัวหน้าหน่วยงาน" {
		t.Fatalf("saved %v %v", got, err)
	}
	if m := s.RoleTitles(ctx); m["agency-head"].En != "Head of agency" {
		t.Fatalf("read back %v", m)
	}
	if m := app.New(st, nil, []byte("x")).RoleTitles(ctx); m["agency-head"].Th == "" { // not only remembered
		t.Fatalf("not stored: %v", m)
	}
	if m := s.RoleTitles(other); len(m) != 0 {
		t.Fatalf("another organisation reads %v", m)
	}
	if rs, err := s.RoleNames(ctx); err != nil || !slices.Contains(rs, "agency-head") {
		t.Fatalf("a named role nobody has yet cannot be chosen: %v %v", rs, err)
	}
	// words of a case: the name stands beside the key
	work := []*store.Work{{WorkItem: engine.WorkItem{ID: "w", Role: "agency-head"}}, {WorkItem: engine.WorkItem{ID: "x", Role: "nameless"}}}
	if roles := s.CaseWords(ctx, nil, nil, nil, work); roles["agency-head"] != "หัวหน้าหน่วยงาน" || roles["nameless"] != "" {
		t.Fatalf("words of the case: %v", roles)
	}
	for k, n := range map[string]string{"cm:admin": "x", "a:app:x": "x", "queue:q": "x", "a,b": "x", "long": strings.Repeat("ก", 121)} {
		if _, err := s.SaveRoleTitles(ctx, admin, map[string]store.Text{k: {Th: n}}); !errors.Is(err, app.ErrInvalid) {
			t.Fatalf("%q was taken: %v", k, err)
		}
	}
	if _, err := s.SaveRoleTitles(ctx, admin, map[string]store.Text{"x": {Th: "หัวหน้า"}, "y": {Th: "หัวหน้า"}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("two roles with one name: %v", err)
	}
	if as, err := st.ListAudit(ctx, "roleNames", 5); err != nil || len(as) != 1 || as[0].Action != "access.rolenames" {
		t.Fatalf("audit: %v %v", as, err)
	}
}
