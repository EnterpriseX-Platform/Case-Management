// Package connect reads and writes single tables of other systems: a
// PostgreSQL database (connect/pg) or a REST API with JSON (connect/rest).
//
// It knows nothing of apps, people and rights. Whoever calls it has worked out
// before which rows, columns and values are allowed and says so in Ask and
// Change; the drivers keep to that and add nothing of their own.
//
// Column keys, here "keys", are the short names an app gives (Column.Key). All
// lists of columns, conditions and values speak in keys; only the drivers go
// from a key to the name over there.
//
// # Values
//
// A value is a *string; nil is "no value", which is not the same as "". The
// same value always has the same text, because callers compare and seal it:
//
//	number, money  "-1250.50": no grouping, no exponent, all digits and
//	               decimals as they stand over there
//	date           "2026-12-24"
//	time           with Found.Zone as RFC 3339 in UTC, "2026-12-24T03:00:00Z",
//	               without it "2026-12-24T10:00:00"; fractions of a second
//	               only when there are any, without zeros at the end
//	yesno          "true" | "false"
//	text, choice   as it stands
//
// NaN and infinity of PostgreSQL pass as their text. Callers send values in
// the same form and have checked them; a value that does not fit all the same
// is refused by the driver, never cut or rounded.
package connect

import (
	"context"
	"errors"
	"time"
)

// Driver is one kind of system. It may be used by many at once. It keeps no
// count of failures, pauses or places: that is up to the caller.
//
// The time a call may take is the deadline of ctx; there is always one. An
// error is one of:
//
//   - a *Fault (errors.As): what the other side, the guard or the clock said;
//   - ErrCannot;
//   - context.Canceled, when the caller went away while reading;
//   - in Write, the error that sent gave back (errors.Is);
//   - anything else is a mistake in the program. Nothing was written then.
type Driver interface {
	// Test tries the address and the account and says how far it came. REST:
	// one GET to Place.Base; every answer but 401 and 403 is good, and Reads
	// and Writes stay 0.
	Test(ctx context.Context, l *Link) Report

	// Objects are the tables and views the account can see, by name; q is part
	// of a name, "" = all. At most ObjectsMost: the caller leaves out what is
	// not granted and shortens after that. REST: ErrCannot.
	Objects(ctx context.Context, l *Link, q string) ([]Object, error)

	// Shape reads one table from the catalogue: the one whose schema, "." and
	// name together are object, so that a dot in a name does no harm. Not there,
	// or no right to read any of it: Broken, "other-shape". REST: ErrCannot.
	Shape(ctx context.Context, l *Link, object string) (*Shape, error)

	// List gives one page of rows.
	List(ctx context.Context, l *Link, t *Table, a *Ask) (*Page, error)

	// Open gives the row with a.Key. Not there, or outside Rows or Where: Gone.
	// Two of them: Broken, "key-twice".
	Open(ctx context.Context, l *Link, t *Table, a *Ask) (*Row, error)

	// Write adds, changes or removes one row, and tries only once.
	//
	// sent is called once, at the last moment before the write can take effect
	// (PostgreSQL: before COMMIT, REST: before the first byte goes out). When
	// it returns an error, the driver takes the write back and returns that
	// error. proof is JSON for Settle, nil where nothing can be asked later.
	//
	// No error: it is saved. If sent was never called, there was nothing to
	// write, because all values stood there already. The row is what stands
	// there now, as far as Change.Back asks for it; nil after a removal,
	// without Back, outside Back.Where, and when a REST system does not tell.
	//
	// A Fault other than Unknown: surely not saved, also after sent.
	//
	// ctx must not end when the browser goes away. After a lost answer to
	// COMMIT the driver may ask for up to AskAfter beyond the deadline.
	Write(ctx context.Context, l *Link, t *Table, w *Change, sent func(proof []byte) error) (*Row, error)

	// Settle asks what became of a write whose answer was lost. An error means
	// that the other side could not be asked, and comes with CannotSay. A
	// transaction that is still running is CannotSay too. REST: always
	// CannotSay, without a call.
	Settle(ctx context.Context, l *Link, proof []byte) (Fate, error)

	// Forget closes the connections of every Link whose Pool begins with
	// prefix, and does not wait: calls under way end as if nothing had happened.
	Forget(prefix string)

	// Close closes everything when the server ends, after the last call.
	Close()
}

