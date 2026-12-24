// Package app is the application layer: it wires the BPMN engine to storage
// and implements versioning, cases, work items, screen bindings and migration.
package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

var (
	ErrForbidden = errors.New("forbidden")
	ErrInvalid   = errors.New("invalid request")
	ErrConflict  = errors.New("conflict")
)

func invalid(f string, a ...any) error { return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(f, a...)) }
func conflict(f string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrConflict, fmt.Sprintf(f, a...))
}

// Actor is the authenticated caller (resolved from the IAM / OIDC gateway in production).
type Actor struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
	// Preview: an administrator looks at the system as somebody with Roles;
	// what they may do by name does not count.
	Preview bool `json:"-"`
	// system: the server itself (a timer, a job, a signed call). Never set
	// from what somebody signed in with: see SystemActor.
	system bool
	// web: somebody without an account, known by what they sent in. Set only
	// in public.go; such an actor reaches nothing but its own case.
	web bool
	// Outside: somebody with an account of the public (siteaccounts.go). It
	// has no role and reaches only what internal/api/outside.go names.
	Outside bool `json:"outside,omitempty"`
	// only: another system, which works in this app and nowhere else. Set
	// only in svcaccounts.go.
	only string
}

const systemPrefix = "system:"

// SystemActor is the server acting on its own, for example "timer".
func SystemActor(name string, roles ...string) Actor {
	return Actor{ID: systemPrefix + name, Roles: roles, system: true}
}

// SystemID reports whether an id is one of the server's own. Nobody may sign
// in with one.
func SystemID(id string) bool {
	return strings.HasPrefix(id, systemPrefix)
}

// Reserved reports whether nobody may sign in with an id: the server's own
// names, those of people who sent something in without an account, and those
// of other systems.
func Reserved(id string) bool {
	return SystemID(id) || strings.HasPrefix(id, webPrefix) || strings.HasPrefix(id, svcPrefix)
}

func (a Actor) Has(role string) bool {
	for _, r := range a.Roles {
		if r == role || r == RoleAdmin {
			return true
		}
	}
	return false
}

// Platform roles. Business roles (requester, approver, finance ...) are free-form
// and come from lanes / bindings.
const (
	RoleAdmin      = "cm:admin"      // tenant administration, import, migration
	RoleDesigner   = "cm:designer"   // case types, flows, forms, screens
	RoleApprover   = "cm:approver"   // approves / publishes versions
	RoleSupervisor = "cm:supervisor" // queues, reassign, move, dashboards
	RoleAuditor    = "cm:auditor"    // reads the whole audit trail, changes nothing
)

type Service struct {
	S      store.Store
	E      *engine.Engine
	Secret []byte // signs external-screen callback tokens
	// PlatformAdmins are home-tenant administrators (by e-mail) who manage tenants.
	PlatformAdmins []string
	Now            func() time.Time

	Broker Broker      // optional message broker for events
	R      store.Store // optional read replica for reports and monitoring

	mu        sync.Mutex
	cache     map[string]*bpmn.Process // published versions only (immutable)
	hold      holdSeen
	hooks     tenantCache[[]*store.Webhook]
	rules     tenantCache[[]*store.AssignRule]
	access    tenantCache[[]*store.AccessPolicy]
	sysroles  tenantCache[map[string][]string]
	titles    tenantCache[map[string]store.Text] // names of roles
	apps      tenantCache[map[string]*liveApp]
	ids       tenantCache[*idTable] // by tenant and kind
	alerts    alertStates
	seen      often
	traffic   trafficNotes
	icons     iconStore
	lists     listStore
	answersOf tenantCache[[]comparable] // of one question, for a moment
	words     tenantCache[*caseWords]   // of lists of cases
	counters  counterCache
	years     tenantCache[caseYears]
	pages     pageNotes
	orgsBelow tenantCache[orgParents]
	figures   tenantCache[*serviceFigures] // of a service, for the pages of a site
	domains   tenantCache[string]          // of an app: the domain its links use
	sources   sourceRun                    // calls to systems outside: sources.go
	runtime   runtimeState                 // the cluster the system runs in: runtime.go

	// BuiltIn: people sign in here with an e-mail address and a password.
	BuiltIn bool
	// LookupTXT asks DNS for the proof of a domain; nil: as the computer does.
	LookupTXT func(ctx context.Context, name string) ([]string, error)
}

func New(s store.Store, h engine.Handlers, secret []byte) *Service {
	e := engine.New(h, id.New)
	svc := &Service{S: s, E: e, Secret: secret, Now: time.Now, cache: map[string]*bpmn.Process{}}
	e.Members = svc.members
	e.Zone = svc.localZone
	return svc
}

// record makes a change and its audit entry together: both or neither.
func (s *Service) record(ctx context.Context, by Actor, action, entity, ref string, data map[string]any, change func(ctx context.Context) error) error {
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := change(ctx); err != nil {
			return err
		}
		return s.audit(ctx, by, action, entity, ref, data)
	})
}

// Process returns the parsed BPMN of a version.
func (s *Service) Process(ctx context.Context, versionID string) (*bpmn.Process, *store.Version, error) {
	g := glanceOf(ctx)
	if g != nil {
		if r, ok := g.reads[versionID]; ok {
			return r.p, r.v, nil
		}
	}
	p, v, err := s.readProcess(ctx, versionID)
	if err == nil && g != nil {
		g.reads[versionID] = versionRead{p, v}
	}
	return p, v, err
}

func (s *Service) readProcess(ctx context.Context, versionID string) (*bpmn.Process, *store.Version, error) {
	v, err := s.versionOf(ctx, versionID)
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	p, ok := s.cache[v.ID+v.Checksum]
	s.mu.Unlock()
	if ok {
		return p, v, nil
	}
	ps, err := bpmn.ParseString(v.BPMN)
	kept := v.Status == store.Published || v.Status == store.Deprecated
	if err != nil && kept { // it was good enough once, and cases run on it
		ps, err = bpmn.ParseKept(v.BPMN)
	}
	if err != nil {
		return nil, nil, err
	}
	p = ps[0]
	if kept {
		s.mu.Lock()
		s.cache[v.ID+v.Checksum] = p
		s.mu.Unlock()
	}
	return p, v, nil
}

func checksum(x string) string {
	h := sha256.Sum256([]byte(x))
	return hex.EncodeToString(h[:])
}

// ---------------------------------------------------------------- cases

type StartInput struct {
	ProcessKey string         `json:"processKey"`
	FiscalYear int            `json:"fiscalYear"`
	VersionID  string         `json:"versionId,omitempty"` // test-run a specific (even draft) version
	Title      string         `json:"title"`
	StartEvent string         `json:"startEvent,omitempty"`
	Vars       map[string]any `json:"vars"`
	ParentID   string         `json:"parentId,omitempty"`
	Test       bool           `json:"test,omitempty"` // studio test run
	testParent bool           // the parent is a test run: so is this case
	fromParent bool           // an action of the parent case opens it: its own rights were checked
	number     string         // pre-allocated outside the transaction
	unnumbered bool           // and it only stands in for the real one
	RelatedIDs []string       `json:"relatedIds,omitempty"`
	Round      string         `json:"round,omitempty"`     // when several rounds are open
	Continues  string         `json:"continues,omitempty"` // the earlier case its answers come from
	Offer      string         `json:"offer,omitempty"`     // the kind of request chosen on the page
	Loaded     bool           `json:"-"`                   // a row of an import: it was opened elsewhere, long ago
	admitted   bool           // the rounds were looked at
	org        string         // the clock opens it for this unit
	opener     string         // and for this person: whom the case counts for
	clock      map[string]any // the rule it opens it by, for the history
	Once       string         `json:"-"` // the key of the caller: asked again with it, the first case is the answer
}

