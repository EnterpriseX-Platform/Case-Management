package kubetest

import (
	"fmt"
	"strings"
)

// Images of the versions that ran in LiveSystem, the oldest first.
var (
	APIImages = []string{"docker.io/base/case-api:v1.20261201.0900-aaaaaaa", "docker.io/base/case-api:v1.20261210.0900-bbbbbbb", "docker.io/base/case-api:v1.20261222.1154-e10101f"}
	WebImages = []string{"docker.io/base/case-web:v1.20261210.0900-bbbbbbb", "docker.io/base/case-web:v1.20261222.1154-e10101f"}
)

// LiveSystem is what deploy/qa/k8s.yaml makes, with some history, beside
// something of somebody else. Its pods start with the first Step.
func LiveSystem() *Live {
	l := NewLive()
	env := func(name, value string) func(M) {
		return func(t M) {
			c := at(t, "spec", "containers").([]any)[0].(M)
			c["env"] = append(c["env"].([]any), M{"name": name, "value": value})
		}
	}
	l.Add("cm-api", "api", ours, 1, env("KUBE_WATCH", "on"), APIImages...)
	l.Add("cm-identity", "identity", ours, 1, env("IDP_PRODUCT", "Case Management"), APIImages...)
	l.Add("cm-web", "web", ours, 1, nil, WebImages...)
	l.Add("cm-postgres", "postgres", ours+`,"case-management.io/actions":"off"`, 1, func(t M) {
		t["spec"].(M)["volumes"] = []any{read(`{"name":"data","persistentVolumeClaim":{"claimName":"cm-postgres-pvc"}}`)}
	}, "postgres:16-alpine")
	l.Get(Deployments, "cm-postgres")["spec"].(M)["strategy"] = M{"type": "Recreate"}
	l.Add("payroll", "main", "", 1, nil, "registry.example/payroll:9")
	s := read(`{"metadata":{"name":"cm-queue","uid":"uid-cm-queue","generation":1,"creationTimestamp":"2026-11-01T02:00:00Z","labels":{"app":"cm-queue"%s}},
		"spec":{"replicas":1,"selector":{"matchLabels":{"app":"cm-queue"}},"volumeClaimTemplates":[{"metadata":{"name":"data"}}]},"status":{}}`, ours)
	s["spec"].(M)["template"] = Template("cm-queue", "nats", "nats:2.10-alpine", "256Mi")
	l.Put(Stateful, s)
	for i, n := range []string{"k3s-1", "k3s-2"} {
		l.Put(Nodes, read(`{"metadata":{"name":%q,"uid":"n%d","creationTimestamp":"2026-01-01T00:00:00Z","labels":{"node-role.kubernetes.io/control-plane":"true"}},"spec":{},
			"status":{"allocatable":{"cpu":"8","memory":"32000000Ki"},"nodeInfo":{"kubeletVersion":"v1.31.4+k3s1","osImage":"Ubuntu 24.04.1 LTS"},
			"conditions":[{"type":"DiskPressure","status":"False"},{"type":"Ready","status":"True","lastTransitionTime":"2026-12-01T00:00:00Z"}]}}`, n, i))
	}
	return l
}

// SetImage is "kubectl set image": what the pipeline does with a new version.
func (l *Live) SetImage(name, image string) {
	d := l.Get(Deployments, name)
	at(d, "spec", "template", "spec", "containers").([]any)[0].(M)["image"] = image
	meta(d)["generation"] = float64(num(meta(d)["generation"]) + 1)
	l.Put(Deployments, d)
}

// PodOf is a pod of a deployment that is not ending, the newest one.
func (l *Live) PodOf(name string) (pod string) {
	born := ""
	for _, p := range l.All(Pods) {
		if n := meta(p)["name"].(string); strings.HasPrefix(n, name+"-") && meta(p)["deletionTimestamp"] == nil && fmt.Sprint(meta(p)["creationTimestamp"]) >= born {
			pod, born = n, fmt.Sprint(meta(p)["creationTimestamp"])
		}
	}
	return pod
}
