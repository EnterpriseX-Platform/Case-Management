package kube

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

// Node is a server of the cluster.
type Node struct {
	Name      string     `json:"name"`
	Roles     []string   `json:"roles"`
	Ready     bool       `json:"ready"`
	Since     *time.Time `json:"since,omitempty"` // of being ready or not
	Cordoned  bool       `json:"cordoned,omitempty"`
	Pressure  []string   `json:"pressure"` // memory | disk | processes | network
	Version   string     `json:"version"`
	System    string     `json:"system,omitempty"`
	CPU       int64      `json:"cpu"` // what pods may use: thousandths of a processor
	Memory    int64      `json:"memory"`
	Use       *Use       `json:"use,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

// Nodes is what is known of the servers. An account of one namespace may not
// look at them, which is said and is no error.
type Nodes struct {
	Known   Known  `json:"known"`
	Metrics Known  `json:"metrics"`
	Items   []Node `json:"items"`
}

var pressures = map[string]string{"MemoryPressure": "memory", "DiskPressure": "disk", "PIDPressure": "processes", "NetworkUnavailable": "network"}

func (c *Client) Nodes(ctx context.Context) (*Nodes, error) {
	type node struct {
		Metadata object
		Spec     struct{ Unschedulable bool }
		Status   struct {
			Allocatable map[string]quantity
			Conditions  []condition
			NodeInfo    struct{ KubeletVersion, OSImage string }
		}
	}
	out := &Nodes{Items: []Node{}}
	ns, err := list[node](ctx, c, "/api/v1/nodes", nil)
	if out.Known = known(err); out.Known.Why == "error" {
		return nil, err
	} else if err != nil {
		return out, nil
	}
	type m struct {
		Metadata object
		Usage    map[string]quantity
	}
	ms, err := list[m](ctx, c, "/apis/metrics.k8s.io/v1beta1/nodes", nil)
	out.Metrics = known(err)
	use := map[string]Use{}
	for _, x := range ms {
		use[x.Metadata.Name] = Use{x.Usage["cpu"].milli(), x.Usage["memory"].bytes()}
	}
	for _, n := range ns {
		x := Node{Name: n.Metadata.Name, Roles: []string{}, Pressure: []string{}, Cordoned: n.Spec.Unschedulable, Version: n.Status.NodeInfo.KubeletVersion, System: n.Status.NodeInfo.OSImage,
			CPU: n.Status.Allocatable["cpu"].milli(), Memory: n.Status.Allocatable["memory"].bytes(), CreatedAt: n.Metadata.CreationTimestamp}
		for _, k := range sorted(n.Metadata.Labels) {
			if r, ok := strings.CutPrefix(k, "node-role.kubernetes.io/"); ok && r != "" {
				x.Roles = append(x.Roles, r)
			}
		}
		for _, d := range n.Status.Conditions {
			if d.Type == "Ready" {
				x.Ready, x.Since = d.Status == "True", d.LastTransitionTime
			} else if p := pressures[d.Type]; p != "" && d.Status == "True" {
				x.Pressure = append(x.Pressure, p)
			}
		}
		if u, ok := use[x.Name]; ok {
			x.Use = &u
		}
		out.Items = append(out.Items, x)
	}
	slices.SortFunc(out.Items, func(a, b Node) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

// Event is something the cluster noted about one of the workloads.
type Event struct {
	At      time.Time `json:"at"`
	Warning bool      `json:"warning"`
	Reason  string    `json:"reason"`
	Text    string    `json:"text"`
	About   string    `json:"about"` // Pod/cm-api-…
	On      string    `json:"workload"`
	Count   int       `json:"count"`
}

// quiet are normal events of every start, which say nothing.
var quiet = map[string]bool{"Pulling": true, "Pulled": true, "Created": true, "Started": true, "Scheduled": true, "SuccessfulCreate": true, "SuccessfulDelete": true}

const mostEvents = 100

// Events of the workloads, the newest first. The cluster keeps them an hour.
func (c *Client) Events(ctx context.Context, ws []Workload) ([]Event, error) {
	type event struct {
		Metadata                 object
		InvolvedObject           struct{ Kind, Name string }
		Reason, Message, Type    string
		Count                    int
		LastTimestamp, EventTime *time.Time
		Series                   *struct {
			Count            int
			LastObservedTime *time.Time
		}
	}
	es, err := list[event](ctx, c, c.ns("", "events"), nil)
	if err != nil {
		return nil, err
	}
	of := func(kind, n string) string { // events outlive their pods: known by the name of the version
		for _, w := range ws {
			if strings.EqualFold(kind, w.Kind) && n == w.Name || kind == "HorizontalPodAutoscaler" && n == w.Name {
				return w.Name
			}
			for _, r := range w.sets {
				if kind == "ReplicaSet" && n == r.Metadata.Name || kind == "Pod" && strings.HasPrefix(n, r.Metadata.Name+"-") {
					return w.Name
				}
			}
			if kind == "Pod" && slices.ContainsFunc(w.Pods, func(p Pod) bool { return p.Name == n }) {
				return w.Name
			}
		}
		return ""
	}
	out := []Event{}
	for _, e := range es {
		x := Event{At: e.Metadata.CreationTimestamp, Warning: e.Type == "Warning", Reason: e.Reason, Text: c.Mask(e.Message),
			About: e.InvolvedObject.Kind + "/" + e.InvolvedObject.Name, On: of(e.InvolvedObject.Kind, e.InvolvedObject.Name), Count: max(e.Count, 1)}
		if x.On == "" || !x.Warning && quiet[x.Reason] {
			continue
		}
		for _, t := range []*time.Time{e.EventTime, e.LastTimestamp} {
			if t != nil && t.After(x.At) {
				x.At = *t
			}
		}
		if e.Series != nil && e.Series.LastObservedTime != nil {
			x.At, x.Count = *e.Series.LastObservedTime, e.Series.Count
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b Event) int { return b.At.Compare(a.At) })
	return out[:min(len(out), mostEvents)], nil
}

// Reachable says whether the cluster answers this account at all, and whether
// any deployment carries the label.
func (c *Client) Reachable(ctx context.Context) (labelled bool, err error) {
	ds, err := list[struct{}](ctx, c, c.ns("apps/v1", "deployments"), selectBy(c.Selector, ""))
	return len(ds) > 0, err
}
