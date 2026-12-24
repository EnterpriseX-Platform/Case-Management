package rest

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

func (d *Driver) Write(ctx context.Context, l *connect.Link, t *connect.Table, w *connect.Change, sent func(proof []byte) error) (*connect.Row, error) {
	add := w.Does == "add"
	switch {
	case w.Call == nil, !add && w.Open == nil, len(t.ID) == 0:
		return nil, &mistake{"a write without its call or its key"}
	case !add && w.Does != "change" && w.Does != "remove":
		return nil, &mistake{"a write that does nothing"}
	case !slices.Contains([]string{"POST", "PUT", "PATCH", "DELETE"}, w.Call.Method):
		return nil, &mistake{"a write with a method for reading"}
	case w.Call.Once != "" && !token.MatchString(w.Call.Once):
		return nil, &mistake{"a header that is none"}
	}
	b, err := base(l)
	if err != nil {
		return nil, err
	}
	gives, err := values(t, w)
	if err != nil {
		return nil, err
	}

	now, tag, key := record{}, "", []string(nil)
	if !add {
		key = w.Key
		if now, tag, err = d.find(ctx, l, b, t, w.Open, w.Key); err != nil {
			return nil, err
		}
		if err := allowed(t, w, now, tag); err != nil {
			return nil, err
		}
	}
	// the record as it will be: afterwards nothing can be taken back
	next, _ := clone(map[string]any(now)).(map[string]any)
	part := map[string]any{}
	for _, g := range gives {
		if !add && !g.always {
			old, err := now.cell(g.col)
			if err != nil {
				return nil, err
			}
			if old == nil && g.v == nil || old != nil && g.v != nil && same(g.col, *old, *g.v) {
				continue
			}
		}
		if err := errors.Join(put(next, g.col.At, g.out), put(part, g.col.At, g.out)); err != nil {
			return nil, otherShape(g.col.Key)
		}
	}
	if w.Does != "remove" {
		if !add && len(part) == 0 && len(w.Values) > 0 { // all of it stands there already
			return visible(t, w, now, tag, w.Key), nil
		}
		ok, err := fits(t, record(next), w.Rows)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, &connect.Fault{Kind: connect.Refused, Code: "not-yours"}
		}
	}

	var value func(string) (string, error)
	if add {
		value = func(name string) (string, error) {
			c := t.Column(name)
			if c == nil || !slices.Contains(t.ID, name) {
				return "", &mistake{"a path that asks for more than the key"}
			}
			v, err := record(next).cell(c)
			if err != nil || v == nil {
				return "", errKey
			}
			return *v, nil
		}
	} else if value, err = keyed(t, w.Key); err != nil {
		return nil, err
	}
	u, err := address(b, w.Call.Path, value, fixed(w.Call))
	if errors.Is(err, errKey) {
		if !add {
			return nil, gone()
		}
		return nil, &connect.Fault{Kind: connect.Refused, Code: "wrong-form"}
	}
	if err != nil {
		return nil, err
	}
	if replaces(w) && w.Open != nil {
		if err := d.free(ctx, l, b, t, w.Open, record(next)); err != nil {
			return nil, err
		}
	}

	var body io.Reader
	if w.Call.Whole && w.Does == "change" {
		part = next
	}
	if len(part) > 0 {
		var out any = part
		if len(w.Call.Into) > 0 {
			in := map[string]any{}
			if err := put(in, w.Call.Into, part); err != nil {
				return nil, err
			}
			out = in
		}
		text, err := encode(out)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(text)
	}
	r, err := request(ctx, l, w.Call.Method, u, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if w.Call.Etag && !add {
		if w.Etag != "" { // the one the person saw
			tag = w.Etag
		}
		if strings.HasPrefix(tag, `"`) && plainText(tag) {
			r.Header.Set("If-Match", tag)
		}
	}
	if replaces(w) && strings.Contains(w.Call.Path, "{") { // the address is the record's own
		r.Header.Set("If-None-Match", "*") // and nothing at all when something came there meanwhile
	}
	if h := w.Call.Once; h != "" && r.Header.Get(h) == "" && plainText(w.Once) { // it takes the place of no header above, nor of the secret
		r.Header.Set(w.Call.Once, w.Once)
	}

	a, err := send(ctx, l, b, r, sent)
	if err != nil {
		return nil, err
	}
	if !good(w.Call, a.status) {
		return nil, d.refused(ctx, l, b, t, w, a)
	}
	return result(t, w, a, key)
}

// replaces: an add that writes whatever stands at its address. It could take
// the record of somebody else away.
func replaces(w *connect.Change) bool { return w.Does == "add" && w.Call.Method == "PUT" }

