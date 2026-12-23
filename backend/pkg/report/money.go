package report

import (
	"math"
	"strconv"
	"strings"
)

// Amounts of money are written in one way wherever they stand: with
// separators, and with both digits of the satang or none (1,234 or 1,234.50,
// never 1,234.5). The page does the same in packages/core/src/numbers.ts; both
// are tested with internal/app/testdata/money.json.

// Round rounds half away from zero. 1.005 is a little less than that in the
// computer: the 15 digits people can rely on decide, not the 17th.
func Round(v float64, dec int) float64 {
	p := math.Pow10(dec)
	x := math.Abs(v) * p
	if math.IsNaN(x) || x >= 1<<52 { // it has no more decimals
		return v
	}
	if x < 1e14 {
		x, _ = strconv.ParseFloat(strconv.FormatFloat(x, 'g', 15, 64), 64)
	}
	return math.Copysign(math.Floor(x+0.5)/p, v) + 0
}

// Commas writes a number with separators; dec < 0 keeps the decimals it has.
func Commas(v float64, dec int) string {
	t := strconv.FormatFloat(math.Abs(v), 'f', dec, 64)
	whole, frac, _ := strings.Cut(t, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if frac != "" {
		whole += "." + frac
	}
	if v < 0 {
		whole = "-" + whole
	}
	return whole
}

// MoneyDecimals is how many decimals an amount is written with: none or two.
func MoneyDecimals(v float64) int {
	if x := Round(v, 2); x == math.Trunc(x) {
		return 0
	}
	return 2
}

// Money writes an amount.
func Money(v float64) string { return Commas(Round(v, 2), MoneyDecimals(v)) }

// numFormat is how Excel shows a number with that many decimals.
func numFormat(dec int) string {
	if dec > 0 {
		return "#,##0." + strings.Repeat("0", dec)
	}
	return "#,##0"
}

// decimals of a number in a column: those the column has, else those of an
// amount. ok is false for everything else, which is shown as it is.
func (t Table) decimals(col int, v any) (x float64, dec int, ok bool) {
	x, ok = v.(float64)
	if !ok || math.IsNaN(x) || math.IsInf(x, 0) {
		return 0, 0, false
	}
	if dec, ok = t.Decimals[col]; ok {
		return x, dec, true
	}
	if t.Money[col] {
		return x, MoneyDecimals(x), true
	}
	return 0, 0, false
}
