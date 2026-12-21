# Errors and Exceptions

Use this reference when designing exception types, translating failures, validating public inputs, or reviewing error-handling paths in Python libraries, SDK packages, data jobs, and automation.
Go returns errors and Python raises exceptions, but the same discipline applies: add context once at the layer that has it, and preserve enough identity for callers to handle the failure programmatically.

## Contents

- Choosing the exception type
- Designing a project exception hierarchy
- Chaining, context, and where to add context
- Catching rules
- ExceptionGroup and `except*`
- Validation at the boundary
- Error messages
- Guard clauses and early returns
- Sentinels vs exceptions
- Cleanup and picklability
- EAFP vs LBYL
- `__repr__` for structured exceptions

## Choosing the Exception Type

Prefer the standard exception that already says what went wrong.
Do not invent a custom exception where a standard one is precise.

| Exception | When to Use |
| --- | --- |
| `ValueError` | The argument has the correct type but an invalid value. |
| `TypeError` | The argument type is unsupported or the operation is invalid for that type. |
| `KeyError` | A mapping key is missing and lookup semantics are the point. |
| `IndexError` | A sequence index is missing and sequence semantics are the point. |
| `LookupError` | Callers should handle missing keys and indexes the same way. |
| `OSError` and subclasses | Filesystem, process, socket, and operating-system failures. |
| `FileNotFoundError` | A path lookup failed because the file is absent. |
| `PermissionError` | The OS refused access to a resource. |
| `TimeoutError` | An operation exceeded its time budget. |
| `NotImplementedError` | An abstract method or required override is intentionally unimplemented. |
| Domain-specific exception | Callers need a stable project-level type or branch beyond the standard meaning. |

```python
# Good
def set_retry_count(retry_count: int) -> None:
    if retry_count < 0:
        raise ValueError(f"retry_count must be non-negative, got {retry_count}")
```

```python
# Bad
class RetryCountError(Exception):
    pass


def set_retry_count(retry_count: int) -> None:
    if retry_count < 0:
        raise RetryCountError("invalid retry count")
```

Use a custom exception when the caller has a real `except ProjectError` branch, not because the project wants every failure to sound branded.

```python
# Good
class ProjectError(Exception):
    """Base class for project-level failures."""


class RateLimitError(ProjectError):
    def __init__(self, *, retry_after_seconds: int) -> None:
        super().__init__(f"rate limit exceeded; retry after {retry_after_seconds}s")
        self.retry_after_seconds = retry_after_seconds
```

## Designing a Project Exception Hierarchy

Root project-specific exceptions in one public base class so callers can catch every library-owned failure with one `except`.
Add intermediate classes only when callers genuinely branch on them.
Keep the hierarchy shallow enough that every class has a consumer.

```python
# Good
class InventoryError(Exception):
    """Base class for inventory package failures."""


class InventoryConfigError(InventoryError, ValueError):
    """Invalid configuration supplied to the inventory package."""


class InventoryServiceError(InventoryError):
    """Remote inventory service returned an application-level failure."""
```

```python
# Bad
class InventoryError(Exception):
    pass


class InventoryRemoteRuntimeError(InventoryError):
    pass


class InventoryRemoteTransientRuntimeError(InventoryRemoteRuntimeError):
    pass
```

Inherit from the closest standard exception when it adds meaning, such as a configuration error that is also a `ValueError`.
Avoid mixing unrelated built-in exception families only to create taxonomy; the project base and one meaningful standard parent are enough.

## Chaining and Context

Use explicit chaining when translating an exception so the original traceback and type remain inspectable.
`raise NewError(...) from err` sets `__cause__`; implicit chaining sets `__context__` when a new exception is raised while another is already being handled.
Explicit `__cause__` is clearer for intentional translation.

```python
# Good
def load_settings(path: Path) -> Settings:
    try:
        return parse_settings(path.read_text(encoding="utf-8"))
    except OSError as err:
        raise SettingsLoadError(f"reading settings file {path}") from err
```

```python
# Bad
def load_settings(path: Path) -> Settings:
    try:
        return parse_settings(path.read_text(encoding="utf-8"))
    except OSError as err:
        raise SettingsLoadError(str(err))
```

The bad version loses the explicit cause and makes programmatic debugging harder.
Never re-raise with `raise X(str(err))` when the original traceback matters.

Use `raise ... from None` only at a deliberate public boundary where the internal cause is noisy or leaks implementation detail, and leave a code comment explaining why suppression is intentional.

