package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
)

// Every start in a cluster leaves a note of which version it was and how many
// migrations it brings. An older version starts on a newer database without a
// word (Postgres.Migrate adds what is missing and never looks at what it does
// not know), so this note is the only way to tell before going back.

const (
	startKind = "runtimestart"
	mostNotes = 200
)

// startNote is kept per ReplicaSet, which is one version of one deployment.
type startNote struct {
	Set   string    `json:"set"`
	Pod   string    `json:"pod"`
	Mode  string    `json:"mode"`
	Image string    `json:"image,omitempty"` // known only where the cluster is watched
	Level int       `json:"level"`           // migrations the program brings
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
}

// podName is <deployment>-<hash>-<five letters>, in the letters Kubernetes
// makes names of; anything else is no pod of a deployment.
var podName = regexp.MustCompile(`^(.+-[bcdfghjklmnpqrstvwxz2456789]{5,10})-[bcdfghjklmnpqrstvwxz2456789]{5}$`)

// StartRuntime notes the start and begins to watch the cluster, when this is
// turned on. Nothing here keeps the system from starting.
func (s *Service) StartRuntime(ctx context.Context, mode string) {
	conf := kube.FromEnv()
	if err := s.UseCluster(conf); err != nil {
		slog.Warn("the cluster cannot be watched", "err", err)
	}
	go func() {
		if err := s.NoteStart(ctx, conf.Pod, mode); err != nil {
			slog.Warn("the start of this version could not be noted", "err", err)
		}
	}()
	if s.runtime.kube == nil || mode == "identity" {
		return
	}
	slog.Info("the cluster is watched", "namespace", s.runtime.kube.Namespace, "selector", s.runtime.kube.Selector, "actions", s.runtime.kube.Actions)
	go func() {
		watch := func(ctx context.Context) {
			t := time.NewTicker(time.Minute)
			defer t.Stop()
			for {
				if _, err := s.RunRuntimeWatch(ctx); err != nil && ctx.Err() == nil {
					slog.Warn("the cluster could not be read", "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}
		l, ok := s.S.(store.Leader)
		for ok && ctx.Err() == nil { // one replica is enough
			if err := l.Lead(ctx, "runtime", watch); err != nil && ctx.Err() == nil {
				time.Sleep(3 * time.Second)
			}
		}
	}()
}

// NoteStart keeps the note of this version. pod is "" outside a cluster.
func (s *Service) NoteStart(ctx context.Context, pod, mode string) error {
	m := podName.FindStringSubmatch(pod)
	if m == nil {
		return nil
	}
	n := startNote{Set: m[1], Pod: pod, Mode: mode, Level: len(migrations.All()), First: s.Now(), Last: s.Now()}
	if c := s.runtime.kube; c != nil {
		n.Image = c.ImageOf(ctx, pod)
	}
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, startKind); err != nil {
			return err
		}
		var was startNote
		if err := s.S.GetDoc(ctx, startKind, n.Set, &was); err == nil {
			n.First = was.First
		} else if !isNotFound(err) {
			return err
		}
		if err := s.S.PutDoc(ctx, startKind, n.Set, n); err != nil {
			return err
		}
		all, err := s.startNotes(ctx)
		if err != nil {
			return err
		}
		for _, x := range all[min(len(all), mostNotes):] {
			if err := s.S.DeleteDoc(ctx, startKind, x.Set); err != nil {
				return err
			}
		}
		return nil
	})
}

// startNotes lists them, the latest start first.
func (s *Service) startNotes(ctx context.Context) ([]startNote, error) {
	raw, err := s.S.ListDocs(ctx, startKind, "")
	if err != nil {
		return nil, err
	}
	var out []startNote
	for _, b := range raw {
		var n startNote
		if json.Unmarshal(b, &n) == nil {
			out = append(out, n)
		}
	}
	slices.SortStableFunc(out, func(a, b startNote) int { return b.Last.Compare(a.Last) })
	return out, nil
}

// ---- alerts

// RunRuntimeWatch writes a line into the event log of the home organisation
// for everything that is wrong in the cluster, each minute it lasts. Alert
// rules, Explore and dashboards work on those lines like on any other.
func (s *Service) RunRuntimeWatch(ctx context.Context) (int, error) {
	c := s.runtime.kube
	if c == nil {
		return 0, nil
	}
	ws, _, err := c.Workloads(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, w := range ws {
		for _, p := range w.Problems {
			level := "error"
			if p.Code == "memory" || p.Code == "restarting" {
				level = "warn"
			}
			s.writeLog(ctx, "runtime."+p.Code, w.Name+": "+p.Text, map[string]any{"level": level, "workload": w.Name, "pod": p.Pod, "value": p.Value, "ready": w.Ready, "wanted": w.Wanted})
			n++
		}
	}
	return n, nil
}

// runtimeRules are ready to use; people change them like their own.
var runtimeRules = []store.AlertRule{
	{ID: "runtime-not-ready", Name: "A service has not enough ready copies", For: "5m", Query: "runtime.not_ready"},
	{ID: "runtime-stuck", Name: "A new version does not get ready", For: "0s", Query: "runtime.stuck"},
	{ID: "runtime-restarting", Name: "A service restarts again and again", For: "0s", Query: "runtime.restarting"},
	{ID: "runtime-memory", Name: "The memory of a service is nearly used up", For: "10m", Query: "runtime.memory"},
}

// RuntimeAlerts says which of the ready rules the home organisation has.
func (s *Service) RuntimeAlerts(ctx context.Context, by Actor) (map[string]bool, error) {
	if err := s.mayRun(ctx, by); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, r := range runtimeRules {
		out[r.ID] = slices.ContainsFunc(s.observability(ctx).AlertRules, func(x store.AlertRule) bool { return x.ID == r.ID })
	}
	return out, nil
}

// AddRuntimeAlerts adds those that are missing to the alert rules. Whom they
// tell is chosen there.
func (s *Service) AddRuntimeAlerts(ctx context.Context, by Actor) (map[string]bool, error) {
	if _, err := s.cluster(ctx, by); err != nil {
		return nil, err
	}
	if !contains(s.logLabels(ctx), "event") {
		return nil, invalid("the event log needs the label event: add it under Data sources")
	}
	have, err := s.RuntimeAlerts(ctx, by)
	if err != nil {
		return nil, err
	}
	var add []store.AlertRule
	var ids []string
	for _, r := range runtimeRules {
		if have[r.ID] {
			continue
		}
		r.Query = `sum by (workload) (count_over_time({event="` + r.Query + `"} | json [90s]))`
		// a rule looks back ten times as far as it is worked out often: at 20
		// seconds the all-clear comes within five minutes of the last line
		r.Reduce, r.Op, r.Threshold, r.Every, r.NoData, r.Message = "last", ">", 0, "20s", "ok", r.Name+": {{ .Labels.workload }}"
		add, ids = append(add, r), append(ids, r.ID)
	}
	if len(add) == 0 {
		return have, nil
	}
	err = s.updateObservability(ctx, by, "alert.save", strings.Join(ids, ","), map[string]any{"count": len(add)}, func(o *store.Observability) { o.AlertRules = append(o.AlertRules, add...) })
	if err != nil {
		return nil, err
	}
	return s.RuntimeAlerts(ctx, by)
}
