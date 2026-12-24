package app

// One place decides what of a case leaves the server: lists, linked cases,
// events, files and dashboards all go through here.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ViewCase loads a case the caller may view.
func (s *Service) ViewCase(ctx context.Context, by Actor, caseID string) (*store.Case, error) {
	return s.viewCase(ctx, by, caseID)
}

// Viewer hides case data from one person over many cases. The rules of a
// version are read once. Lists and totals show no logged field, so that
// opening the case stays the only way to see it (and leaves a trace).
type Viewer struct {
	s     *Service
	by    Actor
	rules map[string]map[string]*fieldRule
	as    map[string]Actor            // the person inside each app
	orgs  *caseOrgs                   // read when a fact about an organisation is asked for
	nums  map[string]*numbersOf       // how the figures of a version are worked out
	kinds map[string][]*store.Version // the versions of a case type, read once
	whole bool                        // the cases come with all their data: what they do not hold yet may be worked out
	calcs map[calcAt]calcIs           // what was worked out, a case is asked for the same field many times
}

func (v *Viewer) in(ctx context.Context, app string) Actor {
	if app == "" {
		return v.by
	}
	a, ok := v.as[app]
	if !ok {
		a = v.s.inApp(ctx, v.by, app)
		v.as[app] = a
	}
	return a
}

func (s *Service) Viewer(by Actor) *Viewer {
	return &Viewer{s: s, by: by, rules: map[string]map[string]*fieldRule{}, as: map[string]Actor{}}
}

// Field returns one value of the case data as this person may see it.
func (v *Viewer) Field(ctx context.Context, c *store.Case, key string) any {
	if c.Instance == nil {
		return nil
	}
	val := c.Instance.Vars[key]
	if val != nil && (contains(v.s.openVotes(ctx, c, &FieldView{}), key) || contains(v.s.hidePoints(ctx, v.by, c, &FieldView{}), key)) {
		return nil // secret until everybody has answered; points stay with who may read them
	}
	if rows := roundsIn(map[string]any{key: val}); rows != nil {
		val = v.rounds(ctx, c, rows[key])
	}
	return v.show(v.in(ctx, c.App), v.of(ctx, c.VersionID)[key], val)
}

func (v *Viewer) of(ctx context.Context, versionID string) map[string]*fieldRule {
	if superuser(v.by) {
		return nil
	}
	r, ok := v.rules[versionID]
	if !ok {
		r = v.s.fieldRules(ctx, versionID, "")
		v.rules[versionID] = r
	}
	return r
}

func (v *Viewer) show(by Actor, r *fieldRule, val any) any {
	switch {
	case r == nil || val == nil:
		return val
	case anyOf(by, r.hidden), r.logView:
		return nil
	case r.mask && !anyOf(by, r.unmask):
		return maskValue(val)
	}
	return val
}

// rounds shows the answers of a step done in rounds like the fields they are.
func (v *Viewer) rounds(ctx context.Context, c *store.Case, rows []map[string]any) []any {
	rules, who := v.of(ctx, c.VersionID), v.in(ctx, c.App)
	out := make([]any, len(rows))
	for i, r := range rows {
		row := make(map[string]any, len(r))
		for k, x := range r {
			if x = v.show(who, rules[k], x); x != nil {
				row[k] = x
			}
		}
		out[i] = row
	}
	return out
}

// Card is a case as shown in a list or as a linked case: where it is, and
// the data this person may see.
func (v *Viewer) Card(ctx context.Context, c *store.Case) *store.Case {
	out := *c
	out.Labels = nil // names tell as much as the codes
	if c.Instance == nil {
		return &out
	}
	in := *c.Instance
	in.History = nil
	rules, who := v.of(ctx, c.VersionID), v.in(ctx, c.App)
	in.Vars = make(map[string]any, len(c.Instance.Vars))
	for k, val := range c.Instance.Vars {
		if x := v.show(who, rules[k], val); x != nil || val == nil {
			in.Vars[k] = x
		}
	}
	for _, k := range append(v.s.openVotes(ctx, c, &FieldView{}), v.s.hidePoints(ctx, v.by, c, &FieldView{})...) {
		delete(in.Vars, k)
	}
	for t, rows := range roundsIn(in.Vars) {
		in.Vars[t] = v.rounds(ctx, c, rows)
	}
	out.Instance = &in
	return &out
}

