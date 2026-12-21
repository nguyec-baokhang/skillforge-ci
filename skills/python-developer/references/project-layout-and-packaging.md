# Project Layout and Packaging

Use this reference when creating or changing a Python project's structure, `pyproject.toml`, dependency metadata, uv lock workflow, build validation, or publishing path.
Tool configuration belongs in [tooling](./tooling.md), and test organization belongs in [testing conventions](./testing-conventions.md).

## Contents

- Default project shape
- Module and package naming
- Public and private imports
- `pyproject.toml` anatomy
- Packaging standards
- Deployed and published packages
- Runtime, optional, and dev dependencies
- Optional dependency import guards
- uv workflow
- uv workspaces
- Optional custom indexes and credentials
- Versioning, releases, and publishing
- Distribution validation

## Default Project Shape

Use a `src/` layout for every library, SDK package, data package, and automation project that has importable project code.
The reason is correctness: `src/` prevents the test run from importing the working directory by accident, so tests exercise the installed package that will actually ship.

```text
.
├── .python-version
├── CHANGELOG.md
├── Makefile
├── README.md
├── conftest.py
├── pyproject.toml
├── uv.lock
├── scripts/
│   └── refresh_fixture_data.py
├── src/
│   └── inventory_reports/
│       ├── __init__.py
│       ├── _version.py
│       └── py.typed
└── tests/
    └── inventory_reports/
        └── test_exports.py
```

