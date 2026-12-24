package app_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

type familyGen struct {
	r    *rand.Rand
	n    int
	b    strings.Builder
	off  []string
	kids []string
}

func (g *familyGen) id(p string) string { g.n++; return fmt.Sprintf("%s%d", p, g.n) }
func (g *familyGen) flow(a, b, cond string) {
	g.n++
	if cond != "" {
		cond = "<conditionExpression>" + cond + "</conditionExpression>"
	}
	fmt.Fprintf(&g.b, `<sequenceFlow id="f%d" sourceRef="%s" targetRef="%s">%s</sequenceFlow>`, g.n, a, b, cond)
}
func (g *familyGen) edge(at string) { // something on the edge leads to an end of its own
	kind := []string{`<timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition>`, `<signalEventDefinition signalRef="go"/>`, `<errorEventDefinition errorRef="NO"/>`}[g.r.IntN(3)]
	stop := g.r.IntN(2) == 0 || strings.Contains(kind, "error")
	b, x, e := g.id("b"), g.id("u"), g.id("e")
	fmt.Fprintf(&g.b, `<boundaryEvent id="%s" attachedToRef="%s" cancelActivity="%v">%s</boundaryEvent><userTask id="%s" cm:role="clerk"/><endEvent id="%s"/>`, b, at, stop, kind, x, e)
	g.flow(b, x, "")
	g.flow(x, e, "")
}

// block returns the first and the last node.
func (g *familyGen) block(d int) (string, string) {
	k := g.r.IntN(11)
	if d <= 0 && k > 6 {
		k = g.r.IntN(7)
	}
	switch k {
	case 0, 1:
		x := g.id("u")
		fmt.Fprintf(&g.b, `<userTask id="%s" cm:role="clerk"/>`, x)
		if g.r.IntN(4) == 0 {
			g.off = append(g.off, x)
		}
		if g.r.IntN(3) == 0 {
			g.edge(x)
		}
		return x, x
	case 2:
		x := g.id("j")
		fmt.Fprintf(&g.b, `<serviceTask id="%s" cm:url="http://x.example" cm:retries="2"/>`, x)
		if g.r.IntN(2) == 0 {
			g.edge(x)
		}
		return x, x
	case 3, 4, 5:
		if len(g.kids) == 0 {
			x := g.id("t")
			fmt.Fprintf(&g.b, `<intermediateThrowEvent id="%s"><signalEventDefinition signalRef="go"/></intermediateThrowEvent>`, x)
			return x, x
		}
		x, mi := g.id("c"), ""
		if g.r.IntN(2) == 0 {
			mi = fmt.Sprintf(`<multiInstanceLoopCharacteristics isSequential="%v"><loopCardinality>%d</loopCardinality></multiInstanceLoopCharacteristics>`, g.r.IntN(2) == 0, 1+g.r.IntN(3))
		}
		fmt.Fprintf(&g.b, `<callActivity id="%s" calledElement="%s">%s</callActivity>`, x, g.kids[g.r.IntN(len(g.kids))], mi)
		if g.r.IntN(2) == 0 {
			g.edge(x)
		}
		return x, x
	case 6:
		x := g.id("w")
		fmt.Fprintf(&g.b, `<intermediateCatchEvent id="%s"><signalEventDefinition signalRef="go"/></intermediateCatchEvent>`, x)
		return x, x
	case 7:
		a, b := g.id("g"), g.id("g")
		fmt.Fprintf(&g.b, `<parallelGateway id="%s"/><parallelGateway id="%s"/>`, a, b)
		for range 2 {
			x, y := g.block(d - 1)
			g.flow(a, x, "")
			g.flow(y, b, "")
		}
		return a, b
	case 8:
		x, s, e := g.id("p"), g.id("s"), g.id("e")
		fmt.Fprintf(&g.b, `<subProcess id="%s"><startEvent id="%s"/><endEvent id="%s"/>`, x, s, e)
		a, b := g.block(d - 1)
		g.flow(s, a, "")
		g.flow(b, e, "")
		g.b.WriteString(`</subProcess>`)
		if g.r.IntN(2) == 0 {
			g.edge(x)
		}
		return x, x
	default:
		a, b := g.block(d - 1)
		c, e := g.block(d - 1)
		g.flow(b, c, "")
		return a, e
	}
}

func randomFamilyFlow(r *rand.Rand, d int, kids []string, bad bool) (string, []string) {
	g := &familyGen{r: r, kids: kids}
	g.b.WriteString(robustHead + `<startEvent id="s"/>`)
	a, b := g.block(d)
	g.flow("s", a, "")
	end := `<endEvent id="e"/>`
	if bad {
		end = `<endEvent id="e"><errorEventDefinition errorRef="NO"/></endEvent>`
	}
	g.b.WriteString(end)
	g.flow(b, "e", "")
	return g.b.String() + flowEnd, g.off
}

