package store

// Large-volume features: archiving closed cases, a daily summary table for
// reports, and a read replica for heavy read-only queries.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// DayMetric is one row of the daily summary.
type DayMetric struct {
	Day        string  `json:"day"` // YYYY-MM-DD
	ProcessKey string  `json:"processKey"`
	Started    int     `json:"started"`
	Completed  int     `json:"completed"`
	Cancelled  int     `json:"cancelled"`
	CycleHours float64 `json:"cycleHours"` // sum over completed cases
}

// Scaler is implemented by stores with archive and summary support.
type Scaler interface {
	// ArchiveCases moves up to limit cases closed before `before` (with
	// their events and work items) to the archive tables.
	ArchiveCases(ctx context.Context, before time.Time, limit int) (int, error)
	// Unarchive brings a case back with its events and work items, in the
	// transaction of the caller. It says how many cases that were.
	Unarchive(ctx context.Context, id string) (int, error)
	// RollupDaily recomputes the daily summary from `from` (a day) on.
	RollupDaily(ctx context.Context, from time.Time) error
	DailyMetrics(ctx context.Context, from, to time.Time, processKey string) ([]DayMetric, error)
	// OpenByStage counts running cases per stage (exact, any volume).
	OpenByStage(ctx context.Context, processKey string) (map[string]int, error)
}

// Reader returns a store that reads from the replica at url (writes still
// go to the primary through the original store).
func (p *Postgres) Reader(ctx context.Context, url string) (*Postgres, error) {
	r := &Postgres{Tenant: p.Tenant}
	return r, r.connect(ctx, url)
}

func (p *Postgres) ArchiveCases(ctx context.Context, before time.Time, limit int) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM cm_case WHERE tenant_id=$1 AND status IN ('completed','cancelled')
			AND (data->>'updatedAt')::timestamptz < $2 ORDER BY created_at LIMIT $3 FOR UPDATE SKIP LOCKED`, p.tenant(ctx), before, limit)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, q := range []string{
			`WITH m AS (DELETE FROM cm_event WHERE tenant_id=$1 AND case_id=ANY($2) RETURNING *)
			 INSERT INTO cm_event_archive (tenant_id,seq,case_id,at,type,node,data) SELECT tenant_id,seq,case_id,at,type,node,data FROM m ON CONFLICT DO NOTHING`,
			`WITH m AS (DELETE FROM cm_work WHERE tenant_id=$1 AND case_id=ANY($2) RETURNING *)
			 INSERT INTO cm_work_archive SELECT * FROM m ON CONFLICT DO NOTHING`,
			`DELETE FROM cm_subscription WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`WITH m AS (DELETE FROM cm_case WHERE tenant_id=$1 AND id=ANY($2) RETURNING *)
			 INSERT INTO cm_case_archive SELECT * FROM m ON CONFLICT DO NOTHING`,
		} {
			if _, err := tx.Exec(ctx, q, p.tenant(ctx), ids); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	return n, err
}

// Unarchive moves the rows: what stayed behind would count twice, and the next
// archiving would keep it and drop what is new.
func (p *Postgres) Unarchive(ctx context.Context, id string) (int, error) {
	ct, err := p.q(ctx).Exec(ctx, `WITH m AS (DELETE FROM cm_case_archive WHERE tenant_id=$1 AND id=$2 RETURNING *)
		INSERT INTO cm_case SELECT * FROM m`, p.tenant(ctx), id)
	if err != nil || ct.RowsAffected() == 0 {
		return 0, err
	}
	for _, q := range []string{
		`WITH m AS (DELETE FROM cm_work_archive WHERE tenant_id=$1 AND case_id=$2 RETURNING *)
		 INSERT INTO cm_work SELECT * FROM m`,
		`WITH m AS (DELETE FROM cm_event_archive WHERE tenant_id=$1 AND case_id=$2 RETURNING *)
		 INSERT INTO cm_event (tenant_id,seq,case_id,at,type,node,data) SELECT tenant_id,seq,case_id,at,type,node,data FROM m`,
	} {
		if err := p.exec(ctx, q, p.tenant(ctx), id); err != nil {
			return 0, err
		}
	}
	return int(ct.RowsAffected()), nil
}