func (s *Service) StartCase(ctx context.Context, by Actor, in StartInput) (*store.Case, error) {
	if c, err := s.openedBefore(ctx, by, in); c != nil || err != nil {
		return c, err // before anything is asked again: a round may have closed since
	}
	asked := in
	// Allocate the case number in its own short statement: the per-type
	// counter row would otherwise stay locked for the whole transaction and
	// serialise every case creation of that type (numbers may skip on rollback).
	if in.ParentID != "" && !in.fromParent && !isSystem(by) {
		p, err := s.parentFor(ctx, by, in.ParentID)
		if err != nil {
			return nil, err
		}
		in.testParent = p.Test
	}
	for _, rid := range in.RelatedIDs { // related cases exchange messages
		if _, err := s.viewCase(ctx, by, rid); err != nil && !isSystem(by) {
			return nil, fmt.Errorf("%w: a related case was not found or is not yours to see", ErrForbidden)
		}
	}
	app, err := s.startApp(ctx, in)
	if err != nil {
		return nil, err
	}
	if app == "" && in.ParentID == "" && !in.Test && !isSystem(by) {
		// asked for outside every app: it belongs to the app the person opens such cases in
		key := in.ProcessKey
		if in.VersionID != "" {
			v, err := s.S.GetVersion(ctx, in.VersionID)
			if err != nil {
				return nil, err
			}
			key = v.ProcessKey
		}
		switch in := s.opensIn(ctx, by, key); len(in) {
		case 0:
		case 1:
			app = in[0]
		default:
			return nil, invalid("open the case in one of the apps: %s", strings.Join(in, ", "))
		}
	}
	ctx = engine.WithApp(ctx, app)
	key := in.ProcessKey
	if in.VersionID != "" {
		if v, err := s.S.GetVersion(ctx, in.VersionID); err == nil {
			key = v.ProcessKey
		}
	}
	if err := s.takeOffer(ctx, by, app, &in); err != nil {
		return nil, err
	}
	if err := s.admit(ctx, by, key, &in); err != nil {
		return nil, err
	}
	if in.VersionID == "" {
		if v, err := s.versionFor(ctx, in.ProcessKey, in.FiscalYear, in.Vars); err == nil {
			fy := in.FiscalYear
			if fy == 0 {
				fy = v.FiscalYear
			}
			if n, wait, err := s.caseNumber(ctx, v.ProcessKey, s.numberAsk(ctx, by, in, v.ID, fy)); err == nil {
				in.number, in.unnumbered = n, wait
			}
		}
	}
	var out *store.Case
	err = s.tx(ctx, func(ctx context.Context) error {
		if asked.Once != "" { // the first try may still be on its way
			if err := s.S.Lock(ctx, "opened "+onceKey(by, asked.Once)); err != nil {
				return err
			}
			if c, err := s.openedBefore(ctx, by, asked); c != nil || err != nil {
				out = c
				return err
			}
		}
		c, err := s.startCase(ctx, by, in, "")
		if err != nil {
			return err
		}
		out = c
		return s.noteOpened(ctx, by, asked, c)
	})
	return out, err
}

func (s *Service) startCase(ctx context.Context, by Actor, in StartInput, parentToken string) (*store.Case, error) {
	app, err := s.startApp(ctx, in)
	if err != nil {
		return nil, err
	}
	ctx = engine.WithApp(ctx, app)
	vid := in.VersionID
	if vid == "" {
		v, err := s.versionFor(ctx, in.ProcessKey, in.FiscalYear, in.Vars)
		if err != nil {
			return nil, err
		}
		if pin := s.pinned(ctx, app, in.ProcessKey); pin != nil && in.ParentID == "" && !in.Test && !in.Loaded && !isSystem(by) && !by.web {
			if err := s.answered(ctx, pin, in.Vars); err != nil {
				return nil, err
			}
		}
		vid = v.ID
	} else if !by.Has(RoleDesigner) && !isSystem(by) {
		v, err := s.S.GetVersion(ctx, vid)
		if err != nil {
			return nil, err
		}
		if pin := s.pinned(ctx, app, v.ProcessKey); v.Status != store.Published && (pin == nil || !pin.Uses(vid)) {
			return nil, fmt.Errorf("%w: only designers can run unpublished versions", ErrForbidden)
		}
	}
	p, v, err := s.Process(ctx, vid)
	if err != nil {
		return nil, err
	}
	if in.Test && !by.Has(RoleDesigner) && !isSystem(by) {
		return nil, fmt.Errorf("%w: only designers run tests", ErrForbidden)
	}
	if pin := s.pinned(ctx, app, v.ProcessKey); pin != nil && s.picked(ctx, pin, in.Vars, in.FiscalYear) != v.ID && !in.Test && !in.testParent && !superuser(by) && !isSystem(by) {
		return nil, fmt.Errorf("%w: the app uses version %d of %s", ErrForbidden, pin.VersionNo, v.ProcessKey)
	}
	if err := s.admit(ctx, by, v.ProcessKey, &in); err != nil {
		return nil, err
	}
	sent := in.Vars
	earlier, err := s.carry(ctx, by, v, &in)
	if err != nil {
		return nil, err
	}
	fy := in.FiscalYear
	if fy == 0 {
		fy = v.FiscalYear
	}
	next := func() (string, error) {
		n, wait, err := s.caseNumber(ctx, v.ProcessKey, s.numberAsk(ctx, by, in, v.ID, fy))
		in.unnumbered = wait
		return n, err
	}
	n := in.number
	if n == "" {
		if n, err = next(); err != nil {
			return nil, err
		}
	}
	if n, err = s.claimNumber(ctx, n, next); err != nil {
		return nil, err
	}
	now := s.Now()
	c := &store.Case{ID: id.New(), Number: n, Unnumbered: in.unnumbered,
		ProcessKey: v.ProcessKey, VersionID: v.ID, Title: in.Title, FiscalYear: fy, ParentID: in.ParentID, App: app, Round: in.Round,
		RelatedIDs: in.RelatedIDs, CreatedBy: by.ID, Opener: in.opener, CreatedAt: now, UpdatedAt: now, Test: in.Test || in.testParent}
	if earlier != nil {
		if err := s.link(ctx, c, earlier); err != nil {
			return nil, err
		}
	}
	if !isSystem(by) {
		c.Organization = s.orgOf(ctx, by.ID) // the requester's organisation, for organisation access
	}
	if in.org != "" {
		c.Organization = in.org
	}
	if in.ParentID != "" && c.Organization == "" {
		if p, err := s.S.GetCase(ctx, in.ParentID); err == nil {
			c.Organization = p.Organization
		}
	}
	if !in.Test && !in.fromParent && !isSystem(by) && !by.web {
		if a := s.TypeAccess(ctx, by, v.ProcessKey); !a.Can("work") || !a.Allows("create") {
			return nil, fmt.Errorf("%w: you cannot open %s cases", ErrForbidden, v.ProcessKey)
		}
	}
	if in.Test {
		if !by.Has(RoleDesigner) {
			return nil, ErrForbidden
		}
	}
	if c.Title == "" {
		c.Title = defaultTitle(ctx, s, v.ProcessKey, now)
	}
	if !in.fromParent && !isSystem(by) {
		if in.Vars, err = s.dropWorkedOut(ctx, v.ID, in.Vars); err != nil {
			return nil, err
		}
		if err := s.openedWith(ctx, by, p, v, sent); err != nil {
			return nil, err
		}
		if err := s.dataKinds(ctx, p, v, in.Vars, func(k string) bool { _, ok := sent[k]; return ok }); err != nil {
			return nil, err
		}
		if err := s.checkDataLists(ctx, v.Model, in.Vars, map[string]any{"fiscalYear": float64(fy)}); err != nil {
			return nil, err
		}
	}
	year := fy
	if year == 0 { // a version for every year: what is asked now belongs to the budget year of today
		year = budgetYear(s.today(ctx))
	}
	vars := map[string]any{"fiscalYear": year, "caseNumber": c.Number, "initiator": by.ID}
	for k, val := range in.Vars {
		if k == "caseNumber" || k == "initiator" && !isSystem(by) {
			continue // the number is the case's own, and nobody opens a case in another name
		}
		vars[k] = val
	}
	if err := s.titled(ctx, c, v, in.Vars); err != nil {
		return nil, err
	}
	inst, fx, err := s.E.Start(ctx, p, c.ID, v.ID, in.StartEvent, vars)
	if err != nil {
		return nil, err
	}
	if parentToken != "" {
		inst.ParentID, inst.ParentToken = in.ParentID, parentToken
	}
	c.Instance = inst
	began := map[string]any{"version": v.No, "number": c.Number}
	if earlier != nil {
		began["continues"] = earlier.Number
	}
	if in.clock != nil {
		began["clock"] = in.clock
	}
	if len(in.Vars) > 0 {
		began["data"] = maps.Clone(in.Vars)
	}
	if err := s.auditCase(ctx, by, "case.start", c, began); err != nil {
		return nil, err
	}
	s.emit(ctx, c, "case.started", map[string]any{"by": by.ID})
	return c, s.apply(ctx, by, c, p, fx)
}