type manyHands struct{ r *rand.Rand }

func (h *manyHands) Service(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	switch h.r.IntN(8) {
	case 0:
		return nil, &engine.BPMNError{Code: "NO", Message: "no"}
	case 1:
		return nil, errors.New("HTTP 503")
	case 2:
		return nil, engine.TurnedDown(422, errors.New("HTTP 422"))
	}
	return map[string]any{"done": true}, nil
}
func (h *manyHands) Rule(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	return h.Service(ctx, n, v)
}

// agrees: what the case says and what is kept beside it are the same.
func agrees(r *robust) []string {
	var bad []string
	say := func(f string, a ...any) { bad = append(bad, fmt.Sprintf(f, a...)) }
	cs, err := r.s.S.FindCases(r.ctx, store.CaseFilter{})
	if err != nil {
		r.Fatal(err)
	}
	jobs, _ := r.s.S.ListJobs(r.ctx, "")
	subs, _ := r.s.S.FindSubscriptions(r.ctx, "signal", "go")
	for _, c := range cs {
		p, _, err := r.s.Process(r.ctx, c.VersionID)
		if err != nil {
			r.Fatal(err)
		}
		ws, _ := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
		incs := r.open(c.ID)
		tms, _ := r.s.S.ListTimers(r.ctx, c.ID)
		work, job, kid, tim, sub := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]bool{}
		for _, w := range ws {
			if w.Extra == nil {
				work[w.TokenID]++
				continue
			}
			if w.TokenID != "" || w.Node != "" {
				say("%s: the added task %s stands at %s %s", c.Number, w.ID, w.Node, w.TokenID)
			}
			if c.Instance.Status != engine.Running {
				say("%s (%s) left over: the added task %s", c.Number, c.Instance.Status, w.ID)
			}
		}
		for _, j := range jobs {
			if j.CaseID == c.ID {
				job[j.TokenID]++
			}
		}
		for _, x := range cs {
			if x.ParentID == c.ID && x.Instance.Status == engine.Running {
				kid[x.Instance.ParentToken]++
			}
		}
		for _, x := range tms {
			tim[x.TokenID+"/"+x.Node]++
		}
		for _, x := range subs {
			if x.CaseID == c.ID {
				sub[x.TokenID] = true
			}
		}
		stopped := 0
		if c.Instance.Status == engine.Running && len(c.Instance.Tokens) == 0 {
			say("%s runs and is nowhere", c.Number)
		}
		for _, t := range c.Instance.Tokens {
			one := func(m map[string]int, w engine.WaitKind, what string) {
				want := 0
				if t.Wait == w {
					want = 1
				}
				if m[t.ID] != want {
					say("%s %s waits=%s: %d %s", c.Number, t.Node, t.Wait, m[t.ID], what)
				}
				delete(m, t.ID)
			}
			one(work, engine.WaitUser, "work")
			one(job, engine.WaitJob, "jobs")
			one(kid, engine.WaitCall, "sub-cases")
			if t.Wait == engine.WaitIncident {
				stopped++
			}
			wants := t.Wait == engine.WaitSignal
			if !t.MIInner {
				for _, b := range p.Boundaries(t.Node) {
					wants = wants || b.Event == bpmn.EvSignal
					if b.Event == bpmn.EvTimer && tim[t.ID+"/"+b.ID] > 1 {
						say("%s %s: %d timers", c.Number, t.Node, tim[t.ID+"/"+b.ID])
					}
					delete(tim, t.ID+"/"+b.ID)
				}
			}
			if wants != sub[t.ID] {
				say("%s %s waits=%s: subscribed %v", c.Number, t.Node, t.Wait, sub[t.ID])
			}
			delete(sub, t.ID)
		}
		if len(work)+len(job)+len(kid)+len(tim)+len(sub) > 0 {
			say("%s (%s) left over: work %v jobs %v sub-cases %v timers %v signals %v", c.Number, c.Instance.Status, work, job, kid, tim, sub)
		}
		if stopped != len(incs) || c.Incidents != stopped {
			say("%s: %d steps stand, %d incidents, %d on the case", c.Number, stopped, len(incs), c.Incidents)
		}
	}
	return bad
}

// Cases with sub-cases, calls, deadlines and signals, drawn at random, worked on
// in any order, with tasks added to them that steps wait for, moved to new
// versions, cancelled in part and opened again when they were over: after every step
// the work, jobs, timers and incidents are those the cases stand at.
// RANDOM_FAMILIES says how many to try.
func TestRandomFamilies(t *testing.T) {
	n := 40
	if x, err := strconv.Atoi(os.Getenv("RANDOM_FAMILIES")); err == nil {
		n = x
	}
	bad := 0
	for seed := 0; seed < n && bad < 4; seed++ {
		for _, moves := range []bool{false, true} {
			if !t.Run(fmt.Sprint(seed, moves), func(t *testing.T) { family(t, uint64(seed), moves) }) {
				bad++
			}
		}
	}
}

