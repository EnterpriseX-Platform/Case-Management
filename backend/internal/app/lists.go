package app

// Lists: what people choose from in many forms (provinces, kinds of budget,
// strategies ...), kept in one place by those who know it. A form names the
// list, so a new entry is offered everywhere at once, and one that is switched
// off stays readable on the cases that have it.
//
// The list itself is one record, its entries another: a list is read far more
// often than it changes, so the entries stay in memory until the list has a
// new stamp (Rev).

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const (
	MaxListEntries = 20000
	maxListColumns = 20
	listPage       = 100
)

// List is a register of entries with columns of its own.
type List struct {
	ID      string       `json:"id,omitempty"`
	Key     string       `json:"key"`
	Name    string       `json:"name"`
	Note    string       `json:"note,omitempty"`
	Columns []ListColumn `json:"columns"`
	// Valid says how it is written when an entry is in use: "" (not at all),
	// "date" or "year" (budget years).
	Valid string `json:"valid,omitempty"`
	// Parent is the list whose entries those of this one belong to.
	Parent string `json:"parent,omitempty"`
	// Open says who may ask for its choices: everybody who is signed in (true),
	// or only through a form or a list of cases they may open (false). Not said:
	// everybody, as lists were before this could be said.
	Open    *bool     `json:"open,omitempty"`
	Keepers []string  `json:"keepers,omitempty"` // people who look after the entries
	Rev     string    `json:"rev"`
	Count   int       `json:"count"`
	Off     int       `json:"off"` // of them switched off
	At      time.Time `json:"updatedAt"`
	By      string    `json:"updatedBy,omitempty"`
}

// ListColumn is one thing the list tells about each entry.
type ListColumn struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Type    string   `json:"type"` // text | number | date | choice
	Options []string `json:"options,omitempty"`
	// Give: a form may bring it along with a choice. As soon as one column says
	// so, the others are read only by who looks after the list.
	Give bool `json:"give,omitempty"`
}

// ListEntry is one line. Its code never changes: cases hold it.
type ListEntry struct {
	Code   string         `json:"code"`
	Label  string         `json:"label"`
	Parent string         `json:"parent,omitempty"` // code in the parent list
	Off    bool           `json:"off,omitempty"`
	From   string         `json:"from,omitempty"` // yyyy-mm-dd, or a budget year
	To     string         `json:"to,omitempty"`
	Values map[string]any `json:"values,omitempty"`
}

type listRows struct {
	Rev  string      `json:"rev"`
	Rows []ListEntry `json:"rows"`
}

// listData is a list as it is kept in memory. Nobody changes it: who edits
// the entries works on a copy.
type listData struct {
	rev  string
	rows []ListEntry
	at   map[string]int
	fold map[string]int // by the code in small letters: "a1" and "A1" are too alike to be two
	low  []string       // code and name in small letters, to search in
}

func newListData(rev string, rows []ListEntry) *listData {
	d := &listData{rev: rev, rows: rows, at: make(map[string]int, len(rows)), fold: make(map[string]int, len(rows)), low: make([]string, len(rows))}
	for i, e := range rows {
		d.at[e.Code], d.fold[strings.ToLower(e.Code)] = i, i
		d.low[i] = strings.ToLower(e.Label + "\x00" + e.Code)
	}
	return d
}

func (d *listData) get(code string) *ListEntry {
	if i, ok := d.at[code]; ok {
		return &d.rows[i]
	}
	return nil
}

// listStore is what the service remembers of lists between requests.
type listStore struct {
	mu   sync.Mutex
	data map[string]*listData       // tenant and list
	vers map[string]*versionChoices // tenant and published version
	// asked are the questions of its forms (askedIn), by the same
	asked map[string][]store.DataField
}

// list reads a list with its entries.
func (s *Service) list(ctx context.Context, key string) (*List, *listData, error) {
	for try := 0; ; try++ {
		var l List
		if err := s.S.GetDoc(ctx, "list", key, &l); err != nil {
			return nil, nil, err
		}
		k := s.tkey(ctx, key)
		s.lists.mu.Lock()
		d := s.lists.data[k]
		s.lists.mu.Unlock()
		if d != nil && d.rev == l.Rev {
			return &l, d, nil
		}
		var raw listRows
		if err := s.S.GetDoc(ctx, "listrows", key, &raw); err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, nil, err
		}
		if raw.Rev != l.Rev && try < 3 { // changed between the two questions
			continue
		}
		d = newListData(raw.Rev, raw.Rows)
		s.lists.mu.Lock()
		if s.lists.data == nil || len(s.lists.data) > 500 {
			s.lists.data = map[string]*listData{}
		}
		s.lists.data[k] = d
		s.lists.mu.Unlock()
		return &l, d, nil
	}
}

