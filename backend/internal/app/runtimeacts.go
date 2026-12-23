package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
)

// Going back to an earlier version of the program, restarting and scaling.
// Only what ran here before can be put back; there is no way to name an image.

// RuntimeRelease is a version of a deployment, with what is known about it
// and the database.
type RuntimeRelease struct {
	kube.Revision
	// Level is how many migrations the version brings; nil: it left no note.
	Level       *int       `json:"level,omitempty"`
	LastStarted *time.Time `json:"lastStarted,omitempty"`
	Risk        string     `json:"risk,omitempty"` // older | unknown: see RollbackPlan
}

type RuntimeReleases struct {
	Workload string           `json:"workload"`
	Server   bool             `json:"server"` // it works on the database
	Database int              `json:"database"`
	Together []string         `json:"together"` // others that run the same image
	Items    []RuntimeRelease `json:"items"`
}

// deployments is everything that is needed to judge a way back, read once.
type deployments struct {
	c     *kube.Client
	all   []kube.Workload
	self  string // the deployment that runs this program
	notes []startNote
	level int
}

func (s *Service) deployments(ctx context.Context, c *kube.Client) (*deployments, error) {
	ws, _, err := c.Workloads(ctx)
	if err != nil {
		return nil, clusterErr(err)
	}
	d := &deployments{c: c, all: ws}
	// not known is not "it fits": without the two there is no way back
	if d.level, err = s.schemaLevel(ctx); err != nil {
		return nil, err
	}
	if d.notes, err = s.startNotes(ctx); err != nil {
		return nil, err
	}
	for _, w := range ws {
		if slices.ContainsFunc(w.Pods, func(p kube.Pod) bool { return p.Self }) {
			d.self = w.Name
		}
	}
	return d, nil
}

func (d *deployments) find(name string) (*kube.Workload, error) {
	for i := range d.all {
		if d.all[i].Kind == kube.Deployment && d.all[i].Name == name {
			return &d.all[i], nil
		}
	}
	return nil, clusterErr(kube.ErrNotFound)
}

func imageRef(xs []kube.Image) string {
	if len(xs) == 0 {
		return ""
	}
	return xs[0].Name + ":" + xs[0].Tag
}

// server says whether a workload runs this program (and so the database): it
// has the same image as the one that answers, or it left a note. When neither
// tells, it is taken for one: a warning too many does no harm.
func (d *deployments) server(w *kube.Workload) bool {
	self, err := d.find(d.self)
	if err != nil || len(self.Images) == 0 || len(w.Images) == 0 {
		return true
	}
	return self.Images[0].Name == w.Images[0].Name || slices.ContainsFunc(d.c.RevisionsOf(w), func(r kube.Revision) bool { return d.note(r.Set) != nil })
}

func (d *deployments) note(set string) *startNote {
	for i := range d.notes {
		if d.notes[i].Set == set {
			return &d.notes[i]
		}
	}
	return nil
}

// noteOf is the note of a version: its own, or that of another deployment
// with the very same image.
func (d *deployments) noteOf(r kube.Revision) *startNote {
	if n := d.note(r.Set); n != nil {
		return n
	}
	ref := imageRef(r.Images)
	if ref == "" || strings.HasSuffix(ref, ":latest") { // the same words, another program
		return nil
	}
	for i := range d.notes {
		if d.notes[i].Image == ref {
			return &d.notes[i]
		}
	}
	for i := range d.all {
		for _, x := range d.c.RevisionsOf(&d.all[i]) {
			if n := d.note(x.Set); n != nil && imageRef(x.Images) == ref {
				return n
			}
		}
	}
	return nil
}

func (d *deployments) release(w *kube.Workload, r kube.Revision) RuntimeRelease {
	out := RuntimeRelease{Revision: r}
	n := d.noteOf(r)
	if n != nil {
		out.Level, out.LastStarted = &n.Level, &n.Last
	}
	switch {
	case r.Running || !d.server(w):
	case n == nil:
		out.Risk = "unknown"
	case n.Level < d.level:
		out.Risk = "older"
	}
	return out
}