// versionFor is the version a new case runs on: the one its app uses, else
// the published one.
func (s *Service) versionFor(ctx context.Context, key string, fy int, vars map[string]any) (*store.Version, error) {
	if p := s.pinned(ctx, engine.AppOf(ctx), key); p != nil {
		return s.S.GetVersion(ctx, s.picked(ctx, p, vars, fy))
	}
	return s.ResolveVersion(ctx, key, fy)
}

// ResolveVersion picks the published version for a fiscal year; with no
// fiscal year (or none published for it) the latest published version.
func (s *Service) ResolveVersion(ctx context.Context, key string, fy int) (*store.Version, error) {
	if key == "" { // every version of every case type would match
		return nil, invalid("no case type was chosen")
	}
	vs, err := s.S.ListVersions(ctx, key)
	if err != nil {
		return nil, err
	}
	var latest *store.Version
	for _, v := range vs {
		if v.Status != store.Published {
			continue
		}
		if fy != 0 && v.FiscalYear == fy {
			return v, nil
		}
		if latest == nil || v.No > latest.No {
			latest = v
		}
	}
	if latest == nil {
		return nil, invalid("case type %q has no published version", key)
	}
	if fy != 0 && latest.FiscalYear != 0 && latest.FiscalYear != fy {
		return nil, invalid("case type %q has no version published for fiscal year %d", key, fy)
	}
	return latest, nil
}

// apply persists the case and executes engine side effects.
func (s *Service) apply(ctx context.Context, by Actor, c *store.Case, p *bpmn.Process, fx *engine.Effects) error {
	s.caseOrganization(ctx, c)
	var all *engine.Effects
	for guard := 0; fx != nil; guard++ {
		if guard > 1000 {
			return errors.New("too many automatic step skips")
		}
		next, err := s.applyOnce(ctx, by, c, p, fx)
		if err != nil {
			return err
		}
		all = all.Then(fx)
		fx = next
	}
	// what other cases are told may come back at once, and change this one:
	// only when all of its own is in order
	if all != nil {
		if err := s.outward(ctx, by, c, p, all); err != nil {
			return err
		}
	}
	if fx, err := s.straighten(ctx, c, p); err != nil || fx == nil {
		return err
	} else {
		return s.apply(ctx, by, c, p, fx)
	}
}

