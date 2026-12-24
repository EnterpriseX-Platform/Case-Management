package app

// How a list of cases is drawn when it is more than a table: cards, small
// lines under a value, the button to the reader's own work, and the band
// above the list that counts all its cases.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// ListMark names the group of a summary a case is in. The stage and the
// groups have names of their own; "cancelled" and "other" are said by the
// screen in the language of the reader.
type ListMark struct {
	Key   string     `json:"key,omitempty"`
	Label store.Text `json:"label,omitzero"`
	Color string     `json:"color,omitempty"`
}

type BandPart struct {
	ListMark
	Count int     `json:"count"`
	Sum   float64 `json:"sum"`
}

// ListBand is the summary above a list.
type ListBand struct {
	Figure *CaseColumn `json:"figure,omitempty"` // what is added up
	Org    string      `json:"org,omitempty"`    // whose cases, in a list of one's own organisation
	Count  int         `json:"count"`
	Sum    float64     `json:"sum"`
	Part   *BandPart   `json:"part,omitempty"`
	Groups []BandPart  `json:"groups,omitempty"` // those that have cases; together they are all of them
}

func (c CaseColumn) decimals() int {
	if c.Decimals != nil {
		return *c.Decimals
	}
	return 2
}

// lay says which columns and parts an answer has. On paper what stands under
// a value is a column of its own.
func (a *ListAnswer) lay(w *caseWords, types []string, v *store.WorkView, paper bool, lang string) {
	keys := v.Keys()
	column := func(k string) CaseColumn { return named(v, w.columnOf(types, k), lang) }
	part := func(k string) {
		if k != "" && !slices.ContainsFunc(a.Parts, func(c CaseColumn) bool { return c.Key == k }) {
			a.Parts = append(a.Parts, column(k))
		}
	}
	for _, k := range v.Columns {
		c := column(k.Key)
		if !paper {
			c.Under = k.Under
		}
		a.Columns = append(a.Columns, c)
		for _, u := range k.Under {
			if !paper {
				part(u)
			} else if !contains(keys, u) {
				keys = append(keys, u)
				a.Columns = append(a.Columns, column(u))
			}
		}
	}
	if paper || v.Look != "cards" {
		return
	}
	card := store.ViewCard{Under: []string{"number"}, State: "stage", Date: "createdAt"}
	if v.Card != nil {
		card = *v.Card
	} else if i := slices.IndexFunc(a.Columns, func(c CaseColumn) bool { return c.Type == "money" }); i >= 0 {
		card.Figure = a.Columns[i].Key
	}
	card.Title = firstNonEmpty(card.Title, "title")
	a.Card = &card
	for _, k := range append([]string{card.Title, card.Tile, cardState(card.State), card.Figure, card.Date}, card.Under...) {
		part(k)
	}
}

// cardState: the group of the summary is no part of the row there, it comes as State.
func cardState(k string) string {
	if k == summaryKey {
		return ""
	}
	return k
}

// named is a column with the word the list has for it.
func named(v *store.WorkView, c CaseColumn, lang string) CaseColumn {
	c.Label = firstNonEmpty(v.Labels[c.Key].In(lang), c.Label)
	return c
}

// pickAsk is what decides which cases are in a list.
type pickAsk struct {
	view  *store.WorkView
	app   string
	rules []store.ViewRule
	year  int
	every []string // columns asked of every case
	keys  []string // and those only shown
	right string
}

