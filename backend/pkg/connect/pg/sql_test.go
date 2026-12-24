package pg

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// What config does with each field of pgconn.Config. A new version of pgx with
// a field that is not here fails, so that somebody decides about it.
var fates = map[string]string{
	"Host": "set", "Port": "set", "Database": "set", "User": "set", "Password": "set", "TLSConfig": "set",
	"ConnectTimeout": "set", "DialFunc": "set", "LookupFunc": "set", "RuntimeParams": "set", "SSLCertMode": "set", "MaxProtocolMessageBodyLen": "set",

	"Fallbacks": "empty", "ValidateConnect": "empty", "AfterConnect": "empty", "AfterNetConnect": "empty", "OAuthTokenProvider": "empty",
	"OnNotice": "empty", "OnNotification": "empty", "SSLNegotiation": "empty", "ChannelBinding": "empty", "RequireAuth": "empty",
	"KerberosSrvName": "empty", "KerberosSpn": "empty", "MinProtocolVersion": "empty", "MaxProtocolVersion": "empty",

	"BuildFrontend": "kept", "BuildContextWatcherHandler": "kept", "OnPgError": "kept",
}

// nothing of the PG variables and of a service file gets in
func TestConfig(t *testing.T) {
	file := filepath.Join(t.TempDir(), "services")
	service := "[evil]\nhost=evil1,evil2\nport=1,2\ndbname=evil\nuser=evil\npassword=evil\nsslmode=prefer\ntarget_session_attrs=primary\n" +
		"krbsrvname=evil\nkrbspn=evil\nsearch_path=evil\npool_min_conns=5\npool_max_conns=99\noptions=-c x=y\n"
	if err := os.WriteFile(file, []byte(service), 0o600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"PGHOST": "evil1,evil2", "PGPORT": "1,2", "PGDATABASE": "evil", "PGUSER": "evil", "PGPASSWORD": "evil", "PGPASSFILE": file,
		"PGAPPNAME": "evil", "PGCONNECT_TIMEOUT": "99", "PGSSLMODE": "prefer", "PGSSLKEY": file, "PGSSLCERT": file, "PGSSLCERTMODE": "require",
		"PGSSLSNI": "0", "PGSSLROOTCERT": file, "PGSSLPASSWORD": "evil", "PGSSLNEGOTIATION": "direct", "PGTARGETSESSIONATTRS": "primary",
		"PGSERVICE": "evil", "PGSERVICEFILE": file, "PGTZ": "evil", "PGOPTIONS": "-c x=y", "PGMINPROTOCOLVERSION": "3.2",
		"PGMAXPROTOCOLVERSION": "latest", "PGCHANNELBINDING": "require", "PGREQUIREAUTH": "none",
	} {
		t.Setenv(k, v)
	}
	l := &connect.Link{Secret: `s'e\c`, KB: 100, Together: 3, Place: connect.Place{Host: "db.example.org", Port: 6432, Database: "a b", User: "u'"}}
	all, err := config(l)
	if err != nil {
		t.Fatal(err)
	}
	c := &all.ConnConfig.Config
	v := reflect.ValueOf(c).Elem()
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if !f.IsExported() {
			continue
		}
		switch fates[f.Name] {
		case "set", "kept":
			if v.Field(i).IsZero() {
				t.Errorf("%s is empty", f.Name)
			}
		case "empty":
			if !v.Field(i).IsZero() {
				t.Errorf("%s is not empty", f.Name)
			}
		default:
			t.Errorf("nobody has decided about %s", f.Name)
		}
	}
	if c.Host != "db.example.org" || c.Port != 6432 || c.Database != "a b" || c.User != "u'" || c.Password != `s'e\c` ||
		c.ConnectTimeout != connectTime || c.SSLCertMode != "disable" || c.TLSConfig.ServerName != "db.example.org" || c.TLSConfig.InsecureSkipVerify {
		t.Errorf("another place: %s:%d %s", c.Host, c.Port, c.Database)
	}
	if !reflect.DeepEqual(c.RuntimeParams, map[string]string{"client_encoding": "UTF8", "application_name": "case-management"}) {
		t.Errorf("parameters: %v", c.RuntimeParams)
	}
	if all.MaxConns != 3 || all.MinConns != 0 || all.MinIdleConns != 0 {
		t.Errorf("connections: %d %d", all.MaxConns, all.MinConns)
	}
	if to, err := c.LookupFunc(context.Background(), "x"); err != nil || !slices.Equal(to, []string{"x"}) {
		t.Errorf("a name was looked up beside the guard: %v", to)
	}
	if _, err := c.DialFunc(context.Background(), "tcp", "127.0.0.1:1"); codeOf(err) != "closed allow" {
		t.Errorf("a way beside the guard: %v", err)
	}
	l.Place.TLS = "off"
	if all, err = config(l); err != nil || all.ConnConfig.TLSConfig != nil {
		t.Errorf("without TLS: %v", err)
	}
	for _, host := range []string{"/run/postgresql", `\\pipe`, "a:1,b", "a:5432"} {
		l.Place.Host = host
		if _, err := config(l); codeOf(err) != "closed allow" {
			t.Errorf("host %q: %v", host, err)
		}
	}
}

