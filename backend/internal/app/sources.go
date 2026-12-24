package app

// Systems outside: databases and APIs of others that apps read and write
// through linked tables. An administrator says where each one stands, which
// apps may use which of its tables, and which columns are closed or personal.
// Everything about them is read anew at each call, never from a memory.

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect/pg"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect/rest"
)

// Source is a system outside. It belongs to the organisation.
type Source struct {
	ID     string        `json:"id"`
	Rev    int           `json:"rev"`
	Name   store.Text    `json:"name"`
	About  string        `json:"about,omitempty"`
	Place  connect.Place `json:"place"`
	Secret string        `json:"secret,omitempty"` // name of a secret set on the server; "" = the one typed on the screen
	Open   []Grant       `json:"open,omitempty"`   // none = no app may use it
	Marks  []Mark        `json:"marks,omitempty"`
	Party  string        `json:"party,omitempty"` // who gives or receives personal data; needed with a personal mark
	Limits Limits        `json:"limits"`
	Off    bool          `json:"off,omitempty"`
	Moved  string        `json:"moved"` // who changed Place or Secret last
	By     string        `json:"by"`
	At     time.Time     `json:"at"`
}

// Grant opens tables or paths to one app.
type Grant struct {
	App     string   `json:"app"`
	Objects []string `json:"objects"` // "public.loans", "public.*", "/loans", "/loans/*"
	Write   bool     `json:"write,omitempty"`
}

// Mark says that a column is closed or personal, whatever an app says.
type Mark struct {
	Object string   `json:"object"` // the same patterns as in a Grant
	At     []string `json:"at"`     // PostgreSQL: the column. REST: its last names are enough
	As     string   `json:"as"`     // closed | personal
}

// Limits of one system; 0 = the usual value.
type Limits struct {
	ReadSeconds  int `json:"readSeconds"`
	WriteSeconds int `json:"writeSeconds"`
	Rows         int `json:"rows"`
	KB           int `json:"kb"`
	Together     int `json:"together"`
	PauseAfter   int `json:"pauseAfter"`
	PauseSeconds int `json:"pauseSeconds"`
}

// limits are the usual and the largest value of each.
var limits = []struct {
	name        string
	usual, most int
	at          func(l *Limits) *int
}{
	{"readSeconds", 5, 10, func(l *Limits) *int { return &l.ReadSeconds }},
	{"writeSeconds", 8, 8, func(l *Limits) *int { return &l.WriteSeconds }}, // the server waits 15 s at its end
	{"rows", 50, 200, func(l *Limits) *int { return &l.Rows }},
	{"kb", 1024, 1024, func(l *Limits) *int { return &l.KB }},
	{"together", 8, 20, func(l *Limits) *int { return &l.Together }},
	{"pauseAfter", 5, 50, func(l *Limits) *int { return &l.PauseAfter }},
	{"pauseSeconds", 15, 120, func(l *Limits) *int { return &l.PauseSeconds }},
}

// filled puts the usual values where nothing is said.
func (l Limits) filled() Limits {
	for _, x := range limits {
		if v := x.at(&l); *v <= 0 {
			*v = x.usual
		} else {
			*v = min(*v, x.most)
		}
	}
	return l
}

func (l Limits) check() error {
	for _, x := range limits {
		if v := *x.at(&l); v < 0 {
			return invalid("%s must be at least %d", x.name, 0)
		} else if v > x.most {
			return invalid("%s can be at most %d", x.name, x.most)
		}
	}
	return nil
}

