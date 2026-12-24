package app

// What people see of the tasks added to a case (extra.go).

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// ExtraPage is all about the added tasks of a case; what can be chosen from
// stands in it only for who may add one.
type ExtraPage struct {
	May       bool         `json:"may"`
	Free      bool         `json:"free"`
	Templates []ExtraOffer `json:"templates,omitzero"`
	Forms     []ExtraName  `json:"forms,omitzero"`
	Steps     []ExtraStep  `json:"steps,omitzero"` // that can wait for a task
	Roles     []ExtraRole  `json:"roles,omitzero"`
	Queues    []ExtraName  `json:"queues,omitzero"`
	List      []ExtraRow   `json:"list"` // the newest first
}

type ExtraName struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type ExtraRole struct {
	ExtraName
	People int `json:"people"`
}

type ExtraStep struct {
	Node string `json:"node"`
	Name string `json:"name"`
	Now  bool   `json:"now,omitempty"` // the case stands there
}

// ExtraOffer is a prepared task with who it would go to in this case.
type ExtraOffer struct {
	Key        string  `json:"key"`
	Title      string  `json:"title"`
	Ask        string  `json:"ask,omitempty"`
	Who        ExtraTo `json:"who"`
	WhoName    string  `json:"whoName,omitempty"`
	Due        string  `json:"due,omitempty"`
	Remind     int     `json:"remind,omitempty"`
	FormKey    string  `json:"formKey,omitempty"`
	Before     string  `json:"before,omitempty"`
	BeforeName string  `json:"beforeName,omitempty"`
	Open       bool    `json:"open"`
}

// ExtraRow is one added task with its answer.
type ExtraRow struct {
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	Ask        string           `json:"ask,omitempty"`
	By         string           `json:"by"`
	ByName     string           `json:"byName,omitempty"`
	At         time.Time        `json:"at"`
	Who        ExtraTo          `json:"who"`
	WhoName    string           `json:"whoName,omitempty"`
	DueAt      *time.Time       `json:"dueAt,omitempty"`
	Status     store.WorkStatus `json:"status"`
	Before     string           `json:"before,omitempty"`
	BeforeName string           `json:"beforeName,omitempty"`
	Open       bool             `json:"open"`
	Nobody     *time.Time       `json:"nobody,omitempty"` // since when nobody can do it
	Mine       bool             `json:"mine"`
	MayBack    bool             `json:"mayBack"`
	DoneBy     string           `json:"doneBy,omitempty"`
	DoneName   string           `json:"doneName,omitempty"`
	DoneAt     *time.Time       `json:"doneAt,omitempty"`
	BackBy     string           `json:"backBy,omitempty"`
	BackName   string           `json:"backName,omitempty"`
	BackWhy    string           `json:"backWhy,omitempty"`
	Ended      bool             `json:"ended,omitempty"` // it ended with the case
	ExtraReply
}

// ExtraReply is an answer as somebody may see it.
type ExtraReply struct {
	Reply string         `json:"reply,omitempty"`
	Files []ExtraFile    `json:"files,omitempty"`
	Form  *store.Form    `json:"form,omitempty"`
	Data  map[string]any `json:"data,omitempty"`
}

type ExtraFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExtraOf are the added tasks of a case, and what can be added to it.
func (s *Service) ExtraOf(ctx context.Context, by Actor, caseID string) (*ExtraPage, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	out := &ExtraPage{May: s.mayExtra(ctx, by, c) == nil, List: []ExtraRow{}}
	if out.May {
		if err := s.extraChoices(ctx, c, out); err != nil {
			return nil, err
		}
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Extra: true})
	if err != nil {
		return nil, err
	}
	ws = slices.DeleteFunc(ws, func(w *store.Work) bool { return !mayKnow(by, c, w) })
	if len(ws) == 0 {
		return out, nil
	}
	slices.SortStableFunc(ws, func(a, b *store.Work) int { return b.CreatedAt.Compare(a.CreatedAt) })
	as, err := s.extraAnswers(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	mine, hidden := s.WorkableBy(ctx, by, ws), s.hiddenFiles(ctx, by, c)
	for _, w := range ws {
		x := w.Extra
		r := ExtraRow{ID: w.ID, Title: w.Name, Ask: x.Ask, By: x.By, ByName: s.nameOf(ctx, x.By), At: x.At, DueAt: w.DueAt, Status: w.Status,
			Before: x.Before, BeforeName: x.BeforeName, Open: x.Open, Nobody: x.Nobody, Mine: contains(mine, w.ID) && goesOn(c), MayBack: !w.Over() && s.mayBack(ctx, by, c, w)}
		r.Who, r.WhoName = s.whoHas(ctx, w)
		if w.Status == store.WorkDone {
			r.DoneBy, r.DoneName, r.DoneAt = w.CompletedBy, s.nameOf(ctx, w.CompletedBy), w.CompletedAt
			if r.ExtraReply, err = s.extraReply(ctx, by, c, as[w.ID], hidden); err != nil {
				return nil, err
			}
		}
		if w.Status == store.WorkCancelled {
			if r.Ended = x.BackBy == "" || SystemID(x.BackBy); !r.Ended {
				r.BackBy, r.BackName, r.BackWhy = x.BackBy, s.nameOf(ctx, x.BackBy), x.BackWhy
			}
		}
		out.List = append(out.List, r)
	}
	return out, nil
}

