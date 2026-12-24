package app

// Saved lists of cases: whose they are, where they may be opened, and the
// blocks of pages that show them. Lists of an app are part of its content and
// go through its releases; the others are saved views like those of the work list.

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

var (
	ruleOps    = []string{"", "eq", "ne", "in", "contains", "gt", "gte", "lt", "lte", "empty", "filled"}
	listScopes = []string{"", "all", "mine", "org", "held"}
	listTones  = []string{"", "red", "amber", "blue", "green"}
)

// checkList refuses a list that nobody could show.
func checkList(v *store.WorkView) error {
	name := firstNonEmpty(v.Name, "the list")
	known := func(k string) bool {
		return k == "processKey" || listColumns[k].Label != "" || strings.HasPrefix(k, "data.") && dataField(k) != ""
	}
	if len(v.Columns) == 0 || len(v.Columns) > 40 {
		return invalid("%s: choose 1 to 40 columns", name)
	}
	fields, rules, err := checkLook(v, name)
	if err != nil {
		return err
	}
	for _, c := range v.Columns {
		if c.Key == "" {
			return invalid("%s: choose 1 to 40 columns", name)
		}
		fields = append(fields, c.Key)
	}
	fields = append(fields, v.Totals...)
	rules = append(rules, v.Filters...)
	for _, h := range v.Highlight {
		if !contains(listTones, h.Color) || h.Color == "" {
			return invalid("%s: choose a colour", name)
		}
		rules = append(rules, h.When...)
		if h.Column != "" {
			fields = append(fields, h.Column)
		}
	}
	for k, of := range v.Bars {
		if fields = append(fields, k); of != "" && of != "100" {
			fields = append(fields, of)
		}
	}
	for _, r := range rules {
		if !contains(ruleOps, r.Op) {
			return invalid("%s: unknown condition %q", name, r.Op)
		}
		fields = append(fields, r.Field)
	}
	for _, k := range append(fields, v.GroupBy, v.SortBy) {
		if k == summaryKey && !hasGroups(v.Summary) {
			return invalid("%s: the summary has no groups to show as the state", name)
		}
		if k != "" && k != "-" && !known(k) {
			return invalid("%s: there is no field %q", name, k)
		}
	}
	if !contains(listScopes, v.Scope) {
		return invalid("%s: unknown choice of cases %q", name, v.Scope)
	}
	if v.Answered != "" && v.Answered != "me" {
		return invalid("%s: unknown choice of cases %q", name, v.Answered)
	}
	v.Size = min(max(v.Size, 0), maxListPage)
	return nil
}

// cleanLists checks the lists and the period of an app.
func cleanLists(c *store.AppContent) error {
	if p := c.Period; p != nil {
		if p.By != "fiscalYear" && p.By != "calendarYear" {
			return invalid("an app works by budget year or by calendar year")
		}
		p.Ahead = min(max(p.Ahead, -1), 1)
	}
	if len(c.Lists) > 50 {
		return invalid("an app has at most 50 lists")
	}
	seen := map[string]bool{}
	for i := range c.Lists {
		v := &c.Lists[i]
		if v.Name = strings.TrimSpace(v.Name); v.Name == "" {
			return invalid("a list needs a name")
		}
		if v.ID == "" || seen[v.ID] {
			v.ID = id.New()
		}
		seen[v.ID] = true
		// it belongs to the app now, not to who made it
		v.Kind, v.App, v.Owner, v.Shared, v.UpdatedAt = KindCases, "", "", false, time.Time{}
		if err := checkList(v); err != nil {
			return err
		}
	}
	for _, v := range c.Lists {
		if v.Summary != nil && v.Summary.Of != "" && !seen[v.Summary.Of] {
			return invalid("%s: the summary counts a list that is not there", v.Name)
		}
	}
	return nil
}

func listOf(c *store.AppContent, ref string) *store.WorkView {
	for i := range c.Lists {
		if c.Lists[i].ID == ref {
			return &c.Lists[i]
		}
	}
	return nil
}

