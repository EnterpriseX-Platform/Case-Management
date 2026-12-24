package store

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// A list of cases is worked out over every case the person may see, so it can
// say how many there are and what they add up to. What it reads of each case
// is therefore kept small: the outside of the case and the few fields asked for.

// HeadQuery picks cases for a list. Empty fields do not filter.
type HeadQuery struct {
	Processes []string
	Statuses  []string
	App       string
	CreatedBy string
	IDs       []string // nil = not asked; empty = none
	// Year with its days: cases of that budget year, and those without one
	// that were opened in it. Without Year the days alone count.
	Year     int
	From, To *time.Time // opened from .. before
	Vars     []string   // data fields to bring along
	AllVars  bool
	Limit    int
}

func (q HeadQuery) match(c *Case) bool {
	if c.Test || len(q.Processes) > 0 && !slices.Contains(q.Processes, c.ProcessKey) || len(q.Statuses) > 0 && !slices.Contains(q.Statuses, c.Status) ||
		q.App != "" && c.App != q.App || q.CreatedBy != "" && c.OpenedBy() != q.CreatedBy || q.IDs != nil && !slices.Contains(q.IDs, c.ID) {
		return false
	}
	if q.Year != 0 && c.FiscalYear != 0 {
		return c.FiscalYear == q.Year
	}
	return (q.From == nil || !c.CreatedAt.Before(*q.From)) && (q.To == nil || c.CreatedAt.Before(*q.To))
}

// WorkHead is a piece of work as a list of cases needs it.
type WorkHead struct {
	ID, CaseID, Node, Name, Role, Queue, Assignee, CompletedBy, App string
	Status                                                          WorkStatus
	DueAt                                                           *time.Time
	// a task somebody added: no step of the flow, and who opened the case may
	// not know of it
	Extra, Open bool
	By          string // who added it
}

// CaseLists is what lists of cases ask the store.
type CaseLists interface {
	// CaseHeads returns cases, the newest first, archived ones too. Of their
	// instance only the state, the tokens and the fields asked for are there.
	CaseHeads(ctx context.Context, q HeadQuery) ([]*Case, error)
	// OpenWorkHeads is all open work, or that of one app.
	OpenWorkHeads(ctx context.Context, app string) ([]WorkHead, error)
	// WorkOf is the work a person has or had, and the open work nobody has
	// taken that waits for one of the roles.
	WorkOf(ctx context.Context, user string, roles []string) ([]WorkHead, error)
	// SearchIDs finds the cases whose text matches, the latest changed first.
	SearchIDs(ctx context.Context, q SearchQuery) ([]string, error)
	// CaseYears are the budget years cases have and when the first one was
	// opened, in one app or in all.
	CaseYears(ctx context.Context, app string) (years []int, first *time.Time, err error)
}

// ---- memory

func (m *Memory) CaseHeads(ctx context.Context, q HeadQuery) ([]*Case, error) {
	all, err := m.FindCases(ctx, CaseFilter{})
	if err != nil {
		return nil, err
	}
	out := []*Case{}
	for _, c := range all {
		if !q.match(c) {
			continue
		}
		if c.Instance != nil && !q.AllVars {
			in := *c.Instance
			in.History, in.Vars = nil, map[string]any{}
			for _, k := range q.Vars {
				if v, ok := c.Instance.Vars[k]; ok {
					in.Vars[k] = v
				}
			}
			c.Instance = &in
		}
		out = append(out, c)
		if q.Limit > 0 && len(out) >= q.Limit {
			break
		}
	}
	return out, nil
}

// HeadOf is a piece of work as lists read it.
func HeadOf(w *Work) WorkHead {
	h := WorkHead{ID: w.ID, CaseID: w.CaseID, Node: w.Node, Name: w.Name, Role: w.Role, Queue: w.Queue, Assignee: w.Assignee, CompletedBy: w.CompletedBy, App: w.App, Status: w.Status, DueAt: w.DueAt}
	if w.Extra != nil {
		h.Extra, h.By, h.Open = true, w.Extra.By, w.Extra.Open
	}
	return h
}

func (m *Memory) OpenWorkHeads(ctx context.Context, app string) ([]WorkHead, error) {
	ws, err := m.ListWork(ctx, WorkFilter{App: app, Status: []WorkStatus{WorkOpen, WorkClaimed}})
	out := []WorkHead{}
	for _, w := range ws {
		if !w.Test {
			out = append(out, HeadOf(w))
		}
	}
	return out, err
}