// putList stores a list and its entries under a new stamp.
func (s *Service) putList(ctx context.Context, by Actor, l *List, rows []ListEntry) error {
	l.Rev, l.At, l.By = id.New(), s.Now(), by.ID
	l.Count, l.Off = len(rows), 0
	for _, e := range rows {
		if e.Off {
			l.Off++
		}
	}
	if err := s.S.PutDoc(ctx, "listrows", l.Key, listRows{Rev: l.Rev, Rows: rows}); err != nil {
		return err
	}
	l.ID = "" // the store gives it
	if err := s.S.PutDoc(ctx, "list", l.Key, l); err != nil {
		return err
	}
	s.flushIDs(ctx, store.KindList)
	l.ID = s.ID(ctx, store.KindList, l.Key)
	return nil
}

// ---- who may do what

// mayKeep: administrators, and the people the list names.
func mayKeep(by Actor, l *List) bool {
	return !by.Preview && !by.External() && (by.Has(RoleAdmin) || by.ID != "" && contains(l.Keepers, by.ID))
}

// mayShape: how the list is made. An app builder shapes the lists they keep.
func mayShape(by Actor, l *List) bool {
	return mayKeep(by, l) && by.Has(RoleDesigner)
}

func maySeeList(by Actor, l *List) bool { return by.Has(RoleDesigner) || mayKeep(by, l) }

// KeepsLists reports whether the person looks after a list.
func (s *Service) KeepsLists(ctx context.Context, by Actor) bool {
	if by.Has(RoleDesigner) {
		return true
	}
	ls, err := docs[List](ctx, s, "list", "")
	return err == nil && slices.ContainsFunc(ls, func(l *List) bool { return mayKeep(by, l) })
}

// ListInfo is a list as the register shows it.
type ListInfo struct {
	*List
	ParentName string            `json:"parentName,omitempty"`
	MayKeep    bool              `json:"mayKeep"`
	MayShape   bool              `json:"mayShape"`
	People     map[string]string `json:"people,omitempty"`
}

func (s *Service) listInfo(ctx context.Context, by Actor, l *List) *ListInfo {
	out := &ListInfo{List: l, MayKeep: mayKeep(by, l), MayShape: mayShape(by, l)}
	if l.Columns == nil {
		l.Columns = []ListColumn{}
	}
	if l.Parent != "" {
		var p List
		out.ParentName = l.Parent
		if s.S.GetDoc(ctx, "list", l.Parent, &p) == nil {
			out.ParentName = p.Name
		}
	}
	return out
}

// Lists are those the person builds with or looks after.
func (s *Service) Lists(ctx context.Context, by Actor) ([]*ListInfo, error) {
	ls, err := docs[List](ctx, s, "list", "")
	if err != nil {
		return nil, err
	}
	out := []*ListInfo{}
	for _, l := range ls {
		if maySeeList(by, l) {
			out = append(out, s.listInfo(ctx, by, l))
		}
	}
	slices.SortStableFunc(out, func(a, b *ListInfo) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (s *Service) seeList(ctx context.Context, by Actor, key string) (*List, *listData, error) {
	l, d, err := s.list(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	if !maySeeList(by, l) {
		return nil, nil, ErrForbidden
	}
	return l, d, nil
}

// List is one list, for who may open it.
func (s *Service) List(ctx context.Context, by Actor, key string) (*ListInfo, error) {
	l, _, err := s.seeList(ctx, by, key)
	if err != nil {
		return nil, err
	}
	out := s.listInfo(ctx, by, l)
	out.People = s.People(ctx, append([]string{l.By}, l.Keepers...)...)
	return out, nil
}

// ---- how a list is made

// SaveList makes a list or changes how it is made; rev is the stamp of the
// list that was on the screen ("" for a new one).
func (s *Service) SaveList(ctx context.Context, by Actor, key, rev string, in List) (*ListInfo, error) {
	if !by.Has(RoleDesigner) || by.Preview || by.External() {
		return nil, ErrForbidden
	}
	in.Key, in.By = key, by.ID
	var out *List
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "list "+key); err != nil {
			return err
		}
		was, d, err := s.list(ctx, key)
		switch {
		case isNotFound(err) && rev == "":
			if !keyRe.MatchString(key) || len(key) > 64 {
				return invalid("key %q must be an identifier", key)
			}
			d = newListData("", nil)
			if !by.Has(RoleAdmin) && !contains(in.Keepers, by.ID) {
				in.Keepers = append(in.Keepers, by.ID) // who builds it looks after it
			}
			if in.Open == nil {
				in.Open = new(bool) // a new list is read only where it is asked for
			}
		case err != nil:
			return err
		case rev == "":
			return conflict("there is already a list with this key")
		case !mayShape(by, was):
			return ErrForbidden
		case was.Rev != rev:
			return conflict("somebody else changed this list in the meantime: load it again")
		}
		rows := slices.Clone(d.rows)
		if err := s.shapeList(ctx, &in, was, rows); err != nil {
			return err
		}
		if err := s.putList(ctx, by, &in, rows); err != nil {
			return err
		}
		out = &in
		return s.audit(ctx, by, "list.save", "list", listRef(key), map[string]any{"name": in.Name, "columns": len(in.Columns), "parent": in.Parent, "valid": in.Valid, "keepers": in.Keepers, "open": in.Open, "new": was == nil})
	})
	if err != nil {
		return nil, err
	}
	info := s.listInfo(ctx, by, out)
	info.People = s.People(ctx, append([]string{out.By}, out.Keepers...)...)
	return info, nil
}

