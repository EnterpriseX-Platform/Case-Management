package engine

import "context"

type appKey struct{}

// WithApp says which app the work in this context belongs to ("" = none).
func WithApp(ctx context.Context, app string) context.Context {
	return context.WithValue(ctx, appKey{}, app)
}

// AppOf returns the app of the context.
func AppOf(ctx context.Context) string { s, _ := ctx.Value(appKey{}).(string); return s }
