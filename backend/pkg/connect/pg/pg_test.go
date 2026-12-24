package pg

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// ---- A database over there, with an account of few rights ----

// far is made with the first test that needs it and removed after the last.
var far struct {
	once           sync.Once
	err            error
	owner          *pgconn.PgConn // in the new database, with every right
	name, password string         // of the database, and of the account
	host           string
	port           int
	allow          string
}

const tables = `
CREATE TYPE public.state AS ENUM ('open', 'closed', 'it''s');
CREATE DOMAIN public.short AS varchar(3) NOT NULL;
CREATE TABLE public.units (code text PRIMARY KEY);
INSERT INTO public.units VALUES ('N'), ('S');
CREATE TABLE public.loans (
  id int8 PRIMARY KEY, unit text REFERENCES public.units, borrower text NOT NULL, due date,
  sum numeric(10,2) CONSTRAINT sum_good CHECK (sum >= 0), status public.state NOT NULL DEFAULT 'open',
  code varchar(3) UNIQUE, kind text CHECK (kind IN ('a', 'b''c')), made timestamptz DEFAULT now(), extra jsonb);
COMMENT ON TABLE public.loans IS 'All loans';
COMMENT ON COLUMN public.loans.borrower IS 'Name of the borrower';
CREATE TABLE public.parts (loan int8 REFERENCES public.loans ON DELETE CASCADE, n int4);
CREATE TABLE public.holds (loan int8 REFERENCES public.loans);
CREATE VIEW public.open_loans AS SELECT id, borrower FROM public.loans WHERE status = 'open';
CREATE VIEW public.slow AS SELECT 1 AS id, (SELECT count(*) FROM pg_sleep(8)) AS n;
CREATE TABLE public.kept (
  id int4 PRIMARY KEY, i8 int8, n38 numeric(38,10), n10 numeric(10,2), free numeric, f8 float8, ts timestamp, tz timestamptz,
  ts3 timestamp(3), d date, b bool, t text, v varchar(3), c char(5), u uuid, e public.state);
CREATE TABLE public.numbered (id int4 GENERATED ALWAYS AS IDENTITY PRIMARY KEY, nr serial, a public.short, twice int4 GENERATED ALWAYS AS (2) STORED);
CREATE TABLE public.words (id int4 PRIMARY KEY, w text, n int4);
CREATE TABLE public.many (id int4 PRIMARY KEY, n int4);
INSERT INTO public.many SELECT i, CASE WHEN i > 3 THEN i END FROM generate_series(1, 10050) i;
CREATE TABLE public.log (a text, b int4);
INSERT INTO public.log VALUES ('x', 1), ('x', 2), ('y', 3);
CREATE TABLE public.race (id int4 PRIMARY KEY, v text);
CREATE TABLE public.late (id int4 PRIMARY KEY, u int4 CONSTRAINT late_u UNIQUE DEFERRABLE INITIALLY DEFERRED);
INSERT INTO public.late VALUES (1, 1);
CREATE TABLE public.few (id int4 PRIMARY KEY, a text, b text, secret text);
INSERT INTO public.few VALUES (1, 'a', 'b', 'c');
CREATE TABLE public.big (id int4 PRIMARY KEY, body text);
CREATE TABLE public.hidden (id int4 PRIMARY KEY);
CREATE SCHEMA """; DROP TABLE x; --";
CREATE TABLE """; DROP TABLE x; --"."""; DROP TABLE x; --" (id int4 PRIMARY KEY, """; DROP TABLE x; --" text, "n $1" numeric(4,2));
GRANT USAGE ON SCHEMA """; DROP TABLE x; --" TO %[1]s;
GRANT SELECT, INSERT, UPDATE, DELETE ON """; DROP TABLE x; --"."""; DROP TABLE x; --", public.loans, public.kept, public.numbered,
  public.words, public.race, public.late TO %[1]s;
GRANT SELECT ON public.units, public.open_loans, public.slow, public.many, public.log, public.big TO %[1]s;
GRANT SELECT (id, a, b), UPDATE (a) ON public.few TO %[1]s;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO %[1]s;
ALTER ROLE %[1]s SET timezone = 'Asia/Bangkok';
ALTER ROLE %[1]s SET datestyle = 'German, DMY';
ALTER ROLE %[1]s SET client_encoding = 'LATIN1';
ALTER ROLE %[1]s SET extra_float_digits = -15;
ALTER ROLE %[1]s SET standard_conforming_strings = off;`

func TestMain(m *testing.M) {
	code := m.Run()
	if far.name != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if far.owner != nil {
			_ = far.owner.Close(ctx)
		}
		if c, err := pgconn.Connect(ctx, os.Getenv("CM_TEST_DATABASE_URL")); err == nil {
			_, _ = c.Exec(ctx, "DROP DATABASE IF EXISTS "+far.name+" WITH (FORCE)").ReadAll()
			_, _ = c.Exec(ctx, "DROP ROLE IF EXISTS "+far.name).ReadAll()
			_ = c.Close(ctx)
		}
	}
	os.Exit(code)
}

func makeFar(at string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conf, err := pgconn.ParseConfig(at)
	if err != nil {
		return err
	}
	if strings.HasPrefix(conf.Host, "/") {
		return errors.New("CM_TEST_DATABASE_URL has to name a host")
	}
	far.host, far.port, far.password = conf.Host, int(conf.Port), rand.Text()
	to, err := net.DefaultResolver.LookupHost(ctx, far.host)
	if err != nil {
		return err
	}
	for _, a := range to {
		far.allow += net.JoinHostPort(a, strconv.Itoa(far.port)) + ";plain,"
	}
	first, err := pgconn.ConnectConfig(ctx, conf)
	if err != nil {
		return err
	}
	defer first.Close(ctx)
	far.name = "cm_far_" + strings.ToLower(rand.Text()[:10])
	for _, s := range []string{"CREATE DATABASE " + far.name + " TEMPLATE template0", "CREATE ROLE " + far.name + " LOGIN PASSWORD '" + far.password + "'"} {
		if _, err := first.Exec(ctx, s).ReadAll(); err != nil {
			return err
		}
	}
	conf.Database = far.name
	if far.owner, err = pgconn.ConnectConfig(ctx, conf); err != nil {
		return err
	}
	_, err = far.owner.Exec(ctx, fmt.Sprintf(tables, far.name)).ReadAll()
	return err
}

