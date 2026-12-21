# Commenting Standards

Use this reference when writing or reviewing Python docstrings, comments, doctests, package-level documentation, and in-repo documentation for libraries, SDK packages, data code, and automation.
This file owns documentation style; tool wiring belongs in [tooling](./tooling.md), exception contracts belong in [errors and exceptions](./errors-and-exceptions.md), and doctest collection belongs in [testing conventions](./testing-conventions.md).

The governing principle is simple: a docstring explains behavior a reader cannot infer from the name and the annotations.
Restating the signature in prose is noise.
Annotations carry the types, so the docstring carries the semantics.

## Contents

- Google docstring convention
- Do not restate annotations
- What each section must contain
- Module docstrings as the package front door
- Doctests
- Comments, TODO, and FIXME
- Formatting rules
- What must be documented
- In-repo documentation and keeping it honest

## Google Docstring Convention

Use Google-style docstrings for all Python code.
Ruff enforces the `D` rule family with `convention = "google"` in `pyproject.toml`; see [tooling](./tooling.md) for the shared configuration.

Use this canonical section order:

```python
from collections.abc import Iterator
from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Order:
    id: str
    total_cents: int


class OrderServiceError(Exception):
    """Order service request failed."""


def stream_orders(customer_id: str, *, page_size: int = 100) -> Iterator[Order]:
    """Stream active orders for one customer.

    Fetches pages lazily so callers can stop early without loading the full order history.

    Args:
        customer_id: Customer identifier issued by the ordering system.
        page_size: Maximum number of orders to request per service call.

    Yields:
        Orders in newest-first order.

    Raises:
        OrderServiceError: The order service rejects the request or cannot be reached.

    Examples:
        >>> orders = [Order(id="ord_1", total_cents=1200)]
        >>> [order.id for order in orders]
        ['ord_1']

    """
    yield from ()
```

Use only the sections that add information.
Do not add empty `Args:`, `Returns:`, `Raises:`, `Yields:`, or `Examples:` sections.

| Section | Use When |
| --- | --- |
| Summary line | Always for public modules, classes, functions, and methods. |
| Extended description | Behavior, invariants, side effects, or context do not fit in one sentence. |
| `Args:` | Arguments have meaning, units, constraints, defaults, or interactions that are not obvious. |
| `Returns:` | The returned value has semantics the annotation cannot express. |
| `Raises:` | The caller is expected to handle the exception. |
| `Yields:` | The function is a generator. |
| `Examples:` | A deterministic example clarifies correct use or prevents drift. |

Format docstrings consistently:

- Write the one-line summary in imperative mood and end it with a period.
- Keep a one-line docstring on one line.
- Put a blank line before the closing quotes of a multi-line docstring.
- Start the extended description after one blank line.
- Reference parameters by exact name.
- Use backticks for code identifiers in prose outside Python docstrings.

```python
# Good
def normalize_currency(code: str) -> str:
    """Normalize a currency code for service requests."""
```

```python
# Bad
def normalize_currency(code: str) -> str:
    """
    Normalize a currency code for service requests.
    """
```

The bad version turns a one-line docstring into a three-line block for no added information.

```python
# Good
def load_catalog(path: Path) -> Catalog:
    """Load a product catalog from a local JSON file.

    The file must contain one object per product keyed by stable SKU.

    Args:
        path: Existing JSON file encoded as UTF-8.

    Raises:
        FileNotFoundError: `path` does not exist.
        CatalogFormatError: The file exists but does not match the catalog schema.

    """
```

```python
# Bad
def load_catalog(path: Path) -> Catalog:
    """Load catalog.

    Args:
        path: Path.
    """
```

The bad version makes the caller read the implementation to learn what the path must contain.

## Do Not Restate Annotations

The highest-value docstring rule is to stop restating annotations.
Types in `Args:` entries are redundant when the signature is annotated.

```python
# Bad
def archive_report(path: Path, report_id: str) -> ArchiveRecord:
    """Archive a report.

    Args:
        path (str): The path as a string.
        report_id (str): The report ID as a string.

    Returns:
        ArchiveRecord: The archive record.

    """
```

```python
# Good
def archive_report(path: Path, report_id: str) -> ArchiveRecord:
    """Archive a generated report and return its manifest entry.

    Args:
        path: Existing report file to move into the configured archive directory.
        report_id: Stable identifier used as the archive key and duplicate-detection value.

    Returns:
        Manifest entry written after the file is moved.

    Raises:
        FileNotFoundError: `path` does not exist.
        DuplicateReportError: `report_id` already exists in the archive manifest.

    """
```

