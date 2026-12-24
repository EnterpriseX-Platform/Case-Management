package app

// What an account of the public holds: the requests sent while signed in or
// taken in by their code, and forms begun and not sent. Every request keeps
// the identity it was sent under ("visitor"); the account only holds links
// to them ("sitecase", key account/case). So a code goes on working, and an
// account that is closed takes nothing with it.

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

type siteCase struct {
	Account string    `json:"account"`
	Case    string    `json:"case"`
	User    string    `json:"user"` // the visitor who sent it
	App     string    `json:"app"`
	Process string    `json:"process"`
	At      time.Time `json:"at"`
}

func siteCaseKey(account, caseID string) string { return account + "/" + caseID }

// ByAccount stands where a code would, for a request of the account ctx
// names. No code looks like it, and without an account it opens nothing.
func ByAccount(caseID string) string { return accountPass + caseID }

const accountPass = "case:"

// passOf is who sent the request a code or an account opens.
func (s *Service) passOf(ctx context.Context, code string) (user string, err error) {
	if id, ok := strings.CutPrefix(code, accountPass); ok {
		var x siteCase
		if acc := outsiderOf(ctx); acc == "" || strings.Contains(id, "/") {
			return "", ErrCode
		} else if err := s.S.GetDoc(ctx, "sitecase", siteCaseKey(acc, id), &x); err != nil {
			return "", err // not found: of nobody, or of somebody else
		}
		return x.User, nil
	}
	err = s.S.GetDoc(ctx, "visitcode", codeKey(code), &user)
	if isNotFound(err) {
		err = ErrCode
	}
	return user, err
}

// keepInAccount links a request to an account; v is written by the caller.
func (s *Service) keepInAccount(ctx context.Context, account string, v *Visitor) error {
	v.Account = account
	return s.S.PutDoc(ctx, "sitecase", siteCaseKey(account, v.Case), siteCase{Account: account, Case: v.Case, User: v.User, App: v.App, Process: v.Process, At: v.At})
}

// SiteRequest is one line of "my requests".
type SiteRequest struct {
	ID        string     `json:"id"`
	Number    string     `json:"number"`
	App       string     `json:"app"`
	AppID     string     `json:"appId,omitempty"`
	Process   string     `json:"process"`
	ProcessID string     `json:"processId,omitempty"`
	Service   store.Text `json:"service"`
	Title     store.Text `json:"title"`
	Status    string     `json:"status"`
	Stage     string     `json:"stage,omitempty"`
	StageEn   string     `json:"stageEn,omitempty"`
	Todo      bool       `json:"todo"` // something waits for the person
	UpdatedAt time.Time  `json:"updatedAt"`
}

type SiteBegun struct {
	Process   string    `json:"process"`
	ProcessID string    `json:"processId,omitempty"`
	AppID     string    `json:"appId,omitempty"`
	At        time.Time `json:"at"`
}

type MySite struct {
	Name     string        `json:"name"`
	Email    string        `json:"email"`
	Requests []SiteRequest `json:"requests"`
	Drafts   []SiteBegun   `json:"drafts"`
}

const siteRequestsMost = 200

// MySite is the first page of an account; app "" = of every site of the
// organisation.
func (s *Service) MySite(ctx context.Context, by Actor, app string) (*MySite, error) {
	o, err := s.outsider(ctx, by.ID)
	if err != nil || !by.Outside {
		return nil, ErrForbidden
	}
	out := &MySite{Name: o.Name, Email: o.Email, Requests: []SiteRequest{}, Drafts: []SiteBegun{}}
	links, err := docs[siteCase](ctx, s, "sitecase", by.ID+"/")
	if err != nil {
		return nil, err
	}
	slices.SortFunc(links, func(a, b *siteCase) int { return b.At.Compare(a.At) })
	names := s.processNames(ctx)
	apps, types := s.idsOf(ctx, store.KindApp), s.idsOf(ctx, store.KindProcess)
	titles := map[string]store.Text{}
	for _, o := range s.offers(ctx) {
		titles[o.App+"\x00"+o.Process] = o.Title
	}
	for _, l := range links {
		if app != "" && l.App != app || len(out.Requests) >= siteRequestsMost {
			continue
		}
		c, err := s.S.GetCase(ctx, l.Case)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		r := SiteRequest{ID: c.ID, Number: c.Number, App: l.App, AppID: apps.id[l.App], Process: l.Process, ProcessID: types.id[l.Process], Status: c.Status, UpdatedAt: c.UpdatedAt}
		if r.Service = titles[l.App+"\x00"+l.Process]; r.Service.String() == "" {
			r.Service = store.Text{Th: names[l.Process]}
		}
		r.Title = r.Service // what the office calls the case is its own affair
		if c.Erased == nil {
			who, cctx := webActor(l.User), engine.WithApp(ctx, l.App)
			st, _, _ := s.CaseOverview(cctx, who, c)
			version, _ := s.S.GetVersion(cctx, c.VersionID)
			for _, x := range st {
				if x.State == "current" {
					r.Stage, r.StageEn = publicStage(theStage(version, x.Key), x.Name)
				}
			}
			ws, err := s.visitorWork(cctx, who, c.ID)
			if err != nil {
				return nil, err
			}
			r.Todo = len(ws) > 0
		}
		out.Requests = append(out.Requests, r)
	}
	ds, err := docs[siteDraft](ctx, s, "sitedraft", by.ID+"/")
	for _, d := range ds {
		if app == "" || d.App == app {
			out.Drafts = append(out.Drafts, SiteBegun{Process: d.Process, ProcessID: types.id[d.Process], AppID: apps.id[d.App], At: d.At})
		}
	}
	return out, err
}

