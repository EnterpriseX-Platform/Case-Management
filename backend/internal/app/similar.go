package app

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Similar cases: a line of text on a form can be compared with the answers in
// other cases, to find a project that was asked for before. Thai is written
// without spaces, so texts are compared by groups of three characters and not
// by words. The answers are read once and kept for a short while, so the list
// under the field follows the typing also with thousands of cases; only the
// refusal of an exact match always reads them afresh.

const (
	similarMax   = 20000 // answers of one question that are looked at, newest first
	similarShown = 8
	similarKept  = 30 * time.Second
)

// SimilarRule is the setting on a field of a form.
type SimilarRule struct {
	With    []SimilarWith // beside the own case type
	Percent int
	SameOrg bool
	Year    bool
	Refuse  bool // an exact match, else it is only shown
}

type SimilarWith struct{ Process, Field string }

func similarRule(fd map[string]any) *SimilarRule {
	m, _ := fd["similar"].(map[string]any)
	if m == nil {
		return nil
	}
	r := &SimilarRule{Percent: 60}
	if n, ok := m["percent"].(float64); ok {
		r.Percent = int(n)
	}
	r.SameOrg, _ = m["sameOrg"].(bool)
	r.Year, _ = m["sameYear"].(bool)
	r.Refuse = m["exact"] == "refuse"
	for _, x := range anyList(m["with"]) {
		if w, _ := x.(map[string]any); w != nil {
			p, _ := w["process"].(string)
			f, _ := w["field"].(string)
			r.With = append(r.With, SimilarWith{p, f})
		}
	}
	return r
}

func anyList(v any) []any { l, _ := v.([]any); return l }

// checkSimilar is part of the check of a form.
func checkSimilar(fd map[string]any, depth int) error {
	if fd["similar"] == nil {
		return nil
	}
	r := similarRule(fd)
	if t := fd["type"]; r == nil || depth > 0 || (t != "text" && t != "textarea") {
		return invalid("%v: only a text field outside tables is compared with other cases", fd["label"])
	}
	if r.Percent < 30 || r.Percent > 100 {
		return invalid("%v: choose 30 to 100 percent alike", fd["label"])
	}
	for _, w := range r.With {
		if w.Process == "" || w.Field == "" {
			return invalid("%v: choose the case type and the question to compare with", fd["label"])
		}
	}
	return nil
}

// plainRunes is a text as it is compared: without case, spaces and signs.
func plainRunes(s string) []rune {
	var out []rune
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			out = append(out, r)
		}
	}
	return out
}

// trigrams are the groups of three characters of a text, each once, in order.
func trigrams(p []rune) []uint32 {
	if len(p) == 0 {
		return nil
	}
	p = append(append([]rune{' ', ' '}, p...), ' ')
	out := make([]uint32, 0, len(p))
	for i := 0; i+3 <= len(p); i++ {
		h := fnv.New32a()
		h.Write([]byte(string(p[i : i+3])))
		out = append(out, h.Sum32())
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// alike is how much two texts have in common, in percent.
func alike(a, b []uint32) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	n := 0
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] == b[j]:
			n, i, j = n+1, i+1, j+1
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return 200 * n / (len(a) + len(b))
}

// Alike compares two texts.
func Alike(a, b string) int { return alike(trigrams(plainRunes(a)), trigrams(plainRunes(b))) }

type comparable struct {
	store.FieldValue
	plain string
	tri   []uint32
}

func (s *Service) readAnswers(ctx context.Context, w SimilarWith) ([]comparable, error) {
	st, ok := s.S.(store.Comparer)
	if !ok {
		return nil, errors.New("cases cannot be compared")
	}
	vs, err := st.FieldValues(ctx, w.Process, w.Field, similarMax)
	out := make([]comparable, len(vs))
	for i, v := range vs {
		p := plainRunes(v.Value)
		out[i] = comparable{v, string(p), trigrams(p)}
	}
	return out, err
}

