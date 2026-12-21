# Typing

Use this reference when adding, reviewing, or changing Python annotations, structural types, payload models, generic APIs, or type-checker suppressions.
Static typing is part of the public compatibility surface: every public function, method, class attribute, and return value is annotated, and changing an exported annotation is a semantic-versioning decision.

See [modern Python](./modern-python.md) for language-feature history and baseline syntax idioms instead of repeating version tables here.

## Contents

- Public annotation contract
- Annotation rules
- Avoiding `Any`
- Choosing a data-shape construct
- Protocol vs ABC vs concrete class
- TypedDict detail
- Generics in practice
- Narrowing unknown values
- Runtime introspection constraint
- PEP 561 and `py.typed`
- Strict-mode discipline
- Deprecating a typed API

## Public Annotation Contract

Annotate the surface a caller can see.
That includes public module functions, public classes, public methods, public attributes, constructor parameters, context-manager returns, properties, and overloads.

```python
from dataclasses import dataclass
from typing import Self


@dataclass(frozen=True, slots=True, kw_only=True)
class Artifact:
    repository: str
    path: str
    checksum: str | None = None

    def with_checksum(self, checksum: str) -> Self:
        return Artifact(repository=self.repository, path=self.path, checksum=checksum)


def artifact_url(base_url: str, artifact: Artifact) -> str:
    return f"{base_url.rstrip('/')}/{artifact.repository}/{artifact.path}"
```

Do not treat annotations as comments.
Callers, type checkers, IDEs, FastAPI, pydantic, documentation generators, and compatibility reviewers consume them.

Prefer keyword-only parameters for growing option sets when positional calls would become ambiguous.
Marking options keyword-only with `*` keeps call sites readable and lets you add or reorder options later without breaking callers.

```python
# Good
def fetch(url: str, *, timeout: float = 10.0, retries: int = 3, verify: bool = True) -> bytes: ...


# Bad - positional call sites become unreadable and the order is frozen forever
def fetch(url: str, timeout: float = 10.0, retries: int = 3, verify: bool = True) -> bytes: ...
```

## Annotation Rules

Use precise built-in generics.
Write `list[str]`, `dict[str, int]`, `tuple[str, int]`, and `set[str]`, not `typing.List`, `typing.Dict`, or unparameterized containers.

```python
# Good
def group_counts(names: list[str]) -> dict[str, int]:
    return {name: names.count(name) for name in set(names)}


# Bad
def group_counts(names: list) -> dict:
    return {name: names.count(name) for name in set(names)}
```

Use `X | None` when `None` is a valid value.
Do not use `Optional[X]` in new code.

```python
# Good
def find_owner(path: str) -> str | None:
    ...


# Bad
from typing import Optional


def find_owner(path: str) -> Optional[str]:
    ...
```

Annotate local variables only when inference is impossible, too broad, or misleading.
Do not restate obvious inference.

```python
# Good: the empty literal needs an element type.
owners_by_repo: dict[str, list[str]] = {}

# Good: the annotation intentionally widens the concrete type.
payload: object = load_json_bytes(raw_body)

# Bad: the checker already knows this is str.
name: str = request["name"]
```

Annotate methods that return `self` with `typing.Self`.
This preserves subclass-aware return types for fluent APIs, context managers, and alternative constructors.

```python
from typing import Self


class QueryBuilder:
    def where(self, expression: str) -> Self:
        self._filters.append(expression)
        return self

    def __enter__(self) -> Self:
        return self
```

Prefer `collections.abc` protocols for abstract containers and callables.
Use `Sequence[str]` for read-only ordered inputs, `Mapping[str, str]` for read-only mappings, and `Callable[[str], int]` for simple callbacks.

## Avoiding `Any`

`Any` silently disables checking downstream.
A value typed as `Any` can be assigned to `str`, called as a function, indexed as a mapping, or passed anywhere without diagnostics.

`object` is safer than `Any`.
Every value is an `object`, but almost no operation is allowed until code proves the shape with `isinstance`, a parser, or a structural type.

Use this ladder before writing `Any`:

| Step | Choice | Rule |
| ---- | ------ | ---- |
| 1 | Narrow the type | Parse or validate unknown data into precise types at the boundary. |
| 2 | Use `object` | Accept unknown values as `object` and narrow with `isinstance`, `match`, or a predicate. |
| 3 | Model the shape | Use `TypedDict`, `Protocol`, a dataclass, or an enum when the code relies on named fields or behavior. |
| 4 | Use `Any` with a reason | Keep it local, add a comment explaining the dynamic contract, and do not export it casually. |

```python
from typing import Any


# Bad: Any disables checking for every caller of owner_name.
def owner_name(payload: Any) -> str:
    return payload["owner"]["name"].upper()
```

