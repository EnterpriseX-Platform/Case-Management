package app_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// onTheFifth is a rule whose next moment is Thursday 5 November 2026 at 08:30;
// afterTheFifth is half an hour later.
var (
	onTheFifth    = app.ClockWhen{Every: "month", Day: 5, At: "08:30"}
	afterTheFifth = time.Date(2026, 11, 5, 2, 0, 0, 0, time.UTC)
)

func (r *wm) plan(t *testing.T, process string) *app.ClockPlan {
	t.Helper()
	p := &app.ClockPlan{}
	if err := r.s.S.GetDoc(r.ctx, "clock", process, p); err != nil && !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	return p
}

// clockRule adds a rule that is on, and gives back its id.
func (r *wm) clockRule(t *testing.T, process string, q app.ClockRule) string {
	t.Helper()
	p := r.plan(t, process)
	q.On, q.Name = true, "Monthly"
	p.Rules = append(p.Rules, q)
	p, err := r.s.SaveClock(r.ctx, sysAdmin, process, *p)
	must(t, err)
	return p.Rules[len(p.Rules)-1].ID
}

// tick is the loop until there is nothing more to do now.
func (r *wm) tick(t *testing.T) {
	t.Helper()
	for range 20 {
		n, err := r.s.RunClock(r.ctx)
		must(t, err)
		if n == 0 {
			return
		}
	}
	t.Fatal("the clock never comes to rest")
}

// clocked are the cases the clock opened, by unit and title.
func (r *wm) clocked(t *testing.T) []*store.Case {
	t.Helper()
	cs, err := r.s.S.ListCases(r.ctx, "", "", 0)
	must(t, err)
	cs = slices.DeleteFunc(cs, func(c *store.Case) bool { return c.CreatedBy != "system:clock" || c.Test })
	slices.SortFunc(cs, func(a, b *store.Case) int { return strings.Compare(a.Organization+a.Title, b.Organization+b.Title) })
	return cs
}

func (r *wm) clockMoment(t *testing.T, process, rule, day string) (m app.ClockMoment) {
	t.Helper()
	must(t, r.s.S.GetDoc(r.ctx, "clockmoment", process+"/"+rule+"/"+day, &m))
	return m
}

func (r *wm) clockRun(t *testing.T, process, rule, day, target string) (x app.ClockRun) {
	t.Helper()
	must(t, r.s.S.GetDoc(r.ctx, "clockrun", process+"/"+rule+"/"+day+"/"+target, &x))
	return x
}

func (r *wm) units(t *testing.T, codes ...string) {
	t.Helper()
	for _, c := range codes {
		must(t, r.s.S.PutOrg(r.ctx, &store.Organization{Code: c, Name: "Unit " + c, Active: true}))
	}
}

func (r *wm) closed(t *testing.T, days ...string) {
	t.Helper()
	must(t, second(r.s.SaveSettings(r.ctx, sysAdmin, app.GeneralSettings{Calendar: &store.Calendar{Enabled: true, Days: []int{1, 2, 3, 4, 5}, Start: "08:30", End: "16:30", Holidays: days}})))
}

func (r *wm) clockNotices(t *testing.T, user string) (n int) {
	t.Helper()
	ns, err := r.s.S.ListNotifications(r.ctx, user, 100)
	must(t, err)
	for _, x := range ns {
		if x.Kind == "clock" {
			n++
		}
	}
	return n
}

