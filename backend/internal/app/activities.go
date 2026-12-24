package app

// Calendars of activities: what an organisation (or an app) plans over a
// budget year, by group, with dates, the organisation responsible and how far
// it is. A calendar says who sees it and who changes its activities; it is
// kept by its owner and administrators.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

const maxActivities = 2000 // in one calendar

type PlanGroup struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Plan struct {
	ID     string      `json:"id"`
	App    string      `json:"app,omitempty"`
	Name   string      `json:"name"`
	About  string      `json:"about,omitempty"`
	Groups []PlanGroup `json:"groups"`
	Read   []string    `json:"read,omitempty"` // roles; none = everyone
	Edit   []string    `json:"edit,omitempty"` // roles that change activities, beside the owner
	Owner  string      `json:"owner"`
	Rev    int         `json:"rev"`
	At     time.Time   `json:"at"`
	By     string      `json:"by"`
	Came   []string    `json:"came,omitempty"` // activities an import brought (calendarpack.go), also those deleted since
	// for the person who asks
	MayEdit   bool `json:"mayEdit,omitempty"`
	MayManage bool `json:"mayManage,omitempty"`
}

var activityStates = []string{"", "doing", "done", "cancelled"} // "" = planned

type Activity struct {
	ID      string          `json:"id"`
	Plan    string          `json:"plan"`
	Title   string          `json:"title"`
	Group   string          `json:"group,omitempty"`
	From    string          `json:"from"` // yyyy-mm-dd
	To      string          `json:"to"`
	Org     string          `json:"org,omitempty"`
	Status  string          `json:"status,omitempty"`
	Note    string          `json:"note,omitempty"`
	Files   []store.FileRef `json:"files,omitempty"`
	Process string          `json:"process,omitempty"` // the case type people open for it
	Round   string          `json:"round,omitempty"`   // a round of that case type, once there are rounds; kept, not used
	Copied  string          `json:"copied,omitempty"`  // the activity of an earlier year it was made from
	Rev     int             `json:"rev"`
	At      time.Time       `json:"at"`
	By      string          `json:"by"`
}

func (s *Service) mayPlan(ctx context.Context, by Actor) bool {
	if by.Has(RoleAdmin) || by.Has(RoleDesigner) {
		return true
	}
	la := s.liveApps(ctx)[engine.AppOf(ctx)]
	return la != nil && s.mayDesign(by, la.app)
}

func (s *Service) mayManagePlan(ctx context.Context, by Actor, p *Plan) bool {
	return p.Owner == by.ID || by.Has(RoleAdmin) || p.App != "" && p.App == engine.AppOf(ctx) && s.mayPlan(ctx, by)
}

func (s *Service) planRoles(ctx context.Context, by Actor, p *Plan, roles []string) bool {
	return contains(roles, EveryoneRole) || anyOf(by, roles) || p.App != "" && anyOf(s.inApp(ctx, by, p.App), roles)
}

func (s *Service) mayEditPlan(ctx context.Context, by Actor, p *Plan) bool {
	return s.mayManagePlan(ctx, by, p) || s.planRoles(ctx, by, p, p.Edit)
}

func (s *Service) mayReadPlan(ctx context.Context, by Actor, p *Plan) bool {
	if p.App != "" && !by.Has(RoleAdmin) && !s.member(by, s.liveApps(ctx)[p.App]) && !s.mayManagePlan(ctx, by, p) {
		return false
	}
	return len(p.Read) == 0 || s.planRoles(ctx, by, p, p.Read) || s.mayEditPlan(ctx, by, p)
}

func (s *Service) forPerson(ctx context.Context, by Actor, p *Plan) *Plan {
	p.MayEdit, p.MayManage, p.Came = s.mayEditPlan(ctx, by, p), s.mayManagePlan(ctx, by, p), nil
	return p
}

// Plans lists the calendars a person sees: inside an app those of the app, and
// the one of the organisation that a menu entry or a page of the app leads to.
func (s *Service) Plans(ctx context.Context, by Actor, also string) (map[string]any, error) {
	ps, err := docs[Plan](ctx, s, "plan", "")
	if err != nil {
		return nil, err
	}
	out := []*Plan{}
	for _, p := range ps {
		if (p.App == engine.AppOf(ctx) || p.App == "" && p.ID == also) && s.mayReadPlan(ctx, by, p) {
			out = append(out, s.forPerson(ctx, by, p))
		}
	}
	slices.SortFunc(out, func(a, b *Plan) int { return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID)) })
	return map[string]any{"calendars": out, "mayAdd": s.mayPlan(ctx, by)}, nil
}

