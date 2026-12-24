package pg

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// give is one value on its way into a column.
type give struct {
	*col
	send   *string
	always bool // written whatever stands there
}

func (d *Driver) Write(ctx context.Context, l *connect.Link, t *connect.Table, w *connect.Change, sent func(proof []byte) error) (*connect.Row, error) {
	tb, err := resolve(t)
	if err != nil {
		return nil, err
	}
	if len(t.ID) == 0 {
		return nil, &mistake{"a write to a table without a key"}
	}
	var gives []give
	if w.Does != "remove" {
		if gives, err = tb.gives(w); err != nil {
			return nil, err
		}
	}
	c, err := d.conn(ctx, l)
	if err != nil {
		return nil, err
	}
	defer c.close(ctx)
	if err := c.begin(ctx, writing, connect.LockWait, d.hold); err != nil {
		return nil, fault(ctx, err, tb, w.Does)
	}
	var (
		row   *connect.Row
		proof []byte
	)
	switch w.Does {
	case "add":
		row, proof, err = c.add(ctx, tb, w, gives)
	case "change":
		row, proof, err = c.change(ctx, tb, w, gives)
	case "remove":
		proof, err = c.remove(ctx, tb, w)
	default:
		err = &mistake{"a write that does nothing"}
	}
	if err != nil {
		return nil, fault(ctx, err, tb, w.Does)
	}
	if proof == nil {
		return row, nil
	}
	if err := sent(proof); err != nil {
		return nil, err
	}
	if err := c.commit(ctx, l, tb, w.Does, proof); err != nil {
		return nil, err
	}
	return row, nil
}

// gives are the values to write, checked, in the order of the columns.
func (t *table) gives(w *connect.Change) ([]give, error) {
	var (
		out    []give
		fields []connect.FieldFault
		known  int
	)
	for i := range t.t.Columns {
		key := t.t.Columns[i].Key
		v, asked := w.Values[key]
		set, always := w.Set[key]
		switch {
		case asked && always:
			return nil, &mistake{"a column that is asked for and set"}
		case !asked && !always:
			continue
		case always:
			v = set
		}
		known++
		c, err := t.col(key)
		if err != nil {
			return nil, err
		}
		if w.Does == "add" && v == nil && !always && !c.Found.Needed {
			continue // left empty: the default over there may count
		}
		if may := w.Does == "add" && c.Add || w.Does == "change" && c.Change; !may {
			return nil, &connect.Fault{Kind: connect.Broken, Code: "rights", Detail: key}
		}
		send, code, args := c.check(v)
		if code != "" {
			fields = append(fields, connect.FieldFault{Column: key, Code: code, Args: args})
			continue
		}
		out = append(out, give{col: c, send: send, always: always})
	}
	if known != len(w.Values)+len(w.Set) {
		return nil, &mistake{"a value for a column that is not there"}
	}
	if len(fields) > 0 {
		return nil, &connect.Fault{Kind: connect.Refused, Code: fields[0].Code, Fields: fields}
	}
	return out, nil
}

// proof is what Settle needs: the number of the transaction, and the start of
// the server, because after a restore or on a copy the number means another one.
type proof struct {
	Tx    string `json:"tx"`
	Start string `json:"start"`
}

const startOfServer = "extract(epoch FROM pg_catalog.pg_postmaster_start_time())::text"

// returning asks the row as it stands after the statement: whether it is within
// the rules, whether the person may see it, the proof, and what they may see.
func (s *stmt) returning(t *table, w *connect.Change, inside connect.Cond, more []string) (string, []*col, error) {
	fit, err := s.cond(t, inside)
	if err != nil {
		return "", nil, err
	}
	seen, columns, err := s.back(t, w)
	if err != nil {
		return "", nil, err
	}
	cols, err := t.pick(t.t.ID, more, columns)
	if err != nil {
		return "", nil, err
	}
	return " RETURNING coalesce(" + fit + ", false)::text, coalesce(" + seen + ", false)::text, " +
		"pg_catalog.pg_current_xact_id()::text, " + startOfServer + ", " + outs(cols), cols, nil
}

// back is the condition under which the person sees the row, and its columns.
func (s *stmt) back(t *table, w *connect.Change) (string, []string, error) {
	if w.Back == nil {
		return "false", nil, nil
	}
	seen, err := s.cond(t, tests(w.Back.Where))
	return seen, w.Back.Columns, err
}

// written reads what returning asked for.
func (t *table) written(w *connect.Change, vals []*string, cols []*col) (*connect.Row, []byte, error) {
	if !yes(vals[0]) {
		return nil, nil, &connect.Fault{Kind: connect.Refused, Code: "not-yours"}
	}
	p, err := json.Marshal(proof{Tx: *vals[2], Start: *vals[3]})
	if err != nil {
		return nil, nil, err
	}
	if w.Back == nil || !yes(vals[1]) {
		return nil, p, nil
	}
	row, err := t.row(cols, vals[4:], w.Back.Columns)
	return row, p, err
}

