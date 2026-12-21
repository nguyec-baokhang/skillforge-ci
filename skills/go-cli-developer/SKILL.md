---
description: "Development conventions for standalone Go CLI applications built with Cobra and Viper. Covers project structure and the internal/cmd contract, Cobra command structure, the two-function RunE pattern, when to extract logic into internal/<command> vs pkg/, test coverage requirements (flat E2E for every command and flag, 1-to-1 table-driven unit tests for internal/<command> and pkg/), root and command-group wiring ready for future plugin discovery, 4-tier credential resolution, dual-stream slog/output I/O, GoReleaser publishing, and CHANGELOG.md release practices. Always co-activates with go-developer for shared Go conventions. Trigger on: Go CLI development, cobra command, new CLI command, RunE, CLI Go code, building CLI commands, internal/cmd, where does this code go, helper function placement, test coverage, e2e coverage, CLI architecture, new subcommand, E2E test CLI, GoReleaser."
metadata:
  version: 0.1.0
name: go-cli-developer
---

# Go CLI Development

Development conventions for standalone Go CLI applications built with Cobra and Viper. For shared Go conventions (structs, interfaces, errors, testing, logging, context, HTTP clients, command execution), see the `go-developer` skill which co-activates with this one.

## Architecture

Target a **standalone single-binary Cobra/Viper CLI** organized by domain command groups (`forge deploy`, `forge config`, `forge issues`). Wire the root command through `NewRootCmd()` and assemble each command group via its own constructor (`new<Group>Cmd()`) with namespaced Viper configuration keys. Keeping group constructors and configuration self-contained leaves clean room to add external multi-binary plugin discovery later without rewriting existing commands.

> Read `references/root-and-subcommands.md` for `root.go` requirements, command-group routing, `main.go` entry-point structure, and designing for future plugin discovery.

## Cobra Command Requirements

Apply Cobra requirements in this order:

1. Include all five required fields: `Use`, `Short`, `Long`, `Example`, and `RunE`.
2. When arguments are expected, use Cobra's argument validation helpers.
3. Use `references/cobra-patterns.md` for full wiring examples.

| Field | Rule |
|-------|------|
| `Use` | Command syntax in dash-case |
| `Short` | Brief description for summaries |
| `Long` | Detailed explanation |
| `Example` | **Multiple** examples of common use cases |
| `RunE` | Points to the RunE handler function |

When arguments are expected, use `ValidArgs` and `Args` instead of manually checking `len(args)` inside the run function. If `ValidArgs` are used, route via a `switch` statement.

Choose between an action argument and nested subcommands from the requested syntax:

| Syntax | Build |
|--------|-------|
| A fixed choice of actions: `issues <list\|show>`, `access-token ACTION` | One command with `Args: cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs)`, `ValidArgs`, and a `switch` on `args[0]`. A flag only one action uses is declared on the command and checked in that action's case. E2E tests include an invalid-action Negative case |
| Each action is its own command path with its own flags: `access-token create --expiry 24h` | One file and one `new<Path>Cmd`/`new<Path>CmdRun` pair per subcommand, registered with `c.AddCommand()` on the parent |

> Read `references/cobra-patterns.md` for full examples of command creation, arguments, and output.

## Two-Function RunE Pattern

Every command is **exactly two functions in `internal/cmd`**, and nothing else.
No exceptions, even for simple commands.

### 1. Command Constructor — Cobra metadata and flags

**Naming:** `new<Command>Cmd`. Example: `newVersionCmd`, `newDeployCmd`.

Declares `Use`, `Short`, `Long`, `Example`, `RunE`, and registers flags. Nothing else.

### 2. RunE Handler — reads flags, calls logic, reports errors

**Naming:** `new<Command>CmdRun` (NOT `RunE` suffix). Example: `newDeployCmdRun`, `newVersionCmdRun`.

For **nested subcommands**, concatenate all subcommand names in PascalCase:
`forge access-token create` → `newAccessTokenCreateCmd` and `newAccessTokenCreateCmdRun`.

**Signature:** Always accept `cmd *cobra.Command` as a **named parameter** (never `_`) because `cmd.SilenceErrors` must be set and `cmd.OutOrStdout()` / `cmd.Context()` are accessed through it.

**Mandatory steps in order:**

| # | Step | Required | Code |
|---|------|----------|------|
| 1 | Silence errors | **ALWAYS** | `cmd.SilenceErrors = true` |
| 2 | Resolve credentials / inputs | If command calls authenticated APIs | Resolve via 4-tier precedence (flag → env → keyring → TTY prompt) |
| 3 | Do the work | **ALWAYS** | Inline if trivial, or call `internal/<command>` when complex |
| 4 | Render output | When command returns data | Write to `cmd.OutOrStdout()` via `pkg/output` |
| 5 | Log and return error | **ALWAYS** (when `err != nil`) | `log.Error("...", "err", err)` then `return err` |

