package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Kept is a copy of a dashboard or a page as people used it, so that one can
// look at it or go back to it later.
type Kept struct {
	Kind string          `json:"kind"` // dashboard | screen
	Key  string          `json:"key"`
	Rev  int             `json:"rev"`
	Name string          `json:"name"`
	By   string          `json:"by"`
	At   time.Time       `json:"at"`
	Note string          `json:"note,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// KeptStore keeps earlier copies of dashboards and pages.
type KeptStore interface {
	PutKept(ctx context.Context, k *Kept) error
	// ListKept returns the copies of one dashboard or page, the newest first.
	ListKept(ctx context.Context, kind, key string) ([]*Kept, error)
	DeleteKept(ctx context.Context, kind, key string, rev int) error
	// LockDoc makes other transactions that lock the same document wait
	// until this one ends.
	LockDoc(ctx context.Context, kind, key string) error
}

func keptPrefix(kind, key string) string { return kind + "/" + key + "@" }
func keptKey(kind, key string, rev int) string {
	return fmt.Sprintf("%s%08d", keptPrefix(kind, key), rev)
}

func (m *Memory) PutKept(ctx context.Context, k *Kept) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().kept == nil {
		m.wk().kept = map[string]*Kept{}
	}
	m.wk().kept[keptKey(k.Kind, k.Key, k.Rev)] = cp(k)
	return nil
}
func (m *Memory) ListKept(ctx context.Context, kind, key string) ([]*Kept, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Kept
	for id, k := range m.wk().kept {
		if strings.HasPrefix(id, keptPrefix(kind, key)) {
			out = append(out, cp(k))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rev > out[j].Rev })
	return out, nil
}
func (m *Memory) DeleteKept(ctx context.Context, kind, key string, rev int) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().kept, keptKey(kind, key, rev))
	return nil
}
func (m *Memory) LockDoc(context.Context, string, string) error { return nil } // Tx runs one at a time

func (p *Postgres) PutKept(ctx context.Context, k *Kept) error {
	return p.putDoc(ctx, "kept", keptKey(k.Kind, k.Key, k.Rev), k)
}
func (p *Postgres) ListKept(ctx context.Context, kind, key string) ([]*Kept, error) {
	return many[Kept](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='kept' AND starts_with(key, $2) ORDER BY key DESC`, p.tenant(ctx), keptPrefix(kind, key))
}
func (p *Postgres) DeleteKept(ctx context.Context, kind, key string, rev int) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='kept' AND key=$2`, p.tenant(ctx), keptKey(kind, key, rev))
}
func (p *Postgres) LockDoc(ctx context.Context, kind, key string) error {
	return p.exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text||':'||$2::text||':'||$3::text, 0))`, kind, p.tenant(ctx), key)
}
