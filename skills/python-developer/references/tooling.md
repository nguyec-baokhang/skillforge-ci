# Tooling

Use this reference when configuring or reviewing the Python quality toolchain: Ruff, pyright, pre-commit, markdownlint, and the standard `Makefile`.
Packaging and dependency workflow belongs in [project layout and packaging](./project-layout-and-packaging.md), and pytest structure belongs in [testing conventions](./testing-conventions.md).

The governing principle is separation of checks from edits.
A check command never edits files, and an edit command never doubles as a gate.
`make lint` checks; `make fix` edits.
CI runs the checker.

## Contents

- Toolchain orientation
- Standard Makefile
- Ruff configuration and format
- Suppressions policy
- pyright configuration
- pre-commit
- Validation ladder
- Editor and agent integration
- Dependency maintenance
- CI expectations

## Toolchain Orientation

| Tool | Role | Command |
| ---- | ---- | ------- |
| uv | Creates the environment, enforces the lock, runs tools, builds artifacts, and owns `uv.lock`; see [project layout and packaging](./project-layout-and-packaging.md) for dependency changes. | `uv sync --locked` and `uv run --locked <tool>` |
| Ruff lint | Enforces Python lint rules, imports, security checks, logging rules, docstring style, and pytest style. | `uv run --locked ruff check .` |
| Ruff format | Formats Python code; do not run Black in the same project. | `uv run --locked ruff format --check .` |
| pyright | Type-checks `src/` strictly and keeps `tests/` plus `scripts/` honest without making fixtures painful. | `uv run --locked pyright` |
| pytest | Runs the test suite through project configuration; pytest conventions live in [testing conventions](./testing-conventions.md). | `uv run --locked pytest -m "unit"` |
| pre-commit | Runs file checks, Ruff, lock freshness, markdownlint, type checking, and unit tests before review. | `uv run --locked pre-commit run --all-files` |
| markdownlint | Checks Markdown style through pre-commit so reference files stay lint-clean. | `uv run --locked pre-commit run markdownlint-cli2 --all-files` |

## Standard Makefile

Every project has one `Makefile` that wraps the tools.
Do not copy tool invocations into CI jobs, shell scripts, or README snippets when a target exists.

Every target wraps its tool so local and CI runs share one definition.
Automation uses `uv run --locked` so a stale lock fails instead of silently resolving new packages.
CI calls `make` targets rather than inlining tool commands.
An inlined `pytest tests ...` overrides `testpaths` and silently skips doctests collected from `src/`.

