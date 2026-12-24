package pg

import (
	"context"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

func (d *Driver) List(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Page, error) {
	tb, err := resolve(t)
	if err != nil {
		return nil, err
	}
	if a.Size < 1 || a.Page < 1 {
		return nil, &mistake{"a page without a number or a size"}
	}
	cols, err := tb.pick(a.Columns, t.ID)
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, &mistake{"no columns"}
	}
	order, err := tb.order(a, cols)
	if err != nil {
		return nil, err
	}
	s := &stmt{}
	fit, err := s.asked(tb, a)
	if err != nil {
		return nil, err
	}
	skip := (a.Page - 1) * a.Size
	s.text = "SELECT " + outs(cols) + " FROM " + tb.from + " AS t WHERE " + fit + " ORDER BY " + order +
		" LIMIT " + s.number(a.Size+1) + " OFFSET " + s.number(skip)

	c, err := d.conn(ctx, l)
	if err != nil {
		return nil, err
	}
	defer c.close(ctx)
	if err := c.begin(ctx, reading, usualTime, left(ctx)); err != nil {
		return nil, fault(ctx, err, tb, "")
	}
	rows, err := c.run(ctx, s)
	if err != nil {
		return nil, fault(ctx, err, tb, "")
	}
	p := &connect.Page{Rows: []connect.Row{}, How: "exact"}
	if p.More = len(rows) > a.Size; p.More {
		rows = rows[:a.Size]
	}
	for _, vals := range rows {
		r, err := tb.row(cols, vals, a.Columns)
		if err != nil {
			return nil, err
		}
		p.Rows = append(p.Rows, *r)
	}
	switch {
	case !p.More && (skip == 0 || len(rows) > 0): // the last page tells it
		p.Total = skip + len(rows)
	default:
		if p.Total, err = c.count(ctx, tb, a); err != nil {
			if err := ctx.Err(); err == context.Canceled {
				return nil, err
			}
			p.Total, p.How = 0, "unknown"
		}
	}
	if p.Total > connect.CountTo {
		p.Total, p.How = connect.CountTo, "over"
	}
	return p, nil
}

// asked is what holds for the rows of a list.
func (s *stmt) asked(t *table, a *connect.Ask) (string, error) {
	fit, err := s.cond(t, connect.All{a.Rows, tests(a.Where), tests(a.Filter)})
	if err != nil || a.Q == "" {
		return fit, err
	}
	in, err := t.pick(a.Find)
	if err != nil {
		return "", err
	}
	if len(in) == 0 {
		return "", &mistake{"a search in no column"}
	}
	hits := make([]string, len(in))
	for i, c := range in {
		hits[i] = s.contains(c, a.Q)
	}
	return fit + " AND (" + strings.Join(hits, " OR ") + ")", nil
}

// order always ends with the key. Without one the columns shown decide, so that
// at least rows that look different keep their places.
func (t *table) order(a *connect.Ask, cols []*col) (string, error) {
	first, err := t.pick([]string{a.Sort}[:min(len(a.Sort), 1)], t.t.ID)
	if err != nil {
		return "", err
	}
	if len(t.t.ID) == 0 {
		for _, c := range cols {
			if c.key != a.Sort {
				first = append(first, c)
			}
		}
	}
	by := make([]string, len(first))
	for i, c := range first {
		by[i] = c.ref()
		if i == 0 && a.Sort != "" {
			if a.Desc {
				by[i] += " DESC"
			}
			by[i] += " NULLS LAST"
		}
	}
	return strings.Join(by, ", "), nil
}

// count runs in the time that is left; the rows are there already.
func (c *conn) count(ctx context.Context, t *table, a *connect.Ask) (int, error) {
	s := &stmt{}
	fit, err := s.asked(t, a)
	if err != nil {
		return 0, err
	}
	s.text = "SELECT count(*)::text FROM (SELECT 1 FROM " + t.from + " AS t WHERE " + fit +
		" LIMIT " + s.number(connect.CountTo+1) + ") x"
	set := &stmt{}
	ms := strconv.FormatInt(left(ctx).Milliseconds(), 10)
	set.text = "SELECT set_config('statement_timeout'," + set.param(&ms) + ",true)"
	if _, err := c.run(ctx, set); err != nil {
		return 0, err
	}
	rows, err := c.run(ctx, s)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(*rows[0][0])
}

func (d *Driver) Open(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Row, error) {
	tb, err := resolve(t)
	if err != nil {
		return nil, err
	}
	cols, err := tb.pick(a.Columns, t.ID)
	if err != nil {
		return nil, err
	}
	s := &stmt{}
	key, ok, err := s.key(tb, a.Key)
	if err != nil {
		return nil, err
	}
	fit, err := s.cond(tb, connect.All{a.Rows, tests(a.Where)})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, gone()
	}
	s.text = "SELECT " + outs(cols) + " FROM " + tb.from + " AS t WHERE " + key + " AND " + fit + " LIMIT 2"

	c, err := d.conn(ctx, l)
	if err != nil {
		return nil, err
	}
	defer c.close(ctx)
	if err := c.begin(ctx, reading, usualTime, left(ctx)); err != nil {
		return nil, fault(ctx, err, tb, "")
	}
	rows, err := c.run(ctx, s)
	if err != nil {
		return nil, fault(ctx, err, tb, "")
	}
	switch len(rows) {
	case 0:
		return nil, gone()
	case 1:
		return tb.row(cols, rows[0], a.Columns)
	}
	return nil, keyTwice()
}

func gone() error { return &connect.Fault{Kind: connect.Gone} }

func keyTwice() error { return &connect.Fault{Kind: connect.Broken, Code: "key-twice"} }
