package store

import (
	"context"
	"sort"
	"time"
)

// MailFile is an e-mail attachment.
type MailFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Data []byte `json:"data"`
}

// ReportTemplate is a saved tabular report over cases of one type: filters,
// columns, grouping (by period or by a field) and totals. It runs on screen,
// exports to PDF / Excel and can be e-mailed on a schedule.
type ReportTemplate struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Owner       string     `json:"owner"`
	Roles       []string   `json:"roles,omitempty"`   // who may run it (admins always)
	Process     string     `json:"process,omitempty"` // case type ("" = all)
	Where       []ViewRule `json:"where,omitempty"`
	From        string     `json:"from,omitempty"` // relative ("now-7d") or RFC 3339; "" = 30 days
	To          string     `json:"to,omitempty"`
	DateField   string     `json:"dateField,omitempty"` // created (default) | updated | closed | data.<date field>: which date the period applies to
	Columns     []string   `json:"columns"`
	GroupBy     string     `json:"groupBy,omitempty"` // created.day|week|month, closed.*, stage, status, caseType, assignee, organisation, data.<key>
	Totals      []string   `json:"totals,omitempty"`  // numeric columns summed per group and overall
	Schedule    *Report    `json:"schedule,omitempty"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

func (p *Postgres) PutReportTemplate(ctx context.Context, t *ReportTemplate) error {
	return p.putDoc(ctx, "report_template", t.ID, t)
}
func (p *Postgres) ListReportTemplates(ctx context.Context) ([]*ReportTemplate, error) {
	return many[ReportTemplate](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='report_template' ORDER BY data->>'name'`, p.tenant(ctx))
}
func (p *Postgres) DeleteReportTemplate(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='report_template' AND key=$2`, p.tenant(ctx), id)
}

func (m *Memory) PutReportTemplate(ctx context.Context, t *ReportTemplate) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().rtpl == nil {
		m.wk().rtpl = map[string]*ReportTemplate{}
	}
	m.wk().rtpl[t.ID] = cp(t)
	return nil
}
func (m *Memory) ListReportTemplates(ctx context.Context) ([]*ReportTemplate, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*ReportTemplate
	for _, t := range m.wk().rtpl {
		out = append(out, cp(t))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
func (m *Memory) DeleteReportTemplate(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().rtpl, id)
	return nil
}
