package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// Computer traffic data: who used the service, from where and when. It stands
// apart from the audit trail (which says what somebody did) because another
// law asks for it, for another time and for other readers. The use of some
// seconds is written together, as one link of a chain.

const (
	trafficKinds = 20_000 // different uses kept in memory of one organisation until the next write
	trafficBatch = 5_000  // the most in one link of the chain
	trafficDays  = 90     // the least the law asks for
	trafficMost  = 730    // the longest an officer may ask for
)

type trafficKey struct {
	user, ip, method, path, app, agent string
	status                             int
}

type trafficNotes struct {
	mu sync.Mutex
	by map[string]map[trafficKey]*store.TrafficUse // organisation -> uses
}

var trafficMethods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true}

// plainText is what callers sent, short and without control characters: the
// database cannot search in text that holds a zero byte.
func plainText(x string, most int) string {
	if len(x) > most {
		x = x[:most]
	}
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == utf8.RuneError {
			return '?'
		}
		return r
	}, x)
}

// NoteTraffic counts one call. It is written with the next FlushTraffic.
func (s *Service) NoteTraffic(ctx context.Context, u store.TrafficUse) {
	u.User, u.IP, u.App = plainText(u.User, 200), plainText(u.IP, 64), plainText(u.App, 60)
	u.Path, u.Agent = plainText(u.Path, 300), plainText(u.Agent, 200)
	if !trafficMethods[u.Method] {
		u.Method = "OTHER"
	}
	u.Count, u.Last = 1, u.At
	s.traffic.add(s.tenantOf(ctx), &u)
}

// add counts a use together with others like it.
func (n *trafficNotes) add(tenant string, u *store.TrafficUse) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.by == nil {
		n.by = map[string]map[trafficKey]*store.TrafficUse{}
	}
	l := n.by[tenant]
	if l == nil {
		l = map[trafficKey]*store.TrafficUse{}
		n.by[tenant] = l
	}
	key := func() trafficKey { return trafficKey{u.User, u.IP, u.Method, u.Path, u.App, u.Agent, u.Status} }
	k := key()
	if l[k] == nil && len(l) >= trafficKinds { // a flood: who and from where stays, every address does not
		u.Path, u.Agent, u.App = "*", "", ""
		if k = key(); l[k] == nil && len(l) >= 2*trafficKinds { // from everywhere: only how much
			u.User, u.IP, u.Method, u.Status = "", "*", "*", 0
			k = key()
		}
	}
	x := l[k]
	if x == nil {
		l[k] = u
		return
	}
	x.Count += u.Count
	if u.At.Before(x.At) {
		x.At = u.At
	}
	if u.Last.After(x.Last) {
		x.Last = u.Last
	}
}

// FlushTraffic writes what was counted for one organisation.
func (s *Service) FlushTraffic(ctx context.Context) (int, error) {
	t := s.tenantOf(ctx)
	s.traffic.mu.Lock()
	l := s.traffic.by[t]
	delete(s.traffic.by, t)
	s.traffic.mu.Unlock()
	uses := make([]*store.TrafficUse, 0, len(l))
	for _, u := range l {
		uses = append(uses, u)
	}
	slices.SortFunc(uses, func(a, b *store.TrafficUse) int { return cmp.Or(a.At.Compare(b.At), strings.Compare(a.Path, b.Path)) })
	for len(uses) > 0 {
		n := min(len(uses), trafficBatch)
		if err := s.writeTraffic(ctx, uses[:n]); err != nil {
			for _, u := range uses { // kept for the next try
				s.traffic.add(t, u)
			}
			return 0, err
		}
		uses = uses[n:]
	}
	return 0, nil
}

