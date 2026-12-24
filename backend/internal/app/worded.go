package app

// What changed between two versions of a form or of a case type, said so that
// somebody who builds by choosing understands it: which part, what about it,
// before and after. The words are English texts that the pages translate.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Said is one change.
type Said struct {
	Area string `json:"area"`          // Forms | People | Time limits | Rules | Letters | Messages | Stages | Case data | Steps | Extra tasks | Opening again
	On   string `json:"on,omitempty"`  // what it is about, as it is called now
	What string `json:"what"`          // a text of the pages
	Was  string `json:"was,omitempty"` // empty on both sides: too long or too technical to show
	Now  string `json:"now,omitempty"`
	Kind string `json:"kind,omitempty"` // of was and now: word (translated) | time (ISO) | group (a panel)
}

type sayer struct {
	area string
	out  []Said
}

func (s *sayer) say(on, what, was, now, kind string) {
	was, now = cut(was, 300), cut(now, 300)
	x := Said{s.area, on, what, was, now, kind}
	if !slices.Contains(s.out, x) { // two settings can mean the same thing
		s.out = append(s.out, x)
	}
}

// differ says a value changed, if it did.
func (s *sayer) differ(on, what, was, now, kind string) {
	if was != now {
		s.say(on, what, was, now, kind)
	}
}

func (s *sayer) other(on, what string, was, now any) {
	if a, b := asJSON(was), asJSON(now); a != b && !(nothing(a) && nothing(b)) {
		s.say(on, what, "", "", "")
	}
}

func nothing(j string) bool {
	return j == "null" || j == "[]" || j == "{}" || j == `""` || j == "false"
}

func yesNoWord(v any) string {
	if b, _ := v.(bool); b {
		return "Yes"
	}
	return "No"
}

