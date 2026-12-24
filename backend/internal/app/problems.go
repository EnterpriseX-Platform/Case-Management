package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Problem is something in a case type that would stop a running case
// (error), or that its author should know about (warning). The studio writes
// it in the reader's language and opens the step it is about.
type Problem struct {
	Level string            `json:"level"` // error | warning
	Code  string            `json:"code"`
	Node  string            `json:"node,omitempty"`
	Step  string            `json:"step,omitempty"` // the name of the node
	Args  map[string]string `json:"args,omitempty"`
}

// ProblemsError refuses a version and says everything that is wrong at once.
type ProblemsError struct{ List []Problem }

func (e *ProblemsError) Error() string {
	var out []string
	for _, p := range e.List {
		if p.Level != "error" {
			continue
		}
		x := problemText(p)
		if p.Step != "" {
			x = "step " + p.Step + ": " + x
		}
		out = append(out, x)
	}
	return ErrInvalid.Error() + ": " + strings.Join(out, "; ")
}

func (e *ProblemsError) Unwrap() error { return ErrInvalid }

func problemText(p Problem) string {
	switch p.Code {
	case "child-none":
		return "choose the case type of the sub-case"
	case "child-missing":
		return fmt.Sprintf("the case type %q of the sub-case does not exist or is not published", p.Args["process"])
	case "time-none":
		return "say how long to wait"
	case "time-bad":
		return fmt.Sprintf("the time %q cannot be read", p.Args["value"])
	case "cond-bad":
		return "a condition cannot be read: " + p.Args["why"]
	case "cond-unknown":
		return fmt.Sprintf("a condition asks for %q, which nothing in the case type fills in", p.Args["field"])
	case "cond-open":
		return "a condition is not finished: say what it is compared with"
	case "rule-open":
		return fmt.Sprintf("the validation rule %q does not say yet what must be true", p.Args["rule"])
	case "rule-bad":
		return fmt.Sprintf("the validation rule %q cannot be worked out: %s", p.Args["rule"], p.Args["why"])
	case "form-open":
		return fmt.Sprintf("form %q: the condition at %q is not finished", p.Args["form"], p.Args["field"])
	case "form-circle":
		return fmt.Sprintf("form %q: these are worked out from each other: %s", p.Args["form"], p.Args["fields"])
	case "form-sample":
		return fmt.Sprintf("form %q: %q still has the words it started with (%s)", p.Args["form"], p.Args["field"], p.Args["words"])
	case "form-shared":
		return fmt.Sprintf("%q of the form %q and %q of the form %q are kept in the same place: the later answer replaces the earlier one", p.Args["field"], p.Args["form"], p.Args["field2"], p.Args["form2"])
	case "key-types":
		return fmt.Sprintf("%q of the form %q and %q of the form %q are kept in the same place but hold different kinds of answers", p.Args["field"], p.Args["form"], p.Args["field2"], p.Args["form2"])
	case "key-word":
		return fmt.Sprintf("%q of the form %q has the key %q, a word of conditions", p.Args["field"], p.Args["form"], p.Args["key"])
	case "offer":
		return fmt.Sprintf("the offer %s: %s", p.Args["offer"], p.Args["why"])
	case "decision-none":
		return "choose the decision table"
	case "connector-none":
		return "choose what the automation calls"
	case "host-no":
		return fmt.Sprintf("this server may not call the address %q", p.Args["address"])
	case "message-none":
		return "choose the message to wait for"
	case "nobody":
		return "nobody is responsible"
	case "role-empty":
		return fmt.Sprintf("nobody has the role %q", p.Args["role"])
	case "letter-signer":
		return fmt.Sprintf("the letter %q is signed by the role %q, which %s people have: nobody would be chosen", p.Args["letter"], p.Args["role"], p.Args["people"])
	case "extra-form-none":
		return fmt.Sprintf("the form of the task %q does not exist", p.Args["task"])
	case "extra-form-kind":
		return fmt.Sprintf("the form of the task %q asks for consent, a signature or points, which only a step can", p.Args["task"])
	case "extra-nobody":
		return "tasks may be added, but none is offered"
	case "reopen-off":
		return "a closed case would go on from this step, which is switched off"
	case "each-not-list":
		return fmt.Sprintf("%q is not a table, so nothing can be done once per row of it", p.Args["field"])
	case "start-event":
		return "nothing opens a case from this start by itself: a person or another system opens it"
	case "start-clock":
		return "cases are opened at this start once a rule for it is switched on"
	case "event-sub":
		return "a part that starts by an event is not run yet"
	case "each-early":
		return "the condition to stop before every one is done is not followed"
	case "no-otherwise":
		return "no way is marked for all other cases"
	}
	return p.Args["why"]
}

