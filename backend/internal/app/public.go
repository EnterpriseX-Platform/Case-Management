package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Services for people without an account. Somebody opens a service, gets a
// ticket (a signed random name that lasts a day), sends the form of the first
// step once with it, and receives a case number and a secret code. The code
// is the only way back to the case: its status, steps that were sent back to
// them, documents marked public, and their consents. Nothing here goes
// through the rights of signed-in people, and nothing of the case leaves but
// what this file puts together.

const webPrefix = "web:"

// ErrCode: the number and the code do not belong together.
var ErrCode = fmt.Errorf("%w: no case has this code", store.ErrNotFound)

// Visitor is who sent a case in, as kept beside it.
type Visitor struct {
	User    string    `json:"user"`
	Case    string    `json:"case"`
	App     string    `json:"app"`
	Process string    `json:"process"`
	Email   string    `json:"email,omitempty"`
	Lang    string    `json:"lang"`
	At      time.Time `json:"at"`               // when it arrived
	From    time.Time `json:"from"`             // when the time to answer starts: the next opening hour
	Due     time.Time `json:"due,omitzero"`     // promised day
	Notice  string    `json:"notice,omitempty"` // checksum of the privacy notice shown
}

// PublicOffer is one service as the public sees it.
type PublicOffer struct {
	App     string     `json:"app"`
	Process string     `json:"process"`
	Title   store.Text `json:"title"`
	Intro   store.Text `json:"intro"`
	Days    int        `json:"days,omitempty"`
	AppName store.Text `json:"appName"`
}

func (s *Service) offers(ctx context.Context) []PublicOffer {
	out := []PublicOffer{}
	names := s.processNames(ctx)
	for _, la := range s.liveApps(ctx) {
		if la.app.Status != "live" {
			continue
		}
		for _, p := range la.content.Parts {
			if p.Public == nil {
				continue
			}
			o := PublicOffer{App: la.app.Key, Process: p.Process, Title: p.Public.Title, Intro: p.Public.Intro, Days: p.Public.Days, AppName: la.content.Name}
			if o.Title.String() == "" {
				o.Title = store.Text{Th: names[p.Process]}
			}
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b PublicOffer) int {
		return strings.Compare(a.AppName.String()+a.App+a.Title.String(), b.AppName.String()+b.App+b.Title.String())
	})
	return out
}

// PublicHome is the page of the organisation for everyone.
type PublicHome struct {
	Services []PublicOffer `json:"services"`
	News     []NewsItem    `json:"news"`
	Org      string        `json:"org"`
	Notice   *NoticeText   `json:"notice"`
}

