package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

// BPMNError is returned by handlers to raise a catchable BPMN error.
type BPMNError struct{ Code, Message string }

func (e *BPMNError) Error() string { return "bpmn error " + e.Code + ": " + e.Message }

// Turned is a call the other side turned down as it was: nothing was done
// there. Asked with other data it is another call.
type Turned struct{ Err error }

func (e *Turned) Error() string { return e.Err.Error() }
func (e *Turned) Unwrap() error { return e.Err }

// TurnedDown makes a Turned of err when the HTTP status says so. The others
// (busy, too early, broken) leave open what was done.
func TurnedDown(status int, err error) error {
	if status < 400 || status >= 500 || status == 408 || status == 409 || status == 425 || status == 429 {
		return err
	}
	return &Turned{err}
}

// Handlers connect automated tasks to the outside world.
type Handlers interface {
	// Service runs serviceTask / sendTask connectors (cm:connector, cm:url ...).
	Service(ctx context.Context, n *bpmn.Node, vars map[string]any) (map[string]any, error)
	// Rule runs businessRuleTask decisions (rule engine execute API, cm:rule).
	Rule(ctx context.Context, n *bpmn.Node, vars map[string]any) (map[string]any, error)
}

type NopHandlers struct{}

func (NopHandlers) Service(context.Context, *bpmn.Node, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (NopHandlers) Rule(context.Context, *bpmn.Node, map[string]any) (map[string]any, error) {
	return nil, nil
}

type Engine struct {
	H   Handlers
	Now func() time.Time
	// NewID generates unique ids (CUID in production).
	NewID func() string
	// Members finds the active people for a group step: everyone with the
	// role, and those named who can still act. Without it only named people work.
	Members func(ctx context.Context, role string, named []string) ([]string, error)
	// Zone is where the office is: the day a round opens begins there.
	Zone func(ctx context.Context) *time.Location
}

func New(h Handlers, newID func() string) *Engine {
	if h == nil {
		h = NopHandlers{}
	}
	return &Engine{H: h, Now: time.Now, NewID: newID}
}

// run carries the state of one engine call.
type run struct {
	e   *Engine
	ctx context.Context
	p   *bpmn.Process
	in  *Instance
	fx  *Effects
	by  string
	q   []*Token // tokens ready to move

	found map[[3]string]bool // see known
}

var ErrNotWaiting = errors.New("engine: token is not waiting for this trigger")

// Start creates a new instance at the given start event ("" = the none start).
func (e *Engine) Start(ctx context.Context, p *bpmn.Process, id, versionID, startNode string, vars map[string]any) (*Instance, *Effects, error) {
	in := &Instance{ID: id, ProcessID: p.ID, VersionID: versionID, Status: Running, Vars: map[string]any{}, App: AppOf(ctx)}
	for k, v := range vars {
		in.Vars[k] = v
	}
	r := e.newRun(ctx, p, in, "")
	var start *bpmn.Node
	for _, s := range p.StartNodes("") {
		if start == nil && (startNode == "" && s.Event == bpmn.EvNone || s.ID == startNode) { // of two without a kind the first drawn
			start = s
		}
	}
	if start == nil {
		if ss := p.StartNodes(""); len(ss) == 1 && startNode == "" {
			start = ss[0]
		} else {
			return nil, nil, fmt.Errorf("engine: start event %q not found", startNode)
		}
	}
	r.log(start.ID, "enter", "")
	r.leave(&Token{ID: r.tid(), Node: start.ID})
	return in, r.fx, r.drain()
}

func (e *Engine) newRun(ctx context.Context, p *bpmn.Process, in *Instance, by string) *run {
	return &run{e: e, ctx: ctx, p: p, in: in, fx: &Effects{}, by: by}
}

func (r *run) tid() string { r.in.Seq++; return fmt.Sprintf("t%d", r.in.Seq) }

func (r *run) log(node, ev, tok string) {
	r.in.History = append(r.in.History, HistoryEntry{At: r.e.Now(), Node: node, Event: ev, Token: tok, By: r.by})
}

func (r *run) vars(t *Token) map[string]any {
	if len(t.Locals) == 0 {
		return r.in.Vars
	}
	_, _, row := r.rowOf(t)
	m := make(map[string]any, len(r.in.Vars)+len(t.Locals)+len(row))
	for k, v := range r.in.Vars {
		m[k] = v
	}
	for k, v := range t.Locals {
		m[k] = v
	}
	for k, v := range row { // inside a row its columns count, with what was answered so far
		m[k] = v
	}
	if ev := r.elementVar(t); ev != "" && row != nil {
		m[ev] = row
	}
	return m
}

func (r *run) merge(out map[string]any) {
	for k, v := range out {
		r.in.Vars[k] = v
	}
}

func (r *run) findToken(id string) *Token {
	for _, t := range r.in.Tokens {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (r *run) addWaiting(t *Token, w WaitKind) {
	t.Wait = w
	if r.findToken(t.ID) == nil {
		r.in.Tokens = append(r.in.Tokens, t)
	}
}

func (r *run) remove(t *Token) {
	for i, x := range r.in.Tokens {
		if x.ID == t.ID {
			r.in.Tokens = append(r.in.Tokens[:i], r.in.Tokens[i+1:]...)
			return
		}
	}
}

// drain processes queued tokens until all are waiting or consumed.
func (r *run) drain() error {
	for guard := 0; r.in.Status == Running; guard++ {
		if guard > 100000 {
			return errors.New("engine: step limit exceeded (infinite loop?)")
		}
		if len(r.q) == 0 {
			// everybody waits: a condition may have come true, or the last
			// token a join waited for may have gone elsewhere
			if r.evalConditions() {
				continue
			}
			going, err := r.releaseJoin()
			if err != nil {
				return err
			}
			if !going {
				break
			}
			continue
		}
		t := r.q[0]
		r.q = r.q[1:]
		if t.Scope != "" && r.findToken(t.Scope) == nil { // the part it belongs to was cancelled meanwhile
			r.disarm(t)
			continue
		}
		if err := r.enter(t); err != nil {
			if err := r.failed(t, err); err != nil {
				return err
			}
		}
	}
	r.stuck()
	return nil
}

// failed: a business error is thrown into the model. After a technical one the
// token is parked as an incident instead of failing the whole case: operators
// retry, fix data or move it.
func (r *run) failed(t *Token, err error) error {
	var be *BPMNError
	if errors.As(err, &be) {
		return r.throwError(t, be.Code, be.Message)
	}
	r.raiseIncident(t, err)
	return nil
}

// releaseJoin lets one inclusive join go on that nothing can reach any more.
// One also goes on when all that could still come waits at a join itself, and
// would come by a way that has arrived here already: round a loop, only once
// this join has gone on.
func (r *run) releaseJoin() (bool, error) {
	open := func(t *Token) *bpmn.Node {
		if n := r.p.Nodes[t.Node]; t.Wait == WaitJoin && n != nil && n.Type == bpmn.InclusiveGateway {
			return n
		}
		return nil
	}
	for _, t := range r.in.Tokens {
		if n := open(t); n != nil && r.nobodyComes(t.Scope, n) {
			return true, r.goOn(t, n)
		}
	}
	for _, t := range r.in.Tokens {
		if n := open(t); n != nil && !slices.ContainsFunc(r.in.Tokens, func(x *Token) bool {
			return x.Scope == t.Scope && x.Node != t.Node && r.canReach(x.Node, t.Node) && (x.Wait != WaitJoin || r.brings(x, t.Scope, n))
		}) {
			return true, r.goOn(t, n)
		}
	}
	if !r.onlyJoins() {
		return false, nil
	}
	// joins that wait for each other round a loop: the first of them goes on
	for _, t := range r.in.Tokens {
		if n := open(t); n != nil && r.first(t) {
			return true, r.goOn(t, n)
		}
	}
	// or, in a loop with two ways in, the one that all the others lie behind for sure
	for _, t := range r.in.Tokens {
		if n := open(t); n != nil && !slices.ContainsFunc(r.in.Tokens, func(x *Token) bool {
			return x.Scope == t.Scope && x.Node != t.Node && r.canReach(x.Node, t.Node) && !(r.canReach(t.Node, x.Node) && r.mustPass(t.Node, x.Node))
		}) {
			return true, r.goOn(t, n)
		}
	}
	return false, nil
}

// first: of all that waits, nothing stands before t on the way ahead.
func (r *run) first(t *Token) bool {
	return !slices.ContainsFunc(r.in.Tokens, func(x *Token) bool {
		return x.Scope == t.Scope && x.Node != t.Node && r.ahead(x.Node, t.Node)
	})
}

// mustPass: from node there is no way to an end but through step.
func (r *run) mustPass(node, step string) bool {
	return !r.walk(node, func(fid string) bool {
		to := r.p.Nodes[r.p.Flows[fid].Target]
		return to.ID != step && len(to.Outgoing) == 0 && r.linked(to) == nil
	}, step, nil)
}

// brings: x may come to join n by a flow nobody has arrived by, and by none of
// those somebody has: it is one the join still waits for.
func (r *run) brings(x *Token, scope string, n *bpmn.Node) bool {
	came := map[string]bool{}
	for _, a := range r.at(scope, n.ID) {
		if a.Via == "" { // from before this was kept
			return true
		}
		for _, fid := range a.ways() {
			came[fid] = true
		}
	}
	fresh, again := false, false
	for _, fid := range n.Incoming {
		if !r.canUse(x.Node, fid, n.ID) {
			continue
		}
		if came[fid] {
			again = true
		} else {
			fresh = true
		}
	}
	return fresh && !again
}

func (r *run) goOn(t *Token, n *bpmn.Node) error {
	r.gather(t, n)
	if err := r.inclusiveSplit(t, n); err != nil {
		return r.failed(t, err)
	}
	return nil
}

// onlyJoins: nobody works, no time runs, nothing is called. What is inside a
// part or a repeated step says whether that goes on.
func (r *run) onlyJoins() bool {
	return !slices.ContainsFunc(r.in.Tokens, func(t *Token) bool { return t.Wait != WaitJoin && t.Wait != WaitScope && t.Wait != WaitMulti })
}

// stuck tells somebody about what could never move by itself: a part of the
// flow with nothing left inside, and joins that wait for a way nobody walks
// any more when only joins are left waiting.
func (r *run) stuck() {
	if r.in.Status != Running {
		return
	}
	filled := map[string]bool{}
	for _, t := range r.in.Tokens {
		filled[t.Scope] = true
	}
	for _, t := range slices.Clone(r.in.Tokens) {
		if (t.Wait == WaitScope || t.Wait == WaitMulti) && !filled[t.ID] {
			r.raiseIncident(t, errors.New("nothing is left to do inside this step, and it is not finished"))
		}
	}
	if len(r.in.Tokens) == 0 || !r.onlyJoins() {
		return
	}
	var join *Token
	for _, t := range r.in.Tokens {
		if t.Wait != WaitJoin {
			continue
		}
		// the one that is really stuck does not wait for another one
		first := r.first(t)
		if join == nil || first {
			join = t
		}
		if first {
			break
		}
	}
	if join == nil {
		return
	}
	here, came := r.at(join.Scope, join.Node), 0
	if r.p.Nodes[join.Node].Type == bpmn.ParallelGateway {
		here, came = arrived(here)
		join = here[0]
	} else {
		for _, x := range here {
			came += max(1, x.Came)
		}
	}
	var via []string
	for _, x := range here { // it stands for everybody who arrived
		via = append(via, x.ways()...)
		if x != join {
			r.remove(x)
		}
	}
	join.Came, join.Via = max(1, came), strings.Join(via, ",")
	r.raiseIncident(join, errors.New("the case waits here for a way that ended somewhere else"))
}

// ways are the flows a token at a join came by.
func (t *Token) ways() []string {
	if t.Via == "" {
		return nil
	}
	return strings.Split(t.Via, ",")
}

// WayGone is the way of a token whose line to the join is not drawn any more:
// it goes on with the others and is none they wait for.
const WayGone = "-"

// arrived picks those of the tokens at a join that came by different flows,
// and says how many ways that is: who comes twice by one way is for the next
// time.
func arrived(at []*Token) ([]*Token, int) {
	var one []*Token
	came, by := 0, map[string]bool{}
	for _, stood := range []bool{true, false} {
		for _, x := range at {
			if x.Via == WayGone {
				if stood {
					one = append(one, x)
				}
				continue
			}
			if (x.Came > 0) != stood || slices.ContainsFunc(x.ways(), func(fid string) bool { return by[fid] }) {
				continue
			}
			for _, fid := range x.ways() {
				by[fid] = true
			}
			one = append(one, x)
			came += max(1, x.Came)
		}
	}
	return one, came
}

// at are the tokens that wait at a join, also the one somebody was told about.
func (r *run) at(scope, join string) []*Token {
	var out []*Token
	for _, x := range r.in.Tokens {
		if x.Node == join && x.Scope == scope && (x.Wait == WaitJoin || x.Wait == WaitIncident && x.Came > 0) {
			out = append(out, x)
		}
	}
	return out
}

// asked forgets who a step was opened again for and what was asked: that was
// about this step, and never says who does the next one.
func (t *Token) asked() { t.Person, t.Note, t.Given = "", "", false }

// Leftover: somebody is named here who may only have been named for an earlier
// step. The caller, who keeps the history, finds out.
func (t *Token) Leftover() bool {
	return t.Person != "" && !t.Given && len(t.Back) == 0 && t.Wait == WaitUser && !t.MIInner
}

// leave moves token t along the outgoing flows of its node.
func (r *run) leave(t *Token) {
	n := r.p.Nodes[t.Node]
	t.asked()
	t.Key, t.Came = "", 0
	outs, err := r.ways(t, n)
	if err != nil { // the step is done; somebody has to say where the case goes
		t.Done = true
		r.raiseIncident(t, err)
		return
	}
	r.log(n.ID, "leave", t.ID)
	if len(outs) == 0 {
		r.scopeTokenDone(t)
		return
	}
	r.take(t, outs)
}

// ways are the flows a token leaves its node by. Conditions on the ways out of
// a step behave like an inclusive split; its default is for no condition true.
func (r *run) ways(t *Token, n *bpmn.Node) ([]string, error) {
	if r.p.Lost(n.ID) {
		return nil, errors.New("the line that leads on from here is not in the drawing")
	}
	if !bpmn.IsActivity(n.Type) {
		return n.Outgoing, nil
	}
	var out []string
	var bad, none error
	matched := false
	for _, fid := range n.Outgoing {
		if fid == n.DefaultFlow {
			continue
		}
		if c := r.p.Flows[fid].Condition; c != "" {
			ok, empty, err := holds(c, r.vars(t))
			if err != nil {
				bad = err
			} else if empty != nil { // not true, as long as there is another way
				none = empty
			}
			if !ok {
				continue
			}
			matched = true
		}
		out = append(out, fid)
	}
	if !matched && slices.Contains(n.Outgoing, n.DefaultFlow) {
		out = append(out, n.DefaultFlow)
	}
	if bad != nil { // another way may be true, but nobody knows about this one
		return nil, bad
	}
	if len(out) == 0 && none != nil {
		return nil, none
	}
	if len(out) == 0 && len(n.Outgoing) > 0 {
		return nil, errors.New("no condition after this step is true, so nothing says where the case goes")
	}
	return out, nil
}

func (r *run) take(t *Token, flowIDs []string) {
	t.asked() // of a case that stood at a gateway when tokens still kept them
	for i, fid := range flowIDs {
		nt := t
		if i > 0 {
			nt = &Token{ID: r.tid(), Scope: t.Scope, Locals: t.Locals}
		}
		nt.Node, nt.Wait, nt.Via = r.p.Flows[fid].Target, WaitNone, ""
		if len(r.p.Nodes[nt.Node].Incoming) > 1 && joins(r.p.Nodes[nt.Node]) {
			nt.Via = fid
		}
		r.q = append(r.q, nt)
	}
}

func (r *run) enter(t *Token) error {
	n := r.p.Nodes[t.Node]
	if n == nil {
		return fmt.Errorf("engine: unknown node %s", t.Node)
	}
	if t.Done {
		t.Done = false
		r.leave(t)
		return nil
	}
	r.log(n.ID, "enter", t.ID)

	if !t.MIInner && n.Type == bpmn.UserTask {
		if p, err := PanelOf(n); err != nil {
			return err
		} else if p != nil {
			return r.enterPanel(t, n, p)
		}
	}
	if n.Type == bpmn.UserTask {
		if x, err := RepeatOf(n); err != nil {
			return err
		} else if x != nil && !t.MIInner {
			return r.enterRepeat(t, n, x)
		} else if x != nil && r.awaits(t, n) {
			return nil
		}
	}
	if n.MultiInstance != nil && !t.MIInner && bpmn.IsActivity(n.Type) {
		return r.enterMulti(t, n)
	}

	switch n.Type {
	case bpmn.StartEvent:
		r.leave(t)

	case bpmn.EndEvent:
		return r.enterEnd(t, n)

	case bpmn.UserTask, bpmn.ManualTask, bpmn.Task:
		r.ask(t, n)

	case bpmn.ReceiveTask:
		t.Message = firstNonEmpty(n.MessageRef, n.Ext["message"], n.Name)
		r.addWaiting(t, WaitMessage)
		r.armBoundaries(t, n)

	case bpmn.ServiceTask, bpmn.SendTask, bpmn.BusinessRuleTask:
		if n.Type == bpmn.SendTask {
			r.fx.Outbound = append(r.fx.Outbound, Outbound{Kind: "message", Name: firstNonEmpty(n.MessageRef, n.Ext["message"], n.Name), Vars: r.vars(t)})
		}
		kind := JobService
		if n.Type == bpmn.BusinessRuleTask {
			kind = JobRule
		}
		if n.Ext["url"] == "" && n.Ext["rule"] == "" && n.Ext["connector"] == "" && n.Ext["decision"] == "" {
			r.complete(t) // nothing to call: pass-through step
			return nil
		}
		// External work never runs inside the engine step: it becomes a job
		// executed (and retried) by a worker, which reports back.
		r.addWaiting(t, WaitJob)
		r.armBoundaries(t, n)
		r.fx.NewJobs = append(r.fx.NewJobs, Job{InstanceID: r.in.ID, TokenID: t.ID, Node: n.ID, Kind: kind, Vars: copyVars(r.vars(t)), Key: t.Key})
		t.Key = ""

	case bpmn.ScriptTask:
		out, err := runScript(n.Script, r.vars(t))
		if err != nil {
			return err
		}
		r.keep(t, out)
		r.complete(t)

	case bpmn.SubProcess, bpmn.Transaction, bpmn.AdHocSubProcess:
		r.addWaiting(t, WaitScope)
		r.armBoundaries(t, n)
		starts := r.p.StartNodes(n.ID)
		if len(starts) == 0 {
			return fmt.Errorf("engine: sub-process %s has no start event", n.ID)
		}
		for _, s := range starts {
			if s.Event == bpmn.EvNone {
				r.q = append(r.q, &Token{ID: r.tid(), Node: s.ID, Scope: t.ID, Locals: t.Locals})
			}
		}

	case bpmn.CallActivity:
		r.addWaiting(t, WaitCall)
		r.armBoundaries(t, n)
		r.fx.StartChildren = append(r.fx.StartChildren, StartChild{ParentID: r.in.ID, ParentToken: t.ID,
			ProcessKey: firstNonEmpty(n.CalledElem, n.Ext["processKey"]), Vars: r.childVars(t), Row: r.rowField(t)})

	case bpmn.ExclusiveGateway:
		return r.exclusive(t, n)

	case bpmn.ParallelGateway:
		if len(n.Incoming) > 1 {
			if !r.join(t, n, len(n.Incoming)) {
				return nil
			}
		}
		r.take(t, n.Outgoing)

	case bpmn.InclusiveGateway:
		if len(n.Incoming) > 1 {
			if !r.inclusiveJoin(t, n) {
				return nil
			}
		}
		return r.inclusiveSplit(t, n)

	case bpmn.EventBasedGateway:
		r.addWaiting(t, WaitEventGW)
		for _, fid := range n.Outgoing {
			tgt := r.p.Nodes[r.p.Flows[fid].Target]
			if tgt.Event == bpmn.EvTimer {
				r.fx.NewTimers = append(r.fx.NewTimers, r.clock(t.ID, tgt))
			}
		}

	case bpmn.IntermediateCatchEvent:
		switch n.Event {
		case bpmn.EvTimer:
			due, _, err := r.due(n.TimerExpr)
			if err != nil {
				return err
			}
			r.addWaiting(t, WaitTimer)
			r.fx.NewTimers = append(r.fx.NewTimers, Timer{InstanceID: r.in.ID, TokenID: t.ID, Node: n.ID, DueAt: due})
		case bpmn.EvMessage:
			t.Message = firstNonEmpty(n.MessageRef, n.Name)
			r.addWaiting(t, WaitMessage)
		case bpmn.EvSignal:
			t.Signal = firstNonEmpty(n.SignalRef, n.Name)
			r.addWaiting(t, WaitSignal)
		case bpmn.EvConditional:
			if ok, _ := evalBool(n.ConditionExp, r.vars(t)); ok {
				r.leave(t)
			} else {
				t.Cond = n.ConditionExp
				r.addWaiting(t, WaitCondition)
			}
		case bpmn.EvLink: // a catch link is a pass-through target
			r.leave(t)
		default:
			return fmt.Errorf("engine: intermediate catch %s not executable", n.Event)
		}

	case bpmn.IntermediateThrowEvent:
		switch n.Event {
		case bpmn.EvLink:
			if c := r.linked(n); c != nil {
				t.Node = c.ID
				r.q = append(r.q, t)
				return nil
			}
			return fmt.Errorf("engine: link target %q not found", n.MessageRef)
		case bpmn.EvMessage:
			r.fx.Outbound = append(r.fx.Outbound, Outbound{Kind: "message", Name: firstNonEmpty(n.MessageRef, n.Name), Vars: r.vars(t)})
		case bpmn.EvSignal:
			if !r.signal(t, n) {
				return nil
			}
		case bpmn.EvEscalation:
			if r.escalate(t, n.ErrorCode) {
				return nil
			}
		}
		r.leave(t)

	default:
		return fmt.Errorf("engine: element %s (%s) is not executable yet", n.ID, n.Type)
	}
	return nil
}

// ask makes the work of a step people do.
func (r *run) ask(t *Token, n *bpmn.Node) {
	r.addWaiting(t, WaitUser)
	r.fx.NewWork = append(r.fx.NewWork, r.workItem(t, n))
	r.armBoundaries(t, n)
}

// complete finishes an activity token: multi-instance inner tokens report to
// their container, everything else leaves normally.
func (r *run) complete(t *Token) {
	r.disarm(t)
	if t.MIInner {
		r.remove(t)
		c := r.findToken(t.Scope)
		if c == nil {
			return
		}
		c.MIOpen--
		n := r.p.Nodes[c.Node]
		if n.MultiInstance != nil && (n.MultiInstance.Sequential || c.MIOpen == 0) && c.MINext < len(c.MIItems) {
			r.spawnInner(c, n)
			for !n.MultiInstance.Sequential && c.MINext < len(c.MIItems) { // one after the other until this version
				r.spawnInner(c, n)
			}
			return
		}
		if c.MIOpen == 0 {
			r.decide(c, n)
			r.disarm(c) // the deadline of the whole step
			r.remove(c)
			r.leave(c)
		}
		return
	}
	r.remove(t)
	if k := len(t.Back); k > 0 { // opened again on request: return to who asked
		b := t.Back[k-1]
		r.log(t.Node, "leave", t.ID)
		if b.Group {
			b.By = "" // everyone in the group is asked again
		}
		r.q = append(r.q, &Token{ID: r.tid(), Node: b.Node, Scope: t.Scope, Locals: t.Locals, Back: t.Back[:k-1], Person: b.By, Given: true})
		return
	}
	r.leave(t)
}

func (r *run) workItem(t *Token, n *bpmn.Node) WorkItem {
	w := WorkItem{ID: r.e.NewID(), InstanceID: r.in.ID, TokenID: t.ID, Node: n.ID,
		Name: firstNonEmpty(n.Name, n.ID), Role: n.Ext["role"], Assignee: n.Ext["assignee"],
		UI: UIMode(firstNonEmpty(n.Ext["ui"], string(UIForm))), FormKey: n.Ext["form"], URL: n.Ext["url"],
		SLA: n.Ext["sla"], Input: r.workInput(t)}
	if w.Role == "" {
		if l := r.p.LaneOf(n.ID); l != nil {
			w.Role = firstNonEmpty(l.Role, l.Name)
		}
	}
	if strings.HasPrefix(w.Assignee, "${") {
		if v, err := evalAny(w.Assignee, r.vars(t)); err == nil {
			w.Assignee = fmt.Sprint(v)
		}
	}
	if t.Person != "" {
		w.Assignee, w.Fixed, w.Note = t.Person, true, t.Note
		if t.Note != "" && len(t.Back) > 0 {
			w.NoteBy = t.Back[len(t.Back)-1].By
		}
	}
	if p, err := PanelOf(n); err == nil {
		panelWork(t, p, &w)
	}
	if w.SLA != "" {
		if due, err := r.later(w.SLA); err == nil {
			w.DueAt = &due
		}
	}
	if x, err := RepeatOf(n); err == nil && x != nil && t.MIInner {
		r.roundWork(t, &w)
	}
	if n.Type == bpmn.ManualTask && w.UI == UIForm && w.FormKey == "" {
		w.UI = UINone
	}
	return w
}

func (r *run) enterMulti(t *Token, n *bpmn.Node) error {
	mi := n.MultiInstance
	var items []any
	if mi.Collection != "" {
		v, err := evalAny(mi.Collection, r.vars(t))
		if err != nil {
			return err
		}
		switch x := v.(type) {
		case nil: // a table nobody filled in has no rows
		case []any:
			items = x
		case []string:
			for _, s := range x {
				items = append(items, s)
			}
		default:
			return fmt.Errorf("engine: multi-instance collection %q is not a list", mi.Collection)
		}
	} else if mi.Cardinality != "" {
		v, err := evalAny(mi.Cardinality, r.vars(t))
		if err != nil {
			return err
		}
		k, _ := toInt(v)
		for i := 0; i < k; i++ {
			items = append(items, i)
		}
	}
	if len(items) == 0 {
		r.leave(t)
		return nil
	}
	t.MIItems, t.MINext, t.MIOpen = items, 0, 0
	r.addWaiting(t, WaitMulti)
	r.armBoundaries(t, n)
	if mi.Sequential {
		r.spawnInner(t, n)
	} else {
		for range items {
			r.spawnInner(t, n)
		}
	}
	return nil
}

func (r *run) spawnInner(c *Token, n *bpmn.Node) {
	i := c.MINext
	c.MINext++
	c.MIOpen++
	loc := map[string]any{"loopCounter": i}
	for k, v := range c.Locals {
		loc[k] = v
	}
	if ev := n.MultiInstance.ElementVar; ev != "" {
		loc[ev] = c.MIItems[i]
	}
	r.q = append(r.q, &Token{ID: r.tid(), Node: n.ID, Scope: c.ID, Locals: loc, MIInner: true})
}

func (r *run) exclusive(t *Token, n *bpmn.Node) error {
	if len(n.Incoming) > 1 && len(n.Outgoing) == 1 { // merge
		r.take(t, n.Outgoing)
		return nil
	}
	other := n.DefaultFlow
	for _, fid := range n.Outgoing {
		f := r.p.Flows[fid]
		if fid == n.DefaultFlow {
			continue
		}
		if f.Condition == "" { // the way for every other case, wherever it was drawn
			if other == "" {
				other = fid
			}
			continue
		}
		ok, err := evalBool(f.Condition, r.vars(t))
		if err != nil {
			return fmt.Errorf("engine: gateway %s flow %s: %w", n.ID, fid, err)
		}
		if ok {
			r.take(t, []string{fid})
			return nil
		}
	}
	if other != "" {
		r.take(t, []string{other})
		return nil
	}
	return fmt.Errorf("engine: exclusive gateway %s: no condition matched and no default flow", n.ID)
}

func (r *run) inclusiveSplit(t *Token, n *bpmn.Node) error {
	var chosen []string
	for _, fid := range n.Outgoing {
		f := r.p.Flows[fid]
		if fid == n.DefaultFlow {
			continue
		}
		ok := f.Condition == ""
		if !ok {
			var err error
			if ok, err = evalBool(f.Condition, r.vars(t)); err != nil {
				return err
			}
		}
		if ok {
			chosen = append(chosen, fid)
		}
	}
	if len(chosen) == 0 && n.DefaultFlow != "" {
		chosen = []string{n.DefaultFlow}
	}
	if len(chosen) == 0 {
		return fmt.Errorf("engine: inclusive gateway %s: no outgoing flow selected", n.ID)
	}
	r.take(t, chosen)
	return nil
}

// join parks t at gateway n; returns true (with t continuing) when `need`
// tokens of the same scope have arrived. Arrived tokens are merged into t.
func (r *run) join(t *Token, n *bpmn.Node, need int) bool {
	r.addWaiting(t, WaitJoin)
	one, came := arrived(r.at(t.Scope, n.ID))
	if came < need {
		return false
	}
	if !slices.Contains(one, t) { // the one of its way that came first stays for the next time
		i := slices.IndexFunc(one, func(x *Token) bool { return x.Came == 0 && x.Via == t.Via })
		if i < 0 {
			return false
		}
		one[i] = t
	}
	for _, x := range one {
		r.remove(x)
	}
	t.Wait, t.Came, t.Via = WaitNone, 0, ""
	return true
}

func (r *run) inclusiveJoin(t *Token, n *bpmn.Node) bool {
	r.addWaiting(t, WaitJoin)
	if !r.nobodyComes(t.Scope, n) {
		return false
	}
	r.gather(t, n)
	return true
}

// nobodyComes: no other live token of the scope can still reach n.
func (r *run) nobodyComes(scope string, n *bpmn.Node) bool {
	for _, x := range r.in.Tokens {
		if x.Scope == scope && x.Node != n.ID && r.canReach(x.Node, n.ID) {
			return false
		}
	}
	for _, x := range r.q {
		if x.Scope == scope && (x.Node == n.ID || r.canReach(x.Node, n.ID)) { // the last to arrive goes on
			return false
		}
	}
	return true
}

// gather makes the tokens that wait at join n one: t, which goes on.
func (r *run) gather(t *Token, n *bpmn.Node) {
	for _, x := range r.at(t.Scope, n.ID) {
		r.remove(x)
	}
	t.Wait, t.Came, t.Via = WaitNone, 0, ""
}

// joins: tokens that come to n by several flows wait there for each other.
func joins(n *bpmn.Node) bool {
	return n.Type == bpmn.ParallelGateway || n.Type == bpmn.InclusiveGateway
}

// canReach: a token at from may come to the join at to, by the ways drawn, by
// what hangs on the edge of a step (a deadline, an error) or by a link. A way
// back is the next round, and does not count, for who has met on his way what
// waits at the join: past a join that lies behind it. Whoever goes back alone
// comes in this round.
func (r *run) canReach(from, to string) bool {
	type place struct {
		node string
		met  bool
	}
	met := func(id string) bool {
		return id != to && r.p.Nodes[id] != nil && joins(r.p.Nodes[id]) && r.ahead(to, id)
	}
	seen := map[place]bool{}
	stack := []place{{from, met(from)}}
	for len(stack) > 0 {
		at := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[at] {
			continue
		}
		seen[at] = true
		if r.p.Nodes[at.node] == nil { // not moved to this version yet: nobody can say
			return true
		}
		for _, fid := range r.p.Nodes[at.node].Outgoing {
			next := r.p.Flows[fid].Target
			if at.met && r.back(fid) && r.always(next, to) {
				continue
			}
			if next == to {
				return true
			}
			stack = append(stack, place{next, at.met || met(next)})
		}
		for _, id := range r.aside(at.node) {
			stack = append(stack, place{id, at.met})
		}
	}
	return false
}

// ahead: there is a way from one step to another that never goes back.
func (r *run) ahead(from, to string) bool {
	return r.known("ahead", from, to, func() bool {
		return r.walk(from, func(fid string) bool { return !r.back(fid) && r.p.Flows[fid].Target == to }, "", r.back)
	})
}

// back: the flow leads back to a step everybody passed on the way to where it begins.
func (r *run) back(fid string) bool {
	f := r.p.Flows[fid]
	return f.Source == f.Target || r.always(f.Target, f.Source)
}

// always: nobody comes to node without passing step. Cases begin at a start,
// and at a step nothing leads to: a stage somebody puts a case in.
func (r *run) always(step, node string) bool {
	if step == node {
		return false
	}
	return r.known("always", step, node, func() bool {
		if from := r.origins(node); from != nil {
			return !slices.ContainsFunc(from, func(id string) bool { return id != step && !r.always(step, id) })
		}
		reached := false
		for _, s := range r.p.Nodes {
			if s.Parent != r.p.Nodes[node].Parent || len(s.Incoming) > 0 || s.Type == bpmn.BoundaryEvent || s.Type == bpmn.IntermediateCatchEvent && s.Event == bpmn.EvLink {
				continue
			}
			to := func(fid string) bool { return r.p.Flows[fid].Target == node }
			if s.ID == node || s.ID != step && r.walk(s.ID, to, step, nil) {
				return false
			}
			reached = reached || s.ID == step || r.walk(s.ID, to, "", nil)
		}
		return reached
	})
}

// known keeps what was found out about the drawing while the case goes on.
func (r *run) known(what, a, b string, find func() bool) bool {
	key := [3]string{what, a, b}
	v, ok := r.found[key]
	if !ok {
		v = find()
		if r.found == nil {
			r.found = map[[3]string]bool{}
		}
		r.found[key] = v
	}
	return v
}

// canUse: a token at from may walk flow fid without passing node.
func (r *run) canUse(from, fid, node string) bool {
	return r.walk(from, func(x string) bool { return x == fid }, node, nil)
}

func (r *run) walk(from string, found func(fid string) bool, not string, skip func(fid string) bool) bool {
	seen := map[string]bool{not: true}
	stack := []string{from}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		if r.p.Nodes[id] == nil { // not moved to this version yet: nobody can say
			return true
		}
		for _, fid := range r.p.Nodes[id].Outgoing {
			if skip != nil && skip(fid) {
				continue
			}
			if found(fid) {
				return true
			}
			stack = append(stack, r.p.Flows[fid].Target)
		}
		stack = append(stack, r.aside(id)...)
	}
	return false
}

// aside are the steps one comes to from another without a line: what hangs on
// its edge, and where a link leads.
func (r *run) aside(id string) []string {
	var out []string
	for _, b := range r.p.Boundaries(id) {
		out = append(out, b.ID)
	}
	if c := r.linked(r.p.Nodes[id]); c != nil {
		out = append(out, c.ID)
	}
	return out
}

// origins are the steps one comes to node from without a line.
func (r *run) origins(node string) []string {
	n := r.p.Nodes[node]
	if n.Type == bpmn.BoundaryEvent {
		return []string{n.AttachedTo}
	}
	var out []string
	if n.Type == bpmn.IntermediateCatchEvent && n.Event == bpmn.EvLink {
		for _, x := range r.p.Nodes {
			if r.linked(x) == n {
				out = append(out, x.ID)
			}
		}
	}
	return out
}

// linked is where a link leads.
func (r *run) linked(n *bpmn.Node) *bpmn.Node {
	if n.Type != bpmn.IntermediateThrowEvent || n.Event != bpmn.EvLink {
		return nil
	}
	for _, c := range r.p.Nodes {
		if c.Type == bpmn.IntermediateCatchEvent && c.Event == bpmn.EvLink && c.MessageRef == n.MessageRef && c.Parent == n.Parent {
			return c
		}
	}
	return nil
}

func (r *run) enterEnd(t *Token, n *bpmn.Node) error {
	switch n.Event {
	case bpmn.EvTerminate:
		if t.Scope == "" {
			r.cancelScope("")
			r.finishInstance()
			return nil
		}
		c := r.findToken(t.Scope)
		r.cancelScope(t.Scope)
		if c != nil {
			r.complete(c) // one of several goes back to its step
		}
		return nil
	case bpmn.EvError:
		return r.throwError(t, firstNonEmpty(n.ErrorCode, n.ID), n.Name)
	case bpmn.EvMessage:
		r.fx.Outbound = append(r.fx.Outbound, Outbound{Kind: "message", Name: firstNonEmpty(n.MessageRef, n.Name), Vars: r.vars(t)})
	case bpmn.EvSignal:
		if !r.signal(t, n) {
			return nil
		}
	case bpmn.EvEscalation:
		if r.escalate(t, n.ErrorCode) {
			return nil
		}
	}
	r.scopeTokenDone(t)
	return nil
}

// scopeTokenDone consumes t and completes its scope when it was the last token.
func (r *run) scopeTokenDone(t *Token) {
	r.remove(t)
	for _, x := range r.in.Tokens {
		if x.Scope == t.Scope {
			return
		}
	}
	for _, x := range r.q {
		if x.Scope == t.Scope {
			return
		}
	}
	if t.Scope == "" {
		r.finishInstance()
		return
	}
	if c := r.findToken(t.Scope); c != nil {
		if c.Wait == WaitMulti { // inner token of a multi-instance sub-process
			return
		}
		r.complete(c)
	}
}

func (r *run) finishInstance() {
	r.in.Status = Completed
	r.in.Tokens = nil
	r.q = nil
	r.fx.Completed = true
}

// cancelScope removes every token (recursively) inside container scope.
func (r *run) cancelScope(scope string) {
	for _, x := range append([]*Token(nil), r.in.Tokens...) {
		if x.Scope == scope {
			r.cancelToken(x)
		}
	}
	var q []*Token
	for _, x := range r.q {
		if x.Scope != scope {
			q = append(q, x)
		}
	}
	r.q = q
}

func (r *run) cancelToken(t *Token) {
	r.cancelScope(t.ID)
	r.disarm(t)
	if t.Wait == WaitCall {
		r.fx.forget(nil, nil, []string{t.ID})
		r.fx.CancelChild = append(r.fx.CancelChild, t.ID)
	}
	r.remove(t)
	r.log(t.Node, "cancel", t.ID)
}

// armBoundaries schedules timers for boundary events of a waiting activity.
func (r *run) armBoundaries(t *Token, n *bpmn.Node) {
	if t.MIInner {
		return // boundaries belong to the multi-instance container
	}
	for _, b := range r.p.Boundaries(n.ID) {
		if b.Event == bpmn.EvTimer {
			r.fx.NewTimers = append(r.fx.NewTimers, r.clock(t.ID, b))
		}
	}
}

// disarm takes back what was asked for on behalf of t: kept work, timers and
// calls, and those of this very run, which nobody has seen yet.
func (r *run) disarm(t *Token) {
	r.fx.forget([]string{t.ID}, []string{t.ID}, nil)
	r.fx.CancelWork = append(r.fx.CancelWork, t.ID)
	r.fx.CancelTimers = append(r.fx.CancelTimers, t.ID)
}

// fireBoundary triggers boundary event b attached to the activity held by t.
func (r *run) fireBoundary(t *Token, b *bpmn.Node) {
	r.log(b.ID, "enter", t.ID)
	nt := &Token{ID: r.tid(), Node: b.ID, Scope: t.Scope, Locals: t.Locals}
	if b.CancelActivity {
		r.cancelToken(t)
	}
	r.leave(nt)
}

// throwError propagates a BPMN error outward from token t.
func (r *run) throwError(t *Token, code, msg string) error {
	r.log(t.Node, "error", t.ID)
	cur := t
	for {
		if cur.MIInner { // an event on the edge belongs to the whole step, not to one of its rows
			if c := r.findToken(cur.Scope); c != nil {
				if cur == t {
					r.remove(t)
				}
				cur = c
			}
		}
		// boundary on the activity the token sits on (a task raising the
		// error) or on an enclosing sub-process / multi-instance container
		if bpmn.IsActivity(r.p.Nodes[cur.Node].Type) {
			if b := r.matchBoundary(cur.Node, bpmn.EvError, code); b != nil {
				r.fireBoundary(cur, b)
				return nil
			}
		}
		if cur == t {
			r.remove(t)
		}
		if cur.Scope == "" {
			r.cancelScope("")
			r.in.Status, r.in.Error, r.in.ErrorCode = Failed, fmt.Sprintf("uncaught BPMN error %s %s", code, msg), code
			r.fx.Stopped = true
			r.q = nil
			return nil
		}
		c := r.findToken(cur.Scope)
		if c == nil {
			return fmt.Errorf("engine: lost scope %s", cur.Scope)
		}
		cur = c
	}
}

// catches: a step around t, or its own, has a way on for this error.
func (r *run) catches(t *Token, code string) bool {
	for t != nil {
		if !t.MIInner && r.matchBoundary(t.Node, bpmn.EvError, code) != nil {
			return true
		}
		t = r.findToken(t.Scope)
	}
	return false
}

// escalate tells the parts around t; true when that ended the part t is in.
func (r *run) escalate(t *Token, code string) bool {
	for s := t.Scope; s != ""; {
		c := r.findToken(s)
		if c == nil {
			return false
		}
		if c.MIInner {
			s = c.Scope
			continue
		}
		if b := r.matchBoundary(c.Node, bpmn.EvEscalation, code); b != nil {
			r.fireBoundary(c, b)
			return b.CancelActivity
		}
		s = c.Scope
	}
	return false
}

func (r *run) matchBoundary(activity string, ev bpmn.EventKind, code string) *bpmn.Node {
	var catchAll *bpmn.Node
	for _, b := range r.p.Boundaries(activity) {
		if b.Event != ev {
			continue
		}
		if b.ErrorCode == code {
			return b
		}
		if b.ErrorCode == "" {
			catchAll = b
		}
	}
	return catchAll
}

// evalConditions moves the tokens whose condition is true now.
func (r *run) evalConditions() bool {
	moved := false
	for _, t := range append([]*Token(nil), r.in.Tokens...) {
		if t.Wait != WaitCondition {
			continue
		}
		if ok, _ := evalBool(t.Cond, r.vars(t)); ok {
			r.remove(t)
			t.Cond = ""
			r.leave(t)
			moved = true
		}
	}
	return moved
}

// clock is the timer of node n that starts to run now for a token. A time
// nobody can work out is no reason to stop the step it hangs on, and none to
// forget it: the timer waits without a time and says why.
func (r *run) clock(token string, n *bpmn.Node) Timer {
	tm := Timer{InstanceID: r.in.ID, TokenID: token, Node: n.ID}
	due, again, err := r.due(n.TimerExpr)
	if err != nil {
		tm.Unset, tm.DueAt = err.Error(), r.e.Now().AddDate(200, 0, 0)
		tm.Move(n.ID)
		return tm
	}
	tm.DueAt = due
	if n.Type == bpmn.BoundaryEvent && !n.CancelActivity { // else it ends what it hangs on
		tm.Again = again
	}
	return tm
}

// due is when a time that starts to run now comes, and what it goes on with
// when it comes several times.
func (r *run) due(expr string) (time.Time, *Again, error) {
	kind, val, _ := strings.Cut(expr, ":")
	if val == "" {
		kind, val = "timeDuration", expr
	}
	if val = strings.TrimSpace(val); strings.HasPrefix(val, "${") {
		v, err := evalAny(val, r.in.Vars)
		if err != nil {
			return time.Time{}, nil, err
		}
		if v == nil || v == "" {
			return time.Time{}, nil, fmt.Errorf("nothing is filled in for %q", unwrap(val))
		}
		val = strings.TrimSpace(fmt.Sprint(v))
	}
	now := r.e.Now()
	switch kind {
	case "timeDate":
		at, err := moment(val, r.zone())
		if err != nil {
			err = fmt.Errorf("%q is no date", val)
		}
		return at, nil, err
	case "timeCycle":
		of, repeats, from, every, err := readCycle(val, r.zone())
		if err != nil {
			return time.Time{}, nil, err
		}
		if from.IsZero() && !repeats {
			at, err := r.later(every)
			return at, nil, err
		}
		if !repeats {
			return from, nil, nil
		}
		again := &Again{Every: every, From: from, Of: of}
		if from.IsZero() { // counted from now, which is not one of them: from the first one, a month after the 31st would stay at the 28th
			if again.From, again.Nth = now, 1; of > 0 {
				again.Of++
			}
		}
		if next, at := again.next(now, r.zone()); next != nil {
			return at.In(now.Location()), next, nil
		}
		return from, nil, nil // all of them are over: it is late, once
	}
	at, err := r.later(val)
	return at, nil, err
}

// later is the time a span from now, by the calendar of the office.
func (r *run) later(span string) (time.Time, error) {
	s, err := ParseSpan(span)
	now := r.e.Now()
	return s.After(now.In(r.zone()), 1).In(now.Location()), err
}

func (r *run) raiseIncident(t *Token, err error) {
	t.Error = err.Error()
	r.addWaiting(t, WaitIncident)
	r.log(t.Node, "incident", t.ID)
	r.fx.Incidents = append(r.fx.Incidents, Incident{InstanceID: r.in.ID, TokenID: t.ID, Node: t.Node, Message: err.Error()})
}

// ---------- external triggers ----------

// CompleteJob reports a successful job (service / rule task) with its output.
func (e *Engine) CompleteJob(ctx context.Context, p *bpmn.Process, in *Instance, tokenID string, out map[string]any) (*Effects, error) {
	r, err := e.load(ctx, p, in, "system:job")
	if err != nil {
		return nil, err
	}
	t := r.findToken(tokenID)
	if t == nil || t.Wait != WaitJob {
		return nil, ErrNotWaiting
	}
	r.keep(t, out)
	r.complete(t)
	return r.fx, r.drain()
}

// FailJob reports a job that gave up. A *BPMNError is thrown into the model
// (catchable by boundary events); anything else becomes an incident.
func (e *Engine) FailJob(ctx context.Context, p *bpmn.Process, in *Instance, tokenID string, jobErr error) (*Effects, error) {
	r, err := e.load(ctx, p, in, "system:job")
	if err != nil {
		return nil, err
	}
	t := r.findToken(tokenID)
	if t == nil || t.Wait != WaitJob {
		return nil, ErrNotWaiting
	}
	var be *BPMNError
	if errors.As(jobErr, &be) {
		r.disarm(t)
		if err := r.throwError(t, be.Code, be.Message); err != nil {
			return nil, err
		}
		return r.fx, r.drain()
	}
	r.raiseIncident(t, jobErr)
	return r.fx, nil
}

// Retry re-executes the step of a token parked as an incident.
func (e *Engine) Retry(ctx context.Context, p *bpmn.Process, in *Instance, tokenID, by string) (*Effects, error) {
	r, err := e.load(ctx, p, in, by)
	if err != nil {
		return nil, err
	}
	t := r.findToken(tokenID)
	if t == nil || t.Wait != WaitIncident {
		return nil, ErrNotWaiting
	}
	r.disarm(t) // its deadlines run anew with the step
	r.remove(t)
	t.Wait, t.Error = WaitNone, ""
	r.q = append(r.q, t)
	return r.fx, r.drain()
}

func (e *Engine) load(ctx context.Context, p *bpmn.Process, in *Instance, by string) (*run, error) {
	if in.Status != Running {
		return nil, fmt.Errorf("engine: instance %s is %s", in.ID, in.Status)
	}
	return e.newRun(ctx, p, in, by), nil
}

// CompleteTask completes the user/manual task held by token tokenID.
func (e *Engine) CompleteTask(ctx context.Context, p *bpmn.Process, in *Instance, tokenID, by string, out map[string]any) (*Effects, error) {
	r, err := e.load(ctx, p, in, by)
	if err != nil {
		return nil, err
	}
	t := r.findToken(tokenID)
	if t == nil || t.Wait != WaitUser {
		return nil, ErrNotWaiting
	}
	if n := p.Nodes[t.Node]; t.MIInner && n != nil {
		if pn, err := PanelOf(n); err != nil {
			return nil, err
		} else if pn != nil {
			if err := r.answerPanel(t, n, pn, by, out); err != nil {
				return nil, err
			}
			return r.fx, r.drain()
		}
		if x, err := RepeatOf(n); err == nil && x != nil {
			r.keepRound(t, by, out)
			r.complete(t)
			return r.fx, r.drain()
		}
	}
	r.keep(t, out)
	r.complete(t)
	return r.fx, r.drain()
}

// FireTimer handles a due timer (catch event, boundary or event gateway).
func (e *Engine) FireTimer(ctx context.Context, p *bpmn.Process, in *Instance, tm Timer) (*Effects, error) {
	r, err := e.load(ctx, p, in, "system:timer")
	if err != nil {
		return nil, err
	}
	t := r.findToken(tm.TokenID)
	if t == nil {
		return r.fx, nil // token already moved on; stale timer
	}
	n := p.Nodes[tm.Node]
	switch {
	case n == nil: // the version the case moved to has no such timer
		return r.fx, nil
	case n.Type == bpmn.BoundaryEvent:
		if n.AttachedTo != t.Node || t.Done { // the deadline of a step the token has left or done
			return r.fx, nil
		}
		if tm.Again != nil && !n.CancelActivity {
			if next, at := tm.Again.next(e.Now(), r.zone()); next != nil {
				r.fx.NewTimers = append(r.fx.NewTimers, Timer{InstanceID: in.ID, TokenID: t.ID, Node: n.ID, DueAt: at.In(e.Now().Location()), Again: next})
			}
		}
		r.fireBoundary(t, n)
	case t.Wait == WaitEventGW:
		if !slices.ContainsFunc(p.Nodes[t.Node].Outgoing, func(f string) bool { return p.Flows[f].Target == n.ID }) {
			return r.fx, nil
		}
		r.resolveEventGW(t, n.ID)
	case t.Wait == WaitTimer && t.Node == n.ID && n.Type == bpmn.UserTask: // the day of a round has come
		r.ask(t, n)
	case t.Wait == WaitTimer && t.Node == n.ID:
		r.remove(t)
		r.leave(t)
	default:
		return r.fx, nil
	}
	return r.fx, r.drain()
}

func (r *run) resolveEventGW(t *Token, catchNode string) {
	r.remove(t)
	r.fx.CancelTimers = append(r.fx.CancelTimers, t.ID)
	t.Node, t.Wait = catchNode, WaitNone
	r.leave(t)
}

// Message correlates a message to waiting receive tasks, catch events,
// event-gateway branches and boundary message events. Returns matched count.
func (e *Engine) Message(ctx context.Context, p *bpmn.Process, in *Instance, name string, vars map[string]any) (*Effects, int, error) {
	return e.trigger(ctx, p, in, bpmn.EvMessage, name, vars)
}

// Signal is like Message but delivered to every waiting catcher.
func (e *Engine) Signal(ctx context.Context, p *bpmn.Process, in *Instance, name string, vars map[string]any) (*Effects, int, error) {
	return e.trigger(ctx, p, in, bpmn.EvSignal, name, vars)
}

func (e *Engine) trigger(ctx context.Context, p *bpmn.Process, in *Instance, ev bpmn.EventKind, name string, vars map[string]any) (*Effects, int, error) {
	r, err := e.load(ctx, p, in, "system:"+string(ev))
	if err != nil {
		return nil, 0, err
	}
	matched := r.tell(ev, name, vars)
	return r.fx, matched, r.drain()
}

// tell reaches those who wait for a message (one of them) or a signal (all).
// What it brings is on the case before anybody goes on with it.
func (r *run) tell(ev bpmn.EventKind, name string, vars map[string]any) int {
	matched := 0
	is := func(n *bpmn.Node) bool {
		ref := n.MessageRef
		if ev == bpmn.EvSignal {
			ref = n.SignalRef
		}
		return n.Event == ev && firstNonEmpty(ref, n.Name) == name
	}
	for _, t := range slices.Clone(r.in.Tokens) {
		if r.findToken(t.ID) == nil {
			continue
		}
		var on func()
		switch {
		case ev == bpmn.EvMessage && t.Wait == WaitMessage && t.Message == name,
			ev == bpmn.EvSignal && t.Wait == WaitSignal && t.Signal == name:
			on = func() {
				r.remove(t)
				r.disarm(t)
				t.Message, t.Signal = "", ""
				if r.p.Nodes[t.Node].Type == bpmn.ReceiveTask {
					r.complete(t)
				} else {
					r.leave(t)
				}
			}
		case t.Wait == WaitEventGW:
			for _, fid := range r.p.Nodes[t.Node].Outgoing {
				if tg := r.p.Nodes[r.p.Flows[fid].Target]; is(tg) {
					on = func() { r.resolveEventGW(t, tg.ID) }
					break
				}
			}
		}
		if on == nil && !t.MIInner && !t.Done { // a step that is done has no edge any more
			for _, b := range r.p.Boundaries(t.Node) {
				if is(b) {
					on = func() { r.fireBoundary(t, b) }
					break
				}
			}
		}
		if on == nil {
			continue
		}
		if matched == 0 {
			r.merge(others(vars))
		}
		on()
		if matched++; ev == bpmn.EvMessage {
			break // a message is consumed once
		}
	}
	return matched
}

// others is what comes from another case: its number and who asked for it are
// its own.
func others(vars map[string]any) map[string]any {
	vars = maps.Clone(vars)
	for k := range SystemVars {
		delete(vars, k)
	}
	return vars
}

// signal goes to the other cases, and to the parts of this one that wait for
// it now. Who comes to wait for it later has missed it. It says whether the
// sender is still there: the signal may end the part it is in.
func (r *run) signal(t *Token, n *bpmn.Node) bool {
	name := firstNonEmpty(n.SignalRef, n.Name)
	r.fx.Outbound = append(r.fx.Outbound, Outbound{Kind: "signal", Name: name, Vars: r.vars(t)})
	r.q = append(r.q, t) // on its way: nothing is over when only the others stop
	r.tell(bpmn.EvSignal, name, nil)
	at := slices.Index(r.q, t)
	if at >= 0 {
		r.q = slices.Delete(r.q, at, at+1)
	}
	return at >= 0
}

// ChildCompleted resumes a call activity when its child case finishes.
func (e *Engine) ChildCompleted(ctx context.Context, p *bpmn.Process, in *Instance, tokenID string, out map[string]any) (*Effects, error) {
	r, err := e.load(ctx, p, in, "system:child")
	if err != nil {
		return nil, err
	}
	t := r.findToken(tokenID)
	if t == nil || t.Wait != WaitCall {
		return nil, ErrNotWaiting
	}
	r.keep(t, others(out))
	r.complete(t)
	return r.fx, r.drain()
}

// ChildStopped tells a call activity that its child case ended without a
// result. The error that ended it (code) goes the way the model has for it;
// without one, somebody has to look: Retry opens a new child case.
func (e *Engine) ChildStopped(ctx context.Context, p *bpmn.Process, in *Instance, tokenID, code string, why error) (*Effects, error) {
	r, err := e.load(ctx, p, in, "system:child")
	if err != nil {
		return nil, err
	}
	t := r.findToken(tokenID)
	if t == nil || t.Wait != WaitCall {
		return nil, ErrNotWaiting
	}
	if code != "" && r.catches(t, code) {
		r.disarm(t)
		if err := r.throwError(t, code, why.Error()); err != nil {
			return nil, err
		}
		return r.fx, r.drain()
	}
	r.raiseIncident(t, why)
	return r.fx, nil
}

// Clocks are the nodes whose time runs while t waits where it is.
func Clocks(p *bpmn.Process, t *Token) []*bpmn.Node {
	var out []*bpmn.Node
	if !t.MIInner {
		for _, b := range p.Boundaries(t.Node) {
			if b.Event == bpmn.EvTimer {
				out = append(out, b)
			}
		}
	}
	if n := p.Nodes[t.Node]; n != nil && t.Wait == WaitEventGW {
		for _, f := range n.Outgoing {
			if x := p.Nodes[p.Flows[f].Target]; x.Event == bpmn.EvTimer {
				out = append(out, x)
			}
		}
	}
	return out
}

// Clock is the timer of node n that starts to run now for a token of in.
func (e *Engine) Clock(ctx context.Context, p *bpmn.Process, in *Instance, token string, n *bpmn.Node) Timer {
	return e.newRun(ctx, p, in, "").clock(token, n)
}

// Cancel stops an instance and every waiting token.
func (e *Engine) Cancel(ctx context.Context, p *bpmn.Process, in *Instance, by string) *Effects {
	r := e.newRun(ctx, p, in, by)
	r.cancelScope("")
	r.fx.Stopped = in.Status == Running // the case above was told before
	in.Status = Cancelled
	return r.fx
}

// Jump cancels every active token and restarts the case at node (used to
// enter an alternate stage such as "Withdrawn" from a case action).
func (e *Engine) Jump(ctx context.Context, p *bpmn.Process, in *Instance, node, by string) (*Effects, error) {
	r, err := e.load(ctx, p, in, by)
	if err != nil {
		return nil, err
	}
	if p.Nodes[node] == nil {
		return nil, fmt.Errorf("engine: unknown node %s", node)
	}
	r.cancelScope("")
	r.log(node, "migrate", "")
	r.q = append(r.q, &Token{ID: r.tid(), Node: node})
	return r.fx, r.drain()
}

// MoveToken relocates a waiting token (used by version migration and by
// supervisors to send a case back to an earlier step).
func (e *Engine) MoveToken(ctx context.Context, p *bpmn.Process, in *Instance, tokenID, toNode, by string) (*Effects, error) {
	r, err := e.load(ctx, p, in, by)
	if err != nil {
		return nil, err
	}
	if r.findToken(tokenID) == nil {
		return nil, ErrNotWaiting
	}
	if err := r.move(tokenID, toNode); err != nil {
		return nil, err
	}
	return r.fx, r.drain()
}

// MoveTokens relocates several tokens before any of them goes on, so that no
// join lets one through while others are still to be moved. was is the version
// the case comes from: a step that only got another id is not begun anew. Via
// names lines of the new version by now.
func (e *Engine) MoveTokens(ctx context.Context, was, p *bpmn.Process, in *Instance, to map[string]string, by string) (*Effects, error) {
	r, err := e.load(ctx, p, in, by)
	if err != nil {
		return nil, err
	}
	type step struct {
		t, at *Token
		node  string
	}
	var steps []step
	for _, t := range in.Tokens {
		if to[t.ID] == "" {
			continue
		}
		at, err := r.level(t, to[t.ID])
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(steps, func(x step) bool { return at != t && x.at == at && x.node == to[t.ID] }) { // rows of one part
			steps = append(steps, step{t, at, to[t.ID]})
		}
	}
	for _, m := range steps {
		if r.findToken(m.at.ID) != nil {
			r.cancelToken(m.at)
		}
		x := r.begins(m.at, m.node)
		if Renamed(was, p, m.t.Node, m.node) {
			x.Done, x.Key = m.t.Done, m.t.Key
			if b := p.Nodes[m.node]; joins(b) {
				x.Came = m.t.Came
				x.Via = m.t.Via
			}
		}
	}
	return r.fx, r.drain()
}

// Renamed: step a of the version before is step b of this one, drawn again
// under another id. Two steps that were both there are two steps, whatever
// they are called; so may be two that have no name.
func Renamed(was, is *bpmn.Process, a, b string) bool {
	x, y := was.Nodes[a], is.Nodes[b]
	return x != nil && y != nil && is.Nodes[a] == nil && was.Nodes[b] == nil && x.Type == y.Type && x.Name == y.Name && (x.Name != "" || joins(x))
}

func (r *run) move(tokenID, toNode string) error {
	t, err := r.level(r.findToken(tokenID), toNode)
	if err != nil {
		return err
	}
	r.cancelToken(t)
	r.begins(t, toNode)
	return nil
}

func (r *run) begins(from *Token, node string) *Token {
	r.log(node, "migrate", from.ID)
	x := &Token{ID: r.tid(), Node: node, Scope: from.Scope, Locals: from.Locals}
	r.q = append(r.q, x)
	return x
}

// level is the token to take away when t is moved to a node: t itself, or the
// part of the flow it is in when the node stands outside of that. Into a part
// there is no way but its start.
func (r *run) level(t *Token, node string) (*Token, error) {
	n := r.p.Nodes[node]
	if n == nil {
		return nil, fmt.Errorf("engine: unknown node %s", node)
	}
	for {
		c := r.findToken(t.Scope)
		if c == nil && n.Parent != "" {
			return nil, &PartError{firstNonEmpty(n.Name, n.ID)}
		}
		// one of several items: the whole step moves, not one person's part of it
		if c == nil || !t.MIInner && c.Node == n.Parent {
			return t, nil
		}
		t = c
	}
}

// PartError: a step inside a part of the flow cannot be begun from outside.
type PartError struct{ Step string }

func (e *PartError) Error() string {
	return fmt.Sprintf("step %s is inside another part of the flow: move to the part itself", e.Step)
}

func copyVars(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	o := make(map[string]any, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	}
	return 0, false
}

// holds works a condition out. When it asks for an empty field, each half of an
// "or" and an "and" speaks for itself: one half can be enough. Otherwise it is
// not true, and empty says why nobody knows.
func holds(src string, vars map[string]any) (ok bool, empty, err error) {
	if ok, err = evalBool(src, vars); err == nil || !unfilled(src, vars) {
		return ok, nil, err
	}
	empty = err
	tree, err := parser.Parse(unwrap(src))
	if err != nil {
		return false, empty, nil
	}
	if n, is := tree.Node.(*ast.UnaryNode); is && (n.Operator == "not" || n.Operator == "!") {
		x, unknown, err := holds(n.Node.String(), vars)
		return err == nil && unknown == nil && !x, unknown, err
	}
	n, is := tree.Node.(*ast.BinaryNode)
	if !is {
		return false, empty, nil
	}
	or := n.Operator == "or" || n.Operator == "||"
	if !or && n.Operator != "and" && n.Operator != "&&" {
		return false, empty, nil
	}
	l, noL, errL := holds(n.Left.String(), vars)
	r, noR, errR := holds(n.Right.String(), vars)
	switch {
	case errL != nil || errR != nil:
		return false, nil, cmp.Or(errL, errR)
	case noL == nil && l == or || noR == nil && r == or: // this half is enough
		return or, nil, nil
	case noL == nil && noR == nil:
		return !or, nil, nil
	}
	return false, empty, nil
}

// unfilled: the condition cannot be worked out because it asks for a field
// nobody filled in: with something in that field it could be. A field with
// something wrong in it is another matter.
func unfilled(src string, vars map[string]any) bool {
	uses, err := CheckExpr(src)
	if err != nil {
		return false
	}
	vars = copyVars(vars)
	var empty []string
	for _, k := range uses {
		if vars[k] == nil || vars[k] == "" {
			vars[k] = nil
			empty = append(empty, k)
		}
	}
	if len(empty) == 0 {
		return false
	}
	if _, err = evalBool(src, vars); err == nil {
		return true
	}
	if what, _, _ := strings.Cut(err.Error(), "\n"); strings.Contains(what, "<nil>") {
		return true
	}
	return fits(src, vars, empty[:min(len(empty), 4)])
}

// fits: there are values for the empty fields the condition can be worked out with.
func fits(src string, vars map[string]any, empty []string) bool {
	if len(empty) == 0 {
		_, err := evalBool(src, vars)
		return err == nil
	}
	for _, v := range []any{false, 0, "", []any{}, "2000-01-01"} {
		vars[empty[0]] = v
		if fits(src, vars, empty[1:]) {
			return true
		}
	}
	return false
}
