package store

import (
	"context"
	"time"
)

// NoticeStore tells many people at once.
type NoticeStore interface {
	// AddNotifications is AddNotification for all of them in one statement.
	AddNotifications(ctx context.Context, ns []*Notification) error
}

func (m *Memory) AddNotifications(ctx context.Context, ns []*Notification) error {
	for _, n := range ns {
		if err := m.AddNotification(ctx, n); err != nil {
			return err
		}
	}
	return nil
}

func (p *Postgres) AddNotifications(ctx context.Context, ns []*Notification) error {
	if len(ns) == 0 {
		return nil
	}
	ids, users, ats, docs := make([]string, len(ns)), make([]string, len(ns)), make([]time.Time, len(ns)), make([]string, len(ns))
	for i, n := range ns {
		ids[i], users[i], ats[i], docs[i] = n.ID, n.User, n.At, string(js(n))
	}
	return p.exec(ctx, `INSERT INTO cm_notification(tenant_id,id,usr,at,read,data)
		SELECT $1,n.id,n.usr,n.at,false,n.data::jsonb FROM unnest($2::text[],$3::text[],$4::timestamptz[],$5::text[]) AS n(id,usr,at,data)`,
		p.tenant(ctx), ids, users, ats, docs)
}
