package store

import (
	"encoding/json"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// CaseModel is the case-management layer of a version: stages, typed data
// and user actions (see app/model.go).
type CaseModel struct {
	Stages  []Stage      `json:"stages"`
	Data    []DataField  `json:"data"`
	Rules   []DataRule   `json:"rules,omitempty"`
	Actions []CaseAction `json:"actions"`

	Lifecycle  *Lifecycle      `json:"lifecycle,omitempty"`
	Decisions  []DecisionTable `json:"decisions,omitempty"`
	Connectors []Connector     `json:"connectors,omitempty"`
	Letters    []Letter        `json:"letters,omitempty"`
	Continue   *Continue       `json:"continue,omitempty"`
	TitleFrom  string          `json:"titleFrom,omitempty"` // the answer that names a case

	// Reasons to choose from when work is sent back.
	Reasons []string `json:"reasons,omitempty"`
	// Notices say who is told what, and when.
	Notices []Notice `json:"notices,omitempty"`
	// QuietResult: the requester is not told by themselves how it ended.
	QuietResult bool `json:"quietResult,omitempty"`
	// PublicTalk: who sent a case in from the web reads the open messages of
	// its discussion and may answer.
	PublicTalk bool `json:"publicTalk,omitempty"`

	// Head and Tabs say what stands on the page of a case; without them the
	// page is as it always was.
	Head *CaseHead `json:"head,omitempty"`
	Tabs []CaseTab `json:"tabs,omitempty"`

	// Offers are the kinds of request the page that opens a case shows.
	Offers []Offer `json:"offers,omitempty"`

	Extra  *ExtraRules  `json:"extra,omitempty"`  // nil: no task can be added to a case
	Reopen *ReopenRules `json:"reopen,omitempty"` // nil: a closed case stays closed
}

// ExtraRules say who may add a task to a running case beside the steps of its
// flow, and which.
type ExtraRules struct {
	Roles     []string        `json:"roles,omitempty"` // empty: the staff working on the case
	Free      bool            `json:"free,omitempty"`  // also tasks that are not prepared
	Forms     []string        `json:"forms,omitempty"` // offered with those
	Templates []ExtraTemplate `json:"templates,omitempty"`
}

// ExtraTemplate is a prepared task. It names no person and no unit: it travels
// in packs.
type ExtraTemplate struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Ask     string   `json:"ask,omitempty"`
	Who     ExtraWho `json:"who"`
	Due     string   `json:"due,omitempty"`     // ISO 8601, in working time
	Remind  int      `json:"remind,omitempty"`  // days before it is due
	FormKey string   `json:"formKey,omitempty"` // empty: answered in words or with files
	Before  string   `json:"before,omitempty"`  // the step that waits for it
	Open    bool     `json:"open,omitempty"`    // who opened the case may see it
	Stages  []string `json:"stages,omitempty"`  // empty: in every stage
}

type ExtraWho struct {
	Kind  string `json:"kind"`            // ask | role | queue | requester | step
	Value string `json:"value,omitempty"` // role, queue, or the step whose doer it is
}

// ReopenRules say who may open a closed case again, for how long, and where it
// goes on.
type ReopenRules struct {
	Roles     []string `json:"roles,omitempty"` // empty: who may manage the case
	Days      int      `json:"days,omitempty"`  // after closing; 0 = without limit
	Steps     []string `json:"steps"`
	Cancelled bool     `json:"cancelled,omitempty"` // cancelled cases too
}

// CaseHead is the top of the page of a case. A field is named like a column of
// a list: "number", "organisation" ..., or a field of the case data, with or
// without "data." before it.
type CaseHead struct {
	Tags  []HeadTag   `json:"tags,omitempty"`  // beside the state
	Facts []string    `json:"facts,omitempty"` // columns: name above value
	Cards []HeadCard  `json:"cards,omitempty"`
	Strip []HeadGroup `json:"strip,omitempty"` // the way of the case in named groups of stages
	// Actions: the work of the reader, printing and the document stand as
	// buttons beside the title, instead of the box that says what happens now.
	Actions bool       `json:"actions,omitempty"`
	Print   *HeadPrint `json:"print,omitempty"`
}

// HeadTag is a small word; Text may hold {} for the value.
type HeadTag struct {
	Field string `json:"field"`
	Text  Text   `json:"text,omitzero"`
}