// Sampler is a Driver that can call an API nobody has described yet, for the
// screen that chooses columns from the answer. Only REST.
type Sampler interface {
	Sample(ctx context.Context, l *Link, t *Try) (*Sample, error)
}

// ErrCannot: this kind of system has no such thing.
var ErrCannot = errors.New("this kind of system cannot do that")

const (
	CountTo     = 10000           // rows are counted up to here, then "over"
	SampleRows  = 20              // rows of a Sample
	ObjectsMost = 5000            // tables and views in one answer
	LockWait    = 3 * time.Second // for a row somebody else is changing
	AskAfter    = 3 * time.Second // to find out about a COMMIT without an answer
)

// ---- Where it stands ----

// Place is an address and an account, never the password. There is no field for
// a connection string or further options on purpose: such a text can name
// several hosts, sockets and files.
type Place struct {
	Kind     string `json:"kind"` // postgres | rest
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Database string `json:"database,omitempty"`
	User     string `json:"user,omitempty"`   // also of REST basic
	TLS      string `json:"tls,omitempty"`    // "" = checked | "off", only where the operator allows it
	CA       string `json:"ca,omitempty"`     // PEM of an authority of their own
	Base     string `json:"base,omitempty"`   // REST: https://host[:port][/path], nothing else
	Auth     string `json:"auth,omitempty"`   // REST: "" = none | bearer | basic | header
	Header   string `json:"header,omitempty"` // for header
}

// Link is one source, ready to use. The caller makes one for each call from
// what is stored at that moment.
type Link struct {
	// Pool names the connections that may be shared: "tenant|id|revision|time
	// of the secret". Whatever makes an old connection wrong has to be in it. To
	// the driver it is only a name; Forget takes "tenant|id|".
	Pool     string
	Place    Place
	Secret   string // password, token or value of the header; never in an error or a log
	Guard    *Guard // nil lets nothing out
	KB       int    // most of an answer, more than 0; over it: Refused, "too-large"
	Together int    // most connections of the pool, at least 1
}

// ---- What it looks like ----

// Table is one table or path as the app links it.
type Table struct {
	Object  string   // "public.loans" | "/loans"
	Columns []Column // all of the linked table
	ID      []string // keys of the columns that tell one row from all others; none = only List
	Shape   *Shape   // PostgreSQL: as the server read it last, needed. REST: nil
}

type Column struct {
	Key   string
	At    []string // the column, or the way into JSON through names of objects
	Type  string   // text | number | money | date | time | yesno | choice
	Found Found    // REST: how a value goes out. PostgreSQL goes by the Shape
}

// Column is nil when there is none with this key.
func (t *Table) Column(key string) *Column {
	for i := range t.Columns {
		if t.Columns[i].Key == key {
			return &t.Columns[i]
		}
	}
	return nil
}

// Found is what the other side says of a column. The fields are those of
// store.Found in the same order, so that one can be converted into the other.
type Found struct {
	Type   string `json:"type"`             // "numeric(14,2)", "timestamptz"; REST: string | number | boolean
	Exact  bool   `json:"exact,omitempty"`  // more digits than a number in a browser holds
	Zone   bool   `json:"zone,omitempty"`   // a time that knows its zone
	Max    int    `json:"max,omitempty"`    // characters
	Needed bool   `json:"needed,omitempty"` // must be given when a row is added
	Filled bool   `json:"filled,omitempty"` // the other side fills it in; never an input
}

