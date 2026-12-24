package store

import (
	"context"
	"encoding/json"
	"time"
)

// UserProfile is what work management knows about a person. Users are
// registered automatically when they first call the API (identity and roles
// come from the IAM); skills, capacity and out-of-office are kept here.
type UserProfile struct {
	ID    string `json:"id"`            // the sign-in name
	UID   string `json:"uid,omitempty"` // the id in addresses
	Name  string `json:"name"`
	Email string `json:"email,omitempty"` // where notifications go; never used to sign in
	Login string `json:"login,omitempty"` // the built-in account's e-mail (empty: Email or ID, whichever has the account)
	// PendingEmail is a new notification address waiting for confirmation.
	PendingEmail string     `json:"pendingEmail,omitempty"`
	PendingAt    *time.Time `json:"pendingAt,omitempty"`
	// EmailSelf: the person chose Email. Codes that prove who they are go to
	// EmailProof then, the address an administrator or the provider gave.
	EmailSelf  bool   `json:"emailSelf,omitempty"`
	EmailProof string `json:"emailProof,omitempty"`

	Roles    []string `json:"roles"`
	Skills   []string `json:"skills,omitempty"`
	Capacity int      `json:"capacity,omitempty"` // max open items (0 = unlimited)
	// Attributes such as department or region, used by access rules
	// ("cases of my department"). Set by admins or from sign-in claims.
	Attributes map[string]string `json:"attributes,omitempty"`
	Active     bool              `json:"active"`
	// Until is the last day of the account (2027-09-30); empty = no end.
	Until string `json:"until,omitempty"`
	// Organization is the code of the one organisation the person belongs to.
	Organization string `json:"organization,omitempty"`
	// OrgSelf: the person picked Organization and nobody has decided on it yet.
	OrgSelf  bool         `json:"orgSelf,omitempty"`
	Phone    string       `json:"phone,omitempty"`
	Position string       `json:"position,omitempty"`
	UserType string       `json:"userType,omitempty"`
	OOO      *OutOfOffice `json:"ooo,omitempty"`
	LastSeen time.Time    `json:"lastSeen"`
}

type OutOfOffice struct {
	From     *time.Time `json:"from,omitempty"`
	To       *time.Time `json:"to,omitempty"`
	Delegate string     `json:"delegate,omitempty"` // receives new work meanwhile
	Moved    bool       `json:"moved,omitempty"`    // the work that was open went to them already
}

// Works says that the account can be used: switched on and not past its last day.
func (u *UserProfile) Works(now time.Time) bool {
	return u.Active && (u.Until == "" || now.In(time.Local).Format(time.DateOnly) <= u.Until)
}

// ProofAddress is the last address that the person did not choose alone.
func (u *UserProfile) ProofAddress() string {
	if u.EmailSelf {
		return u.EmailProof
	}
	return u.Email
}

func (u *UserProfile) Away(now time.Time) bool {
	if u.OOO == nil {
		return false
	}
	if u.OOO.From != nil && now.Before(*u.OOO.From) {
		return false
	}
	if u.OOO.To != nil && now.After(*u.OOO.To) {
		return false
	}
	return true
}

