package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// What an assessor asks for: the state of each measure as the system finds it
// now, what the organisation says about the measures no system can see, and
// the organisation's own list of questions (from the standard it is assessed
// against) with an answer to each. The system never says that a standard is
// met: that is the assessor's to say.

// Evidence is one line of the set.
type Evidence struct {
	Key   string     `json:"key"`
	Topic store.Text `json:"topic"`
	Name  store.Text `json:"name"`
	// Found is what the system sees: ok | look | off. Empty: nobody but
	// people can say.
	Found string     `json:"found,omitempty"`
	Facts store.Text `json:"facts,omitzero"`
	Link  string     `json:"link,omitempty"`
	// of the organisation's own list
	Standard string          `json:"standard,omitempty"`
	No       string          `json:"no,omitempty"`
	Answer   *EvidenceAnswer `json:"answer,omitempty"`
}

// EvidenceAnswer is what a person says about a line.
type EvidenceAnswer struct {
	Key   string    `json:"key"`
	State string    `json:"state"` // done | partly | no | na
	Note  string    `json:"note,omitempty"`
	Where string    `json:"where,omitempty"` // where the paper is
	Check string    `json:"check,omitempty"` // a line of the system that answers it
	Again string    `json:"again,omitempty"` // look again on this day
	By    string    `json:"by"`
	At    time.Time `json:"at"`
}

// OwnLine is a question of the organisation's own list.
type OwnLine struct {
	Standard string `json:"standard"`
	No       string `json:"no"`
	Text     string `json:"text"`
}

func (o OwnLine) key() string { return "own:" + o.Standard + "|" + o.No }

type EvidenceSet struct {
	At     time.Time         `json:"at"`
	Found  []Evidence        `json:"found"`  // seen by the system
	Said   []Evidence        `json:"said"`   // only people can say
	Own    []Evidence        `json:"own"`    // the organisation's list
	People map[string]string `json:"people"` // names of who answered
	Edit   bool              `json:"edit"`
}

func said(key, topicTh, topicEn, th, en string) Evidence {
	return Evidence{Key: key, Topic: store.Text{Th: topicTh, En: topicEn}, Name: store.Text{Th: th, En: en}}
}

// what no system can see about itself
var saidLines = []Evidence{
	said("risk", "การบริหาร", "Management", "ประเมินความเสี่ยงและจัดระดับผลกระทบของระบบในรอบปีนี้แล้ว", "The risks and the impact level of the system were assessed this year"),
	said("incident", "การบริหาร", "Management", "มีแผนรับมือเหตุทางไซเบอร์ พร้อมผู้ติดต่อ และซ้อมแล้ว", "There is a plan for cyber incidents, with people to call, and it was practised"),
	said("policy", "การบริหาร", "Management", "มีนโยบายความมั่นคงปลอดภัยที่ผู้บริหารอนุมัติ", "A security policy was approved by the management"),
	said("dpo", "ข้อมูลส่วนบุคคล", "Personal data", "แต่งตั้งเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคลและประกาศช่องทางติดต่อ", "A data protection officer was named and can be reached"),
	said("processor", "ข้อมูลส่วนบุคคล", "Personal data", "มีสัญญาประมวลผลข้อมูลกับผู้ดูแลระบบและผู้ให้บริการภายนอก", "There are data processing agreements with whoever runs the system"),
	said("legal", "ข้อมูลส่วนบุคคล", "Personal data", "ฝ่ายกฎหมายตรวจฐานกฎหมาย ระยะเวลาเก็บ และประกาศความเป็นส่วนตัวแล้ว", "Lawyers checked the legal bases, how long data is kept and the privacy notice"),
	said("pentest", "ความมั่นคงปลอดภัย", "Security", "ทดสอบเจาะระบบโดยบุคคลอื่นและแก้ข้อที่พบแล้ว", "Somebody else tested the system for ways in, and what they found is fixed"),
	said("tls", "ความมั่นคงปลอดภัย", "Security", "ตรวจการตั้งค่า HTTPS ใบรับรอง และไฟร์วอลล์หน้าเว็บแล้ว", "HTTPS, its certificate and the web firewall were checked"),
	said("clock", "ความมั่นคงปลอดภัย", "Security", "นาฬิกาของเครื่องแม่ข่ายเทียบกับเวลามาตรฐาน", "The clocks of the servers follow standard time"),
	said("offsite", "ความต่อเนื่อง", "Continuity", "เก็บชุดสำรองไว้อีกสถานที่ และเก็บกุญแจเข้ารหัสแยกจากชุดสำรอง", "Backups stand at another place, and the keys apart from them"),
	said("wcag", "การใช้งาน", "Use", "ผู้ใช้เทคโนโลยีช่วยเหลือทดสอบการเข้าถึงเว็บไซต์แล้ว", "People who use assistive technology tested the site"),
	said("users", "การใช้งาน", "Use", "ผู้ใช้จริงทดลองใช้งานก่อนเปิดบริการแล้ว", "Real users tried the service before it opened"),
}