func (s *Service) applyOnce(ctx context.Context, by Actor, c *store.Case, p *bpmn.Process, fx *engine.Effects) (*engine.Effects, error) {
	in := c.Instance
	now := s.Now()

	// cancellations first: they refer to tokens that no longer exist
	if len(fx.CancelWork) > 0 {
		open, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
		if err != nil {
			return nil, err
		}
		gone := map[string]bool{}
		for _, t := range fx.CancelWork {
			gone[t] = true
		}
		for _, w := range open {
			if w.TokenID != "" && gone[w.TokenID] && !tokenWaiting(in, w.TokenID) {
				w.Status = store.WorkCancelled
				if err := s.putWork(ctx, w); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, t := range fx.CancelTimers { // also of a token that went on: they belong to the step it left
		if err := s.S.DeleteTimersByToken(ctx, in.ID, t); err != nil {
			return nil, err
		}
	}
	for _, tm := range fx.NewTimers {
		if findToken(in, tm.TokenID) == nil {
			continue
		}
		if rest := now.Add(timerRest); by.ID == SystemActor("timer").ID && !tm.DueAt.After(now) {
			tm.DueAt = rest
		}
		if err := s.putClock(ctx, c, p, &tm); err != nil {
			return nil, err
		}
	}
	if err := s.applyOps(ctx, c, p, fx); err != nil {
		return nil, err
	}

	binds, err := s.S.GetBindings(ctx, c.VersionID)
	if err != nil {
		return nil, err
	}
	bmap := map[string]store.Binding{}
	for _, b := range binds {
		bmap[b.NodeID] = b
	}
	var skipped *engine.Effects
	for _, wi := range fx.NewWork {
		if !tokenWaiting(in, wi.TokenID) {
			continue // a step switched off settled it: the first answer of several counts
		}
		w := &store.Work{WorkItem: wi, CaseID: c.ID, CaseNumber: c.Number, CaseTitle: c.Title, Status: store.WorkOpen, CreatedAt: now, Test: c.Test, App: c.App}
		w.Decision = decisionField(p, wi.Node)
		if k := engine.RowsOf(p, wi.Node); k != "" && w.Input != nil { // which row this one is for
			if x := firstNonEmpty(roundLabel(ctx, w.Input), s.rowLabel(ctx, c, k, w.Input)); x != "" {
				w.Input["loopLabel"] = x
			}
		}
		sc := scorePanel(p, wi.Node)
		if sc != nil { // points say it, not yes or no
			w.Decision = ""
		}
		b, bound := bmap[wi.Node]
		if sc != nil && engine.Chairs(wi.Input) { // the form of the step is for who gives points
			b.FormKey, b.ScreenKey, w.FormKey = sc.ChairForm, "", sc.ChairForm
		}
		if pn, _ := engine.PanelOf(p.Nodes[wi.Node]); pn != nil {
			b.Role, b.Route = "", nil // the group itself says who answers
		}
		if bound {
			if b.UI != "" {
				w.UI = b.UI
			}
			w.FormKey = firstNonEmpty(b.FormKey, w.FormKey)
			w.ScreenKey = b.ScreenKey
			w.URL = firstNonEmpty(b.URL, w.URL)
			w.Embed = b.Embed
			w.Role = firstNonEmpty(b.Role, w.Role)
			if b.SLA != "" && w.Input[engine.RoundOf] == nil {
				if due, err := s.calendar(ctx).Later(now, b.SLA); err == nil {
					w.SLA, w.DueAt = b.SLA, &due
				}
			}
			// step toggle: disabled (or condition false) human steps are skipped
			if skip(b, in.Vars) {
				ef, err := s.E.CompleteTask(ctx, p, in, wi.TokenID, "system:toggle", nil)
				if err != nil {
					return nil, err
				}
				if err := s.audit(ctx, by, "step.skip", "case", c.ID, map[string]any{"node": wi.Node}); err != nil {
					return nil, err
				}
				skipped = skipped.Then(ef)
				continue
			}
		}
		w.Role = s.appRole(ctx, c.App, w.Role)
		s.forRequester(ctx, w, c, p)
		due := w.DueAt
		if err := s.prepareWork(ctx, w, &b, c, in.Vars, now); err != nil {
			return nil, err
		}
		if w.Fixed {
			if err := s.fixedWork(ctx, w, c, fx.NewWork); err != nil {
				return nil, err
			}
		}
		if x, _ := engine.RepeatOf(p.Nodes[wi.Node]); x != nil {
			w.DueAt = due
		}
		if w.DueAt == nil { // no step deadline: the step is due when its stage is
			w.DueAt = s.stageDue(ctx, c, wi.Node, now)
		}
		w.RemindAt = nextReminder(b.Escalate, w, s.calendar(ctx), now)
		if err := s.S.PutWork(ctx, w); err != nil {
			return nil, err
		}
		s.emit(ctx, c, "work.created", map[string]any{"work": map[string]any{"id": w.ID, "step": w.Node, "name": w.Name, "role": w.Role, "queue": w.Queue, "assignee": w.Assignee}})
		if w.Assignee != "" && !w.Test {
			s.notify(ctx, w.Assignee, "assigned", w.CaseNumber+" · "+w.Name, workLink(w))
		} else if !w.Test {
			s.notifyQueue(ctx, w, c)
		}
	}

	c.Status = string(in.Status)
	c.UpdatedAt = now
	return skipped, s.persist(ctx, c, p)
}

// outward does what a step asks of other cases: sub-cases, messages, and what
// the case above waits for.
func (s *Service) outward(ctx context.Context, by Actor, c *store.Case, p *bpmn.Process, fx *engine.Effects) error {
	in := c.Instance
	if len(fx.StartChildren) > 0 {
		if err := s.tooDeep(ctx, c); err != nil {
			return err
		}
	}
	for _, sc := range fx.StartChildren {
		t := findToken(c.Instance, sc.ParentToken)
		if t == nil || t.Wait != engine.WaitCall {
			continue // the sub-case before it was done at once, and that was enough
		}
		title := c.Title + " / " + s.typeName(ctx, sc.ProcessKey)
		if sc.Row != "" {
			if x := s.rowLabel(ctx, c, sc.Row, sc.Vars); x != "" {
				title += ": " + x
			}
		}
		way := &opened{caseID: c.ID, node: t.Node, row: fmt.Sprint(t.Locals["loopCounter"])}
		way.from, _ = ctx.Value(openedKey{}).(*opened)
		if way.again() > maxOpen {
			return errOpenAgain
		}
		_, err := s.startCase(context.WithValue(ctx, openedKey{}, way), SystemActor("call", by.Roles...), StartInput{ProcessKey: sc.ProcessKey,
			FiscalYear: c.FiscalYear, Title: title, Vars: sc.Vars, ParentID: c.ID, testParent: c.Test, fromParent: true}, sc.ParentToken)
		if errors.Is(err, errOpenCircle) || errors.Is(err, errOpenAgain) {
			return err // once, not once for every case on the way here
		}
		if err != nil {
			return fmt.Errorf("call activity %s: %w", sc.ProcessKey, err)
		}
		if err := s.again(ctx, c); err != nil {
			return err
		}
	}
	for _, pt := range fx.CancelChild {
		kids, err := s.children(ctx, c.ID)
		if err != nil {
			return err
		}
		for _, k := range kids {
			if k.Instance != nil && k.Instance.ParentToken == pt && k.Instance.Status == engine.Running {
				kp, _, err := s.Process(ctx, k.VersionID)
				if err != nil {
					return err
				}
				if err := s.apply(ctx, by, k, kp, s.E.Cancel(ctx, kp, k.Instance, by.ID)); err != nil {
					return err // somebody works on it right now: all of this is done over
				}
			}
		}
	}
	for _, ob := range fx.Outbound {
		if err := s.deliver(ctx, by, c, ob); err != nil {
			return err
		}
	}
	if (fx.Completed || fx.Stopped) && c.ParentID != "" && in.ParentToken == "" {
		if err := s.notifyParent(ctx, by, c); err != nil {
			return err
		}
	}
	if (fx.Completed || fx.Stopped) && c.ParentID != "" && in.ParentToken != "" {
		parent, err := s.S.GetCase(ctx, c.ParentID)
		if err == nil && parent.Instance.Status == engine.Running {
			pp, _, err := s.Process(ctx, parent.VersionID)
			if err != nil {
				return err
			}
			var pfx *engine.Effects
			switch in.Status {
			case engine.Completed:
				pfx, err = s.E.ChildCompleted(ctx, pp, parent.Instance, in.ParentToken, in.Vars)
			case engine.Cancelled:
				pfx, err = s.E.ChildStopped(ctx, pp, parent.Instance, in.ParentToken, "", fmt.Errorf("sub-case %s was cancelled", c.Number))
			default:
				pfx, err = s.E.ChildStopped(ctx, pp, parent.Instance, in.ParentToken, in.ErrorCode, fmt.Errorf("sub-case %s ended with an error: %s", c.Number, in.Error))
			}
			if err != nil && !errors.Is(err, engine.ErrNotWaiting) {
				return err
			}
			if pfx != nil {
				if err := s.apply(ctx, by, parent, pp, pfx); err != nil {
					return err
				}
			}
		}
	}
	return s.again(ctx, c)
}

// again reads a case that others may have moved on while its own step was
// done: a sub-case that ended at once, a message somebody answered.
func (s *Service) again(ctx context.Context, c *store.Case) error {
	x, err := s.S.GetCase(ctx, c.ID)
	if err != nil {
		return err
	}
	if x.Revision != c.Revision {
		*c = *x
	}
	return nil
}

func skip(b store.Binding, vars map[string]any) bool {
	if b.Enabled != nil && !*b.Enabled {
		return true
	}
	if b.Condition != "" {
		ok, err := engine.EvalBool(b.Condition, vars)
		return err == nil && !ok
	}
	return false
}

func tokenWaiting(in *engine.Instance, tok string) bool {
	for _, t := range in.Tokens {
		if t.ID == tok && t.Wait == engine.WaitUser {
			return true
		}
	}
	return false
}

// opened is the way sub-cases have been opened within one step, one because
// the one before was done at once.
type opened struct {
	caseID, node, row string
	from              *opened
}

type openedKey struct{}

// again: how often this very sub-case was opened on the way here.
func (o *opened) again() int {
	n := 0
	for x := o; x != nil; x = x.from {
		if x.caseID == o.caseID && x.node == o.node && x.row == o.row {
			n++
		}
	}
	return n
}

const (
	maxDeep = 50   // sub-cases below each other
	maxOpen = 1000 // times one step opens the same sub-case and it is done at once
)

var (
	errOpenCircle = invalid("case types open each other in a circle")
	errOpenAgain  = invalid("the case goes round without anybody working on it")
)

// tooDeep: so many cases stand above c that it can only be a circle.
func (s *Service) tooDeep(ctx context.Context, c *store.Case) error {
	for n, up := 0, c.ParentID; up != ""; n++ {
		if n >= maxDeep {
			return errOpenCircle
		}
		x, err := s.S.GetCase(ctx, up)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		up = x.ParentID
	}
	return nil
}

// told is the way a message has come within one step: from case to case.
type told struct {
	kind, name, caseID string
	from               *told
}

type toldKey struct{}

// maxTell is how often one case may get the same message on that way.
const maxTell = 50

// deliver routes thrown messages to related cases (parent, children,
// related) and signals to every waiting case, using the subscription index.
func (s *Service) deliver(ctx context.Context, by Actor, from *store.Case, ob engine.Outbound) error {
	way, _ := ctx.Value(toldKey{}).(*told)
	subs, err := s.S.FindSubscriptions(ctx, ob.Kind, ob.Name)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, sub := range subs {
		if sub.CaseID == from.ID || done[sub.CaseID] { // its own signals the engine has given out
			continue
		}
		done[sub.CaseID] = true
		c, err := s.S.GetCase(ctx, sub.CaseID)
		if err != nil || c.Instance == nil || c.Instance.Status != engine.Running {
			continue
		}
		related := c.ID == from.ParentID || c.ParentID == from.ID || contains(from.RelatedIDs, c.ID) || contains(c.RelatedIDs, from.ID)
		if ob.Kind == "message" && !related {
			continue
		}
		p, _, err := s.Process(ctx, c.VersionID)
		if err != nil {
			return err
		}
		again := 0
		for x := way; x != nil; x = x.from {
			if x.kind == ob.Kind && x.name == ob.Name && x.caseID == c.ID {
				again++
			}
		}
		if again > maxTell {
			return invalid("%s %q goes round in a circle: every case it reaches sends it again", ob.Kind, ob.Name)
		}
		var fx *engine.Effects
		var n int
		if ob.Kind == "signal" {
			with := ob.Vars
			if from.ID != "-" && !related { // everybody hears it, nobody is told what stands in the case
				with = nil
			}
			fx, n, err = s.E.Signal(ctx, p, c.Instance, ob.Name, with)
		} else {
			fx, n, err = s.E.Message(ctx, p, c.Instance, ob.Name, ob.Vars)
		}
		if err != nil {
			return err
		}
		if n > 0 {
			if err := s.apply(context.WithValue(ctx, toldKey{}, &told{ob.Kind, ob.Name, c.ID, way}), by, c, p, fx); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------- work

func (s *Service) canWork(ctx context.Context, by Actor, w *store.Work) bool {
	if by.web {
		return w.Assignee == by.ID
	}
	if by.Has(RoleSupervisor) || isSystem(by) || (w.Test && by.Has(RoleDesigner)) {
		return true
	}
	if !s.mayWorkIn(ctx, by, w.App) { // who left the app does not keep its work
		return false
	}
	if w.Assignee != "" {
		return w.Assignee == by.ID
	}
	if w.Role == "" {
		return w.Extra == nil // a task for one person who is gone waits for nobody
	}
	return s.inPool(ctx, by, w.Role)
}

// Inbox is all the work a person can do now, the most urgent first; with all,
// for supervisors, that of everybody.
func (s *Service) Inbox(ctx context.Context, by Actor, all bool) ([]*store.Work, error) {
	f := store.WorkFilter{App: engine.AppOf(ctx), Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}}
	if !(all && by.Has(RoleSupervisor)) {
		f.Assignee, f.Roles = by.ID, s.effectiveRoles(ctx, by)
	}
	ws, err := s.S.ListWork(ctx, f)
	if err != nil {
		return nil, err
	}
	free := slices.DeleteFunc(slices.Clone(ws), func(w *store.Work) bool { return w.Assignee != "" })
	if ctx, err = s.atHand(ctx, free); err != nil {
		return nil, err
	}
	out := ws[:0]
	for _, w := range ws {
		if w.Assignee == "" && !all && s.barred(ctx, by.ID, w, nil) {
			continue // kept from who asked for it, or did a step before
		}
		if !w.Test && s.poolAllowed(ctx, by, w) { // studio test runs never show in real work lists
			out = append(out, w)
		}
	}
	sortWork(out)
	return out, nil
}

func (s *Service) Claim(ctx context.Context, by Actor, workID string) (*store.Work, error) {
	var out *store.Work
	err := s.tx(ctx, func(ctx context.Context) error {
		w, err := s.S.HoldWork(ctx, workID)
		if err != nil {
			return err
		}
		if w.Status != store.WorkOpen && w.Status != store.WorkClaimed { // over, also for who had it
			return conflict("work item is %s", w.Status)
		}
		if w.Status != store.WorkOpen && w.Assignee != by.ID {
			return conflict("work item already %s by %s", w.Status, w.Assignee)
		}
		if !s.canWork(ctx, by, w) || !s.poolAllowed(ctx, by, w) {
			return ErrForbidden
		}
		if s.barred(ctx, by.ID, w, nil) {
			return errBarred
		}
		w.Assignee, w.Status = by.ID, store.WorkClaimed
		out = w
		if err := s.audit(ctx, by, "work.claim", "case", w.CaseID, map[string]any{"work": w.ID}); err != nil {
			return err
		}
		return s.putWork(ctx, w)
	})
	return out, err
}

// Release gives work back to the role or queue it came from. The draft stays
// with the work, so the next person continues where this one stopped.
func (s *Service) Release(ctx context.Context, by Actor, workID string) (*store.Work, error) {
	if w, err := s.S.GetWork(ctx, workID); err != nil {
		return nil, err
	} else if w.Assignee == by.ID {
		if right, err := s.comesRight(ctx, w); err != nil || right {
			return w, err
		}
	}
	var out *store.Work
	err := s.tx(ctx, func(ctx context.Context) error {
		w, err := s.S.HoldWork(ctx, workID)
		if err != nil {
			return err
		}
		if w.Status != store.WorkClaimed || w.Assignee != by.ID {
			return conflict("this work is not yours")
		}
		if w.Role == "" || w.Fixed {
			return conflict("this work was given to you by name; ask a supervisor to give it to someone else")
		}
		was := *w
		w.Assignee, w.Status = "", store.WorkOpen
		out = w
		if err := s.audit(ctx, by, "work.release", "case", w.CaseID, map[string]any{"work": w.ID}); err != nil {
			return err
		}
		return s.passOn(ctx, &was, w, by.ID)
	})
	return out, err
}

// canTake: somebody else holds work that by could have picked up when it was
// open. Work given to a person by name is not for colleagues to take.
func (s *Service) canTake(ctx context.Context, by Actor, w *store.Work) bool {
	if w.Status != store.WorkClaimed || w.Assignee == "" || w.Assignee == by.ID || w.Role == "" || w.Fixed || w.Test {
		return false
	}
	free := *w
	free.Assignee, free.Status = "", store.WorkOpen
	return s.canWork(ctx, by, &free) && s.poolAllowed(ctx, by, &free) && !s.barred(ctx, by.ID, w, nil)
}

// Held is the work colleagues in the same roles or queues are holding.
func (s *Service) Held(ctx context.Context, by Actor) ([]*store.Work, error) {
	ws, err := s.S.ListWork(ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkClaimed}, Held: true, App: engine.AppOf(ctx), Assignee: by.ID, Roles: s.effectiveRoles(ctx, by)})
	if err != nil {
		return nil, err
	}
	if ctx, err = s.atHand(ctx, ws); err != nil {
		return nil, err
	}
	out := make([]*store.Work, 0, len(ws))
	for _, w := range ws {
		if s.canTake(ctx, by, w) {
			w.DropDraft() // unfinished answers stay with who writes them
			out = append(out, w)
		}
	}
	sortWork(out)
	return out, err
}

// TakeOver moves work from a colleague who holds it to by. What was filled in
// so far comes along, and the colleague is told.
func (s *Service) TakeOver(ctx context.Context, by Actor, workID string) (*store.Work, error) {
	var out *store.Work
	err := s.tx(ctx, func(ctx context.Context) error {
		w, err := s.S.HoldWork(ctx, workID)
		if err != nil {
			return err
		}
		if w.Status != store.WorkClaimed {
			return conflict("this work is not held by anybody")
		}
		if w.Assignee == by.ID {
			out = w
			return nil
		}
		if !s.canTake(ctx, by, w) {
			return ErrForbidden
		}
		from := w.Assignee
		w.Assignee = by.ID
		out = w
		if err := s.audit(ctx, by, "work.take", "case", w.CaseID, map[string]any{"work": w.ID, "from": from}); err != nil {
			return err
		}
		s.notify(ctx, from, "taken", w.CaseNumber+" · "+w.Name, workLink(w))
		return s.putWork(ctx, w)
	})
	return out, err
}

// Reassign gives a work item to a user or back to the role queue: whoever
// manages the case does, and who added a task.
func (s *Service) Reassign(ctx context.Context, by Actor, workID, assignee, role string) (*store.Work, error) {
	if w, err := s.S.GetWork(ctx, workID); err != nil {
		return nil, err
	} else if w.Extra != nil {
		if c, err := s.viewCase(ctx, by, w.CaseID); err != nil {
			return nil, err
		} else if !s.mayBack(ctx, by, c, w) {
			return nil, ErrForbidden
		}
	} else if err := s.mustManage(ctx, by, w.CaseID); err != nil {
		return nil, err
	}
	var out *store.Work
	err := s.tx(ctx, func(ctx context.Context) error {
		w, err := s.S.HoldWork(ctx, workID)
		if err != nil {
			return err
		}
		if w.Status != store.WorkOpen && w.Status != store.WorkClaimed {
			return conflict("work item is %s", w.Status)
		}
		if assignee != "" {
			if err := s.handTo(ctx, assignee, w); err != nil {
				return err
			}
		} else if (w.Fixed || w.Extra != nil) && w.Role == "" && role == "" {
			return invalid("this work belongs to one person; give it to somebody else by name")
		}
		was := *w
		w.Assignee = assignee
		if role != "" {
			w.Role, w.Queue = s.appRole(ctx, w.App, role), ""
			if q, ok := strings.CutPrefix(w.Role, queuePrefix); ok {
				w.Queue = q
			}
		}
		w.Status = store.WorkOpen
		if assignee != "" {
			w.Status = store.WorkClaimed
		}
		if w.Extra != nil {
			w.Extra.Nobody = nil
		}
		out = w
		if err := s.audit(ctx, by, "work.reassign", "case", w.CaseID, map[string]any{"work": w.ID, "to": assignee, "role": role}); err != nil {
			return err
		}
		if assignee != "" && assignee != by.ID { // the new assignee should know
			s.notify(ctx, assignee, "assigned", w.CaseNumber+" · "+w.Name, workLink(w))
		}
		return s.passOn(ctx, &was, w, by.ID)
	})
	return out, err
}

// SaveDraft keeps form input on an open work item without completing it.
// Nothing is checked or written to the case until the step is completed.
// When another page or person has saved a draft since the one this goes on
// from, theirs stays. A caller that does not say writes over it, as before.
func (s *Service) SaveDraft(ctx context.Context, by Actor, workID string, data map[string]any, from ...DraftFrom) (*store.Work, error) {
	var out *store.Work
	err := s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "draft "+workID); err != nil {
			return err
		}
		w, err := s.workNow(ctx, workID)
		if err != nil {
			return err
		}
		if w.Status == store.WorkDone || w.Status == store.WorkCancelled {
			return conflict("work item is %s", w.Status)
		}
		if !s.canWork(ctx, by, w) || !s.poolAllowed(ctx, by, w) {
			return ErrForbidden
		}
		// the same words again are no other draft: the answer to them got lost
		if err := s.newerDraft(ctx, by, w, from); err != nil && !reflect.DeepEqual(w.Draft, data) {
			return err
		}
		now, page := s.Now(), ""
		if len(from) > 0 {
			page = from[0].Page
		}
		if w.Extra == nil { // those of an added task come with its answer: before it, nobody could say whom they are hidden from
			if err := s.placeFiles(ctx, by, w, data); err != nil {
				return err
			}
		}
		if err := s.S.PutWorkDraft(ctx, w.ID, data, by.ID, page, now); errors.Is(err, store.ErrNotFound) {
			return conflict("work item was already completed")
		} else if err != nil {
			return err
		}
		w.Draft, w.DraftAt, w.DraftBy, w.DraftPage = data, &now, by.ID, page
		out = w
		return nil
	})
	return out, err
}

