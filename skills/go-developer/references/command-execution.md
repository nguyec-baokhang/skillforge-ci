# Command Execution

Use `os/exec.CommandContext` directly by default for child-process calls, with strict argument, stream, exit-code, redaction, and testability conventions. When a project shells out across multiple call sites, extract a thin local `Runner` wrapper to centralize the same contract.

## Direct `os/exec.CommandContext` Conventions

Every child-process call must follow five rules:

1. **Pass an argument vector, never a shell string.** Always call `exec.CommandContext(ctx, binary, args...)`. Never pass `"sh", "-c", ...` with interpolated caller input — an argv slice guarantees caller input cannot be parsed as shell syntax.
2. **Always bind a `context.Context`.** Use `exec.CommandContext` (never `exec.Command`) so cancellation and deadlines terminate hung subprocesses.
3. **Wire `Stdout` and `Stderr` explicitly as `io.Writer`.** Never inherit `os.Stdout` or `os.Stderr` by accident. Leaving `cmd.Stdout`/`cmd.Stderr` nil discards output (`io.Discard`), passing `&bytes.Buffer` captures output for parsing, and passing a caller-supplied `io.Writer` streams user-facing output through the application's logger or stderr.
4. **Separate launch failures from non-zero exit codes.** A binary that could not start (missing binary, permission denied, bad `Dir`, cancelled context) is a different failure from a binary that ran and returned an exit code.
5. **Inject the command constructor on the owning struct.** Store `execCommand func(context.Context, string, ...string) *exec.Cmd` (defaulting to `exec.CommandContext`) on the struct so unit tests can observe or stub invocations safely under `t.Parallel()`.

## Separating Launch Errors from Exit Codes

`cmd.Run()` returns an error both when the process could not start and when it exited non-zero. Inspect `*exec.ExitError` with `errors.As` to separate the two:

```go
cmd := r.execCommand(ctx, "terraform", args...)
cmd.Dir = dir
cmd.Stdout = stdout
cmd.Stderr = stderr

err := cmd.Run()
if err == nil {
    return 0, nil
}

var exitErr *exec.ExitError
if !errors.As(err, &exitErr) {
    // Nothing ran: binary missing, permission denied, bad Dir, or ctx cancelled before start.
    return -1, fmt.Errorf("launching terraform: %w", err)
}

return exitErr.ExitCode(), fmt.Errorf("terraform exited %d: %w", exitErr.ExitCode(), err)
```

A probe where the exit code is the question (such as checking whether a binary or resource exists) treats `*exec.ExitError` as a `false` answer and only returns an error on launch failure.

A pass-through helper (such as a CLI shim forwarding execution to a sub-tool) returns `exitErr.ExitCode()` with a `nil` error so the caller can decide how to handle or propagate the exit status:

```go
// Pass-through: return the child exit code without treating non-zero as a launch error.
if err := cmd.Run(); err != nil {
    var exitErr *exec.ExitError
    if errors.As(err, &exitErr) {
        return exitErr.ExitCode(), nil
    }
    return -1, fmt.Errorf("running %s: %w", bin, err)
}
return 0, nil
```

## Exit Codes

For tools that signal meaning through exit status, declare an explicit allowlist of accepted exit codes rather than ignoring all non-zero exits. An unexpected code (such as `127` or `1`) should still fail.

```go
// terraform plan -detailed-exitcode: 0 = no changes, 2 = changes present, 1 = error.
accepted := []int{0, 2}

err := cmd.Run()
if err != nil {
    var exitErr *exec.ExitError
    if !errors.As(err, &exitErr) {
        return -1, fmt.Errorf("launching terraform: %w", err)
    }
    code := exitErr.ExitCode()
    if !slices.Contains(accepted, code) {
        return code, fmt.Errorf("terraform plan failed with exit code %d: %w", code, err)
    }
    return code, nil
}
return 0, nil
```

## Output Writers

`cmd.Stdout` and `cmd.Stderr` are `io.Writer`. Leaving them `nil` discards output (`io.Discard`), so a probe never pollutes the terminal.

**Capture, to parse:**

```go
var stdout bytes.Buffer
var stderr bytes.Buffer
cmd := r.execCommand(ctx, "helm", "list", "--output", "json")
cmd.Stdout = &stdout
cmd.Stderr = &stderr
if err := cmd.Run(); err != nil {
    return nil, fmt.Errorf("listing helm releases: %w: %s", err, strings.TrimSpace(stderr.String()))
}
```

