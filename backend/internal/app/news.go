package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// NewsItem is an announcement as a reader sees it.
type NewsItem struct {
	ID       string          `json:"id"`
	App      string          `json:"app,omitempty"`
	Title    store.Text      `json:"title"`
	Summary  store.Text      `json:"summary"`
	Body     *store.Text     `json:"body,omitempty"` // only when it is opened
	Category string          `json:"category,omitempty"`
	Image    *store.FileRef  `json:"image,omitempty"`
	ImageAlt string          `json:"imageAlt,omitempty"`
	Files    []store.FileRef `json:"files,omitempty"`
	At       time.Time       `json:"at"`
	Pinned   bool            `json:"pinned,omitempty"`
	Urgent   bool            `json:"urgent,omitempty"`
	Older    bool            `json:"older,omitempty"` // its time is over
	Read     bool            `json:"read,omitempty"`
	MustRead bool            `json:"mustRead,omitempty"`
	Acked    *time.Time      `json:"acked,omitempty"`
}

// newsApp is the app an announcement belongs to (nil: the organisation).
func (s *Service) newsApp(ctx context.Context, app string) (*store.App, error) {
	if app == "" {
		return nil, nil
	}
	return s.S.GetApp(ctx, app)
}

func mayWriteNews(by Actor, a *store.App) bool {
	if by.Preview {
		return false
	}
	if a == nil {
		return by.Has(RoleDesigner)
	}
	return by.Has(RoleAdmin) || by.duty(a, "owner", "designer", "editor")
}

func (s *Service) mayApproveNews(by Actor, a *store.App) bool {
	if by.Preview {
		return false
	}
	if a == nil {
		return by.Has(RoleApprover)
	}
	return s.mayDecide(by, a) || by.duty(a, "owner")
}

// audience reports whether an announcement is for a person.
func newsFor(c *store.NewsContent, app string, roles []string, org string) bool {
	if len(c.Orgs) > 0 && !contains(c.Orgs, org) {
		return false
	}
	if len(c.Roles) == 0 {
		return true
	}
	return slices.ContainsFunc(c.Roles, func(r string) bool {
		if app != "" {
			r = appRolePrefix + app + ":" + r
		}
		return contains(roles, r)
	})
}

// newsAt is when an approved announcement is or was shown first.
func newsAt(n *store.News) time.Time {
	at := n.CreatedAt
	if n.LiveAt != nil {
		at = *n.LiveAt
	}
	if n.Live != nil && n.Live.From != nil && n.Live.From.After(at) {
		at = *n.Live.From
	}
	return at
}

// mayReadNews reports whether a person gets an approved announcement now.
func (s *Service) mayReadNews(ctx context.Context, by Actor, n *store.News) bool {
	if n.Live == nil || (n.Live.From != nil && s.Now().Before(*n.Live.From)) {
		return false
	}
	if n.App != "" && !s.member(by, s.liveApps(ctx)[n.App]) {
		return false
	}
	return newsFor(n.Live, n.App, by.Roles, s.orgOf(ctx, by.ID))
}

func (s *Service) newsItem(n *store.News, r *store.NewsRead) NewsItem {
	c := n.Live
	x := NewsItem{ID: n.ID, App: n.App, Title: c.Title, Summary: c.Summary, Category: c.Category, Image: c.Image, ImageAlt: c.ImageAlt,
		At: newsAt(n), Pinned: c.Pinned, Urgent: c.Urgent, MustRead: c.MustRead, Older: c.To != nil && !s.Now().Before(*c.To)}
	if r != nil {
		x.Read = true
		if r.AckAt != nil && r.AckNo >= n.AckNo {
			x.Acked = r.AckAt
		}
	}
	return x
}

// NewsList is what the news page shows: the news of the organisation and,
// inside an app, that of the app too. MayWrite and MayApprove say what the
// person may do with the news of this place.
type NewsList struct {
	Items      []NewsItem `json:"items"`
	MayWrite   bool       `json:"mayWrite,omitempty"`
	MayApprove bool       `json:"mayApprove,omitempty"`
	Waiting    int        `json:"waiting,omitempty"` // for approval, for those who approve
}

