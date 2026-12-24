package app_test

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// loanAPI keeps loans as somebody else's program does.
type loanAPI struct {
	mu    sync.Mutex
	rows  map[string]map[string]any
	asked []string
	all   bool // it gives every row, whatever it was asked for
	mute  bool // it writes and hangs up without an answer
}

func (a *loanAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, r.Method+" "+r.URL.RequestURI())
	if r.Header.Get("Authorization") != "Bearer "+farSecret {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	no, unit := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/loans"), "/"), r.URL.Query().Get("unit")
	in, row := map[string]any{}, a.rows[no]
	switch r.Method {
	case http.MethodGet:
		if no == "" {
			l := []any{}
			for _, k := range slices.Sorted(maps.Keys(a.rows)) {
				if a.all || unit == "" || a.rows[k]["unit"] == unit {
					l = append(l, a.rows[k])
				}
			}
			_ = json.NewEncoder(w).Encode(l)
			return
		}
	case http.MethodPost:
		_ = json.NewDecoder(r.Body).Decode(&in)
		no, _ = in["loan_no"].(string)
		if a.rows[no] != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		row = map[string]any{"state": "open", "amount": nil, "note": nil, "citizen": nil}
		maps.Copy(row, in)
		a.rows[no] = row
	case http.MethodPatch:
		_ = json.NewDecoder(r.Body).Decode(&in)
		if row != nil {
			maps.Copy(row, in)
		}
	case http.MethodDelete:
		delete(a.rows, no)
	}
	switch {
	case a.mute && r.Method != http.MethodGet:
		panic(http.ErrAbortHandler)
	case row == nil:
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		_ = json.NewEncoder(w).Encode(row)
	}
}

func (a *loanAPI) set(change func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	change()
}

// count is how often it was asked with a method, or with all of them.
func (a *loanAPI) count(method string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, x := range a.asked {
		if strings.HasPrefix(x, method) {
			n++
		}
	}
	return n
}

func (a *loanAPI) last() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.asked[len(a.asked)-1]
}