// Queue is a shared work basket: members are users with one of its roles
// and/or listed explicitly.
type Queue struct {
	ID          string   `json:"id,omitempty"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Roles       []string `json:"roles,omitempty"`
	Members     []string `json:"members,omitempty"`
	Supervisors []string `json:"supervisors,omitempty"`
	Cursor      int      `json:"cursor,omitempty"` // round-robin position
}

// Calendar defines business time for SLAs.
type Calendar struct {
	Enabled  bool     `json:"enabled"`
	Days     []int    `json:"days"`               // working weekdays, 0 = Sunday
	Start    string   `json:"start"`              // "08:30"
	End      string   `json:"end"`                // "16:30"
	Holidays []string `json:"holidays,omitempty"` // "2026-12-05"
	// HolidayNames are of days in Holidays: "2026-12-05" -> "Father's Day".
	HolidayNames map[string]string `json:"holidayNames,omitempty"`
	TZ           string            `json:"tz,omitempty"` // IANA name, default server local
	// YearOffset is added to the calendar year in case numbers when no
	// fiscal year is given (e.g. 543 for the Buddhist era).
	YearOffset int `json:"yearOffset,omitempty"`
}

type Settings struct {
	Calendar Calendar `json:"calendar"`
	Theme    *Theme   `json:"theme,omitempty"`
	// ThemeTimes are looks for some days (mourning, a celebration) on top of Theme.
	ThemeTimes []TimedTheme `json:"themeTimes,omitempty"`
	// Portal is the look of the pages for everyone: differences from Theme.
	Portal *Theme `json:"portal,omitempty"`
	// SystemRoles maps each system right (admin, supervisor, designer,
	// approver) to the sign-in role names that grant it, so organisations
	// keep their own role names. Unset = the built-in cm:* names.
	SystemRoles map[string][]string `json:"systemRoles,omitempty"`
	// RoleNames are the names people read for the roles of the organisation,
	// by their keys.
	RoleNames map[string]Text `json:"roleNames,omitempty"`
	// UserAttributes are the person attributes this organisation keeps
	// (department, region, ...), used by access rules and routing.
	UserAttributes []UserAttribute `json:"userAttributes,omitempty"`
	// Observability configures the event log: which keys become labels,
	// how long lines are kept, links derived from line text, alert rules.
	Observability *Observability `json:"observability,omitempty"`
	// SignUp lets people create their own account on the sign-in page
	// (built-in sign-in only) and says which roles they get.
	SignUp *SignUp `json:"signUp,omitempty"`
	// Organizations configures the organisation list (categories).
	Organizations *OrgSettings `json:"organizations,omitempty"`
	// Security: second factor, sessions, password policy, trusted proxies.
	Security *Security `json:"security,omitempty"`
	// DashboardsSeeded is set once the default dashboard was created, so a
	// deleted default is not created again.
	DashboardsSeeded bool `json:"dashboardsSeeded,omitempty"`
	// SoloPublish lets one person ask for a release of an app and approve it.
	SoloPublish bool `json:"soloPublish,omitempty"`
	// Files limits uploads: size in MB (0 = 25) and allowed extensions
	// (empty = the default office, PDF and image types).
	Files *FileSettings `json:"files,omitempty"`
}

type SignUp struct {
	Open  bool     `json:"open"`
	Roles []string `json:"roles,omitempty"`
	// UserTypes are offered to registrants; each maps to roles (replaces Roles when set).
	UserTypes []UserType `json:"userTypes,omitempty"`
	// Approval: "auto" activates verified accounts at once, "approval" waits
	// for an organisation administrator or a system administrator.
	Approval string `json:"approval,omitempty"`
	// RequireOrganization makes registrants pick their organisation.
	RequireOrganization bool `json:"requireOrganization,omitempty"`
}

// ExternalLink ties a person here to one account of an outside provider.
// The provider's subject never changes, an e-mail address can.
type ExternalLink struct {
	Issuer  string    `json:"issuer"`
	Subject string    `json:"subject"`
	UserID  string    `json:"userId"`
	At      time.Time `json:"at"`
}

// Credential is a built-in sign-in account (key: lower-case e-mail).
type Credential struct {
	Email       string     `json:"email"`
	UserID      string     `json:"userId"`
	Hash        string     `json:"hash"`
	MustChange  bool       `json:"mustChange,omitempty"`
	Failed      int        `json:"failed,omitempty"`
	LockedUntil *time.Time `json:"lockedUntil,omitempty"`
	ChangedAt   time.Time  `json:"changedAt"`
	ResetID     string     `json:"resetId,omitempty"` // last ADMIN_PASSWORD_RESET applied
	History     []string   `json:"history,omitempty"` // earlier password hashes (newest first)
	MFA         *MFA       `json:"mfa,omitempty"`
}

type Observability struct {
	Labels        []string       `json:"labels,omitempty"`        // keys indexed as labels (rest stay in the line)
	RetentionDays int            `json:"retentionDays,omitempty"` // 0 = 30
	DerivedFields []DerivedField `json:"derivedFields,omitempty"`
	AlertRules    []AlertRule    `json:"alertRules,omitempty"`
	Contacts      []Contact      `json:"contacts,omitempty"`
	Silences      []Silence      `json:"silences,omitempty"`
	Sources       []LogSource    `json:"sources,omitempty"`
	// ExploreRoles may use Explore, the event log API and alert rules
	// (empty = administrators and supervisors only).
	ExploreRoles []string `json:"exploreRoles,omitempty"`
}

// LogSource is an external Loki-compatible endpoint queried like the
// built-in event log. Credentials are secret names, never values.
type LogSource struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`             // loki
	URL    string   `json:"url"`              // base URL, e.g. https://loki.example.com
	Tenant string   `json:"tenant,omitempty"` // X-Scope-OrgID
	Secret string   `json:"secret,omitempty"` // name of a bearer token secret (see app/secrets.go)
	User   string   `json:"user,omitempty"`   // basic auth user (password from Secret)
	Roles  []string `json:"roles,omitempty"`  // who may query (empty = administrators and supervisors)
}

// DerivedField turns text found in a line into a link.
type DerivedField struct {
	Name  string `json:"name"`
	Regex string `json:"regex"` // first capture group is the value
	URL   string `json:"url"`   // may use ${__value.raw}
}

// AlertRule evaluates a metric query on a schedule and notifies contacts.
type AlertRule struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Query     string            `json:"query"`
	Reduce    string            `json:"reduce,omitempty"` // last | max | min | avg | sum
	Op        string            `json:"op"`               // > >= < <= == !=
	Threshold float64           `json:"threshold"`
	Every     string            `json:"every,omitempty"`  // evaluation interval, default 1m
	For       string            `json:"for,omitempty"`    // pending period before firing
	NoData    string            `json:"noData,omitempty"` // ok | alerting | keep
	Labels    map[string]string `json:"labels,omitempty"`
	Message   string            `json:"message,omitempty"`  // template: {{ .Labels.x }} {{ .Value }}
	Contacts  []string          `json:"contacts,omitempty"` // contact ids
	Paused    bool              `json:"paused,omitempty"`
	Source    string            `json:"source,omitempty"` // log source id ("" = event log)
}

// Contact is where alert notifications go.
type Contact struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Emails  []string `json:"emails,omitempty"`
	Webhook string   `json:"webhook,omitempty"` // webhook id
}

