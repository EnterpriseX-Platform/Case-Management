package app

// Reading and writing records of other systems for the people of an app. Who
// may do what is worked out anew at each call, out of the store and not out of
// a memory: a role, a system or an approval taken away counts at the next one.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	sameWithin = 10 * time.Minute // the same values again are asked about
	belowMost  = 2000             // units under one
	tellTime   = 3 * time.Second  // to write down how a write ended
)

var requestForm = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// ---- who asks

// inApp is a person in an app, with the roles of the app they hold.
type inApp struct {
	by      Actor
	app     *store.App
	rel     int
	c       *store.AppContent
	preview bool
	roles   []string
}

// fits: "*" is whoever holds at least one role of the app. To be let in is not enough.
func (in *inApp) fits(roles []string) bool {
	return len(in.roles) > 0 && contains(roles, "*") || intersects(roles, in.roles)
}

func (s *Service) staffOnly(by Actor) error {
	if by.Preview {
		return fmt.Errorf("%w: records of other systems are not shown while you look as another role", ErrForbidden)
	}
	if by.ID == "" || by.Outside || by.web || by.only != "" || isSystem(by) {
		return ErrForbidden
	}
	return nil
}

// recordsFor lets a person into the linked tables of the app a request is made
// in. A duty alone opens nothing here, and administrators are no exception. as
// is the role a preview is looked at with.
func (s *Service) recordsFor(ctx context.Context, by Actor, as string) (*inApp, error) {
	if store.InTx(ctx) {
		return nil, errOutsideInTx
	}
	if err := s.staffOnly(by); err != nil {
		return nil, err
	}
	key := engine.AppOf(ctx)
	if key == "" {
		return nil, invalid("open this page inside an app")
	}
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, err
	}
	held := slices.DeleteFunc(slices.Clone(by.Roles), func(r string) bool { return strings.HasPrefix(r, appRolePrefix) })
	in := &inApp{by: by, app: a, preview: inPreview(ctx)}
	if in.preview {
		if !s.mayDesign(by, a) && !s.mayDecide(by, a) {
			return nil, ErrForbidden
		}
		in.c = &a.Draft
	} else {
		if a.Status != "live" || !invited(a, by.ID, held, s.Now()) {
			return nil, ErrForbidden
		}
		if in.rel = a.Live; a.Live == 0 {
			return nil, store.ErrNotFound
		}
		if in.c, err = s.liveContent(ctx, a); err != nil {
			return nil, err
		}
	}
	if in.preview && as != "" {
		if !slices.ContainsFunc(in.c.Roles, func(r store.AppRole) bool { return r.Key == as }) {
			return nil, invalid("unknown role %q", as)
		}
		in.roles = []string{as}
		return in, nil
	}
	m := memberOf(a, by.ID, s.Now())
	for _, r := range in.c.Roles {
		if intersects(r.Roles, held) || m != nil && contains(m.Roles, r.Key) {
			in.roles = append(in.roles, r.Key)
		}
	}
	return in, nil
}

func inPreview(ctx context.Context) bool {
	a, _ := ctx.Value(previewKey{}).(*store.App)
	return a != nil
}

// liveContent is the release in use. It never changes, so it may be kept; the
// time the app was made is in its name, for another app may have the same key.
func (s *Service) liveContent(ctx context.Context, a *store.App) (*store.AppContent, error) {
	key := strings.Join([]string{s.tenantOf(ctx), a.Key, strconv.FormatInt(a.CreatedAt.UnixNano(), 36), itoa(a.Live)}, "|")
	r := &s.sources
	r.mu.Lock()
	c := r.releases[key]
	r.mu.Unlock()
	if c != nil {
		return c, nil
	}
	rel, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.releases == nil || len(r.releases) > 500 {
		r.releases = map[string]*store.AppContent{}
	}
	r.releases[key] = &rel.Content
	return &rel.Content, nil
}

// ---- one operation

// linkedCall is an operation somebody may do, with what is needed to do it.
type linkedCall struct {
	*inApp
	t    *store.Linked
	op   *store.LinkedOp
	src  *Source
	m    marked
	rows connect.Cond
}

// standing says whether an operation can be used at all now: its system is
// chosen, on, open to the app, nothing closed is asked for, and a second person
// has approved what needs one.
func (s *Service) standing(ctx context.Context, in *inApp, t *store.Linked, op *store.LinkedOp) (*Source, marked, error) {
	_, src, err := s.matched(ctx, in.app.Key, t.Need)
	m := marksOf(src, t)
	if err != nil {
		return nil, m, err
	}
	need := needOf(in.c, t.Need)
	if src == nil || src.Off || need == nil || need.Kind != src.Place.Kind || !src.grants(in.app.Key, t.Object, writes(op)) ||
		closedIn(t, op, m) != "" || need.Kind == "rest" && op.Rest == nil {
		return src, m, halted("off", "")
	}
	// a preview shows no personal column and writes nothing; but a condition its
	// builder can change at will would tell them what stands in one
	if in.preview && !m.asks[op.Key] && !slices.ContainsFunc(fixedOn(t, op), func(k string) bool { return m.personal[k] }) || secondFor(t, op, m) == "" {
		return src, m, nil
	}
	ok, err := s.approvedOp(ctx, in.app.Key, in.c, src, t, op)
	if err == nil && ok == nil {
		err = halted("waits", "")
	}
	return src, m, err
}

// callFor lets somebody use an operation. When only its system or a second
// person stands in the way, the call comes back with the halt.
func (s *Service) callFor(ctx context.Context, by Actor, as, name string, does ...string) (*linkedCall, error) {
	in, err := s.recordsFor(ctx, by, as)
	if err != nil {
		return nil, err
	}
	t, op := opOf(in.c, name)
	if op == nil || !contains(does, op.Does) {
		return nil, store.ErrNotFound
	}
	if !in.fits(op.Roles) {
		return nil, fmt.Errorf("%w: your role may not do this: %s", ErrForbidden, firstNonEmpty(op.Name.String(), name))
	}
	c := &linkedCall{inApp: in, t: t, op: op}
	if c.src, c.m, err = s.standing(ctx, in, t, op); err != nil {
		return c, err
	}
	if c.rows, err = s.rowsOf(ctx, in, t); err != nil {
		return c, err
	}
	if !complete(op.Where) {
		return c, halted("broken", "other-shape")
	}
	return c, nil
}