// DraftFrom says what a draft goes on from.
type DraftFrom struct {
	On   string // when that draft was saved; "" = there was none
	Page string // a mark of the open page: what it saved itself is not newer, also when the reply got lost
}

// newerDraft refuses to go on from an older draft than the one that is kept.
func (s *Service) newerDraft(ctx context.Context, by Actor, w *store.Work, from []DraftFrom) error {
	if w.DraftAt == nil || len(from) == 0 || from[0].Page != "" && from[0].Page == w.DraftPage && by.ID == w.DraftBy {
		return nil
	}
	if on, err := time.Parse(time.RFC3339Nano, from[0].On); err == nil && on.Equal(*w.DraftAt) {
		return nil
	}
	return conflict("%s saved newer answers at %s", s.nameOf(ctx, firstNonEmpty(w.DraftBy, w.Assignee)), w.DraftAt.In(time.Local).Format("15:04"))
}

// Complete finishes a work item with the submitted form data; from is as for
// SaveDraft: newer answers of another page are not passed over in silence.
func (s *Service) Complete(ctx context.Context, by Actor, workID string, data map[string]any, from ...DraftFrom) (*store.Case, error) {
	if w, err := s.S.GetWork(ctx, workID); err != nil {
		return nil, err
	} else if right, err := s.comesRight(ctx, w); err != nil {
		return nil, err
	} else if right {
		return nil, conflict("this step came to you by mistake and has gone to who is responsible for it")
	}
	var out *store.Case
	sent := data
	err := s.tx(ctx, func(ctx context.Context) error {
		data := sentCopy(sent) // a second try begins with what was sent, not with what the first one left of it
		// held to the end: a second click waits here and then sees that it is
		// done. It used to go on with the case as the first one left it, and the
		// next step was answered with what was filled in for this one.
		w, err := s.S.HoldWork(ctx, workID)
		if err != nil {
			return err
		}
		if w.Status == store.WorkDone || w.Status == store.WorkCancelled {
			return conflict("work item is %s", w.Status)
		}
		if !s.canWork(ctx, by, w) || !s.poolAllowed(ctx, by, w) {
			return ErrForbidden
		}
		if err := s.newerDraft(ctx, by, w, from); err != nil {
			return err
		}
		if w.Fixed && w.Role == "" && !w.Test && by.ID != w.Assignee {
			return ErrForbidden // a vote belongs to the member, whatever rights somebody else has
		}
		c, err := s.S.GetCase(ctx, w.CaseID)
		if err != nil {
			return err
		}
		if w.Extra != nil {
			out, err = s.finishExtra(ctx, by, w, c, data)
			return err
		}
		if s.barred(ctx, by.ID, w, c) {
			return errBarred
		}
		if err := s.notHeld(ctx, by, w, c); err != nil {
			return err
		}
		if err := s.inTime(ctx, by, w, c); err != nil {
			return err
		}
		proof, err := s.confirmed(ctx, by, w, c)
		if err != nil {
			return err
		}
		p, _, err := s.Process(ctx, c.VersionID)
		if err != nil {
			return err
		}
		decision := firstNonEmpty(w.Decision, decisionField(p, w.Node))
		if data == nil {
			data = map[string]any{}
		}
		var given map[string]any
		if pn := scorePanel(p, w.Node); pn != nil {
			decision = ""
			if given, err = takeScores(pn, c, w, data); err != nil {
				return err
			}
		}
		var asked *store.Form // with questions for consent, perhaps
		if w.FormKey != "" {
			if f, err := s.FormOf(ctx, c.VersionID, w.FormKey); err == nil {
				asked = f
				if err := s.taken(ctx, by, c, f, data, w.Input, decision); err != nil {
					return err
				}
				if err := s.stays(ctx, by, c, w.Node, data); err != nil {
					return err
				}
			}
		}
		if asked == nil {
			delete(data, beganKey)
			if err := s.checkWritable(ctx, by, c, w.FormKey, data); err != nil {
				return err
			}
			for k := range systemVars {
				delete(data, k)
			}
		}
		if err := s.theirFiles(ctx, by, c, []*store.Form{asked}, data, layer(c.Instance.Vars, w.Input)); err != nil {
			return err
		}
		// an approval must say approve or reject; without it the case silently took the "no" path
		if f := decision; f != "" {
			if v, ok := data[f].(bool); !ok {
				return invalid("choose Approve or Reject")
			} else {
				data[f] = v
			}
		}
		if v, err := s.S.GetVersion(ctx, c.VersionID); err == nil {
			if asked == nil && !isSystem(by) {
				if err := s.checkDataLists(ctx, v.Model, data, c.Instance.Vars); err != nil {
					return err
				}
			}
			if err := applyData(asTheForm(v.Model, asked), c.Instance.Vars, data); err != nil {
				return err
			}
		}
		before := changed(c.Instance.Vars, data)
		if err := s.numbered(ctx, by, c, w, data); err != nil {
			return err
		}
		if v, err := s.S.GetVersion(ctx, c.VersionID); err == nil {
			if err := s.titled(ctx, c, v, data); err != nil {
				return err
			}
		}
		maps.Copy(data, given)
		fx, err := s.E.CompleteTask(ctx, p, c.Instance, w.TokenID, by.ID, data)
		if errors.Is(err, engine.ErrNotWaiting) {
			// someone else completed (or moved) this step a moment earlier
			return conflict("work item was already completed")
		}
		if err != nil {
			return err
		}
		now := s.Now()
		w.Status, w.CompletedBy, w.CompletedAt = store.WorkDone, by.ID, &now
		w.DropDraft() // the answer is on the case now
		if err := s.putWork(ctx, w); err != nil {
			return err
		}
		ad := map[string]any{"work": w.ID, "node": w.Node, "name": w.Name, "data": data}
		if len(before) > 0 {
			ad["before"] = before
		}
		if decision != "" {
			ad["approved"] = data[decision]
		}
		if proof != nil {
			ad["confirmed"] = proof
		}
		if m := manyOf(ctx); m.n > 0 {
			ad["together"] = m.n
			if m.remark != "" {
				ad["remark"] = m.remark
			}
		}
		if err := s.audit(ctx, by, "work.complete", "case", c.ID, ad); err != nil {
			return err
		}
		if err := s.formConsents(ctx, by, c, asked, data); err != nil {
			return err
		}
		if err := s.stepDone(ctx, by, c, w); err != nil {
			return err
		}
		s.emit(ctx, c, "work.completed", map[string]any{"work": map[string]any{"id": w.ID, "step": w.Node, "name": w.Name}, "by": by.ID})
		out = c
		if err := s.apply(ctx, by, c, p, fx); err != nil {
			return err
		}
		if err := s.autoLetters(ctx, c, p, w); err != nil {
			return err
		}
		s.tellStep(ctx, by, c, p, w)
		return nil
	})
	return out, err
}

