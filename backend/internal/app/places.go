package app

// What a person keeps for themselves in an app: the year they work in, the
// entries and cases they pinned and the cases they opened last; and the
// numbers beside the entries of the menu.

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const (
	placesKind = "places"
	maxPins    = 20
	maxRecent  = 10
)

// Place is an entry of the menu or a case.
type Place struct {
	Kind  string `json:"kind"` // entry | case
	Ref   string `json:"ref"`  // the key or address of the entry, the id of the case
	Label string `json:"label,omitempty"`
}

// Places is kept per person and app.
type Places struct {
	Pins   []Place `json:"pins"`
	Recent []Place `json:"recent"`
	Year   *int    `json:"year,omitempty"` // nil = never chosen; 0 = every year
}

func placesKey(by Actor, app string) string { return by.ID + "|" + app }

func (s *Service) places(ctx context.Context, by Actor, app string) (*Places, error) {
	p := &Places{}
	if err := s.S.GetDoc(ctx, placesKind, placesKey(by, app), p); err != nil && !isNotFound(err) {
		return nil, err
	}
	return p, nil
}

func (s *Service) changePlaces(ctx context.Context, by Actor, do func(p *Places)) error {
	app := engine.AppOf(ctx)
	return s.S.Tx(ctx, func(ctx context.Context) error {
		p, err := s.places(ctx, by, app)
		if err != nil {
			return err
		}
		do(p)
		return s.S.PutDoc(ctx, placesKind, placesKey(by, app), p)
	})
}

// MyPlaces are the pins and the cases opened last. Cases the person may not
// see any more are left out.
func (s *Service) MyPlaces(ctx context.Context, by Actor) (*Places, error) {
	p, err := s.places(ctx, by, engine.AppOf(ctx))
	if err != nil {
		return nil, err
	}
	label := func(xs []Place) []Place {
		out := []Place{}
		for _, x := range xs {
			if x.Kind == "case" {
				c, err := s.S.GetCase(ctx, x.Ref)
				if err != nil || !s.Access(ctx, by, c).Can("view") {
					continue
				}
				x.Label = firstNonEmpty(c.Title, c.Number)
			}
			out = append(out, x)
		}
		return out
	}
	p.Pins, p.Recent = label(p.Pins), label(p.Recent)
	return p, nil
}

func (s *Service) checkPlace(ctx context.Context, by Actor, x Place) error {
	switch {
	case x.Kind == "entry" && x.Ref != "" && len(x.Ref) <= 200:
		return nil
	case x.Kind == "case":
		c, err := s.S.GetCase(ctx, x.Ref)
		if err != nil {
			return err
		}
		if !s.Access(ctx, by, c).Can("view") {
			return ErrForbidden
		}
		return nil
	}
	return invalid("unknown place")
}

// Pin keeps an entry or a case at hand, or lets it go.
func (s *Service) Pin(ctx context.Context, by Actor, x Place, on bool) error {
	x.Label = ""
	if on {
		if err := s.checkPlace(ctx, by, x); err != nil {
			return err
		}
	}
	what := map[bool]string{true: "places.pin", false: "places.unpin"}[on]
	return s.record(ctx, by, what, "user", by.ID, map[string]any{"place": x.Kind, "ref": x.Ref}, func(ctx context.Context) error {
		full := false
		err := s.changePlaces(ctx, by, func(p *Places) {
			p.Pins = slices.DeleteFunc(p.Pins, func(y Place) bool { return y == x })
			if full = on && len(p.Pins) >= maxPins; on && !full {
				p.Pins = append(p.Pins, x)
			}
		})
		if full {
			return invalid("at most %d things can be pinned", maxPins)
		}
		return err
	})
}

// Visited notes a case as opened. It is a help for the person, like the
// history of a browser; that a case was viewed is in the audit trail anyway.
func (s *Service) Visited(ctx context.Context, by Actor, caseID string) error {
	x := Place{Kind: "case", Ref: caseID}
	if err := s.checkPlace(ctx, by, x); err != nil {
		return err
	}
	return s.changePlaces(ctx, by, func(p *Places) {
		p.Recent = slices.DeleteFunc(p.Recent, func(y Place) bool { return y == x })
		p.Recent = append([]Place{x}, p.Recent[:min(len(p.Recent), maxRecent-1)]...)
	})
}

// ---- period

// PeriodView is the year an app is looked at in, and those to choose from.
type PeriodView struct {
	By    string `json:"by"` // fiscalYear | calendarYear
	Years []int  `json:"years"`
	Year  int    `json:"year"` // chosen by the person, else the usual one; 0 = every year
}

