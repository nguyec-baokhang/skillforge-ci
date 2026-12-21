# Testing Conventions

Use this reference when writing or reviewing pytest tests for Python packages, SDKs, data code, or automation scripts.
This file owns pytest practice; tool wiring belongs in [tooling](./tooling.md), distribution smoke tests belong in [project layout and packaging](./project-layout-and-packaging.md), and Gherkin/BDD guidance belongs in [BDD testing](./bdd-testing.md).

## Contents

- Layout and test style
- Parametrization and fixtures
- Markers and pytest policy
- Isolation technique and what to cover
- Async tests and sync/async parity
- HTTP in tests
- Time, randomness, and the filesystem
- Coverage, doctests, and optional dependency tests

Two rules govern every unit test:

1. Unit tests are deterministic and isolated: no live network, no real database, no ambient credentials, and no wall-clock dependence.
2. Tests exercise public behavior rather than private implementation details.

Integration tests have a different contract: they verify real interactions across process or service boundaries and may use live network calls, real databases, external services, credentials, deployed infrastructure, or live protocols. Keep them separate from unit tests with the `integration` marker.

## Layout

Mirror `src/<package>/` under `tests/`.
Name test modules `test_*.py`.
Keep `conftest.py` at the narrowest directory scope that needs the fixtures.
Use `tests/data/` for static input files and `tmp_path` for files created during a test.

```text
.
├── src/
│   └── acme_payments/
│       ├── __init__.py
│       ├── invoices.py
│       └── http.py
└── tests/
    ├── conftest.py
    ├── data/
    │   └── invoice-response.json
    ├── test_invoices.py
    └── test_http.py
```

Use a top-level `tests/conftest.py` for suite-wide policy fixtures such as `anyio_backend`.
Use a nested `conftest.py` only when the fixture is specific to that subtree.

## Test Style

Prefer plain pytest functions.
Use classes only for meaningful grouping or shared setup that fixtures cannot express clearly.
Keep one behavior per test.
Name tests with the scenario and expected outcome.
Shape tests as Arrange, Act, Assert even when those labels are not comments.

| Pattern | When to Use |
| --- | --- |
| Plain function | Default for a single behavior |
| Parametrized function | Same behavior across a matrix of inputs |
| Class | Related behavior with shared setup or a readable scenario group |
| Helper function | Repeated construction that is not suite state |

```python
# Good
import pytest

from acme_payments.invoices import Invoice, total_due


@pytest.mark.unit
def test_total_due_applies_discount_before_tax() -> None:
    invoice = Invoice(subtotal_cents=10_000, discount_cents=1_500, tax_rate=0.08)

    result = total_due(invoice)

    assert result == 9_180
```

Split materially different behavior, and parametrize repeated matrices.

## Parametrization

Use `@pytest.mark.parametrize` for input/output matrices.
This is Python's analogue of Go table-driven tests, and it is the default for any matrix of cases.
Give cases readable `ids=` so failures describe the scenario.
Stack parametrization decorators when two dimensions should cross-product.
Use `pytest.param(..., id=..., marks=...)` when one row needs a mark or a more explicit ID.

```python
# Good
import pytest

from acme_payments.invoices import Invoice, InvoiceError, total_due


@pytest.mark.unit
@pytest.mark.parametrize("rounding", ["half-up", "bankers"], ids=["half-up", "bankers"])
@pytest.mark.parametrize(
    ("invoice", "expected_cents"),
    [
        pytest.param(Invoice(10_000, 1_500, 0.08), 9_180, id="discount-before-tax"),
        pytest.param(Invoice(10_000, 0, 0.08), 10_800, id="no-discount"),
        pytest.param(
            Invoice(100, 200, 0.0),
            0,
            id="invalid-discount",
            marks=pytest.mark.xfail(reason="legacy API accepts negative totals until v2"),
        ),
    ],
)
def test_total_due_calculates_expected_amount(invoice: Invoice, expected_cents: int, rounding: str) -> None:
    assert total_due(invoice, rounding=rounding) == expected_cents


@pytest.mark.unit
def test_total_due_rejects_invalid_invoice() -> None:
    with pytest.raises(InvoiceError, match="discount cannot exceed subtotal"):
        total_due(Invoice(100, 200, 0.0))
```

```python
# Bad
@pytest.mark.unit
def test_total_due_with_discount() -> None:
    assert total_due(Invoice(10_000, 1_500, 0.08)) == 9_180


@pytest.mark.unit
def test_total_due_without_discount() -> None:
    assert total_due(Invoice(10_000, 0, 0.08)) == 10_800
```

