package store

// Need is what an app wants from outside, without saying where that is.
type Need struct {
	Key   string `json:"key"`
	Kind  string `json:"kind"` // postgres | rest
	Name  Text   `json:"name"` // people read it: "Loans register does not answer"
	About string `json:"about,omitempty"`
}

// Linked is one table or REST path as an app sees it.
type Linked struct {
	Key     string         `json:"key"` // fixed once it is in a release
	Name    Text           `json:"name"`
	Need    string         `json:"need"`
	Object  string         `json:"object"` // "public.loans" | "/loans"
	Columns []LinkedColumn `json:"columns"`
	ID      []string       `json:"id,omitempty"`    // columns that tell one row from all others
	Title   string         `json:"title,omitempty"` // the column that names a row for people; goes along with every row
	Rows    []RowRule      `json:"rows"`
	Ops     []LinkedOp     `json:"ops"`
	Hands   []string       `json:"hands,omitempty"` // set by the server only: who shaped it since the release in use
}

type LinkedColumn struct {
	Key      string         `json:"key"`
	At       []string       `json:"at"` // ["loan_no"], or the way into JSON: ["borrower","name"]
	Label    Text           `json:"label"`
	Type     string         `json:"type"` // text | number | money | date | time | yesno | choice
	Decimals *int           `json:"decimals,omitempty"`
	Unit     string         `json:"unit,omitempty"`
	Options  []LinkedOption `json:"options,omitempty"` // of a choice
	Personal bool           `json:"personal,omitempty"`
	See      []string       `json:"see,omitempty"` // roles of the app; none = everybody who may see the row
	Found    Found          `json:"found"`
}

type LinkedOption struct {
	Value string `json:"value"`
	Label Text   `json:"label"`
}

// Found is what the other side said when the table was linked.
type Found struct {
	Type   string `json:"type"`             // "numeric(14,2)", "timestamptz"; REST: string | number | boolean
	Exact  bool   `json:"exact,omitempty"`  // more digits than a number in a browser holds
	Zone   bool   `json:"zone,omitempty"`   // a time that knows its zone
	Max    int    `json:"max,omitempty"`    // characters
	Needed bool   `json:"needed,omitempty"` // must be given when a row is added
	Filled bool   `json:"filled,omitempty"` // the other side fills it in; never an input
}

// RowRule: a person gets the rows of every rule whose role they have. No rule: no rows.
type RowRule struct {
	Roles []string  `json:"roles"` // keys of roles of the app; "*" = whoever holds at least one of them
	All   bool      `json:"all,omitempty"`
	Where []RowTest `json:"where,omitempty"` // all of them hold; empty only together with All
}

type RowTest struct {
	Column string   `json:"column"`
	Op     string   `json:"op"` // eq | ne | in | gt | gte | lt | lte | contains | empty | filled
	Values []string `json:"values,omitempty"`
	From   string   `json:"from,omitempty"` // instead of Values: see 7.4
}

type LinkedOp struct {
	Key     string        `json:"key"`
	Does    string        `json:"does"` // list | open | add | change | remove
	Name    Text          `json:"name"`
	Roles   []string      `json:"roles"`             // none = nobody; "*" = whoever holds at least one role of the app
	Columns []string      `json:"columns,omitempty"` // list, open: what is given back
	Inputs  []LinkedInput `json:"inputs,omitempty"`  // add, change: what a person may give
	Set     []LinkedSet   `json:"set,omitempty"`     // add, change: always written, whatever was sent
	Where   []RowTest     `json:"where,omitempty"`   // besides Rows, only fixed Values: "only while it is open"
	Find    []string      `json:"find,omitempty"`    // list: columns the search box looks in
	Filter  []string      `json:"filter,omitempty"`  // list: columns a person may filter by
	Sort    []string      `json:"sort,omitempty"`    // list: columns a person may sort by
	First   *LinkedSort   `json:"first,omitempty"`   // list: the order it begins with
	Rest    *RestCall     `json:"rest,omitempty"`    // REST only, and then needed
}

type LinkedInput struct {
	Column string `json:"column"`
	Needed bool   `json:"needed,omitempty"`
	Help   Text   `json:"help"`
	Min    string `json:"min,omitempty"` // number, money, date
	Max    string `json:"max,omitempty"`
}

type LinkedSet struct {
	Column string `json:"column"`
	Value  string `json:"value,omitempty"` // a fixed one
	From   string `json:"from,omitempty"`  // see 7.4; "empty" writes no value
}

type LinkedSort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc,omitempty"`
}

// RestCall is how an operation is called. The address in front always comes from the source.
type RestCall struct {
	Method    string      `json:"method"` // list, open: GET. add: POST PUT. change: PATCH PUT POST. remove: DELETE POST
	Path      string      `json:"path"`   // Object, or Object + "/…"; {key} only for columns of ID
	Params    []RestParam `json:"params,omitempty"`
	Rows      []string    `json:"rows,omitempty"`      // list: way to the rows; none = the answer itself
	One       []string    `json:"one,omitempty"`       // the others: way to the record in the answer
	Total     []string    `json:"total,omitempty"`     // list: way to the count
	Paging    string      `json:"paging,omitempty"`    // "" = the answer holds everything | page | offset
	FirstPage int         `json:"firstPage,omitempty"` // number of the first page, 0 or 1
	Into      []string    `json:"into,omitempty"`      // where the values stand in the body
	Whole     bool        `json:"whole,omitempty"`     // the record is replaced as a whole
	Etag      bool        `json:"etag,omitempty"`      // open answers with ETag, change and remove keep to If-Match
	Once      string      `json:"once,omitempty"`      // header under which the same request counts once
	Good      []int       `json:"good,omitempty"`      // none = 200 to 299
	Yes       *RestYes    `json:"yes,omitempty"`       // for systems that answer 200 and mean no
	Why       *RestWhy    `json:"why,omitempty"`
}

type RestParam struct {
	Name   string `json:"name"`
	Take   string `json:"take"`             // page | size | offset | q | sort | direction | is | from | to | fixed
	Column string `json:"column,omitempty"` // for is, from, to
	Many   bool   `json:"many,omitempty"`   // is: takes several values, with commas
	Value  string `json:"value,omitempty"`  // for fixed
}

type RestYes struct {
	At []string `json:"at"`
	Is []string `json:"is"`
}

// RestWhy says where a refusal names the fields that are wrong.
type RestWhy struct {
	List []string `json:"list"`           // way to a list, or to an object whose names are the fields
	Name []string `json:"name,omitempty"` // of a list: way to the name of the field
}
