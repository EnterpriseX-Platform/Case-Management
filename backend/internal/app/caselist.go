package app

// One list of cases for every place that shows one: the case list, a menu
// entry, a block or a number on a page, the search page and their exports.
// What it looks like is a saved view (store.WorkView of kind "cases"). Every
// case the person may see is looked at, with its fields as that person sees
// them, so the number found and the totals are true and nothing hidden can be
// learned by filtering or sorting.

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

const (
	// KindCases marks a saved view as a list of cases.
	KindCases = "cases"
	// MaxListCases is how many cases one list looks at, the newest first.
	MaxListCases = 100000
	// maxListHits is how many cases a search may find before it asks for more words.
	maxListHits = 5000
	// maxDeepLooks is how many hits outside the fields (remarks, files) are checked.
	maxDeepLooks = 300
	maxListPage  = 200
	maxGroups    = 500
)

// ListAsk is a list of cases somebody wants to see.
type ListAsk struct {
	store.WorkView
	List string           `json:"list,omitempty"` // a saved list by its id: it says how the list looks
	More []store.ViewRule `json:"more,omitempty"` // conditions of the reader on top
	Year int              `json:"year,omitempty"` // of an app that works by year; 0 = all of them
	Page int              `json:"page,omitempty"` // from 1
	Only bool             `json:"only,omitempty"` // only how many and how much
	Hits bool             `json:"hits,omitempty"` // say where the words were found
	Sum  string           `json:"sum,omitempty"`  // a column of the list to add up besides
	Find string           `json:"find,omitempty"` // words of the reader on top of those of a list that is sent whole
	Band bool             `json:"band,omitempty"` // work out the summary above the list too

	right string // only cases that may be taken out of the system this way
}

type CaseColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"` // text | number | money | date | time | bool | status | year | progress
	Total bool   `json:"total,omitempty"`
	// Decimals and unit of a number, as the case type has them.
	Decimals *int   `json:"decimals,omitempty"`
	Unit     string `json:"unit,omitempty"`
	// Under are the columns written small in the same cell (see Parts).
	Under []string `json:"under,omitempty"`
	// Long is a text of many lines, which needs its name where it has no heading.
	Long bool `json:"long,omitempty"`
}

type ListRow struct {
	ID     string             `json:"id"`
	Number string             `json:"number"`
	Title  string             `json:"title"`
	Status string             `json:"status"`
	Type   string             `json:"type,omitempty"` // the name of its case type
	Late   bool               `json:"late,omitempty"`
	Group  int                `json:"group,omitempty"` // place in Groups
	Cells  []any              `json:"cells"`
	Color  string             `json:"color,omitempty"`
	Colors map[string]string  `json:"colors,omitempty"` // of single cells, by column
	Bars   map[string]float64 `json:"bars,omitempty"`   // percent, by column
	Tones  map[string]string  `json:"tones,omitempty"`  // the colour of the stage or the choice, by column
	Where  string             `json:"where,omitempty"`  // the field the words were found in
	Text   []SnippetPart      `json:"text,omitempty"`
	Parts  map[string]any     `json:"parts,omitempty"` // values that stand under others or on the card
	Tile   store.Text         `json:"tile,omitzero"`   // the short word for the value in the tile
	State  *ListMark          `json:"state,omitempty"` // the group of the summary, where a card shows it as its state
	Day    string             `json:"day,omitempty"`   // on a card whose date is empty: when the case was opened
	Act    string             `json:"act,omitempty"`   // the open work the reader may do
}

type ListGroup struct {
	Label any                `json:"label"`
	Count int                `json:"count"`
	Sums  map[string]float64 `json:"sums,omitempty"`
	order any
}

type ListAnswer struct {
	View      *store.WorkView    `json:"view"` // as it was used: a saved list with its settings
	Columns   []CaseColumn       `json:"columns"`
	Rows      []ListRow          `json:"rows"`
	Total     int                `json:"total"`
	Sums      map[string]float64 `json:"sums,omitempty"`
	Groups    []ListGroup        `json:"groups,omitempty"`
	GroupType string             `json:"groupType,omitempty"`
	Page      int                `json:"page"`
	Size      int                `json:"size"`
	Note      string             `json:"note,omitempty"`
	Parts     []CaseColumn       `json:"parts,omitempty"` // what the parts of the rows are
	Card      *store.ViewCard    `json:"card,omitempty"`  // which of them stands where on a card
	Band      *ListBand          `json:"band,omitempty"`
	Asks      []ListQuestion     `json:"asks,omitempty"`
	OneType   bool               `json:"oneType,omitempty"` // it holds cases of one type only

	left int // cases left out for lack of the right
}

var listColumns = map[string]CaseColumn{
	"number": {Label: "Case no.", Type: "text"}, "title": {Label: "Case", Type: "text"}, "caseType": {Label: "Case type", Type: "text"},
	"stage": {Label: "Stage", Type: "text"}, "status": {Label: "Status", Type: "status"}, "step": {Label: "Now at", Type: "text"},
	"assignee": {Label: "With", Type: "text"}, "dueAt": {Label: "Due", Type: "time"}, "late": {Label: "Overdue", Type: "bool"},
	"createdAt": {Label: "Opened", Type: "time"}, "updatedAt": {Label: "Last updated", Type: "time"}, "createdBy": {Label: "Opened by", Type: "text"},
	"organisation": {Label: "Organisation", Type: "text"}, "ageDays": {Label: "Days open", Type: "number"}, "cycleDays": {Label: "Days to close", Type: "number"},
	"fiscalYear": {Label: "Fiscal year", Type: "year"}, "progress": {Label: "Progress", Type: "progress"},
	"myPoints": {Label: "My points", Type: "number"},
	summaryKey: {Label: "Overall state", Type: "text"},
}

// summaryKey is the group of the list's own summary a case is in.
const summaryKey = "summary"

// DefaultListColumns is what a list shows until somebody chooses.
var DefaultListColumns = []string{"title", "step", "assignee", "dueAt", "updatedAt"}

