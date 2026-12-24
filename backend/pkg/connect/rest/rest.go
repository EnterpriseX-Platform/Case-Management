// Package rest reads and writes records of a REST API that speaks JSON.
//
// A read may go over a connection that is kept. A write gets one of its own and
// goes out once: see send.
package rest

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect/internal/keep"
)

const (
	headerMost = 64 << 10
	idleTime   = time.Minute // then a connection nobody uses is closed

	connectTime = 3 * time.Second // to get through to the other side, and again for TLS
)

// Driver implements connect.Driver and connect.Sampler.
type Driver struct{ ways keep.Set[*way] }

// way holds the kept connections of one pool.
type way struct {
	tr    *http.Transport
	ended atomic.Bool
}

var _ connect.Driver = (*Driver)(nil)
var _ connect.Sampler = (*Driver)(nil)

// New gives a driver without connections; one is enough for the whole server.
func New() *Driver {
	d := &Driver{}
	d.ways.End = func(w *way) {
		w.ended.Store(true)
		w.tr.CloseIdleConnections()
	}
	return d
}

func (d *Driver) Objects(ctx context.Context, l *connect.Link, q string) ([]connect.Object, error) {
	return nil, connect.ErrCannot
}

func (d *Driver) Shape(ctx context.Context, l *connect.Link, object string) (*connect.Shape, error) {
	return nil, connect.ErrCannot
}

func (d *Driver) Settle(ctx context.Context, l *connect.Link, proof []byte) (connect.Fate, error) {
	return connect.CannotSay, nil
}

func (d *Driver) Forget(prefix string) { d.ways.Drop(prefix) }

func (d *Driver) Close() { d.ways.Drop("") }

// mistake is one of the program, not of the other side.
type mistake struct{ text string }

func (m *mistake) Error() string { return "rest: " + m.text }

func otherShape(detail string) error {
	return &connect.Fault{Kind: connect.Broken, Code: "other-shape", Detail: detail}
}

func gone() error { return &connect.Fault{Kind: connect.Gone} }

// ---- The address ----

// base reads the address of the source: scheme, host and path, nothing else.
func base(l *connect.Link) (*url.URL, error) {
	u, err := url.Parse(l.Place.Base)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(l.Place.Base, "#") {
		return nil, &connect.Fault{Kind: connect.Closed, Code: "allow", Args: map[string]string{"host": ""}}
	}
	return u, nil
}

