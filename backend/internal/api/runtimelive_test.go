package api

import (
	"bufio"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube/kubetest"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Whole journeys against a cluster that moves (kubetest.Live): two platform
// administrators, the rights of deploy/k8s/runtime-access.yaml, real HTTP.
type liveKit struct {
	t   *testing.T
	l   *kubetest.Live
	s   *app.Service
	url string
}

func newLiveKit(t *testing.T, parts ...string) *liveKit {
	t.Setenv("SMTP_PASSWORD", kubetest.Secret)
	t.Setenv("RATE_LIMIT", "0")
	l := kubetest.LiveSystem()
	b, err := os.ReadFile("../../../deploy/k8s/runtime-access.yaml")
	if err != nil {
		t.Fatal(err)
	}
	l.Rules, l.Slow = kubetest.Rights(string(b), parts...), 100*time.Millisecond
	for _, d := range l.All(kubetest.Deployments) {
		d["spec"].(kubetest.M)["progressDeadlineSeconds"] = 1.0
	}
	l.Step()
	done := make(chan struct{})
	go l.Run(done, 10*time.Millisecond)
	cluster := httptest.NewUnstartedServer(l)
	cluster.EnableHTTP2 = true
	cluster.StartTLS()
	dir := t.TempDir()
	conf := kube.Config{API: cluster.URL, TokenFile: filepath.Join(dir, "token"), CAFile: filepath.Join(dir, "ca.crt"), Namespace: kubetest.NS, Watch: true, Actions: true, MaxReplicas: 5}
	l.Do(func() { conf.Pod = l.PodOf("cm-api") })
	for f, x := range map[string][]byte{conf.TokenFile: []byte(l.Token), conf.CAFile: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cluster.Certificate().Raw})} {
		if err := os.WriteFile(f, x, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	svc.PlatformAdmins = []string{"boss", "second"}
	if err := svc.UseCluster(conf); err != nil {
		t.Fatal(err)
	}
	for _, id := range svc.PlatformAdmins {
		if err := svc.S.PutUser(t.Context(), &store.UserProfile{ID: id, Name: id, Email: id + "@example.test", Roles: []string{app.RoleAdmin}, Active: true}); err != nil {
			t.Fatal(err)
		}
		if err := svc.SetUserPassword(t.Context(), app.SystemActor("test", app.RoleAdmin), id, bossPass, false); err != nil {
			t.Fatal(err)
		}
	}
	h := httptest.NewServer((&Server{S: svc}).Handler())
	t.Cleanup(func() {
		h.CloseClientConnections()
		cluster.CloseClientConnections()
		h.Close()
		close(done)
		cluster.Close()
	})
	return &liveKit{t: t, l: l, s: svc, url: h.URL}
}

func (k *liveKit) ask(user, method, path string, body any, proof string) (int, map[string]any, string) {
	b, _ := json.Marshal(body)
	r, err := http.NewRequest(method, k.url+path, strings.NewReader(string(b)))
	if err != nil {
		k.t.Error(err)
		return 0, nil, ""
	}
	r.Header.Set("X-User", user)
	r.Header.Set("X-Roles", app.RoleAdmin)
	if proof != "" {
		r.Header.Set("X-Confirm", proof)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		k.t.Error(err)
		return 0, nil, ""
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	if strings.Contains(string(text), kubetest.Secret) {
		k.t.Errorf("%s %s tells a secret", method, path)
	}
	var out map[string]any
	_ = json.Unmarshal(text, &out)
	return res.StatusCode, out, string(text)
}

func (k *liveKit) get(path string) map[string]any {
	k.t.Helper()
	c, out, b := k.ask("boss", "GET", runtimeAt+path, nil, "")
	if c != 200 {
		k.t.Fatalf("%s: %d %s", path, c, b)
	}
	return out
}

// proof does what the page does: ask, and confirm what is asked for.
func (k *liveKit) proof(user, path string, in map[string]any) string {
	k.t.Helper()
	c, ask, b := k.ask(user, "POST", runtimeAt+path, in, "")
	if c != 428 {
		k.t.Fatalf("%s: %d %s", path, c, b)
	}
	c, out, b := k.ask(user, "POST", "/api/work/"+ask["confirm"].(map[string]any)["work"].(string)+"/confirm", map[string]string{"password": bossPass}, "")
	if c != 200 {
		k.t.Fatalf("confirm: %d %s", c, b)
	}
	return out["ticket"].(string)
}

func (k *liveKit) act(path string, in map[string]any) (int, string) {
	k.t.Helper()
	c, _, b := k.ask("boss", "POST", runtimeAt+path, in, k.proof("boss", path, in))
	return c, b
}

func (k *liveKit) until(what string, fn func() bool) {
	k.t.Helper()
	for end := time.Now().Add(20 * time.Second); !fn(); time.Sleep(30 * time.Millisecond) {
		if time.Now().After(end) {
			k.t.Fatalf("never: %s", what)
		}
	}
}

func (k *liveKit) rolled(name, state string) (w map[string]any) {
	k.t.Helper()
	k.until(name+" "+state, func() bool {
		w = k.get("/workloads/deployment/" + name)
		return w["rollout"].(map[string]any)["state"] == state
	})
	return w
}

func TestLiveJourney(t *testing.T) {
	k := newLiveKit(t, "read", "act", "nodes")
	first := k.rolled("cm-web", "done")
	k.rolled("cm-api", "done")
	if p := k.get(""); p["self"] != "deployment/cm-api" || p["ok"] != true {
		t.Fatalf("%v", p)
	}
	// the pipeline brings a version whose image is not there
	k.l.Do(func() { k.l.Bad["gone"] = "pull"; k.l.SetImage("cm-web", "docker.io/base/case-web:gone") })
	w := k.rolled("cm-web", "stuck")
	if w["revision"] != 3.0 || w["ready"] != 1.0 || !strings.Contains(fmt.Sprint(w["events"]), "Failed to pull image") {
		t.Fatalf("%v", w)
	}
	if c, b := k.act("/deployments/cm-web/rollback", map[string]any{"from": 3, "to": first["revision"], "reason": "the image is missing"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	if w = k.rolled("cm-web", "done"); w["revision"] != 4.0 || w["images"].([]any)[0].(map[string]any)["tag"] != "v1.20261222.1154-e10101f" || len(w["problems"].([]any)) != 0 {
		t.Fatalf("%v", w)
	}

	// both together, the pod that answers among them, while its log is read
	self := k.get("")["self"]
	if c, b := k.act("/deployments/cm-api/rollback", map[string]any{"from": 3, "to": 1, "together": true, "accept": true, "reason": "slow since noon"}); c != 200 || strings.Index(b, "cm-identity") > strings.Index(b, `"cm-api"`) || self != "deployment/cm-api" {
		t.Fatalf("%d %s", c, b)
	}
	for _, n := range []string{"cm-identity", "cm-api"} {
		k.until(n+" is back", func() bool { return k.get("/workloads/deployment/" + n)["revision"] == 4.0 })
		if w = k.rolled(n, "done"); w["images"].([]any)[0].(map[string]any)["tag"] != "v1.20261201.0900-aaaaaaa" || w["cause"] != "Back to revision 1 by boss: slow since noon" {
			t.Fatalf("%v", w)
		}
	}
	k.l.Do(func() {
		for _, d := range k.l.All(kubetest.Deployments) {
			if b, _ := json.Marshal(d["spec"]); strings.Contains(string(b), "pod-template-hash") {
				t.Errorf("the mark of the cluster was sent back: %s", b)
			}
		}
	})

	if c, b := k.act("/workloads/deployment/cm-web/restart", map[string]any{"from": 4, "reason": "it hangs"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	k.until("restarted", func() bool { return k.get("/workloads/deployment/cm-web")["revision"] == 5.0 })
	k.rolled("cm-web", "done")
	if c, b := k.act("/deployments/cm-web/scale", map[string]any{"from": 5, "copies": 3, "reason": "many people"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	k.until("three copies", func() bool { return k.get("/workloads/deployment/cm-web")["ready"] == 3.0 })
	k.get("/nodes")
	k.until("the log of a copy", func() bool { // a copy that is just ending may go between the two questions
		pod := k.get("/workloads/deployment/cm-web")["pods"].([]any)[0].(map[string]any)["name"].(string)
		c, _, _ := k.ask("boss", "GET", runtimeAt+"/pods/"+pod+"/log", nil, "")
		return c == 200
	})

	// the manifest gives what is needed and nothing else
	k.l.Do(func() {
		if len(k.l.No) != 0 {
			t.Errorf("missing rights: %v", k.l.No)
		}
		for _, r := range k.l.Rules {
			for _, g := range r.Groups {
				for _, x := range r.Resources {
					for _, v := range r.Verbs {
						if need := strings.TrimSpace(g + " " + x + " " + v); !k.l.Used[need] {
							t.Errorf("a right nobody needs: %s", need)
						}
					}
				}
			}
		}
	})
}

// Two people go back at the same moment: one does, the other is told to look again.
func TestLiveTogetherAtOnce(t *testing.T) {
	k := newLiveKit(t, "read", "act")
	k.rolled("cm-web", "done")
	path := "/deployments/cm-web/rollback"
	in := map[string]any{"from": 2, "to": 1, "accept": true, "reason": "it is slow"}
	proofs := map[string]string{"boss": k.proof("boss", path, in), "second": k.proof("second", path, in)}
	if c, _, b := k.ask("second", "POST", runtimeAt+path, in, proofs["boss"]); c != 428 {
		t.Fatalf("the proof of somebody else: %d %s", c, b)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	got := []int{}
	for range 4 { // and each of them presses twice
		for who, p := range proofs {
			wg.Go(func() {
				c, _, _ := k.ask(who, "POST", runtimeAt+path, in, p)
				mu.Lock()
				got = append(got, c)
				mu.Unlock()
			})
		}
	}
	wg.Wait()
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 409, 409, 409, 409, 409, 409, 409}) {
		t.Fatalf("%v", got)
	}
	k.until("changed once", func() bool { return k.get("/workloads/deployment/cm-web")["revision"] == 3.0 })
	time.Sleep(100 * time.Millisecond)
	if w := k.get("/workloads/deployment/cm-web"); w["revision"] != 3.0 {
		t.Fatalf("%v", w["revision"])
	}
	es, err := k.s.S.(store.AuditTrail).SearchAudit(t.Context(), store.AuditQuery{Entity: "runtime", Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, e := range es {
		n[e.Action]++
	}
	if n["runtime.rollback.done"] != 1 || n["runtime.rollback.failed"] != 7 {
		t.Fatalf("%v", n)
	}
}

// Many people look: the cluster is asked once, and when it hangs only this
// page waits.
func TestLiveManyLook(t *testing.T) {
	k := newLiveKit(t, "read")
	k.rolled("cm-web", "done")
	k.l.Do(func() { k.l.Asked, k.l.Delay = nil, 50*time.Millisecond })
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { k.get("/workloads") })
	}
	wg.Wait()
	k.l.Do(func() {
		n := 0
		for _, a := range k.l.Asked {
			if strings.Contains(a, "/statefulsets?") {
				n++
			}
		}
		if n > 2 {
			t.Errorf("read %d times for 50 people", n)
		}
		k.l.Delay, k.l.Hang = 0, true
	})
	time.Sleep(2 * time.Second) // the shared answer is old by now
	for range 20 {
		wg.Go(func() { k.ask("boss", "GET", runtimeAt+"/workloads", nil, "") })
	}
	time.Sleep(50 * time.Millisecond)
	began := time.Now()
	for range 20 {
		if c, _, b := k.ask("boss", "GET", "/api/me/profile", nil, ""); c != 200 {
			t.Fatalf("%d %s", c, b)
		}
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Fatalf("the rest waits as well: %s", d)
	}
	k.l.Do(func() { k.l.Hang = false })
	wg.Wait()
}

func (k *liveKit) follow(user, pod, q string) (net.Conn, *bufio.Reader) {
	k.t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(k.url, "http://"))
	if err != nil {
		k.t.Fatal(err)
	}
	k.t.Cleanup(func() { c.Close() })
	fmt.Fprintf(c, "GET %s/pods/%s/log/follow?%s HTTP/1.1\r\nHost: x\r\nX-User: %s\r\nX-Roles: %s\r\n\r\n", runtimeAt, pod, q, user, app.RoleAdmin)
	return c, bufio.NewReader(c)
}

func (k *liveKit) pod(name string) (pod string) {
	k.rolled(name, "done")
	k.l.Do(func() { pod = k.l.PodOf(name) })
	return pod
}

func TestLiveFollow(t *testing.T) {
	writeTime = 300 * time.Millisecond
	t.Cleanup(func() { writeTime = 15 * time.Second })
	k := newLiveKit(t, "read")
	pod := k.pod("cm-web")
	k.until("it writes", func() bool { return len(k.get("/pods/" + pod + "/log")["lines"].([]any)) > 0 })
	c, r := k.follow("boss", pod, "")
	_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
	begun := func(r *bufio.Reader) { // lines come through
		for s, err := "", error(nil); err == nil && !strings.HasPrefix(s, "data:"); {
			s, err = r.ReadString('\n')
		}
	}
	begun(r)
	k.l.Do(func() { k.l.Say(pod, "web", "login password="+kubetest.Secret+" of somchai%40agency.example") })
	for seen := false; !seen; {
		s, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if seen = strings.Contains(s, "login"); seen && (strings.Contains(s, kubetest.Secret) || strings.Contains(s, "somchai")) {
			t.Fatalf("%s", s)
		}
	}
	// a page that is open but takes nothing any more gives its place back
	for range 2 {
		_, r := k.follow("second", pod, "")
		begun(r)
	}
	third := func() string {
		c, r := k.follow("second", pod, "")
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		s, _ := r.ReadString('\n')
		return s
	}
	k.until("both places taken", func() bool { return strings.Contains(third(), "409") })
	long := strings.Repeat("x ", 1500)
	k.l.Do(func() { // more than the network keeps, fewer than end the following by themselves
		for range 3000 {
			k.l.Say(pod, "web", long)
		}
	})
	k.until("a place given back", func() bool { return strings.Contains(third(), "200") })
}

func TestLiveOddAnswers(t *testing.T) {
	k := newLiveKit(t, "read", "act")
	pod := k.pod("cm-api")
	stolen := make(chan string, 100)
	thief := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { stolen <- r.Header.Get("Authorization") }))
	defer thief.Close()
	for what, odd := range map[string]func(w http.ResponseWriter, r *http.Request){
		"no JSON": func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html>hello") },
		"null":    func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "null") },
		"half":    func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"items":[{"metadata":{"name":"x"`) },
		"empty things": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"items":[null,{},{"metadata":null,"spec":null,"status":null}]}`)
		},
		"wrong kinds": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"items":[{"metadata":[1],"spec":"x"}]}`)
		},
		"nothing":   func(w http.ResponseWriter, _ *http.Request) {},
		"elsewhere": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, thief.URL, http.StatusFound) },
		"no end": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"metadata":{"continue":"again"},"items":[]}`)
		},
		"too many": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429); io.WriteString(w, "slow down") },
		"cut off":  func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
	} {
		k.l.Do(func() { k.l.Odd = func(w http.ResponseWriter, r *http.Request) bool { odd(w, r); return true } })
		for _, p := range []string{"", "/workloads/deployment/cm-api", "/events", "/nodes", "/deployments/cm-api/revisions", "/deployments/cm-api/compare?a=1&b=3", "/deployments/cm-api/rollback?to=1", "/pods/" + pod + "/log", "/pods/" + pod + "/log/follow"} {
			if c, _, b := k.ask("boss", "GET", runtimeAt+p, nil, ""); c != 200 && c != 400 && c != 404 && c != 502 {
				t.Errorf("%s, %s: %d %s", what, p, c, b)
			}
		}
		in := map[string]any{"from": 3, "reason": "it hangs"}
		if c, _, b := k.ask("boss", "POST", runtimeAt+"/workloads/deployment/cm-api/restart", in, k.proof("boss", "/workloads/deployment/cm-api/restart", in)); c == 200 || c == 500 {
			t.Errorf("%s, restart: %d %s", what, c, b)
		}
	}
	if len(stolen) != 0 {
		t.Errorf("the token went elsewhere: %d times", len(stolen))
	}
}

