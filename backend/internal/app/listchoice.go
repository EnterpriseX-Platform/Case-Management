package app

// Choices that come from a list (lists.go). A field of a form or of the case
// data says where they come from:
//
//	"from": { "list": "district",         the list
//	          "within": "province",       only entries belonging to the value of
//	                                      this field (or column of the same row)
//	          "only": ["01", "02"],       only these entries
//	          "fill": { "budget": "amount" } } column of the entry -> field
//
// The case holds the code. The name it had when it was chosen is kept beside
// it (Case.Labels), so an old case reads the same when the entry is renamed or
// switched off. The page offers the choices; whether a value may stay is
// decided here.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// choiceFrom reads where a form field takes its choices from.
func choiceFrom(fd map[string]any) *store.ChoiceFrom {
	raw, ok := fd["from"].(map[string]any)
	if !ok {
		return nil
	}
	var c store.ChoiceFrom
	b, _ := json.Marshal(raw)
	if json.Unmarshal(b, &c) != nil || c.List == "" {
		return nil
	}
	return &c
}

// takesOther: the person may write something that is not among the choices.
// Fields for several values always let them, until the switch was there.
func takesOther(fd map[string]any) bool {
	if yes, said := fd["other"].(bool); said {
		return yes
	}
	return fd["type"] == "multiselect" && choiceFrom(fd) == nil
}

// eachFed calls fn for every field, and column of a table, whose choices come
// from a list. path is "field" or "table.column".
func eachFed(fs []store.DataField, path, label string, fn func(path, label string, c store.ChoiceFrom)) {
	for _, f := range fs {
		p, l := f.Key, firstNonEmpty(f.Label, f.Key)
		if path != "" {
			p, l = path+"."+p, label+" · "+l
		}
		if f.From != nil && f.From.List != "" {
			fn(p, l, *f.From)
		}
		eachFed(f.Columns, p, l, fn)
	}
}

// ---- offering

// ChoiceAsk is what a field asks a list.
type ChoiceAsk struct {
	Q      string   `json:"q"`
	Within bool     `json:"within"` // only entries belonging to one of In
	In     []string `json:"in"`
	Only   []string `json:"only"`
	Codes  []string `json:"codes"` // the names of these, whether they can be chosen or not
	Names  []string `json:"names"` // the entries called this, for cells pasted from Excel
	Cols   []string `json:"cols"`  // values wanted along
	Year   int      `json:"year"`  // budget year of the case
	Limit  int      `json:"limit"`
}

type Choice struct {
	Code   string         `json:"code"`
	Label  string         `json:"label"`
	Values map[string]any `json:"values,omitempty"`
}

type ChoicePage struct {
	Items []Choice `json:"items"`
	Known []Choice `json:"known,omitempty"` // the answer to Codes
	More  bool     `json:"more,omitempty"`
}

// Choices are the entries of a list a person can choose now, with those
// columns the list gives to forms.
func (s *Service) Choices(ctx context.Context, by Actor, key string, q ChoiceAsk) (*ChoicePage, error) {
	l, _, err := s.list(ctx, key)
	if err != nil {
		return nil, err
	}
	if !maySeeList(by, l) {
		if l.Open != nil && !*l.Open && !s.meetsList(ctx, by, key) {
			return nil, ErrForbidden
		}
		if slices.ContainsFunc(l.Columns, func(c ListColumn) bool { return c.Give }) {
			q.Cols = slices.DeleteFunc(slices.Clone(q.Cols), func(k string) bool {
				return !slices.ContainsFunc(l.Columns, func(c ListColumn) bool { return c.Key == k && c.Give })
			})
		}
	}
	return s.choices(ctx, key, q)
}

// meetsList: a form or the case data of a case type the person may open asks
// for the list, or that of a step they are to do. A yes is remembered for a
// moment: a box asks again with every letter.
func (s *Service) meetsList(ctx context.Context, by Actor, key string) bool {
	k := s.tkey(ctx, strings.Join([]string{"list", key, engine.AppOf(ctx), by.ID, strings.Join(by.Roles, ",")}, "|"))
	if n, ok := s.counters.get(k, s.Now()); ok && n > 0 {
		return true
	}
	if !s.asksFor(ctx, by, key) {
		return false
	}
	s.counters.put(k, s.Now(), 1)
	return true
}

