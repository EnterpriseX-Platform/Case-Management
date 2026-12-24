package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// How long cases are kept, and how their data is destroyed: a list is made,
// a second person approves it, and a register says for good what was
// destroyed, when, and by whom.

// Retention is how long closed cases of one case type are kept.
type Retention struct {
	Process   string    `json:"process"`
	ProcessID string    `json:"processId,omitempty"` // told, not kept; so in the lists below
	Years     int       `json:"years"`
	Law       string    `json:"law,omitempty"`
	By        string    `json:"by,omitempty"`
	At        time.Time `json:"at"`
}

func (s *Service) retentions(ctx context.Context) (map[string]*Retention, error) {
	rs, err := docs[Retention](ctx, s, "retention", "")
	out := map[string]*Retention{}
	for _, r := range rs {
		out[r.Process] = r
	}
	return out, err
}

func (s *Service) Retentions(ctx context.Context, by Actor) (map[string]*Retention, error) {
	if !s.mayPrivacy(ctx, by) && !by.Has(RoleAuditor) {
		return nil, ErrForbidden
	}
	rs, err := s.retentions(ctx)
	for _, r := range rs {
		r.ProcessID = s.ID(ctx, store.KindProcess, r.Process)
	}
	return rs, err
}

// SaveRetention sets it; 0 years = kept until somebody decides otherwise.
func (s *Service) SaveRetention(ctx context.Context, by Actor, r Retention) error {
	if !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	if r.Years < 0 || r.Years > 100 {
		return invalid("choose between 0 and 100 years")
	}
	if _, err := s.S.GetProcess(ctx, r.Process); err != nil {
		return err
	}
	r.ProcessID, r.By, r.At = "", by.ID, s.Now()
	return s.record(ctx, by, "retention.save", "process", r.Process, map[string]any{"years": r.Years, "law": r.Law}, func(ctx context.Context) error {
		if r.Years == 0 {
			return s.S.DeleteDoc(ctx, "retention", r.Process)
		}
		return s.S.PutDoc(ctx, "retention", r.Process, r)
	})
}

// SetHold keeps a case from being destroyed, or lets it go again.
func (s *Service) SetHold(ctx context.Context, by Actor, caseID string, on bool, reason string) error {
	if !s.mayPrivacy(ctx, by) {
		return ErrForbidden
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return invalid("say why")
	}
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "destroy "+caseID); err != nil {
			return err
		}
		c, err := s.S.GetCase(ctx, caseID)
		if err != nil {
			return err
		}
		if c.Erased != nil {
			return conflict("the data of this case was destroyed already")
		}
		if on == (c.Hold != nil) {
			return nil
		}
		c.Hold = nil
		if on {
			c.Hold = &store.Hold{By: by.ID, At: s.Now(), Reason: reason}
		}
		if err := s.S.RewriteCase(ctx, c); err != nil {
			return err
		}
		return s.auditCase(ctx, by, map[bool]string{true: "case.hold", false: "case.release"}[on], c, map[string]any{"reason": reason})
	})
}

// ---- destruction

// Destruction is one list of cases to destroy; the lists together are the
// register of destruction.
type Destruction struct {
	ID        string        `json:"id"`
	Process   string        `json:"process,omitempty"` // "" = single cases, e.g. at a person's request
	ProcessID string        `json:"processId,omitempty"`
	Reason    string        `json:"reason"`
	Request   string        `json:"request,omitempty"` // the person's request behind it
	Status    string        `json:"status"`            // asked | refused | done
	AskedBy   string        `json:"askedBy"`
	AskedAt   time.Time     `json:"askedAt"`
	DecidedBy string        `json:"decidedBy,omitempty"`
	DecidedAt *time.Time    `json:"decidedAt,omitempty"`
	Answer    string        `json:"answer,omitempty"`
	Cases     []DestroyCase `json:"cases"`
}

type DestroyCase struct {
	ID        string    `json:"id"`
	Number    string    `json:"number"`
	Process   string    `json:"process"`
	ProcessID string    `json:"processId,omitempty"`
	ClosedAt  time.Time `json:"closedAt"`
	State     string    `json:"state,omitempty"` // "" | done | held | changed | failed
	Files     int       `json:"files,omitempty"`
}

// typeIDsOf adds the ids of the case types to a list that is about to be told.
func (s *Service) typeIDsOf(ctx context.Context, cs []DestroyCase) []DestroyCase {
	for i := range cs {
		cs[i].ProcessID = s.ID(ctx, store.KindProcess, cs[i].Process)
	}
	return cs
}

func (s *Service) shownDestruction(ctx context.Context, d *Destruction) *Destruction {
	d.ProcessID, d.Cases = s.ID(ctx, store.KindProcess, d.Process), s.typeIDsOf(ctx, d.Cases)
	return d
}

const destroyMost = 500 // cases in one list