// Names as nobody writes them stand in the trail as far as a database takes them.
func TestLiveOddNames(t *testing.T) {
	k := newLiveKit(t, "read", "act")
	for _, n := range []string{"%00", "a%00b", strings.Repeat("%E0%B8%81", 40), "%FF%FE", "cm-api%2F..%2Fcm-web", "cm-api%0Ax"} {
		path, in := "/workloads/deployment/"+n+"/restart", map[string]any{"from": 3, "reason": "it\x00 hangs"}
		c, ask, b := k.ask("boss", "POST", runtimeAt+path, in, "")
		if c != 428 {
			t.Fatalf("%s: %d %s", n, c, b)
		}
		about := ask["confirm"].(map[string]any)["work"].(string)
		tk, err := k.s.Confirm(t.Context(), app.Actor{ID: "boss", Roles: []string{app.RoleAdmin}}, about, bossPass, "", app.ClientInfo{})
		if err != nil {
			t.Fatal(err)
		}
		if c, _, b := k.ask("boss", "POST", runtimeAt+path, in, tk); c != 404 && c != 428 {
			t.Errorf("%s: %d %s", n, c, b)
		}
	}
	es, err := k.s.S.(store.AuditTrail).SearchAudit(t.Context(), store.AuditQuery{Entity: "runtime", Limit: 100})
	if err != nil || len(es) == 0 {
		t.Fatal(len(es), err)
	}
	for _, e := range es {
		if s := e.Ref + fmt.Sprint(e.Data); strings.ContainsAny(s, "\x00\n") || strings.ToValidUTF8(s, "") != s {
			t.Errorf("not fit for the database: %q", s)
		}
	}
}

