package app

// Lifecycle designer (business mode). A business user describes the case
// as stages holding simple steps; the platform generates the BPMN flow, the
// stage mapping and the step screens from it. Developers can keep editing
// the generated BPMN in developer mode (the lifecycle is then "detached" so
// it never overwrites hand-made changes).

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

type Lifecycle = store.Lifecycle

var stepKinds = map[string]bool{"task": true, "approval": true, "automation": true, "decision": true, "wait": true, "child": true, "timer": true}

// human says whether people do the step.
func human(s store.LCStep) bool { return s.Kind == "task" || s.Kind == "approval" }

// runs groups the steps of a stage: a step alone, or several done at the same
// time (every one after the first is marked With).
func runs(steps []store.LCStep) [][]store.LCStep {
	var out [][]store.LCStep
	for i, s := range steps {
		if i > 0 && s.With {
			out[len(out)-1] = append(out[len(out)-1], s)
		} else {
			out = append(out, []store.LCStep{s})
		}
	}
	return out
}

func validateLifecycle(l *Lifecycle) error {
	if l == nil || len(l.Stages) == 0 {
		return invalid("the lifecycle needs at least one stage")
	}
	keys := map[string]bool{}
	steps := map[string]bool{}
	primary := 0
	for _, st := range l.Stages {
		if !keyPattern.MatchString(st.Key) || keys[st.Key] {
			return invalid("stage key %q is invalid or duplicated", st.Key)
		}
		keys[st.Key] = true
		if st.Kind == "primary" {
			primary++
		}
		for _, s := range st.Steps {
			if !keyPattern.MatchString(s.Key) || steps[s.Key] {
				return invalid("step key %q is invalid or duplicated", s.Key)
			}
			steps[s.Key] = true
			if !stepKinds[s.Kind] {
				return invalid("step %s: unknown kind %q", s.Key, s.Kind)
			}
		}
	}
	if primary == 0 {
		return invalid("at least one primary stage is required")
	}
	for _, st := range l.Stages {
		for _, s := range st.Steps {
			for _, to := range strings.Split(s.SendBack, ",") {
				if to != "" && to != "any" && !steps[to] {
					return invalid("step %s: it is sent back to %q, which does not exist", s.Name, to)
				}
			}
			if err := checkDoer(s, stepOf(l)); err != nil {
				return err
			}
			if human(s) && s.Group != nil && s.Multi != "" {
				return invalid("step %s: choose either a group or one task per item", s.Name)
			}
			if s.Kind == "approval" && s.OnReject != "" && s.OnReject != "end" && !keys[s.OnReject] && !steps[s.OnReject] {
				return invalid("step %s: reject target %q does not exist", s.Key, s.OnReject)
			}
		}
	}
	return nil
}

func stepOf(l *Lifecycle) map[string]store.LCStep {
	out := map[string]store.LCStep{}
	for _, st := range l.Stages {
		for _, s := range st.Steps {
			out[s.Key] = s
		}
	}
	return out
}

// checkDoer looks at who does a step and how often.
func checkDoer(s store.LCStep, all map[string]store.LCStep) error {
	if s.Doer != "" && s.Doer != DoerRequester {
		return invalid("step %s: unknown doer %q", s.Name, s.Doer)
	}
	if s.Doer != "" && slices.Contains(s.NotSame, "requester") {
		return invalid("step %s: it is for who opened the case, so it cannot be kept from them", s.Name)
	}
	for _, to := range strings.Split(s.SendBack, ",") {
		if all[to].Repeat != nil {
			return invalid("step %s: work cannot be sent back to %q, which is done in rounds", s.Name, all[to].Name)
		}
	}
	if s.Repeat == nil {
		return nil
	}
	if s.Kind != "task" || s.Group != nil || s.Multi != "" {
		return invalid("step %s: only a task of one person can be done in rounds", s.Name)
	}
	if err := s.Repeat.Check(); err != nil {
		return invalid("step %s: %v", s.Name, err)
	}
	return nil
}

// DoerRequester is a step for who opened the case.
const DoerRequester = "requester"

