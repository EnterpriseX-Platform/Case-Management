package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// Text is a label in Thai and, where given, English. In JSON it is a plain
// string (one language) or {"th": ..., "en": ...}.
type Text struct{ Th, En string }

func (t Text) String() string {
	if t.Th != "" {
		return t.Th
	}
	return t.En
}

// In gives the text in one language, or in the other when it has none.
func (t Text) In(lang string) string {
	if lang == "en" && t.En != "" {
		return t.En
	}
	return t.String()
}

func (t Text) MarshalJSON() ([]byte, error) {
	if t.En == "" {
		return json.Marshal(t.Th)
	}
	return json.Marshal(map[string]string{"th": t.Th, "en": t.En})
}

func (t *Text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = Text{Th: s}
		return nil
	}
	var m struct{ Th, En string }
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	*t = Text{Th: m.Th, En: m.En}
	return nil
}

// App puts case types ("micro apps") together under one address with its own
// menu, first page, look and rights. What people use is a release: a frozen
// copy of the content. Who may open the app and who looks after it is not part
// of a release and counts at once.
type App struct {
	ID     string     `json:"id,omitempty"`
	Key    string     `json:"key"`
	Status string     `json:"status"`         // draft (never published) | live | paused
	Live   int        `json:"live,omitempty"` // number of the release in use
	Last   int        `json:"last,omitempty"` // highest release number given out
	Draft  AppContent `json:"draft"`
	Access AppAccess  `json:"access"`
	Team   []AppDuty  `json:"team,omitempty"`
	Review *Review    `json:"review,omitempty"`
	Rev    int        `json:"rev"` // two people editing at once: the second save is refused
	// OldRoles and OldParts are what running cases still need of releases that
	// are not in use any more: who has a role the app dropped, and who sees the
	// cases of a case type it dropped.
	OldRoles  []AppRole `json:"oldRoles,omitempty"`
	OldParts  []AppPart `json:"oldParts,omitempty"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedBy string    `json:"updatedBy,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AppAccess says who may open the app. Nobody, until it is set.
type AppAccess struct {
	Everyone bool        `json:"everyone,omitempty"` // everyone who can sign in to the organisation
	Roles    []string    `json:"roles,omitempty"`    // roles of the organisation
	Members  []AppMember `json:"members,omitempty"`  // people by name
}

// AppMember is a person let in by name, with the app roles given to them. It
// is not part of a release: going back to an older one never gives a right
// back that was taken away.
type AppMember struct {
	User  string   `json:"user"`
	Roles []string `json:"roles,omitempty"`
	// Until ends it by itself; nil = until somebody takes it away.
	Until *time.Time `json:"until,omitempty"`
}

// Review says when somebody last went through who may use the app.
type Review struct {
	By string    `json:"by"`
	At time.Time `json:"at"`
}

// AppDuty gives one person a duty in this app only.
type AppDuty struct {
	User string `json:"user"`
	Duty string `json:"duty"` // owner | designer | approver | editor | dpo | auditor
}

type AppContent struct {
	Name        Text             `json:"name"`
	Short       Text             `json:"short,omitzero"` // in the bar at the top, when the name is long
	Description string           `json:"description,omitempty"`
	Parts       []AppPart        `json:"parts,omitempty"`
	Roles       []AppRole        `json:"roles,omitempty"`
	Menu        []AppMenu        `json:"menu,omitempty"`
	Homes       []AppHome        `json:"homes,omitempty"`
	Theme       *Theme           `json:"theme,omitempty"` // differences from the organisation's theme
	Notice      *AppNotice       `json:"notice,omitempty"`
	Datasets    []Dataset        `json:"datasets,omitempty"`
	Screens     []Screen         `json:"screens,omitempty"`    // copies, in a release only
	Dashboards  []Dashboard      `json:"dashboards,omitempty"` // copies, in a release only
	Reports     []ReportTemplate `json:"reports,omitempty"`    // copies, in a release only
	// Lists are lists of cases made for the app: tabs of its case list, menu
	// entries and blocks of its pages.
	Lists []WorkView `json:"lists,omitempty"`
	Views []WorkView `json:"views,omitempty"` // copies of shared views its pages show, in a release only
	// Period: the app works by year; what it shows follows the year chosen.
	Period *AppPeriod `json:"period,omitempty"`
	// Site is the app for people without an account of the organisation.
	Site *AppSite `json:"site,omitempty"`
	// Needs are what the app wants from systems outside, Linked the tables of
	// them it works with.
	Needs  []Need   `json:"needs,omitempty"`
	Linked []Linked `json:"linked,omitempty"`
}

// Dataset is a table other systems read: the cases of one case type, or the
// rows of one of its tables. Whoever reads gets the cases and fields their own
// rights allow.
type Dataset struct {
	Key     string          `json:"key"` // its name in the address
	Name    string          `json:"name"`
	About   string          `json:"about,omitempty"`
	Process string          `json:"process"`
	Table   string          `json:"table,omitempty"` // field of the table; "" = one row a case
	Columns []DatasetColumn `json:"columns"`
	Where   []ViewRule      `json:"where,omitempty"`
	Roles   []string        `json:"roles,omitempty"` // systems with one of these roles of the app; none = every system of the app
	Open    *OpenData       `json:"open,omitempty"`  // also for everybody, once a second person approved it
}

type DatasetColumn struct {
	Field string `json:"field"` // number, title, stage … | data.<field> | row.<column>
	Label string `json:"label"`
}

// OpenData is what everybody gets of a dataset: rows that are equal in the
// chosen columns count together, and too small groups are left out.
type OpenData struct {
	Title   Text     `json:"title"`
	About   Text     `json:"about"`
	Licence string   `json:"licence"`
	Columns []string `json:"columns"` // fields of the dataset
	Least   int      `json:"least"`   // the smallest group shown
}

// AppPeriod says by which year an app works.
type AppPeriod struct {
	By    string `json:"by"`              // fiscalYear | calendarYear
	Ahead int    `json:"ahead,omitempty"` // people start in the year so many after this one
}

// AppPart is a case type in the app, at a fixed version.
type AppPart struct {
	Process   string        `json:"process"`
	VersionID string        `json:"versionId"`
	VersionNo int           `json:"versionNo,omitempty"`
	Prefix    string        `json:"prefix,omitempty"` // case numbers in this app start with it
	Rules     []AppPartRule `json:"rules,omitempty"`
	Pick      *PartPick     `json:"pick,omitempty"` // other versions, by rules
	// Public: people without an account send in this case type on the web
	Public *PublicService `json:"public,omitempty"`
	Theme  *Theme         `json:"theme,omitempty"` // differences from the app's look, on the pages of this case type
}

// PublicService is a case type offered to the public. They fill in the form
// of its first step.
type PublicService struct {
	Title Text   `json:"title"`
	Intro Text   `json:"intro"`           // who it is for, what to prepare
	Days  int    `json:"days,omitempty"`  // promised in so many working days; 0 = nothing promised
	Email string `json:"email,omitempty"` // field of the form with the e-mail address; empty = nothing is sent
	Name  string `json:"name,omitempty"`  // field with the name of the person
}

// AppPartRule is what one role of the app may do with the cases of a part.
type AppPartRule struct {
	Role   string `json:"role"` // role of the app; "*" = everyone in the app
	Create bool   `json:"create,omitempty"`
	See    string `json:"see,omitempty"`    // "" only one's own | org | all
	Manage bool   `json:"manage,omitempty"` // also reassign, cancel, correct

	Without []string `json:"without,omitempty"` // rights taken away: export | print | delete
}

// AppRole is a role the flows of the app ask for, and who has it here.
type AppRole struct {
	Key   string   `json:"key"`
	Name  Text     `json:"name"`
	Roles []string `json:"roles,omitempty"` // roles of the organisation that have it
}

type AppMenu struct {
	Key   string   `json:"key"`
	Label Text     `json:"label"`
	Group Text     `json:"group"` // heading above the entries that share it
	Kind  string   `json:"kind"`  // home | work | cases | list | new | dashboard | page | report | news | documents | calendar | link
	Ref   string   `json:"ref,omitempty"`
	Roles []string `json:"roles,omitempty"` // roles of the app; empty = everyone in the app
	Icon  string   `json:"icon,omitempty"`  // name of a picture of the web application; empty = the usual one of the kind
	// Count is the number beside it: "work" = work waiting for the person, "own"
	// = the cases of its own list, "none", or a list of the app. Empty: work
	// shows its number, others show none.
	Count string `json:"count,omitempty"`
}

// AppHome is the first page of some roles; the first that fits is used.
type AppHome struct {
	Roles []string `json:"roles,omitempty"`
	Kind  string   `json:"kind"` // page | dashboard | work
	Ref   string   `json:"ref,omitempty"`
}

// AppNotice is the privacy notice of the app.
type AppNotice struct {
	Title Text   `json:"title"`
	Body  Text   `json:"body"`
	URL   string `json:"url,omitempty"`
}

// AppRelease is a numbered copy of an app's content. It never changes after
// it was asked for; only its status does.
type AppRelease struct {
	App         string     `json:"app"`
	No          int        `json:"no"`
	Status      string     `json:"status"` // requested | live | replaced | refused
	Note        string     `json:"note,omitempty"`
	Content     AppContent `json:"content"`
	Checks      []AppCheck `json:"checks,omitempty"` // what the check before publishing said
	RequestedBy string     `json:"requestedBy"`
	RequestedAt time.Time  `json:"requestedAt"`
	DecidedBy   string     `json:"decidedBy,omitempty"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
	Reason      string     `json:"reason,omitempty"` // why it was refused, or why people went back to it
	Solo        bool       `json:"solo,omitempty"`   // one person asked for it and approved it
	// Submitted are the versions that went into review with this release, and
	// Marks what each version looked like then (version id -> checksum).
	Submitted []string          `json:"submitted,omitempty"`
	Marks     map[string]string `json:"marks,omitempty"`
}

// AppCheck is one finding of the check before publishing.
type AppCheck struct {
	Level string            `json:"level"` // error | warning
	Code  string            `json:"code"`
	Args  map[string]string `json:"args,omitempty"`
	Tab   string            `json:"tab,omitempty"` // where to put it right
}

// AppStore keeps apps and their releases.
type AppStore interface {
	PutApp(ctx context.Context, a *App) error
	GetApp(ctx context.Context, key string) (*App, error)
	// LockApp reads an app that is about to change: until the transaction
	// ends nobody else gets it this way. Also for an address not used yet.
	LockApp(ctx context.Context, key string) (*App, error)
	ListApps(ctx context.Context) ([]*App, error)
	DeleteApp(ctx context.Context, key string) error
	PutAppRelease(ctx context.Context, r *AppRelease) error
	GetAppRelease(ctx context.Context, app string, no int) (*AppRelease, error)
	// ListAppReleases returns the newest first, without their content.
	ListAppReleases(ctx context.Context, app string) ([]*AppRelease, error)
	// AdoptCases moves the cases of a case type that are outside every app
	// into one, archived ones too. Open work for one of the roles is then
	// addressed to that role of the app (prefix + role).
	AdoptCases(ctx context.Context, app, processKey, prefix string, roles []string) (int, error)
	// AppCases counts the cases of a case type in an app ("" = outside every
	// app), archived ones too. processKey "" = of every case type.
	AppCases(ctx context.Context, app, processKey string) (int, error)
}

func relKey(app string, no int) string { return fmt.Sprintf("%s#%06d", app, no) }

// ---- memory

func (m *Memory) PutApp(ctx context.Context, a *App) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.apps == nil {
		m.apps = map[string]*App{}
	}
	a.ID = m.ident(KindApp, a.Key)
	m.apps[a.Key] = cp(a)
	return nil
}

func (m *Memory) GetApp(ctx context.Context, key string) (*App, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.apps[key]; ok {
		return cp(a), nil
	}
	return nil, ErrNotFound
}

// Memory runs one transaction at a time.
func (m *Memory) LockApp(ctx context.Context, key string) (*App, error) { return m.GetApp(ctx, key) }

func (m *Memory) ListApps(ctx context.Context) ([]*App, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*App
	for _, a := range m.apps {
		out = append(out, cp(a))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (m *Memory) DeleteApp(ctx context.Context, key string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.apps, key)
	m.forget(KindApp, key)
	for k, r := range m.appRels {
		if r.App == key {
			delete(m.appRels, k)
		}
	}
	return nil
}

func (m *Memory) PutAppRelease(ctx context.Context, r *AppRelease) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.appRels == nil {
		m.appRels = map[string]*AppRelease{}
	}
	m.appRels[relKey(r.App, r.No)] = cp(r)
	return nil
}

func (m *Memory) GetAppRelease(ctx context.Context, app string, no int) (*AppRelease, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.appRels[relKey(app, no)]; ok {
		return cp(r), nil
	}
	return nil, ErrNotFound
}

func (m *Memory) ListAppReleases(ctx context.Context, app string) ([]*AppRelease, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*AppRelease
	for _, r := range m.appRels {
		if r.App == app {
			x := cp(r)
			x.Content = AppContent{}
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].No > out[j].No })
	return out, nil
}

func (m *Memory) AppCases(ctx context.Context, app, processKey string) (int, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, c := range m.cases {
		if c.App == app && (processKey == "" || c.ProcessKey == processKey) && !c.Test {
			n++
		}
	}
	return n, nil
}

func (m *Memory) AdoptCases(ctx context.Context, app, processKey, prefix string, roles []string) (int, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ids := 0, map[string]bool{}
	for _, c := range m.cases {
		if c.App == "" && c.ProcessKey == processKey && !c.Test {
			c.App = app
			if c.Instance != nil {
				c.Instance.App = app
			}
			c.Revision++
			ids[c.ID] = true
			n++
		}
	}
	for _, w := range m.work {
		if ids[w.CaseID] {
			w.App = app
			if slices.Contains(roles, w.Role) {
				w.Role = prefix + w.Role
			}
		}
	}
	return n, nil
}

// ---- postgres

func (p *Postgres) PutApp(ctx context.Context, a *App) error {
	return p.putNamed(ctx, "app", a.Key, a, &a.ID)
}
func (p *Postgres) GetApp(ctx context.Context, key string) (*App, error) {
	return one[App](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='app' AND key=$2`, p.tenant(ctx), key)
}
func (p *Postgres) LockApp(ctx context.Context, key string) (*App, error) {
	if err := p.exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('app:'||$1||':'||$2, 0))`, p.tenant(ctx), key); err != nil {
		return nil, err
	}
	return p.GetApp(ctx, key)
}
func (p *Postgres) ListApps(ctx context.Context) ([]*App, error) {
	return many[App](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='app' ORDER BY key`, p.tenant(ctx))
}
func (p *Postgres) DeleteApp(ctx context.Context, key string) error {
	return errors.Join(
		p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='app' AND key=$2`, p.tenant(ctx), key),
		p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='apprel' AND data->>'app'=$2`, p.tenant(ctx), key))
}
func (p *Postgres) PutAppRelease(ctx context.Context, r *AppRelease) error {
	return p.putDoc(ctx, "apprel", relKey(r.App, r.No), r)
}
func (p *Postgres) GetAppRelease(ctx context.Context, app string, no int) (*AppRelease, error) {
	return one[AppRelease](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='apprel' AND key=$2`, p.tenant(ctx), relKey(app, no))
}
func (p *Postgres) ListAppReleases(ctx context.Context, app string) ([]*AppRelease, error) {
	return many[AppRelease](ctx, p.q(ctx), `SELECT data - 'content' FROM cm_doc WHERE tenant_id=$1 AND kind='apprel' AND data->>'app'=$2 ORDER BY key DESC`, p.tenant(ctx), app)
}
func (p *Postgres) AppCases(ctx context.Context, app, processKey string) (int, error) {
	var n int
	const where = ` WHERE tenant_id=$1 AND ($3='' OR process_key=$3) AND COALESCE(data->>'app','')=$2 AND COALESCE(data->>'test','')<>'true'`
	err := p.q(ctx).QueryRow(ctx, `SELECT (SELECT count(*) FROM cm_case`+where+`) + (SELECT count(*) FROM cm_case_archive`+where+`)`,
		p.tenant(ctx), app, processKey).Scan(&n)
	return n, err
}

func (p *Postgres) AdoptCases(ctx context.Context, app, processKey, prefix string, roles []string) (int, error) {
	if roles == nil {
		roles = []string{}
	}
	total := 0
	for _, t := range [][2]string{{"cm_case", "cm_work"}, {"cm_case_archive", "cm_work_archive"}} {
		var ids []string
		rows, err := p.q(ctx).Query(ctx, `UPDATE `+t[0]+` SET revision = revision+1, data = data
			|| jsonb_build_object('app',$2::text,'revision',revision+1)
			|| CASE WHEN jsonb_typeof(data->'instance')='object' THEN jsonb_build_object('instance',(data->'instance')||jsonb_build_object('app',$2::text)) ELSE '{}'::jsonb END
			WHERE tenant_id=$1 AND process_key=$3 AND COALESCE(data->>'app','')='' AND COALESCE(data->>'test','')<>'true' RETURNING id`,
			p.tenant(ctx), app, processKey)
		if err != nil {
			return 0, err
		}
		if ids, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return 0, err
		}
		total += len(ids)
		if err := p.exec(ctx, `UPDATE `+t[1]+` SET role = CASE WHEN role = ANY($4::text[]) THEN $5||role ELSE role END,
			data = data || jsonb_build_object('app',$2::text) || CASE WHEN role = ANY($4::text[]) THEN jsonb_build_object('role',$5||role) ELSE '{}'::jsonb END
			WHERE tenant_id=$1 AND case_id = ANY($3::text[])`, p.tenant(ctx), app, ids, roles, prefix); err != nil {
			return 0, err
		}
	}
	return total, nil
}
