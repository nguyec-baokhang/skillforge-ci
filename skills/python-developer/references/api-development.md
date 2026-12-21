# API Development

> **Status: placeholder.** This reference is intentionally unfinished; HTTP API service conventions have not yet been ratified.
> If you are working on a Python API service, ask the user for guidance instead of inferring conventions from this file, while still applying every general convention in this skill: typing, errors, logging, testing, packaging, and async.

## Scope

This file will cover Python HTTP API services when those conventions are ratified.
Possible topics may include ASGI frameworks such as FastAPI or Starlette, but no framework-specific rule is approved here yet.

## Planned Topics

- [ ] Project structure and module boundaries
- [ ] Routing and router composition
- [ ] Pydantic request and response models and validation boundaries
- [ ] Dependency injection and scoping
- [ ] Middleware
- [ ] `lifespan` startup and shutdown
- [ ] Configuration and settings
- [ ] Authentication and authorization
- [ ] Error handling and consistent error responses
- [ ] Pagination and filtering conventions
- [ ] Structured request logging and correlation IDs
- [ ] Health, readiness, and metrics endpoints
- [ ] OpenAPI documentation
- [ ] ASGI server selection and deployment
- [ ] Testing with `httpx.ASGITransport` and `TestClient`
- [ ] Background tasks versus a real queue

## Until This Is Written

Apply the ratified general Python conventions instead of inventing API-specific ones:

- Use [typing](./typing.md) for annotations, protocols, `TypedDict`, `py.typed`, and strict-mode expectations.
- Use [errors and exceptions](./errors-and-exceptions.md) for exception hierarchy design, chaining, and error boundaries.
- Use [logging](./logging.md) for library-safe logging, application logging ownership, and redaction.
- Use [testing conventions](./testing-conventions.md) for pytest structure, fixtures, markers, coverage, and async tests.
- Use [async and concurrency](./async-and-concurrency.md) for asyncio, anyio, task groups, cancellation, and pools.
- Use [HTTP clients](./http-clients.md) for outbound `httpx` clients, timeouts, retries, and testing transports.
- Use [project layout and packaging](./project-layout-and-packaging.md) for `src/` layout, uv, pyproject metadata, extras, and build rules.
- Use [tooling](./tooling.md) for Ruff, pyright, pre-commit, Makefile targets, and locked execution.

CLI tooling is out of scope entirely because distributed CLI products belong in Go; use the `go-developer` and `go-cli-developer` skills for CLI work.
