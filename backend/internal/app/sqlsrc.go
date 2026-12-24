package app

// External PostgreSQL sources. A query is SQL with time macros; it runs in a
// read-only transaction with a statement timeout and a row cap.
//
//   $__timeFilter(col)  col BETWEEN <from> AND <to>
//   $__timeFrom / $__timeTo   the range ends as timestamptz literals
//   $__interval         the panel step as an interval literal
//   $__timeGroup(col)   col truncated to the panel step (for time series)
//
// The answer becomes:
//   - time series when it has a "time" column: other text columns are
//     labels, each number column a series;
//   - log lines when it has a "line" column (and optionally "time");
//   - otherwise one value per row: text columns are labels, the first
//     number column is the value.

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/logql"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// MaxSQLRows caps the rows read from an external database.
var MaxSQLRows = 10000

var (
	reTimeFilter = regexp.MustCompile(`\$__timeFilter\(\s*([^)]+?)\s*\)`)
	reTimeGroup  = regexp.MustCompile(`\$__timeGroup\(\s*([^)]+?)\s*\)`)
)

func sqlMacros(q string, from, to time.Time, step time.Duration) string {
	lit := func(t time.Time) string { return "'" + t.UTC().Format(time.RFC3339Nano) + "'::timestamptz" }
	secs := int64(step.Seconds())
	if secs < 1 {
		secs = 1
	}
	q = reTimeFilter.ReplaceAllString(q, "$1 BETWEEN "+lit(from)+" AND "+lit(to))
	q = reTimeGroup.ReplaceAllString(q, fmt.Sprintf("to_timestamp(floor(extract(epoch from $1)/%d)*%d)", secs, secs))
	q = strings.NewReplacer("$__timeFrom", lit(from), "$__timeTo", lit(to), "$__interval", fmt.Sprintf("'%d seconds'::interval", secs)).Replace(q)
	return q
}

func (s *Service) sqlConn(ctx context.Context, src *store.LogSource) (*pgx.Conn, error) {
	dsn := s.SecretValue(ctx, src.Secret)
	if dsn == "" {
		return nil, fmt.Errorf("data source %s: secret %s is not set (%s)", src.Name, src.Secret, s.secretEnv(ctx, src.Secret))
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("data source %s: bad connection string", src.Name)
	}
	hosts := []string{cfg.Host} // a connection string may name several
	for _, f := range cfg.Fallbacks {
		hosts = append(hosts, f.Host)
	}
	for _, h := range hosts {
		if err := allowedHost(h); err != nil {
			return nil, fmt.Errorf("data source %s: %v", src.Name, err)
		}
	}
	cfg.RuntimeParams["statement_timeout"] = "30000"
	cfg.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.ConnectTimeout = 10 * time.Second
	c, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		// the words of the driver name the account, the database and the server
		ref := id.New()[:8]
		slog.ErrorContext(ctx, "data source", "source", src.Name, "ref", ref, "err", err)
		return nil, fmt.Errorf("data source %s cannot be reached; the log of the server says why (%s)", src.Name, ref)
	}
	return c, nil
}

func (s *Service) sqlTables(ctx context.Context, src *store.LogSource) (int, error) {
	c, err := s.sqlConn(ctx, src)
	if err != nil {
		return 0, err
	}
	defer c.Close(ctx)
	var n int
	err = c.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema')`).Scan(&n)
	return n, err
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case pgtype.Numeric:
		f, err := x.Float64Value()
		return f.Float64, err == nil && f.Valid
	}
	if n, ok := v.(fmt.Stringer); ok {
		if f, err := strconv.ParseFloat(n.String(), 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

func (s *Service) querySQL(ctx context.Context, src *store.LogSource, r LogRequest, step time.Duration) (*logql.Result, error) {
	if step <= 0 {
		step = logql.AutoStep(r.From, r.To)
	}
	c, err := s.sqlConn(ctx, src)
	if err != nil {
		return nil, err
	}
	defer c.Close(ctx)
	tx, err := c.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, sqlMacros(r.Query, r.From, r.To, step))
	if err != nil {
		return nil, fmt.Errorf("data source %s: %v", src.Name, err)
	}
	defer rows.Close()
	cols := make([]string, 0)
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, strings.ToLower(f.Name))
	}
	idx := func(n string) int {
		for i, c := range cols {
			if c == n {
				return i
			}
		}
		return -1
	}
	ti, li := idx("time"), idx("line")
	res := &logql.Result{Step: step.Milliseconds()}
	series := map[string]*logql.Series{}
	var order []string
	add := func(labels map[string]string, t int64, v float64) {
		k := fmt.Sprint(labels)
		se := series[k]
		if se == nil {
			se = &logql.Series{Labels: labels}
			series[k] = se
			order = append(order, k)
		}
		for i := range se.Points { // same bucket: add up
			if se.Points[i].T == t {
				se.Points[i].V += v
				return
			}
		}
		se.Points = append(se.Points, logql.Point{T: t, V: v})
	}
	sm := step.Milliseconds()
	align := func(t time.Time) int64 { return t.UnixMilli()/sm*sm + sm } // bucket end, like the event log
	n := 0
	for rows.Next() {
		n++
		if n > MaxSQLRows {
			res.Truncated = true
			break
		}
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		labels := map[string]string{}
		var nums []int
		var at time.Time
		for i, v := range vals {
			if i == ti {
				if t, ok := v.(time.Time); ok {
					at = t
				}
				continue
			}
			if i == li {
				continue
			}
			if _, ok := toFloat(v); ok {
				nums = append(nums, i)
				continue
			}
			if v != nil {
				labels[cols[i]] = fmt.Sprint(v)
			}
		}
		switch {
		case li >= 0:
			if at.IsZero() {
				at = r.To
			}
			res.Rows = append(res.Rows, logql.Row{At: at, Labels: labels, Line: fmt.Sprint(vals[li])})
		case ti >= 0:
			for _, i := range nums {
				ls := map[string]string{}
				for k, v := range labels {
					ls[k] = v
				}
				if len(nums) > 1 || len(labels) == 0 {
					ls["__field"] = cols[i]
				}
				f, _ := toFloat(vals[i])
				add(ls, align(at), f)
			}
		default:
			if len(nums) > 0 {
				f, _ := toFloat(vals[nums[0]])
				if len(labels) == 0 {
					labels["__field"] = cols[nums[0]]
				}
				add(labels, r.To.UnixMilli(), f)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("data source %s: %v", src.Name, err)
	}
	if li >= 0 {
		res.Kind, res.Matched, res.Scanned = "logs", len(res.Rows), len(res.Rows)
		return res, nil
	}
	res.Kind = "matrix"
	for _, k := range order {
		se := series[k]
		if f, ok := se.Labels["__field"]; ok {
			delete(se.Labels, "__field")
			se.Labels["field"] = f
		}
		res.Series = append(res.Series, *se)
	}
	res.Scanned = n
	return res, nil
}
