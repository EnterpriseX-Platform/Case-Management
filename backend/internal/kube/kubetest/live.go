package kubetest

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Live is a small cluster that moves: what is patched is put in place pod by
// pod, pods come up slowly, some never do, and logs go on. Server (kubetest.go)
// answers from fixed objects; this one is for whole journeys and for looking at
// the page without a cluster (see run/main.go).
//
// It is strict where Kubernetes 1.31 is: paths, the kinds of patches, selectors,
// options of logs, and the rights of deploy/k8s/runtime-access.yaml.
type Live struct {
	Token string
	Rules []Rule        // nil: everything is allowed
	Slow  time.Duration // from the start of a pod until it is ready
	Bad   map[string]string
	// Delay holds every answer back, Hang never gives one, Odd may answer instead.
	Delay time.Duration
	Hang  bool
	Odd   func(w http.ResponseWriter, r *http.Request) bool

	mu    sync.Mutex
	lists map[string]map[string]M // path of the list -> name -> object
	logs  map[string][]string     // pod/container
	rv    int
	pods  int
	Asked []string
	Used  map[string]bool // rights that were needed: "apps deployments patch"
	No    []string        // and what was refused for want of one
	Peak  int             // most requests at one time
	now   int
}

// Rule is one of a Role. No names: all of them.
type Rule struct{ Groups, Resources, Names, Verbs []string }

var ruleText = regexp.MustCompile(`(?s)apiGroups:\s*\[([^\]]*)\][\s,]*resources:\s*\[([^\]]*)\][\s,]*(?:resourceNames:\s*\[([^\]]*)\][\s,]*)?verbs:\s*\[([^\]]*)\]`)

// Rights reads the rules out of a manifest, for the parts that were applied
// (the label case-management.io/access).
func Rights(manifest string, parts ...string) []Rule {
	words := func(s string) (out []string) {
		for _, x := range strings.Split(s, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, strings.Trim(x, `"`))
			}
		}
		return out
	}
	out := []Rule{}
	for _, doc := range strings.Split(manifest, "\n---") {
		if !slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(doc, "case-management.io/access: "+p+" }") }) {
			continue
		}
		for _, m := range ruleText.FindAllStringSubmatch(doc, -1) {
			out = append(out, Rule{words(m[1]), words(m[2]), words(m[3]), words(m[4])})
		}
	}
	return out
}

func NewLive() *Live {
	l := &Live{Token: "token-one", Slow: 2 * time.Second, Bad: map[string]string{}, lists: map[string]map[string]M{}, logs: map[string][]string{}, Used: map[string]bool{}, rv: 5000}
	for _, p := range []string{Deployments, Stateful, ReplicaSets, Pods, Events, Scalers, Nodes} {
		l.lists[p] = map[string]M{}
	}
	return l
}

// Do works on the objects under the lock.
func (l *Live) Do(fn func()) { l.mu.Lock(); defer l.mu.Unlock(); fn() }

// Put adds or replaces an object; call it inside Do.
func (l *Live) Put(list string, o M) M {
	l.rv++
	meta(o)["resourceVersion"] = strconv.Itoa(l.rv)
	l.lists[list][meta(o)["name"].(string)] = o
	return o
}

func (l *Live) Get(list, name string) M { return l.lists[list][name] }
func (l *Live) All(list string) []M {
	return slices.SortedFunc(maps.Values(l.lists[list]), func(a, b M) int { return strings.Compare(meta(a)["name"].(string), meta(b)["name"].(string)) })
}

// Add makes a deployment that ran each of the images in turn, the last one now.
func (l *Live) Add(name, container, more string, copies int, change func(M), images ...string) {
	var t M
	for i, img := range images {
		t = Template(name, container, img, "1Gi")
		if change != nil {
			change(t)
		}
		if i < len(images)-1 {
			r := Set(name, hash(t), i+1, t, "")
			l.Put(ReplicaSets, r)
		}
	}
	d := Deploy(name, more, len(images)-1, copies, t)
	d["status"] = M{}
	l.Put(Deployments, d)
}

// hash makes the end of a name as Kubernetes does.
func hash(t M) string {
	b, _ := json.Marshal(t)
	h := fnv.New32a()
	h.Write(b)
	return safe(fmt.Sprint(h.Sum32()))
}

