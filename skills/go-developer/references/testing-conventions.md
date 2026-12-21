# Testing Conventions

Detailed testing patterns and examples for Go projects.

## Mocking Requirements

**All unit tests must use mocked dependencies.** No real network calls, no real databases, no real file system operations against external systems. Use `httptest.NewServer` or interface-based mocks to isolate the code under test.

**E2E and integration tests should NOT be mocked.** These tests verify real interactions with live systems and should use actual endpoints, databases, and services.

## Table-Driven Test Structure

A test is only considered table-driven when it defines an explicit case table (`[]struct`, `map[string]struct`, or equivalent) and iterates over that table in a loop, typically with `t.Run`.

Multiple standalone `TestXxx_*` functions that repeat the same setup and assertion pattern are not table-driven, even if together they cover many scenarios.

### The two non-negotiable rules

**1. One test function per tested function.** The name is mechanical: `func foo()` is tested by `TestFoo`, and by nothing else. A second `Test*` function for an already-tested function is always wrong — the cases belong in the existing table. This applies to unexported functions too (tests live in the same package).

**2. Every test function is table-driven.** Cases go in a `testCases` slice of structs, iterated with `t.Run(tc.testName, ...)`. This holds even when there is only one case today — the table is what makes the next case a one-line addition instead of a new function.

Before finishing, list every `Test*` function in the file and check that each maps to exactly one function under test, and that no function under test has two.

### Anti-patterns

| Anti-pattern | Why it is wrong | Fix |
|--------------|-----------------|-----|
| `TestNewClient` **and** `TestNewClient_SendsHeader` | Two functions testing `NewClient` | One `TestNewClient` with both cases in the table |
| `TestSetGetDelete` | One function testing three functions | `TestSet`, `TestGet`, `TestDelete` |
| Test for `NewClient` asserting everything `newRestyClient` does, with no `TestNewRestyClient` | A function under test with no test of its own | Add `TestNewRestyClient` with its own table |
| `t.Run("case a", ...)` written out longhand, repeated per case | Subtests without a table — cases cannot be scanned or extended | Move the cases into a `testCases` slice |
| A single-case test written as straight-line assertions | The next case forces a rewrite | Start with the table |
| A second function bolted on for one extra assertion (for example a wire-level `httptest` check) | Same function, second `Test*` | Add a table field (`setup`, `assert`) or a case row |

Nested `t.Run` groups inside a test function are the same mistake in disguise: if you need a group, you almost certainly need a field in the table instead.

### Shaping a table when cases differ

Cases that need different setup or different assertions still belong in one table — put the variation in a field, not in a new function.

```go
testCases := []struct {
    testName string
    setup    func(t *testing.T) string
    assert   func(t *testing.T, got string)
}{...}
```

### Example

```go
func TestGetArtifact(t *testing.T) {
    testCases := []struct {
        testName    string
        repo        string
        path        string
        queryParams map[string]string
        statusCode  int
        expectedErr string
    }{
        {
            testName: "Successful get",
            repo:     "my-cli-releases",
            path:     "index.yaml",
            queryParams: map[string]string{
                "recursive": "true",
            },
            statusCode: http.StatusOK,
        },
        {
            testName:    "Missing path",
            repo:        "my-cli-releases",
            path:        "",
            expectedErr: "the repo and path are required",
        },
    }
    for _, tc := range testCases {
        t.Run(tc.testName, func(t *testing.T) {
            // ... test body
        })
    }
}
```

## Unit Test Requirement

Every new or modified function — exported or unexported — must have its own table-driven unit test (`func foo` → `TestFoo`).

## E2E / CLI Scenario Requirement

When multiple tests exercise the same CLI command or entry point with different flags, fixtures, or expected outputs, prefer a single table-driven test with scenario rows.

Separate top-level test functions are appropriate only when setup, teardown, authentication, lifecycle, or external prerequisites differ materially.

Reviewer guidance: do not claim a file is table-driven unless the case table and iteration are present in the code.

## Coverage

Target at least **80% code coverage**. Explain infeasible exceptions in the PR.

## Assertions

Standardized on `github.com/stretchr/testify/assert`:

```go
import "github.com/stretchr/testify/assert"

assert.Equal(t, expected, actual)
assert.EqualError(t, err, "expected message")
assert.NoError(t, err)
assert.Nil(t, result)
```

## Mocking with `httptest.NewServer`

Use `httptest.NewServer` to mock HTTP/REST calls. Tests must be self-contained — no external network dependencies.

