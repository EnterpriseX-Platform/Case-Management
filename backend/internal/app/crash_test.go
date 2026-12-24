package app_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// A process may die between any two things it writes, and the answer to what it
// wrote last may get lost. Here everything that moves a case is broken off
// after its first write, its second and so on, each time carried on by another
// process, until it comes through. The case must end like one nobody disturbed:
// nothing left out, and nothing done twice that is not marked as the same.

// wire stands between one process and the database. It reads what is asked, so
// that it can break off at the write it is told.
type wire struct {
	l    net.Listener
	to   string // the database
	dies bool   // the whole process goes; else one answer is lost and the process lives on

	mu    sync.Mutex
	conns map[net.Conn]bool
	at, n int    // break off at the at-th, 0 never; seen so far
	where string // what it broke off at
	dead  bool
}

func newWire(t *testing.T, to string, dies bool) *wire {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	w := &wire{l: l, to: to, dies: dies, conns: map[net.Conn]bool{}}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go w.carry(c)
		}
	}()
	return w
}

func (w *wire) arm(at int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.at, w.n, w.where = at, 0, ""
}

func (w *wire) broke() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.where
}

// here counts one more place to break off, and says whether this is the one.
func (w *wire) here(what string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.at == 0 || w.where != "" {
		return false
	}
	if w.n++; w.n != w.at {
		return false
	}
	w.where = what
	return true
}

// kill is the end of the process: no connection is left, and none is made again.
func (w *wire) kill() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.dead = true
	for c := range w.conns {
		c.Close()
	}
}

func (w *wire) close() {
	w.l.Close()
	w.kill()
}

func (w *wire) hold(c net.Conn) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dead {
		c.Close()
		return false
	}
	w.conns[c] = true
	return true
}

func (w *wire) carry(c net.Conn) {
	defer c.Close()
	if !w.hold(c) {
		return
	}
	s, err := net.Dial("tcp", w.to)
	if err != nil {
		return
	}
	defer s.Close()
	if !w.hold(s) {
		return
	}
	var lost atomic.Bool // the answer to what is asked now does not arrive
	go func() {
		defer c.Close()
		defer s.Close()
		r := bufio.NewReader(s)
		for {
			kind, msg, err := message(r)
			if err != nil {
				return
			}
			if lost.Load() {
				if kind == 'Z' { // it is done, and nobody will hear of it
					if w.dies {
						w.kill()
					}
					return
				}
				continue
			}
			if _, err := c.Write(msg); err != nil {
				return
			}
		}
	}()
	w.asks(bufio.NewReader(c), s, &lost)
}

func (w *wire) asks(r *bufio.Reader, s net.Conn, lost *atomic.Bool) {
	head := make([]byte, 4) // the first message has no kind
	if _, err := io.ReadFull(r, head); err != nil {
		return
	}
	hello := make([]byte, binary.BigEndian.Uint32(head)-4)
	if _, err := io.ReadFull(r, hello); err != nil {
		return
	}
	if _, err := s.Write(append(head, hello...)); err != nil {
		return
	}
	prepared, open := map[string]string{}, false // open: in a transaction
	for {
		kind, msg, err := message(r)
		if err != nil {
			return
		}
		sql, body := "", msg[5:]
		switch kind {
		case 'Q':
			sql, _ = word(body)
		case 'P':
			name, rest := word(body)
			prepared[name], _ = word(rest)
		case 'B':
			_, rest := word(body)
			name, _ := word(rest)
			sql = prepared[name]
		}
		first, writes := does(sql)
		switch {
		case first == "BEGIN":
			open = true
		case first == "ROLLBACK":
			open = false
		case first == "COMMIT":
			open = false
			if w.dies && w.here("before commit") {
				w.kill()
				return
			}
			if w.here("after commit") {
				lost.Store(true)
			}
		case writes && w.dies:
			if w.here("before " + sql) {
				w.kill()
				return
			}
		case writes && !open:
			if w.here("after " + sql) {
				lost.Store(true)
			}
		}
		if _, err := s.Write(msg); err != nil {
			return
		}
	}
}

