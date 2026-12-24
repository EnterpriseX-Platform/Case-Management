package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube/kubetest"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
)

const (
	runtimeAt = "/api/platform/runtime"
	apiPod    = "cm-api-7f6b5c9d48-x2x4z"
	bossPass  = "First-pass-1"
)

// runtimeKit is the API next to a cluster, with a platform administrator
// (boss) and an administrator of the organisation only (ann).
type runtimeKit struct {
	t       *testing.T
	s       *app.Service
	k       *kubetest.Server
	headers map[string]string
	h       *Server
}

func newRuntimeKit(t *testing.T, change func(*kube.Config)) *runtimeKit {
	t.Setenv("SMTP_PASSWORD", kubetest.Secret)
	t.Setenv("RATE_LIMIT", "0")
	k := kubetest.System(t)
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	svc.PlatformAdmins = []string{"boss"}
	c := kube.Config{API: k.URL, TokenFile: k.TokenFile, CAFile: k.CAFile, Namespace: kubetest.NS, Pod: apiPod, Watch: true, Actions: true, MaxReplicas: 5}
	if change != nil {
		change(&c)
	}
	if err := svc.UseCluster(c); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"boss", "ann"} {
		if err := svc.S.PutUser(t.Context(), &store.UserProfile{ID: id, Name: id, Email: id + "@example.test", Roles: []string{app.RoleAdmin}, Active: true}); err != nil {
			t.Fatal(err)
		}
		if err := svc.SetUserPassword(t.Context(), app.SystemActor("test", app.RoleAdmin), id, bossPass, false); err != nil {
			t.Fatal(err)
		}
	}
	return &runtimeKit{t: t, s: svc, k: k, headers: map[string]string{}, h: &Server{S: svc}}
}

