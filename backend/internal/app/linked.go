package app

// Tables of systems outside as an app sees them: what may stand in the content
// of an app, who shaped it, and what has to be put right before it is used.
// Whether something may be done is worked out in datarun.go at each call.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// linkedBlocks are the blocks that show or change records of other systems.
var linkedBlocks = map[string]bool{"records": true, "record": true, "action": true}

var (
	linkedKey   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	linkedOpKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}\.[a-z][a-z0-9_]{0,39}$`)
	pathKey     = regexp.MustCompile(`\{([a-z][a-z0-9_]{0,39})\}`)
	linkedTypes = []string{"text", "number", "money", "date", "time", "yesno", "choice"}
	linkedTests = []string{"eq", "ne", "in", "gt", "gte", "lt", "lte", "contains", "empty", "filled"}
	linkedDoes  = []string{"list", "open", "add", "change", "remove"}
)

// callMethods are the methods an operation of an API may use.
var callMethods = map[string][]string{"list": {"GET"}, "open": {"GET"}, "add": {"POST", "PUT"}, "change": {"PATCH", "PUT", "POST"}, "remove": {"DELETE", "POST"}}

func needOf(c *store.AppContent, key string) *store.Need {
	if i := slices.IndexFunc(c.Needs, func(n store.Need) bool { return n.Key == key }); i >= 0 {
		return &c.Needs[i]
	}
	return nil
}

func linkedTable(c *store.AppContent, key string) *store.Linked {
	if c == nil {
		return nil
	}
	if i := slices.IndexFunc(c.Linked, func(t store.Linked) bool { return t.Key == key }); i >= 0 {
		return &c.Linked[i]
	}
	return nil
}

func linkedColumn(t *store.Linked, key string) *store.LinkedColumn {
	if i := slices.IndexFunc(t.Columns, func(c store.LinkedColumn) bool { return c.Key == key }); i >= 0 {
		return &t.Columns[i]
	}
	return nil
}

// opOf finds an operation by its whole name, "loans.change".
func opOf(c *store.AppContent, name string) (*store.Linked, *store.LinkedOp) {
	table, key, _ := strings.Cut(name, ".")
	if t := linkedTable(c, table); t != nil {
		if i := slices.IndexFunc(t.Ops, func(o store.LinkedOp) bool { return o.Key == key }); i >= 0 {
			return t, &t.Ops[i]
		}
	}
	return nil, nil
}

// openOf is the operation that opens one row of a table.
func openOf(t *store.Linked) *store.LinkedOp {
	if i := slices.IndexFunc(t.Ops, func(o store.LinkedOp) bool { return o.Does == "open" }); i >= 0 {
		return &t.Ops[i]
	}
	return nil
}

func writes(o *store.LinkedOp) bool {
	return o.Does == "add" || o.Does == "change" || o.Does == "remove"
}

func valueless(op string) bool { return op == "empty" || op == "filled" }

// ---- what may stand there

// cleanLinked refuses linked tables that could not work at all; what is merely
// unfinished is told by checkLinked.
func cleanLinked(c *store.AppContent) error {
	if len(c.Needs) > 40 {
		return invalid("linked table %s: too many %s", "-", "needs")
	}
	if len(c.Linked) > 40 {
		return invalid("linked table %s: too many %s", "-", "tables")
	}
	needs, tables, roles := map[string]string{}, map[string]bool{}, map[string]bool{"*": true}
	for i := range c.Needs {
		n := &c.Needs[i]
		if !linkedKey.MatchString(n.Key) {
			return invalid("linked table %s: %s cannot be a short name", "-", n.Key)
		}
		if needs[n.Key] != "" {
			return invalid("linked table %s: %s is there twice", "-", n.Key)
		}
		if n.Kind != "postgres" && n.Kind != "rest" {
			return invalid("unknown kind of system %q", n.Kind)
		}
		needs[n.Key] = n.Kind
	}
	for _, r := range c.Roles {
		roles[strings.TrimSpace(r.Key)] = true
	}
	for i := range c.Linked {
		t := &c.Linked[i]
		if !linkedKey.MatchString(t.Key) {
			return invalid("linked table %s: %s cannot be a short name", t.Name, t.Key)
		}
		if tables[t.Key] {
			return invalid("linked table %s: %s is there twice", t.Key, t.Key)
		}
		tables[t.Key] = true
		if needs[t.Need] == "" {
			return invalid("linked table %s: %s is not there", t.Key, t.Need)
		}
		if err := cleanTable(t, needs[t.Need], roles); err != nil {
			return err
		}
	}
	return nil
}

// cleaner checks one table.
type cleaner struct {
	t     *store.Linked
	kind  string
	roles map[string]bool
}

func cleanTable(t *store.Linked, kind string, roles map[string]bool) error {
	x := &cleaner{t, kind, roles}
	if t.Object = strings.TrimSpace(t.Object); t.Object != "" {
		o := t.Object
		if err := cleanPattern(kind, &o); err != nil || kind == "rest" && strings.HasSuffix(o, "*") || kind != "rest" && strings.HasSuffix(o, ".*") {
			return invalid("linked table %s: this address or header cannot be used: %s", t.Key, t.Object)
		}
	}
	for _, err := range []error{x.columns(), x.names(t.ID, false), x.rows(), x.ops()} {
		if err != nil {
			return err
		}
	}
	if t.Title == "" {
		return nil
	}
	c := linkedColumn(t, t.Title)
	if c == nil {
		return invalid("linked table %s: %s is not there", t.Key, t.Title)
	}
	if len(c.See) > 0 {
		return invalid("linked table %s: %s is hidden from some roles and cannot name a record", t.Key, t.Title)
	}
	return nil
}

func (x *cleaner) most(n, most int, what string) error {
	if n > most {
		return invalid("linked table %s: too many %s", x.t.Key, what)
	}
	return nil
}

func (x *cleaner) known(roles []string) error {
	for _, r := range roles {
		if !x.roles[r] {
			return invalid("linked table %s: %s is not there", x.t.Key, r)
		}
	}
	return nil
}

// names checks a list of columns; open = everybody has to see them.
func (x *cleaner) names(keys []string, open bool) error {
	seen := map[string]bool{}
	for _, k := range keys {
		c := linkedColumn(x.t, k)
		if c == nil {
			return invalid("linked table %s: %s is not there", x.t.Key, k)
		}
		if seen[k] {
			return invalid("linked table %s: %s is there twice", x.t.Key, k)
		}
		if open && len(c.See) > 0 {
			return invalid("linked table %s: %s is hidden from some roles and cannot be searched or sorted", x.t.Key, k)
		}
		seen[k] = true
	}
	return nil
}

func (x *cleaner) columns() error {
	if err := x.most(len(x.t.Columns), 100, "columns"); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := range x.t.Columns {
		c := &x.t.Columns[i]
		if !linkedKey.MatchString(c.Key) {
			return invalid("linked table %s: %s cannot be a short name", x.t.Key, c.Key)
		}
		if seen[c.Key] {
			return invalid("linked table %s: %s is there twice", x.t.Key, c.Key)
		}
		seen[c.Key] = true
		if len(c.At) == 0 || contains(c.At, "") || x.kind != "rest" && len(c.At) != 1 {
			return invalid("linked table %s: %s is not there", x.t.Key, c.Key+".at")
		}
		if !contains(linkedTypes, c.Type) {
			return invalid("unknown type of column %q", c.Type)
		}
		if c.Decimals != nil && (*c.Decimals < 0 || *c.Decimals > 100) {
			return invalid("linked table %s: too many %s", x.t.Key, "decimals")
		}
		if err := x.most(len(c.Options), 500, "options"); err != nil {
			return err
		}
		if err := x.known(c.See); err != nil {
			return err
		}
	}
	return nil
}

// value puts a fixed value into the one form its column has.
func (x *cleaner) value(c *store.LinkedColumn, v *string) error {
	if *v == "" {
		return nil // nothing chosen yet
	}
	text, ok := connect.Canon(c.Type, c.Found.Zone, strings.TrimSpace(*v))
	if c.Type == "text" || c.Type == "choice" {
		text, ok = *v, !strings.Contains(*v, "\x00")
	}
	if !ok {
		return invalid("linked table %s: %q does not fit %s", x.t.Key, *v, c.Key)
	}
	*v = text
	return nil
}

func ordered(c *store.LinkedColumn) bool {
	return contains([]string{"number", "money", "date", "time"}, c.Type)
}

func (x *cleaner) tests(l []store.RowTest, from bool) error {
	if err := x.most(len(l), 10, "conditions"); err != nil {
		return err
	}
	for i := range l {
		r := &l[i]
		c := linkedColumn(x.t, r.Column)
		if c == nil {
			return invalid("linked table %s: %s is not there", x.t.Key, r.Column)
		}
		if !contains(linkedTests, r.Op) {
			return invalid("unknown comparison %q", r.Op)
		}
		if valueless(r.Op) {
			r.Values, r.From = nil, ""
		}
		if r.From != "" {
			if !from || !fromFits(r.From, r.Op, c) {
				return invalid("linked table %s: %q does not fit %s", x.t.Key, r.From, r.Column)
			}
			r.Values = nil
		}
		if contains([]string{"gt", "gte", "lt", "lte"}, r.Op) && !ordered(c) || r.Op == "contains" && c.Type != "text" && c.Type != "choice" {
			return invalid("linked table %s: %q does not fit %s", x.t.Key, r.Op, r.Column)
		}
		if n := len(r.Values); n > 200 || n > 1 && r.Op != "in" {
			return invalid("linked table %s: too many %s", x.t.Key, "values")
		}
		for j := range r.Values {
			if err := x.value(c, &r.Values[j]); err != nil {
				return err
			}
		}
	}
	return nil
}

// fromFits: what a rule for rows may take from the person who asks. Their name
// is not among it, because supervisors may change names.
func fromFits(from, op string, c *store.LinkedColumn) bool {
	switch from {
	case "person.id", "org.code":
		return true
	case "org.below":
		return op == "in"
	case "today":
		return c.Type == "date" || c.Type == "time"
	}
	return isAttr(from)
}

func isAttr(from string) bool {
	for _, p := range []string{"person.attr:", "org.attr:"} {
		if a, ok := strings.CutPrefix(from, p); ok && a != "" {
			return true
		}
	}
	return false
}

// setFits: what an action may write by itself.
func setFits(from string, c *store.LinkedColumn) bool {
	switch from {
	case "", "person.id", "person.name", "org.code", "empty":
		return true
	case "today", "now":
		return c.Type == "time" || from == "today" && c.Type == "date"
	}
	return false
}

func (x *cleaner) rows() error {
	if err := x.most(len(x.t.Rows), 10, "rules"); err != nil {
		return err
	}
	for _, r := range x.t.Rows {
		if !r.All && len(r.Where) == 0 {
			return invalid("linked table %s: a rule for rows needs a condition, or say that it gives every row", x.t.Key)
		}
		if err := x.known(r.Roles); err != nil {
			return err
		}
		if err := x.tests(r.Where, true); err != nil {
			return err
		}
	}
	return nil
}

func (x *cleaner) ops() error {
	if err := x.most(len(x.t.Ops), 20, "actions"); err != nil {
		return err
	}
	seen, opens := map[string]bool{}, 0
	for i := range x.t.Ops {
		o := &x.t.Ops[i]
		if !linkedKey.MatchString(o.Key) {
			return invalid("linked table %s: %s cannot be a short name", x.t.Key, o.Key)
		}
		if seen[o.Key] {
			return invalid("linked table %s: %s is there twice", x.t.Key, o.Key)
		}
		seen[o.Key] = true
		if !contains(linkedDoes, o.Does) {
			return invalid("unknown action %q", o.Does)
		}
		if o.Does == "open" {
			if opens++; opens > 1 {
				return invalid("linked table %s: %s is there twice", x.t.Key, "open")
			}
		}
		if err := x.op(o); err != nil {
			return err
		}
	}
	return nil
}

func (x *cleaner) op(o *store.LinkedOp) error {
	var first []string
	if o.First != nil && o.First.Column == "" {
		o.First = nil
	}
	if o.First != nil {
		first = []string{o.First.Column}
	}
	for _, err := range []error{x.known(o.Roles), x.names(o.Columns, false), x.names(o.Find, true), x.names(o.Filter, true), x.names(o.Sort, true),
		x.names(first, true), x.tests(o.Where, false), x.most(len(o.Inputs), 60, "fields"), x.most(len(o.Set), 60, "values")} {
		if err != nil {
			return err
		}
	}
	taken := map[string]bool{}
	given := func(key string) (*store.LinkedColumn, error) {
		c := linkedColumn(x.t, key)
		if c == nil {
			return nil, invalid("linked table %s: %s is not there", x.t.Key, key)
		}
		if taken[key] {
			return nil, invalid("linked table %s: %s is there twice", x.t.Key, key)
		}
		taken[key] = true
		if c.Found.Filled || o.Does == "change" && contains(x.t.ID, key) {
			return nil, invalid("linked table %s: %s is filled in by the other system", x.t.Key, key)
		}
		return c, nil
	}
	for i := range o.Inputs {
		in := &o.Inputs[i]
		c, err := given(in.Column)
		if err != nil {
			return err
		}
		for _, v := range []*string{&in.Min, &in.Max} {
			if *v != "" && !ordered(c) {
				return invalid("linked table %s: %q does not fit %s", x.t.Key, *v, c.Key)
			}
			if err := x.value(c, v); err != nil {
				return err
			}
		}
	}
	for i := range o.Set {
		set := &o.Set[i]
		c, err := given(set.Column)
		if err != nil {
			return err
		}
		if !setFits(set.From, c) {
			return invalid("linked table %s: %q does not fit %s", x.t.Key, set.From, c.Key)
		}
		if set.From != "" {
			set.Value = ""
		}
		if err := x.value(c, &set.Value); err != nil {
			return err
		}
	}
	if x.kind != "rest" {
		o.Rest = nil
		return nil
	}
	return x.call(o)
}

// pathFits says that a path stays below the object an app was opened to, and
// that nothing but the key of a row can stand in it.
func pathFits(object, path string, id []string) bool {
	bare := pathKey.ReplaceAllStringFunc(path, func(m string) string {
		if contains(id, m[1:len(m)-1]) {
			return "x"
		}
		return m
	})
	base := strings.TrimRight(object, "/")
	return strings.HasPrefix(path, "/") && (path == object || strings.HasPrefix(path, base+"/")) &&
		!strings.Contains(path, "..") && !strings.Contains(path, "//") && !strings.Contains(path+"/", "/./") && !hasSigns(bare, "?#%{}\\* ")
}

func (x *cleaner) call(o *store.LinkedOp) error {
	r := o.Rest
	if r == nil {
		return invalid("linked table %s: %s is not there", x.t.Key, o.Key+".rest")
	}
	id := x.t.ID
	if o.Does == "list" {
		id = nil // there is no row yet
	}
	if r.Path = strings.TrimSpace(r.Path); !pathFits(x.t.Object, r.Path, id) {
		return invalid("linked table %s: this address or header cannot be used: %s", x.t.Key, r.Path)
	}
	if !contains(callMethods[o.Does], r.Method) {
		return invalid("unknown method %q", r.Method)
	}
	if r.Once = strings.TrimSpace(r.Once); r.Once != "" && !freeHeader(r.Once) {
		return invalid("linked table %s: this address or header cannot be used: %s", x.t.Key, r.Once)
	}
	if !contains([]string{"", "page", "offset"}, r.Paging) || r.FirstPage < 0 || r.FirstPage > 1 {
		return invalid("unknown way to turn pages %q", r.Paging)
	}
	if err := x.most(len(r.Params), 40, "parameters"); err != nil {
		return err
	}
	for _, p := range r.Params {
		if p.Name == "" || hasSigns(p.Name+p.Value, "") || !contains([]string{"page", "size", "offset", "q", "sort", "direction", "is", "from", "to", "fixed"}, p.Take) {
			return invalid("unknown parameter %q", p.Name)
		}
		if contains([]string{"is", "from", "to"}, p.Take) && linkedColumn(x.t, p.Column) == nil {
			return invalid("linked table %s: %s is not there", x.t.Key, p.Column)
		}
	}
	for _, n := range r.Good {
		if n < 200 || n > 299 {
			return invalid("unknown answer %d", n)
		}
	}
	if r.Yes != nil && (len(r.Yes.At) == 0 || len(r.Yes.Is) == 0) {
		return invalid("linked table %s: %s is not there", x.t.Key, o.Key+".yes")
	}
	return nil
}

// ---- closed and personal columns

// marked is what counts for one linked table: what its builder calls personal,
// and what the administrator closed or called so.
type marked struct {
	closed, personal map[string]bool
	ops              map[string]string // operations that ask for a closed value besides their columns
	asks             map[string]bool   // operations whose fixed parameters ask for a personal one
	counting         []Mark
}

// leads: a way comes past the names of a mark. What stands below them belongs
// to it as well. An API may take a name in other letters, as large or small ones.
func leads(kind string, way, at []string) bool {
	same := func(a, b string) bool { return a == b || kind == "rest" && strings.EqualFold(a, b) }
	for i := 0; len(at) > 0 && i+len(at) <= len(way); i++ {
		if slices.EqualFunc(way[i:i+len(at)], at, same) {
			return true
		}
	}
	return false
}

// closedWay: the administrator closed what stands there. For names that are in
// no table of an app: what cannot be linked, and what is not linked yet.
func closedWay(src *Source, object string, way ...string) bool {
	return slices.ContainsFunc(src.Marks, func(k Mark) bool {
		return k.As == "closed" && markedObject(src.Place.Kind, k.Object, object) && leads(src.Place.Kind, way, k.At)
	})
}

// marksOf finds them. With an API the builder chooses both the path and where
// counting begins: neither may be a way around a mark. What one operation of a
// table makes closed or personal is so for the whole table.
func marksOf(src *Source, t *store.Linked) marked {
	m := marked{closed: map[string]bool{}, personal: map[string]bool{}, ops: map[string]string{}, asks: map[string]bool{}}
	for _, c := range t.Columns {
		if c.Personal {
			m.personal[c.Key] = true
		}
	}
	if src == nil {
		return m
	}
	for _, k := range src.Marks {
		as, counts := m.personal, false
		if k.As == "closed" {
			as = m.closed
		}
		cover := func(object string, fronts ...[]string) {
			if !markedObject(src.Place.Kind, k.Object, object) {
				return
			}
			counts = true
			for _, c := range t.Columns {
				for _, f := range fronts {
					if leads(src.Place.Kind, slices.Concat(f, c.At), k.At) {
						as[c.Key] = true
					}
				}
			}
		}
		cover(t.Object, nil)
		if src.Place.Kind == "rest" {
			for i := range t.Ops {
				if r := t.Ops[i].Rest; r != nil {
					cover(r.Path, r.Rows, r.One, r.Into)
					if markedObject("rest", k.Object, r.Path) && (leads("rest", r.Total, k.At) || r.Yes != nil && leads("rest", r.Yes.At, k.At)) {
						m.ops[t.Ops[i].Key] = strings.Join(k.At, ".")
					}
				}
			}
		}
		if counts {
			m.counting = append(m.counting, k)
			for i := range t.Ops {
				if r := t.Ops[i].Rest; src.Place.Kind == "rest" && r != nil && (markedObject("rest", k.Object, t.Object) || markedObject("rest", k.Object, r.Path)) {
					m.parameters(t, &t.Ops[i], k)
				}
			}
		}
	}
	return m
}

// parameters: what an API is asked for by name tells what stands in a field as
// surely as a column does, and no column need be linked for it. A closed field
// cannot be asked for. With a personal one a second person looks at a fixed
// value; anything people type has to stand for the column, which counts then.
func (m marked) parameters(t *store.Linked, o *store.LinkedOp, k Mark) {
	carries := func(key string) bool {
		c := linkedColumn(t, key)
		return c != nil && leads("rest", slices.Concat(o.Rest.Rows, c.At), k.At)
	}
	for _, p := range o.Rest.Params {
		fixed := p.Take == "fixed"
		switch {
		case !asksFor(p.Name, k) && !(fixed && asksFor(p.Value, k)):
		case k.As != "closed" && fixed:
			m.asks[o.Key] = true
		case k.As != "closed" && contains([]string{"is", "from", "to"}, p.Take) && carries(p.Column):
		case k.As != "closed" && p.Take == "q" && slices.ContainsFunc(o.Find, carries):
		default:
			m.ops[o.Key] = strings.Join(k.At, ".")
		}
	}
}

// asksFor: a parameter names the field of a mark, alone or among other words,
// as in "filter[national_id]", "national_id__like" or "national_id eq 5".
func asksFor(text string, k Mark) bool {
	names := func(x string) []string {
		return strings.FieldsFunc(strings.ReplaceAll(x, "__", " "), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) && r != '_'
		})
	}
	return leads("rest", names(text), names(strings.Join(k.At, " ")))
}

func namesOf(t *store.Linked, o *store.LinkedOp) []string {
	out := slices.Concat(o.Columns, o.Find, o.Filter, o.Sort, t.ID)
	for _, x := range o.Inputs {
		out = append(out, x.Column)
	}
	for _, x := range o.Set {
		out = append(out, x.Column)
	}
	for _, x := range o.Where {
		out = append(out, x.Column)
	}
	if o.First != nil {
		out = append(out, o.First.Column)
	}
	if t.Title != "" {
		out = append(out, t.Title)
	}
	for _, r := range t.Rows {
		for _, x := range r.Where {
			out = append(out, x.Column)
		}
	}
	return out
}

// closedIn is a column that may not be used and that an operation names; "" = none.
func closedIn(t *store.Linked, o *store.LinkedOp, m marked) string {
	for _, k := range namesOf(t, o) {
		if m.closed[k] {
			return k
		}
	}
	return m.ops[o.Key]
}

// ---- who shaped it

// peers are the roles of the app that operations, rows and columns name.
func peers(c *store.AppContent, t *store.Linked, ops ...*store.LinkedOp) []store.AppRole {
	var names []string
	for _, o := range ops {
		names = append(names, o.Roles...)
	}
	for _, r := range t.Rows {
		names = append(names, r.Roles...)
	}
	for _, x := range t.Columns {
		names = append(names, x.See...)
	}
	out := []store.AppRole{}
	for _, r := range c.Roles {
		if contains(names, "*") || contains(names, r.Key) {
			out = append(out, r)
		}
	}
	return out
}

// shaped is a linked table with whatever counts for its approval, as a text.
func shaped(c *store.AppContent, t *store.Linked) string {
	x := *t
	x.Hands = nil
	ops := make([]*store.LinkedOp, len(t.Ops))
	for i := range t.Ops {
		ops[i] = &t.Ops[i]
	}
	b, _ := json.Marshal([]any{x, peers(c, t, ops...)})
	return string(b)
}

// shapeHands says who shaped each linked table of a draft since somebody else
// last approved it, whatever the browser sent.
func (s *Service) shapeHands(ctx context.Context, by Actor, a *store.App, draft *store.AppContent) error {
	draft.Linked = withoutHands(draft.Linked)
	if len(draft.Linked) == 0 {
		return nil
	}
	var live *store.AppContent
	if a.Live > 0 {
		r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
		if err != nil && !isNotFound(err) {
			return err
		}
		if err == nil {
			live = &r.Content
		}
	}
	// before are the hands a table of the stored draft has
	before := func(t *store.Linked) ([]string, error) {
		if l := linkedTable(live, t.Key); l != nil && shaped(live, l) == shaped(&a.Draft, t) {
			return s.liveHands(ctx, a, live, l)
		}
		return t.Hands, nil
	}
	for i := range draft.Linked {
		t := &draft.Linked[i]
		now, was := shaped(draft, t), linkedTable(&a.Draft, t.Key)
		if l := linkedTable(live, t.Key); l != nil && shaped(live, l) == now {
			h, err := s.liveHands(ctx, a, live, l)
			if err != nil {
				return err
			}
			t.Hands = h
			continue
		}
		if was != nil && shaped(&a.Draft, was) == now {
			t.Hands = was.Hands
			continue
		}
		hands := []string{by.ID}
		for j := range a.Draft.Linked {
			x := &a.Draft.Linked[j]
			// another short name takes nobody's hand off it
			if x.Key == t.Key || x.Object == t.Object && linkedTable(draft, x.Key) == nil {
				h, err := before(x)
				if err != nil {
					return err
				}
				hands = append(hands, h...)
			}
		}
		slices.Sort(hands)
		t.Hands = slices.Compact(hands)
	}
	return nil
}

// liveHands are those of a table in use: nobody, once somebody else has
// approved everything of it that needs a second person.
func (s *Service) liveHands(ctx context.Context, a *store.App, live *store.AppContent, t *store.Linked) ([]string, error) {
	_, src, err := s.matched(ctx, a.Key, t.Need)
	if err != nil || src == nil {
		return t.Hands, err
	}
	m, asked := marksOf(src, t), false
	for i := range t.Ops {
		if secondFor(t, &t.Ops[i], m) == "" {
			continue
		}
		asked = true
		ok, err := s.approvedOp(ctx, a.Key, live, src, t, &t.Ops[i])
		if err != nil || ok == nil {
			return t.Hands, err
		}
	}
	if asked {
		return nil, nil
	}
	return t.Hands, nil
}

// withoutHands is a copy: the content of a release is shared by everybody.
func withoutHands(l []store.Linked) []store.Linked {
	l = slices.Clone(l)
	for i := range l {
		l[i].Hands = nil
	}
	return l
}

// matched is the system that answers a need of an app here; nil = none.
func (s *Service) matched(ctx context.Context, app, need string) (*Match, *Source, error) {
	var m Match
	if err := s.S.GetDoc(ctx, "sourceof", app+"/"+need, &m); isNotFound(err) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	src, err := s.oneSource(ctx, m.Source)
	if isNotFound(err) {
		return &m, nil, nil
	}
	return &m, src, err
}

// ---- what is missing

// complete says that a rule has something to compare with everywhere.
func complete(l []store.RowTest) bool {
	return !slices.ContainsFunc(l, func(r store.RowTest) bool {
		return !valueless(r.Op) && r.From == "" && (len(r.Values) == 0 || r.Op != "in" && r.Values[0] == "")
	})
}

func gives(r store.RowRule) bool {
	return complete(r.Where) && (r.All || len(r.Where) > 0)
}

// sameType: a column of the app still fits what stands over there.
func sameType(c *store.LinkedColumn, x *connect.ShapeColumn) bool {
	switch c.Type {
	case "number", "money":
		return x.Type == "number"
	case "text", "choice":
		return x.Type == "text" || x.Type == "choice"
	}
	return c.Type == x.Type && c.Found.Zone == x.Found.Zone
}

// thereOf is what a column of a database is called over there.
func thereOf(c *store.LinkedColumn) string {
	if c == nil || len(c.At) == 0 {
		return ""
	}
	return c.At[0]
}

func shapeColumn(sh *connect.Shape, name string) *connect.ShapeColumn {
	if i := slices.IndexFunc(sh.Columns, func(c connect.ShapeColumn) bool { return c.Name == name }); i >= 0 {
		return &sh.Columns[i]
	}
	return nil
}

func labelOf(c *store.LinkedColumn, key string) string {
	if c == nil {
		return key
	}
	return firstNonEmpty(c.Label.String(), c.Key)
}

type sayCheck func(level, code, tab string, kv ...string)

// checkLinked tells what has to be put right before linked tables can be used.
// It goes by what was read last and calls nobody.
func (s *Service) checkLinked(ctx context.Context, a *store.App, c *store.AppContent, say func(level, code, tab string, kv ...string)) error {
	told, signUp := map[string]bool{}, false
	for i := range c.Linked {
		t := &c.Linked[i]
		_, src, err := s.matched(ctx, a.Key, t.Need)
		if err != nil {
			return err
		}
		need := needOf(c, t.Need)
		if need == nil {
			need = &store.Need{Key: t.Need}
		}
		if src == nil || src.Place.Kind != need.Kind {
			if !told[t.Need] {
				say("error", "need-unmatched", "linked", "need", firstNonEmpty(need.Name.String(), need.Key))
			}
			told[t.Need], src = true, nil
		}
		x := &tableCheck{say: say, c: c, t: t, src: src, m: marksOf(src, t), rest: need.Kind == "rest", name: firstNonEmpty(t.Name.String(), t.Key)}
		if src != nil {
			x.closed(a.Key)
			if !x.rest {
				if x.shape, err = s.storedShape(ctx, src.ID, t.Object); err != nil {
					return err
				}
				x.shapes(s.localZone(ctx))
			}
		}
		x.rows()
		x.calls()
		for j := range t.Ops {
			o := &t.Ops[j]
			x.op(o)
			if src != nil && secondFor(t, o, x.m) != "" {
				ok, err := s.approvedOp(ctx, a.Key, c, src, t, o)
				if err != nil {
					return err
				}
				if ok == nil {
					say("warning", "op-waits", "linked", "op", x.opName(o))
				}
			}
		}
		for _, r := range t.Rows {
			signUp = signUp || slices.ContainsFunc(r.Where, func(w store.RowTest) bool { return strings.HasPrefix(w.From, "org.") })
		}
	}
	if up := s.signUpSettings(ctx); signUp && up.Open && up.Approval == "auto" {
		say("warning", "linked-open-signup", "linked")
	}
	return s.checkLinkedPages(ctx, c, say)
}

type tableCheck struct {
	say   sayCheck
	c     *store.AppContent
	t     *store.Linked
	src   *Source
	m     marked
	rest  bool
	name  string
	shape *sourceShape
}

func (x *tableCheck) opName(o *store.LinkedOp) string {
	return x.name + ": " + firstNonEmpty(o.Name.String(), o.Key)
}

func (x *tableCheck) table(level, code string, kv ...string) {
	x.say(level, code, "linked", append([]string{"table", x.name}, kv...)...)
}

func (x *tableCheck) closed(app string) {
	write := slices.ContainsFunc(x.t.Ops, func(o store.LinkedOp) bool { return writes(&o) })
	if x.src.Off || !x.src.grants(app, x.t.Object, write) {
		x.table("error", "need-closed")
	}
}

func (x *tableCheck) shapes(zone *time.Location) {
	if x.shape == nil {
		x.table("error", "linked-shape", "column", x.t.Object)
		return
	}
	for i := range x.t.Columns {
		c := &x.t.Columns[i]
		if h := shapeColumn(&x.shape.Shape, thereOf(c)); h == nil || !sameType(c, h) {
			x.table("error", "linked-shape", "column", labelOf(c, ""))
		}
	}
	if x.shape.Asked.After(x.shape.At) {
		x.table("warning", "linked-stale", "date", x.shape.At.In(zone).Format(time.DateOnly))
	}
}

// surelyOne says that the key of the app is one over there.
func (x *tableCheck) surelyOne() bool {
	if len(x.t.ID) == 0 {
		return false
	}
	if x.shape == nil {
		return true
	}
	var at []string
	for _, k := range x.t.ID {
		at = append(at, thereOf(linkedColumn(x.t, k)))
	}
	slices.Sort(at)
	return slices.Equal(at, slices.Sorted(slices.Values(x.shape.Key)))
}

func (x *tableCheck) rows() {
	var bare []string
	some := slices.ContainsFunc(x.t.Rows, gives)
	for _, r := range x.c.Roles {
		does := slices.ContainsFunc(x.t.Ops, func(o store.LinkedOp) bool { return contains(o.Roles, "*") || contains(o.Roles, r.Key) })
		if does && !slices.ContainsFunc(x.t.Rows, func(w store.RowRule) bool { return gives(w) && (contains(w.Roles, "*") || contains(w.Roles, r.Key)) }) {
			bare = append(bare, firstNonEmpty(r.Name.String(), r.Key))
		}
	}
	if len(bare) > 0 || !some {
		x.table("error", "linked-no-rows", "role", strings.Join(bare, ", "))
	}
	if !x.surelyOne() && slices.ContainsFunc(x.t.Ops, func(o store.LinkedOp) bool { return o.Does != "list" }) {
		x.table("error", "linked-no-key")
	}
	open := openOf(x.t)
	if open == nil && slices.ContainsFunc(x.t.Ops, func(o store.LinkedOp) bool {
		return o.Does == "change" && len(o.Inputs) > 0 || x.rest && opensFirst(&o)
	}) {
		x.table("error", "linked-no-open")
	}
	if x.rest && open != nil && slices.ContainsFunc(x.t.Ops, func(o store.LinkedOp) bool {
		return (o.Does == "change" || o.Does == "remove") && o.Rest != nil && open.Rest != nil && !(o.Rest.Etag && open.Rest.Etag)
	}) {
		x.table("warning", "linked-weak")
	}
}

// calls looks at lists an API gives page by page: it has to do there what is
// done here with a list that comes as a whole.
func (x *tableCheck) calls() {
	if !x.rest {
		return
	}
	weak, missing := false, map[string]bool{}
	need := func(column string, there bool) {
		if !there {
			missing[column] = true
		}
	}
	for i := range x.t.Ops {
		o := &x.t.Ops[i]
		if o.Does != "list" || o.Rest == nil || o.Rest.Paging == "" {
			continue
		}
		takes := func(column string, take ...string) *store.RestParam {
			for i := range o.Rest.Params {
				if p := &o.Rest.Params[i]; contains(take, p.Take) && (column == "" || p.Column == column) {
					return p
				}
			}
			return nil
		}
		weak = weak || !x.keeps(o)
		for _, k := range o.Filter {
			if c := linkedColumn(x.t, k); c != nil && ordered(c) { // people give the smallest and the largest
				need(k, takes(k, "from") != nil && takes(k, "to") != nil)
			} else {
				need(k, takes(k, "is") != nil)
			}
		}
		for _, r := range o.Where {
			p := takes(r.Column, "is")
			need(r.Column, p != nil && (r.Op == "eq" || r.Op == "in" && (p.Many || len(r.Values) < 2)))
		}
		if len(o.Find) > 0 {
			need(o.Find[0], takes("", "q") != nil)
		}
		by := o.Sort
		if o.First != nil {
			by = append(slices.Clone(by), o.First.Column)
		}
		if len(by) > 0 {
			need(by[0], takes("", "sort") != nil)
		}
	}
	if weak {
		x.table("error", "linked-rows-weak")
	}
	for _, k := range keysOf(missing) {
		x.table("error", "linked-no-param", "column", labelOf(linkedColumn(x.t, k), k))
	}
}

// keeps: the other side can be asked for the rows of every rule. Rules add up,
// and an API takes only one list of values for one column.
func (x *tableCheck) keeps(o *store.LinkedOp) bool {
	limited, columns := 0, map[string]bool{}
	for _, r := range x.t.Rows {
		if len(r.Where) == 0 {
			continue
		}
		limited++
		for _, w := range r.Where {
			columns[w.Column] = true
			i := slices.IndexFunc(o.Rest.Params, func(p store.RestParam) bool { return p.Take == "is" && p.Column == w.Column })
			if i < 0 || w.Op != "eq" && w.Op != "in" {
				return false
			}
			if several := w.From == "org.below" || len(w.Values) > 1; several && !o.Rest.Params[i].Many {
				return false
			}
		}
	}
	if limited < 2 {
		return true
	}
	if len(columns) > 1 {
		return false
	}
	return slices.ContainsFunc(o.Rest.Params, func(p store.RestParam) bool { return p.Take == "is" && columns[p.Column] && p.Many })
}

func (x *tableCheck) op(o *store.LinkedOp) {
	bad := func(code, key string) {
		x.say("error", code, "linked", "op", x.opName(o), "column", labelOf(linkedColumn(x.t, key), key))
	}
	if len(o.Roles) == 0 || len(x.c.Roles) == 0 {
		x.say("warning", "op-nobody", "linked", "op", x.opName(o))
	}
	if k := closedIn(x.t, o, x.m); k != "" {
		bad("op-closed", k)
	}
	if !complete(o.Where) && len(o.Where) > 0 {
		bad("op-column-needed", o.Where[slices.IndexFunc(o.Where, func(r store.RowTest) bool { return !complete([]store.RowTest{r}) })].Column)
	}
	given := map[string]bool{}
	for _, in := range o.Inputs {
		given[in.Column] = true
	}
	for _, set := range o.Set {
		if given[set.Column] = true; set.From == "" && set.Value == "" {
			bad("op-column-needed", set.Column)
		}
	}
	at := map[string]bool{}
	for i := range x.t.Columns {
		c := &x.t.Columns[i]
		at[thereOf(c)] = true
		if o.Does == "add" && !given[c.Key] && !c.Found.Filled && x.needs(c) {
			bad("op-column-needed", c.Key)
		}
	}
	if x.shape == nil || !writes(o) {
		return
	}
	if !contains(x.shape.May, o.Does) {
		bad("op-closed", x.t.Object)
		return
	}
	for i := range x.shape.Columns {
		h := &x.shape.Columns[i]
		if o.Does == "add" && h.Found.Needed && !at[h.Name] {
			if closedWay(x.src, x.t.Object, h.Name) { // whoever builds the app is not told its name
				bad("op-closed", x.t.Object)
			} else {
				bad("op-column-needed", h.Name)
			}
		}
		for j := range x.t.Columns {
			if c := &x.t.Columns[j]; thereOf(c) == h.Name && given[c.Key] && (o.Does == "add" && !h.Add || o.Does == "change" && !h.Change) {
				bad("op-closed", c.Key)
			}
		}
	}
}

func (x *tableCheck) needs(c *store.LinkedColumn) bool {
	if x.shape != nil {
		if h := shapeColumn(&x.shape.Shape, thereOf(c)); h != nil {
			return h.Found.Needed
		}
	}
	return c.Found.Needed
}

// ---- pages

// placed is an operation a block names, and the place it stands in.
type placed struct{ op, place string }

func placedIn(b map[string]any) []placed {
	d, _ := b["data"].(map[string]any)
	w := text(b["widget"])
	if !linkedBlocks[w] || d == nil {
		return nil
	}
	var out []placed
	add := func(v any, place string) {
		if k := text(v); k != "" {
			out = append(out, placed{k, place})
		}
	}
	add(d["op"], w)
	for _, k := range []string{"add", "save", "remove"} {
		add(d[k], k)
	}
	acts, _ := d["acts"].([]any)
	for _, x := range acts {
		if m, ok := x.(map[string]any); ok {
			add(m["op"], "action")
		}
	}
	return out
}

// standsIn: rows and buttons have no form and carry nothing that was seen, so
// an action that asks for something cannot stand there.
func standsIn(place string, o *store.LinkedOp) bool {
	switch place {
	case "records":
		return o.Does == "list"
	case "record":
		return o.Does == "open"
	case "action":
		return o.Does == "remove" || o.Does == "change" && len(o.Inputs) == 0
	case "save":
		return o.Does == "change" && len(o.Inputs) > 0
	}
	return o.Does == place // add, remove
}

func (s *Service) checkLinkedPages(ctx context.Context, c *store.AppContent, say sayCheck) error {
	scs, err := s.S.ListScreens(ctx)
	if err != nil {
		return err
	}
	mine, site := pagesOf(c, scs), siteScreens(c)
	for _, sc := range scs {
		if !mine[sc.Key] {
			continue
		}
		page, public := firstNonEmpty(sc.Name, sc.Key), false
		blocks(sc.Layout, func(b map[string]any) {
			public = public || linkedBlocks[text(b["widget"])]
			table := ""
			for _, p := range placedIn(b) {
				t, o := opOf(c, p.op)
				if o == nil {
					say("error", "page-op", "linked", "page", page, "op", p.op)
					continue
				}
				if table = firstNonEmpty(table, t.Key); table != t.Key || !standsIn(p.place, o) {
					say("error", "page-op-kind", "linked", "page", page, "op", p.op)
				}
			}
		})
		if public && contains(site, sc.Key) {
			say("error", "page-op-site", "linked", "page", page)
		}
	}
	return nil
}

var (
	blockNames = []string{"op", "columns", "size", "filters", "open", "add", "addPage", "save", "remove", "acts", "label", "ask", "after"}
	actNames   = []string{"op", "label", "tone", "ask"}
)

func unknownName(m map[string]any, names []string) error {
	for k := range m {
		if !contains(names, k) {
			return invalid("unknown setting %q", k)
		}
	}
	return nil
}

// checkLinkedBlock refuses settings of the three blocks nobody could draw.
func checkLinkedBlock(b map[string]any) error {
	if b["data"] == nil {
		return nil
	}
	d, ok := b["data"].(map[string]any)
	if !ok {
		return invalid("unknown setting %q", "data")
	}
	if err := unknownName(d, blockNames); err != nil {
		return err
	}
	ops := []any{d["op"], d["add"], d["save"], d["remove"]}
	acts, ok := d["acts"].([]any)
	if !ok && d["acts"] != nil || len(acts) > 10 {
		return invalid("unknown setting %q", "acts")
	}
	for _, x := range acts {
		m, ok := x.(map[string]any)
		if !ok {
			return invalid("unknown setting %q", "acts")
		}
		if err := unknownName(m, actNames); err != nil {
			return err
		}
		if tone, ok := m["tone"].(string); m["tone"] != nil && !ok || !contains(blockTones, tone) {
			return invalid("unknown colour %q", tone)
		}
		ops = append(ops, m["op"])
	}
	for _, v := range ops {
		if k, ok := v.(string); v != nil && !ok || k != "" && !linkedOpKey.MatchString(k) {
			return invalid("unknown action %q", k)
		}
	}
	if n, ok := number(d["size"]); d["size"] != nil && (!ok || n != 10 && n != 20 && n != 50) {
		return invalid("unknown setting %q", "size")
	}
	if after, _ := d["after"].(map[string]any); after != nil && !contains([]string{"", "stay", "back", "page"}, text(after["go"])) {
		return invalid("unknown setting %q", "after")
	}
	return nil
}

// linkedPages are the pages that blocks of a page lead to.
func linkedPages(layout map[string]any) []string {
	var out []string
	add := func(v any) {
		if k := text(v); k != "" && !contains(out, k) {
			out = append(out, k)
		}
	}
	blocks(layout, func(b map[string]any) {
		d, _ := b["data"].(map[string]any)
		if !linkedBlocks[text(b["widget"])] || d == nil {
			return
		}
		open, _ := d["open"].(map[string]any)
		after, _ := d["after"].(map[string]any)
		add(open["page"])
		add(d["addPage"])
		add(after["page"])
	})
	return out
}

// ---- the end of an app, and a new look before it is published

// forgetLinked takes away what was chosen and approved for an app, and what
// systems were opened to it: another app may have its address one day. It
// belongs into the transaction that deletes the app.
func (s *Service) forgetLinked(ctx context.Context, by Actor, app string) error {
	ms, err := docs[Match](ctx, s, "sourceof", app+"/")
	if err != nil {
		return err
	}
	for _, m := range ms {
		if err := s.S.DeleteDoc(ctx, "sourceof", app+"/"+m.Need); err != nil {
			return err
		}
	}
	oks, err := docs[approvals](ctx, s, "linkedok", app+"/")
	if err != nil {
		return err
	}
	for _, x := range oks {
		if err := s.S.DeleteDoc(ctx, "linkedok", app+"/"+x.Op); err != nil {
			return err
		}
	}
	all, err := docs[Source](ctx, s, "source", "") // in the order of their ids, so that two never wait for each other
	if err != nil {
		return err
	}
	has := func(g Grant) bool { return g.App == app }
	for _, x := range all {
		if !slices.ContainsFunc(x.Open, has) {
			continue
		}
		if err := s.S.Lock(ctx, "source "+x.ID); err != nil {
			return err
		}
		src, err := s.oneSource(ctx, x.ID)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		src.Open = slices.DeleteFunc(src.Open, has)
		src.Rev, src.By, src.At = src.Rev+1, by.ID, s.Now().UTC()
		if err := s.audit(ctx, by, "source.save", "source", src.ID, map[string]any{"name": src.Name.String(), "changed": []string{"open"}}); err != nil {
			return err
		}
		if err := s.S.PutDoc(ctx, "source", src.ID, src); err != nil {
			return err
		}
	}
	return nil
}

const lookTime = 5 * time.Second

// lookAgain reads the shapes of the draft anew; what does not answer keeps the
// old one. Inside a transaction it does nothing.
func (s *Service) lookAgain(ctx context.Context, by Actor, app string) {
	if store.InTx(ctx) {
		return
	}
	a, err := s.S.GetApp(ctx, app)
	if err != nil || !s.mayDesign(by, a) || len(a.Draft.Linked) == 0 {
		return
	}
	c, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	done := map[string]bool{}
	for i := range a.Draft.Linked {
		t := &a.Draft.Linked[i]
		_, src, err := s.matched(ctx, app, t.Need)
		if err != nil || src == nil || src.Off || src.Place.Kind == "rest" || !src.grants(app, t.Object, false) || done[src.ID+"/"+t.Object] {
			continue
		}
		done[src.ID+"/"+t.Object] = true
		if _, err = s.readShape(c, src, t.Object); err == nil || ctx.Err() != nil {
			continue
		}
		var h *halt
		if errors.As(err, &h) && h.fault != nil && h.fault.Code == "other-shape" { // it answered: the table is gone
			err = s.S.DeleteDoc(ctx, "sourceshape", src.ID+"/"+t.Object)
		} else {
			var old *sourceShape
			if old, err = s.storedShape(ctx, src.ID, t.Object); err == nil && old != nil {
				old.Asked = s.Now().UTC()
				err = s.S.PutDoc(ctx, "sourceshape", src.ID+"/"+t.Object, old)
			}
		}
		if err != nil {
			slog.ErrorContext(ctx, "the shape of a table outside could not be stored", "source", src.ID, "err", err)
		}
	}
}

// ---- for those who build and approve an app

// LinkedView is what stands behind the linked tables of an app.
type LinkedView struct {
	Systems []LinkedSystem `json:"systems"`
	Needs   []NeedState    `json:"needs"`
	Ops     []OpToApprove  `json:"ops"`
}

// LinkedSystem is a system that is open to the app, without its address.
type LinkedSystem struct {
	ID      string     `json:"id"`
	Name    store.Text `json:"name"`
	Kind    string     `json:"kind"`
	Write   bool       `json:"write"`
	Objects []string   `json:"objects"`
}

type NeedState struct {
	Key    string     `json:"key"`
	Source string     `json:"source"`
	Name   store.Text `json:"name"`  // of the system
	State  string     `json:"state"` // ok | unmatched | gone | off | closed | kind
}

// LinkedOf shows the linked tables of the draft, or of one release.
func (s *Service) LinkedOf(ctx context.Context, by Actor, key string, release int) (*LinkedView, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, err
	}
	if !s.mayDesign(by, a) && !s.mayDecide(by, a) {
		return nil, ErrForbidden
	}
	c, rel := &a.Draft, (*store.AppRelease)(nil)
	if release > 0 {
		if rel, err = s.S.GetAppRelease(ctx, key, release); err != nil {
			return nil, err
		}
		c = &rel.Content
	}
	out := &LinkedView{Systems: []LinkedSystem{}, Needs: []NeedState{}}
	all, err := docs[Source](ctx, s, "source", "")
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		sys := LinkedSystem{ID: x.ID, Name: x.Name, Kind: x.Place.Kind, Objects: []string{}}
		for _, g := range x.Open {
			if g.App == key {
				sys.Write = sys.Write || g.Write
				sys.Objects = append(sys.Objects, g.Objects...)
			}
		}
		if len(sys.Objects) > 0 && !x.Off {
			out.Systems = append(out.Systems, sys)
		}
	}
	for _, n := range c.Needs {
		st, err := s.needState(ctx, key, c, n)
		if err != nil {
			return nil, err
		}
		out.Needs = append(out.Needs, st)
	}
	out.Ops, err = s.opsToApprove(ctx, by, a, c, rel)
	return out, err
}

func (s *Service) needState(ctx context.Context, app string, c *store.AppContent, n store.Need) (NeedState, error) {
	out := NeedState{Key: n.Key, State: "unmatched"}
	m, src, err := s.matched(ctx, app, n.Key)
	if err != nil || m == nil {
		return out, err
	}
	if out.Source = m.Source; src == nil {
		out.State = "gone"
		return out, nil
	}
	out.Name, out.State = src.Name, "ok"
	switch {
	case src.Place.Kind != n.Kind:
		out.State = "kind"
	case src.Off:
		out.State = "off"
	case !slices.ContainsFunc(src.Open, func(g Grant) bool { return g.App == app }) ||
		slices.ContainsFunc(c.Linked, func(t store.Linked) bool { return t.Need == n.Key && !src.grants(app, t.Object, false) }):
		out.State = "closed"
	}
	return out, nil
}

// Fits says whether a system has what the tables of a need ask for.
type Fits struct {
	Fits  bool   `json:"fits"`
	Lacks []Lack `json:"lacks"`
}

type Lack struct {
	Table  string `json:"table"`
	Column string `json:"column"`
	Code   string `json:"code"`
}

// MatchNeed chooses the system a need stands for here; "" takes it away.
func (s *Service) MatchNeed(ctx context.Context, by Actor, key, need, sourceID string) (*Fits, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, err
	}
	if !s.mayDesign(by, a) {
		return nil, ErrForbidden
	}
	var src *Source
	err = s.tx(ctx, func(ctx context.Context) error {
		src = nil
		var err error
		// the app first, as when it is deleted: nothing is left for the next one of this name
		if a, err = s.S.LockApp(ctx, key); err != nil {
			return err
		}
		if !s.mayDesign(by, a) {
			return ErrForbidden
		}
		n := needOf(&a.Draft, need)
		if n == nil {
			return store.ErrNotFound
		}
		if sourceID != "" {
			if err := s.S.Lock(ctx, "source "+sourceID); err != nil { // nobody deletes it meanwhile
				return err
			}
			if src, err = s.oneSource(ctx, sourceID); err != nil {
				return err
			}
			if src.Place.Kind != n.Kind {
				return invalid("unknown kind of system %q", src.Place.Kind)
			}
			if !slices.ContainsFunc(src.Open, func(g Grant) bool { return g.App == key }) {
				return invalid("this system is not open to the app for %s", firstNonEmpty(n.Name.String(), n.Key))
			}
		}
		doc := key + "/" + need
		if err := s.S.Lock(ctx, "sourceof "+doc); err != nil {
			return err
		}
		var was Match
		if err := s.S.GetDoc(ctx, "sourceof", doc, &was); err != nil && !isNotFound(err) {
			return err
		}
		if was.Source == sourceID {
			return nil
		}
		// it changes at once what people read
		if was.Source != "" && !mayOwn(by, a) {
			return fmt.Errorf("%w: only the owner of the app chooses another system", ErrForbidden)
		}
		if err := s.audit(engine.WithApp(ctx, key), by, "source.match", "source", firstNonEmpty(sourceID, was.Source),
			map[string]any{"need": need, "source": sourceID, "was": was.Source}); err != nil {
			return err
		}
		if sourceID == "" {
			return s.S.DeleteDoc(ctx, "sourceof", doc)
		}
		return s.S.PutDoc(ctx, "sourceof", doc, Match{App: key, Need: need, Source: sourceID, By: by.ID, At: s.Now().UTC()})
	})
	if err != nil {
		return nil, err
	}
	out := &Fits{Lacks: []Lack{}}
	if src == nil {
		return out, nil
	}
	if src.Off { // nobody calls it
		out.Lacks = append(out.Lacks, Lack{Code: "off"})
		return out, nil
	}
	lack := func(t *store.Linked, column, code string) { out.Lacks = append(out.Lacks, Lack{t.Key, column, code}) }
	c, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	for i := range a.Draft.Linked {
		t := &a.Draft.Linked[i]
		if t.Need != need {
			continue
		}
		if !src.grants(key, t.Object, slices.ContainsFunc(t.Ops, func(o store.LinkedOp) bool { return writes(&o) })) {
			lack(t, "", "not-open")
			continue
		}
		if src.Place.Kind == "rest" {
			continue
		}
		sh, err := s.readShape(c, src, t.Object)
		var h *halt
		if errors.As(err, &h) {
			lack(t, "", firstNonEmpty(h.Code, h.Outcome))
			continue
		}
		if err != nil {
			return nil, err
		}
		for j := range t.Columns {
			if x := shapeColumn(&sh.Shape, thereOf(&t.Columns[j])); x == nil || !sameType(&t.Columns[j], x) {
				lack(t, t.Columns[j].Key, "other-shape")
			}
		}
	}
	out.Fits = len(out.Lacks) == 0
	return out, nil
}

// teamSource is a system for somebody who builds an app it is open to.
func (s *Service) teamSource(ctx context.Context, by Actor, key, sourceID string) (*Source, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, err
	}
	if !s.mayDesign(by, a) {
		return nil, ErrForbidden
	}
	src, err := s.oneSource(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if src.Off || !slices.ContainsFunc(src.Open, func(g Grant) bool { return g.App == key }) {
		return nil, invalid("this system is not open to the app for %s", key)
	}
	return src, nil
}

// LinkedObjects are the tables of a system that are open to an app.
func (s *Service) LinkedObjects(ctx context.Context, by Actor, key, sourceID, q string) (any, error) {
	src, err := s.teamSource(ctx, by, key, sourceID)
	if err != nil {
		return nil, err
	}
	return s.objects(ctx, src, q, func(o connect.Object) bool { return src.grants(key, o.Object, false) })
}

// LinkedShape is a table as it can be linked, with a few of its rows.
type LinkedShape struct {
	Columns []store.LinkedColumn `json:"columns"`
	ID      []string             `json:"id"`
	Title   string               `json:"title"`
	May     []string             `json:"may"`
	Left    []connect.Left       `json:"left"`
	Along   []string             `json:"along"`
	Rows    [][]any              `json:"rows"`
}

// shortKey makes a short name for a column out of what it is called over there.
func shortKey(name string, taken map[string]bool) string {
	b := []byte(strings.ToLower(name))
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			b[i] = '_'
		}
	}
	k := strings.Trim(string(b), "_")
	if k == "" || k[0] < 'a' {
		k = "c" + k
	}
	k = k[:min(len(k), 34)]
	out := k
	for n := 2; taken[out]; n++ {
		out = k + "_" + itoa(n)
	}
	taken[out] = true
	return out
}

func (s *Service) LinkedShape(ctx context.Context, by Actor, key, sourceID, object string) (any, error) {
	src, err := s.teamSource(ctx, by, key, sourceID)
	if err != nil {
		return nil, err
	}
	if !src.grants(key, object, false) {
		return nil, invalid("this system is not open to the app for %s", object)
	}
	sh, err := s.readShape(ctx, src, object)
	if err != nil {
		return seenByBuilder(err)
	}
	out := &LinkedShape{Columns: []store.LinkedColumn{}, ID: []string{}, May: []string{}, Left: []connect.Left{}, Along: append([]string{}, sh.Along...), Rows: [][]any{}}
	for _, x := range sh.Left {
		if !closedWay(src, object, x.Name) {
			out.Left = append(out.Left, x)
		}
	}
	taken, all := map[string]bool{}, store.Linked{Object: object}
	for _, x := range sh.Columns {
		c := store.LinkedColumn{Key: shortKey(x.Name, taken), At: []string{x.Name}, Label: store.Text{Th: x.Label}, Type: x.Type, Decimals: x.Decimals, Found: store.Found(x.Found)}
		for _, v := range x.Options {
			c.Options = append(c.Options, store.LinkedOption{Value: v, Label: store.Text{Th: v}})
		}
		all.Columns = append(all.Columns, c)
	}
	m := marksOf(src, &all)
	for _, c := range all.Columns {
		if !m.closed[c.Key] {
			c.Personal = m.personal[c.Key]
			out.Columns = append(out.Columns, c)
		}
	}
	t := &store.Linked{Object: object, Columns: out.Columns}
	for _, name := range sh.Key {
		i := slices.IndexFunc(out.Columns, func(c store.LinkedColumn) bool { return c.At[0] == name })
		if i < 0 { // a key somebody may not see is none
			t.ID = nil
			break
		}
		t.ID = append(t.ID, out.Columns[i].Key)
	}
	out.ID = append(out.ID, t.ID...)
	for _, k := range sh.May {
		if (k == "list" || len(t.ID) > 0) && (!writes(&store.LinkedOp{Does: k}) || src.grants(key, object, true)) {
			out.May = append(out.May, k)
		}
	}
	var give []string
	for _, c := range out.Columns {
		if !c.Personal {
			give = append(give, c.Key)
			if out.Title == "" && c.Type == "text" {
				out.Title = c.Key
			}
		}
	}
	if len(give) == 0 {
		return out, nil
	}
	if err := s.looked(ctx, by, key, src, object); err != nil {
		return nil, err
	}
	var page *connect.Page
	err = s.outside(ctx, src, "look", seconds(src.Limits.filled().ReadSeconds), false, func(ctx context.Context, d connect.Driver, l *connect.Link) (err error) {
		page, err = d.List(ctx, l, outsideTable(t, &sh.Shape), &connect.Ask{Rows: connect.All{}, Columns: give, Page: 1, Size: connect.SampleRows})
		return err
	})
	if err != nil {
		return seenByBuilder(err)
	}
	for _, r := range page.Rows {
		row := make([]any, len(out.Columns))
		for i := range out.Columns {
			row[i] = cellOf(&out.Columns[i], r.Cells[out.Columns[i].Key])
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// looked writes down that a builder saw real rows, once in ten minutes.
func (s *Service) looked(ctx context.Context, by Actor, app string, src *Source, object string) error {
	return s.once(ctx, by, "source.look", app, src.ID, object, map[string]any{"object": object})
}

// once writes an entry about a system, the same within ten minutes only once.
// What cannot be recorded is not shown.
func (s *Service) once(ctx context.Context, by Actor, action, app, sourceID, what string, data map[string]any) error {
	key := strings.Join([]string{s.tenantOf(ctx), action, by.ID, app, sourceID, what}, "|")
	if s.seen.had(key, s.Now(), 10*time.Minute) {
		return nil
	}
	// it counts only when it is written: two at the same moment write two entries
	if err := s.audit(engine.WithApp(ctx, app), by, action, "source", sourceID, data); err != nil {
		return err
	}
	s.seen.first(key, s.Now(), 10*time.Minute)
	return nil
}

// ExampleCall is one GET to an API while its columns are chosen.
type ExampleCall struct {
	Source string `json:"source"`
	Object string `json:"object"`
	Path   string `json:"path"`
	Params []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"params"`
	At *[]string `json:"at"`
}