// message is one message as it is sent: its kind, its length, what it says.
func message(r *bufio.Reader) (byte, []byte, error) {
	head := make([]byte, 5)
	if _, err := io.ReadFull(r, head); err != nil {
		return 0, nil, err
	}
	n := int(binary.BigEndian.Uint32(head[1:]))
	if n < 4 {
		return 0, nil, errors.New("no message")
	}
	msg := make([]byte, 1+n)
	copy(msg, head)
	_, err := io.ReadFull(r, msg[5:])
	return head[0], msg, err
}

func word(b []byte) (string, []byte) {
	x, rest, _ := bytes.Cut(b, []byte{0})
	return string(x), rest
}

func does(sql string) (first string, writes bool) {
	f := strings.Fields(strings.ToUpper(sql))
	if len(f) == 0 {
		return "", false
	}
	first = strings.TrimSuffix(f[0], ";")
	is := func(x string) bool { return x == "INSERT" || x == "UPDATE" || x == "DELETE" }
	return first, is(first) || first == "WITH" && slices.ContainsFunc(f, func(x string) bool { return is(strings.Trim(x, "()")) })
}

// heard is everybody outside: the system that is called, the broker and the
// mail program. What comes again under the key it had is the same, and that is
// all a process that dies can promise them.
type heard struct {
	mu   sync.Mutex
	keys map[string]map[string]int
}

func (h *heard) note(what, key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.keys[what] == nil {
		h.keys[what] = map[string]int{}
	}
	h.keys[what][key]++
}

func (h *heard) told() (out []string, again int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, k := range slices.Sorted(maps.Keys(h.keys)) {
		out = append(out, fmt.Sprintf("outside: %s, %d different", k, len(h.keys[k])))
		for _, n := range h.keys[k] {
			again += n - 1
		}
	}
	return out, again
}

func (h *heard) Service(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	h.note("call of "+n.ID, app.IdempotencyKey(ctx))
	if n.ID == "pay" && v["fixed"] != true {
		return nil, engine.TurnedDown(422, errors.New("no budget"))
	}
	return map[string]any{"answer_" + n.ID: "yes"}, nil
}

func (h *heard) Rule(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	return h.Service(ctx, n, v)
}

func (h *heard) Publish(_ context.Context, subject string, body []byte) error {
	var x struct{ ID string }
	if err := json.Unmarshal(body, &x); err != nil {
		return err
	}
	h.note("event "+subject, x.ID)
	return nil
}

const crashFlow = robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/>
<boundaryEvent id="remind" attachedToRef="a" cancelActivity="false"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
<userTask id="note" cm:role="clerk"/><endEvent id="noted"/>
<serviceTask id="order" cm:url="http://erp.example"/><serviceTask id="pay" cm:url="http://erp.example" cm:retries="1"/>
<parallelGateway id="fork"/><callActivity id="open" calledElement="kid"/>
<intermediateCatchEvent id="month"><timerEventDefinition><timeDuration>P30D</timeDuration></timerEventDefinition></intermediateCatchEvent>
<userTask id="later" cm:role="clerk"/><receiveTask id="wait" name="paid"/><parallelGateway id="join"/>
<scriptTask id="sum"><script>total = amount * 2</script></scriptTask>
<userTask id="each" cm:role="clerk"><multiInstanceLoopCharacteristics><loopCardinality>3</loopCardinality></multiInstanceLoopCharacteristics></userTask><endEvent id="e"/>`

const reminded = robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/>
<boundaryEvent id="%s" attachedToRef="a"><timerEventDefinition><timeDuration>P40D</timeDuration></timerEventDefinition></boundaryEvent>
<userTask id="chase" cm:role="clerk"/><userTask id="b" cm:role="clerk"/><endEvent id="e"/>`

// life is one run through everything.
type life struct {
	*robust
	how  string // "", "dies", "lost"
	db   *url.URL
	out  *heard
	cuts int
}

