# Struct Patterns

Detailed examples for struct design decisions in Go projects.

## Struct & Constructor With Defaults

```go
// Good
type ServerConfig struct {
    Host string
    Port int
}

func NewServerConfig() *ServerConfig {
    return &ServerConfig{
        Host: "localhost",
        Port: 8080,
    }
}

func main() {
    server := NewServerConfig()
    server.Port = 80
}
```

## Struct & Constructor With Required Fields

```go
// Good
type ServerConfig struct {
    Host string // Required
    Port int
}

func NewServerConfig(opts *ServerConfig) (*ServerConfig, error) {
    if opts.Host == "" {
        return nil, errors.New("host is required")
    }
    return &ServerConfig{
        Host: opts.Host,
        Port: 8080,
    }, nil
}

func main() {
    opts := &ServerConfig{
        Host: "localhost",
        Port: 80,
    }
    server, err := NewServerConfig(opts)
    // ...
}
```

## Concrete Type Design (Accept Interfaces, Return Structs)

Constructors return `*ConcreteType`, not an interface, so callers retain the full API and IDE support.

```go
// Good — returns concrete type; injectable dependencies are struct fields,
// not package-level vars (see "Function-Field Dependency Injection" below)
type CLIOpts struct {
    BinaryPath string
}

type CLI struct {
    binaryPath string
    stat       func(name string) (os.FileInfo, error)
    lookPath   func(binary string) (string, error)
}

func NewCLI() *CLI {
    return NewCLIWithOpts(nil)
}

func NewCLIWithOpts(opts *CLIOpts) *CLI {
    if opts == nil {
        opts = &CLIOpts{}
    }
    return &CLI{
        binaryPath: opts.BinaryPath,
        stat:       os.Stat,
        lookPath:   exec.LookPath,
    }
}

func (c *CLI) IsInstalled() bool {
    if c.binaryPath != "" {
        _, err := c.stat(c.binaryPath)
        return err == nil
    }
    _, err := c.lookPath("docker")
    return err == nil
}

func (c *CLI) GetVersion(ctx context.Context) (string, error) {
    // ...
}
```

## Function-Field Dependency Injection (Preferred over Package-Level Vars)

When a struct needs to call out to an external dependency (`exec.LookPath`, `exec.Command`, a network call, a clock), inject it as a **function-typed field** set by the constructor. This keeps the dependency explicit in the struct's shape, avoids shared global mutable state, and lets tests construct isolated instances that are safe under `t.Parallel()` with no save/restore boilerplate.

```go
// Good — function-typed field injected via constructor
type NowFunc func() time.Time

type TokenCache struct {
    now   NowFunc
    token string
    exp   time.Time
}

func NewTokenCache() *TokenCache {
    return &TokenCache{now: time.Now}
}

func (c *TokenCache) Valid() bool {
    return c.token != "" && c.now().Before(c.exp)
}

func (c *TokenCache) Set(token string, ttl time.Duration) {
    c.token = token
    c.exp = c.now().Add(ttl)
}

// Test — each test case gets its own instance, safe for t.Parallel()
func TestTokenCacheValid(t *testing.T) {
    fixed := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
    cache := &TokenCache{now: func() time.Time { return fixed }}
    cache.Set("abc", time.Minute)
    // assertions...
}
```

```go
// Bad — package-level var swapped in tests
var now = time.Now

type TokenCache struct {
    token string
    exp   time.Time
}

func (c *TokenCache) Valid() bool {
    return c.token != "" && now().Before(c.exp)
}

func TestTokenCacheValid(t *testing.T) {
    orig := now
    defer func() { now = orig }() // must remember to restore
    now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
    // not safe for t.Parallel() — now is shared global state
}
```

**Why struct fields win:**

| Concern | Package-level `var` | Struct field |
|---------|---------------------|--------------|
| Shared global state | Yes — one value for the whole package | No — scoped to the instance |
| `t.Parallel()` safe | No — concurrent tests race on the same var | Yes — each instance is independent |
| Save/restore boilerplate | Required (`defer func() { now = orig }()`) | None |
| Dependency visibility | Hidden in package internals | Explicit in the struct's fields |

This mirrors the caching rule (`references/caching.md`): construct one instance per logical scope, never rely on a package-level global.

## When Package-Level Functions Are Preferred

Use a package-level function when the operation is **stateless**: it takes input, does work, and returns a result without shared configuration.

```go
// Good — stateless operation
func ParseConfig(path string) (*Config, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, err
    }
    var cfg Config
    if err := yaml.Unmarshal(data, &cfg); err != nil {
        return nil, err
    }
    return &cfg, nil
}
```

```go
// Bad — unnecessary struct just to hold a path
type ConfigParser struct {
    Path string
}

func NewConfigParser(path string) *ConfigParser {
    return &ConfigParser{Path: path}
}

func (p *ConfigParser) Parse() (*Config, error) {
    data, err := os.ReadFile(p.Path)
    // ...
}
```

## When an Options Struct Parameter Is Preferred

Use an options struct as a **function parameter** when the operation is stateless but has multiple configurable knobs. The struct is input, not a receiver.

```go
// Good — options struct as parameter to a function
type SyncOptions struct {
    Source      string
    Destination string
    DryRun      bool
    Concurrency int
}

func SyncArtifacts(opts SyncOptions) error {
    // ...
}
```

## When a Struct With Constructor IS Justified

Use a struct when the object holds **real state** shared across method calls: a connection, authenticated client, compiled resource, or pool.

```go
// Good — meaningful state (HTTP client + auth)
type RegistryClient struct {
    baseURL  string
    username string
    password string
    client   *http.Client
}

func NewRegistryClient(baseURL, username, password string) *RegistryClient {
    return &RegistryClient{
        baseURL:  baseURL,
        username: username,
        password: password,
        client:   &http.Client{Timeout: 30 * time.Second},
    }
}

func (c *RegistryClient) GetArtifact(repo, path string) (*Artifact, error) {
    // Uses c.client, c.baseURL, c.username, c.password
}
```

## Quick Reference

| Pattern | When to Use | Example |
|---------|-------------|---------|
| Package-level function | Stateless operation, no shared config | `os.ReadFile(path)` |
| Options struct as parameter | Stateless but multiple config knobs | `SyncArtifacts(opts)` |
| Struct with constructor | Meaningful state across method calls | `sql.Open(driver, dsn)` → `*sql.DB` |
| Plain struct literal | Config/data with no validation needed | `ServerConfig{Host: "localhost", Port: 80}` |