func (s *Service) asksFor(ctx context.Context, by Actor, key string) bool {
	uses := func(version string) bool {
		x := s.choicesIn(ctx, version)
		return x != nil && x.uses[key]
	}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return false
	}
	for _, p := range ps {
		if !s.TypeAccess(ctx, by, p.Key).Can("view") {
			continue
		}
		vs, err := s.S.ListVersions(ctx, p.Key)
		if err != nil {
			return false
		}
		if slices.ContainsFunc(vs, func(v *store.Version) bool { return v.Status != store.Draft && uses(v.ID) }) {
			return true
		}
	}
	// who is given a step has its form in front of them, whatever else they may open
	ws, err := s.Inbox(ctx, by, false)
	if err != nil {
		return false
	}
	if slices.ContainsFunc(ws, func(w *store.Work) bool { return w.Extra != nil && w.Extra.Version != "" && uses(w.Extra.Version) }) {
		return true
	}
	cs, err := s.casesOf(ctx, ws, nil)
	for _, c := range cs {
		if err == nil && uses(c.VersionID) {
			return true
		}
	}
	return false
}

func (s *Service) choices(ctx context.Context, key string, q ChoiceAsk) (*ChoicePage, error) {
	l, d, err := s.list(ctx, key)
	if err != nil {
		return nil, err
	}
	lim := min(max(q.Limit, 0), 200)
	if lim == 0 {
		lim = 50
	}
	give := func(e *ListEntry) Choice {
		c := Choice{Code: e.Code, Label: e.Label}
		for _, k := range q.Cols {
			if v, ok := e.Values[k]; ok {
				if c.Values == nil {
					c.Values = map[string]any{}
				}
				c.Values[k] = v
			}
		}
		return c
	}
	out := &ChoicePage{Items: []Choice{}}
	for i, c := range q.Codes {
		if e := d.get(c); e != nil && i < 2000 {
			out.Known = append(out.Known, give(e))
		}
	}
	in, only := setOf(q.In), setOf(q.Only)
	text, now := strings.ToLower(strings.TrimSpace(q.Q)), s.today(ctx)
	if len(q.Names) > 0 {
		called := map[string]bool{}
		for _, n := range q.Names[:min(len(q.Names), 2000)] {
			called[strings.ToLower(strings.TrimSpace(n))] = true
		}
		for i := range d.rows {
			e := &d.rows[i]
			name, code, _ := strings.Cut(d.low[i], "\x00")
			if (called[name] || called[code]) && (len(only) == 0 || only[e.Code]) && e.inUse(l, now, q.Year) {
				out.Known = append(out.Known, give(e))
			}
		}
	}
	if q.Limit < 0 || q.Within && len(q.In) == 0 {
		return out, nil
	}
	var later []Choice // those that only contain the words come after those that begin with them
	for i := range d.rows {
		e := &d.rows[i]
		if q.Within && !in[e.Parent] || len(only) > 0 && !only[e.Code] || !e.inUse(l, now, q.Year) {
			continue
		}
		if text != "" {
			name, code, _ := strings.Cut(d.low[i], "\x00")
			if !strings.HasPrefix(name, text) && !strings.HasPrefix(code, text) {
				if len(later) <= lim && (strings.Contains(name, text) || strings.Contains(code, text)) {
					later = append(later, give(e))
				}
				continue
			}
		}
		if len(out.Items) == lim {
			out.More = true
			return out, nil
		}
		out.Items = append(out.Items, give(e))
	}
	for _, c := range later {
		if len(out.Items) == lim {
			out.More = true
			break
		}
		out.Items = append(out.Items, c)
	}
	return out, nil
}

