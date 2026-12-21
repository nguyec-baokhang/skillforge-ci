# API Development

Standard patterns for building HTTP API services in Go using the stdlib `net/http` package.

## Project Structure

```
myapp/
├── cmd/myapp/
│   └── main.go                  # Entry point — starts server, handles shutdown
├── internal/
│   ├── handlers/                # HTTP handler structs with method receivers
│   │   ├── api_handler.go
│   │   └── health_handler.go
│   ├── middleware/              # Composable middleware stack
│   │   ├── middleware.go        # Stack builder (CreateStack)
│   │   └── logging.go          # Request logging middleware
│   ├── router/                  # Route registration (stdlib ServeMux)
│   │   └── router.go
│   ├── server/                  # Server wrapper (Start, Shutdown, timeouts)
│   │   └── server.go
│   └── services/               # Business logic (domain-separated)
│       └── <domain>/
│           ├── service.go
│           └── service_test.go
├── pkg/                         # Reusable packages (shared across projects)
│   └── logger/
│       └── logger.go
├── test/
│   └── integration/            # Integration tests (not mocked)
│       ├── api_test.go
│       └── testdata/
├── Makefile
├── go.mod
└── go.sum
```

## Key Layers

| Layer | Location | Responsibility |
|-------|----------|---------------|
| Entry point | `cmd/myapp/main.go` | Logger init, env config, server creation, graceful shutdown |
| Server | `internal/server/` | Wraps `http.Server` with timeouts, applies middleware |
| Router | `internal/router/` | Route registration using `http.ServeMux` |
| Handlers | `internal/handlers/` | HTTP request/response handling, delegates to services |
| Middleware | `internal/middleware/` | Cross-cutting concerns (logging, auth, metrics) |
| Services | `internal/services/` | Business logic, separated from HTTP layer |
| Packages | `pkg/` | Reusable code (logger, shared types) |

## Router — stdlib ServeMux

Use Go's stdlib `http.ServeMux` with method-based routing (Go 1.22+). No third-party routers needed.

```go
func NewRouter() *http.ServeMux {
    router := http.NewServeMux()
    return RegisterRoutes(router)
}

func RegisterRoutes(router *http.ServeMux) *http.ServeMux {
    handler := handlers.APIHandler{}

    router.HandleFunc("POST /v1/validate", handler.HandleValidate)
    router.HandleFunc("GET /healthz", handler.HandleHealthz)

    return router
}
```

## Handlers — Struct-Based

Handlers are struct types with method receivers. Keep these responsibilities in
the handler:

- Parse and validate the HTTP request.
- Call the service layer.
- Map service errors to HTTP responses.
- Write the response and headers.

Delegate business logic to services.

```go
type APIHandler struct{}

func (h *APIHandler) HandleValidate(w http.ResponseWriter, r *http.Request) {
    // Parse request
    var req ValidateRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "invalid request body", http.StatusBadRequest)
        return
    }

    // Delegate to service
    result, err := myservice.Validate(req)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }

    // Write response
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusOK)
    json.NewEncoder(w).Encode(result)
}
```

## Server Wrapper

Wrap `http.Server` with middleware and all four safety timeouts:

```go
type Server struct {
    httpServer *http.Server
}

func New(addr string, handler http.Handler) *Server {
    stack := middleware.CreateStack(
        middleware.Logging,
    )
    return &Server{
        httpServer: &http.Server{
            Addr:         addr,
            Handler:      stack(handler),
            ReadHeaderTimeout: 5 * time.Second,
            ReadTimeout:  10 * time.Second,
            WriteTimeout: 30 * time.Second,
            IdleTimeout:  120 * time.Second,
        },
    }
}

func (s *Server) Start() error {
    return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
    return s.httpServer.Shutdown(ctx)
}
```

Outbound clients need the same discipline:

- Do not use `http.DefaultClient`, which has no timeout.
- Configure a finite timeout on an application-owned client.
- Inject a client when reusable code must let the application own timeout, retry, and transport policy.

```go
client := &http.Client{Timeout: 30 * time.Second}
```

Reusable packages should not silently choose retry, debug, or timeout policy.

## Middleware — Composable Stack

Use `func(http.Handler) http.Handler` for middleware:

- Middleware receives the next handler and returns a wrapped handler.
- The outermost wrapper runs first.
- Middleware should preserve request context and response behavior.

Compose with a stack builder:

```go
type Middleware func(http.Handler) http.Handler

func CreateStack(xs ...Middleware) Middleware {
    return func(next http.Handler) http.Handler {
        for i := len(xs) - 1; i >= 0; i-- {
            next = xs[i](next)
        }
        return next
    }
}
```

Logging middleware example:

```go
func Logging(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        wrapped := &wrappedWriter{ResponseWriter: w, statusCode: http.StatusOK}
        next.ServeHTTP(wrapped, r)
        slog.Info("request completed",
            slog.Int("status", wrapped.statusCode),
            slog.String("method", r.Method),
            slog.String("path", r.URL.Path),
            slog.Duration("duration", time.Since(start)),
        )
    })
}
```

## Graceful Shutdown

Graceful shutdown should follow this sequence:

1. Create a signal-aware context.
2. Start the server and observe startup errors through a channel.
3. On cancellation, create a fresh context with its own drain deadline.
4. Call `Shutdown` and report failures.
5. Ensure long-lived handlers observe `r.Context()`.

```go
func main() {
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer stop()

    // ... create server

    serverErr := make(chan error, 1)
    go func() {
        serverErr <- server.Start()
    }()

    select {
    case err := <-serverErr:
        if err != nil && !errors.Is(err, http.ErrServerClosed) {
            slog.Error("server failed", "error", err)
        }
    case <-ctx.Done():
        slog.Info("shutting down")

        shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
        defer cancel()

        if err := server.Shutdown(shutdownContext); err != nil {
            slog.Error("shutdown error", "error", err)
        }
    }
}
```

Use a fresh shutdown context because the signal context is already canceled.
Handlers for SSE, websockets, and other long-lived connections must observe
`r.Context()` so they can stop during the drain period.

## Rules Summary

1. **Use stdlib `net/http`** — No third-party routers (gin, chi, echo) unless explicitly justified
2. **Separate concerns** — Handlers handle HTTP, services handle business logic, packages are reusable
3. **Struct-based handlers** — Group related endpoints on a handler struct
4. **Composable middleware** — `func(http.Handler) http.Handler` signature, stack builder pattern
5. **Always set timeouts** — Read-header, Read, Write, and Idle timeouts on every server; finite timeouts on owned outbound clients
6. **Graceful shutdown** — Signal handling with context timeout
7. **Logger in `pkg/logger/`** — slog JSON logger, initialized in `cmd/main.go` via `init()`
