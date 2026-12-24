package store

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// DocStore keeps small records of one kind as JSON (keys, consents,
// purposes, results of checks ...). Kinds start with "x." so they never meet
// the records that have functions of their own.
type DocStore interface {
	PutDoc(ctx context.Context, kind, key string, v any) error
	GetDoc(ctx context.Context, kind, key string, out any) error // ErrNotFound when absent
	DeleteDoc(ctx context.Context, kind, key string) error
	// ListDocs returns the records whose key starts with prefix, by key.
	ListDocs(ctx context.Context, kind, prefix string) ([]json.RawMessage, error)
	// Lock lets the transactions that name the same thing go one after the other.
	Lock(ctx context.Context, name string) error
}

// Lock in memory: transactions already go one after the other.
func (m *Memory) Lock(ctx context.Context, name string) error { return nil }

func (p *Postgres) Lock(ctx context.Context, name string) error {
	return p.exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,7))`, p.tenant(ctx)+"|"+name)
}

func docKind(k string) string { return "x." + k }

func (m *Memory) PutDoc(ctx context.Context, kind, key string, v any) error {
	m, k := m.at(ctx), docKind(kind)
	if !withIDs[k] {
		return memPut(m, k, key, v)
	}
	raw, err := laid(v, m.ident(k, key))
	if err != nil {
		return err
	}
	return memPut(m, k, key, raw)
}

func (m *Memory) GetDoc(ctx context.Context, kind, key string, out any) error {
	x := m.at(ctx).id()
	x.mu.Lock()
	defer x.mu.Unlock()
	b, ok := x.docs[docKind(kind)][key]
	if !ok {
		return ErrNotFound
	}
	return json.Unmarshal(b, out)
}

func (m *Memory) DeleteDoc(ctx context.Context, kind, key string) error {
	memDel(m.at(ctx), docKind(kind), key)
	return nil
}

func (m *Memory) ListDocs(ctx context.Context, kind, prefix string) ([]json.RawMessage, error) {
	x := m.at(ctx).id()
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []json.RawMessage
	for _, k := range sortedKeys(x.docs[docKind(kind)]) {
		if strings.HasPrefix(k, prefix) {
			out = append(out, append(json.RawMessage(nil), x.docs[docKind(kind)][k]...))
		}
	}
	return out, nil
}

func (p *Postgres) PutDoc(ctx context.Context, kind, key string, v any) error {
	return p.putDoc(ctx, docKind(kind), key, v)
}

func (p *Postgres) GetDoc(ctx context.Context, kind, key string, out any) error {
	var raw []byte
	err := p.q(ctx).QueryRow(ctx, `SELECT `+withAnyID+` FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND key=$3`, p.tenant(ctx), docKind(kind), key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (p *Postgres) DeleteDoc(ctx context.Context, kind, key string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND key=$3`, p.tenant(ctx), docKind(kind), key)
}

func (p *Postgres) ListDocs(ctx context.Context, kind, prefix string) ([]json.RawMessage, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT `+withAnyID+` FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND starts_with(key,$3) ORDER BY key COLLATE "C"`, p.tenant(ctx), docKind(kind), prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []json.RawMessage
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, append(json.RawMessage(nil), raw...))
	}
	return out, rows.Err()
}

func sortedKeys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
