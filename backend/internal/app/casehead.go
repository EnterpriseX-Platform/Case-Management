package app

// The top of the page of a case and its tabs, as the case type names them
// (store.CaseHead, store.CaseTab). What goes to the page is worked out here
// for one reader: a field they may not see is not named, a tab that is not
// theirs is not told of.

import (
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	maxHeadTags  = 6
	maxHeadFacts = 8
	maxHeadCards = 4
	maxHeadSteps = 12
)

// caseTabs are the tabs the page of a case can have.
var caseTabs = []string{"page", "data", "files", "talk", "timeline", "related", "copies", "flow", "scores"}

// headField tells a column every case has from a field of its data: a name
// that is both means the column, unless "data." stands before it.
func headField(k string) (key string, own bool) {
	if f, ok := strings.CutPrefix(k, "data."); ok {
		return f, false
	}
	_, own = listColumns[k]
	return k, own
}

// headFields are the fields named in a head, without the columns every case has.
func headFields(h *store.CaseHead) (out []string) {
	add := func(ks ...string) {
		for _, k := range ks {
			if f, own := headField(k); f != "" && !own && !contains(out, f) {
				out = append(out, f)
			}
		}
	}
	if h == nil {
		return nil
	}
	for _, t := range h.Tags {
		add(t.Field)
	}
	add(h.Facts...)
	for _, c := range h.Cards {
		add(c.Field, c.From, c.To)
		add(c.Span...)
	}
	return out
}

func tooLong(ts ...store.Text) bool {
	return slices.ContainsFunc(ts, func(t store.Text) bool { return len([]rune(t.Th)) > 200 || len([]rune(t.En)) > 200 })
}

// checkHead is the part of ValidateModel about the page of a case. Whether the
// fields are there is asked when the version is published: until then the
// forms that ask them may still be missing.
func checkHead(m *CaseModel, stages map[string]bool) error {
	if h := m.Head; h != nil {
		if len(h.Tags) > maxHeadTags || len(h.Facts) > maxHeadFacts || len(h.Cards) > maxHeadCards || len(h.Strip) > maxHeadSteps {
			return invalid("the head of a case has at most %d tags, %d facts, %d cards and %d steps", maxHeadTags, maxHeadFacts, maxHeadCards, maxHeadSteps)
		}
		for i, t := range h.Tags {
			if t.Field == "" {
				return invalid("tag %d of the head: choose a field", i+1)
			}
			if tooLong(t.Text) {
				return invalid("a text of the head is too long")
			}
		}
		if slices.Contains(h.Facts, "") {
			return invalid("the head of a case names a fact without a field")
		}
		for i, c := range h.Cards {
			n := 0
			for _, is := range []bool{c.Field != "", c.From != "" || c.To != "", len(c.Span) > 0} {
				if is {
					n++
				}
			}
			if n != 1 || (c.From == "") != (c.To == "") || len(c.Span) != 0 && (len(c.Span) != 2 || slices.Contains(c.Span, "")) {
				return invalid("card %d of the head shows one field, or two days", i+1)
			}
			if !validTone(c.Tone) {
				return invalid("card %d of the head: unknown colour %q", i+1, c.Tone)
			}
			if tooLong(c.Label) || len(c.Icon) > 40 {
				return invalid("a text of the head is too long")
			}
		}
		in := map[string]bool{}
		for i, g := range h.Strip {
			if g.Label.String() == "" || tooLong(g.Label) {
				return invalid("step %d of the head needs a name", i+1)
			}
			if len(g.Stages) == 0 {
				return invalid("step %d of the head: choose its stages", i+1)
			}
			for _, k := range g.Stages {
				if !stages[k] {
					return invalid("step %d of the head: unknown stage %q", i+1, k)
				}
				if in[k] {
					return invalid("the stage %q stands in two steps of the head", k)
				}
				in[k] = true
			}
		}
		if h.Print != nil && (h.Print.Report == "" || len(h.Print.Report) > 200) {
			return invalid("choose the report that is made of a case")
		}
		if h.Print != nil && tooLong(h.Print.Label) {
			return invalid("a text of the head is too long")
		}
	}
	there := map[string]bool{}
	for _, t := range m.Tabs {
		if !contains(caseTabs, t.Key) {
			return invalid("the page of a case has no tab %q", t.Key)
		}
		if there[t.Key] {
			return invalid("the tab %q is there twice", t.Key)
		}
		there[t.Key] = true
		if tooLong(t.Label) {
			return invalid("the name of a tab is too long")
		}
		for _, k := range t.Stages {
			if !stages[k] {
				return invalid("the tab %q: unknown stage %q", t.Key, k)
			}
		}
	}
	return nil
}

