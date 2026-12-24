package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Rounds: the times in which a case type takes new cases ("requests for the
// budget of 2570"). They belong to the running of the office and not to the
// design of the flow, so an administrator changes them at once, without a new
// version. They count wherever a person opens a case of the type: outside and
// inside apps, over the interface, as a public service, and as a sub-case.
// What the flow opens by itself, trials of the studio and rows of an import
// do not ask for a round.

// RoundPlan is every round of one case type.
type RoundPlan struct {
	Process   string    `json:"process"`
	ProcessID string    `json:"processId,omitempty"` // told, not kept
	Rev       int       `json:"rev"`
	On        bool      `json:"on"` // off: new cases at any time
	Rounds    []Round   `json:"rounds"`
	Message   string    `json:"message,omitempty"` // shown while no round is open
	Days      int       `json:"days,omitempty"`    // remind so many days before a round closes
	Roles     []string  `json:"roles,omitempty"`   // and whom
	UpdatedBy string    `json:"updatedBy,omitempty"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
}

type Round struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	FiscalYear int           `json:"fiscalYear,omitempty"`
	From       time.Time     `json:"from"`
	To         time.Time     `json:"to"`
	LastSend   *time.Time    `json:"lastSend,omitempty"` // a case opened in time has to be sent in by then
	Except     []RoundExcept `json:"except,omitempty"`
}

// RoundExcept gives an organisation or a person an end of their own.
type RoundExcept struct {
	Org   string    `json:"org,omitempty"`
	User  string    `json:"user,omitempty"`
	Until time.Time `json:"until"`
}

// OpenRound is a round somebody can open a case in now.
type OpenRound struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	FiscalYear int        `json:"fiscalYear,omitempty"`
	From       time.Time  `json:"from"`
	Until      time.Time  `json:"until"`
	LastSend   *time.Time `json:"lastSend,omitempty"`
	Own        bool       `json:"own,omitempty"` // later than for the others
}

// RoundState is what a person is told about a case type with rounds.
type RoundState struct {
	Open    []OpenRound `json:"open"`
	Next    string      `json:"next,omitempty"` // name of the round that comes next
	Opens   *time.Time  `json:"opens,omitempty"`
	Closed  *time.Time  `json:"closed,omitempty"` // when the last one ended
	Message string      `json:"message,omitempty"`
}

const maxRounds, maxRoundExcept = 60, 500

// endFor is when a round ends for somebody, and until when the first step can
// be sent in (nil: at any time).
func (r *Round) endFor(user, org string) (time.Time, *time.Time) {
	end, last := r.To, r.LastSend
	for _, x := range r.Except {
		if (x.User != "" && x.User == user || x.Org != "" && x.Org == org) && x.Until.After(end) {
			end = x.Until
		}
	}
	if last != nil && end.After(*last) {
		last = &end
	}
	return end, last
}

func (s *Service) roundPlan(ctx context.Context, key string) (*RoundPlan, error) {
	p := &RoundPlan{}
	err := s.S.GetDoc(ctx, "rounds", key, p)
	if errors.Is(err, store.ErrNotFound) {
		return &RoundPlan{Process: key, Rounds: []Round{}}, nil
	}
	return p, err
}

// state is the plan as somebody meets it now (nil: it does not limit anything).
func (p *RoundPlan) state(now time.Time, user, org string) *RoundState {
	if p == nil || !p.On {
		return nil
	}
	out := &RoundState{Open: []OpenRound{}}
	for i := range p.Rounds {
		r := &p.Rounds[i]
		end, last := r.endFor(user, org)
		switch {
		case now.Before(r.From):
			if out.Opens == nil || r.From.Before(*out.Opens) {
				out.Opens, out.Next = &r.From, r.Name
			}
		case now.Before(end):
			out.Open = append(out.Open, OpenRound{ID: r.ID, Name: r.Name, FiscalYear: r.FiscalYear, From: r.From, Until: end, LastSend: last, Own: end.After(r.To)})
		case out.Closed == nil || end.After(*out.Closed):
			out.Closed = &end
		}
	}
	slices.SortStableFunc(out.Open, func(a, b OpenRound) int { return a.Until.Compare(b.Until) })
	if len(out.Open) == 0 {
		out.Message = p.Message
	}
	return out
}

// RoundsNow is the state of every case type with rounds, for one person.
func (s *Service) RoundsNow(ctx context.Context, by Actor) (map[string]*RoundState, error) {
	ps, err := docs[RoundPlan](ctx, s, "rounds", "")
	out := map[string]*RoundState{}
	org := ""
	if len(ps) > 0 && !by.web {
		org = s.orgOf(ctx, by.ID)
	}
	for _, p := range ps {
		if st := p.state(s.Now(), by.ID, org); st != nil {
			out[p.Process] = st
		}
	}
	return out, err
}

// admit refuses a new case outside every round, and keeps the round it was
// opened in. A round of a fiscal year makes a case of that year.
func (s *Service) admit(ctx context.Context, by Actor, key string, in *StartInput) error {
	if in.admitted {
		return nil
	}
	in.admitted = true
	if in.Test || in.testParent || in.Loaded || isSystem(by) {
		in.Round = ""
		return nil
	}
	p, err := s.roundPlan(ctx, key)
	if err != nil {
		return err
	}
	org := ""
	if p.On && !by.web {
		org = s.orgOf(ctx, by.ID)
	}
	st := p.state(s.Now(), by.ID, org)
	if st == nil {
		in.Round = ""
		return nil
	}
	i := slices.IndexFunc(st.Open, func(r OpenRound) bool {
		return (in.Round == "" || in.Round == r.ID) && (in.FiscalYear == 0 || r.FiscalYear == 0 || in.FiscalYear == r.FiscalYear)
	})
	switch {
	case i >= 0:
		in.Round = st.Open[i].ID
		if in.FiscalYear == 0 {
			in.FiscalYear = st.Open[i].FiscalYear
		}
		return nil
	case len(st.Open) > 0:
		return conflict("no round of this fiscal year is open")
	}
	return conflict("no round is open for new cases")
}

// sendBy is the last moment the first step of a case can be sent in (nil: no
// such limit). A step that comes back to be put right is not held up.
func (s *Service) sendBy(ctx context.Context, w *store.Work, c *store.Case) (*time.Time, error) {
	if c.Round == "" || c.Test || len(c.Reopened) > 0 { // opened again, it goes on whatever the round
		return nil, nil
	}
	plan, err := s.roundPlan(ctx, c.ProcessKey)
	if err != nil || !plan.On {
		return nil, err
	}
	i := slices.IndexFunc(plan.Rounds, func(r Round) bool { return r.ID == c.Round })
	if i < 0 || plan.Rounds[i].LastSend == nil {
		return nil, nil
	}
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil, err
	}
	if n := firstStep(p); w.Extra != nil || n == nil || n.ID != w.Node || !strings.Contains(n.Ext["assignee"], "initiator") {
		return nil, nil
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkDone}})
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(ws, func(x *store.Work) bool { return x.Node == w.Node }) {
		return nil, nil
	}
	_, last := plan.Rounds[i].endFor(c.CreatedBy, c.Organization)
	return last, nil
}

// SendBy is sendBy for the page of the work.
func (s *Service) SendBy(ctx context.Context, w *store.Work, c *store.Case) *time.Time {
	t, _ := s.sendBy(ctx, w, c)
	return t
}

func (s *Service) inTime(ctx context.Context, by Actor, w *store.Work, c *store.Case) error {
	if isSystem(by) {
		return nil
	}
	last, err := s.sendBy(ctx, w, c)
	if err != nil || last == nil || !s.Now().After(*last) {
		return err
	}
	return conflict("the last moment to send this in has passed")
}

// ---- looking after them

// mayRounds: administrators, and the owner of an app the case type is part of.
func (s *Service) mayRounds(ctx context.Context, by Actor, key string) bool {
	if by.Preview {
		return false
	}
	if by.Has(RoleAdmin) {
		return true
	}
	for _, la := range s.liveApps(ctx) {
		if la.parts[key] != nil && by.duty(la.app, "owner") {
			return true
		}
	}
	return false
}

// RoundRow is a case type in the list of those who look after rounds.
type RoundRow struct {
	RoundPlan
	Name     string      `json:"name"`
	State    *RoundState `json:"state,omitempty"`
	MayEdit  bool        `json:"mayEdit,omitempty"`
	AppRoles []RoundRole `json:"appRoles,omitempty"` // of the apps it is part of
	By       string      `json:"by,omitempty"`       // name of who changed them last
}

// RoundRole is a role of an app that can be reminded.
type RoundRole struct {
	Key  string     `json:"key"`
	Name store.Text `json:"name"`
	App  store.Text `json:"app"`
}

func (s *Service) RoundPlans(ctx context.Context, by Actor) ([]RoundRow, error) {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	plans, err := docs[RoundPlan](ctx, s, "rounds", "")
	if err != nil {
		return nil, err
	}
	reads := by.Has(RoleAdmin) || by.Has(RoleDesigner) || by.Has(RoleApprover)
	out := []RoundRow{}
	for _, p := range ps {
		may := s.mayRounds(ctx, by, p.Key)
		if !may && !reads {
			continue
		}
		x := RoundRow{RoundPlan: RoundPlan{Process: p.Key, Rounds: []Round{}}, Name: p.Name, MayEdit: may}
		if i := slices.IndexFunc(plans, func(q *RoundPlan) bool { return q.Process == p.Key }); i >= 0 {
			x.RoundPlan = *plans[i]
			x.State, x.By = plans[i].state(s.Now(), "", ""), s.nameOf(ctx, plans[i].UpdatedBy)
		}
		x.ProcessID = p.ID
		for k, la := range s.liveApps(ctx) {
			if la.parts[p.Key] == nil {
				continue
			}
			for _, r := range la.roles {
				x.AppRoles = append(x.AppRoles, RoundRole{Key: appRolePrefix + k + ":" + r.Key, Name: r.Name, App: la.content.Name})
			}
		}
		slices.SortFunc(x.AppRoles, func(a, b RoundRole) int { return strings.Compare(a.Key, b.Key) })
		out = append(out, x)
	}
	if len(out) == 0 && !reads {
		return nil, ErrForbidden
	}
	slices.SortFunc(out, func(a, b RoundRow) int { return strings.Compare(a.Name+a.Process, b.Name+b.Process) })
	return out, nil
}

// clean puts a plan in order; was is the one that is there.
func (p *RoundPlan) clean(was *RoundPlan) error {
	p.ProcessID = ""
	if len(p.Rounds) > maxRounds {
		return invalid("at most %d rounds", maxRounds)
	}
	if p.Rounds == nil {
		p.Rounds = []Round{}
	}
	if p.Message = strings.TrimSpace(p.Message); len(p.Message) > 2000 {
		return invalid("the message is too long")
	}
	if p.Days < 0 || p.Days > 90 {
		return invalid("remind 1 to 90 days before the end")
	}
	seen := map[string]bool{}
	for i := range p.Rounds {
		r := &p.Rounds[i]
		if r.Name = strings.TrimSpace(r.Name); r.Name == "" {
			return invalid("every round needs a name")
		}
		if r.From.IsZero() || r.To.IsZero() || !r.To.After(r.From) {
			return invalid("%s: the end has to be after the beginning", r.Name)
		}
		if r.LastSend != nil && r.LastSend.Before(r.To) {
			return invalid("%s: the last moment to send in cannot be before the end", r.Name)
		}
		if r.FiscalYear != 0 && (r.FiscalYear < 1900 || r.FiscalYear > 2400) {
			return invalid("%s: check the fiscal year", r.Name)
		}
		r.ID = partID(r.ID, !seen[r.ID] && slices.ContainsFunc(was.Rounds, func(x Round) bool { return x.ID == r.ID }))
		seen[r.ID] = true
		if len(r.Except) > maxRoundExcept {
			return invalid("%s: at most %d exceptions", r.Name, maxRoundExcept)
		}
		for _, x := range r.Except {
			if (x.Org == "") == (x.User == "") {
				return invalid("%s: choose an organisation or a person for every exception", r.Name)
			}
			if !x.Until.After(r.To) {
				return invalid("%s: an exception has to end later than the round", r.Name)
			}
		}
	}
	slices.SortStableFunc(p.Rounds, func(a, b Round) int { return a.From.Compare(b.From) })
	return nil
}

// SaveRounds replaces the rounds of a case type; they count from now on.
func (s *Service) SaveRounds(ctx context.Context, by Actor, key string, in RoundPlan) (*RoundPlan, error) {
	if _, err := s.S.GetProcess(ctx, key); err != nil {
		return nil, err
	}
	if !s.mayRounds(ctx, by, key) {
		return nil, ErrForbidden
	}
	was, err := s.roundPlan(ctx, key)
	if err != nil {
		return nil, err
	}
	if err := in.clean(was); err != nil {
		return nil, err
	}
	for _, r := range in.Rounds {
		for _, x := range r.Except {
			if x.User != "" {
				if _, err := s.S.GetUser(ctx, x.User); err != nil {
					return nil, invalid("%s: somebody in the exceptions is not known", r.Name)
				}
			}
		}
	}
	data := map[string]any{"on": in.On, "rounds": in.Rounds, "message": in.Message, "days": in.Days, "roles": in.Roles}
	err = s.record(ctx, by, "rounds.save", "process", key, data, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "rounds "+key); err != nil {
			return err
		}
		old, err := s.roundPlan(ctx, key)
		if err != nil {
			return err
		}
		if old.Rev != in.Rev {
			return conflict("somebody changed the rounds in the meantime: load the page again")
		}
		in.Process, in.Rev, in.UpdatedBy, in.UpdatedAt = key, old.Rev+1, by.ID, s.Now()
		data["before"] = old.Rounds
		return s.S.PutDoc(ctx, "rounds", key, in)
	})
	in.ProcessID = s.ID(ctx, store.KindProcess, key)
	return &in, err
}

// packedRounds are the rounds as they travel in a file: without the
// exceptions, which name people and organisations of this place.
func (s *Service) packedRounds(ctx context.Context, key string) *RoundPlan {
	p, err := s.roundPlan(ctx, key)
	if err != nil || len(p.Rounds) == 0 {
		return nil
	}
	out := *p
	out.Rev, out.UpdatedBy, out.UpdatedAt, out.Rounds = 0, "", time.Time{}, slices.Clone(p.Rounds)
	for i := range out.Rounds {
		out.Rounds[i].Except = nil
	}
	return &out
}

// ImportRounds takes over the rounds of a file, unless this place has its own.
func (s *Service) ImportRounds(ctx context.Context, by Actor, key string, in RoundPlan) error {
	old, err := s.roundPlan(ctx, key)
	if err != nil || old.Rev > 0 {
		return err
	}
	if err := in.clean(old); err != nil {
		return err
	}
	in.Process, in.Rev, in.UpdatedBy, in.UpdatedAt = key, 1, by.ID, s.Now()
	return s.record(ctx, by, "rounds.save", "process", key, map[string]any{"on": in.On, "rounds": in.Rounds, "import": true}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, "rounds", key, in)
	})
}

// remindRounds tells the chosen roles once that a round is about to close; a
// round that was moved is told again.
func (s *Service) remindRounds(ctx context.Context) (int, error) {
	plans, err := docs[RoundPlan](ctx, s, "rounds", "")
	if err != nil {
		return 0, err
	}
	n, now := 0, s.Now()
	for _, p := range plans {
		if !p.On || p.Days == 0 || len(p.Roles) == 0 {
			continue
		}
		for _, r := range p.Rounds {
			if now.Before(r.From) || !now.Before(r.To) || r.To.Sub(now) > time.Duration(p.Days)*24*time.Hour {
				continue
			}
			mark := fmt.Sprintf("%s/%s/%d", p.Process, r.ID, r.To.Unix())
			var told time.Time
			if err := s.S.GetDoc(ctx, "roundtold", mark, &told); err == nil {
				continue
			} else if !errors.Is(err, store.ErrNotFound) {
				return n, err
			}
			if err := s.S.Tx(ctx, func(ctx context.Context) error { return s.tellRound(ctx, p, &r, mark) }); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

func (s *Service) tellRound(ctx context.Context, p *RoundPlan, r *Round, mark string) error {
	if err := s.S.PutDoc(ctx, "roundtold", mark, s.Now()); err != nil {
		return err
	}
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return err
	}
	name := p.Process
	if d, err := s.S.GetProcess(ctx, p.Process); err == nil {
		name = d.Name
	}
	title := fmt.Sprintf("%s · %s → %s", name, r.Name, thaiDate(r.To.In(s.localZone(ctx)))+r.To.In(s.localZone(ctx)).Format(" 15:04"))
	for _, u := range us {
		if !u.Works(s.Now()) || !slices.ContainsFunc(p.Roles, func(x string) bool { return s.holds(ctx, u, x) }) {
			continue
		}
		app := "" // the app they open such cases in
		if in := s.opensIn(ctx, s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}), p.Process); len(in) > 0 {
			app = in[0]
		}
		s.notify(ctx, u.ID, "round", title, appLink(app, "/cases/new?type="+p.Process))
	}
	return nil
}
