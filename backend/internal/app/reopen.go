package app

// Opening a closed case again, at a step the case type allows. The rule of
// today counts, that of the version a new case would run on: a published
// version cannot be changed, and cases that are closed run on old ones.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const maxReopenDays = 3650

// checkReopen looks at the setting of a case model against its drawing.
func checkReopen(set *store.ReopenRules, p *bpmn.Process) error {
	if set == nil {
		return nil
	}
	if set.Days < 0 || set.Days > maxReopenDays {
		return invalid("choose between 0 and %d days", maxReopenDays)
	}
	if len(set.Steps) == 0 {
		return invalid("choose at least one step the case can go on from")
	}
	for _, k := range set.Steps {
		if !reopensAt(p, k) {
			name := k
			if n := p.Nodes[k]; n != nil {
				name = firstNonEmpty(n.Name, k)
			}
			return invalid("the case cannot go on from %q: choose a step one person or a group does, outside a part of its own and not beside another way that runs at the same time", name)
		}
	}
	return nil
}

func reopensAt(p *bpmn.Process, node string) bool {
	return engine.ReopensAt(p, node) && engine.AloneFrom(p, node)
}

// SaveReopen is part of a draft version, as the rest of its case model is.
func (s *Service) SaveReopen(ctx context.Context, by Actor, vid string, set *store.ReopenRules) (*store.Version, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return nil, err
	}
	if v.Status != store.Draft {
		return nil, conflict("version %d is %s; clone it to change the case model", v.No, v.Status)
	}
	p, _, err := s.Process(ctx, vid)
	if err != nil {
		return nil, err
	}
	if err := checkReopen(set, p); err != nil {
		return nil, err
	}
	m := store.CaseModel{}
	if v.Model != nil {
		m = *v.Model
	}
	m.Reopen = set
	v.Model = &m
	return v, s.record(ctx, by, "model.reopen", "version", vid, map[string]any{"on": set != nil}, func(ctx context.Context) error { return s.S.PutVersion(ctx, v) })
}

// today's version of the type of a case, in its app; without one for its year
// the newest that is published, and its own when there is none.
func (s *Service) versionNow(ctx context.Context, c *store.Case) (*store.Version, error) {
	var vars map[string]any
	if c.Instance != nil {
		vars = c.Instance.Vars
	}
	none := func(err error) bool { return errors.Is(err, ErrInvalid) || errors.Is(err, store.ErrNotFound) }
	v, err := s.versionFor(engine.WithApp(ctx, c.App), c.ProcessKey, c.FiscalYear, vars)
	if none(err) {
		v, err = s.ResolveVersion(ctx, c.ProcessKey, 0)
	}
	if none(err) {
		v, err = s.S.GetVersion(ctx, c.VersionID)
	}
	return v, err
}

func reopenOf(v *store.Version) *store.ReopenRules {
	if v == nil || v.Model == nil {
		return nil
	}
	return v.Model.Reopen
}

// reopenRight: somebody may open closed cases like this one again, whether or
// not this one can be.
func (s *Service) reopenRight(ctx context.Context, by Actor, c *store.Case, set *store.ReopenRules) bool {
	if by.Preview || by.web || set == nil {
		return false
	}
	a := s.Access(ctx, by, c)
	return by.Has(RoleAdmin) || len(set.Roles) == 0 && a.Can("manage") || len(set.Roles) > 0 && a.Can("view") && anyOf(s.inApp(ctx, by, c.App), set.Roles)
}

// reopenUntil is the last moment a case can be opened again, nil: no limit.
// The days are those of the calendar, the last one is in.
func (s *Service) reopenUntil(ctx context.Context, c *store.Case, days int) *time.Time {
	if days == 0 {
		return nil
	}
	y, m, d := c.UpdatedAt.In(s.localZone(ctx)).Date()
	t := time.Date(y, m, d+days+1, 0, 0, 0, 0, s.localZone(ctx)).Add(-time.Second)
	return &t
}

