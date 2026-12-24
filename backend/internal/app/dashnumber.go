package app

// How a figure is written: scale, unit, decimals, colours by limits and words
// for values. The numbers stay exact until they are shown; Excel keeps them
// exact and shows them in the same way.

import (
	"math"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

var limitColors = []string{"red", "amber", "green", "blue"}

func checkFormat(title string, f *store.NumberFormat) error {
	if f == nil {
		return nil
	}
	if f.Scale != "" && f.Scale != "thousand" && f.Scale != "million" {
		return invalid("%s: unknown scale %q", title, f.Scale)
	}
	if f.Decimals != nil && (*f.Decimals < 0 || *f.Decimals > 4) {
		return invalid("%s: a figure has 0 to 4 decimals", title)
	}
	if max(len([]rune(f.Unit)), len([]rune(f.UnitEn))) > 40 {
		return invalid("%s: the unit is too long", title)
	}
	for _, l := range f.Limits {
		if !contains(limitColors, l.Color) {
			return invalid("%s: choose a colour for each limit", title)
		}
	}
	return nil
}

// places is how exact a figure is worked out: two decimals, or as many as it shows.
func places(m store.Measure) int {
	if m.Format != nil && m.Format.Decimals != nil && *m.Format.Decimals > 2 {
		return *m.Format.Decimals
	}
	return 2
}

func roundFigure(v any, n int) any {
	f, ok := v.(float64)
	if !ok {
		return v
	}
	return roundTo(f, n) // as the lists and the cases round
}

func scaleOf(f *store.NumberFormat) float64 {
	if f != nil && f.Scale == "thousand" {
		return 1e3
	}
	if f != nil && f.Scale == "million" {
		return 1e6
	}
	return 1
}

// unitOf is the unit with its scale in words: "million baht", "ล้านบาท".
func unitOf(f *store.NumberFormat, lang string) string {
	if f == nil {
		return ""
	}
	sep := " "
	if lang == "th" {
		sep = ""
	}
	return strings.Trim(say(lang, f.Scale)+sep+f.Unit, " ")
}

func colorOf(f *store.NumberFormat, v float64) string {
	out, from := "", math.Inf(-1)
	if f != nil {
		for _, l := range f.Limits {
			if v >= l.From && l.From >= from {
				out, from = l.Color, l.From
			}
		}
	}
	return out
}

// writeNumber is a figure as a cell for print and Excel. percent: it is a
// percentage, whatever else its format says about units. money: an amount, with
// both digits of the satang or none when its format leaves that open.
func writeNumber(v any, f *store.NumberFormat, percent, money bool, lang string) any {
	n, ok := numVal(v)
	if !ok || v == nil {
		return v
	}
	if _, text := v.(string); text {
		return v
	}
	c := report.Num{Value: n, Color: colorOf(f, n)}
	if f != nil {
		for _, w := range f.Words {
			if math.Abs(w.Value-n) < 1e-9 && w.Text != "" {
				c.Text, c.Word = w.Text, true
				return c
			}
		}
	}
	by, dec, format := scaleOf(f), -1, "#,##0"
	if f != nil && f.Decimals != nil {
		dec = *f.Decimals
	}
	if dec < 0 && money && !percent {
		dec = report.MoneyDecimals(n / by)
	}
	if dec < 0 {
		for dec = 0; dec < 2 && math.Abs(roundFigure(n/by, dec).(float64)-n/by) > 1e-9; dec++ {
		}
	}
	if dec > 0 {
		format += "." + strings.Repeat("0", dec)
	}
	format += strings.Repeat(",", map[float64]int{1e3: 1, 1e6: 2}[by])
	unit := unitOf(f, lang)
	c.Text = withCommas(roundTo(n/by, dec), dec)
	if percent {
		unit, c.Text, format = "", c.Text+"%", format+`"%"`
	}
	if unit != "" {
		c.Text += " " + unit
		format += ` "` + strings.ReplaceAll(unit, `"`, "") + `"`
	}
	c.Format = format
	return c
}