func setOf(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// ---- checking

// codesOf are the codes a field holds: one, or several.
func codesOf(v any) []string {
	switch x := v.(type) {
	case string:
		if x != "" {
			return []string{x}
		}
	case []any:
		var out []string
		for _, y := range x {
			if c, ok := y.(string); ok && c != "" {
				out = append(out, c)
			}
		}
		return out
	}
	return nil
}

// spot is a row, or the whole form, with everything around it.
type spot struct{ row, around map[string]any }

func rowsAt(at []spot, k string) (out []spot) {
	for _, p := range at {
		rows, _ := p.row[k].([]any)
		if len(rows) == 0 {
			continue
		}
		around := layer(p.around, p.row)
		for _, r := range rows {
			if m, ok := r.(map[string]any); ok {
				out = append(out, spot{m, around})
			}
		}
	}
	return out
}

// above are the codes the choices of c have to belong to in this row.
func (p spot) above(c *store.ChoiceFrom, cols []store.DataField) []string {
	for _, x := range cols {
		if x.Key == c.Within {
			return codesOf(p.row[c.Within])
		}
	}
	return codesOf(layer(p.around, p.row)[c.Within])
}

// checkLists refuses values that are not in their list, cannot be chosen (any
// more), or do not belong to the value they depend on. What the case held
// already, together with the same value above it, stays.
func (s *Service) checkLists(ctx context.Context, fs []store.DataField, data, held map[string]any) error {
	fed := false
	eachFed(fs, "", "", func(string, string, store.ChoiceFrom) { fed = true })
	if !fed {
		return nil
	}
	all := layer(held, data)
	year, _ := number(all["fiscalYear"])
	return s.checkListsIn(ctx, fs, []spot{{data, held}}, []spot{{held, nil}}, int(year), "")
}

func (s *Service) checkListsIn(ctx context.Context, fs []store.DataField, now, was []spot, year int, in string) error {
	for _, f := range fs {
		label := f.Label
		if in != "" {
			label = in + ", " + label
		}
		if len(f.Columns) > 0 {
			if err := s.checkListsIn(ctx, f.Columns, rowsAt(now, f.Key), rowsAt(was, f.Key), year, label); err != nil {
				return err
			}
		}
		c := f.From
		if c == nil || c.List == "" {
			continue
		}
		pair := func(code string, above []string) string {
			if c.Within == "" {
				return code
			}
			return code + "\x00" + strings.Join(above, "\x00")
		}
		had := map[string]bool{}
		for _, p := range was {
			above := p.above(c, fs)
			for _, code := range codesOf(p.row[f.Key]) {
				had[pair(code, above)] = true
			}
		}
		var l *List
		var d *listData
		only := setOf(c.Only)
		for _, p := range now {
			v := p.row[f.Key]
			if emptyValue(v) {
				continue
			}
			if n, ok := number(v); ok { // a table of cases, or another system, may write a code so
				v = strconv.FormatFloat(n, 'f', -1, 64)
				p.row[f.Key] = v
			}
			codes := codesOf(v)
			if xs, several := v.([]any); len(codes) == 0 || several && len(xs) != len(codes) {
				return invalid("%s: not an allowed option", label)
			}
			above := p.above(c, fs)
			for _, code := range codes {
				if had[pair(code, above)] {
					continue
				}
				if d == nil {
					var err error
					if l, d, err = s.list(ctx, c.List); errors.Is(err, store.ErrNotFound) {
						return invalid("%s: its list is not there any more", label)
					} else if err != nil {
						return err
					}
				}
				e := d.get(code)
				switch {
				case e == nil && f.Other && len([]rune(code)) <= 500: // written by hand
				case e == nil:
					return invalid("%s: %q is not in the list", label, code)
				case !e.inUse(l, s.today(ctx), year) || len(only) > 0 && !only[code]:
					return invalid("%s: %q cannot be chosen (any more)", label, e.Label)
				case c.Within != "" && !slices.Contains(above, e.Parent):
					return invalid("%s: %q does not belong to what was chosen above it", label, e.Label)
				}
			}
		}
	}
	return nil
}

// checkFormLists checks the fields a form asks for now.
func (s *Service) checkFormLists(ctx context.Context, f *store.Form, data, held map[string]any) error {
	all := layer(held, data)
	skipped := skippedPages(f, all)
	asks := map[string]bool{}
	for _, fd := range fields(f) {
		k, _ := fd["key"].(string)
		pg, _ := fd["page"].(string)
		asks[k] = !(pg != "" && skipped[pg]) && visibleNow(fd, all)
	}
	defs := formFieldDefs(f)
	return s.checkLists(ctx, slices.DeleteFunc(defs, func(x store.DataField) bool { return !asks[x.Key] }), data, held)
}

// checkDataLists checks data that came without a form against the case data.
func (s *Service) checkDataLists(ctx context.Context, m *store.CaseModel, data, held map[string]any) error {
	if m == nil {
		return nil
	}
	return s.checkLists(ctx, m.Data, data, held)
}

// asTheForm is the case data with the choices as wide as the form that was
// answered and checked: it may take them from a list or let people write.
func asTheForm(m *store.CaseModel, f *store.Form) *store.CaseModel {
	if m == nil || f == nil {
		return m
	}
	var widen func(fs, by []store.DataField) []store.DataField
	widen = func(fs, by []store.DataField) []store.DataField {
		out := slices.Clone(fs)
		for i := range out {
			for _, x := range by {
				if x.Key == out[i].Key {
					out[i].Other = out[i].Other || x.Other || x.From != nil
					out[i].Columns = widen(out[i].Columns, x.Columns)
				}
			}
		}
		return out
	}
	x := *m
	x.Data = widen(m.Data, formFieldDefs(f))
	return &x
}

// checkSources refuses fields that take choices from a list that is not
// there, or let them depend on something that cannot be.
func (s *Service) checkSources(ctx context.Context, defs []store.DataField) error {
	var check func(fs, outer []store.DataField) error
	check = func(fs, outer []store.DataField) error {
		around := append(slices.Clone(outer), fs...)
		for _, x := range fs {
			if x.Form != "" { // a question: looked at when its form was saved
				continue
			}
			if err := check(x.Columns, around); err != nil {
				return err
			}
			if x.From == nil {
				continue
			}
			var l List
			if err := s.S.GetDoc(ctx, "list", x.From.List, &l); errors.Is(err, store.ErrNotFound) {
				return invalid("%s: choose the list its choices come from", x.Label)
			} else if err != nil {
				return err
			}
			if x.From.Within == "" {
				continue
			}
			i := slices.IndexFunc(around, func(y store.DataField) bool { return y.Key == x.From.Within })
			if i < 0 || around[i].From == nil || l.Parent == "" || around[i].From.List != l.Parent {
				return invalid("%s: choose again which field its choices depend on", x.Label)
			}
		}
		return nil
	}
	return check(defs, nil)
}

// ---- also fill in

// fillShown writes what a chosen entry brings along into the fields people
// only read. Fields people may change are filled by the page: there the person
// has the last word. It gives back the keys it wrote.
func (s *Service) fillShown(ctx context.Context, fs []map[string]any, now, was []spot) (map[string]bool, error) {
	wrote := map[string]bool{}
	reads, types := map[string]bool{}, map[string]string{}
	for _, fd := range fs {
		k, _ := fd["key"].(string)
		types[k], _ = fd["type"].(string)
		reads[k], _ = fd["readOnly"].(bool)
		if fd["type"] == "table" {
			if _, err := s.fillShown(ctx, subFields(fd, "columns"), rowsAt(now, k), rowsAt(was, k)); err != nil {
				return nil, err
			}
		}
	}
	for _, fd := range fs {
		k, _ := fd["key"].(string)
		c := choiceFrom(fd)
		if c == nil || len(c.Fill) == 0 {
			continue
		}
		_, d, err := s.list(ctx, c.List)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		for col, to := range c.Fill {
			if !reads[to] {
				continue
			}
			had := map[string]bool{} // the same choice brought the same value before
			for _, p := range was {
				if !emptyValue(p.row[to]) {
					had[asJSON([]any{p.row[k], p.row[to]})] = true
				}
			}
			for _, p := range now {
				if had[asJSON([]any{p.row[k], p.row[to]})] {
					continue
				}
				wrote[to] = true
				delete(p.row, to)
				if code, one := p.row[k].(string); one && d != nil {
					if e := d.get(code); e != nil {
						if v := fitting(e.Values[col], types[to]); v != nil {
							p.row[to] = v
						}
					}
				}
			}
		}
	}
	return wrote, nil
}

var oneDay = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// fitting is what a column of an entry becomes in a field of this type, nil
// when it does not fit: the same as fits in choice.ts, which shows it.
func fitting(v any, typ string) any {
	s := ""
	switch x := v.(type) {
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		s = x
	}
	if s == "" {
		return nil
	}
	switch typ {
	case "number", "money":
		if n, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n
		}
		return nil
	case "date":
		if !oneDay.MatchString(s) {
			return nil
		}
	}
	return s
}

