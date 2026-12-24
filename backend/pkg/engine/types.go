// Package engine executes BPMN processes with token semantics.
//
// The engine is deterministic and storage-agnostic: every call takes an
// Instance, mutates it, and returns Effects (work items to create, timers to
// schedule, child cases to start ...). The caller persists the instance and
// applies the effects inside one transaction.
package engine

import (
	"slices"
	"strings"
	"time"
)

type InstanceStatus string

const (
	Running   InstanceStatus = "running"
	Completed InstanceStatus = "completed"
	Failed    InstanceStatus = "failed"
	Cancelled InstanceStatus = "cancelled"
)

type WaitKind string

const (
	WaitNone      WaitKind = ""
	WaitUser      WaitKind = "user"      // userTask / manualTask -> work item
	WaitTimer     WaitKind = "timer"     // intermediate timer catch
	WaitMessage   WaitKind = "message"   // receiveTask / message catch
	WaitSignal    WaitKind = "signal"    // signal catch
	WaitCondition WaitKind = "condition" // conditional catch
	WaitJoin      WaitKind = "join"      // parallel / inclusive join
	WaitScope     WaitKind = "scope"     // embedded sub-process container
	WaitMulti     WaitKind = "multi"     // multi-instance container
	WaitCall      WaitKind = "call"      // call activity -> child case
	WaitEventGW   WaitKind = "eventgw"   // event-based gateway
	WaitJob       WaitKind = "job"       // service / rule task executed by a worker
	WaitIncident  WaitKind = "incident"  // technical failure, needs an operator
)

type Token struct {
	ID     string         `json:"id"`
	Node   string         `json:"node"`
	Scope  string         `json:"scope,omitempty"` // container token id ("" = root)
	Wait   WaitKind       `json:"wait,omitempty"`
	Locals map[string]any `json:"locals,omitempty"` // multi-instance element vars
	// multi-instance bookkeeping (container tokens only)
	MIItems []any `json:"miItems,omitempty"`
	MINext  int   `json:"miNext,omitempty"`
	MIOpen  int   `json:"miOpen,omitempty"`
	MIInner bool  `json:"miInner,omitempty"`
	// a step opened again on request (see SendBack)
	Back   []Back `json:"back,omitempty"`   // where to return, the last first
	Person string `json:"person,omitempty"` // who gets the work
	Note   string `json:"note,omitempty"`   // what is asked
	Given  bool   `json:"given,omitempty"`  // Person was named for this very step; cases from before may keep one without it (see Leftover)
	// wait details
	Message string `json:"message,omitempty"`
	Signal  string `json:"signal,omitempty"`
	Cond    string `json:"cond,omitempty"`
	Error   string `json:"error,omitempty"` // incident message
	Came    int    `json:"came,omitempty"`  // how many ways this token stands for at a join that somebody must help
	Via     string `json:"via,omitempty"`   // the flow this token came to a join by; several, with a comma between, for one that stands for others
	Done    bool   `json:"done,omitempty"`  // the step is done, only the way on was not found
	Key     string `json:"key,omitempty"`   // the call was made before: the next one is made under the same key
}

// HistoryEntry records the path a case actually walked (for audit & replay).
type HistoryEntry struct {
	At    time.Time `json:"at"`
	Node  string    `json:"node"`
	Event string    `json:"event"` // enter | leave | cancel | error | migrate | reopen
	Token string    `json:"token"`
	By    string    `json:"by,omitempty"`
}

type Instance struct {
	ID          string         `json:"id"`
	ProcessID   string         `json:"processId"`
	VersionID   string         `json:"versionId"`
	Status      InstanceStatus `json:"status"`
	Vars        map[string]any `json:"vars"`
	Tokens      []*Token       `json:"tokens"`
	History     []HistoryEntry `json:"history"`
	ParentID    string         `json:"parentId,omitempty"`
	ParentToken string         `json:"parentToken,omitempty"`
	Error       string         `json:"error,omitempty"`
	ErrorCode   string         `json:"errorCode,omitempty"` // of the error nobody caught
	Seq         int            `json:"seq"`
	App         string         `json:"app,omitempty"` // the app the case belongs to: its roles have their own members
}

// UIMode tells the front-end how a step is presented.
//
//	form     -> low-code form rendered by the platform (cm:form = form key)
//	external -> external screen (cm:url), embedded or redirected, completes via callback API
//	none     -> headless; completed through the API only
type UIMode string

const (
	UIForm     UIMode = "form"
	UIExternal UIMode = "external"
	UINone     UIMode = "none"
)

type WorkItem struct {
	ID         string         `json:"id"`
	InstanceID string         `json:"instanceId"`
	TokenID    string         `json:"tokenId"`
	Node       string         `json:"node"`
	Name       string         `json:"name"`
	Role       string         `json:"role,omitempty"`
	Assignee   string         `json:"assignee,omitempty"`
	UI         UIMode         `json:"ui"`
	FormKey    string         `json:"formKey,omitempty"`
	URL        string         `json:"url,omitempty"`
	Input      map[string]any `json:"input,omitempty"`
	SLA        string         `json:"sla,omitempty"` // ISO-8601 duration
	DueAt      *time.Time     `json:"dueAt,omitempty"`
	Fixed      bool           `json:"fixed,omitempty"` // for this person only: not shared out again
	Note       string         `json:"note,omitempty"`  // why the step was opened again
	NoteBy     string         `json:"noteBy,omitempty"`
}

