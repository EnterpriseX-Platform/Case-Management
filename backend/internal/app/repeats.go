package app

// Steps that are done in rounds ("a report every 3 months, 4 times"). The
// engine makes the rounds (engine/repeat.go); here is what a page shows of
// them. Not to be mixed up with rounds.go: when a case type takes requests.

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Repeats is one step of a case with all its rounds.
type Repeats struct {
	Node   string      `json:"node"`
	Name   string      `json:"name"`
	Field  string      `json:"field"` // the table with the answers
	Every  int         `json:"every"`
	Unit   string      `json:"unit"`
	Times  int         `json:"times"`
	Over   bool        `json:"over"`
	Rounds []RoundSeen `json:"rounds"`
}

type RoundSeen struct {
	No    int    `json:"no"`
	Opens string `json:"opens"`
	Due   string `json:"due"`
	State string `json:"state"` // done | open | late | waiting
	By    string `json:"by,omitempty"`
	At    string `json:"at,omitempty"`
	Late  bool   `json:"late,omitempty"` // handed in after the day it was due
	Work  string `json:"work,omitempty"`
}

// CaseRepeats are the rounds of a case, as far as it got to such steps.
func (s *Service) CaseRepeats(ctx context.Context, c *store.Case, fv FieldView) []Repeats {
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil || c.Instance == nil {
		return nil
	}
	var out []Repeats
	var ws []*store.Work
	zone := s.localZone(ctx)
	today := s.Now().In(zone).Format(time.DateOnly)
	for _, id := range nodeOrder(p) {
		x, err := engine.RepeatOf(p.Nodes[id])
		field := engine.RowsOf(p, id)
		if err != nil || x == nil || field == "" || fv.Hidden[field] {
			continue
		}
		rows, _ := c.Instance.Vars[field].([]any)
		if len(rows) == 0 {
			continue
		}
		if ws == nil {
			if ws, err = s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}}); err != nil {
				return nil
			}
		}
		g := Repeats{Node: id, Name: firstNonEmpty(p.Nodes[id].Name, id), Field: field, Every: x.Every, Unit: x.Unit, Times: len(rows), Over: true}
		for _, t := range c.Instance.Tokens {
			g.Over = g.Over && t.Node != id
		}
		for _, r := range rows {
			row, _ := r.(map[string]any)
			no, _ := toFloat(row[engine.RoundNo])
			y := RoundSeen{No: int(no), Opens: strOf(row[engine.RoundOpens]), Due: strOf(row[engine.RoundDue]), At: strOf(row[engine.RoundAt])}
			for _, w := range ws {
				if n, ok := toFloat(w.Input[engine.RoundNo]); ok && w.Extra == nil && w.Node == id && int(n) == y.No {
					y.Work, y.State = w.ID, "open"
				}
			}
			switch at, err := time.Parse(time.RFC3339, y.At); {
			case err == nil:
				y.State, y.Late, y.Work = "done", at.In(zone).Format(time.DateOnly) > y.Due, ""
				y.By = strOf(row[engine.RoundBy])
				if n := s.People(ctx, y.By)[y.By]; n != "" {
					y.By = n
				}
			case y.Due < today && y.Opens <= today:
				y.State = "late"
			case y.State == "":
				y.State = "waiting"
			}
			g.Rounds = append(g.Rounds, y)
		}
		out = append(out, g)
	}
	return out
}

func roundLabel(ctx context.Context, in map[string]any) string {
	no, ok := toFloat(in[engine.RoundNo])
	of, has := toFloat(in[engine.RoundOf])
	if !ok || !has {
		return ""
	}
	if langOf(ctx) == "en" {
		return fmt.Sprintf("Round %d of %d", int(no), int(of))
	}
	return fmt.Sprintf("ครั้งที่ %d จาก %d", int(no), int(of))
}

