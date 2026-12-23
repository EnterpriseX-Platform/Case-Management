package kube_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube/kubetest"
)

var now = time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC)

func client(t *testing.T, s *kubetest.Server) *kube.Client {
	t.Helper()
	c, err := kube.New(kube.Config{API: s.URL, TokenFile: s.TokenFile, CAFile: s.CAFile, Namespace: kubetest.NS, Pod: "cm-api-7f6b5c9d48-x2x4z", Watch: true, Actions: true, MaxReplicas: 5})
	ok(t, err)
	c.Mask, c.Now = kube.NewMask([]string{"SMTP_PASSWORD=" + kubetest.Secret}), func() time.Time { return now }
	return c
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func find(ws []kube.Workload, n string) *kube.Workload {
	for i := range ws {
		if ws[i].Name == n {
			return &ws[i]
		}
	}
	return nil
}

// noSecret fails when the value of a variable is anywhere in an answer.
func noSecret(t *testing.T, vs ...any) {
	t.Helper()
	for _, v := range vs {
		if b, _ := json.Marshal(v); strings.Contains(string(b), kubetest.Secret) {
			t.Fatalf("a secret comes out: %s", b)
		}
	}
}

func TestSettings(t *testing.T) {
	for _, k := range []string{"KUBE_API", "KUBE_WATCH", "KUBE_ACTIONS", "KUBE_SELECTOR", "KUBERNETES_SERVICE_HOST"} {
		t.Setenv(k, "")
	}
	if c := kube.FromEnv(); c.Watch || c.Actions || c.Selector != kube.DefaultSelector {
		t.Fatalf("on without being asked: %+v", c)
	}
	t.Setenv("KUBE_ACTIONS", "on")
	if kube.FromEnv().Actions {
		t.Fatal("acts without looking")
	}
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.43.0.1")
	t.Setenv("KUBE_WATCH", "on")
	if c := kube.FromEnv(); !c.Watch || !c.Actions || c.API != "https://10.43.0.1:443" || !strings.HasSuffix(c.TokenFile, "/token") {
		t.Fatalf("in a cluster: %+v", c)
	}
	for _, api := range []string{"", "http://10.43.0.1", "://"} {
		if _, err := kube.New(kube.Config{API: api, Namespace: "cm", TokenFile: "x"}); err == nil {
			t.Fatalf("%q is taken", api)
		}
	}
	if _, err := kube.New(kube.Config{API: "https://x", Namespace: "../kube-system", TokenFile: "x"}); err == nil {
		t.Fatal("a path as the namespace")
	}
}

func TestReading(t *testing.T) {
	s := kubetest.System(t)
	s.PageSize = 2 // several pages of everything
	c := client(t, s)
	fell := s.Get(kubetest.Pods, "cm-api-7f6b5c9d48-x2x4z")
	kubetest.Fell(fell, 4, now.Add(-5*time.Minute))
	ws, m, err := c.Workloads(t.Context())
	ok(t, err)
	if !m.OK || len(ws) != 4 || find(ws, "payroll") != nil {
		t.Fatalf("metrics %+v, %d workloads", m, len(ws))
	}
	api := find(ws, "cm-api")
	if api.Images[0] != (kube.Image{Container: "api", Name: "docker.io/base/case-api", Tag: "v1.20261222.1154-e10101f"}) || api.Revision != 3 || api.Ready != 1 || api.Rollout.State != "done" || len(api.Pods) != 1 {
		t.Fatalf("%+v", api)
	}
	p := api.Pods[0]
	k := p.Containers[0]
	if !p.Self || !p.Ready || p.Node != "k3s-1" || p.Revision != 3 || k.LastEnd == nil || k.LastEnd.Reason != "OOMKilled" || k.LastEnd.Code != 137 || k.Use == nil || k.Use.CPU != 12 || k.Use.Memory != 128<<20 || k.MemLimit != 1<<30 {
		t.Fatalf("%+v %+v", p, k)
	}
	if len(api.Problems) != 1 || api.Problems[0].Code != "restarting" {
		t.Fatalf("problems %+v", api.Problems)
	}
	if db := find(ws, "cm-postgres"); db.ActionsOff == "" || !db.Single {
		t.Fatalf("the database: %+v", db)
	}
	es, err := c.Events(t.Context(), ws)
	ok(t, err)
	if len(es) != 2 || es[0].Reason != "ScalingReplicaSet" || !es[1].Warning || es[1].On != "cm-api" {
		t.Fatalf("events %+v", es)
	}
	ns, err := c.Nodes(t.Context())
	ok(t, err)
	if !ns.Known.OK || len(ns.Items) != 2 || ns.Items[1].Pressure[0] != "disk" || ns.Items[0].Use.CPU != 812 || ns.Items[0].CPU != 8000 || !ns.Items[0].Ready {
		t.Fatalf("nodes %+v", ns)
	}
	if kind, n := c.Self(t.Context()); kind != kube.Deployment || n != "cm-api" {
		t.Fatalf("self %s %s", kind, n)
	}
	rs, err := c.Revisions(t.Context(), "cm-api")
	ok(t, err)
	if len(rs) != 3 || rs[0].No != 3 || !rs[0].Running || rs[2].Running || !strings.Contains(rs[2].Cause, "SMTP_PASSWORD=•••") {
		t.Fatalf("revisions %+v", rs)
	}
	ch, err := c.Compare(t.Context(), "cm-api", 1, 3)
	ok(t, err)
	want := []kube.Change{{Container: "api", What: "image", Name: "image", How: "changed", From: "docker.io/base/case-api:v1.20261201.0900-aaaaaaa", To: "docker.io/base/case-api:v1.20261222.1154-e10101f"},
		{Container: "api", What: "resources", Name: "limits memory", How: "changed", From: "512Mi", To: "1Gi"}}
	if !reflect.DeepEqual(ch, want) {
		t.Fatalf("%+v", ch)
	}
	noSecret(t, ws, es, ns, rs, ch)
	for _, a := range s.Asked {
		if strings.Contains(a, "secrets") || strings.Contains(a, "configmaps") || !strings.HasPrefix(a, "GET ") {
			t.Fatalf("asked for %s", a)
		}
	}
}

// A changed variable is named, its values are not told.
func TestCompareNamesOnly(t *testing.T) {
	s := kubetest.System(t)
	env := func(set int) []any {
		tm := s.Lists[kubetest.ReplicaSets][set]["spec"].(kubetest.M)["template"].(kubetest.M)
		return tm["spec"].(kubetest.M)["containers"].([]any)[0].(kubetest.M)["env"].([]any)
	}
	env(1)[1].(kubetest.M)["value"] = "another-secret"
	ch, err := client(t, s).Compare(t.Context(), "cm-api", 2, 3)
	ok(t, err)
	if len(ch) != 2 || ch[1] != (kube.Change{Container: "api", What: "variable", Name: "SMTP_PASSWORD", How: "changed"}) {
		t.Fatalf("%+v", ch)
	}
	noSecret(t, ch)
}

func TestStates(t *testing.T) {
	s := kubetest.System(t)
	d := s.Get(kubetest.Deployments, "cm-api")
	st := d["status"].(kubetest.M)
	c := client(t, s)
	state := func() *kube.Workload {
		w, _, err := c.Workload(t.Context(), "deployment", "cm-api")
		ok(t, err)
		return w
	}
	st["updatedReplicas"], st["replicas"] = 1.0, 2.0
	if w := state(); w.Rollout.State != "progressing" || w.Rollout.Old != 1 {
		t.Fatalf("%+v", w.Rollout)
	}
	st["readyReplicas"], st["availableReplicas"] = 0.0, 0.0
	st["conditions"] = []any{kubetest.M{"type": "Available", "status": "False", "reason": "MinimumReplicasUnavailable", "lastTransitionTime": "2026-12-23T01:50:00Z"},
		kubetest.M{"type": "Progressing", "status": "False", "reason": "ProgressDeadlineExceeded", "lastTransitionTime": "2026-12-23T01:55:00Z"}}
	w := state()
	if w.Rollout.State != "stuck" || w.Conditions[0].Text != "Not enough copies are ready" || w.Conditions[1].Code != "Stuck" || len(w.Problems) != 2 {
		t.Fatalf("%+v %+v %+v", w.Rollout, w.Conditions, w.Problems)
	}
	d["metadata"].(kubetest.M)["generation"] = 9.0 // not looked at by the cluster yet
	if w := state(); w.Rollout.State != "progressing" {
		t.Fatalf("%+v", w.Rollout)
	}
}

func TestWhatIsMissing(t *testing.T) {
	s := kubetest.System(t)
	s.Missing["/apis/metrics.k8s.io"] = true
	s.Refuse[kubetest.Nodes], s.Refuse[kubetest.Scalers], s.Refuse[kubetest.Stateful] = true, true, true
	c := client(t, s)
	ws, m, err := c.Workloads(t.Context())
	ok(t, err)
	if m.OK || m.Why != "missing" || len(ws) != 4 || ws[0].Pods[0].Containers[0].Use != nil {
		t.Fatalf("%+v %d", m, len(ws))
	}
	ns, err := c.Nodes(t.Context())
	ok(t, err)
	if ns.Known.OK || ns.Known.Why != "refused" {
		t.Fatalf("%+v", ns)
	}
	s.Refuse[kubetest.Deployments] = true
	if _, _, err := c.Workloads(t.Context()); !errors.Is(err, kube.ErrRefused) {
		t.Fatalf("no rights: %v", err)
	}
}

func TestTokenIsReadAgain(t *testing.T) {
	s := kubetest.System(t)
	c := client(t, s)
	_, err := c.Version(t.Context())
	ok(t, err)
	s.Do(func() { s.Token = "token-two" })
	if _, err := c.Version(t.Context()); err == nil || strings.Contains(err.Error(), "token-one") {
		t.Fatalf("an old token: %v", err)
	}
	s.WriteToken(t, "token-two")
	v, err := c.Version(t.Context())
	ok(t, err)
	if v != "v1.31.4+k3s1" {
		t.Fatal(v)
	}
}

// Names from outside lead nowhere but to workloads with the label.
func TestOnlyOurs(t *testing.T) {
	s := kubetest.System(t)
	c := client(t, s)
	ctx := t.Context()
	for _, n := range []string{"payroll", "", ".", "..", "../secrets", "cm-api/../payroll", "cm-api%2f..", "cm-api,metadata.name=payroll", "cm-api?x=1", "CM-API", "cm-api\n", strings.Repeat("a", 300), "../../kube-system/deployments/coredns"} {
		_, _, e1 := c.Workload(ctx, "deployment", n)
		_, e2 := c.Revisions(ctx, n)
		_, e3 := c.Compare(ctx, n, 1, 2)
		e4, e5, e6 := c.Undo(ctx, n, 2, 1, "x"), c.Restart(ctx, "deployment", n, 2, "x"), c.Scale(ctx, n, 2, 2)
		_, e7 := c.Logs(ctx, kube.LogQuery{Pod: n})
		_, e8 := c.Logs(ctx, kube.LogQuery{Pod: "payroll-6d5c4b8f77-zzzzz" + n})
		for i, err := range []error{e1, e2, e3, e4, e5, e6, e7, e8} {
			if !errors.Is(err, kube.ErrNotFound) {
				t.Errorf("%q call %d: %v", n, i+1, err)
			}
		}
	}
	for _, k := range []string{"", "secrets", "deployments/../secrets", "daemonset"} {
		if _, _, err := c.Workload(ctx, k, "cm-api"); !errors.Is(err, kube.ErrNotFound) {
			t.Errorf("kind %q: %v", k, err)
		}
	}
	if _, err := c.Logs(ctx, kube.LogQuery{Pod: "cm-api-7f6b5c9d48-x2x4z", Container: "../main"}); !errors.Is(err, kube.ErrNotFound) {
		t.Errorf("a made-up container: %v", err)
	}
	if len(s.Patches) != 0 {
		t.Fatal("something was changed")
	}
	for _, a := range s.Asked {
		path, _, _ := strings.Cut(strings.TrimPrefix(a, "GET "), "?")
		if !strings.Contains(path, "/namespaces/cm/") || strings.Contains(path, "..") || strings.Contains(path, "/log") {
			t.Errorf("asked %s", a)
		}
	}
	// a pod that only claims to be ours by its labels
	s.Do(func() {
		p := s.Get(kubetest.Pods, "payroll-6d5c4b8f77-zzzzz")
		p["metadata"].(kubetest.M)["labels"] = kubetest.M{"app": "cm-api", kube.Label: "case-management"}
	})
	if _, err := c.Logs(ctx, kube.LogQuery{Pod: "payroll-6d5c4b8f77-zzzzz"}); !errors.Is(err, kube.ErrNotFound) {
		t.Fatalf("labels are enough: %v", err)
	}
	w, _, err := c.Workload(ctx, "deployment", "cm-api")
	ok(t, err)
	if len(w.Pods) != 1 {
		t.Fatalf("%d pods", len(w.Pods))
	}
}

func TestUndo(t *testing.T) {
	s := kubetest.System(t)
	c := client(t, s)
	ctx := t.Context()
	want := kubetest.Template("cm-api", "api", "docker.io/base/case-api:v1.20261201.0900-aaaaaaa", "512Mi")
	// the counts in the status change while we write: the patch is made again
	s.Before = func(s *kubetest.Server) { s.Bump(s.Get(kubetest.Deployments, "cm-api")) }
	ok(t, c.Undo(ctx, "cm-api", 3, 1, "Back to revision 1 by boss: slow"))
	if len(s.Patches) != 2 {
		t.Fatalf("%d patches", len(s.Patches))
	}
	d := s.Get(kubetest.Deployments, "cm-api")
	if got := d["spec"].(kubetest.M)["template"]; !reflect.DeepEqual(got, any(want)) {
		t.Fatalf("not the old template:\n%v\n%v", got, want)
	}
	var ops []map[string]any
	ok(t, json.Unmarshal(s.Patches[1], &ops))
	if len(ops) != 3 || ops[0]["op"] != "test" || ops[0]["path"] != "/metadata/resourceVersion" || ops[1]["path"] != "/spec/template" {
		t.Fatalf("%v", ops)
	}
	if d["metadata"].(kubetest.M)["annotations"].(kubetest.M)["kubectl.kubernetes.io/last-applied-configuration"] == nil {
		t.Fatal("the other annotations are gone")
	}
	rs, err := c.Revisions(ctx, "cm-api")
	ok(t, err)
	if rs[0].No != 4 || !rs[0].Running || rs[0].Cause != "Back to revision 1 by boss: slow" || !reflect.DeepEqual(rs[0].Earlier, []int64{1}) || len(rs) != 3 {
		t.Fatalf("%+v", rs[0])
	}
	// what the person saw is not what runs
	n := len(s.Patches)
	for what, err := range map[string]error{"stale page": c.Undo(ctx, "cm-api", 3, 2, "x"), "stale restart": c.Restart(ctx, "deployment", "cm-api", 3, "x")} {
		if !errors.Is(err, kube.ErrConflict) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// somebody deploys between our reading and our writing
	s.Before = func(s *kubetest.Server) {
		d := s.Get(kubetest.Deployments, "cm-api")
		d["metadata"].(kubetest.M)["generation"], d["status"].(kubetest.M)["observedGeneration"] = 77.0, 77.0
		s.Bump(d)
	}
	if err := c.Undo(ctx, "cm-api", 4, 2, "x"); !errors.Is(err, kube.ErrConflict) || len(s.Patches) != n+1 {
		t.Fatalf("overwrote somebody: %v", err)
	}
	for what, err := range map[string]error{"same": c.Undo(ctx, "cm-api", 4, 4, "x"), "database": c.Undo(ctx, "cm-postgres", 1, 1, "x")} {
		if !errors.Is(err, kube.ErrInvalid) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := c.Undo(ctx, "cm-api", 4, 99, "x"); !errors.Is(err, kube.ErrNotFound) {
		t.Errorf("never ran: %v", err)
	}
	c.Actions = false
	if err := c.Undo(ctx, "cm-api", 4, 2, "x"); !errors.Is(err, kube.ErrInvalid) {
		t.Errorf("turned off: %v", err)
	}
}

func TestRestartAndScale(t *testing.T) {
	s := kubetest.System(t)
	c := client(t, s)
	ctx := t.Context()
	ok(t, c.Restart(ctx, "deployment", "cm-web", 1, "Restarted by boss: stuck"))
	d := s.Get(kubetest.Deployments, "cm-web")
	a := d["spec"].(kubetest.M)["template"].(kubetest.M)["metadata"].(kubetest.M)["annotations"].(kubetest.M)
	if a["kubectl.kubernetes.io/restartedAt"] != "2026-12-23T02:00:00Z" {
		t.Fatalf("%v", a)
	}
	ok(t, c.Scale(ctx, "cm-web", 2, 3))
	if d := s.Get(kubetest.Deployments, "cm-web"); d["spec"].(kubetest.M)["replicas"] != 3.0 {
		t.Fatalf("%v", d["spec"])
	}
	s.Do(func() {
		s.Lists[kubetest.Scalers] = []kubetest.M{{"metadata": kubetest.M{"name": "cm-api"}, "spec": kubetest.M{"scaleTargetRef": kubetest.M{"kind": "Deployment", "name": "cm-api"}, "minReplicas": 2.0, "maxReplicas": 10.0}}}
	})
	for what, err := range map[string]error{"none": c.Scale(ctx, "cm-web", 2, 0), "too many": c.Scale(ctx, "cm-web", 2, 6), "database": c.Scale(ctx, "cm-postgres", 1, 2), "autoscaled": c.Scale(ctx, "cm-api", 3, 3)} {
		if !errors.Is(err, kube.ErrInvalid) {
			t.Errorf("%s: %v", what, err)
		}
	}
	delete(s.Get(kubetest.Deployments, "cm-postgres")["metadata"].(kubetest.M)["labels"].(kubetest.M), "case-management.io/actions")
	if err := c.Scale(ctx, "cm-postgres", 1, 2); !errors.Is(err, kube.ErrInvalid) {
		t.Errorf("two databases on one volume: %v", err)
	}
}

func TestLogs(t *testing.T) {
	s := kubetest.System(t)
	c := client(t, s)
	pod := "cm-api-7f6b5c9d48-x2x4z"
	get := func(q kube.LogQuery) *kube.LogPage {
		t.Helper()
		q.Pod = pod
		p, err := c.Logs(t.Context(), q)
		ok(t, err)
		noSecret(t, p)
		return p
	}
	p := get(kube.LogQuery{})
	last := p.Lines[len(p.Lines)-1]
	if len(p.Lines) != 200 || !p.Cut || p.Container != "api" || p.Workload != "cm-api" || p.Lines[198].Text != "line 2999" {
		t.Fatalf("%d lines, last %+v", len(p.Lines), last)
	}
	if want := `level=ERROR msg="mail failed" password=••• to=s•••@agency.example id=•••••••••70-8`; last.Text != want {
		t.Fatalf("mask: %s", last.Text)
	}
	if p := get(kube.LogQuery{Lines: 1_000_000}); len(p.Lines) != kube.MostLines || !p.Cut {
		t.Fatalf("no limit: %d", len(p.Lines))
	}
	if p := get(kube.LogQuery{Search: "LINE 12"}); len(p.Lines) != 111 || p.Cut {
		t.Fatalf("search: %d", len(p.Lines))
	}
	if p := get(kube.LogQuery{Search: kubetest.Secret[:8]}); len(p.Lines) != 0 {
		t.Fatal("searching finds what is hidden")
	}
	if p := get(kube.LogQuery{After: *p.Next}); len(p.Lines) != 0 || p.Next == nil {
		t.Fatalf("asked again: %+v", p.Lines)
	}
	s.Do(func() { s.Logs[pod+"/api"] += "2026-12-23T02:00:00.5Z new\n" })
	if p := get(kube.LogQuery{After: *p.Next}); len(p.Lines) != 1 || p.Lines[0].Text != "new" {
		t.Fatalf("what came later: %+v", p.Lines)
	}
	if p := get(kube.LogQuery{Previous: true}); p.Note == "" || len(p.Lines) != 0 {
		t.Fatalf("%+v", p)
	}
	s.Do(func() { s.Logs[pod+"/api/previous"] = "2026-12-23T01:00:00Z " + strings.Repeat("ก", 9000) + "\n" })
	if p := get(kube.LogQuery{Previous: true}); len(p.Lines) != 1 || len(p.Lines[0].Text) > 4200 {
		t.Fatalf("a long line: %d", len(p.Lines[0].Text))
	}
	n := 0
	why, err := c.Follow(t.Context(), kube.LogQuery{Pod: pod, Lines: 50}, func(kube.LogLine) error { n++; return nil })
	if ok(t, err); n != 50 || why != "end" {
		t.Fatalf("followed %d %s", n, why)
	}
}

func TestMask(t *testing.T) {
	m := kube.NewMask([]string{"DATABASE_URL=postgres://cm:hunter2hunter2@db:5432/cm", "CM_DATA_KEY=newkey12345,oldkey12345", `IDP_CLIENT_SECRETS={"app":"clientsecret1"}`, "PUBLIC_URL=https://case.example", "MODE=allallall"})
	for in, want := range map[string]string{
		"dial hunter2hunter2":                               "dial •••",
		"with oldkey12345 and clientsecret1":                "with ••• and •••",
		"postgres://u:pw@h/db at https://case.example":      "postgres://u:•••@h/db at https://case.example",
		"Authorization: Bearer abcdefgh.ijkl":               "Authorization: Bearer •••",
		`{"client_secret":"abc","n":1}`:                     `{"client_secret":"•••","n":1}`,
		"allallall took 1234567890123 ns":                   "allallall took 1234567890123 ns",
		"kubectl set env deployment/x SMTP_HOST=a --record": "kubectl set env deployment/x SMTP_HOST=••• --record",
	} {
		if got := m(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}
