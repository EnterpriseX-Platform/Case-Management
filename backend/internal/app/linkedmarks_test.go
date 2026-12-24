package app

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

func TestWhatAGrantHolds(t *testing.T) {
	for _, x := range []struct {
		kind, pattern, object string
		want                  bool
	}{
		{"postgres", "public.loans", "public.loans", true}, {"postgres", "public.loans", "public.loans2", false}, {"postgres", "public.*", "public.loans", true},
		{"postgres", "public.*", "publicity.loans", false}, {"postgres", "public.*", "public.a.b", false}, {"postgres", "public.*", "public.", false},
		{"rest", "/loans", "/loans", true}, {"rest", "/loans/*", "/loans/open", true}, {"rest", "/loans", "/loans-of-others", false}, {"rest", "/loans/open", "/loans", false},
	} {
		if covers(x.kind, x.pattern, x.object) != x.want {
			t.Errorf("%s and %s", x.pattern, x.object)
		}
	}
}

// Neither another path nor another place where counting begins leads around a mark.
func TestMarksHoldForEveryWay(t *testing.T) {
	src := &Source{Place: connect.Place{Kind: "rest"}, Marks: []Mark{{Object: "/people", At: []string{"national_id"}, As: "closed"}, {Object: "/pay", At: []string{"bank", "no"}, As: "personal"}}}
	table := func(object string, call store.RestCall, at ...string) *store.Linked {
		return &store.Linked{Key: "x", Object: object, Columns: []store.LinkedColumn{{Key: "c", At: at}}, Ops: []store.LinkedOp{{Key: "op", Does: "open", Rest: &call}}}
	}
	for what, x := range map[string]struct {
		t                *store.Linked
		closed, personal bool
		op               string
	}{
		"the path itself":       {t: table("/people", store.RestCall{Path: "/people"}, "national_id"), closed: true},
		"a path below":          {t: table("/people/active", store.RestCall{Path: "/people/active"}, "national_id"), closed: true},
		"a longer way":          {t: table("/people", store.RestCall{Path: "/people"}, "data", "national_id"), closed: true},
		"in large letters":      {t: table("/People", store.RestCall{Path: "/People"}, "national_id"), closed: true},
		"counting begins there": {t: table("/people", store.RestCall{Path: "/people", One: []string{"national_id"}}), closed: true},
		"half of it in front":   {t: table("/pay", store.RestCall{Path: "/pay", Rows: []string{"bank"}}, "no"), personal: true},
		"what stands below":     {t: table("/pay", store.RestCall{Path: "/pay"}, "bank", "no", "part"), personal: true},
		"a name in large ones":  {t: table("/people", store.RestCall{Path: "/people"}, "National_ID"), closed: true},
		"all of it in front":    {t: table("/pay", store.RestCall{Path: "/pay", Rows: []string{"bank", "no"}}, "x"), personal: true},
		"half of the way":       {t: table("/pay", store.RestCall{Path: "/pay"}, "bank", "name", "no")},
		"another path":          {t: table("/loans", store.RestCall{Path: "/loans"}, "national_id")},
		"another name":          {t: table("/people", store.RestCall{Path: "/people"}, "name")},
		"as the count":          {t: table("/people", store.RestCall{Path: "/people", Total: []string{"national_id"}}, "name"), op: "national_id"},
		"as the yes":            {t: table("/people", store.RestCall{Path: "/people", Yes: &store.RestYes{At: []string{"x", "national_id"}}}, "name"), op: "x.national_id"},
	} {
		m := marksOf(src, x.t)
		if m.closed["c"] != x.closed || m.personal["c"] != x.personal || (m.ops["op"] != "") != (x.op != "") {
			t.Errorf("%s: %+v", what, m)
		}
	}
	db := &Source{Place: connect.Place{Kind: "postgres"}, Marks: []Mark{{Object: "public.*", At: []string{"No"}, As: "closed"}}}
	for name, want := range map[string]bool{"No": true, "no": false} { // there two names in other letters are two columns
		if m := marksOf(db, &store.Linked{Object: "public.a", Columns: []store.LinkedColumn{{Key: "c", At: []string{name}}}}); m.closed["c"] != want {
			t.Errorf("%s: %+v", name, m)
		}
	}
	if m := marksOf(nil, &store.Linked{Columns: []store.LinkedColumn{{Key: "a", Personal: true}, {Key: "b"}}}); !m.personal["a"] || m.personal["b"] {
		t.Errorf("%+v", m)
	}
}

