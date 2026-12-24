package store

// Identity records: organisations, sign-in sessions, pending registrations
// and the sign-in log. Organisations, sessions and registrations are kept
// as documents; the sign-in log has its own table (migration 020).

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Organization is an external agency (or internal unit) people belong to.
// Other records refer to it by Code, never by its id, because a code keeps
// its meaning across effective periods.
type Organization struct {
	ID            string     `json:"id,omitempty"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Type          string     `json:"type,omitempty"` // one of Settings.Organizations.Types
	Active        bool       `json:"active"`
	EffectiveFrom *time.Time `json:"effectiveFrom,omitempty"`
	EffectiveTo   *time.Time `json:"effectiveTo,omitempty"`
	// Parent is the code of the organisation this one belongs to (its ministry);
	// Attrs are the facts the administrator keeps about it (region, province).
	Parent    string            `json:"parent,omitempty"`
	Attrs     map[string]string `json:"attrs,omitempty"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// InEffect reports whether the organisation is active on a date.
func (o *Organization) InEffect(now time.Time) bool {
	if !o.Active {
		return false
	}
	if o.EffectiveFrom != nil && now.Before(*o.EffectiveFrom) {
		return false
	}
	if o.EffectiveTo != nil && now.After(*o.EffectiveTo) {
		return false
	}
	return true
}

// OrgSettings configures organisations.
type OrgSettings struct {
	Types []string `json:"types,omitempty"` // organisation categories offered in the admin screen
	// Attributes are the facts kept about each organisation (region, province).
	Attributes []UserAttribute `json:"attributes,omitempty"`
}

// Security holds sign-in protection settings (built-in sign-in).
type Security struct {
	MFA       string   `json:"mfa,omitempty"`      // off | optional | required (default off)
	MFARoles  []string `json:"mfaRoles,omitempty"` // with required: only these roles (empty = everyone)
	EmailCode bool     `json:"emailCode,omitempty"`
	// TrustProviderMFA: people of an outside sign-in provider count as
	// having used a second factor even when the provider does not say so.
	TrustProviderMFA bool           `json:"trustProviderMfa,omitempty"`
	IdleMinutes      int            `json:"idleMinutes,omitempty"`    // 0 = 30
	LockAfter        int            `json:"lockAfter,omitempty"`      // wrong passwords or codes in a row, 0 = 5
	LockMinutes      int            `json:"lockMinutes,omitempty"`    // how long nobody gets in then, 0 = 15
	SessionHours     int            `json:"sessionHours,omitempty"`   // absolute lifetime, 0 = 12
	TrustedProxies   []string       `json:"trustedProxies,omitempty"` // CIDRs whose X-Forwarded-For is believed
	Password         PasswordPolicy `json:"password"`
	SignInDays       int            `json:"signInDays,omitempty"`  // how long the sign-in log is kept, 0 = 365, at least 90
	TrafficDays      int            `json:"trafficDays,omitempty"` // how long computer traffic data is kept: 0 = 90, 90 to 730
}

type PasswordPolicy struct {
	MinLength  int `json:"minLength,omitempty"`  // 0 = 8
	Classes    int `json:"classes,omitempty"`    // character classes required (lower, upper, digit, symbol), 0-4
	History    int `json:"history,omitempty"`    // last N passwords may not be reused
	ExpiryDays int `json:"expiryDays,omitempty"` // 0 = never
}

// UserType is a choice offered at self-registration and the roles it gives.
type UserType struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Roles []string `json:"roles,omitempty"`
}

// MFA is a person's second factor (kept with the credential).
type MFA struct {
	Secret    string     `json:"secret,omitempty"`    // base32 TOTP secret
	Confirmed bool       `json:"confirmed,omitempty"` // enrolment finished
	Recovery  []string   `json:"recovery,omitempty"`  // sha256 of unused recovery codes
	LastStep  int64      `json:"lastStep,omitempty"`  // last accepted TOTP step (no replay)
	Email     bool       `json:"email,omitempty"`     // e-mail codes chosen
	CodeHash  string     `json:"codeHash,omitempty"`  // pending e-mail code
	CodeUntil *time.Time `json:"codeUntil,omitempty"`
}

