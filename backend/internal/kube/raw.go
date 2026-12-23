package kube

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The parts of the objects of Kubernetes that are used here. They stay inside
// the package: some hold values nobody is to see.

type object struct {
	Name, Namespace, UID, ResourceVersion string
	Generation                            int64
	CreationTimestamp                     time.Time
	DeletionTimestamp                     *time.Time
	Labels, Annotations                   map[string]string
	OwnerReferences                       []struct {
		Kind, Name, UID string
		Controller      bool
	}
}

// owner is what made the object: a ReplicaSet for a pod.
func (o object) owner(kind string) (name, uid string) {
	for _, x := range o.OwnerReferences {
		if x.Controller && x.Kind == kind {
			return x.Name, x.UID
		}
	}
	return "", ""
}

const (
	revisionKey = "deployment.kubernetes.io/revision"
	historyKey  = "deployment.kubernetes.io/revision-history"
	causeKey    = "kubernetes.io/change-cause"
	restartKey  = "kubectl.kubernetes.io/restartedAt"
	hashKey     = "pod-template-hash"
)

func (o object) revision() int64 {
	n, _ := strconv.ParseInt(o.Annotations[revisionKey], 10, 64)
	return n
}

type condition struct {
	Type, Status, Reason, Message                     string
	LastTransitionTime, LastUpdateTime, LastProbeTime *time.Time
}

type labelSelector struct {
	MatchLabels      map[string]string
	MatchExpressions []struct {
		Key, Operator string
		Values        []string
	}
}

// String writes it as the API wants it in an address; "" selects nothing here.
func (s labelSelector) String() string {
	var out []string
	for _, k := range sorted(s.MatchLabels) {
		out = append(out, k+"="+s.MatchLabels[k])
	}
	for _, e := range s.MatchExpressions {
		switch e.Operator {
		case "In":
			out = append(out, e.Key+" in ("+strings.Join(e.Values, ",")+")")
		case "NotIn":
			out = append(out, e.Key+" notin ("+strings.Join(e.Values, ",")+")")
		case "Exists":
			out = append(out, e.Key)
		case "DoesNotExist":
			out = append(out, "!"+e.Key)
		}
	}
	return strings.Join(out, ",")
}

type container struct {
	Name, Image string
	Resources   struct{ Requests, Limits map[string]quantity }
}

type template struct {
	Metadata struct{ Annotations map[string]string }
	Spec     struct {
		Containers []container
		Volumes    []struct {
			Name                  string
			PersistentVolumeClaim *struct{ ClaimName string }
		}
	}
}

// workload is a Deployment or a StatefulSet.
type workload struct {
	Metadata object
	Spec     struct {
		Replicas             *int32
		Paused               bool
		Selector             labelSelector
		Template             template
		VolumeClaimTemplates []json.RawMessage
	}
	Status struct {
		ObservedGeneration                                          int64
		Replicas, UpdatedReplicas, ReadyReplicas, AvailableReplicas int32
		Conditions                                                  []condition
		CurrentRevision, UpdateRevision                             string
	}
}

func (w workload) wanted() int32 {
	if w.Spec.Replicas == nil {
		return 1
	}
	return *w.Spec.Replicas
}

// holdsData: it writes to a volume of its own.
func (w workload) holdsData() bool {
	for _, v := range w.Spec.Template.Spec.Volumes {
		if v.PersistentVolumeClaim != nil {
			return true
		}
	}
	return len(w.Spec.VolumeClaimTemplates) > 0
}

type replicaSet struct {
	Metadata object
	Spec     struct {
		Replicas *int32
		Template json.RawMessage // as it is: a rollback sends exactly this back
	}
}

func (r replicaSet) template() (t template) { _ = json.Unmarshal(r.Spec.Template, &t); return t }

type ended struct {
	Reason     string
	ExitCode   int
	Signal     int
	FinishedAt *time.Time
}

type containerStatus struct {
	Name         string
	Ready        bool
	RestartCount int
	State        struct {
		Running    *struct{ StartedAt *time.Time }
		Waiting    *struct{ Reason, Message string }
		Terminated *ended
	}
	LastState struct{ Terminated *ended }
}

type pod struct {
	Metadata object
	Spec     struct {
		NodeName   string
		Containers []container
	}
	Status struct {
		Phase, Reason, Message string
		StartTime              *time.Time
		Conditions             []condition
		ContainerStatuses      []containerStatus
	}
}

func selectBy(labels, field string) url.Values {
	q := url.Values{}
	if labels != "" {
		q.Set("labelSelector", labels)
	}
	if field != "" {
		q.Set("fieldSelector", field)
	}
	return q
}