// ClaimCase takes a request that was sent without an account into one. A
// request is in one account at most: whoever took it first keeps it.
func (s *Service) ClaimCase(ctx context.Context, by Actor, app, code string) (string, error) {
	if !by.Outside {
		return "", ErrForbidden
	}
	if strings.HasPrefix(code, accountPass) {
		return "", ErrCode
	}
	user, err := s.passOf(ctx, code)
	if err != nil {
		return "", err
	}
	var v Visitor
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "ticket "+user); err != nil {
			return err
		}
		if err := s.S.GetDoc(ctx, "visitor", user, &v); err != nil {
			return err
		}
		switch {
		case v.Account == by.ID:
			return nil
		case v.Account != "":
			return conflict("this request is in another account already")
		case app != "" && v.App != app:
			return invalid("this code belongs to a request on another site of the organisation")
		}
		if err := s.keepInAccount(ctx, by.ID, &v); err != nil {
			return err
		}
		if err := s.S.PutDoc(ctx, "visitor", user, v); err != nil {
			return err
		}
		return s.audit(ctx, by, "outside.claim", "case", v.Case, map[string]any{"app": v.App})
	})
	return v.Case, err
}

// ---- forms begun and not sent

type siteDraft struct {
	App     string         `json:"app"`
	Process string         `json:"process"`
	Who     string         `json:"who"` // of the ticket: the files belong to it
	Data    map[string]any `json:"data"`
	At      time.Time      `json:"at"`
}

const draftMost = 1 << 20

func draftKey(account, app, process string) string { return account + "/" + app + "/" + process }

// SiteDraft is a form as it was left, with a ticket to go on with.
type SiteDraft struct {
	Data   map[string]any `json:"data"`
	Ticket string         `json:"ticket"`
	At     time.Time      `json:"at"`
}

func (s *Service) SiteDraft(ctx context.Context, by Actor, app, process string) (*SiteDraft, error) {
	if !by.Outside {
		return nil, ErrForbidden
	}
	ctx, _, _, err := s.publicPart(ctx, app, process)
	if err != nil {
		return nil, err
	}
	var d siteDraft
	if err := s.S.GetDoc(ctx, "sitedraft", draftKey(by.ID, app, process), &d); err != nil {
		return nil, err
	}
	return &SiteDraft{Data: d.Data, Ticket: s.ticketFor(ctx, d.Who), At: d.At}, nil
}

func (s *Service) KeepSiteDraft(ctx context.Context, by Actor, app, process, ticket string, data map[string]any) (*SiteDraft, error) {
	if !by.Outside {
		return nil, ErrForbidden
	}
	ctx, part, _, err := s.publicPart(ctx, app, process)
	if err != nil {
		return nil, err
	}
	who, err := s.visitor(ctx, ticket)
	if err != nil {
		return nil, err
	}
	if r, err := s.receipt(ctx, who); err != nil {
		return nil, err
	} else if r != nil {
		return nil, conflict("this form was sent already")
	}
	f, err := s.publicForm(ctx, part.VersionID)
	if err != nil {
		return nil, err
	}
	d := siteDraft{App: app, Process: process, Who: strings.TrimPrefix(who.ID, webPrefix), Data: onlyAsked(f, data), At: s.Now()}
	if b, err := json.Marshal(d.Data); err != nil || len(b) > draftMost {
		return nil, invalid("the form is too long to be kept")
	}
	return &SiteDraft{Data: d.Data, Ticket: s.ticketFor(ctx, d.Who), At: d.At}, s.S.PutDoc(ctx, "sitedraft", draftKey(by.ID, app, process), d)
}

func (s *Service) DropSiteDraft(ctx context.Context, by Actor, app, process string) error {
	if !by.Outside {
		return ErrForbidden
	}
	return s.S.DeleteDoc(ctx, "sitedraft", draftKey(by.ID, app, process))
}

