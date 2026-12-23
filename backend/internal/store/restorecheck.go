package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// RestoreChecker is what a check of a restored backup asks the database.
type RestoreChecker interface {
	// RowCounts counts the tenant's rows in every table of the application.
	RowCounts(ctx context.Context) (map[string]int64, error)
	// SampleFiles picks files with contents: the newest, and others by chance.
	SampleFiles(ctx context.Context, limit int) ([]*FileMeta, error)
	// LastWritten is the time of the newest entry of the audit trail.
	LastWritten(ctx context.Context) (time.Time, error)
}

func (p *Postgres) RowCounts(ctx context.Context) (map[string]int64, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT c.relname FROM pg_class c JOIN pg_attribute a ON a.attrelid=c.oid AND a.attname='tenant_id' AND NOT a.attisdropped
		WHERE c.relkind IN ('r','p') AND NOT c.relispartition AND c.relname LIKE 'cm\_%' AND c.relnamespace=current_schema()::regnamespace ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, n := range names {
		var c int64
		if err := p.q(ctx).QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{n}.Sanitize()+` WHERE tenant_id=$1`, p.tenant(ctx)).Scan(&c); err != nil {
			return nil, err
		}
		out[n] = c
	}
	return out, nil
}

func (p *Postgres) SampleFiles(ctx context.Context, limit int) ([]*FileMeta, error) {
	return p.fileRows(ctx, `WITH f AS (SELECT id, data, uploaded_at FROM cm_file WHERE tenant_id=$1 AND NOT deleted)
		SELECT data, NULL::text FROM (SELECT * FROM (SELECT * FROM f ORDER BY uploaded_at DESC LIMIT $2/2+1) a UNION (SELECT * FROM f ORDER BY random() LIMIT $2)) x LIMIT $2`, p.tenant(ctx), limit)
}

func (p *Postgres) LastWritten(ctx context.Context) (time.Time, error) {
	var t *time.Time
	err := p.q(ctx).QueryRow(ctx, `SELECT max(at) FROM cm_audit WHERE tenant_id=$1`, p.tenant(ctx)).Scan(&t)
	if t == nil {
		return time.Time{}, err
	}
	return *t, err
}
