package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func (s *Service) CreateProcess(ctx context.Context, by Actor, p store.ProcessDef) (*store.ProcessDef, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	p.Key = strings.ToLower(strings.TrimSpace(p.Key))
	if p.Key == "" || p.Name == "" {
		return nil, invalid("key and name are required")
	}
	if _, err := s.S.GetProcess(ctx, p.Key); err == nil {
		return nil, conflict("case type %q exists", p.Key)
	}
	if p.NumberPrefix == "" {
		p.NumberPrefix = DefaultNumberPrefix(p.Name, p.Key)
	}
	pre, err := cleanNumberPrefix(p.NumberPrefix)
	if err != nil {
		return nil, err
	}
	p.NumberPrefix = pre
	if !flowTypes[p.FlowType] {
		return nil, invalid("flow type must be stages, diagram or simple")
	}
	p.ID, p.CreatedAt = id.New(), s.Now()
	return &p, s.record(ctx, by, "process.create", "process", p.Key, nil, func(ctx context.Context) error { return s.S.PutProcess(ctx, &p) })
}

// UpdateProcess changes the name, description and case-number prefix of a
// case type. The key never changes.
func (s *Service) UpdateProcess(ctx context.Context, by Actor, key string, in store.ProcessDef) (*store.ProcessDef, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	p, err := s.S.GetProcess(ctx, key)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) != "" {
		p.Name = strings.TrimSpace(in.Name)
	}
	if in.Description != "" {
		p.Description = in.Description
	}
	if in.FlowType != "" {
		if !flowTypes[in.FlowType] {
			return nil, invalid("flow type must be stages, diagram or simple")
		}
		p.FlowType = in.FlowType
	}
	if in.NumberPrefix != "" {
		pre, err := cleanNumberPrefix(in.NumberPrefix)
		if err != nil {
			return nil, err
		}
		p.NumberPrefix = pre
	}
	return p, s.record(ctx, by, "process.update", "process", p.Key, nil, func(ctx context.Context) error { return s.S.PutProcess(ctx, p) })
}

var flowTypes = map[string]bool{"": true, "stages": true, "diagram": true, "simple": true}

var prefixRe = regexp.MustCompile(`^[A-Z0-9]{1,12}$`)

func cleanNumberPrefix(v string) (string, error) {
	v = strings.ToUpper(strings.TrimSpace(v))
	if !prefixRe.MatchString(v) {
		return "", invalid("case number prefix must be 1-12 letters or digits")
	}
	return v, nil
}

// DefaultNumberPrefix is the first word of the name (or key), upper-cased:
// "Leave request" gives LEAVE.
func DefaultNumberPrefix(name, key string) string {
	for _, src := range []string{name, key} {
		w := strings.FieldsFunc(strings.ToUpper(src), func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') })
		if len(w) > 0 {
			if len(w[0]) > 12 {
				return w[0][:12]
			}
			return w[0]
		}
	}
	return "CASE"
}

// caseNumber allocates the next number of a case type. Test runs count on
// their own sequence so they never use up real case numbers.
func (s *Service) caseNumber(ctx context.Context, processKey string, year int, test bool) (string, int, error) {
	prefix := strings.ToUpper(processKey)
	if p, err := s.S.GetProcess(ctx, processKey); err == nil && p.NumberPrefix != "" {
		prefix = p.NumberPrefix
	}
	if part := s.pinned(ctx, engine.AppOf(ctx), processKey); part != nil && part.Prefix != "" {
		prefix = part.Prefix
	}
	seq := fmt.Sprintf("%s-%d", processKey, year)
	if test {
		seq, prefix = "test:"+seq, "TEST-"+prefix
	}
	// two case types can end up with the same prefix; a number is given once
	for {
		n, err := s.S.NextCaseNumber(ctx, seq)
		if err != nil {
			return "", 0, err
		}
		no := fmt.Sprintf("%s-%d-%05d", prefix, year, n)
		if cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: no, Limit: 1}); err != nil {
			return "", 0, err
		} else if len(cs) == 0 {
			return no, n, nil
		}
	}
}

