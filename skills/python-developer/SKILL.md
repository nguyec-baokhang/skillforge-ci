---
description: "Shared Python conventions for libraries, SDKs, services, and automation: Python 3.14+ idioms, typing and py.typed, exceptions, input validation, uv and Hatchling packaging, Ruff and pyright, pytest and BDD (pytest-bdd, behave), logging, async, httpx clients, scripting, and docstrings. ALWAYS activate when creating, editing, reviewing, or modifying any .py file or Python code, even if conventions are not mentioned. Trigger on: .py, Python, PEP, type hints, typing, pyright, Pylance, mypy, ruff, pytest, pytest-bdd, behave, BDD, Gherkin, feature file, pyproject.toml, uv, uv.lock, hatchling, pip, venv, requirements.txt, packaging, wheel, extras, dataclass, TypedDict, Protocol, asyncio, anyio, trio, httpx, requests, input validation, pydantic validation, API validation, docstring, doctest, Python code review, Python error handling, Python logging, python script."
metadata:
  version: 0.1.0
name: python-developer
---

# Python Conventions

Shared Python coding conventions for all projects.
These supplement [PEP 8](https://peps.python.org/pep-0008/), [PEP 20](https://peps.python.org/pep-0020/), and the [Google Python Style Guide](https://google.github.io/styleguide/pyguide.html) — defer to those resources for anything not covered here.

The minimum supported version is **Python 3.14**; newer Python versions are supported.
Write current idioms directly; do not add compatibility shims for unsupported versions.

## Guiding Principles

1. **Prioritize Readability** — Clear, explicit code is preferred even if it means some duplication. Favor readability over clever solutions. If a function's control flow needs to be read several times, simplify it before adding abstraction.
2. **Emphasize Security** — Use the standard library over third-party packages to reduce vulnerability surface. Evaluate external dependencies for active maintenance and security.
3. **Maintain Simplicity** — Avoid over-engineering and unnecessary abstractions. There should be one obvious way to do it.
4. **Optimize for Team Collaboration** — Write for humans first. Favor consistency and idiomatic patterns over clever solutions.
5. **Strive for Consistency** — Consistent codebases reduce cognitive overhead and improve developer velocity.

## Maintainer Authority

Maintainers make final decisions on code changes, exceptions, and interpretations of these guidelines.
They may override rules when necessary for project integrity.

## Evidence Standard

Python is dynamic, and assumptions about a library's behavior are frequently wrong.
Verify before asserting.

- Confirm a symbol's existence, signature, and type with the language server or by reading the installed source — not from memory.
- Confirm runtime behavior with a focused reproduction or a test before concluding that a change works.
- Confirm a version-specific claim against the official documentation before writing it into code or a review.
- Do not infer that a convention is satisfied from file names, coverage percentages, or a summary of the change. Read the code.

Run the narrowest relevant check immediately after an edit, then broaden.

> Read `references/tooling.md` for the validation ladder and the toolchain that supports it.

## Language Scope

Python covers libraries, SDK packages, services, data processing, and automation.

**CLI tooling is Go.**
A distributed, user-facing command-line product belongs in Go — use the `go-developer` and `go-cli-developer` skills instead.
A Python script that automates something alongside the code it automates is in scope; see `references/scripting-and-automation.md` for where that boundary sits.

## Standard Library Preference

Prefer the standard library whenever possible for stability, reduced maintenance, and security.
Introduce third-party packages only with compelling justification and maintainer agreement.

### Commonly Used Non-Stdlib Packages

This is a **non-exhaustive** list of commonly used packages.
Other packages may be used with proper justification and maintainer agreement.

| Package | Purpose |
|---------|---------|
| `uv` | Environment, dependency resolution, locking, and builds |
| `hatchling` | PEP 517 build backend |
| `ruff` | Linting and formatting |
| `pyright` | Static type checking |
| `pytest` | Testing |
| `pytest-bdd` | Gherkin BDD scenarios run as pytest tests |
| `anyio` | Structured concurrency and the async test plugin |
| `httpx` | HTTP/REST client, sync and async |
| `truststore` | TLS validation against the OS trust store |
| `pydantic` | Runtime validation of untrusted external input |
| `boto3` | AWS SDK |
| `azure-identity` | Azure authentication |

## Modern Python

Write for Python 3.14 or newer.
Omit `from __future__ import annotations`, use PEP 695 generic syntax, prefer `X | None` over `Optional[X]`, and use built-in generics rather than `typing.List` and friends.

> Read `references/modern-python.md` for the full idiom table, deferred annotations, pattern matching, template strings, free-threading awareness, and the list of legacy idioms to replace.

## Typing

Annotate every public function, method, class attribute, and return value.
Annotations are part of the public compatibility surface — changing one is a semver-relevant change.

Avoid `Any`.
Narrow instead, or use `object` with `isinstance` narrowing, or a `TypedDict` or `Protocol`.
`Any` silently disables checking for everything downstream of it.

Discover protocols, do not invent them.
Define a `Protocol` at the *consuming* boundary when tests or multiple implementations need structural substitution; return concrete types from constructors and accept protocols as parameters.

A distributed package must ship a `py.typed` marker or consumers get no types at all.

> Read `references/typing.md` for the data-shape decision table, narrowing, generics, the runtime-introspection constraint, and strict-mode discipline.

## Error Handling

Raise the standard exception that already says what went wrong; invent a domain exception only when callers need stable handling beyond that meaning.
Add operation context **once**, at the layer that has it, and preserve the cause with `raise ... from error`.

Never use `assert` to validate untrusted input or enforce a public contract — `-O` removes it.

Keep the happy path left-aligned.
Return or raise early on precondition failures, and omit `else` after a block that returns.

```python
# Good — guard clauses, precise exception, preserved cause
def load_profile(path: Path) -> Profile:
    if not path.is_file():
        raise FileNotFoundError(f"profile not found: {path}")
    try:
        data = tomllib.loads(path.read_text(encoding="utf-8"))
    except tomllib.TOMLDecodeError as error:
        raise ValueError(f"invalid profile at {path}") from error
    return Profile(**data)
```

> Read `references/errors-and-exceptions.md` for hierarchy design, chaining, `ExceptionGroup`, cleanup, picklability, and EAFP.

## Validate Only What You Own

Validate local rules that belong to your function, product, or workflow. Do not copy a downstream service's format rules into a second regex, length check, or normalization step: the service is the authority for its own resource identifiers, and copied rules drift as that service evolves.

Pass the value through and translate the remote failure once with safe operation context. If the local contract normalizes a value, normalize it once, validate that normalized value, and send that exact value; never validate one string and send another.

Local validation is appropriate for:

- Required arguments and types in your own public contract
- Product policy, naming conventions, and cross-field invariants
- Checks required before a multi-step operation to avoid partial state
- Schemas for untrusted input at the boundary, including Pydantic models when runtime validation is needed

Do not turn a remote API's documented constraints into a local schema unless your project intentionally owns that contract. This keeps local errors useful without creating a second, stale implementation of someone else's rules.

> Read `references/errors-and-exceptions.md` for local versus downstream validation, and `references/http-clients.md` for translating remote status failures without leaking response bodies.

## No Printing or Logging Configuration in Libraries

Library code must **never** print to stdout or stderr, and must never call `basicConfig` or attach handlers.
Return structured results or raise exceptions and let the consuming application decide how to present and observe behavior.

```python
# Good — returns a result, no output
def extract_archive(source: Path, destination: Path) -> list[Path]:
    if source.suffix != ".zip":
        raise ValueError(f"unsupported archive format: {source.suffix}")
    return _extract_zip(source, destination)

# Bad — library prints
def extract_archive(source: Path, destination: Path) -> list[Path]:
    print("Extracting zip")  # Don't do this
    return _extract_zip(source, destination)
```

A library that logs at all uses a module-level `logging.getLogger(__name__)` with a `NullHandler` on the package root, logs only genuinely diagnostic events, and never logs credentials, tokens, headers, query strings, or bodies.
Applications configure logging once at the entry point with `dictConfig`, with the level driven by `LOG_LEVEL`.

> Read `references/logging.md` for the library/application split, structured logging, lazy formatting, redaction, and context propagation.

## Project Layout and Packaging

Use the `src/` layout so tests exercise the installed package rather than the working directory.
Manage environments, dependencies, locking, and builds with **uv**; build with **Hatchling**.
`uv.lock` is committed, never hand-edited, and automation passes `--locked` so a stale lock fails instead of silently resolving.
Published PyPI packages include SPDX license metadata, `import-names`, and `test-dist` validation, and omit `Private :: Do Not Upload`.
Packages deployed only inside a container image or serverless runtime (such as AWS Lambda) skip publish-only rules such as `test-dist`, license metadata, and `import-names`, and include `Private :: Do Not Upload` to prevent accidental PyPI uploads.
Several packages in one repository form a uv workspace; list every member's paths in the Ruff, pyright, pytest, and coverage settings.

Never create modules named `util`, `common`, `shared`, or `helpers`.
A module name should describe what it *provides*.

```python
# Good
from myproject.plugins import parse_version

# Bad
from myproject.util import parse_version
```

> Read `references/project-layout-and-packaging.md` for the layout, `pyproject.toml` anatomy, the packaging standards table, deployed versus published packages, extras and import guards, the uv workflow and workspaces, optional custom indexes, versioning, and distribution validation.

## Tooling

A check command never edits files and an edit command is never a gate: `make lint` checks, `make fix` edits.
Ruff handles lint and format with `target-version = "py314"`; pyright type-checks `src/` in strict mode and `tests/` and `scripts/` in standard mode.
Set strict mode with a top-level `strict = ["src"]` list; pyright ignores `typeCheckingMode` inside `executionEnvironments`.

Fix findings rather than silencing them.
A justified suppression is scoped to one rule with a reason on the same line, such as `# noqa: S301 - trusted local object`.

Every Python project has a `Makefile` with at minimum `lint`, `fix`, `typecheck`, `unit-test`, and `test-cov`, so CI and local runs share one definition.
When the `Makefile` also serves Terraform, Go, or another language, prefix the Python targets: `py-lint`, `py-fix`, `py-typecheck`, `py-unit-test`, and `py-test-cov`.

> Read `references/tooling.md` for the Ruff rule set and rationale, pyright and pre-commit configuration, the Makefile, and the validation ladder.

## Testing

- **Unit tests** — fast, deterministic, and isolated; they do not make live network calls or use real databases, external services, ambient credentials, or wall-clock time. Use fakes, mocks, in-memory implementations, or test transports for dependencies.
- **Integration tests** — verify real interactions across process or service boundaries; they may make live network calls and use real databases, external services, credentials, or deployed infrastructure. Mark them `integration` and exclude them from default unit runs.
- **Test public behavior**, not private implementation
- **Parametrize** input/output matrices with `pytest.mark.parametrize` — the Python equivalent of Go's table-driven tests, and the default for any matrix of cases
- **Markers** — `unit` for fast isolated tests, `integration` for tests needing external services or deployed infrastructure
- **`filterwarnings = ["error"]`** and `strict = true` — a warning fails the run; fix the cause
- **Doctests** — mark them `unit` in a repository-root `conftest.py`; doctests cannot carry markers, so `-m unit` otherwise silently deselects them all
- **Async tests use anyio's pytest plugin**, not `pytest-asyncio`, so the suite runs on both asyncio and trio
- **BDD** — optional for any project when executable acceptance scenarios improve requirements clarity. Use `pytest-bdd` by default (`behave` needs a concrete compatibility or existing-suite reason) and tag every scenario with a registered layer marker, `@unit` or a non-unit stage such as `@integration`, `@e2e`, or `@regression`, so the marker policy applies
- **95% branch coverage target** — explain in the pull request if not feasible
- **Layout** — `tests/` mirrors `src/<package>/`; `test_*.py`; data in `tmp_path` or `tests/data/`

Integration tests should not mock the boundary under test; fakes remain appropriate for unrelated dependencies when needed. End-to-end tests exercise the deployed system as a whole.

> Read `references/testing-conventions.md` for pytest fixtures, isolation technique, sync/async parity testing, HTTP mocking, doctests, and optional-dependency tests. Read `references/bdd-testing.md` when writing or reviewing feature files, step definitions, or pytest-bdd/behave configuration.

## HTTP Clients

Use **httpx** for both sync and async.
Construct a `Client` once per logical scope and close it — module-level helpers like `httpx.get()` discard the connection pool on every call.

Every client sets an explicit, finite timeout.
Keep client configuration minimal — base URL, required headers, auth, timeout — and expose `timeout`, `max_retries`, and `transport` so consumers can tune policy and tests can inject a mock transport.

Never set `verify=False`.
Use `truststore` so TLS validates against the operating system's native trust store (including locally installed or custom CAs).

> Read `references/http-clients.md` for auth providers, retry and back-off, error translation, safe URL construction, TLS, and testing.

## Async and Concurrency

Use concurrency to express genuinely independent work, not to hide control flow.
Start sequential and introduce concurrency when work can overlap or must stay responsive.
Every task needs an obvious owner and a visible way to finish, be cancelled, or be joined.

Use `asyncio.TaskGroup` (or `anyio.create_task_group`) rather than bare `create_task` or `gather`.
A single blocking call inside a coroutine stalls the entire event loop and every other request on that worker.

A library that performs I/O ships both a blocking and an async client with identical public methods.
Do not derive one from the other.

> Read `references/async-and-concurrency.md` before adding tasks, thread or process pools, cancellation, or concurrency limits.

## Scripting and Automation

Single-file scripts declare their dependencies inline with PEP 723 metadata and run with `uv run`, which resolves an isolated environment automatically.
Build an argument **list** for `subprocess`, never a command string, and never `shell=True` with input-derived values.
Use `pathlib` with an explicit `encoding="utf-8"`, and timezone-aware datetimes via `datetime.now(tz=UTC)`.

> Read `references/scripting-and-automation.md` for the script skeleton, exit codes and streams, safe file handling, configuration and secrets, and when a script should graduate into a package.

## API Development

HTTP API service conventions are **not yet ratified**.
`references/api-development.md` is a placeholder — ask the user for guidance rather than inferring conventions from it, while still applying every general convention in this skill.

## Documentation and Commenting

A docstring explains behavior a reader cannot infer from the name and the annotations.
Restating the signature in prose is noise — the annotations already carry the types.

Use Google-style docstrings, enforced by Ruff's `D` rules.
Every package published to an index opens its `__init__.py` with a module docstring covering installation, usage, core operations, and errors.
Write deterministic examples as `>>>` doctests so the test run executes them and they cannot drift.

**Do not hard-wrap a single sentence across lines** to hit a fixed column width.
Keep each sentence on one line and only start a new line for a separate thought, sentence, or list item.

> Read `references/commenting-standards.md` for the section format, module docstring template, doctest output rules, and what must be documented.

## Code Review

ALWAYS run the reviewer after completing any Python code change — new code, edits, refactors, or bug fixes.
This is not optional; it is part of the implementation workflow, not a separate step the user must request.

1. Read `agents/reviewer.md` for the full checklist and output format
2. Run the reviewer against the changed files with `scope: diff`
3. Fix any `error`-severity findings before reporting completion to the user
4. Report `warning` and `info` findings to the user for their decision

The reviewer covers all convention areas from this skill — typing, exceptions, logging, packaging, testing, async, HTTP clients, documentation, and security — producing structured findings with severity levels and file/line references.
