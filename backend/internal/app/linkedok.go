package app

// The second person. What writes into another system, and what shows personal
// columns of one, starts only after somebody who did not build it has approved
// it. The approval holds for exactly what was read: another address, another
// rule or more people with a role, and it waits again.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Approval of one operation of one app.
type Approval struct {
	Sum   string     `json:"sum"`
	Where string     `json:"where"` // checksum of the place alone
	By    string     `json:"by"`
	At    time.Time  `json:"at"`
	Ended *time.Time `json:"ended,omitempty"`
}

// approvals are the last ten of an operation: going back to a release finds
// the one that fits.
type approvals struct {
	Op   string     `json:"op"` // "loans.change"
	List []Approval `json:"list"`
}

// secondFor says why an operation needs a second person: writes | personal | "".
// A search that finds one row tells whether a number is in there without
// showing the column, so naming it is enough.
func secondFor(t *store.Linked, o *store.LinkedOp, m marked) string {
	if writes(o) {
		return "writes"
	}
	if len(personalIn(t, o, m)) > 0 || m.asks[o.Key] {
		return "personal"
	}
	return ""
}

// personalIn are the personal columns an operation shows or can ask for. A
// condition with a fixed value asks as well: whoever writes it and sees which
// rows are left knows the value in the end.
func personalIn(t *store.Linked, o *store.LinkedOp, m marked) []string {
	names := slices.Concat(o.Columns, o.Find, o.Filter, o.Sort)
	if o.First != nil {
		names = append(names, o.First.Column)
	}
	if t.Title != "" {
		names = append(names, t.Title)
	}
	names = append(names, fixedOn(t, o)...)
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(k string) bool { return !m.personal[k] })
}

// fixedOn are the columns that conditions of an operation, or the rules for its
// rows, compare with what the builder of the app wrote there.
func fixedOn(t *store.Linked, o *store.LinkedOp) []string {
	var out []string
	add := func(l []store.RowTest) {
		for _, w := range l {
			if w.From == "" {
				out = append(out, w.Column)
			}
		}
	}
	add(o.Where)
	for _, r := range t.Rows {
		add(r.Where)
	}
	return out
}

// opensFirst: with an API the record is opened before this is sent. What is
// added by PUT would else take the place of whatever stands there.
func opensFirst(o *store.LinkedOp) bool {
	return o.Does == "change" || o.Does == "remove" || o.Does == "add" && o.Rest != nil && o.Rest.Method == "PUT"
}

func sumOf(parts ...any) string {
	b, _ := json.Marshal(parts)
	return checksum(string(b))
}

func placeSum(src *Source) string { return sumOf(src.ID, src.Place, src.Secret) }

// opSum is what an approval holds for. A new password does not change it.
func opSum(c *store.AppContent, src *Source, t *store.Linked, o *store.LinkedOp, m marked) string {
	bare := *t
	bare.Ops, bare.Hands = nil, nil
	ops := []*store.LinkedOp{o}
	if open := openOf(t); open != nil && opensFirst(o) {
		ops = append(ops, open) // what stands there now is read with it
	}
	return sumOf(ops, bare, src.ID, src.Place, src.Secret, m.counting, peers(c, t, ops...))
}

func opName(t *store.Linked, o *store.LinkedOp) string { return t.Key + "." + o.Key }

func (s *Service) approvalsOf(ctx context.Context, app, op string) (*approvals, error) {
	x := approvals{Op: op}
	if err := s.S.GetDoc(ctx, "linkedok", app+"/"+op, &x); err != nil && !isNotFound(err) {
		return nil, err
	}
	return &x, nil
}

// approvedOp is the approval in force for an operation as it is now; nil = it waits.
func (s *Service) approvedOp(ctx context.Context, app string, c *store.AppContent, src *Source, t *store.Linked, o *store.LinkedOp) (*Approval, error) {
	x, err := s.approvalsOf(ctx, app, opName(t, o))
	if err != nil {
		return nil, err
	}
	return x.holds(opSum(c, src, t, o, marksOf(src, t))), nil
}

func (x *approvals) holds(sum string) *Approval {
	for i := range x.List {
		if a := &x.List[i]; a.Sum == sum && a.Ended == nil {
			return a
		}
	}
	return nil
}