func (s *Service) News(ctx context.Context, by Actor) (*NewsList, error) {
	app := engine.AppOf(ctx)
	a, err := s.newsApp(ctx, app)
	if err != nil {
		return nil, err
	}
	out := &NewsList{Items: []NewsItem{}, MayWrite: mayWriteNews(by, a), MayApprove: s.mayApproveNews(by, a)}
	all, err := s.S.ListNews(ctx)
	if err != nil {
		return nil, err
	}
	reads, err := s.S.NewsReads(ctx, "", by.ID)
	if err != nil {
		return nil, err
	}
	read := map[string]*store.NewsRead{}
	for _, r := range reads {
		read[r.News] = r
	}
	for _, n := range all {
		if n.App == app && n.State == "review" && out.MayApprove {
			out.Waiting++
		}
		if (n.App == "" || n.App == app) && s.mayReadNews(ctx, by, n) {
			out.Items = append(out.Items, s.newsItem(n, read[n.ID]))
		}
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		x, y := out.Items[i], out.Items[j]
		if x.Older != y.Older {
			return y.Older
		}
		if x.Pinned != y.Pinned && !x.Older {
			return x.Pinned
		}
		return x.At.After(y.At)
	})
	return out, nil
}

// OpenNews returns an announcement with its text and keeps that it was read.
func (s *Service) OpenNews(ctx context.Context, by Actor, newsID string, ack bool) (*NewsItem, error) {
	n, err := s.S.GetNews(ctx, newsID)
	if err != nil {
		return nil, err
	}
	if !s.mayReadNews(ctx, by, n) {
		return nil, store.ErrNotFound // not even that it exists
	}
	rs, err := s.S.NewsReads(ctx, newsID, by.ID)
	if err != nil {
		return nil, err
	}
	var r *store.NewsRead
	if len(rs) > 0 {
		r = rs[0]
	}
	if !by.Preview {
		now := s.Now()
		switch {
		case ack && n.Live.MustRead && (r == nil || r.AckAt == nil || r.AckNo < n.AckNo):
			x := store.NewsRead{News: newsID, User: by.ID, At: now, AckAt: &now, AckNo: n.AckNo}
			if r != nil {
				x.At = r.At
			}
			r = &x
			err = s.record(ctx, by, "news.ack", "news", newsID, map[string]any{"title": n.Live.Title.String(), "app": n.App}, func(ctx context.Context) error { return s.S.PutNewsRead(ctx, r) })
		case r == nil:
			r = &store.NewsRead{News: newsID, User: by.ID, At: now}
			err = s.S.PutNewsRead(ctx, r)
		}
		if err != nil {
			return nil, err
		}
	}
	x := s.newsItem(n, r)
	x.Body, x.Files = &n.Live.Body, n.Live.Files
	return &x, nil
}

// ---- writing

// NewsRow is an announcement for those who write or approve it.
type NewsRow struct {
	*store.News
	AuthorName string `json:"authorName,omitempty"`
	MayApprove bool   `json:"mayApprove,omitempty"` // this person, this text
	Mine       bool   `json:"mine,omitempty"`       // waits for somebody else: this person wrote it
}

// loadNews reads an announcement for someone who writes or approves news there.
func (s *Service) loadNews(ctx context.Context, by Actor, newsID string) (*store.News, *store.App, error) {
	n, err := s.S.GetNews(ctx, newsID)
	if err != nil {
		return nil, nil, err
	}
	a, err := s.newsApp(ctx, n.App)
	if err != nil {
		return nil, nil, err
	}
	if !mayWriteNews(by, a) && !s.mayApproveNews(by, a) {
		return nil, nil, ErrForbidden
	}
	return n, a, nil
}

func (s *Service) newsRow(ctx context.Context, by Actor, a *store.App, n *store.News) NewsRow {
	own := n.Author == by.ID && !s.soloPublish(ctx)
	may := s.mayApproveNews(by, a)
	return NewsRow{News: n, AuthorName: s.nameOf(ctx, n.Author), MayApprove: may && !own, Mine: may && own}
}

// ManageNews lists all announcements of the place a request is made in.
func (s *Service) ManageNews(ctx context.Context, by Actor) ([]NewsRow, error) {
	app := engine.AppOf(ctx)
	a, err := s.newsApp(ctx, app)
	if err != nil {
		return nil, err
	}
	if !mayWriteNews(by, a) && !s.mayApproveNews(by, a) {
		return nil, ErrForbidden
	}
	all, err := s.S.ListNews(ctx)
	out := []NewsRow{}
	for _, n := range all {
		if n.App == app {
			out = append(out, s.newsRow(ctx, by, a, n))
		}
	}
	return out, err
}