// plan loads a calendar for reading ("see"), for its activities ("edit") or
// for the calendar itself ("manage").
func (s *Service) plan(ctx context.Context, by Actor, key, want string) (*Plan, error) {
	p := &Plan{}
	if err := s.S.GetDoc(ctx, "plan", key, p); err != nil {
		return nil, err
	}
	switch {
	case !s.mayReadPlan(ctx, by, p):
		return nil, store.ErrNotFound
	case want == "edit" && !s.mayEditPlan(ctx, by, p), want == "manage" && !s.mayManagePlan(ctx, by, p):
		return nil, ErrForbidden
	}
	return p, nil
}

// checkPlan says what is wrong with a calendar.
func checkPlan(p *Plan) error {
	p.Name, p.About = strings.TrimSpace(p.Name), strings.TrimSpace(p.About)
	if p.Name == "" {
		return invalid("the calendar needs a name")
	}
	if len(p.Groups) > 30 {
		return invalid("a calendar has at most 30 groups")
	}
	seen := map[string]bool{}
	for i := range p.Groups {
		g := &p.Groups[i]
		if g.Name = strings.TrimSpace(g.Name); g.Name == "" || g.Key == "" || seen[g.Key] {
			return invalid("every group needs a name of its own")
		}
		seen[g.Key] = true
	}
	if p.Groups == nil {
		p.Groups = []PlanGroup{}
	}
	return nil
}

func (s *Service) SavePlan(ctx context.Context, by Actor, p Plan) (*Plan, error) {
	if err := checkPlan(&p); err != nil {
		return nil, err
	}
	add := p.ID == ""
	if add {
		if !s.mayPlan(ctx, by) {
			return nil, ErrForbidden
		}
		p.ID = id.New()
	}
	err := s.record(ctx, by, "calendar.save", "calendar", p.ID, map[string]any{"name": p.Name, "read": p.Read, "edit": p.Edit}, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "calendar "+p.ID); err != nil {
			return err
		}
		if add {
			p.Owner, p.App, p.Rev, p.Came = by.ID, engine.AppOf(ctx), 0, nil
		} else {
			old, err := s.plan(ctx, by, p.ID, "manage")
			if err != nil {
				return err
			}
			if old.Rev != p.Rev {
				return s.staleErr(ctx, old.By)
			}
			p.Owner, p.App, p.Came = old.Owner, old.App, old.Came
		}
		p.Rev, p.At, p.By, p.MayEdit, p.MayManage = p.Rev+1, s.Now(), by.ID, false, false
		return s.S.PutDoc(ctx, "plan", p.ID, p)
	})
	if err != nil {
		return nil, err
	}
	return s.forPerson(ctx, by, &p), nil
}

// DeletePlan removes a calendar with its activities.
func (s *Service) DeletePlan(ctx context.Context, by Actor, key string) error {
	p, err := s.plan(ctx, by, key, "manage")
	if err != nil {
		return err
	}
	as, err := docs[Activity](ctx, s, "activity", key+"/")
	if err != nil {
		return err
	}
	return s.record(ctx, by, "calendar.delete", "calendar", key, map[string]any{"name": p.Name, "activities": len(as)}, func(ctx context.Context) error {
		for _, a := range as {
			if err := s.S.DeleteDoc(ctx, "activity", key+"/"+a.ID); err != nil {
				return err
			}
		}
		return s.S.DeleteDoc(ctx, "plan", key)
	})
}

// Activities lists what a calendar holds, by date.
func (s *Service) Activities(ctx context.Context, by Actor, key string) ([]*Activity, error) {
	if _, err := s.plan(ctx, by, key, "see"); err != nil {
		return nil, err
	}
	return s.activities(ctx, key)
}

func (s *Service) activities(ctx context.Context, key string) ([]*Activity, error) {
	as, err := docs[Activity](ctx, s, "activity", key+"/")
	slices.SortFunc(as, func(a, b *Activity) int {
		return cmp.Or(strings.Compare(a.From, b.From), strings.Compare(a.To, b.To), strings.Compare(a.Title, b.Title), strings.Compare(a.ID, b.ID))
	})
	return as, err
}

