package migrations

import (
	"os"
	"strings"
	"testing"
)

// A script that is not in the list would never run.
func TestEveryScriptIsInTheList(t *testing.T) {
	es, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	all := All()
	i := 0
	for _, e := range es {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		b, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if i >= len(all) || all[i] != string(b) {
			t.Fatalf("%s is not number %d of All()", e.Name(), i+1)
		}
		i++
	}
	if i != len(all) {
		t.Fatalf("%d scripts, %d in the list", i, len(all))
	}
}