// openToo is the operation that opens a row, when this person may use it as
// well: a right to write is no right to read. nil = they may not.
func (s *Service) openToo(ctx context.Context, c *linkedCall) (*linkedCall, error) {
	o := openOf(c.t)
	if o == nil || !c.fits(o.Roles) || !complete(o.Where) {
		return nil, nil
	}
	_, _, err := s.standing(ctx, c.inApp, c.t, o)
	var h *halt
	if errors.As(err, &h) {
		return nil, nil
	}
	open := *c
	open.op = o
	return &open, err
}

// sees: the column is open to the roles of this person, and not closed.
func (c *linkedCall) sees(key string) bool {
	x := linkedColumn(c.t, key)
	return x != nil && !c.m.closed[key] && (len(x.See) == 0 || c.fits(x.See))
}

// reads: and may be read. In a preview personal columns are not.
func (c *linkedCall) reads(key string) bool { return c.sees(key) && !(c.preview && c.m.personal[key]) }

func only(keys []string, keep func(string) bool) []string {
	return slices.DeleteFunc(append([]string{}, keys...), func(k string) bool { return !keep(k) })
}

// shown are the columns this person gets, and titled those with the title.
func (c *linkedCall) shown() []string { return only(c.op.Columns, c.reads) }

func (c *linkedCall) titled() []string {
	out := c.shown()
	if t := c.t.Title; t != "" && c.reads(t) && !contains(out, t) {
		out = append(out, t)
	}
	return out
}

// searched are the columns a search looks into. An API that gives its list page
// by page looks where it always does: when a personal column is among them, a
// preview, which does not show it, cannot be searched at all.
func (c *linkedCall) searched() []string {
	if r := c.op.Rest; c.preview && r != nil && r.Paging != "" && len(c.personal(c.op.Find)) > 0 {
		return nil
	}
	return only(c.op.Find, c.reads)
}

func (c *linkedCall) personal(keys []string) []string {
	return only(keys, func(k string) bool { return c.m.personal[k] })
}

func (c *linkedCall) name() string { return opName(c.t, c.op) }

// ---- what the server fills in

func lacking(what, name string) error {
	h := halted("profile", "")
	if h.Args = map[string]string{"what": what}; name != "" {
		h.Args["name"] = name
	}
	return h
}

// given is a value about the person who asks. One that is empty refuses: it
// never drops a condition and never writes nothing instead. A unit somebody
// chose themselves is none.
func (s *Service) given(ctx context.Context, by Actor, from string, c *store.LinkedColumn) ([]string, error) {
	x := &starter{s: s, ctx: ctx, by: by}
	name, v := "", ""
	attrs := []store.UserAttribute{}
	switch _, attr, isAttr := strings.Cut(from, ".attr:"); {
	case from == "person.id":
		v = by.ID
	case from == "today" && c.Type == "date":
		v = s.today(ctx).Format(time.DateOnly)
	case from == "today" || from == "now":
		at := s.today(ctx)
		if from == "today" {
			at = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
		}
		if v = at.Format("2006-01-02T15:04:05"); c.Found.Zone {
			v = at.UTC().Format(time.RFC3339)
		}
	case strings.HasPrefix(from, "org."):
		if x.load(); x.org.Code == "" || x.user.OrgSelf {
			return nil, lacking("org", "")
		}
		if from == "org.below" {
			return s.unitsUnder(ctx, x.org.Code)
		}
		name, attrs, v = attr, s.orgSettings(ctx).Attributes, x.of(from)
	case isAttr:
		name, attrs, v = attr, s.UserAttributes(ctx), x.of(from)
	default:
		name, v = from, x.of(from)
	}
	if text, ok := connect.Canon(c.Type, c.Found.Zone, v); v != "" && ok {
		return []string{text}, nil
	}
	for _, a := range attrs {
		if a.Key == name && a.Label != "" {
			name = a.Label
		}
	}
	return nil, lacking("attr", name)
}

// unitsUnder are a unit and all under it, as their codes are written.
func (s *Service) unitsUnder(ctx context.Context, top string) ([]string, error) {
	all, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	up, out := parentsOf(all), []string{}
	for _, o := range all {
		if up.under(o.Code, top) {
			out = append(out, o.Code)
		}
	}
	if len(out) > belowMost {
		h := halted("broken", "")
		h.Reference = newReference()
		slog.WarnContext(ctx, "too many units under one for a linked table", "org", top, "units", len(out), "ref", h.Reference)
		return nil, h
	}
	return out, nil
}

// rowsOf are the rows a person may have: those of every rule for one of their
// roles. A rule that asks for something their profile lacks gives none.
func (s *Service) rowsOf(ctx context.Context, in *inApp, t *store.Linked) (connect.Cond, error) {
	out := connect.Any{}
	var lacks error
	for _, r := range t.Rows {
		if !in.fits(r.Roles) || !gives(r) {
			continue
		}
		if len(r.Where) == 0 {
			return connect.All{}, nil
		}
		all := connect.All{}
		for _, w := range r.Where {
			x := connect.Test{Column: w.Column, Op: w.Op, Values: w.Values}
			if w.From != "" {
				var err error
				var h *halt
				if x.Values, err = s.given(ctx, in.by, w.From, linkedColumn(t, w.Column)); errors.As(err, &h) {
					lacks, all = err, nil
					break
				} else if err != nil {
					return nil, err
				}
			}
			all = append(all, x)
		}
		if all != nil {
			out = append(out, all)
		}
	}
	if len(out) == 0 && lacks != nil {
		return nil, lacks
	}
	return out, nil
}

func fixedTests(l []store.RowTest) []connect.Test {
	out := []connect.Test{}
	for _, w := range l {
		out = append(out, connect.Test{Column: w.Column, Op: w.Op, Values: w.Values})
	}
	return out
}

// setValues is what an action writes by itself.
func (s *Service) setValues(ctx context.Context, c *linkedCall) (map[string]*string, error) {
	out := map[string]*string{}
	for _, x := range c.op.Set {
		v := x.Value
		switch x.From {
		case "empty":
			out[x.Column] = nil
			continue
		case "":
			if v == "" {
				return nil, halted("broken", "other-shape")
			}
		default:
			l, err := s.given(ctx, c.by, x.From, linkedColumn(c.t, x.Column))
			if err != nil {
				return nil, err
			}
			v = l[0]
		}
		out[x.Column] = &v
	}
	return out, nil
}

