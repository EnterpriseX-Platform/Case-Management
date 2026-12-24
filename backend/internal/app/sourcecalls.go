package app

// Writes to systems outside after they were asked for: what became of those
// whose end nobody saw, and what a person says who looked over there.

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	callAge    = 2 * time.Minute // older than this, nobody works on a write any more
	sweepTime  = 20 * time.Second
	sweepLines = 200
	sweepAsks  = 20
)

// openCalls are the writes without a certain end, the newest first.
func (s *Service) openCalls(ctx context.Context, source, person string, before time.Time) ([]*store.SourceCall, error) {
	return s.S.OpenSourceCalls(ctx, source, person, before, 200)
}

// nextLook is when the server asks again about a write: after 1, 5 and 30
// minutes, then every hour for a day. nil = never, where nothing can be asked.
func nextLook(c *store.SourceCall, now time.Time) *time.Time {
	if len(c.Proof) == 0 || c.EndedAt == nil {
		return nil
	}
	for _, d := range []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute} {
		if at := c.EndedAt.Add(d); at.After(now) {
			return &at
		}
	}
	at := now.Add(time.Hour)
	if at.Sub(*c.EndedAt) > 24*time.Hour {
		return nil
	}
	return &at
}

// moveCall stores a line that is still as it was read, and says whether it
// went to another state.
func (s *Service) moveCall(ctx context.Context, c *store.SourceCall, from string) (moved bool, err error) {
	err = s.tx(engine.WithApp(ctx, c.App), func(ctx context.Context) error {
		moved = false
		if err := s.S.Lock(ctx, "sourcecall line "+c.ID); err != nil {
			return err
		}
		was, err := s.S.GetSourceCall(ctx, c.ID)
		if err != nil || was.State != from || was.SettledAs != "" {
			return err
		}
		if c.State != from {
			if err := s.audit(ctx, SystemActor("sources"), "source."+c.State, "source", c.Source,
				map[string]any{"request": c.ID, "op": c.Op, "code": c.Code, "reference": c.Ref}); err != nil {
				return err
			}
		}
		ok, err := s.S.MoveSourceCall(ctx, c, from)
		if err == nil && !ok {
			return store.ErrStale // the one who sent it ended it just now: look again
		}
		moved = ok && c.State != from
		return err
	})
	return moved, err
}

// askFate asks the other side what became of a write and ends its line when it
// says so. well = it could be asked.
func (s *Service) askFate(ctx context.Context, c *store.SourceCall) (moved, well bool, err error) {
	src, err := s.oneSource(ctx, c.Source)
	if err != nil && !isNotFound(err) {
		return false, false, err
	}
	fate := connect.CannotSay
	well = true
	if src != nil && !src.Off && len(c.Proof) > 0 {
		err = s.outside(ctx, src, "settle", seconds(src.Limits.filled().ReadSeconds), false, func(ctx context.Context, d connect.Driver, l *connect.Link) (err error) {
			fate, err = d.Settle(ctx, l, c.Proof)
			return err
		})
		var h *halt
		if err != nil && !errors.As(err, &h) {
			return false, false, err
		}
		if well = err == nil; !well {
			fate = connect.CannotSay
		}
	}
	from, now := c.State, s.Now().UTC()
	switch fate {
	case connect.Saved:
		c.State, c.Code, c.LookAt, c.EndedAt = "done", "done", nil, &now
	case connect.NotSaved:
		c.State, c.Code, c.LookAt, c.EndedAt = "failed", "notsaved", nil, &now
	default:
		if from != "unknown" {
			c.State, c.Code, c.EndedAt = "unknown", "unknown", &now
		}
		c.LookAt = nextLook(c, now)
	}
	moved, err = s.moveCall(ctx, c, from)
	return moved, well, err
}

// RunSourceCalls follows up writes to other systems whose end is not known. It
// returns how many lines it moved to another state, not those it only asked about.
func (s *Service) RunSourceCalls(ctx context.Context) (int, error) {
	if rest, err := s.resting(ctx); rest {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, sweepTime)
	defer cancel()
	now := s.Now().UTC()
	l, err := s.S.DueSourceCalls(ctx, now.Add(-callAge), now, sweepLines)
	if err != nil {
		return 0, err
	}
	moved, asks, ill, bad := 0, 0, map[string]bool{}, []error{}
	for _, c := range l {
		if ctx.Err() != nil {
			break
		}
		var ok bool
		var err error
		if c.State == "asked" { // it was never sent
			c.State, c.Code, c.EndedAt = "failed", "notsaved", &now
			ok, err = s.moveCall(ctx, c, "asked")
		} else {
			if len(c.Proof) > 0 {
				if ill[c.Source] || asks >= sweepAsks {
					continue
				}
				asks++
			}
			var well bool
			ok, well, err = s.askFate(ctx, c)
			ill[c.Source] = ill[c.Source] || !well
		}
		if err != nil && ctx.Err() == nil { // one line holds up no other
			bad = append(bad, err)
		}
		if ok {
			moved++
		}
	}
	return moved, errors.Join(bad...)
}

// RunSourceCallRetention removes the lines of writes that ended long ago. What
// was done stays in the audit trail.
func (s *Service) RunSourceCallRetention(ctx context.Context) (int, error) {
	days, _ := strconv.Atoi(os.Getenv("CM_SOURCE_KEEP_DAYS"))
	if days <= 0 {
		days = 90
	}
	return s.S.DropSourceCalls(ctx, s.Now().AddDate(0, 0, -days))
}

// ---- a person who looked over there

// OutsideCall is a write with the name of who sent it.
type OutsideCall struct {
	store.SourceCall
	Name string `json:"name"`
}

// OpenOutsideCalls are the writes without a certain end, for administrators.
func (s *Service) OpenOutsideCalls(ctx context.Context, by Actor, source string) ([]OutsideCall, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	l, err := s.openCalls(ctx, source, "", s.Now().Add(-callAge))
	if err != nil {
		return nil, err
	}
	out := make([]OutsideCall, 0, len(l))
	for _, c := range l {
		out = append(out, OutsideCall{*c, s.nameOf(ctx, c.Person)})
	}
	return out, nil
}

func (s *Service) SettleOutsideCall(ctx context.Context, by Actor, request string, saved bool, note string) (*OutsideCall, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	c, err := s.settle(ctx, by, request, saved, note)
	if err != nil {
		return nil, err
	}
	return &OutsideCall{*c, s.nameOf(ctx, c.Person)}, nil
}

// settle writes down the word of a person. It changes nothing over there.
func (s *Service) settle(ctx context.Context, by Actor, request string, saved bool, note string) (*store.SourceCall, error) {
	var out *store.SourceCall
	err := s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "sourcecall line "+request); err != nil {
			return err
		}
		c, err := s.S.GetSourceCall(ctx, request)
		if err != nil {
			return err
		}
		if c.State == "asked" || c.State == "sent" {
			return conflict("this is still being sent")
		}
		if c.State != "unknown" || c.SettledAs != "" {
			return conflict("this is settled already")
		}
		c.SettledBy, c.SettledAs, c.LookAt = by.ID, "not saved", nil
		if saved {
			c.SettledAs = "saved"
		}
		if err := s.audit(engine.WithApp(ctx, c.App), by, "source.settle", "source", c.Source,
			map[string]any{"request": c.ID, "op": c.Op, "saved": saved, "note": strings.TrimSpace(note)}); err != nil {
			return err
		}
		if ok, err := s.S.MoveSourceCall(ctx, c, "unknown"); err != nil {
			return err
		} else if !ok {
			return conflict("this is settled already")
		}
		out = c
		return nil
	})
	return out, err
}
