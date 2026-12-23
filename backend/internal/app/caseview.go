package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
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

// CaseFields describes a case's data for display: the case data of its
// version, then the questions of its forms that are not in it. Versions
// published before every question became case data (formdata.go) say less than
// their cases hold; they stay as published, so the rest is added in reading.
// What is in the case data wins, above all what somebody defined by hand.
func (s *Service) CaseFields(ctx context.Context, v *store.Version) []store.DataField {
	if v == nil {
		return nil
	}
	if v.Model == nil || len(v.Model.Data) == 0 {
		return slices.Clone(s.askedIn(ctx, v, false))
	}
	out := slices.Clone(v.Model.Data)
	for _, d := range s.askedIn(ctx, v, true) {
		if !slices.ContainsFunc(v.Model.Data, func(x store.DataField) bool { return x.Key == d.Key }) {
			out = append(out, d)
		}
	}
	return out
}

// askedIn are the questions of the forms of a version: as kinds of case data,
// or as the forms have them, for a version without any case data.
func (s *Service) askedIn(ctx context.Context, v *store.Version, data bool) []store.DataField {
	k := s.tkey(ctx, v.ID) + v.Checksum + map[bool]string{true: " data"}[data]
	s.lists.mu.Lock()
	out, ok := s.lists.asked[k]
	s.lists.mu.Unlock()
	if ok {
		return out
	}
	forms := s.formsInOrder(ctx, v.ID)
	if out = []store.DataField{}; data {
		out = append(out, s.questions(ctx, v.ID, forms)...)
	} else {
		seen := map[string]bool{}
		for _, key := range forms {
			f, err := s.FormOf(ctx, v.ID, key)
			if err != nil {
				continue
			}
			for _, d := range formFieldDefs(f) {
				if !seen[d.Key] && !systemVars[d.Key] {
					seen[d.Key] = true
					out = append(out, d)
				}
			}
		}
	}
	for i := range out {
		out[i].Columns, out[i].Options = slices.Clip(out[i].Columns), slices.Clip(out[i].Options)
	}
	// published, with copies of its forms: it does not change any more
	kept := v.Status == store.Published || v.Status == store.Deprecated || v.Status == store.Archived
	if kept && !slices.ContainsFunc(forms, func(k string) bool { return v.FormRevs[k] == 0 }) {
		s.lists.mu.Lock()
		if s.lists.asked == nil || len(s.lists.asked) > 2000 {
			s.lists.asked = map[string][]store.DataField{}
		}
		s.lists.asked[k] = out
		s.lists.mu.Unlock()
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
		if key == "" || typ == "display" || shownOnly(m) {
			continue
		}
		label, _ := m["label"].(string)
		if label == "" {
			label = key
		}
		if typ == "score" { // a table of answers, the sum and the result
			cols := make([]any, len(scoreColumns))
			for i, c := range scoreColumns {
				cols[i] = c
			}
			out = append(out, store.DataField{Key: key, Label: label, Type: "table", RowNo: true, Columns: formFieldDefs(&store.Form{Schema: map[string]any{"fields": cols}})},
				store.DataField{Key: key + scoreSum, Label: label + ": คะแนนรวม", Type: "number"}, store.DataField{Key: key + scorePassed, Label: label + ": ผ่านเกณฑ์", Type: "checkbox"})
			continue
		}
		fd := store.DataField{Key: key, Label: label, Type: typ}
		if cols, ok := m["columns"].([]any); ok {
			fd.Columns = formFieldDefs(&store.Form{Schema: map[string]any{"fields": cols}})
		}
		fd.RowNo, _ = m["rowNo"].(bool)
		fd.GroupBy, _ = m["groupBy"].(string)
		fd.Total, _ = m["total"].(bool)
		if n, ok := decimalsOf(m); ok {
			fd.Decimals = &n
		}
		fd.Unit, _ = m["unit"].(string)
		fd.From, fd.Other = choiceFrom(m), takesOther(m)
		if opts, ok := m["options"].([]any); ok {
			for _, o := range opts {
				switch ov := o.(type) {
				case string:
					fd.Options = append(fd.Options, store.Option{Value: ov, Label: ov})
				case map[string]any:
					val, _ := ov["value"].(string)
					lab, _ := ov["label"].(string)
					o := store.Option{Value: val, Label: firstNonEmpty(lab, val)}
					if o.Color, _ = ov["color"].(string); !validTone(o.Color) {
						o.Color = ""
					}
					fd.Options = append(fd.Options, o)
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
			if o, err := s.outsider(ctx, id); err == nil { // asked something about their own account
				out[id] = o.Name
			}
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