// Match says which system answers a need of an app here.
type Match struct {
	App    string    `json:"app"`
	Need   string    `json:"need"`
	Source string    `json:"source"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

// SourceHealth is how a system did lately.
type SourceHealth struct {
	State     string     `json:"state"` // works | paused | failing | untried | off
	Code      string     `json:"code"`
	Reference string     `json:"reference"`
	Until     *time.Time `json:"until,omitempty"`
	At        *time.Time `json:"at,omitempty"`
	OK        *time.Time `json:"ok,omitempty"` // when it answered last
}

// SourceUse is an app that works with a system.
type SourceUse struct {
	App      string     `json:"app"`
	ID       string     `json:"id,omitempty"` // of the app, for its address
	Name     store.Text `json:"name"`
	Tables   []string   `json:"tables"`
	Approved int        `json:"approved"` // operations with an approval in force
}

// SourceView is a system as its administrator sees it, never with its secret.
type SourceView struct {
	Source
	Key     KeyView      `json:"key"`
	Allowed bool         `json:"allowed"` // the server may call it
	Health  SourceHealth `json:"health"`
	Used    []SourceUse  `json:"used"`
	Writes  int          `json:"writes"` // without a certain end
}

// DataOutcome is what every answer about a system outside carries. All of them
// go out with 200: a page must be able to tell them from errors of ours.
type DataOutcome struct {
	Outcome   string            `json:"outcome"`
	At        *time.Time        `json:"at,omitempty"`
	Code      string            `json:"code,omitempty"`
	Args      map[string]string `json:"args,omitempty"`
	Reference string            `json:"reference,omitempty"`
	Until     *time.Time        `json:"until,omitempty"`
}

// halt ends a call with an outcome instead of what was asked for.
type halt struct {
	DataOutcome
	fault *connect.Fault
}

func (h *halt) Error() string { return "outcome " + h.Outcome }

func halted(outcome, code string) *halt {
	return &halt{DataOutcome: DataOutcome{Outcome: outcome, Code: code}}
}

// ours is an error of our own from within a call: it says nothing about the system.
type ours struct{ error }

func (o ours) Unwrap() error { return o.error }

// outcomes of the kinds of a fault.
var faultOutcomes = map[connect.Kind]string{connect.Closed: "broken", connect.Down: "unreachable", connect.Slow: "slow", connect.Busy: "busy",
	connect.Broken: "broken", connect.Refused: "refused", connect.Changed: "changed", connect.Gone: "gone", connect.Unknown: "unknown"}

var errOutsideInTx = errors.New("a system outside was called inside a transaction")

// ---- what this process remembers

const placeWait = time.Second // for a free place

// sourceRun counts calls and failures. It holds no right and no setting.
type sourceRun struct {
	mu       sync.Mutex
	drivers  map[string]connect.Driver
	guards   map[string]*connect.Guard // by the list of the operator
	all      chan struct{}             // places of all systems together
	state    map[string]*sourceState   // by tenant and id
	releases map[string]*store.AppContent
}

type sourceState struct {
	places chan struct{}
	fails  int // in a row
	pauses int // in a row
	until  time.Time
	trying bool // the one call after a pause is under way
	health SourceHealth
	wrote  time.Time // the health, into the store
}

func (r *sourceRun) driver(kind string) connect.Driver {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.drivers == nil {
		r.drivers = map[string]connect.Driver{"postgres": pg.New(), "rest": rest.New()}
	}
	return r.drivers[kind]
}

// of is the state of one system; r.mu is held.
func (r *sourceRun) of(key string) *sourceState {
	if r.state == nil {
		r.state = map[string]*sourceState{}
	}
	if r.state[key] == nil {
		r.state[key] = &sourceState{}
	}
	return r.state[key]
}

// take waits a moment for a place; nil = there is none.
func (r *sourceRun) take(ctx context.Context, key string, together int) func() {
	r.mu.Lock()
	st := r.of(key)
	if cap(st.places) != together {
		st.places = make(chan struct{}, together) // whoever has a place gives it back to the old one
	}
	if r.all == nil {
		n, _ := strconv.Atoi(os.Getenv("CM_SOURCE_TOGETHER"))
		if n <= 0 {
			n = 32
		}
		r.all = make(chan struct{}, n)
	}
	mine, all := st.places, r.all
	r.mu.Unlock()
	t := time.NewTimer(placeWait)
	defer t.Stop()
	select {
	case mine <- struct{}{}:
	case <-t.C:
		return nil
	case <-ctx.Done():
		return nil
	}
	select {
	case all <- struct{}{}:
		return func() { <-all; <-mine }
	case <-t.C:
	case <-ctx.Done():
	}
	<-mine
	return nil
}

// paused says until when nobody calls a system. After that one call may try:
// with d above 0 it is this one, and it has d to say how it went.
func (r *sourceRun) paused(key string, now time.Time, d time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.of(key)
	if now.Before(st.until) {
		h, u := halted("paused", ""), st.until.UTC()
		h.Until = &u
		return h
	}
	if d > 0 && !st.until.IsZero() {
		st.until, st.trying = now.Add(d), true
	}
	return nil
}

// noted counts how a call went. Only a system that is down or slow is paused.
func (r *sourceRun) noted(key string, l Limits, failed bool, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.of(key)
	if !failed {
		st.fails, st.pauses, st.until, st.trying = 0, 0, time.Time{}, false
		return
	}
	if now.Before(st.until) && !st.trying {
		return // it was under way when the pause began
	}
	if st.fails++; st.trying || st.fails >= l.PauseAfter {
		st.until = now.Add(time.Duration(l.PauseSeconds<<min(st.pauses, 3)) * time.Second)
		st.pauses++
		st.fails, st.trying = 0, false
	}
}

func (r *sourceRun) forget(key string) {
	r.mu.Lock()
	delete(r.state, key)
	r.mu.Unlock()
}

// CloseSources closes the connections to systems outside when the server ends.
func (s *Service) CloseSources() {
	s.sources.mu.Lock()
	defer s.sources.mu.Unlock()
	for _, d := range s.sources.drivers {
		d.Close()
	}
}

func (s *Service) sourceKeyOf(ctx context.Context, id string) string {
	return s.tenantOf(ctx) + "|" + id + "|"
}

// sourceGuard decides which addresses this organisation may reach. A list that
// cannot be read lets nothing out.
func (s *Service) sourceGuard(ctx context.Context) *connect.Guard {
	allow := os.Getenv("CM_SOURCE_ALLOW")
	if org := s.tenantOf(ctx); org != "" {
		if v, ok := os.LookupEnv("CM_SOURCE_ALLOW__" + secretName(org)); ok {
			allow = v
		}
	}
	r := &s.sources
	r.mu.Lock()
	defer r.mu.Unlock()
	if g, ok := r.guards[allow]; ok {
		return g
	}
	g, err := connect.NewGuard(allow, ownDatabases())
	if err != nil {
		slog.ErrorContext(ctx, "CM_SOURCE_ALLOW cannot be read: no system outside can be reached", "err", err)
		g = nil
	}
	if r.guards == nil {
		r.guards = map[string]*connect.Guard{}
	}
	r.guards[allow] = g
	return g
}

// ownDatabases are every host and port this platform keeps its data on.
func ownDatabases() []connect.Never {
	var out []connect.Never
	for _, name := range []string{"DATABASE_URL", "DATABASE_READ_URL"} {
		u := os.Getenv(name)
		if u == "" {
			continue
		}
		c, err := pgx.ParseConfig(u)
		if err != nil {
			continue // the server did not start with it
		}
		out = append(out, connect.Never{Host: c.Host, Port: int(c.Port), Database: c.Database})
		for _, f := range c.Fallbacks {
			out = append(out, connect.Never{Host: f.Host, Port: int(f.Port), Database: c.Database})
		}
	}
	return out
}

// address is where a system stands, and whether what goes there is encrypted.
func address(p connect.Place) (host string, port int, plain bool) {
	if p.Kind != "rest" {
		return p.Host, p.Port, p.TLS == "off"
	}
	u, err := url.Parse(p.Base)
	if err != nil {
		return "", 0, false
	}
	port, plain = 443, u.Scheme == "http"
	if plain {
		port = 80
	}
	if n, err := strconv.Atoi(u.Port()); err == nil {
		port = n
	}
	return u.Hostname(), port, plain
}

func (s *Service) mayReach(ctx context.Context, p connect.Place) bool {
	host, port, plain := address(p)
	g := s.sourceGuard(ctx)
	return g != nil && host != "" && g.May(host, port, plain) == nil
}

// ---- calling

// sourceLink is a system ready to be called, as it is stored at this moment.
func (s *Service) sourceLink(ctx context.Context, src *Source) (connect.Driver, *connect.Link, error) {
	d := s.sources.driver(src.Place.Kind)
	if d == nil {
		return nil, nil, &connect.Fault{Kind: connect.Broken, Detail: "unknown kind"}
	}
	secret, since, err := s.sourceSecret(ctx, src)
	if f := (*connect.Fault)(nil); err != nil && !errors.As(err, &f) {
		err = ours{err}
	}
	if err != nil {
		return nil, nil, err
	}
	l := src.Limits.filled()
	return d, &connect.Link{Pool: s.sourceKeyOf(ctx, src.ID) + strconv.Itoa(src.Rev) + "|" + since, Place: src.Place, Secret: secret,
		Guard: s.sourceGuard(ctx), KB: l.KB, Together: l.Together}, nil
}

type outsideCall func(ctx context.Context, d connect.Driver, l *connect.Link) error

// outside makes one call: when the system is not paused, in a place of its
// own, within d. What comes back is nil, a *halt or an error of ours. A write
// goes on when the browser goes away.
func (s *Service) outside(ctx context.Context, src *Source, what string, d time.Duration, write bool, fn outsideCall) error {
	if store.InTx(ctx) {
		return errOutsideInTx
	}
	key := s.sourceKeyOf(ctx, src.ID)
	if err := s.sources.paused(key, s.Now(), 0); err != nil {
		return err
	}
	free := s.sources.take(ctx, key, src.Limits.filled().Together)
	if free == nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return halted("busy", "")
	}
	defer free()
	if err := s.sources.paused(key, s.Now(), d+connect.AskAfter); err != nil {
		return err
	}
	if write {
		ctx = context.WithoutCancel(ctx)
	}
	return s.callSource(ctx, src, what, d, fn)
}

// callSource is outside for whoever holds a place already.
func (s *Service) callSource(ctx context.Context, src *Source, what string, d time.Duration, fn outsideCall) error {
	drv, l, err := s.sourceLink(ctx, src)
	if err == nil {
		c, cancel := context.WithTimeout(ctx, d)
		err = fn(c, drv, l)
		cancel()
	}
	if err == nil {
		s.noteHealth(ctx, src, "works", "", "", false)
		return nil
	}
	var h *halt
	if errors.As(err, &h) || errors.Is(err, connect.ErrCannot) {
		return err
	}
	var o ours
	if errors.As(err, &o) {
		return o.error
	}
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return ctx.Err() // the page was left
	}
	var f *connect.Fault
	if !errors.As(err, &f) { // a mistake in the program; its words may hold values
		f = &connect.Fault{Kind: connect.Broken, Detail: fmt.Sprintf("%T", err)}
	}
	h = &halt{fault: f, DataOutcome: DataOutcome{Outcome: firstNonEmpty(faultOutcomes[f.Kind], "broken"), Code: f.Code, Args: f.Args}}
	if f.Kind != connect.Changed && f.Kind != connect.Gone {
		h.Reference = newReference()
		slog.WarnContext(ctx, "system outside", "source", src.ID, "what", what, "ref", h.Reference, "kind", string(f.Kind), "code", f.Code, "detail", f.Detail)
	}
	switch f.Kind {
	case connect.Down, connect.Slow:
		s.noteHealth(ctx, src, "failing", firstNonEmpty(f.Code, h.Outcome), h.Reference, true)
	case connect.Closed, connect.Broken:
		s.noteHealth(ctx, src, "failing", firstNonEmpty(f.Code, h.Outcome), h.Reference, false)
	case connect.Unknown: // says nothing about the system
	default:
		s.noteHealth(ctx, src, "works", "", "", false)
	}
	return h
}

// newReference is what a person tells the administrator, who finds it in the log.
func newReference() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

// noteHealth remembers how a system did, and writes it down at most once a minute.
func (s *Service) noteHealth(ctx context.Context, src *Source, state, code, ref string, failed bool) {
	now, key := s.Now().UTC(), s.sourceKeyOf(ctx, src.ID)
	s.sources.noted(key, src.Limits.filled(), failed, now)
	r := &s.sources
	r.mu.Lock()
	st := r.of(key)
	ok := st.health.OK
	if state == "works" {
		ok = &now
	}
	st.health = SourceHealth{State: state, Code: code, Reference: ref, At: &now, OK: ok}
	h, due := st.health, st.wrote.IsZero() || now.Sub(st.wrote) >= time.Minute
	if due {
		st.wrote = now
	}
	r.mu.Unlock()
	if !due {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if h.OK == nil {
		var was SourceHealth
		if s.S.GetDoc(ctx, "sourcehealth", src.ID, &was) == nil {
			h.OK = was.OK
		}
	}
	if err := s.S.PutDoc(ctx, "sourcehealth", src.ID, h); err != nil {
		slog.ErrorContext(ctx, "the state of a system outside could not be stored", "source", src.ID, "err", err)
	}
}

// sourceHealth is what this process and the others know.
func (s *Service) sourceHealth(ctx context.Context, src *Source) (SourceHealth, error) {
	h := SourceHealth{State: "untried"}
	if err := s.S.GetDoc(ctx, "sourcehealth", src.ID, &h); err != nil && !isNotFound(err) {
		return h, err
	}
	r := &s.sources
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.of(s.sourceKeyOf(ctx, src.ID))
	if st.health.At != nil && (h.At == nil || st.health.At.After(*h.At)) {
		ok := h.OK
		if h = st.health; h.OK == nil {
			h.OK = ok
		}
	}
	if s.Now().Before(st.until) {
		u := st.until.UTC()
		h.State, h.Until = "paused", &u
	}
	if src.Off {
		h.State, h.Until = "off", nil
	}
	return h, nil
}

// ---- which tables and paths

// pathParts are the names of a path without the star at its end.
func pathParts(p string) []string {
	return strings.FieldsFunc(strings.TrimSuffix(p, "*"), func(r rune) bool { return r == '/' })
}

// covers says whether a pattern of a grant holds a table or a path. A name with
// a dot of its own is never held by a star: it might be of another schema.
func covers(kind, pattern, object string) bool {
	if kind == "rest" {
		p, o := pathParts(pattern), pathParts(object)
		return len(o) >= len(p) && slices.Equal(p, o[:len(p)])
	}
	if schema, ok := strings.CutSuffix(pattern, ".*"); ok {
		rest, ok := strings.CutPrefix(object, schema+".")
		return ok && rest != "" && !strings.Contains(rest, ".")
	}
	return pattern == object
}

// markedObject does the same for a mark, where holding too much does no harm:
// large and small letters are alike, the place of a value may be any name, and
// "/people.json" or "/people;v=1" is another way to say "/people".
func markedObject(kind, pattern, object string) bool {
	if kind != "rest" {
		if schema, ok := strings.CutSuffix(pattern, "*"); ok {
			return strings.HasPrefix(object, schema)
		}
		return pattern == object
	}
	bare := func(piece string) string {
		if i := strings.IndexAny(piece, ".;"); i > 0 {
			return piece[:i]
		}
		return piece
	}
	p, o := pathParts(pattern), pathParts(object)
	for i := range p {
		if i >= len(o) || !strings.EqualFold(bare(p[i]), bare(o[i])) && !strings.Contains(o[i], "{") {
			return false
		}
	}
	return true
}

// grants says whether an app may read, or write, a table or path.
func (src *Source) grants(app, object string, write bool) bool {
	return slices.ContainsFunc(src.Open, func(g Grant) bool {
		return g.App == app && (g.Write || !write) &&
			slices.ContainsFunc(g.Objects, func(p string) bool { return covers(src.Place.Kind, p, object) })
	})
}

// ---- checking what an administrator typed

var headerRe = regexp.MustCompile(`^[A-Za-z0-9!#$%&'*+.^_|~-]{1,100}$`)

// freeHeader says that a header may be named by people: those that lead a
// request somewhere else, cut it in two or say when it counts are not.
func freeHeader(h string) bool {
	l := strings.ToLower(h)
	return headerRe.MatchString(h) && !contains([]string{"host", "authorization", "cookie", "connection", "upgrade", "te", "trailer", "expect", "accept", "user-agent"}, l) &&
		!strings.HasPrefix(l, "if-") && !strings.HasPrefix(l, "content-") && !strings.HasPrefix(l, "transfer-") && !strings.HasPrefix(l, "proxy-")
}

func hasSigns(x, signs string) bool {
	return strings.ContainsAny(x, signs) || strings.ContainsFunc(x, unicode.IsControl)
}

func isCertificate(text string) bool {
	rest, n := []byte(strings.TrimSpace(text)), 0
	for len(rest) > 0 {
		var b *pem.Block
		if b, rest = pem.Decode(rest); b == nil || b.Type != "CERTIFICATE" {
			return false
		}
		if _, err := x509.ParseCertificate(b.Bytes); err != nil {
			return false
		}
		rest = []byte(strings.TrimSpace(string(rest)))
		n++
	}
	return n > 0
}

func (s *Service) cleanPlace(ctx context.Context, p *connect.Place) error {
	for _, x := range []*string{&p.Host, &p.Database, &p.User, &p.Base, &p.Header, &p.CA} {
		*x = strings.TrimSpace(*x)
	}
	if p.CA != "" && !isCertificate(p.CA) {
		return invalid("this is not a certificate")
	}
	if s.sources.driver(p.Kind) == nil {
		return invalid("unknown kind of system %q", p.Kind)
	}
	if p.Kind == "rest" {
		p.Host, p.Port, p.Database, p.TLS = "", 0, "", ""
		if p.Auth != "basic" {
			p.User = ""
		}
		if p.Auth != "header" {
			p.Header = ""
		}
		if !contains([]string{"", "bearer", "basic", "header"}, p.Auth) {
			return invalid("unknown way to sign in %q", p.Auth)
		}
		if p.Auth == "header" && !freeHeader(p.Header) || hasSigns(p.User, ":|") {
			return invalid("this account or header cannot be used")
		}
		p.Base = strings.TrimRight(p.Base, "/")
		u, err := url.Parse(p.Base)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || hasSigns(p.Base, "?#@|\\ ") || strings.Contains(p.Base, "..") {
			return invalid("the address must start with https:// and hold no user, ? or #")
		}
	} else {
		p.Base, p.Auth, p.Header = "", "", ""
		if p.Host == "" || hasSigns(p.Host, "/@,;|\\ ") || strings.Contains(p.Host, ":") && net.ParseIP(p.Host) == nil {
			return invalid("give one server name without spaces or signs")
		}
		if p.Database == "" || p.User == "" || hasSigns(p.Database, "/@| ") || hasSigns(p.User, "/@| ") {
			return invalid("the database and the account are needed, without spaces or signs")
		}
		if p.TLS != "" && p.TLS != "off" {
			return invalid("unknown encryption %q", p.TLS)
		}
		if p.Port == 0 {
			p.Port = 5432
		}
		if p.Port < 1 {
			return invalid("%s must be at least %d", "port", 1)
		}
		if p.Port > 65535 {
			return invalid("%s can be at most %d", "port", 65535)
		}
	}
	if host, port, plain := address(*p); plain {
		if g := s.sourceGuard(ctx); g == nil || g.May(host, port, true) != nil {
			return invalid("an unencrypted connection to %s is not allowed on this server", host)
		}
	}
	return nil
}

// cleanPattern refuses what no table or path looks like.
func cleanPattern(kind string, p *string) error {
	*p = strings.TrimSpace(*p)
	ok := strings.HasPrefix(*p, "/") && !hasSigns(strings.TrimSuffix(*p, "/*"), "*?#%{}\\ ") && !strings.Contains(*p, "..")
	if kind != "rest" {
		schema, name, dot := strings.Cut(*p, ".")
		ok = dot && schema != "" && name != "" && !hasSigns(strings.TrimSuffix(*p, ".*"), "*")
	}
	if !ok {
		return invalid("unknown table or path %q", *p)
	}
	return nil
}

func (s *Service) cleanSource(ctx context.Context, x *Source) error {
	if strings.TrimSpace(x.Name.String()) == "" {
		return invalid("a system needs a name")
	}
	if err := s.cleanPlace(ctx, &x.Place); err != nil {
		return err
	}
	if x.Secret = strings.TrimSpace(x.Secret); x.Secret != "" && s.secretEnv(ctx, x.Secret) == "" {
		return invalid("unknown name of a secret %q", x.Secret)
	}
	if len(x.Open) > 200 {
		return invalid("%s can be at most %d", "open", 200)
	}
	if len(x.Marks) > 500 {
		return invalid("%s can be at most %d", "marks", 500)
	}
	for i := range x.Open {
		g := &x.Open[i]
		g.App = s.KeyOr(ctx, store.KindApp, strings.TrimSpace(g.App))
		// else the right would wait for whoever takes that address one day
		if _, err := s.S.GetApp(ctx, g.App); isNotFound(err) {
			return invalid("there is no app %q to open this system to", g.App)
		} else if err != nil {
			return err
		}
		for j := range g.Objects {
			if err := cleanPattern(x.Place.Kind, &g.Objects[j]); err != nil {
				return err
			}
		}
	}
	x.Party = strings.TrimSpace(x.Party)
	for i := range x.Marks {
		m := &x.Marks[i]
		if err := cleanPattern(x.Place.Kind, &m.Object); err != nil {
			return err
		}
		if len(m.At) == 0 || contains(m.At, "") || !contains([]string{"closed", "personal"}, m.As) {
			return invalid("unknown mark for %q", strings.Join(m.At, "."))
		}
		if m.As == "personal" && x.Party == "" {
			return invalid("say who gives or receives the personal data")
		}
	}
	return x.Limits.check()
}

// changedFields names what differs, never the values.
func changedFields(was, now *Source) []string {
	var a, b map[string]any
	for x, m := range map[*Source]*map[string]any{was: &a, now: &b} {
		raw, _ := json.Marshal(x)
		_ = json.Unmarshal(raw, m)
	}
	out := map[string]bool{}
	diff := func(prefix string, a, b map[string]any) {
		for _, m := range []map[string]any{a, b} {
			for k := range m {
				if !reflect.DeepEqual(a[k], b[k]) {
					out[prefix+k] = true
				}
			}
		}
	}
	pa, _ := a["place"].(map[string]any)
	pb, _ := b["place"].(map[string]any)
	diff("place.", pa, pb)
	for _, k := range []string{"id", "rev", "place", "moved", "by", "at"} {
		delete(a, k)
		delete(b, k)
	}
	diff("", a, b)
	return keysOf(out)
}

// ---- what an administrator does

func (s *Service) oneSource(ctx context.Context, id string) (*Source, error) {
	var x Source
	if err := s.S.GetDoc(ctx, "source", id, &x); err != nil {
		return nil, err
	}
	return &x, nil
}

// SourceViews are the systems of the organisation, for its administrators.
func (s *Service) SourceViews(ctx context.Context, by Actor) ([]*SourceView, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	l, err := docs[Source](ctx, s, "source", "")
	if err != nil {
		return nil, err
	}
	out := make([]*SourceView, 0, len(l))
	for _, x := range l {
		v, err := s.sourceView(ctx, x)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b *SourceView) int { return strings.Compare(a.Name.String(), b.Name.String()) })
	return out, nil
}

func (s *Service) sourceView(ctx context.Context, x *Source) (*SourceView, error) {
	v := &SourceView{Source: *x, Allowed: s.mayReach(ctx, x.Place)}
	var err error
	if v.Key, err = s.keyView(ctx, x); err != nil {
		return nil, err
	}
	if v.Health, err = s.sourceHealth(ctx, x); err != nil {
		return nil, err
	}
	if v.Used, err = s.sourceUses(ctx, x); err != nil {
		return nil, err
	}
	cs, err := s.openCalls(ctx, x.ID, "", s.Now().Add(-callAge))
	v.Writes = len(cs)
	return v, err
}

// useContents are what an app is made of now and may be soon: its draft, the
// release that waits and the one in use.
func (s *Service) useContents(ctx context.Context, a *store.App) (map[string]*store.AppContent, error) {
	out := map[string]*store.AppContent{"draft": &a.Draft}
	rs, err := s.S.ListAppReleases(ctx, a.Key)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if r.Status != "requested" && r.No != a.Live {
			continue
		}
		full, err := s.S.GetAppRelease(ctx, a.Key, r.No) // the list may leave the content out
		if err != nil {
			return nil, err
		}
		if r.No == a.Live {
			out["live"] = &full.Content
		} else {
			out["requested"] = &full.Content
		}
	}
	return out, nil
}

