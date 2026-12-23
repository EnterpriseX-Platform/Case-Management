package store

import "context"

// SchemaLevel is the number of the last migration the database has. A program
// that brings fewer starts all the same: Migrate only adds what is missing.
type SchemaLevel interface {
	SchemaLevel(ctx context.Context) (int, error)
}

func (p *Postgres) SchemaLevel(ctx context.Context) (int, error) {
	var n int
	return n, p.q(ctx).QueryRow(ctx, `SELECT coalesce(max(no),0) FROM cm_migration`).Scan(&n)
}