func (k *runtimeKit) do(user, method, path string, body any) (int, map[string]any, string) {
	k.t.Helper()
	b, _ := json.Marshal(body)
	if body == nil {
		b = nil
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
	r.Header.Set("X-User", user)
	r.Header.Set("X-Roles", app.RoleAdmin)
	for x, v := range k.headers {
		r.Header.Set(x, v)
	}
	w := httptest.NewRecorder()
	k.h.Handler().ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if strings.Contains(w.Body.String(), kubetest.Secret) {
		k.t.Fatalf("%s %s tells a secret: %s", method, path, w.Body)
	}
	return w.Code, out, w.Body.String()
}

// prove gives the ticket for what the answer 428 is about.
func (k *runtimeKit) prove(answer map[string]any) string {
	k.t.Helper()
	need, _ := answer["confirm"].(map[string]any)
	about, _ := need["work"].(string)
	c, out, b := k.do("boss", "POST", "/api/work/"+about+"/confirm", map[string]string{"password": bossPass})
	if c != 200 || about == "" {
		k.t.Fatalf("confirm %q: %d %s", about, c, b)
	}
	return out["ticket"].(string)
}

func (k *runtimeKit) trail(prefix string) []string {
	k.t.Helper()
	es, err := k.s.S.(store.AuditTrail).SearchAudit(k.t.Context(), store.AuditQuery{Action: prefix})
	if err != nil {
		k.t.Fatal(err)
	}
	out := []string{}
	for _, e := range slices.Backward(es) {
		out = append(out, e.Action)
	}
	return out
}

func (k *runtimeKit) note(set string, level int) {
	k.t.Helper()
	if err := k.s.S.PutDoc(k.t.Context(), "runtimestart", set, map[string]any{"set": set, "level": level, "last": time.Now()}); err != nil {
		k.t.Fatal(err)
	}
}

var runtimeReads = []string{"", "/workloads", "/workloads/deployment/cm-api", "/events", "/nodes", "/apps", "/alerts", "/deployments/cm-api/revisions", "/deployments/cm-api/compare?a=1&b=3",
	"/deployments/cm-api/rollback?to=1&together=1", "/pods/" + apiPod + "/log", "/pods/" + apiPod + "/log/follow?lines=5"}
var runtimeWrites = []string{"/alerts", "/deployments/cm-api/rollback", "/deployments/cm-api/scale", "/workloads/deployment/cm-api/restart"}

func TestRuntimeOff(t *testing.T) {
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	svc.PlatformAdmins = []string{"boss"}
	k := &runtimeKit{t: t, s: svc, h: &Server{S: svc}}
	c, p, b := k.do("boss", "GET", runtimeAt, nil)
	if c != 200 || p["watch"] != false || p["ok"] != false || len(p["steps"].([]any)) != 4 || !strings.Contains(b, "KUBE_WATCH=on") {
		t.Fatalf("%d %s", c, b)
	}
	if c, _, b := k.do("boss", "GET", runtimeAt+"/workloads", nil); c != 400 || !strings.Contains(b, "KUBE_WATCH=on") {
		t.Fatalf("%d %s", c, b)
	}
	if n, err := svc.RunRuntimeWatch(t.Context()); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func TestRuntimeRights(t *testing.T) {
	k := newRuntimeKit(t, nil)
	if err := k.s.S.(store.Tenants).PutTenantDef(t.Context(), &store.TenantDef{Key: "agency", Name: "Agency", Active: true}); err != nil {
		t.Fatal(err)
	}
	refused := func(who, user string) {
		t.Helper()
		for _, p := range runtimeReads {
			if c, _, b := k.do(user, "GET", runtimeAt+p, nil); c != 403 {
				t.Errorf("%s reads %s: %d %.100s", who, p, c, b)
			}
		}
		for _, p := range runtimeWrites {
			if c, _, b := k.do(user, "POST", runtimeAt+p, map[string]any{"from": 3, "to": 1, "copies": 2, "reason": "because", "accept": true}); c != 403 {
				t.Errorf("%s does %s: %d %.100s", who, p, c, b)
			}
		}
	}
	refused("an administrator of the organisation", "ann")
	refused("a name of the server", "system:timer")
	k.headers["X-Tenant"] = "agency"
	refused("the same name in another organisation", "boss")
	k.headers = map[string]string{"X-View-As": app.RoleAdmin}
	refused("a preview", "boss")
	k.headers = map[string]string{}
	// the server itself, even under a listed name
	k.s.PlatformAdmins = append(k.s.PlatformAdmins, "system:job")
	sys := app.SystemActor("job", app.RoleAdmin)
	if _, err := k.s.RuntimeWorkloads(t.Context(), sys); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("the server reads: %v", err)
	}
	if _, err := k.s.Rollback(t.Context(), sys, "cm-api", app.RuntimeAct{From: 3, To: 1, Accept: true, Reason: "because"}); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("the server acts: %v", err)
	}
	if len(k.k.Asked) != 0 {
		t.Errorf("the cluster was asked: %v", k.k.Asked)
	}
	if !slices.Contains(k.trail("denied"), "denied") {
		t.Error("nobody wrote down who tried")
	}
	for _, p := range runtimeReads {
		if c, _, b := k.do("boss", "GET", runtimeAt+p, nil); c != 200 {
			t.Errorf("boss reads %s: %d %s", p, c, b)
		}
	}
	for _, p := range []string{"/workloads/deployment/payroll", "/workloads/secret/cm-secret", "/pods/payroll-6d5c4b8f77-zzzzz/log", "/pods/..%2Fsecrets%2Fcm-secret/log", "/deployments/..%2F..%2Fkube-system/revisions", "/deployments/payroll/revisions", "/workloads/deployment/cm-api%2C"} {
		if c, _, b := k.do("boss", "GET", runtimeAt+p, nil); c != 404 {
			t.Errorf("%s: %d %s", p, c, b)
		}
	}
}