// caseWords is what a list has to know of the case types.
type caseWords struct {
	names  dashNames
	types  map[string]string          // data field -> kind of value
	stages map[string]int             // "<type>|<stage>" -> place among the stages, from 1
	last   map[string]int             // case type -> number of stages on the usual way
	tones  map[string]string          // "<type>|<column>|<value>" -> colour of a stage or a choice
	fields map[string]store.DataField // "<type>|data.<key>" -> numbers with decimals or a unit
	order  map[string]int             // "<type>|<stage>" -> place among all stages, those beside the usual way too
	given  []string                   // where groups that give points keep their answers
	scored []string                   // all the fields such a group writes
	orgs   []string                   // the fields cases take their organisation from

	stamp string // of what they were read from
	at    time.Time
}

// wordsOf are the kinds of things the words are read from; wordsFor is how long
// they are kept at most, though none of these changed.
var (
	wordsOf  = []string{store.KindProcess, store.KindVersion, store.KindBinding, store.KindForm, store.KindOrg, store.KindList, store.KindListRows}
	wordsFor = 10 * time.Minute
)

// behind are the data fields that say whether the person may read what is
// asked for: who gave points and who applied, for the fields of a group that
// gives points, and the field an organisation was taken from.
func (w *caseWords) behind(keys []string) []string {
	var out []string
	if contains(keys, "myPoints") || slices.ContainsFunc(varsOf(keys), func(k string) bool { return contains(w.scored, k) }) {
		out = append(out, "initiator")
		for _, k := range w.given {
			out = append(out, k, k+"By")
		}
	}
	if slices.ContainsFunc(keys, func(k string) bool { return k == "organisation" || strings.HasPrefix(k, "org.") }) {
		out = append(out, w.orgs...)
	}
	return out
}

// caseWords are the words as they were at most ten seconds ago.
func (s *Service) caseWords(ctx context.Context) *caseWords {
	return s.wordsSince(ctx, 10*time.Second)
}

// wordsSince asks after a while whether anything they come from was written,
// here or by another process, and reads them again only then: that is every
// version of every case type with all its forms.
func (s *Service) wordsSince(ctx context.Context, ago time.Duration) *caseWords {
	k := s.tenantOf(ctx) + "|" + langOf(ctx)
	return s.words.get(k, ago, func() (*caseWords, error) {
		stamp, err := s.S.Stamp(ctx, wordsOf...) // before reading: what is written meanwhile counts as new
		if err != nil {
			return nil, err
		}
		if w := s.words.last(k); w != nil && w.stamp == stamp && time.Since(w.at) < wordsFor {
			return w, nil
		}
		w, err := s.readWords(ctx)
		if err != nil {
			return nil, err
		}
		w.stamp, w.at = stamp, time.Now()
		return w, nil
	})
}

// dashWords are the names dashboards write with, as they are now; the caller
// may add to them.
func (s *Service) dashWords(ctx context.Context) dashNames {
	if w := s.wordsSince(ctx, 0); w != nil {
		return maps.Clone(w.names)
	}
	return dashNames{}
}

func (s *Service) readWords(ctx context.Context) (*caseWords, error) {
	ctx, _ = withGlance(ctx) // the versions are looked at more than once
	w := &caseWords{names: s.listNames(ctx, s.processNames(ctx)), types: map[string]string{}, stages: map[string]int{}, last: map[string]int{}, tones: map[string]string{},
		fields: map[string]store.DataField{}, order: map[string]int{}}
	subs, err := s.caseSubjects(engine.WithApp(ctx, ""), Actor{Roles: []string{RoleAdmin}})
	if err != nil {
		return nil, err
	}
	for _, x := range subs {
		for _, f := range x.Fields {
			if k := "data." + f.Key; w.types[k] == "" {
				w.types[k] = f.Type
			}
			if f.Type == "number" || f.Type == "money" {
				w.fields[x.Key+"|data."+f.Key] = f
			}
		}
		vs, err := s.versionsOf(ctx, x.Key)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if v.Status == store.Draft {
				continue
			}
			// what is kept from people counts for cases of archived versions too
			w.keeps(ctx, s, v)
			if v.Status != store.Published && v.Status != store.Deprecated {
				continue
			}
			tone := func(column, value, color string) {
				if k := x.Key + "|" + column + "|" + value; color != "" && w.tones[k] == "" {
					w.tones[k] = color
				}
			}
			for _, f := range s.CaseFields(ctx, v) {
				for _, o := range f.Options {
					tone("data."+f.Key, o.Value, o.Color)
				}
			}
			if v.Model == nil {
				continue
			}
			n := 0
			for _, st := range v.Model.Stages {
				tone("stage", st.Key, st.Color)
				if k := x.Key + "|" + st.Key; w.order[k] == 0 {
					w.order[k] = len(w.order) + 1
				}
				if st.Kind == "primary" || st.Kind == "" {
					n++
				}
				if k := x.Key + "|" + st.Key; w.stages[k] == 0 {
					w.stages[k] = max(n, 1)
				}
			}
			if w.last[x.Key] == 0 {
				w.last[x.Key] = n
			}
		}
	}
	return w, nil
}

// keeps notes the fields of a version that decide what a person may read.
func (w *caseWords) keeps(ctx context.Context, s *Service, v *store.Version) {
	add := func(to *[]string, ks ...string) {
		for _, k := range ks {
			if !contains(*to, k) {
				*to = append(*to, k)
			}
		}
	}
	if p, _, err := s.Process(ctx, v.ID); err == nil {
		for id := range p.Nodes {
			if pn := scorePanel(p, id); pn != nil {
				add(&w.given, pn.Result)
				add(&w.scored, append(pn.ScoreVars(), pn.Result)...)
			}
		}
	}
	if v.Model != nil {
		for _, f := range v.Model.Data {
			if f.CaseOrganization {
				add(&w.orgs, f.Key)
			}
		}
	}
}

func (w *caseWords) column(key string) CaseColumn {
	c, ok := listColumns[key]
	if !ok {
		c = CaseColumn{Label: firstNonEmpty(w.names["field:"+key], strings.TrimPrefix(key, "data.")), Type: "text"}
		switch t := w.types[key]; t {
		case "money", "number", "date":
			c.Type = t
		case "count":
			c.Type = "number"
		case "boolean", "bool", "checkbox", "consent":
			c.Type = "bool"
		case "longtext", "textarea":
			c.Long = true
		}
	}
	c.Key = key
	return c
}