// cases are those of a list the person may see.
func (l *lister) cases(ctx context.Context, in pickAsk) ([]*store.Case, error) {
	s, v := l.s, in.view
	every := slices.Concat(ruleFields(in.rules), in.every)
	asked := slices.Concat(every, in.keys)
	q := store.HeadQuery{App: in.app, Limit: MaxListCases + 1, Vars: append(varsOf(append(s.scopeKeys(ctx), asked...)), l.words.behind(asked)...)}
	if v.Scope == "mine" {
		q.CreatedBy = l.by.ID
	}
	s.inYear(ctx, &q, in.app, in.year)
	narrow(&q, in.rules)

	var find store.SearchQuery
	searching := strings.TrimSpace(v.Q) != ""
	if searching {
		find = ParseSearch(v.Q)
		ids, more, err := s.found(ctx, find)
		if err != nil {
			return nil, err
		}
		if more {
			l.note = fmt.Sprintf("only the %d cases changed last are searched: add a word", maxListHits)
		}
		q.IDs, q.AllVars = ids, true
	}
	cs, err := s.S.CaseHeads(ctx, q)
	if err != nil {
		return nil, err
	}
	if len(cs) > MaxListCases {
		cs, l.note = cs[:MaxListCases], fmt.Sprintf("only the newest %d cases are looked at", MaxListCases)
	}
	if asksWork(every) || v.Scope == "held" {
		if err := l.loadWork(ctx, in.app); err != nil {
			return nil, err
		}
	}
	var mine map[string][]string
	if v.Answered == "me" {
		if mine, err = l.answered(ctx); err != nil {
			return nil, err
		}
	}
	org := ""
	if v.Scope == "org" {
		org = s.orgOf(ctx, l.by.ID)
	}
	l.rank = map[string]int{}
	kept := cs[:0]
	for _, c := range cs {
		// the organisations below belong to it too; whether the person may see such a case is asked next
		if v.Scope == "org" && !s.orgReaches(ctx, org, c.Organization, true) ||
			v.Scope == "held" && !slices.ContainsFunc(l.work[c.ID], func(w store.WorkHead) bool { return w.Assignee == l.by.ID }) ||
			mine != nil && !l.inGroup(ctx, c, mine[c.ID]) {
			continue
		}
		acc := l.g.access(ctx, s, l.by, c)
		if !acc.Can("view") || !l.all(ctx, c, in.rules) {
			continue
		}
		if searching {
			r := l.finds(ctx, c, find)
			if r < 0 {
				continue
			}
			l.rank[c.ID] = r
		}
		if in.right != "" && !acc.May(in.right) {
			l.left++
			continue
		}
		kept = append(kept, c)
	}
	if searching && l.deep > maxDeepLooks && l.note == "" {
		l.note = "not every remark and file could be searched: add a word"
	}
	return kept, nil
}

// ---- the band

func summaryFields(s *store.ViewSummary) []string {
	if s == nil {
		return nil
	}
	var out []string
	if s.Part != nil {
		out = ruleFields(s.Part.Where)
	}
	for _, g := range s.Groups {
		out = append(out, ruleFields(g.Where)...)
	}
	return out
}

// other looks at a list that is not the one being shown.
func (l *lister) other(ctx context.Context, of *store.WorkView, app string, year int, every []string) ([]*store.Case, error) {
	b := &lister{s: l.s, by: l.by, now: l.now, g: l.g, words: l.words, view: l.view, sum: of.Summary, who: l.who}
	if contains(ruleFields(of.Filters), summaryKey) {
		every = append(every, summaryFields(of.Summary)...)
	}
	out, err := b.cases(ctx, pickAsk{view: of, app: app, rules: of.Filters, year: year, every: every})
	if b.work != nil && l.work == nil { // conditions about the work ask for it again
		l.work = b.work
	}
	return out, err
}

// whole are the cases of a list before the reader narrowed it.
func (l *lister) whole(ctx context.Context, v *store.WorkView, own, app string, year int) ([]*store.Case, error) {
	of := *v
	of.Q = own
	every := slices.Concat(summaryFields(v.Summary), v.Asks)
	if v.Summary != nil {
		every = append(every, v.Summary.Figure)
	}
	return l.other(ctx, &of, app, year, every)
}