type LinkedExample struct {
	Status  int                  `json:"status"`
	MS      int                  `json:"ms"`
	Etag    bool                 `json:"etag"`
	Lists   []connect.SampleList `json:"lists"`
	At      []string             `json:"at"`
	Columns []store.LinkedColumn `json:"columns"`
	Rows    [][]any              `json:"rows"`
}

func (s *Service) LinkedExample(ctx context.Context, by Actor, key string, in ExampleCall) (any, error) {
	src, err := s.teamSource(ctx, by, key, in.Source)
	if err != nil {
		return nil, err
	}
	d, ok := s.sources.driver(src.Place.Kind).(connect.Sampler)
	if !ok {
		return nil, invalid("unknown kind of system %q", src.Place.Kind)
	}
	if !src.grants(key, in.Object, false) {
		return nil, invalid("this system is not open to the app for %s", in.Object)
	}
	if !pathFits(in.Object, in.Path, nil) || len(in.Params) > 40 {
		return nil, invalid("linked table %s: this address or header cannot be used: %s", in.Object, in.Path)
	}
	try := &connect.Try{Path: in.Path}
	for _, p := range in.Params {
		if p.Name == "" || hasSigns(p.Name+p.Value, "") {
			return nil, invalid("unknown parameter %q", p.Name)
		}
		// the rows that come back would tell what stands in a field that is not shown
		if slices.ContainsFunc(src.Marks, func(k Mark) bool {
			return (markedObject("rest", k.Object, in.Object) || markedObject("rest", k.Object, in.Path)) && (asksFor(p.Name, k) || asksFor(p.Value, k))
		}) {
			return nil, untaken(p.Name)
		}
		try.Params = append(try.Params, connect.Param{Name: p.Name, Take: "fixed", Value: p.Value})
	}
	if in.At != nil {
		try.At, try.Chosen = *in.At, true
	}
	if err := s.looked(ctx, by, key, src, in.Object); err != nil { // a path may hold the number of a person
		return nil, err
	}
	var got *connect.Sample
	err = s.outside(ctx, src, "example", seconds(src.Limits.filled().ReadSeconds), false, func(ctx context.Context, _ connect.Driver, l *connect.Link) (err error) {
		got, err = d.Sample(ctx, l, try)
		return err
	})
	if err != nil {
		return seenByBuilder(err)
	}
	out := &LinkedExample{Status: got.Status, MS: got.MS, Etag: got.Etag, At: append([]string{}, got.At...), Columns: []store.LinkedColumn{}, Rows: [][]any{}}
	out.Lists = slices.DeleteFunc(append([]connect.SampleList{}, got.Lists...), func(l connect.SampleList) bool { return closedWay(src, in.Path, l.At...) })
	if closedWay(src, in.Path, out.At...) {
		out.At = []string{}
	}
	taken := map[string]bool{}
	all := store.Linked{Object: in.Object, Ops: []store.LinkedOp{{Key: "example", Does: "list", Rest: &store.RestCall{Method: "GET", Path: in.Path, Rows: got.At}}}}
	for _, c := range got.Columns {
		name := ""
		if len(c.At) > 0 {
			name = c.At[len(c.At)-1]
		}
		all.Columns = append(all.Columns, store.LinkedColumn{Key: shortKey(name, taken), At: c.At, Label: store.Text{Th: name}, Type: c.Type, Found: store.Found(c.Found)})
	}
	m := marksOf(src, &all)
	var keep []int
	for i, c := range all.Columns {
		if !m.closed[c.Key] {
			c.Personal = m.personal[c.Key]
			out.Columns, keep = append(out.Columns, c), append(keep, i)
		}
	}
	for _, r := range got.Rows {
		row := make([]any, len(keep))
		for i, j := range keep {
			if j < len(r) && !out.Columns[i].Personal {
				row[i] = cellOf(&out.Columns[i], r[j])
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