func (m *Memory) WorkOf(ctx context.Context, user string, roles []string) ([]WorkHead, error) {
	ws, err := m.ListWork(ctx, WorkFilter{})
	out := []WorkHead{}
	for _, w := range ws {
		if w.Assignee == user || w.CompletedBy == user || (w.Status == WorkOpen || w.Status == WorkClaimed) && w.Assignee == "" && slices.Contains(roles, w.Role) {
			out = append(out, HeadOf(w))
		}
	}
	return out, err
}

func (m *Memory) SearchIDs(ctx context.Context, q SearchQuery) ([]string, error) {
	n := q.Limit
	q.Limit = 0
	ds, err := m.SearchCases(ctx, q)
	slices.SortStableFunc(ds, func(a, b *SearchDoc) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	out := []string{}
	for _, d := range ds {
		if n > 0 && len(out) >= n {
			break
		}
		out = append(out, d.CaseID)
	}
	return out, err
}

func (m *Memory) CaseYears(ctx context.Context, app string) (out []int, first *time.Time, err error) {
	cs, err := m.FindCases(ctx, CaseFilter{App: app})
	for _, c := range cs {
		if c.Test {
			continue
		}
		if first == nil || c.CreatedAt.Before(*first) {
			first = &c.CreatedAt
		}
		if c.FiscalYear > 0 && !slices.Contains(out, c.FiscalYear) {
			out = append(out, c.FiscalYear)
		}
	}
	slices.Sort(out)
	return out, first, err
}

// ---- postgres

// CaseHeads takes each case apart once: every operator on a large document
// unpacks all of it again.
func (p *Postgres) CaseHeads(ctx context.Context, q HeadQuery) ([]*Case, error) {
	args := []any{p.tenant(ctx)}
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	w := "tenant_id=$1"
	if len(q.Processes) > 0 {
		w += " AND process_key=ANY(" + arg(q.Processes) + "::text[])"
	}
	if len(q.Statuses) > 0 {
		w += " AND status=ANY(" + arg(q.Statuses) + "::text[])"
	}
	if q.IDs != nil {
		w += " AND id=ANY(" + arg(q.IDs) + "::text[])"
	}
	days := "true"
	if q.From != nil {
		days += " AND created_at>=" + arg(*q.From)
	}
	if q.To != nil {
		days += " AND created_at<" + arg(*q.To)
	}
	if q.Year != 0 {
		w += " AND (fiscal_year=" + arg(q.Year) + " OR COALESCE(fiscal_year,0)=0 AND " + days + ")"
	} else if days != "true" {
		w += " AND " + days
	}
	vars := "i.vars"
	if !q.AllVars {
		if len(q.Vars) == 0 {
			vars = "NULL::jsonb"
		} else {
			vars = "(SELECT jsonb_object_agg(k, i.vars->k) FROM unnest(" + arg(q.Vars) + "::text[]) k WHERE i.vars ? k)"
		}
	}
	after := "COALESCE(d.test,false)=false"
	if q.App != "" {
		after += " AND d.app=" + arg(q.App)
	}
	if q.CreatedBy != "" {
		after += ` AND COALESCE(NULLIF(d.opener,''),d."createdBy")=` + arg(q.CreatedBy)
	}
	const cols = "id,number,process_key,version_id,fiscal_year,status,created_at,data"
	// OFFSET 0 keeps the documents out of the sort: only what is asked for is sorted
	sql := `SELECT * FROM (SELECT c.id,c.number,c.process_key,c.version_id,COALESCE(c.fiscal_year,0),c.status,c.created_at,
		COALESCE(d.title,''),COALESCE(d.app,''),COALESCE(d.stage,''),COALESCE(d."createdBy",''),COALESCE(d.opener,''),COALESCE(d.organization,''),d."updatedAt",COALESCE(d."closedFor",0),d.reopened,
		COALESCE(i.status,'') AS state,i.tokens,` + vars + ` AS vars
		FROM (SELECT ` + cols + ` FROM cm_case WHERE ` + w + ` UNION ALL SELECT ` + cols + ` FROM cm_case_archive WHERE ` + w + `) c
		CROSS JOIN LATERAL jsonb_to_record(c.data) AS d(title text, app text, stage text, "createdBy" text, opener text, organization text, "updatedAt" timestamptz, "closedFor" bigint, reopened jsonb, test boolean, instance jsonb)
		CROSS JOIN LATERAL jsonb_to_record(COALESCE(NULLIF(d.instance,'null'::jsonb),'{}'::jsonb)) AS i(status text, tokens jsonb, vars jsonb)
		WHERE ` + after + ` OFFSET 0) x ORDER BY x.created_at DESC, x.id DESC`
	if q.Limit > 0 {
		sql += " LIMIT " + arg(q.Limit)
	}
	rows, err := p.q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Case{}
	for rows.Next() {
		c, in := &Case{}, &engine.Instance{}
		var updated *time.Time
		var state string
		var tokens, data, again []byte
		if err := rows.Scan(&c.ID, &c.Number, &c.ProcessKey, &c.VersionID, &c.FiscalYear, &c.Status, &c.CreatedAt,
			&c.Title, &c.App, &c.Stage, &c.CreatedBy, &c.Opener, &c.Organization, &updated, &c.ClosedFor, &again, &state, &tokens, &data); err != nil {
			return nil, err
		}
		if updated != nil {
			c.UpdatedAt = *updated
		}
		if len(again) > 0 {
			if err := json.Unmarshal(again, &c.Reopened); err != nil {
				return nil, err
			}
		}
		in.ID, in.App, in.Status = c.ID, c.App, engine.InstanceStatus(state)
		if len(tokens) > 0 {
			if err := json.Unmarshal(tokens, &in.Tokens); err != nil {
				return nil, err
			}
		}
		if len(data) > 0 {
			if err := json.Unmarshal(data, &in.Vars); err != nil {
				return nil, err
			}
		}
		if in.Vars == nil {
			in.Vars = map[string]any{}
		}
		c.Instance = in
		out = append(out, c)
	}
	return out, rows.Err()
}

func (p *Postgres) workHeads(ctx context.Context, from string, args ...any) ([]WorkHead, error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT w.id,w.case_id,COALESCE(d.node,''),COALESCE(d.name,''),COALESCE(w.role,''),COALESCE(d.queue,''),COALESCE(w.assignee,''),COALESCE(d."completedBy",''),COALESCE(d.app,''),w.status,w.due_at,
		d.extra IS NOT NULL,COALESCE(d.extra->>'by',''),COALESCE((d.extra->>'open')::boolean,false)
		FROM `+from, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkHead{}
	for rows.Next() {
		var w WorkHead
		if err := rows.Scan(&w.ID, &w.CaseID, &w.Node, &w.Name, &w.Role, &w.Queue, &w.Assignee, &w.CompletedBy, &w.App, &w.Status, &w.DueAt, &w.Extra, &w.By, &w.Open); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

const workDoc = ` w CROSS JOIN LATERAL jsonb_to_record(w.data) AS d(node text, name text, queue text, "completedBy" text, app text, test boolean, extra jsonb)`

func (p *Postgres) OpenWorkHeads(ctx context.Context, app string) ([]WorkHead, error) {
	return p.workHeads(ctx, `cm_work`+workDoc+` WHERE w.tenant_id=$1 AND w.status IN ('open','claimed') AND COALESCE(d.test,false)=false AND ($2='' OR d.app=$2) ORDER BY w.created_at`, p.tenant(ctx), app)
}

func (p *Postgres) WorkOf(ctx context.Context, user string, roles []string) ([]WorkHead, error) {
	if roles == nil {
		roles = []string{}
	}
	const mine = ` WHERE tenant_id=$1 AND (assignee=$2 OR data->>'completedBy'=$2`
	return p.workHeads(ctx, `(SELECT * FROM cm_work`+mine+` OR status IN ('open','claimed') AND COALESCE(assignee,'')='' AND role=ANY($3::text[]))
		UNION ALL SELECT * FROM cm_work_archive`+mine+`))`+workDoc, p.tenant(ctx), user, roles)
}

func (p *Postgres) SearchIDs(ctx context.Context, q SearchQuery) ([]string, error) {
	where, args := searchWhere(p.tenant(ctx), q)
	args = append(args, max(q.Limit, 1))
	rows, err := p.q(ctx).Query(ctx, `SELECT case_id FROM cm_search WHERE `+where+` ORDER BY updated_at DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (p *Postgres) CaseYears(ctx context.Context, app string) (out []int, first *time.Time, err error) {
	rows, err := p.q(ctx).Query(ctx, `SELECT COALESCE(fiscal_year,0),min(created_at) FROM cm_case WHERE tenant_id=$1 AND ($2='' OR data->>'app'=$2)
		AND COALESCE(data->>'test','')<>'true' GROUP BY 1 ORDER BY 1`, p.tenant(ctx), app)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var y int
		var at time.Time
		if err := rows.Scan(&y, &at); err != nil {
			return nil, nil, err
		}
		if y > 0 {
			out = append(out, y)
		}
		if first == nil || at.Before(*first) {
			first = &at
		}
	}
	return out, first, rows.Err()
}
