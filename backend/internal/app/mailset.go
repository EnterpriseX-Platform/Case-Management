package app

import (
	"context"
	"errors"
	"net/mail"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Every organisation says who its e-mails come from and what they say. The
// mail server itself, and the domains it may send for, belong to whoever runs
// the platform: SMTP_* and SMTP_FROM_DOMAINS.

// MailSettings are kept per organisation.
type MailSettings struct {
	FromName string              `json:"fromName,omitempty"`
	From     string              `json:"from,omitempty"`    // only of a domain the platform allows
	ReplyTo  string              `json:"replyTo,omitempty"` // answers go there
	TestTo   string              `json:"testTo,omitempty"`  // test mode: everything goes here (maillog.go)
	Kinds    map[string]MailText `json:"kinds,omitempty"`   // what is not here is sent in the usual words
}

// MailText is what one kind of e-mail says.
type MailText struct {
	Off     bool       `json:"off,omitempty"`
	Subject store.Text `json:"subject,omitzero"`
	Body    store.Text `json:"body,omitzero"`
}

// MailKind describes one kind of e-mail on the settings page.
type MailKind struct {
	Key     string     `json:"key"`
	Name    string     `json:"name"`
	Public  bool       `json:"public,omitempty"` // goes to people outside, in the language they used
	Always  bool       `json:"always,omitempty"` // cannot be turned off
	Fields  []string   `json:"fields"`
	Subject store.Text `json:"subject"`
	Body    store.Text `json:"body"`
}

// MailPage is the settings with everything the page needs to edit them.
type MailPage struct {
	MailSettings
	List    []MailKind `json:"list"`
	Ready   bool       `json:"ready"`
	Sender  string     `json:"sender"`            // address used when From is empty
	Domains []string   `json:"domains,omitempty"` // From may be of these
	Org     string     `json:"org"`
}

func staffMail(key, name, th, en string, always bool) MailKind {
	return MailKind{Key: key, Name: name, Always: always, Fields: []string{"title", "link", "name", "org"},
		Subject: store.Text{Th: "{{title}}"}, Body: store.Text{Th: th + " / " + en + "\n\n{{link}}"}}
}

func visitorMail(key, name string, subject store.Text) MailKind {
	return MailKind{Key: "visitor." + key, Name: name, Public: true, Fields: []string{"number", "link", "org"}, Subject: subject,
		// the link leads to the account of who has one, else to the page that asks for the code
		Body: store.Text{Th: "ดูรายละเอียดและดำเนินการต่อที่ {{link}}\nใช้รหัสติดตามที่คุณได้รับ หรือเข้าสู่ระบบด้วยบัญชีของคุณ", En: "See it and go on at {{link}}\nUse the code you were given, or sign in to your account."}}
}

var mailKinds = []MailKind{
	staffMail("assigned", "Assigned to you", "มีงานถึงคุณ", "Work for you", false),
	staffMail("queue", "In your queue", "มีงานใหม่ในคิวของคุณ", "New work in your queue", false),
	staffMail("escalated", "Escalated", "งานใกล้หรือเลยกำหนด", "Work is due or late", false),
	staffMail("taken", "A colleague took it over", "มีผู้รับงานนี้ต่อจากคุณแล้ว", "A colleague took this work over", false),
	staffMail("extra.done", "A task you added is done", "งานที่คุณเพิ่มเสร็จแล้ว หรือขั้นตอนของคุณดำเนินการต่อได้", "A task you added is done, or your step can go on", false),
	staffMail("extra.back", "A task was taken back", "งานที่เพิ่มถูกเรียกคืน", "A task you had was taken back", false),
	staffMail("extra.nobody", "Nobody can do a task", "ขณะนี้ไม่มีผู้ที่ทำงานที่เพิ่มได้", "Nobody can do a task now", false),
	staffMail("round", "A round is about to close", "รอบเปิดรับใกล้ปิดแล้ว", "A round is about to close", false),
	staffMail("result", "How your request ended", "คำขอของคุณดำเนินการเสร็จแล้ว", "Your request is finished", false),
	staffMail("reopened", "Your request is open again", "คำขอของคุณถูกเปิดดำเนินการอีกครั้ง", "Your request is open again", false),
	staffMail("clock", "Cases were not opened in time", "มีเรื่องที่เปิดตามกำหนดเวลาไม่สำเร็จ", "Cases that should have been opened were not", false),
	staffMail("news-review", "News waits for your approval", "มีข่าวรอคุณอนุมัติ", "News waits for your approval", false),
	staffMail("news-returned", "News returned for changes", "ข่าวถูกส่งกลับให้แก้ไข", "News was returned for changes", false),
	staffMail("privacy-request", "A question about personal data", "มีคำขอเรื่องข้อมูลส่วนบุคคล", "A request about personal data", false),
	staffMail("privacy-answer", "Answer about your personal data", "มีคำตอบเรื่องข้อมูลส่วนบุคคลของคุณ", "There is an answer about your personal data", true),
	staffMail("privacy-late", "Soon late: personal data", "คำขอเรื่องข้อมูลส่วนบุคคลใกล้ครบกำหนด", "A personal data request is close to its time limit", true),
	staffMail("privacy-breach", "A breach of personal data", "มีการแจ้งเหตุละเมิดข้อมูลส่วนบุคคล", "A personal data breach was reported", true),
	staffMail("audit", "Audit trail", "ตรวจพบความผิดปกติในบันทึกการตรวจสอบ", "The audit trail does not fit", true),
	staffMail("other", "Every other message", "มีข้อความถึงคุณ", "A message for you", false),
	{Key: "visitor.receipt", Name: "Request received", Public: true, Always: true, Fields: []string{"number", "link", "code", "org"},
		Subject: store.Text{Th: "ได้รับคำขอของคุณแล้ว เลขที่ {{number}}", En: "We received your request {{number}}"},
		Body: store.Text{Th: "ติดตามเรื่องได้ที่ {{link}}\nรหัสติดตาม: {{code}}\nโปรดเก็บรหัสไว้เป็นความลับ ผู้ที่มีรหัสจะเห็นเรื่องนี้ได้",
			En: "Follow it at {{link}}\nYour code: {{code}}\nKeep the code to yourself: whoever has it can see the request."}},
	visitorMail("assigned", "Something more is needed", store.Text{Th: "ต้องการข้อมูลเพิ่มเติมสำหรับคำขอเลขที่ {{number}}", En: "We need something more for your request {{number}}"}),
	visitorMail("news", "News about the request", store.Text{Th: "มีความคืบหน้าในคำขอเลขที่ {{number}}", En: "There is news about your request {{number}}"}),
	visitorMail("case.completed", "Request finished", store.Text{Th: "ดำเนินการเสร็จแล้ว คำขอเลขที่ {{number}}", En: "Your request is finished: {{number}}"}),
	visitorMail("case.cancelled", "Request closed", store.Text{Th: "ยุติเรื่องแล้ว คำขอเลขที่ {{number}}", En: "Your request was closed: {{number}}"}),
	visitorMail("case.reopened", "Request opened again", store.Text{Th: "เปิดดำเนินการอีกครั้ง คำขอเลขที่ {{number}}", En: "Your request was opened again: {{number}}"}),
	visitorMail("privacy-answer", "Answer about your personal data", store.Text{Th: "มีคำตอบเรื่องข้อมูลส่วนบุคคลของคุณ คำขอเลขที่ {{number}}", En: "There is an answer about your personal data, request {{number}}"}),
}

func mailKind(key, other string) MailKind {
	i := slices.IndexFunc(mailKinds, func(k MailKind) bool { return k.Key == key })
	if i < 0 {
		i = slices.IndexFunc(mailKinds, func(k MailKind) bool { return k.Key == other })
	}
	return mailKinds[i]
}

func (s *Service) mailSettings(ctx context.Context) MailSettings {
	var m MailSettings
	_ = s.S.GetDoc(ctx, "mail", "settings", &m)
	return m
}

// mailWords makes the subject and the text of one kind of e-mail; ok is
// false when the organisation does not send this kind.
func (s *Service) mailWords(ctx context.Context, k MailKind, lang string, v map[string]string) (subject, body string, ok bool) {
	x := s.mailSettings(ctx).Kinds[k.Key]
	if x.Off && !k.Always {
		return "", "", false
	}
	v["org"] = s.orgName(ctx)
	return fillMail(pickText(x.Subject, k.Subject).In(lang), v), fillMail(pickText(x.Body, k.Body).In(lang), v), true
}

func pickText(own, usual store.Text) store.Text {
	return store.Text{Th: firstNonEmpty(own.Th, usual.Th), En: firstNonEmpty(own.En, usual.En)}
}

func fillMail(text string, v map[string]string) string {
	var ps []string
	for k, x := range v {
		ps = append(ps, "{{"+k+"}}", x)
	}
	return strings.NewReplacer(ps...).Replace(text) // once: what somebody typed is never filled in again
}

func smtpFrom() *mail.Address {
	a, err := mail.ParseAddress(firstNonEmpty(os.Getenv("SMTP_FROM"), "case-management@localhost"))
	if err != nil {
		return &mail.Address{Address: "case-management@localhost"}
	}
	return a
}

// mailDomains are the domains this organisation may send from. The list says
// whose each one is ("agency-b=agency-b.go.th"); one without a name belongs to
// the home organisation.
func (s *Service) mailDomains(ctx context.Context) []string {
	var out []string
	me := firstNonEmpty(s.tenantOf(ctx), s.HomeTenant())
	for _, x := range strings.Split(os.Getenv("SMTP_FROM_DOMAINS"), ",") {
		who, d, named := strings.Cut(x, "=")
		if !named {
			who, d = s.HomeTenant(), x
		}
		if d = strings.ToLower(strings.Trim(d, " @")); d != "" && strings.EqualFold(strings.TrimSpace(who), me) {
			out = append(out, d)
		}
	}
	return out
}

func (s *Service) mayMailFrom(ctx context.Context, address string) bool {
	_, d, _ := strings.Cut(address, "@")
	return slices.Contains(s.mailDomains(ctx), strings.ToLower(d))
}

// orgName is how an organisation calls itself in its e-mails.
func (s *Service) orgName(ctx context.Context) string {
	return firstNonEmpty(s.officeName(ctx), s.TenantName(ctx))
}

// signed puts the organisation's sender on a message.
func (s *Service) signed(ctx context.Context, m Mail) Mail {
	x, from := s.mailSettings(ctx), smtpFrom()
	if x.From != "" && s.mayMailFrom(ctx, x.From) { // the platform may have taken the domain away since
		from.Address = x.From
	}
	if n := firstNonEmpty(x.FromName, s.Theme(ctx).Product); n != "" {
		from.Name = n
	}
	m.From, m.ReplyTo = from, x.ReplyTo
	return m
}

func (s *Service) MailPage(ctx context.Context, by Actor) (*MailPage, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	return &MailPage{MailSettings: s.mailSettings(ctx), List: mailKinds, Ready: MailReady(), Sender: smtpFrom().Address, Domains: s.mailDomains(ctx), Org: s.orgName(ctx)}, nil
}

var reMailField = regexp.MustCompile(`\{\{[^{}]*\}\}`)

func bareAddress(x string) bool {
	a, err := mail.ParseAddress(x)
	return err == nil && a.Address == x && len(x) <= 254
}

// SaveMail sets the sender and the words of an organisation's e-mails.
func (s *Service) SaveMail(ctx context.Context, by Actor, in MailSettings) (*MailPage, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	in.FromName, in.From, in.ReplyTo = strings.TrimSpace(in.FromName), strings.TrimSpace(in.From), strings.TrimSpace(in.ReplyTo)
	if len(in.FromName) > 200 || strings.ContainsAny(in.FromName, "\r\n@<>") {
		return nil, invalid("the sender's name is too long or holds an address")
	}
	if in.From != "" && (!bareAddress(in.From) || !s.mayMailFrom(ctx, in.From)) {
		return nil, invalid("e-mail cannot be sent from this address: whoever runs the platform has to allow its domain first")
	}
	if in.ReplyTo != "" && !bareAddress(in.ReplyTo) {
		return nil, invalid("the address for answers is not an e-mail address")
	}
	var err error
	if in.TestTo, err = checkTestTo(in.TestTo); err != nil {
		return nil, err
	}
	changedKinds := []string{}
	for key, x := range in.Kinds {
		k := mailKind(key, "other")
		if k.Key != key {
			return nil, invalid("unknown kind of e-mail %q", key)
		}
		if x.Off && k.Always {
			return nil, invalid("%q is always sent", k.Name)
		}
		for _, l := range []string{x.Subject.Th, x.Subject.En, x.Body.Th, x.Body.En} {
			if len(l) > 12_000 {
				return nil, invalid("the text of %q is too long", k.Name)
			}
			for _, f := range reMailField.FindAllString(l, -1) {
				if !slices.Contains(k.Fields, strings.Trim(f, "{}")) {
					return nil, invalid("%s cannot be used in %q", f, k.Name)
				}
			}
		}
		if len(x.Subject.Th) > 600 || len(x.Subject.En) > 600 {
			return nil, invalid("the subject of %q is too long", k.Name)
		}
		for _, b := range []string{x.Body.Th, x.Body.En} {
			if key == "visitor.receipt" && b != "" && !(strings.Contains(b, "{{code}}") && strings.Contains(b, "{{link}}")) {
				return nil, invalid("the text of %q has to hold the code and the link: without them nobody can follow their request", k.Name)
			}
		}
		if x == (MailText{}) {
			delete(in.Kinds, key)
			continue
		}
		changedKinds = append(changedKinds, key)
	}
	slices.Sort(changedKinds)
	data := map[string]any{"fromName": in.FromName, "from": in.From, "replyTo": in.ReplyTo, "testTo": in.TestTo, "own": changedKinds}
	if err := s.record(ctx, by, "mail.save", "settings", "mail", data, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, "mail", "settings", in)
	}); err != nil {
		return nil, err
	}
	return s.MailPage(ctx, by)
}

// TryMail sends one kind of e-mail, with made-up contents, to whoever asks.
func (s *Service) TryMail(ctx context.Context, by Actor, kind, lang string) (string, error) {
	if !by.Has(RoleAdmin) {
		return "", ErrForbidden
	}
	if !MailReady() {
		return "", conflict("e-mail is not set up on this platform")
	}
	u, err := s.S.GetUser(ctx, by.ID)
	if errors.Is(err, store.ErrNotFound) || err == nil && u.Email == "" {
		return "", invalid("your own account has no e-mail address")
	} else if err != nil {
		return "", err
	}
	k := mailKind(kind, "other")
	link := s.webURL(ctx, "/")
	if k.Public {
		link = s.siteURL(ctx, "", "/track")
	}
	subject, body, ok := s.mailWords(ctx, k, lang, map[string]string{"title": "CASE-0001 · ตัวอย่าง", "number": "CASE-0001", "code": "XXXX-XXXX", "name": u.Name, "link": link})
	if !ok {
		return "", invalid("this kind of e-mail is turned off")
	}
	return firstNonEmpty(s.mailSettings(ctx).TestTo, u.Email), s.queueMail(ctx, []string{u.Email}, subject, body, nil)
}