func (s *Service) PublicHome(ctx context.Context) (*PublicHome, error) {
	news, err := s.PublicNews(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.noticeNow(ctx)
	return &PublicHome{Services: s.offers(ctx), News: news, Org: s.TenantName(ctx), Notice: n}, err
}

func (s *Service) publicNews(n *store.News) bool {
	return n.Live != nil && n.Live.Public && !s.Now().Before(newsAt(n))
}

// PublicNews lists what was approved for everyone, newest first.
func (s *Service) PublicNews(ctx context.Context) ([]NewsItem, error) {
	all, err := s.S.ListNews(ctx)
	if err != nil {
		return nil, err
	}
	out := []NewsItem{}
	for _, n := range all {
		if s.publicNews(n) {
			out = append(out, s.newsItem(n, nil))
		}
	}
	slices.SortStableFunc(out, func(a, b NewsItem) int { return b.At.Compare(a.At) })
	return out, nil
}

func (s *Service) PublicNewsItem(ctx context.Context, newsID string) (*NewsItem, error) {
	n, err := s.S.GetNews(ctx, newsID)
	if err != nil {
		return nil, err
	}
	if !s.publicNews(n) {
		return nil, store.ErrNotFound
	}
	x := s.newsItem(n, nil)
	x.Body, x.Files = &n.Live.Body, n.Live.Files
	return &x, nil
}

// PublicFile is a picture or file of public news.
func (s *Service) PublicFile(ctx context.Context, fileID string) (*store.FileMeta, []byte, error) {
	fs, err := s.files()
	if err != nil {
		return nil, nil, err
	}
	f, err := fs.GetFile(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	kind, key, _ := strings.Cut(f.Owner, ":")
	if f.Deleted || kind != "news" || f.Scan == "pending" {
		return nil, nil, store.ErrNotFound
	}
	n, err := s.S.GetNews(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	if !s.publicNews(n) || !(n.Live.Image != nil && n.Live.Image.ID == fileID || slices.ContainsFunc(n.Live.Files, func(r store.FileRef) bool { return r.ID == fileID })) {
		return nil, nil, store.ErrNotFound
	}
	data, err := s.getBlob(ctx, fs, f)
	return outside(f), data, err
}

// ---- sending in

// PublicForm is what the page of a service needs.
type PublicForm struct {
	PublicOffer
	Schema   map[string]any `json:"schema"`
	Purposes []*Purpose     `json:"purposes"` // of the questions for consent
	Notice   *NoticeText    `json:"notice"`
	Limits   FileLimits     `json:"limits"`
	Ticket   string         `json:"ticket"`
	// Rules across the fields of this form; what they are about elsewhere
	// is the office's own business.
	Rules []store.DataRule `json:"rules,omitempty"`
}

const ticketLife = 24 * time.Hour

func (s *Service) ticketSum(ctx context.Context, x string) string {
	m := hmac.New(sha256.New, s.Secret)
	fmt.Fprintf(m, "public ticket|%s|%s|%s", s.tenantOf(ctx), engine.AppOf(ctx), x)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Service) newTicket(ctx context.Context) string {
	x := id.New() + "." + strconv.FormatInt(s.Now().Add(ticketLife).Unix(), 36)
	return x + "." + s.ticketSum(ctx, x)
}

// visitor is who holds a ticket.
func (s *Service) visitor(ctx context.Context, ticket string) (Actor, error) {
	who, rest, _ := strings.Cut(ticket, ".")
	until, sum, _ := strings.Cut(rest, ".")
	at, err := strconv.ParseInt(until, 36, 64)
	if err != nil || !hmac.Equal([]byte(sum), []byte(s.ticketSum(ctx, who+"."+until))) {
		return Actor{}, invalid("open the form again")
	}
	if s.Now().After(time.Unix(at, 0)) {
		return Actor{}, invalid("the form was open for more than a day: open it again")
	}
	return webActor(webPrefix + who), nil
}

func webActor(user string) Actor { return Actor{ID: user, web: true} }

// publicPart enters the app and finds the service in it.
func (s *Service) publicPart(ctx context.Context, app, process string) (context.Context, *store.AppPart, PublicOffer, error) {
	for _, o := range s.offers(ctx) {
		if o.App == app && o.Process == process {
			return engine.WithApp(ctx, app), partOf(s.liveApps(ctx)[app].content, process), o, nil
		}
	}
	return ctx, nil, PublicOffer{}, store.ErrNotFound
}

// publicFields are the kinds of question a form for the public may ask: the
// others show people, organisations or cases of the office.
var publicFields = map[string]bool{"text": true, "textarea": true, "number": true, "money": true, "date": true, "select": true, "radio": true,
	"checkbox": true, "multiselect": true, "file": true, "table": true, "section": true, "display": true, "consent": true}

// publicForm is the form of the first step, when the public can fill it in.
func (s *Service) publicForm(ctx context.Context, versionID string) (*store.Form, error) {
	p, _, err := s.Process(ctx, versionID)
	if err != nil {
		return nil, err
	}
	n := firstStep(p)
	if n == nil || !strings.Contains(n.Ext["assignee"], "initiator") || n.Ext["form"] == "" {
		return nil, invalid("the first step has to be the form of whoever opens the case")
	}
	if b := s.bindingOf(ctx, versionID, n.ID); b != nil && b.Confirm {
		return nil, invalid("the first step asks people to confirm who they are, which needs an account")
	}
	f, err := s.FormOf(ctx, versionID, n.Ext["form"])
	if err != nil {
		return nil, err
	}
	var bad []string
	var walk func(fs []map[string]any)
	walk = func(fs []map[string]any) {
		for _, fd := range fs {
			if t, _ := fd["type"].(string); !publicFields[t] {
				bad = append(bad, fmt.Sprint(fd["label"]))
			}
			walk(subFields(fd, "columns"))
		}
	}
	walk(fields(f))
	if len(bad) > 0 {
		return nil, invalid("these questions show data of the office: %s", strings.Join(bad, ", "))
	}
	return f, nil
}

// WebLines fills in what the setting "open to the public" needs to know.
func (s *Service) WebLines(ctx context.Context, versionID string, out *PartNeeds) {
	f, err := s.publicForm(ctx, versionID)
	if err != nil {
		out.NoPublic = strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ")
		return
	}
	for _, fd := range fields(f) {
		if fd["type"] == "text" {
			out.Lines = append(out.Lines, FieldName{Key: fmt.Sprint(fd["key"]), Label: fmt.Sprint(fd["label"])})
		}
	}
}

// PublicOf is when a case came in from outside, and what was promised (nil:
// opened by staff).
func (s *Service) PublicOf(ctx context.Context, c *store.Case) *Receipt {
	if !strings.HasPrefix(c.CreatedBy, webPrefix) || c.Erased != nil {
		return nil
	}
	var v Visitor
	if s.S.GetDoc(ctx, "visitor", c.CreatedBy, &v) != nil {
		return nil
	}
	out := &Receipt{Number: c.Number, At: v.At, From: v.From, Mailed: v.Email != ""}
	if !v.Due.IsZero() {
		out.Due = &v.Due
	}
	return out
}

// firstStep is the step every new case starts with, or nil when that depends.
func firstStep(p *bpmn.Process) *bpmn.Node {
	var at *bpmn.Node
	for _, n := range p.Nodes {
		if n.Type == bpmn.StartEvent && n.Parent == "" && n.Event == "" {
			at = n
		}
	}
	for i := 0; at != nil && i < 20; i++ {
		if at.Type == bpmn.UserTask {
			return at
		}
		if len(at.Outgoing) != 1 {
			return nil
		}
		f := p.Flows[at.Outgoing[0]]
		if f == nil {
			return nil
		}
		at = p.Nodes[f.Target]
	}
	return nil
}

func (s *Service) PublicForm(ctx context.Context, app, process string) (*PublicForm, error) {
	ctx, part, o, err := s.publicPart(ctx, app, process)
	if err != nil {
		return nil, err
	}
	f, err := s.publicForm(ctx, part.VersionID)
	if err != nil {
		return nil, err
	}
	out := &PublicForm{PublicOffer: o, Schema: f.Schema, Purposes: []*Purpose{}, Limits: s.FileLimits(ctx), Ticket: s.newTicket(ctx)}
	for _, fd := range fields(f) {
		if fd["type"] == "consent" {
			if p, err := s.purpose(ctx, fmt.Sprint(fd["purpose"])); err == nil {
				out.Purposes = append(out.Purposes, &Purpose{Key: p.Key, Name: p.Name, Text: p.Text, Basis: p.Basis})
			}
		}
	}
	if v, err := s.S.GetVersion(ctx, part.VersionID); err == nil {
		out.Rules = RulesFor(v.Model, func(k string) bool { return fieldOf(fields(f), k) != nil })
	}
	out.Notice, err = s.noticeNow(ctx)
	return out, err
}

const maxPublicFiles = 30

// PublicUpload keeps a file for a form that is being filled in.
func (s *Service) PublicUpload(ctx context.Context, app, process, ticket, name string, data []byte) (*store.FileMeta, error) {
	ctx, _, _, err := s.publicPart(ctx, app, process)
	if err != nil {
		return nil, err
	}
	by, err := s.visitor(ctx, ticket)
	if err != nil {
		return nil, err
	}
	return s.upload(ctx, by, "", name, data, nil)
}

// Receipt is what the person keeps.
type Receipt struct {
	Number string     `json:"number"`
	Code   string     `json:"code,omitempty"`
	At     time.Time  `json:"at"`
	From   time.Time  `json:"from"`
	Due    *time.Time `json:"due,omitempty"`
	Mailed bool       `json:"mailed,omitempty"`
}

// PublicSend opens a case with the filled-in form.
func (s *Service) PublicSend(ctx context.Context, app, process, ticket, notice string, data map[string]any) (*Receipt, error) {
	ctx, part, _, err := s.publicPart(ctx, app, process)
	if err != nil {
		return nil, err
	}
	by, err := s.visitor(ctx, ticket)
	if err != nil {
		return nil, err
	}
	// the answer to the first try may have been lost on the way: the same form
	// sent again gives the same receipt
	if r, err := s.receipt(ctx, by); r != nil || err != nil {
		return r, err
	}
	f, err := s.publicForm(ctx, part.VersionID)
	if err != nil {
		return nil, err
	}
	if n, err := s.noticeNow(ctx); err != nil {
		return nil, err
	} else if n != nil && n.Sum != notice {
		return nil, conflict("the privacy notice was changed: open the form again")
	}
	data = onlyAsked(f, data)
	// everything a person can get wrong is found before a number is given out
	ComputeForm(f, data, map[string]any{})
	if err := s.checkForm(ctx, part.VersionID, f, data, nil); err != nil {
		return nil, err
	}
	if v, err := s.S.GetVersion(ctx, part.VersionID); err != nil {
		return nil, err
	} else if err := applyData(v.Model, nil, ownCopy(data)); err != nil {
		return nil, err
	}
	if err := s.takeFiles(ctx, by, "", data); err != nil {
		return nil, err
	}
	email, _ := data[part.Public.Email].(string)
	if email = strings.TrimSpace(email); email != "" {
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
			return nil, invalid("check the e-mail address")
		}
	}
	var out *Receipt
	n, _, err := s.caseNumber(ctx, process, s.numberYear(ctx, 0), false)
	if err != nil {
		return nil, err
	}
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "ticket "+by.ID); err != nil {
			return err
		}
		if r, err := s.receipt(ctx, by); r != nil || err != nil {
			out = r
			return err
		}
		v := Visitor{User: by.ID, App: app, Process: process, Lang: firstNonEmpty(langOf(ctx), "th"), At: s.Now(), Notice: notice}
		v.Email = email
		by.Name, _ = data[part.Public.Name].(string)
		cal := s.calendar(ctx)
		v.From = cal.Opening(v.At)
		if part.Public.Days > 0 {
			v.Due = cal.EndOf(v.From, part.Public.Days)
		}
		// the visitor is kept first: a step may write to them at once
		code := s.codeOf(ctx, by)
		c, err := s.startCase(ctx, by, StartInput{ProcessKey: process, number: n}, "")
		if err != nil {
			return err
		}
		v.Case = c.ID
		if err := s.S.PutDoc(ctx, "visitor", by.ID, v); err != nil {
			return err
		}
		if err := s.S.PutDoc(ctx, "visitcode", codeKey(code), by.ID); err != nil {
			return err
		}
		if err := s.takeFiles(ctx, by, c.ID, data); err != nil {
			return err
		}
		w, err := s.visitorWork(ctx, by, c.ID)
		if err != nil {
			return err
		}
		if len(w) == 0 {
			return invalid("the first step has to be the form of whoever opens the case")
		}
		if _, err := s.Complete(ctx, by, w[0].ID, data); err != nil {
			return err
		}
		out = &Receipt{Number: c.Number, Code: code, At: v.At, From: v.From}
		if !v.Due.IsZero() {
			out.Due = &v.Due
		}
		if v.Email != "" && MailReady() {
			out.Mailed = true
			s.mailReceipt(ctx, &v, out)
		}
		return nil
	})
	return out, err
}

