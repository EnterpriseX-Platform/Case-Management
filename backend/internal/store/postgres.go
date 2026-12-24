package store

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	pool   *pgxpool.Pool
	Tenant string

	limited atomic.Bool // work as the role cm_app instead of the login account
}

func NewPostgres(ctx context.Context, url, tenant string) (*Postgres, error) {
	if tenant == "" {
		tenant = "default"
	}
	p := &Postgres{Tenant: tenant}
	return p, p.connect(ctx, url)
}

// connect opens the pool. Every connection handed out carries the caller's
// tenant in the cm.tenant setting, which the row-level security policies
// (migration 021) compare with each row: a query that forgot its tenant
// condition still cannot reach another tenant's rows.
func (p *Postgres) connect(ctx context.Context, url string) error {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return err
	}
	cfg.PrepareConn = func(ctx context.Context, c *pgx.Conn) (bool, error) {
		if data := c.PgConn().CustomData(); p.limited.Load() && data["role"] == nil {
			if _, err := c.Exec(ctx, "SET ROLE cm_app"); err != nil {
				return false, err
			}
			data["role"] = appRole
		}
		return true, setTenant(ctx, c, p.tenant(ctx))
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return err
	}
	p.pool = pool
	return p.restrict(ctx) // a database that is already migrated
}

const connTenant = "cm.tenant"

const appRole = "cm_app"

// restrict makes every connection handed out from now on work as cm_app
// (created by migration 021), when that role is usable in this database.
func (p *Postgres) restrict(ctx context.Context) error {
	var ok bool
	// from PostgreSQL 16 a member may lack the right to work as the role
	err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_roles r WHERE r.rolname='cm_app' AND NOT r.rolsuper AND NOT r.rolbypassrls
		AND pg_has_role(session_user, r.oid, CASE WHEN current_setting('server_version_num')::int >= 160000 THEN 'SET' ELSE 'MEMBER' END)
		AND has_table_privilege(r.oid, to_regclass('cm_doc'), 'SELECT,INSERT,UPDATE,DELETE'))`).Scan(&ok)
	if err == nil && ok {
		p.limited.Store(true)
	}
	return err
}

// allTenants opens every tenant's rows to one connection (migrations only).
const allTenants = "*"

// setTenant sets the connection's tenant, when it is not already that one.
func setTenant(ctx context.Context, c *pgx.Conn, tenant string) error {
	data := c.PgConn().CustomData()
	if data[connTenant] == tenant {
		return nil
	}
	delete(data, connTenant)
	if _, err := c.Exec(ctx, "SELECT set_config('cm.tenant', $1, false)", tenant); err != nil {
		return err
	}
	data[connTenant] = tenant
	return nil
}

// RowSecurity reports whether the database enforces tenant separation for the
// account in use (superusers and BYPASSRLS accounts are never restricted).
func (p *Postgres) RowSecurity(ctx context.Context) (bool, error) {
	var free bool
	err := p.pool.QueryRow(ctx, `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname=current_user`).Scan(&free)
	return !free, err
}

// Migrate applies schema scripts that were not applied yet, under a
// cluster-wide advisory lock. Applied scripts are recorded, so replicas that
// start later run no DDL at all and never lock tables other replicas use.
// Scripts are idempotent, so a database created before the record existed
// simply records them on the next start.
func (p *Postgres) Migrate(ctx context.Context, scripts ...string) error {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "RESET ROLE"); err != nil {
		return err
	}
	delete(conn.Conn().PgConn().CustomData(), "role")
	if err := setTenant(ctx, conn.Conn(), allTenants); err != nil { // the next user of the connection sets its own
		return err
	}
	const lockKey = 0x636d6d6967 // "cmmig"
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lockKey); err != nil {
		return err
	}
	defer conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", lockKey)
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS cm_migration (
		no int PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	for i, sql := range scripts {
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(sql)))
		var have string
		err := conn.QueryRow(ctx, `SELECT checksum FROM cm_migration WHERE no=$1`, i+1).Scan(&have)
		if err == nil {
			continue // applied (a later edit of an applied script is not re-run)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := conn.Exec(ctx, sql); err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO cm_migration(no, checksum) VALUES($1,$2)`, i+1, sum); err != nil {
			return err
		}
	}
	return p.restrict(ctx)
}

func (p *Postgres) Close() { p.pool.Close() }