func asWord(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func choices(v any) string {
	var out []string
	xs, _ := v.([]any)
	for _, x := range xs {
		if m, ok := x.(map[string]any); ok {
			out = append(out, firstNonEmpty(strOf(m["label"]), strOf(m["value"])))
		} else {
			out = append(out, asWord(x))
		}
	}
	return strings.Join(out, ", ")
}

// the settings of a question: how each is called and how its value is told
var changeWords = map[string]struct{ what, how string }{
	"label": {"Words used", "text"}, "labelEn": {"Name in English", "text"}, "type": {"Kind of answer", "kind"}, "required": {"Must be answered", "yes"}, "help": {"Help text", "text"},
	"min": {"Smallest value", "text"}, "max": {"Largest value", "text"}, "options": {"Choices", "choices"}, "readOnly": {"Only shown, not filled in", "yes"},
	"calc": {"How it is worked out", ""}, "visibleIf": {"When it is shown", ""}, "show": {"When it is shown", ""}, "lock": {"When it cannot be changed", ""}, "lockIf": {"When it cannot be changed", ""},
	"width": {"Size on the page", ""}, "page": {"Page it is on", ""}, "total": {"Sum under the table", "yes"}, "default": {"Value filled in from the start", ""},
	"mask": {"Partly hidden", "yes"}, "hiddenFor": {"Who does not see it", "list"}, "readOnlyFor": {"Who cannot change it", "list"}, "unmaskFor": {"Who sees it in full", "list"},
	"personal": {"Personal data", ""}, "purpose": {"Personal data", ""}, "summary": {"Shown at the top of the case", "yes"}, "searchable": {"Can be searched", "yes"},
}

// fields compares two lists of questions, table columns included.
func (s *sayer) fields(under string, was, now []map[string]any) {
	at := func(f map[string]any) string { return under + firstNonEmpty(strOf(f["label"]), strOf(f["key"])) }
	old, isNow, order := map[string]map[string]any{}, map[string]bool{}, [2][]string{}
	for _, f := range was {
		old[strOf(f["key"])] = f
	}
	for _, f := range now {
		k := strOf(f["key"])
		isNow[k] = true
		o := old[k]
		if o == nil {
			s.say(at(f), "Question added", "", "", "")
			continue
		}
		order[1] = append(order[1], k)
		keys := map[string]bool{}
		for a := range o {
			keys[a] = true
		}
		for a := range f {
			keys[a] = true
		}
		for _, a := range slices.Sorted(maps.Keys(keys)) {
			if x, y := asJSON(o[a]), asJSON(f[a]); a == "key" || a == "columns" || x == y || nothing(x) && nothing(y) {
				continue
			}
			w, known := changeWords[a]
			switch {
			case !known:
				s.say(at(f), "Other settings", "", "", "")
			case w.how == "yes":
				s.differ(at(f), w.what, yesNoWord(o[a]), yesNoWord(f[a]), "word")
			case w.how == "kind":
				s.say(at(f), w.what, asWord(o[a]), asWord(f[a]), "kind")
			case w.how == "text":
				s.say(at(f), w.what, asWord(o[a]), asWord(f[a]), "")
			case w.how == "choices" || w.how == "list":
				if x, y := choices(o[a]), choices(f[a]); x != y {
					s.say(at(f), w.what, x, y, "")
				} else {
					s.say(at(f), "Colours or stored values of the choices", "", "", "")
				}
			default:
				s.say(at(f), w.what, "", "", "")
			}
		}
		if a, b := subFields(o, "columns"), subFields(f, "columns"); len(a)+len(b) > 0 {
			s.fields(at(f)+" › ", a, b)
		}
	}
	for _, f := range was {
		if k := strOf(f["key"]); isNow[k] {
			order[0] = append(order[0], k)
		} else {
			s.say(at(f), "Question removed", "", "", "")
		}
	}
	if !slices.Equal(order[0], order[1]) {
		s.say(strings.TrimSuffix(under, " › "), "Order of the questions", "", "", "")
	}
}

func (s *sayer) form(under string, a, b *store.Form) {
	s.differ(strings.TrimSuffix(under, " › "), "Name", a.Name, b.Name, "")
	s.fields(under, fields(a), fields(b))
	x, y := map[string]any{}, map[string]any{}
	for k, v := range a.Schema {
		x[k] = v
	}
	for k, v := range b.Schema {
		y[k] = v
	}
	s.other(strings.TrimSuffix(under, " › "), "Pages of the form", x["pages"], y["pages"])
	for _, k := range []string{"fields", "pages"} {
		delete(x, k)
		delete(y, k)
	}
	s.other(strings.TrimSuffix(under, " › "), "Other settings", x, y)
}

// each pairs two lists by key; gone and new ones are said here.
func each[T any](s *sayer, was, now []T, key, name func(T) string, thing string, both func(on string, a, b T)) {
	old := map[string]T{}
	for _, x := range was {
		old[key(x)] = x
	}
	for _, x := range now {
		if o, ok := old[key(x)]; ok {
			both(name(x), o, x)
			delete(old, key(x))
		} else {
			s.say(name(x), thing+" added", "", "", "")
		}
	}
	for _, x := range was {
		if _, gone := old[key(x)]; gone {
			s.say(name(x), thing+" removed", "", "", "")
		}
	}
}

func asMaps(v any) []map[string]any {
	var out []map[string]any
	_ = json.Unmarshal([]byte(asJSON(v)), &out)
	return out
}

// sayVersions compares two versions of a case type.
func (s *Service) sayVersions(ctx context.Context, from, to *store.Version, a, b *bpmn.Process) ([]Said, error) {
	x := &sayer{area: "Steps", out: []Said{}}
	bind := func(v *store.Version) (map[string]store.Binding, error) {
		bs, err := s.S.GetBindings(ctx, v.ID)
		out := map[string]store.Binding{}
		for _, b := range bs {
			out[b.NodeID] = b
		}
		return out, err
	}
	was, err := bind(from)
	if err != nil {
		return nil, err
	}
	now, err := bind(to)
	if err != nil {
		return nil, err
	}
	name := func(p *bpmn.Process, id string) string {
		if n := p.Nodes[id]; n != nil {
			return firstNonEmpty(n.Name, id)
		}
		return id
	}
	role := func(p *bpmn.Process, id string, b store.Binding) string {
		r := firstNonEmpty(b.Role, p.Nodes[id].Ext["role"])
		if l := p.LaneOf(id); r == "" && l != nil {
			r = firstNonEmpty(l.Role, l.Name)
		}
		return r
	}
	next := func(p *bpmn.Process, id string) string {
		var out []string
		for _, f := range p.Nodes[id].Outgoing {
			out = append(out, name(p, p.Flows[f].Target))
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	forms := [2]map[string]bool{{}, {}}
	for i, v := range []struct {
		p  *bpmn.Process
		bs map[string]store.Binding
	}{{a, was}, {b, now}} {
		for _, b := range v.bs {
			forms[i][b.FormKey] = true
		}
		for _, n := range v.p.Nodes {
			for _, k := range stepForms(n) {
				forms[i][k] = true
			}
		}
		delete(forms[i], "")
	}
	for _, id := range nodeOrder(b) {
		if a.Nodes[id] == nil && b.Nodes[id].Name != "" {
			x.say(name(b, id), "Step added", "", "", "")
		}
	}
	for _, id := range nodeOrder(a) {
		if b.Nodes[id] == nil && a.Nodes[id].Name != "" {
			x.say(name(a, id), "Step removed", "", "", "")
		}
	}
	for _, id := range nodeOrder(b) {
		m, n := a.Nodes[id], b.Nodes[id]
		if m == nil {
			continue
		}
		on, o, w := name(b, id), was[id], now[id]
		x.area = "Steps"
		x.differ(on, "Name", m.Name, n.Name, "")
		x.differ(on, "What comes next", next(a, id), next(b, id), "")
		x.differ(on, "Runs at all", yesNoWord(o.Enabled == nil || *o.Enabled), yesNoWord(w.Enabled == nil || *w.Enabled), "word")
		x.differ(on, "A numbered copy is kept", yesNoWord(o.KeepCopy), yesNoWord(w.KeepCopy), "word")
		x.differ(on, "Several can be decided at once", yesNoWord(o.Bulk), yesNoWord(w.Bulk), "word")
		x.differ(on, "Done in rounds", repeatText(m), repeatText(n), "")
		x.differ(on, "Can be sent back to", sentBack(a, m), sentBack(b, n), "")
		x.differ(on, "Form", s.formName(ctx, firstNonEmpty(o.FormKey, m.Ext["form"])), s.formName(ctx, firstNonEmpty(w.FormKey, n.Ext["form"])), "")
		x.other(on, "Page around the form", []any{o.ScreenKey, o.URL, o.UI, o.Embed}, []any{w.ScreenKey, w.URL, w.UI, w.Embed})

		x.area = "People"
		p, _ := engine.PanelOf(m)
		q, _ := engine.PanelOf(n)
		if asJSON(p) != asJSON(q) {
			x.say(on, "The group that decides", panelText(m), panelText(n), "group")
		}
		if p == nil && q == nil {
			x.differ(on, "Role", s.roleName(ctx, role(a, id, o)), s.roleName(ctx, role(b, id, w)), "")
			x.differ(on, "For who opened the case", yesNoWord(forOpener(m)), yesNoWord(forOpener(n)), "word")
			x.other(on, "How the person is chosen", o.Route, w.Route)
		}
		x.differ(on, "Confirms again who they are", yesNoWord(o.Confirm), yesNoWord(w.Confirm), "word")

		x.area = "Time limits"
		x.differ(on, "To be done within", firstNonEmpty(o.SLA, m.Ext["sla"]), firstNonEmpty(w.SLA, n.Ext["sla"]), "time")
		x.differ(on, "Goal", firstNonEmpty(o.Goal, m.Ext["goal"]), firstNonEmpty(w.Goal, n.Ext["goal"]), "time")
		x.differ(on, "Waits for", m.TimerExpr, n.TimerExpr, "time")
		x.other(on, "Reminders and what happens when it is late", o.Escalate, w.Escalate)

		x.area = "Rules"
		x.other(on, "When the step is needed", []any{o.Condition, m.ConditionExp}, []any{w.Condition, n.ConditionExp})
		ways := func(p *bpmn.Process, n *bpmn.Node) map[string]string {
			out := map[string]string{}
			for _, f := range n.Outgoing {
				out[p.Flows[f].Target] += "|" + p.Flows[f].Condition
			}
			return out
		}
		x.other(on, "Conditions of the ways from here", ways(a, m), ways(b, n))
		rest := func(n *bpmn.Node) map[string]string {
			out := map[string]string{}
			for k, v := range n.Ext {
				if !slices.Contains([]string{"form", "role", "sla", "goal", "panel", "sendBack", "assignee", "repeat"}, k) && v != "" {
					out[k] = v
				}
			}
			return out
		}
		x.area = "Steps"
		x.other(on, "Other settings", []any{rest(m), m.Script, m.MessageRef, m.SignalRef, m.CalledElem, loopOf(m)}, []any{rest(n), n.Script, n.MessageRef, n.SignalRef, n.CalledElem, loopOf(n)})
	}

	x.area = "Forms"
	for _, k := range slices.Sorted(maps.Keys(forms[1])) {
		g, err := s.FormOf(ctx, to.ID, k)
		if err != nil {
			continue
		}
		if !forms[0][k] {
			x.say(g.Name, "Form added", "", "", "")
		} else if f, err := s.FormOf(ctx, from.ID, k); err == nil {
			x.form(g.Name+" › ", f, g)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(forms[0])) {
		if !forms[1][k] {
			x.say(s.formName(ctx, k), "Form removed", "", "", "")
		}
	}
	x.model(from.Model, to.Model)
	return x.out, nil
}

func (s *Service) formName(ctx context.Context, key string) string {
	if key == "" {
		return ""
	}
	if f, err := s.S.GetForm(ctx, key); err == nil {
		return f.Name
	}
	return key
}

func forOpener(n *bpmn.Node) bool { return strings.Contains(n.Ext["assignee"], "initiator") }

// loopOf leaves out the table a step done in rounds needs: the rounds tell it.
func loopOf(n *bpmn.Node) any {
	if n.Ext["repeat"] != "" {
		return nil
	}
	return n.MultiInstance
}

var repeatUnits = map[string]string{"day": "วัน", "week": "สัปดาห์", "month": "เดือน"}

func repeatText(n *bpmn.Node) string {
	x, err := engine.RepeatOf(n)
	if err != nil || x == nil {
		return ""
	}
	out := fmt.Sprintf("ทุก %d %s %d ครั้ง", x.Every, repeatUnits[x.Unit], x.Times)
	if x.First == "later" {
		out += " เริ่มครั้งแรกเมื่อครบรอบ"
	}
	if x.From != "" {
		out += " นับจาก " + x.From
	}
	if x.Within > 0 {
		out += fmt.Sprintf(" ส่งภายใน %d วัน", x.Within)
	}
	return out
}

func panelText(n *bpmn.Node) string { return n.Ext["panel"] }

func sentBack(p *bpmn.Process, n *bpmn.Node) string {
	var out []string
	for _, k := range sendBackSteps(n) {
		if m := p.Nodes[k]; m != nil {
			out = append(out, firstNonEmpty(m.Name, k))
		} else {
			out = append(out, k)
		}
	}
	return strings.Join(out, ", ")
}

func (x *sayer) model(a, b *store.CaseModel) {
	if a == nil {
		a = &store.CaseModel{}
	}
	if b == nil {
		b = &store.CaseModel{}
	}
	x.area = "Stages"
	each(x, a.Stages, b.Stages, func(s store.Stage) string { return s.Key }, func(s store.Stage) string { return s.Name }, "Stage", func(on string, o, n store.Stage) {
		x.differ(on, "Name", o.Name, n.Name, "")
		x.differ(on, "Name in English", o.NameEn, n.NameEn, "")
		x.differ(on, "Name shown to the applicant", firstNonEmpty(o.PublicName.Th, o.PublicName.En), firstNonEmpty(n.PublicName.Th, n.PublicName.En), "")
		x.other(on, "Colour", o.Color, n.Color)
		x.other(on, "Steps of the stage", o.Steps, n.Steps)
		x.area = "Time limits"
		x.differ(on, "To be done within", o.SLA, n.SLA, "time")
		x.area = "Stages"
	})
	keys := func(m *store.CaseModel, other *store.CaseModel) (out []string) {
		for _, s := range m.Stages {
			if other.Stage(s.Key) != nil {
				out = append(out, s.Key)
			}
		}
		return
	}
	x.other("", "Order of the stages", keys(a, b), keys(b, a))
	x.area = "Case data"
	x.fields("", asMaps(a.Data), asMaps(b.Data))
	called := func(m *store.CaseModel) string {
		if i := slices.IndexFunc(m.Data, func(d store.DataField) bool { return d.Key == m.TitleFrom }); i >= 0 {
			return firstNonEmpty(m.Data[i].Label, m.TitleFrom)
		}
		return m.TitleFrom
	}
	x.differ("", "Name of a case is taken from", called(a), called(b), "")
	each(x, a.Offers, b.Offers, func(d store.Offer) string { return d.Key }, func(d store.Offer) string { return d.Label.String() }, "Kind of request", func(on string, o, n store.Offer) { x.other(on, "Settings of the kind of request", o, n) })
	x.area = "Page of a case"
	x.other("", "What stands at the top", a.Head, b.Head)
	x.other("", "Tabs and who has them", a.Tabs, b.Tabs)
	x.area = "Rules"
	x.other("", "Checks across the case data", a.Rules, b.Rules)
	each(x, a.Decisions, b.Decisions, func(d store.DecisionTable) string { return d.Key }, func(d store.DecisionTable) string { return d.Name }, "Decision table", func(on string, o, n store.DecisionTable) { x.other(on, "Lines of the decision table", o, n) })
	each(x, a.Actions, b.Actions, func(d store.CaseAction) string { return d.Key }, func(d store.CaseAction) string { return d.Label }, "Action", func(on string, o, n store.CaseAction) { x.other(on, "Settings of the action", o, n) })
	each(x, a.Connectors, b.Connectors, func(d store.Connector) string { return d.Key }, func(d store.Connector) string { return d.Name }, "Connection", func(on string, o, n store.Connector) { x.other(on, "Settings of the connection", o, n) })
	x.area = "Extra tasks"
	extra := func(m *store.CaseModel) (ts []store.ExtraTemplate, rest any) {
		if m.Extra == nil {
			return nil, nil
		}
		e := *m.Extra
		ts, e.Templates = e.Templates, nil
		return ts, e
	}
	was, may := extra(a)
	now, mayNow := extra(b)
	each(x, was, now, func(t store.ExtraTemplate) string { return t.Key }, func(t store.ExtraTemplate) string { return t.Title }, "Task", func(on string, o, n store.ExtraTemplate) { x.other(on, "Settings of the task", o, n) })
	x.other("", "Who may add tasks, and which", may, mayNow)
	x.area = "Opening again"
	set := func(m *store.CaseModel) store.ReopenRules {
		if m.Reopen == nil {
			return store.ReopenRules{}
		}
		return *m.Reopen
	}
	o, n := set(a), set(b)
	x.differ("", "Closed cases can be opened again", yesNoWord(a.Reopen != nil), yesNoWord(b.Reopen != nil), "word")
	if a.Reopen != nil && b.Reopen != nil {
		x.other("", "Who may open them again", o.Roles, n.Roles)
		x.differ("", "Days in which a case can be opened again", fmt.Sprint(o.Days), fmt.Sprint(n.Days), "")
		x.other("", "Steps they can go on from", o.Steps, n.Steps)
		x.differ("", "Also cancelled cases", yesNoWord(o.Cancelled), yesNoWord(n.Cancelled), "word")
	}
	x.area = "Letters"
	each(x, a.Letters, b.Letters, func(l store.Letter) string { return l.Key }, func(l store.Letter) string { return l.Name }, "Letter", func(on string, o, n store.Letter) {
		x.differ(on, "Name", o.Name, n.Name, "")
		x.other(on, "Text of the letter", o.Body, n.Body)
		o.Name, n.Name, o.Body, n.Body = "", "", "", ""
		x.other(on, "Who issues it and when", o, n)
	})
	x.area = "Messages"
	each(x, a.Notices, b.Notices, func(n store.Notice) string { return n.Key }, func(n store.Notice) string { return firstNonEmpty(n.Subject.Th, n.Subject.En, n.Key) }, "Message", func(on string, o, n store.Notice) {
		x.other(on, "Who is told", o.To, n.To)
		x.other(on, "Words used", []any{o.Subject, o.Body}, []any{n.Subject, n.Body})
		x.other(on, "When it is sent", []any{o.When, o.Step, o.Stage, o.Mail}, []any{n.When, n.Step, n.Stage, n.Mail})
	})
	x.other("", "Reasons for sending back", a.Reasons, b.Reasons)
	x.differ("", "The requester is told of the result", yesNoWord(!a.QuietResult), yesNoWord(!b.QuietResult), "word")
	x.differ("", "Applicants from the web take part in the discussion", yesNoWord(a.PublicTalk), yesNoWord(b.PublicTalk), "word")
}

// ---------------------------------------------------------------- history of a form

func keptForm(f *store.Form, by, note string) *store.Kept {
	raw, _ := json.Marshal(f)
	return &store.Kept{Kind: "form", Key: f.Key, Rev: f.Version, Name: f.Name, By: by, At: f.UpdatedAt, Note: note, Data: raw}
}

// FormChanges says what differs between two kept versions of a form; to 0 is
// the one there now.
func (s *Service) FormChanges(ctx context.Context, by Actor, key string, from, to int) ([]Said, error) {
	a := &store.Form{}
	if _, err := s.keptVersion(ctx, by, "form", key, from, a); err != nil {
		return nil, err
	}
	b, err := s.S.GetForm(ctx, key)
	if err != nil {
		return nil, err
	}
	if to != 0 {
		b = &store.Form{}
		if _, err := s.keptVersion(ctx, by, "form", key, to, b); err != nil {
			return nil, err
		}
	}
	x := &sayer{area: "Forms", out: []Said{}}
	x.form("", a, b)
	return x.out, nil
}

// BackForm brings an earlier version of a form back as a new one. rev is the
// version the person looks at: what somebody else saved since is not lost.
func (s *Service) BackForm(ctx context.Context, by Actor, key string, rev, to int) (*store.Form, error) {
	f := &store.Form{}
	k, err := s.keptVersion(ctx, by, "form", key, to, f)
	if err != nil {
		return nil, err
	}
	var out *store.Form
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.LockDoc(ctx, "form", key); err != nil {
			return err
		}
		if now, err := s.S.GetForm(ctx, key); err != nil {
			return err
		} else if now.Version != rev {
			return conflict("somebody else saved this form in the meantime")
		}
		f.Key = key
		out, err = s.putForm(ctx, by, *f, backNote(k))
		return err
	})
	return out, err
}

// DiffFor is the comparison for a person: who does not build or approve case
// types sees the steps that differ, not the rules and who does what.
func (s *Service) DiffFor(ctx context.Context, by Actor, from, to string) (*Diff, error) {
	d, err := s.Diff(ctx, from, to)
	if err == nil && !by.Has(RoleDesigner) && !by.Has(RoleApprover) {
		d.Said = []Said{}
	}
	return d, err
}