// NextActivities are those that go on now or come next, from one calendar or
// from all a person sees here.
func (s *Service) NextActivities(ctx context.Context, by Actor, key string, n int) ([]*Activity, error) {
	keys := []string{key}
	if key == "" {
		ps, err := docs[Plan](ctx, s, "plan", "")
		if err != nil {
			return nil, err
		}
		keys = nil
		for _, p := range ps {
			if p.App == engine.AppOf(ctx) && s.mayReadPlan(ctx, by, p) {
				keys = append(keys, p.ID)
			}
		}
	}
	today := s.Now().In(s.localZone(ctx)).Format(time.DateOnly)
	out := []*Activity{}
	for _, k := range keys {
		as, err := s.Activities(ctx, by, k)
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			if a.To >= today && a.Status != "done" && a.Status != "cancelled" {
				out = append(out, a)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b *Activity) int { return cmp.Or(strings.Compare(a.From, b.From), strings.Compare(a.To, b.To)) })
	return out[:min(len(out), max(1, min(n, 20)))], nil
}

// checkActivity says what is wrong with an activity.
func (s *Service) checkActivity(ctx context.Context, p *Plan, a *Activity) error {
	a.Title, a.Note = strings.TrimSpace(a.Title), strings.TrimSpace(a.Note)
	if a.Title == "" {
		return invalid("the activity needs a name")
	}
	if a.To == "" {
		a.To = a.From
	}
	for _, d := range []string{a.From, a.To} {
		if t, err := time.Parse(time.DateOnly, d); err != nil || t.Year() < 1900 || t.Year() > 2200 {
			return invalid("the activity needs a day it begins and a day it ends")
		}
	}
	if a.To < a.From {
		return invalid("the activity ends before it begins")
	}
	if !contains(activityStates, a.Status) {
		return invalid("unknown status %q", a.Status)
	}
	if a.Group != "" && !slices.ContainsFunc(p.Groups, func(g PlanGroup) bool { return g.Key == a.Group }) {
		return invalid("the group is not in this calendar any more")
	}
	if a.Org != "" {
		if _, err := s.S.GetOrg(ctx, a.Org); err != nil {
			return invalid("the organisation %q is not in the list", a.Org)
		}
	}
	if a.Process != "" {
		if _, err := s.S.GetProcess(ctx, a.Process); err != nil {
			return invalid("the case type does not exist")
		}
	}
	return nil
}

func (s *Service) SaveActivity(ctx context.Context, by Actor, key string, a Activity) (*Activity, error) {
	add := a.ID == ""
	if add {
		a.ID = id.New()
	}
	err := s.record(ctx, by, "activity.save", "calendar", key, map[string]any{"activity": a.ID, "title": a.Title, "from": a.From, "to": a.To, "status": a.Status}, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "calendar "+key); err != nil {
			return err
		}
		p, err := s.plan(ctx, by, key, "edit")
		if err != nil {
			return err
		}
		if err := s.checkActivity(ctx, p, &a); err != nil {
			return err
		}
		if add {
			as, err := s.activities(ctx, key)
			if err != nil {
				return err
			}
			if len(as) >= maxActivities {
				return invalid("a calendar holds at most %d activities", maxActivities)
			}
			a.Rev, a.Copied, a.Round = 0, "", ""
		} else {
			old := &Activity{}
			if err := s.S.GetDoc(ctx, "activity", key+"/"+a.ID, old); err != nil {
				return err
			}
			if old.Rev != a.Rev {
				return s.staleErr(ctx, old.By)
			}
			a.Copied, a.Round = old.Copied, old.Round
		}
		if err := s.ownFiles(ctx, by, "activity:"+key+"/"+a.ID, a.Files); err != nil {
			return err
		}
		return s.putActivity(ctx, by, key, &a)
	})
	return &a, err
}

func (s *Service) putActivity(ctx context.Context, by Actor, key string, a *Activity) error {
	a.Plan, a.Rev, a.At, a.By = key, a.Rev+1, s.Now(), by.ID
	return s.S.PutDoc(ctx, "activity", key+"/"+a.ID, a)
}

func (s *Service) DeleteActivity(ctx context.Context, by Actor, key, aid string) error {
	if _, err := s.plan(ctx, by, key, "edit"); err != nil {
		return err
	}
	a := &Activity{}
	if err := s.S.GetDoc(ctx, "activity", key+"/"+aid, a); err != nil {
		return err
	}
	return s.record(ctx, by, "activity.delete", "calendar", key, map[string]any{"activity": aid, "title": a.Title}, func(ctx context.Context) error {
		return s.S.DeleteDoc(ctx, "activity", key+"/"+aid)
	})
}

// mayReadActivity: a file of an activity opens for who sees the calendar,
// while the activity holds it.
func (s *Service) mayReadActivity(ctx context.Context, by Actor, key, fileID string) error {
	cal, _, _ := strings.Cut(key, "/")
	if _, err := s.plan(ctx, by, cal, "see"); err != nil {
		return err
	}
	a := &Activity{}
	if err := s.S.GetDoc(ctx, "activity", key, a); err != nil {
		return err
	}
	if !slices.ContainsFunc(a.Files, func(f store.FileRef) bool { return f.ID == fileID }) {
		return ErrForbidden
	}
	return nil
}