// counted are the cases of another list a band is about, and their case types.
// nil: that list is not open to the reader.
func (l *lister) counted(ctx context.Context, v *store.WorkView, app string, year int) ([]*store.Case, []string, error) {
	of, err := l.s.CaseView(ctx, l.by, v.Summary.Of)
	if errors.Is(err, ErrForbidden) || errors.Is(err, store.ErrNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if app == "" {
		app = of.App // as its builder sees it, from outside the app
	}
	out, err := l.other(ctx, of, app, year, append(summaryFields(v.Summary), v.Summary.Figure))
	return out, l.typesOf(ctx, app, of.Filters), err
}

// ---- what the reader may choose from

// ListQuestion is a column the reader narrows a list by, with what its cases
// have there.
type ListQuestion struct {
	CaseColumn
	Choices []AskChoice `json:"choices"`
}

type AskChoice struct {
	Value string `json:"value"` // of a condition "one of"
	Label string `json:"label"`
	Color string `json:"color,omitempty"`
	order any
}

const maxChoices = 300

func (l *lister) questions(ctx context.Context, v *store.WorkView, types []string, cs []*store.Case) []ListQuestion {
	out := []ListQuestion{}
	for _, k := range v.Asks {
		q := ListQuestion{CaseColumn: named(v, l.words.columnOf(types, k), langOf(ctx)), Choices: []AskChoice{}}
		// two case types may have one stage under two keys, or two stages under
		// one key: a condition cannot tell the latter apart, so they are one choice
		at, of := map[string]int{}, map[string]int{} // by their words and by their values
		add := func(value, label, color string, order any) {
			if value == "" || label == "" || strings.Contains(value, ",") {
				return
			}
			i, named := at[label]
			j, held := of[value]
			switch {
			case named && held && i != j: // both are there already and turn out to be one
				q.Choices[i].Value += "," + q.Choices[j].Value
				q.Choices[i].Label += " / " + q.Choices[j].Label
				q.Choices[j].Value = ""
				for _, m := range []map[string]int{at, of} {
					for k, n := range m {
						if n == j {
							m[k] = i
						}
					}
				}
			case named && !held:
				q.Choices[i].Value += "," + value
				of[value] = i
			case held && !named:
				q.Choices[j].Label += " / " + label
				at[label] = j
			case !named && len(q.Choices) < maxChoices:
				at[label], of[value] = len(q.Choices), len(q.Choices)
				q.Choices = append(q.Choices, AskChoice{Value: value, Label: label, Color: color, order: order})
			}
		}
		for _, c := range cs {
			switch x := l.value(ctx, c, k).(type) {
			case nil:
			case []any:
				for _, o := range x {
					if s, ok := o.(string); ok {
						n := l.words.names.label(c.ProcessKey, k, s)
						add(s, n, l.words.tones[c.ProcessKey+"|"+k+"|"+s], thaiKey(n))
					}
				}
			case string:
				tone := l.words.tones[c.ProcessKey+"|"+k+"|"+x]
				if k == summaryKey {
					m, _ := l.mark(ctx, l.sum, c)
					tone = m.Color
				}
				n, order := "", l.sortKey(ctx, c, k)
				if k == "stage" { // also of a cancelled case: the condition asks where it stands
					n, order = l.words.names.label(c.ProcessKey, k, x), float64(l.words.order[c.ProcessKey+"|"+x])
				} else {
					n, _ = l.shown(ctx, c, k).(string)
				}
				add(x, n, tone, order)
			case float64:
				n := strconv.FormatFloat(x, 'f', -1, 64)
				add(n, n, "", x)
			case bool:
				n, order := "No", 1.0
				if x {
					n, order = "Yes", 0
				}
				add(strconv.FormatBool(x), say(firstNonEmpty(langOf(ctx), "th"), n), "", order)
			}
		}
		q.Choices = slices.DeleteFunc(q.Choices, func(c AskChoice) bool { return c.Value == "" })
		slices.SortStableFunc(q.Choices, func(a, b AskChoice) int { return before(a.order, b.order, false) })
		out = append(out, q)
	}
	return out
}

// fits says that a case is in a part or a group. One without a condition,
// which its builder has not finished, has no cases.
func (l *lister) fits(ctx context.Context, c *store.Case, p store.ViewPart) bool {
	return len(p.Where) > 0 && l.all(ctx, c, p.Where)
}

func hasGroups(s *store.ViewSummary) bool { return s != nil && (s.By != "" || len(s.Groups) > 0) }

// groupKey is what conditions compare: the stage, "cancelled", "other", or the
// place of a group of its own, from 1.
func (l *lister) groupKey(ctx context.Context, c *store.Case) string {
	if !hasGroups(l.sum) || l.in {
		return ""
	}
	l.in = true // a group that asks for the group itself has no answer
	defer func() { l.in = false }()
	m, n := l.mark(ctx, l.sum, c)
	if m.Key != "" {
		return m.Key
	}
	return strconv.Itoa(n + 1)
}

// markWord is a group in the language of the reader, as the screen says it (markName).
func markWord(ctx context.Context, m ListMark) string {
	lang := firstNonEmpty(langOf(ctx), "th")
	if s := m.Label.In(lang); s != "" {
		return s
	}
	return map[string]store.Text{"cancelled": {Th: "ยกเลิกแล้ว", En: "Cancelled"}, "other": {Th: "อื่นๆ", En: "Other"}}[m.Key].In(lang)
}

// mark is the group of a summary a case is in, and its place among them.
func (l *lister) mark(ctx context.Context, s *store.ViewSummary, c *store.Case) (ListMark, int) {
	const last = math.MaxInt
	other := ListMark{Key: "other"}
	if s == nil {
		return other, last
	}
	if s.By == "stage" {
		// a cancelled case stands at a stage it did not reach
		if c.Status == "cancelled" {
			return ListMark{Key: "cancelled", Color: "6"}, last - 1
		}
		if c.Stage == "" {
			return other, last
		}
		k := c.ProcessKey + "|"
		n := l.words.order[k+c.Stage]
		if n == 0 {
			n = last - 2
		}
		return ListMark{Key: c.Stage, Label: store.Text{Th: l.words.names.label(c.ProcessKey, "stage", c.Stage)}, Color: l.words.tones[k+"stage|"+c.Stage]}, n
	}
	for i, g := range s.Groups {
		if l.fits(ctx, c, g) {
			return ListMark{Label: g.Label, Color: g.Color}, i
		}
	}
	return other, last
}

func (l *lister) band(ctx context.Context, s *store.ViewSummary, types []string, cs []*store.Case) *ListBand {
	out := &ListBand{Count: len(cs)}
	dec := 2
	if s.Figure != "" {
		c := l.words.columnOf(types, s.Figure)
		out.Figure, dec = &c, c.decimals()
	}
	if s.Part != nil {
		out.Part = &BandPart{ListMark: ListMark{Label: s.Part.Label, Color: s.Part.Color}}
	}
	at, place := map[string]int{}, map[string]int{}
	for _, c := range cs {
		f := 0.0
		if s.Figure != "" {
			f, _ = num(l.value(ctx, c, s.Figure))
		}
		out.Sum += f
		if out.Part != nil && l.fits(ctx, c, *s.Part) {
			out.Part.Count++
			out.Part.Sum += f
		}
		if !hasGroups(s) {
			continue
		}
		m, n := l.mark(ctx, s, c)
		k := m.Label.String() // two case types may have the same stage
		if k == "" {
			k = "|" + m.Key
		}
		i, ok := at[k]
		if !ok {
			i = len(out.Groups)
			at[k], place[k] = i, n
			out.Groups = append(out.Groups, BandPart{ListMark: m})
		}
		place[k] = min(place[k], n)
		out.Groups[i].Count++
		out.Groups[i].Sum += f
	}
	key := func(g BandPart) int {
		if k := g.Label.String(); k != "" {
			return place[k]
		}
		return place["|"+g.Key]
	}
	slices.SortStableFunc(out.Groups, func(a, b BandPart) int { return cmp.Compare(key(a), key(b)) })
	out.Sum = roundTo(out.Sum, dec)
	if out.Part != nil {
		out.Part.Sum = roundTo(out.Part.Sum, dec)
	}
	for i := range out.Groups {
		out.Groups[i].Sum = roundTo(out.Groups[i].Sum, dec)
	}
	return out
}

// ---- the button of a row

// todo is the open work of a case that waits for this very person: what is
// theirs first, then what one of their roles may take. Whoever may do the
// work of others too is not offered it here.
func (l *lister) todo(ctx context.Context, c *store.Case) string {
	if c.Status != "running" {
		return ""
	}
	l.g.now = c // poolAllowed asks about this one
	if l.roles == nil {
		l.roles = append([]string{}, l.s.effectiveRoles(ctx, l.by)...)
	}
	for _, mine := range []bool{true, false} {
		for _, h := range l.work[c.ID] {
			if mine != (h.Assignee == l.by.ID) || !mine && (h.Assignee != "" || h.Role != "" && !contains(l.roles, h.Role)) {
				continue
			}
			if w := l.open[h.ID]; w != nil && l.s.canWork(ctx, l.by, w) && l.s.poolAllowed(ctx, l.by, w) && !l.s.barred(ctx, l.by.ID, w, c) {
				return w.ID
			}
		}
	}
	return ""
}

// ---- what a list may say

var listLooks = []string{"", "cards"}

// checkLook refuses a look nobody could draw, and gives the fields and
// conditions it uses.
func checkLook(v *store.WorkView, name string) (fields []string, rules []store.ViewRule, err error) {
	if !contains(listLooks, v.Look) {
		return nil, nil, invalid("%s: unknown look %q", name, v.Look)
	}
	for _, c := range v.Columns {
		if len(c.Under) > 5 {
			return nil, nil, invalid("%s: at most 5 columns stand under another", name)
		}
		fields = append(fields, c.Under...)
	}
	s := v.Summary
	for _, k := range v.Asks {
		if k == "" || strings.HasSuffix(k, "At") || k == "number" || k == "title" {
			return nil, nil, invalid("%s: choose a column with a few values to narrow the list by", name)
		}
	}
	if len(v.Asks) > 6 {
		return nil, nil, invalid("%s: the reader narrows a list by at most 6 columns", name)
	}
	fields = append(fields, v.Asks...)
	texts := []store.Text{v.Heading, v.Hint, v.Empty}
	for k, x := range v.Labels {
		fields, texts = append(fields, k), append(texts, x)
	}
	if v.Lead != nil {
		if texts = append(texts, v.Lead.Figure); s == nil {
			return nil, nil, invalid("%s: the line under the title needs a summary", name)
		}
	}
	if v.New != nil {
		texts = append(texts, v.New.Label)
	}
	if s != nil && s.Part != nil {
		texts = append(texts, s.Part.Of)
	}
	for _, x := range texts {
		if len([]rune(x.Th)) > 200 || len([]rune(x.En)) > 200 {
			return nil, nil, invalid("%s: a text is too long", name)
		}
	}
	if c := v.Card; c != nil {
		if len(c.Under) > 5 {
			return nil, nil, invalid("%s: at most 5 columns stand under another", name)
		}
		fields = append(append(fields, c.Tile, c.Title, c.Figure, c.Date), c.Under...)
		if c.State != "summary" {
			fields = append(fields, c.State)
		} else if !hasGroups(s) {
			return nil, nil, invalid("%s: the summary has no groups to show as the state", name)
		}
	}
	if v.Act != nil && v.Act.Label.String() == "" {
		return nil, nil, invalid("%s: the button needs a text", name)
	}
	if v.Set = strings.TrimSpace(v.Set); len([]rune(v.Set)) > 40 {
		return nil, nil, invalid("%s: the name of the row of tabs is too long", name)
	}
	if len(v.Sorts) > 20 {
		return nil, nil, invalid("%s: at most 20 ways to sort", name)
	}
	for _, x := range v.Sorts {
		if x.Key == "" || !contains([]string{"", "asc", "desc"}, x.Dir) {
			return nil, nil, invalid("%s: choose a column and a direction to sort by", name)
		}
		fields = append(fields, x.Key)
	}
	if s == nil {
		return fields, rules, nil
	}
	if s.By != "" && s.By != "stage" || s.By != "" && len(s.Groups) > 0 {
		return nil, nil, invalid("%s: the summary counts by stage or by groups of its own", name)
	}
	if len(s.Groups) > 20 {
		return nil, nil, invalid("%s: a summary has at most 20 groups", name)
	}
	fields = append(fields, s.Figure)
	parts := s.Groups
	if s.Part != nil {
		parts = append(slices.Clone(parts), *s.Part)
	}
	for _, p := range parts {
		if p.Label.String() == "" {
			return nil, nil, invalid("%s: a group of the summary needs a name", name)
		}
		if p.Color != "" && (len(p.Color) != 1 || p.Color < "1" || p.Color > "8") {
			return nil, nil, invalid("%s: choose a colour", name)
		}
		if contains(ruleFields(p.Where), summaryKey) {
			return nil, nil, invalid("%s: a group of the summary cannot ask for the group itself", name)
		}
		rules = append(rules, p.Where...)
	}
	return fields, rules, nil
}
