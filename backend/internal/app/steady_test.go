package app_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A call that takes its worker along each time (an answer larger than the
// memory) is not made for ever: after three times somebody is told, and the
// other organisations have their worker back.
func TestCallThatKillsItsWorkerIsAnIncident(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" name="Ask" cm:url="http://erp.example" cm:retries="9"/><endEvent id="e"/>`+line("s", "ask", "e")+flowEnd))
	c := r.start("call")
	js, err := r.s.S.ListJobs(r.ctx, c.ID)
	if err != nil || len(js) != 1 {
		t.Fatal(js, err)
	}
	die := func() { // takes the job, and is never heard of again
		t.Helper()
		got, err := r.s.S.LeaseJobs(r.ctx, "gone", nil, r.now, 2*time.Minute, 1)
		if err != nil || len(got) != 1 {
			t.Fatalf("nobody can take the job: %v %v", got, err)
		}
		r.now = r.now.Add(3 * time.Minute)
	}
	for range 3 {
		die()
	}
	if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
		t.Fatal(err)
	}
	inc := r.open(c.ID)
	if r.call.calls.Load() != 0 || len(inc) != 1 || !strings.Contains(inc[0].Message, "stopped 3 times") {
		t.Fatalf("%d calls, incidents %+v", r.call.calls.Load(), inc)
	}
	// put right and asked again: under the key of before, for the other side may have done it
	must(t, second(r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", nil, "")))
	die()
	if _, err := r.s.RunJobs(r.ctx, "w", 10); err != nil {
		t.Fatal(err)
	}
	if x := r.reload(c.ID); x.Instance.Vars["key"] != js[0].ID || len(r.open(c.ID)) != 0 {
		t.Fatalf("one worker that went away is no reason to stop: %v", x.Instance.Vars)
	}
}

// meddle lets something happen between two reads of a service.
type meddle struct {
	store.Store
	incident func()
	failPut  error
}

func (m *meddle) GetIncident(ctx context.Context, id string) (*store.IncidentRec, error) {
	x, err := m.Store.GetIncident(ctx, id)
	if f := m.incident; f != nil {
		m.incident = nil
		f()
	}
	return x, err
}

func (m *meddle) PutIncident(ctx context.Context, i *store.IncidentRec) error {
	if m.failPut != nil && i.Status == store.IncidentResolved {
		return m.failPut
	}
	return m.Store.PutIncident(ctx, i)
}

// Two people settle the same incident: the second one read it while it was
// open still. What the first one did must not be done over.
func TestIncidentIsSettledOnce(t *testing.T) {
	r := newRobust(t)
	r.call.fail, r.call.err = 1, errors.New("503")
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example" cm:retries="1"/><userTask id="after" cm:role="clerk"/><endEvent id="e"/>`+line("s", "ask", "after", "e")+flowEnd))
	c := r.start("call")
	_, err := r.s.RunJobs(r.ctx, "w", 10)
	must(t, err)
	inc := r.open(c.ID)
	if len(inc) != 1 {
		t.Fatal("no incident", inc)
	}
	m := &meddle{Store: r.s.S}
	m.incident = func() {
		if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "move", "after", nil, "by hand"); err != nil {
			t.Fatal("the first one:", err)
		}
	}
	r.s.S = m
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", map[string]any{"late": true}, ""); !errors.Is(err, app.ErrConflict) {
		t.Fatal("settled twice:", err)
	}
	r.s.S = m.Store
	x, err := r.s.S.GetIncident(r.ctx, inc[0].ID)
	if err != nil || x.Resolution != "moved" || r.reload(c.ID).Instance.Vars["late"] != nil || tokenAt(t, r.s, r.ctx, c.ID, "after") == nil {
		t.Fatalf("%+v %v", x, err)
	}
}

