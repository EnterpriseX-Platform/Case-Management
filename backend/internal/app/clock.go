package app

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// clockSlack is how far a clock may be off without a word: less than any
// deadline or lease is about.
const clockSlack = time.Second

// FollowClock lets this server go by the clock of the database, as all others
// do: one whose own clock is minutes ahead takes calls from a server that is
// still making them, and lets deadlines come too early. Call it once, before
// anything runs; what comes back looks at the clock again.
func (s *Service) FollowClock(ctx context.Context) (look func(ctx context.Context)) {
	db, ok := s.S.(store.Clock)
	if !ok {
		return func(context.Context) {}
	}
	var off atomic.Int64
	now := func() time.Time { return time.Now().Add(time.Duration(off.Load())) }
	s.Now, s.E.Now = now, now
	look = func(ctx context.Context) {
		before := time.Now()
		at, err := db.DatabaseTime(ctx)
		took := time.Since(before)
		if err != nil || took > clockSlack { // too slow to say anything: as it was
			return
		}
		by := at.Sub(before.Add(took / 2))
		if by.Abs() <= clockSlack {
			by = 0
		}
		if was := time.Duration(off.Swap(int64(by))); (by - was).Abs() > 5*clockSlack {
			slog.WarnContext(ctx, "the clock of this server differs from that of the database, which counts", "by", by.Round(time.Second).String())
		}
	}
	look(ctx)
	return look
}