// onlyAsked keeps the answers to the questions of the form: nothing else can
// be set on a case from outside.
func onlyAsked(f *store.Form, data map[string]any) map[string]any {
	out := map[string]any{}
	for _, fd := range fields(f) {
		k, _ := fd["key"].(string)
		if x, _ := fd["calc"].(string); strings.TrimSpace(x) != "" { // worked out here
			continue
		}
		if v, ok := data[k]; ok && fd["type"] != "display" && fd["type"] != "section" {
			out[k] = v
		}
	}
	return out
}

// takeFiles checks that the files in the answers were sent by this person,
// and puts them on the case once there is one.
func (s *Service) takeFiles(ctx context.Context, by Actor, caseID string, data map[string]any) error {
	refs := fileRefs(data)
	if len(refs) == 0 {
		return nil
	}
	if len(refs) > maxPublicFiles {
		return invalid("at most %d files", maxPublicFiles)
	}
	fs, err := s.files()
	if err != nil {
		return err
	}
	for _, x := range refs {
		f, err := fs.GetFile(ctx, x)
		if err != nil || f.Deleted || f.UploadedBy != by.ID || f.CaseID != "" && f.CaseID != caseID {
			return invalid("send the file again")
		}
		if caseID != "" && f.CaseID == "" {
			f.CaseID = caseID
			if err := fs.PutFile(ctx, f); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) visitorWork(ctx context.Context, by Actor, caseID string) ([]*store.Work, error) {
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: caseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	return slices.DeleteFunc(ws, func(w *store.Work) bool { return w.Assignee != by.ID }), err
}

// ---- the way back

var codeText = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// codeOf is the code of who holds a ticket: 60 bits nobody can work out
// without the secret of the server, as three groups of four.
func (s *Service) codeOf(ctx context.Context, by Actor) string {
	m := hmac.New(sha256.New, s.Secret)
	fmt.Fprintf(m, "visit code|%s|%s", s.tenantOf(ctx), by.ID)
	x := codeText.EncodeToString(m.Sum(nil)[:8])
	return x[:4] + "-" + x[4:8] + "-" + x[8:12]
}

// receipt is what a person got who sent the form already (nil: not yet).
func (s *Service) receipt(ctx context.Context, by Actor) (*Receipt, error) {
	var v Visitor
	if err := s.S.GetDoc(ctx, "visitor", by.ID, &v); errors.Is(err, store.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	c, err := s.S.GetCase(ctx, v.Case)
	if err != nil {
		return nil, err
	}
	out := &Receipt{Number: c.Number, Code: s.codeOf(ctx, by), At: v.At, From: v.From, Mailed: v.Email != "" && MailReady()}
	if !v.Due.IsZero() {
		out.Due = &v.Due
	}
	return out, nil
}

// codeKey is what is kept of a code: enough to know it again.
func codeKey(code string) string {
	x := strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(code))
	h := sha256.Sum256([]byte("visit code|" + x))
	return hex.EncodeToString(h[:])
}

// byCode finds the case of a code; ctx is then inside its app.
func (s *Service) byCode(ctx context.Context, code string) (context.Context, Actor, *Visitor, *store.Case, error) {
	var user string
	v := &Visitor{}
	if err := s.S.GetDoc(ctx, "visitcode", codeKey(code), &user); errors.Is(err, store.ErrNotFound) {
		return ctx, Actor{}, nil, nil, ErrCode
	} else if err != nil {
		return ctx, Actor{}, nil, nil, err
	}
	if err := s.S.GetDoc(ctx, "visitor", user, v); err != nil {
		return ctx, Actor{}, nil, nil, err
	}
	c, err := s.S.GetCase(ctx, v.Case)
	if err != nil {
		return ctx, Actor{}, nil, nil, err
	}
	return engine.WithApp(ctx, v.App), webActor(user), v, c, nil
}

// PublicStep is a step of the case that waits for the person.
type PublicStep struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Note     string         `json:"note,omitempty"` // why it came back
	Due      *time.Time     `json:"due,omitempty"`
	Schema   map[string]any `json:"schema"`
	Data     map[string]any `json:"data"`
	Purposes []*Purpose     `json:"purposes"`
}

// PublicCase is what the person may see of their case.
type PublicCase struct {
	Number   string           `json:"number"`
	Title    store.Text       `json:"title"`
	Status   string           `json:"status"`
	At       time.Time        `json:"at"`
	From     time.Time        `json:"from"`
	Due      *time.Time       `json:"due,omitempty"`
	Closed   *time.Time       `json:"closed,omitempty"`
	Stages   []StageView      `json:"stages"`
	Steps    []PublicStep     `json:"steps"`
	Files    []PublicDoc      `json:"files"` // from the office
	Letters  []*Issued        `json:"letters"`
	Consents []MyConsent      `json:"consents"`
	Matters  []*PrivacyMatter `json:"matters"` // what was asked about the personal data
	Limits   FileLimits       `json:"limits"`
}

type PublicDoc struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Size        int64     `json:"size"`
	ContentType string    `json:"contentType"`
	At          time.Time `json:"at"`
}

