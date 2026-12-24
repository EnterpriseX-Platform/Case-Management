package app

// Alert rules: a metric query evaluated on a schedule, reduced to one value
// per series and compared with a threshold. A breach first goes pending,
// then fires after the "for" period; firing and resolving notify the rule's
// contacts (e-mail and webhooks through the outbox) and write a log line.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/logql"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type AlertState struct {
	State    string            `json:"state"` // normal | pending | firing | nodata | error | paused | silenced
	Since    time.Time         `json:"since"`
	Value    float64           `json:"value"`
	Labels   map[string]string `json:"labels,omitempty"` // worst series
	LastEval time.Time         `json:"lastEval"`
	Error    string            `json:"error,omitempty"`
}

type alertStates struct {
	mu sync.Mutex
	m  map[string]*AlertState
}

type AlertRuleView struct {
	store.AlertRule
	Status AlertState `json:"status"`
}

func (s *Service) alertState(ctx context.Context, ruleID string) *AlertState {
	s.alerts.mu.Lock()
	defer s.alerts.mu.Unlock()
	if s.alerts.m == nil {
		s.alerts.m = map[string]*AlertState{}
	}
	ruleID = s.tkey(ctx, ruleID)
	st := s.alerts.m[ruleID]
	if st == nil {
		st = &AlertState{State: "normal"}
		s.alerts.m[ruleID] = st
	}
	return st
}

func (s *Service) AlertRules(ctx context.Context, by Actor) ([]AlertRuleView, error) {
	if !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	out := []AlertRuleView{}
	for _, r := range s.observability(ctx).AlertRules {
		st := *s.alertState(ctx, r.ID)
		if r.Paused {
			st.State = "paused"
		}
		out = append(out, AlertRuleView{AlertRule: r, Status: st})
	}
	return out, nil
}

var alertOps = map[string]bool{">": true, ">=": true, "<": true, "<=": true, "==": true, "!=": true}
var reducers = map[string]bool{"last": true, "max": true, "min": true, "avg": true, "sum": true}

func parseDur(s, def string) (time.Duration, error) {
	if s == "" {
		s = def
	}
	return time.ParseDuration(s)
}

func (s *Service) SaveAlertRule(ctx context.Context, by Actor, r store.AlertRule) (*store.AlertRule, error) {
	if !s.canBuildDashboards(ctx, by) || !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(r.Name) == "" {
		return nil, invalid("a rule needs a name")
	}
	var err error
	if r.Source == "" {
		q, err := logql.Parse(r.Query)
		if err != nil {
			return nil, invalid("query: %v", err)
		}
		if q.Metric == nil {
			return nil, invalid("an alert needs a metric query, e.g. count_over_time({...}[5m])")
		}
	} else if _, err := s.source(ctx, by, r.Source); err != nil {
		return nil, err
	}
	if !alertOps[r.Op] {
		return nil, invalid("unknown condition %q", r.Op)
	}
	if r.Reduce == "" {
		r.Reduce = "last"
	}
	if !reducers[r.Reduce] {
		return nil, invalid("unknown reducer %q", r.Reduce)
	}
	if d, err := parseDur(r.Every, "1m"); err != nil || d < 10*time.Second {
		return nil, invalid("evaluate every at least 10s")
	}
	if _, err := parseDur(r.For, "0s"); err != nil {
		return nil, invalid("bad pending period %q", r.For)
	}
	if r.NoData == "" {
		r.NoData = "ok"
	}
	if r.Message != "" {
		if _, err := alertTemplate(r.Message); err != nil {
			return nil, invalid("message: %v", err)
		}
	}
	r.ID = partID(r.ID, slices.ContainsFunc(s.observability(ctx).AlertRules, func(x store.AlertRule) bool { return x.ID == r.ID }))
	err = s.updateObservability(ctx, by, "alert.save", r.ID, map[string]any{"name": r.Name, "query": r.Query}, func(o *store.Observability) {
		for i, x := range o.AlertRules {
			if x.ID == r.ID {
				o.AlertRules[i] = r
				return
			}
		}
		o.AlertRules = append(o.AlertRules, r)
	})
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Service) DeleteAlertRule(ctx context.Context, by Actor, ruleID string) error {
	if !s.canBuildDashboards(ctx, by) || !s.canExplore(ctx, by) {
		return ErrForbidden
	}
	return s.updateObservability(ctx, by, "alert.delete", ruleID, nil, func(o *store.Observability) {
		keep := o.AlertRules[:0]
		for _, x := range o.AlertRules {
			if x.ID != ruleID {
				keep = append(keep, x)
			}
		}
		o.AlertRules = keep
	})
}