// HeadCard is one figure: a field, two days, or the time between two days.
type HeadCard struct {
	Field string   `json:"field,omitempty"`
	From  string   `json:"from,omitempty"`
	To    string   `json:"to,omitempty"`
	Span  []string `json:"span,omitempty"`
	Label Text     `json:"label,omitzero"`
	Icon  string   `json:"icon,omitempty"`
	Tone  string   `json:"tone,omitempty"` // "1".."8"
}

type HeadGroup struct {
	Label  Text     `json:"label"`
	Stages []string `json:"stages"`
}

// HeadPrint is a report written as a document that is made of this one case.
type HeadPrint struct {
	Report string `json:"report"`
	Label  Text   `json:"label,omitzero"`
}

// CaseTab is a tab of the page of a case, for some roles or in some stages
// only. This orders the page and is no right: files, messages and history can
// still be read in other places. What somebody may not see is set where it
// belongs (field rights, who may open a file, who a message is for). Only the
// points of a scoring step are kept back together with their tab.
type CaseTab struct {
	Key    string   `json:"key"`
	Label  Text     `json:"label,omitzero"`
	Roles  []string `json:"roles,omitempty"`
	Stages []string `json:"stages,omitempty"`
}

// Offer is one kind of request: the case begins with its values.
type Offer struct {
	Key   string         `json:"key"`
	Label Text           `json:"label"`
	Text  Text           `json:"text,omitzero"`
	Tag   Text           `json:"tag,omitzero"` // the word above the name
	Go    Text           `json:"go,omitzero"`  // the word on its link; "Fill in the form" when empty
	Vars  map[string]any `json:"vars,omitempty"`
	Roles []string       `json:"roles,omitempty"` // who it is offered to; nobody named = everybody who opens such cases
	Round string         `json:"round,omitempty"` // only while this round is open, by its id or name
}

// Continue lets a person begin a new case from an earlier, finished one.
type Continue struct {
	From    []string `json:"from,omitempty"`    // other case types than the own one
	Skip    []string `json:"skip,omitempty"`    // answers that are not copied
	Columns []string `json:"columns,omitempty"` // told of every case in the chain
}

// Notice is a message that is sent by itself when something happens to a case.
type Notice struct {
	Key     string     `json:"key"`
	When    string     `json:"when"`            // done | yes | no | back (of Step) | stage | closed
	Step    string     `json:"step,omitempty"`  // flow node id
	Stage   string     `json:"stage,omitempty"` // when the case comes to it
	To      []NoticeTo `json:"to"`
	Mail    bool       `json:"mail,omitempty"` // by e-mail too
	Subject Text       `json:"subject"`
	Body    Text       `json:"body,omitzero"`
}

// NoticeTo names people: requester, role, field (a person or an organisation
// in the data), org (everybody of it, or those with Role) or step (who did it).
type NoticeTo struct {
	Kind  string `json:"kind"`
	Value string `json:"value,omitempty"`
	Role  string `json:"role,omitempty"`
}

// Letter is a template of a document: text with {{field}} where the data of
// the case goes.
type Letter struct {
	Key    string      `json:"key"`
	Name   string      `json:"name"`
	Body   string      `json:"body"`
	Stages []string    `json:"stages,omitempty"` // when it can be issued (empty = always)
	Roles  []string    `json:"roles,omitempty"`  // who issues it (empty = who works on the case)
	Shows  []string    `json:"shows,omitempty"`  // fields that the check of its code tells
	Public bool        `json:"public,omitempty"` // for who sent the case in from the web
	Auto   []AutoIssue `json:"auto,omitempty"`   // steps after which it is issued by itself
}

// AutoIssue: when a step ends, a letter goes out without anybody pressing.
type AutoIssue struct {
	Step   string `json:"step"` // id in the flow
	When   string `json:"when"` // done | yes | no, the last two after a step that decides
	Signer Signer `json:"signer"`
}

// Signer is in whose name a letter goes out.
type Signer struct {
	Kind  string `json:"kind"`            // doer (who finished the step) | role | person
	Value string `json:"value,omitempty"` // the role or the person
}