// listID is what addresses call a list of an app. The list stands in releases
// by its name and has no row, so the id is made of the app and that name.
func listID(a *store.App, ref string) string {
	if id.Valid(ref) {
		return ref
	}
	return id.Of("caselist", firstNonEmpty(a.ID, a.Key), ref)
}

// sharedList is a list everybody (or some roles) may use, nil when it is not there.
func (s *Service) sharedList(ctx context.Context, ref string) *store.WorkView {
	vs, _ := s.S.ListViews(ctx)
	for _, v := range vs {
		if v.ID == ref && v.Kind == KindCases && v.Shared {
			return v
		}
	}
	return nil
}

// listRefs are the lists a page shows, counts or leads to.
func listRefs(layout map[string]any) []string {
	var out []string
	blocks(layout, func(b map[string]any) {
		refs := []any{nil, nil}
		if b["widget"] == "list" {
			refs = []any{b["ref"], b["all"]}
		} else if b["widget"] == "tile" && b["source"] == "list" {
			refs[0] = b["ref"]
		}
		for _, x := range refs {
			if ref, _ := x.(string); ref != "" && !contains(out, ref) {
				out = append(out, ref)
			}
		}
	})
	return out
}

// mayShare: supervisors, and for lists of cases also whoever builds the app.
func (s *Service) mayShare(ctx context.Context, by Actor, v *store.WorkView) bool {
	if by.Has(RoleSupervisor) {
		return true
	}
	la := s.appContent(ctx)
	return v.Kind == KindCases && la != nil && v.App == la.app.Key && s.mayDesign(by, la.app)
}

// listFree refuses to take away a list that a page shows.
func (s *Service) listFree(ctx context.Context, v *store.WorkView) error {
	if v.Kind != KindCases || !v.Shared {
		return nil
	}
	scs, err := s.S.ListScreens(ctx)
	if err != nil {
		return err
	}
	for _, sc := range scs {
		if contains(listRefs(sc.Layout), v.ID) {
			return conflict("the page %q shows this list: take it off the page first", sc.Name)
		}
	}
	return nil
}

// checkListBlocks refuses a page that shows a list that is not there. Lists of
// an app may stand on any page: whether the app has them is checked with the app.
func (s *Service) checkListBlocks(ctx context.Context, sc *store.Screen) error {
	refs := listRefs(sc.Layout)
	if len(refs) == 0 {
		return nil
	}
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		if s.sharedList(ctx, ref) == nil && !slices.ContainsFunc(as, func(a *store.App) bool { return listOf(&a.Draft, ref) != nil }) {
			return invalid("a list of this page is not there any more: choose another")
		}
	}
	return nil
}

// SavedList is a list a person may open from the case list.
type SavedList struct {
	store.WorkView
	From    string `json:"from"` // app | shared | own
	MayEdit bool   `json:"mayEdit,omitempty"`
}

type SavedLists struct {
	Lists    []SavedList `json:"lists"`
	Default  string      `json:"default,omitempty"` // opens first for one of the person's roles
	MayShare bool        `json:"mayShare,omitempty"`
}

// hasOne reports whether a person has one of the roles, of the organisation
// or of the app they are in. No roles = everybody.
func (s *Service) hasOne(ctx context.Context, by Actor, la *liveApp, roles []string) bool {
	return len(roles) == 0 || anyRole(by, roles) || la != nil && intersects(roles, s.rolesHere(ctx, by, la, nil))
}