// Silence mutes rules whose labels match until Until.
type Silence struct {
	ID       string            `json:"id"`
	Matchers map[string]string `json:"matchers"` // label = value; "rule" matches the rule name
	Until    time.Time         `json:"until"`
	Comment  string            `json:"comment,omitempty"`
}

type UserAttribute struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Options []string `json:"options,omitempty"` // allowed values (empty = free text)
}

// Theme is how the system looks for one organisation (tenant): name, logo,
// colours, type, shape and density. Applied to every screen and the portal.
type Theme struct {
	Product  string `json:"product,omitempty"` // system name in the header, e.g. "Case Tracking"
	Org      string `json:"org,omitempty"`     // organisation name
	Logo     string `json:"logo,omitempty"`    // data: URL (png, jpeg or svg), small
	Accent   string `json:"accent,omitempty"`  // #rrggbb buttons, links, selection
	Header   string `json:"header,omitempty"`  // #rrggbb header bar
	Font     string `json:"font,omitempty"`    // one of the fonts the application carries
	BaseSize int    `json:"baseSize,omitempty"`
	Radius   *int   `json:"radius,omitempty"`  // corner radius in px (0 = Carbon square)
	Density  string `json:"density,omitempty"` // compact | normal | comfortable
	Mode     string `json:"mode,omitempty"`    // light | dark | system
	Footer   string `json:"footer,omitempty"`
	// Design goes further than colours and type. Only apps, their micro apps
	// and the public pages have one; the system's own pages never do.
	Design *Design `json:"design,omitempty"`
}

// Design is how the parts of a page are drawn. An empty value keeps the
// usual one. The words are those of frontend/src/lib/design.ts.
type Design struct {
	Style       string   `json:"style,omitempty"`       // the ready-made look it started from, for the editor only
	Ground      string   `json:"ground,omitempty"`      // #rrggbb behind everything
	Surface     string   `json:"surface,omitempty"`     // #rrggbb cards, tables, forms
	Ink         string   `json:"ink,omitempty"`         // #rrggbb text
	Title       string   `json:"title,omitempty"`       // #rrggbb headings
	Link        string   `json:"link,omitempty"`        // #rrggbb links and what is chosen
	Rail        string   `json:"rail,omitempty"`        // #rrggbb behind the menu
	Icons       string   `json:"icons,omitempty"`       // in the menu: off | on
	Heading     string   `json:"heading,omitempty"`     // font of headings
	HeadingSize int      `json:"headingSize,omitempty"` // px of the title of a page
	Nav         string   `json:"nav,omitempty"`         // side | rail (from top to bottom, with the name of the app on it) | top
	Sign        string   `json:"sign,omitempty"`        // a drawing of the system beside the name, where there is no logo
	Form        string   `json:"form,omitempty"`        // how forms are laid out that do not say it themselves: sections | steps | aside
	Mark        string   `json:"mark,omitempty"`        // where one is in the menu: bar | tint | fill
	Head        string   `json:"head,omitempty"`        // title of a page: plain | band
	Sheet       string   `json:"sheet,omitempty"`       // what a page stands on: parts (on the ground) | whole (one sheet)
	Button      string   `json:"button,omitempty"`      // corner | pill
	Field       string   `json:"field,omitempty"`       // line | box | fill
	Labels      string   `json:"labels,omitempty"`      // top | side
	Card        string   `json:"card,omitempty"`        // flat | line | shadow
	CardRadius  *int     `json:"cardRadius,omitempty"`  // px
	Table       string   `json:"table,omitempty"`       // head | lines | stripes
	Gap         string   `json:"gap,omitempty"`         // tight | normal | wide
	Width       string   `json:"width,omitempty"`       // full | middle
	Charts      []string `json:"charts,omitempty"`      // #rrggbb of the first, second … row of a chart
	State       string   `json:"state,omitempty"`       // a stage or a coloured choice: fill (a tinted ground) | dot (a dot before the word)
	States      []string `json:"states,omitempty"`      // #rrggbb of the eight colours of stages and choices; "" = the usual one
}

// TimedTheme is a look for some days, both included.
type TimedTheme struct {
	Name  string `json:"name"`
	From  string `json:"from"` // 2006-01-02, in the organisation's time zone
	To    string `json:"to"`
	Theme Theme  `json:"theme"` // colours and logo only
	Grey  bool   `json:"grey,omitempty"`
}

type Notification struct {
	ID    string    `json:"id"`
	User  string    `json:"user"`
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"` // assigned | escalated | mention | info
	Title string    `json:"title"`
	Body  string    `json:"body,omitempty"`
	Link  string    `json:"link,omitempty"`
	// the same in English, when whoever wrote it did
	TitleEn string `json:"titleEn,omitempty"`
	BodyEn  string `json:"bodyEn,omitempty"`
	App     string `json:"app,omitempty"`
	Read    bool   `json:"read"`
}