// stayShut says why a case cannot be opened again, whoever asks.
func (s *Service) stayShut(ctx context.Context, c *store.Case, set *store.ReopenRules) error {
	switch {
	case set == nil:
		return conflict("cases of this type are not opened again")
	case !c.IsClosed() || c.Instance == nil:
		return conflict("case %s is not closed", c.Number)
	case c.Status == string(engine.Cancelled) && !set.Cancelled:
		return conflict("a cancelled case of this type is not opened again")
	case c.Erased != nil:
		return conflict("the data of this case was destroyed already")
	}
	if t := s.reopenUntil(ctx, c, set.Days); t != nil && !s.Now().Before(t.Add(time.Second)) {
		return conflict("the time to open this case again has passed: it was %d days", set.Days)
	}
	ds, err := docs[Destruction](ctx, s, "destruction", "")
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.Status != "asked" && d.Status != "running" || !slices.ContainsFunc(d.Cases, func(x DestroyCase) bool { return x.ID == c.ID && (x.State == "" || x.State == "failed") }) {
			continue
		}
		if d.Status == "running" {
			return conflict("this case is being destroyed")
		}
		return conflict("this case stands on a list of cases to destroy: that list has to be refused first")
	}
	if c.Instance.ParentToken != "" {
		no := c.ParentID
		if up, err := s.S.GetCase(ctx, c.ParentID); err == nil {
			no = up.Number
		}
		return conflict("this case was a step of %s: open that case again", no)
	}
	return nil
}

// reopenOn is the version a case goes on with from a step: its own, and only
// when that is archived the one of today, when it has the step too.
func (s *Service) reopenOn(ctx context.Context, c *store.Case, now *store.Version, step string) (*store.Version, error) {
	p, v, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return nil, err
	}
	n := p.Nodes[step]
	if v.Status == store.Archived && now.ID != v.ID {
		was := n
		if p, v, err = s.Process(ctx, now.ID); err != nil {
			return nil, err
		}
		if n = p.Nodes[step]; was == nil || n == nil || n.Type != was.Type {
			return nil, conflict("the version of this case is not used any more and the current one does not have this step")
		}
	}
	if n == nil || !reopensAt(p, step) {
		return nil, invalid("the case cannot go on from this step")
	}
	return v, nil
}

// ReopenPage is what the dialog that opens a case again needs.
type ReopenPage struct {
	May         bool         `json:"may"`
	Why         string       `json:"why"` // why it cannot be, for who has the right
	Until       *time.Time   `json:"until,omitempty"`
	Steps       []ReopenStep `json:"steps"`
	ContinuedBy []CaseRef    `json:"continuedBy"`
	Continue    bool         `json:"continue"` // a new case can be begun from it
}

type ReopenStep struct {
	Node  string `json:"node"`
	Name  string `json:"name"`
	Stage string `json:"stage,omitempty"`
}

// CaseRef names a case; without an id it is not theirs to open.
type CaseRef struct {
	ID     string `json:"id,omitempty"`
	Number string `json:"number"`
}

// Reopening says whether somebody may open a case again, and at which steps.
func (s *Service) Reopening(ctx context.Context, by Actor, caseID string) (*ReopenPage, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	out := &ReopenPage{Steps: []ReopenStep{}, ContinuedBy: []CaseRef{}}
	now, err := s.versionNow(ctx, c)
	if err != nil {
		return nil, err
	}
	out.Continue = s.continues(ctx, by, c)
	set := reopenOf(now)
	if set != nil && !s.reopenRight(ctx, by, c, set) || by.web || by.Preview {
		return out, nil
	}
	if err := s.stayShut(ctx, c, set); errors.Is(err, ErrConflict) {
		out.Why = strings.TrimPrefix(err.Error(), ErrConflict.Error()+": ")
		return out, nil
	} else if err != nil {
		return nil, err
	}
	if out.Steps, err = s.reopenSteps(ctx, c, now, set); err != nil {
		return nil, err
	}
	if out.May = len(out.Steps) > 0; !out.May {
		out.Why = "the case cannot go on from this step"
		return out, nil
	}
	out.Until = s.reopenUntil(ctx, c, set.Days)
	for _, x := range s.chainOf(ctx, c) {
		l, err := s.S.GetCase(ctx, x)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if l.Continues != c.ID {
			continue
		}
		r := CaseRef{Number: l.Number}
		if s.Access(ctx, by, l).Can("view") {
			r.ID = l.ID
		}
		out.ContinuedBy = append(out.ContinuedBy, r)
	}
	return out, nil
}

