package app_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Ended sign-ins go, of the organisation and of the provider that serves all;
// everything still in use stays, also what belongs to another organisation.
func TestSignInRetention(t *testing.T) {
	st := newStore(t)
	s := app.New(st, nil, []byte("secret"))
	now := time.Now()
	s.Now = func() time.Time { return now }
	ps := st.(store.IdPDocs)
	home := context.Background()
	platform := store.WithTenant(home, store.PlatformTenant)
	other := store.WithTenant(home, "other")
	id := func(k string) string { return fmt.Sprintf("%s-%d", k, now.UnixNano()) }
	old, soon := now.Add(-25*time.Hour), now.Add(time.Hour)
	for _, ctx := range []context.Context{home, platform, other} {
		for _, k := range []string{"req", "code", "session"} {
			_ = ps.PutIdP(ctx, k, id("old"), map[string]any{"exp": old.Unix()})
			_ = ps.PutIdP(ctx, k, id("late"), map[string]any{"exp": now.Add(-time.Hour).Unix()})
			_ = ps.PutIdP(ctx, k, id("live"), map[string]any{"exp": soon.Unix()})
		}
		_ = ps.PutIdP(ctx, "sid", id("s-old"), map[string]string{"cookie": id("old")})
		_ = ps.PutIdP(ctx, "sid", id("s-live"), map[string]string{"cookie": id("live")})
		_ = ps.PutIdP(ctx, "key", id("signing"), map[string]string{"pem": "x"})
	}
	ids := st.(store.IdentityStore)
	_ = ids.PutSession(home, &store.Session{ID: "old", User: "u", Expires: old})
	_ = ids.PutSession(home, &store.Session{ID: "live", User: "u", Expires: soon})
	_ = ids.PutSession(home, &store.Session{ID: "none", User: "u"})

	n, err := s.RunSignInRetention(home)
	if err != nil || n < 9 { // tests of one database share the platform's records
		t.Fatalf("removed %d, %v; want at least 9", n, err)
	}
	has := func(ctx context.Context, kind, key string) bool {
		var v map[string]any
		return ps.GetIdP(ctx, kind, id(key), &v) == nil
	}
	for _, k := range []string{"req", "code", "session"} {
		for _, ctx := range []context.Context{home, platform} {
			if has(ctx, k, "old") || !has(ctx, k, "late") || !has(ctx, k, "live") {
				t.Fatalf("%s: wrong records left", k)
			}
		}
		if !has(other, k, "old") {
			t.Fatalf("%s: another organisation's record was removed", k)
		}
	}
	if has(home, "sid", "s-old") || !has(home, "sid", "s-live") || !has(platform, "key", "signing") {
		t.Fatal("wrong sid or key records left")
	}
	if _, err := ids.GetSession(home, "old"); err == nil {
		t.Fatal("an ended session stayed")
	}
	for _, id := range []string{"live", "none"} {
		if _, err := ids.GetSession(home, id); err != nil {
			t.Fatalf("session %s: %v", id, err)
		}
	}
}