```makefile
SHELL := /bin/sh
.DEFAULT_GOAL := help

UV ?= uv
PYTHON ?= python
PACKAGE_IMPORT ?= inventory_reports
DIST_CHECK_DIR ?= .dist-check

.PHONY: help sync lock lint fix typecheck unit-test test-cov test-dist pre-commit clean

help:
	@printf '%s\n' 'Targets:'
	@printf '%s\n' '  sync        Install the locked development environment.'
	@printf '%s\n' '  lock        Resolve or update uv.lock intentionally.'
	@printf '%s\n' '  lint        Check lock freshness, Ruff lint, Ruff format, and pyright.'
	@printf '%s\n' '  fix         Apply Ruff safe fixes and formatting.'
	@printf '%s\n' '  typecheck   Run pyright.'
	@printf '%s\n' '  unit-test   Run unit tests through pytest configuration.'
	@printf '%s\n' '  test-cov    Run coverage through pytest configuration.'
	@printf '%s\n' '  test-dist   Build and smoke-test distribution artifacts.'
	@printf '%s\n' '  pre-commit  Run the full pre-commit suite.'
	@printf '%s\n' '  clean       Remove generated local artifacts.'

sync:
	@$(UV) sync --locked --all-extras --group dev

lock:
	@$(UV) lock

lint:
	@$(UV) lock --check
	@$(UV) run --locked ruff check .
	@$(UV) run --locked ruff format --check .
	@$(MAKE) typecheck

fix:
	@$(UV) run --locked ruff check --fix .
	@$(UV) run --locked ruff format .

typecheck:
	@$(UV) run --locked pyright

unit-test:
	@$(UV) run --locked pytest -m "unit"

test-cov:
	@$(UV) run --locked pytest --cov --cov-branch --cov-report=term-missing --cov-report=xml

test-dist: clean
	@rm -rf dist $(DIST_CHECK_DIR)
	@$(UV) build --no-sources
	@$(UV) run --locked validate-pyproject pyproject.toml
	@$(UV) run --locked twine check dist/*
	@$(PYTHON) -c 'import glob; assert glob.glob("dist/*.whl"), "wheel was not built"; assert glob.glob("dist/*.tar.gz"), "sdist was not built"'
	@mkdir -p $(DIST_CHECK_DIR)
	@$(UV) venv --clear $(DIST_CHECK_DIR)/wheel
	@$(UV) pip install --python $(DIST_CHECK_DIR)/wheel/bin/python --no-deps dist/*.whl
	@$(DIST_CHECK_DIR)/wheel/bin/python -c "import $(PACKAGE_IMPORT)"
	@$(UV) venv --clear $(DIST_CHECK_DIR)/sdist
	@$(UV) pip install --python $(DIST_CHECK_DIR)/sdist/bin/python --no-deps dist/*.tar.gz
	@$(DIST_CHECK_DIR)/sdist/bin/python -c "import $(PACKAGE_IMPORT)"

pre-commit:
	@$(UV) run --locked pre-commit run --all-files

clean:
	@rm -rf .coverage .dist-check .mypy_cache .pytest_cache .ruff_cache build coverage.xml dist htmlcov
	@find . -type d -name '__pycache__' -prune -exec rm -rf {} +
	@find . -type d -name '*.egg-info' -prune -exec rm -rf {} +
```

Set `PACKAGE_IMPORT` to the import package that represents the public smoke test.
Keep the smoke test cheap and public; `import package_name` is the floor, not the ceiling.
Do not smoke-test a private module because private imports can pass while public re-exports are broken.

