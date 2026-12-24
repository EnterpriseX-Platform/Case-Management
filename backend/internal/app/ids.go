package app

// Inside, everything goes by its name (key); the id lives at the door. What
// comes in is turned from id to key before any right is looked at, what goes
// out from key to id: a rule that is asked with an id knows nothing about it.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// idTable are the things of one kind by both of their names. Many requests
// share it: nobody writes into it.
type idTable struct{ id, key map[string]string } // id by key, key by id

// idsOf is the table of a kind as it was at most five seconds ago. It never
// looks into an app, so whatever prepares the apps may ask it.
func (s *Service) idsOf(ctx context.Context, kind string) *idTable {
	t := s.ids.get(s.tkey(ctx, kind), 5*time.Second, func() (*idTable, error) {
		m, err := s.S.Idents(ctx, kind)
		if err != nil {
			return nil, err
		}
		t := &idTable{id: m, key: make(map[string]string, len(m))}
		for k, x := range m {
			t.key[x] = k
		}
		return t, nil
	})
	if t == nil { // never read so far
		return &idTable{}
	}
	return t
}

// flushIDs forgets the table of a kind after something was made or deleted.
func (s *Service) flushIDs(ctx context.Context, kinds ...string) {
	for _, k := range kinds {
		s.ids.flush(s.tkey(ctx, k))
	}
}

// copyOf finds a dashboard, report or page among the copies the app of the
// request works with: an app that went back to an earlier release shows things
// that may be deleted since.
func (s *Service) copyOf(ctx context.Context, kind, ref string) store.Ident {
	if kind != store.KindDashboard && kind != store.KindReport && kind != store.KindScreen {
		return store.Ident{}
	}
	la := s.appContent(ctx)
	if la == nil {
		return store.Ident{}
	}
	var all []store.Ident
	switch kind {
	case store.KindDashboard:
		for i := range la.content.Dashboards {
			all = append(all, store.Ident{ID: la.content.Dashboards[i].UID, Key: la.content.Dashboards[i].ID})
		}
	case store.KindReport:
		for i := range la.content.Reports {
			all = append(all, store.Ident{ID: la.content.Reports[i].UID, Key: la.content.Reports[i].ID})
		}
	default:
		for i := range la.content.Screens {
			all = append(all, store.Ident{ID: la.content.Screens[i].ID, Key: la.content.Screens[i].Key})
		}
	}
	var named store.Ident
	for _, x := range all {
		if !id.Valid(x.ID) { // of an old release
			x.ID = ""
		}
		if x.ID != "" && x.ID == ref {
			return x
		}
		if x.Key == ref {
			named = x
		}
	}
	return named
}

// Key is the name of a thing by its id or its name. An id nobody has: ErrNotFound.
// What is not shaped like an id comes back untouched, without asking.
func (s *Service) Key(ctx context.Context, kind, ref string) (string, error) {
	if !id.Valid(ref) {
		return ref, nil
	}
	if x := s.copyOf(ctx, kind, ref); x.Key != "" {
		return x.Key, nil
	}
	x, err := s.S.Ident(ctx, kind, ref)
	return x.Key, err
}

// KeyOr is Key for a filter: what is unknown stays as it is.
func (s *Service) KeyOr(ctx context.Context, kind, ref string) string {
	if k, err := s.Key(ctx, kind, ref); err == nil {
		return k
	}
	return ref
}

// RememberedKey is KeyOr out of the remembered table alone, for whoever may
// not cause a question to the database with an id made up.
func (s *Service) RememberedKey(ctx context.Context, kind, ref string) string {
	if !id.Valid(ref) {
		return ref
	}
	return firstNonEmpty(s.idsOf(ctx, kind).key[ref], ref)
}

// Keys turns ids inside a body into names, in place; empty ones stay.
func (s *Service) Keys(ctx context.Context, kind string, refs ...*string) error {
	for _, r := range refs {
		k, err := s.Key(ctx, kind, *r)
		if err != nil {
			return err
		}
		*r = k
	}
	return nil
}

// ID is the id of a thing by its name, "" when there is none (deleted). An id
// stays what it is.
func (s *Service) ID(ctx context.Context, kind, key string) string {
	if key == "" {
		return ""
	}
	if x := s.copyOf(ctx, kind, key); x.ID != "" {
		return x.ID
	}
	t := s.idsOf(ctx, kind)
	if t.key[key] != "" {
		return key
	}
	if x := t.id[key]; x != "" {
		return x
	}
	x, err := s.S.Ident(ctx, kind, key) // made a moment ago
	if err != nil {
		return ""
	}
	return x.ID
}

// IDTable are the ids of what the caller may list, by kind and key. The kinds
// have the words of answers: process, form, screen, app, list, dashboard,
// report, queue; caselist are the saved lists of cases (?list= of an address),
// source the systems outside, told to administrators only.
type IDTable map[string]map[string]string