func safe(s string) string {
	const letters = "bcdfghjklmnpqrstvwxz2456789"
	out := []byte(s)
	for i, c := range out {
		out[i] = letters[int(c)%len(letters)]
	}
	return string(out)
}

func num(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
func when(v any) time.Time     { t, _ := time.Parse(time.RFC3339, fmt.Sprint(v)); return t }

const (
	revisionKey = "deployment.kubernetes.io/revision"
	historyKey  = "deployment.kubernetes.io/revision-history"
)

// Run lets the controllers and the pods work until done.
func (l *Live) Run(done <-chan struct{}, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			l.Do(l.Step)
		}
	}
}

// Step is one round of all controllers.
func (l *Live) Step() {
	now := time.Now()
	for _, d := range l.All(Deployments) {
		l.deployment(d, now)
	}
	for _, s := range l.All(Stateful) {
		l.stateful(s, now)
	}
	for _, p := range l.All(Pods) {
		l.pod(p, now)
	}
}

func owned(o M, uid any) bool {
	rs, _ := at(o, "metadata", "ownerReferences").([]any)
	return len(rs) > 0 && rs[0].(M)["uid"] == uid
}

func (l *Live) podsOf(uid any) (out []M) {
	for _, p := range l.All(Pods) {
		if owned(p, uid) && meta(p)["deletionTimestamp"] == nil {
			out = append(out, p)
		}
	}
	return out
}

func ready(p M) bool {
	cs, _ := at(p, "status", "conditions").([]any)
	return len(cs) > 0 && cs[0].(M)["status"] == "True"
}

