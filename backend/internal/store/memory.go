package store

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Memory is an in-process store for development and tests. Values are deep
// copied through JSON so callers never share pointers with the store.
type Memory struct {
	mu        sync.Mutex
	txMu      sync.Mutex
	procs     map[string]*ProcessDef
	versions  map[string]*Version
	binds     map[string][]Binding
	forms     map[string]*Form
	screens   map[string]*Screen
	cases     map[string]*Case
	work      map[string]*Work
	timers    map[string]*engine.Timer
	audit     []*Audit
	seals     []AuditSeal
	traffic   []*TrafficBatch
	imports   []*ImportJob
	seq       map[string]int
	o         *memOps
	w         *memWork
	logs      []*LogLine
	creds     map[string]*Credential
	f         *memFiles
	apps      map[string]*App
	appRels   map[string]*AppRelease
	news      map[string]*News
	newsReads map[string]*NewsRead

	idMu sync.Mutex // taken last, whatever else is held
	ids  map[string]map[string]string
	// wrote counts what was written or deleted of the kinds Stamp is asked for
	wrote map[string]int

	kidMu sync.Mutex
	kids  map[string]*Memory // the other tenants' data, by tenant key (home store only)
	child bool
}

// at is the data of the context's tenant, so the in-memory store separates
// tenants the way Postgres does.
func (m *Memory) at(ctx context.Context) *Memory {
	t := TenantOf(ctx)
	if m.child || t == "" || t == m.DefaultTenant() {
		return m
	}
	m.kidMu.Lock()
	defer m.kidMu.Unlock()
	k := m.kids[t]
	if k == nil {
		k = NewMemory()
		k.child = true
		if m.kids == nil {
			m.kids = map[string]*Memory{}
		}
		m.kids[t] = k
	}
	return k
}

func NewMemory() *Memory {
	return &Memory{procs: map[string]*ProcessDef{}, versions: map[string]*Version{}, binds: map[string][]Binding{},
		forms: map[string]*Form{}, screens: map[string]*Screen{}, cases: map[string]*Case{},
		work: map[string]*Work{}, timers: map[string]*engine.Timer{}, seq: map[string]int{}}
}

func cp[T any](v T) T {
	var out T
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &out)
	return out
}

type memTxKey struct{}

// Tx serialises writers. It is re-entrant through ctx; it does not roll back.
func (m *Memory) Tx(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx.Value(memTxKey{}) == m {
		return fn(ctx)
	}
	m.txMu.Lock()
	defer m.txMu.Unlock()
	return fn(context.WithValue(ctx, memTxKey{}, m))
}

