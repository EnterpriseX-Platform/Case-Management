package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

type originKey struct{}

// WithOrigin remembers the address a request came from, for the audit trail.
func WithOrigin(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, originKey{}, ip)
}

func originOf(ctx context.Context) string { ip, _ := ctx.Value(originKey{}).(string); return ip }

// audit writes one entry of the audit trail. An action whose entry cannot be
// written must not take effect: call it inside the transaction of the change
// and give its error back.
func (s *Service) audit(ctx context.Context, by Actor, action, entity, ref string, data map[string]any) error {
	if entity == "case" {
		if c, err := s.S.GetCase(ctx, ref); err == nil {
			return s.auditCase(ctx, by, action, c, data)
		}
	}
	return s.addAudit(ctx, &store.Audit{At: s.Now(), Actor: by.ID, Action: action, Entity: entity, Ref: ref, App: engine.AppOf(ctx), IP: originOf(ctx), Data: data})
}

// auditCase writes an entry about a case, which may be too new to be stored
// yet. It belongs to the case's app, wherever the case is worked on.
func (s *Service) auditCase(ctx context.Context, by Actor, action string, c *store.Case, data map[string]any) error {
	always := []string{"title"}
	if strings.HasPrefix(action, "file.") {
		always = append(always, "name")
	}
	if strings.HasPrefix(action, "extra.") {
		always = append(always, "name", "ask", "reply", "reason", "answers")
	}
	if action == "case.reopen" {
		always = append(always, "reason")
	}
	data, err := s.sealPersonal(ctx, c, data, always...)
	if err != nil {
		return fmt.Errorf("the audit trail cannot be written: %w", err)
	}
	return s.addAudit(ctx, &store.Audit{At: s.Now(), Actor: by.ID, Action: action, Entity: "case", Ref: c.ID, App: c.App, IP: originOf(ctx), Data: data})
}

func (s *Service) addAudit(ctx context.Context, a *store.Audit) error {
	if la := s.liveApps(ctx)[a.App]; a.App != "" && la != nil {
		a.Rel = la.app.Live
	}
	if err := s.S.AddAudit(ctx, a); err != nil {
		return fmt.Errorf("the audit trail cannot be written: %w", err)
	}
	return nil
}

// ---- what is looked at, and what is refused

// often remembers what was written down a moment ago, so opening a page again
// does not fill the trail.
type often struct {
	mu sync.Mutex
	m  map[string]time.Time
}

// first reports whether key was not seen within d; undo forgets it again.
func (o *often) first(key string, now time.Time, d time.Duration) (ok bool, undo func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if t, had := o.m[key]; had && now.Sub(t) < d {
		return false, func() {}
	}
	if o.m == nil || len(o.m) > 50_000 {
		o.m = map[string]time.Time{}
	}
	o.m[key] = now
	return true, func() { o.mu.Lock(); delete(o.m, key); o.mu.Unlock() }
}

// had says whether key was seen within d, and remembers nothing.
func (o *often) had(key string, now time.Time, d time.Duration) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	t, had := o.m[key]
	return had && now.Sub(t) < d
}

// Viewed records that somebody opened a case. Opening it again within ten
// minutes is the same visit. What cannot be recorded is not shown.
func (s *Service) Viewed(ctx context.Context, by Actor, c *store.Case) error {
	ok, undo := s.seen.first(strings.Join([]string{s.tenantOf(ctx), "view", by.ID, c.ID}, "|"), s.Now(), 10*time.Minute)
	if !ok {
		return nil
	}
	err := s.addAudit(ctx, &store.Audit{At: s.Now(), Actor: by.ID, Action: "case.view", Entity: "case", Ref: c.ID, App: c.App, IP: originOf(ctx)})
	if err != nil {
		undo()
	}
	return err
}

// Refused records something a person tried and may not do.
func (s *Service) Refused(ctx context.Context, by Actor, what, path string) {
	if ok, _ := s.seen.first(strings.Join([]string{s.tenantOf(ctx), "no", by.ID, what, path}, "|"), s.Now(), time.Minute); !ok {
		return
	}
	if err := s.addAudit(ctx, &store.Audit{At: s.Now(), Actor: by.ID, Action: "denied", Entity: "request", Ref: path, App: engine.AppOf(ctx),
		IP: originOf(ctx), Denied: true, Data: map[string]any{"request": what}}); err != nil {
		slog.ErrorContext(ctx, "a refused request could not be recorded", "err", err)
	}
}

