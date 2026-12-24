package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/jackc/pgx/v5"
)

// The size of the proof.
const (
	proofCases  = 100_000
	proofEvents = 1_000_000
	proofPeople = 500 // 0-299 staff of alpha, 300-449 of beta, 450-499 see alpha's cases of their own organisation
	proofOrgs   = 50
)

// three steps, one after the other
const proofPermit = robustHead + `<startEvent id="s"/><userTask id="fill" name="Fill in" cm:role="clerk"/><userTask id="check" name="Check" cm:role="clerk"/><userTask id="approve" name="Approve" cm:role="clerk"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="fill"/><sequenceFlow id="2" sourceRef="fill" targetRef="check"/><sequenceFlow id="3" sourceRef="check" targetRef="approve"/><sequenceFlow id="4" sourceRef="approve" targetRef="e"/>` + flowEnd

// a step with a reminder that leaves it where it is, then a call of another system
const proofOrder = robustHead + `<startEvent id="s"/><userTask id="fill" name="Fill in" cm:role="clerk"/><boundaryEvent id="late" attachedToRef="fill" cancelActivity="false"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>
<userTask id="chase" name="Chase" cm:role="clerk"/><serviceTask id="send" cm:url="http://erp.example"/><endEvent id="e"/>
<sequenceFlow id="1" sourceRef="s" targetRef="fill"/><sequenceFlow id="2" sourceRef="fill" targetRef="send"/><sequenceFlow id="3" sourceRef="send" targetRef="e"/>
<sequenceFlow id="4" sourceRef="late" targetRef="chase"/><sequenceFlow id="5" sourceRef="chase" targetRef="e"/>` + flowEnd

// tally is the other system: it counts how often it was called for the same thing.
type tally struct {
	mu    sync.Mutex
	calls map[string]int
}

func (c *tally) Service(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls[app.IdempotencyKey(ctx)]++
	return map[string]any{"remoteId": "R-1"}, nil
}

func (c *tally) Rule(ctx context.Context, n *bpmn.Node, v map[string]any) (map[string]any, error) {
	return c.Service(ctx, n, v)
}

type proof struct {
	*testing.T
	ctx      context.Context
	tenant   string
	admin    *pgx.Conn // sees everything: what the figures are compared with
	s, other *app.Service
	call     *tally
	skip     atomic.Int64 // how far the clock was put forward
	until    time.Time    // nothing more is read after this
}

// TestProofOfLoad measures the service with an amount of data an organisation
// has after two years. It runs on the build server only (deploy/qa/PROOF). The
// figures are printed for whoever reads the log and no figure fails the test;
// a wrong answer does.
func TestProofOfLoad(t *testing.T) {
	base := os.Getenv("CM_TEST_DATABASE_URL")
	if os.Getenv("CM_PROOF") != "1" || base == "" {
		t.Skip("runs with CM_PROOF=1 and CM_TEST_DATABASE_URL")
	}
	began := time.Now()
	p := &proof{T: t, ctx: context.Background(), tenant: "t-" + id.New(), call: &tally{calls: map[string]int{}}}
	url := p.database(base)
	p.admin = p.connect(url)
	open := func() store.Store { // a process of the service has connections of its own
		pg, err := store.NewPostgres(p.ctx, url+"&pool_max_conns=40", p.tenant)
		must(t, err)
		t.Cleanup(pg.Close)
		must(t, pg.Migrate(p.ctx, migrations.All()...))
		return pg
	}
	one, two := open(), open()
	p.fill(one)
	p.s, p.other = p.service(one), p.service(two)
	fmt.Printf("PROOF filled in %.0f s, %d processors, database of %s\n", time.Since(began).Seconds(), runtime.NumCPU(), p.text(`SELECT pg_size_pretty(pg_database_size(current_database()))`))
	fmt.Printf("PROOF %-46s %5s %9s %9s %9s %8s\n", "name", "n", "p50 ms", "p95 ms", "max ms", "MB/call")
	p.until = time.Now().Add(100 * time.Second)
	p.reading()
	p.plans(url)
	opened, left := p.pressing(50, 30*time.Second)
	p.twoServices(opened, left)
	p.measure("late work: a round of the scheduler", 3, 15*time.Second, func(int) error { return second(p.s.RunSLA(p.ctx)) })
	fmt.Printf("PROOF whole %.0f s\n", time.Since(began).Seconds())
}

// database makes a database of its own and gives its address, ending in ?… .
func (p *proof) database(base string) string {
	p.Helper()
	admin := p.connect(base)
	db := fmt.Sprintf("cm_proof_%d", time.Now().UnixNano())
	_, err := admin.Exec(p.ctx, "CREATE DATABASE "+db)
	must(p.T, err)
	p.Cleanup(func() {
		if c, err := pgx.Connect(p.ctx, base); err == nil {
			_, _ = c.Exec(p.ctx, "DROP DATABASE "+db+" WITH (FORCE)")
			c.Close(p.ctx)
		}
	})
	addr, query, _ := strings.Cut(base, "?")
	return addr[:strings.LastIndex(addr, "/")+1] + db + "?" + query
}

func (p *proof) connect(url string) *pgx.Conn {
	p.Helper()
	c, err := pgx.Connect(p.ctx, url)
	must(p.T, err)
	p.Cleanup(func() { c.Close(p.ctx) })
	return c
}

func (p *proof) service(st store.Store) *app.Service {
	s := app.New(st, p.call, []byte("x"))
	s.Now = func() time.Time { return time.Now().Add(time.Duration(p.skip.Load())) }
	s.E.Now = s.Now
	return s
}