func (l *Live) deployment(d M, now time.Time) {
	name, uid, spec, was := meta(d)["name"].(string), meta(d)["uid"], d["spec"].(M), clone(d["status"].(M))
	notes, _ := meta(d)["annotations"].(M)
	if notes == nil {
		notes = M{}
		meta(d)["annotations"] = notes
	}
	var sets []M
	var newest M
	most := 0
	for _, r := range l.All(ReplicaSets) {
		if !owned(r, uid) {
			continue
		}
		sets = append(sets, r)
		t := clone(at(r, "spec", "template").(M))
		delete(at(t, "metadata", "labels").(M), "pod-template-hash")
		if reflect.DeepEqual(t, clone(spec["template"].(M))) {
			newest = r
		} else {
			most = max(most, num(at(r, "metadata", "annotations", revisionKey)))
		}
	}
	paused := spec["paused"] == true
	if newest == nil && !paused {
		t := clone(spec["template"].(M))
		h := hash(t)
		newest = Set(name, h, most+1, t, "")
		meta(newest)["creationTimestamp"] = stamp(now)
		l.Put(ReplicaSets, newest)
		sets = append(sets, newest)
	}
	want := num(spec["replicas"])
	surge, less := (want+3)/4, want/4
	if at(spec, "strategy", "type") == "Recreate" {
		surge, less = 0, want
	}
	sum := func(which func(r M) bool, count func(M) int) (n int) {
		for _, r := range sets {
			if which(r) {
				n += count(r)
			}
		}
		return n
	}
	any1, old := func(M) bool { return true }, func(r M) bool { return newest == nil || meta(r)["name"] != meta(newest)["name"] }
	copies := func(r M) int { return num(at(r, "spec", "replicas")) }
	alive := func(r M) int { return len(l.podsOf(meta(r)["uid"])) }
	up := func(r M) int {
		n := 0
		for _, p := range l.podsOf(meta(r)["uid"]) {
			if ready(p) {
				n++
			}
		}
		return n
	}
	if newest != nil && !paused {
		a := at(newest, "metadata", "annotations").(M)
		if no := num(a[revisionKey]); no < most+1 {
			if h := fmt.Sprint(a[historyKey]); a[historyKey] != nil {
				a[historyKey] = h + "," + strconv.Itoa(no)
			} else {
				a[historyKey] = strconv.Itoa(no)
			}
			a[revisionKey] = strconv.Itoa(most + 1)
		}
		for k, v := range notes { // all of them, as the real one does: also a cause of long ago
			if k != revisionKey && k != historyKey && k != "kubectl.kubernetes.io/last-applied-configuration" {
				a[k] = v
			}
		}
		notes[revisionKey] = a[revisionKey]
		if have := copies(newest); have > want {
			newest["spec"].(M)["replicas"] = want
		} else if room := want + surge - sum(any1, copies); have < want && room > 0 && (at(spec, "strategy", "type") != "Recreate" || sum(old, alive) == 0) {
			newest["spec"].(M)["replicas"] = min(want, have+room)
		}
		// so many of the old may go; those that never got ready go first
		spare := sum(any1, copies) - (want - less) - (copies(newest) - up(newest))
		take := func(can int, count func(M) int) {
			for _, r := range sets {
				if n := min(count(r), can, spare); old(r) && n > 0 {
					r["spec"].(M)["replicas"] = copies(r) - n
					can, spare = can-n, spare-n
				}
			}
		}
		take(want+surge, func(r M) int { return copies(r) - up(r) })
		take(sum(any1, up)-(want-less), copies)
	}
	for _, r := range sets {
		ps := l.podsOf(meta(r)["uid"])
		for i := len(ps); i < copies(r); i++ {
			l.pods++
			img := at(r, "spec", "template", "spec", "containers").([]any)[0].(M)
			p := Pod(name, meta(r)["name"].(string), safe(fmt.Sprintf("%05d", 73219+l.pods*7)), img["name"].(string), img["image"].(string), "k3s-1")
			meta(p)["creationTimestamp"] = stamp(now)
			p["status"] = M{"phase": "Pending"}
			l.Put(Pods, p)
		}
		for i := copies(r); i < len(ps); i++ {
			meta(ps[i])["deletionTimestamp"] = stamp(now)
		}
	}
	st := M{"observedGeneration": meta(d)["generation"]}
	put := func(k string, n int) {
		if n != 0 { // a zero is left out, as the real one does
			st[k] = float64(n)
		}
	}
	put("replicas", sum(any1, alive))
	put("readyReplicas", sum(any1, up))
	put("availableReplicas", sum(any1, up))
	put("unavailableReplicas", max(want-sum(any1, up), 0))
	if newest != nil {
		put("updatedReplicas", alive(newest))
	}
	cond := func(kind, status, reason, msg string) M {
		out := M{"type": kind, "status": status, "reason": reason, "message": msg, "lastUpdateTime": stamp(now), "lastTransitionTime": stamp(now)}
		cs, _ := was["conditions"].([]any)
		for _, x := range cs {
			if c := x.(M); c["type"] == kind && c["status"] == status {
				out["lastTransitionTime"] = c["lastTransitionTime"]
				if c["reason"] == reason && c["message"] == msg {
					out["lastUpdateTime"] = c["lastUpdateTime"]
				}
			}
		}
		return out
	}
	av := cond("Available", "True", "MinimumReplicasAvailable", "Deployment has minimum availability.")
	if sum(any1, up) < want-less {
		av = cond("Available", "False", "MinimumReplicasUnavailable", "Deployment does not have minimum availability.")
	}
	pr := cond("Progressing", "Unknown", "DeploymentPaused", "Deployment is paused")
	if newest != nil && !paused {
		set := meta(newest)["name"]
		pr = cond("Progressing", "True", "ReplicaSetUpdated", fmt.Sprintf(`ReplicaSet "%s" is progressing. %d/%d/%d`, set, sum(any1, alive), alive(newest), up(newest)))
		switch dead := num(spec["progressDeadlineSeconds"]); {
		case up(newest) >= want && sum(old, alive) == 0:
			pr = cond("Progressing", "True", "NewReplicaSetAvailable", fmt.Sprintf(`ReplicaSet "%s" has successfully progressed.`, set))
		case now.Sub(when(pr["lastUpdateTime"])) > time.Duration(dead)*time.Second, progressing(was)["reason"] == "ProgressDeadlineExceeded" && was["observedGeneration"] == st["observedGeneration"]:
			pr = cond("Progressing", "False", "ProgressDeadlineExceeded", fmt.Sprintf(`ReplicaSet "%s" has timed out progressing.`, set))
		}
	}
	st["conditions"] = []any{av, pr}
	if !reflect.DeepEqual(clone(st), was) {
		d["status"] = clone(st)
		l.Put(Deployments, d)
	}
}