// What a page is told stays a secret of ours, and holds for one row alone.
func TestNamesAndMarksOfRows(t *testing.T) {
	t.Setenv("CM_DATA_KEY", "one")
	s, ctx := New(store.NewMemory(), nil, []byte("x")), t.Context()
	l := &store.Linked{Key: "loans", ID: []string{"a", "b"}, Columns: []store.LinkedColumn{{Key: "sum", Type: "money"}, {Key: "at", Type: "time", Found: store.Found{Zone: true}}, {Key: "note", Type: "text"}}}
	key := []string{"1101", "ก|ข"}
	ref, err := s.rowRef(ctx, "alpha", "loans", key)
	if err != nil || strings.Contains(ref, "1101") || strings.ContainsAny(ref, "/+=") {
		t.Fatal(ref, err)
	}
	if again, _ := s.rowRef(ctx, "alpha", "loans", key); again != ref {
		t.Error("the same row has two names")
	}
	if k, err := s.openRef(ctx, "alpha", l, ref); err != nil || !slices.Equal(k, key) {
		t.Error(k, err)
	}
	if _, err := s.openRef(ctx, "beta", l, ref); err == nil {
		t.Error("it opens in another app")
	}
	if _, err := s.openRef(store.WithTenant(ctx, "elsewhere"), "alpha", l, ref); err == nil {
		t.Error("it opens in another organisation")
	}
	other := *l
	other.Key = "pay"
	if _, err := s.openRef(ctx, "alpha", &other, ref); err == nil {
		t.Error("it opens in another table")
	}

	at := func(m map[string]string) *connect.Row {
		r := &connect.Row{Key: key, Cells: map[string]*string{}}
		for k, v := range m {
			r.Cells[k] = &v
		}
		return r
	}
	was := map[string]string{"sum": "1.50", "at": "2026-11-01T09:00:00+07:00", "note": ""}
	seen := s.sealSeen(ctx, "alpha", l, at(was), []string{"sum", "at", "note"})
	x, err := s.openSeen(ctx, "alpha", l, key, seen)
	if err != nil {
		t.Fatal(err)
	}
	if d := s.differs(l, x, at(map[string]string{"sum": "1.5", "at": "2026-11-01T02:00:00Z", "note": ""})); len(d) != 0 {
		t.Errorf("equal values differ: %v", d)
	}
	now := maps.Clone(was)
	delete(now, "note") // an empty text is not the same as nothing
	if now["sum"] = "1.51"; !slices.Equal(s.differs(l, x, at(now)), []string{"sum", "note"}) {
		t.Errorf("%v", s.differs(l, x, at(now)))
	}
	if _, err := s.openSeen(ctx, "alpha", l, []string{"1", "2"}, seen); err == nil {
		t.Error("what was seen of one row holds for another")
	}
	if _, err := s.openSeen(ctx, "alpha", l, key, seen[:len(seen)-1]+"A"); err == nil && !strings.HasSuffix(seen, "A") {
		t.Error("it can be changed on the way")
	}
	if a, b := s.rowMark(ctx, "alpha", "loans", []string{"a", "bc"}), s.rowMark(ctx, "alpha", "loans", []string{"ab", "c"}); a == b || a == "" {
		t.Error("two rows have one mark")
	}
}

// Equal values are the same write only in one app, one action and one row.
func TestWhatIsTheSameWrite(t *testing.T) {
	t.Setenv("CM_DATA_KEY", "one")
	s, no := New(store.NewMemory(), nil, []byte("x")), "1101"
	same := func(app, op string, key []string, values map[string]*string) string {
		c := &linkedCall{inApp: &inApp{app: &store.App{Key: app}}, t: &store.Linked{Key: "loans"}, op: &store.LinkedOp{Key: op}}
		return s.sameWrite(c, &connect.Change{Key: key, Values: values})
	}
	v := map[string]*string{"no": &no, "item": nil}
	first := same("alpha", "add", nil, v)
	if first != same("alpha", "add", nil, map[string]*string{"item": nil, "no": &no}) || strings.Contains(first, no) {
		t.Errorf("%s", first)
	}
	for what, x := range map[string]string{"another app": same("beta", "add", nil, v), "another action": same("alpha", "lend", nil, v),
		"another row": same("alpha", "add", []string{"1"}, v), "a value less": same("alpha", "add", nil, map[string]*string{"no": &no})} {
		if x == first {
			t.Errorf("%s is the same", what)
		}
	}
}

func TestWhenAWriteIsAskedAbout(t *testing.T) {
	end := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	c := &store.SourceCall{EndedAt: &end, Proof: []byte(`1`)}
	for after, want := range map[time.Duration]time.Duration{0: time.Minute, time.Minute: 5 * time.Minute, 5 * time.Minute: 30 * time.Minute, 30 * time.Minute: 90 * time.Minute, 24 * time.Hour: 0} {
		x := nextLook(c, end.Add(after))
		if want == 0 && x != nil || want != 0 && (x == nil || x.Sub(end) != want) {
			t.Errorf("after %s: %v", after, x)
		}
	}
	if c.Proof = nil; nextLook(c, end) != nil {
		t.Error("there is nothing to ask by")
	}
}