func TestRuntimeRollback(t *testing.T) {
	k := newRuntimeKit(t, nil)
	level := len(migrations.All())
	k.note("cm-api-5d9c7b6f48", level-3) // revision 1; the image is the one of cm-identity 3
	path := runtimeAt + "/deployments/cm-api"
	_, rs, b := k.do("boss", "GET", path+"/revisions", nil)
	items := rs["items"].([]any)
	first, second := items[2].(map[string]any), items[1].(map[string]any)
	if first["risk"] != "older" || first["level"] != float64(level-3) || second["risk"] != "unknown" || rs["server"] != true || !reflect.DeepEqual(rs["together"], []any{"cm-identity"}) {
		t.Fatalf("%s", b)
	}
	if _, rs, b := k.do("boss", "GET", runtimeAt+"/deployments/cm-identity/revisions", nil); rs["items"].([]any)[2].(map[string]any)["risk"] != "older" {
		t.Fatalf("the same image under another name: %s", b)
	}
	if _, rs, b := k.do("boss", "GET", runtimeAt+"/deployments/cm-web/revisions", nil); rs["server"] != false {
		t.Fatalf("the web has no database: %s", b)
	}
	_, plan, b := k.do("boss", "GET", path+"/rollback?to=1&together=1", nil)
	steps := plan["steps"].([]any)
	if len(steps) != 2 || steps[0].(map[string]any)["workload"] != "cm-identity" || steps[0].(map[string]any)["to"] != 3.0 || steps[1].(map[string]any)["self"] != true || plan["risk"] != "older" || !strings.Contains(b, fmt.Sprintf("The database has %d migrations, this version knows %d", level, level-3)) {
		t.Fatalf("%s", b)
	}

	if strings.Contains(b, `"code":"page"`) {
		t.Fatalf("the page stays: %s", b)
	}
	if _, _, b := k.do("boss", "GET", path+"/rollback?to=2", nil); !strings.Contains(b, `"risk":"unknown"`) || !strings.Contains(b, `"code":"page"`) || !strings.Contains(b, "Other services keep the present version: cm-identity") {
		t.Fatalf("%s", b)
	}

	in := map[string]any{"from": 3, "to": 1, "together": true, "reason": "slow since noon"}
	if c, _, b := k.do("boss", "POST", path+"/rollback", in); c != 400 || !strings.Contains(b, "accept it first") {
		t.Fatalf("an older version without a word: %d %s", c, b)
	}
	in["accept"] = true
	delete(in, "reason")
	if c, _, b := k.do("boss", "POST", path+"/rollback", in); c != 400 || !strings.Contains(b, "say why") {
		t.Fatalf("no reason: %d %s", c, b)
	}
	in["reason"] = "slow since noon"
	c, ask, b := k.do("boss", "POST", path+"/rollback", in)
	if c != 428 {
		t.Fatalf("without a proof: %d %s", c, b)
	}
	k.headers["X-Confirm"] = k.prove(map[string]any{"confirm": map[string]any{"work": "runtime.rollback.cm-api.3.2.true"}})
	if c, _, b := k.do("boss", "POST", path+"/rollback", in); c != 428 {
		t.Fatalf("the proof of another act: %d %s", c, b)
	}
	if len(k.k.Patches) != 0 {
		t.Fatal("changed before all was given")
	}
	k.headers["X-Confirm"] = k.prove(ask)
	c, out, b := k.do("boss", "POST", path+"/rollback", in)
	if c != 200 || out["started"] != true || len(k.k.Patches) != 2 {
		t.Fatalf("%d %s, %d patches", c, b, len(k.k.Patches))
	}
	for name, want := range map[string]kubetest.M{"cm-api": kubetest.Template("cm-api", "api", "docker.io/base/case-api:v1.20261201.0900-aaaaaaa", "512Mi"),
		"cm-identity": kubetest.Template("cm-identity", "identity", "docker.io/base/case-api:v1.20261201.0900-aaaaaaa", "384Mi")} {
		if got := k.k.Get(kubetest.Deployments, name)["spec"].(kubetest.M)["template"]; !reflect.DeepEqual(got, any(want)) {
			t.Errorf("%s: not the old template", name)
		}
	}
	if want := []string{"runtime.rollback.failed", "runtime.rollback.failed", "runtime.rollback", "runtime.rollback.done"}; !reflect.DeepEqual(k.trail("runtime.rollback"), want[2:3]) || !reflect.DeepEqual(k.trail("runtime."), want) {
		t.Fatalf("trail %v", k.trail("runtime."))
	}
	if _, rs, b := k.do("boss", "GET", path+"/revisions", nil); !strings.Contains(b, "Back to revision 1 by boss: slow since noon") || rs["items"].([]any)[0].(map[string]any)["no"] != 4.0 {
		t.Fatalf("%s", b)
	}
	// the same proof again: another revision runs now
	if c, _, b := k.do("boss", "POST", path+"/rollback", in); c != 400 && c != 409 {
		t.Fatalf("twice: %d %s", c, b)
	}
}

