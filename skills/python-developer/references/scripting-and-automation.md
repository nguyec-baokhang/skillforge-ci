# Scripting and Automation

Use this reference when writing standalone Python scripts, data-processing jobs, and glue automation that live beside the system they automate.
Use Python for automation you run; route distributed command-line products to the `go-developer` and `go-cli-developer` skills.

## Contents

- Script or CLI?
- Single-file scripts with PEP 723
- Script skeleton
- Exit codes and streams
- `pathlib` over `os.path`
- `subprocess` safety
- Dates and times
- Files and temporary data
- Reading structured data
- Configuration and secrets
- Idempotency and safety
- Long-running and batch work
- When a script graduates
- Scripts still get checked

## Script or CLI?

Keep the boundary concrete.
A script is automation you run, maintained alongside the repository, dataset, pipeline, or service it automates.
A CLI is a user-facing product you distribute, with subcommands, versioning, help conventions, support expectations, and users outside the maintaining team.
CLI tooling standardizes on Go, so a distributed command-line product belongs in the `go-developer` and `go-cli-developer` skills.

| Characteristic | Script (Python) | CLI product (Go) |
| --- | --- | --- |
| Primary purpose | Automate a local repository, service operation, data cleanup, migration, or report. | Provide a supported user-facing tool. |
| Ownership | Maintained beside the thing it automates. | Maintained as a product with releases and support. |
| Distribution | Run from source by maintainers or CI. | Installed by users as a versioned binary. |
| Interface shape | A small entry point with a few flags for one task. | Subcommands, stable help output, version output, shell integration, and documented UX. |
| Compatibility promise | Best-effort for the owning repository and its automation context. | Stable behavior across supported releases. |
| Dependency model | Inline PEP 723 metadata or a project package when it grows. | Go module and product release pipeline. |
| Examples | `scripts/summarize_exports.py`, `scripts/backfill_records.py`, `scripts/render_report.py`. | Standalone Go CLIs, developer tools shipped to users. |

Do not turn a script into a CLI product by accretion.
If users depend on the interface outside the owning repository, stop and build it in Go.

## Single-File Scripts with PEP 723

Prefer a single Python file with PEP 723 inline metadata for standalone automation that needs third-party dependencies but has not become a package.
The metadata lives in a `# /// script` block, declares `requires-python` and `dependencies`, and travels with the file.
Run it with `uv run script.py`; uv resolves, caches, and reuses an isolated environment automatically.
Use `uv run --script script.py` when you want the command to state explicitly that the file is a PEP 723 script.

```bash
uv run scripts/summarize_peps.py --status Accepted --output reports/accepted-peps.md
uv run --script scripts/summarize_peps.py --status Final --output reports/final-peps.md
```

```python
# /// script
# requires-python = ">=3.14"
# dependencies = [
#   "httpx>=0.28,<1",
# ]
# ///
"""Write a Markdown report summarizing Python Enhancement Proposals by status."""

import argparse
import sys
from collections.abc import Sequence
from datetime import UTC, datetime
from pathlib import Path

import httpx


PEP_API_URL = "https://peps.python.org/api/peps.json"


def parse_args(argv: Sequence[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--status", default="Accepted", help="PEP status to include.")
    parser.add_argument("--output", type=Path, required=True, help="Markdown report path.")
    parser.add_argument("--limit", type=int, default=20, help="Maximum number of PEPs to include.")
    return parser.parse_args(argv)


def fetch_peps(client: httpx.Client) -> dict[str, object]:
    response = client.get(PEP_API_URL)
    response.raise_for_status()
    return response.json()


def render_report(peps: dict[str, object], status: str, limit: int) -> str:
    matching = [
        (int(number), item["title"])
        for number, item in peps.items()
        if isinstance(item, dict) and item.get("status") == status
    ]
    matching.sort(reverse=True)

    generated_at = datetime.now(tz=UTC).isoformat()
    lines = [
        f"# PEPs with status {status}",
        "",
        f"Generated at: {generated_at}",
        "",
        "| PEP | Title |",
        "| --- | --- |",
    ]
    lines.extend(f"| {number} | {title} |" for number, title in matching[:limit])
    lines.append("")
    return "\n".join(lines)


def write_report(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def main(argv: Sequence[str] | None = None) -> int:
    args = parse_args(argv)
    try:
        with httpx.Client(timeout=10.0) as client:
            peps = fetch_peps(client)
        write_report(args.output, render_report(peps, args.status, args.limit))
    except httpx.HTTPError as error:
        sys.stderr.write(f"failed to fetch PEP data: {error}\n")
        return 2
    except OSError as error:
        sys.stderr.write(f"failed to write {args.output}: {error}\n")
        return 3
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
```