// why is the reason of an error without the words the interface puts before it.
func why(err error) string { return strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ") }

// checkRunnable refuses a version that could not run once published.
func (s *Service) checkRunnable(ctx context.Context, v *store.Version) error {
	ps, err := s.problems(ctx, v)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(ps, func(p Problem) bool { return p.Level == "error" }) {
		return &ProblemsError{ps}
	}
	return nil
}

// VersionProblems is what the studio shows its author.
func (s *Service) VersionProblems(ctx context.Context, by Actor, id string) ([]Problem, error) {
	if !by.Has(RoleDesigner) && !by.Has(RoleApprover) && !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, id)
	if err != nil {
		return nil, err
	}
	ps, err := s.problems(ctx, v)
	if ps == nil {
		ps = []Problem{}
	}
	return ps, err
}

func (s *Service) problems(ctx context.Context, v *store.Version) ([]Problem, error) {
	var out []Problem
	mine := map[string]bool{} // defined by hand: forms share it on purpose
	if v.Model != nil {
		for _, d := range v.Model.Data {
			mine[d.Key] = d.Form == ""
		}
		v = s.asked2data(ctx, v)
	}
	p, _, err := ValidateBPMN(v.BPMN)
	if err != nil {
		return []Problem{{Level: "error", Code: "flow", Args: map[string]string{"why": why(err)}}}, nil
	}
	say := func(level, code, node string, args ...string) {
		x := Problem{Level: level, Code: code, Node: node}
		if n := p.Nodes[node]; n != nil {
			x.Step = firstNonEmpty(n.Name, n.ID)
		}
		for i := 0; i+1 < len(args); i += 2 {
			if x.Args == nil {
				x.Args = map[string]string{}
			}
			x.Args[args[i]] = args[i+1]
		}
		if !slices.ContainsFunc(out, func(o Problem) bool {
			return o.Code == code && o.Node == node && fmt.Sprint(o.Args) == fmt.Sprint(x.Args)
		}) {
			out = append(out, x)
		}
	}
	for _, u := range p.Unsupported() {
		say("error", "flow", u.ID, "why", fmt.Sprintf("%s is not executable yet", u.Type))
	}
	for _, f := range p.Faults() {
		say("error", "flow", f.Node, "why", f.Why)
	}
	binds, err := s.S.GetBindings(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	bound := map[string]*store.Binding{}
	for i, b := range binds {
		bound[b.NodeID] = &binds[i]
		switch {
		case p.Nodes[b.NodeID] == nil:
			say("error", "flow", b.NodeID, "why", fmt.Sprintf("screen binding refers to missing step %s", b.NodeID))
		case b.UI == engine.UIExternal && b.URL == "":
			say("error", "flow", b.NodeID, "why", "an external screen needs a URL")
		case b.UI == engine.UIExternal && b.Confirm:
			say("error", "flow", b.NodeID, "why", "another system cannot confirm who somebody is; use a form")
		}
		if b.FormKey != "" {
			if _, err := s.S.GetForm(ctx, b.FormKey); errors.Is(err, store.ErrNotFound) {
				say("error", "flow", b.NodeID, "why", fmt.Sprintf("unknown form %q", b.FormKey))
			}
		}
	}
	if err := ValidateModel(v.Model, p); err != nil {
		say("error", "flow", "", "why", why(err))
	}
	if err := s.checkExtras(ctx, v, say); err != nil {
		return nil, err
	}
	if set := reopenOf(v); set != nil {
		for _, k := range set.Steps {
			if b := bound[k]; b != nil && b.Enabled != nil && !*b.Enabled {
				say("error", "reopen-off", k)
			}
		}
	}
	if err := s.checkHeadFields(ctx, v); err != nil {
		say("error", "flow", "", "why", why(err))
	}
	if err := s.checkOfferLists(ctx, v.Model, func(offer string, err error) {
		say("error", "offer", "", "offer", offer, "why", why(err)) // a code can leave its list later
	}); err != nil {
		return nil, err
	}
	known, lists := s.knownValues(ctx, v, p, binds)
	cond := func(node, src string) {
		uses, err := engine.CheckExpr(src)
		if errors.Is(err, engine.ErrUnfinished) {
			say("error", "cond-open", node)
			return
		}
		if err != nil {
			say("error", "cond-bad", node, "why", err.Error())
			return
		}
		for _, k := range uses {
			if known != nil && !known[k] {
				say("warning", "cond-unknown", node, "field", k)
			}
		}
	}
	wait := func(node, src string) {
		if src == "" {
			say("error", "time-none", node)
		} else if engine.CheckTimer(src) != nil {
			say("error", "time-bad", node, "value", engine.TimerValue(src))
		}
	}
	span := func(node string, vals ...string) {
		for _, x := range vals {
			if x == "" {
				continue
			}
			if _, err := engine.ParseDuration(x); err != nil {
				say("error", "time-bad", node, "value", x)
			}
		}
	}
	for _, id := range nodeOrder(p) {
		n, b := p.Nodes[id], bound[id]
		pn, err := engine.PanelOf(n)
		if err == nil && pn != nil {
			err = pn.Check()
		}
		if err != nil {
			say("error", "panel", id, "why", why(err))
			pn = nil
		} else if pn != nil && v.Model != nil && pn.Amount != "" && !hasField(v.Model, pn.Amount) {
			say("error", "panel", id, "why", fmt.Sprintf("the amount field %q is not in the case data", pn.Amount))
		} else if pn != nil && v.Model != nil {
			for _, k := range []string{pn.ScoreField, pn.OutcomeField} {
				if k != "" && !hasField(v.Model, k) {
					say("error", "panel", id, "why", fmt.Sprintf("the field %q is not in the case data", k))
				}
			}
		}
		if pn != nil && pn.ChairForm != "" {
			if _, err := s.S.GetForm(ctx, pn.ChairForm); errors.Is(err, store.ErrNotFound) {
				say("error", "flow", id, "why", fmt.Sprintf("unknown form %q", pn.ChairForm))
			}
		}
		if x, err := engine.RepeatOf(n); err != nil {
			say("error", "flow", id, "why", err.Error())
		} else if x != nil {
			s.checkRepeat(ctx, v, n, x, say)
		}
		for _, t := range sendBackSteps(n) {
			if t != "any" && p.Nodes[t] == nil {
				say("error", "flow", id, "why", fmt.Sprintf("it sends back to %q, which is not in the flow", t))
			}
		}
		if n.Ext["eventSubProcess"] != "" {
			say("error", "event-sub", id)
		}
		if n.MultiInstance != nil && n.MultiInstance.Completion != "" {
			say("warning", "each-early", id)
		}
		if mi := n.MultiInstance; mi != nil && mi.Collection != "" {
			switch k := engine.RowField(mi.Collection); {
			case k == "":
				cond(id, mi.Collection)
			case lists[k] == "no":
				say("error", "each-not-list", id, "field", k)
			case known != nil && !known[k]:
				say("warning", "cond-unknown", id, "field", k)
			}
		}
		switch n.Type {
		case bpmn.StartEvent:
			if n.Event == bpmn.EvTimer && n.Parent == "" {
				say("warning", "start-clock", id)
			} else if n.Event != bpmn.EvNone && n.Parent == "" {
				say("warning", "start-event", id)
			}
		case bpmn.UserTask, bpmn.ManualTask, bpmn.Task:
			s.checkPeople(ctx, v, p, n, b, pn, say)
			span(id, n.Ext["sla"])
			if b != nil {
				span(id, b.SLA, b.Goal)
				if b.Condition != "" {
					cond(id, b.Condition)
				}
			}
		case bpmn.CallActivity:
			key := firstNonEmpty(n.CalledElem, n.Ext["processKey"])
			if key == "" {
				say("error", "child-none", id)
			} else if _, err := s.S.GetProcess(ctx, key); err != nil {
				say("error", "child-missing", id, "process", key)
			} else if _, err := s.ResolveVersion(ctx, key, 0); err != nil && key != v.ProcessKey {
				say("warning", "child-missing", id, "process", key) // may be published after this one
			}
		case bpmn.BusinessRuleTask:
			if n.Ext["decision"] == "" && n.Ext["rule"] == "" && n.Ext["url"] == "" && n.Ext["connector"] == "" {
				say("error", "decision-none", id)
			}
		case bpmn.ServiceTask:
			if n.Ext["decision"] == "" && n.Ext["rule"] == "" && n.Ext["url"] == "" && n.Ext["connector"] == "" && n.Ext["action"] == "" {
				say("error", "connector-none", id)
			} else if u, err := url.Parse(n.Ext["url"]); n.Ext["url"] != "" && (err != nil || allowedHost(u.Hostname()) != nil) {
				say("error", "host-no", id, "address", n.Ext["url"])
			}
		case bpmn.ReceiveTask:
			if firstNonEmpty(n.MessageRef, n.Ext["message"], n.Name) == "" {
				say("error", "message-none", id)
			}
		case bpmn.IntermediateCatchEvent, bpmn.BoundaryEvent:
			switch n.Event {
			case bpmn.EvTimer:
				wait(id, n.TimerExpr)
			case bpmn.EvMessage:
				if firstNonEmpty(n.MessageRef, n.Name) == "" {
					say("error", "message-none", id)
				}
			case bpmn.EvConditional:
				cond(id, n.ConditionExp)
			}
		case bpmn.ExclusiveGateway:
			if len(n.Outgoing) > 1 && !hasOtherwise(p, n) {
				say("warning", "no-otherwise", id)
			}
		default:
			if (bpmn.IsActivity(n.Type) || n.Type == bpmn.InclusiveGateway) && len(n.Outgoing) > 0 && !hasOtherwise(p, n) {
				say("warning", "no-otherwise", id)
			}
		}
		for _, fid := range n.Outgoing {
			if f := p.Flows[fid]; f != nil && f.Condition != "" {
				cond(id, f.Condition)
			}
		}
	}
	s.checkSigners(ctx, v, p, say)
	told := s.checkKeys(ctx, v, say)
	if v.Model != nil {
		for _, r := range v.Model.Rules {
			for _, x := range []string{r.When, r.Check} {
				if x == "" && x == r.When && r.Check != "" {
					continue
				}
				if _, err := engine.CheckExpr(x); x == "" || errors.Is(err, engine.ErrUnfinished) {
					say("error", "rule-open", "", "rule", firstNonEmpty(r.Message, r.Check))
				} else if err != nil {
					say("error", "rule-bad", "", "rule", firstNonEmpty(r.Message, x), "why", err.Error())
				}
			}
		}
	}
	s.checkForms(ctx, v, mine, told, say)
	return out, nil
}

// checkPeople says when a step would wait for nobody.
func (s *Service) checkPeople(ctx context.Context, v *store.Version, p *bpmn.Process, n *bpmn.Node, b *store.Binding, pn *engine.Panel, say func(level, code, node string, args ...string)) {
	var roles []string
	switch {
	case pn != nil:
		if pn.Role != "" {
			roles = append(roles, pn.Role)
		}
		if pn.Chair != "" {
			roles = append(roles, pn.Chair)
		}
		for _, l := range pn.Levels {
			roles = append(roles, l.Role)
		}
	default:
		role := n.Ext["role"]
		if l := p.LaneOf(n.ID); role == "" && l != nil {
			role = firstNonEmpty(l.Role, l.Name)
		}
		byName := n.Ext["assignee"] != ""
		if b != nil {
			role = firstNonEmpty(b.Role, role)
			if r := b.Route; r != nil {
				byName = byName || r.Queue != "" || r.User != "" || r.Expr != "" || r.Related != ""
			}
		}
		if role == "" && !byName {
			say("warning", "nobody", n.ID)
		} else if role != "" && !byName {
			roles = append(roles, role)
		}
	}
	for _, r := range roles {
		s.checkRole(ctx, v, n.ID, r, say)
	}
}

// checkRole says when nobody has a role that work is given to.
func (s *Service) checkRole(ctx context.Context, v *store.Version, node, r string, say func(level, code, node string, args ...string)) {
	// a role of an app is given to people when the app is put together
	if r == "" || strings.HasPrefix(r, appRolePrefix) || poolRole(r) || s.rolesOfApps(ctx, v.ProcessKey, r) {
		return
	}
	if m, err := s.members(ctx, r, nil); err == nil && len(m) == 0 {
		say("warning", "role-empty", node, "role", s.roleName(ctx, r))
	}
}

// hasOtherwise: some way is taken whatever the values are.
func hasOtherwise(p *bpmn.Process, n *bpmn.Node) bool {
	if n.DefaultFlow != "" {
		return true
	}
	yes, no := map[string]bool{}, map[string]bool{}
	for _, fid := range n.Outgoing {
		f := p.Flows[fid]
		if f == nil {
			continue
		}
		c := strings.Join(strings.Fields(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(f.Condition), "${"), "}")), " ")
		if c == "" {
			return true
		}
		if x, ok := strings.CutSuffix(c, " == true"); ok {
			yes[x] = true
		}
		for _, end := range []string{" == false", " != true"} {
			if x, ok := strings.CutSuffix(c, end); ok {
				no[x] = true
			}
		}
	}
	for x := range yes {
		if no[x] {
			return true // approved or not
		}
	}
	return false
}

