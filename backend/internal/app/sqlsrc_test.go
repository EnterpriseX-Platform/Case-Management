package app_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/jackc/pgx/v5"
)

// A PostgreSQL source runs read-only SQL with time macros and answers as
// series, values or log lines.
func TestExternalPostgres(t *testing.T) {
	dsn := os.Getenv("CM_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	c.Exec(ctx, `DROP TABLE IF EXISTS cm_test_orders`)
	if _, err := c.Exec(ctx, `CREATE TABLE cm_test_orders (at timestamptz, region text, amount numeric)`); err != nil {
		t.Fatal(err)
	}
	defer c.Exec(ctx, `DROP TABLE IF EXISTS cm_test_orders`)
	now := time.Now().Truncate(time.Minute)
	for i, r := range []string{"north", "south", "north"} {
		c.Exec(ctx, `INSERT INTO cm_test_orders VALUES ($1,$2,$3)`, now.Add(-time.Duration(i)*time.Minute), r, 10*(i+1))
	}
	s, _, _ := opsSetup(t, &flaky{})
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	t.Setenv("CM_SECRET_ORDERS_DB", dsn)
	if _, err := s.SaveSources(ctx, admin, []store.LogSource{{Name: "x", Kind: "postgres"}}); err == nil {
		t.Fatal("source without secret accepted")
	}
	ss, err := s.SaveSources(ctx, admin, []store.LogSource{{Name: "Orders", Kind: "postgres", Secret: "orders_db"}})
	if err != nil {
		t.Fatal(err)
	}
	sid := ss[0].ID
	if r, err := s.TestSource(ctx, admin, ss[0]); err != nil || r["tables"].(int) < 1 {
		t.Fatalf("test: %v %v", r, err)
	}
	q := func(sql string) *app.LogResult {
		r, err := s.QueryLogs(ctx, admin, app.LogRequest{Source: sid, Query: sql, From: now.Add(-time.Hour), To: now.Add(time.Minute)})
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return r
	}
	ts := q(`SELECT $__timeGroup(at) AS time, region, sum(amount) AS total FROM cm_test_orders WHERE $__timeFilter(at) GROUP BY 1, 2 ORDER BY 1`)
	if ts.Kind != "matrix" || len(ts.Series) != 2 {
		t.Fatalf("time series: %+v", ts.Series)
	}
	vals := q(`SELECT region, sum(amount) FROM cm_test_orders GROUP BY 1 ORDER BY 1`)
	if len(vals.Series) != 2 || vals.Series[0].Labels["region"] != "north" || vals.Series[0].Points[0].V != 40 {
		t.Fatalf("values: %+v", vals.Series)
	}
	logs := q(`SELECT at AS time, region || ' ' || amount AS line FROM cm_test_orders ORDER BY at DESC`)
	if logs.Kind != "logs" || len(logs.Rows) != 3 {
		t.Fatalf("logs: %+v", logs.Rows)
	}
	if _, err := s.QueryLogs(ctx, admin, app.LogRequest{Source: sid, Query: `DELETE FROM cm_test_orders`, From: now.Add(-time.Hour), To: now}); err == nil {
		t.Fatal("write statement ran on a read-only source")
	}
}
