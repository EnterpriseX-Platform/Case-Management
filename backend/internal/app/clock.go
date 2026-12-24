package app

// Cases opened by the clock: a plan for each case type with rules that say
// when, for whom and with which first answers. Like the rounds it belongs to
// the running of the office: an administrator changes it at once, without a
// new version. A rule opens nothing until somebody switches it on, and never
// for a moment before that.

import (
	"context"
	"encoding/base64"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const maxClockRules, maxClockCases = 40, 2000 // of one case type, opened at once

// Kinds of documents. A moment has the key <process>/<rule>/<day>, a run that
// and /<target>; a run that failed stands in clockFail too, so that nobody has
// to go through all of them to find those.
const (
	clockKind       = "clock"
	clockStateKind  = "clockstate" // <process>/<rule>
	clockMomentKind = "clockmoment"
	clockRunKind    = "clockrun"
	clockFailKind   = "clockfail"
)

// ClockPlan are the rules of one case type.
type ClockPlan struct {
	Process   string      `json:"process"`
	ProcessID string      `json:"processId,omitempty"` // told, not kept
	Rev       int         `json:"rev"`
	Rules     []ClockRule `json:"rules"`
	UpdatedBy string      `json:"updatedBy,omitempty"`
	UpdatedAt time.Time   `json:"updatedAt,omitzero"`
}

type ClockRule struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	On     bool           `json:"on"`
	From   time.Time      `json:"from,omitzero"` // set here: nothing before it is ever opened
	Start  string         `json:"start"`         // the start event; "" = the plain one
	When   ClockWhen      `json:"when"`
	Until  string         `json:"until,omitempty"` // the last day, before it is shifted
	Late   string         `json:"late"`            // what was missed: last | all | none
	App    string         `json:"app,omitempty"`
	Title  string         `json:"title,omitempty"`
	Vars   map[string]any `json:"vars,omitempty"`
	For    ClockFor       `json:"for"`
	Opener string         `json:"opener,omitempty"` // whose cases they are; "" = the system's
}

// ClockWhen is a day and a time on the clock of the organisation.
type ClockWhen struct {
	Every   string `json:"every"` // once | week | month | year
	Month   int    `json:"month,omitempty"`
	Day     int    `json:"day,omitempty"`  // 31: the last one of a shorter month
	Weekday int    `json:"weekday"`        // 0 = Sunday
	Date    string `json:"date,omitempty"` // yyyy-mm-dd
	At      string `json:"at"`             // hh:mm
	Shift   string `json:"shift"`          // on a day off: none | after | before
}

// ClockFor says for whom: one case, one for each unit, or for each row of a list.
type ClockFor struct {
	Kind      string   `json:"kind"` // one | units | list
	Units     []string `json:"units,omitempty"`
	List      string   `json:"list,omitempty"`
	Field     string   `json:"field,omitempty"`     // the answer the code of the row goes into
	UnitField string   `json:"unitField,omitempty"` // the column with the unit of the row
}

// ClockState is the last day of a rule that was dealt with, and those whose
// cases are still being opened.
type ClockState struct {
	Last    string   `json:"last"`
	Running []string `json:"running,omitempty"`
}

// ClockMoment is one day of a rule, while and after its cases are opened. Whom
// they are for is settled when it begins.
type ClockMoment struct {
	Process string        `json:"process"`
	Rule    string        `json:"rule"`
	Day     string        `json:"day"` // before it is shifted
	At      time.Time     `json:"at"`
	From    time.Time     `json:"from,omitzero"` // that of the rule then: with another one the moment ends
	For     ClockFor      `json:"for,omitzero"`  // and whom it was for
	State   string        `json:"state"`         // running | done | missed | stopped | failed
	Targets []ClockTarget `json:"targets,omitempty"`
	Total   int           `json:"total"`
	Opened  int           `json:"opened"`
	Left    int           `json:"left"`
	Failed  int           `json:"failed"`
	Tries   int           `json:"tries,omitempty"`
	Next    *time.Time    `json:"next,omitempty"`
	Error   string        `json:"error,omitempty"`
	Told    bool          `json:"told,omitempty"`
}

type ClockTarget struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

const (
	clockOne = "-" // the target of a rule for one case
	clockAll = "*" // of a moment that failed as a whole
)

