package app_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect/pg"
)

const farTables = `
CREATE TABLE public.loans (loan_no text PRIMARY KEY, item varchar(10) NOT NULL, unit text, state text DEFAULT 'open' CHECK (state IN ('open', 'closed')),
  amount numeric(10,2), note text, citizen text);
CREATE TABLE public.parts (loan text REFERENCES public.loans ON DELETE CASCADE, n int4);
INSERT INTO public.loans VALUES ('L1', 'tent', 'AG1', 'open', 10.5, 'n1', '1101'), ('L2', 'lamp', 'AG2', 'open', 2, 'n2', '1102'),
  ('L3', 'rope', 'AG1', 'closed', 3, 'n3', '1103'), ('L4', 'boat', NULL, 'open', 4, 'n4', '1104');
GRANT SELECT, INSERT, UPDATE, DELETE ON public.loans TO %s;`

// farPlace makes a database next to the one of the tests, with an account that
// may use one table. sql asks it with every right.
func farPlace(t *testing.T) (p connect.Place, secret string, sql func(q string) string) {
	t.Helper()
	at := os.Getenv("CM_TEST_DATABASE_URL")
	if at == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conf, err := pgconn.ParseConfig(at)
	must(t, err)
	run := func(ctx context.Context, c *pgconn.PgConn, q string) string {
		rs, err := c.Exec(ctx, q).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rs {
			for _, row := range r.Rows {
				for _, v := range row {
					out = append(out, string(v))
				}
			}
		}
		return strings.Join(out, " ")
	}
	first, err := pgconn.ConnectConfig(ctx, conf)
	must(t, err)
	name := "cm_far_" + strings.ToLower(rand.Text()[:10])
	secret = rand.Text()
	var owner *pgconn.PgConn
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if owner != nil {
			_ = owner.Close(ctx)
		}
		_, _ = first.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)").ReadAll()
		_, _ = first.Exec(ctx, "DROP ROLE IF EXISTS "+name).ReadAll()
		_ = first.Close(ctx)
	})
	run(ctx, first, "CREATE DATABASE "+name+" TEMPLATE template0")
	run(ctx, first, "CREATE ROLE "+name+" LOGIN PASSWORD '"+secret+"'")
	conf.Database = name
	owner, err = pgconn.ConnectConfig(ctx, conf)
	must(t, err)
	run(ctx, owner, fmt.Sprintf(farTables, name))

	to, err := net.DefaultResolver.LookupHost(ctx, conf.Host)
	must(t, err)
	allow := ""
	for _, a := range to {
		allow += net.JoinHostPort(a, strconv.Itoa(int(conf.Port))) + ";plain,"
	}
	t.Setenv("CM_SOURCE_ALLOW", allow)
	return connect.Place{Kind: "postgres", Host: to[0], Port: int(conf.Port), Database: name, User: name, TLS: "off"}, secret,
		func(q string) string { return run(context.Background(), owner, q) }
}

// deaf loses the answer to a write: "saved" after it went through, "lost" when
// it never did.
type deaf struct {
	connect.Driver
	how string
}

func (d *deaf) Write(ctx context.Context, l *connect.Link, t *connect.Table, w *connect.Change, sent func(proof []byte) error) (*connect.Row, error) {
	stop := errors.New("the line is dead")
	row, err := d.Driver.Write(ctx, l, t, w, func(proof []byte) error {
		if err := sent(proof); err != nil || d.how != "lost" {
			return err
		}
		return stop
	})
	if d.how == "saved" && err == nil || errors.Is(err, stop) {
		return nil, &connect.Fault{Kind: connect.Unknown}
	}
	return row, err
}