func (c *conn) add(ctx context.Context, t *table, w *connect.Change, gives []give) (*connect.Row, []byte, error) {
	s := &stmt{}
	into := " DEFAULT VALUES"
	if len(gives) > 0 {
		names, vals := make([]string, len(gives)), make([]string, len(gives))
		for i, g := range gives {
			names[i], vals[i] = g.name, "CAST("+s.param(g.send)+" AS "+g.cast+")"
		}
		into = " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(vals, ", ") + ")"
	}
	ret, cols, err := s.returning(t, w, w.Rows, nil)
	if err != nil {
		return nil, nil, err
	}
	s.text = "INSERT INTO " + t.from + " AS t" + into + ret
	rows, err := c.run(ctx, s)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) != 1 {
		return nil, nil, &connect.Fault{Kind: connect.Refused, Code: "not-yours"}
	}
	return t.written(w, rows[0], cols)
}

func (c *conn) change(ctx context.Context, t *table, w *connect.Change, gives []give) (*connect.Row, []byte, error) {
	s := &stmt{}
	key, ok, err := s.key(t, w.Key)
	if err != nil {
		return nil, nil, err
	}
	rules, err := s.cond(t, w.Rows)
	if err != nil {
		return nil, nil, err
	}
	now, err := s.cond(t, tests(w.Where))
	if err != nil {
		return nil, nil, err
	}
	seen, columns, err := s.back(t, w)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, gone()
	}
	keys := make([]string, len(gives))
	for i, g := range gives {
		keys[i] = g.key
	}
	cols, err := t.pick(t.t.ID, w.Seen, keys, columns)
	if err != nil {
		return nil, nil, err
	}
	s.text = "SELECT coalesce(" + now + ", false)::text, coalesce(" + seen + ", false)::text, " + outs(cols) +
		" FROM " + t.from + " AS t WHERE " + key + " AND " + rules + " LIMIT 2 FOR UPDATE"
	rows, err := c.run(ctx, s)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case len(rows) == 0:
		return nil, nil, gone()
	case len(rows) > 1:
		return nil, nil, keyTwice()
	case !yes(rows[0][0]):
		return nil, nil, &connect.Fault{Kind: connect.Refused, Code: "not-now"}
	}
	old, maySee := rows[0][2:], w.Back != nil && yes(rows[0][1])
	if err := t.differs(w, cols, old, maySee); err != nil {
		return nil, nil, err
	}

	var set []string
	s = &stmt{}
	for _, g := range gives {
		at := slices.IndexFunc(cols, func(c *col) bool { return c.key == g.key })
		if g.always || !g.same(g.value(old[at]), g.send) {
			set = append(set, g.name+" = CAST("+s.param(g.send)+" AS "+g.cast+")")
		}
	}
	if len(set) == 0 {
		if !maySee {
			return nil, nil, nil
		}
		row, err := t.row(cols, old, columns)
		return row, nil, err
	}
	// the row is ours now, its key is enough
	if key, _, err = s.key(t, w.Key); err != nil {
		return nil, nil, err
	}
	ret, cols, err := s.returning(t, w, w.Rows, nil)
	if err != nil {
		return nil, nil, err
	}
	s.text = "UPDATE " + t.from + " AS t SET " + strings.Join(set, ", ") + " WHERE " + key + ret
	if rows, err = c.run(ctx, s); err != nil {
		return nil, nil, err
	}
	if len(rows) != 1 {
		return nil, nil, &connect.Fault{Kind: connect.Refused, Code: "not-yours"}
	}
	return t.written(w, rows[0], cols)
}

func (c *conn) remove(ctx context.Context, t *table, w *connect.Change) ([]byte, error) {
	s := &stmt{}
	key, ok, err := s.key(t, w.Key)
	if err != nil {
		return nil, err
	}
	fit, err := s.cond(t, connect.All{w.Rows, tests(w.Where)})
	if err != nil {
		return nil, err
	}
	ret, cols, err := s.returning(t, w, connect.All{}, w.Seen)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, gone()
	}
	s.text = "DELETE FROM " + t.from + " AS t WHERE " + key + " AND " + fit + ret
	rows, err := c.run(ctx, s)
	if err != nil {
		return nil, err
	}
	switch len(rows) {
	case 1:
	case 0:
		return nil, c.why(ctx, t, w)
	default:
		return nil, keyTwice()
	}
	if err := t.differs(w, cols, rows[0][4:], w.Back != nil && yes(rows[0][1])); err != nil {
		return nil, err
	}
	_, p, err := t.written(w, rows[0], cols)
	return p, err
}