// ClockRun is what became of one target. The first four are its key.
type ClockRun struct {
	Process string     `json:"process"`
	Rule    string     `json:"rule"`
	Day     string     `json:"day"` // before it is shifted
	Target  string     `json:"target"`
	State   string     `json:"state"` // done | failed | waiting | left
	CaseID  string     `json:"caseId,omitempty"`
	Number  string     `json:"number,omitempty"`
	Tries   int        `json:"tries,omitempty"`
	Next    *time.Time `json:"next,omitempty"`
	Error   string     `json:"error,omitempty"`
	Why     string     `json:"why,omitempty"` // it was left out
	At      time.Time  `json:"at"`
	By      string     `json:"by,omitempty"`
}

func (m *ClockMoment) key() string { return m.Process + "/" + m.Rule + "/" + m.Day }

func (r *ClockRun) moment() string { return r.Process + "/" + r.Rule + "/" + r.Day }
func (r *ClockRun) key() string    { return r.moment() + "/" + r.Target }

// clockID is a run in an address, clockKey the way back.
func clockID(key string) string { return base64.RawURLEncoding.EncodeToString([]byte(key)) }

func clockKey(id string) (string, error) {
	b, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil || strings.Count(string(b), "/") < 3 || !utf8.Valid(b) || slices.Contains(b, 0) {
		return "", store.ErrNotFound
	}
	return string(b), nil
}

func (s *Service) clockPlan(ctx context.Context, key string) (*ClockPlan, error) {
	p := &ClockPlan{}
	err := s.S.GetDoc(ctx, clockKind, key, p)
	if errors.Is(err, store.ErrNotFound) {
		return &ClockPlan{Process: key, Rules: []ClockRule{}}, nil
	}
	return p, err
}

func (p *ClockPlan) rule(id string) *ClockRule {
	for i := range p.Rules {
		if p.Rules[i].ID == id {
			return &p.Rules[i]
		}
	}
	return nil
}

// ---- looking after them

// ClockRow is a case type in the list of those who look after the rules.
type ClockRow struct {
	ClockPlan
	Name       string                `json:"name"`
	MayEdit    bool                  `json:"mayEdit,omitempty"`
	By         string                `json:"by,omitempty"`      // name of who changed them last
	Version    *ClockVersion         `json:"version,omitempty"` // that of today: what follows is of it
	TitleField string                `json:"titleField,omitempty"`
	Starts     []ClockStart          `json:"starts"`
	Apps       []ClockApp            `json:"apps"`
	State      map[string]ClockSight `json:"state"` // by rule
}

type ClockVersion struct {
	No   int    `json:"no"`
	Name string `json:"name,omitempty"`
}

type ClockApp struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ClockStart is a start event of the drawing; When is the time of a timer when
// it can be read as one of a rule.
type ClockStart struct {
	Node  string     `json:"node"`
	Name  string     `json:"name,omitempty"`
	Timer bool       `json:"timer,omitempty"`
	Text  string     `json:"text,omitempty"` // as it is drawn
	When  *ClockWhen `json:"when"`
}

// ClockSight is how a rule stands now.
type ClockSight struct {
	Next    *time.Time `json:"next,omitempty"`
	Last    string     `json:"last,omitempty"`
	Opened  int        `json:"opened"`
	Total   int        `json:"total"`
	Failed  int        `json:"failed"`
	Running bool       `json:"running,omitempty"`
	Wrong   string     `json:"wrong,omitempty"` // why the next moment would fail
}