// roundsField is the table of the case that holds the rounds of a step.
func roundsField(node string) string { return node + "_rounds" }

// bpmn id helpers keep generated ids stable across regenerations so that
// version migration can map running cases by id.
func sid(s string) string { return strings.ReplaceAll(s, "-", "_") }

// splitID is where steps done at the same time begin.
func splitID(run []store.LCStep) string { return sid(run[0].Key) + "_split" }

// stepBindings is what the stages say about the screen, the person and the
// time of every step people do. UI is empty when no screen is chosen here.
func stepBindings(l *Lifecycle) []store.Binding {
	var out []store.Binding
	if l == nil {
		return nil
	}
	for _, st := range l.Stages {
		for _, s := range st.Steps {
			if !human(s) {
				continue
			}
			b := store.Binding{NodeID: sid(s.Key), FormKey: s.Form, ScreenKey: s.Screen, URL: s.URL, Role: s.Role, SLA: s.SLA, Confirm: s.Confirm}
			if s.Doer != "" && s.Group == nil {
				b.Role = ""
			}
			if s.Repeat != nil { // every round has a day of its own
				b.SLA = ""
			}
			if s.URL != "" {
				b.UI = engine.UIExternal
			} else if s.Form != "" || s.Screen != "" {
				b.UI = engine.UIForm
			}
			if len(s.NotSame) > 0 {
				b.Route = &store.Routing{NotSame: s.NotSame}
			}
			out = append(out, b)
		}
	}
	return out
}