// CaseRow is a case in a list with what one looks for there: how far it is,
// who has it and by when.
type CaseRow struct {
	*store.Case
	ProcessID  string    `json:"processId,omitempty"`
	AppID      string    `json:"appId,omitempty"`
	StageName  string    `json:"stageName,omitempty"`
	StageColor string    `json:"stageColor,omitempty"`
	Now        []CaseNow `json:"now"`
}

// CaseNow is one step a case is waiting at.
type CaseNow struct {
	Name  string     `json:"name"`
	Who   string     `json:"who,omitempty"`  // the person who has it
	Role  string     `json:"role,omitempty"` // or the role it waits for
	DueAt *time.Time `json:"dueAt,omitempty"`
}

// CaseRows adds the open work somebody may know of to a page of cases with one
// question to the store.
func (s *Service) CaseRows(ctx context.Context, by Actor, cs []*store.Case) ([]CaseRow, error) {
	out := make([]CaseRow, len(cs))
	if len(cs) == 0 {
		return out, nil
	}
	types, apps := s.idsOf(ctx, store.KindProcess), s.idsOf(ctx, store.KindApp)
	ids, at := make([]string, len(cs)), map[string]int{}
	for i, c := range cs {
		ids[i], at[c.ID] = c.ID, i
		out[i] = CaseRow{Case: c, ProcessID: types.id[c.ProcessKey], AppID: apps.id[c.App], Now: []CaseNow{}}
		if v, err := s.S.GetVersion(ctx, c.VersionID); err == nil && v.Model != nil {
			for _, st := range v.Model.Stages {
				if st.Key == c.Stage {
					out[i].StageName, out[i].StageColor = st.Name, st.Color
				}
			}
		}
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseIDs: ids, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		return nil, err
	}
	people := map[string]string{}
	for _, w := range ws {
		r := &out[at[w.CaseID]]
		if !mayKnow(by, r.Case, w) {
			continue
		}
		if w.Assignee != "" && people[w.Assignee] == "" {
			people[w.Assignee] = s.nameOf(ctx, w.Assignee)
		}
		r.Now = append(r.Now, CaseNow{Name: w.Name, Who: people[w.Assignee], Role: firstNonEmpty(s.roleName(ctx, w.Role), w.Queue), DueAt: w.DueAt})
	}
	// a case that waits for something other than a person
	for i, c := range cs {
		if len(out[i].Now) > 0 || c.Instance == nil {
			continue
		}
		p, _, err := s.Process(ctx, c.VersionID)
		if err != nil {
			continue
		}
		for _, t := range c.Instance.Tokens {
			if n := p.Nodes[t.Node]; n != nil && !t.MIInner {
				out[i].Now = append(out[i].Now, CaseNow{Name: firstNonEmpty(n.Name, n.ID)})
			}
		}
	}
	return out, nil
}

// CaseList is one page of cases the person may view. More is set when there
// may be older ones: ask again with Before = the last case of this page.
type CaseList struct {
	Cases []*store.Case
	More  bool
}

// MaxCasePage is the most cases one list answer holds.
const MaxCasePage = 500

func (s *Service) Cases(ctx context.Context, by Actor, f store.CaseFilter, before string) (*CaseList, error) {
	want := f.Limit
	if want <= 0 || want > MaxCasePage {
		want = MaxCasePage
	}
	if before != "" {
		c, err := s.viewCase(ctx, by, before)
		if err != nil {
			return nil, err
		}
		f.BeforeAt, f.BeforeID = c.CreatedAt, c.ID
	}
	f.Limit = want + 1
	if app := engine.AppOf(ctx); app != "" {
		f.App = app
	}
	return s.casePage(ctx, by, f, want)
}

// Choosable are the cases a "case" field offers: those of this app when the
// case type is a part of it, else those of wherever it lives. The person sees
// only what they may see there.
func (s *Service) Choosable(ctx context.Context, by Actor, process string) (*CaseList, error) {
	if process == "" {
		return nil, invalid("no case type was chosen")
	}
	tests := false
	return s.casePage(ctx, by, store.CaseFilter{ProcessKey: process, App: s.appWith(ctx, process), Test: &tests, Limit: 201}, 200)
}

