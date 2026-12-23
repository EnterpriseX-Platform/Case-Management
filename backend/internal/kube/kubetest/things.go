package kubetest

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// read makes an object as it comes out of a real cluster: from JSON.
func read(f string, a ...any) M {
	var out M
	if err := json.Unmarshal([]byte(fmt.Sprintf(f, a...)), &out); err != nil {
		panic(err)
	}
	return out
}

// Template of the pods of one service, with a setting whose value is secret.
func Template(app, container, image, memory string) M {
	return read(`{"metadata":{"creationTimestamp":null,"labels":{"app":%q}},"spec":{
		"containers":[{"name":%q,"image":%q,"imagePullPolicy":"IfNotPresent","ports":[{"containerPort":8080,"protocol":"TCP"}],
			"env":[{"name":"MODE","value":"api"},{"name":"SMTP_PASSWORD","value":%q},{"name":"ADMIN_EMAIL","valueFrom":{"secretKeyRef":{"name":"cm-admin","key":"ADMIN_USER"}}}],
			"envFrom":[{"secretRef":{"name":"cm-secret"}}],
			"readinessProbe":{"httpGet":{"path":"/healthz","port":8080,"scheme":"HTTP"},"initialDelaySeconds":5,"timeoutSeconds":1,"periodSeconds":10,"successThreshold":1,"failureThreshold":3},
			"resources":{"requests":{"cpu":"200m","memory":"256Mi"},"limits":{"cpu":"1","memory":%q}},
			"terminationMessagePath":"/dev/termination-log","terminationMessagePolicy":"File"}],
		"restartPolicy":"Always","terminationGracePeriodSeconds":30,"dnsPolicy":"ClusterFirst","securityContext":{},"schedulerName":"default-scheduler"}}`,
		app, container, image, Secret, memory)
}

// Deploy is a deployment that is fully rolled out.
func Deploy(name string, labels string, revision int, copies int, t M) M {
	d := read(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":%q,"namespace":"cm","uid":"uid-%s","resourceVersion":"900","generation":%d,"creationTimestamp":"2026-11-01T02:00:00Z",
		"labels":{"app":%q%s},"annotations":{"deployment.kubernetes.io/revision":"%d","kubectl.kubernetes.io/last-applied-configuration":%q}},
		"spec":{"replicas":%d,"selector":{"matchLabels":{"app":%q}},"strategy":{"type":"RollingUpdate","rollingUpdate":{"maxUnavailable":"25%%","maxSurge":"25%%"}},"revisionHistoryLimit":10,"progressDeadlineSeconds":600},
		"status":{"observedGeneration":%d,"replicas":%d,"updatedReplicas":%d,"readyReplicas":%d,"availableReplicas":%d,"conditions":[
			{"type":"Available","status":"True","lastUpdateTime":"2026-12-20T03:00:00Z","lastTransitionTime":"2026-12-20T03:00:00Z","reason":"MinimumReplicasAvailable","message":"Deployment has minimum availability."},
			{"type":"Progressing","status":"True","lastUpdateTime":"2026-12-22T04:55:00Z","lastTransitionTime":"2026-11-01T02:00:00Z","reason":"NewReplicaSetAvailable","message":"ReplicaSet has successfully progressed."}]}}`,
		name, name, revision, name, labels, revision, Secret, copies, name, revision, copies, copies, copies, copies)
	d["spec"].(M)["template"] = t
	return d
}

const ours = `,"app.kubernetes.io/part-of":"case-management"`

// Set is a ReplicaSet of a deployment: its template with the mark of the cluster.
func Set(deployment, hash string, revision int, t M, cause string) M {
	t = clone(t)
	at(t, "metadata", "labels").(M)["pod-template-hash"] = hash
	r := read(`{"apiVersion":"apps/v1","kind":"ReplicaSet","metadata":{"name":"%s-%s","namespace":"cm","uid":"uid-%s-%s","resourceVersion":"800","generation":1,"creationTimestamp":"2026-12-%02dT05:00:00Z",
		"labels":{"app":%q,"pod-template-hash":%q},"annotations":{"deployment.kubernetes.io/revision":"%d","deployment.kubernetes.io/desired-replicas":"1","deployment.kubernetes.io/max-replicas":"2"},
		"ownerReferences":[{"apiVersion":"apps/v1","kind":"Deployment","name":%q,"uid":"uid-%s","controller":true,"blockOwnerDeletion":true}]},
		"spec":{"replicas":0,"selector":{"matchLabels":{"app":%q,"pod-template-hash":%q}}},"status":{"replicas":0}}`,
		deployment, hash, deployment, hash, 10+revision, deployment, hash, revision, deployment, deployment, deployment, hash)
	if cause != "" {
		at(r, "metadata", "annotations").(M)["kubernetes.io/change-cause"] = cause
	}
	r["spec"].(M)["template"] = t
	return r
}

// Pod of a ReplicaSet, running.
func Pod(app, set, tail, container, image, node string) M {
	return read(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"%s-%s","namespace":"cm","uid":"uid-%s-%s","resourceVersion":"850","creationTimestamp":"2026-12-22T04:54:00Z","labels":{"app":%q,"pod-template-hash":"x"},
		"ownerReferences":[{"apiVersion":"apps/v1","kind":"ReplicaSet","name":%q,"uid":"uid-%s","controller":true,"blockOwnerDeletion":true}]},
		"spec":{"nodeName":%q,"containers":[{"name":%q,"image":%q,"env":[{"name":"SMTP_PASSWORD","value":%q}],"resources":{"requests":{"cpu":"200m","memory":"256Mi"},"limits":{"cpu":"1","memory":"1Gi"}}}]},
		"status":{"phase":"Running","startTime":"2026-12-22T04:54:01Z","podIP":"10.42.0.17","conditions":[{"type":"Ready","status":"True","lastProbeTime":null,"lastTransitionTime":"2026-12-22T04:55:00Z"}],
			"containerStatuses":[{"name":%q,"ready":true,"started":true,"restartCount":0,"image":%q,"state":{"running":{"startedAt":"2026-12-22T04:54:05Z"}},"lastState":{}}]}}`,
		set, tail, set, tail, app, set, set, node, container, image, Secret, container, image)
}

