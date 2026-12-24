// Package store persists definitions, versions, low-code artefacts, cases,
// work items and timers. Two implementations: Memory (dev/tests) and Postgres.
package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

var (
	ErrNotFound = errors.New("not found")
	// ErrStale is returned by PutCase when the case changed since it was read.
	ErrStale = errors.New("case was changed by someone else")
)

type VersionStatus string

const (
	Draft      VersionStatus = "draft"
	InReview   VersionStatus = "in_review"
	Approved   VersionStatus = "approved"
	Published  VersionStatus = "published"
	Deprecated VersionStatus = "deprecated"
	Archived   VersionStatus = "archived"
)

// ProcessDef is a case type, e.g. "purchase-request" or "leave-request".
type ProcessDef struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	ParentKey   string `json:"parentKey,omitempty"` // case type inheritance
	// NumberPrefix starts every case number of this type (LEAVE-2026-00001);
	// empty means the upper-cased key.
	NumberPrefix string `json:"numberPrefix,omitempty"`
	// Number is the form of the case numbers; nil means PREFIX-year-00001.
	Number *CaseNumberFormat `json:"number,omitempty"`
	// FlowType is how the flow is designed: stages (lifecycle columns),
	// diagram (BPMN editor) or simple (a list of steps). Empty: stages.
	FlowType  string    `json:"flowType,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// CaseNumberFormat is a case number built from parts, in their order.
type CaseNumberFormat struct {
	Parts []NumberPart `json:"parts"`
}

type NumberPart struct {
	Kind   string            `json:"kind"` // prefix | text | year | month | org | field | run
	Text   string            `json:"text,omitempty"`
	BE     bool              `json:"be,omitempty"`     // year of the Buddhist era
	Digits int               `json:"digits,omitempty"` // of the year (2 or 4) and of the running number
	Field  string            `json:"field,omitempty"`  // answer of the start form
	Codes  map[string]string `json:"codes,omitempty"`  // what stands for each choice
	// Restart: the running number starts again whenever this part changes.
	Restart bool `json:"restart,omitempty"`
}

type Version struct {
	ID            string         `json:"id"`
	ProcessKey    string         `json:"processKey"`
	No            int            `json:"no"`
	Status        VersionStatus  `json:"status"`
	FiscalYear    int            `json:"fiscalYear,omitempty"`
	EffectiveFrom *time.Time     `json:"effectiveFrom,omitempty"`
	BPMN          string         `json:"bpmn"`
	Checksum      string         `json:"checksum"`
	Note          string         `json:"note,omitempty"`
	ClonedFrom    string         `json:"clonedFrom,omitempty"`
	Model         *CaseModel     `json:"model,omitempty"`
	FormRevs      map[string]int `json:"formRevs,omitempty"` // forms kept at publishing: key -> revision
	CreatedBy     string         `json:"createdBy"`
	ApprovedBy    string         `json:"approvedBy,omitempty"`
	PublishedAt   *time.Time     `json:"publishedAt,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
}

// Binding maps a flow step (BPMN node) to how it is presented and who does it.
// It overrides cm:* attributes in the BPMN, so screens can be re-mapped
// without redrawing the flow.
type Binding struct {
	VersionID string        `json:"versionId"`
	NodeID    string        `json:"nodeId"`
	UI        engine.UIMode `json:"ui"`                  // form | external | none
	FormKey   string        `json:"formKey,omitempty"`   // low-code form
	ScreenKey string        `json:"screenKey,omitempty"` // low-code page (layout around the form)
	URL       string        `json:"url,omitempty"`       // external screen
	Embed     bool          `json:"embed,omitempty"`     // iframe vs redirect
	Role      string        `json:"role,omitempty"`
	SLA       string        `json:"sla,omitempty"`
	Enabled   *bool         `json:"enabled,omitempty"` // step toggle
	Condition string        `json:"condition,omitempty"`
	Route     *Routing      `json:"route,omitempty"`
	Goal      string        `json:"goal,omitempty"`    // goal duration (warning before the SLA deadline)
	Urgency   int           `json:"urgency,omitempty"` // base urgency 0-100
	Escalate  []Escalation  `json:"escalate,omitempty"`
	Confirm   bool          `json:"confirm,omitempty"`  // whoever sends it proves again who they are
	KeepCopy  bool          `json:"keepCopy,omitempty"` // the data is kept, numbered, when this is sent
	Bulk      bool          `json:"bulk,omitempty"`     // several of these may be decided at once
}