// Track shows a case to who holds its code.
func (s *Service) Track(ctx context.Context, code string) (*PublicCase, error) {
	ctx, by, v, c, err := s.byCode(ctx, code)
	if err != nil {
		return nil, err
	}
	names := s.processNames(ctx)
	out := &PublicCase{Number: c.Number, Title: store.Text{Th: names[v.Process]}, Status: c.Status, At: v.At, From: v.From, Stages: []StageView{}, Steps: []PublicStep{},
		Files: []PublicDoc{}, Letters: []*Issued{}, Consents: []MyConsent{}, Limits: s.FileLimits(ctx)}
	for _, o := range s.offers(ctx) {
		if o.App == v.App && o.Process == v.Process {
			out.Title = o.Title
		}
	}
	if !v.Due.IsZero() {
		out.Due = &v.Due
	}
	if c.Status == string(engine.Completed) || c.Status == string(engine.Cancelled) {
		out.Closed = &c.UpdatedAt
	}
	if c.Erased != nil {
		return out, nil
	}
	st, _, _ := s.CaseOverview(ctx, by, c)
	for _, x := range st {
		x.DueAt = nil // how the office plans its work is its own affair
		out.Stages = append(out.Stages, x)
	}
	ws, err := s.visitorWork(ctx, by, c.ID)
	if err != nil {
		return nil, err
	}
	for _, w := range ws {
		f, err := s.FormOf(ctx, c.VersionID, w.FormKey)
		if err != nil {
			continue
		}
		vars, fv := s.redactVars(ctx, by, c, c.Instance.Vars, w.FormKey, false)
		p := PublicStep{ID: w.ID, Name: w.Name, Note: w.Note, Due: w.DueAt, Schema: f.Schema, Data: map[string]any{}, Purposes: []*Purpose{}}
		for _, fd := range fields(f) {
			k, _ := fd["key"].(string)
			if x, ok := vars[k]; ok && !fv.Hidden[k] {
				p.Data[k] = x
			}
			if fd["type"] == "consent" {
				if x, err := s.purpose(ctx, fmt.Sprint(fd["purpose"])); err == nil {
					p.Purposes = append(p.Purposes, &Purpose{Key: x.Key, Name: x.Name, Text: x.Text, Basis: x.Basis})
				}
			}
		}
		out.Steps = append(out.Steps, p)
	}
	fs, err := s.files()
	if err != nil {
		return nil, err
	}
	all, err := fs.ListFiles(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	last := map[string]*store.FileMeta{} // the newest version only
	for _, f := range all {
		d := firstNonEmpty(f.Doc, f.ID)
		if f.Class == "public" && !f.Deleted && f.Scan != "pending" && f.UploadedBy != by.ID && (last[d] == nil || f.No > last[d].No) {
			last[d] = f
		}
	}
	for _, f := range last {
		out.Files = append(out.Files, PublicDoc{f.ID, f.Name, f.Size, f.ContentType, f.UploadedAt})
	}
	if out.Letters, err = s.webLetters(ctx, c.ID); err != nil {
		return nil, err
	}
	slices.SortFunc(out.Files, func(a, b PublicDoc) int { return a.At.Compare(b.At) })
	me, err := s.MyData(ctx, by, false)
	if err != nil {
		return nil, err
	}
	out.Consents = me.Consents
	if out.Matters, err = s.MyMatters(ctx, by); err != nil {
		return nil, err
	}
	for _, m := range out.Matters {
		for i := range m.Steps {
			m.Steps[i].By = "" // the office answers, not a person
		}
	}
	return out, nil
}

// TrackFile opens a document the office gave to the person.
func (s *Service) TrackFile(ctx context.Context, code, fileID string) (*store.FileMeta, []byte, error) {
	seen, err := s.Track(ctx, code)
	if err != nil {
		return nil, nil, err
	}
	if !slices.ContainsFunc(seen.Files, func(f PublicDoc) bool { return f.ID == fileID }) {
		return nil, nil, store.ErrNotFound
	}
	ctx, by, _, c, err := s.byCode(ctx, code)
	if err != nil {
		return nil, nil, err
	}
	fs, err := s.files()
	if err != nil {
		return nil, nil, err
	}
	f, err := fs.GetFile(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	data, err := s.getBlob(ctx, fs, f)
	if err != nil {
		return nil, nil, err
	}
	return outside(f), data, s.auditCase(ctx, by, "file.download", c, map[string]any{"file": f.ID, "name": f.Name})
}

// TrackUpload keeps a file for a step that was sent back.
func (s *Service) TrackUpload(ctx context.Context, code, name string, data []byte) (*store.FileMeta, error) {
	ctx, by, _, c, err := s.byCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if ws, err := s.visitorWork(ctx, by, c.ID); err != nil {
		return nil, err
	} else if len(ws) == 0 {
		return nil, invalid("nothing waits for you in this case")
	}
	return s.upload(ctx, by, "", name, data, nil)
}

// TrackSend completes a step that was sent back to the person.
func (s *Service) TrackSend(ctx context.Context, code, workID string, data map[string]any) (*PublicCase, error) {
	in, by, _, c, err := s.byCode(ctx, code)
	if err != nil {
		return nil, err
	}
	w, err := s.S.GetWork(in, workID)
	if err != nil {
		return nil, err
	}
	if w.CaseID != c.ID || w.Assignee != by.ID {
		return nil, store.ErrNotFound
	}
	f, err := s.FormOf(in, c.VersionID, w.FormKey)
	if err != nil {
		return nil, err
	}
	data = onlyAsked(f, data)
	if err := s.S.Tx(in, func(ctx context.Context) error {
		old := fileRefs(c.Instance.Vars)
		fresh := map[string]any{}
		for i, x := range fileRefs(data) { // those that were there stay
			if !contains(old, x) {
				fresh[strconv.Itoa(i)] = map[string]any{"id": x, "name": "", "size": 0}
			}
		}
		if err := s.takeFiles(ctx, by, c.ID, fresh); err != nil {
			return err
		}
		_, err := s.Complete(ctx, by, w.ID, data)
		return err
	}); err != nil {
		return nil, err
	}
	return s.Track(ctx, code)
}

// TrackConsent gives or takes back a consent.
func (s *Service) TrackConsent(ctx context.Context, code, purpose string, given bool) error {
	ctx, by, v, _, err := s.byCode(ctx, code)
	if err != nil {
		return err
	}
	_, err = s.SetConsent(ctx, by, v.App, purpose, given)
	return err
}

// TrackAsk is a request about the person's own data.
func (s *Service) TrackAsk(ctx context.Context, code, kind, text string) error {
	ctx, by, v, _, err := s.byCode(ctx, code)
	if err != nil {
		return err
	}
	_, err = s.AskPrivacy(ctx, by, kind, text, []string{v.Case})
	return err
}

// ---- letters

func (s *Service) webURL(ctx context.Context, path string) string {
	return webBase() + s.TenantPath(ctx) + path
}

func (s *Service) mailReceipt(ctx context.Context, v *Visitor, r *Receipt) {
	s.mailOut(ctx, v, "visitor.receipt", map[string]string{"number": r.Number, "code": r.Code})
}

func (s *Service) mailOut(ctx context.Context, v *Visitor, kind string, x map[string]string) {
	x["link"] = s.webURL(ctx, "/public/track")
	if subject, body, ok := s.mailWords(ctx, mailKind(kind, "visitor.news"), v.Lang, x); ok {
		_ = s.queueMail(ctx, []string{v.Email}, subject, body, nil)
	}
}

// mailVisitor tells who sent a case in that something happened. The letter
// has the number only: what it is about is behind the code.
func (s *Service) mailVisitor(ctx context.Context, user, kind string) {
	var v Visitor
	if err := s.S.GetDoc(ctx, "visitor", user, &v); err != nil || v.Email == "" {
		return // the first step of a case that is just being opened has no visitor yet
	}
	c, err := s.S.GetCase(ctx, v.Case)
	if err != nil {
		return
	}
	s.mailOut(ctx, &v, "visitor."+kind, map[string]string{"number": c.Number})
}

// TenantName is what the organisation is called.
func (s *Service) TenantName(ctx context.Context) string {
	if ts, ok := s.tenantStore(); ok {
		if t, err := ts.GetTenantDef(ctx, s.tenantOf(ctx)); err == nil && t.Name != "" {
			return t.Name
		}
	}
	return "Case Management"
}
