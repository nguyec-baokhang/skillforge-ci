# Async and Concurrency

Use this reference when adding or reviewing Python code that overlaps I/O, starts tasks, handles cancellation, uses thread/process/interpreter pools, or exposes both sync and async APIs.
The governing rule matches the Go concurrency rule: use concurrency to express genuinely independent work, not to hide control flow.

Start sequential, introduce concurrency only when work can overlap or must stay responsive, and make every task's owner and lifetime obvious.
Every unit of concurrent work needs a visible way to stop, finish, or be joined.

## Contents

- Defaults and choosing a concurrency model
- Structured concurrency and cancellation
- The blocking-call hazard
- asyncio vs anyio
- Offering both sync and async APIs
- Async resource lifetime and concurrency limits
- Async iteration and generators
- Threads, processes, and interpreters
- Common mistakes

## Defaults

- Prefer plain sequential code until concurrency removes real waiting or preserves responsiveness.
- Prefer structured concurrency over detached background work.
- Prefer `asyncio.TaskGroup` or `anyio.create_task_group()` for fan-out.
- Bound fan-out against user input, remote services, memory, and file descriptors.
- Give every client, executor, task group, and queue an owner that closes or drains it.
- Treat cancellation as normal control flow, not as an error to suppress.
- Keep blocking calls out of coroutines.

## Choosing a Concurrency Model

Pick the model from the work's blocking behavior, not from the shape of the API you wish you had.

| Workload | Use | Why |
| -------- | --- | --- |
| I/O-bound concurrency with async-ready libraries | `asyncio` or `anyio` | The event loop overlaps waits without tying up one OS thread per operation. |
| Blocking I/O you cannot make async | `asyncio.to_thread()`, `anyio.to_thread.run_sync()`, or `ThreadPoolExecutor` | The event loop remains responsive while the blocking library runs in a worker thread. |
| CPU-bound work on a normal GIL build | `ProcessPoolExecutor` | Separate processes sidestep the GIL and can run Python bytecode on multiple cores. |
| CPU-bound work needing cheaper isolation on 3.14 | `InterpreterPoolExecutor` with PEP 734-style communication | Subinterpreters have separate GILs and less process overhead, but startup is still slow, memory is per interpreter, sharing is limited, and many C extensions are not compatible. |
| Simple local work or dependent steps | Plain sequential code | Sequential code is easier to read, test, debug, and cancel correctly. |

Threads do not help CPU-bound Python bytecode on a GIL build.
Use threads for blocking I/O, not for making a CPU-heavy loop faster.

Use `InterpreterPoolExecutor` deliberately.
It is useful when process overhead is too high and the callable, arguments, results, and imported extensions work in isolated interpreters.
It is not a drop-in replacement for threads because workers cannot share mutable objects and must communicate through supported cross-interpreter channels or serialization.

## Structured Concurrency

Use `asyncio.TaskGroup` as the default for asyncio fan-out.
It replaces most `asyncio.gather()` calls and almost every bare `asyncio.create_task()` call.

The `async with` block is the owner.
It does not exit until every child task has finished.
If one child fails with a non-cancellation exception, the task group cancels its siblings, waits for them, and raises an `ExceptionGroup`.
Handle grouped failures with `except*`; see [errors and exceptions](./errors-and-exceptions.md) for the exception-group handling rules.

```python
# Good
import asyncio


async def fetch_status(client: "AsyncStatusClient", service: str) -> tuple[str, str]:
    status = await client.get_status(service)
    return service, status


async def collect_statuses(client: "AsyncStatusClient", services: list[str]) -> dict[str, str]:
    tasks: list[asyncio.Task[tuple[str, str]]] = []
    try:
        async with asyncio.TaskGroup() as group:
            for service in services:
                tasks.append(group.create_task(fetch_status(client, service)))
    except* TimeoutError as errors:
        raise ServiceStatusError("timed out while collecting service status") from errors

    return dict(task.result() for task in tasks)
```

```python
# Bad
import asyncio


async def collect_statuses(client: "AsyncStatusClient", services: list[str]) -> dict[str, str]:
    tasks = [asyncio.create_task(client.get_status(service)) for service in services]
    results = await asyncio.gather(*tasks)
    return dict(zip(services, results, strict=True))
```

The bad version makes ownership weaker.
If `gather()` raises with `return_exceptions=False`, the first exception is propagated while other awaitables are not cancelled by `gather()`.
If you use `gather(return_exceptions=True)`, document why each exception is data and not a failure that should cancel sibling work.