// roundColumns stand before the answers in the table of the rounds.
var roundColumns = []store.DataField{{Key: engine.RoundNo, Label: "ครั้งที่", Type: "number"}, {Key: engine.RoundOpens, Label: "วันที่เปิดให้รายงาน", Type: "date"},
	{Key: engine.RoundDue, Label: "กำหนดส่ง", Type: "date"}, {Key: engine.RoundBy, Label: "ผู้ส่ง", Type: "user"}, {Key: engine.RoundAt, Label: "ส่งเมื่อ", Type: "datetime"}}

// roundTables are the tables of the steps done in rounds, with a column for
// each question of the form.
func (s *Service) roundTables(ctx context.Context, v *store.Version, p *bpmn.Process) (out []store.DataField) {
	for _, id := range nodeOrder(p) {
		n := p.Nodes[id]
		if x, err := engine.RepeatOf(n); err != nil || x == nil || n.MultiInstance == nil {
			continue
		}
		f := store.DataField{Key: engine.RowsOf(p, id), Label: firstNonEmpty(n.Name, id), Type: "table", Columns: slices.Clone(roundColumns)}
		if key := s.formAt(ctx, v.ID, n); key != "" {
			if fm, err := s.FormOf(ctx, v.ID, key); err == nil {
				f.Columns = append(f.Columns, formFieldDefs(fm)...)
			}
		}
		out = append(out, f)
	}
	return out
}

// formAt is the form a step shows: chosen on its screen, else in the drawing.
func (s *Service) formAt(ctx context.Context, versionID string, n *bpmn.Node) string {
	if b := s.bindingOf(ctx, versionID, n.ID); b != nil && b.FormKey != "" {
		return b.FormKey
	}
	return n.Ext["form"]
}

// forRequester keeps a step meant for who opened the case with a person: a
// case made by the server itself (an import, a feed) has nobody to ask.
func (s *Service) forRequester(ctx context.Context, w *store.Work, c *store.Case, p *bpmn.Process) {
	if n := p.Nodes[w.Node]; n == nil || !strings.Contains(n.Ext["assignee"], "initiator") || w.Assignee != "" && !SystemID(w.Assignee) {
		return
	}
	if w.Assignee = ""; !SystemID(c.CreatedBy) {
		w.Assignee = c.CreatedBy
	} else if c.CreatedBy == clockActor && c.Organization != "" { // or the cases of all units would lie in one place
		w.Role = orgPool(c.Organization, w.Role)
	} else if w.Role == "" { // nobody would ever find it
		w.Role = RoleSupervisor
	}
}

// roundsIn are the tables of steps done in rounds among some values.
func roundsIn(vars map[string]any) map[string][]map[string]any {
	var out map[string][]map[string]any
	for k, v := range vars {
		if !strings.HasSuffix(k, roundsField("")) {
			continue
		}
		list, _ := v.([]any)
		rows := make([]map[string]any, 0, len(list))
		for _, x := range list {
			if r, ok := x.(map[string]any); ok && r[engine.RoundOpens] != nil {
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 && len(rows) == len(list) {
			if out == nil {
				out = map[string][]map[string]any{}
			}
			out[k] = rows
		}
	}
	return out
}

// inRoundsOf are the answers to one question in the rounds of a case, each
// under its place: table/row/question.
func inRoundsOf(vars map[string]any, k string) map[string]any {
	out := map[string]any{}
	for t, rows := range roundsIn(vars) {
		for i, r := range rows {
			if r[k] != nil {
				out[fmt.Sprintf("%s/%d/%s", t, i, k)] = r[k]
			}
		}
	}
	return out
}

// atRound finds such a place: the question, and the row it stands in. Any
// other key is one of the case itself. The row is nil when it is not there.
func atRound(vars map[string]any, at string) (string, map[string]any) {
	x := strings.Split(at, "/")
	if len(x) != 3 {
		return at, vars
	}
	rows := roundsIn(vars)[x[0]]
	if i, err := strconv.Atoi(x[1]); err == nil && i >= 0 && i < len(rows) {
		return x[2], rows[i]
	}
	return x[2], nil
}
