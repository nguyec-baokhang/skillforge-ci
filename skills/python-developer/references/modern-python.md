# Modern Python

Use this reference when choosing current Python language features, updating legacy idioms, or reviewing migrations to the Python 3.14+ baseline.
Python 3.14 is the minimum supported version; production code may use Python 3.14 or newer syntax and standard-library APIs, and raising that minimum again is a breaking change for a library.

## Contents

- Version policy
- Current idioms
- Deferred annotations
- Native generics
- Pattern matching
- Template strings
- Structural standard-library conveniences
- Free-threading and multiple interpreters awareness
- Avoid in new code
- Control flow in finally

## Version Policy

Pin the language floor in every place that controls parsing, dependency compatibility, lint rewrites, and type checking.
See [project layout and packaging](./project-layout-and-packaging.md) for `.python-version` and `project.requires-python`, and see [tooling](./tooling.md) for Ruff and pyright ownership.

| Python | Status | Policy |
| ------ | ------ | ------ |
| 3.15 | Prerelease, scheduled 2026-10-01 | Do not set the floor to 3.15 until the project intentionally accepts a breaking compatibility change. |
| 3.14 | Stable bugfix release, first released 2025-10-07, EOL 2030-10 | Use as the project floor and default development interpreter. |
| 3.13 | Bugfix | Treat as older than the supported floor for this skill. |
| 3.12 through 3.10 | Security-only | Do not preserve compatibility shims for new code. |
| 3.9 and older | End-of-life | Remove compatibility workarounds when touched. |

`.python-version`, `project.requires-python`, `tool.ruff.target-version`, and `tool.pyright.pythonVersion` must all describe the same Python floor.
If they disagree, fix the configuration before relying on syntax, lint, or type-checker behavior.

## Current Idioms

Prefer the current idiom directly.
Do not write compatibility forms for unsupported Python versions.

| Idiom | Standard | Use |
| ----- | -------- | --- |
| Deferred annotations | PEP 649 / 749 | Omit `from __future__ import annotations`; forward references work unquoted and annotations evaluate lazily when accessed. |
| `type Alias = ...`, `def f[T](...)`, `class C[T]` | PEP 695 | Replace `typing.TypeAlias`, module-level `TypeVar`, and `class C(Generic[T])` boilerplate. |
| Type parameter defaults | PEP 696 | Give generic classes, aliases, and functions useful defaults such as `class Page[T = dict[str, object]]`. |
| `**kwargs: Unpack[Options]` | PEP 692 | Type forwarded keyword arguments with a `TypedDict` instead of loose `dict[str, object]`. |
| `@override` | PEP 698 | Mark intentional overrides so refactors fail when the base method changes. |
| `ReadOnly[...]` in `TypedDict` | PEP 705 | Mark response fields or config keys that callers may read but must not mutate. |
| `@warnings.deprecated` | PEP 702 | Deprecate public APIs in a way type checkers and runtime warnings can both understand. |
| `except A, B:` | PEP 758 | Catch multiple exception types without parentheses when not using `as`; use parentheses for `except (A, B) as error` because `as` still requires them. |
| `typing.Self` | PEP 673 | Type fluent methods, alternative constructors, and `__enter__` return values without repeating the class name. |
| Isolated interpreters | PEP 734 | Use `concurrent.interpreters` or `InterpreterPoolExecutor` only after measuring a CPU-bound need and accepting isolation limits. |
| Template strings | PEP 750 | Use `t"..."` when another processor must escape interpolations for SQL, shell, HTML, or another language. |
| Free-threading awareness | PEP 703 | Protect shared mutable state explicitly; do not rely on the GIL as an application-level lock. |
| No control flow in `finally` | PEP 765 | Treat `return`, `break`, and `continue` inside `finally` as a bug to rewrite, not a warning to suppress. |
| `compression.zstd` and `compression.*` imports | PEP 784 | Prefer the new `compression` namespace and use stdlib Zstandard before adding third-party compression packages. |