func (t IDTable) put(kind, key, x string) {
	if id.Valid(x) {
		t[kind][key] = x
	}
}

// IDTable tells what the lists of these things tell already; inside an app
// only what belongs to it.
func (s *Service) IDTable(ctx context.Context, by Actor) (IDTable, error) {
	out := IDTable{}
	for _, k := range []string{"process", "form", "screen", "app", "list", "dashboard", "report", "queue", "caselist", "source"} {
		out[k] = map[string]string{}
	}
	ps, err := s.Processes(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		out.put("process", p.Key, p.ID)
	}
	ds, err := s.Dashboards(ctx, by)
	if err != nil && !errors.Is(err, ErrForbidden) {
		return nil, err
	}
	for _, d := range ds {
		out.put("dashboard", d.ID, firstNonEmpty(d.UID, s.ID(ctx, store.KindDashboard, d.ID)))
	}
	cs, err := s.CaseLists(ctx, by)
	if err != nil {
		return nil, err
	}
	for _, v := range cs.Lists {
		out.put("caselist", v.ID, v.UID)
	}
	la := s.appContent(ctx)
	if la != nil {
		return out, s.appIDs(ctx, by, la, out)
	}
	rs, err := s.ReportTemplates(ctx, by)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		out.put("report", r.ID, r.UID)
	}
	ls, err := s.Lists(ctx, by)
	if err != nil {
		return nil, err
	}
	for _, l := range ls {
		out.put("list", l.Key, l.ID)
	}
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	live := s.liveApps(ctx)
	for _, a := range as {
		x := live[a.Key]
		if s.mayDesign(by, a) || s.mayDecide(by, a) || by.duty(a, "auditor", "dpo") || x != nil && x.app.Status == "live" && s.member(by, x) {
			out.put("app", a.Key, a.ID)
		}
	}
	if by.Has(RoleAdmin) {
		srcs, err := docs[Source](ctx, s, "source", "")
		if err != nil {
			return nil, err
		}
		for _, x := range srcs {
			out.put("source", x.ID, x.ID) // it has no other key
		}
	}
	// everybody who is signed in may list these
	for word, kind := range map[string]string{"form": store.KindForm, "screen": store.KindScreen, "queue": store.KindQueue} {
		m, err := s.S.Idents(ctx, kind)
		if err != nil {
			return nil, err
		}
		for k, x := range m {
			if kind != store.KindQueue || !strings.HasPrefix(k, "_") {
				out.put(word, k, x)
			}
		}
	}
	return out, nil
}

// appIDs are those of the app a request is made in: itself, its pages and its
// reports, the copies of the release included.
func (s *Service) appIDs(ctx context.Context, by Actor, la *liveApp, out IDTable) error {
	out.put("app", la.app.Key, firstNonEmpty(la.app.ID, s.ID(ctx, store.KindApp, la.app.Key)))
	v, err := s.App(ctx, by, nil)
	if err != nil {
		return err
	}
	for _, m := range v.Menu { // a menu may show a list that is not among one's own
		if m.Kind == "list" && listOf(la.content, m.Ref) != nil {
			out.put("caselist", m.Ref, listID(la.app, m.Ref))
		}
	}
	rs, err := s.appReports(ctx, by)
	if err != nil {
		return err
	}
	for _, r := range rs {
		out.put("report", r.ID, firstNonEmpty(r.UID, s.ID(ctx, store.KindReport, r.ID)))
	}
	var keys []string
	if _, preview := ctx.Value(previewKey{}).(*store.App); preview {
		scs, err := s.appScreens(ctx, la.content)
		if err != nil {
			return err
		}
		for _, sc := range scs {
			keys = append(keys, sc.Key)
		}
	} else {
		for i := range la.content.Screens {
			keys = append(keys, la.content.Screens[i].Key)
		}
	}
	for _, k := range keys {
		if !s.pageHidden(ctx, by, la, k) {
			out.put("screen", k, s.ID(ctx, store.KindScreen, k))
		}
	}
	return nil
}

// NewKey refuses a name for a new thing that looks like an id.
func NewKey(key string) error {
	if id.Valid(strings.TrimSpace(key)) {
		return invalid("the key %s looks like an id: choose a readable one", strings.TrimSpace(key))
	}
	return nil
}

// partID is the id somebody sent for a rule, a contact, a round: only one that
// is there counts, whatever it looks like. Everything else gets a new one.
func partID(sent string, there bool) string {
	if sent == "" || !there {
		return id.New()
	}
	return sent
}

// withinApp is a request as it would be made in an app, for what stands in it.
func withinApp(ctx context.Context, key string) context.Context {
	if key == engine.AppOf(ctx) {
		return ctx
	}
	return engine.WithApp(context.WithValue(ctx, previewKey{}, nil), key) // the preview is of another app
}