// FlushAllTraffic writes what was counted for every organisation, also one
// that was turned off since.
func (s *Service) FlushAllTraffic(ctx context.Context) error {
	s.traffic.mu.Lock()
	ts := slices.Collect(maps.Keys(s.traffic.by))
	s.traffic.mu.Unlock()
	errs := []error{s.FlushPages(ctx)}
	for _, t := range ts {
		_, err := s.FlushTraffic(store.WithTenant(ctx, firstNonEmpty(t, s.HomeTenant())))
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (s *Service) writeTraffic(ctx context.Context, uses []*store.TrafficUse) error {
	data, err := json.Marshal(uses)
	if err != nil {
		return err
	}
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "traffic chain"); err != nil {
			return err
		}
		last, err := s.S.LastTraffic(ctx)
		if err != nil {
			return err
		}
		if last == nil {
			last = &store.TrafficBatch{}
		}
		b := &store.TrafficBatch{No: last.No + 1, From: uses[0].At.Truncate(time.Microsecond), To: uses[0].Last, Prev: last.Hash, Data: string(data)}
		for _, u := range uses {
			if u.Last.After(b.To) {
				b.To = u.Last
			}
		}
		b.To = b.To.Truncate(time.Microsecond)
		k := s.dataKeys()[0]
		b.KeyID, b.Hash = k.id, trafficHash(k, b)
		return s.S.AddTraffic(ctx, b)
	})
}

func trafficHash(k dataKey, b *store.TrafficBatch) string {
	return chainWith(k, b.Prev, fmt.Sprintf("traffic %d %d %d\n%s", b.No, b.From.UnixMicro(), b.To.UnixMicro(), b.Data))
}

// RunTrafficRetention removes what is older than the organisation keeps it.
func (s *Service) RunTrafficRetention(ctx context.Context) (int, error) {
	_, err := s.S.DropTraffic(ctx, s.Now().AddDate(0, 0, -s.trafficDays(ctx)))
	return 0, err
}

func (s *Service) trafficDays(ctx context.Context) int {
	return max(s.security(ctx).TrafficDays, trafficDays)
}

// TrafficPage is what was found, and how the log stands.
type TrafficPage struct {
	Items  []*store.TrafficUse `json:"items"`
	People map[string]string   `json:"people"`
	More   bool                `json:"more"`
	Days   int                 `json:"days"`
	Since  *time.Time          `json:"since,omitempty"` // the oldest kept
}

func (s *Service) SearchTraffic(ctx context.Context, by Actor, q store.TrafficQuery) (*TrafficPage, error) {
	p, err := s.trafficFound(ctx, by, q, 500)
	if err != nil {
		return nil, err
	}
	return p, s.audit(ctx, by, "traffic.search", "traffic", "", map[string]any{"from": q.From, "to": q.To, "user": q.User, "ip": q.IP})
}

func (s *Service) trafficFound(ctx context.Context, by Actor, q store.TrafficQuery, limit int) (*TrafficPage, error) {
	if _, all := s.auditApps(ctx, by); !all {
		return nil, ErrForbidden
	}
	if q.From.IsZero() || !q.From.Before(q.To) || q.To.Sub(q.From) > 32*24*time.Hour {
		return nil, invalid("choose a time of at most one month")
	}
	q.User, q.IP, q.Limit = strings.TrimSpace(q.User), strings.TrimSpace(q.IP), limit+1
	l, err := s.S.SearchTraffic(ctx, q)
	if err != nil {
		return nil, err
	}
	p := &TrafficPage{Items: l, More: len(l) > limit, Days: s.trafficDays(ctx)}
	if p.More {
		p.Items = l[:limit]
	}
	if p.Items == nil {
		p.Items = []*store.TrafficUse{}
	}
	ids := make([]string, 0, len(p.Items))
	for _, u := range p.Items {
		ids = append(ids, u.User)
	}
	p.People = s.People(ctx, ids...)
	if first, err := s.S.WalkTraffic(ctx, 0, 1); err == nil && len(first) == 1 {
		p.Since = &first[0].From
	}
	return p, nil
}

