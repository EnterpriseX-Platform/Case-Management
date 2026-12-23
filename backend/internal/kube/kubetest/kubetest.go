// Package kubetest is a small API server that answers like Kubernetes 1.31,
// for tests: selectors, pages, the errors of the real one, JSON patches with
// their guard, and what the deployment controller does with a new template.
package kubetest

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type M = map[string]any

// Server holds the objects by the path of their list.
type Server struct {
	*httptest.Server
	mu        sync.Mutex
	Token     string            // the one that counts now
	Lists     map[string][]M    // "/apis/apps/v1/namespaces/cm/deployments" -> objects
	Logs      map[string]string // "pod/container" and "pod/container/previous" -> text
	Refuse    map[string]bool   // lists this account may not read
	Missing   map[string]bool   // APIs that are not installed
	Asked     []string          // METHOD path?query
	Patches   [][]byte
	Before    func(s *Server) // runs once before the next patch is applied: somebody else changes something
	PageSize  int
	rv, tail  int
	TokenFile string
	CAFile    string
}

const (
	NS          = "cm"
	Deployments = "/apis/apps/v1/namespaces/cm/deployments"
	Stateful    = "/apis/apps/v1/namespaces/cm/statefulsets"
	ReplicaSets = "/apis/apps/v1/namespaces/cm/replicasets"
	Pods        = "/api/v1/namespaces/cm/pods"
	Events      = "/api/v1/namespaces/cm/events"
	Scalers     = "/apis/autoscaling/v2/namespaces/cm/horizontalpodautoscalers"
	PodMetrics  = "/apis/metrics.k8s.io/v1beta1/namespaces/cm/pods"
	NodeMetrics = "/apis/metrics.k8s.io/v1beta1/nodes"
	Nodes       = "/api/v1/nodes"
	Secret      = "s3cret-value-of-a-variable" // must never come out
)

