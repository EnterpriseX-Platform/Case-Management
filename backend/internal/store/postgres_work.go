package store

import (
	"context"
	"errors"
	"time"
)

func (p *Postgres) putDoc(ctx context.Context, kind, key string, v any) error {
	return p.exec(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES($1,$2,$3,$4)
		ON CONFLICT (tenant_id,kind,key) DO UPDATE SET data=EXCLUDED.data`, p.tenant(ctx), kind, key, js(v))
}

// putNamed is putDoc for a kind with ids: the id the database gave it goes to
// id, "" for a row without one.
func (p *Postgres) putNamed(ctx context.Context, kind, key string, v any, id *string) error {
	return p.q(ctx).QueryRow(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES($1,$2,$3,$4)
		ON CONFLICT (tenant_id,kind,key) DO UPDATE SET data=EXCLUDED.data RETURNING coalesce(id,'')`, p.tenant(ctx), kind, key, js(v)).Scan(id)
}

func (p *Postgres) PutUser(ctx context.Context, u *UserProfile) error {
	return p.putNamed(ctx, "user", u.ID, u, &u.UID)
}
func (p *Postgres) GetUser(ctx context.Context, id string) (*UserProfile, error) {
	return one[UserProfile](ctx, p.q(ctx), `SELECT `+withUID+` FROM cm_doc WHERE tenant_id=$1 AND kind='user' AND key=$2`, p.tenant(ctx), id)
}
func (p *Postgres) ListUsers(ctx context.Context) ([]*UserProfile, error) {
	return many[UserProfile](ctx, p.q(ctx), `SELECT `+withUID+` FROM cm_doc WHERE tenant_id=$1 AND kind='user' ORDER BY key`, p.tenant(ctx))
}
func (p *Postgres) PutQueue(ctx context.Context, q *Queue) error {
	return p.putNamed(ctx, "queue", q.Key, q, &q.ID)
}
func (p *Postgres) GetQueue(ctx context.Context, k string) (*Queue, error) {
	return one[Queue](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='queue' AND key=$2`, p.tenant(ctx), k)
}
func (p *Postgres) ListQueues(ctx context.Context) ([]*Queue, error) {
	return many[Queue](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='queue' ORDER BY key`, p.tenant(ctx))
}
func (p *Postgres) DeleteQueue(ctx context.Context, k string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='queue' AND key=$2`, p.tenant(ctx), k)
}
func (p *Postgres) GetSettings(ctx context.Context) (*Settings, error) {
	s, err := one[Settings](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='settings' AND key='main'`, p.tenant(ctx))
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
		p.tenant(ctx), n.ID, n.User, n.At, n.Read, js(n))
}
func (p *Postgres) ListNotifications(ctx context.Context, user string, limit int) ([]*Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	return many[Notification](ctx, p.q(ctx), `SELECT data || jsonb_build_object('read', read) FROM cm_notification
		WHERE tenant_id=$1 AND usr=$2 ORDER BY at DESC LIMIT $3`, p.tenant(ctx), user, limit)
}
func (p *Postgres) MarkNotificationsRead(ctx context.Context, user string, ids []string) error {
	return p.exec(ctx, `UPDATE cm_notification SET read=true WHERE tenant_id=$1 AND usr=$2 AND (cardinality($3::text[])=0 OR id=ANY($3))`,
		p.tenant(ctx), user, ids)
}
func (p *Postgres) SettleNotifications(ctx context.Context, link string, kinds []string, holder string) error {
	return p.exec(ctx, `UPDATE cm_notification SET read=true WHERE tenant_id=$1 AND NOT read AND link=$2 AND data->>'kind'=ANY($3)
		AND (data->>'kind'<>'assigned' OR usr<>$4)`, p.tenant(ctx), link, kinds, holder)
}
func (p *Postgres) SLADue(ctx context.Context, now time.Time, limit int) ([]*Work, error) {
	return many[Work](ctx, p.q(ctx), `SELECT data FROM cm_work WHERE tenant_id=$1 AND sla_open
		AND ((goal_at<=$2 AND NOT coalesce((data->>'goalDone')::boolean,false))
		  OR (due_at<=$2 AND NOT coalesce((data->>'deadlineDone')::boolean,false))
		  OR (data->>'remindAt')::timestamptz<=$2)
		AND NOT coalesce((data->>'lateRest')::timestamptz>$2,false)
		ORDER BY LEAST(goal_at, due_at), id LIMIT $3`, p.tenant(ctx), now, limit)
}
func (p *Postgres) OpenCounts(ctx context.Context) (map[string]int, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT assignee, count(*) FROM cm_work WHERE tenant_id=$1 AND assignee IS NOT NULL
		AND status IN ('open','claimed') GROUP BY assignee`, p.tenant(ctx))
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
		lease_until=EXCLUDED.lease_until, data=EXCLUDED.data`, p.tenant(ctx), o.ID, o.Status, o.NextRunAt, o.LeaseUntil, js(o))
}
func (p *Postgres) LeaseOutbox(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]*OutboxMsg, error) {
	until := now.Add(lease)
	return many[OutboxMsg](ctx, p.q(ctx), `WITH due AS (
		  SELECT id FROM cm_outbox WHERE tenant_id=$1 AND next_run_at<=$2
		   AND (status='pending' OR (status='sending' AND lease_until<$2))
		  ORDER BY next_run_at LIMIT $3 FOR UPDATE SKIP LOCKED)
		UPDATE cm_outbox o SET status='sending', lease_until=$4,
		  data = o.data || jsonb_build_object('status','sending','leaseUntil',to_jsonb($4::timestamptz))
		FROM due WHERE o.tenant_id=$1 AND o.id=due.id RETURNING o.data`, p.tenant(ctx), now, limit, until)
}
func (p *Postgres) DeleteOutbox(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_outbox WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id)
}