// yearOf is the budget year (of the common era) an activity begins in.
func (a *Activity) year() int {
	t, _ := time.Parse(time.DateOnly, a.From)
	return budgetYear(t)
}

// nextYear is the same day a year later; 29 February becomes the 28th.
func nextYear(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	n := t.AddDate(1, 0, 0)
	if n.Day() != t.Day() {
		n = n.AddDate(0, 0, -n.Day())
	}
	return n.Format(time.DateOnly)
}

// CopyYear plans the activities of a budget year again for the next one, a
// year later and without what was done or attached. Those that were copied
// before are left alone, so pressing twice does no harm.
func (s *Service) CopyYear(ctx context.Context, by Actor, key string, year int) (int, error) {
	n := 0
	info := map[string]any{"from": year, "to": year + 1}
	err := s.record(ctx, by, "calendar.copy", "calendar", key, info, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "calendar "+key); err != nil {
			return err
		}
		if _, err := s.plan(ctx, by, key, "edit"); err != nil {
			return err
		}
		as, err := s.activities(ctx, key)
		if err != nil {
			return err
		}
		had := map[string]bool{}
		for _, a := range as {
			had[a.Copied] = true
		}
		for _, a := range as {
			if a.year() != year || a.Status == "cancelled" || had[a.ID] {
				continue
			}
			c := &Activity{ID: id.New(), Title: a.Title, Group: a.Group, From: nextYear(a.From), To: nextYear(a.To), Org: a.Org, Note: a.Note, Process: a.Process, Copied: a.ID}
			if n++; len(as)+n > maxActivities {
				return invalid("a calendar holds at most %d activities", maxActivities)
			}
			if err := s.putActivity(ctx, by, key, c); err != nil {
				return err
			}
		}
		if n == 0 {
			return invalid("there is nothing to copy: no activities in this year, or they were copied before")
		}
		info["activities"] = n
		return nil
	})
	return n, err
}

// ---- Excel

var activityColumns = []string{"รหัส (ห้ามแก้)", "กิจกรรม", "กลุ่ม", "วันเริ่ม", "วันสิ้นสุด", "หน่วยงาน", "สถานะ", "รายละเอียด"}
var planWords = map[string]string{"": "ตามแผน", "doing": "กำลังดำเนินการ", "done": "เสร็จแล้ว", "cancelled": "ยกเลิก"}

func thaiDay(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return fmt.Sprintf("%02d/%02d/%d", t.Day(), t.Month(), t.Year()+543)
}

// ActivitiesXLSX writes a budget year (0 = every year); the same file can be
// changed and read back.
func (s *Service) ActivitiesXLSX(ctx context.Context, by Actor, key string, year int) (*File, error) {
	p, err := s.plan(ctx, by, key, "see")
	if err != nil {
		return nil, err
	}
	as, err := s.activities(ctx, key)
	if err != nil {
		return nil, err
	}
	groups := map[string]string{}
	for _, g := range p.Groups {
		groups[g.Key] = g.Name
	}
	t := report.Table{Title: p.Name, Columns: activityColumns}
	for _, a := range as {
		if year != 0 && a.year() != year {
			continue
		}
		org := a.Org
		if o, err := s.S.GetOrg(ctx, a.Org); a.Org != "" && err == nil {
			org = o.Name
		}
		t.Rows = append(t.Rows, []any{a.ID, a.Title, groups[a.Group], thaiDay(a.From), thaiDay(a.To), org, planWords[a.Status], a.Note})
	}
	b, err := report.XLSX(t)
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, by, "calendar.export", "calendar", key, map[string]any{"rows": len(t.Rows)}); err != nil {
		return nil, err
	}
	return &File{Name: cleanName(p.Name) + ".xlsx", Type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Data: b}, nil
}

type ActivityProblem struct {
	Row  int    `json:"row"`
	What string `json:"what"`
}

type ActivityImport struct {
	Add      int               `json:"add"`
	Change   int               `json:"change"`
	Same     int               `json:"same"`
	Problems []ActivityProblem `json:"problems"`
}

// sheetDay reads a day in a cell of a sheet: also with a time behind it, and
// the number of days since 1900 that Excel makes of a date.
func sheetDay(v string) (string, bool) {
	v, _, _ = strings.Cut(strings.TrimSpace(v), " ")
	if d, ok := readDay(v); ok {
		return d, true
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n > 20000 && n < 100000 {
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(n)).Format(time.DateOnly), true
	}
	return "", false
}