func (s *Service) SaveContacts(ctx context.Context, by Actor, cs []store.Contact) ([]store.Contact, error) {
	if !s.canBuildDashboards(ctx, by) || !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	was := s.observability(ctx).Contacts
	for i := range cs {
		if strings.TrimSpace(cs[i].Name) == "" {
			return nil, invalid("every contact point needs a name")
		}
		cs[i].ID = partID(cs[i].ID, slices.ContainsFunc(was, func(x store.Contact) bool { return x.ID == cs[i].ID }))
	}
	return cs, s.updateObservability(ctx, by, "alert.contacts", "contacts", map[string]any{"count": len(cs)}, func(o *store.Observability) { o.Contacts = cs })
}

func (s *Service) SaveSilences(ctx context.Context, by Actor, ss []store.Silence) ([]store.Silence, error) {
	if !s.canBuildDashboards(ctx, by) || !s.canExplore(ctx, by) {
		return nil, ErrForbidden
	}
	was, keep := s.observability(ctx).Silences, []store.Silence{}
	for _, x := range ss {
		if x.Until.After(s.Now()) {
			x.ID = partID(x.ID, slices.ContainsFunc(was, func(y store.Silence) bool { return y.ID == x.ID }))
			keep = append(keep, x)
		}
	}
	return keep, s.updateObservability(ctx, by, "alert.silences", "silences", map[string]any{"count": len(keep)}, func(o *store.Observability) { o.Silences = keep })
}

func alertTemplate(msg string) (*template.Template, error) {
	msg = strings.NewReplacer("$labels", ".Labels", "$value", ".Value").Replace(msg)
	return template.New("m").Option("missingkey=zero").Parse(msg)
}

func reduce(fn string, pts []logql.Point) float64 {
	if len(pts) == 0 {
		return math.NaN()
	}
	switch fn {
	case "max", "min":
		v := pts[0].V
		for _, p := range pts {
			if (fn == "max" && p.V > v) || (fn == "min" && p.V < v) {
				v = p.V
			}
		}
		return v
	case "avg", "sum":
		t := 0.0
		for _, p := range pts {
			t += p.V
		}
		if fn == "avg" {
			return t / float64(len(pts))
		}
		return t
	}
	return pts[len(pts)-1].V
}

func breach(op string, v, t float64) bool {
	switch op {
	case ">":
		return v > t
	case ">=":
		return v >= t
	case "<":
		return v < t
	case "<=":
		return v <= t
	case "==":
		return v == t
	case "!=":
		return v != t
	}
	return false
}

// EvalRule evaluates a rule once (also used for "preview" in the editor).
func (s *Service) EvalRule(ctx context.Context, r store.AlertRule) (firing bool, worst float64, labels map[string]string, nodata bool, err error) {
	return s.evalRule(ctx, SystemActor("alerts", RoleAdmin), r)
}

// PreviewRule evaluates a rule that is being written, over what its author
// may see.
func (s *Service) PreviewRule(ctx context.Context, by Actor, r store.AlertRule) (firing bool, worst float64, labels map[string]string, nodata bool, err error) {
	if !s.canBuildDashboards(ctx, by) || !s.canExplore(ctx, by) {
		return false, 0, nil, false, ErrForbidden
	}
	return s.evalRule(ctx, by, r)
}

func (s *Service) evalRule(ctx context.Context, by Actor, r store.AlertRule) (firing bool, worst float64, labels map[string]string, nodata bool, err error) {
	var q *logql.Query
	if r.Source == "" {
		if q, err = logql.Parse(r.Query); err != nil {
			return false, 0, nil, false, err
		}
	}
	every, _ := parseDur(r.Every, "1m")
	now := s.Now()
	var res *logql.Result
	if r.Source != "" {
		src, e := s.source(ctx, by, r.Source)
		if e != nil {
			return false, 0, nil, false, e
		}
		lr := LogRequest{Query: r.Query, From: now.Add(-10 * every), To: now}
		if src.Kind == "postgres" {
			res, err = s.querySQL(ctx, src, lr, every)
		} else {
			res, err = s.queryLoki(ctx, src, lr, every)
		}
	} else {
		res, err = logql.Run(ctx, q, s.S.QueryLogs, logql.Params{From: now.Add(-10 * every), To: now, Step: every, Allow: s.logAllow(ctx, by)})
	}
	if err != nil {
		return false, 0, nil, false, err
	}
	if len(res.Series) == 0 {
		return false, 0, nil, true, nil
	}
	worst = math.NaN()
	for _, se := range res.Series {
		v := reduce(r.Reduce, se.Points)
		if math.IsNaN(v) {
			continue
		}
		b := breach(r.Op, v, r.Threshold)
		better := math.IsNaN(worst) || math.Abs(v-r.Threshold) > math.Abs(worst-r.Threshold)
		if (b && (!firing || better)) || (!b && !firing && better) {
			worst, labels = v, se.Labels
		}
		firing = firing || b
	}
	return firing, worst, labels, false, nil
}