// OutboxMsg is an outgoing message (e-mail) delivered by the notify service
// with retries, so a slow or unavailable mail server never delays case work.
type OutboxMsg struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`           // email | webhook | event
	Hook       string     `json:"hook,omitempty"` // webhook id (kind webhook)
	To         string     `json:"to"`
	Subject    string     `json:"subject"`
	Body       string     `json:"body"`
	Status     string     `json:"status"` // pending | sending | failed
	Attempts   int        `json:"attempts"`
	NextRunAt  time.Time  `json:"nextRunAt"`
	LeaseUntil *time.Time `json:"leaseUntil,omitempty"`
	LastError  string     `json:"lastError,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	// Attachments of an e-mail (scheduled report PDF / Excel).
	Attachments []MailFile `json:"attachments,omitempty"`
	// Personal: a code or link that proves who somebody is; it goes to nobody
	// else, not even in the test mode of an organisation.
	Personal bool `json:"personal,omitempty"`
}

// WorkView is a saved way of looking at the work list: columns, filters,
// grouping, sorting and highlight rules. Personal, or shared with roles.
type WorkView struct {
	ID        string          `json:"id"` // its name: what menus hold
	UID       string          `json:"uid,omitempty"`
	Name      string          `json:"name"`
	Owner     string          `json:"owner"`
	Shared    bool            `json:"shared,omitempty"`
	Roles     []string        `json:"roles,omitempty"` // shared with (empty = everyone)
	Default   bool            `json:"default,omitempty"`
	Scope     string          `json:"scope,omitempty"`    // mine | queue | all (empty = all I can see)
	Answered  string          `json:"answered,omitempty"` // "me": only cases in whose group the reader has given their answer
	Columns   []ViewColumn    `json:"columns"`            // built-in column keys or data.<field>
	Filters   []ViewRule      `json:"filters,omitempty"`
	GroupBy   string          `json:"groupBy,omitempty"`
	SortBy    string          `json:"sortBy,omitempty"`
	SortDesc  bool            `json:"sortDesc,omitempty"`
	Density   string          `json:"density,omitempty"` // normal | compact
	Highlight []ViewHighlight `json:"highlight,omitempty"`
	OpenIn    string          `json:"openIn,omitempty"` // page (default) | panel
	UpdatedAt time.Time       `json:"updatedAt"`

	// Kind "cases" is a list of cases; empty is the work list.
	Kind   string `json:"kind,omitempty"`
	App    string `json:"app,omitempty"`    // the app it was made in
	NameEn string `json:"nameEn,omitempty"` // of a list of an app
	Q      string `json:"q,omitempty"`      // words the cases contain
	// Totals are the columns added up; none named = every amount, "-" = none.
	Totals []string `json:"totals,omitempty"`
	// Bars are columns drawn as progress: of "100", or of another column.
	Bars map[string]string `json:"bars,omitempty"`
	Size int               `json:"size,omitempty"` // rows on a page

	// Look "cards" draws every case as a card instead of a row of the table.
	Look string    `json:"look,omitempty"`
	Card *ViewCard `json:"card,omitempty"`
	// Act is a button in the row to the open work the reader may do.
	Act *ViewAct `json:"act,omitempty"`
	// Set: lists of an app with the same word stand together as tabs with
	// their numbers; "-" keeps a list off the tabs.
	Set     string       `json:"set,omitempty"`
	Sorts   []ViewSort   `json:"sorts,omitempty"` // what the reader may sort by, in a menu
	Summary *ViewSummary `json:"summary,omitempty"`
	Empty   Text         `json:"empty,omitzero"` // said when no case is in the list

	// Labels are the list's own words for its columns, wherever they stand:
	// as a heading, under another value, on a card and in the menu to sort by.
	Labels map[string]Text `json:"labels,omitempty"`
	// Asks are columns the reader narrows the list by with one choice;
	// "summary" is the group of the summary.
	Asks []string `json:"asks,omitempty"`
	// Heading is the title of the page for all lists of a set.
	Heading Text      `json:"heading,omitzero"`
	Lead    *ViewLead `json:"lead,omitempty"`
	Hint    Text      `json:"hint,omitzero"` // in the empty search box
	New     *ViewNew  `json:"new,omitempty"`
}

// ViewLead is a line under the title of a list: whose cases, how many and how
// much, from its summary.
type ViewLead struct {
	Figure Text `json:"figure,omitzero"` // what the amount is called; else as in the summary
}

// ViewNew is the button that opens a new case from a list.
type ViewNew struct {
	Label Text `json:"label,omitzero"`
	Off   bool `json:"off,omitempty"` // the list has none
}

// ViewColumn is a column of a view and, in a list of cases, the columns
// written small under it in the same cell. In JSON one without any is only
// its key.
type ViewColumn struct {
	Key   string
	Under []string
}

func (c ViewColumn) MarshalJSON() ([]byte, error) {
	if len(c.Under) == 0 {
		return json.Marshal(c.Key)
	}
	return json.Marshal(map[string]any{"key": c.Key, "under": c.Under})
}

func (c *ViewColumn) UnmarshalJSON(b []byte) error {
	*c = ViewColumn{}
	if json.Unmarshal(b, &c.Key) == nil {
		return nil
	}
	var x struct {
		Key   string   `json:"key"`
		Under []string `json:"under"`
	}
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	*c = ViewColumn(x)
	return nil
}

// Cols are plain columns.
func Cols(keys ...string) []ViewColumn {
	out := make([]ViewColumn, len(keys))
	for i, k := range keys {
		out[i].Key = k
	}
	return out
}