func (p *Postgres) PutView(ctx context.Context, v *WorkView) error {
	return p.putNamed(ctx, "view", v.ID, v, &v.UID)
}
func (p *Postgres) ListViews(ctx context.Context) ([]*WorkView, error) {
	return many[WorkView](ctx, p.q(ctx), `SELECT `+withUID+` FROM cm_doc WHERE tenant_id=$1 AND kind='view' ORDER BY key`, p.tenant(ctx))
}
func (p *Postgres) DeleteView(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='view' AND key=$2`, p.tenant(ctx), id)
}

func (p *Postgres) PutWebhook(ctx context.Context, h *Webhook) error {
	return p.putNamed(ctx, "webhook", h.ID, h, &h.UID)
}
func (p *Postgres) ListWebhooks(ctx context.Context) ([]*Webhook, error) {
	return many[Webhook](ctx, p.q(ctx), `SELECT `+withUID+` FROM cm_doc WHERE tenant_id=$1 AND kind='webhook' ORDER BY key`, p.tenant(ctx))
}
func (p *Postgres) DeleteWebhook(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='webhook' AND key=$2`, p.tenant(ctx), id)
}
func (p *Postgres) ListOutbox(ctx context.Context, kind, status string, limit int) ([]*OutboxMsg, error) {
	if limit <= 0 {
		limit = 100
	}
	return many[OutboxMsg](ctx, p.q(ctx), `SELECT data FROM cm_outbox WHERE tenant_id=$1 AND ($2='' OR data->>'kind'=$2)
		AND ($3='' OR status=$3) ORDER BY next_run_at DESC LIMIT $4`, p.tenant(ctx), kind, status, limit)
}

func (p *Postgres) PutAssignRule(ctx context.Context, r *AssignRule) error {
	return p.putNamed(ctx, "assignrule", r.ID, r, &r.UID)
}
func (p *Postgres) ListAssignRules(ctx context.Context) ([]*AssignRule, error) {
	return many[AssignRule](ctx, p.q(ctx), `SELECT `+withUID+` FROM cm_doc WHERE tenant_id=$1 AND kind='assignrule' ORDER BY (data->>'order')::int, key`, p.tenant(ctx))
}
func (p *Postgres) DeleteAssignRule(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='assignrule' AND key=$2`, p.tenant(ctx), id)
}

func (p *Postgres) PutAccess(ctx context.Context, a *AccessPolicy) error {
	return p.putNamed(ctx, "access", a.Role, a, &a.ID)
}
func (p *Postgres) ListAccess(ctx context.Context) ([]*AccessPolicy, error) {
	return many[AccessPolicy](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='access' ORDER BY key`, p.tenant(ctx))
}
func (p *Postgres) DeleteAccess(ctx context.Context, role string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='access' AND key=$2`, p.tenant(ctx), role)
}

func (p *Postgres) PutDashboard(ctx context.Context, d *Dashboard) error {
	return p.putNamed(ctx, "dashboard", d.ID, d, &d.UID)
}
func (p *Postgres) ListDashboards(ctx context.Context) ([]*Dashboard, error) {
	return many[Dashboard](ctx, p.q(ctx), `SELECT `+withUID+` FROM cm_doc WHERE tenant_id=$1 AND kind='dashboard' ORDER BY data->>'name'`, p.tenant(ctx))
}
func (p *Postgres) DeleteDashboard(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='dashboard' AND key=$2`, p.tenant(ctx), id)
}

// CasesSince reads the time of the last change as text: a day of margin makes
// up for the time zones it may be written in.
func (p *Postgres) CasesSince(ctx context.Context, processKeys []string, since time.Time, dateKeys []string, limit int) ([]*Case, error) {
	if processKeys == nil {
		processKeys = []string{}
	}
	args := []any{p.tenant(ctx), processKeys, since, limit, since.AddDate(0, 0, -1).Format(time.DateOnly)}
	when := `created_at >= $3 OR data->>'updatedAt' >= $5`
	if len(dateKeys) > 0 {
		args = append(args, dateKeys)
		when += ` OR EXISTS (SELECT 1 FROM unnest($6::text[]) k WHERE data->'instance'->'vars'->>k >= $5)`
	}
	const of = `tenant_id=$1 AND (cardinality($2::text[])=0 OR process_key=ANY($2::text[]))`
	return many[Case](ctx, p.q(ctx), `SELECT data FROM (
		SELECT created_at, data FROM cm_case WHERE `+of+` AND (status='running' OR `+when+`)
		UNION ALL
		SELECT created_at, data FROM cm_case_archive WHERE `+of+` AND (`+when+`)
		) c ORDER BY created_at DESC LIMIT $4`, args...)
}