This is strongly preferred over `pip install` into a shared or system environment because the script declares its own runtime, avoids contaminating another project, and stays reproducible when moved between laptops, CI jobs, and build agents.
Use `uv add --script scripts/summarize_peps.py "httpx>=0.28,<1"` to edit the metadata block instead of hand-sorting dependency lines.
When a script needs multiple files, importable modules, a lock file shared with tests, or package metadata, graduate it to the layout in [project layout and packaging](./project-layout-and-packaging.md).

## Script Skeleton

Use a boring shape every time: module docstring, functions for logic, a `main()` function returning an exit code, a small entry point, and argument parsing only when the script has more than one or two inputs.
Keeping logic in functions makes the script importable and testable without running the job as a side effect.
Returning from `main()` and raising `SystemExit(main())` at the boundary keeps exit policy in one place; scattering exits through helper functions makes tests and reuse awkward.

```python
"""Refresh a generated JSON fixture from the source CSV export."""

import argparse
import sys
from collections.abc import Sequence
from pathlib import Path


def parse_args(argv: Sequence[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--dry-run", action="store_true")
    return parser.parse_args(argv)


def refresh_fixture(input_path: Path, output_path: Path, *, dry_run: bool) -> int:
    raw = input_path.read_text(encoding="utf-8")
    rendered = raw.upper()
    if dry_run:
        sys.stderr.write(f"would write {output_path}\n")
        return 0
    output_path.write_text(rendered, encoding="utf-8")
    return 0


def main(argv: Sequence[str] | None = None) -> int:
    args = parse_args(argv)
    try:
        return refresh_fixture(args.input, args.output, dry_run=args.dry_run)
    except OSError as error:
        sys.stderr.write(f"file operation failed: {error}\n")
        return 1
    except KeyboardInterrupt:
        sys.stderr.write("interrupted\n")
        return 130


if __name__ == "__main__":
    raise SystemExit(main())
```

Do not run the job at module import time.
Tests should be able to import `parse_args`, `refresh_fixture`, and `main` without modifying files, reading environment variables, or contacting services.

## Exit Codes and Streams

Use exit codes intentionally because scripts are often called by Makefiles, CI jobs, and other automation.
Return `0` for success and non-zero for failure.
Use distinct non-zero codes only when the caller will branch on them; otherwise a single failure code is enough.

| Condition | Exit Code | Caller Behavior |
| --- | --- | --- |
| Completed successfully. | `0` | Continue the pipeline. |
| Invalid arguments or missing configuration. | `1` or parser default `2` | Stop and show a human-correctable error. |
| Upstream service or subprocess failed. | `2` to `9` by script convention | Retry, alert, or branch when the caller has a reason. |
| Interrupted by the user. | `130` | Treat like Ctrl-C, not a business failure. |

Write result data to stdout so callers can pipe or redirect it.
Write diagnostics, progress, warnings, and errors to stderr so data pipelines stay clean.
This is the narrow carve-out from the never-print rule: a script whose job is output may print or write to stdout.
The library rule is unchanged; importable packages still return data or raise exceptions and do not print.
See [logging](./logging.md) for library logging and application diagnostics.

```python
import sys
from collections.abc import Iterable


def emit_lines(lines: Iterable[str]) -> int:
    try:
        for line in lines:
            sys.stdout.write(f"{line}\n")
    except BrokenPipeError:
        return 0
    return 0


def main() -> int:
    try:
        return emit_lines(("alpha", "beta", "gamma"))
    except KeyboardInterrupt:
        sys.stderr.write("interrupted\n")
        return 130
```

Handle `BrokenPipeError` when stdout may be piped to a command such as `head` that closes early.
Do not print a traceback for Ctrl-C; catch `KeyboardInterrupt`, write a short stderr message if useful, and return `130`.

