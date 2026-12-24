package store_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// A newer server noted something on a case, and an older one saved the case:
// the note was gone. This server is the older one of the next release.
func TestFieldsOfANewerServerStay(t *testing.T) {
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	tenant, ctx := "t-"+id.New(), context.Background()
	st := testStore(t, tenant)
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	c := &store.Case{ID: "c1", Number: "N1", ProcessKey: "p", VersionID: "v", Status: "running", Title: "One", Stage: "first", CreatedAt: now, UpdatedAt: now,
		Instance: &engine.Instance{ID: "c1", Status: engine.Running, Error: "bad", Vars: map[string]any{"a": 1.0, "b": 2.0}}}
	w := &store.Work{WorkItem: engine.WorkItem{ID: "w1", Node: "n", Name: "Check"}, CaseID: "c1", Queue: "q", Status: store.WorkOpen, CreatedAt: now, DueAt: nil}
	tm := &engine.Timer{ID: "t1", InstanceID: "c1", TokenID: "k1", Node: "n", DueAt: now, Tries: 2}
	j := &store.JobRec{ID: "j1", Job: engine.Job{InstanceID: "c1", TokenID: "k1", Node: "n"}, CaseID: "c1", Status: store.JobPending, NextRunAt: now, CreatedAt: now, LastError: "no answer"}
	put := func() {
		ok(st.PutCase(ctx, c))
		ok(st.PutWork(ctx, w))
		ok(st.PutTimer(ctx, tm))
		ok(st.PutJob(ctx, j))
	}
	put()
	for _, table := range []string{"cm_case", "cm_work", "cm_timer", "cm_job"} {
		_, err := db.Exec(ctx, `UPDATE `+table+` SET data = data || '{"later":{"x":1}}' WHERE tenant_id=$1`, tenant)
		ok(err)
	}
	_, err = db.Exec(ctx, `UPDATE cm_case SET data = jsonb_set(data, '{instance,later}', '"y"') WHERE tenant_id=$1`, tenant)
	ok(err)
	read := func(table string) map[string]any {
		t.Helper()
		var raw []byte
		ok(db.QueryRow(ctx, `SELECT data FROM `+table+` WHERE tenant_id=$1`, tenant).Scan(&raw))
		out := map[string]any{}
		ok(json.Unmarshal(raw, &out))
		return out
	}
	// what this server knows is as it says, also when it says that there is nothing
	c, err = st.GetCase(ctx, "c1")
	ok(err)
	c.Stage, c.Instance.Error = "", ""
	delete(c.Instance.Vars, "b")
	w.Queue, tm.Tries, j.LastError = "", 0, ""
	put()
	for table, gone := range map[string]string{"cm_case": "stage", "cm_work": "queue", "cm_timer": "tries", "cm_job": "lastError"} {
		x := read(table)
		if x["later"] == nil {
			t.Errorf("%s: what the newer server noted is gone", table)
		}
		if _, there := x[gone]; there {
			t.Errorf("%s: %s cannot be emptied any more", table, gone)
		}
	}
	in := read("cm_case")["instance"].(map[string]any)
	if vars := in["vars"].(map[string]any); in["later"] != "y" || in["error"] != nil || vars["a"] != 1.0 || len(vars) != 1 {
		t.Errorf("%+v", in)
	}
	// what must be gone is gone, whoever wrote it
	ok(st.RewriteCase(ctx, c))
	ok(st.EraseCopies(ctx, "c1"))
	x, y := read("cm_case"), read("cm_work")
	if in := x["instance"].(map[string]any); x["later"] != nil || in["later"] != nil || y["later"] != nil || y["name"] != "Check" {
		t.Errorf("after erasing: %+v %+v", x, y)
	}
}
