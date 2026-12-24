package app

// The calendars of an app in a pack: what was planned goes along when the app
// is taken to another place. There it is data that people change, so a later
// import only adds what no import brought before.

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// CalendarFile is a calendar without who keeps it. In a pack written by hand
// the ids may be names.
type CalendarFile struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	About      string          `json:"about,omitempty"`
	Groups     []PlanGroup     `json:"groups,omitempty"`
	Read       []string        `json:"read,omitempty"`
	Edit       []string        `json:"edit,omitempty"`
	Activities []CalendarEntry `json:"activities,omitempty"`
}

// CalendarEntry is an activity without its files.
type CalendarEntry struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Group   string `json:"group,omitempty"`
	From    string `json:"from"` // yyyy-mm-dd
	To      string `json:"to,omitempty"`
	Org     string `json:"org,omitempty"`
	Status  string `json:"status,omitempty"`
	Note    string `json:"note,omitempty"`
	Process string `json:"process,omitempty"`
	Copied  string `json:"copied,omitempty"`
}

// packCalendars are the calendars of an app with all their activities.
func (s *Service) packCalendars(ctx context.Context, app string) ([]CalendarFile, error) {
	ps, err := docs[Plan](ctx, s, "plan", "")
	if err != nil {
		return nil, err
	}
	var out []CalendarFile
	for _, p := range ps {
		if p.App != app {
			continue
		}
		as, err := s.activities(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		f := CalendarFile{ID: p.ID, Name: p.Name, About: p.About, Groups: p.Groups, Read: p.Read, Edit: p.Edit}
		for _, a := range as {
			f.Activities = append(f.Activities, CalendarEntry{ID: a.ID, Title: a.Title, Group: a.Group, From: a.From, To: a.To, Org: a.Org, Status: a.Status, Note: a.Note, Process: a.Process, Copied: a.Copied})
		}
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b CalendarFile) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// importCalendars brings the calendars of a pack to an app and says under
// which id each stands here.
func (s *Service) importCalendars(ctx context.Context, by Actor, app string, fs []CalendarFile) (map[string]string, error) {
	at := map[string]string{}
	for _, f := range fs {
		if f.Name = strings.TrimSpace(f.Name); f.Name == "" {
			return nil, invalid("the calendar needs a name")
		}
		name := firstNonEmpty(f.ID, f.Name)
		own := id.Of("calendar", app, name)
		key, p := own, &Plan{}
		if id.Valid(name) {
			key = name
		}
		err := s.S.GetDoc(ctx, "plan", key, p)
		if err == nil && p.App != app { // it is that of another app here
			key, p = own, &Plan{}
			err = s.S.GetDoc(ctx, "plan", key, p)
		}
		if isNotFound(err) {
			p, err = &Plan{ID: key, App: app, Name: f.Name, About: f.About, Groups: f.Groups, Read: f.Read, Edit: f.Edit, Owner: by.ID}, nil
			if p.Groups == nil {
				p.Groups = []PlanGroup{}
			}
		}
		if err != nil {
			return nil, err
		}
		if err := s.importActivities(ctx, by, p, f); err != nil {
			return nil, err
		}
		at[f.ID] = key
	}
	return at, nil
}

// importActivities adds what no import brought to this calendar before. What
// is there stays as people have it, and what they deleted stays away.
func (s *Service) importActivities(ctx context.Context, by Actor, p *Plan, f CalendarFile) error {
	if err := s.S.Lock(ctx, "calendar "+p.ID); err != nil {
		return err
	}
	have, err := s.activities(ctx, p.ID)
	if err != nil {
		return err
	}
	var add []*Activity
	came := len(p.Came)
	for _, x := range f.Activities {
		a := &Activity{ID: x.ID, Title: x.Title, Group: x.Group, From: x.From, To: x.To, Org: x.Org, Status: x.Status, Note: x.Note, Process: x.Process, Copied: x.Copied}
		if !id.Valid(a.ID) {
			a.ID = id.Of("activity", p.ID, firstNonEmpty(x.ID, x.From+" "+x.Title))
		}
		if contains(p.Came, a.ID) {
			continue
		}
		p.Came = append(p.Came, a.ID)
		if slices.ContainsFunc(have, func(y *Activity) bool { return y.ID == a.ID }) {
			continue
		}
		of := func(g PlanGroup) bool { return g.Key == a.Group }
		if g := slices.IndexFunc(f.Groups, of); g >= 0 && !slices.ContainsFunc(p.Groups, of) {
			p.Groups = append(slices.Clip(p.Groups), f.Groups[g])
		}
		// what does not exist here is left open
		if !slices.ContainsFunc(p.Groups, of) {
			a.Group = ""
		}
		if _, err := s.S.GetOrg(ctx, a.Org); a.Org != "" && isNotFound(err) {
			a.Org = ""
		}
		if _, err := s.S.GetProcess(ctx, a.Process); a.Process != "" && isNotFound(err) {
			a.Process = ""
		}
		if err := s.checkActivity(ctx, p, a); err != nil {
			return err
		}
		add = append(add, a)
	}
	if len(add) == 0 && p.Rev > 0 {
		if len(p.Came) == came {
			return nil
		}
		return s.S.PutDoc(ctx, "plan", p.ID, p) // it was exported here: noted, nothing changed
	}
	if len(have)+len(add) > maxActivities {
		return invalid("a calendar holds at most %d activities", maxActivities)
	}
	return s.record(ctx, by, "calendar.save", "calendar", p.ID, map[string]any{"name": p.Name, "activities": len(add), "import": true}, func(ctx context.Context) error {
		for _, a := range add {
			if err := s.putActivity(ctx, by, p.ID, a); err != nil {
				return err
			}
		}
		p.Rev, p.At, p.By = p.Rev+1, s.Now(), by.ID
		return s.S.PutDoc(ctx, "plan", p.ID, p)
	})
}

// calendarsAt lets the menu lead to the calendars where they stand here.
func calendarsAt(menu []store.AppMenu, at map[string]string) []store.AppMenu {
	menu = slices.Clone(menu)
	for i := range menu {
		if m := &menu[i]; m.Kind == "calendar" && m.Ref != "" && at[m.Ref] != "" {
			m.Ref = at[m.Ref]
		}
	}
	return menu
}