func listRef(key string) string { return "list/" + key }

// the headings of the fixed columns in files; a column may not take their name
var fixedHeads = map[string][]string{
	"code": {"รหัส", "Code"}, "label": {"ชื่อ", "Name", "label"}, "parent": {"อยู่ภายใต้ (รหัส)", "Belongs to (code)", "อยู่ภายใต้", "Belongs to", "parent"},
	"active": {"ใช้งาน", "Active"}, "from": {"ใช้ได้ตั้งแต่", "Valid from", "from"}, "to": {"ใช้ได้ถึง", "Valid to", "to"},
	"why": {"เหตุผลที่ไม่รับ", "Reason refused"},
}

// fixedHead finds the fixed column a heading of a file means.
func fixedHead(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	for k, names := range fixedHeads {
		for _, n := range names {
			if h == strings.ToLower(n) {
				return k
			}
		}
	}
	return ""
}

// shapeList checks how a list is made, and that the entries there are fit it.
func (s *Service) shapeList(ctx context.Context, l, was *List, rows []ListEntry) error {
	l.Name, l.Note = strings.TrimSpace(l.Name), strings.TrimSpace(l.Note)
	if l.Name == "" {
		return invalid("give the list a name")
	}
	if l.Valid != "" && l.Valid != "date" && l.Valid != "year" {
		return invalid("say with dates or with budget years when an entry is valid")
	}
	if len(l.Columns) > maxListColumns {
		return invalid("a list has at most %d columns", maxListColumns)
	}
	seen := map[string]bool{}
	for i := range l.Columns {
		c := &l.Columns[i]
		c.Name = strings.TrimSpace(c.Name)
		name := strings.ToLower(c.Name)
		switch {
		case c.Name == "":
			return invalid("column %d needs a name", i+1)
		case !keyRe.MatchString(c.Key) || seen["key "+c.Key]:
			return invalid("the column %q needs a key of its own", c.Name)
		case seen[name] || fixedHead(name) != "":
			return invalid("there is already a column %q", c.Name)
		case !contains([]string{"text", "number", "date", "choice"}, c.Type):
			return invalid("the column %q: choose what it holds", c.Name)
		}
		seen["key "+c.Key], seen[name] = true, true
		var opts []string
		for _, o := range c.Options {
			if o = strings.TrimSpace(o); o != "" && !contains(opts, o) {
				opts = append(opts, o)
			}
		}
		c.Options = opts
		if c.Type != "choice" {
			c.Options = nil
		} else if len(opts) == 0 {
			return invalid("the column %q needs its choices", c.Name)
		}
	}
	var keepers []string
	for _, k := range l.Keepers {
		if contains(keepers, k) {
			continue
		}
		if k != l.By && (was == nil || !contains(was.Keepers, k)) { // who makes it may have no profile yet
			if _, err := s.S.GetUser(ctx, k); isNotFound(err) {
				return invalid("%q is nobody here: choose the person again", k)
			} else if err != nil {
				return err
			}
		}
		keepers = append(keepers, k)
	}
	l.Keepers = keepers
	for at, hops := l.Parent, 0; at != ""; hops++ {
		if at == l.Key || hops > 20 {
			return invalid("a list cannot belong to itself")
		}
		var p List
		if err := s.S.GetDoc(ctx, "list", at, &p); err != nil {
			return invalid("the list its entries belong to is not there")
		}
		at = p.Parent
	}
	if was == nil {
		return nil
	}
	for i := range rows {
		e := &rows[i]
		if l.Parent != was.Parent {
			e.Parent = ""
		}
		if l.Valid != was.Valid {
			e.From, e.To = "", ""
		}
		if len(e.Values) == 0 {
			continue
		}
		vals := map[string]any{}
		for _, c := range l.Columns {
			v, why := c.value(e.Values[c.Key])
			if why != nil {
				return invalid("%s: %q does not fit the column %q any more: change it first", e.Label, fmt.Sprint(e.Values[c.Key]), c.Name)
			}
			if v != nil {
				vals[c.Key] = v
			}
		}
		e.Values = vals
	}
	return nil
}

