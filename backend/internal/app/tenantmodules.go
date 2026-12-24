package app

// Base modules: an organisation can begin with apps that are already there.
// A module is a solution pack like any other (starters.go of
// internal/starters says where they lie). What it brings are the ordinary
// case types, forms, pages, dashboards and apps of the builder; nothing here
// or anywhere else knows a module by its name.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Module is a solution pack with a version that an organisation can begin with.
type Module struct {
	Key, Version string
	Title        store.Text
	// App is what Import will bring in: a change made here counts. nil when
	// the pack holds case types only.
	App *AppFile
	// Import is the ordinary import. It returns the versions of case types it
	// made, all drafts.
	Import func(ctx context.Context, s *Service, by Actor) ([]string, error)
}

// ModuleMade says what a new organisation got from a module.
type ModuleMade struct {
	Key       string     `json:"key"`
	Version   string     `json:"version"`
	Title     store.Text `json:"title"`
	App       string     `json:"app,omitempty"`
	AppID     string     `json:"appId,omitempty"`
	Release   int        `json:"release,omitempty"`
	CaseTypes []string   `json:"caseTypes"` // names
	Roles     []RoleMade `json:"roles,omitempty"`
	Everyone  bool       `json:"everyone,omitempty"` // whoever has an account may open the app
	Site      bool       `json:"site,omitempty"`     // its pages for the public wait in the draft
	// Waits names the systems the app needs: it stays a draft until they are chosen.
	Waits []store.Text `json:"waits,omitempty"`
}

// RoleMade is a role of the organisation the app is used with. Nobody has it yet.
type RoleMade struct {
	Key  string     `json:"key"`
	Name store.Text `json:"name"`
}

// moduleApprover puts the modules of a new organisation to use. Publishing
// takes two people, and a new organisation has one; this second one exists
// only here, while the organisation is being made, and says so in the trail.
var moduleApprover = SystemActor("new-organisation", RoleApprover)

// beginWith brings modules into the organisation CreateTenant is making and
// publishes them. It must stay a part of CreateTenant's transaction: a living
// organisation gets modules as drafts, and its own people publish them. So it
// refuses an organisation that has a case type or an app already.
func (s *Service) beginWith(ctx context.Context, first Actor, chosenBy string, ms []Module) ([]ModuleMade, error) {
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	as, err := s.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	if len(ps)+len(as) > 0 {
		return nil, conflict("this organisation has case types already: create it without modules and add them inside it")
	}
	var out []ModuleMade
	for _, m := range ms {
		x, err := s.beginWithOne(ctx, first, chosenBy, m)
		if err != nil {
			for _, kind := range []error{ErrInvalid, ErrConflict, ErrForbidden, store.ErrNotFound} {
				if errors.Is(err, kind) { // something in the module: said to the person who chose it
					return nil, invalid("the organisation was not created. The module %q cannot be used: %s", m.Title.String(), strings.TrimPrefix(why(err), ErrConflict.Error()+": "))
				}
			}
			return nil, fmt.Errorf("module %s: %w", m.Key, err)
		}
		out = append(out, *x)
	}
	return out, nil
}

