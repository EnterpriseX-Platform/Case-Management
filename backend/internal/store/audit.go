package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Audit is one entry of the audit trail.
type Audit struct {
	Seq    int64          `json:"seq,omitempty"` // its place, given by the store
	At     time.Time      `json:"at"`
	Actor  string         `json:"actor"`
	Action string         `json:"action"`
	Entity string         `json:"entity"`
	Ref    string         `json:"ref"`
	App    string         `json:"app,omitempty"`
	Rel    int            `json:"rel,omitempty"` // release of the app that was open
	IP     string         `json:"ip,omitempty"`
	Denied bool           `json:"denied,omitempty"` // tried, not allowed
	Data   map[string]any `json:"data,omitempty"`
}

// AuditQuery finds entries, the newest first.
type AuditQuery struct {
	From, To time.Time // To is not included
	Actor    string
	Action   string // exact, or the beginning when it ends with "."
	Entity   string
	Ref      string
	Apps     []string // of any of these apps
	Denied   bool     // only what was refused
	Before   int64    // older than this place (paging)
	Limit    int      // 0 = 200
}

func (q AuditQuery) match(a *Audit) bool {
	switch {
	case !q.From.IsZero() && a.At.Before(q.From), !q.To.IsZero() && !a.At.Before(q.To),
		q.Actor != "" && a.Actor != q.Actor, q.Entity != "" && a.Entity != q.Entity, q.Ref != "" && a.Ref != q.Ref,
		q.Denied && !a.Denied, q.Before > 0 && a.Seq >= q.Before:
		return false
	case strings.HasSuffix(q.Action, "."):
		if !strings.HasPrefix(a.Action, q.Action) {
			return false
		}
	case q.Action != "" && a.Action != q.Action:
		return false
	}
	if len(q.Apps) == 0 {
		return true
	}
	for _, k := range q.Apps {
		if a.App == k {
			return true
		}
	}
	return false
}

// AuditRaw is an entry as it stands in the store, for the chain.
type AuditRaw struct {
	Seq  int64
	Text string
}

// AuditSeal is one link of the chain. Entry is nil when the sealed entry is
// gone (WalkSeals only).
type AuditSeal struct {
	No    int64     `json:"no"`
	Seq   int64     `json:"seq"`
	At    time.Time `json:"at"`
	KeyID string    `json:"keyId"`
	Hash  string    `json:"hash"`
	Entry *string   `json:"-"`
	// Written is when the entry says it was written (WalkSeals only).
	Written time.Time `json:"-"`
}

// AuditTrail searches the audit trail and keeps its chain. Nothing here
// changes or removes an entry.
type AuditTrail interface {
	SearchAudit(ctx context.Context, q AuditQuery) ([]*Audit, error)
	// UnsealedAudit lists entries that are in no link yet, by place. all looks
	// through the whole trail, otherwise only near its end.
	UnsealedAudit(ctx context.Context, all bool, limit int) ([]AuditRaw, error)
	LastSeal(ctx context.Context) (*AuditSeal, error) // nil when there is none
	AddSeals(ctx context.Context, s []AuditSeal) error
	WalkSeals(ctx context.Context, after int64, limit int) ([]AuditSeal, error)
}

// ---- memory

func (m *Memory) AddAudit(ctx context.Context, a *Audit) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	c := cp(a)
	c.Seq = int64(len(m.audit) + 1)
	m.audit = append(m.audit, c)
	return nil
}

func (m *Memory) ListAudit(ctx context.Context, ref string, limit int) ([]*Audit, error) {
	if limit <= 0 {
		limit = 1 << 30
	}
	return m.SearchAudit(ctx, AuditQuery{Ref: ref, Limit: limit})
}

func (m *Memory) SearchAudit(ctx context.Context, q AuditQuery) ([]*Audit, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if q.Limit <= 0 {
		q.Limit = 200
	}
	var out []*Audit
	for i := len(m.audit) - 1; i >= 0 && len(out) < q.Limit; i-- {
		if q.match(m.audit[i]) {
			out = append(out, cp(m.audit[i]))
		}
	}
	return out, nil
}

func auditText(a *Audit) string { b, _ := json.Marshal(a); return string(b) }

func (m *Memory) UnsealedAudit(ctx context.Context, all bool, limit int) ([]AuditRaw, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	done := map[int64]bool{}
	for _, s := range m.seals {
		done[s.Seq] = true
	}
	var out []AuditRaw
	for _, a := range m.audit {
		if !done[a.Seq] && len(out) < limit {
			out = append(out, AuditRaw{a.Seq, auditText(a)})
		}
	}
	return out, nil
}

func (m *Memory) LastSeal(ctx context.Context) (*AuditSeal, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.seals) == 0 {
		return nil, nil
	}
	s := m.seals[len(m.seals)-1]
	return &s, nil
}

func (m *Memory) AddSeals(ctx context.Context, s []AuditSeal) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seals = append(m.seals, s...)
	return nil
}

func (m *Memory) WalkSeals(ctx context.Context, after int64, limit int) ([]AuditSeal, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	by := map[int64]*Audit{}
	for _, a := range m.audit {
		by[a.Seq] = a
	}
	i := sort.Search(len(m.seals), func(i int) bool { return m.seals[i].No > after })
	var out []AuditSeal
	for ; i < len(m.seals) && len(out) < limit; i++ {
		s := m.seals[i]
		if a := by[s.Seq]; a != nil {
			t := auditText(a)
			s.Entry, s.Written = &t, a.At
		}
		out = append(out, s)
	}
	return out, nil
}