// approvedOps counts those in force of all tables of a need.
func (s *Service) approvedOps(ctx context.Context, app string, c *store.AppContent, src *Source, need string) (int, error) {
	n := 0
	for i := range c.Linked {
		t := &c.Linked[i]
		if t.Need != need {
			continue
		}
		m := marksOf(src, t)
		for j := range t.Ops {
			if secondFor(t, &t.Ops[j], m) == "" {
				continue
			}
			ok, err := s.approvedOp(ctx, app, c, src, t, &t.Ops[j])
			if err != nil {
				return 0, err
			}
			if ok != nil {
				n++
			}
		}
	}
	return n, nil
}

// OpToApprove is an operation that needs a second person, with what is really
// called: a name like "Close" is only what its builder says.
type OpToApprove struct {
	Op  string `json:"op"`
	Why string `json:"why"`
	// Personal are the columns with personal data it shows, asks for or writes:
	// also those only the administrator calls so.
	Personal []string   `json:"personal"`
	Sum      string     `json:"sum"`
	State    string     `json:"state"` // waits | approved
	By       string     `json:"by,omitempty"`
	At       *time.Time `json:"at,omitempty"`
	Where    string     `json:"where,omitempty"`
	Party    string     `json:"party,omitempty"`
	Call     *OpCall    `json:"call,omitempty"`
	Along    []string   `json:"along,omitempty"` // tables whose rows go along when one is removed
	May      bool       `json:"may"`
	Not      string     `json:"not,omitempty"` // duty | hands | asked | moved
	MayEnd   bool       `json:"mayEnd"`
}

type OpCall struct {
	Object string         `json:"object"`
	Method string         `json:"method,omitempty"`
	Path   string         `json:"path,omitempty"`
	Fixed  []FixedParam   `json:"fixed,omitempty"`
	Whole  bool           `json:"whole"`
	Good   []int          `json:"good,omitempty"`
	Yes    *store.RestYes `json:"yes,omitempty"`
	Open   *OpenCall      `json:"open,omitempty"` // what it is checked against
	Once   string         `json:"once,omitempty"` // the header in which the number of the request goes out
}

type FixedParam struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type OpenCall struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func callOf(t *store.Linked, o *store.LinkedOp) *OpCall {
	out := &OpCall{Object: t.Object}
	r := o.Rest
	if r == nil {
		return out
	}
	out.Method, out.Path, out.Whole, out.Good, out.Yes, out.Once = r.Method, r.Path, r.Whole, r.Good, r.Yes, r.Once
	for _, p := range r.Params {
		if p.Take == "fixed" {
			out.Fixed = append(out.Fixed, FixedParam{p.Name, p.Value})
		}
	}
	if open := openOf(t); open != nil && open.Rest != nil && opensFirst(o) {
		out.Open = &OpenCall{open.Rest.Method, open.Rest.Path}
	}
	return out
}

func whereText(src *Source) string {
	if src.Place.Kind == "rest" {
		return src.Name.String() + ", " + src.Place.Base
	}
	return src.Name.String() + ", " + net.JoinHostPort(src.Place.Host, strconv.Itoa(src.Place.Port))
}

// notBy says why somebody may not approve an operation of a release: whoever
// had a hand in it, and whoever would turn what others approved to another place.
func (s *Service) notBy(by Actor, a *store.App, rel *store.AppRelease, t *store.Linked, m *Match, src *Source, x *approvals) string {
	switch {
	case !s.mayDecide(by, a):
		return "duty"
	case contains(t.Hands, by.ID):
		return "hands"
	case rel.RequestedBy == by.ID:
		return "asked"
	}
	where := placeSum(src)
	if (src.Moved == by.ID || m.By == by.ID) && slices.ContainsFunc(x.List, func(o Approval) bool { return o.Where != where }) {
		return "moved"
	}
	return ""
}

