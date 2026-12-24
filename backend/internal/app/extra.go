package app

// Tasks somebody adds to a running case beside the steps of its flow: a
// question to the legal unit, a visit, a check. Such a task is a piece of work
// like any other, in the same lists and with the same reminders, only that the
// flow does not know it: it has no node and no token. A step of the flow may be
// told to wait for it. What the case type allows is in store.ExtraRules.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const maxExtra, maxExtraTemplates = 30, 50 // open in one case, prepared in one case type

// errUnbuilt stands where a rule is not written yet.
var errUnbuilt = errors.New("app: this part is not built yet")

// errAdded: what only a step of the flow can do.
var errAdded = invalid("this is an added task, not a step")

const extraAnswerKind = "extraanswer"

// ExtraAnswer is what was answered to an added task, in a document of its own
// (extraAnswerKey): work travels in lists, where nobody hides a field.
type ExtraAnswer struct {
	Work    string         `json:"work"`
	Form    string         `json:"form,omitempty"`
	Version string         `json:"version,omitempty"` // whose form was asked
	Data    map[string]any `json:"data,omitempty"`
	Reply   string         `json:"reply,omitempty"`
	Files   []string       `json:"files,omitempty"`
	By      string         `json:"by"`
	At      time.Time      `json:"at"`
}

func extraAnswerKey(caseID, workID string) string { return caseID + "|" + workID }

// ExtraTo is who a task is for: one person, role, queue or unit; with a unit
// the role may stand beside it.
type ExtraTo struct {
	User  string `json:"user,omitempty"`
	Role  string `json:"role,omitempty"`
	Queue string `json:"queue,omitempty"`
	Org   string `json:"org,omitempty"`
}

// ExtraIn is a task as somebody adds it.
type ExtraIn struct {
	Key     string     `json:"key"` // of the prepared task
	Title   string     `json:"title"`
	Ask     string     `json:"ask"`
	Who     ExtraTo    `json:"who"`
	Due     string     `json:"due"` // a length of working time, or
	DueAt   *time.Time `json:"dueAt"`
	Remind  int        `json:"remind"`
	FormKey string     `json:"formKey"`
	Before  string     `json:"before"`
	Open    bool       `json:"open"`
}

// byHand: a step somebody does.
func byHand(n *bpmn.Node) bool {
	return n != nil && (n.Type == bpmn.UserTask || n.Type == bpmn.ManualTask || n.Type == bpmn.Task)
}

// ofOpener: a step for who opened the case.
func ofOpener(n *bpmn.Node) bool { return strings.Contains(n.Ext["assignee"], "initiator") }

// checkExtra looks at the prepared tasks of a case model.
func checkExtra(m *CaseModel, p *bpmn.Process) error {
	if m.Extra == nil {
		return nil
	}
	if len(m.Extra.Templates) > maxExtraTemplates {
		return invalid("at most %d prepared tasks", maxExtraTemplates)
	}
	seen := map[string]bool{}
	for i, t := range m.Extra.Templates {
		if strings.TrimSpace(t.Title) == "" || !keyPattern.MatchString(t.Key) {
			return invalid("task #%d needs a name and a key in lowercase", i+1)
		}
		if seen[t.Key] {
			return invalid("the task %q is there twice", t.Title)
		}
		seen[t.Key] = true
		if len([]rune(t.Title)) > 200 || len([]rune(t.Ask)) > 4000 {
			return invalid("the text of the task is too long")
		}
		switch t.Who.Kind {
		case "ask", "requester":
		case "role", "queue":
			if t.Who.Value == "" || poolRole(t.Who.Value) {
				return invalid("the task %q: choose who does it", t.Title)
			}
		case "step":
			if !byHand(p.Nodes[t.Who.Value]) {
				return invalid("the task %q: %q is not a step somebody does", t.Title, t.Who.Value)
			}
		default:
			return invalid("the task %q: choose who does it", t.Title)
		}
		if t.Due != "" {
			if _, err := engine.ParseDuration(t.Due); err != nil {
				return invalid("the task %q: %q is no length of time", t.Title, t.Due)
			}
		}
		if t.Before != "" {
			n := p.Nodes[t.Before]
			if !byHand(n) {
				return invalid("the task %q: %q is not a step somebody does", t.Title, t.Before)
			}
			if ofOpener(n) || n.Ext["ui"] == string(engine.UIExternal) {
				return invalid("the task %q: the step %q cannot wait for a task", t.Title, t.Before)
			}
			if t.Due == "" {
				return invalid("the task %q: a step waits for it, so say when it is due", t.Title)
			}
		}
		for _, k := range t.Stages {
			if m.Stage(k) == nil {
				return invalid("the task %q: there is no stage %q", t.Title, k)
			}
		}
	}
	return nil
}