func progressing(st M) M {
	cs, _ := st["conditions"].([]any)
	if len(cs) < 2 {
		return M{}
	}
	return cs[1].(M)
}

func (l *Live) stateful(s M, now time.Time) {
	name, want := meta(s)["name"].(string), hash(at(s, "spec", "template").(M))
	n := name + "-0"
	p := l.Get(Pods, n)
	if p != nil && at(p, "metadata", "labels", "controller-revision-hash") != want {
		if meta(p)["deletionTimestamp"] == nil {
			meta(p)["deletionTimestamp"] = stamp(now)
		}
	} else if p == nil {
		c := at(s, "spec", "template", "spec", "containers").([]any)[0].(M)
		p = Pod(name, name, "0", c["name"].(string), c["image"].(string), "k3s-1")
		meta(p)["ownerReferences"] = []any{M{"apiVersion": "apps/v1", "kind": "StatefulSet", "name": name, "uid": meta(s)["uid"], "controller": true}}
		meta(p)["labels"] = M{"app": name, "controller-revision-hash": want}
		meta(p)["creationTimestamp"] = stamp(now)
		p["status"] = M{"phase": "Pending"}
		l.Put(Pods, p)
	}
	st := M{"observedGeneration": meta(s)["generation"], "replicas": 1.0, "currentRevision": want, "updateRevision": want}
	if at(p, "metadata", "labels", "controller-revision-hash") == want {
		st["updatedReplicas"] = 1.0
	}
	if ready(p) {
		st["readyReplicas"], st["availableReplicas"] = 1.0, 1.0
	}
	s["status"] = clone(st)
}

// pod is what the kubelet does: starts it, or does not get it started.
func (l *Live) pod(p M, now time.Time) {
	m, n := meta(p), meta(p)["name"].(string)
	if m["deletionTimestamp"] != nil {
		if now.Sub(when(m["deletionTimestamp"])) > time.Second {
			delete(l.lists[Pods], n)
		}
		return
	}
	c := at(p, "spec", "containers").([]any)[0].(M)
	img, k := c["image"].(string), fmt.Sprint(n, "/", c["name"])
	how, age, born := "", now.Sub(when(m["creationTimestamp"])), m["creationTimestamp"]
	for part, x := range l.Bad {
		if strings.Contains(img, part) {
			how = x
		}
	}
	st := M{"phase": "Pending", "startTime": born}
	one := M{"name": c["name"], "image": img, "ready": false, "started": false, "restartCount": 0.0, "state": M{"waiting": M{"reason": "ContainerCreating"}}, "lastState": M{}}
	is := "False"
	switch {
	case age < l.Slow/2:
	case how == "pull": // the kubelet goes back and forth between the two
		why := map[bool]string{true: "ErrImagePull", false: "ImagePullBackOff"}[now.Second()%4 == 0]
		one["state"] = M{"waiting": M{"reason": why, "message": fmt.Sprintf("Back-off pulling image %q", img)}}
		l.event(p, "Warning", "Failed", fmt.Sprintf("Failed to pull image %q: rpc error: code = NotFound desc = failed to pull and unpack image: not found", img), now)
	case how == "oom": // runs a second, then is killed, with a longer and longer pause
		times := min(int(age/time.Second), 12)
		end := M{"exitCode": 137.0, "reason": "OOMKilled", "startedAt": born, "finishedAt": stamp(now.Add(-time.Second))}
		st["phase"], one["restartCount"], one["lastState"] = "Running", float64(times), M{"terminated": end}
		one["state"] = M{"waiting": M{"reason": "CrashLoopBackOff", "message": "back-off 40s restarting failed container"}}
		l.logs[k+"/previous"] = []string{now.UTC().Format(time.RFC3339Nano) + " fatal: out of memory"}
		l.event(p, "Warning", "BackOff", "Back-off restarting failed container", now)
	default:
		st["phase"], one["started"] = "Running", true
		one["state"] = M{"running": M{"startedAt": stamp(when(born).Add(l.Slow / 2))}}
		if len(l.logs[k]) < 100_000 {
			l.logs[k] = append(l.logs[k], fmt.Sprintf("%s level=INFO msg=beat no=%d", now.UTC().Format(time.RFC3339Nano), len(l.logs[k])+1))
		}
		if age >= l.Slow && how != "never" {
			is, one["ready"] = "True", true
		}
	}
	st["conditions"] = []any{M{"type": "Ready", "status": is, "lastProbeTime": nil, "lastTransitionTime": born}, M{"type": "PodScheduled", "status": "True", "lastTransitionTime": born}}
	st["containerStatuses"] = []any{one}
	if !reflect.DeepEqual(clone(st), clone(p["status"].(M))) {
		p["status"] = clone(st)
		l.Put(Pods, p)
	}
}

