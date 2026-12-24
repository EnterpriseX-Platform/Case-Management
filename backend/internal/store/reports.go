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
	ID          string     `json:"id"` // its name: what menus hold
	UID         string     `json:"uid,omitempty"`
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
	UpdatedBy   string     `json:"updatedBy,omitempty"`
	Rev         int        `json:"rev,omitempty"` // grows with every save, so nobody overwrites a newer one

	// A report written as a document (Kind "document") consists of blocks
	// instead of columns. People see what was published; the draft beside it is
	// for whoever builds it.
	Kind   string          `json:"kind,omitempty"` // "" a table of cases | document
	Blocks []ReportBlock   `json:"blocks,omitempty"`
	Values []ReportValue   `json:"values,omitempty"` // figures its texts can hold
	Ask    []ReportAsk     `json:"ask,omitempty"`    // asked when it is run
	Head   *ReportHead     `json:"head,omitempty"`   // nil: no letterhead
	Lang   string          `json:"lang,omitempty"`   // "" Thai | en: its dates and fixed words
	Wide   bool            `json:"wide,omitempty"`   // paper on its side
	Live   int             `json:"live,omitempty"`   // how often it was published; 0 = nobody sees it yet
	Draft  *ReportTemplate `json:"draft,omitempty"`
}

// ReportBlock is one part of a report, from top to bottom.
type ReportBlock struct {
	ID   string `json:"id"`
	Type string `json:"type"`           // heading | text | data | break | sign
	Text string `json:"text,omitempty"` // heading; formatted text with {{places}}
	// Data is a panel as dashboards have them: figures | chart | pivot | cases,
	// with its own case type, conditions and groups.
	Data *Widget        `json:"data,omitempty"`
	Free bool           `json:"free,omitempty"` // data: the answers to the questions do not change it
	Sign []ReportSigner `json:"sign,omitempty"`
}

// ReportSigner is a place to sign.
type ReportSigner struct {
	Role string `json:"role,omitempty"` // "Prepared by"
	Name string `json:"name,omitempty"`
	Post string `json:"post,omitempty"`
}

// ReportValue is a figure that stands in a text as {{id}}.
type ReportValue struct {
	ID      string  `json:"id"`
	Measure Measure `json:"measure"`
}

// ReportAsk is a question asked when the report is run.
type ReportAsk struct {
	Kind    string `json:"kind"`              // year | org | status
	Default string `json:"default,omitempty"` // year: "" this one, -1 the last; org: "" all, mine, a code; status: "" all
	// OfCase: the year is the budget year a case is about, not the time from
	// 1 October to 30 September.
	OfCase bool `json:"ofCase,omitempty"`
	// Fields says which field of a case type holds the organisation asked for.
	Fields map[string]string `json:"fields,omitempty"`
}

// ReportHead is the top of the first page.
type ReportHead struct {
	Picture string `json:"picture,omitempty"` // data URL (png or jpeg); "" = the logo of the organisation
	Bare    bool   `json:"bare,omitempty"`    // no picture at all
	Org     string `json:"org,omitempty"`     // "" = the name of the organisation
	Unit    string `json:"unit,omitempty"`    // a line under it: the unit, address
}

func (p *Postgres) PutReportTemplate(ctx context.Context, t *ReportTemplate) error {
	return p.putNamed(ctx, "report_template", t.ID, t, &t.UID)
}
func (p *Postgres) ListReportTemplates(ctx context.Context) ([]*ReportTemplate, error) {
	return many[ReportTemplate](ctx, p.q(ctx), `SELECT `+withUID+` FROM cm_doc WHERE tenant_id=$1 AND kind='report_template' ORDER BY data->>'name'`, p.tenant(ctx))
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
	t.UID = m.ident(KindReport, t.ID)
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
	m.forget(KindReport, id)
	return nil
}
