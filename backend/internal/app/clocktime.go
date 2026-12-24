package app

// When a rule of the clock opens cases. A moment has two times: the day of the
// rule, which is its name and never changes, and when it really is, which a
// holiday can move. Nothing here asks the store or the clock.

import (
	"iter"
	"slices"
	"strings"
	"time"
)

// clockDay is a day a rule names, as a date in UTC, and when its cases open.
type clockDay struct {
	day time.Time
	at  time.Time
}

func (m clockDay) name() string { return m.day.Format(time.DateOnly) }

// dateOn is the date of a time on the clock of its zone.
func dateOn(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// days are the days a rule names from one on, the oldest first, without end.
func (w *ClockWhen) days(from time.Time) iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) {
		inMonth := func(y int, m time.Month) time.Time {
			last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
			return last.AddDate(0, 0, min(w.Day, last.Day())-last.Day())
		}
		switch w.Every {
		case "once":
			if d, err := time.Parse(time.DateOnly, w.Date); err == nil && !d.Before(from) {
				yield(d)
			}
		case "week":
			for d := from.AddDate(0, 0, (w.Weekday-int(from.Weekday())+7)%7); yield(d); {
				d = d.AddDate(0, 0, 7)
			}
		case "month":
			for i := 0; ; i++ {
				if d := inMonth(from.Year(), from.Month()+time.Month(i)); !d.Before(from) && !yield(d) {
					return
				}
			}
		case "year":
			for i := 0; ; i++ {
				if d := inMonth(from.Year()+i, time.Month(w.Month)); !d.Before(from) && !yield(d) {
					return
				}
			}
		}
	}
}

// office: people work that day. Without a calendar those are Monday to Friday.
func (b businessCal) office(day time.Time) bool {
	if !b.c.Enabled || len(b.c.Days) == 0 {
		return day.Weekday() != time.Saturday && day.Weekday() != time.Sunday
	}
	return b.working(day)
}

// at is when the cases of a day are opened.
func (w *ClockWhen) at(day time.Time, cal businessCal) time.Time {
	d := day
	if step := map[string]int{"after": 1, "before": -1}[w.Shift]; step != 0 {
		for i := 0; !cal.office(d); i++ {
			if d = d.AddDate(0, 0, step); i == 400 { // nobody ever works
				d = day
				break
			}
		}
	}
	return wallTime(d, hm(w.At, 0), cal.loc)
}

// wallTime is when the clock of a zone shows a time of a day. Where summer
// time leaves it out, the next one there is; where it comes twice, the first.
func wallTime(day time.Time, minute int, loc *time.Location) time.Time {
	u := day.Add(time.Duration(minute) * time.Minute)
	_, before := u.Add(-24 * time.Hour).In(loc).Zone()
	_, after := u.Add(24 * time.Hour).In(loc).Zone()
	a, b := u.Add(-time.Duration(before)*time.Second).In(loc), u.Add(-time.Duration(after)*time.Second).In(loc)
	if b.Before(a) {
		a, b = b, a
	}
	for _, t := range []time.Time{a, b} {
		if dateOn(t).Equal(day) && t.Hour()*60+t.Minute() == minute {
			return t
		}
	}
	start, _ := b.ZoneBounds()
	return start
}

// moments are those of a rule after a day ("": from when it was switched on)
// that have come by now, the oldest first.
func (r *ClockRule) moments(cal businessCal, after string, now time.Time) []clockDay {
	var out []clockDay
	for m := range r.all(cal, after, r.From) {
		if m.at.After(now) {
			break
		}
		out = append(out, m)
	}
	return out
}

// next are the moments of a rule that come after now, at most n.
func (r *ClockRule) next(cal businessCal, after string, now time.Time, n int) []clockDay {
	var out []clockDay
	for m := range r.all(cal, after, now) {
		if out = append(out, m); len(out) == n {
			break
		}
	}
	return out
}

// all are the moments of a rule whose day comes after one and whose time after
// another. A day can be moved into the time: so it begins well before.
func (r *ClockRule) all(cal businessCal, after string, since time.Time) iter.Seq[clockDay] {
	from := dateOn(since.In(cal.loc)).AddDate(0, 0, -400)
	if d, err := time.Parse(time.DateOnly, after); err == nil && !d.Before(from) {
		from = d.AddDate(0, 0, 1)
	}
	return func(yield func(clockDay) bool) {
		for d := range r.When.days(from) {
			m := clockDay{day: d, at: r.When.at(d, cal)}
			if r.Until != "" && m.name() > r.Until || d.Year() > 9000 {
				return
			}
			if m.at.After(since) && !yield(m) {
				return
			}
		}
	}
}

const clockLate = 6 * time.Hour // a server should have opened it long ago

// chosen says which of the moments that have come are opened; the others were
// missed. What a server should have done before is for the rule to say.
func (r *ClockRule) chosen(due []clockDay, now time.Time) map[string]bool {
	out := map[string]bool{}
	if len(due) == 0 {
		return out
	}
	last := due[len(due)-1].at
	late := slices.DeleteFunc(slices.Clone(due), func(m clockDay) bool { return m.at.Equal(last) && now.Sub(m.at) <= clockLate })
	for _, m := range due {
		out[m.name()] = m.at.Equal(last) && now.Sub(m.at) <= clockLate
	}
	switch r.Late {
	case "all":
		for _, m := range late[max(len(late)-24, 0):] {
			out[m.name()] = true
		}
	case "last":
		if len(late) == len(due) {
			for _, m := range late {
				out[m.name()] = m.at.Equal(last)
			}
		}
	}
	return out
}

// readStart reads the time of a timer start as one of a rule: a day with a
// time, or a start that comes again every week, month or year.
func readStart(expr string, loc *time.Location) (*ClockWhen, bool) {
	kind, text, _ := strings.Cut(expr, ":")
	every := "once"
	if kind == "timeCycle" {
		p := strings.Split(strings.TrimSpace(text), "/")
		if len(p) != 3 || p[0] != "R" {
			return nil, false
		}
		if every = map[string]string{"P7D": "week", "P1W": "week", "P1M": "month", "P1Y": "year"}[p[2]]; every == "" {
			return nil, false
		}
		text = p[1]
	} else if kind != "timeDate" {
		return nil, false
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(text))
	if err != nil { // without an offset it is the time here
		if t, err = time.ParseInLocation("2006-01-02T15:04:05", strings.TrimSpace(text), loc); err != nil {
			return nil, false
		}
	}
	if t = t.In(loc); t.Second() != 0 {
		return nil, false
	}
	w := &ClockWhen{Every: every, At: t.Format("15:04"), Shift: "none"}
	switch every {
	case "once":
		w.Date = t.Format(time.DateOnly)
	case "week":
		w.Weekday = int(t.Weekday())
	case "month":
		w.Day = t.Day()
	case "year":
		w.Month, w.Day = int(t.Month()), t.Day()
	}
	return w, true
}