// sourceUses are the apps a system is chosen for and that ask for it.
func (s *Service) sourceUses(ctx context.Context, x *Source) ([]SourceUse, error) {
	ms, err := docs[Match](ctx, s, "sourceof", "")
	if err != nil {
		return nil, err
	}
	out := []SourceUse{}
	for _, m := range ms {
		if m.Source != x.ID {
			continue
		}
		a, err := s.S.GetApp(ctx, m.App)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		cs, err := s.useContents(ctx, a)
		if err != nil {
			return nil, err
		}
		u := SourceUse{App: m.App, ID: a.ID, Name: a.Draft.Name, Tables: []string{}}
		wanted := false
		if n := len(out); n > 0 && out[n-1].App == m.App { // the matches come by app
			u, out, wanted = out[n-1], out[:n-1], true
		}
		for _, c := range cs {
			wanted = wanted || needOf(c, m.Need) != nil
			for j := range c.Linked {
				if t := &c.Linked[j]; t.Need == m.Need && !contains(u.Tables, t.Key) {
					u.Tables = append(u.Tables, t.Key)
				}
			}
		}
		if live := cs["live"]; live != nil {
			n, err := s.approvedOps(ctx, m.App, live, x, m.Need)
			if err != nil {
				return nil, err
			}
			u.Approved += n
		}
		if slices.Sort(u.Tables); wanted {
			out = append(out, u)
		}
	}
	return out, nil
}