func nodeOrder(p *bpmn.Process) []string {
	order := flowOrder(p)
	out := make([]string, 0, len(p.Nodes))
	for id := range p.Nodes {
		out = append(out, id)
	}
	slices.SortFunc(out, func(a, b string) int {
		if order[a] != order[b] {
			return order[a] - order[b]
		}
		return strings.Compare(a, b)
	})
	return out
}

// knownValues are the values a condition may ask for, and which of them are
// lists ("yes") or certainly not ("no"). nil when something in the flow
// brings values nobody can know before: another system, a rule, a sub-case.
func (s *Service) knownValues(ctx context.Context, v *store.Version, p *bpmn.Process, binds []store.Binding) (known map[string]bool, lists map[string]string) {
	known, lists = map[string]bool{"lastChild": true, "lastChildStatus": true}, map[string]string{}
	for k := range systemVars {
		known[k] = true
	}
	open := false
	forms := map[string]bool{}
	for _, b := range binds {
		forms[b.FormKey] = true
	}
	if m := v.Model; m != nil {
		for _, f := range m.Data {
			known[f.Key] = true
			if f.Type == "list" {
				lists[f.Key] = "yes"
			} else if lists[f.Key] == "" {
				lists[f.Key] = "no"
			}
		}
		for _, a := range m.Actions {
			forms[a.FormKey] = true
		}
		for _, d := range m.Decisions {
			for _, o := range d.Outputs {
				known[o.Key] = true
			}
		}
	}
	for _, n := range p.Nodes {
		for _, k := range stepForms(n) {
			forms[k] = true
		}
		switch n.Type {
		case bpmn.CallActivity, bpmn.ReceiveTask:
			open = true
		case bpmn.ScriptTask:
			for _, line := range strings.FieldsFunc(n.Script, func(r rune) bool { return r == '\n' || r == ';' }) {
				if k, _, ok := strings.Cut(line, "="); ok {
					known[strings.TrimSpace(k)] = true
				}
			}
		case bpmn.IntermediateCatchEvent, bpmn.BoundaryEvent, bpmn.StartEvent:
			open = open || n.Event == bpmn.EvMessage || n.Event == bpmn.EvSignal
		}
		open = open || n.Ext["connector"] != "" || n.Ext["url"] != "" || n.Ext["rule"] != ""
		if mi := n.MultiInstance; mi != nil {
			known[mi.ElementVar] = true
			for _, f := range columnsOf(v.Model, engine.RowField(mi.Collection)) {
				known[f.Key] = true
			}
		}
		if x, _ := engine.RepeatOf(n); x != nil {
			known[engine.RowsOf(p, n.ID)] = true
			lists[engine.RowsOf(p, n.ID)] = "yes"
		}
		if pn, err := engine.PanelOf(n); err == nil && pn != nil {
			for _, k := range []string{pn.Decision, pn.Result, pn.Result + "Yes", pn.Result + "No"} {
				known[k] = true
			}
			for _, k := range pn.ScoreVars() {
				known[k] = true
			}
			lists[pn.Result] = "yes"
		}
		if d := decisionField(p, n.ID); d != "" {
			known[d] = true
		}
	}
	for k := range forms {
		if k == "" {
			continue
		}
		f, err := s.FormOf(ctx, v.ID, k)
		if err != nil {
			continue
		}
		for _, fd := range fields(f) {
			key := fmt.Sprint(fd["key"])
			known[key] = true
			switch fd["type"] {
			case "table", "multiselect", "file":
				lists[key] = "yes"
			case "score":
				lists[key], known[key+scoreSum], known[key+scorePassed] = "yes", true, true
			}
		}
	}
	if open {
		known = nil
	}
	return known, lists
}

