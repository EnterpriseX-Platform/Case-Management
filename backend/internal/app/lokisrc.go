package app

// External Loki-compatible sources. Queries are passed through to the
// source's HTTP API and the answer is converted to the same result shape as
// the built-in event log, so Explore, panels and alert rules work the same.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/logql"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// LokiClient is the HTTP client for external sources (tests replace it).
var LokiClient = &http.Client{Timeout: 30 * time.Second}

func (s *Service) source(ctx context.Context, by Actor, sid string) (*store.LogSource, error) {
	for _, x := range s.observability(ctx).Sources {
		if x.ID == sid {
			if !(superuser(by) || by.Has(RoleSupervisor) || anyOf(by, x.Roles)) {
				return nil, ErrForbidden
			}
			c := x
			return &c, nil
		}
	}
	return nil, invalid("unknown data source %q", sid)
}

func (s *Service) SaveSources(ctx context.Context, by Actor, in []store.LogSource) ([]store.LogSource, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	was := s.observability(ctx).Sources
	for i := range in {
		x := &in[i]
		if strings.TrimSpace(x.Name) == "" {
			return nil, invalid("every data source needs a name")
		}
		if x.Kind == "" {
			x.Kind = "loki"
		}
		switch x.Kind {
		case "loki":
			u, err := url.Parse(x.URL)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				return nil, invalid("data source %s: the URL must start with https://", x.Name)
			}
		case "postgres":
			if x.Secret == "" {
				return nil, invalid("data source %s: give the name of the secret that holds the connection string", x.Name)
			}
			x.URL = ""
		default:
			return nil, invalid("data source %s: unsupported kind %q", x.Name, x.Kind)
		}
		if strings.Contains(x.Secret, "${") || strings.ContainsAny(x.Secret, " /") {
			return nil, invalid("data source %s: give the secret's name only (its value is set as CM_SECRET_<NAME>)", x.Name)
		}
		x.ID = partID(x.ID, slices.ContainsFunc(was, func(y store.LogSource) bool { return y.ID == x.ID }))
	}
	if err := s.updateObservability(ctx, by, "observability.sources", "sources", map[string]any{"count": len(in)}, func(o *store.Observability) { o.Sources = in }); err != nil {
		return nil, err
	}
	return in, nil
}

func (s *Service) lokiGet(ctx context.Context, src *store.LogSource, path string, q url.Values, out any) error {
	u, _ := url.Parse(strings.TrimRight(src.URL, "/") + path)
	if allow := os.Getenv("CM_CONNECTOR_ALLOW"); allow != "" && !hostAllowed(u.Hostname(), allow) {
		return fmt.Errorf("data source %s: host %s is not in CM_CONNECTOR_ALLOW", src.Name, u.Hostname())
	}
	u.RawQuery = q.Encode()
	req, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if src.Tenant != "" {
		req.Header.Set("X-Scope-OrgID", src.Tenant)
	}
	if src.Secret != "" {
		if v := s.SecretValue(ctx, src.Secret); v == "" {
			return fmt.Errorf("data source %s: secret %s is not set (%s)", src.Name, src.Secret, s.secretEnv(ctx, src.Secret))
		} else if src.User != "" {
			req.SetBasicAuth(src.User, v)
		} else {
			req.Header.Set("Authorization", "Bearer "+v)
		}
	}
	res, err := LokiClient.Do(req)
	if err != nil {
		return fmt.Errorf("data source %s: %v", src.Name, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if res.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("data source %s answered %d: %s", src.Name, res.StatusCode, msg)
	}
	return json.Unmarshal(body, out)
}

type lokiResp struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string          `json:"resultType"`
		Result     json.RawMessage `json:"result"`
		Stats      map[string]any  `json:"stats"`
	} `json:"data"`
}

