# HTTP Clients

Use this reference when adding or reviewing Python code that calls HTTP services from libraries, SDK packages, data jobs, or automation.
This file owns `httpx` client construction, lifetime, timeouts, retries, TLS, request building, response handling, and HTTP test seams.

`httpx` is the HTTP client for both sync and async code because one library covers `Client` and `AsyncClient` with the same request API, supports HTTP/2, and exposes pluggable transports for tests and special deployment needs.
Treat `requests` as maintenance-mode for new project code because it has no async story; use `urllib.request` only for a dependency-free script that cannot add `httpx`.

## Contents

- Client instances only and resource lifetime
- Timeouts are mandatory
- Minimal client configuration
- Authentication
- Retries and back-off
- Error translation
- Building requests safely
- Responses
- TLS
- Logging and redaction
- Testing HTTP
- Connection and performance notes

## Client Instances Only

Always use a `Client` or `AsyncClient`, never module-level helpers, outside an interactive one-off probe.
`httpx.get(...)` and `requests.get(...)` open and discard a connection per call, losing pooling, keep-alive, cookie persistence, and shared configuration.

```python
import httpx


# Good
with httpx.Client(
    base_url="https://api.example.invalid",
    headers={"Accept": "application/json"},
    timeout=httpx.Timeout(10.0, connect=3.0),
) as client:
    response = client.get("/v1/invoices", params={"status": "open"})
    response.raise_for_status()
```

```python
import httpx
import requests


# Bad
response = httpx.get("https://api.example.invalid/v1/invoices?status=open")
response = requests.get("https://api.example.invalid/v1/invoices?status=open")
```

Construct one client per logical scope and close it when that scope ends.
The scope might be a batch job, a repository object, an SDK client, a request-scoped service object, or a pytest fixture.

| Pattern | When to Use |
| --- | --- |
| `with httpx.Client(...) as client` | Short blocking operation with a clear lexical lifetime |
| `async with httpx.AsyncClient(...) as client` | Short async operation with a clear lexical lifetime |
| Private client attribute plus `close()` | Long-lived sync owner such as an SDK client |
| Private client attribute plus `aclose()` | Long-lived async owner in one event loop |
| Module-level `httpx.get(...)` | Interactive probe only, not project code |

## Resource Lifetime

Use context managers for clients that own sockets.
Leaving a client unclosed leaks connections and prevents the pool from releasing resources promptly.

```python
import httpx


# Good
with httpx.Client(timeout=httpx.Timeout(10.0, connect=3.0)) as client:
    response = client.get("https://api.example.invalid/v1/status")
    response.raise_for_status()
```

```python
import httpx


async def check_status() -> None:
    # Good
    async with httpx.AsyncClient(timeout=httpx.Timeout(10.0, connect=3.0)) as client:
        response = await client.get("https://api.example.invalid/v1/status")
        response.raise_for_status()
```

When an object owns a long-lived client, keep it private and expose explicit close operations plus context-manager support.
Use `typing.Self` for `__enter__` so subclasses keep the right type.

```python
from typing import Self
from urllib.parse import quote

import httpx


class BillingClient:
    def __init__(self, *, base_url: str, timeout: httpx.Timeout) -> None:
        self._client = httpx.Client(base_url=base_url, timeout=timeout)

    def __enter__(self) -> Self:
        return self

    def __exit__(self, exc_type: object, exc: object, traceback: object) -> None:
        self.close()

    def close(self) -> None:
        self._client.close()

    def get_account(self, account_id: str) -> httpx.Response:
        account_path = quote(account_id, safe="")
        response = self._client.get(f"/v1/accounts/{account_path}")
        response.raise_for_status()
        return response
```

```python
from typing import Self

import httpx


class AsyncBillingClient:
    def __init__(self, *, base_url: str, timeout: httpx.Timeout) -> None:
        self._client = httpx.AsyncClient(base_url=base_url, timeout=timeout)

    async def __aenter__(self) -> Self:
        return self

    async def __aexit__(self, exc_type: object, exc: object, traceback: object) -> None:
        await self.aclose()

    async def aclose(self) -> None:
        await self._client.aclose()
```

Do not create a new `AsyncClient` inside a hot loop.
Share one `AsyncClient` across tasks in the same async backend and lifetime, but never share it across event loops.
See [async and concurrency](./async-and-concurrency.md) for ownership, cancellation, and loop-bound resource rules.

## Timeouts Are Mandatory

Every client sets an explicit, finite timeout.
A request with no timeout is a defect, and `timeout=None` requires a written justification in the code review because it disables all timeout enforcement.

HTTPX enforces a default timeout and raises after 5 seconds of network inactivity.
That is safer than `requests`, whose default is no timeout and can hang indefinitely, but project code still sets a deliberate timeout so reviewers know the service budget.