type finder struct {
	key         string
	topic, name store.Text
	link        string
	find        func(context.Context, *Service) (state string, facts store.Text, err error)
}

func facts(th, en string, v ...any) store.Text {
	return store.Text{Th: fmt.Sprintf(th, v...), En: fmt.Sprintf(en, v...)}
}

func okIf(ok bool) string {
	if ok {
		return "ok"
	}
	return "look"
}

const longDay = "2006-01-02 15:04"

var (
	topicWho   = store.Text{Th: "ผู้ใช้และสิทธิ์", En: "People and rights"}
	topicTrail = store.Text{Th: "บันทึกหลักฐาน", En: "Records"}
	topicData  = store.Text{Th: "ข้อมูลและไฟล์", En: "Data and files"}
	topicPDPA  = store.Text{Th: "ข้อมูลส่วนบุคคล", En: "Personal data"}
	topicRun   = store.Text{Th: "ความต่อเนื่อง", En: "Continuity"}
)

var finders = []finder{
	{"mfa", topicWho, store.Text{Th: "ผู้ดูแลระบบยืนยันตัวตนสองชั้น", En: "Administrators sign in with two factors"}, "/admin/security", func(ctx context.Context, s *Service) (string, store.Text, error) {
		us, err := s.S.ListUsers(ctx)
		if err != nil {
			return "", store.Text{}, err
		}
		all, without := 0, 0
		for _, u := range us {
			if a := s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}); !u.Works(s.Now()) || !a.Has(RoleAdmin) {
				continue
			}
			if all++; s.mfaNeeded(ctx, u) {
				continue
			}
			if cr, err := s.account(ctx, u); err != nil || !enrolled(cr) {
				without++
			}
		}
		return okIf(all > 0 && without == 0), facts("ผู้ดูแลระบบ %d คน ยังไม่บังคับหรือยังไม่ตั้งค่า %d คน", "%d administrators, %d without it", all, without), nil
	}},
	{"password", topicWho, store.Text{Th: "รหัสผ่านและการหมดเวลาใช้งาน", En: "Passwords and idle time"}, "/admin/security", func(ctx context.Context, s *Service) (string, store.Text, error) {
		x := s.SecuritySettings(ctx)
		return okIf(x.Password.MinLength >= 8), facts("รหัสผ่านอย่างน้อย %d ตัว ใช้อักขระ %d ประเภท ออกจากระบบเมื่อไม่ใช้งาน %d นาที ใช้ต่อเนื่องได้ไม่เกิน %d ชั่วโมง ใส่ผิด %d ครั้งแล้วล็อก",
			"at least %d characters of %d kinds; signed out after %d idle minutes and after %d hours; locked after %d wrong tries", x.Password.MinLength, max(x.Password.Classes, 1), x.IdleMinutes, x.SessionHours, x.LockAfter), nil
	}},
	{"review", topicWho, store.Text{Th: "ทบทวนสิทธิ์ของแอป", En: "Rights in the apps are reviewed"}, "/designer/apps", func(ctx context.Context, s *Service) (string, store.Text, error) {
		all, late := 0, []string{}
		for _, la := range s.liveApps(ctx) {
			if all++; la.app.Review == nil || s.Now().Sub(la.app.Review.At) > reviewEvery {
				late = append(late, la.content.Name.String())
			}
		}
		if all == 0 {
			return "off", facts("ยังไม่มีแอปที่เผยแพร่", "no app is in use yet"), nil
		}
		slices.Sort(late)
		if len(late) > 0 {
			return "look", facts("แอป %d ตัว ยังไม่ทบทวนในรอบ 6 เดือน %d ตัว: %s", "%d apps, not reviewed in 6 months: %d (%s)", all, len(late), strings.Join(late[:min(len(late), 5)], ", ")), nil
		}
		return "ok", facts("ทบทวนครบ %d แอปในรอบ 6 เดือน", "all %d apps reviewed in the last 6 months", all), nil
	}},
	{"systems", topicWho, store.Text{Th: "บัญชีของระบบอื่นมีวันหมดอายุ", En: "Accounts of other systems end by themselves"}, "", func(ctx context.Context, s *Service) (string, store.Text, error) {
		as, err := docs[ServiceAccount](ctx, s, "svcacct", "")
		n, soon, now := 0, 0, s.Now()
		for _, a := range as {
			if a.Revoked == nil && now.Before(a.Expires) {
				if n++; a.Expires.Sub(now) < 30*24*time.Hour {
					soon++
				}
			}
		}
		if n == 0 {
			return "off", facts("ไม่มีบัญชีที่ใช้งานอยู่", "none in use"), err
		}
		return "ok", facts("ใช้งานอยู่ %d บัญชี จะหมดอายุใน 30 วัน %d บัญชี", "%d in use, %d end within 30 days", n, soon), err
	}},
	{"trail", topicTrail, store.Text{Th: "บันทึกการตรวจสอบไม่ถูกแก้ไข", En: "The audit log is as it was written"}, "/admin/audit", func(ctx context.Context, s *Service) (string, store.Text, error) {
		r, err := s.LastAuditCheck(ctx, Actor{ID: "system:evidence", Roles: []string{RoleAuditor}})
		if err != nil || r == nil {
			return "look", facts("ยังไม่เคยตรวจ", "never checked"), err
		}
		return okIf(r.Sealed > 0 && len(r.Problems) == 0 && s.Now().Sub(r.At) < 49*time.Hour), facts("ตรวจล่าสุด %s ผนึกแล้ว %d รายการ พบปัญหา %d ค่าแฮชสุดท้าย %s", "checked %s, %d entries sealed, %d problems, last hash %s",
			s.localDay(ctx, r.At), r.Sealed, len(r.Problems), cut(r.Head, 16)), nil
	}},
	{"traffic", topicTrail, store.Text{Th: "ข้อมูลจราจรคอมพิวเตอร์ไม่น้อยกว่า 90 วัน", En: "Computer traffic data for at least 90 days"}, "/admin/audit?tab=traffic", func(ctx context.Context, s *Service) (string, store.Text, error) {
		return "ok", facts("เก็บข้อมูลจราจร %d วัน บันทึกการเข้าใช้ %d วัน (เฉพาะการเรียกถึงระบบนี้ ไม่รวมเว็บเซิร์ฟเวอร์และเครือข่ายด้านหน้า)", "traffic data kept %d days, sign-ins %d days (calls to this system only, not the web server and network before it)",
			max(s.security(ctx).TrafficDays, 90), s.signInDays(ctx)), nil
	}},
	{"files", topicData, store.Text{Th: "ไฟล์แนบเข้ารหัสและตรวจไวรัส", En: "Files are encrypted and checked for viruses"}, "/admin/files", func(ctx context.Context, s *Service) (string, store.Text, error) {
		l := s.FileLimits(ctx)
		th, en := []string{"ยังไม่เข้ารหัส", "ยังไม่ตรวจไวรัส"}, []string{"not encrypted", "not checked for viruses"}
		if l.Encrypted {
			th[0], en[0] = "เข้ารหัสแล้ว", "encrypted"
		}
		if l.Scanned {
			th[1], en[1] = "ตรวจไวรัสแล้ว", "checked for viruses"
		}
		return okIf(l.Encrypted && l.Scanned), store.Text{Th: strings.Join(th, " · "), En: strings.Join(en, " · ")}, nil
	}},
	{"notice", topicPDPA, store.Text{Th: "ประกาศความเป็นส่วนตัว", En: "Privacy notice"}, "/admin/privacy", func(ctx context.Context, s *Service) (string, store.Text, error) {
		n, err := s.OrgNotice(ctx)
		ps, err2 := s.Purposes(ctx)
		if n == nil {
			return "look", facts("ยังไม่มีประกาศขององค์กร มีวัตถุประสงค์ที่ลงทะเบียน %d ข้อ", "no notice of the organisation; %d purposes registered", len(ps)), errors.Join(err, err2)
		}
		return okIf(len(ps) > 0), facts("มีประกาศแล้ว วัตถุประสงค์ที่ลงทะเบียน %d ข้อ", "in use; %d purposes registered", len(ps)), errors.Join(err, err2)
	}},
	{"keep", topicPDPA, store.Text{Th: "กำหนดระยะเวลาเก็บข้อมูล", En: "How long data is kept is decided"}, "/admin/privacy?tab=keep", func(ctx context.Context, s *Service) (string, store.Text, error) {
		ps, err := s.S.ListProcesses(ctx)
		if err != nil {
			return "", store.Text{}, err
		}
		kept, err := s.retentions(ctx)
		n := 0
		for _, p := range ps {
			if kept[p.Key] == nil {
				n++
			}
		}
		return okIf(n == 0), facts("ประเภทงาน %d ประเภท ยังไม่กำหนด %d ประเภท", "%d case types, %d not decided", len(ps), n), err
	}},
	{"asked", topicPDPA, store.Text{Th: "ตอบคำขอของเจ้าของข้อมูลและแจ้งเหตุละเมิดทันกำหนด", En: "Requests about data and breaches are dealt with in time"}, "/admin/privacy?tab=requests", func(ctx context.Context, s *Service) (string, store.Text, error) {
		ms, err := docs[PrivacyMatter](ctx, s, "privacy", "")
		open, late := 0, 0
		for _, m := range ms {
			if m.State != "open" {
				continue
			}
			if open++; s.Now().After(m.DueAt) && m.Reported == nil {
				late++
			}
		}
		return okIf(late == 0), facts("ทั้งหมด %d เรื่อง ค้าง %d เลยกำหนด %d", "%d in all, %d open, %d late", len(ms), open, late), err
	}},
	{"restore", topicRun, store.Text{Th: "ซ้อมกู้คืนข้อมูลสำเร็จ", En: "Restoring the backup was practised"}, "", func(ctx context.Context, s *Service) (string, store.Text, error) {
		d, err := s.LastDrill(ctx)
		if err != nil || d == nil {
			return "look", facts("ยังไม่มีผลการซ้อม", "no result yet"), err
		}
		return okIf(d.OK && s.Now().Sub(d.At) < 366*24*time.Hour), facts("ซ้อมล่าสุด %s ข้อมูลสำรองเมื่อ %s ตรวจ %d แถว ไฟล์ %d ไฟล์ พบปัญหา %d", "last on %s with the backup of %s: %d rows, %d files, %d problems",
			s.localDay(ctx, d.At), s.localDay(ctx, d.Backup), d.Rows, d.Files, len(d.Problems)), nil
	}},
}

