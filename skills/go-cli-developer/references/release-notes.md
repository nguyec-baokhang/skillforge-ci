# Release Notes and Changelog

Conventions for maintaining a single `CHANGELOG.md` that serves both maintainers and end users and drives GitHub Releases.

## Single Source of Truth (`CHANGELOG.md`)

Keep all release history in a single root `CHANGELOG.md` following [Keep a Changelog](https://keepachangelog.com/) and [Semantic Versioning](https://semver.org/). Do not maintain duplicate `docs/release-notes/vX.Y.Z.md` files; extract the version section from `CHANGELOG.md` when publishing a GitHub Release.

**Newest versions appear at the top**, directly below `## [Unreleased]`.

## Format

```markdown
# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.33.0] - 2026-04-15

### Breaking Change: Config File No Longer Supported for Credentials

To prevent plaintext secrets on disk, credentials are no longer read from `~/.forge/config.yaml`.

#### Action Required

Remove `token` and `password` keys from `~/.forge/config.yaml` and re-authenticate with `forge login` or set `FORGE_TOKEN` in CI ([#142](https://github.com/<org>/forge/pull/142)).

### Added

- Added `--all` flag to `forge sync` to synchronize all configured targets in one run ([#138](https://github.com/<org>/forge/pull/138)).
- Added Windows `arm64` release binaries to GitHub Releases ([#140](https://github.com/<org>/forge/pull/140)).

### Changed

- Upgraded the Go toolchain to 1.25 ([#139](https://github.com/<org>/forge/pull/139)).

### Fixed

- Fixed a nil pointer crash when reading an empty config file ([#141](https://github.com/<org>/forge/pull/141)).

[Unreleased]: https://github.com/<org>/forge/compare/v0.33.0...HEAD
[0.33.0]: https://github.com/<org>/forge/compare/v0.32.0...v0.33.0
```

## Content Guidelines

| Guideline | Details |
|-----------|---------|
| Categories | Use standard Keep a Changelog headings (`Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`), omitting empty sections |
| Breaking changes | Add a `### Breaking Change: <Title>` subsection with a `#### Action Required` migration note so users know exactly what to do |
| Links | Link each entry to its GitHub PR or issue (`[#123](...)`) and maintain compare links at the bottom of the file |
| Audience | Write user-facing descriptions of what changed and why it matters — avoid internal implementation details |
| Scope | Omit internal-only refactors that have no user-visible impact |

## Checklist for Cutting a Release

1. Move entries from `## [Unreleased]` under a new `## [X.Y.Z] - YYYY-MM-DD` heading at the top
2. Ensure every breaking change has a `Breaking Change:` heading and an `Action Required` subsection
3. Verify PR/issue links and add the new version compare link at the bottom of `CHANGELOG.md`
4. Use the new version section as the GitHub Release body (via GoReleaser or `gh release create`)
