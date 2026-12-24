package store

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"
	"time"
)

type memWork struct {
	users    map[string]*UserProfile
	queues   map[string]*Queue
	settings *Settings
	notes    []*Notification
	outbox   map[string]*OutboxMsg
	views    map[string]*WorkView
	hooks    map[string]*Webhook
	rules    map[string]*AssignRule
	access   map[string]*AccessPolicy
	dash     map[string]*Dashboard
	rtpl     map[string]*ReportTemplate
	kept     map[string]*Kept
}

func (m *Memory) wk() *memWork {
	if m.w == nil {
		m.w = &memWork{users: map[string]*UserProfile{}, queues: map[string]*Queue{}}
	}
	return m.w
}

func (m *Memory) PutUser(ctx context.Context, u *UserProfile) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	u.UID = m.ident(KindUser, u.ID)
	m.wk().users[u.ID] = cp(u)
	return nil
}
func (m *Memory) GetUser(ctx context.Context, id string) (*UserProfile, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if u, ok := m.wk().users[id]; ok {
		return cp(u), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListUsers(ctx context.Context) ([]*UserProfile, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*UserProfile
	for _, u := range m.wk().users {
		out = append(out, cp(u))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (m *Memory) PutQueue(ctx context.Context, q *Queue) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	q.ID = m.ident(KindQueue, q.Key)
	m.wk().queues[q.Key] = cp(q)
	return nil
}
func (m *Memory) GetQueue(ctx context.Context, k string) (*Queue, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if q, ok := m.wk().queues[k]; ok {
		return cp(q), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListQueues(ctx context.Context) ([]*Queue, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Queue
	for _, q := range m.wk().queues {
		out = append(out, cp(q))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}
func (m *Memory) DeleteQueue(ctx context.Context, k string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().queues, k)
	m.forget(KindQueue, k)
	return nil
}
func (m *Memory) GetSettings(ctx context.Context) (*Settings, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().settings == nil {
		return &Settings{}, nil
	}
	return cp(m.wk().settings), nil
}
func (m *Memory) PutSettings(ctx context.Context, s *Settings) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wk().settings = cp(s)
	return nil
}
func (m *Memory) AddNotification(ctx context.Context, n *Notification) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wk().notes = append(m.wk().notes, cp(n))
	return nil
}
func (m *Memory) ListNotifications(ctx context.Context, user string, limit int) ([]*Notification, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Notification
	ns := m.wk().notes
	for i := len(ns) - 1; i >= 0 && (limit <= 0 || len(out) < limit); i-- {
		if ns[i].User == user {
			out = append(out, cp(ns[i]))
		}
	}
	return out, nil
}
func (m *Memory) MarkNotificationsRead(ctx context.Context, user string, ids []string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	all := len(ids) == 0
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	for _, n := range m.wk().notes {
		if n.User == user && (all || set[n.ID]) {
			n.Read = true
		}
	}
	return nil
}
func (m *Memory) SettleNotifications(ctx context.Context, link string, kinds []string, holder string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, n := range m.wk().notes {
		if n.Link == link && slices.Contains(kinds, n.Kind) && (n.Kind != "assigned" || n.User != holder) {
			n.Read = true
		}
	}
	return nil
}
func (m *Memory) SLADue(ctx context.Context, now time.Time, limit int) ([]*Work, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Work
	for _, w := range m.work {
		if w.Status != WorkOpen && w.Status != WorkClaimed {
			continue
		}
		if w.LateRest != nil && w.LateRest.After(now) {
			continue
		}
		if (w.GoalAt != nil && !w.GoalDone && !w.GoalAt.After(now)) || (w.DueAt != nil && !w.DeadlineDone && !w.DueAt.After(now)) || (w.RemindAt != nil && !w.RemindAt.After(now)) {
			out = append(out, cp(w))
		}
	}
	first := func(w *Work) (t time.Time, ok bool) { // of the two, as the database puts them in order
		for _, x := range []*time.Time{w.GoalAt, w.DueAt} {
			if x != nil && (!ok || x.Before(t)) {
				t, ok = *x, true
			}
		}
		return t, ok
	}
	slices.SortFunc(out, func(a, b *Work) int {
		x, has := first(a)
		y, too := first(b)
		if has != too { // who has neither comes last
			if has {
				return -1
			}
			return 1
		}
		return cmp.Or(x.Compare(y), strings.Compare(a.ID, b.ID))
	})
	return out[:min(len(out), limit)], nil
}
func (m *Memory) OpenCounts(ctx context.Context) (map[string]int, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]int{}
	for _, w := range m.work {
		if w.Assignee != "" && (w.Status == WorkOpen || w.Status == WorkClaimed) {
			out[w.Assignee]++
		}
	}
	return out, nil
}

func (m *Memory) PutOutbox(ctx context.Context, o *OutboxMsg) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().outbox == nil {
		m.wk().outbox = map[string]*OutboxMsg{}
	}
	m.wk().outbox[o.ID] = cp(o)
	return nil
}
func (m *Memory) LeaseOutbox(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]*OutboxMsg, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*OutboxMsg
	for _, o := range m.wk().outbox {
		if len(out) >= limit {
			break
		}
		free := o.Status == "pending" || (o.Status == "sending" && o.LeaseUntil != nil && o.LeaseUntil.Before(now))
		if free && !o.NextRunAt.After(now) {
			until := now.Add(lease)
			o.Status, o.LeaseUntil = "sending", &until
			out = append(out, cp(o))
		}
	}
	return out, nil
}
func (m *Memory) DeleteOutbox(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().outbox, id)
	return nil
}