// extraSet is what the version of a case says about added tasks, nil: nothing.
func (s *Service) extraSet(ctx context.Context, c *store.Case) *store.ExtraRules {
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil || v.Model == nil {
		return nil
	}
	return v.Model.Extra
}

// goesOn: the case runs and its data are there.
func goesOn(c *store.Case) bool {
	return c.Erased == nil && c.Instance != nil && c.Instance.Status == engine.Running
}

// mayExtra says whether somebody may add a task to a case, and why not.
func (s *Service) mayExtra(ctx context.Context, by Actor, c *store.Case) error {
	set := s.extraSet(ctx, c)
	switch {
	case by.Preview || by.web:
		return ErrForbidden
	case set == nil:
		return conflict("tasks cannot be added to cases of this type")
	case !goesOn(c):
		return conflict("the case is closed: no task can be added or answered")
	}
	a := s.Access(ctx, by, c)
	if a.Can("manage") || a.Can("view") && (len(set.Roles) > 0 && anyOf(s.inApp(ctx, by, c.App), set.Roles) || len(set.Roles) == 0 && !askedFor(c, by.ID) && s.worksOn(ctx, by, c)) {
		return nil
	}
	return ErrForbidden
}

// worksOn: the person did an ordinary step of the case or can do one now. The
// right to work on a case is not enough: a type without rules gives it to
// everybody. A step of who opened the case does not count, nor an added task.
func (s *Service) worksOn(ctx context.Context, by Actor, c *store.Case) bool {
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return false
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	return err == nil && slices.ContainsFunc(ws, func(w *store.Work) bool {
		if n := p.Nodes[w.Node]; w.Extra != nil || n == nil || ofOpener(n) {
			return false
		}
		return w.CompletedBy == by.ID || !w.Over() && s.canWork(ctx, by, w) && s.poolAllowed(ctx, by, w) && !s.barred(ctx, by.ID, w, c)
	})
}

// mayKnow: who asked for the case knows of an added task only when it is open
// to them, or theirs. What the office asks itself is not for them.
func mayKnow(by Actor, c *store.Case, w *store.Work) bool {
	x := w.Extra
	return x == nil || x.Open || !onlyOpen(by, c) && !by.web || x.By == by.ID || w.Status != store.WorkCancelled && (w.Assignee == by.ID || w.CompletedBy == by.ID)
}

// offered: a prepared task that fits the stage the case is in.
func offered(t *store.ExtraTemplate, c *store.Case) bool {
	return len(t.Stages) == 0 || contains(t.Stages, c.Stage)
}

// checkBefore: the step can wait for a task. Not one of who opened the case,
// and not one another system finishes: it answers once, and that would be lost.
func (s *Service) checkBefore(ctx context.Context, versionID string, n *bpmn.Node) error {
	if !byHand(n) {
		return invalid("choose a step of this case that somebody does")
	}
	if ofOpener(n) {
		return invalid("a step of the applicant cannot wait for a task")
	}
	ui := n.Ext["ui"]
	if b := s.bindingOf(ctx, versionID, n.ID); b != nil {
		ui = firstNonEmpty(string(b.UI), ui)
	}
	if ui == string(engine.UIExternal) {
		return invalid("the step %s is finished by another system and cannot wait for a task", firstNonEmpty(n.Name, n.ID))
	}
	return nil
}

// extraFor puts who a task is for into the work, when they can do it.
func (s *Service) extraFor(ctx context.Context, w *store.Work, c *store.Case, to ExtraTo) error {
	n := 0
	for _, x := range []string{to.User, to.Queue, to.Org} {
		if x != "" {
			n++
		}
	}
	if to.Role != "" && to.Org == "" {
		n++
	}
	if n != 1 || poolRole(to.Role) {
		return invalid("choose one person, role, queue or unit for the task")
	}
	now := s.Now()
	switch {
	case to.User != "":
		u, err := s.S.GetUser(ctx, to.User)
		if errors.Is(err, store.ErrNotFound) || err == nil && !u.Works(now) {
			return invalid("%s is not known or does not work here any more", s.nameOf(ctx, to.User))
		} else if err != nil {
			return err
		}
		if w.Assignee = u.ID; !s.mayGetAs(ctx, u, w, c) {
			return s.outsideApp(ctx, u.ID, w)
		}
		return nil
	case to.Queue != "":
		w.Queue, w.Role = to.Queue, queuePrefix+to.Queue
	case to.Org != "":
		o, err := s.S.GetOrg(ctx, to.Org)
		if errors.Is(err, store.ErrNotFound) || err == nil && !o.InEffect(now) {
			return invalid("the unit %s is not known or not in use any more", to.Org)
		} else if err != nil {
			return err
		}
		w.Role = orgPool(o.Code, s.appRole(ctx, c.App, to.Role))
	default:
		w.Role = s.appRole(ctx, c.App, to.Role)
	}
	ok, err := s.somebody(ctx, w, c)
	if err == nil && !ok {
		return invalid("nobody could do this task")
	}
	return err
}

