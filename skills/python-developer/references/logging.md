# Logging and Program Output

Use this reference when adding, reviewing, or configuring Python logging, diagnostics, warnings, redaction, context fields, or stdout/stderr behavior in libraries, SDK packages, data jobs, and automation.
The most important rule is unambiguous: **library code never prints and never configures logging.**

Return values or raise exceptions and let the application decide how to present and observe behavior.
This keeps a package reusable, testable, and composable.
Ruff's `T20` rule enforces the no-print half.

## Contents

- Library and application boundary
- Library pattern when logging is justified
- Do not configure another library's logger
- Application configuration
- Structured logging and lazy formatting
- Levels
- Exceptions in logs
- Redaction
- Context propagation
- `warnings` vs logging
- Output in scripts

## Library and Application Boundary

Logging policy belongs to the application that owns the process, not to importable packages.
A library that calls `basicConfig` or attaches a real handler hijacks the embedding application's logging by changing levels, formats, destinations, or duplicate handling outside the application's control.

| Concern | Library | Application |
| --- | --- | --- |
| Handler configuration | Never attaches stdout, stderr, file, HTTP, or vendor handlers. | Installs handlers once for the process. |
| Log level | Does not set the root level or another logger's level. | Sets `LOG_LEVEL` policy such as `DEBUG`, `INFO`, `WARNING`, or `ERROR`. |
| Output format | Does not choose text, JSON, colors, or timestamps. | Chooses machine JSON for deployed environments and human text for local runs. |
| Destination | Does not decide stdout, stderr, files, sockets, or collectors. | Sends records where the runtime platform expects them. |
| `basicConfig` | Never calls it from importable code. | May use `dictConfig` or another application-owned setup once at startup. |
| Emitting records | Emits only rare diagnostic library records when justified. | Emits operational records for process lifecycle, requests, jobs, and failures. |

```python
import logging


# Bad
logging.basicConfig(level=logging.DEBUG)
logging.getLogger().addHandler(logging.StreamHandler())
```

```python
import logging


# Good
logger = logging.getLogger(__name__)
```

The bad example changes the entire process when the module is imported.
The good example only creates a named logger; it does not make anything visible until the application configures logging.

## Library Pattern When Logging Is Justified

Most library behavior should be visible through return values, state, and exceptions.
A library logs only genuinely diagnostic events, at `DEBUG` by default, and never as a substitute for returning information to the caller.

Attach `logging.NullHandler()` to the package's root logger so a consumer that configures nothing sees no output and no "no handlers" warning.
Use module-level loggers named with `__name__` so the application can select a package, module, or dependency subtree.

```python
# src/inventory_reports/__init__.py
import logging


logging.getLogger(__name__).addHandler(logging.NullHandler())
```

```python
# src/inventory_reports/exports.py
import logging
from pathlib import Path


logger = logging.getLogger(__name__)


def load_export_manifest(path: Path) -> ExportManifest:
    try:
        raw_manifest = path.read_text(encoding="utf-8")
    except OSError as error:
        raise ManifestLoadError(f"reading export manifest {path}") from error

    manifest = parse_manifest(raw_manifest)
    logger.debug(
        "export_manifest_loaded",
        extra={"manifest_path": str(path), "destination_count": len(manifest.destinations)},
    )
    return manifest
```

```python
# Bad
def load_export_manifest(path: Path) -> ExportManifest:
    print(f"Reading {path}")
    logger.info("Loaded manifest with %d destinations", len(manifest.destinations))
    return manifest
```

The bad example prints and turns ordinary return data into an `INFO` record.
The caller already receives the manifest and can decide what, if anything, to display.

## Do Not Configure Another Library's Logger

Never log through, change the level of, attach handlers to, or silence another library's logger from inside your own library.
The embedding application owns dependency logging policy because only the application knows which dependencies are safe to observe at which level.

`httpx` is the concrete failure mode.
Its `httpx` logger logs every request at `INFO` with the full URL, including the query string, outside any redaction a wrapper performs.

```python
import logging
from urllib.parse import urlsplit

import httpx


logger = logging.getLogger(__name__)


def get_report(client: httpx.Client, url: str) -> httpx.Response:
    parts = urlsplit(url)
    logger.debug("http_request", extra={"method": "GET", "path": parts.path or "/"})
    return client.get(url)
```