const reviewEvery = 183 * 24 * time.Hour

func (s *Service) localDay(ctx context.Context, t time.Time) string {
	return t.In(s.calendar(ctx).loc).Format(longDay)
}

func (s *Service) mayEvidence(by Actor) bool { return by.Has(RoleAdmin) || by.Has(RoleAuditor) }

// Evidence puts the whole set together as it is now.
func (s *Service) Evidence(ctx context.Context, by Actor) (*EvidenceSet, error) {
	if !s.mayEvidence(by) {
		return nil, ErrForbidden
	}
	as, err := docs[EvidenceAnswer](ctx, s, "evidence", "")
	if err != nil {
		return nil, err
	}
	answers := map[string]*EvidenceAnswer{}
	out := &EvidenceSet{At: s.Now(), Found: []Evidence{}, Said: []Evidence{}, Own: []Evidence{}, People: map[string]string{}, Edit: by.Has(RoleAdmin)}
	for _, a := range as {
		answers[a.Key] = a
		out.People[a.By] = s.nameOf(ctx, a.By)
	}
	found := map[string]Evidence{}
	for _, f := range finders {
		e := Evidence{Key: f.key, Topic: f.topic, Name: f.name, Link: f.link}
		if e.Found, e.Facts, err = f.find(ctx, s); err != nil {
			return nil, err
		}
		found[f.key] = e
		out.Found = append(out.Found, e)
	}
	for _, e := range saidLines {
		e.Answer = answers[e.Key]
		out.Said = append(out.Said, e)
	}
	own, err := s.ownLines(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range own {
		e := Evidence{Key: o.key(), Name: store.Text{Th: o.Text}, Standard: o.Standard, No: o.No, Answer: answers[o.key()]}
		if e.Answer != nil && e.Answer.Check != "" { // the system answers it
			e.Found, e.Facts, e.Link = found[e.Answer.Check].Found, found[e.Answer.Check].Facts, found[e.Answer.Check].Link
		}
		out.Own = append(out.Own, e)
	}
	return out, nil
}

func (s *Service) ownLines(ctx context.Context) ([]OwnLine, error) {
	var x struct{ Lines []OwnLine }
	if err := s.S.GetDoc(ctx, "evidencelist", "own", &x); err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return x.Lines, nil
}

// listHeadings are what the column of numbers is called in a heading row. A
// heading nobody knows becomes a line of the list, for everybody to see.
var listHeadings = map[string]bool{"no": true, "number": true, "#": true, "id": true, "item": true, "clause": true, "control": true,
	"ข้อ": true, "ข้อที่": true, "เลขข้อ": true, "ลำดับ": true, "ลำดับที่": true, "เลขที่": true, "ที่": true, "รหัส": true}

// SaveEvidenceList takes the organisation's list: standard, number and
// question in each row, with a heading row or without. The answers stay with
// the numbers, so a corrected list can be read in again.
func (s *Service) SaveEvidenceList(ctx context.Context, by Actor, rows [][]string) (int, error) {
	if !by.Has(RoleAdmin) {
		return 0, ErrForbidden
	}
	lines, seen := []OwnLine{}, map[string]int{}
	for i, r := range rows {
		for len(r) < 3 {
			r = append(r, "")
		}
		o := OwnLine{strings.TrimSpace(r[0]), strings.TrimSpace(r[1]), strings.TrimSpace(r[2])}
		if o == (OwnLine{}) {
			continue
		}
		if len(lines) == 0 && listHeadings[strings.ToLower(strings.TrimRight(o.No, ". "))] {
			continue
		}
		if o.Standard == "" || o.No == "" || o.Text == "" {
			return 0, invalid("row %d needs the standard, the number and the question", i+1)
		}
		if len(o.Standard) > 300 || len(o.No) > 60 || len(o.Text) > 6000 {
			return 0, invalid("row %d is too long", i+1)
		}
		if at := seen[o.key()]; at > 0 {
			return 0, invalid("rows %d and %d have the same number", at, i+1)
		}
		seen[o.key()] = i + 1
		if lines = append(lines, o); len(lines) > 2000 {
			return 0, invalid("the list has more than 2,000 rows")
		}
	}
	if len(lines) == 0 {
		return 0, invalid("the first sheet of the file has no questions")
	}
	return len(lines), s.record(ctx, by, "evidence.list", "evidence", "own", map[string]any{"rows": len(lines)}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, "evidencelist", "own", struct{ Lines []OwnLine }{lines})
	})
}