// Two servers at the same moment open one case for each unit, and later ones
// nothing more, whatever becomes a holiday since.
func TestTheClockOpensOncePerMoment(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	r.units(t, "LAW", "FIN")
	must(t, second(r.s.NumberFormat(r.ctx, designer, "ask", &store.CaseNumberFormat{Parts: []store.NumberPart{{Kind: "org", Restart: true}, {Kind: "text", Text: "-"}, {Kind: "run", Digits: 3}}})))
	when := onTheFifth
	when.Shift = "after"
	id := r.clockRule(t, "ask", app.ClockRule{When: when, Title: "Review {unit} {date} {month} {year} {budgetYear}", Vars: map[string]any{"note": "of {month}"}, For: app.ClockFor{Kind: "units", Units: []string{"LAW", "FIN"}}})
	monthly := r.clockRule(t, "ask", app.ClockRule{When: app.ClockWhen{Every: "month", Day: 1, At: "08:30"}})
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 0 {
		t.Fatal("opened for a moment before it was switched on", len(cs))
	}

	*r.now = afterTheFifth
	other := app.New(r.s.S, nil, []byte("x"))
	other.Now, other.E.Now = r.s.Now, r.s.Now
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() { _, errs[i] = []*app.Service{r.s, other}[i%2].RunClock(r.ctx) })
	}
	wg.Wait()
	must(t, errors.Join(errs...))
	r.tick(t)
	cs := r.clocked(t)
	if len(cs) != 2 {
		t.Fatalf("%d cases", len(cs))
	}
	for i, unit := range []string{"FIN", "LAW"} {
		c := cs[i]
		if c.Organization != unit || c.Number != unit+"-001" || c.FiscalYear != 2027 || c.Round != "" || c.Opener != "" || c.Instance.Vars["note"] != "of พฤศจิกายน" ||
			c.Title != "Review Unit "+unit+" 5 พฤศจิกายน 2569 พฤศจิกายน 2569 2570" {
			t.Errorf("%+v", c)
		}
	}
	if m := r.clockMoment(t, "ask", id, "2026-11-05"); m.State != "done" || m.Total != 2 || m.Opened != 2 || m.Told {
		t.Fatalf("%+v", m)
	}
	runs, started := 0, 0
	for _, a := range mustAudit(t, r.s.S, r.ctx) {
		if a.Action == "clock.run" && a.Actor == "system:clock" && a.Data["rule"] == id {
			runs++
		}
		if x, ok := a.Data["clock"].(map[string]any); ok && a.Action == "case.start" && x["name"] == "Monthly" && strings.HasPrefix(fmt.Sprint(x["for"]), "Unit ") {
			started++
		}
	}
	if runs != 1 || started != 2 {
		t.Fatal("audit entries", runs, started)
	}

	r.closed(t, "2026-11-05")
	*r.now = r.now.Add(24 * time.Hour)
	r.tick(t)
	if cs = r.clocked(t); len(cs) != 2 {
		t.Fatal("a holiday entered later opened them again", len(cs))
	}
	rows, err := r.s.ClockPlans(r.ctx, sysAdmin)
	must(t, err)
	for _, x := range rows {
		if x.Process != "ask" {
			continue
		}
		if g := x.State[id]; g.Last != "2026-11-05" || g.Opened != 2 || g.Total != 2 || g.Failed != 0 || g.Running || g.Wrong != "" || g.Next == nil || !g.Next.Equal(time.Date(2026, 12, 7, 1, 30, 0, 0, time.UTC)) {
			t.Errorf("%+v", g) // 5 December is a Saturday
		}
		if g := x.State[monthly]; g.Last != "" || g.Next == nil || !g.Next.Equal(time.Date(2026, 12, 1, 1, 30, 0, 0, time.UTC)) {
			t.Errorf("%+v", g)
		}
	}

	*r.now = r.now.AddDate(0, 0, 402)
	must(t, r.s.RunClockRetention(r.ctx))
	for _, kind := range []string{"clockmoment", "clockrun"} {
		if l, err := r.s.S.ListDocs(r.ctx, kind, ""); err != nil || len(l) != 0 {
			t.Errorf("%s: %d kept, %v", kind, len(l), err)
		}
	}
}

// lostRun loses one note about a case, as a server that stops in between.
type lostRun struct {
	store.Store
	left int
}

func (l *lostRun) PutDoc(ctx context.Context, kind, key string, v any) error {
	if kind == "clockrun" && strings.HasSuffix(key, "/LAW") && l.left > 0 {
		l.left--
		return errors.New("gone")
	}
	return l.Store.PutDoc(ctx, kind, key, v)
}

func TestACaseAndItsNoteAreWrittenTogether(t *testing.T) {
	needsUndo(t)
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	r.units(t, "LAW", "FIN")
	r.clockRule(t, "ask", app.ClockRule{When: onTheFifth, For: app.ClockFor{Kind: "units", Units: []string{"LAW", "FIN"}}})
	*r.now = afterTheFifth
	other := app.New(&lostRun{r.s.S, 1}, nil, []byte("x"))
	other.Now, other.E.Now = r.s.Now, r.s.Now
	must(t, second(other.RunClock(r.ctx)))
	if cs := r.clocked(t); len(cs) != 1 || cs[0].Organization != "FIN" {
		t.Fatal("a case without its note was kept", len(cs))
	}
	*r.now = r.now.Add(time.Minute)
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 2 {
		t.Fatal(len(cs))
	}
}

