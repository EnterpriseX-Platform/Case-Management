package id

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		x := New()
		if !Valid(x) || seen[x] {
			t.Fatalf("%q", x)
		}
		seen[x] = true
	}
	for _, x := range []string{"", "new", strings.Repeat("a", 23), strings.Repeat("a", 25), "1" + strings.Repeat("a", 23), "A" + strings.Repeat("a", 23),
		strings.Repeat("a", 23) + "Z", strings.Repeat("a", 22) + "@2", strings.Repeat("a", 23) + "-", strings.Repeat("a", 21) + "ก", "somebody@example.org.uk1"} {
		if Valid(x) {
			t.Errorf("%q passes for an id", x)
		}
	}
	if !Valid("purchaserequestattachmen") { // a word of 24 letters cannot be told apart
		t.Error("letters alone")
	}
}
