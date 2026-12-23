package kube

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Revision is a version of a deployment that ran here and that the cluster
// still keeps (as a ReplicaSet; ten of them unless the manifest says else).
type Revision struct {
	No      int64     `json:"no"`
	Set     string    `json:"set"` // name of the ReplicaSet
	Images  []Image   `json:"images"`
	At      time.Time `json:"at"` // first used
	Cause   string    `json:"cause,omitempty"`
	Running bool      `json:"running"`
	Copies  int32     `json:"copies"`
	Earlier []int64   `json:"earlier,omitempty"` // numbers it had before somebody went back to it
}

// Revisions of a deployment, the newest first.
func (c *Client) Revisions(ctx context.Context, n string) ([]Revision, error) {
	d, err := c.raw(ctx, Deployment, n)
	if err != nil {
		return nil, err
	}
	sets, err := c.setsOf(ctx, d)
	return c.revisions(d, sets), err
}

func (c *Client) revisions(d workload, sets []replicaSet) []Revision {
	out, causes := []Revision{}, c.causes(sets)
	for _, r := range sets {
		m := r.Metadata
		x := Revision{No: m.revision(), Set: m.Name, Images: images(r.template().Spec.Containers), At: m.CreationTimestamp, Cause: causes[m.revision()], Running: m.revision() == d.Metadata.revision(), Earlier: r.earlier()}
		if x.No == 0 || !x.Running && len(x.Images) > 0 && x.Images[0].Tag == noProgram {
			continue
		}
		if r.Spec.Replicas != nil {
			x.Copies = *r.Spec.Replicas
		}
		out = append(out, x)
	}
	slices.SortFunc(out, func(a, b Revision) int { return cmp.Compare(b.No, a.No) })
	return out
}

// noProgram is the tag in the manifests of deploy/, which the pipeline applies
// before it sets the real one: such a revision never ran.
const noProgram = "placeholder"

func (r replicaSet) earlier() (out []int64) {
	for _, k := range strings.Split(r.Metadata.Annotations[historyKey], ",") {
		if no, err := strconv.ParseInt(k, 10, 64); err == nil {
			out = append(out, no)
		}
	}
	return out
}

var backTo = regexp.MustCompile(`^Back to revision (\d+) by `)

// causes are the change causes by revision. The cluster hands the cause of a
// deployment on to every later version until somebody writes another, so "Back
// to revision 2 by …" would stand at what the pipeline brought the day after:
// a cause counts where it stood first, and going back where that was gone to.
func (c *Client) causes(sets []replicaSet) map[int64]string {
	out, seen := map[int64]string{}, map[string]bool{}
	for _, r := range slices.SortedFunc(slices.Values(sets), func(a, b replicaSet) int { return cmp.Compare(a.Metadata.revision(), b.Metadata.revision()) }) {
		text := r.Metadata.Annotations[causeKey]
		key := text + "\n" + r.template().Metadata.Annotations[restartKey] // two restarts may have the same reason
		if m := backTo.FindStringSubmatch(text); m != nil {
			if no, _ := strconv.ParseInt(m[1], 10, 64); !slices.Contains(r.earlier(), no) {
				continue
			}
		}
		if text != "" && !seen[key] {
			seen[key] = true
			out[r.Metadata.revision()] = c.Mask(text)
		}
	}
	return out
}

// ---- comparing

// Change is one difference between two revisions. Values are told for images
// and for how much a container may use, never for settings.
type Change struct {
	Container string `json:"container,omitempty"`
	What      string `json:"what"` // image | variable | resources | setting
	Name      string `json:"name"`
	How       string `json:"how"` // added | removed | changed
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
}

func (c *Client) Compare(ctx context.Context, n string, a, b int64) ([]Change, error) {
	d, err := c.raw(ctx, Deployment, n)
	if err != nil {
		return nil, err
	}
	sets, err := c.setsOf(ctx, d)
	if err != nil {
		return nil, err
	}
	return compareIn(sets, a, b)
}

// CompareOf is Compare for a workload that was read before.
func (c *Client) CompareOf(w *Workload, a, b int64) ([]Change, error) { return compareIn(w.sets, a, b) }