// columnOf is a column in a list of these case types. The name may be an
// amount in one of them and a length in another: only one alone says which.
func (w *caseWords) columnOf(types []string, key string) CaseColumn {
	c := w.column(key)
	if c.Type != "money" && c.Type != "number" {
		return c
	}
	if len(types) == 1 {
		if t := w.names["kind:"+types[0]+"|"+key]; t == "money" || t == "number" {
			c.Type = t
		}
	}
	// the most decimals of them all, so that none loses any. A type that names
	// none writes amounts with two, and other numbers as they come.
	n, most, named := 0, 0, 0
	for _, t := range types {
		f, ok := w.fields[t+"|"+key]
		if !ok {
			continue
		}
		if f.Decimals != nil {
			most = max(most, *f.Decimals)
			named++
		} else if c.Type == "money" {
			most = max(most, 2)
		}
		if n++; n == 1 {
			c.Unit = f.Unit
		} else if c.Unit != f.Unit {
			c.Unit = ""
		}
	}
	if named == n && n > 0 || named > 0 && c.Type == "money" {
		c.Decimals = &most
	}
	return c
}

// typesOf are the case types a list may hold: those it asks for, else those
// of the app, else all.
func (l *lister) typesOf(ctx context.Context, app string, rules []store.ViewRule) []string {
	var q store.HeadQuery
	if narrow(&q, rules); len(q.Processes) > 0 {
		return q.Processes
	}
	la := l.s.appContent(ctx)
	if la == nil {
		la = l.s.liveApps(ctx)[app]
	}
	var out []string
	if la != nil {
		for _, p := range la.content.Parts {
			out = append(out, p.Process)
		}
		return out
	}
	for k := range l.words.last {
		out = append(out, k)
	}
	return out
}

// lister works out one list.
type lister struct {
	s     *Service
	by    Actor
	now   time.Time
	words *caseWords
	view  *Viewer
	sum   *store.ViewSummary // whose groups the column "summary" shows
	in    bool               // a group is being worked out
	work  map[string][]store.WorkHead
	open  map[string]*store.Work // of the page, whole, by its id
	who   map[string]string
	deep  int
	g     *glance

	roles []string // of the person, with their queues

	rank map[string]int // how well the words fit, by case
	left int            // cases left out for lack of the right
	note string         // what was not looked at
}

func (l *lister) person(ctx context.Context, id string) string {
	if n, ok := l.who[id]; ok {
		return n
	}
	n := ""
	if u := l.s.userOf(ctx, id); u != nil {
		n = u.Name
	}
	if n == "" && id != "" { // not a person, or one without a name
		n = firstNonEmpty(l.s.svcName(ctx, id), id)
	}
	l.who[id] = n
	return n
}

func distinct(xs []string) string {
	var out []string
	for _, x := range xs {
		if x != "" && !contains(out, x) {
			out = append(out, x)
		}
	}
	return strings.Join(out, ", ")
}

// heads is the open work of a case that the reader may know of.
func (l *lister) heads(c *store.Case) []store.WorkHead {
	no := func(w store.WorkHead) bool { return !knows(l.by, c, w) }
	if ws := l.work[c.ID]; !slices.ContainsFunc(ws, no) {
		return ws
	}
	return slices.DeleteFunc(slices.Clone(l.work[c.ID]), no)
}

func (l *lister) due(c *store.Case) *time.Time {
	var d *time.Time
	for _, w := range l.heads(c) {
		if w.DueAt != nil && (d == nil || w.DueAt.Before(*d)) {
			d = w.DueAt
		}
	}
	return d
}

func (l *lister) late(c *store.Case) bool {
	d := l.due(c)
	return c.Status == "running" && d != nil && d.Before(l.now)
}

// value is a field as it is kept: what conditions ask about.
func (l *lister) value(ctx context.Context, c *store.Case, key string) any {
	day := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t.In(time.Local).Format(time.DateOnly)
	}
	switch key {
	case "createdBy":
		return l.person(ctx, c.CreatedBy)
	case "organisation":
		return l.view.orgFact(ctx, c, "code") // none where it comes from a field kept from the person
	case "assignee":
		var xs []string
		for _, w := range l.heads(c) {
			if w.Assignee != "" {
				xs = append(xs, l.person(ctx, w.Assignee))
			}
		}
		return nilIfEmpty(distinct(xs))
	case "step":
		var xs []string
		for _, w := range l.heads(c) {
			xs = append(xs, w.Name)
		}
		if len(xs) == 0 && c.Status == "running" && c.Instance != nil { // waits for something other than a person
			if p, _, err := l.s.Process(ctx, c.VersionID); err == nil {
				for _, t := range c.Instance.Tokens {
					if n := p.Nodes[t.Node]; n != nil && !t.MIInner {
						xs = append(xs, firstNonEmpty(n.Name, n.ID))
					}
				}
			}
		}
		return nilIfEmpty(distinct(xs))
	case "dueAt":
		if d := l.due(c); d != nil && c.Status == "running" {
			return day(*d)
		}
		return nil
	case "late":
		return l.late(c)
	case "createdAt":
		return day(c.CreatedAt)
	case "updatedAt":
		return day(c.UpdatedAt)
	case "ageDays", "cycleDays":
		if f, ok := caseField(c, key, l.now).(float64); ok {
			return math.Floor(f)
		}
		return nil
	case "fiscalYear":
		if c.FiscalYear > 0 {
			return float64(c.FiscalYear)
		}
		return nil
	case "myPoints":
		return l.points(ctx, c)
	case "progress":
		if c.Status == "completed" {
			return 100.0
		}
		at, of := l.words.stages[c.ProcessKey+"|"+c.Stage], l.words.last[c.ProcessKey]
		if at == 0 || of == 0 {
			return nil
		}
		return math.Round(float64(min(at, of)-1) / float64(of) * 100) // stages that are done
	case summaryKey:
		return nilIfEmpty(l.groupKey(ctx, c))
	}
	return l.view.caseField(ctx, c, key, l.now)
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// shown is a field as people read it; numbers, dates and yes/no stay what
// they are, the reader's language decides how they are written.
func (l *lister) shown(ctx context.Context, c *store.Case, key string) any {
	switch key {
	case "createdAt":
		return c.CreatedAt
	case "updatedAt":
		return c.UpdatedAt
	case "dueAt":
		if d := l.due(c); d != nil && c.Status == "running" {
			return *d
		}
		return nil
	case "organisation":
		code := strOf(l.value(ctx, c, key))
		return nilIfEmpty(firstNonEmpty(l.words.names["org:"+code], l.orgName(ctx, code)))
	case "assignee":
		if v := l.value(ctx, c, key); v != nil {
			return v
		}
		var xs []string // nobody has it: who may take it
		for _, w := range l.heads(c) {
			xs = append(xs, firstNonEmpty(l.s.roleName(ctx, w.Role), w.Queue))
		}
		return nilIfEmpty(distinct(xs))
	case "stage":
		if c.Status == "cancelled" { // it stands at a stage it did not reach
			return markWord(ctx, ListMark{Key: "cancelled"})
		}
	case summaryKey:
		if !hasGroups(l.sum) {
			return nil
		}
		m, _ := l.mark(ctx, l.sum, c)
		return markWord(ctx, m)
	}
	v := l.value(ctx, c, key)
	switch x := v.(type) {
	case nil, bool, float64, int:
		return v
	case string:
		if x == "" {
			return nil
		}
		if strings.HasPrefix(key, "data.") && l.words.types[key] == "user" {
			return l.person(ctx, x)
		}
		return l.words.names.label(c.ProcessKey, key, x)
	case []any:
		words := []string{}
		for _, o := range x {
			switch y := o.(type) {
			case string:
				if l.words.types[key] == "user" {
					words = append(words, l.person(ctx, y))
				} else {
					words = append(words, l.words.names.label(c.ProcessKey, key, y))
				}
			case map[string]any:
				if n, ok := y["name"].(string); ok {
					words = append(words, n)
				}
			}
		}
		return nilIfEmpty(strings.Join(words, ", "))
	case map[string]any:
		n, _ := x["name"].(string)
		return nilIfEmpty(firstNonEmpty(n, fmt.Sprint(x["number"])))
	}
	return fmt.Sprint(v)
}