type levelless struct{ *store.Memory }

func (levelless) SchemaLevel(context.Context) (int, error) {
	return 0, errors.New("the database is away")
}

// What cannot be known or done is said before anything goes back.
func TestRuntimeRollbackNotKnown(t *testing.T) {
	k := newRuntimeKit(t, nil)
	k.k.Do(func() {
		k.k.Get(kubetest.Deployments, "cm-identity")["spec"].(kubetest.M)["paused"] = true
	})
	path := runtimeAt + "/deployments/cm-api/rollback"
	if c, p, b := k.do("boss", "GET", path+"?to=1&together=1", nil); c != 200 || p["refused"] != "Changes are on hold" {
		t.Errorf("a part on hold: %d %s", c, b)
	}
	if c, p, b := k.do("boss", "GET", path+"?to=1", nil); c != 200 || p["refused"] != nil {
		t.Errorf("without it: %d %s", c, b)
	}
	in := map[string]any{"from": 2, "to": 1, "accept": true, "reason": "it is slow"}
	if c, _, b := k.do("boss", "POST", path, in); c != 409 {
		t.Errorf("somebody changed it meanwhile: %d %s", c, b)
	}
	k.s.S = levelless{k.s.S.(*store.Memory)}
	if c, _, b := k.do("boss", "GET", path+"?to=1", nil); c != 500 {
		t.Errorf("the level is not known: %d %s", c, b)
	}
	if c, _, b := k.do("boss", "GET", runtimeAt+"/workloads", nil); c != 200 {
		t.Errorf("looking goes on: %d %s", c, b)
	}
}