func liveThrough(t *testing.T, how string) ([]string, *life) {
	x := &life{robust: newRobust(t), how: how, out: &heard{keys: map[string]map[string]int{}}}
	var err error
	if x.db, err = url.Parse(os.Getenv("CM_TEST_DATABASE_URL")); err != nil {
		t.Fatal(err)
	}
	was := app.Mailer
	app.Mailer = func(m app.Mail) error { x.out.note("mail", m.ID); return nil }
	defer func() { app.Mailer = was }()
	must(t, x.s.S.PutUser(x.ctx, &store.UserProfile{ID: clerk.ID, Name: "Clerk", Email: "clerk@example.com", Roles: clerk.Roles, Active: true}))
	publish(t, x.s, x.ctx, x.draft("kid", kidFlow))
	publish(t, x.s, x.ctx, x.draft("main", crashFlow+line("s", "a", "order", "pay", "fork", "open", "join", "sum", "each", "e")+
		line("fork", "month", "later", "join")+line("fork", "wait", "join")+line("remind", "note", "noted")+flowEnd))
	publish(t, x.s, x.ctx, x.draft("short", openKid))
	calm := func(late string) string {
		return fmt.Sprintf(reminded, late) + line("s", "a", "b", "e") + line(late, "chase", "e") + flowEnd
	}
	v1 := x.draft("moved", calm("late"))
	publish(t, x.s, x.ctx, v1)

	// a case from its start to its end
	id := x.opens("main")
	x.now = x.now.Add(25 * time.Hour)
	x.fires(id)
	x.does(id, "note", nil)
	x.does(id, "a", map[string]any{"amount": 1000})
	x.calls(id)
	x.calls(id) // turned down: somebody has to look at it
	inc := x.open(id)
	if len(inc) != 1 {
		t.Fatalf("%d incidents", len(inc))
	}
	x.until("retry", func() bool {
		i, err := x.s.S.GetIncident(x.ctx, inc[0].ID)
		must(t, err)
		return i.Status == store.IncidentOpen
	}, func(s *app.Service) error {
		return second(s.ResolveIncident(x.ctx, admin, inc[0].ID, "retry", "", map[string]any{"fixed": true}, "budget added"))
	})
	x.calls(id)
	x.does(subCases(x.robust, id)[0].ID, "kid", map[string]any{"checked": true})
	x.until("message", func() bool { return tokenAt(t, x.s, x.ctx, id, "wait") != nil }, func(s *app.Service) error {
		return second(s.Message(x.ctx, admin, id, "paid", "", map[string]any{"paid": true}))
	})
	x.now = x.now.Add(31 * 24 * time.Hour)
	x.fires(id)
	x.does(id, "later", nil)
	for i := range 3 {
		x.does(id, "each", map[string]any{fmt.Sprintf("vote%d", i): true})
	}

	// one that is given up while its sub-case is open
	gone := x.opens("short")
	x.until("cancel", func() bool { return x.reload(gone).Instance.Status == engine.Running }, func(s *app.Service) error {
		return second(s.Cancel(x.ctx, admin, gone, "not needed"))
	})

	// one that goes on in a later version of its flow
	moved := x.opens("moved")
	v2 := x.draft("moved", strings.ReplaceAll(calm("again"), `<userTask id="b" `, `<userTask id="b" name="Check" `))
	publish(t, x.s, x.ctx, v2)
	x.until("migrate", func() bool { return x.reload(moved).VersionID == v1 }, func(s *app.Service) error {
		res, err := s.Migrate(x.ctx, admin, app.MigrationRequest{From: v1, To: v2, CaseIDs: []string{moved}})
		if err == nil && res.Failed > 0 {
			err = errors.New(res.Cases[0].Error)
		}
		return err
	})
	x.does(moved, "a", nil)
	x.does(moved, "b", nil)

	// everybody outside is told
	waiting := func() int {
		ms, err := x.s.S.ListOutbox(x.ctx, "", "", 1000)
		must(t, err)
		return len(ms)
	}
	for range 5 {
		n := waiting()
		x.until("tell", func() bool { return waiting() == n }, func(s *app.Service) error { return second(s.RunOutbox(x.ctx, 1)) })
	}
	x.how = "" // one is like the other
	x.until("tell all", func() bool { return waiting() > 0 }, func(s *app.Service) error { return second(s.RunOutbox(x.ctx, 100)) })
	x.how = how

	var out []string
	for _, c := range []string{id, gone, moved} {
		out = append(out, x.look(c, "")...)
	}
	ns, err := x.s.S.ListNotifications(x.ctx, clerk.ID, 1000)
	must(t, err)
	kinds := map[string]int{}
	for _, n := range ns {
		kinds[n.Kind]++
	}
	out = append(out, fmt.Sprintf("notices %v", kinds))
	told, _ := x.out.told()
	return append(out, told...), x
}

