package app

// Cases of one case type from a file. A row opens a case with its data, and
// when the first step is the form of whoever opens the case it can be sent
// with it. A row that finds its case by a field corrects the data of the case.
//
// The key of the target is "cases:<case type>" or "cases:<case type>@<app>".

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	dataCol       = "data." // before the key of a field of the case data
	maxImportCase = 1000    // each one starts a flow
)

func init() {
	importKinds["cases"] = (*Service).caseTarget
	importLists = append(importLists, (*Service).caseTargets)
}

func mayImportCases(by Actor) bool { return superuser(by) || by.Has(RoleDesigner) }

func (s *Service) caseTargets(ctx context.Context, by Actor) ([]ImportChoice, error) {
	if !mayImportCases(by) {
		return nil, nil
	}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	var out []ImportChoice
	for _, p := range ps {
		apps := s.opensIn(ctx, by, p.Key)
		for _, a := range apps {
			out = append(out, ImportChoice{Key: "cases:" + p.Key + "@" + a, Name: firstNonEmpty(p.Name, p.Key), App: firstNonEmpty(s.liveApps(ctx)[a].content.Name.String(), a), Kind: "cases"})
		}
		if v, err := s.ResolveVersion(ctx, p.Key, 0); len(apps) == 0 && err == nil && v != nil {
			if a := s.TypeAccess(ctx, by, p.Key); a.Can("work") && a.Allows("create") {
				out = append(out, ImportChoice{Key: "cases:" + p.Key, Name: firstNonEmpty(p.Name, p.Key), Kind: "cases"})
			}
		}
	}
	return out, nil
}

func (s *Service) caseTarget(ctx context.Context, by Actor, ref string) (*ImportTarget, error) {
	key, app, _ := strings.Cut(ref, "@")
	if !mayImportCases(by) {
		return nil, ErrForbidden
	}
	if app != "" {
		var err error
		if ctx, err = s.EnterApp(ctx, by, app, false); err != nil {
			return nil, err
		}
	}
	p, err := s.S.GetProcess(ctx, key)
	if err != nil {
		return nil, err
	}
	if a := s.TypeAccess(ctx, by, key); !a.Can("work") || !a.Allows("create") {
		return nil, fmt.Errorf("%w: you cannot open %s cases", ErrForbidden, key)
	}
	vs, err := s.importVersions(ctx, key)
	if err != nil {
		return nil, err
	}
	t := &ImportTarget{Name: firstNonEmpty(p.Name, key), Max: maxImportCase, Fields: []ImportField{
		{Key: "number", Label: "Case number", Th: "เลขที่เรื่อง", Type: "text", Names: []string{"เลขที่", "number", "case no"}},
		{Key: "title", Label: "Title", Th: "ชื่อเรื่อง", Type: "text", Names: []string{"เรื่อง", "title", "subject"}},
	}, Keys: []string{"number"}}
	var fs []ImportField
	t.Sends = true
	for i, v := range vs {
		more, err := s.caseImportFields(ctx, by, v)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			fs = more
		} else {
			fs = joinFields(fs, more)
		}
		f, own := s.firstForm(ctx, v)
		t.Sends = t.Sends && own && f != nil
	}
	t.Fields = append(t.Fields, fs...)
	for _, f := range fs {
		if f.Type != "choices" && f.Type != "bool" {
			t.Keys = append(t.Keys, f.Key)
		}
	}
	if s.pinned(ctx, app, key) == nil {
		t.Years = s.yearsOf(ctx, key)
	}
	t.Check = func(_ context.Context, by Actor, j *ImportJob, rows []*ImportRow) error {
		return s.checkCaseRows(ctx, by, key, t, j, rows)
	}
	t.Save = func(_ context.Context, by Actor, j *ImportJob, rows []*ImportRow) error {
		s.saveCaseRows(ctx, by, key, j, rows)
		return nil
	}
	return t, nil
}