// why no row was removed: it is there, but not in this state, or it is not.
func (c *conn) why(ctx context.Context, t *table, w *connect.Change) error {
	s := &stmt{}
	key, _, err := s.key(t, w.Key)
	if err != nil {
		return err
	}
	rules, err := s.cond(t, w.Rows)
	if err != nil {
		return err
	}
	s.text = "SELECT 'true' FROM " + t.from + " AS t WHERE " + key + " AND " + rules + " LIMIT 1"
	rows, err := c.run(ctx, s)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return gone()
	}
	return &connect.Fault{Kind: connect.Refused, Code: "not-now"}
}

// differs compares the row with what the person had on the screen.
func (t *table) differs(w *connect.Change, cols []*col, vals []*string, maySee bool) error {
	if w.Differs == nil {
		return nil
	}
	now, err := t.row(cols, vals, w.Seen)
	if err != nil {
		return err
	}
	names := w.Differs(now)
	if len(names) == 0 {
		return nil
	}
	f := &connect.Fault{Kind: connect.Changed}
	if maySee {
		if f.Now, err = t.row(cols, vals, w.Back.Columns); err != nil {
			return err
		}
		f.Differ = names
	}
	return f
}

// ---- The moment it counts ----

// commit gives no error only when the write is saved, and Unknown only when
// nobody can say.
func (c *conn) commit(ctx context.Context, l *connect.Link, t *table, does string, proof []byte) error {
	done, err := c.pg.Exec(ctx, "COMMIT").ReadAll()
	if err == nil {
		if len(done) == 1 && done[0].CommandTag.String() == "COMMIT" {
			return nil
		}
		return &connect.Fault{Kind: connect.Refused, Code: "not-allowed", Detail: "rolled back"}
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && !ended(pe) || pgconn.SafeToRetry(err) { // a clear no, or it never left
		return fault(ctx, err, t, does)
	}
	_ = c.pg.Conn().Close()
	switch ask(ctx, l, proof) {
	case connect.Saved:
		return nil
	case connect.NotSaved:
		if ctx.Err() != nil {
			return &connect.Fault{Kind: connect.Slow}
		}
		return &connect.Fault{Kind: connect.Down}
	}
	f := &connect.Fault{Kind: connect.Unknown}
	if pe != nil {
		f.Detail = pe.Code
	}
	return f
}

// ended: the connection was taken away, which says nothing about the write.
func ended(pe *pgconn.PgError) bool {
	return pe.Severity == "FATAL" || pe.Severity == "PANIC" || pe.SeverityUnlocalized == "FATAL" || pe.SeverityUnlocalized == "PANIC" ||
		strings.HasPrefix(pe.Code, "08")
}

// ask finds out about a commit without an answer, for a short while.
func ask(ctx context.Context, l *connect.Link, proof []byte) connect.Fate {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), connect.AskAfter)
	defer cancel()
	for {
		fate, running, err := look(ctx, l, proof)
		if fate != connect.CannotSay || err == nil && !running {
			return fate
		}
		select {
		case <-ctx.Done():
			return connect.CannotSay
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (d *Driver) Settle(ctx context.Context, l *connect.Link, proof []byte) (connect.Fate, error) {
	fate, _, err := look(ctx, l, proof)
	return fate, err
}

// look asks once, on a connection of its own.
func look(ctx context.Context, l *connect.Link, about []byte) (fate connect.Fate, running bool, err error) {
	var p proof
	if err := json.Unmarshal(about, &p); err != nil || p.Tx == "" || p.Start == "" {
		return connect.CannotSay, false, &mistake{"a proof that cannot be read"}
	}
	c, err := alone(ctx, l)
	if err != nil {
		return connect.CannotSay, false, err
	}
	defer c.close(ctx)
	if err := c.begin(ctx, reading, usualTime, usualTime); err != nil {
		return connect.CannotSay, false, fault(ctx, err, nil, "")
	}
	s := &stmt{}
	s.text = "SELECT CASE WHEN " + startOfServer + " = " + s.param(&p.Start) +
		" THEN pg_catalog.pg_xact_status(CAST(" + s.param(&p.Tx) + " AS pg_catalog.xid8)) END"
	rows, err := c.run(ctx, s)
	if err != nil {
		return connect.CannotSay, false, fault(ctx, err, nil, "")
	}
	if len(rows) == 1 && rows[0][0] != nil {
		switch *rows[0][0] {
		case "committed":
			return connect.Saved, false, nil
		case "aborted":
			return connect.NotSaved, false, nil
		case "in progress":
			return connect.CannotSay, true, nil
		}
	}
	return connect.CannotSay, false, nil
}