// SimilarCase is a case with a text like the one that was compared. Of a case
// the person may not open only its number, name and organisation are told.
type SimilarCase struct {
	ID      string `json:"id,omitempty"` // empty: not theirs to open
	Number  string `json:"number"`
	Name    string `json:"name"` // the text that is alike
	Title   string `json:"title,omitempty"`
	Org     string `json:"organization,omitempty"`
	Year    int    `json:"year,omitempty"`
	Status  string `json:"status,omitempty"`
	Percent int    `json:"percent"`
	Exact   bool   `json:"exact,omitempty"`
}

// notItself are the cases a text is never compared with: the case, those it
// belongs to, and those it continues.
func (s *Service) notItself(ctx context.Context, c *store.Case) map[string]bool {
	out := map[string]bool{c.ID: true, c.ParentID: true}
	if cs, err := s.S.FindCases(ctx, store.CaseFilter{ParentID: c.ID}); err == nil {
		for _, x := range cs {
			out[x.ID] = true
		}
	}
	for _, id := range s.chainOf(ctx, c) {
		out[id] = true
	}
	return out
}

func similarYear(c *store.Case) int {
	if c.FiscalYear != 0 {
		return c.FiscalYear
	}
	return c.CreatedAt.Year()
}

type hit struct {
	comparable
	field   string
	percent int
	exact   bool
}

