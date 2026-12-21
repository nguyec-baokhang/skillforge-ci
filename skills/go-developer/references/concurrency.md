# Concurrency

Use concurrency to express independent work, not to hide control flow. Start with the simplest sequential implementation and introduce goroutines when the work can overlap or must remain responsive. Every goroutine needs an obvious owner and a visible way to stop, finish, or be joined.

**Anti-Pattern:** Heavy, static Worker Pools. Go's scheduler is incredibly efficient; you don't need to manually manage pools of workers like OS threads in other languages.

## Defaults

- Prefer synchronous code until concurrency provides a real benefit.
- Give every goroutine an owner, an exit condition, and an observation or join
  path.
- Use channels to transfer ownership and coordinate events.
- Use mutexes for small, local critical sections when they are clearer than a
  channel protocol.
- Bound work when downstream services, memory, or file descriptors require it.
- Every `go func()` must have a clear exit condition, usually governed by a `context.Context` or a closed channel.

## Bounded Concurrency

To limit concurrency, use `errgroup` with `SetLimit`. Don't hand-roll a semaphore channel or a rigid worker pool when this exists.

```go
func FetchAll(ctx context.Context, urls []string, maxConcurrent int) error {
    g, ctx := errgroup.WithContext(ctx)
    g.SetLimit(maxConcurrent)

    for _, url := range urls {
        g.Go(func() error {
            return fetch(ctx, url)
        })
    }

    return g.Wait()
}
```

Loop variables are per-iteration since Go 1.22 — never emit the old `url := url` capture line.
When you don't need error propagation, `sync.WaitGroup.Go` (Go 1.25) removes the Add/Done boilerplate:

```go
var wg sync.WaitGroup
for _, url := range urls {
    wg.Go(func() { process(url) })
}
wg.Wait()
```

## Periodic Background Work

For any recurring task — cache sweeps, health checks, metric flushes — govern the
goroutine with a `context.Context` so it has a visible stop condition, and stop
the ticker to release its resources.

```go
func startPeriodicTask(ctx context.Context, interval time.Duration, task func()) {
    go func() {
        ticker := time.NewTicker(interval)
        defer ticker.Stop()
        for {
            select {
            case <-ticker.C:
                task()
            case <-ctx.Done():
                return
            }
        }
    }()
}
```

Cancel the passed context when the owning component shuts down so the goroutine
exits instead of leaking for the life of the process.