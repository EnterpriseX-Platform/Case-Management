package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const publicFlow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/>
<userTask id="t" name="Request" cm:assignee="${initiator}" cm:form="ask"/><userTask id="u" name="Check" cm:role="clerk" cm:form="check" cm:sendBack="t"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="t"/><sequenceFlow id="2" sourceRef="t" targetRef="u"/><sequenceFlow id="3" sourceRef="u" targetRef="e"/></process></definitions>`

func publicApp(t *testing.T, s *app.Service, ctx context.Context, more ...any) {
	t.Helper()
	publicAppOf(t, s, ctx, publicFlow, more...)
}

func publicAppOf(t *testing.T, s *app.Service, ctx context.Context, steps string, more ...any) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.SavePurpose(ctx, sysAdmin, app.Purpose{Key: "news", Name: store.Text{En: "Send news"}, Text: store.Text{Th: "ส่งข่าว", En: "Send me news"}, Basis: "consent", OnWithdraw: "hide"})
	must(err)
	_, err = s.PutForm(ctx, designer, store.Form{Key: "ask", Name: "Ask", Schema: map[string]any{"fields": append(more, []any{
		map[string]any{"key": "name", "label": "Name", "type": "text", "required": true}, map[string]any{"key": "mail", "label": "E-mail", "type": "text"},
		map[string]any{"key": "letter", "label": "Letter", "type": "file"}, map[string]any{"key": "agree", "label": "News", "type": "consent", "purpose": "news", "required": true}}...)}})
	must(err)
	_, err = s.PutForm(ctx, designer, store.Form{Key: "check", Name: "Check", Schema: map[string]any{"fields": []any{map[string]any{"key": "secret", "label": "Remark", "type": "text"}}}})
	must(err)
	_, err = s.CreateProcess(ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"})
	must(err)
	v, _, err := s.CreateDraft(ctx, designer, "ask", steps, "", 0)
	must(err)
	_, err = s.PutModel(ctx, designer, v.ID, &app.CaseModel{Stages: []store.Stage{{Key: "in", Name: "Received", Kind: "primary", Steps: []string{"t"}}, {Key: "look", Name: "Checked", Kind: "primary", Steps: []string{"u"}}}})
	must(err)
	publish(t, s, ctx, v.ID)
	a, err := s.CreateApp(ctx, designer, "front", store.Text{Th: "งานบริการ"})
	must(err)
	c := content("งานบริการ", v.ID, "clerk", "WEB")
	c.Parts[0].Process, c.Menu = "ask", c.Menu[:1]
	c.Parts[0].Public = &store.PublicService{Title: store.Text{Th: "ขอข้อมูล"}, Days: 2, Email: "mail", Name: "name"}
	_, err = s.SaveApp(ctx, designer, "front", app.AppEdit{Rev: a.Rev, Draft: c, Access: &store.AppAccess{Roles: []string{"clerk"}}})
	must(err)
	x, err := s.RequestRelease(ctx, designer, "front", "")
	must(err)
	_, err = s.DecideRelease(ctx, approver, "front", x.No, true, "")
	must(err)
}

func TestPublicService(t *testing.T) {
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Date(2026, 5, 1, 11, 0, 0, 0, time.UTC) // Friday, 18:00 in Bangkok
	s.Now = func() time.Time { return now }
	if _, err := s.SaveSettings(ctx, sysAdmin, app.GeneralSettings{Calendar: &store.Calendar{Enabled: true, Days: []int{1, 2, 3, 4, 5}, Start: "08:30", End: "16:30", TZ: "Asia/Bangkok", Holidays: []string{"2026-05-04"}}}); err != nil {
		t.Fatal(err)
	}
	publicApp(t, s, ctx)
	h, err := s.PublicHome(ctx)
	if err != nil || len(h.Services) != 1 || h.Services[0].App != "front" {
		t.Fatal(h, err)
	}
	f, err := s.PublicForm(ctx, "front", "ask")
	if err != nil || len(f.Purposes) != 1 || f.Notice == nil {
		t.Fatal(f, err)
	}
	if _, err := s.PublicForm(ctx, "front", "other"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	file, err := s.PublicUpload(ctx, "front", "ask", f.Ticket, "a.txt", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublicUpload(ctx, "front", "ask", strings.Replace(f.Ticket, ".", "x.", 1), "a.txt", []byte("hello")); err == nil {
		t.Fatal("a made-up ticket was taken")
	}
	ref := []any{map[string]any{"id": file.ID, "name": file.Name, "size": float64(file.Size)}}
	full := func() map[string]any {
		return map[string]any{"name": "Somsri", "mail": "somsri@example.test", "agree": true, "letter": ref, "secret": "set from outside", "initiator": "boss"}
	}
	g, _ := s.PublicForm(ctx, "front", "ask")
	if _, err := s.PublicSend(ctx, "front", "ask", g.Ticket, f.Notice.Sum, full()); err == nil {
		t.Fatal("a file of somebody else was taken")
	}
	if _, err := s.PublicSend(ctx, "front", "ask", f.Ticket, "", full()); err == nil {
		t.Fatal("sent without the notice that is in force")
	}
	if _, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"agree": true}); err == nil {
		t.Fatal("sent without a required answer")
	}
	r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, full())
	if err != nil {
		t.Fatal(err)
	}
	bkk, _ := time.LoadLocation("Asia/Bangkok")
	// Friday evening counts as Tuesday morning (Monday is a holiday); two days later is Thursday
	if from, due := r.From.In(bkk).Format("01-02 15:04"), r.Due.In(bkk).Format("01-02 15:04"); from != "05-05 08:30" || due != "05-07 16:30" || !strings.HasPrefix(r.Number, "WEB-") {
		t.Fatal(from, due, r.Number)
	}
	if again, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, full()); err != nil || again.Number != r.Number || again.Code != r.Code || !again.Due.Equal(*r.Due) {
		t.Fatal("the same form sent again gives another receipt", again, r, err)
	}
	if _, err := s.Track(ctx, "AAAA-BBBB-CCCC"); !errors.Is(err, app.ErrCode) {
		t.Fatal(err)
	}
	p, err := s.Track(ctx, strings.ToLower(strings.ReplaceAll(r.Code, "-", " ")))
	if err != nil || p.Number != r.Number || len(p.Steps) != 0 || len(p.Consents) != 1 || !p.Consents[0].Given || len(p.Stages) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	cs, _ := s.S.FindCases(ctx, store.CaseFilter{Number: r.Number})
	c := cs[0]
	if c.Instance.Vars["secret"] != nil || c.Instance.Vars["initiator"] == "boss" || c.App != "front" {
		t.Fatal("somebody outside set what the form does not ask", c.Instance.Vars)
	}
	// the office works on it, and gives a document
	in, err := s.EnterApp(ctx, s.ExpandActor(ctx, clerk), "front", false)
	if err != nil {
		t.Fatal(err)
	}
	who := s.ExpandActor(in, clerk)
	w := inbox(t, s, in, who, c.ID)[0]
	if fs, err := s.CaseFiles(in, who, c.ID, false); err != nil || len(fs) != 1 {
		t.Fatal("the office does not see the file", fs, err)
	}
	inner, err := s.UploadFile(in, who, c.ID, "inner.txt", []byte("inner"))
	if err != nil {
		t.Fatal(err)
	}
	answer, err := s.UploadFile(in, who, c.ID, "answer.txt", []byte("answer"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetFileClass(in, who, answer.ID, "public"); err != nil {
		t.Fatal(err)
	}
	if p, err = s.Track(ctx, r.Code); err != nil || len(p.Files) != 1 || p.Files[0].ID != answer.ID {
		t.Fatal(p, err)
	}
	if _, _, err := s.TrackFile(ctx, r.Code, inner.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("an inner document left the office", err)
	}
	if _, b, err := s.TrackFile(ctx, r.Code, answer.ID); err != nil || string(b) != "answer" {
		t.Fatal(string(b), err)
	}
	if _, err := s.TrackUpload(ctx, r.Code, "b.txt", []byte("more")); err == nil {
		t.Fatal("a file was taken while nothing was asked")
	}
	// sent back, answered, finished
	if _, err := s.SendBack(in, who, w.ID, "t", "The letter is missing a date"); err != nil {
		t.Fatal(err)
	}
	if p, err = s.Track(ctx, r.Code); err != nil || len(p.Steps) != 1 || p.Steps[0].Note != "The letter is missing a date" || p.Steps[0].Data["name"] != "Somsri" || p.Steps[0].Data["secret"] != nil {
		t.Fatalf("%+v %v", p, err)
	}
	more, err := s.TrackUpload(ctx, r.Code, "b.txt", []byte("more"))
	if err != nil {
		t.Fatal(err)
	}
	d := p.Steps[0].Data
	d["letter"] = append(ref, map[string]any{"id": more.ID, "name": more.Name, "size": float64(more.Size)})
	if p, err = s.TrackSend(ctx, r.Code, p.Steps[0].ID, d); err != nil || len(p.Steps) != 0 {
		t.Fatal(p, err)
	}
	w = inbox(t, s, in, who, c.ID)[0]
	if _, err := s.TrackSend(ctx, r.Code, w.ID, map[string]any{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("work of the office was done from outside", err)
	}
	if err := s.TrackConsent(ctx, r.Code, "news", false); err != nil {
		t.Fatal(err)
	}
	if err := s.TrackAsk(ctx, r.Code, "copy", "What do you have about me?"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim(in, who, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(in, who, w.ID, map[string]any{"secret": "fine"}); err != nil {
		t.Fatal(err)
	}
	if p, err = s.Track(ctx, r.Code); err != nil || p.Status != "completed" || p.Consents[0].Given || len(p.Matters) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	var mails []string
	ms, err := s.S.LeaseOutbox(ctx, now.Add(time.Hour), time.Minute, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.Kind == "email" && m.To == "somsri@example.test" {
			mails = append(mails, m.Subject)
			if strings.Contains(m.Subject+m.Body, "Somsri") {
				t.Fatal("a letter says more than the number", m.Body)
			}
		}
	}
	if len(mails) != 3 {
		t.Fatal(mails)
	}
	// nobody signs in under such a name
	if !app.Reserved(c.CreatedBy) {
		t.Fatal(c.CreatedBy)
	}
}