// checkHeadFields refuses a head that names a field nobody asks.
func (s *Service) checkHeadFields(ctx context.Context, v *store.Version) error {
	if v.Model == nil || v.Model.Head == nil {
		return nil
	}
	all := s.everyField(ctx, v)
	for _, k := range headFields(v.Model.Head) {
		if !slices.ContainsFunc(all, func(f store.DataField) bool { return f.Key == k }) {
			return invalid("the head of the page names a field %q that no form asks", k)
		}
	}
	return nil
}

// ---- for the page

// HeadValue is one fact. Of a field of the data only its key is told: the page
// has the values the reader may see.
type HeadValue struct {
	Key   string     `json:"key"`
	Data  bool       `json:"data,omitempty"`
	Label string     `json:"label,omitempty"`
	Type  string     `json:"type,omitempty"`
	Value any        `json:"value,omitempty"`
	Text  store.Text `json:"text,omitzero"`
}

type HeadCardView struct {
	Label store.Text  `json:"label,omitzero"`
	Icon  string      `json:"icon,omitempty"`
	Tone  string      `json:"tone,omitempty"`
	Kind  string      `json:"kind"` // field | days | span
	Of    []HeadValue `json:"of"`
}

type HeadStep struct {
	Label store.Text `json:"label"`
	State string     `json:"state"` // done | now | later
}

type HeadView struct {
	Tags    []HeadValue      `json:"tags,omitempty"`
	Facts   []HeadValue      `json:"facts,omitempty"`
	Cards   []HeadCardView   `json:"cards,omitempty"`
	Strip   []HeadStep       `json:"strip,omitempty"`
	Actions bool             `json:"actions,omitempty"`
	Print   *store.HeadPrint `json:"print,omitempty"` // the document the reader may have made
}

// TabView is a tab the reader has. Of with Count: so many of so many.
type TabView struct {
	Key   string     `json:"key"`
	Label store.Text `json:"label,omitzero"`
	Count int        `json:"count,omitempty"`
	Of    int        `json:"of,omitempty"`
}

// oneCase is a lister that says the columns of a single case.
func (s *Service) oneCase(ctx context.Context, by Actor, c *store.Case) (*lister, error) {
	ctx, g := withGlance(ctx)
	l := &lister{s: s, by: by, now: s.Now(), g: g, words: s.caseWords(ctx), view: s.Viewer(by), who: map[string]string{}}
	if l.words == nil {
		l.words = &caseWords{names: dashNames{}}
	}
	return l, l.workOfPage(ctx, []*store.Case{c})
}

// CaseHead is the head of a case for who reads it: vars and fv are what they see of it.
func (s *Service) CaseHead(ctx context.Context, by Actor, c *store.Case, v *store.Version, vars map[string]any, fv FieldView) (*HeadView, error) {
	if v == nil || v.Model == nil || v.Model.Head == nil {
		return nil, nil
	}
	h, out := v.Model.Head, &HeadView{Actions: v.Model.Head.Actions}
	l, err := s.oneCase(ctx, by, c)
	if err != nil {
		return nil, err
	}
	value := func(k string) (HeadValue, bool) {
		f, own := headField(k)
		if !own {
			return HeadValue{Key: f, Data: true}, f != "" && !fv.Hidden[f]
		}
		x := l.words.column(f)
		return HeadValue{Key: f, Label: x.Label, Type: x.Type, Value: l.shown(ctx, c, f)}, true
	}
	for _, t := range h.Tags {
		x, ok := value(t.Field)
		if x.Text = t.Text; ok && (x.Data && !blank(vars[x.Key]) || !x.Data && !blank(x.Value)) {
			out.Tags = append(out.Tags, x)
		}
	}
	for _, k := range h.Facts {
		if x, ok := value(k); ok {
			out.Facts = append(out.Facts, x)
		}
	}
	for _, x := range h.Cards {
		w, of := HeadCardView{Label: x.Label, Icon: x.Icon, Tone: x.Tone, Kind: "field"}, []string{x.Field}
		if x.From != "" {
			w.Kind, of = "days", []string{x.From, x.To}
		} else if len(x.Span) > 0 {
			w.Kind, of = "span", x.Span
		}
		for _, k := range of {
			if y, ok := value(k); ok {
				w.Of = append(w.Of, y)
			}
		}
		if len(w.Of) == len(of) { // one of two days hidden: nothing to be said
			out.Cards = append(out.Cards, w)
		}
	}
	out.Strip = stripOf(h.Strip, v.Model.Stages, c)
	if h.Print != nil && !c.Test && s.Access(ctx, by, c).May(RightPrint) {
		if t, err := s.findReport(ctx, h.Print.Report); err == nil && t.Kind == documentKind && t.Live > 0 {
			out.Print = &store.HeadPrint{Report: t.ID, Label: h.Print.Label}
			if out.Print.Label.String() == "" {
				out.Print.Label = store.Text{Th: t.Name}
			}
		}
	}
	return out, nil
}