// ---- searching

// AuditPage is one page of the trail.
type AuditPage struct {
	Items  []*store.Audit    `json:"items"`
	People map[string]string `json:"people"`
	Cases  map[string]string `json:"cases"`  // case id -> number
	Before int64             `json:"before"` // ask for the next page with this; 0 = no more
	Apps   []string          `json:"apps,omitempty"`
	// AppNames are the names of the apps in it, by their keys.
	AppNames map[string]store.Text `json:"appNames,omitempty"`
}

// auditApps are the apps whose trail a person may read; all = everything.
func (s *Service) auditApps(ctx context.Context, by Actor) (apps []string, all bool) {
	if by.Has(RoleAdmin) || by.Has(RoleAuditor) {
		return nil, true
	}
	for k, la := range s.liveApps(ctx) {
		if by.duty(la.app, "owner", "auditor", "dpo") {
			apps = append(apps, k)
		}
	}
	slices.Sort(apps)
	return apps, false
}

// caseByNumber lets a case be named by its number, as people know it.
func (s *Service) caseByNumber(ctx context.Context, q *store.AuditQuery) {
	if q.Ref == "" {
		return
	}
	if cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: strings.TrimSpace(q.Ref), Limit: 1}); err == nil && len(cs) == 1 {
		q.Ref = cs[0].ID
	}
}

// SearchAudit finds entries: the whole trail for administrators and auditors,
// the app's own for its owner, auditor and data protection officer.
func (s *Service) SearchAudit(ctx context.Context, by Actor, q store.AuditQuery) (*AuditPage, error) {
	apps, all := s.auditApps(ctx, by)
	if !all {
		switch {
		case len(apps) == 0, len(q.Apps) > 0 && !contains(apps, q.Apps[0]):
			return nil, ErrForbidden
		case len(q.Apps) == 0:
			q.Apps = apps
		}
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 100
	}
	q.Limit++
	s.caseByNumber(ctx, &q)
	as, err := s.S.SearchAudit(ctx, q)
	if err != nil {
		return nil, err
	}
	p := &AuditPage{Items: []*store.Audit{}, Cases: map[string]string{}, Apps: apps}
	if len(as) == q.Limit {
		as = as[:q.Limit-1]
		p.Before = as[len(as)-1].Seq
	}
	p.Items, p.Cases = s.auditShown(ctx, by, as)
	ids, keys := make([]string, 0, len(as)), slices.Clone(q.Apps)
	for _, a := range as {
		ids, keys = append(ids, a.Actor), append(keys, a.App)
	}
	p.People, p.AppNames = s.People(ctx, ids...), s.appNames(ctx, keys...)
	if p.Items == nil {
		p.Items = []*store.Audit{}
	}
	return p, nil
}

// auditShown removes what the reader may not see: personal values stay
// closed (the case shows them to those who may), and the fields hidden from
// the reader's roles are left out.
func (s *Service) auditShown(ctx context.Context, by Actor, as []*store.Audit) ([]*store.Audit, map[string]string) {
	cases, views := map[string]*store.Case{}, map[string]FieldView{}
	num := map[string]string{}
	out := make([]*store.Audit, 0, len(as))
	for _, a := range as {
		x := *a
		if x.Data[sealedKey] != nil {
			d := map[string]any{}
			for k, v := range x.Data {
				d[k] = v
			}
			d[sealedKey] = true
			x.Data = d
		}
		if x.Entity == "case" && len(x.Data) > 0 || x.Entity == "case" && num[x.Ref] == "" {
			c, ok := cases[x.Ref]
			if !ok {
				c, _ = s.S.GetCase(ctx, x.Ref)
				cases[x.Ref] = c
			}
			if c != nil {
				num[x.Ref] = c.Number
				fv, ok := views[x.Ref]
				if !ok {
					fv = s.fieldView(ctx, by, c)
					views[x.Ref] = fv
				}
				x = *RedactAudit([]*store.Audit{&x}, fv)[0]
			}
		}
		out = append(out, &x)
	}
	return out, num
}

