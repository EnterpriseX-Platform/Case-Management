package store_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

func extraWork(wid, caseID string, st store.WorkStatus, at time.Time) *store.Work {
	return &store.Work{WorkItem: engine.WorkItem{ID: wid, Name: "Opinion", Role: "org:1205"}, CaseID: caseID, Status: st, CreatedAt: at,
		Extra: &store.Extra{Ask: "Is it in order?", By: "u1", At: at, Version: "v", Open: true, BackWhy: "too late"}}
}

// A task that is over is never open again, whoever writes it late; a step is
// guarded by its token and may be written as before.
func TestExtraWorkStaysOver(t *testing.T) {
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Millisecond)
	st := testStore(t, "t-"+id.New())
	for _, over := range []store.WorkStatus{store.WorkDone, store.WorkCancelled} {
		w := extraWork(id.New(), "c", store.WorkOpen, now)
		for _, s := range []store.WorkStatus{store.WorkOpen, store.WorkClaimed, over, over} {
			w.Status = s
			if err := st.PutWork(ctx, w); err != nil {
				t.Fatalf("%s: %v", s, err)
			}
		}
		for _, s := range []store.WorkStatus{store.WorkOpen, store.WorkClaimed} {
			w.Status = s
			if err := st.PutWork(ctx, w); !errors.Is(err, store.ErrStale) {
				t.Errorf("%s after %s: %v", s, over, err)
			}
		}
		if got, err := st.GetWork(ctx, w.ID); err != nil || got.Status != over {
			t.Errorf("%+v %v", got, err)
		}
	}
	step := &store.Work{WorkItem: engine.WorkItem{ID: id.New(), Node: "a", TokenID: "t1"}, CaseID: "c", Status: store.WorkDone, CreatedAt: now}
	for _, s := range []store.WorkStatus{store.WorkDone, store.WorkOpen} {
		step.Status = s
		if err := st.PutWork(ctx, step); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExtraWorkIsFoundAndForgotten(t *testing.T) {
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Millisecond)
	st := testStore(t, "t-"+id.New())
	x := extraWork("x", "c", store.WorkOpen, now)
	step := &store.Work{WorkItem: engine.WorkItem{ID: "s", Node: "a", TokenID: "t1", Name: "Check", Role: "clerk"}, CaseID: "c", Status: store.WorkOpen, CreatedAt: now}
	for _, w := range []*store.Work{x, step} {
		if err := st.PutWork(ctx, w); err != nil {
			t.Fatal(err)
		}
	}
	if ws, err := st.ListWork(ctx, store.WorkFilter{Extra: true, Status: []store.WorkStatus{store.WorkOpen}}); err != nil || len(ws) != 1 || ws[0].ID != "x" {
		t.Fatalf("%d %v", len(ws), err)
	}
	if ws, err := st.ListWork(ctx, store.WorkFilter{CaseID: "c"}); err != nil || len(ws) != 2 {
		t.Fatalf("%d %v", len(ws), err)
	}
	hs, err := st.(store.CaseLists).WorkOf(ctx, "nobody", []string{"org:1205", "clerk"})
	if err != nil || len(hs) != 2 {
		t.Fatalf("%+v %v", hs, err)
	}
	for _, h := range hs {
		if h.ID == "x" && (!h.Extra || !h.Open || h.By != "u1") || h.ID == "s" && (h.Extra || h.Open || h.By != "") {
			t.Errorf("%+v", h)
		}
	}
	if err := st.(store.PrivacyStore).EraseCopies(ctx, "c"); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetWork(ctx, "x")
	if err != nil || got.Name != "" || got.Extra == nil || got.Extra.Ask != "" || got.Extra.BackWhy != "" || got.Extra.By != "u1" {
		t.Errorf("%+v %+v %v", got, got.Extra, err)
	}
	if got, err := st.GetWork(ctx, "s"); err != nil || got.Name != "Check" {
		t.Errorf("%+v %v", got, err)
	}
}