// ---- names kept on the case

// versionChoices are the fields of a version that take choices from a list.
type versionChoices struct {
	fed  map[string]string      // path -> list
	uses map[string]bool        // every list: two forms can have a field of one name with different ones
	open map[string]*openChoice // the lists in forms filled in by whoever opened the case
}

// openChoice is what of a list may be read without an account.
type openChoice struct {
	cols map[string]bool // brought along by a choice
	only map[string]bool // the entries offered; nil: all of them
}

// fedBy says which fields of a version hold codes of which list, in the case
// data and in every form its cases work with.
func (s *Service) fedBy(ctx context.Context, versionID string) map[string]string {
	if x := s.choicesIn(ctx, versionID); x != nil {
		return x.fed
	}
	return nil
}

func (s *Service) choicesIn(ctx context.Context, versionID string) *versionChoices {
	k := s.tkey(ctx, versionID)
	s.lists.mu.Lock()
	x := s.lists.vers[k]
	s.lists.mu.Unlock()
	if x != nil {
		return x
	}
	p, v, err := s.Process(ctx, versionID)
	if err != nil {
		return nil
	}
	x = &versionChoices{fed: map[string]string{}, uses: map[string]bool{}, open: map[string]*openChoice{}}
	take := func(path, _ string, c store.ChoiceFrom) { x.fed[path], x.uses[c.List] = c.List, true }
	theirs := map[string]bool{} // forms of the person who opened the case
	for _, n := range p.Nodes {
		if strings.Contains(n.Ext["assignee"], "initiator") {
			theirs[n.Ext["form"]] = true
			if b := s.bindingOf(ctx, v.ID, n.ID); b != nil {
				theirs[b.FormKey] = true
			}
		}
	}
	for _, key := range s.formKeys(ctx, p, v) {
		f, err := s.FormOf(ctx, v.ID, key)
		if err != nil {
			continue
		}
		defs := formFieldDefs(f)
		eachFed(defs, "", "", take)
		if theirs[key] {
			eachFed(defs, "", "", func(_, _ string, c store.ChoiceFrom) { x.open[c.List] = x.open[c.List].with(c) })
		}
	}
	for _, key := range extraForms(v.Model) { // the answers are no case data, but the lists are asked
		if f, err := s.FormOf(ctx, v.ID, key); err == nil {
			eachFed(formFieldDefs(f), "", "", func(_, _ string, c store.ChoiceFrom) { x.uses[c.List] = true })
		}
	}
	if v.Model != nil {
		eachFed(v.Model.Data, "", "", take)
	}
	if v.Status == store.Published || v.Status == store.Deprecated || v.Status == store.Archived { // it does not change any more
		s.lists.mu.Lock()
		if s.lists.vers == nil || len(s.lists.vers) > 2000 {
			s.lists.vers = map[string]*versionChoices{}
		}
		s.lists.vers[k] = x
		s.lists.mu.Unlock()
	}
	return x
}