// ---- to the drivers and back

func outsideTable(t *store.Linked, sh *connect.Shape) *connect.Table {
	out := &connect.Table{Object: t.Object, ID: t.ID, Shape: sh}
	for _, c := range t.Columns {
		out.Columns = append(out.Columns, connect.Column{Key: c.Key, At: c.At, Type: c.Type, Found: connect.Found(c.Found)})
	}
	return out
}

func restCall(r *store.RestCall) *connect.Call {
	if r == nil {
		return nil
	}
	out := &connect.Call{Method: r.Method, Path: r.Path, Rows: r.Rows, One: r.One, Total: r.Total, Paging: r.Paging, FirstPage: r.FirstPage,
		Into: r.Into, Whole: r.Whole, Etag: r.Etag, Once: r.Once, Good: r.Good, Yes: (*connect.Yes)(r.Yes), Why: (*connect.Why)(r.Why)}
	for _, p := range r.Params {
		out.Params = append(out.Params, connect.Param(p))
	}
	return out
}

// cellOf is a value as a page gets it: numbers stay texts, a browser would lose digits.
func cellOf(c *store.LinkedColumn, v *string) any {
	if v == nil {
		return nil
	}
	if c != nil && c.Type == "yesno" {
		return *v == "true"
	}
	return *v
}

func (c *linkedCall) title(r *connect.Row) string {
	if v := r.Cells[c.t.Title]; v != nil && c.reads(c.t.Title) {
		return *v
	}
	return ""
}

// toldAs turns a halt into an answer. Why something is broken is for those who
// can put it right; the others get the reference.
func toldAs(ctx context.Context, err error) (any, error) {
	var k *knownWrite
	if errors.As(err, &k) {
		return k.answer, nil
	}
	var h *halt
	if !errors.As(err, &h) {
		return nil, err
	}
	out := h.DataOutcome
	hush(ctx, &out)
	return &out, nil
}

func hush(ctx context.Context, o *DataOutcome) {
	if o.Outcome == "broken" && !inPreview(ctx) {
		o.Code, o.Args = "", nil
	}
}

// watched writes down that a builder is about to see real rows in a preview.
func (s *Service) watched(ctx context.Context, c *linkedCall) error {
	if !c.preview {
		return nil
	}
	return s.looked(ctx, c.by, c.app.Key, c.src, c.t.Object)
}

// viewed writes down that personal columns were shown or searched. What cannot
// be recorded is not shown.
func (s *Service) viewed(ctx context.Context, c *linkedCall, columns []string, row string, rows int) error {
	if columns = c.personal(columns); len(columns) == 0 {
		return nil
	}
	slices.Sort(columns)
	columns = slices.Compact(columns)
	data := viewData(c, columns, row, rows)
	return s.once(ctx, c.by, "source.view", c.app.Key, c.src.ID, asJSON(data), data)
}

func viewData(c *linkedCall, columns []string, row string, rows int) map[string]any {
	out := map[string]any{"op": c.name(), "columns": columns}
	if row != "" {
		out["row"] = row
	} else {
		out["rows"] = rows
	}
	return out
}

// ---- what a page may ask for

type RecordsAbout struct {
	Release int          `json:"release"`
	Preview bool         `json:"preview"`
	Tables  []AboutTable `json:"tables"`
	Open    []OpenWrite  `json:"open"`
}

type AboutTable struct {
	Key     string        `json:"key"`
	Name    store.Text    `json:"name"`
	System  store.Text    `json:"system"`
	Title   string        `json:"title"`
	Columns []AboutColumn `json:"columns"`
	Ops     []AboutOp     `json:"ops"`
}

type AboutColumn struct {
	Key      string               `json:"key"`
	Label    store.Text           `json:"label"`
	Type     string               `json:"type"`
	Decimals *int                 `json:"decimals"`
	Unit     string               `json:"unit"`
	Options  []store.LinkedOption `json:"options"`
	Exact    bool                 `json:"exact"`
	Zone     bool                 `json:"zone"`
	Max      int                  `json:"max"`
	Personal bool                 `json:"personal"`
}

type AboutOp struct {
	Op      string              `json:"op"`
	Does    string              `json:"does"`
	Name    store.Text          `json:"name"`
	State   string              `json:"state"` // ready | waits | off
	Columns []string            `json:"columns,omitempty"`
	Inputs  []store.LinkedInput `json:"inputs,omitempty"`
	Find    bool                `json:"find,omitempty"`
	Filter  []string            `json:"filter,omitempty"`
	Sort    []string            `json:"sort,omitempty"`
	First   *store.LinkedSort   `json:"first,omitempty"`
	Size    int                 `json:"size,omitempty"`
}

// OpenWrite is a write of this person nobody knows the end of.
type OpenWrite struct {
	Request string    `json:"request"`
	Op      string    `json:"op"`
	At      time.Time `json:"at"`
	State   string    `json:"state"`
}

// AboutRecords tells a page what this person may do with the linked tables of
// the app, and nothing about where they stand and by which rules.
func (s *Service) AboutRecords(ctx context.Context, by Actor, as string) (*RecordsAbout, error) {
	in, err := s.recordsFor(ctx, by, as)
	if err != nil {
		return nil, err
	}
	out := &RecordsAbout{Release: in.rel, Preview: in.preview, Tables: []AboutTable{}, Open: []OpenWrite{}}
	for i := range in.c.Linked {
		t := &in.c.Linked[i]
		at := AboutTable{Key: t.Key, Name: t.Name, Columns: []AboutColumn{}, Ops: []AboutOp{}}
		if n := needOf(in.c, t.Need); n != nil {
			at.System = n.Name
		}
		c := &linkedCall{inApp: in, t: t}
		named := map[string]bool{}
		for j := range t.Ops {
			if !in.fits(t.Ops[j].Roles) {
				continue
			}
			c.op = &t.Ops[j]
			o := AboutOp{Op: c.name(), Does: c.op.Does, Name: c.op.Name, State: "ready"}
			c.src, c.m, err = s.standing(ctx, in, t, c.op)
			var h *halt
			if errors.As(err, &h) {
				o.State = h.Outcome
			} else if err != nil {
				return nil, err
			}
			c.about(&o)
			for _, k := range slices.Concat(o.Columns, o.Filter, o.Sort) {
				named[k] = true
			}
			for _, x := range o.Inputs {
				named[x.Column] = true
			}
			at.Ops = append(at.Ops, o)
		}
		if len(at.Ops) == 0 {
			continue
		}
		if t.Title != "" && c.sees(t.Title) {
			at.Title, named[t.Title] = t.Title, true
		}
		for _, x := range t.Columns {
			if named[x.Key] {
				at.Columns = append(at.Columns, AboutColumn{Key: x.Key, Label: x.Label, Type: x.Type, Decimals: x.Decimals, Unit: x.Unit,
					Options: append([]store.LinkedOption{}, x.Options...), Exact: x.Found.Exact, Zone: x.Found.Zone, Max: x.Found.Max, Personal: c.m.personal[x.Key]})
			}
		}
		out.Tables = append(out.Tables, at)
	}
	calls, err := s.openCalls(ctx, "", by.ID, s.Now().Add(time.Minute)) // one just made, too, by a server whose clock is ahead
	if err != nil {
		return nil, err
	}
	for _, x := range calls {
		if x.App == in.app.Key {
			out.Open = append(out.Open, OpenWrite{Request: x.ID, Op: x.Op, At: x.At, State: x.State})
		}
	}
	return out, nil
}