// ClockPlans are the rules of every case type somebody may look after or read.
func (s *Service) ClockPlans(ctx context.Context, by Actor) ([]ClockRow, error) {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	plans, err := docs[ClockPlan](ctx, s, clockKind, "")
	if err != nil {
		return nil, err
	}
	fails, err := docs[ClockRun](ctx, s, clockFailKind, "")
	if err != nil {
		return nil, err
	}
	reads := by.Has(RoleAdmin) || by.Has(RoleDesigner) || by.Has(RoleApprover)
	out := []ClockRow{}
	for _, p := range ps {
		may := s.mayRounds(ctx, by, p.Key)
		if !may && !reads {
			continue
		}
		x := ClockRow{ClockPlan: ClockPlan{Process: p.Key, Rules: []ClockRule{}}, Name: p.Name, MayEdit: may, Starts: []ClockStart{}, Apps: s.clockApps(ctx, by, p.Key, reads), State: map[string]ClockSight{}}
		if i := slices.IndexFunc(plans, func(q *ClockPlan) bool { return q.Process == p.Key }); i >= 0 {
			x.ClockPlan, x.By = *plans[i], s.nameOf(ctx, plans[i].UpdatedBy)
		}
		x.ProcessID = p.ID
		app := "" // the owner of an app works with the version it uses
		if may && !by.Has(RoleAdmin) && len(x.Apps) > 0 {
			app = x.Apps[0].Key
		}
		if err := s.clockDrawing(ctx, &x, app); err != nil {
			return nil, err
		}
		for i := range x.Rules {
			if x.State[x.Rules[i].ID], err = s.clockSight(ctx, p.Key, &x.Rules[i], fails); err != nil {
				return nil, err
			}
		}
		out = append(out, x)
	}
	if len(out) == 0 && !reads {
		return nil, ErrForbidden
	}
	slices.SortFunc(out, func(a, b ClockRow) int { return strings.Compare(a.Name+a.Process, b.Name+b.Process) })
	return out, nil
}

// clockApps are the apps a rule can open cases in: those the case type is part
// of, and for the owner of an app only their own.
func (s *Service) clockApps(ctx context.Context, by Actor, key string, all bool) []ClockApp {
	out := []ClockApp{}
	for k, la := range s.liveApps(ctx) {
		if la.parts[key] != nil && (all || by.duty(la.app, "owner")) {
			out = append(out, ClockApp{k, firstNonEmpty(la.content.Name.String(), k)})
		}
	}
	slices.SortFunc(out, func(a, b ClockApp) int { return strings.Compare(a.Name+a.Key, b.Name+b.Key) })
	return out
}

// clockVersion is the version a case of a rule would run on, by the budget year
// of its day. One that is not there is a refusal, not a fault.
func (s *Service) clockVersion(ctx context.Context, key, app string, vars map[string]any, day time.Time) (*bpmn.Process, *store.Version, error) {
	v, err := s.versionFor(engine.WithApp(ctx, app), key, budgetYear(day), vars)
	if err != nil {
		return nil, nil, err
	}
	return s.Process(ctx, v.ID)
}

// clockDrawing tells the starts and the title of the version of today.
func (s *Service) clockDrawing(ctx context.Context, x *ClockRow, app string) error {
	p, v, err := s.clockVersion(ctx, x.Process, app, nil, s.today(ctx))
	if errors.Is(err, ErrInvalid) || errors.Is(err, store.ErrNotFound) {
		return nil // nothing published yet
	} else if err != nil {
		return err
	}
	x.Version = &ClockVersion{No: v.No, Name: v.Note}
	if v.Model != nil {
		x.TitleField = v.Model.TitleFrom
	}
	for _, n := range p.StartNodes("") {
		at := ClockStart{Node: n.ID, Name: n.Name, Timer: n.Event == bpmn.EvTimer}
		_, at.Text, _ = strings.Cut(n.TimerExpr, ":") // without the kind of time in front
		if when, ok := readStart(n.TimerExpr, s.localZone(ctx)); at.Timer && ok {
			at.When = when
		}
		x.Starts = append(x.Starts, at)
	}
	slices.SortFunc(x.Starts, func(a, b ClockStart) int { return strings.Compare(a.Node, b.Node) })
	return nil
}

