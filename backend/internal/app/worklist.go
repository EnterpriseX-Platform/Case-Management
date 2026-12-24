package app

// The work list, worked out here over all the work a person has: what a page
// shows, how many fit and how many wait are right however much there is.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// WorkAsk is what a page of the work list is asked with.
type WorkAsk struct {
	// Scope: mine, queue (nobody has taken it), held (by colleagues), all (of
	// everybody, for supervisors); empty = all one can do.
	Scope   string           `json:"scope,omitempty"`
	Case    string           `json:"case,omitempty"`   // only of this case
	Fields  []string         `json:"fields,omitempty"` // case data that comes with the rows
	Filters []store.ViewRule `json:"filters,omitempty"`
	Q       string           `json:"q,omitempty"` // in the number, the title, the step and Fields
	// SortBy and GroupBy: a column of the list, or data.<field>.
	SortBy   string `json:"sortBy,omitempty"`
	SortDesc bool   `json:"sortDesc,omitempty"`
	GroupBy  string `json:"groupBy,omitempty"`
	Page     int    `json:"page,omitempty"`
	Size     int    `json:"size,omitempty"` // 25; at most 100
	Only     bool   `json:"only,omitempty"` // the counts alone
}

// WorkCounts are over all one can do, whatever the page shows.
type WorkCounts struct {
	All   int `json:"all"`
	Mine  int `json:"mine"`
	Queue int `json:"queue"`
	Late  int `json:"late"`
	Today int `json:"today"` // due today and not late yet
	Soon  int `json:"soon"`  // within seven days, today among them
}

type WorkPage struct {
	Rows   []map[string]any `json:"rows"` // as of GET /api/worklist, and "group": which of Groups
	Total  int              `json:"total"`
	Page   int              `json:"page"`
	Size   int              `json:"size"`
	Counts WorkCounts       `json:"counts"`
	Groups []WorkGroup      `json:"groups,omitempty"`
	// GroupBy is what Groups were made by: a page still shows an answer when
	// something else is chosen already.
	GroupBy string `json:"groupBy,omitempty"`
	// Around is the work before and after in the same order, to go through it
	// from one to the next beyond the page.
	Around []string `json:"around"`
}

type WorkGroup struct {
	Count int `json:"count"` // of all pages
}

const workAround = 100

// WorkList is one page of the work list.
func (s *Service) WorkList(ctx context.Context, by Actor, in WorkAsk) (*WorkPage, error) {
	ctx, _ = withGlance(ctx)
	own, err := s.Inbox(ctx, by, false)
	if err != nil {
		return nil, err
	}
	out := &WorkPage{Rows: []map[string]any{}, Around: []string{}, Page: 1, Size: 25, Counts: s.countWork(by, own)}
	if in.Only {
		return out, nil
	}
	if in.Size > 0 {
		out.Size = min(in.Size, 100)
	}
	ws := own
	switch {
	case in.Scope == "held":
		ws, err = s.Held(ctx, by)
	case in.Scope == "all" && by.Has(RoleSupervisor):
		ws, err = s.Inbox(ctx, by, true)
	}
	if err != nil {
		return nil, err
	}
	l := &workLook{s: s, by: by, ask: in, now: s.Now()}
	in.Q = strings.ToLower(strings.TrimSpace(in.Q))
	if err := l.bring(ctx, ws); err != nil {
		return nil, err
	}
	kept := make([]*store.Work, 0, len(ws))
	for _, w := range ws {
		if in.Scope == "mine" && w.Assignee != by.ID || in.Scope == "queue" && w.Assignee != "" || in.Case != "" && w.CaseID != in.Case {
			continue
		}
		if l.fits(w) && l.says(w, in.Q) {
			kept = append(kept, w)
		}
	}
	if in.SortBy != "" {
		vals := map[string]any{}
		for _, w := range kept {
			vals[w.ID] = l.value(w, in.SortBy)
		}
		slices.SortStableFunc(kept, func(a, b *store.Work) int {
			return compareWork(vals[a.ID], vals[b.ID], in.SortDesc)
		})
	}
	of := map[string]int{} // by work: its group
	if out.GroupBy = in.GroupBy; in.GroupBy != "" {
		at := map[string]int{}
		for _, w := range kept { // a group stands where its first piece of work does
			k := l.group(w, in.GroupBy)
			i, ok := at[k]
			if !ok {
				i = len(out.Groups)
				at[k], out.Groups = i, append(out.Groups, WorkGroup{})
			}
			of[w.ID] = i
			out.Groups[i].Count++
		}
		slices.SortStableFunc(kept, func(a, b *store.Work) int { return cmp.Compare(of[a.ID], of[b.ID]) })
	}
	out.Total = len(kept)
	last := max(1, (out.Total+out.Size-1)/out.Size)
	out.Page = min(max(in.Page, 1), last)
	from := (out.Page - 1) * out.Size
	to := min(from+out.Size, out.Total)
	for _, w := range kept[max(0, from-workAround):min(out.Total, to+workAround)] {
		out.Around = append(out.Around, w.ID)
	}
	out.Rows = s.WithCaseData(ctx, by, kept[from:to], in.Fields)
	if in.GroupBy != "" {
		for i, w := range kept[from:to] {
			out.Rows[i]["group"] = of[w.ID]
		}
	}
	return out, nil
}