// Keys are the columns of a view without what stands under them.
func (v *WorkView) Keys() []string {
	out := make([]string, len(v.Columns))
	for i, c := range v.Columns {
		out[i] = c.Key
	}
	return out
}

// ViewCard says which column stands at which place of a card. "summary" is a column
// too: the group of the summary the case is in.
type ViewCard struct {
	Tile      string          `json:"tile,omitempty"` // the small box in front
	TileLabel Text            `json:"tileLabel,omitzero"`
	TileWords map[string]Text `json:"tileWords,omitempty"` // shorter words for the values of the tile
	Title     string          `json:"title,omitempty"`
	Under     []string        `json:"under,omitempty"` // the small line under the title
	State     string          `json:"state,omitempty"`
	Figure    string          `json:"figure,omitempty"`
	Date      string          `json:"date,omitempty"` // of a field without a value: the day the case was opened
}

type ViewAct struct {
	Label Text `json:"label"`
	Main  bool `json:"main,omitempty"` // it stands out: what the list is there for
}

type ViewSort struct {
	Key   string `json:"key"`
	Dir   string `json:"dir,omitempty"` // asc (or empty) | desc
	Label Text   `json:"label,omitzero"`
}

// ViewSummary is a band above a list that counts all its cases, whatever the
// reader looks for in it.
type ViewSummary struct {
	Figure string     `json:"figure,omitempty"` // the column added up
	Label  Text       `json:"label,omitzero"`
	Count  Text       `json:"count,omitzero"` // what the cases are called
	Part   *ViewPart  `json:"part,omitempty"` // some of them, as a share of all
	By     string     `json:"by,omitempty"`   // "stage": a line for every stage that has cases
	Groups []ViewPart `json:"groups,omitempty"`
	Of     string     `json:"of,omitempty"` // another list, whose cases are counted instead
}

type ViewPart struct {
	Label Text       `json:"label"`
	Color string     `json:"color,omitempty"` // "1".."8", like a stage
	Where []ViewRule `json:"where"`
	Of    Text       `json:"of,omitzero"` // of the part: what it is a share of ("of the amount asked for")
}

type ViewRule struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value,omitempty"`
}

type ViewHighlight struct {
	When  []ViewRule `json:"when"`
	Color string     `json:"color"` // red | amber | blue | green
	// Column colours one cell; empty = the row.
	Column string `json:"column,omitempty"`
}

// Webhook sends case events to another system. The signing secret is never
// stored: Secret names a variable of the server (see app/secrets.go).
type Webhook struct {
	ID          string     `json:"id"` // its name
	UID         string     `json:"uid,omitempty"`
	Name        string     `json:"name"`
	URL         string     `json:"url"`
	Events      []string   `json:"events"`                // e.g. case.completed; "*" = all
	ProcessKeys []string   `json:"processKeys,omitempty"` // only these case types (empty = all)
	Secret      string     `json:"secret,omitempty"`      // secret name for the HMAC signature
	IncludeData bool       `json:"includeData,omitempty"` // add case data to the payload
	Active      bool       `json:"active"`
	LastAt      *time.Time `json:"lastAt,omitempty"`
	LastStatus  string     `json:"lastStatus,omitempty"`
	LastError   string     `json:"lastError,omitempty"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Dashboard is a page of widgets built without code, shared with roles.
type Dashboard struct {
	ID      string     `json:"id"` // its name: what menus and pages hold
	UID     string     `json:"uid,omitempty"`
	Name    string     `json:"name"`
	NameEn  string     `json:"nameEn,omitempty"` // where people read English, like the others that end in En
	Owner   string     `json:"owner"`
	Roles   []string   `json:"roles,omitempty"` // shared with (empty = only the owner)
	Days    int        `json:"days,omitempty"`  // default period
	Process string     `json:"process,omitempty"`
	Where   []ViewRule `json:"where,omitempty"` // dashboard-wide filter
	Widgets []Widget   `json:"widgets"`
	Refresh int        `json:"refresh,omitempty"` // seconds
	// Time range as relative expressions ("now-7d", "now") or RFC 3339.
	From        string         `json:"from,omitempty"`
	To          string         `json:"to,omitempty"`
	Variables   []DashVar      `json:"variables,omitempty"`
	Annotations []Annotation   `json:"annotations,omitempty"`
	Folder      string         `json:"folder,omitempty"`
	Filters     []ReaderFilter `json:"filters,omitempty"` // what its reader may filter by
	Report      *Report        `json:"report,omitempty"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	UpdatedBy   string         `json:"updatedBy,omitempty"`
	Rev         int            `json:"rev,omitempty"` // counts the saves: an older copy may not overwrite a newer one
	// Official figures change only after somebody else approved the change;
	// until then it waits in Draft.
	Official bool       `json:"official,omitempty"`
	Draft    *DashDraft `json:"draft,omitempty"`
}

// DashDraft is a change of an official dashboard that people do not see yet.
type DashDraft struct {
	Content *Dashboard `json:"content"`
	Status  string     `json:"status"` // draft | sent | returned
	By      string     `json:"by"`     // who changed it last
	At      time.Time  `json:"at"`
	Note    string     `json:"note,omitempty"`   // what changed, for the approver
	Reason  string     `json:"reason,omitempty"` // why it was returned
}

