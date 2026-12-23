package app

// What the description of an app says to one reader: another system hears only
// of what its roles reach, a builder of everything, or of what a system with
// the roles they name would hear.

import (
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// SpecAsk is which description is wanted.
type SpecAsk struct {
	Draft bool     // what the builder works on instead of what people use
	Roles []string // as a system with these roles of the app would read it
	Base  string   // the address of this server as others reach it
}

// AppSpecFor describes the API of an app: to its own systems, and to those
// who build or own it.
func (s *Service) AppSpecFor(ctx context.Context, by Actor, key string, ask SpecAsk) (any, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, err
	}
	var who *Actor
	if by.External() {
		if by.only != key || ask.Draft || len(ask.Roles) > 0 {
			return nil, ErrForbidden
		}
		who = &by
	} else if by.Preview || !s.mayDesign(by, a) && !mayOwn(by, a) {
		return nil, ErrForbidden
	} else if len(ask.Roles) > 0 {
		x := Actor{ID: svcPrefix + key + "/-", only: key}
		for _, r := range ask.Roles {
			x.Roles = append(x.Roles, appRolePrefix+key+":"+r)
		}
		who = &x
	}
	c := &a.Draft
	in := SpecApp{Key: key, Draft: ask.Draft, Server: strings.TrimRight(ask.Base, "/") + s.APIPath(ctx) + "/api/v1", System: who != nil, Lists: map[string][]store.Option{}}
	if !ask.Draft {
		if a.Live == 0 {
			return nil, invalid("the app is not published yet: ask for its draft")
		}
		r, err := s.S.GetAppRelease(ctx, key, a.Live)
		if err != nil {
			return nil, err
		}
		c, in.Release = &r.Content, a.Live
	}
	lang := langOf(ctx)
	in.Name, in.About = firstNonEmpty(c.Name.In(lang), key), c.Description
	lim := s.FileLimits(ctx)
	in.MaxBytes, in.FileTypes = lim.MaxBytes, lim.Types
	la := newLiveApp(a, c)
	ctx = engine.WithApp(ctx, key)
	for _, p := range c.Parts {
		each := p.Each()
		for _, x := range each {
			t, err := s.specType(ctx, la, who, x, lang)
			if err != nil {
				return nil, err
			}
			if t == nil {
				continue
			}
			t.ID = specID(t.Key)
			if len(each) > 1 {
				t.ID += "_v" + itoa(t.Version)
			}
			in.Types = append(in.Types, *t)
			for _, st := range t.Steps {
				s.specLists(ctx, st.Fields, in.Lists)
			}
			s.specLists(ctx, t.Open, in.Lists)
		}
	}
	for _, d := range c.Datasets {
		if who != nil && !mayReadDataset(*who, key, &d) {
			continue
		}
		cols, err := s.DatasetCols(ctx, &d)
		if err != nil {
			continue // its case type has no published version yet: nothing to read either
		}
		in.Datasets = append(in.Datasets, SpecSet{Dataset: d, Cols: s.specCols(ctx, who, c, d, cols)})
	}
	return AppSpec(in), nil
}

func itoa(n int) string { return strings.TrimSpace(asJSON(n)) }

// specHidden says which fields of a version the reader may not know of, and
// which they see only in part.
func (s *Service) specHidden(ctx context.Context, who *Actor, versionID, formKey string) (hidden, readOnly, masked map[string]bool) {
	hidden, readOnly, masked = map[string]bool{}, map[string]bool{}, map[string]bool{}
	if who == nil {
		return
	}
	me := s.inApp(ctx, *who, who.only)
	for k, r := range s.fieldRules(ctx, versionID, formKey) {
		if anyOf(me, r.hidden) {
			hidden[k] = true
			continue
		}
		readOnly[k] = anyOf(me, r.readOnly)
		if r.mask && !anyOf(me, r.unmask) {
			masked[k], readOnly[k] = true, true
		}
	}
	return
}

// specCols leaves out the columns that would always be empty for the reader.
func (s *Service) specCols(ctx context.Context, who *Actor, c *store.AppContent, d store.Dataset, cols []DataCol) []DataCol {
	i := slices.IndexFunc(c.Parts, func(p store.AppPart) bool { return p.Process == d.Process })
	if who == nil || i < 0 {
		return cols
	}
	hidden, _, _ := s.specHidden(ctx, who, c.Parts[i].VersionID, "")
	return slices.DeleteFunc(slices.Clone(cols), func(x DataCol) bool {
		k, data := strings.CutPrefix(x.Field, "data.")
		return data && hidden[k] || strings.HasPrefix(x.Field, "row.") && hidden[d.Table]
	})
}