## `pathlib` over `os.path`

Use `pathlib.Path` for filesystem paths.
It keeps path operations object-oriented, portable, and easier to type than string manipulation.
Always pass `encoding="utf-8"` when reading or writing text because platform defaults differ.

| Operation | Prefer | Avoid |
| --- | --- | --- |
| Join paths | `root / "exports" / "daily.csv"` | `os.path.join(root, "exports", "daily.csv")` |
| Check existence | `path.exists()` | `os.path.exists(path)` |
| Make directories | `path.mkdir(parents=True, exist_ok=True)` | Manual parent checks before `os.makedirs` |
| Read text | `path.read_text(encoding="utf-8")` | `open(path).read()` |
| Write text | `path.write_text(text, encoding="utf-8")` | `open(path, "w").write(text)` |
| Iterate one level | `directory.glob("*.csv")` | `glob.glob(str(directory / "*.csv"))` |
| Iterate recursively | `directory.rglob("*.json")` | Hand-written directory walking for simple matches |
| Change suffix | `path.with_suffix(".json")` | String slicing or `replace(".csv", ".json")` |
| Absolute normalized path | `path.resolve()` | `os.path.abspath(path)` |

Use `Path.cwd()` only when the current directory is truly the user's input.
Do not hard-code paths relative to the current working directory; accept a path argument and resolve from that explicit base.

```python
from pathlib import Path


def collect_exports(root: Path) -> list[Path]:
    export_dir = root / "exports"
    return sorted(path.resolve() for path in export_dir.rglob("*.csv") if path.exists())


def write_index(root: Path, paths: list[Path]) -> Path:
    output_path = root / "reports" / "export-index.txt"
    output_path.parent.mkdir(parents=True, exist_ok=True)
    output_path.write_text("\n".join(str(path) for path in paths) + "\n", encoding="utf-8")
    return output_path
```

## `subprocess` Safety

Treat subprocess execution as input handling.
The Python rule mirrors the Go rule for external command execution: make the command structure explicit, keep the shell out of the path, and surface failures with enough context for the caller.

Hard rules:

- Build an argument list, never a command string.
- Never use `shell=True` with any value derived from input.
- Use `subprocess.run(..., check=True, capture_output=True, text=True)`.
- Set an explicit `timeout`.
- Pass secrets through `env` rather than arguments because arguments are visible in process listings.
- Handle `subprocess.CalledProcessError` and surface the exit code, stdout, and stderr to the caller.

```python
import os
import subprocess
from pathlib import Path


class CommandFailed(RuntimeError):
    """Raised when an external command exits unsuccessfully."""


def scan_repository(repo: Path, token: str) -> str:
    env = os.environ | {"SCANNER_TOKEN": token}
    try:
        completed = subprocess.run(
            ["scanner", "analyze", "--format", "json", str(repo)],
            check=True,
            capture_output=True,
            text=True,
            timeout=120,
            env=env,
        )
    except subprocess.CalledProcessError as error:
        raise CommandFailed(
            "scanner failed "
            f"with exit code {error.returncode}\n"
            f"stdout:\n{error.stdout}\n"
            f"stderr:\n{error.stderr}"
        ) from error
    return completed.stdout
```

```python
import subprocess
from pathlib import Path


def scan_repository(repo: Path, token: str) -> str:
    # Bad
    command = f"scanner analyze --token {token} --format json {repo}"
    return subprocess.check_output(command, shell=True, text=True)
```

The bad version combines untrusted text into a shell command, exposes the token in process listings, omits a timeout, and hides the structured failure details.
Ruff's `S` security rules flag unsafe subprocess forms; fix the command shape instead of suppressing the warning.

## Dates and Times

Use timezone-aware datetimes.
Call `datetime.now(tz=UTC)`, never `datetime.utcnow()`, because `utcnow()` is deprecated and returns a naive datetime.
Store and exchange UTC; convert to a real local zone only for display.
Serialize with `isoformat()` and parse with `datetime.fromisoformat()`.
Use `zoneinfo.ZoneInfo` for real time zones instead of hard-coded offsets.
Ruff's `DTZ` rules enforce this direction.