Use `httpx.Timeout(connect=..., read=..., write=..., pool=...)` when the four phases need different limits.
The scalar form is acceptable only when the same inactivity limit is correct for every phase.

| Timeout | Meaning | Choosing Guidance |
| --- | --- | --- |
| `connect` | Time to establish the socket and TLS connection | Keep short, usually a few seconds, because a connect failure is rarely fixed by waiting a minute |
| `read` | Maximum inactivity while receiving response chunks | Match service latency and payload size; streaming endpoints need a deliberate larger value |
| `write` | Maximum inactivity while sending request chunks | Keep close to read for JSON; increase for large uploads |
| `pool` | Time to wait for a pooled connection slot | Keep short enough to expose saturation; tune with `httpx.Limits` |

```python
import httpx


# Good
timeout = httpx.Timeout(
    connect=3.0,
    read=20.0,
    write=10.0,
    pool=2.0,
)
client = httpx.Client(timeout=timeout)
```

```python
import httpx


# Bad
client = httpx.Client(timeout=None)
```

```python
import requests


# Bad
response = requests.get("https://api.example.invalid/v1/reports")
```

Timeouts are not retry budgets.
Set a finite timeout for each attempt and a separate total budget for all retry attempts combined.

## Minimal Client Configuration

Keep client configuration minimal: base URL, headers the API requires, authentication, and timeout.
Do not bake debug logging, verbose retry policy, or caching into a library-level client because those are application policy choices.

This mirrors the Go `resty` rule: build a small client and let consumers configure behavior.
Expose `timeout`, `max_retries`, and `transport` constructor parameters so applications can tune policy and tests can inject `httpx.MockTransport`.

```python
from collections.abc import Callable

import httpx


class CatalogClient:
    def __init__(
        self,
        *,
        base_url: str,
        token_provider: Callable[[], str],
        timeout: httpx.Timeout,
        max_retries: int = 2,
        transport: httpx.BaseTransport | None = None,
    ) -> None:
        self._max_retries = max_retries
        self._client = httpx.Client(
            base_url=base_url,
            headers={"Accept": "application/json"},
            auth=BearerTokenAuth(token_provider),
            timeout=timeout,
            transport=transport,
        )
```

```python
import httpx


# Bad
client = httpx.Client(
    base_url="https://api.example.invalid",
    timeout=httpx.Timeout(60.0),
    event_hooks={"request": [debug_log_request]},
)
```

The bad example makes every consumer inherit debug behavior and log risk.
If a package needs retries or caching, implement them as explicit constructor-controlled policy with conservative defaults and test seams.

## Authentication

Accept a credential provider, not a static token string, so tokens can refresh.
For blocking clients, accept `Callable[[], str]` and wrap it in an `httpx.Auth` subclass.
For async clients, accept `Callable[[], str | Awaitable[str]]` and use an auth class that implements `async_auth_flow` so async credential sources work.

```python
from collections.abc import Callable, Generator

import httpx


class BearerTokenAuth(httpx.Auth):
    def __init__(self, token_provider: Callable[[], str]) -> None:
        self._token_provider = token_provider

    def auth_flow(
        self,
        request: httpx.Request,
    ) -> Generator[httpx.Request, httpx.Response, None]:
        request.headers["Authorization"] = f"Bearer {self._token_provider()}"
        yield request
```

```python
from collections.abc import AsyncGenerator, Awaitable, Callable
import inspect

import httpx


class AsyncBearerTokenAuth(httpx.Auth):
    def __init__(self, token_provider: Callable[[], str | Awaitable[str]]) -> None:
        self._token_provider = token_provider

    async def async_auth_flow(
        self,
        request: httpx.Request,
    ) -> AsyncGenerator[httpx.Request, httpx.Response]:
        token = self._token_provider()
        if inspect.isawaitable(token):
            token = await token
        request.headers["Authorization"] = f"Bearer {token}"
        yield request
```

Do not read credentials from global state inside the client.
Do not log the token, authorization header, refresh response, or credential-provider exception details that contain secrets.

## Retries and Back-Off

Retry only failures that are safe for the operation.
The retry decision is part HTTP semantics and part service contract.

| Failure | Retry Rule |
| --- | --- |
| `GET`, `HEAD`, `OPTIONS`, `TRACE` | Safe to retry when the request body is not consumed in a one-shot way |
| `PUT` and `DELETE` | Retry only when the service documents idempotent behavior for that route |
| `POST` and `PATCH` | Do not retry unless an idempotency key or service-specific deduplication contract is present |
| Connection errors | Retry idempotent operations within the attempt and budget limits |
| `429` | Retry if a budget remains, honoring `Retry-After` |
| `5xx` except `501` | Retry idempotent operations, honoring `Retry-After` on `503` |
| `501` | Do not retry; the server says the method is not implemented |
| Other `4xx` | Do not retry; caller input or authorization must change |