The bad example is near-identical copy-paste that should be one parametrized test.
A reviewer should ask for parametrization when setup, action, and assertion have the same shape.

## Fixtures

Use fixtures to set up state, not to assert behavior.
Assertions belong in the test body so the behavior under review is visible.
Choose the smallest scope that works.
The default is `function`; use `session` only for genuinely expensive immutable setup.

| Fixture Pattern | When to Use |
| --- | --- |
| `function` scope | Default clean state per test |
| `session` scope | Expensive immutable setup such as a compiled schema |
| `yield` fixture | Setup requires teardown |
| Factory fixture | Tests need per-test variation |
| `tmp_path` | One test creates files |
| `tmp_path_factory` | Many tests need derived temporary directories |
| `monkeypatch` | Scoped environment, attribute, item, or cwd changes |
| `capsys` | Captured stdout or stderr is public behavior |

```python
# Good
from collections.abc import Callable, Iterator
from pathlib import Path

import pytest


@pytest.fixture
def invoice_factory() -> Callable[..., Invoice]:
    def build_invoice(**overrides: object) -> Invoice:
        data = {"subtotal_cents": 10_000, "discount_cents": 0, "tax_rate": 0.0} | overrides
        return Invoice(**data)

    return build_invoice


@pytest.fixture
def invoice_store(tmp_path: Path) -> Iterator[InvoiceRepository]:
    repository = InvoiceRepository(tmp_path / "invoices.jsonl")
    yield repository
    repository.close()


@pytest.mark.unit
def test_repository_reads_saved_invoice(invoice_store: InvoiceRepository, invoice_factory: Callable[..., Invoice]) -> None:
    invoice = invoice_factory(subtotal_cents=2_500)

    invoice_store.save(invoice)

    assert invoice_store.list_invoices() == [invoice]
```

```python
# Good
@pytest.fixture(scope="session")
def shared_schema_dir(tmp_path_factory: pytest.TempPathFactory) -> Path:
    schema_dir = tmp_path_factory.mktemp("compiled-schema")
    compile_schema(schema_dir / "schema.json")
    return schema_dir


@pytest.mark.unit
def test_report_uses_environment_and_stdout(monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]) -> None:
    monkeypatch.setenv("ACME_REGION", "us-east-1")
    write_report([{"invoice_id": "inv-123"}])

    captured = capsys.readouterr()
    assert load_region() == "us-east-1"
    assert captured.out == "invoice_id\ninv-123\n"
```

Do not hide important expectations in a fixture.
If a fixture fails, it should fail because setup failed, not because the behavior under test was wrong.

## Markers and Pytest Policy

Mark fast isolated tests with `@pytest.mark.unit`.
Mark tests requiring external services, credentials, or deployed infrastructure with `@pytest.mark.integration`.
Projects may register further non-unit markers that match their pipeline stages, such as `e2e` or `regression`; these follow the integration contract and are excluded from the default run.
Register every marker in pytest configuration.
Default local runs select unit tests.

| Marker | Meaning | Local Default |
| --- | --- | --- |
| `unit` | Deterministic, isolated, no live network, no real database, no ambient credentials | Included |
| `integration` | Verifies real boundaries and may use live network calls, real databases, external services, credentials, deployed infrastructure, or live protocols | Excluded |

```toml
[tool.pytest.ini_options]
testpaths = ["tests", "src"]
markers = [
  "unit: fast isolated tests that use no live network, real database, ambient credentials, or wall-clock dependence",
  "integration: tests that require external services, credentials, deployed infrastructure, or live protocols",
]
addopts = [
  "--import-mode=importlib",
  "--doctest-modules",
  "-m",
  "unit",
  "--cov=src",
  "--cov-branch",
  "--cov-fail-under=95",
]
strict = true
filterwarnings = ["error"]
```

`strict = true` in `[tool.pytest.ini_options]` requires pytest 9 or newer, so the dev group declares `pytest>=9`.
pytest 8 does not recognize the key and only warns, so none of the strict checks apply.

Doctests cannot carry markers, so `-m unit` silently deselects every doctest that `--doctest-modules` collects.
Mark them `unit` in a repository-root `conftest.py`.
The file sits at the root, not in `tests/`, so the hook also loads when only `src/` is collected:

