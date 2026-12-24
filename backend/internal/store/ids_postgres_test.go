package store_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
	"github.com/jackc/pgx/v5"
)

// beforeIDs is a database of its own as it was before things had ids, and a
// connection that sees every tenant.
func beforeIDs(t *testing.T) (*store.Postgres, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	all := migrations.All()
	if len(all) < 17 || all[16] != migrations.Ids {
		t.Fatal("the script that gives ids is not the 17th")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(ctx) })
	db := fmt.Sprintf("cm_ids_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec(ctx, "DROP DATABASE "+db+" WITH (FORCE)") })
	i, q := strings.LastIndex(url, "/"), ""
	if j := strings.Index(url[i:], "?"); j >= 0 {
		q = url[i+j:]
	}
	pg, err := store.NewPostgres(ctx, url[:i+1]+db+q, "t")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	if err := pg.Migrate(ctx, all[:16]...); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url[:i+1]+db+q)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(ctx) })
	if _, err := conn.Exec(ctx, `SELECT set_config('cm.tenant','*',false)`); err != nil {
		t.Fatal(err)
	}
	return pg, conn
}

// docKinds are the kinds of cm_doc that have ids, and whether a name that is
// an id is the id there.
var docKinds = map[string]bool{store.KindApp: false, store.KindOrg: false, store.KindAccess: false, store.KindUser: false, store.KindQueue: false,
	store.KindRegistration: false, store.KindList: false, store.KindFormPart: false, store.KindPurpose: false,
	store.KindDashboard: true, store.KindReport: true, store.KindView: true, store.KindWebhook: true, store.KindAssignRule: true}