func (p *proof) count(sql string, args ...any) int {
	p.Helper()
	var n int
	if err := p.admin.QueryRow(p.ctx, sql, args...).Scan(&n); err != nil {
		p.Fatalf("%v: %s", err, sql)
	}
	return n
}

func (p *proof) text(sql string, args ...any) (s string) {
	p.Helper()
	if err := p.admin.QueryRow(p.ctx, sql, args...).Scan(&s); err != nil {
		p.Fatalf("%v: %s", err, sql)
	}
	return s
}

func personID(i int) string { return fmt.Sprintf("p%03d", i) }

// person is somebody signed in, and inside the app they work in.
func (p *proof) person(ctx context.Context, i int) (app.Actor, context.Context) {
	p.Helper()
	role, key := "a-staff", "alpha"
	switch {
	case i >= 450:
		role = "a-local"
	case i >= 300:
		role, key = "b-staff", "beta"
	}
	by := p.s.ExpandActor(ctx, app.Actor{ID: personID(i), Roles: []string{role}})
	in, err := p.s.EnterApp(ctx, by, key, false)
	if err != nil {
		p.Fatalf("%s enters %s: %v", by.ID, key, err)
	}
	return by, in
}

// ---- filling

// fill makes the case types, the apps and the people, lets the service do one
// case of every sort, and copies those in the database.
func (p *proof) fill(st store.Store) {
	t, ctx := p.T, p.ctx
	maker := p.service(st)
	parts := map[string]store.AppPart{}
	for key, flow := range map[string]string{"permit": proofPermit, "order": proofOrder} {
		must(t, second(maker.CreateProcess(ctx, designer, store.ProcessDef{Key: key, Name: key})))
		v, _, err := maker.CreateDraft(ctx, designer, key, flow, "", 0)
		must(t, err)
		must(t, second(maker.PutModel(ctx, designer, v.ID, &store.CaseModel{Data: []store.DataField{{Key: "amount", Label: "Amount", Type: "number"},
			{Key: "region", Label: "Region", Type: "text"}, {Key: "about", Label: "About", Type: "text"}}})))
		if key == "permit" {
			must(t, maker.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "fill", SLA: "P10D"}, {NodeID: "check", SLA: "P10D"}, {NodeID: "approve", SLA: "P10D"}}))
		}
		publish(t, maker, ctx, v.ID)
		parts[key] = store.AppPart{Process: key, VersionID: v.ID, VersionNo: v.No, Rules: []store.AppPartRule{{Role: "clerk", Create: true, See: "all"}, {Role: "local", See: "org"}}}
	}
	for i := range proofOrgs {
		code := fmt.Sprintf("o%02d", i)
		must(t, st.PutOrg(ctx, &store.Organization{Code: code, Name: "Office " + code, Active: true}))
	}
	for i := range proofPeople {
		role := "a-staff"
		if i >= 450 {
			role = "a-local"
		} else if i >= 300 {
			role = "b-staff"
		}
		must(t, st.PutUser(ctx, &store.UserProfile{ID: personID(i), Name: "Person " + personID(i), Roles: []string{role}, Organization: fmt.Sprintf("o%02d", i%proofOrgs), Active: true}))
	}
	word := func(s string) store.Text { return store.Text{Th: s, En: s} }
	running := list("number title status createdAt")
	running.ID, running.Name, running.Kind, running.Filters = "l1", "Running", app.KindCases, rule("status", "eq", "running")
	for key, who := range map[string][]string{"alpha": {"a-staff", "a-local"}, "beta": {"b-staff"}} {
		c := store.AppContent{Name: word(key), Roles: []store.AppRole{{Key: "clerk", Name: word("Clerk"), Roles: who[:1]}, {Key: "local", Name: word("Local"), Roles: who[1:]}},
			Lists: []store.WorkView{running}, Menu: []store.AppMenu{{Key: "w", Label: word("Work"), Kind: "work"}, {Key: "l", Label: word("Running"), Kind: "list", Ref: "l1", Count: "own"}}}
		for _, k := range []string{"permit", "order"} {
			x := parts[k]
			x.Prefix = strings.ToUpper(key[:1] + k[:1])
			c.Parts = append(c.Parts, x)
		}
		must(t, st.PutApp(ctx, &store.App{Key: key, Status: "live", Live: 1, Last: 1, Draft: c, Access: store.AppAccess{Roles: who}}))
		must(t, st.PutAppRelease(ctx, &store.AppRelease{App: key, No: 1, Status: "live", Content: c}))
	}
	p.s = p.service(st) // it has not looked at the apps yet

	for _, sql := range []string{
		`CREATE UNLOGGED TABLE proof_case (i int, cid text, no text, app text, done boolean, at timestamptz, up timestamptz, person text, org text, amount int, region text, title text)`,
		`CREATE UNLOGGED TABLE proof_tpl (app text, done boolean, case_id text)`,
		`DROP INDEX cm_search_body`, // made again below: one by one takes minutes
	} {
		_, err := p.admin.Exec(ctx, sql)
		must(t, err)
	}
	about := strings.Repeat("what was asked for and why it is needed ", 8)
	for _, i := range []int{0, 300} {
		by, in := p.person(ctx, i)
		for _, steps := range []int{2, 3} { // of three: one still runs
			c, err := p.s.StartCase(in, by, app.StartInput{ProcessKey: "permit", Title: "Request", Vars: map[string]any{"amount": 1.0, "region": "r0", "about": about}})
			must(t, err)
			for range steps {
				ws, err := st.ListWork(ctx, store.WorkFilter{CaseID: c.ID, Status: []store.WorkStatus{store.WorkOpen}})
				must(t, err)
				if len(ws) != 1 {
					t.Fatalf("%d open pieces of work", len(ws))
				}
				must(t, second(p.s.Complete(in, by, ws[0].ID, nil)))
			}
			c, err = st.GetCase(ctx, c.ID)
			must(t, err)
			if (c.Status == "completed") != (steps == 3) {
				t.Fatalf("after %d steps the case is %s", steps, c.Status)
			}
			_, err = p.admin.Exec(ctx, `INSERT INTO proof_tpl VALUES($1,$2,$3)`, c.App, steps == 3, c.ID)
			must(t, err)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, err := p.admin.Exec(ctx, `INSERT INTO proof_case
		SELECT i, 'c'||substr(md5('case'||i),1,23), 'L'||lpad(i::text,6,'0'), CASE WHEN i%5<3 THEN 'alpha' ELSE 'beta' END, (i/7)%10<>0,
		  $1::timestamptz - i*interval '10 minutes', LEAST($1::timestamptz, $1::timestamptz - i*interval '10 minutes' + (1+i%20)*interval '1 day'),
		  'p'||lpad((CASE WHEN i%5<3 THEN i%300 ELSE 300+i%150 END)::text,3,'0'), 'o'||lpad(((i/3)%50)::text,2,'0'), (i*37)%100000, 'r'||(i%8), 'Request '||i||' for r'||(i%8)
		FROM generate_series(1,$2::int) i`, now, proofCases)
	must(t, err)
	_, err = p.admin.Exec(ctx, `ANALYZE proof_case`)
	must(t, err)

	const like = ` FROM proof_case n JOIN proof_tpl t ON t.app=n.app AND t.done=n.done `
	works := []string{
		`INSERT INTO cm_work(tenant_id,id,case_id,role,assignee,status,due_at,created_at,sla_open,data)
		SELECT x.tenant_id, x.wid, x.cid, x.role, x.who, x.st, x.due, x.born, x.st<>'done' AND x.due>$2::timestamptz,
		  (x.data-'assignee') || jsonb_build_object('id',x.wid,'instanceId',x.cid,'caseId',x.cid,'caseNumber',x.no,'caseTitle',x.title,'status',x.st,'createdAt',x.born,'dueAt',x.due,'deadlineDone',x.due<=$2::timestamptz)
		  || CASE WHEN x.who IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('assignee',x.who) END
		  || CASE WHEN x.st='done' THEN jsonb_build_object('completedBy',x.who,'completedAt',x.born) ELSE '{}'::jsonb END
		FROM (SELECT w.tenant_id, w.role, w.data, n.cid, n.no, n.title, 'w'||substr(md5('work'||n.i||'-'||w.ord),1,23) AS wid,
		    CASE WHEN w.status='done' THEN 'done' WHEN (n.i/70)%2=0 THEN 'open' ELSE 'claimed' END AS st,
		    CASE WHEN w.status<>'done' AND (n.i/70)%2=0 THEN NULL
		      ELSE 'p'||lpad((CASE WHEN n.app='alpha' THEN (n.i+w.ord*7)%300 ELSE 300+(n.i+w.ord*7)%150 END)::text,3,'0') END AS who,
		    LEAST($2::timestamptz, n.at+w.ord*interval '1 day') AS born, n.at+(w.ord+30)*interval '1 day' AS due` + like + `
		    JOIN (SELECT *, row_number() OVER (PARTITION BY case_id ORDER BY created_at,id)::int AS ord FROM cm_work WHERE tenant_id=$1) w ON w.case_id=t.case_id) x`,
		`INSERT INTO cm_notification(tenant_id,id,usr,at,data)
		SELECT w.tenant_id, 'n'||substr(md5(w.id||g),1,23), 'p'||lpad((CASE WHEN w.role LIKE 'a:alpha:%' THEN g*15 ELSE 300+g*7 END)::text,3,'0'), LEAST(w.created_at,$2::timestamptz),
		  jsonb_build_object('kind','queue','title',w.data->>'caseNumber','link','/a/'||split_part(w.role,':',2)||'/work/'||w.id)
		FROM cm_work w, generate_series(0,19) g WHERE w.tenant_id=$1 AND w.status='open'`,
		`INSERT INTO cm_timer(tenant_id,id,instance_id,token_id,due_at,data)
		SELECT $1, 't'||substr(md5('timer'||cid),1,23), cid, 'none', $2::timestamptz+interval '1 year', jsonb_build_object('instanceId',cid,'tokenId','none','node','none') FROM proof_case WHERE NOT done`,
	}
	cases := []string{
		`INSERT INTO cm_case(tenant_id,id,number,process_key,version_id,status,created_at,revision,data)
		SELECT c.tenant_id, n.cid, n.no, c.process_key, c.version_id, c.status, n.at, c.revision,
		  c.data || jsonb_build_object('id',n.cid,'number',n.no,'title',n.title,'createdAt',n.at,'updatedAt',LEAST(n.up,$2::timestamptz),'createdBy',n.person,'organization',n.org,
		    'instance',(c.data->'instance') || jsonb_build_object('id',n.cid,'vars',(c.data->'instance'->'vars') || jsonb_build_object('caseNumber',n.no,'initiator',n.person,'amount',n.amount,'region',n.region)))` + like + `
		  JOIN cm_case c ON c.tenant_id=$1 AND c.id=t.case_id`,
		`INSERT INTO cm_search(tenant_id,case_id,process_key,status,created_at,updated_at,revision,body)
		SELECT c.tenant_id, n.cid, c.process_key, c.status, n.at, LEAST(n.up,$2::timestamptz), c.revision, n.no||E'\n'||n.title||E'\n'||n.region||E'\n'||n.amount||E'\n'||(c.data->'instance'->'vars'->>'about')` + like + `
		  JOIN cm_case c ON c.tenant_id=$1 AND c.id=t.case_id`,
	}
	events := []string{
		`INSERT INTO cm_event(tenant_id,case_id,at,type,node,data)
		SELECT e.tenant_id, n.cid, LEAST($2::timestamptz, n.at+e.ord*interval '1 hour'), e.type, e.node, e.data || jsonb_build_object('caseId',n.cid,'at',LEAST($2::timestamptz, n.at+e.ord*interval '1 hour'))` + like + `
		  JOIN (SELECT *, row_number() OVER (PARTITION BY case_id ORDER BY seq)::int AS ord FROM cm_event WHERE tenant_id=$1) e ON e.case_id=t.case_id`,
		`INSERT INTO cm_event(tenant_id,case_id,at,type,data)
		SELECT $1, n.cid, LEAST($2::timestamptz, n.at+g*interval '1 day'), 'note', jsonb_build_object('caseId',n.cid,'at',LEAST($2::timestamptz, n.at+g*interval '1 day'),'type','note')
		FROM proof_case n, generate_series(1,10) g LIMIT greatest(0, ` + fmt.Sprint(proofEvents) + ` - (SELECT count(*) FROM cm_event WHERE tenant_id=$1))`,
		`INSERT INTO cm_audit(tenant_id,at,ref,data)
		SELECT a.tenant_id, LEAST($2::timestamptz, n.at+a.ord*interval '1 hour'), n.cid, a.data || jsonb_build_object('at',LEAST($2::timestamptz, n.at+a.ord*interval '1 hour'),'ref',n.cid)` + like + `
		  JOIN (SELECT *, row_number() OVER (PARTITION BY ref ORDER BY seq)::int AS ord FROM cm_audit WHERE tenant_id=$1) a ON a.ref=t.case_id AND a.ord<=2`,
	}
	url := p.admin.Config().ConnString()
	errs := make(chan error, 3)
	for _, job := range [][]string{cases, works, events} {
		go func() {
			c, err := pgx.Connect(ctx, url)
			if err != nil {
				errs <- err
				return
			}
			defer c.Close(ctx)
			for _, sql := range job {
				if _, err := c.Exec(ctx, sql, p.tenant, now); err != nil {
					errs <- fmt.Errorf("%w: %.120s", err, sql)
					return
				}
			}
			errs <- nil
		}()
	}
	for range 3 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	// two other organisations with the same case types, and with cases that even
	// have the same ids: a tenth each
	for k := range 2 {
		where := fmt.Sprintf("IN (SELECT cid FROM proof_case WHERE i%%10=%d)", k)
		for _, x := range [][2]string{{"cm_process", "true"}, {"cm_version", "true"}, {"cm_binding", "true"}, {"cm_doc", "true"},
			{"cm_case", "id " + where}, {"cm_work", "case_id " + where}, {"cm_event", "case_id " + where}} {
			cols := p.text(`SELECT string_agg(quote_ident(column_name),',') FROM information_schema.columns
				WHERE table_schema=current_schema() AND table_name=$1 AND column_name<>'tenant_id' AND is_generated='NEVER'`, x[0])
			_, err := p.admin.Exec(ctx, `INSERT INTO `+x[0]+`(tenant_id,`+cols+`) SELECT $1,`+cols+` FROM `+x[0]+` WHERE tenant_id=$2 AND `+x[1], p.neighbour(k), p.tenant)
			must(t, err)
		}
	}
	for _, sql := range []string{`SET maintenance_work_mem='256MB'`, `CREATE INDEX cm_search_body ON cm_search USING gin (body gin_trgm_ops)`, `ANALYZE`} {
		_, err := p.admin.Exec(ctx, sql)
		must(t, err)
	}
	for _, x := range []string{"cm_case", "cm_work", "cm_event", "cm_notification", "cm_search"} {
		fmt.Printf("PROOF %d rows in %s\n", p.count(`SELECT count(*) FROM `+x), x)
	}
}

func (p *proof) neighbour(k int) string { return fmt.Sprintf("%s-%d", p.tenant, k) }

// ---- measuring

// measure does something up to n times, for at most so long, and prints how
// long it took and how much memory one time asked for.
func (p *proof) measure(name string, n int, most time.Duration, fn func(i int) error) {
	p.Helper()
	var took []time.Duration
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	stop := time.Now().Add(most)
	for i := range n {
		began := time.Now()
		if err := fn(i); err != nil {
			p.Errorf("%s: %v", name, err)
			fmt.Printf("PROOF %-46s wrong: %v\n", name, err)
			return
		}
		took = append(took, time.Since(began))
		if time.Now().After(stop) {
			break
		}
	}
	runtime.ReadMemStats(&after)
	row(name, took, fmt.Sprintf("%.1f", float64(after.TotalAlloc-before.TotalAlloc)/float64(len(took))/(1<<20)))
}

// read is measure for what only reads; when time is up it is left out.
func (p *proof) read(name string, n int, fn func(i int) error) {
	p.Helper()
	if time.Now().After(p.until) {
		fmt.Printf("PROOF %-46s left out: no time\n", name)
		return
	}
	p.measure(name, n, 8*time.Second, fn)
}

func row(name string, took []time.Duration, more string) {
	if len(took) == 0 {
		fmt.Printf("PROOF %-46s     0\n", name)
		return
	}
	slices.Sort(took)
	ms := func(q float64) float64 {
		return float64(took[int(q*float64(len(took)-1)+0.5)].Microseconds()) / 1000
	}
	fmt.Printf("PROOF %-46s %5d %9.1f %9.1f %9.1f %8s\n", name, len(took), ms(.5), ms(.95), ms(1), more)
}

func same(what string, got, want int) error {
	if got != want {
		return fmt.Errorf("%s: %d, the database says %d", what, got, want)
	}
	return nil
}

func number(v any) float64 {
	switch x := v.(type) {
	case int:
		return float64(x)
	case float64:
		return x
	}
	return -1
}

func (p *proof) reading() {
	ctx, s := p.ctx, p.s
	type who struct {
		by app.Actor
		in context.Context
	}
	var staff, local []who
	for i := range 20 {
		by, in := p.person(ctx, i*13%300)
		staff = append(staff, who{by, in})
		by, in = p.person(ctx, 450+i)
		local = append(local, who{by, in})
	}
	const waiting = `SELECT count(*) FROM cm_work WHERE tenant_id=$1 AND status IN ('open','claimed') AND data->>'app'='alpha' AND (assignee=$2 OR assignee IS NULL AND role='a:alpha:clerk')`
	const alpha = `SELECT count(*) FROM cm_case WHERE tenant_id=$1 AND data->>'app'='alpha'`
	inAlpha := p.count(alpha, p.tenant)
	runs := p.count(alpha+` AND status='running'`, p.tenant)
	wants := map[string]int{}
	for _, x := range staff {
		wants[x.by.ID] = p.count(waiting, p.tenant, x.by.ID)
	}

	p.read("my work, first page", 20, func(i int) error {
		x := staff[i%20]
		w, err := s.WorkList(x.in, x.by, app.WorkAsk{})
		if err != nil {
			return err
		}
		return same("work of "+x.by.ID, w.Total, wants[x.by.ID])
	})
	p.read("my work, sorted, page 5 of 50 rows", 10, func(i int) error {
		x := staff[i%20]
		w, err := s.WorkList(x.in, x.by, app.WorkAsk{SortBy: "due", SortDesc: true, Page: 5, Size: 50})
		if err != nil {
			return err
		}
		return same("work of "+x.by.ID, w.Total, wants[x.by.ID])
	})

	columns := list("number title status createdAt data.amount data.region")
	cases := func(name string, n int, from []who, want func(x who) int, ask func(a *app.ListAsk)) {
		p.read(name, n, func(i int) error {
			x := from[i%len(from)]
			in := app.ListAsk{WorkView: columns}
			ask(&in)
			a, err := s.CaseTable(x.in, x.by, in)
			if err != nil {
				return err
			}
			if a.Note != "" {
				return fmt.Errorf("not complete: %s", a.Note)
			}
			if !in.Only && len(a.Rows) == 0 {
				return errors.New("no rows on the page")
			}
			return same("cases for "+x.by.ID, a.Total, want(x))
		})
	}
	all := func(who) int { return inAlpha }
	cases("list of cases, page 1", 6, staff, all, func(a *app.ListAsk) {})
	cases("list of cases, page 500", 4, staff, all, func(a *app.ListAsk) { a.Page = 500 })
	dear := p.count(alpha+` AND (data->'instance'->'vars'->>'amount')::numeric>90000`, p.tenant)
	cases("list of cases, amount over .., sorted by it", 4, staff, func(who) int { return dear }, func(a *app.ListAsk) {
		a.More, a.SortBy, a.SortDesc = rule("data.amount", "gt", "90000"), "data.amount", true
	})
	cases("list of cases, only the running ones", 4, staff, func(who) int { return runs }, func(a *app.ListAsk) { a.More = rule("status", "eq", "running") })
	ofOrg := map[string]int{}
	for i, x := range local {
		ofOrg[x.by.ID] = p.count(alpha+` AND data->>'organization'=$2`, p.tenant, fmt.Sprintf("o%02d", (450+i)%proofOrgs))
	}
	cases("list of cases of one's organisation", 4, local, func(x who) int { return ofOrg[x.by.ID] }, func(a *app.ListAsk) {})
	p.read("numbers in the menu of the app", 6, func(i int) error { // another person every time: they are kept for 30 s
		x := staff[i]
		m, err := s.MenuCounts(x.in, x.by, 0)
		if err != nil {
			return err
		}
		return errors.Join(same("work", m["w"], wants[x.by.ID]), same("running", m["l"], runs))
	})

	p.read("search: the number of one case", 6, func(i int) error {
		x, no := staff[i], fmt.Sprintf("L%06d", 4240+i*5) // all of alpha
		got, err := s.Search(x.in, x.by, app.SearchInput{Q: no})
		if err != nil {
			return err
		}
		if len(got) != 1 || got[0].Number != no {
			return fmt.Errorf("%s: %d found", no, len(got))
		}
		return nil
	})
	p.read("search: a word in every case", 4, func(i int) error {
		got, err := s.Search(staff[i].in, staff[i].by, app.SearchInput{Q: "request"})
		if err != nil {
			return err
		}
		if i == 0 { // the 200 best of both apps are looked at, then whether the person may see them: fewer than a page is a known fault
			fmt.Printf("PROOF   a word in every case finds %d cases for somebody who sees %d (a page has 50)\n", len(got), inAlpha)
		}
		if len(got) == 0 {
			return errors.New("nothing found")
		}
		return nil
	})

	rows, err := p.admin.Query(ctx, `SELECT cid FROM proof_case WHERE app='alpha' AND i%997=0 ORDER BY i LIMIT 60`)
	must(p.T, err)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(p.T, err)
	p.read("page of a case", len(ids), func(i int) error { // what GET /api/cases/{id} asks for
		x := staff[i%20]
		c, err := s.ViewCase(x.in, x.by, ids[i])
		if err != nil {
			return err
		}
		_, fv := s.RedactVars(x.in, x.by, c, c.Instance.Vars, "")
		ws, err := s.S.ListWork(x.in, store.WorkFilter{CaseID: c.ID})
		if err != nil || len(ws) != 3 {
			return fmt.Errorf("%d pieces of work, %v", len(ws), err)
		}
		if len(s.CaseAudit(x.in, x.by, c, fv, 200)) == 0 {
			return errors.New("no trail")
		}
		if _, _, _, err := s.LinkedCases(x.in, x.by, c); err != nil {
			return err
		}
		ev, err := s.EventsFor(x.in, x.by, c, fv)
		if err != nil || len(ev) == 0 {
			return fmt.Errorf("%d events, %v", len(ev), err)
		}
		s.CaseOverview(x.in, x.by, c)
		return nil
	})

	count, sum := store.Measure{Label: "Cases", Agg: "count"}, store.Measure{Label: "Amount", Agg: "sum", Field: "data.amount"}
	now := s.Now()
	since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -89)
	quarter := p.count(alpha+` AND created_at>=$2`, p.tenant, since)
	p.read("dashboard, a panel over 90 days", 6, func(i int) error {
		r, err := s.Query(staff[i].in, staff[i].by, store.Widget{Type: "chart", GroupBy: "data.region", DateField: "created", Measures: []store.Measure{count, sum}, Limit: 20}, app.DashFilter{Days: 90})
		if err != nil {
			return err
		}
		n := 0.0
		for _, x := range r.Rows {
			n += number(x[1])
		}
		return errors.Join(same("cases counted", int(n), quarter), same("regions", len(r.Rows), 8))
	})
	p.read("dashboard, a panel over all time", 3, func(i int) error {
		r, err := s.Query(staff[i].in, staff[i].by, store.Widget{Type: "chart", GroupBy: "status", DateField: "any", Measures: []store.Measure{count}}, app.DashFilter{})
		if err != nil {
			return err
		}
		n := 0.0
		for _, x := range r.Rows {
			n += number(x[1])
		}
		if int(n) != inAlpha && r.Note == "" {
			return fmt.Errorf("%.0f of %d cases counted, and nothing says so", n, inAlpha)
		}
		if i == 0 {
			fmt.Printf("PROOF   a panel over all time counts %.0f of the %d cases of the app: %s\n", n, inAlpha, r.Note)
		}
		return nil
	})

	const permits = `FROM cm_case WHERE tenant_id=$1 AND process_key='permit'`
	allRun := p.count(`SELECT count(*) `+permits+` AND status='running'`, p.tenant)
	late := p.count(`SELECT count(*) FROM cm_work WHERE tenant_id=$1 AND status IN ('open','claimed') AND due_at<now()`, p.tenant)
	p.read("monitor of the operations", 3, func(int) error {
		o, err := s.MonitorOverview(ctx, boss, "permit", 30)
		if err != nil {
			return err
		}
		if d := o.SLA["overdue"] - late; d < 0 || d > 20 { // some may have become late meanwhile
			return fmt.Errorf("%d late, the database says %d", o.SLA["overdue"], late)
		}
		return same("running", o.Running, allRun)
	})
	vid := p.text(`SELECT id FROM cm_version WHERE tenant_id=$1 AND process_key='permit'`, p.tenant)
	p.read("monitor of the steps", 2, func(int) error {
		st, err := s.ProcessStatistics(ctx, boss, vid, 30)
		if err != nil {
			return err
		}
		for _, n := range st.Nodes {
			if n.Node == "approve" {
				return same("waiting at the last step", n.Active, allRun)
			}
		}
		return errors.New("the last step is not there")
	})

	some := rule("data.amount", "lt", "8334")
	p.read("export of 5,000 cases of a list as xlsx", 2, func(i int) error {
		x := staff[i]
		f, err := s.ExportList(x.in, x.by, app.ListAsk{WorkView: columns, More: some}, "xlsx", app.ListPrint{})
		if err != nil {
			return err
		}
		if len(f.Data) < 50_000 {
			return fmt.Errorf("a file of %d bytes", len(f.Data))
		}
		return nil
	})
	var to time.Time
	must(p.T, p.admin.QueryRow(ctx, `SELECT at FROM proof_case WHERE i=95001`).Scan(&to))
	old := p.count(`SELECT count(*) `+permits+` AND created_at<=$2`, p.tenant, to)
	p.read("table of the 5,000 oldest cases", 2, func(int) error {
		t, note, err := s.CaseList(ctx, boss, app.CaseListFilter{Process: "permit", To: &to, Columns: []string{"number", "title", "status", "createdAt"}})
		if err != nil {
			return err
		}
		if note != "" {
			return errors.New(note)
		}
		return same("old cases", len(t.Rows), old)
	})

	// another organisation on the same server, with cases of the same ids
	next := store.WithTenant(ctx, p.neighbour(0))
	by, in := p.person(next, 1)
	theirs := p.count(alpha, p.neighbour(0))
	p.read("list of cases of a neighbour with a tenth", 3, func(int) error {
		a, err := s.CaseTable(in, by, app.ListAsk{WorkView: columns})
		if err != nil {
			return err
		}
		return same("cases of the neighbour", a.Total, theirs)
	})
	foreign := p.text(`SELECT cid FROM proof_case WHERE i%10=7 LIMIT 1`)
	if _, err := s.S.GetCase(next, foreign); !errors.Is(err, store.ErrNotFound) {
		p.Errorf("a case of another organisation was opened: %v", err)
	}
}