// CaseAudit is the trail of one case for somebody who sees the case with fv.
func (s *Service) CaseAudit(ctx context.Context, by Actor, c *store.Case, fv FieldView, limit int) []*store.Audit {
	as := s.aboutKnown(ctx, by, c, s.caseTrail(ctx, c, fv, limit))
	for i, a := range as {
		as[i] = s.answerShown(ctx, by, c, a)
	}
	return as
}

// caseTrail is that with everything about the added tasks still closed.
func (s *Service) caseTrail(ctx context.Context, c *store.Case, fv FieldView, limit int) []*store.Audit {
	as, _ := s.S.ListAudit(ctx, c.ID, limit)
	for i, a := range as {
		as[i] = s.openPersonal(ctx, a)
	}
	return RedactAudit(as, fv)
}

const maxAuditRows = 50_000

// ExportAudit gives the entries found as a workbook; the export is an entry too.
func (s *Service) ExportAudit(ctx context.Context, by Actor, q store.AuditQuery) (*File, error) {
	t := report.Table{Title: "Audit trail", Columns: []string{"No.", "Time", "Person", "Account", "Action", "Kind", "Reference", "App", "Release", "Address", "Result", "Details"}}
	q.Before, q.Limit = 0, 200
	more := false
	for {
		p, err := s.SearchAudit(ctx, by, q)
		if err != nil {
			return nil, err
		}
		for _, a := range p.Items {
			res := "done"
			if a.Denied {
				res = "refused"
			}
			t.Rows = append(t.Rows, []any{a.Seq, a.At.Format("2006-01-02 15:04:05 -07:00"), p.People[a.Actor], a.Actor, a.Action, a.Entity,
				firstNonEmpty(p.Cases[a.Ref], a.Ref), firstNonEmpty(p.AppNames[a.App].In(langOf(ctx)), a.App), a.Rel, a.IP, res, detailText(a.Data)})
		}
		if q.Before = p.Before; q.Before == 0 {
			break
		}
		if len(t.Rows) >= maxAuditRows {
			more = true
			break
		}
	}
	if more {
		t.Title += fmt.Sprintf(" (the newest %d entries)", len(t.Rows))
	}
	if err := s.audit(ctx, by, "export.audit", "export", "audit", map[string]any{"rows": len(t.Rows), "cut": more, "actor": q.Actor, "action": q.Action, "apps": q.Apps,
		"from": q.From, "to": q.To, "ref": q.Ref}); err != nil {
		return nil, err
	}
	b, err := report.XLSX(t)
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName("audit", "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}

// detailText is an entry's data as one line of text.
func detailText(d map[string]any) string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(d)) {
		if k == sealedKey {
			out = append(out, "personal values: not shown")
			continue
		}
		b, _ := json.Marshal(d[k])
		if v := strings.Trim(string(b), `"`); v != "null" && v != "" {
			out = append(out, k+": "+v)
		}
	}
	t := strings.Join(out, "; ")
	if r := []rune(t); len(r) > 2000 {
		t = string(r[:2000]) + "…"
	}
	return t
}

// changed gives the values a change replaces, for the fields it really changes.
func changed(vars, data map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range data {
		if old, had := vars[k]; had && !reflect.DeepEqual(plain(old), plain(v)) {
			out[k] = old
		}
	}
	return out
}

// plain gives numbers and lists one form, however they were read.
func plain(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var x any
	_ = json.Unmarshal(b, &x)
	return x
}

// ---- the chain

// AuditProblem is one place where the chain does not hold.
type AuditProblem struct {
	Kind string    `json:"kind"` // changed | missing | link | unsealed | backdated | key
	No   int64     `json:"no,omitempty"`
	Seq  int64     `json:"seq,omitempty"`
	At   time.Time `json:"at,omitzero"`
}