// extraChoices is what somebody chooses from when they add a task.
func (s *Service) extraChoices(ctx context.Context, c *store.Case, out *ExtraPage) error {
	set := s.extraSet(ctx, c)
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return err
	}
	out.Free = set.Free
	out.Templates, out.Forms, out.Steps, out.Roles, out.Queues = []ExtraOffer{}, []ExtraName{}, []ExtraStep{}, []ExtraRole{}, []ExtraName{}
	for i := range set.Templates {
		t := &set.Templates[i]
		if !offered(t, c) {
			continue
		}
		o := ExtraOffer{Key: t.Key, Title: t.Title, Ask: t.Ask, Who: s.extraWho(ctx, c, t), Due: t.Due, Remind: t.Remind, FormKey: t.FormKey, Before: t.Before, Open: t.Open}
		switch {
		case o.Who.User != "":
			o.WhoName = s.nameOf(ctx, o.Who.User)
		case o.Who.Queue != "":
			_, o.WhoName = s.poolWords(ctx, queuePrefix+o.Who.Queue)
		case o.Who.Role != "":
			_, o.WhoName = s.poolWords(ctx, s.appRole(ctx, c.App, o.Who.Role))
		}
		if n := p.Nodes[t.Before]; n != nil {
			o.BeforeName = firstNonEmpty(n.Name, n.ID)
		}
		out.Templates = append(out.Templates, o)
	}
	for _, k := range set.Forms {
		if f, err := s.FormOf(ctx, c.VersionID, k); err == nil {
			out.Forms = append(out.Forms, ExtraName{k, firstNonEmpty(f.Name, k)})
		}
	}
	now := tokensOf(c)
	for _, n := range p.Nodes {
		if s.checkBefore(ctx, c.VersionID, n) == nil {
			out.Steps = append(out.Steps, ExtraStep{Node: n.ID, Name: firstNonEmpty(n.Name, n.ID), Now: contains(now, n.ID)})
		}
	}
	order := flowOrder(p)
	slices.SortFunc(out.Steps, func(a, b ExtraStep) int {
		return cmp.Or(order[a.Node]-order[b.Node], strings.Compare(a.Node, b.Node))
	})
	roles, err := s.DoerRoles(ctx, c.ProcessKey)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r.Kind == "org" || slices.ContainsFunc(r.Apps, func(a DoerApp) bool { return a.Key == c.App }) {
			out.Roles = append(out.Roles, ExtraRole{ExtraName{r.Key, r.Name}, r.People})
		}
	}
	for _, q := range s.queuesOf(ctx) {
		out.Queues = append(out.Queues, ExtraName{q.Key, firstNonEmpty(q.Name, q.Key)})
	}
	return nil
}

// tokensOf are the steps a case stands at.
func tokensOf(c *store.Case) []string {
	var out []string
	if c.Instance != nil {
		for _, t := range c.Instance.Tokens {
			out = append(out, t.Node)
		}
	}
	return out
}

// whoHas is who a piece of work is with, and in words.
func (s *Service) whoHas(ctx context.Context, w *store.Work) (ExtraTo, string) {
	if w.Assignee != "" {
		return ExtraTo{User: w.Assignee}, s.nameOf(ctx, w.Assignee)
	}
	return s.poolWords(ctx, w.Role)
}

// poolWords is a role, queue or unit that work waits for, and in words.
func (s *Service) poolWords(ctx context.Context, role string) (ExtraTo, string) {
	if role == "" {
		return ExtraTo{}, ""
	}
	if k, ok := strings.CutPrefix(role, queuePrefix); ok {
		for _, q := range s.queuesOf(ctx) {
			if q.Key == k {
				return ExtraTo{Queue: k}, firstNonEmpty(q.Name, k)
			}
		}
		return ExtraTo{Queue: k}, k
	}
	if x, ok := strings.CutPrefix(role, orgPrefix); ok {
		code, r, _ := strings.Cut(x, "|")
		name := code
		if o, err := s.S.GetOrg(ctx, code); err == nil {
			name = firstNonEmpty(o.Name, code)
		}
		if r != "" {
			name += ", " + s.roleName(ctx, r)
		}
		return ExtraTo{Org: code, Role: plainRole(r)}, name
	}
	return ExtraTo{Role: plainRole(role)}, s.roleName(ctx, role)
}