// CaseLists are the lists of the app, those shared and the person's own.
func (s *Service) CaseLists(ctx context.Context, by Actor) (*SavedLists, error) {
	la := s.appContent(ctx)
	out := &SavedLists{Lists: []SavedList{}, MayShare: s.mayShare(ctx, by, &store.WorkView{Kind: KindCases, App: engine.AppOf(ctx)})}
	if la != nil {
		all := superuser(by) || by.duty(la.app, "owner")
		for _, v := range la.content.Lists {
			if all || s.hasOne(ctx, by, la, v.Roles) {
				v.UID = listID(la.app, v.ID)
				out.Lists = append(out.Lists, SavedList{WorkView: v, From: "app"})
			}
		}
	}
	vs, err := s.S.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	own := []SavedList{}
	for _, v := range vs {
		if v.Kind != KindCases || v.App != engine.AppOf(ctx) {
			continue
		}
		if v.Shared && (v.Owner == by.ID || s.hasOne(ctx, by, la, v.Roles)) {
			out.Lists = append(out.Lists, SavedList{WorkView: *v, From: "shared", MayEdit: v.Owner == by.ID || s.mayShare(ctx, by, v)})
		} else if v.Owner == by.ID {
			own = append(own, SavedList{WorkView: *v, From: "own", MayEdit: true})
		}
	}
	out.Lists = append(out.Lists, own...)
	for _, v := range out.Lists {
		if v.Default && v.From != "own" && len(v.Roles) > 0 && s.hasOne(ctx, by, la, v.Roles) {
			out.Default = v.ID
			break
		}
	}
	for _, v := range out.Lists { // else the one for everybody, or one's own
		if v.Default && out.Default == "" && (v.From == "own" || len(v.Roles) == 0) {
			out.Default = v.ID
		}
	}
	return out, nil
}

// CaseView is one saved list, by its name or by its id. Whoever may not open it
// by a role may do so when their menu, or a page they see, shows it.
func (s *Service) CaseView(ctx context.Context, by Actor, ref string) (*store.WorkView, error) {
	la := s.appContent(ctx)
	if la != nil {
		if id.Valid(ref) && listOf(la.content, ref) == nil {
			if i := slices.IndexFunc(la.content.Lists, func(v store.WorkView) bool { return listID(la.app, v.ID) == ref }); i >= 0 {
				ref = la.content.Lists[i].ID
			}
		}
		v := listOf(la.content, ref)
		for i := range la.content.Views {
			if v == nil && la.content.Views[i].ID == ref {
				v = &la.content.Views[i]
			}
		}
		if v != nil {
			if superuser(by) || by.duty(la.app, "owner") || s.hasOne(ctx, by, la, v.Roles) {
				return v, nil
			}
			ok, err := s.leadsTo(ctx, by, la, ref)
			if err == nil && !ok {
				err = ErrForbidden
			}
			return v, err
		}
	}
	vs, err := s.S.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if v.ID != ref && (v.UID != ref || ref == "") || v.Kind != KindCases {
			continue
		}
		if v.Owner == by.ID || v.Shared && (superuser(by) || s.hasOne(ctx, by, la, v.Roles)) {
			return v, nil
		}
		return nil, ErrForbidden
	}
	if by.Has(RoleDesigner) && la == nil { // the page builder shows the list of an app
		as, err := s.S.ListApps(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			if v := listOf(&a.Draft, ref); v != nil {
				x := *v
				x.App = a.Key
				return &x, nil
			}
		}
	}
	return nil, store.ErrNotFound
}

// leadsTo reports whether a menu entry or a page the person sees shows a list.
func (s *Service) leadsTo(ctx context.Context, by Actor, la *liveApp, ref string) (bool, error) {
	v, err := s.App(ctx, by, nil)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(v.Menu, func(m store.AppMenu) bool { return m.Kind == "list" && m.Ref == ref || m.Count == ref }) {
		return true, nil
	}
	var scs []*store.Screen
	if v.Preview {
		if scs, err = s.appScreens(ctx, la.content); err != nil {
			return false, err
		}
	}
	for i := range la.content.Screens {
		scs = append(scs, &la.content.Screens[i])
	}
	for _, sc := range scs {
		if contains(listRefs(s.pageFor(ctx, by, la, sc).Layout), ref) && !s.pageHidden(ctx, by, la, sc.Key) {
			return true, nil
		}
	}
	return false, nil
}

// ListFields are the case types, stages and fields a list can use: inside an
// app those of the app.
func (s *Service) ListFields(ctx context.Context, by Actor) ([]DashSubject, error) {
	subs, err := s.caseSubjects(ctx, by)
	if la := s.appContent(ctx); la != nil {
		subs = slices.DeleteFunc(subs, func(d DashSubject) bool {
			return !slices.ContainsFunc(la.content.Parts, func(p store.AppPart) bool { return p.Process == d.Key })
		})
	}
	return subs, err
}

