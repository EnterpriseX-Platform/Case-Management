package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// The register of what people ask about their data (30 days to answer) and
// of breaches of personal data (72 hours to report).

// PrivacyMatter is one entry of the register.
type PrivacyMatter struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // access | copy | correct | erase | object | restrict | breach
	App  string `json:"app,omitempty"`
	// AppName is its name, for the register.
	AppName store.Text `json:"appName,omitzero"`
	User    string     `json:"user"` // the person it is about; for a breach who found it
	Text    string     `json:"text"`
	Cases   []string   `json:"cases,omitempty"` // ids, when it is about some cases only
	At      time.Time  `json:"at"`              // asked, or for a breach: became known
	DueAt   time.Time  `json:"dueAt"`
	State   string     `json:"state"` // open | done | refused
	// Steps say what was done about it, in order; they are never changed.
	Steps []MatterStep `json:"steps"`
	// breach only
	People   int        `json:"people,omitempty"`   // about how many people
	Risk     string     `json:"risk,omitempty"`     // none | some | high
	Reported *time.Time `json:"reported,omitempty"` // to the PDPC
	Told     *time.Time `json:"told,omitempty"`     // the people concerned
	Warned   bool       `json:"warned,omitempty"`
}

type MatterStep struct {
	At   time.Time `json:"at"`
	By   string    `json:"by"`
	Text string    `json:"text"`
	Open bool      `json:"open,omitempty"` // the person who asked can read it
}

var askKinds = []string{"access", "copy", "correct", "erase", "object", "restrict"}

// AskPrivacy records what a person asks about their own data.
func (s *Service) AskPrivacy(ctx context.Context, by Actor, kind, text string, cases []string) (*PrivacyMatter, error) {
	if !contains(askKinds, kind) {
		return nil, invalid("choose what you ask for")
	}
	if text = strings.TrimSpace(text); text == "" {
		return nil, invalid("say in a few words what you ask for")
	}
	m := &PrivacyMatter{ID: id.New(), Kind: kind, App: engine.AppOf(ctx), User: by.ID, Text: text, At: s.Now(), State: "open", Steps: []MatterStep{}}
	for _, x := range cases {
		c, err := s.S.GetCase(ctx, x)
		if err != nil || c.OpenedBy() != by.ID && !(by.Outside && s.S.GetDoc(ctx, "sitecase", siteCaseKey(by.ID, x), &siteCase{}) == nil) {
			return nil, invalid("one of the cases is not yours")
		}
		m.Cases = append(m.Cases, c.ID)
	}
	m.DueAt = m.At.AddDate(0, 0, 30)
	return m, s.newMatter(ctx, by, m)
}

func (s *Service) newMatter(ctx context.Context, by Actor, m *PrivacyMatter) error {
	err := s.record(ctx, by, "privacy.ask", "privacy", m.ID, map[string]any{"kind": m.Kind, "due": m.DueAt}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, "privacy", m.ID, m)
	})
	if err == nil {
		for _, u := range s.officers(ctx, m.App) {
			s.notify(ctx, u, "privacy-"+map[bool]string{true: "breach", false: "request"}[m.Kind == "breach"], cut(m.Text, 80), "/admin/privacy?tab=requests")
		}
	}
	return err
}

func cut(t string, n int) string {
	if r := []rune(t); len(r) > n {
		return string(r[:n]) + "…"
	}
	return t
}

// ReportBreach opens an entry about a breach; since is when it became known.
func (s *Service) ReportBreach(ctx context.Context, by Actor, text, risk string, people int, since time.Time) (*PrivacyMatter, error) {
	if text = strings.TrimSpace(text); text == "" {
		return nil, invalid("say what happened")
	}
	if risk != "" && !contains([]string{"none", "some", "high"}, risk) || people < 0 {
		return nil, invalid("choose the risk for the people concerned")
	}
	if since.IsZero() || since.After(s.Now()) {
		since = s.Now()
	}
	m := &PrivacyMatter{ID: id.New(), Kind: "breach", App: engine.AppOf(ctx), User: by.ID, Text: text, At: since, DueAt: since.Add(72 * time.Hour), State: "open", Risk: risk, People: people, Steps: []MatterStep{}}
	return m, s.newMatter(ctx, by, m)
}