func family(t *testing.T, seed uint64, moves bool) bool {
	rnd := rand.New(rand.NewPCG(seed, 7))
	r := newRobust(t)
	r.s.E.H = &manyHands{rnd}
	more, u1 := rand.New(rand.NewPCG(seed, 11)), app.Actor{ID: "u1", Roles: []string{"clerk"}} // the added tasks draw for themselves
	must(t, r.s.S.PutUser(r.ctx, &store.UserProfile{ID: "u1", Name: "u1", Roles: u1.Roles, Active: true}))
	adds := func(v string, off []string) {
		p, _, err := r.s.Process(r.ctx, v)
		must(t, err)
		m := &app.CaseModel{Extra: &store.ExtraRules{Free: true}}
		var at []string // the steps a closed case can go on from
		for id := range p.Nodes {
			if engine.ReopensAt(p, id) && engine.AloneFrom(p, id) && !slices.Contains(off, id) {
				at = append(at, id)
			}
		}
		if slices.Sort(at); len(at) > 0 {
			m.Reopen = &store.ReopenRules{Steps: at, Cancelled: true}
		}
		_, err = r.s.PutModel(r.ctx, designer, v, m)
		must(t, err)
	}
	var kids, flows []string
	var offs [][]string
	for i, d := range []int{0, 1, 1, 2} {
		key := fmt.Sprintf("k%d", i)
		f, off := randomFamilyFlow(rnd, d, kids, i > 0 && i < 3 && rnd.IntN(4) == 0)
		v := r.draft(key, f)
		adds(v, off)
		offs = append(offs, off)
		var bs []store.Binding
		no := false
		for _, x := range off {
			bs = append(bs, store.Binding{NodeID: x, Enabled: &no})
		}
		if len(bs) > 0 {
			if err := r.s.PutBindings(r.ctx, designer, v, bs); err != nil {
				t.Fatal(err)
			}
		}
		publish(t, r.s, r.ctx, v)
		kids, flows = append(kids, key), append(flows, f)
	}
	vers, moved, again := map[string]string{}, 0, 0
	for _, k := range kids {
		vs, _ := r.s.S.ListVersions(r.ctx, k)
		vers[k] = vs[0].ID
	}
	var log []string
	fail := func(why []string) bool {
		t.Errorf("seed %d after %s:\n  %s\nflows:\n%s", seed, strings.Join(log, "; "), strings.Join(why, "\n  "), strings.Join(flows, "\n"))
		return false
	}
	step := func(what string, err error) []string {
		log = append(log, what)
		if err != nil {
			if errors.Is(err, app.ErrInvalid) && strings.Contains(err.Error(), "circle") {
				return nil
			}
			if errors.Is(err, app.ErrConflict) && strings.Contains(err.Error(), "it has to be finished") { // a step waits for an added task
				return agrees(r)
			}
			return []string{"error: " + err.Error()}
		}
		return agrees(r)
	}
	root, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "k3"})
	if err != nil {
		return fail([]string{err.Error()})
	}
	if why := step("start", nil); len(why) > 0 {
		return fail(why)
	}
	for i := range 120 {
		c, _ := r.s.S.GetCase(r.ctx, root.ID)
		if c.Instance.Status != engine.Running {
			x, err := r.s.Reopening(r.ctx, admin, root.ID)
			must(t, err)
			if again == 2 || i > 80 || len(x.Steps) == 0 {
				break
			}
			again++
			to := x.Steps[more.IntN(len(x.Steps))].Node
			_, err = r.s.Reopen(r.ctx, admin, root.ID, to, "x")
			if why := step("open again at "+to, err); len(why) > 0 {
				return fail(why)
			}
			continue
		}
		if m := more.IntN(6); m < 3 || i > 80 { // 0 and 1 add a task, 2 answers one
			ws, _ := r.s.S.ListWork(r.ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
			steps, tasks := []*store.Work{}, []*store.Work{}
			for _, w := range ws {
				if w.Extra != nil {
					tasks = append(tasks, w)
				} else {
					steps = append(steps, w)
				}
			}
			if i > 80 { // every one, or a step waits for ever
				for _, w := range tasks {
					_, err := r.s.Complete(r.ctx, u1, w.ID, map[string]any{"_reply": "yes"})
					if why := step("answer "+w.CaseNumber, err); len(why) > 0 {
						return fail(why)
					}
				}
			} else if m == 2 && len(tasks) > 0 {
				w := tasks[more.IntN(len(tasks))]
				_, err := r.s.Complete(r.ctx, u1, w.ID, map[string]any{"_reply": "yes"})
				if why := step("answer "+w.CaseNumber, err); len(why) > 0 {
					return fail(why)
				}
			} else if m < 2 && len(steps) > 0 {
				w, in := steps[more.IntN(len(steps))], app.ExtraIn{Title: "Opinion", Who: app.ExtraTo{User: "u1"}}
				if more.IntN(2) == 0 {
					in.Who = app.ExtraTo{Role: "clerk"}
				}
				if m == 0 {
					due := r.now.Add(48 * time.Hour)
					in.Before, in.DueAt = w.Node, &due
				}
				_, err := r.s.AddExtra(r.ctx, admin, w.CaseID, in)
				if why := step("add to "+w.CaseNumber+" before "+in.Before, err); len(why) > 0 {
					return fail(why)
				}
			}
		}
		var why []string
		k := rnd.IntN(12)
		if i > 80 { // to the end
			k = []int{0, 6, 8, 9}[rnd.IntN(4)]
		}
		switch {
		case k < 5:
			ws, _ := r.s.S.ListWork(r.ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen}})
			ws = slices.DeleteFunc(ws, func(w *store.Work) bool { return w.Extra != nil })
			if len(ws) > 0 {
				w := ws[rnd.IntN(len(ws))]
				_, err := r.s.Complete(r.ctx, clerk, w.ID, nil)
				why = step("complete "+w.CaseNumber+" "+w.Node, err)
			}
		case k < 8:
			n, err := r.s.RunJobs(r.ctx, "w", 5)
			r.now = r.now.Add(10 * time.Second)
			why = step(fmt.Sprint("jobs ", n), err)
		case k == 8:
			is, _ := r.s.S.ListIncidents(r.ctx, store.IncidentOpen, "")
			if len(is) > 0 {
				x := is[rnd.IntN(len(is))]
				_, err := r.s.ResolveIncident(r.ctx, admin, x.ID, "retry", "", nil, "")
				why = step("retry "+x.CaseNumber+" "+x.Node, err)
			}
		case k == 9:
			why = step("signal", r.s.Signal(r.ctx, admin, "go", nil))
		case k == 10:
			r.now = r.now.Add(25 * time.Hour)
			n, err := r.s.RunTimers(r.ctx)
			why = step(fmt.Sprint("timers ", n), err)
		case k == 11 && moves && moved < 3 && rnd.IntN(2) == 0:
			moved++
			x := rnd.IntN(len(kids))
			f := flows[x]
			if rnd.IntN(2) == 0 { // a reminder is new on every user step
				n := 0
				for _, part := range strings.Split(f, `<userTask id="`)[1:] {
					id, _, _ := strings.Cut(part, `"`)
					n++
					end := "<endEvent id=\"q" + fmt.Sprint(moved, "_", n) + "\"/>"
					b := fmt.Sprintf(`<boundaryEvent id="r%d_%d" attachedToRef="%s" cancelActivity="false"><timerEventDefinition><timeDuration>P2D</timeDuration></timerEventDefinition></boundaryEvent>%s<sequenceFlow id="qf%d_%d" sourceRef="r%d_%d" targetRef="q%d_%d"/>`, moved, n, id, end, moved, n, moved, n, moved, n)
					f = strings.Replace(f, `<userTask id="`+id+`" cm:role="clerk"/>`, `<userTask id="`+id+`" cm:role="clerk"/>`+b, 1)
				}
			}
			v := r.draft(kids[x], f)
			adds(v, offs[x])
			if bs, _ := r.s.S.GetBindings(r.ctx, vers[kids[x]]); len(bs) > 0 {
				if err := r.s.PutBindings(r.ctx, designer, v, bs); err != nil {
					t.Fatal(err)
				}
			}
			publish(t, r.s, r.ctx, v)
			res, err := r.s.Migrate(r.ctx, admin, app.MigrationRequest{From: vers[kids[x]], To: v})
			if err == nil && res.Failed > 0 {
				err = fmt.Errorf("%+v", res.Cases)
			}
			vers[kids[x]], flows[x] = v, f
			why = step("move "+kids[x], err)
		case k == 11:
			cs, _ := r.s.S.FindCases(r.ctx, store.CaseFilter{Status: "running"})
			x := cs[rnd.IntN(len(cs))]
			if x.ID != root.ID && rnd.IntN(2) == 0 {
				_, err := r.s.Cancel(r.ctx, admin, x.ID, "x")
				why = step("cancel "+x.Number, err)
			}
		}
		if len(why) > 0 {
			return fail(why)
		}
	}
	return true
}
