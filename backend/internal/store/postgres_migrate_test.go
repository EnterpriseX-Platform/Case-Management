package store_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
	"github.com/jackc/pgx/v5"
)

// Replicas starting together must not race on the schema (fresh database).
func TestConcurrentMigrate(t *testing.T) {
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	db := fmt.Sprintf("cm_migrate_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+db); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP DATABASE "+db+" WITH (FORCE)")
	i := strings.LastIndex(url, "/")
	q := ""
	if j := strings.Index(url[i:], "?"); j >= 0 {
		q = url[i+j:]
	}
	fresh := url[:i+1] + db + q

	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for n := 0; n < 6; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pg, err := store.NewPostgres(ctx, fresh, "t")
			if err != nil {
				errs <- err
				return
			}
			defer pg.Close()
			errs <- pg.Migrate(ctx, migrations.All()...)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// A replica starting while others are busy with the job table must not
// need table locks (no DDL once the schema is current).
func TestMigrateWhileTablesInUse(t *testing.T) {
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	first, err := store.NewPostgres(ctx, url, "t")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := first.Migrate(ctx, migrations.All()...); err != nil {
		t.Fatal(err)
	}
	busy, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close(ctx)
	tx, err := busy.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "LOCK TABLE cm_job IN ROW EXCLUSIVE MODE"); err != nil { // like a worker leasing jobs
		t.Fatal(err)
	}
	next, err := store.NewPostgres(ctx, url, "t")
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	mctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := next.Migrate(mctx, migrations.All()...); err != nil {
		t.Fatalf("second replica blocked by a busy table: %v", err)
	}
}

// A system that ran for weeks holds hundreds of thousands of ended sign-in
// requests: the upgrade drops them and copies only what still counts.
func TestUpgradeDropsEndedSignIns(t *testing.T) {
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	db := fmt.Sprintf("cm_upgrade_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+db); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP DATABASE "+db+" WITH (FORCE)")
	i := strings.LastIndex(url, "/")
	q := ""
	if j := strings.Index(url[i:], "?"); j >= 0 {
		q = url[i+j:]
	}
	pg, err := store.NewPostgres(ctx, url[:i+1]+db+q, "t")
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx, migrations.All()[:8]...); err != nil { // before organisations were kept apart
		t.Fatal(err)
	}
	now := time.Now().Unix()
	old, err := pgx.Connect(ctx, url[:i+1]+db+q)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	if _, err := old.Exec(ctx, `INSERT INTO cm_doc(tenant_id,kind,key,data)
		SELECT 't','idp.req','ended'||g, jsonb_build_object('exp',$1::bigint-60) FROM generate_series(1,500) g
		UNION ALL SELECT 't','idp.req','live', jsonb_build_object('exp',$1::bigint+600)
		UNION ALL SELECT 't','idp.code','ended', jsonb_build_object('exp',$1::bigint-60)
		UNION ALL SELECT 't','idp.session','s', jsonb_build_object('exp',$1::bigint+600)
		UNION ALL SELECT 't','idp.key','signing', '{"pem":"x"}'::jsonb
		UNION ALL SELECT 't','user','u', '{"id":"u"}'::jsonb`, now); err != nil {
		t.Fatal(err)
	}
	if err := pg.Migrate(ctx, migrations.All()...); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(ctx, `SELECT set_config('cm.tenant','*',false)`); err != nil {
		t.Fatal(err)
	}
	rows, err := old.Query(ctx, `SELECT tenant_id||' '||kind||' '||key FROM cm_doc ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := "_platform idp.key signing, _platform idp.req live, _platform idp.session s, t idp.key signing, t idp.req live, t idp.session s, t user u"
	if s := strings.Join(got, ", "); s != want {
		t.Fatalf("after the upgrade:\n got %.600s\nwant %s", s, want)
	}
}