type txKey struct{}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (p *Postgres) q(ctx context.Context) querier {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		// a transaction may work for another tenant for a while (platform records);
		// on failure the policies hide the rows, so nothing leaks
		_ = setTenant(ctx, tx.Conn(), p.tenant(ctx))
		return tx
	}
	return p.pool
}

func (p *Postgres) Tx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return fn(ctx)
	}
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	// a rollback also undoes a change of cm.tenant made inside: forget it, so
	// that the next user of the connection sets its own
	defer delete(conn.Conn().PgConn().CustomData(), connTenant)
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && (pe.Code == "40P01" || pe.Code == "40001") { // two waited for each other: this one is undone and may try again
		return fmt.Errorf("%w (%s)", ErrStale, pe.Message)
	}
	return err
}

func js(v any) []byte { b, _ := json.Marshal(v); return b }

func one[T any](ctx context.Context, q querier, sql string, args ...any) (*T, error) {
	var raw []byte
	if err := q.QueryRow(ctx, sql, args...).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var v T
	return &v, json.Unmarshal(raw, &v)
}

func many[T any](ctx context.Context, q querier, sql string, args ...any) ([]*T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*T
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		out = append(out, &v)
	}
	return out, rows.Err()
}

func (p *Postgres) exec(ctx context.Context, sql string, args ...any) error {
	_, err := p.q(ctx).Exec(ctx, sql, args...)
	return err
}

// putKeyed saves into one of the tables whose rows have a key and an id: the
// id the row has goes to id.
func (p *Postgres) putKeyed(ctx context.Context, table, key string, v any, id *string) error {
	return p.q(ctx).QueryRow(ctx, `INSERT INTO `+table+`(tenant_id,key,data) VALUES($1,$2,$3)
		ON CONFLICT (tenant_id,key) DO UPDATE SET data=EXCLUDED.data RETURNING coalesce(id,'')`, p.tenant(ctx), key, js(v)).Scan(id)
}

func (p *Postgres) PutProcess(ctx context.Context, d *ProcessDef) error {
	return p.putKeyed(ctx, "cm_process", d.Key, d, &d.ID)
}
func (p *Postgres) GetProcess(ctx context.Context, key string) (*ProcessDef, error) {
	return one[ProcessDef](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_process WHERE tenant_id=$1 AND key=$2`, p.tenant(ctx), key)
}
func (p *Postgres) ListProcesses(ctx context.Context) ([]*ProcessDef, error) {
	return many[ProcessDef](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_process WHERE tenant_id=$1 ORDER BY key`, p.tenant(ctx))
}