// Closed on the 11th, opened again on the 15th, closed on the 20th.
func TestTimesOfAReopenedCase(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 9, 0, 0, 0, time.UTC) }
	c := &store.Case{Status: "completed", CreatedAt: day(1), UpdatedAt: day(11)}
	if len(c.Closings()) != 1 || c.Ran() != 240*time.Hour || c.OpenAt(day(12)) || !c.OpenAt(day(5)) || c.OpenAt(day(1).Add(-time.Hour)) {
		t.Fatalf("%v %v", c.Closings(), c.Ran())
	}
	c.Reopened = []store.Reopened{{At: day(15), Was: c.Status, ClosedAt: c.UpdatedAt, Ran: int64(c.Ran() / time.Second)}}
	c.ClosedFor, c.Status, c.UpdatedAt = 4*24*3600, "running", day(15)
	if x := c.Closings(); len(x) != 1 || !x[0].At.Equal(day(11)) || x[0].Ran != 240*time.Hour || c.Ran() != 240*time.Hour {
		t.Fatalf("%v %v", x, c.Ran())
	}
	c.Status, c.UpdatedAt = "cancelled", day(20)
	if x := c.Closings(); len(x) != 2 || x[0].Was != "completed" || x[1].Was != "cancelled" || x[1].Ran != 360*time.Hour {
		t.Fatalf("%v", x)
	}
	for d, want := range map[int]bool{5: true, 11: false, 13: false, 15: true, 19: true, 20: false, 25: false} {
		if c.OpenAt(day(d)) != want {
			t.Errorf("open on day %d: %v", d, !want)
		}
	}
	if c.Status = "failed"; !c.OpenAt(day(25)) || len(c.Closings()) != 1 {
		t.Error("a failed case is not closed")
	}
}

// A case the system opened for somebody counts as theirs.
func TestCasesOfTheirOpener(t *testing.T) {
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Millisecond)
	st := testStore(t, "t-"+id.New())
	again := []store.Reopened{{At: now, By: "u1", To: "a", Was: "completed", ClosedAt: now, Ran: 60}}
	for i, c := range []*store.Case{
		{ID: "mine", CreatedBy: "u7"},
		{ID: "clock", CreatedBy: "system:clock", Opener: "u7", ClosedFor: 30, Reopened: again},
		{ID: "other", CreatedBy: "system:clock"},
	} {
		c.Number, c.ProcessKey, c.VersionID, c.Status, c.CreatedAt, c.UpdatedAt = "N-"+c.ID, "p", "v", "running", now.Add(time.Duration(i)*time.Second), now
		if err := st.PutCase(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	for name, find := range map[string]func(who string) ([]*store.Case, error){
		"FindCases": func(who string) ([]*store.Case, error) { return st.FindCases(ctx, store.CaseFilter{CreatedBy: who}) },
		"CaseHeads": func(who string) ([]*store.Case, error) {
			return st.(store.CaseLists).CaseHeads(ctx, store.HeadQuery{CreatedBy: who})
		},
		"CasesOfPerson": func(who string) ([]*store.Case, error) { return st.(store.PrivacyStore).CasesOfPerson(ctx, who) },
	} {
		cs, err := find("u7")
		if err != nil || len(cs) != 2 || cs[0].ID != "clock" || cs[1].ID != "mine" {
			t.Fatalf("%s: %d %v", name, len(cs), err)
		}
		if c := cs[0]; c.OpenedBy() != "u7" || c.ClosedFor != 30 || len(c.Reopened) != 1 || c.Reopened[0].Ran != 60 {
			t.Errorf("%s: %+v", name, c)
		}
		if cs, err = find("system:clock"); err != nil || len(cs) != 1 || cs[0].ID != "other" {
			t.Errorf("%s of the system: %d %v", name, len(cs), err)
		}
	}
}

// Out of the archive and back: everything is there once, and the newest state.
func TestUnarchive(t *testing.T) {
	if os.Getenv("CM_TEST_DATABASE_URL") == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Millisecond)
	st := testStore(t, "t-"+id.New())
	sc := st.(store.Scaler)
	c := &store.Case{ID: "c", Number: "N-1", App: "front", ProcessKey: "p", VersionID: "v", Status: "completed", CreatedAt: now.AddDate(0, -3, 0), UpdatedAt: now.AddDate(0, -2, 0)}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(st.PutCase(ctx, c))
	check(st.PutWork(ctx, extraWork("x", "c", store.WorkDone, now)))
	check(st.AppendEvents(ctx, []store.EventRec{{CaseID: "c", At: now, Type: "one"}, {CaseID: "c", At: now, Type: "two"}}))
	if n, err := sc.Unarchive(ctx, "c"); err != nil || n != 0 {
		t.Fatalf("not in the archive: %d %v", n, err)
	}
	for round := 1; round <= 2; round++ {
		if n, err := sc.ArchiveCases(ctx, now, 10); err != nil || n != 1 {
			t.Fatalf("round %d: archived %d %v", round, n, err)
		}
		check(st.Tx(ctx, func(ctx context.Context) error {
			if n, err := sc.Unarchive(ctx, "c"); err != nil || n != 1 {
				t.Fatalf("round %d: %d %v", round, n, err)
			}
			x, err := st.GetCase(ctx, "c")
			if err != nil {
				return err
			}
			if round == 2 && x.Title != "changed" {
				t.Errorf("an old state came back: %q", x.Title)
			}
			x.Title = "changed"
			return st.PutCase(ctx, x)
		}))
		cs, err := st.(store.PrivacyStore).ClosedBefore(ctx, "p", now, 10)
		if err != nil || len(cs) != 1 {
			t.Fatalf("round %d: there %d times, %v", round, len(cs), err)
		}
		ws, err := st.ListWork(ctx, store.WorkFilter{Extra: true})
		if err != nil || len(ws) != 1 {
			t.Fatalf("round %d: %d work items, %v", round, len(ws), err)
		}
		es, err := st.ListEvents(ctx, "c", 10)
		if err != nil || len(es) != 2 || es[0].Type != "one" {
			t.Fatalf("round %d: %d events, %v", round, len(es), err)
		}
	}
}