func (c *linkedCall) about(o *AboutOp) {
	switch o.Does {
	case "list", "open":
		// a personal column is named in a preview too, so that the page can say it is not shown
		o.Columns = only(c.op.Columns, c.sees)
	case "add", "change":
		for _, x := range c.op.Inputs {
			if c.sees(x.Column) {
				o.Inputs = append(o.Inputs, x)
			}
		}
	}
	if o.Does != "list" {
		return
	}
	o.Find, o.Filter, o.Sort = len(c.searched()) > 0, only(c.op.Filter, c.reads), only(c.op.Sort, c.reads)
	if f := c.op.First; f != nil && c.reads(f.Column) {
		o.First = f
	}
	if c.src != nil {
		o.Size = c.src.Limits.filled().Rows
	}
}

// ---- reading

type RowsAsk struct {
	Q     string      `json:"q"`
	Where []AskedTest `json:"where"`
	Sort  string      `json:"sort"`
	Desc  bool        `json:"desc"`
	Page  int         `json:"page"`
	Size  int         `json:"size"`
	As    string      `json:"as"`
}

type AskedTest struct {
	Column string   `json:"column"`
	Op     string   `json:"op"`
	Values []string `json:"values"`
}

type RowsAnswer struct {
	DataOutcome
	Columns []string  `json:"columns"`
	Rows    []RowLine `json:"rows"`
	Page    int       `json:"page"`
	Size    int       `json:"size"`
	More    bool      `json:"more"`
	Total   RowTotal  `json:"total"`
}

type RowLine struct {
	Ref   string `json:"ref"`
	Title string `json:"title"`
	Cells []any  `json:"cells"`
}

type RowTotal struct {
	N   int    `json:"n"`
	How string `json:"how"`
}

func untaken(what string) error { return invalid("this action does not take %q", what) }

// wanted is a filter a person set.
func (c *linkedCall) wanted(w AskedTest) (connect.Test, error) {
	out := connect.Test{Column: w.Column, Op: w.Op}
	col := linkedColumn(c.t, w.Column)
	if !contains(c.op.Filter, w.Column) || !c.reads(w.Column) || !contains(linkedTests, w.Op) {
		return out, untaken(w.Column)
	}
	if contains([]string{"gt", "gte", "lt", "lte"}, w.Op) && !ordered(col) {
		return out, untaken(w.Op)
	}
	if n := len(w.Values); valueless(w.Op) != (n == 0) || n > 200 || n > 1 && w.Op != "in" {
		return out, untaken(w.Column)
	}
	for _, v := range w.Values {
		x, ok := connect.Canon(col.Type, col.Found.Zone, v)
		if !ok || strings.Contains(v, "\x00") {
			return out, untaken(v)
		}
		out.Values = append(out.Values, x)
	}
	if !c.reaches(out) {
		return out, untaken(w.Column)
	}
	return out, nil
}

// param is a parameter of an API that gives its list page by page. ok: there
// is one, or none is needed because the list comes as a whole.
func (c *linkedCall) param(take, column string) (p *store.RestParam, ok bool) {
	r := c.op.Rest
	if r == nil || r.Paging == "" {
		return nil, true
	}
	for i := range r.Params {
		if p := &r.Params[i]; p.Take == take && p.Column == column {
			return p, true
		}
	}
	return nil, false
}

// reaches: the other side can be asked for a filter. One it does not know is
// refused here: it is no trouble of the system.
func (c *linkedCall) reaches(w connect.Test) bool {
	take := map[string]string{"eq": "is", "in": "is", "gte": "from", "lte": "to"}[w.Op]
	p, ok := c.param(take, w.Column)
	return ok && (p == nil || take != "is" || len(w.Values) < 2 || p.Many)
}

func (c *linkedCall) asks(in RowsAsk) (*connect.Ask, error) {
	most := c.src.Limits.filled().Rows
	if in.Page == 0 {
		in.Page = 1
	}
	if in.Size == 0 {
		in.Size = min(20, most)
	}
	if in.Page < 1 {
		return nil, invalid("%s must be at least %d", "page", 1)
	}
	if in.Size < 1 {
		return nil, invalid("%s must be at least %d", "size", 1)
	}
	if in.Size > most {
		return nil, invalid("%s can be at most %d", "size", most)
	}
	if in.Page > connect.CountTo/in.Size {
		return nil, invalid("only the first 10,000 records can be paged: narrow it down")
	}
	out := &connect.Ask{Call: restCall(c.op.Rest), Rows: c.rows, Where: fixedTests(c.op.Where), Filter: []connect.Test{}, Q: strings.TrimSpace(in.Q),
		Page: in.Page, Size: in.Size, Columns: c.titled(), Sort: in.Sort, Desc: in.Desc}
	if out.Q != "" {
		if out.Find = c.searched(); len(out.Find) == 0 || strings.Contains(out.Q, "\x00") || len(out.Q) > 1000 {
			return nil, untaken("q")
		}
		if _, ok := c.param("q", ""); !ok {
			return nil, untaken("q")
		}
		if len([]rune(out.Q)) < 2 {
			return nil, invalid("search for at least two characters")
		}
	}
	if len(in.Where) > 20 {
		return nil, untaken("where")
	}
	for _, w := range in.Where {
		x, err := c.wanted(w)
		if err != nil {
			return nil, err
		}
		out.Filter = append(out.Filter, x)
	}
	if in.Sort != "" && (!contains(c.op.Sort, in.Sort) || !c.reads(in.Sort)) {
		return nil, untaken(in.Sort)
	}
	if f := c.op.First; in.Sort == "" && f != nil && c.reads(f.Column) {
		out.Sort, out.Desc = f.Column, f.Desc
	}
	if out.Sort != "" {
		if _, ok := c.param("sort", ""); !ok {
			return nil, untaken(out.Sort)
		}
	}
	return out, nil
}