func (p *Postgres) PutVersion(ctx context.Context, v *Version) error {
	return p.exec(ctx, `INSERT INTO cm_version(tenant_id,id,process_key,no,status,fiscal_year,checksum,data)
		VALUES($1,$2,$3,$4,$5,NULLIF($6,0),$7,$8)
		ON CONFLICT (tenant_id,id) DO UPDATE SET status=EXCLUDED.status, fiscal_year=EXCLUDED.fiscal_year,
		checksum=EXCLUDED.checksum, data=EXCLUDED.data`,
		p.tenant(ctx), v.ID, v.ProcessKey, v.No, v.Status, v.FiscalYear, v.Checksum, js(v))
}
func (p *Postgres) GetVersion(ctx context.Context, id string) (*Version, error) {
	return one[Version](ctx, p.q(ctx), `SELECT data FROM cm_version WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id)
}
func (p *Postgres) ListVersions(ctx context.Context, key string) ([]*Version, error) {
	return many[Version](ctx, p.q(ctx), `SELECT data FROM cm_version WHERE tenant_id=$1 AND ($2='' OR process_key=$2) ORDER BY no DESC`, p.tenant(ctx), key)
}

func (p *Postgres) PutBindings(ctx context.Context, vid string, b []Binding) error {
	return p.exec(ctx, `INSERT INTO cm_binding(tenant_id,version_id,data) VALUES($1,$2,$3)
		ON CONFLICT (tenant_id,version_id) DO UPDATE SET data=EXCLUDED.data`, p.tenant(ctx), vid, js(b))
}
func (p *Postgres) GetBindings(ctx context.Context, vid string) ([]Binding, error) {
	v, err := one[[]Binding](ctx, p.q(ctx), `SELECT data FROM cm_binding WHERE tenant_id=$1 AND version_id=$2`, p.tenant(ctx), vid)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return *v, nil
}

func (p *Postgres) PutForm(ctx context.Context, f *Form) error {
	return p.putKeyed(ctx, "cm_form", f.Key, f, &f.ID)
}
func (p *Postgres) GetForm(ctx context.Context, key string) (*Form, error) {
	return one[Form](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_form WHERE tenant_id=$1 AND key=$2`, p.tenant(ctx), key)
}
func (p *Postgres) ListForms(ctx context.Context) ([]*Form, error) {
	return many[Form](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_form WHERE tenant_id=$1 ORDER BY key`, p.tenant(ctx))
}

func (p *Postgres) PutScreen(ctx context.Context, s *Screen) error {
	return p.putKeyed(ctx, "cm_screen", s.Key, s, &s.ID)
}
func (p *Postgres) GetScreen(ctx context.Context, key string) (*Screen, error) {
	return one[Screen](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_screen WHERE tenant_id=$1 AND key=$2`, p.tenant(ctx), key)
}
func (p *Postgres) ListScreens(ctx context.Context) ([]*Screen, error) {
	return many[Screen](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_screen WHERE tenant_id=$1 ORDER BY key`, p.tenant(ctx))
}

// PutCase inserts a new case or updates it only if nobody else changed it
// since it was read (optimistic locking on revision). On success c.Revision
// is bumped; on a lost race ErrStale is returned.
func (p *Postgres) PutCase(ctx context.Context, c *Case) error {
	return p.putCase(ctx, c, c.Erased != nil)
}

// putCase with whole leaves nothing of what was there, not even what this
// server does not know (unknown.go): for data that must be gone.
func (p *Postgres) putCase(ctx context.Context, c *Case, whole bool) error {
	next := c.Revision + 1
	c.Revision = next
	data := js(c)
	c.Revision = next - 1
	var tag pgconn.CommandTag
	var err error
	if next == 1 {
		tag, err = p.q(ctx).Exec(ctx, `INSERT INTO cm_case(tenant_id,id,number,process_key,version_id,fiscal_year,parent_id,status,created_at,revision,data)
			VALUES($1,$2,$3,$4,$5,NULLIF($6,0),NULLIF($7,''),$8,$9,1,$10) ON CONFLICT (tenant_id,id) DO NOTHING`,
			p.tenant(ctx), c.ID, c.Number, c.ProcessKey, c.VersionID, c.FiscalYear, c.ParentID, c.Status, c.CreatedAt, data)
	} else {
		tag, err = p.q(ctx).Exec(ctx, `UPDATE cm_case SET version_id=$3, status=$4, revision=$5, number=$8, data=CASE WHEN $9 THEN $6::jsonb
			ELSE (data - $10::text[]) || $6::jsonb || CASE WHEN jsonb_typeof(data->'instance')='object' AND jsonb_typeof($6::jsonb->'instance')='object'
				THEN jsonb_build_object('instance', ((data->'instance') - $11::text[]) || ($6::jsonb->'instance')) ELSE '{}'::jsonb END END
			WHERE tenant_id=$1 AND id=$2 AND revision=$7`, p.tenant(ctx), c.ID, c.VersionID, c.Status, next, data, next-1, c.Number, whole, caseFields, instanceFields)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStale
	}
	c.Revision = next
	return nil
}
func (p *Postgres) GetCase(ctx context.Context, id string) (*Case, error) {
	c, err := one[Case](ctx, p.q(ctx), `SELECT data FROM cm_case WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id)
	if errors.Is(err, ErrNotFound) {
		return p.archivedCase(ctx, id) // closed long ago: read-only from the archive
	}
	return c, err
}
func (p *Postgres) ListCases(ctx context.Context, key, vid string, limit int) ([]*Case, error) {
	return p.FindCases(ctx, CaseFilter{ProcessKey: key, VersionID: vid, Limit: limit})
}
func (p *Postgres) FindCases(ctx context.Context, f CaseFilter) ([]*Case, error) {
	w, args := "tenant_id=$1", []any{p.tenant(ctx)}
	add := func(cond string, vals ...any) {
		for _, v := range vals {
			args = append(args, v)
			cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), 1)
		}
		w += " AND " + cond
	}
	if f.ProcessKey != "" {
		add("process_key=?", f.ProcessKey)
	}
	if f.VersionID != "" {
		add("version_id=?", f.VersionID)
	}
	if f.ParentID != "" {
		add("parent_id=?", f.ParentID)
	}
	if f.Number != "" {
		add("(number=? OR upper(number)=upper(?))", f.Number, f.Number)
	}
	if f.Status != "" {
		add("status=?", f.Status)
	}
	if f.App != "" {
		add("data->>'app'=?", f.App)
	}
	if f.Stage != "" {
		add("data->>'stage'=?", f.Stage)
	}
	if f.CreatedBy != "" {
		add("coalesce(nullif(data->>'opener',''),data->>'createdBy')=?", f.CreatedBy)
	}
	if f.FiscalYear != 0 {
		add("fiscal_year=?", f.FiscalYear)
	}
	if f.Test != nil {
		add("coalesce((data->>'test')::boolean,false)=?", *f.Test)
	}
	if f.Text != "" {
		add("(number ILIKE ? OR data->>'title' ILIKE ?)", likeArg(f.Text), likeArg(f.Text))
	}
	if f.BeforeID != "" {
		add("(created_at,id)<(?,?)", f.BeforeAt, f.BeforeID)
	}
	sql := "SELECT data FROM cm_case WHERE " + w + " ORDER BY created_at DESC, id DESC"
	if f.Limit > 0 {
		args = append(args, f.Limit)
		sql += " LIMIT $" + strconv.Itoa(len(args))
	}
	return many[Case](ctx, p.q(ctx), sql, args...)
}
func (p *Postgres) NextCaseNumber(ctx context.Context, prefix string) (int, error) {
	var n int
	err := p.q(ctx).QueryRow(ctx, `INSERT INTO cm_case_seq(tenant_id,prefix,value) VALUES($1,$2,1)
		ON CONFLICT (tenant_id,prefix) DO UPDATE SET value=cm_case_seq.value+1 RETURNING value`, p.tenant(ctx), prefix).Scan(&n)
	return n, err
}