// extraAnswers are the answers to the added tasks of a case, by work.
func (s *Service) extraAnswers(ctx context.Context, caseID string) (map[string]*ExtraAnswer, error) {
	as, err := docs[ExtraAnswer](ctx, s, extraAnswerKind, caseID+"|")
	out := map[string]*ExtraAnswer{}
	for _, a := range as {
		out[a.Work] = a
	}
	return out, err
}

// asAsked is the case with the version whose form a task asks: after the case
// moved to another version the questions stay those that were put.
func asAsked(c *store.Case, version string) *store.Case {
	if version == "" || version == c.VersionID {
		return c
	}
	x := *c
	x.VersionID = version
	return &x
}

// extraReply is an answer with what somebody may see of it; hidden are the
// files of the case they may not open.
func (s *Service) extraReply(ctx context.Context, by Actor, c *store.Case, a *ExtraAnswer, hidden map[string]bool) (ExtraReply, error) {
	out := ExtraReply{}
	if a == nil { // the case was destroyed
		return out, nil
	}
	out.Reply = a.Reply
	fs, err := s.files()
	if err != nil && len(a.Files) > 0 {
		return out, err
	}
	for _, id := range a.Files {
		f, err := fs.GetFile(ctx, id)
		if errors.Is(err, store.ErrNotFound) || hidden[id] {
			continue
		} else if err != nil {
			return out, err
		}
		out.Files = append(out.Files, ExtraFile{id, f.Name})
	}
	if a.Form == "" {
		return out, nil
	}
	data, fv := s.RedactVars(ctx, by, asAsked(c, a.Version), a.Data, a.Form)
	if f, err := s.FormOf(ctx, a.Version, a.Form); err == nil {
		out.Form = RedactForm(f, fv)
	}
	out.Data = data
	return out, nil
}

// ExtraAsked is what stands beside an added task on its page.
type ExtraAsked struct {
	Ask        string    `json:"ask,omitempty"`
	By         string    `json:"by"`
	ByName     string    `json:"byName,omitempty"`
	At         time.Time `json:"at"`
	BeforeName string    `json:"beforeName,omitempty"`
	ExtraReply
}

// ExtraOn is that of a piece of work, nil for a step of the flow. The page has
// the form already.
func (s *Service) ExtraOn(ctx context.Context, by Actor, w *store.Work, c *store.Case) (*ExtraAsked, error) {
	x := w.Extra
	if x == nil {
		return nil, nil
	}
	out := &ExtraAsked{Ask: x.Ask, By: x.By, ByName: s.nameOf(ctx, x.By), At: x.At, BeforeName: x.BeforeName}
	if w.Status != store.WorkDone {
		return out, nil
	}
	var a ExtraAnswer
	err := s.S.GetDoc(ctx, extraAnswerKind, extraAnswerKey(c.ID, w.ID), &a)
	if errors.Is(err, store.ErrNotFound) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	out.ExtraReply, err = s.extraReply(ctx, by, c, &a, s.hiddenFiles(ctx, by, c))
	out.Form = nil
	return out, err
}

// AskedOn is the case as the form of a piece of work sees it.
func AskedOn(w *store.Work, c *store.Case) *store.Case {
	if w.Extra == nil {
		return c
	}
	return asAsked(c, w.Extra.Version)
}

// HeldBy is a task a step waits for. Who may not know of it is told only until
// when it is due.
type HeldBy struct {
	ID      string     `json:"id,omitempty"`
	Title   string     `json:"title,omitempty"`
	WhoName string     `json:"whoName,omitempty"`
	DueAt   *time.Time `json:"dueAt,omitempty"`
	Nobody  *time.Time `json:"nobody,omitempty"`
}

func (s *Service) HeldBy(ctx context.Context, by Actor, w *store.Work, c *store.Case) ([]HeldBy, error) {
	if w.Over() {
		return nil, nil
	}
	ws, err := s.heldUp(ctx, w)
	var out []HeldBy
	for _, x := range ws {
		if !mayKnow(by, c, x) {
			out = append(out, HeldBy{DueAt: x.DueAt})
			continue
		}
		_, who := s.whoHas(ctx, x)
		out = append(out, HeldBy{ID: x.ID, Title: x.Name, WhoName: who, DueAt: x.DueAt, Nobody: x.Extra.Nobody})
	}
	return out, err
}
