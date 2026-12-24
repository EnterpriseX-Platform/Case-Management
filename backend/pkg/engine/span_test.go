package engine

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A month is a month and not thirty days, and a day the same hour of the next
// one, also when the clocks change that night.
func TestSpansAreReckonedByTheCalendar(t *testing.T) {
	day := func(s string) time.Time {
		x, err := time.Parse("2006-01-02T15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, x := range []struct {
		from, span string
		n          int
		want       string
	}{
		{"2026-01-31T09:00", "P1M", 1, "2026-02-28T09:00"}, {"2026-01-31T09:00", "P1M", 2, "2026-03-31T09:00"}, {"2027-12-31T09:00", "P2M", 1, "2028-02-29T09:00"},
		{"2028-02-29T09:00", "P1Y", 1, "2029-02-28T09:00"}, {"2026-11-15T09:00", "P1Y2M10DT4H", 1, "2028-01-25T13:00"}, {"2026-11-15T09:00", "P2W", 1, "2026-11-29T09:00"}, {"2026-11-15T09:00", "PT90M", 2, "2026-11-15T12:00"},
	} {
		s, err := ParseSpan(x.span)
		if got := s.After(day(x.from), x.n); err != nil || !got.Equal(day(x.want)) {
			t.Errorf("%d times %s after %s: %s, want %s (%v)", x.n, x.span, x.from, got, x.want, err)
		}
	}
	for _, bad := range []string{"", "P", "PT", "10D", "P99999999999Y", "P1000Y", "one month"} {
		if _, err := ParseSpan(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	s, _ := ParseSpan("P1D")
	if got := s.After(time.Date(2026, 3, 28, 9, 0, 0, 0, berlin), 1); got.Hour() != 9 || got.Day() != 29 {
		t.Errorf("a day over the change of the clocks: %s", got)
	}
}

const remind = `<startEvent id="s"/><userTask id="a"/><boundaryEvent id="late" attachedToRef="a" cancelActivity="false"><timerEventDefinition><timeCycle>CYCLE</timeCycle></timerEventDefinition></boundaryEvent><userTask id="r"/><endEvent id="e"/>`

// A reminder drawn to come three times came once.
func TestTimerComesAsOftenAsItIsDrawn(t *testing.T) {
	run := func(cycle string, start time.Time, fire int, slow time.Duration) (at []time.Time) {
		p := proc(t, strings.Replace(remind, "CYCLE", cycle, 1)+flow("1", "s", "a")+flow("2", "a", "e")+flow("3", "late", "r")+flow("4", "r", "e"))
		e, now := eng(), start
		e.Now = func() time.Time { return now }
		in, fx := begin(t, e, p, nil)
		for range fire {
			if len(fx.NewTimers) != 1 {
				break
			}
			tm := fx.NewTimers[0]
			at, now = append(at, tm.DueAt), tm.DueAt.Add(slow)
			var err error
			if fx, err = e.FireTimer(context.Background(), p, in, tm); err != nil {
				t.Fatal(err)
			}
		}
		if waiting(in, "a") == nil {
			t.Fatal("a reminder ended the step")
		}
		return at
	}
	start := time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC)
	if at := run("R3/PT10M", start, 9, time.Second); len(at) != 3 || !at[2].Equal(start.Add(30*time.Minute)) {
		t.Errorf("three times: %v", at)
	}
	if at := run("R/P1M", start, 4, time.Second); len(at) != 4 || at[1].Format("01-02") != "03-31" || at[3].Format("01-02") != "05-31" {
		t.Errorf("every month: %v", at)
	}
	if at := run("R2/P1M", start, 9, 0); len(at) != 2 || at[0].Format("01-02") != "02-28" || at[1].Format("01-02") != "03-31" {
		t.Errorf("two months: %v", at)
	}
	if at := run("R2/2026-02-10T08:00:00Z/P1D", start, 9, 0); len(at) != 2 || at[0].Format("01-02 15:04") != "02-10 08:00" || at[1].Format("01-02 15:04") != "02-11 08:00" {
		t.Errorf("with its beginning: %v", at)
	}
	// nothing ran for a day and a half: one reminder, and not thirty-six
	if at := run("R/PT1H", start, 2, 36*time.Hour); len(at) != 2 || !at[1].Equal(start.Add(38*time.Hour)) {
		t.Errorf("after a pause: %v", at)
	}
	if at := run("PT10M", start, 9, 0); len(at) != 1 {
		t.Errorf("without an R it comes once: %v", at)
	}
	if at := run("R00/PT10M", start, 9, 0); len(at) != 1 {
		t.Errorf("no repetition is not one without an end: %v", at)
	}
	// it began long ago: the next one is found without counting all of them
	if at := run("R/1900-01-01T00:00:00Z/PT1S", start, 2, 0); len(at) != 2 || !at[1].Equal(start.Add(2*time.Second)) {
		t.Errorf("since 1900: %v", at)
	}
	for src, ok := range map[string]bool{"timeCycle:R3/PT10M": true, "timeCycle:R/2027-01-31/P1M": true, "timeCycle:R3/soon/P1M": false, "timeCycle:Rx/PT1H": false, "timeCycle:0 0 * * *": false, "timeCycle:R/1000-01-01T00:00:00Z/PT1S": false, "timeCycle:R/1900-01-01T00:00:00Z/PT1S": true} {
		if err := CheckTimer(src); (err == nil) != ok {
			t.Errorf("%s: %v", src, err)
		}
	}
}

// What ends the step it hangs on comes once, however it is drawn.
func TestEndingTimerComesOnce(t *testing.T) {
	p := proc(t, strings.Replace(strings.Replace(remind, "CYCLE", "R3/PT10M", 1), ` cancelActivity="false"`, "", 1)+flow("1", "s", "a")+flow("2", "a", "e")+flow("3", "late", "r")+flow("4", "r", "e"))
	e := eng()
	in, fx := begin(t, e, p, nil)
	if len(fx.NewTimers) != 1 || fx.NewTimers[0].Again != nil {
		t.Fatalf("%+v", fx.NewTimers)
	}
	fx, err := e.FireTimer(context.Background(), p, in, fx.NewTimers[0])
	if err != nil || len(fx.NewTimers) != 0 || waiting(in, "a") != nil || waiting(in, "r") == nil {
		t.Fatal(err, fx.NewTimers)
	}
}