// somebody: there is a person the work of a pool could go to, away or not.
func (s *Service) somebody(ctx context.Context, w *store.Work, c *store.Case) (bool, error) {
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return false, err
	}
	var q *store.Queue
	if w.Queue != "" {
		if q, err = s.S.GetQueue(ctx, w.Queue); errors.Is(err, store.ErrNotFound) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	now := s.Now()
	return slices.ContainsFunc(us, func(u *store.UserProfile) bool {
		in := q != nil && s.inQueue(q, u.ID, u.Roles) || q == nil && s.holds(ctx, u, w.Role)
		return in && u.Works(now) && s.mayGetAs(ctx, u, w, c)
	}), nil
}

// extraWho is who a prepared task is for in this case; nobody when it is chosen
// while adding or the person is not known yet.
func (s *Service) extraWho(ctx context.Context, c *store.Case, t *store.ExtraTemplate) ExtraTo {
	switch t.Who.Kind {
	case "role":
		return ExtraTo{Role: t.Who.Value}
	case "queue":
		return ExtraTo{Queue: t.Who.Value}
	case "requester":
		return ExtraTo{User: s.relatedPerson(ctx, "requester", c)}
	case "step":
		return ExtraTo{User: s.relatedPerson(ctx, "step:"+t.Who.Value, c)}
	}
	return ExtraTo{}
}

