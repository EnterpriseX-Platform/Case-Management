package store

import (
	"context"
	"time"
)

// SystemFacts is how much there is of the tenant's data, and how its mail stands.
type SystemFacts struct {
	Cases     int64            `json:"cases"`
	People    int64            `json:"people"`
	Files     map[string]Sizes `json:"files"`  // by where they are kept: db | dir | s3
	ToScan    int64            `json:"toScan"` // files waiting for the virus check
	Waiting   int64            `json:"waiting"`
	Oldest    *time.Time       `json:"oldest,omitempty"` // since when the first e-mail waits
	Failed    int64            `json:"failed"`
	LastError string           `json:"lastError,omitempty"` // of an e-mail that was not sent
}

type Sizes struct {
	N     int64 `json:"n"`
	Bytes int64 `json:"bytes"`
}

// SystemState is asked by the page about the system.
type SystemState interface {
	SystemFacts(ctx context.Context) (*SystemFacts, error)
	// DatabaseSize is of the whole database, all tenants together.
	DatabaseSize(ctx context.Context) (bytes int64, version string, err error)
}

func (p *Postgres) SystemFacts(ctx context.Context) (*SystemFacts, error) {
	f, t := &SystemFacts{Files: map[string]Sizes{}}, p.tenant(ctx)
	if err := p.q(ctx).QueryRow(ctx, `SELECT (SELECT count(*) FROM cm_case WHERE tenant_id=$1)+(SELECT count(*) FROM cm_case_archive WHERE tenant_id=$1),
		(SELECT count(*) FROM cm_doc WHERE tenant_id=$1 AND kind='user'),
		(SELECT count(*) FROM cm_file WHERE tenant_id=$1 AND NOT deleted AND data->>'scan'='pending'),
		(SELECT count(*) FROM cm_outbox WHERE tenant_id=$1 AND status<>'failed' AND data->>'kind'='email'),
		(SELECT min((data->>'createdAt')::timestamptz) FROM cm_outbox WHERE tenant_id=$1 AND status<>'failed' AND data->>'kind'='email'),
		(SELECT count(*) FROM cm_outbox WHERE tenant_id=$1 AND status='failed' AND data->>'kind'='email'),
		coalesce((SELECT data->>'lastError' FROM cm_outbox WHERE tenant_id=$1 AND data->>'kind'='email' AND data->>'lastError'<>'' ORDER BY next_run_at DESC LIMIT 1),'')`, t).
		Scan(&f.Cases, &f.People, &f.ToScan, &f.Waiting, &f.Oldest, &f.Failed, &f.LastError); err != nil {
		return nil, err
	}
	rows, err := p.q(ctx).Query(ctx, `SELECT coalesce(data->>'storage',''), count(*), coalesce(sum((data->>'size')::bigint),0)::bigint
		FROM cm_file WHERE tenant_id=$1 AND NOT deleted GROUP BY 1`, t)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var x Sizes
		if err := rows.Scan(&k, &x.N, &x.Bytes); err != nil {
			return nil, err
		}
		f.Files[k] = x
	}
	return f, rows.Err()
}

func (p *Postgres) DatabaseSize(ctx context.Context) (n int64, version string, err error) {
	err = p.q(ctx).QueryRow(ctx, `SELECT pg_database_size(current_database()), current_setting('server_version')`).Scan(&n, &version)
	return
}

func (m *Memory) SystemFacts(ctx context.Context) (*SystemFacts, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	f := &SystemFacts{Cases: int64(len(m.cases)), People: int64(len(m.wk().users)), Files: map[string]Sizes{}}
	for _, x := range m.fl().files {
		if x.Deleted {
			continue
		}
		z := f.Files[x.Storage]
		f.Files[x.Storage] = Sizes{z.N + 1, z.Bytes + x.Size}
		if x.Scan == "pending" {
			f.ToScan++
		}
	}
	for _, o := range m.wk().outbox {
		switch {
		case o.Kind != "email":
			continue
		case o.Status == "failed":
			f.Failed++
		default:
			f.Waiting++
			if f.Oldest == nil || o.CreatedAt.Before(*f.Oldest) {
				at := o.CreatedAt
				f.Oldest = &at
			}
		}
		if o.LastError != "" {
			f.LastError = o.LastError
		}
	}
	return f, nil
}

func (m *Memory) DatabaseSize(context.Context) (int64, string, error) { return 0, "", nil }