// What was there before gets ids: the one in the data where it is one and
// belongs to nothing else, a new one everywhere else. Once and for all.
func TestIdsForWhatIsThere(t *testing.T) {
	pg, conn := beforeIDs(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	good, double, living, frozen, named := id.New(), id.New(), id.New(), id.New(), id.New()
	tables, tenants := []string{"cm_process", "cm_form", "cm_screen"}, []string{"a", "b"}
	rows := map[string]string{"good": good, "revision": "x@2", "short": "abcdefghijkl", "missing": "", "twice1": double, "twice2": double,
		"living": living, "living@3": living, "frozen@3": frozen}
	for _, tenant := range tenants {
		for key, brought := range rows {
			data := `{"id":"` + brought + `","key":"` + key + `"}`
			if brought == "" {
				data = `{"key":"` + key + `"}`
			}
			for _, table := range tables {
				_, err := conn.Exec(ctx, `INSERT INTO `+table+`(tenant_id,key,data) VALUES($1,$2,$3)`, tenant, key, []byte(data))
				must(err)
			}
		}
		doc := func(kind, key string) {
			t.Helper()
			_, err := conn.Exec(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES($1,$2,$3,$4)`, tenant, kind, key, []byte(`{"id":"`+key+`"}`))
			must(err)
		}
		for kind := range docKinds {
			doc(kind, "one")
			doc(kind, named)
		}
		doc("queue", "_rr-clerk")
		doc("session", named)
		doc("x.note", "one")
	}

	must(pg.Migrate(ctx, migrations.All()...))
	for _, table := range tables {
		rs, err := conn.Query(ctx, `SELECT tenant_id, key, id, coalesce(data->>'id','') FROM `+table)
		must(err)
		ids, have, n := map[string]map[string]string{"a": {}, "b": {}}, map[string]bool{}, 0
		for rs.Next() {
			var tenant, key, x, brought string
			must(rs.Scan(&tenant, &key, &x, &brought))
			if !id.Valid(x) || have[tenant+x] {
				t.Errorf("%s %s of %s: %q", table, key, tenant, x)
			}
			if brought != rows[key] {
				t.Errorf("%s %s: the data was changed: %q", table, key, brought)
			}
			ids[tenant][key], have[tenant+x] = x, true
			n++
		}
		must(rs.Err())
		if n != 2*len(rows) {
			t.Fatalf("%s: %d rows", table, n)
		}
		for tenant, m := range ids {
			if m["good"] != good || m["twice1"] != double || m["living"] != living {
				t.Errorf("%s of %s: a good id was not kept: %v", table, tenant, m)
			}
			if m["frozen@3"] == frozen {
				t.Errorf("%s of %s: a frozen copy kept the id of the living one", table, tenant)
			}
		}
		var key string
		must(conn.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid=$1::text::regclass AND contype='p'`, table).Scan(&key))
		if key != "PRIMARY KEY (tenant_id, id)" {
			t.Errorf("%s: %s", table, key)
		}
	}
	rs, err := conn.Query(ctx, `SELECT tenant_id, kind, key, coalesce(id,'') FROM cm_doc`)
	must(err)
	have, n := map[string]bool{}, 0
	for rs.Next() {
		var tenant, kind, key, x string
		must(rs.Scan(&tenant, &kind, &key, &x))
		n++
		own, has := docKinds[kind]
		if !has || strings.HasPrefix(key, "_rr-") {
			if x != "" {
				t.Errorf("%s %s has the id %q", kind, key, x)
			}
			continue
		}
		if !id.Valid(x) || have[tenant+kind+x] || (x == key) != (own && key == named) {
			t.Errorf("%s %s of %s: %q", kind, key, tenant, x)
		}
		have[tenant+kind+x] = true
	}
	must(rs.Err())
	if want := 2 * (2*len(docKinds) + 3); n != want {
		t.Fatalf("%d documents, want %d", n, want)
	}

	// the store shows the id of the column, not that of the data
	a := store.WithTenant(ctx, "a")
	f, err := pg.GetForm(a, "revision")
	must(err)
	if i, err := pg.Ident(a, store.KindForm, f.ID); err != nil || !id.Valid(f.ID) || i.Key != "revision" {
		t.Fatalf("%q %+v %v", f.ID, i, err)
	}

	// a second time it touches nothing: xmin is the transaction a row was written by
	state := func() (all string) {
		t.Helper()
		must(conn.QueryRow(ctx, `SELECT string_agg(x, ',' ORDER BY x) FROM (
			SELECT 'p '||tenant_id||' '||key||' '||id||' '||xmin::text AS x FROM cm_process
			UNION ALL SELECT 'f '||tenant_id||' '||key||' '||id||' '||xmin::text FROM cm_form
			UNION ALL SELECT 's '||tenant_id||' '||key||' '||id||' '||xmin::text FROM cm_screen
			UNION ALL SELECT 'd '||tenant_id||' '||kind||' '||key||' '||coalesce(id,'')||' '||xmin::text FROM cm_doc) y`).Scan(&all))
		return
	}
	was := state()
	_, err = conn.Exec(ctx, migrations.Ids)
	must(err)
	if now := state(); now != was {
		t.Fatalf("the second run changed rows:\n%.800s\nwas\n%.800s", now, was)
	}
	var wait string
	must(conn.QueryRow(ctx, `SELECT current_setting('lock_timeout')`).Scan(&wait))
	if wait != "0" {
		t.Errorf("the connection goes on with a lock_timeout of %s", wait)
	}
}

// Every published version leaves a copy of its forms, so there can be many,
// and nobody reads or writes while they get their ids.
func TestIdsForManyForms(t *testing.T) {
	pg, conn := beforeIDs(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `INSERT INTO cm_form(tenant_id,key,data)
		SELECT 't', CASE WHEN g%2=0 THEN 'form'||g ELSE 'form'||(g-1)||'@1' END,
			jsonb_build_object('id', 'a'||substr(md5((g/2)::text),1,23), 'name', 'Form '||g, 'schema', jsonb_build_object('fields',
				(SELECT jsonb_agg(jsonb_build_object('key','f'||i,'label',md5(g::text||'-'||i::text),'type','text')) FROM generate_series(1,150) i)))
		FROM generate_series(0,2999) g`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := pg.Migrate(ctx, migrations.All()...); err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	t.Logf("3,000 forms got their ids in %v", took)
	var n, kept int
	if err := conn.QueryRow(ctx, `SELECT count(DISTINCT id), count(*) FILTER (WHERE id=data->>'id' AND strpos(key,'@')=0) FROM cm_form`).Scan(&n, &kept); err != nil {
		t.Fatal(err)
	}
	if n != 3000 || kept != 1500 {
		t.Fatalf("%d ids, %d kept", n, kept)
	}
	if took > 10*time.Second {
		t.Fatalf("3,000 forms took %v: too long for a system in use", took)
	}
}

// An older server saves a form in one transaction that reads cm_form, writes
// cm_doc and then cm_form. The script waits for it without holding what it
// needs, so neither ends the other.
func TestIdsWaitForWhoIsWriting(t *testing.T) {
	pg, conn := beforeIDs(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := conn.Exec(ctx, `INSERT INTO cm_form(tenant_id,key,data) VALUES('t','f','{"key":"f","name":"before"}')`)
	must(err)
	tx, err := conn.Begin(ctx)
	must(err)
	var raw []byte
	must(tx.QueryRow(ctx, `SELECT data FROM cm_form WHERE tenant_id='t' AND key='f' FOR UPDATE`).Scan(&raw))
	done := make(chan error, 1)
	go func() { done <- pg.Migrate(ctx, migrations.All()...) }()
	for waits := false; !waits; time.Sleep(5 * time.Millisecond) { // then it holds cm_doc already
		must(tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_locks WHERE relation='cm_form'::regclass AND NOT granted
			AND database=(SELECT oid FROM pg_database WHERE datname=current_database()))`).Scan(&waits))
		select {
		case err := <-done:
			t.Fatalf("it did not wait: %v", err)
		default:
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES('t','kept','form/f/1','{}')`)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE cm_form SET data='{"key":"f","name":"after"}' WHERE tenant_id='t' AND key='f'`)
	must(err)
	select {
	case err := <-done:
		t.Fatalf("it did not wait: %v", err)
	default:
	}
	must(tx.Commit(ctx))
	must(<-done)
	f, err := pg.GetForm(store.WithTenant(ctx, "t"), "f")
	if err != nil || f.Name != "after" || !id.Valid(f.ID) {
		t.Fatalf("%+v %v", f, err)
	}
}

// During a rollout, and for good after a way back, the server of before works
// on the new schema. These are its statements, word for word.
func TestOlderServerOnTablesWithIDs(t *testing.T) {
	pg, conn := beforeIDs(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pg.Migrate(ctx, migrations.All()...))
	for _, sql := range []string{"SET ROLE cm_app", `SELECT set_config('cm.tenant','t',false)`} { // as the application works
		_, err := conn.Exec(ctx, sql)
		must(err)
	}
	named := id.New()
	twice := func(what string, put func(data string) error, get string, args ...any) string {
		t.Helper()
		var ids [2]string
		for i, data := range []string{`{"id":"x@2","n":1}`, `{"id":"` + id.New() + `","n":2}`} {
			if err := put(data); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			var n int
			if err := conn.QueryRow(ctx, get, args...).Scan(&ids[i], &n); err != nil || n != i+1 {
				t.Fatalf("%s: %d %v", what, n, err)
			}
		}
		if ids[0] != ids[1] {
			t.Errorf("%s: the id changed from %q to %q", what, ids[0], ids[1])
		}
		return ids[0]
	}
	for _, table := range []string{"cm_process", "cm_form", "cm_screen"} {
		x := twice(table, func(data string) error {
			_, err := conn.Exec(ctx, `INSERT INTO `+table+`(tenant_id,key,data) VALUES($1,$2,$3)
		ON CONFLICT (tenant_id,key) DO UPDATE SET data=EXCLUDED.data`, "t", "k", []byte(data))
			return err
		}, `SELECT id, (data->>'n')::int FROM `+table+` WHERE tenant_id=$1 AND key=$2`, "t", "k")
		if !id.Valid(x) {
			t.Errorf("%s: %q", table, x)
		}
		_, err := conn.Exec(ctx, `UPDATE `+table+` SET id=$1`, named)
		must(err)
		var now string
		must(conn.QueryRow(ctx, `SELECT id FROM `+table).Scan(&now))
		if now != x {
			t.Errorf("%s: an id can be changed", table)
		}
	}
	doc := func(kind, key string) string {
		t.Helper()
		return twice(kind+" "+key, func(data string) error {
			_, err := conn.Exec(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES($1,$2,$3,$4)
		ON CONFLICT (tenant_id,kind,key) DO UPDATE SET data=EXCLUDED.data`, "t", kind, key, []byte(data))
			return err
		}, `SELECT coalesce(id,''), (data->>'n')::int FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND key=$3`, "t", kind, key)
	}
	for kind, own := range docKinds {
		if x := doc(kind, "one"); !id.Valid(x) {
			t.Errorf("%s: %q", kind, x)
		}
		if x := doc(kind, named); !id.Valid(x) || (x == named) != own {
			t.Errorf("%s named by an id: %q", kind, x)
		}
	}
	for _, x := range [][2]string{{"queue", "_rr-clerk"}, {"session", "s"}, {"kept", "form/k/1"}} {
		if got := doc(x[0], x[1]); got != "" {
			t.Errorf("%s has the id %q", x[0], got)
		}
	}

	// the ids of the database have the shape of those of the program
	rows, err := conn.Query(ctx, `SELECT cm_cuid() FROM generate_series(1,10000)`)
	must(err)
	made, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(err)
	seen := map[string]bool{}
	for _, x := range made {
		if !id.Valid(x) || seen[x] {
			t.Fatalf("made %q", x)
		}
		seen[x] = true
	}
	if len(seen) != 10000 {
		t.Fatalf("%d ids", len(seen))
	}
	for _, x := range []string{made[0], id.New(), "", "new", made[0] + "a", made[0] + "\n", made[0][:23] + "\n", made[0][:23], "1" + made[0][1:], strings.ToUpper(made[0]), made[0][:22] + "@2"} {
		var ok bool
		must(conn.QueryRow(ctx, `SELECT cm_is_cuid($1)`, x).Scan(&ok))
		if ok != id.Valid(x) {
			t.Errorf("%q: the database says %v", x, ok)
		}
	}
}