// Form is a low-code form definition (JSON schema + layout).
type Form struct {
	ID        string         `json:"id"`
	Key       string         `json:"key"`
	Name      string         `json:"name"`
	Version   int            `json:"version"`
	Schema    map[string]any `json:"schema"` // {fields:[{key,label,type,required,options,...}], layout:...}
	UpdatedAt time.Time      `json:"updatedAt"`
}

// Screen is a low-code page: a set of widgets (form, case header, history,
// attachments, related cases, iframe ...) arranged for a role.
type Screen struct {
	ID        string         `json:"id"`
	Key       string         `json:"key"`
	Name      string         `json:"name"`
	Kind      string         `json:"kind"` // task | case | portal | dashboard
	Roles     []string       `json:"roles,omitempty"`
	Layout    map[string]any `json:"layout"`
	UpdatedAt time.Time      `json:"updatedAt"`
	UpdatedBy string         `json:"updatedBy,omitempty"`
	Rev       int            `json:"rev,omitempty"`     // counts the saves: an older copy may not overwrite a newer one
	Process   string         `json:"process,omitempty"` // kind case: the case type whose cases show this page
}

type Case struct {
	ID           string           `json:"id"`
	Number       string           `json:"number"`
	Unnumbered   bool             `json:"unnumbered,omitempty"` // its number comes when the start form is sent in
	ProcessKey   string           `json:"processKey"`
	VersionID    string           `json:"versionId"`
	Title        string           `json:"title"`
	FiscalYear   int              `json:"fiscalYear,omitempty"`
	ParentID     string           `json:"parentId,omitempty"`
	RelatedIDs   []string         `json:"relatedIds,omitempty"`
	Status       string           `json:"status"`
	Instance     *engine.Instance `json:"instance"`
	Revision     int              `json:"revision"`            // optimistic lock, bumped by every PutCase
	App          string           `json:"app,omitempty"`       // the app it was opened in
	Round        string           `json:"round,omitempty"`     // the round it was opened in
	Continues    string           `json:"continues,omitempty"` // the earlier case it was begun from
	Chain        string           `json:"chain,omitempty"`     // the first case of that chain
	Test         bool             `json:"test,omitempty"`      // studio test run, hidden from work lists and reports
	Stage        string           `json:"stage,omitempty"`
	StageHistory []StageEntry     `json:"stageHistory,omitempty"`
	Incidents    int              `json:"incidents,omitempty"`  // open incidents (cached count)
	Subscribed   bool             `json:"subscribed,omitempty"` // has rows in the subscription index
	Closed       bool             `json:"closed,omitempty"`     // completion/cancellation was announced
	ClosedFor    int64            `json:"closedFor,omitempty"`  // seconds it was closed before it was opened again
	Reopened     []Reopened       `json:"reopened,omitempty"`   // the times it was opened again
	CreatedBy    string           `json:"createdBy"`
	Opener       string           `json:"opener,omitempty"`       // whom the case counts for when the system opened it
	Organization string           `json:"organization,omitempty"` // requester's organisation code
	CreatedAt    time.Time        `json:"createdAt"`
	UpdatedAt    time.Time        `json:"updatedAt"`
	Hold         *Hold            `json:"hold,omitempty"`   // must not be destroyed
	Erased       *Erasure         `json:"erased,omitempty"` // its data is gone, this record stays

	// Labels are the names of what the case holds from lists, as they were when
	// chosen: list -> code -> name. They never go out as they are (NamedFields).
	Labels map[string]map[string]string `json:"labels,omitempty"`
}