Bare `asyncio.create_task()` is allowed only when the caller holds a strong reference and has an explicit observation path.
The event loop keeps only weak references to tasks, so an unreferenced task may disappear mid-execution.

```python
# Good
background_tasks: set[asyncio.Task[None]] = set()


def start_metrics_flush(flusher: "MetricsFlusher") -> None:
    task = asyncio.create_task(flusher.flush_periodically(), name="metrics-flush")
    background_tasks.add(task)
    task.add_done_callback(background_tasks.discard)
    task.add_done_callback(log_unhandled_task_failure)
```

```python
# Bad
def start_metrics_flush(flusher: "MetricsFlusher") -> None:
    asyncio.create_task(flusher.flush_periodically())
```

## Cancellation

Use `asyncio.timeout()` for relative deadlines and `asyncio.timeout_at()` for absolute deadlines.
Prefer these context managers over `asyncio.wait_for()` because they compose naturally around a block of work and preserve the owner block in the code.

```python
# Good
async def refresh_cache(cache: "AsyncCache") -> None:
    async with asyncio.timeout(5):
        await cache.refresh()
```

```python
# Good
async def refresh_before(cache: "AsyncCache", deadline: float) -> None:
    async with asyncio.timeout_at(deadline):
        await cache.refresh()
```

`asyncio.CancelledError` derives from `BaseException`.
A blanket `except Exception` does not catch it, but a bare `except:` wrongly does.
Never swallow `CancelledError`; re-raise it after cleanup.

```python
# Good
async def stream_rows(cursor: "AsyncCursor") -> list["Row"]:
    rows: list[Row] = []
    try:
        async for row in cursor:
            rows.append(row)
    except asyncio.CancelledError:
        cursor.mark_abandoned()
        raise
    return rows
```

```python
# Bad
async def stream_rows(cursor: "AsyncCursor") -> list["Row"]:
    try:
        return [row async for row in cursor]
    except BaseException:
        return []
```

Use `asyncio.shield()` only for a genuinely uninterruptible completion step, such as sending a final commit, closing a protocol handshake, or making an idempotency record durable.
Keep the shielded section small and hold a task reference when shielding.

```python
# Good
async def commit_once(writer: "AsyncWriter") -> None:
    task = asyncio.create_task(writer.commit(), name="writer-commit")
    await asyncio.shield(task)
```

Cleanup in `finally` must not await something slow and uncancellable.
If cleanup must await, give it its own small timeout or shielded cancel scope and then re-raise cancellation.

```python
# Good
async def use_session(session: "AsyncSession") -> None:
    try:
        await session.run()
    finally:
        async with asyncio.timeout(2):
            await session.aclose()
```

```python
# Bad
async def use_session(session: "AsyncSession") -> None:
    try:
        await session.run()
    finally:
        await session.flush_everything()
```

## The Blocking-Call Hazard

A single blocking call inside a coroutine stalls the entire event loop.
That stalls every other request or task on that worker, including while a retry back-off is sleeping.

Do not call `time.sleep()`, blocking file I/O, blocking socket I/O, or CPU-heavy loops inside a coroutine.
Use `await asyncio.sleep()` for async delays.
Use `asyncio.to_thread()` or `anyio.to_thread.run_sync()` for unavoidable blocking I/O.
Use a process or interpreter pool for CPU-bound work.

```python
# Good
async def retry_after(delay: float) -> None:
    await asyncio.sleep(delay)
```

```python
# Bad
async def retry_after(delay: float) -> None:
    time.sleep(delay)
```

```python
# Good
async def load_legacy_config(path: Path) -> Config:
    text = await asyncio.to_thread(path.read_text, encoding="utf-8")
    return parse_config(text)
```

```python
# Bad
async def load_legacy_config(path: Path) -> Config:
    return parse_config(path.read_text(encoding="utf-8"))
```

Enable asyncio debug mode while investigating stalls.
Debug mode logs slow callbacks and selector delays, and it gives better traces for never-awaited coroutines and never-retrieved task exceptions.

## asyncio vs anyio

Use `anyio` for library code when the public API should run on both asyncio and trio.
It provides one structured-concurrency API, one thread-offload API, cancellation scopes, and the pytest plugin used by this skill's testing rules.

Use plain `asyncio` for an application that will only ever run on asyncio.
Application code owns the event loop choice, so avoiding an extra abstraction is reasonable when no library boundary needs backend portability.

