// Package pg reads and writes tables of a PostgreSQL database, version 13 or
// newer.
//
// Names and types in its SQL come from the shape that was read from the
// catalogue, operators are constants, and every value is a parameter of type
// text. So the text of a statement depends on what is asked, never on a value.
package pg

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect/internal/keep"
)

const (
	connectTime = 3 * time.Second  // to get through to the other side and sign in
	idleTime    = time.Minute      // then a connection nobody uses is closed
	holdTime    = 10 * time.Second // a write that hears nothing from us lets the row go
	usualTime   = 10 * time.Second // of a call whose ctx has no end
)

// Driver implements connect.Driver.
type Driver struct {
	pools keep.Set[*pool]
	hold  time.Duration
}

type pool struct {
	p     *pgxpool.Pool
	ended atomic.Bool
}

var _ connect.Driver = (*Driver)(nil)

// New gives a driver without connections; one is enough for the whole server.
func New() *Driver {
	d := &Driver{hold: holdTime}
	d.pools.End = func(p *pool) {
		p.ended.Store(true)
		go p.p.Close() // waits for the calls under way
	}
	return d
}

func (d *Driver) Forget(prefix string) { d.pools.Drop(prefix) }

func (d *Driver) Close() { d.pools.Drop("") }

// ---- Connections ----

// constant is all pgx gets to parse. It names everything a PG variable could
// say, so that none of them counts; config then sets the real values.
const constant = "host=localhost port=5432 user=x password=x dbname=x passfile='' " +
	"sslmode=disable sslcert='' sslkey='' sslrootcert='' sslpassword='' sslcertmode=disable sslnegotiation='' sslsni=1 " +
	"connect_timeout=3 target_session_attrs=any channel_binding=prefer require_auth='' " +
	"min_protocol_version=3.0 max_protocol_version=3.0 application_name=x options='' timezone=''"