// clockSight is how a rule stands.
func (s *Service) clockSight(ctx context.Context, process string, r *ClockRule, fails []*ClockRun) (ClockSight, error) {
	out := ClockSight{}
	for _, f := range fails {
		if f.Process == process && f.Rule == r.ID {
			out.Failed++
		}
	}
	var st ClockState
	if err := s.S.GetDoc(ctx, clockStateKind, process+"/"+r.ID, &st); err != nil && !isNotFound(err) {
		return out, err
	}
	out.Last = st.Last
	seen := st.Last
	if len(st.Running) > 0 {
		seen = st.Running[0]
	}
	if seen != "" {
		m := ClockMoment{Process: process, Rule: r.ID, Day: seen}
		if err := s.S.GetDoc(ctx, clockMomentKind, m.key(), &m); err != nil && !isNotFound(err) {
			return out, err
		}
		out.Opened, out.Total, out.Running = m.Opened, m.Total, m.State == "running" && m.Total > 0
	}
	if !r.On {
		return out, nil
	}
	for _, m := range r.next(s.clockCal(ctx), st.Last, s.Now(), 1) {
		at := m.at.UTC()
		out.Next = &at
		_, err := s.clockFits(ctx, process, r, r.Vars, m.day)
		if err == nil {
			err = s.clockOpener(ctx, r)
		}
		if err != nil && !refused(err) {
			return out, err
		} else if err != nil {
			out.Wrong = clockWhy(err)
		}
	}
	return out, nil
}

var clockTime = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// ok: it says when.
func (w *ClockWhen) ok() bool {
	if !clockTime.MatchString(w.At) || !contains([]string{"none", "after", "before"}, w.Shift) {
		return false
	}
	switch w.Every {
	case "once":
		_, err := time.Parse(time.DateOnly, w.Date)
		return err == nil
	case "week":
		return w.Weekday >= 0 && w.Weekday <= 6
	case "month":
		return w.Day >= 1 && w.Day <= 31
	case "year":
		return w.Month >= 1 && w.Month <= 12 && w.Day >= 1 && w.Day <= 31
	}
	return false
}

// shape puts a rule in order, whether or not it could be switched on.
func (r *ClockRule) shape() error {
	if r.Name = strings.TrimSpace(r.Name); r.Name == "" {
		return invalid("a rule needs a name")
	}
	r.When.Shift, r.Late, r.For.Kind = firstNonEmpty(r.When.Shift, "none"), firstNonEmpty(r.Late, "last"), firstNonEmpty(r.For.Kind, "one")
	if !r.When.ok() {
		return invalid("%s: say when the cases are opened", r.Name)
	}
	if _, err := time.Parse(time.DateOnly, r.Until); r.Until != "" && err != nil {
		return invalid("%s: say when the cases are opened", r.Name)
	}
	if !contains([]string{"last", "all", "none"}, r.Late) {
		r.Late = "last"
	}
	if !contains([]string{"one", "units", "list"}, r.For.Kind) {
		r.For.Kind = "one"
	}
	switch r.For.Kind {
	case "one":
		r.For = ClockFor{Kind: "one", Units: r.For.Units[:min(len(r.For.Units), 1)]}
	case "units":
		r.For = ClockFor{Kind: "units", Units: slices.Compact(slices.Sorted(slices.Values(r.For.Units)))}
	case "list":
		r.For.Units = nil
	}
	r.Title = strings.TrimSpace(r.Title)
	r.Vars = maps.Clone(r.Vars)
	maps.DeleteFunc(r.Vars, func(k string, _ any) bool { return systemVars[k] })
	return nil
}

// over: its last day has passed, or its only moment.
func (r *ClockRule) over(now time.Time) bool {
	if r.Until != "" && r.Until < now.Format(time.DateOnly) {
		return true
	}
	if r.When.Every != "once" {
		return false
	}
	t, err := time.ParseInLocation(time.DateOnly+" 15:04", r.When.Date+" "+r.When.At, now.Location())
	return err == nil && !t.After(now)
}

// checkClock looks whether a rule can open cases: on the day it comes next,
// or as things are now.
func (s *Service) checkClock(ctx context.Context, key string, r *ClockRule) error {
	day := dateOn(s.today(ctx))
	for _, m := range r.next(s.clockCal(ctx), "", s.Now(), 1) {
		day = m.day
	}
	if r.For.Kind == "list" && (r.For.List == "" || r.For.Field == "") {
		return invalid("%s: choose the list and the answer its rows go into", r.Name)
	}
	_, gone, err := s.clockTargets(ctx, key, r, day)
	if err != nil {
		return err
	}
	if r.For.Kind == "units" && len(r.For.Units) == 0 {
		return invalid("%s: choose at least one unit", r.Name)
	}
	if len(gone) > 0 {
		return invalid("%s", gone[0].Left)
	}
	if r.Opener == "" {
		return nil
	}
	u, err := s.S.GetUser(ctx, r.Opener)
	if errors.Is(err, store.ErrNotFound) || err == nil && !u.Works(s.Now()) {
		return invalid("%s is not known or does not work here any more", s.nameOf(ctx, r.Opener))
	} else if err != nil {
		return err
	}
	if a := s.TypeAccess(engine.WithApp(ctx, r.App), s.asActor(ctx, u), key); !a.Can("work") || !a.Allows("create") {
		return invalid("%s: %s may not open such cases", r.Name, s.nameOf(ctx, r.Opener))
	}
	return nil
}