// Object is a table or a view in a list to choose from.
type Object struct {
	Object string `json:"object"` // schema and name: "public.loans"
	Kind   string `json:"kind"`   // table | view (also materialized and foreign ones)
	About  string `json:"about"`  // the comment over there
	Read   bool   `json:"read"`   // the account may
	Write  bool   `json:"write"`
}

// Shape is a table as its catalogue describes it. It is stored as JSON; names
// and types in SQL come from here and never from the content of an app.
type Shape struct {
	Object  string        `json:"object"`
	Schema  string        `json:"schema"`
	Name    string        `json:"name"`
	Kind    string        `json:"kind"` // table | view
	About   string        `json:"about,omitempty"`
	Columns []ShapeColumn `json:"columns"`
	Key     []string      `json:"key,omitempty"`   // names: the primary key, else a unique one without empty values
	May     []string      `json:"may"`             // list, open, add, change, remove: by kind, key and rights of the account
	Rules   []ShapeRule   `json:"rules,omitempty"` // to say at which field a refusal belongs
	Along   []string      `json:"along,omitempty"` // tables whose rows go along when one is removed here
	Left    []Left        `json:"left,omitempty"`  // columns that cannot be offered
}

// ShapeColumn is a column that can be offered. Those the account may not read
// are left out altogether.
type ShapeColumn struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"` // the comment, else the name with spaces
	Type     string   `json:"type"`  // text | number | date | time | yesno | choice; money is never guessed
	Found    Found    `json:"found"`
	Cast     []string `json:"cast"`               // base type for a value: ["numeric"], of an enum schema and name. Only for the driver
	Decimals *int     `json:"decimals,omitempty"` // of a number; nil = no limit
	Least    string   `json:"least,omitempty"`    // smallest and largest number that fits, from the type:
	Most     string   `json:"most,omitempty"`     // numeric(10,2) gives "99999999.99"; "" = no limit
	Options  []string `json:"options,omitempty"`  // of a choice: the values of the enum or check
	Add      bool     `json:"add,omitempty"`      // the account may give it in a new row
	Change   bool     `json:"change,omitempty"`   // and change it. Floating numbers have neither
}

// ShapeRule is a unique key, a reference or a check.
type ShapeRule struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
}

type Left struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ---- Which rows ----

// Cond is a condition for rows: All, Any or Test. A row either fits or does
// not; there is no third answer as in SQL.
//
// A nil Cond is a mistake and gives no rows but an error: "every row" has to be
// said, with All{}.
type Cond interface{ cond() }

type (
	All []Cond // every one fits; All{} fits always
	Any []Cond // at least one fits; Any{} never fits
)

// Test compares one column with fixed values, by its type: numbers as numbers
// (1.5 is 1.50), days as days, moments as moments, text letter by letter.
//
//	eq, ne            one value
//	in                any number; none fits no row
//	gt, gte, lt, lte  one value; only number, money, date and time
//	contains          one value, part of the text, large and small letters
//	                  alike; "%", "_" and "\" are ordinary signs
//	empty, filled     no value given; "" counts as filled
//
// A row without a value in the column fits only ne and empty. An unknown
// operator, column or number of values is an error, never a test left out.
type Test struct {
	Column string // key
	Op     string
	Values []string
}

func (All) cond()  {}
func (Any) cond()  {}
func (Test) cond() {}

// Ask is a question for rows, or with Key for one. Rows, Where, Filter and Q
// all have to hold.
type Ask struct {
	Call *Call // REST, needed there: how the operation is called

	// Rows are the rows this person may have at all: All{}, or Any{All{Test, …}, …}
	// with one All for each rule. A REST driver that lets the other side choose
	// the page sends them as parameters and tests every row that comes back; one
	// that does not fit: Broken, "rows-ignored", and none is given.
	Rows Cond
	// Where belongs to the operation, "only open ones"; kept like Rows.
	Where []Test

	// Filter, Q, Sort and the page are what the person asked for. List only.
	Filter []Test
	Q      string   // searched in Find, in any of them; "" = no search
	Find   []string // keys, also of columns that are no text
	Sort   string   // key; "" = by ID. Rows without a value stand last, both ways, and ID always decides last
	Desc   bool
	Page   int // from 1
	Size   int

	Key     []string // Open: values of Table.ID, in its order
	Columns []string // keys to give back, the title of a row too if it is wanted. Nothing else is given
}