func (o *openChoice) with(c store.ChoiceFrom) *openChoice {
	fresh := o == nil
	if fresh {
		o = &openChoice{cols: map[string]bool{}}
	}
	for col := range c.Fill {
		o.cols[col] = true
	}
	if len(c.Only) == 0 {
		o.only = nil
	} else if fresh || o.only != nil {
		if o.only == nil {
			o.only = map[string]bool{}
		}
		for _, code := range c.Only {
			o.only[code] = true
		}
	}
	return o
}

// PublicChoices offers the entries of a list to somebody without an account:
// only of lists the forms open to the public ask for, and only what they show.
func (s *Service) PublicChoices(ctx context.Context, key string, q ChoiceAsk) (*ChoicePage, error) {
	seen := map[string]bool{}
	for _, o := range s.offers(ctx) {
		if seen[o.Process] {
			continue
		}
		seen[o.Process] = true
		vs, err := s.S.ListVersions(ctx, o.Process)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if v.Status == store.Draft {
				continue
			}
			x := s.choicesIn(ctx, v.ID)
			if x == nil || x.open[key] == nil {
				continue
			}
			may := x.open[key]
			q.Cols = slices.DeleteFunc(q.Cols, func(c string) bool { return !may.cols[c] })
			if may.only != nil {
				q.Codes = slices.DeleteFunc(q.Codes, func(c string) bool { return !may.only[c] })
				if len(q.Only) == 0 {
					q.Only = slices.Collect(maps.Keys(may.only))
				}
				if q.Only = slices.DeleteFunc(q.Only, func(c string) bool { return !may.only[c] }); len(q.Only) == 0 {
					q.Limit = -1
				}
			}
			return s.choices(ctx, key, q)
		}
	}
	return nil, ErrForbidden
}