// ---- Postgres

func (p *Postgres) AddAudit(ctx context.Context, a *Audit) error {
	c := *a
	c.Seq = 0
	return p.exec(ctx, `INSERT INTO cm_audit(tenant_id,at,ref,data) VALUES($1,$2,$3,$4)`, p.tenant(ctx), a.At, a.Ref, js(&c))
}

func (p *Postgres) ListAudit(ctx context.Context, ref string, limit int) ([]*Audit, error) {
	return p.SearchAudit(ctx, AuditQuery{Ref: ref, Limit: limit})
}

func (p *Postgres) SearchAudit(ctx context.Context, q AuditQuery) ([]*Audit, error) {
	args := []any{p.tenant(ctx)}
	sql := `SELECT seq, data FROM cm_audit WHERE tenant_id=$1`
	and := func(cond string, v any) {
		args = append(args, v)
		sql += fmt.Sprintf(" AND "+cond, len(args))
	}
	if q.Ref != "" {
		and("ref=$%d", q.Ref)
	}
	if !q.From.IsZero() {
		and("at>=$%d", q.From)
	}
	if !q.To.IsZero() {
		and("at<$%d", q.To)
	}
	if q.Actor != "" {
		and("data->>'actor'=$%d", q.Actor)
	}
	if q.Entity != "" {
		and("data->>'entity'=$%d", q.Entity)
	}
	if strings.HasSuffix(q.Action, ".") {
		and("starts_with(data->>'action',$%d)", q.Action)
	} else if q.Action != "" {
		and("data->>'action'=$%d", q.Action)
	}
	if len(q.Apps) > 0 {
		and("data->>'app'=ANY($%d)", q.Apps)
	}
	if q.Denied {
		sql += " AND data->>'denied'='true'"
	}
	if q.Before > 0 {
		and("seq<$%d", q.Before)
	}
	if q.Limit <= 0 {
		q.Limit = 200
	}
	args = append(args, q.Limit)
	rows, err := p.q(ctx).Query(ctx, sql+fmt.Sprintf(" ORDER BY seq DESC LIMIT $%d", len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Audit
	for rows.Next() {
		var seq int64
		var raw []byte
		if err := rows.Scan(&seq, &raw); err != nil {
			return nil, err
		}
		a := &Audit{}
		if err := json.Unmarshal(raw, a); err != nil {
			return nil, err
		}
		a.Seq = seq
		out = append(out, a)
	}
	return out, rows.Err()
}

// the text of an entry covers every column of the row
const auditTextSQL = `concat_ws('|', a.seq, (extract(epoch FROM a.at)*1000000)::bigint, a.ref, a.data::text)`

func (p *Postgres) UnsealedAudit(ctx context.Context, all bool, limit int) ([]AuditRaw, error) {
	// a transaction still open keeps a place that shows up later: look a good way back
	sql := `SELECT a.seq, ` + auditTextSQL + ` FROM cm_audit a WHERE a.tenant_id=$1
		AND NOT EXISTS (SELECT 1 FROM cm_audit_seal s WHERE s.tenant_id=a.tenant_id AND s.seq=a.seq)`
	if !all {
		sql += ` AND a.seq > coalesce((SELECT max(seq) FROM cm_audit_seal WHERE tenant_id=$1),0) - 100000`
	}
	rows, err := p.q(ctx).Query(ctx, sql+` ORDER BY a.seq LIMIT $2`, p.tenant(ctx), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditRaw
	for rows.Next() {
		var r AuditRaw
		if err := rows.Scan(&r.Seq, &r.Text); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *Postgres) LastSeal(ctx context.Context) (*AuditSeal, error) {
	out, err := p.seals(ctx, `SELECT s.no,s.seq,s.at,s.key_id,s.hash,NULL::text,s.at FROM cm_audit_seal s WHERE s.tenant_id=$1 ORDER BY s.no DESC LIMIT 1`, p.tenant(ctx))
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}

func (p *Postgres) AddSeals(ctx context.Context, s []AuditSeal) error {
	var no, seq []int64
	var at []time.Time
	var key, hash []string
	for _, x := range s {
		no, seq, at, key, hash = append(no, x.No), append(seq, x.Seq), append(at, x.At), append(key, x.KeyID), append(hash, x.Hash)
	}
	return p.exec(ctx, `INSERT INTO cm_audit_seal(tenant_id,no,seq,at,key_id,hash)
		SELECT $1, * FROM unnest($2::bigint[],$3::bigint[],$4::timestamptz[],$5::text[],$6::text[])`, p.tenant(ctx), no, seq, at, key, hash)
}

func (p *Postgres) WalkSeals(ctx context.Context, after int64, limit int) ([]AuditSeal, error) {
	return p.seals(ctx, `SELECT s.no,s.seq,s.at,s.key_id,s.hash, CASE WHEN a.seq IS NULL THEN NULL ELSE `+auditTextSQL+` END, coalesce(a.at,s.at)
		FROM cm_audit_seal s LEFT JOIN cm_audit a ON a.tenant_id=s.tenant_id AND a.seq=s.seq
		WHERE s.tenant_id=$1 AND s.no>$2 ORDER BY s.no LIMIT $3`, p.tenant(ctx), after, limit)
}

func (p *Postgres) seals(ctx context.Context, sql string, args ...any) ([]AuditSeal, error) {
	rows, err := p.q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditSeal
	for rows.Next() {
		var s AuditSeal
		if err := rows.Scan(&s.No, &s.Seq, &s.At, &s.KeyID, &s.Hash, &s.Entry, &s.Written); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