// NewsDraft returns one announcement for editing.
func (s *Service) NewsDraft(ctx context.Context, by Actor, newsID string) (*NewsRow, error) {
	n, a, err := s.loadNews(ctx, by, newsID)
	if err != nil {
		return nil, err
	}
	r := s.newsRow(ctx, by, a, n)
	return &r, nil
}

func (s *Service) checkNews(ctx context.Context, a *store.App, c *store.NewsContent) error {
	if strings.TrimSpace(c.Title.String()) == "" {
		return invalid("an announcement needs a title")
	}
	if len(c.Title.Th)+len(c.Title.En) > 1200 || len(c.Summary.Th)+len(c.Summary.En) > 4000 || len(c.Body.Th)+len(c.Body.En) > 200_000 || len(c.Category) > 200 {
		return invalid("text is too long")
	}
	if c.From != nil && c.To != nil && !c.To.After(*c.From) {
		return invalid("the last time is before the first")
	}
	if a != nil {
		for _, r := range c.Roles {
			if !slices.ContainsFunc(a.Draft.Roles, func(x store.AppRole) bool { return x.Key == r }) {
				return invalid("the app has no role %q", r)
			}
		}
	}
	if c.Public && (len(c.Roles) > 0 || len(c.Orgs) > 0) {
		return invalid("news for everybody outside cannot be for some roles or organisations only")
	}
	return nil
}

// SaveNews keeps the text of an announcement; "" makes a new one. What people
// see does not change until it is approved.
func (s *Service) SaveNews(ctx context.Context, by Actor, newsID string, rev int, c store.NewsContent) (*NewsRow, error) {
	now := s.Now()
	n := &store.News{ID: id.New(), App: engine.AppOf(ctx), CreatedAt: now}
	a, err := s.newsApp(ctx, n.App)
	if newsID != "" {
		n, a, err = s.loadNews(ctx, by, newsID)
	}
	if err != nil {
		return nil, err
	}
	if !mayWriteNews(by, a) {
		return nil, ErrForbidden
	}
	if err := s.checkNews(ctx, a, &c); err != nil {
		return nil, err
	}
	err = s.record(ctx, by, "news.save", "news", n.ID, map[string]any{"title": c.Title.String(), "app": n.App}, func(ctx context.Context) error {
		if newsID != "" {
			cur, err := s.S.GetNews(ctx, newsID)
			if err != nil {
				return err
			}
			if cur.Rev != rev {
				return fmt.Errorf("%w: somebody else changed this meanwhile", ErrConflict)
			}
			n = cur
		}
		n.Draft, n.State, n.Author, n.UpdatedAt, n.Reason = c, "draft", by.ID, now, ""
		n.Rev++
		refs := slices.Clone(c.Files)
		if c.Image != nil {
			refs = append(refs, *c.Image)
		}
		if err := s.ownFiles(ctx, by, "news:"+n.ID, refs); err != nil {
			return err
		}
		return s.S.PutNews(ctx, n)
	})
	if err != nil {
		return nil, err
	}
	r := s.newsRow(ctx, by, a, n)
	return &r, nil
}

