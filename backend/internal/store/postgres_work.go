package store

import (
	"context"
	"errors"
	"time"
)

func (p *Postgres) putDoc(ctx context.Context, kind, key string, v any) error {
	return p.exec(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES($1,$2,$3,$4)
		ON CONFLICT (tenant_id,kind,key) DO UPDATE SET data=EXCLUDED.data`, p.Tenant, kind, key, js(v))
}

func (p *Postgres) PutUser(ctx context.Context, u *UserProfile) error {
	return p.putDoc(ctx, "user", u.ID, u)
}
func (p *Postgres) GetUser(ctx context.Context, id string) (*UserProfile, error) {
	return one[UserProfile](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='user' AND key=$2`, p.Tenant, id)
}
func (p *Postgres) ListUsers(ctx context.Context) ([]*UserProfile, error) {
	return many[UserProfile](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='user' ORDER BY key`, p.Tenant)
}
func (p *Postgres) PutQueue(ctx context.Context, q *Queue) error {
	return p.putDoc(ctx, "queue", q.Key, q)
}
func (p *Postgres) GetQueue(ctx context.Context, k string) (*Queue, error) {
	return one[Queue](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='queue' AND key=$2`, p.Tenant, k)
}
func (p *Postgres) ListQueues(ctx context.Context) ([]*Queue, error) {
	return many[Queue](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='queue' ORDER BY key`, p.Tenant)
}
func (p *Postgres) DeleteQueue(ctx context.Context, k string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='queue' AND key=$2`, p.Tenant, k)
}
func (p *Postgres) GetSettings(ctx context.Context) (*Settings, error) {
	s, err := one[Settings](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='settings' AND key='main'`, p.Tenant)
	if errors.Is(err, ErrNotFound) {
		return &Settings{}, nil
	}
	return s, err
}
func (p *Postgres) PutSettings(ctx context.Context, s *Settings) error {
	return p.putDoc(ctx, "settings", "main", s)
}

func (p *Postgres) AddNotification(ctx context.Context, n *Notification) error {
	return p.exec(ctx, `INSERT INTO cm_notification(tenant_id,id,usr,at,read,data) VALUES($1,$2,$3,$4,$5,$6)`,
		p.Tenant, n.ID, n.User, n.At, n.Read, js(n))
}
func (p *Postgres) ListNotifications(ctx context.Context, user string, limit int) ([]*Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	return many[Notification](ctx, p.q(ctx), `SELECT data || jsonb_build_object('read', read) FROM cm_notification
		WHERE tenant_id=$1 AND usr=$2 ORDER BY at DESC LIMIT $3`, p.Tenant, user, limit)
}
func (p *Postgres) MarkNotificationsRead(ctx context.Context, user string, ids []string) error {
	return p.exec(ctx, `UPDATE cm_notification SET read=true WHERE tenant_id=$1 AND usr=$2 AND (cardinality($3::text[])=0 OR id=ANY($3))`,
		p.Tenant, user, ids)
}
func (p *Postgres) SLADue(ctx context.Context, now time.Time, limit int) ([]*Work, error) {
	return many[Work](ctx, p.q(ctx), `SELECT data FROM cm_work WHERE tenant_id=$1 AND sla_open
		AND ((goal_at<=$2 AND NOT coalesce((data->>'goalDone')::boolean,false))
		  OR (due_at<=$2 AND NOT coalesce((data->>'deadlineDone')::boolean,false)))
		ORDER BY LEAST(goal_at, due_at) LIMIT $3`, p.Tenant, now, limit)
}
func (p *Postgres) OpenCounts(ctx context.Context) (map[string]int, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT assignee, count(*) FROM cm_work WHERE tenant_id=$1 AND assignee IS NOT NULL
		AND status IN ('open','claimed') GROUP BY assignee`, p.Tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var a string
		var n int
		if err := rows.Scan(&a, &n); err != nil {
			return nil, err
		}
		out[a] = n
	}
	return out, rows.Err()
}

