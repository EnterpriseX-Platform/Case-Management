package app

// The place the system runs in: its workloads in Kubernetes or k3s, their
// logs, the servers, and which version of the program each of them has. One
// cluster serves every organisation, so all of it is for the platform
// administrator only. It is off until whoever runs the cluster turns it on
// (docs/SERVICES.md, "The cluster on the platform page").

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
)

// ErrCluster: the cluster did not do or tell what was asked of it.
var ErrCluster = errors.New("cluster")

type runtimeState struct {
	kube    *kube.Client // nil: not turned on, or not set up
	watch   bool
	problem string

	mu      sync.Mutex
	readers map[string]int // logs being followed, by person
}

// UseCluster connects the service to a cluster (at the start, and in tests).
func (s *Service) UseCluster(c kube.Config) error {
	s.runtime.watch = c.Watch
	if !c.Watch {
		return nil
	}
	k, err := kube.New(c)
	if err != nil {
		s.runtime.problem = err.Error()
		return err
	}
	k.Mask, k.Now = kube.MaskEnv(), func() time.Time { return s.Now() }
	s.runtime.kube = k
	return nil
}

// mayRun: a person who looks after the whole platform, as themselves.
func (s *Service) mayRun(ctx context.Context, by Actor) error {
	if by.system || by.web || by.Preview || by.Outside || by.External() || !s.IsPlatformAdmin(ctx, by) {
		return ErrForbidden
	}
	return nil
}

func (s *Service) cluster(ctx context.Context, by Actor) (*kube.Client, error) {
	if err := s.mayRun(ctx, by); err != nil {
		return nil, err
	}
	if s.runtime.kube == nil {
		return nil, invalid("the cluster is not watched: %s", firstNonEmpty(s.runtime.problem, "set KUBE_WATCH=on"))
	}
	return s.runtime.kube, nil
}

// clusterErr says what went wrong in the terms of this service.
func clusterErr(err error) error {
	var f *kube.Failure
	switch {
	case err == nil:
		return nil
	case errors.Is(err, kube.ErrNotFound):
		return fmt.Errorf("%w: this is not in the cluster, or not a part of the system", store.ErrNotFound)
	case errors.Is(err, kube.ErrConflict):
		return conflict("something else changed this in the cluster meanwhile: look again")
	case errors.Is(err, kube.ErrInvalid):
		return invalid("%s", strings.TrimPrefix(err.Error(), kube.ErrInvalid.Error()+": "))
	case errors.Is(err, kube.ErrRefused) && errors.As(err, &f):
		return fmt.Errorf("%w: the account of the system may not do this in the cluster: %s", ErrCluster, f.Message)
	}
	return fmt.Errorf("%w: %v", ErrCluster, err)
}

// RuntimePage says whether the cluster is watched and how to turn it on.
type RuntimePage struct {
	Watch       bool          `json:"watch"`
	Actions     bool          `json:"actions"`
	OK          bool          `json:"ok"` // the cluster answered just now
	Problem     string        `json:"problem,omitempty"`
	Cluster     string        `json:"cluster,omitempty"` // its version
	Namespace   string        `json:"namespace,omitempty"`
	Selector    string        `json:"selector,omitempty"`
	MaxReplicas int           `json:"maxReplicas,omitempty"`
	Self        string        `json:"self,omitempty"` // the workload that answers, "deployment/cm-api"
	Database    int           `json:"database"`       // migrations the database has
	Program     int           `json:"program"`        // and those this program brings
	Steps       []RuntimeStep `json:"steps"`          // what is left to turn it on
}

type RuntimeStep struct {
	Code string `json:"code"` // rights | watch | labels | actions
	Text string `json:"text"`
	Do   string `json:"do,omitempty"` // to be typed by whoever runs the cluster
}

func (s *Service) Runtime(ctx context.Context, by Actor) (*RuntimePage, error) {
	if err := s.mayRun(ctx, by); err != nil {
		return nil, err
	}
	level, _ := s.schemaLevel(ctx)
	p := &RuntimePage{Watch: s.runtime.watch, Problem: s.runtime.problem, Database: level, Program: len(migrations.All()), Steps: []RuntimeStep{}}
	step := func(code, text, do string) {
		do = strings.ReplaceAll(do, "$ACCESS", `sed "s|__NAMESPACE__|<namespace>|g" deploy/k8s/runtime-access.yaml | kubectl -n <namespace> apply -f - -l case-management.io/access`)
		p.Steps = append(p.Steps, RuntimeStep{code, text, strings.ReplaceAll(do, "<namespace>", firstNonEmpty(p.Namespace, "<namespace>"))})
	}
	c, labelled := s.runtime.kube, false
	if c != nil {
		p.Actions, p.Namespace, p.Selector, p.MaxReplicas = c.Actions, c.Namespace, c.Selector, c.MaxReplicas
		var err error
		if labelled, err = c.Reachable(ctx); err != nil {
			p.Problem = clusterErr(err).Error()
		} else {
			p.OK = true
			p.Cluster, _ = c.Version(ctx)
			if kind, n := c.Self(ctx); n != "" {
				p.Self = kind + "/" + n
			}
		}
	}
	if !p.OK {
		step("rights", "Give the system an account that may look at its own namespace", "$ACCESS=read")
		step("watch", "Let the API use this account and turn watching on", `kubectl -n <namespace> patch deployment cm-api -p '{"spec":{"template":{"spec":{"serviceAccountName":"cm-runtime"}}}}' && kubectl -n <namespace> set env deployment/cm-api KUBE_WATCH=on`)
	}
	if !labelled {
		step("labels", "Mark what belongs to the system", "kubectl -n <namespace> label deployment cm-api cm-web "+kube.DefaultSelector)
	}
	if !p.Actions {
		step("actions", "To go back, restart and scale from here as well: let the account act, and turn it on", "$ACCESS=act && kubectl -n <namespace> set env deployment/cm-api KUBE_ACTIONS=on")
	}
	return p, nil
}