// Session is one signed-in browser.
type Session struct {
	ID         string    `json:"id"`
	User       string    `json:"user"`
	Created    time.Time `json:"created"`
	LastActive time.Time `json:"lastActive"`
	Expires    time.Time `json:"expires"`
	// Ext: the outside sign-in's session (an OpenID provider's sid), so that
	// provider's sign-out can end this session too.
	Ext string `json:"ext,omitempty"`
}

// Registration is a self-registered account waiting for e-mail
// verification and approval.
type Registration struct {
	ID           string     `json:"id,omitempty"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	Phone        string     `json:"phone,omitempty"`
	Position     string     `json:"position,omitempty"`
	UserType     string     `json:"userType,omitempty"`
	Organization string     `json:"organization,omitempty"` // code
	Status       string     `json:"status"`                 // unverified | pending | approved | rejected
	TokenHash    string     `json:"tokenHash,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	DecidedBy    string     `json:"decidedBy,omitempty"`
	DecidedAt    *time.Time `json:"decidedAt,omitempty"`
	Reason       string     `json:"reason,omitempty"` // why it was refused, told to the person
}

// SignInEvent is one sign-in attempt.
type SignInEvent struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Email  string    `json:"email"`
	User   string    `json:"user,omitempty"`
	Result string    `json:"result"` // success | failure | locked | mfa_failed | mfa_required | inactive
	IP     string    `json:"ip,omitempty"`
	Agent  string    `json:"agent,omitempty"`
}

type SignInFilter struct {
	From, To time.Time
	Email    string // substring
	User     string
	Result   string
	IP       string
	Limit    int
}

func (f SignInFilter) match(e *SignInEvent) bool {
	if !f.From.IsZero() && e.At.Before(f.From) || !f.To.IsZero() && e.At.After(f.To) {
		return false
	}
	if f.Email != "" && !strings.Contains(strings.ToLower(e.Email), strings.ToLower(f.Email)) {
		return false
	}
	if f.User != "" && e.User != f.User || f.Result != "" && e.Result != f.Result {
		return false
	}
	return f.IP == "" || strings.HasPrefix(e.IP, f.IP)
}

// IdentityStore keeps the records above.
type IdentityStore interface {
	PutOrg(ctx context.Context, o *Organization) error
	GetOrg(ctx context.Context, code string) (*Organization, error)
	ListOrgs(ctx context.Context) ([]*Organization, error)
	DeleteOrg(ctx context.Context, code string) error

	PutSession(ctx context.Context, s *Session) error
	GetSession(ctx context.Context, id string) (*Session, error)
	DeleteSession(ctx context.Context, id string) error
	// DeleteExtSessions ends every session of an outside sign-in session.
	DeleteExtSessions(ctx context.Context, ext string) (int, error)

	PutRegistration(ctx context.Context, r *Registration) error
	GetRegistration(ctx context.Context, email string) (*Registration, error)
	ListRegistrations(ctx context.Context) ([]*Registration, error)

	AddSignIn(ctx context.Context, e *SignInEvent) error
	ListSignIns(ctx context.Context, f SignInFilter) ([]*SignInEvent, error)
	PurgeSignIns(ctx context.Context, before time.Time) (int, error)
}

// ---- memory

type memIdentity struct {
	mu      sync.Mutex
	docs    map[string]map[string][]byte
	signins []*SignInEvent
}

var memIDs sync.Map // *Memory -> *memIdentity (keeps the Memory struct untouched)

func (m *Memory) id() *memIdentity {
	v, _ := memIDs.LoadOrStore(m, &memIdentity{docs: map[string]map[string][]byte{}})
	return v.(*memIdentity)
}

func memPut(m *Memory, kind, key string, v any) error {
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.docs[kind] == nil {
		x.docs[kind] = map[string][]byte{}
	}
	b, err := json.Marshal(v)
	x.docs[kind][key] = b
	m.touch(kind)
	return err
}

func memGet[T any](m *Memory, kind, key string) (*T, error) {
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	b, ok := x.docs[kind][key]
	if !ok {
		return nil, ErrNotFound
	}
	var v T
	return &v, json.Unmarshal(b, &v)
}