func (s *Service) beginWithOne(ctx context.Context, first Actor, chosenBy string, m Module) (*ModuleMade, error) {
	out := &ModuleMade{Key: m.Key, Version: m.Version, Title: m.Title}
	var access store.AppAccess
	if m.App != nil {
		if _, err := s.S.GetApp(ctx, m.App.Key); err == nil {
			return nil, conflict("another module has an app at the address %q", m.App.Key)
		}
		var err error
		if out.Roles, access, err = s.moduleRoles(ctx, first, m); err != nil {
			return nil, err
		}
		out.Everyone = access.Everyone
	}
	vids, err := m.Import(ctx, s, first)
	if err != nil {
		return nil, err
	}
	if m.App != nil {
		out.App, out.AppID = m.App.Key, s.ID(ctx, store.KindApp, m.App.Key)
		if out.Release, out.Site, err = s.firstRelease(ctx, first, m, access); err != nil {
			return nil, err
		}
		if out.Release == 0 {
			for _, n := range m.App.Content.Needs {
				out.Waits = append(out.Waits, n.Name)
			}
		}
	}
	// case types that are in no app, for example those another one opens
	for _, vid := range vids {
		v, err := s.S.GetVersion(ctx, vid)
		if err != nil {
			return nil, err
		}
		name := s.typeName(ctx, v.ProcessKey)
		if !contains(out.CaseTypes, name) {
			out.CaseTypes = append(out.CaseTypes, name)
		}
		if v.Status == store.Draft {
			if _, err := s.Transition(ctx, first, vid, "submit"); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			for _, x := range []string{"approve", "publish"} {
				if _, err := s.Transition(ctx, moduleApprover, vid, x); err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
			}
		}
	}
	if err := s.S.PutDoc(ctx, moduleDoc, m.Key, ModuleHere{Key: m.Key, Version: m.Version, App: out.App, By: first.ID, At: s.Now()}); err != nil {
		return nil, err
	}
	return out, s.audit(ctx, moduleApprover, "module.begin", "module", m.Key, map[string]any{"version": m.Version, "app": out.App, "release": out.Release,
		"caseTypes": out.CaseTypes, "chosenBy": chosenBy})
}

// moduleRoles makes the roles of the organisation that the roles of the app
// are given to, so that people can get them, and says who may open the app:
// those roles, or everyone where everyone may open cases in it.
func (s *Service) moduleRoles(ctx context.Context, first Actor, m Module) ([]RoleMade, store.AppAccess, error) {
	var access store.AppAccess
	var made []RoleMade
	titles := map[string]store.Text{}
	taken := map[string]bool{}
	for k, n := range s.RoleTitles(ctx) {
		titles[k] = n
		taken[strings.ToLower(n.Th)], taken[strings.ToLower(n.En)] = true, true
	}
	rs := slices.Clone(m.App.Content.Roles)
	for i, r := range rs {
		own := slices.DeleteFunc(slices.Clone(r.Roles), func(x string) bool { return strings.HasPrefix(x, "cm:") }) // rights over the system are no roles of an app
		if len(own) == 0 {
			own = []string{r.Key}
		}
		rs[i].Roles = own
		for _, k := range own {
			if !contains(access.Roles, k) {
				access.Roles = append(access.Roles, k)
			}
			if _, there := titles[k]; !there {
				n := r.Name
				if n.String() == "" || len(own) > 1 {
					n = store.Text{Th: k}
				}
				if taken[strings.ToLower(n.Th)] || n.En != "" && taken[strings.ToLower(n.En)] { // two modules have a "clerk"
					n.Th = firstNonEmpty(n.Th, n.En) + " (" + m.Title.String() + ")"
					if n.En != "" {
						n.En += " (" + m.Title.In("en") + ")"
					}
				}
				titles[k] = n
				taken[strings.ToLower(n.Th)], taken[strings.ToLower(n.En)] = true, true
			}
			if !slices.ContainsFunc(made, func(x RoleMade) bool { return x.Key == k }) {
				made = append(made, RoleMade{Key: k, Name: titles[k]})
			}
		}
	}
	m.App.Content.Roles = rs
	for _, p := range m.App.Content.Parts {
		access.Everyone = access.Everyone || slices.ContainsFunc(p.Rules, func(r store.AppPartRule) bool { return r.Role == "*" && r.Create })
	}
	if len(titles) > 0 {
		if _, err := s.SaveRoleTitles(ctx, first, titles); err != nil {
			return nil, access, err
		}
	}
	return made, access, nil
}