If the caller passes `https://api.example.invalid/reports?token=secret`, the wrapper log omits the query string but `httpx` may still emit the full URL at `INFO`.
Do not hide that by reconfiguring `httpx` from library code.
Document that applications sending secrets in query strings should raise `logging.getLogger("httpx")` to `WARNING`.
See [http clients](./http-clients.md) for HTTP client construction and URL handling rules.

```python
import logging


# Bad in a library
logging.getLogger("httpx").setLevel(logging.WARNING)
```

```python
import logging


# Good in an application entry point
logging.getLogger("httpx").setLevel(logging.WARNING)
```

## Application Configuration

Applications configure logging once, early, from the process entry point.
Never call `configure_logging()` from imported modules because imports should not have process-wide side effects.

Use `logging.config.dictConfig` so handlers, formatters, filters, and levels are declared in one place.
Use `LOG_LEVEL` with supported values `debug`, `info`, `warn`, and `error`, mirroring the Go logger package's level vocabulary.
Default to `INFO` when the variable is missing or invalid.

```python
import json
import logging
import logging.config
import os
from datetime import UTC, datetime
from typing import Any


_RESERVED_LOG_RECORD_FIELDS = set(
    logging.LogRecord(
        name="",
        level=0,
        pathname="",
        lineno=0,
        msg="",
        args=(),
        exc_info=None,
    ).__dict__
) | {"asctime", "message"}


class JsonFormatter(logging.Formatter):
    def format(self, record: logging.LogRecord) -> str:
        payload: dict[str, Any] = {
            "timestamp": datetime.fromtimestamp(record.created, UTC).isoformat(),
            "level": record.levelname,
            "logger": record.name,
            "message": record.getMessage(),
        }

        for key, value in record.__dict__.items():
            if key not in _RESERVED_LOG_RECORD_FIELDS and not key.startswith("_"):
                payload[key] = value

        if record.exc_info:
            payload["exception"] = self.formatException(record.exc_info)
        if record.stack_info:
            payload["stack"] = self.formatStack(record.stack_info)

        return json.dumps(payload, default=str, separators=(",", ":"))


def configure_logging(*, local: bool | None = None) -> None:
    levels = {
        "debug": "DEBUG",
        "info": "INFO",
        "warn": "WARNING",
        "warning": "WARNING",
        "error": "ERROR",
    }
    level = levels.get(os.environ.get("LOG_LEVEL", "info").lower(), "INFO")

    if local is None:
        environment = os.environ.get("APP_ENV", "").lower()
        local = environment in {"dev", "development", "local"}

    formatter_name = "human" if local else "json"
    logging.config.dictConfig(
        {
            "version": 1,
            "disable_existing_loggers": False,
            "formatters": {
                "human": {
                    "format": "%(asctime)s %(levelname)s %(name)s %(message)s",
                },
                "json": {
                    "()": JsonFormatter,
                },
            },
            "handlers": {
                "console": {
                    "class": "logging.StreamHandler",
                    "formatter": formatter_name,
                    "level": level,
                    "stream": "ext://sys.stdout",
                },
            },
            "root": {
                "handlers": ["console"],
                "level": level,
            },
        }
    )
```

```python
# src/inventory_reports_app/__main__.py
import logging

from inventory_reports_app.logging_config import configure_logging
from inventory_reports_app.runner import run


def main() -> int:
    configure_logging()
    logger = logging.getLogger(__name__)
    logger.info("application_starting")
    return run()
```

## Structured Logging

Log event names with structured fields rather than interpolated prose because structured records are queryable.
Use the message template as a stable event name and pass dimensions through `extra={...}`.

```python
# Bad
logger.info("user login failed for %s after %d attempts", user_id, attempts)
```

```python
# Good
logger.info(
    "user_login_failed",
    extra={"user_id": user_id, "attempt_count": attempts},
)
```

`extra` keys become attributes on the `LogRecord`.
Do not use names reserved by `LogRecord`, such as `message`, `args`, `name`, `levelname`, `levelno`, `module`, `filename`, `pathname`, `lineno`, `funcName`, `created`, `msecs`, `relativeCreated`, `thread`, `threadName`, `process`, `processName`, or `exc_info`.
Colliding with a reserved attribute raises an error or corrupts formatter assumptions.

```python
# Bad
logger.info("user_login_failed", extra={"message": "bad password", "name": user_id})
```

