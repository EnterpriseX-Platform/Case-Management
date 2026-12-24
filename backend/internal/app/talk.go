package app

// The discussion on a case: messages with answers, people who are told, and
// files. A message is internal unless its writer lets the requester read it.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const maxTalk = 2000 // messages per case

// Talk is one message as it is kept (doc "talk", key case|time|id).
type Talk struct {
	ID      string          `json:"id"`
	At      time.Time       `json:"at"`
	By      string          `json:"by"`
	Reply   string          `json:"reply,omitempty"` // the message it answers
	Text    string          `json:"text,omitempty"`
	Open    bool            `json:"open,omitempty"` // the requester may read it
	To      []string        `json:"to,omitempty"`   // people it was meant for
	Files   []store.FileRef `json:"files,omitempty"`
	Removed *time.Time      `json:"removed,omitempty"`
}

func (x *Talk) key(caseID string) string {
	return caseID + "|" + x.At.UTC().Format("20060102150405.000000") + "|" + x.ID
}

// TalkView is a message as somebody reads it.
type TalkView struct {
	*Talk
	Name    string   `json:"name"`
	ToNames []string `json:"toNames,omitempty"`
	Mine    bool     `json:"mine,omitempty"`
	Asked   bool     `json:"asked,omitempty"` // written by the requester
}

// TalkPage is the discussion of a case for one person.
type TalkPage struct {
	List  []TalkView `json:"list"`
	Write bool       `json:"write"`
	// Share: the writer may let the requester read a message; a requester's
	// own messages are always open.
	Share     bool `json:"share"`
	Requester bool `json:"requester"`
}

// TalkIn is a new message.
type TalkIn struct {
	Text  string          `json:"text"`
	Reply string          `json:"reply"`
	Open  bool            `json:"open"`
	To    []string        `json:"to"`
	Files []store.FileRef `json:"files"`
}

func askedFor(c *store.Case, user string) bool { return user == c.OpenedBy() || user == requesterOf(c) }

// onlyOpen: the person reads the discussion as the one who asked for the
// case, so what the office says among itself is not for them.
func onlyOpen(by Actor, c *store.Case) bool { return askedFor(c, by.ID) && !superuser(by) }

// publicTalk: the case type lets people outside take part.
func (s *Service) publicTalk(ctx context.Context, c *store.Case) bool {
	v, err := s.S.GetVersion(ctx, c.VersionID)
	return err == nil && v.Model != nil && v.Model.PublicTalk
}

func (s *Service) talkOf(ctx context.Context, by Actor, c *store.Case) ([]*Talk, error) {
	all, err := docs[Talk](ctx, s, "talk", c.ID+"|")
	if onlyOpen(by, c) {
		all = slices.DeleteFunc(all, func(x *Talk) bool { return !x.Open })
	}
	return all, err
}

func (s *Service) mayTalk(ctx context.Context, by Actor, c *store.Case, all []*Talk) bool {
	if c.Erased != nil {
		return false
	}
	return askedFor(c, by.ID) || s.Access(ctx, by, c).Can("work") || s.participant(ctx, by, c.ID) ||
		slices.ContainsFunc(all, func(x *Talk) bool { return contains(x.To, by.ID) })
}

// TalkCount is how many messages somebody may read.
func (s *Service) TalkCount(ctx context.Context, by Actor, c *store.Case) int {
	all, _ := s.talkOf(ctx, by, c)
	return len(slices.DeleteFunc(all, func(x *Talk) bool { return x.Removed != nil }))
}

func (s *Service) TalkPage(ctx context.Context, by Actor, caseID string) (*TalkPage, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	return s.talkPage(ctx, by, c)
}

func (s *Service) talkPage(ctx context.Context, by Actor, c *store.Case) (*TalkPage, error) {
	all, err := s.talkOf(ctx, by, c)
	if err != nil {
		return nil, err
	}
	web := strings.HasPrefix(c.CreatedBy, webPrefix)
	out := &TalkPage{List: []TalkView{}, Write: s.mayTalk(ctx, by, c, all), Requester: onlyOpen(by, c)}
	out.Share = !out.Requester && (!web || s.publicTalk(ctx, c))
	for _, x := range all {
		v := TalkView{Talk: x, Mine: x.By == by.ID, Asked: askedFor(c, x.By)}
		if !strings.HasPrefix(x.By, webPrefix) {
			v.Name = s.nameOf(ctx, x.By)
		}
		for _, u := range x.To {
			v.ToNames = append(v.ToNames, s.nameOf(ctx, u))
		}
		out.List = append(out.List, v)
	}
	return out, nil
}