// firstRelease publishes the app of a module as any app is published: asked
// for by the first administrator, checked, and approved by moduleApprover.
//
// What the public would see is left out and stays in the draft (site): it
// holds places for the name, the address and the privacy notice of the
// organisation, and only its own people can fill those in and approve them.
//
// An app that works with other systems stays a draft as a whole: none of them
// can stand in a new organisation.
func (s *Service) firstRelease(ctx context.Context, first Actor, m Module, access store.AppAccess) (no int, site bool, err error) {
	a, err := s.S.GetApp(ctx, m.App.Key)
	if err != nil {
		return 0, false, err
	}
	if len(a.Draft.Linked) > 0 {
		_, err = s.SaveApp(ctx, first, a.Key, AppEdit{Rev: a.Rev, Draft: &a.Draft, Access: &access})
		return 0, false, err
	}
	whole, inside := a.Draft, a.Draft
	site = whole.Site != nil
	inside.Site, inside.Parts = nil, slices.Clone(whole.Parts)
	for i := range inside.Parts {
		site = site || inside.Parts[i].Public != nil
		inside.Parts[i].Public = nil
	}
	if a, err = s.SaveApp(ctx, first, a.Key, AppEdit{Rev: a.Rev, Draft: &inside, Access: &access}); err != nil {
		return 0, false, err
	}
	if no, err = s.publishModule(ctx, first, m, a); err != nil || !site {
		return no, site, err
	}
	if a, err = s.S.GetApp(ctx, a.Key); err != nil {
		return 0, false, err
	}
	_, err = s.SaveApp(ctx, first, a.Key, AppEdit{Rev: a.Rev, Draft: &whole})
	return no, site, err
}

func (s *Service) publishModule(ctx context.Context, first Actor, m Module, a *store.App) (int, error) {
	checks, err := s.CheckApp(ctx, a, &a.Draft)
	if err != nil {
		return 0, err
	}
	var bad []string
	for _, c := range checks {
		if c.Level != "error" {
			continue
		}
		var args []string
		for k, v := range c.Args {
			args = append(args, k+" "+v)
		}
		sort.Strings(args)
		bad = append(bad, strings.TrimSpace(c.Code+" "+strings.Join(args, ", ")))
	}
	if len(bad) > 0 {
		return 0, invalid("its app cannot be published: %s", strings.Join(bad, "; "))
	}
	r, err := s.RequestRelease(ctx, first, a.Key, m.Title.String()+" "+m.Version)
	if err != nil {
		return 0, err
	}
	if _, err := s.DecideRelease(ctx, moduleApprover, a.Key, r.No, true, ""); err != nil {
		return 0, err
	}
	return r.No, nil
}

// ---- modules of a living organisation

const moduleDoc = "module"

// ModuleHere says which version of a module was brought in last, and when.
type ModuleHere struct {
	Key     string    `json:"key"`
	Version string    `json:"version"`
	App     string    `json:"app,omitempty"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

// ModulesHere are the modules brought in so far, by key.
func (s *Service) ModulesHere(ctx context.Context) (map[string]ModuleHere, error) {
	ms, err := docs[ModuleHere](ctx, s, moduleDoc, "")
	if err != nil {
		return nil, err
	}
	out := map[string]ModuleHere{}
	for _, m := range ms {
		out[m.Key] = *m
	}
	return out, nil
}

// NoteModule writes down that a module was imported into a living
// organisation. It belongs into the transaction of the import.
func (s *Service) NoteModule(ctx context.Context, by Actor, m Module, again bool) error {
	if !by.Has(RoleDesigner) || by.Preview {
		return ErrForbidden
	}
	app := ""
	if m.App != nil {
		app = m.App.Key
	}
	return s.record(ctx, by, "module.add", "module", m.Key, map[string]any{"version": m.Version, "app": app, "again": again}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, moduleDoc, m.Key, ModuleHere{Key: m.Key, Version: m.Version, App: app, By: by.ID, At: s.Now()})
	})
}
