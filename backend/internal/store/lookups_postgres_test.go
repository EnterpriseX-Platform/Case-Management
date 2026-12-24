package store_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/jackc/pgx/v5"
)

// What every step of a case looks up is found by an index, working as the
// application does: under row-level security an index over something taken out
// of a document (data->>'x') is there and never used.
func TestStepsFindTheirRowsByIndex(t *testing.T) {
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	tenant := "t-" + id.New()
	testStore(t, tenant) // the schema
	ctx := context.Background()
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	do := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	do(`INSERT INTO cm_notification(tenant_id,id,usr,at,data)
		SELECT $1, 'n'||i, 'u'||i%50, now(), jsonb_build_object('link', '/work/w'||i, 'kind', 'queue') FROM generate_series(1,5000) i`, tenant)
	do(`INSERT INTO cm_timer(tenant_id,id,instance_id,token_id,due_at,data)
		SELECT $1, 't'||i, 'c'||i/2, 'k'||i, now(), '{}' FROM generate_series(1,5000) i`, tenant)
	do(`INSERT INTO cm_case(tenant_id,id,number,process_key,version_id,status,created_at,data)
		SELECT $1, 'c'||i, 'N'||i, 'p'||i%7, 'v', 'running', now()-i*interval '1 minute', '{}' FROM generate_series(1,5000) i`, tenant)
	do(`ANALYZE cm_case`)
	do(`ANALYZE cm_notification`)
	do(`ANALYZE cm_timer`)
	do(`SET ROLE cm_app`)
	do(`SELECT set_config('cm.tenant',$1,false)`, tenant)
	for _, x := range []struct{ index, sql string }{
		{"cm_notification_about", `UPDATE cm_notification SET read=true WHERE tenant_id='` + tenant + `' AND NOT read AND link='/work/w7' AND data->>'kind'=ANY('{queue}')`},         // SettleNotifications
		{"cm_timer_token", `DELETE FROM cm_timer WHERE tenant_id='` + tenant + `' AND instance_id='c7' AND token_id='k14'`},                                                          // DeleteTimersByToken
		{"cm_case_created", `SELECT data FROM cm_case WHERE tenant_id='` + tenant + `' AND (created_at,id)<(now()-interval '1 day','x') ORDER BY created_at DESC, id DESC LIMIT 10`}, // FindCases, the next page
	} {
		rows, err := c.Query(ctx, "EXPLAIN "+x.sql)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if plan := strings.Join(lines, "\n"); !strings.Contains(plan, x.index) {
			t.Errorf("%s is not used:\n%s", x.index, plan)
		}
	}
	do(`RESET ROLE`)
	do(`DELETE FROM cm_notification WHERE tenant_id=$1`, tenant)
	do(`DELETE FROM cm_timer WHERE tenant_id=$1`, tenant)
	do(`DELETE FROM cm_case WHERE tenant_id=$1`, tenant)
}