// stripOf says how far a case is in the named groups. The place of the present
// stage decides, not where the case has been: one that was sent back stands
// where it is now, with nothing after it done. Only a running case is at one now.
func stripOf(gs []store.HeadGroup, stages []store.Stage, c *store.Case) []HeadStep {
	if len(gs) == 0 {
		return nil
	}
	out := make([]HeadStep, len(gs))
	for i, g := range gs {
		out[i] = HeadStep{Label: g.Label, State: "later"}
	}
	if c.Status == "cancelled" { // it goes nowhere any more
		return out
	}
	place := func(stage string) int {
		return slices.IndexFunc(gs, func(g store.HeadGroup) bool { return contains(g.Stages, stage) })
	}
	order := func(stage string) int {
		return slices.IndexFunc(stages, func(s store.Stage) bool { return s.Key == stage })
	}
	last := -1 // the group it was in last
	for i := len(c.StageHistory) - 1; last < 0 && i >= 0; i-- {
		last = place(c.StageHistory[i].Stage)
	}
	at, n, kind := place(c.Stage), order(c.Stage), ""
	if n >= 0 {
		kind = stages[n].Kind
	}
	if at < 0 && kind == "alternate" {
		if c.Status != "running" { // it ended beside the way: refused, withdrawn
			return out
		}
		at = last // a side way: it still stands where it left the line
	}
	for i, g := range gs {
		switch {
		case at >= 0 && (i < at || i == at && c.Status == "completed"):
			out[i].State = "done"
		case i == at && c.Status == "running":
			out[i].State = "now"
		case at < 0 && n >= 0 && (kind != "resolution" || i <= last) && !slices.ContainsFunc(g.Stages, func(k string) bool { return order(k) >= n }):
			out[i].State = "done" // it is past them; one that is over is not past what it never came to
		}
	}
	return out
}

// hasTab says whether a reader has a tab in the stage the case is in. Only the
// points go with their tab (ScoresAway); what else a tab shows has rights of its own.
func (s *Service) hasTab(ctx context.Context, by Actor, c *store.Case, t store.CaseTab) bool {
	return (len(t.Stages) == 0 || contains(t.Stages, c.Stage)) && (len(t.Roles) == 0 || superuser(by) || anyOf(s.inApp(ctx, by, c.App), t.Roles))
}

// CaseTabs are the tabs a case type names, for one reader and with how much
// there is on them; nil when it names none. any: whoever manages the case
// reaches the others by their address.
func (s *Service) CaseTabs(ctx context.Context, by Actor, c *store.Case, v *store.Version) (out []TabView, any bool) {
	if v == nil || v.Model == nil || len(v.Model.Tabs) == 0 {
		return nil, false
	}
	out = []TabView{}
	if full, err := s.S.GetCase(ctx, c.ID); err == nil { // the caller may hold it without the points and what is hidden
		c = full
	}
	for _, t := range v.Model.Tabs {
		if !s.hasTab(ctx, by, c, t) {
			continue
		}
		x := TabView{Key: t.Key, Label: t.Label}
		switch t.Key {
		case "files":
			x.Count = s.fileCount(ctx, by, c)
		case "talk":
			x.Count = s.TalkCount(ctx, by, c)
		case "scores":
			there := false
			if x.Count, x.Of, there = s.scoreCount(ctx, by, c); !there {
				continue
			}
		}
		out = append(out, x)
	}
	return out, s.Access(ctx, by, c).Can("manage")
}