// RecordRows gives one page of a list.
func (s *Service) RecordRows(ctx context.Context, by Actor, name string, in RowsAsk) (any, error) {
	c, err := s.callFor(ctx, by, in.As, name, "list")
	if err != nil {
		return toldAs(ctx, err)
	}
	ask, err := c.asks(in)
	if err != nil {
		return nil, err
	}
	if err := s.watched(ctx, c); err != nil {
		return nil, err
	}
	var page *connect.Page
	err = s.readOutside(ctx, c, func(ctx context.Context, d connect.Driver, l *connect.Link, t *connect.Table) (err error) {
		page, err = d.List(ctx, l, t, ask)
		return err
	})
	if err != nil {
		return toldAs(ctx, err)
	}
	now := s.Now().UTC()
	out := &RowsAnswer{DataOutcome: DataOutcome{Outcome: "ok", At: &now}, Columns: c.shown(), Rows: []RowLine{}, Page: ask.Page, Size: ask.Size,
		More: page.More, Total: RowTotal{page.Total, page.How}}
	for i := range page.Rows {
		r := &page.Rows[i]
		x := RowLine{Title: c.title(r), Cells: []any{}}
		if x.Ref, err = s.rowRef(ctx, c.app.Key, c.t.Key, r.Key); err != nil {
			return nil, err
		}
		for _, k := range out.Columns {
			x.Cells = append(x.Cells, cellOf(linkedColumn(c.t, k), r.Cells[k]))
		}
		out.Rows = append(out.Rows, x)
	}
	used := slices.Concat(ask.Columns, []string{ask.Sort})
	if ask.Q != "" {
		used = append(used, ask.Find...)
	}
	for _, w := range ask.Filter {
		used = append(used, w.Column)
	}
	if err := s.viewed(ctx, c, used, "", len(out.Rows)); err != nil {
		return nil, err
	}
	return out, nil
}

// readOutside makes one call that only reads.
func (s *Service) readOutside(ctx context.Context, c *linkedCall, fn func(ctx context.Context, d connect.Driver, l *connect.Link, t *connect.Table) error) error {
	sh, err := s.shapeFor(ctx, c.src, c.t.Object)
	if err != nil {
		return err
	}
	return s.outside(ctx, c.src, c.name(), seconds(c.src.Limits.filled().ReadSeconds), false, func(ctx context.Context, d connect.Driver, l *connect.Link) error {
		return fn(ctx, d, l, outsideTable(c.t, sh))
	})
}

type RowAsk struct {
	Ref string `json:"ref"`
	As  string `json:"as"`
}

type RowAnswer struct {
	DataOutcome
	Row *RecordView `json:"row"`
}

// RecordView is one row as somebody may see it.
type RecordView struct {
	Ref   string         `json:"ref"`
	Seen  string         `json:"seen"`
	Title string         `json:"title"`
	Cells map[string]any `json:"cells"`
}

// view is what the operation that opens a row gives of it.
func (s *Service) view(ctx context.Context, open *linkedCall, r *connect.Row) (*RecordView, error) {
	ref, err := s.rowRef(ctx, open.app.Key, open.t.Key, r.Key)
	if err != nil {
		return nil, err
	}
	shown := open.shown()
	out := &RecordView{Ref: ref, Seen: s.sealSeen(ctx, open.app.Key, open.t, r, shown), Title: open.title(r), Cells: map[string]any{}}
	for _, k := range shown {
		out.Cells[k] = cellOf(linkedColumn(open.t, k), r.Cells[k])
	}
	return out, nil
}

// RecordRow opens one row.
func (s *Service) RecordRow(ctx context.Context, by Actor, name string, in RowAsk) (any, error) {
	c, err := s.callFor(ctx, by, in.As, name, "open")
	if err != nil {
		return toldAs(ctx, err)
	}
	key, err := s.openRef(ctx, c.app.Key, c.t, in.Ref)
	if err != nil {
		return nil, err
	}
	if err := s.watched(ctx, c); err != nil {
		return nil, err
	}
	var row *connect.Row
	err = s.readOutside(ctx, c, func(ctx context.Context, d connect.Driver, l *connect.Link, t *connect.Table) (err error) {
		row, err = d.Open(ctx, l, t, &connect.Ask{Call: restCall(c.op.Rest), Rows: c.rows, Where: fixedTests(c.op.Where), Key: key, Columns: c.titled()})
		return err
	})
	if err != nil {
		return toldAs(ctx, err)
	}
	row.Key = key // a link stays the same whatever the other side writes there
	now := s.Now().UTC()
	out := &RowAnswer{DataOutcome: DataOutcome{Outcome: "ok", At: &now}}
	if out.Row, err = s.view(ctx, c, row); err != nil {
		return nil, err
	}
	if err := s.viewed(ctx, c, c.titled(), s.rowMark(ctx, c.app.Key, c.t.Key, key), 1); err != nil {
		return nil, err
	}
	return out, nil
}

// ---- writing

type RunAsk struct {
	Request string         `json:"request"` // made by the page
	Ref     string         `json:"ref"`
	Seen    string         `json:"seen"`
	Values  map[string]any `json:"values"`
	Sure    bool           `json:"sure"`    // to remove
	Another bool           `json:"another"` // to add the same once more
	As      string         `json:"as"`
}

type RunAnswer struct {
	DataOutcome
	Row     *RecordView          `json:"row"`
	Again   bool                 `json:"again"`
	Fields  []connect.FieldFault `json:"fields,omitempty"`
	Now     *RecordView          `json:"now"`
	Columns []string             `json:"columns,omitzero"` // that differ from what was seen
	Request string               `json:"request,omitempty"`
	State   string               `json:"state,omitempty"`
}

