SHELL := /bin/sh
UV ?= uv
TF ?= terraform

.PHONY: py-sync py-lint py-fix py-typecheck py-unit-test py-test-cov tf-fmt tf-validate lint

py-sync:
	@$(UV) sync --locked --group dev

py-lint:
	@$(UV) lock --check
	@$(UV) run --locked ruff check .
	@$(UV) run --locked ruff format --check .
	@$(MAKE) py-typecheck

py-fix:
	@$(UV) run --locked ruff check --fix .
	@$(UV) run --locked ruff format .

py-typecheck:
	@$(UV) run --locked pyright

py-unit-test:
	@$(UV) run --locked pytest -m "unit"

py-test-cov:
	@$(UV) run --locked pytest --cov --cov-branch --cov-report=term-missing --cov-report=xml

tf-fmt:
	@$(TF) -chdir=infra fmt -check -recursive

tf-validate:
	@$(TF) -chdir=infra validate

lint: py-lint tf-fmt tf-validate
