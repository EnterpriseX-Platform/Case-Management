package app_test

import (
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Two people of one name are told apart by their organisation, or by their
// address when it is the same; whoever has a name alone gets no word.
func TestSameNames(t *testing.T) {
	st := newStore(t)
	ctx := store.WithTenant(t.Context(), "alpha")
	s := app.New(st, nil, []byte("x"))
	if err := st.PutOrg(ctx, &store.Organization{Code: "0101", Name: "กรมการปกครอง", Active: true}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []store.UserProfile{
		{ID: "a@x.test", Name: "สมชาย  ใจดี", Active: true, Organization: "0101"},
		{ID: "b@x.test", Name: "สมชาย ใจดี", Active: true},
		{ID: "u-3", Name: "สมชาย ใจดี", Email: "c@x.test", Active: true},
		{ID: "d@x.test", Name: "สมชาย ใจดี"}, // left
		{ID: "e@x.test", Name: "สมหญิง", Active: true, Organization: "0101"},
	} {
		if err := st.PutUser(ctx, &u); err != nil {
			t.Fatal(err)
		}
	}
	us, err := st.ListUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := s.SameNames(ctx, us)
	if len(got) != 3 || got["a@x.test"] != "กรมการปกครอง" || got["b@x.test"] != "b@x.test" || got["u-3"] != "c@x.test" {
		t.Fatalf("%v", got)
	}
}
