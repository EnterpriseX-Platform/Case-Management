package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (p *Postgres) PutFile(ctx context.Context, f *FileMeta) error {
	text := f.Text
	meta := *f
	meta.Text = ""
	return p.exec(ctx, `INSERT INTO cm_file(tenant_id,id,case_id,uploaded_at,deleted,data,text)
		VALUES($1,$2,NULLIF($3,''),$4,$5,$6,$7)
		ON CONFLICT (tenant_id,id) DO UPDATE SET case_id=EXCLUDED.case_id, deleted=EXCLUDED.deleted, data=EXCLUDED.data, text=EXCLUDED.text`,
		p.tenant(ctx), f.ID, f.CaseID, f.UploadedAt, f.Deleted, js(&meta), text)
}

func (p *Postgres) GetFile(ctx context.Context, id string) (*FileMeta, error) {
	var f FileMeta
	var text *string
	err := p.q(ctx).QueryRow(ctx, `SELECT data, text FROM cm_file WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id).Scan(&f, &text)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if text != nil {
		f.Text = *text
	}
	return &f, err
}

func (p *Postgres) ListFiles(ctx context.Context, caseID string) ([]*FileMeta, error) {
	return p.fileRows(ctx, `SELECT data, text FROM cm_file WHERE tenant_id=$1 AND case_id=$2 ORDER BY uploaded_at`, p.tenant(ctx), caseID)
}

func (p *Postgres) FilesOfCases(ctx context.Context, caseIDs []string) ([]*FileMeta, error) {
	return p.fileRows(ctx, `SELECT data, NULL::text FROM cm_file WHERE tenant_id=$1 AND case_id<>'' AND case_id=ANY($2) ORDER BY uploaded_at`, p.tenant(ctx), caseIDs)
}

func (p *Postgres) UnscannedFiles(ctx context.Context, limit int) ([]*FileMeta, error) {
	return p.fileRows(ctx, `SELECT data, NULL::text FROM cm_file WHERE tenant_id=$1 AND data->>'scan'='pending' AND NOT deleted
		ORDER BY uploaded_at LIMIT $2`, p.tenant(ctx), limit)
}

func (p *Postgres) DeleteBlob(ctx context.Context, id string) error {
	return p.exec(ctx, `UPDATE cm_file SET content=NULL WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id)
}

func (p *Postgres) fileRows(ctx context.Context, sql string, args ...any) ([]*FileMeta, error) {
	rows, err := p.q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*FileMeta
	for rows.Next() {
		var f FileMeta
		var text *string
		if err := rows.Scan(&f, &text); err != nil {
			return nil, err
		}
		if text != nil {
			f.Text = *text
		}
		out = append(out, &f)
	}
	return out, rows.Err()
}

func (p *Postgres) PutBlob(ctx context.Context, id string, data []byte) error {
	tag, err := p.q(ctx).Exec(ctx, `UPDATE cm_file SET content=$3 WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id, data)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound // the metadata row is written first
	}
	return err
}

func (p *Postgres) GetBlob(ctx context.Context, id string) ([]byte, error) {
	var b []byte
	err := p.q(ctx).QueryRow(ctx, `SELECT content FROM cm_file WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && b == nil {
		return nil, ErrNotFound
	}
	return b, err
}

func (p *Postgres) PutSearchDoc(ctx context.Context, d *SearchDoc) error {
	return p.exec(ctx, `INSERT INTO cm_search(tenant_id,case_id,process_key,status,created_at,updated_at,revision,body)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id,case_id) DO UPDATE SET process_key=EXCLUDED.process_key, status=EXCLUDED.status,
		updated_at=EXCLUDED.updated_at, revision=EXCLUDED.revision, body=EXCLUDED.body`,
		p.tenant(ctx), d.CaseID, d.ProcessKey, d.Status, d.CreatedAt, d.UpdatedAt, d.Revision, d.Body)
}

func (p *Postgres) MarkSearchStale(ctx context.Context, caseID string) error {
	return p.exec(ctx, `UPDATE cm_search SET revision=-1 WHERE tenant_id=$1 AND case_id=$2`, p.tenant(ctx), caseID)
}

func (p *Postgres) StaleSearch(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := p.q(ctx).Query(ctx, `SELECT c.id FROM cm_case c
		LEFT JOIN cm_search s ON s.tenant_id=c.tenant_id AND s.case_id=c.id
		WHERE c.tenant_id=$1 AND (s.case_id IS NULL OR s.revision <> c.revision) LIMIT $2`, p.tenant(ctx), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// likeArg escapes LIKE wildcards in a search term.
func likeArg(t string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(t) + "%"
}

// searchWhere is the condition a query stands for, and its values.
func searchWhere(tenant string, q SearchQuery) (string, []any) {
	args := []any{tenant}
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	where := []string{"tenant_id=$1"}
	for _, g := range q.Groups {
		var alt []string
		for _, t := range g {
			alt = append(alt, "body ILIKE "+arg(likeArg(t)))
		}
		where = append(where, "("+strings.Join(alt, " OR ")+")")
	}
	for _, t := range q.Not {
		where = append(where, "body NOT ILIKE "+arg(likeArg(t)))
	}
	if q.ProcessKey != "" {
		where = append(where, "process_key="+arg(q.ProcessKey))
	}
	if q.Status != "" {
		where = append(where, "status="+arg(q.Status))
	}
	if q.From != nil {
		where = append(where, "created_at>="+arg(*q.From))
	}
	if q.To != nil {
		where = append(where, "created_at<"+arg(*q.To))
	}
	return strings.Join(where, " AND "), args
}

// SearchCases matches terms with ILIKE, served by the trigram GIN index
// (pg_trgm), so partial words match in scripts without spaces. Ranked by
// word similarity to the query, then recency.
func (p *Postgres) SearchCases(ctx context.Context, q SearchQuery) ([]*SearchDoc, error) {
	w, args := searchWhere(p.tenant(ctx), q)
	args = append(args, q.Raw)
	raw := fmt.Sprintf("$%d", len(args))
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	args = append(args, limit)
	sql := `SELECT case_id,process_key,status,created_at,updated_at,revision,body FROM cm_search WHERE ` + w +
		` ORDER BY word_similarity(` + raw + `, body) + 0.3 / (1 + extract(epoch FROM now() - updated_at) / 2592000) DESC LIMIT ` + fmt.Sprintf("$%d", len(args))
	rows, err := p.q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SearchDoc
	for rows.Next() {
		var d SearchDoc
		if err := rows.Scan(&d.CaseID, &d.ProcessKey, &d.Status, &d.CreatedAt, &d.UpdatedAt, &d.Revision, &d.Body); err != nil {
			return nil, err
		}
		out = append(out, &d)
	}
	return out, rows.Err()
}

var _ FileStore = (*Postgres)(nil)
var _ Searcher = (*Postgres)(nil)