// appWith is the app of the request when the case type is a part of it.
func (s *Service) appWith(ctx context.Context, process string) string {
	if app := engine.AppOf(ctx); app != "" && s.pinned(ctx, app, process) != nil {
		return app
	}
	return ""
}

func (s *Service) casePage(ctx context.Context, by Actor, f store.CaseFilter, want int) (*CaseList, error) {
	out := &CaseList{Cases: []*store.Case{}}
	v := s.Viewer(by)
	for {
		cs, err := s.S.FindCases(ctx, f)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			if !s.Access(ctx, by, c).Can("view") {
				continue
			}
			if len(out.Cases) == want {
				out.More = true
				return out, nil
			}
			out.Cases = append(out.Cases, v.Card(ctx, c))
		}
		if len(cs) < f.Limit {
			return out, nil
		}
		last := cs[len(cs)-1]
		f.BeforeAt, f.BeforeID = last.CreatedAt, last.ID
	}
}

// LinkedCases returns the parent, the child cases and the related cases
// the person may view.
func (s *Service) LinkedCases(ctx context.Context, by Actor, c *store.Case) (parent *store.Case, kids, related []*store.Case, err error) {
	v := s.Viewer(by)
	see := func(x *store.Case, err error) *store.Case {
		if err != nil || !s.Access(ctx, by, x).Can("view") {
			return nil
		}
		return v.Card(ctx, x)
	}
	if c.ParentID != "" {
		parent = see(s.S.GetCase(ctx, c.ParentID))
	}
	all, err := s.children(ctx, c.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, k := range all {
		if x := see(k, nil); x != nil {
			kids = append(kids, x)
		}
	}
	for _, rid := range c.RelatedIDs {
		if x := see(s.S.GetCase(ctx, rid)); x != nil {
			related = append(related, x)
		}
	}
	return parent, kids, related, nil
}

// CaseEvents returns the engine's events of a case the person may view.
func (s *Service) CaseEvents(ctx context.Context, by Actor, caseID string) ([]*store.EventRec, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	_, fv := s.RedactVars(ctx, by, c, nil, "")
	es, err := s.EventsFor(ctx, by, c, fv)
	if v, verr := s.S.GetVersion(ctx, c.VersionID); err == nil && verr == nil {
		s.CaseWords(ctx, v, nil, es, nil)
	}
	return es, err
}

// EventsFor is CaseEvents for a caller that has already checked the case.
func (s *Service) EventsFor(ctx context.Context, by Actor, c *store.Case, fv FieldView) ([]*store.EventRec, error) {
	no, err := s.Unknown(ctx, by, c)
	if err != nil {
		return nil, err
	}
	es, err := s.S.ListEvents(ctx, c.ID, 5000)
	es = slices.DeleteFunc(es, func(e *store.EventRec) bool { return no[strOf(e.Data["work"])] })
	if len(fv.Hidden)+len(fv.Masked) > 0 {
		for _, e := range es {
			if e.Data != nil {
				e.Data = redactMap(e.Data, fv)
			}
		}
	}
	return es, err
}

// OpenWork returns a work item for its page. can says whether the person may
// do it now; without that, seeing it needs the right to view the case.
func (s *Service) OpenWork(ctx context.Context, by Actor, workID string) (w *store.Work, c *store.Case, can, take bool, err error) {
	if w, err = s.S.GetWork(ctx, workID); err != nil {
		return nil, nil, false, false, err
	}
	if c, err = s.S.GetCase(ctx, w.CaseID); err != nil {
		return nil, nil, false, false, err
	}
	open := w.Status == store.WorkOpen || w.Status == store.WorkClaimed
	can = open && s.canWork(ctx, by, w) && s.poolAllowed(ctx, by, w) && mayKnow(by, c, w)
	take = s.canTake(ctx, by, w)
	if !can && !take && (!s.Access(ctx, by, c).Can("view") || !mayKnow(by, c, w)) {
		return nil, nil, false, false, ErrForbidden
	}
	if !can && w.Draft != nil { // somebody else's unfinished answer
		x := *w
		x.DropDraft()
		w = &x
	}
	return w, c, can, take, nil
}

// hiddenFiles are the files a person may not open: those of documents only
// referenced from fields hidden from them, in every version, and those that
// stood in such a field before they were replaced.
func (s *Service) hiddenFiles(ctx context.Context, by Actor, c *store.Case) map[string]bool {
	return s.hiddenAmong(ctx, by, c, nil)
}

// hiddenAmong is hiddenFiles for who has read the files of the case already.
func (s *Service) hiddenAmong(ctx context.Context, by Actor, c *store.Case, all []*store.FileMeta) map[string]bool {
	out := map[string]bool{}
	if c.Instance == nil || superuser(by) {
		return out
	}
	who := by
	by = s.inApp(ctx, by, c.App)
	hidden := map[string]bool{}
	for k, r := range s.fieldRules(ctx, c.VersionID, "") {
		if r.away(by) {
			hidden[k] = true
		}
	}
	told, err := s.extraAnswers(ctx, c.ID)
	asked := err != nil || len(told) > 0 || s.extraSet(ctx, c) != nil
	if len(hidden) == 0 && !onlyOpen(by, c) && !asked {
		return out
	}
	if fs, err := s.files(); err == nil && all == nil {
		all, _ = fs.FilesOfCases(ctx, []string{c.ID})
	}
	first := map[string]string{} // the first version of each file
	for _, f := range all {
		first[f.ID] = firstNonEmpty(f.Doc, f.ID)
	}
	doc := func(id string) string { return firstNonEmpty(first[id], id) }
	seen := map[string]bool{}
	for k, v := range c.Instance.Vars {
		for _, f := range fileRefs(v) {
			if hidden[k] {
				out[doc(f)] = true
			} else {
				seen[doc(f)] = true
			}
		}
	}
	in := map[string]bool{} // the files of the answers to added tasks
	if asked {
		if err == nil {
			err = s.extraFiles(ctx, who, c, told, func(f string, away bool) {
				in[doc(f)] = true
				if away {
					out[doc(f)] = true
				}
			})
		}
		for _, f := range all {
			if err != nil { // no telling whose they are
				out[doc(f.ID)] = true
			}
		}
	}
	if (len(hidden) > 0 || asked) && slices.ContainsFunc(all, func(f *store.FileMeta) bool { return !out[doc(f.ID)] && !seen[doc(f.ID)] }) {
		was, _ := docs[filePlace](ctx, s, "fileplace", c.ID+"|")
		for _, x := range was {
			if hidden[x.Field] || strings.HasPrefix(x.Field, extraField) && !in[doc(x.File)] { // of an answer that was not sent, or taken out of it
				out[doc(x.File)] = true
			}
		}
	}
	for f := range seen {
		delete(out, f)
	}
	s.secretTalkFiles(ctx, by, c, out)
	for _, f := range all {
		if out[doc(f.ID)] {
			out[f.ID] = true
		}
	}
	return out
}

// parentFor checks the parent a person names when opening a case: it has to
// be a running case they may work on. Naming a parent never replaces the
// right to open the case type itself.
func (s *Service) parentFor(ctx context.Context, by Actor, parentID string) (*store.Case, error) {
	p, err := s.S.GetCase(ctx, parentID)
	if err != nil {
		if isNotFound(err) {
			return nil, invalid("the parent case does not exist")
		}
		return nil, err
	}
	if !s.Access(ctx, by, p).Can("work") {
		return nil, fmt.Errorf("%w: you cannot add a case under this one", ErrForbidden)
	}
	if p.Instance == nil || p.Instance.Status != engine.Running {
		return nil, invalid("case %s is closed", p.Number)
	}
	return p, nil
}

// redactMap returns a copy of audit data without hidden values, at any depth.
func redactMap(m map[string]any, fv FieldView) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		switch {
		case fv.Hidden[k]:
			continue
		case fv.Masked[k] && v != nil:
			v = maskValue(v)
		}
		if x, ok := v.(map[string]any); ok {
			v = redactMap(x, fv)
		}
		out[k] = v
	}
	return out
}

func isSystem(by Actor) bool { return by.system }
