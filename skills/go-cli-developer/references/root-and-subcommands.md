# Root and Subcommands

Architecture patterns for standalone Cobra/Viper Go CLIs with constructor-based command-group wiring that leaves clean room for future plugin discovery.

## Standalone CLI Structure

Organize commands into top-level commands (`version`, `configure`) and domain command groups (`deploy`, `issues`, `config`) compiled into one binary:

```bash
forge version
forge issues list --status open
forge access-token create --expiry 24h
```

Each command group has a constructor (`new<Group>Cmd()`) that registers its own child commands via `c.AddCommand(...)`. `NewRootCmd()` composes the groups without knowing their internals.

## Root Command (`internal/cmd/root.go`)

Every CLI must implement `root.go` with these requirements:

### Required Elements

- `NewRootCmd() *cobra.Command` function (returning a fresh command tree so tests and callers never share global Cobra state)
- The CLI binary name as `Use` (e.g. `forge`)
- `Short` and `Long` descriptions of the CLI's purpose
- `PersistentPreRunE` — initializes `slog` logger (to `cmd.ErrOrStderr()`) and loads Viper config via `initConfig` and `bindFlags`
- `PersistentPostRun` — closes any optional log file handle cleanly
- Persistent flags for `--config`, `--log-level` (and/or `--verbose`)
- `newVersionCmd()` registered in `c.AddCommand(...)`
- `initConfig` function (loads `~/.<app>/config.yaml` with `env` prefix, never storing secrets)
- `bindFlags` function (binds persistent flags to Viper so flag → env → config precedence works cleanly)

```go
func NewRootCmd() *cobra.Command {
    root := &cobra.Command{
        Use:   "forge",
        Short: "Manage project deployments and workflows",
        Long:  "Forge is a standalone CLI for managing project releases, deployments, and issue workflows.",
        PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
            if err := initConfig(cfgFile); err != nil {
                return fmt.Errorf("loading config: %w", err)
            }
            bindFlags(cmd)
            l, cleanup, err := initLogger(cmd.ErrOrStderr(), logLevel, logFile)
            if err != nil {
                return fmt.Errorf("initializing logger: %w", err)
            }
            log = l
            closeLog = cleanup
            return nil
        },
        PersistentPostRun: func(_ *cobra.Command, _ []string) {
            if closeLog != nil {
                _ = closeLog()
            }
        },
    }

    root.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.forge/config.yaml)")
    root.PersistentFlags().StringVar(&logLevel, "log-level", "info", "log level (debug, info, warn, error)")
    root.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable debug logging")

    root.AddCommand(
        newVersionCmd(),
        newIssuesCmd(),
        newDeployCmd(),
    )
    return root
}
```

## Command Grouping (`internal/cmd/<group>.go`)

Command groups represent domain feature areas and encapsulate related subcommands:

- Filename matches the group: `issues.go` for `issues`, `access_token.go` for `access-token`
- Function naming: `new<GroupName>Cmd()` (e.g. `newIssuesCmd`)
- Include `Use`, `Short`, and `Long` descriptions
- Register all child commands via `c.AddCommand(...)`
- Put each child command in its own file (`issues_list.go`, `issues_show.go`)

## Command Definitions (`internal/cmd/<command>.go`)

Individual command files follow a consistent structure:

- One file per command in `internal/cmd/`
- Filename matches command name in snake_case: `access_token_create.go` for `access-token create`
- Function naming: `new<CommandName>Cmd()` and `new<CommandName>CmdRun(cmd *cobra.Command, args []string) error`
- `RunE` points to `new<CommandName>CmdRun` using the strict two-function pattern

## Entry Point (`cmd/<app>/main.go`)

Keep `main.go` minimal — construct the root command, execute it with `signal.NotifyContext`, and exit non-zero on error:

```go
package main

import (
    "context"
    "os"
    "os/signal"
    "syscall"

    "github.com/example/forge/internal/cmd"
)

func main() {
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer stop()

    if err := cmd.NewRootCmd().ExecuteContext(ctx); err != nil {
        os.Exit(1)
    }
}
```

## Directory Structure

```text
forge/
├── cmd/
│   └── forge/
│       └── main.go              # Entry point
├── internal/
│   ├── cmd/
│   │   ├── root.go              # Root command (NewRootCmd, initConfig, bindFlags)
│   │   ├── <group>.go           # Command-group wiring
│   │   ├── <command>.go         # Individual commands
│   │   └── version.go           # Version command
│   └── <command>/               # Unit-tested domain logic per command/group
├── pkg/
│   ├── output/                  # Stdout rendering (JSON, YAML, tables)
│   └── <domain>/                # Reusable CLI packages
├── test/
│   └── e2e/                     # Flat E2E tests mirroring internal/cmd
│       ├── main_test.go
│       ├── <command>_test.go
│       └── testdata/
├── .goreleaser.yaml
├── CHANGELOG.md
├── Makefile
└── go.mod
```

## Designing for Future Plugin Discovery

Even in a single-binary CLI, keeping three boundaries clean makes adding `PATH`-based external subcommands (`<app>-<plugin>`, similar to `git` or `kubectl`) straightforward later:

1. **Constructor-based root assembly** — `NewRootCmd()` returns a fresh `*cobra.Command` rather than mutating a package-level `rootCmd`, so discovered plugin proxy commands can be attached dynamically during construction.
2. **Self-contained command groups** — each `new<Group>Cmd()` owns its flags and children without reaching into sibling groups.
3. **Namespaced configuration** — store group settings under their own YAML key (e.g. `issues.default_repo`, `deploy.region`) in `~/.<app>/config.yaml` so future external plugins can read their own namespace without collisions.