type Stage struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`            // primary | alternate | resolution
	Steps []string `json:"steps"`           // flow node ids in this stage
	Entry string   `json:"entry,omitempty"` // node to start at when the stage is entered by an action
	SLA   string   `json:"sla,omitempty"`   // ISO-8601 duration for the whole stage
	StageLook
}

// StageLook is how a stage is shown: its name on English screens, one of the
// eight colours "1".."8", and its name for who applied, when the office calls
// it something else.
type StageLook struct {
	NameEn     string `json:"nameEn,omitempty"`
	Color      string `json:"color,omitempty"`
	PublicName Text   `json:"publicName,omitzero"`
}

// In is the name of the stage in a language, or in the other when it has none.
func (s Stage) In(lang string) string { return Text{Th: s.Name, En: s.NameEn}.In(lang) }

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Color string `json:"color,omitempty"` // "1".."8", like a stage
}

// ChoiceFrom says which entries of a list a field offers.
type ChoiceFrom struct {
	List   string            `json:"list"`
	Within string            `json:"within,omitempty"` // field (or column) whose value they belong to
	Only   []string          `json:"only,omitempty"`   // codes
	Fill   map[string]string `json:"fill,omitempty"`   // column of the entry -> field it is written to
}

type DataField struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	LabelEn    string   `json:"labelEn,omitempty"` // where people read English
	Type       string   `json:"type"`              // text longtext number money date boolean enum list user org reference
	Required   bool     `json:"required,omitempty"`
	RequiredIn []string `json:"requiredIn,omitempty"` // stages in which it must be filled
	Options    []Option `json:"options,omitempty"`
	Calc       string   `json:"calc,omitempty"` // expression for a calculated field
	// From takes the choices from a list of the register instead of Options;
	// Other lets people write something that is not among them.
	From  *ChoiceFrom `json:"from,omitempty"`
	Other bool        `json:"other,omitempty"`
	// Columns of a table: a "list" field whose items are rows.
	Columns []DataField `json:"columns,omitempty"`
	RowNo   bool        `json:"rowNo,omitempty"`   // the rows are numbered
	GroupBy string      `json:"groupBy,omitempty"` // the column whose values put them in groups
	// Limits of a number, and for columns: the sum under the table and a
	// value people only read. A form made from the case data takes them over.
	Min        *float64 `json:"min,omitempty"`
	Max        *float64 `json:"max,omitempty"`
	Total      bool     `json:"total,omitempty"`
	Accept     []string `json:"accept,omitempty"` // of a file column: kinds of files
	MaxMB      *float64 `json:"maxMB,omitempty"`
	Decimals   *int     `json:"decimals,omitempty"` // of a number, 0-6; as it is when not set
	Unit       string   `json:"unit,omitempty"`     // written after a number
	UnitEn     string   `json:"unitEn,omitempty"`
	ReadOnly   bool     `json:"readOnly,omitempty"`
	Searchable bool     `json:"searchable,omitempty"`
	Summary    bool     `json:"summary,omitempty"` // show in case header
	Help       string   `json:"help,omitempty"`
	// Field access: hidden from or read-only for some roles, masked (last 4
	// characters shown) except for some roles, and views recorded.
	HiddenFor   []string `json:"hiddenFor,omitempty"`
	ReadOnlyFor []string `json:"readOnlyFor,omitempty"`
	Mask        bool     `json:"mask,omitempty"`
	UnmaskFor   []string `json:"unmaskFor,omitempty"`
	LogView     bool     `json:"logView,omitempty"`
	// Personal says the field holds personal data: "personal" or "sensitive"
	// (health, belief, biometrics ...). Its values are encrypted in the audit
	// trail, and Purpose names why it is kept (register of purposes).
	Personal string `json:"personal,omitempty"`
	Purpose  string `json:"purpose,omitempty"`
	// CaseOrganization (org fields only) makes the chosen organisation the
	// case's organisation, so "own organisation" access follows it instead
	// of the requester's organisation.
	CaseOrganization bool `json:"caseOrganization,omitempty"`
	// Form is the form whose question this is: its kind and choices follow
	// the form. Named: its label was given in the case data, not on the form.
	Form  string `json:"form,omitempty"`
	Named bool   `json:"named,omitempty"`
}

// In is the field with its label and unit in a language, or in the other when it has none.
func (f DataField) In(lang string) DataField {
	if f.Label = (Text{Th: f.Label, En: f.LabelEn}).In(lang); f.Unit != "" {
		f.Unit = Text{Th: f.Unit, En: f.UnitEn}.In(lang)
	}
	if len(f.Columns) > 0 {
		cols := make([]DataField, len(f.Columns))
		for i, c := range f.Columns {
			cols[i] = c.In(lang)
		}
		f.Columns = cols
	}
	return f
}

// DataRule is a validation across fields, e.g. approved <= requested.
type DataRule struct {
	When    string `json:"when,omitempty"`
	Check   string `json:"check"`
	Message string `json:"message"`
}

type CaseAction struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`             // update | stage | child
	Target  string   `json:"target,omitempty"` // stage key (stage) or case type (child)
	FormKey string   `json:"formKey,omitempty"`
	Stages  []string `json:"stages,omitempty"` // where available (empty = all)
	Roles   []string `json:"roles,omitempty"`  // who may run it (empty = anyone who can see the case)
	Pass    []string `json:"pass,omitempty"`   // fields copied to a child case
	Confirm bool     `json:"confirm,omitempty"`
}