type caseYears struct {
	years []int
	first *time.Time
}

func yearOf(by string, t time.Time) int {
	if by == "calendarYear" {
		return t.Year()
	}
	return budgetYear(t)
}

func (s *Service) periodView(ctx context.Context, by Actor, app string, p *store.AppPeriod) *PeriodView {
	now := yearOf(p.By, s.Now().In(time.Local))
	usual := now + p.Ahead
	has := s.years.get(s.tkey(ctx, app), time.Minute, func() (caseYears, error) {
		ys, first, err := s.S.CaseYears(ctx, app)
		return caseYears{ys, first}, err
	})
	from, to := min(now, usual), max(now, usual)
	if has.first != nil {
		from = min(from, yearOf(p.By, has.first.In(time.Local)))
	}
	if n := len(has.years); n > 0 && p.By == "fiscalYear" {
		from, to = min(from, has.years[0]), max(to, has.years[n-1])
	}
	out := &PeriodView{By: p.By, Year: usual, Years: []int{}}
	for y := to; y >= max(from, to-19); y-- {
		out.Years = append(out.Years, y)
	}
	if mine, err := s.places(ctx, by, app); err == nil && mine.Year != nil && (*mine.Year == 0 || slices.Contains(out.Years, *mine.Year)) {
		out.Year = *mine.Year
	}
	return out
}

// SetYear remembers the year a person works in.
func (s *Service) SetYear(ctx context.Context, by Actor, year int) error {
	la := s.appContent(ctx)
	if la == nil || la.content.Period == nil {
		return invalid("this app does not work by year")
	}
	if year != 0 && (year < 1900 || year > 2200) {
		return invalid("%d is not a year", year)
	}
	return s.changePlaces(ctx, by, func(p *Places) { p.Year = &year })
}

// inYear narrows a list to the year an app is looked at in.
func (s *Service) inYear(ctx context.Context, q *store.HeadQuery, app string, year int) {
	la := s.appContent(ctx)
	if la == nil {
		la = s.liveApps(ctx)[app]
	}
	if year == 0 || la == nil || la.content.Period == nil {
		return
	}
	from, to := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local), time.Date(year+1, 1, 1, 0, 0, 0, 0, time.Local)
	if la.content.Period.By == "fiscalYear" {
		q.Year, from, to = year, from.AddDate(0, -3, 0), to.AddDate(0, -3, 0)
	}
	q.From, q.To = &from, &to
}

// ---- numbers of the menu

// counterCache keeps the numbers a person sees for half a minute: every page
// asks for them, and a list is counted over all its cases.
type counterCache struct {
	mu sync.Mutex
	m  map[string]counted
}

type counted struct {
	at time.Time
	n  int
}

func (c *counterCache) get(key string, now time.Time) (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	x, ok := c.m[key]
	return x.n, ok && now.Sub(x.at) < 30*time.Second
}

func (c *counterCache) put(key string, now time.Time, n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) > 5000 || c.m == nil {
		c.m = map[string]counted{}
	}
	c.m[key] = counted{now, n}
}

// MenuCounts are the numbers beside the entries of the app's menu, by the key
// of the entry. Work waiting does not follow the year: it waits all the same.
func (s *Service) MenuCounts(ctx context.Context, by Actor, year int) (map[string]int, error) {
	v, err := s.App(ctx, by, nil)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	look, _ := withGlance(ctx) // who the person is and what they work on is asked once for all lists
	work := -1
	for _, m := range v.Menu {
		ref := m.Count
		if ref == "own" && m.Kind == "list" {
			ref = m.Ref
		}
		switch {
		case ref == "none" || ref == "own" || ref == "" && m.Kind != "work":
			continue
		case ref == "" || ref == "work":
			if work < 0 {
				ws, err := s.Inbox(ctx, by, false)
				if err != nil {
					return nil, err
				}
				work = len(ws)
			}
			out[m.Key] = work
			continue
		}
		key := s.tkey(ctx, strings.Join([]string{v.Key, strconv.Itoa(v.Release), strconv.FormatBool(v.Preview), by.ID, strings.Join(by.Roles, ","), strconv.Itoa(year), ref}, "|"))
		n, ok := s.counters.get(key, s.Now())
		if !ok || v.Preview {
			a, err := s.CaseTable(look, by, ListAsk{List: ref, Year: year, Only: true})
			if err != nil {
				continue // a list that is gone has no number; the check of the app says so
			}
			n = a.Total
			s.counters.put(key, s.Now(), n)
		}
		out[m.Key] = n
	}
	return out, nil
}