Use exponential back-off with jitter so many workers do not retry in lockstep.
Honor `Retry-After` on `429` and `503` in both delay-seconds and HTTP-date forms.
Cap both the maximum attempt count and the total retry budget.

```python
from datetime import datetime, timezone
from email.utils import parsedate_to_datetime


def retry_after_seconds(value: str, *, now: datetime | None = None) -> float | None:
    if value.isdecimal():
        return max(0.0, float(value))

    try:
        retry_at = parsedate_to_datetime(value)
    except (TypeError, ValueError):
        return None

    if retry_at.tzinfo is None:
        retry_at = retry_at.replace(tzinfo=timezone.utc)
    current_time = now or datetime.now(timezone.utc)
    return max(0.0, (retry_at - current_time).total_seconds())
```

```python
from collections.abc import Callable
import random
import time


def backoff_delay(attempt: int, *, base: float = 0.25, cap: float = 8.0) -> float:
    exponential = min(cap, base * (2 ** (attempt - 1)))
    return random.uniform(0.0, exponential)


def sleep_before_retry(delay: float, *, sleep: Callable[[float], None] = time.sleep) -> None:
    sleep(delay)
```

Make sleep injectable so tests record requested delays instead of waiting.
For async clients, inject `Callable[[float], Awaitable[None]]` and default it to the async library's sleep function used by that package.
See [testing conventions](./testing-conventions.md) for deterministic unit-test seams.

HTTPX's built-in `HTTPTransport(retries=...)` and `AsyncHTTPTransport(retries=...)` retry connection failures such as `ConnectError` and `ConnectTimeout`.
They do not retry response status codes such as `429` or `503`, so response-level retry belongs in your wrapper.

## Error Translation

Call `response.raise_for_status()` for responses where any non-2xx status is exceptional.
Catch the split deliberately: `httpx.HTTPStatusError` means the server returned a response, while `httpx.RequestError` means the request failed before a usable response was available.

Translate transport and status failures into the project's own exception hierarchy so callers do not have to import `httpx` to handle failures.
Preserve the status code, request method, request path, and any request-id header on the raised exception.
Never put the full response body in the exception message.
See [errors and exceptions](./errors-and-exceptions.md) for exception hierarchy and chaining rules.

```python
from dataclasses import dataclass

import httpx


@dataclass(frozen=True, slots=True, kw_only=True)
class ServiceRequestError(Exception):
    method: str
    path: str
    status_code: int | None = None
    request_id: str | None = None

    def __str__(self) -> str:
        status = f" status={self.status_code}" if self.status_code is not None else ""
        request_id = f" request_id={self.request_id}" if self.request_id else ""
        return f"{self.method} {self.path} failed{status}{request_id}"


def translate_http_error(error: httpx.HTTPError) -> ServiceRequestError:
    request = error.request
    if isinstance(error, httpx.HTTPStatusError):
        response = error.response
        return ServiceRequestError(
            method=request.method,
            path=request.url.path,
            status_code=response.status_code,
            request_id=response.headers.get("x-request-id"),
        )
    return ServiceRequestError(method=request.method, path=request.url.path)
```

```python
from urllib.parse import quote

import httpx


def get_invoice(client: httpx.Client, invoice_id: str) -> Invoice:
    try:
        response = client.get(f"/v1/invoices/{quote(invoice_id, safe='')}")
        response.raise_for_status()
    except httpx.HTTPError as error:
        raise translate_http_error(error) from error
    return parse_invoice(response.json())
```

Do not include `response.text` in the message.
If the service returns a safe, bounded, structured error code, store that code on the exception as a field after explicit parsing and redaction.

## Building Requests Safely

Pass query parameters through `params=`.
Do not concatenate query strings by hand because reserved characters, repeated keys, and percent-encoding rules are easy to get wrong.

```python
import httpx


# Good
response = client.get(
    "/v1/invoices",
    params={"status": "open", "owner": owner_email},
)
```

```python
# Bad
response = client.get(f"/v1/invoices?status=open&owner={owner_email}")
```

Quote caller-supplied path segments with `urllib.parse.quote(value, safe="")`.
This prevents a value containing `/`, `?`, `#`, or `%2F` from changing the route or query.

```python
from urllib.parse import quote


account_id = quote(caller_account_id, safe="")
response = client.get(f"/v1/accounts/{account_id}")
```

Use `json=` for JSON bodies.
This lets HTTPX encode the body consistently and avoids bugs from hand-built JSON strings, wrong character encodings, or mismatched `Content-Length`.

```python
response = client.post(
    "/v1/invoices",
    headers={"Accept": "application/json"},
    json={"amountCents": amount_cents, "currency": "USD"},
)
```