// sites is a list with a row that is switched off and one of a unit that is
// not known, and the rule that opens a case for each.
func (r *wm) sites(t *testing.T) app.ClockRule {
	t.Helper()
	r.units(t, "LAW")
	must(t, second(r.s.SaveList(r.ctx, sysAdmin, "site", "", app.List{Name: "Sites", Columns: []app.ListColumn{{Key: "unit", Name: "Unit", Type: "text"}}})))
	a, b, c := entry("a", "Alpha", ""), entry("b", "Bravo", ""), entry("c", "Charlie", "")
	a.Now.Values, b.Now.Off, c.Now.Values = map[string]any{"unit": "LAW"}, true, map[string]any{"unit": "NEW"}
	mustEntries(t, r.s, r.ctx, sysAdmin, "site", a, b, c)
	return app.ClockRule{When: onTheFifth, Late: "none", Title: "{row} {unit}", For: app.ClockFor{Kind: "list", List: "site", Field: "note", UnitField: "unit"}}
}

// One bad row holds up nobody else; it is tried five times, and told once.
func TestOneCaseOfManyCannotBeOpened(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	id, day := r.clockRule(t, "ask", r.sites(t)), "2026-11-05"
	*r.now = afterTheFifth
	r.tick(t)
	cs := r.clocked(t)
	if len(cs) != 1 || cs[0].Title != "Alpha Unit LAW" || cs[0].Organization != "LAW" || cs[0].Instance.Vars["note"] != "a" {
		t.Fatalf("%+v", cs)
	}
	if x := r.clockRun(t, "ask", id, day, "c"); x.State != "waiting" || x.Tries != 1 || x.Error != "the unit NEW is not known or not in use any more" || x.Next == nil {
		t.Fatalf("%+v", x)
	}
	mustEntries(t, r.s, r.ctx, sysAdmin, "site", entry("d", "Delta", "")) // waits for the next moment
	// it began in time, so it goes on although the rule opens nothing late
	for i, wait := range []time.Duration{7 * time.Hour, 5 * time.Minute, 15 * time.Minute, time.Hour} {
		if m := r.clockMoment(t, "ask", id, day); m.State != "running" || m.Total != 2 || m.Opened != 1 || m.Failed != 0 {
			t.Fatalf("%+v", m)
		}
		*r.now = r.now.Add(wait)
		r.tick(t)
		if x := r.clockRun(t, "ask", id, day, "c"); x.Tries != i+2 {
			t.Fatalf("after %v: %+v", wait, x)
		}
	}
	*r.now = r.now.Add(24 * time.Hour)
	r.tick(t)
	if m := r.clockMoment(t, "ask", id, day); m.State != "done" || m.Opened != 1 || m.Failed != 1 || !m.Told {
		t.Fatalf("%+v", m)
	}
	l, err := r.s.ClockRuns(r.ctx, boss, "ask")
	if err != nil || len(l) != 1 || l[0].TargetName != "Charlie" || l[0].Tries != 5 || l[0].State != "failed" {
		t.Fatalf("%+v %v", l, err)
	}
	x, err := r.s.AgainClock(r.ctx, boss, l[0].ID)
	if err != nil || x.State != "failed" || x.Tries != 6 || x.Error == "" {
		t.Fatalf("%+v %v", x, err)
	}
	r.units(t, "NEW")
	p := r.plan(t, "ask") // one that is off opens what somebody asks for
	p.Rules[0].On = false
	must(t, second(r.s.SaveClock(r.ctx, sysAdmin, "ask", *p)))
	x, err = r.s.AgainClock(r.ctx, boss, l[0].ID)
	if err != nil || x.State != "done" || x.CaseID == "" || x.Number == "" || x.By != boss.ID {
		t.Fatalf("%+v %v", x, err)
	}
	_, err = r.s.AgainClock(r.ctx, boss, l[0].ID)
	refusedAs(t, err, app.ErrConflict, "this was opened already: "+x.Number)
	if m := r.clockMoment(t, "ask", id, day); m.State != "done" || m.Opened != 2 || m.Failed != 0 {
		t.Fatalf("%+v", m)
	}
	if l, err = r.s.ClockRuns(r.ctx, boss, ""); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	if cs = r.clocked(t); len(cs) != 2 || cs[1].Title != "Charlie Unit NEW" || cs[1].CreatedAt.Before(*r.now) {
		t.Fatalf("%+v", cs)
	}
	if n := r.clockNotices(t, "boss"); n != 1 {
		t.Fatal("told", n, "times")
	}
}