// Say adds a message to the discussion and tells whom it concerns.
func (s *Service) Say(ctx context.Context, by Actor, caseID string, in TalkIn) (*TalkPage, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	if err := s.say(ctx, by, c, in); err != nil {
		return nil, err
	}
	return s.talkPage(ctx, by, c)
}

func (s *Service) say(ctx context.Context, by Actor, c *store.Case, in TalkIn) error {
	in.Text = strings.TrimSpace(in.Text)
	switch {
	case in.Text == "" && len(in.Files) == 0:
		return invalid("write something first")
	case len([]rune(in.Text)) > 5000:
		return invalid("a message has at most 5000 letters")
	case len(in.To) > 30 || len(in.Files) > 10:
		return invalid("at most 30 people and 10 files per message")
	}
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "talk "+c.ID); err != nil {
			return err
		}
		all, err := s.talkOf(ctx, by, c)
		if err != nil {
			return err
		}
		if !s.mayTalk(ctx, by, c, all) {
			return ErrForbidden
		}
		if len(all) >= maxTalk {
			return invalid("this discussion is full")
		}
		web := strings.HasPrefix(c.CreatedBy, webPrefix)
		x := &Talk{ID: id.New(), At: s.Now(), By: by.ID, Text: in.Text, Open: in.Open || onlyOpen(by, c), Files: in.Files}
		if x.Open && web && !s.publicTalk(ctx, c) {
			return invalid("in cases of this type the requester does not read the discussion")
		}
		var root *Talk
		if in.Reply != "" {
			i := slices.IndexFunc(all, func(y *Talk) bool { return y.ID == in.Reply })
			if i < 0 {
				return store.ErrNotFound
			}
			root = all[i]
			if root.Reply != "" { // an answer to an answer stands under the same message
				i = slices.IndexFunc(all, func(y *Talk) bool { return y.ID == root.Reply })
				if i < 0 {
					return store.ErrNotFound
				}
				root = all[i]
			}
			if x.Open && !root.Open {
				return invalid("the requester cannot read the message this answers")
			}
			x.Reply = root.ID
		}
		for _, u := range in.To {
			if u == by.ID || contains(x.To, u) {
				continue
			}
			p, err := s.S.GetUser(ctx, u)
			if err != nil || !p.Works(s.Now()) {
				return invalid("%s is not here any more", u)
			}
			if !s.Access(ctx, s.asActor(ctx, p), c).Can("view") {
				return invalid("%s may not open this case", firstNonEmpty(p.Name, u))
			}
			if !x.Open && onlyOpen(s.asActor(ctx, p), c) {
				return invalid("%s is the requester and cannot read internal messages", firstNonEmpty(p.Name, u))
			}
			x.To = append(x.To, u)
		}
		if err := s.takeTalkFiles(ctx, by, c, x); err != nil {
			return err
		}
		if err := s.S.PutDoc(ctx, "talk", x.key(c.ID), x); err != nil {
			return err
		}
		// what was written stays out of the trail: it can be taken back
		if err := s.auditCase(ctx, by, "case.talk", c, map[string]any{"message": x.ID, "open": x.Open, "to": x.To, "files": len(x.Files)}); err != nil {
			return err
		}
		if !c.Test {
			s.tellTalk(ctx, by, c, x, root, all)
		}
		return nil
	})
}

// takeTalkFiles attaches what the writer has just uploaded; a file of
// anybody else, or one that belongs somewhere already, cannot be taken.
func (s *Service) takeTalkFiles(ctx context.Context, by Actor, c *store.Case, x *Talk) error {
	if len(x.Files) == 0 {
		return nil
	}
	fs, err := s.files()
	if err != nil {
		return err
	}
	for i, r := range x.Files {
		f, err := fs.GetFile(ctx, r.ID)
		if err != nil {
			return err
		}
		if f.UploadedBy != by.ID || f.CaseID != "" || f.Owner != "" || f.Deleted {
			return ErrForbidden
		}
		f.CaseID = c.ID
		if err := fs.PutFile(ctx, f); err != nil {
			return err
		}
		x.Files[i] = store.FileRef{ID: f.ID, Name: f.Name, Size: f.Size}
	}
	s.markStale(ctx, c.ID)
	return nil
}

