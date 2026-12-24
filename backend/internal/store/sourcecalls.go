package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// ErrExists: something with this id is there already.
var ErrExists = errors.New("already there")

// SourceCall is a write to a system outside: what was asked, and what became
// of it. No value anybody typed stands in it.
type SourceCall struct {
	ID        string          `json:"id"` // the request, named by the page
	At        time.Time       `json:"at"`
	App       string          `json:"app"`
	Rel       int             `json:"rel"`
	Op        string          `json:"op"`
	Does      string          `json:"does"`
	Source    string          `json:"source"`
	Person    string          `json:"person"`
	Same      string          `json:"-"` // HMAC of app, operation, row and values
	State     string          `json:"state"`
	Code      string          `json:"code,omitempty"`
	Proof     json.RawMessage `json:"-"` // what the other side can be asked by
	Ref       string          `json:"ref,omitempty"`
	EndedAt   *time.Time      `json:"endedAt,omitempty"`
	LookAt    *time.Time      `json:"-"` // unknown: when the server asks again; nil = never
	SettledBy string          `json:"settledBy,omitempty"`
	SettledAs string          `json:"settledAs,omitempty"` // saved | not saved
}

type SourceCallStore interface {
	AddSourceCall(ctx context.Context, c *SourceCall) error // ErrExists when the id is taken
	// MoveSourceCall stores c only while its state is one of from; false: somebody else was first.
	MoveSourceCall(ctx context.Context, c *SourceCall, from ...string) (bool, error)
	GetSourceCall(ctx context.Context, id string) (*SourceCall, error) // ErrNotFound
	// SameSourceCall is the newest one asked since then that was saved or may have been: asked, sent,
	// done or unknown, but never one settled as "not saved". ErrNotFound when there is none.
	SameSourceCall(ctx context.Context, person, op, same string, since time.Time) (*SourceCall, error)
	// OpenSourceCalls: not ended or unknown, and not settled, the newest first.
	// source "" = every one; person "" = everybody.
	OpenSourceCalls(ctx context.Context, source, person string, before time.Time, limit int) ([]*SourceCall, error)
	// DueSourceCalls is the work of the sweeper, oldest first: asked or sent before then, and
	// unknown ones nobody settled whose LookAt has come.
	DueSourceCalls(ctx context.Context, before, now time.Time, limit int) ([]*SourceCall, error)
	// DropSourceCalls removes ended ones older than before; unknown ones nobody settled stay.
	DropSourceCalls(ctx context.Context, before time.Time) (int, error)
}

// ---- memory

const sourceCallKind = "sourcecall"

// memSourceCall is a SourceCall with every field: its own JSON leaves some out.
type memSourceCall struct {
	ID        string
	At        time.Time
	App       string
	Rel       int
	Op        string
	Does      string
	Source    string
	Person    string
	Same      string
	State     string
	Code      string
	Proof     json.RawMessage `json:",omitempty"`
	Ref       string
	EndedAt   *time.Time
	LookAt    *time.Time
	SettledBy string
	SettledAs string
}

func (m *Memory) putSourceCall(ctx context.Context, c *SourceCall) error {
	return memPut(m.at(ctx), sourceCallKind, c.ID, memSourceCall(*c))
}

func (m *Memory) AddSourceCall(ctx context.Context, c *SourceCall) error {
	return m.Tx(ctx, func(ctx context.Context) error {
		if _, err := m.GetSourceCall(ctx, c.ID); err == nil {
			return ErrExists
		}
		return m.putSourceCall(ctx, c)
	})
}

func (m *Memory) MoveSourceCall(ctx context.Context, c *SourceCall, from ...string) (moved bool, err error) {
	err = m.Tx(ctx, func(ctx context.Context) error {
		was, err := m.GetSourceCall(ctx, c.ID)
		if errors.Is(err, ErrNotFound) || err == nil && !slices.Contains(from, was.State) {
			return nil
		}
		if err == nil {
			err = m.putSourceCall(ctx, c)
		}
		moved = err == nil
		return err
	})
	return moved, err
}

func (m *Memory) GetSourceCall(ctx context.Context, id string) (*SourceCall, error) {
	c, err := memGet[memSourceCall](m.at(ctx), sourceCallKind, id)
	return (*SourceCall)(c), err
}

// sourceCalls are those that pass keep, the oldest first; limit 0 = every one.
func (m *Memory) sourceCalls(ctx context.Context, keep func(c *SourceCall) bool) []*SourceCall {
	var out []*SourceCall
	for _, x := range memList[memSourceCall](m.at(ctx), sourceCallKind) {
		if c := (*SourceCall)(x); keep(c) {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b *SourceCall) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID)) })
	return out
}

func (m *Memory) SameSourceCall(ctx context.Context, person, op, same string, since time.Time) (*SourceCall, error) {
	l := m.sourceCalls(ctx, func(c *SourceCall) bool {
		return c.Person == person && c.Op == op && c.Same == same && !c.At.Before(since) &&
			slices.Contains([]string{"asked", "sent", "done", "unknown"}, c.State) && c.SettledAs != "not saved"
	})
	if len(l) == 0 {
		return nil, ErrNotFound
	}
	return l[len(l)-1], nil
}

func openCall(c *SourceCall) bool {
	return slices.Contains([]string{"asked", "sent", "unknown"}, c.State) && c.SettledAs == ""
}

func (m *Memory) OpenSourceCalls(ctx context.Context, source, person string, before time.Time, limit int) ([]*SourceCall, error) {
	l := m.sourceCalls(ctx, func(c *SourceCall) bool {
		return openCall(c) && (source == "" || c.Source == source) && (person == "" || c.Person == person) && c.At.Before(before)
	})
	slices.Reverse(l)
	return l[:min(limit, len(l))], nil
}

func (m *Memory) DueSourceCalls(ctx context.Context, before, now time.Time, limit int) ([]*SourceCall, error) {
	l := m.sourceCalls(ctx, func(c *SourceCall) bool {
		if c.State == "unknown" {
			return openCall(c) && c.LookAt != nil && !c.LookAt.After(now)
		}
		return openCall(c) && c.At.Before(before)
	})
	return l[:min(limit, len(l))], nil
}

func (m *Memory) DropSourceCalls(ctx context.Context, before time.Time) (int, error) {
	l := m.sourceCalls(ctx, func(c *SourceCall) bool { return !openCall(c) && c.At.Before(before) })
	for _, c := range l {
		memDel(m.at(ctx), sourceCallKind, c.ID)
	}
	return len(l), nil
}

// ---- postgres

var errSourceCalls = errors.New("source calls: not in the database yet")

func (p *Postgres) AddSourceCall(ctx context.Context, c *SourceCall) error { return errSourceCalls }
func (p *Postgres) MoveSourceCall(ctx context.Context, c *SourceCall, from ...string) (bool, error) {
	return false, errSourceCalls
}
func (p *Postgres) GetSourceCall(ctx context.Context, id string) (*SourceCall, error) {
	return nil, errSourceCalls
}
func (p *Postgres) SameSourceCall(ctx context.Context, person, op, same string, since time.Time) (*SourceCall, error) {
	return nil, errSourceCalls
}
func (p *Postgres) OpenSourceCalls(ctx context.Context, source, person string, before time.Time, limit int) ([]*SourceCall, error) {
	return nil, errSourceCalls
}
func (p *Postgres) DueSourceCalls(ctx context.Context, before, now time.Time, limit int) ([]*SourceCall, error) {
	return nil, errSourceCalls
}
func (p *Postgres) DropSourceCalls(ctx context.Context, before time.Time) (int, error) {
	return 0, errSourceCalls
}