```python
# Good
def parse_user_filter(expression: str) -> Filter:
    try:
        return _parse_internal_expression(expression)
    except _ParserTokenError:
        # Hide parser-token internals from the public API.
        raise ValueError(f"invalid filter expression {expression!r}") from None
```

## Where to Add Context

Add operation context once at the boundary that knows the operation, input, or resource.
A caller that cannot add new information should let the exception propagate untouched.
Do not re-wrap at every call layer.

```python
# Good
def read_manifest(path: Path) -> Manifest:
    try:
        return Manifest.from_json(path.read_text(encoding="utf-8"))
    except OSError as err:
        raise ManifestError(f"reading manifest {path}") from err


def load_project(root: Path) -> Project:
    manifest = read_manifest(root / "manifest.json")
    return Project(root=root, manifest=manifest)
```

```python
# Bad
def read_manifest(path: Path) -> Manifest:
    try:
        return Manifest.from_json(path.read_text(encoding="utf-8"))
    except OSError as err:
        raise ManifestError(f"reading file failed: {err}") from err


def load_project(root: Path) -> Project:
    try:
        manifest = read_manifest(root / "manifest.json")
    except ManifestError as err:
        raise ManifestError(f"loading manifest failed: {err}") from err
    try:
        return Project(root=root, manifest=manifest)
    except ManifestError as err:
        raise ManifestError(f"loading project failed: {err}") from err
```

The bad example repeats the same failure through three layers and buries the useful cause under noisy prose.
Mirror the Go wrap-once rule: context is valuable when it adds facts, and harmful when it only adds distance.

## Catching Rules

Catch the narrowest type that you can handle correctly.
Never use bare `except:`.
Never use a blanket `except Exception` that swallows the failure.

```python
# Good
try:
    retry_count = int(raw_retry_count)
except ValueError:
    retry_count = DEFAULT_RETRY_COUNT
```

```python
# Bad
try:
    retry_count = int(raw_retry_count)
except:
    retry_count = DEFAULT_RETRY_COUNT
```

Python 3.14 permits parenthesis-free multiple exception types from PEP 758.
Use it when it reads cleanly, and keep `as err` cases parenthesized because the unparenthesized form is invalid with `as`.

```python
# Good
try:
    retry_count = parse_retry_count(value)
except ValueError, TypeError:
    retry_count = DEFAULT_RETRY_COUNT

try:
    retry_count = parse_retry_count(value)
except (ValueError, TypeError) as err:
    raise ConfigError("invalid retry_count") from err
```

`KeyboardInterrupt` and `SystemExit` derive from `BaseException`, not `Exception`.
That is why `except Exception` is the right breadth for a last-resort catch-all in an application boundary: it catches ordinary failures while letting user interrupts and interpreter exits through.

```python
# Good
try:
    run_batch()
except Exception:
    logger.exception("batch failed")
    raise
```

Log and re-raise only when the layer truly owns both observability and propagation.
Library code usually raises and lets the application decide how to log.

Use `contextlib.suppress` for the genuinely ignorable case where the exception type and operation are both narrow.

```python
# Good
with contextlib.suppress(FileNotFoundError):
    cache_path.unlink()
```

```python
# Bad
try:
    cache_path.unlink()
except Exception:
    pass
```

## ExceptionGroup and `except*`

Use `ExceptionGroup` when concurrent fan-out can produce several independent failures and the caller should see all of them.
Do not collapse independent task failures into the first exception unless the operation is truly fail-fast.

```python
# Good
errors: list[Exception] = []
for result in results:
    if isinstance(result, Exception):
        errors.append(result)

if errors:
    raise ExceptionGroup("syncing repositories failed", errors)
```

`except*` handles matching members inside an exception group and leaves unmatched members to continue propagating.
Plain `except` handles one exception object, including the whole `ExceptionGroup` as a single object.

```python
# Good
try:
    sync_all_repositories(repositories)
except* TimeoutError as group:
    for err in group.exceptions:
        mark_timed_out(err)
except* OSError as group:
    for err in group.exceptions:
        mark_io_failed(err)
```

See [async and concurrency](./async-and-concurrency.md) for TaskGroup behavior and cancellation rules.
This reference owns the exception-handling surface; do not duplicate TaskGroup guidance here.

## Validation at the Boundary

Validate public arguments where invalid values can be identified locally.
Fail fast with a precise exception and a message that names the parameter and the offending value.

```python
# Good
def fetch_page(*, page_size: int) -> Page:
    if page_size < 1 or page_size > 500:
        raise ValueError(f"page_size must be between 1 and 500, got {page_size}")
    return _fetch_page(page_size=page_size)
```