func (m *Memory) PutView(ctx context.Context, v *WorkView) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().views == nil {
		m.wk().views = map[string]*WorkView{}
	}
	v.UID = m.ident(KindView, v.ID)
	m.wk().views[v.ID] = cp(v)
	return nil
}
func (m *Memory) ListViews(ctx context.Context) ([]*WorkView, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*WorkView
	for _, v := range m.wk().views {
		out = append(out, cp(v))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (m *Memory) DeleteView(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().views, id)
	m.forget(KindView, id)
	return nil
}

func (m *Memory) PutWebhook(ctx context.Context, h *Webhook) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().hooks == nil {
		m.wk().hooks = map[string]*Webhook{}
	}
	h.UID = m.ident(KindWebhook, h.ID)
	m.wk().hooks[h.ID] = cp(h)
	return nil
}
func (m *Memory) ListWebhooks(ctx context.Context) ([]*Webhook, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Webhook
	for _, h := range m.wk().hooks {
		out = append(out, cp(h))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (m *Memory) DeleteWebhook(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().hooks, id)
	m.forget(KindWebhook, id)
	return nil
}
func (m *Memory) ListOutbox(ctx context.Context, kind, status string, limit int) ([]*OutboxMsg, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*OutboxMsg
	for _, o := range m.wk().outbox {
		if (kind == "" || o.Kind == kind) && (status == "" || o.Status == status) {
			out = append(out, cp(o))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NextRunAt.After(out[j].NextRunAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *Memory) PutAssignRule(ctx context.Context, r *AssignRule) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().rules == nil {
		m.wk().rules = map[string]*AssignRule{}
	}
	r.UID = m.ident(KindAssignRule, r.ID)
	m.wk().rules[r.ID] = cp(r)
	return nil
}
func (m *Memory) ListAssignRules(ctx context.Context) ([]*AssignRule, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*AssignRule
	for _, r := range m.wk().rules {
		out = append(out, cp(r))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
func (m *Memory) DeleteAssignRule(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().rules, id)
	m.forget(KindAssignRule, id)
	return nil
}

func (m *Memory) PutAccess(ctx context.Context, a *AccessPolicy) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().access == nil {
		m.wk().access = map[string]*AccessPolicy{}
	}
	a.ID = m.ident(KindAccess, a.Role)
	m.wk().access[a.Role] = cp(a)
	return nil
}
func (m *Memory) ListAccess(ctx context.Context) ([]*AccessPolicy, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*AccessPolicy
	for _, a := range m.wk().access {
		out = append(out, cp(a))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Role < out[j].Role })
	return out, nil
}
func (m *Memory) DeleteAccess(ctx context.Context, role string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().access, role)
	m.forget(KindAccess, role)
	return nil
}

func (m *Memory) PutDashboard(ctx context.Context, d *Dashboard) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wk().dash == nil {
		m.wk().dash = map[string]*Dashboard{}
	}
	d.UID = m.ident(KindDashboard, d.ID)
	m.wk().dash[d.ID] = cp(d)
	return nil
}
func (m *Memory) ListDashboards(ctx context.Context) ([]*Dashboard, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Dashboard
	for _, d := range m.wk().dash {
		out = append(out, cp(d))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
func (m *Memory) DeleteDashboard(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.wk().dash, id)
	m.forget(KindDashboard, id)
	return nil
}

func (m *Memory) CasesSince(ctx context.Context, processKeys []string, since time.Time, dateKeys []string, limit int) ([]*Case, error) {
	cs, err := m.FindCases(ctx, CaseFilter{})
	if err != nil {
		return nil, err
	}
	day := since.Format(time.DateOnly)
	var out []*Case
	for _, c := range cs {
		if len(processKeys) > 0 && !slices.Contains(processKeys, c.ProcessKey) {
			continue
		}
		in := c.Status == "running" || !c.CreatedAt.Before(since) || !c.UpdatedAt.Before(since)
		for _, k := range dateKeys {
			if c.Instance != nil && !in {
				v, _ := c.Instance.Vars[k].(string)
				in = v >= day
			}
		}
		if in && (limit <= 0 || len(out) < limit) {
			out = append(out, c)
		}
	}
	return out, nil
}
