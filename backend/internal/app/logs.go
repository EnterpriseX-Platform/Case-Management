package app

// The event log: every case event, delivery outcome, escalation and alert
// becomes a line. Which keys become labels (indexed, used in selectors) is
// set in the data source settings; everything else stays in the JSON line
// where parsers such as | json pick it up. Explore, dashboard panels and
// alert rules query it with a LogQL-compatible language.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/logql"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// DefaultLogLabels are used until an administrator picks labels.
var DefaultLogLabels = []string{"case_type", "event", "level", "stage"}

func (s *Service) observability(ctx context.Context) *store.Observability {
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil && st.Observability != nil {
		return st.Observability
	}
	return &store.Observability{}
}

func (s *Service) logLabels(ctx context.Context) []string {
	if o := s.observability(ctx); len(o.Labels) > 0 {
		return o.Labels
	}
	return DefaultLogLabels
}

func levelOf(event string) string {
	switch {
	case strings.HasPrefix(event, "incident.") || strings.HasSuffix(event, ".failed") || strings.HasPrefix(event, "alert.firing"):
		return "error"
	case strings.HasPrefix(event, "sla.") || strings.HasSuffix(event, ".retry"):
		return "warn"
	}
	return "info"
}

// writeLog records one line. fields become labels when configured as labels,
// otherwise they stay in the JSON line next to msg.
func (s *Service) writeLog(ctx context.Context, event, msg string, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["event"] = event
	if _, ok := fields["level"]; !ok {
		fields["level"] = levelOf(event)
	}
	labels := map[string]string{}
	for _, k := range s.logLabels(ctx) {
		if v, ok := fields[k]; ok && v != nil && fmt.Sprint(v) != "" {
			labels[k] = fmt.Sprint(v)
		}
	}
	line := map[string]any{"msg": msg}
	for k, v := range fields {
		if _, isLabel := labels[k]; !isLabel && v != nil && v != "" {
			line[k] = v
		}
	}
	// case_type always travels with the line: access rules need it
	if ct, ok := fields["case_type"]; ok {
		line["case_type"] = ct
	}
	if a, ok := fields["app"]; ok && a != "" { // and so does the app
		line["app"] = a
	}
	b, _ := json.Marshal(line)
	_ = s.S.AddLogs(ctx, []*store.LogLine{{At: s.Now(), Labels: labels, Line: string(b)}})
}

// logCaseEvent turns an emitted case event into a line.
func (s *Service) logCaseEvent(ctx context.Context, c *store.Case, event string, extra map[string]any) {
	f := map[string]any{"app": c.App, "case_type": c.ProcessKey, "case": c.Number, "case_id": c.ID, "stage": c.Stage, "status": c.Status}
	if c.Number == "" {
		f["case"] = c.ID
	}
	msg := eventTitle(event)
	if w, ok := extra["work"].(map[string]any); ok {
		f["step"], f["work"] = w["step"], w["id"]
		if a, ok := w["assignee"]; ok {
			f["assignee"] = a
		}
		if q, ok := w["queue"]; ok {
			f["queue"] = q
		}
		msg = fmt.Sprintf("%s: %v", eventTitle(event), w["name"])
	}
	if inc, ok := extra["incident"].(map[string]any); ok {
		f["step"] = inc["step"]
		msg = fmt.Sprintf("Incident at %v: %v", inc["name"], inc["message"])
	}
	if from, ok := extra["from"]; ok {
		f["from"], f["to"] = from, extra["to"]
		if from == "" || from == nil {
			from = "(start)"
		}
		msg = fmt.Sprintf("Stage changed: %v → %v", from, extra["to"])
	}
	if by, ok := extra["by"]; ok {
		f["actor"] = by
	}
	s.writeLog(ctx, event, msg, f)
}

// eventTitle turns "work.created" into "Work created".
func eventTitle(e string) string {
	t := strings.NewReplacer(".", " ", "_", " ").Replace(e)
	if t == "" {
		return t
	}
	return strings.ToUpper(t[:1]) + t[1:]
}