// ImportActivities reads the table back: a row with a known code changes that
// activity, one without adds one. Nothing is stored while a row has a problem,
// or when it is only tried.
func (s *Service) ImportActivities(ctx context.Context, by Actor, key string, rows [][]string, try bool) (*ActivityImport, error) {
	out := &ActivityImport{Problems: []ActivityProblem{}}
	p, err := s.plan(ctx, by, key, "edit")
	if err != nil {
		return nil, err
	}
	head := slices.IndexFunc(rows, func(r []string) bool {
		return slices.Contains(r, activityColumns[1]) && slices.Contains(r, activityColumns[3])
	})
	if head < 0 {
		return nil, invalid("the table needs the columns of the file that can be downloaded here: %s", strings.Join(activityColumns[1:5], ", "))
	}
	col := map[string]int{}
	for i, h := range rows[head] {
		col[strings.TrimSpace(h)] = i
	}
	orgs, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	org := map[string]string{}
	for _, o := range orgs {
		org[o.Name] = o.Code
	}
	for _, o := range orgs { // a code wins over a name
		org[o.Code] = o.Code
	}
	have := func(as []*Activity) map[string]*Activity {
		m := map[string]*Activity{}
		for _, a := range as {
			m[a.ID] = a
		}
		return m
	}
	read := func(ctx context.Context) ([]*Activity, error) {
		as, err := s.activities(ctx, key)
		if err != nil {
			return nil, err
		}
		was, seen := have(as), map[string]bool{}
		var put []*Activity
		*out = ActivityImport{Problems: []ActivityProblem{}}
		for i, r := range rows[head+1:] {
			no := head + 2 + i
			cell := func(c int) string {
				if at, ok := col[activityColumns[c]]; ok && at < len(r) {
					return strings.TrimSpace(r[at])
				}
				return ""
			}
			if strings.Join(r, "") == "" {
				continue
			}
			bad := func(f string, a ...any) {
				out.Problems = append(out.Problems, ActivityProblem{no, fmt.Sprintf(f, a...)})
			}
			a := Activity{}
			if c := cell(0); c != "" {
				if was[c] == nil || seen[c] {
					bad("the code %q is not in this calendar, or stands twice: leave it empty for a new activity", c)
					continue
				}
				a, seen[c] = *was[c], true
			}
			old := a
			a.Title, a.Note = cell(1), cell(7)
			var ok, ok2 bool
			a.From, ok = sheetDay(cell(3))
			if a.To, ok2 = sheetDay(cell(4)); cell(4) == "" {
				a.To, ok2 = a.From, true
			}
			if !ok || !ok2 {
				bad("the dates cannot be read: write day/month/year")
				continue
			}
			a.Group = ""
			if g := cell(2); g != "" {
				at := slices.IndexFunc(p.Groups, func(x PlanGroup) bool { return x.Name == g })
				if at < 0 {
					bad("the group %q is not in this calendar", g)
					continue
				}
				a.Group = p.Groups[at].Key
			}
			if a.Org = org[cell(5)]; a.Org == "" && cell(5) != "" {
				bad("the organisation %q is not in the list", cell(5))
				continue
			}
			state, known := "", cell(6) == ""
			for k, w := range planWords {
				if w == cell(6) {
					state, known = k, true
				}
			}
			if !known {
				bad("unknown status %q", cell(6))
				continue
			}
			a.Status = state
			if err := s.checkActivity(ctx, p, &a); err != nil {
				bad("%s", strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
				continue
			}
			switch {
			case a.ID == "":
				a.ID = id.New()
				out.Add++
			case a.Title == old.Title && a.Note == old.Note && a.From == old.From && a.To == old.To && a.Group == old.Group && a.Org == old.Org && a.Status == old.Status:
				out.Same++
				continue
			default:
				out.Change++
			}
			put = append(put, &a)
		}
		if len(as)+out.Add > maxActivities {
			return nil, invalid("a calendar holds at most %d activities", maxActivities)
		}
		return put, nil
	}
	if try {
		_, err := read(ctx)
		return out, err
	}
	info := map[string]any{}
	err = s.record(ctx, by, "calendar.import", "calendar", key, info, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "calendar "+key); err != nil {
			return err
		}
		put, err := read(ctx)
		if err != nil {
			return err
		}
		if len(out.Problems) > 0 {
			return invalid("line %d: %s", out.Problems[0].Row, out.Problems[0].What)
		}
		for _, a := range put {
			if err := s.putActivity(ctx, by, key, a); err != nil {
				return err
			}
		}
		info["added"], info["changed"] = out.Add, out.Change
		return nil
	})
	return out, err
}