func (l *lister) orgName(ctx context.Context, code string) string {
	if code == "" {
		return ""
	}
	k := "org|" + code
	if n, ok := l.who[k]; ok {
		return n
	}
	n := code
	var o *store.Organization
	if l.view.orgs != nil { // all of them are there already
		o = l.view.orgs.by[code]
	}
	if o == nil {
		o, _ = l.s.S.GetOrg(ctx, code)
	}
	if o != nil && o.Name != "" {
		n = o.Name
	}
	l.who[k] = n
	return n
}

// holds asks one condition. Of several choices one has to fit.
func (l *lister) holds(ctx context.Context, c *store.Case, r store.ViewRule) bool {
	if r.Field == "" {
		return true
	}
	v := l.value(ctx, c, r.Field)
	test := func(v any, op string) bool {
		return testRule(store.ViewRule{Field: "data.__v", Op: op, Value: r.Value}, ruleFacts{Data: map[string]any{"__v": v}})
	}
	if xs, ok := v.([]any); ok {
		switch r.Op {
		case "empty":
			return len(xs) == 0
		case "filled":
			return len(xs) > 0
		case "ne":
			return !slices.ContainsFunc(xs, func(x any) bool { return test(x, "eq") })
		}
		return slices.ContainsFunc(xs, func(x any) bool { return test(x, r.Op) })
	}
	return test(v, r.Op)
}

func (l *lister) all(ctx context.Context, c *store.Case, rs []store.ViewRule) bool {
	for _, r := range rs {
		if !l.holds(ctx, c, r) {
			return false
		}
	}
	return true
}

// sortKey is what a column is sorted by: numbers and dates as such, stages in
// their order, words as a Thai dictionary has them.
func (l *lister) sortKey(ctx context.Context, c *store.Case, key string) any {
	switch key {
	case "createdAt":
		return float64(c.CreatedAt.UnixMilli())
	case "updatedAt":
		return float64(c.UpdatedAt.UnixMilli())
	case "stage":
		if n := l.words.stages[c.ProcessKey+"|"+c.Stage]; n > 0 {
			return float64(n)
		}
		return nil
	case summaryKey:
		_, n := l.mark(ctx, l.sum, c)
		return float64(n)
	case "dueAt":
		if d := l.due(c); d != nil && c.Status == "running" {
			return float64(d.UnixMilli())
		}
		return nil
	case "late":
		if l.late(c) {
			return 1.0
		}
		return 0.0
	}
	switch x := l.shown(ctx, c, key).(type) {
	case nil:
		return nil
	case bool:
		if x {
			return 1.0
		}
		return 0.0
	case int:
		return float64(x)
	case float64:
		return x
	case string:
		if t := l.words.types[key]; t == "money" || t == "number" {
			if f, ok := num(x); ok {
				return f
			}
		}
		return thaiKey(x)
	}
	return nil
}

// thaiKey writes a word so that comparing its letters gives the order of a
// Thai dictionary: a vowel written before its consonant is read after it, and
// tone marks count last.
func thaiKey(s string) string {
	rs := []rune(strings.ToLower(s))
	var out, tones []rune
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; {
		case r >= 'เ' && r <= 'ไ' && i+1 < len(rs) && rs[i+1] >= 'ก' && rs[i+1] <= 'ฮ':
			out = append(out, rs[i+1], r)
			i++
		case r >= '็' && r <= '์':
			tones = append(tones, r)
		default:
			out = append(out, r)
		}
	}
	return string(out) + "\x00" + string(tones)
}

// before compares two sort keys; what is empty comes last either way round.
func before(a, b any, desc bool) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	n := 0
	x, xn := a.(float64)
	y, yn := b.(float64)
	if xn && yn {
		n = cmp.Compare(x, y)
	} else if xn != yn {
		n = map[bool]int{true: -1, false: 1}[xn]
	} else {
		n = strings.Compare(a.(string), b.(string))
	}
	if desc {
		return -n
	}
	return n
}

var workKeys = map[string]bool{"assignee": true, "step": true, "dueAt": true, "late": true}