// SaveSource writes a system down; id "" = a new one.
func (s *Service) SaveSource(ctx context.Context, by Actor, sourceID string, rev int, in Source) (*SourceView, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if err := s.cleanSource(ctx, &in); err != nil {
		return nil, err
	}
	in.ID = firstNonEmpty(sourceID, id.New())
	var apps []string
	for _, g := range in.Open {
		apps = append(apps, g.App)
	}
	slices.Sort(apps)
	err := s.tx(ctx, func(ctx context.Context) error {
		// apps before systems, as when one is deleted; one that went meanwhile gets nothing
		for _, k := range slices.Compact(slices.Clone(apps)) {
			if _, err := s.S.LockApp(ctx, k); isNotFound(err) {
				return invalid("there is no app %q to open this system to", k)
			} else if err != nil {
				return err
			}
		}
		if err := s.S.Lock(ctx, "source "+in.ID); err != nil {
			return err
		}
		was := &Source{ID: in.ID}
		if sourceID != "" {
			var err error
			if was, err = s.oneSource(ctx, sourceID); err != nil {
				return err
			}
			if was.Rev != rev {
				return conflict("%s changed this system in the meantime: load it again", s.nameOf(ctx, was.By))
			}
		}
		in.Rev, in.By, in.At, in.Moved = was.Rev+1, by.ID, s.Now().UTC(), was.Moved
		if in.Place != was.Place || in.Secret != was.Secret {
			in.Moved = by.ID
		}
		if in.Place != was.Place && sourceID != "" { // what was read there says nothing of the new place
			if err := s.dropShapes(ctx, in.ID); err != nil {
				return err
			}
			if err := s.S.DeleteDoc(ctx, "sourcehealth", in.ID); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, by, "source.save", "source", in.ID, map[string]any{"name": in.Name.String(), "changed": changedFields(was, &in)}); err != nil {
			return err
		}
		return s.S.PutDoc(ctx, "source", in.ID, in)
	})
	if err != nil {
		return nil, err
	}
	s.letGo(ctx, &in)
	return s.sourceView(ctx, &in)
}