// Reopened is one time a closed case was opened again.
type Reopened struct {
	At       time.Time `json:"at"`
	By       string    `json:"by"`
	Reason   string    `json:"reason,omitempty"`
	To       string    `json:"to"`  // the step it went on from
	Was      string    `json:"was"` // completed | cancelled
	ClosedAt time.Time `json:"closedAt"`
	Ran      int64     `json:"ran"` // seconds it had run by then
}

// Closing is one time a case was closed.
type Closing struct {
	At  time.Time
	Was string // completed | cancelled
	Ran time.Duration
}

// IsClosed: completed or cancelled. A failed case waits for somebody.
func (c *Case) IsClosed() bool { return c.Status == "completed" || c.Status == "cancelled" }

// OpenedBy is who opened the case, or whom it was opened for by the system.
func (c *Case) OpenedBy() string {
	if c.Opener != "" {
		return c.Opener
	}
	return c.CreatedBy
}

// Ran is how long the case has run, until it was closed or changed last,
// without the time it was closed in between. Nothing else works this out.
func (c *Case) Ran() time.Duration {
	return c.UpdatedAt.Sub(c.CreatedAt) - time.Duration(c.ClosedFor)*time.Second
}

// Closings are all the times the case was closed, the first one first.
func (c *Case) Closings() []Closing {
	var out []Closing
	for _, r := range c.Reopened {
		out = append(out, Closing{At: r.ClosedAt, Was: r.Was, Ran: time.Duration(r.Ran) * time.Second})
	}
	if c.IsClosed() {
		out = append(out, Closing{At: c.UpdatedAt, Was: c.Status, Ran: c.Ran()})
	}
	return out
}

// ClosedIn is the case as it was when it was closed the last time within a
// span: its state, the closing time and how long it had run. nil: it was not
// closed within it.
func (c *Case) ClosedIn(in func(time.Time) bool) *Case {
	for i, x := range slices.Backward(c.Closings()) {
		if !in(x.At) {
			continue
		}
		if i == len(c.Reopened) {
			return c
		}
		was := *c
		was.Status, was.UpdatedAt, was.Reopened = x.Was, x.At, c.Reopened[:i]
		was.ClosedFor = int64((x.At.Sub(c.CreatedAt) - x.Ran) / time.Second)
		return &was
	}
	return nil
}

// Age is how long a running case is there, without the time it was closed.
func (c *Case) Age(now time.Time) time.Duration {
	return now.Sub(c.CreatedAt) - time.Duration(c.ClosedFor)*time.Second
}

// OpenAt: the case was there and not closed at that time.
func (c *Case) OpenAt(t time.Time) bool {
	if c.CreatedAt.After(t) || c.IsClosed() && !c.UpdatedAt.After(t) {
		return false
	}
	for _, r := range c.Reopened {
		if !r.ClosedAt.After(t) && r.At.After(t) {
			return false
		}
	}
	return true
}

type WorkStatus string

const (
	WorkOpen      WorkStatus = "open"
	WorkClaimed   WorkStatus = "claimed"
	WorkDone      WorkStatus = "done"
	WorkCancelled WorkStatus = "cancelled"
)