// Closed in January, opened again in March, closed on the 6th of April in the
// night: each closing counts on its day, whatever day the counting begins at.
func TestDailySummaryOfAReopenedCase(t *testing.T) {
	if os.Getenv("CM_TEST_DATABASE_URL") == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx, day := context.Background(), func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, time.Local) }
	st := testStore(t, "t-"+id.New())
	c := &store.Case{ID: "c", Number: "N-1", App: "front", ProcessKey: "p", VersionID: "v", Status: "completed", CreatedAt: day(1, 5, 12), UpdatedAt: day(1, 15, 12)}
	c.Reopened = []store.Reopened{{At: day(3, 2, 12), Was: c.Status, ClosedAt: c.UpdatedAt, Ran: int64(c.Ran() / time.Second)}}
	c.ClosedFor = int64(day(3, 2, 12).Sub(c.UpdatedAt) / time.Second)
	c.UpdatedAt = day(4, 6, 3)
	if err := st.PutCase(ctx, c); err != nil {
		t.Fatal(err)
	}
	sc := st.(store.Scaler)
	for _, from := range []time.Time{day(1, 1, 0), day(4, 6, 20), day(1, 1, 0)} {
		if err := sc.RollupDaily(ctx, from); err != nil {
			t.Fatal(err)
		}
		ms, err := sc.DailyMetrics(ctx, day(1, 1, 0), day(12, 31, 0), "p")
		if err != nil || len(ms) != 3 || ms[0].Started != 1 || ms[0].Completed != 0 || ms[1].Completed != 1 || ms[1].CycleHours < 239 || ms[1].CycleHours > 241 ||
			ms[2].Completed != 1 || ms[2].CycleHours < c.Ran().Hours()-1 || ms[2].CycleHours > c.Ran().Hours()+1 {
			t.Fatalf("from %s: %+v %v", from, ms, err)
		}
	}
	n, err := st.CountService(ctx, "front", "p", day(4, 1, 0))
	if err != nil || n.Finished != 1 || len(n.Took) != 1 {
		t.Fatalf("%+v %v", n, err)
	}
	if took := n.Took[0][1].Sub(n.Took[0][0]); took < c.Ran()-time.Second || took > c.Ran()+time.Second {
		t.Errorf("it took %s, not %s", took, c.Ran())
	}
}
