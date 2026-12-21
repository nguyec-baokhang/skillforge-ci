# CLI Publishing

Open-source CLI binary publishing with GoReleaser and GitHub Releases, Go module tagging, config file rules, and cross-platform credential storage.

## Binary Publishing (GoReleaser + GitHub Releases)

Publish static cross-platform binaries via **GoReleaser** to **GitHub Releases** targeting all three major operating systems on both `amd64` and `arm64`:

- `linux/amd64`, `linux/arm64`
- `darwin/amd64`, `darwin/arm64`
- `windows/amd64`, `windows/arm64`

Build with `CGO_ENABLED=0`, inject version metadata via `-ldflags`, and publish a SHA-256 `checksums.txt` file alongside the archives:

```yaml
---
version: 2

project_name: forge

builds:
  - id: forge
    main: ./cmd/forge
    binary: forge
    env:
      - CGO_ENABLED=0
    goos:
      - linux
      - darwin
      - windows
    goarch:
      - amd64
      - arm64
    ldflags:
      - -s -w
      - -X github.com/<org>/forge/internal/cmd.Version={{.Version}}
      - -X github.com/<org>/forge/internal/cmd.Commit={{.Commit}}
      - -X github.com/<org>/forge/internal/cmd.Date={{.Date}}

archives:
  - formats: [tar.gz]
    format_overrides:
      - goos: windows
        formats: [zip]

checksum:
  name_template: checksums.txt

changelog:
  disable: true
```

Feed the matching version section from `CHANGELOG.md` into GitHub Releases (e.g. via `--release-notes` in CI) so `CHANGELOG.md` remains the single source of truth.

## Go Module Publishing

Open-source Go CLIs and their `pkg/` packages are published through standard SemVer Git tags:

```bash
git tag -a v0.1.0 -m "Release v0.1.0"
git push origin v0.1.0
```

The public Go module proxy (`proxy.golang.org`) indexes tagged releases automatically when consumers run `go get` or `go install github.com/<org>/<app>/cmd/<app>@v0.1.0`. Follow Go's major-version import path rule (`/v2` suffix for `v2.0.0+`).

## Config File (`~/.<app>/config.yaml`)

Used for persistent non-credential CLI settings and flag defaults only. **Credentials are never stored in the config file** — they are managed exclusively through the 4-tier credential resolution order.

### Credential Resolution Order

1. **CLI flags** (highest priority)
2. **Environment variables** (e.g. `FORGE_TOKEN`)
3. **Cross-platform OS keyring**:
   - **macOS**: Keychain
   - **Linux**: Secret Service (`libsecret`) or `pass`
   - **Windows**: Windows Credential Manager
4. **Interactive TTY prompt** (lowest priority — fail with an actionable error naming the flag and env var when no TTY is attached)

### Extending the Config

1. Bind new Viper keys in `initConfig()` or via persistent flags (`bindFlags`)
2. Namespace keys by command group (e.g. `issues.default_repo`, `deploy.region`) to avoid collisions
3. Maintain backward compatibility or document breaking config changes under `Breaking Change` / `Action Required` in `CHANGELOG.md`