```python
# conftest.py
import pytest


@pytest.hookimpl(tryfirst=True)
def pytest_collection_modifyitems(items: list[pytest.Item]) -> None:
    """Mark doctests as unit tests so the default ``-m unit`` run keeps them."""
    for item in items:
        if isinstance(item, pytest.DoctestItem):
            item.add_marker(pytest.mark.unit)
```

`tryfirst=True` runs the hook before pytest's own `-m` deselection.
Confirm the fix by checking that the doctests appear in `pytest -v` output rather than in the `deselected` count.
Do not fix this by moving `-m unit` out of `addopts` and into `make unit-test`; a bare `pytest` would then run integration tests by default.

Leave `scripts` out of `testpaths` unless project scripts carry doctests worth running.
pytest collects only the listed paths, so doctests in `scripts/` are skipped until `scripts` is added.
Once it is added, `--doctest-modules` imports every module under it, so each script must be import-safe behind an `if __name__ == "__main__":` guard.
A standalone PEP 723 script whose inline dependencies are not in the dev environment fails collection with `ModuleNotFoundError`; exclude it from the root `conftest.py` with `collect_ignore = ["scripts/<name>.py"]`, or add those dependencies to the dev group.

`strict = true` enables every pytest strictness option, so unknown config keys, unregistered markers, non-unique parametrize IDs, and unexpectedly passing `xfail` tests fail; do not repeat `--strict-config` or `--strict-markers` in `addopts`.
`--import-mode=importlib` is pytest's recommended mode for new projects: it does not modify `sys.path`, and test files in different directories may share a name.
Test modules cannot import each other under it, so share helpers through fixtures in `conftest.py`.
`filterwarnings = ["error"]` means a warning fails the run.
Fix the cause.
Only when a third-party warning is genuinely out of reach should you add a narrow filter naming the warning class and module, with a comment explaining why.

```toml
[tool.pytest.ini_options]
filterwarnings = [
  "error",
  # Third-party warning until acme-json>=4.2 supports Python 3.14.
  "ignore:datetime\\.utcnow\\(\\) is deprecated:DeprecationWarning:acme_json\\.legacy",
]
```

## Isolation Technique

Inject dependencies at ownership boundaries rather than patching deep internals of third-party libraries.
Patching a library's internals couples the test to that library's version.
Use `monkeypatch.setattr`, `monkeypatch.setenv`, `monkeypatch.delitem`, and `monkeypatch.chdir` for scoped changes.
Prefer a small hand-written fake or stub over a mock framework when the fake is clearer.
Use `unittest.mock` when interaction assertions are the clearest expression of behavior.

```python
# Good
from dataclasses import dataclass
from unittest.mock import Mock

import pytest


@dataclass
class FakeGateway:
    status: str
    captured_payload: dict[str, object] | None = None

    def charge(self, payload: dict[str, object]) -> str:
        self.captured_payload = payload
        return self.status


@pytest.mark.unit
def test_charge_card_sends_amount_to_gateway() -> None:
    gateway = FakeGateway(status="approved")

    result = charge_card(gateway, card_token="tok_123", amount_cents=2_500)

    assert result == "approved"
    assert gateway.captured_payload == {"card_token": "tok_123", "amount_cents": 2_500}


@pytest.mark.unit
def test_refund_records_audit_event() -> None:
    audit_log = Mock()
    service = RefundService(audit_log=audit_log)

    service.refund("pay-123")

    audit_log.record.assert_called_once_with("refund", payment_id="pay-123")
```

```python
# Bad
@pytest.mark.unit
def test_charge_card_patches_httpx_pool(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr("httpx._transports.default.ConnectionPool.handle_request", fake_send)

    assert charge_card_with_default_client("tok_123", 2_500).status == "approved"
```

The bad test patches a private `httpx` implementation detail.
Pass a transport, client, gateway, clock, or function into code you own instead.

## What to Cover

Cover success paths, boundaries, invalid input, translated or raised errors, and optional-dependency absence.
See [errors and exceptions](./errors-and-exceptions.md) for exception hierarchy and chaining conventions.

| Behavior | Example |
| --- | --- |
| Success path | A valid invoice returns the expected total |
| Boundary | Zero amount, maximum size, empty page, first retry |
| Invalid input | Missing required field raises the documented exception |
| Translated error | A vendor timeout becomes the project's public timeout error |
| Optional absence | Importing an optional module without its extra names the missing extra |

Use `pytest.raises(..., match=...)` to assert the message.
For structured exceptions, assert attributes on `exc_info.value`.