func (m *CaseModel) Stage(key string) *Stage {
	if m == nil {
		return nil
	}
	for i := range m.Stages {
		if m.Stages[i].Key == key {
			return &m.Stages[i]
		}
	}
	return nil
}

type StageEntry struct {
	Stage string     `json:"stage"`
	At    time.Time  `json:"at"`
	Left  *time.Time `json:"left,omitempty"`
}

// Lifecycle is the business-mode description of a case type from which the
// BPMN flow is generated (see app/lifecycle.go).
type Lifecycle struct {
	Stages   []LCStage `json:"stages"`
	Detached bool      `json:"detached,omitempty"` // BPMN edited by hand; no longer generated
}

type LCStage struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Kind  string   `json:"kind"` // primary | alternate | resolution
	SLA   string   `json:"sla,omitempty"`
	Steps []LCStep `json:"steps"`
	StageLook
}

type LCStep struct {
	Key           string `json:"key"`
	Name          string `json:"name"`
	Kind          string `json:"kind"` // task | approval | automation | decision | wait | child | timer
	Role          string `json:"role,omitempty"`
	Doer          string `json:"doer,omitempty"` // "requester": who opened the case, whatever the role says
	Form          string `json:"form,omitempty"`
	Screen        string `json:"screen,omitempty"`
	URL           string `json:"url,omitempty"`           // external screen
	SLA           string `json:"sla,omitempty"`           // task SLA, or wait time for a timer step
	When          string `json:"when,omitempty"`          // only run when this condition holds
	Multi         string `json:"multi,omitempty"`         // one task (or sub-case) per item of this list field
	With          bool   `json:"with,omitempty"`          // at the same time as the step before it
	OnReject      string `json:"onReject,omitempty"`      // approval: "end", a stage key or a step key
	DecisionField string `json:"decisionField,omitempty"` // approval: boolean field holding the decision
	Connector     string `json:"connector,omitempty"`
	Decision      string `json:"decision,omitempty"`
	Message       string `json:"message,omitempty"`
	CaseType      string `json:"caseType,omitempty"`
	// decided by a committee or by levels of approval instead of one person
	Group    *engine.Panel  `json:"group,omitempty"`
	Repeat   *engine.Repeat `json:"repeat,omitempty"`   // done again every so many months, each time with answers of its own
	SendBack string         `json:"sendBack,omitempty"` // "any" or step keys the work may be sent back to
	NotSame  []string       `json:"notSame,omitempty"`  // who may not do it: see Routing.NotSame
	Confirm  bool           `json:"confirm,omitempty"`  // whoever sends it proves again who they are
}

// DecisionTable maps input conditions to outputs (hit policy: first match,
// or collect all matches into lists).
type DecisionTable struct {
	Key     string     `json:"key"`
	Name    string     `json:"name"`
	Inputs  []DTColumn `json:"inputs"`  // expressions over case data, e.g. "amount"
	Outputs []DTColumn `json:"outputs"` // case fields written
	Rows    []DTRow    `json:"rows"`
	Hit     string     `json:"hit,omitempty"` // first (default) | collect
}

type DTColumn struct {
	Key   string `json:"key"`   // input: expression; output: field key
	Label string `json:"label"` // shown as column header
}

type DTRow struct {
	When []string `json:"when"` // one cell per input: "", "> 1000000", "in [\"a\",\"b\"]", "== \"x\"", "1000..5000"
	Then []string `json:"then"` // one cell per output: expression or literal
	Note string   `json:"note,omitempty"`
}