The good version tells the caller what `path` must point at, what happens when it does not exist, and what the function does to it.
It does not waste space saying that `path` is a `Path` or `report_id` is a `str`.

## What Each Section Must Contain

Write each section for the caller's decision-making needs.
If the caller cannot change behavior after reading a section, the section probably repeats the code.

| Section | Requirement |
| --- | --- |
| `Args:` | Document only arguments whose meaning, units, constraints, accepted formats, defaults, or interactions are non-obvious. |
| `Returns:` | Explain what the value means, what ordering or freshness it has, and whether it is a snapshot, handle, or live view. |
| `Raises:` | Document every exception a caller is expected to handle. |
| `Yields:` | Explain each yielded value, ordering, batching behavior, and when iteration stops. |
| `Examples:` | Prefer deterministic offline examples that can run as doctests. |

An undocumented raised exception the caller must handle is a defect.
If callers should branch on an exception, put it in `Raises:` and design the exception according to [errors and exceptions](./errors-and-exceptions.md).

```python
# Good
def parse_invoice_total(raw: Mapping[str, object]) -> Money:
    """Parse the total amount from an invoice payload.

    Args:
        raw: Invoice payload containing `total.amount` in cents and `total.currency` as an ISO 4217 code.

    Returns:
        Amount due on the invoice, normalized to the invoice currency.

    Raises:
        InvoiceFormatError: The payload is missing the total fields or uses an unsupported currency.

    """
```

```python
# Bad
def parse_invoice_total(raw: Mapping[str, object]) -> Money:
    """Parse the total amount from an invoice payload.

    Args:
        raw: Mapping.

    Returns:
        Money.

    """
```

The bad docstring hides the payload shape and omits the exception the caller must handle.

Skip `Args:` when the parameter name and annotation already carry the meaning, such as `def is_success(status_code: int) -> bool`.
Document side effects and persistence when they are part of the contract.

## Module Docstrings as the Package Front Door

