package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// TrafficUse is the use of one address of the service by one person from one
// place, within some seconds.
type TrafficUse struct {
	At     time.Time `json:"at"`
	Last   time.Time `json:"last"`
	Count  int       `json:"n"`
	User   string    `json:"user,omitempty"` // empty: nobody was signed in
	IP     string    `json:"ip"`
	Method string    `json:"m"`
	Path   string    `json:"p"` // without what stands after "?"
	Status int       `json:"s"`
	App    string    `json:"app,omitempty"`
	Agent  string    `json:"ua,omitempty"`
}

// TrafficBatch is what was written together, as one link of a chain.
type TrafficBatch struct {
	No       int64
	From, To time.Time
	KeyID    string
	Prev     string
	Hash     string
	Data     string // the uses, as JSON; the hash is over this text
}

type TrafficQuery struct {
	From, To time.Time // both are needed; To is not included
	User, IP string
	Limit    int
}

func (q TrafficQuery) match(u *TrafficUse) bool {
	return !u.Last.Before(q.From) && u.At.Before(q.To) && (q.User == "" || u.User == q.User) && (q.IP == "" || u.IP == q.IP)
}

// TrafficLog keeps computer traffic data. Nothing here changes a batch.
type TrafficLog interface {
	AddTraffic(ctx context.Context, b *TrafficBatch) error
	LastTraffic(ctx context.Context) (*TrafficBatch, error) // nil when there is none; without its data
	WalkTraffic(ctx context.Context, after int64, limit int) ([]*TrafficBatch, error)
	SearchTraffic(ctx context.Context, q TrafficQuery) ([]*TrafficUse, error) // the newest first
	// DropTraffic removes the oldest batches; none younger than 90 days.
	DropTraffic(ctx context.Context, before time.Time) (int, error)
}

func (m *Memory) AddTraffic(ctx context.Context, b *TrafficBatch) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := len(m.traffic); n > 0 && m.traffic[n-1].No >= b.No {
		return fmt.Errorf("traffic batch %d is there already", b.No)
	}
	c := *b
	m.traffic = append(m.traffic, &c)
	return nil
}

func (m *Memory) LastTraffic(ctx context.Context) (*TrafficBatch, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.traffic) == 0 {
		return nil, nil
	}
	c := *m.traffic[len(m.traffic)-1]
	return &c, nil
}

func (m *Memory) WalkTraffic(ctx context.Context, after int64, limit int) ([]*TrafficBatch, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*TrafficBatch
	for _, b := range m.traffic {
		if b.No > after && len(out) < limit {
			c := *b
			out = append(out, &c)
		}
	}
	return out, nil
}

func (m *Memory) SearchTraffic(ctx context.Context, q TrafficQuery) ([]*TrafficUse, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*TrafficUse
	for _, b := range m.traffic {
		var us []*TrafficUse
		if err := json.Unmarshal([]byte(b.Data), &us); err != nil {
			return nil, err
		}
		for _, u := range us {
			if q.match(u) {
				out = append(out, u)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b *TrafficUse) int { return b.At.Compare(a.At) })
	return out[:min(len(out), q.Limit)], nil
}

func (m *Memory) DropTraffic(ctx context.Context, before time.Time) (int, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if least := time.Now().AddDate(0, 0, -90); before.After(least) {
		before = least
	}
	n := 0
	for n < len(m.traffic)-1 && m.traffic[n].To.Before(before) {
		n++
	}
	m.traffic = slices.Clone(m.traffic[n:])
	return n, nil
}

// ---- Postgres

func (p *Postgres) AddTraffic(ctx context.Context, b *TrafficBatch) error {
	return p.exec(ctx, `INSERT INTO cm_traffic(tenant_id,no,from_at,to_at,key_id,prev,hash,data) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		p.tenant(ctx), b.No, b.From, b.To, b.KeyID, b.Prev, b.Hash, b.Data)
}

func (p *Postgres) traffic(ctx context.Context, data, rest string, args ...any) ([]*TrafficBatch, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT no,from_at,to_at,key_id,prev,hash,`+data+` FROM cm_traffic WHERE tenant_id=$1 `+rest, append([]any{p.tenant(ctx)}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*TrafficBatch
	for rows.Next() {
		b := &TrafficBatch{}
		if err := rows.Scan(&b.No, &b.From, &b.To, &b.KeyID, &b.Prev, &b.Hash, &b.Data); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (p *Postgres) LastTraffic(ctx context.Context) (*TrafficBatch, error) {
	l, err := p.traffic(ctx, `''`, `ORDER BY no DESC LIMIT 1`)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return l[0], nil
}

func (p *Postgres) WalkTraffic(ctx context.Context, after int64, limit int) ([]*TrafficBatch, error) {
	return p.traffic(ctx, `data`, `AND no>$2 ORDER BY no LIMIT $3`, after, limit)
}

func (p *Postgres) SearchTraffic(ctx context.Context, q TrafficQuery) ([]*TrafficUse, error) {
	args := []any{p.tenant(ctx), q.From, q.To}
	sql := `SELECT u FROM cm_traffic t, jsonb_array_elements(t.data::jsonb) u WHERE t.tenant_id=$1 AND t.to_at>=$2 AND t.from_at<$3
		AND (u->>'last')::timestamptz>=$2 AND (u->>'at')::timestamptz<$3`
	for _, x := range [][2]string{{"user", q.User}, {"ip", q.IP}} {
		if x[1] != "" {
			args = append(args, x[1])
			sql += fmt.Sprintf(` AND u->>'%s'=$%d`, x[0], len(args))
		}
	}
	args = append(args, q.Limit)
	rows, err := p.q(ctx).Query(ctx, sql+fmt.Sprintf(` ORDER BY (u->>'at')::timestamptz DESC LIMIT $%d`, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*TrafficUse
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		u := &TrafficUse{}
		if err := json.Unmarshal(raw, u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (p *Postgres) DropTraffic(ctx context.Context, before time.Time) (int, error) {
	var n int
	err := p.q(ctx).QueryRow(ctx, `SELECT cm_traffic_drop($1,$2)`, p.tenant(ctx), before).Scan(&n)
	return n, err
}