// ---- blocks of a page

// blockTones are the colours of a tile or a notice.
var blockTones = append(slices.Clone(listTones), "teal")

// blockLooks are the other ways to draw a block; sections have looks of their
// own, which only the page knows.
var blockLooks = map[string][]string{"tile": {"", "figure"}, "steps": {"", "plain"}, "dashboard": {"", "lines"}, "list": {"", "plain"}, "banner": {"", "slim", "call"}, "fields": {"", "lines", "blocks"}, "similar": {"", "table"},
	"greeting": {"", "plain"}}

// checkBlock refuses what the settings of one block cannot be.
func checkBlock(w string, b map[string]any) error {
	if of, ok := blockLooks[w]; ok && b["look"] != nil {
		if l, isText := b["look"].(string); !isText || !contains(of, l) {
			return invalid("a block %q cannot look like %q", w, fmt.Sprint(b["look"]))
		}
	}
	for _, k := range []string{"round", "panel", "all"} { // a case type, a panel, the list a block leads to
		if _, ok := b[k].(string); b[k] != nil && !ok {
			return invalid("%q of a block is not a name", k)
		}
	}
	if err := checkCaseBlock(w, b); err != nil {
		return err
	}
	if !isWords(b["empty"]) {
		return invalid("the words of an empty list are not text")
	}
	if b["also"] == nil {
		return nil
	}
	also, ok := b["also"].(map[string]any)
	if !ok || w != "tile" {
		return invalid("only a tile has a second figure")
	}
	if f, isText := also["figure"].(string); also["figure"] != nil && !isText || len(f) > 200 || !isWords(also["label"]) {
		return invalid("the second figure of a tile cannot be read")
	}
	if n, isNo := number(also["decimals"]); also["decimals"] != nil && (!isNo || n != math.Trunc(n) || n < 0 || n > maxDecimals) {
		return invalid("a figure has 0 to %d decimals", maxDecimals)
	}
	return nil
}

// isWords: a text, in one language or in two, or none.
func isWords(v any) bool {
	if v == nil {
		return true
	}
	if t, ok := v.(string); ok {
		return len([]rune(t)) <= 200
	}
	m, ok := v.(map[string]any)
	for k, x := range m {
		t, isText := x.(string)
		ok = ok && (k == "th" || k == "en") && isText && len([]rune(t)) <= 200
	}
	return ok
}

// checkLayout refuses blocks nobody could show.
func checkLayout(kind string, layout map[string]any) error {
	bad := checkSections(layout)
	blocks(layout, func(b map[string]any) {
		w, _ := b["widget"].(string)
		if bad != nil {
			return
		}
		if !widgets[w] {
			bad = invalid("unknown widget %q", w)
			return
		}
		if linkedBlocks[w] {
			if kind != "portal" {
				bad = invalid("a block with records of other systems stands only on a page of an app")
				return
			}
			if bad = checkLinkedBlock(b); bad != nil {
				return
			}
		}
		links := []any{b["url"]}
		items, _ := b["items"].([]any)
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				links = append(links, m["url"])
			}
		}
		buttons, _ := b["buttons"].([]any)
		for _, it := range buttons {
			if m, ok := it.(map[string]any); ok {
				links = append(links, m["url"])
			}
		}
		for _, l := range links {
			if l, _ := l.(string); !safeLink(l) {
				bad = invalid("the address %q must start with https:// or /", l)
			}
		}
		if t, _ := b["tone"].(string); !contains(blockTones, t) {
			bad = invalid("unknown colour %q", t)
		}
		if bad == nil {
			bad = checkBlock(w, b)
		}
		for _, k := range []string{"from", "until", "due"} {
			if d, _ := b[k].(string); d != "" && (!isDay(d) || len(d) != 10) {
				bad = invalid("%q is not a day", d)
			}
		}
		if from, until := text(b["from"]), text(b["until"]); from != "" && until != "" && until < from {
			bad = invalid("a block ends before it starts")
		}
		if w == "form" && (len(strs(b["roles"])) > 0 || text(b["from"])+text(b["until"]) != "") {
			bad = invalid("the form of a step is always shown")
		}
	})
	return bad
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// eachPicture calls do for the pictures and files of a page, with the place
// each one stands at: of its sections, of blocks and of their cards.
func eachPicture(layout map[string]any, do func(owner, picture map[string]any, at string) error) error {
	var bad error
	one := func(b map[string]any) {
		for _, at := range []string{"image", "file"} {
			if m, ok := b[at].(map[string]any); ok && bad == nil {
				bad = do(b, m, at)
			}
		}
	}
	rows, _ := layout["rows"].([]any)
	for _, r := range rows {
		if m, ok := r.(map[string]any); ok {
			one(m)
		}
	}
	blocks(layout, func(b map[string]any) {
		one(b)
		items, _ := b["items"].([]any)
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				one(m)
			}
		}
	})
	return bad
}