// ValidateBPMN parses xml and returns the process plus non-blocking warnings.
func ValidateBPMN(xml string) (*bpmn.Process, []string, error) {
	ps, err := bpmn.ParseString(xml)
	if err != nil {
		return nil, nil, invalid("%v", err)
	}
	var warn []string
	if len(ps) > 1 {
		warn = append(warn, fmt.Sprintf("%d processes found; only %q is executed", len(ps), ps[0].ID))
	}
	for _, n := range ps[0].Unsupported() {
		warn = append(warn, fmt.Sprintf("%s %s (%s %s) is stored but not executable yet", n.ID, n.Name, n.Type, n.Event))
	}
	sort.Strings(warn)
	return ps[0], warn, nil
}

func (s *Service) CreateDraft(ctx context.Context, by Actor, key, xml, note string, fy int) (*store.Version, []string, error) {
	if !by.Has(RoleDesigner) {
		return nil, nil, ErrForbidden
	}
	if _, err := s.S.GetProcess(ctx, key); err != nil {
		return nil, nil, err
	}
	_, warn, err := ValidateBPMN(xml)
	if err != nil {
		return nil, nil, err
	}
	vs, err := s.S.ListVersions(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	no := 1
	if len(vs) > 0 {
		no = vs[0].No + 1
	}
	v := &store.Version{ID: id.New(), ProcessKey: key, No: no, Status: store.Draft, FiscalYear: fy,
		BPMN: xml, Checksum: checksum(xml), Note: note, CreatedBy: by.ID, CreatedAt: s.Now()}
	return v, warn, s.record(ctx, by, "version.create", "version", v.ID, map[string]any{"no": no}, func(ctx context.Context) error { return s.S.PutVersion(ctx, v) })
}

func (s *Service) UpdateDraft(ctx context.Context, by Actor, vid, xml string, fy int, note string) (*store.Version, []string, error) {
	if !by.Has(RoleDesigner) {
		return nil, nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return nil, nil, err
	}
	if v.Status != store.Draft {
		return nil, nil, conflict("version %d is %s; clone it to make changes", v.No, v.Status)
	}
	var warn []string
	if xml != "" {
		if _, warn, err = ValidateBPMN(xml); err != nil {
			return nil, nil, err
		}
		v.BPMN, v.Checksum = xml, checksum(xml)
		if v.Model != nil && v.Model.Lifecycle != nil && !v.Model.Lifecycle.Detached {
			// hand-edited BPMN: the lifecycle must no longer regenerate it
			m := *v.Model
			lc := *m.Lifecycle
			lc.Detached = true
			m.Lifecycle = &lc
			v.Model = &m
		}
	}
	if fy != 0 {
		v.FiscalYear = fy
	}
	if note != "" {
		v.Note = note
	}
	return v, warn, s.record(ctx, by, "version.update", "version", v.ID, nil, func(ctx context.Context) error { return s.S.PutVersion(ctx, v) })
}

// Clone copies a version (and its screen bindings) into a new draft, e.g.
// to prepare next fiscal year's flow from this year's.
func (s *Service) Clone(ctx context.Context, by Actor, vid string, fy int) (*store.Version, error) {
	src, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return nil, err
	}
	if fy == 0 {
		fy = src.FiscalYear // a revision of the same year unless a new year is given
	}
	var v *store.Version
	err = s.S.Tx(ctx, func(ctx context.Context) error { // the copy is whole or not there
		var err error
		if v, _, err = s.CreateDraft(ctx, by, src.ProcessKey, src.BPMN, fmt.Sprintf("cloned from v%d", src.No), fy); err != nil {
			return err
		}
		v.ClonedFrom, v.Model = src.ID, src.Model
		if err := s.S.PutVersion(ctx, v); err != nil {
			return err
		}
		b, err := s.S.GetBindings(ctx, src.ID)
		if err != nil {
			return err
		}
		for i := range b {
			b[i].VersionID = v.ID
		}
		return s.S.PutBindings(ctx, v.ID, b)
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

// Transition moves a version through its life cycle:
// draft -submit-> in_review -approve-> approved -publish-> published -deprecate-> deprecated -archive-> archived
// in_review -reject-> draft. Approval is maker-checker: the approver must
// not be the author.
func (s *Service) Transition(ctx context.Context, by Actor, vid, action string) (*store.Version, error) {
	var out *store.Version
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		v, err := s.S.GetVersion(ctx, vid)
		if err != nil {
			return err
		}
		need := func(st store.VersionStatus, role string) error {
			if v.Status != st {
				return conflict("cannot %s a %s version", action, v.Status)
			}
			if !by.Has(role) {
				return ErrForbidden
			}
			return nil
		}
		switch action {
		case "submit":
			if err := need(store.Draft, RoleDesigner); err != nil {
				return err
			}
			// what publishing would refuse is told to the author now, not to
			// the approver at the end
			if err := s.checkRunnable(ctx, v); err != nil {
				return err
			}
			v.Status = store.InReview
		case "reject":
			if err := need(store.InReview, RoleApprover); err != nil {
				return err
			}
			v.Status = store.Draft
		case "approve":
			if err := need(store.InReview, RoleApprover); err != nil {
				return err
			}
			if v.CreatedBy == by.ID && !by.Has(RoleAdmin) && !s.soloPublish(ctx) {
				return fmt.Errorf("%w: maker-checker: author cannot approve own version", ErrForbidden)
			}
			v.Status, v.ApprovedBy = store.Approved, by.ID
		case "publish":
			if err := need(store.Approved, RoleApprover); err != nil {
				return err
			}
			if err := s.checkRunnable(ctx, v); err != nil {
				return err
			}
			vs, err := s.S.ListVersions(ctx, v.ProcessKey)
			if err != nil {
				return err
			}
			for _, o := range vs {
				// a version without a fiscal year replaces every published version
				if o.ID != v.ID && o.Status == store.Published && (o.FiscalYear == v.FiscalYear || v.FiscalYear == 0) {
					o.Status = store.Deprecated // running cases keep using it
					if err := s.S.PutVersion(ctx, o); err != nil {
						return err
					}
				}
			}
			p, _, err := ValidateBPMN(v.BPMN)
			if err != nil {
				return err
			}
			if err := s.keepForms(ctx, v, p); err != nil {
				return err
			}
			now := s.Now()
			v.Status, v.PublishedAt = store.Published, &now
		case "deprecate":
			if err := need(store.Published, RoleApprover); err != nil {
				return err
			}
			v.Status = store.Deprecated
		case "archive":
			if err := need(store.Deprecated, RoleAdmin); err != nil {
				return err
			}
			cs, err := s.S.ListCases(ctx, "", v.ID, 0)
			if err != nil {
				return err
			}
			for _, c := range cs {
				if c.Instance != nil && c.Instance.Status == engine.Running {
					return conflict("version still has running cases; migrate them first")
				}
			}
			if u, err := s.VersionUses(ctx, v.ID); err != nil {
				return err
			} else if len(u) > 0 {
				return conflict("the app %q uses this version", u[0].App)
			}
			v.Status = store.Archived
		default:
			return invalid("unknown action %q", action)
		}
		if err := s.audit(ctx, by, "version."+action, "version", v.ID, map[string]any{"no": v.No, "status": v.Status}); err != nil {
			return err
		}
		out = v
		return s.S.PutVersion(ctx, v)
	})
	return out, err
}

// ---------------------------------------------------------------- bindings

// StepInfo is one row of the screen-mapping table for a version.
type StepInfo struct {
	NodeID  string        `json:"nodeId"`
	Name    string        `json:"name"`
	Type    string        `json:"type"`
	Lane    string        `json:"lane,omitempty"`
	Human   bool          `json:"human"`
	Role    string        `json:"role,omitempty"` // written in the flow; used when nothing is set here
	SLA     string        `json:"sla,omitempty"`
	Group   *engine.Panel `json:"group,omitempty"` // answered by several people: they are named in the flow
	Binding store.Binding `json:"binding"`
}

func (s *Service) Steps(ctx context.Context, vid string) ([]StepInfo, error) {
	p, _, err := s.Process(ctx, vid)
	if err != nil {
		return nil, err
	}
	b, err := s.S.GetBindings(ctx, vid)
	if err != nil {
		return nil, err
	}
	bm := map[string]store.Binding{}
	for _, x := range b {
		bm[x.NodeID] = x
	}
	var out []StepInfo
	for _, n := range p.Nodes {
		if !bpmn.IsActivity(n.Type) {
			continue
		}
		human := n.Type == bpmn.UserTask || n.Type == bpmn.ManualTask || n.Type == bpmn.Task
		si := StepInfo{NodeID: n.ID, Name: n.Name, Type: string(n.Type), Human: human, Role: n.Ext["role"], SLA: n.Ext["sla"], Binding: bm[n.ID]}
		si.Group, _ = engine.PanelOf(n)
		if l := p.LaneOf(n.ID); l != nil {
			si.Lane = l.Name
		}
		if si.Binding.NodeID == "" {
			si.Binding = store.Binding{VersionID: vid, NodeID: n.ID, UI: engine.UIMode(firstNonEmpty(n.Ext["ui"], "form")),
				FormKey: n.Ext["form"], URL: n.Ext["url"], Role: n.Ext["role"], SLA: n.Ext["sla"]}
			if !human {
				si.Binding.UI = engine.UINone
			}
		}
		out = append(out, si)
	}
	order := flowOrder(p)
	sort.Slice(out, func(i, j int) bool {
		if a, b := order[out[i].NodeID], order[out[j].NodeID]; a != b {
			return a < b
		}
		return out[i].NodeID < out[j].NodeID
	})
	return out, nil
}

// PutBindings saves screen mappings. Allowed on drafts; on published
// versions only role / SLA / toggle (hot changes) may change.
func (s *Service) PutBindings(ctx context.Context, by Actor, vid string, in []store.Binding) error {
	if !by.Has(RoleDesigner) {
		return ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return err
	}
	p, _, err := s.Process(ctx, vid)
	if err != nil {
		return err
	}
	if v.Status != store.Draft {
		old, err := s.S.GetBindings(ctx, vid)
		if err != nil {
			return err
		}
		om := map[string]store.Binding{}
		for _, o := range old {
			om[o.NodeID] = o
		}
		for _, b := range in {
			o := om[b.NodeID]
			if o.NodeID != "" && (o.UI != b.UI || o.FormKey != b.FormKey || o.ScreenKey != b.ScreenKey || o.URL != b.URL) {
				return conflict("version %d is %s: only role, SLA and step toggle can change; clone to remap screens", v.No, v.Status)
			}
			if o.Confirm && !b.Confirm {
				return conflict("version %d is %s: that people confirm who they are cannot be taken away", v.No, v.Status)
			}
			delete(om, b.NodeID)
		}
		for _, o := range old { // a step nobody spoke of stays as it is
			if _, left := om[o.NodeID]; left {
				in = append(in, o)
			}
		}
	}
	if v.Status != store.Draft {
		if err := s.pinnedSteps(ctx, v, in); err != nil {
			return err
		}
	}
	for i := range in {
		in[i].VersionID = vid
		if p.Nodes[in[i].NodeID] == nil {
			return invalid("unknown step %s", in[i].NodeID)
		}
		if in[i].Confirm && in[i].UI == engine.UIExternal {
			return externalConfirm(in[i].NodeID)
		}
		if in[i].SLA != "" {
			if _, err := engine.ParseDuration(in[i].SLA); err != nil {
				return invalid("step %s: %v", in[i].NodeID, err)
			}
		}
	}
	return s.record(ctx, by, "bindings.update", "version", vid, map[string]any{"count": len(in)}, func(ctx context.Context) error { return s.S.PutBindings(ctx, vid, in) })
}

func externalConfirm(node string) error {
	return invalid("step %s: another system cannot confirm who somebody is; use a form", node)
}

// pinnedSteps refuses to change who does a step of a version that an app uses
// or waits to use: that was approved with the app.
func (s *Service) pinnedSteps(ctx context.Context, v *store.Version, in []store.Binding) error {
	old, err := s.S.GetBindings(ctx, v.ID)
	if err != nil {
		return err
	}
	om := map[string]store.Binding{}
	for _, o := range old {
		om[o.NodeID] = o
	}
	changed := slices.ContainsFunc(in, func(b store.Binding) bool {
		o := om[b.NodeID]
		x, _ := json.Marshal(b.Route)
		y, _ := json.Marshal(o.Route)
		return o.Role != b.Role || string(x) != string(y)
	})
	if !changed {
		return nil
	}
	app := ""
	for key, la := range s.liveApps(ctx) {
		if p := la.parts[v.ProcessKey]; p != nil && p.VersionID == v.ID {
			app = key
		}
	}
	if app == "" {
		rs, err := s.waitingFor(ctx, v.ID, nil)
		if err != nil {
			return err
		}
		if len(rs) == 0 {
			return nil
		}
		app = rs[0].App
	}
	return conflict("version %d is used by the app %s: change who does a step in a new version", v.No, app)
}

// ---------------------------------------------------------------- diff

type NodeChange struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Fields []string `json:"fields,omitempty"`
}