func asksWork(keys []string) bool {
	return slices.ContainsFunc(keys, func(k string) bool { return workKeys[k] })
}

// varsOf are the data fields that a set of columns and conditions reads.
func varsOf(keys []string) []string {
	out := []string{}
	for _, k := range keys {
		if d := dataField(k); d != "" && !contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// scopeKeys are the fields that access rules look at.
func (s *Service) scopeKeys(ctx context.Context) []string {
	var out []string
	for _, p := range s.policies(ctx) {
		for _, e := range p.Entries {
			out = append(out, ruleFields(e.Scope)...)
		}
	}
	return out
}

// narrow hands conditions about the outside of a case to the store.
func narrow(q *store.HeadQuery, rs []store.ViewRule) {
	for _, r := range rs {
		if r.Op != "eq" && r.Op != "in" || r.Value == "" {
			continue
		}
		vs := []string{r.Value}
		if r.Op == "in" {
			vs = nil
			for _, v := range strings.Split(r.Value, ",") {
				vs = append(vs, strings.TrimSpace(v))
			}
		}
		switch {
		case r.Field == "status" && q.Statuses == nil:
			q.Statuses = vs
		case (r.Field == "caseType" || r.Field == "processKey") && q.Processes == nil:
			q.Processes = vs
		}
	}
}

// totalsOf are the columns that are added up: those chosen, else every amount.
func totalsOf(v *store.WorkView, cols []CaseColumn) []string {
	out := []string{}
	for _, c := range cols {
		can := c.Type == "money" || c.Type == "number" && strings.HasPrefix(c.Key, "data.")
		if can && (contains(v.Totals, c.Key) || len(v.Totals) == 0 && c.Type == "money") {
			out = append(out, c.Key)
		}
	}
	return out
}

// CaseTable works out a list of cases.
func (s *Service) CaseTable(ctx context.Context, by Actor, in ListAsk) (*ListAnswer, error) {
	return s.caseTable(ctx, by, in, maxListPage)
}

func (s *Service) caseTable(ctx context.Context, by Actor, in ListAsk, most int) (*ListAnswer, error) {
	v, own := in.WorkView, in.Q // the words of the list itself, without those of the reader
	if in.List != "" {
		x, err := s.CaseView(ctx, by, in.List)
		if err != nil {
			return nil, err
		}
		v, own = *x, x.Q
		if in.Size > 0 {
			v.Size = in.Size
		}
		if in.SortBy != "" {
			v.SortBy, v.SortDesc = in.SortBy, in.SortDesc
		}
		v.Q = strings.TrimSpace(v.Q + " " + in.Q) // on top of the words of the list, never instead
	}
	v.Q = strings.TrimSpace(v.Q + " " + in.Find)
	g := glanceOf(ctx)
	if g == nil || !in.Only { // several numbers may share one look; rows bring work of their own
		ctx, g = withGlance(ctx)
	}
	v.Kind = KindCases
	if len(v.Columns) == 0 {
		v.Columns = store.Cols(DefaultListColumns...)
	}
	rules := slices.Concat(v.Filters, in.More)
	l := &lister{s: s, by: by, now: s.Now(), g: g, words: s.caseWords(ctx), view: s.Viewer(by), sum: v.Summary, who: map[string]string{}}
	if l.words == nil {
		l.words = &caseWords{names: dashNames{}}
	}
	out := &ListAnswer{View: &v, Columns: []CaseColumn{}, Rows: []ListRow{}, Page: max(in.Page, 1), Size: v.Size}
	if out.Size <= 0 {
		out.Size = 25
	}
	out.Size = min(out.Size, most)
	app := engine.AppOf(ctx)
	if app == "" {
		app = v.App // a list made for an app, looked at by its builder
	}
	types := l.typesOf(ctx, app, rules)
	out.lay(l.words, types, &v, in.right != "", langOf(ctx))
	out.OneType = len(types) == 1
	totals := totalsOf(&v, out.Columns)
	for i, c := range out.Columns {
		if c.Key == in.Sum && c.Type != "text" && strings.HasPrefix(c.Key, "data.") && !contains(totals, c.Key) {
			totals = append(totals, c.Key)
		}
		out.Columns[i].Total = contains(totals, c.Key)
	}

	every := slices.Concat(totals, []string{v.SortBy, v.GroupBy}) // asked of every case
	band := in.Band && !in.Only && v.Summary != nil
	if band {
		every = append(every, v.Summary.Figure)
		every = append(every, summaryFields(v.Summary)...)
	}
	keys := []string{}
	for _, c := range out.Columns {
		keys = append(keys, c.Key)
	}
	for _, c := range out.Parts {
		keys = append(keys, c.Key)
	}
	for _, h := range v.Highlight {
		keys = append(keys, ruleFields(h.When)...)
	}
	for _, of := range v.Bars {
		keys = append(keys, of)
	}
	if out.Card != nil && out.Card.State == "summary" {
		keys = append(keys, summaryFields(v.Summary)...)
	}
	act := v.Act != nil && in.right == ""
	if act {
		keys = append(keys, "data.initiator") // a step may be kept from who asked for it
	}
	asks := len(v.Asks) > 0 && in.Band && !in.Only
	if asks {
		every = append(every, v.Asks...)
	}
	if contains(slices.Concat(every, keys, ruleFields(rules)), summaryKey) {
		every = append(every, summaryFields(v.Summary)...)
	}
	kept, err := l.cases(ctx, pickAsk{view: &v, app: app, rules: rules, year: in.Year, every: every, keys: keys, right: in.right})
	if err != nil {
		return nil, err
	}
	out.left, out.Note = l.left, l.note
	searching, find := strings.TrimSpace(v.Q) != "", ParseSearch(v.Q)
	whole := kept // the list as it is before the reader narrows it
	if (band && v.Summary.Of == "" || asks) && (len(in.More) > 0 || strings.TrimSpace(own) != strings.TrimSpace(v.Q)) {
		if whole, err = l.whole(ctx, &v, own, app, in.Year); err != nil {
			return nil, err
		}
	}
	if asks {
		out.Asks = l.questions(ctx, &v, types, whole)
	}
	if band {
		all, of := whole, types
		if v.Summary.Of != "" {
			if all, of, err = l.counted(ctx, &v, app, in.Year); err != nil {
				return nil, err
			}
		}
		if all != nil {
			out.Band = l.band(ctx, v.Summary, of, all)
			if v.Scope == "org" {
				out.Band.Org = l.orgName(ctx, s.orgOf(ctx, by.ID))
			}
		}
	}
	out.Total = len(kept)
	decimals := map[string]int{}
	for _, c := range out.Columns {
		decimals[c.Key] = c.decimals()
	}
	add := func(sums map[string]float64, c *store.Case) {
		for _, k := range totals {
			if f, ok := num(l.value(ctx, c, k)); ok {
				sums[k] += f
			}
		}
	}
	tidy := func(sums map[string]float64) {
		for k, f := range sums {
			sums[k] = roundTo(f, decimals[k])
		}
	}
	if len(totals) > 0 {
		out.Sums = map[string]float64{}
		for _, k := range totals {
			out.Sums[k] = 0
		}
		for _, c := range kept {
			add(out.Sums, c)
		}
		tidy(out.Sums)
	}
	place := map[string]int{}
	if v.GroupBy != "" {
		out.GroupType = l.words.column(v.GroupBy).Type
		at := map[string]int{}
		var gs []ListGroup
		first := make([]int, len(kept))
		for i, c := range kept {
			label := l.shown(ctx, c, v.GroupBy)
			if t, ok := label.(time.Time); ok {
				label = t.In(time.Local).Format(time.DateOnly)
			}
			k := fmt.Sprint(label)
			n, ok := at[k]
			if !ok {
				n = len(gs)
				at[k] = n
				gs = append(gs, ListGroup{Label: label, Sums: map[string]float64{}, order: l.sortKey(ctx, c, v.GroupBy)})
			}
			gs[n].Count++
			add(gs[n].Sums, c)
			first[i] = n
		}
		order := make([]int, len(gs))
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(i, j int) bool { return before(gs[order[i]].order, gs[order[j]].order, false) < 0 })
		pos := make([]int, len(gs))
		for i, n := range order {
			pos[n] = i
			tidy(gs[n].Sums)
			out.Groups = append(out.Groups, gs[n])
		}
		for i, c := range kept {
			place[c.ID] = pos[first[i]]
		}
	}
	// a row names its group by its place: those of the page are always sent
	few := func(page []*store.Case) {
		n := maxGroups
		for _, c := range page {
			n = max(n, place[c.ID]+1)
		}
		out.Groups = out.Groups[:min(n, len(out.Groups))]
	}
	if in.Only {
		few(nil)
		return out, nil
	}
	sorts := map[string]any{}
	if v.SortBy != "" {
		for _, c := range kept {
			sorts[c.ID] = l.sortKey(ctx, c, v.SortBy)
		}
	}
	slices.SortStableFunc(kept, func(a, b *store.Case) int {
		return cmp.Or(place[a.ID]-place[b.ID], before(sorts[a.ID], sorts[b.ID], v.SortDesc), l.rank[a.ID]-l.rank[b.ID],
			b.CreatedAt.Compare(a.CreatedAt), strings.Compare(b.ID, a.ID))
	})
	if last := max(1, (len(kept)+out.Size-1)/out.Size); out.Page > last {
		out.Page = last
	}
	from := (out.Page - 1) * out.Size
	page := kept[from:min(from+out.Size, len(kept))]
	few(page)
	if l.work == nil || act {
		if err := l.workOfPage(ctx, page); err != nil {
			return nil, err
		}
	}
	for _, c := range page {
		r := ListRow{ID: c.ID, Number: c.Number, Title: c.Title, Status: c.Status, Type: l.words.names[c.ProcessKey], Late: l.late(c), Group: place[c.ID], Cells: make([]any, len(out.Columns))}
		cell := func(col CaseColumn) any {
			x := l.shown(ctx, c, col.Key)
			if col.Key == summaryKey && x != nil {
				if m, _ := l.mark(ctx, l.sum, c); m.Color != "" {
					toned(&r, col.Key, m.Color)
				}
			} else if x != nil && (col.Key == "stage" || col.Type == "text" && strings.HasPrefix(col.Key, "data.")) {
				if tone := l.words.tones[c.ProcessKey+"|"+col.Key+"|"+strOf(l.value(ctx, c, col.Key))]; tone != "" && !(col.Key == "stage" && c.Status == "cancelled") {
					toned(&r, col.Key, tone)
				}
			}
			if of := v.Bars[col.Key]; of != "" || col.Type == "progress" {
				if p, ok := l.percent(ctx, c, col.Key, of); ok {
					if r.Bars == nil {
						r.Bars = map[string]float64{}
					}
					r.Bars[col.Key] = p
				}
			}
			return x
		}
		for i, col := range out.Columns {
			r.Cells[i] = cell(col)
		}
		if len(out.Parts) > 0 {
			r.Parts = map[string]any{}
			for _, col := range out.Parts {
				if x := cell(col); x != nil {
					r.Parts[col.Key] = x
				}
			}
		}
		if out.Card != nil {
			if d := out.Card.Date; strings.HasPrefix(d, "data.") && r.Parts[d] == nil {
				r.Day = c.CreatedAt.In(time.Local).Format(time.DateOnly)
			}
			if k := out.Card.Tile; k != "" {
				w, ok := out.Card.TileWords[strOf(l.value(ctx, c, k))]
				if !ok {
					w = out.Card.TileWords[strOf(r.Parts[k])]
				}
				r.Tile = w
			}
			if out.Card.State == "summary" {
				m, _ := l.mark(ctx, v.Summary, c)
				r.State = &m
			}
		}
		if act {
			r.Act = l.todo(ctx, c)
		}
		for _, h := range v.Highlight { // the first rule that fits, of the row and of each cell
			if len(h.When) == 0 || !l.all(ctx, c, h.When) {
				continue
			}
			if h.Column == "" {
				r.Color = firstNonEmpty(r.Color, h.Color)
			} else if r.Colors[h.Column] == "" {
				if r.Colors == nil {
					r.Colors = map[string]string{}
				}
				r.Colors[h.Column] = h.Color
			}
		}
		if searching && in.Hits {
			r.Where, r.Text = l.where(ctx, c, find)
		}
		out.Rows = append(out.Rows, r)
	}
	return out, nil
}

func toned(r *ListRow, column, tone string) {
	if r.Tones == nil {
		r.Tones = map[string]string{}
	}
	r.Tones[column] = tone
}

// percent is how full a bar is: a number of 100, or of another column.
func (l *lister) percent(ctx context.Context, c *store.Case, key, of string) (float64, bool) {
	x, ok := num(l.value(ctx, c, key))
	if !ok {
		return 0, false
	}
	whole := 100.0
	if of != "" && of != "100" {
		if whole, ok = num(l.value(ctx, c, of)); !ok || whole <= 0 {
			return 0, false
		}
	}
	return max(0, min(100, math.Round(x/whole*100))), true
}

// points is the score out of 100 the reader gave, also while others still
// answer; of several groups that of the last.
func (l *lister) points(ctx context.Context, c *store.Case) any {
	p, _, err := l.s.Process(ctx, c.VersionID)
	if err != nil || c.Instance == nil || l.by.ID == "" {
		return nil
	}
	var out any
	at := ""
	for id := range p.Nodes {
		pn := scorePanel(p, id)
		if pn == nil {
			continue
		}
		rows, _ := c.Instance.Vars[pn.Result].([]any)
		for _, x := range rows {
			r, _ := x.(map[string]any)
			if f, ok := toFloat(r["total"]); ok && r["by"] == l.by.ID && strOf(r["at"]) >= at {
				out, at = f, strOf(r["at"])
			}
		}
	}
	return out
}

// answered are the cases in whose group, one that votes or gives points, the
// reader has said something.
func (l *lister) answered(ctx context.Context) (map[string][]string, error) {
	ws, err := l.s.S.WorkOf(ctx, l.by.ID, nil)
	out := map[string][]string{}
	for _, w := range ws {
		if w.CompletedBy == l.by.ID && w.Status == store.WorkDone && !w.Extra {
			out[w.CaseID] = append(out[w.CaseID], w.Node)
		}
	}
	return out, err
}

func (l *lister) inGroup(ctx context.Context, c *store.Case, nodes []string) bool {
	if len(nodes) == 0 {
		return false
	}
	p, _, err := l.s.Process(ctx, c.VersionID)
	return err == nil && slices.ContainsFunc(nodes, func(id string) bool { return inGroupStep(p, id) })
}

func inGroupStep(p *bpmn.Process, id string) bool {
	pn, err := engine.PanelOf(p.Nodes[id])
	return err == nil && pn != nil && pn.Kind != "levels"
}

func (l *lister) loadWork(ctx context.Context, app string) error {
	ws, err := l.s.S.OpenWorkHeads(ctx, app)
	l.work = map[string][]store.WorkHead{}
	for _, w := range ws {
		l.work[w.CaseID] = append(l.work[w.CaseID], w)
	}
	return err
}

func (l *lister) workOfPage(ctx context.Context, cs []*store.Case) error {
	l.work, l.open = map[string][]store.WorkHead{}, map[string]*store.Work{}
	if len(cs) == 0 {
		return nil
	}
	if len(cs) > maxListPage { // an export
		return l.loadWork(ctx, "")
	}
	ids := make([]string, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	l.g.page = ids
	ws, err := l.s.S.ListWork(ctx, store.WorkFilter{CaseIDs: ids, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	for _, w := range ws {
		l.open[w.ID] = w
		l.work[w.CaseID] = append(l.work[w.CaseID], store.HeadOf(w))
	}
	return err
}

// ---- words

// found asks the index; whether the person may read what matched is asked later.
func (s *Service) found(ctx context.Context, q store.SearchQuery) (ids []string, more bool, err error) {
	if len(q.Groups) == 0 && len(q.Not) == 0 {
		return []string{}, false, nil
	}
	if _, err := s.RefreshIndex(ctx, 2000); err != nil {
		return nil, false, err
	}
	q.Limit = maxListHits + 1
	if ids, err = s.S.SearchIDs(ctx, q); len(ids) > maxListHits {
		return ids[:maxListHits], true, err
	}
	return ids, false, err
}

type textPart struct{ label, text string }

// parts are the texts of a case this person may read, with the name of each.
func (l *lister) parts(ctx context.Context, c *store.Case) []textPart {
	out := []textPart{{"Case no.", c.Number}, {"Case", c.Title}}
	if c.Instance == nil {
		return out
	}
	keys := make([]string, 0, len(c.Instance.Vars))
	for k := range c.Instance.Vars {
		if !systemVars[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		var xs []string
		v := l.view.Field(ctx, c, k)
		textOf(v, func(x string) {
			xs = append(xs, x)
			if n := l.words.names.label(c.ProcessKey, "data."+k, x); n != x { // the word of a choice, the name of an organisation
				xs = append(xs, n)
			}
		})
		if len(xs) > 0 {
			out = append(out, textPart{firstNonEmpty(l.words.names["field:data."+k], k), strings.Join(xs, " ")})
		}
	}
	return out
}

// more are the remarks and files of a case, which are not fields of it.
func (l *lister) more(ctx context.Context, c *store.Case) []textPart {
	var out []textPart
	fv := l.s.fieldView(ctx, l.by, c)
	for k, r := range l.view.of(ctx, c.VersionID) { // a list shows nothing whose viewing is logged
		if r.logView {
			fv.Hidden[k] = true
		}
	}
	audit, _ := l.s.S.ListAudit(ctx, c.ID, 500)
	audit = l.s.aboutKnown(ctx, l.by, c, audit)
	var said []string
	for _, a := range RedactAudit(audit, fv) {
		if strings.HasPrefix(a.Action, "extra.") {
			continue // what was asked and answered is closed there
		}
		for k, v := range a.Data {
			if !skipAuditKeys[k] && k != "name" {
				textOf(v, func(x string) { said = append(said, x) })
			}
		}
	}
	out = append(out, textPart{"Remarks", strings.Join(said, "\n")})
	if fs, err := l.s.files(); err == nil {
		files, _ := fs.ListFiles(ctx, c.ID)
		hidden := l.s.hiddenFiles(ctx, l.by, c)
		for _, f := range files {
			if !f.Deleted && (!hidden[f.ID] || f.UploadedBy == l.by.ID) {
				text := f.Name
				if f.Class != "confidential" {
					text += "\n" + f.Text
				}
				out = append(out, textPart{"Files", text})
			}
		}
	}
	return out
}

func joined(ps []textPart) string {
	xs := make([]string, len(ps))
	for i, p := range ps {
		xs[i] = p.text
	}
	return strings.Join(xs, "\n")
}

// finds says how well the words fit what the person may read: 0 in the number
// or title, 1 in a field, 2 in a remark or file, -1 not at all.
func (l *lister) finds(ctx context.Context, c *store.Case, q store.SearchQuery) int {
	if ok, _ := q.Match(c.Number + "\n" + c.Title); ok && len(q.Not) == 0 {
		return 0
	}
	ps := l.parts(ctx, c)
	if ok, _ := q.Match(joined(ps)); ok && len(q.Not) == 0 {
		return 1
	}
	if l.deep++; l.deep > maxDeepLooks {
		return -1
	}
	if ok, _ := q.Match(joined(append(ps, l.more(ctx, c)...))); ok {
		return 2
	}
	return -1
}

// where names the field the words were found in, with the text around them.
func (l *lister) where(ctx context.Context, c *store.Case, q store.SearchQuery) (string, []SnippetPart) {
	hit := func(ps []textPart) *textPart {
		for _, g := range q.Groups {
			for i := range ps {
				for _, w := range g {
					if strings.Contains(strings.ToLower(ps[i].text), strings.ToLower(w)) {
						return &ps[i]
					}
				}
			}
		}
		return nil
	}
	p := hit(l.parts(ctx, c))
	if p == nil {
		p = hit(l.more(ctx, c))
	}
	if p == nil {
		return "", nil
	}
	return p.label, Snippet(p.text, q, 60)
}

// ---- export

// ListPrint is how the screen of whoever exports words a list.
type ListPrint struct {
	Title string            `json:"title,omitempty"`
	Heads []string          `json:"heads,omitempty"` // of the columns
	Words map[string]string `json:"words,omitempty"` // of states, yes and the total
	Thai  bool              `json:"thai,omitempty"`  // years of the Buddhist era
}

// ExportList writes a list as it is shown, every page of it, as xlsx or pdf.
func (s *Service) ExportList(ctx context.Context, by Actor, in ListAsk, format string, p ListPrint) (*File, error) {
	if format != "pdf" && format != "xlsx" {
		return nil, invalid("format must be pdf or xlsx")
	}
	in.Page, in.Only, in.Hits, in.Band, in.Size, in.right = 1, false, false, false, MaxExportRows, rightOf(format)
	a, err := s.caseTable(ctx, by, in, MaxExportRows)
	if err != nil {
		return nil, err
	}
	note := a.Note
	if a.Total > len(a.Rows) {
		note = fmt.Sprintf("only the first %d cases are included", len(a.Rows))
	}
	if note, err = leftOut(note, a.left, len(a.Rows), in.right); err != nil {
		return nil, err
	}
	t := a.table(p)
	if err := s.audit(ctx, by, "export.cases", "export", "", map[string]any{"format": format, "list": a.View.Name, "columns": a.View.Keys(),
		"filters": slices.Concat(a.View.Filters, in.More), "q": a.View.Q, "rows": len(a.Rows)}); err != nil {
		return nil, err
	}
	return tableFile(t, map[bool]string{true: "th", false: "en"}[p.Thai], format, s.Now(), note, fmt.Sprintf("%d %s", a.Total, firstNonEmpty(p.Words["cases"], "cases")))
}

// table is the list for print; a group has a line of its own above its cases.
func (a *ListAnswer) table(p ListPrint) *report.Table {
	t := &report.Table{Title: firstNonEmpty(p.Title, a.View.Name, "Cases"), Money: map[int]bool{}, Decimals: map[int]int{}}
	for i, c := range a.Columns {
		if len(p.Heads) == len(a.Columns) && p.Heads[i] != "" {
			c.Label = p.Heads[i]
		} else {
			c.Label = labelUnit(store.DataField{Label: c.Label, Type: c.Type, Unit: c.Unit})
		}
		if c.Decimals != nil {
			t.Decimals[i] = *c.Decimals
		}
		t.Columns = append(t.Columns, c.Label)
		t.Money[i] = c.Type == "money"
	}
	word := func(w string) string { return firstNonEmpty(p.Words[w], w) }
	cell := func(kind string, v any) any {
		if kind == "money" {
			v = asAmount(v)
		}
		switch x := v.(type) {
		case time.Time:
			return x.In(time.Local)
		case bool:
			return word(strconv.FormatBool(x))
		case string:
			if kind == "status" {
				return word(x)
			}
		case float64:
			if kind == "year" && p.Thai {
				return strconv.Itoa(int(x) + 543)
			}
			if kind == "year" {
				return strconv.Itoa(int(x))
			}
			if kind == "progress" {
				return fmt.Sprintf("%.0f%%", x)
			}
		}
		return v
	}
	line := func(label string, sums map[string]float64) []any {
		row := make([]any, len(a.Columns))
		for i, c := range a.Columns {
			if f, ok := sums[c.Key]; ok && c.Total {
				row[i] = f
			}
		}
		if len(row) > 0 && row[0] == nil {
			row[0] = label
		}
		return row
	}
	at := -1
	for _, r := range a.Rows {
		if r.Group < len(a.Groups) && r.Group != at {
			at = r.Group
			label := "—"
			if a.Groups[at].Label != nil {
				label = report.Cell(cell(a.GroupType, a.Groups[at].Label))
			}
			t.Rows = append(t.Rows, line(fmt.Sprintf("%s (%d)", label, a.Groups[at].Count), a.Groups[at].Sums))
		}
		row := make([]any, len(r.Cells))
		for i, v := range r.Cells {
			row[i] = cell(a.Columns[i].Type, v)
		}
		t.Rows = append(t.Rows, row)
	}
	if len(a.Sums) > 0 {
		t.Totals = line(word("Total"), a.Sums)
	}
	return t
}