// specLists reads the lists the questions take their choices from.
func (s *Service) specLists(ctx context.Context, fs []map[string]any, into map[string][]store.Option) {
	for _, fd := range fs {
		s.specLists(ctx, subFields(fd, "columns"), into)
		c := choiceFrom(fd)
		if c == nil {
			continue
		}
		if _, ok := into[c.List]; ok {
			continue
		}
		into[c.List] = nil
		l, d, err := s.list(ctx, c.List)
		if err != nil {
			continue
		}
		today := s.today(ctx)
		for i := range d.rows {
			if e := &d.rows[i]; e.inUse(l, today, 0) {
				into[c.List] = append(into[c.List], store.Option{Value: e.Code, Label: e.Label})
			}
		}
	}
}

// specType is one case type as the reader reaches it; nil when they reach
// nothing of it.
func (s *Service) specType(ctx context.Context, la *liveApp, who *Actor, part store.AppPart, lang string) (*SpecType, error) {
	p, v, err := s.Process(ctx, part.VersionID)
	if err != nil {
		return nil, err
	}
	t := &SpecType{Key: part.Process, Name: part.Process, Version: v.No, Create: true, Manage: true}
	if d, err := s.S.GetProcess(ctx, part.Process); err == nil {
		t.Name = firstNonEmpty(d.Name, t.Name)
	}
	if v.Model != nil {
		t.Titled = v.Model.TitleFrom != ""
		t.Stages = v.Model.Stages
	}
	sees := true
	if who != nil {
		t.Create, t.Manage, sees = false, false, false
		for _, r := range s.partRules(ctx, *who, la, part.Process) {
			t.Create, t.Manage = t.Create || r.Create, t.Manage || r.Manage
			sees = true
		}
	}
	if part.Pick != nil && part.Pick.On {
		t.Asks = s.pickAsks(ctx, &part)
	}
	hidden, _, masked := s.specHidden(ctx, who, v.ID, "")
	t.Masked = masked
	for _, f := range s.CaseFields(ctx, v) {
		if !hidden[f.Key] && !systemVars[f.Key] {
			t.Data = append(t.Data, f)
		}
	}
	bs, err := s.S.GetBindings(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	bound := map[string]*store.Binding{}
	for i := range bs {
		bound[bs[i].NodeID] = &bs[i]
	}
	if n := firstStep(p); n != nil {
		t.First = n.ID
	}
	reach := false
	for _, id := range nodeOrder(p) {
		n := p.Nodes[id]
		if m := waitsForMessage(p, n); m != "" {
			t.Messages = append(t.Messages, SpecMessage{Name: m, Step: firstNonEmpty(n.Name, n.ID)})
		}
		if n.Type != bpmn.UserTask && n.Type != bpmn.ManualTask && n.Type != bpmn.Task {
			continue
		}
		b := bound[id]
		if b == nil {
			b = &store.Binding{}
		}
		if b.Enabled != nil && !*b.Enabled || firstNonEmpty(string(b.UI), n.Ext["ui"]) == string(engine.UINone) {
			continue // no person or system ever sees it
		}
		st, open, err := s.specStep(ctx, who, v, p, n, b, t.Create)
		if err != nil {
			return nil, err
		}
		if id == t.First {
			t.Open = open
		}
		reach = reach || st.Closed == ""
		t.Steps = append(t.Steps, *st)
	}
	if who != nil && !sees && !reach {
		return nil, nil
	}
	return t, nil
}

func (s *Service) specStep(ctx context.Context, who *Actor, v *store.Version, p *bpmn.Process, n *bpmn.Node, b *store.Binding, create bool) (*SpecStep, []map[string]any, error) {
	st := &SpecStep{Node: n.ID, Name: firstNonEmpty(n.Name, n.ID), Decision: decisionField(p, n.ID), Pages: map[string]string{}, Skips: map[string]string{}}
	role := firstNonEmpty(b.Role, n.Ext["role"])
	if role != "" {
		st.Role = s.roleName(ctx, s.appRole(ctx, engine.AppOf(ctx), role))
	}
	if who != nil {
		st.Closed = s.specClosed(ctx, *who, n, b, role, create)
	}
	if pn := scorePanel(p, n.ID); pn != nil {
		st.Panel, st.Decision = pn, ""
	}
	if b.Confirm && st.Closed == "" {
		st.Closed = "confirm" // a person proves who they are: no system can
	}
	key := firstNonEmpty(b.FormKey, n.Ext["form"])
	hidden, readOnly, _ := s.specHidden(ctx, who, v.ID, key)
	may := &specWriter{hidden: func(k string) bool { return hidden[k] }}
	var open []map[string]any
	if key != "" {
		f, err := s.FormOf(ctx, v.ID, key)
		if err != nil {
			return st, nil, nil // the form is gone: the checks of the builder say so
		}
		all := fields(RedactForm(f, FieldView{Hidden: hidden, ReadOnly: readOnly}))
		for _, fd := range all {
			fd = ownCopy(fd)
			// what rests on a field the reader may not know of is not told in detail
			if may.unseen(strOf(fd["visibleIf"])) || may.unseen(asJSON(fd["show"])) {
				fd["show"], fd["visibleIf"] = nil, "true" // sometimes, and no more is said
			}
			if may.unseen(asJSON(subFields(asMap(fd["lock"]), "rules"))) {
				fd["lock"] = map[string]any{"rules": []any{map[string]any{}}}
			}
			if c := asMap(fd["from"]); may.unseen(strOf(c["within"])) {
				delete(c, "within")
			}
			for _, lim := range dateLimits {
				if may.unseen(strOf(fd[lim])) {
					delete(fd, lim)
				}
			}
			st.Fields = append(st.Fields, fd)
		}
		open = st.Fields
		for _, x := range listIn(f.Schema["pages"]) {
			pg := asMap(x)
			if strOf(pg["skipIf"]) != "" {
				st.Skips[strOf(pg["key"])] = strOf(pg["skipIf"])
				st.Pages[strOf(pg["key"])] = may.when(pg["skip"], strOf(pg["skipIf"]), all)
			}
		}
	}
	for _, r := range RulesFor(v.Model, func(k string) bool { return !hidden[k] }) {
		if m := strings.TrimSpace(r.Message); m != "" && !contains(st.Rules, m) {
			st.Rules = append(st.Rules, m)
		}
	}
	for _, id := range sendBackSteps(n) {
		if to := p.Nodes[id]; to != nil {
			st.Back = append(st.Back, BackStep{Node: id, Name: firstNonEmpty(to.Name, id)})
		}
	}
	return st, open, nil
}

// specClosed says why a system is never asked a step, as it is drawn: "" when
// it can be.
func (s *Service) specClosed(ctx context.Context, who Actor, n *bpmn.Node, b *store.Binding, role string, create bool) string {
	if b.Confirm {
		return "confirm"
	}
	holds := func(r string) bool { return who.Has(s.appRole(ctx, engine.AppOf(ctx), r)) }
	if pn, err := engine.PanelOf(n); err == nil && pn != nil {
		if pn.Kind == "levels" && slices.ContainsFunc(pn.Levels, func(l engine.PanelLevel) bool { return holds(l.Role) }) {
			return ""
		}
		return "people" // its members are people
	}
	if strings.Contains(n.Ext["assignee"], "initiator") {
		if create {
			return ""
		}
		return "people"
	}
	if r := b.Route; r != nil {
		switch r.Mode {
		case "queue":
			if q, err := s.S.GetQueue(ctx, r.Queue); err == nil && s.inQueue(q, who.ID, who.Roles) {
				return ""
			}
			return "people"
		case "related":
			if create && r.Related == "requester" {
				return ""
			}
			return "people"
		}
	}
	if role == "" && n.Ext["assignee"] == "" || role != "" && holds(role) {
		return ""
	}
	return "people"
}

// waitsForMessage is the name of the message a node waits for, as the engine
// compares it.
func waitsForMessage(p *bpmn.Process, n *bpmn.Node) string {
	switch {
	case n.Type == bpmn.ReceiveTask:
		return firstNonEmpty(n.MessageRef, n.Ext["message"], n.Name)
	case n.Event != bpmn.EvMessage:
		return ""
	case n.Type == bpmn.IntermediateCatchEvent || n.Type == bpmn.BoundaryEvent:
		return firstNonEmpty(n.MessageRef, n.Name)
	}
	return ""
}