// theirClock: somebody may set a rule for an app: administrators any, the
// owner of an app only for that one.
func (s *Service) theirClock(ctx context.Context, by Actor, key, app string) bool {
	if by.Has(RoleAdmin) {
		return true
	}
	la := s.liveApps(ctx)[app]
	return la != nil && la.parts[key] != nil && by.duty(la.app, "owner")
}

// settle puts the rules that were sent in order; old are those that are there.
// A rule nobody touched is not looked at again: that something of it ended in
// the meantime is told where it runs, and holds up no change of another one.
func (s *Service) settle(ctx context.Context, by Actor, in, old *ClockPlan) error {
	if len(in.Rules) > maxClockRules {
		return invalid("at most %d rules", maxClockRules)
	}
	if in.Rules == nil {
		in.Rules = []ClockRule{}
	}
	now, seen := s.today(ctx), map[string]bool{}
	for i := range in.Rules {
		r := &in.Rules[i]
		if err := r.shape(); err != nil {
			return err
		}
		was := old.rule(r.ID)
		if was != nil && seen[r.ID] {
			was = nil
		}
		r.ID = partID(r.ID, was != nil)
		seen[r.ID] = true
		r.From = time.Time{}
		if was != nil {
			r.From = was.From
		}
		fresh := r.On && (was == nil || !was.On || was.When != r.When)
		if fresh {
			r.From = now.UTC()
		}
		if was != nil && asJSON(was) == asJSON(r) {
			continue
		}
		if !s.theirClock(ctx, by, in.Process, r.App) || was != nil && !s.theirClock(ctx, by, in.Process, was.App) {
			return invalid("%s: choose the app the cases belong to", r.Name)
		}
		if fresh && r.over(now) {
			return invalid("%s: the day has passed", r.Name)
		}
		if r.On {
			if err := s.checkClock(ctx, in.Process, r); err != nil {
				return err
			}
		}
	}
	for i := range old.Rules {
		if r := &old.Rules[i]; !seen[r.ID] && !s.theirClock(ctx, by, in.Process, r.App) {
			return ErrForbidden
		}
	}
	return nil
}

// SaveClock replaces the rules of a case type; they count from now on.
func (s *Service) SaveClock(ctx context.Context, by Actor, key string, in ClockPlan) (*ClockPlan, error) {
	if _, err := s.S.GetProcess(ctx, key); err != nil {
		return nil, err
	}
	if !s.mayRounds(ctx, by, key) {
		return nil, ErrForbidden
	}
	data := map[string]any{}
	err := s.record(ctx, by, "clock.save", "process", key, data, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "clock "+key); err != nil {
			return err
		}
		old, err := s.clockPlan(ctx, key)
		if err != nil {
			return err
		}
		if old.Rev != in.Rev {
			return conflict("somebody changed the plan in the meantime: load the page again")
		}
		in.Process, in.ProcessID = key, ""
		if err := s.settle(ctx, by, &in, old); err != nil {
			return err
		}
		in.Rev, in.UpdatedBy, in.UpdatedAt = old.Rev+1, by.ID, s.Now()
		data["rules"], data["before"] = in.Rules, old.Rules
		for i := range old.Rules {
			if in.rule(old.Rules[i].ID) == nil {
				if err := s.dropClock(ctx, by, key, old.Rules[i].ID); err != nil {
					return err
				}
			}
		}
		return s.S.PutDoc(ctx, clockKind, key, in)
	})
	if err != nil {
		return nil, err
	}
	in.ProcessID = s.ID(ctx, store.KindProcess, key)
	return &in, nil
}

