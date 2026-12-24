package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/jackc/pgx/v5"
)

// Everything one tenant writes, under ids another tenant also uses, stays
// invisible to the other tenant - for every kind of record the store keeps.
func TestTenantsAreSeparate(t *testing.T) {
	st := testStore(t, "home-"+id.New())
	base := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	a, b := store.WithTenant(base, "a-"+id.New()), store.WithTenant(base, "b-"+id.New())
	fs, se := st.(store.FileStore), st.(store.Searcher)
	ids, ls := st.(store.IdentityStore), st.(store.LogStore)
	docs := st.(store.IdPDocs)
	const secret = "only-tenant-a"

	put := func(ctx context.Context, mark string) {
		t.Helper()
		for name, err := range map[string]error{
			"process":  st.PutProcess(ctx, &store.ProcessDef{Key: "p", Name: mark}),
			"version":  st.PutVersion(ctx, &store.Version{ID: "v", ProcessKey: "p", No: 1, Status: store.Draft, BPMN: mark}),
			"bindings": st.PutBindings(ctx, "v", []store.Binding{{NodeID: mark}}),
			"form":     st.PutForm(ctx, &store.Form{Key: "f", Name: mark}),
			"screen":   st.PutScreen(ctx, &store.Screen{Key: "s", Name: mark}),
			"case":     st.PutCase(ctx, &store.Case{ID: "c", Number: "N-1", ProcessKey: "p", VersionID: "v", Title: mark, Status: "running", CreatedAt: now, UpdatedAt: now}),
			"work":     st.PutWork(ctx, &store.Work{WorkItem: engine.WorkItem{ID: "w", Name: mark, Assignee: "u", DueAt: &now}, CaseID: "c", Status: store.WorkOpen, CreatedAt: now}),
			"timer":    st.PutTimer(ctx, &engine.Timer{ID: "t", InstanceID: "c", TokenID: mark, DueAt: now}),
			"audit":    st.AddAudit(ctx, &store.Audit{At: now, Actor: mark, Action: "x", Ref: "c"}),
			"import":   st.PutImport(ctx, &store.ImportJob{ID: "i", CreatedAt: now, FileName: mark}),
			"user":     st.PutUser(ctx, &store.UserProfile{ID: "u", Name: mark}),
			"queue":    st.PutQueue(ctx, &store.Queue{Key: "q", Name: mark}),
			"settings": st.PutSettings(ctx, &store.Settings{Theme: &store.Theme{Product: mark}}),
			"note":     st.AddNotification(ctx, &store.Notification{ID: "n", User: "u", At: now, Title: mark}),
			"outbox":   st.PutOutbox(ctx, &store.OutboxMsg{ID: "o", Status: "pending", Body: mark, NextRunAt: now, CreatedAt: now}),
			"view":     st.PutView(ctx, &store.WorkView{ID: "vw", Name: mark}),
			"webhook":  st.PutWebhook(ctx, &store.Webhook{ID: "h", Name: mark}),
			"rule":     st.PutAssignRule(ctx, &store.AssignRule{ID: "r", Name: mark}),
			"access":   st.PutAccess(ctx, &store.AccessPolicy{Role: mark}),
			"dash":     st.PutDashboard(ctx, &store.Dashboard{ID: "d", Name: mark}),
			"report":   st.PutReportTemplate(ctx, &store.ReportTemplate{ID: "rt", Name: mark}),
			"job":      st.PutJob(ctx, &store.JobRec{ID: "j", CaseID: "c", Job: engine.Job{InstanceID: "c", TokenID: mark}, Status: "pending", NextRunAt: now}),
			"incident": st.PutIncident(ctx, &store.IncidentRec{ID: "in", CaseID: "c", Status: "open", Message: mark, CreatedAt: now}),
			"events":   st.AppendEvents(ctx, []store.EventRec{{CaseID: "c", At: now, Type: mark}}),
			"subs":     st.ReplaceSubscriptions(ctx, "c", []store.Subscription{{TokenID: mark, Kind: "message", Name: "m"}}),
			"cred":     st.PutCredential(ctx, &store.Credential{Email: "u@x", UserID: mark}),
			"file":     fs.PutFile(ctx, &store.FileMeta{ID: "fi", CaseID: "c", Name: mark, UploadedAt: now}),
			"kept":     st.PutKept(ctx, &store.Kept{Kind: "dashboard", Key: "d", Rev: 1, Name: mark}),
			"search":   se.PutSearchDoc(ctx, &store.SearchDoc{CaseID: "c", ProcessKey: "p", Status: "running", CreatedAt: now, UpdatedAt: now, Body: "word " + mark}),
			"org":      ids.PutOrg(ctx, &store.Organization{Code: "O", Name: mark}),
			"session":  ids.PutSession(ctx, &store.Session{ID: "se", User: mark, Ext: "x"}),
			"reg":      ids.PutRegistration(ctx, &store.Registration{Email: "r@x", Name: mark}),
			"signin":   ids.AddSignIn(ctx, &store.SignInEvent{At: now, Email: mark, Result: "success"}),
			"log":      ls.AddLogs(ctx, []*store.LogLine{{At: now, Labels: map[string]string{"k": "v"}, Line: mark}}),
			"idp":      docs.PutIdP(ctx, "key", "signing", map[string]string{"k": mark}),
			"call":     st.AddSourceCall(ctx, &store.SourceCall{ID: "sc", At: now, App: mark, Op: "t.add", Does: "add", Source: "s", Person: "u", Same: "x", State: "asked"}),
			"source":   st.PutDoc(ctx, "source", "s", map[string]string{"k": mark}),
			"srckey":   st.PutDoc(ctx, "sourcekey", "s", map[string]string{"k": mark}),
			"srcshape": st.PutDoc(ctx, "sourceshape", "s/public.t", map[string]string{"k": mark}),
			"srcof":    st.PutDoc(ctx, "sourceof", "app/need", map[string]string{"k": mark}),
			"linkedok": st.PutDoc(ctx, "linkedok", "app/t.add", []map[string]string{{"k": mark}}),
		} {
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if err := fs.PutBlob(ctx, "fi", []byte(mark)); err != nil {
			t.Fatal(err)
		}
	}

	// read returns every record of a tenant as text, by kind.
	read := func(ctx context.Context) map[string]string {
		out := map[string]string{}
		add := func(k string, v any, err error) {
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("read %s: %v", k, err)
			}
			raw, _ := json.Marshal(v)
			if s := string(raw); err != nil || s == "null" || s == "[]" || s == "{}" || s == "0" || s == `""` {
				return // nothing there
			}
			out[k] = string(raw)
		}
		v1, e := st.GetProcess(ctx, "p")
		add("GetProcess", v1, e)
		v2, e := st.ListProcesses(ctx)
		add("ListProcesses", v2, e)
		v3, e := st.GetVersion(ctx, "v")
		add("GetVersion", v3, e)
		v4, e := st.ListVersions(ctx, "")
		add("ListVersions", v4, e)
		v5, e := st.GetBindings(ctx, "v")
		add("GetBindings", v5, e)
		v6, e := st.GetForm(ctx, "f")
		add("GetForm", v6, e)
		v7, e := st.ListForms(ctx)
		add("ListForms", v7, e)
		v8, e := st.GetScreen(ctx, "s")
		add("GetScreen", v8, e)
		v9, e := st.ListScreens(ctx)
		add("ListScreens", v9, e)
		w1, e := st.GetCase(ctx, "c")
		add("GetCase", w1, e)
		w2, e := st.ListCases(ctx, "", "", 0)
		add("ListCases", w2, e)
		w3, e := st.CasesSince(ctx, nil, now.Add(-time.Hour), nil, 10)
		add("CasesSince", w3, e)
		w3, e = st.CasesSince(ctx, []string{"p"}, now.AddDate(1, 0, 0), []string{"x"}, 10)
		add("CasesSince of a date", w3, e)
		w4, e := st.GetWork(ctx, "w")
		add("GetWork", w4, e)
		w5, e := st.ListWork(ctx, store.WorkFilter{})
		add("ListWork", w5, e)
		w6, e := st.SLADue(ctx, now.Add(time.Hour), 10)
		add("SLADue", w6, e)
		w7, e := st.OpenCounts(ctx)
		add("OpenCounts", w7, e)
		w8, e := st.ListTimers(ctx, "c")
		add("ListTimers", w8, e)
		w9, e := st.DueTimers(ctx, now.Add(time.Hour), 10)
		add("DueTimers", w9, e)
		x1, e := st.ListAudit(ctx, "", 0)
		add("ListAudit", x1, e)
		x2, e := st.ListImports(ctx)
		add("ListImports", x2, e)
		x3, e := st.GetUser(ctx, "u")
		add("GetUser", x3, e)
		x4, e := st.ListUsers(ctx)
		add("ListUsers", x4, e)
		x5, e := st.ListQueues(ctx)
		add("ListQueues", x5, e)
		x6, e := st.GetSettings(ctx)
		if e == nil && x6.Theme != nil {
			add("GetSettings", x6.Theme.Product, nil)
		}
		x7, e := st.ListNotifications(ctx, "u", 0)
		add("ListNotifications", x7, e)
		x8, e := st.ListOutbox(ctx, "", "", 0)
		add("ListOutbox", x8, e)
		x9, e := st.ListViews(ctx)
		add("ListViews", x9, e)
		y1, e := st.ListWebhooks(ctx)
		add("ListWebhooks", y1, e)
		y2, e := st.ListAssignRules(ctx)
		add("ListAssignRules", y2, e)
		y3, e := st.ListAccess(ctx)
		add("ListAccess", y3, e)
		y3k, e := st.ListKept(ctx, "dashboard", "d")
		add("ListKept", y3k, e)
		y4, e := st.ListDashboards(ctx)
		add("ListDashboards", y4, e)
		y5, e := st.ListReportTemplates(ctx)
		add("ListReportTemplates", y5, e)
		y6, e := st.GetJob(ctx, "j")
		add("GetJob", y6, e)
		y7, e := st.ListJobs(ctx, "")
		add("ListJobs", y7, e)
		y8, e := st.ListIncidents(ctx, "", "")
		add("ListIncidents", y8, e)
		y9, e := st.ListEvents(ctx, "c", 0)
		add("ListEvents", y9, e)
		z1, e := st.FindSubscriptions(ctx, "message", "m")
		add("FindSubscriptions", z1, e)
		z2, e := st.GetCredential(ctx, "u@x")
		add("GetCredential", z2, e)
		z3, e := st.CountCredentials(ctx)
		add("CountCredentials", z3, e)
		z4, e := fs.GetFile(ctx, "fi")
		add("GetFile", z4, e)
		z5, e := fs.ListFiles(ctx, "c")
		add("ListFiles", z5, e)
		z6, e := fs.GetBlob(ctx, "fi")
		add("GetBlob", string(z6), e)
		z7, e := se.SearchCases(ctx, store.SearchQuery{Groups: [][]string{{"word"}}, Raw: "word"})
		add("SearchCases", z7, e)
		z8, e := se.StaleSearch(ctx, 0)
		add("StaleSearch", z8, e)
		z9, e := ids.GetOrg(ctx, "O")
		add("GetOrg", z9, e)
		q1, e := ids.ListOrgs(ctx)
		add("ListOrgs", q1, e)
		q2, e := ids.GetSession(ctx, "se")
		add("GetSession", q2, e)
		q3, e := ids.ListRegistrations(ctx)
		add("ListRegistrations", q3, e)
		q4, e := ids.ListSignIns(ctx, store.SignInFilter{})
		add("ListSignIns", q4, e)
		q5, e := ls.QueryLogs(ctx, store.LogFilter{From: now.Add(-time.Hour), To: now.Add(time.Hour)})
		add("QueryLogs", q5, e)
		var k map[string]string
		e = docs.GetIdP(ctx, "key", "signing", &k)
		add("GetIdP", k, e)
		for kind, key := range map[string]string{store.KindProcess: "p", store.KindForm: "f", store.KindScreen: "s", store.KindUser: "u", store.KindQueue: "q",
			store.KindView: "vw", store.KindWebhook: "h", store.KindAssignRule: "r", store.KindDashboard: "d", store.KindReport: "rt", store.KindOrg: "O", store.KindRegistration: "r@x"} {
			i, e := st.Ident(ctx, kind, key)
			add("Ident of "+kind, i, e)
			all, e := st.Idents(ctx, kind)
			add("Idents of "+kind, all, e)
		}
		c1, e := st.GetSourceCall(ctx, "sc")
		add("GetSourceCall", c1, e)
		c2, e := st.SameSourceCall(ctx, "u", "t.add", "x", now)
		add("SameSourceCall", c2, e)
		c3, e := st.OpenSourceCalls(ctx, "", "", now.Add(time.Hour), 9)
		add("OpenSourceCalls", c3, e)
		c4, e := st.DueSourceCalls(ctx, now.Add(time.Hour), now, 9)
		add("DueSourceCalls", c4, e)
		for _, kind := range []string{"source", "sourcekey", "sourceshape", "sourceof", "linkedok"} {
			l, e := st.ListDocs(ctx, kind, "")
			add("ListDocs of "+kind, l, e)
		}
		if sc, ok := st.(store.Scaler); ok {
			_ = sc.RollupDaily(ctx, now)
			m, e := sc.DailyMetrics(ctx, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1), "")
			add("DailyMetrics", m, e)
			o, e := sc.OpenByStage(ctx, "")
			add("OpenByStage", o, e)
		}
		return out
	}

	put(a, secret)
	kinds := read(a)
	if len(kinds) < 69 {
		t.Fatalf("the test reads only %d kinds back in the writing tenant: %v", len(kinds), kinds)
	}
	for _, other := range []context.Context{b, base} { // another tenant, and the home one
		for k, v := range read(other) {
			t.Errorf("%s leaked to %q: %s", k, store.TenantOf(other), v)
		}
	}
	// the same ids in the other tenant change nothing in the first
	put(b, "tenant-b")
	for k, v := range read(b) {
		if strings.HasPrefix(k, "Ident") && v == kinds[k] {
			t.Errorf("%s is the same in both: %s", k, v)
		}
	}
	for k, v := range read(a) {
		if strings.HasPrefix(k, "Ident") && v != kinds[k] {
			t.Errorf("%s of a changed: %s, was %s", k, v, kinds[k])
		}
	}
	for k, v := range read(a) {
		if strings.Contains(v, "tenant-b") {
			t.Errorf("%s of a shows b's data: %s", k, v)
		}
	}
	for k, v := range read(b) {
		if strings.Contains(v, secret) {
			t.Errorf("%s of b shows a's data: %s", k, v)
		}
	}
	// leases and deletes stay inside a tenant
	c := store.WithTenant(base, "c-"+id.New())
	if js, err := st.LeaseJobs(c, "w", nil, now.Add(time.Hour), time.Minute, 10); err != nil || len(js) != 0 {
		t.Errorf("leased another tenant's job: %v %v", js, err)
	}
	if ms, err := st.LeaseOutbox(c, now.Add(time.Hour), time.Minute, 10); err != nil || len(ms) != 0 {
		t.Errorf("leased another tenant's mail: %v %v", ms, err)
	}
	for _, err := range []error{st.DeleteQueue(c, "q"), st.DeleteView(c, "vw"), st.DeleteWebhook(c, "h"), st.DeleteDashboard(c, "d"), st.DeleteKept(c, "dashboard", "d", 1),
		st.DeleteAccess(c, secret), st.DeleteAssignRule(c, "r"), st.DeleteReportTemplate(c, "rt"), st.DeleteTimer(c, "t"), st.DeleteJob(c, "j"),
		st.DeleteOutbox(c, "o"), ids.DeleteOrg(c, "O"), ids.DeleteSession(c, "se"), docs.DeleteIdP(c, "key", "signing"),
		st.MarkNotificationsRead(c, "u", nil), st.SettleNotifications(c, "/x", []string{"queue"}, ""), se.MarkSearchStale(c, "c")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := ids.DeleteExtSessions(c, "x"); n != 0 {
		t.Error("ended another tenant's session")
	}
	if n, _ := ls.PruneLogs(c, now.Add(time.Hour)); n != 0 {
		t.Error("pruned another tenant's log")
	}
	if ok, err := st.MoveSourceCall(c, &store.SourceCall{ID: "sc", At: now, State: "done"}, "asked"); ok || err != nil {
		t.Errorf("moved another tenant's write: %v %v", ok, err)
	}
	after := read(a)
	for k := range kinds {
		if after[k] == "" {
			t.Errorf("%s of a vanished after another tenant's deletes", k)
		}
	}
	// a tenant switch inside a transaction, and after it
	if err := st.Tx(a, func(ctx context.Context) error {
		if p, err := st.GetProcess(store.WithTenant(ctx, store.TenantOf(b)), "p"); err != nil || p.Name != "tenant-b" {
			t.Errorf("other tenant in a transaction: %+v %v", p, err)
		}
		p, err := st.GetProcess(ctx, "p")
		if err != nil || p.Name != secret {
			t.Errorf("own tenant after a switch: %+v %v", p, err)
		}
		return errors.New("roll back")
	}); err == nil {
		t.Fatal("no error")
	}
	for i := 0; i < 20; i++ {
		if p, err := st.GetProcess(b, "p"); err != nil || p.Name != "tenant-b" {
			t.Fatalf("after a rollback: %+v %v", p, err)
		}
	}
}

