package app

// Who is told: the messages a case type sends by itself when a step is done,
// a decision falls, a stage begins or a case ends. Everybody gets the words
// with the values they may see themselves, and nobody hears of a case they
// could not open.

import (
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const maxTold = 300 // people per message

func lastBy(h []engine.HistoryEntry) string {
	for _, x := range slices.Backward(h) {
		if x.By != "" {
			return x.By
		}
	}
	return ""
}

func (s *Service) notices(ctx context.Context, c *store.Case) (*store.Version, []store.Notice) {
	if c.Test {
		return nil, nil
	}
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil || v.Model == nil {
		return nil, nil
	}
	return v, v.Model.Notices
}

// tellStep sends what belongs to a step that somebody has done. A step of
// several people is done when the last answer that counts is in.
func (s *Service) tellStep(ctx context.Context, by Actor, c *store.Case, p *bpmn.Process, w *store.Work) {
	v, ns := s.notices(ctx, c)
	if len(ns) == 0 || slices.ContainsFunc(c.Instance.Tokens, func(t *engine.Token) bool { return t.Node == w.Node }) {
		return
	}
	yes, decided := c.Instance.Vars[decisionField(p, w.Node)].(bool)
	s.tell(ctx, by.ID, c, v, p, w.Node, func(n store.Notice) bool {
		return n.Step == w.Node && (n.When == "done" || decided && (n.When == "yes" && yes || n.When == "no" && !yes))
	})
}

func (s *Service) tellBack(ctx context.Context, by Actor, c *store.Case, p *bpmn.Process, w *store.Work) {
	if v, ns := s.notices(ctx, c); len(ns) > 0 {
		s.tell(ctx, by.ID, c, v, p, w.Node, func(n store.Notice) bool { return n.When == "back" && n.Step == w.Node })
	}
}

// tellMoved sends what belongs to a new stage and to the end of a case. Who
// asked for something hears how it ended unless the case type says otherwise.
func (s *Service) tellMoved(ctx context.Context, c *store.Case, p *bpmn.Process, from string, over bool, by string) {
	if c.Stage == from && !over {
		return
	}
	v, _ := s.notices(ctx, c)
	if c.Test {
		return
	}
	st := theStage(v, c.Stage)
	came := c.Stage != from
	if c.Instance.Status == engine.Cancelled && st != nil && st.Kind == "resolution" {
		st, came = nil, false // given up: it only lies there, and did not end that way
	}
	if v != nil {
		s.tell(ctx, by, c, v, p, "", func(n store.Notice) bool {
			return n.When == "stage" && came && n.Stage == c.Stage || n.When == "closed" && over
		})
	}
	who := requesterOf(c)
	if !over || who == by || c.ParentID != "" || strings.HasPrefix(who, webPrefix) || v != nil && v.Model.QuietResult || s.tellsRequester(ctx, c) {
		return
	}
	th, en := "ดำเนินการเสร็จแล้ว", "finished"
	if c.Instance.Status == engine.Cancelled {
		th, en = "ยุติเรื่องแล้ว", "closed"
	}
	if st != nil && st.Kind == "resolution" {
		th, en = st.Name, st.Name
	}
	s.send(ctx, who, "result", store.Text{Th: c.Number + " · " + th, En: c.Number + " · " + en}, store.Text{}, caseLink(c), nil)
}

func theStage(v *store.Version, key string) *store.Stage {
	if v != nil && v.Model != nil {
		for i := range v.Model.Stages {
			if v.Model.Stages[i].Key == key {
				return &v.Model.Stages[i]
			}
		}
	}
	return nil
}

func caseLink(c *store.Case) string { return appLink(c.App, "/cases/"+c.ID) }

// tellsRequester: the builder wrote the message about the end themselves.
func (s *Service) tellsRequester(ctx context.Context, c *store.Case) bool {
	_, ns := s.notices(ctx, c)
	web := strings.HasPrefix(c.CreatedBy, webPrefix) // reached by e-mail only
	return slices.ContainsFunc(ns, func(n store.Notice) bool {
		return n.When == "closed" && (n.Mail || !web) && slices.ContainsFunc(n.To, func(t store.NoticeTo) bool { return t.Kind == "requester" })
	})
}

func (s *Service) tell(ctx context.Context, by string, c *store.Case, v *store.Version, p *bpmn.Process, node string, fits func(store.Notice) bool) {
	for _, n := range v.Model.Notices {
		if !fits(n) {
			continue
		}
		var mail *store.Text
		for _, x := range s.reached(ctx, c, n) {
			if x.User == by || x.Skip != "" {
				continue
			}
			title, body := s.wording(ctx, c, v, p, node, n, x.User)
			if n.Mail {
				mail = &title
			}
			s.send(ctx, x.User, "notice", title, body, caseLink(c), mail)
		}
	}
}

// Told is one person a message goes to, or why it does not.
type Told struct {
	User  string `json:"-"`
	Name  string `json:"name"`
	Why   string `json:"why"`            // the kind of NoticeTo
	Email bool   `json:"email"`          // has an address
	Skip  string `json:"skip,omitempty"` // "access": may not open the case
}

// reached finds the people a message goes to, each once.
func (s *Service) reached(ctx context.Context, c *store.Case, n store.Notice) []Told {
	users, _ := s.S.ListUsers(ctx)
	out, seen := []Told{}, map[string]bool{}
	add := func(user, why string) {
		if user == "" || seen[user] || len(out) >= maxTold {
			return
		}
		seen[user] = true
		if strings.HasPrefix(user, webPrefix) {
			var v Visitor
			_ = s.S.GetDoc(ctx, "visitor", user, &v)
			out = append(out, Told{User: user, Why: why, Email: v.Email != ""})
			return
		}
		i := slices.IndexFunc(users, func(u *store.UserProfile) bool { return u.ID == user })
		if i < 0 || !users[i].Works(s.Now()) {
			return
		}
		x := Told{User: user, Name: firstNonEmpty(users[i].Name, user), Why: why, Email: users[i].Email != ""}
		if c != nil && !s.Access(ctx, s.asActor(ctx, users[i]), c).Can("view") {
			x.Skip = "access"
		}
		out = append(out, x)
	}
	of := func(code, role, why string) {
		app := ""
		if c != nil {
			app = c.App
		}
		role = s.appRole(ctx, app, role)
		for _, u := range users {
			if (code == "" || strings.EqualFold(u.Organization, code)) && (role == "" || s.holds(ctx, u, role)) {
				add(u.ID, why)
			}
		}
	}
	for _, t := range n.To {
		switch t.Kind {
		case "requester":
			if c != nil {
				add(requesterOf(c), t.Kind)
			}
		case "step":
			add(s.relatedPerson(ctx, "step:"+t.Value, c), t.Kind)
		case "role":
			of("", t.Value, t.Kind)
		case "org":
			of(t.Value, t.Role, t.Kind)
		case "field":
			if c == nil || c.Instance == nil {
				continue
			}
			vals, many := c.Instance.Vars[t.Value].([]any)
			if !many {
				vals = []any{c.Instance.Vars[t.Value]}
			}
			for _, x := range vals {
				val := strOf(x)
				if m, ok := x.(map[string]any); ok {
					val = firstNonEmpty(strOf(m["id"]), strOf(m["value"]), strOf(m["code"]))
				}
				if val == "" {
					continue
				}
				if slices.ContainsFunc(users, func(u *store.UserProfile) bool { return u.ID == val }) {
					add(val, t.Kind)
				} else {
					of(val, t.Role, t.Kind)
				}
			}
		}
	}
	return out
}

func (s *Service) asActor(ctx context.Context, u *store.UserProfile) Actor {
	return s.ExpandActor(ctx, Actor{ID: u.ID, Name: u.Name, Roles: u.Roles})
}

// noticeOwn are the places every message may use besides the case data.
var noticeOwn = []string{"case.number", "case.title", "case.stage", "case.step", "org.name"}

// wording fills in a message for one person. What they may not see, what is
// sensitive and what was only given with consent stays out, and a letter to
// somebody outside has the number only: the rest is behind their code.
func (s *Service) wording(ctx context.Context, c *store.Case, v *store.Version, p *bpmn.Process, node string, n store.Notice, user string) (title, body store.Text) {
	outside := strings.HasPrefix(user, webPrefix)
	own := map[string]string{"case.number": c.Number, "case.title": c.Title, "org.name": s.orgName(ctx)}
	if x := theStage(v, c.Stage); x != nil {
		own["case.stage"] = x.Name
		if user == c.OpenedBy() {
			own["case.stage"], _ = publicStage(x, x.Name)
		}
	}
	if x := p.Nodes[node]; x != nil {
		own["case.step"] = x.Name
	}
	vals := map[string]string{}
	keys := letterKeys(strings.Join([]string{n.Subject.Th, n.Subject.En, n.Body.Th, n.Body.En}, "\n"))
	if outside {
		own["case.title"], own["case.step"] = "", ""
	} else if slices.ContainsFunc(keys, func(k string) bool { return !contains(noticeOwn, k) }) {
		vars, fv := map[string]any{}, FieldView{}
		if u, err := s.S.GetUser(ctx, user); err == nil {
			vars, fv = s.redactVars(ctx, s.asActor(ctx, u), c, c.Instance.Vars, "", false)
		}
		loc := s.localZone(ctx)
		for _, f := range s.NamedFields(ctx, c, vars, s.ShownFields(ctx, v, nil)) {
			if contains(keys, f.Key) && !fv.Hidden[f.Key] && !emptyValue(vars[f.Key]) && s.tellable(ctx, f) {
				vals[f.Key] = s.letterText(ctx, f, vars[f.Key], loc)
			}
		}
	}
	fill := func(t string) string {
		return strings.TrimSpace(letterSlot.ReplaceAllStringFunc(t, func(m string) string {
			k := letterSlot.FindStringSubmatch(m)[1]
			if x, ok := own[k]; ok {
				return x
			}
			return firstNonEmpty(vals[k], "—")
		}))
	}
	line := func(t store.Text) store.Text {
		return store.Text{Th: cut(strings.Join(strings.Fields(fill(t.Th)), " "), 300), En: cut(strings.Join(strings.Fields(fill(t.En)), " "), 300)}
	}
	return line(n.Subject), store.Text{Th: fill(n.Body.Th), En: fill(n.Body.En)}
}

// tellable: a value may be written into messages, which are copies nobody
// can take back.
func (s *Service) tellable(ctx context.Context, f store.DataField) bool {
	if f.Type == "file" || f.Personal == "sensitive" {
		return false
	}
	if f.Purpose == "" {
		return true
	}
	p, err := s.purpose(ctx, f.Purpose)
	return err == nil && p.Basis != "consent"
}

// send tells one person in the system and, with mail, in the words of the
// message by e-mail. Without mail the usual e-mail of the kind goes out,
// except for messages of a case type: those say themselves whether.
func (s *Service) send(ctx context.Context, user, kind string, title, body store.Text, link string, mail *store.Text) {
	if strings.HasPrefix(user, webPrefix) {
		var v Visitor
		if mail == nil || s.S.GetDoc(ctx, "visitor", user, &v) != nil || v.Email == "" {
			return
		}
		_ = s.queueMail(ctx, []string{v.Email}, title.In(v.Lang), body.In(v.Lang)+"\n\n"+s.visitorURL(ctx, &v), nil)
		return
	}
	n := &store.Notification{ID: id.New(), User: user, At: s.Now(), Kind: kind, Title: title.String(), Body: body.String(), TitleEn: title.En, BodyEn: body.En, Link: link}
	if x, ok := strings.CutPrefix(link, "/a/"); ok {
		n.App, _, _ = strings.Cut(x, "/")
	}
	_ = s.S.AddNotification(ctx, n)
	u, err := s.S.GetUser(ctx, user)
	if err != nil || u.Email == "" || kind == "notice" && mail == nil {
		return
	}
	if mail == nil {
		if subject, text, ok := s.mailWords(ctx, mailKind(kind, "other"), "", map[string]string{"title": title.String(), "link": s.webURL(ctx, link), "name": u.Name}); ok {
			_ = s.queueMail(ctx, []string{u.Email}, subject, text, nil)
		}
		return
	}
	both := func(t store.Text, sep string) string { // nobody knows the language of a colleague
		if t.En == "" || t.En == t.Th {
			return t.String()
		}
		return strings.TrimPrefix(t.Th+sep+t.En, sep)
	}
	_ = s.queueMail(ctx, []string{u.Email}, both(title, " / "), strings.TrimSpace(both(body, "\n\n")+"\n\n"+s.webURL(ctx, link)), nil)
}

// NoticePreview is who would be told and in what words.
type NoticePreview struct {
	People []Told     `json:"people"`
	Open   []string   `json:"open"` // kinds of people only a case can name
	Title  store.Text `json:"title"`
	Body   store.Text `json:"body"`
	Case   string     `json:"case,omitempty"`
}

// PreviewNotice tries a message of a draft, with a case when one is named.
// The words are filled in as the builder themselves would get them.
func (s *Service) PreviewNotice(ctx context.Context, by Actor, vid string, n store.Notice, caseID string) (*NoticePreview, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return nil, err
	}
	out := &NoticePreview{Open: []string{}, Title: n.Subject, Body: n.Body}
	var c *store.Case
	if caseID != "" {
		if c, err = s.S.GetCase(ctx, caseID); err != nil {
			return nil, err
		}
		if c.ProcessKey != v.ProcessKey || !s.Access(ctx, by, c).Can("view") {
			return nil, ErrForbidden
		}
		p, _, err := s.Process(ctx, vid)
		if err != nil {
			return nil, err
		}
		x := *c
		if n.When == "stage" {
			x.Stage = n.Stage
		}
		out.Case = c.Number
		out.Title, out.Body = s.wording(ctx, &x, v, p, n.Step, n, by.ID)
	} else {
		for _, t := range n.To {
			if t.Kind == "requester" || t.Kind == "field" || t.Kind == "step" {
				out.Open = append(out.Open, t.Kind)
			}
		}
	}
	out.People = s.reached(ctx, c, n)
	return out, nil
}