// Work shared out in turn by role alone keeps whose turn it is in a record
// without an id; the step has to be made all the same.
func TestRoundRobinWithoutQueue(t *testing.T) {
	st, ctx := testStore(t, "turn-"+id.New()), context.Background()
	s := app.New(st, nil, []byte("x"))
	maker := app.Actor{ID: "maker", Roles: []string{app.RoleDesigner}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.CreateProcess(ctx, maker, store.ProcessDef{Key: "intake", Name: "Intake"})
	must(err)
	v, _, err := s.CreateDraft(ctx, maker, "intake", `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/><userTask id="triage" name="Triage" cm:role="clerk"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="triage"/><sequenceFlow id="2" sourceRef="triage" targetRef="e"/></process></definitions>`, "", 2027)
	must(err)
	must(s.PutBindings(ctx, maker, v.ID, []store.Binding{{NodeID: "triage", Route: &store.Routing{Mode: "roundrobin"}}}))
	checker := app.Actor{ID: "checker", Roles: []string{app.RoleApprover}}
	for _, x := range []struct {
		by app.Actor
		do string
	}{{maker, "submit"}, {checker, "approve"}, {checker, "publish"}} {
		_, err := s.Transition(ctx, x.by, v.ID, x.do)
		must(err)
	}
	for _, u := range []string{"u1", "u2"} {
		must(st.PutUser(ctx, &store.UserProfile{ID: u, Roles: []string{"clerk"}, Active: true}))
	}
	var turn []string
	for range 3 {
		c, err := s.StartCase(ctx, app.Actor{ID: "c1", Roles: []string{"clerk"}}, app.StartInput{ProcessKey: "intake", FiscalYear: 2027})
		must(err)
		ws, err := st.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
		must(err)
		if len(ws) != 1 {
			t.Fatalf("%d pieces of work", len(ws))
		}
		turn = append(turn, ws[0].Assignee)
	}
	if turn[0] == "" || turn[0] == turn[1] || turn[0] != turn[2] {
		t.Fatalf("in turn: %v", turn)
	}
	if q, err := st.GetQueue(ctx, "_rr-clerk"); err != nil || q.Cursor != 3 || q.ID != "" {
		t.Fatalf("%+v %v", q, err)
	}
	if m, err := st.Idents(ctx, store.KindQueue); err != nil || len(m) != 0 {
		t.Fatalf("%v %v", m, err)
	}
	if _, err := st.Ident(ctx, store.KindQueue, "_rr-clerk"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}