func (p *Postgres) PutOutbox(ctx context.Context, o *OutboxMsg) error {
	return p.exec(ctx, `INSERT INTO cm_outbox(tenant_id,id,status,next_run_at,lease_until,data) VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id,id) DO UPDATE SET status=EXCLUDED.status, next_run_at=EXCLUDED.next_run_at,
		lease_until=EXCLUDED.lease_until, data=EXCLUDED.data`, p.Tenant, o.ID, o.Status, o.NextRunAt, o.LeaseUntil, js(o))
}
func (p *Postgres) LeaseOutbox(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]*OutboxMsg, error) {
	until := now.Add(lease)
	return many[OutboxMsg](ctx, p.q(ctx), `WITH due AS (
		  SELECT id FROM cm_outbox WHERE tenant_id=$1 AND next_run_at<=$2
		   AND (status='pending' OR (status='sending' AND lease_until<$2))
		  ORDER BY next_run_at LIMIT $3 FOR UPDATE SKIP LOCKED)
		UPDATE cm_outbox o SET status='sending', lease_until=$4,
		  data = o.data || jsonb_build_object('status','sending','leaseUntil',to_jsonb($4::timestamptz))
		FROM due WHERE o.tenant_id=$1 AND o.id=due.id RETURNING o.data`, p.Tenant, now, limit, until)
}
func (p *Postgres) DeleteOutbox(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_outbox WHERE tenant_id=$1 AND id=$2`, p.Tenant, id)
}

func (p *Postgres) PutView(ctx context.Context, v *WorkView) error {
	return p.putDoc(ctx, "view", v.ID, v)
}
func (p *Postgres) ListViews(ctx context.Context) ([]*WorkView, error) {
	return many[WorkView](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='view' ORDER BY key`, p.Tenant)
}
func (p *Postgres) DeleteView(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='view' AND key=$2`, p.Tenant, id)
}

func (p *Postgres) PutWebhook(ctx context.Context, h *Webhook) error {
	return p.putDoc(ctx, "webhook", h.ID, h)
}
func (p *Postgres) ListWebhooks(ctx context.Context) ([]*Webhook, error) {
	return many[Webhook](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='webhook' ORDER BY key`, p.Tenant)
}
func (p *Postgres) DeleteWebhook(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='webhook' AND key=$2`, p.Tenant, id)
}
func (p *Postgres) ListOutbox(ctx context.Context, kind, status string, limit int) ([]*OutboxMsg, error) {
	if limit <= 0 {
		limit = 100
	}
	return many[OutboxMsg](ctx, p.q(ctx), `SELECT data FROM cm_outbox WHERE tenant_id=$1 AND ($2='' OR data->>'kind'=$2)
		AND ($3='' OR status=$3) ORDER BY next_run_at DESC LIMIT $4`, p.Tenant, kind, status, limit)
}

func (p *Postgres) PutAssignRule(ctx context.Context, r *AssignRule) error {
	return p.putDoc(ctx, "assignrule", r.ID, r)
}
func (p *Postgres) ListAssignRules(ctx context.Context) ([]*AssignRule, error) {
	return many[AssignRule](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='assignrule' ORDER BY (data->>'order')::int, key`, p.Tenant)
}
func (p *Postgres) DeleteAssignRule(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='assignrule' AND key=$2`, p.Tenant, id)
}

func (p *Postgres) PutAccess(ctx context.Context, a *AccessPolicy) error {
	return p.putDoc(ctx, "access", a.Role, a)
}
func (p *Postgres) ListAccess(ctx context.Context) ([]*AccessPolicy, error) {
	return many[AccessPolicy](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='access' ORDER BY key`, p.Tenant)
}
func (p *Postgres) DeleteAccess(ctx context.Context, role string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='access' AND key=$2`, p.Tenant, role)
}

func (p *Postgres) PutDashboard(ctx context.Context, d *Dashboard) error {
	return p.putDoc(ctx, "dashboard", d.ID, d)
}
func (p *Postgres) ListDashboards(ctx context.Context) ([]*Dashboard, error) {
	return many[Dashboard](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='dashboard' ORDER BY data->>'name'`, p.Tenant)
}
func (p *Postgres) DeleteDashboard(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='dashboard' AND key=$2`, p.Tenant, id)
}

// CasesSince lists cases created on or after since (newest first), for reports.
func (p *Postgres) CasesSince(ctx context.Context, processKeys []string, since time.Time, limit int) ([]*Case, error) {
	if processKeys == nil {
		processKeys = []string{}
	}
	return many[Case](ctx, p.q(ctx), `SELECT data FROM cm_case WHERE tenant_id=$1 AND (cardinality($2::text[])=0 OR process_key=ANY($2::text[]))
		AND (created_at >= $3 OR status='running') ORDER BY created_at DESC LIMIT $4`, p.Tenant, processKeys, since, limit)
}
