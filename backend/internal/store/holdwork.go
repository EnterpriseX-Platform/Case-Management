package store

import "context"

// HoldWork in memory: transactions already go one after the other.
func (m *Memory) HoldWork(ctx context.Context, id string) (*Work, error) { return m.GetWork(ctx, id) }

func (p *Postgres) HoldWork(ctx context.Context, id string) (*Work, error) {
	return one[Work](ctx, p.q(ctx), `SELECT data FROM cm_work WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, p.tenant(ctx), id)
}