// A server that takes over goes on with whom the moment began for, and leaves
// out what is gone since.
func TestAMomentGoesOnElsewhere(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	q := r.sites(t)
	r.units(t, "NEW")
	id, day := r.clockRule(t, "ask", q), "2026-11-05"
	*r.now = afterTheFifth
	r.tick(t)
	m := r.clockMoment(t, "ask", id, day)
	if m.State != "done" || m.Opened != 2 {
		t.Fatalf("%+v", m)
	}
	m.State, m.Total, m.Targets = "running", 4, append(m.Targets, app.ClockTarget{Code: "b", Name: "Bravo"}, app.ClockTarget{Code: "z", Name: "Zulu"})
	must(t, r.s.S.PutDoc(r.ctx, "clockmoment", "ask/"+id+"/"+day, m))
	must(t, r.s.S.PutDoc(r.ctx, "clockstate", "ask/"+id, app.ClockState{Last: day, Running: []string{day}}))
	r.tick(t)
	if m = r.clockMoment(t, "ask", id, day); m.State != "done" || m.Opened != 2 || m.Left != 2 || m.Failed != 0 {
		t.Fatalf("%+v", m)
	}
	for _, code := range []string{"b", "z"} {
		if x := r.clockRun(t, "ask", id, day, code); x.State != "left" || x.Why != "the row "+code+" is not in the list or not in use any more" {
			t.Fatalf("%+v", x)
		}
	}
	if cs := r.clocked(t); len(cs) != 2 {
		t.Fatal(len(cs))
	}
}

func TestARuleSwitchedOffInTheMiddle(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	id, day := r.clockRule(t, "ask", r.sites(t)), "2026-11-05"
	*r.now = afterTheFifth
	r.tick(t)
	turn := func(on bool) {
		t.Helper()
		p := r.plan(t, "ask")
		p.Rules[0].On = on
		must(t, second(r.s.SaveClock(r.ctx, sysAdmin, "ask", *p)))
	}
	turn(false)
	r.units(t, "NEW")
	*r.now = r.now.Add(time.Hour)
	r.tick(t)
	if m := r.clockMoment(t, "ask", id, day); m.State != "stopped" || m.Opened != 1 {
		t.Fatalf("%+v", m)
	}
	turn(true)
	*r.now = r.now.Add(time.Hour)
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 1 {
		t.Fatal("what was not opened before is opened now", len(cs))
	}
	*r.now = time.Date(2026, 12, 5, 2, 0, 0, 0, time.UTC)
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 3 {
		t.Fatal(len(cs))
	}
}

func TestMomentsNobodyWasThereFor(t *testing.T) {
	for late, want := range map[string]string{"last": "missed missed done", "all": "done done done", "none": "missed missed missed"} {
		r := wmSetup(t, store.Binding{})
		r.ask(t, nil)
		id := r.clockRule(t, "ask", app.ClockRule{Late: late, When: app.ClockWhen{Every: "week", Weekday: 2, At: "08:30"}})
		*r.now = time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
		r.tick(t)
		var got []string
		for _, day := range []string{"2026-11-03", "2026-11-10", "2026-11-17"} {
			got = append(got, r.clockMoment(t, "ask", id, day).State)
		}
		if s := strings.Join(got, " "); s != want || len(r.clocked(t)) != strings.Count(want, "done") {
			t.Errorf("%s: %s, %d cases", late, s, len(r.clocked(t)))
		}
		*r.now = time.Date(2026, 11, 24, 2, 0, 0, 0, time.UTC)
		r.tick(t)
		if len(r.clocked(t)) != strings.Count(want, "done")+1 {
			t.Errorf("%s: the next one came to %d cases", late, len(r.clocked(t)))
		}
	}

	// two days of a rule that a long closure moves to the same working day
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	r.closed(t, "2026-11-05", "2026-11-06", "2026-11-09", "2026-11-10", "2026-11-11", "2026-11-12", "2026-11-13")
	r.clockRule(t, "ask", app.ClockRule{Title: "{date}", When: app.ClockWhen{Every: "week", Weekday: 4, At: "08:30", Shift: "after"}})
	*r.now = time.Date(2026, 11, 16, 2, 0, 0, 0, time.UTC)
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 2 || cs[0].Title != "12 พฤศจิกายน 2569" || cs[1].Title != "5 พฤศจิกายน 2569" {
		t.Fatalf("%+v", cs)
	}
}

