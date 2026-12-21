# BDD Testing

Use this reference when writing or reviewing Gherkin feature files, step definitions, or BDD test configuration in Python.
Core pytest practice lives in [testing conventions](./testing-conventions.md); this file restates the rules BDD depends on so it can be read on its own.

## Contents

- When to use BDD and framework choice
- Test layers and tags
- pytest-bdd: layout, example, step design, tag-to-marker rules
- behave: layout, state, async steps, coverage, Makefile target

BDD is available to every project.
Use it when executable scenarios improve requirements communication, acceptance criteria, regression coverage, or collaboration; use plain pytest functions and `parametrize` when Gherkin would add needless indirection.
Gherkin adds a parser and a step registry, so keep the scenarios focused on observable behavior and keep step implementations thin.
When CI or a test-management tool consumes Cucumber JSON, pass `--cucumberjson=<path>` and tag scenarios with the stage markers the pipeline selects, such as `@integration`, `@e2e`, or `@regression`.

| Framework | Status | Use |
| --- | --- | --- |
| `pytest-bdd` | Default | Runs scenarios as pytest tests, so fixtures, markers, `--cov`, `filterwarnings`, and the Makefile targets apply unchanged. |
| `behave` | Allowed with justification | Has its own runner and a shared `context` object. Use it when an existing behave suite or a consumer of behave's formatters requires it, and record the reason in the pull request. |
| `radish-bdd`, `lettuce`, pytest-bdd forks | Not used | radish is a niche single-maintainer project, lettuce is abandoned, and forks diverge from the upstream pytest-dev project. |

Writing a test in Gherkin does not change its layer.
A `@unit` scenario is deterministic and isolated: no live network, no real database, no ambient credentials, and no wall-clock dependence; use fakes, in-memory implementations, or test transports for dependencies.
Any other layer tag, such as `@integration`, `@e2e`, or `@regression`, verifies real boundaries and may make live network calls or use real databases, external services, credentials, or deployed infrastructure.

## pytest-bdd

Keep feature files under `tests/features/` and bind them from a test module with `scenarios()`.
Put steps shared by several modules in the narrowest `conftest.py` that covers them.

```text
tests/
├── conftest.py
├── features/
│   └── invoices.feature
└── test_invoices_bdd.py
```

```gherkin
# Good
@unit
Feature: Invoice totals

  Scenario: Discount applies before tax
    Given an invoice with a subtotal of 10000 cents, a discount of 1500 cents, and a tax rate of 8 percent
    When the total due is calculated
    Then the total due is 9180 cents
```

```python
# Good
from pytest_bdd import given, parsers, scenarios, then, when

from acme_payments.invoices import Invoice, total_due

scenarios("features/invoices.feature")


@given(
    parsers.parse(
        "an invoice with a subtotal of {subtotal:d} cents, a discount of {discount:d} cents, "
        "and a tax rate of {tax_percent:d} percent"
    ),
    target_fixture="invoice",
)
def invoice(subtotal: int, discount: int, tax_percent: int) -> Invoice:
    return Invoice(subtotal_cents=subtotal, discount_cents=discount, tax_rate=tax_percent / 100)


@when("the total due is calculated", target_fixture="total_cents")
def calculate_total(invoice: Invoice) -> int:
    return total_due(invoice)


@then(parsers.parse("the total due is {expected:d} cents"))
def total_matches(total_cents: int, expected: int) -> None:
    assert total_cents == expected
```

```gherkin
# Bad
Scenario: Calculate total
  Given I open the invoice form
  When I type "10000" into the "subtotal" field
  And I type "1500" into the "discount" field
  And I click "Calculate"
  Then the "total" field shows "9180"
```

The bad scenario scripts interface mechanics, so it breaks on every layout change and hides the business rule.
State intent and outcome in the scenario and keep mechanics in the step implementations.

- **Pass state through fixtures.** Return values with `target_fixture` and request them as step arguments; do not stash state in module globals or a shared dict.
- **Prefer `parsers.parse`** with typed fields such as `{count:d}`. Use `parsers.re` only when `parse` cannot express the pattern; it must match the full step text.
- **Annotate step functions** like any other test code. pytest-bdd ships type information.
- **One behavior per scenario.** Use `Scenario Outline` with `Examples` for matrices instead of combining scenarios with `pytest.mark.parametrize`.
- **`Background` holds only `Given` steps.**
- **Steps are synchronous.** pytest-bdd never awaits an `async def` step; the coroutine object becomes the step's value and the next step receives it. Drive async clients through their blocking sibling, or write async-specific behavior as a plain `@pytest.mark.anyio` test.

pytest-bdd turns every Gherkin tag into a pytest marker. Default runs select `-m unit`, and `strict = true` rejects unregistered markers:

- Tag every scenario with a layer: `@unit`, or a non-unit layer the pipeline selects, such as `@integration`, `@e2e`, or `@regression`. Choose the names that match the project's pipeline stages. An untagged scenario is silently deselected by the default `-m unit` run.
- Never combine `@unit` with a non-unit layer. Tags on a `Feature` or `Rule` apply to every scenario beneath it, so a scenario under a `@unit` feature that adds `@e2e` carries both markers and runs live in the default unit selection. Put unit and non-unit scenarios in separate feature files. Non-unit layers may combine, such as `@integration @regression`.
- Register every tag in `markers`. Under `strict = true` an unregistered tag fails collection with `'<tag>' not found in markers configuration option`. Keep tag names valid Python identifiers.

```toml
[tool.pytest.ini_options]
markers = [
  "unit: fast isolated tests that use no live network, real database, ambient credentials, or wall-clock dependence",
  "integration: tests that require external services, credentials, deployed infrastructure, or live protocols",
  "e2e: scenarios that exercise the deployed system end to end",
  "regression: scenarios selected by the regression test stage",
]
```

Set `bdd_features_base_dir` only when feature files live away from the test modules; it resolves relative to the pytest root directory.
Use `--cucumberjson=<path>` when CI or a test-management tool consumes Cucumber JSON.

## behave

When behave is justified, keep its conventional layout: `features/*.feature`, step modules in `features/steps/`, and hooks in `features/environment.py`.
behave 1.3 no longer imports nested step directories by default; put shared step libraries on the import path instead.

- **State lives on `context`.** Set attributes in `Given` steps and register teardown with `context.add_cleanup()` next to the setup it reverses.
- **Mirror the layers with tags.** Use the same layer tags as pytest-bdd, such as `@unit`, `@integration`, or `@e2e`, and select with tag expressions such as `--tags=unit`.
- **Async steps** use `@async_run_until_complete` from `behave.api.async_step`.
- **It runs outside pytest.** Fixtures, markers, the anyio backend, `filterwarnings`, and `--cov` do not apply. Measure coverage with `coverage run -m behave`; it does not count toward the pytest `--cov-fail-under` gate.

Give behave its own Makefile target so CI and local runs share one definition:

```makefile
bdd-test:
	@$(UV) run --locked behave --tags=unit --format=progress
```