// What the sections of a page may say; the page draws them (blocks.css).
var sectionWords = map[string][]string{
	"ground": {"", "plain", "tint", "deep", "picture"}, "width": {"", "text", "page", "full"}, "space": {"", "small", "normal", "large"},
}

func checkSections(layout map[string]any) error {
	rows, _ := layout["rows"].([]any)
	for _, r := range rows {
		m, _ := r.(map[string]any)
		for k, of := range sectionWords {
			if w, _ := m[k].(string); !contains(of, w) {
				return invalid("a section cannot have the %s %q", k, w)
			}
		}
	}
	return nil
}

// pageFor is a page with the blocks the person may see today.
func (s *Service) pageFor(ctx context.Context, by Actor, la *liveApp, sc *store.Screen) *store.Screen {
	limited := false
	blocks(sc.Layout, func(b map[string]any) {
		limited = limited || len(strs(b["roles"])) > 0 || text(b["from"])+text(b["until"]) != ""
	})
	if !limited {
		return sc
	}
	today := s.Now().In(time.Local).Format(time.DateOnly)
	every := superuser(by) || la != nil && by.duty(la.app, "owner")
	rows, _ := sc.Layout["rows"].([]any)
	kept := []any{}
	for _, r := range rows {
		rm, _ := r.(map[string]any)
		cols, _ := rm["cols"].([]any)
		left := []any{}
		for _, c := range cols {
			b, _ := c.(map[string]any)
			from, until := text(b["from"]), text(b["until"])
			if (from == "" || from <= today) && (until == "" || today <= until) && (every || s.hasOne(ctx, by, la, strs(b["roles"]))) {
				left = append(left, c)
			}
		}
		if len(left) > 0 || len(cols) == 0 {
			x := map[string]any{}
			for k, v := range rm {
				x[k] = v
			}
			x["cols"] = left
			kept = append(kept, x)
		}
	}
	out := *sc
	out.Layout = map[string]any{}
	for k, v := range sc.Layout {
		out.Layout[k] = v
	}
	out.Layout["rows"] = kept
	return &out
}

// ListChoice is a list the page builder can put on a page.
type ListChoice struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	App   store.Text `json:"app"`             // the app it belongs to; empty = everybody's
	Sums  []string   `json:"sums,omitempty"`  // columns that can be added up
	Words []string   `json:"words,omitempty"` // and what they are called
}

// ListChoices are the shared lists and those of the apps, for the page builder.
func (s *Service) ListChoices(ctx context.Context, by Actor) ([]ListChoice, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	words := s.caseWords(ctx)
	out := []ListChoice{}
	add := func(v store.WorkView, app store.Text) {
		x := ListChoice{ID: v.ID, Name: v.Name, App: app}
		for _, k := range v.Keys() {
			if words == nil {
				break
			}
			if c := words.column(k); (c.Type == "money" || c.Type == "number") && strings.HasPrefix(k, "data.") {
				x.Sums, x.Words = append(x.Sums, k), append(x.Words, c.Label)
			}
		}
		out = append(out, x)
	}
	vs, err := s.S.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if v.Kind == KindCases && v.Shared {
			add(*v, store.Text{})
		}
	}
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range as {
		for _, v := range a.Draft.Lists {
			add(v, a.Draft.Name)
		}
	}
	return out, nil
}