```python
# Bad
def fetch_page(*, page_size: int) -> Page:
    assert 1 <= page_size <= 500
    return _fetch_page(page_size=page_size)
```

Never use `assert` to validate untrusted input or enforce a public contract, because `python -O` removes assert statements.
Use `assert` only for internal invariants the developer believes cannot be false.

```python
# Good
def _normalize_percent(value: float) -> float:
    assert 0.0 <= value <= 1.0, "caller already validated percent range"
    return round(value * 100, 2)
```

### Let downstream APIs validate their own formats

Do not copy a remote service's length, character-set, identifier, or ARN rules into local validation. Those rules belong to the service and can change independently of the client. A copied check can reject values the service accepts, accept values the service rejects, or drift from the value actually sent.

```python
# Bad — copies a service rule and validates a normalized value while sending the original.
def fetch_item(client: ItemClient, item_id: str) -> Item:
    normalized_id = item_id.strip()
    if len(normalized_id) > 64 or not normalized_id.isascii():
        raise ValueError("item_id has an invalid service-defined format")
    return client.fetch(item_id)
```

```python
# Good — the service remains the source of truth; add context once and preserve the cause.
def fetch_item(client: ItemClient, item_id: str) -> Item:
    try:
        return client.fetch(item_id)
    except RemoteValidationError as error:
        raise ItemServiceError(f"fetching item {item_id!r} failed") from error
```

Validate locally when the rule is yours: a required argument, product policy, a cross-field invariant, or a precondition needed before a multi-step operation. Pydantic is appropriate for validating an untrusted payload against a schema your application owns; it is not a reason to mirror every constraint of a downstream service.

## Error Messages

A good message says what was attempted, what was wrong, the offending value when safe, and what the caller can do.
Use message fragments without trailing punctuation unless punctuation is part of a quoted value or a complete multi-sentence explanation.
Never leak secrets, authorization headers, connection strings, or full response bodies into an exception message.

```python
# Bad
raise ValueError("bad input")
```

```python
# Good
raise ValueError("region must be one of ['us-east', 'eu-west'], got 'moon-base'")
```

```python
# Bad
raise ServiceError(f"request failed: {response.text}")
```

```python
# Good
raise ServiceError(
    "creating inventory item failed with status 409 and request_id='req-123'; choose a unique item_id"
)
```

When the offending value may contain a secret, redact or describe it instead of interpolating it.

## Guard Clauses and Early Returns

Keep the happy path left-aligned.
Return or raise early on precondition failure.
Avoid `else` after a block that returns or raises.

```python
# Bad
def activate_user(user: User | None) -> ActivationResult:
    if user is not None:
        if user.email:
            if not user.disabled:
                token = create_activation_token(user)
                return send_activation_email(user.email, token)
            else:
                raise ValueError(f"user {user.id} is disabled")
        else:
            raise ValueError(f"user {user.id} has no email")
    else:
        raise ValueError("user is required")
```

```python
# Good
def activate_user(user: User | None) -> ActivationResult:
    if user is None:
        raise ValueError("user is required")
    if not user.email:
        raise ValueError(f"user {user.id} has no email")
    if user.disabled:
        raise ValueError(f"user {user.id} is disabled")

    token = create_activation_token(user)
    return send_activation_email(user.email, token)
```

Apply the same shape to resource code: validate, acquire, perform the operation, and return the result without nesting the normal path.

## Sentinels vs Exceptions

Do not return `None` or a sentinel for an exceptional condition.
Raise an exception for a failure that prevents the operation from producing its documented result.
Return `None` only when absence is an ordinary, documented result.

```python
# Good
def find_user(email: str) -> User | None:
    """Return the user for email, or None when no user exists."""
    return users_by_email.get(email)
```

```python
# Bad
def load_user_profile(user_id: str) -> UserProfile | None:
    try:
        return read_profile(user_id)
    except OSError:
        return None
```

Use a module-level sentinel object for "not supplied" when `None` is a legal value.

```python
# Good
_MISSING = object()


def update_label(item_id: str, label: str | None | object = _MISSING) -> None:
    if label is _MISSING:
        return
    _write_label(item_id, label)
```

## Cleanup

Use context managers for resources with acquisition and release.
Use `try`/`finally` when the cleanup does not fit a context manager.

```python
# Good
with path.open("w", encoding="utf-8") as stream:
    stream.write(rendered_config)
```

```python
# Good
lock.acquire()
try:
    update_shared_state()
finally:
    lock.release()
```