// partners are the other deployments that run the same image now.
func (d *deployments) partners(w *kube.Workload) []*kube.Workload {
	var out []*kube.Workload
	for i := range d.all {
		x := &d.all[i]
		if x.Kind == kube.Deployment && x.Name != w.Name && x.ActionsOff == "" && imageRef(x.Images) == imageRef(w.Images) {
			out = append(out, x)
		}
	}
	return out
}

func (s *Service) RuntimeReleases(ctx context.Context, by Actor, name string) (*RuntimeReleases, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	d, err := s.deployments(ctx, c)
	if err != nil {
		return nil, err
	}
	w, err := d.find(name)
	if err != nil {
		return nil, err
	}
	out := &RuntimeReleases{Workload: name, Server: d.server(w), Database: d.level, Together: []string{}, Items: []RuntimeRelease{}}
	for _, x := range d.partners(w) {
		out.Together = append(out.Together, x.Name)
	}
	for _, r := range c.RevisionsOf(w) {
		out.Items = append(out.Items, d.release(w, r))
	}
	return out, nil
}

// ---- the plan

// RollbackPlan is what going back would do, told before it is done.
type RollbackPlan struct {
	Workload string        `json:"workload"`
	From     int64         `json:"from"`
	To       int64         `json:"to"`
	Steps    []RollStep    `json:"steps"` // in this order
	Changes  []kube.Change `json:"changes"`
	Database int           `json:"database"`
	Level    *int          `json:"level,omitempty"` // of the version gone back to
	// Risk asks for a yes of its own: "older" - the version knows fewer
	// migrations than the database has; "unknown" - it left no note.
	Risk     string    `json:"risk,omitempty"`
	Warnings []Warning `json:"warnings"`
	Together []string  `json:"together"`          // others with the same image that can go back with it
	Missing  []string  `json:"missing,omitempty"` // and those that do not have this version any more
	Refused  string    `json:"refused,omitempty"` // why it cannot be done at all
}

type RollStep struct {
	Workload string `json:"workload"`
	From     int64  `json:"from"`
	To       int64  `json:"to"`
	Image    string `json:"image"`
	Self     bool   `json:"self,omitempty"` // the program that gives this answer
	Done     bool   `json:"done,omitempty"`
}

type Warning struct {
	Code string `json:"code"` // older | unknown | forward | secrets | pipeline | apart | rolling | page
	Text string `json:"text"`
}

func (s *Service) RollbackPlan(ctx context.Context, by Actor, name string, to int64, together bool) (*RollbackPlan, error) {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return nil, err
	}
	return s.rollbackPlan(ctx, c, name, 0, to, together)
}