```python
import json
from typing import Any, TypedDict


class Owner(TypedDict):
    name: str


class RepositoryPayload(TypedDict):
    owner: Owner


def owner_name(payload: RepositoryPayload) -> str:
    return payload["owner"]["name"].upper()


def parse_repository_payload(value: object) -> RepositoryPayload:
    if not isinstance(value, dict):
        raise TypeError("repository payload must be an object")
    owner = value.get("owner")
    if not isinstance(owner, dict):
        raise TypeError("repository owner must be an object")
    name = owner.get("name")
    if not isinstance(name, str):
        raise TypeError("repository owner name must be a string")
    return {"owner": {"name": name}}


def decode_dynamic_json(raw: bytes) -> Any:
    # Any is limited to the JSON library boundary; parse_repository_payload narrows it immediately.
    return json.loads(raw)
```

When `Any` is unavoidable, confine it to an adapter function that immediately returns a precise type.
Do not let `Any` leak into public models, public method parameters, or public return values.

## Choosing a Data-Shape Construct

Pick the smallest construct that states the contract clearly.
Do not turn every dictionary into a class, and do not add a runtime validation dependency when static shape is enough.

| Construct | Use when | Avoid when |
| --------- | -------- | ---------- |
| `dataclass` | You need an internal value object with named attributes, defaults, equality, and stable construction. | The shape is wire-format JSON or callers expect mapping access. |
| `TypedDict` | You model wire-format dictionaries that code only reads or passes through, especially decoded JSON. | You need runtime validation, methods, invariants, or attribute access. |
| `NamedTuple` | You must preserve tuple behavior, unpacking, ordering, or compatibility with an existing tuple API. | A dataclass would be clearer and tuple compatibility is not required. |
| `Protocol` | Consumers need structural substitution for tests, plugins, transports, or multiple implementations. | There is only one concrete class and no consumer-side substitution point. |
| `Enum` / `StrEnum` | The domain has a closed set of values; use `StrEnum` when values cross a string-based wire boundary. | Values are open-ended, user-defined, or likely to expand without code changes. |
| Plain `dict` | The mapping is local, simple, homogeneous, and not part of a public contract. | The keys are a schema, the values are heterogeneous, or callers depend on field names. |
| `pydantic.BaseModel` | Untrusted external input needs runtime validation, coercion, and error reporting. | Static typing, a dataclass, or a `TypedDict` is enough; pydantic is a dependency and performance cost, not the default. |

Default to `@dataclass(frozen=True, slots=True, kw_only=True)` for internal immutable value objects with several fields.
Default to `TypedDict` for service responses the code reads as dictionaries.
Reach for pydantic only at an untrusted boundary where runtime validation is genuinely part of the requirement.

## Protocol vs ABC vs Concrete Class

Discover structural interfaces at the consuming boundary; do not create them speculatively.
This mirrors the Go rule: accept narrow interfaces where they buy testing or substitution, and return concrete implementations from constructors.

| Shape | Use when | Result |
| ----- | -------- | ------ |
| Concrete class | The code owns state or behavior and callers need the full API. | Constructors and factories return the concrete type. |
| `Protocol` | The consumer needs a narrow structural contract for tests or multiple implementations. | Functions accept the protocol as a parameter. |
| ABC | You own a nominal hierarchy with shared implementation, registration, or enforced inheritance. | Subclasses opt into the hierarchy deliberately. |

```python
import os
from typing import Protocol


class TokenProvider(Protocol):
    def get_token(self) -> str: ...


class EnvironmentTokenProvider:
    def __init__(self, variable: str) -> None:
        self._variable = variable

    def get_token(self) -> str:
        return os.environ[self._variable]


def new_environment_token_provider(variable: str) -> EnvironmentTokenProvider:
    return EnvironmentTokenProvider(variable)


def authorization_header(provider: TokenProvider) -> dict[str, str]:
    return {"Authorization": f"Bearer {provider.get_token()}"}
```

```python
from typing import Protocol


# Bad: the provider package exports an interface before a consumer needs it.
class TokenProvider(Protocol):
    def get_token(self) -> str: ...


class EnvironmentTokenProvider(TokenProvider):
    def get_token(self) -> str:
        ...


# Bad: callers lose access to concrete methods and constructor details.
def new_environment_token_provider() -> TokenProvider:
    return EnvironmentTokenProvider()
```

Use `@runtime_checkable` only when runtime `isinstance` checks are required.
It checks the presence of attributes, not method signatures or attribute types, and it can be slower than ordinary `isinstance`.

```python
from typing import Protocol, runtime_checkable


@runtime_checkable
class Closable(Protocol):
    def close(self) -> None: ...


def close_if_possible(value: object) -> None:
    if isinstance(value, Closable):
        value.close()
```