// dropClock ends what a rule that is deleted has not opened yet.
func (s *Service) dropClock(ctx context.Context, by Actor, process, rule string) error {
	runs, err := docs[ClockRun](ctx, s, clockFailKind, process+"/"+rule+"/")
	if err != nil {
		return err
	}
	ms, err := docs[ClockMoment](ctx, s, clockMomentKind, process+"/"+rule+"/")
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.State != "running" {
			continue
		}
		if err := s.S.Lock(ctx, "clock "+m.key()); err != nil { // the loop may be at it
			return err
		}
		if err := s.S.GetDoc(ctx, clockMomentKind, m.key(), m); err != nil {
			return err
		}
		if m.State != "running" {
			continue
		}
		all, err := docs[ClockRun](ctx, s, clockRunKind, m.key()+"/")
		if err != nil {
			return err
		}
		runs = append(runs, slices.DeleteFunc(all, func(r *ClockRun) bool { return r.State != "waiting" })...)
		m.State = "stopped"
		if err := s.S.PutDoc(ctx, clockMomentKind, m.key(), m); err != nil {
			return err
		}
	}
	for _, r := range runs {
		if err := s.S.Lock(ctx, "clock "+r.key()); err != nil {
			return err
		}
		if err := s.S.GetDoc(ctx, clockRunKind, r.key(), r); err != nil {
			return err
		}
		if r.State == "done" {
			continue
		}
		if err := s.leaveRun(ctx, by, r, ""); err != nil {
			return err
		}
	}
	return s.S.DeleteDoc(ctx, clockStateKind, process+"/"+rule)
}

// leaveRun notes that a target is not opened any more.
func (s *Service) leaveRun(ctx context.Context, by Actor, r *ClockRun, why string) error {
	r.State, r.Next, r.Why, r.By, r.At = "left", nil, why, by.ID, s.Now()
	if err := s.S.PutDoc(ctx, clockRunKind, r.key(), r); err != nil {
		return err
	}
	return s.S.DeleteDoc(ctx, clockFailKind, r.key())
}

// ClockTry is a rule to try out before it is saved; Open: with one test case.
type ClockTry struct {
	Rule ClockRule `json:"rule"`
	Open bool      `json:"open"`
}

// ClockTried is what a rule would do.
type ClockTried struct {
	Moments []time.Time   `json:"moments"`
	Total   int           `json:"total"`
	Version *ClockVersion `json:"version,omitempty"`
	Targets []ClockCase   `json:"targets"` // the first twenty
	Error   string        `json:"error,omitempty"`
	Case    *CaseRef      `json:"case,omitempty"`
}

type ClockCase struct {
	ClockTarget
	Title  string `json:"title"`
	Left   string `json:"left,omitempty"`   // why it is left out
	Nobody bool   `json:"nobody,omitempty"` // nobody works in the unit
}

// TryClock says what a rule would open and when. It writes nothing but the
// test case that was asked for.
func (s *Service) TryClock(ctx context.Context, by Actor, key string, in ClockTry) (*ClockTried, error) {
	if _, err := s.S.GetProcess(ctx, key); err != nil {
		return nil, err
	}
	if !s.mayRounds(ctx, by, key) || in.Open && !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	if err := in.Rule.shape(); err != nil {
		return nil, err
	}
	if !s.theirClock(ctx, by, key, in.Rule.App) {
		return nil, invalid("%s: choose the app the cases belong to", in.Rule.Name)
	}
	out, err := s.tryRule(ctx, by, key, &in)
	if err != nil && !refused(err) || in.Open {
		return out, err
	} else if err != nil {
		out.Error = clockWhy(err)
	}
	return out, nil
}

const clockShown = 20 // targets of a rule that is tried out