func memList[T any](m *Memory, kind string) []*T {
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	keys := make([]string, 0, len(x.docs[kind]))
	for k := range x.docs[kind] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []*T{}
	for _, k := range keys {
		var v T
		if json.Unmarshal(x.docs[kind][k], &v) == nil {
			out = append(out, &v)
		}
	}
	return out
}

func memDel(m *Memory, kind, key string) {
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	delete(x.docs[kind], key)
	m.forget(kind, key)
	m.touch(kind)
}

func orgKey(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

func (m *Memory) PutOrg(ctx context.Context, o *Organization) error {
	m = m.at(ctx)
	o.ID = m.ident(KindOrg, orgKey(o.Code))
	return memPut(m, "org", orgKey(o.Code), o)
}
func (m *Memory) GetOrg(ctx context.Context, code string) (*Organization, error) {
	m = m.at(ctx)
	return memGet[Organization](m, "org", orgKey(code))
}
func (m *Memory) ListOrgs(ctx context.Context) ([]*Organization, error) {
	m = m.at(ctx)
	return memList[Organization](m, "org"), nil
}
func (m *Memory) DeleteOrg(ctx context.Context, code string) error {
	m = m.at(ctx)
	memDel(m, "org", orgKey(code))
	return nil
}
func (m *Memory) PutSession(ctx context.Context, s *Session) error {
	m = m.at(ctx)
	return memPut(m, "session", s.ID, s)
}
func (m *Memory) GetSession(ctx context.Context, id string) (*Session, error) {
	m = m.at(ctx)
	return memGet[Session](m, "session", id)
}
func (m *Memory) DeleteExtSessions(ctx context.Context, ext string) (int, error) {
	m = m.at(ctx)
	n := 0
	for _, ss := range memList[Session](m, "session") {
		if ext != "" && ss.Ext == ext {
			memDel(m, "session", ss.ID)
			n++
		}
	}
	return n, nil
}
func (m *Memory) DeleteSession(ctx context.Context, id string) error {
	m = m.at(ctx)
	memDel(m, "session", id)
	return nil
}
func (m *Memory) PutRegistration(ctx context.Context, r *Registration) error {
	m = m.at(ctx)
	r.ID = m.ident(KindRegistration, credKey(r.Email))
	return memPut(m, "registration", credKey(r.Email), r)
}
func (m *Memory) GetRegistration(ctx context.Context, email string) (*Registration, error) {
	m = m.at(ctx)
	return memGet[Registration](m, "registration", credKey(email))
}
func (m *Memory) ListRegistrations(ctx context.Context) ([]*Registration, error) {
	m = m.at(ctx)
	return memList[Registration](m, "registration"), nil
}

func (m *Memory) AddSignIn(ctx context.Context, e *SignInEvent) error {
	m = m.at(ctx)
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	e.ID = int64(len(x.signins) + 1)
	c := *e
	x.signins = append(x.signins, &c)
	return nil
}

func (m *Memory) ListSignIns(ctx context.Context, f SignInFilter) ([]*SignInEvent, error) {
	m = m.at(ctx)
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	out := []*SignInEvent{}
	for i := len(x.signins) - 1; i >= 0; i-- {
		if f.match(x.signins[i]) {
			c := *x.signins[i]
			out = append(out, &c)
			if f.Limit > 0 && len(out) >= f.Limit {
				break
			}
		}
	}
	return out, nil
}

// PurgeSignIns removes entries older than before.
func (m *Memory) PurgeSignIns(ctx context.Context, before time.Time) (int, error) {
	m = m.at(ctx)
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	n := len(x.signins)
	x.signins = slices.DeleteFunc(x.signins, func(e *SignInEvent) bool { return e.At.Before(before) })
	return n - len(x.signins), nil
}

// ---- postgres

func (p *Postgres) PurgeSignIns(ctx context.Context, before time.Time) (int, error) {
	tag, err := p.q(ctx).Exec(ctx, `DELETE FROM cm_signin WHERE tenant_id=$1 AND at < $2`, p.tenant(ctx), before)
	return int(tag.RowsAffected()), err
}

func (p *Postgres) PutOrg(ctx context.Context, o *Organization) error {
	return p.putNamed(ctx, "org", orgKey(o.Code), o, &o.ID)
}
func (p *Postgres) GetOrg(ctx context.Context, code string) (*Organization, error) {
	return one[Organization](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='org' AND key=$2`, p.tenant(ctx), orgKey(code))
}
func (p *Postgres) ListOrgs(ctx context.Context) ([]*Organization, error) {
	return many[Organization](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='org' ORDER BY key`, p.tenant(ctx))
}
func (p *Postgres) DeleteOrg(ctx context.Context, code string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='org' AND key=$2`, p.tenant(ctx), orgKey(code))
}
func (p *Postgres) PutSession(ctx context.Context, s *Session) error {
	return p.putDoc(ctx, "session", s.ID, s)
}
func (p *Postgres) GetSession(ctx context.Context, id string) (*Session, error) {
	return one[Session](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='session' AND key=$2`, p.tenant(ctx), id)
}
func (p *Postgres) DeleteExtSessions(ctx context.Context, ext string) (int, error) {
	if ext == "" {
		return 0, nil
	}
	tag, err := p.q(ctx).Exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='session' AND data->>'ext'=$2`, p.tenant(ctx), ext)
	return int(tag.RowsAffected()), err
}
func (p *Postgres) DeleteSession(ctx context.Context, id string) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='session' AND key=$2`, p.tenant(ctx), id)
}
func (p *Postgres) PutRegistration(ctx context.Context, r *Registration) error {
	return p.putNamed(ctx, "registration", credKey(r.Email), r, &r.ID)
}
func (p *Postgres) GetRegistration(ctx context.Context, email string) (*Registration, error) {
	return one[Registration](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='registration' AND key=$2`, p.tenant(ctx), credKey(email))
}
func (p *Postgres) ListRegistrations(ctx context.Context) ([]*Registration, error) {
	return many[Registration](ctx, p.q(ctx), `SELECT `+withID+` FROM cm_doc WHERE tenant_id=$1 AND kind='registration' ORDER BY key`, p.tenant(ctx))
}

func (p *Postgres) AddSignIn(ctx context.Context, e *SignInEvent) error {
	return p.q(ctx).QueryRow(ctx, `INSERT INTO cm_signin(tenant_id,at,email,user_id,result,ip,agent) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		p.tenant(ctx), e.At, e.Email, e.User, e.Result, e.IP, e.Agent).Scan(&e.ID)
}

