package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A date may have an earliest and a latest day: notBefore and notAfter hold
// "today", a day ("2026-10-01"), or "=key", another date beside it. The page
// says it while the date is chosen (packages/core/src/dates.ts); here it counts.

const dayForm = "2006-01-02"

var dateLimits = []string{"notBefore", "notAfter"}

// checkDateLimits looks at the limits of one field when a form is saved.
func checkDateLimits(fd map[string]any) error {
	for _, lim := range dateLimits {
		x := strOf(fd[lim])
		if fd[lim] == nil || x == "" {
			continue
		}
		if fd["type"] != "date" {
			return invalid("%v: only a date has an earliest or a latest day", fd["label"])
		}
		if x == "today" {
			continue
		}
		if k, ok := strings.CutPrefix(x, "="); ok {
			if k == strOf(fd["key"]) || !keyRe.MatchString(k) {
				return invalid("%v: choose again which date it is compared with", fd["label"])
			}
			continue // a date of the case, or of this form: an empty one limits nothing
		}
		if _, err := time.Parse(dayForm, x); err != nil {
			return invalid("%v: %q is not a day", fd["label"], x)
		}
	}
	return nil
}

// checkDates refuses days outside the limits of their fields. What the case
// holds already and nobody changed does not become wrong because time went by.
func (s *Service) checkDates(ctx context.Context, f *store.Form, data, held map[string]any, shown []string) error {
	all := layer(held, data)
	skipped := skippedPages(f, all)
	today := s.Now().In(s.localZone(ctx)).Format(dayForm)
	var errs []string
	for _, fd := range fields(f) {
		k := strOf(fd["key"])
		if pg := strOf(fd["page"]); contains(shown, k) || pg != "" && skipped[pg] || !visibleNow(fd, all) {
			continue
		}
		label := fmt.Sprint(fd["label"])
		if fd["type"] == "table" {
			cols, was := subFields(fd, "columns"), rowsOf(held[k])
			for i, row := range rowsOf(data[k]) {
				var old map[string]any
				if i < len(was) {
					old = was[i]
				}
				for _, c := range cols {
					if c["type"] != "date" {
						continue
					}
					if e := outsideDates(ctx, c, row, old, layer(all, row), append(slices.Clone(cols), fields(f)...), today); e != "" {
						errs = append(errs, fmt.Sprintf("%s, row %d, %v: %s", label, i+1, c["label"], e))
					}
				}
			}
			continue
		}
		if e := outsideDates(ctx, fd, data, held, all, fields(f), today); e != "" {
			if m := strOf(fd["message"]); m != "" {
				e = m
			}
			errs = append(errs, label+": "+e)
		}
	}
	if len(errs) > 0 {
		return invalid("%s", strings.Join(errs, "; "))
	}
	return nil
}

func rowsOf(v any) []map[string]any {
	var out []map[string]any
	for _, r := range listIn(v) {
		m, _ := r.(map[string]any)
		out = append(out, m)
	}
	return out
}

func outsideDates(ctx context.Context, fd, data, held, all map[string]any, beside []map[string]any, today string) string {
	v := dayOf(data[strOf(fd["key"])])
	if fd["type"] != "date" || v == "" || fd["readOnly"] == true || strOf(fd["calc"]) != "" {
		return ""
	}
	for _, lim := range dateLimits {
		x, name := strOf(fd[lim]), ""
		if k, ok := strings.CutPrefix(x, "="); ok {
			x = dayOf(all[k])
			for _, o := range beside {
				if o["key"] == k {
					name = fmt.Sprintf("%v, ", o["label"])
					break
				}
			}
		} else if x == "today" {
			if x = today; v == dayOf(held[strOf(fd["key"])]) {
				continue
			}
		}
		if x == "" || lim == "notBefore" && v >= x || lim == "notAfter" && v <= x {
			continue
		}
		return fmt.Sprintf(map[string]string{"notBefore": "must not be before %s%s", "notAfter": "must not be after %s%s"}[lim], name, dayWords(ctx, x))
	}
	return ""
}

// dayOf is the day of a value, "" when it is none; days compare as text.
func dayOf(v any) string {
	x := strOf(v)
	if len(x) > 10 {
		x = x[:10]
	}
	if _, err := time.Parse(dayForm, x); err != nil {
		return ""
	}
	return x
}

func dayWords(ctx context.Context, day string) string {
	if d, err := time.Parse(dayForm, day); err == nil && langOf(ctx) != "en" {
		return thaiDate(d)
	}
	return day
}