// CallbackToken signs a work item id for an external screen. The external
// system completes the step by POSTing to /api/callback/{work}?token=...
func (s *Service) CallbackToken(workID string) string {
	m := hmac.New(sha256.New, s.Secret)
	m.Write([]byte(workID))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Service) CompleteByCallback(ctx context.Context, workID, token string, data map[string]any) (*store.Case, error) {
	if !hmac.Equal([]byte(token), []byte(s.CallbackToken(workID))) {
		return nil, ErrForbidden
	}
	return s.Complete(ctx, SystemActor("callback"), workID, data)
}

// ---------------------------------------------------------------- case ops

func (s *Service) withCase(ctx context.Context, caseID string, fn func(ctx context.Context, c *store.Case, p *bpmn.Process) (*engine.Effects, error), by Actor) (*store.Case, error) {
	var out *store.Case
	err := s.tx(ctx, func(ctx context.Context) error {
		c, err := s.S.GetCase(ctx, caseID)
		if err != nil {
			return err
		}
		p, _, err := s.Process(ctx, c.VersionID)
		if err != nil {
			return err
		}
		fx, err := fn(ctx, c, p)
		if err != nil {
			return err
		}
		out = c
		return s.apply(ctx, by, c, p, fx)
	})
	return out, err
}

func (s *Service) Cancel(ctx context.Context, by Actor, caseID, reason string) (*store.Case, error) {
	if err := s.mustManage(ctx, by, caseID); err != nil {
		return nil, err
	}
	return s.withCase(ctx, caseID, func(ctx context.Context, c *store.Case, p *bpmn.Process) (*engine.Effects, error) {
		if err := cancellable(c); err != nil {
			return nil, err
		}
		if err := s.audit(ctx, by, "case.cancel", "case", c.ID, map[string]any{"reason": reason}); err != nil {
			return nil, err
		}
		fx := s.E.Cancel(ctx, p, c.Instance, by.ID)
		return fx, nil
	}, by)
}

