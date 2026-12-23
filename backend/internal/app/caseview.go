package app

import (
	"context"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// defaultTitle names a case opened without a title: case type and date.
func defaultTitle(ctx context.Context, s *Service, processKey string, now time.Time) string {
	name := processKey
	if p, err := s.S.GetProcess(ctx, processKey); err == nil && p.Name != "" {
		name = p.Name
	}
	return name + " " + now.Format("2006-01-02")
}

// stageDue is the deadline of the stage a step belongs to, if that stage has one.
func (s *Service) stageDue(ctx context.Context, c *store.Case, node string, now time.Time) *time.Time {
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil || v.Model == nil {
		return nil
	}
	for _, st := range v.Model.Stages {
		if st.SLA == "" || !contains(st.Steps, node) {
			continue
		}
		d, err := engine.ParseDuration(st.SLA)
		if err != nil {
			return nil
		}
		start := now
		if st.Key == c.Stage {
			for i := len(c.StageHistory) - 1; i >= 0; i-- {
				if h := c.StageHistory[i]; h.Stage == st.Key && h.Left == nil {
					start = h.At
					break
				}
			}
		}
		due := start.Add(d)
		return &due
	}
	return nil
}

// notifyQueue tells the members of a role or queue that work is waiting for them.
func (s *Service) notifyQueue(ctx context.Context, w *store.Work, c *store.Case) {
	role := w.Role
	if w.Queue != "" || strings.HasPrefix(role, queuePrefix) {
		role = ""
	}
	if w.Queue == "" && role == "" {
		return
	}
	for _, u := range s.candidates(ctx, w, c, w.Queue, role, "") {
		s.notify(ctx, u.ID, "queue", w.CaseNumber+" · "+w.Name, workLink(w))
	}
}

// systemVars are set by the platform on every case and are not case data.
var systemVars = engine.SystemVars

// CaseFields describes a case's data for display: the case model's fields, or,
// for a case type without a data model, the fields of the forms its steps use.
func (s *Service) CaseFields(ctx context.Context, v *store.Version) []store.DataField {
	if v == nil {
		return nil
	}
	if v.Model != nil && len(v.Model.Data) > 0 {
		return v.Model.Data
	}
	var keys []string
	if p, _, err := s.Process(ctx, v.ID); err == nil {
		for _, n := range p.Nodes {
			if k := n.Ext["form"]; k != "" {
				keys = append(keys, k)
			}
		}
	}
	if bs, err := s.S.GetBindings(ctx, v.ID); err == nil {
		for _, b := range bs {
			if b.FormKey != "" {
				keys = append(keys, b.FormKey)
			}
		}
	}
	seen := map[string]bool{}
	var out []store.DataField
	done := map[string]bool{}
	for _, k := range keys {
		if done[k] {
			continue
		}
		done[k] = true
		f, err := s.FormOf(ctx, v.ID, k)
		if err != nil {
			continue
		}
		for _, fd := range formFieldDefs(f) {
			if !seen[fd.Key] && !systemVars[fd.Key] {
				seen[fd.Key] = true
				out = append(out, fd)
			}
		}
	}
	return out
}

func formFieldDefs(f *store.Form) []store.DataField {
	raw, _ := f.Schema["fields"].([]any)
	var out []store.DataField
	for _, x := range raw {
		m, _ := x.(map[string]any)
		key, _ := m["key"].(string)
		typ, _ := m["type"].(string)
		if key == "" || typ == "display" || typ == "section" {
			continue
		}
		label, _ := m["label"].(string)
		if label == "" {
			label = key
		}
		fd := store.DataField{Key: key, Label: label, Type: typ}
		if cols, ok := m["columns"].([]any); ok {
			fd.Columns = formFieldDefs(&store.Form{Schema: map[string]any{"fields": cols}})
		}
		fd.Total, _ = m["total"].(bool)
		if opts, ok := m["options"].([]any); ok {
			for _, o := range opts {
				switch ov := o.(type) {
				case string:
					fd.Options = append(fd.Options, store.Option{Value: ov, Label: ov})
				case map[string]any:
					val, _ := ov["value"].(string)
					lab, _ := ov["label"].(string)
					fd.Options = append(fd.Options, store.Option{Value: val, Label: firstNonEmpty(lab, val)})
				}
			}
		}
		out = append(out, fd)
	}
	return out
}

// People maps user ids to display names (ids without a profile are left out).
func (s *Service) People(ctx context.Context, ids ...string) map[string]string {
	out := map[string]string{}
	for _, id := range ids {
		if id == "" || out[id] != "" || SystemID(id) {
			continue
		}
		if strings.HasPrefix(id, webPrefix) {
			out[id] = map[bool]string{true: "Sent in on the web", false: "ผู้ยื่นทางเว็บไซต์"}[langOf(ctx) == "en"]
			continue
		}
		if x := s.svcName(ctx, id); x != "" {
			out[id] = x
		} else if u, err := s.S.GetUser(ctx, id); err == nil && u.Name != "" {
			out[id] = u.Name
		}
	}
	return out
}