// DeleteList takes away a list nothing uses.
func (s *Service) DeleteList(ctx context.Context, by Actor, key string) error {
	defer s.flushIDs(ctx, store.KindList)
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "list "+key); err != nil {
			return err
		}
		l, _, err := s.list(ctx, key)
		if err != nil {
			return err
		}
		if !mayShape(by, l) {
			return ErrForbidden
		}
		us, err := s.listUses(ctx, key, true)
		if err != nil {
			return err
		}
		if len(us) > 0 {
			return conflict("the list is used in %s: switch off its entries instead", us[0].Name)
		}
		if err := s.S.DeleteDoc(ctx, "list", key); err != nil {
			return err
		}
		if err := s.S.DeleteDoc(ctx, "listrows", key); err != nil {
			return err
		}
		return s.audit(ctx, by, "list.delete", "list", listRef(key), map[string]any{"name": l.Name, "entries": l.Count})
	})
}

// ---- the entries

// EntryFilter picks entries for the table of the register.
type EntryFilter struct {
	Q      string
	Parent string
	State  string // "" all, "on" (can be chosen today), "off"
	Page   int    // from 0
}

type EntryPage struct {
	Items   []ListEntry       `json:"items"`
	Total   int               `json:"total"`
	Size    int               `json:"size"`
	Parents map[string]string `json:"parents,omitempty"` // names of the entries these belong to
}

func (s *Service) Entries(ctx context.Context, by Actor, key string, f EntryFilter) (*EntryPage, error) {
	l, d, err := s.seeList(ctx, by, key)
	if err != nil {
		return nil, err
	}
	out := &EntryPage{Items: []ListEntry{}, Size: listPage}
	q, now := strings.ToLower(strings.TrimSpace(f.Q)), s.today(ctx)
	for i, e := range d.rows {
		if q != "" && !strings.Contains(d.low[i], q) || f.Parent != "" && e.Parent != f.Parent {
			continue
		}
		if f.State != "" && (e.inUse(l, now, 0)) != (f.State == "on") {
			continue
		}
		if out.Total++; out.Total > f.Page*listPage && len(out.Items) < listPage {
			out.Items = append(out.Items, e)
		}
	}
	if l.Parent != "" {
		out.Parents = map[string]string{}
		if _, pd, err := s.list(ctx, l.Parent); err == nil {
			for _, e := range out.Items {
				if p := pd.get(e.Parent); p != nil {
					out.Parents[e.Parent] = p.Label
				}
			}
		}
	}
	return out, nil
}

// today is the day it is at the office.
func (s *Service) today(ctx context.Context) time.Time { return s.Now().In(s.localZone(ctx)) }

// commonYear writes a year of either calendar as the platform keeps it.
func commonYear(y int) int {
	if y > 2400 {
		return y - 543
	}
	return y
}

// inUse reports whether an entry can be chosen; year is the budget year of
// the case (0: that of today).
func (e *ListEntry) inUse(l *List, today time.Time, year int) bool {
	if e.Off {
		return false
	}
	switch l.Valid {
	case "date":
		d := today.Format(time.DateOnly)
		return (e.From == "" || e.From <= d) && (e.To == "" || d <= e.To)
	case "year":
		if year == 0 {
			year = budgetYear(today)
		}
		y := commonYear(year)
		from, _ := strconv.Atoi(e.From)
		to, _ := strconv.Atoi(e.To)
		return (from == 0 || from <= y) && (to == 0 || y <= to)
	}
	return true
}