// ---- the plans

// plans prints how the database finds what is asked most, as the application
// (cm_app, under row-level security) and as somebody who is under none.
func (p *proof) plans(url string) {
	c := p.connect(url)
	tenant := "'" + p.tenant + "'"
	explain := func(name, sql string, lines int) {
		tx, err := c.Begin(p.ctx)
		must(p.T, err)
		defer tx.Rollback(p.ctx) // some of them write
		rows, err := tx.Query(p.ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql)
		must(p.T, err)
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			p.Errorf("%s: %v", name, err)
			return
		}
		fmt.Printf("EXPLAIN --- %s: %s\n", name, strings.TrimSpace(out[len(out)-1]))
		for i, l := range out {
			if i < lines {
				fmt.Printf("EXPLAIN %.230s\n", l)
			}
		}
	}
	free := p.text(`SELECT id FROM cm_work WHERE tenant_id=$1 AND status='open' LIMIT 1`, p.tenant)
	search := `SELECT case_id FROM cm_search WHERE tenant_id=` + tenant + ` AND body ILIKE '%L004240%'`
	settle := `UPDATE cm_notification SET read=true WHERE tenant_id=` + tenant + ` AND NOT read AND %s='/a/alpha/work/` + free + `' AND data->>'kind'=ANY('{queue,assigned}')`
	updated := `SELECT id FROM cm_case WHERE tenant_id=` + tenant + ` AND data->>'updatedAt'>='` + time.Now().Format(time.DateOnly) + `'`
	run := func(sql string) {
		_, err := c.Exec(p.ctx, sql)
		must(p.T, err)
	}
	run(`SET ROLE cm_app`)
	run(`SELECT set_config('cm.tenant',` + tenant + `,false)`)
	explain("list of cases (CaseHeads)", `SELECT * FROM (SELECT c.id,c.number,c.created_at,d.title,d.app,i.status,i.tokens,
		(SELECT jsonb_object_agg(k, i.vars->k) FROM unnest('{amount,region}'::text[]) k WHERE i.vars ? k) AS vars
		FROM (SELECT id,number,created_at,data FROM cm_case WHERE tenant_id=`+tenant+` UNION ALL SELECT id,number,created_at,data FROM cm_case_archive WHERE tenant_id=`+tenant+`) c
		CROSS JOIN LATERAL jsonb_to_record(c.data) AS d(title text, app text, test boolean, instance jsonb)
		CROSS JOIN LATERAL jsonb_to_record(COALESCE(NULLIF(d.instance,'null'::jsonb),'{}'::jsonb)) AS i(status text, tokens jsonb, vars jsonb)
		WHERE COALESCE(d.test,false)=false AND d.app='alpha' OFFSET 0) x ORDER BY x.created_at DESC, x.id DESC LIMIT 100001`, 30)
	explain("my work (ListWork)", `SELECT data FROM cm_work WHERE tenant_id=`+tenant+` AND status=ANY('{open,claimed}') AND data->>'app'='alpha'
		AND (assignee='p013' OR (assignee IS NULL AND role=ANY('{a-staff,a:alpha:clerk}'))) ORDER BY due_at NULLS LAST, created_at`, 20)
	explain("work a person has or had (WorkOf)", `SELECT id FROM cm_work WHERE tenant_id=`+tenant+` AND (assignee='p013' OR data->>'completedBy'='p013'
		OR status IN ('open','claimed') AND COALESCE(assignee,'')='' AND role=ANY('{a:alpha:clerk}'))`, 14)
	explain("cases of 90 days (CasesSince, dashboards)", `SELECT data FROM cm_case WHERE tenant_id=`+tenant+` AND (status='running' OR created_at>=now()-interval '90 days' OR data->>'updatedAt'>='`+
		time.Now().AddDate(0, 0, -90).Format(time.DateOnly)+`') ORDER BY created_at DESC LIMIT 50001`, 16)
	explain("cases to be indexed again (StaleSearch)", `SELECT c.id FROM cm_case c LEFT JOIN cm_search s ON s.tenant_id=c.tenant_id AND s.case_id=c.id
		WHERE c.tenant_id=`+tenant+` AND (s.case_id IS NULL OR s.revision<>c.revision) LIMIT 2000`, 16)
	explain("the next thousand cases of every type (FindCases: exports, monitor)", `SELECT data FROM cm_case WHERE tenant_id=`+tenant+`
		AND (created_at,id)<(now()-interval '30 days','x') ORDER BY created_at DESC, id DESC LIMIT 1000`, 8)
	explain("search as the application", search, 14)
	explain("cases changed today as the application", updated, 10)
	explain("notices of a piece of work, by the column", fmt.Sprintf(settle, "link"), 10)
	explain("notices of a piece of work, as it was before", fmt.Sprintf(settle, "data->>'link'"), 10)
	explain("timers of a step", `DELETE FROM cm_timer WHERE tenant_id=`+tenant+` AND instance_id='x' AND token_id='y'`, 8)
	run(`RESET ROLE`)
	explain("search under no policy", search, 14)
	explain("cases changed today under no policy", updated, 10)
}

