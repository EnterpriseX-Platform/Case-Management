package app

// A session ends when nobody uses the page. Pages ask for news by themselves;
// such a call says so and does not keep the session alive.

import (
	"context"
	"time"
)

type idleKey struct{}

// WithIdle marks a call the page made by itself, with nobody at it.
func WithIdle(ctx context.Context) context.Context { return context.WithValue(ctx, idleKey{}, true) }

func idleCall(ctx context.Context) bool { return ctx.Value(idleKey{}) != nil }

// SessionLeft is how long a session still lives when nothing more is done.
type SessionLeft struct {
	Left  int  `json:"left"`  // seconds
	Idle  int  `json:"idle"`  // seconds without use until it ends
	Final bool `json:"final"` // its longest time is over then: using it does not help
}

// SessionLeft is nil for who did not sign in here.
func (s *Service) SessionLeft(ctx context.Context, tok string) *SessionLeft {
	c, ok := s.parseToken(tok)
	if !ok || c.Sid == "" {
		return nil
	}
	ss, err := s.S.GetSession(ctx, c.Sid)
	if err != nil {
		return nil
	}
	idle := time.Duration(s.SecuritySettings(ctx).IdleMinutes) * time.Minute
	x := &SessionLeft{Idle: int(idle / time.Second)}
	end := ss.LastActive.Add(idle)
	if x.Final = ss.Expires.Before(end); x.Final {
		end = ss.Expires
	}
	x.Left = max(0, int(end.Sub(s.Now())/time.Second))
	return x
}