// ScoresAway: the case type has a tab for the points, and it is not for this
// reader. Who tries the case type out reads them, as in pointsFor.
func (s *Service) ScoresAway(ctx context.Context, by Actor, c *store.Case, v *store.Version) bool {
	if v == nil || v.Model == nil || c.Test {
		return false
	}
	i := slices.IndexFunc(v.Model.Tabs, func(t store.CaseTab) bool { return t.Key == "scores" })
	return i >= 0 && !s.hasTab(ctx, by, c, v.Model.Tabs[i]) && !s.Access(ctx, by, c).Can("manage")
}

// fileCount counts the documents of a case this person sees, versions as one:
// what CaseFiles lists, without writing down whose a new file is.
func (s *Service) fileCount(ctx context.Context, by Actor, c *store.Case) int {
	fs, err := s.files()
	if err != nil || c.Instance == nil {
		return 0
	}
	all, err := fs.ListFiles(ctx, c.ID)
	if err != nil {
		return 0
	}
	known := map[string]bool{}
	for _, f := range all {
		known[f.ID] = true
	}
	for _, id := range fileRefs(c.Instance.Vars) { // just answered: nobody has listed the files since
		if known[id] {
			continue
		}
		known[id] = true
		if f, err := fs.GetFile(ctx, id); err == nil && f.CaseID == "" && f.Owner == "" {
			all = append(all, f)
		}
	}
	hid, docs := s.hiddenAmong(ctx, by, c, all), map[string]bool{}
	for _, f := range all {
		if !f.Deleted && (!hid[f.ID] || f.UploadedBy == by.ID) {
			docs[firstNonEmpty(f.Doc, f.ID)] = true
		}
	}
	return len(docs)
}

// scoreCount is how many of a group gave their points at the last scoring step
// the case came to. Who applied, and whoever else sees no points, learns that
// there is a tab only once there is a result for them.
func (s *Service) scoreCount(ctx context.Context, by Actor, c *store.Case) (answered, asked int, there bool) {
	views := s.pointsFor(ctx, by, c)
	if len(views) == 0 {
		return 0, 0, false
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return 0, 0, false
	}
	for _, id := range nodeOrder(p) {
		pn, view := scorePanel(p, id), views[id]
		if pn == nil || view == "" || view == pointsNone {
			continue
		}
		rows, _ := c.Instance.Vars[pn.Result].([]any)
		i := slices.IndexFunc(c.Instance.Tokens, func(t *engine.Token) bool { return t.Node == id && t.Wait == engine.WaitMulti })
		switch {
		case view == pointsTold:
			if i < 0 && strOf(c.Instance.Vars[pn.Result+"Outcome"]) != "" {
				there = true
			}
		case i >= 0:
			answered, asked, there = len(rows), len(c.Instance.Tokens[i].MIItems), true
		case strOf(c.Instance.Vars[pn.Result+"Outcome"]) != "":
			answered, asked, there = len(rows), max(len(rows), s.membersAsked(ctx, c, id)), true
		}
	}
	return answered, asked, there
}

// membersAsked is how many people a scoring step that is over was given to.
func (s *Service) membersAsked(ctx context.Context, c *store.Case, node string) int {
	ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	who := map[string]bool{}
	for _, w := range steps(ws) {
		if w.Node == node && w.Assignee != "" && !engine.Chairs(w.Input) {
			who[firstNonEmpty(w.DelegatedFrom, w.Assignee)] = true
		}
	}
	return len(who)
}

// headReports are the documents the case types of an app are made into: they
// go with it, in a release and in its pack.
func (s *Service) headReports(ctx context.Context, parts []store.AppPart) (out []string) {
	for _, x := range parts {
		for _, y := range x.Each() {
			if v, err := s.S.GetVersion(ctx, y.VersionID); err == nil && v.Model != nil && v.Model.Head != nil && v.Model.Head.Print != nil {
				out = append(out, v.Model.Head.Print.Report)
			}
		}
	}
	return out
}