func hostport(u *url.URL) string {
	port := u.Port()
	if port == "" {
		if port = "443"; u.Scheme == "http" {
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

type pair struct{ name, value string }

// errKey: the values make no address, so there can be no such record.
var errKey = errors.New("rest: no such key")

var hole = regexp.MustCompile(`\{[^{}]*\}`)

// address puts a path and a query behind the base. Values stand in place of
// {key} and in the query only, and cannot leave their place there.
func address(b *url.URL, path string, value func(key string) (string, error), query []pair) (*url.URL, error) {
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, `\?#`) {
		return nil, &mistake{"a path that is none"}
	}
	parts := strings.Split(path[1:], "/")
	for i, part := range parts {
		var bad error
		full := hole.ReplaceAllStringFunc(part, func(h string) string {
			v, err := value(h[1 : len(h)-1])
			if err == nil && !inPath(v) {
				err = errKey
			}
			if err != nil {
				bad = err
			}
			return v
		})
		switch {
		case bad != nil:
			return nil, bad
		case !inPath(full) && full != part:
			return nil, errKey
		case !inPath(full) && (full != "" || i < len(parts)-1):
			return nil, &mistake{"a path that leaves its place"}
		}
		parts[i] = url.PathEscape(full)
	}
	text := strings.TrimSuffix(b.Scheme+"://"+b.Host+b.EscapedPath(), "/") + "/" + strings.Join(parts, "/")
	for i, q := range query {
		sign := "&"
		if i == 0 {
			sign = "?"
		}
		text += sign + url.QueryEscape(q.name) + "=" + url.QueryEscape(q.value)
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != b.Scheme || u.Host != b.Host || u.User != nil {
		return nil, &mistake{"an address outside the base"}
	}
	return u, nil
}

// inPath: a value may be a part of a path. A slash in it goes out escaped, but
// a proxy over there may read it as one: no piece may be a step up, nor one
// with a parameter behind it ("..;x"), which some servers cut off.
func inPath(v string) bool {
	for _, piece := range strings.FieldsFunc(v, func(r rune) bool { return r == '/' || r == '\\' }) {
		if piece, _, _ = strings.Cut(piece, ";"); piece == "." || piece == ".." {
			return false
		}
	}
	return v != "" && plainText(v)
}

func plainText(v string) bool {
	return utf8.ValidString(v) && strings.IndexFunc(v, unicode.IsControl) < 0
}

// ---- Calling ----

// token is a header name as HTTP has it.
var token = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")

func request(ctx context.Context, l *connect.Link, method string, u *url.URL, body io.Reader) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, &mistake{"a request that cannot be made"}
	}
	r.GetBody = nil // nothing is sent twice
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", "case-management")
	p := &l.Place
	signIn := &connect.Fault{Kind: connect.Broken, Code: "sign-in"}
	if !plainText(l.Secret) || !plainText(p.User) {
		return nil, signIn
	}
	switch p.Auth {
	case "":
	case "bearer":
		r.Header.Set("Authorization", "Bearer "+l.Secret)
	case "basic":
		r.SetBasicAuth(p.User, l.Secret)
	case "header":
		if !token.MatchString(p.Header) || strings.EqualFold(p.Header, "Host") {
			return nil, signIn
		}
		r.Header.Set(p.Header, l.Secret)
	default:
		return nil, signIn
	}
	return r, nil
}

// transport goes through the guard, over HTTP/1.1, and by no proxy. Used by
// itself, without a client, it follows no redirect.
func transport() *http.Transport {
	one := new(http.Protocols)
	one.SetHTTP1(true)
	return &http.Transport{Protocols: one, DisableCompression: true, MaxResponseHeaderBytes: headerMost,
		IdleConnTimeout: idleTime, TLSHandshakeTimeout: connectTime}
}

func reader(l *connect.Link, b *url.URL) (*http.Transport, error) {
	tr := transport()
	tr.MaxIdleConnsPerHost = max(l.Together, 1)
	dial := l.Guard.Dial("", b.Scheme == "http")
	tr.DialContext = func(ctx context.Context, network, at string) (net.Conn, error) {
		// net/http takes the end of the call off this ctx
		ctx, cancel := context.WithTimeout(ctx, connectTime)
		defer cancel()
		return dial(ctx, network, at)
	}
	if b.Scheme == "https" {
		c, err := l.Place.Trust(b.Hostname())
		if err != nil {
			return nil, err
		}
		tr.TLSClientConfig = c
	}
	return tr, nil
}

// answer is what came back, body and all.
type answer struct {
	status int
	head   http.Header
	body   []byte
}

func (a *answer) detail() string { return "HTTP " + strconv.Itoa(a.status) }

// etag is a strong tag; a weak one promises too little.
func (a *answer) etag() string {
	if e := a.head.Get("ETag"); strings.HasPrefix(e, `"`) {
		return e
	}
	return ""
}

// get reads one address over a kept connection.
func (d *Driver) get(ctx context.Context, l *connect.Link, b, u *url.URL) (*answer, error) {
	w, err := d.ways.Get(l.Pool, func() (*way, error) {
		tr, err := reader(l, b)
		return &way{tr: tr}, err
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		if w.ended.Load() {
			w.tr.CloseIdleConnections()
		}
	}()
	return fetch(ctx, l, w.tr, u)
}

func fetch(ctx context.Context, l *connect.Link, tr *http.Transport, u *url.URL) (*answer, error) {
	var noTLS atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
		noTLS.Store(err != nil)
	}})
	r, err := request(ctx, l, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := tr.RoundTrip(r)
	if err != nil {
		return nil, callFault(ctx, err, noTLS.Load())
	}
	defer res.Body.Close()
	most := max(l.KB, 1) << 10
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(most)+1))
	if err != nil {
		return nil, callFault(ctx, err, false)
	}
	if len(body) > most {
		return nil, &connect.Fault{Kind: connect.Refused, Code: "too-large"}
	}
	return &answer{status: res.StatusCode, head: res.Header, body: body}, nil
}

// callFault says why there is no answer.
func callFault(ctx context.Context, err error, noTLS bool) error {
	var f *connect.Fault
	switch {
	case errors.As(err, &f):
		return f
	case errors.Is(ctx.Err(), context.Canceled):
		return ctx.Err()
	case ctx.Err() != nil:
		return &connect.Fault{Kind: connect.Slow}
	case noTLS:
		return &connect.Fault{Kind: connect.Down, Code: "tls"}
	}
	return &connect.Fault{Kind: connect.Down}
}

// ---- Test ----

func (d *Driver) Test(ctx context.Context, l *connect.Link) connect.Report {
	start := time.Now()
	r := connect.Report{Notes: []connect.Note{}}
	a, err := try(ctx, l)
	r.MS = int(time.Since(start).Milliseconds())
	if err == nil {
		if r.OK = a.status != 401 && a.status != 403; !r.OK {
			r.Step, r.Code, r.Detail = "sign-in", "sign-in", a.detail()
		}
		return r
	}
	var f *connect.Fault
	if !errors.As(err, &f) {
		f = &connect.Fault{}
	}
	r.Code, r.Args = f.Code, f.Args
	switch {
	case f.Kind == connect.Closed:
		r.Step = "allow"
	case f.Kind == connect.Refused: // it answered, only too much
		return connect.Report{OK: true, MS: r.MS, Notes: r.Notes}
	case f.Code != "":
		r.Step = f.Code
	default:
		r.Step, r.Code = "connect", "connect"
	}
	return r
}

func try(ctx context.Context, l *connect.Link) (*answer, error) {
	b, err := base(l)
	if err != nil {
		return nil, err
	}
	tr, err := reader(l, b)
	if err != nil {
		return nil, err
	}
	tr.DisableKeepAlives = true
	return fetch(ctx, l, tr, b)
}