// AnswerEvidence keeps what a person says about a line; the audit trail keeps
// every answer before it.
func (s *Service) AnswerEvidence(ctx context.Context, by Actor, a EvidenceAnswer) (*EvidenceAnswer, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	own, err := s.ownLines(ctx)
	if err != nil {
		return nil, err
	}
	mine := slices.ContainsFunc(own, func(o OwnLine) bool { return o.key() == a.Key })
	if !mine && !slices.ContainsFunc(saidLines, func(e Evidence) bool { return e.Key == a.Key }) {
		return nil, store.ErrNotFound
	}
	if !slices.Contains([]string{"", "done", "partly", "no", "na"}, a.State) {
		return nil, invalid("unknown answer %q", a.State)
	}
	a.Note, a.Where = strings.TrimSpace(a.Note), strings.TrimSpace(a.Where)
	if len(a.Note) > 12_000 || len(a.Where) > 2000 {
		return nil, invalid("the text is too long")
	}
	if a.State == "na" && a.Note == "" {
		return nil, invalid("say why it does not apply")
	}
	if a.Check != "" && (!mine || !slices.ContainsFunc(finders, func(f finder) bool { return f.key == a.Check })) {
		return nil, invalid("the system has no such check")
	}
	if _, err := time.Parse(time.DateOnly, a.Again); a.Again != "" && err != nil {
		return nil, invalid("%q is not a day", a.Again)
	}
	a.By, a.At = by.ID, s.Now()
	return &a, s.record(ctx, by, "evidence.answer", "evidence", a.Key, map[string]any{"state": a.State, "note": a.Note, "where": a.Where, "check": a.Check, "again": a.Again}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, "evidence", a.Key, a)
	})
}

