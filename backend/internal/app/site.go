package app

// The site of an app: what people without an account of the organisation see
// of it. It stands at /{tenant}/site/{app}, and at a domain of its own once
// somebody proved that the domain is theirs (domains.go). Everything that
// leaves here was opened on purpose by whoever builds the app and approved
// with a release: pages, services, public news and open data. Of the cases
// only counts go out, and only where a block of a page asks for them.

import (
	"context"
	"encoding/json"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var siteKinds = []string{"home", "page", "services", "service", "track", "news", "data", "link"}

// siteBlocks are the blocks of a page that make sense to somebody without an
// account; the others show the work of the office and never leave.
var siteBlocks = map[string]bool{"hero": true, "services": true, "figures": true, "beside": true, "logos": true, "files": true, "codebox": true,
	"news": true, "image": true, "links": true, "faq": true, "contact": true, "heading": true, "banner": true, "button": true, "steps": true,
	"markdown": true, "iframe": true}

// cleanSite refuses a site that could not work at all; what is only
// unfinished is told by checkSite.
func cleanSite(x *store.AppSite) error {
	if x == nil {
		return nil
	}
	if x.Accounts == "" {
		x.Accounts = "none"
	}
	if !contains([]string{"none", "offered", "needed"}, x.Accounts) {
		return invalid("say whether people may have an account on the site")
	}
	long := func(ts ...store.Text) bool {
		return slices.ContainsFunc(ts, func(t store.Text) bool { return len([]rune(t.Th)) > 500 || len([]rune(t.En)) > 500 })
	}
	if long(x.Title, x.Tagline) || len(x.Pages) > 60 || len(x.Menu) > 20 || len(x.Links) > 40 {
		return invalid("the site has too much in one place: shorten the texts or the lists")
	}
	seen := map[string]bool{}
	for _, p := range x.Pages {
		if p.Key == "" || seen[p.Key] {
			return invalid("a page is on the site twice")
		}
		seen[p.Key] = true
		if long(p.Title) {
			return invalid("the title of a page is too long")
		}
	}
	for _, m := range x.Menu {
		if !contains(siteKinds, m.Kind) || long(m.Label) {
			return invalid("a menu entry of the site leads nowhere")
		}
		if m.Kind == "link" && !safeLink(m.To) {
			return invalid("the link of %q must start with https:// or /", m.Label.String())
		}
	}
	for _, l := range x.Links {
		if !safeLink(l.URL) || long(l.Label) {
			return invalid("the link of %q must start with https:// or /", l.Label.String())
		}
	}
	if c := x.Contact; c != nil {
		c.Email, c.Phone = strings.TrimSpace(c.Email), strings.TrimSpace(c.Phone)
		if a, err := mail.ParseAddress(c.Email); c.Email != "" && (err != nil || a.Address != c.Email) {
			return invalid("check the e-mail address")
		}
		if long(c.Address, c.Hours) || len([]rune(c.Phone)) > 100 {
			return invalid("the contact details are too long")
		}
	}
	if x.Theme != nil {
		x.Theme.Product, x.Theme.Org = "", "" // the site has a title of its own
		return checkTheme(x.Theme)
	}
	return nil
}

// siteScreens are the keys of the pages a site shows.
func siteScreens(c *store.AppContent) []string {
	if c.Site == nil {
		return nil
	}
	var out []string
	if c.Site.Home != "" {
		out = append(out, c.Site.Home)
	}
	for _, p := range c.Site.Pages {
		if !contains(out, p.Key) {
			out = append(out, p.Key)
		}
	}
	return out
}

// checkSite tells what has to be put right before the site can open.
func (s *Service) checkSite(ctx context.Context, c *store.AppContent, say func(level, code, tab string, kv ...string)) {
	x := c.Site
	if x == nil || !x.On {
		return
	}
	services := slices.ContainsFunc(c.Parts, func(p store.AppPart) bool { return p.Public != nil })
	if x.Title.String() == "" {
		say("error", "site-untitled", "site")
	}
	for _, k := range siteScreens(c) {
		sc, err := s.S.GetScreen(ctx, k)
		if err != nil || sc.Kind != "portal" {
			title := k
			for _, p := range x.Pages {
				if p.Key == k {
					title = firstNonEmpty(p.Title.String(), k)
				}
			}
			say("error", "site-page", "site", "page", title)
			continue
		}
		hidden := false
		blocks(sc.Layout, func(b map[string]any) { hidden = hidden || !siteBlocks[text(b["widget"])] || len(strs(b["roles"])) > 0 })
		if hidden { // the page shows less outside than the builder sees
			say("warning", "site-block", "site", "page", firstNonEmpty(sc.Name, k))
		}
	}
	for _, p := range x.Pages {
		if p.Title.String() == "" {
			say("error", "site-page-untitled", "site", "page", p.Key)
		}
	}
	for i, m := range x.Menu {
		bad := false // without a label it gets the one of its goal
		switch m.Kind {
		case "page":
			bad = !slices.ContainsFunc(x.Pages, func(p store.SitePage) bool { return p.Key == m.To })
		case "service":
			p := partOf(c, m.To)
			bad = p == nil || p.Public == nil
		case "services", "track":
			bad = !services
		case "link":
			bad = m.To == "" || m.Label.String() == ""
		}
		if bad {
			say("error", "site-menu", "site", "entry", firstNonEmpty(m.Label.String(), m.To, string(rune('1'+i))))
		}
	}
	if x.Home == "" && !services {
		say("error", "site-empty", "site")
	}
	if x.Accounts != "none" && !s.accountsWork() {
		say(map[bool]string{true: "error", false: "warning"}[x.Accounts == "needed"], "site-accounts", "site")
	}
}

// accountsWork: people of the public sign in here with an e-mail address,
// which a message has to prove.
func (s *Service) accountsWork() bool { return s.BuiltIn && s.ResetOpen() }

// ---- what a visitor gets

// PublicSite is what a visitor may know of an app.
type PublicSite struct {
	App      string             `json:"app"`
	AppID    string             `json:"appId,omitempty"`
	Org      string             `json:"org"`
	Title    store.Text         `json:"title"`
	Tagline  store.Text         `json:"tagline"`
	Theme    *store.Theme       `json:"theme,omitempty"` // of the app with that of the site on top; differences from the organisation's
	Home     *store.Screen      `json:"home"`            // null: made from the services
	Pages    []SitePlace        `json:"pages"`
	Menu     []store.SiteMenu   `json:"menu"`
	Accounts string             `json:"accounts"`
	SignUp   bool               `json:"signUp"` // an account can be made now (this place sends e-mail)
	Contact  *store.SiteContact `json:"contact,omitempty"`
	Links    []store.SiteLink   `json:"links"`
	Staff    bool               `json:"staff"`
	Services []PublicOffer      `json:"services"`
	News     []NewsItem         `json:"news"`
	Notice   bool               `json:"notice"`
	Data     bool               `json:"data"`
	Domain   string             `json:"domain"` // the canonical one, "" = none
	// IDs are those of what the site shows, for its addresses: screen, process, app.
	IDs IDTable `json:"ids"`
}

// SitePlace is a page of the site with its id.
type SitePlace struct {
	store.SitePage
	ID string `json:"id,omitempty"`
}

// liveSite is the app when it is published, open and has its site on.
func (s *Service) liveSite(ctx context.Context, app string) (*liveApp, error) {
	la := s.liveApps(ctx)[app]
	if la == nil || la.app.Status != "live" || la.content.Site == nil || !la.content.Site.On {
		return nil, store.ErrNotFound
	}
	return la, nil
}

func (s *Service) Site(ctx context.Context, app string) (*PublicSite, error) {
	la, err := s.liveSite(ctx, app)
	if err != nil {
		return nil, err
	}
	scs := make([]*store.Screen, len(la.content.Screens))
	for i := range la.content.Screens {
		scs[i] = &la.content.Screens[i]
	}
	return s.siteOf(ctx, app, la.content, scs)
}

// SitePage is one page of the site, with its figures filled in.
func (s *Service) SitePage(ctx context.Context, app, key string) (*store.Screen, error) {
	la, err := s.liveSite(ctx, app)
	if err != nil {
		return nil, err
	}
	for i := range la.content.Screens {
		if sc := &la.content.Screens[i]; sc.Key == key && contains(siteScreens(la.content), key) {
			return s.outsideScreen(ctx, app, la.content, sc), nil
		}
	}
	return nil, store.ErrNotFound
}

// DraftSite shows whoever builds the app the site as it would be, on or off.
func (s *Service) DraftSite(ctx context.Context, by Actor, key string) (*PublicSite, error) {
	a, scs, err := s.draftSite(ctx, by, key)
	if err != nil {
		return nil, err
	}
	return s.siteOf(ctx, key, &a.Draft, scs)
}

func (s *Service) DraftSitePage(ctx context.Context, by Actor, key, page string) (*store.Screen, error) {
	a, scs, err := s.draftSite(ctx, by, key)
	if err != nil {
		return nil, err
	}
	for _, sc := range scs {
		if sc.Key == page && contains(siteScreens(&a.Draft), page) {
			return s.outsideScreen(ctx, key, &a.Draft, sc), nil
		}
	}
	return nil, store.ErrNotFound
}

func (s *Service) draftSite(ctx context.Context, by Actor, key string) (*store.App, []*store.Screen, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	if !s.mayDesign(by, a) && !s.mayDecide(by, a) {
		return nil, nil, ErrForbidden
	}
	if a.Draft.Site == nil {
		return nil, nil, store.ErrNotFound
	}
	scs, err := s.S.ListScreens(ctx)
	return a, scs, err
}

func (s *Service) siteOf(ctx context.Context, app string, c *store.AppContent, scs []*store.Screen) (*PublicSite, error) {
	x := c.Site
	out := &PublicSite{App: app, AppID: s.ID(ctx, store.KindApp, app), Org: s.officeName(ctx), Title: x.Title, Tagline: x.Tagline, Theme: themeOver(c.Theme, x.Theme),
		Pages: []SitePlace{}, IDs: IDTable{"screen": {}, "process": {}, "app": {}}, Menu: []store.SiteMenu{}, Accounts: firstNonEmpty(x.Accounts, "none"), Contact: x.Contact, Links: x.Links, Staff: x.Staff,
		Services: s.contentOffers(ctx, app, c), Domain: s.siteDomain(ctx, app)}
	if out.Title.String() == "" {
		out.Title = c.Name
	}
	if out.Accounts == "offered" && !s.BuiltIn {
		out.Accounts = "none"
	}
	out.SignUp = out.Accounts != "none" && s.accountsWork()
	if out.Links == nil {
		out.Links = []store.SiteLink{}
	}
	for _, sc := range scs {
		if x.Home != "" && sc.Key == x.Home {
			out.Home = s.outsideScreen(ctx, app, c, sc)
		}
		if contains(siteScreens(c), sc.Key) {
			out.IDs.put("screen", sc.Key, sc.ID)
		}
	}
	for _, p := range x.Pages {
		out.Pages = append(out.Pages, SitePlace{SitePage: p, ID: out.IDs["screen"][p.Key]})
	}
	for _, o := range out.Services {
		out.IDs.put("process", o.Process, o.ProcessID)
	}
	out.IDs.put("app", app, out.AppID)
	news, err := s.SiteNews(ctx, app)
	if err != nil {
		return nil, err
	}
	out.News = news[:min(len(news), 6)]
	n, err := s.noticeNow(ctx)
	if err != nil {
		return nil, err
	}
	out.Notice = n != nil || c.Notice != nil && (c.Notice.Body.String() != "" || c.Notice.URL != "")
	out.Data = slices.ContainsFunc(s.OpenDataList(ctx), func(d OpenTable) bool { return d.App == app })
	for _, m := range x.Menu { // an entry whose goal is closed just now is not shown
		switch m.Kind {
		case "service":
			if !slices.ContainsFunc(out.Services, func(o PublicOffer) bool { return o.Process == m.To }) {
				continue
			}
		case "data":
			if !out.Data {
				continue
			}
		}
		out.Menu = append(out.Menu, m)
	}
	return out, nil
}

// SiteNews is the public news of the organisation and of this app.
func (s *Service) SiteNews(ctx context.Context, app string) ([]NewsItem, error) {
	news, err := s.PublicNews(ctx)
	if app == "" { // the page of the organisation shows all of it
		return news, err
	}
	return slices.DeleteFunc(news, func(n NewsItem) bool { return n.App != "" && n.App != app }), err
}

// SiteAddress is the address of a site with the names of things in it. Programs
// that read a feed know its entries by it: it must never change. SiteLink is
// the one to go to.
func (s *Service) SiteAddress(ctx context.Context, app string) (string, error) {
	if _, err := s.liveSite(ctx, app); err != nil {
		return "", err
	}
	d, at := s.sitePlace(ctx, app, "")
	if d != "" {
		return "https://" + d, nil
	}
	return webBase() + s.TenantPath(ctx) + at, nil
}

func (s *Service) SiteLink(ctx context.Context, app string) (string, error) {
	if _, err := s.liveSite(ctx, app); err != nil {
		return "", err
	}
	return s.siteURL(ctx, app, ""), nil
}

// themeOver puts one look on top of another: what the upper one does not say
// stays as below.
func themeOver(below, above *store.Theme) *store.Theme {
	if below == nil || above == nil {
		if below == nil {
			return above
		}
		return below
	}
	var out store.Theme
	for _, t := range []*store.Theme{below, above} { // JSON leaves out what is empty, so it does not overwrite
		b, _ := json.Marshal(t)
		_ = json.Unmarshal(b, &out)
	}
	return &out
}

// outsideScreen is a page as it leaves: only blocks for everybody, without
// notes for the office, and with the figures worked out here.
func (s *Service) outsideScreen(ctx context.Context, app string, c *store.AppContent, sc *store.Screen) *store.Screen {
	today := s.Now().In(time.Local).Format(time.DateOnly)
	name := c.Site.Title.String()
	for _, p := range c.Site.Pages {
		if p.Key == sc.Key {
			name = p.Title.String()
		}
	}
	out := &store.Screen{ID: sc.ID, Key: sc.Key, Name: name, Kind: sc.Kind, UpdatedAt: sc.UpdatedAt}
	rows, _ := sc.Layout["rows"].([]any)
	kept := []any{}
	for _, r := range rows {
		rm, _ := r.(map[string]any)
		cols, _ := rm["cols"].([]any)
		left := []any{}
		for _, x := range cols {
			b, _ := x.(map[string]any)
			from, until := text(b["from"]), text(b["until"])
			if !siteBlocks[text(b["widget"])] || len(strs(b["roles"])) > 0 || from > today || until != "" && until < today {
				continue
			}
			o := map[string]any{}
			for k, v := range b {
				o[k] = v
			}
			delete(o, "roles")
			delete(o, "values")
			if b["widget"] == "figures" {
				o["values"] = s.figureValues(ctx, app, c, b)
			}
			left = append(left, o)
		}
		if len(left) == 0 && len(cols) > 0 {
			continue
		}
		o := map[string]any{}
		for k, v := range rm {
			o[k] = v
		}
		o["cols"] = left
		kept = append(kept, o)
	}
	out.Layout = map[string]any{"rows": kept}
	return out
}

// ---- figures

// Figures of a service: everybody may know them once a page shows them.
type serviceFigures struct {
	received, finished int
	days               *float64 // median in working days; nil: too few to say
}

const (
	figuresFor = 10 * time.Minute
	// a median of one or two cases would tell about these cases
	figuresLeast = 5
)

// figureValues are the numbers of a block of figures, one for each item; null
// where there is none to give.
func (s *Service) figureValues(ctx context.Context, app string, c *store.AppContent, b map[string]any) []any {
	items, _ := b["items"].([]any)
	out := make([]any, len(items))
	for i, it := range items {
		m, _ := it.(map[string]any)
		p := partOf(c, text(m["ref"]))
		if p == nil || p.Public == nil { // only what the public may ask for
			continue
		}
		f := s.serviceFigures(ctx, app, p.Process)
		if f == nil {
			continue
		}
		switch firstNonEmpty(text(m["count"]), "received") {
		case "received":
			out[i] = f.received
		case "finished":
			out[i] = f.finished
		case "days":
			if f.days != nil {
				out[i] = *f.days
			}
		}
	}
	return out
}

func (s *Service) serviceFigures(ctx context.Context, app, process string) *serviceFigures {
	return s.figures.get(s.tkey(ctx, app+"\x00"+process), figuresFor, func() (*serviceFigures, error) {
		n, err := s.S.CountService(ctx, app, process, s.Now().AddDate(-1, 0, 0))
		if err != nil {
			return nil, err
		}
		out := &serviceFigures{received: n.Received, finished: n.Finished}
		if len(n.Took) >= figuresLeast {
			cal := s.calendar(ctx)
			ds := make([]float64, len(n.Took))
			for i, x := range n.Took {
				ds[i] = float64(cal.daysBetween(cal.Opening(x[0]), x[1]))
			}
			slices.Sort(ds)
			m := ds[len(ds)/2]
			if len(ds)%2 == 0 {
				m = (m + ds[len(ds)/2-1]) / 2
			}
			out.days = &m
		}
		return out, nil
	})
}

// daysBetween counts working days the way EndOf promises them: the first day
// does not count.
func (b businessCal) daysBetween(from, to time.Time) int {
	from, to = from.In(b.loc), to.In(b.loc)
	on, n := b.c.Enabled && len(b.c.Days) > 0, 0
	last := to.Format(time.DateOnly)
	for i := 1; i < 4000; i++ {
		day := time.Date(from.Year(), from.Month(), from.Day()+i, 0, 0, 0, 0, b.loc)
		if day.Format(time.DateOnly) > last {
			break
		}
		if on && b.working(day) || !on && day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			n++
		}
	}
	return n
}

// ---- files

// sitePageFile says whether a picture or file stands on a page of a site as
// visitors see it.
func (s *Service) sitePageFile(ctx context.Context, fileID string) bool {
	for key := range s.liveApps(ctx) {
		la, err := s.liveSite(ctx, key)
		if err != nil {
			continue
		}
		shown := siteScreens(la.content)
		for i := range la.content.Screens {
			sc := &la.content.Screens[i]
			if !contains(shown, sc.Key) {
				continue
			}
			if hasFile(s.outsideScreen(ctx, key, la.content, sc).Layout, fileID) {
				return true
			}
		}
	}
	return false
}

// hasFile looks for a picture or file by its id, wherever a page keeps one.
func hasFile(v any, id string) bool {
	switch x := v.(type) {
	case map[string]any:
		for _, at := range []string{"image", "file"} {
			if m, ok := x[at].(map[string]any); ok && m["id"] == id {
				return true
			}
		}
		for _, c := range x {
			if hasFile(c, id) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, func(c any) bool { return hasFile(c, id) })
	}
	return false
}