| Need | asyncio | anyio |
| ---- | ------- | ----- |
| Fan-out | `asyncio.TaskGroup` | `anyio.create_task_group()` |
| Start task | `group.create_task(coro())` | `group.start_soon(func, *args)` or `group.create_task(coro)` |
| Blocking I/O offload | `asyncio.to_thread(func, *args)` | `anyio.to_thread.run_sync(func, *args)` |
| Relative timeout that raises | `asyncio.timeout(seconds)` | `anyio.fail_after(seconds)` |
| Relative timeout that exits quietly | custom handling around `asyncio.timeout()` | `anyio.move_on_after(seconds)` |
| Async tests | Use only when the project is asyncio-only | Built-in pytest plugin; see [testing conventions](./testing-conventions.md). |

```python
# Good
import anyio


async def index_documents(index: "AsyncIndex", documents: list["Document"]) -> None:
    async with anyio.create_task_group() as group:
        for document in documents:
            group.start_soon(index.add, document)
```

```python
# Good
from functools import partial
from pathlib import Path

import anyio


async def read_legacy_file(path: Path) -> str:
    with anyio.fail_after(3):
        return await anyio.to_thread.run_sync(partial(path.read_text, encoding="utf-8"))
```

AnyIO cancellation uses cancel scopes and level cancellation.
Always re-raise the framework's cancellation exception when you catch it, using `anyio.get_cancelled_exc_class()` when code must be backend-neutral.

## Offering Both Sync and Async APIs

A library that performs I/O ships two sibling classes with identical public methods: a blocking class and an async class.
The blocking class serves scripts, jobs, notebooks, and simple automation that want direct calls.
The async class serves services, notebooks with a running loop, MCP servers, and agent frameworks where a blocking call would stall every other request on that worker.

Do not derive one from the other.
A sync wrapper around async code that calls `asyncio.run()` fails inside an already-running loop, such as a notebook or server.
An async wrapper around sync code merely moves blocking work onto threads and inherits thread limits, cancellation gaps, and context propagation surprises.

Keep duplication down to the signature, docstring, and a two-line body.
Put all shared logic in dependency-light modules that neither know nor care whether the transport is sync or async.

| Shared module | Owns |
| ------------- | ---- |
| `<package>/_routes.py` | One builder per operation returning path, query parameters, headers, or request objects; path quoting; wire-name mapping; dropping `None`; local argument validation. |
| `<package>/_policy.py` | Retry decisions, idempotency rules, pagination policy, default timeouts, and response-shape normalization that is not transport-specific. |
| `<package>/models.py` | Public request and response models, `TypedDict` payloads, enums, and dataclasses shared by both clients. |
| `<package>/_errors.py` | Translation from transport-neutral failure facts into the project's exception hierarchy. |

```python
# Good
class OrdersClient:
    def get_order(self, order_id: str, *, include_history: bool = False) -> Order:
        """Return one order by ID."""
        request = routes.get_order(order_id, include_history=include_history)
        return self._transport.send(request).json()


class AsyncOrdersClient:
    async def get_order(self, order_id: str, *, include_history: bool = False) -> Order:
        """Return one order by ID."""
        request = routes.get_order(order_id, include_history=include_history)
        return (await self._transport.send(request)).json()
```

```python
# Bad
class OrdersClient:
    def get_order(self, order_id: str) -> Order:
        return asyncio.run(self._async_client.get_order(order_id))
```

```python
# Bad
class AsyncOrdersClient:
    async def get_order(self, order_id: str) -> Order:
        return await asyncio.to_thread(self._sync_client.get_order, order_id)
```

Add a parity test for every sync and async twin.
It must assert that both classes expose the same public method names, that corresponding method signatures are identical except for `async`, and that the async methods are coroutine functions.
Hand-maintained twins drift without this test.

```python
# Good
import inspect


def public_methods(cls: type[object]) -> dict[str, object]:
    return {
        name: member
        for name, member in inspect.getmembers(cls, inspect.isfunction)
        if not name.startswith("_")
    }


def test_sync_async_client_parity() -> None:
    sync_methods = public_methods(OrdersClient)
    async_methods = public_methods(AsyncOrdersClient)

    assert sync_methods.keys() == async_methods.keys()
    for name, sync_method in sync_methods.items():
        async_method = async_methods[name]
        assert inspect.signature(sync_method) == inspect.signature(async_method)
        assert inspect.iscoroutinefunction(async_method)
```