// compare finds the answers like a text, the most alike first.
func (s *Service) compare(ctx context.Context, c *store.Case, key string, r *SimilarRule, text string, fresh bool) ([]hit, error) {
	plain := plainRunes(text)
	if len(plain) < 3 {
		return nil, nil
	}
	tri, same := trigrams(plain), string(plain)
	not := s.notItself(ctx, c)
	var out []hit
	for _, w := range append([]SimilarWith{{c.ProcessKey, key}}, r.With...) {
		var vs []comparable
		var err error
		if fresh {
			vs, err = s.readAnswers(ctx, w)
		} else {
			vs = s.answersOf.get(s.tkey(ctx, w.Process+"\x00"+w.Field), similarKept, func() ([]comparable, error) { return s.readAnswers(ctx, w) })
		}
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if not[v.CaseID] || r.SameOrg && v.Organization != c.Organization || r.Year && v.Year != similarYear(c) {
				continue
			}
			h := hit{v, w.Field, 100, v.plain == same}
			if !h.exact {
				if h.percent = min(99, alike(tri, v.tri)); h.percent < r.Percent {
					continue
				}
			}
			out = append(out, h)
		}
	}
	slices.SortStableFunc(out, func(a, b hit) int {
		if a.percent != b.percent {
			return b.percent - a.percent
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out, nil
}

// tellHits is what one person learns about the cases found.
func (s *Service) tellHits(ctx context.Context, by Actor, hs []hit) []SimilarCase {
	out := []SimilarCase{}
	vw, seen := s.Viewer(by), map[string]bool{}
	for i, h := range hs {
		if len(out) == similarShown || i == 60 {
			break
		}
		if seen[h.CaseID] {
			continue
		}
		c, err := s.S.GetCase(ctx, h.CaseID)
		if err != nil || c.Instance == nil {
			continue
		}
		// a protected answer is not given away by saying what is like it
		open := s.Access(ctx, by, c).Can("view")
		if v, _ := vw.Field(ctx, c, h.field).(string); v != h.Value {
			continue
		}
		if !open {
			if v, err := s.S.GetVersion(ctx, c.VersionID); err != nil {
				continue
			} else if d := modelField(v, h.field); d != nil && guarded(d) {
				continue
			}
		}
		x := SimilarCase{Number: c.Number, Name: h.Value, Org: c.Organization, Percent: h.percent, Exact: h.exact}
		if open {
			x.ID, x.Title, x.Year, x.Status = c.ID, c.Title, similarYear(c), c.Status
		}
		seen[c.ID] = true
		out = append(out, x)
	}
	return out
}

// SimilarOnWork compares what somebody is writing into a field of the form of
// their work. The settings come from the form as it was published.
func (s *Service) SimilarOnWork(ctx context.Context, by Actor, workID, field, text string) ([]SimilarCase, error) {
	w, c, can, _, err := s.OpenWork(ctx, by, workID)
	if err != nil {
		return nil, err
	}
	if !can || w.FormKey == "" || by.web {
		return []SimilarCase{}, nil
	}
	f, err := s.FormOf(ctx, c.VersionID, w.FormKey)
	if err != nil {
		return nil, err
	}
	_, fv := s.redactVars(ctx, by, c, map[string]any{}, f.Key, false)
	fd := fieldOf(fields(RedactForm(f, fv)), field)
	r := (*SimilarRule)(nil)
	if fd != nil {
		r = similarRule(fd)
	}
	if r == nil || len([]rune(text)) > 4000 {
		return []SimilarCase{}, nil
	}
	hs, err := s.compare(ctx, c, field, r, text, false)
	return s.tellHits(ctx, by, hs), err
}

// SimilarField is one compared answer of a case, for who reviews it.
type SimilarField struct {
	Field string        `json:"field"`
	Label string        `json:"label"`
	Text  string        `json:"text"`
	Cases []SimilarCase `json:"cases"`
}

// SimilarOfCase compares every answer of a case that a form of its version
// asks to compare.
func (s *Service) SimilarOfCase(ctx context.Context, by Actor, caseID string) ([]SimilarField, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	out := []SimilarField{}
	if c.Instance == nil {
		return out, nil
	}
	vw, seen := s.Viewer(by), map[string]bool{}
	for _, key := range s.formsInOrder(ctx, c.VersionID) {
		f, err := s.FormOf(ctx, c.VersionID, key)
		if err != nil {
			continue
		}
		for _, fd := range fields(f) {
			k, _ := fd["key"].(string)
			r := similarRule(fd)
			raw, _ := c.Instance.Vars[k].(string)
			if text, _ := vw.Field(ctx, c, k).(string); r == nil || seen[k] || text == "" || text != raw {
				continue
			}
			seen[k] = true
			hs, err := s.compare(ctx, c, k, r, raw, false)
			if err != nil {
				return nil, err
			}
			out = append(out, SimilarField{Field: k, Label: fmt.Sprint(fd["label"]), Text: raw, Cases: s.tellHits(ctx, by, hs)})
		}
	}
	return out, nil
}

// formsInOrder are the forms the steps and actions of a version use, in the order of the steps.
func (s *Service) formsInOrder(ctx context.Context, versionID string) []string {
	var out []string
	add := func(k string) {
		if k != "" && !contains(out, k) {
			out = append(out, k)
		}
	}
	p, v, err := s.Process(ctx, versionID)
	if err != nil {
		return nil
	}
	bs, _ := s.S.GetBindings(ctx, versionID)
	for _, id := range nodeOrder(p) {
		for _, k := range stepForms(p.Nodes[id]) {
			add(k)
		}
		for _, b := range bs {
			if b.NodeID == id {
				add(b.FormKey)
			}
		}
	}
	if v.Model != nil {
		for _, a := range v.Model.Actions {
			add(a.FormKey)
		}
	}
	return out
}

// onlyOnce refuses a text another case has already, where the form asks for
// that. Two people who send the same at the same moment wait for each other.
func (s *Service) onlyOnce(ctx context.Context, by Actor, c *store.Case, f *store.Form, data map[string]any) error {
	if c.Test {
		return nil
	}
	for _, fd := range fields(f) {
		k, _ := fd["key"].(string)
		text, _ := data[k].(string)
		r := similarRule(fd)
		if r == nil || !r.Refuse || strings.TrimSpace(text) == "" || text == c.Instance.Vars[k] {
			continue
		}
		if err := s.S.Lock(ctx, "same text "+string(plainRunes(text))); err != nil {
			return err
		}
		only := *r
		only.Percent = 101 // nothing but exact matches
		hs, err := s.compare(ctx, c, k, &only, text, true)
		if err != nil {
			return err
		}
		if len(hs) == 0 {
			continue
		}
		if told := s.tellHits(ctx, by, hs); len(told) > 0 && !by.web {
			return invalid("%v: case %s has the same text already", fd["label"], told[0].Number)
		}
		return invalid("%v: another case has the same text already", fd["label"])
	}
	return nil
}
