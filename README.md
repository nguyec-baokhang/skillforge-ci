# Skillforge-CI

A collection of opinionated open-source development skills for coding agents, covering Go, Python, and Go CLI development.

## Skills

| Skill | Covers |
|-------|--------|
| `go-cli-developer` | Standalone Go CLI development with Cobra and Viper — root and subcommand wiring, dual-stream logging and output, 4-tier credential resolution, E2E and unit testing, GoReleaser publishing, and changelog practices. |
| `go-developer` | Shared Go conventions — struct and interface design, error wrapping, concurrency, `os/exec` command execution, TTL caching, `slog` logging, context, REST clients, AWS SDK v2, 1-to-1 table-driven testing, and commenting standards. |
| `python-developer` | Shared Python conventions (3.14+) — modern idioms and PEPs, typing, exception design, packaging with `uv` and Hatchling, Ruff and pyright tooling, pytest, logging, async, `httpx`, scripting, and docstrings. |

CLI tooling standardizes on Go; Python covers libraries, SDK packages, services, and automation.

Each skill ships a reviewer agent under `agents/reviewer.md` that runs after any code change in that language.

## Installation

Skills are installed by symlinking or copying them to `~/.agents/skills/`. Once installed, AI coding agents automatically discover and load them.

Clone the repo and link all skills to your local agents directory:

```bash
git clone -b main https://github.com/nguyec-baokhang/skillforge-ci.git
cd developer-skills
mkdir -p ~/.agents/skills
ln -sfn "$(pwd)/skills/go-developer" ~/.agents/skills/
ln -sfn "$(pwd)/skills/python-developer" ~/.agents/skills/
ln -sfn "$(pwd)/skills/go-cli-developer" ~/.agents/skills/
```

### Updating Skills

With the symlink in place, pull the latest changes from the cloned repo:

```bash
git pull origin main
```

## Evals

Each skill ships with an offline evaluation suite under `skills/<skill>/evals/`. Evals test whether coding agents actually follow the skill's rules on realistic greenfield, refactor, and code-review tasks.

### How Evals Prevent Issues (Two-Layer Model)

Skill evals operate at the **agent-instruction layer**, not as CI checks on target application repositories:

1. **Design & Authoring Layer (Skill Evals — Probabilistic):** Evals act as regression tests for `SKILL.md` and `references/`. They catch regressions when skill docs are edited (ambiguities, missing guidance, or conflicting rules) and verify both **defect detection** and **restraint** (boundary/calibration evals ensure agents do not overcorrect conforming code).
2. **Enforcement Layer (Target-Repo Tooling — Deterministic):** Hard guarantees in production repositories still belong to deterministic gates (`ruff`, `pyright`, `pytest`, `golangci-lint`, `go test -race`, `gotestsum`). Several evals explicitly verify that agents scaffold and wire up these deterministic checks correctly.

### Directory Layout

```text
skills/<skill>/
├── SKILL.md                  # Skill entry point
├── references/               # Supporting language/tooling guides
├── agents/reviewer.md        # Post-change reviewer agent
└── evals/
    ├── evals.json            # Prompts, expected outputs, and rule-cited expectations
    └── files/                # Fixture files and mini-repos for review/refactor evals
skills/<skill>-workspace/     # Local eval runs, benchmarks, and viewers (gitignored)
```

- **Greenfield evals** (`"files": []`) test building new modules, CLIs, tests, or configs from scratch.
- **Fixture-based evals** reference realistic single files or mini-repo folders under `evals/files/` to test code review, targeted refactoring, upgrades, and no-overcorrection calibration.
- **Atomic expectations** in `evals.json` cite the exact `SKILL.md` or `references/` section they verify, making it straightforward to map doc edits to affected evals.

### Coverage by Skill

| Skill | Evals | Fixture-Based / Greenfield | Key Areas Tested |
|-------|-------|----------------------------|------------------|
| `go-cli-developer` | 14 | 5 / 9 | Cobra/Viper root wiring, two-function `RunE` contract, `internal/cmd` boundaries, 4-tier credentials, dual-stream logging/output, flat table-driven E2E tests, GoReleaser & changelog, review boundary calibration |
| `go-developer` | 15 | 8 / 7 | Error wrapping (`%w`), package/interface design, `os/exec` safety, generic TTL cache & concurrency, `httptest` 1-to-1 table-driven tests, AWS SDK v2, Go version/Makefile upgrades, no-overcorrection calibration |
| `python-developer` | 16 | 8 / 8 | `pyright` strict typing & modern PEPs, exception picklability & `ExceptionGroup`, `subprocess`/script safety, `httpx` clients, `uv`/Hatchling packaging, Google docstrings & doctests, deployed-only Lambda boundary calibration |

### Running and Maintaining Evals

See [AGENTS.md](AGENTS.md) for the full eval workflow and rules. In summary:

- **Run selectively:** Only run evals whose expectations cite the `SKILL.md` or `references/` sections you changed.
- **Use a lightweight runner model:** Evals spawn multiple subagents per run; only execute evals on a designated lightweight eval runner model (e.g., `gpt-6-luna` or `gemini-3.5-flash-lite`), and pin all spawned subagents to it.
- **Diagnose failures, don't game them:** Rerun a failed eval once to filter noise. For repeatable failures, determine whether it is a **skill gap** (fix `SKILL.md` / `references/`) or an **eval defect** (fix the prompt/expectation)—never loosen an expectation solely to make it pass.
- **Validate edits:** After modifying any `evals.json`, verify that the JSON parses cleanly and that every path in `files` exists under `evals/files/`.