// until has a new process do something, broken off one write later every time,
// as long as it is still to be done.
func (x *life) until(what string, todo func() bool, act func(s *app.Service) error) {
	x.Helper()
	at := 1
	if x.how == "" {
		at = 0
	}
	for tries := 0; todo(); tries++ {
		if tries > 300 {
			x.Fatalf("%s: still to be done after %d tries", what, tries)
		}
		where, err := x.process(at, act)
		switch {
		case where != "":
			x.cuts++
			at++
		case err != nil:
			x.Fatalf("%s, broken off at %d places before: %v", what, tries, err)
		}
		x.now = x.now.Add(3 * time.Minute) // what the dead one had taken is free again
	}
}

// process is a server that starts, does one thing and is gone.
func (x *life) process(at int, act func(s *app.Service) error) (string, error) {
	x.Helper()
	w := newWire(x.T, x.db.Host, x.how != "lost")
	defer w.close()
	u, q := *x.db, x.db.Query()
	q.Set("sslmode", "disable") // or there is nothing to read
	u.Host, u.RawQuery = w.l.Addr().String(), q.Encode()
	st, err := store.NewPostgres(x.ctx, u.String(), x.s.S.(*store.Postgres).Tenant)
	if err != nil {
		x.Fatal(err)
	}
	defer st.Close()
	s := app.New(st, x.out, []byte("x"))
	s.Broker = x.out
	s.Now, s.E.Now = x.s.Now, x.s.Now
	w.arm(at)
	err = act(s)
	return w.broke(), err
}

func (x *life) opens(key string) string {
	x.Helper()
	all := func() []*store.Case {
		cs, err := x.s.S.FindCases(x.ctx, store.CaseFilter{ProcessKey: key})
		must(x.T, err)
		return cs
	}
	x.until("start", func() bool { return len(all()) == 0 }, func(s *app.Service) error {
		return second(s.StartCase(x.ctx, clerk, app.StartInput{ProcessKey: key}))
	})
	return all()[0].ID
}