## TypedDict Detail

Use `TypedDict` for wire-format dictionaries, not for validated domain objects.
At runtime a `TypedDict` value is only a `dict`, so it does not validate incoming data.

For response models the code only reads, use `ReadOnly` from PEP 705 on fields that should not be mutated.
Use `total=False` when most response keys are optional, then mark guaranteed keys with `Required`.
Use `NotRequired` for optional keys in otherwise-total shapes.

Field names must match the wire format exactly.
Do not translate `displayName` to `display_name` inside the `TypedDict`; perform any translation in a separate domain object if you need one.

Model only the fields the code reads.
Over-modeling undocumented fields creates false compatibility promises and more drift during API upgrades.

Put public payload models in a public `models` module.
The module docstring records the service or file-format version that the shapes were checked against, so drift is detectable.

```python
"""Models for the Example API v2026-09 responses.

Shapes were checked against the v2026-09 OpenAPI document on 2026-10-01.
"""

from typing import NotRequired, ReadOnly, Required, TypedDict


class RepositoryResponse(TypedDict, total=False):
    id: Required[ReadOnly[str]]
    name: Required[ReadOnly[str]]
    defaultBranch: ReadOnly[str]
    archived: NotRequired[ReadOnly[bool]]


def default_branch(response: RepositoryResponse) -> str:
    return response.get("defaultBranch", "main")
```

```python
from typing import TypedDict


# Bad: field names do not match the wire format, mutability is unclear, and unused fields are modeled.
class RepositoryResponse(TypedDict):
    repository_id: str
    repository_name: str
    default_branch: str
    permissions: dict[str, str]
    links: dict[str, str]


def default_branch(response: RepositoryResponse) -> str:
    return response["default_branch"]
```

Use the functional `TypedDict` syntax only when wire keys are not valid Python identifiers, such as `content-type`, `in`, or `__schema`.

```python
from typing import ReadOnly, TypedDict


HeaderResponse = TypedDict(
    "HeaderResponse",
    {"content-type": ReadOnly[str], "etag": ReadOnly[str]},
    total=False,
)
```

Use pydantic after this point only when runtime validation and coercion are needed for untrusted input.
Keep static response models as `TypedDict` when the transport layer or parser already owns validation.

## Generics in Practice

Use the PEP 695 type-parameter syntax for new generic functions, classes, aliases, and protocols.
The syntax history belongs in [modern Python](./modern-python.md); this file owns how to use it responsibly.

```python
from collections.abc import Sequence


def first[T](items: Sequence[T]) -> T:
    return items[0]


type Page[T] = dict[str, list[T]]
```

A generic is justified when it preserves a relationship between inputs and outputs.
If the return type does not depend on the input type, a generic is usually decoration.

```python
from collections.abc import Sequence


# Good: the element type is preserved.
def only_one[T](items: Sequence[T]) -> T:
    if len(items) != 1:
        raise ValueError("expected exactly one item")
    return items[0]


# Bad: T does not buy the caller anything.
def parse_count[T](value: T) -> int:
    return int(value)
```

Use bounds when any subtype of an upper bound is acceptable and should be preserved.
Use constraints when the function supports exactly one of several listed families and must not mix them.

```python
from typing import Protocol


class SupportsSlug(Protocol):
    def slug(self) -> str: ...


def slug_for[T: SupportsSlug](value: T) -> str:
    return value.slug()


def concat_text[T: (str, bytes)](left: T, right: T) -> T:
    return left + right
```

Use generic protocols to express variance at the boundary.
A protocol that only returns `T` can be used covariantly by type checkers; a protocol that only accepts `T` can be used contravariantly.
Do not force a generic class when a simple non-generic protocol would express the need.

```python
from typing import Protocol


class Reader[T](Protocol):
    def read(self) -> T: ...


class Writer[T](Protocol):
    def write(self, value: T) -> None: ...
```

Avoid generic factories that hide concrete construction.
Constructors and factory functions return concrete types unless a real plugin boundary exists.

## Narrowing Unknown Values

Use `isinstance` for ordinary narrowing.
Narrow `X | None` with an early return guard so the happy path stays left-aligned; see the guard-clause style in [modern Python](./modern-python.md).

```python
# Good
def normalize_region(region: str | None) -> str:
    if region is None:
        return "us-east-1"
    return region.lower()


# Bad
def normalize_region(region: str | None) -> str:
    if region is not None:
        return region.lower()
    else:
        return "us-east-1"
```

Use `assert` to tell the type checker about an invariant that program logic already guarantees.
Do not use `assert` to validate untrusted input in library code because optimized execution can remove assertions; raise typed exceptions instead and see [errors and exceptions](./errors-and-exceptions.md).

