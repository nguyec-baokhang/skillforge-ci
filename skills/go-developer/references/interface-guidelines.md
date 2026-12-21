# Interface Guidelines

Detailed examples for interface usage in Go projects.

## Discover Interfaces, Don't Create Them

Do not define an interface until there is a concrete need, such as test injection or multiple implementations. An interface created "just in case" adds complexity with no benefit.

```go
// Good — no interface needed, one implementation exists
type RegistryClient struct { ... }

func NewRegistryClient(...) *RegistryClient { ... }
```

```go
// Bad — premature abstraction with one implementation
type RegistryService interface {
    GetArtifact(repo, path string) (*Artifact, error)
    PutArtifact(repo, path string, data []byte) error
}

type registryClient struct { ... }

func NewRegistryService(...) RegistryService { ... }
```

## Keep Interfaces on the Consumer Side

The package that *uses* a dependency defines the interface it needs, not the package that *provides* the implementation. This keeps interfaces minimal and avoids forcing every consumer into the same abstraction.

```go
// Good — consumer defines the interface it needs (in a _test.go or consuming package)
type pluginDownloader interface {
    Download(name, version string) ([]byte, error)
}

func installPlugin(d pluginDownloader, name, version string) error {
    data, err := d.Download(name, version)
    // ...
}
```

## Return Concrete Types, Accept Interfaces

Return concrete types so callers can access the full API. Accept interfaces as parameters when the function needs decoupling from a specific implementation.

```go
// Good
func NewRegistryClient(baseURL, user, pass string) *RegistryClient { ... }

// Bad — returning an interface restricts all callers
func NewRegistryClient(baseURL, user, pass string) RegistryService { ... }
```

## When to Accept Interfaces

Use interfaces as **function parameters** for dependency injection and testability. Keep the interface at the smallest consumer boundary:

```go
// Good — accept interface for testability
type HTTPClient interface {
    Do(*http.Request) (*http.Response, error)
}

type Client struct {
    httpClient HTTPClient
}

func NewClient(httpClient HTTPClient) *Client {
    return &Client{httpClient: httpClient}
}
```

This pattern enables small fakes or test mocks without requiring the production implementation to know about a provider-owned interface.
