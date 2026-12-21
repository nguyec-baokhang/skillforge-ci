# CLI Testing

Test coverage requirements, 1-to-1 unit testing, and flat binary-driven E2E testing patterns for Go CLIs.

## Coverage Contract

Every line of the CLI is covered by exactly one of two layers. There is no overlap and no gap.

| Layer | Covered by | Enforced by |
|-------|-----------|-------------|
| `internal/cmd` | E2E tests | Excluded from unit coverage — E2E is its only coverage |
| `internal/<package>` | Unit tests | `make unit-test` runs `./pkg/... ./internal/...` |
| `pkg/` | Unit tests | `make unit-test` runs `./pkg/... ./internal/...` |

The `unit-test` Makefile target and CI checks must run `./pkg/...` and `./internal/...` together (excluding `internal/cmd` from unit coverage reporting).

This is why `internal/cmd` may contain nothing but the command constructor and run function — see `references/project-structure.md`. A helper placed there falls into the gap: unit tests do not reach it and E2E does not target it directly.

## E2E Coverage Requirements

**Every command in `internal/cmd` must have an E2E test.** A command without one is an untested command, because nothing else covers that package.

For each command, cover:

| Requirement | Detail |
|-------------|--------|
| The command itself | Invoked with no flags, asserting its default behavior |
| Every flag | One case per flag in its long form (`--name`) |
| Short forms | One case per flag that defines a shorthand (`-n`) |
| Flag values that change behavior | Each meaningful value, not just one |
| Every failure mode | A `Negative` case per error the command can return |
| Help text | When the help output documents a contract worth pinning |

Mirror the command tree in the test tree so gaps are visible. `test/e2e` is flat and file-for-file identical to `internal/cmd`, so a missing test is a missing filename:

```text
internal/cmd/configure.go      →  test/e2e/configure_test.go
internal/cmd/version.go        →  test/e2e/version_test.go
internal/cmd/issues_list.go    →  test/e2e/issues_list_test.go
internal/cmd/sources_add.go    →  test/e2e/sources_add_test.go
```

Do not group tests into `test/e2e/<command-group>/` subdirectories. One flat `package e2e` keeps setup helpers and assertion helpers shared across all command tests and makes the diff against `internal/cmd` a plain `ls`.

### One test function per command, always table-driven

The unit-test rule applies here with the command as the unit: `forge issues list` is covered by `TestIssuesList` and by nothing else, driven from one `testCases` slice. A second function for a command already under test is always wrong.

Cases that need extra setup or extra assertions stay in the table as fields:

| Field | Purpose |
|-------|---------|
| `name string` | Subtest name, prefixed with `Positive - ` or `Negative - ` |
| `args []string` | CLI arguments passed to the compiled binary |
| `env map[string]string` | Optional extra environment variables for the case |
| `setup func(t *testing.T, home string)` | Optional per-case fixture setup inside the isolated home dir |
| `wantExit int` | Expected exit code (`0` for success, non-zero for failure) |
| `wantStdout any` | Expected stdout (`string`, `[]string` ordered, or `AnyOrder`) |
| `wantStderr any` | Expected stderr (`string`, `[]string` ordered, or `AnyOrder`) |
| `notExpected []string` | Substrings that must be absent from stdout/stderr |
| `verify func(t *testing.T, stdout, stderr string)` | Extra assertions beyond substring matching |

**Do not widen a field's type to serve a minority of cases.** Keep `args []string` as plain strings for the common case; if one case needs a path from `t.TempDir()`, substitute a placeholder like `"<tmp>"` inside the runner rather than turning `args` into a closure for every row.

A flag variant is a case, not a function: `--output json` and `--output yaml` belong in `TestIssuesList`, not in separate `TestIssuesListJSON` / `TestIssuesListYAML` functions.

### E2E tests run the compiled binary

Every E2E test invokes the compiled CLI binary built once in `TestMain`. A test in `test/e2e/` that calls an `internal/` or `pkg/` Go function directly is not an E2E test — it does not cover `internal/cmd`.

### Coverage checklist for a new command

1. Default invocation asserted
2. Each long flag asserted
3. Each shorthand asserted
4. Each negative path asserted with `wantExit != 0` and `wantStderr`
5. Test file named for the command file it mirrors, directly in `test/e2e/`
6. Every case name starts with `Positive - ` or `Negative - `
7. One table-driven `Test<Command>` function for the command

## Unit Test Requirements

> The shared rule lives in the `go-developer` skill (`references/testing-conventions.md`); it is restated here so this file reads on its own.

**Every function in `internal/<package>` and `pkg/` must have a unit test** — exported and unexported alike. Unexported functions are testable because tests live in the same package (`package issues`, not `package issues_test`).

### The two non-negotiable rules

**1. One test function per tested function.** The name is mechanical: `func foo()` is tested by `TestFoo`, and by nothing else. A second `Test*` function for a function that already has one is always wrong — add rows or fields to the existing table.

**2. Every test function is table-driven.** Cases go in a `testCases` slice of structs, iterated with `t.Run(tc.name, ...)`. This holds even when there is only one case today.

