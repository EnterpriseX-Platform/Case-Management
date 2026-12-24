package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// Personal data: why it is kept (register of purposes), what people were told
// (privacy notices and who confirmed them), what they agreed to (consents),
// and what a person can see and ask about themselves.

// ---- register of purposes

// Purpose is one reason personal data is used.
type Purpose struct {
	ID         string     `json:"id,omitempty"`
	Key        string     `json:"key"`
	Name       store.Text `json:"name"`
	Text       store.Text `json:"text"`                 // what a person reads when asked, or in the notice
	Basis      string     `json:"basis"`                // consent | contract | legal | public | vital | legitimate | archive
	Law        string     `json:"law,omitempty"`        // the act or article behind the basis
	Recipients string     `json:"recipients,omitempty"` // who else receives it
	Abroad     string     `json:"abroad,omitempty"`     // countries it goes to, and the safeguard
	Keep       string     `json:"keep,omitempty"`       // how long, in words
	OnWithdraw string     `json:"onWithdraw,omitempty"` // consent only: hide | erase | ask
	No         int        `json:"no"`                   // goes up when Name, Text or Basis changes
	Off        bool       `json:"off,omitempty"`        // not used for new forms any more
	By         string     `json:"by,omitempty"`
	At         time.Time  `json:"at"`
}

var purposeBases = []string{"consent", "contract", "legal", "public", "vital", "legitimate", "archive"}

// mayPrivacy: administrators, and the data protection officer of any app.
func (s *Service) mayPrivacy(ctx context.Context, by Actor) bool {
	if by.Has(RoleAdmin) {
		return true
	}
	for _, la := range s.liveApps(ctx) {
		if by.duty(la.app, "dpo") {
			return true
		}
	}
	return false
}