type Work struct {
	engine.WorkItem
	Queue         string         `json:"queue,omitempty"`
	Urgency       int            `json:"urgency"`
	GoalAt        *time.Time     `json:"goalAt,omitempty"`
	GoalDone      bool           `json:"goalDone,omitempty"`     // goal escalations ran
	DeadlineDone  bool           `json:"deadlineDone,omitempty"` // deadline escalations ran
	RemindAt      *time.Time     `json:"remindAt,omitempty"`     // when the next reminder is due
	Reminded      map[string]int `json:"reminded,omitempty"`     // how often each reminder ran
	LateTries     int            `json:"lateTries,omitempty"`    // what its deadline leads to failed so often
	LateRest      *time.Time     `json:"lateRest,omitempty"`     // it is not tried again before this
	DelegatedFrom string         `json:"delegatedFrom,omitempty"`
	AssignedBy    string         `json:"assignedBy,omitempty"` // distribution rule that routed this item
	CaseID        string         `json:"caseId"`
	CaseNumber    string         `json:"caseNumber"`
	CaseTitle     string         `json:"caseTitle"`
	ScreenKey     string         `json:"screenKey,omitempty"`
	Decision      string         `json:"decision,omitempty"` // yes/no field this approval step sets (Approve = true)
	// Draft is form input saved before the step is completed ("Save draft").
	App         string         `json:"app,omitempty"` // the app of its case
	Draft       map[string]any `json:"draft,omitempty"`
	DraftAt     *time.Time     `json:"draftAt,omitempty"`
	DraftBy     string         `json:"draftBy,omitempty"`
	DraftPage   string         `json:"draftPage,omitempty"` // the open page that saved it
	Test        bool           `json:"test,omitempty"`
	Embed       bool           `json:"embed,omitempty"`
	Status      WorkStatus     `json:"status"`
	CreatedAt   time.Time      `json:"createdAt"`
	CompletedBy string         `json:"completedBy,omitempty"`
	CompletedAt *time.Time     `json:"completedAt,omitempty"`
	Extra       *Extra         `json:"extra,omitempty"` // added by hand: no step of the flow, no token
}

// Extra is what belongs to a task somebody added to the case. Its title is the
// name of the work; the answer is kept apart, as work travels in lists.
type Extra struct {
	Key        string     `json:"key,omitempty"` // of the prepared task
	Ask        string     `json:"ask,omitempty"`
	By         string     `json:"by"`
	At         time.Time  `json:"at"`
	Before     string     `json:"before,omitempty"` // the step that waits for it
	BeforeName string     `json:"beforeName,omitempty"`
	Version    string     `json:"version"`          // the version whose form is asked
	Remind     int        `json:"remind,omitempty"` // days before it is due
	Open       bool       `json:"open"`             // who opened the case may see it
	Nobody     *time.Time `json:"nobody,omitempty"` // when it was told that nobody can do it
	BackBy     string     `json:"backBy,omitempty"`
	BackAt     *time.Time `json:"backAt,omitempty"`
	BackWhy    string     `json:"backWhy,omitempty"`
}

// Over: nobody has to do it any more.
func (w *Work) Over() bool { return w.Status == WorkDone || w.Status == WorkCancelled }

type WorkFilter struct {
	Roles    []string
	Assignee string
	CaseID   string
	CaseIDs  []string // of these cases (a page of the case list)
	Status   []WorkStatus
	App      string // only of this app
	Held     bool   // taken by somebody else in one of Roles (Assignee is who asks)
	Extra    bool   // only tasks somebody added
	Limit    int    // 0 = no limit
}

type ImportJob struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	FileName  string         `json:"fileName"`
	Status    string         `json:"status"` // preview | committed | failed
	Summary   map[string]any `json:"summary"`
	Issues    []string       `json:"issues,omitempty"`
	CreatedBy string         `json:"createdBy"`
	CreatedAt time.Time      `json:"createdAt"`
}

// CaseFilter picks cases, newest first. Empty fields do not filter.
type CaseFilter struct {
	ProcessKey, VersionID, ParentID, Number string
	Status, CreatedBy, Stage                string
	App                                     string // only of this app
	Text                                    string // in the number or the title
	FiscalYear                              int
	Test                                    *bool
	// Before continues after an earlier page: its last case.
	BeforeAt time.Time
	BeforeID string
	Limit    int // 0 = every one
}