// logDelivery records the outcome of an outbox delivery.
func (s *Service) logDelivery(ctx context.Context, m *store.OutboxMsg, err error, final bool) {
	f := map[string]any{"channel": m.Kind, "attempt": m.Attempts, "subject": m.Subject}
	if m.Kind == "webhook" {
		for _, h := range s.webhooks(ctx) {
			if h.ID == m.Hook {
				f["connector"] = h.Name
			}
		}
	}
	var body struct {
		Case struct {
			ID, Number, ProcessKey, Stage, App string
		} `json:"case"`
	}
	if json.Unmarshal([]byte(m.Body), &body) == nil && body.Case.ProcessKey != "" {
		f["case_type"], f["case"], f["case_id"], f["stage"] = body.Case.ProcessKey, body.Case.Number, body.Case.ID, body.Case.Stage
		f["app"] = body.Case.App
	}
	switch {
	case err == nil:
		s.writeLog(ctx, "delivery.sent", fmt.Sprintf("%s delivered: %s", m.Kind, m.Subject), f)
	case final:
		f["error"] = err.Error()
		s.writeLog(ctx, "delivery.failed", fmt.Sprintf("%s failed after %d attempts: %v", m.Kind, m.Attempts, err), f)
	default:
		f["error"] = err.Error()
		s.writeLog(ctx, "delivery.retry", fmt.Sprintf("%s failed (attempt %d): %v", m.Kind, m.Attempts, err), f)
	}
}

// ---- querying

// logAllow limits lines to what the viewer may see: outside apps by case
// type; of an app only for those who see every case of the case type there,
// because a line says what happened in a case. Inside an app only its lines
// are shown, to everybody.
func (s *Service) logAllow(ctx context.Context, by Actor) func(*store.LogLine) bool {
	in, all := engine.AppOf(ctx), superuser(by)
	if all && in == "" {
		return nil
	}
	outside := engine.WithApp(ctx, "")
	cache := map[[2]string]bool{}
	return func(l *store.LogLine) bool {
		app, ct := lineOf(l)
		if in != "" && app != in {
			return false
		}
		if all {
			return true
		}
		if ct == "" {
			return false // system lines: supervisors and administrators only
		}
		k := [2]string{app, ct}
		ok, seen := cache[k]
		if !seen {
			if app != "" {
				ok = s.appSeesAll(ctx, by, app, ct)
			} else {
				ok = levelRank[s.TypeAccess(outside, by, ct).Level] >= levelRank["view"]
			}
			cache[k] = ok
		}
		return ok
	}
}

// lineOf reads the app and the case type of a line.
func lineOf(l *store.LogLine) (app, caseType string) {
	var x struct {
		App      string `json:"app"`
		CaseType string `json:"case_type"`
	}
	_ = json.Unmarshal([]byte(l.Line), &x)
	return firstNonEmpty(l.Labels["app"], x.App), firstNonEmpty(l.Labels["case_type"], x.CaseType)
}

func (s *Service) canExplore(ctx context.Context, by Actor) bool {
	return superuser(by) || anyOf(by, s.observability(ctx).ExploreRoles)
}

// CanExplore reports whether a person may use Explore and the event log.
func (s *Service) CanExplore(ctx context.Context, by Actor) bool { return s.canExplore(ctx, by) }

type LogRequest struct {
	Source string    `json:"source,omitempty"` // external source id ("" = event log)
	Query  string    `json:"query"`
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Step   string    `json:"step,omitempty"` // duration, default auto
	Limit  int       `json:"limit,omitempty"`
	Asc    bool      `json:"asc,omitempty"`
}

type LogResult struct {
	*logql.Result
	Patterns []Pattern `json:"patterns,omitempty"`
	TookMs   int64     `json:"tookMs"`
}

