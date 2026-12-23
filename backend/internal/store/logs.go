package store

import (
	"context"
	"encoding/json"
	"sort"
	"time"
)

// LogLine is one entry of the event log. Labels are the indexed keys
// (chosen in the data source settings); the line holds everything else.
type LogLine struct {
	At     time.Time         `json:"at"`
	Labels map[string]string `json:"labels"`
	Line   string            `json:"line"`
}

// LogFilter selects lines in [From, To]. Eq labels must match exactly (the
// store narrows with them; other matchers run in the query engine).
type LogFilter struct {
	From, To time.Time
	Eq       map[string]string
	Limit    int
	Asc      bool
}

type LogStore interface {
	AddLogs(ctx context.Context, ls []*LogLine) error
	QueryLogs(ctx context.Context, f LogFilter) ([]*LogLine, error)
	// LogLabels counts lines per label value in the range (sampled to limit lines).
	LogLabels(ctx context.Context, from, to time.Time, limit int) (map[string]map[string]int, error)
	PruneLogs(ctx context.Context, before time.Time) (int, error)
}

func eqMatch(l map[string]string, eq map[string]string) bool {
	for k, v := range eq {
		if l[k] != v {
			return false
		}
	}
	return true
}

// ---- memory

func (m *Memory) AddLogs(ctx context.Context, ls []*LogLine) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range ls {
		c := *l
		m.logs = append(m.logs, &c)
	}
	return nil
}

func (m *Memory) QueryLogs(ctx context.Context, f LogFilter) ([]*LogLine, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []*LogLine{}
	for _, l := range m.logs {
		if l.At.Before(f.From) || l.At.After(f.To) || !eqMatch(l.Labels, f.Eq) {
			continue
		}
		c := *l
		out = append(out, &c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if f.Asc {
			return out[i].At.Before(out[j].At)
		}
		return out[i].At.After(out[j].At)
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (m *Memory) LogLabels(ctx context.Context, from, to time.Time, limit int) (map[string]map[string]int, error) {
	m = m.at(ctx)
	ls, _ := m.QueryLogs(ctx, LogFilter{From: from, To: to, Limit: limit})
	return countLabels(ls), nil
}

func (m *Memory) PruneLogs(ctx context.Context, before time.Time) (int, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	keep, n := m.logs[:0], 0
	for _, l := range m.logs {
		if l.At.Before(before) {
			n++
			continue
		}
		keep = append(keep, l)
	}
	m.logs = keep
	return n, nil
}

func countLabels(ls []*LogLine) map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, l := range ls {
		for k, v := range l.Labels {
			if out[k] == nil {
				out[k] = map[string]int{}
			}
			out[k][v]++
		}
	}
	return out
}

// ---- postgres

func (p *Postgres) AddLogs(ctx context.Context, ls []*LogLine) error {
	for _, l := range ls {
		b, _ := json.Marshal(l.Labels)
		if err := p.exec(ctx, `INSERT INTO cm_log(tenant_id,at,labels,line) VALUES($1,$2,$3,$4)`, p.tenant(ctx), l.At, b, l.Line); err != nil {
			return err
		}
	}
	return nil
}

func (p *Postgres) QueryLogs(ctx context.Context, f LogFilter) ([]*LogLine, error) {
	eq := f.Eq
	if eq == nil {
		eq = map[string]string{}
	}
	b, _ := json.Marshal(eq)
	order := "DESC"
	if f.Asc {
		order = "ASC"
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 1 << 30
	}
	rows, err := p.q(ctx).Query(ctx, `SELECT at, labels, line FROM cm_log WHERE tenant_id=$1 AND at BETWEEN $2 AND $3 AND labels @> $4::jsonb
		ORDER BY at `+order+` LIMIT $5`, p.tenant(ctx), f.From, f.To, b, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*LogLine{}
	for rows.Next() {
		l := &LogLine{}
		var raw []byte
		if err := rows.Scan(&l.At, &raw, &l.Line); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &l.Labels)
		out = append(out, l)
	}
	return out, rows.Err()
}

func (p *Postgres) LogLabels(ctx context.Context, from, to time.Time, limit int) (map[string]map[string]int, error) {
	ls, err := p.QueryLogs(ctx, LogFilter{From: from, To: to, Limit: limit})
	return countLabels(ls), err
}

func (p *Postgres) PruneLogs(ctx context.Context, before time.Time) (int, error) {
	t, err := p.q(ctx).Exec(ctx, `DELETE FROM cm_log WHERE tenant_id=$1 AND at < $2`, p.tenant(ctx), before)
	if err != nil {
		return 0, err
	}
	return int(t.RowsAffected()), nil
}
