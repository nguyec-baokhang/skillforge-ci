---
description: "Shared Go conventions for every Go project: CLIs, libraries, APIs, and services. Covers readability, struct and interface design, error wrapping, guard clauses, input validation (do not duplicate checks an API already makes), concurrency, modern stdlib, resty HTTP clients, os/exec.CommandContext subprocess execution, TTL caching, slog logging, context, config, Makefiles, AWS SDK v2, testing, and comments, based on the Google Go Style Guide and 100 Go Mistakes. Use this skill whenever creating, editing, reviewing, or refactoring any .go file, go.mod, or Go Makefile, even if the user never mentions conventions. Co-activates with go-cli-developer. Also trigger on Go error handling, table-driven tests, goroutines, channels, generics, exec.Command, shelling out to a subprocess, or exit codes."
metadata:
  version: 0.1.0
name: go-developer
---

# Go Conventions

Shared Go coding conventions for all projects. These supplement the [Google Go Style Guide](https://google.github.io/styleguide/go/decisions) and [100 Go Mistakes and How to Avoid Them](https://100go.co/) — defer to those resources for anything not covered here.

## Guiding Principles

1. **Prioritize Readability** — Clear, concise code is preferred even if it means some duplication. Favor readability over clever solutions. If a function's control flow needs to be read several times, simplify it before adding abstraction.
2. **Emphasize Security** — Use stdlib over third-party packages to reduce vulnerability surface. Evaluate external deps for active maintenance and security.
3. **Maintain Simplicity** — Avoid over-engineering and unnecessary abstractions. Go's strength is minimalism.
4. **Optimize for Team Collaboration** — Write for humans first. Favor consistency and idiomatic patterns over clever solutions.
5. **Strive for Consistency** — Consistent codebases reduce cognitive overhead and improve developer velocity.

## Maintainer Authority

Maintainers make final decisions on code changes, exceptions, and interpretations of these guidelines. They may override rules when necessary for project integrity.

## Standard Library Preference

Prefer Go stdlib whenever possible for stability, reduced maintenance, performance, and security. Introduce third-party packages only with compelling justification and maintainer agreement.

### Commonly Used Non-Stdlib Packages

This is a **non-exhaustive** list of commonly used packages. Other packages may be used with proper justification and maintainer agreement.

| Package | Purpose |
|---------|---------|
| `github.com/spf13/cobra` | CLI framework |
| `github.com/spf13/viper` | Configuration (pairs with Cobra) |
| `github.com/stretchr/testify` | Test assertions and mocks when justified |
| `github.com/go-resty/resty/v2` | HTTP/REST client |
| `github.com/goccy/go-yaml` | YAML parsing/generation |
| `github.com/aws/aws-sdk-go-v2` | AWS SDK |
| `github.com/Azure/azure-sdk-for-go` | Azure SDK |
| `github.com/go-playground/validator` | Struct tag validation |
| `github.com/hashicorp/golang-lru/v2` | Size-bounded LRU/TTL caching |

## Struct Design

Use simple structs and choose constructors based on their invariants over functional options or builder patterns. Structs provide clarity, maintainability, and seamless integration with Go's encoding/reflection libraries.

A struct earns its existence when it holds **meaningful state** — a connection pool, an HTTP client, compiled resources. A struct that merely wraps a single value to hang methods on is a code smell.

**Decision guide:**

| Pattern | When to Use |
|---------|-------------|
| Package-level function | Stateless operation, no shared config |
| Options struct as parameter | Stateless but multiple config knobs |
| Struct with constructor | Meaningful state across method calls |
| Plain struct literal | Config/data with no validation needed |

Before writing `New...()`, ask: *does the returned value carry state that methods will read or mutate across multiple calls?* If no, prefer a package-level function.

**Concrete type design** — Follow "accept interfaces, return structs." Constructors return `*ConcreteType`, not an interface. This gives callers full API access and better IDE support.

**Pass and return large values by pointer** — Unless a value is a small struct (a handful of scalar fields), pass and return any large struct, slice, or map as a pointer (`*T`) rather than by value. Large values copied by value add allocation and copy overhead and obscure intent. Small structs (e.g. an ID plus a flag) may be passed by value for clarity and to keep the useful zero value. Prefer pointers when the callee mutates the value, when the type is large, or when nil is a meaningful state.

**Inject dependencies as struct fields, not package-level vars** — For injectable dependencies like `exec.LookPath`, `exec.CommandContext`, or other externally-swappable functions, use function-typed struct fields wired by the constructor. This avoids shared global state and keeps tests safe under `t.Parallel()`. See `references/struct-patterns.md` for the full pattern and comparison against the discouraged package-level `var` swap.

```go
// Good — large maps/slices passed and returned by pointer
func aggregate(records *[]Record) *map[string]float64 { /* ... */ }

// Good — small struct passed by value
func within(r Range, v int) bool { return v >= r.Min && v <= r.Max }
```

> Read `references/struct-patterns.md` for full examples of each pattern with good/bad comparisons.

## Interface Guidelines

Go's implicit interface satisfaction is powerful but frequently misused. Follow these rules:

1. **Discover interfaces, don't create them** — No interface until there's a concrete need (testing mock, multiple implementations). "Just in case" interfaces add complexity with no benefit.
2. **Consumer-side interfaces** — The package that *uses* a dependency defines the interface it needs, not the provider.
3. **Return concrete types, accept interfaces** — Functions return concrete types so callers get the full API. Accept interfaces as parameters for decoupling and testability.

> Read `references/interface-guidelines.md` for full examples.

## Guard Clauses and Early Returns

Keep the happy path left-aligned. Return early on errors or precondition failures. When an `if` block returns, omit the `else`. Flip conditions so the non-happy path is handled first.

```go
// Good — guard clause
func runCreate(name string) error {
    if name == "" {
        return errors.New("name is required")
    }
    project, err := client.Create(name)
    if err != nil {
        return fmt.Errorf("creating project: %w", err)
    }
    slog.Info("created project", "id", project.ID)
    return nil
}
```

Apply this across all layers — handlers, core logic, and package code.

## Validate Only What You Own

Do not re-implement validation that a downstream API already performs.
The API rejects invalid values with a clear error, and once you copy its rules, keeping them in sync becomes your job — copied rules drift silently when the upstream changes.
Pass the value through and wrap the API's error with context instead.

Reserve local validation for rules you control:

- Your own conventions and policy, such as a naming convention or required tags
- Required-field guards for your own function's contract (`if name == ""`)
- Checks that must pass before a multi-step operation, where a later failure would leave partial state behind

Express owned rules as `validator` struct tags on the input struct (`validate:"required,startswith=app/"`), not as a chain of hand-written `if` checks.
When a rule cannot be written as a tag, use an explicit check and give the reason in a comment.

```go
// Bad — copies AWS Secrets Manager's rules, and has already drifted.
// It rejects valid ARNs over 512 characters and accepts names containing spaces.
func ValidateSecretID(id string) error {
    if len(id) > 512 {
        return fmt.Errorf("cannot exceed 512 characters (got %d)", len(id))
    }
    // ... more copied rules
}

// Good — AWS validates its own input; add context to its error.
_, err := c.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(id)})
if err != nil {
    return fmt.Errorf("getting secret %s: %w", id, err)
}
```

> Read `references/aws-sdk-patterns.md` (Input Validation section) for the full AWS example, including how to branch on specific AWS errors and how to validate a rule you own.

## Error Wrapping Strategy

Errors are values, not exceptions. Check them explicitly, return them or handle them at the layer that has enough context, and preserve identity when callers need `errors.Is` or `errors.As`.

Choosing between `%w` (wrap) and `%v` (transform) impacts whether callers can inspect the error chain with `errors.Is`/`errors.As`.

**Rules:**
1. **Wrap by default** (`%w`) — Use when adding context inside a package or between internal layers. Callers can match on the underlying error.
2. **Transform at public boundaries** (`%v`) — Use when a `pkg/` function returns to `internal/cmd/` and you want to hide implementation details.
3. **Never wrap twice** — If a function already wraps with context, don't wrap again at the call site.
4. **Handle or return, never both** — Logging an error *is* handling it. The RunE handler pattern (`slog.Error(...)` + `return err`) is an intentional exception for exit code propagation.

```go
// Internal — wrap so callers can match
return fmt.Errorf("reading plugin index: %w", err)

// Public boundary — transform to hide internals
return fmt.Errorf("failed to unlock account %s: %v", username, err)
```

## Avoid Utility Packages

Never create packages named `util`, `common`, `shared`, or `helpers`. A package name should describe what it *provides*.

```go
// Good
import "myproject/pkg/plugins"
plugins.ParseVersion("1.2.3")

// Bad
import "myproject/pkg/util"
util.ParseVersion("1.2.3")
```

Ask: *"What domain does this serve?"* If the answer is "plugins," it belongs in `pkg/plugins`.

`pkg/cliutil` is the one accepted exception, for the CLI's shared Cobra helpers.
It is not a pattern to copy.
A new package named `<something>util` (`pluginutil`, `stringutil`, `awsutil`) is a utility package; name it after its domain instead (`pluginindex`, `plugins`).

## HTTP Client

Prefer `go-resty/resty/v2` for HTTP/REST clients. It provides a clean fluent API, automatic JSON marshaling, and middleware support while remaining lightweight.

Keep client configuration minimal: base URL, essential headers, and auth. Do not configure debug, retries, or timeouts at the package level — let consumers configure those.

```go
c := resty.New()
c.SetBaseURL(baseURL)
c.SetHeader("Accept", "application/json")
c.SetHeader("Content-Type", "application/json")
```

## Command Execution

Use `os/exec.CommandContext` directly by default for child-process calls, following strict argument, stream, exit-code, redaction, and testability discipline. When a project shells out across multiple call sites, extract a thin local `Runner` wrapper (`Spec`, `Options`, `Result`) in an internal or domain package to centralize the same contract.

**Non-negotiable rules for every child process:**

1. **Arguments are an argv slice, never a shell string.** Pass the binary and `args ...string` to `exec.CommandContext(ctx, bin, args...)`. Never invoke `sh -c` or concatenate caller input into a shell command.
2. **Wire `Stdout` and `Stderr` explicitly as `io.Writer`.** Never leave a child inheriting `os.Stdout`/`os.Stderr` by accident. Pass `io.Discard` (or leave `nil` on `exec.Cmd`, which discards) when output is not needed, a `*bytes.Buffer` when the program parses output, or a caller-supplied writer (such as a CLI logger/stderr stream) for user-facing progress. Packages accept writers from their caller and never hardcode `os.Stdout`.
3. **Separate launch failures from non-zero exit codes.** Use `errors.As(err, &exitErr)` with `*exec.ExitError` to distinguish a binary that could not start (missing binary, permission denied, cancelled context) from one that ran and returned an exit code. For tools that signal meaning through exit status (e.g., `terraform plan -detailed-exitcode` returning `2`), check an explicit allowlist of accepted exit codes.
4. **Inject the command constructor as a struct field for testing.** Store `execCommand func(context.Context, string, ...string) *exec.Cmd` (defaulting to `exec.CommandContext`) on the owning struct so unit tests stay isolated and `t.Parallel()`-safe without mutating package-level vars.
5. **Redact secrets before reporting command lines.** Prefer passing credentials via `cmd.Env` (extending `os.Environ()`, never replacing it wholesale) rather than CLI flags. If a command line is included in an error or log, redact sensitive flag values first — never format raw `args` containing secrets into logs or errors.

```go
// Good — argv slice, explicit writers, exit-code allowlist, and launch-vs-exit separation.
cmd := r.execCommand(ctx, "terraform", args...)
cmd.Dir = dir
cmd.Stdout = stdout // caller-supplied io.Writer (e.g. &buf or logger writer); nil discards
cmd.Stderr = stderr

err := cmd.Run()
if err != nil {
    var exitErr *exec.ExitError
    if !errors.As(err, &exitErr) {
        return -1, fmt.Errorf("launching terraform: %w", err)
    }
    if !slices.Contains(acceptedExitCodes, exitErr.ExitCode()) {
        return exitErr.ExitCode(), fmt.Errorf("terraform plan exited %d: %w", exitErr.ExitCode(), err)
    }
    return exitErr.ExitCode(), nil
}
return 0, nil
```

> Read `references/command-execution.md` for full examples, secret redaction, environment and directory handling, testing seams, and the thin local `Runner` wrapper pattern.

## No Logging in Packages

Packages must **never** log directly or print to stdout/stderr. Return errors and let the consuming application decide how to handle logging.

```go
// Good — returns error, no logging
func ExtractArchive(opts ExtractArchiveOpts) error {
    switch {
    case filepath.Ext(opts.Src) == ".zip":
        return extractZip(opts)
    default:
        return fmt.Errorf("unsupported archive format: %s", opts.Src)
    }
}

// Bad — package logs directly
func ExtractArchive(opts ExtractArchiveOpts) error {
    fmt.Println("Extracting Zip") // Don't do this
    return extractZip(opts)
}
```

This keeps packages reusable, testable, and composable. Logging is the application's responsibility.

## Logging

Use Go's `log/slog` for structured logging. Each application should have a `pkg/logger` package that configures slog with JSON output and environment-based log levels.

```go
// cmd/main.go
func init() {
    log := logger.NewLogger()
    slog.SetDefault(log)
}
```

The logger supports levels via `LOG_LEVEL` environment variable: `debug` (with source), `info` (default), `warn`, `error`.

> Read `references/logging.md` for the full logger package implementation.

## Context Usage

### Use Context When

- Making network requests (HTTP, gRPC)
- IO operations that may block
- Goroutines performing work outside main flow
- Long-running operations needing cancellation

### Do NOT Use Context For

- Passing optional parameters or configuration
- Simple, fast, purely computational functions

```go
// Good — context needed for API call
func (c *Client) GetTable(ctx context.Context, params map[string]string) (*resty.Response, error) {
    return c.R().SetContext(ctx).SetQueryParams(params).Get("/v1/table")
}

// Bad — context not needed for local operation
func ParseConfig(ctx context.Context, path string) (*Config, error) {
    // context is unused — don't add it
}
```

## Config Management

Use YAML for configuration files. For packages that need embedded default configs, use `//go:embed`:

```go
//go:embed config/client.yaml
var clientConfigFile []byte

func LoadClientConfig() (*ClientConfig, error) {
    var cfg ClientConfig
    if err := yaml.Unmarshal(clientConfigFile, &cfg); err != nil {
        return nil, fmt.Errorf("loading client config: %w", err)
    }
    return &cfg, nil
}
```

For CLI applications, use `viper` with config files in well-known locations (e.g., `~/.appname/config.yaml`).
This includes overrides that only come from a file, with no flag or environment binding.
Load the embedded defaults into viper, then merge the user's file over them, instead of reading the file with `os.ReadFile` and unmarshalling it by hand:

```go
v := viper.New()
v.SetConfigType("yaml")
if err := v.ReadConfig(bytes.NewReader(defaultConfigFile)); err != nil {
    return nil, fmt.Errorf("loading default config: %w", err)
}
switch _, err := os.Stat(overridePath); {
case errors.Is(err, fs.ErrNotExist):
    // No override file; the embedded defaults stand.
case err != nil:
    return nil, fmt.Errorf("checking config %s: %w", overridePath, err)
default:
    v.SetConfigFile(overridePath)
    if err := v.MergeInConfig(); err != nil {
        return nil, fmt.Errorf("merging config %s: %w", overridePath, err)
    }
}
var cfg Config // fields carry `mapstructure` tags
if err := v.Unmarshal(&cfg); err != nil {
    return nil, fmt.Errorf("decoding config: %w", err)
}
```

## Makefile

Every Go project must have a `Makefile` with at minimum these targets:

```makefile
lint:
	@echo "Running linter..."
	@golangci-lint run --fix

unit-test: clean-test-cache
	@echo "Running unit tests..."
	@gotestsum --format testname --junitfile unitTest_report.xml -- --coverprofile=unitTest_cover.out ./...

test: unit-test

clean-test-cache:
	@go clean -testcache
```

When bumping the Go version in `go.mod`, a nested module, a container image, or CI configuration, run `make go-fix` after updating the version pins and before running validation. The target must apply `go fix ./...` to every module in the project and fail if any module cannot be fixed.

## Commenting Standards

All exported types, vars, and functions need Go doc comments. Follow the [Go documentation format](https://tip.golang.org/doc/comment).

**Function comments should include:**
- What it does (first sentence, starts with the function name)
- Parameters, return values, and possible errors when non-obvious
- An `Example:` section for complex functions
- Non-exported functions: brief purpose comment
- Test functions: describe the scenario being tested

**Comment line breaks: each sentence goes on one line.** Never wrap a sentence across lines to hit a column width.
This applies to every comment form: `//` comments, `/* */` blocks, `doc.go` package documentation, struct and field comments, and test comments.
Start a new comment line only for a new sentence, a paragraph break, or a list item.

```go
// Good — one sentence per line.
// LoadConfig loads the configuration file from the path in the CONFIG_FILE environment variable.
// It returns an error when the variable is unset.

// Bad — one sentence hard-wrapped mid-sentence.
// LoadConfig loads the configuration file from the path in the
// CONFIG_FILE environment variable. It returns an error when the variable is unset.
```

**Self-check before finishing:** a comment line that does not end in `.`, `:`, `;`, `?` or `!` and is followed by a continuation line is wrong.
`grep -nE '^\s*//.*[^.:;?!)]$'` lists candidates, and `/* */` blocks and `doc.go` prose need reading by eye.

> **Required before writing or editing any comment or `doc.go` prose:** read `references/commenting-standards.md` (the Line Wrapping section has the full examples).

## Testing Conventions

- **80% coverage minimum** — Explain in the PR if not feasible
- **All unit tests must use isolated dependencies** — No real network calls, no real databases, or external filesystem operations. Prefer small manual fakes and stubs for interfaces; use `httptest.NewServer` or a mocking library when it makes the test clearer
- **E2E and integration tests should NOT be mocked** — These test real interactions with live systems
- **Table-driven tests** — Standard pattern for all test cases
- **testify/assert** — Standardized assertion package
- **File naming**: `<filename>_test.go` with test data in `testdata/`. Fixture files a test reads (YAML, JSON, golden output) are committed under `testdata/`; use `t.TempDir()` only for files the code under test writes
- **One test function per function under test, always table-driven.** `func foo()` is tested by `TestFoo` and nothing else. A second `Test*` function for an already-tested function, a test covering several functions, or longhand `t.Run` without a `testCases` table is wrong — add a case row or a table field instead. Every new or modified function, exported or unexported, gets its own `TestXxx`.

> **Required before writing or editing any `_test.go` file:** read `references/testing-conventions.md` (the two non-negotiable rules and anti-pattern table).

> Read `references/testing-conventions.md` for full examples including mock server setup and interface-based testing.

## AWS SDK v2

When consuming AWS services, use `aws-sdk-go-v2`. Structure clients by embedding the service client, and accept `...func(*config.LoadOptions) error` variadic options for flexibility. For testing, use a mock HTTP server (`httptest.NewServer`) and pass `config.WithBaseEndpoint(s.URL)` to redirect AWS calls.

> Read `references/aws-sdk-patterns.md` for full client creation and test server examples.

## API Development

For HTTP API services, use Go's stdlib `net/http` with `http.ServeMux` routing (Go 1.22+). Structure projects with clear separation: `cmd/` (entry point), `internal/` (handlers, middleware, router, server, services), and `pkg/` (reusable packages like logger).

Key patterns: struct-based handlers, composable middleware with `func(http.Handler) http.Handler`, server wrapper with timeouts, and graceful shutdown with OS signal handling.

> Read `references/api-development.md` for the full project structure, code examples, and rules.

## Caching

For in-process TTL caching, start with a small stdlib generic `sync.RWMutex` cache (`Cache[K comparable, V any]`) that spawns no background goroutines. When you need size-bounded LRU or expirable eviction, use `github.com/hashicorp/golang-lru/v2`.

Use comparable struct keys instead of `fmt.Sprintf` composite strings. Create one cache instance per logical scope via a constructor — never a package-level global. Evict expired entries lazily on `Get` with a safe write-lock upgrade, and add a `ctx`-governed periodic `DeleteExpired` sweep only for unbounded keyspaces.

> Read `references/caching.md` for the stdlib generic TTL cache pattern, composite keys, expiry cleanup, `golang-lru/v2`, and common mistakes.

## Concurrency

Use concurrency to express independent work, not to hide control flow. Start with the simplest sequential implementation and introduce goroutines when the work can overlap or must remain responsive. Every goroutine needs an obvious owner and a visible way to stop, finish, or be joined.

> Read `references/concurrency.md` before adding goroutines, worker pools, semaphores, atomics, or detached background work.

## Code Review

ALWAYS run the reviewer after completing any Go code change — new code, edits, refactors, or bug fixes. This is not optional; it is part of the implementation workflow, not a separate step the user must request.

1. Read `agents/reviewer.md` for the full checklist and output format
2. Run the reviewer against the changed files with `scope: diff`
3. Fix any `error`-severity findings before reporting completion to the user
4. Report `warning` and `info` findings to the user for their decision

The reviewer covers all convention areas from this skill — struct design, interfaces, error wrapping, guard clauses, logging, context, testing, code smells and static analysis, and more — producing structured findings with severity levels and file/line references.