// ExportTraffic gives the log to an officer who may ask for it, as a workbook.
func (s *Service) ExportTraffic(ctx context.Context, by Actor, q store.TrafficQuery) (*File, error) {
	p, err := s.trafficFound(ctx, by, q, maxAuditRows)
	if err != nil {
		return nil, err
	}
	t := report.Table{Title: "Computer traffic data", Columns: []string{"First use", "Last use", "Times", "Account", "Person", "Address", "Method", "Path", "Result", "App", "Program"}}
	if p.More {
		t.Title += fmt.Sprintf(" (the newest %d entries)", len(p.Items))
	}
	for _, u := range p.Items {
		t.Rows = append(t.Rows, []any{u.At.Format("2006-01-02 15:04:05.000 -07:00"), u.Last.Format("2006-01-02 15:04:05.000 -07:00"), u.Count, u.User, p.People[u.User], u.IP, u.Method, u.Path, u.Status, u.App, u.Agent})
	}
	if err := s.audit(ctx, by, "export.traffic", "export", "traffic", map[string]any{"rows": len(t.Rows), "cut": p.More, "from": q.From, "to": q.To, "user": q.User, "ip": q.IP}); err != nil {
		return nil, err
	}
	b, err := report.XLSX(t)
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName("traffic", "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}

// TrafficCheck says whether the log is as it was written.
type TrafficCheck struct {
	At       time.Time      `json:"at"`
	Batches  int64          `json:"batches"`
	HeadNo   int64          `json:"headNo"`
	HeadHash string         `json:"headHash,omitempty"`
	HeadAt   time.Time      `json:"headAt,omitzero"`
	FirstNo  int64          `json:"firstNo,omitempty"`
	FirstAt  time.Time      `json:"firstAt,omitzero"`
	Problems []AuditProblem `json:"problems"`
}

func (s *Service) CheckTraffic(ctx context.Context, by Actor) (*TrafficCheck, error) {
	if _, all := s.auditApps(ctx, by); !all {
		return nil, ErrForbidden
	}
	if _, err := s.FlushTraffic(ctx); err != nil {
		return nil, err
	}
	keys := map[string]dataKey{}
	for _, k := range s.dataKeys() {
		keys[k.id] = k
	}
	r := &TrafficCheck{At: s.Now(), Problems: []AuditProblem{}}
	bad := func(kind string, no int64, at time.Time) {
		if len(r.Problems) < 100 {
			r.Problems = append(r.Problems, AuditProblem{Kind: kind, No: no, At: at})
		}
	}
	var last TrafficCheck // how it stood when it was whole the last time
	if err := s.S.GetDoc(ctx, "trafficcheck", "last", &last); err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	for {
		l, err := s.S.WalkTraffic(ctx, r.HeadNo, 200)
		if err != nil {
			return nil, err
		}
		for _, b := range l {
			k, known := keys[b.KeyID]
			switch {
			case !known:
				bad("key", b.No, b.From)
			case trafficHash(k, b) != b.Hash:
				bad("changed", b.No, b.From)
			}
			if r.Batches > 0 && (b.No != r.HeadNo+1 || b.Prev != r.HeadHash) { // the first one kept follows what was removed by age
				bad("missing", r.HeadNo+1, b.From)
			}
			if b.No == last.HeadNo && last.HeadHash != "" && b.Hash != last.HeadHash { // cut off, and written on since
				bad("link", b.No, last.At)
			}
			if r.Batches == 0 {
				r.FirstNo, r.FirstAt = b.No, b.To
			}
			r.HeadNo, r.HeadHash, r.HeadAt = b.No, b.Hash, b.To
			r.Batches++
		}
		if len(l) < 200 {
			break
		}
	}
	// neither end can be cut off without a trace
	kept := func(at time.Time) bool { return at.After(s.Now().AddDate(0, 0, -trafficDays)) }
	switch {
	case last.HeadNo > r.HeadNo:
		bad("link", r.HeadNo+1, last.At)
	case last.HeadNo < r.FirstNo && kept(last.HeadAt), last.FirstNo > 0 && last.FirstNo < r.FirstNo && kept(last.FirstAt):
		bad("link", r.FirstNo, last.At)
	}
	return r, s.record(ctx, by, "traffic.check", "traffic", "", map[string]any{"batches": r.Batches, "problems": len(r.Problems), "headNo": r.HeadNo}, func(ctx context.Context) error {
		if len(r.Problems) > 0 { // the next check still compares with the log as it was whole
			return nil
		}
		return s.S.PutDoc(ctx, "trafficcheck", "last", r)
	})
}