func (p *Postgres) PutWork(ctx context.Context, w *Work) error {
	open := w.Status == WorkOpen || w.Status == WorkClaimed
	sla := open && ((w.GoalAt != nil && !w.GoalDone) || (w.DueAt != nil && !w.DeadlineDone) || w.RemindAt != nil)
	// no token guards a task that was added: once it is over it stays so
	ct, err := p.q(ctx).Exec(ctx, `INSERT INTO cm_work(tenant_id,id,case_id,role,assignee,status,due_at,created_at,goal_at,sla_open,data)
		VALUES($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,$9,$10,$11)
		ON CONFLICT (tenant_id,id) DO UPDATE SET role=EXCLUDED.role, assignee=EXCLUDED.assignee,
		status=EXCLUDED.status, due_at=EXCLUDED.due_at, goal_at=EXCLUDED.goal_at, sla_open=EXCLUDED.sla_open, data=(cm_work.data - $12::text[]) || EXCLUDED.data
		WHERE NOT (cm_work.data ? 'extra' AND cm_work.status IN ('done','cancelled') AND EXCLUDED.status IN ('open','claimed'))`,
		p.tenant(ctx), w.ID, w.CaseID, w.Role, w.Assignee, w.Status, w.DueAt, w.CreatedAt, w.GoalAt, sla, js(w), workFields)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrStale
	}
	return err
}