func byDue(ms []*PrivacyMatter) {
	slices.SortFunc(ms, func(a, b *PrivacyMatter) int {
		if (a.State == "open") != (b.State == "open") {
			if a.State == "open" {
				return -1
			}
			return 1
		}
		if a.State == "open" {
			return a.DueAt.Compare(b.DueAt)
		}
		return b.At.Compare(a.At)
	})
}

// dutyIn says whether the person looks after privacy in an app ("" = all).
func (s *Service) dutyIn(ctx context.Context, by Actor, app string) bool {
	if by.Has(RoleAdmin) {
		return true
	}
	la := s.liveApps(ctx)[app]
	return app != "" && la != nil && by.duty(la.app, "dpo")
}

// PrivacyMatters lists the register for those who look after it.
func (s *Service) PrivacyMatters(ctx context.Context, by Actor) ([]*PrivacyMatter, error) {
	if !s.mayPrivacy(ctx, by) && !by.Has(RoleAuditor) {
		return nil, ErrForbidden
	}
	all, err := docs[PrivacyMatter](ctx, s, "privacy", "")
	out := []*PrivacyMatter{}
	for _, m := range all {
		if by.Has(RoleAuditor) || s.dutyIn(ctx, by, m.App) {
			out = append(out, m)
		}
	}
	keys := make([]string, len(out))
	for i, m := range out {
		keys[i] = m.App
	}
	names := s.appNames(ctx, keys...)
	for _, m := range out {
		m.AppName = names[m.App]
	}
	byDue(out)
	return out, err
}

// MyMatters are what the person asked, with the answers meant for them.
func (s *Service) MyMatters(ctx context.Context, by Actor) ([]*PrivacyMatter, error) {
	all, err := docs[PrivacyMatter](ctx, s, "privacy", "")
	out := []*PrivacyMatter{}
	for _, m := range all {
		if m.User != by.ID || m.Kind == "breach" {
			continue
		}
		m.Steps = slices.DeleteFunc(m.Steps, func(x MatterStep) bool { return !x.Open })
		out = append(out, m)
	}
	byDue(out)
	return out, err
}

// MatterChange is one step in an entry of the register.
type MatterChange struct {
	Text     string `json:"text"`
	Open     bool   `json:"open"`  // the person may read it
	State    string `json:"state"` // "" = stays open | done | refused
	Risk     string `json:"risk"`
	People   *int   `json:"people"`
	Reported bool   `json:"reported"`
	Told     bool   `json:"told"`
}

func (s *Service) ChangeMatter(ctx context.Context, by Actor, key string, in MatterChange) (*PrivacyMatter, error) {
	m := &PrivacyMatter{}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return nil, invalid("say what was done")
	}
	if !contains([]string{"", "done", "refused"}, in.State) {
		return nil, invalid("unknown state")
	}
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "privacy "+key); err != nil {
			return err
		}
		if err := s.S.GetDoc(ctx, "privacy", key, m); err != nil {
			return err
		}
		if !s.dutyIn(ctx, by, m.App) {
			return ErrForbidden
		}
		if m.State != "open" {
			return conflict("this entry is closed")
		}
		now := s.Now()
		if m.Kind == "breach" {
			if in.Risk != "" {
				if !contains([]string{"none", "some", "high"}, in.Risk) {
					return invalid("choose the risk for the people concerned")
				}
				m.Risk = in.Risk
			}
			if in.People != nil && *in.People >= 0 {
				m.People = *in.People
			}
			if in.Reported && m.Reported == nil {
				m.Reported = &now
			}
			if in.Told && m.Told == nil {
				m.Told = &now
			}
			if in.State != "" {
				switch {
				case m.Risk == "":
					return invalid("say first how high the risk for the people concerned is")
				case m.Risk != "none" && m.Reported == nil:
					return invalid("a breach with a risk has to be reported to the PDPC before it is closed")
				case m.Risk == "high" && m.Told == nil:
					return invalid("the people concerned have to be told before it is closed")
				}
			}
		} else if in.State != "" {
			in.Open = true // the person always reads the answer
		}
		m.Steps = append(m.Steps, MatterStep{At: now, By: by.ID, Text: in.Text, Open: in.Open})
		if in.State != "" {
			m.State = in.State
		}
		if err := s.S.PutDoc(ctx, "privacy", key, m); err != nil {
			return err
		}
		return s.audit(ctx, by, "privacy.step", "privacy", key, map[string]any{"kind": m.Kind, "state": m.State, "reported": m.Reported != nil, "told": m.Told != nil})
	})
	if err == nil && in.Open && m.User != by.ID && m.Kind != "breach" {
		s.notify(ctx, m.User, "privacy-answer", cut(in.Text, 80), "/my-data")
	}
	return m, err
}