// tellTalk: people named in a message, whoever wrote what it answers, the
// requester of what they may read, and of a requester's message whoever has
// the case now.
func (s *Service) tellTalk(ctx context.Context, by Actor, c *store.Case, x, root *Talk, all []*Talk) {
	people := slices.Clone(x.To)
	if root != nil {
		people = append(people, root.By)
	}
	if onlyOpen(by, c) {
		ws, _ := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkClaimed}})
		for _, w := range ws {
			people = append(people, w.Assignee)
		}
		for _, y := range all {
			if y.Open {
				people = append(people, y.By)
			}
		}
	} else if x.Open {
		people = append(people, c.OpenedBy(), requesterOf(c))
	}
	slices.Sort(people)
	name := s.nameOf(ctx, by.ID)
	if strings.HasPrefix(by.ID, webPrefix) {
		name = "ผู้ยื่นเรื่อง"
	}
	for _, u := range slices.Compact(people) {
		if u == "" || u == by.ID {
			continue
		}
		if strings.HasPrefix(u, webPrefix) {
			s.mailVisitor(ctx, u, "news")
			continue
		}
		p, err := s.S.GetUser(ctx, u)
		if err != nil || !p.Works(s.Now()) || !s.Access(ctx, s.asActor(ctx, p), c).Can("view") || !x.Open && onlyOpen(s.asActor(ctx, p), c) {
			continue
		}
		s.send(ctx, u, "mention", store.Text{Th: fmt.Sprintf("%s · %s เขียนข้อความในเรื่องนี้", c.Number, name), En: fmt.Sprintf("%s · %s wrote a message", c.Number, name)}, store.Text{}, caseLink(c)+"?tab=talk", nil)
	}
}

// Unsay takes a message back: its text and files go, that there was one stays.
func (s *Service) Unsay(ctx context.Context, by Actor, caseID, talkID string) (*TalkPage, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	err = s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "talk "+c.ID); err != nil {
			return err
		}
		all, err := s.talkOf(ctx, by, c)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(x *Talk) bool { return x.ID == talkID && x.Removed == nil })
		if i < 0 {
			return store.ErrNotFound
		}
		x := all[i]
		if x.By != by.ID || c.Erased != nil {
			return ErrForbidden
		}
		if len(x.Files) > 0 {
			ids := []string{}
			for _, f := range x.Files {
				ids = append(ids, f.ID)
			}
			if _, err := s.destroyFiles(ctx, by, c.ID, ids, "the message was taken back"); err != nil {
				return err
			}
		}
		now := s.Now()
		x.Text, x.Files, x.To, x.Removed = "", nil, nil, &now
		if err := s.S.PutDoc(ctx, "talk", x.key(c.ID), x); err != nil {
			return err
		}
		return s.auditCase(ctx, by, "case.untalk", c, map[string]any{"message": x.ID})
	})
	if err != nil {
		return nil, err
	}
	return s.talkPage(ctx, by, c)
}

// secretTalkFiles are the files of internal messages, for a requester.
func (s *Service) secretTalkFiles(ctx context.Context, by Actor, c *store.Case, out map[string]bool) {
	if !onlyOpen(by, c) {
		return
	}
	all, _ := docs[Talk](ctx, s, "talk", c.ID+"|")
	for _, x := range all {
		for _, f := range x.Files {
			if !x.Open {
				out[f.ID] = true
			}
		}
	}
}

func (s *Service) forgetTalk(ctx context.Context, caseID string) error {
	all, err := docs[Talk](ctx, s, "talk", caseID+"|")
	if err != nil {
		return err
	}
	for _, x := range all {
		if err := s.S.DeleteDoc(ctx, "talk", x.key(caseID)); err != nil {
			return err
		}
	}
	return nil
}

// ---- for who sent the case in from the web

// PublicTalk is a message as who sent the case in reads it: the office
// answers, not a person.
type PublicTalk struct {
	ID    string      `json:"id"`
	At    time.Time   `json:"at"`
	Mine  bool        `json:"mine"`
	Reply string      `json:"reply,omitempty"`
	Text  string      `json:"text"`
	Gone  bool        `json:"gone,omitempty"`
	Files []PublicDoc `json:"files,omitempty"`
}

func (s *Service) webTalk(ctx context.Context, by Actor, c *store.Case) ([]PublicTalk, error) {
	if !s.publicTalk(ctx, c) {
		return nil, nil
	}
	all, err := s.talkOf(ctx, by, c)
	out := []PublicTalk{}
	for _, x := range all {
		p := PublicTalk{ID: x.ID, At: x.At, Mine: x.By == by.ID, Reply: x.Reply, Text: x.Text, Gone: x.Removed != nil}
		for _, f := range x.Files {
			p.Files = append(p.Files, PublicDoc{ID: f.ID, Name: f.Name, Size: f.Size, At: x.At})
		}
		out = append(out, p)
	}
	return out, err
}

// TrackSay is Say for who sent the case in and holds its code.
func (s *Service) TrackSay(ctx context.Context, code, text string, files []store.FileRef) error {
	ctx, by, _, c, err := s.byCode(ctx, code)
	if err != nil {
		return err
	}
	if !s.publicTalk(ctx, c) {
		return ErrForbidden
	}
	return s.say(ctx, by, c, TalkIn{Text: text, Open: true, Files: files})
}