func compareIn(sets []replicaSet, a, b int64) ([]Change, error) {
	x, err := setNo(sets, a)
	if err != nil {
		return nil, err
	}
	y, err := setNo(sets, b)
	if err != nil {
		return nil, err
	}
	return compare(x.Spec.Template, y.Spec.Template)
}

func setNo(sets []replicaSet, no int64) (*replicaSet, error) {
	for i := range sets {
		if no > 0 && sets[i].Metadata.revision() == no {
			return &sets[i], nil
		}
	}
	return nil, fmt.Errorf("%w: the cluster does not keep revision %d any more", ErrNotFound, no)
}

type tree = map[string]any

func child(t tree, k string) tree { x, _ := t[k].(tree); return x }

// named turns a list of things with a name into a map.
func named(v any) tree {
	out := tree{}
	l, _ := v.([]any)
	for i, x := range l {
		m, _ := x.(tree)
		n, _ := m["name"].(string)
		if n == "" {
			n = strconv.Itoa(i + 1)
		}
		out[n] = m
	}
	return out
}

func compare(a, b json.RawMessage) ([]Change, error) {
	var x, y tree
	if err := errors.Join(json.Unmarshal(a, &x), json.Unmarshal(b, &y)); err != nil {
		return nil, err
	}
	out := []Change{}
	diff := func(where, what string, p, q tree, skip ...string) {
		for _, k := range sorted(p) {
			if _, ok := q[k]; !ok && !slices.Contains(skip, k) {
				out = append(out, Change{Container: where, What: what, Name: k, How: "removed"})
			}
		}
		for _, k := range sorted(q) {
			v, ok := p[k]
			if slices.Contains(skip, k) || ok && reflect.DeepEqual(v, q[k]) {
				continue
			}
			out = append(out, Change{Container: where, What: what, Name: k, How: map[bool]string{true: "changed", false: "added"}[ok]})
		}
	}
	for _, list := range []string{"containers", "initContainers"} {
		p, q := named(child(x, "spec")[list]), named(child(y, "spec")[list])
		diff("", "setting", dropped(p, q), dropped(q, p)) // containers that came or went
		for _, n := range sorted(p) {
			k, l := child(p, n), child(q, n)
			if l == nil {
				continue
			}
			if k["image"] != l["image"] {
				out = append(out, Change{Container: n, What: "image", Name: "image", How: "changed", From: fmt.Sprint(k["image"]), To: fmt.Sprint(l["image"])})
			}
			for _, part := range []string{"requests", "limits"} {
				r, s := child(child(k, "resources"), part), child(child(l, "resources"), part)
				for _, u := range []string{"cpu", "memory"} {
					if f, t := text(r[u]), text(s[u]); f != t {
						out = append(out, Change{Container: n, What: "resources", Name: part + " " + u, How: "changed", From: f, To: t})
					}
				}
			}
			diff(n, "variable", named(k["env"]), named(l["env"]))
			diff(n, "setting", k, l, "env", "image", "resources")
		}
	}
	diff("", "setting", child(x, "spec"), child(y, "spec"), "containers", "initContainers")
	diff("", "setting", child(child(x, "metadata"), "annotations"), child(child(y, "metadata"), "annotations"))
	diff("", "setting", child(child(x, "metadata"), "labels"), child(child(y, "metadata"), "labels"), hashKey)
	return out, nil
}