func docs[T any](ctx context.Context, s *Service, kind, prefix string) ([]*T, error) {
	raws, err := s.S.ListDocs(ctx, kind, prefix)
	out := make([]*T, 0, len(raws))
	for _, r := range raws {
		v := new(T)
		if err := json.Unmarshal(r, v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, err
}

func (s *Service) Purposes(ctx context.Context) ([]*Purpose, error) {
	return docs[Purpose](ctx, s, "purpose", "")
}

func (s *Service) SavePurpose(ctx context.Context, by Actor, p Purpose) (*Purpose, error) {
	if !s.mayPrivacy(ctx, by) {
		return nil, ErrForbidden
	}
	p.Key = strings.TrimSpace(p.Key)
	switch {
	case !keyRe.MatchString(p.Key):
		return nil, invalid("the key may hold small letters, digits and -")
	case strings.TrimSpace(p.Name.String()) == "":
		return nil, invalid("the purpose needs a name")
	case !contains(purposeBases, p.Basis):
		return nil, invalid("choose the legal basis")
	case p.Basis == "consent" && !contains([]string{"hide", "erase", "ask"}, p.OnWithdraw):
		return nil, invalid("say what happens when the consent is taken back")
	case p.Basis == "consent" && strings.TrimSpace(p.Text.String()) == "":
		return nil, invalid("write what the person agrees to")
	}
	if p.Basis != "consent" {
		p.OnWithdraw = ""
	}
	var old Purpose
	err := s.S.GetDoc(ctx, "purpose", p.Key, &old)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	p.No = max(old.No, 1)
	if old.No > 0 && (old.Name != p.Name || old.Text != p.Text || old.Basis != p.Basis) {
		p.No++
	}
	p.ID, p.By, p.At = "", by.ID, s.Now()
	err = s.record(ctx, by, "purpose.save", "purpose", p.Key, map[string]any{"name": p.Name.String(), "basis": p.Basis, "no": p.No, "was": old.Basis, "off": p.Off},
		func(ctx context.Context) error { return s.S.PutDoc(ctx, "purpose", p.Key, p) })
	s.flushIDs(ctx, store.KindPurpose)
	p.ID = s.ID(ctx, store.KindPurpose, p.Key)
	return &p, err
}

func (s *Service) purpose(ctx context.Context, key string) (*Purpose, error) {
	p := &Purpose{}
	if err := s.S.GetDoc(ctx, "purpose", key, p); err != nil {
		return nil, err
	}
	return p, nil
}

// ---- privacy notices

// NoticeText is one wording of a notice, kept for good so it can be shown
// what somebody confirmed.
type NoticeText struct {
	Sum    string          `json:"sum"`
	App    string          `json:"app,omitempty"` // "" = of the organisation
	Rel    int             `json:"rel,omitempty"` // first release with it
	Notice store.AppNotice `json:"notice"`
	Since  time.Time       `json:"since"`
}

// NoticeAck says a person was shown a wording and confirmed it.
type NoticeAck struct {
	App  string    `json:"app,omitempty"`
	User string    `json:"user"`
	Sum  string    `json:"sum"`
	Lang string    `json:"lang"`
	At   time.Time `json:"at"`
	IP   string    `json:"ip,omitempty"`
}

// NoticeNow is the notice in force where the person is.
type NoticeNow struct {
	*NoticeText
	Acked *time.Time `json:"acked,omitempty"`
}

func noticeSum(n store.AppNotice) string {
	b, _ := json.Marshal(n)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

func appOr(app string) string { return firstNonEmpty(app, "-") } // keys need a name for "no app"

// OrgNotice is the notice of the organisation, for everything outside apps.
func (s *Service) OrgNotice(ctx context.Context) (*store.AppNotice, error) {
	n := &store.AppNotice{}
	if err := s.S.GetDoc(ctx, "orgnotice", "now", n); errors.Is(err, store.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return n, nil
}

func (s *Service) SaveOrgNotice(ctx context.Context, by Actor, n store.AppNotice) error {
	if !s.mayPrivacy(ctx, by) {
		return ErrForbidden
	}
	if n.URL != "" && !safeLink(n.URL) {
		return invalid("the address of the notice must begin with https:// or /")
	}
	return s.record(ctx, by, "notice.save", "notice", "", map[string]any{"sum": noticeSum(n)}, func(ctx context.Context) error {
		if strings.TrimSpace(n.Body.String()) == "" && n.URL == "" {
			return s.S.DeleteDoc(ctx, "orgnotice", "now")
		}
		return s.S.PutDoc(ctx, "orgnotice", "now", n)
	})
}

func (s *Service) noticeNow(ctx context.Context) (*NoticeText, error) {
	key := engine.AppOf(ctx)
	t := &NoticeText{App: key, Since: s.Now()}
	if key != "" {
		la := s.appContent(ctx)
		if la == nil || la.content.Notice == nil {
			return nil, nil
		}
		t.Notice, t.Rel = *la.content.Notice, la.app.Live
	} else {
		n, err := s.OrgNotice(ctx)
		if err != nil || n == nil {
			return nil, err
		}
		t.Notice = *n
	}
	t.Sum = noticeSum(t.Notice)
	return t, nil
}

// Notice gives the notice in force and whether the person confirmed it.
func (s *Service) Notice(ctx context.Context, by Actor) (*NoticeNow, error) {
	t, err := s.noticeNow(ctx)
	if err != nil || t == nil {
		return nil, err
	}
	out := &NoticeNow{NoticeText: t}
	var a NoticeAck
	err = s.S.GetDoc(ctx, "noticeack", by.ID+"|"+appOr(t.App)+"|"+t.Sum, &a)
	if err == nil {
		out.Acked = &a.At
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return out, nil
}

// AckNotice records that the person was shown the notice sum and confirmed it.
func (s *Service) AckNotice(ctx context.Context, by Actor, sum, lang string) (*NoticeNow, error) {
	t, err := s.noticeNow(ctx)
	if err != nil {
		return nil, err
	}
	if t == nil || t.Sum != sum {
		return nil, conflict("the notice was changed: read the new one")
	}
	a := NoticeAck{App: t.App, User: by.ID, Sum: sum, Lang: lang, At: s.Now(), IP: originOf(ctx)}
	err = s.record(ctx, by, "notice.ack", "notice", t.App, map[string]any{"sum": sum, "lang": lang}, func(ctx context.Context) error {
		var was NoticeText
		if err := s.S.GetDoc(ctx, "noticetext", appOr(t.App)+"|"+sum, &was); errors.Is(err, store.ErrNotFound) {
			if err := s.S.PutDoc(ctx, "noticetext", appOr(t.App)+"|"+sum, t); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		return s.S.PutDoc(ctx, "noticeack", by.ID+"|"+appOr(t.App)+"|"+sum, a)
	})
	return &NoticeNow{NoticeText: t, Acked: &a.At}, err
}

// ---- consents

// Consent is a person's answer about one purpose in one case, now. It belongs
// to the case: whoever fills in forms for several people answers for each.
type Consent struct {
	User    string    `json:"user"`
	App     string    `json:"app,omitempty"`
	Purpose string    `json:"purpose"`
	Given   bool      `json:"given"`
	At      time.Time `json:"at"`
	No      int       `json:"no"`   // wording of the purpose
	Text    string    `json:"text"` // exactly what was shown
	Lang    string    `json:"lang"`
	Channel string    `json:"channel"`        // form | my-data | paper
	Case    string    `json:"case,omitempty"` // where it was asked
	IP      string    `json:"ip,omitempty"`
}

func consentKey(user, app, purpose, caseID string) string {
	return user + "|" + appOr(app) + "|" + purpose + "|" + caseID
}

// putConsent keeps the answer as the present one and in the history.
func (s *Service) putConsent(ctx context.Context, c Consent) error {
	if err := s.S.PutDoc(ctx, "consentlog", consentKey(c.User, c.App, c.Purpose, c.Case)+"|"+c.At.UTC().Format("20060102T150405.000000")+"|"+id.New(), c); err != nil {
		return err
	}
	return s.S.PutDoc(ctx, "consent", consentKey(c.User, c.App, c.Purpose, c.Case), c)
}

// formConsents records the answers to the consent questions of a form. The
// person who is asked is the one who fills the form in.
func (s *Service) formConsents(ctx context.Context, by Actor, c *store.Case, f *store.Form, data map[string]any) error {
	if f == nil {
		return nil
	}
	for _, fd := range fields(f) {
		if fd["type"] != "consent" {
			continue
		}
		key, _ := fd["key"].(string)
		v, asked := data[key].(bool)
		if !asked {
			continue
		}
		pk, _ := fd["purpose"].(string)
		p, err := s.purpose(ctx, pk)
		if err != nil {
			return invalid("the purpose %q of the consent is not in the register", pk)
		}
		lang := firstNonEmpty(langOf(ctx), "th")
		x := Consent{User: by.ID, App: c.App, Purpose: pk, Given: v, At: s.Now(), No: p.No, Text: p.Text.In(lang), Lang: lang, Channel: "form", Case: c.ID, IP: originOf(ctx)}
		var was Consent
		if err := s.S.GetDoc(ctx, "consent", consentKey(x.User, x.App, pk, c.ID), &was); err == nil && was.Given == v && was.No == p.No {
			continue
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err := s.putConsent(ctx, x); err != nil {
			return err
		}
		if err := s.addAudit(ctx, &store.Audit{At: x.At, Actor: by.ID, Action: map[bool]string{true: "consent.give", false: "consent.refuse"}[v], Entity: "consent", Ref: pk, App: c.App,
			IP: x.IP, Data: map[string]any{"case": c.ID, "no": p.No}}); err != nil {
			return err
		}
		if was.Given != v && !was.At.IsZero() { // another answer than earlier in this case
			if err := s.applyConsent(ctx, by, c.App, p, v, []*store.Case{c}); err != nil {
				return err
			}
		}
	}
	return nil
}

type langKey struct{}

// WithLang remembers the language the person reads.
func WithLang(ctx context.Context, l string) context.Context {
	return context.WithValue(ctx, langKey{}, l)
}
func langOf(ctx context.Context) string { l, _ := ctx.Value(langKey{}).(string); return l }

// SetConsent is a person's own change of mind in "my data". Taking a consent
// back does what the purpose says: the values are put away, erased, or a
// person decides.
func (s *Service) SetConsent(ctx context.Context, by Actor, app, purposeKey string, given bool) (*Consent, error) {
	if by.Outside {
		return s.OutsideConsent(ctx, by, app, purposeKey, given)
	}
	p, err := s.purpose(ctx, purposeKey)
	if err != nil {
		return nil, err
	}
	if p.Basis != "consent" {
		return nil, invalid("this use does not rest on consent")
	}
	lang := firstNonEmpty(langOf(ctx), "th")
	x := Consent{User: by.ID, App: app, Purpose: p.Key, Given: given, At: s.Now(), No: p.No, Text: p.Text.In(lang), Lang: lang, Channel: "my-data", IP: originOf(ctx)}
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		was, err := docs[Consent](ctx, s, "consent", consentKey(by.ID, app, p.Key, ""))
		if err != nil {
			return err
		}
		if len(was) == 0 {
			return store.ErrNotFound // one can only change what one was asked
		}
		var cs []*store.Case
		for _, w := range was {
			if w.Given == given {
				continue
			}
			x.Case = w.Case
			if err := s.putConsent(ctx, x); err != nil {
				return err
			}
			if c, err := s.S.GetCase(ctx, w.Case); err == nil {
				cs = append(cs, c)
			} else if !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
		if len(cs) == 0 {
			x = *was[0]
			return nil
		}
		if err := s.addAudit(ctx, &store.Audit{At: x.At, Actor: by.ID, Action: map[bool]string{true: "consent.give", false: "consent.withdraw"}[given], Entity: "consent", Ref: p.Key, App: app,
			IP: x.IP, Data: map[string]any{"no": p.No, "then": p.OnWithdraw, "cases": len(cs)}}); err != nil {
			return err
		}
		return s.applyConsent(ctx, by, app, p, given, cs)
	})
	return &x, err
}

// purposeFields are the fields of a case type kept for one purpose.
func (s *Service) purposeFields(ctx context.Context, versionID, purpose string) []string {
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil || v.Model == nil {
		return nil
	}
	var out []string
	for _, f := range v.Model.Data {
		if f.Purpose == purpose {
			out = append(out, f.Key)
		}
	}
	return out
}

func (s *Service) applyConsent(ctx context.Context, by Actor, app string, p *Purpose, given bool, cs []*store.Case) error {
	var decide []string
	for _, c := range cs {
		if c.Erased != nil || c.Instance == nil {
			continue
		}
		if given {
			if err := s.bringBack(ctx, by, app, c, p.Key); err != nil {
				return err
			}
			continue
		}
		keys := s.purposeFields(ctx, c.VersionID, p.Key)
		if len(keys) == 0 {
			continue
		}
		vals := map[string]any{}
		for _, k := range keys {
			if v, ok := c.Instance.Vars[k]; ok && v != nil {
				vals[k] = v
			}
			maps.Copy(vals, inRoundsOf(c.Instance.Vars, k))
		}
		if p.OnWithdraw == "ask" || c.Hold != nil && p.OnWithdraw == "erase" {
			if len(vals) > 0 {
				decide = append(decide, c.Number)
			}
			continue
		}
		if err := s.putAway(ctx, by, c, p, keys, vals); err != nil {
			return err
		}
	}
	if len(decide) > 0 {
		for _, u := range s.officers(ctx, app) {
			s.notify(ctx, u, "consent-withdrawn", p.Name.String()+": "+strings.Join(decide[:min(len(decide), 5)], ", "), "/admin/privacy?tab=requests")
		}
		return s.S.PutDoc(ctx, "withdrawal", id.New(), map[string]any{"user": by.ID, "app": app, "purpose": p.Key, "cases": decide, "at": s.Now(), "state": "open"})
	}
	return nil
}

// withheld is, encrypted, what was put away of a case for one purpose.
type withheld struct {
	Purpose string `json:"purpose"`
	Box     string `json:"box"`
}

type putAside struct {
	Values  map[string]any        `json:"values"`
	Letters map[string]letterAway `json:"letters,omitempty"`
}

// with is both; what was put away last wins.
func (a putAside) with(b putAside) putAside {
	if len(a.Values)+len(a.Letters) == 0 {
		return b
	}
	out := putAside{map[string]any{}, map[string]letterAway{}}
	for _, x := range []putAside{a, b} {
		maps.Copy(out.Values, x.Values)
		for id, l := range x.Letters {
			out.Letters[id] = out.Letters[id].with(l)
		}
	}
	return out
}

// withheldOf opens what was put away of a case for a purpose; empty: nothing.
func (s *Service) withheldOf(ctx context.Context, caseID, purpose string) (out putAside, err error) {
	var x withheld
	if err := s.S.GetDoc(ctx, "withheld", caseID+"|"+purpose, &x); errors.Is(err, store.ErrNotFound) {
		return out, nil
	} else if err != nil {
		return out, err
	}
	key, err := s.caseKey(ctx, caseID, false)
	if err != nil {
		return out, err
	}
	box, err := base64.RawStdEncoding.DecodeString(x.Box)
	if err != nil {
		return out, err
	}
	b, err := unlock(key, box, []byte("withheld "+caseID+" "+purpose))
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

func (s *Service) withhold(ctx context.Context, caseID, purpose string, x putAside) error {
	key, err := s.caseKey(ctx, caseID, true)
	if err != nil {
		return err
	}
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	box, err := lock(key, b, []byte("withheld "+caseID+" "+purpose))
	if err != nil {
		return err
	}
	return s.S.PutDoc(ctx, "withheld", caseID+"|"+purpose, withheld{purpose, base64.RawStdEncoding.EncodeToString(box)})
}

// putAway takes the values out of the case's data, so no list, search, chart
// or export has them any more. "hide" keeps them encrypted beside the case
// until the consent is given again; "erase" does not keep them. Letters and
// copies are asked for all fields of the purpose (keys): they may say what the
// case does not say any more.
func (s *Service) putAway(ctx context.Context, by Actor, c *store.Case, p *Purpose, keys []string, vals map[string]any) error {
	names := []string{}
	for k := range vals {
		f, row := atRound(c.Instance.Vars, k)
		if delete(row, f); !contains(names, f) {
			names = append(names, f)
		}
	}
	slices.Sort(names)
	letters, nos, err := s.stripLetters(ctx, c, keys)
	if err != nil {
		return err
	}
	if err := s.S.StripWork(ctx, c.ID, keys); err != nil {
		return err
	}
	if err := s.stripKept(ctx, c.ID, keys); err != nil {
		return err
	}
	if p.OnWithdraw != "hide" {
		if err := s.S.DeleteDoc(ctx, "withheld", c.ID+"|"+p.Key); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	if len(vals)+len(nos) == 0 {
		return nil
	}
	if p.OnWithdraw == "hide" {
		// something may still wait there for a table that is away itself
		was, err := s.withheldOf(ctx, c.ID, p.Key)
		if err != nil {
			return err
		}
		if err := s.withhold(ctx, c.ID, p.Key, was.with(putAside{vals, letters})); err != nil {
			return err
		}
	} else {
		var ids []string
		for _, v := range vals {
			ids = append(ids, fileRefs(map[string]any{"x": v})...)
		}
		if _, err := s.destroyFiles(ctx, by, c.ID, ids, "consent taken back"); err != nil {
			return err
		}
	}
	if err := s.noteLabels(ctx, c); err != nil {
		return err
	}
	if err := s.S.RewriteCase(ctx, c); err != nil {
		return err
	}
	s.markStale(ctx, c.ID)
	return s.auditCase(ctx, by, "consent.applied", c, withLetters(map[string]any{"purpose": p.Key, "then": p.OnWithdraw, "fields": names}, nos))
}

// bringBack gives a case and its letters back what was put away for a purpose.
// Consents can lie over each other: one over a table of rounds, another over a
// question in it. What comes back stays without what another one of the person
// still forbids, and a column that waited for its table comes back with it.
func (s *Service) bringBack(ctx context.Context, by Actor, app string, c *store.Case, purpose string) error {
	table, err := s.unhide(ctx, by, c, purpose)
	if err != nil || !table {
		return err
	}
	said, err := docs[Consent](ctx, s, "consent", by.ID+"|"+appOr(app)+"|")
	if err != nil {
		return err
	}
	for _, x := range said {
		if x.Case != c.ID || x.Purpose == purpose {
			continue
		}
		if x.Given {
			if _, err := s.unhide(ctx, by, c, x.Purpose); err != nil {
				return err
			}
			continue
		}
		p, err := s.purpose(ctx, x.Purpose)
		if err != nil {
			return err
		}
		if err := s.applyConsent(ctx, by, app, p, false, []*store.Case{c}); err != nil {
			return err
		}
	}
	return nil
}

// unhide does it for one purpose. table: a table of rounds came back.
func (s *Service) unhide(ctx context.Context, by Actor, c *store.Case, purpose string) (table bool, err error) {
	was, err := s.withheldOf(ctx, c.ID, purpose)
	if err != nil || len(was.Values)+len(was.Letters) == 0 {
		return false, err
	}
	nos, wait, err := s.refillLetters(ctx, c.ID, was.Letters)
	if err != nil {
		return false, err
	}
	left := putAside{Values: map[string]any{}, Letters: wait}
	for k, v := range was.Values {
		f, row := atRound(c.Instance.Vars, k)
		if row == nil {
			left.Values[k] = v
		} else if row[f] == nil { // filled in again meanwhile: the newer value stays
			row[f] = v
		}
		table = table || strings.HasSuffix(k, roundsField(""))
	}
	for _, a := range was.Letters {
		for k := range a.Tables {
			table = table || strings.HasSuffix(k, roundsField(""))
		}
	}
	if len(left.Values)+len(left.Letters) > 0 { // its table is away for another reason
		err = s.withhold(ctx, c.ID, purpose, left)
	} else {
		err = s.S.DeleteDoc(ctx, "withheld", c.ID+"|"+purpose)
	}
	if err != nil || len(nos) == 0 && len(left.Values) == len(was.Values) {
		return false, err // nothing came back
	}
	if err := s.noteLabels(ctx, c); err != nil {
		return false, err
	}
	if err := s.S.RewriteCase(ctx, c); err != nil {
		return false, err
	}
	s.markStale(ctx, c.ID)
	return table, s.auditCase(ctx, by, "consent.restored", c, withLetters(map[string]any{"purpose": purpose}, nos))
}

// officers are the data protection officers of an app, else its owners, else
// the administrators.
func (s *Service) officers(ctx context.Context, app string) []string {
	var out []string
	if la := s.liveApps(ctx)[app]; la != nil {
		for _, d := range []string{"dpo", "owner"} {
			for _, t := range la.app.Team {
				if t.Duty == d && !contains(out, t.User) {
					out = append(out, t.User)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	us, _ := s.S.ListUsers(ctx)
	for _, u := range us {
		if u.Works(s.Now()) && s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}).Has(RoleAdmin) {
			out = append(out, u.ID)
		}
	}
	return out
}

// ---- my data

// MyData is what a person can see about themselves.
type MyData struct {
	Person   map[string]any `json:"person"`
	Notices  []MyNotice     `json:"notices"`
	Consents []MyConsent    `json:"consents"`
	Cases    []MyCase       `json:"cases"`
	SignIns  int            `json:"signIns"` // entries of the sign-in log about the person
}

type MyNotice struct {
	App   string     `json:"app,omitempty"`
	Title store.Text `json:"title"`
	Sum   string     `json:"sum"`
	At    time.Time  `json:"at"`
}

type MyConsent struct {
	Consent
	Name  store.Text `json:"name"`
	Then  string     `json:"then"`
	Newer bool       `json:"newer,omitempty"` // the wording changed since
	Asked int        `json:"asked"`           // in how many cases
	Yes   int        `json:"yes"`             // agreed to in how many
}

type MyCase struct {
	ID        string     `json:"id"`
	Number    string     `json:"number"`
	Title     string     `json:"title"`
	App       string     `json:"app,omitempty"`
	Type      string     `json:"type"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"createdAt"`
	Erased    *time.Time `json:"erased,omitempty"`
	Data      []MyField  `json:"data,omitempty"` // only in the copy one takes away
}

type MyField struct {
	Label string `json:"label"`
	Value any    `json:"value"`
}

// MyData collects it; full also takes the values of the person's cases.
func (s *Service) MyData(ctx context.Context, by Actor, full bool) (*MyData, error) {
	if by.Outside {
		return s.outsideData(ctx, by, full)
	}
	out := &MyData{Person: map[string]any{"id": by.ID, "name": by.Name}, Notices: []MyNotice{}, Consents: []MyConsent{}, Cases: []MyCase{}}
	if u, err := s.S.GetUser(ctx, by.ID); err == nil {
		out.Person = map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "organization": u.Organization, "attributes": u.Attributes}
	}
	acks, err := docs[NoticeAck](ctx, s, "noticeack", by.ID+"|")
	if err != nil {
		return nil, err
	}
	for _, a := range acks {
		var t NoticeText
		if err := s.S.GetDoc(ctx, "noticetext", appOr(a.App)+"|"+a.Sum, &t); err != nil {
			return nil, err
		}
		out.Notices = append(out.Notices, MyNotice{App: a.App, Title: t.Notice.Title, Sum: a.Sum, At: a.At})
	}
	cons, err := docs[Consent](ctx, s, "consent", by.ID+"|")
	if err != nil {
		return nil, err
	}
	at := map[string]int{} // one line for each use, whatever the number of cases
	for _, c := range cons {
		x := MyConsent{Consent: *c, Asked: 1}
		if c.Given {
			x.Yes = 1
		}
		if i, ok := at[c.App+"|"+c.Purpose]; ok {
			o := &out.Consents[i]
			n, y := o.Asked+1, o.Yes+x.Yes
			if c.Given == o.Given && c.At.After(o.At) || c.Given && !o.Given {
				x.Name, x.Then, x.Newer = o.Name, o.Then, false
				if p, err := s.purpose(ctx, c.Purpose); err == nil {
					x.Newer = p.No != c.No
				}
				*o = x
			}
			o.Asked, o.Yes = n, y
			continue
		}
		at[c.App+"|"+c.Purpose] = len(out.Consents)
		if p, err := s.purpose(ctx, c.Purpose); err == nil {
			x.Name, x.Then, x.Newer = p.Name, p.OnWithdraw, p.No != c.No
		}
		out.Consents = append(out.Consents, x)
	}
	names := s.processNames(ctx)
	cs, err := s.S.CasesOfPerson(ctx, by.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		if c.Test {
			continue
		}
		m := MyCase{ID: c.ID, Number: c.Number, Title: c.Title, App: c.App, Type: firstNonEmpty(names[c.ProcessKey], c.ProcessKey), Status: c.Status, CreatedAt: c.CreatedAt}
		if c.Erased != nil {
			m.Erased = &c.Erased.At
		} else if full && c.Instance != nil {
			vars, fv := s.redactVars(ctx, by, c, c.Instance.Vars, "", false)
			if v, err := s.S.GetVersion(ctx, c.VersionID); err == nil {
				for _, f := range s.CaseFields(ctx, v) {
					if x, ok := vars[f.Key]; ok && x != nil && !fv.Hidden[f.Key] {
						m.Data = append(m.Data, MyField{f.Label, x})
					}
				}
			}
		}
		out.Cases = append(out.Cases, m)
	}
	if es, err := s.S.ListSignIns(ctx, store.SignInFilter{User: by.ID, From: s.Now().AddDate(-1, 0, 0)}); err == nil {
		out.SignIns = len(es)
	}
	if full {
		return out, s.audit(ctx, by, "mydata.export", "user", by.ID, nil)
	}
	return out, nil
}

// ---- record of processing activities (ROPA), from the apps as they run

func (s *Service) ROPA(ctx context.Context, by Actor, xlsx bool) ([][]any, []string, *File, error) {
	if !s.mayPrivacy(ctx, by) && !by.Has(RoleAuditor) {
		return nil, nil, nil, ErrForbidden
	}
	ps, err := s.Purposes(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	pm := map[string]*Purpose{}
	for _, p := range ps {
		pm[p.Key] = p
	}
	kept, err := s.retentions(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	names := s.processNames(ctx)
	cols := []string{"App", "Activity", "Purpose", "Legal basis", "Law", "Personal data", "Sensitive data", "Data subjects", "Recipients", "Sent abroad", "Kept for", "Who can open it", "Protection"}
	rows := [][]any{}
	// versions are all those new cases can run on: an app may choose by rules
	add := func(appName string, process string, versions []store.AppPart, roles []string) {
		by := map[string][2][]string{}
		for _, a := range versions {
			v, err := s.S.GetVersion(ctx, a.VersionID)
			if err != nil || v.Model == nil {
				continue
			}
			for _, f := range v.Model.Data {
				if f.Personal == "" {
					continue
				}
				x := by[f.Purpose]
				i := 0
				if f.Personal == "sensitive" {
					i = 1
				}
				if n := firstNonEmpty(f.Label, f.Key); !contains(x[i], n) {
					x[i] = append(x[i], n)
				}
				by[f.Purpose] = x
			}
		}
		for pk, x := range by {
			p := pm[pk]
			if p == nil {
				p = &Purpose{Name: store.Text{Th: "(not named)"}}
			}
			keep := p.Keep
			if r := kept[process]; r != nil {
				keep = fmt.Sprintf("%d years after closing", r.Years)
			}
			prot := "rights by role; opening is recorded; personal values encrypted in the audit trail"
			if filesEncrypted() {
				prot += "; files encrypted"
			}
			rows = append(rows, []any{appName, firstNonEmpty(names[process], process), p.Name.String(), p.Basis, p.Law, strings.Join(x[0], ", "), strings.Join(x[1], ", "),
				"people who open the case", p.Recipients, p.Abroad, keep, strings.Join(roles, ", "), prot})
		}
	}
	for _, la := range s.liveApps(ctx) {
		if la.content == nil {
			continue
		}
		var roles []string
		for _, r := range la.content.Roles {
			roles = append(roles, firstNonEmpty(r.Name.String(), r.Key))
		}
		for _, p := range la.content.Parts {
			add(la.content.Name.String(), p.Process, p.Each(), roles)
		}
	}
	pds, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, p := range pds {
		if v, err := s.ResolveVersion(ctx, p.Key, 0); err == nil {
			add("-", p.Key, []store.AppPart{{VersionID: v.ID}}, nil)
		}
	}
	slices.SortFunc(rows, func(a, b []any) int { return strings.Compare(fmt.Sprint(a...), fmt.Sprint(b...)) })
	if !xlsx {
		return rows, cols, nil, nil
	}
	if err := s.audit(ctx, by, "export.ropa", "export", "ropa", map[string]any{"rows": len(rows)}); err != nil {
		return nil, nil, nil, err
	}
	b, err := report.XLSX(report.Table{Title: "Record of processing activities", Columns: cols, Rows: rows})
	if err != nil {
		return nil, nil, nil, err
	}
	return rows, cols, &File{Name: fileName("ropa", "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}