// DueCases are the closed cases of a type whose time is up.
func (s *Service) DueCases(ctx context.Context, by Actor, process string) ([]DestroyCase, error) {
	cs, err := s.dueCases(ctx, by, process)
	return s.typeIDsOf(ctx, cs), err
}

func (s *Service) dueCases(ctx context.Context, by Actor, process string) ([]DestroyCase, error) {
	if !s.mayPrivacy(ctx, by) {
		return nil, ErrForbidden
	}
	rs, err := s.retentions(ctx)
	if err != nil {
		return nil, err
	}
	r := rs[process]
	if r == nil {
		return []DestroyCase{}, nil
	}
	cs, err := s.S.ClosedBefore(ctx, process, s.Now().AddDate(-r.Years, 0, 0), destroyMost)
	if err != nil {
		return nil, err
	}
	out := []DestroyCase{}
	for _, c := range cs {
		if c.Hold == nil {
			out = append(out, DestroyCase{ID: c.ID, Number: c.Number, Process: c.ProcessKey, ClosedAt: c.UpdatedAt})
		}
	}
	return out, nil
}

func (s *Service) Destructions(ctx context.Context, by Actor) ([]*Destruction, error) {
	if !s.mayPrivacy(ctx, by) && !by.Has(RoleAuditor) {
		return nil, ErrForbidden
	}
	ds, err := docs[Destruction](ctx, s, "destruction", "")
	slices.SortFunc(ds, func(a, b *Destruction) int { return b.AskedAt.Compare(a.AskedAt) })
	for _, d := range ds {
		s.shownDestruction(ctx, d)
	}
	return ds, err
}

// AskDestruction makes a list: every due case of a type, or the cases named.
func (s *Service) AskDestruction(ctx context.Context, by Actor, process string, ids []string, reason, request string) (*Destruction, error) {
	if !s.mayPrivacy(ctx, by) {
		return nil, ErrForbidden
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return nil, invalid("say why")
	}
	d := &Destruction{ID: id.New(), Process: process, Reason: reason, Request: request, Status: "asked", AskedBy: by.ID, AskedAt: s.Now()}
	if process != "" {
		due, err := s.dueCases(ctx, by, process)
		if err != nil {
			return nil, err
		}
		d.Cases = due
	} else {
		for _, x := range ids {
			c, err := s.S.GetCase(ctx, x)
			if err != nil {
				return nil, err
			}
			switch {
			case c.Erased != nil:
				return nil, conflict("the data of %s was destroyed already", c.Number)
			case c.Hold != nil:
				return nil, conflict("%s must be kept: %s", c.Number, c.Hold.Reason)
			case c.Status != "completed" && c.Status != "cancelled":
				return nil, conflict("%s is still being worked on: close it first", c.Number)
			}
			d.Cases = append(d.Cases, DestroyCase{ID: c.ID, Number: c.Number, Process: c.ProcessKey, ClosedAt: c.UpdatedAt})
		}
	}
	if len(d.Cases) == 0 {
		return nil, invalid("there is no case to destroy")
	}
	if len(d.Cases) > destroyMost {
		return nil, invalid("at most %d cases in one list", destroyMost)
	}
	err := s.record(ctx, by, "destroy.ask", "destruction", d.ID, map[string]any{"cases": len(d.Cases), "process": process, "reason": reason},
		func(ctx context.Context) error { return s.S.PutDoc(ctx, "destruction", d.ID, d) })
	if err != nil {
		return nil, err
	}
	for _, u := range s.officers(ctx, "") {
		if u != by.ID {
			s.notify(ctx, u, "destruction", reason, "/admin/privacy?tab=keep")
		}
	}
	return s.shownDestruction(ctx, d), nil
}