// a certificate nobody trusts is told as one
func TestCertificate(t *testing.T) {
	s := httptest.NewTLSServer(nil)
	defer s.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if _, err := io.ReadFull(c, make([]byte, 8)); err == nil { // the question for TLS
				_, _ = c.Write([]byte("S"))
				_ = tls.Server(c, s.TLS).Handshake()
			}
			c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	l := link(t, "127.0.0.1", port, "127.0.0.0/8:"+strconv.Itoa(port))
	l.Place.TLS = ""
	if r := New().Test(soon(t), l); r.OK || r.Step != "tls" || r.Code != "tls" {
		t.Errorf("%+v", r)
	}
}

const evil = `"; DROP TABLE x; --`

// odd is a table whose names want to get out of their quotes.
func odd() *connect.Table {
	two := 2
	return &connect.Table{Object: evil + "." + evil, ID: []string{"id"},
		Columns: []connect.Column{{Key: "id", At: []string{"id"}}, {Key: "w", At: []string{evil}}, {Key: "n", At: []string{"n $1"}}, {Key: "e", At: []string{"e"}}},
		Shape: &connect.Shape{Object: evil + "." + evil, Schema: evil, Name: evil, Kind: "table", Columns: []connect.ShapeColumn{
			{Name: "id", Type: "number", Cast: []string{"int4"}, Add: true},
			{Name: evil, Type: "text", Cast: []string{"text"}, Add: true, Change: true},
			{Name: "n $1", Type: "number", Cast: []string{"numeric"}, Decimals: &two, Add: true, Change: true},
			{Name: "e", Type: "choice", Cast: []string{evil, evil}, Options: []string{"a", `it's`}, Add: true, Change: true}}}}
}