```python
# Good
logger.info(
    "user_login_failed",
    extra={"failure_reason": "bad_password", "user_id": user_id},
)
```

A JSON formatter should copy non-reserved `extra` fields into the serialized record.
The `JsonFormatter` in the application configuration above does that without adding a third-party dependency.

## Lazy Formatting

Use `%`-style placeholders with separate arguments inside logging calls.
Never use an f-string, `.format()`, or precomputed `%` string inside a logging call.

```python
# Bad
logger.debug(f"loaded {record_count} records from {source_path}")
logger.debug("loaded {} records from {}".format(record_count, source_path))
logger.debug("loaded %d records from %s" % (record_count, source_path))
```

```python
# Good
logger.debug("loaded %d records from %s", record_count, source_path)
```

Lazy formatting avoids string work when the level is disabled and lets log aggregation group records by template.
This is what Ruff's `G` and `LOG` rule groups enforce.

## Levels

Choose the level by the operator action and expected volume, not by how important the code feels to the author.
`WARNING` is for something the operator may need to act on, not for ordinary control flow.

| Level | Use for |
| --- | --- |
| `DEBUG` | Diagnostic details useful during investigation, such as selected branches, retry decisions, cache keys after redaction, or counts that would be noisy in normal operation. |
| `INFO` | Normal application lifecycle and business events an operator may audit, such as job started, job completed, listener ready, or report exported. |
| `WARNING` | Unexpected but recoverable conditions that may require attention, such as falling back to a degraded source, repeated transient failures, or ignored invalid external input. |
| `ERROR` | A specific operation failed and the application handled the failure or will report it to the caller. |
| `CRITICAL` | The process or service is unusable, data safety is at risk, or immediate operator intervention is required. |

```python
# Good
logger.info("report_export_completed", extra={"report_id": report_id, "row_count": row_count})
logger.warning("using_stale_cache", extra={"cache_age_seconds": cache_age_seconds})
logger.error("report_export_failed", extra={"report_id": report_id})
```

```python
# Bad
logger.warning("starting normal export")
logger.error("retrying transient timeout")
logger.critical("user entered an invalid date")
```

## Exceptions in Logs

Use `logger.exception(...)` inside an `except` block when logging the traceback is the handling action.
Use `exc_info=True` with another logging method when you are still handling the exception but need a level other than `ERROR`.
If you retained an exception object outside an `except` block, pass its explicit `(type(error), error, error.__traceback__)` tuple.

```python
# Good
try:
    export_report(report_id)
except ExportError:
    logger.exception("report_export_failed", extra={"report_id": report_id})
    mark_report_failed(report_id)
```

```python
# Good
try:
    refresh_cache()
except CacheRefreshError:
    logger.warning("cache_refresh_failed", exc_info=True)
    use_previous_cache()
```

```python
# Good
error = result.error
if error is not None:
    logger.error("background_task_failed", exc_info=(type(error), error, error.__traceback__))
```

Carry forward the Go rule: **handle or propagate, never both.**
Logging an exception is handling it.
Logging and re-raising duplicates the record at every layer and makes one failure look like many failures.
See [errors and exceptions](./errors-and-exceptions.md) for exception design, chaining, and propagation rules.

```python
# Bad
try:
    load_settings(path)
except SettingsError:
    logger.exception("settings_load_failed")
    raise
```

```python
# Good in library code
def load_settings(path: Path) -> Settings:
    try:
        return parse_settings(path.read_text(encoding="utf-8"))
    except OSError as error:
        raise SettingsLoadError(f"reading settings file {path}") from error
```

```python
# Good at the top-level application boundary
def main() -> int:
    configure_logging()
    try:
        run()
    except Exception:
        logging.getLogger(__name__).exception("application_failed")
        return 1
    return 0
```

The one legitimate exception is the top-level entry point that logs and then exits non-zero.
That layer owns final observability and converts the exception into the process result.

## Redaction

Never log credentials, tokens, authorization headers, cookies, full query strings, request bodies, or response bodies.
This is a security rule, not a style preference.

```python
from collections.abc import Mapping
from urllib.parse import urlsplit


_SENSITIVE_HEADER_NAMES = {
    "authorization",
    "cookie",
    "proxy-authorization",
    "set-cookie",
    "x-api-key",
    "x-auth-token",
}


def redact_headers(headers: Mapping[str, str]) -> dict[str, str]:
    return {
        name: "[REDACTED]" if name.lower() in _SENSITIVE_HEADER_NAMES else value
        for name, value in headers.items()
    }


def request_log_fields(method: str, url: str) -> dict[str, str]:
    parts = urlsplit(url)
    return {"method": method.upper(), "path": parts.path or "/"}
```

