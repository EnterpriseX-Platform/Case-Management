package app

import (
	"context"
	"sync"
	"time"
)

// tenantCache keeps a value per tenant for a short time. Everything the
// service remembers between requests goes through it (or carries the tenant in
// its key), so one tenant's rules never apply to another.
type tenantCache[T any] struct {
	mu sync.Mutex
	m  map[string]cached[T]
}

type cached[T any] struct {
	at time.Time
	v  T
}

// get returns the tenant's value, loading it when it is older than ttl. When
// loading fails the last known value is used.
func (c *tenantCache[T]) get(tenant string, ttl time.Duration, load func() (T, error)) T {
	c.mu.Lock()
	e, ok := c.m[tenant]
	c.mu.Unlock()
	if ok && time.Since(e.at) < ttl {
		return e.v
	}
	v, err := load() // not under the lock: a slow tenant must not hold up the others
	if err != nil {
		return e.v
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]cached[T]{}
	}
	c.m[tenant] = cached[T]{time.Now(), v}
	return v
}

// last is the value kept, however old.
func (c *tenantCache[T]) last(tenant string) T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[tenant].v
}

// flush forgets a tenant's value after a change.
func (c *tenantCache[T]) flush(tenant string) {
	c.mu.Lock()
	delete(c.m, tenant)
	c.mu.Unlock()
}

// tkey is the tenant part of a key for in-process state.
func (s *Service) tkey(ctx context.Context, k string) string { return s.tenantOf(ctx) + "\x00" + k }