// importVersions are the versions new cases of an import can run on: with
// rules in the app, each row gets its own.
func (s *Service) importVersions(ctx context.Context, key string) ([]*store.Version, error) {
	p := s.pinned(ctx, engine.AppOf(ctx), key)
	if p == nil {
		v, err := s.versionFor(ctx, key, 0, nil)
		return []*store.Version{v}, err
	}
	var out []*store.Version
	for _, x := range p.Each() {
		v, err := s.S.GetVersion(ctx, x.VersionID)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// joinFields adds the fields of another version. Only what every version needs
// is needed in every row; the form of the row says the rest.
func joinFields(a, b []ImportField) []ImportField {
	at := map[string]int{}
	for i := range a {
		at[a[i].Key] = i
		if !slices.ContainsFunc(b, func(f ImportField) bool { return f.Key == a[i].Key && f.Required }) {
			a[i].Required = false
		}
	}
	for _, f := range b {
		i, ok := at[f.Key]
		if !ok {
			f.Required = false
			a = append(a, f)
			continue
		}
		have := map[string]bool{}
		for _, o := range a[i].Options {
			have[o.Value] = true
		}
		a[i].Options = slices.Clip(a[i].Options)
		for _, o := range f.Options {
			if !have[o.Value] {
				a[i].Options = append(a[i].Options, o)
			}
		}
		if a[i].words != nil {
			for w, code := range f.words {
				if _, ok := a[i].words[w]; !ok {
					a[i].words[w] = code
				}
			}
		}
		a[i].other = a[i].other || f.other
	}
	return a
}

// yearsOf are the fiscal years with a published version, the newest first.
func (s *Service) yearsOf(ctx context.Context, key string) (out []int) {
	vs, _ := s.S.ListVersions(ctx, key)
	for _, v := range vs {
		if v.Status == store.Published && v.FiscalYear > 0 && !slices.Contains(out, v.FiscalYear) {
			out = append(out, v.FiscalYear)
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

// firstForm is the form of the first step; own says that whoever opens the
// case fills it in and need not prove who they are.
func (s *Service) firstForm(ctx context.Context, v *store.Version) (*store.Form, bool) {
	p, _, err := s.Process(ctx, v.ID)
	if err != nil {
		return nil, false
	}
	n := firstStep(p)
	if n == nil {
		return nil, false
	}
	key, b := n.Ext["form"], s.bindingOf(ctx, v.ID, n.ID)
	if b != nil && b.FormKey != "" {
		key = b.FormKey
	}
	if key == "" {
		return nil, false
	}
	f, err := s.FormOf(ctx, v.ID, key)
	if err != nil {
		return nil, false
	}
	return f, strings.Contains(n.Ext["assignee"], "initiator") && (b == nil || !b.Confirm)
}

// caseImportFields are the case data one cell can hold, without what is
// worked out and what the person may not see or fill in.
func (s *Service) caseImportFields(ctx context.Context, by Actor, v *store.Version) ([]ImportField, error) {
	form, _ := s.firstForm(ctx, v)
	defs := slices.Clone(s.CaseFields(ctx, v))
	need, formKey := map[string]bool{}, ""
	if form != nil {
		formKey = form.Key
		for _, d := range formFieldDefs(form) {
			if i := slices.IndexFunc(defs, func(x store.DataField) bool { return x.Key == d.Key }); i < 0 {
				defs = append(defs, d)
			} else if d.From != nil || d.Type == "multiselect" { // the form decides where its choices come from
				defs[i].Type, defs[i].From, defs[i].Other = d.Type, d.From, d.Other
			}
		}
		for _, fd := range fields(form) {
			k, _ := fd["key"].(string)
			if need[k], _ = fd["required"].(bool); fd["visibleIf"] != nil || fd["page"] != nil {
				need[k] = false // perhaps not asked; the form says so row by row
			}
			if calc, _ := fd["calc"].(string); strings.TrimSpace(calc) != "" {
				defs = slices.DeleteFunc(defs, func(x store.DataField) bool { return x.Key == k })
			}
		}
	}
	rules := []map[string]*fieldRule{s.fieldRules(ctx, v.ID, ""), s.fieldRules(ctx, v.ID, formKey)}
	closed := func(k string) bool {
		return !superuser(by) && slices.ContainsFunc(rules, func(m map[string]*fieldRule) bool {
			r := m[k]
			return r != nil && (anyOf(by, r.hidden) || anyOf(by, r.readOnly) || r.mask && !anyOf(by, r.unmask))
		})
	}
	var out []ImportField
	for _, d := range defs {
		if d.Calc != "" || systemVars[d.Key] || closed(d.Key) {
			continue
		}
		f := ImportField{Key: dataCol + d.Key, Label: d.In(langOf(ctx)).Label, Options: d.Options, Required: need[d.Key], Names: []string{d.Key, d.Label, d.LabelEn}}
		switch d.Type {
		case "text", "textarea", "longtext", "email", "phone", "":
			f.Type, f.Options = "text", nil
		case "number", "money", "integer", "percent":
			f.Type = "number"
		case "date":
			f.Type = "date"
		case "boolean", "checkbox", "consent":
			f.Type = "bool"
		case "enum", "select", "radio":
			if f.Type = "choice"; len(d.Options) == 0 && d.From == nil {
				f.Type = "text"
			}
		case "multiselect":
			f.Type = "choices"
		case "org":
			f.Type = "choice"
			os, err := s.S.ListOrgs(ctx)
			if err != nil {
				return nil, err
			}
			for _, o := range os {
				if o.Active {
					f.Options = append(f.Options, store.Option{Value: o.Code, Label: o.Name})
				}
			}
		case "user":
			f.Type = "choice"
			us, err := s.S.ListUsers(ctx)
			if err != nil {
				return nil, err
			}
			for _, u := range us {
				if u.Works(s.Now()) {
					f.Options = append(f.Options, store.Option{Value: u.ID, Label: firstNonEmpty(u.Name, u.ID)})
				}
			}
		default: // tables, files and the like do not fit one cell
			continue
		}
		if d.From != nil && (f.Type == "choice" || f.Type == "choices") {
			var err error
			if f.words, f.Options, err = s.listWords(ctx, d.From); err != nil {
				return nil, err
			}
			f.other = d.Other
		}
		out = append(out, f)
	}
	return out, nil
}

type caseIntake struct {
	c     *store.Case
	title string
	vars  map[string]any
}

// caseVars is what the row fills, as the form would send it.
func (r *ImportRow) caseVars() map[string]any {
	out := map[string]any{}
	for k, v := range r.Values {
		if d, ok := strings.CutPrefix(k, dataCol); ok {
			if l, many := v.([]string); many {
				xs := make([]any, len(l))
				for i, x := range l {
					xs[i] = x
				}
				v = xs
			}
			out[d] = v
		}
	}
	return out
}

func (s *Service) checkCaseRows(ctx context.Context, by Actor, key string, t *ImportTarget, j *ImportJob, rows []*ImportRow) error {
	if j.Send && !t.Sends {
		return invalid("the first step of this case type cannot be sent by an import")
	}
	if j.Year != 0 && !slices.Contains(t.Years, j.Year) {
		return invalid("there is no version for this fiscal year")
	}
	type version struct {
		*store.Version
		form  *store.Form
		takes map[string]bool // the fields its cases have, for this person
	}
	pin, at := s.pinned(ctx, engine.AppOf(ctx), key), map[string]*version{}
	ask := &PickAsk{}
	if pin != nil {
		ask = s.pickAsks(ctx, pin)
	}
	versionOf := func(vars map[string]any) (*version, error) { // the one the case will be opened on
		id := ""
		if pin != nil {
			id = s.picked(ctx, pin, vars, j.Year)
		}
		if at[id] != nil {
			return at[id], nil
		}
		v, err := s.versionFor(ctx, key, j.Year, vars)
		if err != nil {
			return nil, err
		}
		fs, err := s.caseImportFields(ctx, by, v)
		if err != nil {
			return nil, err
		}
		x := &version{Version: v, takes: map[string]bool{}}
		x.form, _ = s.firstForm(ctx, v)
		for _, f := range fs {
			x.takes[strings.TrimPrefix(f.Key, dataCol)] = true
		}
		at[id] = x
		return x, nil
	}
	find, err := s.caseFinder(ctx, key, j)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if len(r.Problems) > 0 {
			continue
		}
		hit := find(r)
		switch {
		case len(hit) > 1:
			r.Refuse("%s: %s", t.field(j.Key).Label, "more than one case has this value")
			continue
		case len(hit) == 0 && j.Key == "number":
			r.Refuse("%s: %s: %s", t.field(j.Key).Label, "there is no case with this number", r.Text("number"))
			continue
		case len(hit) == 1:
			s.checkCaseChange(ctx, by, hit[0], r)
			continue
		}
		r.Does = "add"
		if r.Has("number") {
			r.Refuse("%s: %s", t.field("number").Label, "new cases get their number from the system")
			continue
		}
		written := r.caseVars()
		j.fillDefaults(t, r)
		x := &caseIntake{title: r.Text("title"), vars: r.caseVars()}
		r.Name, r.Ref = x.title, x
		v, err := versionOf(x.vars)
		if err != nil {
			return err
		}
		if err := ask.answered(x.vars); err != nil {
			r.refuseErr(err)
			continue
		}
		for _, k := range slices.Sorted(maps.Keys(x.vars)) {
			if v.takes[k] || pin == nil || pin.Pick != nil && (k == pin.Pick.Kind || k == pin.Pick.Amount) {
				continue
			}
			if _, ok := written[k]; ok {
				r.Refuse("%s: %s", t.field(dataCol+k).Label, "the version this case runs on does not have this field")
			}
			delete(x.vars, k) // what stands in for an empty cell is meant for the others
		}
		if len(r.Problems) == 0 && v.form != nil {
			f := v.form
			if !j.Send { // the step stays open: what is missing is filled in there
				f = onlyGiven(v.form, x.vars)
			}
			if err := s.checkForm(ctx, v.ID, f, x.vars, nil, nil); err != nil {
				r.refuseErr(err)
				continue
			}
		}
		if len(r.Problems) == 0 {
			if err := applyData(v.Model, map[string]any{}, maps.Clone(x.vars)); err != nil {
				r.refuseErr(err)
			}
		}
	}
	if !j.Send { // so that the engine does not ask for them either
		for i := range t.Fields {
			t.Fields[i].Required = false
		}
	}
	return nil
}

// onlyGiven is a form with the questions the row answers, none of them needed.
func onlyGiven(f *store.Form, vars map[string]any) *store.Form {
	var fs []any
	for _, fd := range fields(f) {
		k, _ := fd["key"].(string)
		if _, ok := vars[k]; ok {
			x := maps.Clone(fd)
			delete(x, "required")
			fs = append(fs, x)
		}
	}
	return &store.Form{Key: f.Key, Schema: map[string]any{"fields": fs}}
}

// caseFinder gives the cases a row stands for.
func (s *Service) caseFinder(ctx context.Context, key string, j *ImportJob) (func(*ImportRow) []*store.Case, error) {
	if j.Key == "" {
		return func(*ImportRow) []*store.Case { return nil }, nil
	}
	no := false
	cs, err := s.reader().FindCases(ctx, store.CaseFilter{ProcessKey: key, App: engine.AppOf(ctx), Test: &no})
	if err != nil {
		return nil, err
	}
	by := map[string][]*store.Case{}
	for _, c := range cs {
		if c.App != engine.AppOf(ctx) {
			continue
		}
		v := any(c.Number)
		if d, ok := strings.CutPrefix(j.Key, dataCol); ok {
			if c.Instance == nil {
				continue
			}
			v = c.Instance.Vars[d]
		} else if j.Key == "title" {
			v = c.Title
		}
		if v != nil && v != "" {
			k := strings.ToUpper(fmt.Sprint(v))
			by[k] = append(by[k], c)
		}
	}
	return func(r *ImportRow) []*store.Case { return by[strings.ToUpper(fmt.Sprint(r.Values[j.Key]))] }, nil
}

func (s *Service) checkCaseChange(ctx context.Context, by Actor, c *store.Case, r *ImportRow) {
	r.Does, r.Name = "update", strings.TrimSpace(c.Number+" "+c.Title)
	if !s.Access(ctx, by, c).Can("manage") { // says no more than that it is there
		r.Name = ""
		r.Refuse("%s", "you may not correct this case")
		return
	}
	if c.IsClosed() {
		r.Refuse("%s: %s", "the case is closed", c.Number)
		return
	}
	vars := r.caseVars()
	for k, v := range vars {
		if sameJSON(c.Instance.Vars[k], v) {
			delete(vars, k)
		}
	}
	if len(vars) == 0 {
		r.Does = "same"
		return
	}
	r.Ref = &caseIntake{c: c, vars: vars}
	for _, k := range slices.Sorted(maps.Keys(vars)) { // the forms of this case's own version
		for _, f := range s.formsAsking(ctx, c.VersionID, k) {
			if err := s.checkForm(ctx, c.VersionID, onlyGiven(f, map[string]any{k: vars[k]}), map[string]any{k: vars[k]}, c.Instance.Vars, nil); err != nil {
				r.refuseErr(err)
				return
			}
		}
	}
	if v, err := s.S.GetVersion(ctx, c.VersionID); err == nil {
		if err := applyData(v.Model, c.Instance.Vars, maps.Clone(vars)); err != nil {
			r.refuseErr(err)
		}
	}
}

// formsAsking are the forms of a version with a question for a field.
func (s *Service) formsAsking(ctx context.Context, versionID, key string) (out []*store.Form) {
	var keys []string
	if p, _, err := s.Process(ctx, versionID); err == nil {
		for _, n := range p.Nodes {
			keys = append(keys, stepForms(n)...)
		}
	}
	bs, _ := s.S.GetBindings(ctx, versionID)
	for _, b := range bs {
		keys = append(keys, b.FormKey)
	}
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		if k == "" {
			continue
		}
		f, err := s.FormOf(ctx, versionID, k)
		if err == nil && slices.ContainsFunc(fields(f), func(fd map[string]any) bool { return fd["key"] == key }) {
			out = append(out, f)
		}
	}
	return out
}

// saveCaseRows saves case by case: one that fails takes no other with it.
func (s *Service) saveCaseRows(ctx context.Context, by Actor, key string, j *ImportJob, rows []*ImportRow) {
	for _, r := range rows {
		x := r.Ref.(*caseIntake)
		var err error
		if x.c != nil {
			_, err = s.SetVars(ctx, by, x.c.ID, x.vars, "Import from a file")
		} else {
			err = s.tx(ctx, func(ctx context.Context) error {
				c, err := s.StartCase(ctx, by, StartInput{ProcessKey: key, FiscalYear: j.Year, Title: x.title, Vars: maps.Clone(x.vars)})
				if err != nil || !j.Send {
					return err
				}
				ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
				if err != nil {
					return err
				}
				for _, w := range steps(ws) {
					if w.Assignee == by.ID && (w.Status == store.WorkOpen || w.Status == store.WorkClaimed) {
						_, err = s.Complete(ctx, by, w.ID, maps.Clone(x.vars))
						return err
					}
				}
				return invalid("the first step of this case type cannot be sent by an import")
			})
		}
		if err != nil {
			r.refuseErr(err)
		}
	}
}