// What concerns all cases alike fails the moment as a whole; somebody who puts
// it right lets it begin anew.
func TestAMomentThatFailsAsAWhole(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	id, day := r.clockRule(t, "ask", app.ClockRule{When: onTheFifth, Opener: "u1"}), "2026-11-05"
	put(t, r.s, r.ctx, &store.UserProfile{ID: "u1", Roles: []string{"clerk"}})
	*r.now = afterTheFifth
	for i, wait := range []time.Duration{0, time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour} {
		*r.now = r.now.Add(wait)
		r.tick(t)
		m := r.clockMoment(t, "ask", id, day)
		if state := map[bool]string{false: "running", true: "failed"}[i == 4]; m.State != state || m.Tries != i+1 || m.Error != "who should open the cases does not work here any more" {
			t.Fatalf("%+v", m)
		}
	}
	rows, err := r.s.ClockPlans(r.ctx, sysAdmin)
	must(t, err)
	for _, x := range rows {
		if g := x.State[id]; x.Process == "ask" && (g.Failed != 1 || g.Running || g.Next == nil || g.Wrong != "who should open the cases does not work here any more") {
			t.Fatalf("%+v", g)
		}
	}
	l, err := r.s.ClockRuns(r.ctx, boss, "")
	if err != nil || len(l) != 1 || l[0].Target != "*" || r.clockNotices(t, "boss") != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	put(t, r.s, r.ctx, &store.UserProfile{ID: "u1", Roles: []string{"clerk"}, Active: true})
	x, err := r.s.AgainClock(r.ctx, boss, l[0].ID)
	if err != nil || x.State != "waiting" {
		t.Fatalf("%+v %v", x, err)
	}
	r.tick(t)
	cs := r.clocked(t)
	if len(cs) != 1 || cs[0].Opener != "u1" || cs[0].FiscalYear != 2027 || cs[0].Instance.Vars["initiator"] != "u1" {
		t.Fatalf("%+v", cs)
	}
	if ws := inbox(t, r.s, r.ctx, app.Actor{ID: "u1", Roles: []string{"clerk"}}, cs[0].ID); len(ws) != 1 || ws[0].Assignee != "u1" {
		t.Fatalf("%+v", ws)
	}
	if ws := inbox(t, r.s, r.ctx, app.Actor{ID: "u2", Roles: []string{"clerk"}}, cs[0].ID); len(ws) != 0 {
		t.Fatalf("%+v", ws)
	}
	if l, err = r.s.ClockRuns(r.ctx, boss, ""); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
}