// openExtra are the added tasks of a case that nobody has finished yet.
func (s *Service) openExtra(ctx context.Context, caseID string) ([]*store.Work, error) {
	return s.S.ListWork(ctx, store.WorkFilter{CaseID: caseID, Extra: true, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
}

// newExtra is the work for a task, when it can be added. Nothing is written.
func (s *Service) newExtra(ctx context.Context, by Actor, c *store.Case, in ExtraIn) (*store.Work, error) {
	set := s.extraSet(ctx, c)
	if set == nil {
		return nil, conflict("tasks cannot be added to cases of this type")
	}
	if in.Key != "" {
		i := slices.IndexFunc(set.Templates, func(t store.ExtraTemplate) bool { return t.Key == in.Key })
		if i < 0 || !offered(&set.Templates[i], c) {
			return nil, invalid("this task is not offered for the case now")
		}
		t := &set.Templates[i]
		in.Title, in.FormKey = firstNonEmpty(strings.TrimSpace(in.Title), t.Title), t.FormKey
		if in.Who == (ExtraTo{}) {
			in.Who = s.extraWho(ctx, c, t)
		}
	} else if !set.Free {
		return nil, conflict("only the tasks prepared for this case type can be added")
	} else if in.FormKey != "" && !contains(set.Forms, in.FormKey) {
		return nil, invalid("the form %q is not offered with a task", in.FormKey)
	}
	in.Title, in.Ask = strings.TrimSpace(in.Title), strings.TrimSpace(in.Ask)
	if in.Title == "" {
		return nil, invalid("write what the task is")
	}
	if len([]rune(in.Title)) > 200 || len([]rune(in.Ask)) > 4000 {
		return nil, invalid("the text of the task is too long")
	}
	open, err := s.openExtra(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	if len(open) >= maxExtra {
		return nil, conflict("the case has %d open tasks already: finish or take back some first", len(open))
	}
	now := s.Now()
	w := &store.Work{WorkItem: engine.WorkItem{ID: id.New(), InstanceID: c.Instance.ID, Name: in.Title, UI: engine.UIForm, FormKey: in.FormKey},
		Urgency: defaultUrgency, CaseID: c.ID, CaseNumber: c.Number, CaseTitle: c.Title, App: c.App, Test: c.Test, Status: store.WorkOpen, CreatedAt: now,
		Extra: &store.Extra{Key: in.Key, Ask: in.Ask, By: by.ID, At: now, Before: in.Before, Version: c.VersionID, Remind: max(in.Remind, 0), Open: in.Open}}
	if err := s.extraFor(ctx, w, c, in.Who); err != nil {
		return nil, err
	}
	if w.Assignee != "" {
		w.Status = store.WorkClaimed
	}
	switch {
	case in.DueAt != nil:
		if !in.DueAt.After(now) {
			return nil, invalid("the time the task is due has passed")
		}
		w.DueAt = in.DueAt
	case in.Due != "":
		d, err := engine.ParseDuration(in.Due)
		if err != nil {
			return nil, invalid("the task %q: %q is no length of time", in.Title, in.Due)
		}
		due := s.calendar(ctx).Add(now, d)
		w.DueAt = &due
	}
	if in.Before != "" {
		p, _, err := s.Process(ctx, c.VersionID)
		if err != nil {
			return nil, err
		}
		n := p.Nodes[in.Before]
		if err := s.checkBefore(ctx, c.VersionID, n); err != nil {
			return nil, err
		}
		if w.DueAt == nil {
			return nil, invalid("a task a step waits for needs a time it is due")
		}
		w.Extra.BeforeName = firstNonEmpty(n.Name, n.ID)
	}
	return w, nil
}

// AddExtra adds a task to a running case.
func (s *Service) AddExtra(ctx context.Context, by Actor, caseID string, in ExtraIn) (*store.Work, error) {
	var out *store.Work
	err := s.tx(ctx, func(ctx context.Context) error {
		c, err := s.viewCase(ctx, by, caseID)
		if err != nil {
			return err
		}
		if err := s.mayExtra(ctx, by, c); err != nil {
			return err
		}
		if out, err = s.newExtra(ctx, by, c, in); err != nil {
			return err
		}
		return errUnbuilt // delegate and stand in, remind, write, note and tell
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// mayBack: who added a task takes it back, and who manages the case.
func (s *Service) mayBack(ctx context.Context, by Actor, c *store.Case, w *store.Work) bool {
	return w.Extra != nil && !by.Preview && !by.web && mayKnow(by, c, w) && (w.Extra.By == by.ID || s.Access(ctx, by, c).Can("manage"))
}

// BackExtra takes an added task back that nobody has finished yet.
func (s *Service) BackExtra(ctx context.Context, by Actor, workID, reason string) (*store.Work, error) {
	var out *store.Work
	err := s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "work "+workID); err != nil {
			return err
		}
		w, err := s.S.GetWork(ctx, workID)
		if err != nil {
			return err
		}
		c, err := s.viewCase(ctx, by, w.CaseID)
		if err != nil {
			return err
		}
		if w.Extra == nil {
			return invalid("only an added task can be taken back")
		}
		if !s.mayBack(ctx, by, c, w) {
			return ErrForbidden
		}
		if w.Over() {
			return conflict("work item is %s", w.Status)
		}
		if strings.TrimSpace(reason) == "" {
			return invalid("say why")
		}
		out = w
		return errUnbuilt // cancel it, write the case, note and tell
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// heldUp are the open tasks a step waits for.
func (s *Service) heldUp(ctx context.Context, w *store.Work) ([]*store.Work, error) {
	if w.Extra != nil || w.Node == "" {
		return nil, nil
	}
	open, err := s.openExtra(ctx, w.CaseID)
	return slices.DeleteFunc(open, func(x *store.Work) bool { return x.Extra.Before != w.Node }), err
}

// notHeld refuses a step while a task it waits for is open. Who may not know
// of that task is told no more than that.
func (s *Service) notHeld(ctx context.Context, by Actor, w *store.Work, c *store.Case) error {
	held, err := s.heldUp(ctx, w)
	if err != nil || len(held) == 0 {
		return err
	}
	if !mayKnow(by, c, held[0]) {
		return conflict("the step %s waits for a task of the office: it has to be finished first", w.Name)
	}
	return conflict("the step %s waits for the task %q: it has to be finished or taken back first", w.Name, held[0].Name)
}

// isStep refuses work that is no step of the flow.
func (s *Service) isStep(ctx context.Context, workID string) error {
	if w, err := s.S.GetWork(ctx, workID); err == nil && w.Extra != nil {
		return errAdded
	}
	return nil
}

// finishExtra takes the answer to an added task: _reply and _files beside the
// questions of its form. The data of the case stay as they are.
func (s *Service) finishExtra(ctx context.Context, by Actor, w *store.Work, c *store.Case, data map[string]any) (*store.Case, error) {
	if by.Preview || by.web {
		return nil, ErrForbidden
	}
	if !goesOn(c) {
		return nil, conflict("the case is closed: no task can be added or answered")
	}
	reply, _ := data["_reply"].(string)
	files, _ := data["_files"].([]any)
	if reply = strings.TrimSpace(reply); len([]rune(reply)) > 4000 {
		return nil, invalid("the text of the task is too long")
	}
	if w.FormKey == "" && reply == "" && len(files) == 0 {
		return nil, invalid("write an answer or add a file")
	}
	return nil, errUnbuilt // check the form and the files, keep the answer, write the case, note and tell
}
