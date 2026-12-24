package engine

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Span is a length of time as it is written: P1M is the same day of the next
// month, however long the month is, and P1D the same hour of the next day,
// also when the clocks change in between.
type Span struct {
	Months, Days int
	Clock        time.Duration
}

var isoDur = regexp.MustCompile(`^P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)

// longest is the longest time that can be asked for, in days: what lies
// further away is a slip, and could not be counted either.
const longest = 200 * 366

// firstYear: what repeats since before that is a slip too, and the time from
// then until now could no longer be counted in one piece.
const firstYear = 1900

// ParseSpan reads an ISO-8601 duration such as P10D, PT4H, P1DT12H.
func ParseSpan(s string) (Span, error) {
	x := strings.ToUpper(strings.TrimSpace(s))
	m := isoDur.FindStringSubmatch(x)
	if m == nil || x == "P" || x == "PT" {
		return Span{}, fmt.Errorf("invalid ISO-8601 duration %q", s)
	}
	n := func(i int) float64 { f, _ := strconv.ParseFloat(m[i], 64); return f }
	months, days, secs := n(1)*12+n(2), n(3)*7+n(4), n(5)*3600+n(6)*60+n(7)
	if months*30+days+secs/86400 > longest {
		return Span{}, fmt.Errorf("the duration %q is too long", s)
	}
	return Span{Months: int(months), Days: int(days), Clock: time.Duration(secs * float64(time.Second))}, nil
}

// Zero: no time at all.
func (s Span) Zero() bool { return s == Span{} }

// After is the time n spans after t, on the calendar and the clocks of the
// place t is given in. The last day of a month stays the last one: a month
// after 31 January is 28 February, and two months after it 31 March.
func (s Span) After(t time.Time, n int) time.Time {
	if s.Months != 0 {
		first := time.Date(t.Year(), t.Month()+time.Month(s.Months*n), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
		last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		t = first.AddDate(0, 0, min(t.Day(), last)-1)
	}
	if s.Days != 0 {
		t = t.AddDate(0, 0, s.Days*n)
	}
	return t.Add(s.Clock * time.Duration(n))
}

// ParseDuration is a length of time by itself, for limits and comparisons:
// a year is 365 days here and a month 30. A date is reckoned with ParseSpan.
func ParseDuration(s string) (time.Duration, error) {
	x, err := ParseSpan(s)
	if err != nil {
		return 0, err
	}
	days := x.Months/12*365 + x.Months%12*30 + x.Days
	return time.Duration(days)*24*time.Hour + x.Clock, nil
}

// Again is what a timer that comes several times goes on with.
type Again struct {
	Every string    `json:"every"`        // the time from one to the next
	From  time.Time `json:"from"`         // where the counting begins: the first one, or when the step was reached
	Nth   int       `json:"nth"`          // which one this is, 1 lies at From
	Of    int       `json:"of,omitempty"` // the last one, 0 is without an end
}

// next is the one after now; nil when it was the last. Those that were missed
// while nothing ran are passed over: nobody needs ten reminders at once.
func (a *Again) next(now time.Time, zone *time.Location) (*Again, time.Time) {
	every, err := ParseSpan(a.Every)
	if err != nil || every.Zero() {
		return nil, time.Time{}
	}
	out, from := *a, a.From.In(zone)
	if out.Nth++; every.Months == 0 && every.Days == 0 { // may be a second, and a year has many
		out.Nth = max(out.Nth, int(now.Sub(from)/every.Clock)+1)
	}
	at := every.After(from, out.Nth-1)
	for !at.After(now) {
		out.Nth++
		at = every.After(from, out.Nth-1)
	}
	if out.Of > 0 && out.Nth > out.Of {
		return nil, time.Time{}
	}
	return &out, at
}

// readCycle takes a time that repeats apart: R3/PT10M, R/P1D, or with its
// beginning, R3/2027-01-31T09:00/P1M. Without the R it comes once.
func readCycle(val string, zone *time.Location) (of int, repeats bool, from time.Time, every string, err error) {
	parts := strings.Split(strings.TrimSpace(val), "/")
	if len(parts) > 1 && strings.HasPrefix(strings.ToUpper(parts[0]), "R") {
		n := parts[0][1:]
		if n != "" {
			if of, err = strconv.Atoi(n); err != nil || of < 0 {
				return 0, false, from, "", fmt.Errorf("%q does not say how often it repeats", val)
			}
		}
		repeats, parts = n == "" || of > 1, parts[1:]
	}
	if len(parts) == 2 {
		if from, err = moment(parts[0], zone); err != nil {
			return 0, false, from, "", err
		}
		if from.Year() < firstYear {
			return 0, false, from, "", fmt.Errorf("the time %q cannot be read", val)
		}
		parts = parts[1:]
	}
	if len(parts) != 1 {
		return 0, false, from, "", fmt.Errorf("the time %q cannot be read", val)
	}
	_, err = ParseSpan(parts[0])
	return of, repeats, from, parts[0], err
}