func (s *Service) countWork(by Actor, ws []*store.Work) (n WorkCounts) {
	now := s.Now().In(time.Local)
	end := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.Local)
	n.All = len(ws)
	for _, w := range ws {
		switch w.Assignee {
		case by.ID:
			n.Mine++
		case "":
			n.Queue++
		}
		switch d := w.DueAt; {
		case d == nil:
		case d.Before(now):
			n.Late++
		case d.Before(end):
			n.Today++
			n.Soon++
		case d.Before(end.AddDate(0, 0, 6)):
			n.Soon++
		}
	}
	return n
}

// casesOf reads the cases of work together, not one by one. Of their data only
// the fields named come along.
func (s *Service) casesOf(ctx context.Context, ws []*store.Work, fields []string) (map[string]*store.Case, error) {
	ids, seen := []string{}, map[string]bool{}
	for _, w := range ws {
		if !seen[w.CaseID] {
			seen[w.CaseID] = true
			ids = append(ids, w.CaseID)
		}
	}
	out := make(map[string]*store.Case, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	cs, err := s.S.CaseHeads(ctx, store.HeadQuery{IDs: ids, Vars: fields})
	for _, c := range cs {
		out[c.ID] = c
	}
	return out, err
}

// atHand gives the rules of who may do work the cases they ask about.
func (s *Service) atHand(ctx context.Context, ws []*store.Work) (context.Context, error) {
	cs, err := s.casesOf(ctx, ws, []string{"initiator"}) // a step may be kept from who asked for it
	if err != nil {
		return ctx, err
	}
	ctx, g := withGlance(ctx)
	g.cases = cs
	for id := range cs {
		g.page = append(g.page, id)
	}
	return ctx, nil
}

// workLook reads what a rule, a column or the order asks of a piece of work.
type workLook struct {
	s     *Service
	by    Actor
	ask   WorkAsk
	now   time.Time
	cases map[string]*store.Case
	vars  map[string]map[string]any // what the person may see of the data
	stage map[string]string         // by case, the name
	types map[string]string
	who   map[string]string
	roles map[string]store.Text
}

// bring reads only what is asked for: most lists need no case at all.
func (l *workLook) bring(ctx context.Context, ws []*store.Work) error {
	asked := []string{l.ask.SortBy, l.ask.GroupBy}
	for _, f := range l.ask.Filters {
		asked = append(asked, f.Field)
	}
	if strings.TrimSpace(l.ask.Q) != "" {
		for _, f := range l.ask.Fields {
			asked = append(asked, "data."+f)
		}
	}
	data := slices.ContainsFunc(asked, func(k string) bool { return strings.HasPrefix(k, "data.") })
	if contains(asked, "assignee") {
		var ids []string
		for _, w := range ws {
			if w.Assignee != "" {
				ids = append(ids, w.Assignee)
			}
		}
		l.who = l.s.People(ctx, ids...)
	}
	if contains(asked, "role") {
		l.roles = l.s.RoleTitles(ctx)
	}
	if !data && !contains(asked, "stage") && !contains(asked, "caseType") {
		return nil
	}
	var wanted []string
	for _, k := range asked {
		if f, ok := strings.CutPrefix(k, "data."); ok && !contains(wanted, f) {
			wanted = append(wanted, f)
		}
	}
	fields := wanted
	if data { // and what says who may read the points of a group
		fields = append(slices.Clone(wanted), "initiator")
		for _, k := range l.s.caseWords(ctx).given {
			fields = append(fields, k, k+"By")
		}
	}
	var err error
	if l.cases, err = l.s.casesOf(ctx, ws, fields); err != nil {
		return err
	}
	l.vars, l.stage, l.types = map[string]map[string]any{}, map[string]string{}, map[string]string{}
	ctx, g := withGlance(ctx)
	g.cases = l.cases
	for id := range l.cases {
		g.page = append(g.page, id)
	}
	see := l.s.Viewer(l.by)
	for id, c := range l.cases {
		vars := map[string]any{}
		for _, k := range wanted {
			if x := see.Field(ctx, c, k); x != nil {
				vars[k] = x
			}
		}
		l.vars[id] = vars
		if v, err := l.s.versionOf(ctx, c.VersionID); err == nil {
			if st := theStage(v, c.Stage); st != nil {
				l.stage[id] = st.Name
			}
		}
		if _, ok := l.types[c.ProcessKey]; !ok {
			l.types[c.ProcessKey] = c.ProcessKey
			if p, err := l.s.S.GetProcess(ctx, c.ProcessKey); err == nil && p.Name != "" {
				l.types[c.ProcessKey] = p.Name
			}
		}
	}
	return nil
}

func (l *workLook) value(w *store.Work, k string) any {
	c := l.cases[w.CaseID]
	switch k {
	case "urgency":
		return float64(w.Urgency)
	case "caseNumber":
		return w.CaseNumber
	case "caseTitle":
		return w.CaseTitle
	case "step":
		return w.Name
	case "caseType":
		if c != nil {
			return l.types[c.ProcessKey]
		}
	case "stage":
		if c != nil {
			return c.Stage
		}
	case "role":
		return firstNonEmpty(w.Queue, w.Role)
	case "assignee":
		return firstNonEmpty(l.who[w.Assignee], w.Assignee)
	case "received":
		return w.CreatedAt
	case "due":
		if w.DueAt != nil {
			return *w.DueAt
		}
	case "status":
		return string(w.Status)
	case "sla":
		switch {
		case w.DueAt != nil && w.DueAt.Before(l.now):
			return "overdue"
		case w.GoalAt != nil && w.GoalAt.Before(l.now):
			return "atrisk"
		}
		return "ontime"
	}
	if f, ok := strings.CutPrefix(k, "data."); ok {
		return l.vars[w.CaseID][f]
	}
	return nil
}

// group is what belongs together under one heading: what the heading shows, or
// who and which it names when two can be called the same.
func (l *workLook) group(w *store.Work, k string) string {
	switch k {
	case "stage":
		if n := l.stage[w.CaseID]; n != "" {
			return n
		}
	case "caseType":
		if c := l.cases[w.CaseID]; c != nil {
			return c.ProcessKey
		}
	case "assignee":
		return w.Assignee
	case "role":
		if w.Queue != "" {
			return "queue " + w.Queue
		}
	}
	return ruleText(l.value(w, k))
}

// names are what the list shows for a stage or a role: a rule may say them too.
func (l *workLook) names(w *store.Work, k string) []string {
	switch k {
	case "stage":
		if n := l.stage[w.CaseID]; n != "" {
			return []string{n}
		}
	case "role":
		if t, ok := l.roles[w.Role]; ok {
			return []string{t.Th, t.En}
		}
	}
	return nil
}

func (l *workLook) fits(w *store.Work) bool {
	for _, f := range l.ask.Filters {
		if f.Field == "" {
			continue
		}
		is, names := ruleText(l.value(w, f.Field)), l.names(w, f.Field)
		like := func(x string) bool { return strings.Contains(strings.ToLower(x), strings.ToLower(f.Value)) }
		ok := false
		switch f.Op {
		case "empty":
			ok = is == ""
		case "filled":
			ok = is != ""
		case "contains":
			ok = like(is) || slices.ContainsFunc(names, like)
		case "gt", "lt":
			n, known := beside(is, f.Value)
			ok = known && (f.Op == "gt" && n > 0 || f.Op == "lt" && n < 0)
		case "ne":
			ok = is != f.Value && !slices.Contains(names, f.Value)
		default:
			ok = is == f.Value || slices.Contains(names, f.Value)
		}
		if !ok {
			return false
		}
	}
	return true
}

func (l *workLook) says(w *store.Work, q string) bool {
	if q == "" {
		return true
	}
	for _, x := range []string{w.CaseNumber, w.CaseTitle, w.Name} {
		if strings.Contains(strings.ToLower(x), q) {
			return true
		}
	}
	return slices.ContainsFunc(l.ask.Fields, func(f string) bool {
		return strings.Contains(strings.ToLower(ruleText(l.vars[w.CaseID][f])), q)
	})
}

// beside compares a value with that of a rule: numbers as numbers, days as days.
func beside(is, want string) (n int, known bool) {
	a, e1 := strconv.ParseFloat(is, 64)
	b, e2 := strconv.ParseFloat(want, 64)
	if e1 == nil && e2 == nil {
		return cmp.Compare(a, b), true
	}
	if _, err := time.Parse(time.DateOnly, want); err == nil && len(is) >= 10 {
		if _, err := time.Parse(time.DateOnly, is[:10]); err == nil {
			return cmp.Compare(is[:10], want), true
		}
	}
	return 0, false
}

// ruleText is a value as it is compared with the words of a rule.
func ruleText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case time.Time:
		return x.In(time.Local).Format(time.RFC3339)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		parts := make([]string, len(x))
		for i, y := range x {
			parts[i] = ruleText(y)
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(v)
}

// compareWork orders two values; what is empty stands last either way.
func compareWork(a, b any, desc bool) int {
	x, y := ruleText(a), ruleText(b)
	switch {
	case x == "" && y == "":
		return 0
	case x == "":
		return 1
	case y == "":
		return -1
	}
	n := 0
	f, ok1 := a.(float64)
	g, ok2 := b.(float64)
	t, ok3 := a.(time.Time)
	u, ok4 := b.(time.Time)
	switch {
	case ok1 && ok2:
		n = cmp.Compare(f, g)
	case ok3 && ok4:
		n = t.Compare(u)
	default:
		n = cmp.Compare(thaiKey(x), thaiKey(y))
	}
	if desc {
		return -n
	}
	return n
}