func silenced(r store.AlertRule, labels map[string]string, ss []store.Silence, now time.Time) bool {
	for _, si := range ss {
		if !si.Until.After(now) || len(si.Matchers) == 0 {
			continue
		}
		ok := true
		for k, v := range si.Matchers {
			have := labels[k]
			if k == "rule" {
				have = r.Name
			} else if lv, isRule := r.Labels[k]; isRule && have == "" {
				have = lv
			}
			if have != v {
				ok = false
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// RunAlerts evaluates due rules. The scheduler calls it every 10 seconds.
func (s *Service) RunAlerts(ctx context.Context) (int, error) {
	o := s.observability(ctx)
	now := s.Now()
	n := 0
	for _, r := range o.AlertRules {
		st := s.alertState(ctx, r.ID)
		every, _ := parseDur(r.Every, "1m")
		if r.Paused || now.Sub(st.LastEval) < every {
			continue
		}
		n++
		st.LastEval = now
		firing, v, labels, nodata, err := s.EvalRule(ctx, r)
		prev := st.State
		next := "normal"
		switch {
		case err != nil:
			st.Error, next = err.Error(), "error"
		case nodata && r.NoData == "alerting":
			firing = true
		case nodata && r.NoData == "keep":
			next = prev
		case nodata:
			next = "normal"
		}
		if err == nil {
			st.Error = ""
			if !nodata {
				st.Value, st.Labels = v, labels
			}
		}
		if firing {
			wait, _ := parseDur(r.For, "0s")
			switch prev {
			case "firing", "silenced":
				next = prev
			case "pending":
				next = "pending"
				if now.Sub(st.Since) >= wait {
					next = "firing"
				}
			default:
				next = "pending"
				if wait == 0 {
					next = "firing"
				}
			}
			if next == "firing" && silenced(r, labels, o.Silences, now) {
				next = "silenced"
			}
		}
		if next != prev {
			st.Since = now
			st.State = next
			if next == "firing" || (prev == "firing" && next == "normal") {
				s.notifyAlert(ctx, r, o, next, st)
			}
		}
	}
	return n, nil
}

func (s *Service) notifyAlert(ctx context.Context, r store.AlertRule, o *store.Observability, state string, st *AlertState) {
	labels := map[string]string{}
	for k, v := range st.Labels {
		labels[k] = v
	}
	for k, v := range r.Labels {
		labels[k] = v
	}
	msg := fmt.Sprintf("%s: value %g %s %g", r.Name, st.Value, r.Op, r.Threshold)
	if r.Message != "" {
		if t, err := alertTemplate(r.Message); err == nil {
			var b bytes.Buffer
			if t.Execute(&b, map[string]any{"Labels": labels, "Value": st.Value, "Rule": r.Name}) == nil {
				msg = b.String()
			}
		}
	}
	event := "alert.firing"
	subject := "[FIRING] " + r.Name
	if state != "firing" {
		event, subject = "alert.resolved", "[RESOLVED] "+r.Name
	}
	f := map[string]any{"rule": r.Name, "value": st.Value}
	for k, v := range labels {
		if _, taken := f[k]; !taken {
			f[k] = v
		}
	}
	s.writeLog(ctx, event, msg, f)
	payload, _ := json.Marshal(map[string]any{"event": event, "rule": r.Name, "state": state, "value": st.Value,
		"labels": labels, "message": msg, "at": s.Now().UTC().Format(time.RFC3339)})
	now := s.Now()
	byID := map[string]store.Contact{}
	for _, c := range o.Contacts {
		byID[c.ID] = c
	}
	ids := append([]string(nil), r.Contacts...)
	sort.Strings(ids)
	for _, cid := range ids {
		c, ok := byID[cid]
		if !ok {
			continue
		}
		for _, addr := range c.Emails {
			_ = s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "email", To: addr, Subject: subject, Body: msg,
				Status: "pending", NextRunAt: now, CreatedAt: now})
		}
		if c.Webhook != "" {
			for _, h := range s.webhooks(ctx) {
				if h.ID == c.Webhook {
					_ = s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id.New(), Kind: "webhook", Hook: h.ID, To: h.URL, Subject: event,
						Body: string(payload), Status: "pending", NextRunAt: now, CreatedAt: now})
				}
			}
		}
	}
}