**Template:**

```go
func new<Command>CmdRun(cmd *cobra.Command, args []string) error {
    cmd.SilenceErrors = true

    result, err := <command>.Do(cmd.Context(), args...)
    if err != nil {
        log.Error("command failed", "err", err)
        return err
    }
    if err := output.PrintJSON(cmd.OutOrStdout(), result); err != nil {
        log.Error("rendering output", "err", err)
        return err
    }
    return nil
}
```

### No third function

Do **not** add a `run<Command>` core-logic function or any private helper to `internal/cmd`. That package is excluded from unit coverage, so anything placed there is untested. When the run handler trips `funlen`, `gocognit`, `gocyclo`, or `cyclop`, extract the logic into `internal/<command>` where it gets table-driven unit tests.

### Error logging happens only in the run function

`new<Command>CmdRun` is the **only** place `log.Error` is called, and it is the one function allowed to call it more than once — once per error return.

Everything the run function calls — `internal/<package>`, `pkg/` — **returns errors and never logs them**. A logged-and-returned error is reported twice. Wrap for context with `fmt.Errorf("...: %w", err)` and let the run function surface it.

> Read `references/project-structure.md` for the full `internal/cmd` contract, the `internal/<package>` rules, and when to use `pkg/`.
> Read `references/cobra-patterns.md` for full examples of command creation, arguments, and logging.

## Flag Precedence

Values are resolved in this order:

1. **CLI flags** (highest priority) — `forge deploy --token <token>`
2. **Environment variables** — `FORGE_TOKEN=<token>`
3. **Cross-platform OS keyring** — macOS Keychain, Linux Secret Service (`libsecret`) or `pass`, Windows Credential Manager
4. **Interactive TTY prompt** (lowest priority)

A credential implements all four steps.
When the flag, environment variable, and OS keyring are all empty, prompt interactively on a TTY instead of immediately failing.
Return an error only when no terminal is attached (e.g. CI / piped stdin), and name the flag and environment variable in the error message.

Use CLI flags for temporary overrides, environment variables for session-wide or CI values, the OS keyring for persistent secrets, and `~/.<app>/config.yaml` for non-credential settings only.

## Project Structure

```text
<app>/
├── cmd/<app>/main.go            # Entry point
├── internal/
│   ├── cmd/                     # Cobra wiring ONLY — constructor + run per command
│   │   ├── root.go              # Root command (NewRootCmd, initConfig, bindFlags)
│   │   ├── <group>.go           # Command-group wiring
│   │   └── <command>.go         # Individual command definitions
│   └── <command>/               # Logic backing internal/cmd/<command>.go (unit tested)
├── pkg/                         # Shared across commands (unit tested)
│   ├── output/                  # Stdout rendering (JSON, YAML, tables)
│   └── <domain>/
├── test/e2e/                    # E2E tests (run compiled binary)
│   ├── main_test.go             # TestMain builds binary once; shared runCLI helper
│   ├── <command>_test.go        # Flat, mirroring internal/cmd file for file
│   └── testdata/
├── .goreleaser.yaml
├── CHANGELOG.md
└── Makefile
```

Three rules govern placement:

| Rule | Detail |
|------|--------|
| `internal/cmd` is Cobra wiring only | Exactly `new<Command>Cmd` and `new<Command>CmdRun` per command. No helpers — the package is excluded from unit coverage, so helpers there are untested |
| Complex logic goes to `internal/<command>` | Named after the command file it backs; a `<group>_<action>.go` file is backed by the group's package (`issues_list.go` → `internal/issues`). Never logs or prints — returns values and errors for the command to render |
| `pkg/` is for code shared across commands | Reusable CLI packages (`pkg/output`, `pkg/credentials`, `pkg/cliutil`). Everything in `pkg/` must have 1-to-1 table-driven unit tests |

> Read `references/project-structure.md` for the complete `internal/cmd` function list, extraction triggers, import-collision handling, and the placement decision table.

## Logging and Output

Use a **stdlib-first dual-stream I/O model** so machine-readable stdout is never polluted by diagnostics:

- **Diagnostics → `stderr` via `log/slog`**: initialize the package-level logger in `internal/cmd` to `slog.New(slog.DiscardHandler)` (never `nil`). Configure it in `PersistentPreRunE` from `--log-level` (`debug`, `info`, `warn`, `error`) writing to `cmd.ErrOrStderr()`, with an optional redacted log file closed in `PersistentPostRun`.
- **Data output → `stdout` via `pkg/output`**: un-gated helpers (`PrintJSON`, `PrintYAML`, `PrintTable`, `PrintFlexTable`) writing to `cmd.OutOrStdout()`. Use them for every payload a user or script consumes.
- **Child-process output**: buffer output the **program** parses in a `bytes.Buffer`; stream output a **user** reads to `cmd.ErrOrStderr()` or a logger writer (never hardcode `os.Stdout`). Redact sensitive flag values before logging or reporting any command line.