// The incident cannot be written: then nothing of it has happened, and the
// operator is not told that it did.
func TestSettlingThatCannotBeWrittenIsSaid(t *testing.T) {
	r := newRobust(t)
	r.call.fail, r.call.err = 1, errors.New("503")
	publish(t, r.s, r.ctx, r.draft("call", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example" cm:retries="1"/><endEvent id="e"/>`+line("s", "ask", "e")+flowEnd))
	c := r.start("call")
	_, err := r.s.RunJobs(r.ctx, "w", 10)
	must(t, err)
	inc := r.open(c.ID)
	lost := errors.New("the disk is full")
	r.s.S = &meddle{Store: r.s.S, failPut: lost}
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", nil, ""); !errors.Is(err, lost) {
		t.Fatal("not said:", err)
	}
}

const byDay = robustHead + `<startEvent id="s"/><userTask id="answer" name="Answer" cm:role="clerk"/><boundaryEvent id="late" attachedToRef="answer"><timerEventDefinition><timeDate>${until}</timeDate></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><endEvent id="e"/>`

// The day a deadline is taken from is not filled in, or is no day. The step ran
// without a deadline and nobody knew.
func TestDeadlineNobodyKnowsIsSaid(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("day", byDay+line("s", "answer", "e")+line("late", "chase", "e")+flowEnd))
	c := r.start("day")
	inc := r.open(c.ID)
	if len(inc) != 1 || inc[0].Node != "late" || inc[0].NodeName != "Answer" || !strings.Contains(inc[0].Message, "until") || tokenAt(t, r.s, r.ctx, c.ID, "answer") == nil {
		t.Fatalf("%+v", inc)
	}
	for _, w := range r.s.CaseWaits(r.ctx, r.reload(c.ID)) {
		if w.Until != nil && w.Until.Year() > 2100 {
			t.Error("a day nobody set is shown", w)
		}
	}
	if _, err := r.s.ResolveIncident(r.ctx, admin, inc[0].ID, "retry", "", map[string]any{"until": "soon"}, ""); !errors.Is(err, app.ErrConflict) {
		t.Fatal("still no day:", err)
	}
	if len(r.open(c.ID)) != 1 {
		t.Fatal("settled without a day")
	}
	// the day is put right in the data of the case: nothing else is to be done
	if _, err := r.s.SetVars(r.ctx, admin, c.ID, map[string]any{"until": "2026-11-10"}, "from the letter"); err != nil {
		t.Fatal(err)
	}
	ts, err := r.s.S.ListTimers(r.ctx, c.ID)
	if err != nil || len(ts) != 1 || ts[0].Unset != "" || ts[0].Node != "late" || ts[0].DueAt.Year() != 2026 || len(r.open(c.ID)) != 0 || r.reload(c.ID).Incidents != 0 {
		t.Fatalf("%+v %v %v", ts, r.open(c.ID), err)
	}
	r.now = r.now.AddDate(0, 0, 9)
	if _, err := r.s.RunTimers(r.ctx); err != nil || tokenAt(t, r.s, r.ctx, c.ID, "chase") == nil {
		t.Fatal("the deadline did not come", err)
	}
}

// A reminder drawn to come three times came once, also over a restart: what is
// left of it is kept with the timer.
func TestReminderComesThreeTimes(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("remind", robustHead+`<startEvent id="s"/><userTask id="answer" cm:role="clerk"/><boundaryEvent id="again" attachedToRef="answer" cancelActivity="false"><timerEventDefinition><timeCycle>R3/P1D</timeCycle></timerEventDefinition></boundaryEvent><userTask id="call" cm:role="clerk"/><endEvent id="e"/>`+line("s", "answer", "e")+line("again", "call", "e")+flowEnd))
	c := r.start("remind")
	for day := 1; day <= 5; day++ {
		r.now = r.now.AddDate(0, 0, 1).Add(time.Second)
		if _, err := r.s.RunTimers(r.ctx); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, x := range r.reload(c.ID).Instance.Tokens {
			if x.Node == "call" {
				n++
			}
		}
		if n != min(day, 3) {
			t.Fatalf("day %d: %d calls", day, n)
		}
	}
	if ts, _ := r.s.S.ListTimers(r.ctx, c.ID); len(ts) != 0 {
		t.Error("a timer is left", ts[0])
	}
}

// broken is a store that cannot read some cases.
type broken struct {
	store.Store
	cases map[string]bool
}