func (f CaseFilter) match(c *Case) bool {
	return (f.ProcessKey == "" || c.ProcessKey == f.ProcessKey) && (f.VersionID == "" || c.VersionID == f.VersionID) &&
		(f.ParentID == "" || c.ParentID == f.ParentID) && (f.Number == "" || strings.EqualFold(c.Number, f.Number)) &&
		(f.Status == "" || c.Status == f.Status) && (f.Stage == "" || c.Stage == f.Stage) && (f.CreatedBy == "" || c.OpenedBy() == f.CreatedBy) &&
		(f.App == "" || c.App == f.App) && (f.FiscalYear == 0 || c.FiscalYear == f.FiscalYear) && (f.Test == nil || c.Test == *f.Test) &&
		(f.Text == "" || strings.Contains(strings.ToLower(c.Number+"\n"+c.Title), strings.ToLower(f.Text))) &&
		(f.BeforeID == "" || c.CreatedAt.Before(f.BeforeAt) || (c.CreatedAt.Equal(f.BeforeAt) && c.ID < f.BeforeID))
}

type Store interface {
	PutProcess(ctx context.Context, p *ProcessDef) error
	GetProcess(ctx context.Context, key string) (*ProcessDef, error)
	ListProcesses(ctx context.Context) ([]*ProcessDef, error)

	PutVersion(ctx context.Context, v *Version) error
	GetVersion(ctx context.Context, id string) (*Version, error)
	ListVersions(ctx context.Context, processKey string) ([]*Version, error)

	PutBindings(ctx context.Context, versionID string, b []Binding) error
	GetBindings(ctx context.Context, versionID string) ([]Binding, error)

	PutForm(ctx context.Context, f *Form) error
	GetForm(ctx context.Context, key string) (*Form, error)
	ListForms(ctx context.Context) ([]*Form, error)

	PutScreen(ctx context.Context, s *Screen) error
	GetScreen(ctx context.Context, key string) (*Screen, error)
	ListScreens(ctx context.Context) ([]*Screen, error)

	PutCase(ctx context.Context, c *Case) error
	GetCase(ctx context.Context, id string) (*Case, error)
	// ListCases returns the newest cases first; limit 0 returns every one.
	ListCases(ctx context.Context, processKey string, versionID string, limit int) ([]*Case, error)
	FindCases(ctx context.Context, f CaseFilter) ([]*Case, error)
	NextCaseNumber(ctx context.Context, prefix string) (int, error)

	PutWork(ctx context.Context, w *Work) error
	// PutWorkDraft keeps unfinished input on a work item that is still open;
	// only the draft is written, so a step completed meanwhile stays completed
	// (ErrNotFound).
	PutWorkDraft(ctx context.Context, id string, draft map[string]any, by, page string, at time.Time) error
	GetWork(ctx context.Context, id string) (*Work, error)
	// HoldWork is GetWork for a transaction that goes on to change who has the
	// work: until it ends others who hold it wait, and then see what it did.
	HoldWork(ctx context.Context, id string) (*Work, error)
	ListWork(ctx context.Context, f WorkFilter) ([]*Work, error)

	PutTimer(ctx context.Context, t *engine.Timer) error
	DeleteTimersByToken(ctx context.Context, instanceID, tokenID string) error
	DueTimers(ctx context.Context, now time.Time, limit int) ([]*engine.Timer, error)
	ListTimers(ctx context.Context, instanceID string) ([]*engine.Timer, error)
	DeleteTimer(ctx context.Context, id string) error

	AddAudit(ctx context.Context, a *Audit) error
	ListAudit(ctx context.Context, ref string, limit int) ([]*Audit, error)

	PutImport(ctx context.Context, j *ImportJob) error
	ListImports(ctx context.Context) ([]*ImportJob, error)

	IDStore
	OpsStore
	WorkOps
	LogStore
	IdentityStore
	AppStore
	NewsStore
	AuditTrail
	TrafficLog
	DocStore
	PrivacyStore
	CaseLists
	NoticeStore
	SiteStore
	SourceCallStore

	// Tx runs fn atomically (Memory: global lock; Postgres: transaction).
	Tx(ctx context.Context, fn func(ctx context.Context) error) error
}

// InTx says that a transaction of the store is open here. A call to a system
// outside does not belong into one.
func InTx(ctx context.Context) bool {
	return ctx.Value(txKey{}) != nil || ctx.Value(memTxKey{}) != nil
}
