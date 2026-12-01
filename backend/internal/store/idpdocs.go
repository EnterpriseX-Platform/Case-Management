package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// IdP documents: the identity service's own records (authorization codes,
// its sign-in sessions, its signing keys), kept as JSON under a kind and key.
// Kinds always start with "idp." so they never meet the system's own.
type IdPDocs interface {
	PutIdP(ctx context.Context, kind, key string, v any) error
	GetIdP(ctx context.Context, kind, key string, out any) error // ErrNotFound when absent
	DeleteIdP(ctx context.Context, kind, key string) error
}

func idpKind(k string) string { return "idp." + k }

func (m *Memory) PutIdP(_ context.Context, kind, key string, v any) error {
	return memPut(m, idpKind(kind), key, v)
}

func (m *Memory) GetIdP(_ context.Context, kind, key string, out any) error {
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	b, ok := x.docs[idpKind(kind)][key]
	if !ok {
		return ErrNotFound
	}
	return json.Unmarshal(b, out)
}

func (m *Memory) DeleteIdP(_ context.Context, kind, key string) error {
	memDel(m, idpKind(kind), key)
	return nil
}

func (p *Postgres) PutIdP(ctx context.Context, kind, key string, v any) error {
	return p.putDoc(ctx, idpKind(kind), key, v)
}

func (p *Postgres) GetIdP(ctx context.Context, kind, key string, out any) error {
	var raw []byte
	err := p.q(ctx).QueryRow(ctx, `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND key=$3`, p.Tenant, idpKind(kind), key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (p *Postgres) DeleteIdP(ctx context.Context, kind, key string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND key=$3`, p.Tenant, idpKind(kind), key)
}