func (p *Postgres) RollupDaily(ctx context.Context, from time.Time) error {
	return p.exec(ctx, `
		WITH c AS (
		  SELECT process_key, created_at, status, data FROM cm_case WHERE tenant_id=$1
		  UNION ALL
		  SELECT process_key, created_at, status, data FROM cm_case_archive WHERE tenant_id=$1
		), ends AS ( -- a case that was opened again has several
		  SELECT process_key, status AS was, (data->>'updatedAt')::timestamptz AS at,
		         extract(epoch FROM (data->>'updatedAt')::timestamptz-created_at)::float8 - coalesce((data->>'closedFor')::float8, 0) AS ran
		    FROM c WHERE status IN ('completed','cancelled')
		  UNION ALL
		  SELECT process_key, r->>'was', (r->>'closedAt')::timestamptz, (r->>'ran')::float8
		    FROM c CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(data->'reopened')='array' THEN data->'reopened' ELSE '[]'::jsonb END) r
		), days AS (
		  SELECT process_key, created_at::date AS day, count(*) AS started, 0 AS completed, 0 AS cancelled, 0::float8 AS hours
		    FROM c WHERE created_at >= date_trunc('day', $2::timestamptz) GROUP BY 1, 2
		  UNION ALL
		  SELECT process_key, at::date, 0, count(*) FILTER (WHERE was='completed'), count(*) FILTER (WHERE was='cancelled'),
		         coalesce(sum(ran/3600) FILTER (WHERE was='completed'), 0)
		    FROM ends WHERE at >= date_trunc('day', $2::timestamptz) GROUP BY 1, 2
		)
		INSERT INTO cm_metric_daily (tenant_id, day, process_key, started, completed, cancelled, cycle_hours)
		SELECT $1, day, process_key, sum(started), sum(completed), sum(cancelled), sum(hours) FROM days GROUP BY day, process_key
		ON CONFLICT (tenant_id, day, process_key) DO UPDATE SET started=EXCLUDED.started, completed=EXCLUDED.completed,
		  cancelled=EXCLUDED.cancelled, cycle_hours=EXCLUDED.cycle_hours`, p.tenant(ctx), from)
}

func (p *Postgres) DailyMetrics(ctx context.Context, from, to time.Time, processKey string) ([]DayMetric, error) {
	rows, err := p.pool.Query(ctx, `SELECT to_char(day,'YYYY-MM-DD'), process_key, started, completed, cancelled, cycle_hours
		FROM cm_metric_daily WHERE tenant_id=$1 AND day BETWEEN $2::date AND $3::date AND ($4='' OR process_key=$4) ORDER BY day`,
		p.tenant(ctx), from, to, processKey)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DayMetric, error) {
		var m DayMetric
		err := r.Scan(&m.Day, &m.ProcessKey, &m.Started, &m.Completed, &m.Cancelled, &m.CycleHours)
		return m, err
	})
}

// archived reads a row from an archive table when it left the live table.
func (p *Postgres) archivedCase(ctx context.Context, id string) (*Case, error) {
	return one[Case](ctx, p.q(ctx), `SELECT data FROM cm_case_archive WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id)
}

func (p *Postgres) OpenByStage(ctx context.Context, processKey string) (map[string]int, error) {
	rows, err := p.pool.Query(ctx, `SELECT coalesce(data->>'stage',''), count(*) FROM cm_case
		WHERE tenant_id=$1 AND status='running' AND ($2='' OR process_key=$2) AND coalesce((data->>'test')::boolean,false)=false GROUP BY 1`, p.tenant(ctx), processKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}
