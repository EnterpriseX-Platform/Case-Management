package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// IdP documents: the identity service's own records (authorization codes,
// its sign-in sessions, its signing keys), kept as JSON under a kind and key.
// Kinds always start with "idp." so they never meet the system's own.
type IdPDocs interface {
	PutIdP(ctx context.Context, kind, key string, v any) error
	GetIdP(ctx context.Context, kind, key string, out any) error // ErrNotFound when absent
	DeleteIdP(ctx context.Context, kind, key string) error
	PruneSignIns(ctx context.Context, before time.Time) (int, error)
}

func idpKind(k string) string { return "idp." + k }

func (m *Memory) PutIdP(ctx context.Context, kind, key string, v any) error {
	m = m.at(ctx)
	return memPut(m, idpKind(kind), key, v)
}

func (m *Memory) GetIdP(ctx context.Context, kind, key string, out any) error {
	m = m.at(ctx)
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	b, ok := x.docs[idpKind(kind)][key]
	if !ok {
		return ErrNotFound
	}
	return json.Unmarshal(b, out)
}

func (m *Memory) DeleteIdP(ctx context.Context, kind, key string) error {
	m = m.at(ctx)
	memDel(m, idpKind(kind), key)
	return nil
}

func (p *Postgres) PutIdP(ctx context.Context, kind, key string, v any) error {
	return p.putDoc(ctx, idpKind(kind), key, v)
}

func (p *Postgres) GetIdP(ctx context.Context, kind, key string, out any) error {
	var raw []byte
	err := p.q(ctx).QueryRow(ctx, `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND key=$3`, p.tenant(ctx), idpKind(kind), key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (p *Postgres) DeleteIdP(ctx context.Context, kind, key string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND key=$3`, p.tenant(ctx), idpKind(kind), key)
}

// PruneSignIns removes sign-in records that ended before a time: requests
// never finished, codes never exchanged, and sessions of both the identity
// service and the application. Nothing else would ever remove them, since a
// record is only looked up by the browser that holds its key.
func (m *Memory) PruneSignIns(ctx context.Context, before time.Time) (int, error) {
	m = m.at(ctx)
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	n := 0
	for _, k := range []string{"idp.req", "idp.code", "idp.session"} {
		for key, b := range x.docs[k] {
			var d struct {
				Exp int64 `json:"exp"`
			}
			if json.Unmarshal(b, &d) == nil && d.Exp > 0 && d.Exp < before.Unix() {
				delete(x.docs[k], key)
				n++
			}
		}
	}
	for key, b := range x.docs["idp.sid"] {
		var d struct {
			Cookie string `json:"cookie"`
		}
		if json.Unmarshal(b, &d) == nil && x.docs["idp.session"][d.Cookie] == nil {
			delete(x.docs["idp.sid"], key)
			n++
		}
	}
	for key, b := range x.docs["session"] {
		var d Session
		if json.Unmarshal(b, &d) == nil && !d.Expires.IsZero() && d.Expires.Before(before) {
			delete(x.docs["session"], key)
			n++
		}
	}
	return n, nil
}

func (p *Postgres) PruneSignIns(ctx context.Context, before time.Time) (int, error) {
	n := 0
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM cm_doc WHERE tenant_id=$1 AND kind IN ('idp.req','idp.code','idp.session')
			AND CASE WHEN jsonb_typeof(data->'exp')='number' THEN (data->>'exp')::numeric > 0 AND (data->>'exp')::numeric < $2 ELSE false END`,
			[]any{p.tenant(ctx), before.Unix()}},
		{`DELETE FROM cm_doc d WHERE d.tenant_id=$1 AND d.kind='idp.sid' AND NOT EXISTS (
			SELECT 1 FROM cm_doc s WHERE s.tenant_id=$1 AND s.kind='idp.session' AND s.key=d.data->>'cookie')`, []any{p.tenant(ctx)}},
		{`DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='session'
			AND (data->>'expires')::timestamptz > '0001-01-02' AND (data->>'expires')::timestamptz < $2`, []any{p.tenant(ctx), before}},
	} {
		t, err := p.q(ctx).Exec(ctx, q.sql, q.args...)
		if err != nil {
			return n, err
		}
		n += int(t.RowsAffected())
	}
	return n, nil
}

// ---- tenants (the platform's own records, outside every tenant)

// TenantDef is one tenant (an organisation using the platform). Its key is
// the first segment of every URL: /{key}/...
type TenantDef struct {
	Key        string    `json:"key"`
	Name       string    `json:"name"`
	Active     bool      `json:"active"`
	AdminEmail string    `json:"adminEmail,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// PlatformTenant holds the platform's records in the shared tables.
const PlatformTenant = "_platform"

type Tenants interface {
	PutTenantDef(ctx context.Context, t *TenantDef) error
	GetTenantDef(ctx context.Context, key string) (*TenantDef, error)
	ListTenantDefs(ctx context.Context) ([]*TenantDef, error)
}

func (m *Memory) PutTenantDef(_ context.Context, t *TenantDef) error {
	return memPut(m, "platform.tenant", t.Key, t)
}
func (m *Memory) GetTenantDef(_ context.Context, key string) (*TenantDef, error) {
	return memGet[TenantDef](m, "platform.tenant", key)
}
func (m *Memory) ListTenantDefs(_ context.Context) ([]*TenantDef, error) {
	return memList[TenantDef](m, "platform.tenant"), nil
}

func (p *Postgres) PutTenantDef(ctx context.Context, t *TenantDef) error {
	return p.putDoc(WithTenant(ctx, PlatformTenant), "tenant", t.Key, t)
}
func (p *Postgres) GetTenantDef(ctx context.Context, key string) (*TenantDef, error) {
	ctx = WithTenant(ctx, PlatformTenant)
	return one[TenantDef](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='tenant' AND key=$2`, PlatformTenant, key)
}
func (p *Postgres) ListTenantDefs(ctx context.Context) ([]*TenantDef, error) {
	ctx = WithTenant(ctx, PlatformTenant)
	return many[TenantDef](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='tenant' ORDER BY key`, PlatformTenant)
}

// DefaultTenant is the tenant a store serves when a request names none.
func (p *Postgres) DefaultTenant() string { return p.Tenant }
func (m *Memory) DefaultTenant() string   { return "default" }
