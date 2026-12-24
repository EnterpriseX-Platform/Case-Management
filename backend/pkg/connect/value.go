package connect

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	numberForm = regexp.MustCompile(`^(-?)([0-9]+)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]{1,4}))?$`)
	timeForm   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-][0-9]{2}:[0-9]{2})?$`)
)

// mostExponent keeps "1e9999" from becoming a text of ten thousand signs.
const mostExponent = 400

// Number writes a number without an exponent; its decimals stay as they are.
func Number(s string) (string, bool) {
	m := numberForm.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	whole, dec := m[2], m[3]
	if m[4] != "" {
		e, err := strconv.Atoi(m[4])
		if err != nil || e > mostExponent || e < -mostExponent {
			return "", false
		}
		for ; e > 0; e-- {
			next := "0"
			if dec != "" {
				next, dec = dec[:1], dec[1:]
			}
			whole += next
		}
		for ; e < 0; e++ {
			if whole == "" {
				whole = "0"
			}
			whole, dec = whole[:len(whole)-1], whole[len(whole)-1:]+dec
		}
	}
	if whole = strings.TrimLeft(whole, "0"); whole == "" {
		whole = "0"
	}
	if dec != "" {
		dec = "." + dec
	}
	return m[1] + whole + dec, true
}

// Canon is the one text all equal values of a type have: 1.50 becomes 1.5, a
// moment is told in UTC. It is there to compare, not to show. Not ok: the text
// is no value of this type.
func Canon(typ string, zone bool, s string) (string, bool) {
	switch typ {
	case "number", "money":
		n, ok := Number(s)
		if strings.Contains(n, ".") {
			n = strings.TrimSuffix(strings.TrimRight(n, "0"), ".")
		}
		if n == "-0" {
			n = "0"
		}
		return n, ok
	case "date":
		d, err := time.Parse(time.DateOnly, s)
		return s, err == nil && d.Format(time.DateOnly) == s
	case "time":
		m := timeForm.FindStringSubmatch(s)
		if m == nil || (m[2] != "") != zone {
			return "", false
		}
		if !zone {
			s += "Z"
		}
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return "", false
		}
		if s = t.UTC().Format(time.RFC3339Nano); !zone {
			s = strings.TrimSuffix(s, "Z")
		}
		return s, true
	case "yesno":
		return s, s == "true" || s == "false"
	}
	return s, true
}

// Compare tells which of two values comes first; both are from Canon.
func Compare(typ, a, b string) int {
	switch typ {
	case "number", "money":
		x, ok := new(big.Rat).SetString(a)
		y, ok2 := new(big.Rat).SetString(b)
		if ok && ok2 {
			return x.Cmp(y)
		}
	case "time":
		x, err := time.Parse(time.RFC3339Nano, strings.TrimSuffix(a, "Z")+"Z")
		y, err2 := time.Parse(time.RFC3339Nano, strings.TrimSuffix(b, "Z")+"Z")
		if err == nil && err2 == nil {
			return x.Compare(y)
		}
	}
	return strings.Compare(a, b)
}
