package store_test

import (
	"context"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
)

// What docs/SERVICES.md tells about going back: an older program starts on a
// newer database without a word, and only the number of the last script says
// so. The number is read with the rights of the application.
func TestOlderProgramNewerDatabase(t *testing.T) {
	pg, ok := testStore(t, "t-"+id.New()).(*store.Postgres)
	if !ok {
		t.Skip("CM_TEST_DATABASE_URL not set")
	}
	ctx, all := context.Background(), migrations.All()
	if err := pg.Migrate(ctx, all[:len(all)-3]...); err != nil {
		t.Fatalf("the older program does not start: %v", err)
	}
	if n, err := pg.SchemaLevel(ctx); err != nil || n < len(all) {
		t.Fatalf("level %d of %d, %v", n, len(all), err)
	}
	if err := pg.Tx(ctx, func(ctx context.Context) error { _, err := pg.SchemaLevel(ctx); return err }); err != nil {
		t.Fatal(err)
	}
}