type Timer struct {
	ID         string    `json:"id"`
	InstanceID string    `json:"instanceId"`
	TokenID    string    `json:"tokenId"`
	Node       string    `json:"node"` // catch event / boundary / gateway target node
	DueAt      time.Time `json:"dueAt"`
	// Tries counts how often what it leads to could not be done.
	Tries int `json:"tries,omitempty"`
	// Busy counts how often somebody else was changing the case at that moment.
	Busy int `json:"busy,omitempty"`
	// Again: it comes several times.
	Again *Again `json:"again,omitempty"`
	// Unset says why nobody knows when it comes: the day it is taken from is
	// not filled in, or cannot be read. The step can be worked on all the same.
	Unset string `json:"unset,omitempty"`
}

// unsetMark stands before the node of a timer that has no time yet. A server
// of before this knows no such node, and does nothing if it is asked to.
const unsetMark = "unset:"

// At is the node the timer belongs to.
func (t *Timer) At() string { return strings.TrimPrefix(t.Node, unsetMark) }

// Move takes the timer to another node.
func (t *Timer) Move(node string) {
	if t.Unset != "" {
		node = unsetMark + node
	}
	t.Node = node
}

type StartChild struct {
	ParentID    string         `json:"parentId"`
	ParentToken string         `json:"parentToken"`
	ProcessKey  string         `json:"processKey"`
	Vars        map[string]any `json:"vars"`
	// Row is the table the sub-case is opened for one row of.
	Row string `json:"row,omitempty"`
}

type Outbound struct {
	Kind string         `json:"kind"` // message | signal
	Name string         `json:"name"`
	Vars map[string]any `json:"vars"`
}

type JobKind string

const (
	JobService JobKind = "service"
	JobRule    JobKind = "rule"
)

// Job is external work requested by the engine (connector call, rule).
type Job struct {
	InstanceID string         `json:"instanceId"`
	TokenID    string         `json:"tokenId"`
	Node       string         `json:"node"`
	Kind       JobKind        `json:"kind"`
	Vars       map[string]any `json:"vars,omitempty"`
	Key        string         `json:"key,omitempty"` // of an earlier call for this step: the other side sees it is the same
}

// Incident is a token parked by a technical failure.
type Incident struct {
	InstanceID string `json:"instanceId"`
	TokenID    string `json:"tokenId"`
	Node       string `json:"node"`
	Message    string `json:"message"`
}

// Effects are side effects the caller must apply after a step.
type Effects struct {
	NewWork       []WorkItem   `json:"newWork,omitempty"`
	CancelWork    []string     `json:"cancelWork,omitempty"` // token ids
	NewTimers     []Timer      `json:"newTimers,omitempty"`
	CancelTimers  []string     `json:"cancelTimers,omitempty"` // token ids
	StartChildren []StartChild `json:"startChildren,omitempty"`
	CancelChild   []string     `json:"cancelChild,omitempty"` // parent token ids
	Outbound      []Outbound   `json:"outbound,omitempty"`
	NewJobs       []Job        `json:"newJobs,omitempty"`
	Incidents     []Incident   `json:"incidents,omitempty"`
	Completed     bool         `json:"completed,omitempty"`
	Stopped       bool         `json:"stopped,omitempty"` // cancelled, or ended by an error nobody caught
}

// forget drops work, timers and calls asked for by tokens that are done with
// them, and sub-cases of calls that were taken back.
func (fx *Effects) forget(work, timers, children []string) {
	in := func(ids []string, id string) bool { return slices.Contains(ids, id) }
	fx.NewWork = slices.DeleteFunc(fx.NewWork, func(x WorkItem) bool { return in(work, x.TokenID) })
	fx.NewTimers = slices.DeleteFunc(fx.NewTimers, func(x Timer) bool { return in(timers, x.TokenID) })
	fx.NewJobs = slices.DeleteFunc(fx.NewJobs, func(x Job) bool { return in(timers, x.TokenID) })
	fx.StartChildren = slices.DeleteFunc(fx.StartChildren, func(x StartChild) bool { return in(children, x.ParentToken) })
}

// Then adds the effects of a later step to those of earlier ones that were
// not applied yet: what the later step takes back is never asked for.
func (fx *Effects) Then(b *Effects) *Effects {
	if fx == nil {
		return b
	}
	if b == nil {
		return fx
	}
	fx.forget(b.CancelWork, b.CancelTimers, b.CancelChild)
	fx.NewWork = append(fx.NewWork, b.NewWork...)
	fx.CancelWork = append(fx.CancelWork, b.CancelWork...)
	fx.NewTimers = append(fx.NewTimers, b.NewTimers...)
	fx.CancelTimers = append(fx.CancelTimers, b.CancelTimers...)
	fx.StartChildren = append(fx.StartChildren, b.StartChildren...)
	fx.CancelChild = append(fx.CancelChild, b.CancelChild...)
	fx.Outbound = append(fx.Outbound, b.Outbound...)
	fx.NewJobs = append(fx.NewJobs, b.NewJobs...)
	fx.Incidents = append(fx.Incidents, b.Incidents...)
	fx.Completed = fx.Completed || b.Completed
	fx.Stopped = fx.Stopped || b.Stopped
	return fx
}
