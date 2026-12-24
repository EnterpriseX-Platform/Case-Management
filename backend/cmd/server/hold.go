package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// setHold is "cm hold <why>" and "cm release <why>", for DATABASE_URL.
func setHold(ctx context.Context, on bool, why string) error {
	secret := os.Getenv("CALLBACK_SECRET")
	if os.Getenv("DATABASE_URL") == "" || secret == "" {
		return fmt.Errorf("DATABASE_URL and CALLBACK_SECRET are needed")
	}
	if strings.TrimSpace(why) == "" {
		return fmt.Errorf("say why, for the audit trail")
	}
	pg, err := store.NewPostgres(ctx, os.Getenv("DATABASE_URL"), os.Getenv("TENANT"))
	if err != nil {
		return err
	}
	return app.New(pg, nil, []byte(secret)).HoldAll(ctx, on, why)
}