// free looks whether something has the key of a new record already.
func (d *Driver) free(ctx context.Context, l *connect.Link, b *url.URL, t *connect.Table, open *connect.Call, next record) error {
	var key []string
	for _, k := range t.ID {
		c := t.Column(k)
		if c == nil {
			return &mistake{"a key that is not there"}
		}
		v, err := next.cell(c)
		if err != nil {
			return err
		}
		if v == nil {
			return nil // the other side gives it
		}
		key = append(key, *v)
	}
	_, _, err := d.find(ctx, l, b, t, open, key)
	if err == nil {
		return taken(t)
	}
	var f *connect.Fault
	if errors.As(err, &f) && f.Kind == connect.Gone {
		return nil
	}
	return err
}

func taken(t *connect.Table) *connect.Fault {
	f := &connect.Fault{Kind: connect.Refused, Code: "unique"}
	for _, k := range t.ID {
		f.Fields = append(f.Fields, connect.FieldFault{Column: k, Code: "unique"})
	}
	return f
}

// given is one value on its way out.
type given struct {
	col    *connect.Column
	v      *string
	out    any
	always bool // written whatever stands there
}

// values are the values to write, checked, in the order of the columns.
func values(t *connect.Table, w *connect.Change) ([]given, error) {
	var (
		out    []given
		fields []connect.FieldFault
		known  int
	)
	for i := range t.Columns {
		c := &t.Columns[i]
		v, asked := w.Values[c.Key]
		set, always := w.Set[c.Key]
		switch {
		case asked && always:
			return nil, &mistake{"a column that is asked for and set"}
		case !asked && !always:
			continue
		case always:
			v = set
		}
		if known++; w.Does == "add" && v == nil && !always {
			continue // left empty: the default over there may count
		}
		x, code := give(c, v)
		if code != "" {
			fields = append(fields, connect.FieldFault{Column: c.Key, Code: code})
			continue
		}
		out = append(out, given{c, v, x, always})
	}
	if known != len(w.Values)+len(w.Set) {
		return nil, &mistake{"a value for a column that is not there"}
	}
	if len(fields) > 0 {
		return nil, &connect.Fault{Kind: connect.Refused, Code: fields[0].Code, Fields: fields}
	}
	return out, nil
}

// allowed tests the record as it stands: rules, state, and what was seen.
func allowed(t *connect.Table, w *connect.Change, now record, tag string) error {
	ok, err := fits(t, now, w.Rows)
	if err != nil {
		return err
	}
	if !ok {
		return gone()
	}
	if ok, err = fits(t, now, tests(w.Where)); err != nil {
		return err
	}
	if !ok {
		return &connect.Fault{Kind: connect.Refused, Code: "not-now"}
	}
	return differs(t, w, now, tag)
}

func differs(t *connect.Table, w *connect.Change, now record, tag string) error {
	if w.Differs == nil {
		return nil
	}
	row, err := now.row(t, w.Seen, tag, w.Key)
	if err != nil {
		return err
	}
	names := w.Differs(row)
	if len(names) == 0 {
		return nil
	}
	f := &connect.Fault{Kind: connect.Changed}
	if f.Now = visible(t, w, now, tag, w.Key); f.Now != nil {
		f.Differ = names
	}
	return f
}

// visible is the record as this person may see it; nil when they may not, or
// when it is not the whole of what they would see.
func visible(t *connect.Table, w *connect.Change, r record, tag string, key []string) *connect.Row {
	if w.Back == nil {
		return nil
	}
	ok, err := fits(t, r, connect.All{w.Rows, tests(w.Back.Where)})
	if err != nil || !ok {
		return nil
	}
	row, err := r.row(t, w.Back.Columns, tag, key)
	if err != nil {
		return nil
	}
	return row
}

// result reads what a good answer tells of the record. It is saved: whatever is
// wrong here is no refusal any more.
func result(t *connect.Table, w *connect.Change, a *answer, key []string) (*connect.Row, error) {
	if len(bytes.TrimSpace(a.body)) == 0 && w.Call.Yes == nil {
		return nil, nil
	}
	unknown := &connect.Fault{Kind: connect.Unknown, Detail: a.detail()}
	body, err := decode(a.body)
	if err != nil {
		return nil, unknown
	}
	if !agrees(w.Call, body) {
		if v, _, err := at(body, w.Call.Yes.At); err != nil || v == nil {
			return nil, unknown // it says neither yes nor no
		}
		return nil, no(t, w, a, body)
	}
	if w.Does == "remove" || w.Back == nil {
		return nil, nil
	}
	v, _, err := at(body, w.Call.One)
	r, ok := v.(map[string]any)
	if err != nil || !ok {
		return nil, nil
	}
	for _, k := range w.Back.Columns { // half a record would look like an emptied one
		c := t.Column(k)
		if c == nil {
			return nil, nil
		}
		if _, there, err := at(r, c.At); err != nil || !there {
			return nil, nil
		}
	}
	if key != nil {
		if ok, err := record(r).is(t, key); err != nil || !ok {
			return nil, nil
		}
	}
	tag := ""
	if w.Call.Etag {
		tag = a.etag()
	}
	return visible(t, w, r, tag, key), nil
}