pytest-bdd scenarios run through the existing pytest targets.
A project that uses behave adds a `bdd-test` target; see [BDD testing](./bdd-testing.md#behave).

`lock` is intentionally mutating.
Use it when changing dependencies or accepting Renovate output, then review the resulting `uv.lock` diff.
Use `uv lock --check` in `lint` and CI when the goal is validation.

### Multi-Language Repositories

When the `Makefile` also serves Terraform, Go, or another language, the unprefixed target names collide.
Prefix each language's targets instead, such as `py-lint`, `py-fix`, `py-typecheck`, `py-unit-test`, and `py-test-cov`, and keep the rest of each name standard so the mapping stays obvious.
The rules that matter still apply: every check has a target, checks never edit, and CI calls the targets.
Unprefixed aggregate targets such as `lint` and `unit-test` that run every language's prefixed target are recommended, not required.
Do not report prefixed names as a deviation in a multi-language repository.

## Ruff Configuration

Ruff is the linter and formatter for Python code.
Configure it in `pyproject.toml` so editors, local runs, pre-commit, and CI read the same policy.

```toml
[tool.ruff]
target-version = "py314"
line-length = 100
src = ["src", "tests", "scripts"]
extend-exclude = [
  ".dist-check",
  "build",
  "dist",
]

[tool.ruff.lint]
select = [
  "A",
  "ANN",
  "ARG",
  "B",
  "C4",
  "D",
  "DTZ",
  "E",
  "ERA",
  "F",
  "G",
  "I",
  "LOG",
  "N",
  "PTH",
  "PT",
  "RET",
  "RUF",
  "S",
  "SIM",
  "T20",
  "UP",
  "W",
]
ignore = [
  "D100",
  "D104",
]

[tool.ruff.lint.per-file-ignores]
"tests/**/*.py" = [
  "D101",
  "D102",
  "D103",
  "S101",
]

[tool.ruff.lint.pydocstyle]
convention = "google"

[tool.ruff.format]
quote-style = "double"
indent-style = "space"
line-ending = "auto"
docstring-code-format = true
```

`TC` is deliberately disabled.
Public annotation names must remain importable at runtime because frameworks, documentation tools, and callers can evaluate them with `typing.get_type_hints()`.
See [typing](./typing.md) for the runtime-introspection rule.

| Rule group | Enforces |
| ---------- | -------- |
| `E`, `W`, `F` | pycodestyle and pyflakes correctness: syntax-level mistakes, undefined names, unused imports, and spacing errors that are not delegated to the formatter. |
| `I` | Import sorting, grouping, and stability without a separate isort dependency. |
| `N` | Python naming conventions for modules, classes, functions, arguments, and methods. |
| `UP` | pyupgrade rewrites that stay aligned with `target-version = "py314"`. |
| `B` | flake8-bugbear checks for likely bugs such as mutable defaults, loop-variable surprises, and unsafe patterns. |
| `A` | Builtin shadowing checks so names like `list`, `id`, and `input` stay available and unambiguous. |
| `C4` | Comprehension simplifications that keep collection transformations direct. |
| `SIM` | Simplify rules for needless branches, redundant conditionals, and verbose constructs. |
| `RET` | Return-path consistency, including unnecessary `else` blocks after `return`. |
| `PTH` | `pathlib` usage instead of stringly `os.path` manipulation. |
| `T20` | No `print`; library code returns data or raises exceptions and never writes to stdout. |
| `LOG` | Logging correctness, including invalid logging calls and exception logging mistakes. |
| `G` | No f-strings or eager formatting in log calls, so structured logging and lazy formatting keep working. |
| `DTZ` | Timezone-aware datetime construction and parsing. |
| `S` | Bandit security rules, including dangerous subprocess shell usage. |
| `ARG` | Unused argument detection, which catches drift in callbacks, fixtures, and public APIs. |
| `RUF` | Ruff-native correctness and modernization rules not covered by the upstream plugin families. |
| `ANN` | Function and method annotations that support pyright and public API review. |
| `D` | Docstring presence and shape with the Google docstring convention. |
| `PT` | pytest style rules; detailed pytest structure belongs in [testing conventions](./testing-conventions.md). |
| `ERA` | Commented-out code removal so dead experiments do not become review noise. |

Keep selected groups explicit.
Do not use `ALL` because new Ruff releases can add opinionated or preview rule families that are not yet a project standard.

## Ruff Format

Ruff format is the formatter.
Do not also run Black; two formatters create noisy diffs and disagree over edge cases.

`make lint` runs `ruff format --check`.
`make fix` runs `ruff format`.
Ruff formats the Python 3.14 `except A, B:` form correctly, so do not preserve manual spacing for that syntax.

```python
# Good
try:
    parse_record(record)
except ValueError, TypeError:
    raise InvalidRecordError("record has invalid fields")
```

## Suppressions Policy

Fix the finding rather than silencing it.
Suppressions are rare reviewable exceptions, not a way to keep a broad rule set quiet.

When a suppression is genuinely justified, scope it to one rule and give the reason on the same line.
Blanket `# noqa` comments and file-level disables are not acceptable.

```python
# Good
payload = pickle.loads(raw_payload)  # noqa: S301 - trusted local object from the same process.


# Bad
payload = pickle.loads(raw_payload)  # noqa
```

Use the same rule for pyright.
Prefer a named pyright diagnostic over a blanket `# type: ignore`.

```python
# Good
value = plugin.load()  # pyright: ignore[reportUnknownMemberType] - plugin API is runtime-discovered.


# Bad
value = plugin.load()  # type: ignore
```

If a suppression appears more than once, stop and model the boundary.
Add a parser, a `Protocol`, a fake, a typed adapter, or a narrower exception path instead of spreading ignores.

## pyright Configuration

pyright is the source of truth for static typing.
Run it from the locked uv environment so editor, local, and CI diagnostics agree.

```toml
[tool.pyright]
pythonVersion = "3.14"
pythonPlatform = "All"
venvPath = "."
venv = ".venv"
include = [
  "src",
  "tests",
  "scripts",
]
exclude = [
  "**/__pycache__",
  ".dist-check",
  ".venv",
  "build",
  "dist",
]
typeCheckingMode = "standard"
strict = ["src"]
reportMissingTypeStubs = "warning"
```

`typeCheckingMode` sets the `standard` baseline for every included path, and the top-level `strict` list raises `src/` to strict mode.
Do not put `typeCheckingMode` inside `[[tool.pyright.executionEnvironments]]`.
pyright does not recognize it there, logs `unrecognized setting "typeCheckingMode"`, and still exits 0, so strict mode silently never applies.
Use execution environments only for per-root `extraPaths`, `pythonVersion`, or `pythonPlatform` differences.

`src/` is strict because exported annotations are part of the compatibility surface.
See [typing](./typing.md) for the public annotation contract.

In a uv workspace, list every member's `src` in `strict` and every member's `src` and `tests` in `include`; see [uv workspaces](./project-layout-and-packaging.md#uv-workspaces).

`tests/` are checked because fixtures, fakes, and helpers are real code.
They call production APIs, encode expected contracts, and often become examples copied into future tests.
They are not strict because pytest fixtures, parametrization, monkeypatching, and dynamic plugin setup legitimately use runtime behavior that strict mode can over-constrain.

`scripts/` are standard because automation code needs type feedback but often has boundary parsing, environment access, and filesystem discovery.
Keep script entry points annotated, but do not fight the checker with broad ignores.

## pre-commit

pre-commit gives developers fast feedback before review.
It does not replace `make lint` in CI, and hooks should run in check mode where the hook supports it.
If a hook modifies files, review the diff and rerun the validation ladder.

```yaml
repos:
  - repo: https://github.com/pre-commit/pre-commit-hooks
    rev: v5.0.0
    hooks:
      - id: trailing-whitespace
      - id: end-of-file-fixer
      - id: check-merge-conflict
      - id: check-added-large-files
        args: ["--maxkb=1024"]
      - id: check-yaml
      - id: check-toml

  - repo: https://github.com/astral-sh/ruff-pre-commit
    rev: v0.14.0
    hooks:
      - id: ruff
      - id: ruff-format
        args: ["--check"]

  - repo: https://github.com/astral-sh/uv-pre-commit
    rev: 0.9.5
    hooks:
      - id: uv-lock
        args: ["--check"]

  - repo: https://github.com/DavidAnson/markdownlint-cli2
    rev: v0.18.1
    hooks:
      - id: markdownlint-cli2

  - repo: local
    hooks:
      - id: make-typecheck
        name: make typecheck
        entry: make typecheck
        language: system
        pass_filenames: false
      - id: make-unit-test
        name: make unit-test
        entry: make unit-test
        language: system
        pass_filenames: false
```

`pre-commit run -a` only sees files Git knows about.
On a fresh scaffold, pass untracked files explicitly or add them to the index in a disposable working branch before relying on `--all-files`.
Do not mark the review ready because `pre-commit run -a` passed while new files were still invisible.

## Validation Ladder

Run the ladder for every code change.
It is not optional, and it is not only for risky changes.

| Step | Command | Rule |
| ---- | ------- | ---- |
| 1 | Focused test or runtime reproduction | Prove the behavior just changed before broad checks hide the signal. |
| 2 | `make lint` | Check lock freshness, Ruff lint, Ruff format, and pyright without editing files. |
| 3 | `make unit-test` | Run the fast isolated tests through project pytest configuration. |
| 4 | `make test-cov` | Run when behavior or coverage changed, or when a coverage threshold could move. |
| 5 | `make test-dist` | Run for packaging, metadata, dependency, version, build, or release changes. |
| 6 | `make pre-commit` | Run before review so file hooks, markdownlint, type checking, and unit tests agree. |

Use `uv lock --check` to verify lock freshness.
Do not use `uv lock` as a validation command because it mutates `uv.lock`.
If `uv lock` changes the lock file, treat the diff as a reviewable dependency change.

The focused check in step 1 can be a single test, a doctest, or a one-line runtime reproduction.
Prefer the narrowest command that proves the changed behavior.
Then broaden in order so failures point to the smallest likely cause.

## Editor and Agent Integration

A language server such as Pylance or pyright is the fastest source of truth about a symbol.
Use it before guessing at call signatures, overloads, or inferred types.

Prefer checking a fact with the type checker or a focused runtime reproduction over assuming.
Verify a claim about an API by reading the installed source, running a one-liner, or checking the type before asserting it in code or a review.

| Claim | Evidence to collect |
| ----- | ------------------- |
| A function accepts a keyword | Read the installed source or inspect the signature in the locked environment. |
| A value is never `None` | Ask pyright after the guard or write the focused reproduction that exercises the branch. |
| A warning is harmless | Reproduce it under the project's `filterwarnings = ["error"]` policy before filtering it. |
| A fixture shape is stable | Annotate the fixture or fake and let pyright check each consumer. |

## Dependency Maintenance

Use Renovate or an equivalent dependency updater for Python dependencies, pre-commit hook revisions, and `uv.lock`.
Do not update the manifest without the lock, and do not update the lock without reviewing what changed.

| Change | Review requirement |
| ------ | ------------------ |
| Runtime dependency update | Check the release notes, import surface, and focused behavior that uses the dependency. |
| Development tool update | Check whether diagnostics, formatting, or generated reports changed. |
| pre-commit hook revision | Run `make pre-commit` and review any file normalization diffs. |
| `uv.lock` update | Treat the lock diff as code: review packages, versions, sources, and transitive movement. |

Lock updates are reviewable changes.
They can alter runtime behavior, type stubs, lint findings, and packaging output even when source files are untouched.

## CI Expectations

CI uses the same `make` targets developers run locally.
Do not inline `ruff`, `pyright`, or `pytest` commands in workflow files unless the target does not exist yet.

CI commands use `--locked`.
A stale lock is a failure, not an implicit update.
The job should tell the contributor to run `make lock` or accept the dependency updater's lockfile change locally.

When CI mounts the repository into a container, the container user often cannot write to the mount.
Fix the cause first: run the container as the user that owns the checkout, such as `--user "$(id -u):$(id -g)"`, or copy the source into the image instead of mounting it.
When the mount must stay read-only, point every tool that writes into the project root at a writable path:

```bash
export RUFF_CACHE_DIR=/tmp/ruff-cache
export PYTEST_ADDOPTS="-o cache_dir=/tmp/pytest-cache"
export COVERAGE_FILE=/tmp/coverage/.coverage
export UV_PROJECT_ENVIRONMENT=/tmp/venv
```

Without `RUFF_CACHE_DIR`, Ruff fails with `permission denied` writing `.ruff_cache`.
Without a writable pytest `cache_dir`, pytest emits `PytestCacheWarning`, and `filterwarnings = ["error"]` turns it into a failed run.
Without `COVERAGE_FILE`, pytest-cov fails writing `.coverage`; also point `--cov-report=xml:<path>` outside the mount when CI collects the report.
Without `UV_PROJECT_ENVIRONMENT`, `uv sync` cannot create `.venv`.
Relocate the pytest cache rather than disabling it with `-p no:cacheprovider`, so `--lf` and `--ff` keep working in the job.
Set these in the CI job environment, not in the `Makefile`, so local runs keep their caches.

Build and publish permissions are separated where the platform supports it.
The build job can create and validate artifacts; the publish job receives only the permissions and credentials needed to publish already-validated artifacts.

Run `make test-dist` before publishing.
Publish only artifacts produced by the validated build, not a fresh rebuild from a different job or environment.
