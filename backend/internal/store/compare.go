package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// FieldValue is one answer of one case, with what a comparison needs beside it.
type FieldValue struct {
	CaseID       string
	Organization string
	Year         int // fiscal year, else the year it was opened
	Value        string
	CreatedAt    time.Time
}

// Comparer lists the answers to one question over all cases of a case type,
// newest first: not those of trials, cancelled or erased cases. Closed cases
// in the archive count too.
type Comparer interface {
	FieldValues(ctx context.Context, processKey, field string, limit int) ([]FieldValue, error)
}

func (m *Memory) FieldValues(ctx context.Context, processKey, field string, limit int) ([]FieldValue, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []FieldValue
	for _, c := range m.cases {
		if c.ProcessKey != processKey || c.Test || c.Erased != nil || c.Status == "cancelled" || c.Instance == nil {
			continue
		}
		v, _ := c.Instance.Vars[field].(string)
		if strings.TrimSpace(v) == "" {
			continue
		}
		x := FieldValue{CaseID: c.ID, Organization: c.Organization, Year: c.FiscalYear, Value: v, CreatedAt: c.CreatedAt}
		if x.Year == 0 {
			x.Year = c.CreatedAt.Year()
		}
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (p *Postgres) FieldValues(ctx context.Context, processKey, field string, limit int) ([]FieldValue, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT id, COALESCE(data->>'organization',''), COALESCE((data->>'fiscalYear')::int, extract(year from created_at)::int), v, created_at FROM (
		SELECT id, data, created_at, data->'instance'->'vars'->>$3 AS v FROM `+allCases+`
		WHERE tenant_id=$1 AND process_key=$2 AND status<>'cancelled' AND data->>'test' IS NULL AND data->'erased' IS NULL) x
		WHERE v <> '' ORDER BY created_at DESC LIMIT $4`, p.tenant(ctx), processKey, field, limit)
	if err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}
	defer rows.Close()
	var out []FieldValue
	for rows.Next() {
		var x FieldValue
		if err := rows.Scan(&x.CaseID, &x.Organization, &x.Year, &x.Value, &x.CreatedAt); err != nil {
			return nil, err
		}
		if strings.TrimSpace(x.Value) != "" {
			out = append(out, x)
		}
	}
	return out, rows.Err()
}
