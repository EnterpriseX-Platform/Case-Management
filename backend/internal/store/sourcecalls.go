package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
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
	// DueSourceCalls is the work of the sweeper: asked or sent before then, and unknown ones nobody
	// settled whose LookAt has come. The oldest of each system come first, then the second of each,
	// so that the many lines of one system that is down leave no other waiting.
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
	nth, seen := map[string]int{}, map[string]int{}
	for _, c := range l {
		seen[c.Source]++
		nth[c.ID] = seen[c.Source]
	}
	slices.SortStableFunc(l, func(a, b *SourceCall) int { return cmp.Compare(nth[a.ID], nth[b.ID]) })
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

const sourceCallCols = `id, at, app, rel, op, does, source, person, same, state, code, proof, ref, ended_at, look_at, settled_by, settled_as`

func readSourceCall(row pgx.CollectableRow) (*SourceCall, error) {
	var c SourceCall
	var proof []byte
	err := row.Scan(&c.ID, &c.At, &c.App, &c.Rel, &c.Op, &c.Does, &c.Source, &c.Person, &c.Same, &c.State, &c.Code, &proof,
		&c.Ref, &c.EndedAt, &c.LookAt, &c.SettledBy, &c.SettledAs)
	c.Proof, c.At = proof, c.At.UTC()
	for _, t := range []*time.Time{c.EndedAt, c.LookAt} {
		if t != nil {
			*t = t.UTC()
		}
	}
	return &c, err
}

func (p *Postgres) sourceCalls(ctx context.Context, rest string, args ...any) ([]*SourceCall, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT `+sourceCallCols+` FROM cm_source_call WHERE tenant_id=$1 AND `+rest, append([]any{p.tenant(ctx)}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, readSourceCall)
}

func (p *Postgres) sourceCall(ctx context.Context, rest string, args ...any) (*SourceCall, error) {
	l, err := p.sourceCalls(ctx, rest+` LIMIT 1`, args...)
	if err == nil && len(l) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return l[0], nil
}

// proofArg is the proof for a jsonb column; none is NULL.
func proofArg(p json.RawMessage) any {
	if len(p) == 0 {
		return nil
	}
	return string(p)
}

func (p *Postgres) AddSourceCall(ctx context.Context, c *SourceCall) error {
	t, err := p.q(ctx).Exec(ctx, `INSERT INTO cm_source_call(tenant_id, `+sourceCallCols+`)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14,$15,$16,$17,$18) ON CONFLICT (tenant_id,id) DO NOTHING`,
		p.tenant(ctx), c.ID, c.At, c.App, c.Rel, c.Op, c.Does, c.Source, c.Person, c.Same, c.State, c.Code, proofArg(c.Proof),
		c.Ref, c.EndedAt, c.LookAt, c.SettledBy, c.SettledAs)
	if err == nil && t.RowsAffected() == 0 {
		return ErrExists
	}
	return err
}

func (p *Postgres) MoveSourceCall(ctx context.Context, c *SourceCall, from ...string) (bool, error) {
	t, err := p.q(ctx).Exec(ctx, `UPDATE cm_source_call SET at=$3, app=$4, rel=$5, op=$6, does=$7, source=$8, person=$9, same=$10, state=$11,
		code=$12, proof=$13::jsonb, ref=$14, ended_at=$15, look_at=$16, settled_by=$17, settled_as=$18
		WHERE tenant_id=$1 AND id=$2 AND state = ANY($19)`,
		p.tenant(ctx), c.ID, c.At, c.App, c.Rel, c.Op, c.Does, c.Source, c.Person, c.Same, c.State, c.Code, proofArg(c.Proof),
		c.Ref, c.EndedAt, c.LookAt, c.SettledBy, c.SettledAs, from)
	return err == nil && t.RowsAffected() > 0, err
}

func (p *Postgres) GetSourceCall(ctx context.Context, id string) (*SourceCall, error) {
	return p.sourceCall(ctx, `id=$2`, id)
}

func (p *Postgres) SameSourceCall(ctx context.Context, person, op, same string, since time.Time) (*SourceCall, error) {
	return p.sourceCall(ctx, `person=$2 AND op=$3 AND same=$4 AND at >= $5 AND state IN ('asked','sent','done','unknown') AND settled_as <> 'not saved'
		ORDER BY at DESC, id DESC`, person, op, same, since)
}

func (p *Postgres) OpenSourceCalls(ctx context.Context, source, person string, before time.Time, limit int) ([]*SourceCall, error) {
	return p.sourceCalls(ctx, `state IN ('asked','sent','unknown') AND settled_as='' AND at < $2 AND ($3::text='' OR source=$3) AND ($4::text='' OR person=$4)
		ORDER BY at DESC, id DESC LIMIT $5`, before, source, person, limit)
}

func (p *Postgres) DueSourceCalls(ctx context.Context, before, now time.Time, limit int) ([]*SourceCall, error) {
	return p.sourceCalls(ctx, `state IN ('asked','sent','unknown') AND settled_as='' AND
		(state IN ('asked','sent') AND at < $2 OR state='unknown' AND look_at <= $3)
		ORDER BY row_number() OVER (PARTITION BY source ORDER BY at, id), at, id LIMIT $4`, before, now, limit)
}

func (p *Postgres) DropSourceCalls(ctx context.Context, before time.Time) (int, error) {
	t, err := p.q(ctx).Exec(ctx, `DELETE FROM cm_source_call WHERE tenant_id=$1 AND at < $2 AND NOT (state IN ('asked','sent','unknown') AND settled_as='')`,
		p.tenant(ctx), before)
	return int(t.RowsAffected()), err
}