If the number of twins becomes a maintenance burden, generate one side from the other with an `unasync`-style tool.
This is the escape hatch used by projects such as httpcore and urllib3; it is still better than wrapping one runtime model in the other.

## Async Resource Lifetime

Use `async with` for resources that own sockets, streams, connection pools, background tasks, or protocol state.
Expose `aclose()` when a caller must close the resource outside a context manager.
Never let a client own a connection pool that outlives its context without an explicit close path.
See [HTTP clients](./http-clients.md) for client timeout, retry, TLS, and pool conventions.

```python
# Good
async def load_order(base_url: str, token_provider: "TokenProvider") -> Order:
    async with AsyncOrdersClient(base_url, token_provider=token_provider) as client:
        return await client.get_order("A123")
```

```python
# Good
async def load_order(base_url: str, token_provider: "TokenProvider") -> Order:
    client = AsyncOrdersClient(base_url, token_provider=token_provider)
    try:
        return await client.get_order("A123")
    finally:
        await client.aclose()
```

Use `contextlib.asynccontextmanager` for small async resource factories.
Use `AsyncExitStack` when the number of async context managers is dynamic.

```python
# Good
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager


@asynccontextmanager
async def open_order_client(settings: Settings) -> AsyncIterator[AsyncOrdersClient]:
    client = AsyncOrdersClient(settings.base_url, token_provider=settings.token_provider)
    try:
        yield client
    finally:
        await client.aclose()
```

```python
# Good
from contextlib import AsyncExitStack


async def load_regions(settings: Settings) -> dict[str, RegionStatus]:
    async with AsyncExitStack() as stack:
        clients = {
            region: await stack.enter_async_context(open_order_client(region_settings))
            for region, region_settings in settings.regions.items()
        }
        return {region: await client.get_status() for region, client in clients.items()}
```

## Concurrency Limits

Unbounded fan-out over a user-supplied collection is a defect.
Limit concurrency before the service, filesystem, or process does it for you.

Use `asyncio.Semaphore` or `anyio.Semaphore` to bound concurrent calls to a rate-limited service.

```python
# Good
async def fetch_all(client: "AsyncClient", ids: list[str], *, limit: int) -> list[Item]:
    semaphore = asyncio.Semaphore(limit)

    async def fetch_one(item_id: str) -> Item:
        async with semaphore:
            return await client.get_item(item_id)

    async with asyncio.TaskGroup() as group:
        tasks = [group.create_task(fetch_one(item_id)) for item_id in ids]

    return [task.result() for task in tasks]
```

Use bounded queues to apply backpressure between producers and consumers.
An `asyncio.Queue(maxsize=...)` makes the producer wait when consumers fall behind.

```python
# Good
async def produce(queue: asyncio.Queue[WorkItem | None], source: "AsyncSource") -> None:
    async for item in source:
        await queue.put(item)
    await queue.put(None)


async def consume(queue: asyncio.Queue[WorkItem | None], sink: "AsyncSink") -> None:
    while True:
        item = await queue.get()
        try:
            if item is None:
                return
            await sink.write(item)
        finally:
            queue.task_done()


async def copy_items(source: "AsyncSource", sink: "AsyncSink") -> None:
    queue: asyncio.Queue[WorkItem | None] = asyncio.Queue(maxsize=100)
    async with asyncio.TaskGroup() as group:
        group.create_task(produce(queue, source))
        group.create_task(consume(queue, sink))
```

Choose the limit from the downstream contract.
If a service allows ten concurrent requests per token, make the semaphore size ten or lower and put that reason next to the limit.

## Async Iteration and Generators

Use `async for` when each item may require waiting.
Use async generators for streaming results that need `await` between yielded items.

```python
# Good
async def active_orders(client: AsyncOrdersClient) -> AsyncIterator[Order]:
    async for order in client.list_orders():
        if order["status"] == "active":
            yield order
```

An async generator abandoned mid-iteration relies on event-loop shutdown hooks or garbage collection to finalize it.
That cleanup can run late and in the wrong context.
Prefer `contextlib.aclosing()` when a loop can break early.

```python
# Good
from contextlib import aclosing


async def first_active_order(client: AsyncOrdersClient) -> Order | None:
    async with aclosing(client.list_orders()) as orders:
        async for order in orders:
            if order["status"] == "active":
                return order
    return None
```

