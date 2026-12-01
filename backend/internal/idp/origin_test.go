package idp

import (
	"net/http/httptest"
	"testing"
)

func TestSameOrigin(t *testing.T) {
	iss := "https://cases.example.org/idp"
	for _, c := range []struct {
		origin, site string
		ok           bool
	}{
		{"https://cases.example.org", "same-origin", true},
		{"null", "same-origin", true}, // what browsers send with a strict referrer policy
		{"null", "", false},
		{"https://evil.example", "cross-site", false},
		{"https://evil.example", "", false},
		{"", "", true},
	} {
		r := httptest.NewRequest("POST", "/idp/signin/x", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		if got := sameOrigin(r, iss); got != c.ok {
			t.Errorf("origin %q site %q: %v", c.origin, c.site, got)
		}
	}
}