// QueryLogs runs a query for Explore, a panel or a rule preview.
func (s *Service) QueryLogs(ctx context.Context, by Actor, r LogRequest) (*LogResult, error) {
	if !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	if r.Source != "" {
		return s.queryExternal(ctx, by, r)
	}
	q, err := logql.Parse(r.Query)
	if err != nil {
		return nil, invalid("%v", err)
	}
	if r.To.IsZero() {
		r.To = s.Now()
	}
	if r.From.IsZero() {
		r.From = r.To.Add(-time.Hour)
	}
	var step time.Duration
	if r.Step != "" {
		if step, err = time.ParseDuration(r.Step); err != nil || step < time.Second {
			return nil, invalid("bad step %q", r.Step)
		}
	}
	if r.Limit > 5000 {
		r.Limit = 5000
	}
	start := time.Now()
	res, err := logql.Run(ctx, q, s.S.QueryLogs, logql.Params{From: r.From, To: r.To, Step: step, Limit: r.Limit, Asc: r.Asc, Allow: s.logAllow(ctx, by)})
	if err != nil {
		return nil, invalid("%v", err)
	}
	out := &LogResult{Result: res}
	if res.Kind == "logs" {
		out.Patterns = patterns(res.Rows, 20)
	}
	out.TookMs = time.Since(start).Milliseconds()
	return out, nil
}

func (s *Service) queryExternal(ctx context.Context, by Actor, r LogRequest) (*LogResult, error) {
	src, err := s.source(ctx, by, r.Source)
	if err != nil {
		return nil, err
	}
	if r.To.IsZero() {
		r.To = s.Now()
	}
	if r.From.IsZero() {
		r.From = r.To.Add(-time.Hour)
	}
	var step time.Duration
	if r.Step != "" {
		step, _ = time.ParseDuration(r.Step)
	}
	start := time.Now()
	var res *logql.Result
	if src.Kind == "postgres" {
		res, err = s.querySQL(ctx, src, r, step)
	} else {
		res, err = s.queryLoki(ctx, src, r, step)
	}
	if err != nil {
		return nil, invalid("%v", err)
	}
	out := &LogResult{Result: res, TookMs: time.Since(start).Milliseconds()}
	if res.Kind == "logs" {
		out.Patterns = patterns(res.Rows, 20)
	}
	return out, nil
}

// LabelsFor lists labels of the event log or an external source.
func (s *Service) LabelsFor(ctx context.Context, by Actor, source string, from, to time.Time, selector string) ([]LabelInfo, error) {
	if source == "" {
		return s.LogLabelValues(ctx, by, from, to, selector)
	}
	if !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	src, err := s.source(ctx, by, source)
	if err != nil {
		return nil, err
	}
	if to.IsZero() {
		to = s.Now()
	}
	if from.IsZero() {
		from = to.Add(-time.Hour)
	}
	if src.Kind == "postgres" {
		return []LabelInfo{}, nil
	}
	ls, err := s.lokiLabels(ctx, src, from, to)
	if err != nil {
		return nil, invalid("%v", err)
	}
	return ls, nil
}

// SourceList names the sources a viewer may query.
func (s *Service) SourceList(ctx context.Context, by Actor) []map[string]string {
	out := []map[string]string{}
	for _, x := range s.observability(ctx).Sources {
		if superuser(by) || by.Has(RoleSupervisor) || anyOf(by, x.Roles) {
			out = append(out, map[string]string{"id": x.ID, "name": x.Name, "kind": x.Kind})
		}
	}
	return out
}

// ParseLogQuery returns the query tree, for the visual builder.
func ParseLogQuery(q string) (*logql.Query, error) {
	pq, err := logql.Parse(q)
	if err != nil {
		return nil, invalid("%v", err)
	}
	return pq, nil
}

type LabelInfo struct {
	Name   string         `json:"name"`
	Values map[string]int `json:"values"`
}