// queryLoki runs a query on an external source.
func (s *Service) queryLoki(ctx context.Context, src *store.LogSource, r LogRequest, step time.Duration) (*logql.Result, error) {
	if step <= 0 {
		step = logql.AutoStep(r.From, r.To)
	}
	q := strings.NewReplacer("$__auto", step.String(), "$__interval", step.String(), "$__range", r.To.Sub(r.From).Round(time.Second).String()).Replace(r.Query)
	limit := r.Limit
	if limit <= 0 {
		limit = 1000
	}
	dir := "backward"
	if r.Asc {
		dir = "forward"
	}
	v := url.Values{"query": {q}, "start": {strconv.FormatInt(r.From.UnixNano(), 10)}, "end": {strconv.FormatInt(r.To.UnixNano(), 10)},
		"step": {strconv.FormatFloat(step.Seconds(), 'f', -1, 64)}, "limit": {strconv.Itoa(limit)}, "direction": {dir}}
	var lr lokiResp
	if err := s.lokiGet(ctx, src, "/loki/api/v1/query_range", v, &lr); err != nil {
		return nil, err
	}
	res := &logql.Result{Step: step.Milliseconds()}
	switch lr.Data.ResultType {
	case "streams":
		var streams []struct {
			Stream map[string]string `json:"stream"`
			Values [][2]string       `json:"values"`
		}
		if err := json.Unmarshal(lr.Data.Result, &streams); err != nil {
			return nil, err
		}
		res.Kind = "logs"
		for _, st := range streams {
			for _, val := range st.Values {
				ns, _ := strconv.ParseInt(val[0], 10, 64)
				res.Rows = append(res.Rows, logql.Row{At: time.Unix(0, ns), Labels: st.Stream, Line: val[1]})
			}
		}
		sort.Slice(res.Rows, func(i, j int) bool {
			if r.Asc {
				return res.Rows[i].At.Before(res.Rows[j].At)
			}
			return res.Rows[i].At.After(res.Rows[j].At)
		})
		res.Matched, res.Scanned = len(res.Rows), len(res.Rows)
		// volume from the returned lines (Loki returns at most limit lines)
		vol := map[string]map[int64]float64{}
		sm := step.Milliseconds()
		for _, row := range res.Rows {
			lv := row.Labels["level"]
			if vol[lv] == nil {
				vol[lv] = map[int64]float64{}
			}
			vol[lv][row.At.UnixMilli()/sm*sm]++
		}
		for lv, b := range vol {
			se := logql.Series{Labels: map[string]string{}}
			if lv != "" {
				se.Labels["level"] = lv
			}
			for t := r.From.UnixMilli() / sm * sm; t <= r.To.UnixMilli(); t += sm {
				se.Points = append(se.Points, logql.Point{T: t, V: b[t]})
			}
			res.Volume = append(res.Volume, se)
		}
	case "matrix", "vector":
		var mx []struct {
			Metric map[string]string `json:"metric"`
			Values [][2]any          `json:"values"`
			Value  [2]any            `json:"value"`
		}
		if err := json.Unmarshal(lr.Data.Result, &mx); err != nil {
			return nil, err
		}
		res.Kind = "matrix"
		for _, m := range mx {
			se := logql.Series{Labels: m.Metric}
			vals := m.Values
			if len(vals) == 0 && m.Value[0] != nil {
				vals = [][2]any{m.Value}
			}
			for _, p := range vals {
				ts, _ := p[0].(float64)
				sv, _ := p[1].(string)
				f, err := strconv.ParseFloat(sv, 64)
				if err != nil {
					continue
				}
				// align to step ends so charts line up with the event log
				se.Points = append(se.Points, logql.Point{T: int64(ts * 1000), V: f})
			}
			res.Series = append(res.Series, se)
		}
	default:
		return nil, fmt.Errorf("data source %s: unexpected result type %q", src.Name, lr.Data.ResultType)
	}
	return res, nil
}

func (s *Service) lokiLabels(ctx context.Context, src *store.LogSource, from, to time.Time) ([]LabelInfo, error) {
	tv := url.Values{"start": {strconv.FormatInt(from.UnixNano(), 10)}, "end": {strconv.FormatInt(to.UnixNano(), 10)}}
	var names struct {
		Data []string `json:"data"`
	}
	if err := s.lokiGet(ctx, src, "/loki/api/v1/labels", tv, &names); err != nil {
		return nil, err
	}
	out := []LabelInfo{}
	for _, n := range names.Data {
		if n == "__name__" || strings.HasPrefix(n, "__") {
			continue
		}
		var vals struct {
			Data []string `json:"data"`
		}
		_ = s.lokiGet(ctx, src, "/loki/api/v1/label/"+url.PathEscape(n)+"/values", tv, &vals)
		li := LabelInfo{Name: n, Values: map[string]int{}}
		for _, v := range vals.Data {
			li.Values[v] = 1
		}
		out = append(out, li)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// TestSource checks that a source answers.
func (s *Service) TestSource(ctx context.Context, by Actor, src store.LogSource) (map[string]any, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if src.Kind == "postgres" {
		n, err := s.sqlTables(ctx, &src)
		if err != nil {
			return nil, invalid("%v", err)
		}
		return map[string]any{"ok": true, "tables": n}, nil
	}
	ls, err := s.lokiLabels(ctx, &src, s.Now().Add(-time.Hour), s.Now())
	if err != nil {
		return nil, invalid("%v", err)
	}
	return map[string]any{"ok": true, "labels": len(ls)}, nil
}
