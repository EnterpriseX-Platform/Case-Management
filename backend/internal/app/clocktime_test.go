package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// atHere are moments as a clock in the zone shows them, each after its day.
func atHere(ms []clockDay, loc *time.Location) string {
	var out []string
	for _, m := range ms {
		out = append(out, m.name()+" "+m.at.In(loc).Format("01-02 15:04"))
	}
	return strings.Join(out, ", ")
}

func TestTimesOfARule(t *testing.T) {
	was := time.Local
	defer func() { time.Local = was }()
	time.Local = time.FixedZone("server", -8*3600) // the server stands somewhere else
	here := time.FixedZone("+07", 7*3600)
	open := businessCal{loc: here}
	long := businessCal{loc: here, c: store.Calendar{Enabled: true, Days: []int{1, 2, 3, 4, 5}, Holidays: []string{"2026-12-31", "2027-01-01"}}}
	rule := func(w ClockWhen) ClockRule {
		if w.At == "" {
			w.At = "08:30"
		}
		return ClockRule{When: w}
	}
	for _, x := range []struct {
		what string
		rule ClockRule
		cal  businessCal
		now  string
		n    int
		want string
	}{
		{"the first of the month is that of the office", rule(ClockWhen{Every: "month", Day: 1, At: "00:30"}), open, "2026-09-30T18:00:00Z", 1, "2026-11-01 11-01 00:30"},
		{"just before it", rule(ClockWhen{Every: "month", Day: 1, At: "00:30"}), open, "2026-09-30T17:00:00Z", 1, "2026-10-01 10-01 00:30"},
		{"the last day of a month", rule(ClockWhen{Every: "month", Day: 31}), open, "2026-12-31T12:00:00Z", 4, "2027-01-31 01-31 08:30, 2027-02-28 02-28 08:30, 2027-03-31 03-31 08:30, 2027-04-30 04-30 08:30"},
		{"29 February", rule(ClockWhen{Every: "year", Month: 2, Day: 29}), open, "2026-12-01T00:00:00Z", 2, "2027-02-28 02-28 08:30, 2028-02-29 02-29 08:30"},
		{"weeks over the end of a year", rule(ClockWhen{Every: "week", Weekday: 5}), open, "2026-12-24T00:00:00Z", 2, "2026-12-25 12-25 08:30, 2027-01-01 01-01 08:30"},
		{"after a long holiday", rule(ClockWhen{Every: "week", Weekday: 4, Shift: "after"}), long, "2026-12-30T00:00:00Z", 1, "2026-12-31 01-04 08:30"},
		{"before a long holiday", rule(ClockWhen{Every: "month", Day: 2, Shift: "before"}), long, "2026-12-29T00:00:00Z", 1, "2027-01-02 12-30 08:30"},
		{"without a calendar people work Monday to Friday", rule(ClockWhen{Every: "month", Day: 1, Shift: "after"}), open, "2027-04-30T10:00:00Z", 1, "2027-05-01 05-03 08:30"},
		{"once", rule(ClockWhen{Every: "once", Date: "2027-01-05"}), open, "2026-12-01T00:00:00Z", 5, "2027-01-05 01-05 08:30"},
		{"once, and over", rule(ClockWhen{Every: "once", Date: "2026-01-05"}), open, "2026-12-01T00:00:00Z", 5, ""},
	} {
		now, err := time.Parse(time.RFC3339, x.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := atHere(x.rule.next(x.cal, "", now, x.n), here); got != x.want {
			t.Errorf("%s:\n got %s\nwant %s", x.what, got, x.want)
		}
	}

	// the last day is the one of the rule, whatever a holiday makes of it
	r := rule(ClockWhen{Every: "week", Weekday: 4, Shift: "after"})
	r.Until, r.From = "2026-12-31", time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	later := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	if got := atHere(r.moments(long, "", later), here); got != "2026-12-24 12-24 08:30, 2026-12-31 01-04 08:30" {
		t.Error(got)
	}
	if got := atHere(r.moments(long, "2026-12-24", later), here); got != "2026-12-31 01-04 08:30" {
		t.Error(got)
	}
	// the day lies before it was switched on, its time does not
	r.From = time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	if got := atHere(r.moments(long, "", later), here); got != "2026-12-31 01-04 08:30" {
		t.Error(got)
	}
	r.From = time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	if got := r.moments(long, "", later); len(got) != 0 {
		t.Error("from before it was switched on", got)
	}
}

func TestSummerTime(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	for _, x := range []struct{ day, at, want string }{
		{"2026-03-08", "02:30", "2026-03-08T03:00:00-04:00"}, // there is no half past two
		{"2026-11-01", "01:30", "2026-11-01T01:30:00-04:00"}, // the first of two
		{"2026-11-01", "02:30", "2026-11-01T02:30:00-05:00"},
		{"2026-07-01", "08:30", "2026-07-01T08:30:00-04:00"},
	} {
		day, err := time.Parse(time.DateOnly, x.day)
		if err != nil {
			t.Fatal(err)
		}
		if got := wallTime(day, hm(x.at, 0), loc).Format(time.RFC3339); got != x.want {
			t.Errorf("%s %s: %s, want %s", x.day, x.at, got, x.want)
		}
	}
}

func TestWhichMissedMomentsAreOpened(t *testing.T) {
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	due := func(hours ...int) (out []clockDay) {
		for i, h := range hours {
			out = append(out, clockDay{day: time.Date(2026, 10, 1+i, 0, 0, 0, 0, time.UTC), at: now.Add(-time.Duration(h) * time.Hour)})
		}
		return out
	}
	many := make([]int, 30)
	for i := range many {
		many[i] = 60 - i
	}
	for _, x := range []struct {
		hours           []int
		last, all, none string
	}{
		{nil, "", "", ""},
		{[]int{1}, "1", "1", "1"},
		{[]int{7}, "1", "1", ""},
		{[]int{30, 20, 1}, "3", "1 2 3", "3"},
		{[]int{30, 20}, "2", "1 2", ""},
		{[]int{1, 1}, "1 2", "1 2", "1 2"}, // two days of the rule on one working day
		{[]int{30, 7, 7}, "2 3", "1 2 3", ""},
		{many, "30", "7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30", ""},
	} {
		for late, want := range map[string]string{"last": x.last, "all": x.all, "none": x.none} {
			r, got := ClockRule{Late: late}, []string{}
			ms := due(x.hours...)
			open := r.chosen(ms, now)
			for i, m := range ms {
				if open[m.name()] {
					got = append(got, fmt.Sprint(i+1))
				}
			}
			if s := strings.Join(got, " "); s != want {
				t.Errorf("%v hours ago, %s: %q, want %q", x.hours, late, s, want)
			}
		}
	}
}

func TestReadingTheTimeOfAStart(t *testing.T) {
	loc := time.FixedZone("+07", 7*3600)
	for expr, want := range map[string]*ClockWhen{
		"timeDate:2026-10-01T08:30:00+07:00":         {Every: "once", Date: "2026-10-01", At: "08:30", Shift: "none"},
		"timeCycle:R/2026-10-01T00:00:00+07:00/P1Y":  {Every: "year", Month: 10, Day: 1, At: "00:00", Shift: "none"},
		"timeCycle:R/2026-09-30T17:00:00Z/P1M":       {Every: "month", Day: 1, At: "00:00", Shift: "none"},
		"timeCycle:R/2026-10-05T09:00:00+07:00/P7D":  {Every: "week", Weekday: 1, At: "09:00", Shift: "none"},
		"timeCycle:R/2026-10-04T09:00:00/P1W":        {Every: "week", At: "09:00", Shift: "none"},
		"timeCycle:R5/2026-10-01T00:00:00+07:00/P1Y": nil,
		"timeCycle:R/2026-10-01T00:00:00+07:00/P1D":  nil,
		"timeCycle:R/2026-10-01T00:00:00+07:00/PT1H": nil,
		"timeCycle:R/2026-10-01T00:00:30+07:00/P1Y":  nil,
		"timeCycle:R/P1Y":                            nil,
		"timeDate:${begins}":                         nil,
		"timeDuration:P1D":                           nil,
		"":                                           nil,
	} {
		if got, ok := readStart(expr, loc); ok != (want != nil) || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", expr, got, want)
		}
	}
}