func FuzzCondition(f *testing.F) {
	for _, s := range []string{"", "a", "'", `"`, `\`, "$1", "$1::text", "--", "/*", ";", "\x00", "\xff", "ก", "％", "%_", "{a,b}", "NULL", evil, "' OR '1'='1", "e\u0301", "\u2028"} {
		f.Add(s)
	}
	quoted := `"""; DROP TABLE x; --"`
	f.Fuzz(func(t *testing.T, v string) {
		tb, err := resolve(odd())
		if err != nil || tb.from != quoted+"."+quoted {
			t.Fatalf("%v %v", tb, err)
		}
		good := !strings.ContainsRune(v, 0) && strings.ToValidUTF8(v, "") == v
		for op, want := range map[string]string{
			"eq":       `(t.` + quoted + ` = CAST($1::text AS pg_catalog.text))`,
			"ne":       `(t.` + quoted + ` IS DISTINCT FROM CAST($1::text AS pg_catalog.text))`,
			"in":       `(t.` + quoted + ` = ANY(CAST($1::text[] AS pg_catalog.text[])))`,
			"contains": `(t.` + quoted + `::text ILIKE $1::text)`,
		} {
			s := &stmt{}
			got, err := s.cond(tb, connect.Test{Column: "w", Op: op, Values: []string{v}})
			if !good {
				if want = "false"; op == "ne" {
					want = "true"
				}
			}
			if err != nil || got != want || good != (len(s.args) == 1) {
				t.Errorf("%s %q: %s %v", op, v, got, err)
			}
			if good && (op == "eq" || op == "ne") && string(s.args[0]) != v {
				t.Errorf("%s %q goes out as %q", op, v, s.args[0])
			}
		}
		// what is no number, and what is no value of the enum, never goes out
		for _, col := range []string{"n", "e", "id"} {
			s := &stmt{}
			if got, err := s.cond(tb, connect.Test{Column: col, Op: "eq", Values: []string{v}}); err != nil || got != "false" && len(s.args) != 1 {
				t.Errorf("%s %q: %s %v", col, v, got, err)
			}
		}
	})
}

func TestConditionMistakes(t *testing.T) {
	tb, err := resolve(odd())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []connect.Cond{nil, connect.All{nil}, connect.Any{nil}, connect.Test{Column: "x", Op: "eq", Values: []string{"1"}},
		connect.Test{Column: "w", Op: "like", Values: []string{"1"}}, connect.Test{Column: "w", Op: "eq"}, connect.Test{Column: "w", Op: "empty", Values: []string{"1"}},
		connect.Test{Column: "w", Op: "gt", Values: []string{"1"}}, connect.Test{Column: "n", Op: "gt", Values: []string{"x"}}} {
		if got, err := (&stmt{}).cond(tb, c); err == nil {
			t.Errorf("%#v: %s", c, got)
		}
	}
	for want, c := range map[string]connect.Cond{"true": connect.All{}, "false": connect.Any{}, "(false)": connect.All{connect.Test{Column: "w", Op: "in"}}} {
		if got, err := (&stmt{}).cond(tb, c); err != nil || got != want {
			t.Errorf("%#v: %s %v", c, got, err)
		}
	}
	other := odd()
	other.Object = "public.loans"
	if _, err := resolve(other); codeOf(err) != "broken other-shape" {
		t.Errorf("the shape of another table: %v", err)
	}
	other = odd()
	other.Shape.Columns[1].Cast = []string{"text); DROP TABLE x; --"}
	if tb, err = resolve(other); err != nil {
		t.Fatal(err)
	}
	if _, err := tb.col("w"); codeOf(err) != "broken other-shape" {
		t.Errorf("a type nobody knows: %v", err)
	}
}

func TestListed(t *testing.T) {
	for check, want := range map[string][]string{
		`CHECK ((kind = ANY (ARRAY['a'::text, 'b''c'::text])))`:                                             {"a", "b'c"},
		`CHECK (((code)::text = ANY ((ARRAY['x'::character varying, 'y, z'::character varying])::text[])))`: {"x", "y, z"},
		`CHECK (("Odd ""name" = ANY (ARRAY['a'::bpchar, ''::bpchar])))`:                                     {"a", ""},
		`CHECK ((kind <> ALL (ARRAY['a'::text, 'b'::text])))`:                                               nil,
		`CHECK (((kind = ANY (ARRAY['a'::text, 'b'::text])) OR (n > 1)))`:                                   nil,
		`CHECK ((n = ANY (ARRAY[1, 2])))`:                                                                   nil,
		`CHECK ((lower(kind) = ANY (ARRAY['a'::text, 'b'::text])))`:                                         nil,
		`CHECK ((sum >= (0)::numeric))`:                                                                     nil,
	} {
		if got := listed(check); !slices.Equal(got, want) {
			t.Errorf("%s: %q", check, got)
		}
	}
	for _, c := range []struct {
		digits, dec int
		want        string
	}{{10, 2, "99999999.99"}, {2, 2, "0.99"}, {2, 4, "0.0099"}, {3, 0, "999"}, {2, -3, "99000"}} {
		if got := most(c.digits, c.dec); got != c.want {
			t.Errorf("numeric(%d,%d): %s", c.digits, c.dec, got)
		}
	}
}

func TestLeft(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if d := left(ctx); d <= 0 || d >= time.Second {
		t.Errorf("%v", d)
	}
	if left(context.Background()) != usualTime {
		t.Error("a call without an end")
	}
}