var entryCode = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{M}\p{N} ._/()-]{0,63}$`)

type refusal = store.Text // why a line is refused, in both languages

func because(th, en string, a ...any) *refusal {
	if len(a) > 0 {
		th, en = fmt.Sprintf(th, a...), fmt.Sprintf(en, a...)
	}
	return &refusal{Th: th, En: en}
}

// readDay reads a day as people and spreadsheets write it.
func readDay(x string) (string, bool) {
	x = strings.TrimSpace(x)
	if i := strings.IndexAny(x, "T "); i == 10 {
		x = x[:10]
	}
	for _, f := range []string{time.DateOnly, "2/1/2006", "2-1-2006", "2.1.2006", "01-02-06"} { // the last is how a sheet writes its own dates
		if t, err := time.Parse(f, x); err == nil {
			if t.Year() > 2400 {
				t = time.Date(t.Year()-543, t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			}
			return t.Format(time.DateOnly), true
		}
	}
	// 29 February of a Buddhist year is no day of the same number in the common one
	if p := strings.FieldsFunc(x, func(r rune) bool { return strings.ContainsRune("/-.", r) }); len(p) == 3 && len(p[2]) == 4 {
		if y, err := strconv.Atoi(p[2]); err == nil && y > 2400 {
			if t, err := time.Parse("2/1/2006", p[0]+"/"+p[1]+"/"+strconv.Itoa(y-543)); err == nil {
				return t.Format(time.DateOnly), true
			}
		}
	}
	return "", false
}

// value reads what an entry says in a column; nil when it says nothing.
func (c *ListColumn) value(v any) (any, *refusal) {
	if n, ok := number(v); ok && c.Type == "number" {
		return n, nil
	}
	x := ""
	if v != nil {
		if n, ok := number(v); ok {
			x = strconv.FormatFloat(n, 'f', -1, 64)
		} else {
			x = strings.TrimSpace(fmt.Sprint(v))
		}
	}
	if x == "" {
		return nil, nil
	}
	switch c.Type {
	case "number":
		n, err := strconv.ParseFloat(strings.ReplaceAll(x, ",", ""), 64)
		if err != nil || n != n || n > 1e300 || n < -1e300 {
			return nil, because("“%s” ไม่ใช่ตัวเลข: %s", "%q is not a number: %s", x, c.Name)
		}
		return n, nil
	case "date":
		d, ok := readDay(x)
		if !ok {
			return nil, because("“%s” ไม่ใช่วันที่: %s", "%q is not a date: %s", x, c.Name)
		}
		return d, nil
	case "choice":
		for _, o := range c.Options {
			if strings.EqualFold(o, x) {
				return o, nil
			}
		}
		return nil, because("“%s” ไม่มีในตัวเลือกของ %s", "%q is not a choice of %s", x, c.Name)
	}
	if len([]rune(x)) > 2000 {
		return nil, because("%s ยาวเกินไป", "%s is too long", c.Name)
	}
	return x, nil
}

// checkEntry puts an entry right, or says why it cannot be.
func checkEntry(l *List, parents *listData, e *ListEntry) *refusal {
	e.Code, e.Label = strings.TrimSpace(e.Code), strings.TrimSpace(e.Label)
	switch {
	case e.Label == "":
		return because("ต้องมีชื่อ", "needs a name")
	case len([]rune(e.Label)) > 500:
		return because("ชื่อยาวเกินไป", "the name is too long")
	case !entryCode.MatchString(e.Code):
		return because("รหัส “%s” ใช้ไม่ได้ ใช้ตัวอักษร ตัวเลข จุด ขีด ไม่เกิน 64 ตัว", "the code %q cannot be used: letters, digits, dots and dashes, at most 64", e.Code)
	}
	if e.Parent = strings.TrimSpace(e.Parent); l.Parent == "" {
		e.Parent = ""
	} else if e.Parent == "" {
		return because("ต้องบอกว่าอยู่ภายใต้รายการใด", "say what it belongs to")
	} else if parents == nil || parents.get(e.Parent) == nil {
		return because("ไม่มีรายการ “%s” ให้อยู่ภายใต้", "there is no entry %q to belong to", e.Parent)
	}
	switch l.Valid {
	case "":
		e.From, e.To = "", ""
	default:
		for _, x := range []*string{&e.From, &e.To} {
			if *x = strings.TrimSpace(*x); *x == "" {
				continue
			}
			if l.Valid == "year" {
				y, err := strconv.Atoi(*x)
				if y = commonYear(y); err != nil || y < 1900 || y > 2400 {
					return because("“%s” ไม่ใช่ปีงบประมาณ", "%q is not a budget year", *x)
				}
				*x = strconv.Itoa(y)
			} else if d, ok := readDay(*x); ok {
				*x = d
			} else {
				return because("“%s” ไม่ใช่วันที่", "%q is not a date", *x)
			}
		}
		if e.From != "" && e.To != "" && e.To < e.From {
			return because("วันสิ้นสุดอยู่ก่อนวันเริ่มใช้", "it ends before it starts")
		}
	}
	vals := map[string]any{}
	for i := range l.Columns {
		c := &l.Columns[i]
		v, w := c.value(e.Values[c.Key])
		if w != nil {
			return w
		}
		if v != nil {
			vals[c.Key] = v
		}
	}
	if e.Values = vals; len(vals) == 0 {
		e.Values = nil
	}
	return nil
}

// nextCode is a free number for an entry nobody gave a code.
func nextCode(fold map[string]int, from *int) string {
	for {
		*from++
		c := fmt.Sprintf("%03d", *from)
		if _, taken := fold[c]; !taken {
			return c
		}
	}
}

// EntryChange is one line of the table: what it was (nil: it is new) and what
// it is to be (nil: it is taken out).
type EntryChange struct {
	Was *ListEntry `json:"was,omitempty"`
	Now *ListEntry `json:"now,omitempty"`
}

// RowProblem says why a line is not accepted.
type RowProblem struct {
	Row  int        `json:"row"` // place in what was sent; in a file its line
	Code string     `json:"code,omitempty"`
	Why  store.Text `json:"why"`
}

// EntryResult: the list as it is now, or what keeps the lines from being
// saved. All are saved or none.
type EntryResult struct {
	List     *ListInfo    `json:"list,omitempty"`
	Problems []RowProblem `json:"problems,omitempty"`
}

func (s *Service) parentData(ctx context.Context, l *List) (*listData, error) {
	if l.Parent == "" {
		return nil, nil
	}
	_, d, err := s.list(ctx, l.Parent)
	return d, err
}

// keepList changes the entries of a list under its lock.
func (s *Service) keepList(ctx context.Context, by Actor, key string, do func(ctx context.Context, l *List, d *listData) error) error {
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "list "+key); err != nil {
			return err
		}
		l, d, err := s.list(ctx, key)
		if err != nil {
			return err
		}
		if !mayKeep(by, l) {
			return ErrForbidden
		}
		return do(ctx, l, d)
	})
}

// SaveEntries stores the lines changed in the table.
func (s *Service) SaveEntries(ctx context.Context, by Actor, key string, in []EntryChange) (*EntryResult, error) {
	out := &EntryResult{}
	err := s.keepList(ctx, by, key, func(ctx context.Context, l *List, d *listData) error {
		parents, err := s.parentData(ctx, l)
		if err != nil {
			return err
		}
		rows, at, fold := slices.Clone(d.rows), maps.Clone(d.at), maps.Clone(d.fold)
		bad := func(i int, code string, w *refusal) {
			out.Problems = append(out.Problems, RowProblem{Row: i, Code: code, Why: *w})
		}
		gone := map[int]bool{}
		var below map[string]bool
		var log []map[string]any
		num := 0
		for i, c := range in {
			switch {
			case c.Was == nil && c.Now == nil:
			case c.Was == nil:
				e := *c.Now
				if strings.TrimSpace(e.Code) == "" {
					e.Code = nextCode(fold, &num)
				}
				if w := checkEntry(l, parents, &e); w != nil {
					bad(i, e.Code, w)
					continue
				}
				if _, taken := fold[strings.ToLower(e.Code)]; taken {
					bad(i, e.Code, because("มีรหัส “%s” อยู่แล้ว", "there is already a code %q", e.Code))
					continue
				}
				at[e.Code], fold[strings.ToLower(e.Code)] = len(rows), len(rows)
				rows = append(rows, e)
				log = append(log, map[string]any{"code": e.Code, "now": e})
			default:
				j, ok := at[c.Was.Code]
				if !ok || asJSON(rows[j]) != asJSON(*c.Was) {
					bad(i, c.Was.Code, because("มีผู้อื่นแก้รายการนี้ไปแล้ว โหลดใหม่แล้วแก้อีกครั้ง", "somebody else changed this entry in the meantime: load it again"))
					continue
				}
				if c.Now == nil {
					if below == nil {
						if below, err = s.below(ctx, key); err != nil {
							return err
						}
					}
					if below[c.Was.Code] {
						bad(i, c.Was.Code, because("มีรายการอื่นอยู่ภายใต้ ให้ปิดการใช้งานแทน", "other entries belong to it: switch it off instead"))
						continue
					}
					gone[j] = true
					delete(at, c.Was.Code)
					delete(fold, strings.ToLower(c.Was.Code))
					log = append(log, map[string]any{"code": c.Was.Code, "was": c.Was})
					continue
				}
				e := *c.Now
				e.Code = c.Was.Code // never changes
				if w := checkEntry(l, parents, &e); w != nil {
					bad(i, e.Code, w)
					continue
				}
				if asJSON(e) != asJSON(rows[j]) {
					log = append(log, map[string]any{"code": e.Code, "was": rows[j], "now": e})
				}
				rows[j] = e
			}
		}
		if len(out.Problems) > 0 || len(log) == 0 {
			out.List = s.listInfo(ctx, by, l)
			return nil
		}
		if len(gone) > 0 {
			kept := rows[:0:0]
			for j, e := range rows {
				if !gone[j] {
					kept = append(kept, e)
				}
			}
			rows = kept
		}
		if len(rows) > MaxListEntries {
			return invalid("a list has at most %d entries", MaxListEntries)
		}
		if err := s.putList(ctx, by, l, rows); err != nil {
			return err
		}
		out.List = s.listInfo(ctx, by, l)
		return s.audit(ctx, by, "list.entries", "list", listRef(key), map[string]any{"name": l.Name, "changed": len(log), "entries": log[:min(len(log), 100)]})
	})
	if err != nil {
		return nil, err
	}
	if len(out.Problems) > 0 {
		out.List = nil
	}
	return out, nil
}

// below are the codes entries of other lists belong to.
func (s *Service) below(ctx context.Context, key string) (map[string]bool, error) {
	ls, err := docs[List](ctx, s, "list", "")
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, l := range ls {
		if l.Parent != key {
			continue
		}
		_, d, err := s.list(ctx, l.Key)
		if err != nil {
			return nil, err
		}
		for _, e := range d.rows {
			out[e.Parent] = true
		}
	}
	return out, nil
}

// OrderEntries puts one entry before another (before "" is the end), or all of
// them by "label" or "code".
func (s *Service) OrderEntries(ctx context.Context, by Actor, key, sortBy, code, before string) (*ListInfo, error) {
	var out *ListInfo
	err := s.keepList(ctx, by, key, func(ctx context.Context, l *List, d *listData) error {
		rows := slices.Clone(d.rows)
		what := map[string]any{"name": l.Name}
		switch {
		case sortBy == "label":
			slices.SortStableFunc(rows, func(a, b ListEntry) int { return strings.Compare(thaiOrder(a.Label), thaiOrder(b.Label)) })
			what["by"] = sortBy
		case sortBy == "code":
			slices.SortStableFunc(rows, func(a, b ListEntry) int { return naturally(a.Code, b.Code) })
			what["by"] = sortBy
		default:
			i, ok := d.at[code]
			if !ok || code == before {
				return invalid("the entry is not there any more: load the list again")
			}
			e := rows[i]
			rows = slices.Delete(rows, i, i+1)
			j := len(rows)
			if before != "" {
				if j = slices.IndexFunc(rows, func(x ListEntry) bool { return x.Code == before }); j < 0 {
					return invalid("the entry is not there any more: load the list again")
				}
			}
			rows = slices.Insert(rows, j, e)
			what["code"], what["before"] = code, before
		}
		if err := s.putList(ctx, by, l, rows); err != nil {
			return err
		}
		out = s.listInfo(ctx, by, l)
		return s.audit(ctx, by, "list.order", "list", listRef(key), what)
	})
	return out, err
}

// thaiOrder: a vowel written before its consonant counts after it.
func thaiOrder(x string) string {
	r := []rune(strings.ToLower(x))
	for i := 0; i+1 < len(r); i++ {
		if r[i] >= 'เ' && r[i] <= 'ไ' {
			r[i], r[i+1] = r[i+1], r[i]
			i++
		}
	}
	return string(r)
}

// naturally: 2 comes before 10.
func naturally(a, b string) int {
	x, e1 := strconv.Atoi(a)
	y, e2 := strconv.Atoi(b)
	if e1 == nil && e2 == nil && x != y {
		return x - y
	}
	return strings.Compare(a, b)
}

// ListChanges are the latest entries of the audit trail about a list.
func (s *Service) ListChanges(ctx context.Context, by Actor, key string) ([]*store.Audit, map[string]string, error) {
	if _, _, err := s.seeList(ctx, by, key); err != nil {
		return nil, nil, err
	}
	as, err := s.S.ListAudit(ctx, listRef(key), 50)
	if err != nil {
		return nil, nil, err
	}
	ids := []string{}
	out := []*store.Audit{}
	for _, a := range as {
		x := *a
		x.IP = ""
		out = append(out, &x)
		ids = append(ids, a.Actor)
	}
	return out, s.People(ctx, ids...), nil
}

// ---- where a list is used

// ListUses: the lists below it, the forms and the case data that take their
// choices from it.
func (s *Service) ListUses(ctx context.Context, by Actor, key string) ([]Use, error) {
	if _, _, err := s.seeList(ctx, by, key); err != nil {
		return nil, err
	}
	us, err := s.listUses(ctx, key, false)
	return s.usesWithIDs(ctx, us), err
}

// listUses; kept: also the copies of forms that published versions work with.
func (s *Service) listUses(ctx context.Context, key string, kept bool) ([]Use, error) {
	out := []Use{}
	ls, err := docs[List](ctx, s, "list", "")
	if err != nil {
		return nil, err
	}
	for _, l := range ls {
		if l.Parent == key {
			out = append(out, Use{Kind: "list", Key: l.Key, Name: l.Name})
		}
	}
	fs, err := s.S.ListForms(ctx)
	if err != nil {
		return nil, err
	}
	now := map[string]bool{}
	for _, f := range fs { // the forms people edit, field by field
		if strings.Contains(f.Key, revMark) {
			continue
		}
		eachFed(formFieldDefs(f), "", "", func(_, label string, c store.ChoiceFrom) {
			if c.List == key {
				now[f.Key] = true
				out = append(out, Use{Kind: "form", Key: f.Key, Name: f.Name, Part: label})
			}
		})
	}
	for _, f := range fs {
		base, rev, isKept := strings.Cut(f.Key, revMark)
		if !kept || !isKept || now[base] {
			continue
		}
		eachFed(formFieldDefs(f), "", "", func(_, _ string, c store.ChoiceFrom) {
			if c.List == key && !now[f.Key] {
				now[f.Key] = true
				out = append(out, Use{Kind: "form", Key: base, Name: f.Name, Part: rev})
			}
		})
	}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		vs, err := s.S.ListVersions(ctx, p.Key)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if v.Model == nil || v.Status == store.Archived {
				continue
			}
			used := ""
			eachFed(v.Model.Data, "", "", func(_, label string, c store.ChoiceFrom) {
				if c.List == key {
					used = label
				}
			})
			if used != "" {
				out = append(out, Use{Kind: "version", Key: p.Key + "/" + v.ID, Name: p.Name, Part: strconv.Itoa(v.No)})
			}
		}
	}
	return out, nil
}

// ---- lists in packs

// ListFile is a list in a pack. Who looks after it stays behind.
type ListFile struct {
	List
	Entries []ListEntry `json:"entries"`
}

// addList puts a list, and those it belongs to, into a pack.
func (p *packer) addList(ctx context.Context, key string) error {
	for hops := 0; key != "" && hops < 20; hops++ {
		if p.seen["lists/"+key+".json"] {
			return nil
		}
		l, d, err := p.s.list(ctx, key)
		if isNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		f := ListFile{List: *l, Entries: d.rows}
		f.ID, f.Keepers, f.By, f.Rev, f.At = "", nil, "", "", time.Time{}
		if err := p.put("lists/"+key+".json", f); err != nil {
			return err
		}
		key = l.Parent
	}
	return nil
}

func (p *packer) formLists(ctx context.Context, f *store.Form) (err error) {
	eachFed(formFieldDefs(f), "", "", func(_, _ string, c store.ChoiceFrom) {
		if err == nil {
			err = p.addList(ctx, c.List)
		}
	})
	return err
}

func (p *packer) modelLists(ctx context.Context, m *store.CaseModel) (err error) {
	eachFed(m.Data, "", "", func(_, _ string, c store.ChoiceFrom) {
		if err == nil {
			err = p.addList(ctx, c.List)
		}
	})
	return err
}

// ImportLists brings the lists of a pack: a list that is not here is made, one
// that is gets the entries and columns it does not have. What is here is never
// changed. The answer says what was left out, and why.
func (s *Service) ImportLists(ctx context.Context, by Actor, in []ListFile) (notes []string, err error) {
	if !by.Has(RoleDesigner) || by.Preview {
		return nil, ErrForbidden
	}
	todo := map[string]*ListFile{}
	for i := range in {
		todo[in[i].Key] = &in[i]
	}
	var bring func(f *ListFile) error
	bring = func(f *ListFile) error {
		delete(todo, f.Key)
		if p := todo[f.Parent]; p != nil { // the one it belongs to comes first
			if err := bring(p); err != nil {
				return err
			}
		}
		n, err := s.importList(ctx, by, f)
		notes = append(notes, n...)
		if err != nil {
			return fmt.Errorf("list %s: %w", f.Name, err)
		}
		return nil
	}
	for i := range in {
		if f := todo[in[i].Key]; f != nil {
			if err := bring(f); err != nil {
				return notes, err
			}
		}
	}
	return notes, nil
}

func (s *Service) importList(ctx context.Context, by Actor, f *ListFile) (notes []string, err error) {
	if !keyRe.MatchString(f.Key) || len(f.Key) > 64 {
		return nil, invalid("key %q must be an identifier", f.Key)
	}
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "list "+f.Key); err != nil {
			return err
		}
		l, d, err := s.list(ctx, f.Key)
		fresh := isNotFound(err)
		if err != nil && !fresh {
			return err
		}
		if fresh {
			x := f.List
			x.ID, x.Keepers, x.By = "", nil, by.ID
			if !by.Has(RoleAdmin) {
				x.Keepers = []string{by.ID}
			}
			l, d = &x, newListData("", nil)
		}
		grew := false
		var was *List
		if !fresh {
			x := *l
			was = &x
			for _, c := range f.Columns {
				if !slices.ContainsFunc(l.Columns, func(x ListColumn) bool { return x.Key == c.Key }) {
					l.Columns, grew = append(l.Columns, c), true
				}
			}
		}
		if err := s.shapeList(ctx, l, was, nil); err != nil {
			return err
		}
		parents, err := s.parentData(ctx, l)
		if err != nil {
			return err
		}
		rows, fold, added := slices.Clone(d.rows), maps.Clone(d.fold), 0
		for _, e := range f.Entries {
			if _, here := fold[strings.ToLower(e.Code)]; here {
				continue
			}
			if w := checkEntry(l, parents, &e); w != nil {
				notes = append(notes, fmt.Sprintf("%s, %s: %s", l.Name, firstNonEmpty(e.Code, e.Label), w.En))
				continue
			}
			fold[strings.ToLower(e.Code)] = len(rows)
			rows = append(rows, e)
			added++
		}
		if !fresh && added == 0 && !grew {
			return nil
		}
		if !fresh && !mayKeep(by, l) {
			notes = append(notes, fmt.Sprintf("%s: %d entries of the file are not in the list here. Those who look after the list can add them", l.Name, added))
			return nil
		}
		if len(rows) > MaxListEntries {
			return invalid("a list has at most %d entries", MaxListEntries)
		}
		if err := s.putList(ctx, by, l, rows); err != nil {
			return err
		}
		return s.audit(ctx, by, "list.import", "list", listRef(l.Key), map[string]any{"name": l.Name, "created": added, "new": fresh, "pack": true})
	})
	return notes, err
}
