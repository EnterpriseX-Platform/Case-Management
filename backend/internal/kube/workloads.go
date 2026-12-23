package kube

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	Deployment  = "deployment"
	StatefulSet = "statefulset"
)

// Workload is one part of the system: a service with its copies (pods).
type Workload struct {
	Kind       string      `json:"kind"` // deployment | statefulset
	Name       string      `json:"name"`
	Images     []Image     `json:"images"`
	Revision   int64       `json:"revision,omitempty"`
	Cause      string      `json:"cause,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
	Wanted     int32       `json:"wanted"`
	Ready      int32       `json:"ready"`
	Updated    int32       `json:"updated"`
	Available  int32       `json:"available"`
	Rollout    Rollout     `json:"rollout"`
	Conditions []Condition `json:"conditions"`
	Restarts   int         `json:"restarts"`
	Autoscaled *Autoscale  `json:"autoscaled,omitempty"`
	Pods       []Pod       `json:"pods"`
	Problems   []Problem   `json:"problems"`
	// ActionsOff says why nothing can be done to it from here ("" = it can).
	ActionsOff string `json:"actionsOff,omitempty"`
	Single     bool   `json:"single,omitempty"` // keeps data of its own: one copy only

	raw  workload
	sets []replicaSet
}

// Image is a program in its version. The name in front may tell the registry.
type Image struct {
	Container string `json:"container"`
	Name      string `json:"name"`
	Tag       string `json:"tag"`
}

// Rollout is how far the newest version got.
type Rollout struct {
	State string     `json:"state"` // done | progressing | stuck | paused
	Text  string     `json:"text"`
	Since *time.Time `json:"since,omitempty"`
	Old   int32      `json:"old,omitempty"` // copies of an earlier version that still run
}

type Condition struct {
	Code   string     `json:"code"`
	OK     bool       `json:"ok"`
	Text   string     `json:"text"`
	Detail string     `json:"detail,omitempty"` // in the words of Kubernetes
	Since  *time.Time `json:"since,omitempty"`
}

type Autoscale struct {
	Min int32 `json:"min"`
	Max int32 `json:"max"`
}

type Pod struct {
	Name       string         `json:"name"`
	Phase      string         `json:"phase"` // Pending | Running | Succeeded | Failed | Unknown | Ending
	Reason     string         `json:"reason,omitempty"`
	Ready      bool           `json:"ready"`
	Revision   int64          `json:"revision,omitempty"`
	Node       string         `json:"node,omitempty"`
	StartedAt  *time.Time     `json:"startedAt,omitempty"`
	Restarts   int            `json:"restarts"`
	Self       bool           `json:"self,omitempty"` // it gave this answer
	Containers []PodContainer `json:"containers"`
}

type PodContainer struct {
	Name     string     `json:"name"`
	Tag      string     `json:"tag"`
	State    string     `json:"state"` // running | waiting | ended
	Reason   string     `json:"reason,omitempty"`
	Since    *time.Time `json:"since,omitempty"`
	Restarts int        `json:"restarts"`
	LastEnd  *End       `json:"lastEnd,omitempty"`
	Use      *Use       `json:"use,omitempty"` // nil: not measured
	CPULimit int64      `json:"cpuLimit,omitempty"`
	MemLimit int64      `json:"memLimit,omitempty"`
}

// End is how a container ended the last time, such as OOMKilled.
type End struct {
	Reason string     `json:"reason"`
	Code   int        `json:"code"`
	At     *time.Time `json:"at,omitempty"`
}

// Use is what is used now: thousandths of a processor, and bytes.
type Use struct {
	CPU    int64 `json:"cpu"`
	Memory int64 `json:"memory"`
}

// Known says whether something could be read, and why not.
type Known struct {
	OK  bool   `json:"ok"`
	Why string `json:"why,omitempty"` // missing | refused | error
}

func known(err error) Known {
	var f *Failure
	switch {
	case err == nil:
		return Known{OK: true}
	case errors.Is(err, ErrRefused):
		return Known{Why: "refused"}
	case errors.Is(err, ErrNotFound), errors.As(err, &f) && f.Code == http.StatusServiceUnavailable: // not installed, or not up
		return Known{Why: "missing"}
	}
	return Known{Why: "error"}
}

func sorted[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func splitImage(ref string) (name, tag string) {
	name, digest, _ := strings.Cut(ref, "@")
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		return name[:i], name[i+1:]
	}
	return name, or(digest, "latest")
}

func images(cs []container) []Image {
	out := make([]Image, 0, len(cs))
	for _, c := range cs {
		n, t := splitImage(c.Image)
		out = append(out, Image{Container: c.Name, Name: n, Tag: t})
	}
	return out
}

// atOnce runs questions beside each other: a slow cluster lets the page wait
// once and not for each of them.
func atOnce(fs ...func()) {
	var wg sync.WaitGroup
	for _, f := range fs {
		wg.Go(f)
	}
	wg.Wait()
}

// look is one reading of all workloads that several people get.
type look struct {
	done chan struct{}
	at   time.Time
	ws   []Workload
	m    Known
	err  error
}

const (
	lookAge  = 2 * time.Second // younger than the page asks again
	lookTime = 20 * time.Second
)

// Recent is Workloads for pages that ask again and again: whoever comes while
// the cluster is being asked, or a moment later, gets the same answer, so many
// people looking cost the cluster as much as one. The answer is only to be read.
func (c *Client) Recent(ctx context.Context) ([]Workload, Known, error) {
	c.mu.Lock()
	l := c.last
	if l == nil || time.Since(l.at) > lookAge && closed(l.done) {
		l = &look{done: make(chan struct{}), at: time.Now()}
		c.last = l
		go func() {
			defer close(l.done)
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lookTime) // who asked first may leave
			defer cancel()
			l.ws, l.m, l.err = c.Workloads(ctx)
		}()
	}
	c.mu.Unlock()
	select {
	case <-l.done:
		return l.ws, l.m, l.err
	case <-ctx.Done():
		return nil, Known{}, fmt.Errorf("the cluster does not answer: %w", ctx.Err())
	}
}

func closed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// forget what was read: it was just changed.
func (c *Client) forget() { c.mu.Lock(); c.last = nil; c.mu.Unlock() }

// where is the address of the lists of a kind of workload.
func (c *Client) where(kind string) (string, error) {
	switch kind {
	case Deployment:
		return c.ns("apps/v1", "deployments"), nil
	case StatefulSet:
		return c.ns("apps/v1", "statefulsets"), nil
	}
	return "", fmt.Errorf("%w: no such kind", ErrNotFound)
}

// Workloads lists everything that carries the label, with its pods.
func (c *Client) Workloads(ctx context.Context) ([]Workload, Known, error) {
	var ds, ss []workload
	var use map[string]map[string]Use
	var measured Known
	var scalers map[string]Autoscale
	var noD, noS error
	atOnce(func() { ds, noD = list[workload](ctx, c, c.ns("apps/v1", "deployments"), selectBy(c.Selector, "")) },
		func() { ss, noS = list[workload](ctx, c, c.ns("apps/v1", "statefulsets"), selectBy(c.Selector, "")) },
		func() { use, measured = c.podUse(ctx) }, func() { scalers = c.scalers(ctx) })
	if errors.Is(noS, ErrRefused) {
		noS = nil
	}
	if err := cmp.Or(noD, noS); err != nil {
		return nil, Known{}, err
	}
	out := make([]Workload, len(ds)+len(ss))
	errs := make([]error, len(out))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range out {
		kind, raw := Deployment, workload{}
		if i < len(ds) {
			raw = ds[i]
		} else {
			kind, raw = StatefulSet, ss[i-len(ds)]
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			out[i], errs[i] = c.fill(ctx, kind, raw, use, scalers)
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, Known{}, err
	}
	slices.SortFunc(out, func(a, b Workload) int { return cmp.Compare(a.Name, b.Name) })
	return out, measured, nil
}

// raw finds one workload by name. The cluster itself applies the selector, so
// one without the label is not found, whatever its name.
func (c *Client) raw(ctx context.Context, kind, n string) (workload, error) {
	path, err := c.where(kind)
	if err != nil {
		return workload{}, err
	}
	if n, err = name(n); err != nil {
		return workload{}, err
	}
	ws, err := list[workload](ctx, c, path, selectBy(c.Selector, "metadata.name="+n))
	if err != nil {
		return workload{}, err
	}
	for _, w := range ws {
		if w.Metadata.Name == n {
			return w, nil
		}
	}
	return workload{}, fmt.Errorf("%w: %s", ErrNotFound, n)
}

// Workload is one of them.
func (c *Client) Workload(ctx context.Context, kind, n string) (*Workload, Known, error) {
	raw, err := c.raw(ctx, kind, n)
	if err != nil {
		return nil, Known{}, err
	}
	var use map[string]map[string]Use
	var measured Known
	var scalers map[string]Autoscale
	atOnce(func() { use, measured = c.podUse(ctx) }, func() { scalers = c.scalers(ctx) })
	w, err := c.fill(ctx, kind, raw, use, scalers)
	return &w, measured, err
}

func (c *Client) fill(ctx context.Context, kind string, raw workload, use map[string]map[string]Use, scalers map[string]Autoscale) (Workload, error) {
	m, st := raw.Metadata, raw.Status
	w := Workload{Kind: kind, Name: m.Name, Images: images(raw.Spec.Template.Spec.Containers), Revision: m.revision(), Cause: c.Mask(m.Annotations[causeKey]),
		CreatedAt: m.CreationTimestamp, Wanted: raw.wanted(), Ready: st.ReadyReplicas, Updated: st.UpdatedReplicas, Available: st.AvailableReplicas,
		Conditions: []Condition{}, Pods: []Pod{}, Problems: []Problem{}, Single: raw.holdsData(), raw: raw}
	if a, ok := scalers[kind+"/"+m.Name]; ok {
		w.Autoscaled = &a
	}
	if strings.EqualFold(m.Labels[ActionsLabel], "off") {
		w.ActionsOff = "This workload is marked for looking only."
	}
	for _, x := range st.Conditions {
		w.Conditions = append(w.Conditions, c.words(x))
	}
	w.Rollout = rollout(kind, raw)
	sel := raw.Spec.Selector.String()
	if sel == "" { // would mean every pod of the namespace
		return w, nil
	}
	mine := map[string]int64{m.UID: w.Revision}
	var ps []pod
	var noSets, noPods error
	atOnce(func() {
		if kind == Deployment {
			w.sets, noSets = c.setsOf(ctx, raw)
		}
	}, func() { ps, noPods = list[pod](ctx, c, c.ns("", "pods"), selectBy(sel, "")) })
	if err := cmp.Or(noSets, noPods); err != nil {
		return w, err
	}
	for _, r := range w.sets {
		mine[r.Metadata.UID] = r.Metadata.revision()
	}
	if kind == Deployment {
		w.Cause = c.causes(w.sets)[w.Revision]
	}
	for _, p := range ps {
		_, uid := p.Metadata.owner("ReplicaSet")
		if kind == StatefulSet {
			_, uid = p.Metadata.owner("StatefulSet")
		}
		rev, ok := mine[uid]
		if !ok || uid == "" { // a job or a pod of somebody else with the same labels
			continue
		}
		x := c.podOf(p, use[p.Metadata.Name])
		x.Revision = rev
		w.Restarts += x.Restarts
		w.Pods = append(w.Pods, x)
	}
	slices.SortFunc(w.Pods, func(a, b Pod) int { return cmp.Compare(a.Name, b.Name) })
	w.Problems = c.problems(&w)
	return w, nil
}

// setsOf are the versions of a deployment that the cluster still keeps.
func (c *Client) setsOf(ctx context.Context, d workload) ([]replicaSet, error) {
	sel := d.Spec.Selector.String()
	if sel == "" {
		return nil, nil
	}
	all, err := list[replicaSet](ctx, c, c.ns("apps/v1", "replicasets"), selectBy(sel, ""))
	if err != nil {
		return nil, err
	}
	var out []replicaSet
	for _, r := range all {
		if _, uid := r.Metadata.owner("Deployment"); uid != "" && uid == d.Metadata.UID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (c *Client) podOf(p pod, use map[string]Use) Pod {
	x := Pod{Name: p.Metadata.Name, Phase: or(p.Status.Phase, "Unknown"), Reason: p.Status.Reason, Node: p.Spec.NodeName, StartedAt: p.Status.StartTime,
		Self: c.Pod != "" && p.Metadata.Name == c.Pod, Containers: []PodContainer{}}
	if p.Metadata.DeletionTimestamp != nil {
		x.Phase = "Ending"
	}
	for _, d := range p.Status.Conditions {
		if d.Type == "Ready" {
			x.Ready = d.Status == "True"
		}
		if d.Type == "PodScheduled" && d.Status == "False" && x.Reason == "" {
			x.Reason = d.Reason // Unschedulable: no server has room
		}
	}
	status := map[string]containerStatus{}
	for _, s := range p.Status.ContainerStatuses {
		status[s.Name] = s
	}
	for _, k := range p.Spec.Containers {
		s := status[k.Name]
		_, tag := splitImage(k.Image)
		y := PodContainer{Name: k.Name, Tag: tag, State: "waiting", Restarts: s.RestartCount, CPULimit: k.Resources.Limits["cpu"].milli(), MemLimit: k.Resources.Limits["memory"].bytes()}
		switch {
		case s.State.Running != nil:
			y.State, y.Since = "running", s.State.Running.StartedAt
		case s.State.Terminated != nil:
			y.State, y.Reason, y.Since = "ended", s.State.Terminated.Reason, s.State.Terminated.FinishedAt
		case s.State.Waiting != nil:
			y.Reason = s.State.Waiting.Reason
		}
		if e := s.LastState.Terminated; e != nil { // its message may be the end of the log: left out
			y.LastEnd = &End{Reason: or(e.Reason, "Error"), Code: e.ExitCode, At: e.FinishedAt}
		}
		if u, ok := use[k.Name]; ok {
			y.Use = &u
		}
		x.Restarts += s.RestartCount
		x.Containers = append(x.Containers, y)
	}
	return x
}

func (c *Client) words(x condition) Condition {
	out := Condition{Code: x.Type, OK: x.Status == "True", Text: x.Type, Detail: c.Mask(x.Message), Since: x.LastTransitionTime}
	switch x.Type {
	case "Available":
		out.Text = "Enough copies are ready"
		if !out.OK {
			out.Text = "Not enough copies are ready"
		}
	case "Progressing":
		switch {
		case x.Reason == "ProgressDeadlineExceeded":
			out.Code, out.OK, out.Text = "Stuck", false, "The new version does not get ready"
		case x.Reason == "NewReplicaSetAvailable":
			out.Code, out.Text = "InPlace", "The newest version is in place"
		case x.Reason == "DeploymentPaused":
			out.Code, out.Text = "Paused", "Changes are on hold"
		default:
			out.Text = "The newest version is being put in place"
		}
	case "ReplicaFailure":
		out.OK, out.Text = !out.OK, "The cluster cannot start more copies"
	}
	return out
}

// rollout reads the state like "kubectl rollout status".
func rollout(kind string, w workload) Rollout {
	st, want := w.Status, w.wanted()
	old := max(st.Replicas-st.UpdatedReplicas, 0)
	var since *time.Time
	for _, x := range st.Conditions {
		if x.Type != "Progressing" {
			continue
		}
		since = x.LastUpdateTime
		if x.Reason == "ProgressDeadlineExceeded" && st.ObservedGeneration >= w.Metadata.Generation {
			return Rollout{"stuck", "The new version does not get ready", x.LastTransitionTime, old}
		}
	}
	switch {
	case w.Spec.Paused:
		return Rollout{"paused", "Changes are on hold", since, old}
	case st.ObservedGeneration < w.Metadata.Generation:
		return Rollout{"progressing", "The cluster has not started with the change yet", since, old}
	case st.UpdatedReplicas < want:
		return Rollout{"progressing", fmt.Sprintf("%d of %d copies have the newest version", st.UpdatedReplicas, want), since, old}
	case old > 0 && kind == Deployment:
		return Rollout{"progressing", "Copies of the earlier version are ending", since, old}
	case max(st.AvailableReplicas, st.ReadyReplicas) < want:
		return Rollout{"progressing", fmt.Sprintf("%d of %d copies are ready", st.ReadyReplicas, want), since, old}
	}
	return Rollout{"done", "The newest version is in place", since, old}
}

// scalers are the workloads whose number of copies the cluster sets itself.
// Not allowed to look: nothing is said about it.
func (c *Client) scalers(ctx context.Context) map[string]Autoscale {
	type hpa struct {
		Spec struct {
			ScaleTargetRef           struct{ Kind, Name string }
			MinReplicas, MaxReplicas int32
		}
	}
	hs, err := list[hpa](ctx, c, c.ns("autoscaling/v2", "horizontalpodautoscalers"), nil)
	if err != nil {
		return nil
	}
	out := map[string]Autoscale{}
	for _, h := range hs {
		out[strings.ToLower(h.Spec.ScaleTargetRef.Kind)+"/"+h.Spec.ScaleTargetRef.Name] = Autoscale{max(h.Spec.MinReplicas, 1), h.Spec.MaxReplicas}
	}
	return out
}

// podUse is pod -> container -> use, from the metrics server (k3s brings one).
func (c *Client) podUse(ctx context.Context) (map[string]map[string]Use, Known) {
	type m struct {
		Metadata   object
		Containers []struct {
			Name  string
			Usage map[string]quantity
		}
	}
	ms, err := list[m](ctx, c, c.ns("metrics.k8s.io/v1beta1", "pods"), nil)
	if err != nil {
		return nil, known(err)
	}
	out := map[string]map[string]Use{}
	for _, x := range ms {
		u := map[string]Use{}
		for _, k := range x.Containers {
			u[k.Name] = Use{k.Usage["cpu"].milli(), k.Usage["memory"].bytes()}
		}
		out[x.Metadata.Name] = u
	}
	return out, Known{OK: true}
}

// Self is the workload this program runs in; "" outside a cluster, or when it
// does not carry the label.
func (c *Client) Self(ctx context.Context) (kind, n string) {
	if c.Pod == "" {
		return "", ""
	}
	p, err := c.podBy(ctx, c.Pod)
	if err != nil {
		return "", ""
	}
	return p.kind, p.workload
}

// ownPod is a pod that belongs to a workload with the label.
type ownPod struct {
	pod
	kind, workload, set string
}

// podBy finds a pod and follows its owners up to a workload with the label:
// the way is walked anew each time, a name alone opens nothing.
func (c *Client) podBy(ctx context.Context, n string) (*ownPod, error) {
	n, err := name(n)
	if err != nil {
		return nil, err
	}
	p := &ownPod{}
	if err := c.call(ctx, http.MethodGet, c.ns("", "pods")+"/"+n, nil, nil, "", &p.pod); err != nil {
		return nil, err
	}
	gone := fmt.Errorf("%w: %s", ErrNotFound, n)
	if set, uid := p.Metadata.owner("StatefulSet"); set != "" {
		w, err := c.raw(ctx, StatefulSet, set)
		if err != nil || w.Metadata.UID != uid {
			return nil, gone
		}
		p.kind, p.workload = StatefulSet, set
		return p, nil
	}
	set, uid := p.Metadata.owner("ReplicaSet")
	if set, err = name(set); err != nil {
		return nil, gone
	}
	var r replicaSet
	if err := c.call(ctx, http.MethodGet, c.ns("apps/v1", "replicasets")+"/"+set, nil, nil, "", &r); err != nil {
		return nil, err
	}
	d, duid := r.Metadata.owner("Deployment")
	if r.Metadata.UID != uid || d == "" {
		return nil, gone
	}
	w, err := c.raw(ctx, Deployment, d)
	if err != nil || w.Metadata.UID != duid {
		return nil, gone
	}
	p.kind, p.workload, p.set = Deployment, d, set
	return p, nil
}

// RevisionsOf are the revisions of a workload that was read before.
func (c *Client) RevisionsOf(w *Workload) []Revision { return c.revisions(w.raw, w.sets) }

// ImageOf is the program of a pod of the system as it was asked for.
func (c *Client) ImageOf(ctx context.Context, n string) string {
	p, err := c.podBy(ctx, n)
	if err != nil || len(p.Spec.Containers) == 0 {
		return ""
	}
	return p.Spec.Containers[0].Image
}
