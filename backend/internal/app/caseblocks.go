package app

// What blocks on the page of a case or a step show that takes more than the
// values the page has anyway: the parts of a form, filled in or not.

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// CasePart is one page of a form and what is in it. Counts are its tables and
// lists with how much stands in them, First the leading answers where there
// are none; the page writes them in the words of the form.
type CasePart struct {
	Key     string      `json:"key"`
	Title   string      `json:"title"`
	Fields  []string    `json:"fields"`
	Counts  []PartCount `json:"counts,omitempty"`
	First   []string    `json:"first,omitempty"`
	Missing []string    `json:"missing,omitempty"` // questions that must be answered and are not
	Done    bool        `json:"done"`
}

type PartCount struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type CaseForm struct {
	Name  string     `json:"name"`
	Parts []CasePart `json:"parts"`
	// what the reader has written on the open step and not sent yet
	Draft map[string]any `json:"draft,omitempty"`
}

// CaseParts are the parts of the form of one step, filled in as the case is
// now. Without a step it is the first one that has a form. Who is filling it in
// has their draft counted; nobody else learns of it.
func (s *Service) CaseParts(ctx context.Context, by Actor, caseID, step string) (*CaseForm, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	if c.Instance == nil {
		return nil, store.ErrNotFound
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil, err
	}
	key, node := "", ""
	for _, id := range nodeOrder(p) {
		if step == "" || id == step {
			if key = s.formAt(ctx, c.VersionID, p.Nodes[id]); key != "" {
				node = id
				break
			}
		}
	}
	if key == "" {
		return &CaseForm{Parts: []CasePart{}}, nil
	}
	f, err := s.FormOf(ctx, c.VersionID, key)
	if err != nil {
		return nil, err
	}
	seen, fv := s.redactVars(ctx, by, c, c.Instance.Vars, key, false)
	for k := range s.fieldView(ctx, by, c).Hidden {
		fv.Hidden[k] = true
	}
	vars, draft := c.Instance.Vars, s.ownDraft(ctx, by, c.ID, node, f, fv)
	if draft != nil {
		over := func(m map[string]any) map[string]any {
			out := map[string]any{}
			maps.Copy(out, m)
			maps.Copy(out, draft)
			return out
		}
		vars, seen = over(vars), over(seen)
	}
	// conditions look at all the answers; only what the reader sees is told
	out := formParts(s.NamedForm(ctx, c, seen, RedactForm(f, fv)), vars, fv.Hidden)
	out.Draft = draft
	return out, nil
}

// ownDraft is what a person wrote on an open step and did not send yet: the
// questions of its form that they may answer.
func (s *Service) ownDraft(ctx context.Context, by Actor, caseID, node string, f *store.Form, fv FieldView) (out map[string]any) {
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: caseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	for _, w := range steps(ws) {
		if w.Node != node || w.Draft == nil || by.ID == "" || w.Assignee != by.ID {
			continue
		}
		out = map[string]any{}
		for _, fd := range fields(f) {
			k := strOf(fd["key"])
			if v, ok := w.Draft[k]; ok && !fv.Hidden[k] && !fv.ReadOnly[k] {
				out[k] = v
			}
		}
	}
	return out
}

func formParts(f *store.Form, vars map[string]any, hidden map[string]bool) *CaseForm {
	out := &CaseForm{Name: f.Name, Parts: []CasePart{}}
	type page struct{ key, title string }
	var pages []page
	raw, _ := f.Schema["pages"].([]any)
	for _, x := range raw {
		if m, ok := x.(map[string]any); ok {
			pages = append(pages, page{strOf(m["key"]), strOf(m["title"])})
		}
	}
	if len(pages) == 0 {
		pages = []page{{"", f.Name}}
	}
	skipped := skippedPages(f, vars)
	for i, pg := range pages {
		if skipped[pg.key] {
			continue
		}
		x := CasePart{Key: pg.key, Title: pg.title, Fields: []string{}}
		for _, fd := range fields(f) {
			k, t := strOf(fd["key"]), strOf(fd["type"])
			at := strOf(fd["page"])
			if on := at == pg.key || i == 0 && !slices.ContainsFunc(pages, func(p page) bool { return p.key == at }); !on || k == "" || hidden[k] || shownOnly(fd) || t == "display" || !visibleNow(fd, vars) {
				continue
			}
			x.Fields = append(x.Fields, k)
			v := vars[k]
			if emptyValue(v) {
				if req, _ := fd["required"].(bool); req {
					x.Missing = append(x.Missing, fmt.Sprint(fd["label"]))
				}
				continue
			}
			if rows, ok := v.([]any); ok {
				x.Counts = append(x.Counts, PartCount{Field: k, Label: fmt.Sprint(fd["label"]), Count: len(rows)})
			} else if len(x.First) < 2 && !contains([]string{"textarea", "longtext", "consent", "checkbox", "score", "signature"}, t) {
				x.First = append(x.First, k)
			}
		}
		if len(x.Counts) > 0 {
			x.First = nil
		}
		if x.Done = len(x.Missing) == 0; len(x.Fields) > 0 {
			out.Parts = append(out.Parts, x)
		}
	}
	return out
}