```python
from datetime import UTC, datetime
from zoneinfo import ZoneInfo


def build_run_record() -> dict[str, str]:
    started_at = datetime.now(tz=UTC)
    return {"started_at": started_at.isoformat()}


def display_for_new_york(iso_value: str) -> str:
    timestamp = datetime.fromisoformat(iso_value)
    local = timestamp.astimezone(ZoneInfo("America/New_York"))
    return local.strftime("%Y-%m-%d %H:%M:%S %Z")
```

```python
from datetime import datetime


def build_run_record() -> dict[str, str]:
    # Bad
    return {"started_at": datetime.utcnow().isoformat()}
```

## Files and Temporary Data

Use `tempfile.TemporaryDirectory` or `tempfile.NamedTemporaryFile` instead of hand-building paths under `/tmp`.
Do not write to the repository root or the user's home directory from a script unless the caller explicitly supplied that destination.
For generated outputs, accept an output path, write beside that path when staging, and replace atomically.

```python
from pathlib import Path
from tempfile import NamedTemporaryFile, TemporaryDirectory


def render_large_report(source: Path) -> str:
    with TemporaryDirectory(prefix="report-build-") as work_dir:
        work_path = Path(work_dir)
        scratch = work_path / "intermediate.txt"
        scratch.write_text(source.read_text(encoding="utf-8").upper(), encoding="utf-8")
        return scratch.read_text(encoding="utf-8")


def atomic_write_text(destination: Path, content: str) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    temp_path: Path | None = None
    try:
        with NamedTemporaryFile(
            "w",
            encoding="utf-8",
            newline="",
            dir=destination.parent,
            delete=False,
        ) as temp_file:
            temp_file.write(content)
            temp_path = Path(temp_file.name)
        temp_path.replace(destination)
    except OSError:
        if temp_path is not None:
            temp_path.unlink(missing_ok=True)
        raise
```

Open CSV files with `newline=""` so the `csv` module controls newline handling consistently across platforms.
Use `encoding="utf-8"` for text and CSV files.

```python
import csv
from pathlib import Path


def write_totals(path: Path, rows: list[dict[str, str]]) -> None:
    with path.open("w", encoding="utf-8", newline="") as file:
        writer = csv.DictWriter(file, fieldnames=["team", "total"])
        writer.writeheader()
        writer.writerows(rows)
```

## Reading Structured Data

Use the standard library for structured data formats it owns.
Use a third-party YAML parser only when YAML is an actual input contract, and always use a safe loader.

| Format | Rule |
| --- | --- |
| TOML | Use `tomllib` from the standard library; it is read-only. |
| JSON | Use `json.load` or `json.loads`; parsing untrusted JSON is safe, but still bound input size for operational reasons. |
| CSV | Use `csv.DictReader` and `csv.DictWriter` with `newline=""` and explicit UTF-8. |
| YAML | Use a maintained parser with `safe_load` or equivalent safe loader only. |
| Pickle | Never load data from an untrusted source because pickle executes arbitrary code. |

```python
import csv
import json
import tomllib
from pathlib import Path

import yaml


def read_pyproject(path: Path) -> dict[str, object]:
    with path.open("rb") as file:
        return tomllib.load(file)


def read_json(path: Path) -> object:
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def read_people(path: Path) -> list[dict[str, str]]:
    with path.open("r", encoding="utf-8", newline="") as file:
        return list(csv.DictReader(file))


def read_yaml(path: Path) -> object:
    with path.open("r", encoding="utf-8") as file:
        return yaml.safe_load(file)
```

```python
import pickle
from pathlib import Path


def read_cache(path: Path) -> object:
    # Bad
    return pickle.loads(path.read_bytes())
```

`pickle` is acceptable only for trusted local process boundaries with an explicit reason.
Do not use it for downloaded files, user uploads, artifacts from another system, or data committed by another team.

## Configuration and Secrets

Read secrets from environment variables once at startup, validate them, and pass the resulting value into functions that need them.
A missing variable error should name the variable and explain how to set it without printing the secret.
Never hard-code a credential, never commit one, and never log one.
Use `.env` files only for local development, keep them out of version control, and do not make production automation depend on them.