func TestRuntimeActs(t *testing.T) {
	k := newRuntimeKit(t, nil)
	send := func(path string, in map[string]any) (int, string) {
		t.Helper()
		k.headers = map[string]string{}
		c, ask, b := k.do("boss", "POST", runtimeAt+path, in)
		if c != 428 {
			return c, b
		}
		k.headers["X-Confirm"] = k.prove(ask)
		c, _, b = k.do("boss", "POST", runtimeAt+path, in)
		return c, b
	}
	if c, b := send("/workloads/deployment/cm-web/restart", map[string]any{"from": 1, "reason": "it hangs"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	if c, b := send("/deployments/cm-web/scale", map[string]any{"from": 2, "copies": 2, "reason": "many people"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	for what, x := range map[string]struct {
		path string
		in   map[string]any
		code int
	}{
		"none":      {"/deployments/cm-web/scale", map[string]any{"from": 2, "copies": 0, "reason": "save power"}, 400},
		"too many":  {"/deployments/cm-web/scale", map[string]any{"from": 2, "copies": 50, "reason": "many people"}, 400},
		"stale":     {"/workloads/deployment/cm-web/restart", map[string]any{"from": 1, "reason": "it hangs"}, 409},
		"database":  {"/workloads/deployment/cm-postgres/restart", map[string]any{"from": 1, "reason": "it hangs"}, 400},
		"not ours":  {"/workloads/deployment/payroll/restart", map[string]any{"from": 2, "reason": "it hangs"}, 404},
		"never ran": {"/deployments/cm-web/rollback", map[string]any{"from": 2, "to": 9, "reason": "it hangs"}, 400},
	} {
		if c, b := send(x.path, x.in); c != x.code {
			t.Errorf("%s: %d %s", what, c, b)
		}
	}
	if n := len(k.k.Patches); n != 2 {
		t.Fatalf("%d patches", n)
	}
	failed := 0
	for _, a := range k.trail("runtime.") {
		if strings.HasSuffix(a, ".failed") {
			failed++
		}
	}
	if failed != 6 {
		t.Errorf("%d of 6 failures written down: %v", failed, k.trail("runtime."))
	}

	off := newRuntimeKit(t, func(c *kube.Config) { c.Actions = false })
	for _, p := range runtimeWrites[1:] {
		if c, _, b := off.do("boss", "POST", runtimeAt+p, map[string]any{"from": 3, "to": 1, "copies": 2, "reason": "because", "accept": true}); c != 400 || !strings.Contains(b, "KUBE_ACTIONS") {
			t.Errorf("turned off, %s: %d %s", p, c, b)
		}
	}
	if len(off.k.Patches) != 0 {
		t.Error("changed although it is turned off")
	}
}

func TestRuntimeLogs(t *testing.T) {
	k := newRuntimeKit(t, nil)
	at := runtimeAt + "/pods/" + apiPod + "/log"
	c, p, b := k.do("boss", "GET", at+"?lines=3&search=line", nil)
	if c != 200 || len(p["lines"].([]any)) != 3 || p["workload"] != "cm-api" {
		t.Fatalf("%d %s", c, b)
	}
	k.do("boss", "GET", at, nil)
	if got := k.trail("runtime.log"); len(got) != 1 {
		t.Fatalf("one visit, %d entries", len(got))
	}
	_, _, b = k.do("boss", "GET", at+"/follow?lines=2", nil)
	if strings.Count(b, "event: line\n") != 2 || !strings.HasSuffix(b, "event: end\ndata: {\"why\":\"end\"}\n\n") || !strings.Contains(b, "password=•••") {
		t.Fatalf("%s", b)
	}
	for _, q := range []string{"?lines=x", "?since=yesterday", "?after=now", "?search=" + strings.Repeat("a", 300)} {
		if c, _, b := k.do("boss", "GET", at+q, nil); c != 400 {
			t.Errorf("%s: %d %s", q, c, b)
		}
	}
	if c, _, b := k.do("boss", "GET", at+"/follow?container=none", nil); c != 404 {
		t.Errorf("follow nothing: %d %s", c, b)
	}
	k.k.Close()
	if c, out, b := k.do("boss", "GET", runtimeAt+"/workloads", nil); c != 502 || out["code"] != "cluster" {
		t.Errorf("the cluster is away: %d %s", c, b)
	}
	if c, out, b := k.do("boss", "GET", runtimeAt, nil); c != 200 || out["ok"] != false || out["problem"] == "" {
		t.Errorf("the page still opens: %d %s", c, b)
	}
}

func TestRuntimeAlerts(t *testing.T) {
	k := newRuntimeKit(t, nil)
	if _, p, b := k.do("boss", "GET", runtimeAt, nil); p["ok"] != true || p["self"] != "deployment/cm-api" || p["cluster"] != "v1.31.4+k3s1" || len(p["steps"].([]any)) != 0 {
		t.Fatal(b)
	}
	now := time.Now()
	k.s.Now = func() time.Time { return now }
	if c, out, b := k.do("boss", "POST", runtimeAt+"/alerts", nil); c != 200 || out["runtime-not-ready"] != true || len(out) != 4 {
		t.Fatalf("%d %s", c, b)
	}
	k.do("boss", "POST", runtimeAt+"/alerts", nil) // no second set
	state := func() string {
		t.Helper()
		if _, err := k.s.RunRuntimeWatch(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := k.s.RunAlerts(t.Context()); err != nil {
			t.Fatal(err)
		}
		rs, err := k.s.AlertRules(t.Context(), app.SystemActor("test", app.RoleAdmin))
		if err != nil || len(rs) != 4 {
			t.Fatal(len(rs), err)
		}
		now = now.Add(time.Minute)
		return rs[0].Status.State
	}
	if x := state(); x != "normal" {
		t.Fatalf("all is well: %s", x)
	}
	k.k.Get(kubetest.Deployments, "cm-api")["status"].(kubetest.M)["readyReplicas"] = 0.0
	if x := state(); x != "pending" {
		t.Fatalf("at first: %s", x)
	}
	for range 4 {
		state()
	}
	if x := state(); x != "firing" {
		t.Fatalf("after five minutes: %s", x)
	}
	k.k.Get(kubetest.Deployments, "cm-api")["status"].(kubetest.M)["readyReplicas"] = 1.0
	for range 5 {
		state()
	}
	if x := state(); x != "normal" {
		t.Fatalf("ready again: %s", x)
	}
}

func TestRuntimeStartNotes(t *testing.T) {
	k := newRuntimeKit(t, nil)
	for _, pod := range []string{"", "my-laptop", "3f2a9c1b7d5e", apiPod, apiPod} {
		if err := k.s.NoteStart(t.Context(), pod, "all"); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := k.s.S.ListDocs(t.Context(), "runtimestart", "")
	if err != nil || len(raw) != 1 {
		t.Fatalf("%d notes, %v", len(raw), err)
	}
	var n struct {
		Set, Image string
		Level      int
	}
	if _ = json.Unmarshal(raw[0], &n); n.Set != "cm-api-7f6b5c9d48" || n.Level != len(migrations.All()) || !strings.HasSuffix(n.Image, "e10101f") {
		t.Fatalf("%+v", n)
	}
}

func TestLiveApps(t *testing.T) {
	k := newRuntimeKit(t, nil)
	ctx, at := t.Context(), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := k.s.S.(store.Tenants).PutTenantDef(ctx, &store.TenantDef{Key: "agency", Name: "Agency", Active: true}); err != nil {
		t.Fatal(err)
	}
	put := func(tenant, key string, live int) {
		t.Helper()
		ctx := store.WithTenant(ctx, tenant)
		if err := errors.Join(k.s.S.PutApp(ctx, &store.App{Key: key, Status: "live", Live: live, Last: 3}),
			k.s.S.PutAppRelease(ctx, &store.AppRelease{App: key, No: max(live, 1), Status: "live", Content: store.AppContent{Name: store.Text{Th: "งบ"}, Description: "not told"}, DecidedBy: "boss", DecidedAt: &at})); err != nil {
			t.Fatal(err)
		}
	}
	put(k.s.HomeTenant(), "budget", 2)
	put(k.s.HomeTenant(), "draft", 0)
	put("agency", "permits", 3)
	back := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	if err := k.s.S.AddAudit(ctx, &store.Audit{At: back, Actor: "ann", Action: "app.back", Entity: "app", Ref: "budget", Data: map[string]any{"release": 2}}); err != nil {
		t.Fatal(err)
	}
	out, err := k.s.LiveApps(ctx, app.Actor{ID: "boss", Roles: []string{app.RoleAdmin}})
	if err != nil || len(out.Items) != 2 || len(out.Tenants) != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	permits, err := k.s.S.GetApp(store.WithTenant(ctx, "agency"), "permits")
	if err != nil || permits.ID == "" {
		t.Fatalf("%+v %v", permits, err)
	}
	var b, p app.LiveApp
	for _, x := range out.Items {
		if x.App == "budget" {
			b = x
		} else {
			p = x
		}
	}
	if !b.Back || b.By != "ann" || !b.Since.Equal(back) || b.Release != 2 || p.Tenant != "agency" || p.Back || p.Path != "/agency/designer/apps/"+permits.ID || !p.Since.Equal(at) {
		t.Fatalf("%+v\n%+v", b, p)
	}
	if j, _ := json.Marshal(out); strings.Contains(string(j), "not told") {
		t.Fatal("the content comes along")
	}
}