// config sets every field of pgconn.Config, empties it, or keeps it because pgx
// cannot do without. A test compares the three lists with the fields there are.
func config(l *connect.Link) (*pgxpool.Config, error) {
	p := &l.Place
	_, noAddress := netip.ParseAddr(p.Host)
	if p.Port < 1 || p.Port > 65535 || strings.ContainsAny(p.Host, `/\`) || noAddress != nil && strings.Contains(p.Host, ":") {
		return nil, &connect.Fault{Kind: connect.Closed, Code: "allow", Args: map[string]string{"host": p.Host}}
	}
	all, err := pgxpool.ParseConfig(constant)
	if err != nil { // a service file that cannot be read
		return nil, errors.New("pg: the PG variables of this server cannot be read")
	}
	c := &all.ConnConfig.Config

	plain := p.TLS == "off"
	c.TLSConfig = nil
	if !plain {
		if c.TLSConfig, err = p.Trust(p.Host); err != nil {
			return nil, err
		}
	}
	dial, at := l.Guard.Dial(p.Database, plain), net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	c.Host, c.Port, c.Database, c.User, c.Password = p.Host, uint16(p.Port), p.Database, p.User, l.Secret
	c.ConnectTimeout = connectTime
	c.RuntimeParams = map[string]string{"client_encoding": "UTF8", "application_name": "case-management"}
	// also for the message that stops a statement: always by name, through the guard
	c.DialFunc = func(ctx context.Context, network, _ string) (net.Conn, error) { return dial(ctx, network, at) }
	c.LookupFunc = func(_ context.Context, host string) ([]string, error) { return []string{host}, nil }
	c.SSLCertMode = "disable"
	c.MaxProtocolMessageBodyLen = (max(l.KB, 1) + 64) << 10

	c.Fallbacks, c.ValidateConnect, c.AfterConnect, c.AfterNetConnect = nil, nil, nil, nil
	c.OAuthTokenProvider, c.OnNotice, c.OnNotification = nil, nil, nil
	c.SSLNegotiation, c.ChannelBinding, c.RequireAuth = "", "", ""
	c.KerberosSrvName, c.KerberosSpn = "", ""
	c.MinProtocolVersion, c.MaxProtocolVersion = "", ""

	all.MaxConns, all.MinConns, all.MinIdleConns = int32(max(l.Together, 1)), 0, 0
	all.MaxConnIdleTime, all.HealthCheckPeriod = idleTime, idleTime/4
	all.MaxConnLifetime, all.MaxConnLifetimeJitter = 30*time.Minute, time.Minute
	all.PingTimeout = 2 * time.Second
	return all, nil
}

// conn is one connection, for one call.
type conn struct {
	pg   *pgconn.PgConn
	back *pgxpool.Conn // nil: it belongs to no pool
	most int           // bytes of an answer, 0 = only what one message may hold
}

// conn takes a connection from the pool of the link.
func (d *Driver) conn(ctx context.Context, l *connect.Link) (*conn, error) {
	for again := false; ; again = true {
		p, err := d.pools.Get(l.Pool, func() (*pool, error) {
			all, err := config(l)
			if err != nil {
				return nil, err
			}
			p, err := pgxpool.NewWithConfig(context.Background(), all)
			return &pool{p: p}, err
		})
		if err != nil {
			return nil, err
		}
		c, err := p.p.Acquire(ctx)
		if err == nil {
			return &conn{pg: c.Conn().PgConn(), back: c, most: max(l.KB, 1) << 10}, nil
		}
		if p.ended.Load() && !again && ctx.Err() == nil {
			continue // it was forgotten just now
		}
		return nil, connectFault(ctx, err)
	}
}

// alone is a new connection beside the pool.
func alone(ctx context.Context, l *connect.Link) (*conn, error) {
	all, err := config(l)
	if err != nil {
		return nil, err
	}
	c, err := pgconn.ConnectConfig(ctx, &all.ConnConfig.Config)
	if err != nil {
		return nil, connectFault(ctx, err)
	}
	return &conn{pg: c, most: max(l.KB, 1) << 10}, nil
}

// close takes back what was not committed.
func (c *conn) close(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if !c.pg.IsClosed() && c.pg.TxStatus() != 'I' {
		_, _ = c.pg.Exec(ctx, "ROLLBACK").ReadAll()
	}
	if c.pg.IsClosed() {
		_ = c.pg.Conn().Close() // pgx would wait for what is still on its way
	}
	if c.back != nil {
		c.back.Release()
		return
	}
	_ = c.pg.Close(ctx)
}

// begin starts a transaction with its times; mode is a constant.
func (c *conn) begin(ctx context.Context, mode string, lock, idle time.Duration) error {
	ms := left(ctx)
	_, err := c.pg.Exec(ctx, fmt.Sprintf("BEGIN %s; SELECT set_config('statement_timeout','%d',true), set_config('lock_timeout','%d',true), "+
		"set_config('idle_in_transaction_session_timeout','%d',true), set_config('datestyle','ISO, YMD',true), set_config('extra_float_digits','1',true)",
		mode, ms.Milliseconds(), min(ms, lock).Milliseconds(), idle.Milliseconds())).ReadAll()
	return err
}

const (
	reading = "ISOLATION LEVEL REPEATABLE READ READ ONLY"
	writing = "ISOLATION LEVEL READ COMMITTED"
)

// left is the time for a statement: the other side is to stop before we do.
func left(ctx context.Context) time.Duration {
	end, ok := ctx.Deadline()
	if !ok {
		return usualTime
	}
	return max(time.Until(end)-100*time.Millisecond, 100*time.Millisecond)
}

// run sends one statement and reads its rows, as text.
func (c *conn) run(ctx context.Context, s *stmt) ([][]*string, error) {
	r := c.pg.ExecParams(ctx, s.text, s.args, nil, nil, nil)
	var rows [][]*string
	size := 0
	for r.NextRow() {
		row := make([]*string, len(r.Values()))
		for i, v := range r.Values() {
			if size += len(v); v != nil {
				t := string(v)
				row[i] = &t
			}
		}
		if c.most > 0 && size > c.most {
			_ = c.pg.Conn().Close() // the rest is not wanted
			_, _ = r.Close()
			return nil, tooLarge()
		}
		rows = append(rows, row)
	}
	_, err := r.Close()
	return rows, err
}

// ---- Test ----

func (d *Driver) Test(ctx context.Context, l *connect.Link) connect.Report {
	start := time.Now()
	r := connect.Report{Notes: []connect.Note{}}
	err := test(ctx, l, &r)
	r.MS = int(time.Since(start).Milliseconds())
	if err == nil {
		r.OK = true
		return r
	}
	var f *connect.Fault
	if !errors.As(err, &f) {
		f = &connect.Fault{Kind: connect.Down, Code: "connect"}
	}
	r.Code, r.Args, r.Detail = f.Code, f.Args, f.Detail
	switch {
	case f.Kind == connect.Closed:
		r.Step = "allow"
	case f.Kind == connect.Down && f.Code != "":
		r.Step = f.Code
	case f.Code == "sign-in" || f.Code == "rights":
		r.Step = f.Code
	case f.Kind == connect.Broken:
		r.Step = "database"
	default:
		r.Step, r.Code = "connect", "connect"
	}
	return r
}

func test(ctx context.Context, l *connect.Link, r *connect.Report) error {
	c, err := alone(ctx, l)
	if err != nil {
		return err
	}
	defer c.close(ctx)
	r.Version = c.pg.ParameterStatus("server_version")
	if err := c.begin(ctx, reading, usualTime, usualTime); err != nil {
		return fault(ctx, err, nil, "")
	}
	rows, err := c.run(ctx, &stmt{text: "SELECT (current_setting('server_version_num')::int >= 130000)::text"})
	if err != nil {
		return fault(ctx, err, nil, "")
	}
	if len(rows) != 1 || !yes(rows[0][0]) {
		return &connect.Fault{Kind: connect.Broken, Code: "old"}
	}
	rows, err = c.run(ctx, &stmt{text: `SELECT count(*) FILTER (WHERE x.reads)::text, count(*) FILTER (WHERE x.writes)::text,
       coalesce(bool_or(x.owns), false)::text,
       coalesce((SELECT r.rolsuper FROM pg_catalog.pg_roles r WHERE r.rolname = current_user), false)::text
  FROM (SELECT ` + readable + ` AS reads, ` + writable + ` AS writes, pg_catalog.pg_has_role(c.relowner, 'USAGE') AS owns ` + relations + `) x`})
	if err != nil {
		return fault(ctx, err, nil, "")
	}
	r.Reads, _ = strconv.Atoi(*rows[0][0])
	r.Writes, _ = strconv.Atoi(*rows[0][1])
	if yes(rows[0][3]) {
		r.Notes = append(r.Notes, connect.Note{Code: "superuser"})
	} else if yes(rows[0][2]) {
		r.Notes = append(r.Notes, connect.Note{Code: "owner"})
	}
	if r.Reads == 0 {
		return &connect.Fault{Kind: connect.Broken, Code: "rights"}
	}
	return nil
}

func yes(v *string) bool { return v != nil && *v == "true" }