// letGo closes the connections of a system that is not as it was.
func (s *Service) letGo(ctx context.Context, x *Source) {
	key := s.sourceKeyOf(ctx, x.ID)
	s.sources.forget(key)
	for _, kind := range []string{"postgres", "rest"} { // it may have been of the other kind
		s.sources.driver(kind).Forget(key)
	}
}

func (s *Service) dropShapes(ctx context.Context, sourceID string) error {
	l, err := docs[sourceShape](ctx, s, "sourceshape", sourceID+"/")
	if err != nil {
		return err
	}
	for _, x := range l {
		if err := s.S.DeleteDoc(ctx, "sourceshape", sourceID+"/"+x.Object); err != nil {
			return err
		}
	}
	return nil
}

// DeleteSource takes a system away that no app asks for.
func (s *Service) DeleteSource(ctx context.Context, by Actor, sourceID string) error {
	if !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	var x *Source
	err := s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "source "+sourceID); err != nil {
			return err
		}
		var err error
		if x, err = s.oneSource(ctx, sourceID); err != nil {
			return err
		}
		us, err := s.sourceUses(ctx, x)
		if err != nil {
			return err
		}
		if len(us) > 0 {
			var names []string
			for _, u := range us {
				names = append(names, u.Name.String())
			}
			return conflict("apps use this system: %s", strings.Join(names, ", "))
		}
		if err := s.audit(ctx, by, "source.delete", "source", x.ID, map[string]any{"name": x.Name.String()}); err != nil {
			return err
		}
		ms, err := docs[Match](ctx, s, "sourceof", "")
		if err != nil {
			return err
		}
		for _, m := range ms { // of needs no app has any more
			if m.Source == x.ID {
				if err := s.S.DeleteDoc(ctx, "sourceof", m.App+"/"+m.Need); err != nil {
					return err
				}
			}
		}
		if err := s.dropShapes(ctx, x.ID); err != nil {
			return err
		}
		for _, kind := range []string{"sourcekey", "sourcehealth", "source"} {
			if err := s.S.DeleteDoc(ctx, kind, x.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.letGo(ctx, x)
	}
	return err
}

