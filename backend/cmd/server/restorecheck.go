package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// checkRestore is "cm check-restore": DATABASE_URL is the restored copy,
// RECORD_URL (optional) the real database, which is compared and keeps the
// result. The keys (CALLBACK_SECRET, CM_DATA_KEY) are those of the real system.
func checkRestore(ctx context.Context) error {
	secret, tenant := os.Getenv("CALLBACK_SECRET"), os.Getenv("TENANT")
	if os.Getenv("DATABASE_URL") == "" || secret == "" {
		return fmt.Errorf("DATABASE_URL (the restored copy) and CALLBACK_SECRET are needed")
	}
	if os.Getenv("DATABASE_URL") == os.Getenv("RECORD_URL") {
		return fmt.Errorf("RECORD_URL is the same database as the copy")
	}
	open := func(url string) (*app.Service, error) {
		pg, err := store.NewPostgres(ctx, url, tenant)
		if err != nil {
			return nil, err
		}
		return app.New(pg, nil, []byte(secret)), nil
	}
	copied, err := open(os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("the restored copy: %w", err)
	}
	var live *app.Service
	if u := os.Getenv("RECORD_URL"); u != "" {
		if live, err = open(u); err != nil {
			return fmt.Errorf("the real database: %w", err)
		}
	}
	d, err := copied.CheckRestored(ctx, live, 100)
	if err != nil {
		return err
	}
	if live != nil {
		if err := live.KeepDrill(ctx, d); err != nil {
			return fmt.Errorf("the result was not kept: %w", err)
		}
	}
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	if err := e.Encode(d); err != nil {
		return err
	}
	if !d.OK {
		return fmt.Errorf("%d problems", len(d.Problems))
	}
	return nil
}