// RunPrivacy warns once when an open entry is about to be late, and clears
// what need not be kept any longer: old entries of the sign-in log.
func (s *Service) RunPrivacy(ctx context.Context) (int, error) {
	all, err := docs[PrivacyMatter](ctx, s, "privacy", "")
	if err != nil {
		return 0, err
	}
	for _, m := range all {
		early := 5 * 24 * time.Hour
		if m.Kind == "breach" {
			early = 24 * time.Hour
		}
		if m.State != "open" || m.Warned || m.Reported != nil || s.Now().Before(m.DueAt.Add(-early)) {
			continue
		}
		warn := false
		if err := s.S.Tx(ctx, func(ctx context.Context) error {
			if err := s.S.Lock(ctx, "privacy "+m.ID); err != nil {
				return err
			}
			var now PrivacyMatter
			if err := s.S.GetDoc(ctx, "privacy", m.ID, &now); err != nil {
				return err
			}
			if warn = !now.Warned && now.State == "open"; !warn {
				return nil
			}
			now.Warned = true
			return s.S.PutDoc(ctx, "privacy", m.ID, now)
		}); err != nil {
			return 0, err
		}
		if warn {
			for _, u := range s.officers(ctx, m.App) {
				s.notify(ctx, u, "privacy-late", cut(m.Text, 80), "/admin/privacy?tab=requests")
			}
		}
	}
	if err := s.pruneImports(ctx); err != nil {
		return 0, err
	}
	if err := s.prunePageUse(ctx); err != nil {
		return 0, err
	}
	_, err = s.S.PurgeSignIns(ctx, s.Now().AddDate(0, 0, -s.signInDays(ctx)))
	return 0, err
}

// signInDays is how long the sign-in log is kept; never under the 90 days
// the Computer Crime Act asks for.
func (s *Service) signInDays(ctx context.Context) int {
	st, err := s.S.GetSettings(ctx)
	if err != nil || st.Security == nil || st.Security.SignInDays == 0 {
		return 365
	}
	return max(st.Security.SignInDays, 90)
}

// checkForm is everything a sent form has to pass.
func (s *Service) checkForm(ctx context.Context, versionID string, f *store.Form, data, held map[string]any, shown []string) error {
	if err := validateForm(f, data, held, shown); err != nil {
		return err
	}
	if err := s.checkDates(ctx, f, data, held, shown); err != nil {
		return err
	}
	if err := s.checkFiles(ctx, f, data, held); err != nil {
		return err
	}
	if err := s.checkFormLists(ctx, f, data, held); err != nil {
		return err
	}
	return s.checkConsents(ctx, versionID, f, data)
}

// checkConsents refuses values that rest on a consent the same form says no
// to: what was not agreed to is not kept.
func (s *Service) checkConsents(ctx context.Context, versionID string, f *store.Form, data map[string]any) error {
	for _, fd := range fields(f) {
		if fd["type"] != "consent" {
			continue
		}
		key, _ := fd["key"].(string)
		if yes, _ := data[key].(bool); yes {
			continue
		}
		pk, _ := fd["purpose"].(string)
		for _, k := range s.purposeFields(ctx, versionID, pk) {
			if k == key || emptyValue(data[k]) {
				continue
			}
			label := k
			for _, x := range fields(f) {
				if x["key"] == k {
					label = fmt.Sprint(x["label"])
				}
			}
			return invalid("%s: leave it empty, or agree to its use", label)
		}
	}
	return nil
}