func seconds(n int) time.Duration { return time.Duration(n) * time.Second }

// adminSource is a system for the screens of its administrator.
func (s *Service) adminSource(ctx context.Context, by Actor, sourceID string) (*Source, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	return s.oneSource(ctx, sourceID)
}

// CheckSource tries the stored system. A pause does not count: whoever presses
// this put something right.
func (s *Service) CheckSource(ctx context.Context, by Actor, sourceID string) (*connect.Report, error) {
	x, err := s.adminSource(ctx, by, sourceID)
	if err != nil {
		return nil, err
	}
	if store.InTx(ctx) {
		return nil, errOutsideInTx
	}
	d, l, err := s.sourceLink(ctx, x)
	var f *connect.Fault
	if errors.As(err, &f) {
		s.noteHealth(ctx, x, "failing", f.Code, "", false)
		return &connect.Report{Step: "sign-in", Code: f.Code, Notes: []connect.Note{}}, nil
	}
	if err != nil {
		return nil, err
	}
	free := s.sources.take(ctx, s.sourceKeyOf(ctx, x.ID), x.Limits.filled().Together)
	if free == nil {
		return nil, conflict("all connections to this system are in use: try again in a moment")
	}
	defer free()
	c, cancel := context.WithTimeout(ctx, seconds(x.Limits.filled().ReadSeconds))
	defer cancel()
	r := d.Test(c, l)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if r.Notes == nil {
		r.Notes = []connect.Note{}
	}
	if r.Writes > 0 && !slices.ContainsFunc(x.Open, func(g Grant) bool { return g.Write }) {
		r.Notes = append(r.Notes, connect.Note{Code: "may-write"})
	}
	if r.OK {
		s.noteHealth(ctx, x, "works", "", "", false)
		return &r, nil
	}
	ref := newReference()
	slog.WarnContext(ctx, "system outside", "source", x.ID, "what", "test", "ref", ref, "step", r.Step, "code", r.Code, "detail", r.Detail)
	s.noteHealth(ctx, x, "failing", firstNonEmpty(r.Code, r.Step), ref, false)
	return &r, nil
}