var stateWords = map[string]string{"ok": "พร้อม", "look": "ต้องดู", "off": "ยังไม่ใช้", "done": "ทำแล้ว", "partly": "ทำบางส่วน", "no": "ยังไม่ทำ", "na": "ไม่เกี่ยวข้อง", "": "ยังไม่ตอบ"}

// ExportEvidence is the set as a file for the assessor.
func (s *Service) ExportEvidence(ctx context.Context, by Actor) (*File, error) {
	x, err := s.Evidence(ctx, by)
	if err != nil {
		return nil, err
	}
	at := s.localDay(ctx, x.At)
	found := report.Table{Title: "ระบบตรวจพบ", Columns: []string{"หัวข้อ", "มาตรการ", "ผล", "รายละเอียด", "ตรวจเมื่อ"}}
	for _, e := range x.Found {
		found.Rows = append(found.Rows, []any{e.Topic.Th, e.Name.Th, stateWords[e.Found], e.Facts.Th, at})
	}
	answer := func(a *EvidenceAnswer) []any {
		if a == nil {
			a = &EvidenceAnswer{}
		}
		when := ""
		if !a.At.IsZero() {
			when = s.localDay(ctx, a.At)
		}
		return []any{stateWords[a.State], a.Note, a.Where, a.Again, x.People[a.By], when}
	}
	cols := []string{"คำตอบ", "คำอธิบาย", "ที่เก็บหลักฐาน", "ทบทวนอีกครั้ง", "ผู้ตอบ", "ตอบเมื่อ"}
	saidT := report.Table{Title: "หน่วยงานยืนยัน", Columns: append([]string{"หัวข้อ", "มาตรการ"}, cols...)}
	for _, e := range x.Said {
		saidT.Rows = append(saidT.Rows, append([]any{e.Topic.Th, e.Name.Th}, answer(e.Answer)...))
	}
	ts := []report.Table{found, saidT}
	if len(x.Own) > 0 {
		own := report.Table{Title: "รายการของหน่วยงาน", Columns: append([]string{"มาตรฐาน", "ข้อ", "รายการ", "ระบบตรวจพบ", "รายละเอียด"}, cols...)}
		for _, e := range x.Own {
			f := ""
			if e.Found != "" {
				f = stateWords[e.Found]
			}
			own.Rows = append(own.Rows, append([]any{e.Standard, e.No, e.Name.Th, f, e.Facts.Th}, answer(e.Answer)...))
		}
		ts = append(ts, own)
	}
	if err := s.audit(ctx, by, "export.evidence", "export", "evidence", map[string]any{"rows": strconv.Itoa(len(x.Found) + len(x.Said) + len(x.Own))}); err != nil {
		return nil, err
	}
	b, err := report.XLSX(ts...)
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName("evidence", "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}