// rollbackPlan: from is the revision somebody saw running, 0 when they only ask.
func (s *Service) rollbackPlan(ctx context.Context, c *kube.Client, name string, from, to int64, together bool) (*RollbackPlan, error) {
	d, err := s.deployments(ctx, c)
	if err != nil {
		return nil, err
	}
	w, err := d.find(name)
	if err != nil {
		return nil, err
	}
	if from != 0 && from != w.Revision { // said first: the numbers change when somebody goes back
		return nil, clusterErr(kube.ErrConflict)
	}
	revs := c.RevisionsOf(w)
	i := slices.IndexFunc(revs, func(r kube.Revision) bool { return r.No == to })
	// The cluster gives a version that is gone back to a new number, first there
	// and then on the deployment: in between somebody has just gone back.
	if from != 0 && from != to && (i >= 0 && revs[i].Running || slices.ContainsFunc(revs, func(r kube.Revision) bool { return r.No > w.Revision })) {
		return nil, clusterErr(kube.ErrConflict)
	}
	if i < 0 {
		return nil, invalid("the cluster does not keep revision %d any more", to)
	}
	r := revs[i]
	x := d.release(w, r)
	p := &RollbackPlan{Workload: name, From: w.Revision, To: to, Database: d.level, Level: x.Level, Risk: x.Risk, Warnings: []Warning{}, Together: []string{}}
	switch {
	case !c.Actions:
		p.Refused = "Changing the cluster is not turned on (KUBE_ACTIONS=on)"
	case w.ActionsOff != "":
		p.Refused = w.ActionsOff
	case r.Running:
		p.Refused = "This version is the one in use"
	case w.Rollout.State == "paused":
		p.Refused = "Changes are on hold"
	}
	if p.Changes, err = c.CompareOf(w, w.Revision, to); err != nil {
		return nil, clusterErr(err)
	}
	p.Steps = []RollStep{{Workload: name, From: w.Revision, To: to, Image: imageRef(r.Images), Self: name == d.self}}
	for _, o := range d.partners(w) {
		// its newest version with the image gone back to
		rs := c.RevisionsOf(o)
		j := slices.IndexFunc(rs, func(q kube.Revision) bool { return !q.Running && imageRef(q.Images) == imageRef(r.Images) })
		if j < 0 {
			p.Missing = append(p.Missing, o.Name)
			continue
		}
		p.Together = append(p.Together, o.Name)
		if together {
			if o.Rollout.State == "paused" && p.Refused == "" { // before the others went back, not in the middle
				p.Refused = "Changes are on hold"
			}
			p.Steps = append(p.Steps, RollStep{Workload: o.Name, From: o.Revision, To: rs[j].No, Image: imageRef(rs[j].Images), Self: o.Name == d.self})
		}
	}
	// The program that does this goes last: its own pod ends when it is
	// replaced. Of the others the one asked for comes last too, so that the
	// workers and the sign-in are ready for it.
	slices.SortStableFunc(p.Steps, func(a, b RollStep) int { return rank(a, name) - rank(b, name) })
	s.warn(p, d, w, together)
	for _, x := range p.Steps {
		if !x.Self {
			continue
		}
		ch := p.Changes
		if x.Workload != name {
			o, err := d.find(x.Workload)
			if err == nil {
				ch, err = c.CompareOf(o, x.From, x.To)
			}
			if err != nil {
				return nil, clusterErr(err)
			}
		}
		if p.Risk == "unknown" || slices.ContainsFunc(ch, func(y kube.Change) bool {
			return y.How == "removed" && (y.Name == "KUBE_WATCH" || y.Name == "KUBE_ACTIONS" || y.Name == "serviceAccountName")
		}) {
			p.Warnings = append(p.Warnings, Warning{"page", "That version may not have this page, or may not have it turned on. Then only a deployment or kubectl rollout undo brings the present version back."})
		}
	}
	return p, nil
}

func rank(x RollStep, asked string) int {
	switch {
	case x.Self:
		return 2
	case x.Workload == asked:
		return 1
	}
	return 0
}

func (s *Service) warn(p *RollbackPlan, d *deployments, w *kube.Workload, together bool) {
	say := func(code, f string, a ...any) { p.Warnings = append(p.Warnings, Warning{code, fmt.Sprintf(f, a...)}) }
	switch p.Risk {
	case "older":
		say("older", "The database has %d migrations, this version knows %d. It starts all the same and nothing is taken back in the database: it may fail on tables it does not know, or write what the newer version does not expect. Make a backup first.", p.Database, *p.Level)
	case "unknown":
		say("unknown", "This version left no note of its migrations, so nobody can tell whether it fits the database (%d migrations). Make a backup first.", p.Database)
	}
	if d.server(w) {
		say("forward", "What the newer version stored and this one does not know may be lost when this one saves it again.")
	}
	say("secrets", "Secrets and configuration maps are not part of a version: they stay as they are now.")
	say("pipeline", "The next deployment puts a newer version back.")
	if n := len(p.Together) + len(p.Missing); n > 0 && (!together || len(p.Missing) > 0) {
		say("apart", "Other services keep the present version: %s.", strings.Join(stay(p, together), ", "))
	}
	if w.Rollout.State == "progressing" {
		say("rolling", "Another version is just being put in place.")
	}
}

