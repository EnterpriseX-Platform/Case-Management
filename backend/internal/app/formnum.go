package app

import (
	"fmt"
	"math"
	"regexp"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// Numbers of a form have the decimals the builder set (0-6) and a unit. They
// are rounded here the way the page does it (frontend/src/lib/numbers.ts), so
// that what is shown, added up and kept is the same number.

const maxDecimals = 6

// roundTo rounds half away from zero, by the digits people can rely on.
func roundTo(v float64, dec int) float64 { return report.Round(v, dec) }

// steady takes the noise of the computer out of a number that was worked out,
// so that 0.1 + 0.2 is 0.3 when it is compared with a limit. Large numbers
// stay: 15 digits would cut their satang.
func steady(v float64) float64 {
	if math.Abs(v) < 1e13 {
		v, _ = strconv.ParseFloat(strconv.FormatFloat(v, 'g', 15, 64), 64)
	}
	return v + 0
}

// decimalsOf are the decimals set for a field of a form.
func decimalsOf(fd map[string]any) (int, bool) {
	if t, _ := fd["type"].(string); t != "number" && t != "money" {
		return 0, false
	}
	n, ok := number(fd["decimals"])
	return int(n), ok && n >= 0 && n <= maxDecimals
}

func checkDecimals(fd map[string]any) error {
	if v, ok := fd["decimals"]; ok && v != nil {
		if n, ok := number(v); !ok || n < 0 || n > maxDecimals || n != math.Trunc(n) {
			return fmt.Errorf("the decimals must be 0 to %d", maxDecimals)
		}
	}
	return nil
}

// roundField rounds a value of the case data; anything but a number stays.
func roundField(f store.DataField, v any) any {
	if n, ok := number(v); ok && f.Decimals != nil && (f.Type == "number" || f.Type == "money") {
		return roundTo(n, *f.Decimals)
	}
	return v
}

var amountPattern = regexp.MustCompile(`^\s*-?\d[\d,]*(\.\d+)?\s*$`)

// asAmount is what a field of money holds. An amount can stand in a case as
// text, from another system or from when the question was one for text.
func asAmount(v any) any {
	if t, ok := v.(string); ok && amountPattern.MatchString(t) {
		if n, ok := numVal(t); ok {
			return n
		}
	}
	return v
}

// numberText writes a number with its decimals, without its unit; an amount
// for which nobody set them as money is written everywhere.
func numberText(f store.DataField, n float64) string {
	if f.Decimals != nil {
		return withCommas(roundTo(n, *f.Decimals), *f.Decimals)
	}
	if f.Type == "money" {
		return report.Money(n)
	}
	return withCommas(n, -1)
}

// labelUnit is the label of a column with its unit.
func labelUnit(f store.DataField) string {
	l := firstNonEmpty(f.Label, f.Key)
	if f.Unit != "" && (f.Type == "number" || f.Type == "money") {
		l += " (" + f.Unit + ")"
	}
	return l
}