func (p *Postgres) ListSignIns(ctx context.Context, f SignInFilter) ([]*SignInEvent, error) {
	if f.Limit <= 0 || f.Limit > 5000 {
		f.Limit = 500
	}
	sql := `SELECT id,at,email,user_id,result,ip,agent FROM cm_signin WHERE tenant_id=$1`
	args := []any{p.tenant(ctx)}
	add := func(cond string, v any) {
		args = append(args, v)
		sql += " AND " + strings.ReplaceAll(cond, "?", "$"+itoa(len(args)))
	}
	if !f.From.IsZero() {
		add("at >= ?", f.From)
	}
	if !f.To.IsZero() {
		add("at <= ?", f.To)
	}
	if f.Email != "" {
		add("email ILIKE ?", "%"+strings.NewReplacer("%", `\%`, "_", `\_`).Replace(f.Email)+"%")
	}
	if f.User != "" {
		add("user_id = ?", f.User)
	}
	if f.Result != "" {
		add("result = ?", f.Result)
	}
	if f.IP != "" {
		add("ip LIKE ?", strings.NewReplacer("%", `\%`, "_", `\_`).Replace(f.IP)+"%")
	}
	args = append(args, f.Limit)
	sql += " ORDER BY at DESC, id DESC LIMIT $" + itoa(len(args))
	rows, err := p.q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*SignInEvent{}
	for rows.Next() {
		var e SignInEvent
		if err := rows.Scan(&e.ID, &e.At, &e.Email, &e.User, &e.Result, &e.IP, &e.Agent); err != nil {
			return nil, err
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