type Diff struct {
	From    string       `json:"from"`
	To      string       `json:"to"`
	Added   []NodeChange `json:"added"`
	Removed []NodeChange `json:"removed"`
	Changed []NodeChange `json:"changed"`
}

func (s *Service) Diff(ctx context.Context, fromID, toID string) (*Diff, error) {
	a, _, err := s.Process(ctx, fromID)
	if err != nil {
		return nil, err
	}
	b, _, err := s.Process(ctx, toID)
	if err != nil {
		return nil, err
	}
	return DiffProcesses(fromID, toID, a, b), nil
}

func DiffProcesses(fromID, toID string, a, b *bpmn.Process) *Diff {
	d := &Diff{From: fromID, To: toID, Added: []NodeChange{}, Removed: []NodeChange{}, Changed: []NodeChange{}}
	targets := func(p *bpmn.Process, n *bpmn.Node) string {
		var t []string
		for _, f := range n.Outgoing {
			t = append(t, p.Flows[f].Target)
		}
		sort.Strings(t)
		return strings.Join(t, ",")
	}
	for id, n := range a.Nodes {
		m, ok := b.Nodes[id]
		if !ok {
			d.Removed = append(d.Removed, NodeChange{ID: id, Name: n.Name, Type: string(n.Type)})
			continue
		}
		var f []string
		if n.Name != m.Name {
			f = append(f, "name")
		}
		if n.Type != m.Type || n.Event != m.Event {
			f = append(f, "type")
		}
		if targets(a, n) != targets(b, m) {
			f = append(f, "flow")
		}
		if fmt.Sprint(n.Ext) != fmt.Sprint(m.Ext) {
			f = append(f, "settings")
		}
		if len(f) > 0 {
			d.Changed = append(d.Changed, NodeChange{ID: id, Name: m.Name, Type: string(m.Type), Fields: f})
		}
	}
	for id, n := range b.Nodes {
		if _, ok := a.Nodes[id]; !ok {
			d.Added = append(d.Added, NodeChange{ID: id, Name: n.Name, Type: string(n.Type)})
		}
	}
	for _, l := range [][]NodeChange{d.Added, d.Removed, d.Changed} {
		sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	}
	return d
}