const objectsShown = 500

// SourceObjects are the tables of a system, all the account can see.
func (s *Service) SourceObjects(ctx context.Context, by Actor, sourceID, q string) (any, error) {
	x, err := s.adminSource(ctx, by, sourceID)
	if err != nil {
		return nil, err
	}
	return s.objects(ctx, x, q, func(connect.Object) bool { return true })
}

func (s *Service) objects(ctx context.Context, x *Source, q string, keep func(connect.Object) bool) (any, error) {
	var l []connect.Object
	err := s.outside(ctx, x, "objects", seconds(x.Limits.filled().ReadSeconds), false, func(ctx context.Context, d connect.Driver, k *connect.Link) (err error) {
		l, err = d.Objects(ctx, k, strings.TrimSpace(q))
		return err
	})
	if err != nil {
		return seenByBuilder(err)
	}
	out := []connect.Object{}
	for _, o := range l {
		if keep(o) && len(out) < objectsShown {
			out = append(out, o)
		}
	}
	return out, nil
}

// seenByBuilder is a halt as administrators and builders get it, with its reason.
func seenByBuilder(err error) (any, error) {
	if errors.Is(err, connect.ErrCannot) {
		return nil, invalid("this kind of system cannot list its tables")
	}
	var h *halt
	if errors.As(err, &h) {
		return &h.DataOutcome, nil
	}
	return nil, err
}