// Fell marks the container of a pod as killed for its memory a moment ago.
func Fell(p M, times int, at time.Time) {
	c := p["status"].(M)["containerStatuses"].([]any)[0].(M)
	c["restartCount"] = float64(times)
	c["lastState"] = read(`{"terminated":{"exitCode":137,"reason":"OOMKilled","message":%q,"startedAt":"2026-12-22T04:54:05Z","finishedAt":%q}}`, Secret, at.UTC().Format(time.RFC3339))
}

// System fills a server with what the QA manifest makes: api and identity from
// one image in three versions, the web, the database, and next to them
// something that is not ours.
func System(t testing.TB) *Server {
	s := New(t)
	api := func(tag string) string { return "docker.io/base/case-api:" + tag }
	old, mid, now := "v1.20261201.0900-aaaaaaa", "v1.20261210.0900-bbbbbbb", "v1.20261222.1154-e10101f"
	s.Lists = map[string][]M{Deployments: nil, Stateful: {}, ReplicaSets: nil, Pods: nil, Events: nil, Scalers: {}, PodMetrics: nil, NodeMetrics: nil, Nodes: nil}
	add := func(list string, o ...M) { s.Lists[list] = append(s.Lists[list], o...) }

	add(Deployments, Deploy("cm-api", ours, 3, 1, Template("cm-api", "api", api(now), "1Gi")))
	add(ReplicaSets, Set("cm-api", "5d9c7b6f48", 1, Template("cm-api", "api", api(old), "512Mi"), "kubectl set env deployment/cm-api SMTP_PASSWORD="+Secret+" --record=true"),
		Set("cm-api", "6c8d9f7b54", 2, Template("cm-api", "api", api(mid), "1Gi"), ""), Set("cm-api", "7f6b5c9d48", 3, Template("cm-api", "api", api(now), "1Gi"), ""))
	add(Pods, Pod("cm-api", "cm-api-7f6b5c9d48", "x2x4z", "api", api(now), "k3s-1"))
	add(Deployments, Deploy("cm-identity", ours, 5, 1, Template("cm-identity", "identity", api(now), "384Mi")))
	add(ReplicaSets, Set("cm-identity", "4f5d6c7b88", 3, Template("cm-identity", "identity", api(old), "384Mi"), ""),
		Set("cm-identity", "59b8c7d6f4", 4, Template("cm-identity", "identity", api(mid), "384Mi"), ""), Set("cm-identity", "68d7c6b5f9", 5, Template("cm-identity", "identity", api(now), "384Mi"), ""))
	add(Pods, Pod("cm-identity", "cm-identity-68d7c6b5f9", "b8d7f", "identity", api(now), "k3s-1"))
	web := "docker.io/base/case-web:" + now
	add(Deployments, Deploy("cm-web", ours, 1, 1, Template("cm-web", "web", web, "768Mi")))
	add(ReplicaSets, Set("cm-web", "85c6d7f9b4", 1, Template("cm-web", "web", web, "768Mi"), ""))
	add(Pods, Pod("cm-web", "cm-web-85c6d7f9b4", "q9w8r", "web", web, "k3s-2"))
	db := Template("cm-postgres", "postgres", "postgres:16-alpine", "2Gi")
	db["spec"].(M)["volumes"] = []any{read(`{"name":"data","persistentVolumeClaim":{"claimName":"cm-postgres-pvc"}}`)}
	add(Deployments, Deploy("cm-postgres", ours+`,"case-management.io/actions":"off"`, 1, 1, db))
	add(ReplicaSets, Set("cm-postgres", "7b9f8d6c5c", 1, db, ""))
	add(Pods, Pod("cm-postgres", "cm-postgres-7b9f8d6c5c", "h7j6k", "postgres", "postgres:16-alpine", "k3s-1"))
	// somebody else's, in the same namespace
	add(Deployments, Deploy("payroll", "", 2, 1, Template("payroll", "main", "registry.example/payroll:9", "1Gi")))
	add(ReplicaSets, Set("payroll", "6d5c4b8f77", 2, Template("payroll", "main", "registry.example/payroll:9", "1Gi"), ""))
	add(Pods, Pod("payroll", "payroll-6d5c4b8f77", "zzzzz", "main", "registry.example/payroll:9", "k3s-2"))

	for _, p := range []struct{ name, container, cpu, mem string }{{"cm-api-7f6b5c9d48-x2x4z", "api", "12345678n", "131072Ki"}, {"cm-web-85c6d7f9b4-q9w8r", "web", "3m", "200Mi"}} {
		add(PodMetrics, read(`{"metadata":{"name":%q,"namespace":"cm","creationTimestamp":"2026-12-23T01:00:00Z"},"timestamp":"2026-12-23T01:00:00Z","window":"15s","containers":[{"name":%q,"usage":{"cpu":%q,"memory":%q}}]}`, p.name, p.container, p.cpu, p.mem))
	}
	for i, n := range []string{"k3s-1", "k3s-2"} {
		add(Nodes, read(`{"metadata":{"name":%q,"uid":"n%d","creationTimestamp":"2026-01-01T00:00:00Z","labels":{"node-role.kubernetes.io/control-plane":"true"}},"spec":{},
			"status":{"capacity":{"cpu":"8","memory":"32780000Ki"},"allocatable":{"cpu":"8","memory":"32000000Ki"},"nodeInfo":{"kubeletVersion":"v1.31.4+k3s1","osImage":"Ubuntu 24.04.1 LTS"},
			"conditions":[{"type":"MemoryPressure","status":"False"},{"type":"DiskPressure","status":%q},{"type":"Ready","status":"True","reason":"KubeletReady","lastTransitionTime":"2026-12-01T00:00:00Z"}]}}`, n, i, map[int]string{0: "False", 1: "True"}[i]))
		add(NodeMetrics, read(`{"metadata":{"name":%q},"usage":{"cpu":"812m","memory":"9000000Ki"}}`, n))
	}
	for _, e := range []struct{ kind, name, typ, reason, msg string }{
		{"Pod", "cm-api-7f6b5c9d48-x2x4z", "Warning", "Unhealthy", "Readiness probe failed: HTTP probe failed with statuscode: 503 password=" + Secret},
		{"Pod", "cm-api-7f6b5c9d48-x2x4z", "Normal", "Pulled", "Container image already present on machine"},
		{"Deployment", "cm-api", "Normal", "ScalingReplicaSet", "Scaled up replica set cm-api-7f6b5c9d48 to 1"},
		{"Pod", "payroll-6d5c4b8f77-zzzzz", "Warning", "BackOff", "Back-off restarting failed container main"},
	} {
		add(Events, read(`{"metadata":{"name":"e%d","creationTimestamp":"2026-12-23T00:30:00Z"},"involvedObject":{"kind":%q,"name":%q,"namespace":"cm"},"reason":%q,"message":%q,"type":%q,"count":3,"lastTimestamp":"2026-12-23T00:%d:00Z","eventTime":null}`,
			len(s.Lists[Events]), e.kind, e.name, e.reason, e.msg, e.typ, 40+len(s.Lists[Events])))
	}
	var b strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&b, "2026-12-23T01:%02d:%02d.%09dZ line %d\n", i/60, i%60, i, i)
	}
	b.WriteString("2026-12-23T02:00:00.000000001Z level=ERROR msg=\"mail failed\" password=" + Secret + " to=somchai.j@agency.example id=1-1017-00230-70-8\n")
	s.Logs["cm-api-7f6b5c9d48-x2x4z/api"] = b.String()
	s.Logs["payroll-6d5c4b8f77-zzzzz/main"] = "2026-12-23T01:00:00Z salaries\n"
	return s
}