// DecideDestruction destroys the cases of a list or refuses it. The one who
// made the list cannot approve it, whatever the organisation allows
// elsewhere: this cannot be undone.
func (s *Service) DecideDestruction(ctx context.Context, by Actor, key string, approve bool, answer string) (*Destruction, error) {
	if !s.mayPrivacy(ctx, by) {
		return nil, ErrForbidden
	}
	d := &Destruction{}
	answer = strings.TrimSpace(answer)
	open := func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "destruction "+key); err != nil {
			return err
		}
		*d = Destruction{}
		if err := s.S.GetDoc(ctx, "destruction", key, d); err != nil {
			return err
		}
		if d.Status != "asked" && !(d.Status == "running" && approve) {
			return conflict("this list was decided already")
		}
		return nil
	}
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := open(ctx); err != nil {
			return err
		}
		if approve && d.AskedBy == by.ID {
			return errors.Join(ErrForbidden, errors.New("somebody else has to approve the list you made"))
		}
		if !approve && answer == "" && d.AskedBy != by.ID {
			return invalid("say why the list is refused")
		}
		if d.Status == "asked" {
			now := s.Now()
			d.DecidedBy, d.DecidedAt, d.Answer = by.ID, &now, answer
			d.Status = map[bool]string{true: "running", false: "refused"}[approve]
			if err := s.audit(ctx, by, map[bool]string{true: "destroy.approve", false: "destroy.refuse"}[approve], "destruction", key, map[string]any{"cases": len(d.Cases), "answer": answer}); err != nil {
				return err
			}
		}
		return s.S.PutDoc(ctx, "destruction", key, d)
	})
	if err != nil || !approve {
		return s.shownDestruction(ctx, d), err
	}
	// each case on its own: one that cannot be destroyed does not hold up the
	// rest, and a list that was interrupted goes on where it stopped
	failed := false
	for i := range d.Cases {
		x := &d.Cases[i]
		if x.State != "" && x.State != "failed" {
			continue
		}
		n, state, err := s.eraseCase(ctx, by, x.ID, x.ClosedAt, store.Erasure{By: by.ID, AskedBy: d.AskedBy, Reason: d.Reason, Request: d.ID})
		if err != nil {
			slog.ErrorContext(ctx, "destroying a case failed", "case", x.ID, "err", err)
			state, failed = "failed", true
		}
		x.State, x.Files = state, n
		if i%20 == 19 {
			_ = s.S.PutDoc(ctx, "destruction", key, d)
		}
	}
	if !failed {
		d.Status = "done"
	}
	err = s.record(ctx, by, "destroy.done", "destruction", key, map[string]any{"cases": len(d.Cases), "failed": failed},
		func(ctx context.Context) error { return s.S.PutDoc(ctx, "destruction", key, d) })
	return s.shownDestruction(ctx, d), err
}

// eraseCase removes the data of one case everywhere. What stays: its number,
// type, dates and who worked on it, and an audit trail whose personal values
// nobody can read any more, because their key is gone.
func (s *Service) eraseCase(ctx context.Context, by Actor, caseID string, seen time.Time, e store.Erasure) (files int, state string, err error) {
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "destroy "+caseID); err != nil {
			return err
		}
		c, err := s.S.GetCase(ctx, caseID)
		if err != nil {
			return err
		}
		switch {
		case c.Erased != nil:
			state = "done"
			return nil
		case c.Hold != nil:
			state = "held"
			return nil
		case c.Status != "completed" && c.Status != "cancelled" || c.UpdatedAt.After(seen):
			state = "changed" // worked on since the list was made
			return nil
		}
		if files, err = s.destroyFiles(ctx, by, c.ID, nil, e.Reason); err != nil {
			return err
		}
		e.At, e.Files = s.Now(), files
		c.Title, c.Erased, c.Labels = "", &e, nil
		for i := range c.Reopened {
			c.Reopened[i].Reason = ""
		}
		if c.Instance != nil {
			c.Instance.Vars, c.Instance.Error = map[string]any{}, ""
			for _, t := range c.Instance.Tokens {
				t.Locals = nil
			}
		}
		if err := s.S.RewriteCase(ctx, c); err != nil {
			return err
		}
		if err := s.S.EraseCopies(ctx, c.ID); err != nil {
			return err
		}
		if err := s.eraseLetters(ctx, c.ID); err != nil {
			return err
		}
		if err := s.forgetKept(ctx, c.ID); err != nil {
			return err
		}
		put, err := docs[withheld](ctx, s, "withheld", c.ID+"|")
		if err != nil {
			return err
		}
		for _, w := range put {
			if err := s.S.DeleteDoc(ctx, "withheld", c.ID+"|"+w.Purpose); err != nil {
				return err
			}
		}
		if err := s.S.DeleteDoc(ctx, "casekey", c.ID); err != nil {
			return err
		}
		state = "done"
		return s.auditCase(ctx, by, "case.erase", c, map[string]any{"files": files, "reason": e.Reason, "list": e.Request})
	})
	return files, state, err
}

// destroyFiles removes the content, name and text of files of a case for
// good; ids nil = all of them.
func (s *Service) destroyFiles(ctx context.Context, by Actor, caseID string, ids []string, reason string) (int, error) {
	fs, err := s.files()
	if err != nil {
		return 0, err
	}
	all, err := fs.ListFiles(ctx, caseID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range all {
		if ids != nil && !contains(ids, f.ID) && !contains(ids, f.Doc) {
			continue
		}
		if err := s.dropBlob(ctx, fs, f); err != nil && !errors.Is(err, store.ErrNotFound) {
			return n, err
		}
		now := s.Now()
		f.Name, f.Text, f.Key, f.Size, f.SHA256 = "", "", "", 0, ""
		if !f.Deleted {
			f.Deleted, f.DeletedBy, f.DeletedAt, f.DeleteReason = true, by.ID, &now, reason
		}
		if err := fs.PutFile(ctx, f); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
