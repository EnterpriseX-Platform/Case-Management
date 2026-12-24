package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestInTx(t *testing.T) {
	s := testStore(t, "t-"+id.New())
	ctx := context.Background()
	if store.InTx(ctx) || store.InTx(store.WithTenant(ctx, "x")) {
		t.Fatal("a transaction is open before there was one")
	}
	if err := s.Tx(ctx, func(ctx context.Context) error {
		if !store.InTx(store.WithTenant(ctx, "x")) {
			t.Error("the transaction is not seen")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSourceCalls(t *testing.T) {
	s, ctx := testStore(t, "t-"+id.New()), context.Background()
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	add := func(id, person string, ago time.Duration) *store.SourceCall {
		t.Helper()
		c := &store.SourceCall{ID: id, At: now.Add(-ago), App: "desk", Rel: 1, Op: "loans.add", Does: "add", Source: "s1", Person: person, Same: "x", State: "asked"}
		if err := s.AddSourceCall(ctx, c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	move := func(c *store.SourceCall, to string, from ...string) bool {
		t.Helper()
		n := *c
		n.State = to
		ok, err := s.MoveSourceCall(ctx, &n, from...)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	ids := func(l []*store.SourceCall, err error) (out []string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range l {
			out = append(out, c.ID)
		}
		return out
	}
	a, b, c := add("a", "ann", 3*time.Hour), add("b", "ann", 2*time.Hour), add("c", "bob", time.Hour)
	if err := s.AddSourceCall(ctx, a); !errors.Is(err, store.ErrExists) {
		t.Fatalf("the same request twice: %v", err)
	}
	if _, err := s.GetSourceCall(ctx, "z"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	if move(a, "done", "sent") || !move(a, "sent", "asked") || move(a, "sent", "asked") {
		t.Fatal("two could move the same line")
	}
	due := now.Add(-time.Minute)
	b.Proof, b.LookAt = json.RawMessage(`{"n":1}`), &due
	if !move(b, "unknown", "asked") {
		t.Fatal("not moved")
	}
	if x, err := s.GetSourceCall(ctx, "b"); err != nil || strings.ReplaceAll(string(x.Proof), " ", "") != `{"n":1}` || x.Same != "x" || x.LookAt == nil || !x.LookAt.Equal(due) {
		t.Fatalf("%+v %v", x, err)
	}

	if l := ids(s.OpenSourceCalls(ctx, "", "", now, 9)); !slices.Equal(l, []string{"c", "b", "a"}) {
		t.Errorf("open: %v", l)
	}
	if l := ids(s.OpenSourceCalls(ctx, "s1", "ann", now, 1)); !slices.Equal(l, []string{"b"}) {
		t.Errorf("open of ann: %v", l)
	}
	if l := ids(s.OpenSourceCalls(ctx, "s2", "", now, 9)); l != nil {
		t.Errorf("open in another system: %v", l)
	}
	if l := ids(s.DueSourceCalls(ctx, now.Add(-90*time.Minute), now, 9)); !slices.Equal(l, []string{"a", "b"}) {
		t.Errorf("due: %v", l)
	}
	if l := ids(s.DueSourceCalls(ctx, now.Add(-90*time.Minute), due.Add(-time.Second), 9)); !slices.Equal(l, []string{"a"}) {
		t.Errorf("due before its time: %v", l)
	}

	// one system with many lines leaves no other waiting
	for i, source := range []string{"s1", "s1", "s2", "s1", "s3"} {
		x := &store.SourceCall{ID: "q" + string(rune('1'+i)), At: now.Add(time.Duration(i)*time.Minute - 5*time.Hour), App: "desk", Rel: 1, Op: "loans.change", Does: "change",
			Source: source, Person: "eve", Same: "y", State: "asked"}
		if err := s.AddSourceCall(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	if l := ids(s.DueSourceCalls(ctx, now.Add(-4*time.Hour), due.Add(-time.Second), 4)); !slices.Equal(l, []string{"q1", "q3", "q5", "q2"}) {
		t.Errorf("due of three systems: %v", l)
	}
	for _, x := range []string{"q1", "q2", "q3", "q4", "q5"} {
		c, err := s.GetSourceCall(ctx, x)
		if err != nil || !move(c, "done", "asked") {
			t.Fatal(x, err)
		}
	}

	same := func(want string) {
		t.Helper()
		x, err := s.SameSourceCall(ctx, "ann", "loans.add", "x", now.Add(-150*time.Minute))
		if want == "" && !errors.Is(err, store.ErrNotFound) || want != "" && (err != nil || x.ID != want) {
			t.Errorf("the same: %+v %v, not %q", x, err, want)
		}
	}
	same("b")
	b.State, b.SettledAs, b.SettledBy = "unknown", "not saved", "ann"
	if ok, err := s.MoveSourceCall(ctx, b, "unknown"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	same("")

	if !move(c, "refused", "asked") {
		t.Fatal("not moved")
	}
	if n, err := s.DropSourceCalls(ctx, now.Add(-30*time.Minute)); n != 7 || err != nil {
		t.Errorf("%d dropped, %v", n, err)
	}
	if l := ids(s.OpenSourceCalls(ctx, "", "", now, 9)); !slices.Equal(l, []string{"a"}) {
		t.Errorf("left: %v", l)
	}
	if l := ids(s.OpenSourceCalls(store.WithTenant(ctx, "other"), "", "", now, 9)); l != nil {
		t.Errorf("another organisation sees %v", l)
	}
}