// formKeys are the forms the cases of a version work with.
func (s *Service) formKeys(ctx context.Context, p *bpmn.Process, v *store.Version) []string {
	set := map[string]bool{}
	for _, n := range p.Nodes {
		for _, k := range stepForms(n) {
			set[k] = true
		}
	}
	if bs, err := s.S.GetBindings(ctx, v.ID); err == nil {
		for _, b := range bs {
			set[b.FormKey] = true
		}
	}
	if v.Model != nil {
		for _, a := range v.Model.Actions {
			set[a.FormKey] = true
		}
	}
	delete(set, "")
	return slices.Sorted(maps.Keys(set))
}

// codesAt are the codes the data holds at a path.
func codesAt(vars map[string]any, path string) (out []string) {
	k, rest, deeper := strings.Cut(path, ".")
	if !deeper {
		return codesOf(vars[k])
	}
	rows, _ := vars[k].([]any)
	for _, r := range rows {
		if m, ok := r.(map[string]any); ok {
			out = append(out, codesAt(m, rest)...)
		}
	}
	return out
}

// noteLabels keeps the names of what the case holds from lists, as they were
// when chosen, and forgets those of what it does not hold any more.
func (s *Service) noteLabels(ctx context.Context, c *store.Case) error {
	if c.Instance == nil {
		return nil
	}
	out := map[string]map[string]string{}
	for path, list := range s.fedBy(ctx, c.VersionID) {
		for _, code := range codesAt(c.Instance.Vars, path) {
			name := c.Labels[list][code]
			if name == "" {
				_, d, err := s.list(ctx, list)
				if errors.Is(err, store.ErrNotFound) {
					break
				}
				if err != nil {
					return err
				}
				e := d.get(code)
				if e == nil {
					continue
				}
				name = e.Label
			}
			if out[list] == nil {
				out[list] = map[string]string{}
			}
			out[list][code] = name
		}
	}
	if c.Labels = out; len(out) == 0 {
		c.Labels = nil
	}
	return nil
}

// namesAt are the choices the data holds at a path, with the names the case
// kept, or those the list has now.
func (s *Service) namesAt(ctx context.Context, c *store.Case, vars map[string]any, path, list string) []store.Option {
	out, seen := []store.Option{}, map[string]bool{}
	var d *listData
	for _, code := range codesAt(vars, path) {
		if seen[code] {
			continue
		}
		seen[code] = true
		name := c.Labels[list][code]
		if name == "" && d == nil {
			if _, d, _ = s.list(ctx, list); d == nil {
				d = newListData("", nil)
			}
		}
		if name == "" {
			if e := d.get(code); e != nil {
				name = e.Label
			}
		}
		if name != "" {
			out = append(out, store.Option{Value: code, Label: name})
		}
	}
	return out
}