// schemaLevel is how many migrations the database has. A database in memory
// has those of the program.
func (s *Service) schemaLevel(ctx context.Context) (int, error) {
	n := len(migrations.All())
	db, ok := s.S.(store.SchemaLevel)
	if !ok {
		return n, nil
	}
	have, err := db.SchemaLevel(ctx)
	return max(n, have), err
}

type RuntimeWorkloads struct {
	At      time.Time       `json:"at"`
	Metrics kube.Known      `json:"metrics"`
	Items   []kube.Workload `json:"items"`
}

func (s *Service) RuntimeWorkloads(ctx context.Context, by Actor) (*RuntimeWorkloads, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	ws, m, err := c.Recent(ctx)
	return &RuntimeWorkloads{s.Now(), m, ws}, clusterErr(err)
}

type RuntimeWorkload struct {
	*kube.Workload
	At      time.Time    `json:"at"`
	Metrics kube.Known   `json:"metrics"`
	Events  []kube.Event `json:"events"`
}

func (s *Service) RuntimeWorkload(ctx context.Context, by Actor, kind, name string) (*RuntimeWorkload, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	w, m, err := c.Workload(ctx, kind, name)
	if err != nil {
		return nil, clusterErr(err)
	}
	es, err := c.Events(ctx, []kube.Workload{*w})
	return &RuntimeWorkload{w, s.Now(), m, es}, clusterErr(err)
}

func (s *Service) RuntimeEvents(ctx context.Context, by Actor) ([]kube.Event, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	ws, _, err := c.Recent(ctx)
	if err != nil {
		return nil, clusterErr(err)
	}
	es, err := c.Events(ctx, ws)
	return es, clusterErr(err)
}

func (s *Service) RuntimeNodes(ctx context.Context, by Actor) (*kube.Nodes, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	ns, err := c.Nodes(ctx)
	return ns, clusterErr(err)
}

func (s *Service) RuntimeCompare(ctx context.Context, by Actor, name string, a, b int64) ([]kube.Change, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	ch, err := c.Compare(ctx, name, a, b)
	return ch, clusterErr(err)
}

// ---- logs

// opened writes down who opened which log. Reading on within ten minutes is
// the same visit; what cannot be recorded is not shown. What was searched for
// is left out: it may be the name of a person.
func (s *Service) opened(ctx context.Context, by Actor, p *kube.LogPage, q kube.LogQuery) error {
	key := strings.Join([]string{"podlog", by.ID, p.Pod, p.Container, fmt.Sprint(q.Previous)}, "|")
	ok, undo := s.seen.first(key, s.Now(), 10*time.Minute)
	if !ok {
		return nil
	}
	err := s.audit(ctx, by, "runtime.log", "runtime", p.Workload, map[string]any{"pod": p.Pod, "container": p.Container, "previous": q.Previous, "searched": q.Search != ""})
	if err != nil {
		undo()
	}
	return err
}

func (s *Service) RuntimeLog(ctx context.Context, by Actor, q kube.LogQuery) (*kube.LogPage, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	p, err := c.Logs(ctx, q)
	if err != nil {
		return nil, clusterErr(err)
	}
	return p, s.opened(ctx, by, p, q)
}

const (
	mostReaders = 8 // of all people: each holds a connection to the cluster
	mineAtOnce  = 2
)

// FollowRuntimeLog sends what is written to a log for a few minutes. start is
// called when everything is allowed and the lines are about to come.
func (s *Service) FollowRuntimeLog(ctx context.Context, by Actor, q kube.LogQuery, start func(), line func(kube.LogLine) error) (string, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return "", err
	}
	first := q
	first.Lines, first.Search, first.Previous = 1, "", false
	p, err := c.Logs(ctx, first)
	if err != nil {
		return "", clusterErr(err)
	}
	if err := s.reading(by.ID, 1); err != nil {
		return "", err
	}
	defer s.reading(by.ID, -1)
	if err := s.opened(ctx, by, p, q); err != nil {
		return "", err
	}
	start()
	why, err := c.Follow(ctx, q, line)
	return why, clusterErr(err)
}

func (s *Service) reading(who string, n int) error {
	r := &s.runtime
	r.mu.Lock()
	defer r.mu.Unlock()
	all := 0
	for _, x := range r.readers {
		all += x
	}
	if n > 0 && (all >= mostReaders || r.readers[who] >= mineAtOnce) {
		return conflict("too many logs are being followed: close one first")
	}
	if r.readers == nil {
		r.readers = map[string]int{}
	}
	if r.readers[who] += n; r.readers[who] <= 0 {
		delete(r.readers, who)
	}
	return nil
}