```python
# Good
import pytest

from acme_payments.errors import PaymentDeclinedError


@pytest.mark.unit
def test_charge_card_translates_gateway_decline() -> None:
    gateway = FakeGatewayDecline(code="insufficient_funds")

    with pytest.raises(PaymentDeclinedError, match="card was declined") as exc_info:
        charge_card(gateway, card_token="tok_123", amount_cents=2_500)

    assert exc_info.value.code == "insufficient_funds"
    assert exc_info.value.retryable is False
```

## Async Tests

Use anyio's bundled pytest plugin, not `pytest-asyncio`.
Mark async tests with `@pytest.mark.anyio`.
Provide an `anyio_backend` fixture in `tests/conftest.py` so the suite runs on both asyncio and trio.
Include `anyio[trio]` in the development dependency group when the suite parametrizes the trio backend.
Do not add `pytest-asyncio` or `asyncio_*` settings.
See [async and concurrency](./async-and-concurrency.md) for production async design rules.

```python
# tests/conftest.py
import pytest


@pytest.fixture(params=["asyncio", "trio"])
def anyio_backend(request: pytest.FixtureRequest) -> str:
    return str(request.param)
```

```python
# Good
import pytest


@pytest.mark.unit
@pytest.mark.anyio
async def test_async_client_fetches_invoice(async_client: AsyncInvoiceClient) -> None:
    invoice = await async_client.get_invoice("inv-123")

    assert invoice.id == "inv-123"
```

Keep standalone async tests for behavior that is inherently async-specific, such as cancellation, task groups, timeouts, or awaited providers.

## Testing Sync and Async Variants Once

When a project exposes sync and async variants, write each behavior matrix once.
Hand-duplicated sync and async test bodies drift because one gets new cases while the other keeps old coverage.
Use a `client_mode` fixture parametrized over the sync and async backends, plus a small `blocking` helper that runs a coroutine method on the selected backend.

```python
# tests/conftest.py
from collections.abc import Awaitable, Callable
from typing import TypeVar

import anyio
import pytest

T = TypeVar("T")


@pytest.fixture(params=["sync", "asyncio", "trio"])
def client_mode(request: pytest.FixtureRequest) -> str:
    return str(request.param)


@pytest.fixture
def blocking(client_mode: str) -> Callable[[Awaitable[T]], T]:
    def run(awaitable: Awaitable[T]) -> T:
        async def wait_for_result() -> T:
            return await awaitable

        return anyio.run(wait_for_result, backend=client_mode)

    return run
```

```python
# tests/test_invoices.py
@pytest.fixture
def client(client_mode: str, blocking: BlockingRunner, transport: httpx.MockTransport) -> InvoiceClientProtocol:
    if client_mode == "sync":
        return InvoiceClient(transport=transport)
    return BlockingAsyncInvoiceClient(AsyncInvoiceClient(transport=transport), blocking)


@pytest.mark.unit
def test_get_invoice_returns_public_model(client: InvoiceClientProtocol) -> None:
    assert client.get_invoice("inv-123").id == "inv-123"
```

Keep the wrapper small and test-focused.
Production code should not grow adapter layers solely to satisfy tests.

## HTTP in Tests

Use `httpx.MockTransport` and pass it through the client's `transport` argument.
Name data returned by a mock response `response_body`.
Name data sent in a request `payload`.
Inject retry sleep so tests record back-off delays instead of waiting.
See [HTTP clients](./http-clients.md) for production client construction, retries, timeouts, and TLS.

```python
# Good
import json

import httpx
import pytest


@pytest.mark.unit
def test_create_invoice_sends_payload_and_records_backoff() -> None:
    attempts = 0
    delays: list[float] = []

    def handler(request: httpx.Request) -> httpx.Response:
        nonlocal attempts
        attempts += 1
        payload = json.loads(request.content)
        assert payload == {"customer_id": "cust-123", "amount_cents": 2_500}
        response_body = {"id": "inv-123", "status": "created"}
        return httpx.Response(503 if attempts == 1 else 201, json=response_body)

    client = InvoiceClient(
        base_url="https://example.invalid",
        transport=httpx.MockTransport(handler),
        sleep=delays.append,
    )

    invoice = client.create_invoice(customer_id="cust-123", amount_cents=2_500)

    assert invoice.id == "inv-123"
    assert delays == [0.5]
```

```python
# Bad
@pytest.mark.unit
def test_get_invoice_uses_real_network() -> None:
    client = InvoiceClient(base_url="https://api.example.com")

    assert client.get_invoice("inv-123").id == "inv-123"
```

The bad test depends on DNS, network, credentials, service state, and time.
That belongs in an integration test, not a unit test.