// listOptions are all entries of a list as choices, when it is not too long.
func (s *Service) listOptions(ctx context.Context, list string, most int) []store.Option {
	_, d, err := s.list(ctx, list)
	if err != nil || len(d.rows) > most {
		return nil
	}
	out := make([]store.Option, len(d.rows))
	for i, e := range d.rows {
		out[i] = store.Option{Value: e.Code, Label: e.Label}
	}
	return out
}

// listWords are the entries of a list for cells typed by people: the code for
// every code and name in small letters, "" for a name of two entries, and the
// choices for the page unless there are very many. An entry that is not in
// use is found by its code only, so that the check can say what is wrong.
func (s *Service) listWords(ctx context.Context, c *store.ChoiceFrom) (map[string]string, []store.Option, error) {
	words, opts := map[string]string{}, []store.Option{}
	l, d, err := s.list(ctx, c.List)
	if errors.Is(err, store.ErrNotFound) {
		return words, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	only, today := setOf(c.Only), s.today(ctx)
	for i := range d.rows {
		e := &d.rows[i]
		if !e.inUse(l, today, 0) || len(only) > 0 && !only[e.Code] {
			continue
		}
		opts = append(opts, store.Option{Value: e.Code, Label: e.Label})
		name := strings.ToLower(strings.TrimSpace(e.Label))
		if _, twice := words[name]; twice {
			words[name] = ""
		} else {
			words[name] = e.Code
		}
	}
	for _, e := range d.rows { // a code is always a code
		words[strings.ToLower(e.Code)] = e.Code
	}
	for _, e := range d.rows {
		words[e.Code] = e.Code
	}
	if len(opts) > 1000 {
		opts = nil
	}
	return words, opts, nil
}

// NamedFields gives the fields of a case the names of what vars hold from
// lists. vars are those the person may see: a name tells as much as a code.
func (s *Service) NamedFields(ctx context.Context, c *store.Case, vars map[string]any, fs []store.DataField) []store.DataField {
	fed := s.fedBy(ctx, c.VersionID)
	if len(fed) == 0 {
		return fs
	}
	var walk func(fs []store.DataField, path string) []store.DataField
	walk = func(fs []store.DataField, path string) []store.DataField {
		out := slices.Clone(fs)
		for i := range out {
			p := path + out[i].Key
			if list := fed[p]; list != "" {
				out[i].Options = slices.Clone(out[i].Options)
				for _, o := range s.namesAt(ctx, c, vars, p, list) {
					if !slices.ContainsFunc(out[i].Options, func(x store.Option) bool { return x.Value == o.Value }) {
						out[i].Options = append(out[i].Options, o)
					}
				}
			}
			out[i].Columns = walk(out[i].Columns, p+".")
		}
		return out
	}
	return walk(fs, "")
}

// NamedForm does the same for a form somebody opens.
func (s *Service) NamedForm(ctx context.Context, c *store.Case, vars map[string]any, f *store.Form) *store.Form {
	if f == nil || len(s.fedBy(ctx, c.VersionID)) == 0 {
		return f
	}
	x := *f
	x.Schema = ownCopy(f.Schema)
	var walk func(fs []map[string]any, path string)
	walk = func(fs []map[string]any, path string) {
		for _, fd := range fs {
			p := path + fmt.Sprint(fd["key"])
			if from := choiceFrom(fd); from != nil {
				opts := []any{}
				for _, o := range s.namesAt(ctx, c, vars, p, from.List) {
					opts = append(opts, map[string]any{"value": o.Value, "label": o.Label})
				}
				fd["options"] = opts
			}
			walk(subFields(fd, "columns"), p+".")
		}
	}
	walk(fields(&x), "")
	return &x
}
