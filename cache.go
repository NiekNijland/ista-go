package ista

import (
	"context"
	"strconv"
	"sync"
	"time"
)

// Cache is a minimal cache for parsed results and the session, keyed by string and storing
// JSON-shaped values (maps, slices, strings, numbers and booleans).
//
// Implement it on top of Redis, a file store or anything else. Failures should be swallowed: a
// broken cache must never break a request. The session (cookies and CSRF token) is stored here
// too, so treat the cache like a credential store.
type Cache interface {
	// Get returns the cached value, if present and not expired.
	Get(ctx context.Context, key string) (any, bool)
	// Set stores a value for ttl.
	Set(ctx context.Context, key string, value any, ttl time.Duration)
	// Delete removes a value.
	Delete(ctx context.Context, key string)
}

type memoryEntry struct {
	value     any
	expiresAt time.Time
}

// MemoryCache is a simple in-memory Cache that honours the time to live. It is safe for
// concurrent use.
type MemoryCache struct {
	clock   Clock
	mu      sync.Mutex
	entries map[string]memoryEntry
}

// NewMemoryCache creates an empty cache that measures time with the system clock.
func NewMemoryCache() *MemoryCache {
	return NewMemoryCacheWithClock(SystemClock{})
}

// NewMemoryCacheWithClock creates an empty cache that measures time with clock.
func NewMemoryCacheWithClock(clock Clock) *MemoryCache {
	return &MemoryCache{clock: clock, entries: make(map[string]memoryEntry)}
}

// String hides the entries, which can hold the session.
func (c *MemoryCache) String() string {
	return "ista.MemoryCache{entries: " + strconv.Itoa(c.Len()) + "}"
}

// GoString is the same as String.
func (c *MemoryCache) GoString() string {
	return c.String()
}

// Get returns the cached value, if present and not expired.
func (c *MemoryCache) Get(_ context.Context, key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}

	if !entry.expiresAt.After(c.clock.Now()) {
		delete(c.entries, key)

		return nil, false
	}

	return entry.value, true
}

// Set stores a value for ttl.
func (c *MemoryCache) Set(_ context.Context, key string, value any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[key] = memoryEntry{value: value, expiresAt: c.clock.Now().Add(ttl)}
}

// Delete removes a value.
func (c *MemoryCache) Delete(_ context.Context, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.entries, key)
}

// Has reports whether a non-expired entry exists for the key.
func (c *MemoryCache) Has(ctx context.Context, key string) bool {
	_, ok := c.Get(ctx, key)

	return ok
}

// Len returns the number of stored entries, including expired ones that were not read yet.
func (c *MemoryCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.entries)
}

type cacheStore struct {
	cache Cache
	ttl   time.Duration
}

func fetchCached[T any](ctx context.Context, store cacheStore, key string, hydrate func(map[string]any) (T, bool)) (T, bool) {
	var zero T

	if store.cache == nil {
		return zero, false
	}

	cached, ok := store.cache.Get(ctx, key)
	if !ok {
		return zero, false
	}

	object, isObject := cached.(map[string]any)
	if !isObject {
		return zero, false
	}

	return hydrate(object)
}

func (s cacheStore) store(ctx context.Context, key string, value map[string]any) {
	if s.cache != nil {
		s.cache.Set(ctx, key, value, s.ttl)
	}
}

func (s cacheStore) forget(ctx context.Context, key string) {
	if s.cache != nil {
		s.cache.Delete(ctx, key)
	}
}