```python
import os
import sys


def require_env(name: str) -> str:
    value = os.environ.get(name)
    if not value:
        raise RuntimeError(f"missing required environment variable: {name}")
    return value


def main() -> int:
    try:
        api_token = require_env("REPORT_API_TOKEN")
    except RuntimeError as error:
        sys.stderr.write(f"{error}\n")
        return 1

    build_report(api_token)
    return 0


def build_report(api_token: str) -> None:
    del api_token
```

Do not read environment variables deep inside helper functions.
That makes tests depend on ambient process state and hides configuration requirements from the script entry point.

## Idempotency and Safety

Automation that may run twice should be safe to run twice.
Prefer create-or-update operations, compare before writing, and record what changed versus what was skipped.
Add `--dry-run` for anything destructive.
Require an explicit flag before deleting or overwriting data a person may care about.

```python
import argparse
import sys
from pathlib import Path


def replace_file(source: Path, destination: Path, *, dry_run: bool, overwrite: bool) -> int:
    if destination.exists() and not overwrite:
        sys.stderr.write(f"skipped existing file: {destination}\n")
        return 0
    if dry_run:
        action = "overwrite" if destination.exists() else "create"
        sys.stderr.write(f"would {action}: {destination}\n")
        return 0
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_bytes(source.read_bytes())
    sys.stderr.write(f"changed: {destination}\n")
    return 0


def add_safety_flags(parser: argparse.ArgumentParser) -> None:
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--overwrite", action="store_true")
```

Use confirmations only for interactive scripts.
In CI and scheduled automation, require an explicit flag such as `--overwrite`, `--delete`, or `--apply` so the command is deterministic.

## Long-Running and Batch Work

Process large inputs lazily.
Use generators, streaming file handles, and `itertools.batched` instead of loading the whole dataset into memory.
Write progress to stderr, not stdout.
When work is I/O-bound and parallelizable, use [async and concurrency](./async-and-concurrency.md) rather than adding ad hoc threads or unbounded tasks.

```python
import csv
import sys
from collections.abc import Iterator
from itertools import batched
from pathlib import Path


def iter_records(path: Path) -> Iterator[dict[str, str]]:
    with path.open("r", encoding="utf-8", newline="") as file:
        yield from csv.DictReader(file)


def process_batch(records: tuple[dict[str, str], ...]) -> int:
    return sum(1 for record in records if record.get("status") == "active")


def count_active(path: Path, batch_size: int = 1_000) -> int:
    total = 0
    seen = 0
    for records in batched(iter_records(path), batch_size):
        total += process_batch(records)
        seen += len(records)
        sys.stderr.write(f"\rprocessed {seen:,} records")
    sys.stderr.write("\n")
    return total
```

Do not wrap a streaming script in a list just to get a length.
If progress needs a total, compute it in a separate cheap pass or obtain it from metadata.

## When a Script Graduates

Move from a single-file script to a package when the script starts carrying product or library weight.
The graduation path is [project layout and packaging](./project-layout-and-packaging.md), not a larger unstructured script.

| Signal | Move To |
| --- | --- |
| Shared by more than one consumer or repository. | A package with an importable API. |
| Needs table-driven tests, fixtures, or reusable helpers. | `src/<package>/` plus `tests/`. |
| Needs versioning, release notes, or compatibility promises. | A package distribution. |
| Exceeds a few hundred lines or has multiple domains. | A package with named modules. |
| Needs reusable HTTP clients, models, or error types. | A package that links to the owning references. |
| Is becoming a distributed command-line product. | A Go CLI through the `go-developer` and `go-cli-developer` skills. |

Do not solve growth by adding import path tricks to a script.
Once there is shared code, put it under `src/<package>/`, test it, and keep the script as a thin entry point if it still exists.

## Scripts Still Get Checked

Scripts are not an exemption zone.
Code under `scripts/` is type-checked in standard mode and linted like the rest of the repository.
Follow Ruff, pyright, pre-commit, and Makefile policy from [tooling](./tooling.md).

```bash
uv run --locked ruff check scripts
uv run --locked pyright
```

Fix findings instead of hiding them with broad suppressions.
If a script needs a narrow exception, scope it to one line and one rule with a reason.