// toApprove tells how one operation stands; ok false = it needs nobody.
func (s *Service) toApprove(ctx context.Context, by Actor, a *store.App, c *store.AppContent, rel *store.AppRelease, t *store.Linked, o *store.LinkedOp) (out OpToApprove, ok bool, err error) {
	match, src, err := s.matched(ctx, a.Key, t.Need)
	if err != nil {
		return out, false, err
	}
	m := marksOf(src, t)
	out = OpToApprove{Op: opName(t, o), Why: secondFor(t, o, m), State: "waits", Personal: append([]string{}, personalIn(t, o, m)...)}
	for _, x := range o.Inputs {
		if m.personal[x.Column] && !contains(out.Personal, x.Column) {
			out.Personal = append(out.Personal, x.Column)
		}
	}
	for _, x := range o.Set {
		if m.personal[x.Column] && !contains(out.Personal, x.Column) {
			out.Personal = append(out.Personal, x.Column)
		}
	}
	if out.Why == "" {
		return out, false, nil
	}
	decides := s.mayDecide(by, a)
	if decides {
		out.Call = callOf(t, o)
	}
	if src == nil {
		return out, true, nil
	}
	if decides {
		out.Where = whereText(src)
	}
	if len(m.personal) > 0 {
		out.Party = src.Party
	}
	if o.Does == "remove" && src.Place.Kind != "rest" {
		sh, err := s.storedShape(ctx, src.ID, t.Object)
		if err != nil {
			return out, false, err
		}
		if sh != nil {
			out.Along = sh.Along
		}
	}
	x, err := s.approvalsOf(ctx, a.Key, out.Op)
	if err != nil {
		return out, false, err
	}
	out.Sum = opSum(c, src, t, o, m)
	if in := x.holds(out.Sum); in != nil {
		out.State, out.By, out.At = "approved", s.nameOf(ctx, in.By), &in.At
		out.MayEnd = decides || mayOwn(by, a)
	}
	if rel != nil {
		out.Not = s.notBy(by, a, rel, t, match, src, x)
		out.May = out.Not == ""
	}
	return out, true, nil
}

func (s *Service) opsToApprove(ctx context.Context, by Actor, a *store.App, c *store.AppContent, rel *store.AppRelease) ([]OpToApprove, error) {
	out := []OpToApprove{}
	for i := range c.Linked {
		t := &c.Linked[i]
		for j := range t.Ops {
			x, ok, err := s.toApprove(ctx, by, a, c, rel, t, &t.Ops[j])
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, x)
			}
		}
	}
	return out, nil
}

// Approving is one answer of a second person.
type Approving struct {
	Release int    `json:"release"`
	Op      string `json:"op"`
	Sum     string `json:"sum"` // what they read
	OK      bool   `json:"ok"`
	Note    string `json:"note"`
}

// ApproveLinked approves an operation of a release as it was read, or ends
// every approval of it at once.
func (s *Service) ApproveLinked(ctx context.Context, by Actor, key string, in Approving) (*OpToApprove, error) {
	var out OpToApprove
	err := s.tx(ctx, func(ctx context.Context) error {
		a, err := s.S.LockApp(ctx, key) // first, as when it is deleted: no approval is left for the next app of this name
		if err != nil {
			return err
		}
		if err := s.S.Lock(ctx, "linkedok "+key+"/"+in.Op); err != nil {
			return err
		}
		if !s.mayDecide(by, a) && (in.OK || !mayOwn(by, a)) {
			return ErrForbidden
		}
		rel, err := s.S.GetAppRelease(ctx, key, in.Release)
		if err != nil {
			return err
		}
		t, o := opOf(&rel.Content, in.Op)
		if o == nil {
			return store.ErrNotFound
		}
		match, src, err := s.matched(ctx, key, t.Need)
		if err != nil {
			return err
		}
		x, err := s.approvalsOf(ctx, key, in.Op)
		if err != nil {
			return err
		}
		action, now, sourceID := "source.end", s.Now().UTC(), ""
		if src != nil {
			sourceID = src.ID
		}
		if in.OK {
			action = "source.approve"
			if src == nil || opSum(&rel.Content, src, t, o, marksOf(src, t)) != in.Sum {
				return conflict("the action changed while you were reading: look at it again")
			}
			switch s.notBy(by, a, rel, t, match, src, x) {
			case "hands":
				return fmt.Errorf("%w: you shaped this action yourself: somebody else has to approve it", ErrForbidden)
			case "asked":
				return fmt.Errorf("%w: you asked for this release: somebody else has to approve its actions", ErrForbidden)
			case "moved":
				return fmt.Errorf("%w: you changed where this system stands: somebody else has to approve it again", ErrForbidden)
			}
			if x.holds(in.Sum) == nil {
				x.List = append(x.List, Approval{Sum: in.Sum, Where: placeSum(src), By: by.ID, At: now})
				x.List = x.List[max(0, len(x.List)-10):]
			}
		} else {
			for i := range x.List {
				if x.List[i].Ended == nil {
					x.List[i].Ended = &now
				}
			}
		}
		if err := s.audit(engine.WithApp(ctx, key), by, action, "source", sourceID,
			map[string]any{"op": in.Op, "sum": in.Sum, "release": in.Release, "note": strings.TrimSpace(in.Note)}); err != nil {
			return err
		}
		if err := s.S.PutDoc(ctx, "linkedok", key+"/"+in.Op, x); err != nil {
			return err
		}
		out, _, err = s.toApprove(ctx, by, a, &rel.Content, rel, t, o)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}