// ready gives a driver and a link to the database over there.
func ready(t *testing.T) (*Driver, *connect.Link) {
	t.Helper()
	at := os.Getenv("CM_TEST_DATABASE_URL")
	if at == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	far.once.Do(func() { far.err = makeFar(at) })
	if far.err != nil {
		t.Fatal(far.err)
	}
	d := New()
	t.Cleanup(d.Close)
	return d, link(t, far.host, far.port, far.allow)
}

func link(t *testing.T, host string, port int, allow string) *connect.Link {
	t.Helper()
	g, err := connect.NewGuard(allow, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &connect.Link{Pool: t.Name(), Secret: far.password, Guard: g, KB: 1024, Together: 4,
		Place: connect.Place{Kind: "postgres", Host: host, Port: port, Database: far.name, User: far.name, TLS: "off"}}
}

// owner runs SQL with every right and gives the first value.
func owner(t *testing.T, sql string) string {
	t.Helper()
	res, err := far.owner.Exec(soon(t), sql).ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	if len(res) == 0 || len(res[0].Rows) == 0 {
		return ""
	}
	return string(res[0].Rows[0][0])
}

func soon(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// linked links every column under its own name.
func linked(t *testing.T, d *Driver, l *connect.Link, object string) *connect.Table {
	t.Helper()
	sh, err := d.Shape(soon(t), l, object)
	if err != nil {
		t.Fatalf("%s: %v", object, err)
	}
	// as it is stored
	text, err := json.Marshal(sh)
	if err != nil {
		t.Fatal(err)
	}
	sh = &connect.Shape{}
	if err := json.Unmarshal(text, sh); err != nil {
		t.Fatal(err)
	}
	tb := &connect.Table{Object: object, Shape: sh, ID: sh.Key}
	for _, c := range sh.Columns {
		tb.Columns = append(tb.Columns, connect.Column{Key: c.Name, At: []string{c.Name}, Type: c.Type, Found: c.Found})
	}
	return tb
}

func ptr(s string) *string { return &s }

func text(v *string) string {
	if v == nil {
		return "-"
	}
	return *v
}

func codeOf(err error) string {
	var f *connect.Fault
	if errors.As(err, &f) {
		return strings.TrimSpace(string(f.Kind) + " " + f.Code)
	}
	if err != nil {
		return "error: " + err.Error()
	}
	return ""
}

func fieldsOf(err error) string {
	var (
		f   *connect.Fault
		out []string
	)
	if errors.As(err, &f) {
		for _, x := range f.Fields {
			out = append(out, x.Column+" "+x.Code)
		}
	}
	return strings.Join(out, ", ")
}

func sent([]byte) error { return nil }

func is(column, op string, v ...string) connect.Test {
	return connect.Test{Column: column, Op: op, Values: v}
}

// ids are the keys of the rows that fit, in their order.
func ids(t *testing.T, d *Driver, l *connect.Link, tb *connect.Table, a connect.Ask) string {
	t.Helper()
	if a.Rows == nil {
		a.Rows = connect.All{}
	}
	if a.Page, a.Size = max(a.Page, 1), max(a.Size, 100); a.Columns == nil {
		a.Columns = []string{tb.Columns[0].Key}
	}
	p, err := d.List(soon(t), l, tb, &a)
	if err != nil {
		t.Errorf("%+v: %v", a, err)
		return ""
	}
	var out []string
	for _, r := range p.Rows {
		out = append(out, strings.Join(r.Key, "/"))
	}
	return strings.Join(out, " ")
}

// ---- The catalogue ----

func TestShape(t *testing.T) {
	d, l := ready(t)
	all, err := d.Objects(soon(t), l, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]connect.Object{}
	for _, o := range all {
		got[o.Object] = o
	}
	for name, want := range map[string]string{
		"public.loans": "table true true", "public.open_loans": "view true false", "public.units": "table true false",
		"public.few": "table true true", "public.hidden": "table false false", evil + "." + evil: "table true true",
	} {
		if o := got[name]; fmt.Sprint(o.Kind, o.Read, o.Write) != fmt.Sprint(strings.Fields(want)[0], strings.Fields(want)[1] == "true", strings.Fields(want)[2] == "true") {
			t.Errorf("%s: %+v, not %s", name, o, want)
		}
	}
	if got["public.loans"].About != "All loans" {
		t.Error("without its comment")
	}
	if some, err := d.Objects(soon(t), l, "LIC.LOAN"); err != nil || len(some) != 1 || some[0].Object != "public.loans" {
		t.Errorf("by a part of the name: %+v %v", some, err)
	}
	if none, err := d.Objects(soon(t), l, "'%_\x00"); err != nil || len(none) != 0 {
		t.Errorf("by signs: %+v %v", none, err)
	}

	sh := linked(t, d, l, "public.loans").Shape
	var lines []string
	for _, c := range sh.Columns {
		s := c.Name + " " + c.Type + " " + c.Found.Type
		for _, x := range []struct {
			on   bool
			word string
		}{{c.Found.Exact, "exact"}, {c.Found.Zone, "zone"}, {c.Found.Needed, "needed"}, {c.Found.Filled, "filled"}, {!c.Add, "no-add"}, {!c.Change, "no-change"}} {
			if x.on {
				s += " " + x.word
			}
		}
		if c.Found.Max > 0 {
			s += " max " + strconv.Itoa(c.Found.Max)
		}
		if len(c.Options) > 0 {
			s += " " + strings.Join(c.Options, "|")
		}
		if c.Type == "number" && c.Decimals != nil {
			s += fmt.Sprint(" ", *c.Decimals, " ", c.Least, " ", c.Most)
		}
		lines = append(lines, s)
	}
	want := []string{
		"id number bigint exact needed 0 -9223372036854775808 9223372036854775807", "unit text text", "borrower text text needed", "due date date",
		"sum number numeric(10,2) 2 -99999999.99 99999999.99", "status choice state open|closed|it's", "code text varchar(3) max 3",
		"kind choice text a|b'c", "made time timestamptz zone",
	}
	for i := range max(len(lines), len(want)) {
		if i >= len(lines) || i >= len(want) || strings.Replace(lines[i], "public.state", "state", 1) != want[i] {
			t.Errorf("columns:\n%s\nnot\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
			break
		}
	}
	if sh.Columns[2].Label != "Name of the borrower" || !slices.Equal(sh.Key, []string{"id"}) || !slices.Equal(sh.May, []string{"list", "open", "add", "change", "remove"}) ||
		!slices.Equal(sh.Along, []string{"public.parts"}) || len(sh.Left) != 1 || sh.Left[0].Name != "extra" {
		t.Errorf("%+v", sh)
	}

	if sh := linked(t, d, l, "public.open_loans").Shape; sh.Kind != "view" || len(sh.Key) != 0 || !slices.Equal(sh.May, []string{"list"}) {
		t.Errorf("a view: %+v", sh)
	}
	if sh := linked(t, d, l, "public.log").Shape; len(sh.Key) != 0 || !slices.Equal(sh.May, []string{"list"}) {
		t.Errorf("without a key: %+v", sh)
	}
	sh = linked(t, d, l, "public.few").Shape
	if len(sh.Columns) != 3 || !slices.Equal(sh.May, []string{"list", "open", "change"}) || !sh.Columns[1].Change || sh.Columns[2].Change {
		t.Errorf("few rights: %+v", sh)
	}
	sh = linked(t, d, l, "public.numbered").Shape
	if f := sh.Columns; !f[0].Found.Filled || !f[1].Found.Filled || !f[3].Found.Filled || f[2].Found.Max != 3 || !f[2].Found.Needed || !f[2].Add || f[0].Add || !slices.Contains(sh.May, "add") {
		t.Errorf("what is filled in over there: %+v", sh)
	}
	for _, name := range []string{"public.hidden", "public.nothing", "loans", "pg_catalog.pg_class", "", "x\x00"} {
		if _, err := d.Shape(soon(t), l, name); codeOf(err) != "broken other-shape" {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestReport(t *testing.T) {
	d, l := ready(t)
	if r := d.Test(soon(t), l); !r.OK || r.Reads < 10 || r.Writes < 6 || r.Writes >= r.Reads || r.Version == "" || len(r.Notes) != 0 {
		t.Errorf("%+v", r)
	}
	for step, edit := range map[string]func(l *connect.Link){
		"sign-in":  func(l *connect.Link) { l.Secret = "wrong" },
		"database": func(l *connect.Link) { l.Place.Database = "cm_no_such" },
		"allow":    func(l *connect.Link) { l.Place.Port++ },
		"tls":      func(l *connect.Link) { l.Place.TLS = "" },
		"name": func(l *connect.Link) {
			l.Place.Host = "nobody.invalid"
			l.Guard, _ = connect.NewGuard("nobody.invalid:"+strconv.Itoa(l.Place.Port)+";plain", nil)
		},
	} {
		_, l := ready(t)
		edit(l)
		if r := d.Test(soon(t), l); r.OK || r.Step != step || r.Code == "" {
			t.Errorf("%s: %+v", step, r)
		}
	}
	never, err := connect.NewGuard(far.allow, []connect.Never{{Host: l.Place.Host, Port: l.Place.Port, Database: far.name}})
	if err != nil {
		t.Fatal(err)
	}
	l.Guard = never
	if r := d.Test(soon(t), l); r.OK || r.Code != "never" {
		t.Errorf("our own database: %+v", r)
	}
}

// ---- Values ----

func TestValues(t *testing.T) {
	d, l := ready(t)
	tb := linked(t, d, l, "public.kept")
	var cols []string
	for _, c := range tb.Columns {
		cols = append(cols, c.Key)
	}
	rows := []map[string]*string{
		{"id": ptr("1"), "i8": ptr("9223372036854775807"), "n38": ptr("1234567890123456789012345678.0123456789"), "n10": ptr("-0.10"), "free": ptr("0.0000000000000000000010"),
			"ts": ptr("2026-12-24T10:00:00.123456"), "tz": ptr("2026-12-24T03:00:00.5Z"), "ts3": ptr("2026-12-24T10:00:00.125"), "d": ptr("2026-02-28"),
			"b": ptr("false"), "t": ptr(""), "v": ptr("กขค"), "c": ptr("ab"), "u": ptr("6f9619ff-8b86-d011-b42d-00cf4fc964ff"), "e": ptr("it's")},
		{"id": ptr("2"), "i8": ptr("-9223372036854775808"), "n10": ptr("99999999.99"), "ts": ptr("0099-01-01T00:00:00"), "tz": ptr("2026-06-30T23:59:59Z"), "b": ptr("true"), "t": ptr("a\\b\"'\n\tก𝒳")},
	}
	for _, vals := range rows {
		back := &connect.Back{Columns: cols}
		row, err := d.Write(soon(t), l, tb, &connect.Change{Does: "add", Rows: connect.All{}, Values: vals, Back: back}, sent)
		if err != nil {
			t.Fatal(err)
		}
		again, err := d.Open(soon(t), l, tb, &connect.Ask{Rows: connect.All{}, Key: []string{*vals["id"]}, Columns: cols})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cols {
			if text(row.Cells[c]) != text(vals[c]) || text(again.Cells[c]) != text(vals[c]) {
				t.Errorf("%s: %q, then %q, not %q", c, text(row.Cells[c]), text(again.Cells[c]), text(vals[c]))
			}
		}
		// the same once more: nothing to write
		delete(vals, "id")
		if _, err := d.Write(soon(t), l, tb, &connect.Change{Does: "change", Key: row.Key, Rows: connect.All{}, Values: vals}, func([]byte) error {
			t.Error("it was written though nothing differs")
			return nil
		}); err != nil {
			t.Error(err)
		}
	}
	// equal, but not to be compared as text
	if got := ids(t, d, l, tb, connect.Ask{Where: []connect.Test{is("n10", "eq", "-0.1"), is("tz", "in", "2026-12-24T10:00:00.500+07:00"), is("free", "gt", "0")}}); got != "1" {
		t.Errorf("by type: %q", got)
	}
	owner(t, "UPDATE public.kept SET f8 = 1e21, ts = 'infinity' WHERE id = 2")
	r, err := d.Open(soon(t), l, tb, &connect.Ask{Rows: connect.All{}, Key: []string{"2"}, Columns: []string{"f8", "ts"}})
	if err != nil || text(r.Cells["f8"]) != "1000000000000000000000" || text(r.Cells["ts"]) != "infinity" {
		t.Errorf("a large one: %+v %v", r, err)
	}

	for _, c := range []struct{ col, val, code string }{
		{"v", "กขคง", "too-long"}, {"v", "ab  ", "too-long"}, {"n10", "1.005", "wrong-form"}, {"n10", "100000000", "too-large-number"}, {"i8", "9223372036854775808", "too-large-number"},
		{"i8", "1.5", "wrong-form"}, {"n10", "NaN", "wrong-form"}, {"d", "2026-02-30", "wrong-form"}, {"ts3", "2026-12-24T10:00:00.1255", "wrong-form"}, {"tz", "2026-12-24T10:00:00", "wrong-form"},
		{"b", "yes", "wrong-form"}, {"u", "x", "wrong-form"}, {"e", "OPEN", "not-allowed"}, {"t", "a\x00", "wrong-form"}, {"t", "\xff", "wrong-form"},
	} {
		_, err := d.Write(soon(t), l, tb, &connect.Change{Does: "change", Key: []string{"1"}, Rows: connect.All{}, Values: map[string]*string{c.col: &c.val}}, sent)
		if codeOf(err) != "refused "+c.code || fieldsOf(err) != c.col+" "+c.code {
			t.Errorf("%s %q: %v, %s", c.col, c.val, err, fieldsOf(err))
		}
	}
	if got := owner(t, "SELECT v || n10 || i8 FROM public.kept WHERE id = 1"); got != "กขค-0.109223372036854775807" {
		t.Errorf("something was written: %s", got)
	}
}

// texts that try to leave their place, there, back, and in every condition
func TestWords(t *testing.T) {
	d, l := ready(t)
	tb := linked(t, d, l, "public.words")
	words := []string{"", "a", "'", `"`, `\`, `\'`, "$1", "--", "/*", ";", "100%", "a_b", "axb", "{a,b}", "NULL", evil, "' OR '1'='1", "ก", "％"}
	var every []string
	for i, w := range words {
		id := strconv.Itoa(i + 1)
		every = append(every, id)
		if _, err := d.Write(soon(t), l, tb, &connect.Change{Does: "add", Rows: connect.All{connect.Test{Column: "w", Op: "eq", Values: []string{w}}},
			Values: map[string]*string{"id": &id, "w": &w}}, sent); err != nil {
			t.Fatalf("%q: %v", w, err)
		}
		if got := owner(t, "SELECT encode(convert_to(w, 'UTF8'), 'hex') FROM public.words WHERE id = "+id); got != fmt.Sprintf("%x", w) {
			t.Errorf("%q came as %s", w, got)
		}
	}
	owner(t, "INSERT INTO public.words VALUES (99, NULL, 5)")
	all := strings.Join(every, " ")
	if got := ids(t, d, l, tb, connect.Ask{Where: []connect.Test{is("w", "in", words...)}}); got != all {
		t.Errorf("in: %s", got)
	}
	for i, w := range words {
		id := every[i]
		if got := ids(t, d, l, tb, connect.Ask{Where: []connect.Test{is("w", "eq", w)}}); got != id {
			t.Errorf("eq %q: %s", w, got)
		}
		if got := ids(t, d, l, tb, connect.Ask{Where: []connect.Test{is("w", "ne", w)}}); len(strings.Fields(got)) != len(words) || slices.Contains(strings.Fields(got), id) {
			t.Errorf("ne %q: %s", w, got)
		}
		if got := ids(t, d, l, tb, connect.Ask{Where: []connect.Test{is("w", "contains", w)}}); !slices.Contains(strings.Fields(got), id) {
			t.Errorf("contains %q: %s", w, got)
		}
	}
	for _, c := range []struct {
		ask  connect.Ask
		want string
	}{
		{connect.Ask{Where: []connect.Test{is("w", "empty")}}, "99"},
		{connect.Ask{Where: []connect.Test{is("w", "filled")}}, all},
		{connect.Ask{Where: []connect.Test{is("w", "in")}}, ""},
		{connect.Ask{Rows: connect.Any{}}, ""},
		{connect.Ask{Rows: connect.Any{connect.All{is("id", "lte", "1.5")}, is("n", "gt", "4")}}, "1 99"},
		{connect.Ask{Where: []connect.Test{is("id", "eq", "99999999999999999999")}}, ""},
		{connect.Ask{Where: []connect.Test{is("id", "lt", "99999999999999999999"), is("id", "gt", "18")}}, "19 99"},
		{connect.Ask{Q: "_", Find: []string{"w", "n"}}, "12"},
		{connect.Ask{Q: "AX", Find: []string{"w"}}, "13"},
		{connect.Ask{Q: "9", Find: []string{"id", "n"}}, "9 19 99"},
		{connect.Ask{Q: "5", Find: []string{"n"}, Filter: []connect.Test{is("id", "eq", "99")}}, "99"},
	} {
		if got := ids(t, d, l, tb, c.ask); got != c.want {
			t.Errorf("%+v: %q, not %q", c.ask, got, c.want)
		}
	}

	// a table and columns with such names
	tb = linked(t, d, l, evil+"."+evil)
	w := &connect.Change{Does: "add", Rows: connect.All{}, Values: map[string]*string{"id": ptr("1"), evil: ptr(evil), "n $1": ptr("1.50")}, Back: &connect.Back{Columns: []string{evil, "n $1"}}}
	row, err := d.Write(soon(t), l, tb, w, sent)
	if err != nil || text(row.Cells[evil]) != evil || text(row.Cells["n $1"]) != "1.50" {
		t.Fatalf("%+v %v", row, err)
	}
	w.Does, w.Key, w.Values = "change", []string{"1"}, map[string]*string{evil: ptr("x")}
	if row, err = d.Write(soon(t), l, tb, w, sent); err != nil || text(row.Cells[evil]) != "x" {
		t.Errorf("%+v %v", row, err)
	}
	if got := ids(t, d, l, tb, connect.Ask{Sort: evil, Desc: true, Where: []connect.Test{is(evil, "eq", "x")}}); got != "1" {
		t.Errorf("sorted: %s", got)
	}
}

// ---- Lists ----

func TestList(t *testing.T) {
	d, l := ready(t)
	tb := linked(t, d, l, "public.many")
	ask := &connect.Ask{Rows: connect.All{}, Page: 1, Size: 2, Sort: "n", Columns: []string{"n"}}
	for _, c := range []struct {
		page        int
		desc        bool
		where, keys string
		total       int
		how         string
		more        bool
	}{
		{1, false, "", "4 5", connect.CountTo, "over", true},
		{1, true, "", "10050 10049", connect.CountTo, "over", true},
		{5025, true, "", "2 3", connect.CountTo, "over", false}, // those without a value stand last, both ways
		{5025, false, "", "2 3", connect.CountTo, "over", false},
		{1, false, "5", "4 5", 5, "exact", true},
		{3, false, "5", "3", 5, "exact", false},
		{4, false, "5", "", 5, "exact", false},
	} {
		ask.Page, ask.Desc, ask.Where = c.page, c.desc, nil
		if c.where != "" {
			ask.Where = []connect.Test{is("id", "lte", c.where)}
		}
		p, err := d.List(soon(t), l, tb, ask)
		if err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, r := range p.Rows {
			if keys = append(keys, r.Key[0]); len(r.Cells) != 1 {
				t.Errorf("more than was asked: %v", r.Cells)
			}
		}
		if strings.Join(keys, " ") != c.keys || p.Total != c.total || p.How != c.how || p.More != c.more {
			t.Errorf("%+v: %v %d %s %v", c, keys, p.Total, p.How, p.More)
		}
	}
	d.Forget(l.Pool[:3])
	if got := ids(t, d, l, tb, connect.Ask{Where: []connect.Test{is("id", "eq", "7")}}); got != "7" {
		t.Errorf("after Forget: %s", got)
	}

	// without a key, and with one that is none
	tb = linked(t, d, l, "public.log")
	if p, err := d.List(soon(t), l, tb, &connect.Ask{Rows: connect.All{}, Page: 1, Size: 5, Columns: []string{"b"}}); err != nil || len(p.Rows) != 3 || p.Rows[0].Key != nil || text(p.Rows[2].Cells["b"]) != "3" {
		t.Errorf("without a key: %+v %v", p, err)
	}
	tb.ID = []string{"a"}
	for key, want := range map[string]string{"x": "broken key-twice", "y": "", "z": "gone"} {
		if _, err := d.Open(soon(t), l, tb, &connect.Ask{Rows: connect.All{}, Key: []string{key}, Columns: []string{"b"}}); codeOf(err) != want {
			t.Errorf("%s: %v", key, err)
		}
	}
}

func TestLimits(t *testing.T) {
	d, l := ready(t)
	few := *l
	few.KB, few.Pool = 1, "few"
	many := linked(t, d, l, "public.many")
	if _, err := d.List(soon(t), &few, many, &connect.Ask{Rows: connect.All{}, Page: 1, Size: 500, Columns: []string{"id", "n"}}); codeOf(err) != "refused too-large" {
		t.Errorf("a long list: %v", err)
	}
	if p, err := d.List(soon(t), &few, many, &connect.Ask{Rows: connect.All{}, Page: 1, Size: 20, Columns: []string{"id"}}); err != nil || len(p.Rows) != 20 {
		t.Errorf("after it: %v", err)
	}

	// one cell of 100 MB stays over there
	owner(t, "INSERT INTO public.big VALUES (1, repeat('x', 104857600)), (2, 'y')")
	big := linked(t, d, l, "public.big")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := d.Open(soon(t), l, big, &connect.Ask{Rows: connect.All{}, Key: []string{"1"}, Columns: []string{"body"}})
	runtime.ReadMemStats(&after)
	if codeOf(err) != "refused too-large" || after.TotalAlloc-before.TotalAlloc > 16<<20 {
		t.Errorf("100 MB: %v, %d bytes", err, after.TotalAlloc-before.TotalAlloc)
	}
	if r, err := d.Open(soon(t), l, big, &connect.Ask{Rows: connect.All{}, Key: []string{"2"}, Columns: []string{"body"}}); err != nil || text(r.Cells["body"]) != "y" {
		t.Errorf("the row beside it: %v", err)
	}

	// over there it stops before we do
	slow := linked(t, d, l, "public.slow")
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := d.List(ctx, l, slow, &connect.Ask{Rows: connect.All{}, Page: 1, Size: 5, Columns: []string{"n"}}); codeOf(err) != "slow" || time.Since(start) > 3*time.Second {
		t.Errorf("slow: %v after %v", err, time.Since(start))
	}
	ctx, cancel = context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	if _, err := d.List(ctx, l, slow, &connect.Ask{Rows: connect.All{}, Page: 1, Size: 5, Columns: []string{"n"}}); !errors.Is(err, context.Canceled) {
		t.Errorf("called off: %v", err)
	}

	// one connection serves them all, one after the other
	one := *l
	one.Together, one.Pool = 1, "one"
	owner(t, "INSERT INTO public.race VALUES (50, 'a') ON CONFLICT DO NOTHING")
	race := linked(t, d, l, "public.race")
	ends := make(chan error, 20)
	for i := range cap(ends) {
		go func() {
			var err error
			if i%2 == 0 {
				_, err = d.Open(soon(t), &one, race, &connect.Ask{Rows: connect.All{}, Key: []string{"50"}, Columns: []string{"v"}})
			} else {
				_, err = d.Write(soon(t), &one, race, &connect.Change{Does: "change", Key: []string{"50"}, Rows: connect.All{}, Values: map[string]*string{"v": ptr(strconv.Itoa(i))}}, sent)
			}
			ends <- err
		}()
	}
	for range cap(ends) {
		if err := <-ends; err != nil {
			t.Errorf("one connection: %v", err)
		}
	}
}

// ---- Writing ----

func TestTwoAtOnce(t *testing.T) {
	d, l := ready(t)
	owner(t, "INSERT INTO public.race VALUES (1, 'start')")
	tb := linked(t, d, l, "public.race")
	type end struct {
		val string
		err error
	}
	was := "start"
	for i := range 200 {
		seen, ends := was, make(chan end, 2)
		for _, who := range []string{"a", "b"} {
			go func() {
				val := strconv.Itoa(i) + who
				_, err := d.Write(soon(t), l, tb, &connect.Change{Does: "change", Key: []string{"1"}, Rows: connect.All{}, Values: map[string]*string{"v": &val},
					Seen: []string{"v"}, Back: &connect.Back{Columns: []string{"v"}}, Differs: func(now *connect.Row) []string {
						if text(now.Cells["v"]) != seen {
							return []string{"v"}
						}
						return nil
					}}, sent)
				ends <- end{val, err}
			}()
		}
		x, y := <-ends, <-ends
		if x.err != nil {
			x, y = y, x
		}
		var f *connect.Fault
		if x.err != nil || !errors.As(y.err, &f) || f.Kind != connect.Changed || f.Now == nil || text(f.Now.Cells["v"]) != x.val || !slices.Equal(f.Differ, []string{"v"}) {
			t.Fatalf("round %d: %v, %v", i, x.err, y.err)
		}
		was = x.val
	}
	if got := owner(t, "SELECT v FROM public.race WHERE id = 1"); got != was {
		t.Errorf("%s stands there, not %s", got, was)
	}
	ends := make(chan string, 2)
	for range 2 {
		go func() {
			_, err := d.Write(soon(t), l, tb, &connect.Change{Does: "remove", Key: []string{"1"}, Rows: connect.All{}}, sent)
			ends <- codeOf(err)
		}()
	}
	if got := []string{<-ends, <-ends}; !slices.Contains(got, "") || !slices.Contains(got, "gone") {
		t.Errorf("two removes: %q", got)
	}
}

func TestRules(t *testing.T) {
	d, l := ready(t)
	owner(t, `INSERT INTO public.loans (id, unit, borrower, code, sum) VALUES (1, 'N', 'Ann', 'aaa', 5), (2, 'S', 'Ben', 'bbb', 5), (3, NULL, 'Cid', NULL, 5), (4, 'N', 'Dan', NULL, 5);
		INSERT INTO public.holds VALUES (1); INSERT INTO public.parts VALUES (4, 1), (4, 2)`)
	tb := linked(t, d, l, "public.loans")
	north := connect.Any{connect.All{is("unit", "eq", "N")}}
	if got := ids(t, d, l, tb, connect.Ask{Rows: north}); got != "1 4" {
		t.Errorf("rows of N: %s", got)
	}
	for key, want := range map[string]string{"1": "", "2": "gone", "3": "gone", "9": "gone", "x": "gone"} {
		if _, err := d.Open(soon(t), l, tb, &connect.Ask{Rows: north, Key: []string{key}, Columns: []string{"id"}}); codeOf(err) != want {
			t.Errorf("open %s: %v", key, err)
		}
	}
	vals := func(kv ...string) map[string]*string {
		m := map[string]*string{}
		for i := 0; i < len(kv); i += 2 {
			if m[kv[i]] = &kv[i+1]; kv[i+1] == "-" {
				m[kv[i]] = nil
			}
		}
		return m
	}
	before := owner(t, "SELECT md5(string_agg(l::text, '|' ORDER BY id)) FROM public.loans l")
	for _, c := range []struct {
		name, does, key string
		vals            map[string]*string
		where           []connect.Test
		code, fields    string
	}{
		{"another unit", "change", "2", vals("borrower", "x"), nil, "gone", ""},
		{"no unit", "change", "3", vals("borrower", "x"), nil, "gone", ""},
		{"no such row", "change", "x", vals("borrower", "x"), nil, "gone", ""},
		{"not now", "change", "1", vals("borrower", "x"), []connect.Test{is("status", "eq", "closed")}, "refused not-now", ""},
		{"away", "change", "1", vals("unit", "S"), nil, "refused not-yours", ""},
		{"into none", "change", "1", vals("unit", "-"), nil, "refused not-yours", ""},
		{"no such unit", "change", "1", vals("unit", "X"), nil, "refused not-there", "unit not-there"},
		{"twice", "change", "1", vals("code", "bbb"), nil, "refused unique", "code unique"},
		{"below none", "change", "1", vals("sum", "-1"), nil, "refused not-allowed", "sum not-allowed"},
		{"not in the list", "change", "1", vals("kind", "z"), nil, "refused not-allowed", "kind not-allowed"},
		{"emptied", "change", "1", vals("borrower", "-"), nil, "refused needed", "borrower needed"},
		{"add for another unit", "add", "", vals("id", "8", "unit", "S", "borrower", "x"), nil, "refused not-yours", ""},
		{"add without", "add", "", vals("id", "8", "unit", "N", "borrower", "-"), nil, "refused needed", "borrower needed"},
		{"add twice", "add", "", vals("id", "1", "unit", "N", "borrower", "x"), nil, "refused unique", "id unique"},
		{"remove of another unit", "remove", "2", nil, nil, "gone", ""},
		{"remove not now", "remove", "4", nil, []connect.Test{is("status", "eq", "closed")}, "refused not-now", ""},
		{"remove in use", "remove", "1", nil, nil, "refused still-used", ""},
		{"a wrong name", "change", "1", vals("nothing", "x"), nil, "error: pg: a value for a column that is not there", ""},
	} {
		w := &connect.Change{Does: c.does, Rows: north, Where: c.where, Values: c.vals}
		if c.key != "" {
			w.Key = []string{c.key}
		}
		_, err := d.Write(soon(t), l, tb, w, func([]byte) error { t.Errorf("%s: it went on", c.name); return nil })
		if codeOf(err) != c.code || fieldsOf(err) != c.fields {
			t.Errorf("%s: %v, %s; not %s, %s", c.name, err, fieldsOf(err), c.code, c.fields)
		}
	}
	// taken back at the last moment
	mine := errors.New("no longer")
	if _, err := d.Write(soon(t), l, tb, &connect.Change{Does: "change", Key: []string{"1"}, Rows: north, Values: vals("borrower", "x")}, func([]byte) error { return mine }); !errors.Is(err, mine) {
		t.Errorf("taken back: %v", err)
	}
	if after := owner(t, "SELECT md5(string_agg(l::text, '|' ORDER BY id)) FROM public.loans l"); after != before {
		t.Error("something was written")
	}

	// good ones, and who sees what
	open := []connect.Test{is("status", "eq", "open")}
	row, err := d.Write(soon(t), l, tb, &connect.Change{Does: "add", Rows: north, Values: vals("id", "8", "borrower", "Eve", "status", "-"), Set: vals("unit", "N"), Back: &connect.Back{Columns: []string{"borrower", "status"}, Where: open}}, sent)
	if err != nil || row == nil || len(row.Cells) != 2 || text(row.Cells["status"]) != "open" || row.Key[0] != "8" {
		t.Errorf("add: %+v %v", row, err)
	}
	row, err = d.Write(soon(t), l, tb, &connect.Change{Does: "change", Key: []string{"8"}, Rows: north, Where: open, Values: vals("status", "closed"), Back: &connect.Back{Columns: []string{"borrower"}, Where: open}}, sent)
	if err != nil || row != nil || owner(t, "SELECT status FROM public.loans WHERE id = 8") != "closed" {
		t.Errorf("closed: %+v %v", row, err)
	}
	var f *connect.Fault
	_, err = d.Write(soon(t), l, tb, &connect.Change{Does: "remove", Key: []string{"8"}, Rows: north, Seen: []string{"borrower"}, Differs: func(*connect.Row) []string { return []string{"borrower"} }}, sent)
	if !errors.As(err, &f) || f.Kind != connect.Changed || f.Now != nil || f.Differ != nil {
		t.Errorf("changed, for somebody who may not see it: %+v", f)
	}
	if _, err = d.Write(soon(t), l, tb, &connect.Change{Does: "remove", Key: []string{"4"}, Rows: north}, sent); err != nil || owner(t, "SELECT count(*) FROM public.parts") != "0" {
		t.Errorf("remove: %v", err)
	}

	// numbers that are given over there
	nr := linked(t, d, l, "public.numbered")
	if row, err = d.Write(soon(t), l, nr, &connect.Change{Does: "add", Rows: connect.All{}, Values: vals("a", "abc"), Back: &connect.Back{Columns: []string{"id", "twice"}}}, sent); err != nil || row.Key[0] != "1" || text(row.Cells["twice"]) != "2" {
		t.Errorf("numbered: %+v %v", row, err)
	}
	// rights on one column only, and a row somebody else holds
	fewer := linked(t, d, l, "public.few")
	if _, err = d.Write(soon(t), l, fewer, &connect.Change{Does: "change", Key: []string{"1"}, Rows: connect.All{}, Values: vals("a", "z"), Seen: []string{"b"}, Back: &connect.Back{Columns: []string{"a", "b"}}}, sent); err != nil {
		t.Errorf("one column: %v", err)
	}
	if _, err = d.Write(soon(t), l, fewer, &connect.Change{Does: "change", Key: []string{"1"}, Rows: connect.All{}, Values: vals("b", "z")}, sent); codeOf(err) != "broken rights" {
		t.Errorf("the other column: %v", err)
	}
	owner(t, "BEGIN; SELECT 1 FROM public.few WHERE id = 1 FOR UPDATE")
	_, err = d.Write(soon(t), l, fewer, &connect.Change{Does: "change", Key: []string{"1"}, Rows: connect.All{}, Values: vals("a", "y")}, sent)
	owner(t, "ROLLBACK")
	if codeOf(err) != "busy locked" {
		t.Errorf("held: %v", err)
	}
	// a rule that is looked at only with COMMIT: a clear no
	went := 0
	_, err = d.Write(soon(t), l, linked(t, d, l, "public.late"), &connect.Change{Does: "add", Rows: connect.All{}, Values: vals("id", "2", "u", "1")}, func([]byte) error { went++; return nil })
	if codeOf(err) != "refused unique" || fieldsOf(err) != "u unique" || went != 1 {
		t.Errorf("late: %v, %s", err, fieldsOf(err))
	}
}

// ---- Cut lines ----

// between stands between us and the database. The first message with word in it
// is cut: before it goes on, while it does, or when the answer is there.
type between struct {
	net.Listener
	word, how string
	shut      bool // nobody gets through afterwards
	done      atomic.Bool
}

func (b *between) serve() {
	for {
		in, err := b.Accept()
		if err != nil {
			return
		}
		if b.shut && b.done.Load() {
			in.Close()
			continue
		}
		out, err := net.Dial("tcp", net.JoinHostPort(far.host, strconv.Itoa(far.port)))
		if err != nil {
			in.Close()
			continue
		}
		go b.carry(in, out)
	}
}

func (b *between) carry(in, out net.Conn) {
	defer in.Close()
	defer out.Close()
	var drop atomic.Bool
	answer := make(chan bool, 1)
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := out.Read(buf)
			if err != nil {
				in.Close()
				return
			}
			if drop.Load() {
				select {
				case answer <- true:
				default:
				}
				continue
			}
			if _, err := in.Write(buf[:n]); err != nil {
				return
			}
		}
	}()
	buf := make([]byte, 64<<10)
	for {
		n, err := in.Read(buf)
		if err != nil {
			return
		}
		cut := bytes.Contains(buf[:n], []byte(b.word)) && b.done.CompareAndSwap(false, true)
		if cut && b.how == "before" {
			return
		}
		if cut && b.how == "after" {
			drop.Store(true)
		}
		if _, err := out.Write(buf[:n]); err != nil {
			return
		}
		if cut && b.how == "after" {
			select {
			case <-answer:
			case <-time.After(5 * time.Second):
			}
		}
		if cut {
			return
		}
	}
}

func TestUnknown(t *testing.T) {
	here, l := ready(t)
	const update, commit = `UPDATE "public"`, "COMMIT\x00"
	tb := linked(t, here, l, "public.race")
	for i, c := range []struct {
		word, how string
		shut      bool
		code      string // "*" = as the database says
	}{
		{update, "before", false, "down"}, {update, "during", false, "down"}, {update, "after", false, "down"},
		{commit, "before", false, "down"}, {commit, "during", false, "*"}, {commit, "after", false, ""},
		{commit, "before", true, "unknown"}, {commit, "after", true, "unknown"},
	} {
		name := strings.TrimSuffix(strings.Fields(c.word)[0], "\x00") + " " + c.how
		id := strconv.Itoa(100 + i)
		owner(t, "INSERT INTO public.race VALUES ("+id+", 'old')")
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		b := &between{Listener: ln, word: c.word, how: c.how, shut: c.shut}
		go b.serve()
		port := ln.Addr().(*net.TCPAddr).Port
		d := New()
		var proof []byte
		row, err := d.Write(soon(t), link(t, "127.0.0.1", port, "127.0.0.0/8:"+strconv.Itoa(port)+";plain"), tb,
			&connect.Change{Does: "change", Key: []string{id}, Rows: connect.All{}, Values: map[string]*string{"v": ptr("new")}, Back: &connect.Back{Columns: []string{"v"}}},
			func(p []byte) error { proof = p; return nil })
		// cut during the update its answer may still have come through, or not
		if (proof != nil) != (c.word == commit) && (c.word != update || c.how != "during") {
			t.Errorf("%s: sent %v", name, proof != nil)
		}
		fate := connect.CannotSay
		if proof != nil {
			for range 20 { // until the other side has seen that the line is cut
				if fate, _ = here.Settle(soon(t), l, proof); fate != connect.CannotSay {
					break
				}
				time.Sleep(200 * time.Millisecond)
			}
			var p map[string]string
			if err := json.Unmarshal(proof, &p); err != nil {
				t.Fatal(err)
			}
			p["start"] = "1.5"
			other, _ := json.Marshal(p)
			if fate, err := here.Settle(soon(t), l, other); fate != connect.CannotSay || err != nil {
				t.Errorf("%s: after a new start it still says %d, %v", name, fate, err)
			}
		}
		saved := owner(t, "SELECT v FROM public.race WHERE id = "+id) == "new"
		if saved != (fate == connect.Saved) {
			t.Errorf("%s: saved %v, but settled as %d", name, saved, fate)
		}
		code := codeOf(err)
		if c.code != "*" && code != c.code || code == "" != saved && code != "unknown" || code == "" && text(row.Cells["v"]) != "new" {
			t.Errorf("%s: %q, not %q; saved %v", name, code, c.code, saved)
		}
		d.Close()
		ln.Close()
	}
	if fate, err := here.Settle(soon(t), l, []byte("x")); fate != connect.CannotSay || err == nil {
		t.Error("a proof that is none")
	}
}

// a client that falls silent lets go of the row
func TestSilent(t *testing.T) {
	d, l := ready(t)
	d.hold = time.Second
	owner(t, "INSERT INTO public.race VALUES (200, 'old')")
	_, err := d.Write(soon(t), l, linked(t, d, l, "public.race"), &connect.Change{Does: "change", Key: []string{"200"}, Rows: connect.All{}, Values: map[string]*string{"v": ptr("new")}}, func([]byte) error {
		time.Sleep(2 * time.Second)
		owner(t, "SELECT v FROM public.race WHERE id = 200 FOR UPDATE NOWAIT")
		return nil
	})
	if codeOf(err) != "down" || owner(t, "SELECT v FROM public.race WHERE id = 200") != "old" {
		t.Errorf("silent: %v", err)
	}
}
