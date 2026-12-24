package app

// The call of a connector: address, body and sign-in are put together from
// the case, the answer is taken apart into fields of the case. Everything a
// connector does stands in its settings; no other system is known by name.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ConnectorResult is returned by a connector test call.
type ConnectorResult struct {
	Status   int            `json:"status"`
	Request  map[string]any `json:"request"`
	Response any            `json:"response"`
	Output   map[string]any `json:"output"`
	Millis   int64          `json:"millis"`
	Error    string         `json:"error,omitempty"`
	Refused  bool           `json:"refused,omitempty"` // the other system said no, and the flow goes on with that
	Unfound  []string       `json:"unfound,omitempty"` // case fields whose place in the answer was not there
	Missing  []string       `json:"missing,omitempty"` // variables of secrets that are not set on the server
}

// maxCall stays below the two minutes a worker may hold a job: a call that
// takes longer would be made a second time by another worker.
const maxCall = 100 * time.Second

// saysNo are the answers that are a decision of the other system. Not signed
// in (401, 403), too many calls and its own failures are for the operator.
var saysNo = []int{400, 404, 409, 410, 422}

// CallConnector executes a studio connector with case data.
func (s *Service) CallConnector(ctx context.Context, c *store.Connector, vars map[string]any, idemKey string) (*ConnectorResult, error) {
	res := &ConnectorResult{Request: map[string]any{}, Output: map[string]any{}}
	ctx, seen := withSecrets(ctx)
	fail := func(err error) (*ConnectorResult, error) {
		if errors.Is(err, context.DeadlineExceeded) {
			return res, fmt.Errorf("connector %s: no answer within %d seconds", c.Name, int(callTime(c)/time.Second))
		}
		return res, fmt.Errorf("connector %s: %s", c.Name, seen.hide(err.Error()))
	}
	address, err := s.connectorURL(ctx, c, vars)
	if err != nil {
		return fail(err)
	}
	method := strings.ToUpper(firstNonEmpty(c.Method, "POST"))
	res.Request = map[string]any{"method": method, "url": address}
	var raw []byte
	kind := "application/json"
	if method != http.MethodGet && method != http.MethodDelete {
		body, err := s.connectorBody(ctx, c, vars)
		if err != nil {
			return fail(err)
		}
		res.Request["body"] = body
		if raw, _ = json.Marshal(body); c.Form {
			raw, kind = []byte(formOf(body)), "application/x-www-form-urlencoded"
		}
	}
	cctx, cancel := context.WithTimeout(ctx, callTime(c))
	defer cancel()
	start := time.Now()
	var resp *http.Response
	for again := range 2 { // a token may have been taken back before its time: once more with a new one
		req, err := http.NewRequestWithContext(cctx, method, address, bytes.NewReader(raw))
		if err != nil {
			return fail(err)
		}
		propagate(ctx, req)
		if err := allowedHost(req.URL.Hostname()); err != nil {
			return fail(err)
		}
		req.Header.Set("Content-Type", kind)
		if idemKey != "" {
			req.Header.Set("Idempotency-Key", idemKey)
		}
		for k, v := range c.Headers {
			req.Header.Set(k, s.expand(ctx, v, vars))
		}
		if err := s.connectorSignIn(cctx, c, req, vars, again > 0); err != nil {
			return fail(err)
		}
		resp, err = connectorClient(c).Do(req)
		res.Millis = time.Since(start).Milliseconds()
		if err != nil {
			return fail(err)
		}
		if resp.StatusCode != http.StatusUnauthorized || c.Auth == nil || c.Auth.Kind != "oauth2" || again > 0 {
			break
		}
		resp.Body.Close()
	}
	defer resp.Body.Close()
	const most = 5 << 20
	got, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	res.Status = resp.StatusCode
	if err != nil {
		return fail(err)
	}
	if len(got) > most {
		return fail(errors.New("the answer is larger than 5 MB"))
	}
	var parsed any
	if json.Unmarshal(got, &parsed) != nil {
		parsed = string(got)
	}
	res.Response = parsed
	if m, ok := parsed.(map[string]any); ok {
		if code, ok := m["bpmnError"].(string); ok && code != "" {
			return res, &engine.BPMNError{Code: code, Message: fmt.Sprint(m["message"])}
		}
	}
	no := c.Refused
	if no != nil && slices.Contains(refusals(no), resp.StatusCode) {
		res.Refused = true
		if no.Field != "" {
			res.Output[no.Field] = false
		}
		for field, path := range no.Answer {
			if v, ok := jsonPath(parsed, path); ok {
				res.Output[field] = v
			}
		}
		return res, nil
	}
	if resp.StatusCode >= 300 {
		return res, engine.TurnedDown(resp.StatusCode, fmt.Errorf("connector %s: HTTP %d", c.Name, resp.StatusCode))
	}
	if no != nil { // what an earlier refusal said holds no longer
		for field := range no.Answer {
			res.Output[field] = nil
		}
		if no.Field != "" {
			res.Output[no.Field] = true
		}
	}
	for field, path := range c.Response {
		v, ok := jsonPath(parsed, path)
		if !ok {
			res.Unfound = append(res.Unfound, field)
			continue
		}
		if cols := c.Rows[field]; len(cols) > 0 {
			if v, err = takeRows(v, cols); err != nil {
				return fail(err)
			}
		}
		res.Output[field] = v
	}
	slices.Sort(res.Unfound)
	return res, nil
}