// Row is one row over there. Cells holds each column that was asked for and no
// other; nil where there is no value, or where JSON has no such name.
type Row struct {
	Key   []string // values of Table.ID in its order, also when nobody asked for them; none without ID
	Cells map[string]*string
	Etag  string // REST with Call.Etag; "" = none, or a weak one
}

type Page struct {
	Rows  []Row
	More  bool   // there are rows after these
	Total int    // CountTo with over, 0 with unknown
	How   string // exact | over | unknown
}

// ---- Writing ----

// Change is one write.
//
// In this order, before anything is sent: the row is looked up with Key and
// Rows (none: Gone; two: Broken, "key-twice"), Where is tested (Refused,
// "not-now"), then Differs (Changed). Rows is tested once more on the row as it
// will be, or as it stands after the statement (Refused, "not-yours").
type Change struct {
	Does string // add | change | remove
	Call *Call  // REST, needed there
	Open *Call  // REST, needed for change and remove, and for an add by PUT: the table's open, called first
	Once string // the request; sent where Call.Once names a header

	Key   []string // change and remove: values of Table.ID, in its order
	Rows  Cond     // as in Ask
	Where []Test   // "only while it is open"; not for add

	// Values is what the person gave, by key; nil empties a field, a missing
	// name leaves it alone. In a change only what differs from the row is
	// written. Set is always written, whatever stands there. No key is in both.
	// When a row is added, nil in Values counts as a missing name, so that the
	// default over there holds; nil in Set writes no value.
	Values map[string]*string
	Set    map[string]*string

	// Seen are the columns the person had on the screen. The driver reads them
	// with the row, and Differs says which of them stand there otherwise; it
	// gets those cells and the Etag. Differs nil = not asked. Not for add.
	Seen    []string
	Differs func(now *Row) []string
	Etag    string // REST: the one that was seen, for If-Match; "" = none

	// Back is what the person may see of the row afterwards. nil = nothing: then
	// the driver reads only what the tests, Seen and the key need, and gives none
	// of it to anybody but Differs.
	Back *Back
}

// Back is the table's open: a row is given only if Where fits it too.
type Back struct {
	Columns []string
	Where   []Test
}

// Fate is what became of a write. The zero value claims nothing.
type Fate int

const (
	CannotSay Fate = iota
	Saved
	NotSaved
)

// ---- What goes wrong ----

// Kind of a fault. Only Down and Slow say that the system is not well; the
// caller counts these two for its pause.
type Kind string

const (
	Closed  Kind = "closed"  // the guard lets nobody there: "allow", "private", "never"
	Down    Kind = "down"    // no connection: "name", "connect", "tls", or ""
	Slow    Kind = "slow"    // the time was over
	Busy    Kind = "busy"    // it answers, but not now: "locked", or ""
	Broken  Kind = "broken"  // to be put right by somebody: "sign-in", "database", "rights", "read-only", "other-shape", "key-twice", "rows-ignored", "old"
	Refused Kind = "refused" // it said no: "unique", "not-there", "still-used", "not-allowed", "needed", "too-long", "too-large-number", "wrong-form", "not-now", "not-yours", "too-large"
	Changed Kind = "changed" // the row is not as it was seen
	Gone    Kind = "gone"    // no such row, or not within the rules
	Unknown Kind = "unknown" // only from Write: it may be saved
)