// refused is what a status means that is not good, after a write went out.
func (d *Driver) refused(ctx context.Context, l *connect.Link, b *url.URL, t *connect.Table, w *connect.Change, a *answer) error {
	add := w.Does == "add"
	switch s := a.status; {
	case s == 401 || s == 403:
		return &connect.Fault{Kind: connect.Broken, Code: "sign-in", Detail: a.detail()}
	case s == 404 && !add:
		return &connect.Fault{Kind: connect.Gone, Detail: a.detail()}
	case s == 412 && replaces(w):
		f := taken(t)
		f.Detail = a.detail()
		return f
	case s == 429:
		return &connect.Fault{Kind: connect.Busy, Detail: a.detail()}
	case s < 400 || s == 408 || s >= 500: // also a redirect: nobody followed it
		return &connect.Fault{Kind: connect.Unknown, Detail: a.detail()}
	case (s == 409 || s == 412) && !add:
		if now, tag, err := d.find(ctx, l, b, t, w.Open, w.Key); err == nil {
			var f *connect.Fault
			if errors.As(differs(t, w, now, tag), &f) && f.Kind == connect.Changed {
				f.Detail = a.detail()
				return f
			}
		}
	}
	body, _ := decode(a.body)
	return no(t, w, a, body)
}

// no is a refusal, at the fields the answer names.
func no(t *connect.Table, w *connect.Change, a *answer, body any) error {
	f := &connect.Fault{Kind: connect.Refused, Code: "not-allowed", Detail: a.detail()}
	if w.Call.Why == nil {
		return f
	}
	v, _, err := at(body, w.Call.Why.List)
	if err != nil {
		return f
	}
	var names []string
	switch v := v.(type) {
	case map[string]any:
		for name := range v {
			names = append(names, name)
		}
	case []any:
		for _, x := range v {
			if n, _, err := at(x, w.Call.Why.Name); err == nil {
				if s, ok := n.(string); ok {
					names = append(names, s)
				}
			}
		}
	}
	for i := range t.Columns {
		c := &t.Columns[i]
		if len(c.At) == 0 {
			continue
		}
		way := strings.Join(c.At, ".")
		if slices.Contains(names, way) || slices.Contains(names, c.At[len(c.At)-1]) ||
			slices.Contains(names, strings.Join(slices.Concat(w.Call.Into, c.At), ".")) {
			f.Fields = append(f.Fields, connect.FieldFault{Column: c.Key, Code: "not-allowed"})
		}
	}
	return f
}

// send lets a write go out, once. net/http repeats a request by itself when a
// kept connection breaks, so there is none here: the connection is made first,
// then sent is called, and only then the transport gets it, for this one time.
func send(ctx context.Context, l *connect.Link, b *url.URL, r *http.Request, sent func(proof []byte) error) (*answer, error) {
	soon, cancel := context.WithTimeout(ctx, 2*connectTime)
	defer cancel()
	c, err := l.Guard.Dial("", b.Scheme == "http")(soon, "tcp", hostport(b))
	if err != nil {
		return nil, callFault(ctx, err, false)
	}
	defer c.Close()
	if b.Scheme == "https" {
		conf, err := l.Place.Trust(b.Hostname())
		if err != nil {
			return nil, err
		}
		conf.NextProtos = []string{"http/1.1"}
		tc := tls.Client(c, conf)
		if err := tc.HandshakeContext(soon); err != nil {
			return nil, callFault(ctx, err, true)
		}
		c = tc
	}
	if err := sent(nil); err != nil {
		return nil, err
	}

	var used, wrote atomic.Bool
	once := func(context.Context, string, string) (net.Conn, error) {
		if used.Swap(true) {
			return nil, errors.New("rest: a write goes out once")
		}
		return c, nil
	}
	tr := transport()
	tr.DisableKeepAlives = true
	tr.DialContext, tr.DialTLSContext = once, once
	r = r.WithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteHeaders: func() { wrote.Store(true) }}))
	res, err := tr.RoundTrip(r)
	if err != nil {
		_ = c.Close() // from here on nothing more can leave
		if !wrote.Load() {
			return nil, callFault(ctx, err, false)
		}
		return nil, &connect.Fault{Kind: connect.Unknown}
	}
	defer res.Body.Close()
	most := max(l.KB, 1) << 10
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(most)+1))
	a := &answer{status: res.StatusCode, head: res.Header}
	switch {
	case err == nil && len(body) <= most:
		a.body = body
	case a.status < 400 || a.status >= 500 || a.status == 408: // else a clear no, whatever more it says
		return nil, &connect.Fault{Kind: connect.Unknown, Detail: a.detail()}
	}
	return a, nil
}