// AuditCheck is the result of checking the whole trail.
type AuditCheck struct {
	At       time.Time      `json:"at"`
	By       string         `json:"by,omitempty"`
	Sealed   int64          `json:"sealed"`
	Waiting  int            `json:"waiting"` // written a moment ago, not sealed yet
	Head     string         `json:"head"`    // the last hash: keep it elsewhere to prove nothing was cut off
	HeadNo   int64          `json:"headNo"`
	HeadAt   time.Time      `json:"headAt,omitzero"`
	Problems []AuditProblem `json:"problems"`
	More     bool           `json:"more,omitempty"` // more problems than listed
}

func (s *Service) chainHash(prev string, e string) (id, hash string) {
	k := s.dataKeys()[0]
	return k.id, chainWith(k, prev, e)
}

func chainWith(k dataKey, prev, entry string) string {
	m := hmac.New(sha256.New, k.use("audit chain"))
	m.Write([]byte(prev))
	m.Write([]byte{'\n'})
	m.Write([]byte(entry))
	return hex.EncodeToString(m.Sum(nil))
}

// SealAudit adds the entries written since the last run to the chain.
func (s *Service) SealAudit(ctx context.Context) (int, error) {
	const batch = 2000
	n := 0
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "audit chain"); err != nil { // a check by hand may run beside the job
			return err
		}
		rows, err := s.S.UnsealedAudit(ctx, false, batch)
		if err != nil || len(rows) == 0 {
			return err
		}
		last, err := s.S.LastSeal(ctx)
		if err != nil {
			return err
		}
		if last == nil {
			last = &store.AuditSeal{}
		}
		prev, no, now := last.Hash, last.No, s.Now()
		out := make([]store.AuditSeal, len(rows))
		for i, r := range rows {
			no++
			x := store.AuditSeal{No: no, Seq: r.Seq, At: now}
			x.KeyID, x.Hash = s.chainHash(prev, r.Text)
			prev, out[i] = x.Hash, x
		}
		n = len(rows)
		return s.S.AddSeals(ctx, out)
	})
	if n < batch {
		return 0, err // caught up: wait for the next run
	}
	return n, err
}