// knownWrite ends a call because the same was asked before.
type knownWrite struct{ answer *RunAnswer }

func (k *knownWrite) Error() string { return "asked before: " + k.answer.Outcome }

// askedBefore answers a request that was sent already, as it ended.
func askedBefore(was *store.SourceCall) *RunAnswer {
	out := &RunAnswer{DataOutcome: outcomeOf(was), Again: true}
	if out.Outcome == "unknown" {
		out.Request = was.ID
	}
	return out
}

// sameAsk: a line is of this person and of the very same request.
func sameAsk(was, line *store.SourceCall) bool {
	return was.Person == line.Person && was.App == line.App && was.Op == line.Op && was.Same == line.Same
}

// stopped tells that something stands in the way of a write. But when this
// request went through before, whoever sends it again after a broken network is
// told that: "paused" would make them enter it a second time.
func (s *Service) stopped(ctx context.Context, c *linkedCall, in RunAsk, err error) (any, error) {
	var h *halt
	if c == nil || c.preview || !errors.As(err, &h) {
		return toldAs(ctx, err)
	}
	was, e := s.S.GetSourceCall(ctx, in.Request)
	if isNotFound(e) {
		return toldAs(ctx, err)
	}
	if e != nil {
		return nil, e
	}
	w := &connect.Change{Does: c.op.Does}
	if w.Does != "add" {
		if w.Key, e = s.openRef(ctx, c.app.Key, c.t, in.Ref); e != nil {
			return nil, e
		}
	}
	var bad []connect.FieldFault
	if w.Values, bad, e = c.typed(in.Values, nil); e != nil || len(bad) > 0 ||
		!sameAsk(was, &store.SourceCall{Person: c.by.ID, App: c.app.Key, Op: c.name(), Same: s.sameWrite(c, w)}) {
		return toldAs(ctx, err)
	}
	return askedBefore(was), nil
}

// valueIn turns what the page sent into a text; a code says what is wrong.
func valueIn(c *store.LinkedColumn, raw any) (v *string, code string) {
	switch x := raw.(type) {
	case nil:
		return nil, ""
	case bool:
		if t := strconv.FormatBool(x); c.Type == "yesno" {
			return &t, ""
		}
	case string:
		if x == "" && c.Type != "text" {
			return nil, ""
		}
		return &x, ""
	}
	return nil, "wrong-form"
}

func leastOf(a, b int) int {
	if a == 0 || b != 0 && b < a {
		return b
	}
	return a
}

var plainNumber = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// checked compares one value with what the column takes over there and with
// what the action asks for. Nothing is ever rounded or cut.
func checked(c *store.LinkedColumn, in *store.LinkedInput, sh *connect.ShapeColumn, v string) (text, code string, args map[string]string) {
	if sh == nil {
		sh = &connect.ShapeColumn{Found: connect.Found(c.Found)}
	}
	if strings.Contains(v, "\x00") {
		return "", "wrong-form", nil
	}
	if ordered(c) {
		v = strings.TrimSpace(v)
	}
	if n := c.Type == "number" || c.Type == "money"; n && !plainNumber.MatchString(v) {
		return "", "not-number", nil
	}
	text, ok := connect.Canon(c.Type, sh.Found.Zone, v)
	if !ok {
		return "", map[string]string{"number": "not-number", "money": "not-number", "date": "not-date", "time": "not-time"}[c.Type], nil
	}
	switch c.Type {
	case "number", "money":
		_, dec, _ := strings.Cut(text, ".")
		for _, d := range []*int{sh.Decimals, c.Decimals} {
			if d != nil && len(dec) > *d {
				return "", "too-exact", map[string]string{"decimals": itoa(leastDecimals(sh.Decimals, c.Decimals))}
			}
		}
		if past("number", sh.Least, text) || past("number", text, sh.Most) {
			return "", "too-large-number", nil
		}
	case "text":
		if most := leastOf(c.Found.Max, sh.Found.Max); most > 0 && len([]rune(v)) > most {
			return "", "too-long", map[string]string{"max": itoa(most)}
		}
	case "choice":
		if len(c.Options) > 0 && !slices.ContainsFunc(c.Options, func(o store.LinkedOption) bool { return o.Value == v }) || len(sh.Options) > 0 && !contains(sh.Options, v) {
			return "", "not-choice", nil
		}
	}
	if ordered(c) {
		if past(c.Type, in.Min, text) {
			return "", "too-small", map[string]string{"min": in.Min}
		}
		if past(c.Type, text, in.Max) {
			return "", "too-big", map[string]string{"max": in.Max}
		}
	}
	if c.Type == "number" || c.Type == "money" {
		text, _ = connect.Number(v) // its zeros stay
	}
	return text, "", nil
}

func leastDecimals(a, b *int) int {
	if a == nil || b != nil && *b < *a {
		return *b
	}
	return *a
}

// past: a comes after b, when both are there.
func past(typ, a, b string) bool {
	if typ != "date" && typ != "time" {
		a, _ = connect.Canon("number", false, a)
		b, _ = connect.Canon("number", false, b)
	}
	return a != "" && b != "" && connect.Compare(typ, a, b) > 0
}

// typed checks everything a person gave, and finds all that is wrong at once.
func (c *linkedCall) typed(in map[string]any, sh *connect.Shape) (map[string]*string, []connect.FieldFault, error) {
	inputs := map[string]bool{}
	for _, x := range c.op.Inputs {
		inputs[x.Column] = c.sees(x.Column)
	}
	for k := range in {
		if !inputs[k] {
			return nil, nil, untaken(k)
		}
	}
	out, bad := map[string]*string{}, []connect.FieldFault{}
	for i := range c.op.Inputs {
		x := &c.op.Inputs[i]
		if !inputs[x.Column] {
			continue
		}
		col := linkedColumn(c.t, x.Column)
		raw, sent := in[x.Column]
		v, code := valueIn(col, raw)
		var args map[string]string
		if code == "" && (v == nil || *v == "") {
			if x.Needed && (sent || c.op.Does == "add") {
				code = "needed"
			}
		} else if code == "" {
			var h *connect.ShapeColumn
			if sh != nil {
				h = shapeColumn(sh, thereOf(col))
			}
			*v, code, args = checked(col, x, h, *v)
		}
		if code != "" {
			bad = append(bad, connect.FieldFault{Column: x.Column, Code: code, Args: args})
		} else if sent {
			out[x.Column] = v
		}
	}
	return out, bad, nil
}