func refusals(r *store.ConnectorRefused) []int {
	if len(r.Codes) > 0 {
		return r.Codes
	}
	return saysNo
}

func callTime(c *store.Connector) time.Duration {
	if c.Timeout <= 0 {
		return 30 * time.Second
	}
	return min(time.Duration(c.Timeout)*time.Second, maxCall)
}

// connectorTries is how often the connector of a step is tried before a
// person is asked; 0 when it does not say.
func (s *Service) connectorTries(ctx context.Context, versionID, key string) int {
	if key == "" {
		return 0
	}
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil || v.Model == nil {
		return 0
	}
	for _, c := range v.Model.Connectors {
		if c.Key == key {
			return c.Retries
		}
	}
	return 0
}

// connectorClient follows a call that is sent on, but never to a host nobody
// allowed, and without the keys when it is a different one.
func connectorClient(c *store.Connector) *http.Client {
	return &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("the call is sent on again and again")
		}
		if r.URL.Host != via[0].URL.Host || via[0].URL.Scheme == "https" && r.URL.Scheme != "https" {
			r.Header.Del("Authorization")
			for k, v := range c.Headers {
				if strings.Contains(v, "secret:") {
					r.Header.Del(k)
				}
			}
		}
		return allowedHost(r.URL.Hostname())
	}}
}

// connectorURL fills in the address. A value of the case stays one part of
// it, whatever signs it has in it: "12/2567" is a number, not a folder.
func (s *Service) connectorURL(ctx context.Context, c *store.Connector, vars map[string]any) (string, error) {
	var b strings.Builder
	at := 0
	for _, m := range tmpl.FindAllStringSubmatchIndex(c.URL, -1) {
		b.WriteString(c.URL[at:m[0]])
		at = m[1]
		before, name := c.URL[:m[0]], strings.TrimSpace(c.URL[m[2]:m[3]])
		v := s.expand(ctx, c.URL[m[0]:m[1]], vars)
		_, rest, host := strings.Cut(before, "://")
		inPath := strings.Contains(rest, "/") && host || m[0] > 0 && !host
		switch {
		case strings.HasPrefix(name, "secret:") || !inPath:
			b.WriteString(v)
		case strings.Contains(before, "?"):
			b.WriteString(url.QueryEscape(v))
		default:
			whole := strings.HasSuffix(before, "/") && (at == len(c.URL) || strings.ContainsRune("/?", rune(c.URL[at])))
			if whole && (v == "" || v == "." || v == "..") {
				return "", fmt.Errorf("the address needs %s, which has no answer yet", name)
			}
			b.WriteString(url.PathEscape(v))
		}
	}
	b.WriteString(c.URL[at:])
	if len(c.Query) == 0 {
		return b.String(), nil
	}
	u, err := url.Parse(b.String())
	if err != nil {
		return "", err
	}
	q := url.Values{}
	for k, ex := range c.Query {
		v := s.worked(ctx, ex, vars)
		if l, ok := v.([]any); ok {
			for _, x := range l {
				q.Add(k, spelled(x))
			}
		} else if x := spelled(v); x != "" {
			q.Set(k, x)
		}
	}
	if x := q.Encode(); x != "" {
		if u.RawQuery != "" {
			u.RawQuery += "&"
		}
		u.RawQuery += x
	}
	return u.String(), nil
}

