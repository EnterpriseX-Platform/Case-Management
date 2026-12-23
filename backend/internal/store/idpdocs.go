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
