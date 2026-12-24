package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// Points to correct. Whoever sends work back can mark single questions, or
// rows of a table, and say what is wrong with each. The person who corrects
// ticks them off; when the work returns, the one who asked sees the answer of
// then and of now beside each point.

// Point is one question, or one row of a table, that has to be changed.
type Point struct {
	ID    string `json:"id"`
	Field string `json:"field"`
	Row   *int   `json:"row,omitempty"` // of a table, from 0, where it stood when the work was sent back
	Label string `json:"label"`
	Note  string `json:"note"`
	Done  bool   `json:"done,omitempty"` // the person who corrects says it is dealt with
}

// Points is what one sending back asked for. Was and Now hold the answers to
// the marked questions at that time and when the work came back.
type Points struct {
	ID       string         `json:"id"`
	Case     string         `json:"case"`
	Node     string         `json:"node"` // where it was sent back from
	By       string         `json:"by"`
	To       string         `json:"to"` // the step that corrects
	Form     string         `json:"form,omitempty"`
	At       time.Time      `json:"at"`
	Returned *time.Time     `json:"returned,omitempty"`
	Points   []*Point       `json:"points"`
	Was      map[string]any `json:"was"`
	Now      map[string]any `json:"now,omitempty"`
}

// PointView is a point as one person may see it.
type PointView struct {
	Point
	Row    int     `json:"row,omitempty"` // from 1; 0 = the whole question
	Change *Change `json:"change,omitempty"`
	// Same: it came back without a change. Gone: the row is not there any more.
	Same bool `json:"same,omitempty"`
	Gone bool `json:"gone,omitempty"`
}

const maxPoints = 100

// setPoints checks what was marked and keeps it with the answers of now.
func (s *Service) setPoints(ctx context.Context, by Actor, c *store.Case, p *bpmn.Process, node, to string, in []Point) error {
	if len(in) == 0 {
		return nil
	}
	if len(in) > maxPoints {
		return invalid("mark at most %d points", maxPoints)
	}
	form := s.stepForm(ctx, c.VersionID, p.Nodes[to])
	can := s.pointFields(ctx, by, c, form)
	vars := ownCopy(c.Instance.Vars)
	x := &Points{ID: id.New(), Case: c.ID, Node: node, By: by.ID, To: to, Form: form, At: s.Now(), Was: map[string]any{}}
	for i := range in {
		pt := in[i]
		k := slices.IndexFunc(can, func(f store.DataField) bool { return f.Key == pt.Field })
		if k < 0 {
			return invalid("%q is not a question of the step it goes back to", pt.Field)
		}
		pt.ID, pt.Done, pt.Label, pt.Note = id.New(), false, can[k].Label, strings.TrimSpace(pt.Note)
		if pt.Note == "" {
			return invalid("%s: write what must be changed", pt.Label)
		}
		if pt.Row != nil {
			rows, ok := tableRows(vars[pt.Field])
			if !ok || len(can[k].Columns) == 0 || *pt.Row < 0 || *pt.Row >= len(rows) {
				return invalid("%s: this row does not exist", pt.Label)
			}
		}
		x.Was[pt.Field] = vars[pt.Field]
		x.Points = append(x.Points, &pt)
	}
	return s.S.PutDoc(ctx, "points", c.ID+"|"+x.ID, x)
}

// stepForm is the form of a step, as chosen on Screens & routing or in the flow.
func (s *Service) stepForm(ctx context.Context, vid string, n *bpmn.Node) string {
	if n == nil {
		return ""
	}
	bs, _ := s.S.GetBindings(ctx, vid)
	for _, b := range bs {
		if b.NodeID == n.ID && b.FormKey != "" {
			return b.FormKey
		}
	}
	return n.Ext["form"]
}

// pointFields are the questions of a step a person may mark: those that are
// answered there, and that the person sees.
func (s *Service) pointFields(ctx context.Context, by Actor, c *store.Case, form string) []store.DataField {
	if form == "" {
		return nil
	}
	f, err := s.FormOf(ctx, c.VersionID, form)
	if err != nil {
		return nil
	}
	still := map[string]bool{}
	for _, fd := range fields(f) {
		calc, _ := fd["calc"].(string)
		ro, _ := fd["readOnly"].(bool)
		if ro || calc != "" || fd["type"] == "consent" {
			still[fmt.Sprint(fd["key"])] = true
		}
	}
	fv := s.seenBy(ctx, by, c)
	return slices.DeleteFunc(formFieldDefs(f), func(d store.DataField) bool { return still[d.Key] || fv.Hidden[d.Key] })
}

