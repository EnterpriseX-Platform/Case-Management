package app

// What became of the e-mails of an organisation, for its administrators; and
// the test mode, in which all of them go to one address. The mail server
// itself belongs to whoever runs the platform.

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const mailLogDays = 90 // how long it is kept

// MailLine is one e-mail in the log. What it said is not kept: some hold
// codes, and the log is no second place for the data of cases.
type MailLine struct {
	ID       string     `json:"id"`
	At       time.Time  `json:"at"`
	To       string     `json:"to"`
	Went     string     `json:"went,omitempty"` // the test address it went to instead
	Subject  string     `json:"subject"`
	Status   string     `json:"status"` // sent | none (no mail server: thrown away) | waiting | failed
	Attempts int        `json:"attempts,omitempty"`
	Next     *time.Time `json:"next,omitempty"`
	Error    string     `json:"error,omitempty"`
	Case     string     `json:"case,omitempty"` // goes with it when the case is destroyed
}

type MailLogPage struct {
	Ready   bool       `json:"ready"` // a mail server is set
	Days    int        `json:"days"`
	Waiting int        `json:"waiting"`
	Failed  int        `json:"failed"`
	List    []MailLine `json:"list"`
}

const dayFormat = "2006-01-02"

func mailKey(at time.Time, id string) string {
	return at.UTC().Format("2006-01-02T15:04:05.000") + "|" + id
}

var reCaseLink = regexp.MustCompile(`/(cases|work)/([A-Za-z0-9-]+)`)

// mailCase is the case an e-mail is about, by the link it holds.
func (s *Service) mailCase(ctx context.Context, m *store.OutboxMsg) string {
	x := reCaseLink.FindStringSubmatch(m.Body)
	if x == nil {
		return ""
	}
	if x[1] == "work" {
		w, err := s.S.GetWork(ctx, x[2])
		if err != nil {
			return ""
		}
		return w.CaseID
	}
	return x[2]
}

// logMail writes down that an e-mail left, or was thrown away.
func (s *Service) logMail(ctx context.Context, m *store.OutboxMsg, went string, err error) error {
	now := s.Now()
	x := MailLine{ID: m.ID, At: now, To: m.To, Subject: cut(m.Subject, 300), Status: "sent", Attempts: m.Attempts + 1, Case: s.mailCase(ctx, m)}
	if went != m.To {
		x.Went = went
	}
	if errors.Is(err, errNoMailer) {
		x.Status, x.Went, x.Attempts = "none", "", 0
	}
	if err := s.S.PutDoc(ctx, "maillog", mailKey(now, m.ID), x); err != nil {
		return err
	}
	// once a day what is too old goes, a month back in case a day was missed
	if ok, _ := s.seen.first("maillog|"+s.tenantOf(ctx), now, 24*time.Hour); ok {
		for d := mailLogDays + 1; d <= mailLogDays+31; d++ {
			if err := s.dropMail(ctx, now.UTC().AddDate(0, 0, -d).Format(dayFormat), nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) dropMail(ctx context.Context, prefix string, which func(*MailLine) bool) error {
	ls, err := docs[MailLine](ctx, s, "maillog", prefix)
	if err != nil {
		return err
	}
	for _, x := range ls {
		if which == nil || which(x) {
			if err := s.S.DeleteDoc(ctx, "maillog", mailKey(x.At, x.ID)); err != nil {
				return err
			}
		}
	}
	return nil
}

// MailLog lists what waits, what failed and what was sent, the newest first.
func (s *Service) MailLog(ctx context.Context, by Actor, status string) (*MailLogPage, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	const most = 300
	out := &MailLogPage{Ready: MailReady(), Days: mailLogDays, List: []MailLine{}}
	ms, err := s.S.ListOutbox(ctx, "email", "", 1000)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		x := MailLine{ID: m.ID, At: m.CreatedAt, To: m.To, Subject: m.Subject, Attempts: m.Attempts, Error: m.LastError}
		if m.Status == "failed" {
			x.Status = "failed"
			out.Failed++
		} else {
			next := m.NextRunAt
			x.Status, x.Next = "waiting", &next
			out.Waiting++
		}
		if status == "" || status == x.Status {
			out.List = append(out.List, x)
		}
	}
	if status != "waiting" && status != "failed" {
		for d := 0; d <= mailLogDays && len(out.List) < most; d++ {
			ls, err := docs[MailLine](ctx, s, "maillog", s.Now().UTC().AddDate(0, 0, -d).Format(dayFormat))
			if err != nil {
				return nil, err
			}
			for _, x := range ls {
				if status == "" || status == x.Status {
					out.List = append(out.List, *x)
				}
			}
		}
	}
	slices.SortFunc(out.List, func(a, b MailLine) int { return b.At.Compare(a.At) })
	if len(out.List) > most {
		out.List = out.List[:most]
	}
	return out, nil
}

// testMail turns an e-mail to the address of the test mode. Codes and links
// that prove who somebody is still go to that person: an administrator must
// not get into the account of somebody else this way.
func (s *Service) testMail(ctx context.Context, m *store.OutboxMsg) (to, subject, body string) {
	to = s.mailSettings(ctx).TestTo
	if to == "" || m.Personal {
		return m.To, m.Subject, m.Body
	}
	return to, "[ทดสอบ / Test] " + m.Subject, "โหมดทดสอบ: อีเมลฉบับนี้ตั้งใจส่งถึง " + m.To + "\nTest mode: this e-mail was meant for " + m.To + "\n\n" + m.Body
}

func checkTestTo(x string) (string, error) {
	if x = strings.TrimSpace(x); x != "" && !bareAddress(x) {
		return "", invalid("the address for tests is not an e-mail address")
	}
	return x, nil
}