// ticketFor is a ticket for a day, under a name that is known already.
func (s *Service) ticketFor(ctx context.Context, who string) string {
	x := who + "." + strconv.FormatInt(s.Now().Add(ticketLife).Unix(), 36)
	return x + "." + s.ticketSum(ctx, x)
}

// ---- personal data

// outsideData is what is kept of an account: who they are, what they sent
// in, and what they agreed to with each request.
func (s *Service) outsideData(ctx context.Context, by Actor, full bool) (*MyData, error) {
	o, err := s.outsider(ctx, by.ID)
	if err != nil {
		return nil, err
	}
	out := &MyData{Person: map[string]any{"name": o.Name, "email": o.Email}, Notices: []MyNotice{}, Consents: []MyConsent{}, Cases: []MyCase{}}
	links, err := docs[siteCase](ctx, s, "sitecase", by.ID+"/")
	if err != nil {
		return nil, err
	}
	names := s.processNames(ctx)
	for _, l := range links {
		x, err := s.MyData(ctx, webActor(l.User), false)
		if err != nil {
			return nil, err
		}
		for _, c := range x.Consents { // one line for each use, whatever the number of requests
			i := slices.IndexFunc(out.Consents, func(y MyConsent) bool { return y.App == c.App && y.Purpose == c.Purpose })
			if i < 0 {
				out.Consents = append(out.Consents, c)
				continue
			}
			y := &out.Consents[i]
			n, yes := y.Asked+c.Asked, y.Yes+c.Yes
			if c.Given && !y.Given || c.Given == y.Given && c.At.After(y.At) {
				*y = c
			}
			y.Asked, y.Yes = n, yes
		}
		c, err := s.S.GetCase(ctx, l.Case)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		m := MyCase{ID: c.ID, Number: c.Number, App: c.App, Type: firstNonEmpty(names[c.ProcessKey], c.ProcessKey), Status: c.Status, CreatedAt: c.CreatedAt}
		if c.Erased != nil {
			m.Erased = &c.Erased.At
		} else if full && c.Instance != nil { // what they were asked, not what the office added
			if f, err := s.publicForm(engine.WithApp(ctx, l.App), c.VersionID); err == nil {
				for _, fd := range fields(f) {
					if v, ok := c.Instance.Vars[text(fd["key"])]; ok && v != nil {
						m.Data = append(m.Data, MyField{firstNonEmpty(text(fd["label"]), text(fd["key"])), v})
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
		return out, s.audit(ctx, by, "mydata.export", "outside", by.ID, nil)
	}
	return out, nil
}

// OutsideConsent gives or takes back a consent for every request of the
// account that was asked for it.
func (s *Service) OutsideConsent(ctx context.Context, by Actor, app, purpose string, given bool) (*Consent, error) {
	if !by.Outside {
		return nil, ErrForbidden
	}
	links, err := docs[siteCase](ctx, s, "sitecase", by.ID+"/")
	if err != nil {
		return nil, err
	}
	var last *Consent
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		for _, l := range links {
			was, err := docs[Consent](ctx, s, "consent", consentKey(l.User, app, purpose, ""))
			if err != nil {
				return err
			}
			if len(was) == 0 {
				continue
			}
			if last, err = s.SetConsent(engine.WithApp(ctx, l.App), webActor(l.User), app, purpose, given); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && last == nil {
		err = store.ErrNotFound
	}
	return last, err
}

// ---- addresses

// sitePlace is where a page for people outside stands: at the domain of the
// site, else at its place under the system, else among the pages of the
// organisation (an app without a site).
func (s *Service) sitePlace(ctx context.Context, app, path string) (domain, place string) {
	if app != "" {
		if _, err := s.liveSite(ctx, app); err == nil {
			return s.siteDomain(ctx, app), "/site/" + url.PathEscape(app) + path
		}
	}
	return "", "/public" + path
}

// siteURL is the address of such a page as it goes out. On a domain of its own
// the site has no app in the address.
func (s *Service) siteURL(ctx context.Context, app, path string) string {
	d, at := s.sitePlace(ctx, app, path)
	if d == "" {
		return s.webURL(ctx, at)
	}
	if path == "" {
		return "https://" + d
	}
	_, inside, _ := strings.Cut(strings.TrimPrefix(s.Outward(ctx, at), "/site/"), "/")
	return "https://" + d + "/" + inside
}

// visitorURL is where somebody finds what they sent in.
func (s *Service) visitorURL(ctx context.Context, v *Visitor) string {
	if v.Account != "" {
		if _, err := s.liveSite(ctx, v.App); err == nil {
			return s.siteURL(ctx, v.App, "/me/"+url.PathEscape(v.Case))
		}
	}
	return s.siteURL(ctx, v.App, "/track")
}
