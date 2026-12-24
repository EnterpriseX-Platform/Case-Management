package connect

import "testing"

func TestNumber(t *testing.T) {
	for in, want := range map[string]string{
		"0": "0", "-0.10": "-0.10", "007": "7", "9223372036854775807": "9223372036854775807",
		"1e3": "1000", "1.5e3": "1500", "1.2345e2": "123.45", "15e-3": "0.015", "-1E-2": "-0.01", "1.50": "1.50",
		"": "", "1.": "", ".5": "", "+1": "", "1,5": "", "NaN": "", "1e9999": "", "0x10": "", "1 ": "", "1\n": "",
	} {
		if got, ok := Number(in); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, not %q", in, got, ok, want)
		}
	}
}

func TestCanon(t *testing.T) {
	for _, c := range []struct {
		typ  string
		zone bool
		a, b string // one value, or b "" = none
	}{
		{"number", false, "1.50", "1.5"},
		{"money", false, "-0.00", "0"},
		{"number", false, "100", "100"},
		{"date", false, "2026-02-28", "2026-02-28"},
		{"date", false, "2026-02-30", ""},
		{"date", false, "2026-2-3", ""},
		{"time", true, "2026-12-24T10:00:00+07:00", "2026-12-24T03:00:00Z"},
		{"time", true, "2026-12-24T03:00:00.500Z", "2026-12-24T03:00:00.5Z"},
		{"time", true, "2026-12-24T10:00:00", ""},
		{"time", false, "2026-12-24T10:00:00.10", "2026-12-24T10:00:00.1"},
		{"time", false, "2026-12-24T10:00:00Z", ""},
		{"time", false, "2026-12-24 10:00:00", ""},
		{"yesno", false, "true", "true"},
		{"yesno", false, "t", ""},
		{"text", false, " a ", " a "},
	} {
		got, ok := Canon(c.typ, c.zone, c.a)
		if ok != (c.b != "") || ok && got != c.b {
			t.Errorf("%s %q: %q %v, not %q", c.typ, c.a, got, ok, c.b)
		}
	}
	for _, c := range [][3]string{
		{"number", "9", "10"}, {"number", "-10", "-9"}, {"number", "9007199254740992", "9007199254740993"},
		{"date", "2026-01-31", "2026-02-01"}, {"time", "2026-12-24T03:00:00Z", "2026-12-24T03:00:00.5Z"},
	} {
		if Compare(c[0], c[1], c[2]) >= 0 || Compare(c[0], c[2], c[1]) <= 0 || Compare(c[0], c[1], c[1]) != 0 {
			t.Errorf("%v stand the wrong way round", c)
		}
	}
}