// LogLabelValues lists labels and their values seen in the range (from up to
// 20,000 recent lines), optionally narrowed by a selector.
func (s *Service) LogLabelValues(ctx context.Context, by Actor, from, to time.Time, selector string) ([]LabelInfo, error) {
	if !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	if to.IsZero() {
		to = s.Now()
	}
	if from.IsZero() {
		from = to.Add(-24 * time.Hour)
	}
	allow := s.logAllow(ctx, by)
	var lines []*store.LogLine
	if strings.TrimSpace(selector) != "" {
		q, err := logql.Parse(selector)
		if err != nil || q.Log == nil {
			return nil, invalid("the selector must be a log query such as {level=\"error\"}")
		}
		res, err := logql.Run(ctx, q, s.S.QueryLogs, logql.Params{From: from, To: to, Limit: 20000, Allow: allow})
		if err != nil {
			return nil, invalid("%v", err)
		}
		for _, r := range res.Rows {
			lines = append(lines, &store.LogLine{Labels: r.Labels})
		}
	} else {
		ls, err := s.S.QueryLogs(ctx, store.LogFilter{From: from, To: to, Limit: 20000})
		if err != nil {
			return nil, err
		}
		for _, l := range ls {
			if allow == nil || allow(l) {
				lines = append(lines, l)
			}
		}
	}
	counts := map[string]map[string]int{}
	for _, l := range lines {
		for k, v := range l.Labels {
			if counts[k] == nil {
				counts[k] = map[string]int{}
			}
			counts[k][v]++
		}
	}
	out := []LabelInfo{}
	for k, v := range counts {
		out = append(out, LabelInfo{Name: k, Values: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// VariableValues resolves a dashboard variable query:
// label_names(), label_values(label) or label_values({selector}, label).
var reLabelValues = regexp.MustCompile(`^label_values\(\s*(?:(\{.*\})\s*,\s*)?([A-Za-z_][A-Za-z0-9_]*)\s*\)$`)

func (s *Service) VariableValues(ctx context.Context, by Actor, query string, from, to time.Time) ([]string, error) {
	query = strings.TrimSpace(query)
	if query == "label_names()" {
		ls, err := s.LogLabelValues(ctx, by, from, to, "")
		if err != nil {
			return nil, err
		}
		out := []string{}
		for _, l := range ls {
			out = append(out, l.Name)
		}
		return out, nil
	}
	m := reLabelValues.FindStringSubmatch(query)
	if m == nil {
		return nil, invalid("use label_names(), label_values(label) or label_values({selector}, label)")
	}
	ls, err := s.LogLabelValues(ctx, by, from, to, m[1])
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, l := range ls {
		if l.Name == m[2] {
			for v := range l.Values {
				out = append(out, v)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// LogContext returns lines around a moment that share a label or field value
// (by default the case), newest last.
func (s *Service) LogContext(ctx context.Context, by Actor, at time.Time, key, value string, before, after int) ([]logql.Row, error) {
	if !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	if before <= 0 {
		before = 10
	}
	if after <= 0 {
		after = 10
	}
	allow := s.logAllow(ctx, by)
	ls, err := s.S.QueryLogs(ctx, store.LogFilter{From: at.Add(-24 * time.Hour), To: at.Add(24 * time.Hour), Limit: logql.MaxScan, Asc: true})
	if err != nil {
		return nil, err
	}
	var rows []logql.Row
	for _, l := range ls {
		if allow != nil && !allow(l) {
			continue
		}
		v := l.Labels[key]
		if v == "" {
			var m map[string]any
			if json.Unmarshal([]byte(l.Line), &m) == nil {
				v = fmt.Sprint(m[key])
			}
		}
		if v == value {
			rows = append(rows, logql.Row{At: l.At, Labels: l.Labels, Line: l.Line})
		}
	}
	i := sort.Search(len(rows), func(i int) bool { return !rows[i].At.Before(at) })
	lo, hi := i-before, i+after+1
	if lo < 0 {
		lo = 0
	}
	if hi > len(rows) {
		hi = len(rows)
	}
	return rows[lo:hi], nil
}

// ---- patterns: group similar lines

type Pattern struct {
	Pattern string `json:"pattern"`
	Count   int    `json:"count"`
	Sample  string `json:"sample"`
}

var (
	reQuoted = regexp.MustCompile(`"[^"]*"`)
	reToken  = regexp.MustCompile(`\b[0-9A-Za-z]*[0-9][0-9A-Za-z._:/-]*\b`)
)

func patternOf(line string) string {
	var m map[string]any
	if json.Unmarshal([]byte(line), &m) == nil {
		if msg, ok := m["msg"].(string); ok {
			line = msg
		}
	}
	p := reQuoted.ReplaceAllString(line, "<_>")
	p = reToken.ReplaceAllString(p, "<_>")
	return p
}

func patterns(rows []logql.Row, n int) []Pattern {
	idx := map[string]*Pattern{}
	for _, r := range rows {
		p := patternOf(r.Line)
		if idx[p] == nil {
			idx[p] = &Pattern{Pattern: p, Sample: r.Line}
		}
		idx[p].Count++
	}
	out := make([]Pattern, 0, len(idx))
	for _, p := range idx {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ---- settings

func (s *Service) Observability(ctx context.Context, by Actor) (*store.Observability, error) {
	if !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	o := *s.observability(ctx)
	if !by.Has(RoleAdmin) {
		o.Sources = nil
	}
	if len(o.Labels) == 0 {
		o.Labels = DefaultLogLabels
	}
	if o.RetentionDays == 0 {
		o.RetentionDays = 30
	}
	return &o, nil
}

// SaveObservability stores labels, retention and derived fields (alert
// rules, contacts and silences are saved through their own calls).
func (s *Service) SaveObservability(ctx context.Context, by Actor, in *store.Observability) (*store.Observability, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	labelName := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	for _, l := range in.Labels {
		if !labelName.MatchString(l) {
			return nil, invalid("label %q: use letters, digits and _", l)
		}
	}
	if len(in.Labels) > 15 {
		return nil, invalid("keep labels to 15 or fewer; put the rest in the line")
	}
	for _, d := range in.DerivedFields {
		if _, err := regexp.Compile(d.Regex); err != nil {
			return nil, invalid("derived field %s: %v", d.Name, err)
		}
	}
	if in.RetentionDays < 0 || in.RetentionDays > 3650 {
		return nil, invalid("retention must be between 1 and 3650 days")
	}
	err := s.updateObservability(ctx, by, "observability.save", "observability", map[string]any{"labels": in.Labels, "exploreRoles": in.ExploreRoles, "retentionDays": in.RetentionDays}, func(o *store.Observability) {
		o.Labels, o.RetentionDays, o.DerivedFields, o.ExploreRoles = in.Labels, in.RetentionDays, in.DerivedFields, in.ExploreRoles
	})
	if err != nil {
		return nil, err
	}
	return s.Observability(ctx, by)
}

func (s *Service) updateObservability(ctx context.Context, by Actor, action, ref string, data map[string]any, fn func(o *store.Observability)) error {
	return s.record(ctx, by, action, "settings", ref, data, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			if st.Observability == nil {
				st.Observability = &store.Observability{}
			}
			fn(st.Observability)
			return nil
		})
	})
}

// signInKeep is how long an ended sign-in stays, so that a late answer still
// says "expired" and support can see it.
const signInKeep = 24 * time.Hour

// RunSignInRetention removes sign-ins that ended: of one organisation, and
// with the home organisation also those of a provider that serves them all.
func (s *Service) RunSignInRetention(ctx context.Context) (int, error) {
	ps, ok := s.S.(store.IdPDocs)
	if !ok {
		return 0, nil
	}
	before := s.Now().Add(-signInKeep)
	n, err := ps.PruneSignIns(ctx, before)
	if err != nil || s.tenantOf(ctx) != "" {
		return n, err
	}
	k, err := ps.PruneSignIns(store.WithTenant(ctx, store.PlatformTenant), before)
	return n + k, err
}

// RunLogRetention drops lines older than the retention period.
func (s *Service) RunLogRetention(ctx context.Context) (int, error) {
	days := s.observability(ctx).RetentionDays
	if days <= 0 {
		days = 30
	}
	return s.S.PruneLogs(ctx, s.Now().AddDate(0, 0, -days))
}