Set `Accept` and `Content-Type` deliberately.
`Accept` tells the server what response representation the client can parse, and `Content-Type` tells the server how to decode a request body.
When `json=` is used, HTTPX sets the JSON content type; if a service needs a vendor media type, set it explicitly.

```python
response = client.post(
    "/v1/events",
    headers={
        "Accept": "application/json",
        "Content-Type": "application/vnd.example.event+json",
    },
    content=event_json_bytes,
)
```

## Responses

Return typed response models instead of passing raw `dict`s through the codebase.
Model only the fields the package reads or exposes, and keep wire names when the API schema defines them.
See [typing](./typing.md) for `TypedDict` and `ReadOnly` response-model guidance.

```python
from typing import ReadOnly, TypedDict


class InvoiceResponse(TypedDict):
    id: ReadOnly[str]
    amountCents: ReadOnly[int]
    status: ReadOnly[str]
```

Check `response.status_code` deliberately when a status is an ordinary result instead of an exception.
A `404` for "optional resource absent" can be a branch, while a `404` for "required invoice missing" should raise the project error.

```python
from urllib.parse import quote

import httpx


def find_invoice(client: httpx.Client, invoice_id: str) -> InvoiceResponse | None:
    response = client.get(f"/v1/invoices/{quote(invoice_id, safe='')}")
    if response.status_code == httpx.codes.NOT_FOUND:
        return None
    response.raise_for_status()
    return parse_invoice(response.json())
```

Stream large bodies instead of loading them into memory.
Use `client.stream(...)` or `async with client.stream(...)` and process chunks inside the context block.

```python
from pathlib import Path
from urllib.parse import quote

import httpx


def download_report(client: httpx.Client, report_id: str, destination: Path) -> None:
    with client.stream("GET", f"/v1/reports/{quote(report_id, safe='')}/download") as response:
        response.raise_for_status()
        with destination.open("wb") as output:
            for chunk in response.iter_bytes():
                output.write(chunk)
```

## TLS

Use `truststore` so TLS validates against the operating system's native trust store, which lets locally installed and custom root CAs work without bundling a separate CA file.
Pass an `ssl.SSLContext` to `verify=`.

```python
import ssl

import httpx
import truststore


ssl_context = truststore.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
client = httpx.Client(
    verify=ssl_context,
    timeout=httpx.Timeout(10.0, connect=3.0),
)
```

Never set `verify=False`.
Never disable certificate verification to work around a local or custom CA; configure the OS trust store or pass a proper `ssl.SSLContext` instead.

```python
import httpx


# Bad
client = httpx.Client(verify=False, timeout=httpx.Timeout(10.0))
```

## Logging and Redaction

Library code does not configure logging, dependency loggers, or global handlers.
`httpx`'s own `httpx` logger emits every request at `INFO` including the full URL and query string, which is outside any redaction a wrapper performs.
Applications that send secrets in query strings should raise that logger to `WARNING`.
Do not reconfigure it from library code.
See [logging](./logging.md) for the library/application logging boundary and redaction rules.

## Testing HTTP

Use `httpx.MockTransport` passed through the client's `transport` parameter.
Prefer that to monkeypatching HTTPX internals because the transport is the documented extension point and exercises the same request-building path as production.

```python
import httpx


def handler(request: httpx.Request) -> httpx.Response:
    assert request.url.path == "/v1/invoices"
    response_body = {"items": []}
    return httpx.Response(200, json=response_body)


transport = httpx.MockTransport(handler)
client = CatalogClient(
    base_url="https://api.example.invalid",
    token_provider=lambda: "test-token",
    timeout=httpx.Timeout(10.0),
    transport=transport,
)
```

The same pure handler shape serves both the sync and async client when it does not perform I/O.
Name raw HTTP fixture data `response_body`; reserve `payload` for outgoing request bodies.
See [testing conventions](./testing-conventions.md) for fixture scope, no-live-network policy, and async test setup.

## Connection and Performance Notes

Reusing a client is the single biggest performance factor because it enables connection pooling and keep-alive.
Tune pool size only after reuse is already in place.

```python
import httpx


limits = httpx.Limits(
    max_connections=100,
    max_keepalive_connections=20,
    keepalive_expiry=5.0,
)
client = httpx.Client(limits=limits, timeout=httpx.Timeout(10.0, connect=3.0))
```

Enable HTTP/2 only when the server supports it and measurement shows it helps.
HTTPX leaves HTTP/2 disabled by default; `http2=True` is available on both `Client` and `AsyncClient`, and the negotiated version is visible on `response.http_version`.

| Setting | Rule |
| --- | --- |
| Reused client | Default for all project code |
| `httpx.Limits` | Use when concurrency, file descriptors, or server limits need explicit bounds |
| `http2=True` | Use only for measured benefit against a server that supports HTTP/2 |
| New client per request | Avoid; it defeats pooling and dominates latency |