func (m *Memory) PutProcess(ctx context.Context, p *ProcessDef) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	p.ID = m.ident(KindProcess, p.Key)
	m.procs[p.Key] = cp(p)
	m.touch(KindProcess)
	return nil
}
func (m *Memory) GetProcess(ctx context.Context, key string) (*ProcessDef, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.procs[key]; ok {
		return cp(p), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListProcesses(ctx context.Context) ([]*ProcessDef, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*ProcessDef
	for _, p := range m.procs {
		out = append(out, cp(p))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (m *Memory) PutVersion(ctx context.Context, v *Version) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.versions[v.ID] = cp(v)
	m.touch(KindVersion)
	return nil
}
func (m *Memory) GetVersion(ctx context.Context, id string) (*Version, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.versions[id]; ok {
		return cp(v), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListVersions(ctx context.Context, key string) ([]*Version, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Version
	for _, v := range m.versions {
		if key == "" || v.ProcessKey == key {
			out = append(out, cp(v))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].No > out[j].No })
	return out, nil
}

func (m *Memory) PutBindings(ctx context.Context, vid string, b []Binding) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.binds[vid] = cp(b)
	m.touch(KindBinding)
	return nil
}
func (m *Memory) GetBindings(ctx context.Context, vid string) ([]Binding, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	return cp(m.binds[vid]), nil
}

func (m *Memory) PutForm(ctx context.Context, f *Form) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	f.ID = m.ident(KindForm, f.Key)
	m.forms[f.Key] = cp(f)
	m.touch(KindForm)
	return nil
}
func (m *Memory) GetForm(ctx context.Context, key string) (*Form, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if f, ok := m.forms[key]; ok {
		return cp(f), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListForms(ctx context.Context) ([]*Form, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Form
	for _, f := range m.forms {
		out = append(out, cp(f))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (m *Memory) PutScreen(ctx context.Context, s *Screen) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	s.ID = m.ident(KindScreen, s.Key)
	m.screens[s.Key] = cp(s)
	return nil
}
func (m *Memory) GetScreen(ctx context.Context, key string) (*Screen, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.screens[key]; ok {
		return cp(s), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListScreens(ctx context.Context) ([]*Screen, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Screen
	for _, s := range m.screens {
		out = append(out, cp(s))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (m *Memory) PutCase(ctx context.Context, c *Case) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.cases[c.ID]; ok && old.Revision != c.Revision {
		return ErrStale
	}
	c.Revision++
	m.cases[c.ID] = cp(c)
	return nil
}
func (m *Memory) GetCase(ctx context.Context, id string) (*Case, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.cases[id]; ok {
		return cp(c), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListCases(ctx context.Context, key, vid string, limit int) ([]*Case, error) {
	return m.FindCases(ctx, CaseFilter{ProcessKey: key, VersionID: vid, Limit: limit})
}
func (m *Memory) FindCases(ctx context.Context, f CaseFilter) ([]*Case, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Case
	for _, c := range m.cases {
		if f.match(c) {
			out = append(out, cp(c))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}
func (m *Memory) NextCaseNumber(ctx context.Context, prefix string) (int, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq[prefix]++
	return m.seq[prefix], nil
}

func (m *Memory) PutWork(ctx context.Context, w *Work) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if was := m.work[w.ID]; was != nil && was.Extra != nil && was.Over() && !w.Over() { // no token guards it
		return ErrStale
	}
	m.work[w.ID] = cp(w)
	return nil
}
func (m *Memory) PutWorkDraft(ctx context.Context, id string, draft map[string]any, by, page string, at time.Time) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.work[id]
	if !ok || (w.Status != WorkOpen && w.Status != WorkClaimed) {
		return ErrNotFound
	}
	x := cp(w)
	x.Draft, x.DraftAt, x.DraftBy, x.DraftPage = draft, &at, by, page
	m.work[id] = cp(x)
	return nil
}
func (m *Memory) GetWork(ctx context.Context, id string) (*Work, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if w, ok := m.work[id]; ok {
		return cp(w), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListWork(ctx context.Context, f WorkFilter) ([]*Work, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Work
	for _, w := range m.work {
		if matchWork(w, f) {
			out = append(out, cp(w))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func matchWork(w *Work, f WorkFilter) bool {
	if f.CaseID != "" && w.CaseID != f.CaseID {
		return false
	}
	if len(f.CaseIDs) > 0 && !slices.Contains(f.CaseIDs, w.CaseID) {
		return false
	}
	if len(f.Status) > 0 {
		ok := false
		for _, s := range f.Status {
			ok = ok || w.Status == s
		}
		if !ok {
			return false
		}
	}
	if f.App != "" && w.App != f.App || f.Extra && w.Extra == nil {
		return false
	}
	if f.Held {
		return w.Assignee != "" && w.Assignee != f.Assignee && w.Role != "" && (slices.Contains(f.Roles, w.Role) || slices.Contains(f.Roles, "*"))
	}
	if f.Assignee == "" && len(f.Roles) == 0 {
		return true
	}
	if f.Assignee != "" && w.Assignee == f.Assignee {
		return true
	}
	if w.Assignee == "" {
		for _, r := range f.Roles {
			if r == w.Role || r == "*" {
				return true
			}
		}
	}
	return false
}

func (m *Memory) PutTimer(ctx context.Context, t *engine.Timer) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.timers[t.ID] = cp(t)
	return nil
}
func (m *Memory) DeleteTimersByToken(ctx context.Context, iid, tid string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, t := range m.timers {
		if t.InstanceID == iid && t.TokenID == tid {
			delete(m.timers, id)
		}
	}
	return nil
}
func (m *Memory) DueTimers(ctx context.Context, now time.Time, limit int) ([]*engine.Timer, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*engine.Timer
	for _, t := range m.timers {
		if !t.DueAt.After(now) {
			out = append(out, cp(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DueAt.Before(out[j].DueAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *Memory) ListTimers(ctx context.Context, iid string) ([]*engine.Timer, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*engine.Timer
	for _, t := range m.timers {
		if t.InstanceID == iid {
			out = append(out, cp(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DueAt.Before(out[j].DueAt) })
	return out, nil
}

func (m *Memory) DeleteTimer(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.timers, id)
	return nil
}

func (m *Memory) PutImport(ctx context.Context, j *ImportJob) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, x := range m.imports {
		if x.ID == j.ID {
			m.imports[i] = cp(j)
			return nil
		}
	}
	m.imports = append(m.imports, cp(j))
	return nil
}
func (m *Memory) ListImports(ctx context.Context) ([]*ImportJob, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	return cp(m.imports), nil
}

// ---------------------------------------------------------------- ops

type memOps struct {
	jobs      map[string]*JobRec
	incidents map[string]*IncidentRec
	events    []*EventRec
	subs      map[string][]Subscription
}

func (m *Memory) ops() *memOps {
	if m.o == nil {
		m.o = &memOps{jobs: map[string]*JobRec{}, incidents: map[string]*IncidentRec{}, subs: map[string][]Subscription{}}
	}
	return m.o
}

func (m *Memory) PutJob(ctx context.Context, j *JobRec) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ops().jobs[j.ID] = cp(j)
	return nil
}
func (m *Memory) GetJob(ctx context.Context, id string) (*JobRec, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if j, ok := m.ops().jobs[id]; ok {
		return cp(j), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) LeaseJobs(ctx context.Context, worker string, queues []string, now time.Time, lease time.Duration, limit int) ([]*JobRec, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*JobRec
	for _, j := range m.ops().jobs {
		if len(out) >= limit {
			break
		}
		free := j.Status == JobPending || (j.Status == JobRunning && j.LeaseUntil != nil && j.LeaseUntil.Before(now))
		if free && !j.NextRunAt.After(now) && inQueues(j.Queue, queues) {
			until := now.Add(lease)
			if j.Status == JobRunning {
				j.Taken++
			}
			j.Status, j.LeaseUntil, j.LeasedBy = JobRunning, &until, worker
			out = append(out, cp(j))
		}
	}
	return out, nil
}
func (m *Memory) DeleteJob(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.ops().jobs, id)
	return nil
}
func (m *Memory) DeleteJobsByToken(ctx context.Context, iid, tid string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, j := range m.ops().jobs {
		if j.InstanceID == iid && j.TokenID == tid {
			delete(m.ops().jobs, id)
		}
	}
	return nil
}
func (m *Memory) ListJobs(ctx context.Context, caseID string) ([]*JobRec, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*JobRec
	for _, j := range m.ops().jobs {
		if caseID == "" || j.CaseID == caseID {
			out = append(out, cp(j))
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt.Before(out[b].CreatedAt) })
	return out, nil
}

func (m *Memory) PutIncident(ctx context.Context, i *IncidentRec) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ops().incidents[i.ID] = cp(i)
	return nil
}
func (m *Memory) GetIncident(ctx context.Context, id string) (*IncidentRec, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if i, ok := m.ops().incidents[id]; ok {
		return cp(i), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListIncidents(ctx context.Context, st IncidentStatus, caseID string) ([]*IncidentRec, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*IncidentRec
	for _, i := range m.ops().incidents {
		if (st == "" || i.Status == st) && (caseID == "" || i.CaseID == caseID) {
			out = append(out, cp(i))
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt.After(out[b].CreatedAt) })
	return out, nil
}

func (m *Memory) AppendEvents(ctx context.Context, ev []EventRec) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	o := m.ops()
	for i := range ev {
		e := cp(ev[i])
		e.Seq = int64(len(o.events) + 1)
		o.events = append(o.events, &e)
	}
	return nil
}
func (m *Memory) ListEvents(ctx context.Context, caseID string, limit int) ([]*EventRec, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*EventRec
	for _, e := range m.ops().events {
		if caseID == "" || e.CaseID == caseID {
			out = append(out, cp(e))
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

func (m *Memory) ReplaceSubscriptions(ctx context.Context, caseID string, subs []Subscription) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(subs) == 0 {
		delete(m.ops().subs, caseID)
	} else {
		m.ops().subs[caseID] = cp(subs)
	}
	return nil
}
func (m *Memory) FindSubscriptions(ctx context.Context, kind, name string) ([]Subscription, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Subscription
	for _, l := range m.ops().subs {
		for _, s := range l {
			if s.Kind == kind && s.Name == name {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

// inQueues reports whether a job of queue q may be claimed (no filter = any).
func inQueues(q string, queues []string) bool {
	if len(queues) == 0 {
		return true
	}
	if q == "" {
		q = QueueIntegration
	}
	for _, x := range queues {
		if x == q {
			return true
		}
	}
	return false
}