// cancellable: a case somebody can still give up. One that failed can be, as
// nothing else closes it; a sub-case that failed is the business of the case above.
func cancellable(c *store.Case) error {
	if st := c.Instance.Status; st == engine.Running || st == engine.Failed && c.Instance.ParentToken == "" {
		return nil
	}
	return conflict("case %s is closed", c.Number)
}

// Move sends a case token to another step (send back / skip ahead); seen is as
// for Skip.
func (s *Service) Move(ctx context.Context, by Actor, caseID, tokenID, toNode, reason string, seen ...string) (*store.Case, error) {
	if err := s.mustManage(ctx, by, caseID); err != nil {
		return nil, err
	}
	return s.withCase(ctx, caseID, func(ctx context.Context, c *store.Case, p *bpmn.Process) (*engine.Effects, error) {
		if err := standsAt(c, tokenID, seen); err != nil {
			return nil, err
		}
		if err := s.audit(ctx, by, "case.move", "case", c.ID, map[string]any{"token": tokenID, "to": toNode, "reason": reason}); err != nil {
			return nil, err
		}
		return s.moveTo(ctx, p, c, tokenID, toNode, by)
	}, by)
}

func (s *Service) moveTo(ctx context.Context, p *bpmn.Process, c *store.Case, tokenID, node string, by Actor) (*engine.Effects, error) {
	fx, err := s.E.MoveToken(ctx, p, c.Instance, tokenID, node, by.ID)
	var part *engine.PartError
	if errors.As(err, &part) {
		return nil, invalid("%s", part)
	}
	return fx, err
}

