package app

import (
	"testing"
	"time"
)

func TestRelativeTimes(t *testing.T) {
	now := time.Date(2026, 12, 23, 14, 30, 0, 0, time.UTC) // a Wednesday
	for s, want := range map[string]string{
		"now": "2026-12-23T14:30", "now-30d": "2026-11-23T14:30", "now/d": "2026-12-23T00:00", "now-1d/d": "2026-12-22T00:00", "now/w": "2026-12-21T00:00",
		"now/M": "2026-12-01T00:00", "now-1M/M": "2026-11-01T00:00", "now/y": "2026-01-01T00:00", "now/f": "2026-10-01T00:00", "now-1y/f": "2025-10-01T00:00",
		"2026-01-02T03:04:00Z": "2026-01-02T03:04", "rubbish": "2026-12-23T14:30",
	} {
		if got := resolveRel(s, now).Format("2006-01-02T15:04"); got != want {
			t.Errorf("%s: %s, want %s", s, got, want)
		}
	}
	if got := resolveRel("now/f", now.AddDate(0, 3, 0)).Format(time.DateOnly); got != "2026-10-01" {
		t.Errorf("in March the budget year began %s", got)
	}
}
