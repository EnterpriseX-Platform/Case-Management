package store

import (
	"context"
	"slices"
	"strings"
	"time"
)

// Hold keeps a case from being destroyed or erased, e.g. while a court case
// is open.
type Hold struct {
	By     string    `json:"by"`
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

// Erasure is what stays of a case whose data was destroyed.
type Erasure struct {
	At         time.Time `json:"at"`
	By         string    `json:"by"`                   // who approved it
	AskedBy    string    `json:"askedBy,omitempty"`    // who asked for it
	Reason     string    `json:"reason"`               // why
	Request    string    `json:"request,omitempty"`    // entry in the register of destruction
	Files      int       `json:"files,omitempty"`      // files destroyed with it
	Withdrawal string    `json:"withdrawal,omitempty"` // purpose whose consent was taken back
}

// PrivacyStore reaches a case's data wherever it is kept: the live tables,
// the archive and every copy.
type PrivacyStore interface {
	// CasesOfPerson lists every case a person opened, archived ones too.
	CasesOfPerson(ctx context.Context, user string) ([]*Case, error)
	// ClosedBefore lists closed cases of a type that did not change since.
	ClosedBefore(ctx context.Context, processKey string, before time.Time, limit int) ([]*Case, error)
	// RewriteCase stores a changed case where it is, live or archived.
	RewriteCase(ctx context.Context, c *Case) error
	// EraseCopies removes a case's data from everywhere but the case itself:
	// steps, events, jobs, incidents, messages, search and the log.
	EraseCopies(ctx context.Context, caseID string) error
	// StripWork takes some fields out of what the steps of a case keep.
	StripWork(ctx context.Context, caseID string, keys []string) error
}

func (m *Memory) CasesOfPerson(ctx context.Context, user string) ([]*Case, error) {
	return m.FindCases(ctx, CaseFilter{CreatedBy: user})
}

func (m *Memory) ClosedBefore(ctx context.Context, key string, before time.Time, limit int) ([]*Case, error) {
	all, err := m.FindCases(ctx, CaseFilter{ProcessKey: key})
	var out []*Case
	for _, c := range all {
		if (c.Status == "completed" || c.Status == "cancelled") && c.UpdatedAt.Before(before) && c.Erased == nil && len(out) < limit {
			out = append(out, c)
		}
	}
	return out, err
}

func (m *Memory) RewriteCase(ctx context.Context, c *Case) error { return m.PutCase(ctx, c) }

func (m *Memory) EraseCopies(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	about := []string{id}
	for k, w := range m.work {
		if w.CaseID == id {
			c := cp(w)
			c.CaseTitle, c.Input = "", nil
			c.DropDraft()
			if c.Extra != nil { // its name was written by somebody, and stands in every notice about it
				about = append(about, "/work/"+c.ID)
				c.Name, c.Extra.Ask, c.Extra.BackWhy = "", "", ""
			}
			m.work[k] = c
		}
	}
	o := m.ops()
	for i, e := range o.events {
		if e.CaseID == id {
			c := *e
			c.Data = nil
			o.events[i] = &c
		}
	}
	for k, j := range o.jobs {
		if j.CaseID == id {
			delete(o.jobs, k)
		}
	}
	for k, x := range o.incidents {
		if x.CaseID == id {
			delete(o.incidents, k)
		}
	}
	delete(o.subs, id)
	w := m.wk()
	in := func(s string) bool {
		return slices.ContainsFunc(about, func(x string) bool { return strings.Contains(s, x) })
	}
	w.notes = slices.DeleteFunc(w.notes, func(n *Notification) bool { return in(n.Link) })
	for k, x := range w.outbox {
		if in(x.Body) {
			delete(w.outbox, k)
		}
	}
	m.logs = slices.DeleteFunc(m.logs, func(l *LogLine) bool { return strings.Contains(l.Line, id) })
	delete(m.fl().docs, id)
	return nil
}

func (m *Memory) StripWork(ctx context.Context, id string, keys []string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, w := range m.work {
		if w.CaseID == id {
			c := cp(w)
			began, _ := c.Draft["$began"].(map[string]any) // what the draft goes on from
			for _, k := range keys {
				delete(c.Draft, k)
				delete(began, k)
				delete(c.Input, k)
			}
			m.work[i] = c
		}
	}
	return nil
}

func (p *Postgres) StripWork(ctx context.Context, id string, keys []string) error {
	for _, t := range []string{"cm_work", "cm_work_archive"} {
		for _, part := range []string{"draft", "draft,$began", "input"} {
			if err := p.exec(ctx, `UPDATE `+t+` SET data=jsonb_set(data, '{`+part+`}', (data#>'{`+part+`}') - $3::text[])
				WHERE tenant_id=$1 AND case_id=$2 AND jsonb_typeof(data#>'{`+part+`}')='object'`, p.tenant(ctx), id, keys); err != nil {
				return err
			}
		}
	}
	return nil
}

const allCases = `(SELECT * FROM (SELECT tenant_id,id,process_key,status,created_at,data FROM cm_case
	UNION ALL SELECT tenant_id,id,process_key,status,created_at,data FROM cm_case_archive) u) c`

func (p *Postgres) CasesOfPerson(ctx context.Context, user string) ([]*Case, error) {
	return many[Case](ctx, p.q(ctx), `SELECT data FROM `+allCases+` WHERE tenant_id=$1 AND coalesce(nullif(data->>'opener',''),data->>'createdBy')=$2 ORDER BY created_at DESC`, p.tenant(ctx), user)
}

func (p *Postgres) ClosedBefore(ctx context.Context, key string, before time.Time, limit int) ([]*Case, error) {
	return many[Case](ctx, p.q(ctx), `SELECT data FROM `+allCases+` WHERE tenant_id=$1 AND process_key=$2 AND status IN ('completed','cancelled')
		AND (data->>'updatedAt')::timestamptz < $3 AND NOT data ? 'erased' ORDER BY created_at LIMIT $4`, p.tenant(ctx), key, before, limit)
}

func (p *Postgres) RewriteCase(ctx context.Context, c *Case) error {
	tag, err := p.q(ctx).Exec(ctx, `UPDATE cm_case_archive SET data=$3, status=$4 WHERE tenant_id=$1 AND id=$2`, p.tenant(ctx), c.ID, js(c), c.Status)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	return p.putCase(ctx, c, true)
}

// extraLinks are the addresses of the added tasks of a case.
const extraLinks = `SELECT '/work/'||id AS link FROM cm_work WHERE tenant_id=$1 AND case_id=$2 AND data ? 'extra'
	UNION ALL SELECT '/work/'||id FROM cm_work_archive WHERE tenant_id=$1 AND case_id=$2 AND data ? 'extra'`

func (p *Postgres) EraseCopies(ctx context.Context, id string) error {
	for _, table := range []string{"cm_work", "cm_work_archive"} { // only what is known to hold nothing of the case
		if err := p.exec(ctx, `UPDATE `+table+` SET data=(SELECT coalesce(jsonb_object_agg(key, value), '{}') FROM jsonb_each(data) WHERE key=ANY($3)) || '{"caseTitle":""}'
			WHERE tenant_id=$1 AND case_id=$2`, p.tenant(ctx), id, workRemains); err != nil {
			return err
		}
	}
	for _, q := range []string{
		`UPDATE cm_work SET data=(data #- '{extra,ask}' #- '{extra,backWhy}') || '{"name":""}' WHERE tenant_id=$1 AND case_id=$2 AND data ? 'extra'`,
		`UPDATE cm_work_archive SET data=(data #- '{extra,ask}' #- '{extra,backWhy}') || '{"name":""}' WHERE tenant_id=$1 AND case_id=$2 AND data ? 'extra'`,
		`DELETE FROM cm_notification n USING (` + extraLinks + `) x WHERE n.tenant_id=$1 AND position(x.link IN n.data->>'link') > 0`, // the name of an added task was written by somebody
		`DELETE FROM cm_outbox o USING (` + extraLinks + `) x WHERE o.tenant_id=$1 AND position(x.link IN o.data->>'body') > 0`,
		`UPDATE cm_event SET data='{}' WHERE tenant_id=$1 AND case_id=$2`,
		`UPDATE cm_event_archive SET data='{}' WHERE tenant_id=$1 AND case_id=$2`,
		`DELETE FROM cm_job WHERE tenant_id=$1 AND case_id=$2`,
		`DELETE FROM cm_incident WHERE tenant_id=$1 AND case_id=$2`,
		`DELETE FROM cm_subscription WHERE tenant_id=$1 AND case_id=$2`,
		`DELETE FROM cm_timer WHERE tenant_id=$1 AND instance_id=$2`,
		`DELETE FROM cm_search WHERE tenant_id=$1 AND case_id=$2`,
		`DELETE FROM cm_notification WHERE tenant_id=$1 AND position($2 IN data->>'link') > 0`,
		`DELETE FROM cm_outbox WHERE tenant_id=$1 AND position($2 IN data->>'body') > 0`,
		`DELETE FROM cm_log WHERE tenant_id=$1 AND position($2 IN line) > 0`,
	} {
		if err := p.exec(ctx, q, p.tenant(ctx), id); err != nil {
			return err
		}
	}
	return nil
}