> Read `references/logger.md` for the `slog` initialization pattern, `pkg/output` helpers (`TableOpts`/`Column`, width-aware truncation), and child-process output handling.

## Config File

The CLI uses `~/.<app>/config.yaml` for persistent non-credential settings via Viper. **Credentials are never stored in the config file** — they are managed exclusively through the 4-tier credential resolution order (flags, environment variables, OS keyring, interactive TTY prompt). Namespace command-group keys cleanly in YAML so groups do not collide.

## Testing

Coverage is split across two layers with no overlap and no gap:

| Layer | Covered by |
|-------|-----------|
| `internal/cmd` | E2E tests — this package is excluded from unit coverage |
| `internal/<package>` and `pkg/` | Table-driven unit tests, every function, exported and unexported |

`make unit-test` must run `./pkg/... ./internal/...` (excluding `internal/cmd` from unit coverage reporting).

### Unit tests: one test function per tested function, always table-driven

`func foo()` is tested by `TestFoo` and by nothing else, and `TestFoo` drives its cases from a `testCases` slice iterated with `t.Run`. A second `Test*` function for an already-tested function is always wrong — the cases belong in the existing table. So is a test that uses longhand `t.Run` subtests without a table, and so is a test function covering several functions at once (`TestSetGetDelete` → `TestSet`, `TestGet`, `TestDelete`).

Use a table even for a single case; varying setup or assertions belong in table fields (`setup func(t *testing.T, dir string)`), not in new functions.

### E2E tests: flat, binary-driven, every command and flag

**E2E must cover every command in `internal/cmd`, and every flag on it** — default invocation, long form, shorthand, behavior-changing values, and a `Negative` case per failure mode.

- `test/e2e/` is flat and file-for-file identical to `internal/cmd`: `internal/cmd/configure.go` → `test/e2e/configure_test.go`
- Compile the binary once in `test/e2e/main_test.go` (`TestMain`) and execute it via a shared `runCLI` helper using `os/exec.CommandContext` with isolated `t.TempDir()` config/home directories
- One table-driven `Test<Command>` per command with clean Go table fields: `name` (with `Positive - ` or `Negative - ` prefix), `args []string`, `wantExit int`, `wantStdout`, and `wantStderr`
- Ordered `[]string` assertions match in output sequence; use an `AnyOrder` helper only when output order is genuinely nondeterministic

> Read `references/cli-testing.md` for the coverage contract, the new-command checklist, unit-test seams, and full `TestMain` + E2E examples.

## Reviewing CLI Code

ALWAYS run the reviewer (`agents/reviewer.md`) after completing any Go CLI code change. Review only the files the user changed or asked you to review; within those files, check every applicable rule, not only the symptoms the requester reports.

Check these in particular when the file is in scope:

- **`root.go`** — every Required Element in `references/root-and-subcommands.md` § Root Command, including `Long` description, `--config` / `--log-level` persistent flags, and `newVersionCmd`. Credentials are never read from the config file (`viper.GetString("password")` is a finding)
- **`internal/cmd`** — only the two functions per command. Any other function (region resolution, row conversion, formatting) moves to `internal/<package>` with its own 1-to-1 table-driven unit test
- **Imports** — an alias is needed only when two imported packages share a name (`references/project-structure.md` § Import collisions). `internal/plugins` importing `pkg/plugins` needs no alias, because a package's own name is not in scope inside it
- **Corrected files** — when a fix adds, moves, or changes a function in `internal/<package>` or `pkg/`, the corrected files include that function's table-driven unit test

## Publishing

Distribute cross-platform binaries with **GoReleaser** and **GitHub Releases** targeting `linux`, `darwin`, and `windows` on both `amd64` and `arm64` (`CGO_ENABLED=0`, `-ldflags` version injection, SHA-256 checksums), and tag releases with standard SemVer (`vX.Y.Z`) for the Go module proxy.

> Read `references/cli-publishing.md` for the `.goreleaser.yaml` template, Go module tagging, config file rules, and cross-platform credential storage.

## Release Notes

Maintain a single Keep-a-Changelog `CHANGELOG.md` as the source of truth for GitHub Releases, with PR/issue links and explicit `Breaking Change` / `Action Required` callouts.

> Read `references/release-notes.md` whenever adding or updating changelog entries or release notes.
