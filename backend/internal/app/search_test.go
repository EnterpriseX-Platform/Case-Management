package app_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Thai test strings are written as escapes to keep the sources ASCII.
const (
	// roof repair of the building, no spaces
	thaiSentence = "\u0e02\u0e2d\u0e0b\u0e48\u0e2d\u0e21\u0e2b\u0e25\u0e31\u0e07\u0e04\u0e32\u0e2d\u0e32\u0e04\u0e32\u0e23"
	// "roof", inside the sentence
	thaiPart = "\u0e2b\u0e25\u0e31\u0e07\u0e04\u0e32"
	// "computer"
	thaiOther = "\u0e04\u0e2d\u0e21\u0e1e\u0e34\u0e27\u0e40\u0e15\u0e2d\u0e23\u0e4c"
)

func TestParseSearch(t *testing.T) {
	q := app.ParseSearch(`roof "north wing" leak OR drip -closed`)
	want := [][]string{{"roof"}, {"north wing"}, {"leak", "drip"}}
	if !reflect.DeepEqual(q.Groups, want) || !reflect.DeepEqual(q.Not, []string{"closed"}) {
		t.Fatalf("%+v", q)
	}
}

func ids(rs []app.SearchResult) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Number)
	}
	return out
}

func TestSearchThaiBooleanAccess(t *testing.T) {
	w, c1 := filesSetup(t)
	ctx, s := w.ctx, w.s
	c2, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "intake", FiscalYear: 2027, Title: "Laptop request",
		Vars: map[string]any{"note": thaiOther + " for the north office"}})
	if err != nil {
		t.Fatal(err)
	}
	cur, _ := s.S.GetCase(ctx, c1.ID)
	cur.Instance.Vars["detail"] = thaiSentence
	if err := s.S.PutCase(ctx, cur); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UploadFile(ctx, clerk, c2.ID, "spec.csv", []byte("item,qty\nmonitor stand,4")); err != nil {
		t.Fatal(err)
	}
	find := func(by app.Actor, q string) []string {
		t.Helper()
		rs, err := s.Search(ctx, by, app.SearchInput{Q: q})
		if err != nil {
			t.Fatal(err)
		}
		return ids(rs)
	}
	if got := find(clerk, thaiPart); len(got) != 1 || got[0] != c1.Number {
		t.Fatalf("thai partial: %v", got)
	}
	rs, _ := s.Search(ctx, clerk, app.SearchInput{Q: thaiPart})
	hit := ""
	for _, p := range rs[0].Snippet {
		if p.Hit {
			hit += p.Text
		}
	}
	if hit != thaiPart {
		t.Fatalf("snippet highlight %q", hit)
	}
	if got := find(clerk, "north"); len(got) != 2 {
		t.Fatalf("north: %v", got)
	}
	if got := find(clerk, "north -laptop"); len(got) != 1 || got[0] != c1.Number {
		t.Fatalf("exclude: %v", got)
	}
	if got := find(clerk, `"north wing"`); len(got) != 1 || got[0] != c1.Number {
		t.Fatalf("phrase: %v", got)
	}
	if got := find(clerk, "roof OR monitor"); len(got) != 2 {
		t.Fatalf("or: %v", got)
	}
	if got := find(clerk, "monitor stand"); len(got) != 1 || got[0] != c2.Number {
		t.Fatalf("attachment text: %v", got)
	}
	if got := find(outsider, "north"); len(got) != 0 {
		t.Fatalf("outsider sees %v", got)
	}
	if got := find(clerk, "north"); !strings.HasPrefix(got[0], "INTAKE") {
		t.Fatalf("number %v", got)
	}
	rs, _ = s.Search(ctx, clerk, app.SearchInput{Q: "north", Status: "done"})
	if len(rs) != 0 {
		t.Fatal("status filter ignored")
	}
	_ = store.ErrNotFound
}