func (s *Service) typeName(ctx context.Context, key string) string {
	if p, err := s.S.GetProcess(ctx, key); err == nil && p.Name != "" {
		return p.Name
	}
	return key
}

// rowLabel is what a row of a table is called: its first filled-in text.
func (s *Service) rowLabel(ctx context.Context, c *store.Case, field string, row map[string]any) string {
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil {
		return ""
	}
	for _, f := range columnsOf(v.Model, field) {
		x, _ := row[f.Key].(string)
		if x == "" || f.Type == "date" || f.Personal != "" { // a title is seen by more people than a field
			continue
		}
		for _, o := range f.Options {
			if o.Value == x {
				x = o.Label
			}
		}
		if f.From != nil {
			for _, o := range s.namesAt(ctx, c, row, f.Key, f.From.List) {
				x = o.Label
			}
		}
		switch f.Type {
		case "user":
			x = s.nameOf(ctx, x)
		case "org":
			if o, err := s.S.GetOrg(ctx, x); err == nil {
				x = o.Name
			}
		}
		if r := []rune(x); len(r) > 80 {
			x = string(r[:80]) + "…"
		}
		return x
	}
	return ""
}

func columnsOf(m *CaseModel, field string) []store.DataField {
	if m != nil && field != "" {
		for _, f := range m.Data {
			if f.Key == field {
				return f.Columns
			}
		}
	}
	return nil
}

// RulesFor are the rules across fields the page can check itself: those that
// ask only for values the reader may see.
func RulesFor(m *CaseModel, seen func(key string) bool) []store.DataRule {
	if m == nil {
		return nil
	}
	var out []store.DataRule
	for _, r := range m.Rules {
		ok := true
		for _, x := range []string{r.When, r.Check} {
			if x == "" {
				continue
			}
			uses, err := engine.CheckExpr(x)
			ok = ok && err == nil && !slices.ContainsFunc(uses, func(k string) bool { return !seen(k) })
		}
		if ok {
			out = append(out, r)
		}
	}
	return out
}