// The day of the rule says which budget year a case belongs to, not the day it
// is opened on: 1 October 2028 is a Sunday.
func TestTheBudgetYearOfAMoment(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	*r.now = time.Date(2028, 8, 1, 9, 0, 0, 0, time.UTC)
	r.units(t, "LAW")
	must(t, second(r.s.CreateProcess(r.ctx, designer, store.ProcessDef{Key: "ask", Name: "Ask"})))
	version := func(year int) *store.Version {
		t.Helper()
		v, _, err := r.s.CreateDraft(r.ctx, designer, "ask", askFlow, "", year)
		must(t, err)
		publish(t, r.s, r.ctx, v.ID)
		return v
	}
	old := version(2028)
	yearly := app.ClockRule{Name: "Yearly", On: true, When: app.ClockWhen{Every: "year", Month: 10, Day: 1, At: "08:30", Shift: "before"}, Title: "Review {budgetYear} {date}", For: app.ClockFor{Kind: "units", Units: []string{"LAW"}}}
	_, err := r.s.SaveClock(r.ctx, sysAdmin, "ask", app.ClockPlan{Rules: []app.ClockRule{yearly}})
	refusedAs(t, err, app.ErrInvalid, "no version published for fiscal year 2029")
	next := version(2029)
	id := r.clockRule(t, "ask", yearly)
	r.clockRule(t, "ask", app.ClockRule{When: app.ClockWhen{Every: "once", Date: "2028-09-30", At: "08:30"}, Title: "{month} {budgetYear}"})
	for _, x := range []struct {
		now     time.Time
		number  int
		version string
		year    int
		title   string
	}{
		{time.Date(2028, 9, 29, 2, 0, 0, 0, time.UTC), 1, next.ID, 2029, "Review 2572 1 ตุลาคม 2571"},
		{time.Date(2028, 10, 2, 2, 0, 0, 0, time.UTC), 2, old.ID, 2028, "กันยายน 2571"}, // caught up in October
	} {
		*r.now = x.now
		r.tick(t)
		cs := r.clocked(t)
		if len(cs) != x.number {
			t.Fatalf("%v: %d cases", x.now, len(cs))
		}
		i := slices.IndexFunc(cs, func(c *store.Case) bool { return c.VersionID == x.version })
		if i < 0 {
			t.Fatalf("%v: %+v", x.now, cs)
		}
		if c := cs[i]; c.FiscalYear != x.year || c.Title != x.title || fmt.Sprint(c.Instance.Vars["fiscalYear"]) != fmt.Sprint(x.year) || !strings.Contains(c.Number, fmt.Sprintf("-%d-", x.year)) {
			t.Errorf("%+v", c)
		}
	}
	rows, err := r.s.ClockPlans(r.ctx, sysAdmin)
	must(t, err)
	for _, x := range rows {
		if x.Process == "ask" && !strings.Contains(x.State[id].Wrong, "no version published for fiscal year 2030") {
			t.Errorf("%+v", x.State[id])
		}
	}
}

func TestTheVersionTheClockUses(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	publicApp(t, r.s, r.ctx)
	vs, err := r.s.S.ListVersions(r.ctx, "ask")
	must(t, err)
	old := vs[0]
	v, err := r.s.Clone(r.ctx, designer, old.ID, 0)
	must(t, err)
	publish(t, r.s, r.ctx, v.ID)
	r.s.ForgetApps()
	r.clockRule(t, "ask", app.ClockRule{When: onTheFifth, App: "front"})
	id := r.clockRule(t, "ask", app.ClockRule{When: onTheFifth, Start: "s"})
	*r.now = afterTheFifth
	r.tick(t)
	cs := r.clocked(t)
	if len(cs) != 2 {
		t.Fatal(len(cs))
	}
	for _, c := range cs {
		if want := map[string]string{"front": old.ID, "": v.ID}[c.App]; c.VersionID != want || strings.HasPrefix(c.Number, "WEB") != (c.App == "front") {
			t.Errorf("app %q: %s on %s, want %s", c.App, c.Number, c.VersionID, want)
		}
	}

	// a version without the start of the rule is told before the day comes
	n, _, err := r.s.CreateDraft(r.ctx, designer, "ask", strings.NewReplacer(`id="s"`, `id="begin"`, `sourceRef="s"`, `sourceRef="begin"`).Replace(publicFlow), "", 0)
	must(t, err)
	publish(t, r.s, r.ctx, n.ID)
	const words = `Monthly: the start "s" is not in the version these cases run on`
	rows, err := r.s.ClockPlans(r.ctx, sysAdmin)
	must(t, err)
	for _, x := range rows {
		if x.Process == "ask" && x.State[id].Wrong != words {
			t.Errorf("%+v", x.State[id])
		}
	}
	*r.now = time.Date(2026, 12, 5, 2, 0, 0, 0, time.UTC)
	r.tick(t)
	if m := r.clockMoment(t, "ask", id, "2026-12-05"); m.State != "running" || m.Error != words || m.Total != 0 {
		t.Fatalf("%+v", m)
	}
	if cs = r.clocked(t); len(cs) != 3 { // the app goes on with its own
		t.Fatal(len(cs))
	}
}