// dropped are the containers of a that b does not have.
func dropped(a, b tree) tree {
	out := tree{}
	for k, v := range a {
		if _, ok := b[k]; !ok {
			out[k] = v
		}
	}
	return out
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// ---- acting

type op struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

func annotate(at string, have map[string]string, key, value string) op {
	if have == nil {
		return op{"add", at, map[string]string{key: value}}
	}
	return op{"add", at + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1"), value}
}

// change patches one workload. from is the revision the person saw running;
// when it is another one by now nothing happens. The patch holds only for the
// state it was made from: the cluster also writes its counts there, so it is
// made again when nothing but those changed.
func (c *Client) change(ctx context.Context, kind, n string, from int64, ops func(workload) ([]op, error)) error {
	path, err := c.where(kind)
	if err != nil {
		return err
	}
	if !c.Actions {
		return fmt.Errorf("%w: changing the cluster is not turned on (KUBE_ACTIONS=on)", ErrInvalid)
	}
	var last workload
	for try := range 5 {
		w, err := c.raw(ctx, kind, n)
		if err != nil {
			return err
		}
		switch {
		case strings.EqualFold(w.Metadata.Labels[ActionsLabel], "off"):
			return fmt.Errorf("%w: %s is marked for looking only", ErrInvalid, n)
		case w.Status.ObservedGeneration < w.Metadata.Generation, w.Metadata.revision() != from, try > 0 && w.Metadata.Generation != last.Metadata.Generation:
			return fmt.Errorf("%w: %s", ErrConflict, n)
		case try > 0 && w.Metadata.ResourceVersion == last.Metadata.ResourceVersion:
			return fmt.Errorf("%w: the cluster does not take the change", ErrInvalid)
		}
		last = w
		do, err := ops(w)
		if err != nil {
			return err
		}
		body, err := json.Marshal(append([]op{{"test", "/metadata/resourceVersion", w.Metadata.ResourceVersion}}, do...))
		if err != nil {
			return err
		}
		c.forget()
		err = c.call(ctx, http.MethodPatch, path+"/"+w.Metadata.Name, nil, body, "application/json-patch+json", nil)
		c.forget()     // also what was read while this was on its way
		var f *Failure // 422 is a test that does not hold, or a template the cluster does not take
		if err == nil || !errors.Is(err, ErrConflict) && !(errors.As(err, &f) && f.Code == http.StatusUnprocessableEntity) {
			return err
		}
	}
	return fmt.Errorf("%w: %s changes all the time", ErrConflict, n)
}

// Undo puts the template of an earlier revision back, as "kubectl rollout
// undo" does. Only what ran here can be put back.
func (c *Client) Undo(ctx context.Context, n string, from, to int64, cause string) error {
	return c.change(ctx, Deployment, n, from, func(d workload) ([]op, error) {
		if d.Spec.Paused {
			return nil, fmt.Errorf("%w: changes of %s are on hold", ErrInvalid, n)
		}
		if from == to {
			return nil, fmt.Errorf("%w: revision %d is the one in use", ErrInvalid, to)
		}
		sets, err := c.setsOf(ctx, d)
		if err != nil {
			return nil, err
		}
		r, err := setNo(sets, to)
		if err != nil {
			return nil, err
		}
		t, err := cleanTemplate(r.Spec.Template)
		if err != nil {
			return nil, err
		}
		return []op{{"replace", "/spec/template", t}, annotate("/metadata/annotations", d.Metadata.Annotations, causeKey, cause)}, nil
	})
}

// cleanTemplate is a template without the mark the cluster puts on it.
func cleanTemplate(raw json.RawMessage) (tree, error) {
	var t tree
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&t); err != nil {
		return nil, err
	}
	delete(child(child(t, "metadata"), "labels"), hashKey)
	return t, nil
}

// Restart replaces the pods one after the other, the version stays.
func (c *Client) Restart(ctx context.Context, kind, n string, from int64, cause string) error {
	at := c.Now().Format(time.RFC3339)
	return c.change(ctx, kind, n, from, func(w workload) ([]op, error) {
		if w.Spec.Paused {
			return nil, fmt.Errorf("%w: changes of %s are on hold", ErrInvalid, n)
		}
		return []op{annotate("/spec/template/metadata/annotations", w.Spec.Template.Metadata.Annotations, restartKey, at),
			annotate("/metadata/annotations", w.Metadata.Annotations, causeKey, cause)}, nil
	})
}

// Scale sets the number of copies of a deployment. Never none: the system
// could not be turned on again from here.
func (c *Client) Scale(ctx context.Context, n string, from int64, copies int) error {
	if copies < 1 || copies > c.MaxReplicas {
		return fmt.Errorf("%w: choose 1 to %d copies", ErrInvalid, c.MaxReplicas)
	}
	return c.change(ctx, Deployment, n, from, func(d workload) ([]op, error) {
		if d.holdsData() && copies > 1 {
			return nil, fmt.Errorf("%w: %s keeps data of its own and runs only once", ErrInvalid, n)
		}
		if a, ok := c.scalers(ctx)[Deployment+"/"+n]; ok {
			return nil, fmt.Errorf("%w: the cluster sets the number of copies of %s itself (%d to %d)", ErrInvalid, n, a.Min, a.Max)
		}
		return []op{{"add", "/spec/replicas", copies}}, nil
	})
}