// The whole way, from a person to a table in a real database and back.
func TestRecordsOfARealDatabase(t *testing.T) {
	place, secret, sql := farPlace(t)
	r := loans(t)
	far := &deaf{Driver: pg.New()}
	t.Cleanup(far.Close)
	app.SetDriver(r.s, "postgres", far)
	r.alter(func(x *app.Source) { x.Place = place })
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "broken" {
		t.Errorf("without its password: %+v", x)
	}
	_, err := r.s.SetSourceSecret(r.ctx, sysAdmin, r.src, secret)
	must(t, err)
	if x, err := r.s.CheckSource(r.ctx, sysAdmin, r.src); err != nil || !x.OK || x.Reads != 1 || x.Writes != 1 {
		t.Fatalf("%+v %v", x, err)
	}
	if f, err := r.s.MatchNeed(r.ctx, designer, "alpha", "loans_db", r.src); err != nil || !f.Fits {
		t.Fatalf("%+v %v", f, err)
	}
	r.approve(approver)

	sorted := func(x answered) []string {
		l := numbers(x)
		slices.Sort(l)
		return l
	}
	for who, want := range map[*app.Actor][]string{&r.ana: {"L1", "L3"}, &r.ben: {"L2"}, &r.cho: {"L1", "L2", "L3", "L4"}} {
		if x := r.list(*who, app.RowsAsk{}); x.Outcome != "ok" || !slices.Equal(sorted(x), want) {
			t.Errorf("%s gets %+v", who.ID, x)
		}
	}
	if x := r.list(r.ana, app.RowsAsk{Q: "%%"}); x.Outcome != "ok" || len(x.Rows) != 0 {
		t.Errorf("a sign of the database was searched as one: %+v", x)
	}
	ref := r.ref("L1")
	if x := r.open(r.ben, ref); x.Outcome != "gone" {
		t.Errorf("a row of another unit: %+v", x)
	}
	seen := r.open(r.ana, ref).Row.Seen
	change := func(seen string, v map[string]any) answered {
		return r.run(r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: v})
	}
	if x := change(seen, map[string]any{"unit": "AG2"}); x.Outcome != "refused" || x.Code != "not-yours" {
		t.Errorf("a row was given away: %+v", x)
	}
	x := change(seen, map[string]any{"amount": "12.25"})
	if x.Outcome != "done" || x.Row == nil || x.Row.Cells["amount"] != "12.25" {
		t.Fatalf("%+v", x)
	}
	if y := change(seen, map[string]any{"amount": "13"}); y.Outcome != "changed" || y.Now == nil || y.Now.Cells["amount"] != "12.25" {
		t.Errorf("%+v", y)
	}
	if got := sql("SELECT unit, amount FROM public.loans WHERE loan_no = 'L1'"); got != "AG1 12.25" {
		t.Errorf("over there stands %s", got)
	}

	// two servers and one row
	other := r.secondServer()
	app.SetDriver(other, "postgres", far)
	servers, in := []*app.Service{r.s, other}, r.in(r.ana, "alpha")
	for n := range 10 {
		seen := r.open(r.ana, ref).Row.Seen
		got := together(t, 2, func(i int) (any, error) {
			return servers[i].RecordRun(in, r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: map[string]any{"item": fmt.Sprintf("%d by %d", n, i)}})
		})
		if got["done"] != 1 || got["changed"] != 1 {
			t.Fatalf("round %d: %v", n, got)
		}
	}

	add := func(no string) (answered, string) {
		request := id.New()
		return r.run(r.ana, "loans.add", app.RunAsk{Request: request, Values: map[string]any{"loan_no": no, "item": "x"}}), request
	}
	if x, _ := add("L9"); x.Outcome != "done" || x.Row == nil || x.Row.Cells["unit"] != "AG1" {
		t.Errorf("%+v", x)
	}
	if x, _ := add("L2"); x.Outcome != "refused" || len(x.Fields) != 1 || x.Fields[0].Column != "loan_no" || strings.Contains(str(x), "AG2") {
		t.Errorf("a number that is taken: %+v", x)
	}

	// what became of a write is asked over there
	for how, want := range map[string]string{"saved": "done", "lost": "notsaved"} {
		far.how = how
		x, request := add("of " + how)
		if far.how = ""; x.Outcome != "unknown" {
			t.Errorf("%s: %+v", how, x)
		}
		if o, err := r.s.LookAtWrite(in, r.ana, request); err != nil || o.Outcome != want {
			t.Errorf("%s: %+v %v", how, o, err)
		}
	}
	if got := sql("SELECT loan_no FROM public.loans WHERE loan_no LIKE 'of %'"); got != "of saved" {
		t.Errorf("over there stands %q", got)
	}
	if x := r.run(r.cho, "loans.remove", app.RunAsk{Request: id.New(), Ref: ref, Sure: true}); x.Outcome != "done" || sql("SELECT count(*) FROM public.loans WHERE loan_no = 'L1'") != "0" {
		t.Errorf("%+v", x)
	}
}
