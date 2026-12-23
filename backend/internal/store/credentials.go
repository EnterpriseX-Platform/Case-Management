package store

import (
	"context"
	"strings"
)

func credKey(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (m *Memory) PutCredential(ctx context.Context, c *Credential) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.creds == nil {
		m.creds = map[string]*Credential{}
	}
	m.creds[credKey(c.Email)] = cp(c)
	return nil
}

func (m *Memory) GetCredential(ctx context.Context, email string) (*Credential, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.creds[credKey(email)]; ok {
		return cp(c), nil
	}
	return nil, ErrNotFound
}

func (m *Memory) CountCredentials(ctx context.Context) (int, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.creds), nil
}

func (p *Postgres) PutCredential(ctx context.Context, c *Credential) error {
	return p.putDoc(ctx, "credential", credKey(c.Email), c)
}

func (p *Postgres) GetCredential(ctx context.Context, email string) (*Credential, error) {
	return one[Credential](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='credential' AND key=$2`, p.tenant(ctx), credKey(email))
}

func (p *Postgres) CountCredentials(ctx context.Context) (int, error) {
	var n int
	err := p.q(ctx).QueryRow(ctx, `SELECT count(*) FROM cm_doc WHERE tenant_id=$1 AND kind='credential'`, p.tenant(ctx)).Scan(&n)
	return n, err
}

func linkKey(issuer, subject string) string { return "sub|" + issuer + "|" + subject }
func linkUserKey(issuer, user string) string {
	return "user|" + issuer + "|" + user
}

func (m *Memory) PutExternalLink(ctx context.Context, l *ExternalLink) error {
	m = m.at(ctx)
	if err := memPut(m, "extlink", linkKey(l.Issuer, l.Subject), l); err != nil {
		return err
	}
	return memPut(m, "extlink", linkUserKey(l.Issuer, l.UserID), l)
}

func (m *Memory) GetExternalLink(ctx context.Context, issuer, subject string) (*ExternalLink, error) {
	return memGet[ExternalLink](m.at(ctx), "extlink", linkKey(issuer, subject))
}

func (m *Memory) ExternalLinkOf(ctx context.Context, issuer, userID string) (*ExternalLink, error) {
	return memGet[ExternalLink](m.at(ctx), "extlink", linkUserKey(issuer, userID))
}

func (m *Memory) DeleteExternalLinks(ctx context.Context, userID string) error {
	m = m.at(ctx)
	ls := memList[ExternalLink](m, "extlink")
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, l := range ls {
		if l.UserID == userID {
			delete(x.docs["extlink"], linkKey(l.Issuer, l.Subject))
			delete(x.docs["extlink"], linkUserKey(l.Issuer, l.UserID))
		}
	}
	return nil
}

func (p *Postgres) PutExternalLink(ctx context.Context, l *ExternalLink) error {
	return p.Tx(ctx, func(ctx context.Context) error {
		if err := p.putDoc(ctx, "extlink", linkKey(l.Issuer, l.Subject), l); err != nil {
			return err
		}
		return p.putDoc(ctx, "extlink", linkUserKey(l.Issuer, l.UserID), l)
	})
}

func (p *Postgres) extLink(ctx context.Context, key string) (*ExternalLink, error) {
	return one[ExternalLink](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='extlink' AND key=$2`, p.tenant(ctx), key)
}

func (p *Postgres) GetExternalLink(ctx context.Context, issuer, subject string) (*ExternalLink, error) {
	return p.extLink(ctx, linkKey(issuer, subject))
}

func (p *Postgres) ExternalLinkOf(ctx context.Context, issuer, userID string) (*ExternalLink, error) {
	return p.extLink(ctx, linkUserKey(issuer, userID))
}

func (p *Postgres) DeleteExternalLinks(ctx context.Context, userID string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='extlink' AND data->>'userId'=$2`, p.tenant(ctx), userID)
}

// UpdateSettings: the transaction lock keeps two savers apart.
func (m *Memory) UpdateSettings(ctx context.Context, fn func(*Settings) error) error {
	return m.Tx(ctx, func(ctx context.Context) error {
		s, err := m.GetSettings(ctx)
		if err != nil {
			return err
		}
		if s == nil {
			s = &Settings{}
		}
		if err := fn(s); err != nil {
			return err
		}
		return m.PutSettings(ctx, s)
	})
}

// UpdateSettings: the settings row is locked until the change is stored. A
// read that fails stops the change: nothing is replaced by empty settings.
func (p *Postgres) UpdateSettings(ctx context.Context, fn func(*Settings) error) error {
	return p.Tx(ctx, func(ctx context.Context) error {
		if err := p.exec(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES($1,'settings','main','{}') ON CONFLICT DO NOTHING`, p.tenant(ctx)); err != nil {
			return err
		}
		s, err := one[Settings](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='settings' AND key='main' FOR UPDATE`, p.tenant(ctx))
		if err != nil {
			return err
		}
		if err := fn(s); err != nil {
			return err
		}
		return p.PutSettings(ctx, s)
	})
}