// ---- settings of the blocks about a case

const maxBlockFields = 40

func isName(v any) bool { t, ok := v.(string); return ok && t != "" && len(t) <= 200 }

// smallNumber: a whole number from 1 to most, or none.
func smallNumber(v any, most float64) bool {
	n, ok := number(v)
	return v == nil || ok && n == float64(int(n)) && n >= 1 && n <= most
}

// checkCaseBlock refuses what a block about a case cannot show. The fields are
// not looked up: a page may serve several versions, and what a case does not
// have is left out.
func checkCaseBlock(w string, b map[string]any) error {
	names := func(v any, what string, one func(any) bool) error {
		l, ok := v.([]any)
		if v != nil && !ok || len(l) > maxBlockFields {
			return invalid("%q of a block is not a list of at most %d fields", what, maxBlockFields)
		}
		for _, x := range l {
			if !one(x) {
				return invalid("%q of a block names something that is not a field", what)
			}
		}
		return nil
	}
	switch w {
	case "attachments":
		return names(b["fields"], "fields", isName)
	case "history":
		if !smallNumber(b["count"], 50) {
			return invalid("a history shows 1 to %d entries", 50)
		}
	case "parts":
		if b["step"] != nil && !isName(b["step"]) {
			return invalid("%q of a block is not a name", "step")
		}
	case "fields":
		return names(b["fields"], "fields", func(x any) bool {
			m, ok := x.(map[string]any)
			return isName(x) || ok && isName(m["key"]) && names(m["under"], "under", isName) == nil
		})
	case "amount":
		if b["field"] != nil && !isName(b["field"]) || !isWords(b["unit"]) || !isWords(b["rows"]) {
			return invalid("the amount of a block cannot be read")
		}
		if err := names(b["parts"], "parts", func(x any) bool {
			m, ok := x.(map[string]any)
			return isName(x) || ok && isName(m["field"]) && isWords(m["label"]) && (m["table"] == nil || isName(m["table"]) && (m["column"] == nil || isName(m["column"])) && (m["is"] == nil || isText(m["is"])))
		}); err != nil {
			return err
		}
		top, ok := b["top"].(map[string]any)
		if b["top"] != nil && (!ok || !isName(top["table"]) || !isName(top["label"]) || !isName(top["figure"]) || !smallNumber(top["count"], 20)) {
			return invalid("the largest rows need a table, a column with the name, one with the figure and a number of rows from 1 to %d", 20)
		}
	case "series":
		ss, okS := b["series"].([]any)
		gs, okG := b["groups"].([]any)
		if b["series"] != nil && !okS || b["groups"] != nil && !okG || len(ss) > 4 || len(gs) > 24 || b["table"] != nil && !isName(b["table"]) {
			return invalid("a chart of a case has at most %d series and %d groups", 4, 24)
		}
		for _, x := range ss {
			m, _ := x.(map[string]any)
			if m == nil || !isWords(m["label"]) || !isWords(m["unit"]) || !validTone(strOf(m["tone"])) || m["tone"] != nil && !isText(m["tone"]) {
				return invalid("a series of the chart cannot be read")
			}
		}
		for i, x := range gs {
			m, _ := x.(map[string]any)
			of, _ := m["of"].([]any)
			if m == nil || !isWords(m["label"]) || len(of) != len(ss) || slices.ContainsFunc(of, func(v any) bool { return !isName(v) }) {
				return invalid("group %d of the chart needs one field for every series", i+1)
			}
		}
	}
	return nil
}

func isText(v any) bool { _, ok := v.(string); return ok }