| Path | Owns |
| ---- | ---- |
| `src/<package>/` | Code that is installed into site-packages and imported by consumers. |
| `tests/` | Tests that import the installed package, not the repository root; see [testing conventions](./testing-conventions.md). |
| `scripts/` | Project automation and data tasks; see [scripting and automation](./scripting-and-automation.md). |
| `pyproject.toml` | Build backend, package metadata, dependency declarations, uv settings, and pointers to tool config. |
| `uv.lock` | uv-managed lock file committed to version control and never edited by hand. |
| `README.md` | User-facing package overview used by distribution metadata. |
| `CHANGELOG.md` | User-visible behavior changes by release. |
| `Makefile` | Standard project commands; concrete target wiring is owned by [tooling](./tooling.md). |
| `conftest.py` | Repository-wide pytest hooks, such as marking doctests `unit`; see [testing conventions](./testing-conventions.md#markers-and-pytest-policy). |
| `.python-version` | Development interpreter selection, matching the package floor. |

Do not place importable project packages at the repository root.
With a flat layout, `pytest` can pass while importing `./inventory_reports` directly even when the wheel would be missing files, package data, metadata, or dependencies.

```text
# Good
src/inventory_reports/__init__.py
tests/inventory_reports/test_exports.py

# Bad
inventory_reports/__init__.py
tests/test_exports.py
```

## Module and Package Naming

Use snake_case for importable packages and modules.
Use a normalized distribution name for installation and a snake_case import name for Python imports.

| Name Kind | Example | Rule |
| --------- | ------- | ---- |
| Distribution name | `inventory-reports` | Use lowercase normalized names with hyphens for package indexes. |
| Import package | `inventory_reports` | Use valid snake_case identifiers under `src/`. |
| Module name | `date_windows.py` | Name the domain concept the module provides. |
| Extra name | `excel` | Use normalized lowercase names; avoid names that differ only by `-`, `_`, or `.`. |

Never create Python packages or modules named `util`, `common`, `shared`, or `helpers`.
A package name should describe what it provides, not that it is reusable.

```python
# Good
from inventory_reports.dates import parse_fiscal_month
from inventory_reports.excel import write_workbook

# Bad
from inventory_reports.utils import parse_fiscal_month
from inventory_reports.common import write_workbook
```

Ask, "What domain does this serve?"
If the answer is "Excel export," put it in `excel.py` or `excel/`.
If the answer is "date windows," put it in `dates.py` or `date_windows.py`.
A scoped name such as `test_helpers.py` inside `tests/` is acceptable because it names the test-only scope; production packages should still name the domain.

## Public and Private Imports

Leading underscores mark modules, attributes, functions, classes, and packages as private.
Private names are implementation details and can change without a major release unless documented otherwise.

```text
src/inventory_reports/
├── __init__.py
├── _excel_xml.py
├── dates.py
└── exports.py
```

Use `__all__` when a module imports support symbols that should not leak into the public surface.
Use explicit `from .mod import Name as Name` re-exports when the package intentionally exposes a symbol and type checkers must treat it as public.
See [typing](./typing.md) for the type-checking angle.

```python
# Good: __init__.py
"""Inventory report generation."""

from .dates import DateWindow as DateWindow
from .exports import Report as Report
from .exports import build_report as build_report

__all__ = ["DateWindow", "Report", "build_report"]
```

```python
# Bad: __init__.py
from .dates import *
from .exports import *
```

Do not include private helper modules in user documentation or PEP 794 public import metadata.
If a private import must appear in metadata for collision detection, mark it private.

## `pyproject.toml` Anatomy

Keep `pyproject.toml` as the single standards-based description of how the project builds and what it publishes.
Use Hatchling as the PEP 517 build backend and uv for dependency and lock management.

```toml
# Build isolation: tools use this before they can read project code.
[build-system]
requires = ["hatchling>=1.30,<2"]
build-backend = "hatchling.build"

# PEP 621 project metadata: this becomes wheel and sdist metadata.
[project]
name = "inventory-reports"
description = "Generate inventory reporting data sets."
readme = "README.md"
requires-python = ">=3.14"
license = "MIT"
license-files = ["LICENSE"]
authors = [{ name = "Maintainers" }]
classifiers = [
  "Programming Language :: Python :: 3.14",
  "Typing :: Typed",
]
dependencies = [
  "httpx>=0.28",
]
dynamic = ["version"]
import-names = ["inventory_reports"]

# Optional runtime integrations: consumers opt in with inventory-reports[excel].
[project.optional-dependencies]
excel = [
  "openpyxl>=3.1",
]
postgres = [
  "psycopg[binary]>=3.2",
]

# Development-only requirements: these must not appear in wheel metadata.
[dependency-groups]
dev = [
  "anyio[trio]>=4",
  "pytest>=9",
  "pytest-cov>=5",
  "ruff>=0.14",
  "pyright>=1.1",
  "twine>=6",
  "validate-pyproject[all]>=0.24",
]

# Well-known labels help package indexes and tools render links consistently.
[project.urls]
Documentation = "https://docs.example.com/inventory-reports"
Repository = "https://github.com/example-org/inventory-reports"
Changelog = "https://github.com/example-org/inventory-reports/blob/main/CHANGELOG.md"

# One version source: Hatchling reads the value from this file at build time.
[tool.hatch.version]
path = "src/inventory_reports/_version.py"

# Wheel contents: ship only the import package from src/.
[tool.hatch.build.targets.wheel]
packages = ["src/inventory_reports"]

# Source distribution contents: include enough to rebuild and audit the wheel.
[tool.hatch.build.targets.sdist]
include = [
  "/CHANGELOG.md",
  "/LICENSE",
  "/README.md",
  "/pyproject.toml",
  "/src",
  "/tests",
]

# uv settings: bound uv to the feature series validated by this project.
[tool.uv]
required-version = ">=0.9,<0.10"
cache-keys = [
  { file = "pyproject.toml" },
  { file = "README.md" },
  { file = "src/inventory_reports/_version.py" },
  { file = "src/**/*.py" },
  { file = "src/**/py.typed" },
]

# Tool sections live here but are specified in sibling references.
[tool.ruff]
# See ./tooling.md.

[tool.pyright]
# See ./tooling.md.

[tool.pytest.ini_options]
# See ./testing-conventions.md.
```

| Block | What it is for |
| ----- | -------------- |
| `[build-system]` | Isolated build backend declaration from PEP 517 and PEP 518. |
| `[project]` | Publishable metadata from PEP 621, including dependencies and Python support. |
| `[project.optional-dependencies]` | Runtime extras that add optional integrations for consumers. |
| `[dependency-groups]` | Dev-only requirements for local checks, CI, scripts, and tools. |
| `[project.urls]` | Well-known project links rendered by package indexes and audit tools. |
| `[tool.hatch.*]` | Hatchling-specific version and artifact content configuration. |
| `[tool.uv]` and `[[tool.uv.index]]` | uv version bounds, build cache invalidation, and index policy. |
| `[tool.ruff]`, `[tool.pyright]`, `[tool.pytest.ini_options]` | Pointers to sibling references that own exact configuration. |

## Packaging Standards

Follow current packaging PEPs directly instead of relying on backend-specific behavior when a standard field exists.

| Standard | What it means for us |
| -------- | -------------------- |
| PEP 517 / 518 | Declare Hatchling in `[build-system]` so builds run in isolated environments with explicit backend requirements. |
| PEP 621 | Keep static project metadata in `[project]`; do not hide standard metadata in backend-specific tables. |
| PEP 639 | Use SPDX license expressions such as `MIT` or proprietary `LicenseRef-*` values with matching license files; do not invent unapproved legal text. |
| PEP 685 | Extra names are normalized lowercase names; reject names that collide after replacing runs of `-`, `_`, and `.` with `-`. |
| PEP 735 | Put dev-only requirements in `[dependency-groups]`; they are environment inputs and must not appear in wheel metadata. |
| PEP 751 | `pylock.toml` is the standard lock interchange format; keep `uv.lock` as the project lock and export `pylock.toml` only when a consumer requires it. |
| PEP 753 | Use well-known `project.urls` labels such as `Documentation`, `Repository`, and `Changelog`; avoid legacy `Home-page` metadata. |
| PEP 794 | Declare top-level imports with `import-names` and shared namespace roots with `import-namespaces`; mark private import names with `; private` when listed. |
| PEP 808 | Mark metadata dynamic only when the backend genuinely computes or extends it; static metadata should remain statically inspectable. |
| PEP 440 | Write version and uv requirement specifiers with standard compatible syntax such as `>=3.14` and `>=0.9,<0.10`. |
| PEP 508 | Write dependency specifiers with names, extras, version bounds, direct references, and environment markers only when needed. |
| PEP 561 | Include `py.typed` in each typed package so type checkers treat the distribution as typed; see [typing](./typing.md). |
| PEP 420 | Use implicit namespace packages only when multiple distributions intentionally share one import namespace; every distribution sharing that namespace must omit `__init__.py` at the namespace root. |
| PEP 723 | Inline script metadata belongs to standalone scripts; see [scripting and automation](./scripting-and-automation.md). |

Deployed-only packages that must never be uploaded to PyPI include the `Private :: Do Not Upload` classifier, because PyPI rejects that classifier as an explicit guardrail.
Published PyPI distributions must omit `Private :: Do Not Upload`.

## Deployed and Published Packages

A published package is uploaded to PyPI (or another package index) for other projects to install.
A deployed package is installed only into its own runtime, such as a container image or serverless function (for example AWS Lambda), and is never uploaded.
Some rules exist only to protect consumers of a published artifact; do not demand them from a deployed package.

| Rule | Published | Deployed |
| ---- | --------- | -------- |
| `src/` layout | Required | Required |
| `py.typed` in each typed package | Required | Required |
| Exactly one version source | Required | Required |
| `Private :: Do Not Upload` classifier | Forbidden (PyPI rejects it) | Required (prevents accidental upload) |
| `test-dist` target and [distribution validation](#distribution-validation) | Required | Not required |
| `license` and `license-files` metadata | Required | Not required |
| `import-names` metadata | Required | Not required |
| [Publishing](#publishing) rules | Required | Not applicable |
| Full front-door `__init__.py` docstring from [commenting standards](./commenting-standards.md#module-docstrings-as-the-package-front-door) | Required | Not required |

The `src/` layout still keeps tests honest about what the image installs.
`py.typed` lets sibling packages type-check against the code, and one version source keeps the version the runtime reports consistent with the build.
On a deployed-only package, the `Private :: Do Not Upload` classifier ensures PyPI refuses any accidental publish attempt; on a published PyPI package, omit it so uploads succeed.

## Runtime, Optional, and Dev Dependencies

Declare a dependency where it is needed by an import.
Do not rely on transitive dependencies for packages your code imports directly.

| Dependency Kind | Put It In | Decision Rule |
| --------------- | --------- | ------------- |
| Runtime | `[project].dependencies` | Code under `src/<package>/` imports it during normal use. |
| Optional runtime | `[project.optional-dependencies]` | Only a named feature or integration imports it. |
| Development | `[dependency-groups].dev` | Tools for linting, formatting, type checking, tests, docs, builds, or local automation. |

Prefer the standard library when it meets the need.
Add a third-party dependency only when it materially reduces risk or complexity, and capture that reason in code review or documentation.

Use lower bounds based on APIs the project actually uses.
Add an upper bound only after demonstrating an incompatibility or when the dependency's own compatibility policy requires it.
Do not pin runtime dependencies exactly in a library unless the project has proven that only one version is safe.

```toml
# Good: lower bound reflects the API used.
dependencies = ["httpx>=0.28"]
```

```toml
# Bad: exact runtime pin blocks compatible security and bugfix releases.
dependencies = ["httpx==0.28.1"]
```

Every direct import needs a direct dependency declaration.
If `inventory_reports.excel` imports `openpyxl`, declare `openpyxl` in the `excel` extra even when another optional dependency currently pulls it in.

## Optional Dependency Import Guards

Guard optional imports at the narrowest boundary that needs the dependency.
Catch `ModuleNotFoundError`, check `error.name` against the direct import package, and re-raise unrelated failures so broken transitive imports are not misreported as missing extras.

```python
# Good
try:
    import openpyxl
except ModuleNotFoundError as error:
    if error.name != "openpyxl":
        raise
    raise ImportError(
        'Excel export requires the optional dependency: install "inventory-reports[excel]".'
    ) from error
```

```python
# Bad
try:
    import openpyxl
except ModuleNotFoundError as error:
    raise ImportError('Install "inventory-reports[excel]".') from error
```

The bad pattern hides real defects.
If `openpyxl` imports a missing or broken transitive dependency, the caller needs the original failure, not a misleading installation hint.

When the distribution name and import name differ, compare `error.name` with the imported top-level module.
For example, a dependency installed as `Pillow` is imported as `PIL`, so the guard checks `error.name != "PIL"` and the message names the install extra.

## uv Workflow

Use uv for environment creation, dependency changes, locking, running commands, and builds.
Commit `uv.lock` and never edit it by hand.

| Command | Use |
| ------- | --- |
| `uv sync --locked` | Install the locked project environment and fail if `uv.lock` is stale. |
| `uv add <requirement>` | Add a runtime dependency and update `pyproject.toml` plus `uv.lock`. |
| `uv add --optional <extra> <requirement>` | Add a dependency to a named optional extra. |
| `uv add --dev <requirement>` | Add a development dependency to the dev dependency group. |
| `uv run --locked <command>` | Run commands in the project environment without silently resolving a stale lock. |
| `uv lock` | Intentionally resolve or update the lock file. |
| `uv lock --check` | Validate that the lock file is fresh without mutating it. |
| `uv build --no-sources` | Build release artifacts without development source overrides. |
| `uvx <tool>` | Run an isolated tool without adding it to the project. |

Automation always passes `--locked` for sync and run commands.
A stale lock should fail CI instead of silently resolving new packages.

Use `uv lock --check` as the validation command.
Plain `uv lock` is not validation because it can mutate `uv.lock`.

Bound `tool.uv.required-version` to the uv feature series the project has validated.
Do not leave the version unbounded when the project relies on specific features such as dependency groups, private-index settings, cache keys, or lock export formats.

Keep build cache keys aligned with files that affect the wheel: `pyproject.toml`, README metadata, the version file, Python source, package data, and `py.typed` markers.
If a generated metadata source is introduced, add it to `tool.uv.cache-keys` or the build may reuse a stale artifact.

Export a standard lock file only for consumers that require it:

```bash
uv export --format pylock.toml
```

Do not replace `uv.lock` with an exported file for normal project development.

## uv Workspaces

The samples in this skill assume one package per repository.
When one repository holds several packages, make it a uv workspace with one root `uv.lock`, and put each member under `packages/<member>/` with its own `pyproject.toml`, `src/`, and `tests/`.

```toml
# Root pyproject.toml
[tool.uv.workspace]
members = ["packages/*"]
```

Each member keeps the single-package rules: its own `src/` layout, `py.typed`, one version source, and its own metadata.
Shared tool configuration, the dev dependency group, the root `conftest.py`, and the `Makefile` live at the workspace root.

Adapt the single-package samples by listing every member's paths explicitly:

| Setting | Single package | Workspace |
| ------- | -------------- | --------- |
| Ruff `src` | `["src", "tests", "scripts"]` | Each member's `src` and `tests`, plus `scripts`, such as `["packages/core/src", "packages/core/tests", "packages/api/src", "packages/api/tests", "scripts"]`. |
| pyright `include` | `["src", "tests", "scripts"]` | Each member's `src` and `tests`, plus `scripts`. |
| pyright `strict` | `["src"]` | Each member's `src`, such as `["packages/core/src", "packages/api/src"]`. |
| pytest `testpaths` | `["tests", "src"]` | Each member's `tests` and `src`, plus `scripts` only when scripts carry doctests. |
| Coverage source | `--cov=src` | Name the import packages in `[tool.coverage.run] source_pkgs`, such as `["inventory_core", "inventory_api"]`, and pass a bare `--cov`; `source_pkgs` follows the import, not the path. |

Keep `--import-mode=importlib` from the base pytest sample.
It matters more here: pytest's default `prepend` mode fails collection with an import file mismatch when two members both have `tests/test_client.py`.

| Command | Use |
| ------- | --- |
| `uv add --package <member> <requirement>` | Add a dependency to one member; a sibling member becomes a `{ workspace = true }` source automatically. |
| `uv sync --all-packages --locked` | Install every member into the shared environment; the `Makefile` `sync` target adds `--all-packages`. |
| `uv build --package <member> --no-sources` | Build one member's artifacts for `test-dist`. |

## Optional Custom Indexes and Credentials

Open-source projects use public PyPI by default and need no `[[tool.uv.index]]` block.
When a project consumes a custom or private package index, declare it without embedded credentials and preserve uv's default `first-index` strategy to prevent dependency-confusion attacks.

```toml
[[tool.uv.index]]
name = "custom-index"
url = "https://packages.example.com/simple"
explicit = true
authenticate = "always"
```

Keep the URL credential-free.
Credentials come from `~/.netrc` or uv's index environment variables.

```text
machine packages.example.com
  login <username>
  password <token>
```

```bash
export UV_INDEX_CUSTOM_INDEX_USERNAME="<username>"
export UV_INDEX_CUSTOM_INDEX_PASSWORD="<token>"
```

Never commit credentials to `pyproject.toml`, `uv.lock`, `README.md`, shell scripts, CI examples, or test fixtures.
Use placeholder values only in documentation.

Do not change `index-strategy` to `unsafe-best-match`.
That behavior combines candidates across indexes and weakens dependency-confusion protection.

## Versioning and Releases

Use semantic versioning for published distributions.
Treat the package's importable surface and install contract as the compatibility boundary.

| Change | Version Impact |
| ------ | -------------- |
| Add a backward-compatible public function, class, module, or extra | Minor release. |
| Fix behavior without changing the documented contract | Patch release. |
| Remove or rename an import path | Major release. |
| Change a public function signature or return shape incompatibly | Major release. |
| Change documented exception types callers catch | Major release. |
| Remove an extra or move dependencies out of it incompatibly | Major release. |
| Raise `requires-python` above the previous floor | Major release. |

Keep exactly one version source.
Either store a static `version` in `[project]` or mark `version` dynamic and configure one backend-owned source, such as `src/<package>/_version.py`.
Do not add a second file, environment variable, or package import path that can disagree.

Follow the repository's commit message convention, such as Conventional Commits (`feat(parser): message`); do not introduce a different one.
When release tooling classifies changes from commit messages, configure it for the convention the repository already uses.
Update `CHANGELOG.md` for user-visible behavior, dependency extras, Python floor changes, and migration notes.
Do not include internal-only refactors unless they affect users or operators.

Library code never prints and never configures global logging during release tasks.
Release scripts should report progress; packages should return values or raise exceptions.

## Publishing

Build and validate artifacts before publishing.
Publishing is a deployment step, not a substitute for `test-dist` validation.

| Rule | Why |
| ---- | --- |
| Publish only artifacts produced by the validated build. | Prevents publishing a wheel different from the one tested. |
| Keep publish credentials out of project files. | Tokens rotate independently and must not enter source control. |
| Keep build and publish permissions separated when CI supports it. | A build job should not automatically have upload authority. |
| Omit `Private :: Do Not Upload` on published PyPI packages. | Public PyPI rejects distributions carrying that classifier; reserve it for deployed-only packages. |

Prefer PyPI Trusted Publishers (OIDC) in GitHub Actions, or pass a CI-managed token via environment variable:

```bash
uv publish dist/*
```

Do not document real repository tokens, usernames, or passwords in the project.

## Distribution Validation

A `test-dist` style check must prove that the artifacts install and work outside the source tree.
Run it for changes to package layout, metadata, dependencies, extras, versioning, build config, or release automation.

The check must:

1. Clear stale output such as `dist/` before building.
2. Run `uv build --no-sources`.
3. Build both an sdist and a wheel.
4. Build a wheel from the sdist, not only from the working tree.
5. Install each artifact in an isolated non-project environment.
6. Import and exercise a minimal public API from each installed artifact.
7. Audit metadata with `validate-pyproject` and `twine check`.
8. Inspect the built wheel for expected package files, `py.typed`, and metadata fields.

Use project-local scratch paths for validation environments.
Do not rely on the current editable environment, because it can mask missing package data or undeclared dependencies.

```bash
rm -rf dist .dist-check
uv build --no-sources
uvx --with 'packaging>=24.2' validate-pyproject pyproject.toml
uvx twine check dist/*
```

Metadata inspection should confirm:

- `METADATA` contains the expected `Name`, `Version`, `Requires-Python`, `License-Expression` or license field, `Classifier`, `Project-URL`, `Provides-Extra`, `Requires-Dist`, and PEP 794 import metadata.
- Development dependency groups do not appear as wheel runtime requirements.
- Optional extras appear only for dependencies consumers can request.
- The wheel contains the expected `src/<package>` modules after installation, not the source path itself.
- Every typed package includes `py.typed`.
- Private helper modules are absent from public documentation and marked private in import metadata when listed.

The minimal public API exercise should import through the documented package path and call one cheap deterministic operation.
Do not import private modules as the smoke test; private imports can pass while public re-exports are broken.

```python
# Good
from inventory_reports import DateWindow

window = DateWindow.from_month("2026-10")
assert window.label == "2026-10"
```

```python
# Bad
from inventory_reports._dates import DateWindow
```

For optional dependencies, validate both sides of the guard.
One isolated install should omit the extra and assert the actionable `ImportError`.
Another should install the extra and import the feature successfully.
