package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A stamp stays while nothing of its kinds is written, is another one after
// every write and delete, and tells nothing of other kinds and tenants. What
// is written is new to it; a record taken away leaves the rows of before, and
// in a database their stamp.
func TestStampSaysWhatChanged(t *testing.T) {
	s := testStore(t, "home-"+id.New())
	ctx, other := store.WithTenant(context.Background(), "a-"+id.New()), store.WithTenant(context.Background(), "b-"+id.New())
	orgs := s.(store.IdentityStore)
	stamp := func(ctx context.Context, kinds ...string) string {
		t.Helper()
		x, err := s.Stamp(ctx, kinds...)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	all := []string{store.KindProcess, store.KindVersion, store.KindBinding, store.KindForm, store.KindOrg, store.KindList, store.KindListRows}
	seen := map[string]string{stamp(ctx, all...): "nothing"}
	theirs := stamp(other, all...)
	draft := func(name string) error {
		return s.PutVersion(ctx, &store.Version{ID: "v", ProcessKey: "p", No: 1, Status: store.Draft, BPMN: name})
	}
	for _, x := range []struct {
		what, kind string
		do         func() error
	}{
		{"a case type", store.KindProcess, func() error { return s.PutProcess(ctx, &store.ProcessDef{Key: "p", Name: "P"}) }},
		{"a version", store.KindVersion, func() error { return draft("one") }},
		{"a version again", store.KindVersion, func() error { return draft("two") }},
		{"twice at once", store.KindVersion, func() error {
			return s.Tx(ctx, func(tx context.Context) error {
				for _, n := range []string{"three", "four"} {
					if err := s.PutVersion(tx, &store.Version{ID: "v", ProcessKey: "p", No: 1, Status: store.Draft, BPMN: n}); err != nil {
						return err
					}
				}
				return nil
			})
		}},
		{"bindings", store.KindBinding, func() error { return s.PutBindings(ctx, "v", []store.Binding{{NodeID: "n"}}) }},
		{"a form", store.KindForm, func() error { return s.PutForm(ctx, &store.Form{Key: "f", Name: "F"}) }},
		{"an organisation", store.KindOrg, func() error { return orgs.PutOrg(ctx, &store.Organization{Code: "O", Name: "O"}) }},
		{"an organisation gone", store.KindOrg, func() error { return orgs.DeleteOrg(ctx, "O") }},
		{"a list", store.KindList, func() error { return s.PutDoc(ctx, "list", "l", map[string]any{"key": "l"}) }},
		{"its entries", store.KindListRows, func() error { return s.PutDoc(ctx, "listrows", "l", map[string]any{"rev": "1"}) }},
		{"its entries gone", store.KindListRows, func() error { return s.DeleteDoc(ctx, "listrows", "l") }},
	} {
		before, of := stamp(ctx, all...), stamp(ctx, x.kind)
		rest := []string{}
		for _, k := range all {
			if k != x.kind {
				rest = append(rest, k)
			}
		}
		not := stamp(ctx, rest...)
		if err := x.do(); err != nil {
			t.Fatalf("%s: %v", x.what, err)
		}
		now := stamp(ctx, all...)
		if was, ok := seen[now]; now == before || ok && !strings.HasSuffix(x.what, " gone") {
			t.Errorf("after %s the stamp is that of %s", x.what, was)
		}
		seen[now] = x.what
		if stamp(ctx, x.kind) == of || stamp(ctx, rest...) != not {
			t.Errorf("%s is not told by the stamp of its kind alone", x.what)
		}
		if stamp(ctx, all...) != now {
			t.Errorf("after %s the stamp changes by itself", x.what)
		}
	}
	if stamp(other, all...) != theirs {
		t.Error("what one tenant writes changes the stamp of another")
	}
	if err := s.PutUser(ctx, &store.UserProfile{ID: "u"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stamp(ctx, store.KindProcess, store.KindUser); err == nil {
		t.Error("a kind that has no stamp is answered")
	}
}