// Without somebody they count for, the cases of the units go to the people of
// each unit, and one without a unit to who looks after the rest.
func TestWhoGetsWhatTheClockOpened(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	r.units(t, "1205", "1206")
	r.clockRule(t, "ask", app.ClockRule{When: onTheFifth, For: app.ClockFor{Kind: "units", Units: []string{"1205", "1206"}}})
	r.clockRule(t, "ask", app.ClockRule{When: onTheFifth})
	ann, ben := r.ofUnit(t, "ann", "1205", "clerk"), r.ofUnit(t, "ben", "1206", "clerk")
	*r.now = afterTheFifth
	r.tick(t)
	cs := r.clocked(t)
	if len(cs) != 3 {
		t.Fatal(len(cs))
	}
	for _, x := range []struct {
		by   app.Actor
		unit string
	}{{ann, "1205"}, {ben, "1206"}, {app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}, ""}} {
		for _, c := range cs {
			if got := len(inbox(t, r.s, r.ctx, x.by, c.ID)); got != map[bool]int{true: 1}[c.Organization == x.unit] {
				t.Errorf("%s has %d steps of the case of %q", x.by.ID, got, c.Organization)
			}
		}
	}
}

// Whoever the cases count for follows them without having a step of them.
func TestTheOpenerFollowsACaseOfTheClock(t *testing.T) {
	r := wmSetup(t, store.Binding{Role: "officer"})
	r.units(t, "LAW")
	must(t, second(r.s.SaveAccessPolicy(r.ctx, sysAdmin, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{{Target: "case:intake", Level: "work", OwnOrganization: true, AllActions: true}}})))
	ola, tim := r.ofUnit(t, "ola", "HR", "clerk"), r.ofUnit(t, "tim", "FIN", "clerk")
	r.clockRule(t, "intake", app.ClockRule{When: onTheFifth, Opener: "ola", For: app.ClockFor{Units: []string{"LAW"}}})
	*r.now = afterTheFifth
	r.tick(t)
	cs := r.clocked(t)
	if len(cs) != 1 || cs[0].Organization != "LAW" {
		t.Fatalf("%+v", cs)
	}
	for by, want := range map[*app.Actor]int{&ola: 1, &tim: 0} {
		_, err := r.s.ViewCase(r.ctx, *by, cs[0].ID)
		l, err2 := r.s.Cases(r.ctx, *by, store.CaseFilter{}, "")
		tb, _, err3 := r.s.CaseList(r.ctx, *by, app.CaseListFilter{Mine: true})
		must(t, errors.Join(err2, err3))
		if (err == nil) != (want == 1) || len(l.Cases) != want || len(tb.Rows) != want {
			t.Errorf("%s: %v, %d in the list, %d of their own", by.ID, err, len(l.Cases), len(tb.Rows))
		}
	}
}

