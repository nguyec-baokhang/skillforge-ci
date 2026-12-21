# Logging

Standardized logging pattern using Go's `log/slog`.

## Logger Package

Each application should have a `pkg/logger` package that configures slog with JSON output and environment-based log levels:

```go
package logger

import (
    "log/slog"
    "os"
    "strings"
)

// NewLogger creates a structured JSON logger configured by the LOG_LEVEL
// environment variable. Supported levels: debug, info (default), warn, error.
// Debug level enables source file/line information.
func NewLogger() *slog.Logger {
    opts := slog.HandlerOptions{}
    level := strings.ToLower(os.Getenv("LOG_LEVEL"))
    switch level {
    case "debug": // Level -4
        opts.Level = slog.LevelDebug
        opts.AddSource = true
    case "info": // Level 0
        opts.Level = slog.LevelInfo
    case "warn": // Level 4
        opts.Level = slog.LevelWarn
    case "error": // Level 8
        opts.Level = slog.LevelError
    default:
        // Missing or invalid log level defaults to info
        opts.Level = slog.LevelInfo
    }
    return slog.New(slog.NewJSONHandler(os.Stdout, &opts))
}
```

## Initialization

Set the default logger in `cmd/main.go` using an `init` function:

```go
package main

import (
    "log/slog"

    "myapp/pkg/logger"
)

func init() {
    log := logger.NewLogger()
    slog.SetDefault(log)
}
```

## Usage

Use `slog` throughout the application layer (`cmd/`, `internal/cmd/`). Packages return errors and never log directly.

```go
slog.Info("starting server", "port", cfg.Port)
slog.Error("failed to connect", "error", err)
slog.Debug("processing request", "id", requestID)
slog.Warn("deprecated endpoint called", "path", r.URL.Path)
```

## Rules

1. **Packages never log** — Only the application layer (cmd/, internal/cmd/) uses slog. Packages return errors and let the consumer decide how to log.
2. **JSON output** — All logs are structured JSON for machine parsing and log aggregation.
3. **LOG_LEVEL controls verbosity** — `debug`, `info` (default), `warn`, `error`.
4. **Debug includes source** — `AddSource: true` when debug level is set, adding file/line info.
5. **One logger per application** — Initialize once in `init()`, use `slog` package-level functions everywhere else.