// VerifyAudit walks the whole chain and compares every entry with it.
func (s *Service) VerifyAudit(ctx context.Context) (*AuditCheck, error) {
	const batch, most = 5000, 100
	r := &AuditCheck{At: s.Now(), Problems: []AuditProblem{}}
	bad := func(p AuditProblem) {
		if len(r.Problems) < most {
			r.Problems = append(r.Problems, p)
		} else {
			r.More = true
		}
	}
	keys := map[string]dataKey{}
	for _, k := range s.dataKeys() {
		keys[k.id] = k
	}
	prev, no, newest := "", int64(0), time.Time{}
	for {
		ss, err := s.S.WalkSeals(ctx, no, batch)
		if err != nil {
			return nil, err
		}
		for _, x := range ss {
			if x.No != no+1 {
				bad(AuditProblem{Kind: "link", No: no + 1, At: x.At})
			}
			k, known := keys[x.KeyID]
			switch {
			case x.Entry == nil:
				bad(AuditProblem{Kind: "missing", No: x.No, Seq: x.Seq, At: x.At})
			case !known:
				bad(AuditProblem{Kind: "key", No: x.No, Seq: x.Seq, At: x.At})
			case !hmac.Equal([]byte(chainWith(k, prev, *x.Entry)), []byte(x.Hash)):
				bad(AuditProblem{Kind: "changed", No: x.No, Seq: x.Seq, At: x.At})
			case newest.Sub(x.Written) > time.Hour: // entries follow time; one far behind was slipped in
				bad(AuditProblem{Kind: "backdated", No: x.No, Seq: x.Seq, At: x.At})
			}
			if x.Written.After(newest) {
				newest = x.Written
			}
			prev, no = x.Hash, x.No // go on from what is written, so one fault is told once
			r.Sealed, r.Head, r.HeadNo, r.HeadAt = r.Sealed+1, x.Hash, x.No, x.At
		}
		if len(ss) < batch {
			break
		}
	}
	// the head noted at the last check must still be there: a cut-off end shows here
	var was AuditCheck
	if err := s.S.GetDoc(ctx, "auditcheck", "last", &was); err == nil && was.HeadNo > 0 {
		at, err := s.S.WalkSeals(ctx, was.HeadNo-1, 1)
		if err != nil {
			return nil, err
		}
		if len(at) == 0 || at[0].No != was.HeadNo || at[0].Hash != was.Head {
			bad(AuditProblem{Kind: "link", No: was.HeadNo, At: was.HeadAt})
		}
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	left, err := s.S.UnsealedAudit(ctx, true, most)
	if err != nil {
		return nil, err
	}
	for _, x := range left {
		// far behind the end: it was slipped in where the sealing no longer looks
		if last := r.HeadNo; last > 0 && x.Seq < s.sealFloor(ctx) {
			bad(AuditProblem{Kind: "unsealed", Seq: x.Seq})
		} else {
			r.Waiting++
		}
	}
	return r, nil
}

func (s *Service) sealFloor(ctx context.Context) int64 {
	if l, err := s.S.LastSeal(ctx); err == nil && l != nil {
		return l.Seq - 100_000
	}
	return 0
}

// CheckAudit verifies the trail for a person and keeps the result.
func (s *Service) CheckAudit(ctx context.Context, by Actor) (*AuditCheck, error) {
	if _, all := s.auditApps(ctx, by); !all {
		return nil, ErrForbidden
	}
	if _, err := s.SealAudit(ctx); err != nil {
		return nil, err
	}
	r, err := s.VerifyAudit(ctx)
	if err != nil {
		return nil, err
	}
	r.By = by.ID
	return r, s.keepCheck(ctx, by, r)
}

func (s *Service) keepCheck(ctx context.Context, by Actor, r *AuditCheck) error {
	return s.record(ctx, by, "audit.check", "audit", "", map[string]any{"sealed": r.Sealed, "problems": len(r.Problems), "head": r.Head, "headNo": r.HeadNo},
		func(ctx context.Context) error {
			if len(r.Problems) > 0 { // the good head stays the one to compare with
				return s.S.PutDoc(ctx, "auditcheck", "bad", r)
			}
			if err := s.S.DeleteDoc(ctx, "auditcheck", "bad"); err != nil {
				return err
			}
			return s.S.PutDoc(ctx, "auditcheck", "last", r)
		})
}

// LastAuditCheck is the newest result kept, or nil.
func (s *Service) LastAuditCheck(ctx context.Context, by Actor) (*AuditCheck, error) {
	if _, all := s.auditApps(ctx, by); !all {
		return nil, ErrForbidden
	}
	for _, k := range []string{"bad", "last"} {
		r := &AuditCheck{}
		if err := s.S.GetDoc(ctx, "auditcheck", k, r); err == nil {
			return r, nil
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	return nil, nil
}

// RunAuditCheck verifies the trail once a day and tells the administrators
// when something does not fit.
func (s *Service) RunAuditCheck(ctx context.Context) (int, error) {
	for _, k := range []string{"bad", "last"} {
		var was AuditCheck
		if err := s.S.GetDoc(ctx, "auditcheck", k, &was); err == nil && s.Now().Sub(was.At) < 24*time.Hour {
			return 0, nil
		}
	}
	r, err := s.VerifyAudit(ctx)
	if err != nil {
		return 0, err
	}
	if err := s.keepCheck(ctx, SystemActor("audit"), r); err != nil {
		return 0, err
	}
	slog.InfoContext(ctx, "audit trail checked", "tenant", s.tenantOf(ctx), "sealed", r.Sealed, "problems", len(r.Problems), "head", r.Head, "headNo", r.HeadNo)
	if len(r.Problems) > 0 {
		slog.ErrorContext(ctx, "the audit trail was changed", "tenant", s.tenantOf(ctx), "problems", len(r.Problems))
		us, _ := s.S.ListUsers(ctx)
		for _, u := range us {
			if a := s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}); u.Works(s.Now()) && (a.Has(RoleAdmin) || a.Has(RoleAuditor)) {
				s.notify(ctx, u.ID, "audit", fmt.Sprintf("The audit trail does not fit in %d places", len(r.Problems)), "/admin/audit")
			}
		}
	}
	return 0, nil
}