// Report e-mails a summary of a dashboard on a schedule.
type Report struct {
	Enabled  bool       `json:"enabled"`
	Every    string     `json:"every"`             // daily | weekly | monthly
	At       string     `json:"at,omitempty"`      // HH:MM in the business calendar's time zone (server local)
	Weekday  int        `json:"weekday,omitempty"` // 0 Sunday .. 6 Saturday (weekly)
	Day      int        `json:"day,omitempty"`     // 1..28 (monthly)
	Emails   []string   `json:"emails"`
	Subject  string     `json:"subject,omitempty"`
	Formats  []string   `json:"formats,omitempty"` // attachments: pdf | xlsx
	LastSent *time.Time `json:"lastSent,omitempty"`
	App      string     `json:"app,omitempty"` // the app it was set up in: only its cases are counted
}

// DashVar is a dashboard variable used in queries as $name.
type DashVar struct {
	Name       string   `json:"name"`
	Label      string   `json:"label,omitempty"`
	Type       string   `json:"type"`            // query | custom | interval | textbox | constant | adhoc
	Query      string   `json:"query,omitempty"` // label_values({sel}, label) | label_names()
	Options    []string `json:"options,omitempty"`
	Multi      bool     `json:"multi,omitempty"`
	IncludeAll bool     `json:"includeAll,omitempty"`
	Default    []string `json:"default,omitempty"`
	Hidden     bool     `json:"hidden,omitempty"`
}

// Annotation marks events from a log query on every time chart.
type Annotation struct {
	Name   string `json:"name"`
	Query  string `json:"query"`
	Color  string `json:"color,omitempty"`
	Text   string `json:"text,omitempty"` // field shown as the label, default the line
	Hidden bool   `json:"hidden,omitempty"`
}

// Pos places a panel on the 24-column grid.
type Pos struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Widget is one block of a dashboard.
type Widget struct {
	ID        string     `json:"id"`
	Type      string     `json:"type"` // chart | figures | pivot | cases | work | sla | text
	Title     string     `json:"title"`
	TitleEn   string     `json:"titleEn,omitempty"`
	W         int        `json:"w"`                // width in twelfths
	Source    string     `json:"source,omitempty"` // cases | work
	Measures  []Measure  `json:"measures,omitempty"`
	GroupBy   string     `json:"groupBy,omitempty"`
	SplitBy   string     `json:"splitBy,omitempty"`
	Where     []ViewRule `json:"where,omitempty"`
	Chart     string     `json:"chart,omitempty"` // see chartKinds in app/dashkinds.go
	Limit     int        `json:"limit,omitempty"`
	Text      string     `json:"text,omitempty"`
	TextEn    string     `json:"textEn,omitempty"`
	Compare   bool       `json:"compare,omitempty"`   // figures: against the previous period
	CompareTo string     `json:"compareTo,omitempty"` // "" the period before | year: the same days a year before
	Process   string     `json:"process,omitempty"`   // only cases of this case type, whatever the dashboard shows
	Columns   []string   `json:"columns,omitempty"`   // cases: the columns shown after number and title
	// DateField is the date the period applies to: created | closed |
	// data.<date field> | open (still open at the end of the period) | any (no
	// period). "" chooses what fits what is counted.
	DateField string `json:"dateField,omitempty"`
	Sort      string `json:"sort,omitempty"` // of groups: "" the largest first | name
	// Rows counts the rows of a table ("data.<table>") instead of cases; their
	// columns are then the fields "data.<table>.<column>". "#moves": the steps
	// from one stage to the next (move.from, move.to, move.days).
	Rows   string `json:"rows,omitempty"`
	Switch string `json:"switch,omitempty"` // the reader may switch between the number and the sum of this field
	Help   string `json:"help,omitempty"`   // what the panel shows, for its reader
	// Tables: a total row, a total column (pivots), the share of the total, the
	// difference to the time compared with. Others puts the groups over the
	// limit together, in charts as well.
	Total    bool `json:"total,omitempty"`
	TotalCol bool `json:"totalCol,omitempty"`
	Share    bool `json:"share,omitempty"`
	Change   bool `json:"change,omitempty"`
	Others   bool `json:"others,omitempty"`
	// Event-log panels (type "query"): a query per series, a visualisation
	// and its options, transformations, links.
	Pos       *Pos             `json:"pos,omitempty"`
	Queries   []PanelQuery     `json:"queries,omitempty"`
	Viz       string           `json:"viz,omitempty"` // timeseries | bar | stat | gauge | bargauge | table | logs | pie | heatmap | histogram | text
	Options   map[string]any   `json:"options,omitempty"`
	Transform []map[string]any `json:"transform,omitempty"`
	Links     []PanelLink      `json:"links,omitempty"`
	Repeat    string           `json:"repeat,omitempty"` // variable name: one copy per value
	Row       bool             `json:"row,omitempty"`    // a collapsible row header
	Collapsed bool             `json:"collapsed,omitempty"`
}

type PanelQuery struct {
	Ref    string `json:"ref"` // A, B, ...
	Expr   string `json:"expr"`
	Legend string `json:"legend,omitempty"` // {{label}} template
	Hide   bool   `json:"hide,omitempty"`
	Source string `json:"source,omitempty"` // log source id ("" = event log)
}

type PanelLink struct {
	Title string `json:"title"`
	URL   string `json:"url"` // ${__field.labels.x}, ${__value.raw}, $var
}

