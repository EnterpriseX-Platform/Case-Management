package app

// Tasks somebody adds to a running case beside the steps of its flow: a
// question to the legal unit, a visit, a check. Such a task is a piece of work
// like any other, in the same lists and with the same reminders, only that the
// flow does not know it: it has no node and no token. A step of the flow may be
// told to wait for it. What the case type allows is in store.ExtraRules.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

// extraField + the id of a task is the field a file for its answer is put in
// for: until the answer is sent, and when it was left out, only who sent the
// file opens it.
const extraField = "extra:"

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

// extraForms are the forms added tasks can be answered with. Their questions are
// no case data: they stand in none of the lists of what a case holds.
func extraForms(m *CaseModel) []string {
	if m == nil || m.Extra == nil {
		return nil
	}
	out := slices.Clone(m.Extra.Forms)
	for _, t := range m.Extra.Templates {
		if t.FormKey != "" && !contains(out, t.FormKey) {
			out = append(out, t.FormKey)
		}
	}
	return out
}

// checkExtras says what is wrong with the tasks a case type prepares.
func (s *Service) checkExtras(ctx context.Context, v *store.Version, say func(level, code, node string, args ...string)) error {
	if v.Model == nil || v.Model.Extra == nil {
		return nil
	}
	x := v.Model.Extra
	if len(x.Templates) == 0 && !x.Free {
		say("warning", "extra-nobody", "")
	}
	form := func(task, key string) error {
		f, err := s.FormOf(ctx, v.ID, key)
		if errors.Is(err, store.ErrNotFound) {
			say("error", "extra-form-none", "", "task", task, "form", key)
			return nil
		} else if err != nil {
			return err
		}
		for _, fd := range fields(f) {
			if contains([]string{"consent", "signature", "score"}, strOf(fd["type"])) { // they are kept with a step
				say("error", "extra-form-kind", "", "task", task, "form", key)
			}
		}
		return nil
	}
	for _, k := range x.Forms {
		if err := form(k, k); err != nil {
			return err
		}
	}
	for _, t := range x.Templates {
		if t.FormKey != "" {
			if err := form(t.Title, t.FormKey); err != nil {
				return err
			}
		}
		if t.Who.Kind == "role" {
			s.checkRole(ctx, v, "", t.Who.Value, say)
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
func mayKnow(by Actor, c *store.Case, w *store.Work) bool { return knows(by, c, store.HeadOf(w)) }

// knows is mayKnow for what a list has of work.
func knows(by Actor, c *store.Case, w store.WorkHead) bool {
	return !w.Extra || w.Open || !onlyOpen(by, c) && !by.web || w.By == by.ID || w.Status != store.WorkCancelled && (w.Assignee == by.ID || w.CompletedBy == by.ID)
}

// Unknown are the added tasks of a case somebody may not know of, by id. Every
// list of work, audit entries and events they are shown leaves these out.
func (s *Service) Unknown(ctx context.Context, by Actor, c *store.Case) (map[string]bool, error) {
	if !onlyOpen(by, c) && !by.web {
		return nil, nil
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Extra: true})
	out := map[string]bool{}
	for _, w := range ws {
		if !mayKnow(by, c, w) {
			out[w.ID] = true
		}
	}
	return out, err
}

// aboutKnown leaves out the entries of the trail about tasks somebody may not
// know of, and about the files of their answers. When the tasks cannot be
// read, it leaves out all.
func (s *Service) aboutKnown(ctx context.Context, by Actor, c *store.Case, as []*store.Audit) []*store.Audit {
	no, err := s.Unknown(ctx, by, c)
	if err == nil && len(no) == 0 {
		return as
	}
	hidden := s.hiddenFiles(ctx, by, c)
	return slices.DeleteFunc(as, func(a *store.Audit) bool {
		return err != nil || no[strOf(a.Data["work"])] || a.Actor != by.ID && hidden[strOf(a.Data["file"])]
	})
}

// answerShown puts the answer in an entry of the trail back as the questions of
// its form, as far as somebody may see them. It is kept as one closed text: no
// field of the case says which of them are personal.
func (s *Service) answerShown(ctx context.Context, by Actor, c *store.Case, a *store.Audit) *store.Audit {
	t, ok := a.Data["answers"].(string)
	if !ok || a.Action != "extra.done" {
		return a
	}
	x := *a
	x.Data = maps.Clone(a.Data)
	delete(x.Data, "answers")
	form, version := strOf(a.Data["form"]), strOf(a.Data["version"])
	m := map[string]any{}
	if _, err := s.FormOf(ctx, version, form); err != nil || json.Unmarshal([]byte(t), &m) != nil {
		return &x
	}
	m, _ = s.redactVars(ctx, by, asAsked(c, version), m, form, false)
	if !superuser(by) {
		for k, r := range s.fieldRules(ctx, version, form) {
			if r.logView { // looking at it is written down: on the task
				delete(m, k)
			}
		}
	}
	x.Data["answers"] = m
	return &x
}

// extraFiles names the files of the answers to the added tasks of a case. away:
// the person may not know of the task, or not see the question.
func (s *Service) extraFiles(ctx context.Context, by Actor, c *store.Case, as map[string]*ExtraAnswer, each func(file string, away bool)) error {
	no, err := s.Unknown(ctx, by, c)
	if err != nil {
		return err
	}
	in := s.inApp(ctx, by, c.App)
	for work, a := range as {
		for _, f := range a.Files {
			each(f, no[work])
		}
		if a.Form == "" {
			continue
		}
		rules := s.fieldRules(ctx, a.Version, a.Form)
		for k, v := range a.Data {
			for _, f := range fileRefs(v) {
				each(f, no[work] || rules[k] != nil && rules[k].away(in))
			}
		}
	}
	return nil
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
		return in && u.Works(now) && s.mayGetAs(ctx, u, w, c) && (c == nil || !s.barred(ctx, u.ID, w, c))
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

// openExtra are the added tasks of a case that nobody has finished yet, in the
// order their locks are taken.
func (s *Service) openExtra(ctx context.Context, caseID string) ([]*store.Work, error) {
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: caseID, Extra: true, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	sortByID(ws)
	return ws, err
}

func sortByID(ws []*store.Work) {
	slices.SortFunc(ws, func(a, b *store.Work) int { return strings.Compare(a.ID, b.ID) })
}

// steps leaves out the added tasks: they are no step of the flow.
func steps(ws []*store.Work) []*store.Work {
	return slices.DeleteFunc(slices.Clone(ws), func(w *store.Work) bool { return w.Extra != nil })
}

// workNow reads work that is about to be written, inside the transaction of
// that. A token guards a step; an added task has none: whoever writes it takes
// its lock, reads it again and looks whether it is still open.
func (s *Service) workNow(ctx context.Context, workID string) (*store.Work, error) {
	w, err := s.S.GetWork(ctx, workID)
	if err != nil || w.Extra == nil {
		return w, err
	}
	if err := s.S.Lock(ctx, "work "+workID); err != nil {
		return nil, err
	}
	return s.S.GetWork(ctx, workID)
}

// extraRules are the reminders of an added task: a step has them in its
// settings.
func extraRules(w *store.Work) []store.Escalation {
	if w.Extra.Remind <= 0 {
		return nil
	}
	return []store.Escalation{{At: "deadline", Do: "notify", Target: "assignee", Before: true, Wait: fmt.Sprintf("P%dD", min(w.Extra.Remind, 365))}}
}

func extraEvent(w *store.Work, more map[string]any) map[string]any {
	x := map[string]any{"id": w.ID, "step": "", "name": w.Name}
	maps.Copy(x, more)
	return map[string]any{"work": x, "extra": true}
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
		w, now := out, s.Now()
		if err := s.delegate(ctx, w, c); err != nil {
			return err
		}
		s.standIn(ctx, w, c)
		w.RemindAt = nextReminder(extraRules(w), w, s.calendar(ctx), now)
		if err := s.S.PutWork(ctx, w); err != nil {
			return err
		}
		c.UpdatedAt = now // a step that is finished at the same moment starts again and sees the task
		if err := s.S.PutCase(ctx, c); err != nil {
			return err
		}
		x := map[string]any{"work": w.ID, "name": w.Name, "ask": w.Extra.Ask, "to": w.Assignee, "role": w.Role, "org": strings.ToUpper(in.Who.Org), "open": w.Extra.Open}
		if w.DueAt != nil {
			x["dueAt"] = w.DueAt.Format(time.RFC3339)
		}
		if w.Extra.Before != "" {
			x["before"], x["beforeName"] = w.Extra.Before, w.Extra.BeforeName
		}
		if err := s.auditCase(ctx, by, "extra.add", c, x); err != nil {
			return err
		}
		s.emit(ctx, c, "work.created", extraEvent(w, map[string]any{"role": w.Role, "queue": w.Queue, "assignee": w.Assignee}))
		if w.Assignee != "" && !w.Test {
			s.notify(ctx, w.Assignee, "assigned", w.CaseNumber+" · "+w.Name, workLink(w))
		} else if !w.Test {
			s.notifyQueue(ctx, w, c)
		}
		return nil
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
		w, err := s.workNow(ctx, workID)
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
		if reason = strings.TrimSpace(reason); reason == "" {
			return invalid("say why")
		}
		if err := s.takeBack(ctx, by, w, c, reason); err != nil {
			return err
		}
		out, c.UpdatedAt = w, s.Now()
		return s.S.PutCase(ctx, c)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// takeBack ends an open task without an answer and tells who had it; without a
// reason it ends with its case.
func (s *Service) takeBack(ctx context.Context, by Actor, w *store.Work, c *store.Case, reason string) error {
	now := s.Now()
	w.Status = store.WorkCancelled
	w.Extra.BackBy, w.Extra.BackAt, w.Extra.BackWhy = by.ID, &now, reason
	w.DropDraft()
	if err := s.putWork(ctx, w); err != nil {
		return err
	}
	x := map[string]any{"work": w.ID, "name": w.Name}
	if reason == "" {
		x["ended"] = true
	} else {
		x["reason"] = reason
	}
	if err := s.auditCase(ctx, by, "extra.back", c, x); err != nil {
		return err
	}
	if w.Assignee != "" && w.Assignee != by.ID && !w.Test {
		s.notify(ctx, w.Assignee, "extra.back", w.CaseNumber+" · "+w.Name, workLink(w))
	}
	return nil
}

// endExtras ends the open tasks of a case that is over, before the case is
// written.
func (s *Service) endExtras(ctx context.Context, c *store.Case) error {
	open, err := s.openExtra(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, x := range open {
		w, err := s.workNow(ctx, x.ID)
		if err != nil {
			return err
		}
		if w.Over() {
			continue
		}
		if err := s.takeBack(ctx, SystemActor("close"), w, c, ""); err != nil {
			return err
		}
	}
	return nil
}

// moveExtras names the steps that wait for a task as the new version of the
// flow knows them. A step that is gone or cannot wait there does not.
func (s *Service) moveExtras(ctx context.Context, by Actor, c *store.Case, m *moving, version string, moves map[string]string) error {
	open, err := s.openExtra(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, x := range open {
		if x.Extra.Before == "" {
			continue
		}
		w, err := s.workNow(ctx, x.ID)
		if err != nil {
			return err
		}
		if w.Over() {
			continue
		}
		was := *w.Extra
		to := moves[was.Before]
		if to == "" {
			to, _ = m.target(was.Before)
		}
		if n := m.dst.Nodes[to]; s.checkBefore(ctx, version, n) == nil {
			w.Extra.Before, w.Extra.BeforeName = n.ID, firstNonEmpty(n.Name, n.ID)
		} else {
			w.Extra.Before, w.Extra.BeforeName = "", ""
			if err := s.auditCase(ctx, by, "extra.free", c, map[string]any{"work": w.ID, "name": w.Name, "before": was.Before, "beforeName": was.BeforeName}); err != nil {
				return err
			}
		}
		if err := s.S.PutWork(ctx, w); err != nil {
			return err
		}
	}
	return nil
}

// leftAlone marks the open tasks nobody can do any more - a unit was closed,
// its last member left, somebody lost the app - and tells who added them and
// the supervisors, once. Every pool is asked about once.
func (s *Service) leftAlone(ctx context.Context) error {
	ws, err := s.S.ListWork(ctx, store.WorkFilter{Extra: true, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		return err
	}
	pools := map[string]bool{}
	var failed error
	for _, w := range ws {
		if w.Test {
			continue
		}
		k := w.App + " " + w.Role
		var c *store.Case
		if w.App != "" && !forThem(w) { // the app may show the case to some of its people only
			if c, err = s.S.GetCase(ctx, w.CaseID); err != nil {
				failed = errors.Join(failed, err)
				continue
			}
			k += " " + c.ID
		}
		var can bool
		if w.Assignee != "" {
			u, err := s.S.GetUser(ctx, w.Assignee)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				failed = errors.Join(failed, err)
				continue
			}
			can = err == nil && u.Works(s.Now()) && s.mayGetAs(ctx, u, w, c)
		} else if w.Role != "" {
			var known bool
			if can, known = pools[k]; !known {
				if can, err = s.somebody(ctx, w, c); err != nil {
					failed = errors.Join(failed, err)
					continue
				}
				pools[k] = can
			}
		}
		if can != (w.Extra.Nobody != nil) {
			continue // as it was
		}
		failed = errors.Join(failed, s.tx(ctx, func(ctx context.Context) error { return s.markAlone(ctx, w, can) }))
	}
	return failed
}

func (s *Service) markAlone(ctx context.Context, seen *store.Work, can bool) error {
	w, err := s.workNow(ctx, seen.ID)
	if err != nil || w.Over() || w.Assignee != seen.Assignee || w.Role != seen.Role || can != (w.Extra.Nobody != nil) {
		return err
	}
	if can {
		w.Extra.Nobody = nil
		return s.S.PutWork(ctx, w)
	}
	now := s.Now()
	w.Extra.Nobody = &now
	if err := s.S.PutWork(ctx, w); err != nil {
		return err
	}
	told := map[string]bool{}
	for _, u := range append([]string{w.Extra.By}, s.escalationTargets(ctx, w, "supervisors")...) {
		if !told[u] {
			told[u] = true
			s.notify(ctx, u, "extra.nobody", w.CaseNumber+" · "+w.Name, workLink(w))
		}
	}
	return nil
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
func (s *Service) finishExtra(ctx context.Context, by Actor, w *store.Work, c *store.Case, sent map[string]any) (*store.Case, error) {
	if by.Preview || by.web || !mayKnow(by, c, w) {
		return nil, ErrForbidden
	}
	if !goesOn(c) {
		return nil, conflict("the case is closed: no task can be added or answered")
	}
	data := map[string]any{} // of its own: the whole may start again
	maps.Copy(data, sent)
	reply, _ := data["_reply"].(string)
	files, _ := data["_files"].([]any)
	delete(data, "_reply")
	delete(data, "_files")
	if reply = strings.TrimSpace(reply); len([]rune(reply)) > 4000 {
		return nil, invalid("the text of the task is too long")
	}
	if w.FormKey == "" && reply == "" && len(files) == 0 {
		return nil, invalid("write an answer or add a file")
	}
	now := s.Now()
	a := ExtraAnswer{Work: w.ID, Reply: reply, By: by.ID, At: now}
	for _, x := range files {
		m, _ := x.(map[string]any)
		if id, _ := m["id"].(string); id != "" && !contains(a.Files, id) {
			a.Files = append(a.Files, id)
		}
	}
	if w.FormKey != "" {
		f, err := s.FormOf(ctx, w.Extra.Version, w.FormKey)
		if err != nil {
			return nil, err
		}
		if err := s.taken(ctx, by, asAsked(c, w.Extra.Version), f, data, nil); err != nil {
			return nil, err
		}
		a.Form, a.Version, a.Data = w.FormKey, w.Extra.Version, data
	}
	if err := s.answerFiles(ctx, by, c, append(slices.Clone(a.Files), fileRefs(data)...)); err != nil {
		return nil, err
	}

	w.Status, w.CompletedBy, w.CompletedAt, w.Extra.Nobody = store.WorkDone, by.ID, &now, nil
	w.DropDraft()
	if err := s.putWork(ctx, w); err != nil {
		return nil, err
	}
	if err := s.S.PutDoc(ctx, extraAnswerKind, extraAnswerKey(c.ID, w.ID), a); err != nil {
		return nil, err
	}
	c.UpdatedAt = now
	if err := s.S.PutCase(ctx, c); err != nil {
		return nil, err
	}
	x := map[string]any{"work": w.ID, "name": w.Name, "reply": reply, "files": a.Files}
	if a.Form != "" {
		x["form"], x["version"], x["answers"] = a.Form, a.Version, asJSON(withoutFileNames(data))
	}
	if err := s.auditCase(ctx, by, "extra.done", c, x); err != nil {
		return nil, err
	}
	e := extraEvent(w, nil)
	e["by"] = by.ID
	s.emit(ctx, c, "work.completed", e)
	if w.Test {
		return c, nil
	}
	if w.Extra.By != by.ID {
		s.notify(ctx, w.Extra.By, "extra.done", w.CaseNumber+" · "+w.Name, workLink(w))
	}
	return c, s.freed(ctx, by, w)
}

// answerFiles looks at the files of an answer and brings those just uploaded
// into the case: a file of another case, or one the person may not open, is no
// answer of theirs.
func (s *Service) answerFiles(ctx context.Context, by Actor, c *store.Case, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	fs, err := s.files()
	if err != nil {
		return err
	}
	hidden := s.hiddenFiles(ctx, by, c)
	var fresh []*store.FileMeta
	for _, id := range ids {
		f, err := fs.GetFile(ctx, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err != nil || f.Deleted || f.Owner != "" || f.UploadedBy != by.ID && (f.CaseID == "" || hidden[f.ID]) || f.CaseID != "" && f.CaseID != c.ID {
			return invalid("a file of the answer does not belong to this case")
		}
		if f.CaseID == "" {
			fresh = append(fresh, f)
		}
	}
	for _, f := range fresh {
		f.CaseID = c.ID
		if err := fs.PutFile(ctx, f); err != nil {
			return err
		}
	}
	if len(fresh) > 0 {
		s.markStale(ctx, c.ID)
	}
	return nil
}

// freed tells who holds a step that the last task it waited for is done.
func (s *Service) freed(ctx context.Context, by Actor, w *store.Work) error {
	if w.Extra.Before == "" {
		return nil
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: w.CaseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil || slices.ContainsFunc(ws, func(o *store.Work) bool { return o.Extra != nil && o.Extra.Before == w.Extra.Before }) {
		return err
	}
	for _, o := range ws {
		if o.Node == w.Extra.Before && o.Assignee != "" && o.Assignee != by.ID && o.Assignee != w.Extra.By {
			s.notify(ctx, o.Assignee, "extra.done", o.CaseNumber+" · "+o.Name, workLink(o)) // the step, not the task: they may not know of it
		}
	}
	return nil
}
