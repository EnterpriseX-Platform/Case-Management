package app

// Which pages and apps are used: a count for a page, an app and a day. Who
// opened a page is never written, not even for a moment.

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const (
	pagesADay   = 500 // different pages counted on one day; the others count as "*"
	keepPageUse = 400 // days
)

type pageNotes struct {
	mu sync.Mutex
	by map[string]map[string]*PageDay // organisation -> day
}

// PageDay is the use on one day: "<app>|<page>" -> times opened.
type PageDay struct {
	Day   string         `json:"day"`
	Pages map[string]int `json:"pages"`
}

func (d *PageDay) add(k string, n int) {
	if d.Pages[k] == 0 && len(d.Pages) >= pagesADay {
		k = "|*"
	}
	d.Pages[k] += n
}

var pageName = regexp.MustCompile(`^[a-z][a-z-]{0,29}$`)

// pageOf keeps the names of pages and leaves out numbers, keys and what else
// could tell which case or person it was about: /cases/123 -> /cases/*.
func pageOf(path string) string {
	if path = strings.Trim(path, "/"); path == "" {
		path = "home"
	}
	parts := strings.Split(path, "/")
	known := map[string]bool{"admin": true, "designer": true, "ops": true, "supervisor": true}
	for i, x := range parts {
		if !pageName.MatchString(x) || i > 0 && !known[parts[0]] && x != "new" || i > 1 {
			parts[i] = "*"
		}
	}
	return "/" + strings.Join(parts[:min(3, len(parts))], "/")
}

// NotePage counts one opened page. It is written with the traffic data.
func (s *Service) NotePage(ctx context.Context, app, path string) {
	// counts go on under the names
	app, path = s.RememberedKey(ctx, store.KindApp, app), s.Inward(ctx, path)
	if !pageName.MatchString(strings.Map(func(r rune) rune { // an app key may hold numbers
		if r >= '0' && r <= '9' {
			return 'a'
		}
		return r
	}, app)) {
		app = ""
	}
	day, t := s.Now().In(s.calendar(ctx).loc).Format(time.DateOnly), s.tenantOf(ctx)
	s.pages.add(t, day, map[string]int{app + "|" + pageOf(path): 1})
}

func (n *pageNotes) add(tenant, day string, pages map[string]int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.by == nil {
		n.by = map[string]map[string]*PageDay{}
	}
	if n.by[tenant] == nil {
		n.by[tenant] = map[string]*PageDay{}
	}
	d := n.by[tenant][day]
	if d == nil {
		d = &PageDay{Day: day, Pages: map[string]int{}}
		n.by[tenant][day] = d
	}
	for k, c := range pages {
		d.add(k, c)
	}
}

// FlushPages writes what was counted, for every organisation.
func (s *Service) FlushPages(ctx context.Context) error {
	s.pages.mu.Lock()
	all := s.pages.by
	s.pages.by = nil
	s.pages.mu.Unlock()
	var errs []error
	for t, days := range all {
		ctx := store.WithTenant(ctx, firstNonEmpty(t, s.HomeTenant()))
		for day, d := range days {
			err := s.S.Tx(ctx, func(ctx context.Context) error {
				if err := s.S.Lock(ctx, "pageuse"); err != nil {
					return err
				}
				sum := &PageDay{Day: day}
				if err := s.S.GetDoc(ctx, "pageuse", day, sum); err != nil && !isNotFound(err) {
					return err
				}
				if sum.Pages == nil {
					sum.Pages = map[string]int{}
				}
				for k, n := range d.Pages {
					sum.add(k, n)
				}
				return s.S.PutDoc(ctx, "pageuse", day, sum)
			})
			if err != nil { // kept for the next try
				s.pages.add(t, day, d.Pages)
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

type PageCount struct {
	Key  string      `json:"key"`
	Name *store.Text `json:"name,omitempty"` // of an app
	N    int         `json:"n"`
}

type PageUse struct {
	Pages []PageCount `json:"pages"`
	Apps  []PageCount `json:"apps"` // an app nobody opened stands there with 0
	Days  []PageCount `json:"days"` // every day, the oldest first
	Total int         `json:"total"`
}

// PageUse sums the last days, today included.
func (s *Service) PageUse(ctx context.Context, by Actor, days int) (*PageUse, error) {
	if !isAdmin(by) {
		return nil, ErrForbidden
	}
	if days < 1 || days > keepPageUse {
		return nil, invalid("choose 1 to %d days", keepPageUse)
	}
	all, err := docs[PageDay](ctx, s, "pageuse", "")
	if err != nil {
		return nil, err
	}
	of := map[string]*PageDay{}
	for _, d := range all {
		of[d.Day] = d
	}
	defs, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	pages, apps, out := map[string]int{}, map[string]int{}, &PageUse{Pages: []PageCount{}, Apps: []PageCount{}}
	today := s.Now().In(s.calendar(ctx).loc)
	for i := days - 1; i >= 0; i-- {
		c := PageCount{Key: today.AddDate(0, 0, -i).Format(time.DateOnly)}
		if d := of[c.Key]; d != nil {
			for k, n := range d.Pages {
				app, page, _ := strings.Cut(k, "|")
				pages[page] += n
				apps[app] += n
				c.N += n
			}
		}
		out.Days = append(out.Days, c)
		out.Total += c.N
	}
	for _, a := range defs {
		out.Apps = append(out.Apps, PageCount{a.Key, &a.Draft.Name, apps[a.Key]})
	}
	for k, n := range pages {
		out.Pages = append(out.Pages, PageCount{Key: k, N: n})
	}
	most := func(a, b PageCount) int { return cmp.Or(b.N-a.N, strings.Compare(a.Key, b.Key)) }
	slices.SortFunc(out.Apps, most)
	slices.SortFunc(out.Pages, most)
	return out, nil
}

func (s *Service) prunePageUse(ctx context.Context) error {
	all, err := docs[PageDay](ctx, s, "pageuse", "")
	if err != nil {
		return err
	}
	last := s.Now().AddDate(0, 0, -keepPageUse).Format(time.DateOnly)
	for _, d := range all {
		if d.Day < last {
			if err := s.S.DeleteDoc(ctx, "pageuse", d.Day); err != nil && !isNotFound(err) {
				return err
			}
		}
	}
	return nil
}