// PointFields adds to the steps work can go back to what may be marked there.
func (s *Service) PointFields(ctx context.Context, by Actor, c *store.Case, back []BackStep) {
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return
	}
	for i := range back {
		back[i].Fields = s.pointFields(ctx, by, c, s.stepForm(ctx, c.VersionID, p.Nodes[back[i].Node]))
		for j, f := range back[i].Fields {
			g := shape(f)
			for _, x := range f.Columns {
				g.Columns = append(g.Columns, shape(x))
			}
			back[i].Fields[j] = g
		}
	}
}

// seenBy is what a person may see of a case; answers of a vote that is still
// open count as hidden.
func (s *Service) seenBy(ctx context.Context, by Actor, c *store.Case) FieldView {
	fv := s.fieldView(ctx, by, c)
	for _, k := range append(s.openVotes(ctx, c, &fv), s.hidePoints(ctx, by, c, &fv)...) {
		fv.Hidden[k] = true
	}
	return fv
}

// openPoints are the rounds a step still has to correct, the oldest first.
func (s *Service) openPoints(ctx context.Context, caseID, node string) ([]*Points, error) {
	all, err := docs[Points](ctx, s, "points", caseID+"|")
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(x *Points) bool { return x.To != node || x.Returned != nil })
	slices.SortFunc(all, func(a, b *Points) int { return a.At.Compare(b.At) })
	return all, nil
}

// PointsOf are the points of a piece of work: to correct now, or corrected
// since it was sent back from here.
func (s *Service) PointsOf(ctx context.Context, by Actor, w *store.Work, c *store.Case) (correct, corrected []PointView, err error) {
	if c == nil || c.Instance == nil || c.Erased != nil || w.Status == store.WorkDone || w.Status == store.WorkCancelled {
		return nil, nil, nil
	}
	all, err := docs[Points](ctx, s, "points", c.ID+"|")
	if err != nil || len(all) == 0 {
		return nil, nil, err
	}
	slices.SortFunc(all, func(a, b *Points) int { return a.At.Compare(b.At) })
	fv := s.seenBy(ctx, by, c)
	var last *Points
	for _, x := range all {
		if x.Node == w.Node && x.Returned != nil {
			last = x
		}
		if x.To != w.Node || x.Returned != nil {
			continue
		}
		for _, p := range x.Points {
			if !fv.Hidden[p.Field] {
				correct = append(correct, PointView{Point: *p, Row: rowNo(p)})
			}
		}
	}
	if last != nil {
		corrected = s.corrected(ctx, c, last, fv)
	}
	return correct, corrected, nil
}

// corrected puts the answer of then and of now beside each point.
func (s *Service) corrected(ctx context.Context, c *store.Case, x *Points, fv FieldView) (out []PointView) {
	f, err := s.FormOf(ctx, c.VersionID, x.Form)
	if err != nil {
		return nil
	}
	defs := s.namedBoth(ctx, c, formFieldDefs(f), fv, x.Was, x.Now)
	for _, p := range x.Points {
		k := slices.IndexFunc(defs, func(d store.DataField) bool { return d.Key == p.Field })
		if k < 0 || fv.Hidden[p.Field] {
			continue
		}
		v := PointView{Point: *p, Row: rowNo(p)}
		cs := changesOf(defs[k:k+1], x.Was, x.Now)
		was, _ := tableRows(x.Was[p.Field])
		if p.Row != nil && len(cs) > 0 && *p.Row < len(was) {
			cols := defs[k].Columns
			now, _ := tableRows(x.Now[p.Field])
			if j := pairRows(cols, was, now)[*p.Row]; j < 0 {
				v.Gone, cs = true, nil
			} else if cells := changesOf(cols, was[*p.Row], now[j]); len(cells) == 0 {
				cs = nil // another row changed, not this one
			} else {
				cs[0].Rows = []RowChange{{No: j + 1, Kind: "changed", Name: rowName(cols, now[j]), Cells: cells}}
			}
		}
		if cs = seenChanges(cs, fv); len(cs) > 0 {
			v.Change = &cs[0]
		}
		v.Same = v.Change == nil && !v.Gone
		out = append(out, v)
	}
	return out
}

func rowNo(p *Point) int {
	if p.Row == nil {
		return 0
	}
	return *p.Row + 1
}

// TickPoint marks a point as dealt with, or takes the mark away again. Only
// who works on the correction does so.
func (s *Service) TickPoint(ctx context.Context, by Actor, workID, point string, done bool) error {
	return s.S.Tx(ctx, func(ctx context.Context) error {
		w, err := s.S.GetWork(ctx, workID)
		if err != nil {
			return err
		}
		if w.Status == store.WorkDone || w.Status == store.WorkCancelled {
			return conflict("work item is %s", w.Status)
		}
		if w.Extra != nil {
			return errAdded
		}
		if !s.canWork(ctx, by, w) || !s.poolAllowed(ctx, by, w) {
			return ErrForbidden
		}
		if err := s.S.Lock(ctx, "points "+w.CaseID); err != nil {
			return err
		}
		all, err := s.openPoints(ctx, w.CaseID, w.Node)
		if err != nil {
			return err
		}
		for _, x := range all {
			for _, p := range x.Points {
				if p.ID != point {
					continue
				}
				if p.Done == done {
					return nil
				}
				p.Done = done
				if err := s.S.PutDoc(ctx, "points", w.CaseID+"|"+x.ID, x); err != nil {
					return err
				}
				return s.audit(ctx, by, "work.point", "case", w.CaseID, map[string]any{"work": w.ID, "node": w.Node, "name": w.Name, "label": p.Label, "done": done})
			}
		}
		return store.ErrNotFound
	})
}