// reopenSteps are the steps of the setting this case can go on from.
func (s *Service) reopenSteps(ctx context.Context, c *store.Case, now *store.Version, set *store.ReopenRules) ([]ReopenStep, error) {
	out := []ReopenStep{}
	for _, k := range set.Steps {
		v, err := s.reopenOn(ctx, c, now, k)
		if errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) {
			continue
		} else if err != nil {
			return nil, err
		}
		p, _, err := s.Process(ctx, v.ID)
		if err != nil {
			return nil, err
		}
		x := ReopenStep{Node: k, Name: firstNonEmpty(p.Nodes[k].Name, k)}
		if v.Model != nil {
			if st := v.Model.Stage(stageOf(v.Model, p, k)); st != nil {
				x.Stage = firstNonEmpty(st.Name, st.Key)
			}
		}
		out = append(out, x)
	}
	return out, nil
}

// mayReopen is Reopening for the button of the page.
func (s *Service) mayReopen(ctx context.Context, by Actor, c *store.Case) bool {
	if !c.IsClosed() || by.web || by.Preview {
		return false
	}
	now, err := s.versionNow(ctx, c)
	if set := reopenOf(now); err == nil && s.reopenRight(ctx, by, c, set) && s.stayShut(ctx, c, set) == nil {
		l, err := s.reopenSteps(ctx, c, now, set)
		return err == nil && len(l) > 0
	}
	return false
}

// continues: the person can begin a new case of the type from this one.
func (s *Service) continues(ctx context.Context, by Actor, c *store.Case) bool {
	if c.Status != string(engine.Completed) || c.Erased != nil || c.Test || by.web || by.Preview {
		return false
	}
	in := engine.WithApp(ctx, c.App)
	v, err := s.versionFor(in, c.ProcessKey, 0, nil)
	a := s.TypeAccess(in, by, c.ProcessKey)
	return err == nil && continueOf(v) != nil && a.Can("work") && a.Allows("create")
}

// Reopen opens a closed case again at one of the steps the case type allows.
func (s *Service) Reopen(ctx context.Context, by Actor, caseID, to, reason string) (*store.Case, error) {
	var out *store.Case
	err := s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "destroy "+caseID); err != nil { // neither destroyed nor held meanwhile
			return err
		}
		c, err := s.viewCase(ctx, by, caseID)
		if err != nil {
			return err
		}
		if by.web || by.Preview {
			return ErrForbidden
		}
		now, err := s.versionNow(ctx, c)
		if err != nil {
			return err
		}
		set := reopenOf(now)
		if set != nil && !s.reopenRight(ctx, by, c, set) {
			return ErrForbidden
		}
		if err := s.stayShut(ctx, c, set); err != nil {
			return err
		}
		if !contains(set.Steps, to) {
			return invalid("choose the step the case goes on from")
		}
		v, err := s.reopenOn(ctx, c, now, to)
		if err != nil {
			return err
		}
		if reason = strings.TrimSpace(reason); reason == "" {
			return invalid("say why")
		}
		p, _, err := s.Process(ctx, v.ID)
		if err != nil {
			return err
		}
		if sc, ok := s.S.(store.Scaler); ok { // out of the archive, if it is there
			n, err := sc.Unarchive(ctx, c.ID)
			if err != nil {
				return err
			}
			if n == 0 {
				if c, err = s.S.GetCase(ctx, c.ID); err != nil {
					return err
				}
			}
		}
		out = c
		return s.goOn(ctx, by, c, p, v, to, reason)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// goOn notes on a closed case that it is open again, and lets it run from the