func (l *Live) event(p M, kind, reason, msg string, now time.Time) {
	n := fmt.Sprintf("%s.%s", meta(p)["name"], strings.ToLower(reason))
	e := l.Get(Events, n)
	if e == nil {
		e = M{"metadata": M{"name": n, "creationTimestamp": stamp(now)}, "involvedObject": M{"kind": "Pod", "name": meta(p)["name"]}, "reason": reason, "message": msg, "type": kind, "count": 0.0, "eventTime": nil}
	}
	e["count"], e["lastTimestamp"] = float64(num(e["count"])+1), stamp(now)
	l.Put(Events, e)
}

// Say writes a line into the log of a container.
func (l *Live) Say(pod, container, text string) {
	k := pod + "/" + container
	l.logs[k] = append(l.logs[k], time.Now().UTC().Format(time.RFC3339Nano)+" "+text)
}

// SetLog replaces a log by raw lines, which start with their time.
func (l *Live) SetLog(pod, container string, lines []string) { l.logs[pod+"/"+container] = lines }

// ---- the API

func (l *Live) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	l.Asked = append(l.Asked, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+r.Header.Get("Content-Type"))
	l.now++
	l.Peak = max(l.Peak, l.now)
	delay, hang, odd := l.Delay, l.Hang, l.Odd
	l.mu.Unlock()
	defer l.Do(func() { l.now-- })
	for ; hang; l.Do(func() { hang = l.Hang }) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
	select {
	case <-r.Context().Done():
		return
	case <-time.After(delay):
	}
	if odd != nil && odd(w, r) {
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+l.Token {
		fail(w, 401, "Unauthorized", "Unauthorized")
		return
	}
	if r.URL.Path == "/version" {
		_ = json.NewEncoder(w).Encode(M{"major": "1", "minor": "31", "gitVersion": "v1.31.4+k3s1"})
		return
	}
	group, resource, name, sub, list := place(r.URL.Path)
	if resource == "" {
		http.Error(w, "404 page not found", 404)
		return
	}
	verb := map[string]string{"GET": "get", "PATCH": "patch", "POST": "create", "PUT": "update", "DELETE": "delete"}[r.Method]
	if verb == "get" && name == "" {
		verb = "list"
	}
	what := strings.TrimSuffix(resource+"/"+sub, "/")
	need, ok := strings.TrimSpace(group+" "+what+" "+verb), l.may(group, what, name, verb)
	l.Do(func() {
		if l.Used[need] = true; !ok {
			l.No = append(l.No, need+" "+name)
		}
	})
	if !ok {
		fail(w, 403, "Forbidden", fmt.Sprintf(`%s is forbidden: User "system:serviceaccount:cm:cm-runtime" cannot %s resource %q in API group %q in the namespace "cm"`, resource, verb, what, group))
		return
	}
	if group == "metrics.k8s.io" {
		l.metrics(w, resource)
		return
	}
	if verb == "list" {
		l.list(w, r, list)
		return
	}
	if sub == "log" {
		l.log(w, r, name)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	o := l.lists[list][name]
	switch {
	case l.lists[list] == nil:
		http.Error(w, "404 page not found", 404)
	case o == nil:
		fail(w, 404, "NotFound", fmt.Sprintf("%s %q not found", resource, name))
	case verb == "get":
		_ = json.NewEncoder(w).Encode(o)
	case verb == "patch":
		l.patch(w, r, list, o)
	default:
		fail(w, 405, "MethodNotAllowed", "the server does not allow this method on the requested resource")
	}
}

// place takes an address apart: /api/v1/… or /apis/<group>/<version>/…
func place(path string) (group, resource, name, sub, list string) {
	ps := strings.Split(strings.Trim(path, "/"), "/")
	head := 2
	if ps[0] == "apis" && len(ps) > 2 {
		group, head = ps[1], 3
	} else if ps[0] != "api" {
		return
	}
	if len(ps) > head+2 && ps[head] == "namespaces" {
		head += 2
	}
	if len(ps) <= head {
		return
	}
	resource, list = ps[head], "/"+strings.Join(ps[:head+1], "/")
	if len(ps) > head+1 {
		name = ps[head+1]
	}
	if len(ps) > head+2 {
		sub = ps[head+2]
	}
	return
}

func (l *Live) may(group, resource, name, verb string) bool {
	return l.Rules == nil || slices.ContainsFunc(l.Rules, func(r Rule) bool {
		return slices.Contains(r.Groups, group) && slices.Contains(r.Resources, resource) && slices.Contains(r.Verbs, verb) && (len(r.Names) == 0 || slices.Contains(r.Names, name))
	})
}

func (l *Live) metrics(w http.ResponseWriter, resource string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	items := []M{}
	if resource == "nodes" {
		for _, n := range l.All(Nodes) {
			items = append(items, M{"metadata": M{"name": meta(n)["name"]}, "usage": M{"cpu": "812m", "memory": "9000000Ki"}})
		}
	} else {
		for _, p := range l.All(Pods) {
			if ready(p) {
				items = append(items, M{"metadata": M{"name": meta(p)["name"]}, "containers": []M{{"name": at(p, "spec", "containers").([]any)[0].(M)["name"], "usage": M{"cpu": "12345678n", "memory": "131072Ki"}}}})
			}
		}
	}
	_ = json.NewEncoder(w).Encode(M{"kind": "List", "items": items})
}

func (l *Live) list(w http.ResponseWriter, r *http.Request, list string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lists[list] == nil {
		http.Error(w, "404 page not found", 404)
		return
	}
	q, items := r.URL.Query(), []M{}
	field := q.Get("fieldSelector")
	name, byName := strings.CutPrefix(field, "metadata.name=")
	if field != "" && !byName {
		fail(w, 400, "BadRequest", fmt.Sprintf("%q is not a known field selector", field))
		return
	}
	for _, o := range l.All(list) {
		if (!byName || meta(o)["name"] == name) && fits(q.Get("labelSelector"), meta(o)["labels"]) {
			items = append(items, o)
		}
	}
	size, _ := strconv.Atoi(q.Get("limit"))
	from, _ := strconv.Atoi(q.Get("continue"))
	m := M{"resourceVersion": strconv.Itoa(l.rv)}
	items = items[min(from, len(items)):]
	if size > 0 && size < len(items) {
		m["continue"], m["remainingItemCount"] = strconv.Itoa(from+size), len(items)-size
		items = items[:size]
	}
	_ = json.NewEncoder(w).Encode(M{"kind": "List", "metadata": m, "items": items})
}

// patch takes the JSON patch of RFC 6902 with what is used here: add, replace, test.
func (l *Live) patch(w http.ResponseWriter, r *http.Request, list string, o M) {
	if r.Header.Get("Content-Type") != "application/json-patch+json" {
		fail(w, 415, "UnsupportedMediaType", "the body of the request was in an unknown format - accepted media types include: application/json-patch+json, application/merge-patch+json, application/strategic-merge-patch+json, application/apply-patch+yaml")
		return
	}
	var ops []struct {
		Op, Path string
		Value    any
	}
	if json.NewDecoder(r.Body).Decode(&ops) != nil {
		fail(w, 400, "BadRequest", "error decoding patch")
		return
	}
	next := clone(o)
	for _, x := range ops {
		ps := strings.Split(strings.TrimPrefix(x.Path, "/"), "/")
		for i := range ps {
			ps[i], _ = url.PathUnescape(ps[i])
			ps[i] = strings.ReplaceAll(strings.ReplaceAll(ps[i], "~1", "/"), "~0", "~")
		}
		in, _ := at(next, ps[:len(ps)-1]...).(M)
		last := ps[len(ps)-1]
		have, ok := in[last]
		if in == nil || x.Op != "add" && !ok || x.Op == "test" && !reflect.DeepEqual(have, x.Value) {
			fail(w, 422, "Invalid", "the server rejected our request due to an error in our request")
			return
		}
		if x.Op != "test" {
			in[last] = x.Value
		}
	}
	next = clone(next)
	labels, _ := at(next, "spec", "template", "metadata", "labels").(M)
	for k, v := range at(next, "spec", "selector", "matchLabels").(M) {
		if labels[k] != v {
			fail(w, 422, "Invalid", fmt.Sprintf(`Deployment.apps %q is invalid: spec.template.metadata.labels: Invalid value: `+"`selector` does not match template `labels`", meta(o)["name"]))
			return
		}
	}
	if n, _ := at(next, "spec", "replicas").(float64); n < 0 {
		fail(w, 422, "Invalid", "spec.replicas: Invalid value: must be greater than or equal to 0")
		return
	}
	if !reflect.DeepEqual(next["spec"], clone(o)["spec"]) {
		meta(next)["generation"] = float64(num(meta(o)["generation"]) + 1)
	}
	l.Put(list, next)
	_ = json.NewEncoder(w).Encode(next)
}

func (l *Live) log(w http.ResponseWriter, r *http.Request, pod string) {
	q := r.URL.Query()
	k := pod + "/" + q.Get("container")
	l.mu.Lock()
	p := l.lists[Pods][pod]
	if p == nil {
		l.mu.Unlock()
		fail(w, 404, "NotFound", fmt.Sprintf("pods %q not found", pod))
		return
	}
	c := at(p, "spec", "containers").([]any)[0].(M)["name"]
	if q.Get("previous") == "true" {
		k += "/previous"
	}
	lines, ok := l.logs[k]
	lines = slices.Clone(lines)
	l.mu.Unlock()
	switch {
	case c != q.Get("container"):
		fail(w, 400, "BadRequest", fmt.Sprintf("container %s is not valid for pod %s", q.Get("container"), pod))
		return
	case q.Has("sinceTime") && q.Has("sinceSeconds"):
		fail(w, 422, "Invalid", "at most one of `sinceTime` or `sinceSeconds` may be specified")
		return
	case !ok && q.Get("previous") == "true":
		fail(w, 400, "BadRequest", fmt.Sprintf("previous terminated container %q in pod %q not found", c, pod))
		return
	case !ok:
		fail(w, 400, "BadRequest", fmt.Sprintf("container %q in pod %q is waiting to start: ContainerCreating", c, pod))
		return
	}
	seen := len(lines)
	since, err := time.Parse(time.RFC3339, q.Get("sinceTime"))
	if n, e := strconv.Atoi(q.Get("sinceSeconds")); e == nil {
		since, err = time.Now().Add(-time.Duration(n)*time.Second), nil
	}
	if err == nil {
		lines = slices.DeleteFunc(lines, func(x string) bool {
			t, _, _ := strings.Cut(x, " ")
			at, _ := time.Parse(time.RFC3339Nano, t)
			return at.Before(since)
		})
	}
	if n, err := strconv.Atoi(q.Get("tailLines")); err == nil && n < len(lines) {
		lines = lines[len(lines)-n:]
	}
	w.Header().Set("Content-Type", "text/plain")
	for _, x := range lines {
		fmt.Fprintln(w, x)
	}
	if q.Get("follow") != "true" {
		return
	}
	// the head of the answer goes out with the first line, not before: a quiet
	// container lets whoever asked wait
	if len(lines) > 0 {
		w.(http.Flusher).Flush()
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
		l.mu.Lock()
		more, here := l.logs[k], l.lists[Pods][pod] != nil
		more = slices.Clone(more[min(seen, len(more)):])
		l.mu.Unlock()
		for _, x := range more {
			fmt.Fprintln(w, x)
		}
		if seen += len(more); len(more) > 0 {
			w.(http.Flusher).Flush()
		}
		if !here {
			return
		}
	}
}