// Connector is a REST call designed in the studio.
type Connector struct {
	Key      string            `json:"key"`
	Name     string            `json:"name"`
	Method   string            `json:"method"`
	URL      string            `json:"url"`                // may contain ${field}
	Headers  map[string]string `json:"headers,omitempty"`  // values may be ${secret:NAME}
	Body     map[string]string `json:"body,omitempty"`     // request JSON key -> expression
	Response map[string]string `json:"response,omitempty"` // case field -> JSON path in the response (a.b.0.c)
	Timeout  int               `json:"timeout,omitempty"`  // seconds
	Retries  int               `json:"retries,omitempty"`  // how often it is tried before a person is asked

	Query     map[string]string            `json:"query,omitempty"`     // name after the "?" -> expression; what is empty is left out
	Nest      bool                         `json:"nest,omitempty"`      // a dot in a name of Body leads one level down; what is empty is left out
	Form      bool                         `json:"form,omitempty"`      // sent like a web form instead of JSON
	BodyTypes map[string]string            `json:"bodyTypes,omitempty"` // name in Body -> string | number | integer | boolean the other system insists on
	BodyRows  map[string]map[string]string `json:"bodyRows,omitempty"`  // name in Body that takes a list -> name in its rows -> column of our table
	Rows      map[string]map[string]string `json:"rows,omitempty"`      // case field that is a table -> column -> path inside a row of the answer
	Auth      *ConnectorAuth               `json:"auth,omitempty"`
	Refused   *ConnectorRefused            `json:"refused,omitempty"`
	Source    *ConnectorSource             `json:"source,omitempty"`
}

// ConnectorAuth signs in with more than a header. Secret is a name, its value
// is set on the server.
type ConnectorAuth struct {
	Kind     string `json:"kind"` // basic | oauth2 (client credentials)
	User     string `json:"user"` // user name or client id; may be ${secret:NAME}
	Secret   string `json:"secret"`
	TokenURL string `json:"tokenUrl,omitempty"`
	Scope    string `json:"scope,omitempty"`
	InBody   bool   `json:"inBody,omitempty"` // the token is asked for with id and secret in the form, not in the header
}

// ConnectorRefused lets the flow go on when the other system says no, so that
// the flow decides what happens then.
type ConnectorRefused struct {
	Codes  []int             `json:"codes,omitempty"`  // HTTP answers that mean no; else 400, 404, 409, 410 and 422
	Field  string            `json:"field"`            // yes/no field of the case: true when it went well, false when refused
	Answer map[string]string `json:"answer,omitempty"` // case field -> path in the answer that says no
}

// ConnectorSource is where a connector came from: only told, never read by a call.
type ConnectorSource struct {
	Title     string `json:"title,omitempty"`
	Version   string `json:"version,omitempty"`
	Operation string `json:"operation,omitempty"`
	Checksum  string `json:"checksum,omitempty"`
}

// Normalized returns a copy whose lists are never nil, so JSON clients
// always receive [] instead of null.
func (m *CaseModel) Normalized() *CaseModel {
	if m == nil {
		m = &CaseModel{}
	}
	c := *m
	if c.Stages == nil {
		c.Stages = []Stage{}
	}
	if c.Data == nil {
		c.Data = []DataField{}
	}
	if c.Rules == nil {
		c.Rules = []DataRule{}
	}
	if c.Actions == nil {
		c.Actions = []CaseAction{}
	}
	if c.Decisions == nil {
		c.Decisions = []DecisionTable{}
	}
	if c.Connectors == nil {
		c.Connectors = []Connector{}
	}
	for i := range c.Stages {
		if c.Stages[i].Steps == nil {
			c.Stages[i].Steps = []string{}
		}
	}
	return &c
}

// MarshalJSON writes empty lists as [] rather than null: the web client
// reads their length directly.
func (m CaseModel) MarshalJSON() ([]byte, error) {
	type plain CaseModel
	if m.Stages == nil {
		m.Stages = []Stage{}
	}
	if m.Data == nil {
		m.Data = []DataField{}
	}
	if m.Actions == nil {
		m.Actions = []CaseAction{}
	}
	return json.Marshal(plain(m))
}

func (s Stage) MarshalJSON() ([]byte, error) {
	type plain Stage
	if s.Steps == nil {
		s.Steps = []string{}
	}
	return json.Marshal(plain(s))
}
