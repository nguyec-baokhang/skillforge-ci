# Project Structure

Where code belongs in a Go CLI repository, and the rules that keep every line of logic under test.

## Layout

```text
forge/
├── cmd/forge/main.go            # Entry point
├── internal/
│   ├── cmd/                     # Cobra wiring ONLY — see contract below
│   │   ├── root.go
│   │   ├── <group>.go
│   │   └── <command>.go
│   ├── root/                    # Logic backing internal/cmd/root.go
│   └── <command>/               # Logic backing internal/cmd/<command>.go
├── pkg/                         # Shared across commands, unit tested
│   ├── output/                  # Stdout rendering (JSON, YAML, tables)
│   └── <domain>/
├── test/e2e/                    # Flat E2E tests per command
└── Makefile
```

## internal/cmd — Strict Contract

`internal/cmd` contains **only** Cobra wiring. This is the complete list of functions permitted in the package:

| Pattern | Purpose | Where |
|---------|---------|-------|
| `NewRootCmd() *cobra.Command` | Root command assembly | `root.go` only |
| `initConfig` / `bindFlags` / `initLogger` | Root lifecycle wiring | `root.go` only |
| `new<Command>Cmd() *cobra.Command` | Command metadata and flag registration | One per command file |
| `new<Command>CmdRun(cmd *cobra.Command, args []string) error` | Read flags, call `internal/<package>`, render output, log and return errors | One per command file |

For nested subcommands, concatenate the names in PascalCase:
`forge access-token create` → `newAccessTokenCreateCmd` and `newAccessTokenCreateCmdRun`.

Package-level flag variables (`var configureDelete bool`) and description constants (`const versionDesc = ...`) are permitted.

**Nothing else may appear in `internal/cmd`.** Specifically forbidden:

- Private helper functions of any kind
- A separate `run<Command>` core-logic function
- Utility, parsing, formatting, or rendering functions
- Types beyond the flag variables and description constants above

### Why the contract exists

`internal/cmd` has no `_test.go` files and is deliberately excluded from unit coverage reporting because E2E tests own this package. Any helper placed here is therefore **untested** — it is not reached by unit tests and not directly exercised by E2E. That is the exact failure mode this rule prevents.

### When the run function gets too complex

Do not extract a private helper into `internal/cmd`. Extract into `internal/<package>` instead.

The linters enabled in `.golangci.yml` will flag the threshold for you:

| Linter | Signals |
|--------|---------|
| `funlen` | Function is too long |
| `gocognit` | Cognitive complexity too high |
| `gocyclo` | Cyclomatic complexity too high |
| `cyclop` | Function and package complexity too high |

When one of these fires on a `new<Command>CmdRun`, that is the signal to create `internal/<command>` — not to split the function in place.

## `internal/<package>` — Command Logic

| Rule | Detail |
|------|--------|
| **Naming** | Named after the `internal/cmd` file it backs. `issues.go` → `internal/issues`, `sources.go` → `internal/sources`, `configure.go` → `internal/configure`. A `<group>_<action>.go` file is backed by the group's package: `issues_list.go` and `issues_show.go` → `internal/issues`, `access_token_create.go` → `internal/accesstoken` |
| **Exports** | Export only what `internal/cmd` calls. Everything else stays unexported |
| **Errors** | Always returned, never logged. No exceptions |
| **Output** | Return values for the command to render. A long-running operation that must stream progress may accept a `*slog.Logger` — see below |
| **Tests** | Table-driven unit tests covering every function, exported and unexported |

### When a package may hold a logger

Default to returning values. `Link` returns a `LinkResult` and `Inventory` returns rows plus warning strings, so their commands render the output.

A long-running installer or sync engine that streams per-item progress, warnings, and intermediate updates while work runs is the deliberate exception: buffering everything until completion would hide progress, so it may accept a `*slog.Logger`.

The test is whether output must appear **during** the operation. If it can be returned and printed after, return it. Errors are never part of this exception — they are returned in every case.

### Returning output instead of printing

A package that needs to surface a user-facing message returns it. The command renders it:

```go
// internal/issues
func List(ctx context.Context, opts ListOpts) ([]Row, []string, error) {
    // ... collects warnings instead of writing to stderr
    return rows, warnings, nil
}

// internal/cmd/issues_list.go
rows, warnings, err := issues.List(cmd.Context(), opts)
if err != nil {
    log.Error("listing issues", "err", err)
    return err
}
for _, warning := range warnings {
    log.Warn(warning)
}
```

### Errors are returned, never logged

The same rule applies to errors, and it is the one most often broken. Wrap for context and return; only `new<Command>CmdRun` calls `log.Error`:

```go
// internal/sources — wraps and returns
if err != nil {
    return Source{}, fmt.Errorf("checking existing source: %w", err)
}

// internal/cmd/sources_add.go — the only place that logs
source, err := sources.Add(cfgDir, opts)
if err != nil {
    log.Error("adding source", "err", err)
    return err
}
```

An error that is both logged and returned is reported to the user twice: once by the package and again by the command. The run function is the single point where an error becomes user-visible.

### Import collisions

Naming `internal/<package>` after the command file can collide with a `pkg` package of the same name. **Alias only in the files where both are actually imported** — Go rejects two imports sharing a package name, and that is the only reason to rename one:

```go
// internal/cmd/root.go — imports both, so one must be aliased
import (
    internalplugins "github.com/example/forge/internal/plugins"
    "github.com/example/forge/pkg/cliutil"
    "github.com/example/forge/pkg/plugins"
)
```

Do not apply an `internal*` prefix as a blanket convention. A command file that imports only `internal/plugins` uses it unaliased, and `internal/sources` is never aliased because no `pkg` package shares its name:

```go
// internal/cmd/plugins_list.go — only one plugins package here
import "github.com/example/forge/internal/plugins"

rows, warnings, err := plugins.Inventory(plugins.InventoryOpts{...})
```

Inside `internal/plugins` itself there is no collision — a package's own name is not in scope, so it imports `pkg/plugins` as plain `plugins`.

## `pkg/` — Shared Across Commands

`pkg/` holds functionality shared by **more than one command** in the CLI (`pkg/output`, `pkg/credentials`, `pkg/cliutil`, domain clients). Everything in `pkg/` must have 1-to-1 table-driven unit tests.

## Decision Table

| What is the code doing? | Where it goes |
|-------------------------|---------------|
| Declaring `Use`/`Short`/`Long`/`Example` and registering flags | `internal/cmd` — `new<Command>Cmd` |
| Reading flags, calling logic, rendering output, logging and returning errors | `internal/cmd` — `new<Command>CmdRun` |
| Logic for a single command or command group | `internal/<command>` |
| Logic shared by several commands in this CLI | `pkg/<domain>` |

## Package Naming

Never create packages named `util`, `common`, `shared`, or `helpers`. A package name describes what it provides. `pkg/cliutil` is the one accepted exception for shared Cobra CLI helpers.
