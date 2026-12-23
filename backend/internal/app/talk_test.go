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

func TestTalk(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "officer1": {"officer"}, "chief1": {"chief"}, "far": {"stranger"}})
	k.form("grant", `[{"key":"title","label":"Title","type":"text"}]`)
	k.publish("pay", payFlow, nil)
	k.closed("pay", "clerk", "officer")
	_, err := k.s.SaveAccessPolicy(k.ctx, sysAdmin, &store.AccessPolicy{Role: "chief", Entries: []store.AccessEntry{{Target: "case:pay", Level: "view"}}})
	k.ok(err)
	chief, far := app.Actor{ID: "chief1", Roles: []string{"chief"}}, app.Actor{ID: "far", Roles: []string{"stranger"}}
	c := k.start(clerk, "pay", nil).ID
	k.must(clerk, c, "ask", nil)

	file, err := k.s.UploadFile(k.ctx, officer, "", "inner.txt", []byte("inner"))
	k.ok(err)
	p, err := k.s.Say(k.ctx, officer, c, app.TalkIn{Text: "is this right?", To: []string{"chief1"}, Files: []store.FileRef{{ID: file.ID}}})
	k.ok(err)
	if len(p.List) != 1 || p.List[0].Open || p.List[0].Files[0].Name != "inner.txt" || !p.Share {
		t.Fatalf("%+v", p)
	}
	inner := p.List[0].ID
	if x := k.told("chief1", "mention"); len(x) != 1 || !strings.HasSuffix(x[0].Link, "?tab=talk") || strings.Contains(x[0].Title, "right") {
		t.Fatalf("%+v", x)
	}
	// the requester sees neither the internal message nor its file
	if p, err = k.s.TalkPage(k.ctx, clerk, c); err != nil || len(p.List) != 0 || !p.Write || !p.Requester || p.Share {
		t.Fatalf("%+v %v", p, err)
	}
	if fs, err := k.s.CaseFiles(k.ctx, clerk, c, false); err != nil || len(fs) != 0 {
		t.Fatal(fs, err)
	}
	if _, _, err := k.s.OpenFile(k.ctx, clerk, file.ID, "", "download", ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if _, _, err := k.s.OpenFile(k.ctx, chief, file.ID, "", "download", ""); err != nil {
		t.Fatal(err)
	}
	if k.s.TalkCount(k.ctx, clerk, k.get(c)) != 0 || k.s.TalkCount(k.ctx, chief, k.get(c)) != 1 {
		t.Fatal("counts")
	}
	if _, err = k.s.Say(k.ctx, clerk, c, app.TalkIn{Text: "x", Reply: inner}); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	// named in a message: may answer although they only read cases
	if p, err = k.s.Say(k.ctx, chief, c, app.TalkIn{Text: "yes", Reply: inner}); err != nil || p.List[1].Reply != inner || len(k.told("officer1", "mention")) != 1 {
		t.Fatal(err)
	}
	for what, in := range map[string]app.TalkIn{"nothing": {}, "an open answer to an internal message": {Text: "x", Reply: inner, Open: true}, "somebody who may not open the case": {Text: "x", To: []string{"far"}},
		"the requester in an internal message": {Text: "x", To: []string{"c1"}}, "a file that is somewhere already": {Files: []store.FileRef{{ID: file.ID}}}} {
		if _, err := k.s.Say(k.ctx, officer, c, in); err == nil {
			t.Error("accepted ", what)
		}
	}
	if _, err := k.s.TalkPage(k.ctx, far, c); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := k.s.Say(k.ctx, far, c, app.TalkIn{Text: "x"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}

	// open to the requester, who answers; whoever has the work hears of it
	p, err = k.s.Say(k.ctx, officer, c, app.TalkIn{Text: "please explain", Open: true})
	k.ok(err)
	open := p.List[len(p.List)-1].ID
	if len(k.told("c1", "mention")) != 1 {
		t.Fatal("the requester was not told")
	}
	if p, err = k.s.Say(k.ctx, clerk, c, app.TalkIn{Text: "because", Reply: open}); err != nil || len(p.List) != 2 || !p.List[1].Open || !p.List[1].Asked || len(k.told("officer1", "mention")) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err = k.s.Unsay(k.ctx, clerk, c, open); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("took back what somebody else wrote", err)
	}
	if p, err = k.s.Unsay(k.ctx, officer, c, inner); err != nil || p.List[0].Text != "" || p.List[0].Removed == nil || len(p.List[0].Files) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, _, err := k.s.OpenFile(k.ctx, chief, file.ID, "", "download", ""); err == nil {
		t.Fatal("the file is still there")
	}
}

func TestTalkFromOutside(t *testing.T) {
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { now = now.Add(time.Millisecond); return now } // the order is told by the time
	publicApp(t, s, ctx)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	send := func() (string, *store.Case) {
		t.Helper()
		f, err := s.PublicForm(ctx, "front", "ask")
		ok(err)
		r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "Somsri", "agree": false})
		ok(err)
		cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: r.Number})
		ok(err)
		return r.Code, cs[0]
	}
	code, c := send()
	in, err := s.EnterApp(ctx, s.ExpandActor(ctx, clerk), "front", false)
	ok(err)
	who := s.ExpandActor(in, clerk)
	if _, err := s.Say(in, who, c.ID, app.TalkIn{Text: "hello", Open: true}); err == nil {
		t.Fatal("written to somebody who does not read it")
	}
	_, err = s.Say(in, who, c.ID, app.TalkIn{Text: "INNER"})
	ok(err)
	if p, err := s.Track(ctx, code); err != nil || p.Talk != nil {
		t.Fatal(p.Talk, err)
	}
	if err := s.TrackSay(ctx, code, "hello", nil); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	// the builder allows it
	v, err := s.S.GetVersion(ctx, c.VersionID)
	ok(err)
	v.Model.PublicTalk = true
	ok(s.S.PutVersion(ctx, v))
	inner, err := s.UploadFile(in, who, "", "inner.txt", []byte("inner"))
	ok(err)
	_, err = s.Say(in, who, c.ID, app.TalkIn{Text: "INNER too", Files: []store.FileRef{{ID: inner.ID}}})
	ok(err)
	doc, err := s.UploadFile(in, who, "", "form.txt", []byte("form"))
	ok(err)
	_, err = s.Say(in, who, c.ID, app.TalkIn{Text: "please look", Open: true, Files: []store.FileRef{{ID: doc.ID}}})
	ok(err)
	p, err := s.Track(ctx, code)
	if err != nil || len(p.Talk) != 1 || p.Talk[0].Text != "please look" || p.Talk[0].Mine || len(p.Files) != 0 {
		t.Fatalf("%+v %v", p.Talk, err)
	}
	if _, b, err := s.TrackFile(ctx, code, doc.ID); err != nil || string(b) != "form" {
		t.Fatal(string(b), err)
	}
	if _, _, err := s.TrackFile(ctx, code, inner.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	mine, err := s.TrackUpload(ctx, code, "mine.txt", []byte("mine"))
	ok(err)
	ok(s.TrackSay(ctx, code, "here it is", []store.FileRef{{ID: mine.ID}}))
	if err := s.TrackSay(ctx, code, "", []store.FileRef{{ID: inner.ID}}); err == nil {
		t.Fatal("a file of the office was taken")
	}
	page, err := s.TalkPage(in, who, c.ID)
	if err != nil || len(page.List) != 4 || !page.List[3].Asked || page.List[3].Name != "" {
		t.Fatalf("%+v %v", page, err)
	}
	other, _ := send()
	if _, _, err := s.TrackFile(ctx, other, doc.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("a file of another request", err)
	}
}