// pointsBack notes the answers of now on the rounds a step has corrected.
func (s *Service) pointsBack(ctx context.Context, c *store.Case, w *store.Work) error {
	all, err := s.openPoints(ctx, c.ID, w.Node)
	if err != nil || len(all) == 0 {
		return err
	}
	now, vars := s.Now(), ownCopy(c.Instance.Vars)
	for _, x := range all {
		x.Returned, x.Now = &now, map[string]any{}
		for k := range x.Was {
			x.Now[k] = vars[k]
		}
		if err := s.S.PutDoc(ctx, "points", c.ID+"|"+x.ID, x); err != nil {
			return err
		}
	}
	return nil
}

// ---- what is kept beside a case

// forgetKept removes everything kept beside a case, when its data is destroyed.
func (s *Service) forgetKept(ctx context.Context, caseID string) error {
	ps, err := docs[Points](ctx, s, "points", caseID+"|")
	if err != nil {
		return err
	}
	for _, x := range ps {
		if err := s.S.DeleteDoc(ctx, "points", caseID+"|"+x.ID); err != nil {
			return err
		}
	}
	cs, err := docs[Copy](ctx, s, "copy", caseID+"|")
	if err != nil {
		return err
	}
	for _, x := range cs {
		if err := s.S.DeleteDoc(ctx, "copy", copyKey(caseID, x.No)); err != nil {
			return err
		}
	}
	as, err := s.extraAnswers(ctx, caseID)
	if err != nil {
		return err
	}
	for work := range as {
		if err := s.S.DeleteDoc(ctx, extraAnswerKind, extraAnswerKey(caseID, work)); err != nil {
			return err
		}
	}
	if err := s.dropMail(ctx, "", func(x *MailLine) bool { return x.Case == caseID }); err != nil {
		return err
	}
	return s.forgetTalk(ctx, caseID)
}

// stripKept takes the values of some fields out of what is kept beside a
// case: consent for them was taken back. They do not return with a new consent.
func (s *Service) stripKept(ctx context.Context, caseID string, names []string) error {
	ps, err := docs[Points](ctx, s, "points", caseID+"|")
	if err != nil {
		return err
	}
	for _, x := range ps {
		for _, k := range names {
			delete(x.Was, k)
			delete(x.Now, k)
		}
		if err := s.S.PutDoc(ctx, "points", caseID+"|"+x.ID, x); err != nil {
			return err
		}
	}
	cs, err := docs[Copy](ctx, s, "copy", caseID+"|")
	if err != nil {
		return err
	}
	for _, x := range cs {
		for _, k := range names {
			delete(x.Vars, k)
			for _, rows := range roundsIn(x.Vars) {
				for _, r := range rows {
					delete(r, k)
				}
			}
		}
		if err := s.S.PutDoc(ctx, "copy", copyKey(caseID, x.No), x); err != nil {
			return err
		}
	}
	as, err := s.extraAnswers(ctx, caseID)
	if err != nil {
		return err
	}
	for work, a := range as {
		n := len(a.Data)
		for _, k := range names {
			for _, f := range fileRefs(a.Data[k]) { // stays hidden without the question it answered
				if err := s.S.PutDoc(ctx, "fileplace", caseID+"|"+f+"|"+extraField+work, filePlace{File: f, Field: extraField + work}); err != nil {
					return err
				}
			}
			delete(a.Data, k)
		}
		if len(a.Data) == n {
			continue
		}
		if err := s.S.PutDoc(ctx, extraAnswerKind, extraAnswerKey(caseID, work), a); err != nil {
			return err
		}
	}
	return nil
}

// TrackPoint is TickPoint for who sent the case in and holds its code.
func (s *Service) TrackPoint(ctx context.Context, code, workID, point string, done bool) error {
	ctx, by, _, c, err := s.byCode(ctx, code)
	if err != nil {
		return err
	}
	w, err := s.S.GetWork(ctx, workID)
	if err != nil {
		return err
	}
	if w.CaseID != c.ID || w.Assignee != by.ID {
		return store.ErrNotFound
	}
	return s.TickPoint(ctx, by, workID, point, done)
}