// The database refuses what a query forgets: without a tenant condition a
// connection reads and writes its own tenant's rows only.
func TestRowSecurity(t *testing.T) {
	st, ok := testStore(t, "home-"+id.New()).(*store.Postgres)
	if !ok {
		t.Skip("needs CM_TEST_DATABASE_URL")
	}
	ctx := context.Background()
	if on, err := st.RowSecurity(ctx); err != nil || !on {
		t.Skipf("the test account bypasses row-level security (%v)", err)
	}
	a, b := "a-"+id.New(), "b-"+id.New()
	if err := st.PutUser(store.WithTenant(ctx, a), &store.UserProfile{ID: "u"}); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, os.Getenv("CM_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "SET ROLE cm_app"); err == nil { // as the application does
		for _, q := range []string{"DELETE FROM cm_audit", "UPDATE cm_audit SET ref=''", "TRUNCATE cm_audit"} {
			if _, err := conn.Exec(ctx, q); err == nil {
				t.Errorf("the application account may run %q", q)
			}
		}
	}
	count := func() (n int) {
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM cm_doc").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	if n := count(); n != 0 {
		t.Fatalf("no tenant set, %d rows visible", n)
	}
	for tenant, want := range map[string]int{a: 1, b: 0} {
		if _, err := conn.Exec(ctx, "SELECT set_config('cm.tenant',$1,false)", tenant); err != nil {
			t.Fatal(err)
		}
		if n := count(); n != want {
			t.Errorf("%s sees %d rows, want %d", tenant, n, want)
		}
	}
	if _, err := conn.Exec(ctx, "SELECT set_config('cm.tenant',$1,false)", b); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "INSERT INTO cm_doc(tenant_id,kind,key,data) VALUES($1,'x','x','{}')", a); err == nil {
		t.Error("wrote a row of another tenant")
	}
	// every table with a tenant column is covered, also ones added later
	rows, err := conn.Query(ctx, `SELECT c.relname FROM pg_class c JOIN pg_attribute t ON t.attrelid=c.oid AND t.attname='tenant_id'
		WHERE c.relkind='r' AND c.relname LIKE 'cm\_%' AND NOT (c.relrowsecurity AND c.relforcerowsecurity)`)
	if err != nil {
		t.Fatal(err)
	}
	open, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(open) > 0 {
		t.Errorf("tables without tenant protection (call cm_tenant_policy in the migration): %v %v", open, err)
	}
}