**Stream, for output a user reads** — a build log, a plan, or a lint report. Accept an `io.Writer` from the caller (or pass the CLI's stderr/logger writer) instead of hardcoding `os.Stdout`, which bypasses log levels, structured output, and redaction.

**Both, when you need to show and inspect** — combine writers with `io.MultiWriter(&buf, callerOut)`.

> **Reusable packages do not choose the writer.** A package function or struct method takes `stdout`/`stderr` `io.Writer`s (or an options struct) from its caller; the application decides where output goes.

## Environment

A `nil` `cmd.Env` inherits the calling process's environment. A non-nil `cmd.Env` **replaces** it outright — passing `[]string{"TF_LOG=DEBUG"}` strips `PATH` and breaks binary lookup.

```go
// Good — extend the inherited environment.
cmd.Env = append(os.Environ(), "TF_LOG=DEBUG")

// Bad — the child loses PATH and cannot resolve helper binaries.
cmd.Env = []string{"TF_LOG=DEBUG"}
```

## Timeouts

Bound individual subprocesses with `context.WithTimeout` derived from the caller's `ctx`:

```go
runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
defer cancel()

cmd := r.execCommand(runCtx, "helm", args...)
```

When the timeout fires, `exec.CommandContext` kills the child process and `runCtx.Err()` reports `context.DeadlineExceeded`. Check `errors.Is(runCtx.Err(), context.DeadlineExceeded)` when you need to distinguish a timeout from a normal non-zero exit.

## Reporting a Failed Command

Prefer passing credentials through `cmd.Env` (or `cmd.Stdin`) rather than command-line flags. When a tool requires a secret as a CLI flag and you include the rendered command line in an error or log message, redact sensitive flag values first — never log or format raw `args` containing credentials.

```go
// redactArgs replaces values following sensitive flags before logging or error reporting.
func redactArgs(args []string, sensitiveFlags map[string]struct{}) []string {
    out := slices.Clone(args)
    for i := 0; i < len(out); i++ {
        arg := out[i]
        if flag, _, ok := strings.Cut(arg, "="); ok {
            if _, sensitive := sensitiveFlags[flag]; sensitive {
                out[i] = flag + "=[REDACTED]"
            }
            continue
        }
        if _, sensitive := sensitiveFlags[arg]; sensitive && i+1 < len(out) {
            out[i+1] = "[REDACTED]"
            i++
        }
    }
    return out
}
```

Redaction is best effort: it matches flags (`--token value` or `--token=value`), not bare positional secrets. Mention this limitation in doc comments for helpers that report command lines, and name the workflow stage alongside the redacted command in the returned error.

## Testing

Inject `execCommand` as a struct field (never a package-level `var`) so tests can observe the exact binary and arguments without touching `PATH` or global state:

```go
type TerraformRunner struct {
    execCommand func(ctx context.Context, name string, args ...string) *exec.Cmd
}

func NewTerraformRunner() *TerraformRunner {
    return &TerraformRunner{execCommand: exec.CommandContext}
}
```

In tests, swap `execCommand` on the test's own struct instance so every subtest remains safe under `t.Parallel()`:

```go
func TestPlan(t *testing.T) {
    var got []string
    runner := &TerraformRunner{
        execCommand: func(ctx context.Context, name string, args ...string) *exec.Cmd {
            got = append([]string{name}, args...)
            return exec.CommandContext(ctx, "true") // or helper-process pattern
        },
    }
    // call runner.Plan(t.Context(), ...) and assert on got
}
```

For testing non-zero exit codes portably across operating systems, use the standard Go `TestHelperProcess` pattern (`exec.CommandContext(ctx, os.Args[0], "-test.run=TestHelperProcess", "--", ...)` with an env sentinel).

## Thin Local `Runner` Wrapper

When a repository shells out across multiple packages or call sites, extract a thin local `Runner` wrapper (e.g. `internal/execrunner`) rather than repeating `*exec.ExitError` unwrapping, allowlist checks, timeout wiring, and redaction everywhere:

```go
// Spec describes what to run as plain, serializable data.
type Spec struct {
    Command       string
    Args          []string
    Dir           string
    ExitCodes     []int
    Timeout       time.Duration
    SensitiveKeys map[string]struct{}
}

// Options wires process-local I/O and test seams for one invocation.
type Options struct {
    Stdout      io.Writer
    Stderr      io.Writer
    Stdin       io.Reader
    Env         []string
    ExecCommand func(ctx context.Context, name string, args ...string) *exec.Cmd
}

// Result captures the outcome of a command that actually ran.
type Result struct {
    ExitCode int
    Duration time.Duration
    Success  bool
    Command  string
    Err      error
}
```

Keep the same split as direct `os/exec`: return a non-nil `error` when the spec is invalid or the binary could not launch, and populate `Result` (`ExitCode`, `Success`, `Err`, redacted `Command`) when the process ran.

**A tool wrapper owns `Spec.Command`.** When a domain wrapper method already determines the binary (e.g., `Terraform.Plan`), callers leave `Spec.Command` empty; the wrapper rejects a non-empty `Spec.Command` before launching so the binary is never silently overwritten or duplicated.

## Anti-Patterns

```go
// Bad — shell string interpolation. Anything in dir is executable code.
exec.CommandContext(ctx, "sh", "-c", "terraform plan -chdir="+dir)

// Bad — exec.Command without context. A hung child cannot be cancelled.
exec.Command("terraform", "plan").CombinedOutput()

// Bad — hardcoding os.Stdout/os.Stderr inside a reusable package.
cmd.Stdout = os.Stdout
cmd.Stderr = os.Stderr

// Bad — replacing cmd.Env without os.Environ(), which drops PATH.
cmd.Env = []string{"TF_LOG=DEBUG"}

// Bad — formatting raw args containing a secret flag into an error or log.
fmt.Errorf("deploy failed (%s %s): %w", bin, strings.Join(args, " "), err)

// Bad — swapping a package-level execCommand var in tests (breaks t.Parallel()).
var execCommand = exec.CommandContext
```