func (b *broken) GetCase(ctx context.Context, id string) (*store.Case, error) {
	if b.cases[id] {
		return nil, errors.New("cannot be read")
	}
	return b.Store.GetCase(ctx, id)
}

// The hundred oldest deadlines cannot be handled: they were found again each
// time, and the deadline of everybody else never came.
func TestDeadlinesThatFailDoNotHoldUpTheOthers(t *testing.T) {
	w := wmSetup(t, store.Binding{SLA: "P1D", Route: &store.Routing{Mode: "user", User: "u1"}})
	b := &broken{Store: w.s.S, cases: map[string]bool{}}
	for range 100 {
		b.cases[w.start(t).CaseID] = true
	}
	*w.now = w.now.Add(time.Hour)
	x := w.start(t)
	*w.now = w.now.Add(72 * time.Hour)
	w.s.S = b
	for range 2 {
		if _, err := w.s.RunSLA(w.ctx); err != nil && !strings.Contains(err.Error(), "cannot be read") {
			t.Fatal(err)
		}
	}
	got, err := w.s.S.GetWork(w.ctx, x.ID)
	if err != nil || !got.DeadlineDone {
		t.Fatal("its deadline never came", err)
	}
	// they are tried again later, and then nothing of the trouble is left
	for id := range b.cases {
		delete(b.cases, id)
	}
	*w.now = w.now.Add(time.Hour)
	must(t, second(w.s.RunSLA(w.ctx)))
	late, err := w.s.S.ListWork(w.ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil || len(late) != 101 {
		t.Fatal(len(late), err)
	}
	for _, x := range late {
		if !x.DeadlineDone || x.LateTries != 0 || x.LateRest != nil {
			t.Fatalf("not made up for: %+v", x)
		}
	}
}

// mailServer answers a mail program with these lines, one for each thing it
// says, and then with nothing more. Without lines it says nothing at all.
func mailServer(t *testing.T, says ...string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				in, letter := bufio.NewReader(conn), false
				for _, x := range says {
					if _, err := io.WriteString(conn, x+"\r\n"); err != nil {
						return
					}
					for {
						line, err := in.ReadString('\n')
						if err != nil {
							return
						}
						if !letter || line == ".\r\n" {
							letter = strings.HasPrefix(line, "DATA")
							break
						}
					}
				}
				_, _ = io.Copy(io.Discard, in)
			}()
		}
	}()
	host, port, _ := net.SplitHostPort(l.Addr().String())
	t.Setenv("SMTP_HOST", host)
	t.Setenv("SMTP_PORT", port)
	t.Setenv("SMTP_USER", "")
}

// A mail server takes the call and says nothing. The worker waited for ever,
// and no other mail left.
func TestMailServerThatSaysNothing(t *testing.T) {
	defer app.SetMailPatience(300 * time.Millisecond)()
	letter := app.Mail{ID: "m1", To: "ann@example.test", Subject: "Hello", Body: "There is work", HTML: "<p>There is work</p>"}
	try := func() error {
		done := make(chan error, 1)
		go func() { done <- app.Mailer(letter) }()
		select {
		case err := <-done:
			return err
		case <-time.After(20 * time.Second):
			t.Fatal("still waiting")
			return nil
		}
	}
	mailServer(t)
	if try() == nil {
		t.Error("it left, they say")
	}
	mailServer(t, "220 here", "250 hello", "250 from", "250 to", "354 go on")
	if try() == nil {
		t.Error("nobody said that they have it")
	}
	// it has the mail, and only does not say good-bye
	mailServer(t, "220 here", "250 hello", "250 from", "250 to", "354 go on", "250 got it")
	if err := try(); err != nil {
		t.Error("it would be sent twice:", err)
	}
}