func (x *life) does(caseID, node string, data map[string]any) {
	x.Helper()
	ws, err := x.s.S.ListWork(x.ctx, store.WorkFilter{CaseID: caseID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	must(x.T, err)
	ws = slices.DeleteFunc(ws, func(w *store.Work) bool { return w.Node != node })
	if len(ws) == 0 {
		x.Fatalf("%s is not asked", node)
	}
	round := func(w *store.Work) string { return fmt.Sprint(w.Input["loopCounter"]) }
	w := slices.MinFunc(ws, func(a, b *store.Work) int { return strings.Compare(round(a), round(b)) })
	x.until(node, func() bool {
		now, err := x.s.S.GetWork(x.ctx, w.ID)
		must(x.T, err)
		return now.Status != store.WorkDone
	}, func(s *app.Service) error { return second(s.Complete(x.ctx, clerk, w.ID, maps.Clone(data))) })
}

func (x *life) fires(caseID string) {
	x.Helper()
	n := 0
	x.until("timer", func() bool {
		ts, err := x.s.S.ListTimers(x.ctx, caseID)
		must(x.T, err)
		n++
		due := slices.ContainsFunc(ts, func(tm *engine.Timer) bool { return !tm.DueAt.After(x.now) })
		if n == 1 && !due {
			x.Fatal("no timer is due")
		}
		return due
	}, func(s *app.Service) error { return second(s.RunTimers(x.ctx)) })
}

func (x *life) calls(caseID string) {
	x.Helper()
	js, err := x.s.S.ListJobs(x.ctx, caseID)
	must(x.T, err)
	if len(js) != 1 {
		x.Fatalf("%d calls to make", len(js))
	}
	x.until("call of "+js[0].Node, func() bool {
		j, err := x.s.S.GetJob(x.ctx, js[0].ID)
		if errors.Is(err, store.ErrNotFound) {
			return false
		}
		must(x.T, err)
		if j.Taken > 0 { // a call that takes its worker along three times is given up; here it is never the call
			j.Taken = 0
			must(x.T, x.s.S.PutJob(x.ctx, j))
		}
		return true
	}, func(s *app.Service) error { return second(s.RunJobs(x.ctx, "w", 1)) })
}

// look is a case and all that belongs to it, without the times, the ids and the
// numbers, which are others in every run.
func (x *life) look(id, in string) []string {
	x.Helper()
	c := x.reload(id)
	vars := maps.Clone(c.Instance.Vars)
	for _, k := range []string{"caseNumber", "number", "lastChild"} {
		delete(vars, k)
	}
	said, _ := json.Marshal(vars)
	out := []string{fmt.Sprintf("%s: %s at %q, %d steps, %d incidents, %s", c.ProcessKey, c.Instance.Status, c.Stage, c.Instance.Seq, c.Incidents, said)}
	evs, err := x.s.S.ListEvents(x.ctx, id, 0)
	must(x.T, err)
	for _, e := range evs {
		out = append(out, fmt.Sprintf("event %s %s %s %s", e.Type, e.Node, e.Token, e.By))
	}
	ws, err := x.s.S.ListWork(x.ctx, store.WorkFilter{CaseID: id})
	must(x.T, err)
	var work []string
	for _, w := range ws {
		work = append(work, fmt.Sprintf("work %s %s %s by %s", w.Node, w.TokenID, w.Status, w.CompletedBy))
	}
	slices.Sort(work)
	out = append(out, work...)
	au, err := x.s.S.ListAudit(x.ctx, id, 0)
	must(x.T, err)
	for _, a := range au {
		out = append(out, fmt.Sprintf("audit %s by %s", a.Action, a.Actor))
	}
	ts, err := x.s.S.ListTimers(x.ctx, id)
	must(x.T, err)
	js, err := x.s.S.ListJobs(x.ctx, id)
	must(x.T, err)
	subs, err := x.s.S.FindSubscriptions(x.ctx, "message", "paid")
	must(x.T, err)
	out = append(out, fmt.Sprintf("left: %d timers, %d calls, %d waits", len(ts), len(js), len(subs)))
	kids := subCases(x.robust, id)
	out = append(out, fmt.Sprintf("%d sub-cases", len(kids)))
	for _, k := range kids {
		out = append(out, x.look(k.ID, in+"  ")...)
	}
	for i := range out {
		out[i] = in + out[i]
	}
	return out
}

func TestBrokenOffAnywhere(t *testing.T) {
	needsUndo(t)
	want, _ := liveThrough(t, "")
	if !strings.HasPrefix(want[0], "main: completed") {
		t.Fatal(want[0])
	}
	for _, tc := range []struct {
		name, how string
		least     int // or the wire does not see the writes any more
	}{{"the process dies", "dies", 100}, {"the answer is lost", "lost", 20}} {
		t.Run(tc.name, func(t *testing.T) {
			got, x := liveThrough(t, tc.how)
			_, again := x.out.told()
			t.Logf("broken off at %d places; %d times something was said again under its own key", x.cuts, again)
			if x.cuts < tc.least {
				t.Errorf("only %d places", x.cuts)
			}
			for i := range max(len(got), len(want)) {
				a, b := "nothing", "nothing"
				if i < len(want) {
					a = want[i]
				}
				if i < len(got) {
					b = got[i]
				}
				if a != b {
					t.Fatalf("line %d\nundisturbed: %s\nbroken off:  %s\n\nall of it:\n%s", i, a, b, strings.Join(got, "\n"))
				}
			}
		})
	}
}