// New starts it with TLS and writes the token and the certificate as the
// kubelet does.
func New(t testing.TB) *Server {
	s := &Server{Token: "token-one", Lists: map[string][]M{}, Logs: map[string]string{}, Refuse: map[string]bool{}, Missing: map[string]bool{}, rv: 1000}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	dir := t.TempDir()
	s.TokenFile, s.CAFile = filepath.Join(dir, "token"), filepath.Join(dir, "ca.crt")
	s.WriteToken(t, s.Token)
	crt := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	if err := os.WriteFile(s.CAFile, crt, 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *Server) WriteToken(t testing.TB, tok string) {
	if err := os.WriteFile(s.TokenFile, []byte(tok+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Do changes the objects under the lock.
func (s *Server) Do(fn func()) { s.mu.Lock(); defer s.mu.Unlock(); fn() }

func at(o M, path ...string) any {
	var v any = o
	for _, p := range path {
		m, _ := v.(M)
		v = m[p]
	}
	return v
}

func meta(o M) M { m, _ := o["metadata"].(M); return m }

// Get finds an object; call it inside Do or when nothing else runs.
func (s *Server) Get(list, name string) M {
	for _, o := range s.Lists[list] {
		if meta(o)["name"] == name {
			return o
		}
	}
	return nil
}

func fail(w http.ResponseWriter, code int, reason, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(M{"kind": "Status", "apiVersion": "v1", "metadata": M{}, "status": "Failure", "message": msg, "reason": reason, "code": code})
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := r.URL.Path
	s.Asked = append(s.Asked, r.Method+" "+path+"?"+r.URL.RawQuery)
	if r.Header.Get("Authorization") != "Bearer "+s.Token {
		fail(w, 401, "Unauthorized", "Unauthorized")
		return
	}
	if path == "/version" {
		_ = json.NewEncoder(w).Encode(M{"major": "1", "minor": "31", "gitVersion": "v1.31.4+k3s1"})
		return
	}
	for p := range s.Missing {
		if strings.HasPrefix(path, p) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(404)
			fmt.Fprintln(w, "404 page not found")
			return
		}
	}
	list, name, sub := path, "", ""
	if _, ok := s.Lists[list]; !ok {
		i := strings.LastIndex(path, "/")
		if list, name = path[:i], path[i+1:]; name == "log" {
			i = strings.LastIndex(list, "/")
			list, name, sub = list[:i], list[i+1:], "log"
		}
	}
	kind := list[strings.LastIndex(list, "/")+1:]
	if s.Refuse[list] || !strings.Contains(list, "/namespaces/"+NS+"/") && !strings.HasSuffix(list, "/nodes") {
		fail(w, 403, "Forbidden", fmt.Sprintf(`%s is forbidden: User "system:serviceaccount:cm:cm-runtime" cannot %s resource "%s"`, kind, strings.ToLower(r.Method), kind))
		return
	}
	if name == "" {
		s.list(w, r, list)
		return
	}
	o := s.Get(list, name)
	if o == nil {
		fail(w, 404, "NotFound", fmt.Sprintf("%s %q not found", kind, name))
		return
	}
	switch {
	case sub == "log":
		s.log(w, r, name)
	case r.Method == http.MethodPatch:
		s.patch(w, r, o, list)
	case r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(o)
	default:
		fail(w, 405, "MethodNotAllowed", "the server does not allow this method on the requested resource")
	}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, list string) {
	q := r.URL.Query()
	items := []M{}
	for _, o := range s.Lists[list] {
		if f := q.Get("fieldSelector"); f != "" && f != "metadata.name="+fmt.Sprint(meta(o)["name"]) {
			continue
		}
		if fits(q.Get("labelSelector"), meta(o)["labels"]) {
			items = append(items, o)
		}
	}
	size, _ := strconv.Atoi(q.Get("limit"))
	if s.PageSize > 0 {
		size = min(size, s.PageSize)
	}
	from, _ := strconv.Atoi(q.Get("continue"))
	next := ""
	if size > 0 && from+size < len(items) {
		next = strconv.Itoa(from + size)
		items = items[from : from+size]
	} else {
		items = items[from:]
	}
	_ = json.NewEncoder(w).Encode(M{"kind": "List", "metadata": M{"resourceVersion": strconv.Itoa(s.rv), "continue": next}, "items": items})
}

// fits knows a=b, a!=b, a, !a, a in (x,y) and a notin (x,y).
func fits(sel string, labels any) bool {
	have, _ := labels.(M)
	depth, from := 0, 0
	var parts []string
	for i, r := range sel + "," {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			parts = append(parts, sel[from:i])
			from = i + 1
		}
	}
	for _, p := range parts {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if k, v, ok := strings.Cut(p, " in ("); ok {
			if x, had := have[k]; !had || !slices.Contains(strings.Split(strings.TrimSuffix(v, ")"), ","), fmt.Sprint(x)) {
				return false
			}
			continue
		}
		if k, v, ok := strings.Cut(p, " notin ("); ok {
			if x, had := have[k]; had && slices.Contains(strings.Split(strings.TrimSuffix(v, ")"), ","), fmt.Sprint(x)) {
				return false
			}
			continue
		}
		if k, v, ok := strings.Cut(p, "!="); ok {
			if have[k] == v {
				return false
			}
			continue
		}
		if k, v, ok := strings.Cut(p, "="); ok {
			if have[k] != v {
				return false
			}
			continue
		}
		if k, not := strings.CutPrefix(p, "!"); not == (have[k] != nil) {
			return false
		}
	}
	return true
}

func (s *Server) log(w http.ResponseWriter, r *http.Request, pod string) {
	q := r.URL.Query()
	key := pod + "/" + q.Get("container")
	if q.Get("previous") == "true" {
		key += "/previous"
	}
	text, ok := s.Logs[key]
	if !ok {
		fail(w, 400, "BadRequest", fmt.Sprintf(`previous terminated container %q in pod %q not found`, q.Get("container"), pod))
		return
	}
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if since, err := time.Parse(time.RFC3339, q.Get("sinceTime")); err == nil {
		lines = slices.DeleteFunc(lines, func(l string) bool {
			x, _, _ := strings.Cut(l, " ")
			at, _ := time.Parse(time.RFC3339Nano, x)
			return at.Before(since)
		})
	}
	if n, err := strconv.Atoi(q.Get("tailLines")); err == nil && n < len(lines) {
		lines = lines[len(lines)-n:]
	}
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprint(w, strings.Join(lines, ""))
}

// Bump gives an object a new resourceVersion, as every write does.
func (s *Server) Bump(o M) { s.rv++; meta(o)["resourceVersion"] = strconv.Itoa(s.rv) }

func (s *Server) patch(w http.ResponseWriter, r *http.Request, o M, list string) {
	if r.Header.Get("Content-Type") != "application/json-patch+json" {
		fail(w, 415, "UnsupportedMediaType", "the body of the request was in an unknown format")
		return
	}
	var ops []struct {
		Op, Path string
		Value    any
	}
	d := json.NewDecoder(r.Body)
	var raw json.RawMessage
	if d.Decode(&raw) != nil || json.Unmarshal(raw, &ops) != nil {
		fail(w, 400, "BadRequest", "the patch cannot be read")
		return
	}
	s.Patches = append(s.Patches, raw)
	if s.Before != nil {
		fn := s.Before
		s.Before = nil
		fn(s)
	}
	next := clone(o)
	for _, x := range ops {
		ps := strings.Split(strings.TrimPrefix(x.Path, "/"), "/")
		for i := range ps {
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
	changed := !reflect.DeepEqual(next["spec"], o["spec"])
	newer := !reflect.DeepEqual(at(next, "spec", "template"), at(o, "spec", "template"))
	for k, v := range next {
		o[k] = v
	}
	s.Bump(o)
	if changed {
		g, _ := meta(o)["generation"].(float64)
		meta(o)["generation"] = g + 1
		at(o, "status").(M)["observedGeneration"] = g + 1
	}
	if newer && list == Deployments {
		s.control(o)
	}
	_ = json.NewEncoder(w).Encode(o)
}

// control does what the deployment controller does: the ReplicaSet with this
// template is used again under a new number, or a new one is made.
func (s *Server) control(d M) {
	most, name := 0, meta(d)["name"].(string)
	var found M
	for _, r := range s.Lists[ReplicaSets] {
		if at(r, "metadata", "ownerReferences").([]any)[0].(M)["name"] != name {
			continue
		}
		n, _ := strconv.Atoi(fmt.Sprint(at(r, "metadata", "annotations", "deployment.kubernetes.io/revision")))
		most = max(most, n)
		t := clone(at(r, "spec", "template").(M))
		delete(at(t, "metadata", "labels").(M), "pod-template-hash")
		if reflect.DeepEqual(t, at(d, "spec", "template")) {
			found = r
		}
	}
	no := strconv.Itoa(most + 1)
	if found == nil {
		s.tail++
		found = Set(name, fmt.Sprintf("bcdf%d", s.tail), most+1, clone(at(d, "spec", "template").(M)), "")
		s.Lists[ReplicaSets] = append(s.Lists[ReplicaSets], found)
	} else {
		a := at(found, "metadata", "annotations").(M)
		a["deployment.kubernetes.io/revision-history"] = a["deployment.kubernetes.io/revision"]
		a["deployment.kubernetes.io/revision"] = no
	}
	cause := at(d, "metadata", "annotations", "kubernetes.io/change-cause")
	if cause != nil {
		at(found, "metadata", "annotations").(M)["kubernetes.io/change-cause"] = cause
	}
	meta(d)["annotations"].(M)["deployment.kubernetes.io/revision"] = no
}

func clone(o M) M {
	b, _ := json.Marshal(o)
	var out M
	_ = json.Unmarshal(b, &out)
	return out
}