func (p *Postgres) PutWorkDraft(ctx context.Context, id string, draft map[string]any, by, page string, at time.Time) error {
	if draft == nil {
		draft = map[string]any{}
	}
	ct, err := p.q(ctx).Exec(ctx, `UPDATE cm_work SET data = data || jsonb_build_object('draft', $3::jsonb, 'draftAt', $4::text, 'draftBy', $5::text, 'draftPage', $6::text)
		WHERE tenant_id=$1 AND id=$2 AND status IN ('open','claimed')`, p.tenant(ctx), id, js(draft), at.Format(time.RFC3339Nano), by, page)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) GetWork(ctx context.Context, id string) (*Work, error) {
	return one[Work](ctx, p.q(ctx), `SELECT data FROM cm_work WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id)
}
func (p *Postgres) ListWork(ctx context.Context, f WorkFilter) ([]*Work, error) {
	st := make([]string, len(f.Status))
	for i, s := range f.Status {
		st[i] = string(s)
	}
	all := f.Assignee == "" && len(f.Roles) == 0
	star := false
	for _, r := range f.Roles {
		star = star || r == "*"
	}
	if f.CaseID != "" { // a case page also shows work of archived cases
		ws, err := p.listWork(ctx, "cm_work", f, all, star, st)
		if err != nil || len(ws) > 0 {
			return ws, err
		}
		return p.listWork(ctx, "cm_work_archive", f, all, star, st)
	}
	return p.listWork(ctx, "cm_work", f, all, star, st)
}

func (p *Postgres) listWork(ctx context.Context, table string, f WorkFilter, all, star bool, st []string) ([]*Work, error) {
	return many[Work](ctx, p.q(ctx), `SELECT data FROM `+table+` WHERE tenant_id=$1
		AND ($2='' OR case_id=$2)
		AND (cardinality($3::text[])=0 OR status=ANY($3))
		AND (cardinality($9::text[]) IS NULL OR cardinality($9::text[])=0 OR case_id=ANY($9))
		AND ($11='' OR data->>'app'=$11)
		AND (NOT $12 OR data ? 'extra')
		AND CASE WHEN $10 THEN assignee<>$5 AND role<>'' AND ($6 OR role=ANY($7))
			ELSE $4 OR ($5<>'' AND assignee=$5) OR (assignee IS NULL AND ($6 OR role=ANY($7))) END
		ORDER BY due_at NULLS LAST, created_at LIMIT NULLIF($8,0)`, p.tenant(ctx), f.CaseID, st, all, f.Assignee, star, f.Roles, f.Limit, f.CaseIDs, f.Held, f.App, f.Extra)
}

func (p *Postgres) PutTimer(ctx context.Context, t *engine.Timer) error {
	return p.exec(ctx, `INSERT INTO cm_timer(tenant_id,id,instance_id,token_id,due_at,data) VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id,id) DO UPDATE SET due_at=EXCLUDED.due_at, data=(cm_timer.data - $7::text[]) || EXCLUDED.data`,
		p.tenant(ctx), t.ID, t.InstanceID, t.TokenID, t.DueAt, js(t), timerFields)
}
func (p *Postgres) DeleteTimersByToken(ctx context.Context, iid, tid string) error {
	return p.exec(ctx, `DELETE FROM cm_timer WHERE tenant_id=$1 AND instance_id=$2 AND token_id=$3`, p.tenant(ctx), iid, tid)
}
func (p *Postgres) DueTimers(ctx context.Context, now time.Time, limit int) ([]*engine.Timer, error) {
	// SKIP LOCKED lets several server replicas share the timer queue.
	return many[engine.Timer](ctx, p.q(ctx), `SELECT data FROM cm_timer WHERE tenant_id=$1 AND due_at<=$2
		ORDER BY due_at LIMIT $3 FOR UPDATE SKIP LOCKED`, p.tenant(ctx), now, limit)
}
func (p *Postgres) ListTimers(ctx context.Context, iid string) ([]*engine.Timer, error) {
	return many[engine.Timer](ctx, p.q(ctx), `SELECT data FROM cm_timer WHERE tenant_id=$1 AND instance_id=$2 ORDER BY due_at`, p.tenant(ctx), iid)
}

func (p *Postgres) DeleteTimer(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_timer WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), id)
}

func (p *Postgres) PutImport(ctx context.Context, j *ImportJob) error {
	return p.exec(ctx, `INSERT INTO cm_import(tenant_id,id,created_at,data) VALUES($1,$2,$3,$4)
		ON CONFLICT (tenant_id,id) DO UPDATE SET data=EXCLUDED.data`, p.tenant(ctx), j.ID, j.CreatedAt, js(j))
}
func (p *Postgres) ListImports(ctx context.Context) ([]*ImportJob, error) {
	return many[ImportJob](ctx, p.q(ctx), `SELECT data FROM cm_import WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 200`, p.tenant(ctx))
}

var _ Store = (*Postgres)(nil)
var _ Store = (*Memory)(nil)
var _ = fmt.Sprintf

type tenantKey struct{}

// WithTenant scopes a request to a tenant: every query the store runs with
// this context reads and writes that tenant's rows only.
func WithTenant(ctx context.Context, tenant string) context.Context {
	return context.WithValue(ctx, tenantKey{}, tenant)
}

// TenantOf is the tenant a context is scoped to ("" when none).
func TenantOf(ctx context.Context) string {
	t, _ := ctx.Value(tenantKey{}).(string)
	return t
}

// tenant is the request's tenant, or the store's default one.
func (p *Postgres) tenant(ctx context.Context) string {
	if t := TenantOf(ctx); t != "" {
		return t
	}
	return p.Tenant
}