// worked is the value of an expression, or the text with ${...} filled in.
func (s *Service) worked(ctx context.Context, ex string, vars map[string]any) any {
	v, err := engine.EvalAny(ex, vars)
	if err != nil {
		return s.expand(ctx, ex, vars)
	}
	return v
}

func (s *Service) connectorBody(ctx context.Context, c *store.Connector, vars map[string]any) (map[string]any, error) {
	out := map[string]any{}
	names := make([]string, 0, len(c.Body))
	for k := range c.Body {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, k := range names {
		v := s.worked(ctx, c.Body[k], vars)
		if rows, ok := v.([]any); ok && len(c.BodyRows[k]) > 0 {
			sent := make([]any, 0, len(rows))
			for _, r := range rows {
				row, _ := r.(map[string]any)
				one := map[string]any{}
				for name, col := range c.BodyRows[k] {
					if err := put(one, name, asSent(c.BodyTypes[k+"."+name], row[col]), c.Nest); err != nil {
						return nil, err
					}
				}
				sent = append(sent, one)
			}
			v = sent
		} else {
			v = asSent(c.BodyTypes[k], v)
		}
		if err := put(out, k, v, c.Nest); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// put sets a value of the body; with nest "applicant.name" is the name inside applicant.
func put(m map[string]any, name string, v any, nest bool) error {
	if !nest {
		m[name] = v
		return nil
	}
	if v == nil || v == "" {
		return nil
	}
	parts := strings.Split(name, ".")
	for _, p := range parts[:len(parts)-1] {
		in, ok := m[p].(map[string]any)
		if m[p] != nil && !ok {
			return fmt.Errorf("%s is sent as a value and as a group", p)
		}
		if in == nil {
			in = map[string]any{}
			m[p] = in
		}
		m = in
	}
	last := parts[len(parts)-1]
	if _, group := m[last].(map[string]any); group {
		return fmt.Errorf("%s is sent as a value and as a group", last)
	}
	m[last] = v
	return nil
}

func formOf(body map[string]any) string {
	q := url.Values{}
	var add func(name string, v any)
	add = func(name string, v any) {
		switch x := v.(type) {
		case nil:
		case []any:
			for _, y := range x {
				add(name, y)
			}
		default:
			q.Add(name, spelled(x))
		}
	}
	for k, v := range body {
		add(k, v)
	}
	return q.Encode()
}

// spelled writes a value as people do: 1000000, not 1e+06.
func spelled(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmt.Sprint(v)
}

// asSent turns a value into the kind the other system insists on, when that
// is possible without guessing.
func asSent(kind string, v any) any {
	if v == nil {
		return nil
	}
	switch kind {
	case "string":
		if _, ok := v.(string); !ok {
			return spelled(v)
		}
	case "number", "integer":
		if n, ok := numberOf(v); ok {
			return n
		}
	case "boolean":
		if b, ok := asYesNo(v); ok {
			return b
		}
	}
	return v
}

func numberOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", ""), 64)
		return n, err == nil && n-n == 0 // not NaN, not without end
	}
	return 0, false
}

func asYesNo(v any) (bool, bool) {
	if b, ok := v.(bool); ok {
		return b, true
	}
	switch strings.ToLower(spelled(v)) {
	case "true", "1":
		return true, true
	case "false", "0":
		return false, true
	}
	return false, false
}

// takeRows makes the rows of a table out of a list in the answer.
func takeRows(v any, cols map[string]string) (any, error) {
	if v == nil {
		return nil, nil
	}
	l, ok := v.([]any)
	if !ok { // some systems send one row without the list around it
		l = []any{v}
	}
	if len(l) > MaxRows {
		return nil, fmt.Errorf("the answer has %d rows, a table takes at most %d", len(l), MaxRows)
	}
	out := make([]any, 0, len(l))
	for _, x := range l {
		row := map[string]any{}
		for col, path := range cols {
			if y, ok := jsonPath(x, path); ok && y != nil {
				row[col] = y
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// fitCase brings the answer into the kinds the fields of the case have: a
// number that came as text can be added up, a moment becomes a day. What does
// not fit stays as it came.
func fitCase(fs []store.DataField, out map[string]any) map[string]any {
	for _, f := range fs {
		if v, ok := out[f.Key]; ok && v != nil {
			out[f.Key] = fitField(f, v)
		}
	}
	return out
}

func fitField(f store.DataField, v any) any {
	switch f.Type {
	case "text", "longtext", "reference", "user", "org":
		return spelled(v)
	case "enum":
		if _, many := v.([]any); !many {
			return spelled(v)
		}
	case "number", "money":
		if n, ok := numberOf(v); ok {
			return n
		}
	case "boolean":
		if b, ok := asYesNo(v); ok {
			return b
		}
	case "date":
		x, _ := v.(string)
		if at, err := time.Parse(time.RFC3339, x); err == nil {
			return at.In(time.Local).Format(time.DateOnly)
		}
		if len(x) > 10 && x[10] == 'T' {
			if _, err := time.Parse(time.DateOnly, x[:10]); err == nil {
				return x[:10]
			}
		}
	case "list":
		if rows, ok := v.([]any); ok {
			for _, r := range rows {
				if row, ok := r.(map[string]any); ok {
					fitCase(f.Columns, row)
				}
			}
		}
	}
	return v
}

// checkConnector refuses settings a call could not be made with, and
// credentials that stand in the open.
func checkConnector(c *store.Connector) error {
	web := func(x string) bool {
		return strings.HasPrefix(x, "http://") || strings.HasPrefix(x, "https://") || strings.HasPrefix(x, "${")
	}
	if !web(c.URL) {
		return invalid("connector %s: URL must start with http:// or https://", c.Key)
	}
	for _, v := range c.Headers {
		if l := strings.ToLower(v); (strings.Contains(l, "bearer ") || strings.HasPrefix(l, "basic ")) && !strings.Contains(v, "${secret:") {
			return invalid("connector %s: put credentials in a secret (${secret:NAME}), not in the model", c.Key)
		}
	}
	if c.Timeout < 0 || time.Duration(c.Timeout)*time.Second > maxCall {
		return invalid("connector %s: the time limit is 1 to %d seconds", c.Key, int(maxCall/time.Second))
	}
	if c.Retries < 0 || c.Retries > 20 {
		return invalid("connector %s: it can be tried 1 to 20 times", c.Key)
	}
	if a := c.Auth; a != nil {
		if a.Kind != "basic" && a.Kind != "oauth2" {
			return invalid("connector %s: choose how it signs in", c.Key)
		}
		if strings.TrimSpace(a.User) == "" || secretName(a.Secret) == "" || strings.ContainsAny(a.Secret, "${} ") {
			return invalid("connector %s: signing in needs a user name and the name of a secret", c.Key)
		}
		if a.Kind == "oauth2" && !web(a.TokenURL) {
			return invalid("connector %s: the address that gives the token must start with http:// or https://", c.Key)
		}
	}
	if r := c.Refused; r != nil {
		if r.Field == "" {
			return invalid("connector %s: choose the field that says whether the other system agreed", c.Key)
		}
		for _, x := range r.Codes {
			if x < 400 || x > 599 {
				return invalid("connector %s: answers that mean no are numbers from 400 to 599", c.Key)
			}
		}
	}
	return nil
}

func basicOf(user, secret string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+secret))
}