// NewsStep moves an announcement on: submit, approve, return (with a reason),
// withdraw (nobody sees it any more), delete (one that was never shown).
func (s *Service) NewsStep(ctx context.Context, by Actor, newsID, step, reason string) (*NewsRow, error) {
	n, a, err := s.loadNews(ctx, by, newsID)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	write, approve := mayWriteNews(by, a), s.mayApproveNews(by, a)
	now := s.Now()
	var tell []string
	err = s.record(ctx, by, "news."+step, "news", n.ID, map[string]any{"title": n.Draft.Title.String(), "app": n.App, "reason": reason}, func(ctx context.Context) error {
		if n, err = s.S.GetNews(ctx, newsID); err != nil {
			return err
		}
		switch step {
		case "submit":
			if !write {
				return ErrForbidden
			}
			if n.State != "draft" {
				return invalid("there is nothing to send")
			}
			if strings.TrimSpace(n.Draft.Body.String()+n.Draft.Summary.String()) == "" {
				return invalid("the announcement has no text yet")
			}
			n.State, n.Reason = "review", ""
			tell = s.newsApprovers(ctx, a, by.ID)
		case "approve", "return":
			if !approve {
				return ErrForbidden
			}
			if n.State != "review" {
				return invalid("this announcement does not wait for approval")
			}
			if step == "return" {
				if reason == "" {
					return invalid("a reason is required")
				}
				n.State, n.Reason, tell = "draft", reason, []string{n.Author}
				break
			}
			if n.Author == by.ID && !s.soloPublish(ctx) {
				return fmt.Errorf("%w: somebody else approves what you wrote", ErrForbidden)
			}
			if n.Live != nil && n.Draft.AskAgain {
				n.AckNo++
			}
			c := n.Draft
			c.AskAgain, n.Draft.AskAgain = false, false
			if n.Live == nil {
				n.LiveAt = &now
			}
			n.Live, n.State, n.Approver, n.Reason = &c, "done", by.ID, ""
		case "withdraw":
			if !approve && !write {
				return ErrForbidden
			}
			if n.Live == nil {
				return invalid("nobody sees this announcement")
			}
			n.Live, n.State = nil, "draft"
		case "delete":
			if !write {
				return ErrForbidden
			}
			if n.LiveAt != nil {
				return invalid("people have seen this announcement: withdraw it instead")
			}
			return s.S.DeleteNews(ctx, n.ID)
		default:
			return invalid("unknown step %q", step)
		}
		n.Rev++
		n.UpdatedAt = now
		return s.S.PutNews(ctx, n)
	})
	if err != nil {
		return nil, err
	}
	for _, u := range tell {
		if step == "return" {
			s.notify(ctx, u, "news-returned", n.Draft.Title.String(), appLink(n.App, "/news/edit/"+n.ID))
		} else {
			s.notify(ctx, u, "news-review", n.Draft.Title.String(), appLink(n.App, "/news/edit/"+n.ID))
		}
	}
	r := s.newsRow(ctx, by, a, n)
	return &r, nil
}

// newsApprovers are the people to tell that something waits.
func (s *Service) newsApprovers(ctx context.Context, a *store.App, but string) []string {
	var out []string
	if a != nil {
		for _, d := range a.Team {
			if (d.Duty == "approver" || d.Duty == "owner") && d.User != but && !contains(out, d.User) {
				out = append(out, d.User)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	us, _ := s.S.ListUsers(ctx)
	for _, u := range us {
		if u.Works(s.Now()) && u.ID != but && s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}).Has(RoleApprover) {
			out = append(out, u.ID)
		}
	}
	return out
}

// NewsReport says who read and confirmed an announcement, of those it is for.
type NewsReport struct {
	People []NewsReader `json:"people"`
	Read   int          `json:"read"`
	Acked  int          `json:"acked"`
}

type NewsReader struct {
	User  string     `json:"user"`
	Name  string     `json:"name"`
	Org   string     `json:"org,omitempty"`
	At    *time.Time `json:"at,omitempty"`
	AckAt *time.Time `json:"ackAt,omitempty"`
}

func (s *Service) NewsReport(ctx context.Context, by Actor, newsID string) (*NewsReport, error) {
	n, _, err := s.loadNews(ctx, by, newsID)
	if err != nil {
		return nil, err
	}
	out := &NewsReport{People: []NewsReader{}}
	if n.Live == nil {
		return out, nil
	}
	rs, err := s.S.NewsReads(ctx, newsID, "")
	if err != nil {
		return nil, err
	}
	read := map[string]*store.NewsRead{}
	for _, r := range rs {
		read[r.User] = r
	}
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	la := s.liveApps(ctx)[n.App]
	for _, u := range us {
		if !u.Works(s.Now()) {
			continue
		}
		if n.App != "" && (la == nil || !invited(la.app, u.ID, u.Roles, s.Now())) {
			continue
		}
		if !newsFor(n.Live, n.App, append(slices.Clone(u.Roles), s.appRolesOf(ctx, u.ID, u.Roles)...), u.Organization) {
			continue
		}
		x := NewsReader{User: u.ID, Name: firstNonEmpty(u.Name, u.ID), Org: u.Organization}
		if r := read[u.ID]; r != nil {
			x.At = &r.At
			out.Read++
			if r.AckAt != nil && r.AckNo >= n.AckNo {
				x.AckAt = r.AckAt
				out.Acked++
			}
		}
		out.People = append(out.People, x)
	}
	return out, nil
}
