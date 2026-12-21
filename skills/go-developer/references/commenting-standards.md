# Commenting Standards

Detailed guidelines and examples for Go doc comments.

## Go Doc Comment Format

All exported types, vars, and functions need Go doc comments following the [Go documentation format](https://tip.golang.org/doc/comment).

### Good Function Comment

```go
// GetRepoURL gets the git repository URL based on repoPath and remoteName.
// The default remote is origin if not provided.
//
// Example:
//
//	url, err := GetRepoURL("/path/to/repo", "origin")
func GetRepoURL(repoPath string, remoteName *string) (string, error) {
    // ...
}
```

### Bad Function Comment

```go
// gets a repo url
func GetRepoURL(repoPath string, remoteName *string) (string, error) {
    // ...
}
```

## Function Comment Checklist

1. **First sentence** — Starts with the function name, describes what it does
2. **Parameters** — Document non-obvious parameters
3. **Return values** — Document what's returned, especially error conditions
4. **Errors** — Note specific error cases when relevant
5. **Environment variables** — Document any env vars the function reads
6. **Example section** — For complex functions, add an `Example:` block

## Non-Exported Function Comments

Brief purpose comment is sufficient. No need for the full doc comment format.

```go
// extractZip handles zip archive extraction to the destination directory.
func extractZip(opts ExtractArchiveOpts) error {
    // ...
}
```

## Test Function Comments

Describe the scenario being tested:

```go
// TestGetArtifact verifies artifact retrieval with valid/invalid inputs and various HTTP status codes.
func TestGetArtifact(t *testing.T) {
    // ...
}
```

## Inline Comments

Add inline comments only for complex logic where the "why" is not obvious from the code itself. Do not comment obvious operations.

```go
// Good — explains non-obvious behavior
// Get the repository URL from the remote configuration
if len(remote.Config().URLs) > 0 {
    repoURL = remote.Config().URLs[0]
}

// Bad — states the obvious
// Set repoURL to empty string
repoURL = ""
```

## Struct Comments

Document the purpose of the struct and any non-obvious fields:

```go
// CLIOpts contains options for configuring the Docker CLI wrapper.
type CLIOpts struct {
    BinaryPath string // Custom path to docker binary. If empty, uses PATH lookup.
}

// CLI provides methods for interacting with the Docker command-line tool.
type CLI struct {
    binaryPath string // Custom path to docker binary. Empty means use PATH lookup.
}
```

## Line Wrapping

Do **not** hard-wrap a single sentence across multiple comment lines to hit a fixed column width. `gofmt` does not reflow comments, and neither `golangci-lint` nor `revive` requires a wrap width, so a mid-sentence break is just visual noise.

This applies to every comment form, not only function comments: `//` comments, `/* */` blocks, `doc.go` package documentation, struct and field comments, and test comments.
Existing wrapped comments in a file are not a precedent; do not copy their wrapping.

Only start a new comment line for a genuinely separate thought — a new sentence, a distinct clause, or a list item. Keep each sentence on one line, even if it is long.

```go
// Good — one sentence per line; the break marks a new thought.
// LoadControllerConfig loads the controller configuration file from the path specified in the CONTROLLER_CONFIG_FILE environment variable.
func LoadControllerConfig() (*File, error) {

// Bad — a single sentence hard-wrapped mid-sentence at ~80 columns.
// LoadControllerConfig loads the controller configuration file from the path
// specified in the CONTROLLER_CONFIG_FILE environment variable.
func LoadControllerConfig() (*File, error) {
```

Line breaks that separate distinct sentences, paragraphs (`//`), or list items are correct and should be kept:

```go
// GetTimeRange resolves a TimeConfig into a concrete TimeRange.
//
// In delta mode it uses lastDate to determine the start of the range:
//   - if lastDate is non-nil, the range starts the day after that date
//   - if lastDate is nil (no prior data), the range defaults to yesterday only
//
// In manual mode it uses the StartDate/EndDate from the TimeConfig.
func GetTimeRange(tc *TimeConfig, lastDate *time.Time) (*TimeRange, error) {
```

The same applies to `doc.go` package documentation, where it is most often broken because the prose is long:

```go
/*
Good — one sentence per line.

Package archive provides utilities for creating and extracting archive files.
Supported formats include tar.gz and zip.
The package handles directory traversal, symlink resolution, and cross-platform path normalization.
*/

/*
Bad — sentences wrapped mid-sentence at ~80 columns.

Supported formats include tar.gz and zip. The package handles directory
traversal, symlink resolution, and cross-platform path normalization.
*/
```

### Self-check

Before finishing, scan every comment you wrote or edited, including `doc.go`.
A comment line that does not end in `.`, `:`, `;`, `?` or `!` and is followed by a continuation line of the same sentence is wrong.
`grep -nE '^\s*//.*[^.:;?!)]$' <file>` lists candidates for `//` comments, with false positives for list items and URLs.
`/* */` blocks are not caught by the grep, so read them by eye.