func stay(p *RollbackPlan, together bool) []string {
	if together {
		return p.Missing
	}
	return slices.Sorted(slices.Values(append(slices.Clone(p.Together), p.Missing...)))
}

// ---- acting

// RuntimeAct is what a person sends. From is the revision they saw running.
type RuntimeAct struct {
	From     int64  `json:"from"`
	To       int64  `json:"to,omitempty"`
	Together bool   `json:"together,omitempty"`
	Accept   bool   `json:"accept,omitempty"` // yes to the risk the plan told
	Copies   int    `json:"copies,omitempty"`
	Reason   string `json:"reason"`
}

// ActResult: the cluster took the change. How far it is, is read from the
// workload, also when the program that answered is replaced meanwhile.
type ActResult struct {
	Started bool       `json:"started"`
	Steps   []RollStep `json:"steps,omitempty"`
}

// act does something serious: the right, the reason, the proof of who it is,
// and a line in the trail before (what cannot be recorded does not happen)
// and after. The cluster cannot be part of the transaction of the database.
func (s *Service) act(ctx context.Context, by Actor, what, ref, about string, in RuntimeAct, data map[string]any, check func(*kube.Client) error, do func(ctx context.Context, c *kube.Client, cause string) error) error {
	c, err := s.cluster(ctx, by)
	if err != nil {
		return err
	}
	in.Reason = letters(strings.Join(strings.Fields(in.Reason), " "))
	ref = letters(ref[:min(len(ref), 100)]) // as it was typed: not checked yet
	data["reason"] = in.Reason
	// also what fails is written down; ConfirmNeeded is a question, no failure
	failed := func(err error) error {
		data["error"] = err.Error()
		if e := s.audit(ctx, by, what+".failed", "runtime", ref, maps.Clone(data)); e != nil {
			slog.ErrorContext(ctx, "a failed change of the cluster could not be recorded", "err", e)
		}
		return err
	}
	switch n := len([]rune(in.Reason)); {
	case !c.Actions:
		return failed(invalid("changing the cluster is not turned on (KUBE_ACTIONS=on)"))
	case n < 3 || n > 500:
		return failed(invalid("say why, in 3 to 500 letters"))
	}
	if check != nil {
		if err := check(c); err != nil {
			return failed(err)
		}
	}
	proof, err := s.proven(ctx, by, about)
	if err != nil {
		if need := (*ConfirmNeeded)(nil); errors.As(err, &need) {
			return err
		}
		return failed(err)
	}
	data["confirmed"] = proof
	if err := s.record(ctx, by, what, "runtime", ref, maps.Clone(data), func(context.Context) error { return nil }); err != nil {
		return err
	}
	// from here on a closed page changes nothing
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	if err := do(ctx, c, fmt.Sprintf("by %s: %s", firstNonEmpty(by.Name, by.ID), in.Reason)); err != nil {
		return failed(err)
	}
	if err := s.audit(ctx, by, what+".done", "runtime", ref, data); err != nil {
		slog.ErrorContext(ctx, "a change of the cluster could not be recorded as done", "err", err)
	}
	return nil
}

// letters is a text the database takes: whole letters and no control signs. What
// cannot be written down would leave no trace.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "\uFFFD"))
}

// proven checks the proof of who somebody is, as an important step does
// (confirmed in confirm.go). It holds for this one act.
func (s *Service) proven(ctx context.Context, by Actor, about string) (map[string]any, error) {
	way, u, cr, err := s.confirmWay(ctx, by)
	if err != nil {
		return nil, err
	}
	raw, _ := ctx.Value(confirmKey{}).(string)
	t, ok := s.parseToken(raw)
	if !ok || t.St != "confirm" || t.Sub != by.ID || t.T != s.tenantOf(ctx) || t.E != about || s.Now().Unix() > t.Exp || t.V != credTime(cr) || !u.Works(s.Now()) {
		return nil, &ConfirmNeeded{Methods: []string{way}, Work: about}
	}
	return map[string]any{"by": t.Sid, "at": time.Unix(t.Exp, 0).Add(-confirmTTL).Format(time.RFC3339)}, nil
}