## Time, Randomness, and the Filesystem

Freeze or inject a clock rather than sleeping.
Seed randomness when random values are part of the behavior.
Always use `tmp_path` or `tmp_path_factory` for files created by tests.
Never write to the repository, the user's home directory, or a shared temporary path.

```python
# Good
from datetime import UTC, datetime, timedelta
from pathlib import Path
from random import Random

import pytest


@pytest.mark.unit
def test_deterministic_boundaries(tmp_path: Path) -> None:
    cache = TokenCache(clock=lambda: datetime(2026, 1, 1, tzinfo=UTC))
    cache.store("token-123", ttl=timedelta(minutes=5))
    output_path = tmp_path / "invoice.json"

    export_invoice(Invoice(id="inv-123"), output_path, rng=Random(42))

    assert cache.current_token() == "token-123"
    assert output_path.read_text(encoding="utf-8") == '{"id": "inv-123"}\n'
```

Sleeping makes tests slow and flaky; inject the clock and move time forward explicitly.

## Coverage

Target at least 95% branch coverage.
Enable branch coverage in pytest configuration.
If a project falls short, explain the shortfall in the pull request instead of silently accepting it.
Coverage is not evidence of correctness.
A reviewer must read the test bodies and confirm the assertions prove behavior; the percentage only shows what code executed.

Do not chase coverage by asserting implementation details.
Write tests that make the public behavior safer to change.

## Doctests

Collect and run doctests in module and function docstrings so examples cannot drift.
This requires `testpaths` to include `src/` and the root `conftest.py` hook from [markers and pytest policy](#markers-and-pytest-policy) that marks doctests `unit`.
Without that hook, the default `-m unit` run deselects every doctest.
This reference owns running doctests; [commenting standards](./commenting-standards.md) owns docstring format.

```python
def cents_to_display(cents: int) -> str:
    """Return a display amount.

    >>> cents_to_display(1234)
    '$12.34'
    """
    return f"${cents / 100:.2f}"
```

Keep doctests small and stable.
Use normal pytest tests for complex behavior, IO, network boundaries, or examples that need fixtures.

## Optional Dependency Tests

For every optional dependency path, verify both states.
Importing the optional module without its dependency must raise an `ImportError` naming the exact extra.
Importing it with the extra installed must succeed.
A broken transitive `ModuleNotFoundError` must not be rewritten as a missing-extra message.

```python
# src/acme_payments/excel.py
import importlib

try:
    openpyxl = importlib.import_module("openpyxl")
except ModuleNotFoundError as exc:
    if exc.name == "openpyxl":
        raise ImportError("Install acme-payments[excel] to use acme_payments.excel.") from exc
    raise
```

```python
# tests/test_excel_import.py
import importlib
import sys
from types import ModuleType

import pytest


@pytest.mark.unit
def test_excel_module_names_missing_extra(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setitem(sys.modules, "openpyxl", None)
    monkeypatch.delitem(sys.modules, "acme_payments.excel", raising=False)

    with pytest.raises(ImportError, match=r"acme-payments\[excel\]"):
        importlib.import_module("acme_payments.excel")


@pytest.mark.unit
def test_excel_module_imports_when_extra_is_installed(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setitem(sys.modules, "openpyxl", ModuleType("openpyxl"))
    monkeypatch.delitem(sys.modules, "acme_payments.excel", raising=False)

    assert importlib.import_module("acme_payments.excel").openpyxl is not None


@pytest.mark.unit
def test_excel_module_preserves_broken_transitive_import(monkeypatch: pytest.MonkeyPatch) -> None:
    real_import_module = importlib.import_module

    def import_module(name: str, package: str | None = None) -> ModuleType:
        if name == "openpyxl":
            raise ModuleNotFoundError("No module named 'jdcal'", name="jdcal")
        return real_import_module(name, package)

    monkeypatch.setattr(importlib, "import_module", import_module)
    monkeypatch.delitem(sys.modules, "acme_payments.excel", raising=False)

    with pytest.raises(ModuleNotFoundError, match="jdcal") as exc_info:
        importlib.import_module("acme_payments.excel")

    assert exc_info.value.name == "jdcal"
```

`sys.modules[dep] = None` simulates a missing top-level optional dependency.
`monkeypatch.delitem(sys.modules, module, raising=False)` forces a fresh import and lets pytest restore state after the test.
Do not inspect wheels or distribution artifacts here; package installation smoke tests are owned by [project layout and packaging](./project-layout-and-packaging.md).