// step. It was closed until now: that time is not counted.
func (s *Service) goOn(ctx context.Context, by Actor, c *store.Case, p *bpmn.Process, v *store.Version, to, reason string) error {
	now, closed := s.Now(), c.UpdatedAt
	if err := s.auditCase(ctx, by, "case.reopen", c, map[string]any{"reason": reason, "to": to, "toName": firstNonEmpty(p.Nodes[to].Name, to), "was": c.Status, "closedAt": closed}); err != nil {
		return err
	}
	if err := s.tellChain(ctx, by, c); err != nil {
		return err
	}
	if c.ParentID != "" {
		if err := s.noteChild(ctx, by, c, false); err != nil {
			return err
		}
	}
	c.Reopened = append(c.Reopened, store.Reopened{At: now, By: by.ID, Reason: reason, To: to, Was: c.Status, ClosedAt: closed, Ran: int64(c.Ran() / time.Second)})
	c.ClosedFor += int64(now.Sub(closed) / time.Second)
	c.Closed = false // the next closing is told as this one was
	for i := range c.StageHistory {
		if c.StageHistory[i].Left == nil {
			c.StageHistory[i].Left = &closed
		}
	}
	if v.ID != c.VersionID {
		c.VersionID, c.Instance.VersionID = v.ID, v.ID
		if v.Model != nil {
			recalc(v.Model, c.Instance.Vars) // figures the new version adds, or works out another way
		}
	}
	fx, err := s.E.Reopen(ctx, p, c.Instance, to, by.ID)
	if err != nil {
		return err
	}
	c.Status = string(c.Instance.Status)
	s.emit(ctx, c, "case.reopened", map[string]any{"by": by.ID, "step": to})
	s.tellReopened(ctx, by, c)
	return s.apply(ctx, by, c, p, fx)
}

// tellChain writes into the history of the cases begun from this one that it
// is open again. What they copied stays as it is.
func (s *Service) tellChain(ctx context.Context, by Actor, c *store.Case) error {
	for _, x := range s.chainOf(ctx, c) {
		l, err := s.S.GetCase(ctx, x)
		if isNotFound(err) || err == nil && (l.Continues != c.ID || l.Erased != nil) {
			continue
		}
		if err != nil {
			return err
		}
		if err := s.auditCase(ctx, by, "case.earlier", l, map[string]any{"case": c.ID, "number": c.Number}); err != nil {
			return err
		}
	}
	return nil
}

// noteChild writes into the history of the case above that a sub-case was
// opened again, or closed again after that.
func (s *Service) noteChild(ctx context.Context, by Actor, c *store.Case, closed bool) error {
	up, err := s.S.GetCase(ctx, c.ParentID)
	if isNotFound(err) || err == nil && up.Erased != nil {
		return nil
	}
	if err != nil {
		return err
	}
	return s.auditCase(ctx, by, "case.child", up, map[string]any{"child": c.ID, "number": c.Number, "closed": closed})
}

// tellReopened tells who asked for the case, as they were told how it ended.
func (s *Service) tellReopened(ctx context.Context, by Actor, c *store.Case) {
	if c.Test {
		return
	}
	if strings.HasPrefix(c.CreatedBy, webPrefix) {
		s.mailVisitor(ctx, c.CreatedBy, "case.reopened")
		return
	}
	who := requesterOf(c)
	if v, _ := s.notices(ctx, c); who == by.ID || SystemID(who) || c.ParentID != "" || v != nil && v.Model.QuietResult {
		return
	}
	s.send(ctx, who, "reopened", store.Text{Th: c.Number + " · เปิดเรื่องอีกครั้ง", En: c.Number + " · opened again"}, store.Text{}, caseLink(c), nil)
}