### Anti-patterns

| Anti-pattern | Why it is wrong | Fix |
|--------------|-----------------|-----|
| `TestMerge` **and** `TestMergeVersionConstraint` | Two functions testing `merge` | One `TestMerge` with both cases in the table |
| `TestSetGetDelete` | One function testing three functions | `TestSet`, `TestGet`, `TestDelete` |
| `t.Run("case a", ...)` written out longhand | Subtests without a table | Move cases into a `testCases` slice |
| Straight-line single-case test | Next case forces a rewrite | Start with the table |

### Seams instead of host state

When code reaches for host-owned state (OS keyring, `os.Executable`, clock, `os/exec`), inject it as a function-typed struct field set by the constructor so unit tests stay isolated and `t.Parallel()`-safe. Do not swap package-level variables.

Use `t.TempDir()` for files the code writes and `t.Setenv()` for environment variables (omit `t.Parallel()` on tests that call `t.Setenv()`).

## E2E Harness (`test/e2e/main_test.go`)

Build the binary once in `TestMain` into a temporary directory and run every subtest against an isolated `HOME` / config directory:

```go
package e2e

import (
    "bytes"
    "errors"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "testing"

    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

var cliBinary string

func TestMain(m *testing.M) {
    tmpDir, err := os.MkdirTemp("", "forge-e2e-*")
    if err != nil {
        fmt.Fprintf(os.Stderr, "creating temp dir: %v\n", err)
        os.Exit(1)
    }
    defer os.RemoveAll(tmpDir)

    cliBinary = filepath.Join(tmpDir, "forge")
    build := exec.Command("go", "build", "-o", cliBinary, "../../cmd/forge")
    build.Stdout = os.Stdout
    build.Stderr = os.Stderr
    if err := build.Run(); err != nil {
        fmt.Fprintf(os.Stderr, "building CLI binary: %v\n", err)
        os.Exit(1)
    }

    os.Exit(m.Run())
}

// AnyOrder wraps substrings that must all appear in output without requiring a fixed order.
type AnyOrder []string

func runCLI(t *testing.T, args []string, extraEnv map[string]string) (int, string, string) {
    t.Helper()
    home := t.TempDir()

    cmd := exec.CommandContext(t.Context(), cliBinary, args...)
    env := append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
    for k, v := range extraEnv {
        env = append(env, k+"="+v)
    }
    cmd.Env = env

    var stdout, stderr bytes.Buffer
    cmd.Stdout = &stdout
    cmd.Stderr = &stderr

    err := cmd.Run()
    if err == nil {
        return 0, stdout.String(), stderr.String()
    }
    var exitErr *exec.ExitError
    require.ErrorAs(t, err, &exitErr, "expected process exit error, got launch failure")
    return exitErr.ExitCode(), stdout.String(), stderr.String()
}
```

## Ordering and Assertions

For CLI output, sequence is usually part of the contract (header before rows, progress before summary). Assert `[]string` expectations **in order** (greedy leftmost, non-overlapping), and use `AnyOrder` only when order is genuinely nondeterministic (concurrent output, map-ordered rows):

```go
func assertOutput(t *testing.T, streamName, actual string, expected any) {
    t.Helper()
    switch want := expected.(type) {
    case nil:
        return
    case string:
        if want != "" {
            assert.Contains(t, actual, want, "%s mismatch", streamName)
        }
    case []string:
        rest := actual
        for _, item := range want {
            idx := strings.Index(rest, item)
            require.NotEqual(t, -1, idx, "%s missing %q in expected order\nactual:\n%s", streamName, item, actual)
            rest = rest[idx+len(item):]
        }
    case AnyOrder:
        for _, item := range want {
            assert.Contains(t, actual, item, "%s missing %q", streamName, item)
        }
    default:
        t.Fatalf("unsupported expectation type %T", expected)
    }
}
```

## Full E2E Test Example

```go
func TestSourcesRemove(t *testing.T) {
    testCases := []struct {
        name       string
        args       []string
        setup      func(t *testing.T, home string)
        wantExit   int
        wantStdout any
        wantStderr any
    }{
        {
            name:       "Positive - Remove existing source",
            args:       []string{"sources", "remove", "team-registry"},
            setup:      seedSource("team-registry"),
            wantExit:   0,
            wantStdout: "Removed source: team-registry",
        },
        {
            name:       "Negative - Remove nonexistent source",
            args:       []string{"sources", "remove", "nonexistent"},
            wantExit:   1,
            wantStderr: `source "nonexistent" not found`,
        },
    }

    for _, tc := range testCases {
        t.Run(tc.name, func(t *testing.T) {
            exitCode, stdout, stderr := runCLI(t, tc.args, nil)
            assert.Equal(t, tc.wantExit, exitCode)
            assertOutput(t, "stdout", stdout, tc.wantStdout)
            assertOutput(t, "stderr", stderr, tc.wantStderr)
        })
    }
}
```

## Running Tests Locally

```bash
# Unit tests only (pkg/ and internal/ excluding internal/cmd coverage)
make unit-test

# E2E tests (builds and runs compiled binary)
make e2e-test
```
