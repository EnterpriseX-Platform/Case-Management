package kube

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// quantity is an amount as Kubernetes writes it: "250m", "128Mi", "1e3".
type quantity string

func (q *quantity) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) != nil {
		s = string(b) // a plain number
	}
	*q = quantity(s)
	return nil
}

var unitOf = map[string]float64{"n": 1e-9, "u": 1e-6, "m": 1e-3, "": 1, "k": 1e3, "M": 1e6, "G": 1e9, "T": 1e12, "P": 1e15, "E": 1e18,
	"Ki": 1 << 10, "Mi": 1 << 20, "Gi": 1 << 30, "Ti": 1 << 40, "Pi": 1 << 50, "Ei": 1 << 60}

func (q quantity) value() float64 {
	s := strings.TrimSpace(string(q))
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v
	}
	i := strings.LastIndexAny(s, "0123456789.") + 1
	v, err := strconv.ParseFloat(s[:i], 64)
	u, ok := unitOf[s[i:]]
	if err != nil || !ok {
		return 0
	}
	return v * u
}

func (q quantity) milli() int64 { return int64(math.Round(q.value() * 1000)) }
func (q quantity) bytes() int64 { return int64(math.Round(q.value())) }