// Measure is a figure: an aggregate over a field, optionally filtered.
type Measure struct {
	Label   string     `json:"label"`
	LabelEn string     `json:"labelEn,omitempty"`
	Agg     string     `json:"agg"`             // count | sum | avg | median | p90 | min | max | distinct | calc
	Field   string     `json:"field,omitempty"` // data.<x> | data.<table>.<column> | cycleHours | ageHours
	Where   []ViewRule `json:"where,omitempty"`
	// Process counts only cases of this case type, so one chart can hold
	// two subjects side by side.
	Process string   `json:"process,omitempty"`
	Goal    *float64 `json:"goal,omitempty"` // what the figure should reach
	// ID names the measure for others of the same widget: a calculated one
	// (agg calc: A Op B) and one that is the target of another (GoalFrom).
	ID       string `json:"id,omitempty"`
	Op       string `json:"op,omitempty"` // percent | divide | minus | plus
	A        string `json:"a,omitempty"`
	B        string `json:"b,omitempty"`
	GoalFrom string `json:"goalFrom,omitempty"`
	Hide     bool   `json:"hide,omitempty"` // only there to calculate with
	// GroupBy and DateField replace those of the widget for this measure, so
	// "agency" of one case type can stand beside "owner unit" of another.
	GroupBy   string        `json:"groupBy,omitempty"`
	DateField string        `json:"dateField,omitempty"`
	Format    *NumberFormat `json:"format,omitempty"`
	// Tone is the colour this figure is drawn in, one of the eight of stages:
	// "1".."8" or blue | teal | green | yellow | orange | red | purple | grey.
	// Without one it takes its turn among the colours of charts.
	Tone string `json:"tone,omitempty"`
}