// Message correlates a message to one case (caseID) or, when empty, to every
// running case whose variable correlationKey matches.
//
// A message moves a case on and writes its data. A person needs the right to
// work on the case, and only those who run the system may reach every case.
func (s *Service) Message(ctx context.Context, by Actor, caseID, name, correlationKey string, vars map[string]any) (int, error) {
	if caseID == "" && !superuser(by) && !isSystem(by) {
		return 0, fmt.Errorf("%w: say which case the message is for", ErrForbidden)
	}
	cases := []*store.Case{}
	if caseID != "" {
		c, err := s.S.GetCase(ctx, caseID)
		if err != nil {
			return 0, err
		}
		if !isSystem(by) && !(c.Test && by.Has(RoleDesigner)) && !s.Access(ctx, by, c).Can("work") {
			return 0, ErrForbidden
		}
		cases = append(cases, c)
	} else {
		subs, err := s.S.FindSubscriptions(ctx, "message", name)
		if err != nil {
			return 0, err
		}
		seen := map[string]bool{}
		for _, sub := range subs {
			if seen[sub.CaseID] {
				continue
			}
			seen[sub.CaseID] = true
			c, err := s.S.GetCase(ctx, sub.CaseID)
			if err == nil && (correlationKey == "" || fmt.Sprint(c.Instance.Vars["correlationKey"]) == correlationKey) {
				cases = append(cases, c)
			}
		}
	}
	total := 0
	for _, c := range cases {
		if c.Instance.Status != engine.Running {
			continue
		}
		var n int
		_, err := s.withCase(ctx, c.ID, func(ctx context.Context, c *store.Case, p *bpmn.Process) (*engine.Effects, error) {
			fx, k, err := s.E.Message(ctx, p, c.Instance, name, vars)
			n = k
			return fx, err
		}, by)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// Signal reaches every running case that waits for it.
func (s *Service) Signal(ctx context.Context, by Actor, name string, vars map[string]any) error {
	if !superuser(by) && !isSystem(by) {
		return ErrForbidden
	}
	return s.tx(ctx, func(ctx context.Context) error {
		return s.deliver(ctx, by, &store.Case{ID: "-"}, engine.Outbound{Kind: "signal", Name: name, Vars: vars})
	})
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// numberYear is the year shown in case numbers: the fiscal year for case
// types versioned by year, otherwise the calendar year.
func (s *Service) numberYear(ctx context.Context, fy int) int {
	if fy != 0 {
		return fy
	}
	y := s.Now().Year()
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil {
		y += st.Calendar.YearOffset
	}
	return y
}

// mustManage allows supervisors, and people with manage access to the case.
func (s *Service) mustManage(ctx context.Context, by Actor, caseID string) error {
	if superuser(by) {
		return nil
	}
	c, err := s.S.GetCase(ctx, caseID)
	if err != nil {
		return err
	}
	if !s.Access(ctx, by, c).Can("manage") {
		return ErrForbidden
	}
	return nil
}

// caseOrganization sets the case's organisation from the model's org field
// marked caseOrganization, when that field holds a known organisation code.
func (s *Service) caseOrganization(ctx context.Context, c *store.Case) {
	if c.Instance == nil {
		return
	}
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil || v.Model == nil {
		return
	}
	for _, f := range v.Model.Data {
		if f.Type != "org" || !f.CaseOrganization {
			continue
		}
		code := orgCodeOf(c.Instance.Vars[f.Key])
		if code == "" || strings.EqualFold(code, c.Organization) {
			return
		}
		if o, err := s.S.GetOrg(ctx, code); err == nil {
			c.Organization = o.Code
		}
		return
	}
}

func orgCodeOf(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		if c, ok := x["code"].(string); ok {
			return strings.TrimSpace(c)
		}
	}
	return ""
}