The package docstring in `__init__.py` is the Python equivalent of Go's `doc.go`.
`help()`, `pydoc`, IDE hovers, and documentation generators all render the `__init__.py` docstring, so every package published to an index starts with one.
A package deployed only inside its own runtime, such as a container image or serverless runtime, does not need the full template; see [deployed and published packages](./project-layout-and-packaging.md#deployed-and-published-packages).

Use reStructuredText headings inside package docstrings.
A heading is a title underlined with `-`.

The required structure is:

1. One-sentence summary and a short scope paragraph.
2. **Installation** with the exact install command.
3. **Authentication** when credentials are needed.
4. **Basic Usage** showing construction and one complete call.
5. **Core Operations** listing every public operation with a realistic call.
6. **Errors** showing which exceptions to expect.

Use this template for a published package:

```python
"""Manage Acme inventory records from Python.

The :mod:`acme_inventory` package provides a typed client for reading inventory levels, reserving stock, and releasing reservations.
The models in this package were checked against Inventory API version 2026-09-15.

Installation
------------

Install the package into an existing project with uv:

::

    uv add acme-inventory

Authentication
--------------

Create an API token in the Acme developer portal and provide it through application configuration.
Do not hard-code tokens in source files.

Basic Usage
-----------

::

    from acme_inventory import InventoryClient

    client = InventoryClient(base_url="https://api.example.com", token="example-token")
    level = client.get_stock_level("SKU-1000")
    print(level.available)
    # output: 42

Core Operations
---------------

Read stock for one SKU:

::

    level = client.get_stock_level("SKU-1000")

Reserve units for an order:

::

    reservation = client.reserve_stock(sku="SKU-1000", quantity=2, order_id="ORDER-123")

Release a reservation:

::

    client.release_reservation(reservation.id)

Errors
------

Catch :class:`InventoryAuthError` when credentials are missing or rejected.
Catch :class:`InventoryNotFoundError` when an SKU or reservation does not exist.
Catch :class:`InventoryServiceError` when the remote service returns an application-level failure.

"""

from acme_inventory._client import InventoryClient
from acme_inventory._errors import InventoryAuthError, InventoryError, InventoryNotFoundError, InventoryServiceError

__all__ = [
    "InventoryAuthError",
    "InventoryClient",
    "InventoryError",
    "InventoryNotFoundError",
    "InventoryServiceError",
]
```

The template uses a public example endpoint, a fake token, and illustrative output.
Replace the package name, operations, and exceptions with the real public API.

## Doctests

Write deterministic, offline examples as `>>>` doctests so the test run executes them and they cannot drift from the code.
See [testing conventions](./testing-conventions.md) for doctest collection and pytest wiring.

```python
# Good
import re


def slugify_label(label: str) -> str:
    """Return a lowercase slug for a display label.

    Examples:
        >>> slugify_label("North America Sales")
        'north-america-sales'
        >>> slugify_label("  SKU_1000  ")
        'sku-1000'

    """
    slug = re.sub(r"[^a-z0-9]+", "-", label.strip().lower())
    return slug.strip("-")
```

Examples that need a live service, ambient credentials, mutable time, or private data are not doctests.
Write them as `::` literal blocks with realistic values instead, because they cannot be executed reliably.

```python
# Good
"""Client for the Acme inventory service.

Example live-service call::

    client = InventoryClient(base_url="https://api.example.com", token="example-token")
    reservation = client.reserve_stock(sku="SKU-1000", quantity=2, order_id="ORDER-123")
    print(reservation.id)
    # output: resv_123456

"""
```

Every example containing `print` must show representative output immediately after the call or loop.
Use an output line in doctests or a `# output:` comment in literal blocks.
Other calls should show representative output when it clarifies the result.

```python
# Good
def format_cents(cents: int) -> str:
    """Format cents as a dollar amount.

    Examples:
        >>> print(format_cents(1250))
        $12.50

    """
    return f"${cents / 100:.2f}"
```

```python
# Bad
def format_cents(cents: int) -> str:
    """Format cents as a dollar amount.

    Examples:
        >>> print(format_cents(1250))

    """
```

Live-service output is illustrative.
It must never imply that private or environment-specific data is guaranteed, and it must never contain real credentials or internal endpoints.

```python
# Bad
"""Example::

    client = InventoryClient(base_url="https://inventory.internal.example", token="real-token-value")
    print(client.get_stock_level("REAL-SKU").available)
    # output: 731

"""
```

The bad example exposes an internal-looking endpoint and implies a real environment-specific stock count.

## Comments

Comment why, not what.
The code says what it does.

Legitimate reasons to comment:

- A non-obvious constraint.
- A workaround with a link to the issue.
- A deliberate deviation from an obvious approach.
- A subtle performance or correctness consideration.

Illegitimate comments:

- Narrating the next line.
- Section-divider banners.
- Commented-out code.

Ruff's `ERA` rules flag commented-out code.
Delete it; version control remembers.

```python
# Good
def choose_batch_size(total_rows: int) -> int:
    # Keep batches below the warehouse statement-size limit documented in ACME-1842.
    return min(total_rows, 5_000)
```

```python
# Bad
def choose_batch_size(total_rows: int) -> int:
    # Return the minimum of total rows and 5000.
    return min(total_rows, 5_000)
```

```python
# Good
def sync_customers(customers: Iterable[Customer]) -> None:
    # Sort before writing so repeated runs produce byte-identical snapshots.
    for customer in sorted(customers, key=lambda item: item.id):
        write_customer(customer)
```

```python
# Bad
def sync_customers(customers: Iterable[Customer]) -> None:
    # ---- customer sync ----
    for customer in sorted(customers, key=lambda item: item.id):
        # write customer
        write_customer(customer)
        # print(customer)
```

The bad version combines a section banner, a narration comment, and commented-out code.

## TODO and FIXME

Use one consistent format for deferred work:

```python
# TODO(ACME-1234, @data-platform): Remove the CSV compatibility path after all partners send JSON.
# FIXME(ACME-2455, @inventory): Reject negative reservations before calling the service.
```

Include an owner or a ticket reference, and prefer both when the work is not trivial.
An unattributed TODO is permanent.

```python
# Good
def parse_partner_row(row: Mapping[str, str]) -> PartnerRecord:
    # TODO(ACME-3100, @partner-integrations): Drop `legacy_id` after Partner A completes migration.
    return PartnerRecord(id=row.get("id") or row["legacy_id"])
```

```python
# Bad
def parse_partner_row(row: Mapping[str, str]) -> PartnerRecord:
    # TODO: clean this up later
    return PartnerRecord(id=row.get("id") or row["legacy_id"])
```

Use `FIXME` only for known incorrect behavior that must be fixed.
Use `TODO` for planned improvements or removals.

## Formatting Rules

Do not hard-wrap a single sentence across lines to hit a fixed column width.
Keep each sentence on one line and start a new line only for a separate thought, sentence, or list item.

Follow these formatting rules in code comments, docstrings, README snippets, and reference documentation:

- No trailing whitespace.
- Use backticks for code identifiers in prose.
- Reference parameters by name.
- Prefer one sentence per line in Markdown prose.
- Start lists when the content is a list, not to avoid a long sentence.

````markdown
# Good
`path` must point at an existing UTF-8 JSON file.
`destination` is replaced atomically.
````

````markdown
# Bad
The path argument is a path and the destination argument is where the output
file goes.
````

The bad Markdown hard-wraps one sentence and uses vague parameter prose instead of the parameter names.

## What Must Be Documented

| Element | Requirement |
| --- | --- |
| Published package `__init__.py` | Full module docstring with summary, scope, installation, authentication when needed, basic usage, core operations, and errors. |
| Public module | Module docstring that explains the module's responsibility and any important external API version or data contract. |
| Public class | Docstring explaining the role, lifecycle, invariants, and non-obvious constructor behavior. |
| Public method/function | Docstring explaining semantics, non-obvious arguments, return meaning, expected exceptions, side effects, and examples when helpful. |
| Private helper | Brief docstring or comment only when the behavior is non-obvious. |
| Dunder methods | Usually no docstring needed because the protocol supplies the meaning. |
| Test function | Name states the scenario; add a docstring only when setup is subtle or the test protects a non-obvious regression. |
| Script | Module docstring describing usage, inputs, outputs, and safety constraints. |

Ruff's `D` rules flag missing docstrings in public code.
Do not silence them by adding empty or signature-restating docstrings.

```python
# Good
class Reservation:
    """Represent a stock hold that expires unless confirmed."""

    def is_expired(self, now: datetime) -> bool:
        """Return whether the reservation has passed its expiry instant."""
```

```python
# Bad
class Reservation:
    """Reservation."""

    def is_expired(self, now: datetime) -> bool:
        """Return bool."""
```

Private helpers need documentation only when names and local context are not enough:

```python
# Good
def _partition_for_snapshot(snapshot_id: str) -> str:
    # Use the first two hash bytes so large tenants do not overload one filesystem directory.
    return hashlib.sha256(snapshot_id.encode()).hexdigest()[:4]
```

```python
# Good
def _is_blank(value: str | None) -> bool:
    return value is None or value.strip() == ""
```

The second helper is obvious enough without a docstring.

## In-Repo Documentation

README files, architecture notes, and package docs should explain how a consumer succeeds without reading source.
Keep in-repo documentation close to the code it describes, and update it in the same change as the behavior.

````markdown
# Good
Reserve stock with an idempotency key so retries do not create duplicate holds:

```python
reservation = client.reserve_stock(sku="SKU-1000", quantity=2, order_id="ORDER-123")
```
````

````markdown
# Bad
This package has inventory functions.
````

Use examples with realistic values, but never use real credentials, private endpoints, or data copied from production.
When a README shows live-service output, make the illustrative nature explicit.

## Keeping Documentation Honest

Update the docstring in the same change as the behavior.
A docstring that contradicts the code is worse than none because callers will trust it.

Record in a module docstring which external API version the models were checked against so drift is detectable.
This matters for generated models, hand-maintained request payloads, and clients that mirror a remote schema.

```python
# Good
"""Models for the Acme Inventory API.

These models were checked against Inventory API version 2026-09-15.
"""
```

```python
# Bad
"""Models for inventory."""
```

Update `CHANGELOG.md` for user-visible behavior changes.
Update the README when installation, authentication, basic usage, public operations, or error handling changes.
Update examples when function names, parameter names, return semantics, exception types, or authentication flow changes.

Review documentation during code review with the same seriousness as tests:

| Change | Documentation Check |
| --- | --- |
| New public function | Does the docstring explain semantics beyond annotations? |
| New exception branch | Is the exception in `Raises:` when callers should handle it? |
| New published package | Does `__init__.py` have the full front-door docstring? |
| New external API version | Is the checked version recorded in the module docstring? |
| New live-service example | Is it a literal block with fake credentials and illustrative output? |
| Changed installation or usage | Are the README and package docstring updated? |