// RecordRun adds, changes or removes one row, once.
func (s *Service) RecordRun(ctx context.Context, by Actor, name string, in RunAsk) (any, error) {
	if !requestForm.MatchString(in.Request) {
		return nil, invalid("unknown request %q", in.Request)
	}
	c, err := s.callFor(ctx, by, in.As, name, "add", "change", "remove")
	if err != nil {
		return s.stopped(ctx, c, in, err)
	}
	sh, err := s.shapeFor(ctx, c.src, c.t.Object)
	if err != nil {
		return s.stopped(ctx, c, in, err)
	}
	w := &connect.Change{Does: c.op.Does, Call: restCall(c.op.Rest), Once: in.Request, Rows: c.rows}
	if w.Does != "add" {
		if w.Key, err = s.openRef(ctx, c.app.Key, c.t, in.Ref); err != nil {
			return nil, err
		}
		w.Where = fixedTests(c.op.Where)
	}
	var bad []connect.FieldFault
	if w.Values, bad, err = c.typed(in.Values, sh); err != nil {
		return nil, err
	}
	if w.Set, err = s.setValues(ctx, c); err != nil {
		return s.stopped(ctx, c, in, err)
	}
	if len(bad) > 0 {
		return &RunAnswer{DataOutcome: DataOutcome{Outcome: "check"}, Fields: bad}, nil
	}
	if w.Does == "remove" && !in.Sure {
		return nil, invalid("removing has to be confirmed")
	}
	if w.Does == "change" && len(c.op.Inputs) > 0 && in.Seen == "" {
		return nil, invalid("open the record before you change it")
	}
	if in.Seen != "" && w.Does != "add" {
		seen, err := s.openSeen(ctx, c.app.Key, c.t, w.Key, in.Seen)
		if err != nil {
			return nil, err
		}
		w.Etag = seen.Etag
		for i := range c.t.Columns {
			if k := c.t.Columns[i].Key; seen.Cols[k] != "" {
				w.Seen = append(w.Seen, k)
			}
		}
		w.Differs = func(now *connect.Row) []string { return s.differs(c.t, seen, now) }
	}
	open, err := s.openToo(ctx, c)
	if err != nil {
		return nil, err
	}
	if o := openOf(c.t); c.src.Place.Kind == "rest" && opensFirst(c.op) {
		if o == nil || o.Rest == nil {
			return toldAs(ctx, halted("broken", "other-shape"))
		}
		w.Open = restCall(o.Rest)
	}
	if c.preview {
		return &RunAnswer{DataOutcome: DataOutcome{Outcome: "rehearsed"}}, nil
	}
	if open != nil {
		w.Back = &connect.Back{Columns: open.titled(), Where: fixedTests(open.op.Where)}
	}
	return s.write(ctx, c, open, w, sh, in)
}

// write asks once. From the moment the line stands, whatever happens is told
// by it; the browser may go away.
func (s *Service) write(ctx context.Context, c, open *linkedCall, w *connect.Change, sh *connect.Shape, in RunAsk) (any, error) {
	line := &store.SourceCall{ID: in.Request, At: s.Now().UTC(), App: c.app.Key, Rel: c.rel, Op: c.name(), Does: w.Does, Source: c.src.ID, Person: c.by.ID,
		Same: s.sameWrite(c, w), State: "asked"}
	var row *connect.Row
	began, went := false, false
	err := s.outside(ctx, c.src, c.name(), seconds(c.src.Limits.filled().WriteSeconds), true, func(ctx context.Context, d connect.Driver, l *connect.Link) (err error) {
		if err := s.begin(ctx, c, line, w, in.Another); err != nil {
			return ours{err}
		}
		began = true
		row, err = d.Write(ctx, l, outsideTable(c.t, sh), w, func(proof []byte) error {
			line.State, line.Proof = "sent", proof
			ok, err := s.S.MoveSourceCall(ctx, line, "asked")
			if err != nil {
				slog.ErrorContext(ctx, "a write to a system outside could not be written down", "request", line.ID, "err", err)
			}
			if err != nil || !ok {
				return halted("notsaved", "")
			}
			went = true
			return nil
		})
		return err
	})
	if !began {
		return s.stopped(ctx, c, in, err)
	}
	return s.end(context.WithoutCancel(ctx), c, open, w, line, row, went, err), nil
}

func (s *Service) sameWrite(c *linkedCall, w *connect.Change) string {
	key, _ := json.Marshal(w.Key)
	values, _ := json.Marshal(w.Values)
	return fmt.Sprintf("%x", macOf(s.dataKeys()[0].use("same write"), c.app.Key, c.name(), string(key), string(values))[:16])
}

// begin writes down that somebody asks, before anything is sent. A double
// press in two windows is one of them asking and the other being told.
func (s *Service) begin(ctx context.Context, c *linkedCall, line *store.SourceCall, w *connect.Change, another bool) error {
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "sourcecall "+line.Person+" "+line.Op); err != nil {
			return err
		}
		was, err := s.S.GetSourceCall(ctx, line.ID)
		if err == nil {
			if !sameAsk(was, line) {
				return conflict("this request was used for something else")
			}
			return &knownWrite{askedBefore(was)}
		}
		if !isNotFound(err) {
			return err
		}
		if line.Does == "add" && !another {
			was, err := s.S.SameSourceCall(ctx, line.Person, line.Op, line.Same, s.Now().Add(-sameWithin))
			if err == nil {
				state := was.State
				if was.SettledAs == "saved" {
					state = "done"
				} else if state == "asked" {
					state = "sent"
				}
				return &knownWrite{&RunAnswer{DataOutcome: DataOutcome{Outcome: "twice", At: &was.At}, Request: was.ID, State: state}}
			}
			if !isNotFound(err) {
				return err
			}
		}
		names := keysOf(keyed(w.Values, w.Set))
		if err := s.audit(ctx, c.by, "source.ask", "source", line.Source, map[string]any{"request": line.ID, "op": line.Op, "release": line.Rel,
			"row": s.rowMark(ctx, line.App, c.t.Key, w.Key), "columns": names}); err != nil {
			return err
		}
		err = s.S.AddSourceCall(ctx, line)
		if errors.Is(err, store.ErrExists) {
			return conflict("this request was used for something else")
		}
		return err
	})
}