// ---- writing

// pressing lets people open, take, save and complete work at the same time. It
// gives back how many cases were opened and how many of them were left at
// their first step.
func (p *proof) pressing(people int, long time.Duration) (opened, left int) {
	var mu sync.Mutex
	took, wrong := map[string][]time.Duration{}, map[string]int{}
	step := func(name string, fn func() error) bool {
		began := time.Now()
		err := fn()
		d := time.Since(began)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			wrong[name+": "+err.Error()]++
			return false
		}
		took[name] = append(took[name], d)
		return true
	}
	type who struct {
		by app.Actor
		in context.Context
	}
	var ws []who
	for i := range people {
		by, in := p.person(p.ctx, i*7)
		ws = append(ws, who{by, in})
	}
	reader, readerIn := p.person(p.ctx, 299)
	end := time.Now().Add(long)
	began := time.Now()
	var wg sync.WaitGroup
	var nOpened, nLeft atomic.Int64
	for g, x := range ws {
		s := p.s
		if g%2 == 1 {
			s = p.other
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; time.Now().Before(end); n++ {
				var c *store.Case
				var w *store.Work
				if !step("open a case", func() (err error) {
					c, err = s.StartCase(x.in, x.by, app.StartInput{ProcessKey: "order", Title: "Order", Vars: map[string]any{"amount": float64(n)}})
					return err
				}) {
					continue
				}
				nOpened.Add(1)
				if !step("see its work", func() error {
					work, err := s.S.ListWork(x.in, store.WorkFilter{CaseID: c.ID})
					if err == nil && len(work) != 1 {
						err = fmt.Errorf("%d pieces of work", len(work))
					}
					if err == nil {
						w = work[0]
					}
					return err
				}) || !step("take the work", func() error { return second(s.Claim(x.in, x.by, w.ID)) }) ||
					!step("save a draft", func() error { return second(s.SaveDraft(x.in, x.by, w.ID, map[string]any{"region": "r1"})) }) ||
					n%3 == 2 || !step("complete the step", func() error { return second(s.Complete(x.in, x.by, w.ID, map[string]any{"region": "r2"})) }) {
					nLeft.Add(1)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for time.Now().Before(end) {
			step("my work, while the others write", func() error { return second(p.s.WorkList(readerIn, reader, app.WorkAsk{})) })
			time.Sleep(500 * time.Millisecond)
		}
	}()
	wg.Wait()
	secs := time.Since(began).Seconds()
	opened, left = int(nOpened.Load()), int(nLeft.Load())
	for _, name := range []string{"open a case", "see its work", "take the work", "save a draft", "complete the step", "my work, while the others write"} {
		row(name, took[name], "")
	}
	bad := 0
	for what, n := range wrong {
		bad += n
		p.Errorf("%d times: %s", n, what)
	}
	fmt.Printf("PROOF %d people for %.0f s: %.1f cases opened and %.1f steps completed a second, %d errors\n", people, secs, float64(opened)/secs, float64(opened-left)/secs, bad)
	if n := p.count(`SELECT count(*) FROM cm_case WHERE tenant_id=$1 AND process_key='order'`, p.tenant); n != opened {
		p.Errorf("%d cases opened, %d kept", opened, n)
	}
	if n := p.count(`SELECT count(*) FROM cm_work WHERE tenant_id=$1 AND status='done' AND data->>'node'='fill' AND case_id IN (SELECT id FROM cm_case WHERE tenant_id=$1 AND process_key='order')`, p.tenant); n != opened-left {
		p.Errorf("%d steps completed, %d kept", opened-left, n)
	}
	return opened, left
}

// twoServices lets two services keep the reminders and make the calls of what
// was opened, both at once, as when one takes over from the other: every call
// is made once and every reminder comes once, and none is missing.
func (p *proof) twoServices(opened, left int) {
	p.skip.Store(int64(25 * time.Hour))
	began := time.Now()
	stop := began.Add(45 * time.Second)
	var wg sync.WaitGroup
	var out atomic.Bool // of time
	var reminders atomic.Int64
	work := func(fn func() (int, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idle := 0; idle < 5; {
				if time.Now().After(stop) {
					out.Store(true)
					return
				}
				n, err := fn()
				if err != nil {
					p.Errorf("background: %v", err)
					return
				}
				if n > 0 {
					idle = 0
					continue
				}
				idle++
				time.Sleep(100 * time.Millisecond)
			}
		}()
	}
	for k, s := range []*app.Service{p.s, p.other} {
		work(func() (int, error) {
			n, err := s.RunTimers(p.ctx)
			reminders.Add(int64(n))
			return n, err
		})
		for g := range 4 {
			name := fmt.Sprintf("proof-%d-%d", k, g)
			work(func() (int, error) { return s.RunJobs(p.ctx, name, 50) })
		}
	}
	wg.Wait()
	secs := time.Since(began).Seconds()
	p.call.mu.Lock()
	calls, twice := len(p.call.calls), 0
	for _, n := range p.call.calls {
		if n != 1 {
			twice++
		}
	}
	p.call.mu.Unlock()
	const chase = `FROM cm_work WHERE tenant_id=$1 AND data->>'node'='chase'`
	came := p.count(`SELECT count(*) `+chase, p.tenant)
	again := p.count(`SELECT count(*) FROM (SELECT case_id `+chase+` GROUP BY case_id HAVING count(*)>1) x`, p.tenant)
	fmt.Printf("PROOF two services at once for %.1f s: %d of %d calls (%d more than once), %d of %d reminders (%d cases reminded more than once), out of time: %v\n",
		secs, calls, opened-left, twice, came, left, again, out.Load())
	if twice > 0 || again > 0 {
		p.Errorf("done more than once: %d calls, %d reminders", twice, again)
	}
	if int(reminders.Load()) != came {
		p.Errorf("%d reminders reported, %d came", reminders.Load(), came)
	}
	if !out.Load() && (calls != opened-left || came != left) {
		p.Errorf("lost: %d of %d calls and %d of %d reminders", calls, opened-left, came, left)
	}
	if n := p.count(`SELECT count(*) FROM cm_incident WHERE tenant_id=$1`, p.tenant); n > 0 {
		p.Errorf("%d incidents", n)
	}
}