// GenerateBPMN turns a lifecycle into BPMN 2.0 XML (with diagram layout),
// the stage mapping and step screen bindings.
func GenerateBPMN(processKey, name string, l *Lifecycle) (string, *CaseModel, []store.Binding, error) {
	if err := validateLifecycle(l); err != nil {
		return "", nil, nil, err
	}
	type node struct {
		id, tag, name, attrs, inner string
		x, y, w, h                  int
	}
	type flow struct{ id, src, dst, cond string }
	var nodes []node
	var flows []flow
	model := &CaseModel{}
	fid := 0
	addFlow := func(src, dst, cond string) {
		fid++
		flows = append(flows, flow{fmt.Sprintf("f%d", fid), src, dst, cond})
	}
	esc := func(s string) string {
		r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
		return r.Replace(s)
	}
	const D, Y = 170, 120
	x := 0
	nodes = append(nodes, node{id: "start", tag: "startEvent", name: "Start", x: x + 60, y: Y + 22, w: 36, h: 36})
	prev := "start"
	stageEntry := map[string]string{}
	stepID := map[string]string{}
	type reject struct{ gw, target, cond string }
	var pendingRejects []reject
	// steps done at the same time stand below each other: what comes further
	// down moves by the longest such run
	const lane = 110
	deep := func(st store.LCStage) int {
		n := 1
		for _, run := range runs(st.Steps) {
			n = max(n, len(run))
		}
		return (n - 1) * lane
	}
	down := 0
	for _, st := range l.Stages {
		if st.Kind == "primary" {
			down = max(down, deep(st))
		}
	}
	altY := Y + 220 + down

	yesFlow := func(gw string) int {
		return slices.IndexFunc(flows, func(f flow) bool { return f.id == gw+"_yes" })
	}
	// link connects cur -> dst; cur may be "" (no incoming flow: alternate
	// stages are entered by an action) or "<gateway>#yes" (approve branch).
	link := func(cur, dst string) {
		switch {
		case cur == "":
		case strings.HasSuffix(cur, "#yes"):
			flows[yesFlow(strings.TrimSuffix(cur, "#yes"))].dst = dst
		default:
			addFlow(cur, dst, "")
		}
	}

	decides := func(s store.LCStep) string { return firstNonEmpty(s.DecisionField, sid(s.Key)+"_approved") }
	// decide draws the choice after an approval: on to dst (the next step when
	// empty), or where a rejection goes.
	decide := func(s store.LCStep, dst string, x, y int) string {
		gw := sid(s.Key) + "_ok"
		nodes = append(nodes, node{id: gw, tag: "exclusiveGateway", name: s.Name + "?", attrs: fmt.Sprintf(` default="%s_no"`, gw), x: x, y: y, w: 50, h: 50})
		flows = append(flows, flow{gw + "_yes", gw, dst, "${" + decides(s) + " == true}"})
		pendingRejects = append(pendingRejects, reject{gw: gw, target: firstNonEmpty(s.OnReject, "end")})
		return gw
	}

	// step draws one step from cx on the given line, linked from cur, and says
	// where to go on from. Beside others its choice comes after all are done.
	step := func(s store.LCStep, line, cx int, cur string, beside bool) (string, int, []string) {
		id := sid(s.Key)
		if stepID[s.Key] == "" {
			stepID[s.Key] = id
		}
		attrs := ""
		if s.Doer != "" && human(s) && s.Group == nil {
			attrs += ` cm:assignee="${initiator}"`
		} else if s.Role != "" {
			attrs += fmt.Sprintf(` cm:role="%s"`, esc(s.Role))
		}
		if s.Repeat != nil {
			raw, _ := json.Marshal(s.Repeat)
			attrs += fmt.Sprintf(` cm:repeat="%s"`, esc(string(raw)))
		}
		if s.SLA != "" && s.Kind != "timer" && s.Repeat == nil {
			attrs += fmt.Sprintf(` cm:sla="%s"`, esc(s.SLA))
		}
		if s.Form != "" {
			attrs += fmt.Sprintf(` cm:form="%s"`, esc(s.Form))
		}
		if s.Group != nil && human(s) {
			g := *s.Group
			if s.Kind == "approval" { // the choice after the step asks this field
				g.Decision = decides(s)
			}
			if g.Result == "" {
				g.Result = id + "_answers"
			}
			raw, _ := json.Marshal(g)
			attrs += fmt.Sprintf(` cm:panel="%s"`, esc(string(raw)))
		}
		if beside && s.Kind == "approval" { // no choice follows it directly, so it says itself what it decides
			attrs += fmt.Sprintf(` cm:outcome="%s"`, esc(decides(s)))
		}
		if s.SendBack != "" && human(s) {
			attrs += fmt.Sprintf(` cm:sendBack="%s"`, esc(sid(s.SendBack)))
		}
		tag, inner, w, h := "userTask", "", 120, 80
		switch s.Kind {
		case "automation":
			tag = "serviceTask"
			if s.Connector != "" {
				attrs += fmt.Sprintf(` cm:connector="%s"`, esc(s.Connector))
			}
		case "decision":
			tag = "businessRuleTask"
			if s.Decision != "" {
				attrs += fmt.Sprintf(` cm:decision="%s"`, esc(s.Decision))
			}
		case "wait":
			tag = "receiveTask"
			if s.Message != "" {
				attrs += fmt.Sprintf(` cm:message="%s"`, esc(s.Message))
			}
		case "child":
			tag = "callActivity"
			attrs += fmt.Sprintf(` calledElement="%s"`, esc(s.CaseType))
		case "timer":
			tag, w, h = "intermediateCatchEvent", 36, 36
			inner = fmt.Sprintf("<timerEventDefinition><timeDuration>%s</timeDuration></timerEventDefinition>", esc(firstNonEmpty(s.SLA, "P1D")))
		}
		if s.Multi != "" && (tag == "userTask" || tag == "callActivity") {
			inner += fmt.Sprintf(`<multiInstanceLoopCharacteristics cm:collection="%s" cm:elementVariable="item"/>`, esc(s.Multi))
		}
		if s.Repeat != nil {
			inner += fmt.Sprintf(`<multiInstanceLoopCharacteristics cm:collection="%s" cm:elementVariable="item"/>`, roundsField(id))
		}
		if s.When == "" {
			nodes = append(nodes, node{id: id, tag: tag, name: s.Name, attrs: attrs, inner: inner, x: cx, y: line + (80-h)/2, w: w, h: h})
			link(cur, id)
			cx += D
			if s.Kind != "approval" || beside {
				return id, cx, []string{id}
			}
			gw := decide(s, "", cx-25, line+15)
			addFlow(id, gw, "")
			return gw + "#yes", cx + 100, []string{id, gw}
		}
		// optional step: skipped when the condition is false
		gw, join := id+"_when", id+"_join"
		var ids []string
		nodes = append(nodes, node{id: gw, tag: "exclusiveGateway", attrs: fmt.Sprintf(` default="%s_skip"`, gw), x: cx, y: line + 15, w: 50, h: 50})
		link(cur, gw)
		cx += 90
		nodes = append(nodes, node{id: id, tag: tag, name: s.Name, attrs: attrs, inner: inner, x: cx, y: line + (80-h)/2, w: w, h: h})
		flows = append(flows, flow{gw + "_do", gw, id, "${" + s.When + "}"})
		cx += 160
		if s.Kind == "approval" && !beside { // the decision belongs to the branch; skipping it is not a rejection
			ok := decide(s, join, cx, line+15)
			addFlow(id, ok, "")
			ids = append(ids, ok)
			cx += 90
		} else {
			addFlow(id, join, "")
		}
		nodes = append(nodes, node{id: join, tag: "exclusiveGateway", x: cx, y: line + 15, w: 50, h: 50})
		flows = append(flows, flow{gw + "_skip", gw, join, ""})
		return join, cx + 90, append(ids, gw, id, join)
	}

	// emit lays out a stage's steps from startX on the given line, linked from cur.
	emit := func(st store.LCStage, line, startX int, cur string) (string, int, []string) {
		cx := startX
		var ids []string
		for _, run := range runs(st.Steps) {
			if len(run) == 1 {
				var got []string
				cur, cx, got = step(run[0], line, cx, cur, false)
				ids = append(ids, got...)
				continue
			}
			split, sync := splitID(run), sid(run[0].Key)+"_sync"
			for _, s := range run { // whoever returns to one of them starts all of them: the join waits for each
				stepID[s.Key] = split
			}
			nodes = append(nodes, node{id: split, tag: "parallelGateway", x: cx, y: line + 15, w: 50, h: 50})
			link(cur, split)
			ids = append(ids, split)
			end := cx
			var ends []string
			for i, s := range run {
				last, nx, got := step(s, line+i*lane, cx+90, split, true)
				ends, ids, end = append(ends, last), append(ids, got...), max(end, nx)
			}
			cx = end
			nodes = append(nodes, node{id: sync, tag: "parallelGateway", x: cx, y: line + 15, w: 50, h: 50})
			for _, e := range ends {
				addFlow(e, sync, "")
			}
			ids, cur = append(ids, sync), sync
			cx += 90
			for _, s := range run { // all have answered: now what each approval said counts
				if s.Kind != "approval" {
					continue
				}
				gw := decide(s, "", cx, line+15)
				link(cur, gw)
				if s.When != "" { // one that was skipped did not reject
					nodes[len(nodes)-1].attrs = fmt.Sprintf(` default="%s_yes"`, gw)
					flows[yesFlow(gw)].cond = ""
					pendingRejects[len(pendingRejects)-1].cond = "${(" + s.When + ") && " + decides(s) + " == false}"
				}
				ids, cur = append(ids, gw), gw+"#yes"
				cx += 100
			}
		}
		return cur, cx, ids
	}
	// entry is where a stage begins.
	entry := func(st store.LCStage) string {
		if len(st.Steps) == 0 {
			return ""
		}
		if run := runs(st.Steps)[0]; len(run) > 1 {
			return splitID(run)
		}
		if st.Steps[0].When != "" {
			return sid(st.Steps[0].Key) + "_when"
		}
		return sid(st.Steps[0].Key)
	}

	var resolutions []store.LCStage
	x += D
	for _, st := range l.Stages {
		switch st.Kind {
		case "primary":
			stageEntry[st.Key] = entry(st)
			cur, nx, ids := emit(st, Y, x, prev)
			prev, x = cur, nx
			model.Stages = append(model.Stages, store.Stage{Key: st.Key, Name: st.Name, Kind: "primary", Steps: ids, SLA: st.SLA, Entry: stageEntry[st.Key], StageLook: st.StageLook})
		case "alternate":
			stageEntry[st.Key] = entry(st)
			cur, ex, ids := emit(st, altY, D*2, "")
			endID := sid(st.Key) + "_end"
			if stageEntry[st.Key] == "" { // a stage without steps just ends the case there
				stageEntry[st.Key] = endID
			}
			nodes = append(nodes, node{id: endID, tag: "endEvent", name: st.Name, x: ex, y: altY + 22, w: 36, h: 36})
			link(cur, endID)
			ids = append(ids, endID) // ending here leaves the case in this stage
			model.Stages = append(model.Stages, store.Stage{Key: st.Key, Name: st.Name, Kind: "alternate", Steps: ids, SLA: st.SLA, Entry: stageEntry[st.Key], StageLook: st.StageLook})
			altY += 200 + deep(st)
		case "resolution":
			resolutions = append(resolutions, st)
		}
	}
	// resolution: the end of the main line (+ reject end)
	endIDs := []string{"end"}
	endName := "Resolved"
	if len(resolutions) > 0 {
		endName = resolutions[0].Name
	}
	nodes = append(nodes, node{id: "end", tag: "endEvent", name: endName, x: x, y: Y + 22, w: 36, h: 36})
	link(prev, "end")
	for _, rj := range pendingRejects {
		dst := rj.target
		switch {
		case dst == "end":
			dst = "rejected_end"
			if !contains(endIDs, dst) {
				nodes = append(nodes, node{id: dst, tag: "endEvent", name: "Rejected", x: x, y: Y + 140 + down, w: 36, h: 36})
				endIDs = append(endIDs, dst)
			}
		case stageEntry[dst] != "":
			dst = stageEntry[dst]
		case stepID[dst] != "":
			dst = stepID[dst]
		}
		flows = append(flows, flow{rj.gw + "_no", rj.gw, dst, rj.cond})
	}
	if len(resolutions) > 0 {
		st := resolutions[0]
		res := store.Stage{Key: st.Key, Name: st.Name, Kind: "resolution", Steps: endIDs, StageLook: st.StageLook}
		model.Stages = append(model.Stages, res)
	}
	// XML
	var b strings.Builder
	pid := sid(processKey)
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI" xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" xmlns:di="http://www.omg.org/spec/DD/20100524/DI" xmlns:cm="http://enterprisex.io/schema/cm/1.0" id="defs_%s" targetNamespace="http://enterprisex.io/cm/generated">
  <process id="%s" name="%s" isExecutable="true">
`, pid, pid, esc(name))
	for _, n := range nodes {
		fmt.Fprintf(&b, "    <%s id=\"%s\" name=\"%s\"%s>%s</%s>\n", n.tag, n.id, esc(n.name), n.attrs, n.inner, n.tag)
	}
	for _, f := range flows {
		if f.src == "" || f.dst == "" {
			continue
		}
		if f.cond != "" {
			fmt.Fprintf(&b, "    <sequenceFlow id=\"%s\" sourceRef=\"%s\" targetRef=\"%s\"><conditionExpression>%s</conditionExpression></sequenceFlow>\n", f.id, f.src, f.dst, esc(f.cond))
		} else {
			fmt.Fprintf(&b, "    <sequenceFlow id=\"%s\" sourceRef=\"%s\" targetRef=\"%s\"/>\n", f.id, f.src, f.dst)
		}
	}
	fmt.Fprintf(&b, "  </process>\n  <bpmndi:BPMNDiagram id=\"dia\"><bpmndi:BPMNPlane id=\"plane\" bpmnElement=\"%s\">\n", pid)
	pos := map[string]node{}
	for _, n := range nodes {
		pos[n.id] = n
		marker := ""
		if n.tag == "exclusiveGateway" {
			marker = ` isMarkerVisible="true"`
		}
		fmt.Fprintf(&b, "    <bpmndi:BPMNShape id=\"%s_di\" bpmnElement=\"%s\"%s><dc:Bounds x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\"/></bpmndi:BPMNShape>\n", n.id, n.id, marker, n.x, n.y, n.w, n.h)
	}
	for _, f := range flows {
		s, d := pos[f.src], pos[f.dst]
		if f.src == "" || f.dst == "" {
			continue
		}
		var pts [][2]int
		if d.x > s.x+s.w-1 {
			a, z := [2]int{s.x + s.w, s.y + s.h/2}, [2]int{d.x, d.y + d.h/2}
			if a[1] == z[1] {
				pts = [][2]int{a, z}
			} else {
				m := (a[0] + z[0]) / 2
				pts = [][2]int{a, {m, a[1]}, {m, z[1]}, z}
			}
		} else {
			a, z := [2]int{s.x + s.w/2, s.y + s.h}, [2]int{d.x + d.w/2, d.y + d.h}
			low := max(s.y+s.h, d.y+d.h) + 40
			pts = [][2]int{a, {a[0], low}, {z[0], low}, z}
		}
		fmt.Fprintf(&b, "    <bpmndi:BPMNEdge id=\"%s_di\" bpmnElement=\"%s\">", f.id, f.id)
		for _, p := range pts {
			fmt.Fprintf(&b, "<di:waypoint x=\"%d\" y=\"%d\"/>", p[0], p[1])
		}
		b.WriteString("</bpmndi:BPMNEdge>\n")
	}
	b.WriteString("  </bpmndi:BPMNPlane></bpmndi:BPMNDiagram>\n</definitions>\n")
	return b.String(), model, stepBindings(l), nil
}

// SaveLifecycle stores the lifecycle of a draft and regenerates its BPMN,
// stage mapping and step screens. Data, rules, actions, decisions and
// connectors already in the model are kept.
func (s *Service) SaveLifecycle(ctx context.Context, by Actor, vid string, l *Lifecycle) (*store.Version, []string, error) {
	if !by.Has(RoleDesigner) {
		return nil, nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return nil, nil, err
	}
	if v.Status != store.Draft {
		return nil, nil, conflict("version %d is %s; clone it to change the lifecycle", v.No, v.Status)
	}
	if v.Model != nil && v.Model.Lifecycle != nil && v.Model.Lifecycle.Detached {
		return nil, nil, conflict("the flow was edited in developer mode; the lifecycle no longer generates it")
	}
	// a flow drawn as a diagram has steps the stages know nothing about:
	// generating a flow from them would throw the drawing away
	if v.Model == nil || v.Model.Lifecycle == nil {
		if old, _, err := s.Process(ctx, vid); err == nil && countSteps(old) > 0 {
			return nil, nil, conflict("this flow was drawn as a diagram; change it in the flow editor. Stages would replace all of its steps")
		}
	}
	pd, err := s.S.GetProcess(ctx, v.ProcessKey)
	if err != nil {
		return nil, nil, err
	}
	xml, gen, binds, err := GenerateBPMN(v.ProcessKey, pd.Name, l)
	if err != nil {
		return nil, nil, err
	}
	p, warn, err := ValidateBPMN(xml)
	if err != nil {
		return nil, nil, fmt.Errorf("generated flow is invalid: %w", err)
	}
	m := &CaseModel{}
	var was *Lifecycle
	if v.Model != nil {
		cp := *v.Model
		m, was = &cp, v.Model.Lifecycle
	}
	m.Stages = gen.Stages
	m.Lifecycle = l
	// messages and amounts of the steps may speak of any question of the forms
	keys := s.formsInOrder(ctx, vid)
	for _, b := range binds {
		if b.FormKey != "" && !contains(keys, b.FormKey) {
			keys = append(keys, b.FormKey)
		}
	}
	m.Data = withQuestions(m.Data, s.questions(ctx, vid, keys), false)
	m.Letters = lettersOfSteps(m.Letters, p)
	// checked before anything is written: a refused change leaves the flow as it was
	if err := ValidateModel(m, p); err != nil {
		return nil, nil, err
	}
	v.BPMN, v.Checksum, v.Model = xml, checksum(xml), m
	old, err := s.S.GetBindings(ctx, vid)
	if err != nil {
		return nil, nil, err
	}
	merged := mergeBindings(old, stepBindings(was), binds, p)
	for _, b := range merged {
		if b.Confirm && b.UI == engine.UIExternal {
			return nil, nil, externalConfirm(b.NodeID)
		}
	}
	if err := s.record(ctx, by, "lifecycle.save", "version", vid, map[string]any{"stages": len(l.Stages)}, func(ctx context.Context) error {
		if err := s.S.PutVersion(ctx, v); err != nil {
			return err
		}
		return s.S.PutBindings(ctx, vid, merged)
	}); err != nil {
		return nil, nil, err
	}
	return v, warn, nil
}

// countSteps is the number of steps that do something in a flow (a new, empty
// flow has none).
func countSteps(p *bpmn.Process) int {
	n := 0
	for _, x := range p.Nodes {
		if k := strings.ToLower(string(x.Type)); strings.HasSuffix(k, "task") || k == "subprocess" || k == "callactivity" {
			n++
		}
	}
	return n
}

// mergeBindings keeps what was set on Screens & routing (role, form, routing,
// SLA, escalation) for steps that still exist. What changed on the stages
// since the last time (was) wins, also when it was cleared; what did not
// change there leaves a choice made on Screens & routing alone.
func mergeBindings(old, was, gen []store.Binding, p *bpmn.Process) []store.Binding {
	byNode := map[string]store.Binding{}
	var order []string
	for _, b := range old {
		if p != nil && p.Nodes[b.NodeID] == nil {
			continue
		}
		byNode[b.NodeID] = b
		order = append(order, b.NodeID)
	}
	before, now, fresh := map[string]store.Binding{}, map[string]store.Binding{}, map[string]bool{}
	for _, b := range was {
		before[b.NodeID] = b
	}
	for _, g := range gen {
		now[g.NodeID] = g
		if _, ok := byNode[g.NodeID]; !ok && (g.UI != "" || g.Route != nil || g.Confirm) {
			fresh[g.NodeID] = true
			byNode[g.NodeID] = store.Binding{NodeID: g.NodeID, UI: engine.UIForm}
			order = append(order, g.NodeID)
		}
	}
	pick := func(set, was, has string) string {
		switch {
		case set == "" && has == was:
			return ""
		case set == was && has != "":
			return has
		}
		return firstNonEmpty(set, has)
	}
	out := make([]store.Binding, 0, len(order))
	for _, k := range order {
		b, w, g := byNode[k], before[k], now[k]
		b.FormKey = pick(g.FormKey, w.FormKey, b.FormKey)
		b.ScreenKey = pick(g.ScreenKey, w.ScreenKey, b.ScreenKey)
		b.URL = pick(g.URL, w.URL, b.URL)
		b.Role = pick(g.Role, w.Role, b.Role)
		b.SLA = pick(g.SLA, w.SLA, b.SLA)
		screen := g.UI != w.UI || g.FormKey != w.FormKey || g.ScreenKey != w.ScreenKey || g.URL != w.URL
		if g.UI != "" && (screen || b.UI == "") {
			b.UI = g.UI
		} else if b.UI == engine.UIExternal && b.URL == "" && w.URL != "" {
			b.UI = engine.UIForm
		}
		if g.Confirm != w.Confirm || fresh[k] {
			b.Confirm = g.Confirm
		}
		b.Route = mergeNotSame(b.Route, notSame(w.Route), notSame(g.Route))
		out = append(out, b)
	}
	return out
}

func notSame(r *store.Routing) []string {
	if r == nil {
		return nil
	}
	return r.NotSame
}

// mergeNotSame changes only who may not do the step; the rest of the routing stays.
func mergeNotSame(r *store.Routing, was, set []string) *store.Routing {
	if slices.Equal(set, was) && (r != nil || len(set) == 0) { // nothing changed on the stages
		return r
	}
	if len(set) == 0 && !slices.Equal(notSame(r), was) { // somebody chose otherwise on Screens & routing
		return r
	}
	n := store.Routing{}
	if r != nil {
		n = *r
	}
	n.NotSame = set
	return &n
}