// Rollback puts an earlier version of a deployment back, and on request that
// of the others with the same image.
func (s *Service) Rollback(ctx context.Context, by Actor, name string, in RuntimeAct) (*ActResult, error) {
	about := fmt.Sprintf("runtime.rollback.%s.%d.%d.%t", name, in.From, in.To, in.Together)
	data := map[string]any{"from": in.From, "to": in.To, "together": in.Together, "accepted": in.Accept}
	var p *RollbackPlan
	err := s.act(ctx, by, "runtime.rollback", name, about, in, data, func(c *kube.Client) (err error) {
		if p, err = s.rollbackPlan(ctx, c, name, in.From, in.To, in.Together); err != nil {
			return err
		}
		data["steps"], data["database"], data["risk"] = p.Steps, p.Database, p.Risk
		if p.Level != nil {
			data["level"] = *p.Level
		}
		switch {
		case p.Refused != "":
			return invalid("%s", p.Refused)
		case p.From != in.From:
			return clusterErr(kube.ErrConflict)
		case in.Together && len(p.Missing) > 0:
			return invalid("%s does not have this version any more: go back without the others, or deploy it again", strings.Join(p.Missing, ", "))
		case p.Risk == "older" && !in.Accept:
			return invalid("this version knows %d migrations and the database has %d: read the warning and accept it first", *p.Level, p.Database)
		case p.Risk == "unknown" && !in.Accept:
			return invalid("it is not known whether this version fits the database: read the warning and accept it first")
		}
		return nil
	}, func(ctx context.Context, c *kube.Client, cause string) error {
		for i := range p.Steps {
			x := &p.Steps[i]
			if err := c.Undo(ctx, x.Workload, x.From, x.To, fmt.Sprintf("Back to revision %d %s", x.To, cause)); err != nil {
				if errors.Is(err, kube.ErrNotFound) { // it was there when the plan was made
					err = kube.ErrConflict
				}
				if i == 0 {
					return clusterErr(err)
				}
				var done []string
				for _, y := range p.Steps[:i] {
					done = append(done, y.Workload)
				}
				return fmt.Errorf("%w (%s went back already, %s did not)", clusterErr(err), strings.Join(done, ", "), x.Workload)
			}
			x.Done = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &ActResult{true, p.Steps}, nil
}

// RestartRuntime starts the pods of a workload anew, one after the other.
func (s *Service) RestartRuntime(ctx context.Context, by Actor, kind, name string, in RuntimeAct) (*ActResult, error) {
	err := s.act(ctx, by, "runtime.restart", name, fmt.Sprintf("runtime.restart.%s.%s.%d", kind, name, in.From), in, map[string]any{"kind": kind, "revision": in.From}, nil,
		func(ctx context.Context, c *kube.Client, cause string) error {
			return clusterErr(c.Restart(ctx, kind, name, in.From, "Restarted "+cause))
		})
	if err != nil {
		return nil, err
	}
	return &ActResult{Started: true}, nil
}

// ScaleRuntime sets how many copies of a deployment run.
func (s *Service) ScaleRuntime(ctx context.Context, by Actor, name string, in RuntimeAct) (*ActResult, error) {
	err := s.act(ctx, by, "runtime.scale", name, fmt.Sprintf("runtime.scale.%s.%d.%d", name, in.From, in.Copies), in, map[string]any{"copies": in.Copies, "revision": in.From}, nil,
		func(ctx context.Context, c *kube.Client, _ string) error {
			return clusterErr(c.Scale(ctx, name, in.From, in.Copies))
		})
	if err != nil {
		return nil, err
	}
	return &ActResult{Started: true}, nil
}