Deferred annotations remove most historical reasons for quoted annotations and `TYPE_CHECKING` import games.
They do not remove the need for runtime names when a framework or library evaluates annotations.

Native generic syntax keeps type parameters local to the class, alias, or function that owns them.
This makes reviews easier because the bound, constraints, and default are visible at the declaration site.

Typed `**kwargs`, `ReadOnly`, `Self`, and `@override` are type-system idioms, but they influence runtime API design.
Use them to document stable call shapes and inheritance contracts, then keep deeper typing rules in [typing](./typing.md).

`@warnings.deprecated` is the standard way to deprecate importable Python APIs.
Use it with ordinary release notes and removal policy; do not rely on comments or docstrings alone.

PEP 758 is a syntax simplification, not an error-handling strategy.
Use it when it improves readability, and keep exception design guidance in [errors and exceptions](./errors-and-exceptions.md).

PEP 734 and PEP 703 are runtime facts every reviewer should know.
They are not a reason to add concurrency abstractions without measurement; route implementation choices to [async and concurrency](./async-and-concurrency.md).

## Deferred Annotations

Python 3.14 evaluates annotations lazily by default.
Do not add `from __future__ import annotations`; in Python 3.14 it opts out of the new deferred semantics and stores annotations as strings.

Forward references no longer need quotes:

```python
# Good
class Node:
    def __init__(self, parent: Node | None = None) -> None:
        self.parent = parent
```

```python
# Bad
from __future__ import annotations


class Node:
    def __init__(self, parent: "Node | None" = None) -> None:
        self.parent = parent
```

Use `annotationlib.get_annotations()` when you are writing annotation-introspection code and need to control how unresolved names behave:

```python
from annotationlib import Format, get_annotations


def load(record: UserRecord) -> None:
    ...


class UserRecord:
    ...


values = get_annotations(load, format=Format.VALUE)
safe_view = get_annotations(load, format=Format.FORWARDREF)
display = get_annotations(load, format=Format.STRING)
```

`Format.VALUE` evaluates annotations to runtime values and can raise `NameError` for missing names.
`Format.FORWARDREF` returns real values where possible and `ForwardRef` proxies for unresolved names.
`Format.STRING` returns readable strings for documentation or display tools.

Names used in annotations must still exist at runtime when a consumer calls `typing.get_type_hints()` or otherwise requests evaluated values.
Do not hide annotation-only imports under `if TYPE_CHECKING:` when public models, decorators, serializers, dependency-injection tools, or documentation tools inspect those annotations at runtime.

Keep this section focused on the language change.
Detailed rules for `Protocol`, `TypedDict`, `py.typed`, strict mode, and annotation design belong in [typing](./typing.md).

## Native Generics

Use PEP 695 syntax for new generic aliases, functions, and classes.
It replaces `typing.TypeAlias`, module-level `TypeVar`, and explicit `Generic[...]` bases for most code.

```python
# Good
type JSONScalar = str | int | float | bool | None
type JSONValue = JSONScalar | list[JSONValue] | dict[str, JSONValue]


def first[T](items: list[T]) -> T:
    return items[0]


class Cache[K: str, V = bytes]:
    def __init__(self) -> None:
        self._values: dict[K, V] = {}

    def get(self, key: K) -> V | None:
        return self._values.get(key)
```

```python
# Bad
from typing import Generic, TypeAlias, TypeVar

JSONScalar: TypeAlias = str | int | float | bool | None
JSONValue: TypeAlias = JSONScalar | list["JSONValue"] | dict[str, "JSONValue"]

T = TypeVar("T")
K = TypeVar("K", bound=str)
V = TypeVar("V", default=bytes)


def first(items: list[T]) -> T:
    return items[0]


class Cache(Generic[K, V]):
    ...
```

Put bounds and constraints inline:

```python
# Good
def normalize_path[P: str | bytes](path: P) -> P:
    return path.strip()


def join_text[T: (str, bytes)](left: T, right: T) -> T:
    return left + right
```