```go
func artifactsTestServer(t *testing.T, statusCode int) *httptest.Server {
    t.Helper()
    return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var mockResponse any
        switch statusCode {
        case http.StatusOK:
            switch r.Method {
            case http.MethodGet:
                switch r.URL.Path {
                case "/api/v1/storage/my-cli-releases/index.yaml":
                    mockResponse = mockGetArtifactResponse
                }
            }
        default:
            mockResponse = nil
        }
        w.WriteHeader(statusCode)
        if mockResponse != nil {
            jsonResponse, err := json.Marshal(mockResponse)
            require.NoError(t, err)
            _, err = w.Write(jsonResponse)
            require.NoError(t, err)
        }
    }))
}
```

For simple fixed-status/body responses, a small local helper keeps table tests concise:

```go
func newStaticServer(t *testing.T, statusCode int, body string) *httptest.Server {
    t.Helper()
    return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
        w.WriteHeader(statusCode)
        _, err := w.Write([]byte(body))
        require.NoError(t, err)
    }))
}
```

## File Naming

- Test files: `<filename>_test.go` alongside the source file
- Test data: `testdata/` folder in the same package directory
- Fixture files a test reads (YAML, JSON, golden output) are committed under `testdata/`, one file per case when cases differ. Do not build them as inline strings written to `t.TempDir()`; reserve `t.TempDir()` for files the code under test creates or modifies

```
pkg/
├── artifacts.go
├── artifacts_test.go
└── testdata/
    └── artifact.yaml
```

## Testing Interface-Based Packages

**Prefer constructing the struct with injected function fields** (see `struct-patterns.md`'s "Function-Field Dependency Injection" section) over swapping package-level vars. Package-level var overrides are shared global state, are not safe under `t.Parallel()`, and require manual save/restore.

```go
// Good — struct fields injected per test case, safe for t.Parallel()
func TestIsInstalled(t *testing.T) {
    testCases := []struct {
        testName     string
        lookPathFunc LookPathFunc
        expected     bool
    }{
        {
            testName: "Pass is installed",
            lookPathFunc: func(file string) (string, error) {
                if file == "pass" {
                    return "/usr/bin/pass", nil
                }
                return "", errors.New("file not found")
            },
            expected: true,
        },
        {
            testName: "Pass is not installed",
            lookPathFunc: func(file string) (string, error) {
                return "", errors.New("file not found")
            },
            expected: false,
        },
    }

    for _, tc := range testCases {
        t.Run(tc.testName, func(t *testing.T) {
            t.Parallel()
            manager := &PassManager{LookPath: tc.lookPathFunc}
            result := manager.IsInstalled()
            assert.Equal(t, tc.expected, result)
        })
    }
}
```

**Legacy/discouraged pattern** — some existing packages still use a package-level `var` for the injected function, requiring manual save/restore and precluding `t.Parallel()`. Do not follow this pattern in new code; migrate to struct fields when touching these packages:

```go
// Discouraged — package-level var swapped in tests
func TestIsInstalled(t *testing.T) {
    testCases := []struct {
        testName     string
        lookPathFunc func(string) (string, error)
        expected     bool
    }{
        // ...
    }

    for _, tc := range testCases {
        t.Run(tc.testName, func(t *testing.T) {
            lookPath = tc.lookPathFunc // shared global state, no t.Parallel()
            manager := NewPassManager()
            result := manager.IsInstalled()
            assert.Equal(t, tc.expected, result)
        })
    }
}
```

## Testing Scope by Project

| Project | Unit Tests | E2E Tests |
|---------|-----------|-----------|
| CLI | `pkg/` and `internal/<command>/` (excluding `internal/cmd/`) | `test/e2e/` (compiled CLI binary) |
| Library / SDK | All packages | N/A |

## Fakes and Stubs

Use Go's implicit interfaces to keep small manual fakes easy to read:

- Keep the fake in the consumer package or its test file.
- Implement only the methods the test needs.

```go
type UserFetcher interface {
    FetchUser(id string) (*User, error)
}

type fakeUserFetcher struct {
    user  *User
    err   error
    calls int
}

func (fake *fakeUserFetcher) FetchUser(id string) (*User, error) {
    fake.calls++
    return fake.user, fake.err
}
```

Use a generated mock only when a large protocol or interaction-heavy test genuinely needs it. Do not introduce a mock framework merely to avoid writing a small fake.