func keyed(ms ...map[string]*string) map[string]bool {
	out := map[string]bool{}
	for _, m := range ms {
		for k := range m {
			out[k] = true
		}
	}
	return out
}

// endStates are the states a line ends in, by outcome; the others: failed.
var endStates = map[string]string{"done": "done", "refused": "refused", "gone": "refused", "changed": "changed", "unknown": "unknown"}

// end writes down what became of a write and tells the person. When that
// cannot be written down, the answer is still the true one, but without what
// stands over there, and the sweeper ends the line.
func (s *Service) end(ctx context.Context, c, open *linkedCall, w *connect.Change, line *store.SourceCall, row *connect.Row, went bool, err error) *RunAnswer {
	now, out := s.Now().UTC(), &RunAnswer{}
	var h *halt
	switch {
	case err == nil:
		if out.Outcome = "done"; !went {
			out.Code = "nothing"
		}
	case errors.As(err, &h):
		out.DataOutcome = h.DataOutcome
	default:
		out.Outcome, out.Reference = "broken", newReference()
		slog.ErrorContext(ctx, "a write to a system outside went wrong", "request", line.ID, "ref", out.Reference, "err", fmt.Sprintf("%T", err))
	}
	out.At = &now
	if line.State = endStates[out.Outcome]; line.State == "" {
		line.State = "failed"
	}
	line.Code, line.Ref, line.EndedAt = strings.TrimSpace(out.Outcome+" "+out.Code), out.Reference, &now
	if line.State == "unknown" {
		out.Request = line.ID
		line.LookAt = nextLook(line, now)
	}
	var seen *connect.Row
	switch out.Outcome {
	case "done":
		if open != nil && row != nil {
			if out.Row, err = s.view(ctx, open, row); err == nil {
				seen = row
			}
		}
	case "changed":
		out.Columns = []string{}
		if now := h.fault.Now; open != nil && now != nil {
			if out.Now, err = s.view(ctx, open, now); err == nil {
				seen, out.Columns = now, only(h.fault.Differ, func(k string) bool { return contains(open.shown(), k) })
			}
		}
	case "refused":
		out.Fields = slices.DeleteFunc(slices.Clone(h.fields()), func(f connect.FieldFault) bool {
			return !c.sees(f.Column) || !slices.ContainsFunc(c.op.Inputs, func(x store.LinkedInput) bool { return x.Column == f.Column })
		})
	}
	for try := range 3 {
		time.Sleep(time.Duration(try*try) * 100 * time.Millisecond)
		if err = s.endLine(ctx, open, w, line, seen); err == nil {
			hush(ctx, &out.DataOutcome)
			return out
		}
	}
	slog.ErrorContext(ctx, "the end of a write to a system outside could not be written down", "request", line.ID, "state", line.State, "err", err)
	if out.Row, out.Now = nil, nil; out.Columns != nil {
		out.Columns = []string{}
	}
	hush(ctx, &out.DataOutcome)
	return out
}

func (h *halt) fields() []connect.FieldFault {
	if h.fault == nil {
		return nil
	}
	return h.fault.Fields
}

func (s *Service) endLine(ctx context.Context, open *linkedCall, w *connect.Change, line *store.SourceCall, seen *connect.Row) error {
	ctx, cancel := context.WithTimeout(ctx, tellTime)
	defer cancel()
	return s.tx(ctx, func(ctx context.Context) error {
		data := map[string]any{"request": line.ID, "op": line.Op, "code": line.Code, "reference": line.Ref}
		table, _, _ := strings.Cut(line.Op, ".")
		key := w.Key
		if seen != nil {
			key = seen.Key
		}
		if mark := s.rowMark(ctx, line.App, table, key); mark != "" {
			data["row"] = mark
		}
		by := Actor{ID: line.Person}
		if err := s.audit(ctx, by, "source."+line.State, "source", line.Source, data); err != nil {
			return err
		}
		if seen != nil {
			if columns := open.personal(open.titled()); len(columns) > 0 {
				if err := s.audit(ctx, by, "source.view", "source", line.Source, viewData(open, columns, s.rowMark(ctx, line.App, table, key), 1)); err != nil {
					return err
				}
			}
		}
		_, err := s.S.MoveSourceCall(ctx, line, "asked", "sent", "unknown")
		return err
	})
}

// outcomeOf is what a line says to the person who sent it.
func outcomeOf(c *store.SourceCall) DataOutcome {
	at := c.At
	if c.EndedAt != nil {
		at = *c.EndedAt
	}
	out := DataOutcome{Outcome: "notsaved", At: &at}
	switch {
	case c.SettledAs == "saved":
		out.Outcome = "done"
	case c.SettledAs != "":
	case c.State == "asked" || c.State == "sent":
		out.Outcome, out.Code = "busy", "underway"
	case c.State == "done":
		out.Outcome = "done"
	case c.State == "unknown":
		out.Outcome, out.Reference = "unknown", c.Ref
	}
	return out
}

// mineOnly is a write of this person; the others are not there for them.
func (s *Service) mineOnly(ctx context.Context, by Actor, request string) (*store.SourceCall, error) {
	if err := s.staffOnly(by); err != nil {
		return nil, err
	}
	c, err := s.S.GetSourceCall(ctx, request)
	if err == nil && c.Person != by.ID {
		err = store.ErrNotFound
	}
	return c, err
}

// LookAtWrite says what became of a write, and asks over there when nobody knows.
func (s *Service) LookAtWrite(ctx context.Context, by Actor, request string) (*DataOutcome, error) {
	c, err := s.mineOnly(ctx, by, request)
	if err != nil {
		return nil, err
	}
	if c.State == "unknown" && c.SettledAs == "" && len(c.Proof) > 0 {
		if _, _, err := s.askFate(ctx, c); err != nil {
			return nil, err
		}
		if c, err = s.S.GetSourceCall(ctx, request); err != nil {
			return nil, err
		}
	}
	out := outcomeOf(c)
	return &out, nil
}

// SettleOwnWrite writes down what somebody saw over there of their own write.
func (s *Service) SettleOwnWrite(ctx context.Context, by Actor, request string, saved bool) (*DataOutcome, error) {
	if _, err := s.mineOnly(ctx, by, request); err != nil {
		return nil, err
	}
	c, err := s.settle(ctx, by, request, saved, "")
	if err != nil {
		return nil, err
	}
	out := outcomeOf(c)
	return &out, nil
}