// AccessPolicy says what one role may do. Entries target a case type
// ("case:<key>") or an area ("area:operations", "area:studio",
// "area:dashboards").
type AccessPolicy struct {
	ID      string        `json:"id,omitempty"`
	Role    string        `json:"role"`
	Entries []AccessEntry `json:"entries"`
	// OnlyListed: people with this role see no case types other than the
	// ones listed here (e.g. external users), including types added later.
	OnlyListed bool      `json:"onlyListed,omitempty"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type AccessEntry struct {
	Target     string     `json:"target"`
	Level      string     `json:"level"`           // none | view | work | manage
	Scope      []ViewRule `json:"scope,omitempty"` // only matching cases; values $me or $user.<attribute>
	Any        bool       `json:"any,omitempty"`   // scope rules joined by OR
	Actions    []string   `json:"actions,omitempty"`
	AllActions bool       `json:"allActions,omitempty"` // every action, including ones added later
	// OwnOrganization limits the entry to cases whose requester organisation
	// is the person's own organisation.
	OwnOrganization bool `json:"ownOrganization,omitempty"`
	// AndBelow widens OwnOrganization to the organisations below the person's own.
	AndBelow bool `json:"andBelow,omitempty"`
	// Without are the rights taken away: export | print | delete.
	Without []string `json:"without,omitempty"`
}

// AssignRule is an organisation-wide work distribution rule. Rules are
// checked in order and the first that matches decides: who gets the work,
// a cap per person, extra urgency and SLA. Built in the admin screen.
type AssignRule struct {
	ID        string       `json:"id"` // its name
	UID       string       `json:"uid,omitempty"`
	Name      string       `json:"name"`
	Order     int          `json:"order"`
	Active    bool         `json:"active"`
	When      []ViewRule   `json:"when"`          // fields: caseType, step, stage, role, urgency, data.<field>
	Any       bool         `json:"any,omitempty"` // OR instead of AND
	Then      AssignAction `json:"then"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

type AssignAction struct {
	Mode         string `json:"mode"` // keep | role | queue | user | workload | roundrobin | skill
	Queue        string `json:"queue,omitempty"`
	Role         string `json:"role,omitempty"`
	User         string `json:"user,omitempty"`
	Skill        string `json:"skill,omitempty"`
	MaxPerPerson int    `json:"maxPerPerson,omitempty"` // skip people with this many open items
	Urgency      int    `json:"urgency,omitempty"`      // added to the item's urgency
	SLA          string `json:"sla,omitempty"`          // replaces the step's deadline, ISO-8601 duration
	Goal         string `json:"goal,omitempty"`
}

// Routing decides who gets a step's work item.
type Routing struct {
	Mode  string `json:"mode,omitempty"`  // role (default) | queue | user | workload | roundrobin | skill | expression
	Queue string `json:"queue,omitempty"` // queue key for queue / workload / roundrobin / skill
	User  string `json:"user,omitempty"`  // fixed user or ${expression}
	Skill string `json:"skill,omitempty"`
	Expr  string `json:"expr,omitempty"` // expression returning a user id
	// Related (mode related): someone tied to the case — "requester",
	// "requester.<attribute>" (a user id kept on the requester's profile,
	// e.g. requester.manager) or "step:<node id>" (who did that step).
	Related string `json:"related,omitempty"`
	// Fallback sends the work to this queue (or role) when nobody is found.
	FallbackQueue string `json:"fallbackQueue,omitempty"`
	FallbackRole  string `json:"fallbackRole,omitempty"`
	// NotSame keeps the work from people who already acted on the case:
	// "requester" and / or "previous" (anyone who completed a step of it).
	NotSame []string `json:"notSame,omitempty"`
}

// Escalation runs when a work item passes its goal or deadline.
type Escalation struct {
	At     string `json:"at"`               // goal | deadline
	Do     string `json:"do"`               // notify | urgency | reassign | queue
	Target string `json:"target,omitempty"` // user / queue / "supervisors" / "assignee"
	Amount int    `json:"amount,omitempty"` // urgency points
	// A reminder: Wait before or after At, then every Every, Times in all.
	// Target may also be "role:<role>" or "requester".
	Wait   string `json:"wait,omitempty"`
	Before bool   `json:"before,omitempty"`
	Every  string `json:"every,omitempty"`
	Times  int    `json:"times,omitempty"`
}

type WorkOps interface {
	PutUser(ctx context.Context, u *UserProfile) error
	GetUser(ctx context.Context, id string) (*UserProfile, error)
	ListUsers(ctx context.Context) ([]*UserProfile, error)

	PutQueue(ctx context.Context, q *Queue) error
	GetQueue(ctx context.Context, key string) (*Queue, error)
	ListQueues(ctx context.Context) ([]*Queue, error)
	DeleteQueue(ctx context.Context, key string) error

	PutCredential(ctx context.Context, c *Credential) error
	GetCredential(ctx context.Context, email string) (*Credential, error)
	PutExternalLink(ctx context.Context, l *ExternalLink) error
	GetExternalLink(ctx context.Context, issuer, subject string) (*ExternalLink, error)
	ExternalLinkOf(ctx context.Context, issuer, userID string) (*ExternalLink, error)
	DeleteExternalLinks(ctx context.Context, userID string) error
	CountCredentials(ctx context.Context) (int, error)

	GetSettings(ctx context.Context) (*Settings, error)
	PutSettings(ctx context.Context, s *Settings) error
	// UpdateSettings changes part of the settings: fn gets the stored
	// document, locked, so that sections saved at the same time (or by
	// different pages) never overwrite each other.
	UpdateSettings(ctx context.Context, fn func(*Settings) error) error

	AddNotification(ctx context.Context, n *Notification) error
	ListNotifications(ctx context.Context, user string, limit int) ([]*Notification, error)
	MarkNotificationsRead(ctx context.Context, user string, ids []string) error
	// SettleNotifications marks what everybody was told of these kinds about a
	// link as read: nothing is left to do there. What holder was told of being
	// given the work ("assigned") stays; "" settles that of everybody.
	SettleNotifications(ctx context.Context, link string, kinds []string, holder string) error

	// CasesSince lists the cases a dashboard may count from a time on, archived
	// ones too, the newest first: running, opened or changed since then, or
	// with one of the dates of their data (dateKeys) since then. It may return
	// more than that.
	CasesSince(ctx context.Context, processKeys []string, since time.Time, dateKeys []string, limit int) ([]*Case, error)

	KeptStore
	StampStore
	PutDashboard(ctx context.Context, d *Dashboard) error
	ListDashboards(ctx context.Context) ([]*Dashboard, error)
	DeleteDashboard(ctx context.Context, id string) error

	PutReportTemplate(ctx context.Context, t *ReportTemplate) error
	ListReportTemplates(ctx context.Context) ([]*ReportTemplate, error)
	DeleteReportTemplate(ctx context.Context, id string) error

	PutAccess(ctx context.Context, p *AccessPolicy) error
	ListAccess(ctx context.Context) ([]*AccessPolicy, error)
	DeleteAccess(ctx context.Context, role string) error

	PutAssignRule(ctx context.Context, r *AssignRule) error
	ListAssignRules(ctx context.Context) ([]*AssignRule, error)
	DeleteAssignRule(ctx context.Context, id string) error

	PutWebhook(ctx context.Context, h *Webhook) error
	ListWebhooks(ctx context.Context) ([]*Webhook, error)
	DeleteWebhook(ctx context.Context, id string) error
	ListOutbox(ctx context.Context, kind, status string, limit int) ([]*OutboxMsg, error)

	PutView(ctx context.Context, v *WorkView) error
	ListViews(ctx context.Context) ([]*WorkView, error)
	DeleteView(ctx context.Context, id string) error

	PutOutbox(ctx context.Context, m *OutboxMsg) error
	// LeaseOutbox claims due messages (or ones whose sender died) until now+lease.
	LeaseOutbox(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]*OutboxMsg, error)
	DeleteOutbox(ctx context.Context, id string) error

	// SLADue returns open work whose goal or deadline passed and was not yet
	// handled, the earliest first; not what failed and rests until later.
	SLADue(ctx context.Context, now time.Time, limit int) ([]*Work, error)
	// OpenCounts returns open/claimed item counts per assignee.
	OpenCounts(ctx context.Context) (map[string]int, error)
}

type FileSettings struct {
	MaxMB int      `json:"maxMb,omitempty"`
	Types []string `json:"types,omitempty"` // extensions without the dot: pdf, docx, png ...
}

// DropDraft takes the unfinished answers off, with who wrote them and when.
func (w *Work) DropDraft() { w.Draft, w.DraftAt, w.DraftBy, w.DraftPage = nil, nil, "", "" }