// Trying a rule out says what it would open, and opens at most a test case.
func TestTryingARuleOut(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, &app.CaseModel{Data: []store.DataField{{Key: "subject", Label: "Subject", Type: "text"}}, TitleFrom: "subject"})
	r.units(t, "LAW")
	q := app.ClockRule{Name: "Monthly", When: onTheFifth, Title: "Not this", Vars: map[string]any{"subject": "Report {unit} {budgetYear}"}, For: app.ClockFor{Kind: "units", Units: []string{"LAW", "NOPE"}}}
	x, err := r.s.TryClock(r.ctx, sysAdmin, "ask", app.ClockTry{Rule: q})
	if err != nil || x.Error != "the unit NOPE is not known or not in use any more" || len(x.Moments) != 5 || !x.Moments[0].Equal(time.Date(2026, 11, 5, 1, 30, 0, 0, time.UTC)) ||
		x.Total != 1 || x.Version == nil || x.Version.No != 1 || len(x.Targets) != 2 || x.Targets[0].Left == "" || x.Targets[1].Title != "Report Unit LAW 2570" || !x.Targets[1].Nobody || x.Case != nil {
		t.Fatalf("%+v %v", x, err)
	}
	r.ofUnit(t, "ann", "LAW", "clerk")
	q.For.Units = []string{"LAW"}
	if x, err = r.s.TryClock(r.ctx, sysAdmin, "ask", app.ClockTry{Rule: q}); err != nil || x.Error != "" || len(x.Targets) != 1 || x.Targets[0].Nobody {
		t.Fatalf("%+v %v", x, err)
	}
	if _, err := r.s.TryClock(r.ctx, designer, "ask", app.ClockTry{Rule: q}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	x, err = r.s.TryClock(r.ctx, sysAdmin, "ask", app.ClockTry{Rule: q, Open: true})
	if err != nil || x.Case == nil {
		t.Fatalf("%+v %v", x, err)
	}
	c, err := r.s.S.GetCase(r.ctx, x.Case.ID)
	must(t, err)
	if !c.Test || c.Title != "Report Unit LAW 2570" || c.Opener != "adm" || c.Organization != "LAW" || c.FiscalYear != 2027 || c.Number != x.Case.Number || !strings.HasPrefix(c.Number, "TEST-") {
		t.Fatalf("%+v", c)
	}
	for _, kind := range []string{"clock", "clockstate", "clockmoment", "clockrun"} {
		if l, err := r.s.S.ListDocs(r.ctx, kind, ""); err != nil || len(l) != 0 {
			t.Errorf("%s: %d left behind, %v", kind, len(l), err)
		}
	}
	r.clockRule(t, "ask", q)
	*r.now = afterTheFifth
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 1 || cs[0].Title != c.Title {
		t.Fatalf("%+v", cs)
	}
}

// Rules travel switched off and without what belongs to the place they come
// from, and replace none that are there.
func TestRulesOfTheClockInAPack(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	v := r.ask(t, nil)
	sites := r.sites(t)
	sites.Opener = "u1"
	r.clockRule(t, "ask", sites)
	r.clockRule(t, "ask", app.ClockRule{When: onTheFifth, For: app.ClockFor{Kind: "units", Units: []string{"LAW"}}})
	data, name, err := r.s.ExportApp(r.ctx, "ask", v.ID)
	must(t, err)
	all := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin, app.RoleDesigner, app.RoleApprover}}
	there := &wm{app.New(newStore(t), nil, []byte("x")), r.ctx, r.now, "ask"}
	there.s.Now, there.s.E.Now = r.s.Now, r.s.Now
	var kept *app.ClockPlan
	for i := range 2 {
		b, err := importer.Parse(name, data, importer.Options{})
		must(t, err)
		must(t, second(importer.Commit(there.ctx, there.s, all, b, name)))
		p := there.plan(t, "ask")
		if len(p.Rules) != 2 || p.Rules[0].For.List != "site" || p.Rules[0].When.Day != 5 {
			t.Fatalf("%+v", p)
		}
		for _, q := range p.Rules {
			if q.On || !q.From.IsZero() || q.Opener != "" || len(q.For.Units) != 0 || q.App != "" {
				t.Errorf("%+v", q)
			}
		}
		if i == 1 && (p.Rev != kept.Rev || p.Rules[0].ID != kept.Rules[0].ID) {
			t.Errorf("the rules that were there are gone: %+v", p)
		}
		kept = p
	}
	var l app.List
	must(t, there.s.S.GetDoc(there.ctx, "list", "site", &l))
	vs, err := there.s.S.ListVersions(there.ctx, "ask")
	must(t, err)
	publish(t, there.s, there.ctx, vs[0].ID)
	kept.Rules[1].On = true
	_, err = there.s.SaveClock(there.ctx, all, "ask", *kept)
	refusedAs(t, err, app.ErrInvalid, "choose at least one unit")
}

// After a restore nothing goes by itself, cases of the clock neither: some of
// them may have been opened after the backup was made.
func TestTheClockRestsWithTheSystem(t *testing.T) {
	r := wmSetup(t, store.Binding{})
	r.ask(t, nil)
	r.clockRule(t, "ask", r.sites(t))
	must(t, r.s.HoldAll(r.ctx, true, "restored the backup of last night"))
	*r.now = afterTheFifth
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 0 {
		t.Fatal("opened while everything is held", len(cs))
	}
	must(t, r.s.HoldAll(r.ctx, false, "nothing is lost"))
	r.tick(t)
	if cs := r.clocked(t); len(cs) != 1 {
		t.Fatal("not opened afterwards", len(cs))
	}
}