// Fault is an answer that is not a good one. Nothing in it but Now and Args
// may come from the other side in its own words: those can hold values of people.
type Fault struct {
	Kind   Kind
	Code   string            // one of those above, or ""
	Args   map[string]string // for the words of the code: {"host": …} with "allow" and "private"
	Fields []FieldFault      // Refused; the caller leaves out those the person may not see
	Now    *Row              // Changed, with Back: the row as it stands, with Back.Columns
	Differ []string          // Changed, with Now: what Differs gave
	Detail string            // for the log: SQLSTATE or HTTP status, name of a rule or column
}

// FieldFault is a fault at one column of the linked table. A column the table
// does not have is not named; Fault.Code says it without a field.
type FieldFault struct {
	Column string            `json:"column"` // key
	Code   string            `json:"code"`
	Args   map[string]string `json:"args,omitempty"`
}

func (f *Fault) Error() string {
	s := string(f.Kind)
	if f.Code != "" {
		s += " " + f.Code
	}
	if f.Detail != "" {
		s += " (" + f.Detail + ")"
	}
	return s
}

// Report is the answer to a test. An old PostgreSQL ends it at the step
// "database" with the code "old".
type Report struct {
	OK      bool              `json:"ok"`
	MS      int               `json:"ms"`
	Step    string            `json:"step,omitempty"` // where it ended: allow | name | connect | tls | sign-in | database | rights; "" when OK
	Code    string            `json:"code,omitempty"` // as in Fault
	Args    map[string]string `json:"args,omitempty"`
	Version string            `json:"version,omitempty"`
	Notes   []Note            `json:"notes"` // from the driver "superuser" and "owner"; "may-write" is added by who knows the grants
	Reads   int               `json:"reads"` // tables and views the account can read, and change
	Writes  int               `json:"writes"`
	Detail  string            `json:"-"` // for the log, as in Fault
}

type Note struct {
	Code string            `json:"code"`
	Args map[string]string `json:"args,omitempty"`
}

// ---- REST ----

// Call is how an operation is called: store.RestCall without its JSON names.
// The address in front always comes from the Place. A way is a list of names of
// objects, never a number into a list; none = the answer itself.
type Call struct {
	Method    string
	Path      string // from "/"; {key} is the value of a column of Table.ID, in an add from Values or Set
	Params    []Param
	Rows      []string // List: way to the rows
	One       []string // the others: way to the record in the answer
	Total     []string // List: way to the count; none = not told
	Paging    string   // "" = the answer holds everything | page | offset
	FirstPage int      // number of the first page, 0 or 1
	Into      []string // where the values stand in the body
	Whole     bool     // the record is replaced as a whole
	Etag      bool     // open answers with ETag, change and remove keep to If-Match
	Once      string   // header under which the same request counts once
	Good      []int    // none = 200 to 299
	Yes       *Yes     // for systems that answer 200 and mean no
	Why       *Why     // where a refusal names the fields that are wrong
}

type Param struct {
	Name   string
	Take   string // page | size | offset | q | sort | direction | is | from | to | fixed
	Column string // key, for is, from, to
	Many   bool   // is: takes several values, with commas
	Value  string // for fixed
}

type Yes struct {
	At []string
	Is []string
}

type Why struct {
	List []string // way to a list, or to an object whose names are the fields
	Name []string // of a list: way to the name of the field
}

// Try is one GET to an API while its columns are chosen.
type Try struct {
	Path   string  // from "/", without {key}
	Params []Param // Name and Value count, whatever Take says
	At     []string
	Chosen bool // At was chosen, also when it is empty; else the longest list counts, else the record
}

// Sample is what came back. With another Status than 200 to 299 there is
// nothing but Status and MS. An answer that is no JSON: Broken, "other-shape".
type Sample struct {
	Status  int
	MS      int
	Etag    bool
	Lists   []SampleList // all lists of objects in the answer
	At      []string     // where the columns begin: this and Column.At is the full way, for closed and personal ones
	Columns []Column     // without Key; single values only, with Type and Found as far as they can be told
	Rows    [][]*string  // at most SampleRows, each in the order of Columns
}

type SampleList struct {
	At    []string `json:"at"`
	Count int      `json:"count"`
}