// The answer to "open a case" gets lost and the caller asks again: that made a
// second case for one request.
func TestCaseIsOpenedOnceForAKey(t *testing.T) {
	r := newRobust(t)
	one := robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/><endEvent id="e"/>` + line("s", "a", "e") + flowEnd
	publish(t, r.s, r.ctx, r.draft("ask", one))
	publish(t, r.s, r.ctx, r.draft("other", one))
	ask := app.StartInput{ProcessKey: "ask", Once: "order-17"}
	open := func(by app.Actor, in app.StartInput) *store.Case {
		t.Helper()
		c, err := r.s.StartCase(r.ctx, by, in)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := open(clerk, ask)
	if again := open(clerk, ask); again.ID != first.ID || again.Number != first.Number {
		t.Fatal("a second case:", again.Number)
	}
	other := clerk
	other.ID = "somebody-else"
	if c := open(other, ask); c.ID == first.ID {
		t.Fatal("the key of somebody else opens nothing of theirs")
	}
	if c := open(clerk, app.StartInput{ProcessKey: "ask", Once: "order-18"}); c.ID == first.ID {
		t.Fatal("another request")
	}
	if a, b := r.start("ask"), r.start("ask"); a.ID == b.ID {
		t.Fatal("without a key each one is new")
	}
	if _, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "other", Once: "order-17"}); !errors.Is(err, app.ErrConflict) {
		t.Fatal("one key for two things:", err)
	}
	r.now = r.now.AddDate(0, 0, 8)
	if c := open(clerk, ask); c.ID == first.ID {
		t.Fatal("a key is not kept for ever")
	}
}

// Two at the same moment, as when a page sends again by itself.
func TestTwoWithOneKeyAtOnce(t *testing.T) {
	r := newRobust(t)
	publish(t, r.s, r.ctx, r.draft("ask", robustHead+`<startEvent id="s"/><userTask id="a" cm:role="clerk"/><endEvent id="e"/>`+line("s", "a", "e")+flowEnd))
	got := make(chan string, 8)
	for range 8 {
		go func() {
			c, err := r.s.StartCase(r.ctx, clerk, app.StartInput{ProcessKey: "ask", Once: "k"})
			if err != nil {
				got <- err.Error()
				return
			}
			got <- c.ID
		}()
	}
	first := <-got
	for range 7 {
		if x := <-got; x != first {
			t.Error(x, first)
		}
	}
}

// Working hours are those on the wall, also on the day the clocks change.
func TestWorkingHoursOnTheDayTheClocksChange(t *testing.T) {
	if _, err := time.LoadLocation("Europe/Berlin"); err != nil {
		t.Skip(err)
	}
	w := wmSetup(t, store.Binding{SLA: "PT1H", Route: &store.Routing{Mode: "user", User: "u1"}})
	must(t, w.s.S.PutSettings(w.ctx, &store.Settings{Calendar: store.Calendar{Enabled: true, Days: []int{0, 1, 2, 3, 4, 5, 6}, Start: "09:00", End: "17:00", TZ: "Europe/Berlin"}}))
	*w.now = time.Date(2027, 3, 27, 20, 0, 0, 0, time.UTC) // the evening before
	if x := w.start(t); x.DueAt == nil || !x.DueAt.Equal(time.Date(2027, 3, 28, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("due %v, want ten o'clock there", x.DueAt)
	}
}

// A deadline of a month is the same day of the next month.
func TestDeadlineOfAMonth(t *testing.T) {
	w := wmSetup(t, store.Binding{SLA: "P1M", Route: &store.Routing{Mode: "user", User: "u1"}})
	*w.now = time.Date(2027, 1, 31, 9, 0, 0, 0, time.UTC)
	x := w.start(t)
	if x.DueAt == nil || x.DueAt.Format("01-02") != "02-28" {
		t.Fatalf("due %v", x.DueAt)
	}
}

// What was drawn and silently not carried out: a loop at a step, one of two
// steps with the same id, a deadline that hangs on nothing.
func TestWhatIsNotRunAsDrawnIsRefused(t *testing.T) {
	r := newRobust(t)
	good := robustHead + `<startEvent id="s"/><userTask id="a" name="Check" cm:role="clerk"/><endEvent id="e"/>` + line("s", "a", "e") + flowEnd
	for name, x := range map[string]struct{ old, new, node, why string }{
		"loop":     {`cm:role="clerk"/>`, `cm:role="clerk"><standardLoopCharacteristics/></userTask>`, "a", "loop"},
		"twice":    {`<endEvent id="e"/>`, `<endEvent id="e"/><userTask id="a" name="Pay" cm:role="clerk"/>`, "a", `the id "a"`},
		"lines":    {`<endEvent id="e"/>`, `<endEvent id="e"/><sequenceFlow id="lsa" sourceRef="s" targetRef="e"/>`, "s", `the id "lsa"`},
		"attached": {`<endEvent id="e"/>`, `<endEvent id="e"/><boundaryEvent id="late" attachedToRef="gone"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><sequenceFlow id="l9" sourceRef="late" targetRef="e"/>`, "late", `attached to "gone"`},
		"nothing":  {"", "", "", ""},
	} {
		id := r.draft("d-"+name, strings.Replace(good, x.old, x.new, 1)) // it can be kept as a draft
		ps, err := r.s.VersionProblems(r.ctx, designer, id)
		if err != nil {
			t.Fatal(name, err)
		}
		found := false
		for _, p := range ps {
			if p.Level == "error" {
				found = true
				if x.why == "" || p.Node != x.node || !strings.Contains(p.Args["why"], x.why) {
					t.Errorf("%s: %+v", name, p)
				}
			}
		}
		if found != (x.why != "") {
			t.Errorf("%s: %+v", name, ps)
		}
	}
}

// Last night's backup was read back: deadlines that passed meanwhile, mail that
// was waiting and calls all left at once. Now they wait until somebody looked.
func TestNothingLeavesAfterARestore(t *testing.T) {
	ready, old := app.MailReady, app.Mailer
	defer func() { app.MailReady, app.Mailer = ready, old }()
	sent := 0
	app.MailReady, app.Mailer = func() bool { return true }, func(app.Mail) error { sent++; return nil }
	r := newRobust(t)
	r.s.PlatformAdmins = []string{admin.ID}
	publish(t, r.s, r.ctx, r.draft("m", robustHead+`<startEvent id="s"/><serviceTask id="ask" cm:url="http://erp.example"/><userTask id="a" cm:role="clerk"/><boundaryEvent id="late" attachedToRef="a"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent><userTask id="chase" cm:role="clerk"/><endEvent id="e"/>`+line("s", "ask", "a", "e")+line("late", "chase", "e")+flowEnd))
	round := func() {
		t.Helper()
		_, err := r.s.RunJobs(r.ctx, "w", 10)
		must(t, err)
		must(t, second(r.s.RunTimers(r.ctx)))
		must(t, second(r.s.RunSLA(r.ctx)))
		must(t, second(r.s.RunOutbox(r.ctx, 10)))
	}
	late := r.start("m")
	round() // it stands at a, its deadline runs
	calling := r.start("m")
	must(t, r.s.S.PutOutbox(r.ctx, &store.OutboxMsg{ID: "m1", Kind: "email", To: "ann@example.test", Subject: "Hello", Body: "There is work", Status: "pending", NextRunAt: r.now}))
	r.now = r.now.AddDate(0, 0, 2)
	calls := r.call.calls.Load()

	must(t, r.s.HoldAll(r.ctx, true, "restored the backup of last night"))
	round()
	if r.call.calls.Load() != calls || sent != 0 || tokenAt(t, r.s, r.ctx, late.ID, "a") == nil || tokenAt(t, r.s, r.ctx, calling.ID, "ask") == nil {
		t.Fatal("something left:", r.call.calls.Load()-calls, "calls,", sent, "mails")
	}
	if p, err := r.s.SystemPage(r.ctx, admin); err != nil || p.Hold == nil || !p.Hold.Mine || p.Hold.Why == "" {
		t.Fatalf("the administrator is not told: %+v %v", p, err)
	}
	if err := r.s.HoldSystem(r.ctx, clerk, false, "let me"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("anybody lets it run:", err)
	}
	if err := r.s.HoldSystem(r.ctx, admin, false, " "); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("without a word:", err)
	}
	must(t, r.s.HoldSystem(r.ctx, admin, false, "nothing is lost"))
	round()
	if r.call.calls.Load() == calls || sent != 1 || tokenAt(t, r.s, r.ctx, late.ID, "chase") == nil || tokenAt(t, r.s, r.ctx, calling.ID, "a") == nil {
		t.Fatal("it does not go on:", r.call.calls.Load()-calls, "calls,", sent, "mails")
	}
}

// ahead is a database whose clock differs from that of this computer.
type ahead struct {
	store.Store
	by time.Duration
}

func (a *ahead) DatabaseTime(context.Context) (time.Time, error) { return time.Now().Add(a.by), nil }

// Two servers whose clocks are minutes apart: each took the calls the other was
// still making. Both go by the clock of the database.
func TestServersGoByOneClock(t *testing.T) {
	s := app.New(&ahead{newStore(t), 10 * time.Minute}, nil, []byte("x"))
	look := s.FollowClock(context.Background())
	near := func(want time.Duration) {
		t.Helper()
		for _, now := range []time.Time{s.Now(), s.E.Now()} {
			if d := time.Until(now) - want; d.Abs() > 30*time.Second {
				t.Errorf("off by %s, want %s", time.Until(now), want)
			}
		}
	}
	near(10 * time.Minute)
	s.S.(*ahead).by = 0 // somebody set the clock right
	look(context.Background())
	near(0)
	if db, ok := s.S.(*ahead).Store.(store.Clock); ok {
		if at, err := db.DatabaseTime(context.Background()); err != nil || time.Since(at).Abs() > time.Hour {
			t.Error(at, err)
		}
	}
}

// A drawing was published before the reader became stricter: a step names a line
// that is not there. Every case on it stood still, also those far from that step.
func TestPublishedDrawingStaysReadable(t *testing.T) {
	r := newRobust(t)
	good := robustHead + `<startEvent id="s"/><userTask id="a" cm:role="clerk"/><exclusiveGateway id="g" default="lge"/><userTask id="b" cm:role="clerk"/><endEvent id="e"/>` +
		line("s", "a", "g", "e") + arrow("yes", "g", "b", "go == true") + line("b", "e") + flowEnd
	bad := strings.Replace(strings.Replace(good, line("b", "e"), "", 1), `<userTask id="b" cm:role="clerk"/>`, `<userTask id="b" cm:role="clerk"><outgoing>gone</outgoing></userTask>`, 1)
	id := r.draft("old", good)
	publish(t, r.s, r.ctx, id)
	if l, err := r.s.DrawingProblems(r.ctx); err != nil || slices.ContainsFunc(l, func(x string) bool { return strings.Contains(x, "of old,") }) {
		t.Fatal(l, err)
	}
	v, err := r.s.S.GetVersion(r.ctx, id)
	must(t, err)
	v.BPMN, v.Checksum = bad, "once"
	must(t, r.s.S.PutVersion(r.ctx, v))          // as it was let through once
	other := app.New(r.s.S, r.call, []byte("x")) // a server that starts now
	other.Now, other.E.Now = r.s.Now, r.s.Now
	if l, err := other.DrawingProblems(r.ctx); err != nil || !slices.ContainsFunc(l, func(x string) bool { return strings.Contains(x, "of old,") && strings.Contains(x, "outgoing") }) {
		t.Fatal("nobody is told:", l, err)
	}
	r.s = other
	do := func(c *store.Case, node string, data map[string]any) {
		t.Helper()
		ws, err := r.s.S.ListWork(r.ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
		if err != nil || len(ws) != 1 || ws[0].Node != node {
			t.Fatal(ws, err)
		}
		if _, err := r.s.Complete(r.ctx, clerk, ws[0].ID, data); err != nil {
			t.Fatal(err)
		}
	}
	one := r.start("old")
	do(one, "a", map[string]any{"go": false})
	if r.reload(one.ID).Status != "completed" {
		t.Error("the case that never comes to that step does not run")
	}
	two := r.start("old")
	do(two, "a", map[string]any{"go": true})
	do(two, "b", nil)
	if inc := r.open(two.ID); len(inc) != 1 || !strings.Contains(inc[0].Message, "not in the drawing") {
		t.Error("the case at that step ends without a word", inc)
	}
	if _, _, err := app.ValidateBPMN(bad); err == nil {
		t.Error("it can be published again")
	}
}