Use a bound when the implementation needs a shared interface or base class.
Use constraints when the function accepts one of a closed set of exact families and must return the same family.

Prefer `typing.Self` when the type parameter would only mean "this class":

```python
from typing import Self


class Query:
    def where(self, expression: str) -> Self:
        self._expressions.append(expression)
        return self
```

## Pattern Matching

Use `match` when the shape of the data determines the branch.
It beats an `if`/`elif` chain when you are unpacking tagged dictionaries, dataclasses, tuples, or enum-backed states.

```python
# Good
def describe(event: dict[str, object]) -> str:
    match event:
        case {"type": "created", "id": int(record_id)}:
            return f"created {record_id}"
        case {"type": "deleted", "id": int(record_id), "soft": True}:
            return f"soft-deleted {record_id}"
        case {"type": "deleted", "id": int(record_id)}:
            return f"deleted {record_id}"
        case _:
            raise ValueError(f"unknown event: {event!r}")
```

Use `if`/`elif` when the conditions are simple booleans, ordered thresholds, or side-effecting checks.
Pattern matching should make the data shape clearer; it should not hide ordinary control flow.

```python
# Good
def handle_response(response: Response) -> None:
    if response.status_code >= 500:
        retry()
    elif response.status_code == 404:
        return
    else:
        response.raise_for_status()
```

Bare names in patterns capture values; they do not compare with constants.
Use a dotted name or a guard when you mean "equals this existing value."

```python
from enum import StrEnum


class State(StrEnum):
    READY = "ready"


def is_ready(state: State) -> bool:
    match state:
        case State.READY:
            return True
        case _:
            return False
```

```python
# Bad
READY = "ready"


def is_ready(state: str) -> bool:
    match state:
        case READY:
            return True
    return False
```

The bad example captures every value into a new local named `READY`, so it returns `True` for every state.
When a constant is not dotted, write `case value if value == READY:` instead.

## Template Strings

A `t"..."` literal returns a `string.templatelib.Template`, not a `str`.
It preserves static text and `Interpolation` parts so another function can decide how to render or escape the result.

```python
from string.templatelib import Interpolation, Template


def render_debug(template: Template) -> str:
    parts: list[str] = []
    for part in template:
        if isinstance(part, Interpolation):
            parts.append(f"<{part.expression}={part.value!r}>")
        else:
            parts.append(part)
    return "".join(parts)


user_id = "A-123"
message = render_debug(t"load account {user_id}")
```

An f-string immediately formats a string.
A t-string keeps the interpolation value and expression separate from the literal text.

Use t-strings when building text that will be interpreted by another language, such as SQL, shell, HTML, CSS, or a domain-specific query language, so the processor can escape interpolations correctly.
Do not assume a t-string is safe by itself; safety comes from the processor that consumes the `Template`.
Ecosystem support is still emerging, so use t-strings where the project owns or has selected a processor that accepts `Template`.

## Structural Standard-Library Conveniences

Prefer these standard-library tools before adding dependencies or hand-rolling equivalent structures.

| Feature | Use |
| ------- | --- |
| `enum.StrEnum` / `enum.IntEnum` | Closed sets of wire values that must compare as strings or integers while remaining named enum members. |
| `@dataclass(frozen=True, slots=True, kw_only=True)` | Immutable value objects with clear construction, lower per-instance overhead, and keyword-only call sites. |
| `functools.cached_property` | Lazily compute an expensive instance value once when the object is otherwise stable. |
| `itertools.batched` | Consume iterables in fixed-size chunks without writing indexing loops. |
| `contextlib.suppress` / `contextlib.ExitStack` | Suppress a narrow expected exception or compose dynamic cleanup steps without nested `try` blocks. |
| `pathlib` | Pass and return `Path` objects for filesystem paths instead of joining strings with `os.path`. |
| `compression.zstd` and `compression.*` | Use stdlib compression imports, including Zstandard, before adding a compression dependency. |
| `tomllib` | Read TOML configuration or metadata with the standard library; use a writer dependency only when the project must emit TOML. |

