# Caching

For in-process TTL caching, start with a small stdlib generic `sync.RWMutex` cache (`Cache[K comparable, V any]`) that spawns no background goroutines. When you need size-bounded eviction (LRU/LFU), use `github.com/hashicorp/golang-lru/v2`.

## Stdlib Generic TTL Cache

A focused, concurrency-safe TTL cache takes ~50 lines of stdlib Go with zero external dependencies and no hidden goroutines:

```go
package cache

import (
    "sync"
    "time"
)

type entry[V any] struct {
    value     V
    expiresAt time.Time
}

// Cache is a concurrency-safe generic in-memory TTL cache with lazy expiry.
type Cache[K comparable, V any] struct {
    mu      sync.RWMutex
    entries map[K]entry[V]
    now     func() time.Time
}

// New constructs an empty Cache using time.Now for expiry checks.
func New[K comparable, V any]() *Cache[K, V] {
    return &Cache[K, V]{
        entries: make(map[K]entry[V]),
        now:     time.Now,
    }
}

// Set stores value under key until expiresAt.
// If expiresAt is not in the future, any existing entry for key is removed and nothing is stored.
func (c *Cache[K, V]) Set(key K, value V, expiresAt time.Time) {
    c.mu.Lock()
    defer c.mu.Unlock()
    if !expiresAt.After(c.now()) {
        delete(c.entries, key)
        return
    }
    c.entries[key] = entry[V]{value: value, expiresAt: expiresAt}
}

// Get returns the cached value for key if present and unexpired.
// Expired entries are removed lazily after safely upgrading from RLock to Lock.
func (c *Cache[K, V]) Get(key K) (V, bool) {
    c.mu.RLock()
    e, ok := c.entries[key]
    expired := ok && !e.expiresAt.After(c.now())
    c.mu.RUnlock()

    if !ok {
        var zero V
        return zero, false
    }
    if !expired {
        return e.value, true
    }

    // Re-check under the write lock in case another goroutine refreshed the entry.
    c.mu.Lock()
    if cur, exists := c.entries[key]; exists && !cur.expiresAt.After(c.now()) {
        delete(c.entries, key)
    }
    c.mu.Unlock()

    var zero V
    return zero, false
}

// Delete removes key from the cache.
func (c *Cache[K, V]) Delete(key K) {
    c.mu.Lock()
    defer c.mu.Unlock()
    delete(c.entries, key)
}

// DeleteExpired removes all entries whose expiry time has passed.
func (c *Cache[K, V]) DeleteExpired() {
    now := c.now()
    c.mu.Lock()
    defer c.mu.Unlock()
    for k, e := range c.entries {
        if !e.expiresAt.After(now) {
            delete(c.entries, k)
        }
    }
}
```

Injecting `now func() time.Time` as a struct field lets unit tests control expiry deterministically without `time.Sleep` and stay safe under `t.Parallel()`.

## Basic Usage

`Cache[K, V]` is generic. The key type must be `comparable`; the value type is unrestricted.

```go
tokens := cache.New[string, string]()

tokens.Set("project-a", accessToken, expiresAt)

token, ok := tokens.Get("project-a")
if !ok {
    // cache miss — fetch a fresh token
}
```

`Set` with an `expiresAt` that is not in the future removes any existing entry and stores nothing. `Get` returns a miss for expired entries and removes them lazily.

## Composite Keys

When you need more than one dimension in the key, use a struct rather than a formatted string. A comparable struct is a single map lookup with no allocation, and the compiler enforces field types.

```go
type tokenKey struct {
    projectID string
    requestor string
}

tokens := cache.New[tokenKey, string]()
tokens.Set(tokenKey{projectID: "proj-1", requestor: "svc-a"}, token, expiresAt)

value, ok := tokens.Get(tokenKey{projectID: "proj-1", requestor: "svc-a"})
```

Do not use `fmt.Sprintf("%s|%s", ...)` composite keys — struct keys are safer and faster.

## Expiry Cleanup

`Get` only evicts the exact key it is called with. If a key is set and then never queried again — a per-request ID, a per-session token, any key tied to something that may stop coming back — nothing ever calls `Get` on it, so it stays in the map forever even after it expires. Lazy eviction only reclaims memory for keys that get re-requested; it does nothing for orphaned keys.

This only matters for caches with an unbounded or growing key cardinality. A small, fixed keyspace (a handful of project IDs, for example) is naturally bounded and gets cleaned up by ordinary `Get` traffic — it does not need proactive cleanup.

For caches that do accumulate orphaned keys, call `DeleteExpired` periodically from a `ctx`-governed goroutine — see `references/concurrency.md`'s Periodic Background Work section for the ticker pattern:

```go
startPeriodicTask(ctx, cleanupInterval, func() { tokens.DeleteExpired() })
```

Only add this if your use case actually accumulates orphaned entries — most short-lived or low-cardinality caches do not need it. Never start a hidden background goroutine inside `cache.New`.

## Ownership

`Cache` is caller-owned. Create one instance per logical scope (per service, per test) via a constructor. Do not use a package-level global or a `GetInstance()` singleton — those create shared state and break parallel tests.

```go
// Good — constructor-injected, testable
type TokenService struct {
    cache *cache.Cache[tokenKey, string]
}

func NewTokenService() *TokenService {
    return &TokenService{cache: cache.New[tokenKey, string]()}
}

// Bad — global singleton, untestable
var globalCache = cache.New[tokenKey, string]()
```

## Size-Bounded Eviction

The stdlib TTL cache above has no maximum entry count. When you need a hard cap on memory with LRU eviction (with or without TTL), use `github.com/hashicorp/golang-lru/v2` (`expirable.NewLRU` for TTL + size bound, or `lru.New` for size bound only) rather than hand-rolling a doubly linked list.

## Concurrency

`Cache` protects its own internal state. It does **not** protect mutable data reached through stored pointer, map, or slice values — if callers mutate a stored struct after `Set`, they must coordinate that access themselves.

Never call `delete(c.entries, key)` while holding only `RLock` — that is a data race. Always release `RLock`, acquire `Lock`, and re-check expiry before deleting.

## Common Mistakes

| Mistake | Fix |
|---------|-----|
| String-formatted composite key (`fmt.Sprintf`) | Use a comparable struct key |
| Package-level global cache | Inject via constructor; one instance per scope |
| Calling `delete` on the map inside an `RLock` | Release `RLock`, acquire `Lock`, and re-check before deleting |
| Spawning an unmanaged goroutine inside `cache.New` | Keep expiry lazy; only run `ctx`-governed `DeleteExpired` for unbounded keyspaces |
| Storing a pointer and mutating it after `Set` | Store a value copy, or synchronize external mutations |
| Hand-rolling an LRU list for bounded caches | Use `github.com/hashicorp/golang-lru/v2` |
