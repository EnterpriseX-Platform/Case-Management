package app

// Holidays pasted or read from a file: any list with a date in every line,
// also as the government prints them: "วันจันทร์ที่ 13 เมษายน 2569 วันสงกรานต์".

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type HolidayRow struct {
	Line    int    `json:"line"`
	Date    string `json:"date,omitempty"` // 2026-04-13
	Name    string `json:"name,omitempty"`
	Problem string `json:"problem,omitempty"`
	Text    string `json:"text,omitempty"` // the line, when it cannot be read
}

const maxHolidays = 1000

var (
	reDateIn = regexp.MustCompile(`\d{4}-\d{1,2}-\d{1,2}|(?:\d{1,2}\s*[-–]\s*)?\d{1,2}\s*(?:/\s*\d{1,2}\s*/|-\d{1,2}-|\s[^\s\d]+(?:\s*(?:พ\.\s?ศ\.|ค\.\s?ศ\.))?)\s*\d{4}`)
	reEra    = regexp.MustCompile(`(?:พ\.\s?ศ\.|ค\.\s?ศ\.)`)
	reSpan   = regexp.MustCompile(`^(\d{1,2})\s*[-–]\s*(\d{1,2})(\s+[^\s\d].*)$`)
	reDayOf  = regexp.MustCompile(`^(?:วัน)?(?:จันทร์|อังคาร|พุธ|พฤหัสบดี|พฤหัส|ศุกร์|เสาร์|อาทิตย์)?(?:ที่)?$`)
)

func (s *Service) ReadHolidays(_ context.Context, by Actor, table [][]string) ([]HolidayRow, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if len(table) > maxHolidays {
		return nil, invalid("at most %d rows at once", maxHolidays)
	}
	out, seen, first := []HolidayRow{}, map[string]bool{}, true
	for i, cells := range table {
		line := strings.Join(strings.Fields(strings.Join(cells, " ")), " ")
		if line == "" {
			continue
		}
		dates, name := holidaysIn(line)
		if len(dates) == 0 {
			if !first { // the first line may be the head of the table
				out = append(out, HolidayRow{Line: i + 1, Text: cut(line, 200), Problem: "no date with a year of four digits"})
			}
			first = false
			continue
		}
		first = false
		for _, d := range dates {
			if !seen[d] {
				seen[d] = true
				out = append(out, HolidayRow{Line: i + 1, Date: d, Name: cut(name, 200)})
			}
		}
	}
	if len(seen) == 0 {
		return nil, invalid("no date was found")
	}
	return out, nil
}

// holidaysIn finds the date of a line, or the days of "13-15 เมษายน 2569";
// what is left is the name.
func holidaysIn(line string) (dates []string, name string) {
	line = arabic(line)
	at := reDateIn.FindStringIndex(line)
	if at == nil {
		return nil, ""
	}
	found := strings.Join(strings.Fields(reEra.ReplaceAllString(line[at[0]:at[1]], " ")), " ")
	from, to, rest := 0, 0, ""
	if m := reSpan.FindStringSubmatch(found); m != nil {
		from, _ = strconv.Atoi(m[1])
		to, _ = strconv.Atoi(m[2])
		rest = m[3]
	}
	if rest == "" || from > to {
		if d, why := importDay(found, true); why == "" {
			dates = []string{d}
		}
	} else {
		for n := from; n <= to; n++ {
			d, why := importDay(strconv.Itoa(n)+rest, true)
			if why != "" {
				return nil, ""
			}
			dates = append(dates, d)
		}
	}
	var words []string
	for i, w := range strings.Fields(line[:at[0]] + " " + line[at[1]:]) {
		w = strings.Trim(w, ",;|:–-")
		if _, err := strconv.Atoi(strings.Trim(w, ".()")); w == "" || i == 0 && err == nil || reDayOf.MatchString(w) { // a number of the row, a day of the week
			continue
		}
		words = append(words, w)
	}
	return dates, strings.Join(words, " ")
}

// checkHolidays keeps the list in order and only the names of days in it.
func checkHolidays(days []string, names map[string]string) ([]string, map[string]string, error) {
	days = slices.Compact(slices.Sorted(slices.Values(days)))
	if len(days) > maxHolidays {
		return nil, nil, invalid("at most %d holidays", maxHolidays)
	}
	kept := map[string]string{}
	for _, d := range days {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			return nil, nil, invalid("this is not a date: %s", cut(d, 40))
		}
		if n := strings.TrimSpace(names[d]); n != "" {
			kept[d] = cut(n, 200)
		}
	}
	return days, kept, nil
}