```python
# Bad
logger.info(
    "http_request",
    extra={"url": str(request.url), "headers": dict(request.headers), "body": request.content},
)
```

```python
# Good
logger.info(
    "http_request",
    extra=request_log_fields(request.method, str(request.url))
    | {"headers": redact_headers(request.headers)},
)
```

For URLs, log the method and path, not the query string.
If a query parameter matters for debugging, log a safe derived fact such as `has_page_token=True`, not the value.

## Context Propagation

Use `contextvars` for request IDs, correlation IDs, job IDs, and similar context that should follow async tasks without being passed through every function signature.
Inject those values into records with a `logging.Filter`.
See [async and concurrency](./async-and-concurrency.md) for task, thread, and cancellation ownership rules.

```python
import contextvars
import logging
from collections.abc import MutableMapping


request_id_var: contextvars.ContextVar[str | None] = contextvars.ContextVar(
    "request_id",
    default=None,
)
correlation_id_var: contextvars.ContextVar[str | None] = contextvars.ContextVar(
    "correlation_id",
    default=None,
)


class ContextFilter(logging.Filter):
    def filter(self, record: logging.LogRecord) -> bool:
        setattr(record, "request_id", request_id_var.get())
        setattr(record, "correlation_id", correlation_id_var.get())
        return True


def bind_request_context(
    headers: MutableMapping[str, str],
) -> tuple[contextvars.Token[str | None], contextvars.Token[str | None]]:
    request_id = headers.get("x-request-id")
    correlation_id = headers.get("x-correlation-id", request_id)
    correlation_token = correlation_id_var.set(correlation_id)
    request_token = request_id_var.set(request_id)
    return request_token, correlation_token
```

```python
import logging.config


logging.config.dictConfig(
    {
        "version": 1,
        "filters": {"context": {"()": ContextFilter}},
        "handlers": {
            "console": {
                "class": "logging.StreamHandler",
                "filters": ["context"],
                "formatter": "json",
            },
        },
        "root": {"handlers": ["console"], "level": "INFO"},
    }
)
```

Reset context tokens when the request or job ends so values do not leak into reused worker tasks.

```python
request_token, correlation_token = bind_request_context(headers)
try:
    process_request()
finally:
    request_id_var.reset(request_token)
    correlation_id_var.reset(correlation_token)
```

`contextvars` flow naturally across asyncio tasks.
Threads are different in Python 3.14: threads started under a free-threaded build inherit the caller's context by default through `sys.flags.thread_inherit_context`, while GIL builds do not.
When thread context matters, pass it deliberately with `contextvars.copy_context().run(...)` instead of relying on build-dependent defaults.

```python
import contextvars
import threading


ctx = contextvars.copy_context()
thread = threading.Thread(target=ctx.run, args=(process_work_item,))
thread.start()
```

## `warnings` vs Logging

Use `warnings.warn(..., DeprecationWarning)` to tell a developer their usage is wrong or deprecated.
Use logging to tell an operator what the program did.

```python
from pathlib import Path
import warnings


def export_csv(path: Path) -> None:
    warnings.warn(
        "export_csv is deprecated; use export_table(format='csv') instead",
        DeprecationWarning,
        stacklevel=2,
    )
    export_table(path, format="csv")
```

```python
# Bad
logger.warning("export_csv is deprecated; use export_table")
```

Applications that want warnings in the logging stream may call `logging.captureWarnings(True)` during startup after logging is configured.
Libraries do not call it because it changes process-wide warning behavior.

## Output in Scripts

A script whose job is to produce output for a human or a pipe may write that product to stdout.
Errors, diagnostics, and progress messages belong on stderr so stdout remains usable by another program.
See [scripting and automation](./scripting-and-automation.md) for script structure.

```python
import json
import sys


def main() -> int:
    try:
        for record in load_records():
            sys.stdout.write(json.dumps(record) + "\n")
    except OSError as error:
        sys.stderr.write(f"failed to load records: {error}\n")
        return 1
    return 0
```

This is a narrow script-output carve-out.
It does not loosen the library rule: importable package code still never prints and never configures logging.