`StrEnum` is especially useful for API payloads because members are still strings at comparison and serialization boundaries.
Use plain `Enum` when no string or integer compatibility is required.

Frozen, slotted, keyword-only dataclasses are the default for passive data with named fields.
Do not turn behavior-rich domain objects into dataclasses just to avoid writing an initializer.

## Free-Threading and Multiple Interpreters Awareness

Python 3.14 completes the PEP 703 free-threaded implementation, and the single-thread penalty for free-threaded builds is now roughly 5-10%.
Write code that does not assume the GIL protects shared mutable state: use explicit locks, queues, immutable data, or ownership transfer when state crosses threads.

Most library code should become safer by avoiding global mutation and documenting ownership, not by adding speculative concurrency frameworks.
See `async-and-concurrency.md` for locking, context propagation, and when restructuring for free-threading is justified.

Python 3.14 also adds `concurrent.interpreters` and `concurrent.futures.InterpreterPoolExecutor` from PEP 734.
They can provide true multi-core parallelism through isolated interpreters, but they have real limits:

- Startup is slow compared with ordinary function calls.
- Per-interpreter memory overhead is high.
- Object sharing is limited, with little direct sharing beyond `memoryview`.
- Many third-party C extensions are not compatible yet.

Use these runtime features only after profiling shows a CPU-bound bottleneck and after checking dependency compatibility.
Actual concurrency structure, cancellation, task groups, pools, and async guidance belong in [async and concurrency](./async-and-concurrency.md).

## Avoid in New Code

Migrate these idioms when touched.
Do not preserve them for unsupported Python versions.

| Avoid | Replacement |
| ----- | ----------- |
| `from __future__ import annotations` | Omit it; Python 3.14 deferred annotations are the default, and the future import opts out. |
| `typing.List`, `typing.Dict`, `typing.Tuple`, `typing.Set` | Use `list[T]`, `dict[K, V]`, `tuple[...]`, and `set[T]`. |
| `typing.TypeAlias` | Use `type Name = ...`. |
| Module-level `TypeVar` for one generic declaration | Use inline type parameters such as `def parse[T](...)` or `class Store[T]`. |
| `typing.Optional[X]` | Use `X | None`. |
| `typing.Union[A, B]` | Use `A | B`. |
| `os.path` string juggling | Use `pathlib.Path` and pass `Path` objects through filesystem code. |
| `datetime.utcnow()` | Use `datetime.now(UTC)` from `datetime` for an aware UTC timestamp. |
| Bare `except:` | Catch the narrow exception, or `Exception` when the boundary truly handles ordinary failures. |
| Mutable default arguments | Use `None` plus initialization or `field(default_factory=...)` for dataclasses. |
| `%` or `.format()` where an f-string is clearer | Use an f-string for direct Python string formatting; use a t-string when another language processor must escape values. |
| `assert` for runtime validation in library code | Raise `ValueError`, `TypeError`, or a project exception that remains active under optimized Python. |

Use `except BaseException` only at a boundary that deliberately handles `KeyboardInterrupt`, `SystemExit`, and cancellation-like exits.
Most library code should let those propagate.

## Control Flow in Finally

Python 3.14 emits `SyntaxWarning` for `return`, `break`, or `continue` directly inside a `finally` block.
Fix the control flow; do not suppress the warning.

```python
# Bad
def read_status() -> str:
    try:
        return load_status()
    finally:
        return "unknown"
```

The `return` in `finally` silently discards any exception or earlier return from the `try` block.
That makes failures disappear and can break cancellation or shutdown behavior.

```python
# Good
def read_status() -> str:
    try:
        return load_status()
    except StatusUnavailableError:
        return "unknown"
    finally:
        release_status_handle()
```

Use `finally` for cleanup.
Put fallback values in `except` blocks or after the `try` statement where the control flow is explicit.