// The whole way, from a person to an API and back.
func TestRecordsOfARealAPI(t *testing.T) {
	r := loans(t)
	far := &loanAPI{rows: map[string]map[string]any{
		"L1": {"loan_no": "L1", "item": "tent", "unit": "AG1", "state": "open", "amount": 10.5, "note": "n1", "citizen": "1101"},
		"L2": {"loan_no": "L2", "item": "lamp", "unit": "AG2", "state": "open", "amount": 2, "note": "n2", "citizen": "1102"},
		"L3": {"loan_no": "L3", "item": "rope", "unit": "AG1", "state": "closed", "amount": 3, "note": "n3", "citizen": "1103"},
	}}
	srv := httptest.NewServer(far)
	t.Cleanup(srv.Close)
	t.Setenv("CM_SOURCE_ALLOW", strings.TrimPrefix(srv.URL, "http://")+";plain")
	src := apiSource()
	src.Place.Base, src.Place.Auth = srv.URL, "bearer"
	v, err := r.s.SaveSource(r.ctx, sysAdmin, "", 0, src)
	must(t, err)
	_, err = r.s.SetSourceSecret(r.ctx, sysAdmin, v.ID, farSecret)
	must(t, err)
	if x, err := r.s.CheckSource(r.ctx, sysAdmin, v.ID); err != nil || !x.OK {
		t.Fatalf("%+v %v", x, err)
	}
	r.edit(func(c *store.AppContent) {
		l := apiTable()
		l.Need = "api"
		c.Needs, c.Linked = append(c.Needs, store.Need{Key: "api", Kind: "rest", Name: store.Text{Th: "บริการ"}}), []store.Linked{l}
	})
	_, err = r.s.MatchNeed(r.ctx, designer, "alpha", "api", v.ID)
	must(t, err)
	r.src, r.rel = v.ID, r.release("alpha")
	r.approve(approver)

	for who, want := range map[*app.Actor][]string{&r.ana: {"L1", "L3"}, &r.ben: {"L2"}, &r.cho: {"L1", "L2", "L3"}} {
		if x := r.list(*who, app.RowsAsk{}); x.Outcome != "ok" || !slices.Equal(numbers(x), want) {
			t.Errorf("%s gets %+v", who.ID, x)
		}
	}
	if r.list(r.ana, app.RowsAsk{}); !strings.Contains(far.last(), "unit=AG1") {
		t.Errorf("asked was %s", far.last())
	}
	far.set(func() { far.all = true })
	if x := r.list(r.ana, app.RowsAsk{}); x.Outcome != "broken" || len(x.Rows) != 0 {
		t.Errorf("rows of others came along: %+v", x)
	}
	far.set(func() { far.all = false })

	// a question it has no parameter for is not one to send and to throw the answer away
	chief := r.in(r.cho, "alpha")
	n := far.count("")
	for _, w := range []app.AskedTest{{Column: "state", Op: "ne", Values: []string{"open"}}, {Column: "state", Op: "filled"}, {Column: "state", Op: "in", Values: []string{"open", "closed"}},
		{Column: "amount", Op: "eq", Values: []string{"3"}}, {Column: "amount", Op: "gt", Values: []string{"3"}}} {
		if x, err := r.s.RecordRows(chief, r.cho, "loans.list", app.RowsAsk{Where: []app.AskedTest{w}}); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%+v: %s %v", w, str(x), err)
		}
	}
	if far.count("") != n {
		t.Error("it was asked")
	}
	if r.list(r.cho, app.RowsAsk{Where: []app.AskedTest{{Column: "amount", Op: "gte", Values: []string{"3"}}}}); !strings.Contains(far.last(), "amount_from=3") {
		t.Errorf("asked was %s", far.last())
	}

	ref := r.ref("L1")
	if x := r.open(r.ben, ref); x.Outcome != "gone" {
		t.Errorf("a row of another unit: %+v", x)
	}
	seen := r.open(r.ana, ref).Row.Seen
	change := func(v map[string]any) answered {
		return r.run(r.ana, "loans.change", app.RunAsk{Request: id.New(), Ref: ref, Seen: seen, Values: v})
	}
	if x := change(map[string]any{"unit": "AG2"}); x.Outcome != "refused" || x.Code != "not-yours" || far.count("PATCH") != 0 {
		t.Errorf("a row was given away: %+v", x)
	}
	if x := change(map[string]any{"amount": "12.50"}); x.Outcome != "done" || x.Row == nil || x.Row.Cells["amount"] != "12.50" {
		t.Fatalf("%+v", x)
	}
	if x := change(map[string]any{"amount": "13"}); x.Outcome != "changed" || x.Now == nil || x.Now.Cells["amount"] != "12.50" || far.count("PATCH") != 1 {
		t.Errorf("%+v", x)
	}

	add := func(no string) (answered, string) {
		request := id.New()
		return r.run(r.ana, "loans.add", app.RunAsk{Request: request, Values: map[string]any{"loan_no": no, "item": "x"}}), request
	}
	if x, _ := add("L9"); x.Outcome != "done" || x.Row == nil || x.Row.Cells["unit"] != "AG1" {
		t.Errorf("%+v", x)
	}
	if x, _ := add("L2"); x.Outcome != "refused" || strings.Contains(str(x), "AG2") {
		t.Errorf("a number that is taken: %+v", x)
	}

	// it went through and nobody heard it: only a person can say so here
	far.set(func() { far.mute = true })
	n = far.count("POST")
	x, request := add("L10")
	if x.Outcome != "unknown" || far.count("POST") != n+1 {
		t.Errorf("sent %d times: %+v", far.count("POST")-n, x)
	}
	far.set(func() { far.mute = false })
	in := r.in(r.ana, "alpha")
	if o, err := r.s.LookAtWrite(in, r.ana, request); err != nil || o.Outcome != "unknown" {
		t.Errorf("%+v %v", o, err)
	}
	if o, err := r.s.SettleOwnWrite(in, r.ana, request, true); err != nil || o.Outcome != "done" {
		t.Errorf("%+v %v", o, err)
	}
	for _, want := range []string{"done", "gone"} {
		if x := r.run(r.cho, "loans.remove", app.RunAsk{Request: id.New(), Ref: ref, Sure: true}); x.Outcome != want {
			t.Errorf("want %s: %+v", want, x)
		}
	}
}