Use `contextlib.contextmanager` for small custom resource scopes, and use `contextlib.ExitStack` when the number of resources is dynamic.

```python
# Good
@contextlib.contextmanager
def changed_directory(path: Path) -> Iterator[None]:
    previous = Path.cwd()
    os.chdir(path)
    try:
        yield
    finally:
        os.chdir(previous)
```

```python
# Good
with contextlib.ExitStack() as stack:
    streams = [stack.enter_context(path.open(encoding="utf-8")) for path in paths]
    process_streams(streams)
```

Never `return`, `break`, or `continue` from a `finally` block.
PEP 765 makes those control-flow statements emit `SyntaxWarning` because they discard in-flight exceptions.

```python
# Bad
def save_record(record: Record) -> bool:
    try:
        write_record(record)
    finally:
        return True
```

## Picklability

Custom exceptions must round-trip through `pickle`, `copy.copy`, and `copy.deepcopy`.
Exceptions cross process boundaries in `ProcessPoolExecutor`, `multiprocessing`, Celery, and `pytest-xdist`.
Python's default exception reduction replays only `args`, so an exception with required keyword-only fields cannot be reconstructed unless you teach it how.

```python
# Bad
class JobError(Exception):
    def __init__(self, message: str, *, job_id: str) -> None:
        super().__init__(message)
        self.message = message
        self.job_id = job_id
```

```python
# Good
def _rebuild_job_error(error_type: type["JobError"], message: str, job_id: str) -> "JobError":
    return error_type(message, job_id=job_id)


class JobError(Exception):
    def __init__(self, message: str, *, job_id: str) -> None:
        super().__init__(message)
        self.message = message
        self.job_id = job_id

    def __reduce__(self) -> tuple[object, tuple[type["JobError"], str, str]]:
        return (_rebuild_job_error, (type(self), self.message, self.job_id))
```

Keep the rebuild function at module scope so pickle can import it.
If a subclass adds constructor fields, override the reduction path or a shared field-collection helper so every stored field participates.

```python
# Good
@pytest.mark.parametrize("clone", [pickle.loads, copy.copy, copy.deepcopy])
def test_job_error_round_trips(clone: Callable[[JobError], JobError]) -> None:
    err = JobError("job failed", job_id="job-123")
    cloned = clone(pickle.dumps(err)) if clone is pickle.loads else clone(err)

    assert type(cloned) is JobError
    assert cloned.args == ("job failed",)
    assert cloned.job_id == "job-123"
```

## EAFP vs LBYL

EAFP means "easier to ask forgiveness than permission": perform the operation and handle the exception.
LBYL means "look before you leap": check preconditions before the operation.
Both are idiomatic when used for the right failure mode.

| Style | Use When |
| --- | --- |
| EAFP | The operation is the authority, the state may change between check and use, or the missing case is uncommon. |
| LBYL | Validation is local, cheap, deterministic, and produces a better public error message. |

Prefer EAFP for filesystem operations because another process can change the file between an existence check and the read.

```python
# Bad
if config_path.exists():
    data = config_path.read_text(encoding="utf-8")
else:
    data = "{}"
```

```python
# Good
try:
    data = config_path.read_text(encoding="utf-8")
except FileNotFoundError:
    data = "{}"
```

Prefer EAFP for mapping access when the lookup itself is the operation or a concurrent/custom mapping may change between checks.

```python
# Good
try:
    handler = handlers[event_type]
except KeyError as err:
    raise LookupError(f"no handler registered for event_type={event_type!r}") from err
```

Prefer LBYL when rejecting bad public inputs before any side effect.

```python
# Good
if batch_size < 1:
    raise ValueError(f"batch_size must be positive, got {batch_size}")
```

## `__repr__` for Structured Exceptions

Give structured exceptions a `__repr__` that shows stable fields useful in tests and debugging.
Never include a large payload, response body, authorization header, token, or full request object.

```python
# Good
class ImportJobError(Exception):
    def __init__(self, message: str, *, job_id: str, status_code: int) -> None:
        super().__init__(message)
        self.message = message
        self.job_id = job_id
        self.status_code = status_code

    def __repr__(self) -> str:
        return (
            f"{type(self).__name__}("
            f"message={self.message!r}, "
            f"job_id={self.job_id!r}, "
            f"status_code={self.status_code!r})"
        )
```

```python
# Bad
class ImportJobError(Exception):
    def __init__(self, message: str, *, response: Response) -> None:
        super().__init__(message)
        self.response = response

    def __repr__(self) -> str:
        return f"ImportJobError(response={self.response.text!r})"
```