```python
# Bad
async def first_active_order(client: AsyncOrdersClient) -> Order | None:
    async for order in client.list_orders():
        if order["status"] == "active":
            return order
    return None
```

Do not yield from inside a task group unless you are implementing an async context manager that keeps the same host task through setup and teardown.
Yielding from an async generator while child tasks are still running breaks structured concurrency.

## Threads

Use `ThreadPoolExecutor` for blocking I/O that lacks an async API.
Set an explicit `max_workers` so resource use is visible in code review.
Use the executor as a context manager so it shuts down and joins workers.

```python
# Good
from concurrent.futures import ThreadPoolExecutor


def read_many(paths: list[Path]) -> list[str]:
    with ThreadPoolExecutor(max_workers=8, thread_name_prefix="config-read") as executor:
        return list(executor.map(lambda path: path.read_text(encoding="utf-8"), paths))
```

Protect shared mutable state with `threading.Lock`.
Do not rely on the GIL to make a sequence of operations atomic.

```python
# Good
class TokenCache:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._token: str | None = None

    def set_token(self, token: str) -> None:
        with self._lock:
            self._token = token
```

Python 3.14 supports free-threaded builds, but most projects still run GIL builds.
Do not restructure code for free-threading without a measured reason.
Also do not assume the GIL makes compound operations safe; correct locking is still the rule.

Context variable inheritance differs by build and flags.
On free-threaded builds, `sys.flags.thread_inherit_context` defaults true; on GIL builds, it defaults false.
Pass an explicit `context=` to `threading.Thread` or use `contextvars.copy_context()` when correlation IDs or logging context must cross a thread boundary.
See [logging](./logging.md) for logging-context ownership and redaction rules.

## Processes and Interpreters

Use `ProcessPoolExecutor` for CPU-bound work that must run Python bytecode in parallel.
Submitted callables, arguments, return values, and exceptions must be picklable.
Define worker functions at module top level; lambdas, closures, and REPL-defined functions are not reliable process-pool work items.
See [errors and exceptions](./errors-and-exceptions.md) for the exception-picklability rule.

```python
# Good
from concurrent.futures import ProcessPoolExecutor


def score_document(document: Document) -> Score:
    return calculate_score(document)


def score_all(documents: list[Document]) -> list[Score]:
    with ProcessPoolExecutor(max_workers=4) as executor:
        return list(executor.map(score_document, documents))
```

Process start methods differ by platform and configuration.
Python 3.14 changed the default process-pool start method away from `fork`.
If code depends on `fork`, pass an explicit multiprocessing context and document why.
Prefer code that works under `spawn`: importable module-level functions, explicit inputs, and no hidden dependency on parent process globals.

Use `InterpreterPoolExecutor` only when its isolation model is a good fit.
Each worker has its own interpreter, runtime state, module imports, and GIL.
That can provide true multi-core parallelism with less isolation than processes, but startup is still slow, memory use is per interpreter, mutable object sharing is not available, and many C extensions are incompatible.

```python
# Good
from concurrent.futures import InterpreterPoolExecutor


def normalize_payload(payload: bytes) -> bytes:
    return normalize_json_bytes(payload)


def normalize_all(payloads: list[bytes]) -> list[bytes]:
    with InterpreterPoolExecutor(max_workers=4) as executor:
        return list(executor.map(normalize_payload, payloads))
```

Do not use process or interpreter pools to hide unclear control flow.
The owner still needs a shutdown path, bounded submissions, and observable failures.

## Common Mistakes

| Defect | Fix |
| ------ | --- |
| Fire-and-forget `asyncio.create_task()` without holding a reference | Use `TaskGroup`, or store the task in an owner-owned set and observe completion. |
| `asyncio.gather()` without reasoning about `return_exceptions` | Use `TaskGroup`; if exceptions are values, set `return_exceptions=True` and handle each result explicitly. |
| Blocking inside a coroutine | Replace `time.sleep` with `await asyncio.sleep`, move blocking I/O to `to_thread`, and move CPU-heavy work to a process or interpreter pool. |
| Swallowing `CancelledError` | Catch it only for cleanup and re-raise immediately. |
| Unbounded fan-out over user input | Add a semaphore, bounded queue, executor `max_workers`, or chunked processing limit. |
| Sharing an async client across event loops | Create one client per loop-owning context and close it with `async with` or `aclose()`. |
| Calling `asyncio.run()` from inside a running loop | Make the caller `await` the async API, or provide a separate sync client that does not wrap the async client. |