// sourceShape is a table as the server read it last.
type sourceShape struct {
	connect.Shape
	At    time.Time `json:"at"`
	Asked time.Time `json:"asked"` // later than At when it could not be read again
}

// readShape asks for a table anew and keeps what it was told.
func (s *Service) readShape(ctx context.Context, x *Source, object string) (*sourceShape, error) {
	var sh *connect.Shape
	err := s.outside(ctx, x, "shape", seconds(x.Limits.filled().ReadSeconds), false, func(ctx context.Context, d connect.Driver, l *connect.Link) (err error) {
		sh, err = d.Shape(ctx, l, object)
		return err
	})
	if err != nil {
		return nil, err
	}
	now := s.Now().UTC()
	out := &sourceShape{Shape: *sh, At: now, Asked: now}
	out.Object = object
	return out, s.S.PutDoc(ctx, "sourceshape", x.ID+"/"+object, out)
}

// storedShape is what was read last; nil = never.
func (s *Service) storedShape(ctx context.Context, sourceID, object string) (*sourceShape, error) {
	var x sourceShape
	err := s.S.GetDoc(ctx, "sourceshape", sourceID+"/"+object, &x)
	if isNotFound(err) {
		return nil, nil
	}
	return &x, err
}

// shapeFor is the stored one, read when there is none yet. REST has none.
func (s *Service) shapeFor(ctx context.Context, x *Source, object string) (*connect.Shape, error) {
	if x.Place.Kind == "rest" {
		return nil, nil
	}
	sh, err := s.storedShape(ctx, x.ID, object)
	if err == nil && sh == nil {
		sh, err = s.readShape(ctx, x, object)
	}
	if err != nil {
		return nil, err
	}
	return &sh.Shape, nil
}

// ShapeForMarks are the columns of a table, to say which are closed or personal.
type ShapeForMarks struct {
	Columns []MarkColumn   `json:"columns"`
	Left    []connect.Left `json:"left"`
}

type MarkColumn struct {
	At    []string      `json:"at"`
	Label string        `json:"label"`
	Type  string        `json:"type"`
	Found connect.Found `json:"found"`
}

func (s *Service) SourceShape(ctx context.Context, by Actor, sourceID, object string) (any, error) {
	x, err := s.adminSource(ctx, by, sourceID)
	if err != nil {
		return nil, err
	}
	sh, err := s.readShape(ctx, x, object)
	if err != nil {
		return seenByBuilder(err)
	}
	out := &ShapeForMarks{Columns: []MarkColumn{}, Left: append([]connect.Left{}, sh.Left...)}
	for _, c := range sh.Columns {
		out.Columns = append(out.Columns, MarkColumn{At: []string{c.Name}, Label: c.Label, Type: c.Type, Found: c.Found})
	}
	return out, nil
}
