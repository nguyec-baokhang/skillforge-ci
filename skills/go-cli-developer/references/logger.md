# Logging and Output

Use a **stdlib-first dual-stream model** for Go CLIs: level-gated diagnostics go to `stderr` via `log/slog`, and un-gated user/machine data goes to `stdout` via `pkg/output`. Never mix diagnostic logs into `stdout`, which breaks `| jq`, pipes, and shell scripts.

## Initialization

Initialize the package-level logger in `internal/cmd` with `slog.DiscardHandler` (never `nil`), so any code path invoked before `PersistentPreRunE` never panics:

```go
var (
    log      = slog.New(slog.DiscardHandler)
    closeLog func() error
)
```

Configure the real logger in `PersistentPreRunE` writing to `cmd.ErrOrStderr()` (plus an optional redacted log file), and close the file handle in `PersistentPostRun`:

```go
func initLogger(stderr io.Writer, levelStr, logFilePath string) (*slog.Logger, func() error, error) {
    level, err := parseLogLevel(levelStr)
    if err != nil {
        return nil, nil, err
    }

    var sink io.Writer = stderr
    var closer func() error

    if logFilePath != "" {
        f, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
        if err != nil {
            return nil, nil, fmt.Errorf("opening log file: %w", err)
        }
        sink = io.MultiWriter(stderr, newRedactingWriter(f))
        closer = f.Close
    }

    handler := slog.NewTextHandler(sink, &slog.HandlerOptions{
        Level:     level,
        AddSource: level <= slog.LevelDebug,
    })
    return slog.New(handler), closer, nil
}
```

If an optional log file is enabled, pass writes through a redacting writer to strip tokens, passwords, and authorization headers before they hit disk, and create the file with `0o600` permissions.

## Level Methods — Write to `stderr`

Diagnostics are gated by `--log-level` (default: `info`).

| Level | Use case | Extra features |
|-------|----------|----------------|
| `debug` | Development and troubleshooting | Source file and line (`AddSource: true`) |
| `info` | General status and progress (default) | — |
| `warn` | Recoverable warnings (deprecation, missing optional config) | — |
| `error` | Command failures logged in `new<Command>CmdRun` | — |

```go
log.Debug("resolved config", "path", cfgPath)
log.Info("deploying release", "name", name)
log.Warn("config key is deprecated", "key", key)
log.Error("command failed", "err", err)
```

```bash
# Change diagnostic log level at runtime
forge deploy --log-level debug
```

## Data Output (`pkg/output`) — Write to `stdout`

Data output methods are **not** level-gated — they always write to `cmd.OutOrStdout()`. Use them for every payload a user or downstream script consumes.

### Structured output

| Helper | Signature | Output |
|--------|-----------|--------|
| `PrintJSON` | `PrintJSON(w io.Writer, v any) error` | Indented JSON (`json.NewEncoder`) |
| `PrintYAML` | `PrintYAML(w io.Writer, v any) error` | YAML (`github.com/goccy/go-yaml`) |

### Table output

Use `text/tabwriter` for standard aligned tables, and a width-aware flex table helper when columns must adapt to terminal width (`golang.org/x/term.GetSize`):

| Helper | Signature | Use when |
|--------|-----------|----------|
| `PrintTable` | `PrintTable(w io.Writer, headers []string, rows [][]string) error` | Simple aligned tables with `text/tabwriter` |
| `PrintFlexTable` | `PrintFlexTable(w io.Writer, columns []Column, rows [][]string, opts TableOpts) error` | Per-column constraints, flex sizing, width-aware truncation |

### `TableOpts` and `Column` types

```go
// TableOpts configures table layout and total width budget.
type TableOpts struct {
    MinWidth   int
    TableWidth int // terminal width budget for flex column distribution; 0 disables flex truncation
    Padding    int // spaces between columns (default 2)
}

// Column describes a single table column's header and width constraints.
type Column struct {
    Header   string
    MinWidth int
    MaxWidth int  // 0 means no cap
    Flex     bool // expands to fill remaining space after fixed columns
}
```

### Table selection guide

- **`PrintTable`** — default choice for small, fixed-width tables.
- **`PrintFlexTable`** — when a description or title column should flex to fill available terminal width; pass `opts.TableWidth` (from terminal width or a sensible fallback like `120`) so the helper distributes remaining width and truncates overflow with `"..."` (only when `MaxWidth > 3`).

## Child-Process Output

Follow `go-developer`'s `references/command-execution.md` for every subprocess call:

- **Programmatic output** (JSON, version strings, machine-parsed output): capture in a `bytes.Buffer` via `cmd.Stdout = &buf`.
- **User-facing progress output** (build logs, `terraform plan`, `docker push`): stream to `cmd.ErrOrStderr()` (or a line-logging `io.Writer` adapter backed by `slog` at `debug` or `info` that retains a bounded buffer to replay on error). Never hardcode `os.Stdout` inside a package, which bypasses `--log-level` and corrupts structured `stdout` output (`-o json`).
- **Reporting a failed command**: prefer passing credentials via `cmd.Env` (extending `os.Environ()`). If you include a rendered command line in an error or log message, redact sensitive flags first — never format raw `args` containing credentials into an error or log. Name the workflow stage alongside the redacted command.
