package store

import (
	"context"
	"strings"
)

func credKey(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (m *Memory) PutCredential(_ context.Context, c *Credential) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.creds == nil {
		m.creds = map[string]*Credential{}
	}
	m.creds[credKey(c.Email)] = cp(c)
	return nil
}

func (m *Memory) GetCredential(_ context.Context, email string) (*Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.creds[credKey(email)]; ok {
		return cp(c), nil
	}
	return nil, ErrNotFound
}

func (m *Memory) CountCredentials(_ context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.creds), nil
}

func (p *Postgres) PutCredential(ctx context.Context, c *Credential) error {
	return p.putDoc(ctx, "credential", credKey(c.Email), c)
}

func (p *Postgres) GetCredential(ctx context.Context, email string) (*Credential, error) {
	return one[Credential](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='credential' AND key=$2`, p.Tenant, credKey(email))
}

func (p *Postgres) CountCredentials(ctx context.Context) (int, error) {
	var n int
	err := p.q(ctx).QueryRow(ctx, `SELECT count(*) FROM cm_doc WHERE tenant_id=$1 AND kind='credential'`, p.Tenant).Scan(&n)
	return n, err
}