func (s *Service) tryRule(ctx context.Context, by Actor, key string, in *ClockTry) (*ClockTried, error) {
	out, r := &ClockTried{Moments: []time.Time{}, Targets: []ClockCase{}}, &in.Rule
	day, at := dateOn(s.today(ctx)), s.Now()
	for i, m := range r.next(s.clockCal(ctx), "", s.Now(), 5) {
		if out.Moments = append(out.Moments, m.at.UTC()); i == 0 {
			day, at = m.day, m.at
		}
	}
	v, err := s.clockFits(ctx, key, r, r.Vars, day)
	if err != nil {
		return out, err
	}
	out.Version = &ClockVersion{No: v.No, Name: v.Note}
	wrong := s.checkClock(ctx, key, r) // said beside what can be told all the same
	if wrong != nil && (in.Open || !refused(wrong)) {
		return out, wrong
	}
	ts, gone, err := s.clockTargets(ctx, key, r, day)
	if err != nil {
		return out, err
	}
	out.Total = len(ts)
	if in.Open {
		if len(ts) == 0 {
			return out, invalid("%s: no row of the list is in use", r.Name)
		}
		return out, s.openTry(ctx, by, key, r, day, ts[0].Code, out)
	}
	out.Targets = append(out.Targets, gone[:min(len(gone), clockShown)]...)
	for _, t := range ts[:min(len(ts), clockShown-len(out.Targets))] {
		x := ClockCase{ClockTarget: t}
		c, left, err := s.clockInput(ctx, key, r, r.For, day, t.Code)
		if err != nil {
			return out, err
		}
		if x.Left = left; left == "" {
			like := &store.Case{ProcessKey: key, VersionID: v.ID, App: r.App, Organization: c.org}
			x.Title = firstNonEmpty(s.titleOf(ctx, like, v, c.Vars), c.Title, defaultTitle(ctx, s, key, at))
		}
		if c.org != "" {
			can, err := s.somebody(ctx, &store.Work{WorkItem: engine.WorkItem{Role: orgPool(c.org, "")}, App: r.App}, nil)
			if err != nil {
				return out, err
			}
			x.Nobody = !can
		}
		out.Targets = append(out.Targets, x)
	}
	return out, wrong
}

// openTry opens one test case as the rule would. Nothing else is kept of it.
func (s *Service) openTry(ctx context.Context, by Actor, key string, r *ClockRule, day time.Time, code string, out *ClockTried) error {
	own := *r // the case is that of who tries it
	own.Opener = ""
	in, left, err := s.clockInput(ctx, key, &own, own.For, day, code)
	if err == nil && left != "" {
		err = invalid("%s", left)
	}
	if err != nil {
		return err
	}
	in.Test, in.opener, in.Vars["initiator"] = true, by.ID, by.ID
	return s.tx(ctx, func(ctx context.Context) error {
		c, err := s.StartCase(engine.WithApp(ctx, r.App), SystemActor("clock", RoleDesigner), in)
		if err != nil {
			return err
		}
		out.Case = &CaseRef{ID: c.ID, Number: c.Number}
		return s.audit(ctx, by, "clock.try", "process", key, map[string]any{"rule": r.ID, "name": r.Name, "case": c.ID, "number": c.Number})
	})
}

// packedClock are the rules as they travel in a file: switched off, and
// without the people, units and apps of this place.
func (s *Service) packedClock(ctx context.Context, key string) *ClockPlan {
	p, err := s.clockPlan(ctx, key)
	if err != nil || len(p.Rules) == 0 {
		return nil
	}
	out := &ClockPlan{Process: key, Rules: slices.Clone(p.Rules)}
	for i := range out.Rules {
		r := &out.Rules[i]
		r.On, r.From, r.App, r.Opener, r.For.Units = false, time.Time{}, "", "", nil
	}
	return out
}

// ImportClock takes over the rules of a file, unless this place has its own.
// They open nothing until somebody here switches them on.
func (s *Service) ImportClock(ctx context.Context, by Actor, key string, in ClockPlan) error {
	old, err := s.clockPlan(ctx, key)
	if err != nil || old.Rev > 0 {
		return err
	}
	if len(in.Rules) > maxClockRules {
		return invalid("at most %d rules", maxClockRules)
	}
	for i := range in.Rules {
		r := &in.Rules[i]
		if err := r.shape(); err != nil {
			return err
		}
		r.ID, r.On, r.From, r.App, r.Opener, r.For.Units = id.New(), false, time.Time{}, "", "", nil
	}
	in.Process, in.ProcessID, in.Rev, in.UpdatedBy, in.UpdatedAt = key, "", 1, by.ID, s.Now()
	return s.record(ctx, by, "clock.save", "process", key, map[string]any{"rules": in.Rules, "import": true}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, clockKind, key, in)
	})
}