```python
from typing import Protocol


class User(Protocol):
    email: str | None


# Good: a private invariant after controlled construction.
def primary_email(user: User) -> str:
    assert user.email is not None
    return user.email


# Bad: an API boundary validates attacker-controlled input with assert.
def parse_limit(value: object) -> int:
    assert isinstance(value, int)
    return value
```

Prefer `TypeIs` for user-defined predicates when the narrowed type is compatible with the input type and the predicate is correct for both true and false branches.
Use `TypeGuard` only when `TypeIs` cannot express the relationship, such as narrowing an invariant container from `list[object]` to `list[str]`.

```python
from typing import TypeGuard, TypeIs


def is_str_value(value: object) -> TypeIs[str]:
    return isinstance(value, str)


def is_str_list(value: list[object]) -> TypeGuard[list[str]]:
    return all(isinstance(item, str) for item in value)
```

Use `match` for tagged dictionaries, enums, and shape-dependent code when it makes all cases visible.
Keep validation explicit and raise on the default branch.

```python
from enum import StrEnum
from typing import assert_never


class Status(StrEnum):
    RUNNING = "running"
    SUCCEEDED = "succeeded"
    FAILED = "failed"


def render_status(status: Status) -> str:
    match status:
        case Status.RUNNING:
            return "running"
        case Status.SUCCEEDED:
            return "succeeded"
        case Status.FAILED:
            return "failed"
        case unreachable:
            assert_never(unreachable)
```

Do not narrow by checking only truthiness unless the distinction between empty and missing is irrelevant.
`if name:` drops both `None` and `""`, which may be different states.

## Runtime Introspection Constraint

Names used in public annotations must be importable at runtime.
Frameworks and consumers such as FastAPI, pydantic, documentation generators, and plugin systems call `typing.get_type_hints()`, which evaluates annotations and raises `NameError` for names that only exist under `if TYPE_CHECKING:`.

Do not hide annotation imports behind `if TYPE_CHECKING:` on public models and signatures.
Ruff's `TC` rule group is deliberately disabled for this convention.

```python
from typing import TYPE_CHECKING, get_type_hints

if TYPE_CHECKING:
    from .models import RepositoryResponse


# Bad: get_type_hints(fetch_repository) fails at runtime.
def fetch_repository(name: str) -> RepositoryResponse:
    ...


get_type_hints(fetch_repository)
```

```python
from typing import get_type_hints

from .models import RepositoryResponse


# Good: public annotation names are importable at runtime.
def fetch_repository(name: str) -> RepositoryResponse:
    ...


get_type_hints(fetch_repository)
```

`TYPE_CHECKING` remains legitimate for genuinely circular imports in private internals.
Keep those annotations off the public surface, or restructure the modules so public models live in an import-safe place.

```python
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from ._worker import Worker


class _WorkItem:
    def bind(self, worker: "Worker") -> None:
        self._worker_id = worker.id
```

## PEP 561 and `py.typed`

A distributed package must ship a `py.typed` marker or consumers get no inline types from the package.
For namespace packages, place `py.typed` in each concrete package, not in the namespace directory; see [project layout and packaging](./project-layout-and-packaging.md).

Verify wheel contents when adding or moving packages.
The source tree can look typed while the published artifact silently omits the marker.

## Strict-Mode Discipline

Use pyright strict mode over `src/`.
Use pyright standard mode over `tests/` and `scripts/`, which still means fixtures, helpers, and script entry points need annotations.

Resolve findings instead of suppressing them.
If a suppression is unavoidable, use the narrowest pyright rule name and a reason comment.
Never use a blanket `# type: ignore`.

```python
# Good: narrow suppression with a reason.
value = dynamic_plugin.load()  # pyright: ignore[reportUnknownMemberType] - plugin API is runtime-discovered.


# Bad: blanket suppression hides unrelated future errors.
value = dynamic_plugin.load()  # type: ignore
```

Do not downgrade public annotations to satisfy a test fixture.
Fix the fixture, add a small fake, or introduce the consuming `Protocol` that the production function actually needs.

Keep configuration in the standard tooling files and follow [tooling](./tooling.md) for pyright and Ruff settings.

## Deprecating a Typed API

Deprecation changes the compatibility surface.
Use `@warnings.deprecated` from PEP 702 so type checkers flag callers and runtime users can receive a warning.

```python
from warnings import deprecated


@deprecated("Use fetch_repository instead; get_repository will be removed in 3.0.")
def get_repository(name: str) -> RepositoryResponse:
    return fetch_repository(name)
```

Keep the old annotation accurate for the whole deprecation window.
Changing a deprecated function's parameter or return annotation can still break callers before removal, so treat it as semver-relevant.
